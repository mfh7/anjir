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
