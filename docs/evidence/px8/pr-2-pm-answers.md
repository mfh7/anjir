# PX8 plan review round 2: pm answers (2026-10-18, written 18:15 WIB)

Reviewer: Sonnet 5.5 (`claude-sonnet-5-5`, plan mode, report on stdout), seat `plan-review`, run `r-ce1ec26d5d24`, log `.devrun/px8/pr-2.md`. Verdict `blocking` (findings 1, 2, 5, 6), majors 1-8, minors 9-14. All 21 round-1 and dry-run-1 findings resolved. Report: `pr-2-sonnet.md`. Plan revision 2 `b4440e9` (sha256 `e1c4cfa2…4081`), author Sol.

pm checks before answering: finding 1, `doctor` falls back to `db.connect(readonly=True)` (`anjirlib/cli/main.py:572-575`) and read-only `connect` runs only `_readonly_guard`, no migration (`anjirlib/core/db.py:336-349`); finding 3, `context_pointer_warnings` exists (`anjirlib/core/occupancy.py:878`).

1. **Blocking, accepted.** `guard_rules`, `open_run_counts` and `stale_open_runs` get the same `kind`-absent fallback as `report_data`, with subtests on a kind-less read-only ledger; M3 covers each fallback.
2. **Blocking, accepted.** The v2 `_apply_schema` call runs under `BEGIN IMMEDIATE` with a re-read inside; add a two-connection concurrent-first-connect subtest and an M1 edit that drops the lock.
3. **Major, accepted.** Refusal and PM-session rows are excluded from the run-log existence warning (or the pointer list filters by kind; the plan picks one); the plan pins the PM row's `log` and `command` values; add a test.
4. **Major, accepted; merged with dry-run F4, F9, F10 below.** One mutmut answer for Task 1: a working TOML, the carrier files that actually reach the changed functions, and an explicit rule for pre-existing survivors (listed individually as "not exercised by `tests_dir`" or a carry-over row, as the PX2 pilot did).
5. **Blocking, accepted.** Task 3 injects the backend as Task 4 does; real `EPERM` is verified only in Task 16; same for the VPS `self_test` extension.
6. **Blocking, accepted.** Name an injectable area, control and profile root for tests, rooted under TMPDIR; production keeps the spec §6/§14 fixed paths.
7. **Major, accepted.** The plan states one: a TMPDIR length cap in the command convention for Tasks 7-10, or a short fallback root in the socket fixtures; with the reason.
8. **Major, accepted.** Name how commits reach the VPS clone, who runs the transfer, and that it needs the user's authority before the first VPS-hosted task (Task 4).
9. **Minor, accepted.** Name the component that prints the refusal message, or move the assertion to Task 9.
10. **Minor, accepted.** Fix the Task 10, 12 and 14 file lists.
11. **Minor, accepted.** Task 3 asserts only the `complete_mac` return and order flags.
12. **Minor, accepted.** Replace the stale "2 → 3 → 4" sentence with the full order.
13. **Minor, accepted.** Name the QA start command for the test runner, with `HOME=$QA_HOME`.
14. **Minor, accepted.** The next dry run adds a stats-only mutmut check of `refresh.py`, `handoffs.py`, `outbox.py` and `context.py` under the working TOML.

## Task 1 dry run 2 (DeepSeek V4.1 Flash, seat `developer-standard`, run `r-eee1e716dfbe`, 66 min)

Report `dr-2-deepseek.md`, verdict `blocking` (F4), F1 and F4 major, F2-F3 and F5-F12 minor. Raw outputs `.devrun/px8/facts/dr-2/` (`dry/`, `mutmut/`). Measured: input hash matches revision 2; baseline `Ran 818 tests` OK; after Task 1 `Ran 820 tests` OK; frozen check OK; 48 hand mutations, 43 killed. Containment after the run: no seat file outside its copy (`find` since `dsf-dr2.start`, empty).

- **F4 blocking, accepted.** `tests/test_seat_runs.py` never calls `open_run_counts` or `stale_open_runs`, so under the plan's carrier line their mutants are `no tests` (17 and 9) and the M3 edits survive; carriers for `seat_runs.py` and `db.py` include `tests/test_seat_reports.py`.
- **F9 minor, raised to the same answer as F4.** The plan's literal `[tool.mutmut]` lines fail stats (`ModuleNotFoundError: No module named 'anjir'`, also on the untouched PX2 pilot module); the plan states the measured working form `paths_to_mutate = ["."]` + `only_mutate = [...]`.
- **F10 minor, accepted with review finding 4.** About 170 pre-existing survivors in `db.py`/`seat_runs.py` are not Task 1's; the plan says how they are handled.
- **F1 major, accepted.** Insertion point `db.py:363-369` (the branch after `if version == SO_SCHEMA_1:`), `_apply_schema` at `db.py:288-301`.
- **F2, F3, F5, F6, F7, F8, F11, F12 minor, accepted** as written in the report (columns appended inside the one `seat_runs` CREATE; name the index and filter `origin='c'`; drop the false SCHEMA-only survival parenthetical; "stays 2" only for the v2 fixture; seed old and new open rows plus `roster.toml`, assert per-seat `runs`; split M2/M3 per task; note the +127-line subtest growth; anchor `seat_runs.py` ranges at function heads or by name).

Next: plan revision 3 by Sol on review round 2 findings 1-14 and dry-run-2 F1-F12 (fit check first); then plan review round 3 (Sonnet stays eligible: round 2 was blocking) and dry run 3 of the revised Task 1 with the four-module mutmut stats check.
