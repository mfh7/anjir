# PI3 plan review (GLM 5.3 Flash) round 1

Reviewed artifact: `docs/plans/2026-10-17-anjir-pi3.md` revision 1, author `openai/gpt-6.1-sol`, SHA-256 `f07d56ad70fb3b6c2ba97cbe25a6618a875c4cf95e2a89a96a087f521ec0bd8e` (recomputed, matches). Scope: `docs/intent/pi3.md`; background: PI1 spec §§3.2–3.3, PI2 plan rev 3, PI1/PI2/PI3 decision rows, `docs/process.md`. Plan author and this seat are different models; review admissible. Review boundary (§2.1): side-text production, Pi adapter head recognition, and handover notice delivery at its existing claim boundary; findings outside that model are non-blocking.

## Findings

### 1. minor — Task 2 Step 1's bad-input list contains a valid normal head that the plan itself pins as deliverable
- **Location:** Task 2, Step 1 (bad inputs row `[anjir conv=c1 msg_id=m-1 from=a tier=x hop=1/6 reply_to=-]\nbody`).
- **Evidence:** `_PI_HEAD_RE` matches this text (`conv=([^ ]+) msg_id=([^ ]+) ` — `adapters.py:130`), and the plan's own Task 2 Step 3/`test_n02_head_classes` pin a valid conv head with exactly this shape as delivering (`tests/test_pi_adapter.py:786-796`). The row also contradicts the step's own definition ("normal conv or msg_id tokens containing each forbidden character" — this row contains none). In the dry run the literal list made the focused test unpassable; the row had to be moved out of the bad list before `C(test_pi_adapter,test_pi3_head_grammar_boundaries)` went green (`.devrun/pi3/dry/t2-green.txt`, exit 0 after removing it).
- **Fix:** drop the row from the bad list, or add a forbidden character to its conv/msg_id token (e.g. `msg_id=m]1`), so every bad row is genuinely refused under the strict grammar.

### 2. minor — Task 1 Step 3's non-Pi sub-case is ambiguous and a literal reading has no recipient
- **Location:** Task 1, Step 3 ("mark sender dead … Under subtests … select original Claude sender and then Codex backup `terra` (sender dead only for backup case)"); also "close first using SQL fixture state".
- **Evidence:** the first sentence says to mark the sender dead for the whole test; with the sender dead *and* the Codex backup `terra` dead, `_handover_recipient` returns None and nothing is delivered (observed: `_handover_notice` returned `None`, `fake.sent == []`). The implementable reading — the sender is dead only in the backup case, with the Codex sender's backup alive (or the alive-sender case delivering the byte-identical body to the sender) — works: observed `(as backup for pm) body:codex…` delivered to the alive backup with no `[anjir` prefix, and `body:claude…` byte-identical to the alive Claude sender (`.devrun/pi3/dry/t3-green-test_pi3_handover_to_pi_backup.txt` context; the green conditions test in the dry tree). "Close first using SQL fixture state" is also underspecified (an UPDATE of `handovers.state` vs `handover_cancel`); both work.
- **Fix:** one clarifying clause: for the Claude-sender subtest keep the sender alive; for the Codex subtest mark the *sender* dead while its backup stays alive; name the closing mechanism (`handover_cancel` or an explicit SQL update).

### 3. minor — the A2 mutation row's edit target is under-specified; one literal reading survives the named command
- **Location:** Mutation table, row A2 ("Remove required literal ` to=(?P<target>...)` clause from notice alternative").
- **Evidence:** Task 2 Step 3 mandates the regex be *derived* from `_SIDE_HEAD_TEMPLATES`, so there is no standalone `(?P<target>...)` text to edit. Editing the template text (`to={target}` → `to{target}`) left `C(test_pi_adapter,test_pi3_head_grammar_boundaries)` green (observed exit 0, Ran 1, OK): the derived pattern still matched the good notice row because the token grammar absorbed the stray `=` into the target capture, so the mutant survived the named command. Editing the *derived pattern* (dropping the target clause from the compiled alternatives) does kill it (observed exit 1, failure at the missing-to refusal; `.devrun/pi3/dry/m-A2-red.txt` is the second attempt; the surviving first attempt is recorded in the session log).
- **Fix:** name the edit target explicitly ("remove the `to=(?P<target>…)` clause from the derived `_ANJIR_SIDE_HEAD_RE` notice alternative, leaving the templates untouched") or add `test_pi3_side_head_builder` to A2's focused command so the exact-suffix pin is in scope.

### 4. minor — Task 2 Step 3's displayed target pattern is not the literal shape template derivation produces
- **Location:** Task 2, Step 3 ("Its resulting pattern must have these exact named alternatives: `\A\[anjir (?:notice msg_id=(?P<notice_id>T) to=(?P<target>T)|profile seat=…|handoff seat=…)\](?=\n|\Z)`").
- **Evidence:** deriving from templates that embed `[anjir ` and `]` yields the brackets *inside* each alternative (`\A(?:\[anjir\ notice\ msg_id=(?P<notice_id>[^\s\]]+)\ to=(?P<target>[^\s\]]+)\]|…)(?=\n|\Z)`, observed from the dry tree). The displayed factored form and the derived form are functionally equivalent, but a developer aiming at the literal displayed string must hand-write the pattern, contradicting the same step's derivation rule.
- **Fix:** state that the displayed pattern is a factored equivalence and the compiled object may carry the per-alternative brackets, or display the template-derived shape.

### 5. minor — Task 1 Step 3's `body:{condition}` exact-body pin is unreachable for conditions with side-effect semantics
- **Location:** Task 1, Step 3 ("Assert each succeeds once … exact prefixed backup bodies").
- **Evidence:** delivering all five conditions against one offer works (`accepted`/`cancelled:*` are not `HANDOVER_OPEN_ONLY`, and `timeout`/`sender_dead`/`refused:*` claim while the offer is open or at refusal time), verified green. The dry run needed `handover_cancel` between offers for the retry half because one seat holds one open offer (`handover.py:_offer_insert` refusal "seat pm already has an open offer"); the step's "second offer" implies this but does not say it.
- **Fix:** name the closing mechanism before the second offer (same fix as finding 2's last clause).

No blocking findings. All count expectations, red/green mechanisms, frozen-gate and traceability claims in the plan reproduce exactly (record below). The plan as written delivers the approved scope (handover notices to Pi through the notice channel; one template-derived side-head grammar shared by the four producers and `Pi.deliver`; first-terminator boundary; Claude/Codex byte-identity preserved; extension untouched; 0.24.2 via the release tool).

## Dry-run record

Scratch tree: `.devrun/pi3/dry/tree` from `git archive 232d5ac | tar -x` (exit 0), made history-capable by a plain copy of `.git` (no git command, no git writes anywhere). Runner copied to `.devrun/pi3/dry/tree/.devrun/pi3/facts/plan-1/run_module.py` per the plan. All commands from the tree with `< /dev/null`; `P` = `~/.anjir/venv/bin/python -B`; `C(FILE,KEY)` = `P .devrun/pi3/facts/plan-1/run_module.py FILE.py KEY`. Logs under `.devrun/pi3/dry/`.

### Baseline (unchanged tree)

| Command | Exit | Output |
| --- | ---: | --- |
| `C(test_pi_adapter)` / `C(test_handover)` / `C(test_notices)` / `C(test_occupancy)` / `C(test_handoffs)` | 0 / 0 / 0 / 0 / 0 | Ran 12 / 65 / 36 / 35 / 53, OK each — matches every author baseline fact |
| full suite, plain brief form (`P -B -m unittest discover` in the review root) | 1 | Ran 811, FAILED (4 failures, 7 errors) — all cwd/git-identity classes (`test_project_id` git-index walk, doctor subtests, snapshot tests); same classes the author recorded at `baseline-occupancy.txt`. Not a tree defect. |
| same suite through the containment runner (`.devrun/pi3/dry/fullsuite.py`) | 0 | **Ran 811 … OK** in 184.6 s |
| `P scripts/verify_frozen_items.py` | 0 | `OK: 15 frozen items byte-identical to e0129c1` |
| `P scripts/traceability.py PLAN PLAN` | 0 | `OK: 4 requirements, 4 criteria, 5 tasks` |

### Task 1 (tests added first, red, then the Step-4 handover edit, then green)

| Step | Command | Exit | Output |
| --- | --- | ---: | --- |
| red | `C(test_handover, test_pi3_handover_to_pi_backup)` | 1 | Ran 1; `0 != 1` at the wire assertion; red investigation printed the event: `{"ok": false, "error": "pi deliver needs an anjir envelope head"}` — the original refusal, as the step requires (`.devrun/pi3/dry/t1-red-1.txt`, `t1-red-1-event.txt`) |
| red | `C(test_handover, test_pi3_handover_conditions_retry_and_other_harnesses)` | 1 | `False is not true : accepted` — Pi attempt returns False (refusal), not a setup error |
| green | `C(test_handover, test_pi3_)` | 0 | Ran 2, OK |
| green | `C(test_handover)` | 0 | **Ran 67**, OK (65+2) |
| green | `C(test_pi_adapter)` | 0 | Ran 12, OK (unchanged) |
| gate | full suite (runner) | 0 | **Ran 813 … OK** (`t1-final-full.txt`) |

Mutations H1–H4 (each: edit → red → restore exact bytes → green; logs `m-H*.txt`):

| Row | Edit | Red (exit 1, Ran 1) | Restore |
| --- | --- | --- | --- |
| H1 | `if rcpt["harness"]=="pi"` → `if False` | `0 != 1` (no wire line) | OK, Ran 1 |
| H2 | condition reversed (`!= "pi"`) | `False is not true : accepted` | OK, Ran 1 |
| H3 | fixed id `m-fixed` | `1 != 5` (distinct-id assertion) | OK, Ran 1 |
| H4a | drop `state='sent'` update | `('claimed',) != ('sent',)` | OK, Ran 1 |
| H4b | drop failed-claim DELETE | `<sqlite3.Row …> is not None` | OK, Ran 1 |

### Task 2 (tests added, reds, then the Step-3 grammar/builder edit, then green)

| Step | Command | Exit | Output |
| --- | --- | ---: | --- |
| red | `C(test_pi_adapter, test_pi3_head_grammar_boundaries)` | 1 | Ran 1, 16 failures at `AssertionError: endpoint accessed` (malformed inputs reached the endpoint through the old greedy regex) |
| red | `C(test_pi_adapter, test_pi3_side_head_builder)` | 1 | `AttributeError: module 'anjirlib.core.adapters' has no attribute '_side_head_text'` (interface TDD red, as declared) |
| green | `C(test_pi_adapter, test_pi3_)` | 0 | Ran 2, OK (after moving finding 1's valid row out of the bad list) |
| green | `C(test_pi_adapter)` | 0 | **Ran 14**, OK (12+2; p04/n01/n02 all still present and green) |
| green | `C(test_handover)` | 0 | Ran 67, OK |
| green | `C(test_adapters)` | 0 | Ran 31, OK (no new methods in that module) |
| gate | full suite (runner) | 0 | **Ran 815 … OK** (`t2-full.txt`) |

Derived regex observed in the tree: `\A(?:\[anjir\ notice\ msg_id=(?P<notice_id>[^\s\]]+)\ to=(?P<target>[^\s\]]+)\]|\[anjir\ profile\ seat=(?P<profile_seat>[^\s\]]+)\]|\[anjir\ handoff\ seat=(?P<handoff_seat>[^\s\]]+)\])(?=\n|\Z)` — every named alternative and the boundary of the plan's target shape are present.

Mutations A1–A8 (logs `m-A*.txt`; each restored green):

| Row | Edit | Red (exit 1, Ran 1) | Restore |
| --- | --- | --- | --- |
| A1 | token → `[^ ]+` | `endpoint accessed` (tab/bracket tokens accepted) | OK |
| A2 | target clause removed from the derived pattern | refusal missing (endpoint accessed) | OK — see finding 3 for the surviving template-reading |
| A3 | drop `(?=\n|\Z)` | `endpoint accessed` (`to=pi]body]` accepted) | OK |
| A4 | notice id hardcoded `'notice'` | `'notice' != 'm-1'` | OK |
| A5a/A5b | fixed profile suffix / fixed handoff suffix | `head:pm#m-fixed` / `head:pm@p#m-fixed` regex mismatches | OK each |
| A6 | guard bypassed (`header="", msg_id="unknown"`) on `C(test_pi_adapter, test_n02_head_classes)` | 3× `AnjirError not raised` with the live endpoint (not missing-facts) | OK, Ran 1 |
| A7 | old `_PI_HEAD_RE` tokens restored | `endpoint accessed` (malformed conv accepted) | OK |
| A8 | builder validation bypassed | `AnjirError not raised` (unused-field case) | OK |

### Task 3 (producer spy tests added, four reds, then the Step-5 migration, then green)

| Step | Command | Exit | Output |
| --- | --- | ---: | --- |
| red | `C(test_notices, test_pi3_notice_producers_share_head)` | 1 | `Expected 'mock' to be called once. Called 0 times.` |
| red | `C(test_occupancy, test_pi3_profile_producer_shares_head)` | 1 | `0 != 1` (spy not called) |
| red | `C(test_handoffs, test_pi3_handoff_producer_shares_head)` | 1 | `0 != 1` (spy not called) |
| red | `C(test_handover, test_pi3_handover_to_pi_backup)` (Step-4 extension) | 1 | `Expected '_side_head_text' to be called once. Called 0 times.` |
| green | the four focused commands | 0 | Ran 1 OK each |
| green | `C(test_notices)` / `C(test_occupancy)` / `C(test_handoffs)` / `C(test_handover)` / `C(test_pi_adapter)` | 0 | **37 / 36 / 54 / 67 / 14**, OK — exactly the plan's counts |
| gate | `P scripts/verify_frozen_items.py` | 0 | `OK: 15 frozen items byte-identical to e0129c1` |
| gate | full suite (runner) | 0 | **Ran 818 … OK** in 211.3 s (`t3-full.txt`) — the plan's final expected count |

Mutations P1–P5 (logs `m-P*.txt`; each restored green):

| Row | Edit | Red (exit 1, Ran 1) | Restore |
| --- | --- | --- | --- |
| P1 | literal head restored in flush_notices | spy not called | OK |
| P2 | literal head restored in waive | `0 != 1` (second spy call missing) | OK |
| P3 | literal profile first line | `0 != 1` | OK |
| P4 | literal handoff prefix | `0 != 1` | OK |
| P5 | Task-1 literal handover prefix | `Expected '_side_head_text' to be called once. Called 0 times.` (delivery still succeeds) | OK |

### Final state of the dry tree

`git status --short` (tree): exactly `M anjirlib/core/{adapters,handoffs,handover,notices,occupancy}.py` and `M tests/{test_handoffs,test_handover,test_notices,test_occupancy,test_pi_adapter}.py` — the plan's declared file set, nothing else. No facade/ownership-map/envelope/send/extension edits (`git diff` greps for `claude|codex` in adapters.py diff: empty; `pi-extension/` untouched). Cumulative ledger +7 → 818 confirmed by execution at every task boundary (813, 815, 818).

## Facts not verified by this seat

- No live Pi session, no TypeScript/extension runtime, no VPS, no network, no installs (brief-forbidden). Extension behavior stays source-backed (`pi-extension/anjir.ts` read; no edit planned or made); live confirmation is QA-owned per the plan.
- The pm gates (`scripts/gate.sh pi3 … 818`, `scripts/release.sh 0.24.2 PI3`), first pass, code review and QA are Task 4–5 pm scope and were not executed.
- The author's stored facts under `.devrun/pi3/facts/plan-1/` were read; the five focused baselines and the probe claims they record were independently reproduced (see Baseline), not taken on trust.
- The full-suite assumption "811 base" was independently observed through the containment runner; the plain-command failure mode above is an environment fact (cwd/git-identity classes), consistent with the author's `baseline-occupancy.txt` record, and is why the plan designates the runner for contained execution.

## Containment notes (this run)

- All commands run with `< /dev/null`; no network, no installs, no git writes in the review root (archive + plain `.git` copy only); every output, log and mutant file under `.devrun/pi3/dry/`; the dry tree's `mkdtemp` roots resolved under the tree's `.devrun/pi3/s` (relative socket paths — the AF_UNIX length accommodation works, all binds succeeded, none skipped).
- Incident, recorded against this run: the brief-required plain full-suite command was run once in the review root, whose interpreter created `__pycache__` directories under `tests/` and `anjirlib/` in the review root (outside `.devrun/`). They were deleted in the same session; `git status --short --untracked-files=normal` in the review root now shows only `?? BRIEF.md`, and no file written by this seat remains outside `.devrun/pi3/dry/` (verified by `find -newer BRIEF.md`).
- Two log files were briefly misdirected to the review root / tree root by relative-path redirections and were moved into `.devrun/pi3/dry/` immediately; nothing remains.

OK
