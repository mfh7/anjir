# F10 plan review (Opus 5.5, `claude -p` plan mode), plan revision 1

Run 2026-09-29 11:45-11:58 WIB in detached copy `pr-copy-1` (slice worktree unchanged afterwards: pm checked status and HEAD `5845795`). Report verbatim:

blocking: Commit A step 1 names source ranges that would move F11 handover code and facade-owned `wrap_main`, `_caller_ident` and `_connect_any` into `handoffs`. The same ranges leave out about half of the inventory.

Evidence from my baseline run: in the detached copy (0.15.1, i.e. 5845795 content), `env -i … python3 -m unittest discover -s tests -t tests` gave `Ran 513 tests … OK` on Python 3.14.7. The static `def test_` count is also 513. I did not run python3.12 here; the dry-run seat covers it.

1. **blocking — the move ranges in step 1 contradict the inventory and the facade boundary.**
   - Evidence, plan:26 gives `anjir.py:324-658,914-1044,1055-1099,1310-1493`. Checked against the code:
     - 324-658 is F11 code (`_open_offer`, `handover_offer`, `handover_checks`, `handover_accept`…). Only `_auto_name` (539-541) belongs to F10.
     - 1014-1027 is `_caller_ident` and 1047-1052 is `_connect_any`. Both stay in the facade.
     - 1055-1099 is `wrap_main` itself, which plan:30 says to keep.
     - The ranges omit these inventory lines:
       - 904-913: the `HANDOFF_*`/`LIST_*`/`DELIM_*` constants and `_delim`
       - 1102-1105: `_seat_of`
       - 1129-1307: from `CODEX_INJECTED_PREFIXES` to `pred_tail`
   - Required change: replace the ranges with `539-541, 904-1012, 1029-1044, 1102-1105, 1129-1493`, or drop the ranges and make the name list the only authority. Also state that 1014-1027, 1047-1099 and 1107-1126 (`_thread_may_use`) stay in the facade.

2. **major — facade reads of moved names outside the admitted routes are unclassified.**
   - Evidence: plan:39,42,53 say "`_drain_outbox` alone retains facade aliases" and "only F9 facade reads". Other facade reads remain:
     - `wrap_main` reads `LIST_DAYS` (`anjir.py:1059`) and `_saved_text` (`:1097`). Neither is in the plan:39 route list.
     - F11 `handover_offer` reads `_seat_handoff` (`:343`).
     - F11 `handover_accept` reads `_auto_name` (`:628`) and `_claim_seat_handoff_text` (`:650`).
     - F9 `_thread_may_use` reads `_auto_name` (`:1112`).
   - As written, the developer must either edit F11 code (out of scope) or write a route test that fails.
   - Required change:
     - Add `LIST_DAYS` and `_saved_text` to the `wrap_main` `handoffs.` routes.
     - Say explicitly that the F11 reads (343, 628, 650) and the F9 read (1112) keep facade identity aliases until their slices, as spec §2 says.
     - Make `test_f10_facade_and_f9_routes` and the scanner allowlist exactly these reads.

3. **major — the edit to `tests/test_handover.py:678,689,701,709` weakens end-to-end tests.**
   - Evidence: plan:48 says "spy/stub core delivery". These four `TestSeatHandoff` tests currently assert real delivery: the `PM-HANDOFF` text is sent, the printed line is exact, and the claimed/open state is right. They are listed in `FACADE_ADAPTER_TESTS` (`tests/test_sessions.py:78-81`). Spec §3 classifies them as a dual-boundary route.
   - Required change:
     - Keep the real delivery.
     - Use `mock.patch.object(handoffs, "_deliver_seat_handoff", wraps=handoffs._deliver_seat_handoff)` and assert `adapters is self.ad`.
     - Keep all existing assertions and the `FACADE_ADAPTER_TESTS` entries.

4. **major — `claim_data` is optional in the plan but required by the spec.**
   - Evidence: plan:77 says "handoffs.py only for shared `claim_data` if necessary". Spec §4 says "`claim_text` and write helper `claim_data` share one implementation". The four-value state enum cannot be derived from `claim_text`'s string output.
   - A refactor of `claim_text` in Commit B is also not fully covered by tests. The read-only note (`anjir.py:1037`) has no test; only the notes at `tests/test_handoffs.py:96,101,108` are asserted.
   - Required change:
     - Make `handoffs.claim_data` mandatory in B. `claim_text` returns its text unchanged, and `ops_handoffs.claim` delegates to it with no SQL of its own.
     - Inside `test_claim_state_matrix_identity_and_text`, assert that `claim_text` matches the operation `text` per state, and that the `readonly=True` note is byte-identical. This keeps the count at 523.
     - Add the mutation "duplicate claim logic in `ops_handoffs`".

5. **major — the base and rebase step does not fit the current state.**
   - Evidence:
     - Plan:3 starts from 74de0e8, and plan:109 treats PR #10 as conditional ("If PR #10 merges first"). Master is already 5845795; the copy's `pyproject.toml`/`uv.lock` are 0.15.1.
     - Plan:7 forbids stashing the prepared dirty docs, but `docs/decisions.md` and `docs/roadmap.md` are tracked. Git refuses a rebase or `--ff-only` over locally modified files that the upstream also changed; PR #10 changed `decisions.md`.
     - No rebase commands are named. The F8 plan review (`f8-plan-review-opus.md:174-176`) found the same gap.
   - Required change:
     - Start F10 from 5845795 before Commit A. Add baseline gates `git merge-base --is-ancestor 5845795 HEAD` and "`pyproject` version = 0.15.1".
     - Drop the conditional rebase. If it is kept, give non-interactive commands and state when a force-push happens.
     - Fix the decisions row citations, which are off by one (spec rows 50–57 are now 51–58).

6. **minor — the required import set in `handoffs.py` includes unused modules.**
   - Evidence: plan:32 lists `envelope` and `protocol`, and the `test_f10_import_and_callback_binding` check (plan:51) is "exact imports". The moved code uses only:
     - `adapters_module`: `Claude`, `Codex`, `_home`, `ADAPTERS`
     - `db`: `connect`, `tx`, `event`, `_try_event`, `_checkpoint`
     - `roster`: `load_roster`, `RosterError`
     - `sessions`: `project_id`, `register_claude`, `session_by_native`, `get_session`
     - `AnjirError`
   - Required change: make the exact set `{adapters_module, db, roster, sessions}` plus `AnjirError`, or test it as an allowlist subset.

7. **minor — the F10 patch scanner leaves out `tests/support.py`.**
   - Evidence: plan:52 scans only `tests/test_*.py`. `HBase` and `WBase` (`support.py:225-276`) are the fixtures of every handoff test. The F8 scanner includes `support.py` (`tests/test_notices.py` `files.append(... "support.py")`).
   - Required change: include `support.py`.

8. **minor — the callback test clears the module-global binding with no restore.**
   - Evidence: plan:51, "clear callback gives named RuntimeError". If the test fails mid-way, the binding stays cleared and SessionStart in later tests behaves differently. F8 restores with `addCleanup` (`tests/test_notices.py:485-489`).
   - Required change: snapshot `handoffs._handover_checks_callback` in setUp and restore it with `addCleanup`.

9. **minor — the "list POST→GET" mutation cannot be performed.**
   - Evidence: the router has no per-operation method (`anjirlib/api/http.py:123-144`). A GET sends `args={}`, so `registry.call` fails on the required `cwd` and returns 400.
   - Required change: state that GET is expected to return 400. Replace the mutation with one that can be done, for example "drop `cwd` from `required`".

10. **minor — the Commit C staging loop fails under zsh when a glob has no match.**
    - Evidence: plan:128 `for record in docs/reviews/f10-plan-review-*.md …`. The user's shell is zsh; with no match it prints `no matches found` and the whole command does nothing.
    - Required change: list the files explicitly, or run the loop under `bash -c` or with `setopt null_glob`.

11. **minor — the `session_start` adapter keyword is only implied.**
    - Evidence: `tests/test_handoffs.py:323-328` and `tests/test_sessions.py:517-522` assert `kwargs == {"adapters": self.ad}`. Plan:32 only says "translate" dependencies.
    - Required change: state that `handoffs.session_start` calls `sessions.register_claude(..., adapters=adapters_module.ADAPTERS)` and reads the map at call time.

**Checked and holding:**
- Line anchors: `test_handoffs:14,252,256,296,303,323,396,431-434,450-451,514`, `test_sessions:83,89,507-522`, `test_api:290-293`, `anjir.py:2011-2016,2245,2259`.
- F6 rule 5/5b needs `handoffs`/`core_handoffs` added to the sets at `test_sessions.py:320-330`; the plan covers this.
- The F8 facade-identity and import-graph tests still pass: the new bind call binds no module-level name, and notices does not import handoffs.
- F7 `FACADE_SEND_STUBS` is unaffected.
- No test outside the listed files patches a moved name on the facade.
- The HTTP 403 for writes happens before the body is read.
- Counts 513 → 517 → 523 → 523 are consistent.

---

# Re-review, plan revision 2 (Opus 5.5, `claude -p` plan mode)

Run 2026-09-29 12:36-12:48 WIB in detached copy `pr-copy-2` (slice worktree unchanged afterwards: pm checked status and HEAD `5845795`). Verdict OK. Report verbatim:

OK

**Baseline I ran in this copy (5845795 content, version 0.15.1):** `env -i HOME PATH UV_CACHE_DIR=/private/tmp/… python3 -m unittest discover -s tests -t tests` gave `Ran 513 tests … OK`, exit 0, on both Python 3.14.7 and Python 3.12.14. The static `def test_` count is also 513. `pyproject.toml:3` and `uv.lock:7` both read `0.15.1`.

**Revision-1 findings (Opus) and dry-run defects (DeepSeek): status**
- **Opus 1 / DeepSeek 1: fixed.** I checked the ranges with an AST script. `539-541, 904-1012, 1029-1044, 1102-1105, 1129-1493` define exactly the inventory: 50 names, with no name missing and no extra name. The only facade-defined dependency of the moved code is `_handover_checks_safely`, which the callback seam covers. All other dependencies are stdlib or core (`adapters`, `db`, `roster`, `sessions`, `AnjirError`).
- **Opus 2: fixed.** Plan:53 allows exactly the facade reads outside the moved ranges: `anjir.py:343, 628, 650, 744-760, 1059-1097, 1112, 2079, 2245, 2259`.
- **Opus 3: fixed**, with one gap for a single test (minor 2 below).
- **Opus 4: fixed** (plan:83, 89, 92).
- **Opus 5: fixed**, except the row labels (minor 5) and the rebase block (minor 4).
- **Opus 6-11: fixed.**
- **DeepSeek 2-5: fixed.**
- **Checked and still holding:**
  - No test outside the listed files patches a moved name on the facade. I grepped the whole suite.
  - The keys patched by `TestSessionStartMain.main_` (`start_text`, `SESSION_START_BUDGET`, `pred_tail`) are all moved names.
  - Moving the callback leaves the fail-open behaviour intact: an unbound `RuntimeError` is swallowed by the `except BaseException` at `anjir.py:1447`.
  - The F8 assertion `test_notices.py:545` still holds.
  - F7 `FACADE_SEND_STUBS` is not affected.
  - The import surface is kept by the aliases (`testdata/import_surface.txt` lists `_auto_name`, `claim_text`, `session_start_main`, and others).
  - The HTTP write 403 check runs before the body is read (`http.py:131`).
  - Counts 513 → 517 → 523 → 523 are consistent.

**Findings**

1. **minor: the F10 scanner scope reads as "every facade target" and would red-fail on retained facade patches.**
   - Evidence: plan:65 says "reject all facade targets except A.4". Three facade patches must stay:
     - `tests/test_api.py:292` patches `anjir._handover_checks_safely` as a raising guard. This is the facade-owned name, not moved.
     - `tests/support.py:233,270` patch `anjir.load_roster`.
     - About 30 `anjir.ADAPTERS` patches remain.
   - Plan:58 retargets only line 291 (`_deliver_seat_handoff`).
   - Required change:
     - Limit the scanner to the 50 inventory names plus the SessionStart callback seam.
     - Classify `test_api.py:292` explicitly as a retained facade guard.

2. **minor: one of the four `TestSeatHandoff` tests cannot assert `adapters is self.ad`.**
   - Evidence: `test_register_without_name_never_delivers` (`test_handover.py:705-711`) runs `register` without `--name`. That path never calls `_deliver_seat_handoff` (`anjir.py:2243-2245`), so the wraps spy has no `call_args`. Plan:59 asks for the adapter assertion on "all four".
   - Required change: for that test, assert that the spy was not called. Keep the adapter assertion for the other three tests.

3. **minor: the class for the four structural methods is not named.**
   - Evidence: plan:62 says "four non-Base methods" but gives no class. Plan:57 needs a `FACADE_ADAPTER_TESTS` key of the form `Class.method`. `test_f10_facade_and_f9_routes` drives the real `anjir.main register --name`, which needs the `HBase`/`WBase` fixture: `ANJIR_DB`, the sessions and the roster patch. Without that fixture it writes to the user's real database.
   - Required change: name the class (the dry run used `TestHandoffsStructural`) and its fixture base, and give the exact `FACADE_ADAPTER_TESTS` key.

4. **minor: in Commit C, the command order contradicts the prose, and two cases are missing.**
   - Evidence and required changes:
     - **Push before reruns.** Plan:108-110 runs `git push --force-with-lease` directly after `stash pop`. Plan:103 requires the A=517/B=523 reruns before the push, and no command checks out rebased A. Required: put the rerun commands, including a detached checkout of A, between `rebase` and `push`.
     - **`docs/decisions.md` conflict.** A stash-pop conflict in `docs/decisions.md` is not a "named C file" (plan:103, 112), so the PM would have to stop. PR #10 changed that file, and PR #11 can change it too. Required: allow a keep-both-rows resolution of `decisions.md`.
     - **PR #11 merging after C.** This case is not covered. Decisions row 22 (`decisions.md:22`) says the release docs commit is redone after a rebase. Required: re-check `origin/master` before merge; if it moved, rebase and redo C.
     - **Review and QA after a rebase.** They cite pre-rebase SHAs. Required: record `git range-diff` evidence that the A/B diffs did not change.
     - **PR #11 has no source.** "tooling-only PR #11 (scripts/quota 0.15.2)" is not recorded in `docs/decisions.md`, the roadmap or `CHANGELOG.md`. Required: cite its source, or add a row for it.

5. **minor: the decision-row labels are off by one.**
   - Evidence: plan:37 labels line 51 as "extraction/callback". The actual rows are:
     - 51: step-(b) scope
     - 52: boundary and callback
     - 53: identity
     - 54: shape
     - 55: Seat/Occupancy order
     - 56: agent read
     - 57: FA carry-over
     - 58: BA OK plus limit plus F6 seam
   - Required change: shift the labels (51 = step-(b) scope, 52 = extraction/callback, … 58 = BA-OK/limits/F6 seam).

6. **minor: the C staging list is fixed to the revision-1 review records.**
   - Evidence: plan:123 stages `f10-plan-review-opus.md` and `f10-plan-dryrun-deepseek.md` only. This revision-2 review, and any second dry run, would be left out.
   - Required change: list every F10 review record that exists at C time.

7. **minor: the `TestSessionStart.start` removal needs its evidence named.**
   - Evidence: `test_sessions.py:83` (`"TestSessionStart.start": "session_start"`), the label at `:89` and the docstring at `:500` ("five") become stale. Plan:57 covers these only with "removes/retargets".
   - Required change: name the removal of the `:83` key, the label change "gate/adopt/register", and "five→four" as required evidence.

**New literal dry run before development: no.**
- The code-affecting changes in revision 2 are already matched by what the revision-1 dry run did:
  - It followed the name list, which equals the corrected ranges.
  - It drove the real `register` and `session_start_main` routes.
  - It added the `FACADE_ADAPTER_TESTS` entry.
  - It made `claim_data` shared.
  - It observed every A and B mutation bite, at 517 and then 523 on both interpreters.
- What is left (the wraps spy in the four `test_handover` tests, `support.py` in the scanner, the `addCleanup` restore, the text-equality assertions) is small, and the development gates will catch it.
- One untested part: the C rebase block has never run. If PR #11 merges first, rehearse only that block in a throwaway clone before running it for real.
