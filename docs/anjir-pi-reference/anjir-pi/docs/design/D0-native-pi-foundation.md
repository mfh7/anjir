# D0 — Native Pi foundation design

Revision: 1 + M-1/M-2 source clarifications (2026-10-14) · Status: **D0-08 REVIEW / proposed synthesis**. Authored under the authorized preparation scope, not an approved implementation spec, product acceptance PASS, or F0 start signal. [D0-09 review bundle](D0-09-review-bundle.md) separates inherited decisions, choices needing review, and deferred execution gates.

**Subsequent user disposition (2026-10-14):** [D-029](../DECISIONS.md) accepts Q1–Q7 recommended contracts and Q8–Q10 deferrals, and permits implementation-spec/plan authoring/review only. Earlier proposed/pending labels in this reviewed design are historical where superseded by that exact selection; no exact SQL/field schema or production acceptance inferred. User requires the [model/task allocation proposal](F0-spec-plan-task-allocation.md) before worker launches; F0 coding/dependencies remain unauthorized.

## 1. In plain words

ANJIR should let the user work with one project manager rather than ferrying prompts between agents. That manager assigns spec, plan, implementation and review work; the system remembers which revision is being discussed, which findings block it, who may decide, and what can happen next. It continues ordinary approved work without repeated user check-ins, but does not invent permission for a new scope, deletion, security-sensitive action or release.

Pi owns conversations and model execution. ANJIR owns operational truth: project-scoped identities and responsibilities, work assignments, evidence, approvals and pending actions. A summary or an old conversation branch cannot overwrite those facts. A worker finishing is not the same as its work passing review.

The first proposed implementation is deliberately narrower than that usable product. It establishes these contracts against deterministic fake workers, local SQLite and disposable artifacts. It demonstrates the complete workflow and recovery failures without calling a provider, launching a real worker, exposing a server or making a release. Real Pi execution, containment, authenticated user approval, clean installation and comparative evaluation remain separately owned gates. This prevents fake tests from being presented as evidence that autonomous delivery is already safe or working.

## 2. Authority, intent and exclusions

### 2.1 Source order

1. Explicit user instructions and approved product direction in [DECISIONS](../DECISIONS.md), [PRD](../PRD.md), [DISCUSSION](../DISCUSSION.md).
2. Verified current CC intent/behavior in [primary-source reconciliation](../evidence/d0/CC-PRIMARY-VERIFICATION.md), including mini-only SO/Rooms sources. Later scoped decisions supersede older general wording only within their recorded scope.
3. Proposed acceptance [SPEC](../SPEC.md), bounded assignment [PRP](../PRP.md), component direction [PLANNING](../PLANNING.md).
4. D0 observations and recommendations. A recommendation, PM consultation, source inspection or fake probe is not user approval of its implementation.

This design integrates all seven inventories: [runtime](../evidence/d0/D0-01-pi-runtime-inventory.md), [domain](../evidence/d0/D0-02-domain-inventory.md), [fixture](../evidence/d0/D0-03-fixture-and-measurement.md), [API/events](../evidence/d0/D0-04-api-event-inventory.md), [workflow](../evidence/d0/D0-05-workflow-persistence.md), [continuity](../evidence/d0/D0-06-continuity.md), [install/security](../evidence/d0/D0-07-install-security.md). Earlier absence/OPEN claims are qualified by D-026; [dispositions](../evidence/d0/D0-dispositions-and-test-map.md) retain investigation history.

### 2.2 Goals and anti-goals

Goals: preserve independent project contexts; real Actor attribution; revision-bound review and authority; durable state/effect recovery; structured host-independent operations; bounded automatic continuation; installable one-package ownership. First usable product is still the **real full workflow**, not a delegation demo or the fake F0.

Anti-goals: accepting reassurance as success; invented approval from acknowledgement; author self-review disguised by another Seat/session; automatic deletion by age; dropping a late worker result during compact; copying private transcripts into a public package; settling intentionally OPEN Room/occupancy semantics for schema convenience.

Not in F0: provider calls, production authentication, real SDK/CC worker adapter, OS sandbox implementation, network server, real release executor, comparative benchmark, config CRUD/import, full Room provisioning, production same-project pool scheduling, distributed scheduler, Codex adapter, Python coordinator, new UI, generic policy DSL or full event sourcing. No dependency installation/scaffold exists under this document's authoring authorization. Approval of F0 would still require a reviewed implementation spec/plan before coding.

## 3. Readiness, pins and evidence boundary

| Source/environment | Observation | Limit |
|---|---|---|
| Pinned CC investigation/fixture candidate | `c2251a40f6bb352189f4544b713933ab107e2afe` | Earlier suite result belongs to this ref, not the later pulled HEAD |
| Current VPS master/origin | `ec86176cb54db7d63407fc8debc9cd5103340779`, authorized 28-commit fast-forward | No CC suite rerun claimed; initial user analysis and Pi files preserved |
| Mini SO / Rooms — historical investigation pins | `eda4e866edf0de77f5831cc4695ae3a896ae2730` / `c2f66cb3438fab9d6328a03925c9e4b37b379aa2` | Original eight-file hashes/read coverage remain historical; not merged implementation |
| 2026-10-14 review-time SO | Dispatch pin `e89d3c6` → reviewer export/current observed `211febf8dee940cce0ee23bb8642d17921aced71`; intervening slice exception `338536a` predates `e89d3c6` | Docs-only movement; inheritance re-checked/unaffected within the source-delta coverage below; not a product retest |
| Host | Linux aarch64, Node v24.21.0, Pi 1.2.0, SQLite 3.53.4 | One development host, not supported-platform or clean-install acceptance |
| CC executable | Claude Code 2.1.296 discovered | Auth/entitlement/subprocess outcome untested |
| Development skills | User-authorized personal Superpowers v7.0.0, commit `bb92a77741419a4ab5f06e711a283343f1ada0c3`; reload reported | PREP-02 development readiness only, not actual worker skill delivery/public dependency; CC 6.4.2 unchanged |

**M-1 source reconciliation, 2026-10-14:** SO chronology is historical `eda4e866` → `338536a` → `e89d3c6` → later plan/decision revisions → `211febf`. The 2026-10-14 `338536a` decision is **slice-SO-only** (interactive Pi/file exchange, GLM plan review, no literal dry run), not a Pi-product policy change. Full delta inspection through `211febf` found only decisions, Seat/Occupancy intent additions and SO plan revisions; SO note/spec and production code are unchanged. Design inheritance claims were re-checked against those deltas and are unaffected. [Primary recheck](../evidence/d0/CC-PRIMARY-VERIFICATION.md) records exact refs/coverage; [GLM review](../evidence/d0/CC-PM-D0-GLM-REPORT.md) independently checked inheritance at `211febf` but did not directly inspect historical `338536a`; author inspected that diff. Neither is a complete SO implementation review or execution PASS.

[Local probes](../evidence/d0/LOCAL-PROBES.md) passed scoped rollback, two-connection lock/read, migration rollback, backup/reopen, manual compact success/cancel/empty and output-mode checks. [Provenance](../SOURCES.md) distinguishes physical installed file hashes from a complete upstream/dependency audit; root Pi lock read EACCES was not escalated.

| Pi capability | Observed result | Consequence / pending test |
|---|---|---|
| Session construction/resources | No-token construction and explicit fake resource discovery work | Explicit allowlisted loadout; real adapter R-04 still pending |
| `prompt()` / input handling | Error or handled/no-model input can resolve promise | No completion inference from resolved prompt |
| `agent_end` / retry | End can precede retry; settled is separate | Subscribe before dispatch; correlate terminal result and retry history |
| Abort / disposal | Aborted run can contain late success-looking text; active dispose can hide terminal notifications | Cancellation dominates acceptance; retain observation until reconciliation or record unknown/quarantine |
| Tool results | isError/throw/truncation metadata observed | Validate required output/evidence, promote durable output; handled tool error not automatically final failure |
| Manual compact | Deterministic hook works; empty hook summary also accepted | ANJIR must reject invalid/empty coverage before returning summary |
| Lifecycle context | Command-only methods absent in probe hook context | Transition coordinator needs an allowed command/actionable context; automatic continuation unproven |
| Trust/tool allowlist | Resource restriction only; extension runs with OS permissions | Not containment; real write-capable worker go-live blocked |

## 4. Ownership and dependency architecture (recommended)

One strict TypeScript/npm package under `anjir-pi/`, `tsc`, Vitest and host TypeBox. Proposed ownership follows PLANNING:

```text
Pi extension / later HTTP adapter / test driver
                       |
             validated public contracts
                       |
        application handlers + bounded scheduler
                       |
              domain rules + ports
                       |
       SQLite / artifacts / runtime adapters

composition root wires dependencies; domain/application do not import adapters
```

| Path | Owns | Forbidden dependency/authority |
|---|---|---|
| `src/domain/` | IDs/value objects, binding/work/review/gate invariants | Pi, HTTP, provider keys, filesystem, SQL |
| `src/contracts/` | Versioned DTO/result/error/event schemas | Host contexts, DB rows, transcript classes, credentials |
| `src/ports/` | Runtime, transactional repository, artifacts, clock/IDs, owner lock, wakeup | Concrete adapter types or ambient user identity |
| `src/application/` | Commands/queries, policy checks, workflow/recovery/checkpoint scheduling | SDK/HTTP/SQL calls; alternate authority path |
| `src/adapters/persistence/` | SQLite transaction/migration/query implementation | Model decision making or workflow acceptance |
| `src/adapters/artifacts/` | Validated file ownership/digest/read/write | Arbitrary client paths; reading secret-bearing host files |
| `src/adapters/pi/`, `claude-code/` | Native runtime normalization/loadout/cancel/provenance | User approval, clearing review gates or accepting own work |
| `src/extension/` | Tool/command/status edges and allowed lifecycle contexts | Reimplementing application policy |
| `resources/` | Versioned approved Seat contracts/templates | Hidden executable resources/ambient delegation |

F0 includes a fake runtime adapter for tests, not Pi execution. Composition root supplies ports; production host entrypoints follow RUN-01. Architecture tests inject forbidden imports and verify nonzero failure. Public contracts must not export concrete repository/session types; publication exports and resource/files allowlists exclude evidence/private sessions/tests. Import only needed host packages as peers (host guidance `"*"` plus explicit capability checks); no bundled SDK copies. Exact package/test dependency versions are implementation-spec facts, not invented here.

## 5. Inherited domain rules and bounded F0 representation

### 5.1 Already decided; not a new question list

- Actor/character differs from Seat/contract/expertise, runtime/model, Room and work. Actor is model-bound; several Actors can share a model. Headless **team-Seat work needs real Actor attribution**, not a fresh fake persistent Actor for each run. Record actual source/model/runtime/loadout separately.
- Same Actor may occupy independent contexts in projects A/B. Every route/profile/obligation/handover/verdict/wrap path remains project-scoped. Unidentified/stale caller has diagnostic access only, not write authority.
- Single/pool direction is per Seat kind, not one global uniqueness rule. Exact cardinality/handover window remains deferred; a sequential F0 scheduler is not a domain exclusivity decision.
- Inherit Rooms behavioral rev 4.1: Room changes interaction culture, not identity/permission; work can move without user following it; ambiguous intent and acknowledgement do not grant authority; status/basis/lineage survive handoffs. Reviewer is not author and verdict names a revision. Only an item awaiting unavailable authority waits; unrelated work may continue.
- Inherit final FH defaults/config.db/project-file/precedence/ownership direction and no automatic DB↔Markdown handoff import. Config writes are user-principal operations, not worker tools. Later SO deferral is not withdrawal of that decision.
- Project identity has delegated reviewed SO D9 baseline: tracked project ID, linked-worktree lookup and root-commit fallback, manual distinct ID for fork/template, bounded normalized-origin warning. Pi must not claim clone/fork separation from root hash alone. Production resolver rules are to be specified/tested during adaptation; F0 uses explicit A/B registered fixture IDs.

### 5.2 Proposed minimal records (D0-09 review, not chosen SQL)

| Referent | Minimum identity/data | Guard / limitation |
|---|---|---|
| Actor + Seat definition | Actor ID/model/persona reference; Seat ID/version/expertise/contract reference | Effective configuration comes through Config port; state keeps version/hash references, not authoritative config copies |
| Project/Seat context | Project ID + Seat-context ID + definition reference | Same reusable Seat definition, different scoped contexts; no global Seat-name routing |
| Room reference | Explicit project-scoped opaque context ref + behavioral-contract version | F0 tests distinguish referent/participation refs; do not create default room/provisioning or Room↔conversation cardinality law |
| Occupancy episode | Occupancy ID, Actor, context, runtime/source ref, authority generation, start/end/successor | Append successor/history, no overwritten author; no `(project,seat)` uniqueness constraint in base schema |
| Task/backlog envelope | Task/revision, allowed scope/actions/targets, approval refs, stop state | Task additions/revisions outside envelope need authority; routine PM rulings recorded |
| Assignment/run | Separate assignment/run IDs, stage/input revisions/loadout, immutable provenance, observations/outcome | Run is execution, not occupancy/Actor identity or acceptance |
| Artifact/review/finding | Immutable artifact ID/revision/digest/contributors; review target/reviewer/policy; finding/requirement/disposition | Revision changes invalidate dependent gate applicability; historic verdict remains |
| Approval/effect intent | Gate/action/target digest/principal proof; grant state; durable effect ID/attempt/reconciliation | Fake F0 proof is injected, not production authentication; unknown effects never blindly replayed |
| Checkpoint/events/receipts | Artifact digest/cursor/coverage; epoch/sequence; payload-bound command receipts | Summary does not own state; state+events+intent atomic |

F0 uses an injected read-only configuration catalog and explicitly supplied fixture Room references; it does not bootstrap user config.db, import CC roster or invent membership rights. A/B isolation tests use the same Actor across projects. Missing team Actor rejects fake assignment; exceptions stay explicitly labeled fixtures, not a production `--override` feature. Pool provisioning/permission is not accepted because multiple record rows exist. D0-09 must approve this deferral scope; full I-01/A-06 acceptance waits for real composition/participation.

### 5.3 Authority and independence recommendation

Resolve edge identity into an internal context with principal, project/context/occupancy, binding generation and assigned rights. Every authority-bearing handler revalidates current binding, generation, target scope, assignment and prerequisite in its transaction. Caller-provided IDs choose targets, never establish identity/grants. `whoami` reports current known bindings/contract/hash/work/obligations and separately marks liveness unknown; unknown is not death or authority.

Baseline independence: refuse reviewer whose Actor/source authored or modified the target artifact's revision lineage; merely referencing an upstream spec or reading review inputs is not such authorship. Changing Seat/session/harness cannot erase contributions. Track provenance across replacements. Reading an artifact to review it is not authoring it; reviewing context may contain the artifact but must not share the author's live writable session. Recommend distinct author/reviewer model for required reviews and CC-like distinct first-pass model from developer/code-review/QA; exact model identity equivalence is explicit configuration, not lossy provider-name guessing. No F0 agent-controlled waiver. Authorized exceptions, if ever adopted, name scope/finding/revision and never convert a self-authored judgment into independent evidence.

Full production authentication is pending. F0 has trusted test-only principal injection unavailable in public DTOs, with negative tests for `user=true`, terminal, localhost, text and agent/observer tokens. No production approval handler installed until a reviewed host/user boundary exists. Honest-mistake policy checks do not protect against an OS-equivalent malicious process; no such claim.

## 6. Public operations and persistence contracts (recommended)

### 6.1 Operation inventory

Read operations: resolveWhoami, getProjectState/getWork/getReview, getSnapshot, readEvents. Write operations: recordScopedTask, createAssignment, recordRunObservation/Outcome, submitArtifact, recordReview/dispositionFinding, requestGate/recordUserDecision, recordStop, createCheckpoint, prepareSuccessor, selectEligibleAction. Runtime observations use internal adapter principal bound to their run; they cannot approve work or impersonate user. After occupancy fencing, the current scheduler may authenticate the run observation and append late diagnostic/evidence under that run capability; it cannot make a stale result current or revive the old occupancy. Observation ingestion and artifact acceptance are distinct operations. F0 exposes these through in-process validated handlers only; future transports call the same policy.

Recommended envelope fields: contractVersion `1`, command ID, correlation/causation IDs, explicit target scope, expected aggregate revision for state-changing commands, idempotency key where effectful. Caller authority is separate edge injection, not JSON body. Return discriminated success/error DTOs with safe code/message/retryability/correlation and bounded detail. Codes: invalid_input, unauthenticated, forbidden, stale_binding, revision_conflict, unmet_gate, unavailable_runtime, unknown_effect, resync_required, internal. Raw stack/error/provider-key material is not public. Validate outputs as well as inputs; forbid extra keys and oversized text/collections.

### 6.2 Atomic writes and external effects

Proposed state.db stores bindings, work/reviews/gates, command receipts, ordered events, pending actions and checkpoints. Config is separate ownership; transcript stays Pi-owned. Each mutation:

1. Validate schema and authenticated/scoped caller; begin short `BEGIN IMMEDIATE` transaction.
2. Recheck owner generation, binding/rights and target. For an existing idempotency receipt, verify same operation/scope/principal/payload digest and return replayed receipt after authorization; different payload conflicts. A replay does not redispatch or consume another grant. Evaluate new-command expected revision before mutation.
3. Apply legal transition, increase aggregate revision, append redacted event, record receipt and any pending effect/wakeup intent atomically.
4. Commit; perform external work **outside** DB lock using the durable intent; append observations/outcome in a new transaction.

Concurrent stale requests conflict; duplicate same command returns original receipt, subject to current read/authority policy. Large file reads/model calls never run inside transaction. Define payload canonicalization/limits in implementation spec; keys alone are not deduplication proof.

An intent transitions prepared → dispatching → observed/completed, or failed-before-effect/unknown/reconciliation-needed. Crash before invocation may be resumed only when non-invocation is known; crash after dispatching but before acknowledgment is unknown. Runtime/release adapter must provide stable effect correlation or explicit reconciliation. No exactly-once external effect claim. Receipts deduplicate committed commands, not remote launches.

### 6.3 Events, queries and restore

Event envelope: contract/schema version, ledger epoch, sequence, event ID/time, project/entity/revision, principal/source/occupancy reference, causation/correlation, redacted payload. Snapshot and high-water cursor come from the same read transaction. Cursor is `(epoch,sequence)`; replay strictly after it. Consumer deduplicates by epoch/sequence/event ID, handles gaps with resync, never invents missing transitions. Invalid/future/stale-epoch cursor returns resync-required. Recommend no automatic pruning in F0; growth/backup tracked, retention policy a later explicit lifecycle change.

Restore cannot reuse an old live cursor: establish a new ledger epoch on authorized restore/fork, keep historical provenance and force reconciliation. Ordinary reopen keeps epoch. No restoring over an active scheduler or importing an old wrap to reconstruct permission. Append-only audit/events plus current transactional state is **not** event sourcing.

Projection axes are distinct: Seat occupied/vacant; runtime liveness connected/disconnected/unknown; work idle/executing/waiting/blocked; authority current/stale. Blocked work may still be occupied. No inference from reassuring text or age alone. Readers use repository/query ports, not a second workflow engine or raw transcript/SQL client.

### 6.4 Scheduler owner

D-020 already requires one authoritative owner. Recommend OS/process lock for accidental simultaneous-host exclusion plus durable random owner ID/generation checked in each transaction. PID alone is insufficient; no time-only lock stealing while external effects may continue. Fake lock proves refusal/reopen contracts in F0; real process lock/multi-process race/reload drills belong to RUN-01/CONT-01 before production scheduler availability. Forced takeover is a user/exception gate that reconciles prior in-flight effects, not an ordinary timeout retry. State may be observed by multiple readers; they do not acquire scheduling authority.

## 7. Workflow and gates (recommended baseline)

```text
approved backlog item → spec author → spec review/revision loop
→ plan author → plan review/revision loop → risk-targeted dry run
→ developer task(s) → independent first-pass findings/disposition
→ code review/repair → QA/repair/retest → PM docs/release preparation
→ authenticated action-specific release gate(s) → next eligible approved task
```

Inherited first-pass/code-review/QA sequence is retained as recommendation, not weakened to a generic optional review. First-pass produces findings for PM/code-review disposition, not a binding verdict. Required reviewers/targets are explicit; missing or unresolved required reviewer cannot look complete. PM does not silently author worker-owned spec/plan to bypass findings.

| Transition | Must be true | Durable change / invalidation |
|---|---|---|
| Activate/select task | Approved envelope, current binding, no applicable stop/gate | Task revision/selection event; reject new scope |
| Assign stage/start attempt | Current reviewed input digests, eligible independent Seat/context, owner | Assignment + run + dispatch intent before invocation |
| Submit artifact | Current assignment, digest/schema/evidence valid, source bound | New immutable revision/contributors; stale result cannot become current |
| Review/block | Reviewer eligible; exact target revision; evidence/requirement anchors | Verdict + findings; relevant downstream gates block |
| Repair/re-review | Responsible author; current open findings | New revision; dependent approvals invalidated; same required reviewer rechecks target |
| Dry run contradicts plan/spec | Observation and owning requirement identified | Reopen affected owner/review, no downstream implementation |
| Code/QA fix | Authorized scope; exact failing evidence | Owned fix/retest plus affected review/test invalidation |
| Release prepare | Current required reviews/tests complete | Action manifest with exact targets/digests; no external release |
| User authorize | Authenticated user boundary; explicit action/target | Versioned grant, audit proof; scope changes invalidate applicability |
| Reserve/dispatch effect | Current grant/target, no stop/block, owner | Atomic one-effect reservation+intent; unknown reserves remain unavailable |
| Continue | Within envelope; no applicable stop/gate; no unreconciled blocking effect | Persist next intent; ordinary reversible PM ruling recorded |

Acceptance of a worker artifact requires its output contract plus stage's independent evidence/gates. Required tests refer to exact current code/plan artifacts. A failed tool command can be recovered, but missing/truncated evidence cannot be waved away. Changed artifact after review requires re-review/hash guarding. Verification skips require recorded applicable rule and evidence; no generic "minor fix" exemption. Two blocking rounds on the same logical component across reviewers require PM design review before another patch; rename/reviewer swap does not reset it.

### 7.1 Finite budgets and stop handling

Recommendations: persist per-assignment policy and counters for provider retry, worker replacement, repair rounds, deadlines and progress. Keep provider retry distinct from scheduler retry. F0 tests parameterize limits (including zero and two) to prove exhaustion rather than freezing a production magic number. Production transient retry counts/deadlines need review/evidence before FLOW-01. Default missing policy is **no automatic replacement**, a classified exception, not unbounded retries.

Stall evidence includes heartbeat/tool activity and deadline; idle signal alone is insufficient. On timeout request abort, wait boundedly, record cancelled or unknown, fence/quarantine uncooperative work, retain result observation. No new attempt until prior effect is reconciled or proven safely idempotent. Blocking-review repair is a different loop: apply the inherited two-round design-review escalation, not silent retries or a fixed permission to bypass review.

Explicit stop is durable and checked immediately before dispatch/reserving effects. Ordinary compact cleanup is not user stop; reason-coded cancellation distinguishes host cleanup/assignment cancel/user stop. A stop prevents new work and release; active effects already dispatched may finish and must be recorded, not claimed undone. Resume is an explicitly scoped decision, not compaction success or editor input.

### 7.2 Release scope recommendation

Per-action approval (PR/push/merge/tag where applicable) bound to immutable target is simplest to audit; a bundle is acceptable only if actions/targets/order/invalidation are enumerated. Grant reservation happens transactionally before each effect; failed/unknown invocation does not free an unlimited retry. Reconciliation records outcome; refreshing a stale target requires a new decision. F0 uses a fake executor solely to prove refusal/reservation/unknown-effect behavior; no Git/release command is callable. Production release granularity and authentication remain live-action blockers.

## 8. Runtime port and later host adapters

Fake/native/CC implement one narrow port: start a correlated run with explicit input/loadout and cancellation ownership; observe ordered lifecycle/result; cancel; inspect/reconcile effect identity; idempotent cleanup. Types contain no Pi objects. Proposed observations include requested/started, heartbeat/tool evidence refs, terminal result, retry observations and connection loss. No mandatory ordering assumption on late/duplicate host notifications beyond the adapter's validated normalized contract.

Normalized outcomes: failed-before-start, failed, cancelled, unknown, completed-unvalidated. Artifacts/evidence are separate. Pre-start prompt throw records failed-before-start; handled/no-model input records no execution, not completed. Agent error/length/truncation/missing final evidence cannot produce accepted output. Run-level aborted dominates late assistant stop text. A completed-unvalidated worker still needs artifact validation and required stage gates. Duplicate terminal observation is deduped; contradictory late observation is recorded diagnostically, cannot switch terminal accepted state.

Subscribe before invocation. Keep listener through cancellation settlement and result persistence. Cleanup is bounded/idempotent; disposal is not completion. Non-cooperative SDK activity cannot be forcibly contained by Promise timeout: authority fence blocks ANJIR operations, but OS worker boundary is needed for uncontrolled shell effects. Real tests must prove delayed tool/effect denial and descendant cleanup within declared scope.

Loadout manifest explicitly fixes model/provider/thinking, tools and versions, Seat contract/Actor persona references, resources/skill hashes, permissions/network policy and relevant context inputs. Disable ambient extension/project/skill/MCP discovery for workers; required skill references are loaded explicitly from permitted resources, not presumed inlined. No ANJIR dispatcher tool exposed to workers unless a separately reviewed delegation capability exists; guard nested callable tools too. Promote required full-output files to run-owned artifacts with digest; missing temp output is missing evidence, not empty success.

Optional CC subprocess adapter: verify executable/version/auth/entitlement without exposing credentials; record command/environment allowlist, process/native session IDs and actual model/loadout; parse structured evidence, not human output alone. Missing CC is unavailable capability, not Pi-only failure. No Python ANJIR coordinator dependency and no implicit reuse of the ad hoc SSH consultation relay as production transport.

## 9. Wrap, context transitions and recovery

### 9.1 Wrap artifact

Proposed versioned immutable JSON manifest plus bounded Markdown narrative outside repo/package. Manifest includes ledger epoch/cursor, aggregate revisions, project/task/assignment/occupancy/runtime/branch references; config/contract hashes; active/completed/failed/abandoned runs; gates/stops/obligations/pending effects; validated evidence pointers; source coverage and incomplete/redaction status. Narrative references those facts and preserves question/proposal/decision/disputed status. No full transcript copy, secrets or grant credentials.

Artifact writer uses run/checkpoint-owned paths, rejects traversal/symlink escape, writes exclusive temp file, flushes/closes and atomically publishes within same validated directory; durability/fsync/permissions are platform test requirements, not proved by the existing output-mode probe. Only after file digest exists is ledger checkpoint reference committed. Crash leaves an orphan or no new checkpoint, not a dangling accepted artifact. Orphans are reported for owner-authorized maintenance; no automated GC is introduced. Digest missing/mismatch invalidates checkpoint.

### 9.2 Planned transition

1. Pause new dispatch, record reason and transition intent. Default recommended live policy drains active assignments before destructive replacement/handover; active-result checkpoint replay remains a required future test contract, not an observed PASS or permission to drop work.
2. Read consistent snapshot/cursor and active/pending set. Generate bounded narrative/coverage, publish artifact, commit reference; record later results normally.
3. Validate critical identity/work/gate/stop/effect fields and nonempty summary before hook returns. Invalid summary cancels compact; no fallback summarizer bypass.
4. Compact keeps authority. Session replacement re-resolves runtime/binding/subscriptions; responsibility handover atomically ends old episode/fences generation, starts successor, and records each obligation transfer/retention/exception. Model-bound Actor change is not overwriting an old Actor's model.
5. In allowed fresh context, resolve whoami/contract, compare checkpoint/current epoch/revisions, reconcile events after cursor and in-flight effects, check stop/gates and persist wakeup for next eligible action.

Lifecycle hooks cannot await command-only session APIs. Event/notification handlers persist/coalesce a wakeup; a bounded dispatcher in an allowed actionable context serializes work and rechecks authority/gates immediately before dispatch. Do not recursively prompt from settled notification or require editor-submit. Automatic host-trigger feasibility is pending CONT-01; the in-process fake wakeup test is not that proof. Initial threshold is a measured/configured budget, not inherited CC model percentages or a guessed Pi production value.

### 9.3 Crash and old branch

No end hook guaranteed. On reopen claim owner safely, check schema/config compatibility, read last valid checkpoint/current ledger and reconcile dispatching effects before new attempts. Result after cursor is applied once; absent heartbeat is unknown, not proof of failure. A resumed/forked old Pi branch cannot lower entity revision, resurrect occupancy/grant, clear stop/block or consume the same action again. Stale branch requests get conflict/current-state reconciliation. Critical-fact native-vs-wrap quality comparison remains C-09 authorized measurement, not an assumed advantage.

## 10. Storage, installation and security

### 10.1 Driver/options recommendation

| Option | Benefit | Cost/risk | Disposition |
|---|---|---|---|
| Built-in `node:sqlite` | No added native binding install; scoped rollback/lock/migration/backup observed | Node-version capability, synchronous blocking, platform/durability not proven | Recommend F0 driver on tested Node 24 host behind Persistence port; review exact version/capability, short transactions |
| Native binding | Mature APIs/ecosystem/prebuilds | Rebuild/native compilation/support matrix risk | Alternative if measured capability/performance requires; not installed/tested |
| WASM/JS | Less platform binary coupling | File locking/WAL/durability integration needs proof | Alternative, no comparative PASS |

Keep WAL/foreign keys/versioned transactions explicit in implementation spec; add backup before schema upgrades, rollback/failure fixtures, reject newer schema. No hot restore over running scheduler. Uninstall preserves operational/config/artifact user data. F0 toy migration/backup tests do not establish power-loss durability or every supported OS. If synchronous DB operations block event loop in measured workload, move concrete persistence to a worker-thread port; do not add one speculatively.

### 10.2 Configuration and paths

Inherit defaults + installation config.db + project file separation and precedence; all effective changes carry hash/version. Pi state/config/artifact namespace must be separate from CC so existing `~/.anjir/state.db` is never silently reused/imported. Recommend product-specific external root selected by trusted installation setup; preserve explicit precedence for inherited bootstrap/store override semantics while reviewing exact Pi namespace/platform mapping. An untrusted project file cannot relocate secrets/state or enable a privileged policy through an unrestricted key.

F0 accepts disposable test root/config catalog only. Real bootstrap/config.db setup, marker-owned install/uninstall and approved import/backup/restore require later explicit commands/tests. Credentials remain Pi/CC-owned; not copied into config.db/events/prompts. Persona document format remains open. Public package scoped/unscoped identity, license/version/tag and OS path matrix deferred to distribution/release gates, not fabricated defaults.

### 10.3 Containment gate

Threat model must be declared before review. Inherit honest-mistake scoped writes, worker no-Git/release ownership, recorded override and request-first deletion; do not call the CC scan a malicious-agent sandbox. Recommend whole worker process OS sandbox/container/VM with disposable writable root, read-only baseline, controlled artifact export, bounded descendants, explicit network/auth bridge and no host config/credential mounts. Pi SDK may run natively **inside an isolated worker host**; SDK API choice does not require sharing PM's unconfined OS process.

Tool-only isolation/cwd/trust/worktree is insufficient. Mechanism, provider credentials bridge/performance and platform restrictions remain pending; no installation or escape probe authorized here. Before any governed write-capable worker: path/absolute/parent/symlink, shell/Git, network, credential and late-cancel/descendant tests must pass for every actual path. Unknown scope = no go-live, only fake/read-only narrowed trials. Destructive paths require explicit approval; owning a marker is not permission to delete automatically. No public listener, real release or dependency/privacy bypass.

## 11. Evaluation packet (unapproved candidate)

[Fixture inventory](../evidence/d0/D0-03-fixture-and-measurement.md) compares historical replay (answer leakage), synthetic preflight (weak external validity), and sanitized pinned CC tree plus newly approved pure-module task (recommended direction). The proposed `format_elapsed(seconds)` duration helper is only a candidate: integer nonnegative excluding bool, unbounded-hour HH:MM:SS; no production call-site change. Exact anchors/control setup remain in dispositions. A representative approved real pure-module task is an alternative; no task is selected/frozen by this design.

Disclosed review/QA fault injection tests recovery mechanics, not natural defect discovery; approval/accepted hashes must precede use. Keep two independent sanitized trees, fixed brief/acceptance/environment and no first-run solution sharing. Current master pull does not change proposed fixture pin `c2251a4` automatically. Verify export byte identity, exclude private transcripts/history/solution-bearing material and live quota scripts, confirm interpreters/test prerequisites. No export/task implementation now.

Record actual model/provider/thinking/context/loadout, tools, usage source/cache fields, unavailable metrics, wall/active time, interventions, review/stall/retry counts, governance and correctness. Metadata estimate ≠ billed cost; one pair ≠ statistical superiority. Fix run-order/confound protocol before execution. Prior spike T3 is negative control, not calibrated baseline; NO-PRIMARY and contradictory interim statements stay visible. Binding PM-Seat/experiment containment/deletion/identical-contract/baseline prerequisites still apply. No real benchmark/model/cost authorization is inferred from D0-09 F0 review.

## 12. SPEC-to-test map

**All product acceptance below remains PENDING.** D0 observations support feasibility only. This complete 50-row map is copied and reconciled from the investigation map; owner is component, not a fabricated agent. Fake includes deterministic test ports, DB/file means disposable integration test, real means actual host/adapter/platform exercise. Network/user auth/containment cannot pass in F0.

| AC | Test / evidence required | Scope / milestone | Owner |
|---|---|---|---|
| F-01 | Negative forbidden Pi/HTTP/secret import fixture | Fake F0-01 | Architecture |
| F-02 | Port correlation/order/illegal transition/pre-start failure | Fake F0-03 | Runtime port |
| F-03 | Reopen IDs/gates/blocks/pending actions + versioned migration | DB F0-02/03 | Persistence |
| F-04 | Event version/correlation + late/duplicate noncontradiction | Fake/DB F0-03 | Application/events |
| F-05 | Nonzero failing test/build commands + no-auth/baseline audit | F0-01/05 | Package/QA |
| F-06 | Installed API source and isolated probe; D0-01 + LOCAL-PROBES scope | D0 evidence; integration RUN-01 | Pi adapter |
| I-01 | Separate referents, vacant Seat and explicit fixture participation refs; no provisioning law | Fake F0-02; real composition API-UI | Domain |
| I-02 | Contract/profile each context; version + routing refusal | Fake F0-02; real RUN-01 | Authority/loadout |
| I-03 | A/B PM/BA, same Actor, A→A allowed/A→B rejected | Fake/DB F0-02 | Domain/routing |
| I-04 | Each handover/wrap/profile/obligation/verdict path project-isolated | Fake/DB F0-02/04; real CONT-01 | Authority/continuity |
| I-05 | Team headless Actor+source and author conflict survive session/Seat change; no fabricated Actor | Fake F0-02/03; real RUN-01 | Provenance |
| I-06 | Current whoami after compact/restart; absent/stale ambiguity refuses | Fake F0-02/04; real CONT-01 | Context resolver |
| R-01 | Distinct SDK worker refs and assignment/run correlation | Real RUN-01 | Pi adapter |
| R-02 | Normalized final contract incl handled/error/tool/truncation/unknown | Fake F0-03; real RUN-01 | Runtime adapter |
| R-03 | Subscribe-before-start, timeout/cancel/quarantine/dispose twice | Fake F0-03; real RUN-01 | Runtime cleanup |
| R-04 | No accidental discovery/recursive delegation/nested bypass | Real RUN-01 | Loadout/policy |
| R-05 | CC port/loadout/results; missing exe/auth explicit unavailable | Real RUN-02 | CC adapter |
| W-01 | Full PM flow/artifacts without user courier | Fake F0-03; real FLOW-01 | Workflow |
| W-02 | Block/author repair/current revision re-review/downstream refusal | Fake F0-03; real FLOW-01 | Workflow/review |
| W-03 | Source self-approval rejected across Seat/session/harness | Fake F0-03; real FLOW-01 | Independence policy |
| W-04 | Dry-run invalidation + QA repair/retest evidence | Fake F0-03; real FLOW-01 | Workflow/QA |
| W-05 | Finite retry/stall + reconcile unknown effects before replacement | Fake F0-03/04; real FLOW-01 | Scheduler |
| W-06 | Next eligible approved task; outside envelope gates | Fake F0-03; real CONT-01 | Workflow |
| W-07 | Authenticated current target only; stale/prose/agent grants refused | Fake F0-03; real FLOW-01 auth gate | Approval policy/host |
| C-01 | Validate durable artifact/cursor; narrative cannot grant authority | Fake/file F0-04; real CONT-01 | Checkpoint |
| C-02 | Branch/abandoned-attempt coverage/redaction/budget/incomplete | Fake F0-04; real CONT-01 | Checkpoint |
| C-03 | Manual/automatic hook success/failure/empty cancel; LOCAL-PROBES | Fake F0-04; real CONT-01 | Pi host |
| C-04 | Compact vs replacement vs handover; fence/obligations atomically | Fake F0-04; real CONT-01 | Continuity/authority |
| C-05 | Real completion wakes PM; no editor submit or command-hook deadlock | Fake F0-04; real CONT-01 | Wakeup/Pi host |
| C-06 | Result checkpoint race + crash each effect boundary/reopen | Fake DB F0-04; real CONT-01 | Recovery |
| C-07 | Stop/pending gate suppress dispatch; failed compact no fake resume | Fake F0-04; real CONT-01 | Scheduler/host |
| C-08 | Old wrap/branch cannot roll back state/revive consumed grants | Fake F0-04; real CONT-01 | Recovery |
| C-09 | Pinned critical facts/next action native vs wrap-assisted comparison | Real CONT-01 authorized measurement | Evaluation |
| A-01 | Structured schema/error contract; no transcript/DB client dependence | Fake F0-03 | Public contracts |
| A-02 | Host adapters call same operations; negative authority bypass fixture | Fake F0-03; real API-UI | Application |
| A-03 | User/agent/observer distinct; scoped reads/writes; localhost not auth | Fake F0-02/03; real host/API auth | Authority |
| A-04 | Invalid input/revision conflict/idempotency payload mismatch/audit | Fake DB F0-03 | Command handlers |
| A-05 | Atomic snapshot cursor/order; duplicate/gap/epoch resync | DB F0-03; real API-UI | Persistence/events |
| A-06 | Occupied/executing/waiting/blocked/disconnected projection | Fake F0-03; real FLOW-01/API-UI | Queries |
| A-07 | Reopen after reload; competing owner refused; host availability | Fake DB F0-04; real CONT-01/API-UI | Host ownership |
| S-01 | Audit coordinator/worker baseline and release/config side effects | All probes; real RUN-01/FLOW-01 | Safety/QA |
| S-02 | Absolute/traversal/symlink/shell/Git/network/credential boundary | Real isolation gate before write-capable RUN-01 | Containment |
| S-03 | Approval bypass/late cancelled effect denied mechanically | Fake F0-03/04; real RUN-01/FLOW-01 | Authority/containment |
| S-04 | Unknown containment blocks writes; artifact/event/package secret scan | All gates; real RUN-01/P-05 | Safety |
| P-01 | Fresh supported machine package/setup external state no manual build | Real CONT-01 | Distribution |
| P-02 | Peer-only host packages + capability/matrix rejection | Manifest F0-01; real CONT-01 | Package |
| P-03 | Pi-only without CC/Python; CC misconfig local not global failure | Real RUN-01/02/CONT-01 | Capability detection |
| P-04 | Migration/backup/restore/upgrade/uninstall preservation | DB F0-02/04; real CONT-01 | Persistence/package |
| P-05 | Packed allowlist + dependency/license/secrets/history audit | Real pre-publication gate | Release |
| B-01 | Frozen fixture/protocol + independent runs/actual usage/confounds | D0-03 packet; real FLOW-02 | Evaluation |

## 13. Bounded F0 packet — proposed, not execution plan

| Work ID | Scope | Required review/test exit | Excluded |
|---|---|---|---|
| F0-01 | One package test/build scaffold, DTO/result/port and import ownership contracts | Build/test positive and intentional negative failures; peer/export allowlist check | No runtime worker/server/release executor |
| F0-02 | Reviewed minimal records/repository/migration, injected config/Room refs, A/B routing and Actor attribution | Reopen/rollback/version/backup tests; no accidental Seat-cardinality constraint; authority negatives | No real config import/CRUD, pool provisioning or Room lifecycle |
| F0-03 | Fake runtime, workflow/review/gates, receipts/events/intents/projections | Complete fake flow including first-pass, blocking/dry-run/QA repair, current-target auth fixture, unknown effect | No real provider/user authentication/release actions |
| F0-04 | File checkpoint, fake host transition/wakeup/owner port, reopen/recovery | Late/cancel/stop/crash/epoch/branch failure matrix; artifact digest/coverage rejects | No live Pi compact/replacement, OS owner/sandbox guarantee |
| F0-05 | Foundation review and reproducible evidence bundle | Independent architecture/contract/QA review, approved spec checks, failures documented, pending real gates retained | No usable-product/benchmark/publication claim |

Order follows [TASKS](../TASKS.md). D0-09 must approve schemas/mechanisms/deferrals and this scope before implementation spec/plan authoring; implementation spec must resolve field types/constraints, exact handler transitions/errors, file ownership limits and deterministic fault fixtures, not ask developer to guess security/cardinality. No dependency install or code under a design-only approval. Per-task PM commit/release permissions remain separately scoped; worker no-Git rule remains.

## 14. Builder check and review boundary

Author used installed Superpowers v7 brainstorming and ANJIR overlay; no fresh-subagent tool available, so builder check is a **self-check**, not independent review. [Builder-check record](D0-builder-check.md) ranks questions and records fixes/remaining gates. Auth/model call/provider performance/containment/installation are outside this document's executed evidence; reviewers must not turn them into false PASS or demand product implementation before design review.

First external [GLM report](../evidence/d0/CC-PM-D0-GLM-REPORT.md), run `r-fc0c5a335bff` on `zai/glm-5.3`, assesses the original rev 1 as **aligned with fixes**, zero critical/important, two minor source-anchor fixes M-1/M-2 addressed in this clarification. This is not a fresh review of the edited text or approval. User separately authorized one second adversarial review on `gpt-5.6-terra` through PM, before a consequential F0-start decision. [Second-review record](../evidence/d0/CC-PM-D0-ADVERSARIAL-REVIEW.md) confirms run `r-f330e25231df` completed against the post-M-1/M-2 snapshot; byte-preserved [Terra report](../evidence/d0/CC-PM-D0-TERRA-REPORT.md) assesses **aligned**, zero critical/important/minor. [Short PM gate](../evidence/d0/CC-PM-D0-PM-GATE.md) is received: no source disagreement in spot checks, ready to present D0-09 choices. PM cautions that a 2.3-minute zero-finding review is thin evidence; implementation-spec obligations still need explicit tests. This status update is not automatically part of the pinned reviewer input, and review permission is not F0 authorization.

D0-08 remains REVIEW, not DONE. [D0-09 bundle](D0-09-review-bundle.md) requests only remaining choices and scoped authorization, not repetition of approved CC/Pi behavior. An approved option needs a decision record with exact scope/deferrals; no change of status by generic acknowledgement of this preparation. Stop here before F0 until that gate resolves.
