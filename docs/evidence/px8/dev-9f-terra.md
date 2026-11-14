# PX8 Task 9f — Mac nested-cancel fixture synchronization and mutation path case

## Commits

- `c30052e` `test(px8): synchronize nested cancel reader fixture`
- `a5ed221` `docs(px8): correct mutation recorder path case`
- `83dba7c` `test(px8): route nested cancel seam through runner env`
- `334df1c` `test(px8): use allowed seam marker for cancel trace`

## Finding 1 diagnosis and decision

The product client writes both cancels.  The timestamped fixture trace in
`.devrun/px8/dev/20261020T124633Z-10-s14-reader-actual-green.log:7-15` shows:

```text
client injecting SIGINT during SIGTERM cancel send
client writing cancel signal=15
client wrote cancel signal=15
client writing cancel signal=2
client wrote cancel signal=2
daemon handle-returned cancels=[15, 2]
daemon reader-observed cancels=[15, 2]
```

The same evidence is present in the final suite log at lines 432-440.  Thus SIGINT was not written after a closed connection and `_read_cancels` received it before the fixture snapshots `cancel_frames`.  The Mac-only symptom was a test-fixture race: the fixture immediately read its list after `handle_request` returned, while the independently running per-connection reader could still append.  VPS scheduling did not expose that snapshot race.

This is a **test**, not product, fix.  The fixture now replaces its list with a condition-notifying `CancelFrames`, and when the signal subcase declares two expected cancels through the permitted fixture marker it waits with `Condition.wait_for`, not a sleep, before writing `PX8T_CANCELS`.  The trace verifies both client write completion and reader observation.  The production FIFO/reentrancy behavior from `28c7800` is unchanged: the signal handler remains nonblocking relative to interrupted signal-send state, and the required assertion remains exact order `[SIGTERM, SIGINT]`, client status `143`, and raw child result `(-15, "error")`.  A broken implementation that drops, duplicates, reorders, fails to serialize, or fails to send the second cancel still fails an exact assertion or the deterministic reader wait.

The initial full-suite run, contrary to the reported historical Mac failure, was already green: `.devrun/px8/dev/20261020T115853Z-01-baseline-full-suite.log` (849, OK).  It is recorded as required baseline evidence, not substituted for the final gate.

## Finding 2

Corrected `docs/evidence/px8/dev-9-mutation/edits.json` mutation M19 target from
`anjirLib/core/seat_recorder.py` to the tracked case-correct path
`anjirlib/core/seat_recorder.py`.  I checked every JSON file under
`docs/evidence/px8/dev-*-mutation/` against `git ls-files` case-insensitively;
there were no other target paths that differed only by case.  The command/result is
recorded through `$TMPDIR/px8/case-check.txt` (empty result); this is the complete
list of others: **none**.

## Mutation evidence

Each Task-9 edit id was invoked independently with `sys.executable` through the
manual driver, under its own 180-second alarm.  Outputs and saved/restored bytes are
under `$TMPDIR/px8/mutation-9f/`; command logs are
`.devrun/px8/dev/*-mutation-*.log`.  Summary validation is
`.devrun/px8/dev/20261020T122859Z-06-mutation-summary.log`: 16 unique ids, all
`killed`, all focused unmutated reruns exit 0, and every `restore_equal=True`.
This includes M19 recorder environment removal, now using the corrected path.

## Repetition and suite evidence

- Process file: 30/30 green, logs `.devrun/px8/dev/*-11-test_seat_runs_process-{1..30}.log`.
- Runner file: 30/30 green, logs `.devrun/px8/dev/*-11-test_seat_runner-{1..24}.log` and `.devrun/px8/dev/*-12-test_seat_runner-{25..30}.log`.
- Initial suite: `.devrun/px8/dev/20261020T115853Z-01-baseline-full-suite.log`, `Ran 849`, `OK`.
- Final suite: `.devrun/px8/dev/20261020T132204Z-13-final-full-suite.log`, `Ran 849 tests in 339.349s`, `OK`.
- Final `pgrep -fl unittest` check was empty.

## VPS commands for PM

```sh
export TMPDIR=/tmp/px8-9f
mkdir -p "$TMPDIR"
for n in $(seq 1 30); do
  perl -e 'alarm shift; exec @ARGV' 180 /usr/bin/python3 -B -m unittest discover -s tests -t tests -p test_seat_runs_process.py < /dev/null || exit $?
done
for n in $(seq 1 30); do
  perl -e 'alarm shift; exec @ARGV' 180 /usr/bin/python3 -B -m unittest discover -s tests -t tests -p test_seat_runner.py < /dev/null || exit $?
done
perl -e 'alarm shift; exec @ARGV' 900 /usr/bin/python3 -B -m unittest discover -s tests -t tests < /dev/null
pgrep -fl unittest || true
```

## Containment and mistakes

Writes outside the copy/TMPDIR: **none**.  I checked `pgrep -fl unittest` after the final suite; no interpreter remained.  All scratch output was under the named `$TMPDIR` (including `$TMPDIR/px8/`).

Mistakes in this run:

1. I used `cat` once while trying to display the case-check output, contrary to the coding-harness read-file instruction; it did not write anything.  I subsequently used the Python/read-based result handling.
2. My first loop wrapper used `exit` inside a shell group, so it ran only one mutation id; I detected it from the 1-id summary, then ran each remaining edit id independently and validated all 16.
3. I put the process/runner loop under the tool's outer 1800-second bound.  The individual test invocations still each had their required 180-second alarm, but the aggregate wrapper timed out after 54 completed runs.  I then ran the missing runner invocations 25–30 individually, producing 30/30 for each required file.

OK
