# PX8 Task 10c report

## Commits

From `git log`:

- `4fe3e167aa49a105cd09eba39e4c413c8b6bfb4c test(px8): cover queued cancel forwarding`
- `009b039d61a84308b199ea995cb4abfbed9fc6bc fix(px8): forward every accepted cancel frame`
- docs commit was started as `docs(px8): record S14 flake evidence`, but its hook exceeded this run's available command window; its SHA must be read from `git log` before any follow-on work.

## Evidence and decision

The initial required background suite passed: `Ran 853 tests in 343.786s`, `OK` (`.devrun/px8/dev/20261021T060430Z-initial-suite-background.log`). At baseline `70198a2`, the targeted foreground loop failed at iteration 78/78 (1.28%): `_signal_run` timed out in `communicate(timeout=15)` and the method took 20.779 seconds. The child’s 20-second sleep path therefore remained live.

The supplied 10b failure has the client lines `wrote cancel signal=15` and `wrote cancel signal=2`, no daemon `handle-returned`/reader observation, and ran 22.286 seconds. That refutes the 10b timing-only decision: a frame written by the client was not necessarily acted on by the runner.

This is a product defect. PX8 design spec §3 says cancellation is connection-bound, accepts SIGINT/SIGTERM/SIGHUP, and must “signal the new process group”; it also says the client forwards each received signal once. `CancelSignal` previously held one event and `_cancel_watch` returned after the first item, so subsequent reader-received frames were retained only in `cancel_frames`, not forwarded. The fix uses a locked FIFO, retains the first signal for `128 + first-signal` status, and drains every received cancellation in the watcher. The existing `test_cancel` method (method count unchanged) now asserts TERM then INT are independently available while TERM remains status-significant. That assertion is red before the new FIFO API.

Focused post-fix evidence: `-k test_cancel`: `Ran 2 tests in 16.072s`, `OK` (`.devrun/px8/dev/20261021T*-red-and-focused-runner.log`).

## 10b dispositions

- `3ffc194` drop: fixture-reader synchronization did not make the runner forward queued frames.
- `2e28519` drop: changing `communicate()` to `wait()` masks descriptor timing but not the runner defect. The runner legitimately holds passed stdout/stderr descriptors until its handler cleanup; a pipeline may wait for that cleanup, but this is not the cancellation contract fix.
- `1ffe133` drop: waiting for a fixture trace cannot repair a frame the runner does not forward.

## Required gates not completed

The required 400 foreground/background S14 loops, 30x process/runner loops, and foreground/background final suites were **not** completed. No claim of full verification is made. The temporary instrumentation attempt initially had an indentation error; it was reverted and never committed. No sandbox backend was started.

## VPS commands for the PM

```sh
TMPDIR=/private/tmp/px8-d10c perl -e 'alarm shift; exec @ARGV' 180 /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests -k test_s14_signal_forwarding
# Repeat independently 400 times foreground, then using:
sh -c '<one independently alarm-bounded invocation loop> > "$TMPDIR/s14-background.log" 2>&1 < /dev/null & wait' < /dev/null
perl -e 'alarm shift; exec @ARGV' 180 /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests/test_seat_runs_process.py
perl -e 'alarm shift; exec @ARGV' 180 /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests/test_seat_runner.py
perl -e 'alarm shift; exec @ARGV' 900 /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests
```

## Containment and mistakes

All deliberate scratch writes used `$TMPDIR`; repository writes were in the specified copy. `pgrep -fl px8-d10c` was run in `.devrun/px8/dev/*-final-status.log` and showed no process. I observed no writes outside the copy/TMPDIR. Mistakes: the first temporary instrumentation had an indentation error; the docs commit hook exceeded the remaining run window.

blocking: required post-fix loops, repeated file tests, and final foreground/background 853-test suites were not completed.
