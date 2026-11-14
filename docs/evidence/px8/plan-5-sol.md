# PX8 implementation plan — revision 5

## Files written

- `docs/plans/2026-10-18-anjir-px8.md` — revision 5, SHA-256 `8d7f5f3ee30fad6f2ed8376f3f3ace792aad816bc22d09a60bf990aebe49ada5`.
- `.devrun/px8/facts/plan-5/` — command record, source/evidence snapshots, input hashes, disposable SQLite probes, self-check script/results, traceability results, numbered final plan, revision diff and mapping anchors.
- `DONE.md` — this report.

No product/test/spec/intent/decision files changed. No patch files required. No git writes.

## Findings and changed tasks

The revision table maps the round-4 minor and every dry-run-4 finding F1–F15 to final plan lines. Earlier mappings are one-line commit pointers.

**Task 1 only** has a changed task body: Requirements **R2, R12**, criterion **AC9**, host **both Mac and VPS as dev**, unchanged dependency and commit boundary. Planned discovery stays **818 + 2 = 820**; both added fixtures are subtests inside the two approved methods. Overall inventory remains **818 + 40 = 858**, with all 20 tasks, requirements and acceptance criteria retained.

Changes:
- Deterministic holder-locked release and event assertions before matrix/results/errors.
- Scanner-safe assignment forwarding, wall-clock roster seed, exact index/default/column/null and empty-slice readings.
- Named `connect-lock-rollback` and `no-seat-runs-table` fixtures; M1a and M3a coverage; explicit table/index mutation pairing and independent-edit accounting.
- One new-code carry class only: unreachable from every production caller, requiring show diff, caller-search evidence and review adjudication. Reachable handlers cannot use it.
- Historical mutation counts distinguished from expectations; revision-5 rerun supersedes earlier measurements.
- Shared stats-only preflight now parses and prints JSON, checks positive stats_time, inspects/records nonempty coverage and counts, and verifies completed stats/no selected executions. This necessarily also applies at Task 8's existing preflight, without changing Task 8's body or count.
- Review Focus and evidence-path rules updated consistently.

## Assumptions and risks

- No spec change or scope gap identified. Approved spec and intent hashes remain unchanged.
- Small SQLite probes show that absent-table PRAGMA returns `[]`, not OperationalError. The plan specifies the direct false-return algorithm without the dead broad handler found in the dry-run implementation. The historical unreachable handler mutation is recorded `site removed` if absent, never falsely reported killed; the real missing-table property still has a named fixture and mutation.
- Rollback probes show that close-time rollback can hide bad rollback SQL from durability-only assertions; the fixture therefore requires explicit rollback events and identity of the original injected BaseException.
- New fixtures, concurrent scheduling and mutmut carrier/carry decisions still require the literal dry run. No Task-1 implementation or mutation run was performed by this author.
- Supplied raw stats JSON is absent; future preflight must retain and inspect its complete parsed content. Supplied stats summaries and phase/selector logs were checked, not treated as a fresh preflight run.
- Native Mac/VPS checks, installation, transfer, cutover and release writes remain future PM steps requiring the plan's authorization. No host readiness or live-session behavior is newly claimed.
- The PM's recorded fourth-block escalation boundary is retained; no work was routed or other seat contacted.

## Self-check results

| Check | Exit/result |
| --- | --- |
| First mandated spec/intent `shasum -a 256` | 0; both exact required hashes matched |
| Numbered source/evidence capture and disposable SQLite probes | 0; `facts.rc`, `probes.txt` |
| Revision self-check | 0; only Task 1 body changed; all task host/dependency/count/stop boundaries preserved; inline TOML and Python checks parse; all findings mapped |
| `git diff --check -- docs/plans/2026-10-18-anjir-px8.md` | 0 |
| Required interpreter: `-B scripts/traceability.py SPEC PLAN` | 0; `OK: 20 requirements, 20 criteria, 20 tasks` |
| Full suite / mutmut / native backends | Not run, as brief requires |

Stopped; the pm commits.

OK
