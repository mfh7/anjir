# Routing update — OpenAI/Atria held; workflow and harness limits clarified

2026-10-14. User requested confirmation because OpenAI limits are critical and CC task/model allocation changed. **Read-only consultation completed; no worker/pilot/implementation launched.** Supersedes earlier Atria/Terra allocation as a current recommendation, not historical evidence.

**Subsequent correction:** [explicit PM provider/owner confirmation](GLM-PROVIDER-OWNER-CORRECTION.md) establishes Z.ai `zai/glm-5.3` and PM-owned launches. Any paid Kenari preflight mentioned below was the assistant's additional proposal, now withdrawn. Use allocation rev 3; do not present that detour as PM intent or current permission request.

## Locators and primary-source check

Existing PM `fe64d220-1aa5-4e3b-956a-44b6e6173d8d`, external Pi socket relay after read-only registration/cwd/liveness checks. Three bounded consultations, with request-bearing user record and terminal assistant response observed, stopped before unrelated user records:

| Request | Sent UTC / transcript byte offset | Purpose |
|---|---|---|
| `PI-SPEC-PLAN-ROUTING-20261014-02` | `16:48:05.892722` / `1589287` | Latest approved routing/workflow, not launch |
| `PI-SPEC-PLAN-ROUTING-20261014-02-CLARIFY` | `16:50:24.201196` / `1657295` | Retract implementation dry run; cheap screen versus decisive review; containment |
| `PI-SPEC-PLAN-TEXT-ONLY-CHECK-20261014-01` | `16:51:48.863388` / `1677330` | Existing tool-less route versus untested candidates |

Transcript is the existing mini PM project transcript for that native ID. Delivery/response JSON copies retained under `/tmp/anjir-pi-routing-update`; remote originals under `/tmp/anjir-pi-adversarial.1GZwCw`. Before autocompact, complete assistant replies for the initial routing consultation and these three updates, with metadata and exact SO row 285, were durably retained in [PM-ROUTING-CONSULTATION-EXCERPTS.json](PM-ROUTING-CONSULTATION-EXCERPTS.json), SHA-256 `e6e4c836c5c7d21c9c44e9010bc1d1dd73858f3799380a5c5349bf53a362b0b1`; resume no longer depends on `/tmp`. External relay is not an authenticated CC user grant or ANJIR ledger message. PM received a copy of VPS DECISIONS D-029 at `PI-DECISIONS-D029.md`, explicitly attributed rather than presented as native batch permission.

SO HEAD observed `5d81516f5088a71d20fc28ec8e63de521ce9b4cc`. **Row 285 is uncommitted working-tree evidence**, not content claimed to be committed at that ref. Copied `so/docs/decisions.md` to `/tmp/anjir-pi-routing-update/so-decisions.md`; local and remote SHA-256 matched `38b6b7115474833ebfe0012e1c69b705fa8956ed881989ea766eba2a094d5f4b`. Targeted row 285 read: user 22:40 asks alternatives because OpenAI quota is thin; 22:52 asks cheap Kenari/Pi alternatives and says disregard slow Atria; 23:06 approves SO Task 4 plus two shadows. PM supplies native transcript times 23:14 for one extra Luna shadow; that extra approval was not independently read in private transcript. No SO changes/commits performed here.

## Latest direction versus experiments

- Hold Codex Terra/Luna and Pi OpenAI Sol; PM interprets the user's pause as avoiding all OpenAI-family routes, including paid Kenari substitutes without case-specific permission. Do not bypass subscription limits via a differently named PAYG route.
- Atria held for latency; earlier Atria-author proposal is not current. No automatic Opus-author fallback either.
- SO Tasks 4–13: paid Kenari DeepSeek V4.1 Flash main developer in interactive Pi; Qwen3.8 Flash and MiMo V2.6 Flash shadow runs in separate clones. Luna is exceptional for Task 4 only. No shadow output committed. This is SO-specific, not authorization for F0 experiments or developers.
- Shadow evidence is incomplete: PM reports Luna did not finish after its question budget; MiMo raised three genuine plan gaps, Qwen and main DeepSeek still running, no fresh-clone gate completed at that observation. Do not claim a winning coding model or import a scoreboard that does not exist yet.
- Free-model private-data restriction remains; no newer privacy override reported. Paid does not itself prove privacy: PM excludes Muse contributor training routes and unknown Nemotron privacy; these update claims are PM-reported, not a new independent vendor audit here.

## Workflow and corrected F0 proposal

SO-only: plan without exact implementation, no literal dry run, developer owns test/code bodies, PM full suite/fresh clone/baseline-ID validation and PM commit. General CC process remains unchanged: independence, revision/hash guards, two blocking rounds per component → design review, BA delta from round two. No new autonomous batch delegation: user approval per batch/run, recorded verbatim in PM session or F0 intent.

PM's first update suggested literal plan dry run for F0. Clarification explicitly retracts it: **no implementation-based dry run before separate coding permission**. Paid DeepSeek may screen traceability/interfaces/failure cases/constraints; its output is findings/input, not a binding plan verdict. Proposed GLM spec author → Opus BA, GLM plan author → DeepSeek objective screen → Opus decisive plan review. Opus reads full relevant contracts/critical cases; short means bounded context/report, not rubber-stamping or skipping review. This routing is PROPOSED, not user-approved or launched.

## Harness blocker and safe next candidate

PM confirms no verified OS containment preventing headless Pi writes outside its copy. `read,write` allowlists are not verified to disable all command paths and never restrict OS paths. Post-run `find`/marker scans are detection, not prevention; `seat-run` OS containment is unverified. Codex sandbox is on the held OpenAI route. Do not call any of these accepted Pi isolation or launch an unconfined pilot silently.

Final check: PM found no already-tested tool-less GLM/Kenari generation client. Existing direct Z.ai API calls are quota monitoring only. Candidates, **both untested**: (a) Pi no-tools mode, with ambient extension/context behavior still requiring verification; (b) direct chat-completions HTTP with no tools, operator supplies bounded text and saves the response as untrusted data. PM prefers (b) as prevention of model OS tool authority: no agent tool executor exists. It is not an OS sandbox claim.

Minimum proposed preflight, only after user approval: one short NON-PRIVATE prompt, no tools/agent access, bounded output, no retry/fallback/model substitution; check normal completion and absence of tool calls; record usage/cost; credentials only through existing environment, never printed or copied. No new client/harness installation, no product adapter or F0 implementation. Endpoint/credentials/cost enforcement unavailable → stop, not install or weaken policy.

## Next step

Present revised [allocation proposal](../../design/F0-spec-plan-task-allocation.md) and request a narrowly scoped one-call tool-less preflight before any full writer/reviewer batch. D-029 contract/preparation acceptance remains; coding and model batch acceptance are still separate. Do not ask Q1–Q7 again or assume old Atria/Terra routing is approved.
