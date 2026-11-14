# F5 plan review: plan-review seat, technical judgment (claude-opus-5-5, headless read-only), plan revision 1

Run 2026-09-28 10:06-10:2x WIB. Report verbatim:

blocking: the focused-proof command in Task 1 fails to import on every run, and Task 2 leaves out the slice records that the binding roadmap rule requires in the docs commit

1. **blocking — the focused-proof command cannot run.** `docs/plans/2026-09-28-anjir-f5.md:128-129` runs `python3 -m unittest tests.test_protocol tests.test_verdicts tests.test_send tests.test_outbox -v`.
   - There is no `tests/__init__.py`. Every test module starts with `from support import *` (`tests/test_protocol.py:2`).
   - Evidence: `python3.12 -m unittest tests.test_protocol` gives `ImportError: Failed to import test module: test_protocol`.
   - Plan line 17 says any difference blocks, so a developer following the plan literally stops at step 6.
   - Fix: `(cd tests && python3 -m unittest test_protocol test_verdicts test_send test_outbox -v)`, with the same form for python3.12. This form runs cleanly here.

2. **blocking — the release step breaks the binding "Docs commit before merge" rule.** `docs/roadmap.md:102-107` says the last docs commit must include `docs/decisions.md` and must leave no follow-up docs PR.
   - Plan lines 12-13 say not to stage the pre-existing F5 records. Plan lines 150-152 and 188 list "exactly" five files for the docs commit.
   - Never committed as a result:
     - `docs/decisions.md`: 7 uncommitted rows.
     - `docs/intent/f5.md`, the spec, the plan and `docs/reviews/f5-ba-spec.md`.
     - The review records still to come: plan review, dry run, code review, QA.
   - F3 precedent: `bbeb927` committed the intent, spec, plan and every review record inside the slice PR.
   - Fix: commit these records on the branch, either as their own docs commit or inside Task 2. Change "exactly two F5 commits" (line 192) to match.
   - Note: the `decisions.md` diff is byte-identical in the f4 and f5 worktrees, so the second merge applies identical hunks. Say this in the plan.

3. **major — the baseline gate fails in headless Claude seats.** `CLAUDE_CODE_SESSION_ATTENDED=0` in the environment makes 3 tests fail on both interpreters:
   - `test_handoffs.TestSessionStartMain.test_json_shape_and_checks_after_output`
   - `test_a_claim_lost_to_another_claimer_is_not_reverted`
   - `test_exception_prints_nothing_and_exits_0`

   Evidence:
   - The full suite on `ef3786a` in this worktree gives `Ran 486 tests … FAILED (failures=2, errors=1)` on both python3 (3.14.7) and python3.12.
   - `env -u CLAUDE_CODE_SESSION_ATTENDED` alone makes the class pass. `env -i` also passes.
   - Code path: `anjir.py:2458`. The `main_` helper at `tests/test_handoffs.py:425` removes only `CLAUDE_CODE_MESSAGING_SOCKET` from the environment.

   This fault exists before F5. The plan names only the TCP-bind skip (lines 19-22), so the gate halts the run or pushes an agent to explain the failures away.

   Fix: run every suite gate with `env -u CLAUDE_CODE_SESSION_ATTENDED` (or `env -i HOME=$HOME PATH=$PATH`). Record it as a known environment condition. Also record the baseline pass or fail counts, not only the total of 486.

4. **major — the order of QA, docs commit and version is not defined.** Lines 149 and 176-177 set 0.14.0 or 0.15.0 in the docs commit, which is made after the PR exists and before merge. Decision row "Structural acceptance checks" sets the version by which slice passes QA first. The plan does not say whether QA runs before or after the docs commit.
   - Failure case: F5's docs commit says 0.14.0, then F4 passes QA and merges first. F5 then needs a rebase and a new version, but no step covers this.
   - Fix: make the docs commit after F5 QA passes and after checking master for the sibling release. If the sibling merges later, re-run Task 2 after the rebase.

5. **minor — structural test (c) covers only `db.event`.** Lines 110-115 prove call-time resolution for `event` only. A `from anjirlib.core.db import tx, _col` in `protocol.py` would still pass. Spec §2.1 lines 48-50 covers all DB collaborators.
   - Fix: inside the same test, also assert with `ast` that `protocol.py` has no `ImportFrom` from `anjirlib.core.db`. This keeps N=3.

6. **minor — the ban on forbidden imports is checked only by manual inspection.** Spec §2.1 lines 51-53 forbid `protocol` from importing `anjir`, adapters, sessions and the other listed modules. The plan checks this only by inspection (line 216) on the combined tree.
   - Fix: add the same `ImportFrom`/`Import` scan to test (b) or (c). This is not a new test case.

7. **minor — the AST patch scan misses dynamic patch targets.** `tests/test_handoffs.py:432` calls `mock.patch.object(anjir, k, v)` with a runtime key. The current keys are only `pred_tail` and `start_text`, so nothing breaks today, but the scan would miss a future moved name. Record this limit in the test docstring.

8. **minor — Task 2 needs `uv` and may change more than the version.** Line 182 runs `uv lock`, which can rewrite other entries or need network access. Add "the `uv.lock` diff changes only the anjir version line, otherwise stop" after `git diff uv.lock`.

Checked and correct:
- The 18-name inventory matches the code: `anjir.py:28,87-89,93-226,140,242,254,658`.
- All 18 names and `STALE_AFTER` are in `testdata/import_surface.txt`.
- No test patches a moved name on `anjir`. The remaining patches of shared modules (`anjir.time.time`, `anjir.sys.prefix`, `anjir.socket.socket`) still reach `protocol`, because they patch the shared module object.
- `VBase` reaches `test_protocol.py` through the star import.
- Putting the protocol import inside the hook-safe `try` is correct.
- Neither the build config nor the packaging tests list module files, so the new core file needs no packaging change.
- Baseline count confirmed at 486 discovered tests on both interpreters.

No file was changed. The only commands run were test runs, which write `__pycache__` and temp files.

The parallel DeepSeek dry run of revision 1 hung (no output, no commit after 28 min; opencode likely waited on a permission prompt for the plan path outside its worktree) and was stopped by the pm at 10:35 WIB.

---

# Re-review of plan revision 2 (claude-opus-5-5, headless read-only), 2026-09-28 10:44-11:0x WIB. Report verbatim:

OK

Revision 2 fixes both blocking findings from revision 1. The pm decision row (`docs/decisions.md:22`) is applied. Two major gaps remain; fold them into the plan before or during development. Neither needs another plan review.

**Checks I ran (no files changed):**
- Clean-env baseline, run with `env -i HOME PATH UV_CACHE_DIR=…` on `python3` and on `python3.12`: `Ran 486 tests … OK` on both. The suite did not create `.uv-cache/`.
- The corrected focused command, `(cd tests && env -i … python3.12 -m unittest test_protocol test_verdicts test_send test_outbox)`: `Ran 142 tests … OK`.
- `python3.12 tests/test_foundation.py TestFoundationNet.test_import_surface_is_kept`: `OK`. The `__main__` block is at `tests/test_foundation.py:244`.
- `uv lock --check` under `env -i`: resolves offline, exit 0. `pyproject.toml` has `dependencies = []`.
- `docs/decisions.md` is byte-identical in the f4 and f5 worktrees.
- Moved code at `anjir.py:28,86-89,93-277,658` uses only `tx`, `event`, `_col`, `AnjirError`, `time`, `os` and `sys`. It calls no facade helper, so the planned import boundary holds.

**Findings**

1. **major: Task 1 step 3 points at a helper that is not in the planned files.**
   - Plan line 77-78 says to make TestOpenBlocks' `blocks()` helper call `protocol.open_blocks`. That helper is not in TestOpenBlocks. It is inherited from `VBase.blocks` at `tests/support.py:186-187`.
   - The same helper is also used by `TestWaiveAdopt` (`tests/test_verdicts.py:161-215`) and by `tests/test_roster.py`.
   - `tests/support.py` is not in the Task 1 file list (plan:57-58) or in its `git add` (plan:97).
   - Literal failure path: the developer edits `support.py`. That leaves ` M tests/support.py` unstaged, which plan:16-17 treats as blocking. It also silently moves the tests of facade/composite code (`TestWaiveAdopt`) onto `protocol`.
   - Fix: in the moved `TestOpenBlocks` in `tests/test_protocol.py`, override `def blocks(self, requester="cc"): return [x["msg_id"] for x in protocol.open_blocks(self.conn, requester=requester)]`. Leave `support.py` unchanged.

2. **major: the second-merge rebase path cannot be run as written when F5 merges second.**
   - **(a) Dirty tree.** Task 3 (plan:153-155) says to rebase F5 on master first if F4 has released. At that point `docs/decisions.md` is a modified tracked file and is still uncommitted. `git rebase` refuses to run with unstaged changes. `--autostash` uses the stash stack, which is shared across worktrees.
   - **(b) Certain textual conflicts, with no resolution rule.**
     - F4 adds its imports inside the same hook-safe `try` (`f4/docs/plans/2026-09-28-anjir-f4.md:22`). F5 does the same (plan:66-69).
     - F4 deletes `STALE_AFTER` at `anjir.py:90`. F5 deletes the lines next to it (`anjir.py:86-89`).
     - The version line in `pyproject.toml` and the CHANGELOG head conflict.
     - The F4 plan has a resolution rule for this (f4 plan:146). The F5 plan's Task 4 (plan:201-205) only says "rebase … redo Task 3".
   - **(c) Force-push not stated.** Amending after the PR is pushed needs a force-push. The plan does not say so.
   - Fix:
     - Before rebasing, restore `docs/decisions.md` to the master version with `git checkout -- docs/decisions.md`, after checking it is still byte-identical. Alternatively, commit the records first.
     - Resolve conflicts this way:
       - Keep both import statements in the `try`.
       - Keep neither local constant definition: `STALE_RESERVED` comes from `protocol`, `STALE_AFTER` from `adapters`.
       - Take the CHANGELOG and version from master, then add the 0.13.2 entry.
     - After the rebase, rerun the Task 2 gates and expect 492.
     - Say that the pm force-pushes the rebased branch.

3. **minor: `.uv-cache/` will show up as a dirty file.** `.gitignore` does not list `.uv-cache/`. Task 3's `uv lock` (plan:183) creates it, so `git status` shows `?? .uv-cache/`, and plan:16-17 treats an unexpected dirty file as blocking. Fix: declare it an expected untracked cache path, or point `UV_CACHE_DIR` outside the repo.

4. **minor: the roadmap row asks for a commit range the commit cannot contain.** Plan:170 asks for the "actual three-commit range", but that range includes the docs commit being written, and an amend changes its hash again. Fix: record `ef3786a..<last product commit>` plus the PR number. The F3 row format (`docs/roadmap.md:58`) allows this.

5. **minor: the commit message is a literal placeholder.** Plan:190 uses `'docs(anjir): record F5 protocol release 0.13.1-or-0.13.2'`. Fix: use the selected version.

6. **minor: the "no cross-import" check covers only the `protocol` side.** Plan:209-210 promises "no cross-import", but commands 215-216 assert only the two constants. Spec §5.2(6) (spec:293-294) requires proof that neither core module imports the other.
   - Task 2 test (c) covers the `protocol` side.
   - The `adapters` side depends on F4's own test.
   - Fix: say so explicitly, or add an AST scan of `anjirlib/core/adapters.py` for a `protocol` import on the combined tree.

7. **minor: spec and decision disagree on the release version.** Spec §5.2(7) (spec:296-298) still says 0.14.0/0.15.0. The plan correctly follows the correcting decision row (`docs/decisions.md:22`, 0.13.1/0.13.2). Fix: have the retro cite row 22 as overriding the spec text, so QA does not flag the version.

8. **minor: the dynamic-patch limit has a second site.** `tests/test_handover.py:494` also calls `mock.patch.object(anjir, target, …)` with a runtime key. Its keys (`_send_profile`, `_wait_for_claims`, `_handover_notice`) are not moved names, so the docstring claim at plan:120-121 still holds. Fix: cite both sites.

**Checked and correct:**
- The 18-name inventory, the list of names that stay, and the deferred owners match spec §2.2 and decision rows 19, 21 and 22.
- The facade import goes inside the hook-safe `try`. No moved name is used before line 20.
- The count arithmetic is right: 486, then 486 (Task 1), then 489 (Task 2), then 492 if F5 merges second.
- Moving `TestOpenBlocks` and renaming `TestEnvelope` does not change the discovered count. `VBase` still reaches `test_protocol.py` through `from support import *`.
- `test_packaging.test_uv_lock_records_the_version` gates the lock/version bump.
- The docs commit now covers every F5 record required by the roadmap's docs-before-merge rule.
