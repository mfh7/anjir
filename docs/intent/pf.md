# PF — pm preflight before every seat launch

## In plain words

`anjir seat-run`, the command every harness uses to launch a seat, checks each launch for the mistakes the pm has
repeated (a seat's temporary directory inside a git tree, a run with no fitting quota, a brief that differs from its stored
copy, an earlier run of the slice without a containment check). A failed check stops the launch and is recorded; there is no
override. The check is in anjir itself, so it holds whoever holds the pm seat and whatever harness it runs in.

## Sources

- `docs/process.md` §2.22 rules 20, 29, 45, 48, 51, 52, 53 (`px8` branch for 51-53): repeats of the same mistake
  classes, each answered by another prose rule.
- `docs/decisions.md` (`px8`) rows of 2026-10-18 "Quota fit check on every lane" and "Subscription Sharing usage
  limit" (the ChatGPT account window covers Sol via Pi; a stale `capacity.sh` line is unknown).
- `docs/specs/2026-10-18-capacity-output-proposal.md` (master, untracked, user's quota work) and the pm's answer
  of 2026-10-18 15:5x WIB: a `capacity.sh --machine` mode, one `key=value` line per lane window.
- `docs/specs/2026-10-17-anjir-px8-design.md` revision 4 §4: `seat-run --brief` stored-brief byte equality and
  hash (check C4 below moves into PX8); "No scan of other brief paths" (C1 stays PF's).

## The user's words

> Anda terlalu banyak mengulang kesalahan, perbaiki!

(2026-10-18 15:47 WIB, after the pm reported §2.22 rule 53, a repeat of rule 52.)

> pm-prefligh setuju, tapi bukan cuma untuk claude, karena di anjir-pi seat PM akan jalan di Pi, jadi harus bisa dieksekusi oleh semua harness yang menjalankan seat PM. paparkan dulu solusinya

(2026-10-18 15:51 WIB, on the pm proposal of a `pm-preflight` script that refuses a launch.)

> balik bahas pm-preflight kenapa harus salin ke  ~/.local/bin? kenapa tidak berdiri dalam anjir seperti script lain? toh anjir sebagai product harus bisa berdiri sendiri kan?

(2026-10-18 16:01 WIB, on the pm's two-layer proposal with an interim copy in `~/.local/bin`; the pm withdrew the
interim layer.)

> balik ke pm-preflight dulu, saya setuju capacity.sh --machine lalu PF, integrasi ke seat-run setelah PX8

(2026-10-18 16:05 WIB: order approved. Scope of this approval: (1) `capacity.sh --machine` first, (2) slice PF =
script and tests, (3) `seat-run` integration after PX8 merges. It does not cover any launch, install or merge.)

> nah ini juga kesalahan, anda sering kali mengerjakan di luar dari apa yang jadi tujuan awal. saya minta ABC, tapi anda kerjakan ACDE

(2026-10-18 16:52 WIB, after the pm added an unrequested proposal to its answer of 16:50.)

> dengan yang anda sebut aturan di memory itu yang kenyataannya sering anda langgar, coba saya minta pf-preflight fresh, masalahnya apa, gap apa, solusi apa, jelaskan

(2026-10-18 16:54 WIB.) The pm's answer (16:55): problem = the pm repeats mistakes whose rules are written (53 rules in
§2.22, repeats 53<-52<-20/29, 48<-45; nine in-tree TMPDIR briefs on 2026-10-18; a memory rule broken at 16:15); gap = rules
are text the pm must remember at the moment of action, nothing stops the action when it forgets, and the pm seat changes
holder and harness; solution = the check sits at the action point inside the tool every harness passes, `anjir seat-run`,
which refuses the launch (TMPDIR in a git tree or a temporary root named in the brief; no estimate that fits a fresh machine
quota reading; brief differs from its stored copy or the copy's commit differs; an ended run of the slice without a containment
check), records the refusal, no override; limit: mistakes made in conversation do not pass `seat-run`.

> ok lanjutkan ini dulu
> saya catat anda tetap berhutang 1 hal ke saya, review semua aturan mana yang bisa dicover oleh script untuk masuk ke pm-preflight

(2026-10-18 16:57 WIB: the 16:55 solution is approved. **Owed to the user:** a review of every §2.22 rule (and the memory
feedback rules) for which ones a script can check, to enter pm-preflight. Open until delivered.)

> nah ini juga kesalahan berulang, dan sangat bisa dijaga script

(2026-10-18 17:31 WIB, after the pm's context reached 39% against the 20% refresh threshold because `anjir context` was not run
after 15:50. First item for the owed review: the context threshold (measure at every commit, refresh at >=20%) is a repeated
mistake a script can guard.)

## Scope

In: a preflight module called by `anjir seat-run` before it spawns the harness, its tests, the ledger mark for containment
checks, and the process text that replaces the prose rules it enforces.
Out: the `capacity.sh --machine` mode itself (prerequisite; the user builds it and reports when done, user 2026-10-18 13:35 "2 saya cek dulu" and 16:09 WIB); judgement mistakes no machine can see.

## Design note (pm, 2026-10-18, revision 8)

Revisions 1-3 (launcher outside `seat-run`) and revision 4 (`a4214a8`, checks inside `seat-run`) were reviewed by Sol, rounds 1-4
all `blocking` (`docs/evidence/pf/design-review-{1,2,3,4}-sol.md`). Revision 5 (`d7b7b23`) answered round 4 ("R4-n"); round 5
(`design-review-5-sol.md`, `blocking`, findings 1-5, all accepted) is answered by revision 6 ("R5-n"). Round 6 (`design-review-6-sol.md`, `blocking`, finding 1, minors 2-3, all accepted) is answered by revision 7
("R6-n"). Round 7 (`design-review-7-sol.md`, `blocking`, finding 1, accepted) is answered by revision 8 ("R7-1").

### Goal (the only goal)

A launch that repeats a known launch mistake does not start, whoever holds the pm seat and whatever harness it runs in.

### Evaluation point (R4-7)

One implementation phase, on the current `seat-run` (`anjirlib/core/seat_recorder.py` `run_seat`): the checks run after the PX7
guards and after `run_seat` has built the final child environment and argv, immediately before it spawns the child. A refusal
writes the ledger row as a refusal with the failed checks and spawns nothing. If PX8 merges before PF, PF is rebased onto PX8 and
the same checks run in the runner after the run area is allocated and before the sandboxed spawn (PX8 spec §3); if PF merges
first, the PX8 developer carries the call into the runner. The values checked are those the spawn uses.

### Launch inputs (R4-1, R4-2)

`seat-run` gets `--brief FILE`, `--head COMMIT`, `--estimate N(pct|rp)`, `--basis RUN_ID|first-of-kind`. The brief reaches the
harness only through `seat-run`, and `seat-run` never passes its own stdin to the child (R5-4): the child's stdin is the exact brief
bytes `seat-run` checked (Claude) or `/dev/null` (Pi, Codex), whatever stdin `seat-run` itself inherited (a terminal, a pipe,
`/dev/null`, a detached launch). For Pi and Codex `seat-run` appends the fixed prompt `Read <brief> and do exactly what it says.
Work only in <cwd>.` with the checked absolute path; a harness argv that already carries a positional prompt refuses. Model: the
argv names it once, `--model` (Claude, Pi) or `--model`/`-m` (Codex), equal to `seat-run --model`. Supported harnesses: Claude, Pi,
Codex; an `opencode` launch refuses with `pf: harness not supported` (pm decision: no current seat routes to opencode; adding it is
a later change).

### Checks

- **P1 temporary root (R4-8, R6-2).** Before PX8 `seat-run` validates, never assigns, the `TMPDIR` of the child environment:
  unset, empty, relative or not a writable directory refuses. The `TMPDIR` in the child environment lies outside every git tree (nearest existing parent;
  `git -C` fails). In the brief, a line containing `TMPDIR`, `tempfile`, `mkdtemp` or `dir=` (case-sensitive) refuses, except the
  exact template line `Temporary files go under the TMPDIR of your environment.` (added to `docs/templates/seat-brief.md`). A line
  containing (case-insensitive) `still apply`, `still holds`, `except where`, `as in brief`, `same as round`, `same limits as
  round` or `unchanged from brief` refuses. Coverage: only these tokens; other prose about temporary files is not detected.
- **P2 quota fit (R4-6).** Lane from `--model`; `seat-run` runs `capacity.sh --machine` for that lane and the child's account
  (Claude: the child's `CLAUDE_CONFIG_DIR`); every window `state=ok`, `read_at` at most 30 min old and not later than now; fit
  when `used_pct + estimate <= 95` for every window, or `remaining_rp >= estimate`. `--basis RUN_ID` must name an ended executed
  ledger row with the same model; `first-of-kind` is accepted only when no ended executed row with that model and phase exists.
  Whether the basis is a good comparison stays pm judgement.
- **P3 brief and commit (R4-1).** `--brief` bytes equal a file under `.devrun/<slice>/briefs/` of the slice worktree;
  `git -C <cwd> rev-parse HEAD` starts with `--head`.
- **P4 containment between runs (R4-3..5, R5-1..3).** Scope: executed seat rows (not refusals, not pm sessions) of this slice and
  project that started after P4 became active. A row is finished only when PX8 has set `ended_at` after process-tree completion
  (PX8 spec §8); PF adds no liveness rule of its own (R6-1). Every finished row must carry `containment=pass`; running rows are
  not required. PF does not classify active rows (R7-1, pm decision): a row without `ended_at` counts as running and does not
  block, whatever the cause (running, completing, draining, abandoned, failed completion recording); there is no close operation.
  Accepted limit: a run that PX8 never records as ended is never checked by P4; it stays visible as an open row in the ledger and
  in `anjir` status; the pm reports it to the user (PX8 defines no recovery operation for it; round 8 minor 1).
  **Active only after PX8 (pm decision, R5-1).** The current scanner cannot tell who wrote a file (rule 31: fix the check, never
  override), so P4 is shipped with PF but switched on by the PX8 merge: `anjir seat-run-check RUN_ID` asks PX8's containment query
  for that run id only (PF adds the run-id selector to that query, R5-3) and stores `pass` when PX8 enforcement and self-test passed
  for the run, `fail` when they failed, `error` when the query cannot answer. Reports (denials, tags) never change the state. No
  manual pass, no override. A finished row without `pass` refuses the next launch of the slice until the pm resolves the run and
  `seat-run-check` passes. Until PX8 merges, process rule 53 (manual containment check between runs) stays.

### Application record before the spec (R5-5)

- P1: replayed on the 44 briefs of 2026-10-18 (`.devrun/pf/facts/replay-c1-rev3.txt`, rule as revision 3 except the template
  line): 31 refused, 13 passed, all nine in-tree errors refused, 22 migration refusals.
- P2, P3: the 2026-10-18 launchers carry head guards and fit comments that can be read, but the runs did not pass estimate, basis
  or head to `seat-run`, so no historical run outcome can be replayed through P2/P3 (R6-3); first runtime evidence is the dry run.
- P4: historical rows are outside scope (before activation); nothing is backfilled.

### Decided choices

- D1 PF lives in anjir (user 16:01). D2 inside `anjir seat-run`, the launch path of every harness (user 15:51, 16:55-16:57).
- D3 (corrected 2026-10-18 20:38 WIB) the user's 16:05 "setuju" approved the order of use (capacity data feeds the preflight check), not a work order: PF is written in parallel with `capacity.sh --machine` against the decided output contract (decision row "`capacity.sh --machine` open points"); the user reports when `capacity.sh --machine` is done. User 20:38: "keputusan saya 16:05 itu bukan soal urutan pengerjaan, karena di awal anda menyajikan urutan eksekusi cara pakainya kan? makanya saya jawab setuju. di sisi lain saya sudah bilang tidak perlu nunggu capacity.sh, saya akan infokan ketika selesai".
- D4 (pm) fit 95% per window or remaining rupiah; no user-report bypass; basis row must exist.
- D5 (pm) briefs name no temporary root except the template line; briefs are self-contained.
- D6 (pm) no override; a containment pass is computed from PX8 enforcement, never typed; P4 active after PX8.
- D8 (pm) supported harnesses Claude, Pi, Codex; child stdin owned by `seat-run`.
- D7 (pm) `seat-run` hands the brief to the harness itself.

### Prerequisite

`capacity.sh --machine` (user's work): per lane window `lane` (`claude`, `codex`, `kenari`, `zai`), `account`, `window`,
`used_pct` or `remaining_rp`, `resets`, `read_at` (ISO UTC), `source`, `state` (`ok`, `stale`, `expired`, `unknown`); runs as
`dev` on the VPS. The schema is decided (decision row "`capacity.sh --machine` open points", 2026-10-18); the spec is written against it now, and P2's integration test reads the real output once the user reports `capacity.sh --machine` done (D3 corrected).

### Seats for this slice

No Claude seat (user 16:18 WIB: "pekerjaan related pm-prefligh sedapat mungkin jangan habiskan kuota opus anda, kecuali memang butuh model opus. gunakan subagent atau pakai model lain seperti sekarang berjalan di anjir. ini bisa parallel kan?"). Design-note review: Sol (`openai/gpt-6.1-sol`, Pi; differs from the pm author, Opus). Spec and plan author: Sol. BA and plan review: Kimi K3 (`kenari/kimi-k3`, Pi). Dry run and developer: DeepSeek V4.1 Flash (`kenari/deepseek-v4-1-flash`). First pass, code review, QA: non-Claude, non-GLM, writer != reviewer, chosen at the phase. The pm writes briefs and records only; every launch carries the fit line (§2.22 rule 51).

### User approval

Order and placement: 2026-10-18 16:05 WIB (words above). D4-D6 are pm decisions inside that scope; design note review and spec follow §2.12.

AC16 disposable auth home: 2026-10-20 11:18 WIB, user: "ya, izinkan auth home sekali pakai untuk AC16" (answer to the pm question 11:17: a disposable auth home on Mac and VPS for the real-reader test of AC16, without using a live session or live credentials). Scope: creating that home only.

Correction 2026-10-23 06:57 WIB: the sentence "credentials in it come from a fresh login by the user, not from copies of live credential files" that followed the scope above was a pm addition, not the user's words; the user never said it. User, verbatim: "kalau bisa pakai salinan auth pakai saja". The AC16 disposable auth home gets copies of the existing auth files (Mac and VPS); no fresh login is needed.
