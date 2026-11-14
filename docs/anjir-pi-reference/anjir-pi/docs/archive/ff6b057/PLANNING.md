# ANJIR — Planning / Technical Approach

> Status: **proposed architecture pending D0 validation** · Updated: 2026-10-12
>
> Owns **how** to deliver the [PRD](PRD.md). Work assignments/status live in [TASKS](TASKS.md); precise pass/fail checks live in [SPEC](SPEC.md).

## Strategy

1. Treat the installed Pi runtime/SDK and its documented extension API as the starting point; validate actual installed versions before choosing API signatures.
2. **Establish boundaries at F0** and implement only what the first delegation vertical slice requires. A directory/module ownership rule is useful; speculative frameworks are not.
3. Keep new implementation TypeScript-native; do not require a Python runtime in the proposed end-state.
4. Preserve ANJIR CC as a read-only behavioral benchmark. Reuse **invariants and failure cases**, not its harness plumbing.
5. Promote features to later milestones only with test evidence and a documented decision.

## Proposed ownership seams (validate during D0)

```text
Pi TUI / extension entrypoint
              |
              v
      ANJIR application
        (coordination)
          |       |
          v       v
    Domain core    Ports / interfaces
 (tasks, identity,      |
  lifecycle, events)    v
                   Pi SDK adapter
                        |
                        v
                   Pi agent session(s)
```

| Seam | Owns | Must not own |
|---|---|---|
| **Domain** | Task lifecycle, identity distinctions, domain-event shape, future policy contracts | Pi imports, transcript parsing, provider credentials |
| **Application** | Delegate request, correlate output, decide what is reported | Direct Pi SDK dependencies outside adapter; verdict self-approval |
| **Pi adapter** | Runtime session creation/calling, SDK events, cancellation/error mapping | Business authority or task approval |
| **Extension entrypoint** | Tool registration and host integration | Workflow rules or authoritative task history |
| **State port** | Narrow task/event persistence contract | Pi conversation transcript contents |

This is a **boundary proposal**, not a demand to generate empty folders or classes. Start as **one TypeScript package**. Possible directories (`src/domain`, `src/application`, `src/adapters/pi`, `src/extension`, `tests`) are illustrative; choose final paths in D0 and enforce imports by tests.

## Identity and state model

Keep distinct identifiers for `task_id`, `agent/seat identity` (if/when needed), and Pi session ID. Initial role assignment can be a constant (`coordinator`, `worker`) and does not imply a full roster. ANJIR owns task result/status metadata; Pi owns transcript/context. Do not copy Pi conversation history into an ANJIR ledger. M0 may use in-memory task state **only with explicitly documented loss-on-restart behavior**. Future persistence must not invalidate task IDs or the event contract.

## Execution flow for M0

```text
Pi user request
  → registered ANJIR delegation tool
  → validate bounded task request
  → create task ID / record created
  → Pi adapter starts worker session (isolated context)
  → observe worker tool/session events
  → normalize result + status + evidence references
  → coordinator receives result; no implicit approval or commit
```

The coordinator never treats an agent's claim of success as objective acceptance. Tool/API errors, unknown completion, and timeout must be reported conservatively. Distinguish **Pi run settled** from **work accepted** (future M1/M2).

## Error, isolation, and security choices

- Use disposable task fixtures/worktrees; do not let F0/M0 modify the production ANJIR repo or the reference CC baseline.
- No automatic commit, push, merge, or installation-wide configuration mutation in M0.
- Use host-supported permission and tool restrictions where possible; inspect their **actual guarantees**. Instructions alone are not a sandbox. If isolation cannot be enforced, reduce test scope and label the limitation.
- Credentials come from the Pi-supported provider configuration; never put tokens in PRP, task logs, or screenshots.
- Do not invent retry/idempotency semantics: initially return an explicit failed/unknown outcome and require an informed retry. More robust reconciliation belongs to M3.

## Baseline and measurement strategy

Reference: private `mfh7/anjir` Python baseline `master` at inspected commit `c2251a40f6bb352189f4544b713933ab107e2afe` (release `0.22.0`; newer working-tree changes not covered). Evidence lives in README, `anjirlib/core/{adapters,db,protocol,seat_runs,seat_recorder,handover,refresh}.py`, `docs/process.md`, and associated tests.

Capture the baseline commit before any comparison. Re-run the **same bounded task** from independent clean fixtures; fix acceptance expectations first; use the same model/provider when feasible. Report model discrepancies, token data availability, interventions, elapsed time, outcomes, and new operational/code surface. Avoid counting fewer files as proof of better reliability.

## How to decide extension vs embedded SDK

D0 must verify on the **installed** Pi version whether an extension can reliably invoke a separate worker session and receive structured events, including completion and failures. Prefer one extension plus the smallest supported SDK invocation if sufficient. If that surface cannot satisfy M0, record the specific missing capability and evaluate an embedded SDK host. Do not fork Pi or introduce a transport bridge solely on speculation.

## Verification ladder

- F0: fake-runtime contract tests + dependency-boundary check; no external token required.
- M0: isolated real-runtime smoke test, synthetic failure path, outcome correlation, and captured comparison.
- Later: reviewer separation, bypass attempts, crash recovery, concurrent execution, then controlled self-extension, one evidence gate at a time.

## Trade-offs under review

| Alternative | Current stance | Decision trigger |
|---|---|---|
| One Pi extension calling SDK sessions | **Preferred hypothesis** | Verify worker-lifecycle APIs and extension restrictions |
| Embedded SDK runner | Fallback candidate | Extension cannot control required lifecycle/events |
| Python coordinator + Pi RPC/worker | **Not preferred** for native build | Clear measured advantage over single-TS design |
| Port ANJIR CC wholesale | Rejected direction | None; conflicts with smallest-native strategy |
| Pi Durable / fork / distributed daemon | Deferred | Demonstrated need beyond native Pi capabilities |

Record resolved trade-offs in [DECISIONS](DECISIONS.md); execution instructions are in [PRP](PRP.md).