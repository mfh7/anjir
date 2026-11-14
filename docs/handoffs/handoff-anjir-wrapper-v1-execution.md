# Handoff: execute ANJIR wrapper v1

Written 2026-09-22 by the Claude Code session that designed it (claude-opus-5, session 58537). Its context filled up, so execution moves to a new session.

## Goal

Implement `anjir` v1 exactly as planned. It is a stdlib-only Python CLI that lets Claude Code and Codex sessions message each other directly. Every message carries a harness-verified model label, stays within a hop budget, and leaves a verbatim, durable record. Finish with the hands-on checks and one demo package for the user.

## Files (read in this order)

1. `docs/superpowers/plans/2026-09-22-anjir-wrapper-v1.md`: the plan, 8 tasks, with the full code and tests. **Main input.**
2. `docs/superpowers/specs/2026-09-22-anjir-wrapper-v1-design.md`: the spec. Rev 2 was approved by Fable in round 2 (commit `ad12b5e`), and §13 has the review log.
3. `research/2026-09-22-harness-native-orchestration-comparison.md`: the "Hands-on check" sections, which are the verified facts F1–F7 behind the design.
4. `ORCHESTRATOR_CONTEXT.md` §13 and `evidence/anjir-ffp-1.md`: why ANJIR exists, and its first acceptance scenario (family-financial-planning).

## Constraints (binding)

- **Plan review before coding.** The plan has not been reviewed yet; it was written by the same model that designed it. Run exactly one independent review round with an Opus subagent (logic-dominant), limited to blocking and non-blocking findings. Fix blocking findings yourself. Do not ask the user to decide technical questions.
- **Execution:** use `superpowers:subagent-driven-development`, with the tier per task from the plan's "Tier per task" table (Sonnet or Opus). After all tasks, run one batch review by Opus.
- **User involvement only at:**
  - (a) Task 8 Step 1: explicit permission for the four global-config commands, shown verbatim in one message. Install, delete, and global-config rules from `~/.claude/CLAUDE.md` apply.
  - (b) Task 8 Step 3: trusting the Codex Stop hook once in the Codex TUI.
  - (c) The final demo verdict.
- **No decision offloading.** See memory `feedback_no_decision_offloading.md`. When reviewers disagree, run a spike, or pick the cheaper reversible option and log it.
- **Model identity comes from logs, never self-report.** Check live Codex sessions with `turn_context.model` in their rollout (use `lsof -p <pid>` to find the rollout file).
- Codex sandbox (workspace-write) cannot write `$HOME` or run `codex queue`. Codex models only write `<cwd>/.anjir/outbox/`.
- Commit after each task, with the attribution lines from the session system reminder.

## Live state to know

- Codex sessions in this repo, as of 2026-09-22 ~10:40 WIB. They may have ended since; re-check with `pgrep -x codex`.
  - `gpt-5.6-terra`: thread `01a0c6d4-dd40-7472-85b5-d6294e240f66`.
  - `atria/Atria-Dawn-Preview` via OmniRoute: thread `01a0c6d5-08d2-7f62-8ada-0df5771a4273`.
- `~/.codex/hooks.json` is `{"hooks":{}}`, after the Orca and herdr cleanup. `~/.codex/hooks.json.bak` must be kept.
- `~/.anjir-hook-write-test` (probe leftover) was deleted with user permission on 2026-09-22.

## Verification

- `cd anjir && python3 -m unittest -v test_anjir`: all tests pass after each task. The final count is 46, per the plan (6/14/17/21/31/39/46 after Tasks 1–7).
- Hands-on checks 1–8 from spec §10, recorded in the comparison doc with command, expected result, observed result, and pass or fail.

## Report to the user (one package, outcome language)

What works now, in three or four sentences. Then:
- the demo: a three-way conversation (Claude, Terra, Atria) exported with `anjir log`, with the user relaying nothing;
- a hands-on check table showing pass or fail;
- known limits;
- anything that needs the user.
