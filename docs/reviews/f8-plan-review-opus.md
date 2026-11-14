# F8 plan review: plan-review seat, technical judgment (claude-opus-5-5, headless read-only), plan revision 1

Run 2026-09-29 06:08-06:2x WIB. Report verbatim:

blocking: the plan does not allow editing `tests/test_sessions.py`, but the tests it requires break the F6 `ADAPTERS` allowlist in that file.

Read-only review. Test loader counts 502 (python3.12, `env -i`), which matches the plan's F8-first baseline. I did not run the suite; the separate dry run covers that. The full review is also saved in `/Users/user/.claude/plans/seat-profile-binding-mighty-cocke.md`.

## Blocking

1. **The F6 scanner rejects the planned tests, and the plan's file list does not allow the fix.**
   - **Rule:** F6 rule 5 (`tests/test_sessions.py:285-293`) says:
     - every `anjir.ADAPTERS` patch must be a key in `FACADE_ADAPTER_TESTS` (`tests/test_sessions.py:45-57`);
     - any other `ADAPTERS` patch must be `<m>.adapters_module` with `m` in `{sessions, core_sessions, protocol}`.
   - **Test 4 fails rule 5:**
     - Plan test 4 (`plan:158-166`) drives the send and handover CLI routes through `main`.
     - Those routes need an adapters patch, because the send arm calls `start_watcher` only when `"sent" in res` (`anjir.py:2718-2720`).
     - Every existing route test uses `anjir.ADAPTERS` for this (`tests/test_notices.py:244`, `tests/test_handover.py:76`).
     - A new structural test key doing the same fails with "unclassified facade ADAPTERS patch".
   - **Spec seam fails rule 5:** spec §6.3 (`spec:152`) requires patches on `notices.adapters_module`. Rule 5 rejects these because `parts[-2] == "notices"`.
   - **Plan gap:** the Task 1 file list (`plan:45-56`) leaves out `tests/test_sessions.py` and never mentions this allowlist. F7 §4.3 edits the same allowlist: it adds `send.adapters_module` and removes the `TestWatcher` key.
   - **Fix:**
     - Add `tests/test_sessions.py` to Task 1. Add `notices` to the rule-5 module set and each new F8 route key, with its label, to `FACADE_ADAPTER_TESTS`.
     - Alternatively, prove the send and handover routes only through the existing allowlisted tests plus the retargeted `Base` patch.
     - In either case, Task 2 step 3 must say how both slices' allowlist edits are merged on rebase.

## Major

2. **The version is not chosen again after a rebase.**
   - **Problem:** `plan:211-216` picks the version once, before merge approval. If the sibling slice merges first, F8's 0.14.1 must become 0.15.1. `CHANGELOG.md`, `docs/roadmap.md`, `pyproject.toml` and `uv.lock` must then be redone, but Task 2 step 3 (`plan:217-221`) covers only tests.
   - **Staging conflict:** `plan:232` stages all of `docs/decisions.md`, which already holds rows that belong only to F7. This contradicts `plan:204`, "Do not stage F7-only material".
   - **Fix:**
     - When the sibling merges first, repeat step 2 and rerun the gates.
     - Keep both sides' rows when resolving append conflicts.
     - State which slice commits the shared F7/F8 decision rows.

## Minor

3. **Source line list is incomplete.** `plan:67` leaves out `notify_codex_seen` at `anjir.py:1239-1255`. Add that range.
4. **Plan contradicts the spec text on `open_messages`.** `plan:111-114` keeps the facade `open_messages` call. This follows the decision row, but spec §3/§4 (`spec:52-54,100`) still say `notices.open_messages`. Cite the decision row as the authority so later reviews do not flag a deviation.
5. **Test renamed from the spec.** The spec names `test_notices_start_watcher_spawn_is_byte_identical`; `plan:158` uses a different name. Keep the spec name or record the rename.
6. **The "lock handling in `start_watcher`" mutation would not fail.** Checking only the second-lock refusal of `watch_lock` does not detect it. After `start_watcher`, assert that no `watch-*.lock` file exists, or that `watch_lock` still succeeds.
7. **No stated way to check the `support.py` patch.**
   - Show that `tests/support.py` patches `notices.start_watcher`: run `support.Base.setUp` on a throwaway instance, assert that `notices.start_watcher` is a Mock, then call `doCleanups`.
   - Drop `create=True` at `tests/support.py:35`. With it, a misspelt target is created silently instead of failing.
8. **Unbound-binding tests may start a real process.** When the test clears the entry-script value, keep `Popen` patched. Raise the error before `os.makedirs` and before opening the log file.
9. **Import allowlist has a gap.** It must also forbid `from anjirlib.core.X import <name>` (except `AnjirError`). Otherwise a copied `ADAPTERS` or `NOTICE_*` name passes the module-alias rule. Add that import as a mutation.

## Verified, no finding

- **Bind position works.** `delivery_state` is at `anjir.py:96` and `_handover_checks_safely` at `:940`; the bind goes at module end. The script still exits cleanly on the missing-anjirlib hook path.
- **No existing patch is lost:**
  - No test patches `anjir.delivery_state`.
  - The facade `_handover_checks_safely` patches never reach `watch`.
  - `watch` and `codex_stop` tests pass `adapters` explicitly.
  - `handover_checks` patches still reach through the stored facade callable.
- **The one moved-name patch is handled.** `tests/test_notices.py:185` is the only test patching a moved facade name. The plan retargets it, and a missed retarget would fail that test.
- **CLI `waive` needs no adapter pass-through.** CLI `waive` is tested only on its refusal path, which never uses adapters, so not adding a pass-through matches the decision row.
- **Test counts match both merge orders:** 502 + 4 = 506 if F8 merges first; 509 + 4 = 513 if F7 merges first. Both agree with the F7 spec and the version decision row.
- **BA minors are carried.** BA rev-3 minors 1 and 3–7 are in the plan; minor 2 follows the decision row (finding 4).

---

# Re-review of plan revision 2 (claude-opus-5-5, headless read-only), 2026-09-29 06:31-06:35 WIB. Report verbatim:

blocking: applied as written, Task 1 step 7 fails the F6 rule-5 scanner in `tests/test_sessions.py`. The plan asks for a raising `anjir.ADAPTERS` map but forbids the `FACADE_ADAPTER_TESTS` key that map needs. It also adds `notices` to the allowed module set while the test patches through the `core_notices` alias.

This was a read-only review; no product file changed. I ran no tests, and there is no dry run of revision 2.

## Blocking

1. **Step 7 fails F6 rule 5 and 5b in two ways.**
   - **(a) Raising facade map without a key.**
     - Plan:155-156 wants the facade `anjir.ADAPTERS` replaced with a raising map. Plan:149 says "Do not add a `FACADE_ADAPTER_TESTS` key".
     - `_patch_targets` (`tests/test_sessions.py:134-148`) records both `mock.patch.object(anjir, "ADAPTERS", …)` and `mock.patch("anjir.ADAPTERS")`.
     - Rule 5 (`:285-288`) then rejects any enclosing test that is not listed in `FACADE_ADAPTER_TESTS`: "unclassified facade ADAPTERS patch". An assignment rebind is caught by rule 5b (`:295-300`).
     - Result: the new method fails, so the suite cannot reach 506 or 513.
     - The claim in the revision-2 log (plan:14-17) holds only for the route stubs, not for this guard. F7 plan step 4 adds a key for its own raising map ("send operation guard").
   - **(b) Alias mismatch.**
     - Plan:140 and 154 patch `core_notices.adapters_module.ADAPTERS`, so rule 5 sees `parts[-2] == "core_notices"`.
     - Plan:148 and 157 add only `notices` to the set, so rule 5 (`:292`) rejects the patch.
     - The planned mutation ("remove `notices`") would not bite either.
   - **Fix:**
     - Name the method that holds the "structural default-binding control". Plan:153 does not map it to any of the four step-8 methods.
     - Either add that method to `FACADE_ADAPTER_TESTS` with a guard label, as F7 does, or drop the facade raising map.
     - Add the exact alias the test uses (`core_notices` or `notices`) to the rule-5 set, and to the 5b set if the assignment form is used. The mutation must remove that same alias.
     - Correct the revision-2 log and plan:292-296 to match.
     - Task 2 step 3 must keep F7's guard key and `send`/`core_send` alias alongside F8's key and alias on rebase.

## Major

None.

## Minor

2. Plan:112-113 says "directly alias every moved name", which allows `waive = notices.waive`. Method 1 rejects any facade assignment of a moved name, as F6's `_module_bindings` does (`tests/test_sessions.py:152-180`). Require `from anjirlib.core.notices import (…)`, following the existing facade imports at `anjir.py:29,33`.
3. Plan:140-141 ("without `create=True`") sits in the structural-test text. It should say explicitly that `tests/support.py:35` drops `create=True`.
4. The plan never names the attribute that stores each binding, which method 2 must read and clear. That is acceptable if the cleanup restores it.

## Earlier findings, checked against the code

- **Blocking 1:** partly resolved. `tests/test_sessions.py` is now in Task 1, but the allowlist edit is wrong (finding 1).
- **Major 2:** resolved. The version is chosen again after a rebase and the whole release step is redone (plan:254-270). Shared rows follow `docs/decisions.md:42`.
- **Minors 3-9:** resolved; minor 7 only needs the wording fix in finding 3.
  - Line ranges checked: 341-453 ends at `waive`, before `version` at 456.
  - 590-625 is `flush_notices` and `_safe`; 641-730 is `start_watcher` through `watch`.
  - `watch_lock` at 628-638 stays in the facade.
- **Dry-run findings D1-D2:** not re-run.

## Verified, no finding

- **Route stubs work.**
  - The send arm calls the module-global `send` (`anjir.py:2706`), then `start_watcher` when `"sent" in res.values()` (`:2719-2720`).
  - The `_handover_checks_safely(conn)` call at `:2718` reads no adapter when no offer is open.
  - The handover arm calls the global `handover_offer` (`:2644`), and `codex_stop` takes explicit `adapters`.
  - This holds whichever slice merges first.
- **Moved-code dependencies.** They map exactly onto `db`, `adapters_module`, `envelope`, `protocol`, `sessions` and `AnjirError`. `__file__` becomes the bound entry script (`anjir.py:646`).
- **Existing facade patches.**
  - Only `test_notices.py:185` and `support.py:35` patch a moved name on the facade.
  - The `_handover_checks_safely` patches in `test_api.py:290` and `test_handoffs.py:432,451` never reach `watch`.
  - No test reloads `anjir`.
- **Counts.** 502 + 4 = 506 and 509 + 4 = 513, matching F7 plan:24-25.
- **Release step.** `uv.lock` holds only the project version (`uv.lock:6-8`), so the diff check can work. The focused test names exist (`tests/test_foundation.py:13,47`).

The full review is saved in `/Users/user/.claude/plans/seat-profile-binding-unified-torvalds.md`.

---

# Re-review of plan revision 3 (claude-opus-5-5, headless read-only), 2026-09-29 06:35-06:40 WIB. Report verbatim:

OK

This was a read-only judgment review. No product file changed and no tests ran. There is no dry run of revision 3. The review is also saved in `/Users/user/.claude/plans/seat-profile-binding-linked-spark.md`.

## Earlier findings, checked against the code

- **Rev-2 blocking 1(a): resolved.**
  - plan:165-167 adds `TestNoticesStructural.test_notices_start_watcher_spawn_is_byte_identical` as `"notices default adapter guard"`.
  - Rule 5 checks only that the key is present (`tests/test_sessions.py:293`). The label text is free, like F7's `send operation guard`.
- **Rev-2 blocking 1(b): resolved.**
  - plan:163 allows `core_notices`.
  - `_patch_targets` turns `mock.patch.object(core_notices.adapters_module, "ADAPTERS", …)` into `parts[-2] == "core_notices"` (`tests/test_sessions.py:134-148, 294-298`).
  - The mutation at plan:175 removes that same alias, so it bites.
  - The rule-5b exemption holds, because 5b records only `Assign` targets (`:299-307`).
- **Revision log and rebase step: corrected.**
  - The log is fixed at plan:11-22.
  - Task 2 step 3 now keeps F7's guard key, the `send`/`core_send` aliases, and F8's key and alias (plan:283-291). This matches the decision at `docs/decisions.md:42`.
- **Minor 2 resolved:** plan:124-127 requires the `from anjirlib.core.notices import (...)` form.
- **Minor 3 resolved:** plan:157-159 makes `tests/support.py:35` drop `create=True`.
- **Minor 4 resolved:** plan:108-114 names the three binding attributes. `_delivery_state_callback` matches the exact name the F7 plan asserts (F7 plan:43).
- **Rev-1 findings:** still resolved. The line ranges hold: 341-453 ends at `waive`, 590-625 is `flush_notices` plus `_safe`, 641-730 is `start_watcher` through `watch`, and 1239-1255 is `notify_codex_seen`.
- **Dry-run D1:** the route stubs cover it (plan:176-178, 225-227). The send arm does not read `ADAPTERS` once `send` is stubbed and no offer is open (`anjir.py:902-905, 2715-2720`). F7 leaves `main`'s callers unchanged (F7 plan:35), so the `anjir.send` stub still works when F7 merges first.
- **Dry-run D2:** the existence check loop at plan:307 covers it.

## Verified, no finding

- **Counts:** 502 + 4 = 506, and 509 + 4 = 513. The throwaway `Base` instance is not discovered as a test.
- **Packaging:** nothing enumerates the core modules, so adding `notices.py` breaks no packaging test.
- **Other `FACADE_ADAPTER_TESTS` rules:** none. Only the membership checks at `tests/test_sessions.py:293` and `:304` use the map.

## Minor findings

1. **Where the guard patch sits.**
   - **Evidence:** the rule-5 key uses the innermost enclosing function (`tests/test_sessions.py:71-86`).
   - **Risk:** if the `anjir.ADAPTERS` guard is placed inside a nested helper, the key no longer matches and the scanner fails.
   - **Fix:** state that the patch sits directly in the named method's body (plan:165-170).
2. **The throwaway-`Base` check has no home.**
   - **Evidence:** plan:154-157 does not say which of the four methods holds this check. Method 3 scans only `tests/test_*.py` (plan:207-213), so it never reads `support.py`.
   - **Also:** `patch.object` in `support.py` needs `import anjirlib.core.notices`, which the plan leaves implicit (`tests/support.py:8-10, 35`).
   - **Fix:** name the method that holds the check, and state the import.
3. **The default-binding control can pass without testing anything.**
   - **Evidence:** `watch` with an unregistered sender sets `alive=False` and never indexes `adapters` (`anjir.py:694-702`). So "asserts the core fake was used" (plan:171-174) does not hold unless the setup is stated.
   - **Fix:** use a registered session, or assert that the recording handover callback's `adapters` argument is the core fake.
4. **The rebase step has no commands.**
   - **Evidence:** "replace the pre-rebase release/docs commit" (plan:292-295) names no commands. Interactive rebase is not available here, and the PR branch is already pushed.
   - **Fix:** name a non-interactive reset or `rebase --onto`, and state that the PR branch then needs a force-push that the user should know about.
5. **The final cross-check is incomplete.** plan:315-325 does not mention the default adapter guard or the `tests/test_sessions.py` edits.
