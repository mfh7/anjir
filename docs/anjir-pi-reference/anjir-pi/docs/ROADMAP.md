# ANJIR Pi — Capability roadmap

Revision: 2 · Updated: 2026-10-13 · Status: **preparation / no product implementation**.

Owns milestone sequence and exit gates. [TASKS](TASKS.md) owns work status; [PRD](PRD.md) owns requirements. This replaces the initial D0/F0/M0/M1–M5 sequencing where governance and persistence came too late for the clarified product. Historical CC codes are not renamed or reused as release claims.

| Gate | Outcome | Depends on | Exit evidence |
|---|---|---|---|
| G0 — D0 design | Reviewable architecture/API/identity/continuity/safety/install plan and fixture selected | Preparation capture | D0 report resolves or explicitly blocks OPEN questions; user/design review accepts decisions and bounded F0 packet |
| G1 — F0 foundation | One package, boundaries, identity/occupancy, persisted state, contracts, fake workflow/gates/continuity tests | G0 | SPEC F/I/A/S contracts pass at applicable fake scope; no unknown labeled PASS; public-install constraints addressed |
| G2 — Runtime proof | PM→Pi worker correlated lifecycle; optional CC adapter proved separately | G1 | Real isolated run, cancellation/fault/loadout/identity evidence; CC unavailable remains explicit, not invented PASS |
| G3 — First ANJIR workflow | One bounded task through requirements/spec/review/plan/review/dry-run/code/QA/docs and user release gate | G2 | Blocker/revision and QA failure/fix loops; no self-approval; next action enforced; actual acceptance artifacts; matched CC evaluation |
| G4 — Continuity and installability | Wrap/compact/reset/restart and next approved task without manual submit; clean install and recovery | G3 (basic persistence/continuity already G1) | Active-worker/late-event/stop/gate/stale-checkpoint/branch drills; identity/obligations recovered; clean machine installation and migrations |
| G5 — API/UI / virtual office | Governed loopback API + live projections; frontend when approved | G4 (contracts/events already G1) | Authentication/authorization, snapshot/cursor/reconnect, true occupancy/work status; host availability documented |
| G6 — Scale / controlled self-extension | Concurrency/conflict policy and safe extension activation/rollback when justified | Prior contracts | Containment, authority, recovery, independent-review and rollback failure drills |

Public publication is a separate approval/release gate, not automatic at G4. SQLite/identity/gates/API contracts begin at G1, not deferred until G4/G5. Full crash semantics are hardened progressively. Read-only probe scope may be narrowed if verified containment is unavailable, but cannot qualify as governed write-capable operation.

## Go / adapt / stop

- Go when recorded evidence meets applicable SPEC and a reviewer accepts the result.
- Adapt when runtime/install/security findings contradict design; record supersession before code changes.
- Stop/escalate on stalled loops, unverifiable authority, unsafe containment or worsening overhead without benefit. CC remains baseline.

No deadlines, LOC savings or percentage efficiency claims. Later UI/service/concurrency scope is directional, not authorization to build now.
