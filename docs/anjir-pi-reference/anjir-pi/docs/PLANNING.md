# ANJIR Pi — Technical planning

Revision: 2 · Updated: 2026-10-13 · Status: **architecture direction approved; D0 mechanisms unverified**.

Owns approach and component ownership. Requirements: [PRD](PRD.md); authority: [DECISIONS](DECISIONS.md); pass/fail: [SPEC](SPEC.md). No package or production implementation is initialized by these documents.

## Repository / product shape

`anjir/anjir-pi/` is self-contained, one TypeScript package, independently buildable/releasable from CC. Product docs live here; originals are [archived](archive/ff6b057/README.md), not a second current source. No monorepo framework now. Root product selector README and old-branch doc links can be updated in a separately reviewed integration change; preparation does not alter the baseline.

Proposed ownership paths (create only when needed):

```text
src/domain/                 identity, occupancy, task/gate invariants
src/application/            orchestration, continuity, queries/commands
src/ports/                  runtime, persistence, artifacts, event delivery
src/contracts/              public operation DTO/schema and event envelopes
src/adapters/pi/            SDK execution, lifecycle and context hooks
src/adapters/claude-code/   optional headless execution
src/adapters/persistence/   SQLite transactions/migrations
src/adapters/http/          future HTTP transport
src/extension/              Pi tool/command/status registration
resources/                  built-in Seat contracts/templates
```

## Stack and distribution direction

| Component | Direction / limitation |
|---|---|
| Language/build | TypeScript strict, `tsc`; do not bundle host Pi packages. |
| Runtime | Node compatible with Pi (Pi documented minimum 22.19+); 1.2.0 is initial tested host target, not proof of all-version compatibility. |
| Package tooling | npm and lockfile; one package, no speculative build framework. |
| Tests | Vitest, unit/contract/architecture/integration and fault injection. |
| Tool schemas | Host TypeBox; exact DTO/schema sharing convention selected in D0. |
| State | SQLite; driver remains OPEN pending clean-install/platform probe. No native compile requirement imposed without evidence. |
| Artifacts | Markdown/JSON files outside installation, with references/revisions in state. |
| Product | Installable Pi package with thin extension entrypoint. npm identity/versioning/tag conventions OPEN. |
| Workers | Pi SDK plus optional Claude Code subprocess; no Python ANJIR or Codex dependency. |

Pi supplies its SDK/AI/agent-core/TUI/TypeBox packages. Declare imported host packages as peer dependencies per Pi package guidance (`"*"`), not runtime copies. Add capability checks and a tested compatibility matrix. Package publication uses an allowlist. Git-root installation must not assume subdirectory discovery; npm publication from this directory is the primary proposed public path. Installation examples are illustrative until a package exists.

User data uses product-specific external data/config locations, not repo or package source; Pi must not silently reuse CC state/config. D-026 inherits final defaults/config.db/project-file ownership and precedence; exact Pi namespace/platform mapping and install realization remain reviewed/tested choices. Credentials remain with Pi/CC. Setup detects optional CC executable/version/auth and reports missing capability without disabling Pi-only operation. Public clean-install, migration, backup, uninstall data preservation, license/dependency review and repository-history privacy audit are required.

## API-ready core / dependency direction

```text
Pi extension / PM                     future web/office client
       |                               HTTP + event stream
       +-------------------+-------------------+
                           v
                  Application operations
                           v
                 Domain + narrow ports
                           v
            Pi / CC / SQLite / artifact adapters
```

Domain/application must not import Pi APIs, HTTP framework, transcript formats, provider credentials or UI context. Public contracts have structured requests/outcomes/errors; adapters call the same operations/policy rather than implement alternate workflow logic. Client does not read DB/transcript or import runtime internals. Query projections are distinct from authoritative command transitions. API-first is not exposing every internal function.

Begin embedded in Pi. An optional loopback HTTP adapter may follow; a later local service host is possible if web availability must outlive Pi. State is host-independent from day zero. The host owning scheduler/authoritative writes must be explicit; do not run two orchestrators against the same project accidentally. Initial event transport preference is HTTP+SSE; WebSocket/full event sourcing are not requirements.

## Domain / occupancy

Actor = who/character, model-bound under newer user direction; expertise belongs to Seat/contract. Approved Rooms behavior is interaction culture, not a workflow stage/runtime/message container; representation/provisioning remain OPEN. Occupancy binds real Actor/source to project-scoped Seat/work and runtime/model provenance. Task/run differ; same Actor can hold several project contexts subject to independence. Headless team work records a real assigned Actor, not a fabricated identity per run. Room participation is not a session name. D-026/[D0 synthesis](design/D0-native-pi-foundation.md) qualify the earlier source assumptions.

Resolve a caller once at the edge into a scoped execution context. Commands carry that context; whoami reports binding, Seat contract version, project/Room/work, runtime/model, obligations/blockers and next eligible action. Missing/ambiguous bindings allow diagnostics but no authority-bearing action. Per-Seat-kind single/pool direction is approved; exact same-project cardinality/handover mechanics remain OPEN, with no accidental global uniqueness constraint. Runtime/model changes need history, not overwrite of earlier provenance; successor/rebinding semantics selected in D0.

## Workflow / authority

PM reasons about next actions; deterministic operations enforce prerequisites, artifacts/revisions, author/reviewer independence, open blockers and approvals. Review findings/dispositions are structured; return to author, not PM silently rewriting worker-owned artifacts. Dry-run/QA faults may reopen earlier stages. Bounded retries, replacement and stall escalation must be explicit. Next task must be within approved scope. Questions/prose do not grant authority.

Principals distinguish user, agent/occupancy and observer. Terminal/localhost/token is not automatically authenticated user. Approval is an audited, scoped, revision-bound user action; stale approval fails. Exact release gate granularity and pairing/authentication mechanisms are D0 decisions. Web and Pi operations enforce the same policies.

## Persistence / events

Persist identity bindings, tasks/stages, assignments/runs, artifact revisions, verdicts/blockers, approvals, pending actions and checkpoint references. Write relevant events consistently with state transactions. Events need IDs/sequence, schema version, scope/entity, timestamp, source/occupancy and correlation/causation. Client snapshots expose a cursor; replay after that cursor supports reconnection and duplicates. Retention/resync policy is OPEN. This is not a full event-sourcing commitment.

Pi owns transcript/context. ANJIR state does not roll back when Pi branches/resumes an older transcript. Effectful retries require idempotency/reconciliation policy; never infer exactly-once side effects from duplicate-result suppression.

## Wrap / continuity

Wrap creates a durable artifact with deterministic state snapshot/references plus evidence-linked narrative from active history/artifacts. Identity, gates and approvals are re-resolved from live authoritative state, never established by summary prose. Preserve raw-source pointers and coverage; omitted/abandoned branches must not become current decisions. For very long histories use incremental/hierarchical capture after feasibility/cost probe; reserve budget proactively, not only at overflow. Secrets must be redacted.

```text
manual wrap / proactive refresh / pre-compact
→ establish checkpoint boundary
→ snapshot identity/work/obligations + narrative
→ validate and save
→ compact OR replace session OR transfer occupancy
→ re-resolve whoami/Seat contract
→ reconcile later events/results
→ schedule next eligible action (unless stopped or awaiting approval)
```

Compact changes context, not Actor/Seat authority. Reset may replace runtime session without closing process/UI. Handover changes responsibility/occupancy and transfers obligations, not a rename. Binding-ID/successor details are OPEN. Use Pi `session_before_compact`, successful/failed compaction notifications, session-start and prompt/context hooks. SDK/command contexts differ: do not call command-only session replacement from lifecycle handlers and risk deadlock. After replacement rebind listeners and use fresh context. Pi handoff example requiring editor submit is not autonomous continuation.

Checkpoint during active workers must reconcile events after its boundary. Timeout must stop or explicitly quarantine work; a Promise race alone is insufficient. Cleanup is idempotent; old/stale executions lose transferred authority. Explicit user stop must not trigger auto-resume. Periodic checkpoints are needed because crashes cannot reliably run an end hook.

## Runtime outcomes / isolation

Subscribe before start; map settled/aborted/final assistant stopReason, tool isError/exit and required output contract conservatively. `agent_end` can precede retry; prompt accepted/handled or process exit 0 is not task success. Define pre-start failure, length/truncation, recovered errors, unknown and late/duplicate results in D0.

Disposable fixtures/worktrees protect baseline cleanliness, not OS confinement. Probe real path traversal/symlink, shell, Git, network and credential access boundaries. Tool hints/prompts/cwd are not sandboxing. Initial probes do not commit/push/merge or mutate global configuration. Governed execution requires mechanical enforcement plus documented containment scope; unsupported guarantees must be labeled rather than hidden.

## Benchmark / roadmap lessons

Pin CC `c2251a4` for behavior tests and inspect remote evidence at `ec86176` for newer research. Replay same bounded fixture with fixed acceptance, independently clean trees, actual model/provider/thinking/loadout/context, elapsed time/interventions and observed usage. Cost metadata is not invoice. Test wrap recall/continuation explicitly, not assumed better than native compaction. CC FA/FH/R1/P1/P2 future requirements inform foundation, not its old slice order. Measure review rounds/cost/stalls to avoid autonomous loops without progress.
