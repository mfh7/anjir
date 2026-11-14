# Cheap-task routing — mandatory cost discipline

2026-10-15. User explicitly requires Sol not to perform easy/mechanical tasks itself and asks PM for alternatives beyond DeepSeek. Root AGENTS.md is the standing rule. This document records selection evidence and actual capability limits; not a benchmark verdict, general privacy override or Batch A/F0 grant.

## Three lanes

1. **Deterministic:** scripts/tools, no inference. Hashes, IDs/counts, links, JSON validation, test commands. Sol may issue a concise tool command/read the summary, not manually recreate the work.
2. **Bounded language work:** delegate extraction, formatting, inventory, traceability and objective screens to a suitable cheap model. Minimal inputs, one round by default, no fallback/retry, cited outputs and deterministic acceptance where possible. Sol checks exceptions, not the whole task again.
3. **Consequential judgment:** architecture, security/authority ambiguity and final integration stay with the authorized coordinator/independent strong reviewer. Cheap screening does not substitute decisive independent review.

## Shortlist and point-in-time prices

Kenari model catalogue queried directly in this session. Rupiah per **1M input/output tokens**, not run totals. `kenari/` prefix denotes Pi provider; Kenari API uses the model ID without that prefix.

| Route | Input/output | Suitable role / evidence limit |
|---|---:|---|
| `kenari/deepseek-v4-1-flash` | Rp275 /Rp550 promotional; normal Rp2750 /Rp5500 | Bounded extraction/execution from precise briefs. PM reports successful SO tasks and diagnostic loops mitigated by low thinking; not independently reproduced here. |
| `kenari/glm-5-3-flash` | Rp200 /Rp600 promotional; normal Rp2000 /Rp6000 | Objective report/checklist screens. PM reports first-pass/QA examples; poor judgment calibration means it is not a decisive architecture/safety reviewer. |
| `kenari/mimo-v2-6-flash` | Rp3000 /Rp6000 | Alternative for bounded language/code understanding where task fit justifies it. PM reports useful questions and successful shadows but also spec deviation; add explicit conformance checks. |
| `zai/glm-5.3` | Coding Plan quota; not a Kenari price | Drafting/spec/plan candidate. Public tool-less pilot completed, but allowed PM tool-less long-author route/private-input policy unresolved. Not interchangeable with Kenari GLM IDs. |

Both listed promos end **19 Oct 2026 07:00 WIB** per catalogue. Recheck before spending. DeepSeek is cheaper for output-heavy work during this promo; GLM Flash for input-heavy work, but suitability dominates tiny price differences. Total cost also includes repeated input, reasoning accounting, failures and expensive coordinator/PM overhead. Unknown quota/caps are not zero cost.

PM does not recommend `kenari/qwen3-8-flash`: reported upstream failures/text-only tool-task rounds; this is PM-reported evidence for those tasks, not universal model incapability. OpenAI new workers/Atria remain held. Free/private routes, contributor-training routes and unknown-policy Nemotron remain excluded under existing gates. No automatic switch to any listed alternative.

## Evidence and capability

User-requested `PI-CHEAP-MODEL-ROUTING-CONSULT-20261015-01` delivered once to checked current PM cwd/harness/socket at 00:41:21Z. [Request](evidence/d0/CHEAP-MODEL-ROUTING-CONSULT-REQUEST.md), [delivery](evidence/d0/CHEAP-MODEL-ROUTING-CONSULT-DELIVERY.json), [terminal pointer](evidence/d0/PM-CHEAP-MODEL-ROUTING-CONSULT-OUTBOX.md), [complete PM report](evidence/d0/PM-CHEAP-MODEL-ROUTING-CONSULT-REPORT.md). Report SHA-256 `d91a4bd25e21f2983ff2ce9d508579d9a52d9cfd11ed4cc6ba9f2d90c08951fb` matches local/remote/pointer; pointer reread stable. PM's run/fitness/capability/privacy/grant claims are producer claims; the prices above are independently queried catalogue observations. Report title/body times differ from pointer timestamp; preserve as supplied.

PM reports existing headless Pi routes and suggests low thinking for DeepSeek. Tool disabling/allowlists/worktrees are **not OS containment**; `read,bash` is not a read-only security boundary. Pi CLI has no output-token flag; word briefs, deadline and round caps are soft/operational bounds, not hard output/spend caps. Direct HTTP hard-cap route remains classifier-gated. No callable subagent/model-run tool is exposed to this coordinator; no direct VPS provider-run authority is inferred from possible credentials.

Paid Kenari upstream privacy and Z.ai policy remain unverified. SO private-code routing approvals are SO-scoped evidence, not blanket permission for this repo's delegation. PM reports a native 07:36 authorization covering Pi requests, but provides no source locator in this report; this is not independently verified or sufficient to broaden scope. Preserve native gates and the exact authorized task/cost/input envelope.

## Dispatch without costly micro-consultations

Maintain this shortlist; refresh PM knowledge only for a real route/price/capability change. Group independent language tasks in one compact PM request, with one envelope per task:

- ID, exact goal, selected authorized model and thinking level;
- smallest input file/excerpt set and digests, permitted input scope;
- tool restrictions/real containment requirements (do not confuse them);
- output path/format, source citations and soft size target;
- approved call/cost/deadline limits, no retry/fallback;
- deterministic acceptance command or explicit review oracle.

PM owns launch under current scope. Pi records delivery once, polls exact-ID outbox, verifies terminal artifact hashes and checks only failures/critical exceptions. No Opus consultation per microtask. If no allowed cheap route exists, checkpoint the task and report the precise native/capability blocker; do not silently perform the whole language task on Sol.

## Current state and next action

Routing rule and shortlist recorded; consultation completed and collected; **no cheap model run requested/launched by this coordinator**. The user's new preference does not approve the earlier proposed wrapper, allow rule, Batch A or F0.

Next authorized routine task: use scripts for deterministic checks; batch any bounded language tasks for PM using this shortlist inside their accepted input/run/cost scope. If that scope or native mechanism is missing, request only that concrete gate. The earlier author-wrapper decision remains separate; this routing instruction does not resolve it.
