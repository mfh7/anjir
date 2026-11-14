# Configuration storage evaluation (2026-09-30)

Status: **approved by the user 2026-09-30 10:08 WIB** (three decisions: this proposal, the AD2 amendment, the
AD8 amendment; see `docs/intent/fh-discussion.md`). Author: FH discussion session (claude-opus-5-5). Architecture review: claude-fable-5-1, `blocking`
on rev 1 (12 findings), `OK` on rev 2; its six minors are applied in this rev 2.1.

Requirements: R1-R10 and I1 in `docs/intent/fh-discussion.md`. Prior art:
`docs/research/2026-09-30-fh-config-prior-art.md`.

## Options

- A. File-backed: product defaults shipped as files; user/installation layer as files (one file per agent/persona,
  TOML/Markdown), written by the Config API with lock + atomic rename.
- B. SQLite inside `state.db` (new config tables beside the ledger).
- C. Separate SQLite config DB (`config.db`), location per R8.
- D. Portable textual representation (export/import format), independent of A/B/C.

## Scoring

| Criterion | A files | B in state.db | C config.db |
|---|---|---|---|
| R2.1 versioned schema | schema field + validator | `user_version` + migrations | same as B |
| R2.4 install/update migration | rewrite user text files (comment/order loss risk; pilot Save() lesson) | transactional SQL | transactional SQL |
| R2.5 export/import | native | needs exporter (D) | needs exporter (D) |
| R2.6 layer separation | directories | config mixed with ledger | separate file |
| R2.7 customization kept on upgrade | yes if defaults never copied into user files | yes if only overrides stored | same as B |
| R4 separate recovery goals | yes | weak: table-scoped export possible, but one file, one snapshot | yes |
| R5 UI writes, concurrent CLI/UI/agents | lock + atomic rename per file; no multi-entity transaction | transactions, WAL | transactions, WAL |
| R5 "who can help" relations | references by id, no integrity | foreign keys | foreign keys |
| R6 hundreds, search/filter | shipped defaults parsed in memory (all options); A also parses every user file, no index | user rows indexed; shipped defaults parsed in memory | same as B |
| R8 configurable location | yes | tied to state.db location | own location |
| R9 does not preclude memory | yes | couples | yes |
| Review through PR/diff | native | via export | via export |
| Hook read cost (short processes read config each call) | parse many files | one query | one query |

B is rejected on R2.6 (config mixed with the ledger) and R9 coupling; R4 is weak, not impossible.

## Proposal (one)

Per layer, because each layer has a different owner (approved classification):

1. **Product defaults** (product/release): shipped read-only files inside the installed package (personas as
   Markdown with frontmatter, price table), carrying the schema version. About 230 small frontmatter files parse in
   milliseconds (to be measured once); if not, ship one bundled file per release. Never copied into the
   user store, so upgrades replace them without touching user data.
2. **Installation/user configuration** (user/installation): **C, `config.db`**, stores only user-created entities,
   overrides of product defaults, and installation settings (team name, billing mode per lane, R7 price overrides). An override is a full copy plus its base `<default id>@<default version>`;
   no three-way merge (personas are prose). On upgrade `doctor` reports "default changed under your override";
   `config diff <id>` and `config reset <id>` let the user decide. When a release drops a default, the override
   becomes a user-owned entity and `doctor` reports it. Ordered migrations with `PRAGMA user_version` (not the
   swallow-"duplicate column" pattern that `anjirlib/core/db.py:71-78` uses today).
3. **Project configuration** (project): a text file in the repository (e.g. `.anjir/project.toml`), reviewed
   through PRs, read-only to anjir, with its own `schema` field. It may set only an allow-listed key set (which
   seat/persona definitions this project uses, project name); a key outside the list, a bootstrap/location key or
   a price override is an error, never silently dropped. A file newer than the installed anjir fails loud.
4. **Precedence ladder (R2.3, one place):** CLI > env > project file (allow-listed keys only) > user `config.db`
   > product defaults. Project above user follows the git convention (repository config over global) for the
   project-scoped keys; the allow-list keeps security and bootstrap keys out of reach of a committed file.
   Known ceiling: a user who wants to deviate locally from a committed project selection has only env/CLI (no
   `.git/config` equivalent); no extra layer now.
   Credentials are not configuration values here: they have their own narrower ladder (pilot-harness).
5. **D, portable text**: `anjir config export|import` in the same text format as product defaults (one Markdown
   persona per file + TOML for the rest). Used for moving between installations, sharing personas, and as the
   human-readable half of the configuration recovery goal (R4); `config.db` snapshots are the other half.
6. **One Config API** merges 1-4 into one validated model; `anjir config show` prints each value with its source
   layer (pilot-harness provenance dump). Runtime records in `state.db` the config hash it used: the hash of the
   effective validated model plus the `config.db` `user_version`; `state.db` never holds a copy of configuration.
7. **Bootstrap and locations (R8, closes R3):** `ANJIR_HOME` env > `~/.config/anjir/bootstrap.toml` (fixed path,
   never inside a store) > default `~/.anjir`; per-store keys `config`, `state`, `memory`, `backups`, `cache`.
   `ANJIR_DB` stays as the `state` override. `ANJIR_VENV`, `CLAUDE_HOME` and `CODEX_HOME` locate external
   integration state (I1) and are bootstrap keys with env override, never in `config.db` or the project file. `roster_path()` (`anjirlib/core/roster.py:20-21`) goes away with the
   roster import. The memory location and derived-index rebuild-cost declarations (R9) are bootstrap-level.
8. **Write authority (R5, AD8):** configuration is written only by user principals (tty CLI, paired UI);
   agents read configuration only. CLI writes come with the first configuration slice; UI CRUD is gated on FA
   (foundation rule: every HTTP write gets 403 until FA), so R5 lands in two steps. Readers use the same `mode=ro`/immutable fallback as `state.db`
   (`anjirlib/core/db.py:56-64`) so sandboxed seats (Codex) can read. Migrations run on first connect under
   `BEGIN IMMEDIATE` with a `user_version` check-then-apply.
9. **Multi-project (seat-occupancy AC1-AC6):** seat and persona *definitions* are installation-global in
   `config.db`; seat *contexts*, occupancy and seat state live in `state.db` keyed by `project_id` (Seat/Occupancy
   slice). The project file only selects definitions, never holds state, so AC4 holds by construction.
10. Avatars: a path/URL string for now; an asset directory waits until the UI exists.

## Costs and risks

- Two SQLite files: no foreign keys between ledger rows (sessions, seats) and config rows; the ledger stores ids
  plus config hash, and `doctor` reports dangling ids.
- Backup cannot snapshot both files atomically; acceptable because R4 separates the goals. `backup` snapshots
  `config.db` first, then `state.db`, and records the config hash in the state snapshot; `restore` warns when the
  `config.db` part of the state's recorded hash does not match the restored `config.db`.
- **Foundation amendments this decision needs (user decision):**
  - AD2 (`docs/specs/2026-09-25-anjir-foundation-design.md:91-95`): "no second authoritative store" and "user
    config: anjir only reads" become "two anjir-owned stores by recovery goal, `config.db` and `state.db`";
    `roster.toml` is retired after import.
  - AD8 (same file, deny-list "config changes" needs terminal confirmation): agent/persona create/edit/delete by
    a paired user principal (UI) is allowed without terminal confirmation; bootstrap file and `policy.toml` stay
    plain files, terminal-only, read and hashed into `events` by anjir as AD8 already says.
- Git review of user configuration needs export; accepted because R5 makes the UI the main editor.
- Migration of today's `roster.toml`: one-time import into `config.db`; the import refuses to run twice unless
  `--force`; afterwards `doctor` reports "roster.toml present, retired, not read".
- Existing state.db migration mechanism has the same weakness as Pilot's; fixing it belongs to FH or F-series, not
  to this decision.

## Rev 2 changes (Fable review rev 1)

Findings 1-12 taken. Deviation on finding 1: the reviewer proposed user `config.db` above the project file; rev 2
puts the project file above user for its allow-listed keys only (git convention: repository config over global).
The allow-list, not the order, is what keeps security and bootstrap keys out of a committed file.
