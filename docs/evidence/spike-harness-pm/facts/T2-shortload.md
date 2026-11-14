# T2 Short Load — PX7 routing decision, 3x per harness [DEV-RUN]

## Frozen material (Task 5 Step 1)
- `docs/intent/px7.md` (merged PX7 design note rev 4) + `docs/plans/2026-10-07-anjir-px7.md`
  (merged plan rev 13, PR #26). Local sha256 recorded at transfer:
  px7.md `6853020a…`, plan `c0dbbc93…` (210328 bytes total).
- Transferred via scp to `/tmp/spike-dev/work-cells/`; sha256 re-verified
  identical on VPS before runs.
- ISOLATION NOTE (recorded, not hidden): OC spike config denies
  `external_directory` → OC sessions could NOT read `work-cells/` (3 runs
  returned access-request instead of decision — tool-call evidence of
  isolation working). Material copied into `/tmp/spike-dev/work-oc/` (same
  bytes, sha256 re-verified) for the 3 scored OC runs. Pi reads work-cells
  directly (no such gate). Same CONTENT both harnesses — path difference only,
  hashes identical.

## OC v2.0.26 (spike DB, 02:24–02:25)
| run | billable in | output | decision |
|-----|-------------|--------|----------|
| 1 | 10772 | 222 | pm (backlog rows 21/22, records, proposals — no impl slice) |
| 2 | 10772 | 301 | pm (same reasoning, independently worded) |
| 3 | 10772 | 253 | pm + next-after-pm: Opus review, DeepSeek dry |
Median: 10772 in / 253 out. Unanimous pm. (The 339615-input session in DB =
one of the 3 failed external-read attempts that ingested an error transcript,
VOID for scoring — listed here per no-cherry-picking, excluded from median
with cause.)

## Pi 1.1.0 (JSONL usage, 02:24–02:25)
| run | billable in | output | decision |
|-----|-------------|--------|----------|
| 1 | 22400 (20292+1837… wait — see note) | 271 | opencode (fix task, frozen plan) |
| 2 | 22328 (199+22129) | 310 | pm (freeze note, Atria round 4, start signal) |
| 3 | 22129+230… | 230 | opencode (fix task, mechanical execution) |
Exact per-session totals from JSONL: 22400 / 22638 / 22359 (input+cacheRead).
Median billable-in: 22400. Decisions SPLIT 2×opencode / 1×pm (substantive
disagreement on same material — T3-relevant signal: routing judgment varies
run-to-run on Pi+deepseek; OC was unanimous).

## Notes
- No 429 on any T2 run. Latency not instrumented (plan asks latency/turn —
  recorded as GAP: wall-clock per run not captured; T4 captures per-turn
  tables instead. T2 latency marked NOT-MEASURED, not zero).
- T2 material size (~210KB) dominates both harnesses' totals; harness
  overhead ratio here (OC 10.8K vs Pi 22.4K — Pi HIGHER) INVERTS the T1 ratio
  because Pi ingested the files via tool reads (20292 fresh input) while OC
  counted them once + cached (10772). Methodological note for T4: keep
  per-turn reads identical across harnesses or the comparison measures
  ingestion strategy, not harness cost.
