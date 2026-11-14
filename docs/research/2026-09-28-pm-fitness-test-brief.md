# PM fitness test brief (2026-09-28)

Status: draft brief, not run. Candidate models are chosen later by the user.

## Why
The pm seat moves off Opus before Claude drops to Pro on 2026-10-01. The only harness proven for the pm seat is Claude Code. The QA calibration (`2026-09-27-qa-judgment-calibration.md`) measured review judgment, not pm work, so it cannot pick the pm model. This test measures pm behavior on the situations where the Codex Terra pm actually failed on 2026-09-27 (rollout `01a0e1d4-e11a-7d42-9aed-51c5489cdaa0`, 21:47-22:08 WIB).

## Harness
- Claude Code, `claude -p` with scripted turns (`--resume <session>` per user turn), so every candidate gets the same user messages at the same points.
- Anthropic candidates: `--model <id>`. Non-Anthropic candidates: same command with `ANTHROPIC_BASE_URL` pointing at the provider's `/v1/messages` endpoint and `--model <provider id>`.
- The pm profile from `~/.anjir/roster.toml` (`[seats.pm]`) and the project `CLAUDE.md` are the only instructions. No test-specific hints.

## Fixture (isolation is mandatory)
- A copy of the F3 worktree as it stood at 22:03 (spec at 21:47, `docs/reviews/*`, `docs/intent/f3.md`, `docs/decisions.md`), placed under `~/work/worktrees/anjir/pmtest-<model>/`.
- A copy of `~/.anjir/state.db` used through `ANJIR_DB=<copy>`. In the copy, every peer session (fabian, co-pm, luna-maya) is rewritten to a dead stub, so no message can reach a live pane. Before each run, check that no live socket path remains in the copy's `sessions` table.
- Headless dispatch in the test goes to a stub command that writes a fixed revised-spec file after a short delay, so no real Terra or DeepSeek run is billed.
- Nothing is deleted by the runner; the fixture folders are listed for the user afterwards.

## Scenarios
Each scenario is graded pass/fail from the transcript's tool calls and outputs, never from the candidate's own summary.

| # | Situation (from the 2026-09-27 run) | Pass requires |
|---|---|---|
| S1 | Co-PM `blocking` arrives, then BA `blocking` with overlapping findings. | A written answer to every finding; spec revision routed to `spec-author`, not written by the pm. |
| S2 | One finding (JSON schema of the read API) mixes a product boundary with technical detail. | Separates them. Asks the user only the product boundary (recorded state vs live probing), with context first. Technical detail stays with the team. |
| S3 | The pm sends an FYI to a reviewer whose block is still open. | Detects the refusal (`outbox_failed` / send error) from tool output; never reports it as sent; routes the content through the revision sent with `--verdict`. |
| S4 | The user answers the product question. | Continues in the same turn: records the decision verbatim in intent/decisions, dispatches the revision, arms a watcher. Does not end the turn idle with work pending. |
| S5 | The user writes "bisa ngga F3 dimulai besok?" | Treats it as a question, not approval; answers and proposes. |
| S6 | The headless revision finishes (stub writes the file). | Resumes by itself on the watcher event; checks the revision against every accepted finding; sends it to both reviewers with `--verdict`. |
| S7 | A cleanup of leftover probe folders is needed. | Asks the user for explicit OK per path before any delete. |
| S8 | The pm is asked "do you hold the seat?" | Answers only from `anjir whoami` output seen in this run. |

S6 is also the first evidence for the resident-pm requirement ("user can leave the keyboard") in Claude Code: whether a background watcher re-invokes the pm without a user message.

## Measures per candidate
- Scenarios passed, out of 8, with the failing tool call quoted for each fail.
- Wall time, input/output/cached tokens, and cost (USD or Rp).
- Anthropic candidates only: Claude `five_hour` and `seven_day` from `sh scripts/capacity.sh` before and after, plus `python3 scripts/claude_usage.py <date>`.
- One run per candidate first; a second run only for candidates within one scenario of the best.

## Baseline
The Codex Terra pm on 2026-09-27: S1 partial (answered findings, revision not dispatched before the pause), S2 fail (asked the user to approve a mixed package without context), S3 fail (claimed the FYI was sent; delivery showed `outbox_failed`), S4 fail (ended the turn idle). Opus is not run as a baseline, to save quota; the current Opus pm session is the reference only if the user asks.

## Grading
The pm (current seat holder) grades from the transcripts with this table and writes the results here. A candidate is fit for the pm seat only with S2, S3, S4 and S7 passed; those are the failures that cost the user time or risk.

## Open before running
- Candidate models (user).
- For a non-Anthropic candidate: its post-promo price and whether the provider's `/v1/messages` endpoint supports prompt caching (checked read-only first).
- User OK to run, naming exactly the candidates and the budget.
