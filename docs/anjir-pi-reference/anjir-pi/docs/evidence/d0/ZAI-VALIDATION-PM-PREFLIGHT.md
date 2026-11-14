# PM preflight — safe candidate identified; native approval blocks launch

2026-10-14. User's local "lanjut" authorizes coordinating ONE PM-owned non-private Z.ai validation within [recorded bounds](ZAI-VALIDATION-AUTHORIZATION.md). **No inference launched. PM requires direct native-user approval before the request.** Do not re-ask local permission or impersonate that native user.

## Delivery and attributed evidence

Request `PI-ZAI-TEXT-VALIDATION-20261014-01` delivered `2026-10-14T22:42:51.800880+00:00`, registered PM `e7d54267-a07d-4a32-b5fc-22f3132ba870`, native transcript offset `1183033`. Read-only registration/cwd/harness/liveness/socket checks performed before external relay. No Pi ANJIR sender identity, ledger verdict or native-user credential claimed.

[Full PM response](PM-ZAI-VALIDATION-PREFLIGHT-RESPONSE.json), SHA-256 `7561455d7290ed2c6b772575ea60e0cc363fc094ab488a1c0f8f566436c45316`. Matching request, queue record and terminal assistant response observed before unrelated user boundary. PM expressly says it has not run the request and cannot use "lanjut" from Pi as approval for PM seat.

## PM's non-inference checks — not a successful validation

- Candidate Pi CLI: `pi -p --no-tools --no-mcp --no-extensions --no-skills --no-session --model zai/glm-5.3`. PM reports tools can be disabled, but no verified 512-token request cap or no-retry behavior in that CLI route. Rejected for this scope. These are PM-reported checks, not independent command execution by Pi.
- Candidate chosen by PM: direct `curl` from PM seat to **Z.ai GLM Coding Plan**, `https://api.z.ai/api/coding/paas/v4/chat/completions`; no `tools` field, `max_tokens: 512`, single request, no retry. Existing environment credential remains in transport only; no values copied/reported. Endpoint source is PM's existing Pi config, not a new provider substitution.
- Sole prompt: `Return exactly the plain text ANJIR_ZAI_TEXT_VALIDATION_OK`.
- PM judges this request mechanism meets the communicated bounds. This is a **preflight finding**, not proof of provider response, cap compliance, no tool calls, usage, model fitness or OS containment. Exact sanitized command/execution evidence and usage are still due after the authorized call.
- Report intended for PM session scratchpad; PM will return path + SHA-256. There is no validation-report path/hash yet, and no CC run ID/verdict is fabricated. Unrelated SO repair work remains outside Pi evidence.

## Actual next action / minimal native identity gate

**User, directly in existing PM session:** approve the request PM is already asking about. Suggested exact scoped text:

> Setuju satu request curl ke zai/glm-5.3 melalui Z.ai: prompt nonprivat ANJIR_ZAI_TEXT_VALIDATION_OK, tanpa tools, max_tokens 512, tanpa retry/fallback. Belum Batch A atau coding F0.

This is the sole necessary human-principal action; user need not carry brief, command, file or report. Do not paste this into PM as if Pi were the human. Do not queue another run/reminder or silently switch provider while waiting.

**After native approval:** PM launches at most the single request if its safe bounds still hold and preserves report. Pi collects/verifies report/response/hashes and actual request count/usage; success only supports separately proposing Batch A, never auto-starting it. Errors/empty/length response remain one attempt, no retry.
