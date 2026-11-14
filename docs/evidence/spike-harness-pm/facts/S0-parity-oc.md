# S0 Parity Checklist — OpenCode v2.0.26 (spike config) [DEV-RUN]

VERSION SKEW (recorded, plan Task 1 Step 1): dev's native binary
`~/.opencode/bin/opencode` = v2.0.26 (205MB, installed Oct 10 with dev env
setup); user runs used v2.0.22 via pnpm. No 2.0.22 available for dev without
a separate install (rejected — version uniformity within DEV-RUN matters more
than cross-identity equality; mechanism findings carry from USER-RUN).
Pi confirmed 1.1.0 (no skew). Node v24.21.0 both.

- Provider + endpoint + model ID (dev spike config
  `~/.config/opencode-spike/opencode/opencode.jsonc`, 581B, no
  plugins/MCP/skills):
  - `kenari/deepseek-v4-1-flash` @ `https://kenari.id/v1` — OK (key `kenari-oc.key`)
  - `kenari/muse-spark-1-3-contributor:free` @ `https://kenari.id/v1` — OK
  - `atria/Atria-Dawn-Preview` @ `https://api.atria-asi.ai/v1` — OK (key `atria-oc.key`)
- Invocation: `opencode run --standalone` + `XDG_CONFIG_HOME`/`XDG_DATA_HOME`
  spike dirs, cwd `/tmp/spike-dev/work-oc`, explicit PATH (non-interactive SSH
  lacks pnpm/opencode bins — plan rule applied).
- `models --standalone` prints EMPTY on 2.0.26 too (same display quirk as
  2.0.22 — provider proof is via successful `run`, not via listing).
- Sessions in SPIKE DB only (`~/.local/share/opencode-spike/`, 3 rows).
- Live untouched: `~/.config/opencode/opencode.jsonc` mtime Oct 10 16:29,
  live DB mtime Oct 10 17:11 — both pre-spike. Timestamp: 2026-10-11 01:44 UTC.

## P1-3 key equivalence (dev keys are DISTINCT per harness)
`kenari-oc.key` sha256 `361827c1…` ≠ `kenari-pi.key` `75059e7b…`;
`atria-oc.key` `8fe7f99a…` ≠ `atria-pi.key` `e935d874…` (all 51/51/36/36 bytes).
EQUAL-material shortcut NOT available. Equivalence path: EACH key
authenticated live (all 6 OK runs below = authentication proof per key);
provider-side tier/credit endpoint: Kenari/Atria expose none observed →
ENTITLEMENT recorded as AUTH-VERIFIED but TIER-UNVERIFIED. Implication per
plan gate: T4 cost comparison BLOCKED from deciding primary until same-key
re-run or tier proof — T4 stands as per-harness benchmark unless resolved.
No 429 observed on any key.

## T1 first-turn figures (DEV-RUN, from spike DB session_v2)
| run | model | tokens_input | cache_read | billable in | output |
|-----|-------|--------------|------------|-------------|--------|
| 1 | kenari/deepseek-v4-1-flash | 5335 | 128 | 5463 | 21 |
| 2 | kenari/muse-spark-1-3-contributor:free | 12933 | 515 | 13448 | 152 |
| 3 | atria/Atria-Dawn-Preview | 5234 | 0 | 5234 | 36 |

Cross-identity stability (reference only, NOT decision input): deepseek 5462
(user) vs 5463 (dev) — identical; agnes-free 13441 vs 13448 — identical;
srikandi 4714 vs 5234 (+11% — run variance, same order). Harness overhead
reproduces across identities.

## C3 input (headless OK as dev)
All three providers first try. C3 technical-failure rule NOT triggered.
