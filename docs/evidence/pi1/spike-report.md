# PI1 pre-spec spike report

Pi installed on VPS: `1.2.0` (`pi --version`). Evidence below is from `/opt/pi/node_modules/.pnpm/@earendil-works+pi-coding-agent@1.2.0_@aws-sdk+credential-provider-node@3.972.85_@smithy+signature-v4@5.7.4_ws@8.22.0/node_modules/@earendil-works/pi-coding-agent/`.

## Findings

1. **Session start/resume.** `pi.on("session_start", ...)`; its `reason` distinguishes `startup`, `reload`, `new`, `resume`, `fork` (`dist/core/extensions/types.d.ts:575-580`, registration at `:1189`). In the handler, read the ID and path via `ctx.sessionManager.getSessionId()` and `.getSessionFile()` (`dist/core/session-manager.d.ts:243-247`; readonly manager includes both at `:178`). File is optional and is `undefined` for an ephemeral `--no-session` session (the session persists only after messages; same file `:249-252`). PID is ordinary Node `process.pid` (not a Pi context getter; **not found** as an ExtensionContext field in `dist/core/extensions/types.d.ts:213-245`). Current model is `ctx.model` (`:226-227`), whose model object has `provider` and `id`; `undefined` is possible.

2. **Model changes.** Yes: `model_select`, with `model`, `previousModel`, and `source` (`dist/core/extensions/types.d.ts:883-890`, event subscription `:1222`). `ctx.model` is also a getter for the current model (`:226-227`).

3. **External turn trigger and running/compaction behavior.** Both APIs exist: `pi.sendUserMessage(content, { deliverAs? })` always triggers a user turn; `pi.sendMessage(customMessage, { triggerTurn?, deliverAs? })` can start a custom-message turn when idle (`dist/core/extensions/types.d.ts:1257-1270`). The requested `triggerTurn: true` API is present. On an already running turn, choose `deliverAs: "steer"` (delivered after current assistant turn/tool calls and before next model call) or `"followUp"` (after agent finishes); `sendMessage` additionally permits `"nextTurn"` (`docs/extensions.md:62-64,104`; declaration `types.d.ts:1257-1270`). Pi is considered busy during run startup, including compaction check and `before_agent_start`; messages then join the starting run. `ctx.isIdle()` reports this state and pending-message getter is available (`types.d.ts:235-244`). 1.2.0 specifically extends `before_agent_start` to idle `triggerTurn` custom-message runs and adds `messageType: "custom"`; handlers must distinguish them from user prompts. It also marks startup busy: `sendMessage` queues instead of attempting a second run; `sendUserMessage` needs `deliverAs` in that interval (`CHANGELOG.md:11,16-17`).

4. **Local endpoint / file watch.** Extensions are in-process with normal OS permissions (`docs/extensions.md:5`) and run TypeScript via Pi's `jiti` (`docs/extensions.md:14-25`), so an extension can use Node `net` (Unix socket server) or `fs.watch`; these specific Node APIs are **not documented/found** as Pi-specific APIs. Long-lived resources should start in `session_start` and be closed idempotently in `session_shutdown` (`docs/extensions.md:54-60`; shutdown event `types.d.ts:636-641`, registration `:1196`).

5. **Run local command.** Use `await pi.exec("anjir", ["register", ...], { cwd, timeout, signal })`; declaration is `types.d.ts:1279-1280`, options are `dist/core/exec.d.ts:7-14`. Default cwd is the Pi extension runtime's cwd; loader passes `options?.cwd ?? cwd` (`dist/core/extensions/loader.js:326-329`). Implementation uses `spawn` with `shell:false` and piped stdout/stderr (`dist/core/exec.js:10-16`). No `env` override is exposed (`ExecOptions` above), so Node child process inherits Pi's environment by default. This is not an explicit documented env feature; **custom env option not found**.

6. **RPC alternative.** `pi --mode rpc` is a viable message-delivery interface if anjir launches/owns a dedicated long-lived Pi child: stdin/stdout JSONL protocol supports `prompt` commands and streams run/session events (`docs/rpc.md:1-10,12-33`). A successful prompt command means accepted/queued/handled, not completed; continue reading events and wait for `agent_settled` if full settlement matters (`docs/rpc.md:58-71`). It is not a way to inject into an already-running interactive TUI process: RPC is a subprocess control mode, and the command stream controls that process; the docs describe no attach-to-existing-TUI facility (**not found**). Thus it can replace the adapter only if anjir owns the Pi process rather than integrating with an independently launched session.

7. **Mid-turn signal.** In live extension code, `ctx.isIdle()` is the getter/check; `false` means not idle/streaming, with `ctx.signal` also present while streaming (`types.d.ts:235-244`). Session JSONL does **not** have `turn_start`/`turn_end` entry types: session entries are persisted message/setup/compaction/etc. (`docs/session-format.md:43-62,97-103`). The lifecycle events are runtime events, not JSONL entries: `turn_start` and `turn_end` (`types.d.ts:821-835`; `docs/json.md:31-60`). `agent_end` can be followed by retry, compaction recovery, steering or follow-up; `agent_settled` means no automatic work remains (`docs/json.md:43-60`).

## Throwaway probe

Created `/home/dev/tmp/pi1-spike/probe.ts` (outside repository). Its `session_start` handler logs id, `getSessionFile()`, `process.pid`, `ctx.model.provider/id`, then polls for a trigger file; when found, removes it and calls `pi.sendUserMessage("Reply exactly OK.")`. Assistant final text and `agent_end` are logged. Started one TUI session with the cheap available `agentrouter/deepseek-v4-flash` model; external shell created the trigger once. No repo files/settings/installations changed.

Command (run in `/home/dev/tmp/pi1-spike`):

```sh
(sleep 2; touch TRIGGER; sleep 30; printf '\003') | timeout 45s script -q -c 'pi --no-session -e ./probe.ts --model agentrouter/deepseek-v4-flash --thinking off' terminal.out
```

Exact probe log output:

```text
{"event":"session_start","sessionId":"01a13de1-0b13-7326-8174-d64fcd10179d","sessionFile":null,"pid":882664,"provider":"agentrouter","model":"deepseek-v4-flash"}
{"event":"trigger_seen","at":"2026-10-15T04:45:22.736Z"}
{"event":"assistant_message_end","text":"OK"}
{"event":"agent_end"}
```

Terminal showed the injected user message `Reply exactly OK.` and assistant reply `OK`. The `sessionFile:null` result is expected for `--no-session`; the probe otherwise succeeded in one turn. `terminal.out` retains the raw terminal transcript (including control sequences).
