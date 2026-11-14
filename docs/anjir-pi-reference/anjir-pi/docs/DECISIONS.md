# ANJIR Pi — Decision log

Updated: 2026-10-13. Owns rationale and authority. **AGREED direction** is not acceptance PASS or authorization for unresolved implementation details. Original D-000–D-011 are preserved in [ff6b057 DECISIONS](archive/ff6b057/DECISIONS.md); append-only history below records changes, rather than silently upgrading old proposals.

## Original decision summary

D-000 document ownership; D-001 ANJIR identity (CC/Pi labels); D-002 native experiment/CC baseline; D-003 boundaries from day zero; D-004 TypeScript direction. D-005 core/adapter separation was proposed; D-006 minimal delegation scope was agreed; D-007 early state/persistence was proposed/deferred; D-008 baseline safety agreed; D-009 observed CC snapshot; D-010 open APIs/versions/fixture; D-011 speculative complexity deferred. Current supersessions follow.

## D-012 — PM product contract / scope correction

- Status: **AGREED**; source: user's PM philosophy statement and subsequent agreement in this conversation.
- One user-facing logical PM orchestrates requirement, worker spec/review revisions, plan/review revisions, dry run, code, QA/tests, PM documentation/release preparation, user-gated release and next approved task.
- Autonomy is default except user/exception gates and explicit stop. User is not courier/scheduler.
- Supersedes D-006 only as first-usable-product scope: minimal delegation remains a runtime proof, not ANJIR product completion. Reviewer/blocker gates cannot all wait until later milestones.

## D-013 — Repository and document ownership

- Status: **AGREED**; source: user proposed `anjir-pi/` inside `anjir/`, then agreed to self-contained one-package layout.
- Keep Python baseline intact; new package/docs live under `anjir-pi/`; independently build/release. No monorepo framework now.
- Preserve original commit documents in an immutable archive. Current docs have one owner; no parallel current copy at root `docs/anjir-pi/`.
- Preparation writes new docs only; root navigation/integration commits remain separate reviewed changes.

## D-014 — Identity / occupancy foundation

- Status: **AGREED**; source: user requested early Actor/Seat/Room/Occupancy and accepted analysis; CC binding source: `docs/intent/seat-occupancy.md` and research boundary note.
- Actor/persona ≠ Seat/contract ≠ Room ≠ Occupancy ≠ runtime ≠ model ≠ task/run.
- Multi-project independent Seat contexts and no cross-scope leakage are foundation acceptance. Actor may hold several Seat contexts subject to independence; headless needs provenance, not fake persistent Actor creation.
- whoami is authoritative, not inferred from prose/name. Missing binding cannot exercise authority.
- Same-project parallel occupancy cardinality is **OPEN**, not exclusive by default through accidental schema choices.
- Seat contract/profile and caller identity must be loaded/verified for each execution context.

## D-015 — Persisted operations and wrap continuity

- Status: **AGREED**; source: user's wrap/compact/refresh statement and agreement to continuity/state analysis.
- SQLite operational state plus external file artifacts; transcript remains Pi-owned. Early task/binding/blocker/approval/pending-action persistence is required; supersedes D-007's in-memory-only usable-product hypothesis. Pure fake tests may still use memory.
- Wrap combines deterministic state references/snapshot with narrative and raw/evidence pointers; manual and automatic triggers. Narrative grants no authority.
- Compact/reset/handover differ. A logical PM survives context replacement; autonomous continuation respects user stop/gates and reconciles active worker results.
- Exact successor binding, storage driver, checkpoint consistency and summary algorithm require D0 evidence.

## D-016 — Installable Pi package / thin extension

- Status: **AGREED**; source: user agreed to package/extension recommendation.
- Public product is a Pi package with thin extension entrypoint plus host-independent TypeScript core, not a monolithic extension script or Python bridge.
- Public installability/portability is foundation quality even if publication is later. npm is primary proposed distribution path; package name not chosen.
- Host dependencies are peers, not bundled copies; capability/version checks required.

## D-017 — Worker harness scope

- Status: **AGREED**; source: user restricted Pi and CC; installation discussion accepted optional CC.
- Pi SDK worker native, Claude Code subprocess optional. No Codex adapter, Python ANJIR dependency, or requirement to expose worker sessions to user.
- Existing CC plumbing is reference, not mandatory reuse. Real provenance/contract required in both adapters.

## D-018 — Initial stack

- Status: **AGREED direction**, exact versions/configuration **OPEN**; source: stack recommendation accepted by user.
- TypeScript strict, Node compatible with Pi, npm/lockfile, `tsc`, Vitest, host TypeBox, SQLite, Markdown/JSON artifacts.
- Pi 1.2.0 is initial target. SQLite driver and OS/Node support matrix need clean-install probes. No silent native build burden or unsupported Bun claim.

## D-019 — API-ready / virtual office foundation

- Status: **AGREED**; source: user clarified CC R3 virtual office/web roadmap and agreed to API-ready architecture.
- Extension and future HTTP/UI are adapters over same structured application operations, principals and policy. Query projections and durable event/cursor contracts are foundation; frontend itself can follow.
- Office displays real domain/work/obligation state. No DB/transcript scraping by UI.
- HTTP+SSE is initial transport preference, **not final implementation approval**. WebSocket/full event sourcing not required.

## D-020 — Host lifecycle

- Status: **AGREED direction**; source: user accepted embedded-first/later local-service explanation.
- Start inside Pi, persisted state independent of extension memory. Optional server initially loopback; live API availability ends with host unless a later service host is built.
- Keep future service extraction possible. One explicit scheduler/write authority owner; no immediate daemon/distributed design.

## D-021 — Approval, safety and portability

- Status: **AGREED principles**; source: accepted workflow, installation and API analysis; D-008 remains in force.
- Explicit scoped user approvals; agents/observers are not users because they hold local tokens or terminal access.
- Initial probes isolated, no automatic commit/push/merge, no global config mutation/publication. Mechanical authority checks and verified containment, not prompts alone.
- Release package allowlist, secrets/license/dependencies and Git-history privacy checks before public release.
- Release approval granularity, supported platforms, authentication/pairing and containment mechanism remain OPEN.

## D-022 — Evidence and preserved CC lessons

- Status: **AGREED direction / observed sources**; source: accepted analyses and request not to lose discussion.
- Read shipped and planned CC requirements including FA/FH/R1/P1/P2 and refresh/process lessons. Do not copy historical sequencing.
- No claim of superior compaction/wrap, cost or M0 integration from docs. Use calibrated fixture and recorded confounders.
- Latest spike final decision is NO-PRIMARY; older contradictory interim facts do not select a harness or override user's Pi architecture direction.

## D-023 — Open design questions

- Status: **OPEN**, D0 deliverables must present options/evidence and request design review.
- Room semantics and project↔Room↔Seat-context relations; same-project parallel occupancy; runtime/model rebind versus successor occupancy.
- Reviewer independence dimensions (Actor/source/session/model) and first-pass/code-review placement.
- Release bundle versus separate PR/merge/tag approval; approved backlog scope; bounded retry/stall/exception gates.
- Public operation/schema versioning, errors, idempotency, event cursor/retention/resync, state transaction boundary.
- User pairing/authentication, observer/agent scopes, optional HTTP server exposure, future single-host ownership.
- SQLite driver, OS/runtime support, state/config paths, migrations/backups/uninstall, package name/license/tag convention.
- Outcome mapping, pre-start transitions, cancellation cleanup, resource discovery/recursive delegation prevention, CC execution interface/entitlement.
- Wrap coverage/redaction/quality budget, checkpoint under active workers, proactive thresholds, process-crash fallback, branch behavior.
- Representative baseline fixture and matched model/provider; containment scope/implementation.

## D-024 — Execution preparation authorization

- Status: **AGREED**; source: latest user request: "setuju lanjut persiapan eksekusinya apa saja? jangan ada yang hilang ya hasil diskusi ini".
- Capture discussion and prepare authoritative docs/tasks/PRP. No F0 code, global changes, commit/push/merge/tag or public publication is implied.
- Prior local fast-forward was not approved. Continue inspecting `origin/master` read-only; do not retry merge under this request.
- D0 read-only/source investigation and clearly isolated probes follow the packet; explicit review of D0 and unresolved choices precedes production F0.

## D-025 — Minimize human-in-the-loop from Day 0

- Status: **AGREED principle**; source: user's direction on 2026-10-13: "jangan berhenti kalau tidak perlu, catat aturan tersebut, minim hitl dari day 0, seperti konsep anjir".
- ANJIR minimizes routine human checkpoints from the first usable foundation, not as a later optimization. Within approved scope and authority, the PM resolves ordinary ambiguity with the smallest reversible, evidence-based ruling, records it, and continues; users are not couriers, schedulers, or routine ambiguity resolvers.
- Stop for explicit user stop/approval gates; irreversible or destructive actions; security-sensitive actions; side effects outside approved scope; genuine blockers; or a decision where every safe path is a guess. Preserve scoped, revision-bound approvals and all existing identity, independence, safety, and release controls. Minimal HITL does not mean implicit approval or removal of required gates.
- Apply to PREP-02 overlay and Day-0 architecture: persist the authority, pending gate, blocker and ruling so compaction/restart cannot turn a stop into permission or a routine decision into a user interruption.

## D-026 — CC inheritance reconciliation after PM consultation

- Status: **VERIFIED SOURCE RECONCILIATION**, not a new Pi architecture approval; source: user requested review of existing CC decisions, authorized consulting PM on mini, then continuation. [Primary verification](evidence/d0/CC-PRIMARY-VERIFICATION.md) records source revisions/hashes and [consultation](evidence/d0/CC-PM-CONSULTATION.md) preserves attribution.
- Supplements D-014/D-023 rather than rewriting their approval history: newer CC user direction requires Actor for headless team-Seat work, binds Actor to model (multiple Actors may share one), and puts expertise in Seat. Old no-persistent-Actor headless input is superseded. No fake Actor created merely from runtime ID; CC exceptions/overrides must be explicitly adapted, not silently copied.
- Same-project single/pool direction by Seat kind is approved; exact cardinality/schema/handover mechanics remain OPEN. Preserve multi-project AC1–AC5 and non-accidental-constraint coverage instead of reopening the earlier blanket AC6 question.
- Approved Rooms behavioral contracts/I1–I11 exist on unpushed mini branch rooms. Behavioral meaning, scoped authority and revision-specific independent verdicts are inherited constraints; representation/topology/participation/grant mechanics deliberately remain OPEN. Later SO separation refines older provisional Rooms Actor terminology.
- Final FH config/precedence/store ownership and DB-vs-project-Markdown handoff ownership are already approved, not unresolved persistence questions. SO2 defers implementation, not the decision. Project identity SO D9 is user-delegated PM-selected/reviewed; adapt or justify divergence without re-requesting the same routine decision.
- Existing first-pass/code-review/QA sequence, design-review escalation and scoped autonomy are reference constraints, not proof of Pi implementation or authorization to reuse slice-specific exceptions. Two blocking rounds is not a transient retry budget. Pi D-020 owner principle remains agreed despite CC multi-writer implementation.
- Driver/platform/auth/release grant realization, Pi recovery/transaction/independence details and evaluation task remain scoped review/gates. Spike NO-PRIMARY and experiment/PM-Seat prerequisites do not ban preparation; contradictory historical spike statements remain recorded, not silently resolved.

## D-027 — Authorized personal Pi development tooling

- Status: **AUTHORIZED / INSTALL VERIFIED**; source: user's explicit Superpowers v7.0.0 personal Pi installation authorization and subsequent report that `/reload` completed. Fresh `pi list`, exact tag/HEAD and package hash verified; [readiness](SKILL_READINESS.md) records commands, prior failed attempt/retry, overlay and scoped evidence.
- PREP-02 is complete for development authoring readiness. Relevant pinned skill instructions must still be loaded for each task; ANJIR minimal-HITL/approval/safety overlay controls. Initial preparation documents do not retroactively acquire installed-skill provenance.
- CC's 6.4.2 pin remains unchanged. No companion orchestrator, product-runtime dependency, actual worker skill acceptance, new provider/benchmark execution or additional installation scope is approved. D0-08 authoring may proceed; D0-09/F0 remain distinct authorization gates.

## D-028 — D0 synthesis submission and source-aligned draft contracts

- Status: **PROPOSED / REVIEW REQUIRED**, not implementation authorization. Source: user requested continuation after the CC consultation/primary verification and authorized latest master pull separately. [D0 design](design/D0-native-pi-foundation.md) integrates D0-01…D0-07, [review bundle](design/D0-09-review-bundle.md) enumerates remaining choices/deferrals, [builder self-check](design/D0-builder-check.md) is not independent review.
- Draft PRD/PLANNING/SPEC I-05 wording now makes D-026's later source direction explicit: headless team-Seat work records real Actor plus execution provenance, without manufacturing an Actor from each run. Earlier wording "without mandatory persistent Actor creation" must not excuse missing team attribution. Existing SPEC IDs/count, multi-project requirements and pending acceptance remain unchanged; exceptions/predicates require scoped review.
- Remaining single/pool mechanics and Room representation are still deliberately OPEN; approved behavior is not reopened. The minimal fake F0 proposal uses explicit fixture refs/catalog and no implicit Room provisioning or global Seat uniqueness.
- Recommend short transactional state/events/receipts/intents, immutable occupancy/artifact/checkpoint provenance, fake workflow/gates/recovery and tested-host built-in SQLite. These are recommendations awaiting D0-09, not selected schemas/driver/security or accepted execution outcomes.
- Production auth, live runtime/containment, installation/publication, benchmark/model/cost and release actions remain later gates with explicit owners. No production code/dependencies, provider/benchmark run or Git/release write authorized by this submission. Approved implementation scope would still require reviewed implementation spec/plan before coding.

## D-029 — D0 contracts selected; spec/plan preparation authorized, allocation first

- Status: **AGREED, SCOPED**. Source: user answered "setuju" to the presented Q1–Q7 recommendations, Q8–Q10 deferrals and permission to author/review implementation spec/plan only, then required a task/model/harness/execution allocation proposal before worker execution.
- Select Q1 immutable occupancy/history/generation with Room/pool shape deferred; Q2 provenance-aware independence; Q3 target-bound single-effect reservation/unknown reconciliation; Q4 finite persisted policy/no automatic replacement without policy; Q5 validated revision/receipt/state-event-intent/epoch contracts; Q6 validated checkpoint/successor/recovery/wakeup; Q7 built-in node:sqlite behind Persistence port on the observed host. These select foundation contracts, not exact SQL/field constraints or production acceptance.
- Confirm Q8 production user auth, Q9 containment and Q10 evaluation deferrals with existing named owners/no-go gates. Real provider/product workers, platform installation, scope/security/destructive/release effects remain separately gated. No F0 code, scaffold/dependency installation, commit/push/merge/tag/publication or live session reset/refresh authorized.
- User wants expensive Sol usage minimized: capable independent models author/review spec/plan, scripts or cheap/free candidates for objectively checkable light work, consider Z.ai/Atria and coding-specialist evidence. [PM routing consultation](evidence/d0/CC-PM-SPEC-PLAN-ROUTING.md) is completed; [allocation proposal](design/F0-spec-plan-task-allocation.md) is NOT yet accepted or launched. Previous one-review permissions do not authorize new writer/reviewer batches.
- Plan-without-executable-implementation is the proposed scoped F0 adaptation of current SO practice, not a change to general CC policy. Requirements/interfaces/tests/ownership/fault oracles must remain concrete; developer later writes code/tests. Do not import the SO no-dry-run exception silently or weaken actual implementation verification.
- Existing private-data/free-upstream restrictions remain: current free-model suggestion is not permission to disclose private repository inputs to unverified hosts. No privacy override or free-model inference pilot launched.
- Subsequent user direction requires reconfirming routing because OpenAI limits are critical. [Updated PM confirmation](evidence/d0/CC-PM-ROUTING-UPDATE.md) cites SO working-tree user decisions: OpenAI-family routes held (no Kenari paid bypass), Atria held for latency, SO-specific paid DeepSeek + shadow workflow; no new F0 batch authority. Earlier Atria/Terra allocation is superseded as a current proposal. Headless Pi writer lacks verified preventive containment; no unconfined pilot or post-run detection-as-prevention accepted. Revised GLM author / Opus substantive review / cheap objective screen and one non-private tool-less HTTP preflight remain PROPOSED, not launched or authorized by this consultation.
- User then corrected provider/ownership: GLM should stay on Z.ai and PM seat owns launch. [Fresh PM confirmation](evidence/d0/GLM-PROVIDER-OWNER-CORRECTION.md) explicitly verifies `zai/glm-5.3`, PM launches, Pi coordinates/collects only. Assistant-added Kenari HTTP preflight is withdrawn, not approved or run. Safe exact tool-less Z.ai harness remains unresolved; any validation/batch still needs recorded permission. This correction does not change Q1–Q7/Q8–Q10 or authorize coding.
- Supersedes D-028's pending status only for the listed contract selections and spec/plan-preparation permission. D0 investigations' test acceptance stays PENDING; D0-09 coding authorization remains withheld. Next: user accepts/modifies allocation/batch scope, then spec → independent BA → plan → independent plan review before a separate implementation-start decision.

## D-030 — One Z.ai text validation authorized; completed via native user execution

- Source: local Pi user entry `30dcc301`, `2026-10-14T22:41:47.930Z`, verbatim **"lanjut"** after the corrected PM-owned Z.ai one-validation next step. [Recorded bounds](evidence/d0/ZAI-VALIDATION-AUTHORIZATION.md) permit ONE public/synthetic no-tools `zai/glm-5.3` request, PM-owned launch, bounded output, no retry/fallback/install; not Batch A/private-data authoring/F0 or Git effects.
- Pi delivered scope/evidence without claiming native CC human identity. [PM preflight response](evidence/d0/ZAI-VALIDATION-PM-PREFLIGHT.md) confirms **no inference launched** and requires direct user approval in PM session. Do not re-ask local permission, forge/relay human approval as native, or bypass the gate.
- PM identified curl to its existing Z.ai Coding Plan endpoint, no tools field, `max_tokens: 512`, single request/no retry; candidate CLI not accepted for its unverified length/retry control. This is PM-reported mechanism preflight, not successful validation or independent OS containment proof. Exact report/usage are due after the native-authorized call.
- Outcome: [completed report and verified observables](evidence/d0/ZAI-TEXT-VALIDATION-RESULT.md) retrieved directly from PM outbox, report SHA-256 `0dbc38c3f3a7a43279014ce05c1eb648768e4cd6ef3ab4e19398ec63ab757f3f`. Native user approval "ya" and executor are PM-attributed: auto-mode denied PM curl; user executed identical command via `!`. Request/response confirm no tools, 512-token bound, exact marker, stop, total 158 tokens. No quota/cost invented; no unattended PM launch/OS containment or author-quality acceptance.
- User requires Pi poll `pi-outbox/` until non-pending and collect/verify reports itself; [operational protocol](PM-OUTBOX-PROTOCOL.md) and root AGENTS now preserve this. No background daemon/product adapter installed, no policy bypass. Native approval/execution gate remains separate from result transport.
- Next: prepare separately bounded Batch A scope and permitted PM launch mechanism, not replay validation or assume user-command execution is automatic PM capability. No author run or F0 approval follows. D-029 and OpenAI/Atria/free-data gates remain unchanged.

## D-031 — Low-context coordinator lifecycle and minimum HITL; simulate first

- User directs: keep coordinator context small (example below 50%), avoid autocompact as normal lifecycle, persist all conclusions/notes/decisions/blockers/next steps before refresh; Pi may use native `/new`; consult CC mechanism; minimize HITL and do not stop at routine boundaries; set rules and simulate before starting next work.
- [Standing policy](CONTEXT-WRAP-REFRESH-POLICY.md), root AGENTS and [current resume packet](RESUME-NOW.md) record this. Pi initially proposed 30/35/45%; **user corrected 35% as too small for Sol272K compared to CC Opus20% of 1M and wrap overhead**. Superseding Sol defaults chosen by Pi: **warn50% (~136K), wrap60% (~163K), hard70% (~190K)**, not strict <50%. Other models need separate token budgets. Target short delta-based wrap (packet ≤3–5K tokens) and preserve ~27K wrap band. Measure native API where accessible, otherwise conservative usage/window/tail; no guaranteed enforcement without a controller or disabling autocompact globally.
- Initial ~56.3% source snapshot is warning-stage under revised defaults, not an absolute violation. Finish the requested in-progress wrap/simulation before next phase; relaxed thresholds do not grant Batch A. Atomic verified state/in-flight ID/outbox ledger must precede refresh; successor preserves permissions and continues authorized work, not whole-transcript reload/duplicate dispatch. Stop only at actual decision/identity/security/capability gates.
- [PM lifecycle report](evidence/d0/PM-CONTEXT-WRAP-REFRESH-REPORT.md) retrieved via outbox/hash verified: CC refresh/handover/background guard exists; tested Pi `/new` only mini pane, **no installed supported controller for current VPS Pi**. Native newSession exists in command contexts, not as an available tool here. No unsupported PTY injection, classifier bypass or new controller installation authorized by recording this operational policy.
- [Offline simulation](evidence/d0/CONTEXT-WRAP-SIMULATION.json): 16/16 reference-policy/temporary native session-storage cases PASS; no inference, active-session `/new`, installed runtime enforcement or live memory recovery proof. Old raw transcript preserved; approvals stay bounded. Temporary native sessions are synthetic, not production team Actors.
- Subsequent user correction led to [fresh PM controller preflight/native decision](evidence/d0/SELF-REFRESH-CONTROLLER-PREFLIGHT.md): VPS pi-send already exists, no installation needed. Native PM user grants standing requests from this Pi for `/new`+bounded bootstrap, superseding earlier no-reset instruction. User separately requires **openai/gpt-6.1-sol after every `/new`**; PM checks statusline, sets exact `/model openai/gpt-6.1-sol` if needed, rechecks; successor independently confirms model/session before work. This exact preservation does not authorize unrelated model/settings changes or restart OpenAI worker lanes.
- Next: finalize/hash current wrap and stage `PI-SELF-REFRESH-GO-20261015-01`; actual PM send waits final source/no tools, ≥60s quiet history, exact target/idle-empty pane and verified manifest. No file-existence quiescence claim; no classifier bypass. Dynamic control state/outbox distinguish planned/armed/completed. Fresh session continues permitted preparation without routine HITL; model batch/F0/Git gates unchanged.

## Change rule

Append or explicitly supersede with evidence. Do not rewrite approval history or mark PENDING tests PASS. Current task state lives in TASKS, not here.
