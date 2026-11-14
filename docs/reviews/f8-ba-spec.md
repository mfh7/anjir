# F8 BA spec review (Fabian, claude-fable-5-1, headless plan mode), spec revision 1

Run 2026-09-29 05:44-05:47 WIB. Report verbatim:

blocking: spec's exact boundary is incomplete and contradicts logged decisions — `flush_notices` missing from move list, `notify_codex_seen -> start_watcher` edge unhandled, `waive` destination contradicts decision row, version statement conflicts with F7 spec.

Read-only review; no file changed. No plan file written: deliverable is this verdict.

## Blocking

1. **`flush_notices` absent from §2 move list.** Spec line 32 lists 13 names without it, yet cites range `590-621`, which is `flush_notices` (`anjir.py:590`). Test 1 mutation uses `def flush_notices` (spec line 132). `watch` calls it (`anjir.py:722`), `notify_codex_seen` calls it (`anjir.py:1253`). F7 spec assigns it to F8 (F7 spec line 30). Identity test covers "every moved name", so list must be complete.

2. **`notify_codex_seen -> start_watcher` edge not handled.** Spec moves `notify_codex_seen` to core (line 32) and keeps `start_watcher` in facade (line 33). `notify_codex_seen` calls `start_watcher` at `anjir.py:1255`. Core never imports facade (spec line 41-42), so moved function has no route to it. Spec §3 claims only two cross-slice call sites (line 48-50); this is a third.
   - `tests/support.py:35` patches `anjir.start_watcher` for every test. After move, that patch does not reach core. Real detached watcher may spawn in unit tests.
   - Foundation rule 3 names `notices.start_watcher` as module-attribute seam (foundation line 275), while §4 says process spawn stays in CLI (foundation line 249). Spec must state which one applies and how.
   - Spec test 4 (line 149-154) does not cover this caller.

3. **`waive` destination contradicts decision log.** Decision row 2026-09-28 (`docs/decisions.md:19`): `waive`, `adopt`, `gate` "move into `protocol`". Row at `docs/decisions.md:25` applied that to `adopt`/`gate` in F6 (`anjirlib/core/protocol.py:220,238`). Row `docs/decisions.md:21` sets slice F8 for `waive`, not module. Spec puts `waive` in `notices.py` (line 32) with no mention of conflict.
   - `waive` in `protocol` needs `_deliver_from_anjir` and `NOTICE_SENDER` from notices; notices needs `_put_message`/`finish` from protocol (`anjir.py:420,449`). That is a cycle, so spec's choice may be right.
   - Needs logged PM technical decision that supersedes row 19. Not a user decision.

4. **Version statement conflicts with F7 spec.** F8 line 24-26: first merged is 0.14.1, second 0.14.2. F7 spec adds AD3 operation `send` and states first sibling 0.15.0, second 0.15.1 (F7 spec line 130-134). Decision row says patch "unless a spec adds an AD3 operation (then minor)" (`docs/decisions.md:33`). Row does not say whether minor applies to both slices or only F7. PM must decide; F8 spec must then state version per merge order.

## Major

5. **Binding seam is a new mechanism; contract unclear.**
   - Spec line 63-66: facade sets seam to "current `anjir.delivery_state` object". Line 66 and test 2 (line 136-138) say alias is "observed at call time". Stored function object is not call-time lookup of facade alias. State one: stored callable, or lookup.
   - Spec line 64-65 and 87-89 put duty on F7 ("F7's rebased facade wiring sets the same seam"). F7 spec has no such duty; it says F8 "keeps calling `anjir.delivery_state`" (F7 spec line 46). From code: if bind statement uses facade name `delivery_state` and sits after F7's import, either order works without F7 change. Spec must state that, and bind position.
   - Departs from precedent: names with unextracted dependencies stayed in facade (`docs/decisions.md:19`). Spec should justify seam against that precedent.

6. **§3 graph omits third edge.** Graph (line 79-84) needs `start_watcher` route once finding 2 is resolved.

## Minor

7. Evidence range `341-421` (line 32) excludes `waive` (`anjir.py:424-453`).
8. `sessions._RESERVED_SENDER` (`anjirlib/core/sessions.py:16-18`) and its equality test (`tests/test_sessions.py:207-211`) not mentioned. State: private value stays, test reads facade alias; sessions cannot import notices.
9. Acceptance "byte-identical CLI stdout/stderr and exit status" (line 158) names no control or test. Name existing one.
10. Spec omits intent clause "up to its PR waiting for user's merge approval" (`docs/intent/f8.md:11`).

## Verified, no finding

- No step (b): AD3 write list names `waive`, not notices (foundation line 110); registration owner FA (`docs/decisions.md:19`). `watch` is not an operation (foundation line 112).
- `send` body reads no notice name; CLI starts watcher (`anjir.py:2717-2724`).
- Patches of `anjir._handover_checks_safely` (`tests/test_handoffs.py:432,451`, `tests/test_api.py:290`) reach `main`/`register`, not `watch`.
- Open product questions: none. Agreed.

Questions for PM: finding 3 (module for `waive`), finding 4 (version rule), finding 2 (`start_watcher` seam vs CLI).

---

# Re-review of spec revision 2 (Fabian, claude-fable-5-1), 2026-09-29 05:52-05:58 WIB. Report verbatim:

blocking: `start_watcher` move is incomplete against code — the retargeted patch seam does not reach the facade callers, and moved `start_watcher` calls `_safe`, which the spec keeps in the facade with no seam.

Read-only review; no file changed, no test run (502 baseline taken from `docs/decisions.md:32`, not re-measured). No plan file written: deliverable is this verdict.

## Blocking

1. **Patch retarget leaves three facade callers unpatched.** Spec line 142-143 retargets the `tests/support.py:35` patch from `anjir.start_watcher` to `notices.start_watcher`, and line 143 rejects old `anjir.*` patches. Spec line 58 and 93 say CLI and `codex_stop` keep calling the facade alias.
   - Facade callers resolve the facade global: `anjir.py:1297` (`codex_stop`), `anjir.py:2647` (handover arm), `anjir.py:2720` (send arm). The facade binds aliases by from-import (`anjir.py:21-36`), so a patch on `notices.start_watcher` does not replace them.
   - Result: a real detached watcher spawns in unit tests, and these assertions fail: `tests/test_notices.py:242-247` (named as acceptance at spec line 155), `tests/test_notices.py:180-182`, `tests/test_handover.py:79`.
   - Same defect for `tests/test_notices.py:185`: it patches `anjir.notify_codex_seen` to reach facade `codex_stop` (`anjir.py:1295`). Test 3 rejects that patch, but it is the place of use.
   - Spec must state one: facade callers call through the `notices` module attribute (foundation rule 3, line 275), or the patch covers both objects and the scanner allows it. Decision row `docs/decisions.md:37` has the same gap, so PM must log the correction.

2. **`_safe` stays in the facade, but moved `start_watcher` calls it.** Spec line 34 keeps `_safe`; `start_watcher` uses it for the log path at `anjir.py:646`. Core never imports the facade (spec line 40-42), and the three seams (line 60-61) do not cover it. Only other user is `watch_lock` (`anjir.py:632`). Spec must state the route: move `_safe` with a facade alias, or an explicit seam. Decision row `docs/decisions.md:37` requires facade-only values to be stated explicitly.

## Major

3. **Test count holds for one merge order only.** Spec line 122-123 requires 506. F7-first baseline is 509 (F7 spec line 164), so F8 then needs 513. State the count per merge order, as done for versions.

## Minor

4. "Lock result" (spec line 149) and "lock behaviour" (line 117) are not verifiable on `start_watcher`: it takes no lock (`anjir.py:641-648`). The lock is `watch_lock` in the CLI arm (`anjir.py:2547`).
5. Spec line 97 says "loop/lock coordination" stays facade-side, while `watch`, which holds the loop (`anjir.py:692-729`), moves. Say "the `watch` CLI arm".
6. Unbound callback (spec line 65-66) has no defined failure, and test 2 has no mutation for it.
7. Test 2's `core.send` identity assertion (line 135-136) must be conditional: the module is absent when F8 merges first. Line 158 "F4--F8 modules" has the same gap.
8. Evidence range `590-730` (line 33) includes `_safe` and `watch_lock` (`anjir.py:624-638`), which stay.

## Revision-1 findings

- Resolved and correct: 1 (line 33), 3 (`docs/decisions.md:36`), 4 (`docs/decisions.md:34`; matches F7 spec line 164-166), 5 (line 60-77; matches `docs/decisions.md:38` and F7 spec line 45, 55-59), 6, 7 (except minor 8), 8, 9, 10.
- Not resolved: 2. The edge is now handled, but the seam fails as in blocking 1 and 2.

## Verified, no finding

- No import cycle in either order: `notices` imports `db`, `adapters`, `envelope`, `protocol`, `sessions`; none of them imports `notices` or `send` (import lines of `anjirlib/core/*.py`).
- No lost name: F7 moves only `delivery_state`, `send`, `resolve_resend` (F7 spec line 18) and lists all 15 F8 names as out of scope (F7 spec line 27-30).
- No step (b), and `waive` gains no route: consistent with foundation line 110-112.
- Open product questions: none. Agreed.

Questions for PM: finding 1 (how facade callers reach the patched seam; correct row `docs/decisions.md:37`), finding 2 (`_safe` destination).

---

# Re-review of spec revision 3 (Fabian, claude-fable-5-1), 2026-09-29 06:02-06:05 WIB. Report verbatim:

OK

Read-only review. No file changed, no test run (502 baseline taken from `docs/decisions.md:32`). No plan file written: deliverable is this verdict. Findings below are minor; none sends the team the wrong way. Fix them in the spec or carry them to the plan.

## Minor

1. **Evidence range still spans `watch_lock`.** Spec line 33 cites `624-730`. `watch_lock` is `anjir.py:628-638` and stays (spec line 34). Revision log line 196 claims the range is split; it is not. Correct range: `624-625,641-730`.

2. **`open_messages` call-site edit exceeds the logged exception.** Spec lines 52-54 and 100 route `codex_stop`'s `open_messages` through the `notices` attribute. Decision row `docs/decisions.md:39` admits only `start_watcher` and `notify_codex_seen`. No test patches `open_messages`, so behaviour is unchanged (`anjir.py:1296`). Drop the edit, or have PM log it.

3. **Test 1 identity check collides with the retargeted `Base` patch.** Spec line 139 requires `anjir.start_watcher is notices.start_watcher`. Spec lines 153-154 retarget `tests/support.py:35` to `notices.start_watcher`, which replaces that attribute with a mock in every `Base.setUp`. F6 structural tests sit on a `Base` subclass (`tests/test_sessions.py:153`). Same for test 4, which must reach the real spawn function. Spec should state that these two tests run without the patch, or compare against the unpatched object.

4. **Unbound entry script has no defined failure.** Spec lines 70-73 define `RuntimeError` for an unbound callback, then say the entry script is "likewise" a bound value. Test 2 (lines 147-148) clears only callbacks. State the failure for an unbound entry script and add it to the test.

5. **Bound entry-script value not named.** Spec line 69 says "current facade entry-script path". Code uses `os.path.realpath(__file__)` (`anjir.py:647`). Test 4 catches a deviation, but the spec should name the expression.

6. **Test 2 wording.** Spec lines 145-147: "In a combined tree it asserts the delivery callback is `anjir.delivery_state`". That assertion holds in every tree, as `docs/decisions.md:38` says. Only the `core.send` identity is conditional.

7. **Acceptance import list wording.** Spec lines 173-174: "F4--F8 modules when F8 is first" includes F7 by number, yet `core.send` is absent then. State: F2-F6 core modules plus `notices`; plus `send` when F7 is present.

## Earlier findings

- **Revision 2, blocking 1: resolved.** Facade callers use `notices` attributes (spec lines 51-56), matching `docs/decisions.md:39`. Call sites verified at `anjir.py:1295,1297,2647,2720`. No facade global named `notices` collides at module level; `anjir.py:2255` is a local in another function.
- **Revision 2, blocking 2: resolved.** `_safe` moves with a facade alias (spec lines 33-34). Users are `anjir.py:632` and `anjir.py:646` only.
- **Revision 2, major 3: resolved.** Counts 506 and 513 match F7 spec lines 171-173.
- **Revision 2, minor 4, 5, 6, 7: resolved**, except the residue in findings 4 and 7 above.
- **Revision 2, minor 8: not resolved.** See finding 1.
- **Revision 1, all findings: still resolved.** Versions match `docs/decisions.md:34` and F7 spec lines 175-177.

## Verified, no finding

- **No import cycle in either order.** `notices` needs `db`, `adapters`, `envelope`, `protocol`, `sessions`; none of them imports `notices` or `send` (import lines of `anjirlib/core/*.py`). No `anjirlib/api` module imports the facade or `notices`.
- **No lost name.** F7 moves three names (F7 spec line 22) and lists all 16 F8 names as out of scope (F7 spec lines 30-33).
- **Bind position is feasible.** `_handover_checks_safely` is defined at `anjir.py:940`, `delivery_state` at `anjir.py:96`; a module-level bind after both runs before `main`.
- **Stored callbacks break no existing patch.** No test patches `anjir.delivery_state`. Patches of `anjir._handover_checks_safely` (`tests/test_handoffs.py:432,451`, `tests/test_api.py:290`) do not reach `watch`.
- **`ADAPTERS` default.** No test reaches `waive` or `watch` through `main` with an `anjir.ADAPTERS` patch (`tests/test_sessions.py:45-68`); direct calls pass `adapters=` (`tests/test_verdicts.py:111,120`).
- **No step (b).** Consistent with foundation lines 110-112.
- **Open product questions: none.** Agreed.

Question for PM: finding 2 (`open_messages` call-site edit: drop or log).
