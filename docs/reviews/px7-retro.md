# PX7 retro (pm report, 2026-10-09)

Rules: docs/process.md §2.18.

Source key: `intent:N` = line N of `docs/intent/px7.md` (at `5294740`); `decisions:<date>` = a row of `docs/decisions.md`; `rec` = `.devrun/px7/*.rec`. Times are WIB. Drafted by a helper (Claude Sonnet subagent of the pm session, not a seat run) from the record, the metrics and git; read, corrected and completed by the pm.

## Outcome

PX7 makes `anjir seat-run` refuse a run before a child starts, and makes it record why a run was let through. Spec revision 5 R1 to R8 in plain words (`docs/specs/2026-10-04-anjir-px7-design.md`, lines 28-58):
- R1: a sixth phase `first-pass` between `develop` and `code-review`. A `qa` run on the model of an earlier `first-pass` run, and a `first-pass` run on the model of an earlier `develop` or `qa` run, is refused (`model-separation`). A `qa` run in a slice with no `first-pass` row is refused (`no-first-pass`).
- R2: a run on a `claude-` model is refused when the seat's latest Claude run in that phase is `ok` (`claude-after-ok`), or when the seat has two blocking Claude runs since its last `ok` (`claude-two-blocks`). The seat `co-pm` is outside this rule.
- R3: the project of a run is the git root commit of the working directory, else of the log directory; if neither gives one the run is refused (`no-project`).
- R4: the eleven launcher variables of §2.11 are removed from every child's environment; `--env NAME=VALUE` sets one on purpose and the start line then carries `env=<NAMES>`.
- R5: `--override REASON` (also `--override=REASON`) starts a refused run; one line, 1 to 200 characters.
- R6: new nullable column `seat_runs.override_reason`, shown as the last column `Override` of `anjir metrics`; old read-only databases still work.
- R7: runs that no rule refuses behave as before.
- R8: nine sections of `docs/process.md` (§2.5, §2.6, §2.11, §2.14, §2.15, §2.17, §2.18, §2.19, §2.21) state the rules.

Code and tests (6 commits): `a0514c8` Task 1 (pure rules), `32aacfe` Task 2 (storage, metrics), `32bbf63` Task 3 (CLI, recorder), `ca79d85` fix task (tests), `90f62c1` fix after code review 1 (tests), `342a05f` fix after code review 2 (tests). `git diff --stat d7c9bd8..HEAD -- anjirlib tests scripts`: 6 files, 522 insertions, 57 deletions (`cli/main.py`, `core/db.py`, `core/seat_recorder.py`, `core/seat_runs.py`, `tests/test_seat_runs.py`, `tests/test_seat_runs_process.py`). Process text: `21238f2` (Task 4, nine sections), `39809d1` (fix 2). All other commits are records (see Commits). Suite 715 -> 717 -> 717 -> 723 after Tasks 1, 2, 3 (plan header; `gate-a0514c885fed-1.txt`, `gate-32aacfef59ac-1.txt`, `gate-32bbf639145c-1.txt`); 723 after every later fix (intent:1046, 1055, 1059). Mutation evidence on the host: 43 of 43 mutation patches fail a test and pass after revert; term list `terms=53 not proven=0` (one equivalent, `t06`); mutmut 25 survivors, 22 in changed functions, each justified (intent:1048, 1055, 1059).

QA (GLM 5.3 Flash, `r-0fb28c04189b`, 35.3 min): the report's first and last line is `OK`, AC1 to AC8 verified, suite run by QA 723 `OK` (intent:1062). The recorder's end line is `exit=1 verdict=error` (`rec`: `.devrun/px7/qa-1.rec`). The harness ended with exit 1 after the report; the harness log has 61 snapshot failures on `devrun-tmp/emptyrepo/`; that this caused exit 1 is the pm's reading, not proven (intent:1062). The pm takes the report as the QA verdict and states the recorded `error` in the merge request (intent:1062).

Release: release commit `ba829bd` (0.22.0, 09:02, `git log`). The last PM gate runs on the docs commit that carries this retro; its result and the PR number are recorded in `docs/intent/px7.md` and in the roadmap row by the commit after it. The tag `v0.22.0` is made after the merge. PM gate at the last code commit `342a05f`: pass, 723 (`gate-342a05f51a43-1.txt`, intent:1060).

## Seat-run data

Recorded runs per seat, from the verbatim metrics below (`anjir metrics px7`, taken 2026-10-09):

| Phase | Seat / model | Runs | Verdicts | Minutes |
| --- | --- | --- | --- | --- |
| spec | fabian / claude-opus-5-5 (BA rounds) | 6 | 3 ok, 3 blocking | 18.5 |
| spec | helper / Atria-Dawn-Preview (design note reviews 1-4) | 4 | 3 ok, 1 blocking | 243.2 |
| spec | spec-author / gpt-5.6-terra | 7 | 7 ok | 34.0 |
| plan | helper / gpt-5.6-terra (sandbox probe) | 1 | 1 ok | 0.5 |
| plan | plan-author / gpt-5.6-terra | 24 | 21 ok, 3 blocked | 184.8 |
| plan | plan-review / claude-opus-5-5 (plan reviews 1-6) | 6 | 4 ok, 2 blocking | 28.9 |
| plan | plan-review / kenari/deepseek-v4-1-flash (dry runs 1-12 and 1 void row) | 13 | 7 ok, 5 blocking, 1 error | 196.3 |
| develop | developer-routine / kenari/deepseek-v4-1-flash (Tasks 1-4, fix task, 3 Task 4 corrections) | 8 | 8 ok | 26.9 |
| code-review | code-review / claude-opus-5-5 (code reviews 1-2) | 2 | 1 ok, 1 blocking | 10.4 |
| code-review | code-review / gpt-5.6-terra (first pass, delta review) | 2 | 1 ok, 1 blocking | 5.9 |
| code-review | developer-routine / kenari/deepseek-v4-1-flash (fix runs 1-3) | 3 | 3 ok | 3.0 |
| qa | luna-maya / kenari/glm-5-3-flash | 1 | 1 error (report `OK`) | 35.3 |

Total: 77 runs, 766.7 active minutes, wall 6554.8 minutes. Per phase: spec 17 runs 295.7 min; plan 44 runs 391.7; develop 8 runs 26.9; code-review 7 runs 19.3; qa 1 run 35.3. Spec and plan: 61 of 77 runs, 687.4 of 766.7 active minutes (89.7%). Develop, code-review and qa together: 16 runs, 81.5 minutes (10.6%).

Where the active minutes went (computed from the metrics table):
- Atria design note reviews: 243.2 min, 31.7% of all active minutes; 47.2 + 28.7 + 92.5 + 74.7 min; 11,978,696 tokens on the Atria key-1 counter (intent:164, 182, 198, 653, 760). Spec-author plus BA together: 52.5 min.
- Plan review by DeepSeek: 196.3 min in 13 runs (8 runs of 14.3 to 38.6 min, 4 text delta runs of 1.2 to 2.5 min, 1 void row); plan authors 184.8 min.

Where the wall time went. Gaps of 1 hour or more between runs sum to 89.4 hours (about 5,364 of 6,554.8 minutes, 82%); computed from the run times in the metrics table:

| Gap | Hours | What the record says |
| --- | --- | --- |
| 10-04 20:35 to 23:21 | 2.8 | SDD tool pilot and replay test, pm work and user exchanges (intent:389-556) |
| 10-05 00:08 to 05:46 | 5.6 | report of SDD test steps 1-2 at 00:45; the user's reply at 05:40 (intent:578-611). Wait for the user: inference |
| 10-05 06:14 to 08:46 | 2.5 | user's answer at 08:39 (intent:645) |
| 10-05 12:26 to 10-06 20:26 | 32.0 | proposal of 12:28 waited for the user's "ya" at 10-06 20:24 (intent:785, 789). Reason for the delay not found in the record |
| 10-06 21:00 to 10-07 06:48 | 9.8 | night; BA round 3 waited for the Claude window reset (intent:822); 05:53-06:45 the `docs/process.md` split trial (intent:834-923) |
| 10-07 08:29 to 13:37 | 5.1 | pm chain with an empty variable, `cat` waited on standard input; no run for 5 hours, found by the user at 13:34 (intent:977) |
| 10-07 16:32 to 10-08 10:15 | 17.7 | Claude seven-day capacity 97-99% on 10-07, reset 10-08 06:00 (intent:944); the first Opus run came after the user's words of 10:09 (intent:983). What the pm did between 06:00 and 10:09: not found in the record |
| 10-08 13:12 to 15:42 | 2.5 | the pm's wait for the Codex window polled `scripts/capacity.sh`, which stayed at 100%; window reset 15:26; user asked at 15:42 (intent:1020, 1025) |
| 10-08 20:22 to 10-09 07:44 | 11.4 | night; host restart about 07:00 (intent:1055) |

Session changes: 12 pm session ids are named in the record (b903bb21, 709cfbec, c0a068e8, 9398f1e3, 57ae60ac, 2341d17d, 063549c1, 05763d15, e418cce3, f5d3fb4a, d183d8bb, e13013b2) and four handover ids (`w-d7a05a1a172d`, `w-3a22d9acd9aa`, `w-4e27d07a852a`, `w-c80d156f7d01`). Cost of each change in minutes: not measured.

Verdict corrections (rows are not edited): `r-b917767b33eb` recorded `ok`, its report says `blocked` (intent:1002); `r-0fb28c04189b` recorded `error`, its report is `OK` (intent:1062); `r-610513d1d3f1` recorded `error` with no message, not a review (intent:977).

## Unrecorded runs

- Runs recorded under other slices, not in the PX7 report: 22 runs, 111.8 min by `rec`. `px7-pilot` 8 runs 52.9 min (SDD pilot run A and B for spec-kit and OpenSpec, two BA runs, Terra and Atria replay test); `px7-sdd` 12 runs 51.1 min (SDD tool test); `px7-trial` 2 runs 7.8 min (`r-e2eb5b58b334`, `r-496d19c7bf20`, trial of design note revision 4). Source: `.devrun/px7/pilot/`, `sdd/`, `trial/`; intent:389-426, 498-528, 578-603, 673-692, 745-756.
- The four Atria design note reviews (`r-d5be1bcb42ca`, `r-9176b45b6e18`, `r-389d6c226455`, `r-81342fd2c61f`) are recorded in phase `spec`, seat `helper`. §2.12 check 3 is not a spec or BA run; the phase is a choice, not a defect. Source: intent:164, 182, 198, 760.
- The first-pass review `r-acfc78f85b96` (Terra, 3.6 min) is recorded in phase `code-review` because the installed binary has no phase `first-pass` (plan change log, revision 8 row "pr-1 11"). Corrected phase by §2.18: `first-pass`. The `first-pass` row of the retro derivation is 0 runs in the metrics; the first pass is 3.6 min.
- `r-392eeb96be69` (helper, Terra, 0.5 min, phase `plan`): a probe that the two test files run in the Codex sandbox (intent:969).
- pm measurements, no model run: capacity readings by `scripts/capacity.sh`; replays on recorded runs (`facts/replay-1.txt`, `replay-2.txt`, `replay-3.txt`); the 22-case checker test (`facts/checker-mutations.txt`, intent:706-735); the script split of `docs/process.md` and its replay on run logs (`.devrun/process-split/`, intent:854-923); the pm's patch verification and host evidence (`facts/pm-evidence-*`, `pm-patch-verify-*`, `host-evidence-tree.sh`, `host-evidence-tree-2.sh`); the term list (`facts/guard-terms.py`, 37 -> 51 -> 53 terms, intent:1023, 1041, 1044); manual mutations (`facts/manual-mutations.py`, intent:1059).
- PM gates: 40 result files `facts/gate-*.txt`. Failures named in the record: five runs stopped at containment (`f870b2f` runs 1-2, intent:373; `d1ce728` run 1, intent:1032; `21238f2` run 1, intent:1051; `9166c45` run 1, intent:1056). Reasons for the other reruns (`42130ae`, `5aa1d4c`, `a9b667b`, `e99e034`, `f08442a`, `fb788d6`, `d9073e8`, `50ae432`): not found in the record. Last PM gate: pending.
- pm design reviews (§2.2): `facts/plan-design-review-1.md` to `-4.md`; the design note self-reviews (intent:113-142). Not seat runs.
- Interactive pm work: the `docs/process.md` split trial proposal exchange and the OpenSpec/SDD pilot planning (intent:389-398, 854-923).
- The three Task 4 correction runs (`r-59420c2d5260`, `r-5ac788158cb0`, `r-db4e488f6f57`) are recorded in `develop`; they correct the pm's reading of the diff, not a code-review finding. No change asked.
- `.devrun/px7/plan-ambiguities.md` does not exist. See "Plan ambiguities".

## Commits

Range `d7c9bd8..ba829bd`, 70 commits (`git log`); first commit `50ae432`.
- Design note, old-design spec, SDD pilot, tests and trial, 10-04 19:43 to 10-05 12:28 (33): `50ae432` `b25586d` `d534677` `2b8e777` `2b42a8a` `f870b2f` `218c423` `5cdecd3` `290afef` `342f06a` `6d335e2` `679cb37` `918e2c9` `e495765` `e5266d0` `62012cd` `f6da006` `80bf8a9` `1c25eb7` `9969d29` `40dbbb8` `51e636e` `3cd1ced` `83b3a12` `19729b0` `77000cc` `6c9239f` `be74c1b` `e63fbef` `da0d473` `5bfa571` `31fd9f6` `0f4fc17`.
- Spec series 2 and the `docs/process.md` split trial, 10-06 20:51 to 10-07 07:00 (5): `5a6a1a1` revisions 1-2, BA 1-2; `5aed5dd` revision 3; `b9fbd39`, `61c2812` split trial and replay; `d9073e8` revisions 4-5, BA 3-4.
- Plan, 10-07 07:12 to 10-09 09:02 (16): `d48df86` `ccbe886` `fdc59a5` `42130ae` `5aa1d4c` `f08442a` `fb788d6` (revisions 1-7); `9a4a418` record of revisions 1-7; `a9b667b` `e99e034` `d1ce728` `7df33f1` (revisions 8-11); `a5b1513` record of the two OK; `2fd4bfc` revision 12; `204587c` revision 13; `5294740` record of revision 13.
- Code and tests (6): `a0514c8`, `32aacfe`, `32bbf63`, `ca79d85`, `90f62c1`, `342a05f`.
- Process text (2): `21238f2` Task 4; `39809d1` fix after code review 1 (§2.17 `co-pm` exemption and others).
- Records of development, review, host evidence, QA (7): `120370a`, `cf1348c`, `cf43c1b`, `9166c45`, `ca454ba`, `7800af6`, `e35b2ee`.
- Release (1): `ba829bd` 0.22.0. Then the docs commit with this retro.

## Review trail

- Design note (Atria, §2.12 check 3): round 1 `OK`, 11 minor (`r-d5be1bcb42ca`); round 2 `blocking`, 9 findings, 1 blocking (`r-9176b45b6e18`); round 3 `OK`, 7 minor (`r-389d6c226455`); round 4 `OK`, 8 minor (`r-81342fd2c61f`). Trial specification plus BA on revision 4: `blocking`, 12 findings (intent:745-756).
- Spec, old design (BA, Opus): round 1 `blocking`, 1 blocking and 8 minor (`r-494a5cd8081d`); round 2 `OK`, 7 minor (`r-b057f86556b2`), open instead of delta (intent:375). This spec was replaced (intent:791).
- Spec, series 2: BA 1 `blocking`, 1 blocking and 8 minor (`r-05bf972f9751`); BA 2 `blocking`, 7 new findings, 1 blocking (`r-e7b4970d4022`); revision 3 had no BA round; BA 3 `OK`, 5 minor, open (`r-ab356501410b`); BA 4 `OK`, 2 minor, delta (`r-9781fe2d6868`). Approved at revision 5, SHA-256 `5d79c6ec...eeca` (intent:791-798, 926-940).
- Plan (Plan Review seat: DeepSeek dry runs and Opus), revision 1 rejected by the pm before review (intent:967). Dry 1 on rev 2 `blocking`, 6 blocking and 7 major; dry 2 on rev 3 `blocking`, 5 new blocking; dry 3 on rev 4 `blocking`, 1 blocking and 6 major; dry 4 on rev 5 `blocking`, 1 blocking and 3 major; dry 5 on rev 6 `OK`, 2 major and 5 minor; dry 6 on rev 7 `OK`, no new finding (intent:966-973). Opus 1 on rev 7 `blocking`, 11 findings (1 blocking, 3 major, 7 minor); Opus 2 and dry 7 on rev 8 both `blocking` (6 findings; 3 findings); Opus 3 and dry 8 on rev 9 `OK` (5 minor; 1 major and 4 minor); Opus 4 and dry 9 on rev 10 `OK` (5 minor; 1 major and 2 minor); Opus 5 and dry 10 on rev 11 `OK` (4 minor; 3 minor); Opus 6 and dry 11 on rev 12 `OK` (2 minor; 3 minor); dry 12 on rev 13 `OK`, 1 minor, no fix asked (intent:1009, 1022, 1029, 1033, 1037, 1044, 1065). Total plan reviewer rows: 19 (7 blocking, 11 ok, 1 error). Opus was not asked on rev 13 because of `claude-after-ok` (decisions:2026-10-09).
- Code review: first pass Terra `r-acfc78f85b96` `blocking`, 1 finding (the pm withdrew its first reading, intent:1052); code review 1 Opus `r-500aa1d4a458` `blocking`, 9 findings (1 blocking, 8 minor); fix run 1 `r-704d89f26ffd` (`90f62c1`), fix run 2 `r-4f19beab65e6` (`39809d1`); code review 2 Opus `r-edf17f316025` `OK`, 4 new minor, findings 6 and 9 (code part) not fixed, backlog rows 21 and 22; fix run 3 `r-16a5e8f2cfc0` (`342a05f`); delta review Terra `r-394f3fe8e212` `OK`, no new finding (intent:1052-1061).
- QA 1: `r-0fb28c04189b`, report `OK`, two minor notes without action; recorded `error`.

## Baseline comparison

PX5 (`docs/reviews/px5-retro.md`): 37 runs, 232.1 active minutes, wall 1240.6. PX7: 77 runs, 766.7, wall 6554.8 (3.3 times the active minutes, 5.3 times the wall).

| Phase | PX5 runs / active min | PX7 runs / active min | Note |
| --- | --- | --- | --- |
| spec | 16 / 52.7 | 17 / 295.7 | without the 4 Atria design note reviews (243.2 min): 13 runs / 52.5 min, close to PX5 |
| plan | 10 / 78.0 | 44 / 391.7 | 5.0 times; plan-review rows 5 -> 19; plan-author rows 5 -> 24 |
| develop | 6 / 45.2 | 8 / 26.9 | PX5 counted its 3 fix runs here; PX7 counts them in `code-review` |
| code-review | 3 / 38.2 | 7 / 19.3 | 4 review rows + 3 fix rows; PX5 had 3 review rows |
| qa | 2 / 18.0 | 1 / 35.3 | PX5: setup run 3.1 + QA 14.9; PX7: one QA run |
| total | 37 / 232.1 | 77 / 766.7 | |

- Suite: PX5 713 -> 715; PX7 715 -> 723.
- BA rounds on the spec: PX5 7 (6 blocking); PX7 6 BA rows (3 blocking) plus 4 Atria design note rounds before the spec.
- Wall time: PX5 holds one night pause; PX7 holds nine gaps over 1 hour (89.4 h).
- Review cost: the delta measure of PX5 (cache write 134,049 -> 48,185 for plan review) was not repeated in PX7. Plan text delta rows of PX7 (DeepSeek): 1.2 to 2.5 min against 14.3 to 38.6 min for its other 8 rows (metrics table).

## Process lessons

The user's question, 2026-10-09 07:16 WIB: "PX7 kenapa ngga selesai2?" (recorded in the last section of `docs/intent/px7.md`). Earlier questions of the same kind are: "ini ga kelar2 kenapa?" (2026-10-06 21:12, intent:828) with the pm's answer (intent:830), and the 10-08 10:09 and 10:12 words on revisions and the cost of Opus (intent:985-989). Causes below; "rule" means a rule or tool change that exists now. Conclusions marked "inference" are mine.

1. The pm's design note was wrong and reached the spec author unchecked. BA 1 found choice 1 blocking; the pm had seen the case and not written it down (intent:255); replay showed rule 3 as drafted refused 21 of 33 Claude runs (intent:261). Spec revision 1, BA 1 and a redesign were spent on it. Rule: §2.12 three checks and the self-review rule (decisions:2026-10-04, two rows).
2. Four Atria design note rounds before any spec: 243.2 min, 31.7% of active minutes. Round 2 `blocking` findings 1, 3, 4, 5, 9 were the same points BA had found in all three SDD specs (intent:637); the note held "nine design choices down to a message form" (intent:645). Rule: none beyond the §2.12 checks. The pm's proposals (a) to (c) on who writes the design were not decided (intent:645).
3. The pm changed the reviewed note after the Atria `OK` and started three author runs on it (intent:607); the three specs got the same blocking finding. Rule: hash test in every launch command and a review of every change after an `OK` (decisions:2026-10-05; `docs/process.md` line 96). The same guard inside `anjir seat-run` is proposed apart, not approved (intent:611).
4. SDD tool pilot and test: 22 recorded runs, 111.8 min, and the pm's reading and user exchanges from 10-04 20:41 to 10-05 12:28 (intent:383-426, 578-603, 673-756). Cause in the record: the pilot had been put off twice by the pm and the user asked for it (intent:383). Result: no measured advantage of a tool (intent:692); no rule needed. Inference: this span, not the guards, filled the first 16 hours of the wall time.
5. Spec series 2 needed 5 revisions and 4 BA rounds. Six of the seven findings of BA 2 sat in R8, the `docs/process.md` text, whose form came from the pm's brief, changed twice (intent:816, 830). Rule: R8 as one quoted block of the note; BA 3 and BA 4 `OK` (decisions:2026-10-07; intent:927-936).
6. Plan revisions 2 to 4: three blocking rounds in hand-copied test code that the author never ran, because every brief said the suite cannot run in the sandbox (intent:968-969). Rule: code carried as patch files with SHA-256, suite on a clean clone after each task (decisions:2026-10-07); rounds 5 and 6 `OK`.
7. Tests that passed and proved nothing, found one reviewer at a time: Opus 1 found 11 findings after two DeepSeek `OK` rows (intent:972-973, 1009); the pm's term list then found 18 unproven terms in 15 minutes, 6 named by no reviewer (intent:1023). Rule: mutation patches, mutmut and the term list, evidence by the pm on the host (decisions:2026-10-08, two rows).
8. Authors asked for evidence the Codex sandbox cannot produce (mutmut, whole suite): three author runs without a finished revision (plan-9 to plan-11, 10.6 + 12.2 + 9.3 = 32.1 min) and `r-2b8a075a7681` "not usable" (5.6 min) (intent:1011, 1024); the three rows with verdict `blocked` total 27.4 min (metrics). The pm's brief plan-9 had two contradicting sentences (intent:1011); brief plan-17 did not say old assertions stay (intent:1025). Rule: same decisions:2026-10-08 rows. A brief that dictates a command or a reason is checked on the host before it goes out: written in intent:1034, no rule row found.
9. Text-only revisions 10 to 13 (4 revisions, 5 author runs, 7 reviewer rows): each came from a sentence the pm dictated or miscounted (intent:1034, 1038, 1064). The pm's reading of the evidence was also wrong once: a false mutmut justification line read as equivalent (intent:1012). Rule: none found.
10. Two reviewers on every plan round, Opus and DeepSeek in parallel, from revision 8 to 12 (intent:1022, 1029, 1033, 1037, 1044); the user named Opus cost (intent:989). Rule: `claude-after-ok`, delivered by PX7 itself, stopped the Opus row on revision 13 (decisions:2026-10-09).
11. Quota and window waits: Claude seven-day 97% to 99% (intent:944) gave a 17.7 h gap; Codex five-hour 81% (intent:1016) and the pm's polling of `scripts/capacity.sh` that stays at 100% (intent:1025) gave 2.5 h and 16 min. Rule: none found for the polling.
12. pm operating errors: one chain with an empty variable hung for 5 hours and created the void row `r-610513d1d3f1` (intent:977); a refresh showed the pm's pending question without the proposal (intent:856-860). Rule: since then each launch tests brief and copy first and is confirmed running by a second command (intent:977); the pm memory index holds "Background chain guard" and "Refresh with an open question".
13. Gate containment stops: five (see Unrecorded runs). Causes in the record: a stale path of a review copy; seven host-service files created at the host restart; `/^` read as a path from an `awk` pattern (intent:1032, 1051, 1056). Rule: override files per gate; lesson "a check command with a pattern that begins `/^` costs a gate run" (intent:1051).
14. Host restart at about 07:00 on 10-09 lost the pm's evidence script with its scratchpad; rebuilt from transcripts and now kept as `facts/host-evidence-tree.sh` (intent:1055). Rule: none found beyond keeping scripts in `facts/`.
15. Task 4 (`docs/process.md`): the developer's first run passed every string check; the pm's diff reading found 8 content faults; three more runs followed, two of them introduced new faults (intent:1049). Rule: the code-review seat compares each changed section with the block (decisions:2026-10-07).
16. Late findings by a second reviewer in code review: first pass found 1 (`--override -why` in space form; the pm withdrew its first reading, intent:1052), Opus 1 found 9 including the `co-pm` exemption missing from §2.17 (intent:1050, 1052). Rule: none new.

17. Release step: `scripts/release.sh 0.22.0 PX7` exited 1 on `docs/roadmap.md`, because the last cell of the PX7 row was `PR: —` and the script fills the version only after a `·`; the second run wrote nothing, because the three other records held the version already. The pm wrote the cell by hand and the third run passed (decisions:2026-10-09). Rule: none; a new roadmap row gets `PR: — · —` from the start. A script change is not proposed here.
18. Plan text revision 13 took two author runs: the pm's brief named four of the five places of two defects and missed plan line 61, which the pm found when it read the diff against the spec (intent, last section). Same class as lesson 9: a pm brief that lists places is checked with a search for every place of the defect before it goes out.

The answer to the user's question in one paragraph (the pm's reading of the numbers above): development was 8 runs and 26.9 minutes; spec and plan were 61 runs and 687.4 minutes. Of those, 243.2 minutes are the four design note reviews, and 410.0 run minutes (184.8 + 28.9 + 196.3; the phase total 391.7 counts overlapping parallel runs once: the pm's reading of the two tables) are plan authors and plan reviewers over 13 plan revisions. The plan grew because it carried the code as patch files, 43 mutation patches and the evidence rules; every correction of one of these, also of one sentence, cost an author run and one or two reviewer rows. The wall time is mostly gaps (89.4 of 109.2 hours): waits for the user, nights, quota windows, one 5-hour hang.

## Plan ambiguities

`.devrun/px7/plan-ambiguities.md` does not exist (checked in the worktree). The only developer entries with the word `none` are in `progress.md` line 119 and `fix-3.md` (fix run 3: "Ambiguities: none"). Fix runs 1 and 2 and Tasks 1 to 4 wrote no ambiguity line. Places in the record where the developer or the reviewer had to deviate or guess:
- Fix run 1: `python3 -m unittest tests.test_seat_runs_process` failed on `ModuleNotFoundError: No module named 'support'`; the developer reran with `PYTHONPATH=tests` (`progress.md`, section "Fix run 1", step 7). The brief gave no path setting.
- Task 4 first run `r-67176528700c`: all plan checks passed, 8 content faults against R8 and R1 to R7 (intent:1049). Whether the plan text was ambiguous on those points is not recorded.
- Dry runs named plan defects the dry-runner had to work around, e.g. Tasks 1, 2 and 3 failing their own expected output (dry 1, intent:968) and six `DRY-RUN DEVIATION (plan defect)` comments in the test patch (`r-095fe4f23a66`, metrics verdict line).
- Plan line 63, the word "once" (intent:1037, 1042) and the term-list command without `python3` (intent:1034): read in two ways; corrected in revisions 11 and 12.

## Open points for the user

- Merge of PX7: the user's decision (intent:923, 995). PR number: pending.
- How §2.12 ("the same reviewer" after an `OK`) reads beside rule `claude-after-ok`: open for the user before the merge (intent:814, 938). The text is scoped to clearing a block.
- The pm seat's model and the three proposals on who writes the design note (intent:643-645): not decided.
- The guard on reviewed inputs inside `anjir seat-run` (intent:611): proposed apart, not approved.
- Patch-file plans and pm host evidence are "for PX7 only until the user extends it" (decisions:2026-10-07, 2026-10-08, term list row 2026-10-08 has no such limit). Delta review of §2.19 is dated to PX5 (`docs/process.md` §2.19); an extension for PX7 is not found in the record.
- Roadmap backlog rows 21 (undecodable bytes in override reason, `cwd`, log path) and 22 (style of `seat_runs.py`, `seat_recorder.py`): recorded, not approved (`docs/roadmap.md`, intent:1053). Row 20 (`traceability.py` form checks) and row 11 (SDD tools): not approved (intent:743, 554).
- Left-open text in §2.12: the roster seat key of the design note review, and the reviewer while Atria holds the pm seat (intent:540).
- Lobby file set: four questions in `docs/intent/lobby-file-set.md` not answered; the next work after PX7 is not decided (intent:538-540, 576).
- Trial split of `docs/process.md`: not made real; trial files stay in `.devrun/process-split/`; the second part of the user's design (one-line rule, the "why" in `docs/decisions.md`) is not tested (intent:919).
- Left in place because a delete needs the user's word per path: scratch files of the plan author under `/private/tmp` (intent:975) and `/private/tmp/x` of the DeepSeek reviewer (intent:1027).
- QA recorded `error` against a report `OK`: the pm states it in the merge request (intent:1062). Token saving of the guards: not measured (intent:123, 338).
- Metrics header "Projects: 2": the record does not say which runs carry the second project id (helper finding; not examined by the pm).

## Seat-run metrics, verbatim

# Seat runs: px7

Runs: 77 (open: 0). Projects: 2. First start: 2026-10-04 19:45. Last end: 2026-10-09 09:00. Wall: 6554.8 min. Times: WIB.

## Per phase

| Phase | Runs | Active min | Wall min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | 17 | 295.7 | 3553.9 | 13 | 4 | 0 | 0 | 0 | 0 |
| plan | 44 | 391.7 | 2994.6 | 33 | 7 | 3 | 0 | 1 | 0 |
| develop | 8 | 26.9 | 112.7 | 8 | 0 | 0 | 0 | 0 | 0 |
| code-review | 7 | 19.3 | 733.1 | 5 | 2 | 0 | 0 | 0 | 0 |
| qa | 1 | 35.3 | 35.3 | 0 | 0 | 0 | 0 | 1 | 0 |
| total | 77 | 766.7 | 6554.8 | 59 | 13 | 3 | 0 | 2 | 0 |

## Per seat and model

| Phase | Seat | Model | Runs | Min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | fabian | claude-opus-5-5 | 6 | 18.5 | 3 | 3 | 0 | 0 | 0 | 0 |
| spec | helper | Atria-Dawn-Preview | 4 | 243.2 | 3 | 1 | 0 | 0 | 0 | 0 |
| spec | spec-author | gpt-5.6-terra | 7 | 34.0 | 7 | 0 | 0 | 0 | 0 | 0 |
| plan | helper | gpt-5.6-terra | 1 | 0.5 | 1 | 0 | 0 | 0 | 0 | 0 |
| plan | plan-author | gpt-5.6-terra | 24 | 184.8 | 21 | 0 | 3 | 0 | 0 | 0 |
| plan | plan-review | claude-opus-5-5 | 6 | 28.9 | 4 | 2 | 0 | 0 | 0 | 0 |
| plan | plan-review | kenari/deepseek-v4-1-flash | 13 | 196.3 | 7 | 5 | 0 | 0 | 1 | 0 |
| develop | developer-routine | kenari/deepseek-v4-1-flash | 8 | 26.9 | 8 | 0 | 0 | 0 | 0 | 0 |
| code-review | code-review | claude-opus-5-5 | 2 | 10.4 | 1 | 1 | 0 | 0 | 0 | 0 |
| code-review | code-review | gpt-5.6-terra | 2 | 5.9 | 1 | 1 | 0 | 0 | 0 | 0 |
| code-review | developer-routine | kenari/deepseek-v4-1-flash | 3 | 3.0 | 3 | 0 | 0 | 0 | 0 | 0 |
| qa | luna-maya | kenari/glm-5-3-flash | 1 | 35.3 | 0 | 0 | 0 | 0 | 1 | 0 |

## Runs

| Id | Phase | Seat | Model | Start | End | Min | Exit | Verdict | Verdict line |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| r-5a6536c1f4fd | spec | spec-author | gpt-5.6-terra | 2026-10-04 19:45 | 2026-10-04 19:49 | 3.6 | 0 | ok | OK |
| r-494a5cd8081d | spec | fabian | claude-opus-5-5 | 2026-10-04 19:50 | 2026-10-04 19:54 | 4.0 | 0 | blocking | blocking: R2 treats every `qa`-phase run as the QA run, but §2.18 puts QA fix ru |
| r-399f8dc6369c | spec | spec-author | gpt-5.6-terra | 2026-10-04 20:23 | 2026-10-04 20:29 | 5.6 | 0 | ok | OK |
| r-b057f86556b2 | spec | fabian | claude-opus-5-5 | 2026-10-04 20:32 | 2026-10-04 20:35 | 3.3 | 0 | ok | OK |
| r-d5be1bcb42ca | spec | helper | Atria-Dawn-Preview | 2026-10-04 23:21 | 2026-10-05 00:08 | 47.2 | 0 | ok | OK |
| r-9176b45b6e18 | spec | helper | Atria-Dawn-Preview | 2026-10-05 05:46 | 2026-10-05 06:14 | 28.7 | 0 | blocking | blocking: the refusal message is specified as `refused: <rule>: <reason>` (line  |
| r-389d6c226455 | spec | helper | Atria-Dawn-Preview | 2026-10-05 08:46 | 2026-10-05 10:19 | 92.5 | 0 | ok | OK |
| r-81342fd2c61f | spec | helper | Atria-Dawn-Preview | 2026-10-05 11:12 | 2026-10-05 12:26 | 74.7 | 0 | ok | OK |
| r-998e5bc9737c | spec | spec-author | gpt-5.6-terra | 2026-10-06 20:26 | 2026-10-06 20:32 | 5.6 | 0 | ok | OK |
| r-05bf972f9751 | spec | fabian | claude-opus-5-5 | 2026-10-06 20:32 | 2026-10-06 20:36 | 3.6 | 0 | blocking | blocking: R3 lets a `no-project` refusal omit the other rules that the same over |
| r-471fe8feed6b | spec | spec-author | gpt-5.6-terra | 2026-10-06 20:37 | 2026-10-06 20:46 | 8.3 | 0 | ok | OK |
| r-e7b4970d4022 | spec | fabian | claude-opus-5-5 | 2026-10-06 20:46 | 2026-10-06 20:49 | 3.2 | 0 | blocking | blocking: R8's §2.21 sentence "P1 applies only to the first-pass and qa model-se |
| r-c384cf90c164 | spec | spec-author | gpt-5.6-terra | 2026-10-06 20:53 | 2026-10-06 21:00 | 7.2 | 0 | ok | OK |
| r-99684539bed5 | spec | spec-author | gpt-5.6-terra | 2026-10-07 06:48 | 2026-10-07 06:51 | 2.2 | 0 | ok | OK |
| r-ab356501410b | spec | fabian | claude-opus-5-5 | 2026-10-07 06:52 | 2026-10-07 06:55 | 3.0 | 0 | ok | OK |
| r-0bcbdee5e481 | spec | spec-author | gpt-5.6-terra | 2026-10-07 06:56 | 2026-10-07 06:57 | 1.5 | 0 | ok | OK |
| r-9781fe2d6868 | spec | fabian | claude-opus-5-5 | 2026-10-07 06:58 | 2026-10-07 06:59 | 1.5 | 0 | ok | OK |
| r-7aa53cbd2b3d | plan | plan-author | gpt-5.6-terra | 2026-10-07 07:05 | 2026-10-07 07:11 | 6.0 | 0 | ok | OK |
| r-a76f90ec4618 | plan | plan-author | gpt-5.6-terra | 2026-10-07 07:13 | 2026-10-07 07:21 | 8.2 | 0 | ok | OK |
| r-ffe2eec1ddec | plan | plan-review | kenari/deepseek-v4-1-flash | 2026-10-07 07:24 | 2026-10-07 07:43 | 19.8 | 0 | blocking | blocking:` Tasks 1, 2 and 3 each fail their own stated expected output when appl |
| r-2f3b69422e24 | plan | plan-author | gpt-5.6-terra | 2026-10-07 07:44 | 2026-10-07 07:50 | 6.2 | 0 | ok | OK |
| r-490340746bb2 | plan | plan-review | kenari/deepseek-v4-1-flash | 2026-10-07 07:53 | 2026-10-07 08:10 | 17.5 | 0 | blocking | blocking:` Revision 3 resolves every round-1 blocking finding and now ends each  |
| r-392eeb96be69 | plan | helper | gpt-5.6-terra | 2026-10-07 08:11 | 2026-10-07 08:11 | 0.5 | 0 | ok | OK |
| r-e26ed8c11b51 | plan | plan-author | gpt-5.6-terra | 2026-10-07 08:12 | 2026-10-07 08:17 | 4.6 | 0 | blocked | blocked: mutation evidence tidak lengkap |
| r-3fc0cf3023bc | plan | plan-author | gpt-5.6-terra | 2026-10-07 08:18 | 2026-10-07 08:29 | 11.8 | 0 | ok | OK |
| r-610513d1d3f1 | plan | plan-review | kenari/deepseek-v4-1-flash | 2026-10-07 13:37 | 2026-10-07 13:37 | 0.0 | 1 | error |  |
| r-d4c0700c2e79 | plan | plan-review | kenari/deepseek-v4-1-flash | 2026-10-07 13:41 | 2026-10-07 14:05 | 24.6 | 0 | blocking | blocking:` Task 2 as written inserts the same seat-run id `r-…0000000000a9` twic |
| r-0e70b73e3da0 | plan | plan-author | gpt-5.6-terra | 2026-10-07 14:07 | 2026-10-07 14:21 | 14.0 | 0 | ok | OK |
| r-095fe4f23a66 | plan | plan-review | kenari/deepseek-v4-1-flash | 2026-10-07 14:35 | 2026-10-07 14:51 | 16.4 | 0 | blocking | blocking: the six DRY-RUN DEVIATION (plan defect) comments baked into `task-2-te |
| r-921d570d003a | plan | plan-author | gpt-5.6-terra | 2026-10-07 14:53 | 2026-10-07 15:05 | 12.4 | 0 | ok | OK |
| r-114e00aa00ea | plan | plan-review | kenari/deepseek-v4-1-flash | 2026-10-07 15:14 | 2026-10-07 15:52 | 38.6 | 0 | ok | OK |
| r-4cfe8adbecce | plan | plan-author | gpt-5.6-terra | 2026-10-07 15:53 | 2026-10-07 16:09 | 16.3 | 0 | ok | OK |
| r-49d7de3d8ecf | plan | plan-review | kenari/deepseek-v4-1-flash | 2026-10-07 16:18 | 2026-10-07 16:32 | 14.3 | 0 | ok | OK |
| r-158b28d80e22 | plan | plan-review | claude-opus-5-5 | 2026-10-08 10:15 | 2026-10-08 10:22 | 7.2 | 0 | blocking | blocking: AC2 is not delivered — R2's caller-model gate and its seat and phase s |
| r-a5878e055706 | plan | plan-author | gpt-5.6-terra | 2026-10-08 10:26 | 2026-10-08 10:37 | 10.6 | 0 | blocked | blocked: mutmut tidak bisa berjalan karena sandbox menolak akses cache `uv`: |
| r-96fc7c6dff0e | plan | plan-author | gpt-5.6-terra | 2026-10-08 10:40 | 2026-10-08 10:52 | 12.2 | 0 | blocked | blocked: patch final dibuat terhadap baseline author-copy-4 (`fdc59a5` lineage), |
| r-b917767b33eb | plan | plan-author | gpt-5.6-terra | 2026-10-08 10:59 | 2026-10-08 11:08 | 9.3 | 0 | ok | OK |
| r-4863875b3852 | plan | plan-author | gpt-5.6-terra | 2026-10-08 11:10 | 2026-10-08 11:18 | 8.3 | 0 | ok | OK |
| r-25cadfdd5948 | plan | plan-author | gpt-5.6-terra | 2026-10-08 11:35 | 2026-10-08 11:41 | 5.8 | 0 | ok | OK |
| r-cd053961d2b4 | plan | plan-author | gpt-5.6-terra | 2026-10-08 11:57 | 2026-10-08 12:04 | 6.9 | 0 | ok | OK |
| r-f9bbe35c8870 | plan | plan-author | gpt-5.6-terra | 2026-10-08 12:18 | 2026-10-08 12:22 | 3.9 | 0 | ok | OK |
| r-b6c1bb1bc43c | plan | plan-author | gpt-5.6-terra | 2026-10-08 12:22 | 2026-10-08 12:25 | 2.9 | 0 | ok | OK |
| r-5da92eabd20c | plan | plan-review | kenari/deepseek-v4-1-flash | 2026-10-08 12:31 | 2026-10-08 12:54 | 23.0 | 0 | blocking | blocking: the plan's Task 3 mutmut command, as written (`paths_to_mutate` + `tes |
| r-da95728ed561 | plan | plan-review | claude-opus-5-5 | 2026-10-08 12:31 | 2026-10-08 12:39 | 8.1 | 0 | blocking | blocking: the slice scope and the started_at order of the guard_rules query can  |
| r-2b8a075a7681 | plan | plan-author | gpt-5.6-terra | 2026-10-08 13:06 | 2026-10-08 13:12 | 5.6 | 0 | ok | OK |
| r-b1ae225ca65a | plan | plan-author | gpt-5.6-terra | 2026-10-08 15:42 | 2026-10-08 16:05 | 23.2 | 0 | ok | OK |
| r-25248193b183 | plan | plan-author | gpt-5.6-terra | 2026-10-08 16:30 | 2026-10-08 16:34 | 4.4 | 0 | ok | OK |
| r-73663e2b8dc7 | plan | plan-review | claude-opus-5-5 | 2026-10-08 16:58 | 2026-10-08 17:05 | 6.7 | 0 | ok | OK |
| r-c49c2c864a35 | plan | plan-review | kenari/deepseek-v4-1-flash | 2026-10-08 17:00 | 2026-10-08 17:34 | 34.3 | 0 | ok | OK |
| r-faeedb341dec | plan | plan-author | gpt-5.6-terra | 2026-10-08 17:38 | 2026-10-08 17:41 | 3.4 | 0 | ok | OK |
| r-07e944d1132a | plan | plan-review | claude-opus-5-5 | 2026-10-08 17:45 | 2026-10-08 17:47 | 2.4 | 0 | ok | OK |
| r-cd586d18f2cd | plan | plan-review | kenari/deepseek-v4-1-flash | 2026-10-08 17:45 | 2026-10-08 17:48 | 2.5 | 0 | ok | OK |
| r-9a26a62eb435 | plan | plan-author | gpt-5.6-terra | 2026-10-08 17:50 | 2026-10-08 17:53 | 3.4 | 0 | ok | OK |
| r-1c8aa9489f1b | plan | plan-review | claude-opus-5-5 | 2026-10-08 17:56 | 2026-10-08 17:59 | 2.5 | 0 | ok | OK |
| r-88152f532999 | plan | plan-review | kenari/deepseek-v4-1-flash | 2026-10-08 17:56 | 2026-10-08 17:59 | 2.3 | 0 | ok | OK |
| r-4e260f25e53c | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-08 18:01 | 2026-10-08 18:05 | 4.4 | 0 | ok | OK |
| r-deee91e77884 | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-08 18:08 | 2026-10-08 18:12 | 4.5 | 0 | ok | OK |
| r-52df7b589de4 | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-08 18:15 | 2026-10-08 18:20 | 5.0 | 0 | ok | OK |
| r-2c2f2884bd13 | plan | plan-author | gpt-5.6-terra | 2026-10-08 18:56 | 2026-10-08 18:59 | 2.3 | 0 | ok | OK |
| r-4bb5b644cb3e | plan | plan-review | claude-opus-5-5 | 2026-10-08 19:02 | 2026-10-08 19:04 | 1.9 | 0 | ok | OK |
| r-549130aeb06d | plan | plan-review | kenari/deepseek-v4-1-flash | 2026-10-08 19:02 | 2026-10-08 19:04 | 1.7 | 0 | ok | OK |
| r-0422051dadd1 | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-08 19:07 | 2026-10-08 19:12 | 4.7 | 0 | ok | OK |
| r-67176528700c | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-08 19:42 | 2026-10-08 19:48 | 5.9 | 0 | ok | OK: Task 4 of revision 12 carried out; all six checks meet their expected change |
| r-59420c2d5260 | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-08 19:50 | 2026-10-08 19:51 | 1.4 | 0 | ok | OK |
| r-5ac788158cb0 | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-08 19:52 | 2026-10-08 19:53 | 0.7 | 0 | ok | OK |
| r-db4e488f6f57 | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-08 19:53 | 2026-10-08 19:53 | 0.3 | 0 | ok | OK |
| r-acfc78f85b96 | code-review | code-review | gpt-5.6-terra | 2026-10-08 20:03 | 2026-10-08 20:07 | 3.6 | 0 | blocking | blocking: R5 exact error contract dilanggar untuk alasan override yang diawali ` |
| r-500aa1d4a458 | code-review | code-review | claude-opus-5-5 | 2026-10-08 20:09 | 2026-10-08 20:16 | 6.7 | 0 | blocking | blocking: `docs/process.md` §2.17 states the Claude verdict rules for "any seat" |
| r-704d89f26ffd | code-review | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-08 20:19 | 2026-10-08 20:21 | 1.8 | 0 | ok | OK |
| r-4f19beab65e6 | code-review | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-08 20:22 | 2026-10-08 20:22 | 0.5 | 0 | ok | OK |
| r-edf17f316025 | code-review | code-review | claude-opus-5-5 | 2026-10-09 07:44 | 2026-10-09 07:48 | 3.7 | 0 | ok | OK |
| r-16a5e8f2cfc0 | code-review | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-09 07:49 | 2026-10-09 07:50 | 0.7 | 0 | ok | OK |
| r-394f3fe8e212 | code-review | code-review | gpt-5.6-terra | 2026-10-09 08:14 | 2026-10-09 08:16 | 2.3 | 0 | ok | OK |
| r-0fb28c04189b | qa | luna-maya | kenari/glm-5-3-flash | 2026-10-09 08:14 | 2026-10-09 08:49 | 35.3 | 1 | error | OK |
| r-fc3eb7dcc0b4 | plan | plan-author | gpt-5.6-terra | 2026-10-09 08:54 | 2026-10-09 08:57 | 2.7 | 0 | ok | OK |
| r-b72b5af8a8f1 | plan | plan-author | gpt-5.6-terra | 2026-10-09 08:58 | 2026-10-09 08:58 | 0.6 | 0 | ok | OK |
| r-5eecff568892 | plan | plan-review | kenari/deepseek-v4-1-flash | 2026-10-09 08:59 | 2026-10-09 09:00 | 1.2 | 0 | ok | OK |
