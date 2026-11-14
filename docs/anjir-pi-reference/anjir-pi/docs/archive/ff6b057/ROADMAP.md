# ANJIR — Roadmap

> Project: ANJIR (Pi-native experiment) · Status: **design / not implemented** · Updated: 2026-10-12
>
> This file owns **milestone order, dependencies, and exit decisions only**. For the product's purpose and scope, see [PRD](PRD.md). For work status, see [TASKS](TASKS.md).

## Sequence and checkpoints

| Stage | Outcome checkpoint | Dependency | Exit evidence / gate | Detailed contract |
|---|---|---|---|---|
| **D0 — Design** | Smallest native-Pi architecture selected with explicit module ownership | None | Reviewed design note; documented SDK evidence and unresolved risks | [PLANNING](PLANNING.md), [PRP](PRP.md) |
| **F0 — Foundation** | Module boundaries and test harness exist before features grow | D0 approved | All foundation acceptance checks pass, including dependency-rule tests | [SPEC F0](SPEC.md#f0-foundation-contract) |
| **M0 — Delegation** | One coordinator delegates one job to one worker and receives structured outcome | F0 | End-to-end demonstration + recorded CC baseline comparison | [SPEC M0](SPEC.md#m0-minimal-delegation-contract) |
| **M1 — Verification** | Independent review may accept or reject one completed job | M0 | Demonstrated non-self-review and negative case | [PRD](PRD.md), future SPEC revision |
| **M2 — Governance** | Blocking review and selected decision gates become enforceable | M1 | Attempted bypass is rejected by code, not merely prompt | [PRD](PRD.md), future SPEC revision |
| **M3 — Recovery** | Interrupted job can be reconciled without silently duplicating side effects | M2 | Process-crash/restart drills with evidence | Future SPEC revision |
| **M4 — Coordination** | Multiple agents/jobs coordinated without violating prior gates | M3 | Controlled concurrent workflow and failure drills | Future SPEC revision |
| **M5 — Self-extension** | ANJIR can propose and validate a Pi extension safely | M4 | Controlled activation and rollback demonstration | Future SPEC revision |

Stages M1–M5 are **directional roadmap**, not approved delivery scope or a commitment to this order regardless of evidence. Reassess after each milestone; no dates or LOC savings are promised.

## Go or no-go after each stage

- **Go:** Evidence meets that stage's acceptance contract; reviewer signs off; no unexplained regression in the existing baseline.
- **Adapt:** SDK limitations or unexpected integration cost require a narrower approach, recorded in [DECISIONS](DECISIONS.md).
- **Stop:** The native approach repeatedly adds more overhead or weakens reliability without measurable benefit. ANJIR CC remains the usable baseline.

## Navigation / authoritative owners

[PRD](PRD.md) = **why + what** · [PLANNING](PLANNING.md) = **how** · [SPEC](SPEC.md) = **verifiable contracts** · [PRP](PRP.md) = **agent execution packet** · [TASKS](TASKS.md) = **work registry/status** · [TODO](TODO.md) = **current action queue** · [HANDOFF](HANDOFF.md) = **State / Next / Context** · [DECISIONS](DECISIONS.md) = **accepted/proposed choices and rationale**. The anti-duplication policy is authoritative in [DECISIONS D-000](DECISIONS.md#d-000-document-ownership).