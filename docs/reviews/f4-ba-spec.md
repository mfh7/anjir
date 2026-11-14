# F4 BA spec review (Fabian, claude-fable-5-1, headless plan mode), spec revision 1

Run 2026-09-28 09:44-09:47 WIB. Report verbatim:

blocking: module membership in §2 conflicts with foundation §4 and with F5 spec; names unclassified, no recorded decision.

## Blocking

1. **`delivery_state` placement contradicts governing layout, unacknowledged.**
   - F4 spec:44 moves `claude_delivery_state`, `codex_delivery_state`, `DELIVERY_PARSERS`, `delivery_state` to `adapters.py`.
   - Foundation:245 gives `adapters.py` "Claude, Codex adapters, ADAPTERS registry, transcript helpers". Foundation:248 gives `send.py` "send, resend, delivery state".
   - F4 spec:5-8 says foundation governs. Spec names no deviation.
   - Partial backing exists for parsers only: `docs/reviews/f3-co-pm-spec.md:65` ("Leave `claude_delivery_state` and `codex_delivery_state` for F4"). Nothing covers `delivery_state` itself.
   - Side effect: placement forces `db._col` and `envelope` imports into adapters (spec:33-34; `anjir.py:359,373`).
   - Required: pm records decision in `docs/decisions.md` (same form as row :14), spec cites it. Not mine to decide.

2. **Live-probe and log helpers absent from both tables; F5 spec assigns them to F4.**
   - F5 spec:67 lists `_log_size`, `_session_dead` as "F4 adapter responsibility". F4 spec §2 (:40-65) names neither.
   - Also unclassified: `_socket_accepts` (`anjir.py:917`), `_alive_cached` (`anjir.py:1402`).
   - `decisions.md:8` (user authority): "Live probing remains F4 adapter scope". `_socket_accepts` and `_session_dead` are live probes (`anjir.py:930-948`).
   - Criterion inconsistent: `delivery_state(conn, m, adapters)` moves despite sessions SQL (`anjir.py:362`); `_session_dead(conn, name, adapters, ...)` has same shape, no verdict. `_log_size` (`anjir.py:667`) writes the offset `delivery_state` reads; pair gets split silently.
   - No runtime name lost (both specs leave them in facade). Ownership lost: after F4 closes, no slice owns them.
   - Required: one row per name, move or stay, with owner slice. F5 spec:67 aligned to same answer.

## Non-blocking

3. **`TestMidTurnReply` move rationale false for part of class.** Spec:158-159 says class "directly characterizes `Codex.saw_in_turn`". First test runs `anjir.codex_stop` and `anjir.send` (`tests/test_outbox.py:307-311`), which is outbox orchestration. State split rule, or keep that test in `test_outbox.py`. Count stays equal either way.

4. **Either-order merge has no acceptance check in F4.**
   - Spec:173-175 requires "F5 has no adapter-to-protocol back-edge"; not verifiable on F4 branch. F5 spec:213-216 has combined-tree check; F4 has none.
   - Textual conflict certain: F5 removes `anjir.py:87-89`, F4 removes `anjir.py:90` (adjacent). Wrong resolution drops `STALE_AFTER` or `STALE_RESERVED`.
   - Both PRs also bump version and CHANGELOG. Spec silent on who rebases.
   - Required: second PR rebases on master, reruns full suite and import-surface test on combined tree.

5. **Baseline count not stated.** Spec:151-154 says "record exact count". F5 spec:190-191 states 486. Not verified by me (no test run, read-only). State same number in F4.

6. **Decision log has no F4/F5 entry.** Spec:5 cites `docs/decisions.md` as scope source. Parallel GO exists only as pm reading in `docs/intent/f4.md:9`. User words (:5-7) name neither F4 nor F5. pm to add row; I cannot confirm that reading.

7. **Patch example misleading.** Spec:133-134 implies `anjir.subprocess.run` patch stops working. `tests/test_adapters.py:96,104` patch attribute `run` on shared `subprocess` module; effect identical before and after move. Redirect is harmless, reason is wrong.

8. **Facade import failure behaviour unspecified.** `anjir.py:19-25` guards core imports with hook-safe exit. Roster import at `anjir.py:32` sits outside guard. Spec does not say which form adapters import takes.

## Verified correct

- 20 `ADAPTERS` patches in six named files: counts 1/10/1/5/1/2 match spec:136-138.
- `TestAdapters`, `TestDeliveryState`, `TestPermissionMode` in `tests/test_adapters.py:5,112,180`.
- Dependency claim spec:84-87 matches `anjir.py:357-535`.
- `_session_dead` identity check `adapter is Claude` (`anjir.py:942`) holds under same-object re-export (spec:52-54).
- No import cycle: F5 spec:47-49 forbids adapters import; F4 spec:34-35 forbids protocol import.

No file changed. Verdict not sent through `anjir send`; plan mode allows read-only actions only.

---

# Re-review of spec revision 2 (Fabian, claude-fable-5-1), 2026-09-28 09:52-09:54 WIB. Report verbatim:

blocking: boundary ledgers of F4 and F5 disagree on 5 names; F4 placement of `_log_size` and `_alive_cached` contradicts decision row 18 it cites.

## Blocking

1. **`_log_size` and `_alive_cached`: F4 and F5 give opposite owners.**
   - F4 spec:60 and :68: stay, owner F6 `sessions`. F5 spec:107 and :108: owner F4 `adapters`.
   - `decisions.md:18` criterion: no DB connection means move to `adapters`; takes `conn` or reads session rows means F6.
   - Code: `_log_size(adapter, s)` (`anjir.py:667`) and `_alive_cached(s, adapters, cache)` (`anjir.py:1402`) take no `conn` and run no SQL.
   - F4 reason "reads session-record input" is not the row 18 criterion. Same reason would bar `Claude.is_alive(s)` and `Claude.log_path(s)` (`anjir.py:383,415`), which F4 moves.
   - Result: after both slices close, neither spec's owner matches the other. Earlier finding 2 not resolved.
   - Required: pm confirms reading of row 18; both specs carry the same row. Not mine to decide.

2. **`waive`, `adopt`, `gate`: owner slice differs.**
   - F4 spec:65-67: "post-F7 composite protocol" for all three.
   - F5 spec:117-119: `waive` F8, `adopt` F6, `gate` F6.
   - `decisions.md:19` gives the naming to the F5 spec. F4 must copy that answer or point to it, not state a third one.
   - Code supports F5 for `adopt` and `gate`: no `send` call, only `_session_dead`, `get_session`, `project_id` (`anjir.py:985-1025`). `waive` calls `_deliver_from_anjir` (`anjir.py:980`).

## Non-blocking

3. **Wrong line for `_decode_output_text`.** F4 spec:58 says `anjir.py:441`; definition is at `anjir.py:427`. F5 spec:103 is correct.

4. **`TestMidTurnReply` split still unclear.** F4 spec:156-160 moves "only" the test at `tests/test_outbox.py:324`. Class has 10 direct `saw_in_turn` tests (`tests/test_outbox.py:324-388`). State that all 10 move; only :307 stays. Shared `setUp` and `rollout` helper (:292-322) need a stated home.

5. **Structural test 3 proves little.** F4 spec:147-149: `adapters.subprocess` is the shared stdlib module, so the test passes before and after the move. Harmless, count stays 489.

6. **Decision citations by row number are fragile.** F4 spec:10 "rows 17--20" matches file line numbers today (`decisions.md:17-20`), not table row order. F5 cites by "row beginning ...". Use the same form.

7. **Ledger coverage is uneven, no conflict.** F4 omits `_deliver_from_anjir`, `get_session`, `session_by_native`, `project_id`, `resolve_resend` (F5 spec:111-116). F5 omits `conditions`, `watch`, `upsert_session`, `_send_profile`, `reply_state` and others (F4 spec:62,77-81). Owners do not conflict where both list a name.

## Earlier findings

| # | Status |
| --- | --- |
| 1 `delivery_state` | Resolved: F4 spec:56, `decisions.md:17`, F5 spec:110 agree. No DB or envelope import (spec:29-30). |
| 2 probes | Partly resolved: `_socket_accepts` and `_session_dead` agree in both specs. `_log_size` and `_alive_cached` open (finding 1). |
| 3 `TestMidTurnReply` | Partly resolved (finding 4). |
| 4 merge order | Resolved: spec:106-112, :174-177, `decisions.md:20`. |
| 5 baseline | Resolved: 486 + 3 = 489 (spec:137-139). Count not run by me. |
| 6 decision row | Resolved: `decisions.md:16`. |
| 7 patch claim | Resolved: spec:129-133. |
| 8 import guard | Resolved: spec:32-35 matches `anjir.py:20-26`. |

## Verified correct

- Moved names cover every dependency of `Claude` and `Codex` (`anjir.py:281-535`); no facade back-edge needed.
- Facade users of `_home`, `_scan_back`, `STALE_AFTER` (`anjir.py:2352,2612,2989,3325`) keep working through re-export.
- No test patches a moved name on `anjir`; 20 `ADAPTERS` patches unchanged.
- Version 0.13.0 now (`pyproject.toml:3`); 0.14.0 and 0.15.0 consistent in both specs.
- Scope matches `docs/intent/f4.md:13` and foundation §4 line 245, §5 rule 1 (no step b).

No file changed; no plan file written, because the task forbids file changes. Verdict not sent through `anjir send`: plan mode allows read-only actions only.

---

# Re-review of spec revision 3 (Fabian, claude-fable-5-1), 2026-09-28 09:59-10:00 WIB. Report verbatim:

OK

Both earlier blocks are resolved. The F4 and F5 ledgers agree on owner for every shared name. No new blocking gap. Tests not run (read-only).

## Non-blocking

1. **Wrong line for `NOTICE_SENDER`.** F4 spec:81 says `anjir.py:1208`. Definition is at `anjir.py:552`; F5 spec:118 is correct. `anjir.py:1204` is a use site only. Owner agrees (F8 `notices`).

2. **`TestMidTurnReply` helper range is imprecise.** F4 spec:164-166 moves "shared `setUp` and `rollout` helper at lines 292--322".
   - That range contains `payload` (`tests/test_outbox.py:303-305`) and the staying test (:307-314).
   - The staying test needs `setUp` and `payload` (`self.fake`, `self.ad`, `self.thread`), so `setUp` must exist in both homes.
   - `payload` stays in `test_outbox.py`; `rollout` (:316-322) moves. Plan author must state this. Count stays 489.

3. **Structural test 3 still proves little.** F4 spec:153-155: `adapters.subprocess` is the shared stdlib module, so the test passes before and after the move. Harmless.

4. **"Offset reset" listed under adapter tests.** F4 spec:174-176 names it as a focused adapter case. Those cases belong to `delivery_state` (`tests/test_adapters.py:156-173`), which stays in the facade per spec:159-162. Wording only.

5. **Roadmap carry-over still pending.** `decisions.md:21` puts the F6/F8 carry-overs in the slice docs commit. The F4 spec does not mention it; the pm owns it.

## Earlier findings

| Finding | Status |
| --- | --- |
| Rev 2 B1: `_log_size`, `_alive_cached` | Resolved. F4 spec:63,71 and F5 spec:108-109 both say F4 `adapters`, per `decisions.md:21`. Neither takes `conn` or runs SQL (`anjir.py:667-676`, `:1402-1413`). |
| Rev 2 B2: `waive`, `adopt`, `gate` | Resolved. F4 spec:68-70 matches F5 spec:119-121: `waive` F8, `adopt` and `gate` F6. |
| Rev 2 finding 3: `_decode_output_text` line | Resolved. F4 spec:61 says `anjir.py:427`. |
| Rev 2 finding 4: `TestMidTurnReply` split | Mostly resolved: 1 stays, 10 move (spec:162-167). Remainder in finding 2. |
| Rev 2 finding 5: structural test 3 | Unchanged (finding 3). |
| Rev 2 finding 6: citations by row number | Resolved. Spec cites rows by opening words (spec:10-13). |
| Rev 2 finding 7: uneven ledger coverage | Improved. F4 adds `_deliver_from_anjir`, `NOTICE_SENDER`, `reply_state`, `TestReplyState` (spec:80-83). |
| Rev 1 findings 1-8 | Remain resolved. |

## Ledger comparison

- **Agree, 27 shared names:** the 15 F4-moved names, `STALE_RESERVED`, `claim_replies`, `delivery_state`, `send`, `_session_dead`, `waive`, `adopt`, `gate`, `_deliver_from_anjir`, `NOTICE_SENDER`, `reply_state`, `TestReplyState`.
- **F4 only, no conflict:** `conditions`, `notify_codex_seen`, `codex_stop`, `codex_messages`, `pred_tail`, `register_claude`, `session_start`, `upsert_session`, `_send_profile`, `watch`.
- **F5 only, no conflict:** `project_id`, `get_session`, `session_by_native`, `resolve_resend`, `main`, `outbox_write`, `handover_offer`, `claim_text`, `inbox_text`, `TestVerdictParse`, and F5's own 18 moved names except the two shared.
- **Line references:** all F4 lines match `anjir.py` except `NOTICE_SENDER` (finding 1).

## Verified correct

- Moved ranges (`anjir.py:281-356`, `:376-536`) reference no `ADAPTERS`, `conn`, `_col`, `envelope_header`, or session helper. No facade back-edge needed.
- `_alive_cached` and `_log_size` callers (`anjir.py:755,1420,1423,1528,1537,1583`) stay in the facade and work through re-export.
- No test patches a moved name on `anjir`. The 20 `ADAPTERS` patches are unchanged.
- `testdata/import_surface.txt` already lists `_alive_cached`, `_log_size`, `_socket_accepts`, `STALE_AFTER`, `ADAPTERS` (:56,99,129,45,1). F5 spec:144-148 is consistent with F4 spec:149-150.
- Scope matches `docs/intent/f4.md:13` and foundation :245, :248, :273, :290. The pure move adds no product behaviour (spec:17-25).

No file changed and no plan file written, because the task forbids file changes. Verdict not sent through `anjir send`: plan mode allows read-only actions only, so the pm must relay or record it.
