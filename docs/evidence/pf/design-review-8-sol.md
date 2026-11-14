# PF design note review (Sol) round 8

Review boundary: the four launch-mistake classes approved in the recorded 16:54–16:57 exchange, under an **honest-mistake model**, not deliberate evasion. I reviewed revision 8 against the original intent record, PF decisions, process requirements, current code, historical evidence, earlier reviews, and supplied PX8 revision 4.

**Revision 8 closes round-7 finding 1. No blocking design finding remains.** The separate, explicitly declared `capacity.sh --machine` prerequisite remains unverified and continues to hold specification authoring.

## Findings

1. **Minor — the reference to “PX8’s own runner recovery” overstates the supplied recovery contract.**

   **Location:** `docs/intent/pf.md:117–118`, P4 accepted limit.

   **Evidence:** Supplied PX8 revision 4 explicitly leaves seat rows active after runner death (`devrun-facts/px8/2026-10-17-anjir-px8-design.md:80`) and when process emptiness cannot be established (`:169`). Its explicit restart recovery concerns registered **PM** rows (`:268`); it does not establish a general operation that closes abandoned seat rows or repairs failed completion recording.

   This is **not blocking** because PF’s launch predicate no longer depends on successful recovery. Revision 8 expressly permits subsequent launches while such a row remains open indefinitely.

   **What must be true after clarification:** describe recovery as an external operational responsibility whose successful mechanism is not established by this evidence. The PF spec must not invent a close command, infer completion from leader absence, manufacture containment evidence, or promise automatic recovery. The accepted indefinite exemption must remain explicit.

## Round-7 finding 1: closed

Revision 8 removes the distinction that previously required unavailable evidence:

- `ended_at` present: the row is finished and requires `containment=pass`.
- `ended_at` absent: the row is exempt from P4, regardless of whether it is running, completing, draining, abandoned, or affected by failed completion recording.
- PF performs no active-versus-abandoned classification and introduces no close operation.
- A row that never receives PX8 completion remains outside P4’s checked set indefinitely.

That is one implementable reading of `docs/intent/pf.md:112–118`, supported by the revision-8 decision at `docs/decisions.md:366`. It removes both the speculative liveness inference and the incompatible recovery predicate.

**The finding is closed by an explicit accepted limitation, not by detecting or recovering abandoned runs.** Consequently, “running” here is a recorded-state category, not proof of a live process. A spec author must preserve that distinction.

PX8’s separate containment query can still return exit 2 for a selected active row. PF permitting another launch does not mean that the PX8 task gate passes.

## Scope and user intent

The note stays within the four approved launch checks:

- Enforcement sits inside anjir at the action point shared by PM harnesses.
- Checked brief/model/environment values are tied to the launched command rather than launcher comments.
- PF refusals stop spawning, are recorded, and have no override.
- The broader review of every script-coverable rule remains explicitly **owed**, rather than being silently added to PF.
- The earlier 16:05 approval is correctly retained as order/scope approval, not launch, installation, or merge authorization.
- The later 16:55–16:57 approval supports integration inside `seat-run`; the abandoned external-launcher architecture need not return.

The goal is necessarily bounded by the disclosed coverage: unrecognized temporary-file prose, pre-PX8 containment sequencing, and rows never recorded as ended are not mechanically stopped by these checks. The note does not justify claiming universal prevention of PM mistakes.

## P1–P4 against historical mistakes and correct launches

| Check | Mistakes it would refuse | Correct launches or instructions it also refuses |
|---|---|---|
| **P1 temporary root** | In-tree final TMPDIR; the nine supplied briefs with affirmative in-tree temporary-root instructions; listed continuation phrases. | Correct external-root assignments, evidence-only keyword references, legitimate continuation briefs, and launches with unset, empty, relative, or unusable TMPDIR. |
| **P2 quota fit** | Missing numeric estimate/basis; stale, future, or non-OK readings; an estimate exceeding any limiting window’s permitted balance. | The historically user-authorized Sol plan launch while machine data remained stale. Existing fit commentary alone also does not satisfy the new argument contract. |
| **P3 brief and commit** | Unstored or differing brief bytes; actual-cwd HEAD differing from the supplied prefix; conflicting harness model or independent positional prompt. | Otherwise valid launches using the old caller-owned prompt/stdin contract require migration. Matching stored bytes and HEAD does not replace reviewed-artifact hash guards. |
| **P4 containment** | After activation, any finished executed row of the same project/slice lacking `containment=pass` blocks the next launch. | Correctly contained finished runs still block until the computed check is recorded. Legitimate active parallel runs do not block. Abandoned open rows also do not block, by the accepted limitation. |

### Verified P1 replay

I independently applied revision 8’s exact text predicates in memory to all **44 supplied briefs**:

- **31 refused; 13 passed.**
- All **nine original in-tree instruction files** refused: `px8-spec-1`, `so2-dev-fix9`, `so2-cr-3` through `so2-cr-8`, and `so2-qa-1`.
- The other **22 refusals** are restricted-format migration costs, not additional in-tree errors.

Examples of correct text rejected include the external-root instruction in `px8-spec-2.md:6`, evidence-only references in `so2-cr-9.md:5`, and the continuation wording in `so2-dev-fix10b.md:3`. This matches the disclosed D5 policy.

All five launchers contain fit reasoning and existing HEAD/stored-brief safeguards. They must not be described as lacking those safeguards merely because they lack PF’s new arguments.

For P4, a **post-activation analogue** of ended CR10 without a pass would block the following QA launch. Actual 2026-10-18 rows are exempt; historical containment outcomes cannot be claimed as replayed.

## Inputs actually available to seat-run

- **P1:** final child environment, checked brief bytes, filesystem inspection, and git discovery. No caller-shell parsing is needed.
- **P2:** explicit model/estimate/basis, ledger history, and a directly invoked quota reader using the child’s account environment. Estimate realism remains PM judgment.
- **P3:** explicit expected HEAD, actual cwd HEAD, brief bytes, stored files, and final harness argv.
- **P4:** project/slice ledger selection, activation boundary, PX8 `ended_at`, and computed named-run containment evidence. Revision 8 no longer requires an unobservable reason for an open row.

Current `run_seat` already holds cwd, argv, model metadata, environment, and ledger access. The new arguments, refusal representation, containment marks, and producer are proposed implementation work—not existing behavior.

The machine prerequisite must settle nonempty required-window coverage, account identity, compatible units, expired resets, and malformed/unavailable output before specification. The supplied human-output proposal does not establish that contract.

## PX8 order and interpretation

The integration order is workable:

1. Before PX8, evaluate inside the current recorder after final environment/argv construction and before spawn.
2. After PX8, evaluate in the runner after run-area allocation and final environment construction, before sandboxed spawn.
3. Carry estimate, basis, and HEAD into that authoritative runner evaluation.
4. Retain PF’s brief-token policy; PX8’s “No scan of other brief paths” does not implement P1.
5. PF owns adding the named-run containment selector. It must check the actual named row, not inherit stamp-query zero-match success.
6. PF’s tool-owned brief handoff replaces independent caller prompt/stdin construction.
7. P4 activates only after PX8; the manual process remains responsible beforehand.

Apart from the minor recovery overclaim, the operative choices have a sufficiently definite reading for specification. The actual machine interface remains an explicit prerequisite, not a detail the spec author may invent.

## Facts verified and limits

I inspected the intent record, PF decision rows, all seven earlier reviews, revision-8 delta, named process sections, recorder/ledger code, containment/capacity/gate scripts, brief template, quota proposal, C1 evidence, all five launchers, relevant historical brief instructions, PX8 rules 1–53 and decision evidence, and the complete supplied PX8 revision-4 specification. I independently replayed P1 over all 44 supplied brief files.

I wrote no files, made no Git writes, used no network, and ran no anjir command, seat, or test suite.

I could not verify live quota, actual future machine output or VPS credentials, historical inherited profiles and filesystem boundaries, historical containment outcomes, a complete ledger replay, successful abandoned-seat recovery, or runtime PF/PX8 integration.

**Design review passes; the separately stated machine-output prerequisite remains outstanding.**

OK