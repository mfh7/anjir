# SO2a — Installation configuration and bootstrap

Status: proposed  
Revision: 3  
Intent: `docs/intent/so2.md`, revision 4; SHA-256 verified in this worktree:
`b0feeb9dbc86d243d0eec30dbdf7d1409ad9d131970a38c853757990b0935801`.  
Bases: master `9281e30` (0.23.0), supplied PI1 export `pi-tip/` at `4ecad6f` (Tasks 1–6).
Development base: master **after PI1 merges**, not this export.  
Method: superpowers **6.4.2**, `brainstorming`, pinned origin
`~/.codex/plugins/cache/openai-curated-remote/superpowers/6.4.2/skills/`, read from the supplied copy
`.devrun/so2/facts/superpowers-6.4.2/brainstorming/SKILL.md`, particularly After the Design,
Spec Self-Review, Design for isolation and clarity, Working in existing codebases.
Exceptions: `docs/process.md` §2.12; docs/specs/, headless, BA rather than user review gate, no commit.
Execution method after approval: developer seat, one approved plan task at a time (§2.4), not subagents.
Version class: **minor**; PM selects the next minor after PI1, using `scripts/release.sh VERSION SO2a`.
Suite evidence supplied by PM/brief, not rerun here: master **789 OK**, PI1 **805 OK**.
SO2a adds **30** named methods below: expected combined count **835**, assuming PI1 merges at 805.
A different PI1 merge count is a recorded rebase input, not permission to remove tests.

## 1. Outcome, authority and review boundary

For a user installing, updating or moving anjir, team definitions become anjir-managed configuration,
with portable text export and terminal editing commands. A fresh file-backed installation has shipped seats
without copying a sample. Operational history and configuration remain separate recovery goals. An actor's
persona is uninterpreted text. Paths can be different on a second host without changing program code.

Binding sources, in precedence order: SO2 note C1–C10 and User approval; `docs/decisions.md` rows
“SO2 is split” and “SO2 design note review round 4” (2026-10-16), then “Seat/Occupancy is cut in two
and started” and “Parallel occupancy…” (2026-10-11); `docs/intent/so.md` Revision 6 D1–D14;
current `docs/specs/2026-09-30-anjir-so-design.md` revision 2.1 §3.2, §6; historical revision 1.2
§3.1–§3.3 obtained with `git show 522b217:docs/specs/2026-09-30-anjir-so-design.md`
(copy `.devrun/so2/facts/spec-1/so-rev1.2.md`); `docs/intent/fh-discussion.md` Storage decisions,
Classification and ownership, and `docs/research/2026-09-30-config-storage-evaluation.md` Proposal.
Historical import/default_actor/hash-suffix/separate-config-location details yield to the first cut and C2/C3/C8.
These are sources of authority, not a claim that their old implementation descriptions match current code.

Boundary (§2.1): installation configuration, honest malformed input, concurrent writable opens, interrupted
migration, sandboxed reads, accidental configuration writes by a harness, and regression of existing routing.
Environment/TTY checks are the existing authority convention, **not** a defense against an adversarial process
that removes its own markers. This slice adds no principal/authentication framework or external-state ownership.

Out of scope and disposed in `docs/roadmap.md` (§2.7): row SO2b owns single/pool, handover window,
reviewer clearing and persona redelivery after correction; FA owns UI CRUD and extra actor fields;
Rooms owns its actor referent; P2 owns persona-format/A-B; FH1 owns health-report/data-text split and backup
rotation; FH3 owns configuration backup/restore; backlog 24 owns restore option B/SQLite matrix.
No origin-acceptance command, new price schema, memory implementation, web editor or occupancy redesign is
introduced. The earlier SO origin-acceptance suggestion is outside note components 1–7; existing warnings remain.
SO2a completion is not completion of SO2b or of all Seat/Occupancy.

### Invariants

1. `config.effective(conn, project_id)` remains the only production seat/actor/team read seam.
2. Configuration follows the **served main filename**, never ambient ANJIR_DB/cwd once a connection exists.
   `config.db` is its sibling. A connection without a main filename has no defaults, seats or actors.
3. Defaults are release-owned and immutable; user rows are full replacements, not field patches. Upgrades
   never overwrite user rows. Project files select IDs; they cannot change entities, paths or authority.
4. `state.db` stores IDs, hashes and project-file pointers, not configuration bodies. Historical actor IDs,
   occupancies, seat_runs, messages and provenance are not re-keyed by this upgrade.
5. A retired roster is never a runtime source, including views, doctor and recorder diagnostics. Only the
   version-0 import and explicit import-roster read its content. It is never written or deleted by anjir.
6. No configuration edit causes automatic actor correction/profile redelivery, seat release or history deletion.
   Subsequent binds retain the existing first-cut rules. No active-seat uniqueness constraint is added.
7. PI1 contracts, public aliases, owner map ownership, frozen inventories and scanners remain valid.
8. Automatic schema/import writes are narrowly scoped installation maintenance; arbitrary entity edits require
   `protocol.by_user_allowed()`. No API config write operation is registered.

## 2. Verified facts and module boundaries

Author commands and copied output are under `.devrun/so2/facts/spec-1/`. File:line citations below are facts
read here; all behavior in §3 and the ACs is a future obligation, not reported implementation/test success.

| Evidence | Observation and design consequence |
| --- | --- |
| `anjirlib/core/config.py:43-85`; `roster.py:63-132` | Effective currently parses a served sibling roster, synthesizes legacy actors, preserves ordered lists and hashes seats/actors only. Keep those value shapes and hash algorithm. |
| `roster.py:12-14,77-126`; live copy `.devrun/so2/facts/live-roster.toml`, tables seats and team | Explicit models are required; legacy model is null and ID is the exact seat ID. Live copy has 12 seats, 4 character keys, no actors table, team Owner Inc. Import must not slugify, deduplicate by nickname or omit headless actors. |
| `db.py:304-375`; `occupancy.py:230-252` | SO has snapshot/schema 0→1 then seat migration 1→2. Insert config initialization after safety/schema stage, before seat migration; do not reuse state user_version for config. |
| `cli/main.py:343-390` (command output `consumers.txt`) | Status fallback and standup team still have direct file paths despite the effective seam. Close these residual runtime readers, not just effective's implementation. |
| `seat_recorder.py:19-44`; `occupancy.py:845-955` (`consumers.txt`) | Recorder suggests a roster edit; diagnostics refer to roster. Replace suggestions with config-import instructions; existing actor selection remains. |
| `tests/test_config.py:61-102,105-150` | Served-connection isolation, empty in-memory data, selection and 16-digit hash are existing contracts. Fixture writes after connect need conversion to DB imports. |
| `pyproject.toml:8-9` | Checkout is run directly, not an installed wheel. Defaults must be repository/package-relative, not cwd-relative. |
| `scripts/install.sh:7-22`, `scripts/anjir-wrapper.sh:5-22`, `anjir.py:108` | Install, wrapper marker and doctor venv have hard-coded installation paths. Resolve them without depending on the venv being healthy. |
| PI facts in §4 | Adapter and extension share an environment-root contract; bootstrap cannot silently relocate either side. |

Required units (targeted changes only; no moved public definition/extraction is proposed, so §2.9 extraction
ownership input is not claimed or needed):

| File/unit | Responsibility and fixed interface |
| --- | --- |
| new `anjirlib/core/paths.py` | Pure location/validation service; functions in §3.1; stdlib only, no DB/config/facade imports. Executable path query for shell callers. |
| new `anjirlib/core/config_store.py` | SQLite lifetime, version migration, validated entity snapshots and atomic writes; uses paths only for bootstrap events, served filename for DB location. `ensure(conn, *, readonly=False)` initializes/validates sibling; `read(conn)` returns user entities, metadata and latest import outcome; `apply(conn, entities, *, replace=False, event, detail)` performs guarded atomic candidate replacement. Here conn always means the served **state** connection. |
| new `anjirlib/core/config_codec.py` | Strict entity/candidate validation; defaults loading; text codec; legacy roster conversion. `load_dir(path)` and `load_roster(path)` return ordered entity records, no persistence or printing; `write_dir(path, entities)` exports. |
| `anjirlib/core/config.py` | Existing effective/display seam plus `show_data(conn, project_id)`, `doctor_findings(conn)`, `diff_data(conn, kind, id)` and terminal-write helpers `import_dir`, `remove`, `reset`, `import_roster`. Each helper accepts the served connection; write helpers check authority themselves, not merely in CLI. |
| new `anjirlib/defaults/` | Versioned files described in §3.3; product input to codec, not user configuration. |
| `db.py`, `occupancy.py` | Startup ordering, pending first-cut migration compatibility, config diagnostics integration. Occupancy algorithms remain owned here, not copied into config. |
| `roster.py`, views/CLI compositions, seat_recorder | Runtime data through effective, pure legacy parser retained only for import/tests; no runtime file fallback. |
| new `anjirlib/api/ops_config.py`, API registration import | Read-only config_show using core show_data; no printing, adapter calls or process spawn. |
| new `anjirlib/cli/config.py`, existing CLI parser/dispatch | Arguments/rendering, delegates to core, no independent merge/validation policy. |
| install/wrapper, adapters, context, handoffs, refresh, facade doctor | Apply path service to their existing duties without relocating project artifacts or external integration state. |

SQL, codec and effective are separate units so migration, portable text and project selection can be tested
independently. Core imports no CLI/API/facade. Existing public aliases remain by identity, and patches reach
owning modules. Keep `_home(var, default)`, `load_roster(path=None)`, `team_name(path=None)` and `roster_path()`
as compatibility parsing/path helpers, but production uses neither to read a roster after initialization.
No new facade re-export is required for new config helpers. Existing parser public signatures remain intact.

## 3. Normative design

### 3.1 Bootstrap and paths

Fixed bootstrap filename: expand `~/.config/anjir/bootstrap.toml` using the process home. Do not consult
XDG_CONFIG_HOME, cwd or ANJIR_HOME to find it. Missing is valid. Present must be a readable TOML table with
`schema=1` (integer, not bool), optional `home`, optional `[stores]` keys `state,memory,backups,cache`, optional
`[integrations]` keys `venv,claude_home,codex_home`. All other keys, including `stores.config` and any Pi key,
are rejected. C8 supersedes the separate stores.config design: use stores.state/ANJIR_DB to move both served
stores. No project/config entity may supply any bootstrap key.

Paths are nonempty absolute strings, no NUL/CR/LF, no `~` or environment expansion in supplied values;
normalize with abspath, not filesystem resolve (symlinks remain usable). Wrong types, unknown keys, unsupported
schema, relative/empty paths, malformed/unreadable file: `AnjirError` exit 2 naming bootstrap filename and dotted
key (`<document>` for parse/read error). Parse/validate the complete file even when ANJIR_HOME overrides home.
On a writable file-backed db.connect after state schema setup, record operational event `bootstrap_read` with
`{path,sha256}` for a present valid bootstrap, once per (path, byte SHA-256) in that state DB. Read bytes once for
parse/hash consistency; never store the content or env values. Missing file emits no event. Read-only opens and
pure path queries record nothing. This implements the bootstrap audit part of the approved AD8 amendment;
policy.toml behavior is unchanged. Location env overrides have the same validation; diagnostics name the variable. No bootstrap file is written.

- `paths.home(*, env=None)` → ANJIR_HOME when present, else bootstrap home, else expanded `~/.anjir`.
- `paths.store_dir(kind, *, env=None)` → bootstrap stores.kind, else home for state/cache, home/memory or
  home/backups respectively. `kind='config'` returns dirname of resolved state filename (C8); other kinds error.
- `paths.state_file(*, env=None)` → ANJIR_DB when present, else store_dir(state)/state.db.
  Preserve `ANJIR_DB=:memory:` as the existing explicit in-memory SQLite special case; other env paths absolute.
  Config directory has no value for this special case: store_dir(config) raises exit 2, while effective is empty.
- `paths.config_file(conn)` → sibling config.db from PRAGMA database_list main, or None with no filename;
  an explicit `db.connect('/elsewhere/custom.db')` wins over every environment location for its config.
- `paths.integration(kind, *, env=None)` → nonempty env ANJIR_VENV/CLAUDE_HOME/CODEX_HOME, else bootstrap
  integrations.venv/claude_home/codex_home, else home()/venv, expanded ~/.claude, expanded ~/.codex respectively.
  Empty CLAUDE_HOME/CODEX_HOME retain existing unset semantics; empty ANJIR_VENV is invalid.
- `paths.pi_home(*, env=None)` → nonempty ANJIR_PI_HOME, else expanded **~/.anjir**, not home(). Empty means
  unset, as PI1 implements. Keep PI1's path-value interpretation, including its existing relative override
  behavior; new bootstrap validation must not retroactively reject PI1 overrides. No bootstrap is read by this
  function. Python _pi_dir joins this root with pi/native_id; TypeScript remains unchanged.

Functions return strings (config_file may return None); env is a mapping when explicitly supplied, else os.environ.
Process home expansion uses HOME/os.path.expanduser consistently; tests supply HOME. Do not cache bootstrap across
commands or calls such that an edit is invisible to a later read. Paths never create directories.

Executable shell bridge: `python3 anjirlib/core/paths.py home|state|venv` prints exactly one path plus newline,
exit 0, or one stderr diagnostic and exit 2; other arguments exit 2 with usage. It must work by file path with
stdlib only, even without package import setup. Installer requires a system `python3` with tomllib (3.11+),
checks it before any write, uses bridge outputs for home/bin and venv and renders its absolute executable path
as `@BOOTSTRAP_PYTHON@` into wrapper. Document this prerequisite; do not add dependencies or parse TOML in shell.
Installer's existing unsupported-character check and render-only semantics remain. ~/.local/bin symlink remains
user executable integration, points to resolved home/bin/anjir. Runtime wrapper asks the rendered bootstrap
Python for venv and state before running the managed interpreter; ANJIR_VENV is exported as the actual resolved
venv. Broken managed venv writes venv_was_broken beside resolved state, best effort, not in literal ~/.anjir.
Skip the marker when state is `:memory:` or otherwise unresolvable, as for a read-only destination; never guess a directory.
A bridge failure or missing bootstrap interpreter creates no marker at a guessed path; ordinary command exits 2,
bare gate/session-start/codex-stop keep existing fail-open/skip behavior with diagnostic. No shell eval of output.

Path sweep disposition (evidence command `rg -n '\.anjir|ANJIR_VENV|CLAUDE_HOME|CODEX_HOME' anjir.py anjirlib scripts`):
`db.db_path`, facade venv_dir, install/wrapper use paths; adapters' Claude/Codex lookup, handoffs transcript lookup
and context's supplied-env Claude home use integration(); refresh forwards the **resolved** CLAUDE_HOME to its
child so bootstrap-selected transcript roots survive its environment boundary. Existing ANJIR_DB forwarding stays.
Pi adapter uses pi_home. Project `.anjir/project.toml`, `.anjir/outbox`, `.anjir/delivery`, ignore diagnostics and
envelope instructions stay project-relative; these are not installation hard-codes. Comments describing defaults
are allowed. The sanctioned Pi fallback is `paths.pi_home`'s expanded `~/.anjir`, with Python `_pi_dir`
delegating to it (no independent literal fallback), alongside the unchanged TypeScript PI1 root. No other
runtime installation `~/.anjir` fallback outside paths is allowed.
External harness files remain inspect-only unless an existing explicit install contract permits a write.

### 3.2 config.db, validation and concurrency

One config.db per directory of served state files; two state files in one directory intentionally share config.
Once that config.db is version1, opening the second state file imports nothing; explicit import-roster's default
source remains the requesting connection's sibling roster.toml.
No ATTACH or configuration bodies in state.db. Version 1 schema (SQLite constraints are required):

```sql
CREATE TABLE entities(
  kind TEXT NOT NULL CHECK(kind IN ('seat','actor','setting')),
  id TEXT NOT NULL, body TEXT NOT NULL, base TEXT, legacy_seat TEXT,
  updated_at REAL NOT NULL, updated_by TEXT NOT NULL CHECK(updated_by IN ('user','migration')),
  ordinal INTEGER NOT NULL CHECK(ordinal >= 0), PRIMARY KEY(kind,id));
CREATE TABLE config_events(
  id INTEGER PRIMARY KEY, at REAL NOT NULL, kind TEXT NOT NULL, detail TEXT NOT NULL);
```

body/detail are UTF-8 JSON objects, serialized sorted keys/compact separators/ensure_ascii=False. ordinal stores
installation display order per kind; ordinary upserts retain existing order and append new entries in import
order. import --replace instead assigns each kind's ordinals in the supplied manifest order. Duplicate
ordinals are corruption, diagnosed rather than resolved arbitrarily. Export restores order explicitly (§3.5).
base is `id@<default release version>` for a full user replacement of a shipped entity, else null. Preserve
an imported base, even if old or the default was dropped; doctor reports drift. base prefix must equal entity id;
version must be valid SemVer. legacy_seat is null except the legacy actor exception below.

Seat body has exactly `position,nickname,character,duties,profile,expertise,actors`, normalized to explicit nulls
for absent optional strings, [] for absent expertise/actors in the portable/new format. Position nonempty string;
nickname null or nonempty string; other nullable fields strings; expertise list of strings; actors ordered unique
IDs. ID uses roster.SEAT_NAME_RE. Explicit actor body exactly `name,model,persona`: name printable/nonempty ≤60,
model roster.MODEL_ID_RE excluding case-insensitive auto, persona string default empty; ID roster.ACTOR_ID_RE.
Setting only ID team.name, body `{ "value": <trimmed printable nonempty string <=40> }`.
Unknown fields/kinds, types (including bool where int), references and duplicate actor-list entries fail exit 2
with layer/entity/field. Persona can be empty, multiline, non-Markdown, contain `+++`, and keeps all code points
and trailing newlines. No template/render/MBTI interpretation or format conversion.

Legacy exception: actor ID exactly legacy_seat (seat grammar, including mixed case/dots), model null, name and
persona copied from the legacy seat without adding explicit actor name restrictions. Owner seat must exist and
its actors must be exactly [that ID]; another seat cannot reference this legacy actor. Metadata lives outside
actor body so effective actor shape is unchanged. Explicit/new actors cannot use null model or legacy_seat.
A portable legacy record is accepted only with this owner relationship and seat nickname/name and
(character or empty)/persona equality. This preserves a migrated legacy record, not a new auto model mode.

Every read validates user snapshot, shipped defaults and merged references before project selection. Bad DB/body,
unknown future user_version, invalid defaults or dangling installation references raises exit 2 with config.db
(or defaults file), entity and field. Do not silently substitute defaults for a corrupt store. Ordinary SQLite
busy/I/O failures become exit-2 diagnostics naming config.db; 10s busy_timeout, explicit transaction rollback.
No write on readonly paths. Writer config connections use WAL; close and PASSIVE checkpoint after a committed
write, with checkpoint contention not undoing the commit. Reader opens mode=ro, with the existing state reader's
immutable fallback only on the same read-only-WAL access failure; never use immutable merely to ignore busy state.
Absent DB/version<1 on a read-only path: exit 2 `config.db missing or not migrated; run any anjir command outside
the sandbox once`. Gate catches as its existing not-gating path. Writable ensure rejects future versions, never
downgrades. It uses BEGIN IMMEDIATE, rereads user_version, creates schema/import/event, sets version 1 and commits
once; no executescript-induced early commit. A failed transaction leaves version 0 and no partial entity import.
A crash after commit does not reimport. Existing valid config.db is never touched by ensure except version checks.

### 3.3 Shipped defaults and upgrades

`anjirlib/defaults/manifest.toml` has `schema=1`, `version=<anjir release SemVer>`, and ordered `seats`, `actors`,
`settings` ID arrays. Files use §3.5 codec. Defaults are located relative to __file__, independent of cwd/HOME.
Release tooling must keep manifest version aligned with selected release; no copying defaults into config.db.

Seed the ten seats in current `roster.example.toml` in its order (dev, qa, reviewer, pm, spec-author, plan-author,
ba, dry-run, code-review, co-pm), preserving position/duties/profile/nickname/character/expertise text. Replace
its demonstration actor reference on dev with actors=[]; all default seats have actors=[], **no default actors**,
and no default team.name. Do not ship a fake model binding or synthesize null-model actors for defaults. A fresh
installation supports session seats/profiles and display; model-bound headless runs need the user's actor entries
and retain the existing no-actor refusal until configured. This is deliberately different from legacy import,
which preserves working legacy headless runs. Shipped co-pm profile includes the existing headless stdout-only
report instruction, preserving process §2.21. Remove roster.example.toml; README/install guidance uses config
show/export/import rather than copying a roster. A default upgrade changes only unoverridden defaults; a full
user replacement remains intact, with changed/dropped base warning and diff/reset choice.

### 3.4 First open, roster mapping and operational migration

Automatic import is the installation-maintenance exception to TTY writes, available to writable command/hook
opens only; readonly reads never initialize. Startup for file-backed `db.connect`: perform the existing state
0→1 safety-copy/schema stage **first**, then ensure config, then the existing state seat migration if pending,
then normal WAL/checkpoint. `db.connect(readonly=True)` checks sibling readiness without initializing it. `effective` itself is always a
reader, including when handed a raw sqlite connection: a raw file connection must have a migrated sibling
already, or its owner must call `config_store.ensure` explicitly before starting its state transaction.
`ensure(readonly=False)` is a writable-startup interface; it first takes and releases BEGIN IMMEDIATE on the
served state connection to establish writable capability before creating any config file. It refuses if the
state connection already has a transaction; db.connect invokes it outside transactions. A raw readonly main
therefore cannot authorize config initialization even when its directory is writable. `ensure(readonly=True)`
only checks readiness. In-memory opens create no config store and do not import. State version 2 remains 2; no extra state columns,
SO copy, operational backfill or provenance rewrite for already-migrated installations.

Import source is roster.toml beside the served filename, **not** paths.home, cwd or ambient ANJIR_DB. Validate
whole source with the shipped first-cut parser before inserting anything. Mapping is its normalized output:

- Every seat keeps its ID, order, all seven fields and explicit actor-list order. Missing actors key in roster
  yields [seat ID], not an empty list. Same nickname/character on two seats still produces two actors.
- Every explicit actors table preserves ID/name/model/persona; legacy seats each produce exact-ID/null-model
  actor and legacy_seat metadata. Even a position containing headless gets its legacy actor. No nickname
  slug/fallback IDs, deduplication, `default_actor`, auto models, extra fields or inferred real models.
- team.name becomes setting team.name. Imported entities colliding with defaults get base=current id@version;
  others null. Unknown top-level roster keys retain the parser's ignored-key behavior.
- Valid imports record roster_imported detail `{path,sha256,counts:{seat,actor,setting}}`; absent file records
  roster_import_absent `{path}`. Both finalize version1; defaults overlay remains available.
- Invalid TOML/schema or unreadable existing file: finalize version1 with **zero** user entities and event
  roster_import_skipped `{path,sha256,error}` (sha256 null if bytes unavailable). Print exactly one stderr line
  `anjir: roster.toml not imported: <error>; fix it, then run anjir config import-roster` per process, including
  hooks; no abort, no duplicate deferred-roster line. Defaults remain available. C3/C8/retirement supersede SO's
  continued runtime retry of the file; only explicit import-roster can repair this skip. Editing/deleting the
  retired file after version1 never changes effective configuration or its hash.

Compatibility for a pre-SO or pending state version1: its seat migration must not reinterpret newly shipped
seats as old seat-named handles. Its S is **only the validated legacy source seats recorded by the automatic
import**, not all default seats. Pass this explicit S/normalized imported entities to the existing migration
seam; project selection/actor choice for these seats is unchanged. When import was absent/skipped, complete
1→2 with S empty and no seat re-keying; record `config_import_seats=[]` and import outcome in seat_migration.
This replaces indefinite invalid-roster retry so retirement is real and defaults cannot rename unrelated old
handles. Warn skipped import through doctor; a later manual import never reruns an operational migration.
When valid, legacy migrated seats retain actors and fields and use effective configuration for the recorded
hash. Existing version2 handles that equal added defaults are not renamed; doctor collision finding remains.
For a readonly pending state1 apply the state migration refusal (no retired-file probe); readonly0 remains
refused as before. No change to safety-copy/restore deadlines, pre-so copy naming or old restored-state semantics.

Explicit `import-roster [PATH] [--force]` validates and converts the same way, atomically upserts only mapped
entities, preserves unrelated user rows, runs removal/reference guards on its candidate. PATH defaults to served
sibling. Missing explicit/default source exits 2; no absent-success event. Without force, any successful
roster_imported event refuses exit 2 `roster already imported; use --force`. Skipped/absent permits retry.
With force overwrite equal IDs, not create suffixed actors; immutable original bytes. Failed explicit imports
exit 2 and leave entities and events unchanged. Updated_by=migration for automatic, user for explicit operations.

### 3.5 Portable format, show, commands and writes

Export is **only user rows**, not effective/default/project values, so a second host supplies its own paths.
Directory layout: manifest.toml (§3.3, but `version` omitted for user exports), seats.toml (`schema=1`,
[seats.<quoted ID>] tables), actors/<ID>.md, settings.toml (`schema=1`, [team] name). A seat table writes only
non-null strings plus expertise and actors (including empty arrays), optional base. Actor has TOML front matter
between two lines exactly `+++` (first line opens, first later delimiter closes), required id/name/model for
explicit actors, optional base, optional legacy_seat. For legacy actors omit model, metadata restores null.
Persona is **all bytes after the closing delimiter's newline**, UTF-8, without stripping/adding newlines; a body
starting with `+++` is not front matter. Filenames use ID exactly; seat IDs require quoting when TOML needs it.
Manifest preserves entity order per kind; arrays contain each present ID exactly once. Version absent on user
import; defaults require it. Settings base is represented by optional top-level `team_base` string in
settings.toml, not inside team (empty settings file is just schema=1). Reject extra manifest/codec fields,
unknown files, nested actor directories, non-UTF8, symlinks, duplicate IDs, filename/id mismatch, and manifest/file
set mismatch. An actors directory may be empty. Required manifest/seats/settings files always exist, even empty.
No paths, timestamps, updated_by, event history or operational rows in export. Directory file layout schema is 1.

`export DIR`: DIR must not exist, or be an empty nonsymlink directory; otherwise exit 2, overwrite nothing.
On failure clean only files this invocation created, naming any cleanup failure; export is not a config write
and needs no TTY. Export is deliberately readable by any caller, including harness sessions that can copy all
user personas to their chosen directory, because it mutates no configuration. `load_dir` reads only this directory,
never executes text. Validate candidate before DB writes.
Export/import preserves canonical values, base and relative order; importing into an installation with the same
default release and same project selection gives identical effective hash, irrespective of host home pathname.

CLI grammar (no implicit stdin input, no interactive confirmation, no other flags):

```
anjir config show [--json]
anjir config export DIR
anjir config import DIR [--replace]
anjir config rm seat|actor|setting ID
anjir config diff seat|actor|setting ID
anjir config reset seat|actor|setting ID
anjir config import-roster [PATH] [--force]
```

No new global CLI/env entity overrides. Reads allowed for all callers. show resolves current cwd with
sessions.resolve_project and passes project ID; errors for malformed project files retain existing behavior.
export/import/rm/diff/reset/import-roster operate on the installation, not its project selection. Missing/
unknown KIND/ID or invalid options exit 2 with diagnostic; no action returns 1. Success exit 0. No --force on
rm/reset, no tombstone or deletion of a default. All errors print one stderr diagnostic, no traceback for
expected errors; stdout empty on failure. Successful export prints `exported configuration to <DIR>`;
import prints `imported configuration: seat=<n> actor=<n> setting=<n> removed=<n>`; rm prints `removed <kind> <id>`;
reset prints `reset <kind> <id>`; import-roster prints `imported roster: seat=<n> actor=<n> setting=<n>`.
Counts are affected rows, including equal-value upserts, removed counts actual rows, no timestamps in text.
For the read arms (config show/export/diff), readiness and automatic initialization follow §3.2/§3.4's
writable-open rule regardless of caller authority: writable means not a read-only connection, with no terminal
requirement. For the write arms (import/rm/reset/import-roster), authority refusal precedes connection/initialization
as required below; authorized writes then initialize on a writable path. For either group, a missing/unmigrated
store on a read-only path exits 2 with the exact §3.2 fix line, without writes.

`show_data`/show --json exact top-level keys:
`{schema:1,project_id,seats,actors,team,ignored,hash,sources,selection}`. seats/actors/team/ignored/hash are
values from effective; selection is validated project pointer data or {}, not file content from cwd fallback.
sources is `{seat:{id:{layer,base}},actor:{id:{layer,base}},setting:{id:{layer,base}}}` restricted to displayed
entities, with layer `default` or `user`, base null or stored string. Human show prints `project <id or ->`
then one line `seat|actor|setting <id> source=<default|user|user override of BASE> <canonical body JSON>` in
kind order seat,actor,setting and manifest/user order, followed by `ignored <kind> <id>` per ignored selection
entry and `hash <hash>`. Team is displayed as setting team.name when present. JSON is a single JSON document
with a final newline, no warning prefix. No entity metadata is inserted into hashed value bodies.

`diff_data` returns `{kind,id,base,default,user}`; default/user null when absent, bodies otherwise. CLI diff prints
this sorted-key pretty JSON (indent=2, ensure_ascii=False) plus newline. It does not use external diff, emit a
patch or return changed-status 1. ID must have a user override **and a current default**, otherwise exit 2
`<kind> <id> is not an override of a current default`. reset has the same precondition, deletes only the user
row revealing current default. A dropped default leaves a user-owned row: show/diff error explains no current
default; rm removes it. Pure user-created rows use rm, not reset.

Write authority is checked **before db.connect/initialization or reading import input** in CLI write arms, and
again in core write helpers: `protocol.by_user_allowed()` true (PI1 marker set included), else exit 2
`config writes need the user's terminal (AD8)`. No option overrides it. Automatic version0 maintenance may
occur on unrelated writable read commands/hooks but must not occur as a side effect of a refused write command.

import validates all files, then one BEGIN IMMEDIATE reads latest user rows and defaults, constructs candidate
(upsert, or --replace removes user rows absent from directory), validates whole merged installation graph,
checks removals, writes rows and one event. No partial changes/events on failure. Explicit base from portable
input preserved; absent base on an ID with current default receives current id@version. All writes have
updated_at epoch seconds and updated_by user/migration. Event kinds config_import/config_rm/config_reset/
roster_imported include affected IDs, removed IDs and result counts; no persona body in events. Each successful
command records one event, no row-per-field log. Failed commands record none. Zero-change import succeeds and
records its command; rm missing user row refuses. Migration additionally records schema_migrated `{from:0,to:1}`
exactly once, alongside its roster outcome.

rm removes user row only, revealing a default if any; no override means refusal. reset also reveals a default.
For all operations compute **candidate** against current installation. If an actor disappears and any resulting
seat references it, refuse naming sorted referrer seat IDs; validate legacy owner relationships likewise.
If a seat disappears from installation, refuse while an active occupancy, an open handover, or open seat handoff
uses any project address of that seat in the served state DB; list sorted addresses in error. Revealing a default
is not removing the seat/actor, so allowed if resulting references remain valid. Existing occupancies/runs do
not prohibit editing persona/model/ordered list or removing an unreferenced actor; doctor diagnoses historical/
active dangling IDs without editing ledger rows. Project selections do not pin removable IDs.

To serialize removal checks with binds/wrap/handovers, every explicit config write takes a state BEGIN IMMEDIATE
first, then config BEGIN IMMEDIATE, rechecks live blockers and candidate, commits config then releases state
transaction without operational changes. Fixed lock order state→config for all startup/writers; readers open
short-lived config snapshots and never hold a config transaction while taking a state lock. No atomic two-store
backup is claimed. Concurrent edit may follow a just-committed bind only after the same guards are rechecked;
10s bounded SQLite wait as existing db timeout, rollback/exit 2 on exhaustion. No state event duplicates config
bodies. Changing an active definition is allowed; binding rules evaluate newest configuration on next bind.

### 3.6 Effective reads, diagnostics and API

Precedence is explicit: product defaults → full user replacements → project ID selection. There are no entity
CLI/env override values in this slice; location env is separate. Keep existing `_project_selection` validation,
recorded path lookup, unknown-ID ignored list, legacy filtering exception and list-order semantics. No fallback
from an emptied explicit actors list. Include selected explicit actors even when not used by a selected seat;
include legacy actors only for their selected owner seats, exactly as first cut.

`effective` returns its existing six keys `{seats,actors,team,ignored,hash,roster_error}` **unchanged**, plus
`sources` and `selection` (same metadata shape as show). `roster_error` is null after config migration, including
skipped import: that is historical diagnostic, not current invalid effective data. No schema-version/hash suffix.
Hash remains first 16 hex SHA256 of UTF8 JSON `{seats,actors}` with sorted keys, compact separators,
ensure_ascii=False, explicit nulls and ordered lists. Exclude team, paths, source/base, versions, events,
selection metadata and timestamps. Equal effective value bodies before/after valid import have equal hashes
when project selection excludes any newly introduced defaults; added defaults can legitimately change hash.
Old recorded hashes remain untouched. Serve config reads via short readonly sibling connection; do not migrate
from a read-only effective call. Runtime callers must not parse export files as another source.

Wire/view roster and whoami fields remain first cut/PI1; do not append sources or metadata to existing wire
objects. Nickname fallback, actor model match, null-actor behavior, run counts, project scoping and delivery
semantics remain. Replace misleading runtime `roster.toml` copy/edit instructions with `anjir config show` /
`anjir config export DIR; edit DIR; anjir config import DIR`. Recorder no-actor retains refusal/rule/override/
actor/address behavior, but suggestion now names seat/model and these commands (not a retired roster line).

`config.doctor_findings(conn)` returns existing finding dictionaries `{kind,project_id,seat_address,detail}`,
null project/address when inapplicable, sorted by kind/project/address/detail using empty strings for null sort.
Read-only, no live probes or file-content roster read. Findings: latest skipped import (error plus import-roster
fix), present retired roster (stat only), override base version changed, dropped default under override, ignored
IDs in each recorded project selection, stale/invalid project pointer, bootstrap parse/path problem. Avoid
printing duplicates with occupancy findings: config owns project-selection/project-file-pointer findings;
occupancy keeps active actor/seat/model/empty-list/collision/run/provenance/origin/copy findings, retains
`_context_pointer_findings` (transcript-missing, run-log-missing and absolute harness-ref-missing), and calls
effective. The seat-handoff pointer read model also stays with occupancy; it has no existing missing-pointer
finding (see revision table), and this slice adds none. Facade doctor
prints `config.doctor_findings` next to its existing occupancy call, one warning line per finding. Warning-only
findings keep exit0. If bootstrap prevents opening served DB, doctor catches this early and prints a named
bootstrap error with exit2 (cannot pretend to diagnose a different DB); normal commands exit2 likewise. If an
explicit served connection already exists, config.doctor_findings catches bootstrap validation and reports
it as a finding while using the connection's sibling. No migration from doctor read-only mode.

Register `config_show` READ operation, no inputs, exact show_data output schema, accepts every resolved read
identity as existing roster does. Project = caller session's recorded project, None for terminal/agent/unknown
session; no cwd/env identity read or project argument. HTTP read token succeeds, write API remains absent/403
under existing dispatcher policy. Import ops_config from existing API registration location. Configuration
errors propagate as AnjirError through existing API handling, not suppressed as an empty roster. New operation
has no secrets/path/persona transformation; it is the configuration read surface authorized in C5.

### 3.7 Documentation amendments and delivery

Implementation updates `docs/specs/2026-09-25-anjir-foundation-design.md` AD2, AD8, User config paragraph and
historical user-config snapshot note to reflect two owned stores by recovery goal, roster retirement, terminal
CLI editing, bootstrap/policy plain-file ownership and future paired user UI CRUD **only after FA**. Retain
external transcript ownership and no daemon memory; do not claim paired UI writes exist. These are the semantic
amendments approved in fh-discussion Storage decisions and historical SO rev1.2 §3.3, not a new authority grant.
Add revision note referencing SO2a. `docs/process.md` §2.21's two sample-file pointers instead reference the
co-pm seat of **effective configuration**; no process rule text is copied into this specification.

Retirement also rewrites `docs/reference.md:22`'s sample-copy guidance and `README.md:175`'s file-table entry
to the shipped defaults/config commands. Convert both `tests/test_roster.py:441-459` `TestRosterExample`
methods to defaults assertions, keeping their identifiers: retain the ten-seat/profile/content checks, and
replace the example-team check with the intentional absence of a default team (§3.3). Replace the example
parse at `tests/test_config.py:377-386` with defaults/codec fixture assertions preserving expertise and explicit
actor model/persona coverage (use an explicit-actor fixture, since shipped defaults have no actors).
These sites also exist in the PI1 export; apply the conversions in the merged implementation tree, not by
editing the export. No methods are added/deleted/renamed by these conversions: 805 + 30 = 835 is unchanged.

README/config examples document syntax, env/bootstrap precedence, absolute paths, rejected stores.config,
served-sibling/ANJIR_DB isolation, one-time import/repair/force, actorless fresh defaults, opaque persona,
portable migration to second host, Pi root exception and setting ANJIR_PI_HOME explicitly for an alternate Pi
facts home. Retire all sample-copy instructions. No automatic moves of old state/config files or external facts.
Release notes name new commands/config.db/bootstrap/defaults/retired roster, legacy mapping, skipped import,
read-only fix, unchanged occupancy/PI1 contracts and separate recovery goals. Roadmap SO2a completion leaves
SO2b/FA/FH1/FH3/P2 dispositions intact; no scope transfer to an unowned “later” item. C10 governs development
start after approved plan/PI1 merge; merge still needs user OK.

## 4. PI1 alignment inventory (C7)

Paths below refer to **pi-tip/** files actually read, not an assumed future adapter package. There is no
`anjirlib/adapters/pi.py`; Pi lives in core/adapters.py. Source contracts are PI1 spec §3.1–§3.5, R1/R7/R8/R9/
R10, AC1–AC14/AC17/AC22/AC25, and PI1 plan Tasks 1–6, especially Task6 Interfaces.

| PI1 file / dependency or touch | SO2a treatment keeping its contract valid |
| --- | --- |
| `pi-tip/anjirlib/core/adapters.py:18-19,95-98,124-205,209,280` (touch) | _pi_dir delegates only to paths.pi_home; same ANJIR_PI_HOME-or-literal-user-home root, facts.json/events.jsonl/socket formats and native-ID derivation unchanged. Claude/Codex roots gain bootstrap fallback. No change to PiUnknownLiveness, timeouts, parsers or deliver signature. |
| `pi-tip/pi-extension/anjir.ts:27-28,93-128` (dependency, **no edit**) | TypeScript writes under process ANJIR_PI_HOME or OS user ~/.anjir. It cannot read bootstrap. Thus ANJIR_HOME/bootstrap **do not relocate Pi facts**, Python agrees. No env injection after root choice, no new exec except register, TUI-only guard and marker propagation unchanged. |
| `pi-tip/anjirlib/core/sessions.py` register_pi, caller_session/_caller_row/_caller_name (dependency) | Effective configuration changes backing only; same SO bind/on_bind, handle naming, actor choice and identity precedence. Do not reimplement Pi register or add config effects to it. |
| `pi-tip/anjirlib/core/identity.py` (dependency) | Codex→Claude→Pi caller order unchanged; config_show uses resolved recorded identity. |
| `pi-tip/anjirlib/core/protocol.py:23-33` HARNESS_ENV_MARKERS/by_user_allowed (dependency) | PI_SESSION_ID remains in tuple; every config write refuses it even with TTY. No marker deletion or new config override flag. |
| `pi-tip/anjirlib/cli/main.py` register/whoami arms (touch alongside config parser) | Explicit --harness pi precedes Claude stdin read; unflagged Claude env/stdin then Pi remains. Config command dispatch never consumes register stdin or reorders identity. Existing Pi whoami output unchanged except configured team data. |
| `pi-tip/anjirlib/core/views.py` _is_default_name and reply/liveness/status (dependency) | pi-<id8> detection, alive=? on unknown, delivery queued/busy/seen and unacked→stale fallback unchanged. No config provenance in existing session columns. |
| `pi-tip/anjir.py` (touch for paths/doctor) | Keep Pi/pi_delivery_state/register_pi identity re-exports and callbacks exactly; facade inventory stays additive only where separately allowed. |
| `pi-tip/tests/support.py` (touch for isolation), `tests/test_support.py` (dependency; adjust isolation assertions only if necessary) | Keep PI_SESSION_ID clearing and MOVED_NAME_OWNERS Pi entries; add temporary HOME/ANJIR_HOME/bootstrap isolation and explicit ANJIR_PI_HOME, not live home probing. |
| `pi-tip/tests/test_pi_adapter.py` p01–p08,p14,p15; `tests/test_send.py:test_pi_delivery_through_send` (dependencies) | Fake facts/event roots remain isolated; record contract/rotation/offset/liveness/send state assertions stay. New paths tests cover default under different ANJIR_HOME/bootstrap, not weakening PI1 tests. |
| `pi-tip/tests/test_pi_register.py` p09–p13 (touch fixtures if required) | Seed config DB before binding, retain p09 bind, p10 on_bind, p11 identity order, p12 marker, **p13 views including unreadable facts alive=?**. Defaults may require explicit project selection in fixtures; preserve all substantive Pi assertions. |
| `pi-tip/tests/test_adapters.py`, `tests/test_sessions.py`, `tests/test_protocol.py`, `tests/test_cli.py`, `tests/test_api.py`, `tests/test_views.py` (dependencies/fixture touches) | Preserve Pi adapter map/facade identity, registration schemas, frozen inventories and identity/dispatch views. Roster-file fixture seeding becomes explicit config seeding, never marker weakening. |
| `pi-tip/testdata/import_surface.txt`, `scripts/verify_frozen_items.py`, PI1 owner-map additions (dependencies) | Existing aliases and frozen scanner/inventory names unchanged; no retarget/removal. |
| `pi-tip/docs/specs/2026-10-15-anjir-pi1-design.md`, `docs/plans/2026-10-15-anjir-pi1.md` Task6, PI1 install/release notes (dependencies) | No contract edit. SO2a docs add the Pi root exception rather than revising PI1's root or adding bootstrap support in TypeScript. Per-install live QA still belongs to PI1. |

All paths touched by PI1 are covered by this inventory; SO2a's new files are not retroactive PI1 duties.
If the merged PI1 changes a listed contract, stop and ask PM via Open questions in a revision rather than
silently changing it. Existing PI1 live/hands-on obligations are not claimed tested here and need no live
sessions for SO2a's isolated regression acceptance.

## 5. Requirements

- **R1** Implement the bootstrap/path precedence, validation, served-sibling exception and shell bridge in §3.1; portable second-host locations and inspect-only external paths.
- **R2** Implement separate config schema/version/read validation, readonly errors, serialized idempotent migration, bounded transactions and failure cleanup in §3.2/§3.4.
- **R3** Ship immutable ordered versioned defaults and preserve overrides across release changes as §3.3; retire sample-copy distribution.
- **R4** Import both roster forms exactly, including every legacy actor and all fields/IDs, skip handling and force/idempotence in §3.4; no runtime roster content read afterwards.
- **R5** Preserve effective selection/value/hash/display semantics and old operational provenance, with precise pending-state migration compatibility in §3.4/§3.6.
- **R6** Deliver portable directory codec/export/import with complete validation, byte-exact persona, order/base roundtrip, atomic upsert/replace and second-host equivalence in §3.5.
- **R7** Implement all CLI grammars/output/errors, show provenance and diff/rm/reset semantics as §3.5; no prompts or stdin editing surface.
- **R8** Enforce terminal-only explicit writes with PI1 by_user_allowed, API config_show READ only, and fixed state→config write-lock order/removal/referrer guards.
- **R9** Surface configuration and bootstrap findings in existing doctor without duplicating occupancy findings or implementing FH1, as §3.6.
- **R10** Keep every PI1 contract and regression in §4 valid; preserve Pi facts root/ANJIR_PI_HOME, marker authority and session views.
- **R11** Implement foundation/process/README/release/roadmap amendments in §3.7 with deferred ownership intact; use minor release tooling, not handwritten version blocks.
- **R12** Preserve the merged 805-method baseline and frozen surfaces, add exactly 30 named methods, and gate expected 835 with no baseline identifier removal/skip; record reviewed baseline fixture adjustments.

## 6. Acceptance criteria

Future implementation/QA obligations, **not tests run by this author**. Each named `FILE:METHOD` means
`python3 -B -m unittest discover -s tests -t tests -p FILE -k METHOD < /dev/null`, run from implementation root
with the supported managed interpreter on PATH, exit0 and **exactly one discovered method**, subtests allowed.
All fixtures use temporary HOME/ANJIR_HOME/ANJIR_PI_HOME; set bootstrap under fixture HOME; no live state. Keep
short socket roots in PI1 tests and existing platform skip policy; do not replace Pi with a fake for liveness.
The 30 new methods are in test_paths_so2a.py (q01–q06), test_config_so2a.py (q07–q24),
test_config_cli_so2a.py (q25–q30). Existing tests may need revised fixture setup, not deletion of their properties.

- **AC1** (R1) `test_paths_so2a.py:test_q01_precedence`: temporary HOME, absent/bootstrap/env home; assert all store/integration defaults and precedence, ANJIR_DB overriding state, config sibling for explicit custom filename despite ambient override, in-memory no config path. Paths create no files.
- **AC2** (R1) `test_paths_so2a.py:test_q02_validation`: unknown top/nested key, stores.config, missing/bool/2 schema, unreadable/malformed file, relative/empty/type/NUL/CR/LF paths and invalid env overrides exit2 naming key/file/variable; invalid lower-precedence bootstrap still errors. Edit bootstrap between calls and observe new value. Writable startup records one bootstrap_read per distinct
valid byte hash/path, never the content; repeat/read-only/missing bootstrap adds none.
- **AC3** (R1, R10) `test_paths_so2a.py:test_q03_pi_root`: ANJIR_HOME and bootstrap point to different temporary roots; adapter default remains HOME/.anjir/pi/id and extension source retains its same root expression. Explicit and empty ANJIR_PI_HOME retain PI1 behavior; no bootstrap read by pi_home. Assert facts/log derivation from native ID alone.
- **AC4** (R1) `test_paths_so2a.py:test_q04_install_wrapper`: subprocess paths bridge argument/error/output contract and render-only installer under temporary HOME; rendered wrapper selects bootstrap/env venv, resolved home/bin and state marker, spaces handled, unsupported characters rejected before writes; missing managed/bridge interpreter cases preserve bare-gate/hook skip and ordinary exit2, no guessed-path marker. Broken venv with `:memory:` or otherwise unresolvable state creates no marker; read-only destination remains best-effort skip. No installs/network.
- **AC5** (R1) `test_paths_so2a.py:test_q05_consumers`: inject bootstrap Claude/Codex roots and supplied env into context, adapters, handoffs and refresh command generation, assert all use resolved roots; doctor venv agrees with wrapper. Project outbox/delivery/project selection stay project-relative. Structural source scan allows the sanctioned Python Pi fallback only in paths.pi_home, verifies _pi_dir delegates to it without an independent literal, and allows the unchanged TypeScript PI1 root; rejects all other installation literal fallbacks outside paths.
- **AC6** (R1, R6) `test_paths_so2a.py:test_q06_second_host`: two temporary HOME roots with different bootstrap/state paths; export user data from first/import into second with same defaults/selection gives same hash and no first-host path in exported files. Each state file reads its own sibling store even under misleading ANJIR_DB.
- **AC7** (R2) `test_config_so2a.py:test_q07_schema_once`: two real subprocesses first-open same sibling after barrier; version1, exact schema/constraints, one schema_migrated and one roster outcome, no partial/duplicate rows or uncaught locked errors; repeated open leaves events/rows unchanged. A second served state file in the same directory shares this config and imports nothing. Bound subprocesses to 15s.
- **AC8** (R2) `test_config_so2a.py:test_q08_migration_rollback`: inject errors between schema/import/version/commit, verify no partial committed entities, safe retry; kill subprocess before commit and after commit, retry once-only; new future-version DB rejected unchanged. No state safety-copy rule weakened.
- **AC9** (R2, R5) `test_config_so2a.py:test_q09_readonly`: readonly served state missing/old config exits2 with fix and creates nothing even if directory writable; valid config reads without writes; exercise WAL access fallback and ordinary busy error, gate returns0 not-gating on missing migration; raw readonly sqlite connection also cannot lazily initialize. In-memory effective empty/no disk files.
- **AC10** (R2) `test_config_so2a.py:test_q10_invalid_store`: invalid JSON, wrong type/field/model/ID, duplicate ordinal, dangling reference, invalid legacy relationship, future schema and invalid shipped default each fail with layer/entity/field; never silently empty roster/default fallback; read changes no bytes.
- **AC11** (R3) `test_config_so2a.py:test_q11_defaults`: fresh store has ten specified seats/order, no actors/team, no copied user entities, profile/expertise/display fields preserved from source inventory; defaults load from unrelated cwd. Session takes default seat; headless no-actor refusal remains explicit, no fake model synthesized.
- **AC12** (R3, R7) `test_config_so2a.py:test_q12_upgrade_override`: simulated defaults version/body change/drop, full user body/base remains, unoverridden default changes, doctor reports changed/dropped base; diff exact JSON bodies, reset reveals current default, dropped default requires rm; shipped default bytes never written.
- **AC13** (R4) `test_config_so2a.py:test_q13_live_roster`: copy supplied live-roster fixture into temporary served sibling before first open; assert twelve user seats, twelve legacy actors (including headless), exact seat IDs/nicknames/personas/all fields/order/team, null models, bases on default collisions and unchanged source SHA. No guessed explicit models or nickname deduplication.
- **AC14** (R4) `test_config_so2a.py:test_q14_mixed_roster`: explicit ordered actors, same-model actors, empty list, mixed-case/dotted legacy ID and two equal nicknames/personas import exactly; legacy collision rejects whole source, no partial rows. Explicit parser validation and ignored top-level keys match first cut.
- **AC15** (R4, R9) `test_config_so2a.py:test_q15_skip_retirement`: malformed/unreadable source yields version1/no user rows/defaults, one skipped event and stderr line including hook open, command succeeds; absent has absent event/no warning; edit/delete retired file and effective/hash do not change, instrument content open to prove no runtime read (including doctor/standup/recorder).
- **AC16** (R4, R7) `test_config_so2a.py:test_q16_import_roster_force`: skipped/absent retry succeeds without force, successful retry refuses without force; repeated forced import stable IDs/ordinals, equal IDs overwritten, unrelated rows retained; invalid/missing source exits2/no row/event change; source bytes unchanged. Default PATH is the requesting connection's sibling roster.toml, including for a second state filename sharing config.db.
- **AC17** (R5) `test_config_so2a.py:test_q17_effective_selection_hash`: independent canonical hash, project pointer latest/stale/gone/invalid, unknown IDs ignored, explicit actor filtering/order and legacy exception, empty list no fallback. Metadata/team/version/path changes not hashed; value/list changes hashed. No suffix; display fallback four cases and legacy persona preserved.
- **AC18** (R4, R5) `test_config_so2a.py:test_q18_pending_state_migration`: fixtures state0 and pending1 with valid/invalid/absent roster; safety copy precedes any old state change, only validated imported S migrates (new default-name handles stay unchanged), skip/absent S empty completes2 with documented counts, manual later import no remigration; existing2 unchanged/provenance intact. Readonly pending1 refused without roster read.
- **AC19** (R6) `test_config_so2a.py:test_q19_codec_roundtrip`: full user layer including legacy dotted ID, quoted seat keys, bases, explicit actor Unicode persona with delimiters/trailing newlines, null/empty optional values and custom order export/import exactly; directory contains only permitted files, no paths/events/timestamps; same defaults/selection hash equal.
- **AC20** (R6) `test_config_so2a.py:test_q20_codec_reject`: unknown/duplicate/missing files/fields/manifest IDs, symlink, nested actors, invalid UTF8, filename mismatch, wrong frontmatter/model/ref all reject whole import with unchanged rows/events; export nonempty destination refuses without overwrite and injected export cleanup failure names retained file.
- **AC21** (R6, R8) `test_config_so2a.py:test_q21_replace_transaction`: upsert retains unrelated rows, replace removes absent rows, validates entire post-change graph, rolls back whole batch on last bad entity or injected commit failure; equal-value imports record one event/count contract, base/order metadata deterministic.
- **AC22** (R7, R8) `test_config_so2a.py:test_q22_remove_reset_guards`: remove referenced actor refuses sorted seats; remove disappearing seat with active occupancy/open handover/open seat handoff in different projects refuses addresses; default-only rm/reset and pure-user reset fail; deleting override to reveal valid default succeeds, no ledger/provenance rewrite.
- **AC23** (R8) `test_config_so2a.py:test_q23_concurrent_removal`: real subprocess writer/bind barrier proves state→config lock ordering: accepted bind prevents removal, completed removal prevents subsequent take; config import replaces/removes under same guards; no deadlock and exhaustion returns2 naming config/state file, no partial writes. Bound child processes to 15s.
- **AC24** (R9) `test_config_so2a.py:test_q24_doctor`: every specified finding appears sorted via actual doctor output next to occupancy findings with no duplicates: occupancy retains active actor/seat/model/empty-list/collision/run/provenance/origin/copy and `_context_pointer_findings` (transcript-missing, run-log-missing, absolute harness-ref-missing); seat-handoff pointers stay there without a new missing finding, while config owns only project-selection/project-file pointers. Warning-only exit0 and no mutation; skipped import fix, stat-only retired file, changed/dropped defaults, ignored IDs/pointers and bootstrap failure with explicit connection. Invalid bootstrap before connect yields doctor exit2 diagnostic, not a different DB report.
- **AC25** (R7) `test_config_cli_so2a.py:test_q25_show_outputs`: exact text/JSON show source layers/base/selection/ignored/hash, canonical body and order; project CLI selection through resolve_project, malformed project exits2. No current retired-file errors injected into wire results.
- **AC26** (R7, R6) `test_config_cli_so2a.py:test_q26_command_matrix`: actual parser/dispatch all seven commands, paths/flags, success lines/counts, diff JSON/exit0 even changed, all missing/bad/precondition arguments exit2 stderr/no stdout; no stdin read/prompt. Import/export/read-only commands exercised under temporary homes. For each read arm (show/export/diff), missing and version0 config initialize on a writable open regardless of caller authority, including harness sessions; writable means not a read-only connection, with no terminal requirement. For each write arm (import/rm/reset/import-roster), authority refusal precedes connection/initialization; an authorized terminal caller then initializes on a writable path. For either group, read-only readiness exits2 with the exact §3.2 fix and no writes.
- **AC27** (R8, R10) `test_config_cli_so2a.py:test_q27_authority`: each explicit write under non-TTY and each PI1 HARNESS_ENV_MARKERS value including PI_SESSION_ID refuses before input file read or store initialization, and core helper independently refuses bypass attempt; TTY/no marker succeeds. Read show/export/diff allowed, explicitly including a harness session exporting all user personas to its chosen directory without configuration mutation; no force authority bypass.
- **AC28** (R8, R10) `test_config_cli_so2a.py:test_q28_api`: config_show registry/schema, session Pi/Claude/Codex recorded project, terminal/agent/unknown null project, no cwd fallback; in-process and HTTP read result agrees, no stdout/process/adapters, errors not swallowed, no config write operation and HTTP write policy403 retained.
- **AC29** (R10, R5) `test_config_cli_so2a.py:test_q29_pi_regression`: config-backed Pi seat takes through register_pi/on_bind, keep explicit/unflagged register order and caller identity order, status/roster/whoami model/actor/seat/liveness including alive=?, delivery states log unchanged; with temporary alternative ANJIR_HOME/bootstrap and default/explicit PI root. Retain PI1 p13 views assertions, not just a fake adapter success.
- **AC30** (R12, R10) `test_config_cli_so2a.py:test_q30_surface_isolation`: frozen verification command exits0/OK, existing public aliases/PI owner map unchanged, all tests isolate HOME/ANJIR_HOME/bootstrap/PI root, source audit finds no production runtime roster-content read outside codec import; effective remains sole production seat/actor source.
- **AC31** (R11) Read `docs/specs/2026-09-25-anjir-foundation-design.md` against §3.7: AD2/AD8/User config/snapshot note amended, revision references SO2a, external ownership preserved, no claim UI CRUD already shipped.
- **AC32** (R11) Read `docs/process.md` §2.21 against §3.7: both former roster.example.toml pointers refer to effective co-pm configuration; triggers/authority otherwise unchanged.
- **AC33** (R3, R11, R12) Read `README.md` against §3.3/§3.7: no sample-copy install, documents all seven commands/bootstrap/system-Python prerequisite/second host/Pi exception/skipped import/default actorless behavior. Verify `docs/reference.md:22` guidance and `README.md:175` file-table pointer rewritten to defaults/config commands. Both `tests/test_roster.py` `TestRosterExample` identifiers remain discovered and pass as defaults assertions (ten-seat/profile/content properties retained; team assertion now no default team); `tests/test_config.py:377-386` example parse replaced with defaults/explicit-actor fixture assertions retaining expertise/model/persona coverage. Apply to the merged PI1 copies of these sites; no method-count change. `test ! -e roster.example.toml < /dev/null` exits0; read `anjirlib/defaults/manifest.toml` against §3.3 and selected release version.
- **AC34** (R11) Read `CHANGELOG.md` against §3.7, and `docs/roadmap.md` rows SO2a/SO2b/FA/FH1/FH3/P2 and backlog24 against §1 dispositions; PM release record shows `scripts/release.sh VERSION SO2a` exit0 at next minor, no unauthorized merge/tag claim.
- **AC35** (R10, R12) Run existing `python3 -B -m unittest discover -s tests -t tests -p 'test_pi*.py' < /dev/null`, PI1 named send integration and adapter facade-identity tests, plus `python3 -B scripts/verify_frozen_items.py < /dev/null`: all pass, none zero-test; existing 16 PI1 methods remain discovered, no weakened identity/liveness/view assertions. Read `pi-extension/anjir.ts` against §4: unchanged root/protocol/TUI guard/only-register contract, no bootstrap parser.
- **AC36** (R12) PM `sh scripts/gate.sh so2a <scratch> <ref> 835 < /dev/null` on implementation reports Ran835/OK (adjust only for a recorded different PI1 merge baseline). Unittest discovery comparison retains all 805 base identifiers without skip/removal and adds exactly the 30 named methods, not text counts. Record every baseline fixture/assertion adjustment with spec section; no unrelated behavioral weakening. Author runs only traceability, not the whole suite.

## 7. Assumptions, open questions and author checks

Assumptions to verify, not claims of observed behavior: the shell bridge's chosen system Python exists on target
hosts (AC4 and installation prerequisite); new lock-order/migration-kill behavior (AC7/8/23); portable text byte
roundtrip (AC19). SQLite mode=ro/immutable behavior follows existing reader convention and must be tested (AC9).
No implementation mechanism or test result for the new code is claimed by read-only code exploration.

Open questions needing user/PM: **none for this proposed design**. No PI1 contract change is selected.
PI1 merge readiness/exact release number and approval to install on a real second host remain PM/user execution
inputs, not unresolved interface designs. Deferred SO2b/FA/P2/FH items remain with their named roadmap owners.

Alternatives considered: keep file authority plus DB mirror (reject: two runtime sources and no retirement);
put config tables in state (reject: different recovery goals); separate config directory (historical rev1.2,
reject under C8 isolation); relocate Pi root with bootstrap (reject: extension writer cannot follow and C7
forbids changing PI1). Selected separate served sibling with read-only release defaults and one effective seam.

Manual self-review completed: placeholder scan, internal consistency, scope and ambiguity checks per supplied
brainstorming text. Fixed design distinctions explicitly: legacy null-model exception versus required explicit
models; defaults versus migration S; skipped import versus current roster_error; config write authority versus
automatic maintenance; state/config lock order; Python/bootstrap shell dependency; PI facts root exception;
portable order/base/persona representation; default reveal versus actual removal. No implementation code written.
Manual traceability: R1→AC1–6; R2→AC7–10; R3→AC11/12/33; R4→AC13–16/18; R5→AC9/17/18/29;
R6→AC6/19–21/26; R7→AC12/16/22/25/26; R8→AC21–23/27/28; R9→AC15/24;
R10→AC3/27–30/35; R11→AC31–34; R12→AC30/33/35/36. All requirements have executable or named-file acceptance.
Automated traceability: `~/.anjir/venv/bin/python -B scripts/traceability.py
docs/specs/2026-10-16-anjir-so2a-design.md < /dev/null` accepted a spec alone, exit **0**,
`OK: 12 requirements, 36 criteria`; revision-2 output `.devrun/so2/facts/spec-2/traceability.txt`.
Revision-2 self-review and manual traceability were rerun; results, six-finding verification and unchanged
30-method arithmetic are recorded in `.devrun/so2/facts/spec-2/review.md`.
Revision-3 self-review and manual traceability were rerun for BA2 finding 7; results are recorded in
`.devrun/so2/facts/spec-3/review.md`; automated traceability again exits **0**, `OK: 12 requirements, 36 criteria`
(output `.devrun/so2/facts/spec-3/traceability.txt`).
The executable was invoked only as expressly requested in the brief; no live home/session file was inspected.
Whole-suite baseline was supplied (789/805 OK) and was not rerun.

### Revision table

| Revision | Finding | Section changed | Evidence |
| --- | --- | --- | --- |
| 2 | BA1 #1 accepted: sanctioned Pi fallback/delegation explicit | §3.1, AC5 | PI1 adapters.py:95-97 and pi-extension/anjir.ts:27-28; C7; pm answers #1; spec-2/cited-facts.txt |
| 2 | BA1 #2 accepted with factual correction: retain context diagnostics; seat-handoff missing finding does not exist | §3.6, AC24 | occupancy.py:860-895,995: labels exclude seat-handoff, emitted kinds are transcript-missing/run-log-missing/harness-ref-missing, not generic context-pointer-missing; keep pointer read model, add no finding; pm answers #2; spec-2/cited-facts.txt |
| 2 | BA1 #3 accepted: any caller may export user personas | §3.5, AC27 | C5; §3.5 read/export model and §3.6 config_show; PI1 protocol.py:23-32; pm answers #3 |
| 2 | BA1 #4 accepted: command readiness and shared-store import explicit | §3.2, §3.5, AC7/16/26 | §3.2/§3.4 served-sibling/version1 rules; roster.py:146-152; db.py:338-375; pm answers #4; spec-2/review.md |
| 2 | BA1 #5 accepted: all cited retirement pointers and test conversions named, count unchanged | §3.7, AC33, §7 | reference.md:22; README.md:175; tests/test_roster.py:441-459 and tests/test_config.py:377-386 (also PI1 copies); pm answers #5; spec-2/cited-facts.txt |
| 2 | BA1 #6 accepted: no marker without resolvable file-backed state | §3.1, AC4 | scripts/anjir-wrapper.sh:12-13 best-effort/read-only skip; §3.1 :memory: exception; pm answers #6; spec-2/cited-facts.txt |
| 3 | BA2 #7 accepted: read readiness uses writable-open capability regardless of authority; terminal authorization applies only to explicit writes | §3.5, AC26, §7 (check results); revision header | §3.4 writable command/hook rule and AC27 read permission; docs/evidence/so2/ba-2-pm-answers.md #7; spec-3/cited-facts.txt, spec-3/review.md, spec-3/traceability.txt |
