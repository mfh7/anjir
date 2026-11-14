# PX5 retro (pm report, 2026-10-04)

Rules: docs/process.md §2.18.

## Outcome

PX5 gives the pm seat support for Atria. Tasks 1 to 3 and two review fixes are complete. Task 1 (`7d02fbc`): per-model limits, context-record selection and the pm gate. Task 2 (`ff79559`): `anjir refresh` starts the successor with the launcher in `ANJIR_CLAUDE_COMMAND` and refuses before any side effect. Task 3 developer part (`3cec9b0`): `docs/process.md` §2.11 and the pm sentence in `roster.example.toml`. Fixes `118b1aa` and `8218940` change tests only. The launcher `/Users/user/.local/bin/claude-atria` got the three R4 variables with the user's approval (12:54 WIB). QA 1 verified AC1-AC6 and R8 / AC8 at `dfeab66`. The release is 0.21.0 by `scripts/release.sh`. Suite 713 -> 715 on python3 and python3.12. PR: #24, opened after the docs commit; not merged and not tagged at writing. Source: `.devrun/px5/progress.md`, `.devrun/px5/qa-1.md`, PX5 decision rows.

## Seat-run data

Recorded runs per seat, from the verbatim metrics below (`.devrun/px5/*.rec`):

| Phase | Seat / model | Runs | Verdicts | Minutes |
| --- | --- | --- | --- | --- |
| spec | spec-author / gpt-5.6-terra | 9 | 9 ok | 31.3 |
| spec | fabian / claude-opus-5-5 | 7 | 6 blocking, 1 ok | 21.4 |
| plan | plan-author / gpt-5.6-terra | 5 | 5 ok | 18.0 |
| plan | plan-review / kenari/deepseek-v4-1-flash (dry runs 1-2) | 2 | 1 blocking, 1 ok | 54.5 |
| plan | plan-review / claude-opus-5-5 (plan reviews 1-3) | 3 | 1 blocking, 2 ok | 5.5 |
| develop | developer-routine / kenari/deepseek-v4-1-flash (3 tasks, Task 2 fix, fix 1, fix 2) | 6 | 6 ok | 45.2 |
| code-review | code-review / kenari/glm-5-3-flash (code review 1, first pass) | 1 | 1 ok | 35.1 |
| code-review | code-review / claude-opus-5-5 (code reviews 2-3) | 2 | 2 ok | 3.1 |
| qa | helper / kenari/deepseek-v4-1-flash (QA setup script and procedure) | 1 | 1 ok | 3.1 |
| qa | luna-maya / kenari/glm-5-3-flash (QA 1) | 1 | 1 ok | 14.9 |

Total: 37 runs, 232.1 active minutes, wall 1240.6 minutes. The wall time holds the night pause between BA round 4 (2026-10-03 18:59 WIB) and spec revision 5 (2026-10-04 05:32 WIB).

## Unrecorded runs

- pm spike, one real Atria session, 2026-10-04 before spec revision 5: interactive, driven by the pm, not a seat run. It measured the Atria window and led to the thresholds 70% and 80%. Source: roadmap change log entry of 2026-10-04, PX5 decision rows.
- Real-Atria QA evidence, two interactive Atria sessions (sender `588d0ba9`, successor `f38905c3`), 2026-10-04 between 13:16 and 13:36 WIB, phase `qa`: driven by the pm, launched by the user's own command, not through the recorder. Reason: the headless QA seat cannot drive an interactive session. Start and end: `.devrun/px5/facts/qa-atria/relay.log` and `r8b-transcript.txt`. Source: `.devrun/px5/facts/qa-atria/README-pm-capture.md`, decision row "PX5 QA 1".
- The three fix runs of developer-routine (Task 2 fix, fix 1, fix 2) are recorded in phase `develop`. By §2.18 a fix for a code-review finding belongs to phase `code-review`. Corrected values for fix 1 (`r-e5eeb75d1005`, 7.8 minutes) and fix 2 (`r-2b67c4afa3e2`, 6.7 minutes): phase `code-review`. Rows are not edited.
- The plan-ambiguities file `.devrun/px5/plan-ambiguities.md` does not exist: no developer run wrote it. See "Plan ambiguities".

## Commits

- Slice range `33a5f0c..71d052d` plus the release commit and the docs commit (the commit that adds this file).
- Records, spec and plan: `02715be` design note, roadmap row and start decision; `1aa02c3` spec rev 1; `3a62c47` BA round 1 answers; `bc31352`, `4adf52e` Atria threshold decision and its timing; `bfdd560` spec rev 2; `758431d` design review and BA round 2 answers; `51cfd17` spec rev 3; `76d03ed` second design review and BA round 3 answers; `9f26391` spec rev 4; `0275f3b` third design review and BA round 4 answers; `ed331a7` PX4 merge record, pilot stop, spike and thresholds; `0178953` spec rev 5; `ceded47` pm author review record; `5ae7a62` fourth design review and BA round 5 answers; `54a0a77` spec rev 6; `9ae1883` BA delta-review rule; `b259cd7` spec rev 7; `d8b1960` fifth design review and BA round 6 answers; `4c7e604` BA round 7 `OK` and the safe-mode launch; `04e7b42` plan rev 1; `6ee6a98` plan rev 2; `b9cc71b` dry run 1 answers; `e4e12ca` plan rev 3; `13f17db` dry run 2 answers; `1d04fe8` plan rev 4; `ee8d12a` plan review 1 design review; `0e5078a` delta rule for Opus plan and code review; `623fad4` plan review 2; `fb723f2` plan rev 5; `bc998f1` plan review 3, plan approved.
- `7d02fbc` Task 1: model limits, context-record selection, pm gate.
- `ff79559` Task 2: refresh launcher plumbing and refusal before side effects; `c12a044` its tree review finding and fix record.
- `3cec9b0` Task 3 developer part: §2.11 and the roster wording.
- `118b1aa` fix 1 (code review 1): the real `refresh-relay` CLI path is back in the relay test; `0ef82b9` its record.
- `8218940` fix 2 (code review 2): launcher model handling proved in the refresh test; `a95d346` its record.
- `c4b6942` code review 3, review closed; `a695ab1` post-PX5 candidate (Atria text-only Read hook); `dfeab66` launcher approval and record; `71d052d` QA 1 verdict and the real-Atria evidence.
- Release commit `ee47371`: 0.21.0 by `scripts/release.sh`, with the completed roadmap row and its change-log entry. Docs commit `9be25af`: `docs/process.md` §2.19 and §2.20, this retro, the relay-failure decision row.
- Review-fix commit (code review 4): FA backlog rows 11-16 in `docs/roadmap.md`, the §2.17 first-pass row, this retro's corrections, the decision row "PX5 code review 4".

## Review trail

- BA rounds 1-7 (Opus): rounds 1-6 `blocking`, round 7 `OK`. Five pm design reviews (§2.2) between them. Rounds 6 and 7 ran as delta reviews; round 7 ran with `--safe-mode`. Source: `.devrun/px5/ba-*.md`, PX5 decision rows.
- Plan: dry run 1 `blocking` (three plan defects), dry run 2 `OK` (DeepSeek); plan review 1 (Opus, open) `blocking`, six findings; plan review 2 (delta, `--safe-mode`) `OK`, two minor; plan review 3 `OK`. Plan approved at revision 5. Source: `.devrun/px5/pr-*.md`, decision rows.
- Code review 1, first pass (GLM 5.3 Flash): `OK`, one minor; the eight mutmut survivors of `anjirlib/core/context.py` accepted as equivalent. Code review 2 (Opus, open): `OK`, two minor. Code review 3 (Opus, delta, `--safe-mode`): `OK`, no finding. Source: `.devrun/px5/cr-1.md`, `cr-2.md`, `cr-3.md`.
- QA 1 (GLM 5.3 Flash): `OK`; AC1-AC6 by its own runs; R8 / AC8 judged from the pm's raw evidence; four minor evidence findings, answered in the decision row "PX5 QA 1". AC7 was deleted at spec revision 5; AC9 is the release. Source: `.devrun/px5/qa-1.md`.
- Code review 4 (GLM 5.3 Flash, `r-0387bfdf54c3`, 107.6 minutes, detached copy at `9be25af`, the release and docs commits; run after the metrics below were taken, so it is not in them): `OK`, one major and three minor findings, all on records: the six post-PX5 items had no roadmap disposition (§2.7); this retro gave the roadmap row to the docs commit; §2.17 had no first-pass row from 2026-10-04; `.devrun/px5/progress.md` lacks the §2.4 `anjir context` lines for fix 2, Task 3 and the closing commits. All four answered in the decision row "PX5 code review 4". Source: `.devrun/px5/cr-4.md`.
- Code review 5 (GLM 5.3 Flash, `r-fbff48cf1e1c`, delta with a reading limit, 12.0 minutes, at `2816e54`): `OK`, the four findings resolved, no new finding. Source: `.devrun/px5/cr-5.md`.

## Baseline comparison

- Baseline 713 (`33a5f0c`), plus the two new methods of `tests/test_context.py`: 715 `OK` on python3 and python3.12 at `8218940` (`.devrun/px5/facts/host-fix2-python3*.txt`) and in the QA copy at `dfeab66`.
- Review cost, measured (decision rows): BA round 6 against round 7 with `--safe-mode`: first-request context 40,995 -> 20,163, cache write 66,043 -> 18,296, cache read 207,156 -> 60,973. Plan review 1 (open) against plan review 2 (delta): cache write 134,049 -> 48,185, cache read 527,913 -> 150,142. Code review 2 (open) against code review 3 (delta): cache write 120,235 -> 18,343, cache read 466,269 -> 56,565.
- R8 on a real Atria session: R8a difference 496 tokens (limit 5,120); R8b refresh cost 643 tokens (limit 17,586), handover `accepted`; R8c four variables present.

## Process lessons

- Six blocking BA rounds on one spec. All nine round 5 findings were on text that revision 5 had changed: an open review of a rewritten spec finds new defects each round. The delta rule (§2.19: patch revisions, delta review from round 2 on) closed the spec in two more rounds.
- A spec that needs a real interactive session must name who drives it. R8 gave the observation to QA, but the headless QA seat can neither read `~/.claude/projects` nor drive an interactive session; the pm drove it and QA judged the raw evidence. Source: decision row "PX5 QA 1".
- The auto-mode classifier refused the pm's launch of an agent session ("Create Unsafe Agents"); the user typed the command. A plan that needs such a launch names the user as the one who starts it.
- Refresh relay failure, 13:37 WIB: the private QA tmux server loaded `~/.tmux.conf`; tmux-continuum restored the user's layout inside it and resumed two live Claude sessions as duplicates; the duplicate took over the pm session row, and the relay's liveness check saw the duplicate's socket. Rule: §2.20, `-f /dev/null`. Product-fix candidate, not approved: a re-bind must not take over a row whose registered socket process is alive, or the relay checks the pane's own process. Source: decision row "Refresh relay failure 13:37 WIB".
- Fix runs for code-review findings were recorded in phase `develop`; §2.18 puts them in `code-review`. The pm checks the phase in the command before it starts a fix run.
- No developer brief of PX5 named the `plan-ambiguities.md` entry (`.devrun/px5/briefs/` holds no mention), although §2.18 requires one per developer run and has the pm name it in every developer brief. The pm adds it to the brief and checks for the entry at each task commit.
- The first pass (code review 1) and QA 1 ran on the same model, GLM 5.3 Flash. §2.15(4) asks for a first-pass model other than the developer, code-review and QA models. Cause, from the records: the first pass followed the routing in use since PX3 (first pass GLM, QA Terra; decision rows of 2026-10-01 and 2026-10-02), and QA followed the §2.17 table "from 2026-10-04" (QA GLM), which had no first-pass row; two pm sessions started the two runs, with a refresh between them, and no decision row records a check against §2.15(4). The reasoning of those sessions is not recorded. §2.17 now has a first-pass row from 2026-10-04 (Terra, the standing slot decision of 2026-10-01); a tool guard is FA backlog row 17. Source: `.devrun/px5/cr-4.md` finding 3, `docs/intent/px5.md`.
- `.devrun/px5/progress.md` holds the §2.4 `anjir context` line for Task 1, Task 2 and fix 1 only. The lines for fix 2, Task 3 and the earlier closing commits were not written; the measurement before the release and docs commits was 12% (this session), written to the record afterwards. The pm writes the line before each commit. Source: `.devrun/px5/cr-4.md` finding 4.
- A review of two record commits took 107.6 minutes on GLM 5.3 Flash because the brief left the reading open (the whole roadmap and decision log). A brief for a record review names the diff range as the reading limit.
- An empty Atria session already holds about 30% of its 256,000-token window (R8a: 77,296 tokens). The refresh threshold of 70% leaves about 40 points of working room.

## Plan ambiguities

`.devrun/px5/plan-ambiguities.md` does not exist; no developer run recorded an ambiguity or the word `none`. The checkpoints in `.devrun/px5/progress.md` name no plan ambiguity.

## Seat-run metrics, verbatim

`anjir metrics px5` output (`.devrun/px5/facts/seat-runs.md`), taken 2026-10-04 13:50 WIB. The headings below are part of the output.

# Seat runs: px5

Runs: 37 (open: 0). Projects: 1. First start: 2026-10-03 16:55. Last end: 2026-10-04 13:36. Wall: 1240.6 min. Times: WIB.

## Per phase

| Phase | Runs | Active min | Wall min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | 16 | 52.7 | 975.0 | 10 | 6 | 0 | 0 | 0 | 0 |
| plan | 10 | 78.0 | 96.7 | 8 | 2 | 0 | 0 | 0 | 0 |
| develop | 6 | 45.2 | 109.5 | 6 | 0 | 0 | 0 | 0 | 0 |
| code-review | 3 | 38.2 | 69.3 | 3 | 0 | 0 | 0 | 0 | 0 |
| qa | 2 | 18.0 | 38.2 | 2 | 0 | 0 | 0 | 0 | 0 |
| total | 37 | 232.1 | 1240.6 | 29 | 8 | 0 | 0 | 0 | 0 |

## Per seat and model

| Phase | Seat | Model | Runs | Min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | fabian | claude-opus-5-5 | 7 | 21.4 | 1 | 6 | 0 | 0 | 0 | 0 |
| spec | spec-author | gpt-5.6-terra | 9 | 31.3 | 9 | 0 | 0 | 0 | 0 | 0 |
| plan | plan-author | gpt-5.6-terra | 5 | 18.0 | 5 | 0 | 0 | 0 | 0 | 0 |
| plan | plan-review | claude-opus-5-5 | 3 | 5.5 | 2 | 1 | 0 | 0 | 0 | 0 |
| plan | plan-review | kenari/deepseek-v4-1-flash | 2 | 54.5 | 1 | 1 | 0 | 0 | 0 | 0 |
| develop | developer-routine | kenari/deepseek-v4-1-flash | 6 | 45.2 | 6 | 0 | 0 | 0 | 0 | 0 |
| code-review | code-review | claude-opus-5-5 | 2 | 3.1 | 2 | 0 | 0 | 0 | 0 | 0 |
| code-review | code-review | kenari/glm-5-3-flash | 1 | 35.1 | 1 | 0 | 0 | 0 | 0 | 0 |
| qa | helper | kenari/deepseek-v4-1-flash | 1 | 3.1 | 1 | 0 | 0 | 0 | 0 | 0 |
| qa | luna-maya | kenari/glm-5-3-flash | 1 | 14.9 | 1 | 0 | 0 | 0 | 0 | 0 |

## Runs

| Id | Phase | Seat | Model | Start | End | Min | Exit | Verdict | Verdict line |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| r-3557204d265e | spec | spec-author | gpt-5.6-terra | 2026-10-03 16:55 | 2026-10-03 16:59 | 3.5 | 0 | ok | OK |
| r-386e73bbf970 | spec | fabian | claude-opus-5-5 | 2026-10-03 17:01 | 2026-10-03 17:05 | 3.6 | 0 | blocking | blocking: R5 cannot pass TestRosterExample (banned words "Atria"/"Claude"); the  |
| r-252198719294 | spec | spec-author | gpt-5.6-terra | 2026-10-03 17:21 | 2026-10-03 17:25 | 4.4 | 0 | ok | OK |
| r-c9af18ac9380 | spec | fabian | claude-opus-5-5 | 2026-10-03 17:26 | 2026-10-03 17:29 | 3.5 | 0 | blocking | blocking: R7(b)/AC7 cannot be executed before plan approval (`anjir context` is  |
| r-e9be385d2032 | spec | spec-author | gpt-5.6-terra | 2026-10-03 17:30 | 2026-10-03 17:36 | 5.3 | 0 | ok | OK |
| r-d174160197da | spec | fabian | claude-opus-5-5 | 2026-10-03 18:42 | 2026-10-03 18:46 | 3.6 | 0 | blocking | blocking: R8(b)/AC8 define refresh cost across two transcripts (sender before th |
| r-9a43fc45ff25 | spec | spec-author | gpt-5.6-terra | 2026-10-03 18:48 | 2026-10-03 18:50 | 2.4 | 0 | ok | OK |
| r-f99220dcba58 | spec | spec-author | gpt-5.6-terra | 2026-10-03 18:52 | 2026-10-03 18:54 | 2.3 | 0 | ok | OK |
| r-ef09f78f7c9a | spec | fabian | claude-opus-5-5 | 2026-10-03 18:55 | 2026-10-03 18:59 | 4.2 | 0 | blocking | blocking: R7 has no entry that measures how many tokens Atria accepts, so the pr |
| r-74a99bc72608 | spec | spec-author | gpt-5.6-terra | 2026-10-04 05:32 | 2026-10-04 05:38 | 6.0 | 0 | ok | OK |
| r-65284a78c7e4 | spec | spec-author | gpt-5.6-terra | 2026-10-04 05:39 | 2026-10-04 05:41 | 2.5 | 0 | ok | OK |
| r-7b4a214c6d44 | spec | fabian | claude-opus-5-5 | 2026-10-04 05:42 | 2026-10-04 05:47 | 4.7 | 0 | blocking | blocking: R8b.1 reads `before_used` from the record immediately preceding the to |
| r-a15a5396cdfe | spec | spec-author | gpt-5.6-terra | 2026-10-04 05:48 | 2026-10-04 05:51 | 3.4 | 0 | ok | OK |
| r-73b7ff29c304 | spec | fabian | claude-opus-5-5 | 2026-10-04 08:54 | 2026-10-04 08:55 | 1.5 | 0 | blocking | blocking: R8b.1 (and AC8) select the last real-model assistant usage record befo |
| r-6410b50f3bb2 | spec | spec-author | gpt-5.6-terra | 2026-10-04 08:57 | 2026-10-04 08:58 | 1.5 | 0 | ok | OK |
| r-4ac26ed464c9 | spec | fabian | claude-opus-5-5 | 2026-10-04 09:10 | 2026-10-04 09:10 | 0.4 | 0 | ok | OK |
| r-7c0db2fa1ed4 | plan | plan-author | gpt-5.6-terra | 2026-10-04 09:11 | 2026-10-04 09:16 | 5.1 | 0 | ok | OK |
| r-469743abaa64 | plan | plan-review | kenari/deepseek-v4-1-flash | 2026-10-04 09:17 | 2026-10-04 09:39 | 21.6 | 0 | blocking | blocking: three plan defects make the plan non-executable as written — every foc |
| r-c00c7178f22a | plan | plan-author | gpt-5.6-terra | 2026-10-04 09:40 | 2026-10-04 09:45 | 5.2 | 0 | ok | OK |
| r-1d89c70d29f9 | plan | plan-review | kenari/deepseek-v4-1-flash | 2026-10-04 09:46 | 2026-10-04 10:19 | 32.9 | 0 | ok | OK |
| r-470614d1b77c | plan | plan-author | gpt-5.6-terra | 2026-10-04 10:19 | 2026-10-04 10:23 | 3.5 | 0 | ok | OK |
| r-5f89e5621213 | plan | plan-review | claude-opus-5-5 | 2026-10-04 10:24 | 2026-10-04 10:27 | 3.7 | 0 | blocking | blocking: plan Task 2 does not prove AC6's CLI pass-through (missing §2.3(b) row |
| r-04b74bbb99ef | plan | plan-author | gpt-5.6-terra | 2026-10-04 10:28 | 2026-10-04 10:30 | 1.8 | 0 | ok | OK |
| r-de4ed693f12c | plan | plan-review | claude-opus-5-5 | 2026-10-04 10:42 | 2026-10-04 10:43 | 1.4 | 0 | ok | OK |
| r-6dac52053394 | plan | plan-author | gpt-5.6-terra | 2026-10-04 10:45 | 2026-10-04 10:47 | 2.4 | 0 | ok | OK |
| r-bc9a73ee6d97 | plan | plan-review | claude-opus-5-5 | 2026-10-04 10:48 | 2026-10-04 10:48 | 0.4 | 0 | ok | OK |
| r-2ee68d413fc1 | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-04 10:48 | 2026-10-04 10:59 | 10.9 | 0 | ok | OK |
| r-145e4fd44040 | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-04 11:03 | 2026-10-04 11:17 | 13.7 | 0 | ok | OK |
| r-c061000fcc9f | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-04 11:21 | 2026-10-04 11:26 | 5.4 | 0 | ok | OK |
| r-e43f72eeace0 | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-04 11:30 | 2026-10-04 11:31 | 0.8 | 0 | ok | OK |
| r-f9d36944f4cf | code-review | code-review | kenari/glm-5-3-flash | 2026-10-04 11:33 | 2026-10-04 12:08 | 35.1 | 0 | ok | OK |
| r-e5eeb75d1005 | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-04 12:09 | 2026-10-04 12:17 | 7.8 | 0 | ok | OK |
| r-85207417c4fe | code-review | code-review | claude-opus-5-5 | 2026-10-04 12:27 | 2026-10-04 12:30 | 2.8 | 0 | ok | OK |
| r-2b67c4afa3e2 | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-04 12:31 | 2026-10-04 12:38 | 6.7 | 0 | ok | OK |
| r-cb4d303bb2e9 | code-review | code-review | claude-opus-5-5 | 2026-10-04 12:42 | 2026-10-04 12:43 | 0.3 | 0 | ok | OK |
| r-1c77fd2dfedc | qa | helper | kenari/deepseek-v4-1-flash | 2026-10-04 12:57 | 2026-10-04 13:00 | 3.1 | 0 | ok | OK: setup.sh, procedure.md and dry-check.txt are written under `.devrun/px5/qa/` |
| r-1ea041ef9b3f | qa | luna-maya | kenari/glm-5-3-flash | 2026-10-04 13:21 | 2026-10-04 13:36 | 14.9 | 0 | ok | OK |
