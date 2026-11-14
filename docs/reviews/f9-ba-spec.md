# F9 BA spec review (Fabian, claude-fable-5-1)

## Revision 1 (2026-09-29 23:39-23:42 WIB, copy `ba-f9-1`)

**F9: blocking: patch-target table contradicts the spec's own import rule for `open_messages` and omits the F10 facade-patch allowlist for `_auto_name`; as written, two existing tests fail after the move.**

Verified and correct: baseline 542 tests (discovery count), the §6 line references, the direct-SUT call list, no existing patch on a moved F9 name, the import surface (subset check, `tests/test_foundation.py:47-51`), version 0.17.1 as a patch, and no step (b) (foundation `:112` excludes `codex-stop` from operations).

## Findings

1. **blocking — `open_messages` cannot stay a facade call.**
   - Evidence: spec §4 (F8 row) keeps the "facade `open_messages` patches" and "the facade `open_messages` boundary". Spec §1 forbids `core.outbox` from importing `anjir`. `codex_stop` calls `open_messages` at `anjir.py:547`.
   - After the move, `mock.patch.object(anjir, "open_messages")` at `tests/test_notices.py:718` no longer reaches the call, so `assertTrue(openm.called)` at `:724` fails.
   - The F8 scanner exempts `open_messages` on the strength of the decision row (`tests/test_notices.py:611-613`, `docs/decisions.md:41`).
   - Required change: state that `codex_stop` calls `notices.open_messages`, retarget `:718` to `core_notices.open_messages`, rewrite the `:724` message, and remove the scanner exemption at `:611-613`. The pm must log a row correcting `docs/decisions.md:41`.

2. **blocking — F10 facade-patch allowlist is missing from the table.**
   - Evidence: `tests/test_handoffs.py:801` allows `("test_handoffs.py", "test_f10_facade_and_f9_routes", "_auto_name")`. Route step 3 at `:845-847` patches `anjir._auto_name` and calls `anjir._thread_may_use`.
   - After the move, `_thread_may_use` reads `handoffs._auto_name`, so the facade patch is dead and `alias.assert_called_once_with` fails.
   - The spec row cites only `:807-808` and `:844-858`, and gives no disposition for the patch itself.
   - Required change: add `:801` and `:845-847` to the table with a definite disposition (retarget to `handoffs._auto_name` on `core_outbox._thread_may_use`, and empty `allowed_facade_patches`). Also state that `allowed_reads` becomes the empty set, and that the route test's docstring, comments and name no longer describe "deferred aliases".

3. **major — acceptance criterion 2 misstates the current expiry order.**
   - Evidence: `anjir.py:478-482` removes the expired file first, then records `outbox_expired`. Only `outbox_failed` is recorded before the delete (`:470-477`).
   - Spec §3.2 says both are recorded "before deleting". A developer who follows the criterion changes behaviour in a pure move.
   - Required change: describe the two orders as they are today.

4. **major — the spec "supersedes" a binding decision by itself.**
   - Evidence: spec §1 last sentence. `docs/decisions.md:52` has no "until F9" limit; that wording exists only in the F10 spec (`:11`). `docs/intent/f9.md:11` repeats the ruling as binding.
   - The spec's reading is the only workable one: `_thread_may_use` has only drain callers (`anjir.py:428,433`), and core cannot read facade aliases. It matches F10 BA finding 7 ("leave it for F9").
   - Required change: the pm logs a row confirming it, and the spec cites that row instead of claiming to supersede.

5. **major — default adapter map is undefined.**
   - Evidence: the `codex-stop` arm calls `codex_stop(conn, payload)` without adapters (`anjir.py:1272`); the function falls back to facade `ADAPTERS` (`:510`).
   - The spec does not say whether the arm passes `adapters=ADAPTERS` (F6/F11 precedent, `docs/decisions.md:65`) or core resolves `adapters_module.ADAPTERS`. The parameter `adapters` shadows a module alias named `adapters`, so the alias name matters.
   - Spec §4 makes the scanner change conditional ("if the new structural tests patch"), which cannot be verified. The module sets are at `tests/test_sessions.py:327,337`.
   - Required change: pick one route, name the alias, and state the scanner edit unconditionally.

6. **minor — dependency list omits `errors`.** `codex_stop` raises `AnjirError` (`anjir.py:530`). Add it to §1.

7. **minor — criterion 4 omits the `turn_window_unknown` step** (`anjir.py:523-525`), which sits between the turn window and the drain.

8. **minor — `anjir.OUTBOX_TTL` read in `tests/test_outbox.py:65`** has no stated disposition (facade alias or `core_outbox`).

9. **minor — test placement.** Foundation §5 moves a module's test classes to `tests/test_<module>.py`. State whether the drain tests in `tests/test_handoffs.py:134-230` stay there.

10. **minor — `README.md:169`** lists outbox under `anjir.py`. State whether docs change in this slice.

## Questions for the pm (technical decisions, not user)

1. Correct `docs/decisions.md:41` so `codex_stop` reaches `open_messages` through `notices`?
2. Confirm that the F10 ruling at `docs/decisions.md:52` ends when F9 moves the drain, and that `_thread_may_use` moves to `core.outbox`?
3. Does the `codex-stop` arm pass `adapters=ADAPTERS`, or does core resolve its own default?

## Product questions for the user

None.

One process note: this session ran in plan mode without an exit tool, so I did the review read-only and wrote no file. My test count used Python discovery with bytecode writing disabled; one earlier command used `cd /tmp` before I corrected it, with no writes.

## Revision 2 (2026-09-29 23:48-23:52 WIB, copy `ba-f9-2`)

**F9: OK** — on condition that findings 1-3 go into the spec as written; no further BA round is needed if they do.

All ten revision-1 findings are resolved. The spec reads the F10 ruling correctly: it cites the final F9 row (`docs/decisions.md:68`), which ends `docs/decisions.md:52` and moves `_thread_may_use`. I re-ran discovery and got 542 tests, so 546 is right. No `anjirlib/core` module references a moved name, so there is no import cycle.

## Findings

1. **major — renaming the route test invalidates an F6 allowlist key the table does not list.**
   - Evidence: spec §4 (F10 row) requires renaming `test_f10_facade_and_f9_routes`. `tests/test_sessions.py:88` keys `FACADE_ADAPTER_TESTS` on that name, and the test patches `anjir.ADAPTERS` at `tests/test_handoffs.py:828`.
   - After the rename, rule 5 (`tests/test_sessions.py:317-320`) fails with "unclassified facade ADAPTERS patch".
   - The F6 row cites only `:57-61,302-307,327,337`, and "no F9 path may enter `FACADE_ADAPTER_TESTS`" reads as a ban on editing that set.
   - Required change: add `tests/test_sessions.py:87-88` to the table with the disposition "rename the key to the new test name, label stays `register`", and state the new test name.

2. **major — the `TestWrapCodex` line range is wrong.**
   - Evidence: the class spans `tests/test_handoffs.py:124-249`. The spec cites `:134-230`, which drops `setUp` (`:125-131`), `_outbox_rec` (`:234-239`) and `test_wrap_key_reaches_the_outbox_only_for_a_seat` (`:241-249`).
   - A literal move of the cited range leaves a broken class in both files.
   - Required change: cite `:124-249` and say the whole class moves. Say that its `run_main(["wrap", ...])` cases stay facade/CLI calls and only `_drain_outbox`, `outbox_write` and `_thread_may_use` calls retarget. Update the module docstrings at `tests/test_handoffs.py:1` and `tests/test_outbox.py:1`.

3. **major — the adapter default wording changes behaviour.**
   - Evidence: spec §1 says core defaults "only when `adapters is None`". Current code is `adapters = adapters or ADAPTERS` (`anjir.py:510`), and every core module uses `adapters or adapters_module.ADAPTERS` (for example `anjirlib/core/send.py:44`, `anjirlib/core/handover.py:273`).
   - A falsy map such as `{}` takes the default today; under the spec wording it raises `KeyError` at `adapters["codex"]`. `docs/decisions.md:46` records an earlier defect on this same falsy case.
   - Required change: state the default as `adapters or adapters_module.ADAPTERS`, unchanged.

4. **minor — "drain inspection proves all four handoffs attributes" cannot hold.** `_drain_outbox` reads only `AUTO_KEY`, `_seat_of` and `write_handoff` (`anjir.py:424-441`); `_auto_name` is read by `_thread_may_use` (`anjir.py:662`). Required change: inspect both functions, three attributes in the drain and one in `_thread_may_use`.

5. **minor — stale text outside the cited notices lines.** `tests/test_notices.py:629` (message "the facade codex_stop failure test") and `:713-715` (comment "open_messages stays a facade call") are not in the row. Add them.

6. **minor — F10 row omits stale comments and the docstring.** `tests/test_handoffs.py:799-800`, `:804-806` and `:819-823` describe the deferred alias and the F9 drain mutation. Add them to the row.

7. **minor — the pass-through proof method is not stated.** Because no F9 test may patch `anjir.ADAPTERS`, the structural test must spy on `core_outbox.codex_stop` and assert `kwargs["adapters"] is anjir.ADAPTERS`. State this; it is plan input.

8. **minor — wrong line reference.** `UNDELIVERED_EVENTS` is defined at `anjir.py:556-558` and used at `:868-872`; the spec cites `:866-872`.

9. **minor — the intent record contradicts the final ruling.** `docs/intent/f9.md:11` still says `_thread_may_use` stays in the facade for F9. The pm should add a note pointing to `docs/decisions.md:68`.

## Questions for the pm

None. Findings 1-3 are spec edits and need no new decision.

## Product questions for the user

None.

Process note: this session ran in plan mode with no exit tool available, so I did the review read-only and wrote no file.

## Revision 4 amendment (2026-09-30 04:39-04:42 WIB, copy `ba-f9-3`)

**F9: OK**, on condition that findings 1-3 go into the spec as written. No further BA round is needed if they do.

The amendment keeps the intent. The silent case is a patch on a facade alias of a moved name, and a guard on `type(anjir).__setattr__/__delattr__` turns that into a loud failure for every mechanism that ends in attribute assignment. The guard is not implemented in this copy yet (`tests/support.py:1-300` has none; `type(anjir) is types.ModuleType`). Discovery gives 546 tests and the four `test_f9_*` methods exist (`tests/test_outbox.py:1276,1296,1379,1465`), so the count in spec `:39` holds if the guard proof stays inside `test_f9_whole_suite_patch_target_scan` (spec `:54`). The guard lives in tests only, so foundation §5 rule 1(a) (`:266`) and rule 3 (`:275`) are not contradicted.

## Findings

1. **major — "every `tests/test_*.py` imports `support`" is false at baseline, and the row says "None at baseline".**
   - Evidence: spec `:43`. `tests/test_atria_usage.py:2-7` and `tests/test_quota.py:2-11` do not import `support` or `anjir`; they load scripts through `SourceFileLoader`. The other 16 files import it.
   - The decision row allows "or the guard is otherwise installed before any test runs"; the spec dropped that alternative.
   - Required change: either scope the rule to every test file that references `anjir`, or name both files with the disposition "add `import support`". State which. I recommend the first, because the second makes two script tests import the facade.

2. **major — the out-of-scope statement contradicts the retained scanner controls.**
   - Evidence: spec `:56` says `anjir.__dict__`/`vars(anjir)` writes "are not required to fail a named static structural test", and also that the scanner "keeps its named bad/good controls". The scanner at `2aaf665` detects the literal forms, with controls at `tests/test_outbox.py:1193,1213-1215,1218-1220`.
   - As written, a developer can delete those controls and cite the spec.
   - Required change: state that the literal `__dict__`/`vars` forms detected at `2aaf665` stay detected and keep their controls. Only the undetected variants are out of scope (round 5 findings 7 and 8, `docs/reviews/f9-code-review.md:314-329`).
   - Also name `mock.patch.dict` on the facade namespace explicitly. It is a mock API, not a "direct write", and the guard does not catch it.

3. **major — the claim "catches `mock.patch`, `patch.object`, `patch.multiple`, aliases/partials, regardless of syntax" has no required proof.**
   - Evidence: spec `:56` makes QA verify only "set and delete failures for every protected name", which is plain `setattr`/`delattr`.
   - Required change: require one executed control per named mechanism inside the same test method: string `mock.patch`, `patch.object`, `patch.multiple`, `setattr`, `delattr`/`del`, an alias, `functools.partial`, and `getattr(mock.patch, "object")`. Each must raise the guard's `AssertionError` and leave the attribute unchanged. These are the round-5 finding 4 probes (`docs/reviews/f9-code-review.md:281-289`).

4. **minor — the bypass list is incomplete.** Spec `:56` names three forms. The following also bypass the guard:
   - `types.ModuleType.__setattr__(anjir, ...)`;
   - `anjir.__class__ = types.ModuleType`;
   - replacing or re-importing `sys.modules["anjir"]` after `support` loaded;
   - a guard error swallowed by `except Exception`, `contextlib.suppress` or `assertRaises`.

   Required change: define the class as "any write that does not go through `type(anjir).__setattr__/__delattr__`, or that removes the guard", with the named forms as examples.

5. **minor — a dynamic wrong-core target is covered by neither proof and is not listed.** `setattr(core_notices, n, None)` with a non-literal `n` creates the attribute silently; the guard protects only the facade. Required change: list it as out of scope, or state that the guard covers the facade only.

6. **minor — "F9 name source is shared with the scanner" gives no direction.** `F9_NAMES` is defined at `tests/test_outbox.py:452`, and `test_outbox.py:2` imports `support`, so `support` cannot import it back. Required change: state that the tuple moves to `tests/support.py`.

7. **minor — the status line claims BA approval for revision 4** (spec `:3`). Required change: say revision 3 was approved and revision 4 is the amendment under review.

8. **minor — change log order.** The revision-4 row sits before "revision-2 finding 8" (spec `:83-84`), under a column headed "BA revision-1 finding". Move it to the end.

## Questions for the pm

1. Finding 1: which of the two rules applies to `test_atria_usage.py` and `test_quota.py`?
2. Finding 2: confirm that `mock.patch.dict(in_dict=anjir.__dict__, ...)` is classed as out of scope. It is ordinary keyword use, not evasion syntax.

## Product questions for the user

None.

## Process notes

- This session ran in plan mode with no exit tool. The review was read-only and I wrote no file; the plan file lies outside the permitted directory.
- One discovery command used `cd /tmp` before the shell reset it. It ran with bytecode writing disabled and wrote nothing.
- I did not verify which model wrote revision 4, so the rule against reviewing a spec from my own model is unchecked.
