# MP1 retro (pm report, 2026-11-01)

Rules: docs/process.md §2.18.

## Outcome

MP1 lets a sandboxed PM do PM work: it writes its anjir home, commits in the main repository and in worktrees, and writes the Claude Code and zsh temp files it needs (F-V2-2, F-V2-4, F-V2-5). Seat limits are unchanged except the `claude-*-cwd` star; the control directory stays denied; the choice-8 denials stay denied.

Acceptance: QA round 1 Terra `r-ac5a04b0ee58` `OK`, AC1 to AC9 pass, no findings. The real Seatbelt arms rest on the pm's host record `.devrun/mp1/facts/task-cr2/host-proof.txt` (4 run, 0 skipped, under the default and a short temp root; M3.1-M3.3 and D1-D3 fail as they should), because `SandboxExecTest` skips in every seat.

Open, not closed by this retro: the two-PM check C1 to C10 of `.devrun/mp1/facts/verify-v2-multipm.md`, which runs after the merge and the user's install OK (spec, Post-merge check). F-V2-3 stays backlog row 35.

## Seat-run data

`anjir metrics mp1`, taken 2026-11-01 at mp1 `42e7c52` plus the merge of master, verbatim:

# Seat runs: mp1

Runs: 29 (open: 0). Projects: 1. First start: 2026-10-31 17:47. Last end: 2026-11-01 01:44. Wall: 476.6 min. Times: WIB.

## Per phase

| Phase | Runs | Active min | Wall min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | 8 | 56.3 | 346.5 | 1 | 0 | 0 | 7 | 0 | 0 |
| plan | 9 | 133.3 | 273.9 | 1 | 1 | 0 | 7 | 0 | 0 |
| develop | 5 | 100.3 | 139.0 | 0 | 0 | 0 | 5 | 0 | 0 |
| first-pass | 1 | 0.8 | 0.8 | 0 | 0 | 0 | 1 | 0 | 0 |
| code-review | 5 | 33.7 | 49.2 | 1 | 0 | 0 | 4 | 0 | 0 |
| qa | 1 | 4.3 | 4.3 | 0 | 0 | 0 | 1 | 0 | 0 |
| total | 29 | 328.7 | 476.6 | 3 | 1 | 0 | 25 | 0 | 0 |

## Per seat and model

| Phase | Seat | Model | Runs | Min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | fabian | claude-opus-5-5 | 1 | 3.7 | 1 | 0 | 0 | 0 | 0 | 0 |
| spec | fabian | openai/gpt-6.1-sol | 1 | 1.4 | 0 | 0 | 0 | 1 | 0 | 0 |
| spec | helper | zai/glm-5.3 | 3 | 26.4 | 0 | 0 | 0 | 3 | 0 | 0 |
| spec | spec-author | zai/glm-5.3 | 3 | 24.8 | 0 | 0 | 0 | 3 | 0 | 0 |
| plan | developer-standard | kenari/deepseek-v4-1-flash | 1 | 81.5 | 0 | 0 | 0 | 1 | 0 | 0 |
| plan | plan-author | zai/glm-5.3 | 4 | 38.8 | 0 | 0 | 0 | 4 | 0 | 0 |
| plan | plan-review | claude-opus-5-5 | 2 | 9.1 | 1 | 1 | 0 | 0 | 0 | 0 |
| plan | plan-review | openai/gpt-6.1-sol | 2 | 3.9 | 0 | 0 | 0 | 2 | 0 | 0 |
| develop | developer-standard | kenari/deepseek-v4-1-flash | 5 | 100.3 | 0 | 0 | 0 | 5 | 0 | 0 |
| first-pass | code-review | openai/gpt-6-luna | 1 | 0.8 | 0 | 0 | 0 | 1 | 0 | 0 |
| code-review | code-review | claude-opus-5-5 | 1 | 5.6 | 1 | 0 | 0 | 0 | 0 | 0 |
| code-review | code-review | openai/gpt-6.1-sol | 1 | 2.6 | 0 | 0 | 0 | 1 | 0 | 0 |
| code-review | developer-standard | kenari/deepseek-v4-1-flash | 3 | 25.4 | 0 | 0 | 0 | 3 | 0 | 0 |
| qa | luna-maya | openai/gpt-5.6-terra | 1 | 4.3 | 0 | 0 | 0 | 1 | 0 | 0 |

## Runs

| Id | Phase | Seat | Model | Start | End | Min | Exit | Verdict | Verdict line | Override |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| r-dbffbe8e5e64 | spec | helper | zai/glm-5.3 | 2026-10-31 17:47 | 2026-10-31 17:54 | 6.5 | 0 | none |  |  |
| r-cb9cd34e5dd8 | spec | helper | zai/glm-5.3 | 2026-10-31 17:55 | 2026-10-31 18:00 | 5.2 | 0 | none |  |  |
| r-b84874db7dcb | spec | spec-author | zai/glm-5.3 | 2026-10-31 18:05 | 2026-10-31 18:12 | 7.5 | 0 | none |  |  |
| r-d0b798f50b0c | spec | helper | zai/glm-5.3 | 2026-10-31 18:30 | 2026-10-31 18:45 | 14.8 | 0 | none |  |  |
| r-48e19a605f20 | spec | spec-author | zai/glm-5.3 | 2026-10-31 18:46 | 2026-10-31 19:00 | 14.0 | 0 | none |  |  |
| r-6643ee33572d | spec | fabian | claude-opus-5-5 | 2026-10-31 19:15 | 2026-10-31 19:18 | 3.7 | 0 | ok | OK |  |
| r-747b52808581 | plan | plan-author | zai/glm-5.3 | 2026-10-31 19:20 | 2026-10-31 19:38 | 18.2 | 0 | none |  |  |
| r-3c8daf1cbede | plan | plan-review | claude-opus-5-5 | 2026-10-31 19:43 | 2026-10-31 19:48 | 5.1 | 0 | blocking | blocking: Task 3 expects real sandbox-exec passes where a seat gets rc 71, Task  |  |
| r-75e85f78085a | plan | plan-author | zai/glm-5.3 | 2026-10-31 19:49 | 2026-10-31 20:00 | 10.7 | 0 | none |  |  |
| r-10cd27acfc68 | plan | plan-review | claude-opus-5-5 | 2026-10-31 20:04 | 2026-10-31 20:08 | 4.0 | 0 | ok | OK |  |
| r-9811dc886e4c | plan | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-31 20:33 | 2026-10-31 21:54 | 81.5 | 0 | none |  |  |
| r-124528d11eea | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-31 21:56 | 2026-10-31 22:16 | 20.4 | 0 | none |  |  |
| r-84d98d9bdca1 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-31 22:17 | 2026-10-31 22:38 | 20.7 | 0 | none |  |  |
| r-b51e45d26286 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-31 22:39 | 2026-10-31 22:44 | 5.8 | 0 | none |  |  |
| r-5a3f8ccad534 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-31 22:46 | 2026-10-31 23:19 | 33.7 | 0 | none |  |  |
| r-a64a4908facb | spec | spec-author | zai/glm-5.3 | 2026-10-31 23:23 | 2026-10-31 23:26 | 3.3 | 0 | none |  |  |
| r-028e0fa3df2e | spec | fabian | openai/gpt-6.1-sol | 2026-10-31 23:32 | 2026-10-31 23:34 | 1.4 | 0 | none |  |  |
| r-cf35c87e254f | plan | plan-author | zai/glm-5.3 | 2026-10-31 23:35 | 2026-10-31 23:40 | 4.4 | 0 | none |  |  |
| r-853d35431f35 | plan | plan-review | openai/gpt-6.1-sol | 2026-10-31 23:41 | 2026-10-31 23:43 | 2.5 | 0 | none |  |  |
| r-6fe908200ea9 | plan | plan-author | zai/glm-5.3 | 2026-10-31 23:46 | 2026-10-31 23:51 | 5.5 | 0 | none |  |  |
| r-b6a4393536d7 | plan | plan-review | openai/gpt-6.1-sol | 2026-10-31 23:52 | 2026-10-31 23:54 | 1.4 | 0 | none |  |  |
| r-5ab459d5b991 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-31 23:55 | 2026-11-01 00:15 | 19.7 | 0 | none |  |  |
| r-fd7ae3383c99 | first-pass | code-review | openai/gpt-6-luna | 2026-11-01 00:39 | 2026-11-01 00:39 | 0.8 | 0 | none |  |  |
| r-3fca9e0f29aa | code-review | code-review | claude-opus-5-5 | 2026-11-01 00:50 | 2026-11-01 00:56 | 5.6 | 0 | ok | OK |  |
| r-32ed9f482edc | code-review | developer-standard | kenari/deepseek-v4-1-flash | 2026-11-01 00:58 | 2026-11-01 01:17 | 18.9 | 0 | none |  |  |
| r-65fc2d7191b5 | code-review | developer-standard | kenari/deepseek-v4-1-flash | 2026-11-01 01:19 | 2026-11-01 01:25 | 5.5 | 0 | none |  |  |
| r-e1f1d43b2596 | code-review | code-review | openai/gpt-6.1-sol | 2026-11-01 01:27 | 2026-11-01 01:29 | 2.6 | 0 | none |  |  |
| r-fff3ca446a52 | code-review | developer-standard | kenari/deepseek-v4-1-flash | 2026-11-01 01:38 | 2026-11-01 01:39 | 1.1 | 0 | none |  |  |
| r-ac5a04b0ee58 | qa | luna-maya | openai/gpt-5.6-terra | 2026-11-01 01:39 | 2026-11-01 01:44 | 4.3 | 0 | none |  |  |

Refusals: 6

## PF refusals

| Id | Failed checks/reasons |
| --- | --- |
| r-28ecf3b8ed40 | input: input: input: --basis none is not r-<12 hex> or first-of-kind, P3: prompt: P3: harness argv already carries a positional prompt |
| r-c221002f8099 | input: input: input: estimate 100cr is not Npct or Nrp, P2: basis: P2: first-of-kind conflicts with run r-9dd48a8b060d |
| r-0858a9f54b24 | P2: reading: P2: claude/a/1wk is not decision-grade: missing required window, P2: reading: P2: claude/a/5h is not decision-grade: state is unknown, P2: reading: P2: claude/a/5h is not decision-grade: source is -, P2: reading: P2: claude/a/5h is not decision-grade: read_at is missing |
| r-a6b19df3c144 | input: input: input: estimate 100 is not Npct or Nrp |
| r-1e1111b8c919 | P2: basis: P2: basis r-6643ee33572d is not an ended executed run of model openai/gpt-6.1-sol in this project |
| r-7e6598e1db64 | P2: basis: P2: basis r-fd7ae3383c99 is not an ended executed run of model claude-opus-5-5 in this project |

## Unrecorded runs

- Seat `fabian`, `claude-opus-5-5`, phase `spec`, BA round 1, start 2026-10-31 18:22:39, end 18:26:24 (source: the launcher's markers `ba-1.start`, `ba-1.end`), `blocking`. Reason: launched directly after the user's 18:22 WIB waiver of the quota read, so it has no seat-run row; ledger id `subagent-mp1-ba1`, report `.devrun/mp1/facts/ba-1-REVIEW.md`.

Recorded runs with a corrected verdict: the installed 0.27.1 reads no verdict from a Pi JSON stream, so these rows show `none`. The corrected values come from each report's last line and `.devrun/pm/review-rounds.tsv`; the rows are not edited.

- `r-dbffbe8e5e64`: helper, zai/glm-5.3: `none` corrected to `ok`.
- `r-cb9cd34e5dd8`: helper, zai/glm-5.3: `none` corrected to `ok`.
- `r-d0b798f50b0c`: helper, zai/glm-5.3: `none` corrected to `ok`.
- `r-9811dc886e4c`: developer-standard, kenari/deepseek-v4-1-flash: `none` corrected to `ok`.
- `r-028e0fa3df2e`: fabian, openai/gpt-6.1-sol: `none` corrected to `ok`.
- `r-853d35431f35`: plan-review, openai/gpt-6.1-sol: `none` corrected to `blocking`.
- `r-b6a4393536d7`: plan-review, openai/gpt-6.1-sol: `none` corrected to `ok`.
- `r-fd7ae3383c99`: code-review, openai/gpt-6-luna: `none` corrected to `ok`.
- `r-e1f1d43b2596`: code-review, openai/gpt-6.1-sol: `none` corrected to `ok`.
- `r-ac5a04b0ee58`: luna-maya, openai/gpt-5.6-terra: `none` corrected to `ok`.
- `r-7819b8b36d2b`: code-review, openai/gpt-6.1-sol: `none` corrected to `ok`.

## Sources of the §2.22 rows

- Row 142: pi-n1 `.devrun/pi-n1/logs/` K3, K4 and mp1 Task 3 logs (`r-b51e45d26286`), read with the pm's tail tool.
- Row 144: pi-n1 `task11y/mutmut/driver/full6-all.out` and `DONE-t11k4.md`, kept under pi-n1 `.devrun/pi-n1/facts/task-11/t11k4/`.
- Row 145: `.devrun/mp1/facts/gate-2e5491c6c46f-2.txt` (`Ran 1315`, `FAILED (failures=235, errors=24)`), `.devrun/mp1/facts/cr-1-REVIEW.md` finding 1 (the 43-byte limit).
- Row 147: `PF refusals` above (`r-7e6598e1db64`) and the pm's preflight output of 2026-11-01 00:42 to 00:50 WIB (`FAIL rounds: unrecorded review runs`, `FAIL fresh: already exist`).

## Commits

`git log --oneline acac6b8..HEAD --no-merges`, master's QK commits excluded by hand, before this docs commit:

```
42e7c52 docs(reports): the syscall sets are checked against the backend
20a52b3 docs(mp1): code review round 1 decision row
fdb7889 test(sandbox): the worktree test proves pm-worktrees and pm-main-repo
64adca8 fix(sandbox): code review round 1 findings, fixture and report star
2e5491c test(sandbox): the PM temp test owns its roots, non-hex deny arm
63fbcb4 docs(mp1): plan revision 4 approved
1b4fe0c docs(mp1): plan revision 4, the temp test owns its roots
4340a32 docs(mp1): plan design review after the second blocking round
767834d docs(mp1): plan revision 3, follows spec revision 3 on AC4
f19fd1f docs(mp1): spec revision 3 approved by the BA delta
4911473 docs(mp1): spec revision 3, AC4 and the case-blind Mac regex
b7941e2 docs(mp1): the Seatbelt regex ignores case, correct choice 4
470de9f test(sandbox): real sandbox-exec proof of the PM profile
6c40efc fix(sandbox): PM write-list patterns and the lowercase-hex star
2f300ee fix(sandbox): the seat-only exclusions stop applying to PM profiles
c439052 docs(mp1): dry run result
8aa3cdc docs(mp1): plan approved at revision 2
9aad3d7 docs(mp1): plan revision 2 after plan review round 1
7088dff docs(mp1): pm answers to plan review round 1
6bf8f50 docs(mp1): plan revision 1
ec880c4 docs(mp1): spec approved at revision 2, minors go to the plan
464b796 docs(mp1): spec revision 2 after BA round 1
3cd5649 docs(mp1): record note delta review
a5b7e3a docs(mp1): note choice 9 after BA round 1, rerun moves after the merge
4444f3a docs(mp1): spec revision 1
690fe47 docs(mp1): start rows, Atria out of the note review, superpowers pin note
96cba4b docs(mp1): take the design-note review findings
725461b docs(mp1): design note for the sandboxed PM
```

## Review trail

- Note: `r-dbffbe8e5e64` `OK`, delta `r-cb9cd34e5dd8` `OK`, delta `r-d0b798f50b0c` `OK`.
- Spec: BA round 1 `blocking`, round 2 `r-6643ee33572d` `OK` at revision 2, delta `r-028e0fa3df2e` `OK` at revision 3.
- Plan: `r-3c8daf1cbede` `blocking`, `r-10cd27acfc68` `OK` at revision 2, dry run `r-9811dc886e4c` `OK`, `r-853d35431f35` `blocking` (finding 11), §2.2 design review, `r-b6a4393536d7` `OK` at revision 4.
- Code: first pass `r-fd7ae3383c99` `OK`; code review `r-3fca9e0f29aa` `OK` with 6 minors; delta `r-e1f1d43b2596` `OK` with 1 minor; pm finding on grants D2 and D3; all fixed.
- QA: `r-ac5a04b0ee58` `OK`.

Decision rows: the MP1 rows of `docs/decisions.md` from 2026-10-31 and 2026-11-01.

## Baseline comparison

Not applicable: the comparison of §2.18 applies to F12 and F13.

## Process lessons

`docs/process.md` §2.22 rows 142 to 147. The case-blind Seatbelt regex (row 143) cost one spec, one plan and one test revision, because the real sandbox ran only on the host and only after development. The first-pass run read the whole diff in 0.8 minutes and ran no test; the grant gap of row 146 passed it and code review round 1, and only the pm's host mutation found it.

## Plan ambiguities

`.devrun/mp1/plan-ambiguities.md` was not written in this slice; developer reports carry their notes (`.devrun/mp1/facts/task-*/`). The §2.18 entry per developer run was missed.
