# Seat/occupancy slice intent record (no slice code yet)

## User words

> anw gimana kalau anjir dipakai untuk ngerjain 2 project berbeda di cwd/repo berbeda? berarti ada 2 sesi PM aktif, apakah akan tertukar ketika kirim message ke BA atau Developer?

(2026-09-28 15:25 WIB, question to the pm.)

> ya catat sebagai requirement slice seat/occupancy. intinya misal project A dikerjakan di 2 sesi PM dan BA, project B juga bisa dikerjakan di 2 sesi berbeda dengan actor PM dan BA.

(2026-09-28 15:28 WIB, replying to the pm's answer below.)

> Catat juga bahwa requirement ini bukan sekadar mendukung nama seat yang sama pada beberapa project. Seat harus dapat digunakan secara independen dalam scope masing-masing project.
> Actor yang sama boleh memiliki occupancy pada seat yang sama atau berbeda di beberapa project. Routing, provenance, handover, profile/brief, pending obligations, verdicts, blocks, dan state terkait seat tidak boleh tertukar antarproject.
> pm pada Project A dan pm pada Project B secara fungsional adalah dua seat contexts yang independen, meskipun definisi/contract seat PM dapat berasal dari template yang sama dan bahkan Actor yang mengisinya dapat sama.
> Jangan putuskan dari requirement ini apakah satu seat dalam project yang sama boleh memiliki beberapa occupancy simultan; itu tetap open question.
> Current project_id isolation dianggap safety behavior yang harus dipertahankan, bukan representasi final dari Seat/Occupancy.

(2026-09-28 15:37 WIB, clarifying the requirement.)

## Requirement

1. A seat is used independently within the scope of each project. This is more than allowing the same seat name in several projects.
2. `pm` in project A and `pm` in project B are two independent seat contexts, even when their seat definition/contract comes from the same template and even when the same Actor fills both.
3. The same Actor may hold occupancies on the same seat or on different seats across several projects.
4. Routing, provenance, handover, profile/brief, pending obligations, verdicts, blocks and every other seat-related state never cross between projects.
5. The current `project_id` isolation is safety behavior that must be kept. It is not the final representation of Seat/Occupancy.

Example (15:28): project A is worked by its own PM and BA sessions; project B by its own PM and BA sessions.

## Open question (not decided by this requirement)

- Whether one seat within the same project may have several simultaneous occupancies.

## Current behavior (pm, verified in code 2026-09-28 at master `ceb4b44`)

- One DB `~/.anjir/state.db` for all projects; `sessions.name` is a global primary key (`anjirlib/core/db.py:6`), `get_session` looks up by name only (`anjir.py:122`). A second live `pm` is refused by `upsert_session` (`anjir.py:139-149`): no silent swap.
- Sends are project-scoped: sender, recipient and conversation must share `project_id` (root-commit sha) unless the conversation was opened with `--cross-project` (`anjirlib/core/protocol.py:206-210`). Views (`status`, `inbox`, handoffs) are scoped to the current project by default (`anjir.py:1561,2246,2347`).
- The gap: one `roster.toml` beside the DB (`anjirlib/core/roster.py:21`), so the team and its seat keys are global. A second project's PM must take another name (for example `pm-b`) and then holds no seat: no profile, handover, standup or seat-keyed wrap.

## Scope source

Context and prior findings: `docs/research/2026-09-27-seat-occupancy-boundary.md` (Actor -> Occupancy -> Seat; scheduled after F3 and before Rooms rev 3). This file adds per-project occupancy of the same seat as a requirement. No slice code assigned yet; the pm assigns one in `docs/roadmap.md` when the slice starts.

## User words (acceptance)

> Sudah cukup. Satu tambahan: tandai requirement multi-project ini sebagai acceptance scenario wajib untuk slice Seat/Occupancy nanti, bukan hanya prose requirement.
> Minimal scenario harus membuktikan:
> - Project A dan B dapat aktif bersamaan dengan seat PM/BA masing-masing.
> - Actor yang sama boleh occupy seat pada kedua project.
> - Routing A → seat A berhasil; accidental A → seat B ditolak.
> - Handover, provenance, pending obligations, verdict/block, profile/brief, dan state tidak bocor antarproject.
> - Existing project_id isolation tetap menjadi safety invariant.
> - Jangan menentukan parallel occupancy dalam project yang sama; tetap OPEN.
> Tidak perlu merancang schema, CLI, migration, atau cardinality sekarang. Setelah dicatat, park Seat/Occupancy dan kembali ke critical path/handover.

(2026-09-28 15:39 WIB.)

## Mandatory acceptance scenario (binding for the Seat/Occupancy slice)

The slice is not done until one executable scenario proves all of these:

- AC1. Projects A and B are active at the same time, each with its own PM and BA seat.
- AC2. The same Actor occupies a seat in both projects.
- AC3. Routing from A to seat A succeeds; an accidental send from A to seat B is refused.
- AC4. Handover, provenance, pending obligations, verdicts/blocks, profile/brief and seat state do not leak between projects.
- AC5. The existing `project_id` isolation still holds as a safety invariant.
- AC6. Parallel occupancy of one seat within the same project is not decided: the scenario neither requires nor forbids it (stays OPEN).

Out of scope now: schema, CLI, migration and cardinality design. Status: parked 2026-09-28 by the user; work returns to the critical path.

## Transitional behavior until this slice (user 2026-09-28 15:43 WIB, option (b))

Persistent named seats use the C1 `roster.toml`; headless functional seats use the profile in `roster.toml` that is attached to each run, until Seat/Occupancy integrates the model. One source of brief stays: no `docs/roles/<seat>.md` and no second profile source before this slice decides the final representation. Roadmap row approved as-is; parked until F11.

## Interim workaround

Until this slice, a second project runs in parallel with its own anjir home (`ANJIR_DB`), verified for Claude and Codex hooks on 2026-09-28: `docs/research/2026-09-28-multi-project-anjir-db.md`.

## User words (2026-10-11): parallel occupancy, project identity, Actor, the cut

All times WIB, to the pm (Opus 5.5, sessions 5cad25bf and a7252c60).

> untuk anjir handle multiple project dengan pm berbeda per project itu sudah atau belum ya Pak?

(17:20. Answer: not as a feature; workaround one `ANJIR_DB` per project.)

> apakah satu seat dalam satu project boleh diduduki beberapa sesi sekaligus. contoh realnya gimana Pak?

(17:22. The pm proposed: decided per kind of seat, as a seat attribute (single or pool), not one global rule. Coordinator `pm`: single, except the handover window. Pool seats (`developer-*`, `helper`): several sessions, messages addressed to a session. Reviewer seats: several per run, the verdict recorded per session and model, and the block rule names who may clear.)

> setuju

(17:24. Approves that direction. It answers the "Open question" above and AC6 as a direction only; no spec and no slice start.)

> lanjut bahas anjir handle multiple project in parallel dulu

(17:27.)

> 1. opsional dulu di awal
> 2. saat ini belum ada, tapi perlu dipikirkan mekanismenya
> ini sebenarnya tidak butuh keputusan saya, anda analisa dulu Pak

(17:31. Answers to the pm's two questions: (1) a combined view across projects, (2) two projects that come from one repository or template (fork). The project-identity mechanism is delegated to the pm.)

> pertimbangan FH1 dulu sebelum Seat/Occupancy apa pak?

(17:35. Answer: no dependency forces it; the one real reason is a backup and restore of the ledger before it is migrated.)

> ya, mendesak, karena anjir sekarang hanya menangani dirinya sendiri, sementara saya harus menguji anjir untuk menangani project lain juga. kedua saya dituntut untuk rollout anjir ke mesin lain, yang mana kerja parallel dibutuhkan di mesin tersebut. implementasi ini harus cepat. ada masukan?

(17:39.)

> apa pro/con AC2 pertama dan kedua, dari situ saya bisa putuskan, tanpa analisa dari anda keputusan saya hanya akan berujung salah dan jadi bola panas

(17:42.)

> keputusan terbuka apa yang ada di Actor?

(17:45.)

> no 2 dibuat lebih sederhana dulu, toh masing2 harness mencatat chat history yang bisa diambil sewaktu2, termasuk sesi headless?

(17:47. "no 2" = what the persistent context of an Actor is. Accepted by the pm: in the first version it is pointers to the harness history plus the existing per-seat handoff; no content store; it does not depend on the memory spike M0.)

> bahas no 3 dulu, apa yang masih belum jelas?

(17:49. "no 3" = how a live session is bound to an Actor.)

> 1. Definisi actor benar, tanpa model binding. Tapi akan lebih mudah jika actor langsung bind ke model, dan ini langsung menutup poin 3. Untuk keahlian lebih baik menempel di seat. Jadi aktor benar-benar karakternya, ketika menempel di seat apa dia harus menguasai keahlian yg didefinisikan di seat itu. Atau ada masukan?
> 2. Headless tetap butuh actor, tujuannya lebih ke visualisasi nanti di virtual office, jadi jelas siapa sedang mengerjakan apa dan duduk di seat mana, plus berada di room mana.
> 3. Jika poin 1 dipilih actor bind ke model, poin ini jadi jelas.

(18:32. Answers to: (1) is an Actor the agent/persona entry of the configuration, (2) is a persona that runs headless still that Actor, (3) is a model change the same Actor. Point 2 replaces the line of 2026-09-27 "Headless or per-run work does not create a persistent Actor" in `docs/research/2026-09-27-seat-occupancy-boundary.md` and the pm answer Q4 of 2026-10-01. Point 1 moves expertise from the agent (R5 of `docs/intent/fh-discussion.md`) to the seat.)

> Ya

(18:37. To the pm's stated scope: "AC2 masuk irisan pertama dengan Actor versi tipis di atas. Belum berarti slice dimulai." The thin Actor: a list of actors (name, model), a default actor per seat in the project's placement, the actor recorded on every session and seat run. Left for the second cut: `config.db`, UI CRUD, persona format, Rooms.)

> Ya. Sprint ya Pak, harus diatur agar selesai dengan cepat

(18:57. To the pm's stated scope: "slice `SO` dimulai sampai PR siap, dengan urutan di atas. Tidak mencakup merge." Order: branch `so` from master with the owed records as first commit; pm design note; spec by the spec-author seat, BA review; ordinary plan, plan review with dry run; development, code review, QA; PR at the end. In parallel and without code: a clean-install trial of `scripts/install.sh`, on a machine the user names.)

> Jangan pakai atria, lama

(19:05. Sent while the pm (Opus 5.5, session 82f3eee2) prepared the review of the design note by Atria that `docs/process.md` §2.12 names. The pm applied it to the slice SO: the note review ran on Sonnet 5.5, and Atria is not a candidate for the BA review. Whether §2.12 changes for later slices was not asked and is not decided.)

> seat PM model Opus di claude sendiri memakan banyak limit, jadi sebaiknya tidak ditambah beban penggunaan sonnet. masih ada glm di zai yang belum terpakai

(19:37. Sent after the pm (Opus 5.5, session 92cef925) reported the Claude five-hour reading of 39% (4% at 19:04) and had started note review round 3 on Sonnet 5.5 (run `r-09edd0cabc3d`). The pm applied it to the slice SO: no further Sonnet run is started; reviews and helper runs that would have gone to Sonnet go to GLM on the Z.ai plan (0 of 2000 and 0 of 10000 used at 19:35). The running round 3 was not stopped: the user did not ask for that, and a block clears only with the same reviewer's `OK` (`docs/process.md` §2.2 text on "the same reviewer"). Whether this changes the routing table of `docs/process.md` §2.17 for later slices was not asked and is not decided.)

> setuju, OK GLM menggantikan Sonnet, ada glm flash dan bukan, yang bukan flash harusnya lebih capable, tapi terserah anda

(19:44. Answer to the pm's proposal of 19:43: "`OK` dari GLM atas review penuh Revision 5 menggantikan `OK` Sonnet, sehingga tidak ada run Sonnet lagi. Setuju?" It covers the note review of the slice SO only: the open Sonnet block of round 3 (`r-09edd0cabc3d`) is cleared by the `OK` of the GLM reviewer on a full review, against the "same reviewer" text of `docs/process.md`. The choice between GLM flash and GLM non-flash is left to the pm; round 4 already runs on `zai/glm-5.3`, the non-flash model.)

> di codex sebenarnya terra bukan satu2nya, coba ambil list model dari codex

(19:55. The pm listed the ten models of `codex debug models` and offered to try `gpt-6.1-sol` on one run before the spec-author model is chosen.)

> uji gpt-6.1-sol dulu satu run

(20:01. The pm ran the trial as a line-by-line check of the spec author's fact file, a check that was owed before the spec brief. It took two runs: the first was blocked by the pm's own launch form. Which model writes the spec is the user's decision and is not decided by these words.)

> setuju, pakai gpt-6.1-sol

(20:16. Answer to the pm's proposal, shown at 20:18 by the earlier pm session and again in full by its successor: "spec revisi 2 ditulis `gpt-6.1-sol`, bukan Terra ... Plan dan first pass tetap Terra sampai kuota run spec terukur. Setuju?" The words cover the model of the spec revision 2 run only.)

> setuju juga penolakan no-actor

(20:17. Answer to the open point the pm listed at 20:16: the `no-actor` refusal of D5 in `docs/intent/so.md`, in the words shown to the user: a run in a team seat without a character is refused; started with `--override` it runs and records no character. The spec author run `r-9aea6b6672f7` had started one minute earlier with a brief that calls this refusal "pending the user"; the run is not stopped.)

## User words (2026-10-14)

The pm showed three points for slice SO on 2026-10-13 22:45 WIB and again on 2026-10-14: (1) the developer writes tests and code per task from the spec and the plan, on `gpt-6.1-sol` through Codex, not DeepSeek; (2) the plan review goes to `zai/glm-5.3`, the literal dry run is dropped for this slice, and the pm runs the full suite in a fresh clone after every task; (3) this departs from `docs/process.md` §2.12 (the plan carries exact code) and the §2.17 routing table (developer = DeepSeek), for slice SO only.

> gpt 6.1 sol ada di pi, sesi online, bisa pakai itu saja? jangan codex headless

(09:10. A question, not an approval. The pm answered with two ways: the interactive Pi session with briefs handed over by the user, or `pi -p` through `anjir seat-run`.)

> kemarin sudah bisa komunikasi dengan sesi pi di mesin lain, berarti mekanismenya sudah tergambar, bisa langsung diadaptasi resmi di anjir? effortnya berapa besar?

(09:29. A question. The pm answered: yesterday's exchange did not go through anjir; a Pi adapter is a slice of its own after SO, and messaging across machines a larger one. No order was given for either.)

> coba manual ya, tapi kalau ada pertanyaan dari sesi pi gimana? manual juga copy-paste ke sini?

(09:31. The developer of slice SO is `gpt-6.1-sol` in the user's interactive Pi session, without anjir integration. The pm answered the question with a file exchange in the task copy: `BRIEF.md`, `QUESTIONS.md`, `ANSWERS.md`, `DONE.md`.)

> di mesin ini, setuju butir 2 dan 3

(09:36. The Pi session runs on this machine. Points 2 and 3 above are approved, for slice SO only.)

## Requirement changes of 2026-10-11

- AC6 and the "Open question": answered as a direction (17:24). The first cut keeps today's rule (one live session per seat address, headless runs unchecked) and adds no seat attribute; the single/pool attribute belongs to the second cut.
- AC2 is proven in the first cut with the thin Actor (18:37).
- An Actor is bound to one model; several actors may share a model; expertise belongs to the seat (18:32).
- Every headless run carries an Actor (18:32).
- Design record of the cut: `docs/intent/so.md` "Revision 6" (earlier revisions: `8cc9f9e`, `10bf580`, `de51720`, `b2e7f27`).
