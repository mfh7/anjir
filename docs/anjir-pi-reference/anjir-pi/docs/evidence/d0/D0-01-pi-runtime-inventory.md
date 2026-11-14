# D0-01 — Pi runtime inventory (partial)

Updated: 2026-10-13 · Status: **REVIEW / investigation with explicit pending dispositions**. This evidence is a read-only inventory plus no-token session and deterministic in-process fake-provider probes, not product acceptance, not a real-provider probe, and not an ANJIR worker-adapter test.

## Runtime and immutable source references

- Pi executable: `pi` at `/usr/local/bin/pi`, reports **1.2.0**.
- Claude Code executable: `claude` at `/usr/local/bin/claude`, reports **2.1.296**. Version discovery only; no CC invocation or provider activity was part of this probe.
- Node: **v24.21.0**.
- Superpowers pilot source: tag `v7.0.0`, commit `bb92a77741419a4ab5f06e711a283343f1ada0c3` in `/tmp/anjir-pi-superpowers-v7` (prior isolated pilot; no production installation).
- Pi API source: installed `@earendil-works/pi-coding-agent` **1.2.0** declarations/examples under `/opt/pi/node_modules/.pnpm/.../node_modules/@earendil-works/pi-coding-agent`. The versioned install and declarations were inspected locally; the full transitive lockfile/source provenance is not yet captured here.

## Declaration-backed findings

- `createAgentSession` accepts explicit `cwd`, `agentDir`, `ModelRuntime`, `model`, `tools`, `excludeTools`, `resourceLoader`, `sessionManager`, and `sessionStartEvent`. The `tools` option can be an allowlist; `noTools: "all"` disables tools. An in-memory `SessionManager` is available.
- `AgentSession` exposes `subscribe`, `prompt`, `sendUserMessage`, `abort`, `waitForIdle`, `dispose`, `isStreaming`, and `isIdle`. `prompt()` resolves `Promise<void>`; it is not a success/failure result. The typed session events distinguish `agent_end` (including `willRetry`) from `agent_settled` (including `aborted`). Therefore neither prompt promise resolution nor `agent_end` alone should be interpreted as successful task completion; the adapter must inspect the final message/outcome and correlate lifecycle events.
- Prompt submission can throw if no model or API key is available (when not streaming). Agent/tool failures, retries and cancellation are represented through separate events and message/tool outcomes. Exact adapter mapping and fail-before-start behavior still need controlled probes.
- `DefaultResourceLoader` supports explicit additional extension/skill/prompt paths, inline `extensionFactories`, and controls to disable discovery. Skills and prompts are separately discoverable resources. `session.bindExtensions()` binds an extension runtime; SDK examples demonstrate `session.subscribe()` and disposal.
- Extension `input` handlers see raw input before prompt-template expansion; a slash command with the same name may consume input. Prompt templates expand before model input. Skill command expansion is supported by Pi. An ANJIR adapter must not equate raw editor input with a worker task or infer successful handling solely from prompt submission.
- Built-in tools and custom tools can be restricted via session options. Pi exports typed tool definitions and truncation helpers. This is not a containment guarantee: no sandbox boundary was established by this inventory.
- Pi SDK can use custom `ModelRuntime` auth paths; `refreshOnCreate: false`, `allowModelNetwork: false`, temporary `agentDir`, and in-memory session manager allow isolated no-network setup. Real-provider auth, transport behavior and provider errors are not validated here.

## No-live-token SDK probes

Executed inline Node scripts against the installed Pi 1.2.0 package with:

- `ModelRuntime.create({ authPath: '/tmp/anjir-pi-no-token-probe/agent/auth.json', modelsPath: null, refreshOnCreate: false, allowModelNetwork: false })`;
- temporary cwd and agent directory under `/tmp/anjir-pi-no-token-probe`;
- `SettingsManager.inMemory()`, `SessionManager.inMemory()`, `DefaultResourceLoader` with extensions/skills/prompts/themes/context files disabled, and `noTools: 'all'`;
- a second run added one inline extension factory listening for `session_start`, then called `session.bindExtensions({})`.

Observed in the initial no-token session/extension probe: session creation/disposal succeeded; zero available authenticated models, no model request, no session file, no active tools, no context usage; inline extension loaded and its `session_start` callback fired. The SDK's generated session IDs are intentionally omitted.

A second fake-model probe registered a native in-process `ModelRuntime` provider. Its stream implementation returned fixed events/messages and performed no network I/O. The fake fixture reported zero usage/cost and used only `SessionManager.inMemory()`. Separate runs exercised a custom tool and extension input handling.

- Normal response: `prompt()` resolved; transcript ended with assistant `stopReason: "stop"` and fixture text `FAKE_OK`; lifecycle ended `agent_end(willRetry=false)` then `agent_settled(aborted=false)`; `isIdle` was true.
- Provider error: fake stream returned an assistant error message with `stopReason: "error"`; `prompt()` resolved, lifecycle still ended `agent_end(willRetry=false)` then `agent_settled(aborted=false)`. Thus a resolved `prompt()` is not a task success signal; the adapter must inspect the terminal assistant stop reason/error.
- Abort: when the fake stream honored cancellation, `session.abort()` produced assistant `stopReason: "aborted"`; terminal lifecycle included `agent_settled(aborted=true)` and returned to idle. A separate deliberately non-cooperative fake stream ignored abort and later returned `stopReason: "stop"` with text `LATE_SUCCESS`; Pi still emitted `agent_settled(aborted=true)`. Adapter outcome must reconcile the run-level abort flag with a late successful-looking assistant message, rather than treating that message alone as completion.
- Disposal during active run: called `session.dispose()` after the fake provider started but before it returned, then released its late successful response. `prompt()` resolved and the session message array contained a terminal-looking assistant `stop` response, but the observer event list ended at `message_start`; it received no final assistant `message_end`, `agent_end`, or `agent_settled`. `session.isIdle` read true after disposal. Therefore disposal is not a completion signal; disconnecting before result reconciliation can hide lifecycle completion from subscribers. Adapter must retain observation until terminal correlation, and only then dispose (or document an explicit forced-abandon outcome).
- Pre-start missing auth: with the selected fake model but no registered/authenticated provider, `prompt()` rejected with `No API key found for anjir-fake`; no `agent_start`, `agent_end`, or `agent_settled` events were observed. The adapter must normalize exceptions/rejections that occur before an agent run starts.
- Tool call/result: the fake provider emitted a tool call and then a final response; Pi executed the registered `fake_echo` once, persisted a `toolResult` with matching call ID/name/content and `isError: false`, then emitted the follow-up assistant response. Observed lifecycle order included `tool_execution_start`, `tool_execution_end(isError=false)`, `agent_end`, `agent_settled(aborted=false)`; the session returned idle.
- Tool failure result: a fake tool returned `{ content: [{type:"text", text:"FAKE_TOOL_ERROR"}], details:{code:"FAKE"}, isError:true }`. Pi's `tool_execution_end` included `isError:true` and that result; the transcript's `toolResult` preserved `toolCallId`, `toolName`, content, details and `isError:true`. A separate fake tool threw `Error("FAKE_THROW_SECRET")`; Pi converted it to a toolResult with `isError:true`, the error text in content, empty details, matching tool call ID, and the session returned idle. This is distinct from provider-level assistant failure.
- Input interception: an inline extension `input` handler returned `{ action: "handled" }`; `session.prompt()` resolved, but there were no provider calls, agent lifecycle events, or user/assistant transcript messages. The handler received the raw input with source `interactive`. A caller cannot assume `prompt()` resolution means input reached the model.
- Follow-up queue: while a fake stream for `FIRST` was held open, `session.prompt("SECOND", { streamingBehavior: "followUp" })` queued one follow-up (`pendingMessageCount: 1`). Completing the first stream caused a second fake-model request; both user messages and corresponding responses appeared in transcript order, queue count returned to zero, and session settled idle.
- Steering queue: while `FIRST` was active, `session.prompt("STEERED", { streamingBehavior: "steer" })` queued one steering message. The second fake-model request included both `FIRST` and `STEERED` in context; the user message was persisted, queue count returned to zero, and the agent emitted one end/settled lifecycle after both responses.
- Skill discovery/expansion: an ephemeral `SKILL.md` under `/tmp` was discovered through `additionalSkillPaths`; `session.prompt("/skill:fake-skill ARG")` reached the fake provider with the skill wrapper/body expanded and `ARG` preserved. A second fixture referenced `references/guide.md`; the provider received the SKILL.md body and a relative-reference base-directory note, but not the referenced file's `REF_SENTINEL_ONLY` content. Pi does not automatically inline referenced files; the agent must load them through an available file tool. This did not re-probe Superpowers package discovery (already tested separately).
- Prompt-template expansion: an ephemeral `fake-template.md` was discovered via `additionalPromptTemplatePaths`; `/fake-template API` reached the fake provider as `PROMPT_BODY API` (argument substitution confirmed).
- Project trust: an ephemeral project `.pi/skills` fixture was reloaded twice with explicit `resolveProjectTrust` decisions. `false` loaded no project skill; `true` loaded `trust-skill`. This verifies resource loading policy only, not a security sandbox or protection against other project instructions.
- Retry: with in-memory retry settings (`maxRetries: 1`, `baseDelayMs: 1`), the fake provider returned one `HTTP 429 rate limit` error then a normal response. Pi emitted `agent_end(willRetry=true)`, `auto_retry_start(attempt=1)`, `auto_retry_end(success=true)`, then another `agent_end(willRetry=false)` and final `agent_settled(aborted=false)`. Two fake requests occurred; final assistant message had `stopReason: "stop"` and fixture text `RETRIED_OK`.
- Truncation/recovery: used Pi's Bash tool with a fake `BashOperations.exec` (no process/shell execution) to emit 9,000 lines / 133,890 bytes. Pi returned a non-error `toolResult` with the last 2,000 lines, `details.truncation` (`truncatedBy: "lines"`, full line/byte counts), and a full-output temp-file path. The fake provider then issued Pi's `read` tool against that path with a late offset; it successfully returned late lines and a continuation offset, and the session settled with assistant `stop` / idle. The test demonstrated partial tool-output recovery, not rereading every line or ANJIR transport of these details. Pi's `output-files.js` creates OS-temp files with mode `0600`; `OutputAccumulator.closeTempFile()` closes the stream but these inspected paths contain no deletion/retention policy. The test-created temp artifacts were manually removed after inspection.

All fake-model cases were offline and used temporary `/tmp` cwd/agent directories with in-memory sessions/settings. No provider request was possible in the fixtures. No actual ANJIR worker integration was available.

## Capability status matrix

| Capability / question | Status | Evidence or remaining work |
|---|---|---|
| Pi/CC executable versions | PASS (discovery only) | Versions above; CC invocation/auth behavior not tested. |
| SDK session construction / in-memory isolation | PASS (probe scope) | No-token script above. |
| Extension registration and session-start binding | PASS (probe scope) | Inline extension observed after `bindExtensions`. |
| Resource discovery / skill and prompt semantics | PARTIAL PASS | Skill/prompt-template discovery and expansion, project trust yes/no loading, and reference-file behavior verified. Pi provides a base directory instruction but does not inline a referenced file; full trust threat boundary remains untested. |
| Prompt interception / command consumption | PARTIAL PASS | Extension input handler returning `handled` prevented provider and transcript activity while `prompt()` resolved; prompt-template and skill expansion are observed, but extension command consumption and full interaction ordering are not exhaustively probed. |
| `agent_end` vs `agent_settled`, basic success/error/abort classification | PARTIAL PASS | Offline fake native provider observed normal stop, provider error, abort, retry, tool result and steering; successful `prompt()` resolution occurred for provider error too. Other edge ordering remains. |
| Pre-start failure / thrown prompt behavior | PARTIAL PASS | Missing-auth fake model caused prompt rejection before any agent lifecycle event; normalize rejection in adapter. Missing-model, extension preflight and other startup failures remain. |
| Tool result error schema / output truncation and recovery | PARTIAL PASS | Normal, declared-error and thrown-error tool results observed. Fake Bash tool produced truncated output plus metadata/path; Pi `read` retrieved a late range successfully. Full recovery lifecycle, retention/cleanup, and ANJIR event mapping remain unverified. |
| Cancellation, disposal, queued work, late result | PARTIAL PASS | Fake abort and follow-up/steering queues returned idle; non-cooperative late `stop` response still ended with `agent_settled(aborted=true)`. Active `dispose()` disconnected before final lifecycle events and obscured completion; do not treat disposal/idle alone as terminal success. |
| Real-provider requirements/behavior | NOT TESTED | Requires explicit model/cost authorization and isolated fixture. |
| ANJIR worker adapter | NOT AVAILABLE | Current test is a Pi CLI/SDK capability probe only, not a worker adapter. |

## Remaining fake-probe work

Remaining source/evidence gaps include exact transitive package provenance, complete project-trust threat boundary, and output-temp retention/cleanup semantics. Preserve active-dispose as a negative case: subscribers must not be disposed before terminal result reconciliation. Do not infer ANJIR worker behavior; no worker adapter exists yet. Preserve exact terminal assistant `stopReason`/`errorMessage`, tool result `isError`/content, event order, session idle/disposal state, and usage. These remaining checks must stay local/in-memory and must not substitute a live provider call.

## Local investigation supplement

[LOCAL-PROBES](LOCAL-PROBES.md) adds installed manifest/virtual-store lock fingerprints, output-file mode probe and scoped cleanup source search. Root lockfile EACCES is recorded without escalation; full transitive installed-content integrity remains unverified, not a reason to invent provenance. Required output should be promoted to validated ANJIR-owned artifacts rather than depending on Pi temp retention. [Gap dispositions and test map](D0-dispositions-and-test-map.md) proposes normalized outcomes, cancellation/quarantine and explicit loadout controls; real adapter/provider tests stay at their later gates. Investigation is submitted for review, not runtime acceptance.

## Limits

This is a partial inventory. It does not establish end-to-end worker semantics, an API contract, isolation/containment, full CC compatibility, product acceptance, or F0 authorization. Continue D0-01 until the fake probe and source/version evidence are complete; report unsupported behavior as pending/unverified.
