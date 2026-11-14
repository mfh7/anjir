# S0 Parity Checklist — Pi 1.1.0 (spike config) [DEV-RUN]

No version skew: dev Pi 1.1.0 == user Pi 1.1.0 (pnpm global). Node v24.21.0.

- Provider + endpoint + model ID (dev spike `~/.pi-spike/agent/models.json`,
  349B, object shape + `$ENV` apiKey — PROVEN shape reused, no re-derivation):
  - `kenari/deepseek-v4-1-flash` — OK (key `kenari-pi.key`)
  - `kenari/muse-spark-1-3-contributor:free` — OK
  - `atria/Atria-Dawn-Preview` — OK (key `atria-pi.key`)
- Invocation: `pi --print --session-dir /tmp/spike-dev/pi-sessions --model
  <provider/id>`, config via `PI_CODING_AGENT_DIR=~/.pi-spike/agent`, cwd
  `/tmp/spike-dev/work-pi`, explicit PATH.
- Sessions in SPIKE dir only (`/tmp/spike-dev/pi-sessions/`, 3 files).
- Live untouched: `~/.pi/agent/models.json` mtime Oct 10 16:29; live sessions
  dir holds only pre-spike stubs. Timestamp: 2026-10-11 01:44 UTC.

## T1 first-turn figures (DEV-RUN, from session JSONL final usage)
| run | model | input | cacheRead | billable in | output | reasoning |
|-----|-------|-------|-----------|-------------|--------|-----------|
| 1 | kenari/deepseek-v4-1-flash | 1645 | 128 | 1773 | 14 | 0 |
| 2 | kenari/muse-spark-1-3-contributor:free | 2271 | 0 | 2271 | 55 | 0 |
| 3 | atria/Atria-Dawn-Preview | 1850 | 0 | 1850 | 99 | 27 |

ANOMALY (recorded, unresolved): agnes-free Pi input 2271 (dev) vs 15512
(user) — 7x gap, same model ID, same "OK" prompt. Deepseek (1655→1645) and
srikandi (2114→1850) reproduce within 15%. Possible causes (NOT adjudicated):
user run carried extra context (system prompt variant? concours of parallel
runs sharing session dir?); dev run hit a cached/shorter path. Impact: T1 is
descriptive-only per plan (never decides) — but the SAME variance class would
poison T4 medians, so T4 sessions MUST record per-session input totals and any
>2x same-cell outlier triggers the extra-run rule (already in plan). Flagged
for T4 reviewer, not resolved by speculation here.
Cost fields all zero (no catalog price for custom models — EXPECTED).

## C3 input (headless OK as dev)
All three providers first try (after zero config retries — shape carried).
