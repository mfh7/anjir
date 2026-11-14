# quota-lib code review round 3 — pm answers (2026-10-19 13:40 WIB)

Review: Sol (`openai/gpt-6.1-sol` via Pi), seat `code-review`, run in `sol-cr-quota-3`, report `cr-3-sol.md`, head `96ffd57`, verdict `blocking`, major 12, minor 13. Findings 9-11 measured fixed (10 including I2 across a 12-pair lane matrix). Author of the fix: Terra (differs from the reviewer).

## Design review status (process §2.2)

Third blocking round on the machine parse/state component. The design of `cr-2-pm-answers.md` stands: I2 is confirmed held; I1 is correct but my required-change list applied it only to Kenari and Z.ai, although I1 states "every value printed on an `ok`/`expired`/`stale` row". Finding 12 is that gap, not a new class; the pm design review was incomplete. This file amends required changes 1-4 there with 5-7 below; I1, I2 and approach C are unchanged. Every machine measurement now goes through the one shared required-measurement helper; no machine row builder keeps its own numeric coercion.

## Answers

12. **Major, accepted** (code read confirms: `claude_rows` skips a present object with `utilization` `None` and accepts `True` via `finite`; `codex_machine_rows` skips present windows with missing or unparsable `used_percent`; `codex_rows`, used by the rollout machine path, has `get("used_percent", 0)`).
13. **Minor, accepted.** The raw per-mutant results and M3-M5 logs of fix-2 stayed in ignored `.devrun/`; durable evidence belongs under `docs/evidence/quota-lib/mutation/`.

## Required changes (amendment to `cr-2-pm-answers.md`)

5. **Claude** (`claude_rows`, both accounts): a window key that is absent stays omitted; a present window object whose `utilization` is missing, `null`, boolean, non-numeric or non-finite fails that account (`unknown`, `account=a|b`, `reason=parse`, exit 3); the other account is unaffected. No partial success by dropping the malformed window. Measured `0` stays valid.
6. **ChatGPT API** (`codex_machine_rows`): same rule for `primary_window`/`secondary_window` `used_percent`; an invalid API payload is an API failure and takes the existing rollout fallback (established behavior, unchanged). **Rollout machine path** (`codex_rollout_machine`): validate each row's measurement with the shared helper on the machine side (no `get(..., 0)`, no boolean); a rollout file with an invalid measurement is skipped like an unparsable file today; no valid rollout left -> lane `unknown`, `reason=parse`. The human/TUI parsers (`parse_codex`, `codex_rows`, human output) are not changed; the eleven frozen tests stay unchanged and green.
7. **Mutation evidence:** commit the raw current mutmut results (`mutmut results --all true` output and the non-killed list) and the M3-M7 logs under `docs/evidence/quota-lib/mutation/`; remove the blanket "all render-path mutants killed" claim; keep an individual disposition for each surviving equivalent mutant (including the `_claude_lines`/`_kenari_lines`/`_zai_lines` source-string survivors) and for every new or changed survivor of the actual rerun, by ID. New manual mutants, each must be killed: (M6) `claude_rows` accepts a boolean `utilization`; (M7) the rollout machine path reads a missing `used_percent` as `0`.

Tests (default wiring, both Claude accounts, both API windows, the actual rollout fallback from a synthetic JSONL under TMPDIR): missing, `null`, `true`, `false`, `"x"`, `NaN`, `inf` rejected; measured `0` accepted.

Routing: Terra again (decision 2026-09-30 "Code-review fix routing"); kenari still down. Then code review round 4 by Sol.
