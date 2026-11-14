# PX8 Task 12 gate, with Fix 10c, 10d, 12c and 12d (pm, 2026-10-21 18:58 WIB)

Head `006e90f` = `d2be736` + Fix 10c (`4fe3e16` `009b039` `169f6b6`) + Fix 10d (`e449657` `1356665`) + Task 12 (`f490f95` `c6b29af` `1188828` `f983574` `13d715a`) + Fix 12c + Fix 12d, cherry-picked in a pm scratch clone without conflict and fast-forwarded into the px8 worktree. Reports: `dev-10b-terra.md`, `dev-10c-terra.md`, `dev-10d-terra.md`, `cr-10-11-sol.md`, `dev-12-terra.md`, `dev-12c-terra.md`, `dev-12d-terra.md`.

## Fix 10c (cancel watcher race, head `169f6b6`)

Mac and VPS: suite `Ran 853`, `OK`; `test_s14_signal_forwarding` 400/400 per host (rule 58); `test_seat_runs_process` and `test_seat_runner` 30/30 each; VPS `verify_frozen_items.py` 0. The seat's `blocking` verdict named only its missing loops (it had run out of command window, rule 60); the pm gate ran them.

## Fix 10d (test drives the real `_cancel_watch`, head `1356665`)

Closes Sol CR finding 1 (`cr-10-11-sol.md`). Mac and VPS: suite `Ran 853`, `OK`; `test_seat_runs_process` and `test_seat_runner` 30/30 each; VPS frozen 0. The s14 x400 loop was cut at Mac 195 and VPS 240 runs, 0 failures: 10d is test-only and its product code is byte-identical to the 10c head that had passed 400/400 (rule 61).

## Combined gate c12 (head `9ea56c8`, 10c + 10d + Task 12)

Loops: suite + 30x `test_pm_launcher`, `test_seat_runner`, `test_refresh`, `test_seat_runs_process`; VPS frozen.

- VPS: suite failed (failures=2), `test_runner_reuse` PM Mac-path subtests did not pin the `_platform` seam (no Mac recorder on Linux); `test_seat_runner` 30/30 failed; `test_pm_launcher`, `test_refresh`, `test_seat_runs_process` 30/30 OK; frozen 0. Task 12 test defect -> Fix 12c.
- Mac: suite failed (failures=1), `test_pm_refresh` "a Pi PM writes no Claude refresh command": the gate inherited `ANJIR_CLAUDE_COMMAND` (account B wrapper) from the pm shell and the Pi PM launch passed it on; `test_pm_launcher` 30/30 failed; `test_refresh`, `test_seat_runner`, `test_seat_runs_process` 30/30 OK -> Fix 12d.

## Fix 12c (Terra, `ebb99f1`, cherry-picked as `409d47a`)

Test-only: `test_runner_reuse` pins the platform seam. The seat's `blocking` verdict named only its invalid start snapshot (BSD `find -printf`); the pm checked `/private/tmp` itself: no production directory, no leftover fixture process.

## Fix 12d (Terra, `a1757aa`, cherry-picked as `006e90f`)

Product, 3 lines in `anjirlib/core/pm_launcher.py`: a Pi PM launch drops an inherited `ANJIR_CLAUDE_COMMAND` (spec §13: the variable is the Claude refresh invocation; Pi's launch/refresh command invokes the Pi PM wrapper). The existing Pi policy subtest sets the inherited value explicitly and went red first. Verdict `OK`. Rule 63 (gate environment policy) records the lesson.

## Final gate f12 (head `006e90f`)

Loop scope (rule 61) from `9ea56c8..006e90f`: 12c touches `tests/test_seat_runner.py`, 12d touches `pm_launcher.py` and `tests/test_pm_launcher.py`; `test_refresh` and `test_seat_runs_process` held 30/30 on both hosts at `9ea56c8` and nothing they cover changed.

- Mac, fresh clone, gate script started as a background job, TMPDIR `/private/tmp/px8-gf12`, isolated `HOME`/`ANJIR_DB`, `ANJIR_CLAUDE_COMMAND=/Users/user/.local/bin/claude-b` inherited on purpose (recorded in `env.txt`): `Ran 857 tests in 355.217s`, `OK`; `test_pm_launcher` and `test_seat_runner` 30/30 each (60/60 `rc=0`); `git status` clean; `/private/tmp` entries newer than the gate script: the gate TMPDIR, the harness `claude-501` directory and the host `cc-socks` directory only.
- VPS, bundle clone in `~/tmp/px8-gate-f12/`, TMPDIR `/tmp/px8-gf12`: `Ran 857 tests in 400.240s`, `OK (skipped=2)`; same two files 30/30 each (60/60 `rc=0`); `verify_frozen_items.py` `OK: 15 frozen items byte-identical to e0129c1`; `git status` clean; no `/tmp/anjir-*` entry newer than the gate script.

## Notes for the slice code review

- Task 12 DeepSeek run died twice on kenari `400 upstream_rejected`; Terra finished it (12b).
- An early Task 12 test version created the production runner directory `/private/tmp/anjir-runner-501`; the pm moved it to the Trash (rule 62).
- Task 12 committed `docs/evidence/px8/dev-12-mutation/runs/saved/*.saved`, whole-source copies (about 5000 lines). Not removed in a task commit; flagged for the slice CR.

Next: Task 13 (DeepSeek, brief `.devrun/px8/briefs/dev-13.md`).
