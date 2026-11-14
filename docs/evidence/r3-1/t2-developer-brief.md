# R3.1 Task 2 brief (code-writer)

writable-root: /Users/user/work/worktrees/anjir/r3-1
Rules: docs/process.md §2.6.

Temporary files go under the TMPDIR of your environment.
Operator paths (references, not writable grants):
operator .devrun/r3-1/: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/
operator facts: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/facts/
stored brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/t2.md
For a developer seat these operator paths lie inside writable-root and stay writable by path; operator ownership there is procedural, not a sandbox guarantee.

Work only inside the writable root. Perform no git writes (no commit, no checkout, no stash, no reset). Install nothing. Do not read or write the live ledger `~/.anjir`; tests use temporary databases only. Headless commands that could wait for input use `< /dev/null`. Ask nothing; nobody will answer.

## Task

Implement Task 2 of `docs/plans/2026-11-04-anjir-r3-1.md` ("Status read fields, labels and safe age filtering"), exactly as that section, its Global Constraints, its Baseline and gates section and its Mutations rows for Task 2 (M2) say. Read before writing: the Task 2 section; spec `docs/specs/2026-11-04-anjir-r3-1-design.md` requirements R1, R2, R16 and AC1 to AC3; `anjirlib/core/views.py`, `anjirlib/api/ops_views.py`, `anjirlib/core/occupancy.py` (`project_key`), `tests/test_office_api.py`, `tests/test_views.py`.

Binding additions from the plan review (they win over the plan where they differ):
- Existing assertions you may update, and only these: the status key sets at `tests/test_office_api.py:445-450`, the row comparison at `tests/test_office_api.py:452-458` (exclude `actor_id` there as `last_seen` is excluded), and the `StatusInput` literal at `tests/test_ui.py:994-995`. No other existing assertion, fixture (`PinFixture`, `RichFixture`) or golden file changes; the old named dead session and the old eligible message go into a new fixture or subclass in new tests.
- The project map is computed in a new pure-read helper (for example `views.project_labels(conn)`) from its own query over all `sessions` rows plus `projects`, called from the `status` operation only. Never derive it from `session_status_rows` rows or its metadata.
- Mutation class (b) applies to these modules (their test files spawn subprocesses, docs/process.md §2.3): run the plan's M2 mutation rows by hand (apply each mutation, run the named test, confirm it fails, revert) and record each row's command and result; no mutmut.

Files you may change: `anjirlib/core/views.py`, `anjirlib/api/ops_views.py`, `tests/test_office_api.py`, `tests/test_views.py`, `tests/test_cli.py` (new tests only), `tests/test_ui.py` (the one literal above), `ui/src/api-types.ts` (generated only, by `python3 scripts/ui_types.py`). Checkpoints to `.devrun/r3-1/progress.md`, ambiguities (or `none`) to `.devrun/r3-1/plan-ambiguities.md` under a "Task 2" heading, mutation records to `.devrun/r3-1/t2-mutations.md`.

Order: write the failing tests first and run them red; implement; run the checks.

## Checks before you stop

Run from the writable root:
- `python3 -m unittest discover -s tests -t tests -p test_office_api.py`, then `-p test_views.py`, `-p test_cli.py`, `-p test_ui.py`: all green.
- `python3 scripts/ui_types.py` twice: the second run leaves `ui/src/api-types.ts` unchanged.
- `python3 -m unittest discover -s tests -t tests` full suite green; report the `Ran N` line and the result line verbatim.
- `anjir status` text output is unchanged: the existing CLI pins pass untouched.

Report: files changed, each command's summary line, the M2 mutation table, anything you could not do. Final line: `OK` or `blocked: <reason>`.
