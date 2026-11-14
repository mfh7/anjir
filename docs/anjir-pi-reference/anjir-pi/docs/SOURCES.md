# ANJIR Pi — Source / evidence inventory

Captured: 2026-10-13. Owns reproducible source pointers and observation limitations, not decisions/status.

## Repository provenance

| Source | Observed reference |
|---|---|
| Original Pi foundation docs | `ff6b0571b5072667a1d3f08ebbaeaac957de5689`, `origin/docs/anjir-pi-bootstrap-20261012` |
| Pinned CC investigation baseline | `c2251a40f6bb352189f4544b713933ab107e2afe`, release 0.22.0; earlier tests/inventories remain scoped to this ref |
| Current local master after authorized pull | `ec86176cb54db7d63407fc8debc9cd5103340779`; 28-commit fast-forward, HEAD/origin divergence 0/0 |
| Fetched origin/master | `ec86176cb54db7d63407fc8debc9cd5103340779` |
| Local master update | Earlier fast-forward was denied; subsequent user explicitly requested pull for local comparison. Fetch + `git pull --ff-only --quiet origin master` completed without reset/rebase or local commit/push. Untracked Pi content/user analysis preserved. |
| Existing untracked user file | `docs/anjir-pi-analysis.md` existed before this preparation, left untouched. |

Original nine documents are archived byte-for-byte. New docs reflect later user-approved scope; they do not imply the original branch was merged/moved in Git history. Root tracked docs now reflect the explicitly authorized fast-forward; no manual CC source edits were made. `docs/roadmap.md` is unchanged between local HEAD and fetched master and was read fully; At those VPS refs Seat/Occupancy remains parked, FA/FH/R1/P1/P2 planned, shipped product 0.22.0. Subsequent mini-only SO/Rooms branches carry newer unpushed decisions/specs; inspect them as separately pinned sources, not changes to VPS master. Remote research/docs additions do not implement those capabilities.

## CC source pointers

- `docs/roadmap.md`: ledger, ordered FA backlog, release/process history including PX7 77 runs / 766.7 active minutes (spec+plan 61 / 687.4); no promise that Pi will be faster.
- `docs/intent/seat-occupancy.md`: binding multi-project acceptance; newer mini SO branch refines AC6 to approved per-Seat-kind single/pool direction with exact mechanics deferred, and supersedes older no-Actor headless direction. See [primary verification](evidence/d0/CC-PRIMARY-VERIFICATION.md) for exact source refs/hashes.
- `docs/research/2026-09-27-seat-occupancy-boundary.md`: Actor/persona → Occupancy → Seat/contract; headless provenance; past session-name fusion.
- `docs/specs/2026-09-25-anjir-c4-wrap-design.md`, `anjirlib/core/handoffs.py`, `anjirlib/cli/main.py`: current wrap stores agent-written stdin in SQLite, claims/delivers handoff; does not itself generate full-session file summary; resume/compact excluded from injection.
- `anjirlib/core/db.py`: global sessions.name primary key, seat-name keys/partial unique indexes motivate separate domain scope.
- `anjirlib/core/{identity,roster,sessions,protocol,seat_runs,seat_recorder,refresh,handover,adapters}.py`, `docs/process.md`: identity, guards, API boundaries and harness plumbing; local gate explicitly not security boundary and pending verdict not gating.
- Approved Rooms behavioral rev 4.1 was absent from VPS/master but found and read completely on mini local branch `rooms` (`c2f66cb3438fab9d6328a03925c9e4b37b379aa2`); SO branch `eda4e866edf0de77f5831cc4695ae3a896ae2730` supplies latest intent. [Primary verification](evidence/d0/CC-PRIMARY-VERIFICATION.md) records eight hash-matched snapshots, exact read coverage, authority/supersession and deliberately OPEN details. Approved behavior is not implemented Rooms/SO or Pi acceptance.

## Newer spike evidence at origin/master

Paths under `docs/evidence/spike-harness-pm/` inspected via remote Git objects:

- `DECISION.md`: final **NO-PRIMARY**, architecture belongs to user, floor effect/no calibrated passing baseline, uncontrolled Seat contract/system prompt. Interim OC-primary/Pi-failure statements are not final selection authority.
- `facts/C-contracts.md`: Pi identity/headless/file-based handover observations; interim containment/observability statuses need final decision qualification.
- `facts/S4-compaction.md`: 1.1.0 default threshold settings inspected; observed sessions had not compacted, not compaction quality evidence.
- `facts/T2-shortload.md`: ingestion/loadout confounders; token ratio not universal cost conclusion.
- `facts/T3-scores.md`: reclassification; no governance PASS inferred from raw harness ranking.

These are prior evidence and safety lessons, not ANJIR Pi acceptance and not a reason to add OpenCode to agreed Pi/CC scope.

## Pi/runtime versions and docs

Earlier analysis read Pi 1.1.0; current package symlink resolves to **1.2.0**. On 2026-10-13 preparation: Node **v24.21.0**. Package README documents Node minimum 22.19+. Runtime/platform compatibility beyond this machine is not proven.

Configured `/opt/pi/docs` paths were absent on inspection; actual installed documentation/examples read under `/opt/pi/node_modules/@earendil-works/pi-coding-agent/`:

- `docs/{sdk,extensions,packages,compaction,sessions,session-format,how-pi-works}.md`.
- `dist/core/{sdk,agent-session,agent-session-runtime,session-manager}.d.ts`, `dist/core/extensions/types.d.ts` and relevant `agent-session.js`.
- `examples/extensions/{handoff,custom-compaction,trigger-compact}.ts`, `examples/sdk/13-session-runtime.ts`.
- Prior 1.1.0 SDK/full-control/extensions/subagent examples and shared message/session docs.
- Official [v1.2.0 changelog](https://github.com/earendil-works/pi/blob/v1.2.0/packages/coding-agent/CHANGELOG.md) and [SDK](https://github.com/earendil-works/pi/blob/v1.2.0/packages/coding-agent/docs/sdk.md).

Observed surfaces: SDK creates distinct sessions, subscribe/prompt/abort/dispose, memory/persisted managers, tool/resource/model configuration; `agent_settled` vs low-level end; compaction hooks/success/failure; preserved raw history and projected active branch; command-only session replacement/fresh context; custom-message run startup improvements in 1.2.0. Host supplies peer packages for installable Pi resources.

Warnings: handoff example requires user editor submit (not autonomous); custom-compaction example comments do not override actual firstKeptEntryId semantics; generic serialization truncates tool results and omits thinking; API availability is not permission system/OS containment. SDK sessions do not automatically receive CLI built-in MCP/codemode/tool-search wiring.

## Executed checks and limitations

During earlier analysis on baseline HEAD:

```text
python3 -m unittest discover -s tests -t tests
Ran 723 tests in 117.448s
OK (skipped=1)
```

This is CC baseline test evidence only. Not rerun as Pi acceptance. No new real worker/LLM run, automatic continuity drill, SQLite driver install, clean-machine package install, HTTP auth test, release action or comparative wrap-quality run executed. Current documentation preparation uses static file/link/coverage/archive checks only. Reproduce with `node anjir-pi/scripts/check-docs.mjs`; output and boundaries are recorded in [preparation report](evidence/preparation/REPORT.md). Requirement mapping is in [TRACEABILITY](TRACEABILITY.md). These checks do not establish semantic completeness without review.
