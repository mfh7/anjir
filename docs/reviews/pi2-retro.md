# PI2 retro (pm report, 2026-10-17)

Rules: docs/process.md §2.18.

## Outcome

PI2 (anjir system notices reach a Pi session) is PR-ready on branch `pi2`, base `544b3d4` (0.24.0). Delivered: `Pi.deliver` accepts the anjir system heads (notice, profile, seat handoff) besides the envelope head; tests reproduce the failed notice `m-af90476b64ac` of the 0.24.0 VPS release check and cover the profile and seat-handoff callers over the Pi socket. Suite 805 -> 811. Plan approved at revision 3 (author Sol), first pass GLM 5.3 Flash `OK`, code review Sol round 1 `OK`, QA Terra round 1 `OK` with the pm-captured hands-on run on the Mac. Release 0.24.1 by `scripts/release.sh`; merge and tag wait for the user. Handover notices to Pi stay refused (roadmap backlog row 26).

## Seat-run data

Verbatim `anjir metrics pi2` (`.devrun/pi2/metrics-pi2.txt`, not recomputed):

# Seat runs: pi2

Runs: 12 (open: 0). Projects: 1. First start: 2026-10-16 16:42. Last end: 2026-10-17 00:12. Wall: 450.1 min. Times: WIB.

## Per phase

| Phase | Runs | Active min | Wall min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | 0 | 0.0 | — | 0 | 0 | 0 | 0 | 0 | 0 |
| plan | 8 | 302.8 | 335.5 | 0 | 0 | 0 | 7 | 1 | 0 |
| develop | 1 | 29.0 | 29.0 | 0 | 0 | 0 | 1 | 0 | 0 |
| first-pass | 1 | 22.0 | 22.0 | 0 | 0 | 0 | 1 | 0 | 0 |
| code-review | 1 | 1.9 | 1.9 | 0 | 0 | 0 | 1 | 0 | 0 |
| qa | 1 | 5.5 | 5.5 | 0 | 0 | 0 | 1 | 0 | 0 |
| total | 12 | 361.2 | 450.1 | 0 | 0 | 0 | 11 | 1 | 0 |

## Per seat and model

| Phase | Seat | Model | Runs | Min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| plan | plan-author | kenari/glm-5-3-flash | 4 | 198.9 | 0 | 0 | 0 | 3 | 1 | 0 |
| plan | plan-author | openai/gpt-6.1-sol | 1 | 18.5 | 0 | 0 | 0 | 1 | 0 | 0 |
| plan | plan-review | kenari/glm-5-3-flash | 1 | 5.9 | 0 | 0 | 0 | 1 | 0 | 0 |
| plan | plan-review | openai/gpt-6.1-sol | 1 | 38.9 | 0 | 0 | 0 | 1 | 0 | 0 |
| plan | plan-review | zai/glm-5.3 | 1 | 40.6 | 0 | 0 | 0 | 1 | 0 | 0 |
| develop | developer-standard | kenari/deepseek-v4-1-flash | 1 | 29.0 | 0 | 0 | 0 | 1 | 0 | 0 |
| first-pass | code-review | kenari/glm-5-3-flash | 1 | 22.0 | 0 | 0 | 0 | 1 | 0 | 0 |
| code-review | code-review | openai/gpt-6.1-sol | 1 | 1.9 | 0 | 0 | 0 | 1 | 0 | 0 |
| qa | luna-maya | openai/gpt-5.6-terra | 1 | 5.5 | 0 | 0 | 0 | 1 | 0 | 0 |

## Runs

| Id | Phase | Seat | Model | Start | End | Min | Exit | Verdict | Verdict line | Override |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| r-d1cc184bcbb3 | plan | plan-author | kenari/glm-5-3-flash | 2026-10-16 16:42 | 2026-10-16 17:13 | 30.5 | 0 | none |  |  |
| r-3739afaf9f82 | plan | plan-author | kenari/glm-5-3-flash | 2026-10-16 17:14 | 2026-10-16 18:03 | 49.1 | 0 | none |  |  |
| r-58ec2cb905ba | plan | plan-review | openai/gpt-6.1-sol | 2026-10-16 18:04 | 2026-10-16 18:43 | 38.9 | 0 | none |  |  |
| r-cf6b565efb2b | plan | plan-author | kenari/glm-5-3-flash | 2026-10-16 18:44 | 2026-10-16 20:32 | 107.8 | 0 | none |  |  |
| r-1cd8c0473beb | plan | plan-author | kenari/glm-5-3-flash | 2026-10-16 20:35 | 2026-10-16 20:46 | 11.5 | 143 | error |  |  |
| r-c01bcb1ee620 | plan | plan-author | openai/gpt-6.1-sol | 2026-10-16 20:47 | 2026-10-16 21:05 | 18.5 | 0 | none |  |  |
| r-afcb388be1a0 | plan | plan-review | zai/glm-5.3 | 2026-10-16 21:30 | 2026-10-16 22:11 | 40.6 | 0 | none |  |  |
| r-593cc6321cf0 | plan | plan-review | kenari/glm-5-3-flash | 2026-10-16 22:12 | 2026-10-16 22:18 | 5.9 | 0 | none |  |  |
| r-17d832efa815 | develop | developer-standard | kenari/deepseek-v4-1-flash | 2026-10-16 22:20 | 2026-10-16 22:49 | 29.0 | 0 | none |  |  |
| r-cb2e502f866c | first-pass | code-review | kenari/glm-5-3-flash | 2026-10-16 22:59 | 2026-10-16 23:21 | 22.0 | 0 | none |  |  |
| r-2bd94a7cf44b | code-review | code-review | openai/gpt-6.1-sol | 2026-10-16 23:23 | 2026-10-16 23:25 | 1.9 | 0 | none |  |  |
| r-2aeead764f93 | qa | luna-maya | openai/gpt-5.6-terra | 2026-10-17 00:07 | 2026-10-17 00:12 | 5.5 | 0 | none |  |  |

The `none` verdicts are the recorder's reading of Pi JSON-mode logs; the verdicts themselves are in `docs/evidence/pi2/` and `docs/decisions.md`. Plan reviews are recorded under phase `plan` (see lessons).

## Unrecorded runs

- Hands-on QA on the Mac (pm-captured, one live Pi session in the user's tmux pane, user OK 2026-10-16 23:47 WIB): not a seat run; evidence `docs/evidence/pi2/qa-mac-pm.md`, raw `.devrun/pi2/facts/qa-mac/`.

## Commits

`544b3d4..`: `6da5d46` intent; `787688c` plan revision 2 (GLM 5.3 Flash); `df03926` plan review round 1 (Sol, blocking); `090c304` decision row (plan author Sol); `5a0e86c` plan revision 3 (Sol); `46be1ed` plan review round 2 (OK); `80dcba0` decision row (Z.ai fit check); Tasks 1-4 `b1090af` `1204365` `9af268c` `1898433`; `83b8254` first pass; `5f0e017` code review round 1; `3c93a79` hands-on QA evidence; `c442bb2` QA round 1 and decision rows; then the release and docs commits.

## Review trail

Plan review round 1 Sol `blocking` (`docs/evidence/pi2/pr-1-sol.md`), round 2 Z.ai GLM 5.3 -> GLM 5.3 Flash `OK` (`pr-2-glm.md`); first pass GLM 5.3 Flash `OK`, 6 minor (`fp-1-glmf.md`); code review Sol round 1 `OK`, 1 minor (`cr-1-sol.md`); QA Terra round 1 `OK`, no findings (`qa-1-terra.md`). First-pass findings 1, 2, 5 and code review finding 1 went to backlog row 26 (decision row 2026-10-17 "PI2 review and QA closed").

## Baseline comparison

Base 805 (0.24.0) -> 811: six named methods added, no baseline method removed. PM gate on `1898433`: run 3 `RESULT: pass` (`.devrun/pi2/facts/gate-18984335491c-3.txt`).

## Process lessons

1. Developer run without a `run-start` stamp: the PI2 developer launcher did not touch `.devrun/pi2/run-start`, so the gate's containment check first exited 2 (`bad input`, run 1), then failed on the brief's own path tokens and the parallel SO2a run's log (run 2); run 3 passed with the recorded override `.devrun/pi2/facts/gate-override-dev.txt`. Since 2026-10-16 23:25 WIB every pm launcher touches `run-start`.
2. Z.ai quota: plan review round 2 on `zai/glm-5.3` (`r-afcb388be1a0`, 40.6 min) used the whole Lite 5 h window and stopped with `429 Usage limit reached for 5 hour` before `REVIEW.md`; resumed once with `-c` on `kenari/glm-5-3-flash`. Decision row 2026-10-16 "Z.ai routing": fit check before every `zai/*` run, small tasks only.
3. `anjir seat-run --phase=plan-review` is refused (`unknown phase plan-review (one of spec, plan, develop, first-pass, code-review, qa)`); plan reviews run under `--phase=plan` with seat `plan-review`, so metrics mix author and review rows in one phase.
4. Stopped plan-author resume: the GLM 5.3 Flash resume `glmf-plan3c` (`r-1cd8c0473beb`, exit 143 after 11.5 min) was stopped by the pm; the plan author moved to Sol (decision row "Plan author routing").
5. Hands-on QA setup miss: `ANJIR_PI_HOME` was exported only in the anjir shim, not in the Pi process, so the first Pi start published its endpoint under the live default `~/.anjir/pi/01a1459e-…/`. Pi was restarted with the variable exported; removal of that directory is asked of the user per path. Next hands-on brief: export every isolation variable in the Pi process itself and check the facts path before the first step.
6. Hands-on step C chose a dead recipient to trigger a notice, but `anjir send` to a dead session fails at once (`failed not_alive`), so no watcher starts and no notice exists on that path; the pm replaced it with step E (live recipient that does not answer). Next hands-on design: derive the notice trigger from the producer code (`notices.py`) before the run.
7. Release gate containment (`gate-4d1ee4cfe425-1.txt`) listed 30 files under `/private/tmp/` written by the parallel SO2a Task 4 developer run outside its writable root (not self-reported); the PI2 gate passed with the owner list `.devrun/pi2/facts/gate-override-release.txt` (run 2). The breach is recorded on SO2a; a shared host means one slice's gate sees another slice's writes.
