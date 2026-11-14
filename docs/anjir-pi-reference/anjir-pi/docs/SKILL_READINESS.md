# Superpowers / skill workflow readiness

Updated: 2026-10-13 · Status: **PREP-02 development-tooling gate satisfied: user authorized personal Pi Superpowers v7.0.0 installation and reported `/reload` completed; exact pin/package verified.** Earlier isolated pilot evidence remains scoped; actual ANJIR worker delivery/acceptance is future work.

Source: user asked whether Superpowers brainstorming/spec/plan/execution skills are needed before starting. CC already specifies skill usage and ANJIR exceptions in `docs/process.md` §2.12–§2.14. This file owns the readiness checklist, not a replacement for those rules or ANJIR authority contracts.

## Findings

- Before the authorized installation, no Superpowers installation was found in inspected local Pi/Agent Skills/Claude/Codex paths; that was not an exhaustive search. Current personal Pi installation is recorded below.
- Pi supports native Agent Skills and explicit `/skill:name`; automatic discovery does not prove the model actually loaded a skill.
- Current upstream README explicitly supports Pi package install, native skills and a small bootstrap extension at session start/after compaction. Subagent/task-list companions are optional, not built-in guarantees.
- User directed a **direct v7 pilot**; candidate is the immutable upstream tag `v7.0.0`, resolved to commit `bb92a77741419a4ab5f06e711a283343f1ada0c3`. Do not substitute mutable `main`.
- Pi 1.2.0 loaded v7's package root directly in an isolated RPC startup: `get_commands` returned `using-superpowers`, `systematic-debugging`, and `brainstorming` through the package manifest. A second probe with explicit extension/skill paths also succeeded. Both were temporary command-line loads; neither installed the package nor edited personal/project settings.
- Two isolated Pi CLI `--print` turns then used Kenari's free model **`qwen3-8-omni-flash:free`** (catalog owner/provider: Qwen; gateway: Kenari). Kenari model metadata reports `free: true` and `tool_call: true`; Pi-reported cost for both turns was **0**. Temporary provider configuration lives only under `/tmp/anjir-pi-kenari-agent/`; no personal/project Pi settings were edited.
- The first turn actually called Pi's `read` tool on v7 `skills/systematic-debugging/SKILL.md`, named the correct skill and Phase 1, proposed no fix without evidence, and listed missing evidence. This verifies a skill can be discovered, explicitly loaded, and used by this isolated Pi 1.2.0 runtime with the v7 extension.
- The second headless CLI turn used a temporary ANJIR overlay: no direct user questions; missing evidence is returned as `blocked: <reason>` to the PM. The model did so and listed missing evidence without asking the user or making changes. This is a single smoke test, not a reliability guarantee or actual `anjir seat-run` proof.
- Initial manual RPC `compact` attempts correctly refused a tiny session (`Nothing to compact`) and then hit the summary output cap when a temporary `reserveTokens` value was too small. With temporary-only settings (`keepRecentTokens: 1`, `reserveTokens: 4096`) in `/tmp/anjir-pi-kenari-agent/settings.json`, manual compaction succeeded (`tokensBefore: 3498`; Kenari-reported compaction cost 0). A post-compaction turn re-read `systematic-debugging/SKILL.md` and returned the ANJIR-style blocker without asking the user. The isolated session under `/tmp/anjir-pi-kenari-sessions/` contains a compaction entry followed by the skill read. This exercises Pi's `session_compact` lifecycle on the v7 extension; settings are test-only, not a production recommendation.
- A fresh RPC `new_session` returned success. A marker probe on that new session returned the exact extension bootstrap marker `superpowers:using-superpowers bootstrap for pi`, proving the bootstrap was present after reset. No persistent package install/configuration was made.
- CC process pins **6.4.2 skill text**, regardless of loaded plugin version, records per-slice provenance and copies relevant skill text into scoped brief facts. The v7 pilot does not silently change that CC pin or select v7 as the ANJIR production skill version.

## v7 pilot overlay findings

- v7 brainstorming defaults to user-led discovery and has a hard approval gate for a full design before project work. ANJIR's already approved intent and D0 preparation are not reopened: use the skill to clarify only genuinely unresolved product choices, and do not re-ask resolved questions or create a second approval checkpoint.
- v7 SDD says to continue without routine check-ins and to make/record rulings; this aligns with **D-025 minimal HITL from Day 0** for routine, reversible ambiguity. ANJIR's explicit user gates, independence, worker no-Git-write rule, PM commit ownership, bounded exception handling, and approved-scope boundary remain controlling.
- v7 recommends optional `pi-subagents`; it is not Pi core and is not part of this pilot. No second orchestrator or companion package is installed.
- v7's Pi package declares only its extension and skills; package metadata has no runtime dependencies. The extension registers skills and injects `using-superpowers` text at session start/compaction; source inspection plus runtime probes found no tool execution or external request in this extension path.
- The brainstorming visual companion is optional but its default logo URL sends the Superpowers version to Prime Radiant. ANJIR should disable it (`SUPERPOWERS_DISABLE_TELEMETRY=true`) or avoid that companion unless separately approved. README says the request carries no project, prompt, or coding-agent details.
- The live model-side invocation used the user-authorized Kenari free model and reported zero cost. A headless Pi CLI smoke test with the ANJIR overlay was also run; it is not the future ANJIR worker adapter. No paid-provider request was made.

## Authorized development pin and scope

- User authorized personal Pi installation of **Superpowers v7.0.0**, immutable source commit `bb92a77741419a4ab5f06e711a283343f1ada0c3` (tag `v7.0.0`). Package root and runtime were tested against Pi 1.2.0. Do not point to mutable `main` or auto-update during a workflow.
- Pin evidence: `package.json` SHA-256 `cac93fa9fd478b35465e56b9df4fbf91909f78c8810070f23c202c7cb5474656`; `.pi/extensions/superpowers.ts` SHA-256 `39c27000c047f8a1399a76e032e4cd239d7bdb0be168a121f46a2ac719deaae0`; `using-superpowers/SKILL.md` `82c5c8866ad7f5dd4440ce66bd7806ba48a2f13771beae5cf112e53f08fe36ba`; `brainstorming/SKILL.md` `6ee10d1481b8a2580d5336ff66c5c08acc9d4b251b13bbc3bfd31be99c261d43`; `writing-plans/SKILL.md` `a6c67c1900064347c2a329990dd3c555657c51c3ec53b259a08aa01a2c26139a`.
- v7 is authorized personal Pi development tooling, not a mandatory public runtime dependency for ANJIR users or proof of actual ANJIR worker integration. Preserve the independent CC 6.4.2 text pin. Future worker skill delivery must use permitted scoped resources and preserve license notices; it is not authorized to depend blindly on an external personal path.
- Earlier reproducible pilot loading used Pi's temporary `-e` package option. Subsequently user explicitly authorized `pi install git:github.com/obra/superpowers@v7.0.0`; first attempt failed with `spawn npm ENOENT` and rolled back. Retry `PATH="/opt/node/bin:$PATH" pi install git:github.com/obra/superpowers@v7.0.0` succeeded without persistent PATH edits. User reported `/reload` completed. Fresh `pi list`, installed HEAD/tag and package hash verify the personal package at `/home/dev/.pi/agent/git/github.com/obra/superpowers`. No companion orchestrator, CC pin upgrade, public-runtime dependency or new installation scope is implied.
- The package is MIT (`LICENSE` SHA-256 `a37e0e9697144819e1d965176ac4ae5bc3fa02d11e7812036bbcadf6dafe2400`). Preserve notices if text is copied. This is not a legal review.

Sources read:

- Local installed Pi `docs/skills.md` and prior `docs/packages.md`.
- `docs/process.md` §2.12–§2.14; `docs/decisions.md` Superpowers/PS records.
- https://raw.githubusercontent.com/obra/superpowers/main/README.md
- https://raw.githubusercontent.com/obra/superpowers/main/package.json
- https://raw.githubusercontent.com/obra/superpowers/main/.pi/extensions/superpowers.ts
- Pinned pilot checkout `v7.0.0` at `bb92a77741419a4ab5f06e711a283343f1ada0c3`: `using-superpowers`, `brainstorming`, `writing-plans`, TDD, systematic debugging, verification, SDD, worktrees, finishing, and code-review skill files; `using-superpowers/references/pi-tools.md`; TDD's `writing-good-tests.md`; debugging's `root-cause-tracing.md`.
- Pi 1.2.0 RPC `get_commands`: package-root `--extension /tmp/anjir-pi-superpowers-v7` exposed the declared v7 skills; explicit extension/skill discovery also succeeded.
- Isolated model probe transcript: `/tmp/anjir-pi-v7-model-probe.json` (model `kenari-test/qwen3-8-omni-flash:free`, tool read of `systematic-debugging/SKILL.md`, reported cost 0).
- Headless ANJIR-overlay probe transcript: `/tmp/anjir-pi-v7-overlay-probe.json` (same free model, `blocked:` response/no user question, reported cost 0).
- Compact/reset probe: initial tiny-history compaction refused; with isolated token settings RPC compaction succeeded (`tokensBefore=3498`, cost 0); the next turn re-read `systematic-debugging/SKILL.md`. A subsequent fresh RPC `new_session` marker probe returned `superpowers:using-superpowers bootstrap for pi` verbatim (cost 0).

## Preparation gate (PREP-02)

Complete before formal spec/plan authoring and F0 coding. Read-only capability/source investigation may continue without installing skills.

1. Compare relevant upstream pinned versions/commits and select an approved candidate: verified native Pi package, or explicitly loaded pinned skill files where supported. Do not silently replace CC 6.4.2 with `main` 7.0.0.
2. Read selected skill files and all relevant supporting references completely. Inventory `using-superpowers`, `brainstorming`, `writing-plans`, implementation/TDD, debugging, review and verification instructions as applicable.
3. Define an explicit ANJIR process overlay: minimize routine human-in-the-loop from Day 0. Within approved scope, PM resolves ordinary ambiguity with the smallest reversible, evidence-based ruling, records it, and continues. Stop only for explicit user stop/approval gates, irreversible/destructive or security-sensitive action, side effects outside approved scope, genuine blockers, or when every safe path is a guess. PM owns user brainstorming/gates/dispatch; headless seats report unknown/blocker to PM rather than questioning user; workers do not auto-commit/release; task execution uses designated ANJIR worker method, not an unapproved second orchestration loop. Preserve identity, independence, explicit scoped approvals, and release controls.
4. Reconcile default subagent, task-list, git-worktree, committing/branch finishing and approval behavior with ANJIR. Do not install companion orchestrators or weaken identity/independence policy by default.
5. Record version/commit/hash and scope. Choose project-local/temporary evaluation first. Global installation/settings changes and external package trust require explicit authorization.
6. Smoke-test discovery and actual skill loading in PM and isolated headless worker; verify reset/compaction bootstrap and absence of duplicate policy/recursion. Use explicit loading for required skills rather than relying only on auto-routing. Skill reads must stay inside permitted worker resources.
7. Update the execution packet to reference approved skill paths and overlay, with evidence. No plugin installed = no plugin PASS; source compatibility does not equal execution proof.

Historical pilot source: `/tmp/anjir-pi-superpowers-v7`, tag `v7.0.0`, commit `bb92a77741419a4ab5f06e711a283343f1ada0c3`. RPC discovery and isolated turns verified skill discovery/invocation, fresh-session bootstrap, post-compaction reload and headless overlay behavior. Subsequent authorized personal installation and reported reload resolve version/installation scope for present Pi development. Relevant installed skills are explicitly read as applicable; the ANJIR overlay above remains controlling. PREP-02 is complete for D0 authoring readiness only; actual product worker skill integration, copied brief resources and acceptance remain later scoped tests. No new provider/bootstrap probe or live reset was run to reconcile this status.

## Development tooling versus public product dependency

Using Superpowers to build ANJIR Pi does not automatically make it a mandatory installed dependency for all ANJIR users. Public worker skill delivery, packaging/license obligations and optional external skill integration need a separate decision. ANJIR's identity/workflow/approval rules remain enforceable code, not contingent on skill compliance.

## Existing document status

Preparation docs record the conversation and proposed contracts; they were not authored under a verified loaded Superpowers installation, so do not claim that provenance. After readiness, use relevant skill discipline to review/refine them, produce the D0 design and bounded implementation spec/plan. Preserve already approved product intent; do not restart brainstorming or ask duplicate resolved questions merely because the skill was installed.
