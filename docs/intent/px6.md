# PX6 — Co-PM procedure while a model other than Opus holds the pm seat: intent record

## In plain words

When a model other than Opus holds the project manager seat, the Co-PM seat is active again as a headless Opus call. Until now the rules for that call lived only in the seat profile in the roster: `docs/process.md` did not name the Co-PM at all, and no written command said how a pm on Atria reaches Opus and not its own endpoint. This slice writes that procedure into `docs/process.md`. It is a record only: no code changes.

## Sources

The user's words (2026-10-04, WIB), after the pm asked which model takes the pm seat after the PX5 merge:

> wait, sebelum pindah, sesuai desain butuh seat co-pm opus selama seat PM bukan dipegang opus untuk validasi keputusan yang diambil PM. apakah sesi co-pm headless atau tidak?

(16:45)

The pm answered from `docs/decisions.md` (row of 2026-09-28): headless, per trigger. It listed four gaps: `docs/process.md` has no Co-PM text and §2.17 has no Co-PM row; no tool enforces the call; a `claude -p` call from an Atria session inherits the launcher variables and would run on the Atria endpoint unless they are cleared (never tested); the triggers are artifact-based, so day-to-day pm decisions are not a trigger. It proposed two closing steps: (1) one section in `docs/process.md` with the triggers, the exact `seat-run` command with the eleven variables cleared, and the report location; (2) one real check from an Atria session that a headless Co-PM call runs on `claude-opus-5-5`. The user:

> ya, refresh dulu ke opus lalu tulis nomor 1. handover ke atria menunggu perintah saya berikutnya

(16:49)

Approved: the pm refresh to an Opus successor, and writing step (1). Not approved by these words: step (2), a merge, and the handover to Atria, which waits for the user's next order.

## 2026-10-04 17:00 WIB: slice approval, wider trigger, batching

The pm proposed (1) to make this a small slice, PX6: local commit on branch `px6`, one review by Terra limited to the diff range and the fixes for its findings, patch release 0.21.1 through `scripts/release.sh` with the CHANGELOG entry and the roadmap row, pm gate, push and pull request; and (2) three options for the Co-PM's reach over pm decisions: A, the six triggers as they are; B, also a call when the pm rejects a reviewer's blocking or major finding, departs from the routing table, or overrides the gate; C, a call on every decision row. The pm recommended B. The user:

> Usul 1 Ya
> Usul 2 Ya B, tapi sebaiknya panggilan ke co-pm dibuat batch karena 1x panggilan mahal jadi digabung ke satu panggilan, mekanismenya gimana? bahas dulu

(17:00 WIB.) Approved: proposal (1) as listed, without the merge; option B. Not settled: how the calls are batched; the user wants it discussed first, so the B text is not written until that is agreed.

## 2026-10-04 17:07-17:09 WIB: when a queued decision is validated

The pm proposed a queue with three fixed sending points (with the Co-PM's spec call, before the first developer run, before the pull request), with work going on while a decision waits. The user:

> titik kirimnya saya belum setuju, kalau keputusan berpengaruh untuk spec/plan maka harus diselesaikan sebelum penulisan spec dan plan dong, kalau parallel spec ditulis sedang co-pm review keputusan, berarti spec ngga ditulis berdasarkan keputusan akhir, ini malah akan menambah biaya di spec dan plan lagi. haduuh, gini kualitas analisa opus?

(17:07 WIB.) The pm withdrew the fixed sending points and its claim of at most three calls per slice, and proposed one rule: a queued decision is validated by the Co-PM before the first run or commit that depends on it starts; that run waits; one call carries everything queued at that moment, so the rejected findings of one review round go in one call. It also proposed the merge retro before the pull request is opened. The proposal named what "ya" covers: the three triggers of option B and this rule in `docs/process.md` §2.21, the B triggers in the `co-pm` profile of `roster.example.toml`, then the Terra review; not the user's `~/.anjir/roster.toml`. The user:

> ya

(17:09 WIB.) Found while writing: `roster.example.toml` has no `co-pm` seat, so that part of the proposal had nothing to change; §2.21 states it. The earlier open question is answered by option B.

## 2026-10-04 17:25 WIB: the live roster profile

With pull request #25 open the pm asked two things: (1) the merge, (2) a separate permission to add triggers 7 to 9 to the `co-pm` profile in `~/.anjir/roster.toml`, the user's own file, so that a called Co-PM reads the same contract as §2.21. The user:

> ya 2 dulu

(17:25 WIB.) Approved: the change to the `co-pm` profile in `~/.anjir/roster.toml`. Not approved by these words: the merge. Done at once; the earlier file is kept as `~/.anjir/roster.toml.bak-px6`.

## 2026-10-04 17:29-17:33 WIB: what else goes into the pull request

The user:

> ada lagi yang belum dikerjakan dan bisa digabung ke PR ini?

(17:29 WIB.) The pm listed four candidates: (1) the `co-pm` seat in `roster.example.toml`, same content as the live profile; (2) the PM row of the §2.17 routing table, which still pointed to "Sonnet if the fitness test passes, otherwise Opus (refresh at 30%)"; (3) the four untracked research notes on master (`2026-10-01-sdd-tool-comparison.md`, `2026-10-04-claude-code-mods.md`, `2026-10-04-navigator-atria.md`, `2026-10-04-navigator-sonnet.md`); (4) the uncommitted `.gitignore` line `HANDOFF-PM-LOBBY.md` on master, owner not verified. It recommended 1 to 3 and named what "ya" covers: writing 1 and 2 on branch `px6`, copying the four notes, one Terra review of 1 and 2, pm gate, push to pull request #25; not the merge. The user:

> ya 1, 2, 3. 4 boleh, ini milik Momo-chan di harness lain (Muse) sedang menjajaki posisi room lobby jika dilakukan di Muse

(17:33 WIB.) Approved: all four. The `.gitignore` line belongs to Momo-chan, a session on another harness (Muse) that explores the room lobby there. Found while writing (1): `tests/test_roster.py` fixes the seat set of the example roster and bans model names in it, so the test expects ten seats now and the example profile says "a model other than yours" where the live profile says "Opus".

## 2026-10-04 17:45 WIB: live profile, merge, local copies

After code review 5 (`OK`) the pm asked three separate things: (1) permission to add two sentences to the `co-pm` profile in `~/.anjir/roster.toml` (the validation of a pm decision on scope or design before the spec; the headless report on standard output); (2) the merge of pull request #25, covering the merge to master, the tag `v0.21.1` and its push; (3) permission to remove from the master checkout `~/VSCode/anjir` the four untracked research notes and the local `.gitignore` change, which are identical to what the pull request carries and would make `git pull` refuse, after a `cmp` check. The user:

> ya 1, 2, 3

(17:45 WIB.) Approved: all three, as listed. (1) is done: the live profile equals the example profile apart from the word "Opus" and the rules reference.

## The open question of the first proposal (closed)

Before 17:00 WIB the pm asked the user one question: the user's words name the Co-PM's purpose as "validasi keputusan yang diambil PM", while the six recorded triggers cover artifacts and events only (a spec, a dispute, a change to frozen decisions, a user request, a merge, a milestone) and not the pm's day-to-day decisions. The user chose option B at 17:00 WIB and approved its text at 17:09 WIB: three more triggers, namely the pm rejects a reviewer's `blocking` or `major` finding, the pm departs from the routing table, and the pm overrides the pm gate. Nothing in this question is open.
