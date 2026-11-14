# F9 plan review (Opus 5.5, claude -p)

## Revision 1 (2026-09-30 00:00-00:3x WIB, copy `pr-f9-1`)

blocking: the Commit A integration test, as the plan specifies it, patches `_handover_checks_safely` on the receiver `core_outbox.handover`. The F11 whole-suite scanner rejects that receiver, so the suite goes red at 546 before development can finish.

**Method.** I read spec revision 3, plan revision 1, the final F9 decision row, `docs/intent/f9.md`, foundation §5, and the F11 plan-review and retro precedent. I checked the plan against `anjir.py` and `anjirlib/core/*` in the review copy. I also checked it against `tests/support.py` and `tests/test_{outbox,handoffs,sessions,notices,handover,send,verdicts,foundation,protocol}.py`. I did not run the suites, because this seat may only read and write the review copy. I did load the suite without running it (`unittest discover` plus `countTestCases()` under python3.12), and it has **542** tests; the 13 `TestWrapCodex` cases are included. I could not check the anchor `d886820`, because the copy is not a git repository (no `.git`).

## Findings

**1. blocking: the integration-test patch receiver trips the F11 scanner** (plan :177-178)
- **Evidence:** The plan says to "Patch only `core_outbox.notices` and `core_outbox.handover` module seams". The mutation "bypass `handover._handover_checks_safely`" needs a spy on that seam, so the test would call `mock.patch.object(core_outbox.handover, "_handover_checks_safely")`.
  - `_f11_scan_patches` (`tests/test_handover.py:857-861`) turns that receiver into `"core_outbox.handover"`.
  - That value is not in `F11_CORE_RECEIVERS = ("anjirlib.core.handover", "core_handover", "handover")` (`:743`).
  - `classify` therefore records it as wrong-core (`:850-851`), and `test_f11_loop_and_cli_stub_patch_scan` then fails `assertEqual(wrong_core, {})` (`:1039`).
- **Also:** The F10 scanner rejects a string-form handoffs patch through outbox, such as `mock.patch("anjirlib.core.outbox.handoffs.write_handoff")` (`tests/test_handoffs.py:758-759`).
- **Required change:** Patch the same module objects through their owning aliases:
  - `core_notices` for `open_messages`, `notify_codex_seen` and `start_watcher`;
  - `core_handover` for `_handover_checks_safely`;
  - `handoffs` (a Name) for `AUTO_KEY`, `_seat_of`, `write_handoff` and `_auto_name`.

  Remove "`core_outbox.notices`/`core_outbox.handover`" from step 5. Because `core_outbox.handover is core_handover`, the seam behaviour is the same.

**2. major: the move range truncates `codex_stop`** (plan :57-58)
- **Evidence:** Step 1 moves "the exact source inventory from `anjir.py:342-546,659-676`". `codex_stop` runs from `anjir.py:509` to `:552`. Lines 547-552 hold the `open_messages` call (`:547`), `notices.start_watcher` (`:548`), the `notice_error` handler (`:549-551`) and `handover._handover_checks_safely` (`:552`). All of them are named in AC4 and in the spec's own citation of `:547`.
- **Required change:** Use `anjir.py:341-552` (section comment through `codex_stop`) and `:659-675`. State that `UNDELIVERED_EVENTS` at `:555-558` stays.

**3. major: the retargeted F10 route-test checks become vacuous, and `_drain_node` breaks** (plan :115-123)
- **Evidence (`_drain_node`):** `_drain_node()` (`tests/test_handoffs.py:855-858`) parses `anjir.__file__` and calls `next(...)` for `_drain_outbox`. After the move it raises `StopIteration`.
- **Evidence (vacuous check):** The drain assertion (`:849-853`) collects only `ast.Name` reads and checks `referenced - {...} == set()`. After the move, core reads `handoffs.AUTO_KEY` and the other names as `ast.Attribute` nodes, so the check passes with nothing found. The docstring mutation "add a `claim_text` read to F9's drain" could never fail.
- **Evidence (allowlist):** `allowed_reads` in `test_f10_patch_target_scan` (`:807-816`) becomes `set()`. That is correct, but it only proves "no bare facade reads".
- **Required change:**
  - Repoint `_drain_node` to `core_outbox.__file__`.
  - Assert **exact equality** on the attributes read through `Attribute(value=Name("handoffs"))`: `== {"AUTO_KEY", "_seat_of", "write_handoff"}` in `_drain_outbox`, and `== {"_auto_name"}` in `_thread_may_use`.
  - Assert that no bare `Name` reads any `F10_NAMES` entry in either function.
  - Name and record two mutations, each of which must fail `test_f10_facade_and_f9_core_routes`:
    - add a `handoffs.claim_text` read to the drain;
    - replace `handoffs._seat_of` with a from-imported `_seat_of`.

**4. major: the order mutations have no observation mechanism** (plan :173-182)
- **Evidence:** The plan names three mutations: "reverse expiry order", "omit `outbox_failed`" (failure must record, then remove), and the report → notices → handover order. The listed assertions only check end states: the file survives or is gone, the events exist, the report keys match. Swapping `os.remove` and `db.event` in either branch (`anjir.py:470-482`) produces the same end state, so those mutations cannot fail the method. This is the F10/F11 lesson: the mutation only bites after a stronger assertion.
- **Required change:** Specify one shared call log.
  - Use `mock.patch.object(core_db, "event", wraps=...)`, recording the kind and whether the file exists at call time. Also wrap `os.remove`.
  - Assert these orders:
    - `outbox_failed` is recorded while the bad file exists, then the file is removed;
    - the expired file is removed before `outbox_expired`.
  - Record, in order: the report write (a `core_outbox.write_delivery_report` wraps spy is an allowed F9 receiver), `notices.notify_codex_seen`, `notices.open_messages`, `notices.start_watcher`, then `handover._handover_checks_safely`. Assert that exact sequence.

**5. minor: step 2 attributes `_auto_name` to the drain** (plan :75-76)
- **Evidence:** "The drain uses only `handoffs.AUTO_KEY`, `handoffs._seat_of`, `handoffs.write_handoff`, and `handoffs._auto_name`". `_drain_outbox` never calls `_auto_name`; `_thread_may_use` does (`anjir.py:662`). Spec §1/§4 and the rev-2 finding 4 separate the two functions. An AST test written from step 2 would fail on the real code.
- **Required change:** Split the sentence the way step 4 already does.

**6. minor: the signature wording contradicts the pure move** (plan :61-62)
- **Evidence:** "Preserve every signature except the existing `adapters=None` default" reads as though the default changes. Only the fallback body line changes, from `ADAPTERS` to `adapters_module.ADAPTERS`.
- **Required change:** Write: "Preserve every signature (including `adapters=None` on `codex_stop` and `_group_replies`); only the fallback expression changes."

**7. minor: the core adapter default has no call-time control**
- **Evidence:** Spec §4 requires that "capturing a dependency" fails a named test. Two capture forms would pass every listed F9 test:
  - an import-time `_DEFAULT = adapters_module.ADAPTERS`;
  - `from anjirlib.core.adapters import ADAPTERS`, if the alias check only checks presence and not exact equality.

  Every existing direct `codex_stop` call passes `adapters=`. F8 precedent: `tests/test_notices.py:746-761`.
- **Required change:** Add a control inside `test_f9_import_direction_and_facade_routes`, not as a new method, so the count stays 546:
  - patch `core_outbox.adapters_module.ADAPTERS` with a recording map;
  - call `core_outbox.codex_stop(conn, payload)` without `adapters`;
  - assert the map is indexed.

  This also exercises the new `core_outbox` entry in F6 rule 5 (`tests/test_sessions.py:325`). Make the import alias check exact equality and forbid any `ImportFrom` of `anjirlib.core.*` except `errors`, if `errors` is kept as a from-import. Add the capture mutation to the list.

**8. minor: the route spies can leave a spool file in the repo**
- **Evidence:** The `outbox-write` and Codex-`wrap` arms write to `os.getcwd()` (`anjir.py:642,1306`). A `wraps=` spy run from the checkout root would create `.anjir/outbox/*.json` there. `.anjir/` is gitignored, so `git status` would not show it, but a real Codex drain in that working directory could process it.
- **Required change:**
  - Run those route spies after `os.chdir` into the test tmp directory, restored with `addCleanup` as `TestWrapCodex.setUp` does. Alternatively, use a non-wrapping spy.
  - Make the `codex-stop` spy non-wrapping (`return_value=None`), so the real `ADAPTERS` never reads host Codex logs.

**9. minor: the scanner mutation wording is inverted** (plan :171-172)
- **Evidence:** "each virtual bad source itself must fail the corresponding subtest first" does not describe a mutation. A bad virtual source is expected to be flagged, so its subtest passes.
- **Required change:** Make the mutation "disable each scanner branch (`.object`, string, `target=`, `patch.multiple`, `setattr`, tuple/list, JoinedStr/BinOp, keyword-map/loop, wrong core receiver)". The matching virtual-bad subtest must fail, then pass after revert. Also list `anjir.outbox.<name>` explicitly as either allowed or rejected; F11 precedent rejects `anjir.handover.*`.

**10. minor: the README replacement is not exact** (plan :130-132)
- **Evidence:** "(or the same sentence in the table cell)" leaves room for a different wording. Spec §4 fixes the text, and the current row is `README.md:169`.
- **Required change:** Give the exact line: ``| `anjir.py` | CLI and hook surface; core duties live under `anjirlib/core/`. |``

## Checked and consistent

- **Counts:** 542 → A 546 → B 546. The 13 moved `TestWrapCodex` cases and the renamed route test do not change the count; four methods are added.
- **F8 notices scanner and F6 lists:**
  - After the `:719` retarget, `anjir.open_messages` is patched nowhere else, so removing the F8 exemption at `:611-613` is safe.
  - Keeping `OUTBOX_SESSION_TESTS` is correct.
  - Renaming the `FACADE_ADAPTER_TESTS` key is required, because the route test still patches `anjir.ADAPTERS` at `test_handoffs.py:828`.
- **Adapter maps:** No existing direct `codex_stop` call relies on the facade default. Every call passes `adapters=`, and the CLI tests that patch `anjir.ADAPTERS` still reach core through the explicit `adapters=ADAPTERS`.
- **Harness and release:** The import surface only checks for missing names (`testdata/import_surface.txt`). The missing-anjirlib hook test is unaffected. The Commit B file list and `uv lock` commands match the F11 precedent.

## Revision 2 (2026-09-30 00:36-00:40 WIB, copy `pr-f9-2`)

OK

Revision 2 fixes the revision-1 blocker. The integration test now patches `_handover_checks_safely` through `core_handover`, which is in `F11_CORE_RECEIVERS` (`tests/test_handover.py:743`). The other Opus 2 and 4–10 findings and dry-run findings 1–6 are fixed. Opus 3 is only partly fixed; see finding 1 below. The six findings below are all fixable in the plan text, and none turns the suite red.

**Method.** I read plan revision 2, spec revision 3, the revision-1 Opus review and the dry-run report, the 2026-09-30 pm row, `docs/intent/f9.md`, and the code in the review copy:
- `anjir.py:341-675` and `anjir.py:1265-1312`;
- `anjirlib/core/*`;
- the F6 scanner (`tests/test_sessions.py:36-95`, `:296-345`);
- the F8 scanner (`tests/test_notices.py:596-764`);
- the F10 scanner (`tests/test_handoffs.py:552-561`, `:790-858`);
- the F11 scanner (`tests/test_handover.py:736-1080`);
- `tests/support.py:30-40`.

Nothing was executed. I could not check the `d886820` anchor because the copy has no `.git`.

## Findings

**1. major — the F10 route-test work that spec §4 requires is missing from the plan, and the Opus-3 mutations are not named** (plan:42)
- **Evidence:** The current docstring (`tests/test_handoffs.py:819-822`) lists the mutation "add a facade `claim_text` read to F9's drain -> this must fail". The comments at `:799-800` and `:804-805` describe deferred facade aliases. Spec §4 (row for `:799-808,818-823`) requires these to be revised so none describes deferred aliases or a facade F9 drain mutation.
- The step-4 `test_handoffs` bullet only covers the rename, the `_drain_node` repoint, the equality asserts and the allowlists. It says nothing about the docstring or comments.
- Opus-3 also required two named mutations. The new assertions would catch both, but the plan does not name or record them:
  - add a `handoffs.claim_text` read to the drain;
  - replace `handoffs._seat_of` with a from-imported `_seat_of`.
- Without them, the plan's gate "required mutation that does not fail its named method" (plan:7) has nothing to check for this test.
- **Required change:**
  - Add to step 4: revise the route-test docstring and the comments at `:799-808` and `:818-823`.
  - Name both mutations. Each must fail `test_f10_facade_and_f9_core_routes`.

**2. minor — the `codex-stop` arm wording drops the non-dict payload guard** (plan:36)
- **Evidence:** "`codex-stop` calls exactly `outbox.codex_stop(conn, payload, adapters=ADAPTERS)`". The current arm (`anjir.py:1272`) passes `payload if isinstance(payload, dict) else {}`.
- If the plan is followed literally, a JSON array on stdin gives this chain:
  - `payload.get` raises `AttributeError`;
  - the arm records `codex_stop_error` instead of `stop_payload_invalid`.
- That breaks AC4 and AC6.
- **Required change:** State the call as `outbox.codex_stop(conn, payload if isinstance(payload, dict) else {}, adapters=ADAPTERS)`.

**3. minor — the local-capture mutation has no assertion that can catch it** (plan:50)
- **Evidence:** The plan says "For every collaborator call assert callee is `Attribute(value=Name(owner), ...)`". Consider `om = notices.open_messages; om(...)`:
  - it produces no collaborator-shaped call, so nothing is checked;
  - the default rule does not see it either;
  - the integration test still passes, because the lookup happens at call time.
- Dry-run finding 4 asked for a contract over call attributes. The change log line "Dry-run 4 … checked" does not define one.
- **Required change:** Assert the exact set of `(owner, attr)` pairs that appear as `Call.func` in `codex_stop`. It must include:
  - `notices.notify_codex_seen`, `notices.open_messages`, `notices.start_watcher`, `handover._handover_checks_safely`.

  Do the same for `_drain_outbox` with `handoffs.write_handoff`, `handoffs._seat_of` and `send.send`.

**4. minor — the exact post-drain label sequence needs a truthy `open_messages`** (plan:52)
- **Evidence:** `start_watcher` runs only `if open_messages(conn, name)` (`anjir.py:547-548`). If `core_notices.open_messages` just wraps the real function, the watcher label depends on the fixture's conversation state. The baseline can then fail the assertion "exactly `report, notify, open, watcher, handover`". The "bypass open" mutation is also unreliable, because it can only fail the list if `watcher` is expected.
- `start_watcher` is already a mock from `support.Base` (`tests/support.py:38`), so no real process starts.
- **Required change:**
  - Give the `open_messages` spy `return_value=[object()]`, the F8 precedent at `tests/test_notices.py:717`.
  - State that `start_watcher` wraps the `Base` mock.

**5. minor — the `errors` import is stated two ways** (plan:34 vs plan:50)
- **Evidence:** Step 2 says the imports are "exactly … `errors`", meaning a module alias. Step 5 says "no `ImportFrom anjirlib.core.*` except `errors` if retained". The core precedent is `from anjirlib.core.errors import AnjirError` (`anjirlib/core/notices.py:19`, `send.py:14`, `handover.py:19`). The exact-import assertion cannot be written until one form is chosen.
- **Required change:** Choose one form and state it in both steps. Either:
  - `import anjirlib.core.errors as errors` with `errors.AnjirError` and no from-imports; or
  - `from anjirlib.core.errors import AnjirError` as the only allowed `ImportFrom`.

**6. minor — the Commit B staging list refers to a plan revision that no longer exists** (plan:58)
- **Evidence:** "Stage release files listed in rev1". Revision 1 was overwritten; `docs/plans/` holds only the revision-2 file. The list "F9 roadmap/decision/intent/spec/plan/reviews/retro" gives no paths, so the plan's own gate "unnamed product-file change" (plan:7) cannot be checked for B.
- **Required change:** List the exact paths:
  - `pyproject.toml`, `uv.lock`, `CHANGELOG.md`;
  - `docs/roadmap.md`, `docs/decisions.md`, `docs/intent/f9.md`;
  - `docs/specs/2026-09-29-anjir-f9-design.md`, `docs/plans/2026-09-29-anjir-f9.md`;
  - `docs/reviews/f9-*.md` (named individually), including `f9-retro.md`;
  - any `docs/evidence/` file, following the F11 precedent.

## Checked and consistent
- **Move inventory:** Every bare collaborator in `anjir.py:341-675` maps to an import on the plan's list:
  - `db` (`tx`, `event`), `sessions`, `protocol` (`get_conv`, `extend`, `_check_scope`, `open_conversation`, `HOP_CEILING`), `envelope` (`parse_reply_header`);
  - `send` (`send`, `resolve_resend`), `handoffs` (4 names), `notices`, `handover`, `adapters_module`, `errors`.
- **Scanners:** The patches in revision 2 are compatible with all of them:
  - F6 rules 5 and 5b: `core_outbox.adapters_module` normalises to `core_outbox`, which is added to both sets.
  - F8: after the exemption is removed, no remaining reference patches `anjir.open_messages`. The references at `test_notices.py:34-277` are calls, not patches.
  - F10: `allowed_reads` becomes empty, and the facade keeps no bare F10 read (`wrap_main` uses `handoffs.` attributes).
  - F11: extra `core_handover` stubs are allowed (`:1045`).
  - F7: `FACADE_SEND_STUBS` is still reached only by the CLI `send` arm.
- **Mutations:** Every other named mutation fails against the assertion the plan specifies:
  - identity/AST;
  - `import anjir`;
  - default capture;
  - `_DEFAULT = adapters_module.ADAPTERS` and `from … import ADAPTERS`, caught by the recording map and the import rule;
  - removing the CLI keyword;
  - swapping the expiry order, caught by the exists flag;
  - omitting the failure event;
  - bypassing handover;
  - the scanner-branch disables.
- **Counts:** 542 → 546 → 546 holds; the only new methods are the four in `TestOutboxStructural`. The unused `FACADE_READ_ALLOWLIST` (`tests/test_handoffs.py:561`) does not affect any assertion.
- **Commit B:** The atomic packaging gate resolves dry-run finding 3.
