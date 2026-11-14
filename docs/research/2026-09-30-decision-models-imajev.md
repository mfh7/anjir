# Decision models (Jev class, imajev) for anjir (2026-09-30)

Requested by the user at 11:34 and 14:09 WIB in the FH discussion session. Two read-only research passes by
claude-fable-5-1 subagents (no server started, nothing installed or downloaded), plus the user's own test in
another session: `~/VSCode/agent-orchestrator/harness/research/2026-09-30-imajev-command-gate.md` (outside this
repository). Claims marked "vendor" or "unverified" were not checked first-hand. Checked first-hand by the discussion
session: the imajev server files do not call `mx.clear_cache()` (see Resources); the imajev working-tree changes
date from the user's test (10:39-10:42 WIB), not from this research.

## What the class is

- **imajev** (`~/VSCode/imajev`, github `mohit67890/imajev`, Apache-2.0): Qwen3.5 base plus LoRA, sizes 2B/4B/9B.
  Each option is bound to one token; the answer is read from the logits at one position, with no text generation.
  `unknown` is a trained option. API: `POST /v1/systemone` with `{"state": ..., "questions": {id: {"type":
  "noul"|"choice"|"score"|"multi", ...}}}`, optional 0-2 images; returns per-option probabilities,
  `unknown_probability`, `confidence`, `abstained` (`src/vision_decision/jev_api.py`,
  `scripts/playground/server.py`). Limits: English only; at most 4096 processed input tokens
  (`--max-input-tokens`); 1-8 questions per request; no reasoning; single-threaded server.
- **Jev 1.13** (TypeSafe): hosted only, closed, same `/v1/systemone` contract, $0.042 per 1M input tokens with free
  output (vendor). Not used for anjir data that contains code (data leaves the machine), but a valid hosted
  endpoint for a public product where the user opts in.
- Other open models of the class (Plumb-4B, decider-4b, Bosun 0.6B/1.7B, Cygnet, Winnow-12B): weeks old,
  single-author, leaderboard-driven; licenses partly unverified.

## Why it exists and why it is booming

- **Readout, not generation:** no output-format errors, a real probability per option, and an abstain output that
  works as a routing primitive: act when sure, hand the rest to a person.
- **Economics:** about $0.02-0.04 per 1,000 decisions (JevBench cost axis) against roughly $0.5 per 1,000 for a
  cheap LLM with a 400-token input (derived by the subagent, not a source figure); 0.35 s per yes/no question on
  this Mac mini.
- **Driver: agents.** Every agent loop produces thousands of micro-decisions a day that are too costly for an LLM
  call and too fuzzy for regex. Claude Code's auto mode already runs a hosted per-Bash-call safety classifier, so
  the "System 1 layer" exists inside harnesses today, closed.
- **Shines** (DecisionBench per task, imajev-4b): tool routing 99.1, routing 91.8, tool-safety gate 95, threat
  detection 98.1. **Fails:** ordinal severity 25.8, runtime-outcome verification 46, code-change risk 59, judge and
  reasoning items (a reasoning model scores 97.3% on JevBench hard vs 72.1%). Known modes: keyword bias, no
  rationale for audits, sensitivity to prompt injection (third-party, unverified), non-English degradation.

## Measured on this Mac mini (user's test, 2026-09-30)

- Latency: 0.35 s median for one yes/no question; 0.65-0.75 s for two yes/no plus one 10-option choice; about 15 s
  from start to first answer.
- Memory: 9.5 GB after load; 16.8 GB held (GPU) after about 70 requests while idle; free memory 41% vs 80% with
  the server stopped. Likely cause: MLX buffer cache growth, because `scripts/playground/server.py` and
  `src/vision_decision/backend.py` never call `mx.clear_cache()` or set a cache limit, while the benchmark scripts
  do. Hypothesis, one test away.
- Command gate: at threshold 0.8, 0 of 25 mutating commands allowed, 12 of 27 read-only allowed; keyword bias
  (`brew install --help` 0.27). A regex allowlist covered every read-only command in the sample.

## Where anjir has volume

First pass looked only at anjir's message layer (588 messages in 8 days, verdicts already parseable), so the
candidate list was small. Volume sits in the harness event layer, where anjir does not sit yet. Last 14 days on
this Mac, all projects (counts only):

| Layer | Count |
|---|---|
| tool calls in Claude Code transcripts | 46,233 (about 3,300 a day) |
| hook events | 111,404 |
| subagent spawns (model chosen) | 1,677 (302 without an explicit model) |
| permission-related events | about 490 (about 35 a day) |
| anjir messages / verdict requests (8 days) | 588 / 153 |

At this volume a hosted decision model costs about $0.13 a day; the gain is human attention (prompts) and
subscription quota (wrong tier choices), not API dollars. Volume grows with R1 (many installations) and R10
(N parallel projects).

## Integration map (ranked by value)

1. **Model tier routing per subagent or `opencode run` spawn** (choice among cheap, medium and strong tiers). Same
   product shape as OpenRouter `jev-router`. Pilot below.
2. **Stuck or looping seat detection at the Stop hook** ("did the last turn make progress?"); feeds pm
   notification only. Weak ground truth: shadow first.
3. **Message triage at send** (needs a verdict / needs a reply / FYI, urgency). The ledger shows drift: 127
   message bodies start with "OK" while 87 ok verdicts are recorded. Advisory; sender flags stay authoritative.
4. **Advisory verdict-prefix fix:** a reply without the literal prefix gets "looks like blocking, resend with the
   prefix"; the gate still requires the literal prefix.
5. **Permission pre-decision for headless seats** (Codex, opencode, which have no harness classifier): only inside
   an extended allowlist plus yes/no ≥ 0.9; failure means "ask". Never the sole gate.
6. **Persona selection among hundreds (R6):** embedding shortlist first, then a choice among at most 10 (agent
   skill ranking alone is 69%).
7. **Screenshot checks** for UI tests (Image JevBench 83%), later.

Rejected: sole gate for irreversible or security actions, `gc`, blocking commits, handover ownership, judging
"which solution is better", judging verdict content, non-English input. A decision model may flag disagreement per
criterion for a reviewer (for example "does option X meet requirement Rn?"), never decide.

## Pilot (backlog, after PX3)

Model tier routing in shadow mode: log every subagent or `opencode run` spawn with the task brief (at most 4k
tokens, English) as state, one choice question over the tiers, the probabilities, and the tier actually used plus
its outcome. Ground truth is the outcome (accepted, or re-dispatched to a higher tier), not the pm's first choice.
Evaluate after at least 300 spawns: at confidence ≥ 0.9, agreement with the final accepted tier ≥ 90% and coverage
≥ 50%; quota effect measured with `scripts/claude_usage.py`. Starting the imajev server needs the user's approval
at that time.
