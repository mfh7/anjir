# PF plan-2 author result

## Files written

- `docs/plans/2026-10-18-anjir-pf.md` — implementation plan revision 1, on approved spec revision 2.2.
- `.devrun/pf/facts/plan-2/` — input/final hashes, numbered current source, decisions/callers/interfaces, launch-test inventory, anchor/release facts, traceability, static self-check and exit files, plan hash.
- `DONE.md` — this report.

No product code, approved spec, intent or decision rows changed. No patches needed. No Git writes, installs, network, paid harness, live session/state access or baseline rerun.

## Task/count ledger

B = supplied observed base **818**, exit **0** (`.devrun/pf/facts/plan-1/baseline-summary.txt`, `baseline-exit.txt`). Expected final increment **+17**, final **835** on this product base; after parallel merges recheck base B and use B+17. These are planned final counts, not claimed implementation passes.

| Task | Scope | Requirements / acceptance | Host | New methods / cumulative |
| --- | --- | --- | --- | --- |
| 1 | Additive ledger, refusal exclusions, basis | R3,R6,R10; AC3,AC9 | Mac + VPS dev | +3 / 821 |
| 2 | P1 directories and literal lint | R4,R10; AC4,AC5 | both | +2 / 823 |
| 3 | Capacity parser/account/fit adapters | R2,R5,R6,R10; AC6,AC7 (AC8 adapter) | both | +2 / 825 |
| 4 | Stored brief/HEAD/closed harness handoff | R1,R2,R7,R10; AC10,AC11 | both | +2 / 827 |
| 5 | Inactive P4, cutoff/history, named checks | R3,R6,R8,R9,R10; AC13,AC14,AC19 | both | +3 / 830 |
| 6 | Authoritative CLI/recorder integration and legacy fixtures | R1–R10; AC1,AC2,AC8,AC12,AC20; complete AC3,AC10,AC11,AC13,AC14 | both | +5 / 835 |
| 7 | Exact template/process migration | R1,R2,R4,R5,R7,R8,R9,R10; AC17 | Mac; VPS document gate | 0 / 835 |
| 8 | PM/QA regression and conditional integration | R1,R3,R5,R6,R8,R9,R10; AC15,AC16,AC18,AC17 | Mac + VPS dev | 0 / 835 |
| 9 | PM minor release/docs, last task before PR | R10; AC18/release record | Mac + VPS dev gate | 0 / 835 |

Every task names dependencies/files/interfaces/red-first checks/gates/counts and ends “stop; the pm commits”. File map marks every changed path for merged-base recheck. Mutation classification and M1–M30 independent manual mutation sets are included. Selected verifiers use Git/process fixtures, hence class (b); no class (a) module or fictitious mutmut stanza/pass.

## Assumptions and risks

- PX8/SO2a/quota-lib branches are absent: rerun code facts and literal dry run on merged base before Task 1. Actual PX8 runner/selector APIs require a reviewed integration revision; this plan supplies no invented API. P4 ships false and AC15 is the activation gate on both hosts.
- Capacity is built against R5's contract, not current human-only script. Z.ai used/limit and actual reader packaging/account fields remain pending AC16 after the user's report. Contract mismatches refuse; never silently relax PF.
- Named dry-run assumptions cover fake direct executable/PTY fixtures, Git error classification, product-copy reader location, exact numeric JSON serialization and merged counts. They are not statements about unprobed live harnesses.
- Separate served histories and indefinitely open rows preserve the accepted gaps. Pi/Codex identity is check-time; lint is literal; estimates/comparison quality/review proof remain pm judgment.
- Mandatory input enforcement intentionally changes old arbitrary-command/passthrough fixtures. Task 6 preserves their independent guard/actor/env/exit/signal assertions and test IDs. Additional occupancy CLI cases were inspected and are pre-PF base failures; no edit needed.
- AC15/AC16 are future hands-on gates, not claimed passed now. Pre-activation manual hits/owners/action records never become product containment passes.

## Self-checks

| Check | Result / exit |
| --- | --- |
| First required SHA-256 command | Both exact approved values matched; exit 0 |
| Final approved input hash comparison | Unchanged; exit 0 |
| Current source/decision/caller facts | Saved under plan-2; no product probes or suite run |
| Required `/Users/user/.anjir/venv/bin/python -B scripts/traceability.py SPEC PLAN < /dev/null` | **0**, `OK: 10 requirements, 20 criteria, 9 tasks` |
| Static plan self-check | **0**, ordered tasks, nine pm-commit stops, all R/AC IDs, +17 arithmetic and whitespace |
| `git diff --check < /dev/null` | **0**; plan also checked directly because it is new/untracked |
| Supplied baseline | 818 tests, **0**; read and reused, not rerun |
| Final implementation tests / mutation / host QA | Not run in author seat; explicit task gates, not author passes |

Superpowers 6.4.2 self-review completed inline: scope, coverage, step/interface consistency, five review-focus rows, count arithmetic, old-data safety, mutation controls and integration boundaries. No unresolved specification gap identified; plan-1 safe-mode finding is resolved by revision 2.2.

OK
