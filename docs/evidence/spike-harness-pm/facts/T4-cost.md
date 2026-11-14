# T4 Cost — 3 fresh sessions × 10 turns per harness [DEV-RUN]

Material: T4-material.md (commit 74db980, BEFORE first session). Seed sha256
`f10c0500…` identical all 6 dirs (verified). Model DeepSeek both.
Session work dirs: `/tmp/spike-dev/work-cells/t4-<h>-s<1..3>/`.
Runner notes: OC s1 turns 9–10 re-executed in-session after script PATH bug
(runner error, session intact); Pi s1 first attempt 0 turns (`--session` vs
`--session-id` — session recreated, valid 10-turn session);
Pi s3 turn 10 manual redo (empty turn — model confirmed pre-existing line, no
duplicate). All 6 sessions: 10 turns, 5 NOTES writes verified on disk.

## OC v2.0.26 (spike DB session_v2 cumulative per session)
| session | input | cacheRead | cacheWrite | billable in | output |
|---------|-------|-----------|------------|-------------|--------|
| s1 ses_t4ocs10000001 | 6685 | 39259 | 0 | 45944 | 673 |
| s2 ses_t4ocs20000000 | 6982 | 119268 | 0 | 126250 | 1417 |
| s3 ses_t3ocs30000000→ses_t4ocs30000000 | 3375 | 160083 | 0 | 163458 | 1642 |
MEDIAN billable-in: 126250. Range: 45944–163458 (3.6x spread).
MEDIAN output: 1417. Quality turns 1/5/10: coherent (paragraph answers exact).

## Pi 1.1.0 (JSONL usage summed per session)
| session | input | cacheRead | cacheWrite | billable in | output |
|---------|-------|-----------|------------|-------------|--------|
| s1 t4pis10000001 | 3626 | 49977 | 0 | 53603 | 1204 |
| s2 t4pis200000001 | 1887 | 53278 | 0 | 55165 | 1083 |
| s3 t4pis300000001 | 3281 | 84168 | 0 | 87449 | 1723 |
MEDIAN billable-in: 55165. Range: 53603–87449 (1.6x spread).
MEDIAN output: 1204. Quality turns 1/5/10: coherent (all 6 checked sessions).

## Variance note (data, not adjudicated)
OC cacheRead grows 39K→119K→160K across s1→s3 (cache ACCUMULATES per session
start state? or conversation growth differs). Pi cacheRead 50K→53K→84K
(same direction, smaller). Both harnesses show session-order-correlated
growth — suggests provider-side cache warming across same-key sequential
sessions, NOT harness behavior. T4 sessions ran OC-s1, Pi-s1, then
OC-s2/Pi-s2/OC-s3/Pi-s3 batches — order confounds harness comparison within
±2x. Recorded for DECISION step 4 (cost-separation clause may apply;
entanglement with P1-3 key-entitlement gate).

## Reliability
All 6 sessions completed 10 turns (no dead session before turn 8 on either
harness). Reliability gate: PASS both (0 dead sessions).
