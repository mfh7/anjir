# Local subagent and background status — 2026-10-15

User requests local cheap subagents under Pi control rather than repeated PM overhead, and background waiting to keep the conversation responsive. This supersedes PM-as-mandatory-microtask-route once local capability/input/cost authority is actually established. No live PM job is transferred or replayed.

## Checked capability

- Installed Pi 1.2.0 README says core skips subagents; executable extensions can add them. Personal package declarations currently list Superpowers v7 only; personal extension directory inspected contains github-approval.ts and kenari.ts, not subagent. No callable subagent tool is exposed to this coordinator.
- Bundled `examples/extensions/subagent/README.md` documents isolated child Pi processes, explicit model/tool definitions, parallel mode, cancellation and usage/cost tracking. Missing explicit model inherits coordinator model: unacceptable as cheap default. The example awaits results and is not a demonstrated asynchronous job/status/notification system.
- Pi extension docs support session_start/session_shutdown resource ownership, registerTool, sendMessage, persisted entries and nested usage. SDK/CLI integration supports independently controlled sessions/RPC child processes. Possibility is documented, not installed runtime capability.
- Extensions run with host OS permissions and can access files/credentials/history. Source review plus explicit personal-extension activation/local-launch scope are prerequisites; read-only tool lists/worktree are not OS confinement. No new extension/config/model call was installed/launched here.

## Existing PM request and real background collector

`PI-ZAI-WRAPPER-CREATE-REVIEW-20261015-01` was delivered once, not resent. Foreground polling was interrupted by user; that does not cancel the PM task. Rechecks still reported pending, with PM pointer naming DeepSeek author and Opus reviewer. These are producer claims; no terminal source/tests/report verified yet.

At 00:58:03Z a task-specific detached **read-only pointer collector** was started under user-requested background-monitor authority, PID **857166**, root `/tmp/pi-zai-wrapper-watch-20261015-01/`. Uses fixed exact pointer via SSH, every 20 seconds for at most 900 seconds plus bounded final SSH-read overhead. No inference, relay, cancellation or outbox-content execution. PID existence verified at launch; `latest.json` at 00:58:03.940963Z independently showed pending. `watch.json` and `watch.log` preserve runtime state. This is an ephemeral operational process, not an installed Pi extension/service/controller.

The collector stops on a terminal pointer or deadline. A terminal pointer is NOT report/hash verification. No automatic Pi notification/wakeup is installed: it only records file status. Agent must check those files on continuation and retrieve/hash-verify terminal artifacts. After expiry, resume monitoring the same ID if still pending; do not resend or claim a permanent watcher. Interrupting a foreground turn is not a collector kill guarantee; verify PID/current output before starting another collector.

## Actual next actions

1. Continue exact-ID PM collection from the background output, no foreground wait loop. Preserve report/source/test hashes and review/self-review provenance when terminal.
2. Resolve permission to load/activate a reviewed local subagent extension and grant a bounded local cheap-task route. Prefer explicit cheap model, minimal self-contained context, no inheritance of Sol, no whole-history fork, isolated output directory and no retry/fallback. Async job/status/cancellation/completion notification needs its own verified implementation; the stock parallel example alone does not provide it.
3. No broad Batch A/F0, allow rule, private-input risk override, credential movement or unattended provider cost grant follows from this capability preference. Current wrapper creation/review is authorized; its allow rule/inference remains separate.
