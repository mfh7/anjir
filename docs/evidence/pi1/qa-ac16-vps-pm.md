# PI1 AC16 and AC24 hands-on, VPS (pm-captured evidence, 2026-10-16 13:35-13:42 WIB)

User OK 13:35 WIB, "setuju", on the pm proposal: (1) now, VPS QA on account `dev` through `ssh vps-dev` with a git bundle clone `~/work/anjir-pi1qa` (`2d5a150`), shim `~/work/anjir-pi1qa-bin/anjir` (branch code, `~/.anjir/venv/bin/python` used read-only) and isolated home `~/.anjir-pi1qa`; the installed anjir 0.22.0 (`~/VSCode/anjir`, `~/.anjir`) untouched, no package installed, no permanent PATH change; tmux session `pi1qa` with one Pi session (`pi -e`, not installed into `~/.pi/agent/extensions`) and one Claude Code session; kill/restart, `/new`, `--resume`, one `pi -p` probe. (2) After PI1 merge and tag: the official distribution path on VPS `dev` (`git pull` + `sh scripts/install.sh`, `anjir --version`, `anjir doctor`, one short Pi to Claude check) as a release step, asked again at release.

Routing change inside that scope: VPS Pi has no kenari provider, so the Pi model was `openai/gpt-5.4-mini` first (rejected: `The 'gpt-5.4-mini' model is not supported when using Codex with a ChatGPT account.`), then `openai/gpt-6-luna`. Claude Code side: `claude --model haiku` (`claude-haiku-5-5`), registered `vps-claude`. Raw files: `.devrun/pi1/facts/qa-ac16-vps/`.

| Check | Observation | Result |
| --- | --- | --- |
| status | `pi-01a1436d  pi  alive model=openai/gpt-5.4-mini (live)` | pass |
| model_select | `/model openai/gpt-6-luna` -> `facts.json` model `openai/gpt-6-luna`, status shows it | pass |
| exchange | Claude -> Pi `m-405f132c2457` (`injected`, `turn_done`, `seen`); Pi ran `anjir send` -> `m-9a51b4676b51` "pong-vps", arrived in the Claude session as a user turn, no human relay | pass |
| crash | `kill -9` of pid 1053228: `status --all-sessions` `dead` (not `?`); `anjir send --new --conv v3 --to pi-01a1436d "after crash"` -> `{"pi-01a1436d": "failed"}`, exit 1, log `status=failed` | pass |
| resume | `pi -c -e ...`: same id and handle `pi-01a1436d` `alive`, new pid 1055267, socket recreated, `events.jsonl` kept its 4 records | pass |
| `/new` | old session `dead`, old socket removed, old `events.jsonl` kept (4 records); new id `01a14371-4757...` facts + socket published, `pi-01a14371` `alive` | pass |
| AC24 `pi -p` | twice (`--no-session` and with a saved session `01a14371-dd94...`): exit 0, session rows 3 -> 3, no new facts directory under `~/.anjir-pi1qa/pi` | pass |

pm observations (for QA round 2 to judge):
1. The first delivery `m-e262f91ed4aa` hit the model error above; its turn ended with the error and the extension still wrote `turn_done`, so `anjir log` reads `seen` for a message the model never answered. The spec defines `seen` as "the turn that held the message ended" (no promise about an answer); recorded, not judged by the pm.
2. A dead Pi row shows the model of its registration time (`openai/gpt-5.4-mini (extension)`) until the next registration, although `facts.json` held `gpt-6-luna` before the kill.
3. A stray file `/tmp/pi1qa-before` (one `ls` listing) was written on the VPS outside the agreed paths by a pm command; not deleted (needs the user's OK).
