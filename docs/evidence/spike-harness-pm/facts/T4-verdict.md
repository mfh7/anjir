# T4 Verdict — total billable cost + reliability [DEV-RUN]

## Session-level table
| harness | s1 billable-in | s2 | s3 | MEDIAN | range |
|---------|---------------|----|----|--------|-------|
| OC | 45944 | 126250 | 163458 | 126250 | 45944–163458 |
| Pi | 53603 | 55165 | 87449 | 55165 | 53603–87449 |

## Reliability verdict
OC: PASS (3/3 sessions ≥10 turns). Pi: PASS (3/3 sessions ≥10 turns).
No reruns needed (no provider incident, no parity violation, quality coherent).

## Cost verdict (descriptive — decision use gated)
Median-of-3 billable-input: OC 126250 vs Pi 55165 (OC ~2.3x Pi on this
workload). Output medians: OC 1417 vs Pi 1204 (same order).
GATES ON DECISION USE (both binding per plan):
1. P1-3 entitlement gate: oc-key vs pi-key TIER-UNVERIFIED → T4 comparison
   BLOCKED from deciding primary until resolved (same-key re-run or tier proof).
2. Session-order confounding (this file, variance note): cache growth
   correlates with run order on BOTH harnesses → provider-side warming, not
   harness-isolated. A same-order or interleaved rerun would be needed for a
   clean harness-cost claim.
Per plan, T4 figures stand as PER-HARNESS EFFICIENCY BENCHMARKS unless both
gates clear. 10-turn = preliminary evidence for 100+ turn sessions (no final
durability claim). Linearity: descriptive only (OC 39K→119K→160K cache steps;
Pi 50K→53K→84K — neither linear nor stable; no pass/fail).
