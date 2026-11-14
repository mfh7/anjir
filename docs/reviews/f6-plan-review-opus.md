# F6 plan review: plan-review seat, technical judgment (claude-opus-5-5, headless read-only), plan revision 1

Run 2026-09-28 15:10-15:2x WIB. Report verbatim:

blocking: plan requires the three `test_outbox.py` tests to patch and "assert each seam" for `anjir.project_id` on a path that never reaches a facade `project_id`. This would lock a dead facade patch into the structural test, which spec §3 forbids.

Review method: I read the spec, plan, decisions rows and code, and ran no tests. The literal dry run runs separately.

**Findings**

1. **blocking: false dual-seam claim for outbox tests**
   - Location: plan:35 and plan:52 (`test_f6_patch_targets_and_mutation_controls` "require the three outbox dual seams").
   - Evidence: `tests/test_outbox.py:126,148,165` assign `anjir.project_id` around `codex_stop`. That path does not call facade `project_id`:
     - `codex_stop` calls `upsert_session` then `_drain_outbox` (`anjir.py:1417-1421`).
     - For non-wrap records, `_drain_outbox` takes the project from `sender["project_id"]` (`anjir.py:1337,1342`).
     - That value is written only by `_bind_session`'s `project_id(cwd)` call (`anjir.py:172`), which moves to core.
     - Facade `project_id` calls are only at `anjir.py:1530,1560,2242,2406,2560`. The single one on this path is `write_handoff`, reached only by `kind=="wrap"` records, and these tests write none.
   - Effect: after the move, only `sessions.project_id` affects these tests. The `anjir.project_id` assignment is dead, and "assert each seam" cannot be satisfied. Spec §3:110-115 allows a dual patch only when the test reaches both seams and forbids keeping an old facade patch.
   - Fix: retarget the three tests to `sessions.project_id` only. Drop the dual-seam requirement and its structural assertion.

2. **major: facade adapter pass-through covers only 2 of 5 call sites**
   - Location: plan:33 ("Both facade call sites… `session_start` and CLI `register`").
   - Evidence: spec §3:77-79 says "Every facade path that reaches such a moved function passes `adapters=ADAPTERS`". Three more facade sites reach moved functions that take `adapters` and pass none:
     - CLI gate: `gate(conn, os.getcwd())` at `anjir.py:2781`
     - CLI `name`: `upsert_session(...)` at `anjir.py:2858`
     - CLI adopt: `adopt(conn, a.block, ...)` at `anjir.py:2908`
   - Effect: `tests/test_verdicts.py:358` (`test_gate_cli_refusal_uses_exit_code_10`) patches `anjir.ADAPTERS`. After the move it silently reaches real `protocol.adapters_module.ADAPTERS`, and the test still passes only because the block is the caller's own. `tests/test_roster.py:167` and `tests/test_handover.py:698` (CLI `name`) also lose the patch on the `upsert_session` liveness check.
   - Plan:47 says only "Confirm… still tests explicit facade pass-through" and gives no action when confirmation fails.
   - Fix: add `adapters=ADAPTERS` at `anjir.py:2781,2858,2908` (allowed by spec §1:35-38), or state a retarget per test. Extend the pass-through test and its mutations to these sites.

3. **major: patch-classification scope narrower than spec**
   - Location: plan:21 (inventory rg over 8 files) and plan:52 ("AST-scan the named test files").
   - Evidence: spec §3:110 requires enumerating "every literal and dynamic patch". Unscanned facade `ADAPTERS` patches exist at `tests/test_send.py:341` and `tests/test_notices.py:244`. The new `tests/test_sessions.py` and `tests/test_api.py` will add core and facade patches too. The F5 precedent scans every `test_*.py` (`tests/test_protocol.py:376-380`).
   - Fix: scan all `tests/test_*.py`, and classify the send/notices patches as facade `send` paths (valid).

4. **minor: protocol import form unstated**
   - Location: plan:29, plan:37.
   - Evidence: the existing check compares `ImportFrom.module` against an exact set and forbids from-imports of db (`tests/test_protocol.py:419-433`). `from anjirlib.core import sessions` yields module `anjirlib.core` and fails the amended allowlist.
   - Fix: prescribe `import anjirlib.core.sessions as sessions` and `import anjirlib.core.adapters as adapters_module`.

5. **minor: moved adopt/gate must follow F5 late-binding convention**
   - Location: plan:27-31.
   - Evidence: `protocol.py:4-6` binds db collaborators at call time. `adopt` and `gate` use `tx`, `event`, `_try_event` and `sqlite3.OperationalError` (`anjir.py:545-580`), and `protocol.py:8` has no `sqlite3` import.
   - Fix: state `db.tx`, `db.event`, `db._try_event` and `import sqlite3`. Also state whether `sessions.py` uses the same `db.` module form.

6. **minor: register identity rejection has no stated exception**
   - Location: plan:80, plan:86.
   - Evidence: `registry.call` does not check principals (`anjirlib/api/registry.py:40-47`), so the operation must refuse terminal and `agent_http` identities itself. The plan names `ValueError` only for Codex.
   - Fix: state `ValueError` for every identity refusal, so the test asserts the type and not only an unchanged DB.

7. **minor: dirty-tree gate does not whitelist known untracked files**
   - Location: plan:7, plan:16, plan:115.
   - Evidence: five F6 docs are already dirty (`docs/decisions.md` modified, four new files; see git status). `.uv-cache/` is not in `.gitignore`, so `uv lock` in Task 4 creates an untracked directory. Plan:7 makes any unexpected dirty file `blocking:`.
   - Fix: whitelist those paths in the gate.

8. **minor: release docs underspecified**
   - Location: plan:109.
   - Evidence: the decisions row (`docs/decisions.md:21`) requires carry-overs in both the F6 and F8 roadmap rows. `docs/roadmap.md:115-116` also has a dated history log that each slice appends to. The plan says "Complete only the F6 roadmap row", which is ambiguous about the F8 row and the history line.
   - Fix: name the F8-row edit and the history line explicitly.

**Checks that hold**
- Test counts: 492, then 496 (+4 in step a), then 502 (+6 in step b). This matches spec §5:159-173 and CHANGELOG 0.13.2.
- Commit boundaries: two product commits plus a release docs commit, docs committed before merge, tag only after merge.
- Version 0.14.0 as a minor release, per `CHANGELOG.md:3`.
- No `sessions -> protocol` edge: `adapters.py` imports only stdlib and `errors`.
- `anjir._bind_session` and `anjir.register_claude` facade patches stay valid, because their callers are facade code (`anjir.py:1197,1989`).
- HTTP write refusal returns 403 before `registry.call` (`http.py:128-129`).
- `tier` exists in the sessions schema (`db.py:7`).

---

# Re-review of plan revision 2 (claude-opus-5-5, headless read-only), 2026-09-28 17:55-18:1x WIB. Report verbatim:

OK

Bash, Agent, and CBM calls failed or were blocked in plan mode, so I verified everything with Read only. I ran no tests; the parallel dry run supplies test evidence. No blocking issue remains. Revision 2 closes all 8 revision-1 findings and all 4 dry-run deviations. The new text adds two major and five minor problems. Fix them before development or pass them to the developer as binding notes.

**Earlier findings, checked against the code**
- Opus 1 (outbox dual seam): closed at plan:37. `codex_stop` at `anjir.py:1417` only reaches `upsert_session` then `_bind_session`, and `project_id(cwd)` is called at `anjir.py:172`. The three outbox cases at `tests/test_outbox.py:126,148,165` now target `sessions.project_id` only.
- Opus 2 (adapter pass-through): closed at plan:35. All five facade calls exist and pass no `adapters` today: `anjir.py:1989` (`session_start`), `:2844` (CLI `register`), `:2781` (CLI `gate`), `:2858` (CLI `name`), `:2908` (CLI `adopt`). `codex_stop` already passes `adapters` (`:1417`).
- Opus 3 to 8 and dry-run deviations 1, 3, 4: closed as the revision-2 log says. The fixes are plan:37 and :54 (whole-suite scan), :29 (exact imports), :29 and :33 (late binding), Task 3 step 3 (`ValueError`), the allowlist at plan:9, Task 4 step 1, and plan:47.
- Dry-run deviation 2 (roster dual seam): adopted, but the stated evidence is wrong. See finding 3.

**Findings**

1. **major: the pass-through test conflicts with the amended `MOVED_NAMES` check for `gate` and `adopt`**
   - Location: plan:55 ("assert each moved target gets the exact map") and plan:39 (`adopt` and `gate` join `MOVED_NAMES`).
   - Evidence: CLI `gate` and `adopt` call the facade globals `gate` and `adopt` (`anjir.py:2781,2908`). The only way to capture their kwargs is `mock.patch.object(anjir, "gate"/"adopt")`.
   - Conflict: the amended walker (`tests/test_protocol.py:376-404`) scans every test file, including the new `test_sessions.py`. It rejects exactly those facade patch targets.
   - Effect: a literal implementation of plan:55 fails the amended protocol test. For these two paths, the only valid proof is behavioural, which the plan does not say.
   - Fix: prescribe behavioural proof for `gate` and `adopt`.
     - Put a recording fake in `anjir.ADAPTERS`.
     - Seed a dead requester's block, so `_session_dead` (`anjir.py:540,574`) must call `is_alive` on the fake.
     - Assert the fake was called. The mutation that removes the keyword then falls back to the real `adapters_module.ADAPTERS`, and the assertion fails.
     - Mocking the target stays allowed only for `register_claude` and `upsert_session`.
   - CLI `name` needs a prior live binding of that name to a different native id, because only then does `upsert_session` probe liveness (`anjir.py:143-147`).

2. **major: the patch scanner must detect attribute assignment, not only calls**
   - Location: plan:54 ("literal and enumerated dynamic patch forms"), and the mutation "re-add `anjir.project_id` in an outbox case".
   - Evidence: the outbox cases patch by tuple assignment, `orig, anjir.project_id = anjir.project_id, lambda cwd: "p"` (`tests/test_outbox.py:126,148,165`). The F5 walker the plan builds on inspects only `ast.Call` nodes (`tests/test_protocol.py:384-386`).
   - Effect: a Call-only scanner cannot require `sessions.project_id` in these cases or reject a re-added `anjir.project_id`. The stated mutation would pass silently.
   - Fix: require the scanner to walk `ast.Assign` targets, including elements of `Tuple`/`List` targets, for `anjir.project_id`, `sessions.project_id` and `ADAPTERS`. Name this form in plan:54.

3. **minor: the roster dual-seam justification is false**
   - Location: plan:37 ("facade `status_text` computes a project and it invokes core `gate`") and plan:49.
   - Evidence: `status_text` (`anjir.py:2240-2300`) never calls `gate`. The test calls `anjir.gate(...)` directly at `tests/test_roster.py:247`, outside the `anjir.project_id` patch at `:243-244`, so `gate` sees the real `project_id("/r")` today.
   - Effect: a `sessions.project_id` patch requires widening the `with` block to cover line 247, which changes `gate`'s input. The patch is legal under spec §3, but the plan's code claim is wrong. Removing that patch can only fail structurally, never behaviourally.
   - Fix: correct the text to "the test separately calls core `gate`", and state that the `with` block is widened to cover `:247`.

4. **minor: conditional test files have no staging path**
   - Location: plan:47 and the Task 2 `git add` line.
   - Evidence: `test_db.py`, `test_cli.py` and `test_handover.py` may be modified "only if … necessary", but the `git add` list never includes them.
   - Effect: a needed retarget in one of them would be left dirty and out of commit 1, which fails the dirty-tree gate.
   - Fix: add "stage any of these three that changed".

5. **minor: the plan does not say where the `sessions` row query lives**
   - Location: Task 3 steps 1 and 2 ("Decorated operations only delegate"; Files: `ops_sessions.py`, `http.py` and `tests/test_api.py` only, "No … core extraction change").
   - Evidence: `ops_roster.py:34,53` delegates to `core_roster.roster_data` and `whoami_data`. No moved sessions function returns the 7-field ordered rows or the identity check. `register_claude` returns only a name (`anjir.py:1908`).
   - Effect: the SELECT, row shaping and identity refusal must be written somewhere. The plan forbids both obvious places: the op body ("only delegate") and core (not in the file list).
   - Fix: allow the query, shaping and identity check inline in `ops_sessions.py`, or add `sessions.py` to the Task 3 file list with a named data helper.

6. **minor: the inventory ignores facade `Claude` and `_socket_accepts` seams**
   - Location: plan:21 (inventory `rg`) and plan:33.
   - Evidence:
     - `register_claude` reads the facade `Claude` (`anjir.py:1906`).
     - `_session_dead` reads the facade `Claude` and `_socket_accepts` (`anjir.py:494-495`).
     - After the move both resolve through `adapters_module`, so any test patching `anjir.Claude` or `anjir._socket_accepts` on these paths goes dead.
   - Not checked: whether any test uses such a patch today. `grep` was unavailable. `test_liveness_for_orphans` only uses `anjir.Claude` as a value, which is safe by identity.
   - Fix: add `Claude|_socket_accepts` to the inventory pattern, and retarget any hits to `adapters_module`.

7. **minor: wrong test class name**
   - Location: plan:39 names `TestVerdictSend.test_rename_keeps_the_block`.
   - Evidence: the test is in `TestWaiveAdopt` (`tests/test_verdicts.py:98,143`).
   - Fix: correct the class name so reviewers and QA can find the test.

**Checks that hold**
- Counts are 492, then 496 (+4), then 502 (+6), matching spec §5:159-173. The protocol changes are amendments to existing tests, so they add no count.
- Commits: two product commits, then the release docs commit before merge. The tag comes after merge, and 0.14.0 is a minor bump because step (b) adds the `sessions` and `register` API operations.
- Signatures: `gate(conn, cwd, env=None, adapters=None)` and `adopt(conn, block_id, caller, adapters=None, env=None)` (`anjir.py:534,552`) accept the keyword pass-through.
- Late binding: `gate` needs `sqlite3.OperationalError`, `_try_event`, `open_blocks` and `get_conv` (`:565,570,564`). The last two are already in `protocol`, and the plan covers `sqlite3` and `db._try_event`.
- Reserved name: `NOTICE_SENDER = "anjir"` stays in the facade (`anjir.py:134`). The reserved-name message text in core is unchanged if its private value is equal.
- `registry.call` validates input with `ValueError` before the operation runs and does not check principals (`anjirlib/api/registry.py:40-47`). So the operation must refuse wrong identities itself, and the plan states `ValueError` for that.
- The handover `_bind_session` call (`anjir.py:1197`) is facade code, so the `anjir._bind_session` patch in `test_handover.py` stays valid.

---

# Re-review of plan revision 3 (claude-opus-5-5, headless read-only), 2026-09-28 18:44-18:50 WIB. Report verbatim:

OK

Method: I read the spec, the revision-3 plan, the decision rows, both earlier review sections, the revision-2 dry-run report and its evidence worktree (`f6-dry2`, commits 2b5df08, a1894c9, 7dcda04), and the code at `ceb4b44`. I ran no tests and changed no file. The test evidence comes from the revision-2 dry run: 492 → 496 → 502 on python3 3.14.7 and python3.12, with 11 step-(a) and 9 step-(b) mutations failing as required. No blocking issue remains. Findings 1 and 2 are binding notes for the developer, because no dry run of revision 3 will check them.

**Earlier findings, checked against the code**
- Revision-1 findings 1–8: still closed. The outbox cases retarget to `sessions.project_id` only (plan:37). `project_id(cwd)` is called only inside `_bind_session` (`anjir.py:172`). The exact protocol imports, late binding, `ValueError`, allowlist and release rows are all present.
- Revision-2 finding 1 (behavioural proof for `gate`/`adopt`/`name`): adopted at plan:55. The new wording has a gap; see finding 1.
- Revision-2 finding 2 (scanner walks `Assign` targets): closed at plan:54.
- Revision-2 finding 3 (roster rationale): closed at plan:37 and :141. The test calls `anjir.gate` directly at `tests/test_roster.py:247`, outside the `with` block at `:243`. Widening the block is feasible; dry2 passed with it.
- Revision-2 findings 4 and 7: closed at plan:71 and plan:39. Unchanged files stage as a no-op.
- Revision-2 finding 5: closed at plan:81, but it now deviates from the spec; see finding 6.
- Revision-2 finding 6: closed. No test patches `anjir.Claude` or `anjir._socket_accepts`. The only hits are an F4 structural list and a core patch (`tests/test_adapters.py:293,99,350`).
- Dry-run revision-2 findings 1–3: closed at plan:37, :55 and :88.

**Findings**

1. **major: the `gate`/`adopt` proof can still pass vacuously, repeating dry-run finding 2**
   - Location: plan:55 ("Seed a dead requester/open block in a different session/project … assert the fake's liveness calls received that exact facade map").
   - Evidence:
     - `gate` keeps only blocks whose conversation project equals `project_id(cwd)` (`anjir.py:564-565`). CLI `gate` passes `os.getcwd()` (`anjir.py:2781`). A block "in a different project" is filtered out and never reaches `_session_dead`.
     - `_session_dead` returns `None` without probing in two cases: a Claude row with no socket (`anjir.py:488-489`), or `CODEX_SANDBOX` set (`:486`).
     - The fake's `is_alive` receives a row, not the map. An assertion that loops over recorded calls passes when there are zero calls.
   - Fix: state all of the following.
     - The block's conversation project equals the caller's cwd project, with `sessions.project_id` patched.
     - The requester differs from the caller and is either Codex or Claude with a socket.
     - `CODEX_SANDBOX` is unset.
     - The fake's `is_alive` returns `False`.
     - Assert at least one fake call per path (`gate`, `adopt`) before any per-call check.

2. **major: the `ADAPTERS` classification rule contradicts valid facade seams**
   - Location: plan:37 ("a facade CLI/hook test retains `anjir.ADAPTERS` only to prove one of the five explicit pass-through paths"). Only `test_send.py` and `test_notices.py` are exempt, by filename.
   - Evidence: facade code that reads `ADAPTERS` itself is patched through the facade in several places:
     - CLI handover: `tests/test_handover.py:76,485,505,536,562,581`
     - CLI send: `tests/test_verdicts.py:93`
     - CLI standup: `tests/test_roster.py:341`
     - The facade defaults they rely on: `anjir.py:1053,1162,2241,2403,2454,2508`
   - Effect: implemented literally, the scanner fails the current suite, or the developer retargets valid seams and turns them dead. The dry2 scanner avoided the problem only by asserting `{send, notices} ⊆ facade` (`f6-dry2/tests/test_sessions.py:151-153`), which does not enforce the rule at all.
   - Fix: classify by reached system under test. `anjir.ADAPTERS` is valid when the reached facade function reads `ADAPTERS` itself, or through one of the five pass-throughs. It is invalid only when its sole consumer is a moved function called directly. Enumerate the permitted files and tests.

3. **minor: the gate-retarget mutation cannot fail structurally with file-level classification**
   - Location: plan:54 ("retarget gate to `anjir.project_id` … must fail this test or the amended existing protocol test").
   - Evidence: `tests/test_verdicts.py` legitimately keeps `anjir.project_id` for `status_text` (`:285`). A file-level allowlist (dry2 `:146-148`) therefore cannot tell a reverted `TestGate.gate` helper (`:190`) or the patch at `:357`. Only the behavioural failure in `TestGate` catches it, and plan:54 does not accept that.
   - Fix: classify per enclosing test function. `TestGate.*` and `test_gate_cli_refusal_uses_exit_code_10` must use `sessions.project_id`. Otherwise, explicitly accept the behavioural failure.

4. **minor: the protocol direct-default proof has no mutation**
   - Location: plan:55 ("Separately prove direct defaults with … `protocol.adapters_module.ADAPTERS`").
   - Evidence: dry2 implemented this as the tautology `assertIs(x, x)` (`f6-dry2/tests/test_sessions.py:283`). A default bound when the function is defined would not be caught; spec §3:75-77 forbids that form.
   - Fix: patch `protocol.adapters_module.ADAPTERS` with a recording fake, then call `protocol.gate` and `protocol.adopt` without `adapters` on an orphan block and assert the fake was called. Name the mutation "bind the default when the function is defined".

5. **minor: a stricter "missing value" check would change behaviour**
   - Location: plan:35 ("resolves a missing value at call time").
   - Evidence: the current code is `adapters = adapters or ADAPTERS` (`anjir.py:138,536,556`), so an empty `{}` also falls back to the default. Rewriting it as `if adapters is None` changes that case.
   - Fix: require `adapters or adapters_module.ADAPTERS` exactly.

6. **minor: the plan departs from the BA-approved spec on operation bodies**
   - Location: plan:81 allows the row `SELECT`, field shaping and identity refusal inline in `ops_sessions.py`.
   - Evidence: spec §4:133-134 says decorated operations "only delegate to core data functions". No decision row or spec note covers the difference.
   - Fix: record a decision row. Alternatively, add a read-only row helper to `core.sessions` in Task 3's file list.

7. **minor: the liveness seam for the Task 3 HTTP read test is not named**
   - Location: plan:87 ("patched liveness raises").
   - Evidence: the scanner from commit 1 also covers `tests/test_api.py`. The operations never read the facade, so an `anjir.ADAPTERS` patch there would be dead and would conflict with the classification.
   - Fix: name the seams: `adapters_module.ADAPTERS`, `adapters_module.Claude.is_alive` and `adapters_module._socket_accepts`.

8. **minor: setup for the CLI `name` arm is incomplete**
   - Location: plan:55.
   - Evidence: CLI `name` exits with code 2 when the Codex thread has no rollout file (`anjir.py:2859-2861`). That happens before `upsert_session`, so the fake would never be probed.
   - Fix: require a rollout file under `CODEX_HOME`. Also require at least one assertion that the fake was called, as in finding 1.

**Checks that hold**
- Counts are 492, then 496 (+4), then 502 (+6), matching spec §5. The protocol changes amend existing tests and add no count.
- Commits and release:
  - The two product commits and the docs commit come before merge, and the tag comes after merge.
  - 0.14.0 is a minor bump.
  - The staging lists match the allowlist.
  - The uncommitted roadmap edit touches only the Seat/Occupancy row and its history line.
- Import direction:
  - `adapters.py` imports only stdlib and `errors`, so there is no `sessions -> protocol` cycle.
  - The existing `MOVED_NAMES` identity loop (`tests/test_protocol.py:331-334`) and the F4 no-duplicate walker (`tests/test_adapters.py:327-335`) both accept the plan's changes.
- Existing coverage of moved behaviour:
  - Reserved name: `test_db.py:126`
  - `_session_dead` outcomes, including `CODEX_SANDBOX`: `test_verdicts.py:158-179`
  - Gate unregistered, unmigrated and pending cases: `test_verdicts.py`
  - Renames: `test_db.py`, `test_handoffs.py`
  - Caller precedence and `--inbox`: `test_cli.py`
- The `anjir.register_claude` (`test_handoffs.py:323`) and `anjir._bind_session` (`test_handover.py:393`) facade patches stay valid, because their callers are facade code.
