# Local async activation — bounded fresh-session packet

2026-10-15. Source session **01a13ced-e990-71ba-bf29-34e855805a15**. User explicitly requested locally controlled cheap subagents/background waiting, then corrected the redundant confirmation: the request itself authorizes setup/activation. **Do not ask that approval again.** No Batch A/F0, Z.ai allow rule/inference, private-input override or credential movement.

## Actual state

Personal extension installed under `/home/dev/.pi/agent/extensions/local-async/`, no third-party dependency/package install or credential/config changes:
- `index.ts`: registers `local_subagent`, `local_async_job`, `local_outbox_watch`.
- `jobs.mjs`: bounded persistent job state, duplicate-key prevention, cancel/deadline, restart interruption/no replay, late usage retention and one-shot completion notification.
- Tests `/home/dev/.pi/agent/tests/local-async*.test.mjs` **12/12 offline PASS**, native Pi loader and mocked provider boundary included; no actual provider call. Initial missing-feature RED observed, late-usage RED reproduced then fixed. A test cleanup-order failure was corrected at the fixture, not concealed.

**Runtime activation not yet verified in source.** Writing a personal extension does not alter the source's declared callable tools. Native fresh session (or reload) must discover it; choose already-authorized `/new` at the context wrap boundary, preserving Sol. Latest context lower-bound snapshot **162,970/272K (~59.9%) plus tail**, so source must wrap rather than start new substantive work. No active local model job or user-requested worker inference from this extension.

## Capability contracts / limits

- Local subagent is **isolated tool-less nested inference**, not a filesystem/code-writing worker or OS sandbox. Explicit whitelist: `kenari/deepseek-v4-1-flash`, `kenari/glm-5-3-flash`, `kenari/mimo-v2-6-flash`. No inherited Sol/model fallback/tools/history/files; smallest supplied prompt only. Initial lane requires `public_synthetic`; do not silently use private repo contents.
- Explicit maxTokens64..4096, deadline10..300s, at most2 logical active jobs; no retries. This requests provider cap, not a live guarantee of provider behavior or spend limit. No actual inference smoke test is authorized by this packet. Each future task still needs its already-approved input/run/cost scope.
- `local_outbox_watch` reads one regex-validated exact request under mini's fixed outbox root by SSH,20s intervals,<=900s. No relay/replay/report execution. Terminal pointer is not report acceptance/hash verification.
- Completion sends a **custom** Pi follow-up, not a spoofed native user message, once per local job. Status claims nested usage once; late usage after timeout retained without reopening task authority. Local abort does not undo a remotely processed inference.
- Session shutdown/reload interrupts owned tasks and marks records; no automatic replay. Records live under sessionDir/local-async-jobs/sessionID with owner/private modes. Runtime restart handling is not enforced generation fencing. Automatic delivery to the actual active TUI is not yet observed; offline tests verify native loader/API contract with controlled transport.

## PM wrapper results collected — no pending author task

Original `PI-ZAI-WRAPPER-CREATE-REVIEW-20261015-01`: report hash `73d5b207e045758c9c1092bbc118c6ec2f7f72dae23c27048fec7c0a0448f5ad`, three source/test/log artifact hashes match; PM log31 tests OK. Deadline residual caused targeted correction, not replay.

`PI-ZAI-WRAPPER-DEADLINE-CORRECTION-20261015-01`: **completed**, report local/remote/pointer hash `08b0bb2fa476c8c04c4cd32491afed605205a4aea7e2063888586e909ce63be2`, pointer reread stable. R3 source/test/log three hashes verified, files preserved under docs/evidence/d0/zai-wrapper-staged-r3/. PM reports34 offline tests OK and main-thread deadline join with unknown-on-timeout/no late writes. These are producer-tested claims, no local execution or live endpoint proof. Staged only; installation/native allow rule/Z.ai inference/Batch A still unapproved. API public data-policy clauses checked; exact Coding Plan coverage unresolved.

Both bounded detached collectors saw terminal and exit; do not restart them or claim permanent watching. No pending Pi-requested model job known; PM's SO work remains unrelated.

## Refresh activation and exact next action

Request **PI-LOCAL-ASYNC-ACTIVATE-REFRESH-20261015-01**, pointer `/Users/user/VSCode/anjir/.devrun/pi-outbox/PI-LOCAL-ASYNC-ACTIVATE-REFRESH-20261015-01.md`. Consult dynamic control state for actual delivery. PM uses its existing verified VPS pi-send only after source final stop/no pending tools,>=60s unchanged history, exact single target/idle empty pane and current activation-manifest digest. Send exactly one `/new`, preserve/set/check `openai/gpt-6.1-sol`, then bounded bootstrap. No new controller/settings installation, no classifier bypass, no replay of old GO. Native denial is a real gate, not grounds for a direct injection workaround.

Fresh Pi must validate `LOCAL-ASYNC-ACTIVATION-MANIFEST.json`, confirm Sol and distinct session ID, check actual registered/callable tools independently (not infer from file presence), and retrieve this exact lifecycle outbox terminal report/hash. If local tools are present, call `local_async_job` list (no inference) and use a one-shot exact-ID read or `local_outbox_watch` for existing pending requests; do not duplicate a still-active collector. No paid worker pilot merely to demonstrate delegation. Continue already-authorized preparation without confirmation; stop only at a genuine missing user/native gate.

Root rules plus this packet/latest delta supersede stale bootstrap statements that local setup still needs user approval. The previous source wrap/manifest remains a historical baseline; this activation manifest binds the current source/tooling. Preserve user-owned analysis and Git state; no product/Git effects.
