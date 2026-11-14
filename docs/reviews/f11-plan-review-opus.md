# F11 plan review (Opus 5.5, `claude -p` plan mode), plan revision 1

Run 2026-09-29 16:15-16:24 WIB in detached copy `pr-f11-1` (slice worktree unchanged afterwards: pm checked status and HEAD `cdab2d6`). Report verbatim:

blocking: applying the plan as written turns three existing structural/behaviour gates red in Commit A: the F7 stub scan, the F10 facade-read allowlist, and the CLI accept tests. It also departs from spec §1 on who binds the handoffs callback.

Method: I read the spec (rev 5), the plan (rev 1), decisions rows 2026-09-29, the F10 review records, `anjir.py`, `anjirlib/core/{handoffs,notices,sessions}.py`, `anjirlib/api/{http,registry,ops_handoffs}.py`, `tests/support.py`, and `tests/test_{handover,handoffs,sessions,notices,api,foundation}.py`. I ran no tests: this seat is read-only and may write nothing under /tmp, and the literal dry run is the parallel seat's job. The plan's current line anchors in `anjir.py` are all correct: `:143-179`, `:333-664`, `:878`, `:1123-1137`, `:1522-1527`, `:1728-1737`, `:1757/1758`, `:1807`. So are `http.py:7` and `:128-129`.

## Findings

**1. blocking — `FACADE_SEND_STUBS` edit breaks F7 `test_send_import_graph_and_patch_targets`** (plan :125-129)
- **Evidence:**
  - `tests/test_sessions.py:441-444` records a stub only when `name in SEND_NAMES` and `mod == "anjir"`.
  - `:452-455` then asserts `stubbed[key] == set(allowed)`.
  - `handover_offer` is not in `SEND_NAMES`. After retargeting, the stub at `tests/test_notices.py:702` is no longer on `anjir` anyway. So `{"send"} != {"send", "handover_offer"}` and the test goes red.
- **Also:**
  - Plan :176-177 lets the F11 scanner exempt "the named CLI stub in `FACADE_SEND_STUBS`". The stub is now a `core_handover` target, so that exemption is incoherent.
  - The spec (§2 row `test_notices.py:702`) asks for no `FACADE_SEND_STUBS` change.
  - `tests/test_notices.py` also needs `import anjirlib.core.handover as core_handover`, which the plan does not state.
- **Fix:**
  - Leave `FACADE_SEND_STUBS` at `{"send"}`.
  - In the F11 scanner, classify the `core_handover.handover_offer` patch in `TestNoticesStructural.test_notices_start_watcher_spawn_is_byte_identical` as the permitted CLI-arm collaborator stub, using an F11-local allowlist.
  - Add the import to the step-4 test_notices bullet.

**2. blocking — the F10 facade-read allowlist goes red and the plan never edits it** (plan :117-119, :150)
- **Evidence:**
  - `tests/test_handoffs.py:803-814` asserts `reads == allowed_reads`, and that set includes `("handover_offer","_seat_handoff")`, `("handover_accept","_auto_name")` and `("handover_accept","_claim_seat_handoff_text")`.
  - Once those functions leave `anjir.py`, the facade no longer has these reads, so the equality fails.
- **Also:**
  - The only test_handoffs edit the plan gives is the SessionStart sites. Those already patch `handoffs._handover_checks_callback` (`:435`, `:454`), so that edit is a no-op.
  - The docstrings at `:624` and `:679` still describe a "retained facade `_handover_checks_safely` definition", which will be false after F11.
- **Fix:**
  - In step 4, remove the three handover entries from `allowed_reads`.
  - Make the F11 import/route test assert the equivalent core reads: `handover` uses `handoffs._seat_handoff`, `_auto_name` and `_claim_seat_handoff_text` through the module attribute.
  - Update the two docstrings.
  - Add `test_f10_patch_target_scan` and `test_f10_facade_identity_and_callback_definition_exception` to the step-4 table with their retained assertions.
  - State that the SessionStart sites stay unchanged.

**3. blocking — the CLI accept arm must pass `adapters=ADAPTERS`** (plan :92-93)
- **Evidence:**
  - Today `anjir.py:1729` calls `handover_accept(conn, a.seat)`, and the function's default `adapters or ADAPTERS` resolves the facade global.
  - After the move, the default resolves to `adapters_module.ADAPTERS`.
  - `TestHandoverAccept.test_cli_accept` (`tests/test_handover.py:504-510`) and `test_a_failing_check_after_the_commit_still_reports_the_new_seat` (`:482-490`) patch only `anjir.ADAPTERS`. With the real adapters, `_accept_refusal` returns "not alive", so accept exits 2 and both tests fail.
- **Also:**
  - The spec §2 row gives `handover.handover_accept(conn, seat, adapters=ADAPTERS)`. Plan step 3 drops the keyword.
  - The plan's table (:141, :145) says "facade `anjir.ADAPTERS` stays", which only holds with the pass-through.
- **Fix:**
  - Write the accept arm as `handover.handover_accept(conn, a.seat, adapters=ADAPTERS)`.
  - Add a mutation that drops the keyword. The F11 route test must fail on it.
  - Add `TestHandoverAccept.test_cli_accept` to the retarget table (facade `anjir.ADAPTERS` stays, `FACADE_ADAPTER_TESTS` "handover" stays).

**4. major — the handoffs callback is bound by the wrong owner, contrary to spec §1** (plan :97-102)
- **Evidence:**
  - The spec says "After F11 defines handover, **core** calls `handoffs._bind_handover_checks(handover._handover_checks_safely)`; facade separately calls `notices._bind_handover_checks(...)`".
  - The plan has the facade rebind both callbacks and keeps `anjir.py:1527`.
  - As planned, importing `anjirlib.core.handover` or the API without the facade leaves SessionStart's handoffs callback unbound.
  - After F11, `anjir._handover_checks_safely is handover._handover_checks_safely`. So the mutation "change either binding to the facade wrapper" (:163-164) cannot be built and cannot bite.
- **Fix:**
  - Bind handoffs at the end of `anjirlib/core/handover.py`.
  - Delete `anjir.py:1527`.
  - The facade binds only `notices` and `_send_profile`.
  - Test 1 asserts the handoffs binding holds after importing `anjirlib.core.handover` alone (a subprocess without `anjir`).
  - Replace the unconstructible mutation with "move the handoffs bind back to the facade" and "bind a lambda/`None`".

**5. major — the new integration test needs a `FACADE_ADAPTER_TESTS` key, which the plan forbids** (plan :130-133, :184-189)
- **Evidence:**
  - `test_f11_offer_accept_check_integration` drives the real facade offer/accept routes. With finding 3 applied, that requires patching `anjir.ADAPTERS`.
  - F6 rule 5 (`tests/test_sessions.py:314-317`) fails any unlisted facade `ADAPTERS` patch.
  - The plan says to leave the keys intact and add no F11 exception.
  - F10 precedent added its route test key (`:85`).
- **Fix:** add `"TestHandoverStructural.test_f11_offer_accept_check_integration": "handover"`. Add a key for any other new F11 method that patches `anjir.ADAPTERS`. Name these keys in step 4.

**6. major — the integration fixture cannot accept, and the status assertion is vacuous** (plan :154, :184-189)
- **Evidence (fixture):**
  - `TestHandoverStructural(WBase)` uses `Fake` (`tests/support.py:64-89`), which has no `permission_mode`.
  - `_accept_refusal` catches the `AttributeError`, gets `None`, and refuses with "permission mode unknown" (`anjir.py:579-585`).
  - WBase also has no pm/receiver sessions or seat roster. HBase (`support.py:220-258`) provides `HFake`, the sessions and `SEATS`.
- **Evidence (status):**
  - `_handover_status` reads only open offers (`anjir.py:1127`). Calling status after accept therefore never reaches `_handover_recipient`.
  - The wait-bound claim cannot be exercised through `main()`, because `sleep`/`clock` are bound as defaults at definition time (`anjir.py:595`).
- **Fix:**
  - Base the class on `HBase`, or give it `HFake` adapters plus the HBase sessions and roster.
  - Call facade status between offer and accept, with a `wraps=` spy on `core_handover._handover_recipient`, and assert it was called and nothing was written.
  - Prove the wait bound by calling `core_handover.handover_accept(..., sleep=, clock=)` with the fake clock (the pattern at `tests/test_handover.py:449-480`), not through `main()`.

**7. major — the accept operation prints, breaking spec §3 "Operations do not print"** (plan :229-233)
- **Evidence:**
  - The accept operation runs profile delivery through `_send_profile_safely` into facade `_send_profile`, which calls `print(...)` (`anjir.py:155`, `:177-178`).
  - The plan neither addresses this nor tests it. `ops_sessions.py:4` and `ops_send.py:5` state the no-print rule for earlier operations.
- **Fix:**
  - Choose and write down the mechanism, for example `contextlib.redirect_stdout` around the profile step in `handover_accept_data` only, keeping the CLI text unchanged. Any alternative needs a pm decision.
  - `test_handover_accept_schema_text_effects_and_wait_bound` asserts stdout is empty while `profile_sent`/`profile_failed` is still recorded.
  - Add the mutation "remove the suppression"; the test must fail on it.

**8. major — the Commit C rebase block is wrong in three places** (plan :290-317, :331-333)
- **Evidence:**
  - **Wrong commits:** `old_a=HEAD~1` and `new_a=HEAD~1` assume B is HEAD and A is its parent. C runs after code review, and F10 needed two code-review fix commits (`40f0b53`, `13e49a1`). With such commits, `HEAD~1` is not A: the range-diff covers the wrong range and the "detached A" gate tests the wrong commit.
  - **Guaranteed conflict:** the stash holds `pyproject.toml`/`uv.lock` changes from 0.16.0 to 0.17.0, and master will have changed the same line to 0.16.1. `stash pop` conflicts every time, yet the plan calls any conflict outside roadmap/changelog `blocking:`. It then runs the B gates with no resolution step, so conflict markers reach `test_packaging`. A conflicted `stash pop` also keeps the stash entry.
  - **Stash aborts:** `git stash push -- …` aborts when a named pathspec matches nothing. `f11-code-review.md`, `f11-qa.md` and `f11-retro.md` may not exist yet, and the plan only warns about the globs.
- **Fix:**
  - Record the A, B and fix SHAs by subject, or take the base from `git merge-base`, and use `git range-diff <old_base>..<old_head> origin/master..HEAD`.
  - Test the rebased A SHA by subject.
  - Resolve the version conflicts by taking 0.17.0 in `pyproject.toml` and regenerating `uv.lock` with `uv lock` (never merge it by hand). Allow those two files explicitly.
  - Run `git stash drop` after resolving.
  - Build the stash pathspec only from files that exist.

**9. minor — scanner mutation evidence is incomplete compared with the F10 round-3 table** (plan :179-183)
- **Evidence:** the plan names mutations for `.object`, string, `target=`, `patch.multiple`, `setattr`, tuple-assign, f-string and BinOp. It omits:
  - bare `patch("anjir.x")` after `from unittest.mock import patch`;
  - the keyword-map loop `mock.patch.object(anjir, k, v)` driven by a call with a watched keyword;
  - a wrong-core string such as `mock.patch("anjirlib.core.db._wait_for_claims")`.
- It also names one control only. F10 round 3 (`docs/reviews/f10-code-review.md`) used more:
  - correct-core string and `target=` controls;
  - non-watched `patch.multiple(anjir, ADAPTERS=None)`;
  - `for n in ["ADAPTERS"]: patch(f"anjir.{n}")`.
- **Fix:**
  - Add these mutations and controls, run them in memory (virtual file, as the F10 reviewer did), and state that import aliases are out of scope.
  - Also state that `_send_profile_callback` is watched and that `anjir.handover.<n>` string paths count as wrong-core.

**10. minor — the dependency translation list is incomplete** (plan :71-77)
- **Evidence:** the moved code also uses `_alive_cached` (`anjir.py:406`, `:514`, `:523`, `:566`) and `RosterError` (`:560`). Neither is in the translation list.
- **Fix:** add `adapters_module._alive_cached` and `roster.RosterError`, and state that `sessions._bind_session`, `roster.load_roster` and `ADAPTERS` are read at call time. The retargeted patches at `:281`, `:312`, `:320` and `:395` depend on that.

**11. minor — `permission_mode` validation is weaker than the CLI's** (plan :238-243)
- **Evidence:** the CLI restricts values to 7 choices (`anjir.py:1576-1577`). The operation schema accepts any string, so the API can create an offer that can never be accepted.
- **Fix:** add an `enum` with the CLI choices, which still satisfies the spec's `string`, and a rejection case, or record the difference as a pm decision.

**12. minor — Commit B tests leave three claims unproven** (plan :245-265)
- **Evidence:**
  - Nothing states which test detects the mutation "duplicate offer/cancel SQL in the API".
  - The wait bound cannot be injected through `registry.call`.
  - The accept refusal path for a registered identity is untested; it must keep the `handover_refused` event, the notice and `AnjirError`.
- **Fix:**
  - Add an AST assertion to one named test that `ops_handover.py` has no `.execute(` calls and delegates to the `*_data` helpers.
  - Prove the wait bound on `handover_accept_data(..., sleep=, clock=)`.
  - Add a registered-but-not-alive accept case to the accept test.

**13. minor — the spec §2 controls are not named in the focused gates** (plan :38-43)
- **Evidence:** spec §2 requires import-surface, direct-script and installed-symlink controls. These live in `tests/test_foundation.py:13` and `:47`, which appear only inside the full discovery run. The F10 plan ran them as a focused gate (F10 plan :75).
- **Fix:** add `tests.test_foundation` on both interpreters to the A and B focused gates and cite its output as the §2 control evidence.

**14. minor — the release version of PR #11 has no evidence** (plan :290)
- **Evidence:** the plan says PR #11 is `0.16.1`. The last decisions row naming PR #11 says `0.15.2` on branch `quota-fix`, and no row records a re-version.
- **Fix:** cite the source for 0.16.1, or add a pm decision row, before the rebase block relies on it.

---

# Re-review, plan revision 2 (Opus 5.5, `claude -p` plan mode)

Run 2026-09-29 16:59-17:07 WIB in detached copy `pr-f11-2` (slice worktree unchanged afterwards). Verdict OK with one major and four minors (applied in revision 3). Report verbatim:

OK

**Method.** I read spec revision 5, plan revision 2, decisions rows 58-63, the F10 plan and its records, and my revision-1 review plus the DeepSeek dry run. I checked each step against the code at `cdab2d6`: `anjir.py`, `anjirlib/core/{handoffs,notices}.py`, `anjirlib/api/{http,registry}.py`, `tests/support.py`, and `tests/test_{handover,handoffs,sessions,notices,api,foundation,packaging}.py`. I ran no tests, because this seat is read-only. The copy has no `.git`, so I could not check which files git tracks.

**Prior findings.** All are fixed as written:
- Opus 1 through 14.
- Dry-run defects 1 through 8.

Code evidence for the fixes:
- The F10 identity asserts still hold with the handoffs bind moved into core: `test_handoffs.py:637-638` and `test_notices.py:545`.
- The import-surface test is a subset check, so it tolerates the new `handover` module name (`test_foundation.py:52-56`).
- Rule 5 accepts `core_handover.adapters_module` once the set is extended (`test_sessions.py:318-333`).
- The tuple loop's retarget to `_send_profile_callback` does reach the wrapper.
- The route write guard already answers 403 before parse, DB or `registry.call` (`http.py:128-129`).
- The count path 523 → 527 → 533 holds, provided finding 1 is fixed.

## Findings

**1. major — the text implies a fifth Commit A test, which gives 528, not 527** (plan :104-105 against :119 and :138)
- **Evidence:**
  - The `test_handoffs` bullet says "new structural test proves core `handoffs` reads".
  - Step 6 adds "exactly four" methods, all in `test_handover`, and the gate is 527.
  - A developer who follows the bullet literally adds a method to `test_handoffs.py`, gets 528, and stops with `blocking:` on the count.
- **Fix:**
  - Put the core-reads proof inside an existing F11 method, `test_f11_import_direction_and_callback_failures`. It checks that `handover` reads `handoffs._seat_handoff`, `_auto_name` and `_claim_seat_handoff_text` through the module attribute.
  - State that `test_handoffs.py` gets no new method.

**2. minor — real patch calls in the F11 test files would trip the older scanners** (plan :127-132)
- **Evidence:**
  - The F10 scanner records every string literal iterated in any `for` loop, per file (`test_handoffs.py:710-714`). It then flags any `f"anjir.{…}"` or `"anjir."+…` patch in the same file whose literals meet the F10 names (`:766-780`).
  - It also fails any string patch of an F10 name whose module is not `anjirlib.core.handoffs` (`:756-757`). So a patch like `"anjirlib.core.handover.handoffs._seat_handoff"` goes red.
  - F6 rule 5 flags a real `mock.patch("anjir.ADAPTERS")` in any test without a `FACADE_ADAPTER_TESTS` key (`test_sessions.py:170-174`, `:314-317`).
  - The plan does not say that the F11 mutations and controls are in-memory sources.
- **Fix:**
  - State that every scanner mutation and control is a virtual source fed to the F11 scan function, never a real patch call in a test file. This is what F10 round 3 did.
  - State that the core-reads proof patches with receiver `handoffs` (object form) or with the string `anjirlib.core.handoffs.<n>`, never through `core_handover.handoffs` as a string.

**3. minor — the wait-bound assertion is not specified** (plan :135, :153-154, :169)
- **Evidence:**
  - Row 63 keeps the loop unchanged, with the bound checked before each poll. The dry run measured an overshoot of up to 10.2 s.
  - "Verifies wait bound" allows a literal `sum(polls) <= HANDOVER_ACCEPTED_WAIT`. That assertion fails against the unchanged loop.
- **Fix:**
  - Require the existing assertion shape for both test 4 and the API accept test: `WAIT <= sum(polls) < WAIT + 2*POLL`, as in `test_handover.py:477-478`.
  - Name the "wait" mutation explicitly, for example dropping the `clock() >= end` check or changing the bound.

**4. minor — Commit C has no exact staged-file list and incomplete conflict mechanics** (plan :180-193)
- **Evidence (staging):**
  - The F10 plan named every file PM stages, including `docs/decisions.md`, the intent, the specs, the plan and the review records.
  - Revision 2 says only "release evidence". It omits `docs/decisions.md`, where rows 61-63 are F11 records. It also omits this plan, which the baseline treats as untracked (:43).
- **Evidence (conflicts):**
  - F10 allowed a `docs/decisions.md` conflict; revision 2 now makes it `blocking:`.
  - There is no `git add` of resolved files before `git stash drop`.
  - Running `uv lock` over a `uv.lock` that still has conflict markers is not a defined step.
- **Fix:**
  - List every file PM stages in C: `pyproject.toml`, `uv.lock`, `CHANGELOG.md`, `docs/roadmap.md`, `docs/decisions.md`, this plan, the F11 spec if it changed, and each existing `f11-*` review record.
  - For `uv.lock`, restore the rebased copy with `git checkout HEAD -- uv.lock`, set 0.17.0 in `pyproject.toml`, run `uv lock`, then `git add` the resolved files, then `git stash drop`.
  - Allow `docs/decisions.md` to resolve by keeping both complete rows.

**5. minor — the registry-guard wording is inaccurate** (plan :107)
- **Evidence:** `test_api.py:288-306` has one shared `spy` over four patched seams and a single `spy.assert_not_called()`, not four `assert_not_called` guards.
- **Fix:** reword to "retarget the `_handover_checks_safely` seam to `core_handover`, keeping all four patched seams on the one spy and its `assert_not_called`". Add the `core_handover` import to `test_api.py`.

## New literal dry run before development

No, provided finding 1 is fixed in the text:
- Revision 2's code-affecting changes are the same edits the revision-1 dry run already made itself and ran green at 527/533 on both interpreters: `FACADE_SEND_STUBS` kept, three allowlist tuples removed, accept-only `adapters=ADAPTERS`, the `FACADE_ADAPTER_TESTS` key, literal-loop expansion, and a distinct-wrapper mutation.
- The one product change the dry run did not make is moving the handoffs bind into core. The existing identity asserts still pass with it (`test_handoffs.py:637-638`, `test_notices.py:545`).
- The rest are additions to test content: the subprocess bind check, the status spy, `redirect_stdout`, the enum, the AST no-SQL proof, and the registered-but-not-alive case.
- Code review and QA verify the delivered tests. Row 59 is the precedent from F10.
