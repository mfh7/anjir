# F7 plan review: plan-review seat, technical judgment (claude-opus-5-5, headless read-only), plan revision 1

Run 2026-09-29 06:16-06:3x WIB. Report verbatim:

blocking: the plan requires F8 to store the callback in a private attribute `notices._delivery_state_callback`, but the F8 plan never defines it. Also, following the plan literally makes `send` raise `UnboundLocalError`.

I made this a read-only review: no repo file changed and I ran no test suite (the dry run is a separate seat). The same review is saved at `/Users/user/.claude/plans/seat-profile-binding-goofy-squid.md`.

1. **blocking — cross-slice attribute contract.** Plan `:43` asserts `notices._delivery_state_callback is anjir.delivery_state is core_send.delivery_state` and says "F8 must use that exact private attribute". The F8 plan (`f8/docs/plans/2026-09-29-anjir-f8.md:84-85,104`) and F8 spec (`:65-69`) only name `_bind_delivery_state(fn)`. They give no stored attribute name.
   - Whichever slice merges second gets a failing F7 test at rebase.
   - If "F8 exists" is detected with `hasattr`, the combined assertion is skipped without notice, and the spec §2/§4.4 check proves nothing.
   - **Fix:** detect F8 by whether `anjirlib.core.notices` can be imported. Find the stored value without naming it, for example by checking that `core_send.delivery_state` is identical to one of the values in `vars(notices)`. Or get a PM decision row that names the attribute in both plans. Remove the "F8 must use" sentence.
2. **major — `envelope` alias clashes with a local variable.** Plan `:33` and spec `:73` import `anjirlib.core.envelope as envelope` and route reads through it. But `send` assigns a local `envelope = build_envelope(...)` at `anjir.py:266` (used at `:278`). That makes `envelope` local for the whole function, so `envelope.new_msg_id()` (`:203`) and `envelope.parse_verdict` (`:226`) raise `UnboundLocalError` on every send. **Fix:** import it as `envelope_module` or rename the local, and say so in step A.1.
3. **major — no product step places the bind line on rebase.** Spec `:57-58` says that when F7 merges second, it keeps F8's `_bind_delivery_state(delivery_state)` line after the facade import of `core.send`.
   - The plan puts rebase handling only in Commit C step 2 (`:112`). Commit C is the docs/release commit, and its file list (`:108,123`) has no product or test files.
   - The step also says "When F8 rebases first", but this case is F7 rebasing second.
   - **Fix:** add a "Rebase as second slice" section between B and C. It should cover the bind placement, keep both slices' edits to `tests/test_sessions.py:298,306` and `tests/test_notices.py:241-247`, rerun both interpreters with the expected counts, and list the expected conflict files: `docs/decisions.md` (F7 has row 42, F8 does not), `CHANGELOG.md`, `docs/roadmap.md`, `pyproject.toml` and `uv.lock`.
4. **minor — alias missing from the check-5 allowlist.** Plan `:37` adds only `send` to the allowlist.
   - Check 5 (`tests/test_sessions.py:295-298`) reads the module name from `parts[-2]` of the patch target, and check 5b uses a separate set at `:306`.
   - A patch on `core_send.adapters_module` or `self.core_send.adapters_module` would fail as "unclassified". That is the natural form for Commit B's test 3.
   - **Fix:** add both `send` and `core_send` to both sets, as F6 did with `sessions`/`core_sessions`.
5. **minor — the alias form can trip F7's own identity test.** Plan `:35` allows `send = core_send.send`. `_module_bindings` (`tests/test_sessions.py:156-187`) counts an `Assign` inside the top-level `try` as a definition, so method (a) would flag the facade's own alias. **Fix:** require `from anjirlib.core.send import delivery_state, send, resolve_resend` inside the hook-safe `try`, as F6 did at `anjir.py:33`.
6. **minor — omitted optional fields and `deadline` are untested.** The F6 retro (`f6-retro.md:81-84`) says an optional input needs a test of the omitted case. Plan B test 1 (`:85`) covers only reply and verdict, so a mutation that drops `deadline` or `fyi` from the call survives. **Fix:** add a minimal call that checks the defaults, and a `deadline` call that checks `deadline_at` is set. The "drop deadline" mutation must fail.
7. **minor — HTTP 403 spy targets are not named.** The handler reads the body through `rfile` in the server thread (`http.py:139-141`), and `registry.call` runs the stored `op.fn` (`registry.py:40-47`), so patching `ops_send.send` has no effect. **Fix:** patch `anjirlib.api.http.registry.call` to raise and assert a 403 with unchanged messages and events. Either drop the "body read" mutation or name something observable for it.

These points check out against the code:
- **Counts:** 502→505→509 (F7 first) and 506→509→513 (F8 first) match spec `:123,177-179` and F8 plan `:41-42`.
- **Version:** 0.15.0 in either merge order, as the decisions row says.
- **Patch sites:** the five retarget sites and the kept `gate` site match the code. The map removals (`test_sessions.py:46,63,65`) and relabels (`:57-58`) are correct.
- **Removing the facade patch in the three tests is safe:** `anjir.py:905` reads the facade map only when an offer exists.
- **No stale patch targets:** no test patches `anjir.send`, `anjir.resolve_resend`, `anjir.delivery_state`, or the parser and protocol helpers that `send` uses. The only `send` callers are `anjir.py:1195,1280,2706`, and the outbox callers pass `adapters=`.
- **Operation schema and wiring:** the registry has no `minItems`, so the operation body must reject an empty recipient list itself. `ops_send` must be imported in `http.py`, otherwise `/v1/send` returns 404. The `agent_http` refusal is covered.
- **Commit boundaries:** the A/B/C split fits the PR flow (review and QA before the docs commit, docs before merge).

---

# Re-review of plan revision 2 (claude-opus-5-5, headless read-only), 2026-09-29 06:50-06:53 WIB. Report verbatim:

blocking: when F7 and F8 are combined, F7's planned scanner rejects F8's legitimate stub of `anjir.send`, and the plan's conflict rule points to a retarget that cannot work. The 513-test gate fails in both merge orders.

This was a read-only judgment review of revision 2. I changed no repo file and ran no test suite. The same text is saved at `/Users/user/.claude/plans/seat-profile-binding-magical-bubble.md`.

## Findings

1. **blocking — F7's scanner fails on F8's route stub (cross-slice).**
   - **Evidence:**
     - F8's work-in-progress test `f8/tests/test_notices.py:703` (`TestNoticesStructural.test_notices_start_watcher_spawn_is_byte_identical`) stubs the send CLI arm with `mock.patch.object(anjir, "send", return_value=...)`. The F8 plan requires this stub (`:177,226`).
     - F7 plan `:43` (method b) says "recursively reject moved facade patches/rebinds" and names no exceptions.
     - `_patch_targets` (`tests/test_sessions.py:139-144`) reports that call as `("anjir", "send")`, so method b fails on the combined tree.
     - The rebase rule (`:117`) says to retarget the reached code under test to its owner module. That does not work here. `send` is a stubbed collaborator, not the code under test. The facade holds its own imported reference to `send`, so patching `core_send.send` does not intercept `anjir.main`, and the real `send` runs.
     - Spec §4.2 bans a facade patch only for "a reached moved SUT". The plan dropped that qualifier.
   - **Fix:**
     - In method b, reject patches and rebinds of `anjir.{send,resolve_resend,delivery_state}` unless the enclosing test is in an explicit `FACADE_SEND_STUBS` set.
     - In the rebase section, add F8's test to that set on the combined tree.
     - Keep the mutation: a tuple rebind of `anjir.send` in a test outside the set must still fail.
     - Tell F8's PM so that F8's rebase text keeps the entry.

2. **minor — the combined-tree check in method c has no detection rule.** Plan `:44` forbids skipping the check with `hasattr` but does not say how to detect F8. **Fix:** if `importlib.util.find_spec("anjirlib.core.notices")` finds the module, run the check unconditionally. Otherwise run only the check that `send.py` does not import notices. The attribute name `_delivery_state_callback` now matches F8 plan `:108-112`.

3. **minor — the Codex mutation depends on a registration query the plan never specifies.** Test 2 in step B.4 (`:84`) mutates "the registration query's `harness='claude'` condition". Step B.3 (`:78`) never asks for such a query, and `identity.from_env` already fills `name` only from a matching session row (`identity.py:9-12`). **Fix:** B.3 must name the exact check that the mutation removes.

4. **minor — the rule-5b aliases can never match.** `_attr_targets` (`test_sessions.py:112-120`) only sees assignments of the form `x.ADAPTERS`, where `x` is a plain name. `core/send.py` has no `ADAPTERS` attribute. The added `send`/`core_send` entries are harmless but prove nothing, so no 5b mutation should be claimed for them.

## Earlier findings, checked against the code

All revision-1 findings are resolved:
- **Callback name:** F8 plan rev 3 now stores `_delivery_state_callback`.
- **`envelope` alias clash:** the plan imports it as `envelope_module`.
- **Bind placement on rebase:** a new rebase section at `:105-128` covers it, consistent with F8 plan `:130-136`.
- **`core_send` in rule 5:** added. `mock.patch.object(core_send.adapters_module, ...)` yields `core_send` and the string form yields `send`.
- **Alias form:** the plan now requires a direct `from ... import` re-export.
- **Omitted defaults and `deadline`:** B.4 test 1 checks them, and `deadline_at` exists at `anjir.py:195,255`.
- **403 seam:** the write guard at `http.py:128` runs before `rfile.read` (`:139`) and `registry.call` (`:144`).
- **DeepSeek majors:** Commit C now stages only records that exist, and every per-file run uses `-p` discovery.

## Verified

- **Test counts:** F7 first 502→505→509→509; F8 first 506→509→513→513. These match the F7 spec and F8 plan `:60-63`.
- **Version:** F7 releases 0.15.0 in either merge order.
- **Patch sites:** the five retargets, the retained `gate` patch at `test_verdicts.py:359`, and the map keys at `test_sessions.py:46,57,58,63,65` match the code.
- **Registry schema:** booleans are not accepted as `number` (`registry.py:68`). The registry has no `minItems`, so the operation body must reject an empty recipient list itself, as the plan says.
- **Commit boundaries:** A is the pure move, B adds the operation, and C (docs and release) comes after review, QA and the PR, and is redone after a rebase.

---

# Re-review of plan revision 3 (claude-opus-5-5, headless read-only), 2026-09-29 06:53-06:58 WIB. Report verbatim:

OK

This was a read-only judgment review of plan revision 3. No repo file changed and no test suite ran. The only file written is a copy of this review at `/Users/user/.claude/plans/seat-profile-binding-logical-bird.md`.

## Findings

1. **minor — the plan says F8 "must keep" an entry that, in the F7-first order, F8 must add.**
   - **Evidence:**
     - Plan `:134-135` says "F8's rebase text must keep it".
     - If F7 merges first, F8 rebases second. F8 must then add `TestNoticesStructural.test_notices_start_watcher_spawn_is_byte_identical` to `FACADE_SEND_STUBS`.
     - The F8 plan and spec never mention `FACADE_SEND_STUBS` (rg: 0 hits).
     - Only the newest `docs/decisions.md` row makes this binding ("whichever slice rebases second adds").
     - If F8 misses it, F8's 513-test gate fails on F7's method b, so the miss cannot go unnoticed.
   - **Fix:** change the plan text to "F8 adds it when it rebases second, and keeps it otherwise". The PM should tell F8's author.

2. **minor — nothing proves the stub exception is needed, and it covers too much.**
   - **Evidence:**
     - Plan `:60` exempts all three names (`anjir.send`, `anjir.resolve_resend`, `anjir.delivery_state`) for any listed test. F8's test only needs `send`.
     - No mutation shows that removing the F8 entry makes method b fail.
     - Nothing checks that a listed test still stubs `anjir.send`, so a stale entry would go unnoticed.
   - **Fix:**
     - Key the set per test, with `{"send"}` as the allowed name.
     - Add a combined-tree mutation: remove the F8 entry, and method b must fail.
     - Assert that every listed test really patches `anjir.send`.

3. **minor — the rebase section does not say which commit gets the stub entry.**
   - **Evidence:** plan `:133-135` says only "on the combined tree". Method b arrives in Commit A, so after the rebase Commit A needs the entry to reach 509 on its own. Otherwise that commit fails in history. The count check at `:148-149` runs only after the whole rebase.
   - **Fix:** state that the entry is added while resolving Commit A. Run both discovery gates on each rebased commit, for example with `git rebase -x`.

## Earlier findings, checked against the code

All are resolved:
- **Revision 2, blocking 1 (scanner rejects F8's stub):**
  - `FACADE_SEND_STUBS` is added (plan `:60`) and the rebase section adds F8's test to it (`:133`).
  - The stub is at `f8/tests/test_notices.py:703`, inside the test method at `:640`.
  - Its key form `Class.method` matches the existing `FACADE_ADAPTER_TESTS` keys.
- **Revision 2, minor 2 (no detection rule):** method c now detects F8 with `find_spec` (plan `:61`). F8 stores the callback at `f8/anjirlib/core/notices.py:33-40`.
- **Revision 2, minor 3 (unnamed query):** B.3 now names the exact registration query (plan `:97`). This matches how `identity.py:9-13` resolves a name.
- **Revision 2, minor 4 (rule-5b claim):** the plan no longer claims a rule-5b mutation (`:55`).
- **Revision 1, findings 1-7:** still resolved.

## Verified

- **The move is feasible:**
  - Every helper `send` and `delivery_state` use is defined in `db`, `adapters`, `envelope`, `sessions` or `protocol`. This includes the hop constants at `protocol.py:19` and `finish` at `protocol.py:125`.
  - `send` assigns a local `envelope` at `anjir.py:266`. Importing the module as `envelope_module` avoids the clash.
- **F8 bind lines:** they are at `f8/anjir.py:2188-2190`. That is after the top-of-file re-exports and `_handover_checks_safely` (`:705`), and before `main` (`:2193`), so the planned placement holds.
- **In-process call:** `registry.call` (`registry.py:40-47`) does not check principals. The Claude-only identity check therefore has to live in the operation body, as the plan says.
- **HTTP 403 test:** the write guard at `http.py:128` runs before `rfile.read` (`:139`) and `registry.call` (`:144`). If the guard moves below the call, the patched raising `registry.call` gives a 500 instead of a 403, so the mutation fails the test as intended.
- **Test counts:** 502→505→509→509 (F7 first) and 506→509→513→513 (F8 first). These match spec §4.5 and §5.
- **Version:** F7 releases 0.15.0 in either merge order (`docs/decisions.md:34`).
