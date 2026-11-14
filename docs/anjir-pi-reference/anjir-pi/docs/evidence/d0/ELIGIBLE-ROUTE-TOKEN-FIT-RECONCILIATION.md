# Eligible route / token-fit reconciliation — concrete progress and actual boundary

2026-10-15. Request `PI-ELIGIBLE-ROUTE-TOKEN-FIT-CONSULT-20261015-01`, terminal report collected: [PM report](PM-ELIGIBLE-ROUTE-TOKEN-FIT-CONSULT-REPORT.md). SHA256 local/remote/pointer `31b8cd133a615317c2c068f8247a2028379be850e1a86e561a6259c539151d11`; request/fixed-path binding and stable pointer re-read verified. PM's report publication time/body clock differ; do not claim exact chronology. Watch120688e1-d9bb-46fd-89de-5adb8bfeb6c1 succeeded/terminal; no duplicate/live collector needed.

## Actual new preparation completed (not repeated activation checks)

1. Existing PM assessed actual Mac Pi1.1.0 docs/source/non-secret metadata; no compatible installed offline tokenizer found on its bounded search. PM did not re-fetch public policies; policy findings remain Pi-observed. Full no-tools CLI has no output-cap flag; local model cap field exists but PM had not traced it to serialization.
2. Pi independently read VPS Pi1.2.0 README/SDK/CLI/Settings completely and relevant installed source. `PI_OFFLINE=1 pi --no-extensions --no-mcp --version` returned1.2.0 without model invocation. [Local preparation note](ELIGIBLE-ROUTE-LOCAL-PREPARATION.md).
3. Deterministic full proposed author request now exists locally, not just source inventory: [metadata](BATCH-A-AUTHOR-PROPOSED-REQUEST-METADATA.json),165331 bytes, hash `3dccc21ed074424ab344b8161f8d257563b02f2ade7da8c8c897bc3928bd7bbc`. Existing scope instructions copied verbatim, complete pinned source serialization, one proposed initial request/max_tokens16000. No dispatch or upload.
4. Official public offline tokenizer identified by revision/hash/rounded size20.2MB/license: [candidate](GLM53-OFFLINE-TOKENIZER-CANDIDATE.md). Not downloaded/installed. Both local Python/Node resolution and PM bounded Python/cache checks show no compatible usable tokenizer established.
5. Source trace and mocked offline serialization narrowed cap uncertainty without inference: [offline evidence](PI-MODEL-CAP-OFFLINE-SERIALIZATION.json).

## Cap trace: checked facts, not hosted guarantees

Installed package roots documented in local prep note. References:
- pi-coding-agent/dist/core/sdk.js:193–209 spreads agent request options into request settings;263–273 routes via modelRuntime.streamSimple.
- pi-coding-agent/dist/core/model-runtime.js:494–518 prepares concrete-model request and calls provider.streamSimple. Virtual-model routing has distinct limits; not used in the offline fixture.
- pi-ai/dist/api/openai-completions.js:518–530 calls buildBaseOptions.
- pi-ai/dist/api/simple-options.js:18–24 sets maxTokens to context-clamped `options?.maxTokens ?? model.maxTokens`.
- pi-ai/dist/api/openai-completions.js:588–595 serializes positive maxTokens as max_tokens or max_completion_tokens according to compat.

Offline mock used synthetic model fixture provider zai/maxTokens16000/context1048576; no options.maxTokens; injected fetch captured exactly one body with max_tokens16000 and no tools field, returned synthetic SSE. Global fetch throws on any nonmock attempt. Dummy auth placeholder only, no real credentials read. Fixture usage is NOT real provider/model usage. This proves fallback model cap serialization in the installed provider, NOT real service compliance or full CLI isolation/call-count correctness. Fixture thinking enabled; reasoning_effort field absent under its default compat, so do not claim low-effort request was serialized. A future route must explicitly establish correct supported reasoning mapping.

## PM recommendations not silently accepted

- Two author parts change the proposed one-initial-call envelope and may break complete-source/spec reasoning. No split, extra call or output-limit enlargement adopted.
- Tokens<=UTF8 bytes is conditional on tokenizer preprocessing/no expansion and deployed tokenizer equivalence; PM explicitly did not verify GLM tokenizer family. Public metadata discovered later does not prove preprocessing semantics. The supplied161581 source bytes also precede165331-byte proposed request. No unconditional 'fits1M' or credit upper-bound claim accepted.
- Reviewer final prompt cannot be fully serialized before actual author output exists. Only a template/budget can be proposed; no fabricated final reviewer token-fit claim.
- Bare headless Pi flags omit agent-level retry/compaction/cache-warming policy. Installed Settings documents retry.enabled=true/maxRetries3 by default, provider retries0, compaction enabled, cacheWarming streaming. A one-call/no-background-call author requires explicit approved run-isolated settings and validation, not default CLI assumptions. No settings changed now.
- PM proposed max3 calls/400 credits/private-input risk acceptance; this changes unaccepted allocation and lacks proven total bounds/Opus accounting. It is not authority or a sufficiently justified launch proposal.

## Recommended direction and genuine missing permission

Park raw-HTTP wrapper for Coding Plan use. Supported Pi is the better documented candidate, not proven that arbitrary SDK/custom headless use is approved. No client spoof/fallback.

Preparation can advance further only with a new bounded tooling grant or supplied existing capability: an isolated offline tokenizer runtime + pinned official tokenizer/config/license (no weights/private upload/inference) and, separately, a reviewed run-isolated native-Pi settings/cap proof. Setup/activation of local async was already granted, but did not authorize these unrelated tokenizer/author-route effects. Do not expand active coordinator settings/model or move credentials.

Smallest proposed next permission: allow Pi to prepare an isolated offline GLM5.3 tokenizer setup using only official tokenizer/config/license at pinned revision, tokenizer.json published20.2MB/hash, plus a reviewed compatible tokenizer runtime with dependency versions/hashes recorded before use; no model weights, provider calls, credential reads, private upload, author worker, settings/allow rule, Batch A/F0 or Git effect. Resolve hosted tokenizer/template equivalence separately; offline count alone is not account-policy proof. Runtime version/download details are not yet accepted, so this is bounded setup permission, not a hidden exact package selection already performed.

Other genuine decisions remain exact private-input authority/account applicability and future Batch A native/cost envelope. Pi has now done the PM coordination and available public/local source preparation; it must ask the smallest new tooling question rather than claim these were all user-blocked from the outset or rerun finished checks.
