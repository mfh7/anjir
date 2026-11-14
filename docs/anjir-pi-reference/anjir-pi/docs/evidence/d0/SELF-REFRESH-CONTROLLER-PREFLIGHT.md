# VPS Pi controller exists — staged refresh blocked, no GO

2026-10-15 WIB. User asked Pi to use PM's prepared `/new` script rather than require manual typing. The previous assertion that no VPS controller exists is superseded by this preflight; no controller installation is needed merely to discover it.

## Collected through exact-ID outbox

Request `PI-SELF-REFRESH-PREFLIGHT-20261015-01`, sent `2026-10-15T00:08:44.708636+00:00` to checked registered PM `e7d54267-a07d-4a32-b5fc-22f3132ba870`. Polling reached **blocked** on attempt 6; [pointer](PM-SELF-REFRESH-PREFLIGHT-OUTBOX.md), [complete report](PM-SELF-REFRESH-PREFLIGHT-REPORT.md). Report SHA-256 `fea17f32739af3b38ca3501825d7ef95cb4191c66addb1b1f1fb5f3222498016` matches downloaded bytes. No native user identity spoofed, `/new`, process kill, policy change or model/worker launch requested in precheck.

## What PM reports

- Existing controller: `~/.claude/scripts/pi-send --host vps --socket '~/.tmux/default' (--list | TEXT)`, runs via SSH as user, uses user's tmux server `/home/user/.tmux/default`, refuses unless exactly one pane has a Pi descendant.
- Target observed: pane `main:0.0`, pane PID1499 → sudo/dev → Pi PID656938. Single dev Pi and newest live cwd session file match source `01a13516-0fa0-76b9-be7e-083f59e68aa0`. **PID-to-session binding is inferred**, no open file descriptor proves it. Recheck before any permitted action; don't target a merely newest unrelated session.
- Native instruction still active in PM: user at **07:04 WIB said "saat ini tidak perlu kirim /new ke pi vps"**. Pi-side request does not override PM's native gate.
- PM needs native one-time OK for one `/new` + one bootstrap and user-managed command permission for the script. PM must not edit settings, disable classifier or assume broad wildcard permission. Let native user choose/approve the smallest command scope.
- Script types immediately; no idle/queue detector. A file created during an in-flight tool call is NOT actual quiescence. `/new` and bootstrap capability are available, but safe wait + verified successor orchestration are not yet implemented/tested. No installed automatic-refresh claim.

## Action taken without another user courier

Sent `PI-SELF-REFRESH-NATIVE-GATE-20261015-01`, UTC `00:10:45.946393`, same checked PM, to bring its native user ONE scoped question and publish the decision/report through that exact request's `pi-outbox/` pointer. It explicitly says **NO GO**, no `/new` even if native permission arrives until verified updated wrap/source target/quiescence. No controller expansion/install or unrelated SO action requested.

Prepared [control state](../../SELF-REFRESH-CONTROL-STATE.json) is `PREPARED_NOT_GO`, with false approval/quiescence/GO flags. Its existence must never trigger refresh. Pending native decision resumes through outbox polling, never duplicate delivery. Current wrap/manifest must be finalized after these corrections.

## Native decision subsequently collected — approved, still staged

[Native decision report](PM-SELF-REFRESH-NATIVE-REPORT.md), SHA-256 `d818bee19024a49397f68e504e231c30f40b2a80613e5ba8922aec30f24d1aba`, collected via [exact-ID outbox](PM-SELF-REFRESH-NATIVE-OUTBOX.md). PM reports native user at 07:10 WIB gave standing authorization for this VPS Pi session's `/new` requests plus their bounded bootstrap; this supersedes 07:04 no-reset instruction. Other text/model/settings/kills/Batch A/F0 are not generally covered. Native user separately instructed preserving `openai/gpt-6.1-sol`; PM will check statusline after `/new`, set `/model openai/gpt-6.1-sol` if necessary and verify before bootstrap. Local user explicitly repeats this model requirement in Pi as well.

PM requires source latest entry be final assistant (no pending tools), source file unchanged ≥60 seconds, target pane prompt idle/empty/no queued text/spinner, same single dev Pi PID656938, exact current manifest digest. After `/new`, verify distinct successor ID and Sol statusline. Failed/ambiguous checks → blocked, never fixed-delay/file-existence alone. Command classifier may still deny pi-send: report native command gate, no settings edits or bypass. No new native approval request merely for routine refresh under that standing scope.

## Actual next gate

Finalize/reverify wrap and stage explicit GO to PM, bounded by actual source-idle/target/manifest checks and model-preserving bootstrap. GO delivery is not completed refresh; successor/report must establish outcome. If actual idle cannot be established, report that capability gap; no fixed sleep/file-existence shortcut, forced input, classifier bypass or refresh-in-flight.

After safe refresh, verify new session ID and packet digest and continue already-authorized preparation without routine HITL. No Batch A/F0/model-change/Git approval follows from lifecycle permission. Local transcript/control documentation are evidence, not ANJIR authenticated human grants or enforced owner fencing.
