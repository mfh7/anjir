# D0-06 — Wrap, context transitions, and continuation (partial)

Updated: 2026-10-13 · Status: **REVIEW / Pi-source-backed constraints and isolated manual hook probe; no ANJIR continuity acceptance run**.

## Evidence/source scope

Read installed Pi 1.2.0 documentation: `docs/compaction.md`, `docs/extensions.md`, `docs/sdk.md`, `docs/sessions.md`, `docs/security.md`, and referenced `docs/containerization.md` and `docs/settings.md`. Runtime/API behavior observations are also in [D0-01](D0-01-pi-runtime-inventory.md). The initial inventory was documentation/source inspection only; the later supplement below adds disposable in-memory manual-compaction probes. No live user session was modified, no reset/handover was executed, and no provider-backed summary was generated.

## Pi behavior relevant to the host contract

- Pi owns transcript/session branch state. Session entries are tree-structured; branches remain stored, while only the active branch supplies context. `/tree`, `/fork`, `/clone`, resume and session replacement have different semantics; branch summaries can be attached during navigation.
- Auto-compaction and `/compact` summarize old context and retain raw entries; compaction may fail if provider service fails. Pi exposes `session_before_compact`, `session_compact_failed`, and lifecycle events. Compaction is context management, not durable ANJIR checkpoint or authority transfer.
- Extension documentation identifies `agent_before_settle` as an actionable boundary and `agent_settled` as final/notification-only. Command-only session replacement/navigation APIs can deadlock if called from lifecycle handlers; session replacement invalidates old contexts and subscriptions must be rebound. This requires a targeted probe before claiming ANJIR trigger feasibility.
- `session.dispose()` aborts active work and invalidates extension context; D0-01 independently observed that disposing during a fake active run can hide terminal events. Do not dispose until result reconciliation, unless recording explicit forced abandonment.
- Extensions execute with the host OS permissions. Pi's trust decision controls project resources but does not sandbox tools, filesystem or extension code. Treat session exports, tool output and context artifacts as sensitive.
- `ctx.signal` exists for nested work owned by an active turn, but commands and idle lifecycle events often have no operation signal. Cancellation ownership must therefore be explicit rather than inferred from a ubiquitous signal.

## Distinct transitions (binding direction, mechanics pending)

1. **Compact:** Pi reduces current model context; ANJIR binding and obligations remain unchanged. Compaction summary is not the authoritative task ledger.
2. **Reset/new session/replacement:** transcript/session changes; ANJIR operational state remains authoritative. Resolve new whoami context and rebind subscriptions; old context cannot retain authority.
3. **Responsibility handover:** transfers/fences a logical PM responsibility and its open obligations under ANJIR policy. This is not synonymous with Pi `/new`, `/resume`, `/tree`, or session file rename.
4. **Process crash:** no end hook is guaranteed. Recover from last committed operational event/checkpoint and reconcile any in-flight effects; never infer completion from absence of a live process.

## Candidate durable wrap/checkpoint shape

A validated external artifact should include timestamp, schema/version, project/task/branch and current artifact revisions; source ledger event cursor/revision; obligations/findings/blocks/approvals/pending actions; current assignment/run IDs and statuses; completed/failed/abandoned attempts with provenance; evidence/artifact pointers and hashes; explicit next eligible action or stop/gate; a bounded evidence-linked narrative; and redaction/coverage/incomplete markers. Narrative is non-authoritative. Do not copy whole transcripts or secret-bearing tool output; preserve controlled references and hashes. Atomic write/rename and file ownership/permissions require platform tests and remain unverified.

## Candidate checkpoint/continuation protocol

- Before planned compact/reset/handover/restart: atomically record a checkpoint referencing committed operational state; enumerate all active runs/effects; request cancellation only where policy requires; wait for or classify each result without dropping subscription; persist every reconciled result; then perform the Pi command through an allowed command context.
- On successful session transition: establish fresh context, resubscribe before dispatch, resolve authoritative identity/occupancy and project scope, compare checkpoint cursor against current ledger events, re-evaluate gates/stop/blocks, then autonomously dispatch only an eligible persisted next action.
- On failed/empty checkpoint or compaction: do not reset/replace destructively; record failure and continue current session or stop per policy. On process crash: reopen ledger and Pi session independently, reconcile in-flight effects before retry, and mark unrecoverable gaps explicitly.
- A result arriving during checkpoint is correlated and committed exactly once. Old summaries/branches cannot roll back ledger state, resurrect authority or reuse an approval.

## Offline manual hook probe supplement

[LOCAL-PROBES](LOCAL-PROBES.md) records deterministic in-memory manual compaction success/cancellation and command-only methods absent in lifecycle context. Important negative observation: Pi accepted an empty extension summary and emitted successful compaction; ANJIR must validate content/coverage before returning it. No provider requests or active user-session changes. Automatic threshold/continuation, session replacement, worker races and crash recovery remain untested. [Gap dispositions](D0-dispositions-and-test-map.md) proposes artifact digest/cursor checks, durable wakeups and reconciliation, with every C acceptance check mapped to its future gate.

## Pending probes / acceptance mapping

Before C-01…C-09 may pass, tests need: fake checkpoint schema validation/redaction/coverage; threshold/manual hooks and cancellation/failure events; command-context lifecycle feasibility (no deadlock); session replacement subscription rebinding; actual post-transition automatic continuation without editor submission; active worker result race; host crash before/after external effect; stale branch/wrap vs current ledger; user stop/approval gate; bounded critical-fact/next-action comparison. The quality comparison in C-09 requires actual authorized runs and cannot be inferred from Pi's summary format.

Automatic continuation, checkpoint consistency, artifact storage/atomicity, wrap trigger thresholds, redaction budget, active-worker policy, restart event wakeup, branch invariants and crash recovery remain **PENDING/OPEN**. No destructive or live-session probe was authorized or performed.
