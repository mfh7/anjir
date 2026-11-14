# F10/F11 BA spec review (Fabian, claude-fable-5-1, headless plan mode), spec revision 1

Run 2026-09-29 10:53-10:57 WIB in detached copy `ba-copy-1` (slice worktree unchanged afterwards: pm checked status and HEAD `74de0e8`). One run reviewed both specs. Report verbatim:

F10: blocking: move list is not executable as a pure move (`wrap_main` has no route to `outbox_write`, `session_start_main` has no route to `HANDOVER_CHECK_BUDGET`), the patch table is false against the tests, and step (b) AD3 operations are dropped without a logged decision.

F11: blocking: step (b) AD3 operations are dropped without a logged decision, the stored-callback seams break existing patches the table claims to retarget, and the patch table is incomplete and miscited.

Read-only review; no file changed, no test run. Baseline 513 confirmed by static count of `def test_` in `tests/*.py`. No plan file written: the deliverable is this verdict.

## F10 findings

### Blocking

1. **Step (b) is missing without a logged decision.**
   - Evidence: foundation `:109-110` lists `handoffs_list` (read), `wrap` and `claim` (write). Foundation `:267-273` and `:306` require the module's operations in each F3-F11 step. Spec `:9` says "no AD3 operation".
   - `docs/intent/f10.md:11` keeps foundation scope normative. `docs/decisions.md:26` says no scope reduction without a logged user decision. The F8 exemption covered `waive` only (`docs/decisions.md:19`).
   - Required change: add step (b) with contracts, as F6/F7 did, or cite a logged decision that defers it. Version becomes minor if operations are added (`CHANGELOG.md:3-4`).

2. **`wrap_main` moves but calls F9's `outbox_write`.**
   - Evidence: `anjir.py:1087`. Spec `:18` forbids importing `anjir` or F9, and §3 defines no seam for it.
   - Foundation `:257` puts `wrap_main` in `cli/main.py` ("wrap_main folded in", F13). It is a dispatcher: it takes the argparse namespace, prints, and reads stdin (`anjir.py:1055-1099`).
   - Required change: state one route. Either `wrap_main` stays in the facade (then `_connect_any` and `_caller_ident`, used only by it at `anjir.py:1058,1065,1066,1091`, need an owner), or an explicit bound seam. PM must log it.

3. **`HANDOVER_CHECK_BUDGET` stays in the facade, but moved `session_start_main` reads it.**
   - Evidence: `anjir.py:1446`; spec `:16`; F11 spec `:16`. It shares one tuple assignment with `SESSION_START_BUDGET` (`anjir.py:1310`), which moves.
   - Required change: move it with F10, or define a seam. Correct both specs.

4. **The stored callback breaks the patches the table says stay valid.**
   - Evidence: spec `:22` stores a callable; spec `:37` keeps `anjir._handover_checks_safely` patches on the facade.
   - `tests/test_handoffs.py:432,451` patch the facade name and run `main(["session-start", "claude"])`, which reaches `session_start_main`. A stored function object is not replaced by a facade patch, so `checks.call_count == 1` at `:457` fails.
   - F8's same seam is a stored object read through a wrapper (`anjirlib/core/notices.py:34,59-62`).
   - Required change: name the stored attribute or wrapper, and retarget these patches to it. `tests/test_api.py:292` reaches facade `register` (`anjir.py:2246`) and stays facade; the table merges the two cases.

5. **The claim "no other existing patch target names a moved F10 object" is false.**
   - `TestSessionStartMain.main_` patches facade names passed as keyword arguments (`tests/test_handoffs.py:433-436`):
     - `start_text` at `:462,478,489,527,539`;
     - `SESSION_START_BUDGET` at `:478,489`;
     - `pred_tail` at `:516`.
   - The names are call keywords, so an AST scan of patch targets does not see them.
   - `tests/test_handoffs.py:323` patches `anjir.register_claude` and reaches moved `session_start`; `:328` asserts `adapters=self.ad`.
   - `tests/test_handoffs.py:303` patches `anjir.ADAPTERS` and reaches moved `session_start` (`anjir.py:1388`). The F11 table lists this site; it is F10 work.
   - Required change: complete the table, and state how the structural test classifies the keyword-driven patches.

### Major

6. **`_auto_name` evidence is incomplete.** Spec `:18` names three uses. `handover_accept` also uses it (`anjir.py:628`), as `docs/decisions.md:49` and F11 spec `:7` say. Correct the sentence.
7. **`_thread_may_use` has no handoffs caller.** Its only callers are in `_drain_outbox` (`anjir.py:748,753`), which is F9. The boundary criterion (`docs/decisions.md:49`) keeps a name shared with an unextracted group in the facade unless its §4 duty is handoffs. State the duty argument or leave it for F9.
8. **Facade call-site list is incomplete.** Spec `:24` names wrap dispatch, register/name and SessionStart. `_drain_outbox` also calls `_thread_may_use`, `_seat_of` and `write_handoff` (`anjir.py:748-760`). State whether those stay alias calls, as F8 did for `open_messages` (`docs/decisions.md:41`).
9. **Adapter default for `_deliver_seat_handoff` is not stated.** Facade calls pass no `adapters` (`anjir.py:2245,2259`). After the move the default resolves in core, so `anjir.ADAPTERS` patches on register/name paths no longer reach it. State a facade pass-through (F6 precedent) or name the dual patches.
10. **Call-site edits are an exception to the pure move.** F8 had this logged (`docs/decisions.md:39`). F10 needs the same row.

### Minor

11. Spec gives no file for the four structural tests and no count for step (b).
12. Roadmap order changes (`docs/roadmap.md:64-66`); the spec does not list the roadmap update in the release step.
13. Spec does not say whether F11 starts from merged F10 or stacks on its branch. Versions 0.15.1/0.15.2 assume F10 merges first.
14. `anjir.connect` patches that reach `wrap` or `session-start` through `main` are not classified. Not verified by me; plan input.

### Verified, no finding

- Split decision holds: handover calls handoffs at `anjir.py:343,650`; no handoffs function calls a handover function except the hook call at `anjir.py:1447`.
- Move list matches every definition in `anjir.py:903-1493`.
- `_tmux_pane`, `_claim`, `pane_key`, `_seat_of` sites match the cited lines.

## F11 findings

### Blocking

1. **Step (b) is missing without a logged decision.** Foundation `:110` lists `handover_offer`, `handover_accept`, `handover_cancel`. Spec `:7` authorizes none. Same evidence and required change as F10 finding 1.

2. **`_bind_send_profile` breaks an existing patch.**
   - Evidence: `tests/test_handover.py:492-495` patches `anjir._send_profile`, `anjir._wait_for_claims` and `anjir._handover_notice` through a loop variable, and reaches moved `handover_accept` (`anjir.py:644-649`).
   - The table lists only `_handover_notice`. A facade patch does not replace a stored callback.
   - Required change: list all three, name the stored attribute, and state the patch target for `_send_profile`.

3. **`_handover_checks_safely` row does not prove the F10 binding.** Spec `:38` retargets `tests/test_handoffs.py:432,451` to `core.handover._handover_checks_safely`. SessionStart calls the callback stored in `handoffs`, so that patch does not reach it. Depends on F10 finding 4.

4. **`HANDOVER_CHECK_BUDGET` contradiction.** Spec `:16`; see F10 finding 3.

### Major

5. **Table miscites `tests/test_api.py:292`.** That line patches `_handover_checks_safely`, not `handover_checks` (`tests/test_api.py:290-293`). Move it to the correct row and state its target: it reaches facade `register`, which F11 routes through `handover.<name>` (spec `:24`).
6. **`tests/test_notices.py:702` is missing.** It stubs `anjir.handover_offer` to drive the CLI arm. Once the arm calls `handover.handover_offer`, the stub no longer intercepts and the real function runs. State the retarget, or an allowlist entry plus the route.
7. **`tests/test_handoffs.py:303` belongs to F10.** See F10 finding 5.
8. **No merge-order statement.** Spec `:28` assumes baseline 517. State that F11 starts after F10 merges, and restate counts if F10 gains step (b) tests.

### Minor

9. Spec gives no file for the four structural tests.
10. Spec `:41` names no assertion for the rebound F8 callback. Name it: `notices._handover_checks_callback is handover._handover_checks_safely` (`anjirlib/core/notices.py:34`, `anjir.py:2014`).

### Verified, no finding

- Move list matches every definition in `anjir.py:324-658` except `_auto_name` (F10).
- Core dependencies exist: `_caller_row` (`anjirlib/core/sessions.py:132`), `_bind_session` (`:61`), `by_user_allowed` (`anjirlib/core/protocol.py:28`), `_alive_cached` (`anjirlib/core/adapters.py:281`), `load_roster` (`anjirlib/core/roster.py:59`).
- `_handover_recipient` has one views caller (`anjir.py:1624`).
- `load_roster`, `_bind_session`, `connect` and `handover_checks` sites at `tests/test_handover.py:52,93,103,280,311,319,394,484,562` match.

## Questions

**For the user (product):**
1. Do F10 and F11 deliver their AD3 operations now, or are they deferred to FA? Deferral reduces foundation scope (`docs/decisions.md:26`).
2. Seat/Occupancy is ordered "after F11" (`docs/roadmap.md:67`) because it edits settled modules. F9 now runs after F11. Does Seat/Occupancy wait for F9?

**For the PM (technical):**
1. Owner of `wrap_main`: facade until F13, or core with a seam to `outbox_write`.
2. Owner of `HANDOVER_CHECK_BUDGET` and of `_thread_may_use`.
3. Log the call-site exception rows for F10 and F11.

---

# Re-review, spec revision 2 (Fabian, claude-fable-5-1, headless plan mode)

Run 2026-09-29 11:06-11:09 WIB in detached copy `ba-copy-2` (slice worktree unchanged afterwards: pm checked status and HEAD `74de0e8`). Report verbatim:

F10: blocking: step (b) contracts are false against the code (handoff ids are strings, not integers) and `claim_text`, which the `claim` operation must wrap, has no owner in the move list.

F11: blocking: step (b) contracts are false against the code (offer id is a string; core returns text, not the stated fields) and the `handover_accept` contract contradicts "operations only".

Read-only review; no file changed, no test run, no plan file written (the brief limits writes to the copy). Baseline 513 confirmed by static count of `def test_` in `tests/*.py`.

## Prior findings

- **F10 rev-1 findings 1-14:** all resolved in rev 2 (spec `:11,13,19-26,34-40,54`; decisions `:50-51`). Finding 1 is resolved in form only; see F10-1 and F10-2.
- **F11 rev-1 findings 1-10:** all resolved. Finding 1 is resolved in form only (F11-1 to F11-3). Finding 6 depends on F11-5.
- The three pm decision rows do not contradict the foundation.

## F10 findings

### Blocking

1. **Id type is wrong.**
   - Evidence: spec `:51-52` gives `id: integer` for the `wrap` result and for `claim` input and result. Handoff ids are strings: `"w-" + uuid.uuid4().hex[:12]` (`anjir.py:946`).
   - A closed schema with an integer id rejects every real id, so `claim` cannot be called.
   - Required change: `id: string` in all three places.

2. **`claim_text` has no owner.**
   - Evidence: `anjir.py:1029` is absent from both rows of the ownership table (spec `:19-20`). It is the only function with the claim semantics: unknown id, lost race, already-claimed and superseded notes.
   - Its duty is "claims" (foundation `:252`), and its only dependencies move (`_claim`, `_inject_handoff`). An operation in `anjirlib/api` cannot import the facade.
   - Required change: move `claim_text` in commit (a) and keep a facade alias (`testdata/import_surface.txt:146`), or name the core function the `claim` operation delegates to.

### Major

3. **`claim` result is not verifiable.**
   - Spec `:52` returns `{id, state, text: string/null}`. `claim_text` always returns text or raises (`anjir.py:1031-1044`), so the `null` case is undefined.
   - "Already claimed by another" and "superseded" exist only as a note inside the text. `state` does not say whether this call claimed.
   - Required change: define the `state` values, the `null` case, and how a caller sees "not claimed by me".

4. **`handoffs_list` row schema is not named.**
   - Spec `:50` says "closed current-list row schema". F6 needed an explicit field list and excluded `cwd` and `native_id` (decisions `:28-29`).
   - Handoff rows hold `body`, `cwd`, `author_native` and `claimed_native` (`anjir.py:952-954`).
   - Required change: list the fields and order. The CLI list shows id, age, key label, author name and title (`anjir.py:989-991`).

5. **`handoffs_list` range rules are undefined.**
   - Spec `:50` says "invalid range fails" and gives no range. `limit=0` means no limit today (`anjir.py:980`).
   - CLI `--all` passes `days=None` (`anjir.py:1059`); `days?: number` cannot express it.
   - Required change: state the bounds and whether `days: null` is allowed.

6. **Identity rule has no logged decision.**
   - Spec `:51-52` allows a registered Claude session only. The CLI also serves Codex through the outbox and the terminal with `--unkeyed` (`anjir.py:1071,1092`).
   - F6 and F7 each have a decision row (decisions `:27,35`); decisions `:50` names no identity rule.
   - Required change: pm logs the rule and the FA carry-over.

7. **`claim` input `who` is redundant.** It must equal `identity.name` (spec `:52`). F7 removed inputs that the identity supplies (decisions `:35`). Remove it, or state why it stays.

### Minor

8. The wrapper `_handover_checks_safely`, `_handover_checks_callback` and `_bind_handover_checks` are new names and are absent from the ownership table. The wrapper shares its name with the real F11 function; F8 used a distinct name (`anjirlib/core/notices.py:59`).
9. Spec `:24` says the facade binds "the facade alias". In F10 the facade name is still the real definition (`anjir.py:530`).
10. Spec `:39` does not state the patch target for `tests/test_api.py:291`. If the facade calls `handoffs._deliver_seat_handoff`, the facade patch no longer intercepts.
11. The `wrap` operation drops the body warning (`anjir.py:967`) and `_checkpoint` (`anjir.py:1098`). State both as intended.

## F11 findings

### Blocking

1. **Offer id type is wrong.** Spec `:41` gives `id: integer`. The id is `"h-" + uuid.uuid4().hex[:12]` (`anjir.py:349`). Required change: `id: string`.

2. **Results have no source under "operations only".**
   - Evidence: `handover_offer`, `handover_accept` and `handover_cancel` return text (`anjir.py:366,384,657-658`). Spec `:41-43` returns id, seat, state and file.
   - The core functions take identity through `env` (`anjir.py:330,376,606`). Operations may not read the environment (spec `:37`).
   - Spec `:45` adds only `ops_handover.py`. F6 needed a core helper for the same reason (decisions `:30`).
   - Required change: state how each operation passes identity to core and gets its fields, and allow the core helper if one is needed.

3. **`handover_accept` "no profile/check routing" contradicts the delegate.**
   - Evidence: spec `:42`. Core `handover_accept` runs `_send_profile`, notices and `_handover_checks_safely` itself (`anjir.py:622,644-656`).
   - In F7 the skipped side effects were in the CLI arm, not in core (decisions `:35`).
   - Required change: say that core side effects run, or name the core change, which is then not "operations only".

### Major

4. **`handover_offer` result omits the launch command.** The CLI returns it (`anjir.py:364-367`); the sender needs it to start the receiver. State whether it is returned.

5. **Facade call-site routing is not listed.**
   - Spec `:30` retargets `tests/test_notices.py:702` to `handover.handover_offer`. That works only if the CLI arm (`anjir.py:2222`) calls through the module attribute.
   - Spec `:26` keeps `tests/test_api.py:292` on the facade, so register (`anjir.py:2246`) calls the facade name.
   - Required change: list every facade call site (`anjir.py:872,2014,2217-2222,2246,2295`) with its route.

6. **Identity rule has no logged decision.** Spec `:37` allows Claude only. CLI handover also serves Codex outside the sandbox (`anjir.py:1114`). Same required change as F10-6.

### Minor

7. `by_user` is in the schema but `true` is always rejected (spec `:43`). Remove it, as F7 did with unsupported inputs.
8. The `handover_cancel` result has no offer id.
9. Spec `:16` does not say whether the facade or `handover` calls `handoffs._bind_handover_checks`.
10. Spec `:27` does not say whether the CLI arms pass `adapters=ADAPTERS` (the F10 route) or core resolves them.

## Verified, no finding

- Split and order hold: handover calls handoffs at `anjir.py:343,650`; no reverse call except the hook at `anjir.py:1447`.
- Counts are consistent: 513 + 4 + 6 = 523; 523 + 4 + 6 = 533.
- All cited patch sites match: `tests/test_handoffs.py:14,252,256,296,303,323-328,396,431-436,450-451,514`; `tests/test_handover.py:52,77,93,103,280,311,319,394,484-495,506,537,562-563,583,678,689,701,709`; `tests/test_api.py:290-293`; `tests/test_notices.py:702`.
- `_thread_may_use` callers are only `anjir.py:748,753`.
- The F8 pattern matches `anjirlib/core/notices.py:34,43-45,59-62`.

## Questions

**For the user (product):**
1. Seat/Occupancy is ordered "after F11" (`docs/roadmap.md:67`). F9 now runs after F11. Does Seat/Occupancy wait for F9? This is still open from revision 1.
2. Must the `handover_offer` operation return the launch command?

**For the pm (technical):**
1. Identity rule for the six operations (Claude only), plus the FA carry-over.
2. `handoffs_list` takes a caller-supplied `cwd` on an HTTP read and runs `git -C <cwd>` (`anjirlib/core/sessions.py:24`). Accept this, or restrict it.
3. Owner of `claim_text`.
4. Whether step (b) may add core helpers, as F6 did.

---

# Re-review, spec revision 3 (Fabian, claude-fable-5-1, headless plan mode)

Run 2026-09-29 11:15-11:18 WIB in detached copy `ba-copy-3` (slice worktree unchanged afterwards: pm checked status and HEAD `74de0e8`). Report verbatim:

F10: blocking: `handoffs_list` is a read operation that must pass a schema test over HTTP, but the spec's identity rule refuses the only identity the HTTP layer can supply.

F11: OK

Read-only review; no file changed, no test run, no plan file written (the deliverable is this verdict). Baseline 513 confirmed by static count of `def test_` in `tests/*.py`.

## Prior findings

- **F10 rev-2 findings 1-7, 10, 11:** resolved (spec `:9,19,52-54,39`; decisions `:52-53`).
- **F10 rev-2 finding 8:** partly resolved. The three names are now in the ownership table (spec `:19`). The wrapper still shares its name with the real F11 function. Plan input.
- **F10 rev-2 finding 9:** not resolved. Spec `:24` still says "facade alias"; in F10 the facade name is the definition (`anjir.py:530`). The change log (`:71`) claims it is clarified.
- **F11 rev-2 findings 1-4, 6-10:** resolved (spec `:16,33-34,40-48`).
- **F11 rev-2 finding 5:** resolved, except for the contradiction in F11-3 below.
- The pm decision rows do not contradict the foundation, except the `handoffs_list` part of decisions `:52` (F10-1).

## F10 findings

### Blocking

1. **`handoffs_list` identity rule contradicts the foundation and the spec's own HTTP test.**
   - Evidence: spec `:46` says all operations accept only a Claude `session` principal. Spec `:48,56` require an HTTP schema test for `handoffs_list`.
   - The HTTP layer always passes `identity.http_agent()` (`anjirlib/api/http.py:144`), and a `ValueError` becomes 400 (`http.py:147-148`). The HTTP test can never get a result.
   - Foundation `:121` serves read operations over HTTP with the read token; `:193` defines "agent via HTTP" as read-only; `:270` requires the HTTP schema test.
   - Precedent: the F6 `sessions` read ignores identity (`anjirlib/api/ops_sessions.py:24-28`).
   - Decisions `:52` says "all six operations" but refuses "before any write", and its precedents (F6 `register`, F7 `send`) are writes.
   - Required change: limit the identity rule to the five write operations, and state which identities `handoffs_list` accepts. The pm corrects decisions `:52`.

### Major

2. **Defaults for omitted `days` and `limit` are not stated.** Spec `:52` defines `null` but not omission. Core defaults are `days=LIST_DAYS`, `limit=None` (`anjir.py:972`). State both.
3. **`limit` range is inconsistent.** `0` means unlimited, but 6 is refused (`1..LIST_MAX`, spec `:52`). The CLI list has no limit (`anjir.py:1059`). State the purpose of the upper bound, or remove it.
4. **`wrap` with `title: null` has no defined result.** Spec `:53` allows `null`. The CLI refuses a missing title before validation (`anjir.py:1068-1069`), and `_check_handoff` raises `AnjirError` (`anjir.py:918-919`). State the outcome, or make `title` a required string.
5. **The reason for refusing `unkeyed: true` is false.** Spec `:53` says "because principal is named". A named Claude session can write an unkeyed handoff today (`anjir.py:1092-1096`, `925-928`). The refusal itself follows decisions `:52`. Correct the reason, record the FA carry-over, and remove the input that only accepts `false` (as F11 removed `by_user`).

### Minor

6. `claim` `text`: spec `:54` says both "preserves `claim_text` text" and "always injected handoff text". State whether the `note:` line (`anjir.py:1041-1044`) is in `text`.
7. The patch table omits F10-reached sites that stay valid through existing seams: `tests/support.py:270-274` (`load_roster`, reaches moved `_seat_of`) and `tests/test_handover.py:678,689,701,709` (register/name reach `_deliver_seat_handoff`). List them so the structural scan classifies them.
8. Spec `:39`: `tests/test_api.py:290-293` calls the `register` operation through the registry, not facade `register`. The patches are negative guards. My earlier reviews described this site wrongly; the retarget to `handoffs._deliver_seat_handoff` is still correct.

## F11 findings

### Major

1. **`handover_offer` `file` can read the process cwd.** Core calls `os.path.abspath(file)` (`anjir.py:339`), which resolves a relative path against the process cwd. Foundation `:106` and spec `:40` forbid that. Require an absolute path (`ValueError` before write), or add a `cwd` input.
2. **`handover_accept` `text` is not defined.** Spec `:47`. Core returns "you now hold seat ..." plus the handoff text when one exists (`anjir.py:657-658`). State what `text` holds and what it is when there is no handoff.
3. **The `tests/test_api.py:292` row contradicts the `anjir.py:2246` row.** Spec `:26` keeps the patch facade-only "until facade calls `handover._handover_checks_safely`". Spec `:34` makes the facade call exactly that in F11. State the F11 target. The site is a negative guard on the `register` operation (see F10-8).
4. **`handover_offer` does not state the missing watcher start.** The CLI arm starts the sender's watcher (`anjir.py:2224-2225`). Without it, timeout and `sender_dead` notices wait for another trigger. F7 stated the same omission with an FA carry-over (decisions `:35`). State it and log the carry-over.

### Minor

5. `_send_profile` is a facade definition (`anjir.py:134`), not an alias (spec `:16`), and no later owner is named (spec `:12`). It is not in `anjirlib/core/send.py`, although decisions `:49` lists it under send.
6. Defaults are not stated: `permission_mode` (`"auto"`, `anjir.py:328`), `model`, `to`, `backup`.
7. The accept operation refuses an unregistered caller with `ValueError` before any write. The CLI records `handover_refused` and notifies the sender (`anjir.py:616-621`). State this difference.
8. Accept can block up to `HANDOVER_ACCEPTED_WAIT` = 10 s (`anjir.py:585-599`). State it in the contract.

F11 majors 1-4 are spec edits and need no further BA round if they are applied as written.

## Verified, no finding

- Counts: 513 + 4 + 6 = 523; 523 + 4 + 6 = 533.
- Ids are strings (`anjir.py:349,946`). `claim_text` is in the locked import surface (`testdata/import_surface.txt:146`).
- All cited patch sites match: `tests/test_handoffs.py:14,252,256,296,303,323-328,396,431-436,450-451,462,478,489,514,516,527,539`; `tests/test_handover.py:52,77,93,103,280,311,319,394,484-495,506,537,562-563,583`; `tests/test_notices.py:702`.
- Facade call sites match: `anjir.py:2014,2217-2222,2245-2246,2259,2295`.
- Order, split and Seat/Occupancy match the intent record (`docs/intent/f10.md:5,15`), decisions `:49,54` and `docs/roadmap.md:64-67`.
- `HANDOVER_CHECK_BUDGET` shares the assignment at `anjir.py:1310`. `_thread_may_use` has no handoffs caller.

## Questions

**For the user (product):** none.

**For the pm (technical):**
1. Which identities may call `handoffs_list`? Over HTTP it exposes handoff titles and author names to any holder of the read token.
2. Log FA carry-overs: unkeyed `wrap` by operation, and watcher start for operation offers.
3. Name the owner slice of `_send_profile`.

---

# Re-review, spec revision 4 (Fabian, claude-fable-5-1, headless plan mode)

Run 2026-09-29 11:24-11:28 WIB in detached copy `ba-copy-4` (slice worktree unchanged afterwards: pm checked status and HEAD `74de0e8`). Verdicts: F10 OK, F11 OK. Report verbatim:

F10: OK

F11: OK

Read-only review. No file changed, no test run. No plan file written: the brief limits writes to the copy, and the deliverable is this verdict. Baseline 513 confirmed by static count of `def test_` in `tests/*.py`. No revision-3 spec text exists in the copy, so "nothing else changed" is checked against my revision-3 findings and citations, not by diff.

F10 majors 1-3 are spec edits. No further BA round needed if applied as written.

## Prior findings

- **F10 rev-3 blocking 1:** resolved (spec `:48`, decisions `:55`). Matches `anjirlib/api/http.py:144` and `anjirlib/api/ops_sessions.py:24`.
- **F10 rev-3 majors 2, 4, 5:** resolved (spec `:52`, `:53`, `:48`; decisions `:56`).
- **F10 rev-3 major 3:** resolved in form only. See F10-2.
- **F10 rev-3 minors 6, 8:** resolved (spec `:54`, `:37`).
- **F10 rev-3 minor 7:** partly resolved. See F10-5.
- **F10 rev-2 finding 9:** not resolved, third round. See F10-3.
- **F11 rev-3 majors 1-4, minors 5-8:** applied as written (spec `:44-46`, `:26`, `:12`, `:16`).
- Decisions `:50-56` do not contradict the foundation.

## F10 findings

### Major

1. **Patch table omits `tests/test_sessions.py`; one test breaks in commit (a).**
   - Evidence: `tests/test_sessions.py:517-522` patches `anjir.ADAPTERS` and `anjir.register_claude`, calls `anjir.session_start`, and asserts `adapters=self.ad`.
   - After the move, `session_start` reads `handoffs.adapters_module.ADAPTERS` and `handoffs.sessions.register_claude` (spec `:35`). The facade patches do not reach it, so the 517 gate fails.
   - `tests/test_sessions.py:83` allowlists `TestSessionStart.start` as a facade adapter test. Spec `:35` retargets that same helper (`tests/test_handoffs.py:303`), so the entry becomes stale.
   - Precedent: F7/F8 needed a logged row for this allowlist (decisions `:42`).
   - Required change: add rows for `tests/test_sessions.py:83,89,507-522` with target and classification. State that `session_start` leaves the F6 pass-through set (five paths become four).

2. **`limit` cap purpose contradicts the default.**
   - Evidence: spec `:52` says the `1..LIST_MAX` cap "protects API response work". The same row makes omitted, `null` and `0` unlimited.
   - Result: `limit: 6` is refused, no `limit` returns every row. The cap protects nothing.
   - `LIST_MAX = 5` is the SessionStart list size (`anjir.py:905,1375`), not an API bound.
   - Required change: remove the upper bound, or make the default bounded. See pm question 1.

3. **`_handover_checks_safely` is listed as a moved name, but the facade keeps its own definition until F11.**
   - Evidence: spec `:17` lists it under `core.handoffs`. `anjir.py:530` is the real definition and stays until F11 (F11 spec `:11`).
   - Spec `:42` test 1 proves "no residual definition"; spec `:40` rejects "any other F10 facade duplicate". Both reject the facade definition that must remain.
   - Spec `:22` still says the facade binds its "check alias". If the facade name were aliased to the wrapper, binding it makes the wrapper call itself.
   - Change log `:74` answers a different finding (`claim_text`).
   - Required change: mark the three callback names as new in F10, not moved. Exempt facade `_handover_checks_safely` from the identity test. Replace "alias" with "definition".

### Minor

4. **`claim` `state` values are not a closed list.** Spec `:54` names three non-winning outcomes and no winning value. It does not say whether `state` is the ledger state or an outcome. List the enum.
5. **Roster seam is miscited.** `tests/support.py:270-272` patches `anjir.load_roster`, which does not reach moved `_seat_of`. The reaching patch is `core_roster.load_roster` at `:274-276`. `tests/support.py:233-237` (`HBase`, used by `TestSeatHandoff`, `tests/test_handover.py:628`) reaches `_deliver_seat_handoff` and is absent. Correct the row at spec `:39`.
6. **`wrap` empty-input outcome is unclear.** Spec `:53` says `cwd` must be non-empty "where `_check_handoff` requires it". `_check_handoff` checks title and body only (`anjir.py:916-922`) and raises `AnjirError`. `write_handoff` accepts an empty `cwd` (`anjir.py:945`). State the rule and the error type for `cwd`, `title` and `body`.
7. **`claim_data` is a write helper.** Spec `:7` allows "read-only/result-shaping" helpers. `claim_data` must run `_claim`. State that `claim_text` and `claim_data` share one implementation.
8. **HTTP method is not stated.** `handoffs_list` needs `cwd`; the router reads arguments only from a POST body (`anjirlib/api/http.py:131-141`). Plan input.

### Verified, no finding

- Order, split and binding match `docs/intent/f10.md:5-7,15` and decisions `:49,50,54`.
- Counts: 513 + 4 + 6 = 523.
- Cited sites match: `tests/test_handoffs.py:14,252,256,296,303,323-328,396,431-436,450-451,514`; `tests/test_api.py:290-293`; `tests/test_handover.py:678,689,701,709`; `anjir.py:748-760,2245,2259`.
- Only `tests/test_handoffs.py:14` patches `_seat_of`; it reaches `_handoff_key`, not the drain. The F9 alias route holds.
- `handoffs_list` fields match `_list_lines` (`anjir.py:989-991`). Defaults match `open_handoffs` (`anjir.py:972`).

## F11 findings

### Minor

1. **`handover_offer` result `file` for `file: null` is not stated.** Core stores `handoff:<id>` (`anjir.py:346`). State that value.
2. **Empty string `file` is undefined.** Core treats it as absent (`anjir.py:338`). State refusal or the handoff path.
3. **Row at spec `:34` cites `anjir.py:2245`.** That line is `_deliver_seat_handoff` (F10). The check calls are `:2246,2295`.
4. **`tests/test_sessions.py` allowlist is not classified.** Handover entries (`:71-78`) stay valid through the `adapters=ADAPTERS` pass-through. State it, and the rule-5 module set edit, as in decisions `:42`. Plan input.

### Step (b) contracts

- Results have a source in core: id `anjir.py:349`, launch `:364-365`, accept text `:657-658`, cancel id `:384`.
- Accept side effects match core (`anjir.py:642-656`) and decisions `:53`. Wait bound matches `:585`.
- Identity rule matches decisions `:52,55`. Watcher omission matches decisions `:56`.
- No contradiction with the foundation `:106,121,267-271`.

## Questions

**For the user (product):** none.

**For the pm (technical):**
1. `handoffs_list` `limit`: no upper bound, or a bounded default. Over HTTP any read-token holder can request all rows.
2. Log that `session_start` leaves the F6 facade adapter pass-through set in F10.
