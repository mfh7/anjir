# PF design note review (Sol) round 7

Review boundary: the four launch-mistake classes approved in the recorded 16:54–16:57 exchange, under an **honest-mistake model**, not deliberate evasion. I reviewed revision 7 against the original user quotations, decision rows, process requirements, current code, supplied historical evidence, and PX8 revision 4.

Revision 7 closes both round-6 minor findings and improves P4 substantially. **One blocking gap remains: P4 describes an abandoned-run classification without identifying the evidence that distinguishes it from legitimate active completion.**

## Findings

1. **Blocking — P4 still lacks an observable active-versus-abandoned classification and a fully compatible recovery predicate.**

   **Component/location:** containment lifecycle, `docs/intent/pf.md:112–119`.

   **Evidence:**
   - Revision 7 correctly makes ordinary completion depend on PX8’s process-tree completion and `ended_at`.
   - It exempts running rows but blocks rows that remain active “because its runner died or completion recording failed.” These are different causes of the same ledger state. The note does not identify what `seat-run` reads to distinguish them.
   - PX8 uses one persistent runner shared across projects and concurrent runs (`devrun-facts/px8/2026-10-17-anjir-px8-design.md:30,72`). A live runner and absent `ended_at` can mean:
     - a legitimately running seat;
     - leader exit with descendants still being drained;
     - process emptiness followed by marker drain;
     - failed completion recording.
   - Those legitimate completion intervals are explicitly required by PX8 §8 (`:167–173`). Neither leader absence nor a live runner resolves which state applies.
   - The new close operation refuses unless the runner is dead (`docs/intent/pf.md:116`). Consequently, the stated recovery cannot close a completion-recording failure while that shared runner remains alive. The note expressly accepts blocking when liveness is **undecidable**, but does not settle this different, potentially decidable case.
   - Finally, `(leader_pid, leader_started_at)` identifies the leader’s process lifetime; it does not by itself establish that no descendant survives. PX8’s actual completion proof also uses Mac group/profile membership or disappearance of the VPS PID namespace (`devrun-facts/px8/2026-10-17-anjir-px8-design.md:167–171`). The recovery wording must not be implemented as another leader-only absence test.

   A spec author still has to invent either an active-run status source, a timeout, an abandonment inference, or a restriction on recovery. Those alternatives produce materially different launch permissions.

   **What must be true after the fix:** identify the authoritative evidence read at preflight for genuinely active, completing, abandoned, and uncertain rows. Define recovery for failed completion recording while the shared runner remains alive—or explicitly record that this case intentionally remains blocked and what supported operation can change it. Closing must require PX8-equivalent whole-run emptiness evidence, not merely leader absence, and must not manufacture enforcement or self-test evidence. Any additional operational restriction is a PM decision, not something the spec author or reviewer should supply.

## Round-6 findings 1–3

| Round-6 finding | Revision-7 disposition |
|---|---|
| **1 — completion and abandonment recovery** | **Partially closed; still blocking.** Ordinary completion now correctly follows PX8; a close command exists; uncertainty explicitly fails closed. Finding 1 above covers the remaining classification and recovery gap. |
| **2 — undefined pre-PX8 TMPDIR assignment** | **Closed.** P1 explicitly validates rather than assigns, refuses unset/empty/relative/unwritable roots, and changes the permitted sentence to “TMPDIR of your environment” (`docs/intent/pf.md:99–102`). |
| **3 — overstated historical P2/P3 replay limitation** | **Closed.** The application record now acknowledges inspectable HEAD guards and fit comments while correctly distinguishing them from unavailable full runtime replay (`docs/intent/pf.md:131–132`). |

## Scope and correspondence to the user’s intent

The note **stays within the approved four launch checks**:

- It places enforcement inside anjir at the launch action point, independent of the PM’s harness.
- It retains tool-owned brief handoff, refusal recording and no PF override.
- It does not silently implement the broader review of all script-coverable rules. That remains explicitly owed.
- The later 16:55–16:57 approval supports the move inside `seat-run`; the earlier external-script architecture need not be restored.
- The 16:05 approval remains order/scope approval, not authorization to launch, install or merge.

P4’s close operation is supporting lifecycle work for the containment check, not inherently scope expansion. Its contract nevertheless needs the clarification above.

Before PX8, PF deliberately **does not mechanically prevent the skipped-containment mistake**. Manual rule 53 remains responsible. That limitation is disclosed and recorded as a PM dependency choice.

## Would P1–P4 refuse the recorded mistakes?

### P1 — temporary root and brief language

I independently applied revision 7’s literal text predicates to all **44 supplied briefs**:

- **31 refused; 13 passed.**
- All **nine historical in-tree instruction files** refused: `px8-spec-1`, `so2-dev-fix9`, `so2-cr-3` through `so2-cr-8`, and `so2-qa-1`.
- The remaining **22 refusals** are restricted-format migration costs, not additional in-tree errors.

Correct instructions also refuse: corrected external-root assignments, evidence-only TMPDIR references, and continuation phrases. Examples include `px8-spec-2`, `so2-dev-fix9b`, `so2-cr-9`, and `so2-dev-fix10b`. This is consistent with the stated D5 restriction.

The environment check now also refuses otherwise harmless read-only launches whose inherited TMPDIR is unset, relative or unusable. That is a clearly stated restricted-input policy.

Coverage remains bounded: temporary-root instructions written without the listed tokens can pass. The note discloses that limitation.

### P2 — quota fit

The documented Sol launches without estimates and with stale machine readings would refuse. A fresh reading at exhausted quota would fail the numeric fit predicate.

The historical user-authorized Sol plan launch would also refuse while the machine reading remained stale (`devrun-facts/launch-plan-px8-1.sh:3`). This is a deliberate consequence of the later machine-only policy, not evidence that the historical launch was unauthorized.

All five supplied launchers require migration to numeric estimates and basis arguments. All five already contain fit reasoning; that commentary must not be described as absent estimation.

The actual machine interface remains an explicit prerequisite. Its confirmation must settle required nonempty window coverage, account identity, compatible units, and unavailable or malformed output before specification.

### P3 — brief and commit

Stored-byte equality addresses the unstored-brief class; actual-cwd HEAD comparison addresses the wrong-copy commit class. Tool-owned stdin/prompt construction addresses ordinary wrong-redirection and independently copied prompt-path mistakes.

The historical launchers already contain valid HEAD, hash and stored-copy safeguards—for example, `devrun-facts/launch-plan-px8-1.sh:7–11`. These are correct safeguards, not mistakes newly discovered by PF.

P3 does not establish that reviewed artifacts remain unchanged in a dirty copy. Process §2.12’s reviewed-artifact hash obligations remain separate.

### P4 — containment between runs

A **post-activation analogue** of ended CR10 without `containment=pass` would refuse the following QA launch. Actual historical rows are exempt and must not be described as retrospectively refused.

Run-ID selection avoids PX8’s slice-window query accidentally including a later parallel run. Legitimate active runs remain exempt in principle. Finding 1 prevents an unambiguous assessment of stale active rows and their recovery.

## Does each check use values seat-run holds or reads itself?

| Check | Authoritative inputs | Assessment |
|---|---|---|
| **P1** | Final child environment, checked brief bytes, filesystem/git inspection | Observable; pre-PX8 behavior is now explicit. |
| **P2** | Explicit model/estimate/basis, ledger history, directly invoked machine quota output, child account environment | Feasible, subject to the held machine contract. Estimate quality remains PM judgment. |
| **P3** | Explicit expected HEAD, actual cwd HEAD, brief bytes and stored files | Observable; no caller-shell syntax inspection is needed. |
| **P4** | Project/slice ledger, activation boundary, PX8 completion and enforcement evidence | Ended-row checks are feasible. The active-versus-abandoned distinction lacks its authoritative evidence source. |

The note appropriately owns the new inputs rather than assuming current code already has them. Current `run_seat` holds cwd, argv, model metadata, environment and ledger access; it does not already implement PF’s new arguments or containment states.

## PX8 order and specification readiness

The placement is workable:

- Before PX8: current recorder, after final child environment/argv construction and before spawn.
- After PX8: runner, after run-area allocation and final environment construction, before sandboxed spawn.
- PF owns its additional brief-token check and the named-run containment selector. PX8’s “No scan of other brief paths” does not implement P1.
- PF’s handoff rules must replace independent caller prompt/stdin construction when carried into PX8.

The `capacity.sh --machine` prerequisite is accurately labeled **unconfirmed**, and the note explicitly holds specification for the user’s report. No available evidence closes that prerequisite.

Apart from finding 1 and that declared hold, the main choices are sufficiently definite for specification. I would not ask the spec author to choose P4’s remaining lifecycle semantics.

## Facts verified and limits

I inspected the intent record, PF decision rows, all six earlier reviews, the revision-7 delta, the named process sections, recorder/ledger code, containment/capacity/gate scripts, brief template, quota proposal, C1 evidence, all five launchers, relevant PX8 process/decision evidence, and the complete supplied PX8 revision-4 specification. I independently replayed the P1 text predicates over all 44 brief files.

I made no intentional file or Git writes, used no network, and ran no anjir command, seat or test suite.

I could not verify live quota, the future machine schema or VPS credential availability, historical inherited profiles or filesystem boundaries, historical containment outcomes, a complete historical ledger replay, or runtime PF/PX8 integration. The supplied material establishes design and historical-text facts, not implemented behavior.

blocking: P4 still needs an authoritative active-versus-abandoned classification and a recovery predicate compatible with PX8’s shared runner and whole-process-tree completion.