# PX8 plan review (Sonnet 5.5) round 2

I read the plan in full, the pr-1 and dr-1 reports, the pm answers, spec revision 4 §3–§17, and the cited code. The only command I ran was `traceability.py`, which printed `OK: 20 requirements, 20 criteria, 20 tasks`. The count arithmetic holds: 2+5+3+1+4+6+6+3+1+3+1+4+1 = 40, with cumulative totals 820, 825, 828, 829, 833, 839, 845, 848, 849, 852, 853, 857, 858.

## Round-1 and dry-run findings

| Finding | Resolved? | Plan line |
| --- | --- | --- |
| R1-1 Task 4 depends on Task 3 | Yes. Serial 3→4, one count of 829. Line 30 still carries a stale "2 → 3 → 4" sentence (finding 12). | 82–92, 30 |
| R1-2 Claude status hash | Yes. A run-independent `deployment_policy_hash` is separate from the ledger hash, with a ready/false/absent/malformed/stale matrix and M28. | 65, 135, 137, 253, 363 |
| R1-3 Production call chain | Yes. Callers, order and M27 are named. | 137, 182–184, 362 |
| R1-4 Unlisted `/tmp` sockets | Yes. Five sites are migrated, skips are removed, and an audit step is added. Findings 5 and 6 below are new problems with the same migration. | 159–162, 355 |
| R1-5 PM gate until cutover | Yes. The pinned master gate/containment pair is run from the worktree root. `scripts/gate.sh:13-17,54-58` confirms root comes from cwd and containment from `dirname`. | 30 |
| R1-6 Mutation classification | Resolved as a classification. The `db.py` scope is a new problem (finding 4). | 296–307 |
| R1-7 Task 8 split | Yes, as the pm accepted: 848, 849 and 852. | 129–163 |
| R1-8 Test uid and endpoint | Yes. | 225–228, 263 |
| R1-9 Release tag | Yes. | 291 |
| R1-10 Injected capability probes | Yes. | 91 |
| R1-11 Decision-row range and M IDs | Yes. `docs/decisions.md` has 376 rows. | 9, 40–44 |
| R1-12 Disposable-install authorization | Yes. | 225, 227 |
| DR F1 | Yes, with a caveat (finding 2). `connect()` has no v2 branch today (`db.py:351-390`). | 50, 53, 335 |
| DR F2, F3, F4, F5, F6, F7, F8, F9 | Yes. | 50, 52–53, 335, 337 |

## New findings

**1. Major. Task 1's `executed_predicate` breaks read-only readers on an un-migrated ledger** (line 53)
- The plan keeps a `kind`-absent fallback only in `report_data`. It also puts the predicate into `guard_rules`, `open_run_counts` and `stale_open_runs`.
- `doctor` falls back to `db.connect(readonly=True)` (`cli/main.py:575`). It then calls `occupancy.py:995` → `stale_open_run_findings` → `stale_open_runs`.
- `roster_data` (`roster.py:193`) calls `open_run_counts`.
- Read-only `connect` accepts a v2 ledger without migrating it (`db.py:339-349`, `_readonly_guard`).
- After the upgrade, before any read-write connect, those calls raise `no such column: kind`.
- Fix: give those three functions the same absent-column fallback as `report_data`, with subtests on a kind-less read-only ledger. Extend M3 to cover it. M3 currently names only the metrics fallback.

**2. Major. The new v2 `_apply_schema` call has no lock or re-check** (lines 53, 335)
- The v0 path runs `_apply_schema` inside `BEGIN IMMEDIATE` with a re-read of the version (`db.py:310-319`). The plan's v2 call runs bare.
- `_apply_schema` does a `PRAGMA table_info` check and then `ALTER TABLE ADD COLUMN` (`db.py:293-302`).
- At upgrade, the CLI, hooks and the runner threads connect at the same moment. Two connectors both see a column missing, and the second raises `duplicate column name`. That exception propagates out of `connect()` (`db.py:376-378`).
- Fix: run the v2 apply under `BEGIN IMMEDIATE` and re-check inside it. Add a two-connection concurrent-first-connect subtest and an M1 edit that drops the lock.

**3. Major. Leaving `context_pointers` unfiltered creates a permanent "run-log-missing" finding for every refusal row** (line 53; `occupancy.py:868-872,878-891,996`)
- The plan says to leave the context-pointer listing unchanged.
- That listing emits a run-log pointer for every `seat_runs` row. `context_pointer_warnings` then reports "run log missing" whenever the file is absent.
- Refusal rows are ended before the log is created, because the runner opens the log O_EXCL only before launch (spec §3).
- Every guard, `sandbox-unavailable` or `claude-vps-unavailable` refusal therefore adds a permanent `run-log-missing` finding to `doctor`.
- The plan also never says what a PM row stores in the NOT NULL `log` and `command` columns (Task 12, line 184).
- Fix: skip refusal and PM-session rows in the run-log existence warning, or filter the pointer list by kind. Pin the PM row's `log` and `command` values. Add a test.

**4. Major. The `db.py` mutmut scope cannot meet the plan's own gate** (lines 298, 302)
- `db.py` is 418 lines, including `restore`, snapshot and checkpoint code.
- `tests_dir` is `tests/test_seat_runs.py` only. Its tests for that code live in `test_db.py`, `test_snapshot_so.py` and `test_migration_so.py`.
- `test_db.py` builds git fixtures, which makes it class (b). Hundreds of survivors in unrelated functions cannot be killed by `tests_dir`.
- The plan also says "no blanket exemption for old code", so Task 1 cannot reach a clean mutmut result.
- Fix: state that survivors outside the changed functions are recorded as "not exercised by `tests_dir`" and listed individually for the reviewer. Alternatively, add the in-process files to `tests_dir` after checking each one.

**5. Major. Task 3's native tests cannot run inside a seat, yet Task 16 expects 858 OK from the in-seat suite** (lines 76–78, 241; spec AC5)
- `test_self_test` asserts a real `EPERM` from the actual compiled grants. `test_mac_completion` drives the backend.
- Line 76 injects only the census, clock and signals. It does not say the backend is injected.
- Inside a seat, a nested `sandbox-exec` fails. Task 9 says "never try to start nested sandbox-exec" and Task 4 injects everything, but Task 3 does not.
- Task 16's in-seat run (858 OK, no native skips on the own host) and AC20 therefore fail at these tests.
- Fix: inject the backend, as in Task 4 line 91. Verify real `EPERM` only in Task 16. Do the same for the VPS `self_test` extension.

**6. Major. The area, control and profile roots are fixed `/private/tmp` paths with no test seam** (lines 136, 159, 64)
- `allocate_area(project_id, run_id, platform)`, `mac_profile` and the `self_test` control paths have no root parameter. The spec fixes `/private/tmp/anjir/<p8>/<run>/seat.sb` and `/private/tmp/anjir-ctl/<run>` (§6, §14).
- `test_area_lifecycle` (exclusive mkdir, ownership and 0700 checks), the M9 provisioning checks and the Task 8 area/profile equality assertion all need a real filesystem.
- Before cutover, regular files written there trip the pinned master containment scan. It flags user-owned files under `/private/tmp` newer than the stamp (`containment.sh`, `find "$tmp" … -type f -newer`).
- After cutover, the parent directories are read-only inside a seat, so the suite fails for the same reason.
- Fix: name an injectable temp and control root (parameter or documented seam) for those tests, rooted under TMPDIR.

**7. Major. Socket paths can exceed the AF_UNIX limit under the pm-provisioned TMPDIR** (lines 32, 123, 162)
- Line 32 makes TMPDIR any pm-provisioned absolute path. The dry run's was 111 characters.
- Task 7 binds "disposable socket endpoints", and Task 10 uses "short mkdtemp under TMPDIR" outside a seat.
- On Mac the limit is about 104 bytes. A 111-character TMPDIR cannot hold any socket, and Task 10 removes the `PermissionError` skips (line 162).
- The old tests used `dir="/tmp"` for exactly this reason (`test_pi_adapter.py:132-137`).
- Fix: cap TMPDIR length in the command convention for Tasks 7–10, or give the fixtures a short fallback root. State which one.

**8. Major. The plan never says how commits reach the VPS or which host runs the developer seat** (lines 49, 85, 247)
- Tasks 4, 16 and 17 are VPS-hosted. Tasks 1, 2 and 5–15 say "both".
- The branch has one linear history with one pm commit per task.
- No step moves a commit to the VPS clone, or says whether a push or bundle is used.
- Any push or `scp` to the VPS is an outward action that needs the user's authority. Line 278 says "No network operation before user's authority".
- Fix: name the transfer mechanism, who runs it, and the authority it needs.

**9. Minor. The Task 8 refusal assertions name a CLI message before the CLI switch** (line 135 vs 148)
- `test_refusal_rows` asserts that unreachable storage prints exactly `anjir: seat-run: refusal not recorded: …` and returns status 2.
- The CLI only switches in Task 9. In Task 8 the only client is `request_run` (Task 7).
- Fix: name which component prints the message, or move that assertion to Task 9.

**10. Minor. Task file lists do not match the steps**
- Task 10 (line 157): "Extend `test_harness_options` … by subtests" and M6 name `test_seat_sandbox`. Neither the file list nor the run list includes it.
- Task 12 (line 180): the step extends `test_runner_reuse` and runs `U test_seat_runner.py`, but the file list omits `tests/test_seat_runner.py`.
- Task 14 (line 203): the run list includes `test_seat_reports.py`, but the file list omits it.

**11. Minor. Task 3's "marker follows emptiness" has no marker function to test** (line 76)
- `marker_probe` is defined only in Task 4 (line 90). Task 3's test can only assert the `complete_mac` return.
- Fix: say that Task 3 asserts only the return and the order flags.

**12. Minor. Stale sequencing sentence** (line 30)
- "Tasks run serially on one branch: 2 → 3 → 4" is a leftover from the parallel wording in revision 1. Replace it with the full order.

**13. Minor. The QA start path for the test runner is unstated** (lines 227–229, 249)
- `seat-run` never starts a runner, and only `pm-launch` calls `ensure_runner` (line 124).
- The `host_probe` driver does not say whether it starts the test runner through `pm-launch` or the daemon module.
- Fix: name the command, with `HOME=$QA_HOME`.

**14. Minor. Mutmut stats for four classes are measured too late** (lines 298, 306–307)
- The dry run covers Task 1 and the Task 8 boundary, so it measures only `db.py` and `seat_runs.py`.
- `refresh.py`, `handoffs.py`, `outbox.py` and `context.py` first meet mutmut in Tasks 2 and 11. `tests/support.py` runs a subprocess probe at import (`:273`), so a stats failure there blocks a developer seat mid-task.
- Fix: add a stats-only check of those four modules to the dry run.

## Facts I could not verify
- Mutmut stats success for any listed module. No scratch run was made.
- Discovery of exactly 818 tests on the merged base. DeepSeek measured 818 and 820 in dr-1.
- Native behavior: Seatbelt precedence, `sandbox_check` flags, bwrap 0.12.0, strace `-A`, `execve` and `-s 4096`. The plan calls them unspiked.
- SO2a overlap with the listed targets. SO2a is not available for diff.
- That the frozen scanners (`verify_frozen_items.py`, `test_f9_whole_suite_patch_target_scan`) accept the `encode_cwd` rename and the retargeted patches.
- Whether `.devrun/px8/pm-master-gate` bytes equal `git show 78a0734:` output. I only confirmed that `78a0734` exists and that `plan-2/master-gate.sh` is present.
- The Mac and VPS hosts, the installed tool versions and the live `~/.anjir` state.

blocking: Task 3's real-backend tests and the fixed `/private/tmp` area/control roots (no test seam) make the in-seat suite (Task 16, AC14, AC20) and the pinned master containment gate unreachable (findings 5 and 6). Task 1 breaks read-only `doctor` and roster on an un-migrated ledger, and its unlocked v2 migration races on first upgrade (findings 1 and 2).
