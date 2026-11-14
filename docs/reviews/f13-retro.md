# F13 retro (pm report, 2026-10-03)

Rules: docs/process.md §2.18.

## Outcome

- F13 is the CLI move: argument parsing, dispatch and the text commands out of `anjir.py` into
  `anjirlib/cli/main.py`. `anjir.py` keeps the facade, the `doctor` group and two bound callbacks
  (`cli_main._bind_entry_file`, `cli_main._bind_doctor`); `handover_offer` now requires `file` (the operation
  schema already did). No command, argument, default, choice, help text, stdout, stderr or exit code changes.
  Approved spec `docs/specs/2026-09-30-anjir-f13-design.md` (revision 1.3), plan
  `docs/plans/2026-10-01-anjir-f13.md` (revision 1.3).
- Branch `f13`, worktree `~/work/worktrees/anjir/f13`. Base `ef3397c` (master, 0.20.2). Version 0.20.3 (patch).
- Start 2026-10-03 08:20 WIB (user start signal, `docs/intent/f13.md`). Development 2026-10-03 12:45-14:20 WIB;
  QA round 1 `OK` 2026-10-03 15:32 WIB. Release commit 2026-10-03 15:35 WIB.
- Range `ef3397c..622cad7` plus this docs commit; the branch also carries the earlier docs commits (spec, plan,
  amendments) up to `8ba6f5c`. PR #22 (`mfh7/anjir`), opened ready for
  review after this commit.
- Suite: C = 710 at the base, 712 (C + 2) after Task 5, unchanged by fix F1, fix F2 and the release, on
  `python3` 3.14.8 and `python3.12`. pm gates in a fresh clone, all `RESULT: pass`, `Ran 712`
  (`gate-c6b887bc01e7-1.txt`, `gate-8c2c32227682-1.txt`, `gate-83e49c4219c6-2.txt`).
- Facade `anjir.py` 995 lines at the base, 296 after F13; `anjirlib/cli/main.py` 758 lines.
- Mutations: 19 manual rows (M1-M19, M2 and M8 split in two), all fail as stated; fix proofs F1-A1..A4, F1-B1,
  F2-1..F2-5 all red then green; QA reproduced M7. mutmut on `anjirlib/api/ops_handover.py`: 55 checked, 48
  killed, 7 survived.
- All reviews end `OK`; no code finding is open (see "Review trail"). Not merged and not tagged at the time of
  this report; the merge waits for the user.
- Third recorded-data retro (PX3 was the first, F12 the second). The recorder covers the run from the spec
  amendment on; the first spec, BA, plan, plan review and dry run 1 are under "Unrecorded runs".

## Seat-run data

`anjir metrics f13` output (`.devrun/f13/facts/seat-runs.md`), verbatim:

# Seat runs: f13

Runs: 30 (open: 0). Projects: 1. First start: 2026-10-03 08:28. Last end: 2026-10-03 15:32. Wall: 424.7 min. Times: WIB.

## Per phase

| Phase | Runs | Active min | Wall min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | 3 | 54.4 | 116.0 | 2 | 1 | 0 | 0 | 0 | 0 |
| plan | 13 | 206.0 | 254.5 | 7 | 2 | 2 | 0 | 2 | 0 |
| develop | 6 | 82.6 | 94.6 | 6 | 0 | 0 | 0 | 0 | 0 |
| code-review | 7 | 22.2 | 34.9 | 6 | 0 | 1 | 0 | 0 | 0 |
| qa | 1 | 47.9 | 47.9 | 1 | 0 | 0 | 0 | 0 | 0 |
| total | 30 | 390.2 | 424.7 | 22 | 3 | 3 | 0 | 2 | 0 |

## Per seat and model

| Phase | Seat | Model | Runs | Min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | fabian | kenari/glm-5-3-flash | 2 | 52.7 | 1 | 1 | 0 | 0 | 0 | 0 |
| spec | spec-author | gpt-5.6-terra | 1 | 1.6 | 1 | 0 | 0 | 0 | 0 | 0 |
| plan | plan-author | gpt-5.6-terra | 6 | 21.9 | 4 | 0 | 2 | 0 | 0 | 0 |
| plan | plan-review | kenari/deepseek-v4-1-flash | 2 | 96.5 | 1 | 0 | 0 | 0 | 1 | 0 |
| plan | plan-review | kenari/glm-5-3-flash | 3 | 131.2 | 1 | 1 | 0 | 0 | 1 | 0 |
| plan | plan-review | kenari/gpt-6-luna | 2 | 0.9 | 1 | 1 | 0 | 0 | 0 | 0 |
| develop | developer-routine | kenari/deepseek-v4-1-flash | 6 | 82.6 | 6 | 0 | 0 | 0 | 0 | 0 |
| code-review | code-review | claude-opus-5-5 | 3 | 9.7 | 3 | 0 | 0 | 0 | 0 | 0 |
| code-review | developer-routine | gpt-5.6-terra | 2 | 9.8 | 1 | 0 | 1 | 0 | 0 | 0 |
| code-review | developer-routine | kenari/deepseek-v4-1-flash | 1 | 0.2 | 1 | 0 | 0 | 0 | 0 | 0 |
| code-review | helper | kenari/gpt-6-luna | 1 | 2.4 | 1 | 0 | 0 | 0 | 0 | 0 |
| qa | luna-maya | kenari/glm-5-3-flash | 1 | 47.9 | 1 | 0 | 0 | 0 | 0 | 0 |

## Runs

| Id | Phase | Seat | Model | Start | End | Min | Exit | Verdict | Verdict line |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| r-9af3b66f2774 | spec | spec-author | gpt-5.6-terra | 2026-10-03 08:28 | 2026-10-03 08:29 | 1.6 | 0 | ok | OK |
| r-1458cb39243e | plan | plan-author | gpt-5.6-terra | 2026-10-03 08:29 | 2026-10-03 08:34 | 4.3 | 0 | ok | OK |
| r-07edd7d6c34a | plan | plan-author | gpt-5.6-terra | 2026-10-03 08:34 | 2026-10-03 08:38 | 3.8 | 0 | ok | OK |
| r-531e8fba0c9d | spec | fabian | kenari/glm-5-3-flash | 2026-10-03 08:40 | 2026-10-03 09:20 | 39.9 | 0 | blocking | blocking: plan Task 5 Step 8 (docs/plans/2026-10-01-anjir-f13.md:636) runs test_ |
| r-b9fb00d74a13 | plan | plan-review | kenari/glm-5-3-flash | 2026-10-03 09:20 | 2026-10-03 10:07 | 47.8 | 0 | blocking | blocking: Task 5 Step 8 runs test_refresh.py before the facade step restores `an |
| r-f8cbd461458e | plan | plan-author | gpt-5.6-terra | 2026-10-03 10:08 | 2026-10-03 10:09 | 1.3 | 0 | blocked | blocked: instruksi Task 5 Step 8 saling bertentangan tentang lokasi `test_refres |
| r-c569396b1789 | plan | plan-author | gpt-5.6-terra | 2026-10-03 10:09 | 2026-10-03 10:10 | 1.1 | 0 | ok | OK |
| r-efed15d58e3f | plan | plan-review | kenari/glm-5-3-flash | 2026-10-03 10:11 | 2026-10-03 10:23 | 12.5 | 0 | ok | OK |
| r-05af7ecc4709 | spec | fabian | kenari/glm-5-3-flash | 2026-10-03 10:11 | 2026-10-03 10:24 | 12.8 | 0 | ok | OK |
| r-e24e985cb54c | plan | plan-review | kenari/deepseek-v4-1-flash | 2026-10-03 10:24 | 2026-10-03 11:20 | 55.7 | 1 | error | blocking: task 6 yields no mutation evidence (mutmut runner fails: "Unable to fo |
| r-52f282f8f379 | plan | plan-author | gpt-5.6-terra | 2026-10-03 11:21 | 2026-10-03 11:29 | 8.3 | 0 | blocked | blocked: `python3 scripts/traceability.py docs/specs/2026-09-30-anjir-f13-design |
| r-cadbe7c546e4 | plan | plan-review | kenari/glm-5-3-flash | 2026-10-03 11:31 | 2026-10-03 12:42 | 70.9 | 130 | error | OK |
| r-86c0867dfd26 | plan | plan-review | kenari/deepseek-v4-1-flash | 2026-10-03 11:31 | 2026-10-03 12:12 | 40.8 | 0 | ok | OK |
| r-efe7645f0a7b | plan | plan-author | gpt-5.6-terra | 2026-10-03 12:38 | 2026-10-03 12:41 | 3.0 | 0 | ok | OK |
| r-c3d34d6f11d6 | plan | plan-review | kenari/gpt-6-luna | 2026-10-03 12:41 | 2026-10-03 12:42 | 0.6 | 0 | blocking | blocking: M19’s focused failure expectation does not match the asserted refresh- |
| r-e9a1bcb2996e | plan | plan-review | kenari/gpt-6-luna | 2026-10-03 12:44 | 2026-10-03 12:44 | 0.2 | 0 | ok | OK |
| r-9f1f590450ea | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-03 12:45 | 2026-10-03 12:52 | 7.0 | 0 | ok | OK |
| r-7839d63be0df | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-03 12:55 | 2026-10-03 13:08 | 13.0 | 0 | ok | OK |
| r-3ace1897c898 | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-03 13:10 | 2026-10-03 13:19 | 8.6 | 0 | ok | OK |
| r-b71723f86ec5 | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-03 13:21 | 2026-10-03 13:35 | 13.7 | 0 | ok | OK |
| r-25c51753e785 | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-03 13:37 | 2026-10-03 14:08 | 31.5 | 0 | ok | OK |
| r-ce7e23c0f268 | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-03 14:11 | 2026-10-03 14:20 | 8.8 | 0 | ok | OK |
| r-29f178631cb4 | code-review | helper | kenari/gpt-6-luna | 2026-10-03 14:23 | 2026-10-03 14:25 | 2.4 | 0 | ok | OK |
| r-d7b0bf191716 | code-review | code-review | claude-opus-5-5 | 2026-10-03 14:25 | 2026-10-03 14:30 | 5.0 | 0 | ok | OK |
| r-109977449e70 | code-review | developer-routine | gpt-5.6-terra | 2026-10-03 14:31 | 2026-10-03 14:36 | 4.2 | 0 | blocked | blocked: focused `test_api.py` tidak dapat bind TCP localhost di sandbox ini; su |
| r-bcb89651b7c6 | code-review | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-03 14:38 | 2026-10-03 14:38 | 0.2 | 0 | ok | OK: F1b applied (one blank line inserted before `def _hook_commands`, two blank  |
| r-06316e07eb8b | code-review | code-review | claude-opus-5-5 | 2026-10-03 14:44 | 2026-10-03 14:48 | 3.2 | 0 | ok | OK |
| r-3b1f8ca8ced7 | qa | luna-maya | kenari/glm-5-3-flash | 2026-10-03 14:44 | 2026-10-03 15:32 | 47.9 | 0 | ok | OK |
| r-9b80a8ad5d28 | code-review | developer-routine | gpt-5.6-terra | 2026-10-03 14:48 | 2026-10-03 14:54 | 5.6 | 0 | ok | OK |
| r-cef556f1c5a6 | code-review | code-review | claude-opus-5-5 | 2026-10-03 14:56 | 2026-10-03 14:58 | 1.5 | 0 | ok | OK |

Reading notes:

- The `spec` phase holds the spec amendment only (the spec-author run `r-9af3b66f2774`, 1.6 min, and the two BA
  rounds on the amendment, `r-531e8fba0c9d` `blocking` and `r-05af7ecc4709` `OK`). The first spec, BA, plan, plan
  review and dry run 1 are unrecorded.
- The `plan` phase holds the plan amendments, the targeted plan reviews, the two dry runs and the author runs; it
  is where the two `error` rows and two `blocked` rows sit (see "Unrecorded runs" corrections).
- The `code-review` Wall of 34.9 min is short; there is no idle gap of the kind F12 had.
- Seat `helper` (`r-29f178631cb4`) is the independent first pass, not a fix run. The fix runs are
  `r-109977449e70` (F1, `blocked`), `r-bcb89651b7c6` (F1b, DeepSeek, one blank-line fix) and `r-9b80a8ad5d28`
  (F2).
- `Projects: 1`.

## Unrecorded runs

Runs started without the recorder, and one recorded row the report does not hold. The spec author, BA rounds,
plan author, plan review and dry run 1 ran 2026-09-30 to 2026-10-01, before the recorder existed. Times are WIB.
Source for start and end is the creation time (start) and the last modification time (end) of the run log in
`.devrun/f13/`, read with `stat`; "not recorded" means the F13 files do not state it. All rows are "not from
seat_runs".

| Seat | Model | Phase | Start | End | Source | Reason |
| --- | --- | --- | --- | --- | --- | --- |
| spec-author (rev 1) | claude-opus-5-5 | spec | 2026-09-30 22:57 | 2026-09-30 23:08 | `spec-1.md`; model: commit `28c94c5` message and the spec header | before the recorder |
| spec-author (rev 1.1) | claude-opus-5-5 | spec | 2026-10-01 01:27 | 2026-10-01 01:34 | `spec-r2.md`; model: commit `4e72a32` message | before the recorder |
| ba (Fabian) round 1 | Fable (id not recorded) | spec | 2026-10-01 01:48 | 2026-10-01 01:55 | `ba-1.md` (header names Fabian; reads revision 1.1) | before the recorder |
| spec-author (rev 1.2) | not recorded | spec | 2026-10-01 02:40 | 2026-10-01 02:43 | `spec-r3.md` (header says revision 1.2); commit `6c61f22` message "headless author" | before the recorder |
| ba (Fabian) round 2 | Fable (id not recorded) | spec | 2026-10-01 04:21 | 2026-10-01 04:23 | `ba-2.md` (header names Fabian; reads revision 1.2) | before the recorder |
| plan-author (rev 1) | Sonnet (id not recorded) | plan | 2026-10-01 05:03 | 2026-10-01 05:25 | `plan-1.md`; model: commit `8763767` message and decision row "F13 plan revision 1 approved" | before the recorder |
| plan review | Opus (id not recorded) | plan | 2026-10-01 05:45 | 2026-10-01 06:01 | `pr-1.md`; model: decision row "F13 plan revision 1 approved" | before the recorder |
| dry-run 1 | kenari/deepseek-v4-1-flash | plan | 2026-10-01 05:45 | 2026-10-01 06:23 | `dry-1.md` (log header line) | before the recorder |

Notes on the rows: the plan review and dry run 1 started in the same minute. The spec revision 1.2 commit
(`6c61f22`) is signed "headless author"; its model is not stated in the F13 files. The plan-author's model is
stated only as "claude-sonnet-5-5" in the commit message; the exact id is not recorded. The BA model is stated
only as "Fabian" in the review header; the exact id is not recorded.

Corrections to recorded runs (rows are never edited):

| Id | Recorded | Corrected | Reason |
| --- | --- | --- | --- |
| `r-e24e985cb54c` (dry run 2) | exit 1, verdict `error` | the report is complete and its last line is `blocking` on D1-D8; the exit 1 and `error` come from an opencode 401 after the report (`docs/decisions.md` 2026-10-03 "F13 dry run 2") | The run's defect list is the plan revision 1.2 input. |
| `r-cadbe7c546e4` (plan review of rev 1.2) | exit 130, verdict `error` | the log holds an `OK` line (the recorder's last-verdict column shows it) but ends with `Error: Transport: The socket connection was closed unexpectedly`; whether the report was complete is not established; the run died after 70.9 min | Not rerun; revision 1.2 was superseded by revision 1.3. |
| `r-109977449e70` (fix F1) | verdict `blocked` | no change as a verdict; the fix itself is complete, the `blocked` is the Codex sandbox's inability to bind TCP for `test_api.py`, and the pm ran the suite | Fix F1 landed in `8c2c322`. |
| `r-f8cbd461458e` (plan author) | verdict `blocked` | no change; the run reported contradictory Task 5 Step 8 wording and stopped | The same seat fixed it in `r-c569396b1789`. |
| `r-29f178631cb4` | seat `helper` | independent first pass (§2.15), counted as review, not as fix | The roster has no first-pass seat key, so the run carries `helper`. |
| `r-43edc8381eb3` (`dev-8.md`) | not in the pasted report | docs task (plan Task 8) run by kenari/deepseek-v4-1-flash, phase `develop`, 2026-10-03 15:36-15:42, 6.1 min, exit 0, verdict `ok` (`.devrun/f13/dev-8.rec`) | The report in "Seat-run data" was taken at 15:32, before this run; it wrote this retro from the pm records, and the pm checked and corrected it. |

## Commits

`ef3397c..622cad7` plus this docs commit; `git log --format='%h %ad %s'`, WIB.

Pm records and earlier slice docs on the branch before the task commits (not F13 delivery):

- `2c0382a` 09-30 22:49 F13 design note.
- `28c94c5` 09-30 23:09 F13 spec revision 1.
- `4e72a32` 10-01 01:48 F13 spec revision 1.1.
- `98e20d9` 10-01 02:39 pm decision rows after plan reviews.
- `6c61f22` 10-01 04:21 F13 spec revision 1.2.
- `8763767` 10-01 05:45 F13 plan revision 1.
- `b4e4615` 10-01 06:38 F13 plan approval record.
- `d1bd862`, `be16bd8` 10-03 08:27 amendment route record and pm refresh threshold 20%.
- `e98cc7d` 10-03 08:39 spec rev 1.3 and plan rev 1.1.
- `0337a4b` 10-03 09:13 lean Claude plugin profile.
- `b11079e` 10-03 10:11 amendment fixes after targeted reviews.
- `af2e3e9` 10-03 11:31 plan rev 1.2 after dry run 2.
- `8ba6f5c` 10-03 12:41 plan rev 1.3 after dry run 3.

Delivery (developer seat, committed by the pm):

- `493bb52` 12:55 Task 1 `handover_offer` file required (suite C).
- `686c060` 13:10 Task 2 leaf helpers and the entry seam (C).
- `17e555f` 13:21 Task 3 wrap helpers (C).
- `98f6efe` 13:37 Task 4 text commands (C).
- `c6b887b` 14:11 Task 5 `main`, `_send_profile`, doctor seam, guard, structural tests (C + 2).

Review fix and release:

- `8c2c322` 14:38 fix F1, code review round 1 findings (suite stays C + 2).
- `83e49c4` 14:54 fix F2, code review round 2 findings (suite stays C + 2).
- `622cad7` 15:35 release F13 0.20.3.
- this commit: roadmap row and dispositions, retro.

## Review trail

Records under `.devrun/f13/` and `.devrun/f13/facts/`; decision rows in `docs/decisions.md` dated 2026-10-01 to
2026-10-03. For every artifact the reviewer's model differs from the author's.

| Artifact | Review | Seat and model | Verdict | Findings and closure |
| --- | --- | --- | --- | --- |
| Spec rev 1.1 | `ba-1.md` | BA, Fable | `blocking` | 2 blocking (AC2 whoami second site; AC9 grep hits nine quoted sites), 5 non-blocking; revision 1.2 (author not recorded) |
| Spec rev 1.2 | `ba-2.md` | BA, Fable | `OK` | findings 1-7 resolved or accepted (AC9 fixed by a content filter, not the proposed line form); no pm answers row existed at the time |
| Spec rev 1.3 amendment | `ba-amend-1.md` (`r-531e8fba0c9d`), `ba-amend-2.md` (`r-05af7ecc4709`) | BA, kenari/glm-5-3-flash | `blocking`, then `OK` | the amendment (spec R5 `_entry()`, plan Task 5) reviewed after the currency fix; findings fixed in `b11079e` |
| Plan rev 1 | `plan-1.md` (author Sonnet), `pr-1.md` (Opus), `dry-1.md` (DeepSeek) | plan review Opus; dry run DeepSeek | review `OK`; dry run `OK` | plan approved (decision row 2026-10-01 "F13 plan revision 1 approved"); all unrecorded |
| Plan rev 1.1 | `pr-amend-1.md` (`r-b9fb00d74a13`), `pr-amend-2.md` (`r-efed15d58e3f`) | plan review, kenari/glm-5-3-flash | `blocking`, then `OK` | Task 5 Step 8 ran `test_refresh.py` before the facade restore; fixed by the plan amendment `b11079e` |
| Plan rev 1.1 on current code | `dry-2.md` (`r-e24e985cb54c`) | plan review (dry run), kenari/deepseek-v4-1-flash | `blocking` (recorded `error`) | D1-D8, all from facts predating F12/PX3/PR1; pm design review, plan rev 1.2 `af2e3e9` |
| Plan rev 1.2 | `plan-r12.md` (`r-52f282f8f379`) | plan author, gpt-5.6-terra | `blocked` | the traceability-script failure is pre-existing (spec format), not in scope; plan rev 1.3 `8ba6f5c` |
| Plan rev 1.2 review | `pr-r12.md` (`r-cadbe7c546e4`) | plan review, kenari/glm-5-3-flash | `error` (exit 130; the log holds an `OK` line, then a transport error) | died after 70.9 min; not rerun, superseded by rev 1.3 |
| Plan rev 1.3 | `dry-3.md` (`r-86c0867dfd26`) | plan review (dry run), kenari/deepseek-v4-1-flash | `OK` | Tasks 1-8 apply as written; plan approved |
| Plan rev 1.3 targeted | `pr-r13.md` (`r-c3d34d6f11d6`), `pr-r13b.md` (`r-e9a1bcb2996e`) | plan review, kenari/gpt-6-luna | `blocking`, then `OK` | M19 block rejected by the pm from evidence (real selector, matching expected failure, dry run 3 red); cleared by the same reviewer; no plan change (decision row 2026-10-03) |
| Code at `c6b887b` | `cr-1.md` (`r-d7b0bf191716`) | code review round 1, Opus | `OK` | six minor (layering-check strength, unpinned R10, guarded-import error path, stale comments, mutmut wording, map key order); fixes F1 `8c2c322` |
| Code at `c6b887b` | `fp-1.md` (`r-29f178631cb4`) | independent first pass, kenari/gpt-6-luna | `OK` | no finding; pm note: shallow for this diff size, input only |
| Fix F1 `8c2c322` | `cr-2.md` (`r-06316e07eb8b`) | code review round 2, Opus | `OK` | one latent `TypeError` the F1 fix introduced in `_layering_violations`, plus no permanent controls for the new branches and the residual capture forms; fixes F2 `83e49c4` |
| Fix F2 `83e49c4` | `cr-3.md` (`r-cef556f1c5a6`) | code review round 3, Opus | `OK` | no finding; both fixes correct and complete; one note outside the changed lines |
| Behavior at `8c2c322` | `qa-1.md` (`r-3b1f8ca8ced7`) | QA round 1, kenari/glm-5-3-flash | `OK` | AC1-AC12 pass; AC13 not yet due; 142 base-vs-HEAD output files byte-identical; two pre-existing/spec-mandated info items |

pm gates: `c6b887b` (`RESULT: pass`, `Ran 712`; `gate-c6b887bc01e7-1.txt`), `8c2c322`
(`gate-8c2c32227682-1.txt`), `83e49c4` (first attempt failed on containment because the stored QA brief names
`~/.anjir` as a prohibition; recorded in `override-gate-2.txt`; the rerun passed, `gate-83e49c4219c6-2.txt`).
All three report frozen items `OK: 15 frozen items byte-identical to e0129c1`. Decision rows: 2026-10-01 "F13
plan revision 1 approved", 2026-10-03 "F13 currency fix by amendment, not rewrite", "pm refresh threshold
lowered from 30% to 20% context", "pm session efficiency", "F13 dry run 2", and the five rows added by this
docs commit (plan rev 1.3 block rejection, review seats, code review dispositions, spec §8 records, queue after
F13).

## Gates

Suite counts on `python3` 3.14.8 and `python3.12`. C = base count on `ef3397c`.

| Point | Count | Evidence |
| --- | --- | --- |
| C, base `ef3397c` | 710 on both interpreters | `.devrun/f13/facts/base.txt` (`C=710`), `.devrun/f13/facts/base-count.txt` |
| Tasks 1-4 | C, not measured after each task | derived; the plan's count table holds C for Tasks 1-4, C + 2 from Task 5 |
| Task 5, C + 2 | 712 on both interpreters | pm gate `gate-c6b887bc01e7-1.txt` (fresh clone, `RESULT: pass`, `Ran 712`) |
| Fix F1 `8c2c322` and fix F2 `83e49c4`, C + 2 | 712 on both interpreters | `gate-8c2c32227682-1.txt`, `gate-83e49c4219c6-2.txt` |
| QA own full-suite run | 712 on both interpreters, exit 0, 0 FAIL/ERROR | `qa-1.md` (AC12); the pm record `qa-suite-run.txt` reads `python3 exit=0 Ran 712 tests … OK` and the same on `python3.12` |
| Release `622cad7`, C + 2 | 712 | release tool gates `uv lock --check` and `test_packaging.py` pass (Task 7 step 2) |

Frozen-item gate (`python3 scripts/verify_frozen_items.py`): `OK: 15 frozen items byte-identical to e0129c1`,
exit 0, at every pm gate. AC8 help equality (`diff -r .devrun/f13/help-base .devrun/f13/help-head`) is empty;
`git diff --exit-code ef3397c..HEAD -- tests/test_foundation.py testdata/` is exit 0 (QA AC8). The 15 frozen
items stayed byte-identical.

## Mutations

Manual table, `docs/process.md` §2.3(b), for `anjirlib/cli/main.py` and `anjir.py`. 19 rows (M1-M19; M2 and M8
split in two), all killed (`exit=1` on the named focused test) or errored as the row states. Source:
`.devrun/f13/mutations/M*.txt`.

| Id | Task | Target | Failing test (focused command) | Expected failure observed |
| --- | --- | --- | --- | --- |
| M3 | 2 | `anjirlib/cli/main.py` | `test_foundation.py -k test_install_hooks_names_the_entry_script` | FAIL: hook text lacks the `anjir.py` path |
| M4 | 2 (re-run in 5) | `anjir.py` | `test_packaging.py -k test_version_flag_matches_pyproject_from_any_cwd`; task 5 `test_cli.py -k test_f13_cli_imports_layering_and_bindings` | FAIL: `--version` exits non-zero (`entry file not bound`); binding assertion fails |
| M13 | 2 | `anjirlib/cli/main.py` | `test_packaging.py -k test_marker_kept_when_db_unwritable` | FAIL: the marker is gone |
| M16 | 3 | `anjir.py` | `test_support.py -k test_each_map_owner_defines_and_facade_reexports` | FAIL: `('wrap_main', 'cli_main')` |
| M18 | 4 | `tests/test_roster.py` | `test_roster.py -k test_window_boundary` | FAIL: `messages 1` missing |
| M1 | 5 | `anjir.py` | `test_cli.py -k test_f13_facade_defines_only_the_guard_and_doctor_group` | FAIL: function set differs |
| M2a | 5 | `anjirlib/cli/main.py` | `test_cli.py -k test_f13_cli_imports_layering_and_bindings` | FAIL: `imports anjir` violation |
| M2b | 5 | `anjirlib/core/errors.py` | same test | FAIL: `core or api imports the cli package` |
| M5 | 5 | `anjirlib/cli/main.py` | same test; `test_handover.py -k test_register_name_delivers_and_claims` | FAIL: from-import violation; FAIL: `adapters` is not `self.ad` |
| M6 | 5 | `tests/test_handover.py` | `test_handover.py -k test_a_locked_database_reports_the_real_error` | ERROR: `moved name 'connect' must be patched on db.connect` |
| M7 | 5 | `anjir.py` | `test_cli.py -k test_f13_cli_imports_layering_and_bindings` | FAIL: `_doctor_callback is anjir.doctor` |
| M8a | 5 | `anjir.py` | `test_cli.py -k test_f13_facade_defines_only_the_guard_and_doctor_group` | FAIL: function set contains `doctor_renamed` |
| M8b | 5 | `anjir.py` | `test_support.py -k test_each_exemption_has_bare_global_reader` | FAIL: exempt `project_id` has no bare-global reader |
| M9 | 5 | `tests/support.py` | `test_roster.py -k test_invalid_roster_shows_one_warning_and_plain_names` | ERROR: `moved name 'project_id' must be patched on sessions.project_id` |
| M10 | 5 | `anjir.py` | `test_cli.py -k test_f13_cli_imports_layering_and_bindings` | FAIL: the `HOOK_MARK` body-rule assertion |
| M15 | 5 | `tests/support.py` | same test | FAIL: `MOVED_NAME_OWNERS.get('_team_line')` is `None` |
| M17 | 5 | `anjirlib/cli/main.py` | same test | ERROR: `NameError: name 'doctor' is not defined` |
| M19 | 5 | `anjirlib/cli/main.py` | `test_refresh.py -k test_c5_refusal_lists_active_jobs_and_changes_nothing` | FAIL: facade-default `entry` is `anjirlib/cli/main.py`, not `anjir.__file__` |

Fix proofs: F1-A1..A4 and F1-B1 (the layering checker's new forms and the R10 signature pin) each red with the
stated message then green; F2-1..F2-5 (the None guard, level resolution, multi-name form, module-level and
default-argument capture) each red then green, `Ran 39` OK after each restore (`dev-f1.md`, `dev-f2.md`). QA
reproduced M7 itself (`None is not <function doctor …>`) and restored the tree.

mutmut, §2.3(a), `anjirlib/api/ops_handover.py` with `tests/test_api.py`: 55 mutants checked, 48 killed, 7
survived (matches dry run 3). The developer labelled all seven "equivalent"; code review round 1 (request 2)
judged only two equivalent: `_claude_session` 49 (lowercase SQL) and `_string_or_null` 4 (`ValueError(None)`,
unreachable through the registry). The other five (`_claude_session` 8, 24, 30, 35, 41) are pre-existing
weak-assertion or unexercised-branch survivors in functions F13 did not change; the FA backlog row 8 owns the
missing unsupported-harness identity test. The developer's correction is recorded in
`.devrun/f13/facts/docs-pm.md` section A.

## Where the plan/spec was wrong or ambiguous

- **Plan written before three merged slices.** The plan revision 1 was written against the pre-F12 tree. Dry run
  2 found eight defects (D1-D8): the base count file, the expected import lines, the `tests/test_ownership.py`
  `status_text` site, F12's literal-path composition read, the `tests/test_api.py:795` `load_roster` site, the
  AC9 grep scope, and the mutmut classification. Fixed in plan rev 1.2 (`af2e3e9`); D8 (the
  `anjirlib/cli/main.py` §2.3(b) classification) decided by the pm.
- **Spec revision 1.1 blocking findings.** `ba-1.md`: AC2 could not pass because `whoami` has a second
  definition site at `anjirlib/api/ops_roster.py:47` and `version` a test-local site; AC9's grep matched nine
  quoted/docstring sites. Fixed in revision 1.2 (the author's content filter, not the BA's proposed line form).
- **Amendment cycle.** The currency fix (decision row 2026-10-03 "F13 currency fix by amendment, not rewrite")
  was needed because master gained `main` arms after the plan; only the `refresh` arm was a defect for a pure
  move (`entry=os.path.abspath(__file__)` → `entry=_entry()`). It cost the spec revision 1.3, the plan revisions
  1.1-1.3, the targeted BA and plan reviews and the three dry runs.
- **Plan review of revision 1.3 (M19).** gpt-6-luna's `blocking` on M19 was rejected by the pm from evidence and
  cleared by the same reviewer (decision row 2026-10-03).
- **Plan revisions and dry runs.** Revision 1.2's plan-author run was `blocked` on a pre-existing
  traceability-script failure; the GLM plan review of revision 1.2 died after 70.9 min (exit 130). One plan
  author run (`r-f8cbd461458e`) reported contradictory Task 5 Step 8 wording and stopped; the same seat fixed it.
- **Plan ambiguities of the developer runs:** see "Plan ambiguities" (the mutation snapshot timing, the 33-name
  list with `install_hooks` twice, the Task 4 step 1.4 non-enumerable wording, the Task 5 `tests/test_ownership.py`
  file with no step, `core_roster` alias, lazy `api_http` import).

## Follow-ups (not F13 scope)

- FH1 owns, per the spec §8 records and the code-review dispositions: `doctor`'s `adapters` parameter shadowing
  and bare `ADAPTERS` read; the dispatch split of `main`; `SIGALRM`/`except` handling; the rule-4 dead patch at
  `tests/test_roster.py:245`; the `anjirlib/cli/main.py:64` docstring ("next to this file"); and the capture
  forms the F13 layering check does not see (tuple and nested targets, `if`/`try` bodies, class bodies, lambda
  defaults, `getattr`). The FH1 roadmap row carries them.
- The `project_id` exemption (`tests/support.py:FACADE_RESOLVED_EXEMPTIONS = {"project_id"}`): F13 removed it for
  `status_text` and `standup_text`; FH1 does it for `doctor`, which still reads `project_id` as a bare global.
- FA backlog row 8: the unsupported-harness identity test for `anjirlib/api/ops_handover.py` `_claude_session`
  (needle `"unsupported harness"`) and stricter message assertions for the five pre-existing mutmut survivors;
  trigger: the next slice that touches `ops_handover.py`.
- FA backlog row 9: the test-infrastructure fix (the test base clears `protocol.HARNESS_ENV_MARKERS` so a suite
  run from a live session cannot deliver fixtures to it), then pm support for Atria (per-model context window,
  refresh and gate thresholds); order with row 3 proposed by the pm to the user after F13.
- FA backlog row 3 (cheap pilot, trigger reached 2026-10-03): the `qwen3-8-27b:free` pilot after a data-policy
  check, brought to the user with the F13 retro data.
- The F12 carry-over to prune the unused facade imports `re` and `datetime` is closed without change: both are
  part of the pinned import surface (`testdata/import_surface.txt:154,194`, `tests/test_foundation.py:47`).

## Baseline comparison

Baseline: `docs/research/2026-09-30-phase-durations.md` (F10, F11, F9 rows), active minutes. F13 values are
derived from the pasted report as in `docs/process.md` §2.18. "Seat-runs only" is the literal derivation;
"corrected" adds the unrecorded rows (marked "not from seat_runs"). The F12 row is copied from the F12 retro.

| Slice | Spec+BA | Plan+review+dry run | Dev (initial) | Code review: rounds / review / fix / wall | QA | Wall |
| --- | --- | --- | --- | --- | --- | --- |
| F10 | 37 | 57 | 93 | 3 / 16 / 7 / 39 | 15 | 10:48-15:37 |
| F11 | shared with F10 | 54 | 50 | 2 / 21 / 23 / 49 | 28 | 16:10-18:55 |
| F9 | 29 | 55 | 25 | 7 / 67 / 158 / 260 | 16 | 23:31-05:52 |
| F12, seat-runs only | 0.0 | 44.4 | 78.6 | 2 / 6.1 / 64.8 / 821.2 | 4.3 | 979.4 min |
| F12, corrected | 33 | 161.4 | 78.6 | 2 / 53.2 (union 50.1) / 17.7 / 821.2 | 4.3 | 979.4 min (span with unrecorded rows 2942 min) |
| F13, seat-runs only | 54.4 | 206.0 | 82.6 | 3 / 9.7 / 12.4 / 34.9 | 47.9 | 424.7 min |
| F13, corrected (rows not from seat_runs added) | 84.4 | 266.0 | 82.6 | 3 / 9.7 / 12.4 / 34.9 | 47.9 | 424.7 min (span with unrecorded rows 3875 min) |

Arithmetic (minute union by hand from the start and end times of "Unrecorded runs", hh:mm precision):

- F13 Spec+BA, seat-runs only: `spec` Active min = 54.4 (the two BA amendment runs, 39.9 + 12.8, and the
  spec-author run, 1.6; the BA round 1 `blocking` and round 2 `OK` bracket them).
- F13 Spec+BA, corrected: the five unrecorded spec/BA intervals do not overlap: 22:57-23:08 = 11;
  01:27-01:34 = 7; 01:48-01:55 = 7; 02:40-02:43 = 3; 04:21-04:23 = 2. Sum = 30 min. Total = 54.4 + 30 = 84.4.
- F13 Plan+review+dry run, seat-runs only: `plan` Active min = 206.0 (thirteen runs, including the two dry
  runs, the plan reviews and the author runs).
- F13 Plan+review+dry run, corrected: plan author 05:03-05:25 = 22; plan review 1 (05:45-06:01) lies inside
  dry run 1 (05:45-06:23), union 05:45-06:23 = 38. Unrecorded union = 22 + 38 = 60. Total = 206.0 + 60 = 266.0.
- F13 Dev: 82.6 = 7.0 + 13.0 + 8.6 + 13.7 + 31.5 + 8.8 (six developer task runs, no overlap; equals the
  report). Fix F1 (4.2), F1b (0.2) and F2 (5.6) count under code review, not under Dev.
- F13 Code review, rounds/review/fix: rounds = 3 (seat `code-review`, 5.0 + 3.2 + 1.5); review = 9.7; fix = all
  other rows in phase `code-review` = 4.2 (F1) + 0.2 (F1b) + 5.6 (F2) + 2.4 (first pass) = 12.4; wall = 34.9
  from the report.
- F13 QA: 47.9 (one run, `r-3b1f8ca8ced7`).
- F13 span with unrecorded rows: 2026-09-30 22:57 to 2026-10-03 15:32 = 3875 min (1 h 03 to 10-01 00:00, plus
  48 h for 10-01 and 10-02, plus 15 h 32).

Reading: dev initial (82.6) is above F12 (78.6), F11 (50) and F9 (25) and below F10 (93). Plan time with the
unrecorded rows (266.0) is the highest of the four slices (54-161.4); the run holds three plan revisions, five
plan reviews (two `blocking`, one `error`) and three dry runs plus the two amendment author runs. The
code-review wall (34.9) is the shortest because F13 ran in one afternoon with no idle gap (F12's 821.2 mostly
measured an overnight gap). Active review plus fix (9.7 + 12.4 = 22.1) is below F9 (67 + 158) and above F10
(16 + 7) and F11 (21 + 23). Review rounds: 3, one more than F11 and F12. QA (47.9) is the longest of the four
slices, because QA ran the full matrix on both interpreters across eight live scenarios.

## Process lessons

1. A suite run from a Claude Code session inherits `CLAUDE_CODE_MESSAGING_SOCKET` and delivers test fixtures to
   the live pm session. Every run in this slice used
   `env -u CLAUDE_CODE_MESSAGING_SOCKET -u CLAUDE_CODE_SESSION_ID -u TMUX -u TMUX_PANE`; a test-infrastructure
   fix slice (the test base clears `protocol.HARNESS_ENV_MARKERS`) is proposed after F13 (FA backlog row 9).
2. A plan written before three merged slices cost two dry runs and an amendment cycle: 424.7 min wall in the
   spec and plan phases against 94.6 min of development. The plan should be written close to its first task, or
   its code facts re-run before handoff.
3. Comparing each task tree with the dry-run commit of the same task is a cheap pm check for a pure move: Tasks
   2-4 are byte-identical to dry run 3 (`7968e60`, `e495b56`, `413d7b5`) except import wrapping; Task 5 differs
   in import order, comments and wrapping only.
4. A fix written by the QA model forces a different QA model (§2.17): Terra wrote fixes F1 and F2, so QA ran on
   GLM 5.3 Flash. Route test-infrastructure fixes with that in mind.
5. gpt-6-luna answers targeted reviews in under 3 min but found nothing in the first pass (pm note: shallow for
   this diff size). GLM 5.3 Flash is slow (47.9-70.9 min) and one run died after 70.9 min; the first-pass seat
   moved to gpt-6-luna for this reason.
6. A brief that names `~/.anjir` trips containment; name it without a path token or pre-record it. Containment
   also listed files a process of the user outside anjir wrote under `/private/tmp` during developer runs
   (`ingress_rules.json`, `sl_updated.json`, `audit.json`, OCI CLI output); owners in
   `.devrun/f13/facts/override-task-1.txt`, `override-task-2.txt`.
7. The Codex sandbox cannot bind TCP, so a developer fix run on the Terra seat ends `blocked` on `test_api.py`
   even when the fix is complete; the pm runs the suite. The `blocked` verdict is a harness limit, not a defect.

## Plan ambiguities

`.devrun/f13/plan-ambiguities.md`, verbatim:

# F13 plan ambiguities (developer seat)

## Task 0

- Plan line 84, Step 8 expectation: the expected 33-name list as printed in the plan contains `install_hooks` twice (once after `log_text` in the `_…`-first region and again at the end). Ambiguity: whether 33 or 34 names are expected. Resolution: `python3 .devrun/f13/tools/f13_tool.py names` prints exactly 33 unique names; `diff` (sorted) against the de-duplicated plan list = no differences, and the plan's own count ("exactly these 33 names") decides. Recorded as a typo in the plan list, not a name-set deviation.
- Plan line 323, Step 9: the `grep -vE "[\`'#].*patch"` filter drops any line with a backtick, apostrophe or `#` before `patch` (Review Focus 4 / BA-2 note 3). Resolution: ran the command verbatim as written; it printed exactly 42 lines, so no live patch line was dropped at this base. No deviation.

## Task 1

- none

## Task 2

- Plan lines 337-389, step 8 mutation protocol (plan line 713): the `.devrun/f13/mut/<basename>.orig` snapshot timing. Ambiguity: whether the snapshot is taken once at task start or immediately before each mutation. Resolution: immediately before each mutation, from the current task-edited target, because the revert (`cp .orig <target>`) must restore the task state, not the pre-task base. The first pass took pre-task copies and the M4 revert reverted the move's deletions in `anjir.py`; recovered by restoring `anjir.py` from the Task-0 base copy (verified `== git show HEAD:anjir.py`), deleting the untracked `anjirlib/cli/main.py`, and re-running plan steps 2-4 plus the facade edits verbatim. No improvised product code; recorded in progress.md Task 2 step 9.
- Plan line 347, step 2.2 map-insertion wording "in alphabetical position like the neighbours": the existing `MOVED_NAME_OWNERS` is in ASCII sort order (`HOOK_MARK`/`HOOK_NAMES` sort before `HOP_CEILING`, since `O` < `P` at position 3). Resolution: inserted `HOOK_MARK`/`HOOK_NAMES` before `HOP_CEILING`; the whole map now verifies `keys == sorted(keys)`.
- Plan line 349 (Step 1.4) and line 386 (Step 6): no ambiguity; both expectations matched real output (RED as stated; audit differences exactly `version` and `install_hooks`). No deviation.
- Plan line 388, step 8 mutation M4 expected failure wording ("`--version` exits non-zero (`entry file not bound`)"): the unittest rendering (`- (1, '')` vs `+ (0, 'anjir 0.20.2')`) put the actual value on the `-` line; the direct probe confirmed returncode 1, stdout `''`, `RuntimeError: ... entry file not bound`, matching the stated failure. No deviation.

## Task 3

- Plan line 398, Step 2 "then `check` with the ADD loop of task 2 step 4. Expect (A) new ADDs": the tool's first `check` pass printed five `UNRESOLVED` lines because `sessions` is read from both `_caller_ident` and `wrap_main`. Resolution: de-duplicated to the four unique import lines the plan names (`import time`; `import anjirlib.core.handoffs as handoffs`; `import anjirlib.core.outbox as outbox`; `import anjirlib.core.sessions as sessions`) and pasted each once, stdlib first then `anjirlib`; the loop then printed `check: clean`. The plan's ADDs matched the real set exactly; no extra ADD.
- Plan line 401, Step 5: the plan states the focused set and reasons about wrap patch sites; both matched (four files `OK`). No ambiguity.
- Plan line 402, Step 6 mutation M16: the plan's `printf` edit appends a second `wrap_main` def to `anjir.py` while the facade's `from ... import wrap_main` still binds the moved object; the mutation therefore replaces the facade name at import time (`def` runs after the import) and the identity check catches it. Resolution: ran the edit verbatim; the expected `FAIL`/`('wrap_main', 'cli_main')` occurred; no deviation.

## Task 4

- Plan line 416, Step 1.4: "edit `_facade_functions` so the eleven names in `EXECUTE_FREE`, the moved `F12_MOVED` compositions, `roster_text`, and `whoami` are parsed from `self._read("anjirlib", "cli", "main.py")`, while `doctor` is separately parsed from `self._read("anjir.py")`." Ambiguity: the `F12_MOVED` tuple holds a mix of functions and module constants (`UNDELIVERED_EVENTS`, `SINCE_RE`, `SINCE_ERR`) that live in `views`/`render`, not as facade function defs, so "the moved F12_MOVED compositions" cannot be enumerated by name as function defs; the literal wording is unsatisfiable as a per-name list. Resolution: `_facade_functions` parses `anjir.py` first and then overrides with every function defined in `anjirlib/cli/main.py`; this yields exactly the moved compositions (`roster_text`, `whoami`, the 11 `EXECUTE_FREE` names, and any moved function) from main.py while `doctor` (not in main.py) stays from the facade, satisfying the stated intent (moved-function assertions on main.py, doctor ownership assertion on the facade) with no assertion changed. Cost if wrong: the `doctor` assertion would silently read main.py if `doctor` were ever moved there, but Task 5 keeps `doctor` on the facade (I6).
- Plan line 413, Step 1.1: "`MOVED_NAME_OWNERS`: add the 13 names, each `"cli_main"`" and the brief's "Keep `MOVED_NAME_OWNERS` keys in sorted order." The 13 additions are inserted in sorted position. A pre-existing inversion remains at `_connect_any` (line ~66) before `_cancel_notice` — `_connect_any` was added by the already-committed Task 3, so the committed map is not globally ASCII-sorted. Resolution: did not touch Task-3 entries (out of scope; the brief's sort rule governs this task's additions, which are sorted); noted here. No test asserts global sort order.

## Task 5

- Plan line 429 (Files) lists `tests/test_ownership.py` as a Task 5 file, but the Task 5 step list (steps 1-18) contains no edit for it and the site table (line 579-607) names no `test_ownership.py` site. Ambiguity: whether a Task 5 edit is missing. Resolution: the Task 4 record (plan line 417, step 1.5) already changed `test_default_root_smoke_status_text` to the `anjirlib/cli/main.py:` prefix and that file has been committed green; no Task 5 change is required. No edit made; no test in that file references a Task-5 retargeted name.
- Plan line 435, Step 1 "add to `MOVED_NAME_OWNERS`, alphabetical: `"ADAPTERS": "adapters_module"`, `"_checkpoint": "db"`, `"connect": "db"`, `"load_roster": "core_roster"`, `"main": "cli_main"`, `"_send_profile": "cli_main"`." Ambiguity: the plan groups the six together "alphabetical" but they cannot be adjacent in one global ASCII sort (they land in four different regions). Resolution: inserted each key at its own ASCII position (`ADAPTERS` first; `_checkpoint` before `_claim`; `connect` after `conditions`; `load_roster` before `log_text`; `main` before `mark_stale_reserved`; `_send_profile` before `_session_dead`), matching the Task-2/3/4 precedent and the brief's "Keep keys in sorted order". A pre-existing Task-3 inversion (`_connect_any` before `_cancel_notice`) is left untouched as out of scope.
- Plan line 639, Step 7 expects the ADD set to include `import anjirlib.core.adapters as adapters_module`; the tool's first `check` pass did not print it because `main` already reads `adapters_module` only via the `handover._handover_checks_safely(conn, adapters=adapters_module.ADAPTERS)` call and `adapters_module` was already imported by Tasks 2-4. Ambiguity: whether the plan's listed ADD is stale. Resolution: the import was already present, so no paste was needed; the final `check: clean` confirms every read resolves. No deviation from the required end state.
- Plan line 639/640, Step 8: `grep -n "__file__" anjirlib/cli/main.py` after the `entry=_entry()` edit → no output (plan expects no output), and the plan's interim expectation at line 639 ("exactly one hit, the `refresh` arm's `entry=os.path.abspath(__file__)` line") held before the edit. No ambiguity.
- Plan line 662, Step 15: the unfiltered grep "extra lines are only the nine quoted/comment fixture sites of BA-2 finding 2". Counted 9 extra lines (`test_support.py:268`, `test_protocol.py:288`, `test_outbox.py:1156/1157/1591/1592`, `test_handoffs.py:576`, `test_ownership.py:90/91`); matches the plan. The filtered grep prints exactly one line (`tests/test_roster.py:245`, the dual `project_id`). No ambiguity.
- Plan line 663, Step 16: `f13_tool.py names` → exactly the six functions of spec R2. No ambiguity.
- Plan line 713 mutation protocol: snapshot timing for M19 and M4 targets `anjirlib/cli/main.py` and `anjir.py`; snapshots were taken immediately before each mutation from the current task-edited file, per the brief's mutation protocol. No ambiguity.

## Task 6

- Plan line 679, Step 3: "Genuine gap: strengthen an assertion in `tests/test_api.py` (no new test), then rerun the survivors by name". Ambiguity: whether the 7 survivors are "equivalent" (justify) or "genuine gaps" (strengthen). Resolution: classified each from its `mutmut show` diff as equivalent — four wrap a raised message while keeping the needle the API test asserts (`assertIn`), two replace a message with `None` but keep the same `ValueError` type and the message text is asserted nowhere in `tests/`, and one lowercases SQL keywords (SQLite-insensitive). No acceptance property changes, so no assertion was added and no repo change resulted; the diffs and per-survivor justifications are in `.devrun/f13/mutations/mutmut.txt` for the pm/code review to judge, per the brief. The unexercised unsupported-harness message branch (`mutmut_30`) and the unasserted `_string_or_null` message are recorded there as possible assertion-strength follow-ups, not behavior changes.
- Plan line 680, Step 4: "PM commit only if a test file changed". Ambiguity: none — no test file changed (`tests/test_api.py` byte-identical to HEAD), so no commit is due; the developer stops before any PM commit step.

## Fix cr-1 round 1

- none

## Fix cr-2 round 2

- none
