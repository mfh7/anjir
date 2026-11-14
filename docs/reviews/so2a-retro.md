# SO2a retro (pm report, 2026-10-28)

Rules: docs/process.md §2.18.

## Outcome

SO2a gives anjir its configuration store: bootstrap and store locations, `config.db` under the served-sibling rule, product defaults, the one-time `roster.toml` import, the `anjir config` CLI (writes from the terminal only), persona as opaque text and the configuration findings in `doctor`, with the AD2/AD8 amendment of the foundation spec (spec `docs/specs/2026-10-16-anjir-so2a-design.md` rev 3, plan `docs/plans/2026-10-16-anjir-so2a.md` rev 2). SO2b (single/pool seat attribute, persona redelivery) is not part of it; Seat/Occupancy as a requirement is done only when SO2b also merges.

Acceptance: QA round 1 Kimi K3 `OK` on every criterion except the Task 12 ones (AC31-AC34, AC36), hands-on H1-H10 pass, 836 tests (decision row "SO2a QA round 1"). The branch then took two master integrations, PX8 0.25.0 (`f5c9388`) and PF 0.26.0 (`c50fce0`), each followed by cloud fix and delta review rounds of component `so2-merge` (F-S1..F-S6); the final product commit is `9fcdb2c` (Mac pre-gate pass, 1306 tests; decision row "SO2 `so2-merge` series closed"). The Task 12 documentation boundary, its review and the final gates on Mac and VPS: see the PR body and `.devrun/so2/facts/qa/`.

Open, not closed by this retro: SO2b (roadmap row); FA owns the UI CRUD of configuration; FH3 owns configuration backup/restore.

## Seat-run data

`anjir metrics so2`, taken 2026-10-28 at so2 `9fcdb2c`, verbatim:

# Seat runs: so2

Runs: 70 (open: 0). Projects: 1. First start: 2026-10-16 09:20. Last end: 2026-10-18 15:41. Wall: 3260.8 min. Times: WIB.

## Per phase

| Phase | Runs | Active min | Wall min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | 11 | 127.3 | 142.2 | 0 | 0 | 0 | 11 | 0 | 0 |
| plan | 5 | 108.6 | 525.5 | 0 | 0 | 0 | 5 | 0 | 0 |
| develop | 41 | 1773.3 | 2512.9 | 0 | 0 | 0 | 40 | 1 | 0 |
| first-pass | 2 | 180.3 | 538.7 | 0 | 0 | 0 | 2 | 0 | 0 |
| code-review | 10 | 46.8 | 1212.2 | 1 | 0 | 0 | 9 | 0 | 0 |
| qa | 1 | 53.8 | 53.8 | 0 | 0 | 0 | 1 | 0 | 0 |
| total | 70 | 2220.9 | 3260.8 | 1 | 0 | 0 | 68 | 1 | 0 |

## Per seat and model

| Phase | Seat | Model | Runs | Min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | fabian | kenari/glm-5-3-flash | 3 | 62.1 | 0 | 0 | 0 | 3 | 0 | 0 |
| spec | fabian | zai/glm-5.3 | 1 | 9.6 | 0 | 0 | 0 | 1 | 0 | 0 |
| spec | helper | zai/glm-5.3 | 4 | 38.4 | 0 | 0 | 0 | 4 | 0 | 0 |
| spec | spec-author | openai/gpt-6.1-sol | 3 | 17.2 | 0 | 0 | 0 | 3 | 0 | 0 |
| plan | helper | kenari/deepseek-v4-1-flash | 1 | 45.4 | 0 | 0 | 0 | 1 | 0 | 0 |
| plan | plan-author | openai/gpt-6.1-sol | 2 | 22.6 | 0 | 0 | 0 | 2 | 0 | 0 |
| plan | plan-review | kenari/glm-5-3-flash | 2 | 40.7 | 0 | 0 | 0 | 2 | 0 | 0 |
| develop | developer-standard | kenari/deepseek-v4-1-flash | 38 | 1687.9 | 0 | 0 | 0 | 37 | 1 | 0 |
| develop | developer-standard | kenari/mimo-v2-6-flash | 1 | 82.0 | 0 | 0 | 0 | 1 | 0 | 0 |
| develop | developer-standard | openai/gpt-6-luna | 2 | 3.5 | 0 | 0 | 0 | 2 | 0 | 0 |
| first-pass | code-review | kenari/glm-5-3-flash | 2 | 180.3 | 0 | 0 | 0 | 2 | 0 | 0 |
| code-review | code-review | claude-opus-5-5 | 1 | 2.3 | 1 | 0 | 0 | 0 | 0 | 0 |
| code-review | code-review | kenari/kimi-k3 | 1 | 9.0 | 0 | 0 | 0 | 1 | 0 | 0 |
| code-review | code-review | openai/gpt-6.1-sol | 8 | 35.5 | 0 | 0 | 0 | 8 | 0 | 0 |
| qa | luna-maya | kenari/kimi-k3 | 1 | 53.8 | 0 | 0 | 0 | 1 | 0 | 0 |

## Runs

| Id | Phase | Seat | Model | Start | End | Min | Exit | Verdict | Verdict line | Override |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| r-8dcaf75abc88 | spec | helper | zai/glm-5.3 | 2026-10-16 09:20 | 2026-10-16 09:35 | 15.3 | 0 | none |  |  |
| r-35e2837a46c4 | spec | helper | zai/glm-5.3 | 2026-10-16 09:42 | 2026-10-16 09:49 | 6.7 | 0 | none |  |  |
| r-92da42daa8b7 | spec | helper | zai/glm-5.3 | 2026-10-16 09:50 | 2026-10-16 09:58 | 8.3 | 0 | none |  |  |
| r-bda709930d4d | spec | helper | zai/glm-5.3 | 2026-10-16 10:00 | 2026-10-16 10:08 | 8.0 | 0 | none |  |  |
| r-69e90cdc6609 | spec | spec-author | openai/gpt-6.1-sol | 2026-10-16 10:09 | 2026-10-16 10:21 | 11.2 | 0 | none |  |  |
| r-922c482d6d7e | spec | fabian | zai/glm-5.3 | 2026-10-16 10:22 | 2026-10-16 10:31 | 9.6 | 0 | none |  |  |
| r-04dae81ba5be | spec | fabian | kenari/glm-5-3-flash | 2026-10-16 10:32 | 2026-10-16 11:21 | 49.4 | 0 | none |  |  |
| r-cc970b96a379 | spec | spec-author | openai/gpt-6.1-sol | 2026-10-16 11:22 | 2026-10-16 11:26 | 3.9 | 0 | none |  |  |
| r-6cb4df28b3a6 | spec | fabian | kenari/glm-5-3-flash | 2026-10-16 11:26 | 2026-10-16 11:36 | 9.8 | 0 | none |  |  |
| r-8c86b0d53f62 | spec | spec-author | openai/gpt-6.1-sol | 2026-10-16 11:37 | 2026-10-16 11:39 | 2.1 | 0 | none |  |  |
| r-3e579f7ebeea | spec | fabian | kenari/glm-5-3-flash | 2026-10-16 11:39 | 2026-10-16 11:42 | 3.0 | 0 | none |  |  |
| r-876508c2b37f | plan | plan-author | openai/gpt-6.1-sol | 2026-10-16 11:43 | 2026-10-16 12:02 | 19.1 | 0 | none |  |  |
| r-51858663fb67 | plan | plan-review | kenari/glm-5-3-flash | 2026-10-16 12:03 | 2026-10-16 12:37 | 33.9 | 0 | none |  |  |
| r-6850572f0248 | plan | plan-author | openai/gpt-6.1-sol | 2026-10-16 12:38 | 2026-10-16 12:41 | 3.5 | 0 | none |  |  |
| r-d22bf12e6128 | plan | plan-review | kenari/glm-5-3-flash | 2026-10-16 12:42 | 2026-10-16 12:49 | 6.7 | 0 | none |  |  |
| r-7db6df6ae785 | plan | helper | kenari/deepseek-v4-1-flash | 2026-10-16 19:44 | 2026-10-16 20:29 | 45.4 | 0 | none |  |  |
| r-ce2f08bf9bbf | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-16 20:30 | 2026-10-16 21:28 | 57.8 | 0 | none |  |  |
| r-8efd4ea610ba | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-16 21:35 | 2026-10-16 23:17 | 101.4 | 0 | none |  |  |
| r-b440d263339d | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-16 23:28 | 2026-10-16 23:57 | 28.8 | 0 | none |  |  |
| r-042a1d4a226d | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 00:03 | 2026-10-17 01:28 | 85.8 | 0 | none |  |  |
| r-775269ef3bca | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 01:35 | 2026-10-17 04:14 | 159.2 | 0 | none |  |  |
| r-237f6690c523 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 04:27 | 2026-10-17 06:04 | 97.2 | 0 | none |  |  |
| r-f19e64e10d7e | first-pass | code-review | kenari/glm-5-3-flash | 2026-10-17 05:02 | 2026-10-17 06:34 | 92.1 | 0 | none |  |  |
| r-8804c2e4736f | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 06:12 | 2026-10-17 06:18 | 6.8 | 0 | none |  |  |
| r-970044ba37b4 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 06:36 | 2026-10-17 07:09 | 33.2 | 0 | none |  |  |
| r-33f36b751fc3 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 07:15 | 2026-10-17 07:46 | 31.3 | 0 | none |  |  |
| r-6f6526278db4 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 07:52 | 2026-10-17 08:15 | 22.8 | 0 | none |  |  |
| r-35ba74467e14 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 08:21 | 2026-10-17 08:27 | 5.9 | 0 | none |  |  |
| r-c59e979609b3 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 08:32 | 2026-10-17 08:50 | 18.7 | 0 | none |  |  |
| r-e327ea5f0797 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 08:56 | 2026-10-17 09:52 | 55.9 | 0 | none |  |  |
| r-01ebc554e4ae | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 09:59 | 2026-10-17 10:40 | 41.5 | 0 | none |  |  |
| r-f1969e602dd8 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 10:52 | 2026-10-17 11:02 | 10.7 | 0 | none |  |  |
| r-e53df79317fe | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 11:04 | 2026-10-17 11:26 | 22.3 | 0 | none |  |  |
| r-f989353bc66c | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 11:32 | 2026-10-17 12:23 | 51.6 | 0 | none |  |  |
| r-530d544ece4b | first-pass | code-review | kenari/glm-5-3-flash | 2026-10-17 12:32 | 2026-10-17 14:01 | 88.3 | 0 | none |  |  |
| r-e3f515e4542c | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 14:05 | 2026-10-17 14:14 | 8.6 | 0 | none |  |  |
| r-27e2484bb6c5 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 14:24 | 2026-10-17 14:59 | 35.1 | 0 | none |  |  |
| r-b6b6123e9200 | develop | developer-standard | openai/gpt-6-luna | 2026-10-17 15:01 | 2026-10-17 15:02 | 1.0 | 0 | none |  |  |
| r-b0898f65a5d1 | develop | developer-standard | openai/gpt-6-luna | 2026-10-17 15:03 | 2026-10-17 15:06 | 2.5 | 0 | none |  |  |
| r-9a3572ea1060 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 15:13 | 2026-10-17 15:23 | 10.2 | 0 | none |  |  |
| r-b418b7f23155 | develop | developer-standard | kenari/mimo-v2-6-flash | 2026-10-17 15:31 | 2026-10-17 16:53 | 82.0 | 0 | none |  |  |
| r-6d929863d8d1 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-17 18:33 | 2026-10-17 18:38 | 5.0 | 0 | none |  |  |
| r-37101fe5b419 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 20:08 | 2026-10-17 21:04 | 56.1 | 0 | none |  |  |
| r-abef066535f9 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 22:07 | 2026-10-17 22:46 | 38.2 | 0 | none |  |  |
| r-6ec27dc6c2ed | code-review | code-review | openai/gpt-6.1-sol | 2026-10-17 22:57 | 2026-10-17 23:02 | 5.1 | 0 | none |  |  |
| r-5d75179b05c8 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-17 23:06 | 2026-10-18 00:06 | 59.8 | 0 | none |  |  |
| r-42fcd2b3d90c | code-review | code-review | openai/gpt-6.1-sol | 2026-10-18 00:24 | 2026-10-18 00:29 | 4.8 | 0 | none |  |  |
| r-51cc421e6808 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 00:31 | 2026-10-18 06:43 | 371.9 | 0 | none |  |  |
| r-c1b02bc58d79 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 06:45 | 2026-10-18 08:29 | 104.5 | 143 | error |  |  |
| r-a314e0c58aa5 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 08:30 | 2026-10-18 08:41 | 10.8 | 0 | none |  |  |
| r-ccc8683c2704 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 09:26 | 2026-10-18 09:28 | 2.0 | 0 | none |  |  |
| r-765ac73b3075 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 09:29 | 2026-10-18 09:54 | 24.9 | 0 | none |  |  |
| r-70c05dcde4a6 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 09:55 | 2026-10-18 10:05 | 9.8 | 0 | none |  |  |
| r-6c4841689052 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-18 10:17 | 2026-10-18 10:22 | 4.3 | 0 | none |  |  |
| r-f1375e840267 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 10:24 | 2026-10-18 10:59 | 34.5 | 0 | none |  |  |
| r-85a3f041cefa | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 11:00 | 2026-10-18 11:11 | 11.5 | 0 | none |  |  |
| r-4cbd9b7f6c43 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-18 11:31 | 2026-10-18 11:34 | 3.4 | 0 | none |  |  |
| r-3f0816b9a4f6 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 11:36 | 2026-10-18 11:47 | 10.4 | 0 | none |  |  |
| r-d52196c73b35 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-18 11:56 | 2026-10-18 12:01 | 4.0 | 0 | none |  |  |
| r-4fae74418258 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 12:02 | 2026-10-18 12:12 | 10.3 | 0 | none |  |  |
| r-12b66752a272 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-18 12:21 | 2026-10-18 12:25 | 3.9 | 0 | none |  |  |
| r-d2701f50bde3 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 12:31 | 2026-10-18 12:42 | 10.7 | 0 | none |  |  |
| r-efe0186de40b | code-review | code-review | openai/gpt-6.1-sol | 2026-10-18 12:52 | 2026-10-18 12:57 | 5.0 | 0 | none |  |  |
| r-f4b900576a4c | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 13:00 | 2026-10-18 13:11 | 10.4 | 0 | none |  |  |
| r-f8bea1f72dbd | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 13:20 | 2026-10-18 13:31 | 10.8 | 0 | none |  |  |
| r-32adb43477bd | code-review | code-review | claude-opus-5-5 | 2026-10-18 13:40 | 2026-10-18 13:43 | 2.3 | 0 | ok | OK |  |
| r-1223bff02150 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 13:45 | 2026-10-18 13:58 | 13.0 | 0 | none |  |  |
| r-fba5bbc10db8 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-18 14:10 | 2026-10-18 14:23 | 13.3 | 0 | none |  |  |
| r-8ee322e90b1b | code-review | code-review | kenari/kimi-k3 | 2026-10-18 14:36 | 2026-10-18 14:45 | 9.0 | 0 | none |  |  |
| r-cb0f8772ec39 | qa | luna-maya | kenari/kimi-k3 | 2026-10-18 14:47 | 2026-10-18 15:41 | 53.8 | 0 | none |  |  |

## Unrecorded runs

The report above ends on 2026-10-18 15:41. Every run of the master integrations (2026-10-27 to 2026-10-28) ran on the Claude cloud lane, which `anjir seat-run` does not record; the pm kept them in the cloud run ledger `~/work/worktrees/anjir/px8/.devrun/px8/facts/cloud/runs.tsv` (decision row "Claude cloud lane pilot", 2026-10-26) and their verdicts in `.devrun/pm/review-rounds.tsv`. Reports are copied under `.devrun/so2/merge/`.

| Phase | Model | Work | Start (epoch) | Session | Verdict / result |
| --- | --- | --- | --- | --- | --- |
| develop | Claude cloud Sonnet | merge master `b8e7610` (PX8 0.25.0) as `f5c9388` | 1793115630 | session_01LQikECkdhUtGCLmk3fs7m3 | done (`DONE-merge-so2.md`) |
| code-review | Claude cloud Opus | review of the merge | 1793125314 | session_01LQikEC2whK14cYbi5MsM1b | blocking (`REVIEW-so2-merge.md`) |
| develop | Claude cloud Sonnet | F-S1 (`3db4007`) | 1793132978 | session_01LQikEAweSQdhSLpnN7hssD | DONE OK, 1270 |
| code-review | Claude cloud Opus | delta review F-S1 | 1793134278 | session_01LQikECfTA159DCzRddyEhT | ok (`REVIEW-so2-fs1.md`) |
| develop | Claude cloud Sonnet | F-S2 (`c7b2c3b`) | 1793135161 | session_01LQikEBgk1kbkjDNC8CSFyU | done |
| code-review | Claude cloud Opus | delta review F-S2 | 1793135981 | session_01LQikEDNL3UDS8nPk9vQ1RC | ok (`REVIEW-so2-fs2.md`) |
| develop | Claude cloud Sonnet | F-S3 (`2366aff`) | 1793136799 | session_01LQikEBPsm6ozHSxMzi3aoy | done |
| code-review | Claude cloud Opus | delta review F-S3 | 1793138364 | session_01LQikE9nz1BRKjpqcAKtqAp | ok (`REVIEW-so2-fs3.md`) |
| develop | Claude cloud Sonnet | F-S4 (`666d864`) after the PF re-merge `c50fce0` | 1793181418 | session_01LQikEAonf9RSuDqGzKq2xc | done (`DONE-fs4.md`) |
| code-review | Claude cloud Opus | delta review of `c50fce0` + F-S4 | 1793184219 | session_01LQikEC4m65HSxsogvVwt5Y | blocking (`REVIEW-so2-fs4.md`); §2.2 design review followed |
| develop | Claude cloud Sonnet | F-S5 (`8ad51c8`) | 1793185366 | session_01LQikEAT8vqT8xjt24RFLae | DONE OK, 1305 |
| code-review | Claude cloud Opus | delta review F-S5 | 1793187097 | session_01LQikEAoubmfzZxz2EfoFnX | blocking (`REVIEW-so2-fs5.md`) |
| develop | Claude cloud Sonnet | F-S6 (`9fcdb2c`) | 1793188320 | session_01LQikEBS9S9Kh5w3KX4x1GG | DONE OK, 1306 |
| code-review | Claude cloud Opus | delta review F-S6 | 1793203434 | session_01LQikEDd7JGoLcUQ91eSAZB | ok (`REVIEW-so2-fs6.md`) |
| helper | Claude cloud Sonnet | Task 12 documentation draft | 1793204556 | session_01LQikEE4sMD8WgFbLVhBgwD | see the decision row "SO2a plan Task 12 (owner PM) is split" |

Corrected verdicts: the recorder stored verdict `none` for every run of 2026-10-16 to 2026-10-18 except `r-32adb43477bd` (code review round 9, Opus, `OK`) and `r-c1b02bc58d79` (develop, `error`). The verdicts judged from each report are in the `docs/decisions.md` rows of those dates naming SO2 or SO2a and in the reports under `docs/evidence/so2/` with the pm answers next to them (`ba-*`, `pr-*`, `fp-*`, `cr-*`, `qa-*`). This retro does not restate them.

## Commits

`git log --reverse --no-merges --format='%h %ad %s' --date=format:%Y-%m-%d origin/master..HEAD` at `9fcdb2c` (master `97105c7`; merges `cab0e5c` PI1 0.24.0, `f5c9388` PX8 0.25.0 and `c50fce0` PF 0.26.0 excluded), plus the Task 12 documentation commit and the release commit:

```
4f2dfbb 2026-10-16 docs(so2): SO2a design note, user start signal, split and routing decision
7527923 2026-10-16 docs(so2): design note revision 2 (note review round 1 findings 1-10)
a491050 2026-10-16 docs(so2): note revision 3 (round 2 findings 11-12), roadmap SO done, SO2a/SO2b split
3539533 2026-10-16 docs(so2): note revision 4 (round 3 findings 13-16), roadmap SO row and SO2a fixes
483a9e8 2026-10-16 docs(so2): note review round 4 OK; roadmap §4 SO merge entry (finding 17)
ee83641 2026-10-16 spec(so2a): revision 1 proposed (openai/gpt-6.1-sol, 11 min; 12 R, 36 AC, traceability OK)
2d5f0f6 2026-10-16 docs(so2): BA round 1 Z.ai 429, rerun on kenari fallback
0613219 2026-10-16 docs(so2): BA round 1 report (OK, 6 minor) and pm answers
3e9341e 2026-10-16 spec(so2a): revision 2 (BA round 1 minors 1-6; openai/gpt-6.1-sol, 4 min; traceability OK)
c06f11e 2026-10-16 docs(so2): BA round 2 report (OK, minor 7) and pm answer
de38dd0 2026-10-16 spec(so2a): revision 3 (BA round 2 minor 7; openai/gpt-6.1-sol; traceability OK)
ed5586b 2026-10-16 docs(so2): BA round 3 OK; SO2a spec approved at revision 3
d9e8875 2026-10-16 plan(so2a): revision 1 (openai/gpt-6.1-sol, 19 min; 12 tasks, 805+30=835, traceability OK)
bbf9e71 2026-10-16 docs(so2): plan review round 1 (OK, 4 minor) and pm answers
d601186 2026-10-16 plan(so2a): revision 2 (plan review round 1 minors 1-4; openai/gpt-6.1-sol; traceability OK)
c533735 2026-10-16 docs(so2): plan review round 2 OK; SO2a plan approved at revision 2
611b9cb 2026-10-16 feat(so2a): add isolated bootstrap path service
7a2ee11 2026-10-16 feat(so2a): resolve wrapper and harness roots through paths
cf9ee35 2026-10-17 feat(so2a): add portable entity codec and shipped defaults
60eb915 2026-10-17 feat(so2a): add transactional served-sibling config store
fe48782 2026-10-17 feat(so2a): serve effective configuration from defaults and config.db
5a0b2be 2026-10-17 docs(so2a): decision row, early first pass of Tasks 1-5
30203d7 2026-10-17 feat(so2a): add guarded atomic configuration edits
50e3a39 2026-10-17 docs(so2a): early first pass round 1 and pm answers
56d6799 2026-10-17 test(so2a): prove state config lock ordering under bind races
2cd66da 2026-10-17 fix(so2a): replace retired roster wording in live diagnostics
cbeb603 2026-10-17 fix(so2a): validate config snapshot outside the state lock
dd31756 2026-10-17 docs(so2a): correct pm answer 4 (version check exists in q11)
4083565 2026-10-17 test(so2a): pin shipped defaults in the archived tree
8538a07 2026-10-17 docs(so2a): finding 8 closed (Task 1-3 mutation summaries)
5f65c4c 2026-10-17 fix(so2a): harden bootstrap interface, wrapper bridge output and skip paths
458d3c6 2026-10-17 feat(so2a): report configuration findings alongside occupancy
deb48ed 2026-10-17 feat(so2a): expose terminal configuration commands
fb2876b 2026-10-17 docs(so2a): Task 10 test_t31 presence-pin decision
8faa659 2026-10-17 feat(so2a): register read only config_show API
21b3c0a 2026-10-17 test(so2a): gate portable configuration and PI1 compatibility
e1fa9fb 2026-10-17 docs(so2a): full first pass round 1 (GLM 5.3 Flash, OK) and pm answers
69b2c0e 2026-10-17 fix(so2a): drop dead roster_error branches and harden first-pass fixtures
3b7f310 2026-10-17 docs(so2a): code review round 1 (Sol, blocking) and pm answers
6f25dcd 2026-10-17 docs(so2a): pm answers time from the hook stamp and date
6036171 2026-10-17 fix(so2a): guard bootstrap errors and harden config import, store and export
0de819d 2026-10-17 test(so2a): kill or justify class (a) mutmut survivors
51d2c10 2026-10-17 docs(so2a): code review round 2 (Sol, blocking) and pm answers
614157a 2026-10-18 fix(so2a): guard restore bootstrap, escape SQLite URIs, keep automatic import seats, TOML escapes and event shape
bb969cf 2026-10-18 docs(so2a): code review round 3 (Sol, blocking) and pm answers
5628342 2026-10-18 fix(so2a): validate persisted entity columns, close CLI connections, synchronize the lock-order probe
923db94 2026-10-18 docs(so2a): code review round 4 (Sol, blocking) and pm answers
c942ca6 2026-10-18 fix(so2a): config.db open failures take the named exit-2 boundary
9699bf5 2026-10-18 docs(so2a): code review round 5 (Sol, OK, one minor) and pm answers
524090a 2026-10-18 fix(so2a): config subcommands refuse abbreviated flags
a5ed4c0 2026-10-18 docs(so2a): code review round 6 (Sol, OK, one minor) and pm answers
f5432ea 2026-10-18 test(so2a): q26 proves the parser refuses each abbreviated flag
b55dd97 2026-10-18 docs(so2a): code review round 7 (Sol, OK, one minor) and pm answers
f3b80ec 2026-10-18 fix(so2a): SemVer validation rejects empty and leading-zero identifiers
e72ab75 2026-10-18 docs(so2a): code review round 8 (Sol, OK, one minor) and pm answers
69e50f0 2026-10-18 fix(so2a): SemVer validation accepts ASCII digits only
c469f1d 2026-10-18 docs(so2a): code review round 9 (Opus, OK, two minor), pm answers, routing row
3524469 2026-10-18 fix(so2a): explicit edits keep untouched rows' provenance; export refuses case-folded actor ids
2092313 2026-10-18 docs(so2a): code review round 10 (Kimi K3, OK, no findings), routing row
ba46f1e 2026-10-18 docs(so2a): QA round 1 (Kimi K3, OK, two minor), pm answers, routing row
e405110 2026-10-28 docs(so2): pm decision row for the SO2 merge code review (F-S1)
3db4007 2026-10-27 fix(so2): F-S1 catch SO2a connect errors in PX8 loops; q30 consumer; containment exit 2; PX8 artefacts at fixed ~/.anjir; migration-lock gate
f8791ec 2026-10-28 docs(so2): pm decision row for the F-S1 delta review (F-S2: N1 ledger path, N2 D2 limit, N3/N4 tests)
c7b2c3b 2026-10-27 fix(so2): F-S2 pm-launch ledger via the path service; D2 write-list limit; pin connect catches; assert migration-lock contention
3308f05 2026-10-28 docs(so2): pm decision row for the F-S2 delta review (F-S3: P1 ledger before ensure_runner, P2 docstring)
2366aff 2026-10-27 fix(so2): F-S3 pm-launch resolves the ledger before ensuring the runner; ledger docstring order
666d864 2026-10-28 fix(so2): F-S4 PF tests on SO2a configuration and path service; AnjirError catch rule on PF sites; defaults version
7751f4e 2026-10-28 docs(so2): §2.2 design review after re-merge CR S1 (non-waiting writable probe; F-S5)
8ad51c8 2026-10-28 fix(so2): F-S5 non-waiting writable probe on the ensure fast path; insertion connect before the log; release.sh writes manifest version
9fcdb2c 2026-10-28 fix(so2): F-S6 portable fd directory in the insertion test; probe compares the primary result code
62e703c 2026-10-28 docs(so2a): configuration bootstrap documentation, foundation amendments and release notes
0b20b1b 2026-10-28 docs(so2a): release configuration bootstrap and record delivery
91a6624 2026-10-28 release: 0.27.0 (SO2a configuration store)
530ab69 2026-10-28 fix(so2): F-S7 bootstrap path diagnostics name bootstrap.toml
4ceb333 2026-10-28 docs(so2a): location precedence, config stderr forms and §2.21 wording (docs review S1-S5)
82bc168 2026-10-29 docs(so2a): reset never removes an actor ID (F-S7 CR S1)
```

## Review trail

- Design note: helper rounds 1-4 on `zai/glm-5.3` (round 4 `OK`, decision row "SO2 design note review round 4"), revisions 2-4 (`7527923`, `a491050`, `3539533`).
- Spec: author Sol, BA Fabian rounds 1-3 (`docs/evidence/so2/ba-{1..3}-glm-flash.md`, pm answers `ba-{1,2}-pm-answers.md`); approved at revision 3 (`de38dd0`, decision row "SO2a spec approved at revision 3").
- Plan: author Sol, plan review rounds 1-2 (`pr-{1,2}-glm-flash.md`, `pr-1-pm-answers.md`); approved at revision 2 (`d601186`, decision row "SO2a plan approved at revision 2").
- Code: developer DeepSeek V4.1 Flash (two Luna runs and one MiMo run, see the table above); early first pass and full first pass GLM 5.3 Flash (`fp-early-1-glmf.md`, `fp-1-glmf.md`); code review Sol rounds 1-8 (`cr-{1..8}-sol.md`), Opus round 9 (`cr-9-opus.md`), Kimi K3 round 10 `OK` (`cr-10-kimi.md`), pm answers `cr-*-pm-answers.md`; QA Kimi K3 round 1 `OK` (`qa-1-kimi.md`, `qa-1-pm-answers.md`).
- Master integrations: cloud developer and Opus review rounds of component `so2-merge` (table above; reports under `.devrun/so2/merge/`), with the §2.2 design review after the second blocking round (decision row "SO2 re-merge of master `97105c7`").
- Task 12: helper draft, pm review and the independent review of the documentation boundary (decision row "SO2a plan Task 12 (owner PM) is split"; reports under `.devrun/so2/facts/qa/`).
- Decision rows: every `docs/decisions.md` row naming SO2 or SO2a from 2026-10-16 to 2026-10-28.

## Baseline comparison

The F10/F11/F9 baseline comparison of §2.18 applies to F12 and F13 only. For the record, values derived from the report above as §2.18 defines them, without corrections and without the unrecorded cloud runs: Spec+BA 127.3 active min; Plan+review+dry run 108.6; Dev 1773.3; first pass 180.3; QA 53.8; code-review rounds 10 (phase `code-review`); review 46.8 min.

## Process lessons

Mistakes and rules of this slice are numbered in `docs/process.md` §2.22: the SO2a rows of 2026-10-16 to 2026-10-18 and rows 134-140, added with this documentation boundary (2026-10-28: conflict resolution by inline script, merge output read through `tail`, `run-start` not touched for cloud runs, stale handoff header, release tool without the manifest record, a Linux-only test path that reached code review, Task 12 underestimated as "a docs commit").

Co-PM merge-retro trigger (§2.21): not applicable; Opus (`claude-opus-5-5`) held the pm seat at this boundary, and §2.21 applies only while another model holds it.

## Plan ambiguities

The developer entries of `.devrun/so2/plan-ambiguities.md` at `9fcdb2c` are copied byte for byte to `docs/evidence/so2/plan-ambiguities.md` (607 lines; its own headings would break this report's outline if pasted inline). Sections: Tasks 1, 6-11; Fixes 1-8 and 10-14, with Fix 14b (pm gate on Fix 14). No entry exists for Fix 9 or for Fixes 15-16 and F-S1..F-S6 (the cloud developer reports `.devrun/so2/merge/DONE-*.md` carry their own notes).
