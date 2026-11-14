# Fix 1 — finding 4 (minor): legacy launch fixtures must not inherit `CLAUDE_CONFIG_DIR`

Finding: `docs/evidence/pf/cr-2-sol.md` finding 4 (= Terra first-pass finding 2); accepted in
`docs/evidence/pf/cr-2-pm-answers.md` ("remove it in both fixture environments; add the regression subcase from
first-pass finding 2").

## Cause

`tests/test_seat_runs_process.py` (`env()`/`seat()`) and `tests/test_seat_actor.py` (`env()`) built the child
environment with `dict(os.environ)` and never removed `CLAUDE_CONFIG_DIR`. With a caller value pointing anywhere
other than the fixture HOME's `.claude`/`.claude-b`, PF's P2 account binding refused before the intended
assertion ran; the process test's `test_s11_spawn_errors` then failed `2 != 127`. The gate only looked green
because it was run under `env -u CLAUDE_CONFIG_DIR`, which is not fixture isolation.

Reproduced on the pre-fix tree (this run, before the change):
`env HOME=$TMPDIR/f7home3 CLAUDE_CONFIG_DIR=$TMPDIR/nonexistent-caller-profile python -B -m unittest discover
-s tests -t tests -p test_seat_runs_process.py` → `Ran 12 tests`, `FAILED (failures=1)`,
`FAIL: test_s11_spawn_errors … AssertionError: 2 != 127 … anjir: seat-run: pf: P2: unsupported Claude account
directory …/nonexistent-caller-profile` (`.devrun/pf/dev/f4-repro-process.*`).

## Fix

- `tests/test_seat_runs_process.py:93-104` — `env()` pops the inherited `CLAUDE_CONFIG_DIR` before per-case
  overrides; `seat()` now builds its environment through `env()` instead of duplicating the copy (so the
  isolation applies to both launch paths).
- `tests/test_seat_actor.py:182-193` — `env()` pops the inherited `CLAUDE_CONFIG_DIR` before per-case overrides.
- A case that tests account binding still sets its own value explicitly (`--env CLAUDE_CONFIG_DIR=…` in the
  recorder tests, `child_env=` here); no account-binding assertion was removed.

## Regression subcase (first-pass finding 2)

`tests/test_seat_runs_process.py::ProcBase.test_s11_spawn_errors`, new subTest
`inherited foreign config-dir is isolated`: with `CLAUDE_CONFIG_DIR` patched to a nonexistent caller profile, a
formerly successful Claude launch spawns (exit 0, `kind=executed`, `account=a`, log `OK`) instead of refusing.

Red/green with a foreign caller value:

- Red (fixture pops removed, `F4-red.err`): `Ran 12 tests`, `FAILED (failures=1)`,
  `AssertionError: 2 != 127 : … no actor recorded` (the missing-Claude case reached P2 instead of the spawn
  error). Restored byte-equal by `cmp` (`F4-red.cmd`), green rerun `Ran 12 tests`, `OK` (`F4-green.err`).
- Focused probe of the new subcase alone (`probe_f4.py`, run under a foreign `CLAUDE_CONFIG_DIR`):
  red `rc=2 kind=refusal account=None` with `AssertionError: 2 != 0` (`F4b-probe-mutant.out`); after restore,
  green `rc=0 kind=executed account=a`, `OK` (`F4b-probe-rerun.out`).

## Green with a foreign caller value

- `f4-green-process-foreign.err` — `test_seat_runs_process.py` with
  `CLAUDE_CONFIG_DIR=$TMPDIR/nonexistent-caller-profile`: `Ran 12 tests in 16.251s`, `OK`.
- `f4-green-actor-foreign.err` — `test_seat_actor.py`, same value: `Ran 6 tests in 3.148s`, `OK`.

## Full suite without `env -u`, with an empty `TMPDIR` config-dir

`f4-suite-with-cfgdir.err` —
`env CLAUDE_CONFIG_DIR="$TMPDIR/empty-cfg" /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests`
(no `env -u`, `$TMPDIR/empty-cfg` an existing empty directory): `Ran 835 tests in 224.378s`, `OK`.
