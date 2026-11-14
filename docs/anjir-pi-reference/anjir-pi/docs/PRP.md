# PRP-002 — D0 execution preparation / investigation

Updated: 2026-10-13 · Status: **bounded investigation packet, not F0 coding approval**.

This replaces the current execution packet PRP-001 while [preserving the original](archive/ff6b057/PRP.md). PRP owns the bounded assignment; TASKS owns status, SPEC owns acceptance and DECISIONS owns authority.

## Assignment

Complete capability/design investigations D0-01…D0-07, synthesize D0-08 and propose D0-09 review. The outcome is an evidence-linked smallest architecture sufficient for early occupancy/persistence/gates/API readiness and full PM workflow/continuity. Do not implement ANJIR production features or pre-approve F0.

## Inputs / authority

Read PRD, PLANNING, SPEC, DECISIONS and DISCUSSION fully. Inspect SOURCES and relevant CC roadmap/process/intent/core regions. Pin source revisions and installed Pi version; use actual declarations/source and checked examples, not generic assumptions. Original docs are historical, not current authority. Resolve contradictory interim spike results using final decision, not cherry-picked scores.

## Skill readiness prerequisite

Complete [PREP-02](SKILL_READINESS.md) before formal design/spec/plan authoring or F0 coding: choose approved pinned skill source, load relevant instructions and reconcile ANJIR process exceptions. Read-only inventory may proceed beforehand. Do not assume this packet or preparation docs were produced under a loaded Superpowers installation; do not install globally or silently upgrade CC's pinned 6.4.2 text. User's existing product approvals remain intact. D-027 and readiness now record completed personal Pi v7.0.0 installation/reported reload and development overlay; this prerequisite no longer blocks D0 authoring. Actual product worker skill delivery and D0-09/F0 acceptance remain separate.

## Investigation workstreams

### 1. Runtime inventory (D0-01)

Verify extension→SDK worker/session APIs, events, settled versus success, prompt interception/handling, tool error schema, pre-start failure, truncation/recovery, cancellation/disposal and resource discovery. Identify actual Pi/CC executable/version/auth requirements. Design a no-live-token fake/probe first. Real-provider calls need explicit authorization/cost/model selection and isolated fixture; report unverified integration points honestly.

### 2. Domain and authority (D0-02)

Model Actor/source/persona, project-scoped Seat/contract, Room/participation, Occupancy/work, runtime/model, task/assignment/run. Consume [verified CC inheritance](evidence/d0/CC-PRIMARY-VERIFICATION.md)/D-026: real Actor for headless team work, approved Rooms behavioral contracts/config ownership and delegated project identity. Preserve AC1–AC5 and refined AC6: per-Seat-kind single/pool direction approved, exact cardinality/handover mechanics still OPEN. Specify whoami, provenance/independence, stale/replaced authority and user/agent/observer principals. Present options only for remaining representation/successor mechanisms; do not reopen approved behavior or silently settle deliberate OPEN questions.

### 3. Baseline fixture (D0-03)

Select bounded replayable project/task with deterministic tests, fixed scope/artifact expectations, known blocker and QA failure cases. Define matched CC/Pi setup and measurement of actual model/provider/thinking/tools/context, interventions/time/usage/cost provenance. Capture fixture/baseline commits and confounders. No baseline mutation.

### 4. API / events (D0-04)

Define minimum structured operations and DTO/errors/versioning, authority context, expected revision/idempotency where relevant, query projections, event envelope/cursor/snapshot/replay consistency and retention/resync. Same application policy from extension and hypothetical HTTP caller. Describe loopback/auth boundaries and later host extraction/single scheduler owner without implementing frontend/daemon/full event sourcing.

### 5. Workflow / persistence (D0-05)

Legal transitions including failure before start, review artifacts/revisions/findings/dispositions, dry-run/QA repairs, release/user gates and approved next-task scope. Decide what data persists and transaction boundaries; define retry/replacement/stall escalation and effect reconciliation. Review independence/model/code-review placement explicitly, not implicit CC-port behavior.

### 6. Continuity (D0-06)

Specify snapshot+summary artifact, coverage/raw references/redaction, manual/automatic wrap, proactive budgeting, compact/reset/handover differences, branch/resume invariants, active worker/result reconciliation and crash fallback. Verify relevant Pi hooks and command-context restrictions. Plan actual automatic continuation (not editor draft), idempotent event wakeups, explicit stop/gate handling and invalid checkpoint behavior. A targeted non-secret temporary probe may test semantics; do not replace user's active session or clear context.

### 7. Installation / security (D0-07)

Probe SQLite driver choices and clean-install/platform compatibility without global changes. Package/peer manifest/export allowlist, npm identity options, data/config paths/migrations/backups/uninstall, CC optional capability, public license/dependency/history privacy checklist. Determine containment guarantees for path/symlink/shell/Git/network/credentials; scope read-only probe if isolation unavailable. Do not equate prompts/cwd/worktree/tool hints with sandbox. Do not expose live server publicly.

## Required output

Write `docs/design/D0-native-pi-foundation.md` under **anjir-pi/** and evidence under `docs/evidence/d0/`, only within authorized investigation scope. Do not copy large raw transcripts/secrets into docs. Include:

1. Versions/source inventory and observed versus unverified capability table.
2. Minimal dependency diagram/ownership/import test plan and package/host choice.
3. Domain/identity/authority mapping and OPEN decisions with options/tradeoffs.
4. Public command/query/event sketches and source-of-truth/persistence boundaries.
5. Outcome/cancel/cleanup/loadout/containment contract plus fake and real probe plan/results.
6. Full PM workflow/gate/revision/failure/next-task design, including release approval options.
7. Wrap/checkpoint/continuation/reset/recovery protocol and failure/branch/late-result cases.
8. Install/platform/SQLite/publication-risk findings and unresolved blockers.
9. Baseline fixture/measurement definition.
10. Map **every SPEC AC** to evidence/test, fake versus real scope, milestone and owner. No omitted requirement or invented PASS.
11. Smallest F0 implementation packet/dependencies and decisions requiring user/design review.

Use PASS/FAIL/PENDING/N/A per evidence; overall D0 report cannot PASS with unresolved applicable blockers. Architecture direction approval is not a passing probe.

## Boundaries / stop rule

- No production F0 code, global tools/config changes, repository commit/push/merge/tag/publication, baseline mutation or credentials in artifacts.
- Do not retry denied master fast-forward. Remote objects can be inspected read-only.
- Temporary probes use clearly disposable paths, no production user sessions/state, no real release side effects. Ask before live-provider cost or environment changes.
- Do not implement web UI, distributed services, full generic policy engine or self-extension.
- Stop at reviewable D0 output; update TASKS evidence. D0-09 review resolves decisions and approves a bounded F0 packet before implementation.
