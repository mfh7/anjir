# Batch A scope and PM execution mechanism — preparation draft

2026-10-15. **PROPOSED, NOT ACCEPTED / NOT DISPATCHED.** This is a bounded allocation envelope, not the implementation spec or a launch grant. D-029 contracts and D-030 completed validation remain unchanged. See [allocation](F0-spec-plan-task-allocation.md) and [successor delta](../RESUME-AFTER-REFRESH-20261015.md).

## Objective and ownership

Produce one complete F0 implementation **spec**, then an independent substantive BA. Do not write product code or executable test bodies. Preserve all 49 SPEC rows plus B-01, distinguish F0 obligations from deferred production gates, and retain Q1–Q7 selections and Q8–Q10 deferrals. A missing schema detail is an author obligation, not permission to reopen settled architecture or silently narrow acceptance.

Pi owns input preparation, mechanical checks, exact-ID result collection and evidence reconciliation. PM owns model launches, credentials, capacity checks and native command permission. No new OpenAI-family worker, Atria, free/private input route, Kenari substitution, automatic Opus-author fallback, real worker, Batch B or F0 launch is included.

## Candidate bounded input

[Candidate manifest](BATCH-A-PROPOSED-INPUT-MANIFEST.json): eight local files, **158,842 UTF-8 bytes**, hashes and exact 49 acceptance IDs. Includes SPEC, D0 design, selected-contract bundle, disposition/test map, both completed reviews, PM gate and decision ledger. This is a local inventory, NOT a payload already sent to Z.ai or proof of provider privacy permission. No secrets, credentials, private transcripts, live ledger/DB, full archive or user-owned analysis are included.

Before launch, PM must validate the selected Z.ai route's private-input policy and serialize a self-contained, hash-pinned packet: full relevant contracts and acceptance map, selected decisions, source-pin summary, review obligations and explicit non-goals. If extracting decision excerpts instead of the full ledger, pin excerpt bytes and source ranges separately; do not claim an excerpt has the original file digest. Never silently truncate inputs or replace contracts with a narrative summary. Provider token count/capacity must be measured or conservatively bounded on the exact final serialization; bytes/4 is not a verified tokenizer count.

## Proposed resource/run envelope — coordinator choices, not user decisions

- Author: exactly one initial tool-less `zai/glm-5.3` request through Z.ai Coding Plan, PM-owned. Revised proposed output ceiling **16,000 tokens including provider-counted reasoning**. PM's catalogue observation is 128K context /16.4K maximum output; the initial 24K proposal is withdrawn as incompatible. This catalogue limit is PM-attributed, not fresh endpoint validation. PM observed reasoning counted within completion in the pilot, not cap-exhaustion behavior. Proposed host deadline **15 minutes**, no automatic retry/resume/fallback. Truncation or ambiguous delivery stops the phase; it is not permission for a continuation call.
- Reviewer: one independent existing Opus substantive review of the complete candidate spec plus full relevant pinned inputs. Proposed output ceiling **8,000 tokens** where enforceable; otherwise PM must state the actual enforceable bound before acceptance. Separate author context and contribution lineage; author self-check is not independent review. Quota check is required, not a new capability probe/inference.
- Conditional patch: at most **one** GLM patch request (proposed ceiling 12,000 output tokens) and **one** same-reviewer delta recheck (4,000 output tokens), only within an accepted conditional patch budget. Preserve original outputs and exact revisions. Maximum four model calls. Requested output budgets sum to 40,000 tokens, but this is **not an enforceable aggregate hard cap**: the Opus child hard cap is unverified, and a brief asking for 8K/4K is only a soft target. Hard-cap acceptance therefore remains blocked or needs explicit acceptance of this limitation; input/repeated-context costs are additional.
- PM must report exact model context/output ceilings, current subscription headroom for both roles, enforceable request limits, serialized input token bound, reasoning accounting and expected total input/output use. If any cannot fit, return a revised envelope before launch; no hidden splitting or quota-consuming test call.
- Two blocking rounds on the same component go to PM design review; no unbounded repair loop. A timeout, partial response or unknown network outcome does not permit inference retry or another author.

## Required spec/report contents

First testable contracts: receipt scope/uniqueness, canonical payload digest and limits, revisions and validation errors, state/events/intents atomicity, prepared/dispatching transitions, stop/dispatch linearization, artifact source generation, and every crash boundary. Include fake-current-target single-effect grant/unknown reconciliation, immutable occupancy/provenance, finite persisted retry policy, checkpoint/successor/wakeup recovery, epoch/sequence resync and tested-host node:sqlite behind Persistence port.

Author returns a complete spec with stable sections, all 49 acceptance IDs+B-01 mapped exactly once in a coverage table, explicit deferred gates/owners, contract failure oracles and assumptions. No executable implementation pasted as a plan substitute. Reviewer returns severity, exact section/source citations, adversarial traces, required dispositions and a clear applicable verdict on the **exact spec hash**. Short/no-findings review is not safety proof.

PM publication must bind exact request ID, input manifest/payload hash, model/route, output artifact/report paths+SHA-256, call counts, finish reason, tool-call absence, observed usage and limits/unavailable metrics. Preserve raw response as data; never execute it. Pi retrieves terminal outbox pointer and artifacts, verifies bytes and request binding, and runs mechanical coverage/hash checks. BA verdict is not F0 permission.

## Allowed PM mechanism assessment

1. **Recommended candidate:** existing PM-owned tool-less Z.ai HTTP route, using existing credential handling, only after native policy permits the exact operation and bounds. The public marker pilot proves only that tested call under native-user execution; it does not prove private-input permission, long-output fitness, quota or autonomous PM execution.
2. Existing tool-enabled `seat-run`/headless Pi writer: **not acceptable as a workaround**. Worktree, cwd, tool lists and post-run scans do not establish preventive OS confinement. No new harness/controller installation is authorized.
3. Native user running each curl: historical pilot mechanism, **not the default Batch A operating model**. If no agent-owned allowed route exists, report the precise native gate; do not shift command/report courier duties to the user or bypass policy from Pi.

The PM classifier denied both pilot curl and later bootstrap delivery. A successful `/new`/model change does not relax either denial. Native standing lifecycle authority and batch launch/native command policy are distinct.

## Consultation result and actual gate

`PI-BATCH-A-MECHANISM-CONSULT-20261015-01` delivered to checked PM binding `e7d54267-a07d-4a32-b5fc-22f3132ba870` at 00:34:35Z; terminal completed consultation collected. [Full report](../evidence/d0/PM-BATCH-A-MECHANISM-CONSULT-REPORT.md) SHA-256 `f9ee52b3cc87446312c2f89d946fc8d1221fc295e5483fd119d5a545c7e27f84` matches local/remote/pointer; reread pointer stable. This is not a launch grant.

PM reports: no existing natively permitted tool-less author route; Pi CLI lacks an output-token flag; tool-enabled seat-run is not a confinement substitute; Opus hard cap unknown. Capacity at PM's stated 07:37 WIB observation: Claude five-hour 25% used/seven-day 2%; Z.ai lite unit=3 1%, unit=6 32%. These are producer observations, not independently queried quotas or reserved future capacity. Report title/body timing differs from pointer publication time; preserve timestamps as reported, not an exact chronological guarantee. Z.ai private-input policy remains unknown. Byte/character counting is mechanical evidence, **not token measurement** despite the report's tokenizer-free-count suggestion.

PM recommends a new purpose-built `~/.claude/scripts/zai-text` wrapper and an exact native allow rule. Both are new tooling/security effects outside current preparation authority; neither exists/has approval through this consultation. User-executed per-call curl is not our recommended fallback.

### Proposed wrapper contract for a separate permission decision

If separately authorized, PM prepares a tool-less fixed Z.ai Coding Plan/glm-5.3 wrapper using existing credentials without printing/copying them, no tools field, no retry/redirect/provider/model fallback, explicit integer max_tokens <=16000, pinned input file/hash, bounded network deadline, fixed ownership-proven output paths, and raw response/usage/hash publication. Non-2xx, malformed response, truncation or unknown delivery stops without retry. No arbitrary endpoint/command parameters or executing generated text. Request/response may contain private data; input policy must be resolved before inference. Independent script/security review is required before any native allow rule. None of this is installed or tested.

### Current status correction — 2026-10-15 activation successor

The create/review permission above was subsequently granted and executed; do not request it again. `PI-ZAI-WRAPPER-CREATE-REVIEW-20261015-01` and targeted `PI-ZAI-WRAPPER-DEADLINE-CORRECTION-20261015-01` are terminal and collected. [Correction report](../evidence/d0/PM-ZAI-WRAPPER-DEADLINE-CORRECTION-REPORT.md) hash `08b0bb2fa476c8c04c4cd32491afed605205a4aea7e2063888586e909ce63be2`; r3 artifacts are staged only. PM's offline test/deadline claims are not a live endpoint or confinement verdict. The historical mechanism consultation/proposal above is retained as provenance, not current permission state.

Successor rechecked candidate inputs: 8/8 hashes and byte counts, 158842 total bytes, exact 49 acceptance IDs. Static docs checks:95 Markdown/409 relative links, archive9/9, requirements19/19, SPEC49+B-01 PASS. This is not tokenizer measurement or Batch A acceptance. Local async activation/list-only verification is complete; it does not authorize private-input delegation or a worker pilot.

**Current provider-policy correction:** [public Coding Plan eligibility/token-fit findings](../evidence/d0/ZAI-CODING-PLAN-ELIGIBILITY-AND-TOKEN-FIT.md) show supported-tool restrictions and an explicit restriction on standalone general-purpose API use absent written agreement. Pi is listed as supported; the custom wrapper is not proven eligible. Therefore the historical wrapper recommendation above is on hold for use, not merely waiting for an allow rule. Do not infer provider permission from endpoint availability, prior marker success or native user approval. Generic public GLM-5.3 limits also conflict with the old catalogue observation; exact route/account capacity is unresolved, and the published tokenizer schema only lists glm-4.6.

**Next action:** PM assesses an existing policy-eligible supported-tool path and labels missing evidence; Pi collects the current continuation consultation and reconciles the finite prep queue. Establish provider eligibility, exact account private-input coverage and final serialized token fit before proposing native install/allow rule or requesting distinct Batch A allocation/cost acceptance. No native/security or inference effects are authorized now. Do not repeat wrapper creation/review or invent a test call; current user excludes wrapper allow rule and Batch A/F0.
