# T1 Baseline — first-turn "OK" cost, 3x per harness [DEV-RUN]

Model: kenari/deepseek-v4-1-flash both harnesses. Fresh session each run.
Figures: billable-input = input + cacheRead (plan semantic rule); output separate.

## OC v2.0.26 (spike DB session_v2, 02:24)
| run | billable in | output | session |
|-----|-------------|--------|---------|
| 1 | 5463 | 20 | ses_…9826 |
| 2 | 4948 | 54 | ses_…973f (title empty — same OK prompt, recorded) |
| 3 | 5463 | 104 | ses_…9660 |
Median billable-in: 5463. Range: 4948–5463. Output range 20–104 (chattiness
variance, not billed same as input — recorded separately).

## Pi 1.1.0 (session JSONL final usage, 02:24)
| run | billable in | output | session suffix |
|-----|-------------|--------|----------------|
| 1 | 1773 (1645+128) | 81 | …18-441Z |
| 2 | 2293 (520+1773) | 17 | …21-282Z |
| 3 | 1773 (0+1773) | 14 | …26-060Z |
Median billable-in: 1773. Range: 1773–2293. (Run 2's input/cache split
differs — cache-warming path; totals stable.)

## Descriptive reading ONLY (plan: T1 never overrides T4)
OC overhead ~3.1x Pi on identical prompt+model (5463 vs 1773). Same ratio as
S0-dev (5463 vs 1783) and user S0 (5462 vs 1783) — stable across 3
identities × 2 OC versions. Indication: harness fixed-cost (system prompt +
tool schemas), model-independent. Decisive comparison = T4.
