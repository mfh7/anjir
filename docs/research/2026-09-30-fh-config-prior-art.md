# Prior art for FH, configuration and personas (2026-09-30)

Read-only research requested by the user at 08:30 WIB in the FH discussion session. Three repositories were
shallow-cloned into the session scratchpad and read by three claude-fable-5-1 subagents; nothing was installed or
run. File paths below are relative to each repository at the cloned HEAD. Star counts come from the GitHub API at
research time. The persona findings for agency-agents were re-checked first-hand by the discussion session;
the other claims are subagent findings with the cited paths.

Correction (user 08:56 WIB): the pilot repository the user meant is `qf-studio/pilot`; `op7418/pilot-harness`
was researched from a wrong link. Its findings stay below as prior art; `qf-studio/pilot` is researched separately.

| Repository | What it is | Maturity | License |
|---|---|---|---|
| [op7418/pilot-harness](https://github.com/op7418/pilot-harness) | Electron client and plugins for DeepSeek Harness (its own agent loop, not a wrapper around Claude Code or Codex) | pre-release `0.1.0-rc.7`, 277 stars, last push 2026-09-10 | MIT |
| [humaedihume/kantor-agent](https://github.com/humaedihume/kantor-agent) | Claude Code plugin that renders the project's Claude sessions and subagents as a three.js 3D office, read-only from transcripts | v1.0.0, created 2026-09-29, 29 stars, 2 commits | MIT |
| [msitarzewski/agency-agents](https://github.com/msitarzewski/agency-agents) | Catalog of about 230 prompt-only agent personas in 18 divisions, plus scripts that convert and copy them into 17 coding tools | 155k stars, 30 contributors, last push 2026-09-29 | MIT |

## Configuration domain (input for R1-R4 in `docs/intent/fh-discussion.md`)

Adopt:

1. **One written precedence ladder** for non-secret values: CLI argument > user settings > composition > shell
   env > `.env` > schema defaults, with a separate, narrower ladder for credentials (pilot-harness
   `.agents/notes/implemented/architecture/2026-08-04-configuration-source-ownership.md`). agency-agents documents
   `--path` > env > default in one place (`scripts/install.sh:52-56`).
2. **User layer as a patch over shipped defaults**, so upgrades never touch user files (pilot-harness
   `packages/boot/app-boot/README.md` §Profiles). kantor-agent does the same more simply: defaults in the install
   directory, overrides in the project, the product never writes the user file (`README.md:136-162`,
   `skills/kantor-agent/SKILL.md:397-398`).
3. **Project files and `.env` may not set bootstrap or security variables** (pilot-harness, same decision note).
   In anjir this class includes `ANJIR_DB`, hook paths and delivery commands.
4. **"Fail loud at rest, last-good in motion"**: an invalid stored file fails boot; a bad live edit warns and keeps
   the last good value (pilot-harness `2026-07-28-user-settings-seam.md`). Settings writes use a lock file and
   comment-preserving leaf edits (`2026-07-30-settings-write-path-integrity.md`).
5. **Effective-config dump with provenance**: `dsh --dump-config` labels every entry with its source file and patch
   layer (pilot-harness `renderConfigDump`). Candidate for the configuration part of `anjir doctor`.
6. **One machine-readable source of truth guarded by CI**: agency-agents fails CI when script arrays drift from
   `tools.json`/`divisions.json` (`scripts/check-tools.sh:3-14`).

Avoid:

- Silently ignoring invalid configuration, with no schema version and no migration (kantor-agent
  `lib/node/config.mjs:15-23`).
- Deferring schema migration as "pre-release" (pilot-harness `docs/subsystems/persistence.md:55`); R2 needs
  migration from the first public release.
- Updating by blind copy, which loses user customization (agency-agents `scripts/install.sh:285-307`); no install
  receipt and no uninstall. An install manifest (what, where, version, hash) lets update and `gc` tell product
  files from user files.
- Whole-config replacement patches that force restating fields (pilot-harness `app-boot/README.md` limitations).

## FH (`doctor`, `backup`/`restore`, `gc`)

None of the three has backup, restore or gc; pilot-harness states that pruning stored sessions is out-of-band
maintenance (`packages/session/session-persistence/README.md:83`). Patterns worth adopting:

- **Liveness by identity handshake**, not PID alone: the process must be alive and answer a ping with the app and
  project identity (kantor-agent `bin/kantor.sh:506-531`).
- **Separate environment checks from process state** (`kantor.sh detect` vs `kantor.sh status`,
  `kantor.sh:648-697`).
- **Ownership proof before replace or delete**: a marker inside the artifact, not the path name (agency-agents
  `scripts/install.sh:1028-1036`, `:1454-1462`). Supports invariant I1 and the open question on
  `.git/hooks/pre-commit`.
- **Backup before editing a user-owned file**, with a test that the rewrite is idempotent (agency-agents
  `install.sh:1187-1193`, `scripts/check-hermes-config-rewrite.py`).
- **Self-versioned derived caches** rebuilt on version or fingerprint mismatch (kantor-agent
  `lib/node/transcripts.mjs:111-113`): `gc` of the derived/cache class can be "delete derived, keep the ledger".
- **Report broken items with a reason** instead of hiding them (pilot-harness
  `packages/preset/agent-presets/README.md`).

## Personas and Seat/Occupancy (input for the Seat/Occupancy spec)

agency-agents persona format, checked first-hand (303 Markdown files with frontmatter):

- Frontmatter: `name`, `description`, `color`, `emoji`, `vibe` in about 280-293 files; `tools` in 17; `models` and
  `permissions` in one each.
- Body sections (e.g. `engineering/engineering-backend-architect.md`): Identity & Memory, Core Mission, Critical
  Rules, Deliverables, Communication Style, Learning & Memory, Success Metrics, Advanced Capabilities.
- Missing: model/harness binding, cost limits, measurement. "Success Metrics" are prose targets that nothing
  measures. No seats, occupancy or routing; "orchestration" is a human pasting prompts
  (`strategy/coordination/agent-activation-prompts.md`), and handoff templates are prose
  (`strategy/coordination/handoff-templates.md`).

| Aspect | agency-agents | anjir today |
|---|---|---|
| Behavior profile (identity, rules, style) | strong, about 230 examples | thin (brief in `roster.toml`) |
| Model/harness/tier binding | almost none | yes (headless seat profiles) |
| Performance measurement | none | planned (PX3 seat-run metrics) |
| Seats, occupancy, routing | none | yes |

Direction for the Seat/Occupancy spec (user agreed 08:39 WIB to record it as input, not as a decision):

- Adopt the persona **format and content**: one Markdown file per persona, validated frontmatter, structured body.
  Operational binding (model, harness, cost) stays in anjir configuration. This matches "persona on actor, contract
  on seat" and the approved ownership split: shipped personas are product defaults, user-authored personas are
  user/installation configuration.
- Related patterns: pilot-harness presets with `trust: system|user` roots and a session header that records the
  starting preset while switches are events (`packages/preset/agent-presets/README.md`, `docs/subsystems/persistence.md`);
  kantor-agent derives desk occupancy by replaying events rather than mutating a seat row (`lib/node/office.mjs:1-13`).

## Virtual office (Lobby)

Only kantor-agent is relevant: zero-dependency local HTTP server, one JSON state endpoint polled every 3 s
(state shape in `lib/node/office.mjs:261-280`), vendored three.js, MIT frontend (`public/assets/kantor.js`).
Privacy posture worth keeping: never reads `tool_result`, redacts secrets, CSP and Host allowlist, loopback by
default (`README.md:194-210`). Rendering quality was not verified (not run).

## qf-studio/pilot (researched after the link correction, 08:56 WIB)

[qf-studio/pilot](https://github.com/qf-studio/pilot): single-agent ticket-to-PR daemon in Go (polls issue trackers
and chat, runs Claude Code or other backends, opens PRs). 691 stars, created 2026-01-26, release v2.276.7 on
2026-09-29. License BSL 1.1 (Apache-2.0 after four years; no use competing with "Pilot Cloud"), so code is not
copied into anjir, only ideas. Paths are relative to the cloned HEAD (subagent findings).

- **No AI personas:** "persona" is one free-text chat prompt string (`internal/config/config.go:108`); "teams" are
  human members with roles (`internal/teams/types.go:10-45`). It gives no direct evidence on roster storage at
  scale. The only per-entity records it manages (teams) live in SQLite with CLI CRUD and an audit log per mutation
  (`internal/teams/store.go:28-92`, `internal/teams/service.go`), not in the YAML config.
- **Configuration:** one `~/.pilot/config.yaml` with `version: "1.0"` that is never validated or migrated;
  defaults then file overlay; unknown keys silently dropped, which its own comments record as a repeated problem
  (`config.go:836-841`); whole-struct `Save()` loses comments and order (`config.go:1008-1044`). Adopt: `${VAR}`
  references that fail fast when empty (`config.go:775-790`), 0600 file mode, `config validate|show|path`
  (`cmd/pilot/config_cmd.go`). Avoid: unversioned schema, silent unknown keys, whole-file rewrite of a
  human-edited file.
- **DB migration:** `CREATE IF NOT EXISTS` plus `ALTER TABLE ADD COLUMN` with "duplicate column" errors swallowed;
  no `PRAGMA user_version`. Avoid; use ordered, versioned migrations.
- **`pilot doctor`:** sections for dependencies, configuration, feature readiness, silently disabled subsystems and
  running-vs-installed binary version, a fix hint per check, non-zero exit on errors (`cmd/pilot/doctor.go:12-157`,
  `internal/health/`). Good template for `anjir doctor`.
- **GC:** retention pruning of execution logs and metrics by a scheduler (`internal/memory/store.go:5345-5372`); no
  backup, restore or VACUUM command.
- **Harness adapters:** minimal `Backend` interface (`internal/executor/backend.go:13-24`); liveness by heartbeat
  plus process-group activity probe so silent long tool calls are not killed
  (`internal/executor/heartbeat_monitor.go:5-23`, Linux only); writes its own hooks into the project
  `.claude/settings.json` by merging and restoring afterwards (`internal/executor/hooks.go:108-344`), which is the
  kind of external-state mutation invariant I1 restricts; `--resume` "session not found" classification
  (`backend_claudecode.go:256-260`) is relevant to seat handover.
- **Agent-maintenance UI:** nothing relevant (desktop app is read-only).

## Pilot monitoring (qf-studio/pilot TUI, researched 09:08 WIB)

Subagent findings, paths relative to the Pilot clone.

- **Layout:** three stat cards (tokens, cost, queue; each with a daily sparkline) over five panels: queue, autopilot
  (PR stage ladder), history (stage strip from `execution_events`), logs, git graph
  (`internal/dashboard/panels.go:13-59`, `docs/content/features/dashboard.mdx`). `hjkl` focus, `enter` zoom.
- **Refresh:** executor callbacks push updates (`cmd/pilot/main.go:2880-2910`) plus a 1 s tick; every fifth tick
  re-reads SQLite (`tui.go:1218-1226`). Web/desktop read the same data over REST, WebSocket and Prometheus
  (`internal/gateway/server.go:242-249`).
- **Cost:** estimated from a per-model price table (`memory.EstimateCost`), 30-day window, cost per delivered issue
  (`tui.go:1974-2035`). Alerts go through a separate engine (Slack/Telegram/webhook/email, budget and dead-man
  rules, `internal/alerts/`).

anjir today: `scripts/quota` (quota % per lane, stdlib ANSI), one-shot `anjir status`/`log`/`standup`/`doctor`.
The ledger already holds sessions, liveness, messages with hop/deadline/late/verdict fields and about 2,765 events;
it holds no tokens, cost or run durations.

Fit for anjir: many independent harness processes write one SQLite ledger, so refresh is a periodic DB re-read,
not push. Keep stdlib/ANSI, no bubbletea port. Git graph, PR ladder and hot upgrade are executor features with
no anjir counterpart. A USD estimator fits API-billed lanes only (user correction 09:18 WIB; see R7); subscription
lanes show quota. View ranking: see "Open questions" in `docs/intent/fh-discussion.md`.
