# PF design note review (Sol) round 6

Review boundary: the four launch-mistake classes approved in the recorded 16:54–16:57 exchange, under an **honest-mistake model**, not deliberate evasion. I checked revision 6 against the user’s words, PF decision rows, process, current code, historical briefs and launchers, and the supplied PX8 revision-4 specification.

**Revision 6 closes the attribution and stdin problems. The remaining blocker is P4’s completion and recovery contract: a dead child PID does not establish PX8 completion, and the specified query cannot clear an abandoned active row.**

## Findings

1. **Blocking — P4’s dead-child predicate conflicts with PX8 completion and still has no executable abandonment recovery.**

   **Component/location:** containment lifecycle, `docs/intent/pf.md:110–119`.

   **Evidence:**
   - PF now calls a row finished when `ended_at` exists **or its stored child PID is no longer alive** (`:111–113`).
   - PX8 intentionally distinguishes leader exit from completion of the process tree. After leader exit, descendants may continue during the completion bound; inability to prove emptiness leaves the row active (`devrun-facts/px8/2026-10-17-anjir-px8-design.md:167–173`).
   - PX8 runner death also leaves rows active (`:80`), and its query returns exit 2 for an active selected row (`:230`). PF adds a run-ID selector, but does not specify changing that completion rule.
   - Consequently, a normal parallel launch during the interval between leader exit and authoritative completion can be refused as though the previous run were abandoned. For an actually abandoned row, PF demands `pass`, while its producer keeps receiving an active-row error. “The pm resolves the run” supplies no operation or evidence rule that makes this possible.
   - A bare PID also does not identify a process lifetime. PID reuse can make an abandoned row appear running and therefore exempt. PX8 already stores `leader_started_at` for identity checks (`:218`); PF’s new PID column does not state that it uses this identity.

   This is not a request to weaken PX8 or allow a manual pass. The note currently permits materially different implementations: trust leader death, require process-tree completion, block indefinitely, or invent a recovery operation.

   **What must be true after the fix:** define one authoritative live/completed/abandoned lifecycle compatible with PX8’s process-tree guarantee, including process-lifetime identity and uncertain liveness. State the supported recovery and evidence path for runner death or failed completion recording. If some failures intentionally make the slice permanently unlaunchable without a further product decision, the PM must state and resolve that consequence rather than promise an unspecified successful recheck. A spec author must not invent an override or fabricate completion.

2. **Minor — the pre-PX8 temporary-root policy still promises assignment without defining it.**

   **Component/location:** evaluation point and P1, `docs/intent/pf.md:79–83,98–100`.

   **Evidence:** the permitted sentence says that temporary files use “the TMPDIR that seat-run sets.” Current `run_seat` copies the caller environment and does not assign TMPDIR (`anjirlib/core/seat_recorder.py:156–159`). PF specifies validating the final environment, but does not say whether its pre-PX8 implementation assigns a root or requires a caller-supplied one. PX8 does explicitly assign its run area (`devrun-facts/px8/2026-10-17-anjir-px8-design.md:276`).

   **What must be true after the fix:** state the pre-PX8 behavior for unset, empty, relative or unusable TMPDIR, and align the template sentence with whether seat-run assigns or merely validates it. This does not require another allocation subsystem; a clearly stated restricted input policy is sufficient.

3. **Minor — the application record overstates why P3 cannot be assessed historically.**

   **Component/location:** application record, `docs/intent/pf.md:121–126`.

   **Evidence:** historical seat-run arguments lack the new fields, so a complete automatic P2/P3 replay is unavailable. However, all five supplied launchers contain explicit expected-HEAD tests and stored-brief comparisons—for example, `devrun-facts/launch-plan-px8-1.sh:7–11` and `launch-pr-px8-1.sh:7–10`.

   Those commands do not establish that the historical files actually matched, but they do establish that the launchers already attempted the P3 safeguards. Likewise, every launcher records fit reasoning, although not the new numeric contract.

   **What must be true after the fix:** distinguish unavailable historical outcomes from inspectable historical safeguards. Preserve the valid statement that full runtime replay is unavailable; do not imply that the launchers contained no head expectation or estimate.

## Round-5 findings 1–5

| Round-5 finding | Revision-6 disposition |
|---|---|
| **1 — unsound pre-PX8 attribution and permitted-TMPDIR false failures** | **Closed by changing the dependency boundary.** P4 no longer derives passes from the old scanner or overlap-based ownership. The PM explicitly records activation only after PX8, while retaining the manual process beforehand (`docs/decisions.md:364`). This closes the defective automatic acceptance rule, not the old scanner’s limitations. |
| **2 — abandoned/open rows bypass P4** | **Partially closed, still blocking.** Dead-child detection expresses the intended obligation, but does not establish process-tree completion or a recoverable PX8 result. Finding 1 above. |
| **3 — nonexistent run-ID query and incompatible result meanings** | **Closed for interface ownership and result interpretation.** PF explicitly owns adding the selector; pass/fail/error now derives from enforcement and self-test, never reports or owners. The selector must require the named run to exist and belong to the selected project/slice; zero-match success from PX8’s stamp query must not carry over. Abandoned-row handling remains the separate lifecycle blocker. |
| **4 — unobservable stdin condition and undefined opencode boundary** | **Closed.** Seat-run owns child stdin regardless of its inherited descriptor. Claude receives checked bytes; Pi/Codex receive `/dev/null`. The PM explicitly restricts support to Claude, Pi and Codex and refuses opencode. Codex’s `-m` spelling is covered. |
| **5 — missing pre-spec application record** | **Closed as a record-presence requirement, with finding 3’s accuracy qualification.** Counts and migration classification are supplied; unavailable P2/P3 history and exempt P4 history are acknowledged rather than fabricated. This is not a complete ledger replay. |

## Scope and correspondence to the user’s intent

The note **stays within the approved four launch checks**. In-product placement, action-point refusal, cross-harness operation and no PF override match the recorded 16:54–16:57 solution. It does not silently implement the broader review of every script-coverable rule; that remains explicitly owed.

The PM’s P4 deferral is now a recorded dependency choice, not an attribution exception disguised as a computed pass. Its consequence must remain explicit: **before PX8, PF does not mechanically stop the skipped-containment mistake.** The manual process remains responsible during that interval.

The supported-harness restriction is clearly labeled a PM choice, not a quotation or new user decision. I have not treated opencode support as an additional PF requirement.

## Would P1–P4 refuse the recorded mistakes?

### P1 — temporary root and brief language

I independently applied revision 6’s literal text predicates to all **44 supplied briefs**:

- **31 refuse; 13 pass.**
- All **nine historical in-tree instruction files** refuse: `px8-spec-1`, `so2-dev-fix9`, `so2-cr-3` through `so2-cr-8`, and `so2-qa-1`.
- The other **22 refusals** are migration restrictions, not additional in-tree mistakes.

Correct historical instructions also refuse: external-root assignments in corrected spec/developer briefs, evidence-only TMPDIR mentions in CR9/CR10, and continuation phrases such as “still holds except where.” These costs are disclosed and consistent with D5.

The nearest-existing-parent check addresses nonexistent in-tree directories. The prose scanner remains deliberately bounded: differently worded temporary-root instructions without its listed tokens are not detected.

### P2 — quota fit

The documented missing-estimate and stale-reading Sol launches would refuse. A fresh reading at exhausted quota would also fail the fit formula.

The historical user-authorized Sol plan launch would refuse while its machine reading remained stale (`devrun-facts/launch-plan-px8-1.sh:3`). That is consistent with the later machine-only design; it is not evidence that the historical launch lacked authorization.

All five launchers require migration to numeric estimates and basis arguments. Their fit commentary must not be counted as absent estimation.

**The real machine interface remains an explicit prerequisite, not verified evidence.** Before specification, confirmation must settle required nonempty window coverage, account identity, compatible units and unavailable/malformed output. Current `scripts/capacity.sh` does not implement the proposed interface.

### P3 — brief and commit

Stored-byte equality addresses the unstored-brief class; actual-cwd HEAD comparison addresses the wrong-copy commit class. Tool-owned handoff removes the ordinary wrong-stdin/wrong-prompt-path duplication.

Existing launcher HEAD, hash and `cmp` guards are correct safeguards, not mistakes. Reviewed-artifact hashes under process §2.12 remain separate obligations; matching a stored brief and HEAD does not establish reviewed-input integrity.

### P4 — containment between runs

A **post-activation analogue** of ended CR10 without a containment pass would refuse the following QA launch. Actual historical rows are exempt and must not be reported as retrospectively refused.

Pre-PX8 skipped checks remain manual. After PX8, run-ID selection removes the old parallel slice-window selection problem. The remaining false refusal and abandonment cases are finding 1.

## Inputs actually available at the check point

| Check | Available or explicitly read inputs | Qualification |
|---|---|---|
| **P1** | Final child environment, brief bytes, filesystem/git lookup | All observable. Pre-PX8 missing-root behavior needs clarification. |
| **P2** | Explicit model/estimate/basis, ledger rows, directly invoked machine quota output, child account environment | Feasible, subject to the held machine/account contract. Estimate realism remains PM judgment. |
| **P3** | Explicit head expectation, actual cwd HEAD, brief bytes and stored files | Observable; no caller-shell syntax is required. |
| **P4** | Project/slice ledger, activation boundary, run identity and PX8 enforcement evidence | Available in principle. A PID alone does not supply authoritative completion or recovery evidence. |

The authoritative placement is workable: current recorder before spawn; after PX8, runner after allocation and final environment construction. Estimate, basis and head must reach that runner, and PF’s brief/model handoff rules must replace—not merely coexist with—independent caller prompt construction.

PX8’s “No scan of other brief paths” does not implement P1; PF still owns its explicitly bounded text check.

## Facts verified and limits

I inspected the intent and revision-6 delta, PF decision rows, all five earlier reviews, the named process sections, recorder and ledger code, containment/capacity/gate scripts, template, supplied quota proposal, C1 evidence, five launchers, relevant historical brief text, and the complete supplied PX8 revision-4 specification. I independently replayed the P1 text predicates over all 44 brief files in memory.

I wrote no files, made no Git writes, used no network, and ran no anjir command, seat or test suite.

I could not verify live quota, the actual future machine schema, historical inherited profiles or filesystem boundaries, historical containment outcomes, process ownership, a complete ledger replay, or runtime PF/PX8 integration. The supplied evidence establishes design and historical text facts, not implemented behavior.

blocking: P4 still lacks a completion and abandonment-recovery contract compatible with PX8; a dead child PID neither proves process-tree completion nor makes an active ledger row checkable.