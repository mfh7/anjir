# PI1 AC15 hands-on, Mac (pm-captured evidence, 2026-10-16 13:18-13:23 WIB)

User OK 13:18 WIB (answer to the pm's AC15 proposal): "di tmux ini ada satu pane kosong, bisa dijalankan di situ biar saya lihat langsung". Run in the user's tmux pane `%22`, watched live.

Setup: Pi 1.3.0, `pi -e ~/work/worktrees/anjir/pi/pi-extension/anjir.ts --model kenari/deepseek-v4-1-flash --exclude-tools 'mcp__*'` (one-session load, no install, no Pi settings change). `anjir` = branch `pi` code at `f1a9505` through a PATH shim; isolated `ANJIR_DB` (scratchpad `qa-home/state.db`) and `ANJIR_PI_HOME=~/.anjir-pi1qa`; `~/.anjir` state untouched. Claude Code side: this pm session registered as `qa-claude` in the isolated DB. Pi cwd: a clone of the `pi` worktree (same project id). Raw files: `.devrun/pi1/facts/qa-ac15-mac/` (`events.jsonl`, `facts.json`, `pi-session.jsonl` = Pi session `01a1435f-8155-7404-beb3-c8be0b3bd20b`, `pi-pane.txt`, `anjir-status-log.txt`).

| Step (plan Task 6 Step 3) | Observation | Result |
| --- | --- | --- |
| 1 status | `pi-01a1435f-2  pi  alive model=kenari/deepseek-v4-1-flash (live)` | pass |
| 2 idle delivery | `m-f51c8455177d`: `anjir log` `busy`, then answered; records `injected` (no `accepted`) then `turn_done`; Pi ran `anjir send --conv qa1 --to qa-claude --reply-to m-f51c8455177d "pong idle"` (`m-4afc8b98db93`), which arrived in this Claude session as a user turn with no human relay | pass |
| 3 mid-turn | `m-72665df9e3ab` asked for `sleep 30` (idle: `injected`); deliveries during the run: `accepted` at send, `injected` at their user `message_start`, `turn_done` at `agent_settled`; `anjir log` `queued` then `seen` (`busy` window not caught by the pm's poll) | pass |
| m1 start-up delivery | `m-006a29784dfb` sent 60 ms after the idle-injected `m-72665df9e3ab` (run starting): `accepted`, `injected`, `turn_done`; no `unmatched` | pass (O2 case lands in the starting run) |
| 4 two queued follow-ups | A `m-dc2e7b194180`, B `m-73822264c561`: `accepted` A, `accepted` B, `injected` A, `injected` B (same order), `turn_done` for all at one `agent_settled` | pass |
| 4 unmatched | no pending delivery occurred; every delivered text injected (recorded per plan; deterministic pin stays AC25) | observed: none |
| 5 duplicate id | line `{"id":"m-73822264c561",...,"text":"DUPLICATE ..."}` written to the endpoint socket: ack `{"ok":true,"id":"m-73822264c561"}`, 0 new records, no user message with the text | pass |
| restart (extra) | `/quit` of an earlier session removed `anjir.sock`; facts left with the old endpoint (spec rev 3 dropped the "ended" marker) | as spec |

pm observations (for QA round 2 to judge):
1. Socket path length: with `ANJIR_PI_HOME` under the scratchpad (endpoint path > 104 bytes) Node listened, but Python `connect` failed `OSError('AF_UNIX path too long')`; `is_alive` raised `PiUnknownLiveness` and `status` showed `?` (fail-loud, not a false `dead`/`alive`). The default `~/.anjir/pi/<id>/anjir.sock` is about 75 bytes. Candidate: one line in the install notes/CHANGELOG (AC19) on the path limit.
2. The envelope's reply line names Claude (`anjir send`) and Codex (`outbox-write` / `[reply_to=...]`) only; the Pi model chose the Codex `[reply_to=...]` final-answer form for text-only acknowledgements, which anjir does not collect from Pi. `anjir send` through bash worked when asked.
