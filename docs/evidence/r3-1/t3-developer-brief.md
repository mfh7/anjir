# R3.1 Task 3 brief (code-writer)

writable-root: /Users/user/work/worktrees/anjir/r3-1
Rules: docs/process.md §2.6.

Temporary files go under the TMPDIR of your environment.
Operator paths (references, not writable grants):
operator .devrun/r3-1/: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/
operator facts: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/facts/
stored brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/t3.md
For a developer seat these operator paths lie inside writable-root and stay writable by path; operator ownership there is procedural, not a sandbox guarantee.

Work only inside the writable root. Perform no git writes (no commit, no checkout, no stash, no reset). Install nothing. Do not read or write the live ledger `~/.anjir`; tests use temporary databases only. Headless commands that could wait for input use `< /dev/null`. Ask nothing; nobody will answer.

## Task

Implement Task 3 of `docs/plans/2026-11-04-anjir-r3-1.md` ("Inbox age counts and server party kinds"), exactly as that section, its Global Constraints, its Baseline and gates section and its Mutations row for Task 3 (M3) say. Read before writing: the Task 3 section; spec `docs/specs/2026-11-04-anjir-r3-1-design.md` requirements R3, R16 and AC2, AC4; `anjirlib/core/views.py` (`unanswered_data`, and Task 2's `age_days` and `session_status_rows` metadata pattern, already committed at `1efccdc`), `anjirlib/api/ops_views.py` (the `inbox` operation and Task 2's `status` validation), `tests/test_office_api.py`, `tests/test_views.py`, `tests/test_cli.py`.

Task 2 is committed. Reuse its validation (`views.age_days`) and its keyword-only `metadata=None` side-map pattern; do not change Task 2's behaviour or tests.

Binding additions from the plan review (they win over the plan where they differ):
- Existing assertions you may update, and only these: the inbox key sets in `tests/test_office_api.py` (the constants `BLOCK_KEYS`, `PENDING_KEYS`, `UNANSWERED_KEYS` near line 388 and the inbox key-set assertions of the inbox test near lines 585-600, which the plan review cited as `:580-649` before Task 2 shifted them), and the inbox schema literal(s) in `tests/test_ui.py` that the regenerated `ui/src/api-types.ts` changes. No other existing assertion, fixture (`PinFixture`, `RichFixture`) or golden file changes; old pending messages and new party-kind cases go into a new fixture or subclass in new tests.
- Mutation class (b) applies to these modules (their test files spawn subprocesses, docs/process.md §2.3): run the plan's M3 mutation rows by hand (apply each mutation, run the named test, confirm it fails, revert) and record each row's command and result; no mutmut. Restore from saved bytes, never via git. Run a mutation script with `python3 -u` so its log shows progress.

Files you may change: `anjirlib/core/views.py`, `anjirlib/api/ops_views.py`, `tests/test_office_api.py`, `tests/test_views.py` and `tests/test_cli.py` (new tests only), `tests/test_ui.py` (the inbox schema literal(s) above), `ui/src/api-types.ts` (generated only, by `python3 scripts/ui_types.py`). Checkpoints to `.devrun/r3-1/progress.md`, ambiguities (or `none`) to `.devrun/r3-1/plan-ambiguities.md` under a "Task 3" heading, mutation records to `.devrun/r3-1/t3-mutations.md`.

Order: write the failing tests first and run them red; implement; run the checks.

## Checks before you stop

Run from the writable root:
- `python3 -m unittest discover -s tests -t tests -p test_office_api.py`, then `-p test_views.py`, `-p test_cli.py`, `-p test_ui.py`: all green.
- `python3 scripts/ui_types.py` twice: the second run leaves `ui/src/api-types.ts` unchanged.
- Do NOT run the full suite: the pm runs it outside the sandbox (in this sandbox `test_sync` fails on `mktemp` for an environment reason, proven in Task 2).
- `anjir inbox` / unanswered CLI text output is unchanged: the existing CLI pins pass untouched.

Report: files changed, each command's summary line, the M3 mutation table, anything you could not do. Final line: `OK` or `blocked: <reason>`.
