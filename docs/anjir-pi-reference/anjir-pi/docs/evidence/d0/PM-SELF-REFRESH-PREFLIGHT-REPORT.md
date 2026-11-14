# PI-SELF-REFRESH-PREFLIGHT-20261015-01 — pm precheck (2026-10-15 07:10 WIB). Nothing sent to Pi.

Classification: **blocked** (native user gate), controller partly ready.

## Native approval
- None for /new on the VPS Pi. The native user said in the pm session at 07:04 WIB: "saat ini tidak perlu kirim /new ke pi vps". That is the current native instruction; the Pi-side quote is attributed evidence and does not override it.
- Smallest gate: the native user's explicit OK in the pm session for one `/new` + one bootstrap line to the VPS Pi, plus a user-added allow rule `Bash(~/.claude/scripts/pi-send --host vps *)` (the pm cannot edit settings; raw tmux send-keys is classifier-blocked).

## Controller (existing, no install)
- Command: `~/.claude/scripts/pi-send --host vps --socket '~/.tmux/default' (--list | TEXT)`; ssh as user, tmux server `/home/user/.tmux/default`, types one line + Enter via `tmux send-keys -l`, refuses unless exactly one pane has a descendant process named `pi`.
- Target verified read-only 07:0x WIB: exactly one pane `main:0.0` (pane pid 1499, `sudo -iu dev` -> `pi` pid 656938); one `pi` process for user dev; session file `/home/dev/.pi/agent/sessions/--home-dev-VSCode-anjir--/2026-10-13T11-46-40-676Z_01a13516-0fa0-76b9-be7e-083f59e68aa0.jsonl` is the newest in that cwd and was modified 00:09:00Z (check at 00:09:07Z). The pid-to-session binding is inferred (single process + newest live file); Pi keeps no open fd on it.

## Capabilities vs gaps
- Exactly one `/new`: yes (one pi-send call).
- Preserve source transcript: `/new` starts a new session file; the old JSONL stays (observed on the local Pi: older session files remain). Not separately tested on the VPS.
- Different successor ID: checkable after send via `ssh dev@<vps> ls -t ~/.pi/agent/sessions/--home-dev-VSCode-anjir--/` (newest file, different id). Not scripted yet.
- Bounded bootstrap: a second pi-send line, e.g. "Read AGENTS.md and anjir-pi/docs/RESUME-NOW.md, verify RESUME-NOW-MANIFEST.json sha256 <hex>, continue the authorized next step; no Batch A/F0 launch." Possible; not run.
- Wait for Pi idle / queue drain: NOT available. pi-send types immediately; no idle detector exists. A text typed while Pi is busy is queued by Pi's input or interrupts — not verified. Pi must write a quiesce marker the pm can read (e.g. a file in `/home/dev/VSCode/anjir/anjir-pi/`), and the pm polls it over ssh before sending.
- No process kill, no policy change, no other pane targeted: yes.

## Next step
Pi: write the quiesce marker path into its GO. pm: brings the native user one bounded question (OK for one /new + one bootstrap line, after marker) and the allow-rule line; nothing runs before that OK.
