# Coordinator context, wrap–refresh–resume and minimum HITL

2026-10-15 WIB. User directly requests a standing low-context rule, complete durable wrap before refresh, Pi `/new` rather than relying on autocompact, minimum HITL, and simulation before beginning the next batch. This is operational preparation, NOT F0 product implementation or authority to install a new controller.

## 1. Context budget — model-sized token budget, not percentages copied between models

User corrected the initial 35% proposal: 35% of Sol 272K is only ~95K, whereas CC's 20% of Opus 1M is ~200K. Frequent wrap has its own token cost. The original <50% was illustrative, not the revised hard cap. Current Sol profile is Pi's operational choice under that correction:

- **50% warn (~136K)**: shorten the next batch/output and ensure incremental state is current; do not refresh merely because one small task finished.
- **60% wrap/refresh boundary (~163K)**: choose the next safe boundary before another long PM exchange/phase; finish bounded work, verify wrap and refresh at idle if an installed safe controller exists.
- **70% hard work guard (~190K)**: no new substantive research or launch; only bounded checkpoint/verification/recovery. About 82K of the window still remains, not permission to consume it routinely. Unknown percentage is not zero; measure, or conservatively wrap.
- Reserve ~27K between 60% and 70% for wrap. Prefer delta updates and ONE resume packet targeting ≤3–5K tokens plus deterministic manifest verification; no repeated full-history rewriting/consultations as part of every wrap. If measured wrap/tail budget is larger, start earlier. Other models get independent absolute-token/headroom budgets; do not reuse this profile blindly.
- Recheck before/after each PM round-trip, large read/tool result, new phase, and after resume. Budget the planned input/output/tail as well as last measured context; split batches before they would cross the wrap budget. Prefer reports/files plus concise selected output over loading whole transcripts/catalogs.
- Native metric: `ctx.getContextUsage()` when an installed supported runtime exposes it. It may return null immediately after compaction; never reuse pre-compaction percentage as current. Statusline is the interactive source; provider usage + confirmed context window is fallback, including cache-read/cache-write, not only uncached input. Raw usage plus later unmeasured tail is a lower bound, not exact live percentage.
- Current observed usage at entry `f709c14d`: 153,175 context tokens including assistant output/cache, active catalogue `openai/gpt-6.1-sol` 272K, approximately **56.3%** and later tail. Under the revised profile this snapshot is warning-stage, NOT automatically a violation. Finish the already-requested wrap/simulation before the next phase; do not invent Batch A permission from a relaxed threshold. `pi --list-models` was a catalogue read, no inference.

## 2. Minimum HITL — continue within actual permission

Continue authorized read-only research, checks, result retrieval/polling, document reconciliation and routine phase transitions without ending solely to ask “next?” or reapprove the same action. A normal completion, tool timeout or context boundary is not a new scope decision. Report concise progress while continuing.

Stop for an actual user decision/required native action: new model batch/cost/scope, unresolved design choice that changes intent, missing credentials/identity permission, denied host policy, destructive/security/release/Git effects, or unsupported lifecycle control. Explain exact blocker and minimum action; do not invent authority. “Minimum HITL” does not approve Batch A, F0, bypassing PM classifier, leaking private inputs to free providers, credential copying or new controller installation. Required native action is not report courier work.

## 3. Wrap before refresh

At a safe local idle boundary, persist one bounded resume packet containing:

1. Goal/current phase, scope/non-goals and exact current next action/owner.
2. Conclusions, selected decisions versus proposals/deferrals, source dates/refs/hashes and short evidence paths.
3. Permission ledger: user words/locators, scope/cost/run limits, completed approvals and still-missing native grants. Never broaden permission during refresh.
4. Work done/results/acceptance limits; failures/blockers and what was tried. Keep relevant original artifacts, not just prose summaries.
5. Every in-flight request/job: request/run ID, owner, delivery timestamp, exact outbox pointer, last observed state/hash, and **poll next, never resend**. Refreshing Pi must not cancel or restart a PM-owned remote job.
6. Remaining tasks, risks/deferred gates, environment/branch/user-file integrity and allowed commands. Latest records supersede stale compact summaries.
7. Old session ID, packet revision/digest and a minimal fresh-session bootstrap. Read back and hash the finalized packet before any `/new`; atomic publication where practical. Broken/partial/hash-mismatched wrap → no refresh into unknown state.

Do not refresh during local side-effect work, unfinished tool-result persistence or queued user input. Finish the bounded local operation first; track remote jobs separately. Do not abort jobs silently. Preserve the old transcript rather than deleting it or rewriting compaction records.

## 4. Refresh and verified successor

Use native Pi **`/new`**, not `/compact`, forced process kill, raw session-file mutation or CC `anjir refresh` against an unregistered Pi sender. No two Ctrl+D, unsafe PTY injection, identity spoofing or remote relay that targets an unverified pane.

A supported controller must verify active target session, local idle/queue state, checkpoint digest and successor session ID; then submit the bounded bootstrap to the successor. Fresh agent reads AGENTS + current resume packet/manifest, validates packet and user-owned analysis hash, restores permission/outbox ledger, measures fresh context, confirms it is actually a different session, and continues the recorded authorized next step. Never restore whole raw old transcript by default or leave both coordinators dispatching work. No claim of enforced generation fencing without a real controller.

**Updated capability:** [fresh preflight](evidence/d0/SELF-REFRESH-CONTROLLER-PREFLIGHT.md) confirms PM's existing `pi-send --host vps --socket '~/.tmux/default'` reaches user's server/pane containing this dev Pi; prior absence of dev's local TMUX mapping did not prove remote control absent. It types immediately; PM subsequently reports standing native authorization and performs external pre-send checks: final source assistant/no pending tools, ≥60s quiet history, exact single Pi target and idle/empty/no-queue pane. Native no-reset instruction is superseded; command classifier can still deny and must not be bypassed. Native/local user both require successor **`openai/gpt-6.1-sol`**; PM checks statusline, sets `/model openai/gpt-6.1-sol` if needed, rechecks before bootstrap, and successor confirms independently. Controller needs no installation; actual live refresh remains unproven until successor/report. Coordinate via explicit GO/current manifest, never marker existence alone. Do not make user type `/new` by default, promise unsupported automation, install/expand controller or disable policy/autocompaction.

## 5. Verified prior art versus simulation

[PM's exact reply](evidence/d0/PM-CONTEXT-WRAP-REFRESH-REPORT.md), report SHA-256 `9733c6c732e54137b905bfc1a11940e477667e683b3104ceaf12bb285af4f1b2`, retrieved through its [completed outbox](evidence/d0/PM-CONTEXT-WRAP-REFRESH-OUTBOX.md): CC Opus PM refreshes at 20%, gate refuses at 50%; active background jobs block foreground refresh; successor accepts handover. Tested Pi `/new` only on mini's local pane, not VPS. These are PM-attributed facts, not new independent CC source/host acceptance.

Run `node anjir-pi/scripts/simulate-context-wrap.mjs`. It creates only temporary synthetic session files, tests the written policy, atomic checkpoint/digest recovery, native `SessionManager.newSession()` on that isolated manager, preserved old transcript, small successor bootstrap, pending/late outbox observations, unbroadened permissions and synthetic stale-owner refusal. No provider/agent prompt, PM job, active-session `/new`, extension/controller/global config change or installed runtime enforcement. [Latest simulation output](evidence/d0/CONTEXT-WRAP-SIMULATION.json) is bounded evidence, NOT proof that a model remembers every fact or that automatic VPS refresh works.

## Current next step

Use [RESUME-NOW](RESUME-NOW.md) for the current in-progress wrap; revised profile simulation is 16/16 PASS, no active-session refresh tested. Finish the in-progress verified wrap at the revised safe boundary; use PM's confirmed VPS controller under its standing native authority, command-policy and actual-idle gates, plus successor Sol model check; no new installation or default manual user typing. Do not label 35%/50% as an absolute stop under the revised Sol profile. Do not begin Batch A while ignoring that blocker. After fresh resume, continue already-authorized Batch A scope/mechanism preparation without routine HITL; model batch launch itself still requires its own accepted scope/native PM gate.
