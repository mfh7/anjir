# PX3 retro (pm report, 2026-10-02)

Rules: docs/process.md §2.18.

## Outcome

- PX3 is the seat-run metrics slice (`docs/intent/px.md` points 4 and 9; design note `docs/intent/px3.md`): the
  new `seat_runs` table in `state.db`, `anjir seat-run` (runs a headless seat command and records it),
  `anjir metrics SLICE` (markdown report), `docs/process.md` §2.18 and `docs/templates/retro.md`.
- Branch `px3`, worktree `~/work/worktrees/anjir/px3`, base `369a06b` on master `3157995` (PR1, 0.19.0).
  Draft PR #19. Version 0.20.0 (minor: two new commands), one step above the highest local tag `v0.19.0`.
- Approved artifacts: spec `docs/specs/2026-09-30-anjir-px3-design.md` revision 1.2 (corrected in place by
  `a1ba637`); plan `docs/plans/2026-10-01-anjir-px3.md` revision 4.
- Suite: base `B` = 688 (`.devrun/px3/facts/base-suite-369a06b.txt`), 704 after Task 6 and unchanged by Tasks
  7-8 and the four fix tasks (16 new test methods; every fix proof is a subtest of an existing method). pm gate
  at `b3fe511`: `RESULT: pass`, `Ran 704 tests` (`.devrun/px3/facts/gate-b3fe511247c2-1.txt`).
- Mutation evidence: mutmut 3.8.0 on `anjirlib/core/seat_runs.py`, fix round 529 mutants, 521 killed, 8
  survivors, all justified as equivalent (`.devrun/px3/facts/mutmut-seat-runs.txt`); manual table M1-M21 for
  `seat_recorder.py` run by dry run 5.
- All reviews end `OK` and no finding is open (see "Review trail"). Not merged and not tagged at the time of
  this report; the merge waits for the user.
- This is the first retro written from `seat_runs` data. The report below covers the runs from developer Task 5
  on; everything earlier is under "Unrecorded runs".

## Seat-run data

`python3 ~/work/worktrees/anjir/px3/anjir.py metrics px3 < /dev/null`, 2026-10-02 (the worktree form is spec
R13's rule for PX3 only), verbatim:

# Seat runs: px3

Runs: 18 (open: 0). Projects: 1. First start: 2026-10-01 22:56. Last end: 2026-10-02 06:10. Wall: 433.8 min. Times: WIB.

## Per phase

| Phase | Runs | Active min | Wall min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | 3 | 3.1 | 331.3 | 2 | 0 | 1 | 0 | 0 | 0 |
| plan | 0 | 0.0 | — | 0 | 0 | 0 | 0 | 0 | 0 |
| develop | 4 | 19.5 | 24.9 | 4 | 0 | 0 | 0 | 0 | 0 |
| code-review | 10 | 92.7 | 403.7 | 10 | 0 | 0 | 0 | 0 | 0 |
| qa | 1 | 3.8 | 3.8 | 1 | 0 | 0 | 0 | 0 | 0 |
| total | 18 | 112.2 | 433.8 | 17 | 0 | 1 | 0 | 0 | 0 |

## Per seat and model

| Phase | Seat | Model | Runs | Min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | spec-author | claude-opus-5-5 | 3 | 3.1 | 2 | 0 | 1 | 0 | 0 | 0 |
| develop | developer-routine | kenari/deepseek-v4-1-flash | 4 | 19.5 | 4 | 0 | 0 | 0 | 0 | 0 |
| code-review | code-review | claude-opus-5-5 | 4 | 10.0 | 4 | 0 | 0 | 0 | 0 | 0 |
| code-review | developer-routine | kenari/deepseek-v4-1-flash | 4 | 41.0 | 4 | 0 | 0 | 0 | 0 | 0 |
| code-review | helper | kenari/glm-5-3-flash | 2 | 46.2 | 2 | 0 | 0 | 0 | 0 | 0 |
| qa | luna-maya | gpt-5.6-terra | 1 | 3.8 | 1 | 0 | 0 | 0 | 0 | 0 |

## Runs

| Id | Phase | Seat | Model | Start | End | Min | Exit | Verdict | Verdict line |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| r-24dea7962ab0 | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-01 22:56 | 2026-10-01 23:01 | 4.7 | 0 | ok | OK |
| r-9461b8562bd9 | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-01 23:03 | 2026-10-01 23:07 | 4.6 | 0 | ok | OK |
| r-44a071edc88f | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-01 23:09 | 2026-10-01 23:15 | 6.0 | 0 | ok | OK |
| r-d301663ac89a | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-01 23:17 | 2026-10-01 23:21 | 4.3 | 0 | ok | OK |
| r-3618c6f2eefb | code-review | code-review | claude-opus-5-5 | 2026-10-01 23:26 | 2026-10-01 23:31 | 4.5 | 0 | ok | OK |
| r-6b9ebd5217b1 | code-review | helper | kenari/glm-5-3-flash | 2026-10-01 23:26 | 2026-10-01 23:45 | 18.3 | 0 | ok | OK |
| r-5682302f2c66 | spec | spec-author | claude-opus-5-5 | 2026-10-01 23:47 | 2026-10-01 23:48 | 1.5 | 0 | blocked | blocked: `python3 scripts/traceability.py docs/specs/2026-09-30-anjir-px3-design |
| r-c896101cd05c | code-review | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-01 23:47 | 2026-10-01 23:58 | 10.9 | 0 | ok | OK |
| r-ccdda9f9be90 | qa | luna-maya | gpt-5.6-terra | 2026-10-02 00:04 | 2026-10-02 00:08 | 3.8 | 0 | ok | OK |
| r-7711b4f3342c | code-review | helper | kenari/glm-5-3-flash | 2026-10-02 00:04 | 2026-10-02 00:32 | 27.9 | 0 | ok | OK |
| r-0d168dfa3b86 | code-review | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-02 04:06 | 2026-10-02 04:31 | 25.3 | 0 | ok | OK |
| r-2a0f55c12c12 | code-review | code-review | claude-opus-5-5 | 2026-10-02 05:12 | 2026-10-02 05:15 | 3.3 | 0 | ok | OK |
| r-df5a5bb38e48 | spec | spec-author | claude-opus-5-5 | 2026-10-02 05:16 | 2026-10-02 05:17 | 1.1 | 0 | ok | OK |
| r-9e756b28d62f | code-review | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-02 05:16 | 2026-10-02 05:20 | 4.0 | 0 | ok | OK |
| r-cd983d60e7eb | spec | spec-author | claude-opus-5-5 | 2026-10-02 05:18 | 2026-10-02 05:18 | 0.5 | 0 | ok | OK |
| r-e9141e6533c1 | code-review | code-review | claude-opus-5-5 | 2026-10-02 06:04 | 2026-10-02 06:05 | 1.5 | 0 | ok | OK |
| r-0e439acb2657 | code-review | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-02 06:06 | 2026-10-02 06:06 | 0.7 | 0 | ok | OK |
| r-efe413aa4bb4 | code-review | code-review | claude-opus-5-5 | 2026-10-02 06:09 | 2026-10-02 06:10 | 0.7 | 0 | ok | OK |

The report has at least one `develop`, one `code-review` and one `qa` run (AC9).

Reading notes, with the corrections of the next section applied (the pasted report is not changed):

- Code-review rounds: 4 (seat `code-review`, Opus), 10.0 min. Independent first pass: 2 runs (GLM 5.3 Flash),
  46.2 min. Fix: 4 developer runs (F1-F4), 41.0 min.
- The `spec` phase Wall of 331.3 min is the distance between three short amendment runs (23:47, 05:16, 05:18),
  not spec work; the spec itself was written before the recorder existed.
- The `code-review` Wall of 403.7 min holds a gap with no run between 00:32 and 04:06 WIB. The record does not
  say why; no seat was running.
- `Projects: 1`: the runs started for review and QA clones did not add a second project id.

## Unrecorded runs

Runs started without the recorder. Tasks 1-4 built the recorder, so dry run 5 and those four developer runs
could not use it; the spec, BA, plan, plan review and dry runs 1-4 ran before development. Times are WIB.
Source for start and end is the creation and modification time of the run log under `.devrun/px3/` unless the
row says otherwise.

| Seat | Model | Phase | Start | End | Source | Reason |
| --- | --- | --- | --- | --- | --- | --- |
| spec-author | claude-opus-5-5 | spec | 2026-09-30 22:57 | 2026-09-30 23:05 | `spec-1.md` | before the recorder |
| ba (Fabian, interactive) | claude-fable-5-1 | spec | about 2026-09-30 23:09 | 2026-09-30 23:27 | start: spec commit `6634478`; end: `facts/ba-1.md`; start uncertain | interactive seat, before the recorder |
| spec-author | claude-opus-5-5 | spec | 2026-09-30 23:27 | 2026-09-30 23:32 | `spec-r2.md` | before the recorder |
| ba (Fabian, interactive) | claude-fable-5-1 | spec | about 2026-09-30 23:41 | 2026-10-01 00:23 | start: spec commit `b556f00`; end: `facts/ba-2.md`; start uncertain | interactive seat, before the recorder |
| plan-author | claude-sonnet-5-5 | plan | 2026-10-01 00:23 | 2026-10-01 00:33 | `plan-1.md` | before the recorder |
| plan review | claude-opus-5-5 | plan | 2026-10-01 00:44 | 2026-10-01 00:53 | `pr-1.md` | before the recorder |
| dry-run | kenari/deepseek-v4-1-flash | plan | 2026-10-01 00:44 | 2026-10-01 01:10 | `dry-1.md` | before the recorder |
| plan-author | claude-sonnet-5-5 | plan | 2026-10-01 01:27 | 2026-10-01 01:32 | `plan-2.md` | before the recorder |
| plan review | claude-opus-5-5 | plan | 2026-10-01 01:48 | 2026-10-01 01:55 | `pr-2.md` | before the recorder |
| dry-run | kenari/deepseek-v4-1-flash | plan | 2026-10-01 01:48 | 2026-10-01 02:18 | `dry-2.md` | before the recorder |
| plan-author | claude-sonnet-5-5 | plan | 2026-10-01 02:40 | 2026-10-01 02:45 | `plan-3.md` | before the recorder |
| plan review | claude-opus-5-5 | plan | 2026-10-01 04:21 | 2026-10-01 04:26 | `pr-3.md` | before the recorder |
| dry-run | kenari/deepseek-v4-1-flash | plan | 2026-10-01 04:21 | 2026-10-01 04:54 | `dry-3.md` | before the recorder |
| plan-author | claude-sonnet-5-5 | plan | 2026-10-01 05:03 | 2026-10-01 05:04 | `plan-4.md` | before the recorder |
| plan review | claude-opus-5-5 | plan | 2026-10-01 05:45 | 2026-10-01 05:47 | `pr-4.md` | before the recorder |
| dry-run | kenari/deepseek-v4-1-flash | plan | 2026-10-01 05:45 | 2026-10-01 06:14 | `dry-4.md` | before the recorder |
| dry-run | kenari/deepseek-v4-1-flash | plan | 2026-10-01 21:57 | 2026-10-01 22:31 | `dry-5.md` | §2.3(d) dry run before Task 1; the recorder did not exist |
| developer-routine | kenari/deepseek-v4-1-flash | develop | 2026-10-01 22:33 | 2026-10-01 22:37 | `dev-1.md` | Task 1; the recorder did not exist |
| developer-routine | kenari/deepseek-v4-1-flash | develop | 2026-10-01 22:39 | 2026-10-01 22:43 | `dev-2.md` | Task 2; the recorder did not exist |
| developer-routine | kenari/deepseek-v4-1-flash | develop | 2026-10-01 22:44 | 2026-10-01 22:48 | `dev-3.md` | Task 3; the recorder did not exist |
| developer-routine | kenari/deepseek-v4-1-flash | develop | 2026-10-01 22:50 | 2026-10-01 22:54 | `dev-4.md` | Task 4; the recorder did not exist |

Corrections to recorded runs (rows are never edited):

| Id | Recorded | Corrected | Reason |
| --- | --- | --- | --- |
| `r-5682302f2c66` | verdict `blocked` | verdict `ok` | The spec author's headless session could not get approval for `python3 scripts/traceability.py ...` and ended with a `blocked:` line. The pm ran the command itself: `OK` (`.devrun/px3/facts/traceability-spec-1.2.txt`). The spec work was complete. |
| `r-6b9ebd5217b1`, `r-7711b4f3342c` | seat `helper` | independent first pass (§2.15), counted as review, not as fix | The roster has no first-pass seat key, so the runs carry `helper`. Under the §2.18 derivation "all other rows in phase `code-review`" they would count as fix time. |

## Commits

`3157995..b3fe511` plus pm record commits; `git log --format='%h %ad %s'`, WIB.

Spec, plan and pm records before development:

- `c4855a2` 09-30 22:49 design note; `6634478` 23:09 spec revision 1; `2b69328` 23:26 pm answers to BA review;
  `b556f00` 23:41 spec revision 1.1; `4a711ac` 10-01 00:22 pm answers to BA re-review.
- `d93fa1c` 00:43 plan revision 1; `e020d19` 01:21 pm plan rules; `bbb2e8e` 01:48 plan revision 2; `c62bfd9`
  02:39 pm decision rows; `11d7a6c` 04:21 plan revision 3; `7831ccc` 05:45 plan revision 4; `13ae95e` 06:38
  plan approval.
- `8459ab2` 11:17 and `4e832a2` 12:22 routing after the kenari price check; `369a06b` 21:55 two duplicated
  decision rows dropped after the rebase (the base); `e5aee4c` 22:33 development start and dry run 5.

Delivery (developer seat, committed by the pm):

- `f40125b` 22:39 Task 1 `seat_runs` table (suite 689)
- `7bf26bb` 22:44 Task 2 validation and verdict (693)
- `ed5f14b` 22:50 Task 3 report (697)
- `c811de5` 22:56 Task 4 recorder and `seat-run` command (702)
- `f7f1684` 23:03 Task 5 signal forwarding (703)
- `87dfdc3` 23:09 Task 6 `anjir metrics` (704)
- `3a89050` 23:17 Task 7 mutmut kill assertions K1-K3 (704)
- `58f3881` 23:23 Task 8 process §2.18 and retro template (704)

Review fixes and records:

- `d5326fd` 23:49 spec revision 1.2 and decision row for code review round 1
- `9595aee` 10-02 00:00 fix F1, code review round 1 findings A-F
- `5ce052e` 05:10 fix F2, closed-stdout subtest uses a child that exits 3
- `a1ba637` 05:18 spec 1.2 corrections and decision row for round 2
- `fe6e2f5` 06:02 fix F3, log-removal subtest and failed-finish child exits 3
- `b3fe511` 06:07 fix F4, process test docstring names the R11 exception
- `368e08b` 06:11 decision row for code review rounds 3 and 4
- this commit: retro, CHANGELOG, roadmap row and release 0.20.0

## Review trail

Records under `.devrun/px3/` and `.devrun/px3/facts/`; decision rows in `docs/decisions.md` dated 2026-09-30 to
2026-10-02. For every artifact the reviewer's model differs from the author's.

| Artifact | Review | Seat and model | Verdict | Findings and closure |
| --- | --- | --- | --- | --- |
| Spec rev 1 | `facts/ba-1.md` | BA, claude-fable-5-1 | `blocking` | 3 blocking, 14 non-blocking; all applied in revision 1.1 |
| Spec rev 1.1 | `facts/ba-2.md` | BA, claude-fable-5-1 | `OK` | all 17 resolved; N4 answered by the pm (decision row) |
| Plan rev 1 | `pr-1.md`, `dry-1.md` | plan review Opus; dry run DeepSeek | both `blocking` | process text differed from spec R9; import anchor mismatch; suite red between the CHANGELOG task and the release step; fixed in revision 2 |
| Plan rev 2 | `pr-2.md`, `dry-2.md` | same | review `OK`; dry run `blocking` | review: 2 major, 2 minor (final commit not gated); dry run: the mutmut survivor rerun command kept leading whitespace; fixed in revision 3 |
| Plan rev 3 | `pr-3.md`, `dry-3.md` | same | review `OK`; dry run `blocking` | review: 2 minor; dry run: S15 stderr capture caught unrelated GC warnings on `python3` 3.14.7; fixed in revision 4 |
| Plan rev 4 | `pr-4.md`, `dry-4.md` | same | both `OK` | 1 minor; plan approved |
| Plan rev 4 on current code | `dry-5.md` | dry run DeepSeek | `OK` | 5 stale descriptive facts, rated non-blocking; corrected values went into the briefs |
| Code at `58f3881` | `facts/fp-1.md` | first pass, GLM 5.3 Flash | `OK` | 3 minor; fixed by F1 |
| Code at `58f3881` | `facts/cr-1.md` | code review, Opus | `OK` | 1 major, 5 minor; fixed by F1 `9595aee` and spec 1.2 |
| Code at `9595aee` | `facts/fp-2.md` | first pass, GLM 5.3 Flash | `OK` | 1 minor; fixed by F2 `5ce052e` |
| Behavior at `9595aee` | `facts/qa-1.md` | QA, gpt-5.6-terra | `OK` | AC1-AC8 and AC11 pass; AC9 and AC10 not yet due; no defect |
| Code at `5ce052e` | `facts/cr-2.md` | code review, Opus | `OK` | 4 minor and 1 note; spec corrections `a1ba637`, fix F3 `fe6e2f5` |
| Code at `fe6e2f5` | `facts/cr-3.md` | code review, Opus | `OK` | 1 minor (docstring); fix F4 `b3fe511` |
| Code at `b3fe511` | `facts/cr-4.md` | code review, Opus | `OK` | none |

QA was not rerun after `9595aee`: the later commits change tests and a docstring only (§2.5 first row).
pm gates: `58f3881` (runs 1 and 2 `RESULT: fail` on containment paths without an owner line, run 3 `pass`
with `override-gate-1.txt`, 12 brief-token paths), `9595aee`, `5ce052e`, `fe6e2f5`, `b3fe511`: `RESULT: pass`,
`Ran 704 tests` (`facts/gate-*.txt`; `override-gate-2.txt` from `5ce052e` on).

## Baseline comparison

None for PX3: §2.18 compares F12 and F13 with the F10, F11 and F9 rows of
`docs/research/2026-09-30-phase-durations.md`. PX3's own figures above are the first recorded values.

## Process lessons

1. A brief token stopped the chain falsely. The developer briefs named `~/.anjir` as a place never to touch;
   containment then listed that path, and the pm's run script stopped until it had an owner line in the
   override file.
   Briefs should name forbidden places without giving a path that containment scans for, or the override
   template should carry the standing tokens.
2. A text search for the word "blocked" in a run log stopped the chain on a run whose verdict was `OK`. The pm
   reads the verdict from the recorder's end line (`verdict=`), never from a search of the log tail.
3. A headless seat that needs an approval records `blocked` although its work is done (`r-5682302f2c66`). The
   pm runs traceability and similar checks itself; seat briefs should not ask a headless seat to run a command
   it cannot get approved.
4. The roster has no first-pass seat key, so both first-pass runs carry `helper` and need a correction row in
   every retro. A `first-pass` seat key removes the correction; the §2.18 derivation of fix time then holds
   as written.
5. The dry-run seat wrote two files outside its copy (`/private/tmp/nonexistent_dir_xyz`, `/private/tmp/xx.log`).
   Containment found them; the user approved the removal. The dry-run brief should give a scratch directory
   for probe paths.
6. Fix F3's developer run reverted its own temporary mutation with `git checkout --`. It restored its own
   edit only, and `git diff -- anjirlib` was empty after it, but the developer brief should name the restore
   method (edit back, then verify with `git diff`) so that no seat uses a command that can drop other work.
7. `codex exec` and `opencode` leave Node.js compile cache files in `/private/tmp/node-compile-cache`.
   Containment lists them on every gate after a QA or first-pass run; they are runtime writes, not seat
   writes, and have owner lines in `override-gate-2.txt`.
8. Phase Wall is misleading when a phase has few short runs far apart (`spec`: 3.1 active min, 331.3 wall
   min). For comparisons the pm reads Active min; Wall is useful for the whole slice only.
9. The recorder can only measure what runs through it. For PX3, 21 runs are unrecorded against 18 recorded;
   from F12 on, every headless run from the spec author onward goes through `anjir seat-run`.

## Plan ambiguities

`.devrun/px3/plan-ambiguities.md`, verbatim:

## Task 1
- none
## Task 2
- none
## Task 3
- none
## Task 4
- none
## Task 5
- none
## Task 6
- none
## Task 7
- Plan line 1196: expects first full run `514 killed, 11 survived` and a second clean run `12 survived`, with four killable gaps (`_8`, `_42`, `_67`, `_68`). Observed: first run 525 mutants, 514 killed, 11 survived; `x_report_data__mutmut_42` was already killed by the unmutated tests (mutmut show: `_42: killed`), so only three of the four names survived before K1-K3. Resolved: the plan says "judge every name that appears"; K1-K3 were still added as written, and after the rerun all four are killed (8 equivalent survivors remain). No text changed.
## Task 8
- none
## Fix fp-2 round 2
- Fix F1 (cr-1 round 1) delivered the S9 closed-standard-output subtest with a child exiting 0 and asserted recorder rc 0 / row (0, "ok", "OK"); spec revision 1.2 S9 says a child that exits 3 still runs, the recorder exits 3 and the row is finished with exit 3 (fp-2 round 2 finding 1). Corrected by this task: the subtest's child now exits 3 and asserts recorder rc 3 and row (`exit_code` 3, verdict `error`, line `OK`).
- Ambiguity of this task: none (the task text and spec 1.2 S9 agree; the verdict for status 3 follows R4, and the recorder derives `error`).

## Fix cr-2 round 2
- Fix F3 (cr-2 round 2 finding 2, a failed `os.remove` guard without a failing test): one in-process subtest added to `test_s12_input_errors` that calls `anjirlib.core.seat_recorder.run_seat` directly with `mock.patch("anjirlib.core.seat_recorder.os.remove", side_effect=OSError("denied"))`, `ANJIR_DB` pointed at the temporary directory, and `io.StringIO` stdout/stderr; asserts rc 2 and `database:` in stderr. Also the failed-finish subtest of `test_s09` now exits 3 and asserts rc 3 with `not finished in database` on stderr. Both are existing subtests: no new test method, no product change.
- Ambiguity of this task: none. The task says `unittest.mock.patch`; the file uses `from unittest import mock`, so `mock.patch` is that same function. The environment is restored by the `mock.patch.dict` context manager, and `git diff -- anjirlib` is empty after the proofs.

## Fix cr-3 round 3
- none

## Fix cr-1 round 1
- Fix E(1) (plan brief): the brief's example for R3 step 7 is "the child makes the database unusable before it ends (for example it overwrites the database file named by `ANJIR_DB` with non-database bytes)". Probed: overwriting the ANJIR_DB file with non-database bytes does NOT make `finish` fail here, because the recorder holds the row in its open WAL connection and the UPDATE goes to the WAL (also verified: overwrite+delete `-wal`, chmod the dir read-only, replace `-wal` with a directory -- all leave `finish` succeeding, rc 0, empty stderr). Resolved under the brief's "for example" latitude: the child drops the `seat_runs` table through sqlite3, which makes the database unusable for `finish` (UPDATE fails with "no such table: seat_runs"); stderr holds "not finished in database" and the return code is the child's status. No product change.
