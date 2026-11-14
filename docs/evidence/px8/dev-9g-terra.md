# PX8 Task 9g — launcher-independent s14 signal fixture

## Commit

- `1a78a2e7dbfff61d7a32eff87f5705b1bca4da64` — `test(px8): isolate signal forwarding fixture from launcher`

## Baseline and reproduction

The required initial non-interactive-background full-suite run is
`.devrun/px8/dev/20261020T141505Z-01-baseline-background-suite.log`.  It ran
849 tests in 314.634 seconds and had one failure, `test_s14_signal_forwarding`.
The log's final `exit=0` is not its test result: this run used `wait` without
its job PID, which returns zero after reaping a failed background job.  The
unittest output is authoritative and records `FAILED (failures=1)`.

The isolated reproductions establish the launcher dependency:

- `.devrun/px8/dev/20261020T142342Z-07-s14-background-inherited-ignore.log`:
  a non-interactive `sh -c '... & wait'` test process printed
  `inherited_SIGINT=<Handlers.SIG_IGN: 1>` and failed.  The trace has only the
  SIGTERM cancel and lacks `client wrote cancel signal=2`.
- `.devrun/px8/dev/20261020T142418Z-09-s14-foreground-restored-dfl.log`:
  after explicitly restoring SIGINT to `SIG_DFL`, the same `-k
  test_s14_signal_forwarding` command printed
  `inherited_then_restored_SIGINT=<Handlers.SIG_DFL: 0>`, ran one test, and
  passed.  Its trace includes `client wrote cancel signal=2`.
- After the fixture fix,
  `.devrun/px8/dev/20261020T142600Z-12-s14-background-after-fix.log` again
  printed inherited `SIG_IGN`, but ran one test successfully and includes that
  second-cancel trace line.

## Decision: test, not product

The product is correct.  PX8 design specification §3, **Peer and
cancellation**, says: “The client preserves ignored signals” and limits
forwarding to received signals.  `anjirlib/core/seat_recorder.py:58` likewise
states that the caller's handlers are preserved, “including `SIG_IGN`”; its
implementation only installs a forwarding handler for a non-ignored signal.
Thus an inherited ignored SIGINT must remain ignored, rather than being
silently converted to a forwarded cancellation.

Changed `tests/test_seat_runs_process.py:_signal_run`: its client-child
`preexec_fn` is now `set_starting_dispositions`.  Before `exec`, it explicitly
sets all forwarded signals `(SIGTERM, SIGINT, SIGHUP)` to `SIG_IGN` iff the
subcase lists that signal in `ignored`, otherwise `SIG_DFL`.  This makes every
s14 subcase name its intended starting disposition.  It does not weaken an
assertion: the two-signal subcase still requires the exact cancellation order
`[SIGTERM, SIGINT]`, the second client write/daemon observation, client status
143, and raw `(-15, "error")`.  A broken reentrant sender still cannot produce
those facts.

I retained Fix 9f's `CancelFrames` condition wait.  That wait addresses a
separate reader/snapshot timing boundary after both frames have actually been
written.  The default-disposition reproduction and its `daemon
reader-observed cancels=[15, 2]` trace show the two-frame path is real; the
ignored-disposition failure occurs earlier, because SIGINT is never received.
The condition wait remains the deterministic assertion boundary for the
independent reader and is not the root-cause fix here.

## Other signal tests checked

Search evidence is `.devrun/px8/dev/20261020T142228Z-04-signal-test-search.log`
and `.devrun/px8/dev/20261020T142435Z-10-benign-signals-definition.log`.
I checked every `tests/` occurrence that sends or injects SIGINT/SIGTERM/SIGHUP
against a spawned client/child:

- `tests/test_seat_runs_process.py:test_s14_signal_forwarding` — fixed as
  above.  It sends to the spawned CLI client and injects SIGINT in that client.
- `tests/test_seat_runner.py:test_cancel` — no change.  Each forwarding
  subcase calls `benign_signals(...)`, which explicitly replaces the inherited
  disposition with a recording handler before it sends a signal to its own
  test/client process.  Its ignored-SIGINT subcase explicitly installs
  `SIG_IGN` and asserts that no cancellation is sent.
- `tests/test_seat_reports.py:MacTest._kill_spawned` and its recorder-pid
  replacement case — no change.  These send SIGTERM only to fixture recorder
  processes during cleanup/replacement; they do not test client forwarding and
  do not depend on the recipient inheriting a launcher signal disposition.
- `tests/test_seat_sandbox.py` completion cases — no change.  Their SIGTERM
  and SIGKILL calls are mocked `signal_pid`/`signal_group` seams over a fake
  census, not spawned clients or children.

No other test occurrence sends/injects one of the three forwarded signals to
a spawned client or child.

## VPS result

**Not determined.**  I did not access the VPS (the task forbids network/ssh).
I read `.devrun/px8/gate-9f.txt`: it records that the VPS suite and both 30-run
loops passed, and separately that VPS `sh -c "python3 -c ... & wait"` inherited
SIGINT as `1` (`SIG_IGN`).  It does not retain the exact VPS gate child
launch/disposition at the s14 CLI `exec`, nor a trace for the passing run.
Local reproduction proves that ignored SIGINT is sufficient to fail the old
fixture, but it cannot establish why that particular VPS gate passed.  I make
no guess beyond those recorded observations.

## Verification

- 30 non-interactive-background runs of `tests/test_seat_runs_process.py`:
  **30/30 OK**, logs
  `.devrun/px8/dev/*-15-process-background-{1..30}.log`.
- 30 non-interactive-background runs of `tests/test_seat_runner.py`: **30/30
  OK**, logs `.devrun/px8/dev/*-16-runner-background-{1..30}.log`.
- Final foreground suite:
  `.devrun/px8/dev/20261020T150116Z-17-final-foreground-suite.log` — `Ran 849
  tests in 341.467s`, `OK`.
- Final non-interactive-background suite:
  `.devrun/px8/dev/20261020T150709Z-18-final-background-suite.log` — `Ran 849
  tests in 338.906s`, `OK`.
- Consolidated counts, summaries, clean unittest process check, and status:
  `.devrun/px8/dev/20261020T151308Z-19-final-evidence-check.log` and
  `.devrun/px8/dev/20261020T151352Z-21-final-git-and-containment-check.log`.
  `pgrep -fl unittest` was empty.

## VPS commands for PM

Run from the PX8 checkout, with a TMPDIR outside every git tree:

```sh
export TMPDIR=/tmp/px8-9g
mkdir -p "$TMPDIR"
for n in $(seq 1 30); do
  sh -c 'perl -e '\''alarm shift; exec @ARGV'\'' 180 /usr/bin/python3 -B -m unittest discover -s tests -t tests -p test_seat_runs_process.py < /dev/null > "$1" 2>&1 & pid=$!; wait "$pid"' sh "$TMPDIR/process-$n.log" || exit $?
done
for n in $(seq 1 30); do
  sh -c 'perl -e '\''alarm shift; exec @ARGV'\'' 180 /usr/bin/python3 -B -m unittest discover -s tests -t tests -p test_seat_runner.py < /dev/null > "$1" 2>&1 & pid=$!; wait "$pid"' sh "$TMPDIR/runner-$n.log" || exit $?
done
perl -e 'alarm shift; exec @ARGV' 900 /usr/bin/python3 -B -m unittest discover -s tests -t tests < /dev/null
sh -c 'perl -e '\''alarm shift; exec @ARGV'\'' 900 /usr/bin/python3 -B -m unittest discover -s tests -t tests < /dev/null > "$TMPDIR/suite-background.log" 2>&1 & pid=$!; wait "$pid"' sh
pgrep -fl unittest || true
```

## Containment and mistakes

Writes outside the copy/TMPDIR: **none**.  The final audit command (recorded in
`.devrun/px8/dev/20261020T151352Z-21-final-git-and-containment-check.log`) ran
`git status --short`, `pgrep -fl unittest`, and `find "$TMPDIR"`; all test
fixture scratch was under `/private/tmp/px8-d9g`, and repository logs are
under `.devrun/px8/dev/`.

Mistakes in this run:

1. The initial background-suite wrapper used bare `wait`, so its appended shell
   exit code was zero despite unittest's failure.  I detected this from the
   recorded unittest result and used `pid=$!; wait "$pid"` in every subsequent
   background command.
2. I first used GNU `find -printf`, which is unsupported by this host's find;
   the failed command is recorded in
   `.devrun/px8/dev/20261020T142057Z-02-list-logs.log`.  I used portable `ls`
   for the subsequent log index.

OK
