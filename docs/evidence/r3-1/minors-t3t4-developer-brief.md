# R3.1 review-minors brief (code-writer): Task 3 review 1 and Task 4 review 1

writable-root: /Users/user/work/worktrees/anjir/r3-1
Rules: docs/process.md §2.6.

Temporary files go under the TMPDIR of your environment.
Operator paths (references, not writable grants):
operator .devrun/r3-1/: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/
stored brief: /Users/user/work/worktrees/anjir/r3-1/.devrun/r3-1/briefs/minors-t3t4.md

Work only inside the writable root. Perform no git writes (no commit, no checkout, no stash, no reset). Install nothing. Do not read or write the live ledger `~/.anjir`; tests use temporary databases only. Headless commands that could wait for input use `< /dev/null`. Ask nothing; nobody will answer.

Another developer run (Task 5) works in this same tree at the same time on `anjirlib/api/http.py`, `scripts/ui_checks.py`, `tests/test_ui.py`, `ui/**` and `anjirlib/ui/static/**`. NEVER read-modify-write, format or touch those files. Ignore their uncommitted diff; it is not yours.

## Task

Apply these accepted minor findings (pm dispositions in the 2026-11-05 rows at the end of `docs/decisions.md`; reports `docs/reviews/r3-1-t3-review-1.md` and `docs/reviews/r3-1-t4-review-1.md`). Behaviour does not change; these are a docstring, comments and test hygiene. Every test that passes today still passes and tests the same property.

From Task 3 review 1:
- T3-1: add one sentence to the `party_kinds` docstring in `anjirlib/core/views.py`: kinds on the CLI path (callers that pass no `seats`) are not authoritative; the `inbox` operation's kinds are.
- T3-2: add a comment in `test_r31_party_kind_values` (`tests/test_office_api.py`) that the alias row tests display canonicalization and `test_r31_party_kind_is_a_pure_function_of_the_displayed_party` (`tests/test_views.py`) owns `seat_names.canonical`.
- T3-4: hoist the three identical `inbox()` helpers of `InboxAgeFixture`, `InboxBoundaryFixture`, `InboxPartyFixture` into one small mixin; in `test_r31_over_http_schema_hidden_old_and_400` use `self.HIDDEN_7` instead of `self.OLD + 2` (check they are equal first); remove the stray double blank line before `test_r31_boundary_population_is_kept_beside_the_capped_head`.

From Task 4 review 1:
- T4-1: in `test_r31_all_three_reads_keep_the_read_token_write_and_pi_boundaries`, replace `{} if name != "competence" else {}` with `{}`, and add a comment on the `/v1/send` line that it re-asserts the existing reader-token write refusal.
- T4-2: in `test_r31_actor_filter_filters_rows_only`, build the `show_report` model map from `config.effective(self.conn, None)["actors"]` (not from the body under test), and drop the trailing assertion after the loop that repeats a subtest.
- T4-3: in `tests/test_views.py` near lines 865-866 keep only the indented `"  named-olddead"` assertion.

Files you may change: `anjirlib/core/views.py` (docstring only), `tests/test_office_api.py`, `tests/test_views.py`. Checkpoints to `.devrun/r3-1/progress.md` under a "Review minors T3/T4" heading (append).

## Checks before you stop

Run from the writable root:
- `python3 -m unittest discover -s tests -t tests -p test_office_api.py`, then `-p test_views.py`, `-p test_cli.py`: all green, with the same test counts as before your change (record before and after).
- One mutation spot check for T4-2: save the file's bytes first, then temporarily change a `model` in the `actors` list built by `competence_rows` in `anjirlib/api/ops_records.py`, run `-p test_office_api.py`, confirm a failure, restore from saved bytes (never via git), confirm identical bytes and green.
- Do NOT run the full suite: the pm runs it outside the sandbox.

Report: files changed, each command's summary line (before/after counts), the mutation spot check, anything you could not do. Final line: `OK` or `blocked: <reason>`.
