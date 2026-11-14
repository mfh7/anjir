# PX4 retro (pm report, 2026-10-03)

Rules: docs/process.md §2.18.

## Outcome

Tasks 1 to 3 and review-fix 1a are complete. Task 1 (`deab35f`) and review-fix 1a (`7cb849d`) were QA-verified at `7cb849d` (AC1-AC5, AC9, AC11). Task 2 released 0.20.4 at `9eaf7fa`. Task 3 (the `docs/process.md` rules and this retro) is the docs commit; QA round 2 verified AC6, AC7, AC8 and AC10 on the Task 3 tree. Suite 712 -> 713 on python3 and python3.12. PR: #23, opened after the docs commit; not merged and not tagged at writing. Source: `.devrun/px4/progress.md`, `.devrun/px4/qa-1.md`, `.devrun/px4/qa-2.md`.

The pm finalization pass of 2026-10-03 22:10 WIB wrote this paragraph, the corrections under "Unrecorded runs", the commit list, the last two "Review trail" items, the last "Process lessons" item, the "Plan ambiguities" item on mutation row 3 and the verbatim metrics section (code review round 3, findings 1 and 3).

## Seat-run data

Recorded runs (seat, model, verdict, minutes), from `.devrun/px4/*.rec`:

| Runs | Seat / model | Verdict | Minutes |
| --- | --- | --- | --- |
| `spec-1`..`spec-8`, `spec-5b` | spec-author / gpt-5.6-terra | ok | 2.8, 5.4, 3.8, 2.9, 2.9, 1.9, 4.3, 2.7, 1.9 |
| `ba-1`..`ba-9` | fabian / claude-opus-5-5 | blocking, ok, ok, blocking, ok, ok, ok, ok, ok | 4.4, 4.5, 2.0, 2.5, 1.8, 1.3, 1.4, 1.4, 1.1 |
| `plan-1b`, `plan-2`, `plan-2b`, `plan-3` | plan-author / gpt-5.6-terra | ok | 6.2, 4.1, 1.9, 1.6 |
| `dry-1`, `dry-2`, `dry-3` | plan-review / kenari/deepseek-v4-1-flash | blocking, blocking, ok | 15.5, 2.3, 1.1 |
| `dev-1` | developer-routine / kenari/deepseek-v4-1-flash | ok | 10.6 |
| `fix-1a` | developer-standard / gpt-5.6-terra | ok | 2.4 |
| `cr-1`, `cr-2` | code-review / kenari/glm-5-3-flash | error, ok | 28.9, 7.4 |
| `qa-1` | luna-maya / kenari/glm-5-3-flash | ok | 15.9 |

## Unrecorded runs

- `plan-1.rec` records no run because the requested log already existed. Source: `.devrun/px4/plan-1.rec`.
- `cr-1` report ends `OK`, but its recorder records `exit=1 verdict=error` after an `ECONNRESET`; it is a corrected/unrecorded code-review result in this retro. Source: `.devrun/px4/cr-1.rec`, `.devrun/px4/cr-1.md`.
- `dev-3.rec` is open at report writing: it has a start record only. Source: `.devrun/px4/dev-3.rec`.
- One PM run failed because it used the wrong `--phase` value; this is a PM run, not a seat-run record. Source: `.devrun/px4/briefs/dev-3.md`.
- Correction (pm, 2026-10-03 22:10 WIB) to the `dev-3` item above: the run is closed. `dev-3` = `r-2f0c29ca6606`, developer-standard / gpt-5.6-terra, exit 0, verdict `ok`, 1.5 minutes. Source: `.devrun/px4/dev-3.rec`.
- Correction (pm, same time): two runs ended after the table above was written and are not in it. `cr-3` = `r-96db01d9c63c`, code-review / kenari/glm-5-3-flash, `ok`, 22.0 minutes; `qa-2` = `r-7c0d92115312`, luna-maya / kenari/glm-5-3-flash, `ok`, 15.0 minutes. Source: `.devrun/px4/cr-3.rec`, `.devrun/px4/qa-2.rec`.
- Correction (pm, same time): the table has no row for `r-23e7b01924dd` (plan-author / gpt-5.6-terra, exit -15, verdict `error`, 0.6 minutes). The pm stopped this run. Source: the verbatim metrics section below.
- One targeted code review of this finalization pass runs after this text is written; its record is `.devrun/px4/cr-4.rec`.

## Commits

- Slice range `5c74453..9eaf7fa` plus the docs commit (the commit that adds this file).
- Records, spec and plan: `9807b20` design note, roadmap row and order decision; `f2a9d75` spec rev 1; `256f91b` incident cause correction and BA round 1 answers; `fdbf8b0` spec rev 2; `c9e2733` BA round 2 answers and backlog row 10; `fd0436a` spec rev 3; `ab3e084` BA round 3 answers; `7a8c6df` spec rev 4; `f5a7d8a` design review and BA round 4 answers; `405d1d1` spec rev 5; `e1e17db` BA round 5 answers; `559106e` spec rev 6; `510801e` BA round 6 answers; `8b03e7a` spec rev 7; `39e98e8` BA round 7 answers; `79bed81` spec rev 8; `fd01a4c` BA round 8 answers; `3366b2e` BA round 9 result; `286a012` plan rev 1; `5b07d1d` plan rev 2; `deb5d91` plan rev 3 and the pm design review of the docs checks.
- `deab35f` Task 1: `tests/support.py` isolates the test environment from the live session; one regression test in `tests/test_support.py`.
- `9eaf7fa` Task 2: release 0.20.4 by `scripts/release.sh`.
- Docs commit, Task 3: `docs/process.md` §2.3 and §2.4, this retro, the roadmap row.
- `7cb849d` contains the PM finding fix: the regression now exports the socket marker and preserves the pinned socket path. Source: `.devrun/px4/progress.md`, `.devrun/px4/briefs/cr-2.md`.

## Review trail

- BA rounds 1–9: round 1 `blocking`; rounds 2–3 `OK`; round 4 `blocking`; rounds 5–9 `OK`. Source: `.devrun/px4/ba-*.rec`, PX4 decision rows.
- Plan review dry runs 1 and 2 were `blocking`; dry run 3 was `OK`. The PM design review selected review reading for the Task 3 prose checks rather than further scanner mutations. Source: `.devrun/px4/dry-*.rec`, `.devrun/px4/facts/dry-1-report.md`, `.devrun/px4/facts/dry-2-report.md`, PX4 decision rows.
- Code review round 1 reported `OK` with one minor: Task 1 mutation-row 3 wording did not match delivered behavior; the absence assertions fail first. Round 2 was `OK`. Source: `.devrun/px4/cr-1.md`, `.devrun/px4/cr-2.md`.
- QA reported `OK` at `7cb849d`; AC6, AC7, AC8, and AC10 were out of scope until the documentation/release tasks. Source: `.devrun/px4/qa-1.md`.
- Code review round 3 (`r-96db01d9c63c`) on the Task 3 working tree: `OK`, one major and three minor findings, all on records: this retro was stale (Outcome, `dev-3`); §2.4 said "each implementation task" where spec R7 also covers review and QA fixes; the verbatim metrics and the full commit list were missing; the roadmap row was not completed. The pm finalization pass fixed all four. Source: `.devrun/px4/cr-3.md`.
- QA round 2 (`r-7c0d92115312`), targeted: `OK` on AC6, AC7, AC8 and AC10, one minor finding: the suite fact logs carry no command header. Source: `.devrun/px4/qa-2.md`.

## Baseline comparison

- QA recorded `Ran 713 tests`, `OK`, exit 0 for both python3 and python3.12 marker-sentinel suite commands; the recorded baseline is 712 plus the one regression test. Source: `.devrun/px4/qa-1.md`.

## Process lessons

- The two blocking plan-review rounds exposed checks that could not prove their stated prose properties; the PM design review retained only presence checks and assigned meaning checks to review reading. Source: `.devrun/px4/facts/dry-1-report.md`, `.devrun/px4/facts/dry-2-report.md`, PX4 decision rows.
- The recorder result and a report verdict can differ; both are retained here for `cr-1`. Source: `.devrun/px4/cr-1.rec`, `.devrun/px4/cr-1.md`.
- The suite fact logs under `.devrun/px4/facts/` hold the output and the exit status but not the command that produced them, so a reader cannot tell a plain run from an `env -i` run from the file alone. A fact log starts with its command line. Source: `.devrun/px4/qa-2.md`.
- The developer wrote this retro before Task 2 and its own run were closed, so it was stale at review. The retro is written after the last task's run record is closed. Source: `.devrun/px4/cr-3.md` finding 1.

## Plan ambiguities

Task 3 documentation work: none recorded by this developer run.

- Plan rev 3, Task 1 mutation row 3: the expected-failure wording does not match the delivered test, because the absence assertions fail first. The mutation is still killed. No plan revision; recorded here. Source: `.devrun/px4/cr-1.md`.

## Seat-run metrics, verbatim

`anjir metrics px4` output (`.devrun/px4/facts/seat-runs.md`), taken 2026-10-03 22:10 WIB, before code review round 4. The headings below are part of the output.

# Seat runs: px4

Runs: 34 (open: 0). Projects: 1. First start: 2026-10-03 16:35. Last end: 2026-10-03 22:01. Wall: 326.0 min. Times: WIB.

## Per phase

| Phase | Runs | Active min | Wall min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | 18 | 49.0 | 160.0 | 16 | 2 | 0 | 0 | 0 | 0 |
| plan | 8 | 33.3 | 41.6 | 5 | 2 | 0 | 0 | 1 | 0 |
| develop | 3 | 14.5 | 74.7 | 3 | 0 | 0 | 0 | 0 | 0 |
| code-review | 3 | 58.2 | 84.7 | 2 | 0 | 0 | 0 | 1 | 0 |
| qa | 2 | 31.0 | 41.5 | 2 | 0 | 0 | 0 | 0 | 0 |
| total | 34 | 163.5 | 326.0 | 28 | 4 | 0 | 0 | 2 | 0 |

## Per seat and model

| Phase | Seat | Model | Runs | Min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | fabian | claude-opus-5-5 | 9 | 20.4 | 7 | 2 | 0 | 0 | 0 | 0 |
| spec | spec-author | gpt-5.6-terra | 9 | 28.6 | 9 | 0 | 0 | 0 | 0 | 0 |
| plan | plan-author | gpt-5.6-terra | 5 | 14.4 | 4 | 0 | 0 | 0 | 1 | 0 |
| plan | plan-review | kenari/deepseek-v4-1-flash | 3 | 18.9 | 1 | 2 | 0 | 0 | 0 | 0 |
| develop | developer-routine | kenari/deepseek-v4-1-flash | 1 | 10.6 | 1 | 0 | 0 | 0 | 0 | 0 |
| develop | developer-standard | gpt-5.6-terra | 2 | 3.9 | 2 | 0 | 0 | 0 | 0 | 0 |
| code-review | code-review | kenari/glm-5-3-flash | 3 | 58.2 | 2 | 0 | 0 | 0 | 1 | 0 |
| qa | luna-maya | kenari/glm-5-3-flash | 2 | 31.0 | 2 | 0 | 0 | 0 | 0 | 0 |

## Runs

| Id | Phase | Seat | Model | Start | End | Min | Exit | Verdict | Verdict line |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| r-f9cf6763a159 | spec | spec-author | gpt-5.6-terra | 2026-10-03 16:35 | 2026-10-03 16:38 | 2.8 | 0 | ok | OK |
| r-1c815b0a9d4f | spec | fabian | claude-opus-5-5 | 2026-10-03 16:48 | 2026-10-03 16:53 | 4.4 | 0 | blocking | blocking: R6/AC5/AC6 remove the `env -u` protection from PX4's own pre-fix runs  |
| r-59e70cb35091 | spec | spec-author | gpt-5.6-terra | 2026-10-03 17:01 | 2026-10-03 17:06 | 5.4 | 0 | ok | OK |
| r-ca1a038eb53f | spec | fabian | claude-opus-5-5 | 2026-10-03 17:07 | 2026-10-03 17:12 | 4.5 | 0 | ok | OK |
| r-a6e4f535e466 | spec | spec-author | gpt-5.6-terra | 2026-10-03 17:15 | 2026-10-03 17:19 | 3.8 | 0 | ok | OK |
| r-9e1333f8a669 | spec | fabian | claude-opus-5-5 | 2026-10-03 17:20 | 2026-10-03 17:22 | 2.0 | 0 | ok | OK |
| r-c3825f25ed5d | spec | spec-author | gpt-5.6-terra | 2026-10-03 17:23 | 2026-10-03 17:26 | 2.9 | 0 | ok | OK |
| r-379d070d552d | spec | fabian | claude-opus-5-5 | 2026-10-03 18:42 | 2026-10-03 18:45 | 2.5 | 0 | blocking | blocking: R8/R6/AC10 make a sentinel-prefixed run the only durable non-`env -i`  |
| r-1166978e480d | spec | spec-author | gpt-5.6-terra | 2026-10-03 18:47 | 2026-10-03 18:50 | 2.9 | 0 | ok | OK |
| r-000b83e05c55 | spec | spec-author | gpt-5.6-terra | 2026-10-03 18:52 | 2026-10-03 18:53 | 1.9 | 0 | ok | OK |
| r-9b9cf7331d44 | spec | fabian | claude-opus-5-5 | 2026-10-03 18:54 | 2026-10-03 18:56 | 1.8 | 0 | ok | OK |
| r-b49d9260cb11 | spec | spec-author | gpt-5.6-terra | 2026-10-03 18:57 | 2026-10-03 19:01 | 4.3 | 0 | ok | OK |
| r-7f8075ad0229 | spec | fabian | claude-opus-5-5 | 2026-10-03 19:02 | 2026-10-03 19:03 | 1.3 | 0 | ok | OK |
| r-ba82543d8ff9 | spec | spec-author | gpt-5.6-terra | 2026-10-03 19:03 | 2026-10-03 19:06 | 2.7 | 0 | ok | OK |
| r-15c02aa1572a | spec | fabian | claude-opus-5-5 | 2026-10-03 19:07 | 2026-10-03 19:08 | 1.4 | 0 | ok | OK |
| r-f6148aae4b8b | spec | spec-author | gpt-5.6-terra | 2026-10-03 19:09 | 2026-10-03 19:10 | 1.9 | 0 | ok | OK |
| r-53ce202ca1c9 | spec | fabian | claude-opus-5-5 | 2026-10-03 19:12 | 2026-10-03 19:13 | 1.4 | 0 | ok | OK |
| r-059b712ae4b8 | spec | fabian | claude-opus-5-5 | 2026-10-03 19:14 | 2026-10-03 19:15 | 1.1 | 0 | ok | OK |
| r-23e7b01924dd | plan | plan-author | gpt-5.6-terra | 2026-10-03 19:33 | 2026-10-03 19:34 | 0.6 | -15 | error | OK |
| r-29973812db15 | plan | plan-author | gpt-5.6-terra | 2026-10-03 19:35 | 2026-10-03 19:41 | 6.2 | 0 | ok | OK |
| r-db7adb119d6a | plan | plan-review | kenari/deepseek-v4-1-flash | 2026-10-03 19:44 | 2026-10-03 19:59 | 15.5 | 0 | blocking | blocking: Task 3 Step 3's negative check cannot fail — the escaped alternation i |
| r-8811c38e5410 | plan | plan-author | gpt-5.6-terra | 2026-10-03 20:01 | 2026-10-03 20:05 | 4.1 | 0 | ok | OK |
| r-82e109570991 | plan | plan-author | gpt-5.6-terra | 2026-10-03 20:06 | 2026-10-03 20:08 | 1.9 | 0 | ok | OK |
| r-20b2c2d93d3e | plan | plan-review | kenari/deepseek-v4-1-flash | 2026-10-03 20:08 | 2026-10-03 20:11 | 2.3 | 0 | blocking | blocking: Task 3 Step 4's `process-order` awk check cannot pass — its section-st |
| r-c8f927bdcb45 | plan | plan-author | gpt-5.6-terra | 2026-10-03 20:12 | 2026-10-03 20:13 | 1.6 | 0 | ok | OK |
| r-176041168307 | plan | plan-review | kenari/deepseek-v4-1-flash | 2026-10-03 20:13 | 2026-10-03 20:15 | 1.1 | 0 | ok | OK |
| r-58e0f835329a | develop | developer-routine | kenari/deepseek-v4-1-flash | 2026-10-03 20:21 | 2026-10-03 20:31 | 10.6 | 0 | ok | OK |
| r-466143ae6a4c | code-review | code-review | kenari/glm-5-3-flash | 2026-10-03 20:37 | 2026-10-03 21:06 | 28.9 | 1 | error | OK |
| r-b778fcb91b48 | develop | developer-standard | gpt-5.6-terra | 2026-10-03 21:07 | 2026-10-03 21:09 | 2.4 | 0 | ok | OK |
| r-8d969c1a499d | qa | luna-maya | kenari/glm-5-3-flash | 2026-10-03 21:13 | 2026-10-03 21:29 | 15.9 | 0 | ok | OK |
| r-933b4393400a | code-review | code-review | kenari/glm-5-3-flash | 2026-10-03 21:13 | 2026-10-03 21:20 | 7.4 | 0 | ok | OK |
| r-2f0c29ca6606 | develop | developer-standard | gpt-5.6-terra | 2026-10-03 21:34 | 2026-10-03 21:35 | 1.5 | 0 | ok | OK |
| r-7c0d92115312 | qa | luna-maya | kenari/glm-5-3-flash | 2026-10-03 21:39 | 2026-10-03 21:55 | 15.0 | 0 | ok | OK |
| r-96db01d9c63c | code-review | code-review | kenari/glm-5-3-flash | 2026-10-03 21:39 | 2026-10-03 22:01 | 22.0 | 0 | ok | OK |
