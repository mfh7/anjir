# PX8 Task 14 gate, with Fix 14b (pm, 2026-10-21 23:19 WIB)

Developer: DeepSeek V4.1 Flash (`dsf-dev-px8-14`, run `r-5b4d5b26df77`, 100.2 min, exit 0) from `b2405c2`. Commits `23f64e3` feat (query project slice containment from ledger), `89f3116` and `834bb1a` docs (mutation evidence, recorded choices and re-recorded anchors), `50b1bca` docs (report); report `dev-14-deepseek.md`, verdict `OK`, `Ran 858`, `OK` foreground and as a background job, M25 + M17 35/35 killed (three first-pass survivors closed by subtests: report cutoff edge, CLI exit code, CLI marker ordering), loops 30/30 x2. `seat_reports.py` and `cli/main.py` are class (b) for Task 14 (no mutmut row; the class (a) table covers `db.py`/`seat_runs.py`, unchanged).

Product change for the slice code review: `seat_reports.containment(conn, *, project_id, slice, since)` and `containment_main(*, root, slice, stamp)` (+303 lines in `anjirlib/core/seat_reports.py`), CLI `anjir containment --root ROOT --slice SLICE --stamp FILE` (+10 lines in `anjirlib/cli/main.py`). The shell scripts stay on the old interface until Task 15.

## First gate (head `50b1bca`)

Loop scope (rule 61): product `seat_reports.py`, `cli/main.py`; tests `test_containment.py`, `test_seat_reports.py`. No runner/cancel product code: no s14 loop.

- Mac (TMPDIR `/private/tmp/px8-g14`, `ANJIR_CLAUDE_COMMAND` inherited on purpose): `Ran 858 tests in 363.392s`, `OK`; 60/60 loops.
- VPS (`~/tmp/px8-gate-14/`, TMPDIR `/tmp/px8-g14`): `Ran 858 tests in 414.194s`, `FAILED (failures=7, skipped=2)`; both files 30/30 failed; frozen OK. Failing subtests: `test_containment` `test_non_directory_inputs_exit_2` (`error='cli-parser'`), `test_root_and_scratch_descendants_are_allowed` (5 query subtests, `result=fail` for a `backend=mac-seatbelt` run with no reports), `test_seat_reports.MacTest.test_late_reports`. Cause: fixture rows carried `mac-seatbelt`, and on Linux the query judges them wrong-host (spec §12 fail=1); the CLI child did not see the in-process seam patch. Same defect class as Fix 12c -> Fix 14b.

## Fix 14b (Terra, `terra-dev-px8-14b`, run `r-48475a5de930`, 27.1 min, `d9ecdf4`)

Test-only (`tests/test_containment.py` +42/-4, `tests/test_seat_reports.py` +4/-1): fixture rows take their backend from the product seam (`BACKEND_PLATFORM` + `_containment_platform`), the CLI subtest probes the seam in a child interpreter and seeds its row to match, the Mac recorder carrier pins `_containment_platform` to `darwin`; the fixture ledger ignores an inherited `ANJIR_DB`. Forced-Linux run (`sitecustomize` setting `sys.platform`, reaching CLI children) green; fake `ANJIR_*` run green; mutation 35/35 killed, raw summary byte-equal to the committed one; suite 858 OK twice; loops 60/60. Report `dev-14b-terra.md`. Its `blocking` verdict named only its own `/private/tmp` comparison: the snapshot chained `ls` with `&&` and stopped at the absent `/private/tmp/anjir-ctl`, so the pre-existing `/private/tmp/anjir/s24` and `s29` (dated 2026-10-17) looked new and the absent `anjir-ctl`/`anjir-runner-501` looked removed; the pm checked the live state: nothing changed (rule 64).

## Regate (head `d9ecdf4`)

- Mac, fresh clone, TMPDIR `/private/tmp/px8-g14b`, `ANJIR_CLAUDE_COMMAND=/Users/user/.local/bin/claude-b` inherited on purpose (`env.txt`): `Ran 858 tests in 372.279s`, `OK`; `test_containment` and `test_seat_reports` 30/30 each (60/60 `rc=0`); `git status` clean; `/private/tmp` entries newer than the gate script: the gate TMPDIR and the harness `claude-501` directory only.
- VPS, bundle clone in `~/tmp/px8-gate-14b/`, TMPDIR `/tmp/px8-g14b`, no `ANJIR_CLAUDE_COMMAND`: `Ran 858 tests in 416.904s`, `OK (skipped=2)`; same two files 30/30 each (60/60 `rc=0`); both files OK with fake `ANJIR_CLAUDE_COMMAND`/`ANJIR_DB`/`ANJIR_SEAT_RUN`; Task 14 mutation driver on Linux: 35/35 `killed`, 35 `restore_equal=True`; `verify_frozen_items.py` `OK: 15 frozen items byte-identical to e0129c1`; `git status` clean; no `/tmp/anjir-*` entry newer than the gate script.

## `/private/tmp/x`

An empty directory `/private/tmp/x` (`drwxr-xr-x user`, created 21:19:52) appeared while the Task 14 seat ran `test_containment` (21:19:50-53). The seat moved it into its TMPDIR and back to "prove" ownership and ran other test files; that is a brief breach (rule 64). The pm reran `test_containment` at `23f64e3` and at `50b1bca` under `sandbox-exec` with a deny on `/private/tmp/x`, once with a scratchpad TMPDIR and once with a seat-shaped `/private/tmp/px8-r14`: `Ran 18`, `OK` both times, no denial, no `x` created beside either TMPDIR. Not attributable to Task 14's tests; owner unknown; left in place.

Next: Task 15 (DeepSeek, brief `.devrun/px8/briefs/dev-15.md`).
