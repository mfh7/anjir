# S0 Parity Checklist — Pi 1.1.0 (spike config) [USER-RUN — see provenance note]

- Install: `pnpm add -g @earendil-works/pi-coding-agent@1.1.0` (2026-10-09 23:2x,
  version pinned, NOT floating). Registry versions `1.0.2→1.1.0` == GitHub
  latest release v1.1.0 (published 2026-10-07) — verified before install.
  Official install.sh REJECTED: sudo paths + interactive TUI + npm (violates
  pnpm-only rule). Node v24.21.0, pnpm 12.9.1 (pre-existing).
- Provider + endpoint + model ID (all via `~/.pi-spike/agent/models.json`):
  - `kenari/deepseek-v4-1-flash` @ `https://kenari.id/v1` — OK
  - `kenari/muse-spark-1-3-contributor:free` @ `https://kenari.id/v1` — OK
  - `atria/Atria-Dawn-Preview` @ `https://api.atria-asi.ai/v1` — OK
- Tool loadout: default (read, bash, edit, write + built-ins — same default
  surface as OC parity; restriction happens in S5, not here)
- MCP/extensions/skills: NONE (fresh install, no `pi install`, no project
  settings — sessions ran in empty `/tmp/spike-harness-pm`)
- Reasoning: default per model (no `--thinking` override)
- Invocation: `pi --print --session-dir /tmp/spike-harness-pm/pi-sessions
  --model <provider/id>`, config via `PI_CODING_AGENT_DIR=~/.pi-spike/agent`,
  keys via `KENARI_API_KEY_SPIKE` / `ATRIA_API_KEY_SPIKE` (from on-VPS .key
  files, never printed, never left VPS)
- Sessions recorded in SPIKE dir only:
  `/tmp/spike-harness-pm/pi-sessions/*.jsonl` (3 files, v3 tree format)
- Live Pi state `~/.pi/agent/` untouched (only empty stub files `auth.json`,
  `models-store.json` from first-run init, 2 bytes each, 23:21 — before spike runs)
- Timestamp: 2026-10-09 23:23 UTC (VPS clock)

## models.json format gotchas (recorded — upstream docs, not guesses)
1. `--models` flag = Ctrl+P cycling PATTERNS, NOT a config path. First attempt
   failed all 3 runs with `Model not found` (warnings recorded, zero quota spent
   — model resolution happens before any LLM call).
2. `models.json` shape = `{"providers": {"id": {...}}}` OBJECT, not array.
   Correct fields: `baseUrl` + `api: "openai-completions"` + `apiKey: "$ENV_NAME"`
   (env interpolation) + `models: [{"id": ...}]`. Source: pi docs models.md upstream.
3. Location: `$PI_CODING_AGENT_DIR/models.json` → `~/.pi-spike/agent/models.json`.
   First (wrong-shape) file at `~/.pi-spike/models.json` removed.

## T1 first-turn figures (descriptive, from session JSONL final usage)
| run | model | input | cacheRead | billable in | output | reasoning |
|-----|-------|-------|-----------|-------------|--------|-----------|
| 1 | kenari/deepseek-v4-1-flash | 1655 | 128 | 1783 | 14 | 0 |
| 2 | kenari/muse-spark-1-3-contributor:free | 15512 | 0 | 15512 | 364 | 0 |
| 3 | atria/Atria-Dawn-Preview | 2114 | 0 | 2114 | 215 | 136 |

Session files: `...00-926Z...` = deepseek, `...00-828Z...` = agnes-free,
`...01-227Z...` = srikandi (modelId inside each file).
Cost fields all zero (no catalog price for custom models — EXPECTED, cost
computed externally in T4 from recorded provider prices, never from Pi footer).

## Cross-harness T1 indication (descriptive ONLY — T1 never overrides T4)
Same-model input-side: deepseek OC 5462 vs Pi 1783 (~3x leaner Pi system
prompt); agnes-free OC 13441 vs Pi 15512 (same ballpark); srikandi OC 4714
vs Pi 2114 (~2x). Indication: harness overhead dominates T1, model-independent.
Decisive comparison happens in T4 (total billable, same workload).

## C3 input (headless OK)
All three providers answered headless `pi --print "OK"` first try (after config
fix; pre-fix failures were config-shape, classified setup-blocked per plan,
fixed within 1 retry — NOT technical failure).
