# Discussion capture — execution preparation

Captured: 2026-10-13. Status: **user-approved direction; implementation details require D0**.

This file preserves the conversation's scope so it is not lost during a later session. It is a historical capture and coverage index, **not a second owner of current requirements or task status**. PRD owns requirements; DECISIONS owns authority; SPEC owns acceptance; TASKS owns status. Earlier source documents remain byte-for-byte in [archive](archive/ff6b057/README.md).

## User's product statement

> filosofi anjir yang terpenting adalah user cuma akses ke satu sesi (disebut PM/Project Manager) dan PM yang menjadi orchestrator untuk menyelesaikan pekerjaan -> mengumpulkan requirement -> menugaskan agent/worker untuk menulis spec -> menugaskan agent/worker review spec dan kembalikan ke author jika masih ada blocker -> menugaskan agent/worker untuk menulis plan -> menugaskan agent/worker untuk review plan dan kembalikan ke author jika masih ada blocker -> menugaskan agent/worker untuk dry run -> menugaskan agent/worker untuk menulis code -> menugaskan agent/worker untuk melakukan QA dan semua test -> setelah selesai PM mebuat dokumentasi, PR, Merge, Tag dengan approval user. setelah selesai PM indentifikasi task berikutnya dan melakukan pola kerja yang sama. semua yang dilakukan harus bisa terus berlangsung tanpa hitl kecual gate yang memang butuh approval user. di anjir-pi harness bisa dipersempit hanya pi dan cc saja.

## User's identity and continuity additions

> satu yang penting sebagai bagian dari foundation adalah konsep actor, seat, room (occupancy) [...] kalau occupancy ini bisa di develop di awal mungkin lebih baik daripada di develop menyusul seperti anjir cc sekarang yang menyebabkan banyak hal yang harus diubah.

> kedua adalah fungsi anjir wrap [...] bisa ditrigger manual user atau otomatis sebelum handoff/refresh sesi. [...] proses reload/refresh bisa dengan tidak harus benar2 menutup sesi namun bisa dengan compact atau clear, yang penting setelahnya actor tau siapa dia, menempati seat apa, di room mana (anjir whoami) dan tahu pekerjaan yang harus dilakukan berikutnya tanpa perlu menunggu campur tangan user

## User's installation and future-interface additions

> struktur repo: anjir-pi/ akan hidup di dalam anjir/

> anjir di desain untuk menjadi public product/repo yang bisa diisntall dengan mudah di mesin lain.

> di Roadmap nanti akan dibuat UI (mungkin web) dan konsep virtual office, anjir-pi harus disiapkan untuk mendukung ini, dari sisi api dan lain2

The user explicitly agreed to the architecture responses following these statements, then requested execution preparation without losing the discussion. This authorizes documenting the preparation, not publication, global installation, repository merge, or unreviewed F0 implementation.

## Coverage index

| Topic retained | Current owner |
|---|---|
| One PM entrypoint; user is not worker courier/scheduler | PRD R-01; D-012 |
| Complete requirement → spec/review → plan/review → dry-run → code → QA → release workflow | PRD R-02; SPEC W-01–W-04 |
| Autonomous revision loops, next approved task, bounded retry/stall policy | PRD R-03/R-04; SPEC W-05/W-06 |
| Explicit user approvals; scope/revision binding; no implicit approval from questions/prose | PRD R-05; SPEC W-07 |
| Pi and optional Claude Code only; no Python coordinator dependency | PRD R-06; D-017 |
| Actor/persona, Seat/contract, Room, Occupancy, runtime/model/task are distinct | PRD R-07; D-014; SPEC I-01–I-06 |
| Same Actor across project-scoped Seat contexts; no cross-project leakage | PRD R-08; SPEC I-03/I-04 |
| Headless provenance without fabricating persistent Actor; reviewer independence | PRD R-07/R-09; SPEC I-05/W-03 |
| Parallel occupancy in one project remains OPEN | DECISIONS D-014/D-023 |
| Authoritative whoami after context loss; ambiguous identity cannot act with authority | PRD R-10; SPEC I-06 |
| Wrap combines deterministic snapshot and narrative; file artifact, raw-source references | PRD R-11; SPEC C-01/C-02 |
| Manual and automatic wrap before handoff/refresh/compaction | PRD R-11/R-12; SPEC C-03 |
| Compact/reset/handover differ; no need to close UI/process for every refresh | PLANNING continuity; SPEC C-04 |
| Automatic continuation, results arriving during refresh, explicit stop respected | PRD R-12; SPEC C-05–C-08 |
| SQLite state separate from transcript; early durability, deduplication/reconciliation | PRD R-13; D-015; SPEC F-03/C-06 |
| Self-contained anjir/anjir-pi, one package, no speculative monorepo tooling | D-013; PLANNING layout |
| Pi package/extension entrypoint, core independent of host, future standalone fallback | D-016/D-020 |
| TypeScript/Node/npm/tsc/Vitest/TypeBox/SQLite direction; driver is not yet chosen | PLANNING stack; D-018 |
| Public installability, portable data paths, clean-machine smoke, migrations, uninstall preservation | PRD R-14; SPEC P-01–P-05 |
| Host-provided dependencies not bundled; compatibility tested, npm name unresolved | PLANNING packaging; SPEC P-02 |
| CC optional executable/auth configuration; no dependence on Python ANJIR | SPEC P-03; PLANNING workers |
| API-ready application, structured commands/queries, principal separation | PRD R-15/R-16; SPEC A-01–A-04 |
| Persisted events/cursors, snapshot+subscribe, no requirement for full event sourcing | PLANNING API; SPEC A-05 |
| Virtual office reflects actual domain state, not transcript animation | PRD R-17; SPEC A-06 |
| Embedded service first; future independent service host; one scheduler owner | D-020; SPEC A-07 |
| Public release allowlist/license/dependency and Git-history privacy review | SPEC P-04/P-05; TASKS D0-07 |
| CC roadmap requirements including planned FA/FH/R1/P1/P2, not only shipped features | SOURCES; PRD R-18 |
| Isolation, no automatic release in initial probes, no prompt-only security | SPEC S-01–S-04 |
| No unsupported Pi-vs-CC summary quality/cost claims | SPEC C-09/B-01; SOURCES |
| Original F0/M0 fake-port, boundary, error and benchmark tests retained | SPEC F-01–F-06/R-01–R-05/B-01 |
| Future concurrency and controlled self-extension retained, not early implementation scope | PRD R-19; ROADMAP G5/G6 |

## Important qualifications retained

- Minimal delegation is a runtime proof, **not** the first usable ANJIR product.
- User has approved direction, not every unresolved schema/cardinality/authentication/driver detail.
- One logical PM interface need not be one immortal conversation/context window.
- Role assignment alone does not confer routing authority or independent-review eligibility.
- Worktrees, cwd, tool annotations and prompts are not OS isolation.
- `agent_end`, prompt acceptance, zero process exit or reassuring text are not task acceptance.
- Compaction may be better suited mechanically, but quality superiority has not been measured.
- Wrap storage in current CC accepts agent-written stdin and writes SQLite; it does not itself summarize a full session into a file.
- Approval granularity for PR/merge/tag and next-task scope remain design questions.
- Persisted event log is not a commitment to full event sourcing, distributed daemons or multi-machine operation.
- Pi 1.2.0 is now installed; earlier 1.1.0 inspections remain historical evidence, not current version facts.
- Fast-forward of local master was not approved; do not retry it under this preparation request.
