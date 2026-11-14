# Task 12 — mutation table and survivor dispositions

Plan: `docs/plans/2026-10-18-anjir-px8.md` **revision 5**, Task 12. Mutation rows: **M23** (pm launcher/runner)
and **M27** (production wiring), plus the rows Task 12 re-uses for the PM edges it adds: **M3d**
(`occupancy.context_pointers` on a PM row) and the §13 policy row **M5** (the reserved-id platform selection).

Class **(b)**, so no mutmut and no class-(a) module touched: `core/pm_launcher.py` is the plan's "direct
exec/tty boundary", `core/seat_runner.py`/`cli/main.py` are the socket/peer/spawn/daemon and CLI boundaries,
`core/seat_sandbox.py` is the native/backend boundary. Process §2.3's manual procedure applies: save bytes ->
one independent edit -> named focused `U` run -> restore by file write -> byte equality -> identical rerun -> OK.
The frozen structural scanners were not edited, retargeted or exempted.

## Summary

| measure | value |
| --- | --- |
| independent edits | 25 |
| killed (a named assertion naming the property) | 25 |
| survivors needing a disposition | 0 |
| timeouts | 0 |
| every restore byte-equal | True |
| every rerun `rc=0` | True |

Driver: `mutate.py`. Config: `edits.json`. Raw runs: `runs/` (one `.saved` per edited file plus
`.mut.{err,out,cmd}` and `.rerun.err` per mutant), `runs/SUMMARY-manual.jsonl` (machine-readable) and
`runs/MUTATION-TABLE.md` (derived table).


## Per-mutant disposition

| id | row | target | status | restore byte-equal | rerun |
| --- | --- | --- | --- | --- | --- |
| `M23-launch-sandbox-before-runner` | M23 / 12 | `anjirlib/core/pm_launcher.py` | **killed** | True | rc=0 |
| `M23-launch-spawn-instead-of-exec` | M23 / 12 | `anjirlib/core/pm_launcher.py` | **killed** | True | rc=0 |
| `M23-launch-sets-seat-tag` | M23 / 12 | `anjirlib/core/pm_launcher.py` | **killed** | True | rc=0 |
| `M23-launch-trusts-supplied-pid` | M23 / 12 | `anjirlib/core/seat_runner.py` | **killed** | True | rc=0 |
| `M23-launch-no-identity-recovery` | M23 / 12 | `anjirlib/core/seat_runner.py` | **killed** | True | rc=0 |
| `M23-launch-reuses-profile-on-refresh` | M23 / 12 | `anjirlib/core/seat_runner.py` | **killed** | True | rc=0 |
| `M23-launch-literal-claude-refresh` | M23 / 12 | `anjirlib/core/pm_launcher.py` | **killed** | True | rc=0 |
| `M23-launch-drops-model` | M23 / 12 | `anjirlib/core/pm_launcher.py` | **killed** | True | rc=0 |
| `M23-launch-wrong-trash-mapping` | M23 / 12 | `anjirlib/core/seat_sandbox.py` | **killed** | True | rc=0 |
| `M23-launch-grants-control` | M23 / 12 | `anjirlib/core/seat_sandbox.py` | **killed** | True | rc=0 |
| `M27-register-no-register-database` | M27 / 12 | `anjirlib/core/seat_runner.py` | **killed** | True | rc=0 |
| `M27-register-before-storage-validation` | M27 / 12 | `anjirlib/core/seat_runner.py` | **killed** | True | rc=0 |
| `M27-main-no-recovery` | M27 / 12 | `anjirlib/core/seat_runner.py` | **killed** | True | rc=0 |
| `M27-main-recovery-after-readiness` | M27 / 12 | `anjirlib/core/seat_runner.py` | **killed** | True | rc=0 |
| `M27-pm-no-mac-ingest` | M27 / 12 | `anjirlib/core/seat_runner.py` | **killed** | True | rc=0 |
| `M27-pm-no-vps-ingest` | M27 / 12 | `anjirlib/core/seat_runner.py` | **killed** | True | rc=0 |
| `M27-pm-ended-before-ingest` | M27 / 12 | `anjirlib/core/seat_runner.py` | **killed** | True | rc=0 |
| `M27-pm-log-path` | M27 / 12 | `anjirlib/core/seat_runner.py` | **killed** | True | rc=0 |
| `M27-pm-exec-keeps-terminal-descriptors` | M27 / 12 | `anjirlib/core/pm_launcher.py` | **killed** | True | rc=0 |
| `M27-handle-request-no-pm-branch` | M27 / 12 | `anjirlib/core/seat_runner.py` | **killed** | True | rc=0 |
| `M27-register-no-area` | M27 / 12 | `anjirlib/core/seat_runner.py` | **killed** | True | rc=0 |
| `M27-register-no-monitor` | M27 / 12 | `anjirlib/core/seat_runner.py` | **killed** | True | rc=0 |
| `M27-register-no-profile` | M27 / 12 | `anjirlib/core/seat_runner.py` | **killed** | True | rc=0 |
| `M23-pm-harness-accepts-codex` | M23 / 12 | `anjirlib/core/seat_sandbox.py` | **killed** | True | rc=0 |
| `M3d-pm-log-pointer` | M3d / 1,12 | `anjirlib/core/occupancy.py` | **killed** | True | rc=0 |

## Not mutated, with the reason

- The named-assertion kill rule in `mutate.py` is the measuring instrument for every row.
- The refusal *prose* around `Claude or Pi` is diagnostic text; the tests pin the stable substring.
- The `''` slice/phase literals are asserted directly by `test_pm_registration`, and a separate edit would duplicate `M27-pm-log-path`'s row-shape kill.
- "A Pi PM sets no `ANJIR_CLAUDE_COMMAND`" is the reverse direction of `M23-launch-literal-claude-refresh`; one independent edit per property is enough.
