# PX intent record (process optimization before the next feature slices)

Recorded by the pm (session claude-056ffe1d) on 2026-09-30. User words are verbatim, WIB times.
PX exists because F9 (0.17.1, PR #14) spent 4 h 20 m of about 6 h 20 m in seven code-review rounds on a
static patch scanner. The analysis behind every point is in
`docs/research/2026-09-30-phase-durations.md` (phase table per slice, causes of F3/F6/F9 cost, retro-wide
recurring problems with citations).

## User words

> Coba jelaskan kendala code review tadi? Apa benar code review ini jadi proses terpanjang di f9 ini dibanding slice sebelumnya. Kalau ada data perbandingan durasi spec/plan/code review per slice (tidak termasuk idle karena menunggu hitl) lebih bagus sebagai bahan analisa bersama di titik mana anjir harus lebih dioptimalkan

(05:52)

> setuju poin 1-3 dan 4, merge pr#14, clean up. chezmoi dan lainnya kita bahas setelahnya

(06:11; points 1-4 below)

> setuju, catat di decisions dan memory. sebenarnya ada model2 murah lain bahkan free yang cukup bagus untuk kerjaan coding, cuma belum pernah dicoba aja. mungkin bisa jadi alternatif.

(06:40; Terra fix-routing decision row; cheap/free models are a pilot candidate, not adopted)

> setuju, tambahkan keduanya ke daftar optimasi.

(06:45; points 5-6)

> ok 1-7

(06:55; points 7-13, numbered 1-7 in that proposal)

> nah ini maksudnya, kalau tidak saya tanya mungkin anda langsung eksekusi F12 sebagai slice berikutnya. sedang harusnya 13 poin perbaikan itu dikerjakan dulu, supaya "slice berikutnya" F12,F13,dst itu sebagai bukti optimasi yang dilakukan berhasil ke arah positif dan setelah beberapa slice bisa kita review lagi. setuju PX dulu, kalau saya malah mau 13 poin itu masuk di PX, tapi kalau kamu ada pertimbangan lain silahkan, kita diskusi dulu.

(07:00)

> 1 setuju, 2 saya kembalikan ke anda yang lebih tau urutan yang "benar" seperti apa.
> sesi ini context sudah 40%, kalau eksekusi PX di sesi fresh jangan sampai ada context/poin perbaikan yang terlewat.
> roadmap berarti harus diupdate dengan tambahan px ini(?)

(07:03; "1" = PX split into PX1/PX2/PX3 as three sequential PRs; "2" = order after PX delegated to the pm)

## The 13 points (all in PX; each must be traceable to a PX sub-slice acceptance criterion)

| # | Point | Evidence | Sub-slice |
| --- | --- | --- | --- |
| 1 | Shared runtime guard in `tests/support.py` for every moved name (name -> owning module map, from F6-F11 and F9); new slices add no per-slice static scanner. Existing F6-F11/F9 scanners are frozen, not deleted (deletion needs its own user OK). | F9 code review rounds 1-5; scanners also caused extra rounds in F6, F7, F10, F11 | PX2 |
| 2 | Spec template states the structural-test threat model up front ("catch honest patches that silently miss moved code, not deliberate evasion"), so BA and plan review can test its bounds. | F9 spec §4 was unbounded; BA, plan review and dry run passed it | PX1 |
| 3 | Round cap: two blocking rounds on the same component trigger a pm design review, not another patch. | F9 rounds 3-5 | PX1 |
| 4 | Built-in metrics: anjir records every seat run (slice, phase, seat, model, start, end, verdict) in its DB and reports durations per phase. | Phase table needed transcript scraping plus review headers; gaps for F4-F8 and F6 code review | PX3 |
| 5 | Risk-targeted dry run: per commit, with a chosen mutation set, not full execution of every mutation on both interpreters. | F6 dry run rev 1 161 min, rev 2 46 min | PX1 |
| 6 | Developer checkpoints: one commit per task, so a provider failure resumes instead of redoing work. | F6: two kenari HTTP 502 stops, a non-parsing file left behind | PX1 |
| 7 | `scripts/release.sh <version>`: bumps pyproject, `uv.lock`, CHANGELOG and roadmap, runs the packaging gate; the version is chosen when the PR is ready to merge, not in the spec; plans call the script instead of hand-written rebase blocks. | PR #11 re-versioned 0.15.2 -> 0.16.1; F10/F11 plan Commit C rebase blocks wrong; F9 bump+CHANGELOG atomic gate | PX2 |
| 8 | Before the spec, the pm supplies an AST name-ownership table (callers, patch targets per moved name) as mandatory spec input (script or CBM). | Spec/plan revision 1 blocked in F7, F10, F11, F9; five owner-correction decision rows | PX2 |
| 9 | The pm writes the retro from data (seat-run metrics, commits, review records); the developer adds only a "plan ambiguities" section. | F10, F11, F9 retros needed pm corrections (copied facts from earlier retros) | PX3 |
| 10 | Fixed skip policy: test/docstring-only fix -> no QA rerun; product contract change -> targeted QA rerun; commit boundary or test count change -> new dry run; otherwise targeted re-review of changed lines. | Eight ad hoc decision rows citing "F6/F11 precedent" | PX1 |
| 11 | Standard brief: all seat logs and temporary files under `.devrun/` in the working tree, `.devrun/` in `.gitignore`, pm checks for paths outside the worktree before each commit. | F11 logs to /private/tmp; F9 `.devrun/` needed `--force` on worktree removal; F4-F7 stdin/`cd`/`..` incidents | PX1 (brief) + PX2 (`.gitignore`) |
| 12 | Fix the `CLAUDE_CODE_SESSION_ATTENDED` leak so the suite passes without `env -i` (`anjirlib/core/handoffs.py:445`; 3 tests fail otherwise). | Open since F4 retro | PX2 |
| 13 | Every carry-over gets an owner slice and date in the roadmap, or an ordered FA backlog row. | FA carry-overs and "for a later slice" notes grow each slice | PX1 |

Related decision (not a PX point, already binding): code-review fixes on test infrastructure go to Terra;
DeepSeek stays the default developer (`docs/decisions.md`, 2026-09-30).

## Sub-slices (user OK 07:03)

- **PX1 — process rules** (points 2, 3, 5, 6, 10, 11 brief part, 13): documents and config only (spec/plan/brief templates, roster profiles where a rule belongs to a seat, `docs/decisions.md`, roadmap carry-over owners). Own PR.
- **PX2 — test and tool infrastructure** (points 1, 7, 8, 11 `.gitignore` part, 12): code in `tests/` and `scripts/`. Runs under the PX1 rules. Own PR.
- **PX3 — metrics** (points 4, 9): product feature with a full spec (DB schema, recording, report). Runs under the PX1 rules and PX2 tooling. Own PR. Must land before the first proof slice so that slice is measured automatically.

## Order after PX (delegated to the pm, 07:03)

F12 -> F13 -> Seat/Occupancy (decision row 2026-09-30). The proof slices are compared against the baseline
in `docs/research/2026-09-30-phase-durations.md` (F10, F11, F9), and the user reviews the effect after a few
slices.

pm annotation 2026-09-30 07:45: the user added FH after F13 at 07:40 (`docs/intent/fh.md`); the order is now
PX1 -> PX2 -> PX3 -> F12 -> F13 -> FH -> Seat/Occupancy (decision row "FH (health and maintenance ...)").
pm annotation 2026-09-30 08:20: the user withdrew "FH before Seat/Occupancy" at 08:11 (decision row "FH order and config
persistence revised"); PX1 -> PX2 -> PX3 -> F12 -> F13 is unchanged, FH capabilities are placed by dependency.

## User answers to BA PX1 rev 1 questions (2026-09-30 07:3x WIB, AskUserQuestion; options proposed by the pm)

- `scripts/capacity.sh` Z.ai `jq` bug: "Masuk PX2 (Recommended)" -> PX2 scope gains this fix (tooling in `scripts/`).
- Cheap/free model pilot and measurement of the Terra fix-routing rule: "Review setelah F13 (Recommended)" -> the Terra rule is measured by PX3 metrics during F12/F13; the pilot is a backlog row triggered by the joint review with the user after F13.
- PM fitness test: "Backlog, trigger (Recommended)" -> stays deferred; backlog row triggered when a cheaper model is considered for the pm seat.
- BA question 4 (`/tmp/f7cr_*` deletion) needed no answer: the pm verified 07:3x that no `/tmp/f7cr_*` or `/private/tmp/f7cr_*` path exists.

## User words on the PX1 spec restructure (2026-09-30)

> maksdunya kesalahan itu sudah ada dari level spec yang udah kita sepakati soluisnya kenapa ngga dilakukan di level spec tadi?

(09:52)

> SEKALI LAGI ini sudah salah dari level spec, kalau spec benar, plan ngga akan kayak gini. JADI ANDA AKAN LAKUKAN APA?

(09:55)

> ok setuju, lanjut perbaikan spec

(10:00; approves the pm plan: one rules source `docs/process.md`, pointers in templates, roster and briefs, carry-over owners only in the roadmap, containment script to PX2, plan as a task list with criteria; decision row "PX1 spec-level design review". The OK covers the spec revision and its BA review.)

## User words on PX1 release and PX2 start (2026-09-30)

> merge PR #15 dan tag v0.17.2

(11:36; PR #15 merged as `e0129c1`, tag `v0.17.2` pushed.)

> setuju, lanjut update roster live

(11:49; approves the pm mapping of `docs/process.md` pointers onto the live `~/.anjir/roster.toml` seats.)

> ok lanjut PX2 tanpa hitl

(11:50. The pm reads this as the F9 run mode: run the PX2 pipeline without asking the user (spec, BA, plan, reviews, dry runs, development, commits, host gates, code review, QA, release docs commit, push and PR), deciding findings from evidence and logging decisions. Merge, tag and any deletion still wait for the user's explicit OK.)

## User words on pm session refresh and quota (2026-09-30)

> harus dipikirkan metode yang cepat, atau kalau perlu tools pihak ketiga itu anda sebagai pm harus cari tau. kalau panggilan opus masih sebayak ini untuk pekerjaan review plan maka saya yakin banget quota pro setelah 1 oktober ngga akan cukup. quota max saja dalam dua hari terakhir bertambah >25%

(14:17)

> poin 1 kan seharusnya memang begitu, sudah ada keputusannya dari beberapa hari lalu, tapi masalahnya anda ngga pernah self refresh sesi anda kecuali saya minta. contoh sesi ini context 62% tapi anda masih tenang2 aja. jelaskan dulu kenapa begitu?

(14:34)

> tapi anda pernah kok 1x ngasih saran untuk refresh dan anda spesifik bilang context 50 sekian persen, jadi anda tau dong? aturan kabur itu alasan anda. coba kasih skenario perbaikannya seperti apa

(14:37)

> skenario 1-4 saya setuju

(14:40; approves: 1 `anjir context` prints the caller session's context percentage; 2 thresholds: at 50% or more the pm refreshes at the next task or slice boundary, at 60% or more `anjir gate` refuses commits by the pm session until wrap and handover ran; 3 refresh stays automatic via wrap, handover and pm-relay; 4 every slice boundary (after merge and tag) triggers wrap and handover regardless of the percentage, as a new `docs/process.md` rule. Points 1-2 are a PX2 scope addition (anjir code); point 4 goes into PX2 Task 6.)

> 60% itu menurut saya sudah terlalu tinggi, maintain max 40%-50%

(15:22; the pm reads this as: the pm refreshes at the next task or slice boundary at 40% or more, and `anjir gate` refuses the pm session at 50% or more; replaces the 50/60 thresholds approved at 14:40.)

> munkin cara refresh sesi itu bisa disimplify dengan sekedar "anjir refresh me" udah melakukan semua step by step yang dibutuhkan untuk refresh sesi

(15:27)

> refresh ngga boleh kalau sedang ada background yg aktif kan?

(15:30)

> ok

(15:35; approves the pm proposal: `anjir refresh` as its own slice right after PX2, with the background-job pre-check and --wait.)

### User words on the roadmap proposal after PX2 (2026-09-30 evening)

> Mutmut untuk apa?

(18:47)

> Kenapa ga jadi didulukan mutmut?

(18:50; the pm had deferred mutmut to after PX3 metrics; the transcript of session claude-63f60c4f shows the 14:17 request for faster methods and third-party tools, and the 14:18 evidence that most PX2 Opus rounds concerned hand-written mutation tables, so the deferral is withdrawn.)

> Setuju. Tapi pr1 jangan jalan dulu

> Ok

(18:54; permission for the pytest pilot command.)

> Ok

(18:57; permission for the first mutmut run in a scratch clone.)

> Ok

(19:02; permission for the mutmut attempt with `tests_dir` limited to the module's test file.)

(Note on the 18:52 approval above: PR1 -> PX3 -> F12 -> F13; FH1 (`doctor` plus state backup/restore) after F13, FH2 (lifecycle states plus `gc`) after FH1, FH3 (configuration backup/restore) after `config.db`, per the 14:47 slice shape on `fh-intent`. The FH text here was corrected by the pm at 19:54 after the FH session cited the 14:47 shape; the user's 18:52 OK covered the earlier placement (FH1 `doctor` plus snapshot, FH2 backup/restore, FH3 `gc` after Seat/Occupancy), and the corrected placement awaits the user's confirmation; monitoring views, model-tier-routing shadow pilot and persona A/B as backlog rows triggered by PX3 data; Copilot review as the first code-review pass; PM fitness test after PX3; mutmut adopted from PR1 on for Python modules (plan drops manual mutation tables for Python; shell scripts keep manual mutations), with install permission. PR1 does not start until the user says so.)

> jadi ini hasil testnya gimana? positif apa ngga? masih ngga ngerti

(19:26; followed by clarifying questions 19:28-19:34 on what mutmut checks, who wrote the 43 survivors (DeepSeek V4.1 Flash, Task 6 developer; Opus reviewed with `OK`), and a flow comparing Opus, mutmut and both.)

> jadi siapa yg jalan dulu, mutmut atau opus?

(19:36)

> kalau masih ada blocking dari opus gimana?

(19:38)

> ok catat dulu

(19:41; approves the review order and blocking flow the pm stated at 19:37-19:39, recorded in `docs/decisions.md` row "Review order with mutmut".)

### User words on spec and plan writing (2026-09-30 evening)

> sekarang masalah tulis spec dan plan, cek https://github.com/FoundationAgents/MetaGPT ini, siapa tau pendekatan PRD lebih baik

(19:58; pm verdict: MetaGPT not adopted, its checks are structural only and it targets greenfield apps.)

> coba bandingkan kualitas spec dan plan yang ditulis superpowers dan tidak, siapa tau dari situ ketemu masalah dan solusinya

(20:12)

> coba cek superpowers, mungkin ada aturan/template yang bisa kita adopsi untuk menulis spec dan plan. menurut saya menulis plan dan spec ini bukan cuma tergantung model, tapi juga tergantung skill apa yang digunakan. dulu saya menulis spec dan plan dengan sonnet (harusnya selevel terra) dengan superpowers hasilnya juga bagus.

(20:37)

> jadi kita akan pakai superpowers atau hanya adopsi aturan? pertimbangkan mana yg lebih baik

(20:40; the pm first recommended adopting the rules only.)

> 1. install di semua harness selama memang disupport oleh superpowers dan bisa jalan headless ngga masalah
> 2. brainstorming itu sesinya ada di PM, jadi ngga mungkin headless. bukannya bisa diubah ngga pakai sdd eksekusi plannya?
> 3. ya resiko ikut plugins
> 4. kenapa skill ngga bisa? bukannya skills.md itu juga isinya aturan?

(20:45; the pm withdrew the rules-only recommendation.)

> setuju, catat dulu. lalu jalankan 1-4. PR1 masih saya tahan

(21:19; approves: superpowers v6.4.2 used for spec and plan writing, anjir additions and exceptions in `docs/process.md`. The user's "1-4" refers to the pm's four install steps of 20:47, not to the user's own four points of 20:45; the pm's steps were: Claude Code update 6.4.1 -> 6.4.2, Codex CLI install, OpenCode install, headless pilot. PR1 stays on hold.)

> tambahan khusus anjir ada apa aja? coba sekarang audit, dengan superpowers dan tambahan khusus itu cari celah dimana proses review spec dan plan masih mungkin inefisien

(21:30)

> kalau review copilot berarti harus push dulu?

(21:32; pm answer: yes, Copilot code review runs on a GitHub PR; the slice PR opens earlier as a draft.)

> Commit, Push, PR ngga butuh hitl?

(21:33; pm answer: per the PR flow of 2026-09-26, commit, branch push and PR creation are pm steps; each merge needs the user's OK; the user did not ask for a change.)

> OK, setelahnya review lagi, inkonsitensi, drift, dll

(21:39; approves the audit fixes of row "Spec and plan review gaps closed in PR1" and asks for a review of the new records for inconsistency and drift.)

> kode2 itu pernah saya bilang kan, itu kode2 yang anda pahami, kalau anda bawa ke saya, saya ngga paham itu, saya harus buka file ini itu, kenapa ngga anda sajikan langsung kode2 itu representasi apa, baru saya bisa menilai

(21:48; the pm re-asked both open questions in plain words.)

> pertanyaan 2 ok

(21:50; approves splitting the next work into two slices: first a process slice (spec/plan rules, templates, traceability script, fh-intent records brought to master; no product change), then PR1 `anjir refresh` plus tests for the 43 mutmut survivors, the first slice written under the new rules. Question 1, the corrected FH placement, is still unanswered.)

> question 1 ok

(21:54; confirms the corrected FH placement of 19:54: FH1 `doctor` plus state backup/restore with F14 `--inventory` after F13; FH2 lifecycle states plus `gc` after FH1, occupancy part after Seat/Occupancy; FH3 configuration backup/restore after the slice that introduces `config.db`.)

> review gini lebih tepat fable ngga sih?

(22:06; the pm agreed: the tabletop result and the pm's 13 resolutions go to Fable instead of a Sonnet re-check.)

> ok, quota claude max 20x, ngga issue

(22:07)

> sampai 1 oktober pukul 23:59 masih max 20x

(22:08; Claude stays Max 20x until 2026-10-01 23:59 WIB, Pro from 2026-10-02.)

> setuju, ayo dikebut

(22:09; agrees to finish Claude-heavy work before 2026-10-01 23:59 WIB and to a Pro-ready seat routing table.)

> hah 2-3 ngga ada spec dan plan? anjir berhenti dong itu namanya? di quota pro jangan pakai fable

(22:23; no Fable on Claude Pro.)

> kenapa beda lagi tabelnya? bisa ngga pakai tabel yg sama saja!

(22:24)

> jadi spec dan plan apa saja yang dikerjakan duluan? gimana PR nya kalau spec dan plan duluan?

(22:26)

> kalau cuma 3 ini terlalu sedikit

(22:27)

> konfirmasi yang terlewat, copilot review bisa dilakukan, tidak otomatis tapi harus ditrigger manual. cek lagi ada konfirmasi yang belum saya putuskan?

(22:30)

> 1 ok, 2 ok, 3 ok, 4 ok

(22:32; approves: (1) record the decisions, commit today's records to the PS branch without the deck files, start spec and plan writing for nine slices (full spec and plan: PS, PR1, PX3, F12, F13, FH1 health check and backup, monitoring views 1-3; spec only: Seat/Occupancy, FH2) before 2026-10-01 23:59 WIB, PS development may start once its plan is approved; development of the other slices waits for the user's start signal; (2) PM fitness test with Sonnet on 2026-10-01 while Claude is Max; pass means the pm seat runs on Sonnet from 2026-10-02, otherwise Opus with short sessions and refresh at 40%; (3) only the Codex config goes into chezmoi, OpenCode on the MacBook is set up by hand; (4) a one-sentence exception in the global CLAUDE.md, shown to the user before it is written.)

> ok tanpa hitl sama sekali

(22:46; approves the plain-words explanations for eight slices (PR1 `anjir refresh`, PX3 metrics, F12 view/data split, F13 command line, FH1 health check and backup, monitoring views 1-3, Seat/Occupancy spec only, FH2 spec only) as their design-note approval and start signal for spec and plan writing, and asks for no further human-in-the-loop steps. Scope: spec and plan writing and their reviews only; reviewer disputes on specs and plans are settled by the pm's design review and recorded. The pm first over-read it as including development and asked about merges; corrected at 22:48.)

> ini kan cuma nulis spec dan plan, ngga bakal ada merge pr dong?

(22:48; confirms the scope: spec and plan writing only, no development and no merge for these eight slices. PS development after its plan approval stays as approved at 22:32; every merge still waits for the user.)
