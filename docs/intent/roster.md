# ROSTER, COMPETENCE, SYNC — the right worker for each task

## User's words

2026-11-02 05:10 WIB, verbatim: "Ok, rooster sepertinya sudah saatnya diperbaiki"

2026-11-02 05:10 WIB, verbatim, the answer to the pm's first scope proposal: "Ya, desain dulu"

2026-11-02 06:07 WIB, verbatim: "jangan pakai nama yang ambigu"

2026-11-02 06:09 WIB, verbatim: "setuju penamaan baru, tapi pembagian seat masih kurang, identifikasi pekerjaan yang belum memiliki seat"

2026-11-02 06:13 WIB, verbatim: "ini kita bicara seat untuk keseluruhan anjir kan? bisa digunakan di project/repo mana saja. tapi brief anda sebagian masih spesifik seolah untuk pekerjaan repo anjir saja, begitu juga komposisi seatnya, anda ngga melihat kebutuhan lintas project secara keseluruhan."

2026-11-02 06:28 WIB, verbatim: "contoh kedua, misal di pekerjaan UI5 saya, ada part front-end (js/ts, xml) ada part backend (abap, cds). hampir semua model bisa jadi kuat di js/ts, tapi ngga semua model kuat di abap. lalu kompleksitas, project ui5 kecil ngga butuh developer kelas berat, tapi project sekala besar harus dilihat per task dan dibagi ke masing2 tier developer. begitu juga project2 lain sejenis yang punya banyak bahasa program, banyak stack. di satu stack saja kita harus bisa memilah dan meilih seat dan actor mana yang cocok. ini bukan sekedar pertanyaan bisa atau tidak, tapi apakah sudah ada aturan dan mekanisme untuk menunjang itu?"

2026-11-02 06:33 WIB, verbatim: "setuju. skala project bisa bergerak, kompetensi actor bisa berubah seiring pemakaian/update, bisa jadi di test awal score bagus, tapi ketika mengerjakan real task bisa jadi baru terlihat performa aslinya. mekanisme seperti apa untuk maintain hasil2 test ini? dan karena anjir berjalan di beberapa mesin, harus ada mekanisme untuk menyamakan data2 tersebut, atau opsi sentralized."

2026-11-02 06:39 WIB, verbatim: "OK opsi 1 dan pecah tiga slice, perbarui design note dari pengalaman sebelumnya yang estimasi tidak sesuai dengan kenyataan, saya mau pekerjaan ini jadikan goal prioritas satu dengan syarat tetap dibuat sederhana dan minim impact terhadap existing proses. setiap temuan diklasifikasikan apakah harus ditutup atau menyusul saat benar-benar digunakan. kejadian sebelumnya terlalu banyak waktu terbuang menebak sesuatu padahal belum dijalankan, ini bagus untuk preventif, tapi sekali lagi harus dengan pertimbangan matang agar tidak membuang waktu dan biaya. kategori \"menebak\" ini termasuk menulis code untuh di plan dan dry run padahal belum tentu benar dan effort yang sama tetap harus diulang dan diverifikasi saat implementasi (writing code). identifikasi lagi apa yang kurang dan belum pas."

## In plain words

Today each job can have two names, new projects start with empty seats, and the choice of model for a task lives in the pm's head. After this work each job has one clear name for any project. Each task says which language and how hard it is. anjir shows which worker fits, based on how that worker did on real tasks. All machines see the same record.

This is goal priority one. It must stay simple and change the running process as little as possible.

## Decided by the user

- Option 1 for machines: each machine keeps its own append-only events and exchanges them through one hub on the VPS.
- Three slices, in order: ROSTER, COMPETENCE, SYNC.
- Priority one, simple, minimal impact on the existing process.
- Every finding is classified as close now or follow when used.
- Guessing costs are limited, and this covers full code in plans and dry runs.

## The seat list (21, names approved 06:09, composition from the 06:13 table)

Manage: `project-manager`, `senior-advisor`, `process-auditor`.
Design: `external-researcher`, `spike-investigator`, `design-writer`, `ui-designer`, `spec-writer`, `spec-reviewer`, `plan-writer`, `plan-reviewer`, `plan-dry-runner`.
Build: `code-writer`, `code-reviewer`.
Test: `behavior-verifier`, `test-suite-runner`, `test-quality-auditor`, `security-reviewer`.
Operate: `system-operator`.
Documents and support: `document-writer`, `mechanical-worker`.

Domain knowledge stays out of seats. It belongs to actors or the project brief.

Seat briefs, status against the old list, and limits:

| Seat | Status | Brief | Limit |
| --- | --- | --- | --- |
| `project-manager` | kept (`pm`) | Coordination, state, routing, closing work | Writes no work artifacts |
| `senior-advisor` | kept (`co-pm`) | Advice on architecture, assumptions, consistency | Holds no decision |
| `process-auditor` | new | Studies repeated mistakes, proposes process fixes | Does not judge own work |
| `external-researcher` | new | Outside research, sourced report | Changes no system |
| `spike-investigator` | new | Answers one unknown by experiment | Result is not product |
| `design-writer` | new | User needs into a design note | Takes no decision |
| `ui-designer` | new | Designs application flow and screens | Writes no product code |
| `spec-writer` | kept (`spec-author`) | Needs and evidence into a normative spec | Takes no user decision |
| `spec-reviewer` | merged (`ba`, `fabian`) | Judges a spec against the original need | Does not judge code |
| `plan-writer` | kept (`plan-author`) | Spec and system state into a work plan | Changes no spec decision |
| `plan-reviewer` | kept (`plan-review`) | Judges feasibility and risk of a plan | Does not execute the plan |
| `plan-dry-runner` | kept (`dry-run`) | Tries the plan as written in a separate copy | Touches no working system |
| `code-writer` | merged (`dev`, `arya`, `developer-routine`, `developer-standard`) | Writes code, configuration and tests to plan | Does not judge own work |
| `code-reviewer` | kept (`code-review`) | Independent review of a change against the spec | Is not the change's author |
| `behavior-verifier` | merged (`qa`, `luna-maya`) | Verifies real behavior, including hands-on | Does not fix |
| `test-suite-runner` | new | Runs the full tests, keeps raw results | Does not fix |
| `test-quality-auditor` | new | Measures test strength, reports gaps | Does not fix |
| `security-reviewer` | new | Judges access, credentials, data, network exposure | Does not judge own work |
| `system-operator` | new | Installs, restarts, watches servers, devices, services | Access per project set by the user |
| `document-writer` | new | Manuals, reports, proposals, user material | Invents no facts |
| `mechanical-worker` | kept (`helper`) | Lookups, lists, summaries, file operations | Takes no decision |

Seat `reviewer` goes away. A seat is chosen per project; a small project does not use all of them.

## Tier and stack mechanism, agreed in principle 06:33 WIB

- Seat is the kind of work, actor is the ability. Example: one `code-writer` with actors `code-writer-high`, `code-writer-mid`, `code-writer-low`.
- Tier per task, first yes wins: dangerous or hidden failure, `high`; reasoning beyond a repo pattern, `high`; pattern to follow, `mid`; no reasoning and mechanically checkable, `low`.
- `plan-writer` labels each task with `stack` and `tier`; `plan-reviewer` checks them; `project-manager` announces the choice before sending, with no silent swap.
- Actor records model, stacks and highest tier per stack, for example `competence = { ts = "high", xml = "high", abap = "low" }`.
- `anjir seat-run` takes `--stack` and `--tier` and refuses an actor outside its competence before any model call, naming actors that fit.
- A task over two stacks is split where possible, otherwise it takes the harder requirement.
- Initial competence needs calibration tasks per stack.
- Project scale moves: seat and actor selection per project can change, and each change is recorded.

## Competence upkeep, agreed in principle 06:33 WIB

- One immutable event per finished task: actor, model and version, stack, tier, project, source, result, date, seat run id.
- Source weight: calibration, then review, then real-task, then production-defect. Real tasks weigh more than tests, recent events more than old ones.
- Signals: blocking `code-reviewer` findings, `behavior-verifier` failures, fix rounds, defects after release, cost, time. The score is computed, never written by hand.
- Statuses: `unproven` (tests only, small tasks), `proven`, `probation` (tier lowered, stricter review), `stale` (model changed or long unused, short retest), `retired` (only by the user's decision). Tests alone never give `proven`.
- Lowering may be automatic; raising to `high` needs the `project-manager`. `process-auditor` reviews scores periodically.
- N and failure thresholds are set by replay on seat-run history.

## Machine sync, option 1 detail

Events carry a unique id and a machine id, so a merge is safe to repeat. A machine pushes new events and pulls others while anjir runs. Scores are recomputed locally. With no hub, seat-run continues on local data and shows the data's age. Manual decisions such as `retired` are events too. `config.db` stays per machine for paths and credentials.

## Virtual office, approved 2026-11-02 07:00 WIB

2026-11-02 06:46 WIB, verbatim: "bayangkan ini sebagai kantor virtual yang didalamnya ada struktur organisasi beserta orang2 yang menempatinya dengan kompetensi yang berbeda2"

Company is the install, division a seat group, position a seat, employee an actor, brain a model, skill competence, grade tier, entrance test calibration, appraisal events and score, retraining `stale`, pension `retired`, project team occupancy, working hours lane quota, branch a machine, central archive the hub.

Additions: (1) a division field on seats; (2) an informational `reports_to` on seats; (3) actors name their lane, so remaining quota shows at selection, in COMPETENCE; (4) one actor may fill several seats, with competence on the actor and author independence kept.

Design points: one actor is one person with one model. A new model version is the same person, `stale`. A different model is a new employee with its own record. Person names stay on actors, position names on seats. The backlog virtual office idea reads this same data.

## Bottlenecks, approved 2026-11-02 06:56 WIB

2026-11-02 06:55 WIB, verbatim: "bottleneck selama ini kalau saya lihat: 1. menyerahkan semua porsi dev (code-writer) ke deepseek, sedang deepseek lambat, butuh reclas developer ada siapa saja dan mengerjakan task seperti apa 2. spec-plan dan reviewnya 3. menunggu quota openai 4. menunngu approval user padahal bisa jadi user sedang tidak ada solusinya? credit claude cloud masih ada $80 dari $250"

2026-11-02 06:56 WIB, verbatim: "OK keempatnya, catat di design note"

The four items covered by that OK:

1. `code-writer` actors. Initial placement, to be corrected by COMPETENCE data. DeepSeek stays but is no longer the default.

| Actor | Model | Lane | Tasks |
| --- | --- | --- | --- |
| `code-writer-high` | Sonnet 5.5 | Claude B | Hard logic, processes, security, dangerous failure |
| `code-writer-cloud` | Sonnet 5.5 | Claude cloud credit | Independent parallel tasks needing no local machine |
| `code-writer-mid` | GLM 5.3 | Z.ai | Pattern code, scripts; outside 13:00-17:00 WIB on weekdays |
| `code-writer-budget` | DeepSeek V4.1 | kenari | Medium non-urgent tasks, overnight, parallel |
| `code-writer-low` | Haiku 5.5 | Claude B | Docs, rename, tables, versions |

2. Standing substitutes when OpenAI quota runs out: work moves to a substitute and does not wait for reset. Review uses Opus on account B or Sonnet, on a model other than the author's. This changes the rule that the plan writer is Sol.

3. Approval classes.

| Class | Examples | Handling |
| --- | --- | --- |
| Run without asking | Model choice, work order, `follow-when-used` findings | pm decides and records |
| Advance permission per slice | Merge to master, tag, Mac install after gate and review pass | Runs automatically when all gates pass and no `close-now` finding is open |
| Always wait for the user | Data delete, unplanned production restart, new cost, intent change | Decision queue with a phone notice; other work continues |

A waiting decision stops only its own task. The user reads all open decisions as one summary on return.

4. Claude cloud credit: used for `code-writer-cloud` on parallel tasks. Tasks touching runner or tmux stay local. Stop at $20 remaining, kept as reserve.

Proposed with these on 06:55 and not named in the OK's four items, approved 2026-11-02 07:00 WIB: one revision round per document, one reviewer per document with a second only for high-risk slices, and a short ticket path for small tasks.

## Slices

ROSTER: the seat names with aliases, default actors, per-project selection, division and `reports_to` fields, one actor in several seats, allowed models per seat, doctor warnings, MP2 QA finding 5.

COMPETENCE: `stack` and `tier` on each task, actor competence, one event per finished task, status per actor, stack and tier.

SYNC: exchange of events and seat definitions through the VPS hub. Paths and credentials stay per machine.

## Simplification review, approved 2026-11-02 07:00 WIB

2026-11-02 06:43 WIB, verbatim: "enam penyederhanaan saya belum setuju karena malah membuang yang memang berharga"

2026-11-02 06:44 WIB, verbatim: "maksudnya tetap disederhanakan, tapi anda review lagi, mana yang perlu dibuang mana yang tidak, saya ngga mau terlalu sederhana yang ujungnya malah ngga sesuai dengan tujuan awal"

Each of the six proposals was judged against the goal. Kept simplifications:

- Old seat names work as aliases with a notice only until PI-N1 closes, then they are refused with the new name. No rename migration.
- Events reuse what seat-run records (verdict, model, time, cost). New fields: stack, tier, source, defect after release.
- The hub of option 1 is a JSONL file set on the VPS over ssh, with no new service. Offline work and append-only merge stay.

Rejected, because they break the goal:

- Warn-only competence: the user asked for a mechanism, so a run outside declared competence is refused from day one.
- Three statuses: model updates and retirement are in the user's goal, so all five stay.
- One single list: seat policy (which models a job allows) and actor ability (what a model can do) answer different questions, so both stay.

## Working rules, approved 2026-11-02 07:00 WIB

- Finding classes: `close-now` is wrong behaviour on real input, data or security harm, or a failed acceptance check. `follow-when-used` is everything else, recorded with the event that reopens it.
- Plans hold contracts, file targets and tests to pass. No full code.
- Dry run only for an irreversible step or an unproven assumption, and limited to that step. A spike replaces a long review of an unknown.
- The first working path runs early on real use; review follows what ran.
- Time is measured per slice and reported as actuals. No forecast is treated as a commitment.

These rules change `docs/process.md`, including "Every roadmap slice takes the full spec and plan path".

## Open unknowns needing a spike

- Occupancies and open-slice guards under old seat names: the rename must carry them; PI-N1 is open, so the spec checks `claude-after-ok` and `claude-two-blocks`.
- Stack and tier thresholds: replay on recorded seat runs when COMPETENCE starts.

## User approval

Option 1, the three slices and priority one: approved 2026-11-02 06:39 WIB. Bottleneck items: approved 06:56 WIB.

2026-11-02 07:00 WIB, verbatim: "setuju. setelah ini jelaskan lagi apa yang sudah diputuskan dan planning kerja berikutnya". This approves the five items the pm listed: the simplification review, the five working rules, the three spec-plan proposals, the four virtual office additions and the ROSTER start signal.

Not covered: moving `~/.anjir/roster.toml` into `~/.anjir/backups/`.

Self-review 2026-11-02 07:10 WIB: every decided choice read against the user's words above and against `docs/process.md` §2.23. No conflict found. Replay on data applies to COMPETENCE thresholds, not to ROSTER.

Rules: docs/process.md §2.12, §2.17.
