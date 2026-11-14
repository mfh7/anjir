# D0-05 — Workflow, persistence, and effect-recovery investigation (partial)

Updated: 2026-10-13 · Status: **REVIEW / source-derived contract proposal; no state schema or transition system selected**. No ANJIR implementation or mutation was performed.

## Authority and sources inspected

- Product/acceptance: `anjir-pi/docs/PRD.md` R-01…R-19, First usable product; `SPEC.md` F-03/F-04, W-01…W-07 and A-04; `DECISIONS.md` D-012, D-015, D-020, D-021, D-023, D-025.
- Workflow precedent: root `docs/process.md` (review independence, revisions, gates, test/review sequence); `anjir-pi/docs/evidence/d0/D0-02-domain-inventory.md` (identity/authority gaps) and D0-04 (event/idempotency/transaction questions).
- Pi runtime evidence: D0-01 offline fake-provider probes. A resolved prompt can be consumed without a model call; provider error can resolve prompt; abort can yield late success-looking assistant output; disposal can suppress terminal lifecycle notifications. These observations constrain result normalization but do not define ANJIR workflow state.

## Minimum durable workflow facts (candidate, not a schema)

Operational state belongs to ANJIR and must survive host/session replacement; Pi remains transcript owner (D-015, R-13). At minimum, durable facts need to identify:

- approved task scope and its revision/source;
- each assignment and execution attempt separately, including assigned authority context, runtime/model/loadout provenance and start/pre-start/terminal outcome;
- versioned spec/plan/code/review/QA artifacts and evidence references;
- findings, requirement anchors, disposition, author revision, reviewer re-review and outstanding blockers;
- dry-run discoveries and invalidated downstream approvals;
- explicit user gates bound to action + target revision/scope, principal proof, decision and timestamp;
- pending effectful actions and reconciliation state, retry/stall budget and stop state;
- event sequence/correlation sufficient to reconcile duplicates and late results after restart.

Store references/digests and bounded operational summaries rather than duplicating the entire Pi transcript. Never treat narrative, a settled runtime, prompt resolution, a worker claim, or a test exit code alone as accepted workflow output.

## Proposed legal-flow constraints for D0-08

1. A task can enter work only inside an approved scope. Assignment/run creation records intent before adapter invocation, so a throw-before-start is a distinguishable failed/pre-start attempt rather than a missing run.
2. Spec authoring → independent review → revision/re-review; plan authoring → independent review → revision/re-review; dry run; implementation; required review and QA; docs/release preparation. The exact first-pass/code-review placement and independence dimensions remain OPEN under D-023.
3. A blocking finding blocks only the relevant artifact revision and all dependent downstream transitions. Repair creates a new revision; it does not rewrite the old verdict. Re-review is tied to that revision and policy.
4. Dry-run findings that contradict the approved spec/plan invalidate the affected approval and route to the responsible author; they cannot be waived by PM prose.
5. QA failure creates an owned repair loop with exact command/output evidence; only a passing rerun for the current code revision clears it. No acceptance by worker self-report.
6. Release preparation is distinct from release action. No PR/merge/tag side effect without the required authenticated, scoped, revision-bound approval. A changed target invalidates approval. Granularity (bundle vs individual actions) remains OPEN.
7. Next-task selection is autonomous only within a persisted approved backlog envelope. An unapproved new scope is a user gate; explicit stop/pending approval prevents continuation.
8. Retry/replacement/stall policies are finite, classified and durable. Idempotent state commands may be retried under their contract; external effects require reconciliation/idempotency support before repeat. Late/duplicate results append evidence but cannot regress or contradict a terminal accepted outcome.

These are contract constraints inferred from approved requirements, not a chosen detailed transition table. No states are marked PASS.

## Transaction and event ownership questions

D0-04 found the CC event ledger lacks a defined versioned envelope/retention/resync contract. For Pi, D-020 calls for one embedded scheduler/write-authority owner. D0-08 must decide which state transition + event writes are atomic, how event IDs/correlation and expected revisions prevent lost updates, and how host restart claims pending work without two dispatchers. External worker launch cannot be made atomic with SQLite; record a durable intent, invoke through an idempotency/reconciliation strategy, then record observed effect. Crash windows before/after launch and before/after result persistence need explicit recovery tests.

Review independence is not merely different seat names. Root CC `docs/process.md` uses phase/model rules and documented exceptions; this is prior-art evidence, not automatic Pi policy. D0-08 must select independence dimensions (actor/source/runtime/model/session/revision), applicable workflow stages and any override authority.

## Transition and recovery supplement

[Gap dispositions and test map](D0-dispositions-and-test-map.md) adds an action/prerequisite/durable-change/refusal transition sketch, proposed finite budgets, independence/code-review and release-action options, approved backlog envelope, scheduler ownership and durable effect-intent reconciliation. No detailed state schema or policy is selected; budgets are recommendations requiring review, not observed performance. Every related SPEC acceptance check is mapped to a future test/owner/gate.

## Required contract tests / unresolved

Fake-port tests should cover legal and illegal transitions; pre-start throw; handled/no-op prompt; runtime settle with provider error; cancellation with late terminal-looking output; missing/duplicate/out-of-order result; stale assignment; crash at each effect boundary; blocker/revision/re-review; dry-run invalidation; QA failure/repair/retest; expired/stale approval; no downstream dispatch under block/stop/gate; budget exhaustion; next-task scope boundary; event/state transaction and reopen. Test results remain **PENDING** until implementation and artifacts exist.

Open: exact transition/state model, transaction boundary, event/revision contract, bounded retry values, timeout/stall definitions, replacement and reconciliation semantics, independence policy, authenticated user mechanism, release gate granularity, approved backlog representation. Do not begin F0 implementation on this partial evidence.
