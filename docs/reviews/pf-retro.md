# PF retro (pm report, 2026-10-28)

Rules: docs/process.md §2.18.

## Outcome

PF moves the pm's repeated launch mistakes into `anjir seat-run`: every launch carries `--brief`, `--head`, `--estimate` and `--basis`, and the PX8 runner evaluates input, P1 (final TMPDIR outside every git tree, literal brief lint), P2 (quota fit from `scripts/capacity.sh --machine` plus a basis run) and P3 (byte-equal stored brief, HEAD, closed headless argv, runner-owned harness input) before it spawns a child. A refusal is one ended `kind=refusal` row with its reasons; nothing overrides PF. P4 (computed containment) and `anjir seat-run-check` ship inactive (`PX8_PF_CONTAINMENT_V1 = False`). Master `b8e7610` (PX8 0.25.0) was merged into pf as `70d4fae` in the Claude cloud lane (user 2026-10-27 19:58 WIB), with fixes F-M1..F-M5 (decision rows of 2026-10-28). Release 0.26.0 by `release.sh 0.26.0 PF`.

Acceptance: final gates at `7b1d3e6` passed on Mac and VPS, 1255 tests (decision row "PF release scope"). AC16 passed on both hosts: real reader rows, then one real-reader accept/refuse seat-run pair per host (`docs/evidence/pf/capacity-integration.md`; Sol QA r2 `OK`, `.devrun/pf/facts/qa/qa-ev2-sol.md`). Release gates at the release commit: see the PR body and `.devrun/pf/facts/qa/release.md`.

Open, not closed by this retro: AC15 (P4 activation on the merged PX8 runner and selector; user 2026-10-28 05:07 WIB "AC16 dulu, AC15 nanti (Recommended)", roadmap backlog row 31), so the manual containment check of `docs/process.md` §2.6 stays mandatory; no Claude seat run on account `b` (decision row "PF master integration", A2); the AC16 reader limits (claude lane not readable from a copied-file disposable home on either host, no kenari or zai key on the VPS); the five foreign fixture rows in the served ledger (below).

## Seat-run data

`anjir metrics pf`, taken 2026-10-28 at pf `511f936`, verbatim:

# Seat runs: pf

Runs: 61 (open: 1). Projects: 3. First start: 2023-11-15 05:00. Last end: 2026-10-28 11:41. Wall: 1552721.4 min. Times: WIB.

## Per phase

| Phase | Runs | Active min | Wall min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | 16 | 72.6 | 335.7 | 0 | 0 | 0 | 16 | 0 | 0 |
| plan | 9 | 187.1 | 2230.2 | 0 | 0 | 0 | 9 | 0 | 0 |
| develop | 16 | 977.4 | 1541112.5 | 4 | 0 | 0 | 11 | 0 | 1 |
| first-pass | 2 | 3.6 | 4.6 | 0 | 0 | 0 | 2 | 0 | 0 |
| code-review | 9 | 64.0 | 12889.7 | 0 | 0 | 0 | 9 | 0 | 0 |
| qa | 9 | 79.5 | 11778.9 | 0 | 0 | 0 | 9 | 0 | 0 |
| total | 61 | 1324.9 | 1552721.4 | 4 | 0 | 0 | 56 | 0 | 1 |

## Per seat and model

| Phase | Seat | Model | Runs | Min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | fabian | kenari/kimi-k3 | 4 | 34.1 | 0 | 0 | 0 | 4 | 0 | 0 |
| spec | helper | openai/gpt-6.1-sol | 8 | 24.0 | 0 | 0 | 0 | 8 | 0 | 0 |
| spec | spec-author | openai/gpt-6.1-sol | 4 | 14.4 | 0 | 0 | 0 | 4 | 0 | 0 |
| plan | developer-standard | kenari/deepseek-v4-1-flash | 4 | 155.0 | 0 | 0 | 0 | 4 | 0 | 0 |
| plan | helper | zai/glm-5.3-flash | 2 | 12.7 | 0 | 0 | 0 | 2 | 0 | 0 |
| plan | plan-author | openai/gpt-6.1-sol | 2 | 22.6 | 0 | 0 | 0 | 2 | 0 | 0 |
| plan | plan-review | kenari/kimi-k3 | 1 | 28.8 | 0 | 0 | 0 | 1 | 0 | 0 |
| develop | developer | m1 | 2 | 0.7 | 2 | 0 | 0 | 0 | 0 | 0 |
| develop | developer | m9 | 1 | 0.0 | 0 | 0 | 0 | 0 | 0 | 1 |
| develop | developer | mt | 2 | 3.3 | 2 | 0 | 0 | 0 | 0 | 0 |
| develop | developer-standard | kenari/deepseek-v4-1-flash | 11 | 975.2 | 0 | 0 | 0 | 11 | 0 | 0 |
| first-pass | code-review | openai/gpt-5.6-terra | 1 | 2.8 | 0 | 0 | 0 | 1 | 0 | 0 |
| first-pass | code-review | openai/gpt-6-luna | 1 | 0.8 | 0 | 0 | 0 | 1 | 0 | 0 |
| code-review | code-review | kenari/kimi-k3 | 1 | 8.3 | 0 | 0 | 0 | 1 | 0 | 0 |
| code-review | code-review | openai/gpt-6.1-sol | 7 | 43.7 | 0 | 0 | 0 | 7 | 0 | 0 |
| code-review | developer-standard | openai/gpt-5.6-terra | 1 | 12.0 | 0 | 0 | 0 | 1 | 0 | 0 |
| qa | developer-standard | kenari/deepseek-v4-1-flash | 1 | 6.7 | 0 | 0 | 0 | 1 | 0 | 0 |
| qa | luna-maya | openai/gpt-6-astra | 4 | 36.8 | 0 | 0 | 0 | 4 | 0 | 0 |
| qa | luna-maya | openai/gpt-6.1-sol | 4 | 36.0 | 0 | 0 | 0 | 4 | 0 | 0 |

## Runs

| Id | Phase | Seat | Model | Start | End | Min | Exit | Verdict | Verdict line | Override |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| r-00000000good | develop | developer | m1 | 2023-11-15 05:00 | 2023-11-15 05:00 | 0.2 | 0 | ok | ok |  |
| r-00000000open | develop | developer | m9 | 2023-11-15 05:00 | — | — | — | open |  |  |
| r-00000000prj2 | develop | developer | m1 | 2023-11-15 05:00 | 2023-11-15 05:00 | 0.5 | 0 | ok | ok |  |
| r-00000000tieA | develop | developer | mt | 2023-11-15 05:08 | 2023-11-15 05:10 | 1.7 | 0 | ok | ok |  |
| r-00000000tieB | develop | developer | mt | 2023-11-15 05:08 | 2023-11-15 05:10 | 1.7 | 0 | ok | ok |  |
| r-fd221d486744 | spec | helper | openai/gpt-6.1-sol | 2026-10-18 16:20 | 2026-10-18 16:23 | 3.1 | 0 | none |  |  |
| r-81b54abdc5cf | spec | helper | openai/gpt-6.1-sol | 2026-10-18 16:24 | 2026-10-18 16:27 | 2.9 | 0 | none |  |  |
| r-da80db110c9a | spec | helper | openai/gpt-6.1-sol | 2026-10-18 16:30 | 2026-10-18 16:33 | 3.6 | 0 | none |  |  |
| r-1f45349d96f2 | spec | helper | openai/gpt-6.1-sol | 2026-10-18 16:58 | 2026-10-18 17:02 | 3.6 | 0 | none |  |  |
| r-d65f39d5ad4d | spec | helper | openai/gpt-6.1-sol | 2026-10-18 17:03 | 2026-10-18 17:07 | 3.7 | 0 | none |  |  |
| r-7e93781218a7 | spec | helper | openai/gpt-6.1-sol | 2026-10-18 17:08 | 2026-10-18 17:11 | 2.5 | 0 | none |  |  |
| r-9165e79f220d | spec | helper | openai/gpt-6.1-sol | 2026-10-18 17:12 | 2026-10-18 17:14 | 2.5 | 0 | none |  |  |
| r-7d6bb574cdf2 | spec | helper | openai/gpt-6.1-sol | 2026-10-18 17:15 | 2026-10-18 17:17 | 2.1 | 0 | none |  |  |
| r-d657b77983ff | plan | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 20:17 | 2026-10-18 21:07 | 49.4 | 0 | none |  |  |
| r-badbf34df908 | spec | spec-author | openai/gpt-6.1-sol | 2026-10-18 20:40 | 2026-10-18 20:48 | 8.8 | 0 | none |  |  |
| r-6740d374d08e | spec | fabian | kenari/kimi-k3 | 2026-10-18 20:57 | 2026-10-18 21:20 | 22.8 | 0 | none |  |  |
| r-4b5726cd4e0f | plan | helper | zai/glm-5.3-flash | 2026-10-18 21:17 | 2026-10-18 21:19 | 1.5 | 0 | none |  |  |
| r-7558072489ef | plan | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 21:19 | 2026-10-18 21:46 | 26.8 | 0 | none |  |  |
| r-f9dd371b7b9b | spec | spec-author | openai/gpt-6.1-sol | 2026-10-18 21:25 | 2026-10-18 21:29 | 3.4 | 0 | none |  |  |
| r-1d10ace47dac | spec | fabian | kenari/kimi-k3 | 2026-10-18 21:30 | 2026-10-18 21:37 | 7.2 | 0 | none |  |  |
| r-f999f805b130 | spec | spec-author | openai/gpt-6.1-sol | 2026-10-18 21:38 | 2026-10-18 21:39 | 1.1 | 0 | none |  |  |
| r-cd7e5310c60a | spec | fabian | kenari/kimi-k3 | 2026-10-18 21:40 | 2026-10-18 21:41 | 1.0 | 0 | none |  |  |
| r-87d9d5d9c51c | plan | plan-author | openai/gpt-6.1-sol | 2026-10-18 21:42 | 2026-10-18 21:48 | 5.5 | 0 | none |  |  |
| r-8e266a64a1db | spec | spec-author | openai/gpt-6.1-sol | 2026-10-18 21:50 | 2026-10-18 21:51 | 1.1 | 0 | none |  |  |
| r-66af58271a5b | spec | fabian | kenari/kimi-k3 | 2026-10-18 21:52 | 2026-10-18 21:55 | 3.1 | 0 | none |  |  |
| r-b19e45eb2bab | plan | plan-author | openai/gpt-6.1-sol | 2026-10-18 21:56 | 2026-10-18 22:13 | 17.1 | 0 | none |  |  |
| r-6830d7ead281 | plan | plan-review | kenari/kimi-k3 | 2026-10-18 22:15 | 2026-10-18 22:43 | 28.8 | 0 | none |  |  |
| r-822ca01f2455 | plan | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 22:15 | 2026-10-18 23:13 | 57.9 | 0 | none |  |  |
| r-d7e47fec0b56 | plan | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 23:18 | 2026-10-18 23:39 | 20.8 | 0 | none |  |  |
| r-daf116c15791 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-19 05:02 | 2026-10-19 05:46 | 44.8 | 0 | none |  |  |
| r-fb0190d76693 | code-review | code-review | kenari/kimi-k3 | 2026-10-19 05:53 | 2026-10-19 06:01 | 8.3 | 0 | none |  |  |
| r-34f25694068d | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-19 06:02 | 2026-10-19 06:39 | 36.5 | 0 | none |  |  |
| r-137a55322f4a | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-19 06:50 | 2026-10-19 07:46 | 56.5 | 0 | none |  |  |
| r-dd3487fe8865 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-19 07:52 | 2026-10-19 09:19 | 86.5 | 0 | none |  |  |
| r-64131fa593e4 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-19 09:25 | 2026-10-19 10:42 | 77.0 | 0 | none |  |  |
| r-e0c1a5f14c3b | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-19 10:47 | 2026-10-19 12:38 | 110.8 | 0 | none |  |  |
| r-7f5311ae2565 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-19 14:34 | 2026-10-19 19:31 | 297.6 | 0 | none |  |  |
| r-df299c81570b | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-19 19:43 | 2026-10-19 19:58 | 15.1 | 0 | none |  |  |
| r-c1be6ed0a67e | first-pass | code-review | openai/gpt-6-luna | 2026-10-20 04:35 | 2026-10-20 04:36 | 0.8 | 0 | none |  |  |
| r-fd8f57d329a7 | first-pass | code-review | openai/gpt-5.6-terra | 2026-10-20 04:37 | 2026-10-20 04:40 | 2.8 | 0 | none |  |  |
| r-65060d55f67e | code-review | code-review | openai/gpt-6.1-sol | 2026-10-20 04:41 | 2026-10-20 04:51 | 10.1 | 0 | none |  |  |
| r-30ccbfcdb638 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-20 04:54 | 2026-10-20 06:39 | 104.5 | 0 | none |  |  |
| r-ab0a0b641258 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-20 06:45 | 2026-10-20 06:55 | 10.2 | 0 | none |  |  |
| r-703a5ca3c33c | qa | luna-maya | openai/gpt-6-astra | 2026-10-20 07:22 | 2026-10-20 07:32 | 10.2 | 0 | none |  |  |
| r-8e32a3b2b84f | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-20 07:22 | 2026-10-20 08:18 | 55.9 | 0 | none |  |  |
| r-d9b869bf01e1 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-20 08:42 | 2026-10-20 10:12 | 90.0 | 0 | none |  |  |
| r-9be84713adb6 | plan | helper | zai/glm-5.3-flash | 2026-10-20 09:16 | 2026-10-20 09:28 | 11.2 | 0 | none |  |  |
| r-27965c6b9058 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-20 10:44 | 2026-10-20 10:52 | 7.5 | 0 | none |  |  |
| r-1fc2edc7fd8d | qa | luna-maya | openai/gpt-6-astra | 2026-10-20 10:53 | 2026-10-20 11:02 | 8.3 | 0 | none |  |  |
| r-21137c6a7535 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-28 03:36 | 2026-10-28 03:40 | 3.9 | 0 | none |  |  |
| r-51760f45bf71 | qa | luna-maya | openai/gpt-6-astra | 2026-10-28 03:36 | 2026-10-28 03:43 | 6.1 | 0 | none |  |  |
| r-65543f915c16 | qa | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-28 03:46 | 2026-10-28 03:53 | 6.7 | 0 | none |  |  |
| r-56c29c61c6a1 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-28 03:54 | 2026-10-28 04:01 | 6.4 | 0 | none |  |  |
| r-a1f9a05e14c4 | code-review | developer-standard | openai/gpt-5.6-terra | 2026-10-28 04:21 | 2026-10-28 04:33 | 12.0 | 0 | none |  |  |
| r-eafaff9864e2 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-28 04:35 | 2026-10-28 04:39 | 4.1 | 0 | none |  |  |
| r-5f660083aacd | code-review | code-review | openai/gpt-6.1-sol | 2026-10-28 04:41 | 2026-10-28 04:42 | 1.5 | 0 | none |  |  |
| r-5267ac19d9de | qa | luna-maya | openai/gpt-6-astra | 2026-10-28 05:19 | 2026-10-28 05:31 | 12.2 | 0 | none |  |  |
| r-e2550c3e8102 | qa | luna-maya | openai/gpt-6.1-sol | 2026-10-28 06:36 | 2026-10-28 06:55 | 19.2 | 0 | none |  |  |
| r-27b604edce63 | qa | luna-maya | openai/gpt-6.1-sol | 2026-10-28 10:58 | 2026-10-28 11:12 | 13.7 | 0 | none |  |  |
| r-e982c6d3089d | qa | luna-maya | openai/gpt-6.1-sol | 2026-10-28 11:36 | 2026-10-28 11:38 | 1.9 | 0 | none |  |  |
| r-4137784ccfdd | qa | luna-maya | openai/gpt-6.1-sol | 2026-10-28 11:40 | 2026-10-28 11:41 | 1.2 | 0 | none |  |  |

## Unrecorded runs

Foreign rows in the report: `r-00000000good`, `r-00000000open`, `r-00000000prj2`, `r-00000000tieA` and `r-00000000tieB` (develop, seat `developer`, models `m1`, `m9`, `mt`, started 2023-11-15) are test-fixture rows, not PF seat runs. They come from three projects ("Projects: 3") and set the header's first start, the Wall (1552721.4 min) and the develop Wall; `r-00000000open` is the report's one open row. How they reached the served ledger was not verified in this slice; rows are never edited (§2.18).

Corrected verdicts: the recorder stored verdict `none` for these runs; the pm review-round ledger `.devrun/pm/review-rounds.tsv` (columns epoch, run, slice, component, verdict, note) holds the verdict judged from the run's report. Verdicts of the earlier PF review runs (design reviews 1-8, BA rounds, plan reviews, code review, QA) are in their `docs/decisions.md` rows of 2026-10-18 to 2026-10-20 and in `docs/evidence/pf/`.

| Run | Recorded verdict | Corrected verdict | Component | Source note |
| --- | --- | --- | --- | --- |
| r-21137c6a7535 | none | ok | pf-merge | targeted non-Claude re-review of F-M4 (§2.5 row 4) |
| r-51760f45bf71 | none | ok | pf-merge | targeted QA of the kept-area contract at `7d39beb` (§2.5 row 2) |
| r-56c29c61c6a1 | none | ok | pf-merge | delta review `7d39beb..18b9b3b` |
| r-eafaff9864e2 | none | ok | pf-merge | delta review `18b9b3b..e22c3aa` (F-M5) |
| r-5f660083aacd | none | ok | pf-merge | delta review `e22c3aa..7b1d3e6` |
| r-5267ac19d9de | none | blocking | pf-ac16-driver | QA driver r1: stub only (two brief faults) |
| r-e2550c3e8102 | none | ok | pf-ac16-driver | QA driver r2 written (author run; review blocked it, next row) |
| r-27b604edce63 | none | ok | pf-ac16-driver | QA driver fix r3: B1, M3-M6 fixed |
| r-e982c6d3089d | none | blocking | pf-ac16-evidence | QA inspection r1: Q1, Q2 blocking; Q3, Q4 minor |
| r-4137784ccfdd | none | ok | pf-ac16-evidence | delta QA r2: Q1-Q4 resolved, no new finding |

Runs started without the recorder (Claude cloud lane, decision row "Claude cloud lane pilot"). Source: the cloud run ledger `~/work/worktrees/anjir/px8/.devrun/px8/facts/cloud/runs.tsv` (start epoch, shown in WIB; the ledger keeps no end time) and the review-round ledger.

| Seat | Model | Phase | Start | End | Session | Reason |
| --- | --- | --- | --- | --- | --- | --- |
| developer | Claude cloud Sonnet | develop (merge) | 2026-10-27 22:40 | not recorded | session_01LQikECPvGgCRJ8ShhtUaux | cloud lane; merge of master `b8e7610` |
| developer | Claude cloud Sonnet | code-review (fix F-M1) | 2026-10-28 01:21 | not recorded | session_01LQikEAbcBAJX5wTXrH99e3 | cloud lane |
| code-review | Claude cloud Opus | code-review | 2026-10-28 01:47 | not recorded | session_01LQikEAAWJw3Fm1xC9fFhdh | cloud lane; verdict blocking |
| developer | Claude cloud Sonnet | code-review (fix F-M2) | 2026-10-28 02:05 | not recorded | session_01LQikEAXcaBA5jSAh5utFMX | cloud lane |
| code-review | Claude cloud Opus | code-review | 2026-10-28 02:23 | not recorded | session_01LQikEAWKvjMNGEjEtQYiog | cloud lane; verdict ok |
| developer | Claude cloud Sonnet | code-review (fix F-M3) | 2026-10-28 02:34 | not recorded | session_01LQikEC4HKMXaYzs2hcobTt | cloud lane |
| code-review | Claude cloud Opus | code-review | 2026-10-28 02:54 | not recorded | session_01LQikEAnmdpE1PTBjSvck7S | cloud lane; verdict ok |
| developer | Claude cloud Sonnet | code-review (fix F-M4) | 2026-10-28 03:06 | not recorded | session_01LQikEDo6ZokgByA2DEg2Ro | cloud lane |
| code-review | Claude cloud Opus | code-review | 2026-10-28 03:20 | not recorded | session_01LQikED2WBqRQHAXaeZsvQG | cloud lane; verdict ok |
| code-review | Claude cloud Opus | qa (driver review r2) | 2026-10-28 07:40 | not recorded | session_01LQikEDBr1nEJ15hSgHh8TA | cloud lane; verdict blocking |
| code-review | Claude cloud Opus | qa (driver review r3) | 2026-10-28 11:16 | not recorded | session_01LQikEE9F2D1aapA6fiiNaV | cloud lane; verdict ok |
| code-review | Claude cloud Opus | qa (driver review r3, duplicate) | 2026-10-28 11:16 | not recorded | not recorded (branch `claude/pf-a16fix-review-ynwcd6`) | duplicate session from the first tmux launch; verdict ok with N1 minor |

## Commits

`git log --reverse --no-merges --format='%h %ad %s' --date=format:%Y-%m-%d origin/master..HEAD` (pf commits not on master; merge `70d4fae` excluded), plus the release commit and this documentation commit:

```
946d698 2026-10-18 docs(pf): intent and design note draft rev 1; decision row (user 15:47-16:05)
86bf16b 2026-10-18 docs(pf): capacity.sh --machine is the user's work
7489e52 2026-10-18 docs(roadmap): backlog row 30 anjir self-contained (user OK 16:10)
92807b1 2026-10-18 docs(pf): spike C1 result; seats without Claude (user 16:18)
1002d65 2026-10-18 docs(pf): design note revision 2 (answers Sol round 1), review record, decision row
858bf70 2026-10-18 docs(pf): design note revision 3 (PF is the launcher), round 2 record, decision row
b72d1bc 2026-10-18 docs(pf): C1 replay result on 44 briefs
b69c1a7 2026-10-18 docs(pf): design review round 3 record (Sol, blocking)
a4214a8 2026-10-18 docs(pf): design note revision 4 (checks inside anjir seat-run), user words 16:52-16:57, debt recorded
d7b7b23 2026-10-18 docs(pf): design note revision 5 (answers Sol round 4), round 4 record, decision row
1eb04a8 2026-10-18 docs(pf): design note revision 6 (answers Sol round 5), round 5 record, decision row
c205ba6 2026-10-18 docs(pf): design note revision 7 (answers Sol round 6), round 6 record, decision row
a0bbcb9 2026-10-18 docs(pf): design note revision 8 (answers Sol round 7), round 7 record, decision row
0943d34 2026-10-18 docs(pf): design note review round 8 OK (Sol), minor fixed, decision row
9f5c938 2026-10-18 docs(pf): user 17:31, context threshold as first item of the owed rule review
de3939d 2026-10-18 docs(pf): rule review, which pm rules a script can check (owed to the user since 16:57)
4ace0af 2026-10-18 docs(pf): rule review C10, stop hook against routing questions (user 19:42)
4d8de51 2026-10-18 docs(pf): rule review C11, Bash file-write guard (rule 55)
16fdfde 2026-10-18 docs(pf): decision row, capacity.sh --machine open points answered for P2
8d76ded 2026-10-18 docs(pf): decision row point 5 corrected from a live probe (no opus/sonnet windows)
9fa8352 2026-10-18 docs(pf): decision row, account a read with CLAUDE_CONFIG_DIR unset (probe)
4bda9fe 2026-10-18 docs(pf): D3 corrected (user 20:38): PF spec runs in parallel with capacity.sh --machine
dc2e773 2026-10-18 docs(pf): spec revision 1 (Sol)
ce18ae1 2026-10-18 docs(pf): guard hook spike C1/C10/C11 report (DeepSeek, r-d657b77983ff)
ae09087 2026-10-18 docs(pf): spec BA review round 1, Kimi K3 (r-6740d374d08e)
76d9a81 2026-10-18 docs(pf): pm answers to spec BA round 1, all 8 findings accepted
7d1a6bc 2026-10-18 docs(pf): spec revision 2 (Sol, r-f9dd371b7b9b), BA round 1 findings 1-8 applied
1c4d7f7 2026-10-18 docs(pf): spec BA round 2 OK (Kimi K3, r-1d10ace47dac), pm answers to minors 9-11
ddad2a4 2026-10-18 docs(pf): spec revision 2.1 (Sol, r-f999f805b130), BA round 2 minors 9-11
08d0832 2026-10-18 docs(pf): spec BA round 3 OK (Kimi K3, r-cd7e5310c60a), spec approved at 2.1
2b31306 2026-10-18 docs(pf): guard hook spike round 2, C11/C10 narrowed (DeepSeek, r-7558072489ef)
76297c7 2026-10-18 docs(pf): plan-1 blocked on R7 --safe-mode (Sol, r-87d9d5d9c51c), pm accepts, spec reopens for 2.2
8dbf9e3 2026-10-18 docs(pf): spec revision 2.2 (Sol, r-8e266a64a1db), R7 allows --safe-mode
35752b9 2026-10-18 docs(pf): spec BA round 4 OK (Kimi K3, r-66af58271a5b), spec approved at 2.2
61b688a 2026-10-18 docs(pf): plan revision 1 (Sol, r-b19e45eb2bab), 9 tasks, 818 -> 835
040c479 2026-10-18 docs(pf): guard hooks C11/C1/C10 installed project-local (user OK 22:35)
75f3428 2026-10-18 docs(pf): plan review round 1, Kimi K3 OK, minor 1 (r-6830d7ead281)
c8d12d3 2026-10-18 docs(pf): Task 1 dry run 1 (DeepSeek, r-822ca01f2455 + resume r-d7e47fec0b56, OK majors 1-2), pm answers
e6903d7 2026-10-19 docs: quota-lib plan rev 3 accepted, execution from dry-run-2 patch (user 00:03 option B)
3d747fb 2026-10-19 docs(pf): Task 1 starts from the dry-run-1 implementation
7a6db48 2026-10-19 chore(pf): import dry-run-1 Task 1 implementation as starting point
8518b0d 2026-10-19 fix(pf): skip the PF write lock when the ledger is PF-complete
b7c69a8 2026-10-19 fix(pf): degrade the executed-only predicate only on a real legacy ledger
8621f41 2026-10-19 fix(pf): require a caller-owned transaction in record_pf_attempt
c542747 2026-10-19 test(pf): pin the refusal block bytes, message truncation and refusal log pointer
3f3b379 2026-10-19 test(pf): strip the PF columns from the legacy seat-actor fixture
b5e3a4b 2026-10-19 test(pf): kill the new-code mutants in db.py and seat_runs.py
52152ce 2026-10-19 test(pf): pin the declared PF column types and the pf_metadata singleton
cb18394 2026-10-19 docs(pf): Task 1 development report (DeepSeek, from dry-run-1 start, 821 OK)
e4aaf0d 2026-10-19 docs(pf): Task 1 code review round 1 (Kimi K3, OK, minors 1-4), pm answers, mutmut evidence
105c8a1 2026-10-19 feat(pf): validate final temporary roots and brief text
10c53fd 2026-10-19 docs(pf): record Task 2 manual mutation dispositions and count control
9999ba0 2026-10-19 docs(pf): Task 2 development report and Mac/VPS gate (823; VPS host-specific handover test carried)
505cee0 2026-10-19 test: derive the invalid-roster refusal prefix from the served path
255665f 2026-10-19 feat(pf): parse decision-grade quota and verify fit
90dd8a0 2026-10-19 docs(pf): record Task 3 manual mutation dispositions and count control
86b6aab 2026-10-19 test(pf): pin the human-mode producer output as unreadable capacity
ed5c2d5 2026-10-19 docs(pf): Task 3 development report and Mac/VPS gate (825; VPS handover failure fixed)
30568db 2026-10-19 feat(pf): bind stored brief head model and harness input
d5d9bf1 2026-10-19 test(pf): root the slice from the log and pin per-option arity
c49a520 2026-10-19 docs(pf): record Task 4 manual mutation dispositions and count controls
b402ea7 2026-10-19 docs(pf): Task 4 development report and Mac/VPS gate (827)
127b113 2026-10-19 feat(pf): add inactive named containment capability contract
706f4e6 2026-10-19 docs(pf): record Task 5 manual mutation dispositions and class (a) mutmut evidence
0d2dbc5 2026-10-19 docs(decisions): reroute seats after kenari discounts ended (Kimi K3 out)
194b4d8 2026-10-19 docs(decisions): correct the DeepSeek price note in the kenari routing row
a2704b6 2026-10-19 docs(pf): Task 5 development report and Mac/VPS gate (830; /tmp/x breach recorded)
e5dcc56 2026-10-19 feat(pf): authorize seat spawn with durable bound preflight
0d2814a 2026-10-19 docs(pf): record Task 6 manual mutation dispositions and class (a) mutmut evidence
ab6086b 2026-10-19 docs(pf): Task 6 development report and Mac/VPS gate (835)
b6d7028 2026-10-19 docs(pf): document owned inputs and containment activation boundary
8f020a1 2026-10-19 docs(pf): Task 7 development report and Mac gate
6022dd8 2026-10-20 docs(pf): Task 8 first pass (Terra), code review (Sol) and pm answers; Mac/VPS gates 835 OK
b30a620 2026-10-20 fix(pf): compare quota fit with exact rationals
6befa92 2026-10-20 fix(pf): skip the capacity reader on an unresolved basis
edde7bd 2026-10-20 fix(pf): resolve the Claude child HOME before either account
987bb0f 2026-10-20 test(pf): isolate legacy launch fixtures from the caller config dir
19446ce 2026-10-20 fix(pf): record an unavailable P3 prerequisite as not_evaluated
582328a 2026-10-20 fix(pf): refuse a failed brief read with an ordered diagnostic
ab43556 2026-10-20 test(pf): remove two environment-dependent recorder fixture defects
ad2c523 2026-10-20 docs(pf): correct the brief-reason index docstring
cfbad8c 2026-10-20 docs(pf): record Fix 1 report and final gate evidence
e6648bc 2026-10-20 docs(pf): list the Fix 1 report commit in DONE.md
b3303cf 2026-10-20 docs(pf): state the Fix 1 report commit convention in DONE.md
a195381 2026-10-20 docs(pf): Fix 1 report, Mac/VPS gates 835 OK, code review round 3 (Sol OK) and pm answers
c669fdb 2026-10-20 test(pf): guard the signal-order assertion and add an all-ignored control
aebe02b 2026-10-20 docs(pf): Fix 2 report, QA round 1 (astra, blocking AC5) and pm answers (Fix 3)
55b43d1 2026-10-20 fix(pf): strip a brief CR only when a consumed LF followed it
02f2500 2026-10-20 test(pf): build the adapter socket fixture under the run's temporary root
ed952aa 2026-10-20 docs(pf): Fix 3 report and Mac/VPS gate (835 OK, socket test runs under TMPDIR)
dfe0922 2026-10-20 docs(pf): code review round 4 (Sol, OK: CR-3 finding 8 and QA-1 findings 1-2 fixed, no new findings)
88fea27 2026-10-20 docs(pf): QA round 2 (astra, OK: QA-1 findings 1-2 fixed, AC5 rechecked by hand, 835 OK; AC15/AC16 pending)
0e3fb75 2026-10-20 docs(pf): record the user's AC16 disposable auth home approval verbatim
6c61a08 2026-10-23 docs(pf): AC16 auth home uses copies of auth files (user 06:57); remove pm-added fresh-login clause
350a869 2026-10-28 docs(pf): master integration design review (account b, stdin, pf_inputs, process text)
bae9da7 2026-10-27 fix(pf): F-M1 fail closed on missing pf_inputs; reconcile process text after the master merge
f1c5bbf 2026-10-28 docs(pf): pm decision row for the PF merge code review (F-M2: B1 refusal on a guard race, F2-F4)
9a70fcc 2026-10-27 fix(pf): F-M2 refuse a launch whose guard changed after the PF precheck; drop refusal run areas; process §2.6 containment block
6636aa1 2026-10-28 docs(pf): pm decision row for the F-M2 delta review (F-M3: refusal run areas)
08abe42 2026-10-27 fix(pf): F-M3 record and remove the run area of every committed refusal
ea5fdc4 2026-10-28 docs(pf): pm decision row for the F-M3 delta review (F-M4: keep refusal areas per PX8 §14)
f09d903 2026-10-27 fix(pf): F-M4 keep refusal run areas (PX8 §14); test that a collision names no area
7d39beb 2026-10-28 docs(pf): pm row for the F-M4 delta review (N1 non-Claude re-review + targeted QA; N2 unrecorded-refusal area clause)
be9178e 2026-10-28 docs(pf): correct the unrecorded-refusal area sentence (Sol re-review N1)
206664c 2026-10-28 docs(pf): pm row for the targeted QA (QF1 docstring fix; warnings pre-existing on master)
18b9b3b 2026-10-28 test(pf): QF1 PfSkippedLaunchTest docstring states the kept-area contract
6f9e913 2026-10-28 docs(pf): pm decision row for the Mac gate flake (fix F-M5, test only)
e22c3aa 2026-10-28 test(pf): F-M5 pm-launch CLI error test isolates its stderr from unrelated ResourceWarnings
7b1d3e6 2026-10-28 docs(pf): pm decision row for the F-M5 delta review (N1 cause wording, N2 recorded limit)
6772362 2026-10-28 docs(pf): release scope decision (AC16 before release, AC15 follow-up; user 05:07)
28c1d0f 2026-10-28 docs(pf): AC16 step 2 runner placement decision
2f46a0b 2026-10-28 docs(pf): AC16 driver QA model is Astra (Terra refused by model separation)
96eaaf8 2026-10-28 docs(pf): record user keeping Astra for the AC16 driver
41167fa 2026-10-28 docs(pf): AC16 driver round 2 seat is Sol, review cloud Opus (user)
f4137f8 2026-10-28 docs(pf): AC16 driver design review after two blocking rounds
3b1e838 2026-10-28 docs(pf): AC16 capacity integration evidence (real reader + accept/refuse pair, Mac and VPS)
3fd218c 2026-10-28 docs(pf): AC16 evidence QA r1 fixes (reader-call envs, VPS 429 scope, keychain wording)
511f936 2026-10-28 docs(pf): AC16 evidence delta QA r2 OK (Sol)
9378399 2026-10-28 release: 0.26.0 (PF seat launch preflight)
<this documentation commit>
```

## Review trail

- Design note: Sol design reviews 1-8 (`docs/evidence/pf/design-review-{1..8}-sol.md`), revisions 2-8 in `docs/decisions.md` (rows of 2026-10-18).
- Spec: BA rounds 1-4 Kimi K3 (`docs/evidence/pf/ba-{1..4}-kimi.md`, pm answers `ba-*-pm-answers.md`); approved at revision 2.2 (`8dbf9e3`).
- Plan: plan-1 and plan-2 Sol (`plan-{1,2}-sol.md`), plan review Kimi K3 (`pr-1-kimi.md`), dry run `dr-1-deepseek.md` (option B `dr-1-option-b.md`).
- Code: developer reports and gates `dev-{1..7}-*.md`, fixes `dev-fix-{1..3}-deepseek.md`, `fix-*-gate.md`; first pass Terra (`fp-1-terra.md`; Luna rejected, `fp-1-luna-rejected.md`); code review Kimi K3 round 1 and Sol rounds 2-4 (`cr-1-kimi.md`, `cr-{2..4}-sol.md`, pm answers); QA Astra rounds 1-2 (`qa-1-astra.md`, `qa-2-astra.md`).
- Master integration: cloud developer and Opus review rounds of component `pf-merge` (table above; reports under `.devrun/pf/merge/`), §2.5 targeted re-review and QA, F-M5 delta reviews (decision rows of 2026-10-28).
- AC16: driver rounds of component `pf-ac16-driver` with its §2.2 design review; evidence QA rounds of component `pf-ac16-evidence` (`.devrun/pf/facts/qa/qa-ev1-sol.md`, `qa-ev2-sol.md`).
- Decision rows: every `docs/decisions.md` row naming PF from 2026-10-18 to 2026-10-28.

## Baseline comparison

The F10/F11/F9 baseline comparison of §2.18 applies to F12 and F13 only. For the record, values derived from the report above as §2.18 defines them, without corrections: Spec+BA 72.6 active min; Plan+review+dry run 187.1; Dev 977.4 (includes 4.0 min of the five foreign fixture rows); first pass 3.6; QA 79.5; code-review rounds 8 (code-review seat in phase `code-review`); review 52.0 min; fix 12.0 min; code-review wall 12889.7 min; Wall 1552721.4 min (set by the 2023 fixture rows, not a PF duration). The cloud runs listed under "Unrecorded runs" are not in these values.

## Process lessons

Mistakes and rules of this slice are numbered in `docs/process.md` §2.22: the PF-era rows dated 2026-10-18 to 2026-10-27 that came in with the PX8 merge, and rows 131-133 (2026-10-28: duplicate cloud review launch, AC16 evidence owner rows and "every" claims, lost plan-ambiguities file).

## Plan ambiguities

No `.devrun/pf/plan-ambiguities.md` exists in the pf worktree (§2.22 row 133). The entries cannot be copied verbatim. Each developer report summarizes its own entries; where they are:

- `docs/evidence/pf/dev-2-deepseek.md:240`, `dev-3-deepseek.md:316`, `dev-4-deepseek.md:207`, `dev-5-deepseek.md:244`, `dev-6-deepseek.md:288` ("Ambiguities" paragraph of each report), `dev-1-deepseek.md:38,151` (ambiguities 1-2), `dev-7-deepseek.md:54` ("Recorded choices"). The fix reports `dev-fix-{1..3}-deepseek.md` name none.
