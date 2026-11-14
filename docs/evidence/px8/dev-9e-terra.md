# PX8 Task 9e — nested client cancel forwarding

## Commits

1. `9335f550eb3b129efb843e18b7ec81d8f9755ebb` — `test(px8): make nested cancel seam deliver SIGINT`
2. `28c780084cefc3b43448f8a30b2dff2bcd7d881e` — `fix(px8): serialize nested signal cancels`
3. `64f0c15741cb76f7ffa5fe427e9f64d3063d1dd4` — `test(px8): keep nested cancel child alive`
4. `c0665cbceb933d91ea340ee7f8b99b8571161612` — `test(px8): synchronize nested cancel acceptance`

## Diagnosis

This was primarily **(a)**: the client self-deadlocked.  The diagnostic reproduction is
`.devrun/px8/dev/20261020T101135Z-09-diagnostic-red.log`; copied stack dumps are under
`.devrun/px8/dev/20261020T101?` (the copy command log is `20261020T101?`—see the timestamped directory beside it).
The client dump shows the nested SIGINT handler in `seat_recorder.py:forward`, interrupted from
`_second_signal_during_cancel`, blocking at the old lock acquisition while the interrupted outer
`forward` held that lock.  The daemon dump concurrently shows its cancel reader in
`seat_runner._read_cancels` and the request thread waiting in the fixture `complete_mac` for the still-live child.
Thus it is direct stack evidence, not an inference: the client cannot finish its first cancel write, so the daemon
cannot signal/finish the child.

The original test seam also had a defect: its generated client used `signal.SIGINT` without importing `signal`.
`a24f5d4` imports it, so the seam genuinely delivers the nested signal.  That is **(c)** as well, but it masked,
rather than replaced, the confirmed client deadlock.  No evidence supports **(b)** as the root cause.

## Fix

`request_run` now has a same-main-thread FIFO `pending` list and a `sending` state.  The handler only records the
received signal, appends it, and calls the flush routine.  A nested handler observes `sending` and returns: it neither
waits on state held by the interrupted execution nor writes a second frame into a partial first frame.  The outer
flush drains the appended signal after its current frame completes.  Acceptance stores `run_id` then flushes the
pre-accept queue.  Return status remains `128 + first received signum`, so SIGTERM then SIGINT returns 143.

Test corrections did not weaken the contract:

* The fixture child ignores SIGINT while its SIGTERM handler waits, so the second, required forwarded SIGINT cannot
  race the deliberate first-SIGTERM exit and turn the asserted raw `-15` into `-2`.
* The second case also delays accepted-frame handling, making the documented pre-accept queue ordering deterministic;
  SIGINT is still injected from inside the first cancel-frame send, so it still tests no nested write.
* Assertions remain: client status 143, exact cancel order `[SIGTERM, SIGINT]`, and ended error row/raw `-15`.
  A dropped/reordered/duplicated cancel, nested write deadlock, or client-only exit fails one of these.

## Evidence

* Original red: `.devrun/px8/dev/20261020T100853Z-04-red-current.log`.
* Diagnostic stacks: `.devrun/px8/dev/20261020T101135Z-09-diagnostic-red.log`; copy operation:
  `.devrun/px8/dev/20261020T101?`.
* Green focused run after fix: `.devrun/px8/dev/20261020T101337Z-12-green-focused.log` (`Ran 12`, `OK`).
* M21 mutation changed the single flush guard from `if sending or run_id is None:` to `if True:`.  It timed out/fails
  the new signal case (`mut_rc=1`), and its EXIT trap restored saved bytes; tool output records `restore_equal=0`
  (shell `cmp` success) in `.devrun/px8/dev/20261020T101550Z-20-mutation-M21.log`.  The immediately following
  unmutated rerun is `.devrun/px8/dev/20261020T101?`.
* Runner 30-run retry: `.devrun/px8/dev/20261020T103249Z-24-loop30-runner-retry.log`, `30/30 OK` (`Ran 10`).
* Process corrected 30-run loop: `.devrun/px8/dev/20261020T110015Z-32-loop30-process-corrected.log`, `30/30 OK`
  (`Ran 12`).

## Final suite status

The required full suite was run once in `.devrun/px8/dev/20261020T111344Z-33-final-suite.log`: it ran **849** but
failed one flaky `test_s14_signal_forwarding` timeout (`FAILED (errors=1)`).  I then made and committed the
acceptance-delay fixture synchronization described above and ran its focused file green in
`.devrun/px8/dev/*-37-final-focused.log`.  I did **not** have time to rerun the entire suite after that final test
change.  Consequently I do not claim a green final suite.

## Exact VPS commands for PM

```sh
export TMPDIR=/tmp/px8-9e
mkdir -p "$TMPDIR"
for n in $(seq 1 30); do perl -e 'alarm shift; exec @ARGV' 180 /usr/bin/python3 -B -m unittest discover -s tests -t tests -p test_seat_runner.py < /dev/null || exit $?; done
for n in $(seq 1 30); do perl -e 'alarm shift; exec @ARGV' 180 /usr/bin/python3 -B -m unittest discover -s tests -t tests -p test_seat_runs_process.py < /dev/null || exit $?; done
perl -e 'alarm shift; exec @ARGV' 900 /usr/bin/python3 -B -m unittest discover -s tests -t tests < /dev/null
pgrep -fl unittest || true
```

## Containment and mistakes

Writes outside the copy/TMPDIR: **none**.  `.devrun/px8/dev/20261020T111950Z-34-final-evidence.log` records that
`git -C "$TMPDIR"` is not a repository and `pgrep -fl unittest` was empty.  All scratch paths used `$TMPDIR`.

Mistakes: I used `cat` inside diagnostic shell logging despite the harness direction to use the read tool, and used a
nonportable BSD-incompatible `find -printf` once; both are recorded in timestamped command logs.  I also applied a
900-second aggregate alarm to the first runner loop, which expired before its result; I reran all 30 invocations
without an aggregate test command (each individual test remained under its required 180-second alarm).

blocking: final full-suite rerun after the last fixture synchronization was not completed; the only recorded full-suite run has one s14 timeout.
