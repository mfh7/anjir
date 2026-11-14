# F7 code review (claude-opus-5-5, headless), commits 5447bd6, 1d18489

Run 2026-09-29 07:28-08:xx WIB. Report verbatim:

blocking: `test_send_operation_uses_core_default_adapter_map` does not catch the "read the facade map" mutation that spec §5 requires it to catch. The production code is correct; only this test guard is too weak.

**Findings**

1. **blocking**: `tests/test_api.py:494-501`. The `RaisingMap(dict)` test double is an empty dict, so Python treats it as false. If `ops_send` passes `adapters=anjir.ADAPTERS`, core `send` evaluates `adapters or adapters_module.ADAPTERS`, takes the core default, and never indexes the raising map.
   - Evidence: I ran that mutation (`adapters=__import__("anjir").ADAPTERS` in `ops_send`) on a /tmp copy, and the test result was `OK`.
   - This is the same kind of defect that blocked F6 ("ADAPTERS guard ineffective"). F8's `_RaisingMap` is a plain object, which Python treats as true, so F8 does not have this problem.
   - Fix: add `def __bool__(self): return True` to `RaisingMap`, or make it a plain non-dict class like F8's. Then rerun the mutation and confirm it fails.

2. **minor**: the `anjirlib/api/ops_send.py:31-34` docstring says a missing conversation "or any other refusal raises ValueError before a write". That is wrong:
   - A missing conversation and unknown recipients raise `AnjirError` (`protocol.get_conv`, `anjirlib/core/protocol.py:50`).
   - The `verdict_refused` paths write an event before they raise.
   - The behaviour matches spec §5 (`AnjirError` surfaces under the registry). Fix the docstring: only identity and empty-recipients refusals are `ValueError` and pre-write.

3. **minor**: `tests/test_api.py:200-212`. `_SendRecordingFake` repeats `tests/test_sessions.py:107` `_RecordingFake` line for line. Also, `all(m is recmap ...)` always holds because `adapters_map` is a constant; the real proof is that `rec.received` is not empty. Reuse the one helper and drop the always-true assertion, or state what the test really proves.

4. **minor**: `tests/test_api.py:222-223` has no blank line before `def _server` (the old blank line was removed). This is style only; `git diff --check` is clean.

5. **minor, for the pm, about the F8 plan and not F7 code**: F8 plan step 3, the rebase text for F8 going second (`f8/docs/plans/...f8*.md:283-295`), does not tell F8 to add `TestNoticesStructural.test_notices_start_watcher_spawn_is_byte_identical: {"send"}` to `FACADE_SEND_STUBS`. F7's plan says F8's rebase text must keep it.
   - If F7 merges first and F8 rebases without that entry, `test_send_import_graph_and_patch_targets` fails. I verified this: FAIL on key `TestNoticesStructural…`.
   - Add the line to F8's rebase text.

**Checks**

- **Commit A is a pure move.** The three moved functions are AST-identical to the `8ed097c` originals once the `db.`/`adapters_module.`/`envelope_module.`/`protocol.`/`sessions.` prefixes are removed. Every collaborator the facade used before was a plain re-export from the same core module, so no behaviour changes.
  - The five retargeted CLI send paths are correct. Main's send call (`anjir.py:2536`) passes no adapters, so it reads core ADAPTERS, and no other facade-only ADAPTERS patch reaches `send`.
  - The two handover tests keep their required facade patch plus the core patch, and they are labelled `register` and `handover`.
- **Mutations on /tmp copies.** Each of these fails its named test: facade `def send`, `import anjir` in send.py, tuple rebind of `anjir.send`, captured default, dropping `verdict`, dropping `fyi`, returning a tuple, accepting an empty recipients list, permitting Codex. The only mutation that survives is the one in finding 1.
- **Commit B matches spec §5.** It has a closed schema (the registry rejects bool as number), `paired` WRITE, identity plus registration query before any write, `ops_send` imported in http, and the write guard (`http.py:128`) runs before the body read and `registry.call`.
- **Merge order.** I built a combined F7+F8 tree in `/tmp/f7cr_clone` and resolved the conflicts as the plan says: keep both import blocks, drop the facade `def delivery_state`/`NOTICE_SENDER`/notices bodies, merge the rule-5 sets into one, drop the stale `TestWatcher` key, add the `FACADE_SEND_STUBS` entry.
  - Result: **513 OK on python3 and python3.12**.
  - F8's bind lines stay at the end of the module (`anjir.py:~2123` on the combined tree), after the top-level `core.send` import, so the placement is valid.
  - F7's conditional identity check (`notices._delivery_state_callback is anjir.delivery_state is core_send.delivery_state`) passes.
  - With `FACADE_SEND_STUBS` empty the scanner fails, which confirms the entry is needed.
  - F7-first order is safe as long as the F8 rebase adds that entry (finding 5).
- **Reported deviations.** A per-test dict of allowed names for `FACADE_SEND_STUBS` is stricter than the plan's plain set, and every listed test must really patch its allowed names; accepted. `test_adapters.py` needed no edit; confirmed.

**Worktree incident:** in one command a `cd` into /tmp failed, so `git apply --3way` of the F8 diff ran inside the F7 worktree. I reverted it right away:
- `git restore --source=HEAD --staged --worktree` on the four tracked files it touched;
- unstaged the new `anjirlib/core/notices.py` and moved it to `/tmp/f7cr_accidental_notices.py` rather than deleting it.

`git status` now matches the session start exactly (only the prior docs changes), and HEAD is `1d18489`. Leftover files in /tmp, not deleted without your OK: `/tmp/f7cr_clone`, `/tmp/f7cr_mut`, `/tmp/f7cr_old.py`, `/tmp/f7cr_f8.patch`, `/tmp/f7cr_python3*.err`, `/tmp/f7cr_accidental_notices.py`.

---

# Code re-review of 23689f5 (claude-opus-5-5, headless, detached copy f7-cr), 2026-09-29 09:23-09:30 WIB. Report verbatim:

OK

1. **Finding 1 (blocking) is fixed.** `tests/test_api.py:488-495`: `RaisingMap` is now a plain class, so it is truthy and `adapters or adapters_module.ADAPTERS` no longer falls through to the core default. I tested this in memory, by swapping `ops_send.core_send.send` for a wrapper at runtime. No files were written.
   - Unmutated: `OK`.
   - Mutation "read the facade map" (`adapters=anjir.ADAPTERS`): `FAIL`, `AssertionError: facade ADAPTERS read`.
   - Mutation "capture the default at definition time" (a separate captured map): `FAIL`, `[] is not true : the registry call must reach core send's default adapter map`.

2. **Finding 2 (minor) is fixed.** The `anjirlib/api/ops_send.py:31-34` docstring now matches the code:
   - Only identity refusals and an empty recipients list raise `ValueError`, before any write.
   - A missing conversation or an unknown recipient raises `AnjirError`.
   - The `verdict_refused` paths write an event before they raise.

3. **Finding 3 (minor) is fixed.** The duplicate `_SendRecordingFake` is gone. The test reuses `test_sessions._RecordingFake` (`tests/test_sessions.py:107`), and the always-true `all(m is recmap …)` assertion is dropped. The remaining `rec.received` check is the real proof: the captured-default mutation above fails on it.

4. **Finding 4 (minor) is fixed.** A blank line now sits before `def _server` (`tests/test_api.py:212`). `git diff --check 1d18489..23689f5` is clean.

5. **Finding 5 is closed.** `docs/decisions.md:45` records the PM decision: F8 merges first, so F7 rebases second and adds the `FACADE_SEND_STUBS` entry itself. F8 does not touch `tests/test_api.py`. Its 3-line change to `tests/test_sessions.py` does not touch `_RecordingFake`, so the new cross-module import survives the rebase.

6. **New, minor: import in the middle of the module.** `tests/test_api.py:200` has `from test_sessions import _RecordingFake` between two classes (E402 style). Move it to the top, next to the `support` imports at `:2-4`. Better still, move `_RecordingFake` into `tests/support.py`, so one test module does not import another. Not blocking.

7. **Note for the pm, not an F7 defect: 3 tests fail inside a Claude Code session.** The full suite on 23689f5 gave these results:
   - Run inside this Claude Code session (`CLAUDECODE`, `CLAUDE_CODE_SESSION_ID`, `TMUX`, … set): 509 ran, `FAILED (failures=2, errors=1)` on both python3 and python3.12. The failures are all in `test_handoffs.TestSessionStartMain`: `test_json_shape_and_checks_after_output`, `test_a_claim_lost_to_another_claimer_is_not_reverted` and `test_exception_prints_nothing_and_exits_0`.
   - Run with `env -i HOME PATH`: `Ran 509 tests … OK` on both Pythons, which matches the pm's run at 09:23.
   - F7 does not touch handoff code or `test_handoffs.py`. I did not run the suite on 8ed097c, so "pre-existing" is not verified.
   - These tests are not isolated from the caller's session environment variables. That is worth a backlog item.

This checkout was in plan mode, which allows no writes, so I did not edit `docs/reviews/f7-code-review.md`. Paste this verdict into it, or rerun me without plan mode and I will write it.

---

# Review of the F7 rebase onto F8 (claude-opus-5-5, headless, detached copy f7-cr2), a72b3ff, 2026-09-29 10:11-10:13 WIB. Report verbatim:

blocking: the rebase conflict resolution in `9b8d74f` added a second, byte-identical `def whoami` to `anjir.py` (lines 112 and 174) and removed F8's notices section header. That breaks the review condition "no leftover duplicate definitions" inside a pure-move commit.

**Scope:** I read `git range-diff 8ed097c..23689f5 9dadd4e..6c3391b`, `git diff 6c3391b..a72b3ff`, the plan (lines 122-149) and the F7/F8 rows in `docs/decisions.md`. I also checked the test inventory and scanned for duplicate top-level definitions with a Python AST script. I did not run the suite myself; the pm's 513 OK (python3 and python3.12) is the run evidence. I did not reproduce the `FACADE_SEND_STUBS` mutation.

**Findings**

1. **blocking**: `anjir.py:174-194` is a second copy of `whoami`. It sits where F8's header `# ---------- notices (B2a §6; F8: moved to anjirlib.core.notices; facade re-exports) ----------` stood before `def version()` (`9dadd4e:anjir.py:345`). The AST scan finds `whoami` twice at `a72b3ff`; at `9dadd4e` there are no duplicates. The range-diff shows it as `++def whoami` in commit 1.
   - The two bodies are identical and the second one wins, so behavior is the same and no test can catch it. It is still code added by a refactor commit that should only move code, and ruff/pyflakes would flag it as F811.
   - A blank-line leftover at 195-198 (4 blank lines, E303) also comes from this resolution.
   - **Fix:** in `9b8d74f`, delete the second `whoami` and the extra blank lines, and restore F8's notices header before `def version()` exactly as it is in `9dadd4e`. Then rerun both gates (expected 509/513).

2. **minor**: the comment at `anjir.py:108-109` says "the NOTICE_SENDER sibling above stays facade/F8-owned". On the combined tree `NOTICE_SENDER` is imported from `anjirlib.core.notices` (line 101), so it is no longer a facade definition. **Fix:** drop that clause and keep "F7: delivery_state/send/resolve_resend moved to anjirlib.core.send".

3. **minor**: `tests/test_sessions.py:16` adds `import anjirlib.core.notices as core_notices`, but that file never uses it. `"core_notices"` at line 321 is only a string in the rule-5 set, and F8's own tree did not have this import. **Fix:** remove the line.

4. **minor**: `tests/test_notices.py:548` does a local `import anjirlib.core.send as core_send` inside F8's `find_spec` branch. After the rebase this repeats the module-level import F7 added at line 7 (F811). It does no harm, and the branch is always taken on the combined tree. It can stay as F8-owned text; drop it only if you want the file clean for lint.

**Checked and correct**

- **Tests:** none lost. The AST inventory gives 502 at base, 509 on F7, 506 on F8 and 513 at `a72b3ff`, which is exactly F7's tests plus F8's, with no missing and no extra ids.
- **`tests/test_sessions.py`:** apart from finding 3, F7's own changes are identical before and after the rebase. The file keeps:
  - F7's send/handover entries and scanner assertions.
  - F8's `notices default adapter guard` entry.
  - The rule-5 set `{sessions, core_sessions, protocol, core_notices, send, core_send}`.
  - `FACADE_SEND_STUBS = {"TestNoticesStructural.test_notices_start_watcher_spawn_is_byte_identical": {"send"}}`, as the decisions row requires.
  - The F7 `send operation guard` entry in commit 2.
- **`tests/test_notices.py`:** keeps F7's core-send watcher patch (line 248) and F8's core-notices assertions. F8's F7-present branch (lines 547-550) now actually runs and asserts the stored callback is `core_send.delivery_state`, and `tests/test_sessions.py:500` asserts the facade alias identity.
- **Bind placement:** the three bind lines at `anjir.py:2036-2038` come after the `core_send` import and re-exports (37-38) and after `_handover_checks_safely` (553), and before `def main` (2041). This matches the plan.
- **Commit 3:** `6c3391b` is unchanged from `23689f5` (range-diff `=`).
- **`a72b3ff`:** it only moves the `_RecordingFake` import to the top of `tests/test_api.py`, which closes the E402 minor from my previous review.

After the fix for finding 1, a range-diff that shows no `whoami` change in commit 1 is enough to re-verify it.

---

# Re-review of the rebase fix (claude-opus-5-5, headless, detached copy f7-cr2), 6b27cfc, 2026-09-29 10:25-10:26 WIB. Report verbatim:

OK

1. **Finding 1 (blocking) is fixed.** `anjir.py` has one `whoami`, at `anjir.py:111`. An AST scan of the top-level definitions in `anjir.py`, `tests/test_sessions.py`, `tests/test_notices.py`, `tests/test_api.py`, `anjirlib/core/send.py` and `anjirlib/api/ops_send.py` finds no duplicates at `6b27cfc` (none at `9dadd4e` either).
   - F8's header `# ---------- notices (B2a §6; F8: moved to anjirlib.core.notices; facade re-exports) ----------` is back at `anjir.py:173`. It sits before `def version()` at `:176`, exactly as in `9dadd4e`.
   - The extra blank lines are gone: `:170-172` is `return ok`, then two blank lines, then the header.
   - `git diff --check 9dadd4e 6b27cfc` is clean.
   - In `git range-diff 9dadd4e..a72b3ff 9dadd4e..6b27cfc`, commit 1 no longer shows the `++def whoami` hunk and no longer drops the notices header. Commits 2-4 are unchanged (`a568ec4`, `c0dddd5`, `6b27cfc` all show `=`).

2. **Finding 2 (minor) is fixed.** The comment at `anjir.py:107-108` now reads `F7: delivery_state/send/resolve_resend moved to anjirlib.core.send`. The stale NOTICE_SENDER clause is gone.

3. **Finding 3 (minor) is fixed.** `tests/test_sessions.py:15` imports only `core_send`, and the unused `import anjirlib.core.notices as core_notices` is gone. `"core_notices"` still appears as a string in the rule-5 set at `:320`, which is correct and matches F8's `9dadd4e:tests/test_sessions.py:300`.

4. **Prior finding 4 is still open, as I allowed.** `tests/test_notices.py:548` keeps the local `import anjirlib.core.send as core_send` inside F8's `find_spec` branch. It is harmless F8-owned text and does not block.

**Limits of this check:**
- I did not run the suite. The run evidence is the pm's 513 OK on `6b27cfc` (python3 and python3.12, 10:25 WIB). My AST scan agrees with the pm's: no duplicate definitions.
- pyflakes and ruff are not installed here, so I did not run a lint pass for F811 or E303.
- I did not write this verdict into `docs/reviews/f7-code-review.md`: the checkout is in plan mode, which blocks the edit. Paste it in, or rerun me without plan mode and I will add it.
