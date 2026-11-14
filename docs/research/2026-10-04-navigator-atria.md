# qf-studio/navigator: context engineering for Claude Code, and what transfers to anjir

Date: 2026-10-04
Source: qf-studio/navigator (MIT, v8.1.0, 274 stars), read via GitHub MCP + WebFetch — `README.md`, `.claude-plugin/plugin.json`, `.agent/.nav-config.json`, `.agent/philosophy/CONTEXT-EFFICIENCY.md`, `hooks/nav_dispatch.py`, `hooks/nav_hook_lib/*`, `hooks/ops/*`. No clone. anjir baseline read from `docs/process.md`, `anjirlib/cli/main.py`, memory.

Verdict up front: Navigator's **mechanisms** for context discipline are transferable and directly attack anjir's #1 cost lever. Its **claims** (92% savings, 20+ exchanges) are self-reported and unverifiable from the repo. Its autonomous-run features (Loop Mode, typed judge) do not fit anjir's seat/verdict model, and one of them is disqualified on the same data-policy ground as kenari.

## What Navigator is

A Claude Code plugin (TypeScript skills + Python hooks) built on one thesis: **context engineering is curation, not accumulation**. The stated failure mode is bulk-loading project docs upfront — README cites 150k tokens loaded, 8k used, session collapse at exchange 5–7. The fix is lazy loading: a ~2k-token index at session start, task docs at 3–5k, architecture at 5–10k only when touched.

The whole package is 31 skills + a hook runtime covering: session management with compression markers, a cross-session preference profile ("Theory of Mind"), collaboration-drift diagnosis, Loop Mode, a project Knowledge Graph, TRIZ divergent solving, cited web deep research, OpenTelemetry metrics, optional LSP code intelligence, and an optional typed prompt judge.

## Architecture: single dispatcher, fail-open

The hook wiring is the most directly stealable piece, independent of any feature.

`.claude-plugin/plugin.json` registers **13 event surfaces** — SessionStart, UserPromptSubmit, PreToolUse (matcher `Read`), PostToolUse (matcher `Edit|Write|MultiEdit|NotebookEdit`), Stop, PreCompact, PostCompact, SubagentStart, PostToolUseFailure, TaskCreated, TaskCompleted, ConfigChange, Setup. Every entry is the same command:

```sh
sh -c 'f="${CLAUDE_PLUGIN_ROOT:-…}/hooks/nav_dispatch.py"; if [ -f "$f" ]; then exec python3 "$f" <EventName>; fi'
```

One dispatcher, event name as argv[1], stdin read once. Timeouts: 5s for the hot paths (UserPromptSubmit, PreToolUse, Stop), 10s for SessionStart/PostToolUse, 30s for PreCompact.

`nav_dispatch.py` is deliberately a thin shim, and its docstring states the policy that matters:

> Fail-open: ANY failure — bad argv/stdin, missing runtime, escaping SystemExit, broken stdout pipe — exits 0 (BaseException catch-all: hooks are non-interactive). stdout flushes INSIDE the guard so a closed pipe cannot become exit 120 at interpreter shutdown.

Three details worth copying:
- **`BaseException` catch-all, not `Exception`.** Hooks are non-interactive; bricking the harness is the only unacceptable outcome.
- **stdout flushed inside the guard.** A dead pipe at interpreter shutdown produces exit 120, which Claude Code treats as a hook failure. They call this the "exit-120 guard" and fall back to `os._exit()` to bypass the shutdown flush.
- **Sentinel-wrapped stderr as the only deny channel.** Hook output that must reach the model goes through a `sentinels.wrap(name, body)` helper, and block text deliberately contains **no payload-derived substrings** — a stderr message echoing the trigger phrase can re-trigger the hook recursively (their recorded pitfall mem-034).

## Mechanisms in detail

### Read-budget guard (`hooks/ops/read_guard.py`, PreToolUse on `Read`)

This is the enforcement layer for the "don't bulk-read" rule, and the single highest-value transfer.

Scope: counts only reads inside `.agent/`. Anything outside, or on the allowlist (`DEVELOPMENT-README.md`, `.nav-config.json`, `.user-profile.json`, `knowledge/graph.json`, `research/`), does not count.

Thresholds: `warn_threshold = 3`, `escalate_threshold = 5`, `strict_block = true` by default. Warn is an stderr advisory; escalate with `strict_block` returns `{"exit_code": 2}` — a hard deny.

Two correctness details that anjir would hit too:

1. **Idempotent counting on `tool_use_id`.** A single Read can fire PreToolUse more than once (dual hook wiring, harness double-fire). Keying the counter on `tool_use_id` and keeping a seen-set capped at 64 makes one Read = one count. Their comment names the bug: "counting per dispatch made N reads reach 2N — the block escalated on the 3rd read instead of the 5th."
2. **Staleness window of 300s.** A counter is reset if `now - updated_at > 300`, guarding a missed Stop-event reset. Deliberately finer than the state layer's 2h TTL, and non-numeric timestamps are treated as *not* stale — "preserves prior count" — so a clock glitch does not silently zero the budget.

State is session-scoped; the Stop op overwrites the whole `reads` section on Stop.

### Compact markers (`hooks/ops/compact_marker.py`, PreCompact + PostCompact)

Before Claude Code compacts, PreCompact writes a snapshot to `.agent/.context-markers/` and a `.active` pointer, containing: header (date, trigger, session id), git state (branch, HEAD, status, recent commits — each `git` call with a 3s timeout, `None` on any failure), active tasks (scanning `.agent/tasks/*.md` for "in progress" markers, up to 5), and a heuristic transcript summary.

The compressor samples a window — `lines[:100] + lines[-100:]` when the transcript exceeds 200 lines — and from that window extracts file paths via a regex that requires real path characters before the dot (so "see the .py docs" is ignored, `hooks/token_monitor.py` is captured), up to 3 code blocks, up to 5 error lines, plus the true last 20 lines. Result truncated to an 8k char budget.

PostCompact reads `.active` and **appends** Claude Code's own compact summary to the same marker. Missing `.active` is a silent no-op — "PreCompact didn't fire — nothing to append to."

Posture: both branches wrap writes in bare `except Exception: pass` — "a marker-write failure never blocks compact."

### JIT memory injection (`hooks/ops/jit_memory.py`, PostToolUse)

Institutional knowledge delivered at the moment it is relevant, not held in always-present context. On any edit matching `^hooks/.+\.py$`, it injects a declarative block covering two recorded pitfalls (mem-034, mem-035) via the `additional_context` channel — which they verified actually reaches the model (mem-050), unlike plain stdout.

Three constraints they state explicitly:
- **Declarative-only, never imperative.** "Imperative tool-adjacent context is refused as injection" — verified across 2/2 spike runs. This is the anti-prompt-injection boundary.
- **Once per session**, via an `jit.injected[]` list in session state.
- **Ships OFF by default.** "Injecting features ship OFF."

### Knowledge graph, Loop Mode, judge, telemetry

- **Knowledge graph (v6.0)** unifies tasks, SOPs, system docs, and "experiential memory: patterns, pitfalls, decisions" with confidence decay 0.01 and a 90-day staleness threshold; auto-captures corrections and decisions. In the repo this is `.agent/knowledge/` plus a `graph_sync.py` PostToolUse op.
- **Loop Mode** runs until done: max 5 iterations, stagnation threshold 3, `exit_requires_explicit_signal: true`.
- **Typed prompt judge** (optional, off by default) sends prompts to an external TypeSafe API (`jev-latest`, 1500 ms timeout, min confidence 0.4) behind keyword detectors. Reported tier accuracy 38 → 53 on 60 labeled prompts. Off by default *because prompts leave the machine*.
- **Efficiency score (0–100)**: token savings 40 pts (85%+ = full), cache efficiency 30 pts, context usage 30 pts (<40% = full). Bands 90–100 excellent, 80–89 good, 70–79 fair, <70 needs improvement. Surfaced as `/nav:stats`, claimed OpenTelemetry-backed.

## anjir baseline

anjir's hook surface today is **SessionStart only** (`anjirlib/cli/main.py:675–688` — session id from stdin payload, handover checks, no profile fetch). Context discipline lives as **prose rules in CLAUDE.md**: never read a whole large file, locate first then `Read` with `offset`/`limit`, never loop sequential `rg`. There is no enforcement. `anjir context` measures percentage at boundaries; the pm refreshes at 20% via `wrap` + `handover` — a full session swap. `anjir metrics <slice>` records per-slice seat-run metrics.

What anjir already has that Navigator reinvents, and should keep: `docs/process.md` §2.2 review-round cap + PM design review (stronger than Loop Mode's stagnation counter, and compatible with "never stop a running job without user OK"), `docs/decisions.md` + `docs/roadmap.md` ledger (stronger than the experiential-memory free graph), codebase-memory-mcp for the code graph (equivalent to the LSP plugin).

## What transfers, ranked

### A. Read-budget guard — take it, warn-only

The prose rule "NEVER Read utuh" has no enforcement and is the first thing a fresh seat violates. Implement as a PreToolUse hook on `Read` under `anjir gate`, counting reads against a per-session budget, state keyed on session id (Navigator's `state.load` already drops session-scoped sections on mismatch, so multi-session pm/relay is safe).

Two deltas from Navigator's defaults:
- **Warn-only first.** Navigator's `strict_block` exit-2 would deny a pm seat mid-analysis. anjir seats are opinionated and reviewed; a stderr advisory at 3 reads and a loud one at 5 fits the culture better than a hard deny. Make `strict_block` opt-in per seat.
- **Scope to `docs/` and `.devrun/` transcripts**, not `.agent/`. That is where anjir's bulk-read risk lives (`docs/decisions.md` is 179 KB, `docs/process.md` 25 KB, `docs/roadmap.md` 46 KB).

Copy the two correctness details verbatim: `tool_use_id` idempotent counting (anjir's dual hook wiring will double-fire too) and the 300s staleness window with non-numeric-clock preservation.

### B. Compact-marker snapshot — take it, wire to progress.md

anjir's answer to context exhaustion is `wrap` + `handover` — correct but heavy, and it fires at 20% by a measured check, not at the actual compact boundary. A PreCompact hook that dumps `.devrun/<slice>/compact-marker.md` (git state + active task from `progress.md` + last-N transcript lines) means a post-compact session continues with the task record intact even when the handover was not pre-arranged.

PostCompact appends Claude Code's summary to the same file, so the marker is one file holding both the pre-compact state and the harness's own compression — a clean resume artifact for the next `standup`/`handover` read.

Keep the failure posture: a marker-write failure never blocks compact.

### C. JIT declarative memory injection — take it, keep it off by default

anjir's memory culture is incident-driven (mem-034-style recorded pitfalls are exactly its shape). A PostToolUse hook injecting a *declarative* pitfall block when a seat edits `anjirlib/core/protocol.py` or `tests/support.py` — the two files with the durable `env -u` workaround in §2.3 — would deliver the warning at the moment it matters instead of relying on the seat having read the rule.

Respect all three of Navigator's constraints, especially **declarative-only**. Given anjir's verdict/seat model, an injected imperative would be indistinguishable from a forged seat instruction. Ship OFF, enable per seat.

### D. Efficiency score + telemetry — take the metric, skip the stack

anjir measures context % at boundaries and seat-run metrics per slice, but has no longitudinal per-session efficiency signal. The 0–100 composite (savings 40 / cache 30 / usage 30) is computable from the transcript alone via a new `anjir score` — no OpenTelemetry export, no Grafana. It gives the pm a number to trend across the Pro quota window, which is the current binding constraint.

Caveat: Navigator's claimed figures (92% savings, 10.5x cache reuse) are self-reported with no published data in the repo. Treat them as targets to beat or miss, not as benchmarks.

### E. Single-dispatcher fail-open architecture — take it as the enabling layer

A–D all need hooks, and anjir's hook history (the `remember-on-stop.sh` incident: a Stop hook firing every turn, twice, before removal) shows why the harness-safety discipline is not optional. The pattern is: one dispatcher, event as argv, `BaseException` → exit 0, stdout flushed inside the guard, sentinel-wrapped stderr with no payload-derived substrings, 5s timeout on hot paths.

Per the standing rule, verify fire-frequency on a scratch harness before installing any of this — the same failure mode that cost two turns in September.

### Do not transfer

- **Typed prompt judge.** Sends prompts to an external API. Disqualified on the same ground as kenari `:free` (upstream host hidden, data policy unverifiable) — and it is off by default upstream for exactly this reason.
- **Loop Mode.** Autonomous run-until-done conflicts with the review-round cap and with "never stop a running job without user OK"; anjir's PM design review is the stricter, reviewed version of the same control.
- **Knowledge graph as such.** `docs/decisions.md` + `docs/roadmap.md` + CBM already cover tasks/decisions/code-graph with a deterministic ledger. A free-form decay-confidence graph would lose the audit trail that `docs/process.md` depends on.
- **LSP plugin.** CBM already resolves call chains and symbol references.

## Open questions

- Navigator's `.agent/knowledge/graph.json` is on the read-guard allowlist, implying the graph itself is cheap to read; repo read confirms `.agent/knowledge/` exists but its contents and query cost were not measured.
- The 13-event surface includes `TaskCreated`/`TaskCompleted`/`ConfigChange`/`SubagentStart`, whose handlers exist in `hooks/ops/` but whose payloads and return contracts were not read in this pass. If anjir adopts the dispatcher, read `hooks/nav_hook_lib/runtime.py` and `registry.py` first — those define the op contract.
- Whether Claude Code's `additional_context` channel on PostToolUse is still the reliable injection path in the version anjir runs is unverified; Navigator's mem-050 is their spike record, not a current spec.
