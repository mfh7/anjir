# Spec/plan routing consultation — evidence, no worker launch

2026-10-14 · Request `PI-SPEC-PLAN-ROUTING-20261014-01`. User accepted D0 contracts/deferred gates, asked for economical task/model/harness allocation FIRST, and explicitly invited confirmation with existing CC PM before execution. This consultation does not approve the proposed routing or launch spec/plan workers.

**Superseded as current routing guidance:** [later PM confirmation](CC-PM-ROUTING-UPDATE.md) holds OpenAI/Atria, corrects the F0 dry-run proposal and records the headless-Pi containment/tool-less-route blocker. Original observations below remain historical, not launch permission.

## Provenance and coverage

Attributed external Pi socket relay to current registered `pm` Claude session `922f3974-4b66-4b49-a2b2-8e8eaad52720`, after read-only DB/cwd/harness and socket-liveness checks. Delivery `2026-10-14T15:21:16.323391+00:00`; response observation starts at byte `1490467` in that holder's existing transcript. Request-bearing user record and assistant terminal reply observed. `ROUTING-DELIVERY.json` / `ROUTING-RESPONSE.json` copied into `/tmp/anjir-pi-adversarial.KqHn7h`, remote copies in `/tmp/anjir-pi-adversarial.1GZwCw`. External relay is not a human grant, registered Pi sender or ledger verdict.

PM reports read-only examination of seat_runs since 2026-10-01, not a new experiment: Terra/Codex 100 runs, mean 4.6 min, 1 failed; DeepSeek V4.1 Flash/opencode 67, 11.1 min, 2 failed; GLM Flash/opencode 21, 29.7 min, 5 failed; Z.ai GLM 5.3/opencode 9, 11.2 min, 0 failed; Atria wrapper 5, 55 min, 0 failed. These PM-reported heterogeneous samples are NOT matched benchmarks, reproducible quality estimates, or guarantees; underlying records were not independently audited for this consultation.

## Confirmed pattern / proposed Pi adaptation

- No-code plan remains **slice-SO-only**, user 2026-10-14 09:31/09:36, SO `338536a`, reviewed plan at `211febf`. General CC process §2.12/§2.17 not rewritten. Pi must adopt its own scoped format, not claim a blanket CC policy change.
- Each task retains requirements/AC/dependencies/files/interfaces, named failing tests/exact commands and expected reason, contract-level implementation steps, rerun/evidence expectations, mutation strategy and PM boundary. Developer owns actual test/implementation bodies. CC test commands/mutmut/commit mechanics need TypeScript/permission adaptation, not copy/paste.
- Review validates traceability, spec/plan consistency, ownership and baseline-test-change rationale. Two blocking rounds same component → PM design review; round 2 onward delta-focused; applicable OK locks exact hash. Wider-than-one-third change reopens full review under existing delta rule.
- Existing observed routes: `kenari/deepseek-v4-1-flash` via opencode; `zai/glm-5.3` via opencode; `gpt-5.6-terra` via Codex; `Atria-Dawn-Preview` via `claude-atria` wrapper. They can operate in plain isolated exports through `anjir seat-run` without a Pi product adapter. Kenari through Pi and headless `pi -p` under seat-run remain unobserved/pending.
- PM recommends spec author Atria, BA GLM 5.3, plan author Terra, plan reviewer GLM 5.3; writer/reviewer models differ. Opus short gates, Sol narrow coordination. Atria prohibition on SO was slice-specific, not a global exclusion.
- Check existing capacity script before batch; subscriptions cost quota. Native PM session currently requires user batch permission there. No official numeric context/output caps: bounded file briefs and ~300-line review reports are proposals, not proven hard limits.

## Privacy and cheap-model caution — primary source checked

Targeted read-only search independently located master `ec86176` `docs/decisions.md` rows at lines 190–191 and 216: 2026-10-03 free pilot conditional on verified upstream privacy; 2026-10-04 pilot stopped because upstream data policy could not be verified, applies to every Kenari `:free`, reopen only with written upstream/data-terms statement. Do not silently send private inputs to free models under today's cost preference. Public/synthetic inputs remain a proposed safe lane, not blanket approval to disclose repository material.

PM also cites cheap-model review calibration (0–1/4 versus Terra 3/4) and observed GLM Flash failures; these are attributed historical evidence, not independently rerun. They support keeping cheap/free tasks mechanically checkable and out of authoritative review, not proving every current cheap model incapable.

## Live model research

Kenari live catalog consulted: free candidates include `hy3:free`, `mimo-v2-6-flash:free`, `laguna-xs-2-1:free`, `north-mini-code:free`. Kenari free-model documentation says `:free` never charged despite nominal catalog pricing; rate/daily limits remain. No inference call/capability/privacy validation was performed.

Observed DeepSeek V4.1 Flash pricing: Rp 275/550 input/output per million, 90% promo until 2026-10-19 07:00 WIB; regular Rp 2,750/5,500. PAYG estimates are not hard account limits or subscription-cost estimates. [Kenari full docs](https://kenari.id/llms-full.txt) / public catalog and pricing remain mutable; recheck before launch.

[LLMStats SWE-Bench Verified](https://llm-stats.com/benchmarks/swe-bench-verified) retrieved: local fetch failed on robots connection, Kenari fetch fallback returned leaderboard (updated 2026-10-12). HY3 0.780, MiniMax M3 0.805, DeepSeek-V4-Pro-Max 0.806 are scouting signals only; model-variant/harness differences and Python-vs-TS/spec-writing validity preclude calling them local acceptance or assigning their scores to V4.1 Flash/free counterparts blindly.

## Next step

Present [allocation proposal](../../design/F0-spec-plan-task-allocation.md), record user routing/budget decisions, then coordinate only the accepted batch through PM's existing mechanisms/authority boundary. No worker, free/paid inference pilot, installation, source/config/ledger/Git change, session transition or F0 implementation launched in this consultation.
