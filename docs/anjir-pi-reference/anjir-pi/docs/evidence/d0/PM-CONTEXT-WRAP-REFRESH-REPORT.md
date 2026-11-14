# PI-CONTEXT-WRAP-REFRESH-SIM-20261015-01 — pm reply (2026-10-15 06:56 WIB), facts vs suggestions

## Verified facts
1. CC pm refresh rule: `docs/process.md` line 78. Opus pm refreshes at 20%, Atria at 70%, at the next task/slice boundary, unprompted. Source of % = `anjir context` (reads the session's own usage; `/context` not used). With an active background job the pm waits, records the result, then refreshes. Command: `anjir refresh` in the foreground; it refuses while a background job of the session runs; `--wait` waits and adds the jobs to the handoff. `anjir gate` refuses the pm at 50% (Opus) until handover.
2. Older manual sequence (memory, 2026-09-30): `anjir wrap --title ...` (writes the handoff) -> `anjir handover --seat pm --model opus --permission-mode auto` (offer) -> relay script in a private tmux window: `/exit` to the old pane, wait for the shell, start `claude --model opus --permission-mode auto '<prompt>'`.
3. Resume instruction: the successor is launched with the prompt "Run anjir whoami, then run anjir handover accept --seat pm, then continue as pm from the handoff it prints" (this session's own launch command, seen in `ps`). `handover accept` moves seat pm to the new session and prints the handoff; the SessionStart hook also injects the latest handoff.
4. Stale old coordinator: after `handover accept` the seat belongs to the new session; `anjir status` shows each session alive/dead and the seat holder.
5. Pi /new as tested: only on the LOCAL mini pane (`claude:1.4`) via `~/.claude/scripts/pi-send "<one line>"`, which types one line + Enter into the only local tmux pane whose shell has a child `pi` (refuses on 0 or >1). Sequence used: `/new`, `/model <provider/model>`, an extra Enter, check the statusline. Never two Ctrl+D (closed the pane once). Raw `tmux send-keys` from the pm is blocked by the auto-mode classifier.
6. Pi context %: the interactive Pi statusline shows it (e.g. `22.3%/1.0M`); headless `pi -p --mode json` gives `usage` per `message_end`.

## Not available (capability gap)
- No installed, supported way from the pm to send `/new` to the VPS Pi session `01a13516-0fa0-76b9-be7e-083f59e68aa0`. pi-send only sees local tmux panes.

## In-flight safeguards that exist
- pm outbox (`~/VSCode/anjir/.devrun/pi-outbox/`) is a file, so a pending/terminal status survives a pm refresh; the new pm reads memory `reference_pi_outbox`.
- `anjir refresh` refuses with active pm background jobs.

## Suggestions only (not built, not approved)
- Pi side: a Pi-local wrap file (decisions/blockers/next step + hash) written before `/new`, and a first message after `/new` that reads it; trigger from the Pi statusline %. Your 40%/45% plan with a reserved wrap budget and a synthetic dry run fits this; it needs the user's OK for any controller on the VPS.
