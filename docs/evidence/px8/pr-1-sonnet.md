# PX8 plan review (Sonnet 5.5) round 1

I read the spec, the plan, process §2.3–2.22 and the cited code. Nothing was run except `traceability.py` (exit 0, 20 requirements, 20 criteria, 18 tasks). The count arithmetic is correct: 2+5+3+1+4+6+6+7+1+4+1 = 40. The ACs, the 40 method names and the cited anchors match the tree. The findings below are the exceptions.

## Findings

**1. Blocking. Task 4 cannot stand alone and cannot run parallel with Task 3** (plan lines 82–92, 30)
- Task 4 says "Depends: 2 (may develop parallel to 3)" and gives a Task-2-only count of 826. Its first step says "Extend `test_self_test` (Task 3 integrated first for final gate)".
- It also says "Extend self_test for exact §7 binds" and adds `marker_probe` "shared with Mac". `test_self_test`, `self_test` and the Mac marker/drain path exist only after Task 3.
- Both tasks edit `seat_sandbox.py` and `test_seat_sandbox.py`. §2.4 allows one seat run and one pm commit per task on one linear branch, so "separate copies, pm integrates" is an unreviewed manual merge. No dry run or gate covers it.
- Fix:
  - Serialize 3 → 4 and drop the 826/829 dual counts.
  - Or move the `self_test` and `marker_probe` extensions into a task that depends on both.
  - The Mac drain half of `marker_probe` also needs the Task 6 recorder (see 3).

**2. Blocking. The VPS Claude status hash has no defined comparison** (lines 64, 137, 230; spec §7)
- Task 2 hashes the whole expanded dict, which includes `cwd`, `area` (it contains the run id) and `anjir_home`. The hash is therefore different for every run.
- Spec §7 and Task 8 refuse launch on an "absent/false/stale-hash" `claude-vps-status.json`. Task 15 writes it from "actual expanded deployment policy".
- As written, no per-run hash can equal the stored one. Either every VPS Claude launch is refused, or the check is silently skipped.
- Fix:
  - Define a separate run-independent hash for the status file, for example over the policy file or a placeholder expansion.
  - Keep the per-run hash for `write_list_hash` in the ledger.
  - Name a test for ready, false, absent and stale. Task 8's test list and M1–M26 have no row for `claude-vps-unavailable`.

**3. Blocking. Nothing starts the Mac recorder in production** (lines 112, 124, 161)
- `ensure_mac_recorder` is defined in Task 6 and never called anywhere in the plan (the plan text contains it only at line 112).
- Task 7 `ensure_runner`, Task 8's runner `main`, and Task 10 `pm_launcher.launch` ("bootstrap same-uid runner") do not start it. Spec §9 says the launcher starts one detached recorder.
- A+ makes missing reports non-gating, so every unit test and the containment query would pass while R10, AC7 and the Mac report rows stayed empty. Only the Task 14 `recorder` case could notice.
- Fix: wire `ensure_mac_recorder` and `register_database` into `ensure_runner` or `launch`, and assert it in `test_runner_reuse` or `test_pm_registration`. Add a mutation row for it.
- The same gap applies to other functions defined by the plan but not named in the Task 8 call chain: `complete_mac`, `complete_vps`, `marker_probe`, `vps_capabilities`, `ingest_trace`, `ingest_mac` and `recover_pm_sessions`. Task 8 says only "provision → self_test → Popen → complete → marker/drain → ingest". Name each call and pin the order (marker after emptiness, `ended_at` after marker) in a Task 8 test.

**4. Blocking. The in-seat suite fails on VPS at two unlisted `/tmp` socket sites** (Task 8 lines 140; spec §14, AC14)
- The plan fixes three `mkdtemp(dir="/tmp")` sites: `test_pi_adapter.py:137`, `test_send.py:351` and `test_pi_register.py:27`. Two more bind AF_UNIX sockets at `/tmp`: `tests/test_adapters.py:72` and `tests/test_verdicts.py:168`.
- Both catch only `PermissionError` and then skip. On Mac, Seatbelt gives EPERM, so they skip. The Mac run then reports `OK (skipped=2)`, contradicting the plan's "only foreign-platform native cases may skip".
- On VPS, `--ro-bind / /` makes `bind` fail with EROFS, which is an `OSError` and not a `PermissionError`. Both tests error.
- Every developer seat runs `S` inside the sandbox (plan line 32), so the VPS task gates cannot be green. AC14 and AC20 forbid waivers.
- Fix:
  - Add both sites to the Task 8 migration, using the area or TMPDIR with no change in method count.
  - Add a plan step that enumerates every other suite write outside cwd, area and TMPDIR. Spec §14 lists only three.
  - Remove the incidental skips from Task 14's "no native skipped" expectation.

**5. Major. The PM gate command is unspecified from Task 13 until cutover** (lines 30, 195–196, 244)
- Plan line 30 says "PM task gates use installed master containment until cutover". §2.16 runs `sh scripts/gate.sh` from the slice worktree, and `gate.sh` uses its own `$here/containment.sh`.
- After Task 13, the worktree `containment.sh` becomes `exec anjir containment`. The installed master `anjir` has no such subcommand, so the gate exits 2.
- Task 13's own host gate and every §2.16 point-3 and point-4 gate (after the last task commit, and after each review or QA fix) fall in that window. Cutover is Task 16, which depends on those reviews and QA.
- Fix: state exactly how the pm gates Tasks 13 and later fixes. One option is a pm-held copy of master `gate.sh` and `containment.sh` run against the worktree. The other is a Task 16 prerequisite install before the first-pass review.

**6. Major. §2.3 classification of "all (b)" contradicts decision row 133 and the SO precedent** (lines 273–296)
- The author's reason is that `support.py:259-273` spawns `/usr/bin/python3` at import. That code predates the pilot (commit 51400d8 introduced `_old_usr_python3`).
- Decision row 133 records mutmut working on `context.py` with `tests/test_context.py`, which imports `support`. The SO plan classed `config.py` and `roster.py` as (a).
- §2.3(a) turns on whether the `tests_dir` file itself spawns, commits or drives tmux. These files contain no `subprocess`, `git` or `tmux`:
  - `tests/test_seat_runs.py` has no `subprocess`, `"git"` or `tmux` hits and declares itself "In-process only (R11)". It covers `seat_runs.py` and the schema part of `db.py`.
  - `tests/test_context.py` covers `context.py`.
  - `tests/test_outbox.py` covers `outbox.py`.
- So `seat_runs.py`, `context.py` and `outbox.py` plausibly qualify as (a) and would owe mutmut evidence with `[tool.mutmut]` lines. `seat_runs.py` and `db.py` would take `test_seat_runs.py`.
- The author never ran mutmut and defers confirmation to the dry run (line 273).
- Fix: re-classify those modules as (a) with exact `[tool.mutmut]` lines. Alternatively, cite stats-step failure evidence for each module that stays (b).

**7. Major. Task 8 is too large for one flash-model seat run, with no checkable intermediate boundary** (lines 129–141; §2.11)
- One run is asked to do all of the following:
  - four core modules and the CLI;
  - seven new methods across `test_seat_runner`;
  - migration of about 30 existing tests in seven files, including `test_seat_runs_process.py:395-446`, which patches `seat_recorder.signal`, `.time`, `.db.tx` and `.sessions` in threaded in-process `run_seat`;
  - the `_resolve_run_actor` move (`tests/test_seat_actor.py` drives `run_seat`);
  - the Pi fixture rewrites.
- Process rules 52 and 53 and the developer model make failure here likely, and any split changes commit boundaries (§2.5 row 3).
- Fix: split before the dry run. A natural cut is runner validation and orchestration, then the CLI switch with fixture migration, then Pi continuation, area and TMPDIR.

**8. Minor. Task 14's disposable runner shares the uid-wide endpoint with the production runner** (lines 205, 240)
- The endpoint is `/private/tmp/anjir-runner-U/`, per uid, not per home.
- Task 14 uses a "recorded test uid", which is unclear: a separate OS user or the live PM's uid? The plan says to avoid killing any active runner.
- Task 16 says to wait for active seats before replacing the runner, but not how a leftover test runner or recorder (different home, possibly protocol-mismatched) is identified and stopped.
- Fix: state which uid Task 14 uses, and add a Task 16 pre-check that the endpoint is owned by the test home and idle.

**9. Minor. The tag push at Task 18 has no tag-creating step** (lines 255, 268)
- `release.sh` never tags (§2.10), and Tasks 17–18 never create the tag whose `git push <tag-ref>` is rehearsed.
- Fix: name who creates the tag and when. The tag is a local write that needs the same authority as the push.

**10. Minor. Task 4 marks the VPS `-A` path as "unspiked" and defers to Task 15, but its unit tests depend on strace options** (lines 88–91)
- Task 4's gate checks `-A`, `-s` and `openat2` presence on the dev host without any install (line 91).
- It is unclear whether those tests must skip or fail when strace lacks them. The plan says "a missing native prerequisite blocks this host check", which conflicts with "leaves the suite green" and the 858 expectation.
- Fix: state that the capability checks are injected in unit tests and only exercised natively in Task 15.

**11. Minor. The authority citation is stale and the review-focus mapping is thin** (lines 9, 40–44)
- Line 9 cites `decisions.md:358-374`. Row 375 (Sol usable again) is later and not in range.
- §2.12 says each Review Focus line becomes a test or a mutation row. Lines 40–44 point only to task numbers, with no explicit M-row IDs.
- Fix: update the range and add M-row IDs.

**12. Minor. Task 14's disposable install is not tied to an authorization** (lines 205–206, 224)
- `install.sh` runs `uv python install` and `uv sync`, which use the network and a package index. Task 15 names an "authorized disposable installation"; Task 14 names only credential copies and harness cost.
- Fix: add the same authorization wording to Task 14.

## Facts I could not verify
- That the suite discovers exactly 818 tests. `grep` finds 820 `def test_` lines across `tests/`, and I did not run discovery. The dry-run seat covers Task 1.
- SO2a overlap with the listed existing-file targets. The plan itself says SO2a is not available for diff.
- Native behavior: Seatbelt precedence, `sandbox_check` filter flags, bwrap 0.12.0 and strace `-A`, `execve` and `-s 4096`. The plan itself calls these unspiked.
- Whether mutmut's stats step actually breaks on the `support.py` import (finding 6). That needs a scratch-copy run.
- Whether other suite tests write outside cwd, area and TMPDIR under a seat sandbox beyond the two sites in finding 4. A full in-seat run would show it.
- Whether the frozen `test_f9_whole_suite_patch_target_scan` and the other frozen scanners accept the renames and patch-target retargeting in Tasks 2 and 8. The plan relies on the per-task `verify_frozen_items.py` run.
- Hosts and files outside this copy: VPS prerequisites and `~/.anjir` state.

blocking: Task 4 depends on Task 3 artifacts yet is scheduled parallel with it (1); the VPS Claude status hash is undefined, so every VPS Claude launch is refused or the check is skipped (2); nothing starts the Mac recorder (3); two unlisted `/tmp` socket tests error inside the VPS sandbox, so the developer task gates cannot be green (4).
