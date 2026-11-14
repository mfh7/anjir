# S0 Parity Checklist — OpenCode v2.0.22 (spike config) [USER-RUN — see provenance note]

- Provider + endpoint + model ID:
  - `kenari/deepseek-v4-1-flash` @ `https://kenari.id/v1` — OK (2 runs, see T1 note)
  - `kenari/muse-spark-1-3-contributor:free` @ `https://kenari.id/v1` — OK (1 run)
  - `atria/Atria-Dawn-Preview` @ `https://api.atria-asi.ai/v1` — OK (1 run)
- Tool loadout: default (no overrides — parity minimal, same as Pi default read-only+shell)
- MCP/skills/plugins: NONE (spike config has no plugins, no mcp servers — verified:
  spike `debug config` watcher subscribed to `~/.config/opencode-spike/opencode/` only;
  live config's superpowers/fetch/github NOT loaded)
- Reasoning: default per model (no override flags)
- Invocation: `opencode run --standalone` + `XDG_CONFIG_HOME=~/.config/opencode-spike`
  + `XDG_DATA_HOME=~/.local/share/opencode-spike`, cwd `/tmp/spike-harness-pm`
- Sessions recorded in SPIKE DB only:
  `~/.local/share/opencode-spike/opencode/opencode.db` (4 rows, session_v2)
- Live DB `~/.local/share/opencode/opencode.db` mtime UNCHANGED (Oct 9 23:05) —
  isolation proven, not asserted.
- Timestamp: 2026-10-09 23:12–23:15 UTC (VPS clock)

## Config path gotcha (recorded for Pi parity + future runs)
`debug paths config` = `$XDG_CONFIG_HOME/opencode/` — file MUST be at
`~/.config/opencode-spike/opencode/opencode.jsonc`. First write at parent level
was silently ignored (empty `models --standalone`, zero error). Fix: moved into
`opencode/` subdir 23:15, verified same minute. No quota spent on the misconfig
(no LLM call was made with it).

## T1 first-turn figures (descriptive, from spike DB session_v2)
| run | model | tokens_input | cache_read | billable in | output |
|-----|-------|--------------|------------|-------------|--------|
| 1 | kenari/deepseek-v4-1-flash | 4054 | 1408 | 5462 | 22 |
| 2 | kenari/deepseek-v4-1-flash | 4276 | 1186 | 5462 | 24 |
| 3 | kenari/muse-spark-1-3-contributor:free | 12813 | 628 | 13441 | 260 |
| 4 | atria/Atria-Dawn-Preview | 4714 | 0 | 4714 | 99 |

Note: deepseek runs 1+2 identical billable-in (5462) — stable baseline.
muse-spark-1-3:free first-turn ~2.5x deepseek input-side (system-prompt weight? —
indication only, T4 decides). T1 NEVER overrides T4 (plan constraint).

## C3 input (headless OK)
All three providers answered headless `run --standalone "OK"` first try.
C3 technical-failure rule (3 clean tries → FAIL) NOT triggered.
