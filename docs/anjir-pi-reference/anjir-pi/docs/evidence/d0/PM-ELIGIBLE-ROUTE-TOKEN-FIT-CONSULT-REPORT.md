# PI-ELIGIBLE-ROUTE-TOKEN-FIT-CONSULT-20261015-01 — pm judgment

pm session e7d54267 (Claude Opus 5.5), 2026-10-15 ~03:25 UTC. One round. No inference, no install, no settings change, no credentials read. pm read only: local Pi 1.1.0 help/docs/dist (Mac host, not the VPS), non-secret fields of `~/.pi/agent/models.json` (key fields skipped), local Python package presence. pm did NOT re-fetch the Z.ai pages Pi quoted; Pi's quotes are taken as Pi's evidence.

## Evidence table

| # | Fact | Source | Kind |
|---|---|---|---|
| E1 | `pi` 1.1.0 has `--no-tools` ("all built-in, extension, custom, and MCP tools disabled"), `--no-session`, `--no-context-files`, `--no-extensions`, `--no-skills`, `--no-prompt-templates`, `--no-mcp`, `--system-prompt <text>` | `pi --help`; `docs/cli.md:125-126` (package `@earendil-works/pi-coding-agent` 1.1.0) | declared API |
| E2 | No CLI flag for a per-request output cap | `pi --help` full flag list | declared API (absence) |
| E3 | openai-completions provider maps `options.maxTokens` to `max_tokens` or `max_completion_tokens` (per `compat.maxTokensField`) | `dist/core/model-config.js` (+ provider code in dist) | source |
| E4 | Model schema has optional `maxTokens` and `contextWindow`; unset limits are "unknown" | dist schema; `docs/virtual-models.md:58` | source/doc |
| E5 | Local `models.json` `zai` entry: `baseUrl https://api.z.ai/api/coding/paas/v4`, `api openai-completions`, model `glm-5.3`; no `maxTokens`, no `contextWindow` | `~/.pi/agent/models.json` (non-secret fields) | config metadata |
| E6 | Whether the CLI path sends the model's `maxTokens` as the request cap by default | not traced to the call site | NOT VERIFIED |
| E7 | No `tiktoken`, `tokenizers`, `transformers`, `sentencepiece` in `~/.anjir/venv` (3.12) or system `python3`; HF cache holds one unrelated model; no GLM `tokenizer.json` under `~` (depth 6) | local check | absence |
| E8 | Local Pi docs list "ZAI Coding Plan (Global)" as a built-in provider (`ZAI_API_KEY`) | `docs/providers.md:46` | declared API |

## 1. Policy-eligible mechanism

- **Declared API that exists now (E1):** `pi -p --no-tools --no-session --no-context-files --no-extensions --no-skills --no-prompt-templates --no-mcp --system-prompt "<author contract>" --model zai/glm-5.3 "<prompt>"`. The model is declared zero tools, gets no prior history, and loads no AGENTS.md. This is a tool-less author at the request level. It says nothing about OS containment, and none is needed when no tool is declared.
- **Output cap:** there is no CLI flag (E2). The only existing lever is a model entry `maxTokens` (E4), and the request field mapping exists (E3). Whether the CLI sends it on every request is NOT verified (E6). So "enforceable per-request cap through existing CLI" is **not established**. The two routes:
  - (a) A dedicated model entry, e.g. `glm-5.3-author` with `maxTokens: 16384`, in Pi's `models.json`. That is a config change on the Pi host, so it is gated.
  - (b) SDK/RPC call with `options.maxTokens`. That is new code, a proposed modification.
- **Eligibility ranking:**
  - Native Pi with the provider Pi already ships (E8): Pi is on Z.ai's supported-tool list, per your fetch. It is the closest route to §4.2.
  - Staged raw-HTTP wrapper r3: weakest route. A custom client against the Coding Plan endpoint is exactly what §4.2 restricts, per your quote. pm recommendation: park r3 for Coding Plan use and do not propose its install for this purpose.
- Headless `-p` use of Pi is still Pi. Whether scripted use counts as "supported tool" use is a provider-terms question that no local evidence settles.

## 2. Token fit without a tokenizer

- **Exact tokenizer:** absent locally (E7). No install is needed for a defensible bound.
- **Upper bound:** for any tokenizer where every token covers at least one input byte, tokens ≤ UTF-8 bytes. Byte-level BPE and SentencePiece with byte fallback both satisfy this. Assumption to state: no normalization expands the text. It holds for byte-level BPE; for GLM-5.3 the tokenizer family is not verified by pm.
- **Your source serialization:** 161,581 bytes, so ≤161,581 input tokens plus template/system overhead.
  - It fits a 1M context.
  - It does NOT provably fit 128K (the local catalogue and unresolved effective route limit).
- **Fit path without any tokenizer:** split into parts with bytes + output cap + overhead ≤ the route limit you must assume. For 128K: 131,072 − 16,384 output − 4,000 overhead gives ≤110,000 bytes per part, so 2 parts. This is a proof under the stated byte assumption, not an estimate.
- **Credit upper bound, one 161,581-byte input + 16,384 output:**
  - GLM-5.3: (161,581×6.9 + 16,384×24)/10,000 = **150.8 credits** at peak rate; 75.4 off-peak. That is ≤7.5% of Lite 2,000/5h and ≤1.5% of 10,000/week.
  - Flash: 50.3 / 25.2.
  - Holds only if the output cap is actually enforced (E6). Reasoning tokens are assumed inside the output cap; not verified.
- **Missing artifact:**
  - The final author prompt (system contract + part split) and the reviewer prompt. Pi can serialize both now.
  - Their byte counts make the bound exact under the assumption. No private user action is needed for that.

## 3. Account policy

No non-secret evidence pm holds resolves Coding Plan applicability. pm's own earlier read (docs.z.ai, 2026-10-15): DPA "do not store any of the content"; no training/opt-out statement found. Absent statements:
- (i) That content sent through Coding Plan tools is covered by the API DPA §4(b).
- (ii) That Coding Plan content is excluded from development/improvement under Additional Terms §3(b).

Account evidence (order/contract page) needs the user's login and is not reachable without credentials. A native user OK accepts risk; it does not remove a provider restriction.

## 4. Finite next actions

Executable now, no gate:
- **A1 (Pi, VPS):**
  - Record the VPS `pi --version` and `pi --help`.
  - Read its own installed `docs/cli.md`, `docs/models.md` and the dist call site that builds request options. The aim is to settle E6: whether model `maxTokens` reaches the request.
  - Evidence: version + file:line. The VPS version may differ from Mac 1.1.0.
- **A2 (Pi):**
  - Serialize the final author prompt in ≤110,000-byte parts and the reviewer prompt.
  - Record bytes and sha256, then fill the byte-bound credit table.
- **A3 (Pi):** write the decision packet: A1+A2 results, then the one proposal below.
- **A4 (pm, on request):** if Pi lacks read access for A1, pm reads the VPS Pi install read-only over ssh.

Genuine gate, one combined proposal for the native user (Pi writes it, pm does not ask it now):

> Route Batch A author to native Pi headless, flags as in §1, model `zai/glm-5.3`, off-peak only (never Mon-Fri 13:00-17:00 WIB), via a dedicated `models.json` entry with `maxTokens` 16384 (if A1 shows it reaches the request). Max 3 calls (2 author parts + 1 conditional patch), ≤400 credits total. Private repo content goes to Z.ai under Coding Plan terms with statements (i)/(ii) absent. Raw wrapper r3 not used. One answer: yes / no.

If A1 shows `maxTokens` does not reach the request, the proposal changes to route (b). That is new code, a separate plan item, not this gate.

No repeated activation, manifest or wrapper checks are needed.
