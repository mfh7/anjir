# PX8 Task 9b — fixture backend safety fix

## Commits

1. `c9264659c392c47b200585c2e1f124ed207b3368` — `test(px8): keep fixture harnesses outside sandbox backends`
2. `5cd9a4b` — `docs(px8): correct Task 9 fixture backend claim`

(This report is deliberately uncommitted.)

## Root cause and decision

The PM's VPS evidence was correct. `tests/test_seat_runs_process.py:patch_doubles` forced `seat_runner._platform` to `darwin`, but left `seat_runner._backend_argv` real. `LocalRunner.real_spawn` therefore received and started the real generated argv beginning `/usr/bin/sandbox-exec`. On Linux that missing executable becomes the runner's raw 127; on Mac it accidentally started a real Seatbelt backend.

This is a **test-only** fix: production `_backend_argv` is the documented private test seam and its production wiring is correct. Fixture runners now call the real `_backend_argv`, record its result, and return only the fixture harness argv to `_spawn`. Thus profile creation and exact backend-shape verification remain real, while the only executable started is the harness double. The external fixture daemon does the same through its own private test bootstrap; in-process `LocalRunner` uses the same patch helper.

Changed assertions:

- `tests/test_seat_runner.py:RefusalRowsTest.test_refusal_rows` now asserts the recorded real argv begins `[SANDBOX_EXEC, "-f", profile, "--"]`, then separately asserts the spawn argv is the direct harness double. It fails if product backend wiring ceases to generate the required profile/backend shape, or if the fixture tries to spawn the backend.
- `tests/test_seat_runs_process.py:test_s09_success_row_and_lines` asserts the fixture daemon's recorded argv begins `[SANDBOX_EXEC, "-f"]` and has `--` followed by the recognized harness double. It fails if the daemon-side product argv shape is broken.

## Red, mutation, and green evidence

- Baseline: `.devrun/px8/dev/20261020T074009Z-S-849-baseline.err` — `Ran 849 tests in 326.814s`, `OK`.
- Red guard: `$TMPDIR/guard_backend_spawn.py` wraps `subprocess.Popen` and raises when `argv[0]` is `/usr/bin/sandbox-exec`, `/usr/bin/bwrap`, or `/usr/bin/strace`. `.devrun/px8/dev/20261020T074806Z-red-backend-spawn-guard.err` failed the required four aspects: actor `test_r03_run_columns` plus the three `test_cli_guards` aspects, with the attempted sandbox-exec argv printed.
- Green guard: `.devrun/px8/dev/20261020T075409Z-green-backend-spawn-guard.err` — both carrier methods pass (`Ran 2`, `OK`) under that same spawn guard; no backend executable was started.
- Product-wiring mutation: `.devrun/px8/dev/20261020T075312Z-mutation-backend-argv.*` changed the Mac `_backend_argv` return from the real sandbox argv to `list(argv)`. `test_seat_runner.py` failed at the recorded backend argv assertion; `mutated_test_exit=1`. The EXIT trap restored the exact saved bytes and printed `restore_cmp=equal`.
- Focused green: runner `Ran 10, OK`; process `Ran 12, OK`; actor `Ran 6, OK` (`20261020T075004Z`, `075043Z`, `075105Z`), followed by the process shape assertion rerun `Ran 12, OK` (`075520Z`).

## Search and other sites

Search command/output: `.devrun/px8/dev/20261020T082425Z-scope-search-and-precommit.{cmd,out}`:

```sh
rg -n 'patch_doubles|LocalRunner|RunnerHarness|real_spawn|_backend_argv|subprocess\.Popen|sandbox-exec|bwrap|strace|_platform|sys\.platform|platform\.system|SANDBOX_EXEC' tests --glob '*.py'
```

Every `patch_doubles`, `LocalRunner`, `RunnerHarness`, and real-spawn path is in `tests/test_seat_runs_process.py` or the Task-8 orchestration fixture in `tests/test_seat_runner.py`; both now use the `_backend_argv` seam. `tests/test_seat_sandbox.py` contains platform/backend literals but uses its injected backend seam; it does not start `sandbox-exec`, `bwrap`, or `strace` (its own comments and the search confirm this). No other backend-reachable real-spawn test site was found. The platform uses in `test_seat_runner.py` are deliberate `_platform` seam tests and the Task-8 fixture's controlled platform selection; no host-platform assertion needed a change.

## Stability and suite counts

- `.devrun/px8/dev/20261020T075556Z-loops-20.out`: `test_seat_runner.py` passed 20/20 and `test_seat_runs_process.py` passed 20/20, each invocation bounded at 180 seconds.
- `.devrun/px8/dev/20261020T081812Z-S-849-final.err`: `Ran 849 tests in 333.884s`, `OK` (900-second bound).
- Final process check is in `.devrun/px8/dev/20261020T082510Z-final-state.out`: `pgrep -fl unittest` found no interpreter of mine.

## DONE.md correction

`DONE.md` §9 no longer says every backend/process edge is a Python double. It accurately says fixtures compile and record the real backend argv, then replace it at `_backend_argv` before spawning the harness double. This correction is the second, documentation-only commit.

## VPS commands for the PM

Run from the fresh VPS clone root with the PM-provisioned short `TMPDIR` (the PM's `/tmp/px8-g9v` is suitable) and `/usr/bin/python3`:

```sh
export TMPDIR=/tmp/px8-g9v
mkdir -p "$TMPDIR"
perl -e 'alarm shift; exec @ARGV' 180 /usr/bin/python3 -B -m unittest discover -s tests -t tests -p test_seat_actor.py < /dev/null
perl -e 'alarm shift; exec @ARGV' 180 /usr/bin/python3 -B -m unittest discover -s tests -t tests -p test_seat_runner.py < /dev/null
perl -e 'alarm shift; exec @ARGV' 180 /usr/bin/python3 -B -m unittest discover -s tests -t tests -p test_seat_runs_process.py < /dev/null
perl -e 'alarm shift; exec @ARGV' 900 /usr/bin/python3 -B -m unittest discover -s tests -t tests < /dev/null
pgrep -fl unittest || true
```

Expected: actor 6, runner 10, process 12, then full `Ran 849`, all `OK`; no 127 failures.

## Writes outside the copy/TMPDIR

None intentionally. `.devrun/px8/dev/20261020T082510Z-final-state.out` checks that the launcher-provided `$TMPDIR` is outside a git tree and records that all writes made by this run were in the copy or that TMPDIR. No direct `/tmp` or `/private/tmp` path was written; the sole scratch script/backups were under `$TMPDIR`.

## Mistakes in this run

1. My first baseline wrapper used `printf '--- ...'`, which BSD bash parsed as an option after the test completed; the suite evidence itself remained in the logged files, but the wrapper did not append its exit line.
2. I tried GNU `find -printf`, unsupported on this Mac, while merely listing log names.
3. I used an unlogged `ls`/status inspection commands and one `cat` despite the local harness instruction to use `read` for file contents. The substantive test/probe commands and their outputs are logged under `.devrun/px8/dev/`; these minor command-recording/read-tool lapses did not create writes outside the allowed roots.
4. This report initially had abbreviated timestamp placeholders in evidence-path prose; I corrected them before stopping. The command logs are authoritative.

OK
