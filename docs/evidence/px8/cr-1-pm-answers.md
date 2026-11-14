# PX8 Task 1 code review round 1: pm answers (2026-10-19, 06:15 WIB)

Review: Kimi K3, seat `code-review`, report `cr-1-kimi.md`, verdict `OK`, minors 1-3; own suite `Ran 820`, `OK`; frozen items 15/15. Developer: DeepSeek V4.1 Flash (differs). Diff `ba9b90c..72efd6e`.

1. **Minor, accepted as a record correction.** Answer F3 means the `_apply_schema` function body is read-only for Task 1; the new statements appended to `SCHEMA` (plan line 58) do reach it. Both callers run under `BEGIN IMMEDIATE` and the statements are `IF NOT EXISTS`; no code change.
2. **Minor, accepted, fixed in the next developer run.** The `installed-v2` subtest of `test_s16_connect_adds_table` (`tests/test_seat_runs.py:50-57`) uses the bare 18-column fixture. The PX8 Task 2 brief starts with a test-only change: reuse the full historical v2 shape (`projects`/`sessions`) from `tests/test_seat_reports.py`.
3. **Minor, accepted (pm evidence fix).** Mutation summaries are committed in `docs/evidence/px8/dev-1-mutation/` (manual edits `SUMMARY-final.jsonl`, mutmut results for `db` and `seat_runs`, F1 green summary); full logs kept in the worktree under `.devrun/px8/dev-1/`.

Task 1 closed. Next: Task 2 development (plan revision 5).
