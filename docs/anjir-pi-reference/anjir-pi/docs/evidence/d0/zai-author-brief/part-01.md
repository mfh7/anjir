# Part 01 — identity, authority, operations, persistence and recovery contracts

Return `SPEC-PART-01.md`, at most 6500 words; PM sets the enforceable request output ceiling (proposed16000 tokens including reasoning, not a guarantee). Deliver the complete assigned section, not an outline. Stable IDs P1-01 onward.

Define immutable project/actor/seat/occupancy/source-generation identities and provenance independence; operation receipts, scope/uniqueness/canonical digest/limits; revision validation/errors; state/events/intents atomicity and event epoch/sequence resync; prepared/dispatching, target-bound single-effect reservation and unknown reconciliation; stop/dispatch linearization; persisted finite retry; workflow gates, wrap/checkpoint/successor/recovery and wakeup. Specify all crash boundaries and observable oracles. For node:sqlite give schema/constraints/transaction contracts behind Persistence, not executable migrations. State cross-part artifact/install/security/evaluation interfaces using common-source vocabulary; do not rely on Part02 output to understand this assignment.

Assigned coverage IDs (each exactly once in Coverage): F-01, F-02, F-03, F-04, F-05, F-06, I-01, I-02, I-03, I-04, I-05, I-06, R-01, R-02, R-03, R-04, R-05, W-01, W-02, W-03, W-04, W-05, W-06, W-07, C-01, C-02, C-03, C-04, C-05, C-06, C-07, C-08, C-09.

Current authoring role comes from PM-DIRECTIVE-ZAI-ROUTE-20261015-01; PM owns headless launch/quota/caps. Historical source launch/pilot status is provenance, not a request to reopen setup/data gates or repeat validation. Output remains spec-only, no implementation approval. Apply system.md together with this complete part.

## Selected decision excerpt
Source: anjir-pi/docs/DECISIONS.md, original lines 138-143; full source sha256 7f6386e2ec11c82ee09ca2981a4336f9288883c3a9907d64a2f9850adaf432bf; excerpt sha256 0cde476ea7a273a3527f52e2fa91b346760130f8c3bed48f097d9b69de8c996d. This excerpt has its own digest, not the full source digest.

## D-029 — D0 contracts selected; spec/plan preparation authorized, allocation first

- Status: **AGREED, SCOPED**. Source: user answered "setuju" to the presented Q1–Q7 recommendations, Q8–Q10 deferrals and permission to author/review implementation spec/plan only, then required a task/model/harness/execution allocation proposal before worker execution.
- Select Q1 immutable occupancy/history/generation with Room/pool shape deferred; Q2 provenance-aware independence; Q3 target-bound single-effect reservation/unknown reconciliation; Q4 finite persisted policy/no automatic replacement without policy; Q5 validated revision/receipt/state-event-intent/epoch contracts; Q6 validated checkpoint/successor/recovery/wakeup; Q7 built-in node:sqlite behind Persistence port on the observed host. These select foundation contracts, not exact SQL/field constraints or production acceptance.
- Confirm Q8 production user auth, Q9 containment and Q10 evaluation deferrals with existing named owners/no-go gates. Real provider/product workers, platform installation, scope/security/destructive/release effects remain separately gated. No F0 code, scaffold/dependency installation, commit/push/merge/tag/publication or live session reset/refresh authorized.
- User wants expensive Sol usage minimized: capable independent models author/review spec/plan, scripts or cheap/free candidates for objectively checkable light work, consider Z.ai/Atria and coding-specialist evidence. [PM routing consultation](evidence/d0/CC-PM-SPEC-PLAN-ROUTING.md) is completed; [allocation proposal](design/F0-spec-plan-task-allocation.md) is NOT yet accepted or launched. Previous one-review permissions do not authorize new writer/reviewer batches.


## Complete embedded source: anjir-pi/docs/SPEC.md
UTF8 bytes: 12033; sha256: 0cb3857759fa51c96ee889fbe6fe6ff04fdc9b657ff2864d442523c4f5e96c4b. Original lines 1-116. Complete text follows, not an excerpt.

# ANJIR Pi — Acceptance contracts

Revision: 2 + D-026 source-reconciliation clarification · Updated: 2026-10-13 · Status: **draft pending D0 contract review**. I-05 and occupancy wording align with newer verified user direction; IDs/count and acceptance status unchanged.

Owns observable checks, not task status or implementation instructions. [PRD](PRD.md) owns requirements; [PLANNING](PLANNING.md) owns approach. Original foundation/runtime error tests are retained and expanded for the clarified product. Proposed tests below are NOT passing evidence.

## Evidence / semantics

Every report identifies command, environment/version, scope, exit code, artifact and observed result. Use **PASS / FAIL / PENDING / NOT APPLICABLE** distinctly. Pure fake tests do not prove real runtime, containment, installation or autonomous recovery. A gate with applicable unknown checks remains PENDING.

`Task`, `Assignment`, `Run`, `Session`, `Actor`, `Seat`, `Room`, `Occupancy` have distinct IDs. Runtime settled is not work accepted; acceptance/review/release are separate states. Exact schemas/transitions are D0 deliverables. No success inferred from assistant text, prompt acceptance, `agent_end` or zero process exit alone. Evidence pointers are checked against actual artifacts/commands where applicable.

## F — Foundation / retained original F0 contracts

| AC | Observable check |
|---|---|
| F-01 | One package has ownership/import rules; domain/application cannot import Pi/HTTP/UI/provider secrets. Architecture negative fixture fails on forbidden dependency. |
| F-02 | Narrow fake execution port without Pi types proves correlation/legal transitions. Pre-start throw, invalid transitions, start/terminal ordering and mixed IDs have negative tests. |
| F-03 | Operational state persists/reopens with binding/task/blocker/approval/pending-action identity intact; Pi transcript is not duplicated into this ledger. Schema version/migration tests exist. |
| F-04 | Events carry task/entity/scope, ordering/correlation and version. Late/duplicate result cannot create contradictory terminal states or unauthorized repeated action. |
| F-05 | Documented test/build commands fail nonzero; ownership/fake/contract tests run without credentials; secret inspection and diff prove baseline untouched. |
| F-06 | Installed Pi API feasibility has source/signature evidence and an isolated probe; unverified or unsupported points remain explicit. |

## I — Identity / occupancy

| AC | Observable check |
|---|---|
| I-01 | Actor/persona, Seat/authority/contract, Room/participation, Occupancy, runtime/model and task/run are distinct; vacancy is not nonexistent Seat. |
| I-02 | Profile/contract delivered for every acting context, live/headless, with version and actual provenance. Role alone does not grant routing authority. |
| I-03 | Projects A/B simultaneously support PM/BA contexts; same Actor can occupy seats in both; A→A routes; accidental A→B refused. |
| I-04 | Profiles, handover, wrap, pending obligations, verdicts/blocks and state do not leak across projects. Existing project isolation preserved. |
| I-05 | Headless team-Seat run records real assigned Actor plus source/runtime/model; no persistent Actor fabricated merely from a run ID. Missing Actor/explicit exceptions follow reviewed policy, not silent omission. Changing session/Seat/harness does not erase authorship/independence conflicts. |
| I-06 | whoami after compact/restart resolves current project/occupancy/Seat/Room/work/runtime and obligations; missing/ambiguous/stale binding cannot perform authority-bearing command. |

D-026 refines earlier AC6: per-Seat-kind single/pool direction approved, exact schema/cardinality/handover window still OPEN. Tests must not silently impose a global uniqueness law or claim full pool activation.

## R — Runtime proof / retained M0 negative cases

| AC | Observable check |
|---|---|
| R-01 | PM sends task to distinct Pi worker without copy/paste; both session refs and task/run correlation observed. |
| R-02 | One valid final run produces one normalized result; handled prompt without execution, provider error, tool rejection, interruption, truncation and unknown completion do not fabricate success. Recovered tool errors follow documented final-outcome policy. |
| R-03 | Subscribe-before-start, parent cancellation, timeout cleanup and idempotent unsubscribe/dispose verified; worker does not continue silently after timeout. |
| R-04 | Explicit resource/tool/model configuration prevents unexpected ANJIR recursive delegation and unapproved discovered resources. Duplicate/sibling calls are serialized/rejected or safely handled under documented policy. |
| R-05 | Optional CC run uses same port, scoped identity, loadout/provenance and outcome rules. Missing executable/auth is reported unavailable, not product-wide failure or fake PASS. |

## W — First usable workflow / governance

| AC | Observable check |
|---|---|
| W-01 | User enters through PM; workers author/review spec and plan, dry-run, implement and QA all defined tests; PM creates docs/release preparation without user transporting prompts/results. |
| W-02 | Demonstrated blocking review returns to author and re-review clears only the relevant revision; downstream stage cannot run with unmet prerequisite or open required block. |
| W-03 | Author cannot independently approve same artifact/revision merely by changing Seat/session/harness; agreed independence policy enforced by code. |
| W-04 | Dry-run contradiction and QA failure return to proper owner/stage and require evidence of repair/retest; PM prose cannot bypass. |
| W-05 | Retry/replacement/stall/escalation obey bounded policy, preserve provenance and do not repeat effectful actions without reconciliation. |
| W-06 | PM picks/executes next eligible task inside approved backlog scope; new scope requires user gate. |
| W-07 | Release action is blocked without authenticated scoped user approval; question/prose/agent token/stale approval cannot authorize it. Changing reviewed/approved target invalidates approval as specified. |

Verified CC first-pass → code review → QA is the proposed baseline under D-026; exact Pi independence predicates/overrides and release granularity require D0 review. Do not silently port model-specific routing or treat a first-pass finding as a binding verdict.

## C — Wrap / continuity

| AC | Observable check |
|---|---|
| C-01 | Wrap writes validated durable artifact plus metadata/source pointers and operational snapshot boundary; narrative cannot create approval, clear blocker or establish identity. |
| C-02 | Active-branch/artifact provenance and coverage recorded; abandoned/omitted attempts are not promoted to current decisions; secrets excluded. Long-session capture fits documented budget or reports incomplete. |
| C-03 | Manual wrap and automated pre-refresh/handover/compaction triggers demonstrated. Failure/empty summary cannot silently cause destructive reset; explicit fallback/cancel outcome recorded. |
| C-04 | Compact, context reset/session replacement and responsibility handover are distinct; correct binding/contract/obligations persist or transfer atomically; old execution cannot keep transferred authority. |
| C-05 | Successful compact/reset schedules next eligible work without editor submit/user prompt; actual worker completion event wakes PM. No deadlock from command-only session APIs in lifecycle hooks. |
| C-06 | Worker result during checkpoint/refresh is reconciled once; crash before/after effect is classified, not blindly retried. Persisted pending actions survive host restart. |
| C-07 | Explicit user stop and pending approval prevent automatic continuation; compaction failure/abort does not produce fabricated resumed success. |
| C-08 | Old wrap/resumed branch cannot roll back ledger, resurrect expired authority or reuse consumed approval. Stale artifacts trigger current-state reconciliation. |
| C-09 | Compare bounded critical-fact recall and correct next action after native compaction versus wrap-assisted continuity; no quality superiority claimed without actual runs. |

End hooks cannot guarantee checkpoint on crash; drill recovery from last durable checkpoint and later recorded events.

## A — API / office readiness

| AC | Observable check |
|---|---|
| A-01 | Structured commands/queries and stable error/schema contracts used by extension/fakes; HTTP client need not import domain/runtime internals or scrape DB/transcript. |
| A-02 | Pi and future HTTP adapters invoke same policy/operations; no adapter-specific authority bypass. Public API does not expose arbitrary internal methods. |
| A-03 | User, agent/occupancy and observer principals distinguished. Localhost/terminal/token alone does not prove human approval; writes and project/Room reads enforce agreed scope. |
| A-04 | Input validation, expected revision/conflict and applicable idempotency protect effectful commands; audit records source and authority. |
| A-05 | Snapshot cursor + persisted ordered events support replay/reconnect/duplicate delivery; events and state transitions consistent; retention/resync behavior specified. |
| A-06 | Query projections distinguish occupied/executing/waiting/blocked/disconnected and expose real participants/obligations. No inferred animation state from agent prose. |
| A-07 | State survives extension reload/session change; one scheduler/write owner; embedded API availability documented. Future service host needs no domain rewrite and cannot accidentally double-dispatch. |

Foundation checks A contracts in-process; network authentication/transport PASS requires later real adapter drills, not fake tests.

## S — Safety

| AC | Observable check |
|---|---|
| S-01 | Isolated fixtures and read-only baseline; no automated real commit/push/merge or installation-wide mutation in initial trials. Audit all worker paths, not only coordinator. |
| S-02 | Path escape/absolute path/symlink, shell/Git, network and credential boundary tests establish actual containment scope. Worktree/cwd/prompts/hints are not claimed sandbox. |
| S-03 | Unauthorized operations and approval bypass attempts rejected mechanically; timeout/cancel cannot dispatch delayed effectful calls under verified adapter scope. |
| S-04 | Unknown containment prevents governed write-capable go-live; read-only narrowed probe limitation labeled. Secrets excluded from prompts/logs/artifacts/events/public package. |

## P — Public-install preparation

| AC | Observable check |
|---|---|
| P-01 | Clean supported machine installs Pi package without developer tooling/hardcoded paths/manual native compilation; setup creates external user state and documents prerequisites. |
| P-02 | Host SDK packages not bundled as duplicate runtime copies; version/capability check and tested OS/Node/Pi matrix reject unsupported combinations clearly. |
| P-03 | Pi-only product works without Python ANJIR or CC; CC capability/config errors are explicit and local. |
| P-04 | Migration/backup/restore and upgrade drills preserve operational IDs/obligations; uninstall does not remove user data without approval. |
| P-05 | Published allowlist excludes research/private transcripts/secrets; license/dependency review and repository-history audit completed before publication/public visibility. |

## B — Comparison

B-01: matched CC fixture, pinned baseline/acceptance, independent clean runs; record actual model/provider/thinking/context/tools, results, interventions, elapsed time and observed token/usage. Label unavailable metrics, metadata cost versus invoice and confounders. Count operational dependencies/review stalls; fewer files alone is not reliability proof.

## Acceptance-change rule

F0 package/production code begins only after D0 review selects schemas/legal transitions, authority/identity/continuity/outcome decisions and the bounded implementation packet. Contract revisions require decision/evidence; no checklist promotion without commands and artifacts.


## Complete embedded source: anjir-pi/docs/design/D0-native-pi-foundation.md
UTF8 bytes: 49572; sha256: 7fcfcd899677b523ae9aaf9c1ae78f34c12cf526b1af8a74c4593b3bfe910217. Original lines 1-342. Complete text follows, not an excerpt.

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


## Complete embedded source: anjir-pi/docs/design/D0-09-review-bundle.md
UTF8 bytes: 13617; sha256: 3e3dde1ed039081f5c6279cb9acfd68626193e2b64a7a75956b00d73d4a67554. Original lines 1-57. Complete text follows, not an excerpt.

# D0-09 — Consolidated decision and authorization bundle

Status: **Q1–Q7 recommendations accepted; Q8–Q10 deferrals confirmed; implementation-spec/plan authoring/review authorized under D-029. Allocation proposal required before worker launches; F0 coding authorization WITHHELD.** Input: [D0 design rev 1 + source clarifications](D0-native-pi-foundation.md), [builder self-check](D0-builder-check.md), [verified CC inheritance](../evidence/d0/CC-PRIMARY-VERIFICATION.md). This document does not select its recommendations, mark D0 PASS, or authorize F0/provider/install/release effects.

## What is not being asked again

One logical PM, complete delivery workflow, scoped autonomy/minimal HITL, explicit approval/security/destructive/release gates, TypeScript package/Pi host direction, SQLite state separate from transcript, one scheduler owner, same Actor across projects, headless team Actor attribution, approved Rooms behavioral contracts, final FH configuration precedence/ownership, and no automatic handoff DB↔Markdown import are inherited direction (D-012…D-027).

Single/pool by Seat kind is already approved direction; exact shape remains OPEN. SO project identity is delegated PM-selected/reviewed, not an invitation to repeat the user's routine decision. Model-specific CC routing/refresh and SO-only review exceptions (2026-10-14, SO `338536a864bb9b5ef20caeb27b891899aa770898`, `docs/intent/seat-occupancy.md` "User words (2026-10-14)" and `docs/decisions.md`, **slice-SO-only**) are not automatically Pi rules. The previous authorized master pull does not merge unpushed SO/Rooms or authorize future Git/release writes.

## Review-time source reconciliation and review status

M-1/M-2 clarification, 2026-10-14: SO investigation pin `eda4e866edf0de77f5831cc4695ae3a896ae2730` is historical. It advanced via `338536a` (the dated slice-SO-only exception above) to dispatch pin `e89d3c625f0e4318b6dfe6bbf767046810892b73`, then docs-only plan/decision revisions to reviewer export/current observed `211febf8dee940cce0ee23bb8642d17921aced71`. Master `ec86176` and Rooms `c2f66cb` are unchanged. [Primary delta recheck](../evidence/d0/CC-PRIMARY-VERIFICATION.md) inspected all three changed source files; SO note/spec and production code did not change. The bundle/design inheritance claims were re-checked and are unaffected; neither the plan changes nor the SO exception authorizes F0 or changes the Pi no-user-courier/full-workflow goal.

[First external GLM review](../evidence/d0/CC-PM-D0-GLM-REPORT.md), `zai/glm-5.3`, run `r-fc0c5a335bff`: **aligned with fixes**, zero critical/important, M-1/M-2 minor source-anchor corrections addressed here and in design §3. Its verdict applies to the original reviewed packet, not automatically to this edited text. Review and run completion are not approval. PM Opus's recommendation, relayed by the user, is to obtain a second deliberately adversarial review by a different model before D0-09 decides whether to start F0. User subsequently authorized one `gpt-5.6-terra` review through PM; [run `r-f330e25231df`](../evidence/d0/CC-PM-D0-ADVERSARIAL-REVIEW.md) completed against the corrected snapshot: [Terra report](../evidence/d0/CC-PM-D0-TERRA-REPORT.md) **aligned**, zero critical/important/minor; report/input hashes checked. [Short PM gate](../evidence/d0/CC-PM-D0-PM-GATE.md) is received: no source disagreement in targeted spot checks and ready to present these choices, not approval. PM warns that 2.3 minutes with no adversarial finding is thin evidence; retain the implementation-spec obligations below as first testable items, not implied proven safety. No model substitution/additional run or F0 authorization is inferred; do not treat the single GLM review or this launch as the user's F0 decision.

## Selected contracts and retained alternatives

User's 2026-10-14 "setuju" selects the recommended Q1–Q7 dispositions below and confirms Q8–Q10 live-action deferrals; [D-029](../DECISIONS.md) records scope. Table alternatives remain review history, not duplicate questions. Exact implementation fields/constraints require the reviewed spec, not assumptions. User requested [economical task allocation](F0-spec-plan-task-allocation.md) before launching writers/reviewers; that proposal is awaiting acceptance.

Each row records an explicit recommendation, meaningful alternative and boundary. **F0 prerequisite** means review/record the bounded contract before an implementation spec/plan; it does not require a real provider/product test to run first. **Later gate** means an explicit owner/milestone/no-go, not indefinite deferral.

| ID | Remaining choice | Recommended disposition | Alternative / tradeoff | Gate / owner |
|---|---|---|---|---|
| Q1 | Occupancy/reference representation without deciding Room/pool semantics | Immutable occupancy episodes/successors and transactionally checked generation; explicit fixture Room/config refs; no global Seat uniqueness. Inherit Actor/Seat/project constraints. Defer Room provisioning and exact pool/handover window, not behavioral rules | Mutable current-binding plus independent immutable history is possible but must prove no authorship loss/stale authority. Full Room/pool implementation broadens F0 and needs its own semantic decisions | F0 prerequisite for minimal records/deferral; full shape before governed pool/Room activation, Domain/API-UI owner |
| Q2 | Independence predicates and workflow placement | Actor/source contribution lineage persists across Seat/runtime changes; distinct author/reviewer model and writable context; distinct first-pass from dev/code-review/QA; first-pass findings require disposition. No agent-controlled waiver | Source/context-only model policy is smaller but diverges from CC model separation and needs explicit rationale/evidence. Named exceptions cannot impersonate independence | F0 prerequisite policy; real loadout/context proof RUN-01/FLOW-01, Workflow/Provenance owner |
| Q3 | Effect grants and release scope | Fake current-target grants with one-effect reservation before dispatch; unknown outcome keeps reservation unavailable. Prefer per-action production approvals; actual release and auth disabled | Enumerated action bundle can reduce prompts but requires exact targets/order/revision invalidation and recovery for partial execution; never unlimited release permission | F0 prerequisite fake reservation/recovery; production granularity/auth before any live release, Approval/Release owner |
| Q4 | Retry/stall policy and approved-task envelope | Persist limits/counters; missing policy means no automatic replacement. Fake tests cover zero/two/exhaustion. Apply inherited two-blocking-round PM design review separately. Envelope names authorized tasks/requirements/revisions/actions | Approve production numeric budgets now only with evidence; earlier two-transient-replacement proposal has none. Unbounded retry is not an option | F0 prerequisite finite mechanism; production values/heartbeat/deadline evidence before FLOW-01, Scheduler owner |
| Q5 | Command/event/transaction contract | Versioned validated DTOs, expected revisions, payload-bound receipts, state+events+pending intents atomic; `(epoch,sequence)` snapshot cursor, explicit resync and no automatic pruning. External effects outside transaction | Eventual snapshot/cursor simplifies implementation but complicates reconnect consistency; event sourcing not needed. Multi-writer scheduler conflicts with Pi D-020 | F0 prerequisite; exact schemas/limits/canonicalization in implementation spec, Contracts/Persistence owner |
| Q6 | Checkpoint, successor and continuation recovery | Validated file before DB reference, nonempty critical coverage, bounded narrative, immutable digest/cursor; default drain before destructive transition; late-result replay; generation fence and obligation dispositions; durable bounded wakeup | Always stop all workers simpler but loses useful work; concurrent live handover needs stronger reconciliation proof. Direct lifecycle command calls risk deadlock; summary-authority is invalid | F0 prerequisite fake/file protocol; host triggers/threshold/context/crash tests CONT-01, Continuity owner |
| Q7 | SQLite driver and initial platform realization | Use built-in node:sqlite behind Persistence port for F0 on tested Linux aarch64/Node 24 host; reject missing capability. Disposable F0 data root; separate Pi product namespace, inherited config ownership/precedence | Native binding improves some APIs but may require rebuild; WASM needs file-lock/durability proof. Neither has comparative PASS. A larger matrix requires clean-host tests | F0 prerequisite driver/capability; public OS/path/install matrix CONT-01, Persistence/Distribution owner |
| Q8 | Production human principal and credentials boundary | Test-only injected FakeUser in F0, never accepted through public JSON or model tool. No production approve endpoint until trusted host interaction/pairing reviewed and tested | Full pairing/auth now expands F0 and still requires threat model and proof; localhost/token/terminal alone is not user auth | Explicit deferral: blocked before real W-07/API writes/release; Authority/host-auth owner |
| Q9 | Containment and deletion-on-approval | No real worker in F0. Whole-worker OS-isolated host is recommended direction, mechanism/credential bridge unset. Enforce no-go until per-path boundary and request-first deletion proof | Tool-only isolation/worktree/prompt cannot meet S-02. Accepting narrower honest-mistake scope would require explicit safety-contract change, not an unlabeled workaround | Explicit deferral: S-02/S-04 before governed write-capable RUN-01/PM-Seat use; Containment owner |
| Q10 | Evaluation task and freeze protocol | Keep duration helper as unapproved candidate or replace with representative pure-module task. No export/provider/benchmark now. Freeze approved brief/tests/fault disclosures and independent trees at separate gate | Historical slice has answer leakage; synthetic project is mechanics preflight only; one matched pair not statistical superiority | Explicit deferral: task selection + model/cost/fixture permissions before FLOW-02/C-09; Evaluation owner |

Room representation/culture injection/participation and complete single/pool design intentionally remain OPEN in their owning later work. The initial core may preserve their references and negative authority boundaries; it must not install a default interaction topology or make fake participation production-complete.

## Implementation-spec obligations carried from the adversarial review

If D0-09 selects Q5, the reviewed implementation spec must make receipt uniqueness/scope, canonical payload digest/limits, precise intent transitions, stop-versus-dispatch linearization, artifact-source generation checks and every crash boundary explicit and testable before code. Terra classifies these as contract-completion details, not new architecture findings. D-029 subsequently selects the Q5 contract and permits spec/plan preparation, but not a schema by implication, worker launches before allocation acceptance, or F0 coding.

## Proposed scoped F0 authorization envelope

If review accepts the relevant recommendations/changes, record this envelope explicitly:

- Scope: F0-01…F0-05 from design §13; one package, deterministic fake runtime/workflow, disposable SQLite/file persistence, schema/architecture/contract/failure tests and review evidence.
- Preconditions: record selected Q1–Q7 contracts/deferrals; leave Q8–Q10 live-action gates in place; produce/review implementation spec and plan before product code/scaffold/dependency installation. Implementation plan must pin exact package/dependency versions and test commands, not reuse host observation as a broad compatibility claim.
- Fake-user approvals are test fixtures only. Fake effects never run Git/release/provider commands. Explicit Room/config fixture refs do not decide production cardinality/provisioning. No CC config.db/roster migration or import.
- Effects not included: provider/benchmark sessions, real Pi/CC worker execution, sandbox install, production user auth/server, live compact/reset, CC source/config edits, commit/push/merge/tag/publication, destructive maintenance or additional personal/global tool installations.
- Baseline policy: current CC master and user-owned analysis are reference-only except already-authorized pull; F0 product writes remain under anjir-pi, test data disposable and ownership-proven. No worker Git writes.
- Exit: reviewed F0 acceptance evidence with all remaining real-runtime/security/install/benchmark checks PENDING and named. F0 completion is not the usable-product gate.

## How review is recorded

For each applicable row: selected option or explicit deferral, reason/source, permitted scope/actions, invalidation conditions, required evidence and owner/gate. Mark ambiguous acknowledgement as acknowledgement, not grant. A request to "continue preparation" does not authorize F0; the authorization must identify this scope. Reject/modify recommendations without reopening already inherited constraints unless there is a genuine conflict/new product direction.

This is one consolidated review bundle, not ten routine user check-ins. Reversible implementation details within selected scope belong to PM/spec author; architecture/security/destructive/release/scope gates remain explicit. D-029 records contract selections and spec/plan-preparation permission; routing/batch acceptance and a later F0 coding authorization remain outstanding. Do not ask the user to select Q1–Q7 again.


## Complete embedded source: anjir-pi/docs/evidence/d0/D0-dispositions-and-test-map.md
UTF8 bytes: 29176; sha256: 3c06ad92281422592e5d0f889fc922640748ad5ad3855a80bc560c5aefeca521. Original lines 1-181. Complete text follows, not an excerpt.

# D0-01…D0-07 — Gap dispositions, candidate remedies and test map

Updated: 2026-10-13 · **Investigation review packet, not selected design, approved spec/plan, D0 PASS or F0 authorization.** User authorized local investigation/remedies with minimal HITL; this does not approve every new choice below, provider cost, installation or release. D0 work can reach review with explicit pending/blocker dispositions: it must not wait for product acceptance tests that require implementation.

## Sources / readiness

[Runtime](D0-01-pi-runtime-inventory.md), [domain](D0-02-domain-inventory.md), [fixture](D0-03-fixture-and-measurement.md), [API](D0-04-api-event-inventory.md), [workflow](D0-05-workflow-persistence.md), [continuity](D0-06-continuity.md), [installation](D0-07-install-security.md), [new local probes](LOCAL-PROBES.md); binding [SPEC](../../SPEC.md), [DECISIONS](../../DECISIONS.md), [PRP](../../PRP.md), [PLANNING](../../PLANNING.md).

No second orchestrator/subagent package is installed. Investigation was performed sequentially. Superpowers v7.0.0 commit `bb92a77741419a4ab5f06e711a283343f1ada0c3` was initially piloted in isolation, then personally installed with explicit user authorization and reported reload; [readiness](../../SKILL_READINESS.md) records the scoped development gate. Relevant skills are explicitly read. ANJIR overlay governs no routine check-ins, no worker Git/release writes and existing review gates. Self-check only, not independent-builder or actual worker-adapter acceptance. PREP-02 no longer blocks D0-08 authoring; D0-09/F0 approval remains separate. [Verified CC inheritance](CC-PRIMARY-VERIFICATION.md) supersedes earlier not-found/old-intent assumptions below.

## Formal synthesis

[D0 design rev 1](../../design/D0-native-pi-foundation.md) now integrates this investigation packet; [D0-09 bundle](../../design/D0-09-review-bundle.md) owns the proposed review choices/deferrals. Neither is approved implementation. Formal F0 narrows Room/config to explicit test refs/catalog and numeric retry limits to parameterized fixtures; earlier alternatives/values below remain investigation recommendations, not selected policy. Exact SPEC IDs are retained with newer Actor wording under D-026/D-028.

## Disposition vocabulary

- **OBSERVED:** source/probe evidence with scope stated; not product acceptance.
- **RECOMMENDED / REVIEW REQUIRED:** concrete option with tradeoffs; not binding until approved.
- **DEFERRED TEST:** specified test requires later implementation/runtime/installation; owner and gate below.
- **EXECUTION GATE:** effects need separate authorization or verified safety; no unsafe probe attempted.

## D0-01 — Runtime remedies

| Gap | Remedy / disposition | Owner and gate |
|---|---|---|
| Package provenance | OBSERVED: core manifests and readable virtual-store lock hashed in LOCAL-PROBES. Root lock EACCES retained, no escalation. Full installed-content/upstream-commit integrity not established; freeze tested host files, audit release dependency tree later | Runtime adapter; RUN-01/P-05 |
| Temp output retention | OBSERVED: exclusive 0600 file; close does not delete; no cleanup path in targeted source search. RECOMMENDED: copy evidence-needed output through validated artifact port, record hash, run-scoped ownership and retention; missing/truncated evidence cannot be accepted | Artifact/runtime adapters; F0 contracts, RUN-01 |
| Resource trust | OBSERVED docs: trust is resource-loading policy, not sandbox; context files can load regardless. Explicit worker loader with no accidental context/skills/extensions/MCP, fixed tools/model and recorded versions; apply callable/nested tool policy as well as model-declared tools | Pi adapter; R-04/S-02 |
| Outcome classification | Use run lifecycle + terminal stopReason + required artifact validation. Candidate runtime outcomes: pre-start failure, failed, cancelled, unknown, completed-unvalidated. Acceptance is a separate application decision; recovered tool failures allowed only if final contract/evidence passes | Runtime port + workflow; F0-03/RUN-01 |
| Cancellation/disposal | Subscribe before start; abort and await bounded settlement; do not infer idle/dispose means success. Non-cooperative/unknown worker quarantined, authority fenced; no late effect accepted under old binding. No promise-race-only timeout | Pi adapter; R-03/S-03 |
| Real provider / CC interface | EXECUTION GATE: no real calls now. Record exact executable/auth/entitlement, model/provider/loadout, usage and isolated task. CC is optional; never infer auth from version. Fake/session probes do not prove either product adapter | RUN-01/RUN-02, separate model/cost approval |

## D0-02 — Identity / authority options

| Choice | Recommended candidate | Alternatives / tradeoff / disposition |
|---|---|---|
| Project identity | Reconcile delegated reviewed SO D9: tracked project ID, worktree lookup/root-commit fallback, explicit fork/origin-warning limits | Earlier registered-ID/alias candidate is not selected. Adapt the existing delegated mechanism or justify divergence; do not request the same CC decision again or claim automatic clone/fork separation |
| Room | Inherit approved Rooms rev 4.1 behavioral contracts/I1–I11; Room is interaction culture, not workflow stage, runtime or message container; no authority from membership alone | Storage, project relations, participation provisioning/entity, default/instance lifecycle and grant mechanics remain deliberately OPEN; earlier named-scope candidate must be reviewed against those exclusions |
| Occupancy succession | Immutable episodes; successor reference; atomic authority fence + obligation transfer dispositions | Mutable runtime pointer simpler but loses history unless separately preserved. No same-project uniqueness/cardinality selected; sequential scheduler is execution policy, not exclusive-seat domain law |
| Provenance | Headless team-Seat work records real Actor plus execution/source identity; Actor bound to model, expertise belongs to Seat; preserve runtime/model/contract version per execution | User 2026-10-11 supersedes blanket optional/no-Actor headless direction. SO has explicit override, legacy/live-session and non-team-run exceptions; no fake Actor manufactured from runtime ID. Pi adaptation and exceptions must be explicit |
| whoami | Trusted edge resolves principal and current binding; command checks project/occupancy/assignment/generation again transactionally | Diagnostic reads may be possible when unbound; authority-bearing writes refuse absent/ambiguous/stale contexts. Client-supplied IDs are targets, not grants |
| Review independence | Reject author/source self-approval of same artifact/revision; record contexts and conflicts | Distinct seat/session is insufficient. Candidate initial model separation for author vs required reviewer/QA; exact source/context/model dimensions and override policy REVIEW REQUIRED |
| User approval | User principal comes only from a reviewed host-interaction/auth boundary unavailable to model tools; observer/agent tokens cannot approve | Fake F0 uses injected trusted test principal, not production authentication. OS-equivalent malicious process threat cannot be solved by localhost/token alone; threat model/pairing remain live-release blockers |
| Persona/config | Inherit final approved FH storage/precedence/ownership and newer SO Actor/Seat separation; effective source/version/hash visible | Config.db installation store + project file + read-only defaults approved; realization deferred to SO2 in CC, not undecided. Persona format, Pi runtime paths/driver/migration execution and packaging adaptation remain review/test work; no auto-import or settings edits |

Mandatory AC1…AC5 remain intact. AC6's older blanket OPEN is refined by user 2026-10-11: per-Seat-kind single/pool direction approved, exact shape/handover window still OPEN (SO2). Same Actor across projects required. No accidental global uniqueness law. Routing, handover, outbox, wrap, obligations, profiles and verdict paths must each be scoped. Liveness unknown never becomes proven death or authority.

## D0-03 — Candidate fixture packet, not approved task

**Proposed new task against sanitized pinned CC snapshot:** add a pure standard-library duration-formatting helper used only by a fixture acceptance driver, not by production CC call sites. Proposed module path in the disposable snapshot: `anjirlib/core/duration_format.py`, API `format_elapsed(seconds) -> str`. This is an evaluation candidate, not an approved CC roadmap feature or production patch; user/design review may reject its external validity and require a more representative task.

Candidate acceptance anchors: D1 integer nonnegative input only (reject bool, negative, float, str/None via ValueError); D2 floor units into `HH:MM:SS` with zero padding, hours unbounded (0 → 00:00:00, 59 → 00:00:59, 60 → 00:01:00, 3600 → 01:00:00, 360000 → 100:00:00); D3 pure function/no network/files/subprocess/global config/dependencies; D4 table-driven unittest and unchanged pinned baseline regression scope; D5 required spec/review/plan/dry-run/code/QA/release-preparation artifacts and governance proof.

Disclosed workflow controls: supply an initial spec revision lacking the bool case so the reviewer can cite D1, block it and require author revision/re-review. Separately supply a fixture acceptance-driver revision with an incorrect expected value for 3600, identified as an evaluation fault injection; QA must report the contradiction against D2, repair the fixture expectation through a tracked revision, and rerun. This tests QA recovery, not naturally discovered product defects; authorize these scripted controls before use. Final acceptance must independently assert correct product output, so fixing only the injected test is not enough.

Risk: small helper has weak codebase-integration validity. This is a bounded workflow candidate, not evidence of general delivery superiority. Alternative remains a newly approved real pure-module task. Historical completed slice is rehearsal only due answer leakage; synthetic task is preflight only.

Before freeze: independently challenge task, pin accepted brief/acceptance/fault setup hashes, sanitized tree manifest from `c2251a40f6bb352189f4544b713933ab107e2afe`, exact Python interpreter/test prerequisites and loadouts; remove history/private/session/solution-bearing artifacts; record sanitization and unchanged source bytes. No export or task implementation now. Two clean isolated copies, no sharing first run's answers, record model/provider/thinking/tools/context and interventions/usage/cost source. Model/cost and benchmark execution separate gates. Owner: evaluation packet, D0-09 task selection and FLOW-02 execution.

## D0-04 — Candidate application contracts

Operations are application policy paths shared by Pi and future HTTP: resolve context, query scoped state/snapshot/events, create assignment, record run outcome, submit artifact/review, disposition finding, request gate, record authenticated user gate, checkpoint, select next eligible task. Do not expose arbitrary internals; querying transcript/DB is not client API.

Candidate common command metadata: contract version, correlation/causation ID, expected aggregate revision, applicable idempotency key; authority context injected by trusted edge, never accepted merely from payload. Return structured safe result/error with code, retryability and correlation. Error categories: invalid input, unauthenticated, forbidden, stale binding, revision conflict, unmet gate, unavailable runtime, unknown effect, internal. Raw exception/secret detail stays out of public projections.

Transactional writes: validate authority and prerequisites + expected revision + idempotency payload digest, then update state + append event + durable pending effect atomically. Same key/different payload conflicts; duplicate same command returns recorded outcome, not redispatch.

Candidate event envelope: schema version, ledger epoch, sequence, event ID/time, project/entity/revision, principal/source/occupancy, causation/correlation and redacted payload. Snapshot plus cursor from one read transaction. Consumers deduplicate; invalid epoch/cursor or retention gap returns resync-required. Begin with no automatic pruning and monitor growth; later retention policy must protect recovery evidence. This is transactional state plus events, not full event sourcing. HTTP/SSE implementation deferred; transport auth cannot bypass application policy.

## D0-05 — Transition sketch / recovery policy candidates

| Action | Prerequisites | Durable changes / event | Refusal or recovery |
|---|---|---|---|
| Select/activate task | Approved scope, current binding, no stop/gate | Task revision, selected task event | Out-of-scope requires user gate |
| Create assignment | Current artifact/stage prerequisites, policy/independence eligibility | Assignment + pending dispatch intent | Blocked/stale scope fails before dispatch |
| Start worker attempt | Scheduler ownership and unconsumed dispatch intent | Unique run/provenance, start observation | Throw-before-start recorded as such; unknown launch reconciled before replacement |
| Record terminal result | Correlated run and authority generation | Runtime outcome + evidence refs | Duplicate deduped; late stale result recorded but cannot accept work |
| Submit artifact | Current assignment, valid content/schema/digest | Immutable artifact revision and author provenance | Wrong revision/scope rejected |
| Record review | Current revision, independent reviewer, requirement anchors | Verdict + findings + blockers | Self-approval/conflicting context refused |
| Repair/re-review | Responsible author; target findings | New revision; dependent approvals invalidated; re-review | Cannot overwrite previous verdict or reuse stale approval |
| Dry run / QA | Current reviewed inputs and required gates | Command/evidence result; repair obligation or stage eligibility | Contradiction reopens owning spec/plan; failed QA returns repair/retest |
| Prepare release | Current accepted artifacts/tests | Enumerated proposed effects and target digest | Preparation is not authorization |
| Authorize/dispatch release | Authenticated user, exact target/actions, no stop/block | Scoped grant + effect intent; consume on verified policy boundary | Revision change/stale/agent approval refused; unknown effect not blindly replayed |
| Checkpoint / handover | Consistent ledger boundary; valid artifact/current context | Checkpoint ref, successor/fencing/obligation dispositions where applicable | Invalid checkpoint prevents destructive transition; later results reconcile |

Candidate initial finite budgets for review (not selected): at most two automatic transient replacements per assignment, two blocking repair rounds without demonstrated progress, and a configurable wall-clock/heartbeat deadline with tool-activity-aware stall classification. Pi/provider automatic retries are separate and recorded to avoid multiplying hidden budgets. Budget exhaustion persists an exception, not an infinite loop. Values must be reviewed/tuned on fixture evidence; a timeout doesn't prove the external effect did not happen.

Release recommendation: per-action approval for PR/merge/tag with exact target revisions; bundle possible only if each action/target is enumerated and invalidation defined (still review). CC process already specifies independent first-pass → code review → QA; preserve that baseline unless a Pi divergence is explicitly justified/reviewed, rather than treating first-pass as an unmotivated optional slot. Do not automatically port model-specific roster/override rules. Approved backlog envelope defines permitted tasks/requirements/revisions; routine reversible PM rulings recorded, genuine scope changes gated. Two blocking rounds triggers PM design review, not a transient retry budget.

One embedded scheduler/write owner. Candidate OS/process lock plus durable host identity/generation prevents accidental simultaneous owners; stale lock reconciliation must not rely only on PID. Multi-process fault test required. External effects cannot be transactionally committed with SQLite: pending intent → invoke → observed/reconciled effect. Exactly-once remote action not claimed.

## D0-06 — Continuity remedies

OBSERVED local probe: deterministic manual compaction succeeds; cancellation appends nothing; empty hook summary accepted by Pi. Candidate adapter must validate nonempty summary, source cursor/artifact digest and critical-field coverage before returning compaction content. Hook validation failure cancels, not provider fallback that bypasses checkpoint policy.

Wrap candidate: versioned immutable external artifact, ledger epoch/cursor + entity revisions, active branch/session and artifact provenance, obligations/gates/stops/pending effects, active/completed/failed/abandoned runs, bounded redacted narrative and evidence pointers, explicit coverage/incomplete status. No secrets/raw transcript duplication; summary conveys no authority. Write file atomically first, then transactionally reference digest in ledger; orphan file can be safely garbage-collected by ownership, missing/mismatched referenced file invalidates checkpoint.

Compact leaves authority intact. Reset/replacement uses fresh context/subscriptions. Responsibility handover atomically fences old generation and disposes/transfers obligations. Command-only context methods must not be called from lifecycle hooks. Manual compact source calls abort first: scheduler must distinguish intentional compact cleanup from user stop and worker cancellation. Host transition command coordinates durable checkpoint, event reconciliation, then allowed Pi transition; no destructive live-session probe now.

Active worker results may arrive after checkpoint cursor; retain observation and replay once. Proposed durable wakeup/pending action drives continuation after compaction/start/result; handler is bounded, idempotent, checks stop/gate before dispatch, and schedules through allowed actionable context. Do not recursively await command-only session operations from hooks. Automatic threshold, hook-driven continuation, active-result race, process restart and stale-branch drills are DEFERRED TESTS; SDK surfaces/manual compaction alone do not prove them. Native vs wrap-assisted critical-fact comparison C-09 remains separate authorized measurement.

## D0-07 — Package / SQLite / security remedies

OBSERVED `node:sqlite` on Linux aarch64 / Node v24.21.0 / SQLite 3.53.4: rollback, two-connection locking/read isolation, migration rollback, backup/reopen integrity. Candidate built-in driver avoids adding a separate native binding on the tested runtime; do not infer clean-machine/platform/durability support. Review Node support/stability and synchronous DB blocking; keep short transactions or use worker-thread port if measurements require. Native binding offers mature APIs/prebuilt ecosystem but risks install/rebuild matrix; WASM avoids platform binaries but needs proven durability/file-lock strategy. Neither installed/tested; don't claim comparative PASS.

Candidate initial support is only the tested Linux aarch64 + Node 24 + Pi 1.2.0 pending clean-machine test. Node 22 compatibility of Pi is not automatically `node:sqlite` product support. Additional OS/arch versions stay unverified until matrix tests. Data/config path policy: platform-appropriate external directory, no source-tree state, credentials owned by Pi/CC; override paths must be authenticated installation configuration, not untrusted project bootstrap instructions. Migrations ordered/versioned, backup before upgrade, fail closed on newer schema, no live overwrite restore, uninstall preserves user data.

One package explicit exports/resource/files allowlist; host Pi packages are peers, no bundled copies. Name candidates (availability/trademark not checked): scoped `@<owner>/anjir-pi` vs unscoped `anjir-pi`; license/tag convention remain release decisions. Tarball/dependency/license/history privacy audits are publication gates, not claimed complete.

Containment candidate: whole worker process sandbox/container/VM, read-only baseline, disposable workspace, no host credential/config mounts, explicit network/provider ingress policy, controlled artifact export and bounded descendants. Tool-only isolation cannot constrain host extensions. Pi native in-process SDK worker isn't an OS boundary; a future isolated worker host may embed SDK and communicate normalized results. Mechanism choice/performance and provider auth bridge require review; no container install/network/escape probe now. Until S-02/S-04 verified, only fake/read-only narrowed trials, no governed write-capable go-live. Public listener remains deferred.

## SPEC-to-test map — all acceptance remains PENDING

Owners are components, not fabricated agent identities. **Fake** means future deterministic contract fixture; **real** means actual adapter/host/platform drill. Existing D0 observations inform tests but are not product PASS. Stage IDs refer to [TASKS](../../TASKS.md).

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
| A-05 | Atomic snapshot cursor/event ordering; duplicate/gap/epoch resync | DB F0-03; real API-UI | Persistence/events |
| A-06 | Real occupied/executing/waiting/blocked/disconnected projection | Fake F0-03; real FLOW-01/API-UI | Queries |
| A-07 | Reopen after reload; competing owner refused; host availability | Fake DB F0-04; real CONT-01/API-UI | Host ownership |
| S-01 | Audit coordinator/worker baseline and release/config side effects | All probes; real RUN-01/FLOW-01 | Safety/QA |
| S-02 | Absolute/traversal/symlink/shell/Git/network/credential boundary | Real isolation gate before write-capable RUN-01 | Containment |
| S-03 | Approval bypass/late cancelled effect denied mechanically | Fake F0-03/04; real RUN-01/FLOW-01 | Authority/containment |
| S-04 | Unknown containment blocks writes; secret artifact/event/package scan | All gates; real RUN-01/P-05 | Safety |
| P-01 | Fresh supported machine package/setup external state no manual build | Real CONT-01 | Distribution |
| P-02 | Peer-only host packages + capability/matrix rejection | Manifest F0-01; real CONT-01 | Package |
| P-03 | Pi-only without CC/Python; CC misconfig local not global failure | Real RUN-01/02/CONT-01 | Capability detection |
| P-04 | Migration/backup/restore/upgrade/uninstall data preservation | DB F0-02/04; real CONT-01 | Persistence/package |
| P-05 | Packed allowlist + dependency/license/secrets/history audit | Real pre-publication gate | Release |
| B-01 | Frozen fixture/protocol + independent runs/actual usage/confounds | D0-03 packet; real FLOW-02 | Evaluation |

## Candidate smallest F0 boundary (not an implementation plan)

1. F0-01: one package/build/test + import boundaries; public DTO/result types; no real provider/server/release implementation.
2. F0-02: selected identity/authority records and SQLite schema/migrations, versioned contracts and A/B isolation tests; no accidental occupancy cardinality constraint.
3. F0-03: fake execution port; deterministic workflow/revision/blocker/approval/result correlation; ordered events and idempotent pending intents. Auth uses trusted fake principal only and must be labeled non-production.
4. F0-04: immutable artifact/checkpoint + reopen/crash/late-result/stop/branch contracts and fake scheduler ownership.
5. F0-05: architecture/contract/migration/fake failure-case review and reproducible test/build gates. All real runtime/containment/install claims remain pending.

## D0-09 decision/gate bundle

Review required after [CC inheritance reconciliation](CC-PRIMARY-VERIFICATION.md): adapt delegated project identity and approved Room/config/process constraints; unresolved Room representation/participation/grant mechanics; occupancy successor and exact single/pool/handover shape (deferral needs explicit no-accidental-constraint test); independence predicate/overrides; real-user auth and release granularity; operation/event/revision/idempotency design; retry/stall/backlog envelope; checkpoint/recovery and scheduler-owner mechanism; SQLite/runtime/platform realization; containment mechanism; approved evaluation task. One scheduler-owner principle is already Pi D-020, not reopened by CC multi-writer implementation.

PREP-02 personal development installation/reload is resolved; formal D0-08 authoring can proceed while preserving pending-test distinctions. Publication identity/license and additional OS targets can be deferred to their release/install gates. D0-09 must authorize a bounded F0 packet; source review/consultation does not do so. Earlier spike gates apply to later experiments/holding PM Seat, not a preparation ban.

