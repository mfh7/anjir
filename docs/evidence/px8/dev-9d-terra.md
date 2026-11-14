# PX8 Task 9d — blocked developer report

## Commits

1. `80bf5f0fed32b0396987786676159f66e3febdc4` — `test(px8): reproduce nested cancel signal deadlock`

No fix commit was made. The working production source was restored byte-for-byte to the prior state after the attempted implementation did not pass the required focused test.

## Baseline and verified deadlock

The initial bounded full-suite run is recorded in `.devrun/px8/dev/20261020T164724-01-baseline-suite.log`; it completed successfully (the required baseline was run before changing code).

I extended the existing `test_s14_signal_forwarding` without adding a test method. The fixture-client seam now wraps `seat_runner.send_frame`; on its first cancel frame it sends SIGINT to the client before calling the real sender. The test first sends SIGTERM through `_signal_run`, then asserts client status 143, runner cancel-frame order `[SIGTERM, SIGINT]`, and an ended error row. The child delays its SIGTERM exit for one second so the runner can accept the queued SIGINT.

The exact red reproduction is `.devrun/px8/dev/20261020T165508-07-red-second-signal-deadlock.log`: it ends with `subprocess.TimeoutExpired` from `rec.communicate(timeout=15)` in `test_s14_signal_forwarding`, after `Ran 12 tests`. This verifies the reported self-deadlock on the supplied revision.

## Attempted fix and blocking evidence

I implemented the proposed root-cause design temporarily: no `threading.Lock`; signal handlers only append `[signum, sent]`; `flush_cancels` uses a `sending` state to prevent nested frame writes and, after each send batch, rechecks the queue after clearing that state. `accepted` stores `run_id` and invokes that flush. This has no lock because all the state belongs to the interrupted main thread, and the `sending` state prevents a handler from either blocking or re-entering a partial `send_frame` write.

It did **not** satisfy the new end-to-end test: `.devrun/px8/dev/20261020T165853-13-green-process.log` and `.devrun/px8/dev/20261020T170101-15-green-process.log` still show `subprocess.TimeoutExpired` in the new second-signal subcase. I restored the source rather than commit an unverified fix. The likely remaining issue is that the runner applies only the first cancellation signal to the child, so the fixture must preserve the connection/finish ordering while proving both received frames; however, I did not establish that with sufficient evidence before time expired.

Accordingly I did not run the required mutation, 30-run loops, final suite, or claim green evidence. There is no mutation result.

## Changed assertions

* The existing method now asserts the injected second signal cannot leave the client running beyond its existing 15-second communicate bound; this fails on the original deadlock.
* It asserts return code `128 + SIGTERM` (143), preserving the first-signal contract even though SIGINT arrives second.
* It asserts the runner’s recorded `cancel_frames` are exactly SIGTERM then SIGINT, which fails if a queued signal is dropped, duplicated, reordered, or written interleaved.
* It asserts the resulting ledger row ends with raw `-15` and `error`, so a client-only exit does not pass.

## Commands for the PM after a completed fix

Run from a fresh clone root with the supplied short external TMPDIR:

```sh
export TMPDIR=/private/tmp/px8-d9d
perl -e 'alarm shift; exec @ARGV' 180 /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests -p test_seat_runs_process.py < /dev/null
perl -e 'alarm shift; exec @ARGV' 180 /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests -p test_seat_runner.py < /dev/null
for n in $(seq 1 30); do perl -e 'alarm shift; exec @ARGV' 180 /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests -p test_seat_runs_process.py < /dev/null || exit $?; done
for n in $(seq 1 30); do perl -e 'alarm shift; exec @ARGV' 180 /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests -p test_seat_runner.py < /dev/null || exit $?; done
perl -e 'alarm shift; exec @ARGV' 900 /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests < /dev/null
pgrep -fl unittest || true
```

## Containment and mistakes

**Writes outside the copy/TMPDIR:** none noticed. The final recorded check `.devrun/px8/dev/20261020T170430-20-final-state-and-process-check.log` checks that `$TMPDIR` is not a Git tree, records status, and runs `pgrep -fl unittest`; no interpreter was listed.

Mistakes:

1. I committed the first version of the test before I had validated its child-lifetime setup, then amended that test commit after correcting the fixture child. The final test commit is `80bf5f0`; no production fix was committed.
2. I attempted the production change before fully determining why the end-to-end fixture did not finish after accepting the second frame. I restored it instead of leaving an unverified product change.

blocking: the required reentrancy-safe fix could not be verified green; the focused second-signal fixture still times out after the attempted lock-free flush, so the required fix, mutation, stability loops, and final suite must not be claimed.
