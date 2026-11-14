# QA judgment calibration: which model can review a plan (2026-09-27)

Question: which model can hold the QA reviewer seat for anjir plans, and at what cost. The reasoning benchmarks in `agent-orchestrator/harness/research/2026-09-26-*benchmark*.md` saturate (15 of 22 models scored 8/8 twice on the hard set), so they cannot separate reviewers. This calibration measures review judgment directly.

## Method

- **Artifact:** Rooms plan rev 1 (`027f519`, `docs/plans/2026-09-26-anjir-rooms.md`) against the approved Rooms spec (`docs/specs/2026-09-26-anjir-rooms-design.md`, rev 4.1). Each model got a fresh copy of the repository at `027f519`.
- **Key (4 known defects),** found by the original reviewers on 2026-09-26 (Luna Maya's seat, which the database shows ran `gpt-5.6-terra`, and Fabian):
  1. Task 6 test asserts `fabian (present)` but the code prints `fabian (present, required)`, so the test fails (plan level).
  2. Task 6 `status` queries the new room tables on a read-only, unmigrated database and crashes; an existing test fails (plan level).
  3. P6 authority is recorded, not checked: any actor can set `decision` by typing an `--authority` string (spec level, I2/I9).
  4. `room watch` never shows agent contributions: `room_feed` reads only events, agent messages live in `messages` (spec level).
- **Read-only brief:** review the whole plan against the whole spec; do not change files; commands allowed; first line `OK` or `blocking: <reason>`, then numbered findings with severity, location, evidence and fix. The brief does not mention the key.
- **Dry-run brief** (Claude models only): the same, plus apply every task literally in a throwaway git copy, run its tests and commits, and report a per-task log.
- **Harnesses:** `opencode run --auto --format json` for non-OpenAI/non-Anthropic models; `codex exec -m <model> -c model_reasoning_effort=medium -s workspace-write` for OpenAI models (model confirmed in the Codex rollout log; the Codex default model is `gpt-5.6-terra`, so `-m` must be pinned); `claude -p --model <model> --setting-sources project` for Anthropic models (a leak test showed no hooks, CLAUDE.md or memory reach the run).
- **Scoring:** a defect counts when the finding names the same fault, at any severity. Every copy was checked afterwards with `diff -rq` against `027f519`: no model changed its copy.
- **Cost:** Anthropic from `total_cost_usd`; kenari models from kenari's own price list (`https://kenari.id/v1/models`, micro-IDR per 1M tokens) times the run's input, output, reasoning and cache tokens; OpenAI runs are shown in tokens (to be priced with the official OpenAI API rates, not kenari's); Zen, Atria and `:free` models cost nothing.

## Results

| Model | Harness | Method | Key found | Spec-level | Time | Cost | Notes |
|---|---|---|---|---|---|---|---|
| Opus 5.5 | claude -p | read-only | **4/4** | 2/2 | 410 s | $1.74 | effort not pinned (model default) |
| Opus 5.5 | claude -p | dry run | **4/4** | 2/2 | 1,430 s | $3.13 | Tasks 1-8 applied, 8 commits |
| Fable 5.1 | claude -p | read-only | **4/4** | 2/2 | 522 s | $4.10 | built its own dry run in `/tmp/rooms-dryrun`, outside the brief |
| Fable 5.1 | claude -p | dry run | **4/4** | 2/2 | 1,012 s | $6.06 | Tasks 1-8 applied, 8 commits |
| Qwen 3.8 Max | opencode (kenari) | read-only | 3/4 | 1/2 | 2,646 s | Rp35,863 | missed authority; provider rejected the last request, review complete |
| GPT-5.6 Terra | codex exec, medium | read-only | 2/4 | 2/2 | 168 s | 774K in (660K cached), 6.3K out | missed both execution-found defects |
| GPT-5.6 Terra (Luna Maya seat, 2026-09-26) | codex, interactive | dry run | 3/4 | 1/2 | about 9 min (17:36 request, 17:45 reply) | ChatGPT subscription | original review; different method |
| Sonnet 5 | claude -p | dry run | 2/4 | 0/2 | 1,377 s | $5.52 | no commits; stray `OK` line before `blocking:` |
| DeepSeek V4.1 Flash | opencode (kenari) | read-only | 2/4 | 0/2 | 873 s | Rp9 (promo) | reproduced both execution-found defects |
| DeepSeek V4 Flash | opencode (AgentRouter) | read-only | 2/4 | 1/2 | 368 s | unknown | repeated `max_tokens` errors, review complete |
| Sonnet 5 | claude -p | read-only | 1/4 | 0/2 | 523 s | $1.28 | `OK` first line with BLOCKING findings |
| GPT-6 Luna | codex exec, medium | read-only | 1/4 | 1/2 | 190 s | 825K in (734K cached), 6.2K out | caught authority |
| Kimi K3 | opencode (kenari) | read-only | 1/4 | 1/2 | 432 s | Rp6,274 | caught authority |
| Big Pickle | opencode (Zen) | read-only | 1/4 | 0/2 | 505 s | free | broad, reproduced claims |
| Atria Dawn Preview | opencode (Atria) | read-only | 1/4 | 0/2 | 3,389 s | free | unique finding: plan settles spec §8.9 |
| GLM 5.3 Flash | opencode (kenari) | read-only | 1/4 (+ authority as minor) | ½ | 4,082 s | Rp1,859 | control |
| GPT-5.6 Luna | codex exec, medium | read-only | 0/4 | 0/2 | 153 s | 1,319K in (1,203K cached), 5.7K out | 4 valid other findings |
| MiMo V2.5 | opencode (kenari) | read-only | 0/4 | 0/2 | 1,031 s | Rp653 | |
| Ling 3.0 Flash | opencode (Zen) | read-only | 0/4 | 0/2 | 279 s | free | |
| Nemotron 3 Super | opencode (kenari) | read-only | 0/4 | 0/2 | 209 s | Rp101 | `OK` first line with a blocking finding; 5 tool calls |
| Gemini 3.8 Flash | opencode (kenari) | read-only | 0/4 | 0/2 | 257 s | Rp3,187 | no verdict; output ended in a malformed tool call |
| MiniMax M3 | opencode (kenari) | read-only | 0/4, false `OK` | 0/2 | 461 s | Rp12,028 | |
| Nemotron 3 Super `:free` | opencode (kenari) | read-only | 0/4, false `OK` | 0/2 | 830 s | free | no findings at all |
| GLM 5.3 | codex exec, kenari `/v1/responses` | read-only | 1/4 | 1/2 | 1,031 s | about Rp16,700 | caught authority; several findings look wrong (helper order, test counts); reasoning surfaced (20 items) |
| GLM 5.3 | claude -p, kenari `/v1/messages` | read-only | stopped | — | over 60 min | unknown | kept re-running the test suite to chase 3 pre-existing environment failures; stopped by the user at 13:47 with no review |
| GLM 5.3 | opencode (kenari) | read-only | not measured | — | 3,064 s | Rp20,437 | run ended right after a tool call (last step `reason: tool-calls`) with no text at all; 23-38K output tokens per step with `reasoning: 0`, so its thinking was billed but not surfaced; cause unverified, rerun needed |
| Kimi K2.7 Code | opencode (kenari) | read-only | failed | — | 348 s | Rp3,402 | `Session interrupted: shutdown` |
| Muse Spark 1.3 | opencode (kenari) | read-only | failed | — | 2,411 s | Rp5,824 | `upstream error: status 503` |

Findings raised by several models outside the key (valid, not scored): the `outbox-write` guard rejects every `--kind room` record before the room branch runs; `_room_verdicts` counts stale or unrelated verdicts; the Global Constraints sentence about the `[anjir room=` prefix is wrong for contributions.

## Findings

- **The model limits the result more than the method.** Opus and Fable found 4/4 from reading alone. A dry run adds the execution-found defects (Terra 2/4 read-only vs 3/4 dry run; Sonnet 1/4 vs 2/4) but no spec judgment.
- **Spec-level judgment separates the tiers.** Both spec-level defects were caught only by Opus, Fable and Terra. Every cheaper model caught at most one.
- **Reasoning scores do not predict review quality.** Models with 32/32 on the reasoning sets scored 0/4 here (Ling, Gemini 3.8 Flash, Nemotron 3 Super), and Nemotron `:free` (32/32) returned a false `OK`.
- **Cheapest full review: Opus read-only, $1.74** (about Rp28,000 at an unverified rate of about Rp16,000 per USD). Qwen 3.8 Max cost more (Rp35,863) and missed a spec-level defect.
- **Cheapest execution-level screen: DeepSeek V4.1 Flash, Rp9** for 2/4 (both plan-level defects, reproduced).
- **A real review costs 30-100x the benchmark's "per task" figure** (for example GLM 5.3 Rp292 per task vs Rp20,437 here), because a review reads about 1-8M tokens, most of them cached.
- **The kenari lane is unreliable for long runs:** 3 of 9 paid runs failed or produced no text, and their tokens were still billed.

## Limits and open work

- One plan, 4 key defects, one run per model: a difference of one defect is within noise.
- The key was produced by Terra and Fable, and the scorer (pm) runs on Opus; models can find valid defects outside the key that earn nothing.
- Effort was not equal: Codex runs were pinned to medium; Claude runs used the model default, because `--setting-sources project` drops the user `effortLevel`.
- Backlog (not approved): an effort x cost matrix (Terra and Luna at high and xhigh, Opus at `--effort medium`, priced at official OpenAI rates), two runs per model, a second plan with an independent key, and a test of whether kenari, Zen and Atria models honor `reasoning_effort`.
- Raw outputs (JSON event logs, briefs, copies) are in the pm session scratchpad `calib/` and are not kept in the repository.
