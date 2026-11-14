# PI-BATCH-A-MECHANISM-CONSULT-20261015-01 — pm consult (2026-10-15 07:38 WIB). Nothing launched.

Classification: **completed (consult)**; launch gated (see Gate).

## Mechanisms that exist today
1. `anjir seat-run --slice --phase --seat --model --log -- <command>` (pm-owned run record). Precedent on Z.ai: SO plan review round 4, `seat-run r-2c862e953495 ... seat=plan-review model=zai/glm-5.3`, exit 0, 9.8 min (`.devrun/so/pr-4.rec`). The `.rec` does not record the child harness; that run was an agentic (tool-using) review, not tool-less.
2. Tool-less Z.ai text call: only proven route is the single curl of PI-ZAI-TEXT-VALIDATION (no `tools` field, `max_tokens` honoured, HTTP 200). When the pm ran it, the auto-mode classifier DENIED it (`[Exfil Scouting]`, key from env); the native user ran it with `!`. So a pm-run tool-less Z.ai call is NOT natively permitted today.
3. Pi CLI tool-less: `pi -p --no-tools --no-mcp --no-extensions --no-skills --no-session --model zai/glm-5.3` disables tools, but Pi has NO output-token flag; a ceiling cannot be enforced through Pi.
4. Opus BA: `anjir seat-run` with a Claude child on Opus (house route for BA). A hard output cap for that child is not set by anything the pm has verified (unknown).

## Limits and fit (facts vs unknown)
- `pi --list-models` (read 05:4x WIB): `zai glm-5.3` context 128K, max output 16.4K. Proposed author ceiling 24000 output tokens DOES NOT FIT that listed maximum.
- Reasoning in `max_tokens`: observed once — `completion_tokens` 132 included `reasoning_tokens` 121 under `max_tokens` 512, `finish_reason=stop`. So reasoning is counted inside completion tokens; that a cap truncates reasoning first is not verified (unknown).
- Input size: 158,842 UTF-8 bytes; token count NOT measured (no tokenizer run); a rough 3-4 bytes/token guess gives ~40-55K tokens — unverified estimate. Fits 128K context only if the estimate holds, plus output.
- Capacity (read-only `scripts/capacity.sh`, 07:37 WIB): Claude 5-hour 25% used (reset 01:00Z), 7-day 2%; Z.ai GLM Coding Plan lite unit=3 1% (reset 03:47Z), unit=6 32% (reset 2026-10-18).
- Z.ai private-repo input policy: NOT verified in this pm session (unknown). Precedent only: the user routed SO reviews to GLM on Z.ai (memory 2026-10-11, "reviews/helpers go to GLM on Z.ai"); that is a routing decision, not a checked data policy.

## Gate (smallest native action)
For a pm-run tool-less GLM author call: the native user must approve one purpose-built wrapper (e.g. `~/.claude/scripts/zai-text --max-tokens N --in <file> --out <file>`, no tools field, no retry) AND add an allow rule for exactly that script; the pm writes the wrapper only after that OK. Alternative without a new script: the user runs each call with `!`. The Opus BA via `anjir seat-run` needs no new permission, but a Batch A launch itself needs the native user's explicit OK (the /new and curl approvals do not cover it).

## Recommended bounded envelope (proposal, not approved)
- GLM author: 1 call, `max_tokens` 16000 (under the 16.4K listed max), 15-min deadline, no retry.
- Opus BA: 1 call; cap cannot be enforced, so bound by brief ("<= 8000 tokens") and record actual usage.
- Conditional GLM patch 1 call `max_tokens` 12000 + same-reviewer delta 1 call; total <= 4 calls.
- Before launch: measure the input token count with a local tokenizer-free count (characters/bytes recorded) and verify the Z.ai data policy page.
