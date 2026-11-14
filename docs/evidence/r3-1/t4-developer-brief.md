# R3.1 Task 4 brief (code-writer)

writable-root: /Users/user/work/worktrees/anjir/r3-1
Rules: docs/process.md §2.6.

Temporary files go under the TMPDIR of your environment.
Operator paths (references, not writable grants):
operator .devrun/r3-1/: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/
operator facts: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/facts/
stored brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/t4.md
For a developer seat these operator paths lie inside writable-root and stay writable by path; operator ownership there is procedural, not a sandbox guarantee.

Work only inside the writable root. Perform no git writes (no commit, no checkout, no stash, no reset). Install nothing. Do not read or write the live ledger `~/.anjir`; tests use temporary databases only. Headless commands that could wait for input use `< /dev/null`. Ask nothing; nobody will answer.

## Task

Implement Task 4 of `docs/plans/2026-11-04-anjir-r3-1.md` ("Configured actors alongside unchanged competence evidence"), exactly as that section, its Global Constraints, its Baseline and gates section and its Mutations row for Task 4 (M4) say. Read before writing: the Task 4 section; spec `docs/specs/2026-11-04-anjir-r3-1-design.md` requirement R4 and AC5; `anjirlib/api/ops_records.py` (`competence_rows` and the `competence` operation), `anjirlib/core/config.py` (`effective`), `tests/test_office_api.py` (`TestCompetenceOperation`).

Tasks 2 and 3 are committed; do not change their behaviour or tests.

Binding additions from the plan review (they win over the plan where they differ):
- Existing assertions you may update, and only these: the competence key-set assertions of `TestCompetenceOperation` in `tests/test_office_api.py` (near lines 282-345), and the competence schema literal(s) in `tests/test_ui.py` that the regenerated `ui/src/api-types.ts` changes. No other existing assertion, fixture (`PinFixture`, `RichFixture`) or golden file changes; new cases go into new tests or a new fixture/subclass.
- Mutation class (b) applies (the test files spawn subprocesses, docs/process.md §2.3): run the plan's M4 mutation rows by hand (apply each mutation, run the named test, confirm it fails, revert) and record each row's command and result; no mutmut. Restore from saved bytes, never via git. Run a mutation script with `python3 -u` so its log shows progress.

## Also in this run: Task 2 code-review minor fixes (pm dispositions, binding)

Report `docs/reviews/r3-1-t2-review-1.md` (in the tree). Apply after Task 4 is green, as a separate step:
- m1: normalise `cwd.rstrip("/")` before the plurality count in `project_labels` (the design note's "cwd normalization"; a lone `/` stays skipped). Add a new test fixture where normalisation decides the winner (e.g. `/a/repo` + `/a/repo/` against `/b/x` twice gives the `/b/x` label without normalisation, `repo` with it; choose counts so the outcome flips) and correct the comment at `tests/test_office_api.py` near line 965. Add one M2L row to the mutation record: remove the normalisation, the new test fails.
- m3: in `tests/test_views.py` near lines 861-862, assert `named-olddead` in the standup text too if standup lists that session for the window (check `standup_text` first; if standup never lists dead sessions, record that in the ambiguities and assert nothing); change the `OldLedgerFixture` docstring to "the age-filtered helper read".
- m4: remove the three unused pass-through keywords (`dead_older_than_days`, `now`, `metadata`) from `views.status_data`; no caller passes them.
- m5: rename the collision counter in `project_labels` (e.g. `uses`); skip an empty-string `project_id` alongside `None`.
- m2: no change.
Then rerun `-p test_office_api.py`, `-p test_views.py`, `-p test_cli.py`, `-p test_ui.py`.

Files you may change: `anjirlib/api/ops_records.py`, `tests/test_office_api.py`, `tests/test_ui.py` (the competence schema literal(s) above), `ui/src/api-types.ts` (generated only, by `python3 scripts/ui_types.py`); for the Task 2 fixes only, also `anjirlib/core/views.py` and `tests/test_views.py`. Checkpoints to `.devrun/r3-1/progress.md`, ambiguities (or `none`) to `.devrun/r3-1/plan-ambiguities.md` under a "Task 4" heading (append; never rewrite earlier headings), mutation records to `.devrun/r3-1/t4-mutations.md`.

Order: write the failing tests first and run them red; implement; run the checks.

## Checks before you stop

Run from the writable root:
- `python3 -m unittest discover -s tests -t tests -p test_office_api.py`, then `-p test_ui.py`: all green.
- `python3 scripts/ui_types.py` twice: the second run leaves `ui/src/api-types.ts` unchanged.
- Do NOT run the full suite: the pm runs it outside the sandbox.

Report: files changed, each command's summary line, the M4 mutation table, anything you could not do. Final line: `OK` or `blocked: <reason>`.
