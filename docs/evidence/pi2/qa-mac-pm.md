# PI2 hands-on, Mac (pm-captured evidence, 2026-10-16 23:49 - 2026-10-17 00:06 WIB)

User OK 2026-10-16 23:47 WIB, answer to the pm's QA proposal (one live Pi session in the user's tmux pane, `pi -e <pi2 worktree>/pi-extension/anjir.ts`, branch `pi2` code through a PATH shim, isolated `ANJIR_DB` in the scratchpad, `ANJIR_PI_HOME=~/.anjir-pi2qa`): "qa di pane 2". Run in the user's tmux pane `%22` (`claude:1.2`).

Setup: Pi 1.3.0, `pi -e ~/work/worktrees/anjir/pi2/pi-extension/anjir.ts --model kenari/deepseek-v4-1-flash --exclude-tools 'mcp__*'` (one-session load, no install, no Pi settings change). `anjir` = branch `pi2` code at `5f0e017` (code = `1898433`) through the shim `qa-bin/anjir` (exports `ANJIR_DB=<scratchpad>/qa-home/state.db`, `ANJIR_PI_HOME=~/.anjir-pi2qa`); `roster.toml` beside it = `roster.example.toml`. Pi cwd: a clone of the `pi2` worktree (same project id `73883338a8`). Every command is captured with a timestamp by `cap` (`.devrun/pi2/facts/qa-mac/capture.md`); every line the pm typed into the Pi pane is recorded there before it was typed. Raw files in `.devrun/pi2/facts/qa-mac/`: `capture.md`, `events.jsonl`, `facts.json`, `pi-session.jsonl` (Pi session `01a1459f-6c1a-74e9-8506-9727e3bb8218`), `pi-pane.txt`, `setup-miss-live-pi-dir.txt`.

| Step | Observation | Result |
| --- | --- | --- |
| A profile (`anjir register --name dev` in Pi) | `head:dev#m-c86e1d989bcd` `accepted` (delivered while the bash tool ran), `injected`, `turn_done`; event `profile_sent` `error: null`; status `seat=dev` | pass |
| B1 handoff written (`printf 'QA-PI2-HANDOFF-BODY for seat dev\n' \| anjir wrap --title 'pi2 qa handoff'` in Pi) | `w-aa5ce224dbb1` key `seat:dev@73883338a884b3926a86787b1629bbcd847e0b3f` `open` | setup |
| B2 profile + handoff (`anjir register --name dev` again) | profile `head:dev#m-0961623122fe` (id differs from step A) and handoff `head:dev@7388…#m-62bac51bae98`: `accepted`, `injected`, `turn_done` each; handoff `claimed`, event `handoff_claimed`; the body `QA-PI2-HANDOFF-BODY for seat dev` is in the Pi session transcript | pass |
| C notice via dead recipient (`anjir send --new --conv qn1 --to qa-dead …`) | send `failed` `not_alive` at once, so no watcher and no notice; not a notice path (setup choice of the pm, replaced by E) | n/a |
| E notice "seen, no reply" (`anjir send --new --conv qn2 --to qa-claude --deadline 1 …`; `qa-claude` = the pm Claude session registered in the isolated DB, did not answer) | watcher started; notice `m-83d9c1156884` (`m-3d2e10280415 qn2 qa-claude: seen, no reply`) `injected`, `turn_done`; event `notice_sent` `error: null` | pass |
| F notice "expired" under the rate limit | `notice_suppressed` at +57 s (pending 1); notice `m-3a14acba4c8f` (`… expired`) sent at +337 s (after `NOTICE_RATE` 300 s): `injected`, `turn_done`, `notice_sent` `error: null` | pass |
| G duplicate head id | the line `{"id":"head:dev#m-0961623122fe",…,"text":"…DUPLICATE-HEAD resend…"}` written to the endpoint socket: ack `{"ok":true,"id":"head:dev#m-0961623122fe"}`, events.jsonl 13 lines before and after, 0 occurrences of the text in the Pi transcript | pass |

Counts in the Pi transcript: `[anjir profile seat=dev]` 2, `[anjir handoff seat=dev@` 1, `[anjir notice msg_id=` 2.

pm observations (for QA to judge):
1. Setup miss: the first Pi start had `ANJIR_PI_HOME` only in the anjir shim, not in the Pi process, so the extension published its endpoint under the live default `~/.anjir/pi/01a1459e-efa4-75a0-b27e-82854f455f37/` (`facts.json`, empty `events.jsonl`; `~/.anjir/pi/` itself was created then). Pi was quit and restarted with `ANJIR_PI_HOME` exported; the stale row `pi-01a1459e` (liveness `?`) stays in the isolated DB. That directory is outside the agreed QA paths; its removal is asked of the user per path.
2. The pm Claude session (`qa-claude`) received `m-3d2e10280415` as a user turn and did not answer, on purpose.
