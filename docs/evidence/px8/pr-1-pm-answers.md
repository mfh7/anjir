# PX8 plan review round 1: pm answers (2026-10-18, written 16:25 WIB)

Reviewer: Sonnet 5.5 (`claude-sonnet-5-5`, plan mode, report on stdout), seat `plan-review`, run `r-f97ba32dc91e`, 5.9 min, log `.devrun/px8/pr-1.md`. Verdict `blocking` (findings 1-4), 3 major, 5 minor. Report: `pr-1-sonnet.md`. Plan revision 1 `88c6fc7`, author Sol.

pm checks before answering: finding 3, `ensure_mac_recorder` appears once in the plan (`grep -c` = 1, its definition in Task 6); finding 4, `tests/test_adapters.py:71` and `tests/test_verdicts.py:167` bind AF_UNIX sockets under `/tmp` and are not in the plan's Task 8 migration list.

1. **Blocking, accepted.** Serialize Task 3 before Task 4; one linear branch, one count per task (§2.4); no pm-integrated parallel copies.
2. **Blocking, accepted.** The VPS Claude status file carries a run-independent policy hash (over the policy file or a placeholder expansion); the per-run `write_list_hash` stays in the ledger; Task 8 names tests for ready, false, absent and stale, and an M-row for `claude-vps-unavailable`.
3. **Blocking, accepted.** Name the production call chain: who calls `ensure_mac_recorder`/`register_database`, `complete_mac`, `complete_vps`, `marker_probe`, `vps_capabilities`, `ingest_trace`, `ingest_mac`, `recover_pm_sessions`, in a pinned order with a test and an M-row each.
4. **Blocking, accepted.** Add `tests/test_adapters.py:71` and `tests/test_verdicts.py:167` to the Task 8 socket migration with no count change; add a plan step that enumerates every suite write outside cwd, area and TMPDIR (spec §14 names three files; AC14/AC20 require the in-seat suite to pass on both hosts, so the plan covers every site); Task 14's no-skip expectation follows.
5. **Major, accepted.** State how the pm gates Task 13 and every later fix before cutover (pm-held copy of master `gate.sh` + `containment.sh` run against the worktree, or an earlier install); the plan picks one with evidence.
6. **Major, accepted.** Re-classify each module whose test file does not itself spawn, commit or drive tmux as (a) with exact `[tool.mutmut]` lines, or cite a stats-step failure per module kept (b); the dry run measures it on a copy.
7. **Major, accepted.** Split Task 8 into checkable tasks (runner validation and orchestration; CLI switch with fixture migration; Pi continuation, area and TMPDIR) with a count per task.
8. **Minor, accepted.** Name the uid Task 14 uses; Task 16 pre-checks that the endpoint belongs to the test home and is idle.
9. **Minor, accepted.** Name who creates the release tag and when; tag creation needs the same user authority as the push.
10. **Minor, accepted.** Strace capability checks are injected in unit tests and exercised natively only in Task 15.
11. **Minor, accepted.** Update the decision-row range (rows after 374 exist) and add M-row IDs to the Review Focus lines.
12. **Minor, accepted.** Task 14's disposable install carries the same authorization wording as Task 15.

Order: wait for the Task 1 dry run (`r-e4631b510ad6`, DeepSeek), then one plan revision 2 by Sol on both reports, then plan review round 2 (delta, non-Claude per rule `claude-after-ok` only if round 1 ends `OK`; round 1 is blocking, so Sonnet stays eligible) and a dry run.

## Task 1 dry run (DeepSeek V4.1 Flash, seat `developer-standard`, run `r-e4631b510ad6`, 31.4 min)

Report `dr-1-deepseek.md`, verdict `blocking` (F1), F2 major, F3-F9 minor; raw outputs `.devrun/px8/facts/dr-1/` (diff `dry.diff`). Measured: baseline `Ran 818 tests` OK; after Task 1 `Ran 820 tests` OK, matching the plan count. Containment after both runs: no seat file outside its copy.

- **F1 blocking, accepted.** `_apply_schema` is unreachable from `connect()` on a `user_version=2` ledger, so appending the §11 columns to SCHEMA/MIGRATIONS alone migrates nothing installed (measured: 16 columns and both tables absent after `connect()`). The plan names the `connect()` migration path and widens the `db.py` range.
- **F2 major and F3-F9 minor, accepted** as written in the report; plan revision 2 answers each by number.

Next: plan revision 2 by Sol on review round 1 findings 1-12 and dry run F1-F9; then plan review round 2 (Sonnet stays eligible: round 1 was blocking) and a dry run of the revised Task 1 plus the split Task 8 boundary.
