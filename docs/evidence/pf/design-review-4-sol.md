# PF design note review (Sol) round 4

Review boundary: the four launch-mistake classes approved in the recorded 16:55/16:57 exchange, under an **honest-mistake model**, not deliberate evasion. I reviewed revision 4 afresh against the user’s words, PF decisions, supplied briefs and launchers, current code, process requirements, and PX8 revision 4.

**Placement is now appropriate, but placement alone does not establish the missing input and lifecycle contracts. The note is not yet ready for specification.**

## Findings

1. **Blocking — P3 drops the approved commit check while still calling itself “brief and commit.”**

   **Location:** `docs/intent/pf.md:95-96`, with the approved solution at `:50-53`.

   **Evidence:** The 16:55 solution explicitly includes refusing when “the copy’s commit differs.” P3 specifies stored-brief byte equality and harness model/brief matching, but no expected commit, its source, or comparison. The new argument list at `:84-85` supplies no commit expectation.

   This is a distinct historical mistake: process rule 15 requires the copy’s actual HEAD and launcher pin to agree; every supplied launcher has an explicit HEAD test, for example `devrun-facts/launch-plan-px8-1.sh:7`. PX8 §4 (`devrun-facts/px8/2026-10-17-anjir-px8-design.md:92-96`) validates git-root/project identity and brief bytes, not an expected HEAD.

   **After the fix:** identify the authoritative expected commit and require comparison with the actual launch copy before spawning. Preserve the separate reviewed-artifact hash obligations of process §2.12. If removing the commit predicate is proposed, the PM must resolve that departure from the approved solution rather than leave it to the spec author.

2. **Blocking — P3 improves model matching, but “contains the brief path or reads it on stdin” does not yet bind the checked brief to the actual input.**

   **Location:** `docs/intent/pf.md:84-85,95-96`.

   **Evidence:** `seat_recorder.py:61-65,181-184` holds command argv and an input stream, then passes them through. Being inside that function makes validation possible; it does not itself establish what bytes arrive on stdin.

   The supplied Pi launchers use a natural-language prompt naming a brief; Claude instead receives redirected brief bytes (`devrun-facts/launch-plan-px8-1.sh:15`; `launch-pr-px8-1.sh:14`). “Contains the brief path” can be satisfied by a prompt mentioning the checked file while directing the seat to another file. Likewise, checking `--brief` while forwarding unrelated stdin reproduces the ordinary wrong-redirection mistake.

   The note does not decide whether seat-run supplies the checked bytes itself, validates and preserves an input snapshot, or supports a restricted invocation shape. It also names Pi/Claude model-option validation without defining the supported behavior for other harnesses.

   **After the fix:** define the authoritative brief handoff and model-option interpretation for supported launch forms, including conflicting values and stdin. The spec author must not choose between substring presence and actual input binding. Arbitrary prompt understanding is not required; a deliberately restricted contract is sufficient.

3. **Blocking — P4 has a ledger key, but no producer for its required containment evidence or completion-aware lifecycle.**

   **Location:** `docs/intent/pf.md:97-101`.

   **Evidence:** P4 relies on “stored containment output for that run,” but the only new command stores a mark. Nothing specifies who runs containment, captures its exit/output, or binds its inputs and observation time to the selected run.

   Before PX8, `scripts/containment.sh:1-8` needs ROOT, SCRATCH, STAMP and BRIEFS_DIR. Current rows provide cwd/log/start/end, not a run-specific stamp or brief directory (`anjirlib/core/seat_runs.py:105-124`). Moving the check inside seat-run does not create those missing values automatically.

   Neither evidence production nor marking is required to follow authoritative completion. A check performed while a seat is running could therefore become its proof after it ends. Conversely, a killed recorder or failed ledger finish can leave an actually finished run open; current `seat_recorder.py:199-203` explicitly continues after finish failure. “Running rows are not required” does not distinguish that case from a live parallel run.

   **After the fix:** define evidence production, run-specific inputs, storage and association, and require proof after completion. Define handling of abandoned/open rows and failed completion recording while preserving legitimate parallel starts. After PX8, identify how the containment query proves it included the named run rather than relying on a potentially empty or incorrectly stamped slice query.

4. **Blocking — P4’s acceptance predicate remains ambiguous and conflicts with the no-override policy and PX8 result meanings.**

   **Location:** `docs/intent/pf.md:97-99,105-107,116`.

   **Evidence:** P4 requires every ended row to have a mark, not explicitly a **passing** mark. The command accepts `pass|fail`; only `pass` has restrictions. A literal implementation can therefore accept a `fail` mark after missing evidence or a check error and allow the next launch.

   The alternative `pass` after exit 1 with owners is an override in behavior. Process rule 31 records the user’s instruction to fix foreign attribution, not override it (`devrun-facts/px8/process.md:308`). D6’s “no override” does not reconcile that contradiction.

   After PX8, exit 1 means missing/failed enforcement evidence—not an offending-path list. Exit 2 covers active rows and bad/unreadable input. Reports and denials are informational; owner annotations cannot repair enforcement evidence (PX8 §12 at `:228-250`, §15 at `:290`).

   **After the fix:** state one unambiguous acceptance table for `pass`, `fail`, missing evidence and check errors, with a defined recovery path. Do not let a failed/error result satisfy the gate merely because it has been marked. Preserve PX8’s enforcement/report distinction. Any proposed owner-override exception requires PM resolution against the recorded user policy.

5. **Blocking — “every ended seat-run row” has no cutover or row-kind boundary and can block valid launches indefinitely.**

   **Location:** `docs/intent/pf.md:82,97-101,105-107`.

   **Evidence:** Historical rows have no new containment mark or evidence association. Revision 4 removes revision 3’s migration wording without replacing it. The all-history predicate still selects those rows.

   Revision 4 also records preflight failures as refusals. PX8 records these as ended `kind=refusal` rows and separately records PM sessions; neither counts as an executed seat for containment or history (`devrun-facts/px8/2026-10-17-anjir-px8-design.md:98,224,228-230`). P4 does not exclude them. After one refusal, a literal all-ended-row implementation could demand containment of a harness that never started.

   PX8’s cutover deliberately leaves earlier unsandboxed rows before a fresh cutoff and does not backfill them (`:302`). PF’s unrestricted historical selection defeats that policy.

   The supplied fact package contains the brief replay but no seat-run ledger export or per-row containment replay establishing an executable historical migration.

   **After the fix:** define which executed rows acquire the new obligation, how pre-cutover rows are treated, and how refusals and PM sessions are excluded. Do not fabricate historical checks. Record the required historical-run application under process §2.12, or explicitly document unavailable evidence and resolve its operational consequences before specification.

6. **Blocking — P2 declares a comparison basis but gives it no acceptance semantics.**

   **Location:** `docs/intent/pf.md:84-85,91-94`; prerequisite at `:120-123`.

   **Evidence:** `--basis RUN_ID|first-of-kind` is declared and then unused. The note does not require a referenced row to exist, identify what makes it comparable, or define the obligation for `first-of-kind`.

   Rule 51 requires an estimate **from a comparable recorded run**, not just a syntactically valid identifier (`devrun-facts/px8/process.md:328`). The supplied launchers demonstrate useful comparison evidence: `launch-dr-px8-1.sh:3-4` and `launch-cr-so2a-10k.sh:3`.

   The mechanical fit formula is an improvement, but the note no longer explicitly separates checking the estimate’s basis from judging its realism. A spec author could implement either a meaningful basis check or a decorative field.

   The machine schema is correctly labeled unconfirmed. Its pending confirmation should also settle required window coverage, account identification, unit compatibility, and empty/malformed output; “every window” must not become vacuous success when no usable windows are returned.

   **After the fix:** define the mechanically verifiable basis obligation and first-of-kind behavior, and state what remains PM judgment. Keep specification held for the actual machine contract; do not infer a finished interface from the human-output proposal.

7. **Blocking — the PX8 integration description does not identify where checks see the final executed values.**

   **Location:** `docs/intent/pf.md:81-85,103-107`.

   **Evidence:** “Whichever merges second carries the other’s checks forward” is a merge responsibility, not a runtime ordering contract.

   Under PX8, the CLI becomes a client; the runner allocates the run area, overwrites TMPDIR, rechecks guards, and owns row insertion and execution. `_start` and all run writes move to that runner (PX8 §3 at `:76,88`; §14 at `:276`). A module called only in the existing client-side guard location cannot inspect the allocated final TMPDIR. New estimate/basis data also needs to reach whichever process performs the authoritative check.

   Pre-PX8 behavior remains relevant because the note explicitly permits PF to merge first. That phase lacks PX8’s refusal kind, run-area allocation, stored-brief validation and completion machinery.

   **After the fix:** state the authoritative evaluation point and data handoff before and after PX8, including final child environment, brief bytes, quota metadata, run identity and refusal recording. If only one implementation phase is intended, say so and settle the merge/dependency order with the PM. The approved move inside seat-run is sound; a second launcher is not needed.

8. **Minor — P1’s precise accepted language and bounded coverage are still not stated.**

   **Location:** `docs/intent/pf.md:87-90,115`.

   **Evidence:** The “fixed template sentence” is absent from `docs/templates/seat-brief.md`; the note does not quote it. The fixed deferral list is also not supplied normatively.

   `devrun-facts/c1_replay.py:5-8,23-25` supplies a sentence, seven case-insensitive deferral substrings, case-sensitive keywords and a whitespace-stripped exemption. Revision 4 does not adopt those exact semantics. The keyword rule also cannot detect every prose instruction naming a temporary root—for example, “use `<copy>/scratch` for temporary files.”

   **After the fix:** identify the exact sentence, normalization/case rules and phrase list, align the template and replay, and describe the scanner’s actual coverage rather than an unrestricted guarantee about temporary-root prose.

## Round-3 findings 1–7

| Round-3 finding | Revision-4 disposition |
|---|---|
| **1 — actual brief/model binding** | **Partially closed.** Explicit model matching is added, but brief-path occurrence/stdin remains insufficiently defined: finding 2. |
| **2 — external launcher cannot associate the generated run ID** | **Old mechanism made moot.** The new ledger-key association is feasible inside seat-run. Missing evidence production is a separate remaining gap: finding 3. |
| **3 — premature proof and stale/open completion state** | **Not closed.** Finding 3. |
| **4 — containment judgment and owner override** | **Not closed.** The contradictory “unless exit 0” wording is gone, but `fail` acceptance and the owner override remain unresolved: finding 4. |
| **5 — quota fallback authority and validation** | **Fallback questions made moot by the newly approved fresh-machine-only solution.** Future timestamps and mixed non-OK states now explicitly refuse. Basis semantics remain unresolved: finding 6. |
| **6 — historical migration and replay** | **Not closed.** Deleting the migration paragraph does not remove the all-history predicate: finding 5. |
| **7 — exact P1 acceptance language** | **Not closed; still minor.** Finding 8. |

## Scope, authority and historical refusal assessment

The revision **generally stays on the approved goal**. In-product placement, harness independence, refusal recording and no override match the 16:54–16:57 exchange. A Python module inside seat-run is consistent with that direction; the earlier separate POSIX-shell launcher is no longer required. The promised review of all script-coverable rules is correctly recorded as **owed**, not silently expanded into PF implementation scope.

Two departures remain: the approved commit predicate disappears, and the owner-reason acceptance path contradicts existing user policy.

For the recorded mistakes and correct launches:

- **P1:** I independently reproduced **44 briefs: 31 refusals, 13 passes**, using the supplied replay helper’s text predicates in memory. All nine historical in-tree instructions are refused: `px8-spec-1`, `so2-dev-fix9`, `so2-cr-3` through `so2-cr-8`, and `so2-qa-1`. The other **22 refusals** are deliberate migration cost: corrected external-root instructions, evidence-only TMPDIR mentions and continuation briefs. They are not 22 additional historical temporary-root errors.
- **P2:** Missing estimates and stale/non-OK machine readings would refuse the documented Sol quota mistakes. It also deliberately refuses the historical user-authorized Sol plan launch while its machine reading remained stale (`launch-plan-px8-1.sh:3`). That is now consistent with the newly approved machine-only rule, not a reason to restore a bypass.
- **P3:** Stored-byte equality addresses the unstored-brief mistake; explicit model matching addresses copy/edit model divergence. The wrong-commit mistake is not checked as written. Actual brief-input binding remains conditional on resolving finding 2.
- **P4:** An ended CR10 with no mark would prevent the following QA launch in principle. The supplied evidence does not establish an executable run-specific proof for that history. As written, P4 can also reject correct post-cutover launches because of old rows or refusal rows, or admit a launch after a mere `fail` mark.

The five historical launchers lack the new required argument contract and would need migration regardless of their substantive fit commentary. Their comments must not be treated as absent fit reasoning.

## Facts verified and limits

I read the intent record and revision 4, decision rows, all three earlier reviews, the revision delta, all **44 supplied briefs**, all **five launchers**, both C1 fact outputs and helper, the user’s quota proposal, the relevant PX8 process/decisions and complete revision-4 spec, and the named current code/scripts/template.

I verified that current seat-run holds cwd, model metadata, argv, child environment, input stream and ledger access. It does **not currently** hold an expected commit, buffered brief-input identity, per-run containment stamp/brief association, stored containment evidence or the new marks. Those require explicit new interfaces or owned state.

I performed read-only inspection and an in-memory static replay only. I made no file or Git writes, ran no anjir command, seat or test suite, and used no network.

I could not verify historical filesystem boundaries, inherited profiles, live quota, run-to-stamp associations, historical containment results, actual `--machine` output/VPS availability, or runtime/post-PX8 integration. No complete historical ledger replay is supplied here.

blocking: the approved commit check, authoritative brief handoff, containment evidence and acceptance lifecycle, historical cutover, quota-basis semantics, and PX8 evaluation ordering remain unresolved.