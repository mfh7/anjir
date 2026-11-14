# PX5 — pm support for Atria: design note

## In plain words (approved by the user with the start signal)

The project manager seat can be held by Atria, a strong but slow model with a small memory (256K tokens against Opus's 1M). Today anjir cannot measure how full Atria's memory is, so its refresh and commit guard never fire. After this slice anjir knows each model's memory size and its own limits: Atria refreshes at about 90% and is stopped from committing at about 95%. Atria is started so that Claude Code never summarises its memory on its own. The pm rules say that Atria only coordinates and decides: work is cut into small pieces, and every mechanical piece goes to a separate cheap headless session.

## Sources

The user's words (2026-10-03, WIB):

> atria ini mungkin kandidat bagus untuk PM karena reasoningnya kuat, opus bisa jadi co pm. sayangnya context window kecil. tapi kalau sekarang aturan refresh di 20% dari context window opus itu kurang lebih = 90% context window atria, harusnya no issue. tinggal cari cara supaya atria ngga terlalu ovt sehinggal habiskan context. analisa kamu?

(09:49)

> context window atria sesuai dokumentasi di https://github.com/atria-asi/Atria-Dawn-Preview sebesar 256K. khusus atria refresh gate bisa dinaikkan sampai 90-95% dengan syarat autocompact harus off. angka 200an K itu kurleb sama dengan 20% refresh gate opus, jadi asumsi kondisi refresh atria dan opus ngga jauh beda.

(10:47)

> karena atria ini lambat, mungkin pekerjaan bisa dipecah2 ke chunk2 kecil kemudian eksekusi parallel dengan subagent. nah saya ngga tau dengan mekanisme ini bikin lebih boros token atau ngga? atau misal task murah atau mekanis kayak baca/tulis file di kerjakan subagent atau sesi headless model free atau murah, atria benar2 masalah koordinasi saja. analisa kamu?

(10:47)

> gimana dengan persiapan untuk atria seperti atura autorefresh gate 90-95%, no autocompact, kerjaan dibagi per chunk kecil dengan subagent/headless sesi lain, semua kerjaan mekanik tidak dikerjakan sendiri

(16:48)

Roadmap FA backlog row 9, second half ("pm support for Atria (per-model context window, refresh and gate thresholds)").

## Facts from the pm spike (2026-10-03, master `5c74453`, Claude Code 2.1.288)

- `anjirlib/core/context.py:23-24`: `CONTEXT_WINDOWS = {"claude-opus-5-5": 1000000}` and one `PM_REFRESH_THRESHOLD = 50` for every model. `context.py:103-104`: a model outside the table returns `no context window for model <model>`, so `anjir context` gives no percentage and `anjir gate` never refuses that pm.
- Transcript `14758eda-4a16-4f85-9047-af3288403cca.jsonl` (an Atria session in this project): the usage records carry `"model":"Atria-Dawn-Preview"`; highest context seen 101,697 tokens; `cache_read_input_tokens` and `cache_creation_input_tokens` are 0 on that record.
- The launcher `claude-atria` (the user's file in the user's own bin directory, not in this repository) sets only the endpoint, the key and the model names. It also sets `CLAUDE_CODE_SUBAGENT_MODEL` to Atria, so a built-in subagent of an Atria session is Atria too.
- Strings in the installed Claude Code 2.1.288 binary: "Whether auto-compact is enabled on the worker (autoCompactEnabled setting + DISABLE_AUTO_COMPACT / DISABLE_COMPACT env; DISABLE_COMPACT also disables manual /compact)"; for an unrecognised model: "set CLAUDE_CODE_MAX_CONTEXT_TOKENS to its real window ... Until then auto-compact keeps this session within ... tokens (the context window it assumes) ...; CLAUDE_CODE_DISABLE_UNKNOWN_MODEL_WINDOW_ENFORCEMENT=1 restores the previous wait-for-the-API behavior". `CLAUDE_CODE_AUTO_COMPACT_WINDOW` and `CLAUDE_AUTOCOMPACT_PCT_OVERRIDE` also exist.
- Not verified: the window Claude Code assumes for an unrecognised model (a helper report says 200K; not confirmed from the binary); what a session does when the context is full with auto-compact off; that Atria accepts 256K (the user's figure, from the model's own documentation).

Technical design choices are made in the spec from these sources and code facts (docs/decisions.md "Tabletop simulation of PR1 under the new process").

## Decided choices

Superseded on 2026-10-04 by the section "Spike result and threshold decision (2026-10-04)" below: the Atria thresholds 80% and 90% (now 70% and 80%), the pre-plan hands-on check (deleted; the pm spike replaced it), and the refresh-cost limit 25,600 (now 17,586, the distance from the 80% gate point to the largest accepted request). The bullets below stay as the record of 2026-10-03.

- Thresholds are per model. Opus keeps its present values (refresh rule 20%, gate refusal 50%). Atria: refresh at 80%, gate refusal at 90% of 256K (the user's decision of 2026-10-03 17:20 WIB, section "Threshold decision"; it replaces the earlier 90% and 95%). Evidence: `.devrun/px5/facts/pm-growth.md` (one API call grew a pm context by 18,833 tokens; 95% leaves 12,800, 90% leaves 25,600, 80% leaves 51,200).
- Auto-compact is switched off in the Atria launcher, not in the shared user settings, so Opus sessions are not changed. The launcher also declares Atria's real window to Claude Code.
- The launcher is the user's file outside the repository. The spec says where the launcher lives after this slice; a change to a file outside the repository is made only with the user's approval of that exact change.
- The hands-on check with a real Atria session is split (pm design review 2026-10-03, `docs/decisions.md`): before plan approval the pm observes the launcher exports, the declared window accepted, auto-compact off, the transcript's used-token sum against Claude Code's own figure (tolerance 5,120 tokens) and the behaviour at a full window; after implementation QA observes `anjir context` against Claude Code's figure and one real `anjir refresh` by an Atria pm with its token cost.
- The successor started by `anjir refresh` for an Atria pm starts through the Atria launcher (BA round 2 finding 2; today the launch is a bare `claude --model ...` typed into the pane, without endpoint, key, window or compact settings). In scope, the launch command only.
- Refresh cost and success (second pm design review 2026-10-03): the cost is read inside the sender's transcript (last real-model record before exit minus the last one before the `anjir refresh` call, limit 25,600); success is the offer state accepted.
- The child-environment list is every variable the launcher sets, eleven as of this slice, `ANTHROPIC_API_KEY` included. `anjir refresh --model X` with another model than the current one is refused when a launcher command is declared. The manual handover path of an Atria pm uses the launcher (stated in §2.11).
- An API-error record at the end of a transcript must not switch the measurement off (BA round 2 finding 3). In scope.
- The pm keeps a copy of the launcher before the approved change and restores it if the pre-plan check blocks; the approval of the diff says so.
- Delegation is a written pm rule in `docs/process.md` and the pm profile, for every pm model: small pieces, mechanical work to cheap headless sessions through `anjir seat-run`; an Atria pm does not use built-in subagents for it, because they run on Atria.

- Spike before spec (third pm design review 2026-10-03, `docs/decisions.md`): the pm measures the unknown runtime facts with a real Atria session first (`.devrun/px5/facts/pm-spike-atria.md`), with the three variables set in the environment of one launcher invocation and no file changed; the spec then cites measured facts and requires no pre-plan check. The accepted-token number must reach 230,400, otherwise the thresholds go back to the user. The post-implementation QA check runs in an isolated anjir home (`ANJIR_DB` scratch database with its own roster), so the live pm seat does not move. The launcher diff is asked of the user after the spike. The spike itself waits for the user's OK (it spends the user's Atria quota).

## Open unknowns needing a spike

Settled on 2026-10-04 by the pm spike (`.devrun/px5/facts/pm-spike-atria.md`), except what the spec lists under Open questions. The text below stays as the record of 2026-10-03.

The three "not verified" facts above. The spec author states them as open; the pm settles them with the hands-on check before the plan is approved.

## Seats for this slice

Rules: docs/process.md §2.12, §2.17. Spec author and plan author Terra; BA and plan review Opus; dry run and developer DeepSeek V4.1 Flash; QA GLM. The pm records the `scripts/capacity.sh` reading and any fallback in `docs/decisions.md`.

## User approval

The pm's proposal (2026-10-03 16:49 WIB): the slice "pm support for Atria" moves to second place, before the free-model pilot, and starts now in parallel on its own branch, with the content of the plain-words section; "Ya" covers the start of this slice (design note, spec, plan) in parallel with PX4 and the swap with the free-model pilot; it covers no merge and no handover of the pm seat.

> ya, mulai slice dukungan atria paralel

(2026-10-03 16:50 WIB.)

## Threshold decision

The pm's question (first asked 2026-10-03 17:10 WIB by the previous holder of the pm seat; the wording below is the repeat in the pm's report of about 17:15 WIB):

> Ambang Atria: refresh di 80%, gate menolak di 90% dari 256K. Alasan: satu API call pernah menambah 18.833 token; 95% hanya menyisakan 12.800. "Ya" hanya mencakup dua angka ini untuk spec rev 2; bukan merge, bukan handover pm ke Atria.

The user's answer:

> PX5 (dukungan pm untuk Atria) masih menunggu jawaban Anda: refresh 80%, gate menolak 90% dari 256K -> setuju

(2026-10-03 17:20 WIB. Covers the two Atria numbers for spec revision 2 only; no merge and no handover of the pm seat. The plain-words section above keeps the wording approved at the start signal; these numbers replace its "about 90%" and "about 95%".)

## Spike result and threshold decision (2026-10-04)

Spike approval. The pm's proposal (2026-10-04 04:30 WIB): one test session of Atria through the launcher `claude-atria`, to see the unknown runtime facts; "Ya" covers that one test session only, on the Atria quota.

> ya

(2026-10-04 04:57 WIB.)

Spike facts: `.devrun/px5/facts/pm-spike-atria.md`. The largest request Atria accepted held 222,386 tokens (86.9% of 256,000); the next one, about 226,400, was refused with `model_not_found`. The required 230,400 was not reached, so the thresholds went back to the user (third pm design review).

Threshold decision. The pm's proposal (2026-10-04 05:10 WIB): the window stays 256K, refresh at 70% (179,200), gate refusal at 80% (204,800); a gate at 80% leaves about 17,600 tokens before the measured limit, and the largest growth per request recorded for Atria is 6,291. "Agree to 70/80, or other numbers?"

> Ya

(2026-10-04 05:24 WIB.) This replaces the 80% and 90% of 2026-10-03 17:20 WIB.

Decided from the spike (pm, technical):

- The reference for Claude Code's own used-token figure is the status line percentage or the transcript; `/context` is an estimate (106k shown at a transcript sum of 62,927) and is not used.
- The auto-compact diagnostic is the `/context` line "Autocompact is disabled", which appears only near a full window; the transcript marker check (no `isCompactSummary`, no `compact_boundary`) is the check that works at any fill.
- The pre-plan hands-on requirement (R7, AC7) is deleted; the spec cites the spike facts. The post-implementation QA check stays.
- The pm rule text names the two failure signs of a full Atria window: `Context limit reached` after one oversized turn (the session is stuck until `/rewind`, `/compact` or `/clear`), and the `model_not_found` error at the real limit.

## BA review cost and the round 6 approval (2026-10-04)

After BA round 5 (`blocking`) the pm asked whether to run a sixth Opus BA round. The user:

> pak PM, pertanyaan saya masih sama dengan slice sebelumnya. kenapa review round BA ini masih berbiaya besar? sekarang baca ~/VSCode/anjir/docs/research/2026-10-01-sdd-tool-comparison.md dan cek bagaimana ini memperbaiki flow kerja anjir.

(08:34 WIB.) The pm's answer included the pm session's own cost. The user:

> ngga usah ngomongin biaya PM, saya ngga nanya biaya PM, biaya BA yang saya isukan. fokus, jangan berusaha nyari pembenaran!

(08:37 WIB.) The pm ended a proposal with a bare "Setuju?". The user:

> jangan menyerahkan keputusan mentah ke user, ini yang saya kira sudah sama2 kita pahami. kasih pembanding kedua opsi, kasih rekomendasi, selalu gunakan 2 pola itu!

(08:42 WIB.)

> terus posisi tools sdd yang saya kasih tadi dimana?

(08:44 WIB.) The pm then gave one package of seven numbered items, each with its options and a recommendation: (1) BA review from round 2 on is delta only, the revision must be a patch, and a diff above one third of the spec makes the round open again; round 1 stays open. (2) One Opus BA round 6 on rev 6, in delta mode, to clear the round 5 block. (3) The pm examines the about 41,000 tokens a BA run holds before it reads anything (read only) and proposes separately how to run the BA without that load. (4) Pilot OpenSpec on one spec after PX5. (5) `scripts/traceability.py` checks `file:line` citations. (6) The QA measurement procedure moves out of the spec into the QA plan, from the next slice. (7) `anjir seat-run` refuses a BA run after an `OK` and a third Claude run per phase; re-review after `OK` moves from Opus to GLM. The user:

> 1-3 ok, refresh lalu kerjakan dulu. untuk perbaikan metode spec dan plan catat dulu, nanti dibahas lebih lanjut setelah PX5 selesai.

(08:51 WIB.) Items 1-3 are approved. Items 4-7 are recorded only; they are discussed after PX5 is finished and nothing of them is done before that.

The pm reported BA round 6 (`blocking`, one finding on R8b.1) and proposed, with a comparison of three options: one test request with `--safe-mode`, then one Opus BA round 7 (delta) on revision 7.

> OK

(09:09 WIB.) Approved: the one `--safe-mode` test request and the one BA round 7 run. No other Opus run is covered.

The pm reported plan review 1 (Opus, `blocking` on plan revision 3) and plan revision 4, and asked for the form of the Opus re-review with a comparison of two options: (A, recommended) delta review with `--safe-mode`, input = the revision diff, the reviewer's own report and the pm's answers, about 2 points of the 5-hour window; (B) an open full review without the flag, about 9 points. The pm stated what "ya" covers: the delta rule and `--safe-mode` also hold for plan review and code review by Opus from their second round on, in this slice only; not round 1, not another slice.

> ya

(10:41 WIB.) Approved: option A, with that scope.

The user asked the pm to check the configuration in `https://github.com/atria-asi/Atria-Dawn-Preview` for anything to adopt (12:51 WIB). The pm reported: the README's context figure (256K) already matches the launcher diff; its Claude Code section holds one item, a `PreToolUse` hook on `Read` that denies PDF and image files because the model takes text only (the endpoint answers an image with `400 ... is not a multimodal model`); that hook is not installed here; it must be active in Atria sessions only, because `~/.claude/settings.json` is shared with the Opus sessions; whether one image `Read` blocks an Atria Claude Code session is not verified; the PX5 spec forbids a change to shared settings, so it is not part of PX5. The Codex, Kimi Code and local-deployment sections do not apply. The pm recommended to record the hook as a candidate for a small slice after PX5.

> ya, catat hook itu setelah px5

(12:53 WIB.) Recorded only: an Atria-only hook that denies `Read` of PDF and image files, preceded by one test `Read` of an image in an Atria session. It is discussed after PX5 is finished; nothing of it is done before that. The pm does not read this answer as approval of the launcher diff or of the real Atria QA sessions; those are asked again.

The pm showed the launcher's structure from the user's own run (values hidden) and asked for two approvals with a comparison (A, recommended: approve both; B: no launcher change, R8c fails and PX5 cannot close): (1) the exact diff to `/Users/user/.local/bin/claude-atria`, two lines before `exec claude "$@"`: `CLAUDE_CODE_MAX_CONTEXT_TOKENS=256000 DISABLE_AUTO_COMPACT=1 \` and `ANJIR_CLAUDE_COMMAND=/Users/user/.local/bin/claude-atria \`, after a copy to `claude-atria.bak-px5`, with the effect on every later `claude-atria` session; (2) the real Atria QA sessions: one isolated session and its one successor by `anjir refresh`, on the user's Atria quota. Not covered: the live roster, any other Atria session, a merge, deleting the backup. Because the user's "ya, catat hook itu setelah px5" was ambiguous, the pm asked once more.

> Ya, keduanya (Recommended)

(12:54 WIB, answer to the pm's question "Apakah "ya" tadi juga menyetujui perubahan launcher claude-atria (backup + 2 baris: 3 variabel) dan 2 sesi QA Atria nyata di kuota Atria Anda?".) Approved: the launcher diff with its backup, and the two real Atria QA sessions. Nothing else.

## 2026-10-04 16:04 WIB: first pass and QA on one model, the seat-run guard

The pm reported that the PX5 first pass and QA both ran on GLM 5.3 Flash, against `docs/process.md` §2.15(4). The user asked:

> first-pass PX5 dan QA memakai model yang sama (GLM), menyimpang dari §2.15(4)
> kenapa bisa?

(15:58 WIB.) The pm's answer, from the records: the first pass followed the routing in use since PX3 (first pass GLM, QA Terra); QA followed the §2.17 table "from 2026-10-04" (QA GLM), which had no first-pass row; two pm sessions started the two runs with a refresh between them, and no decision row records a check. The pm named a tool guard as the real prevention, not proposed and not approved. The user:

> catat pencegah seat-run itu ke backlog

(16:04 WIB.) Recorded as FA backlog row 17 in `docs/roadmap.md`. Recorded only; no approval to build it.

## 2026-10-04 16:30-16:35 WIB: who holds the pm seat, backlog rows 18 and 19, merge

The pm had written that a 2026-10-03 decision made the pm seat "Opus only" and that no decision moved it to Atria. The user corrected this:

> keputusan 3 okt itu setelah kejadian dengan Sonnet kan, setelahnya saya sendiri yang meminta trial PM dengan atria, artinya semua keputusan siapa yang saya tempatkan di posisi PM itu adalah keputusan saya, anda hanya memberi pertimbangan dan menyiapkan pendukungnya.

(16:30 WIB.) Who holds the pm seat is the user's decision; the pm gives considerations and prepares the support.

The pm proposed two backlog rows: (1) trim the starting load of an Atria session, (2) `anjir seat-run` enforces the eleven-variable rule. The user:

> ya 1 & 2, merge PR #24 ke master, tag v0.21.0 beserta push tag

(16:35 WIB.) Approved: recording FA backlog rows 18 and 19 (not building them), the merge of PR #24, the tag `v0.21.0` and its push. Nothing else.
