# ANJIR Pi — Product Requirements

Revision: 2 · Updated: 2026-10-13 · Status: **product direction approved; delivery contracts pending D0 review**.

Owns problem, users, capabilities, boundaries and success measures. [DISCUSSION](DISCUSSION.md) preserves the conversation; [DECISIONS](DECISIONS.md) records authority. This revision supersedes the initial product scope in [ff6b057 PRD](archive/ff6b057/PRD.md), without claiming implementation.

## Product principle

ANJIR is an autonomous delivery system with **one user-facing PM interface**. The PM orchestrates work and decisions; workers execute assignments; the system owns authoritative identity, state and governance; the user retains final authority at explicit gates. The user is not a courier, worker scheduler or process reminder.

A persistent logical PM may compact, restart or replace its conversation. Its responsibilities and approved work must survive context loss. ANJIR Pi uses Pi as its initial host and Pi/Claude Code as its supported worker harness scope. ANJIR CC is a behavioral reference, not a Python runtime requirement or a port blueprint.

## Required workflow

```text
Requirement collection
→ worker spec author → independent spec review → revision loop until blockers clear
→ worker plan author → independent plan review → revision loop until blockers clear
→ dry run → implementation → QA and all required tests → repair/retest as needed
→ PM documentation and release preparation → explicit user release gate(s)
→ authorized PR/merge/tag actions → next eligible task in approved scope
```

Dry-run discoveries may invalidate plan/spec and require renewed review. Verified CC sequence first-pass → code review → QA is the D0 recommended baseline (D-026); any Pi divergence requires explicit rationale/review and must not weaken QA/reviewer independence. Release action granularity is OPEN, not assumed to be one unlimited approval.

## Requirements

| ID | Required outcome |
|---|---|
| R-01 | User interacts through one logical PM; no manual transfer between worker sessions is necessary. |
| R-02 | PM can orchestrate the complete workflow above, with correlated assignments, artifacts and evidence. |
| R-03 | Review blockers return to the responsible author; progression requires the relevant revision to satisfy its gates. |
| R-04 | Continue autonomously within approved scope; use bounded failure/retry/stall policies and explicit exception gates rather than indefinite loops. |
| R-05 | User approval is explicit, action/scope/revision-bound and auditable; questions, summaries and prior unrelated approvals confer no authority. |
| R-06 | Pi workers are native; Claude Code workers are optional; no Codex or Python ANJIR runtime is required. |
| R-07 | Actor/source, Seat, Room, Occupancy, runtime, model, task and run are distinct referents. Persona belongs to Actor; authority/contract belongs to Seat context. Headless team-Seat work records real assigned Actor plus execution/source provenance; it does not fabricate persistent Actors solely from a run identity (D-026). |
| R-08 | Project-scoped Seat contexts operate independently. Same Actor may hold occupancies across projects; routing, profiles, handover, obligations, verdicts and state do not leak. |
| R-09 | Independence is enforced for the relevant work/artifact revision; changing Seat/session/harness does not automatically qualify an author as an independent reviewer. |
| R-10 | Authoritative whoami resolves current execution context and responsibilities after context loss; ambiguous/unbound execution cannot exercise authority. |
| R-11 | Wrap produces a durable file artifact combining authoritative state references/snapshot and evidence-linked narrative, manually or before continuity transitions. |
| R-12 | Compact/reset/handover preserve obligations and allow autonomous continuation without closing the user interface every time; explicit stop and user gates are respected. |
| R-13 | Identity bindings, workflow, blockers, approvals and pending actions survive process restart. Pi owns transcript/context; ANJIR owns operational truth. |
| R-14 | Public installation is easy and portable, with safe migrations, version checks, external user-data storage and optional CC capability detection. |
| R-15 | Host-independent application operations have structured API contracts usable by extension, tests and future HTTP/CLI clients. |
| R-16 | Principals, authorization, scoped writes and durable observable events support future live interfaces without a domain rewrite. |
| R-17 | Future UI/virtual office represents real Actor/Seat/Room/Occupancy/work/obligation state, not inferred prose; occupied is distinct from executing, waiting or disconnected. |
| R-18 | Use shipped and planned CC capabilities/invariants as requirement sources; measure comparable outcomes and operational cost rather than copying historical slice order. |
| R-19 | Later controlled concurrency and safe self-extension preserve identity, authority, isolation, activation and rollback contracts. |

## First usable product

One bounded task through the **complete PM workflow**, with a demonstrated blocker/revision loop, QA failure/fix loop and approval-gated release preparation. Real remote release actions are optional in the isolated trial; a gate demonstration must not fabricate a PR/merge/tag. A separate continuity gate proves restart/refresh and continuation to another approved task.

One coordinator → worker → result remains a necessary runtime integration proof, not the first usable ANJIR product. Early trials may use few sequential workers and small tasks; they must not erase the identity/gate model.

## Quality and measurement

- Small one-package implementation with enforced ownership boundaries from day zero.
- Conservative error reporting: runtime settled ≠ work accepted; no fabricated success.
- Persisted operational state without duplicating the complete Pi transcript into a second ledger.
- No secrets in prompts, wrap artifacts, logs or published files.
- Installability is a foundation constraint even before public publication.
- Comparable CC fixture pinned before testing; capture actual model/provider/thinking/loadout, interventions, elapsed time, outcomes, observed usage and dependencies. Distinguish metadata-calculated price from billed cost. No percentage benefit or superior wrap quality claimed without evidence.

## Non-goals for preparation and first build

No wholesale Python port, Pi fork, generic policy DSL, Codex adapter, provider marketplace, new TUI, immediate web frontend, full event sourcing, distributed scheduler, multi-machine service or Pi Durable dependency. No production-repo changes, automatic real release, publication or global configuration changes in initial probes. CC remains usable and independently installed.

## Open product questions

See [DECISIONS D-023](DECISIONS.md#d-023--open-design-questions). D-026 refines the older list: per-Seat-kind single/pool direction and Room behavioral semantics are inherited, while exact occupancy mechanics/Room representation remain OPEN. Remaining choices include release granularity, independence predicates, scope representation, supported OS matrix and public package identity; the proposed [D0-09 bundle](design/D0-09-review-bundle.md) separates F0 prerequisites from later gates. Do not silently resolve them in implementation.
