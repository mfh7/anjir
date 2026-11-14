# F7 BA spec review (Fabian, claude-fable-5-1, headless plan mode), spec revision 1

Run 2026-09-29 05:44-05:47 WIB. Report verbatim:

blocking: step (b) `send` operation has no verifiable contract (open identity question plus unstated resend, new-conversation and side-effect rules), and the version and F8-seam statements contradict the F8 spec.

No file changed. Baseline confirmed: 502 tests OK on `python3` under `env -i`; `python3.12` not run.

## Blocking

1. **Identity for the operation is left open, so step (b) acceptance cannot be checked.** Spec `:138-144` defers it and calls the resolver shape "not verified". The code answers half of it: `anjirlib/core/identity.py:5-17` returns `principal`, `harness`, `native_id`, `name` for both Claude and Codex. The other half is a product question: CLI `send` is Claude-only (`caller_session`, `anjirlib/core/sessions.py:124-129`), while Codex sends through the outbox (`anjir.py:1195`, `1280`). The spec must state what the operation does for a Codex, unregistered (`name: None`) and `terminal` identity. The F6 precedent refuses Codex (`docs/decisions.md:27`). PM must log this decision; I cannot answer it.

2. **Operation input contract is not stated.** Spec `:113-116` says "make the existing constraints explicit" but does not list them. Missing:
   - **Resend:** core `send` does not resolve a resend. The CLI calls `resolve_resend` first and forbids `--conv` and `--new` with it (`anjir.py:2688-2693`). The spec lists both `conv` and `resend_of` as inputs and calls `resolve_resend` "internal".
   - **New conversation:** `--new`, `--cross-project`, `--max-hops`, the scope pre-check and the empty-conversation rollback live in the CLI (`anjir.py:2696-2715`). The spec does not say whether the operation sends only into existing conversations.
   - **Side effects:** the CLI runs `_handover_checks_safely` and `start_watcher` after a send (`anjir.py:2717-2723`). Without the watcher, deadline and seen notices never fire for an operation send. The spec must state inclusion or exclusion, as F6 `register` did (`anjirlib/api/ops_sessions.py:44-49`).
   - **Errors and hidden parameters:** how `AnjirError` surfaces, and that `msg_id`, `sender_model` and `adapters` are not inputs.

3. **Version rule contradicts the F8 spec.** F7 `:132-134` says the first sibling to merge releases 0.15.0 and the second 0.15.1. F8 `:24-26` says 0.14.1 and 0.14.2. `docs/decisions.md:33` does not define the mixed case. If F8 merges first, it is 0.14.1 and F7's statement is false. PM must log one rule and both specs must quote it.

4. **F7 describes the F8 seam wrongly and states no rebase duty.** F7 `:46` says F8 "keeps calling `anjir.delivery_state`". F8 forbids importing the facade and uses a bind seam, `_bind_delivery_state` (F8 `:60-67`). From the code, either merge order is safe and has no cycle, so the "yes, parallel" answer holds. F7 must still add:
   - when F7 merges second, keep the bind line, placed after the `core.send` import;
   - the combined-tree test asserts the bound callable is `anjirlib.core.send.delivery_state`;
   - the second notices caller, `notify_codex_seen` (`anjir.py:1247`), which the ledger omits.

## Non-blocking

5. Stay list `:28-33` omits `notify_codex_seen` by name. It attributes `watch_lock` to F8 ownership, but F8 keeps it in the facade (F8 `:33`).
6. `TestVerdictSend` lives in `tests/test_verdicts.py:6` on `VBase`. Spec `:81-83` does not give its destination file.
7. Three CLI tests patch `anjir.ADAPTERS` and reach `send` through `main` (`tests/test_send.py:341`, `tests/test_verdicts.py:94`, `:359`). After the move these patches no longer reach `send`. Rule `:84-89` covers this; name the sites for the plan.
8. HTTP test wording `:127-128`: no paired principal exists before FA. `anjirlib/api/http.py:128-129` refuses every write before it reads the body, so "schema-valid paired request" is inaccurate. The named mutation edits shared `http.py`, not F7 code.
9. Reference `anjir.py:2682-2727` runs into the `waive` arm; the send arm ends at `:2724`.
10. F8 move table (F8 `:32`) omits `flush_notices`, though F8 test 1 mutates it. This is an F8 defect, relevant to the combined tree.

## Confirmed

- The three moved names and their line ranges match the code (`anjir.py:96-112`, `186-337`).
- `send`, `resolve_resend` and `delivery_state` reference no notices name.
- No test patches `anjir.send`, `anjir.resolve_resend` or `anjir.delivery_state`.
- Step (b) is required by foundation `:110` and `:267-271`, and follows the F6 precedent (`docs/decisions.md:26`). Scope matches the intent record.

---

# Re-review of spec revision 2 (Fabian, claude-fable-5-1), 2026-09-29 05:52-05:58 WIB. Report verbatim:

blocking: §4.3 patch-site list is false against the code (one site reaches `gate`, three `send` sites are missing, two need a dual patch the rule forbids), and §5 contradicts itself on `cwd` (operation argument versus closed schema without it).

No file changed. Baseline: 502 OK on `python3` and `python3.12` under `env -i`.

## Blocking

1. **§4.3 site list wrong (spec `:94-97`).** The error comes from my revision-1 finding 7; the spec copied it.
   - `tests/test_verdicts.py:359` calls `main(["gate"])` and reaches `gate`, not `send` (`tests/test_sessions.py:47`). The facade passes `adapters=ADAPTERS` there (`anjir.py:2599`), so retargeting this patch breaks the seam.
   - Five sites reach `send` through `main` (`tests/test_sessions.py:46,57,58,63,65`): `tests/test_send.py:341`, `tests/test_verdicts.py:94`, `tests/test_handover.py:562`, `:581`, `tests/test_notices.py:244`. The spec names two of them.
   - The two handover sites also reach facade `_handover_checks_safely` (`anjir.py:2717`, default at `:905`). They need both the facade patch and the core patch. The text "no reached moved SUT may retain a facade adapter patch" forbids that.
   - The F6 structural test must change: `FACADE_ADAPTER_TESTS` holds the five `send` entries (`tests/test_sessions.py:45-68`), and the allowed module set `{"sessions","core_sessions","protocol"}` at `:296-298` rejects a `send.adapters_module` patch. The spec does not say so.

2. **`cwd` contradiction in §5.** Spec `:118` and `:125-126` make `cwd` an explicit operation argument. The closed schema at `:129-135` does not list it and rejects unknown fields. `registry.call` passes only schema args (`anjirlib/api/registry.py:40-48`), so `cwd` cannot arrive. Core `send` uses no cwd (`anjir.py:186-313`), and decision row `docs/decisions.md:35` names none. The spec must pick one: drop `cwd` (F6 `sessions` precedent, `anjirlib/api/ops_sessions.py:24`) or add it to the schema. Test bullet `:148` ("identity/cwd") depends on the answer.

## Revision-1 findings

- B1 identity: resolved, matches `docs/decisions.md:35` and `anjirlib/core/identity.py:5-17`.
- B2 contract: resolved except the `cwd` point above.
- B3 versions: resolved. Spec `:159-160`, F8 `:24-26` and `docs/decisions.md:34` agree.
- B4 seam: resolved. Spec `:48,55-59` matches F8 `:60-77` and `docs/decisions.md:38`. Either merge order is safe from the code: `send`, `resolve_resend` and `delivery_state` read no notices name, and neither module imports the other.
- 5, 6, 8, 9, 10: resolved. 7: not resolved (blocking 1).

## Non-blocking (plan input)

3. "Non-empty" `recipients` (`:129-130`) is not expressible: `registry.check` has no `minItems` (`registry.py:66-85`). Core `send` with `[]` returns `(msg_id, {})` and writes no message. State that the operation body rejects it with `ValueError` before any write.
4. Counts 505/509 (`:107,157`) hold only from base 502. If F8 merges first the base is 506 (F8 `:122-123`). State that the rebase restates counts, as `docs/decisions.md:20` did for F4/F5.
5. Spec `:57-59` requires a combined-tree test but does not say which of the "exactly three" methods holds it. On an F7-only tree `anjirlib.core.notices` does not exist, so the check must be conditional.
6. Spec `:14-15` and `:33` say the process-spawn boundary stays in the CLI. `docs/decisions.md:37` moves `start_watcher` into `notices`. The stay list is correct; the wording is stale.
7. `TestDeliveryState` (`tests/test_adapters.py:233`) tests an F7-owned name and is not in the `:85` list. It passes `adapters` explicitly and patches nothing, so it needs only a stated owner.

## Confirmed

- Moved names and ranges match the code (`anjir.py:96-112`, `186-337`); CLI send arm is `:2682-2724`.
- No test patches `anjir.send`, `anjir.resolve_resend` or `anjir.delivery_state`.
- Step (b) is required by foundation `:110` and `:267`; scope matches `docs/intent/f7.md`.
- No open product question remains; both blocking items are spec corrections for the spec author.

---

# Re-review of spec revision 3 (Fabian, claude-fable-5-1), 2026-09-29 06:02-06:05 WIB. Report verbatim:

blocking: §4.3 contradicts itself. It requires the two handover tests to keep a facade `anjir.ADAPTERS` patch, and also orders all five `send` entries removed from `FACADE_ADAPTER_TESTS`; the F6 structural test then fails for those two tests.

No file changed. Suite not run this round; all findings come from reading code.

## Blocking

1. **§4.3 dual patch versus map removal (spec `:101-105`).**
   - F6 check 5 requires every test with an `anjir.ADAPTERS` patch to be a key in `FACADE_ADAPTER_TESTS` (`tests/test_sessions.py:290-293`). Keys are per enclosing test (`:244-249`).
   - Both handover tests must keep the facade patch:
     - `tests/test_handover.py:562` runs `main(["register"])`, a facade pass-through.
     - `tests/test_handover.py:581` reaches `handover_checks`, which defaults to facade `ADAPTERS` (`anjir.py:905`), and asserts the notice delivered to `pm`.
   - Applied literally, removing `TestHandoverWiring.test_a_failing_check_never_breaks_the_command_and_is_recorded` and `TestHandoverWiring.test_send_runs_the_checks` (`tests/test_sessions.py:57-58`) fails with "unclassified facade ADAPTERS patch".
   - Required correction: remove three entries (`TestVerdictSend.test_cli_verdict_flags`, `TestSendScopeCli.send`, `TestWatcher.test_cli_send_starts_watcher_unless_fyi`). Keep the two handover keys, relabelled to the facade function they reach (`register` / `handover`). The `send.adapters_module` allowlist still covers all five.
   - My revision-2 finding listed "five `send` entries" without this split; the spec copied it.

## Earlier findings

- **Rev 2 B1:** site list is now correct. The five sites and the `gate` site at `tests/test_verdicts.py:359` match the code. The map instruction is not resolved (blocking 1 above).
- **Rev 2 B2 (`cwd`):** resolved. Spec `:138,147` matches `docs/decisions.md:40` and `anjirlib/api/registry.py:40-47`.
- **Rev 2 finding 3:** resolved. Spec `:145-147` rejects empty `recipients` in the operation body.
- **Rev 2 finding 4:** resolved. Counts 505/509/513 and 506/513 agree with F8 `:131-135`.
- **Rev 2 findings 5, 6, 7:** resolved (spec `:58-62,115`; `:14-16`; `:106-107`).
- **Rev 1 B1-B4:** remain resolved. Versions at spec `:175-177` match `docs/decisions.md:34` and F8 `:24-26`.

## Parallel answer

Yes, parallel is safe in either merge order.
- `send`, `resolve_resend` and `delivery_state` read no notices name (`anjir.py:96-112,186-337`).
- Outbox callers pass `adapters=` explicitly (`anjir.py:1195,1280`), so the default change does not reach them.
- F8's bind seam (F8 `:65-84`) matches spec `:50,56-62`. Neither module imports the other.

## Non-blocking (plan input)

2. Spec `:129` does not say `anjirlib/api/http.py:7` must import `ops_send`. Without it the HTTP test gets 404 (`http.py:126-127`), not 403.
3. Both slices edit the same allowlist set (`tests/test_sessions.py:298,306`) and the same test (`tests/test_notices.py:241-247`). The rebase must keep both edits; neither spec says so.
4. Spec `:88-89` says five test classes "move with the send group" but names no destination. They already sit in `tests/test_send.py` and call the facade with explicit `adapters`. State "stay in place, unchanged" or name the file.
5. Spec `:165-166`: "raising registry double" does not say which map raises. State that facade `ADAPTERS` raises and `send.adapters_module.ADAPTERS` holds the fake.
6. §7 row 7 (spec `:195`) still says "all three CLI-through-main sites". Mark it superseded by §8.

## Confirmed

- Scope matches `docs/intent/f7.md` and foundation `:110,248,267`.
- No test patches `anjir.send`, `anjir.resolve_resend` or `anjir.delivery_state`.
- `anjir.time.time` patches (`tests/test_foundation.py:176,197`) target the shared module and survive the move.
- No open product question. Blocking 1 is a spec correction for the spec author.

---

# Re-review of spec revision 4 (Fabian, claude-fable-5-1), 2026-09-29 06:06-06:09 WIB. Report verbatim:

OK

No file changed. Suite not run this round; only docs differ from `8ed097c`. All findings come from reading the code.

## Revision 3 findings

1. **Blocking 1 (§4.3 map versus dual patch): resolved.** Spec `:106-109` removes only three keys and keeps the two handover keys.
   - Removed keys match `tests/test_sessions.py:46,63,65`.
   - Kept keys match `tests/test_sessions.py:57-58`. Label `register` is correct: `tests/test_handover.py:564` runs `main(["register"])`. Label `handover` is correct: `tests/test_handover.py:581-583` reaches `handover_checks`.
   - F6 check 5 (`tests/test_sessions.py:290-298`) passes once `send` joins the allowed set, which spec `:109-110` requires.
2. **Non-blocking 2 to 6: resolved.**
   - `ops_send` import: spec `:133-134` against `anjirlib/api/http.py:7`.
   - Rebase keeps both slices' test edits: spec `:185-187`.
   - Destination of the five test classes: spec `:88-89`.
   - Which map raises: spec `:170-171`.
   - Superseded §7 row: spec `:205`.

## Earlier findings

3. **Revision 1 B1-B4 and revision 2 B1-B2 stay resolved.**
   - Identity, contract and `cwd`: spec `:140-161` matches `docs/decisions.md:35,40`.
   - Versions: spec `:181-183` matches `docs/decisions.md:34` and F8 `:24-27`.
   - Counts 505/509/513 and 506/513: spec `:177-179` matches F8 `:131-135`.
   - Five send sites plus the `gate` site match the code: `tests/test_send.py:341`, `tests/test_verdicts.py:94,359`, `tests/test_handover.py:562,581`, `tests/test_notices.py:244`.

## Parallel answer

4. **Yes, parallel is safe in either merge order.**
   - `send`, `resolve_resend` and `delivery_state` read no notices name (`anjir.py:96-112,186-337`).
   - The only `send` callers are `anjir.py:1195,1280,2706`. The outbox callers pass `adapters=` explicitly.
   - `delivery_state` callers are `anjir.py:375,1247,1959`. F8 reaches the first two through its bind seam (F8 `:65-84`), so neither module imports the other.
   - F7 leaves the CLI send arm unchanged (spec `:161`). F8 alone edits `anjir.py:2720`, so no name is lost.

## Non-blocking (plan input)

5. **New guard test needs a map key.** Spec `:170-171` has the third operation test patch facade `anjir.ADAPTERS` with a raising double. F6 check 5 then fails with "unclassified facade ADAPTERS patch" unless the plan adds that test to `FACADE_ADAPTER_TESTS`. Spec `:112` should also name this guard as an allowed facade patch.
6. **§4.1 wording contradicts §4.3.** Spec `:88-89` says the five classes stay "unchanged" and pass explicit `adapters`. `TestSendScopeCli.send` goes through `main` with a facade patch (`tests/test_send.py:338-343`), and spec `:99` retargets it. §4.3 is the specific rule; fix the §4.1 sentence.
7. **`agent_http` is not in the refusal list.** Spec `:140-142` says "accepts only", which covers it, but the test bullet `:167-168` names three identities. `anjirlib/core/identity.py:20-22` gives a fourth; the F6 `register` doc names it (`anjirlib/api/ops_sessions.py:47-48`).
8. **Stored callback attribute has no name.** Spec `:59-62` makes the F7 third method read F8's stored callback. F8 names only `_bind_delivery_state` (F8 `:65`). The slice that merges second must use the real attribute name.
9. **HTTP test wording.** Spec `:173` says "Claude paired request". HTTP always resolves `identity.http_agent()` (`http.py:145`) and refuses at `:128-129`. The test is a schema-valid body on `/v1/send`.
10. **Note for FA, not F7.** `identity.from_env` prefers `CODEX_THREAD_ID` (`identity.py:9-11`); CLI `caller_session` reads only the Claude id (`anjirlib/core/sessions.py:124-129`). With both set, the CLI sends and the operation refuses. No effect while the CLI does not call the operation.

## Confirmed

- Scope matches `docs/intent/f7.md` and foundation §3 AD3, §4 and §5 rule 1. `docs/roadmap.md:62` agrees.
- No test patches `anjir.send`, `anjir.resolve_resend` or `anjir.delivery_state`.
- `anjir._checkpoint` is patched only in the `register` test (`tests/test_api.py:291`), which does not reach `send`.
- No open product question remains.
