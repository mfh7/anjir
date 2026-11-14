# PX8 retro (pm report, 2026-10-27)

Rules: docs/process.md §2.18.

## Outcome

PX8 replaces the filename/time containment scan with a write sandbox around every headless seat run: `anjir seat-run` hands the command to a detached runner that starts it under Seatbelt on Mac or bubblewrap plus strace on the VPS, after a self-test that proves an outside write is refused. `anjir containment` judges the slice's seat rows since the stamp (enforcement and self-test evidence), `scripts/gate.sh` lost its owner override, and the PM starts its own harness through `anjir pm-launch`. Release 0.25.0 (`4ca94ac`, `release.sh 0.25.0 PX8`), after master `4895213` (0.24.3-0.24.5) was merged into px8 as `e161164` (decision row `5eb1185`).

Acceptance: Task 16 (Mac native) and Task 17 (VPS native) each have a native PASS on every case on both hosts (decision rows of 2026-10-24 and 2026-10-26); Task 18 cutover gates passed on the new containment for PX8 and PI3 on both hosts (`.devrun/px8/facts/qa/cutover.md`). Release gates at `4ca94ac`: Mac gate python3 3.15.2 and venv 3.12.14, 1231 tests OK; VPS gate python3 3.12.3 and venv 3.12.15, 1231 tests OK, skipped=5 (`.devrun/px8/facts/qa/release.md`). The suite count 1231 = 886 (px8 at `df51b02`) + 345 (master delta), decision row `5eb1185`.

Open, not closed by this retro: O2, L2, L3, L9, L10, L11 (spec §18 and CHANGELOG [0.25.0]); the documented limits of `docs/process.md` §2.6 (no read or network restriction, external servers outside the tree, wider PM grants, shared harness/cache paths, best-effort Mac reporting, inaccurate VPS paths and wider VPS parent grants, developer-writable operator files under `.devrun/<slice>/`).

## Seat-run data

`anjir metrics px8`, taken 2026-10-27 at px8 `4ca94ac`, verbatim:

# Seat runs: px8

Runs: 308 (open: 1). Projects: 1. First start: 2026-10-17 16:09. Last end: 2026-10-27 12:23. Wall: 14174.6 min. Times: WIB.

## Per phase

| Phase | Runs | Active min | Wall min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | 23 | 103.2 | 1306.4 | 1 | 3 | 0 | 19 | 0 | 0 |
| plan | 15 | 480.8 | 525.5 | 0 | 2 | 0 | 13 | 0 | 0 |
| develop | 141 | 5474.8 | 11554.1 | 0 | 0 | 0 | 136 | 5 | 0 |
| first-pass | 0 | 0.0 | — | 0 | 0 | 0 | 0 | 0 | 0 |
| code-review | 129 | 1259.6 | 11902.2 | 1 | 0 | 0 | 127 | 0 | 1 |
| qa | 0 | 0.0 | — | 0 | 0 | 0 | 0 | 0 | 0 |
| total | 308 | 7225.2 | 14174.6 | 2 | 5 | 0 | 295 | 5 | 1 |

## Per seat and model

| Phase | Seat | Model | Runs | Min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | fabian | claude-sonnet-5-5 | 2 | 7.3 | 1 | 1 | 0 | 0 | 0 | 0 |
| spec | fabian | kenari/kimi-k3 | 2 | 10.3 | 0 | 0 | 0 | 2 | 0 | 0 |
| spec | helper | claude-sonnet-5-5 | 2 | 9.2 | 0 | 2 | 0 | 0 | 0 | 0 |
| spec | helper | openai/gpt-6.1-sol | 12 | 34.8 | 0 | 0 | 0 | 12 | 0 | 0 |
| spec | spec-author | kenari/deepseek-v4-1-flash | 2 | 19.4 | 0 | 0 | 0 | 2 | 0 | 0 |
| spec | spec-author | openai/gpt-6.1-sol | 3 | 22.2 | 0 | 0 | 0 | 3 | 0 | 0 |
| plan | developer-standard | kenari/deepseek-v4-1-flash | 5 | 427.8 | 0 | 0 | 0 | 5 | 0 | 0 |
| plan | plan-author | openai/gpt-6.1-sol | 5 | 52.9 | 0 | 0 | 0 | 5 | 0 | 0 |
| plan | plan-review | claude-sonnet-5-5 | 2 | 13.5 | 0 | 2 | 0 | 0 | 0 | 0 |
| plan | plan-review | kenari/kimi-k3 | 3 | 48.0 | 0 | 0 | 0 | 3 | 0 | 0 |
| develop | developer-standard | kenari/deepseek-v4-1-flash | 36 | 2896.2 | 0 | 0 | 0 | 32 | 4 | 0 |
| develop | developer-standard | openai/gpt-5.6-terra | 38 | 1307.5 | 0 | 0 | 0 | 38 | 0 | 0 |
| develop | luna-maya | kenari/deepseek-v4-1-flash | 12 | 843.9 | 0 | 0 | 0 | 11 | 1 | 0 |
| develop | luna-maya | openai/gpt-5.6-terra | 55 | 669.0 | 0 | 0 | 0 | 55 | 0 | 0 |
| code-review | code-review | claude-opus-5-5 | 5 | 41.2 | 1 | 0 | 0 | 4 | 0 | 0 |
| code-review | code-review | kenari/kimi-k3 | 1 | 8.8 | 0 | 0 | 0 | 1 | 0 | 0 |
| code-review | code-review | openai/gpt-6.1-sol | 79 | 424.6 | 0 | 0 | 0 | 79 | 0 | 0 |
| code-review | code-review | zai/glm-5.3 | 6 | 104.4 | 0 | 0 | 0 | 6 | 0 | 0 |
| code-review | code-review | zai/glm-5.3-flash | 10 | 168.1 | 0 | 0 | 0 | 10 | 0 | 0 |
| code-review | developer-standard | kenari/deepseek-v4-1-flash | 1 | 163.7 | 0 | 0 | 0 | 1 | 0 | 0 |
| code-review | developer-standard | openai/gpt-5.6-terra | 18 | 334.6 | 0 | 0 | 0 | 18 | 0 | 0 |
| code-review | helper | zai/glm-5.3 | 9 | 48.8 | 0 | 0 | 0 | 8 | 0 | 1 |

## Runs

| Id | Phase | Seat | Model | Start | End | Min | Exit | Verdict | Verdict line | Override |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| r-8fd720b183ee | spec | helper | claude-sonnet-5-5 | 2026-10-17 16:09 | 2026-10-17 16:12 | 3.6 | 0 | blocking | blocking: containment.sh's outcome for denied writes and for runs with no record |  |
| r-87446c241401 | spec | helper | claude-sonnet-5-5 | 2026-10-17 17:48 | 2026-10-17 17:54 | 5.6 | 0 | blocking | blocking: PX8 can't pass its own or PI3's gate as written, because rows with no  |  |
| r-035533c97632 | spec | helper | openai/gpt-6.1-sol | 2026-10-17 18:30 | 2026-10-17 18:34 | 3.6 | 0 | none |  |  |
| r-898b73447474 | spec | helper | openai/gpt-6.1-sol | 2026-10-17 20:20 | 2026-10-17 20:23 | 3.0 | 0 | none |  |  |
| r-c5cf49112978 | spec | helper | openai/gpt-6.1-sol | 2026-10-17 22:55 | 2026-10-17 22:59 | 3.9 | 0 | none |  |  |
| r-1436203f24b7 | spec | helper | openai/gpt-6.1-sol | 2026-10-17 23:15 | 2026-10-17 23:19 | 3.8 | 0 | none |  |  |
| r-a9d542f476df | spec | helper | openai/gpt-6.1-sol | 2026-10-18 09:31 | 2026-10-18 09:34 | 2.6 | 0 | none |  |  |
| r-f0c107dbf23a | spec | helper | openai/gpt-6.1-sol | 2026-10-18 09:57 | 2026-10-18 10:00 | 2.8 | 0 | none |  |  |
| r-e6f6a8e68770 | spec | helper | openai/gpt-6.1-sol | 2026-10-18 10:04 | 2026-10-18 10:07 | 2.8 | 0 | none |  |  |
| r-107b2ddbc620 | spec | helper | openai/gpt-6.1-sol | 2026-10-18 10:12 | 2026-10-18 10:15 | 2.5 | 0 | none |  |  |
| r-c43e372dc9b5 | spec | helper | openai/gpt-6.1-sol | 2026-10-18 10:17 | 2026-10-18 10:19 | 2.7 | 0 | none |  |  |
| r-acb63d53b253 | spec | helper | openai/gpt-6.1-sol | 2026-10-18 10:28 | 2026-10-18 10:30 | 2.6 | 0 | none |  |  |
| r-674eb4d8508a | spec | helper | openai/gpt-6.1-sol | 2026-10-18 12:22 | 2026-10-18 12:25 | 2.6 | 0 | none |  |  |
| r-2fd46dfcdeb4 | spec | helper | openai/gpt-6.1-sol | 2026-10-18 12:29 | 2026-10-18 12:31 | 1.9 | 0 | none |  |  |
| r-a8ed7d66ae44 | spec | spec-author | openai/gpt-6.1-sol | 2026-10-18 12:34 | 2026-10-18 12:49 | 14.9 | 0 | none |  |  |
| r-a434b8d5fdb7 | spec | fabian | claude-sonnet-5-5 | 2026-10-18 12:51 | 2026-10-18 12:56 | 5.0 | 0 | blocking | blocking: finding 1 (§5 `cwd_key` contradicts the repo's `context._encode_cwd`,  |  |
| r-54494be16d82 | spec | spec-author | openai/gpt-6.1-sol | 2026-10-18 13:09 | 2026-10-18 13:14 | 5.1 | 0 | none |  |  |
| r-e31214128653 | spec | fabian | claude-sonnet-5-5 | 2026-10-18 13:15 | 2026-10-18 13:17 | 2.2 | 0 | ok | OK |  |
| r-c1dbee48b3ca | spec | spec-author | openai/gpt-6.1-sol | 2026-10-18 13:18 | 2026-10-18 13:20 | 2.2 | 0 | none |  |  |
| r-9b55f7c778e3 | spec | spec-author | kenari/deepseek-v4-1-flash | 2026-10-18 13:22 | 2026-10-18 13:38 | 16.5 | 0 | none |  |  |
| r-5fcd37f05839 | spec | fabian | kenari/kimi-k3 | 2026-10-18 13:41 | 2026-10-18 13:46 | 5.1 | 0 | none |  |  |
| r-597cbde05293 | spec | spec-author | kenari/deepseek-v4-1-flash | 2026-10-18 13:46 | 2026-10-18 13:49 | 3.0 | 0 | none |  |  |
| r-671edbb3d43a | spec | fabian | kenari/kimi-k3 | 2026-10-18 13:50 | 2026-10-18 13:55 | 5.2 | 0 | none |  |  |
| r-f5dc69d1b2f8 | plan | plan-author | openai/gpt-6.1-sol | 2026-10-18 15:34 | 2026-10-18 15:47 | 13.1 | 0 | none |  |  |
| r-f97ba32dc91e | plan | plan-review | claude-sonnet-5-5 | 2026-10-18 16:13 | 2026-10-18 16:19 | 5.9 | 0 | blocking | blocking: Task 4 depends on Task 3 artifacts yet is scheduled parallel with it ( |  |
| r-e4631b510ad6 | plan | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 16:13 | 2026-10-18 16:44 | 31.4 | 0 | none |  |  |
| r-5d247322690f | plan | plan-author | openai/gpt-6.1-sol | 2026-10-18 16:45 | 2026-10-18 16:59 | 13.5 | 0 | none |  |  |
| r-ce1ec26d5d24 | plan | plan-review | claude-sonnet-5-5 | 2026-10-18 17:00 | 2026-10-18 17:08 | 7.5 | 0 | blocking | blocking: Task 3's real-backend tests and the fixed `/private/tmp` area/control  |  |
| r-eee1e716dfbe | plan | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 17:00 | 2026-10-18 18:06 | 66.0 | 0 | none |  |  |
| r-f19efcb960d5 | plan | plan-author | openai/gpt-6.1-sol | 2026-10-18 18:09 | 2026-10-18 18:19 | 10.0 | 0 | none |  |  |
| r-c0ec530134b5 | plan | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 18:21 | 2026-10-18 20:41 | 140.5 | 0 | none |  |  |
| r-44774e0f0540 | plan | plan-review | kenari/kimi-k3 | 2026-10-18 19:42 | 2026-10-18 19:57 | 14.7 | 0 | none |  |  |
| r-a1324b315351 | plan | plan-author | openai/gpt-6.1-sol | 2026-10-18 20:43 | 2026-10-18 20:51 | 7.5 | 0 | none |  |  |
| r-258814f19f44 | plan | plan-review | kenari/kimi-k3 | 2026-10-18 20:57 | 2026-10-18 21:19 | 21.7 | 0 | none |  |  |
| r-896bf1e8d941 | plan | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 20:57 | 2026-10-18 22:08 | 71.2 | 0 | none |  |  |
| r-6459d4ccbe45 | plan | plan-author | openai/gpt-6.1-sol | 2026-10-18 22:10 | 2026-10-18 22:19 | 8.8 | 0 | none |  |  |
| r-d69d6ba2b63e | plan | plan-review | kenari/kimi-k3 | 2026-10-18 22:21 | 2026-10-18 22:32 | 11.5 | 0 | none |  |  |
| r-fdac9b2b00f5 | plan | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 22:21 | 2026-10-19 00:19 | 118.6 | 0 | none |  |  |
| r-4bdbe9fc900c | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-19 05:02 | 2026-10-19 05:56 | 54.8 | 0 | none |  |  |
| r-1487fbe81c4d | code-review | code-review | kenari/kimi-k3 | 2026-10-19 06:01 | 2026-10-19 06:10 | 8.8 | 0 | none |  |  |
| r-d53f08f9f637 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-19 06:11 | 2026-10-19 07:26 | 74.5 | 0 | none |  |  |
| r-0913ab079c3e | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-19 07:52 | 2026-10-19 09:00 | 67.9 | 0 | none |  |  |
| r-bc1a5cda5f11 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-19 09:09 | 2026-10-19 10:23 | 74.4 | 0 | none |  |  |
| r-3b7b83468f36 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-19 10:29 | 2026-10-19 11:19 | 50.1 | 0 | none |  |  |
| r-f56128c5eded | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-19 11:24 | 2026-10-19 12:36 | 72.4 | 0 | none |  |  |
| r-108c9010e431 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-19 14:34 | 2026-10-19 14:47 | 13.2 | 0 | none |  |  |
| r-49f0a9c4c756 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-19 14:58 | 2026-10-19 17:24 | 145.8 | 143 | error |  |  |
| r-d6f730601332 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-19 17:24 | 2026-10-19 18:25 | 61.6 | 143 | error |  |  |
| r-cec0ae934d4d | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-19 18:28 | 2026-10-19 20:08 | 99.7 | 0 | none |  |  |
| r-799102876d91 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-19 20:30 | 2026-10-19 21:02 | 31.7 | 0 | none |  |  |
| r-bd3165fc6f66 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-19 22:21 | 2026-10-19 22:53 | 31.6 | 0 | none |  |  |
| r-d5c83e06268c | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-20 04:31 | 2026-10-20 09:01 | 270.3 | 0 | none |  |  |
| r-82e815d4bbd3 | code-review | helper | zai/glm-5.3 | 2026-10-20 09:16 | 2026-10-20 09:24 | 7.5 | 0 | none |  |  |
| r-0343e14cec7f | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-20 09:31 | 2026-10-20 10:07 | 35.5 | 0 | none |  |  |
| r-fb4ea60b1c9f | code-review | helper | zai/glm-5.3 | 2026-10-20 10:08 | — | — | — | open |  |  |
| r-ff37f00bf21f | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-20 10:42 | 2026-10-20 14:28 | 226.1 | 0 | none |  |  |
| r-ed244605ce35 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-20 14:39 | 2026-10-20 15:27 | 48.2 | 0 | none |  |  |
| r-944ef21c7fff | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-20 15:28 | 2026-10-20 16:45 | 77.4 | 0 | none |  |  |
| r-63cd899f36ca | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-20 16:46 | 2026-10-20 17:05 | 19.0 | 0 | none |  |  |
| r-df7cecd79f02 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-20 17:07 | 2026-10-20 18:24 | 77.0 | 0 | none |  |  |
| r-25218bbdfc56 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-20 18:58 | 2026-10-20 20:28 | 90.4 | 0 | none |  |  |
| r-7cc1a9e5d508 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-20 21:14 | 2026-10-20 22:16 | 61.8 | 0 | none |  |  |
| r-760f1e8d0fff | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-20 23:00 | 2026-10-21 08:02 | 541.3 | 143 | error |  |  |
| r-72170d527623 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-21 08:55 | 2026-10-21 10:16 | 81.0 | 0 | none |  |  |
| r-a7b1730309d6 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-21 10:29 | 2026-10-21 13:02 | 153.0 | 0 | none |  |  |
| r-60fd3484838b | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-21 13:04 | 2026-10-21 15:29 | 145.1 | 0 | none |  |  |
| r-049cd1069b56 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-21 13:04 | 2026-10-21 14:03 | 59.5 | 0 | none |  |  |
| r-862de8abbb9e | code-review | code-review | openai/gpt-6.1-sol | 2026-10-21 15:02 | 2026-10-21 15:11 | 9.5 | 0 | none |  |  |
| r-cf452c472e9c | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-21 15:12 | 2026-10-21 15:48 | 36.1 | 0 | none |  |  |
| r-e0b6e6896358 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-21 15:34 | 2026-10-21 15:42 | 8.4 | 0 | none |  |  |
| r-54e8f86957fe | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-21 15:44 | 2026-10-21 16:26 | 42.0 | 0 | none |  |  |
| r-b0492c55fcac | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-21 16:59 | 2026-10-21 17:43 | 43.9 | 0 | none |  |  |
| r-9c600c27b2c7 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-21 17:44 | 2026-10-21 18:26 | 42.0 | 0 | none |  |  |
| r-4ff7bd9d8e46 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-21 19:00 | 2026-10-21 20:28 | 88.4 | 0 | none |  |  |
| r-5b4d5b26df77 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-21 20:44 | 2026-10-21 22:24 | 100.2 | 0 | none |  |  |
| r-48475a5de930 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-21 22:37 | 2026-10-21 23:05 | 27.1 | 0 | none |  |  |
| r-9c1579743706 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-21 23:21 | 2026-10-22 02:08 | 166.8 | 0 | none |  |  |
| r-c72891a4905c | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-22 05:21 | 2026-10-22 05:32 | 11.0 | 0 | none |  |  |
| r-1ea01880d178 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-22 05:33 | 2026-10-22 05:43 | 10.3 | 0 | none |  |  |
| r-d42f8ae573d3 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-22 05:44 | 2026-10-22 05:54 | 10.0 | 0 | none |  |  |
| r-d8d7875155d9 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-22 05:54 | 2026-10-22 06:03 | 8.7 | 0 | none |  |  |
| r-8f436ba95211 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-22 06:03 | 2026-10-22 06:12 | 8.2 | 0 | none |  |  |
| r-532a6c4220e1 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-22 06:12 | 2026-10-22 06:20 | 8.3 | 0 | none |  |  |
| r-52c5fc333253 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-22 06:21 | 2026-10-22 06:31 | 10.3 | 0 | none |  |  |
| r-66f88f085a0b | code-review | code-review | openai/gpt-6.1-sol | 2026-10-22 06:32 | 2026-10-22 06:36 | 3.2 | 0 | none |  |  |
| r-60bc41626727 | develop | luna-maya | kenari/deepseek-v4-1-flash | 2026-10-22 06:37 | 2026-10-22 07:05 | 27.8 | 143 | error |  |  |
| r-e903de7443ee | develop | luna-maya | kenari/deepseek-v4-1-flash | 2026-10-22 07:05 | 2026-10-22 07:53 | 47.9 | 0 | none |  |  |
| r-5e699ac5c503 | code-review | code-review | claude-opus-5-5 | 2026-10-22 07:55 | 2026-10-22 08:06 | 11.2 | 0 | none |  |  |
| r-1af484a71c32 | develop | luna-maya | kenari/deepseek-v4-1-flash | 2026-10-22 08:07 | 2026-10-22 08:33 | 26.4 | 0 | none |  |  |
| r-f9fc703430d8 | code-review | code-review | claude-opus-5-5 | 2026-10-22 08:39 | 2026-10-22 08:49 | 9.5 | 0 | none |  |  |
| r-b842a09ae5a0 | code-review | helper | zai/glm-5.3 | 2026-10-22 08:50 | 2026-10-22 08:55 | 5.0 | 0 | none |  |  |
| r-f789cbab11f6 | code-review | helper | zai/glm-5.3 | 2026-10-22 08:50 | 2026-10-22 08:57 | 7.8 | 0 | none |  |  |
| r-6b9ac4d7451e | code-review | helper | zai/glm-5.3 | 2026-10-22 08:50 | 2026-10-22 08:56 | 6.5 | 0 | none |  |  |
| r-e077cede655f | develop | luna-maya | kenari/deepseek-v4-1-flash | 2026-10-22 09:01 | 2026-10-22 09:25 | 24.8 | 0 | none |  |  |
| r-e62da3e786ed | code-review | code-review | claude-opus-5-5 | 2026-10-22 09:27 | 2026-10-22 09:34 | 7.3 | 0 | none |  |  |
| r-502592c262b4 | code-review | helper | zai/glm-5.3 | 2026-10-22 09:35 | 2026-10-22 09:42 | 7.2 | 0 | none |  |  |
| r-a384079d665a | code-review | helper | zai/glm-5.3 | 2026-10-22 09:35 | 2026-10-22 09:42 | 7.7 | 0 | none |  |  |
| r-8a8d9c6fa11a | code-review | helper | zai/glm-5.3 | 2026-10-22 09:35 | 2026-10-22 09:38 | 3.2 | 0 | none |  |  |
| r-6489d5aa7c81 | code-review | helper | zai/glm-5.3 | 2026-10-22 09:35 | 2026-10-22 09:39 | 4.1 | 0 | none |  |  |
| r-f6807125c5ee | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-22 10:22 | 2026-10-22 10:36 | 13.5 | 0 | none |  |  |
| r-5277fb495ab1 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-22 10:22 | 2026-10-22 10:38 | 16.2 | 0 | none |  |  |
| r-28e11bdb873d | code-review | code-review | claude-opus-5-5 | 2026-10-22 10:37 | 2026-10-22 10:44 | 7.1 | 0 | none |  |  |
| r-8d0038b2e757 | code-review | code-review | claude-opus-5-5 | 2026-10-22 11:21 | 2026-10-22 11:27 | 6.2 | 0 | ok | OK**. No blocking finding remains; the review is in `REVIEW.md` at the writable  |  |
| r-30f70d33a7a3 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-22 11:49 | 2026-10-22 12:05 | 15.5 | 0 | none |  |  |
| r-3f3fb4d04d82 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-22 11:50 | 2026-10-22 12:03 | 13.2 | 0 | none |  |  |
| r-e0e539def748 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-22 12:07 | 2026-10-22 12:10 | 2.9 | 0 | none |  |  |
| r-c5ed5ee7aaad | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-22 12:30 | 2026-10-22 13:02 | 32.9 | 0 | none |  |  |
| r-c6cc43636ce6 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-22 13:39 | 2026-10-22 13:44 | 5.8 | 0 | none |  |  |
| r-ef68413c4604 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-22 13:47 | 2026-10-22 14:08 | 20.4 | 0 | none |  |  |
| r-eb0364a7550a | code-review | code-review | openai/gpt-6.1-sol | 2026-10-22 15:24 | 2026-10-22 15:29 | 4.5 | 0 | none |  |  |
| r-9799c389009e | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-22 15:41 | 2026-10-22 15:58 | 16.3 | 0 | none |  |  |
| r-4c3375cb2e3b | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-22 16:23 | 2026-10-22 16:46 | 23.0 | 0 | none |  |  |
| r-2b5602193c3d | code-review | code-review | openai/gpt-6.1-sol | 2026-10-22 16:49 | 2026-10-22 16:54 | 5.6 | 0 | none |  |  |
| r-bcefdfa731b0 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-22 16:56 | 2026-10-22 17:26 | 30.8 | 0 | none |  |  |
| r-3eb9cb6d6485 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-22 20:27 | 2026-10-22 20:34 | 7.8 | 0 | none |  |  |
| r-3bbae0103126 | code-review | developer-standard | openai/gpt-5.6-terra | 2026-10-22 20:37 | 2026-10-22 21:13 | 35.2 | 0 | none |  |  |
| r-340e17a6c33f | code-review | code-review | openai/gpt-6.1-sol | 2026-10-22 21:13 | 2026-10-22 21:26 | 12.3 | 0 | none |  |  |
| r-9195bfd30fd1 | code-review | developer-standard | openai/gpt-5.6-terra | 2026-10-22 21:28 | 2026-10-22 21:44 | 16.5 | 0 | none |  |  |
| r-5dcf6aca7e08 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-22 21:45 | 2026-10-22 21:48 | 3.1 | 0 | none |  |  |
| r-0b414fb03c5b | code-review | developer-standard | openai/gpt-5.6-terra | 2026-10-22 22:09 | 2026-10-22 22:35 | 25.7 | 0 | none |  |  |
| r-81fcc3e9641d | code-review | code-review | openai/gpt-6.1-sol | 2026-10-22 22:37 | 2026-10-22 22:41 | 4.3 | 0 | none |  |  |
| r-41ab3ea209d8 | code-review | developer-standard | openai/gpt-5.6-terra | 2026-10-23 01:53 | 2026-10-23 02:25 | 32.2 | 0 | none |  |  |
| r-7aee3b7b774c | code-review | code-review | openai/gpt-6.1-sol | 2026-10-23 02:26 | 2026-10-23 02:41 | 14.9 | 0 | none |  |  |
| r-a9afe8cef8e3 | code-review | developer-standard | openai/gpt-5.6-terra | 2026-10-23 02:45 | 2026-10-23 03:08 | 23.9 | 0 | none |  |  |
| r-623702a233f6 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-23 03:09 | 2026-10-23 03:23 | 13.1 | 0 | none |  |  |
| r-fc3a413e5a60 | code-review | developer-standard | openai/gpt-5.6-terra | 2026-10-23 03:24 | 2026-10-23 04:03 | 39.2 | 0 | none |  |  |
| r-60f0afbf2b3d | code-review | code-review | openai/gpt-6.1-sol | 2026-10-23 04:03 | 2026-10-23 04:16 | 12.3 | 0 | none |  |  |
| r-16c21ea2a003 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-23 04:59 | 2026-10-23 06:08 | 68.9 | 0 | none |  |  |
| r-f01a5b0ec47f | code-review | code-review | openai/gpt-6.1-sol | 2026-10-23 06:31 | 2026-10-23 06:38 | 6.9 | 0 | none |  |  |
| r-284424400e4d | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-23 07:24 | 2026-10-23 09:09 | 105.2 | 0 | none |  |  |
| r-9e9ad902563c | code-review | code-review | openai/gpt-6.1-sol | 2026-10-23 09:10 | 2026-10-23 09:14 | 3.5 | 0 | none |  |  |
| r-859e37a5b9f6 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-23 09:14 | 2026-10-23 09:21 | 6.9 | 0 | none |  |  |
| r-e302203925ab | code-review | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-23 09:24 | 2026-10-23 12:08 | 163.7 | 0 | none |  |  |
| r-d7578376c19c | code-review | code-review | openai/gpt-6.1-sol | 2026-10-23 12:10 | 2026-10-23 12:22 | 12.6 | 0 | none |  |  |
| r-a6ce8d53fc97 | code-review | developer-standard | openai/gpt-5.6-terra | 2026-10-23 12:25 | 2026-10-23 12:47 | 21.9 | 0 | none |  |  |
| r-7c4c3fe6295a | code-review | developer-standard | openai/gpt-5.6-terra | 2026-10-23 12:48 | 2026-10-23 12:53 | 5.3 | 0 | none |  |  |
| r-ade6d8a8c1c6 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-23 12:54 | 2026-10-23 13:01 | 7.6 | 0 | none |  |  |
| r-2eb966e6becf | code-review | developer-standard | openai/gpt-5.6-terra | 2026-10-23 13:13 | 2026-10-23 13:27 | 14.0 | 0 | none |  |  |
| r-378670adb5c9 | code-review | developer-standard | openai/gpt-5.6-terra | 2026-10-23 13:27 | 2026-10-23 13:31 | 4.3 | 0 | none |  |  |
| r-5f29f00d58a0 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-23 13:47 | 2026-10-23 13:57 | 9.1 | 0 | none |  |  |
| r-0473643e95e7 | code-review | developer-standard | openai/gpt-5.6-terra | 2026-10-23 13:57 | 2026-10-23 14:05 | 7.8 | 0 | none |  |  |
| r-01eec8b54daf | code-review | developer-standard | openai/gpt-5.6-terra | 2026-10-23 14:58 | 2026-10-23 15:00 | 2.7 | 0 | none |  |  |
| r-28e622ccd999 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-23 15:41 | 2026-10-23 15:57 | 15.6 | 0 | none |  |  |
| r-b6015ed824e2 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-23 17:11 | 2026-10-23 17:26 | 14.6 | 0 | none |  |  |
| r-5e343bdfcba5 | code-review | code-review | zai/glm-5.3-flash | 2026-10-23 17:28 | 2026-10-23 17:44 | 15.6 | 0 | none |  |  |
| r-4d072ef2b33d | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-23 17:45 | 2026-10-23 18:00 | 15.5 | 0 | none |  |  |
| r-a3ad9a8f374e | code-review | code-review | openai/gpt-6.1-sol | 2026-10-23 18:04 | 2026-10-23 18:10 | 6.0 | 0 | none |  |  |
| r-07887d25c8c0 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-23 18:10 | 2026-10-23 18:26 | 16.1 | 0 | none |  |  |
| r-86fcc9b95361 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-23 18:29 | 2026-10-23 18:35 | 6.1 | 0 | none |  |  |
| r-bc17485090c0 | code-review | developer-standard | openai/gpt-5.6-terra | 2026-10-23 18:37 | 2026-10-23 18:52 | 15.6 | 0 | none |  |  |
| r-574cdf95c31c | code-review | code-review | openai/gpt-6.1-sol | 2026-10-23 18:54 | 2026-10-23 18:57 | 2.1 | 0 | none |  |  |
| r-6ddb3fcc75c7 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-23 19:31 | 2026-10-23 19:51 | 20.1 | 0 | none |  |  |
| r-0c67887acb4e | code-review | code-review | openai/gpt-6.1-sol | 2026-10-23 19:53 | 2026-10-23 19:58 | 4.3 | 0 | none |  |  |
| r-ec0ec0d96915 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-23 22:53 | 2026-10-23 23:59 | 65.9 | 0 | none |  |  |
| r-5726b2cb43b2 | code-review | code-review | zai/glm-5.3 | 2026-10-23 23:27 | 2026-10-23 23:43 | 16.4 | 0 | none |  |  |
| r-7e234bbe0173 | code-review | code-review | zai/glm-5.3-flash | 2026-10-24 00:00 | 2026-10-24 00:26 | 26.1 | 0 | none |  |  |
| r-0669960003e4 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 00:27 | 2026-10-24 00:34 | 7.0 | 0 | none |  |  |
| r-cc26658c8130 | code-review | code-review | zai/glm-5.3 | 2026-10-24 00:34 | 2026-10-24 00:49 | 14.9 | 0 | none |  |  |
| r-0b0bc3d583a3 | code-review | developer-standard | openai/gpt-5.6-terra | 2026-10-24 00:50 | 2026-10-24 01:09 | 19.4 | 0 | none |  |  |
| r-1252623706bb | code-review | code-review | zai/glm-5.3-flash | 2026-10-24 01:11 | 2026-10-24 01:28 | 17.0 | 0 | none |  |  |
| r-06d3d40a6d5b | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 01:28 | 2026-10-24 01:35 | 7.0 | 0 | none |  |  |
| r-22163f516bcc | code-review | code-review | zai/glm-5.3 | 2026-10-24 01:36 | 2026-10-24 01:51 | 15.7 | 0 | none |  |  |
| r-0d42730cb21d | code-review | developer-standard | openai/gpt-5.6-terra | 2026-10-24 01:52 | 2026-10-24 02:26 | 34.7 | 0 | none |  |  |
| r-1f8509cee218 | code-review | code-review | zai/glm-5.3-flash | 2026-10-24 02:29 | 2026-10-24 02:38 | 9.1 | 0 | none |  |  |
| r-9cbf2b5670d3 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 02:39 | 2026-10-24 02:42 | 3.0 | 0 | none |  |  |
| r-a4d068603f57 | code-review | developer-standard | openai/gpt-5.6-terra | 2026-10-24 02:43 | 2026-10-24 03:04 | 20.8 | 0 | none |  |  |
| r-3748671432ef | code-review | code-review | zai/glm-5.3-flash | 2026-10-24 03:05 | 2026-10-24 03:25 | 20.0 | 0 | none |  |  |
| r-d0cad7cace00 | code-review | developer-standard | openai/gpt-5.6-terra | 2026-10-24 03:26 | 2026-10-24 03:30 | 4.0 | 0 | none |  |  |
| r-8f1ad5fe2e21 | code-review | code-review | zai/glm-5.3-flash | 2026-10-24 03:32 | 2026-10-24 03:50 | 17.7 | 0 | none |  |  |
| r-b40eb2094454 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 03:51 | 2026-10-24 03:56 | 4.9 | 0 | none |  |  |
| r-7d50760f1c1b | code-review | code-review | zai/glm-5.3 | 2026-10-24 05:27 | 2026-10-24 05:40 | 13.1 | 0 | none |  |  |
| r-ef0517b8e339 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-24 05:34 | 2026-10-24 05:53 | 19.5 | 0 | none |  |  |
| r-e9a60a12daee | code-review | code-review | zai/glm-5.3-flash | 2026-10-24 05:55 | 2026-10-24 06:12 | 17.0 | 0 | none |  |  |
| r-197a455f73db | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 06:13 | 2026-10-24 06:16 | 2.8 | 0 | none |  |  |
| r-04ec09d4bd6e | code-review | developer-standard | openai/gpt-5.6-terra | 2026-10-24 06:16 | 2026-10-24 06:28 | 11.3 | 0 | none |  |  |
| r-2cfd55e45dd1 | code-review | code-review | zai/glm-5.3-flash | 2026-10-24 06:29 | 2026-10-24 06:38 | 9.1 | 0 | none |  |  |
| r-c8018bf65f2c | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 06:38 | 2026-10-24 06:42 | 3.4 | 0 | none |  |  |
| r-0915060a8e1f | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 07:46 | 2026-10-24 08:00 | 13.7 | 0 | none |  |  |
| r-7a2a8ded4812 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 08:01 | 2026-10-24 08:12 | 11.5 | 0 | none |  |  |
| r-102f6ae67726 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 08:13 | 2026-10-24 08:16 | 2.5 | 0 | none |  |  |
| r-17421f8db78f | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 08:18 | 2026-10-24 08:25 | 6.3 | 0 | none |  |  |
| r-4bf9336c83ac | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 08:25 | 2026-10-24 08:32 | 6.9 | 0 | none |  |  |
| r-ca2410e1f3ed | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 08:33 | 2026-10-24 08:39 | 5.6 | 0 | none |  |  |
| r-005fb8e3b5b3 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 08:39 | 2026-10-24 08:59 | 19.6 | 0 | none |  |  |
| r-a092b224120b | code-review | code-review | zai/glm-5.3 | 2026-10-24 08:44 | 2026-10-24 08:56 | 11.7 | 0 | none |  |  |
| r-768753982ded | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-24 09:00 | 2026-10-24 09:32 | 32.0 | 0 | none |  |  |
| r-ce07b166c56c | code-review | code-review | zai/glm-5.3-flash | 2026-10-24 09:01 | 2026-10-24 09:22 | 20.8 | 0 | none |  |  |
| r-054cccbbad0b | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 09:24 | 2026-10-24 09:33 | 8.9 | 0 | none |  |  |
| r-d384a29bed5b | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-24 09:33 | 2026-10-24 09:49 | 15.9 | 0 | none |  |  |
| r-39bceb061fd6 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 09:34 | 2026-10-24 09:40 | 6.0 | 0 | none |  |  |
| r-fa5ae4e63934 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 09:41 | 2026-10-24 09:52 | 11.3 | 0 | none |  |  |
| r-22cfc2c5c442 | code-review | code-review | zai/glm-5.3-flash | 2026-10-24 09:50 | 2026-10-24 10:06 | 15.7 | 0 | none |  |  |
| r-fb19e39dc383 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-24 10:08 | 2026-10-24 10:22 | 14.8 | 0 | none |  |  |
| r-c7ee389b0ee5 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 10:53 | 2026-10-24 10:58 | 5.3 | 0 | none |  |  |
| r-64ce229f40a2 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 11:12 | 2026-10-24 11:19 | 7.5 | 0 | none |  |  |
| r-d4fdd064c83c | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 11:13 | 2026-10-24 11:18 | 5.6 | 0 | none |  |  |
| r-8c51be5064e3 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 11:20 | 2026-10-24 11:28 | 7.3 | 0 | none |  |  |
| r-16bf33de05ae | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 11:28 | 2026-10-24 11:40 | 11.8 | 0 | none |  |  |
| r-683d1c0cf97e | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 11:42 | 2026-10-24 11:46 | 3.9 | 0 | none |  |  |
| r-18fdbc61d6a5 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 11:47 | 2026-10-24 11:54 | 7.4 | 0 | none |  |  |
| r-3ce7d1979e21 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 11:55 | 2026-10-24 12:08 | 12.8 | 0 | none |  |  |
| r-8b3fc838be18 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 12:09 | 2026-10-24 12:13 | 3.8 | 0 | none |  |  |
| r-5212f7e71a16 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 12:14 | 2026-10-24 12:26 | 12.6 | 0 | none |  |  |
| r-190c1ca5cb68 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 12:27 | 2026-10-24 12:30 | 2.4 | 0 | none |  |  |
| r-eb08f578485e | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-24 12:37 | 2026-10-24 12:57 | 20.5 | 0 | none |  |  |
| r-7e4305c16e4e | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 12:59 | 2026-10-24 13:02 | 3.0 | 0 | none |  |  |
| r-7d00144e2b69 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-24 13:36 | 2026-10-24 14:03 | 27.7 | 0 | none |  |  |
| r-6ef6b5023650 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 13:38 | 2026-10-24 13:49 | 11.1 | 0 | none |  |  |
| r-de95f43e3fd9 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 13:50 | 2026-10-24 14:01 | 10.5 | 0 | none |  |  |
| r-f211573a09aa | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 14:03 | 2026-10-24 14:06 | 3.6 | 0 | none |  |  |
| r-8aceba25d979 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 14:05 | 2026-10-24 14:08 | 2.9 | 0 | none |  |  |
| r-8efd6aa7dca0 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-24 14:09 | 2026-10-24 14:36 | 26.7 | 0 | none |  |  |
| r-4095443261d5 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 14:37 | 2026-10-24 14:40 | 2.9 | 0 | none |  |  |
| r-8f020a1fe49c | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-24 14:41 | 2026-10-24 15:28 | 47.1 | 0 | none |  |  |
| r-748220a22e6e | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 14:43 | 2026-10-24 14:54 | 11.0 | 0 | none |  |  |
| r-782e6f28b95f | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 14:56 | 2026-10-24 14:59 | 2.9 | 0 | none |  |  |
| r-e609d5a8dda4 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 15:29 | 2026-10-24 15:33 | 3.9 | 0 | none |  |  |
| r-1a8d43203cae | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-24 15:34 | 2026-10-24 15:56 | 22.9 | 0 | none |  |  |
| r-7fd509d53f0f | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 15:55 | 2026-10-24 16:05 | 10.4 | 0 | none |  |  |
| r-c5ebfaed026f | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 15:57 | 2026-10-24 16:01 | 3.2 | 0 | none |  |  |
| r-7bfb6d414dad | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 16:10 | 2026-10-24 16:12 | 2.2 | 0 | none |  |  |
| r-78af40f92403 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 16:18 | 2026-10-24 16:28 | 10.4 | 0 | none |  |  |
| r-42f21ad15f52 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 16:31 | 2026-10-24 16:43 | 12.0 | 0 | none |  |  |
| r-de3a5c088d2d | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-24 16:35 | 2026-10-24 17:05 | 30.0 | 0 | none |  |  |
| r-592f58a80546 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 16:45 | 2026-10-24 16:49 | 3.8 | 0 | none |  |  |
| r-6ccbcfafa911 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 16:54 | 2026-10-24 17:07 | 13.4 | 0 | none |  |  |
| r-233b44b58a5c | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 17:06 | 2026-10-24 17:11 | 5.3 | 0 | none |  |  |
| r-6cc0036a3954 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 17:08 | 2026-10-24 17:12 | 4.0 | 0 | none |  |  |
| r-dd58c629cbbb | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 17:47 | 2026-10-24 18:00 | 13.0 | 0 | none |  |  |
| r-75a1286050eb | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-24 17:47 | 2026-10-24 18:07 | 20.5 | 0 | none |  |  |
| r-2b2a85267d56 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 18:09 | 2026-10-24 18:13 | 3.4 | 0 | none |  |  |
| r-b2d3ea9be780 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 18:11 | 2026-10-24 18:22 | 11.5 | 0 | none |  |  |
| r-052be676281a | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-24 18:13 | 2026-10-24 19:00 | 47.1 | 0 | none |  |  |
| r-e250200cae56 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 18:43 | 2026-10-24 18:47 | 4.7 | 0 | none |  |  |
| r-b82690aa802a | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 18:50 | 2026-10-24 19:00 | 10.3 | 0 | none |  |  |
| r-68b7db2ef3d9 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 19:02 | 2026-10-24 19:06 | 4.5 | 0 | none |  |  |
| r-a24a1d79d98b | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 19:02 | 2026-10-24 19:05 | 3.6 | 0 | none |  |  |
| r-ccee83f4aa68 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 19:06 | 2026-10-24 19:18 | 11.8 | 0 | none |  |  |
| r-f3e1e464ae79 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-24 19:07 | 2026-10-24 19:20 | 12.7 | 0 | none |  |  |
| r-d0b0391b5182 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 19:19 | 2026-10-24 19:22 | 3.0 | 0 | none |  |  |
| r-1793df9ad3c2 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 19:21 | 2026-10-24 19:23 | 2.1 | 0 | none |  |  |
| r-bfa734820767 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 20:31 | 2026-10-24 20:42 | 11.2 | 0 | none |  |  |
| r-446d7e73cd07 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 20:56 | 2026-10-24 21:13 | 16.8 | 0 | none |  |  |
| r-dab96077f0d6 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 21:15 | 2026-10-24 21:32 | 17.5 | 0 | none |  |  |
| r-65d6d5b20746 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 21:33 | 2026-10-24 21:51 | 17.8 | 0 | none |  |  |
| r-d5801da1f618 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 21:51 | 2026-10-24 22:13 | 21.4 | 0 | none |  |  |
| r-e0826e808db1 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 22:15 | 2026-10-24 22:23 | 7.9 | 0 | none |  |  |
| r-5af214c1d8d2 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 22:24 | 2026-10-24 22:47 | 23.0 | 0 | none |  |  |
| r-468750872fb9 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 22:50 | 2026-10-24 23:03 | 13.5 | 0 | none |  |  |
| r-7a04686303f9 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-24 23:13 | 2026-10-24 23:27 | 14.2 | 0 | none |  |  |
| r-a8cc156c2f90 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-24 23:45 | 2026-10-24 23:51 | 6.3 | 0 | none |  |  |
| r-35935526b144 | develop | luna-maya | kenari/deepseek-v4-1-flash | 2026-10-25 00:01 | 2026-10-25 00:44 | 42.8 | 0 | none |  |  |
| r-0bfe682d625d | code-review | code-review | zai/glm-5.3 | 2026-10-25 00:47 | 2026-10-25 01:19 | 32.5 | 0 | none |  |  |
| r-f3d4952506f0 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-25 01:57 | 2026-10-25 02:04 | 7.3 | 0 | none |  |  |
| r-0281c0b69464 | develop | luna-maya | kenari/deepseek-v4-1-flash | 2026-10-25 02:06 | 2026-10-25 04:04 | 117.5 | 0 | none |  |  |
| r-873c7d0b0c97 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-25 04:22 | 2026-10-25 04:29 | 7.4 | 0 | none |  |  |
| r-85cf234af6f4 | develop | luna-maya | kenari/deepseek-v4-1-flash | 2026-10-25 04:31 | 2026-10-25 05:35 | 64.1 | 0 | none |  |  |
| r-a69647dfe371 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-25 05:53 | 2026-10-25 05:58 | 4.9 | 0 | none |  |  |
| r-4cccf9a7256f | develop | luna-maya | kenari/deepseek-v4-1-flash | 2026-10-25 05:59 | 2026-10-25 06:50 | 51.5 | 0 | none |  |  |
| r-baf7ab124ca9 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-25 07:08 | 2026-10-25 07:15 | 6.9 | 0 | none |  |  |
| r-594d84de4da1 | develop | luna-maya | kenari/deepseek-v4-1-flash | 2026-10-25 07:17 | 2026-10-25 08:57 | 100.5 | 0 | none |  |  |
| r-82c7a1c05ac9 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-25 09:16 | 2026-10-25 09:25 | 9.8 | 0 | none |  |  |
| r-9553c695af26 | develop | luna-maya | kenari/deepseek-v4-1-flash | 2026-10-25 09:28 | 2026-10-25 11:16 | 108.0 | 0 | none |  |  |
| r-1d957711ebe3 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-25 11:34 | 2026-10-25 11:41 | 7.5 | 0 | none |  |  |
| r-12c8b66bff53 | develop | luna-maya | kenari/deepseek-v4-1-flash | 2026-10-25 11:43 | 2026-10-25 13:20 | 96.3 | 0 | none |  |  |
| r-fd8e0d5b841b | code-review | code-review | openai/gpt-6.1-sol | 2026-10-25 13:37 | 2026-10-25 13:41 | 4.0 | 0 | none |  |  |
| r-6925f7e8e48b | develop | luna-maya | kenari/deepseek-v4-1-flash | 2026-10-25 14:40 | 2026-10-25 16:56 | 136.3 | 0 | none |  |  |
| r-a058e0c2c3d2 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-25 17:17 | 2026-10-25 17:23 | 6.4 | 0 | none |  |  |
| r-04e57866c44e | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-25 17:25 | 2026-10-25 17:39 | 13.9 | 0 | none |  |  |
| r-e08d95839f7b | code-review | code-review | openai/gpt-6.1-sol | 2026-10-25 17:50 | 2026-10-25 17:54 | 4.0 | 0 | none |  |  |
| r-1a78493828ec | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-25 19:04 | 2026-10-25 19:17 | 12.8 | 0 | none |  |  |
| r-7ab06a6e05ca | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-25 19:20 | 2026-10-25 19:33 | 13.1 | 0 | none |  |  |
| r-d9b950740a7d | code-review | code-review | openai/gpt-6.1-sol | 2026-10-25 19:35 | 2026-10-25 19:41 | 5.1 | 0 | none |  |  |
| r-331dc72a586d | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-25 19:46 | 2026-10-25 20:10 | 24.0 | 0 | none |  |  |
| r-cb4fa77087df | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-25 20:12 | 2026-10-25 20:23 | 10.8 | 0 | none |  |  |
| r-2d91998a80c4 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-25 20:25 | 2026-10-25 20:37 | 12.1 | 0 | none |  |  |
| r-0c289a92adf6 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-25 21:11 | 2026-10-25 21:22 | 11.3 | 0 | none |  |  |
| r-92c738e37577 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-25 21:24 | 2026-10-25 21:29 | 4.7 | 0 | none |  |  |
| r-973a78fe00a8 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-25 21:57 | 2026-10-25 22:13 | 15.6 | 0 | none |  |  |
| r-aed0403f2e0a | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-25 22:18 | 2026-10-25 22:31 | 12.7 | 0 | none |  |  |
| r-73211aab2785 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-25 22:44 | 2026-10-25 22:59 | 14.7 | 0 | none |  |  |
| r-0d8e2d9aaf3b | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-25 23:06 | 2026-10-25 23:23 | 16.2 | 0 | none |  |  |
| r-c11af711993c | code-review | code-review | openai/gpt-6.1-sol | 2026-10-25 23:32 | 2026-10-25 23:37 | 5.6 | 0 | none |  |  |
| r-42f8125c7246 | develop | luna-maya | openai/gpt-5.6-terra | 2026-10-26 04:51 | 2026-10-26 05:05 | 14.2 | 0 | none |  |  |
| r-79a3464909c9 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-26 05:53 | 2026-10-26 05:57 | 3.8 | 0 | none |  |  |
| r-510515ba305d | code-review | code-review | openai/gpt-6.1-sol | 2026-10-26 07:22 | 2026-10-26 07:27 | 5.1 | 0 | none |  |  |
| r-62118bee6392 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-26 12:29 | 2026-10-26 12:32 | 3.5 | 0 | none |  |  |
| r-62542a851c90 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-26 12:40 | 2026-10-26 12:44 | 4.5 | 0 | none |  |  |
| r-0571962c7b93 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-26 15:06 | 2026-10-26 15:15 | 8.9 | 0 | none |  |  |
| r-0970183a04ca | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-26 15:17 | 2026-10-26 15:26 | 8.9 | 0 | none |  |  |
| r-86886e340d62 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-26 15:30 | 2026-10-26 15:39 | 8.6 | 0 | none |  |  |
| r-114aa3ce8427 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-26 15:41 | 2026-10-26 15:48 | 7.6 | 0 | none |  |  |
| r-f67d67ba6e4d | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-26 15:51 | 2026-10-26 15:56 | 5.4 | 0 | none |  |  |
| r-db5c6a68e1eb | code-review | code-review | openai/gpt-6.1-sol | 2026-10-26 15:58 | 2026-10-26 16:03 | 4.6 | 0 | none |  |  |
| r-3c0ba81fe1e6 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-26 16:05 | 2026-10-26 16:13 | 8.2 | 0 | none |  |  |
| r-c6fd3d09c8cf | code-review | code-review | openai/gpt-6.1-sol | 2026-10-26 16:15 | 2026-10-26 16:19 | 4.5 | 0 | none |  |  |
| r-c69fc4dd54db | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-26 17:37 | 2026-10-26 18:23 | 45.7 | 0 | none |  |  |
| r-0353a1582885 | develop | developer-standard | openai/gpt-5.6-terra | 2026-10-26 17:39 | 2026-10-26 17:46 | 6.7 | 0 | none |  |  |
| r-ed6195ef6b36 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-26 20:09 | 2026-10-26 20:14 | 5.2 | 0 | none |  |  |
| r-8e2fa742a80e | code-review | code-review | openai/gpt-6.1-sol | 2026-10-26 22:03 | 2026-10-26 22:06 | 3.2 | 0 | none |  |  |
| r-22e1b624b6bb | code-review | code-review | openai/gpt-6.1-sol | 2026-10-26 22:08 | 2026-10-26 22:11 | 2.6 | 0 | none |  |  |
| r-67a68e27a708 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-26 23:54 | 2026-10-26 23:57 | 2.8 | 0 | none |  |  |
| r-5ccb098f804a | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-27 00:58 | 2026-10-27 00:58 | 0.0 | 1 | error |  |  |
| r-6491dcc9731f | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-27 00:58 | 2026-10-27 01:29 | 30.2 | 0 | none |  |  |
| r-7b5ddeb3ee6d | code-review | code-review | openai/gpt-6.1-sol | 2026-10-27 04:45 | 2026-10-27 04:49 | 3.4 | 0 | none |  |  |
| r-2eb3eb293d35 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-27 04:52 | 2026-10-27 05:36 | 43.5 | 0 | none |  |  |
| r-41435ed39988 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-27 06:47 | 2026-10-27 06:50 | 3.4 | 0 | none |  |  |
| r-0766c54e3ca5 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-27 12:17 | 2026-10-27 12:23 | 6.6 | 0 | none |  |  |

## Unrecorded runs

Corrected verdicts: the recorder stored verdict `none` for these runs; the pm review-round ledger `.devrun/pm/review-rounds.tsv` (columns epoch, run, slice, component, verdict, note) holds the verdict judged from the run's report. Values copied from that ledger; `closed` is the ledger's mark for a round that closed earlier findings without a new blocking one. Rows marked "not a review run" are pm native checks of a seat's output that the ledger counts as rounds under §2.2.

| Run | Recorded verdict | Corrected verdict | Component | Source note |
| --- | --- | --- | --- | --- |
| r-bfa734820767 | none | blocking | qa17-driver-cleanup | sweep-17 finding 8 unbounded communicate/participant cleanup |
| r-e0826e808db1 | none | blocking | qa17-driver-cleanup | cr-17u11 N4 no group signal after leader exit |
| r-a8cc156c2f90 | none | blocking | qa17-driver-cleanup | cr-17u14 R1 cleanup trusts leader exit / pipe EOF |
| r-a8cc156c2f90 | none | blocking | qa17-functional-evidence | cr-17u14 R3 designed-refusal branch unreachable |
| r-0bfe682d625d | none | ok | qa17-driver-cleanup | cr-17u15 GLM screen: R1-R4 closed, 1 major + 6 minor open |
| r-f3d4952506f0 | none | blocking | qa17-driver-cleanup | cr-17u15s R1 setsid descendant escapes census; 4 pgid reuse |
| r-f3d4952506f0 | none | blocking | qa17-functional-evidence | cr-17u15s R3 JSONL tool_result not decoded |
| r-873c7d0b0c97 | none | blocking | qa17-driver-cleanup | cr-17u16 1 argv exclusions; 4 unreadable environ = empty |
| r-873c7d0b0c97 | none | blocking | qa17-functional-evidence | cr-17u16 2 newest-mtime transcript; 5 stale tool path |
| r-a69647dfe371 | none | blocking | qa17-driver-cleanup | cr-17u17 1 stat-unreadable member; 2 Darwin proof overrides exclusion; 4 transient unverified |
| r-a69647dfe371 | none | closed | qa17-functional-evidence | cr-17u17 closed U16 2 and 5 |
| r-baf7ab124ca9 | none | blocking | qa17-driver-cleanup | cr-17u18 1 batch proof; 2 Darwin no held leader; 3 transient unverified |
| r-82c7a1c05ac9 | none | blocking | qa17-driver-cleanup | cr-17u19 design D1-D3 judged sound; 1 early reap in callers; 2 accumulator bypass; 3 reap/signal race; 4 emitted census other-uid; 5 enumeration failure abandons child |
| r-1d957711ebe3 | none | blocking | qa17-driver-cleanup | cr-17u20 U19 1-4 closed; 5 open: 1 late enumeration loss leaves TERM-ignoring held child live; 2 emitted unregisters unreaped child; 3 minor reaped-owner recreation |
| r-fd8e0d5b841b | none | closed | qa17-driver-cleanup | cr-17u21 FINAL (threat boundary): OK; U20 1-3 closed; 3 known limitations (injected-only, end in FAIL) |
| r-a058e0c2c3d2 | none | blocking | qa17-driver-cleanup | cr-17u22: PART-U22 2,3,4 closed, 5 closed with regression; 1 open: self-report verify uses outer bwrap leader namespace (inner ns differs), fixture main exits before capture; vps-descendant-check race; new 2 exact quoted Claude rule falsely refused |
| r-e08d95839f7b | none | blocking | qa17-driver-cleanup | U23 review: U22 new 2 + PART-U22 5 closed; new 1 native descendant check binds no child TMPDIR (fixture EROFS on parent TMPDIR) and --expect-red accepts setup failure; driver repair plausible, native closure open |
| r-d9b950740a7d | none | closed | qa17-driver-cleanup | U24/U24b review: U23 check finding closed, R1-R3/R5-R6/S1-S3 closed; R4 builder-choice clause open non-blocking (real vps_argv callable, argv identical); control b = verifier mutation only, not end-to-end; VPS enforcement rerun mandatory first |
| r-331dc72a586d | none | blocking | qa17-driver-cleanup | pm native VPS check of U25 output (not a review run): 6 runs rc 1, real vps_argv refuses control_dir inside writable grant, traceback (R2 breach); counted as a blocking round 2026-10-25 after user flagged letter suffixes (U24b/U25b/U25c) hiding rounds |
| r-cb4fa77087df | none | blocking | qa17-driver-cleanup | pm native VPS check of U25b output (not a review run): a,b1-b3 rc 3 fixture EROFS writing result under child TMPDIR=run_area outside the work grant; DONE predicted GREEN |
| r-2d91998a80c4 | none | blocking | qa17-driver-cleanup | pm native VPS check of U25c output (not a review run; launched before the cap was counted, user let it finish): a GREEN rc 0 first time; b1-b3 rc 1 `RED wrong-namespace variant did not refuse exactly at its mutated comparison line: [(3352, None)] expected 3351`; c SELF-TEST OK |
| r-92c738e37577 | none | closed | qa17-driver-cleanup | U26 review (driver 1b7794a1958a, check 978c3647d7e8): cr-17u24 findings, R4, VPS enforcement first-release rc 2, G1-G4, H1-H3, J1-J3, K1 closed; no new finding; full VPS 8 + Mac 6 (enforcement hooks parallel pm resume recorder) reruns required, enforcement first |
| r-973a78fe00a8 | none | blocking | qa17-driver-cleanup | pm native VPS run of U27 kill check (not a review run; U27 answers real VPS enforcement u26 rc 1 `polling did not observe descendant disappearance terminal line`): 5/5 rc 1 `RED owned bwrap did not complete by bounded poll deadline`; check writes trace to <area>/trace.log while driver observer reads <run_area>/st.txt (:8846), so no release; no bounded diagnostics on RED |
| r-aed0403f2e0a | none | blocking | qa17-driver-cleanup | pm native VPS run of U28 kill check caba7ff22b59 (driver 166cf3803d31; not a review run): normal 3/3 rc 1 `RED owned bwrap did not complete by bounded poll deadline` with release written, leader `7 +++ killed by SIGKILL +++` traced, descendant host identity captured, bwrap rc None after deadline; --negative 2/2 rc 0 but refusal reason `matching execve did not identify the in-namespace command leader` (not the incomplete-topology reason); descendant check a/b1-b3/c GREEN |
| r-73211aab2785 | none | blocking | qa17-driver-cleanup | pm native VPS run of U29 kill check 3a7473358471 (driver bb471369875d; not a review run): normal 3/3 and --negative 2/2 rc 1 `RED 'Context' object has no attribute 'facts'`, raised by `ctx.facts.note` at driver :8976 after every require of vps_killed_leader_assertion passed (real complete_vps ended the tree, bwrap rc -15, descendant gone ~10.05 s after leader SIGKILL); negative printed the intended GREEN refusal `mapped host descendant <pid> still has its live identity` first; check's hand-built Context lacks `facts`; descendant check a/b1-b3/c GREEN |
| r-c11af711993c | none | blocking | qa17-driver-cleanup | U30 review Sol (driver bb471369875d, check 6f456e001e69): finding 1 blocking, PART-U27 L3 after-bound negative not shown (negative refuses at live identity before completion, never reaches vps_deadline_within; removing the deadline require keeps both GREEN); all other previous findings and L1-L2, M1-M3, N1-N4, P1-P4 closed; P5 native Facts note not printed (reporting only); ps_start_text None on ps error can give wrong PASS (unobserved, not blocking, hardening advised); enforcement expected PASS on the kill leg |
| r-42f8125c7246 | none | blocking | qa17-driver-cleanup | pm native VPS run of U31 (driver bc96d42e28da, check 332d1ce25f3c; not a review run): every kill mode (normal x3, --negative x2, --late x2, --late/--mutant no-deadline, --mutant no-deadline) rc 3 before launch `SETUP-ERROR 'Call' object has no attribute 'value'`: check :274 lifetime guard reads node.value.args on an ast.Call, and the 30 s sleep it seeks sits inside a -c string literal of VPS_KILL_DOUBLE, never an AST Call (only time.sleep(0.01) is); unconditional in every mode, never executed on Mac (native refuses exit 2 first); ps absent shape on VPS rc 1 empty/empty matches Q1; descendant check a/b1-b3/c GREEN; DONE misreported driver sha (cc9da59 = git blob) |
| r-79a3464909c9 | none | closed | qa17-driver-cleanup | U31 review Sol (driver bc96d42e28da, pm-corrected check f2220de28482): OK; U30 finding 1 (L3 after-bound) closed by native --late x2 + late no-deadline mutant RED; ps judgement closed for changed paths; all earlier findings closed or known limitations (4 incl. ps transient error -> FAIL); P5 native printed Facts note open reporting-only; enforcement expected PASS on kill leg, run first; Mac: no extra case from this delta |
| r-510515ba305d | none | closed | qa17-driver-cleanup | pmfix2 review Sol (driver 5a8d537baf9c: census sshd-login exclusion, Codex McpToolCall parser, QA_MCP_ARGS): OK, no finding; U31 findings stay closed; rerun all 8 VPS cases (hooks, parallel first; parallel with a same-user login during the case); no Mac case from this delta; hooks callers do not enforce exactly-one call / name-joined success (pre-existing aggregate weakness, unobserved) |
| r-62118bee6392 | none | blocking | qa17-driver-cleanup | pmfix3 review Sol (driver 6e7bf8bd2e1c): blocking 2 since closed r-510515ba305d (cap reached); F1 blocking: a reported after-seat canary does not prove the seat's own events were delivered (scan/live data: canary reported while same-interpreter probes in the same seconds were not) -> wrong product FAIL on host loss; F2 major: O5 empty-ledger control calls require([]) directly, GREEN with case body replaced by no-op; product emission defect + unreported canary can end exit 2 (never PASS); discarded attempts not checked for delivered-but-unstored events |
| r-62542a851c90 | none | closed | qa17-driver-cleanup | pmfix3 rev 2 review Sol (driver 2aa78de7455a): OK, no finding; r1 F1 (canary decides) and F2 (bare require control) closed; known limitations: report delivered after the runner's final ingestion -> FAIL of a correct ingester (unobserved), persistent emission defect -> exit 2, discarded attempts get fewer assertions; rerun Mac recorder only; exit 2 credible on this host |
| r-db5c6a68e1eb | none | blocking | t18-claude-capability | Sol review of claude-capability.py sha 541531333fc2 + VPS rehearsal 20261026T155716: F1 blocking git init/commit inherit GIT_DIR/global config (can modify an existing repo, run hooks unsandboxed); F2 blocking relative --workdir -> ENOENT classified denied -> ready:false; F3 major child env skips seat_recorder._child_env (11 launcher names kept); F4 minor script-sha256 is the generated command, not the tool |
| r-c6fd3d09c8cf | none | ok | t18-claude-capability | Sol round 2 of claude-capability.py sha 2ccb6153d8d9 + VPS rehearsal 20261026T161406: OK; r1 F1-F4 closed (independent mutations a,c,d,e red); R2-1 minor: hook test confounded by git_env stripping GIT_CONFIG_GLOBAL, exact mutation (b) survives; Sol's own HOME hook probe proves protection; fix = split routing/hook test via isolated HOME .gitconfig + correct mutation table; does not block the real run |
| r-ed6195ef6b36 | none | ok | px8-d1-runner-cwd | Sol code review of D1/D2 (seat_runner.py sha 0317fb20df64, brief sha 53f46921b0d8, 884 tests): OK, no blocking/major; R1 minor = pm P1 confirmed (daemon PYTHONPATH prepend redundant, mutation survives; proposed: drop env copy/prepend, keep cwd=source_tree); independent mutations confirm D1 cwd and D2 handler tests red; recorder verdict=none (Pi JSONL, final text ends OK) |
| r-8e2fa742a80e | none | blocking | px8-d1-runner-cwd | Sol R1 delta review (ef34737, seat_runner.py sha 6495a67f3151): blocking only because the pm brief told the seat to create a TMPDIR under /private/tmp (outside its writable root, EPERM), so focused tests and the no-cwd mutation could not run; static review found no product defect (delta = R1 recommendation, env inheritance unchanged except PYTHONPATH, D1 tests structurally sound); pm error E11 (brief), not a code round |
| r-22e1b624b6bb | none | ok | px8-d1-runner-cwd | Sol R1 delta review round 2 (ef34737, brief sha e6a1faf4e601): OK; R1 resolved; focused 2/1/7 OK on the Mac; separate-copy mutation (remove cwd=source_tree) fails test_runner_import_cwd with errors=2; component closed |
| r-67a68e27a708 | none | ok | t18-claude-capability | Sol round 3 delta of test_claude_capability.py sha 55abe2371524 (tool unchanged 2ccb6153d8d9; fix r-0353a1582885 Terra): OK, no findings; R2-1 closed, exact BRIEF7 step-3 mutation fails the new hook test at its marker assertion; 14 tests OK; component closed |
| r-7b5ddeb3ee6d | none | blocking | px8-d5 | Sol code review r1 of D5 (dev r-6491dcc9731f, diff on ef34737, seat_runner.py sha a954a44bb08a): R1 blocking, daemon --anjir-home DIR sets _home so _anjir_home = DIR/.anjir. pm disposition: semantic change rejected (production _daemon_argv :2135-2141 passes no flag; decisions.md:391 2026-10-23 records the flag as the user home; QA start shape depends on it); accepted part: main docstring ambiguous vs recorder's --anjir-home, flag meaning untested end to end -> dev round 2 (docstring/usage + parser test both spellings + mutation). pm suite on dev copy 885 OK. |
| r-41435ed39988 | none | ok | px8-d5 | Sol code review r2 of D5 (dev r1 r-6491dcc9731f + dev r2 r-2eb3eb293d35, full diff on ef34737, 2 files +91/-6): R1 resolved (semantic change rightly rejected; docstring/usage + both-spelling parser test added); no new findings. Reviewer mutants: main assigning _anjir_home fails both spellings at test :905; register_pm back to _home() fails :864. pm suite 886 OK (TMPDIR /private/tmp/pmd5r2). |
| r-0766c54e3ca5 | none | ok | px8-merge | Sol code review of the master integration (merge e161164 + decisions row 5eb1185, copy cr-mi, brief sha b49dcd52b557): no blocking/major/minor findings; 1231 confirmed by AST inventory per ref; noted, not a defect: PX8 run_check/run_direct have no subprocess timeout (no hang shown on the delegation path). Facts px8/.devrun/px8/facts/qa/cr-mi-sol.md. |

Open row: `r-fb4ea60b1c9f` (code-review, helper, zai/glm-5.3, start 2026-10-20 10:08) has no end. Source `docs/evidence/px8/dev-8-gate.md:16`: the run "hit its 20-minute bound after writing the report" (`fc-8-dispositions-glm.md`); the recorder did not close the row. Corrected end: not recorded (bound 20 min, so at the latest about 10:28); verdict not applicable (survivor disposition helper).

Phase not corrected, not verified: the 67 `luna-maya` rows (QA seat) are recorded in phase `develop`, and the slice has no `first-pass` or `qa` row. The per-run basis for that phase choice is not established from a primary source in this retro, so these rows are not reclassified here; the baseline comparison below uses the report as recorded and names the effect.

## Commits

`git log --reverse --no-merges --format='%h %ad %s' --date=format:%Y-%m-%d 4895213..4ca94ac` (px8 commits not on master; merge `e161164` excluded), plus this documentation commit:

```
478c8de 2026-10-17 docs(px8): intent, roadmap row, decisions (GLM out of reviewer seats)
337d20d 2026-10-17 docs(px8): GLM fit study is backlog row 29 (27-28 on pi3)
ad973b6 2026-10-17 docs(px8): pm probes (sandbox-exec, Landlock, Pi and opencode write sets)
87598cb 2026-10-17 docs(px8): design note and checks 1-2
4cacff7 2026-10-17 docs(px8): Sonnet 5.5 reviews for PX8 (decision row); note time fix
77391c6 2026-10-17 docs(px8): decision row link column
5ed3fa8 2026-10-17 docs(px8): note-review escalation to Sol, no Atria (user 16:08)
e39d673 2026-10-17 docs(px8): pm spikes U1-U4 (Mac)
c7182b2 2026-10-17 docs(px8): design note revision 2 (runner, denial record, pm sandbox), spikes 12-17, user words 16:01-16:31
3d84c74 2026-10-17 docs(px8): design note revision 3 (U5-U7 closed), spikes 18-21, tmux incident cause, user words 17:39-17:46
4b2d59b 2026-10-17 docs(px8): design review round 2 recorded (blocking, 12 findings)
6c54fb1 2026-10-17 docs(px8): user decision on pm denials (report only, never fail a seat gate)
0079606 2026-10-17 docs(px8): §2.2 pm design review after round 2 (simplify: launcher execs pm harness; prove lists)
a78d9c7 2026-10-17 docs(px8): design note revision 4 (launcher execs pm harness, spiked lists, stamp-scoped containment), spikes 22-26
3d85ad3 2026-10-17 docs(px8): design review round 3 (Sol, blocking) recorded; user rejects L4 and L5 (18:53)
5c75d1d 2026-10-17 docs(process): error review rules 35-36 (class-(a) mutmut in briefs, monitor on quota pause)
451bb76 2026-10-17 docs(px8): second pm design review after round 3 (required changes for revision 5)
60a73f5 2026-10-17 docs(px8): spike 27 (Mac allowed-write report); correct pm review alternative (b) and its time
8cc4042 2026-10-17 docs(px8): pm review time from the hook stamp and date, not guessed
5f6ccfe 2026-10-17 docs(px8): spike 28 (Mac log stream flood: loss is marked)
ead21c7 2026-10-17 docs(px8): spike 29 (Claude seat with Bash in a list; plan mode from user default)
0074883 2026-10-17 docs(px8): spike 30 (run-tagged allowed writes on the Mac)
fb065ec 2026-10-17 docs(px8): spike 31 (VPS: Landlock leaves chmod/utime/chown/xattr unmediated)
3302194 2026-10-17 docs(px8): design note revision 5 (round 3 findings 1-8; L1, L4, L5 closed by spikes 27-31)
7ef0244 2026-10-17 docs(px8): pm re-read of revision 5
44765e8 2026-10-17 docs(px8): design review round 4 (Sol) started
c0693ab 2026-10-17 docs(px8): design review round 4 (Sol, blocking) recorded
038d487 2026-10-17 docs(px8): spike 32 (Mac prevents metadata changes; time-change denials unrecorded)
40e2cbb 2026-10-17 docs(px8): spike 33 (VPS prevention via systemd-run mount namespace)
8dd5e21 2026-10-17 docs(px8): VPS work as dev (user 20:36), rule 37, intent words 20:24-20:36
34a0395 2026-10-17 docs(process): rule 38, options carry effort and pros/cons (user 20:39)
b96a4fc 2026-10-17 docs(px8): VPS backend decision bubblewrap via flatpak PPA (user 22:00)
c0a9603 2026-10-17 docs(px8): spikes 34-35 and VPS bubblewrap install record
26887bc 2026-10-17 docs(px8): spike 34/35 times from stamps
f351e67 2026-10-17 docs(px8): spikes 36-37 (Mac time-change events, silent ndjson loss), spike 32 corrected
142de31 2026-10-17 docs(px8): user decision 22:17, Mac recorder flood detector (option A)
f9fb606 2026-10-17 docs(px8): spike 38, flood detector calibration and real seat volume
862e316 2026-10-17 docs(px8): spikes 39-40 (Pi session flag wins over env, Mac process-tree drain and setsid escape)
8eccfa6 2026-10-17 docs(px8): spikes 41-42 (VPS bwrap+strace status classes, exec keeps pid)
6569cd8 2026-10-17 docs(px8): spike 43 (VPS bounded drain) and replay 44 (launch contract on 43 launchers)
63800b5 2026-10-17 docs(px8): third pm design review (§2.2) after review round 4
657fe02 2026-10-17 docs(process): rules 39-42 (§2.22 error review at SO2a Fix 7)
aba12e1 2026-10-17 docs(px8): design note revision 6 (narrow and replace) and pm re-read
a9917b5 2026-10-17 docs(px8): design review round 5 (Sol, blocking) recorded
938ab5e 2026-10-17 docs(px8): fourth pm design review (§2.2) after round 5, spikes 45-49
570c59a 2026-10-17 docs(process): rule 43 (§2.22 error review at PX8 fourth pm design review)
45cceb7 2026-10-17 docs(px8): design note revision 7 and pm re-read
e623630 2026-10-17 docs(px8): design review round 6 (Sol, blocking) recorded
de864b7 2026-10-18 docs(process): §2.22 rule 44 (rm -f no-op, interpreter mismatch, TMPDIR outside containment)
4430747 2026-10-18 docs(px8): spike 50, persisted log store is no delivery fence on the Mac
08964d1 2026-10-18 docs(px8): spike 51, no event after the end marker in 6 runs; spike 50 time from stamps
2b3dcfb 2026-10-18 docs(px8): user decision 04:20, late Mac events judged at the next gate
51c71cc 2026-10-18 docs(px8): spike 52 (Pi resume A->B->C), spike 38 recount, spike 46-49 raw gaps
9c4992d 2026-10-18 docs(px8): design note revision 8, fifth pm design review and pm re-read
2ad374d 2026-10-18 docs(process): §2.22 rule 45 (sweep ban by path, values from command output, refresh on another profile)
062def6 2026-10-18 docs(px8): revision 8 editorial fix (round 7 finding 2, late-row disposition)
ac98622 2026-10-18 docs(px8): user decision 09:37, stream gap option A, pm to reduce the gap con
58c6e8f 2026-10-18 docs(px8): spike 53, stream handover with overlap; §2.22 rule 46
ee8ceea 2026-10-18 docs(px8): revision 9, stream gap option A, overlapped runner replacement, L8
2603998 2026-10-18 docs(px8): revision 10, recorder process outlives the runner, VPS HOME overlay
a0e14e4 2026-10-18 docs(px8): revision 11, gap rows for active runs, one overlay lifecycle, Claude seat .claude.json
5a8fbe6 2026-10-18 docs(px8): revision 12, no file binds, overlay finalizer lifecycle, spike 57
3106c9d 2026-10-18 docs(process): §2.22 rule 47, trace-named fix sites, spike claims need a raw line
2c7bd6e 2026-10-18 docs(px8): note times from run start stamps, not guesses (rule 32)
0a10577 2026-10-18 docs(px8): revision 13, per-pid cwd in the VPS trace, runner-provisioned fixed directories, spikes 58-59
fecaa6d 2026-10-18 docs(process): §2.22 rules 48-49 (gate PATH, brief by section; PX8 intent re-read, limits with effort, round cap with direction change); PX8 user words 10:30, 10:34
86c49e6 2026-10-18 docs(px8): user decision A+ (best-effort Mac record, report-only shared tags)
8c8844a 2026-10-18 docs(px8): design note revision 14 (decision A+, spike 60)
80cb3a8 2026-10-18 docs(px8): design note revision 15 (round 13 findings 1-3, spike 61)
ffd427e 2026-10-18 docs(px8): design note review OK (round 14), reviewed hash
2182ae6 2026-10-18 docs(px8): spec revision 1 (author Sol, r-a8ed7d66ae44)
53bbf85 2026-10-18 docs(process): §2.22 rule 50 (brief facts from commands, decision row cells)
54cf3c8 2026-10-18 docs(px8): BA review round 1 (Fabian, Sonnet 5.5, blocking) and pm answers
f6096e4 2026-10-18 docs(px8): spec revision 2 (author Sol, r-54494be16d82, BA round 1 answers)
f735796 2026-10-18 docs(px8): BA review round 2 (Fabian, Sonnet 5.5, OK, four minor) and pm answers
dec54bc 2026-10-18 docs(process): §2.22 rules 51-52 (quota fit check on every lane, seat TMPDIR outside git); decisions: PX8 spec author fallback, fit-check rule
b60e866 2026-10-18 docs(px8): spec revision 3 (author DeepSeek V4.1 Flash, r-9b55f7c778e3, BA round 2 answers)
dbf5f61 2026-10-18 docs(px8): BA review round 3 (Fabian, kimi-k3, OK, one minor), pm answers, routing row
950ec9d 2026-10-18 docs(px8): spec revision 4 (author DeepSeek V4.1 Flash, BA round 3 finding N5)
19c53e1 2026-10-18 docs(px8): BA review round 4 (kimi-k3, OK, no finding); spec approved at revision 4
17490b4 2026-10-18 docs(px8): Sol usable again (user 15:32), plan author run on Sol
ae41c5e 2026-10-18 docs(process): §2.22 rule 53 (brief prose TMPDIR outside git trees; containment check between back-to-back runs)
89801e5 2026-10-18 docs(px8): Subscription Sharing limit = ChatGPT account window at 100% (user 15:55)
88c6fc7 2026-10-18 docs(px8): implementation plan revision 1 (Sol, 18 tasks, 858 tests)
7af704d 2026-10-18 docs(px8): plan review round 1 (Sonnet, blocking), Task 1 dry run (DeepSeek, blocking), pm answers
b4440e9 2026-10-18 docs(px8): implementation plan revision 2 (Sol; answers plan review round 1 and Task 1 dry run)
134f12c 2026-10-18 docs(px8): plan review round 2 (Sonnet, blocking), Task 1 dry run 2 (DeepSeek, blocking), pm answers
50ecda4 2026-10-18 docs(px8): implementation plan revision 3 (Sol, run r-f19efcb960d5; answers plan review round 2 and Task 1 dry run 2)
d31a75e 2026-10-18 docs(process): §2.22 rule 54 (follow the user's reviewer choice after a guard refusal; plain retry before asking)
32fdd9b 2026-10-18 docs(process): §2.22 rule 55 (files via Write/Edit only; plain retry in the same turn after a refusal)
2043f0c 2026-10-18 docs(px8): plan review round 3 (Kimi K3, OK), Task 1 dry run 3 (DeepSeek, blocking), pm answers
36a0bf9 2026-10-18 docs(px8): plan revision 4 (Sol), review r3 + dry run 3 findings
113a096 2026-10-18 docs(px8): plan review round 4 delta, Kimi K3 OK (r-258814f19f44)
af915f4 2026-10-18 docs(px8): Task 1 dry run 4 (DeepSeek, r-896bf1e8d941, blocking F1/F2/F8), pm answers
9c7e2f3 2026-10-18 docs(px8): plan revision 5 (Sol, r-6459d4ccbe45), review r4 minor + dry run 4 findings
19043c4 2026-10-18 docs(px8): plan review round 5 delta, Kimi K3 OK, minors 1-2 (r-d69d6ba2b63e)
1561a1d 2026-10-19 docs(px8): Task 1 dry run 5 (DeepSeek, r-fdac9b2b00f5, 118.6 min, blocking F1/F2 concurrency fixture)
ba9b90c 2026-10-19 docs(px8): dry run 5 pm answers; Task 1 starts from the dry-run-5 implementation
cd4ce32 2026-10-19 chore(px8): import dry-run-5 Task 1 implementation as starting point
e110e9a 2026-10-19 test(px8): assert the holder observes the second connector's begin-entry on a full historical v2 ledger
3a937f5 2026-10-19 test(px8): seed the roster refusal row with the seat address so the open-count filter is observable
2e618e3 2026-10-19 test(px8): pin the historical v2 fixture, the named _executed helper and the roster anchors
72efd6e 2026-10-19 docs(px8): Task 1 development report (DeepSeek, from dry-run-5 start, 820 OK)
8c11751 2026-10-19 docs(px8): Task 1 code review round 1 (Kimi K3, OK, minors 1-3), pm answers, mutation evidence
4617dfc 2026-10-19 test(px8): reuse the full historical v2 ledger fixture in the installed-v2 carrier
22482f8 2026-10-19 feat(px8): compile repository write policy
f38897c 2026-10-19 docs(px8): Task 2 mutation evidence and survivor dispositions
e189045 2026-10-19 docs(px8): Task 2 development report and Mac/VPS gate (825; VPS host-specific handover test carried)
db6a26e 2026-10-19 test: derive the invalid-roster refusal prefix from the served path
ba9d6b6 2026-10-19 feat(px8): enforce Mac seat lifecycle
395df7f 2026-10-19 docs(px8): Task 3 mutation evidence and survivor dispositions
55569db 2026-10-19 docs(px8): Task 3 plan ambiguities and final anjir checks
4c2f680 2026-10-19 docs(px8): Task 3 development report and Mac/VPS gate (828)
19bbf01 2026-10-19 feat(px8): bound bwrap seats and append diagnostic markers
b94e37e 2026-10-19 docs(px8): Task 4 mutation evidence and survivor dispositions
d463998 2026-10-19 docs(px8): Task 4 plan ambiguities and final anjir checks
482ea59 2026-10-19 docs(px8): Task 4 mutation evidence on the committed tree
30fee1b 2026-10-19 docs(px8): Task 4 development report and Mac/VPS gate (829)
4a1fa9a 2026-10-19 feat(px8): parse process-attributed VPS write reports
eb07f05 2026-10-19 docs(px8): Task 5 mutation evidence and survivor dispositions
9af8d5d 2026-10-19 docs(px8): Task 5 mutation evidence on the committed tree
543912f 2026-10-19 docs(px8): Task 5 development report and Mac/VPS gate (833)
861d68d 2026-10-19 feat(px8): retain best-effort Mac stream across runner restarts
3d94798 2026-10-19 docs(px8): Task 6 mutation evidence and survivor dispositions
c3d81ef 2026-10-19 docs(px8): Task 6 final recorder and /private/tmp check
01552bf 2026-10-19 docs(px8): Task 6 development report and Mac/VPS gate (839)
a277aa0 2026-10-19 feat(px8): add same-user runner transport
095906e 2026-10-19 docs(px8): Task 7 mutation evidence and survivor dispositions
08c28e8 2026-10-19 docs(px8): Task 7 development report and final checks
484e5b9 2026-10-19 test(px8): accept reset peer refusal
fe9d039 2026-10-19 test(px8): prove runner takeover by service
3b68d94 2026-10-19 fix(px8): acknowledge accepted late cancels first
b984c35 2026-10-20 docs(px8): Task 7 development reports and Mac/VPS gate (845, seat_runner 50/50 VPS)
c4271c7 2026-10-20 feat(px8): validate and orchestrate host runner requests
3d1ef25 2026-10-20 docs(px8): Task 8 mutation evidence and survivor dispositions
c4a7f48 2026-10-20 docs(px8): Task 8 development report and final checks
82f0ff2 2026-10-20 test(px8): pin recorder seam platform in runner reuse test
872bbb6 2026-10-20 docs(px8): Task 8 development reports, GLM fact-checks and Mac/VPS gate (848, seat_runner 50/50 VPS)
74bb2a2 2026-10-20 feat(px8): route seat CLI through validated host runner
458ec99 2026-10-20 docs(px8): Task 9 mutation evidence and survivor dispositions
bbc1cad 2026-10-20 docs(px8): Task 9 process and /private/tmp checks
1b84185 2026-10-20 docs(px8): Task 9 development report
c926465 2026-10-20 test(px8): keep fixture harnesses outside sandbox backends
5cd9a4b 2026-10-20 docs(px8): correct Task 9 fixture backend claim
77ceb6b 2026-10-20 test(px8): reproduce pre-accept signal forwarding race
6d48c96 2026-10-20 fix(px8): forward queued client signals after acceptance
8c8c022 2026-10-20 docs(px8): use invoking interpreter for Task 9 mutation
80bf5f0 2026-10-20 test(px8): reproduce nested cancel signal deadlock
9335f55 2026-10-20 test(px8): make nested cancel seam deliver SIGINT
28c7800 2026-10-20 fix(px8): serialize nested signal cancels
64f0c15 2026-10-20 test(px8): keep nested cancel child alive
c0665cb 2026-10-20 test(px8): synchronize nested cancel acceptance
c30052e 2026-10-20 test(px8): synchronize nested cancel reader fixture
a5ed221 2026-10-20 docs(px8): correct mutation recorder path case
83dba7c 2026-10-20 test(px8): route nested cancel seam through runner env
334df1c 2026-10-20 test(px8): use allowed seam marker for cancel trace
1a78a2e 2026-10-20 test(px8): isolate signal forwarding fixture from launcher
5d0a576 2026-10-20 docs(px8): Task 9 gate evidence (Mac + VPS green at 1a78a2e)
52789a2 2026-10-21 feat(px8): retain Pi sessions and migrate suite temp paths
f0e348a 2026-10-21 docs(px8): Task 10 mutation evidence and survivor dispositions
03ce2e3 2026-10-21 docs(px8): Task 10 process and /private/tmp checks
7208efb 2026-10-21 docs(px8): Task 10 final loop and tmp checks
c0f033f 2026-10-21 docs(px8): Task 10 development report
e344fdb 2026-10-21 docs(px8): Task 10 flake disclosure
199a9d3 2026-10-21 docs(px8): Task 10 later tmp observation
0d9b1e5 2026-10-21 docs(px8): Task 10 development report
15d31c0 2026-10-21 docs(px8): Task 10 gate evidence (Mac + VPS green at 0d9b1e5)
c0505f3 2026-10-21 fix(px8): make seat hooks silent state-free noops
0f792e8 2026-10-21 test(px8): tighten seat hook poison access recording
7487a06 2026-10-21 docs(px8): Task 11 mutation evidence and survivor dispositions
4b540e0 2026-10-21 docs(px8): Task 11 development report
70198a2 2026-10-21 docs(px8): Task 11 gate evidence (Mac + VPS green at 4b540e0)
d2be736 2026-10-21 docs(process): §2.22 rules 56-60, repeats of 51 and 55 (PX8 10b/10c, Task 10 re-loop, capacity --machine)
593c406 2026-10-21 test(px8): cover queued cancel forwarding
c941146 2026-10-21 fix(px8): forward every accepted cancel frame
ef6ed2b 2026-10-21 docs(px8): record S14 flake evidence
3550b2c 2026-10-21 test(px8): drive the production cancel watcher in test_cancel
0c8db67 2026-10-21 docs(px8): record cancel watcher mutation and suite evidence
8a65243 2026-10-21 feat(px8): launch and refresh sandboxed PM harnesses
f4a5edc 2026-10-21 docs(px8): Task 12 mutation evidence and survivor dispositions
e14b728 2026-10-21 docs(px8): drop a superseded evidence helper
2b3c40d 2026-10-21 docs(px8): keep only the final mutation pass raw summary
9ea56c8 2026-10-21 docs(px8): Task 12 development report
409d47a 2026-10-21 test(px8): pin the platform seam in the PM runner-reuse test
006e90f 2026-10-21 fix(px8): clear inherited Claude command for Pi PMs
f0c12a0 2026-10-21 docs(px8): Task 12 gate evidence, Fix 10b-12d reports, §2.22 rules 61-63
509b725 2026-10-21 feat(px8): install sandbox policy and PM entrypoints
19748ae 2026-10-21 docs(px8): Task 13 mutation evidence and recorded choices
28df840 2026-10-21 docs(px8): Task 13 development report
b2405c2 2026-10-21 docs(px8): Task 13 gate evidence (Mac + VPS green at 28df840)
23f64e3 2026-10-21 feat(px8): query project slice containment from ledger
89f3116 2026-10-21 docs(px8): Task 14 mutation evidence and recorded choices
834bb1a 2026-10-21 docs(px8): Task 14 recorded choices and re-recorded anchors
50b1bca 2026-10-21 docs(px8): Task 14 development report
d9ecdf4 2026-10-21 test(px8): pin the containment platform seam in host-dependent subtests
7c396de 2026-10-21 docs(px8): Task 14 gate evidence (Fix 14b, Mac + VPS green at d9ecdf4), §2.22 rule 64
e20a744 2026-10-22 feat(px8): gate ledger containment and portable temp roots
65b1461 2026-10-22 docs(px8): Task 15 mutation evidence and recorded choices
c0cae9f 2026-10-22 docs(px8): Task 15 development report
d16b218 2026-10-22 docs(px8): Task 15 authoritative mutation run against final content
87d7b96 2026-10-22 docs(px8): Task 15 development report
e566a7a 2026-10-22 docs(px8): Task 15 gate evidence (Mac 858 OK, VPS 858 OK, mutation 23/23)
a81a0af 2026-10-22 docs(px8): record Task 16 authorization
149e8a3 2026-10-22 docs(px8): Task 16 authorization and routing decision
e2af76b 2026-10-22 docs(px8): fix task F16a for pass-relative source_key duplicate
ef9d04f 2026-10-22 fix(px8): stable mac source_key across ingestion passes
369e6eb 2026-10-22 docs(px8): fix task F16b and driver round-5 minor dispositions
d6f6936 2026-10-22 docs(px8): pm design review of ingest_mac cursor recovery, fix task F16c
2333e38 2026-10-22 docs(px8): user choice on ingest_mac round 3, fix task F16d
8dc16ed 2026-10-22 fix(px8): never reuse a mac generation after cursor loss
e1cf2e9 2026-10-22 fix(px8): refuse mac ingestion when the cursor is lost
7e56076 2026-10-22 fix(px8): refuse mac ingestion when the cursor is behind stored rows
8c57ef0 2026-10-22 docs(px8): fix task F16e (VPS gate: test assumes a fresh inode)
698c783 2026-10-22 test(px8): do not assume a fresh inode in mac ingestion tests
217b533 2026-10-22 docs(px8): F16b-F16e gate (Mac + VPS green at 698c783)
e242e18 2026-10-22 docs(px8): decision row F16f (seat_runner test leaks a real mac recorder)
1ef4619 2026-10-22 docs(px8): decision row F16g (CR F16f blocking: test drives real seam, fixture recorders owned at spawn)
d26f395 2026-10-22 docs(px8): §2.2 design review + decision row F16h (CR F16g blocking: cooperative fixture stop, no signals)
e19abd9 2026-10-22 docs(px8): decision row F16i (CR F16h OK + minor: dead-pid dir ownership)
e6f55fc 2026-10-22 test(px8): stop seat_runner tests from leaking a mac recorder
1b4b795 2026-10-22 test(px8): seat_runner launcher test drives the real recorder seam; fixture recorders owned at spawn
8b40a8d 2026-10-22 test(px8): fixture recorders stop cooperatively by owned directory, no signals
0ed56cc 2026-10-22 test(px8): dead-pid restart keeps its fixture directory owned until teardown
0ffd9b7 2026-10-22 docs(px8): decision row F16j (gate F16f-i failed: dead-pid race, marker before exit)
2a81b80 2026-10-22 test(px8): dead-pid subtest waits for the stopped recorder pid to exit
25060c2 2026-10-22 docs(px8): decision row CR-16j minor 1 (zombie on non-reaping init): no change, hosts reap
f2db1e4 2026-10-23 docs(px8): decision row F16k (Task 16 native run: client 5 s timeout for whole run, unclosed row on disconnect)
612e4fc 2026-10-23 fix(px8): seat-run waits for the run, and a lost client never leaves a row open
c5ceb66 2026-10-23 fix(px8): a client lost before acceptance never leaves a row open
fec03c4 2026-10-23 test(px8): an EOF before acceptance is kept when the accepted frame is delivered
784e153 2026-10-23 docs(px8): decision row F16k landed (F16k, F16k-2, F16k-3; CR-16k3 OK)
57586fb 2026-10-23 docs(px8): decision row F16k gate + Task 16 run: F16l (Pi session env) and QA16-D driver fixes
f1f391a 2026-10-23 fix(px8): Pi seats get the session directory under the name Pi reads
370a3b9 2026-10-23 docs(px8): decision row F16l + QA16-D landed (CR-16l Sol OK)
96afe19 2026-10-23 docs(px8): design review of runner startup serialization, fix task F16o
72ea927 2026-10-23 docs(px8): third design review of runner startup, fix task F16p
38a3956 2026-10-23 fix(px8): the runner releases the startup lock once it is ready
2d6dda3 2026-10-23 fix(px8): control-directory denials carry the anjir message
9264a8c 2026-10-23 fix(px8): runner shutdown removes only its own record under the startup lock
a84dabe 2026-10-23 test(px8): fixture runner daemons stop cooperatively with a deadline
c6ef342 2026-10-23 fix(px8): the runner startup lock is handed to the spawned daemon by fd
2faa0b0 2026-10-23 fix(px8): every runner daemon takes the startup lock itself; no handoff
21fccb3 2026-10-23 fix(px8): locked runner identity reads and ps calls are bounded
164897e 2026-10-23 test(px8): bounded identity regressions prove the timeout and fail fast
c89fd96 2026-10-23 docs(px8): decision row F16m-F16q landed (CR-16p Sol OK, F16q pm-verified)
5b3e3eb 2026-10-23 test(px8): policy-expansion production-root check ignores the test's own temporary area
4291c94 2026-10-23 fix(px8): read process identity through sysctl KERN_PROC on macOS (no setuid ps exec inside seats)
afd20b4 2026-10-23 test(px8): no setuid ps exec from test helpers inside seats (F16s-3)
0387824 2026-10-23 fix(px8): census proves the kernel record size; identity regression checks values without ps (F16s-4)
d2f214f 2026-10-23 test(px8): changed-stride census regression uses real records and fails without the size proof (F16s-5)
70cc504 2026-10-23 docs(px8): F16s design review and landing rows (CR-16s3 Sol OK); Task 17 go-ahead recorded
21d219e 2026-10-23 test(px8): child status files are published atomically before the parent reads them (F16t)
8a41f84 2026-10-23 docs(px8): F16t landing row (CR-16t Sol OK)
b06a452 2026-10-23 test(px8): isolate inherited seat run marker (F16u-1)
4075f17 2026-10-23 test(px8): honor 43-byte TMPDIR budget (F16u-2)
f892379 2026-10-23 test(px8): quote release gate shim paths (F16u-3)
8f90baf 2026-10-23 test(px8): retain tracked project file in release fixture (F16u-4)
710db5f 2026-10-24 test(px8): retain seat fixture context through hook isolation (F16u-5)
4807078 2026-10-24 test(px8): retain caller TMPDIR names in seat fixture test (F16u-6)
0fd8cdd 2026-10-24 test(px8): preserve compiler argv boundaries (F16u-7)
d748638 2026-10-24 test(px8): quote release git shim executable (F16u-8)
f0e8059 2026-10-24 test(px8): acquire inherited-context probe area (F16u-9)
d927602 2026-10-24 test(px8): clean simulated seat fixtures on failure (F16u-10)
2609db3 2026-10-24 test(px8): document seat context override rule (F16u-11)
87cc291 2026-10-24 test(px8): exclusive self-seed with cleanup first (F16u-12)
57fdc65 2026-10-24 test(px8): discriminating seed regression, close seed fd (F16u-13)
bb9c837 2026-10-24 docs(px8): F16u design review and landing rows (CR-16u4 Sol OK); pm errors 65-72
e5799c0 2026-10-24 test(px8): hook no-op stderr capture is free of earlier finalizers (F16v)
d91b33f 2026-10-24 test(px8): F16v comment states interpreter scope and deferred-cycle limit (fp-16v 1, 2)
73983de 2026-10-24 test(px8): hook no-op capture collects hook-created garbage inside the window (F16v-2)
f92ec44 2026-10-24 docs(px8): F16v landing and QA series 8 rows (CR-16v2 Sol OK); pm errors 73-84
ab005be 2026-10-24 test(px8): record Mac native acceptance (Task 16 series 9 all PASS); pm errors 85-88
a8cf0a6 2026-10-24 fix(px8): retry the WAL conversion while a peer first connector holds RESERVED (F17a)
5147e40 2026-10-24 fix(px8): VPS completion learns the leader from the requested argv (F17b)
4612d4e 2026-10-24 fix(px8): check the WAL mode, cover restore, loosen timing bounds (F17a-2)
1cc8895 2026-10-24 docs(px8): record F17a/F17b/F17a-2 landing; pm errors 89-92
1a93b79 2026-10-24 docs(px8): Task 17 VPS driver reviewed OK, gates green at 4612d4e
0d7e971 2026-10-24 fix(px8): installer probes strace -s with a value (F17c)
04ecb5c 2026-10-24 docs(px8): F17c landed; process errors 93-94
44b0d67 2026-10-24 fix(px8): VPS completion keeps the leader's traced exit status (F17d)
ae3e98c 2026-10-24 fix(px8): VPS completion reads the leader's terminal line after cancellation and at shutdown (F17d-2)
39ad40e 2026-10-24 fix(px8): VPS completion drains the trace on every backend-ended path (F17d-3)
0f833b8 2026-10-24 fix(px8): VPS completion names cancellation only when it happened (F17d-4)
36ae378 2026-10-24 fix(px8): VPS seat argv keeps multi-line elements (F17e)
9a3ff7e 2026-10-24 test(px8): Pi liveness foreign-pid subtest checks its precondition (F17f)
05a11b8 2026-10-24 fix(px8): VPS self-test trace is separate from the run trace (F17g)
159b944 2026-10-24 test(px8): VPS trace replacement tests discriminate inode and state reset (F17h)
6a7835e 2026-10-25 docs(px8): Task 17 pm records — design reviews U19/U21, threat boundary for test-tool reviews, errors 95-98
a4b7ac7 2026-10-26 docs(px8): Task 17 pm records — design reviews 3-6, U31 check and driver corrections, VPS series pf2 PASS
8de129f 2026-10-26 docs(px8): Task 17 seventh design review — Mac recorder host-delivery rule (pmfix3)
42c6aee 2026-10-26 test(px8): record Task 17 native acceptance (Mac 6 + VPS 8 all PASS); pm errors 99-110
5f024be 2026-10-26 docs(px8): Task 17 complete — both-host gates g17z green at 42c6aee
9530c3c 2026-10-26 fix(px8): runner daemon imports anjirlib from its source tree (D1); pm-launch AnjirError without traceback (D2)
ef34737 2026-10-26 fix(px8): drop redundant daemon PYTHONPATH prepend (CR R1)
df51b02 2026-10-27 fix(px8): live PM monitor ingests the Mac stream from the anjir home (D5); pm errors 111-115
3325474 2026-10-27 docs(px8): Task 18 install readiness, gate refs, §2.22 rows 116-122
5eb1185 2026-10-27 docs(px8): decisions row for the master integration e161164
4ca94ac 2026-10-27 release: 0.25.0 (PX8 process containment)
```

## Review trail

- Spec: BA rounds `docs/evidence/px8/ba-1-sonnet.md`, `ba-2-sonnet.md`, `ba-3-kimi.md`, `ba-4-kimi.md`, with pm answers `ba-*-pm-answers.md`; design reviews 1-14 in `.devrun/px8/design-review-*-report.md`.
- Plan: plan reviews and dry runs dr-1..dr-5 (`.devrun/px8/facts/dr-*`, `plan-*`).
- Code: per-task developer, gate and review records under `docs/evidence/px8/` (`dev-<n>-*.md`, `dev-<n>-gate.md`, `cr-*.md`); Task 17 QA driver rounds and the seven §2.2 design reviews of component `qa17-driver-cleanup` in `docs/decisions.md` (rows of 2026-10-25 and 2026-10-26).
- Release: Sol review of the master integration `r-0766c54e3ca5` OK with no finding (`.devrun/px8/facts/qa/cr-mi-sol.md`).
- Decision rows: every `docs/decisions.md` row naming PX8 from 2026-10-17 to 2026-10-27, last `5eb1185`.

## Baseline comparison

The F10/F11/F9 baseline comparison of §2.18 applies to F12 and F13 only. For the record, values derived from the report above as §2.18 defines them, without corrections: Spec+BA 103.2 active min; Plan+review+dry run 480.8; Dev 5474.8 (includes the 67 `luna-maya` QA rows, 1512.9 min, recorded as `develop`); first pass 0.0; QA 0.0; code-review rounds 101 (code-review seat in phase `code-review`); review 747.1 min; fix 547.1 min; code-review wall 11902.2 min; Wall 14174.6 min.

## Process lessons

Mistakes and rules of this slice are numbered in `docs/process.md` §2.22, rows dated 2026-10-17 to 2026-10-27 (rows 116-122 for Task 18 and the release, 123-124 for Task 20 and its documentation review; fix F20a, decision row "PX8 Task 20 documentation review"). The Task 20 docs commit added the PX8 supersession note at the head of the §2.22 rule list (old scan/override mechanisms).

## Plan ambiguities

No `.devrun/px8/plan-ambiguities.md` exists. The developer seats wrote their entries per task into the committed evidence directories; copied verbatim:

### `docs/evidence/px8/dev-3-mutation/plan-ambiguities.md`

Task 3

- Plan line 97/99/101 (Task 3 Files/Count), `.devrun/px8/facts/spikes-45-49/s48-sc.c:4`: **that path does not exist in this
  copy.** `ls -la .devrun/px8/facts/spikes-45-49/s48-sc.c` → `No such file or directory` (rc 1); the only surviving
  record of the helper source is `docs/evidence/px8/probes-pm.md:279,281`, which names `s48-sc.c` and says the raw files
  live under `.devrun/px8/facts/spikes-45-49/s48-*` (a `.devrun/` tree that this clone does not carry). Resolved: the
  convention the plan and spec §8 both state in words — `file-write-data`, the filter value `1 | 0x40000000` — is what the
  shim implements and what `test_native_helper` asserts on the source line; the anchor drift is recorded here rather than
  cited as read. The plan's own Task 3 line 102 already labels the helper's native precedence a Task-16 hands-on
  assumption, so nothing in Task 3 depends on the missing raw file.

- Plan line 101, `self_test(expanded, backend, run_id, python) -> dict`: the signature carries **no project id**, but the
  profile path is `<profile_root>/<p8>/<run>/seat.sb` and the plan's own step says "Runtime profiles immutable 0600".
  Resolved: the run area is `<area_root>/<p8>/<run>` (spec §14), so `self_test` reads the project prefix back out of
  `expanded["area"]` (`_area_project_prefix`) instead of inventing a second parameter, and writes the profile through the
  existing single `write_profile` writer. In production `profile_root` equals `area_root`, so the file is exactly the spec §6
  `<area>/seat.sb`; the carrier pins `profile_path(expanded, "p", run_id)` and the fixture keeps `profile_root == area_root`.

- Plan line 101, "Add `complete_mac(...) -> bool` ... return false with diagnostics on inability to prove emptiness": the
  declared return type is `bool`, so the "diagnostics" cannot be a return value. Resolved: the boolean is the whole return
  contract (the plan's step 1 says Task 3 "asserts only complete_mac's boolean return and lifecycle order flags"), and the
  diagnostic channel is the module's existing seams — every unprovable case (census error, helper error, reused pid, missing
  control file) returns `False` so the caller leaves the row active, which is the spec §8 behaviour. The row/diagnostic text
  belongs to the Task-8 orchestration that consumes this boolean.

- Plan line 99, "start−1s plus group": the plan does not say whether `SIGTERM` goes to the group when no member of the
  group was identified. Resolved: spec §8 says "send SIGTERM to the group **and** every profile-identified pid", so
  `_signal_round` signals each identity-checked pid and always the group, and `_signal_group` swallows `ProcessLookupError`
  for a group that has already exited. The carrier asserts both the pid and the group signal.

- Plan line 99, "unavailable backend/helper refuses before harness sentinel": the plan does not name how the backend binary
  itself is resolved. Resolved: one private seam `_backend_binary(backend)` returns the installed executable (`sandbox-exec`
  on Mac, `bwrap` on VPS) and refuses an unknown backend name; `self_test` also refuses the VPS backend on this branch
  (`sandbox-unavailable`) because spec §7/§8's bwrap/strace self-test is Task 4's step, so a Mac profile can never stand in
  for the VPS backend. The absent-binary refusal is its own patched subtest.

- Plan line 99, "Inject the backend execution callable as well as process census, clock and signal functions": the plan
  names no seam names. Resolved: `_run_backend`, `_clock`, `_sleep`, `_process_table`, `_signal_pid`, `_signal_group`,
  `_cancel_requested` (all private), plus the public `load_native_helper`/`self_test`/`complete_mac`; `_cancel_requested` is
  the cancellation seam Task 7 wires to the connection-bound cancel event, and Task 3's carrier patches it.

- Plan line 100, C return contract: the plan gives `int anjir_seat_member(...)` as the only exported name, but the return
  contract then cannot be asserted without a sandboxed process. Resolved: the decision is factored into an exported pure
  function `anjir_seat_verdict(int allow, int deny)` that `anjir_seat_member` returns, so the compiled shim's own decision
  code is what the carrier asserts (0/1/0/-1 matrix), and the two `sandbox_check` calls stay in `anjir_seat_member`.

- Plan line 97, Count "+3 (`test_self_test`, `test_mac_completion`, `test_native_helper`)": resolved as exactly three new
  methods in `tests/test_seat_sandbox.py` (5 → 8), with every case matrix a `subTest`, so discovery is 828.

### `docs/evidence/px8/dev-4-mutation/plan-ambiguities.md`

Task 4

Consistency with Task 3 (`docs/evidence/px8/dev-3-mutation/plan-ambiguities.md`): the choices below are additive.
The two Task-3 decisions Task 4 touches are kept: `self_test` still reads its project prefix back out of
`expanded["area"]` rather than gaining a parameter, and the Mac `self_test` still runs through the one
`write_profile` writer. Nothing here re-opens a Task-3 choice.

- Plan line 112, `trace_leader_event(line: str, state: dict, argv: list[str]) -> tuple[int | None, bool]`: the
  plan does not say what `state` carries or how an `execve` is matched to `argv`. Resolved: `state["leader_pid"]`
  is the only key the function writes (the caller may add its own), and the match is the **basename of the
  executed program** against `os.path.basename(argv[0])`. A wrapper's argv (a launch prefix around a harness)
  therefore still identifies the harness, and the requested arguments are not required to match one for one.
  `exit_group` is parsed as an ordinary line and is never terminal, as the plan requires; a truncated first
  argument keeps its raw text and cannot match, which is spec §7's "raw, never guessed" rule.

- Plan line 112, `complete_vps(*, backend: object, trace_path: str, argv: list[str], cancelled_at: float | None)
  -> dict`: the plan names no way to observe the bwrap process group or the PID namespace, and the binding brief
  forbids invoking bwrap. Resolved: two new private seams, `_backend_group(backend)` and
  `_namespace_alive(backend)`, both patched by every unit test. `_namespace_alive` reads
  `/proc/<backend pid>/ns/pid` in production, which is the namespace's own lifetime, and a read error is
  **unprovable** (the row stays active), not "gone".

- Plan line 112, "preserve raw command status and 126/127 executable failure semantics": the plan does not say how
  the two interact with a **missing identity**. Resolved: 126/127 with no `execve` ever matching the command is the
  harness executable failing to execute, so it completes the row with that raw status and a diagnostic naming the
  missing identity (spec §8: "Spawn failures retain 126/127 semantics"). Any other status with no identity is an
  identity failure: the bwrap group is killed at its bound and the row stays active (containment 2). An identity
  that **was** learned but whose terminal line never arrived before cancellation completes with the raw status,
  because the pid is attributable and the run was cancelled.

- Plan line 113, "Add `marker_probe(...)` shared with Mac ... VPS invokes separate equivalent bwrap and strace
  **-A**": the plan gives `trace_path: str | None = None` but not what Mac returns when no observer is supplied.
  Resolved: `observe` is optional; without it Mac still writes the ctl profile and runs the marker attempt, and
  reports `marker-missing` with a diagnostic. A missing marker is informational in both branches and never raises,
  so no report condition can change a gate exit (spec §8). The plan's `observe` callback receives
  `{run_id, control, trace_path, profile, argv}` — `trace_path` is `None` on Mac — and returns
  `{marker_seen, diagnostics}` exactly as Task 8's step says.

- Plan line 113, "Mac returns observation/drain result using an injected observer at this boundary": the plan does
  not name the control profile's message. Resolved from spec §6/§8: a control probe/marker profile carries the
  message `anjir:<run>:ctl` and **does not** allow the run's control literal, which is what
  `mac_profile(..., ctl=True)` produces. The ctl profile is written at `run_id + "-marker"` through the same
  `write_profile` writer, so it stays inside the runtime-roots provider and is immutable 0600.

- Plan line 113, "Preserve original trace flags including -s 4096, no writable control bind": the plan does not say
  where the multi-line marker probe source lives. Resolved: `vps_argv` rejects a newline in any argv element
  (spec §6 escaping), so both the VPS self-test probe and the VPS marker probe are written mode 0600 into the run's
  own granted `<area>/self-test/` directory and passed by path. No argv element carries a newline, and the probe
  file is inside a grant the run already has.

- Plan line 112, `vps_capabilities() -> list[str]` ("print unsupported legacy names, reject missing required
  equivalents/options"): the plan does not define a "family". Resolved: `REQUIRED_FAMILIES` groups every traced
  name into the native family it belongs to (`chmod` = chmod/fchmod/fchmodat/fchmodat2, `utimes` =
  utimensat/utimes/futimesat, and so on); a family passes when **any** member is recognized, and a family with no
  recognized member refuses backend setup naming that family. `LEGACY_NAMES` is the subset whose absence is only a
  printed diagnostic because a newer architecture replaced it. `openat2` and `execve` are single-member families,
  so the plan's explicit "missing openat2/execve" refusal is exactly a missing family.

- Plan line 112, `vps_capabilities` option probing: the plan names no probe mechanism and the brief forbids
  invoking strace. Resolved: `_probe_environment()` is a private seam returning `{syscalls, options}`; production
  probes by running the tracer (`-e trace=<set>` for recognition, one run per required option), and every unit test
  injects its own mapping, so no test needs an installed strace or a host option. A probe `OSError` becomes
  `sandbox-unavailable` rather than a silent empty set.

- Plan line 111, "Extend `test_self_test` from Task 3 for injected EROFS/unchanged-sentinel backend results via
  `_run_backend`": the Task-3 probe source hard-coded `EPERM`. Resolved: the probe config now carries `refusal`
  (`EROFS` on VPS, `EPERM` on Mac) and `_probe_failure` compares against it, so one source serves both backends and
  an injected Mac errno on the VPS run still fails. `PROBE_SOURCE` keeps its shape otherwise, so Task 3's
  `passing_probe` fixture only needed the config's `refusal` key read.

- Plan line 111, Count "+1 (`test_vps_completion`)": resolved as exactly one new method in
  `tests/test_seat_sandbox.py` (8 → 9) with every case matrix a `subTest`; the Task-4 additions to `test_self_test`
  are new subtests in the existing method, no new identity. Discovery is 829.

- Plan line 111, "Assert append marker leaves original trace bytes intact": the plan does not say how the marker is
  observed in the trace. Resolved: the marker is "seen" when a complete line of the trace names the control target
  literally; the probe appends (`-A`) so the original bytes are a strict prefix, and the carrier asserts the full
  byte equality `original + appended` plus the unchanged prefix. A truncated path can never match, per spec §7.

- Plan line 111, "Assert ... marker absent stays informational": the plan does not say what a *successful* marker
  probe that leaves no trace line means. Resolved: the VPS marker result is `marker-seen` only when the trace names
  the target; otherwise `marker-missing` with a diagnostic, and a probe exit outside `{0, 1}` adds its stderr as a
  further diagnostic. Neither branch raises and neither is a verdict, so Task 8 can record the marker without a
  report condition changing the exit.

### `docs/evidence/px8/dev-5-mutation/plan-ambiguities.md`

Task 5

- Plan line 123, "Table-drive the entire spec §7 write/metadata set": the §7 trace set contains **non-write** calls
  (`exit_group`, `chdir`, `fchdir`, `clone`, `clone3`, `fork`, `vfork`, `execve`) as well as the write/metadata
  families. Resolved: `seat_reports.WRITE_SYSCALLS` is the write/metadata subset and `NON_WRITE_SYSCALLS` is the
  eight state/identity calls, and the carrier asserts the partition equals `seat_sandbox.TRACE_SYSCALLS`
  (`set(TRACE_SYSCALLS) - non_write == WRITE_SYSCALLS`). The parser consumes the non-write calls for cwd,
  inheritance, process naming and result classification but never emits a row for them. The set is written out in
  `seat_reports` rather than imported, so the parser has no dependency on the backend module; the equality
  assertion keeps the two definitions from drifting.

- Plan line 123, "Assert first-match §10 precedence for EROFS/EACCES/EPERM/EXDEV": §10's rule 1 is "refusal result
  and resolved path matching a null-VPS-grant list entry". Resolved: the null-grant list is exactly the policy's
  entries whose `vps_grant` is null (spec §5: file/pattern entries with `null`, never a directory), matched by
  exact path for `file` and by anchored full-path pattern for `pattern`; a **truncated** path never matches,
  because it is not resolved. Rule 2 applies to the *first* target in argument order that is not a rule-1 match,
  which is why a two-path `rename` whose **second** path is a null grant is `expected-denied` (asserted).

- Plan line 124, `parse_trace(...) -> tuple[list[dict],list[str]]`: the plan does not say what the second element
  contains. Resolved: report **warnings only** (unexpected-success diagnostics, `CLONE_FS` limitation, trace
  problems), never a verdict, per §10 ("Trace integrity/path accuracy does not determine the gate") and the plan's
  "No parser return is a containment verdict". A warning is a `str` so it can be printed in the report footer;
  `CLONE_FS` is worded "report limitation, not an enforcement input".

- Plan line 124, "report dict matches §11 excluding auto id": `seat_write_reports.source_key` is `<run>:trace:
  <offset>:<target-index>` and the index is per **call**, not per row, so a `renameat2` that writes two shared
  targets stores `...:0` and `...:1` (asserted) even though only one row per target exists. Resolved:
  `parse_trace` carries a private `target_index` key that it replaces with `source_key` before returning, so the
  public dict has exactly the twelve §11 columns.

- Plan line 124, "Preserve raw detail and ingestion timestamps where no syscall time": resolved as
  `detail = {syscall, args (decoded), raw_args (as printed), write_paths, truncated, unresolved, result, errno?}`
  and `at = the -tt epoch when the trace has one, else the ingestion time captured once per `parse_trace` call`.
  A truncated path is stored raw with `truncated: true` and `unresolved: true`; it is never guessed and never
  resolved against a grant (asserted, including that a truncated prefix of a shared path is `unresolved`, not
  `allowed-shared`).

- Plan line 124, "distinguish missing trace warning from inability to prove enforcement/completion": resolved as
  two different return channels. A missing/unreadable/absent trace path is an `ingest_trace` **warning** string
  beginning `trace-missing:` and ending "This is a report warning, not an enforcement or completion verdict."
  Enforcement/completion are not representable in this module at all — `parse_trace`, `insert_reports` and
  `ingest_trace` return no boolean, no exit code and no `complete`/`verdict` field, and the carrier asserts no
  banned key appears in a row's `detail`. The later Task-8 orchestration is the only place those are decided.

- Plan line 123, "success shared target count per path": §10 rule 3 says "one row per shared write target" and
  `count` in §11 is the duplicate-event count. Resolved: a successful multi-target shared call emits one row per
  shared target with `count = 1` each (a `renameat2` of two shared paths gives two rows, two source keys); `count`
  stays `1` for trace rows because a trace line is one event, and the plan's "count" language is satisfied by
  counting rows per path. The `count > 1` form belongs to Task 6's Mac duplicate expansion, not to this parser.

- Plan line 123, "Control paths excluded before classification": the policy snapshot carries `control_dir`, so
  resolved as "a target under `policy['control_dir']` is dropped before any rule sees the call", asserted both for
  a success and a refusal and for a control path that would *also* match a null grant (exclusion first).

- Plan line 123, "CLONE_FS inaccurate paths remain reports only": resolved as a `CLONE_FS` warning string plus
  normal report rows; there is no rejection, no grant widening and no new class, and the carrier asserts the row
  is still produced with the tracked cwd.

- Plan line 125, "verify parsing same trace twice leaves same row count": resolved as an in-test double
  `ingest_trace` on one ledger with a five-row fixture (row count, `COUNT(DISTINCT source_key)` and the class
  multiset all unchanged), rather than a separate command, because the property is a ledger property.

- Plan line 125, "Task-5 mutations": the plan's own class table puts `seat_reports.py` and
  `tests/test_seat_reports.py` in class **(b)** and Task 5 changes no class-(a) module, so the manual table
  applies and no mutmut run is required (recorded in `DISPOSITIONS.md` §1). Rows M14/M15/M2b are expanded into 52
  independent edits; no edit is counted twice.

- Plan line 121, "Count: +4 ... cumulative +15, **833**": resolved as exactly four new discovered methods in
  `tests/test_seat_reports.py` (`test_trace_syscalls`, `test_trace_paths`, `test_trace_classifier`,
  `test_trace_interleaving`, in a new `TraceTest` class), with every case matrix a `subTest`, so discovery is
  829 + 4 = 833 (measured on both interpreters).

- `.devrun/px8/facts/plan-5/`, `.devrun/px8/facts/dr-4/` and `.devrun/px8/facts/spike-54/stream-head.ndjson` are
  named by the plan but **absent in this clone** (`ls -d` → rc 1; `.devrun/` is git-ignored). Recorded, not used:
  the plan's mechanism text and `docs/evidence/px8/probes-pm.md` spike 58 are the authority for the trace shape
  and per-pid cwd tracking. This is the same drift Tasks 3 and 4 recorded.

### `docs/evidence/px8/dev-6-mutation/plan-ambiguities.md`

Task 6

- Plan line 133, "Add failing methods using representative supplied lines (`.devrun/px8/facts/spike-54/
  stream-head.ndjson`, plus generated malformed/partial cases)": `.devrun/` is git-ignored, so the file exists in
  this copy but a committed test must not reference it. Resolved as the brief orders: the two supplied lines are
  copied **verbatim into the test module** as `SPIKE54_HEADER` and `SPIKE54_EVENT` (the latter split across
  adjacent string literals for line length; a probe confirmed the joined literal is byte-equal to the file's
  second line, 1029 bytes, and the run tag `anjir:s54:a` is asserted to join run `s54:a`). Every other case is
  generated (`mac_event`/`sandbox_line`).

- Plan line 133, "Cover tagged process/name/pid/time/operation including generic file-write*": the supplied line
  carries the deny message and the tag, and the composed message form is
  `Sandbox: <proc>(<pid>) <action>(<n>) <operation> <path>`. Resolved: one regex
  (`MAC_MESSAGE_RE`) decodes process, pid, action, operation and the optional path; `file-write*` is kept
  verbatim as the operation (it is the operation name spike 36/54 record for a refused time change), never
  normalised to `file-write-times`. The matrix covers all eight observed generic names.

- Plan line 133, "N duplicates": §9 says "Duplicate-report counts expand the named event's count" and the
  supplied duplicate key (spike 53) is `(machTimestamp, traceID, processID)`. Resolved: the duplicate identity is
  `(run_id, (traceID, machTimestamp, processID), eventMessage)`, so N identical records give **one row with
  `count=N`**, and `detail["duplicates"]=N`. The same write at a *different* offset/traceID is a distinct event
  with its own source key (asserted), because §9 also says "do not collapse legitimate repeated writes at
  different offsets".

- Plan line 133/136, "ctl suppression/marker diagnostics": resolved as suppression **before** classification, by
  tag (`anjir:<run>:ctl`) and by path (under `policy["control_dir"]`), counted in a
  `ctl-suppressed: <n> control event(s) ...` warning; a `:ctl-<purpose>` control target observed for a known run
  adds `marker-seen: <run>` and nothing else. A missing marker adds **no** warning of its own (it is not a
  failure), which is asserted both ways.

- Plan line 133, "closure late=1 preserving class": resolved as `late = 1` when ingestion happens after the run
  row's `ended_at` (`started_ingest > ended_at`), for every class, with the class unchanged; open rows stay
  `late=0`. The carrier asserts all four classes both closed and open in one stream.

- Plan line 133, "two ledgers and inode/truncation generation replacement": resolved as one cursor row **per
  ledger per source** (`seat_recorder_cursors.source` is the absolute stream path), so two ledgers ingest the same
  bytes independently. The generation is `<device>:<inode>` and changes only on inode replacement or truncation
  (`_generation_next` appends `:2`, `:3`, ...); a normal restart keeps the generation and the stored offset. The
  test file is *replaced* (`os.replace`) for the inode case, never rewritten in place, so the two cases are
  distinguishable.

- Plan line 135, `ensure_mac_recorder(anjir_home: str) -> dict`: the plan does not say how a test may spawn a
  *fixture* recorder instead of the live `/usr/bin/log`. Resolved with a keyword-only test seam
  `ensure_mac_recorder(anjir_home, *, recorder_argv=None)`: production passes nothing and uses exactly
  `MAC_STREAM_ARGV`; the fixture passes a python script. `recorder_main` takes the same seam as
  `recorder_main(anjir_home, *, argv=None)`. No production bypass flag is added, and no test starts the real log
  stream.

- Plan line 135, "One lock/pid record ... at install home, not served ledger directory": resolved as
  `<anjir_home>/runner/{mac-stream.ndjson, mac-recorder.json, mac-recorder.lock, databases.json}` — the install
  home is the only input, so a per-request `ANJIR_DB` cannot derive a second recorder. The test asserts no
  `runner/` directory appears next to the ledger.

- Plan line 135, "Validate reuse by exact command/predicate/start identity, not pid alone": resolved with four
  independent restart reasons — `argv-mismatch` (argv or predicate), `pid-dead`, `start-mismatch` (stored start
  identity vs the live `ps -o lstart=`), `stream-mismatch` — each asserted, and each restart **leaves the previous
  recorder running** ("runner termination/reinstall does not kill it"). A replacement writes the new record
  atomically (`_atomic_json` → temp file + `os.replace`).

- Plan line 135, "own session and /dev/null stdin": resolved as a double fork (`_spawn_detached`): the recorder is
  reparented with `setsid()`, `stdin`/`stderr` on `/dev/null` and `stdout` on the append stream, so the launcher
  holds no `Popen` for a process it must never wait on and leaves no zombie. The fixture asserts its own
  `getsid(0) == getpid()`, that `os.read(0, 1) == b""` **even when the launcher's own stdin is a data pipe**, and
  that its stdout is a file. `recorder_main` additionally dup2s its own stdin from `/dev/null` and stdout to the
  stream before `execv`, asserted in a child process whose captured stdout stays empty.

- Plan line 135, "Atomic databases.json stores absolute paths only": resolved as
  `{"version": 1, "databases": [<sorted absolute paths>]}` written by `_atomic_json`; a relative path raises
  `ValueError`. Return value is the sorted path list (the plan gives `-> None`; a return value is additive and the
  test asserts the file, not the return).

- Plan line 136, "re-read cursor **inside** it": resolved literally — `ingest_mac` opens `BEGIN IMMEDIATE`, then
  re-reads `seat_recorder_cursors` with the transaction already open, and a second connection's `BEGIN IMMEDIATE`
  is asserted to fail (`sqlite3.OperationalError`) from inside the patched `insert_reports`, proving the lock is
  held across the row write. Two injection points (rows insert and `_update_peak`) prove both "rows then cursor"
  and "cursor then rows" failures roll back together.

- Plan line 136, "Store expanded policy per run for future classification": resolved as reading
  `seat_runs.write_list_json` (Task 1's column) at ingestion time; a run whose snapshot is absent or unparsable
  classifies with an empty policy rather than raising. The carrier seeds the snapshot through `seed_run`, and
  `M17c` proves the stored snapshot (not a "current" policy) is the input.

- Plan line 136, "late reports update peak across overlapping intervals even after closure": resolved as the peak
  being recomputed from **all** rows in the ledger per ingestion, restricted to seconds overlapping the run's
  `[started_at, ended_at]`, then `MAX(COALESCE(recorder_peak_rate,0), peak)` so a stored maximum never falls. The
  carrier closes both runs, then ingests two events of the *other* run in the same second and asserts both peaks
  rise to 3.

- Plan line 136, "No rotation, no gap rows or judgments; include size/restart warnings": resolved as a
  `stream-size: <n> bytes retained; no rotation in PX8` warning on every ingestion, a `recorder-restart:` warning
  only on generation change, and **no** new report class anywhere (asserted: `reports.CLASSES` is still exactly
  the four §11 names, and no warning contains "verdict"/"exit").

- Plan line 136, "Add private spawned fixture recorder to `test_recorder_restart`": resolved as a spawned python
  script that runs the real `recorder_main` with a fixture stream argv, controlled by `more`/`stop` files in its
  own directory; every spawned pid is recorded and terminated in `tearDown` **before** the temporary directory is
  removed, and each pid is asserted gone. No real `log stream` is started anywhere.

- Plan line 137, "Run `U test_seat_reports.py`, mutations, S (839 assumption)": measured 839 on both interpreters,
  so the plan's cumulative figure is confirmed rather than assumed. The plan's class table makes this task's
  module class (b), so the mutation step is the manual table (29 edits) and not mutmut.

- Plan line 129 (Task 6 "Files"), "modify `anjirlib/core/seat_reports.py`, `tests/test_seat_reports.py`": both
  are the only files changed. `db.py`, `seat_runs.py`, `context.py` and `refresh.py` are untouched, which is what
  keeps this task out of mutmut.

- Plan line 132, "Count: +6 ... cumulative +21, **839**": resolved as exactly six new discovered methods in
  `tests/test_seat_reports.py` (`test_mac_decode`, `test_mac_duplicates`, `test_cursor_atomicity`,
  `test_recorder_restart`, `test_mac_marker_rate`, `test_late_reports`, in a new `MacTest` class), every case
  matrix a `subTest`, so discovery is 833 + 6 = 839 (measured on both interpreters).

- `.devrun/px8/facts/plan-5/`, `.devrun/px8/facts/dr-4/` are named by the plan but **absent in this clone**
  (`ls -d` → rc 1; `.devrun/` is git-ignored). Recorded, not used. The supplied spike-54 fact directory is present
  and was read as test input (its content copied into the test module, per the brief).

### `docs/evidence/px8/dev-7-mutation/plan-ambiguities.md`

# PX8 Task 7 — plan ambiguities and recorded choices

Plan revision 5, Task 7 (lines 140–150). Choices stay consistent with
`docs/evidence/px8/dev-3-mutation/plan-ambiguities.md`, `dev-4-mutation/plan-ambiguities.md`,
`dev-5-mutation/plan-ambiguities.md` and `dev-6-mutation/plan-ambiguities.md`: one discovered method per counted
name, every case matrix a `subTest`, a private test seam instead of an invented production parameter, class (b)
means manual mutation rows, and `.devrun/` fact paths named by the plan are clone-local so the plan's mechanism
text is the authority.

Task 7

- Plan line 146, "extend test_protocol_frames with command-convention byte-budget subtests, including over-budget
  fixture rejection before bind": resolved as three assertions in one method — the production endpoint text is
  exactly §3's two paths and within 103 bytes; the fixture endpoint is below the 43-byte TMPDIR root with a
  9-byte component and a ≤51-byte suffix; and a 90-byte-name fixture is refused by `check_endpoint` **before**
  `serve` creates its directory (asserted by the absent directory and an empty handler list). No fixture ever
  binds a path outside the budget.

- Plan line 146, "Use runtime_roots and explicit fixture endpoint beneath owned TMPDIR": the transport itself
  needs no `runtime_roots` (it owns only the endpoint); the *task's* tests use one owned `tempfile.mkdtemp(prefix='',
  dir=os.environ['TMPDIR'])` root, and each endpoint is `<root>/<short name>/sock`. `runtime_roots` remains the
  seam for areas/profiles/control and is exercised by Tasks 2/3/4/8/10. Recorded rather than inventing a
  production `runtime_roots` call inside `seat_runner` that spec §3 does not ask for.

- Plan line 146, "kernel peer credentials": resolved as one private seam `_peer_pid_uid(sock)` that uses
  `LOCAL_PEERPID` + `getpeereid` on Darwin and `SO_PEERCRED` on Linux, plus `_start_epoch(pid)` from
  `ps -o lstart=`. `peer_identity` fails closed on any unavailable getter (asserted twice, once per getter).
  Tests use a real `socketpair`, so the kernel really reports this process's pid/uid.

- Plan line 146, "nested group/profile/namespace peer refusal, PM peer accepted": `validate_peer(peer, active)`
  is a pure function over active-row dicts; the profile/namespace membership lists are the `members`/`namespace`
  keys those rows carry. Task 8 wires `_active_rows()` to the served ledger. Recorded: the transport ships a
  private `_active_rows()` returning `[]` because Task 7 owns no storage; the peer rule is therefore fully
  unit-tested through the pure function and through a patched `_active_rows`, and the production read is Task 8's
  named edge (plan line 147 "Task 8 wires production main/orchestration").

- Plan line 146, "concurrency not globally serialized": asserted with a `threading.Barrier` in the handler — two
  connections must both be *inside* the handler before either may leave — rather than with a timing threshold
  alone (a duration bound is kept only as a secondary sanity check).

- Plan line 146, "stale socket handling under lock only": resolved as (a) `serve` takes the flock before
  `_claim_endpoint`, (b) a live endpoint is refused with "already serving" and the socket is untouched, (c) a
  dead socket is unlinked only inside the lock, (d) a concurrent `serve` **waits on the flock** and takes over
  after the first stops. The handover case is asserted by the socket inode changing and by the takeover actually
  serving a connection — not by `runner.json`'s pid, because both servers share one process in the fixture (see
  the report's mistake 2).

- Plan line 146, "wrong owner/symlink/non-socket untouched": three separate assertions, each checking the path
  still exists with the same kind afterwards, plus a patched `_expected_uid` proving the foreign-owner refusal
  does not remove the socket.

- Plan line 146, "CLOEXEC and leak checks on every error path": resolved as (a) every received descriptor is
  marked non-inheritable immediately on arrival, (b) a child spawned with `close_fds=False` sees none of them,
  (c) the process descriptor count is compared before/after each rejected request with the fixture server fully
  joined, and (d) the runner closes its received descriptors on every finish path (`M19j`). Recorded choice: the
  descriptor-count check is taken **around** the server (before `serve`, after its join) because a fixture server
  lives in the test process; a count taken while the server is running measures the server, not a leak.

- Plan line 146, "Verify fd stdin byte identity, merged fixture log, broken caller stdout does not change command
  result": the fixture handler reads `conn.stdin` and compares bytes; the child writes stdout and stderr into one
  log file (asserted `out`, `err` in order, with explicit flushes); the broken-stdout case closes the read end of
  a pipe, asserts `conn.stdout_broken` after the first `say`, and asserts the child's exit 7 is still the
  client's status.

- Plan line 146, "Cancellation tests use connection-owned fixture process groups, ignored client signals,
  SIGINT/TERM/HUP forwarded once, first received signal return rule, immediate cancellation deadline, disconnect
  after acceptance kills/drains, foreign connection cannot cancel": each is its own `subTest`. "Immediate
  deadline" is measured as ≥0.9 s and <5 s from the signal to the client's return, with the fixture child
  ignoring TERM so the handler must escalate to KILL. Recorded choice: the fixture handler performs the TERM →
  1 s → KILL escalation itself (the connection owns its group); the transport's job is to deliver exactly one
  cancel per signal and to report 128+first signal, which is what is asserted.

- Plan line 147, `recv_frame(sock, *, descriptors: int = 0)`: implemented exactly, with one documented extension —
  `descriptors=None` means "accept what arrives and let the caller decide". The server needs it because the
  expected count depends on the payload's `mode`, which is only known after the frame is decoded. The client
  always passes `descriptors=0`.

- Plan line 147, "The generic serve handler is mandatory, injected only by test or production wiring, never a
  permissive default": `serve(endpoint, handler, stop)` has no default for `handler`; the test asserts the
  signature's parameter has no default and that calling without it raises `TypeError` without creating a
  directory. `seat_runner.main` ships a **transport-only** refusing handler (`_refusing_handler`) because Task 7
  must not orchestrate; Task 8 replaces it. Recorded: that handler refuses rather than executing anything, so it
  cannot be mistaken for a permissive default.

- Plan line 147, "Task 12 alone calls ensure_runner in production, never seat-run": `ensure_runner` exists and is
  tested only through a fixture daemon script (patched `_daemon_argv`); nothing in this task calls it from
  `run_seat` or the CLI.

- Plan line 147, "5-second readiness are exactly §3": `READY_TIMEOUT = 5.0`, asserted by measuring a real first
  start (<5 s) and by the startup-flock test. The flock wait is bounded by the same value and raises a named
  error instead of blocking forever (a hang here cost one run; see the report).

- Plan line 147, "runner.json identity": `{pid, start, protocol, endpoint}` written atomically at 0600 in the
  endpoint directory, removed by the daemon that wrote it (and only if the socket inode is still its own).

- Plan line 148, `request_run(payload, stdin, stdout, stderr) -> int`: implemented with the four §3 response
  frames plus the `cancelled` acknowledgement this client consumes and ignores. Recorded choice: the recorder
  factory is a private seam `_runner_client()` (patched in every test) so no test can reach the production
  endpoint, and the function takes no endpoint argument (the plan's signature has none).

- Plan line 148, "The handler context provides accept(frame), diagnostic(text), finish(frame)": implemented as
  `Connection.accept(run_id)`, `diagnostic(text)`, `finish(payload)` plus `say(text)` (the ordinary
  start/end lines on the caller's stdout descriptor, which §3 assigns to the runner). Recorded: `accept` takes the
  run id rather than a whole frame because §3's `accepted` payload is exactly `{run_id}`; the fixture handler is
  the only caller.

- Plan line 148, "Preserve signal handlers, including SIG_IGN, and status rule": `request_run` installs a forwarder
  only for signals whose current disposition is not `SIG_IGN`, restores the previous handlers in `finally`, and
  returns `128 + received[0]` when any signal was received. Recorded extension: a call from a non-main thread
  installs nothing (Python forbids it), which the concurrency tests rely on.

- Plan line 149, "Native peer credential getters must fail closed on unavailable/error; no caller-supplied pid is
  trusted": both getters are patched to raise and the call must raise `AnjirError("peer identity unavailable")`;
  the payload schema rejects `pid`/`peer_pid`/`uid` as unknown fields, and the handler is proven never to run.

- Plan line 149, "mutations": class (b) by the plan's table, so 44 independent manual edits (M18 27, M19 9,
  M20 8), all killed, in `DISPOSITIONS.md`. Recorded: the parts of the M19/M20 rows that belong to Tasks 8/9
  (daemon env, eleven removals, guard transaction, override, brief/log/ledger/project/harness validation) are
  named as not applicable at this boundary rather than mutated against code that does not exist.

- Plan line 144, "modify `anjirlib/core/seat_recorder.py` only to add transport helpers, leaving current
  `run_seat` active until Task 9": `run_seat` is byte-identical apart from the module import line (the new code
  needs `threading`); `U test_seat_runs_process.py` stays green (`Ran 12 tests`, `OK`), which is the boundary
  evidence that the old CLI path still works.

### `docs/evidence/px8/dev-8-mutation/plan-ambiguities.md`

# PX8 Task 8 — plan ambiguities and recorded choices

Plan revision 5, Task 8 (plan lines 152–175), spec §3–§5, §7, §8, §14. Choices stay consistent with
`docs/evidence/px8/dev-1-deepseek.md` §7, `dev-2-mutation/plan-ambiguities.md`,
`dev-3-mutation/plan-ambiguities.md` … `dev-7-mutation/plan-ambiguities.md`: one discovered method per counted
name, every case matrix a `subTest`, a private seam instead of an invented production parameter, class (b) ⇒
manual rows, and `.devrun/` fact paths named by the plan are clone-local so the plan's *mechanism* text is the
authority.

Task 8

- Plan line 154, "modify `anjirlib/core/{seat_runner,seat_recorder,seat_runs,seat_sandbox}.py`": all four were
  modified. `seat_recorder.py` keeps `run_seat` active (Task 9 switches the CLI), so the only changes there are
  the private `_resolve_run_actor` **forwarding shim** (its body moved to the runner) and the
  `refusal not recorded` client line. `seat_sandbox.py` gained the deployment-status check plus the pure
  brief/git-root readers; `seat_runs.py` gained only the trailing `run_id` on `_start`/`start`; the orchestration
  itself is in `seat_runner.py`.

- Plan line 156, "Add the three failing methods with §3–5 matrices": three methods in
  `tests/test_seat_runner.py` — `test_refusal_rows` (`RefusalRowsTest`), `test_path_validation`
  (`PathValidationTest`), `test_brief_validation` (`BriefValidationTest`). Every case matrix is a `subTest`; the
  shared fixture is `OrchestrationFixture`, which carries **no test method** so discovery counts exactly three
  (it is also instantiated directly by one `test_disconnect` subtest).

- Plan line 156, "extend existing `test_runner_reuse` for bootstrap wiring and `test_disconnect` for ordered
  lifecycle/cancel assertions": two subtests in `test_runner_reuse` (`ensure_mac_recorder` runs before start and
  before reuse; the real seam body calls it on Mac and is a no-op on the VPS) and one in `test_disconnect`
  (a disconnect during a run still completes, marks, ingests and closes, in that order, with the cancellation
  bound recorded first). No method was added to either class.

- Plan line 156, "Pin concurrent guard/start under one transaction": asserted **deterministically** — a watched
  `seat_runs._start` records `conn.in_transaction` and a watched `guard_rules` records the same, so the
  insertion must observe an open write transaction. The two-thread barrier case is kept as the behavioural
  complement (`first` blocks inside `guard_rules`; `second` may not enter it until `first` commits). Recorded
  choice: the transaction membership is the pinned property, because a barrier-only assertion is scheduling-
  dependent on Linux.

- Plan line 156, "On unreachable storage `handle_request` sends a refused frame with no run_id and status 2;
  `seat_recorder.request_run` prints exactly `anjir: seat-run: refusal not recorded: <reason>`": the runner's
  message begins with the constant `ORPHAN_REFUSAL = "refusal not recorded"`, and the client strips that prefix
  so the printed line is exactly the plan's text. Every storage refusal (`_validate_storage`) uses it; a routable
  refusal never does.

- Plan line 156, "In `test_refusal_rows` add ready=true/current deployment hash, false, absent, malformed and
  stale-hash VPS Claude status subtests using distinct cwd/area values": the five cases use distinct logs (hence
  distinct areas, since the area is derived from the run id) and, for the two hash cases, two different area
  values inside `test_refusal_rows`'s "the status hash is the deployment hash" subtest. Recorded choice: the plan
  says "distinct cwd/area values", but `cwd` is fixed by the git-root rule (§4), so distinctness is achieved on
  the *area*, which is the value the ledger hash covers. Changing `cwd` per case would test the git-root refusal,
  not the status.

- Plan line 158, `validate_launch(payload, *, uid) -> dict` — implemented with exactly that name and keyword-only
  `uid`. It returns the canonical cwd, git root, project, log, slice, harness and the brief record
  (`path`/`bytes`/`sha256`/`stored`), so the caller's read bytes are the launched bytes.

- Plan line 158, `allocate_area(project_id, run_id, platform) -> str` — implemented as written; it consumes the
  Task-2 `runtime_roots` provider, creates the area exclusively (`os.mkdir`, never `makedirs` on the final
  component), verifies every ancestor for symlink/ownership and forces 0700. Recorded choice: the plan assigns
  the full acceptance matrix to Task 10, so this is only the allocator orchestration needs now (collision
  retry, full-id row keys and the retained-area matrix stay Task 10's).

- Plan line 158, `handle_request(frame, fds, peer, connection) -> None` — the transport calls it as
  `_serve_request`, and `main` installs that handler. `peer` is unused inside because the transport already
  refused a bad peer (spec §3's order); the parameter stays for the signature the plan names.

- Plan line 158, "Production daemon entrypoint `python -B -m anjirlib.core.seat_runner`" — kept, with one added
  private flag `--anjir-home HOME` (the installation home whose served-ledger list, recorder stream and
  deployment status the daemon uses). Recorded choice: `_daemon_argv` is a private seam already patched by every
  test, so the flag is only observable in production; the alternative (reading `~/.anjir` inside the daemon)
  would make the home untestable without patching a module constant.

- Plan line 158, "`seat_reports.register_database(anjir_home, db_path)` after peer and storage validation and
  before any run insertion" — one call site in `handle_request`, immediately after `_validate_storage` and before
  the run id is drawn, so **both** modes register the ledger they write to (a refusal row is a run insertion).
  The earlier duplicate inside `_execute` was removed when the mutation `M27-omit-register-database` proved it
  was a second, weaker mechanism.

- Plan line 158, "threaded connections each own ledger connection, short db.tx only; never hold a database
  transaction across command lifetime" — each request opens its own `db.connect(ledger)` in `_execute` and
  closes it in `finally`; the guard re-read + insertion is one `db.tx`; the leader/process-group update is a
  second short `db.tx`; the final close is a third. No transaction is open while the harness runs.

- Plan line 160, "Move `_resolve_run_actor` ownership from recorder into runner (private name; not a moved-
  public-name map entry); keep a private recorder forwarding shim for its old `run_seat` actor call until Task
  9": done exactly — `seat_runner._resolve_run_actor` owns the body; `seat_recorder._resolve_run_actor` is a
  one-line shim calling it. No `MOVED_NAME_OWNERS` entry was added (the name is private on both sides).

- Plan line 160, "Generate one run id before allocating its area and extend pure `_start` with trailing
  `run_id: str | None = None`, using the supplied trusted runner id or its old UUID default": the id is drawn in
  `handle_request` before `_validate_storage`… precisely before `_execute` allocates anything; `_start` keeps the
  UUID default when the argument is omitted. Recorded choice: `_guard_and_insert` calls the pure
  `seat_runs._start` (with the supplied id) and then sets the PX8 columns in the same transaction, rather than
  duplicating the INSERT. That keeps one row-construction site (the "single definition" the plan's M27 row
  depends on) while the runner owns the id.

- Plan line 160, "Runner opens log O_EXCL 0600": the open is the refusal for an existing final path, including a
  path that appears between validation and the open. Recorded choice: `_validate_log` deliberately has **no**
  separate `lexists` pre-check — the mutation `M20-skip-log-excl` showed a pre-check is a second, raceable
  mechanism; the single O_EXCL open is the authority and turns `FileExistsError` into the named refusal.

- Plan line 160's pinned call chain: implemented in `_execute`/`_finish_run` exactly as listed, with two
  documented deviations, both required by the spec rather than the plan's shorthand:
  1. `seat_reports.register_database` moved one step earlier, into `handle_request` (see above), because refuse
     mode writes a row too and spec §3 puts registration before *any* run insertion.
  2. `complete_mac` is called with the real `leader`/`group`/`allow`/`deny`/`member` values and `marker_probe`
     is only reached when it returns true, so "no completion proof means no marker, no ended_at" is structural,
     not a comment.

- Plan line 160, "daemon `main` loads persisted served database paths and calls `recover_pm_sessions(anjir_home)`
  before ready (Task 12 implements and wires recovery …; until then no PM recovery call/rows exist)": `main`
  loads nothing itself — `_active_rows()` reads the persisted `runner/databases.json` on every peer check, which
  is the property that matters here — and it makes **no** `recover_pm_sessions` call, as the plan says.

- Plan line 162, "Class-(a) seat_runs mutmut with the Task-8 single-file tests_dir": run exactly as the plan's
  block says (`tests_dir = ["tests/test_seat_runs.py"]`), stats preflight first, unchanged base compared on the
  same block. Recorded: 826 mutants / 744 killed / 37 survived / 45 no tests on the task result; 821/730/46/45 on
  the base; every survivor byte-identical to a base survivor; the three new-property survivors were killed by
  strengthening the existing `test_s04_start_then_finish` carrier, not carried. See
  `docs/evidence/px8/dev-8-mutation/survivors.md`.

- Plan line 162, "mutations M10/M12/M16/M18/M20/M27/M28 (each new-code survivor with a disposition)": 37
  independent manual edits, all killed, all restored byte-identically, all reruns green
  (`DISPOSITIONS.md`). Where a first pass *survived*, the test was strengthened rather than the survivor
  justified: `M28-hash-expanded-cwd` (added the deployment-vs-ledger hash subtest), `M28-allow-override-past-
  status` and `M28-ready-before-capabilities` (added a status-check recorder so the order is observable),
  `M27-bypass-complete-vps` (added the VPS lifecycle-order subtest), `M27-omit-ensure-recorder` (exercised the
  real seam body), `M18-accept-caller-db-before-peer` (added a symlinked-ancestor ledger case),
  `M20-guard-outside-transaction` (added the deterministic `in_transaction` assertion),
  `M20-skip-log-excl` (removed the redundant pre-check and asserted the race), and `M27-omit-register-database`
  (collapsed two call sites into one).

- Plan line 164, "S (848 assumption)": measured **848 tests, OK**, exit 0 — the plan's cumulative figure exactly.

- Plan line 156, "No harness sentinel on refusal": every refusal subtest compares the fixture harness sentinel's
  bytes before and after (not just existence), so an earlier successful run cannot mask a later refusal that
  launched the harness.

- Plan line 156, "Valid routable refusals are ended kind=refusal": every routable refusal asserts its **own** row
  by the id in the refused frame (not `rows[-1]`), its `kind`, its `ended_at` and its reason text.

- Plan line 156, "known nested seat diagnostics use its served ledger only": `_active_rows()` now reads every
  path in the persisted `runner/databases.json` (read-only connections, short timeout, unreadable ledger skipped
  with a diagnostic). A rejected peer still cannot select storage: the read happens in the transport before any
  payload is examined.

- Spec §8's Mac drain bound ("2 seconds after observing it, or up to 10 seconds without observation") is
  asserted with an injected clock and sleep, not a real 10-second wait: `_mac_observer` is driven by
  `seat_runner._clock`/`_sleep`, and the subtest counts the poll calls (≥9 and ≤12 unobserved; ≥1 and ≤4 after
  observation). Recorded choice: a wall-clock assertion would be a slow, flaky test of the same property.

- Spec §8's `complete_mac(leader=…)` signature takes a *live* Popen; the fixture child group is a real process
  group, and `complete_mac`/`complete_vps` are doubles. The success-path subtest asserts the whole run finishes in
  under 5 s, which is what caught a real defect: the cancel watcher was joined with no stop event, so every run
  waited the full 5 s join. It now polls a stop event (`CANCEL_POLL`), and the bound is asserted.

- `seat_runner` now imports `db`, `seat_reports`, `seat_runs`, `seat_sandbox`, `sessions`, `config`,
  `occupancy` and `roster` at module scope. The frozen F9 whole-suite patch-target scanner flagged an early
  version of the test fixture that called `mock.patch.object(target[0], target[1], value)` through a tuple — an
  unresolved receiver. Fixed by making every patch target a literal `mock.patch.object(module, "name", …)`; no
  scanner was edited.

- The `.devrun/px8/facts/{plan-5,dr-4}` and `.devrun/px8/progress.md` paths the plan names are **absent** in a
  clone (`.devrun/` is git-ignored). Recorded, not used: the plan's mechanism text is the authority, exactly as
  Tasks 3–7 recorded.

### `docs/evidence/px8/dev-9-mutation/plan-ambiguities.md`

Task 9

Consistency with the earlier ambiguity files (`dev-3/4/5/6/7/8-mutation/plan-ambiguities.md`): every choice below
is additive and keeps the earlier ones. In particular Task 8's choices still hold — `self_test` reads its
project prefix out of `expanded["area"]`, the Mac self-test runs through the one `write_profile` writer, the
daemon keeps its private `--anjir-home` flag, `_start` keeps its trailing `run_id`, and `_resolve_run_actor`
stays a private name with no `MOVED_NAME_OWNERS` entry (now owned only by the runner).

- Plan line 170, "First add `test_cli_guards` … Run `U test_seat_runner.py` and `U test_seat_runs_process.py`;
  expect old parser/local-spawn assertions to fail before the switch": the plan does not say *how* to show the
  pre-switch red state, because both files must stay green on the pre-switch tree for Task 8's gate. Resolved:
  the new/migrated tests were written first, then the **product** bytes were reverted to `872bbb6` and the four
  suites run (`.devrun/px8/dev/20261020T053017Z-red9-product-reverted.out`, copy
  `docs/evidence/px8/dev-9-mutation/red-before-switch.txt`): `test_seat_runs_process` 22 failures + 2 errors,
  `test_seat_runner` 3 failures + 5 errors, `test_seat_actor` 3 failures + 2 errors, `test_occupancy` OK (its
  only changed assertion, "no executed row", holds both before and after). The reverted product bytes were
  restored from saved copies and verified byte-equal (`restored ok`, SHA-256 printed for all three files).

- Plan line 171, "extend `run_seat(..., brief=None, resume_run=None)`": the plan does not say what a missing
  `brief` does when `run_seat` is called **in-process** by an existing test. Resolved: `brief=None` is a
  preflight refusal with the CLI's own message (`--brief FILE is required: every executable launch carries one
  brief`) only after the project identity is known, so `test_occupancy.py:test_t14`'s "not in the git index"
  assertion keeps its precedence; every in-process caller in the tests passes `brief=`. `resume_run` is accepted
  and refused with `--resume-run is not available yet` (Task 10 wires it).

- Plan line 171, "Snapshot absolute served state ledger via current bootstrap resolution, not daemon env":
  "current bootstrap resolution" is `db.db_path()` (the `ANJIR_DB` choice the CLI itself uses), resolved to an
  absolute path in the client. The runner never reads `ANJIR_DB`. The fixture runner therefore exports
  `ANJIR_DB` to every CLI subprocess it starts (`RunnerHarness.cli_env`), so no test can reach the real
  installation's default ledger.

- Plan line 171, "Retain the eleven removals/env-name-only diagnostics": the eleven removals now happen in the
  client (`seat_recorder._child_env`) and the *names* travel in the payload (`env_names`); the runner prints them
  on the start line. Resolved: `_child_env` is the single removal site, `env_names` is the single name source,
  and `test_s16_env` pins both (the child sees no secret, the start line names only variables).

- Plan line 171, "Send preflight refusals as refuse-mode requests, no fds": the plan does not say which CLI
  lines a refusal prints once the reason comes back from the runner. Resolved: the runner's `refused` frame text
  is the single source; the client re-shapes it into the historical lines only when every rule named is one
  `--override` may bypass (`model-separation`, `no-first-pass`, `claude-after-ok`, `claude-two-blocks`,
  `no-actor`), so a hard refusal (`no-project`, brief, log, ledger, harness, self-test) prints the reason alone
  and never the `--override` hint. `_RULE_SPLIT` splits a multi-rule reason on the rule names, not on `"; "`
  (an explanation contains `"; "` too).

- Plan line 171, "No seat-run call to ensure_runner and no local Popen": resolved as a structural fact, not a
  flag: `seat_recorder` imports no `subprocess`, and `run_seat` reaches the runner only through the private
  `_runner_client()` seam. `M19-recorder-local-spawn-fallback` proves the absence of a fallback.

- Plan line 172, "one explicitly started test runner": resolved as **one fixture runner per test** (a test
  Python script below TMPDIR importing the production `serve`/`handle_request`), started by
  `RunnerHarness.start()` and stopped by its registered cleanup with a bounded wait plus a `poll() is not None`
  assertion. The in-process carriers (`test_s19`, the CLI cases that cannot spawn a nested CLI) use
  `LocalRunner`, a `serve` thread on a *second* endpoint below the same TMPDIR, so the started fixture daemon is
  never touched by them.

- Plan line 172, "Retarget in-process race patches from recorder to runner (`test_seat_runs_process.py:395-446`),
  preserve race assertion": the line numbers name the pre-switch file. Resolved: the patches now target
  `seat_runner.seat_runs.guard_rules` / `seat_runner.seat_runs._start` / `seat_runner.db.tx` and the race
  assertion (`B must not enter guard_rules while A holds the transaction`, then exactly one executed row and one
  refusal) is unchanged in meaning. The subtest name and the method identity are the same.

- Plan line 172, "Existing tests whose deliberate child drops ledger or writes it (`test_seat_runs_process.py:97`)
  now assert refusal/no ledger mutation rather than grant ledger writes": that anchor is the
  `DROP TABLE seat_runs` child in `test_s09`. Resolved: the fixture backend has no sandbox, so a child *can*
  drop the ledger; the subtest now asserts the two properties that are still true and load-bearing — the served
  ledger is never a grant of the run it records (computed from the real `expand_policy`) and a close-time
  reporting failure is a diagnostic that never changes the client's raw status (`not finished in database`,
  exit 3). The real "child cannot write the ledger" property is a backend property verified by Tasks 16/17, and
  the plan's own text already defers it there.

- Plan line 172, "Repurpose no-project override cases to hard refusal, log fallback no longer accepted": resolved
  as hard refusal in both `test_s15` and `test_r02`, with `--override` still refused, no log created, one ended
  `kind=refusal` row, and `not started; --override REASON starts it` **absent** from stderr.

- Plan line 172, "`test_occupancy.py:314-322,996-1002` asserts no executed row on refusal, not necessarily zero
  total rows": `:314-322` is repurposed exactly so (`kind IS NULL OR kind='seat'` count is 0, the log is absent).
  `:996-1002` needs no change: both calls are argument/parse refusals that never reach the runner, so the
  executed count is still 0 and the row count is still 0. Recorded here rather than edited, because editing it
  would have added churn without changing what it proves.

- Plan line 173, "Remove Task 8's temporary private actor forwarding shim": removed together with the now-unused
  `_served_roster_path` helper in the recorder. The FC-8 report (`docs/evidence/px8/fc-8-report-glm.md`, Claim 3)
  showed the runner's body is not textually identical to the old recorder body (docstring plus the inlined
  `_served_db_filename` expression). Resolved by test, not by inspection: `test_r01_refusal_override` drives the
  **CLI** path and pins the actor (`actor=ana seat_address=dev@pp`), the no-actor refusal text (including the
  suggested actor id and the roster path) and the overridden no-actor note, which is exactly the behaviour the
  inlined expression produces. `test_r02_exemptions` pins the three gap lines (non-seat, invalid roster,
  non-effective selection). So the CLI path now gets the runner's behaviour, and the recorder has no actor code.

- Plan line 173, "S (849 assumption)": measured **849**, `OK`
  (`.devrun/px8/dev/20261020T054207Z-S-849.{out,err}`; copy under `docs/evidence/px8/dev-9-mutation/`).

- Count "+1 (`test_cli_guards`); cumulative +31, **849**": resolved as exactly one new method
  (`CliGuardsTest.test_cli_guards` in `tests/test_seat_runner.py`), and the four touched test files keep every
  old method identity: 63 → 64 (`methods.txt`), no removals.

### `docs/evidence/px8/dev-10-mutation/plan-ambiguities.md`

# Task 10 — plan ambiguities and recorded choices

Plan: `docs/plans/2026-10-18-anjir-px8.md` revision 5, Task 10 (plan lines 176–186). Spec
`docs/specs/2026-10-17-anjir-px8-design.md` revision 4, §5 (Pi continuation), §14 (areas/retention/suite
portability), AC13/AC14. These choices are additive and stay consistent with
`docs/evidence/px8/dev-3-mutation/plan-ambiguities.md` … `dev-9-mutation/plan-ambiguities.md`; nothing here
re-opens an earlier choice.

- **Plan line 183, "three failing methods" + Count "+3"**: resolved as exactly three new methods, all in
  `tests/test_seat_runner.py` as the count inventory requires: `AreaLifecycleTest.test_area_lifecycle`,
  `PiContinuationTest.test_pi_continuation`, `SuiteTmpdirTest.test_suite_tmpdir` (10 → 13 methods in that file).
  Every case matrix is a `subTest`; discovery is 852. The plan's Task-10 step also says "extend
  `test_harness_options` only by subtests", which is done in `tests/test_seat_sandbox.py` (no new identity).

- **Plan line 183, "production area 42 bytes; spec §14 prints 43 including trailing-slash convention; fixture
  TMPDIR cap 43 plus suffix ≤51, with outside-seat component handled separately"**: resolved as three separate
  byte facts, each asserted from the actual values rather than from a constant copied out of the spec:
  (a) `/private/tmp/anjir/<8>/<r-12hex>` is 42 bytes and 43 with the trailing slash (asserted on the literal
  production shape); (b) `len(realpath($TMPDIR)) + "/"` is ≤ 43 (asserted from the live `TMPDIR`); (c) an
  outside-seat fixture's mkdtemp component (slash included) is ≤ 9 and the complete endpoint ≤ 103, so
  43 + 9 + 51 = 103. Inside a seat the run area *is* the root, so `fixture_socket` re-checks the suffix against
  the area's remaining budget (`103 − len(area) − 1`) instead of the 51-byte outside-seat figure. Both branches
  are checked before any bind, and `_PiInjector.__init__` re-checks through the same helper so no call site can
  bind out of bounds.

- **Plan line 183/185, "under tag+TMPDIR use run area itself"**: resolved literally — inside a seat
  `support.fixture_root` returns `realpath($TMPDIR)` itself (no intermediate directory, no extra random parent).
  A fixture's distinct identity is then its own `pi/<native-id>` child (a distinct id per Pi fixture module) or
  its own short socket suffix, and cleanup removes **only** that owned child/file. `fixture_child` removes the
  `pi/` intermediate only when it is empty and never the area; the tests that bind one socket register removal of
  that file only.

- **Plan line 184, `resolve_pi_session(conn, payload, area) -> str | None`**: the plan gives no error channel.
  Resolved: it returns the effective directory or `None` for a brand-new session, and every bad continuation
  raises `AnjirError(2)` with a stable sentence, which `handle_request` turns into one ended `kind=refusal` row
  (no spawn, no sentinel). It is called with a short-lived read connection **before** `expand_policy`, so only the
  stored directory becomes the single `resume` grant; `_execute` then uses the same value for
  `PI_SESSION_DIR` and the row's `pi_session_dir`, so A→B→C all record A's directory.

- **Plan line 184, "add optional single `--resume-run ID` to CLI/client"**: resolved as
  `sr.add_argument("--resume-run", dest="resume_run", action="append", default=[])` with a
  `len(...) > 1` guard beside the existing `--brief` guard (exit 2, `--resume-run given twice`), and a
  malformed/empty/over-long/NUL id refused in `run_seat` before any request. The recorder sends the id in the §3
  `resume_run` field it already had; no other payload field changes.

- **Plan line 184, "Pin §5's -c/resume coupling and conflicting env/flag refusal"**: resolved as subtests of
  `test_pi_continuation` (forbidden `-r`/`--resume`/`--session-dir=`/`-rc`, `-c` without resume, resume without
  `-c`, and a `PI_SESSION_DIR` redirect), plus the positive half (both `-c` and `--continue` accepted with a
  resume id) as a subtest of the existing `test_harness_options` in `tests/test_seat_sandbox.py`. `validate_harness`
  already owned that policy; Task 10 only pins its positive side and adds no second validator.

- **Plan line 184, "Task 8's allocate_area remains the allocator; strengthen only as the new area matrix
  requires"**: resolved without changing its signature or `seat_sandbox.area_path`: `allocate_area` keeps the
  exclusive `os.mkdir(path, 0o700)` (no `exist_ok`, no `makedirs` for the leaf), the symlink and foreign-owner
  ancestor checks, and the trailing `chmod(0o700)`. The matrix adds the two-project separation, the full-id row
  key, and the ancestor walk; no new allocator exists.

- **Plan line 185, "register cleanup per owned child only; no cleanup(area)"**: resolved as the
  `support.fixture_child` helper plus per-file `addCleanup` lambdas. `test_suite_tmpdir` proves the area survives
  all five cleanups and that only the owned children/files are gone; the M21 row `M21-pi-cleanup-deletes-area`
  removes the area instead and is killed by that assertion.

- **Plan line 185, "Do not modify tests/support.py git ceilings/project snapshots"**: `tests/support.py` gains
  only the four fixture helpers (`fixture_socket`, `fixture_root`, `fixture_child`, `in_seat`, plus the two budget
  constants). `Base`, `VBase`, `MOVED_NAME_OWNERS`, `F9_NAMES` and the isolation wrapper are untouched, so no
  frozen inventory or scanner input changes (verified by `scripts/verify_frozen_items.py`).

- **Plan line 185, "Remove their incidental PermissionError skip branches"**: resolved as removal of **every**
  `skipTest("sandbox denies bind() …")` branch in the five migrated modules — `test_adapters.py`,
  `test_verdicts.py`, and also the three in `test_pi_adapter.py` (`_PiInjector.__init__`'s caller skip,
  `PiBase.server`, `PiBase.injector`) and the one in `test_pi_register.py` (`test_p13_views`). The plan names the
  adapters/verdicts pair explicitly; the Pi-file branches are the same incidental exemption on the same kind of
  fixture bind and the spec's "a fixture bind failure is a test failure" rule covers them, so leaving them would
  keep a platform exemption on a site this task migrates. Two unrelated `skipTest` calls remain and are **not**
  bind exemptions: `test_p03_liveness`'s pid-reuse guard and its root-euid guard.

- **`tests/test_adapters.py:71-78` (the PF branch's socket)**: the method body changed only in its first block.
  Exact line diff (`git diff -U0 tests/test_adapters.py`): old line 72 (`path = os.path.join("/tmp", …)`) became
  three lines — a two-line comment (new 72-73) and `path = fixture_socket(os.path.join(fixture_root(self,
  "adapters"), "deliver.sock"))` (new 74); old lines 74-78 (`try: srv.bind(path) / except PermissionError /
  srv.close() / skipTest`) became `srv.bind(path)` plus one `addCleanup` lambda (new 76-77). Everything from the
  old line 79 (`srv.listen(1)`) to the end of the method is byte-identical (new lines 78-89), so the later merge
  with `02f2500` touches only that first block.

- **`test_suite_tmpdir` scope**: the plan says it "checks the five known socket sites". Resolved as: the TMPDIR
  facts (outside-git, the byte budgets, a component/suffix check and an over-budget refusal), the five fixtures'
  retained-area behaviour, and a source assertion that the five modules have no hard-coded `/tmp` root, no
  incidental bind skip, and a byte-checked bind. It does **not** claim the full inventory; the plan assigns that
  to Tasks 16/17's in-seat full-suite S.

- **VPS portability**: nothing in the new tests pins behaviour to `sys.platform`; the socket/area code paths read
  only `os.geteuid()`, `stat` modes and the `$TMPDIR`/`runtime_roots` seams the tests patch, and every fixture
  endpoint is byte-checked from the actual TMPDIR. The Linux half is the pm's run (DONE.md §VPS commands).

### `docs/evidence/px8/dev-11-mutation/plan-ambiguities.md`

# Task 11 — plan ambiguities and recorded choices

Plan: `docs/plans/2026-10-18-anjir-px8.md` revision 5, Task 11 (plan lines 188–197). Spec
`docs/specs/2026-10-17-anjir-px8-design.md` revision 4, §13 (PM launcher and hook boundary), R15, AC12. These
choices are additive and stay consistent with `docs/evidence/px8/dev-3-mutation/plan-ambiguities.md` …
`dev-10-mutation/plan-ambiguities.md`; nothing here re-opens an earlier choice. In particular this task keeps
Task 10's `tests/support.py` fixture helpers, `runtime_roots`/`allocate_area` and Pi-continuation decisions
untouched, and it adds no new mutmut configuration (Task 11 changes no class-(a) module).

- **Plan line 192, `Files: … tests/test_pm_launcher.py` with `test_hook_noop`, Count +1** — resolved as exactly
  one new method, `HookNoopTest.test_hook_noop`, in the new `tests/test_pm_launcher.py` (0 → 1 methods there).
  Task 12's `test_pm_exec`/`test_pm_registration`/`test_pm_policy`/`test_pm_refresh` are **not** anticipated.
  Discovery goes 852 → 853, the brief's expected `Ran 853`. The plan's "Files" list names only
  `test_pm_launcher.py` as created; the two existing handoffs/outbox methods gain **subtests only**, so their
  method identity is unchanged (54 and 45, `methods.txt`).

- **Plan line 194, "Also add the direct hook poison/empty-tag cases as subtests in the two existing handoffs/
  outbox methods named above"** — resolved literally as subtests inside
  `TestSessionStartMain.test_session_start_controlled_attended_zero` (`tests/test_handoffs.py:501`) and
  `TestCodexStop.test_outbox_in_turn_is_delivered_and_removed` (`tests/test_outbox.py:63`), the two methods the
  plan's Files line names. Each subtest covers four tag values — `"r-000000000000"`, `"x"`, `""`, unset — so
  both the suppression and the "empty/unset takes the normal existing path" half are pinned per carrier. No new
  method is added to either file.

- **Plan line 194, "using package imports and injected adapters/clock/input, no real subprocess"** — resolved as:
  the CLI paths run through the package's `anjir.main` entry with `mock.patch.object(sys, "stdin", …)` and
  `contextlib.redirect_stdout/redirect_stderr`; the direct callers receive `stdin=`/`env=`/`adapters=`/`now=`
  keywords; the ledger is the shared `Base` fixture's real SQLite file (an in-process database, not a process).
  The only real child process anywhere in this task's evidence is the *suite itself* being run by `unittest`.

- **Plan line 194, "poison stdin.read, note_venv_was_broken, bootstrap/db.connect, direct connection.execute and
  hook registration/lineage/outbox paths"** — resolved as two shared doubles in `tests/support.py`
  (`_PoisonAccess`, `_seat_tag`) plus per-site `mock.patch.object` seams. `_PoisonAccess` **records** each
  attribute/item/call/truthiness access and *then* raises, because `handoffs.session_start_main` catches
  `BaseException` by contract: a raised poison alone could be swallowed, so the recorded list — not the
  exception — is the assertion channel. The caller-owned connection in the outbox carrier is a
  `RecordingConn` wrapper whose `__getattr__` records and raises, which pins "never touch/close caller-owned
  conn" even for a suppressed path that returns before any SQL.

- **Plan line 195, the exact CLI guard** — applied byte-for-byte as written:
  `if a.cmd in ('codex-stop', 'session-start') and os.environ.get('ANJIR_SEAT_RUN'): return 0`, immediately
  after `a = p.parse_args(argv)` and the pre-existing `restore` arm (which must stay first, per its own comment)
  and **before** `note_venv_was_broken()` (`anjirlib/cli/main.py:487-489`). `restore` is deliberately not in the
  suppressed set: the plan names only the two hook commands, and `tests/test_snapshot_so.py` pins that `restore`
  precedes the marker write.

- **Plan line 195, "In session_start_main after env choice before deadline/input"** — applied as
  `if env.get("ANJIR_SEAT_RUN"): return 0` after `env = os.environ if env is None else env` and before
  `conn, text, claimed = …`/`_deadline(…)`/the stdin read (`anjirlib/core/handoffs.py:514-516`). It reads the
  *effective* `env` (the injected mapping when a caller passes one), not `os.environ`, so the guard follows the
  same environment the function's own body would use.

- **Plan line 195, "In codex_stop before adapters/now/payload"** — applied as
  `if os.environ.get("ANJIR_SEAT_RUN"): return` as the first statement of the function
  (`anjirlib/core/outbox.py:207-208`), keeping `codex_stop`'s existing no-value return convention (the plan
  allows "direct codex_stop may retain its no-value return convention").

- **Plan line 195, "Never touch/close caller-owned conn on suppressed direct call"** — pinned by the
  `RecordingConn`/`touched` assertions in both carriers, and mutated by `M22-outbox-touch-caller-conn` and
  `M22-outbox-close-caller-conn`.

- **Plan line 194, "`test_hook_noop` remains the only new method"** and the plan's M22 note that handoffs/outbox
  are manual (b) carriers — resolved by running **no** mutmut for this task and recording 17 independent manual
  edits. The frozen structural scanners were not edited and no scanner-exempt copy was attempted.

- **Tag semantics.** "Nonempty" is implemented as truthiness of `os.environ.get(...)`/`env.get(...)` (an empty
  string is falsy). The reversal mutants use `'ANJIR_SEAT_RUN' in os.environ` / `"ANJIR_SEAT_RUN" in env`, so
  the empty-tag property is independently killed rather than assumed. This matches spec R15's "nonempty" wording
  and `tests/support.py:in_seat()`'s existing `bool(os.environ.get("ANJIR_SEAT_RUN") and …)` reading.

- **VPS portability.** Nothing added here pins behaviour to `sys.platform`. The guards read only
  `os.environ`/the injected `env` mapping; the carriers build their own temporary directories through the shared
  `Base` fixture, and the CLI paths are driven in-process. The Linux half is the pm's run (`DONE.md` §VPS).

- **`tests/support.py` is the sole isolation file** (process §2.3) and this task touches it. No mutation in this
  task targets it — it is the measurement instrument for every M22 row — and no `env -u` workaround is needed
  because no mutation targets an isolation file (`protocol.py`/`support.py`) and the carriers do not spawn
  harnesses. The task's `U`/`S` commands ran plainly, as the process rule's case (i) allows.

### `docs/evidence/px8/dev-12-mutation/plan-ambiguities.md`

# Task 12 — plan ambiguities and recorded choices

Plan: `docs/plans/2026-10-18-anjir-px8.md` **revision 5**, Task 12 (plan lines 200–210). Spec
`docs/specs/2026-10-17-anjir-px8-design.md` revision 4, §13 (PM launcher and hook boundary), §11 (the PM row),
with **R2, R3, R14** and **AC11**. These choices are additive and stay consistent with
`docs/evidence/px8/dev-3-mutation/plan-ambiguities.md` … `dev-11-mutation/plan-ambiguities.md`; nothing here
re-opens an earlier choice. In particular this task keeps Task 10's `runtime_roots`/`allocate_area`/
`fixture_*` decisions, Task 11's hook guards, Task 8's `handle_request` orchestration chain and Task 7's
transport untouched, and it adds no new mutmut configuration (Task 12 changes no class-(a) module).

Every plan file:line anchor this task cites was **re-recorded from this tree** (Task 1–11 changed the line
numbers the plan carries); the re-recorded anchors are in `anchors.txt`, produced with the commands quoted
there.

- **Plan line 203, `Count +4 (test_pm_exec, test_pm_registration, test_pm_policy, test_pm_refresh)`** —
  resolved as exactly four new methods in `tests/test_pm_launcher.py` (`PmExecTest.test_pm_exec`,
  `PmRegistrationTest.test_pm_registration`, `PmPolicyTest.test_pm_policy`, `PmRefreshTest.test_pm_refresh`),
  growing that file 1 → 5. Discovery goes 853 → 857, the brief's expected `Ran 857`. Every case matrix is a
  `subTest`; `test_runner_reuse` gains subtests only (13 → 13) and `tests/test_refresh.py` is **not** modified
  (12 → 12): the forwarding regression the plan allows for did not occur, because the refresh path already
  types whatever `ANJIR_CLAUDE_COMMAND` names and the launcher supplies a quoted per-session invocation.

- **Plan line 205, "isolated fixture runner"** — resolved as a real `seat_runner.serve()` on an endpoint below
  this test's owned short TMPDIR whose handler calls the real `seat_runner.handle_request` /
  `seat_runner.register_pm`. It is **not** a child daemon: a child would need a bootstrap script that patches
  the same seams, and a thread keeps every double inside the test process where the ordered call list is
  observable. No test binds the production endpoint (`/private/tmp/anjir-runner-<uid>/sock`), and
  `ensure_runner`/`os.execvpe`/`_spawn` are patched at their call sites.

- **Plan line 205, "patched exec/tty functions"** — resolved as `os.execvpe` (the direct-exec seam) plus
  refusals for `os.dup2`, `shutil.get_terminal_size`, `os.get_terminal_size` and `seat_runner._spawn`. A PM
  launch must not spawn the harness (that would proxy the terminal through a runner subprocess), duplicate or
  replace a terminal descriptor, or read the window size. Each is a named-assertion double, never a skip.

- **Plan line 205, "no descriptors in PM registration"** — pinned twice: the launcher's own request frames all
  carry `fds == ()`, and the fixture runner refuses an extra descriptor on a register frame with `expected 0
  descriptors`. The transport rule is one line in `_serve_connection` (`needed = 3 if … mode == "execute" else
  0`), so a PM, a refuse-mode request and a cancel all require zero.

- **Plan line 205, "exact §13 payload keys and response"** — the payload is exactly
  `{kind, mode, argv, model, project_id, cwd, project_root, worktrees_root, db_path, env}` and the accepted
  response exactly `{run_id, area, profile_path, sandbox_backend, write_list_hash, argv_prefix}`. `validate_payload`
  enforces the payload with `_exact_keys`, and `Connection.accept_pm` sends only the six response keys, so
  neither side can drift silently. `pid`, `area`, `run_id` and `profile_path` are refused as unknown payload
  fields: the runner derives all four.

- **Plan line 205, "PM `log=''` (no seat log is opened) and `command=os.path.basename(argv[0])`; trace remains
  `<area>/st.txt`"** — resolved literally in `_pm_insert`. On the VPS the *prefix* returned to the launcher
  carries `-o <area>/st.txt` and ends at spec §7's `--`; the launcher appends the harness argv itself, so the
  prefix never carries a second copy. `test_pm_registration` asserts both the row values and the trace path,
  and `test_pm_policy` asserts the prefix ends at `--`.

- **Plan line 205, "no run-log-missing warning for the PM row using the Task-1 pointer rule"** — asserted
  through the real `occupancy.context_pointers` / `context_pointer_warnings` on the fixture ledger: a PM row
  produces neither a `run-log` pointer nor a `run-log` warning, and its `harness_ref` (absent here) would still
  be preserved. Mutation `M3d-pm-log-pointer` removes the executed-kind filter and is killed by this subtest.

- **Plan line 205, "recover same live start identity after runner restart, close ended row, new refresh creates
  new immutable profile/row"** — the fixture's "runner restart" is `seat_runner._stop_pm_monitors(...)`, which
  drops the in-process monitors while the persisted rows stay. `recover_pm_sessions(home)` then (a) closes a
  dead row after ingesting, (b) resumes exactly one monitor for a live row and adds none on a second call, and
  (c) never closes a live row. A refresh is a second `register_pm` with a different pid: new run id, new area,
  new profile inode, previous profile bytes and mtime unchanged.

- **Plan line 205, "assert daemon main calls recover_pm_sessions before ready and exactly once"** — the order
  list is `["served_databases", "recover_pm_sessions", "serve"]`, with `serve` patched, so "exactly once before
  readiness" is the list equality, not a call count on an unpatched daemon.

- **Plan line 206, "Only Claude/Pi accepted" and profile-specific executables** — resolved as
  `seat_sandbox.pm_harness_family(argv)`: the basename is the recognized family itself or
  `<family>-<suffix>`/`<family>_<suffix>` for `claude`/`pi` (letters, digits, `.`, `_`, `-` only), because spec
  §13 requires the *actual* profile executable and its args to be preserved instead of replaced by a literal
  `claude` (process rule 45). `codex`, `opencode`, `bash`, `sh`, `python3` and `claudex` all refuse with the
  same sentence. `validate_pm_harness` then runs the **seat** option rules over the normalized family name
  (Claude's explicit `--permission-mode`, Pi's forbidden session flags and `-c` coupling), so there is no second
  validator and a PM's option policy cannot drift from a seat's. `validate_payload` calls the same function, so
  a malformed frame is refused at the envelope as well.

- **Plan line 206, "Set ANJIR_CLAUDE_COMMAND to shell-quoted per-project wrapper invocation preserving actual
  profile executable and args"** — resolved as a **per-session** script
  `<anjir-home>/bin/anjir-pm-claude-<run id>.sh`, mode 0700, whose single `exec` line is
  `<anjir-home>/bin/anjir-pm-claude --project-root … --worktrees-root … --model … -- '<profile executable>' "$@"`.
  The shared stateless wrapper (Task 13 renders it) carries no per-project value; the per-project values live
  in this session's quoted invocation, exactly as §13 requires ("Per-project values live in the quoted
  invocation carried by that session, never in a shared wrapper overwritten by another project's launch").
  `shlex.quote` is applied to every word, so a path with a space and a prompt with quotes round-trip. A Pi PM
  leaves `ANJIR_CLAUDE_COMMAND` alone (its own configured command is not rewritten).

- **Plan line 207, "`register_pm` calls `seat_reports.register_database` after peer/storage validation"** — the
  peer is validated by the transport before `handle_request` is reached, so `register_pm`'s own order is
  `_pm_ledger` (storage) → `register_database` → project → area → expand → profile → row. Mutations
  `M27-register-before-storage-validation` and `M27-register-no-register-database` are both killed.

- **Plan line 207, "Extend strict protocol envelope validation to PM exact register schema, still only
  run/cancel verbs"** — the verb set is unchanged (`VERBS = ("run", "cancel")`); `kind:"pm-session"` selects the
  PM schema inside `validate_payload`, and `mode` must be `register`. A `pm-session` payload with `mode:
  "execute"`, a missing key, an empty argv, a non-Claude/Pi argv or a non-string env value all refuse.

- **Plan line 207, "Add CLI `anjir pm-launch …` before generic db dispatch"** — the arm sits immediately after
  the Task-11 hook guard and before `note_venv_was_broken()`/`db.connect()`, and dispatches to
  `pm_launcher.launch`. It never opens the ledger. The `pm_launcher` import is a module-level
  `import anjirlib.core.pm_launcher as pm_launcher` because the frozen F13 layering scanner
  (`tests/test_cli.py:_layering_violations`) accepts only three `from-import anjirlib…` forms in `cli/main.py`
  and does not permit a new one; adding a map entry or editing the scanner was not an option (§2.8: the
  scanners are frozen).

- **`ANJIR_SEAT_RUN` is removed, not merely not set** — `_env_for_pm` drops the key from the caller's
  environment. A PM launched from a seat-like environment is still a PM (spec §13: "Do not set ANJIR_SEAT_RUN
  for a PM; that tag is only for seats and their control helpers"). Mutation `M23-launch-sets-seat-tag` is
  killed.

- **`mac_profile(..., pm=True)` already existed from Task 2 and is consumed, not re-implemented.** The PM
  subtest asserts the two properties §13 adds: the control-directory deny is present and the run control
  literal is **not** re-allowed, and no `(with report)` tag is emitted. `M23-launch-grants-control` is killed.

- **The PM list is the Task-2 §13 list.** Task 12 changes no policy JSON and no compiler rule except the
  `pm_harness_family` helper; `M23-launch-wrong-trash-mapping` (reversing the reserved-id platform selection) is
  killed by the per-platform subtest. Shared caches appear in **both** the seat and PM lists by spec §13 ("all
  shared caches"), so the "seat grants are not PM grants" subtest compares only the harness-entry ids, and
  `cc-socks`/`~/.npm`/`~/.cache/uv` are deliberately not asserted as seat-only.

- **`cwd` for a PM** — spec §13's payload carries both `cwd` and `project_root`. Resolved as: the cwd must be
  the git root or inside it; a launcher started from an unrelated directory falls back to the git root rather
  than receiving a writable grant for that unrelated directory. The row stores the canonical cwd.

- **VPS portability.** Nothing added here pins behaviour to `sys.platform`: the platform is read through
  `seat_runner._platform()` and `runtime_roots` (both patched in tests), the fixture endpoints are byte-checked
  from the live `$TMPDIR`, `_start_epoch`/`ps` is the same seam Task 7 uses, and the socket/`flock` code is the
  unchanged transport. `test_pm_policy` drives both platforms in-process. The Linux half of the suite is the
  pm's run (`DONE.md` §VPS commands).

- **`tests/support.py` is the sole isolation file** (process §2.3) and this task does not touch it. No mutation
  targets it, so no `env -u` workaround is needed and the `U`/`S` commands ran plainly (case (i)).

### `docs/evidence/px8/dev-13-mutation/plan-ambiguities.md`

# Task 13 — plan ambiguities and recorded choices

Plan: `docs/plans/2026-10-18-anjir-px8.md` **revision 5**, Task 13 (plan lines 211–220). Spec
`docs/specs/2026-10-17-anjir-px8-design.md` revision 4, §13 (PM launcher and hook boundary), §16
(Installation and cutover), §7 (the VPS trace set), with **R14, R19, R20** and **AC18**. These choices are
additive and stay consistent with `docs/evidence/px8/dev-3-mutation/plan-ambiguities.md` …
`dev-12-mutation/plan-ambiguities.md`; nothing here re-opens an earlier choice. In particular this task keeps
Task 12's `pm_launcher._session_script`/`PM_WRAPPER_CLAUDE` decisions (the per-session quoted invocation is a
file under `<anjir-home>/bin/`, the shared wrapper stays stateless), Task 2's policy compiler and
`runtime_roots`, and Task 3/4's `self_test`/`vps_capabilities` seams untouched. It adds no new mutmut
configuration because Task 13 changes no class-(a) module.

Every plan file:line anchor this task cites was **re-recorded from this tree** (Tasks 1–12 changed the line
numbers the plan carries). Two plan anchors no longer match byte-for-byte and are recorded here rather than
silently followed:

- The plan's `scripts/install.sh:14-24` ("its existing wrapper render") is, at `f0c12a0`, the wrapper render
  on `:14-17` and the post-render install body on `:18-24`; the extension point the plan names is therefore
  "immediately after the wrapper render", which is where the PM wrapper loop sits in the delivered file.
- The plan's `pyproject.toml:10` ("sets package=false") is `pyproject.toml:9` in this tree.

The re-recorded anchors and the commands that produced them are in `anchors.txt`.

- **Plan line 215, `Count +1 (test_install_contract)`** — resolved as exactly one new method,
  `InstallContractTest.test_install_contract` in `tests/test_pm_launcher.py`, growing that file 5 → 6.
  Discovery goes 857 → 858, the brief's expected `Ran 858`. Every case matrix is a `subTest`; no other test
  file is touched and no existing method is renamed or deleted (`methods.txt`).

- **Plan line 217, "fake tool PATH"** — resolved as a *closed* PATH, not a PATH prefix. The fixture links a
  curated set of ordinary shell utilities (`sh sed mkdir mv rm chmod ln cat dirname basename uname id cmp true
  false`) into one directory and appends no `/usr/bin` or `/bin` at all; every other name is either a
  recording double or genuinely unresolvable. A prefix-only PATH would silently reach the real host `cc`,
  `git` or `strace`, which is what the first two drafts of this test did (both are recorded as mistakes in
  `DONE.md`). The "no compiler/uv/prerequisite execution" property is therefore an assertion on recorded argv
  *and* on real unresolvability.

- **Plan line 217, "correct native compilation/temp+atomic rename"** — resolved as: the `cc` double creates
  the file named after `-o` (what a real compiler does), so the installer's own "the compiler produced a
  helper" check is exercised rather than bypassed; the test asserts `-O2`, `-dynamiclib`, the
  checkout-owned `anjirlib/core/native/seat_sandbox_check.c` argument, and `-o <lib>/seat_sandbox_check.dylib.new`,
  then that `.new` is gone after the run and the final helper exists.

- **Plan line 217, "failures prevent readiness"** — resolved as three independent failure cases: a nonzero
  compiler, and each of `sandbox-exec` / `log` / `cc` absent. In every case the install exits nonzero, no
  helper (and no `.new`) exists, and the readiness steps after the compile (`~/.local/bin/anjir` symlink,
  `doctor`) are not reached. **The compile runs after `uv sync`, not before it**: the load check
  (`ctypes.CDLL` on the fresh `.new`) needs the provisioned interpreter, and the plan's own command line
  spells `$HOME/.anjir/lib/seat_sandbox_check.dylib.new` with `cc`, not with a venv binary. The test pins the
  order (`uv` before `cc`) instead of asserting the reverse.

- **Plan line 217, "policy/C-source availability from checkout distribution"** — resolved as two separate
  pre-provisioning checks in `install.sh` (`[ -f "$POLICY" ]`, `[ -f "$NATIVE" ]`) with one test case each,
  built from a partial copy of the checkout that contains *both* files and then removes exactly one. The first
  version removed only one file from a checkout that had neither, so the two checks masked each other and both
  mutants survived; that is recorded in `DISPOSITIONS.md` as a test defect, repaired, and re-mutated.

- **Plan line 217, "no launchd/systemd unit, active runs/recorder never killed"** — resolved as a
  `FORBIDDEN_TOOLS` assertion over the recorded argv (`launchctl systemctl service kill killall pkill sudo
  curl wget pip pip3 npm apt apt-get git`), asserted in render-only, Mac full install, VPS full install and
  the VPS self-test. It is a recorded-argv assertion, not a claim about a real host; the plan's own hands-on
  service/recorder checks stay in Tasks 16–18.

- **Plan line 217, "VPS requires exact bwrap version 0.12.0, strace -A/-s/--seccomp-bpf/required syscalls and
  AppArmor/self-test check as dev, no sudo in ordinary install"** — resolved as five independent checks in
  `install.sh`, each with its own test case and its own mutation: (a) `bwrap --version` parsed and compared to
  the literal `0.12.0`; (b) one probe per required strace option; (c) one whole-set `strace -e trace=<set>`
  probe; (d) the bwrap self-test with the production shape
  (`--ro-bind / / --dev /dev --proc /proc --unshare-pid --die-with-parent --new-session`); (e) a diagnostic
  that names `id -un` and the AppArmor sysctl value when that self-test fails. The privileged
  bubblewrap/AppArmor installation stays a separately authorized operator step (spec §16), so the installer
  only *verifies*; `sudo`, `apt` and `apt-get` are in `FORBIDDEN_TOOLS`.

- **Plan line 217/218, "required syscalls"** — resolved as a literal `TRACE_SYSCALLS` string in `install.sh`
  pinned **byte-equal** by the test against `seat_sandbox.TRACE_SYSCALLS`, so the installer's probe and the
  launcher's trace set cannot drift. Reading the list out of the checkout with the venv interpreter was
  rejected: it couples the *pre*-provisioning prerequisite check to the *post*-provisioning venv.

- **Plan line 218, "render `$HOME/.anjir/bin/anjir-pm-claude` and `anjir-pm-pi` from new template,
  executable mode"** — the new template is `scripts/anjir-pm-wrapper.sh` with one placeholder, `@ANJIR@`,
  substituted for `$HOME/.anjir/bin/anjir`. Both wrappers are rendered by the same loop from the same
  template, so their bodies are byte-identical. That is deliberate: the harness family comes from the argv
  after `--`, which the wrapper forwards unchanged (spec §13), so a per-family body would be a second, silently
  divergent spelling of the launcher contract. The test asserts each file exists, is executable, is not a
  symlink, is the template with only the installation path substituted, and forwards
  `pm-launch <argv…>` byte-identically from an unrelated cwd with a path containing a space and a quote.

- **Plan line 218, "Template forwards launcher args before `--` unchanged and actual harness argv after it,
  invoking `anjir pm-launch`; no per-project baked state"** — the template is exactly
  `exec "$ANJIR" pm-launch "$@"`: the launcher's own argument order already places the per-project flags
  before `--` and the harness argv after it (`pm_launcher._launch_argv`), so `"$@"` preserves both halves
  without re-spelling them. The mutation `M24-wrapper-reorders-before-and-after` (pre-extracting `$1..$3` and
  re-appending `"$@"`) is killed, which is the property the plan asks for.

- **Plan line 218, "Retain existing unsupported path-character guard"** — kept verbatim in behaviour
  (`| & \ '` and newline in `$REPO` or `$VENV` → exit 2, nothing written). The test now drives it through
  `ANJIR_VENV` so it can be checked in an owned directory rather than by pointing `HOME` at a bad path (the
  existing `tests/test_packaging.py` case still covers the `HOME`-side form and still passes).

- **Plan line 218, "--render-only returns before compile/network"** — resolved as the *first* statement after
  the wrapper renders (`[ "${1:-}" = "--render-only" ] && exit 0`), before the distribution checks, the
  `uname` branch, the prerequisite probes, `uv` and the compile. The test asserts an empty recorded-argv list
  for a render-only run with a refusal double in place for every forbidden tool *and* for
  `cc`/`uv`/`sandbox-exec`/`log`/`bwrap`/`strace`.

- **Plan line 218, "verify installed wrapper can locate them from any cwd"** — resolved two ways: the
  rendered `anjir` wrapper keeps `REPO='<checkout>'` (spec §16: the policy JSON and the native source stay
  checkout-owned data alongside Python, `pyproject.toml` sets `package = false`), and the test runs
  `<checkout>/anjir.py --version` from an unrelated directory to prove resolution does not depend on the
  caller's cwd. The **PM wrapper** names the installation's `anjir` path absolutely, so it works from any cwd
  too; it carries no venv path of its own (the existing `anjir` wrapper owns venv resolution).

- **Plan line 218, "No new packaging system or dependency"** — nothing is added to `pyproject.toml`,
  `uv.lock` or any packaging metadata; the installer only gains `sed`, `chmod`, `mv`, `mkdir`, `uname`,
  `command -v`, `id` and the existing `uv`.

- **Plan line 218's exact compile command vs the delivered one** — the plan writes
  `cc -O2 -dynamiclib anjirlib/core/native/seat_sandbox_check.c -o "$HOME/.anjir/lib/seat_sandbox_check.dylib.new"`.
  The delivered line is the same compile with the *absolute* source path (`$NATIVE` = `$REPO/anjirlib/...`),
  because `install.sh` runs from anywhere (`REPO=$(cd "$(dirname "$0")/.." && pwd)` is its first act) and a
  relative source path would only work from the checkout root. `-O2 -dynamiclib -o <.new>` are unchanged.

- **`$PLATFORM` is derived from `uname -s` only** — no environment override was added. The first draft used a
  test-only `PX8_PLATFORM` variable, which would have been a production test hook; it was removed and the test
  now pins the real seam with a recording `uname` double instead (`self.platform("Darwin"|"Linux")`). This also
  keeps the suite portable to Linux: on the VPS the same installer code takes the Linux branch.

- **Host: both, but only the Mac steps are done here.** Task 13 is "Host: both"; the VPS run belongs to the
  pm, and the brief forbids claiming it. Real disposable installations are Tasks 16/17 and need pm/user
  authorization, and production installation is Task 18 — so nothing here installs into a real `$HOME`, and
  no real `cc`, `uv`, `sandbox-exec`, `bwrap` or `strace` runs. `DONE.md` lists the exact VPS commands.

- **`tests/support.py` is the sole isolation file** (process §2.3) and this task does not touch it. No mutation
  targets it, so no `env -u` workaround is needed and the `U`/`S` commands ran plainly (case (i)).

### `docs/evidence/px8/dev-14-mutation/plan-ambiguities.md`

# Task 14 — plan ambiguities and recorded choices

Plan: `docs/plans/2026-10-18-anjir-px8.md` **revision 5**, Task 14 (plan lines 222–231). Spec
`docs/specs/2026-10-17-anjir-px8-design.md` revision 4, §12 (binding output and exit precedence), with
**R1, R12, R13** and **AC1, AC7, AC8, AC9**. These choices are additive and stay consistent with
`docs/evidence/px8/dev-3-mutation/plan-ambiguities.md` … `dev-13-mutation/plan-ambiguities.md`; nothing here
re-opens an earlier choice. In particular Task 2's policy compiler/`runtime_roots`, Task 3/4's
`self_test`/completion seams, Task 5's parser, Task 6's recorder and Task 1's ledger/`_executed` reader
fallback are consumed unchanged, and Task 13's `scripts/install.sh`/wrapper decisions are untouched.

Every plan file:line anchor this task cites was **re-recorded from this tree** at `23f64e3` (Tasks 1–13
changed the line numbers the plan carries). The re-recorded anchors and the commands that produced them are in
`anchors.txt`; the plan's own Task-14 block and the two mutation rows that apply (M25, M17) are quoted there.
Two anchor observations are recorded rather than silently assumed:

- The plan's Task-14 block binds the three carriers by **method name**, not by line. In this tree they are
  `tests/test_containment.py:95` (`test_clean_tree_exits_0_with_no_output`), `:100`
  (`test_non_directory_inputs_exit_2`) and `:139` (`test_root_and_scratch_descendants_are_allowed`), all still
  discovered in `TestContainmentBehavior`; the re-recorded numbers are in `anchors.txt`.
- The plan's `docs/plans/2026-10-18-anjir-px8.md:324` mutation-anchor citation ("from the class (a) mutmut
  table and the manual M-row table") is the **procedure** paragraph at `:324`; the M-row table itself starts at
  `:380` and the two rows that apply to Task 14 are M25 at `:392` and M17 at `:384`. The class-(b) table rows for
  the three changed files are `:339` (`core/seat_reports.py`), `:343` (`cli/main.py`) and `:354`
  (`tests/test_containment.py, test_gate.py`). The rows quoted and run for this task are exactly M25 and M17.

- **Plan line 226, "No new methods; cumulative +40, 858"** — resolved literally: **no new test method**.
  `tests/test_containment.py` stays at 18 discovered methods and `tests/test_seat_reports.py` at 12; every new
  case is a `subTest` inside one of the three named carriers (plus one new subtest inside Task 6's existing
  `test_late_reports`, which is the report-independence carrier the plan's own M17 row names). Discovery stays
  **858**. Method-identity proof: `methods.txt`.

- **Plan line 228, "Keep shell tests on old interface until Task 15 by giving query matrix subtests a direct
  query path"** — resolved as exactly that: the existing PX2 shell assertions
  (`test_interface_matches_spec_block_byte_for_byte`, the `run_check(...)` cases) are **unchanged and still
  green** against the old `scripts/containment.sh ROOT SCRATCH STAMP BRIEFS_DIR`; every new matrix case calls
  `seat_reports.containment(...)` / `seat_reports.containment_main(...)` directly, and only the *parser* case
  runs `anjir.py containment` as a subprocess. `scripts/containment.sh` and `scripts/gate.sh` are not edited.

- **Plan line 229, "Resolve git-root project with sessions.project_id"** — the query requires ROOT to be the
  git worktree *root* (`git -C ROOT rev-parse --show-toplevel` must equal `realpath(ROOT)`) and then calls
  `sessions.project_id`. A non-directory, a non-repo, a subdirectory of a repo and a repo with no resolvable
  project id are each exit 2 with a distinct message.

- **Plan line 229, "snapshot required schema"** — resolved as an explicit required-column list
  (`QUERY_REQUIRED_COLUMNS`) checked with `PRAGMA table_info` before any read: a missing table or a missing
  required column is `result=error`/exit 2 with `ledger-schema`. This is deliberately *not* an
  `OperationalError` catch: a locked/malformed database still propagates to the same exit 2 through the
  `sqlite3.Error` arm (`ledger-error`).

- **Plan line 229, "nonfuture regular readable stamp mtime"** — three independent checks, each with its own
  case: absent → "is absent"; not a regular file → "is not a regular file"; unreadable (tested with mode 0000
  and a skip only when the running user can still read it) → "is not readable"; `mtime > now` → "is in the
  future". The cutoff is `started_at >= mtime` **and** report `at >= mtime` (inclusive, both tested at the
  exact stamp second).

- **Plan line 229, "best-effort Mac ingestion complete EOF inside write tx re-reading cursor, then consistent
  read snapshot"** — resolved as: on the Mac platform seam only, `_ingest_mac_warning` calls the Task-6
  `ingest_mac` (which already re-reads its cursor inside its own `BEGIN IMMEDIATE` transaction and stops at the
  last complete newline) on the served ledger, then the query opens **one deferred read transaction** so every
  SELECT sees one snapshot. Any ingestion failure, and an absent stream, become `warnings [...]` text and never
  change the exit code. On the Linux seam no Mac stream is touched (asserted: the same stream produces
  `denied count=0` under the Linux seam and `denied count=1` under the Darwin seam).

- **Plan line 229, "No runner/socket dependency for query"** — the query imports only `seat_runs` (for
  `SLICE_RE` and the `_executed` reader fallback), `db`, `sessions` and stdlib; it opens no socket, starts no
  process and needs no runner. The Mac ingestion path is the same in-process `ingest_mac` the runner calls.

- **Plan line 228/230, "PM overlapping rows printed separately", "every report class, late flag,
  marker-missing and high rate must still return 0"** — resolved as: PM rows are selected by
  `kind='pm-session'` and `(started_at >= since OR ended_at IS NULL)` for the same project only, printed under
  `pm-sessions` with the same per-run fields and their own report rows (each PM block is printed with two-space
  indentation, i.e. `  pm-session <id> …` then `    marker=…` and `      <time> …`); refusal rows are printed
  under `refusals` with `reason=<JSON>`; neither can change the exit code. Foreign project rows, other slices
  and cross-project late rows are never selected (each has its own case).

- **Plan line 228, "Assert exact §12 UTF-8 text ordering and JSON escaping"** — the pass matrix asserts the
  *whole* expected text byte-for-byte (one `assertEqual` against a literal built from the spec block), covering
  header order, run line, marker/peak, denied-row order by `at,id`, the four class lines in spec order, the
  `refusals`/`pm-sessions`/`warnings` tail, `json.dumps` escaping of a process containing a quote, and the
  unique lexically sorted path arrays (a duplicate shared path is one entry with `count=3`).

- **Plan line 228, "counts for clean runs"** — a clean run still prints `marker=…`, the peak (or `-`) and all
  four counts with empty `paths=[]`; asserted for the clean `r-b` row and for `seats=0`.

- **`BACKEND_PLATFORM` is written out, not imported** — the query module keeps no import of
  `seat_sandbox` (which would pull `ctypes`/native seams into a pure read path). The mapping
  `{"mac-seatbelt": "darwin", "linux-bwrap": "linux"}` is duplicated exactly like `WRITE_SYSCALLS` already is,
  and the tests pin both the mapping and the platform seam.

- **Platform seam (Linux portability)** — `_containment_platform()` returns `sys.platform == "darwin"` →
  `darwin` else `linux`; `_containment_anjir_home()` returns `<expanduser ~>/.anjir`. Both are patched in the
  matrix, so the same assertions hold on the VPS. The "wrong platform" case (a Darwin-seamed query against a
  `linux-bwrap`/`linux` row) asserts exit 1, i.e. the backend/host check is not vacuous.

- **The CLI arm returns before `note_venv_was_broken()`** — spec §12 makes the query a read. The `containment`
  branch is placed before `note_venv_was_broken()` (which renames/claims `<state dir>/venv_was_broken` and
  writes an event), and a test asserts a pre-created marker file is still present and no event row was added
  after a query, both through `containment_main` and through `anjir.py containment`. It also never calls
  `db.connect()` before the argument validation, so a bad slice/stamp cannot create a ledger.

- **Exit 2 writes no report to stdout** — spec §12's `result=error` line exists for a *selected* error state
  (an active row, a malformed ledger inside `containment`); a bad *input* (slice/stamp/root/project) is a
  usage-class error and writes only `anjir: containment: <reason>` to stderr with empty stdout, matching the
  rest of the CLI (`AnjirError` arm). Both forms are asserted; this is a recorded reading of §12, which says
  "exit 2 with an explicit error" without fixing the stream.

- **`_paths_json` uniqueness** — spec §12 says "unique count-path arrays lexically". Implemented as
  first-occurrence de-duplication (so a `null` unresolved path is kept once and sorts last) and asserted with a
  duplicated shared path.

- **Mutation class** — `anjirlib/core/seat_reports.py` is class (b) in the plan's own table
  (`docs/plans/2026-10-18-anjir-px8.md:339`: "detached recorder child and host trace boundary; M14–M17,
  M23–M26"), `anjirlib/cli/main.py` is (b) (`:343`), and `tests/test_containment.py` is (b) (`:354`).
  Therefore this task runs **no mutmut**; it runs the manual table (M25 and M17 rows) with 35 independent edits,
  all killed. `seat_runs.py` and `db.py` are not changed by this task, so their class-(a) evidence stays with
  Task 1.

- **`tests/support.py` is the sole isolation file** (process §2.3) and this task does not touch it, so no
  `env -u` workaround was needed and the `U`/`S` commands ran plainly (case (i)). The frozen scanners and
  inventories are untouched (`verify_frozen_items.py` → `OK: 15 frozen items byte-identical to e0129c1`).

- **Frozen F9 scanner constraint** — `tests/test_containment.py` now imports `support` at module level (the
  whole-suite import rule) and patches the two private seams with **literal** `mock.patch.object` targets, never
  a loop variable: the F9 whole-suite AST scanner flags a non-literal attribute name as `<unresolved>`. Both
  forms were tried and the first two attempts failed the scanner; that is recorded as a mistake in `DONE.md`.

- **Host: both, but only the Mac steps are done here.** The VPS run belongs to the pm; `DONE.md` lists the exact
  VPS commands. Task 15 (the shell interface and the gate) is not started.

### `docs/evidence/px8/dev-15-mutation/plan-ambiguities.md`

# Task 15 recorded choices and plan ambiguities

Task 15 of `docs/plans/2026-10-18-anjir-px8.md` revision 5 (plan line 233), spec
`docs/specs/2026-10-17-anjir-px8-design.md` revision 4, R1/R13/R17, AC1/AC10/AC14, §12 binding.

Every choice below is consistent with the earlier `plan-ambiguities.md` records of this slice
(`docs/evidence/px8/dev-14-mutation/plan-ambiguities.md`, and the same file under `dev-2-mutation/`,
`dev-3-mutation/` … `dev-13-mutation/`): a real product seam is patched only through a *literal* attribute
name, tests never reach a production path, and a host-dependent value is read from the product rather than
copied into the test. Nothing here reopens a decided choice.

## 1. `test_g1` is the carrier for all three §12 TMPDIR cases (chosen, not ambiguous)

AC10 says "Use subtests in existing `TestGate.test_g1_clean_committed_fixture_passes` … including the fallback
path and the 18-character slice bound". I kept every case inside `test_g1` as subtests and added no method, so
`tests/test_gate.py` stays at 10 methods. The cases are named
`1`, `1b`, `2`, `3a`, `3b`, `3c`, `3d`, and `slice-length bound and the explicit-TMPDIR escape`.

## 2. Case 2 must not create `<real platform tmp>/anjir/<p8>/gate-<slice>/` (binding constraint, not a choice)

The brief forbids any test exercising the unset-TMPDIR fallback against the real `/private/tmp` or `/tmp`.
`gate.sh` therefore keeps its platform seam in one byte-exact block:

```sh
case $(uname -s) in
    Darwin) tmp_root=/private/tmp ;;
    *) tmp_root=/tmp ;;
esac
```

`GateCase.gate_copy(tmp_root)` writes a copy of `gate.sh` with exactly that block replaced by
`tmp_root='<fixture root below TMPDIR>'`, plus a copy of `containment.sh` beside it (the gate resolves
`containment.sh` from its own directory), and asserts the copy is byte-identical to the real script outside
that one block. The copy is never committed; it lives under the test's own `self.t`. The snapshot comparison in
`DONE.md` confirms no new `/private/tmp/anjir` entry.

## 3. Fixture `anjir` wrapper: this checkout, this interpreter, one isolated ledger (chosen)

Spec §12 requires delegation to "the installed wrapper on PATH". A unit test must not touch the installed
wrapper or the production database, so every shell case gets its own `bin/anjir`:

```sh
#!/bin/sh
ANJIR_DB='<fixture ledger>' exec '<this interpreter>' -B '<this checkout>/anjir.py' "$@"
```

PATH is narrowed to that directory plus `/usr/bin:/bin:/usr/sbin:/sbin`, so a missing wrapper is a real
`command not found` (asserted: a non-zero, non-1 outcome, never mistaken for a containment failure), and a
double with a chosen exit code proves stream/status preservation. `HOME` is always a fixture directory,
because `_containment_platform()` is `darwin` on this host and `containment_main` then reads
`$HOME/.anjir/runner/mac-stream.ndjson`; pointing `HOME` at the real installation would read production state.

## 4. Backend/host rows come from the product seam, evaluated in a child (chosen, matches Fix 14b)

`GateCase.child_backend()` runs a child interpreter that prints `seat_reports._containment_platform()` and maps
it through `seat_reports.BACKEND_PLATFORM`. The row is seeded from that answer, so the same fixture passes on
Linux (where `mac-seatbelt` rows are correctly wrong-host). No test copies `sys.platform` logic.

## 5. `test_claude_uid_exclusion_in_containment_tmp` is repurposed, not deleted (plan-mandated)

The plan lists this method among the obsolete scan cases to repurpose ("uid exclusion/home/private
tmp/parent/sibling cases→foreign-row and reference independence"). It keeps its name and now asserts that a
**foreign-project row carrying a passing backend and self-test** is excluded by §12's project selection. The
old `$CONTAINMENT_TMP/claude-$(id -u)` exclusion has no replacement because the scan is gone; that is the
substance of the repurposing, and the method name is retained only to keep discovery constant.

## 6. `test_injected_rg_error_exits_2` (repurposed): what "preserved" means now

The old property was "an `rg` failure other than 'no match' exits 2 (no fail-open)". The shell no longer runs
`rg`, so the equivalent property is that a failing delegation target's own status and stderr pass through
unchanged (asserted with a fixture double that exits 2), and that an unresolvable target is non-zero and **not**
1. Keeping the old name avoids a discovery change; the docstring states the new meaning.

## 7. `SCRATCH` in `gate.sh` (spec text, resolved as written)

§12 says SCRATCH "remains a required existing directory for compatible operator invocation but does not
determine grants or query selection". The gate checks `[ -d "$scratch" ]` and otherwise ignores it. `test_g6`
covers the absent directory and a file-in-its-place; the old `ofile_*` override cases are gone with the
override.

## 8. The fifth argument (spec text, resolved as written)

"Delete all fifth-argument override parsing and owner filters; a fifth argument exits 2." The gate's usage check
is `[ "$#" -eq 4 ]`, so four- and five-argument calls both exit 2 with the usage line and write no report.
`test_g10` asserts exactly that and additionally scans the executable lines for any surviving override
vocabulary (`OVERRIDE`, `AWKLIB`, `$5`, `$ofile`, `parse(`).

## 9. Case 3's resolution is recorded in the report (added observable, justified)

`pwd -P` vs `pwd` is equivalent for the *verdict* on this host, because `git -C` resolves symlinks itself (probe
in `DISPOSITIONS.md`). The spec names resolution as the mechanism ("resolves that existing part (`cd` + `pwd
-P` …), so a symlinked ancestor cannot hide a work tree"), so a verdict-only assertion would let the mechanism
be removed. The gate therefore records `tmpdir: caller <TMPDIR> ancestor=<resolved>` and the `3d` subtest
asserts the recorded ancestor is the symlink's real target. This adds a diagnostic line to the saved report; it
does not change any exit code, and the report's containment body is unchanged.

## 10. `umask 077 && mkdir -p` for the fallback (implementation detail, recorded)

The fallback path has three components (`anjir`, `<p8>`, `gate-<slice>`); `mkdir -m 700` sets only the last.
`(umask 077 && mkdir -p "$TMPDIR")` makes every component this creates 0700, and the explicit `chmod 700`
guarantees the leaf even when the directory already existed. `test_g1` case 2 asserts the leaf is 0700.

## 11. `TMPDIR` for the caller cases must be genuinely outside every git tree (test-fixture fact)

`PARENT` is `<checkout>/.devrun/ps`, which is inside the developer work tree, so a `TMPDIR` created there is a
correctly rejected case-3 path. `GateCase.outside(name)` allocates under the brief's `TMPDIR`
(`/private/tmp/px8-d15`), which is outside every git tree, and cleans up per owned root.

## 12. No new methods; two methods repurposed with new names kept (plan-mandated)

`tests/test_containment.py` 18 → 18 and `tests/test_gate.py` 10 → 10 discovered methods. The plan permits
"names may be updated to the new behavior"; I kept every old name to make the identity check trivially
auditable (`methods.txt`). Suite discovery stays 858.

## 13. Class (b), M25/M26 only, no mutmut (plan-mandated)

`scripts/containment.sh` and `scripts/gate.sh` are listed as class (b) in the plan's own table. No class-(a)
module changed in this task, so no mutmut run belongs to it; M25's query-side edits were Task 14's (35/35 killed)
and are not restated. The 23 Task-15 edits are in `DISPOSITIONS.md` and `edits.json`.

## 14. VPS host (brief-mandated stop)

Task 15 is "Host: both". Only the Mac steps are done here; the VPS commands are listed in `DONE.md` for the pm.
The tests themselves are host-independent by construction (platform seam read from the product, forced-Linux
run green), but I do not claim a VPS run.

