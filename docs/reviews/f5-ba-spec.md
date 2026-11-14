# F5 BA spec review (Fabian, claude-fable-5-1, headless plan mode), spec revision 1

Run 2026-09-28 09:44-09:47 WIB. Report verbatim:

blocking: F5 narrows foundation §4 `protocol` scope (gate rules, `waive`/`adopt`, the `extend` operation) with no logged decision and no owning slice, and acceptance checks contradict the fixed test count.

Review was read-only; no file changed. Tests were discovered, not run: 486 on both `python3` and `python3.12`, matching the spec.

## Blocking

1. **Scope reduction has no decision and no owner.** Foundation assigns `protocol.py` "hops, scope, claim_replies, open_blocks, gate rules" (`docs/specs/2026-09-25-anjir-foundation-design.md:246`). The spec keeps `waive`, `adopt` and `gate` in the facade (`docs/specs/2026-09-28-anjir-f5-design.md:69-71`) and defers them to "a later slice" without naming it (`:76-77`).
   - The dependency reasoning holds: `waive` uses `_deliver_from_anjir` (`anjir.py:953-978`), `adopt` and `gate` use `_session_dead` and `ADAPTERS` (`anjir.py:985-1015`).
   - `docs/decisions.md` has no row for this deviation. F3 logged the same kind of deferral (`docs/decisions.md:10`).
   - Roadmap rows F6-F11 name no slice for it (`docs/roadmap.md:61-66`). F5 would close with the rules orphaned.
   - Needed: a pm decision row plus a named owning slice in the spec.

2. **`extend` operation ownership is unstated.** The spec says AD3 has no `protocol` operation (`f5-design.md:24-26`). AD3 lists `extend`, `waive` and `adopt` as write operations (`foundation-design.md:110`), and F5 moves the `extend` implementation (`f5-design.md:41`).
   - Foundation §5 rule 1 gives `protocol` no step (b) (`foundation-design.md:273`), so the spec follows it. The foundation is ambiguous here.
   - The spec must name the slice that registers `extend`, or route the question to pm. I cannot decide it.

3. **Acceptance checks 4 and 5 conflict with checks 1 and 2.** The count must stay 486 (`f5-design.md:189-195`), yet checks 4 and 5 need new assertions: object identity, no duplicate definition, DB patch target (`:201-209`).
   - The existing surface test checks name presence only (`tests/test_foundation.py:47-51`).
   - The spec must state either "new tests, count becomes 486+N" or "manual QA script, no suite change". F3 went 476 to 486.
   - In the parallel case, the second PR's baseline changes if the first adds tests. Spec is silent.

## Non-blocking

4. **Textual merge conflict in either order.** `STALE_RESERVED` (F5) and `STALE_AFTER` (F4, `f4-design.md:42`) sit on adjacent lines (`anjir.py:89-90`). No import cycle, but manual conflict resolution can drop `STALE_AFTER`. Check 7 (`f5-design.md:213-216`) covers only F5-only and F4-then-F5; add F5-then-F4 and an `import_surface.txt` check after the second merge.

5. **Sibling contradiction.** F5 calls `_log_size` and `_session_dead` "F4 adapter responsibility" (`f5-design.md:67`). F4's move table contains neither (`f4-design.md:40-48`). No name is lost, but the rationale is wrong.

6. **Release step missing.** Both PRs bump version, CHANGELOG and roadmap row. The spec does not say how the second merge gets its number.

7. **Check 3 cannot show every §4.1 invariant.** It names `tests/test_protocol.py` and `tests/test_verdicts.py` (`f5-design.md:196-200`). Project scope and duplicate conversation are tested only through the outbox drain (`tests/test_outbox.py:144,176`). No direct `_check_scope` test exists.

8. **Non-protocol classes stay in the protocol test home.** `TestVerdictParse` and `TestReplyState` remain in `tests/test_protocol.py` (`:144`, `:157`). Acceptable, but name their owning slices.

9. **Intent trace.** Parallel GO is the pm's reading of the user's words (`docs/intent/f5.md:9`). The reading is reasonable. `docs/decisions.md` has no row for it, though the spec cites that file as scope source (`f5-design.md:5`).

## Verified correct

- Moved functions use only `tx`, `event`, `_col`, `AnjirError`, `time`, `os`, `sys`; no adapter or session call (`anjir.py:87-277`, `658-664`).
- No test patches a moved name on `anjir`. `mock.patch.object(anjir.time, "time")` patches the shared module and still reaches `protocol` (`tests/test_foundation.py:176,197`).
- All 18 moved names, plus `STALE_AFTER`, are in `testdata/import_surface.txt`.
- Invariants in §4.1 match current code behaviour.

---

# Re-review of spec revision 2 (Fabian, claude-fable-5-1), 2026-09-28 09:52-09:54 WIB. Report verbatim:

blocking: boundary ledgers F4/F5 disagree on owner for 5 names (`_log_size`, `_alive_cached`, `waive`, `adopt`, `gate`); two helpers end up with no slice that moves them.

Read-only review, no file changed. Tests not run. F5 ledger line numbers checked against `anjir.py` with grep: all correct.

## Blocking

1. **`_log_size` and `_alive_cached` have two owners.**
   - F5: both "stay, owner F4 `adapters`" (`docs/specs/2026-09-28-anjir-f5-design.md:107-108`).
   - F4: both "stay, owner F6 `sessions`" (`f4-design.md:60`, `:68`).
   - F4 does not move them, F5 says F4 owns them. Result: no slice moves them.
   - Cause: decision row 18 is ambiguous (`docs/decisions.md:18`). Both helpers take no `conn`, but take a session row `s` as input (`anjir.py:667`, `anjir.py:1402`). Each spec picked a different reading.
   - F5 §7 marks N5 "Resolved" (`f5-design.md:318`). Not resolved.
   - Needed: pm states which reading of row 18 binds; then both specs carry same owner.

2. **`waive`/`adopt`/`gate` completion slice differs.**
   - F5: `adopt` and `gate` in F6, `waive` in F8 (`f5-design.md:117-119`, `:134-139`).
   - F4: all three "post-F7 composite protocol" (`f4-design.md:65-67`). F6 is not post-F7.
   - Decision row 19 lets the F5 spec name the slice from code (`docs/decisions.md:19`). F5 reading matches code: `adopt` needs `_session_dead`, `get_session` (`anjir.py:985-1000`); `gate` needs `session_by_native`, `project_id`, `_session_dead` (`anjir.py:1003-1043`); `waive` needs `_deliver_from_anjir` (`anjir.py:953-982`).
   - Needed: one answer in both specs. B1 stays open until then.

## Non-blocking

3. **`TestReplyState` owner conflicts with F4.** F5 assigns it to F7 `send` (`f5-design.md:126`, `:129-131`). The class tests `reply_state` and `status_text` (`tests/test_protocol.py:157-190`). F4 assigns `reply_state` to F8 `notices` (`f4-design.md:77`).

4. **Check 3 still cannot show direct scope rejection.** The only non-outbox scope test is `tests/test_send.py:25`. The focused run omits `tests/test_send.py` (`f5-design.md:264-266`). N=3 fixed, so no new `_check_scope` test. Add that file to the run, or reword "direct".

5. **`waive` dependency `NOTICE_SENDER` has no ledger row** (`anjir.py:552`, used at `anjir.py:977`). F5 claims ledger is exhaustive (`f5-design.md:67-68`).

6. **Roadmap has no carry-over for completion.** F6 and F8 rows name no `protocol` completion work (`docs/roadmap.md:61`, `:63`). Pm item, not spec defect.

7. **Cycle risk in later completion not stated.** Completed `protocol` would import `sessions`/`notices`, against foundation order (`foundation-design.md:291-293`). F5 §6 routes it to review (`f5-design.md:304-308`). Acceptable; F6 spec must check it.

8. **F4 line reference wrong (for F4 author).** `_decode_output_text` is at `anjir.py:427`; F4 says `:441` (`f4-design.md:58`). F5 correct (`f5-design.md:103`).

## Earlier findings

| Finding | Status |
| --- | --- |
| B1 scope reduction | Decision logged (`decisions.md:19`); open due to finding 2 |
| B2 `extend` owner | Resolved: FA (`f5-design.md:26-29`) |
| B3 test count | Resolved: 486+3=489 (`f5-design.md:252-259`); F4 same (`f4-design.md:137-139`) |
| N4 merge order | Resolved (`f5-design.md:279-282`) |
| N5 helper ownership | Not resolved, see finding 1 |
| N6 release number | Resolved: 0.14.0 / 0.15.0, matches F4 (`f4-design.md:106-109`) |
| N7 scope evidence | Partial, see finding 4 |
| N8 test class owners | Partial, see finding 3 |
| N9 intent trace | Resolved (`decisions.md:16`) |

## Verified correct

- All other shared ledger names agree: `STALE_AFTER`, `STALE_RESERVED`, `_home`, `_newest`, `_scan_back`, `_read_from`, both parsers, `DELIVERY_PARSERS`, `delivery_state` (F7), `Claude`, `Codex`, `ADAPTERS`, `_socket_accepts`, `_session_dead` (F6), `send`, `claim_replies`.
- Spec still matches `docs/intent/f5.md:9-14`: pure move, parallel up to PR, no product change.
- No operation step, per foundation §5 rule 1 (`foundation-design.md:273`).

---

# Re-review of spec revision 3 (Fabian, claude-fable-5-1), 2026-09-28 09:59-10:00 WIB. Report verbatim:

OK

Read-only review, no file changed. Tests not run. All 53 `anjir.py` line references in the F5 ledger checked with grep: correct.

## Earlier findings

| Finding | Status |
| --- | --- |
| B1 scope reduction | Resolved: `adopt`/`gate` F6, `waive` F8 (`f5-design.md:119-121`, `:137-142`); decision logged (`docs/decisions.md:19`, `:21`) |
| B2 `extend` owner | Resolved: FA (`f5-design.md:26-29`) |
| B3 test count | Resolved: 486+3=489 (`f5-design.md:263-270`) |
| Re-review B1 `_log_size`/`_alive_cached` | Resolved: both specs say F4 moves them (`f5-design.md:108-109`; `f4-design.md:63`, `:71`). Code confirms no `conn`, no SQL (`anjir.py:667-676`, `:1402-1413`) |
| Re-review B2 completion slice | Resolved: F4 now matches (`f4-design.md:68-70`) |
| Re-review N3 `TestReplyState` | Resolved: F12 in both (`f5-design.md:128-129`; `f4-design.md:82-83`) |
| Re-review N4 scope evidence | Resolved: `tests/test_send.py` added (`f5-design.md:275-277`); test exists at `tests/test_send.py:25` |
| Re-review N5 `NOTICE_SENDER` row | Resolved (`f5-design.md:118`) |
| Re-review N6, N7, N8 | Accepted as routed (`f5-design.md:340-342`; `docs/decisions.md:21`) |

## Ledger agreement F4/F5

All 25 shared names carry the same owner slice in both specs: `STALE_AFTER`, `STALE_RESERVED`, `_home`, `_newest`, `_scan_back`, `_read_from`, `claude_delivery_state`, `codex_delivery_state`, `DELIVERY_PARSERS`, `delivery_state`, `Claude`, `_decode_output_text`, `Codex`, `ADAPTERS`, `_socket_accepts`, `_log_size`, `_alive_cached`, `_session_dead`, `send`, `_deliver_from_anjir`, `NOTICE_SENDER`, `waive`, `adopt`, `gate`, `claim_replies`, `reply_state`, `TestReplyState`. Names listed in only one ledger have no conflicting owner.

## Non-blocking

1. **F4 line reference wrong (for F4 author).** `NOTICE_SENDER` is defined at `anjir.py:552`. F4 says `:1208` (`f4-design.md:81`); the nearest use is `:1204`. F5 is correct (`f5-design.md:118`). Owner agrees, so no ledger conflict.

2. **`NOTICE_SENDER` has an F6 consumer.** `upsert_session` uses it (`anjir.py:557-558`) and is F6 `sessions` (`f4-design.md:85`). The constant moves in F8 (`docs/decisions.md:21`). F5 basis names only the notice consumer (`f5-design.md:118`). F6 `sessions` would need the name before its owner moves it. Outside F5; pm item for the F6 spec.

3. **Facade import placement unstated.** F4 requires its import inside the hook-safe `try` block (`f4-design.md:35-38`; `anjir.py:19-25`). F5 says only that the facade "imports its moved names" (`f5-design.md:218-219`). The F3 envelope import sits outside the guard (`anjir.py:222-223`), so either placement has precedent. A protocol import failure in a hook would then take a different exit path than an adapter import failure. Plan author should state placement.

4. **Structural test (c) second half is vague.** "No moved name is patched on `anjir`" (`f5-design.md:267-269`) does not say how the suite asserts it (source scan of `tests/`, or something else). Current state is true: no moved name appears among `mock.patch.object(anjir, ...)` targets. Plan must define the assertion.

5. **Two test classes unnamed.** `TestVerdictVisibility` and `TestB2bReviewFixes` (`tests/test_verdicts.py:336`, `:374`) are not listed in §5.1 (`f5-design.md:246-250`). Neither calls a moved name directly, so they stay by default. One sentence would close it.

## Verified correct

- Spec matches `docs/intent/f5.md:9-14`: pure move, parallel up to PR, no product change. Foundation §4 `protocol` scope (`foundation-design.md:246`) is covered by the move list plus the named F6/F8 completion.
- No step (b), per foundation §5 rule 1 (`foundation-design.md:273`).
- Call-time lookup through `db.tx`/`db.event`/`db._col` (`f5-design.md:48-50`) follows foundation §5 rule 3.
- `TestEnvelope` holds only `test_claim_replies` (`tests/test_protocol.py:132-141`), so the rename matches F5 ownership.
- `_log_size`, `_alive_cached`, `_socket_accepts`, `STALE_AFTER`, `NOTICE_SENDER`, `reply_state` are all in `testdata/import_surface.txt`.
- Release order and rebase rule match F4 (`f5-design.md:295-301`; `f4-design.md:112-118`).

Note: session ran in plan mode; no plan file written because task is review only.
