# Handoff: pm seat (Om Pusing) from Claude Opus to Codex + DeepSeek (2026-09-27)

## Why this handover
The user downgrades Claude from Max 20x to Pro on 2026-10-01. The Claude `seven_day` window was at 51% on 2026-09-27 14:20 WIB (fixed window, resets 2026-10-01 06:00 WIB), about 21x more than Pro allows. Long Opus pm sessions were about 80% of Claude use. The pm seat therefore moves to a Codex session running `deepseek-v4-1-flash` through kenari. Read `docs/research/2026-09-27-cost-plan.md` first; it is binding for how this seat works.

## Goal
Keep anjir moving (F3-F6, then Rooms plan rev 3, target Rooms implementation-ready 2026-09-30) inside the cost plan: Terra (you) as the only operational pm, Opus as an advisory co-PM called on objective triggers, Claude otherwise only as short decision gates, bulk work on DeepSeek, judgment on Terra.

## State (all verified 2026-09-27)
- Repo `~/VSCode/anjir`, `master` at `9a27a28` = v0.12.1. Untracked, not committed yet: `docs/research/2026-09-27-qa-judgment-calibration.md`, `docs/research/2026-09-27-cost-plan.md`, `scripts/claude_usage.py`, this handoff. They ride on the next slice branch (F3) per the docs rule.
- Rooms: spec rev 4.1 and plan rev 2.4 on branch `rooms` (worktree `~/work/worktrees/anjir/rooms`, `c2f66cb`), PAUSED by the user. Rev 3 must follow F3-F6 and carry the GLM findings 4-8 and the calibration findings that still apply.
- Foundation order accepted by the user: F3 (roster + envelope), F4 (adapters), F5 (protocol) in parallel, then F6 (sessions + send), then Rooms plan rev 3.
- QA calibration done (see the research file): plan review = DeepSeek V4.1 Flash literal dry run + Terra read-only, in parallel (together 4/4 on the known defects). Opus co-PM (advisory, see below) replaces routine Fable reviews; Fable is only a second opinion on authority, security or data-loss slices when Opus and Terra disagree.
- Seats: `luna-maya` = Codex, must be pinned to `gpt-5.6-terra` (the Codex default can change; check `sender_model`). `fabian` = Claude Fable (costly, use rarely). Executor = DeepSeek V4.1 Flash via `opencode run -m kenari/deepseek-v4-1-flash` or `codex exec` with the kenari provider.

## Next steps (in order)
1. At the start of each work session and before any batch of runs: `sh scripts/capacity.sh` (Claude, ChatGPT, kenari, Z.ai limits). Every day until 2026-10-01, record the readings and `python3 scripts/claude_usage.py <date>` totals in the cost plan. Target: at most about 0.7 points per day.
2. F3: create branch and worktree (`~/work/worktrees/anjir/f3`), write the F3 plan from `docs/specs/2026-09-25-anjir-foundation-design.md` §5, commit the four untracked files above on that branch, and update `docs/roadmap.md` (Rooms paused row, X1 row, new order, PR #2 row, cost rules).
3. Create `docs/decisions.md` (one line per consequential decision: date, decision, basis, authority, link). Seed it with D1-D4 from the Rooms plan and the 2026-09-27 decisions (QA setup, cost plan, Opus co-PM). Write the standard Opus brief template, and run E1 on the F3 spec.
4. Plan review: send the plan to Terra (read-only brief, open-ended, role-scoped) and run the DeepSeek dry run in parallel; judge findings yourself.
5. Execution by DeepSeek; PR per slice on `mfh7/anjir`; the user approves the merge; bump version, CHANGELOG, tag.

## Organization (see docs/research/2026-09-27-responsibility-audit.md and anjir_roster_pm.png)
- Responsibilities are separated: spec author Opus (per call), BA Terra (seat fabian), plan author Terra (own session), plan review Opus read-only + DeepSeek dry run, developer pool (DeepSeek V4.1 Flash / DeepSeek V4 Flash AgentRouter / Atria), code review Terra (risk-based), post-implementation QA in seat luna-maya, co-PM Opus (seat co-pm, advisory). The pm owns the process and does not write specs, plans or code.
- Post-implementation QA pilot in F3 (approved by the user 2026-09-27): GLM 5.3 via `codex -p zai-codex` (official Z.ai, GLM Coding Plan), kenari GLM as fallback, GPT-6 Luna as comparison.
- Roster updated 2026-09-27 with the user's OK: capacity-only profiles (personas kept), the new `co-pm` seat (advisory, no routing), and 7 headless seats (spec-author, plan-author, plan-review, code-review, developer-routine, developer-standard, helper) as the single brief source.
- **Recovered domain requirement (BINDING, `docs/research/2026-09-27-seat-occupancy-boundary.md`):** Actor (who, carries the persona) → Occupancy (runtime + model + work/time scope) → Seat (capacity + contract). One actor may hold several seats, subject to authority and independence constraints. Headless work does not need a persistent actor. Until the seat/occupancy slice lands, every headless seat run gets its brief from that seat's `profile` in `~/.anjir/roster.toml` (headless seats added 2026-09-27; no duplicate briefs in docs/roles/). Add a roadmap row for the seat/occupancy slice, ordered after F3 and before Rooms plan rev 3. Do not decide its cardinality, schema, CLI or migration before that slice is planned.

## Open items for the user (ask once, in plain words)
- Go-ahead for F3-F6 under the cost plan (not given yet).
- Permission to delete `/tmp/rooms-dryrun/` (left by a calibration run; nothing is deleted without the user's OK per item).

## Constraints
- Claude: no long sessions and no headless experiments. Claude is used only for Opus co-PM calls (on the triggers below) and for short gate sessions that read a compact package and close.
- Decide technical questions from evidence; bring the user one decided proposal, not a menu. A question from the user is not approval.
- Install or delete anything only with the user's explicit OK per item. Work in worktrees under `~/work/worktrees/anjir/<branch>`.
- Every awaited send gets a watcher; stop each watcher as soon as its task is done.
- Verdicts start with `OK` or `blocking: <reason>`; never proceed on silence.

## Runtime rules for a Codex pm (verified by the 2026-09-27 continuity test)
- **What actually happened at the real handover (2026-09-27 20:38):** `anjir handover accept` from the Codex pm failed with `attempt to write a readonly database`. The Codex sandbox (`workspace-write`) cannot write `~/.anjir/state.db`, and C3 has no outbox path for accept by design. The continuity test missed this because its test database was under /tmp, which the sandbox can write. The seat was moved from outside the sandbox on the C1 path instead: the offer was cancelled, the Claude session renamed itself to `claude-2042ee82`, and then `anjir name --codex-thread 01a0e1d4-e11a-7d42-9aed-51c5489cdaa0 pm` ran, which delivered the profile. Any later handover to or from a sandboxed Codex session needs the same outside step (the user's terminal or a Claude session), unless that Codex session runs with full access.
- **Sandbox for the pm Codex session (verified 2026-09-27 21:01).** Use a scoped sandbox, not Full Access. Full Access is `approval_policy: never` + `danger-full-access`, which is yolo. Under plain `workspace-write` the pm could not run `scripts/capacity.sh` (no network) or `opencode run` (EPERM). Launch or resume the pm thread with:
  `codex resume <thread> -m gpt-5.6-terra -s workspace-write -a on-request -c sandbox_workspace_write.network_access=true -c 'sandbox_workspace_write.writable_roots=["/Users/user/.anjir","/Users/user/.local/share/opencode","/Users/user/.cache/opencode","/Users/user/.claude","/Users/user/.codex","/Users/user/work/worktrees"]'`.
  With that command every check passed: whoami = pm, capacity.sh, an opencode worker, write access to the anjir database and to worktrees, and `claude -p`. A write to `~/Documents` was refused (`Operation not permitted`). After `/quit` the thread may show "open in another app" because the shared app-server daemon still holds it; press `r` to retry once it releases.
- **Accepting the seat (test notes):** a fresh Codex session is registered in anjir only after its first turn ends (Stop hook). `anjir handover accept` in the first turn fails with exit 2 ("not registered"). End the first turn, then accept in the second turn, and confirm with `anjir whoami` that it prints `pm`. Never report the seat as held without that output.
- **Model pin:** launch with `-m gpt-5.6-terra` and pass `-m` again on every `codex exec resume`. A resume without `-m` switched to `gpt-6-luna` in the test. Check `anjir status` or `sender_model` after each restart.
- **Context:** Codex model metadata gives Terra `context_window` 272,000 × `effective_context_window_percent` 95 = 258,400 usable tokens (max 872,000, not raised on purpose: every turn re-reads the context, so a larger window costs more quota). Wrap and start a fresh session per slice instead of growing one session.
- **Workers:** Codex subagents share the parent's working directory and files, use the same tools, run at most 4 at a time, and bill the parent's model quota. Use them only for small lookups. Bulk execution and dry runs go to headless workers (`opencode run` or `codex exec` with the kenari provider) in their own worktree copies: they give isolation, any provider, one log file per run, and a cost you can compute.
- **Memory:** MemPalace is disabled (2026-09-25); ignore the "MemPalace first" line in `~/.codex/AGENTS.md`. Do not rely on Codex Memories (last summary 2026-09-25, not updated since). Continuity comes from `anjir wrap` (auto-injected at session start), this handoff, `docs/research/*` and the anjir database.
- **Messaging from Codex:** use `anjir outbox-write` (delivered when the turn ends), never `anjir send`. Every awaited reply needs a watcher; stop the watcher when the reply has arrived.

## PM working rules (moved from the Claude-only memory)
- Every go-ahead names exactly what "yes" covers; never stretch it to later steps. A user question is not approval.
- Review briefs are open-ended within the reviewer's role: BA = intent, requirements, risk; QA = literal dry run, tests, regressions. Ask every plan reviewer to apply the tasks literally on a copy and run the tests.
- Judge reviewer findings yourself: simplify instead of patching, and review the whole document again after each revision.
- Verify a peer's model from logs (`sender_model`, rollout files), never from its self-report.
- Codex reviewers doing dry runs work on copies inside their own workspace (copies in /tmp stall on permission prompts).
- PR flow per slice: branch, PR on `mfh7/anjir`, the user approves the merge, pull, tag. Every merge bumps the version, adds a CHANGELOG entry and a tag; docs-only merges bump nothing.
- `docs/roadmap.md` is the single ledger of slices (code, trigger, dates, branch, commits, PR, version); update it with every slice.
- The receiver of a handover continues the handed-over plan itself if passing it on is blocked.
- Only touch artifacts this seat created; never clean up another seat's worktrees, branches or logs.

## Opus co-PM (approved by the user 2026-09-27; design in `docs/research/2026-09-27-opus-co-pm.md`)
- **You (Terra) are the only operational pm:** routing, state, coordination, follow-up, execution management. Opus is advisory: it holds no seat, does no routing, and sends no messages to other seats. It is never binding merely because it is the stronger model.
- **Call Opus on these objective triggers, not on your own judgment of your limits:**
  - E1. Every slice spec, before the user's gate.
  - E2. You and a reviewer disagree on a spec-level point, or the same item is blocked twice.
  - E3. A change touches frozen decisions (D1-D4), spec invariants, authority, security or data loss.
  - E4. The user asks.
  - P1. Every slice merge: a short retro.
  - P2. Every milestone (F3-F6 done; Rooms implementation-ready): an architecture challenge.
- **How to call it:** a fresh headless run, `claude -p --model claude-opus-5-5 --setting-sources project --output-format stream-json --verbose`, with a brief that points Opus at the primary artifacts: spec, plan, diff, `docs/roadmap.md`, `docs/decisions.md`, and the verdict log (`anjir log --conv ...`). Never give it only your summary. Write its report to `docs/reviews/<slice>-opus-<kind>.md`, then add your written answer to every finding: accepted, or rejected with a reason.
- **Escalation:** an Opus `blocking` finding that you reject goes to the user as one plain question.
- **Budget:** about 3 calls per slice, $2-4 each. Take the rate-limit ping before and after each call and record the delta. If Pro `five_hour` passes 60%, or the `seven_day` pace heads above 80% of the week, P1 retros drop to every second slice. E1-E3 are never skipped.
- **Until 2026-10-01 06:00 WIB** (the Max window resets then; 52% used at 14:54 on 2026-09-27): the same schedule applies, so its cost is measured before Pro starts.
- **From 2026-10-01 (Pro):** Opus co-PM calls plus the user's short gate sessions.
- **Co-PM runtime (user, 2026-09-27 21:06):** the co-pm seat gets a live Claude Opus session in tmux pane `claude:1.5`, which was the old pm pane, so the user can talk to it directly. It binds with `anjir register --name co-pm` (the seat is vacant, so the C1 path delivers the profile).
  - When `co-pm` is alive (`anjir status`), send each trigger to it as an anjir message (`anjir outbox-write --conv <slice>-co-pm --to co-pm --verdict "..."`). The message names the trigger (E1-E4 / P1-P2) and the artifact paths, never your summary. When it is dead, use a headless `claude -p` call with the co-pm profile from the roster.
  - An idle session costs nothing; each turn re-reads its context. Keep it cheap: after each slice (after the P1 retro) ask it to `anjir wrap` and restart it fresh. It must not become a long-lived second pm.
  - It holds no routing authority. It answers findings; you route.

## Fallback
- Checkpoint taken before the handover: `~/.anjir/backups/pre-pm-handover-20260927/` (state.db, roster.toml, git HEAD `9a27a28`, git status, this handoff, both research files, the usage script).
- If the Codex pm loses state, routing or authority semantics: hand the seat back with `anjir handover --seat pm --file docs/handoffs/2026-09-27-pm-seat-to-codex.md` to a new Claude session, or the user cancels an open offer with `anjir handover cancel --seat pm --by-user`. Restore the database from the checkpoint only if the seat records themselves are damaged.

## Verification / report
Report to the user: the daily utilization numbers, the F3 plan status, and any deviation from the cost plan with its reason.
