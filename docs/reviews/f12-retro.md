# F12 retro (pm report, 2026-10-03)

Rules: docs/process.md §2.18.

## Outcome

- F12 is the views/render split: the data and text halves of the status, standup, log and inbox code of
  `anjir.py` moved to `anjirlib/core/views.py` (data) and `anjirlib/cli/render.py` (text). No behavior change.
  Approved spec `docs/specs/2026-09-30-anjir-f12-design.md` (revision 1.3), plan `docs/plans/2026-10-01-anjir-f12.md`
  (revision 2).
- Scope moves before development (decision rows 2026-09-30 "F12 spec rev 1.1 BA" and 2026-10-01 "F12 spec rev 1.2 BA
  re-review pm answers"): `doctor_data` moved to FH1; the four read operations `status`, `inbox`, `log`, `standup`
  moved out of F12 to the FA backlog row 7 in `docs/roadmap.md`.
- Branch `f12`, worktree `~/work/worktrees/anjir/f12`. PR #20 (`mfh7/anjir`), opened as a draft on 2026-10-02 10:1x WIB,
  before the rule "PR opens at the end" (user 2026-10-02 23:07 WIB, `docs/process.md` §2.15); the pm marks it ready
  after this commit. Version 0.20.2 (patch).
- Start 2026-10-02 07:34 WIB (user start signal "Ya"). Done 2026-10-03: code review round 2 OK 2026-10-02 23:51 WIB,
  QA round 1 OK 2026-10-02 23:59 WIB.
- Base `b611959` (master `27ade11`, 0.20.1). Range `b611959..bd76b8e` plus this docs commit. Rebased twice: on master
  `711090f` (0.20.0) before Task 1, and on `27ade11` (0.20.1) before code review round 2.
- Suite: base B = 706, after Task 8 and fix F1 710 (B+4), on `python3` 3.14.8 and `python3.12` 3.12.14.
  pm gate at `f1c019b`: `RESULT: pass`, `Ran 710 tests` (`.devrun/f12/facts/gate-f1c019b92655-3.txt`).
- Mutations: 54 manual rows (Tasks 1, 2, 4-8; Task 3 has none), all killed; code review round 2 ran 12 more own
  mutations, 12 of 12 killed.
- All reviews end `OK`; no code finding is open (see "Review trail"). Not merged and not tagged at the time of this
  report; the merge waits for the user.
- Second recorded-data retro (PX3 was the first). The recorder covers the run from dry run 3 on; spec, BA, plan,
  plan review and dry runs 1-2 are under "Unrecorded runs".

## Seat-run data

`anjir metrics f12` in the worktree `~/work/worktrees/anjir/f12`, 2026-10-03, verbatim:

# Seat runs: f12

Runs: 17 (open: 0). Projects: 1. First start: 2026-10-02 07:40. Last end: 2026-10-02 23:59. Wall: 979.4 min. Times: WIB.

## Per phase

| Phase | Runs | Active min | Wall min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | 0 | 0.0 | — | 0 | 0 | 0 | 0 | 0 | 0 |
| plan | 3 | 44.4 | 45.2 | 1 | 1 | 0 | 1 | 0 | 0 |
| develop | 8 | 78.6 | 93.8 | 8 | 0 | 0 | 0 | 0 | 0 |
| code-review | 5 | 67.8 | 821.2 | 3 | 0 | 0 | 0 | 2 | 0 |
| qa | 1 | 4.3 | 4.3 | 1 | 0 | 0 | 0 | 0 | 0 |
| total | 17 | 195.1 | 979.4 | 13 | 1 | 0 | 1 | 2 | 0 |

## Per seat and model

| Phase | Seat | Model | Runs | Min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| plan | dry-run | kenari/deepseek-v4-1-flash | 3 | 44.4 | 1 | 1 | 0 | 1 | 0 | 0 |
| develop | developer-routine | kenari/deepseek-v4-1-flash | 8 | 78.6 | 8 | 0 | 0 | 0 | 0 | 0 |
| code-review | code-review | claude-opus-5-5 | 2 | 6.1 | 2 | 0 | 0 | 0 | 0 | 0 |
| code-review | developer-routine | kenari/deepseek-v4-1-flash | 1 | 17.7 | 1 | 0 | 0 | 0 | 0 | 0 |
| code-review | helper | kenari/glm-5-3-flash | 2 | 47.1 | 0 | 0 | 0 | 0 | 2 | 0 |
| qa | luna-maya | gpt-5.6-terra | 1 | 4.3 | 1 | 0 | 0 | 0 | 0 | 0 |

## Runs

| Id | Phase | Seat | Model | Start | End | Min | Exit | Verdict | Verdict line |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| r-b274eae5633a | plan | dry-run | kenari/deepseek-v4-1-flash | 2026-10-02 07:40 | 2026-10-02 08:23 | 42.8 | 0 | blocking | blocking: Task 8 step 6 check (4) commands use the literal metavariable BASE (an |
| r-53cfa13581cc | plan | dry-run | kenari/deepseek-v4-1-flash | 2026-10-02 08:23 | 2026-10-02 08:24 | 0.9 | 0 | none |  |
| r-05896d5598d7 | plan | dry-run | kenari/deepseek-v4-1-flash | 2026-10-02 08:24 | 2026-10-02 08:25 | 0.7 | 0 | ok | OK |
| r-3b704509653e | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-02 08:26 | 2026-10-02 08:38 | 12.0 | 0 | ok | OK |
| r-7709929ca58c | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-02 08:40 | 2026-10-02 08:53 | 13.0 | 0 | ok | OK |
| r-0d2cfb59239b | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-02 08:54 | 2026-10-02 08:59 | 4.7 | 0 | ok | OK |
| r-7f3cf0c024cc | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-02 09:03 | 2026-10-02 09:10 | 7.2 | 0 | ok | OK |
| r-321383107d68 | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-02 09:12 | 2026-10-02 09:21 | 8.6 | 0 | ok | OK |
| r-24fd49b84df6 | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-02 09:23 | 2026-10-02 09:31 | 8.1 | 0 | ok | OK |
| r-9465c12fbb4b | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-02 09:33 | 2026-10-02 09:43 | 9.8 | 0 | ok | OK |
| r-053668ae466c | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-02 09:44 | 2026-10-02 10:00 | 15.2 | 0 | ok | OK |
| r-2ffbc5f3f428 | code-review | helper | kenari/glm-5-3-flash | 2026-10-02 10:09 | 2026-10-02 10:31 | 21.4 | 1 | error | OK |
| r-c8267c61550a | code-review | code-review | claude-opus-5-5 | 2026-10-02 10:10 | 2026-10-02 10:13 | 3.1 | 0 | ok | OK |
| r-c23d8fa27774 | code-review | helper | kenari/glm-5-3-flash | 2026-10-02 22:47 | 2026-10-02 23:13 | 25.7 | 1 | error | OK |
| r-594d75f7a3c1 | code-review | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-02 23:14 | 2026-10-02 23:32 | 17.7 | 0 | ok | OK |
| r-6bed7f5b2c84 | code-review | code-review | claude-opus-5-5 | 2026-10-02 23:48 | 2026-10-02 23:51 | 3.0 | 0 | ok | OK |
| r-4b997d4c9a59 | qa | luna-maya | gpt-5.6-terra | 2026-10-02 23:55 | 2026-10-02 23:59 | 4.3 | 0 | ok | OK |

Reading notes, with the corrections of the next section applied (the pasted report is not changed):

- The `spec` phase has no runs: all spec and BA work is unrecorded.
- The `plan` phase holds dry run 3 only (3 runs: `r-b274eae5633a` blocking, `r-53cfa13581cc` no report, `r-05896d5598d7` OK).
- The `code-review` Wall of 821.2 min holds the idle gap between 10:31 and 22:47 WIB (lesson 3).
- Seat `helper` rows are independent first-pass runs, not fix runs. The fix run is `r-594d75f7a3c1`.
- `Projects: 1`.

## Unrecorded runs

Runs started without the recorder. The spec author, BA rounds, plan author, plan review and dry runs 1-2 ran
2026-09-30 to 2026-10-01, before the recorder existed. Times are WIB. Source for start and end is the creation time
(start) and the last modification time (end) of the run log in `.devrun/f12/`, read with `stat`; "not recorded"
means the F12 files do not state it. All rows are "not from seat_runs".

| Seat | Model | Phase | Start | End | Source | Reason |
| --- | --- | --- | --- | --- | --- | --- |
| spec-author (rev 1) | claude-opus-5-5 | spec | 2026-09-30 22:57 | 2026-09-30 23:08 | `spec-1.md`; model: `ba-1.md` line 3 | before the recorder |
| spec-author (rev 1.1) | claude-opus-5-5 | spec | 2026-09-30 23:18 | 2026-09-30 23:21 | `spec-11.md`; model as above | before the recorder |
| ba (Fabian) round 1 | Fable (id not recorded) | spec | 2026-09-30 23:21 | 2026-09-30 23:26 | `ba-1.md`; model: `ba-1.md` line 3 | before the recorder |
| spec-author (rev 1.2) | claude-opus-5-5 | spec | 2026-09-30 23:27 | 2026-09-30 23:33 | `spec-r2.md`; model as above | before the recorder |
| ba (Fabian) round 2 | Fable (id not recorded) | spec | 2026-09-30 23:42 | 2026-09-30 23:44 | `ba-2.md` | before the recorder |
| spec-author (rev 1.3) | claude-opus-5-5 | spec | 2026-10-01 00:23 | 2026-10-01 00:27 | `spec-r3.md`; model as above | before the recorder |
| ba (Fabian) round 3 | Fable (id not recorded) | spec | 2026-10-01 00:44 | 2026-10-01 00:46 | `ba-3.md` | before the recorder |
| plan-author (rev 1) | Sonnet (id not recorded) | plan | 2026-10-01 01:27 | 2026-10-01 01:47 | `plan-1.md`; model: decision row 2026-10-01 "F12 plan rev 1 pm answers" | before the recorder |
| plan review | Opus (id not recorded) | plan | 2026-10-01 01:48 | 2026-10-01 02:05 | `pr-1.md`; model: decision row 2026-10-01 "F12 plan revision 2 approved" | before the recorder |
| dry-run 1 | kenari/deepseek-v4-1-flash | plan | 2026-10-01 01:48 | 2026-10-01 02:39 | `dry-1.md` (log header line) | before the recorder |
| plan-author (rev 2) | Sonnet (id not recorded) | plan | 2026-10-01 02:40 | 2026-10-01 02:45 | `plan-2.md`; model as above | before the recorder |
| plan review | Opus (id not recorded) | plan | 2026-10-01 04:21 | 2026-10-01 04:27 | `pr-2.md`; model as above | before the recorder |
| dry-run 2 | kenari/deepseek-v4-1-flash | plan | 2026-10-01 04:21 | 2026-10-01 05:02 | `dry-2.md` (log header line) | before the recorder |

Notes on the rows: the ba-1 review reads spec revision 1.1 (`076e893`); ba-2 reads revision 1.2 (`7ad3e41`); ba-3 reads
revision 1.3. Plan review 1 and dry run 1 started in the same minute; so did plan review 2 and dry run 2. The plan author's model is stated only as "Sonnet" in the decision row; the exact id is
not recorded.

Corrections to recorded runs (rows are never edited):

| Id | Recorded | Corrected | Reason |
| --- | --- | --- | --- |
| `r-b274eae5633a` (dry run 3) | verdict `blocking`, finding D8 | verdict `blocking` stands as recorded; D8 withdrawn by the same seat in `r-05896d5598d7` (`OK`) | D8 ran step 6 check (4) with the literal word `BASE`; the plan defines `BASE` as a value to substitute. With the substitution all four sub-checks pass (`facts/dry-3c.md`; decision row 2026-10-02 "F12 development start"). |
| `r-53cfa13581cc` | verdict `none` | no change; ended without a report | The run produced no verdict line. |
| `r-2ffbc5f3f428` (fp-1) | exit 1, verdict `error` | error is an internet outage (DNS, `getaddrinfo ENOTFOUND kenari.id`); no report | The run died after 21.4 min. It was rerun as fp-1b. |
| `r-c23d8fa27774` (fp-1b) | exit 1, verdict `error` | the report is complete and its last line is `OK` (cause of exit 1 not established) | `facts/fp-1b.md`. |
| `r-2ffbc5f3f428`, `r-c23d8fa27774` | seat `helper` | independent first pass (§2.15), counted as review, not as fix | The roster has no first-pass seat key, so both runs carry `helper`. Under the §2.18 derivation "all other rows in phase `code-review`" they would count as fix time. |
| `r-594d75f7a3c1` | phase `code-review`, seat `developer-routine` | no change; this is the fix run F1 | Fix run for code review round 1 and first-pass finding 1. |

## Commits

`b611959..bd76b8e` plus this docs commit; `git log --format='%h %ad %s'`, WIB. All ids are post-rebase (second rebase
on `27ade11`).

Pm records before and between the task commits:

- `c81f272` 10-02 08:25 development start and dry run 3 record.
- `383f79f` 10-02 23:08 `docs/process.md` §2.15: the slice PR opens at the end again, no draft before review (user
  rule; not F12 scope, has its own decision row).
- `5645d72` 10-02 23:47 second rebase on 0.20.1 recorded.
- `2b1bafb` 10-02 23:51 review rounds 1-2 outcome recorded.

Delivery (developer seat, committed by the pm):

- `89bf41c` 08:40 Task 1 pin F12 view outputs (test only, suite B+1)
- `13a3395` 08:54 Task 2 move view helpers to views and render (B+3)
- `82385f1` 09:03 Task 3 move `TestReplyState` to `tests/test_views.py` (B+3)
- `17d4398` 09:12 Task 4 split shared status sections into views and render (B+3)
- `f7339be` 09:23 Task 5 split standup team and conversations (B+3)
- `f693e45` 09:33 Task 6 split log and inbox (B+3)
- `57478c9` 09:44 Task 7 split status (B+3)
- `f3b12c5` 10:02 Task 8 split standup and prove F12 structure (B+4)

Review fix and release:

- `f1c019b` 23:36 fix F1, code review round 1 findings (suite stays B+4)
- `bd76b8e` 10-03 00:00 release F12 0.20.2
- this commit: roadmap row and dispositions, retro

## Review trail

Records under `.devrun/f12/` and `.devrun/f12/facts/`; decision rows in `docs/decisions.md` dated 2026-09-30 to
2026-10-02. For every artifact the reviewer's model differs from the author's.

| Artifact | Review | Seat and model | Verdict | Findings and closure |
| --- | --- | --- | --- | --- |
| Spec rev 1.1 | `ba-1.md` | BA, Fable | `blocking` | 3 blocking (`doctor_data` deferral without a decision; excluded fields still reach HTTP; literal test counts and line-exact report), 9 non-blocking; pm answers (decision row 2026-09-30); revision 1.2 |
| Spec rev 1.2 | `ba-2.md` | BA, Fable | `OK` | findings 1-3 resolved; N1-N4 non-blocking; pm answers N3 (four read operations leave F12) and open question 2 (decision row 2026-10-01); revision 1.3 |
| Spec rev 1.3 | `ba-3.md` | BA, Fable | `OK` | all ba-2 findings resolved or moot; N5-N6 wording only |
| Plan rev 1 | `pr-1.md`, `dry-1.md` | plan review Opus; dry run DeepSeek | both `blocking` | review: B1 patch spies trip the frozen F9 scanner, B2 mutation M8.6 survives, M1 wrong red in Task 2, 4 minor; dry run: same two blocking points (F9 scanner, M8.6 equivalent mutant); plan notes G1 and A1 answered by the pm (decision row 2026-10-01); revision 2 |
| Plan rev 2 | `pr-2.md`, `dry-2.md` | same | review `OK`; dry run `OK` | review: 2 major, 2 minor (mktemp location, facade routing mutation, expected failures, test-caller script limits); dry run: no defect; plan approved (decision row 2026-10-01) |
| Plan rev 2 on current code | `facts/dry-3.md`, `dry-3c.md` | dry run DeepSeek | `blocking`, then `OK` | D8 (literal `BASE`) withdrawn by the same seat; other notes stale descriptive facts; no plan revision (decision row 2026-10-02) |
| Code at `e4dbcc7` (before second rebase) | `facts/cr-1.md` | code review round 1, Opus | `OK` | 4 minor, all on test strength; fixed by F1 |
| Code at `e4dbcc7` | `facts/fp-1b.md` | first pass, GLM 5.3 Flash | `OK` | 2 minor, 1 informational; finding 1 fixed by F1, finding 2 retro note, finding 3 to F13; first run fp-1 died on DNS |
| Fix F1 `f1c019b` | `facts/cr-2.md` | code review round 2, Opus | `OK` | cr-1 findings 1-4 and fp-1b finding 1 closed; own mutation run 12 of 12 killed; 2 minor on records (deferrals not in a tracked file; no decision row for round 1), closed by the decision row and this commit |
| Behavior at `2b1bafb` | `facts/qa-1.md` | QA, gpt-5.6-terra | `OK` | AC1-AC8 pass; AC9 test-count part passes, release documentation part not yet due; no defect |

pm gates: `e4dbcc7` (runs 1-2 `RESULT: fail` on containment paths without an owner line, run 3 `pass` with
`override-gate-1.txt`, `Ran 708`), `f1c019b` (runs 1-2 `RESULT: fail` on 13 containment paths, run 3 `pass` with
`override-gate-2.txt`, `Ran 710`, frozen `OK: 15 frozen items byte-identical to e0129c1`). Decision rows:
2026-10-02 "F12 development start", "second rebase", "F12 review outcome"; 2026-09-30 "F12 spec rev 1.1 BA";
2026-10-01 "F12 spec rev 1.2 BA re-review", "F12 plan rev 1 pm answers", "F12 plan revision 2 approved".

First-pass findings in detail (`facts/fp-1b.md`): (1) the snapshot write switch `F12_WRITE_SNAPSHOTS` stays in the
committed test; (2) in `progress.md` the Task 5 start record precedes the Task 4 records (evidence hygiene only);
(3) `re` and `datetime` are unused in `anjir.py` after the move (spec §11 puts facade import pruning out of scope).
Code review round 1 findings (`facts/cr-1.md`): four facade compositions without a behavioral test
(`_handover_status`, `_team_lines`, `_team_line`, `_conversation_lines`); the two clock reads of `status_data`
not pinned; seat detection `render.py:79` not matching `:60-61`; the snapshot generation switch.

## Gates

Suite counts on `python3` 3.14.8 and `python3.12` 3.12.14. B = base count on `b611959`.

| Point | Count | Evidence |
| --- | --- | --- |
| B, base `b611959` | 706 on both interpreters | `facts/base-suite-b611959.txt`, `facts/base.txt` (fresh clone; the two extra tests over the earlier base 704 are `tests/test_atria_usage.py` from 0.20.1) |
| Task 1, B+1 | 707 | derived B+1, not measured after the rebase; measured 705 on both interpreters before the second rebase (`progress.md` Task 1 step 6) |
| Tasks 2-7, B+3 | 709 | derived B+3, not measured after the rebase; measured 707 on `python3` before the second rebase (Tasks 2-7 run `python3` only per the plan's count table) |
| Task 8 and fix F1, B+4 | 710 on both interpreters | `facts/base-suite-b611959.txt` (fresh clone at `f1c019b`: `Ran 710`, `OK` on both); `facts/gate-f1c019b92655-3.txt`; before the second rebase 708 on both (`facts/gate-e4dbcc70b6bf-3.txt`) |

Before the second rebase the same commits measured 704 / 705 / 707 / 708. The counts 707 and 709 after the rebase are
the plan's expected totals restated by the pm; the facts hold no post-rebase measurement for them (not recorded).
The 15 frozen items stayed byte-identical to `e0129c1` at both gates.

## Mutations

Manual table, `docs/process.md` §2.3(b); every row follows procedure MP. 54 rows (13 + 8 + 7 + 5 + 6 + 7 + 8; Task 3
has no mutation rows), all killed (`exit=1` on the named focused test). Source: `facts/mutations-task*.txt`; those
files record only the kill line, the restore `diff` and passing rerun are prose in `progress.md`.

| Id | Task | Failing test (focused command) | Exit | Note |
| --- | --- | --- | --- | --- |
| M1.3 | 1 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M1.1 | 1 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M1.2 | 1 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M1.4 | 1 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M1.5 | 1 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M1.6 | 1 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M1.7 | 1 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M1.8 | 1 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M1.9 | 1 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M1.10 | 1 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M1.11 | 1 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M1.12 | 1 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M1.13 | 1 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M2.1 | 2 | `test_each_map_owner_defines_and_facade_reexports` | 1 |  |
| M2.2 | 2 | `test_f12_import_direction` | 1 |  |
| M2.3 | 2 | `test_f12_import_direction` | 1 |  |
| M2.4 | 2 | `test_f12_facade_compositions_route_through_views_and_render` | 1 |  |
| M2.5 | 2 | `test_f12_facade_compositions_route_through_views_and_render` | 1 |  |
| M2.6 | 2 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M2.7 | 2 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M2.8 | 2 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M4.1 | 4 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M4.2 | 4 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M4.3 | 4 | `test_readonly_unmigrated` | 1 |  |
| M4.4 | 4 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M4.5 | 4 | `test_f12_rich_fixture_snapshots` | 1 | FC7 test_f11_offer_accept_check_integration exit=1 |
| M4.6 | 4 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M4.7 | 4 | `test_f12_facade_compositions_route_through_views_and_render` | 1 |  |
| M5.1 | 5 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M5.2 | 5 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M5.3 | 5 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M5.4 | 5 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M5.5 | 5 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M6.1 | 6 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M6.2 | 6 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M6.3 | 6 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M6.4 | 6 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M6.5 | 6 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M6.6 | 6 | `test_f12_facade_compositions_route_through_views_and_render` | 1 |  |
| M7.1 | 7 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M7.2 | 7 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M7.3 | 7 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M7.4 | 7 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M7.5 | 7 | `test_f12_facade_compositions_route_through_views_and_render` | 1 |  |
| M7.6 | 7 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M7.7 | 7 | `test_invalid_roster_shows_one_warning_and_plain_names` | 1 |  |
| M8.1 | 8 | `test_f12_data_is_json_and_render_needs_no_db` | 1 |  |
| M8.2 | 8 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M8.3 | 8 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M8.4 | 8 | `test_since_forms_and_errors` | 1 |  |
| M8.5 | 8 | `test_f12_facade_compositions_route_through_views_and_render` | 1 |  |
| M8.6 | 8 | `test_f12_rich_fixture_snapshots` | 1 |  |
| M8.7 | 8 | `test_f12_data_is_json_and_render_needs_no_db` | 1 |  |
| M8.8 | 8 | `test_f12_rich_fixture_snapshots` | 1 |  |

Dry run 1 on plan revision 1 killed 53 of 54 rows; the survivor M8.6 was fixed by a fixture change in revision 2.
Dry run 3 killed all 54. Code review round 2 ran 12 own mutations on the fix F1 tests, 12 of 12 killed
(`facts/cr-2.md`). There is no `mutations-f1.txt`; the F1 kill evidence is prose in `progress.md` and the run log
`dev-f1.md`.

## Where the plan/spec was wrong or ambiguous

- **Spec gap G1.** `tests/test_ownership.py:185-199` uses `reply_state` only as a sample name defined in `anjir.py`.
  After F12 `reply_state` is defined in `views.py`, so the test would fail. Task 2 re-points it to `status_text`, which
  stays in the facade. The pm accepted it as a test fixture change, not a spec change (decision row 2026-10-01 "F12
  plan rev 1 pm answers"); plan review 1 verified the retarget.
- **Commit 2 split (A1).** The spec's commit 2 is split into Tasks 2-8, each with a green suite (decision row
  2026-10-01).
- **Spec revisions.** Revision 1.1 was `blocking` on `doctor_data`, excluded fields over HTTP and literal counts (ba-1).
  Revision 1.2 moved `doctor_data` to FH1 and stated counts as deltas against the branch base. Revision 1.3 removed the
  four read operations (`ops_views`, the D7 field list) after the pm answer "no" to open question 1.
- **Plan revision 1.** The plan's patch spies used variable attribute names that the frozen F9 patch-target scanner
  flags (suite red from Task 6 on, assumption A8 false), mutation M8.6 was an equivalent mutant (the fixture had one
  `ok` and one `blocking` verdict), and Task 2 step 2 named the wrong red. Fixed in revision 2 (literal attribute
  names, a second in-window `ok` verdict).
- **Plan revision 2.** Review 2 found the `mktemp -d` cache location outside the worktree, mutations M4.7, M6.6, M7.5
  and M8.5 testing only the no-`execute` part, and shared expected failures. The developer used
  `mktemp -d .devrun/f12/tmp/pyc.XXXXXX` (plan ambiguity, Task 1).
- **Dry run 3 on current code.** D8 (literal `BASE`) was a review-execution error and was withdrawn; the stale facts
  (`main` line, `tests/test_foundation.py:153-167`, `scripts/traceability.py` now present, moved line numbers) are
  covered by the brief rule that the anchor text decides.
- **Ambiguities of the developer runs:** see "Plan ambiguities" (Task 1 and a relative `PYTHONPYCACHEPREFIX` in fix F1).

## Follow-ups (not F12 scope)

- FA backlog row 7 (`docs/roadmap.md`): the F12 read operations `status`, `inbox`, `log`, `standup` with their field
  filter (spec rev 1.2 D7), moved out of F12 on 2026-10-01; trigger: after F13, before the office view that reads them.
- `doctor_data` and the doctor data/text split: owner FH1 (decision rows 2026-09-30 "F12 spec rev 1.1 BA" and
  2026-10-01 "F12 spec rev 1.2 BA re-review"). F12 only re-pointed doctor's reads of `outbox.OUTBOX_TTL` and
  `views._is_default_name`. The FH1 roadmap row carries this.
- `project_id` exemption removal: F13 removes the `FACADE_RESOLVED_EXEMPTIONS` entry `project_id` for `status_text` and
  `standup_text`; FH1 does it for `doctor`. The F13 and FH1 roadmap rows carry this.
- The eleven facade compositions (`status_text`, `standup_text`, `log_text`, `inbox_text`, `_needs_attention_lines`,
  `_open_verdicts_lines`, `_unanswered_lines`, `_handover_status`, `_team_lines`, `_team_line`, `_conversation_lines`),
  `roster_text` and `whoami` text stay in the facade and go to F13.
- Unused facade imports `re` and `datetime` in `anjir.py` (first-pass finding 3, `facts/fp-1b.md`; spec §11 puts facade
  import pruning out of F12): carried to F13 and written on the F13 roadmap row.
- Left unpinned by plan decision (`facts/fp-1b.md`): the `status --inbox` dispatch combination and `roster`/`whoami` CLI
  output rely on unchanged `main` and existing tests; the standup `(project <10 chars>)` label branch is covered by
  existing `TestStandup` (plan A5).

## Baseline comparison

Baseline: `docs/research/2026-09-30-phase-durations.md` (F10, F11, F9 rows), active minutes. F12 values are derived from
the pasted report as in `docs/process.md` §2.18. "Seat-runs only" is the literal derivation; "corrected" adds the
unrecorded rows (marked "not from seat_runs") and the first-pass correction. Wall is the header Wall (979.4 min,
2026-10-02 07:40 to 23:59); with the unrecorded spec run of 2026-09-30 22:57 as start, the first-to-last span is
2942 min (22:57 on 09-30 to 22:57 on 10-02 is 48 h = 2880 min, plus 62 min to 23:59).

| Slice | Spec+BA | Plan+review+dry run | Dev (initial) | Code review: rounds / review / fix / wall | QA | Wall |
| --- | --- | --- | --- | --- | --- | --- |
| F10 | 37 | 57 | 93 | 3 / 16 / 7 / 39 | 15 | 10:48-15:37 |
| F11 | shared with F10 | 54 | 50 | 2 / 21 / 23 / 49 | 28 | 16:10-18:55 |
| F9 | 29 | 55 | 25 | 7 / 67 / 158 / 260 | 16 | 23:31-05:52 |
| F12, seat-runs only | 0.0 | 44.4 | 78.6 | 2 / 6.1 / 64.8 / 821.2 | 4.3 | 979.4 min |
| F12, corrected (rows not from seat_runs added) | 33 | 161.4 | 78.6 | 2 / 53.2 (union 50.1) / 17.7 / 821.2 | 4.3 | 979.4 min (span with unrecorded rows 2942 min) |

Arithmetic (minute union by hand from the start and end times of "Unrecorded runs", hh:mm precision):

- Spec+BA: no two unrecorded spec or BA intervals overlap: 22:57-23:08 = 11; 23:18-23:21 = 3; 23:21-23:26 = 5;
  23:27-23:33 = 6; 23:42-23:44 = 2; 00:23-00:27 = 4; 00:44-00:46 = 2. Sum = 11 + 3 + 5 + 6 + 2 + 4 + 2 = 33 min.
  Seconds from the file times give 33.2.
- Plan+review+dry run: plan author 01:27-01:47 = 20; plan review 1 (01:48-02:05) lies inside dry run 1 (01:48-02:39),
  union 01:48-02:39 = 51; plan author 02:40-02:45 = 5; plan review 2 (04:21-04:27) lies inside dry run 2
  (04:21-05:02), union 04:21-05:02 = 41. Unrecorded union = 20 + 51 + 5 + 41 = 117 min (seconds give 116.7; the plain
  sum of the six runs is 138.9 and is not used). The recorded `plan` Active min 44.4 is on 2026-10-02 and does not
  overlap. Total = 117 + 44.4 = 161.4 min.
- Dev: 78.6 = 12.0 + 13.0 + 4.7 + 7.2 + 8.6 + 8.1 + 9.8 + 15.2 (eight developer task runs, no overlap; equals the
  report). Fix F1 (17.7) counts under code review, not under Dev.
- Code review, seat-runs only: rounds = 2 (seat `code-review`, 3.1 + 3.0); review = 6.1; fix = all other rows =
  17.7 + 21.4 + 25.7 = 64.8; wall 821.2 from the report.
- Code review, corrected: the two `helper` rows are first-pass review. review = 6.1 + 21.4 + 25.7 = 53.2 (the
  first-pass run `r-2ffbc5f3f428` produced no report; without it 6.1 + 25.7 = 31.8); fix = 17.7 (`r-594d75f7a3c1`). The
  Opus run `r-c8267c61550a` (10:10-10:13, 3.1 min) lies inside `r-2ffbc5f3f428` (10:09-10:31), so the union of the review
  rows is 53.2 - 3.1 = 50.1 (the report's code-review Active min 67.8 = 70.9 - 3.1 agrees with that overlap).
- QA: 4.3 (one run, `r-4b997d4c9a59`).

Reading: dev initial (78.6) is above F11 (50) and F9 (25) and below F10 (93). Plan time with dry runs 1-2 (161.4) is
above the F10, F11 and F9 values (54-57); it holds two plan revisions, two plan reviews and three dry runs.
The code review wall (821.2) is long because of the idle gap (lesson 3); active review plus fix (corrected 53.2 +
17.7 = 70.9) is below F9 (67 + 158) and above F10 and F11. Review rounds: 2, equal to F11.

## Process lessons

1. Containment stops during development came from the user's own apps writing under `/private/tmp` (VS Code
   `user-code-zsh`, `vscode-typescript501`, the LaunchAgent log `omniroute-backup-pull.log`; owners in
   `facts/owners-task3.txt`), and during fix F1 from the peer session writing `atria-cc/docs/roadmap.md`. The pm
   baseline needed owner lines for them; none was a seat write.
2. A pm brief quoting `sed -n 's/^sha=//p'` made containment list `//p` as a path.
3. Idle 10:31-22:47 WIB: the pm ended its turn before the fp-1 notification was acted on, and the internet was down
   (first-pass run died on DNS). The `code-review` Wall of 821.2 min mostly measures this gap.
4. A relative `PYTHONPYCACHEPREFIX` breaks a suite gate (`test_release` spawns in another cwd): briefs must give an
   absolute path.
5. A new pm session's scratchpad makes containment list the earlier session's review clones named in stored briefs:
   one override file per pm session (`override-gate-1.txt`, `override-gate-2.txt`).
6. Draft PR #20 was opened before review; the user changed the rule on 2026-10-02 23:07 WIB (`docs/process.md`
   §2.15): the PR opens at the end.
7. A second rebase was needed because PR #21 (0.20.1) merged while F12 was in review: no conflict, counts restated as
   B = 706.

Retro note (first-pass finding 2, `facts/fp-1b.md`): in `progress.md` the Task 5 start record precedes the Task 4
records. Read the timestamps, not the file order, when comparing with the §2.18 data.

## Plan ambiguities

`.devrun/f12/plan-ambiguities.md`, verbatim:

# F12 plan ambiguities

## Task 1
- Plan line 409 (Step 7) and line 118 (MP step 3): the plan's mutation prefix is `PYTHONPYCACHEPREFIX=$(mktemp -d)`, which creates the cache directory under the system temp area. Ambiguity: the worktree containment rule (docs/process.md §2.6; brief "Scope and writable root") forbids writes under /tmp or /private/tmp. Resolved by the brief: `mktemp -d .devrun/f12/tmp/pyc.XXXXXX` was used for every focused mutation command, so every cache stayed under `.devrun/f12/tmp/`.
- Plan line 71: `BASE` and `B` are metavariables defined only in the Baseline section (`BASE` = `sha=` value, `B` = `tests=` value). Ambiguity: Task 1 Step 0/Step 6 write `Ran B tests` / `Ran B+1 tests` without inlining the number. Resolved by substituting the measured values: B = 704 (`.devrun/f12/facts/base.txt`), so Step 6 expected and observed `Ran 705 tests`.
- Plan line 151 (Step 0) says `HEAD` is a progress field; the working tree sits at the pm's docs commit `4250428`, not at `BASE` (`86d16d0`). Ambiguity: which commit is "HEAD" for the record and whether the task may start there. Resolved: `HEAD` is recorded literally as `4250428`; `git diff 86d16d0 HEAD` touches only `docs/decisions.md` and `docs/intent/f12.md`, and `anjir.py` is byte-identical to BASE (verified with `git diff --quiet 86d16d0 -- anjir.py`), so the "unchanged `anjir.py`" premise of Step 7 holds.
- none otherwise.

## Task 2
- Plan line 527 (Step 6b): the anchor "before the line `# ---------- CLI (spec §4) ----------`" does not survive Step 6a, which deletes that header together with `UNDELIVERED_EVENTS`/`_is_default_name`/`_resent` (the header was the section label directly above `UNDELIVERED_EVENTS`). Resolved by the other half of the same instruction: the views/render import block was inserted directly after the `from anjirlib.core.outbox import (...)` block, which is the surviving anchor and the position the plan describes.
- Plan line 523 (Step 4) and line 50 (Global Constraints): `views.py` imports `time`, `protocol` and `handover`, which are unused in Task 2. Ambiguity: an unused-import lint would flag them. Resolved as the plan states ("`time`, `protocol` and `handover` are used from Task 4 on"); no lint gate is named by the plan, and the suite is green.
- none otherwise.

## Task 3
- Plan line 565: "Copy the class ... up to, not including, `class TestProtocolExtraction(Base):`" — in the current tree the class ends at line 324 and the next class starts at line 327, with two blank lines between them, so the literal "up to, not including" range would have swallowed those two separator blanks. Resolved: copied only the class body text (lines 225-324, `class TestReplyState(Base):` through the last method) unchanged, and inserted two blank lines before it per the same step's "with two blank lines before it".
- Plan line 565: "Update the `tests/test_views.py` docstring only if it does not already name `TestReplyState` (it does)" — verified the docstring already ends `... and TestReplyState\n(moved from test_protocol.py).`, so no docstring edit was made; the plan's parenthetical was correct (not an ambiguity, recorded for completeness).

## Task 4
- Plan line 585 (Step 2, `unanswered_data`) vs line 588: the Interfaces block (line 579) writes the signature `unanswered_data(conn, conv, all_projects, proj, adapters, now)`; the Step 2 bullet is headed `unanswered_data` and describes replacing the `shown` counter, but its first clause reads "`unanswered_data`: from `_unanswered_lines`". The single signature in the Interfaces block decides; the function was created with all six parameters (`conn, conv, all_projects, proj, adapters, now`), matching the facade call in Step 4. No free choice.
- Plan line 587 (Step 2, `open_verdicts_data`): "start `items, not_migrated = [], False`" and the pending-block dict does not list `created_at`, only the block dict does. The render function's pending branch (line 605) reads only `reply_state` and `updated_at`, so no missing field; the dict was built exactly as written (`kind`, `conv_id`, `msg_id`, `sender`, `recipient`, `reply_state`, `updated_at`). No ambiguity in effect.
- Plan line 589 (Step 2, `handover_status_data`): "with one `cache = {}` per call" — the cache is created once before the loop (there is only one call per invocation), matching `handover._handover_recipient(conn, o, adapters, cache)`. The phrase rules out a cache shared across calls, which the single-call function cannot exercise anyway.
- Plan line 590 (Step 3) and line 633 (Step 4): both the render f-strings and the facade `_handover_status` body were copied verbatim from the plan code blocks; no numeric line anchor was needed, the code was fully specified.
- Plan line 635 (Step 6) and line 1059 (M4.7): M4.7's stated edit is "insert `conn.execute(\"SELECT 1\")` before the `return`" of `f. _handover_status`. After Step 4 the function ends in a single `return render.handover_section(data), render.handover_attention(data)`, so the anchor is unique; the probe was inserted on the line before it. No ambiguity.
- Plan line 1049 heading "Task 4 (FC1 unless stated)" and the M4.5 command cell "FC1 and FC7": both focused commands were run for M4.5 and both went red (`FAILED (failures=1)`); the result line records both.
- Plan lines 116-118 (MP step 1-2): the file edited is under source control and the working tree holds uncommitted Task 4 edits, so per MP the original was copied to `.devrun/f12/mut/<ID>.orig` and restored with `cp`, never `git checkout`; each restore was verified with `diff` (silent).
- none otherwise.

## Task 5
- Plan line 650 (Step 1) says set `EXECUTE_FREE` to "the Task 4 tuple plus `"_team_lines", "_team_line", "_conversation_lines"`". The Task 4 tuple in the working tree is the four names; the extended tuple is the seven names. No free choice; applied literally.
- Plan line 645 (Interfaces) and line 653 (Step 2): `member_data`'s dict is listed as `{"name", "harness", "alive", "model", "sent", "received"}`, and the Step 2 bullet for `member_data` says it comes from `_team_line` with the two `COUNT(*)` queries unchanged and "returns the dict above". `_team_line` receives the `label` string but not the session name separately beyond `s["name"]`; `member_data` takes the session row `s` and reads `s["name"]` for the dict, which is what `render.member_line` needs only via the label. Applied literally.
- Plan line 653 (Step 2, `team_data`): "Phase 1 builds `entries`, a list of `(name, nickname, position, session_or_None)`". Phase 1 in the plan text interleaves the two loops (roster seats, then other sessions), while Phase 2 is the dict comprehension. The plan calls this "two phases as today" and the ordering of `entries` (roster order first, then non-seat sessions in query order) preserves today's output; built exactly in that order.
- Plan line 1066 (M5.2): "remove `if m["nickname"] is not None` from the `seat_w` generator". Verified the anchor is unique in `render.team_lines`; the `labels` comprehension keeps its own `if m["nickname"] is not None`, which is a different line. Applied literally.
- Plan line 1067 (M5.3): "in the `last = conn.execute("SELECT MAX(created_at) ...` query (not the `ORDER BY` subquery) `MAX` to `MIN`". The `ORDER BY` subquery and the `last` query both contain `MAX(created_at)`; the anchor names the `last = conn.execute(...)` assignment, which is unique, so the mutation was applied to the `last` query only. Applied as anchored.
- Plan lines 116-118 (MP): the working tree holds uncommitted Task 5 edits, so per MP the originals were copied to `.devrun/f12/mut/M5.<n>.orig` and restored with `cp` (never `git checkout`); each restore was verified with `diff` (silent). `mktemp -d .devrun/f12/tmp/pyc.XXXXXX` was used for every focused command per the brief.
- none otherwise.

## Task 6
- Plan line 770 (Step 6) and the `## Mutations` Task 6 table: the mutation records are append-only (`` one result line each in `.devrun/f12/facts/mutations-task6.txt` ``). The file did not exist yet, so it was created with the six lines rather than appended to an existing file. No free choice in content; each line is `<ID> <failing test> exit=<n>` per MP step 6.
- Plan line 1075 (M6.1): "the **first** `bool(db._col(m, "late"))` in `views.py` (inside `log_data`, defined before `inbox_data`; the second is in `inbox_data`)". The anchor was verified by position: line 259 in `log_data` precedes line 285 in `inbox_data`; the `"late"` field of the `log_data` message dict was the one edited.
- Plan line 1079 (M6.5): "delete the `protocol.get_conv(conn, conv)` line". After Step 2 the line has a trailing comment (`# unknown conversation raises before any row is read`); the whole line (call plus comment) was deleted. The focused test still kills on the `AnjirError` assertion, as the row's parenthetical requires.
- Plan lines 116-118 (MP): the working tree holds uncommitted Task 6 edits, so per MP the originals were copied to `.devrun/f12/mut/M6.<file>.orig` and restored with `cp` (never `git checkout`); each restore was verified with `diff` (silent). `mktemp -d .devrun/f12/tmp/pyc.XXXXXX` was used for every focused command per the brief.
- none otherwise.

## Task 7
- Plan line 816 (Step 4) says `status_text` "keeps its signature and docstring". The tree's `status_text` has no docstring (verified `git show HEAD:anjir.py` around line 445: the line after the `def` is `adapters = adapters or ADAPTERS`). Resolved: kept the signature unchanged and added no docstring, since there was none to keep; an added docstring would have violated the "no change to any public surface" intent and the plan's literal wording.
- Plan line 786 (Step 2) item (6) says the undelivered query uses "`UNDELIVERED_EVENTS` as a bare module global of `views`". In `views.status_data` this is the module-level `UNDELIVERED_EVENTS` constant defined at the top of the same file, read bare (not via a facade alias), which is exactly what the plan specifies and what the import-direction rule allows.
- Plan line 786 (Step 2) item (2) says `handover_data = handover_status_data(conn, adapters, time.time())`, and item (4) says `now = time.time()`. Both are implemented in this order (line 282 then line 291), so the two clock reads of AC4 are `status_data`'s handover read first and its top-level `now` second, as today; the `time.time()` calls in `log_data`/`inbox_data` are the other two lines of the AC4 count.
- Plan line 1092 (M7.7) says the command is FC8, i.e. `test_roster.py -k test_invalid_roster_shows_one_warning_and_plain_names`; that is the focused command named in the Focused-commands list (line 135). Applied literally; the mutation killed FC8 (`FAILED (failures=1)`).
- Plan lines 116-118 (MP): the working tree holds uncommitted Task 7 edits, so per MP the originals were copied to `.devrun/f12/mut/M7.<n>.orig` and restored with `cp` (never `git checkout`); each restore was verified with `diff` (silent) and the pre-mutation hashes (`anjir.py 50fa8f8`, `views.py 95afdbb`, `render.py 0f8b88d`) were re-checked after all seven rows. `mktemp -d .devrun/f12/tmp/pyc.XXXXXX` was used for every focused command per the brief.
- none otherwise.

## Task 8
- Plan line 843 (Step 1) says set `EXECUTE_FREE` "to all eleven names (`_needs_attention_lines`, ..., `standup_text`)". The plan's list names eleven names but two of the earlier tasks' tuples already grew to ten before this step; the literal list of eleven was applied and gives `EXECUTE_FREE` = the Task 7 ten names plus `standup_text`. No free choice.
- Plan lines 930-961 (Step 6 item 6): the ownership awk `NR>1 && NF==4` expects rows with exactly four tab-separated fields, but `scripts/ownership.py` also writes a leading `#` comment line. The comment line has one field, so `NF==4` skips it; applied literally, awk exits 0 with no output.
- Plan line 934 (Step 6 item 4): the plan writes `git diff BASE -- ...` with `BASE` as a metavariable. Per plan line 71 it was substituted literally as `86d16d0`, and `L` as the number the command prints (`645`). No free choice.
- Plan line 878 (Step 2): the `standup_data` field order lists `team` first in the returned dict, while the Step 2 prose builds `members` first. The dict is built with `members` computed first (the order the copied `standup_text` body runs) and returned with the keys in the plan's listed order; both readings produce the same dict because Python dict order is insertion order and the test reads keys, not order. No ambiguity in effect.
- Plan lines 1098-1105 (M8.1, M8.6, M8.7, M8.8): the anchors name a target function and an edit, but two edits (`M8.6` swap, `M8.8` block replacement) span more than one line. Each was applied as the literal described change (M8.6 swapped both sides of the TOTALS f-string; M8.8 replaced the whole `try/except` block with `team = team_name()`), and each killed the named focused command.
- Plan lines 116-118 (MP): the working tree holds uncommitted Task 8 edits, so per MP the originals were copied to `.devrun/f12/mut/M8.<n>.orig` and restored with `cp` (never `git checkout`); each restore was verified with `diff` (silent) and each `.orig` was re-checked byte-identical to the restored file after all eight rows. `mktemp -d .devrun/f12/tmp/pyc.XXXXXX` was used for every focused command per the brief.
- none otherwise.

## Fix cr-1 round 1
- Brief rule "a fresh bytecode cache per focused command (`PYTHONPYCACHEPREFIX=$(mktemp -d .devrun/f12/tmp/pyc.XXXXXX)`)" and the plan's MP: the value is a **relative** path. Applied to a focused command (cwd = worktree root) it is correct. Applied to a **suite** gate it is not: `tests/test_release.py::TestSuccessAndOrder.test_four_record_success_stdout_and_only_four_files` spawns `sh scripts/release.sh`, whose Gate 2 runs `python3 -m unittest ... -p test_packaging.py` with `cwd` = the fixture repo under `.devrun/px2`; the inherited relative prefix then creates `.devrun/f12/tmp/pyc.*` inside that fixture, so `git status --porcelain` lists `?? .devrun/` and the test fails (`Lists differ: ['.devrun/', ...]`). The brief names the prefix only for focused commands, so G-SUITE3 and G-SUITE312 were run without it, then with an **absolute** `PYTHONPYCACHEPREFIX=$(mktemp -d "$PWD/.devrun/f12/tmp/pyc.XXXXXX")`; both then `Ran 708 tests` `OK`. No free choice: the absolute form keeps the cache under `.devrun/f12/tmp/` and outside any spawned fixture. The leaked `tmpskn36dri` fixture directory was removed.
- Findings A and B name their checks "on the rich fixture" but the brief forbids new test methods; resolved by adding the assertions/subtests inside the existing `TestViewsCharacterization.test_f12_rich_fixture_snapshots` (which already builds the fixture and the S2/S7 reports). For `_team_line` the matching standup line needs the padded label and the render width; both are embedded as literals (`"cc     Om Pusing (PM)"`, `23`) so the check is not circular through the same render call, and a wrong return in the facade `_team_line` fails.
- none otherwise.
