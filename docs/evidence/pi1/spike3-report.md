# PI1 spike 3 report

Pi 1.2.0, throwaway directory only. `events.log` is JSONL and every probe begins with `{"probe":"…"}`. The logger records full `input.text`, source and streaming behavior; for every message start/end it records role, `typeof content`, block types, and joined text. Model: `agentrouter/deepseek-v4-flash`. Provider retries occurred, but only the five requested prompt runs plus the two print invocations were attempted.

Relevant installed-package contract: `input` is fired before agent processing and has text/source/streaming behavior (`dist/core/extensions/types.d.ts:907-920`); `sendUserMessage` always triggers a turn and `deliverAs` queues while streaming (`:1263-1270`); user/assistant/tool events are documented at `:821-850`; settlement waits for queued continuation (`:796-804`).

## 1. Idle delivery — run

Order: `session_start`, send, `input`, `agent_start`, `turn_start`, system start/end, user start/end, then provider retry activity. Exact user text was `Reply exactly IDLE-1.` and its shape was `typeof content === "object"`, blocks `["text"]`.

Verbatim (`events.log:4,9-10`):
```text
{"event":"input","at":"2026-10-15T09:35:18.872Z","pid":914643,"sessionId":"01a13eea-7ea2-758c-9fa7-44bdc910023f","text":"Reply exactly IDLE-1.","source":"extension"}
{"event":"message_start","at":"2026-10-15T09:35:21.671Z","pid":914643,"sessionId":"01a13eea-7ea2-758c-9fa7-44bdc910023f","role":"user","contentType":"object","blockTypes":["text"],"text":"Reply exactly IDLE-1."}
{"event":"message_end","at":"2026-10-15T09:35:21.671Z","pid":914643,"sessionId":"01a13eea-7ea2-758c-9fa7-44bdc910023f","role":"user","contentType":"object","blockTypes":["text"],"text":"Reply exactly IDLE-1."}
```

## 2. One busy follow-up — not run

The dedicated run did not reach `sleep 20`; it retried empty provider responses and therefore the extension never issued `FU-1` (no matching `input`). Thus there is no probe answer for whether it received its own user message. It was not inferred from declarations.

## 3. Two distinct queued follow-ups — run

They were not merged. During the shell sleep, two inputs arrived in send order (`FU-2`, then `FU-3`), each with `source:"extension"` and `streamingBehavior:"followUp"` (`events.log:70-73`). Each later received its own user start/end, also in that order (`:95-96`, `:105-106`), object content with one text block.

```text
{"event":"input","at":"2026-10-15T09:41:42.640Z","pid":915869,"sessionId":"01a13ef0-4b93-72c6-bc63-f03013833b73","text":"Reply exactly FU-2.","source":"extension","streamingBehavior":"followUp"}
{"event":"input","at":"2026-10-15T09:41:42.640Z","pid":915869,"sessionId":"01a13ef0-4b93-72c6-bc63-f03013833b73","text":"Reply exactly FU-3.","source":"extension","streamingBehavior":"followUp"}
{"event":"message_start","at":"2026-10-15T09:42:22.504Z","pid":915869,"sessionId":"01a13ef0-4b93-72c6-bc63-f03013833b73","role":"user","contentType":"object","blockTypes":["text"],"text":"Reply exactly FU-2."}
{"event":"message_start","at":"2026-10-15T09:42:27.466Z","pid":915869,"sessionId":"01a13ef0-4b93-72c6-bc63-f03013833b73","role":"user","contentType":"object","blockTypes":["text"],"text":"Reply exactly FU-3."}
```

## 4. Two identical queued follow-ups — run

Two separate user messages were produced (`events.log:150-151`, `160-161`), both text-identical. They are distinguishable only by their ordered message events/timestamps (no message id was logged/exposed).

```text
{"event":"message_start","at":"2026-10-15T09:43:15.713Z","pid":916167,"sessionId":"01a13ef1-229e-72b5-97cc-d21b6be5635d","role":"user","contentType":"object","blockTypes":["text"],"text":"Reply exactly SAME."}
{"event":"message_end","at":"2026-10-15T09:43:15.713Z","pid":916167,"sessionId":"01a13ef1-229e-72b5-97cc-d21b6be5635d","role":"user","contentType":"object","blockTypes":["text"],"text":"Reply exactly SAME."}
{"event":"message_start","at":"2026-10-15T09:43:20.620Z","pid":916167,"sessionId":"01a13ef1-229e-72b5-97cc-d21b6be5635d","role":"user","contentType":"object","blockTypes":["text"],"text":"Reply exactly SAME."}
```

## 5. Multi-line — run

Yes: both `input` and later user start/end retain the exact three-line byte sequence, including the blank line (`events.log:180,192-193`). Shape: object, `["text"]`.

```text
{"event":"input","at":"2026-10-15T09:43:32.987Z","pid":916442,"sessionId":"01a13ef1-f954-741e-8eb8-556473ec3786","text":"[anjir conv=x msg_id=m-1 from=a]\ninstruction line\n\nReply exactly ML.","source":"extension","streamingBehavior":"followUp"}
{"event":"message_start","at":"2026-10-15T09:43:57.401Z","pid":916442,"sessionId":"01a13ef1-f954-741e-8eb8-556473ec3786","role":"user","contentType":"object","blockTypes":["text"],"text":"[anjir conv=x msg_id=m-1 from=a]\ninstruction line\n\nReply exactly ML."}
```

## 6. Spike-2 three inputs/two user messages

New evidence proves a streaming follow-up is logged immediately as `input` but materializes later as a user message (Q3: inputs at `events.log:71,73`, user messages at `:95,105`). It does **not** prove which of spike-2’s three inputs was absent from its two user-message observations because spike-2 omitted all input text and array text. The most supportable explanation is its initial RPC prompt plus extension A/B timing: one input was received before the observed first turn and was combined/otherwise not separately observable by that defective logger; B was later observable. It is not valid to claim a text-to-message mapping for spike-2 from its data.

## 7. TUI restart — run

A throwaway tmux session ran `/new`, `/reload`, quit, then a new tmux process ran `pi --continue`. Events (`events.log:214-221`): startup PID 916834/id `...38a7`; shutdown `new`; start `new` same PID/new id `...42ea`; shutdown `reload`; start `reload` same PID/same id; shutdown quit; `--continue` started PID 917247/id `...6b7f` with observed reason `startup`, then quit. All had `mode:"tui", hasUI:true`. `getSessionFile()` was undefined in these no-message TUI sessions, so the logger has no `sessionFile` property. Session lifecycle reasons are defined at package `types.d.ts:574-580,636-641`.

## 8. Genuine stale socket — run

```text
{"event":"socket_listen_stale_error","at":"2026-10-15T09:45:52.853Z","pid":917415,"code":"EADDRINUSE","message":"listen EADDRINUSE: address already in use /home/dev/tmp/pi1-spike3/s.sock"}
{"event":"socket_connect_stale_error","at":"2026-10-15T09:45:52.854Z","pid":917415,"code":"ECONNREFUSED","message":"connect ECONNREFUSED /home/dev/tmp/pi1-spike3/s.sock"}
{"event":"socket_unlink","at":"2026-10-15T09:45:52.854Z","pid":917415,"ok":true}
{"event":"socket_listen_after_unlink","at":"2026-10-15T09:45:52.854Z","pid":917415,"ok":true}
```
(`events.log:224-227`.)

## 9. Headless — run

Both exact `pi -p` commands fired `session_start`, `reason:"startup"`, `mode:"print"`, `hasUI:false`. With `--no-session`, `getSessionFile()` was undefined (`events.log:229`); with `--session-dir …/sess`, it was `/home/dev/tmp/pi1-spike3/sess/2026-10-15T09-46-19-850Z_01a13ef4-9949-709d-9dfc-ee46e44bc248.jsonl` (`:243`).

Commands used: `pi --mode rpc --no-session -e ./probe.ts --model agentrouter/deepseek-v4-flash --thinking off`; TUI in throwaway tmux with `--session-dir ./sess`; and the two brief-specified `pi -p` commands. Socket child/listener used Node `net` and `kill -9`.
