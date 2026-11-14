# Current coordinator wrap / fresh-session bootstrap

2026-10-15 WIB. Read this before any new substantive preparation. Source coordinator session **`01a13516-0fa0-76b9-be7e-083f59e68aa0`**; wrap generation **1**. This packet is for a fresh native Pi `/new`, not another compaction. It does NOT assert a refresh already occurred. [Integrity manifest](RESUME-NOW-MANIFEST.json) must match before continuing; missing/mismatched wrap → reconcile, not execute from guesses.

## Current goal and authority

Prepare reviewed implementation spec/plan for ANJIR Pi while keeping CC product intact and costly Sol coordination short. D0 design and two independent paper reviews complete; contracts selected, implementation NOT started. User now explicitly requires low coordinator context, durable wrap before refresh, minimum HITL and simulation before starting Batch A.

- **D-029:** Q1 immutable occupancy/history/generation; Q2 provenance-aware independence; Q3 target-bound single-effect grant/unknown reconciliation; Q4 finite persisted retry/no replacement without policy; Q5 validated receipt/revisions/atomic state-events-intents/epoch; Q6 checkpoint/successor/recovery/wakeup; Q7 tested-host node:sqlite behind Persistence port. These recommendations are accepted; exact fields/schema still need reviewed spec. Q8 human auth, Q9 containment, Q10 evaluation deferred behind named production gates. **Do not ask these decisions again.**
- **D-030:** ONE Z.ai no-tools public marker validation authorized and **completed**. Native PM user approved and executed curl via `!` after classifier denied PM curl. Do not replay pilot, request its approval again, claim autonomous PM launch or bypass that denial.
- Spec/plan preparation/review permitted, but author/reviewer batch allocation/cost/native launch permission is NOT yet accepted. No F0 code/scaffold/dependency install, product worker/benchmark/sandbox/auth/server, Git/release/destructive effects, new controller installation or privacy override.
- OpenAI-family new workers and Atria held. Free upstreams may NOT receive private repo inputs. GLM means **Z.ai `zai/glm-5.3`**, not Kenari. PM owns model launch; Pi coordinates/collects only.

## Conclusions and current blockers

1. [Z.ai validation](evidence/d0/ZAI-TEXT-VALIDATION-RESULT.md) report hash `0dbc38c3f3a7a43279014ce05c1eb648768e4cd6ef3ab4e19398ec63ab757f3f`: exact marker, stop/no tool calls, 26 prompt+132 completion=158 tokens (121 reasoning included). JSON fields/hash verified. Does not show writing quality, OS containment, current quota or unattended launch.
2. Proposed Batch A: one Z.ai GLM spec author + independent Opus substantive BA, scripts for mechanical checks. Proposed Batch B after reviewed spec/hash lock: GLM plan author, optional DeepSeek objective screen, decisive Opus review. Plan without pasted implementation; later developer owns test/code bodies. DeepSeek screen is not a verdict. No literal implementation dry run, automatic fallback or unbounded patch loops; two blocking rounds same component → PM design review.
3. Batch A still needs bounded input/token-capacity/run/patch/report envelope, permitted PM launch mechanism addressing classifier denial, then scoped/native permission. Do not substitute provider, execute directly from Pi, disable policy or default to user-as-command-runner.
4. First testable spec obligations: receipt scope/uniqueness/canonical digest/limits, prepared/dispatching transitions, stop/dispatch linearization, source generation and every crash boundary. Preserve exact 49 SPEC+B-01 map.
5. [Context rule](CONTEXT-WRAP-REFRESH-POLICY.md): user corrected overly small 35% for Sol 272K versus 20% of Opus 1M. Current Sol defaults **50% warning (~136K) /60% wrap (~163K) /70% no new work (~190K)**; illustrative <50% is not a hard cap. Original ~56.3% snapshot is warning-stage under this profile. Finish current wrap/simulation first; relaxed thresholds do not authorize Batch A. PM's existing VPS pi-send is confirmed; native standing authorization now supersedes no-reset instruction. PM externally requires final source/no tools, ≥60s quiet, idle empty pane, exact single target/current manifest; command classifier may still block. **Successor must be openai/gpt-6.1-sol**: PM sets/verifies after `/new` before bootstrap; successor confirms. No completed live refresh is claimed yet. Follow staged control state, PM assistance not manual user typing. No controller installation/expansion or policy bypass.

## Completed evidence and preserved history

- [Formal design](design/D0-native-pi-foundation.md), [review bundle](design/D0-09-review-bundle.md), acceptance map in SPEC, [D0 disposition map](evidence/d0/D0-dispositions-and-test-map.md). Builder self-check is not independent.
- GLM `r-fc0c5a335bff`: aligned with fixes, 0 critical/important, M-1/M-2 applied. [Report](evidence/d0/CC-PM-D0-GLM-REPORT.md).
- Terra `r-f330e25231df`: aligned, no critical/important/minor. [Report](evidence/d0/CC-PM-D0-TERRA-REPORT.md). [PM gate](evidence/d0/CC-PM-D0-PM-GATE.md) received/hash-verified after ONE requested reminder; thin 2.3-minute review is not safety assurance. No gate/review pending.
- [History reconciliation](evidence/d0/AUTOCOMPACT-HISTORY-RECONCILIATION.md): checkpoint core saved before mid-write autocompact, handoff after. Stale Atria/Terra summary is superseded. Historical checkpoint/rev-2 Kenari-next-step was an assistant error, corrected; integrity hashes do not establish that proposal was right. Do not revive it.
- PM source replies and key original reports are durably under `docs/evidence/d0/`, not only `/tmp`. [Latest PM lifecycle reply](evidence/d0/PM-CONTEXT-WRAP-REFRESH-REPORT.md) retrieved/hash-verified from outbox. CC uses wrap/foreground refresh/background-job guard/handover; its seat binding does not magically exist for Pi.
- Offline context simulation: `node anjir-pi/scripts/simulate-context-wrap.mjs`, results [here](evidence/d0/CONTEXT-WRAP-SIMULATION.json). Synthetic policy assertions + real native SessionManager storage reset in temp files, no active-session refresh, inference, installed controller or enforced fencing.

## In-flight ledger and PM result collection

- `PI-ZAI-TEXT-VALIDATION-20261014-01`: COMPLETED, report retrieved/hash-verified; no polling/rerun needed.
- `PI-CONTEXT-WRAP-REFRESH-SIM-20261015-01`: COMPLETED, lifecycle reply retrieved/hash-verified; no model job launched.
- `PI-SELF-REFRESH-PREFLIGHT-20261015-01`: BLOCKED, report collected/hash verified; existing VPS script confirmed, native no-reset/command/idle gates. [Evidence](evidence/d0/SELF-REFRESH-CONTROLLER-PREFLIGHT.md).
- `PI-SELF-REFRESH-NATIVE-GATE-20261015-01`: COMPLETED, native standing authorization + Sol preservation instruction collected/hash-verified, source no-reset instruction superseded. [Report](evidence/d0/PM-SELF-REFRESH-NATIVE-REPORT.md).
- `PI-SELF-REFRESH-GO-20261015-01`: planned handover request; consult [dynamic control state](SELF-REFRESH-CONTROL-STATE.json) and exact-ID PM outbox for actual delivery/outcome. Armed/delivered is not completed refresh. PM must wait actual final source idle ≥60s and empty UI before `/new`, then check Sol model and distinct successor. File existence is never readiness. Do not duplicate lifecycle dispatch after successor starts.
- No pending Pi-requested author/reviewer/provider run known. PM's SO work is unrelated; never alter/cancel it.
- SSH alias **mini**, PM repo `/Users/user/VSCode/anjir`. Resolve current registered PM read-only and check binding/liveness before a future authorized relay; last observed `e7d54267-a07d-4a32-b5fc-22f3132ba870`, not a permanent target. Never spoof native user/registered Pi principal. Pi relay is external, not ANJIR ledger approval.
- Follow [outbox protocol](PM-OUTBOX-PROTOCOL.md): exact request-ID pointer under `.devrun/pi-outbox/`, poll missing/pending with bounded backoff/checkpoint-resume, terminal report/hash verification. No transcript-end-only collection or user courier. Refresh resumes polling existing IDs, not send step.

## Environment and integrity

Local cwd `/home/dev/VSCode/anjir`; master HEAD `ec86176cb54db7d63407fc8debc9cd5103340779`. Untracked roots: `AGENTS.md`, `anjir-pi/`, user-owned `docs/anjir-pi-analysis.md`. No new commit/push/reset/merge. Analysis SHA-256 **`008717d991cbaade148b4856cffbf1a92f4b6b382553b0ad43e6bc7ee3c11ac9`**, never modify it. Host observations Linux aarch64, Node24/Pi1.2.0, not cross-platform acceptance. Personal Superpowers v7 readiness already authorized; CC 6.4.2 pin unchanged.

Historical source pins: master ec86176, SO review 211febf, Rooms c2f66cb. Later SO observed HEAD 5d81516 with routing row285 uncommitted at observation; don't confuse historical snapshot with current upstream. No new pull/merge required. Native current source identity after `/new` must differ from source ID above; do not assume temporary simulation IDs are live.

## Fresh-session bootstrap and actual next action

Native action after verified idle/target/manifest and native PM permissions: **PM sends exactly one `/new` via its existing VPS script, then the bounded bootstrap**. It must wait for a separate GO matching the finalized manifest; consult dynamic control state and exact-ID outbox to distinguish prepared/armed/completed. Do not replay a delivered GO. Do not default to user typing because script capability was previously missed. First prompt:

> Baca AGENTS.md dan anjir-pi/docs/RESUME-NOW.md. Verifikasi manifest, pastikan model openai/gpt-6.1-sol dan ID sesi berbeda dari source. Ambil hasil PI-SELF-REFRESH-GO-20261015-01 dari outbox tanpa replay. Lanjutkan persiapan yang sudah diizinkan tanpa mengulang approval; jangan launch Batch A/F0.

Successor verifies manifest/analysis, acknowledges a genuinely new session and current context, then **continues already-authorized Batch A scope + allowed PM execution-mechanism preparation**, without asking “next?” or asking D0/pilot approval again. If a real new batch/installation/security/native permission decision is needed, present its concrete bounded scope then stop at that gate. If still in source session, do not start new substantive work; finalize wrap, poll the existing native-decision outbox and stage PM controller assistance only after real authority/idle conditions. Native PM standing authority supersedes 07:04 no-reset instruction, but actual idle/target/model/command-policy checks remain; no direct Pi TUI injection or new-controller installation. No false claim of automatic `/new` or seamless model-memory preservation.
