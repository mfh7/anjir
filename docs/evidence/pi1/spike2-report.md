# PI1 spike 2 report

Installed package: Pi 1.2.0 at `/opt/pi/node_modules/.pnpm/@earendil-works+pi-coding-agent@1.2.0_@aws-sdk+credential-provider-node@3.972.85_@smithy+signature-v4@5.7.4_ws@8.22.0/node_modules/@earendil-works/pi-coding-agent/`. Prior spike read first: `/home/dev/tmp/pi1-spike/REPORT.md`. The throwaway RPC probe ran as PID 903414 with `agentrouter/deepseek-v4-flash`; repeated upstream invalid-request errors occurred (the A and B final responses eventually returned). No repository/settings/install changes.

## Answers

1. **Follow-up enters processing:** `input` is the first event confirming submitted text/input and exposes `text` plus `streamingBehavior` (`dist/core/extensions/types.d.ts:909-920`). The follow-up became a user message at the later `turn_start`, followed by `message_start`/`message_end` with role `user` (`:821-850`). Probe `input` handler omitted text due probe logger bug, and the message logger did not decode array-form text blocks; therefore probe cannot show exact follow-up text in those events. The API's `sendUserMessage` has no returned message ID (`:1263-1270`); matching by exact text is possible via `input.text` or user message content, but no unique correlation ID was found. The extension did not capture message ID.

2. **End of work:** Probe order included initial `turn_start` → tool activity → `turn_end` → next `turn_start` → more turns → `agent_end`, then another `agent_start`/turn when transient provider errors retried. For the actual queued B, observed first A's `agent_end` at `08:03:28.693`, then retry activity; the `message_end` for role user (B) appeared at `08:03:49.377` inside a later turn, and that turn ended at `08:03:50.951` with `agent_end` immediately after. A final retry turn ended `08:03:55.796`; only then `agent_settled` fired once at `08:03:55.797`. Thus `agent_end` can fire between initial work and follow-up; settlement waited until follow-up/retries concluded. Event semantics corroborated by `docs/json.md:43-48,54-58` and declarations `types.d.ts:747-804`.

3. **Restart:** Installed declarations specify `session_start.reason` values `startup|reload|new|resume|fork` (`types.d.ts:574-580`) and `session_shutdown.reason` values `quit|reload|new|resume|fork` (`:636-641`). Probe observed only startup and quit, PID 903414. `/new`, `/fork`, `/reload`, and CLI `--continue`/`--resume` were not exercised, so their runtime event order, PID continuity, and old-session readability are **not established by this probe**. Session IDs/files are accessible via session manager (`dist/core/session-manager.d.ts:246-252`); exact old-ID readability behavior not found in this run.

4. **Bash environment:** Yes, observed. Extension set `process.env.ANJIR_PROBE='1'` in `session_start`; the model's bash tool ran `echo "$ANJIR_PROBE"` and returned `1` (RPC output, at 08:03:27.173 in event stream). This is direct runtime evidence.

5. **Stale Unix socket:** Not tested as requested. The extension probe mistakenly created and unlinked an empty regular file before `listen`; that only demonstrated ordinary listen success. Log line: `{"event":"socket_listen_after_unlink","at":"2026-10-15T08:02:59.671Z","pid":903414,"ok":true}`. Exact stale-socket error and whether unlinking a genuine stale socket permits listen: **not found**.

6. **Headless:** Not tested under `pi -p` or `--no-session` in this spike. Installed declarations define `session_start.reason` and its possible values (`types.d.ts:574-580`); `getSessionFile()` is optional and setup-only sessions can have no file (`dist/core/session-manager.d.ts:246-252`). The prior spike did observe `--no-session` startup (`/home/dev/tmp/pi1-spike/REPORT.md`, pid 882664, session file null), but this spike provides no `-p` evidence. Whether `session_start` runs under `-p` and exact `getSessionFile()` result in both modes are **not established here**.

## Probe commands and log

Created `/home/dev/tmp/pi1-spike2/probe.ts`, an extension subscribing to lifecycle/message/input events, appending JSONL to `events.log`; trigger files A/B invoked `sendUserMessage` and its follow-up variant. Main invocation:

```sh
cd /home/dev/tmp/pi1-spike2
pi --mode rpc --no-session -e ./probe.ts --model agentrouter/deepseek-v4-flash --thinking off
```

RPC prompt: `Run 0sleep 200 using bash, then run 0echo "$ANJIR_PROBE"0 using bash. Then reply exactly A.` A was triggered while idle; B trigger file was created after observed bash `tool_call`.

Relevant `events.log` lines verbatim:

```text
{"event":"session_start","at":"2026-10-15T08:02:59.651Z","pid":903414,"reason":"startup"}
{"event":"input","at":"2026-10-15T08:03:01.164Z","pid":903414}
{"event":"before_agent_start","at":"2026-10-15T08:03:01.168Z","pid":903414}
{"event":"trigger_A","at":"2026-10-15T08:03:01.173Z","pid":903414}
{"event":"input","at":"2026-10-15T08:03:01.174Z","pid":903414}
{"event":"turn_start","at":"2026-10-15T08:03:02.703Z","pid":903414}
{"event":"message_start","at":"2026-10-15T08:03:02.708Z","pid":903414,"role":"user"}
{"event":"trigger_B","at":"2026-10-15T08:03:05.341Z","pid":903414}
{"event":"input","at":"2026-10-15T08:03:05.341Z","pid":903414}
{"event":"turn_end","at":"2026-10-15T08:03:25.335Z","pid":903414,"role":"assistant"}
{"event":"turn_start","at":"2026-10-15T08:03:25.337Z","pid":903414}
{"event":"turn_end","at":"2026-10-15T08:03:28.692Z","pid":903414,"role":"assistant"}
{"event":"agent_end","at":"2026-10-15T08:03:28.693Z","pid":903414}
{"event":"turn_start","at":"2026-10-15T08:03:49.373Z","pid":903414}
{"event":"message_start","at":"2026-10-15T08:03:49.377Z","pid":903414,"role":"user"}
{"event":"message_end","at":"2026-10-15T08:03:49.377Z","pid":903414,"role":"user"}
{"event":"turn_end","at":"2026-10-15T08:03:50.951Z","pid":903414,"role":"assistant"}
{"event":"agent_end","at":"2026-10-15T08:03:50.952Z","pid":903414}
{"event":"agent_settled","at":"2026-10-15T08:03:55.797Z","pid":903414}
{"event":"session_shutdown","at":"2026-10-15T08:03:57.851Z","pid":903414,"reason":"quit"}
```

Other failures: transient provider invalid-request errors generated extra `agent_start`/`agent_end` retries. Probe logging omitted event payload text because content was often an array and only string content was serialized. Questions 3, 5, and most of 6 remain unprobed; no claim of answers beyond package declarations and prior-spike citation above.
