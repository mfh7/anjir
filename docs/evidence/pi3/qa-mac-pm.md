# PI3 hands-on, Mac (pm-captured evidence, 2026-10-17 13:44 - 13:54 WIB)

Authorization: user 2026-10-17 13:43 WIB, standing rule for contained hands-on QA ("ngga perlu tanya, saya selalu siapkan pane kosong, tinggal anda pakai, kalaupun ngga ada pane kosong kan anda bisa buat, kenapa butuh saya?"), answer to the pm's question of a pane and an OK (plan Task 4 Step 3). Panes: the user's empty pane `%22` (`claude:1.2`) for Pi-A and a pane `%42` the pm split from it for Pi-B (closed by the pm at the end).

Setup: Pi 1.3.0, both sessions `pi -e <clone>/pi-extension/anjir.ts --model kenari/deepseek-v4-1-flash --exclude-tools 'mcp__*'` (one-session load, no install, no Pi settings change), started with `ANJIR_PI_HOME=~/.anjir-pi3qa`, `ANJIR_DB=<scratchpad>/qa-pi3/home/state.db` and the shim `qa-pi3/bin/anjir` (branch `pi3` at `b9a292a`, code = `654a0d3`) first on `PATH`; `roster.toml` beside the DB = `roster.example.toml`; cwd a clone of `pi3` (project id `73883338a8`). Every pm command is captured with a timestamp by `cap` in `.devrun/pi3/facts/qa-mac/capture.md`; lines typed into a Pi pane are recorded there before typing, except steps A and B (late record, see observation 1). Raw files in `.devrun/pi3/facts/qa-mac/`: `capture.md`, `pi-<session>/` (`events.jsonl`, `facts.json`, `session.jsonl` = the Pi transcript) for Pi-A `01a1489b-6ac6…` and Pi-B `01a1489b-6aef…`, `pi-a-pane.txt`, `pi-b-pane.txt`, `state-dump.sql`, the shim and helpers.

| Step | Observation | Result |
| --- | --- | --- |
| A Pi-A `anjir register --name dev` | Pi-A holds seat `dev`; profile `head:dev#m-3875188cc1f9` `accepted`, `injected`, `turn_done`; event `profile_sent` `error: null` | pass |
| B Pi-B `anjir register --name pib` | session `pib` bound (no seat) | setup |
| C Pi-A `anjir handover --seat dev --backup pib --file <qa file>` | first try without `--file` refused (exit 2, no state change); C2 offer `h-96d29e743a03` `open`, backup `pib`; `watcher_started` | setup |
| D Pi-A quit (`/quit`; Ctrl-C twice did not quit) | Pi-A pid gone, socket removed; watcher check: `handover_notice` `sender_dead` recipient `pib` `ok: true`; row `sent`; `watcher_exited` `sender dead` | pass |
| D' notice on the wire | Pi-B `events.jsonl`: `[anjir notice msg_id=m-e5ceccb01c02 to=pib] ` `injected`, `turn_done`; transcript holds `[anjir notice msg_id=m-e5ceccb01c02 to=pib]\n(as backup for dev) sender of the dev offer is dead; …` | pass |
| E accepted notice | Pi-B accepted the offer itself (13:51:50, see observation 2); `handover_notice` `accepted` `ok: true`; Pi-B `events.jsonl` `m-423dcd713176` `turn_done`; profile `head:dev#m-bc31b26464d9` to Pi-B | pass |
| F normal message (`anjir send --new --conv qa3n --to pib --fyi …` from `qa-pm`, a registered fake Claude id) | `sent`; Pi-B `[anjir conv=qa3n msg_id=m-ffdd18f47e57 ` `injected`, `turn_done`; text in the transcript once | pass |
| timeout notice | void: the offer was accepted before 180 s | n/a |

pm observations (for QA to judge):
1. The before-typing record of steps A and B failed (the log variable was unset in that pm call); a late record follows at 13:47:15 with the exact typed lines; the Pi transcripts hold the typed user lines. One `anjir status` (13:45:19.393) ran without the shim and read the live `~/.anjir` state (read only; status runs no handover check).
2. Pi-B ran `anjir handover accept --seat dev` on its own after the sender_dead notice; the pm did not type it.
3. Pi-B noted that the `accepted` notice text ("you no longer hold dev") is written for the sender but went to the backup, now the holder, with the `(as backup for dev)` prefix; and the `handover_accepted` event names the Pi sender as `codex-8b61832aa2ff`. Both come from code older than PI3 (`anjirlib/core/handover.py:479`, handover rules extracted in `356a62b`); not checked further by the pm.
