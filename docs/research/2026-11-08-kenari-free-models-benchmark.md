# kenari free models — heavy coding benchmark (2026-11-08)

Purpose: pick the worker and reviewer models for the orchestrator benchmark
(`docs/research/2026-11-08-orchestrator-benchmark.md`). The 2026-09-26 data in agent-orchestrator was not reused:
the model list changed, and `qwen3-8-27b:free` failed there but worked in the 2026-11-08 rig trial.

## Method

- Task: `~/VSCode/agent-orchestrator/harness/setup/bench-heavy/task` (package `shop/`: 8 bugs in 4 files plus an
  unimplemented `Cart.receipt()`, spec in `README.md`). Score: 12 hidden tests (`hidden/test_hidden.py`); the
  untouched task already passes 2 of them (`test_add_invalid_qty`, `test_remove`), so 2/12 means no useful change.
- Harness: `pi -p --model kenari/<id>` headless, the same prompt as the 2026-09-26 run, 600 s cap per run
  (`perl alarm`, rc=142 when hit). Scripts: scratchpad `bench/run.sh` (sequential) and `bench/one.sh` (one model).
- All 24 `kenari/*:free` models listed by `pi --list-models` on 2026-11-08, one run each. 9 ran sequentially, the
  rest 2 in parallel (3 in parallel hit `429 free_quota_rpm` at once). Started 20:42 WIB, finished about 22:10 WIB.
- Providers from `https://kenari.id/api/public/pricing` (`items[].provider`).
- Token use was not recorded (`pi -p` prints only the final text).

## kenari free-model limits (checked 2026-11-08 20:35 WIB)

- Account plan: `Studio` (`GET https://kenari.id/v1/account/quota`, `plan.name`).
- `https://kenari.id/api/public/pricing` `free_tier`:
  `{"daily":50,"next":{"daily":1000,"rpm":10},"plan":{"daily":0,"rpm":25},"rpm":5,"threshold_idr":10000}`.
  Per `kenari.id/docs/free-models`: new account 5 rpm and 50 a day; after Rp10,000 top-up 10 rpm and 1,000 a day;
  active package 25 rpm, daily `0` = no daily limit. `:free` models are billed Rp0.
- Not verified: the Studio plan's own `free_daily_quota_effective` (`GET /api/plans` answered `403` to the API key)
  and per-model limits (the docs say a model can have its own limit; values not published).

## Results

| Model | Provider | Hidden | Time | Notes |
|---|---|---|---|---|
| `crouton-alpha` | stealth | 12/12 | 113 s | provider unknown, family not verifiable |
| `qwen3-5-397b-a17b` | qwen | 12/12 | 119 s | **chosen worker** |
| `nemotron-3-ultra-550b-a55b` | nvidia | 12/12 | 170 s | **chosen reviewer** |
| `north-mini-code` | cohere | 12/12 | 239 s | |
| `beam-1-0` | reflection | 12/12 | 258 s | |
| `muse-glimmer-30b` | meta | 12/12 | 583 s | |
| `longcat-2-5` | meituan | 12/12 | 600 s | cap hit after the code was correct |
| `solar-mini4` | upstage | 12/12 | 600 s | cap hit after the code was correct |
| `qwen3-8-27b` | qwen | 11/12, rerun 12/12 | 277 s, rerun 126 s | run-to-run variance |
| `agnes-3-0-flash` | — | 11/12, rerun 12/12 | 178 s, rerun 600 s | run 1: "the model's provider interrupted the response before it finished"; rerun: code correct, `pi -p` did not exit |
| `agnes-2-5-flash` | — | 11/12 | 94 s | |
| `flint-v1-0` | — | 11/12 | 220 s | |
| `laguna-xs-2-1` | — | 11/12 | 575 s | |
| `nemotron-3-5-super-vl` | nvidia | 11/12 | 156 s | |
| `qwen3-6-27b` | qwen | 11/12 | 120 s | |
| `nemotron-3-5-lightning` | nvidia | 10/12 | 235 s | also `test_ppn_half_up_even_case` (PPN not rounded half up) |
| `glm-4-7-flash` | — | 5/12 | 600 s | cap hit; changed `cart.py`, `money.py`; 7 tests still failing |
| `muse-spark-1-3-contributor` | meta | not measured, rerun 6/12 | 17 s, 65 s, rerun 61 s | `429 free_quota_rpm` in all three runs, also when running alone |
| `glm-4-6v-flash` | — | 2/12 | 600 s | cap hit; changed only `cart.py` |
| `llama-3-3-70b-instruct` | — | 2/12 | 600 s | cap hit; no file changed |
| `nemotron-3-nano-omni-30b-a3b-reasoning` | nvidia | 2/12 | 316 s | rc=0, empty output, no file changed; cause not visible |
| `qwen3-8-omni-flash` | qwen | 2/12 | 17 s | wrote tool calls as XML text (`<invoke name="bash">`) instead of calling tools |
| `dots-3-note-preview` | — | 2/12 | 5 s | `400 upstream_rejected` |
| `xing4-0-29b-a4b` | — | 2/12 | 27 s | `503 all_providers_failed` |

Providers marked `—` were not looked up.

Every 11/12 model failed only `test_parse_invalid`, on the input `"1.2.3,4,5"`: the code passed the string to
`Decimal()` and raised `decimal.InvalidOperation` (an `ArithmeticError`, not a `ValueError`, checked on Python
3.15.2); `README.md` requires `ValueError` for any invalid input. The reference solution raises `ValueError`.

## Comparison run: Claude Haiku 5.5

Same task, prompt and cap; Claude Code headless with the clean config `~/.claude-bench`
(`--permission-mode acceptEdits`, tools Read, Edit, Write, Glob, Grep, `Bash(python3:*)`): **12/12 in 84 s**,
18 turns, output 20,062 tokens (thinking 8,151), cache read 376,646, cache write 35,756, reported cost $0.021
(Claude quota). It raised `ValueError` for `"1.2.3,4,5"`.

## Choice

Worker `kenari/qwen3-5-397b-a17b:free` (qwen), reviewer `kenari/nemotron-3-ultra-550b-a55b:free` (nvidia): both
12/12, fast, from different families. One run per model, one Python task: a signal, not a certainty.
