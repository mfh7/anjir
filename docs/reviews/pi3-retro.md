# PI3 retro (pm report, 2026-10-17)

Rules: docs/process.md §2.18.

## Outcome

PI3 (Pi head hardening and handover notices to Pi, roadmap backlog row 26) is PR-ready on branch `pi3`, base `6192348` (0.24.1), release 0.24.2. Delivered: a handover notice to a Pi recipient goes out under the shared `[anjir notice …]` head with an unchanged body (Claude and Codex bytes unchanged); one strict side-head grammar and builder for the notice, profile and seat-handoff producers and `Pi.deliver` (no `]` or whitespace in ids and seats, the head ends at the first `]`). Suite 811 -> 818, seven named methods added, no baseline method removed. No change to the Pi extension, the wire protocol or the schema.

## Seat-run data

Verbatim `anjir metrics pi3` (`.devrun/pi3/metrics-pi3.txt`, not recomputed):

# Seat runs: pi3

Runs: 15 (open: 0). Projects: 1. First start: 2026-10-17 05:01. Last end: 2026-10-17 14:05. Wall: 544.5 min. Times: WIB.

## Per phase

| Phase | Runs | Active min | Wall min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | 0 | 0.0 | — | 0 | 0 | 0 | 0 | 0 | 0 |
| plan | 7 | 224.6 | 292.7 | 0 | 0 | 0 | 7 | 0 | 0 |
| develop | 5 | 84.6 | 178.1 | 0 | 0 | 0 | 5 | 0 | 0 |
| first-pass | 1 | 53.8 | 53.8 | 0 | 0 | 0 | 1 | 0 | 0 |
| code-review | 1 | 3.5 | 3.5 | 0 | 0 | 0 | 1 | 0 | 0 |
| qa | 1 | 10.2 | 10.2 | 0 | 0 | 0 | 1 | 0 | 0 |
| total | 15 | 376.6 | 544.5 | 0 | 0 | 0 | 15 | 0 | 0 |

## Per seat and model

| Phase | Seat | Model | Runs | Min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| plan | plan-author | openai/gpt-6.1-sol | 4 | 19.1 | 0 | 0 | 0 | 4 | 0 | 0 |
| plan | plan-review | kenari/glm-5-3-flash | 3 | 205.5 | 0 | 0 | 0 | 3 | 0 | 0 |
| develop | developer-standard | kenari/deepseek-v4-1-flash | 5 | 84.6 | 0 | 0 | 0 | 5 | 0 | 0 |
| first-pass | code-review | kenari/glm-5-3-flash | 1 | 53.8 | 0 | 0 | 0 | 1 | 0 | 0 |
| code-review | code-review | openai/gpt-6.1-sol | 1 | 3.5 | 0 | 0 | 0 | 1 | 0 | 0 |
| qa | luna-maya | openai/gpt-5.6-terra | 1 | 10.2 | 0 | 0 | 0 | 1 | 0 | 0 |

## Runs

| Id | Phase | Seat | Model | Start | End | Min | Exit | Verdict | Verdict line | Override |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| r-2f3779f09e36 | plan | plan-author | openai/gpt-6.1-sol | 2026-10-17 05:01 | 2026-10-17 05:13 | 12.2 | 0 | none |  |  |
| r-25ab706f81a3 | plan | plan-review | kenari/glm-5-3-flash | 2026-10-17 06:08 | 2026-10-17 07:48 | 100.1 | 0 | none |  |  |
| r-135c4e977c49 | plan | plan-author | openai/gpt-6.1-sol | 2026-10-17 07:55 | 2026-10-17 07:58 | 2.5 | 0 | none |  |  |
| r-0a5baae380b7 | plan | plan-author | openai/gpt-6.1-sol | 2026-10-17 07:59 | 2026-10-17 08:02 | 2.6 | 0 | none |  |  |
| r-a5bc6e5a3460 | plan | plan-review | kenari/glm-5-3-flash | 2026-10-17 08:03 | 2026-10-17 09:12 | 69.3 | 0 | none |  |  |
| r-69a063dea6df | plan | plan-author | openai/gpt-6.1-sol | 2026-10-17 09:15 | 2026-10-17 09:17 | 1.7 | 0 | none |  |  |
| r-2211eae6e7f1 | plan | plan-review | kenari/glm-5-3-flash | 2026-10-17 09:18 | 2026-10-17 09:54 | 36.1 | 0 | none |  |  |
| r-cbd6fa2cc4c3 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 10:01 | 2026-10-17 10:12 | 11.0 | 0 | none |  |  |
| r-e930c0a61521 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 10:18 | 2026-10-17 10:39 | 21.3 | 0 | none |  |  |
| r-15dbe051dd34 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 10:53 | 2026-10-17 11:06 | 13.0 | 0 | none |  |  |
| r-b30929501c61 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 11:11 | 2026-10-17 11:36 | 25.1 | 0 | none |  |  |
| r-03b965cd0b1e | first-pass | code-review | kenari/glm-5-3-flash | 2026-10-17 11:46 | 2026-10-17 12:40 | 53.8 | 0 | none |  |  |
| r-74c55a0df092 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 12:45 | 2026-10-17 12:59 | 14.1 | 0 | none |  |  |
| r-eb3e003cae0b | code-review | code-review | openai/gpt-6.1-sol | 2026-10-17 13:04 | 2026-10-17 13:08 | 3.5 | 0 | none |  |  |
| r-fbcaec285caa | qa | luna-maya | openai/gpt-5.6-terra | 2026-10-17 13:55 | 2026-10-17 14:05 | 10.2 | 0 | none |  |  |

The `none` verdicts are the recorder's reading of Pi JSON-mode logs (same as PI1 and PI2); the verdicts are in `docs/evidence/pi3/` and `docs/decisions.md`. `r-e930c0a61521` is the Task 1 fix run (fix 1, `.devrun/pi3/fix-1.md`), `r-74c55a0df092` is Fix 2.

## Unrecorded runs

- Hands-on QA on the Mac (pm-captured, two live Pi sessions in the user's tmux pane `%22`, user standing rule 2026-10-17 13:43 WIB): not a seat run; evidence `docs/evidence/pi3/qa-mac-pm.md`, raw `.devrun/pi3/facts/qa-mac/`.
- pm gates (Task 1 r1/r2, Task 2, Task 3, Task 4 host gate runs 1-3, Fix 2): pm commands, not seat runs; records in `.devrun/pi3/progress.md` and `.devrun/pi3/facts/`.

## Commits

`6192348..`: `dfc6446` intent and start; `232d5ac` plan revision 1 (Sol); `873f28d` plan review round 1 (GLM 5.3 Flash, OK) and answers; `bd709ee`, `2287f43` answer correction and rule 12; `66a9092` plan revision 2; `8a99a38` plan review round 2 (OK, 1 minor); `aca645b` plan revision 3; `666bf34` plan approved; `472831a` Task 1 (with fix 1); `5ec9169` Task 2; `f7847b8` Task 3; `3773421` first pass round 1 and answers; `654a0d3` Fix 2; `b9a292a` code review round 1; `191ca19` hands-on QA evidence; `4b12d8d` QA round 1 and answers; process rows `b91cf6f`, `34b8287`, `d41db7a`, `ff819ef`, `954f31c`, `0de298e`, `14c367f`, `1427a88`, `f69bab5`, `9d09139`, `381335a`, `702651f` (§2.22 rules 1-28, shared with SO2a); `3215553`, `4893a56` decision and VPS install records; release and docs commits follow.

## Review trail

Plan: author Sol (`openai/gpt-6.1-sol`), review GLM 5.3 Flash rounds 1-3 (`pr-1-glmf.md` to `pr-3-glmf.md`, answers beside them), approved at revision 3. First pass GLM 5.3 Flash `OK`, 4 minor (`fp-1-glmf.md`, `fp-1-pm-answers.md`; findings 1 and 3 -> Fix 2, finding 4 -> backlog row 27). Code review round 1 Sol `OK`, no findings (`cr-1-sol.md`, `cr-1-sol-notes.md`). Hands-on QA Mac (`qa-mac-pm.md`). QA round 1 Terra `OK`, 2 minor (`qa-1-terra.md`, `qa-1-pm-answers.md`; 1 pm brief error -> rule 29, 2 -> backlog row 28).

## Baseline comparison

Base 811 (0.24.1, pm observation at `666bf34`, `.devrun/pi3/facts/baseline/`) -> 818: `test_pi3_handover_to_pi_backup`, `test_pi3_handover_conditions_retry_and_other_harnesses`, `test_pi3_head_grammar_boundaries`, `test_pi3_side_head_builder`, `test_pi3_notice_producers_share_head`, `test_pi3_profile_producer_shares_head`, `test_pi3_handoff_producer_shares_head`; no baseline method removed. Host gate on `f7847b8`: run 3 pass (`.devrun/pi3/facts/gate-f7847b8e3347-3.txt`); Fix 2 fresh-clone gate Ran 818 OK.

## Process lessons

The PI3 errors are written as `docs/process.md` §2.22 rules 19-29 (rules 1-18 carry the SO2a and plan-phase errors of the same day). In short:
1. Test temp roots inside a git checkout (rules 19, 20, 29): a fixture directory not created by the plan, an in-worktree `TMPDIR` in a pm fix brief, and an in-copy `TMPDIR` in the QA brief each produced failures that were not product behavior. Every brief now puts the suite `TMPDIR` outside any git work tree.
2. Writes outside the writable root (rules 21, 26): a developer `/private/tmp/keep.txt` and two first-pass probe roots `/private/tmp/anjir-rev-*`; containment found both.
3. pm `rm` (rules 22, 27): twice on its own temp directories; pm commands no longer contain `rm`, copies are built with `rsync --exclude`.
4. Developer rewrote a pm progress line (rule 23); host gate failed twice on a missing SCRATCH directory and a missing override while SO2a ran in parallel (rule 25); three unchecked brief facts (rule 28).
5. Recorder verdict `none` for every Pi run (carried from PI1/PI2): `anjir metrics` cannot read verdicts from Pi JSON-mode logs.
6. The hands-on run surfaced the accepted-notice wording for the backup (backlog row 28) and a `handover_accepted` event naming a Pi sender (`handover.py:479`, pre-PI3, not confirmed by QA; no row).

## Plan ambiguities

Verbatim `.devrun/pi3/plan-ambiguities.md`:

# PI3 plan ambiguities

(one entry per task: `Task N: none` or line / ambiguity / resolution)

Task 1: none
Task 2: none
Task 3: none
Fix 2: brief line / ambiguity / resolution
  - Brief "Tests ... inside the existing method `test_pi3_handover_to_pi_backup` only (no new method)" vs its
    own line references: 2a's "retry-success leg is lines 369-377 (`live = self._pi_backup()` ...
    `self.assertIn(text, lines2[0]['text'])`)" are inside `test_pi3_handover_conditions_retry_and_other_harnesses`
    (`tests/test_handover.py:338` at 3773421), not inside `test_pi3_handover_to_pi_backup` (`:313`, whose retry
    leg is the two `handover_checks` calls). Reading: 2a is the leg the brief's line numbers name (the no-ack
    retry in the conditions test, `assertIn` at :373), 2b goes into `test_pi3_handover_to_pi_backup` as its own
    subTest (the brief's named method, and the method Task 1/3 extended). Both are edits inside existing methods;
    no new method, count stays 818. Alternative reading (both legs in `test_pi3_handover_to_pi_backup`) rejected:
    that method has no failed-then-retried Pi line, so 2a's "keep the failed attempt's line from
    `dead.wait_for(1)`" would not exist there.
  - 2b "no line reaches the Pi endpoint": read as no line for the failed attempt (the injector's recorded lines
    unchanged), then exactly one line after the unpatched retry.
