# ANJIR — Task Register

> Status: **planning** · Updated: 2026-10-12
>
> Owns **task IDs, deliverable names, current status, dependencies, and pointers**. It does **not** explain implementation details; those live in [PLANNING](PLANNING.md) and [PRP](PRP.md). Only immediate actions go in [TODO](TODO.md).

**Status vocabulary:** `READY` (can start), `BLOCKED` (dependency/decision), `ACTIVE`, `REVIEW`, `DONE`, `DEFERRED`. No task is DONE without evidence link.

| ID | Stage | Deliverable (not method) | Status | Depends on | Contract / execution pointer | Evidence |
|---|---|---|---|---|---|---|
| **D0-01** | D0 | Installed Pi capability inventory | READY | — | [PLANNING](PLANNING.md#how-to-decide-extension-vs-embedded-sdk), [PRP](PRP.md) | — |
| **D0-02** | D0 | F0 boundary/ownership design note | BLOCKED | D0-01 | [PLANNING](PLANNING.md#proposed-ownership-seams-validate-during-d0), [PRP](PRP.md) | — |
| **D0-03** | D0 | CC baseline fixture and comparison definition | READY | — | [PLANNING](PLANNING.md#baseline-and-measurement-strategy), [PRD](PRD.md#success-criteria-and-measurement) | — |
| **D0-04** | D0 | D0 design review and decision record | BLOCKED | D0-02, D0-03 | [DECISIONS](DECISIONS.md), [PRP](PRP.md) | — |
| **F0-01** | F0 | Minimal TypeScript package and architecture boundary tests | BLOCKED | D0-04 | [SPEC F0](SPEC.md#f0-foundation-contract) | — |
| **F0-02** | F0 | Task lifecycle + fake runtime contract tests | BLOCKED | F0-01 | [SPEC F0](SPEC.md#f0-foundation-contract) | — |
| **F0-03** | F0 | F0 acceptance report | BLOCKED | F0-02 | [SPEC F0](SPEC.md#f0-foundation-contract) | — |
| **M0-01** | M0 | One Pi delegation path | BLOCKED | F0-03 | [SPEC M0](SPEC.md#m0-minimal-delegation-contract) | — |
| **M0-02** | M0 | Fault-path and boundary tests | BLOCKED | M0-01 | [SPEC M0](SPEC.md#m0-minimal-delegation-contract) | — |
| **M0-03** | M0 | Baseline comparison + go/no-go record | BLOCKED | M0-02, D0-03 | [ROADMAP](ROADMAP.md#go-or-no-go-after-each-stage), [SPEC M0](SPEC.md#m0-minimal-delegation-contract) | — |
| **M1+** | Future | Verification, governance, recovery, coordination, self-extension slices | DEFERRED | M0-03 | [ROADMAP](ROADMAP.md#sequence-and-checkpoints) | — |

## Register update rule

Change one row when its owner starts/stops work. Put actual proofs under a path chosen during D0 (for example `docs/evidence/`); paste a pointer in **Evidence**, not raw logs. Accepted architecture/approach changes go to [DECISIONS](DECISIONS.md) first. A blocker must reference a concrete unmet dependency, not an ambiguous “waiting.”