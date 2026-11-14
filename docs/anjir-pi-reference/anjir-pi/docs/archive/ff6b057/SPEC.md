# ANJIR — Specification / Acceptance Contracts

> Status: **F0/M0 draft for design review** · Updated: 2026-10-12
>
> Owns **observable pass/fail contracts**, not implementation instructions. For rationale see [PRD](PRD.md); for implementation approach see [PLANNING](PLANNING.md). M1–M5 criteria will be specified at their own gates, not invented early.

## Terms / outcome semantics

- **Task:** ANJIR's bounded delegated unit of work, addressed by stable `task_id`.
- **Worker session:** Pi session used to perform a task; its identity is not the task ID.
- **Result:** Machine-readable task ID, terminal/observed status, worker reference where available, result summary, error classification if any, and evidence pointers where available.
- **Evidence:** Paths, test reports, or event references; a model assertion alone is not proof a file/test changed or passed.
- **Done (M0):** Delegation lifecycle finished and reported. It does **not** mean code review passed or changes are approved.

## F0 — Foundation contract

| AC | Verifiable outcome | Verification |
|---|---|---|
| **F0-01** | One package has documented responsibility/module ownership; no feature implementation outside owner modules. | Review ownership table + inspect imports |
| **F0-02** | Domain/application layers have no runtime import of Pi SDK, extension APIs, or provider credentials. | Automated dependency-boundary negative fixture/test |
| **F0-03** | Task identity is not session or role identity; task state has explicit legal transitions (`created → running → completed/failed/unknown` initially). Invalid transitions rejected. | Pure unit tests (including negative transitions) |
| **F0-04** | A fake runtime implements a narrow worker-execution port defined without Pi imports; the future real adapter must use that port. | Deterministic fake-port tests |
| **F0-05** | Lifecycle events carry task ID, event type, timestamp/ordering information, and relevant status; event/report correlation works. | In-memory event capture tests |
| **F0-06** | Task-state owner, transcript owner, and restart limitations are documented. No claim of durable recovery in F0. | Design review + restart semantics note |
| **F0-07** | Unit/architecture tests run from a documented command and return nonzero on failure. | Recorded local command + output |
| **F0-08** | No unrelated production ANJIR file changed, and no credentials committed. | `git diff` / secret-pattern inspection of test repo |
| **F0-09** | M0 extension/worker API feasibility has evidence from the installed Pi SDK; any unverified integration point is flagged. | Source/API references + small targeted probe |

Pass F0 only when **all** checks pass; a checklist with unknown tests is **PENDING**, not PASS.

## M0 — Minimal delegation contract

| AC | Verifiable outcome | Verification |
|---|---|---|
| **M0-01** | User/coordinator can submit one bounded task to a distinct worker session. | Real Pi smoke run with both session refs |
| **M0-02** | Worker receives the task without relying on a manual copy/paste between clients. | Event/command trace |
| **M0-03** | One worker completion produces one correlated result with the same task ID and terminal state. | Event log + result assertion |
| **M0-04** | Explicit worker failure, rejected tool call, and interrupted/unknown completion are not reported as `completed`. | Fault-injection/negative tests |
| **M0-05** | Coordinator can surface worker output and pointers to observable evidence; it does not silently approve or merge. | End-to-end inspection |
| **M0-06** | No automated commits, pushes, or merges during the isolated trial. | Clean repo/remote audit |
| **M0-07** | At least one matched ANJIR CC baseline run is recorded with result, model/provider, intervention count, and elapsed time. Token/cost values are recorded only if observed. | Side-by-side evaluation record |
| **M0-08** | Failure paths leave neither a fabricated success nor an uncorrelated terminal result. | Repeatable state/event assertions |

## Data contract (minimal, conceptual)

```text
TaskRequest { task_id, instruction, work_scope }
TaskResult  { task_id, status, summary?, worker_session_ref?,
              evidence_refs?, error_class? }
Event       { task_id, kind, timestamp_or_sequence, detail? }
```

For M0, `unknown` means completion could not be established and **must not** be reported as success. Exact TypeScript shapes, schema validation tool, and Pi SDK event mapping are selected at D0. A result status MUST NOT infer task acceptance from agent text. External cancellation/retry and restart durability are out of scope until separately specified.

## Boundary failure tests

1. A fake Pi runtime throws before start: no `completed` state.
2. Worker emits error after starting: result is failure with correlated `task_id`.
3. Late/duplicate runtime notification: no second contradictory terminal result.
4. Domain imports an SDK module: architecture test fails.
5. Task/result session IDs are mixed up: contract test fails.
6. Worker writes outside its allowed fixture: the test must not silently pass (fail, contain, or state enforced isolation is unavailable).

## Evidence rules

Record actual command, environment/tool versions, exit code, artifact path, and observed result. Label **PASS / FAIL / PENDING / NOT APPLICABLE** distinctly. A proposed test is not evidence of a passing test. Spec changes after acceptance require documented review before coding proceeds.