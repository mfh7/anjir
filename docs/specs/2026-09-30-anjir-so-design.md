# SO — Seat/Occupancy

Status: proposed
Revision: 2.1
Design note: `docs/intent/so.md`, Revision 6, note review `OK`; reviewed SHA-256
`271827e3fd783863343ae85aafb021abdbce430edad39b36b51b6544d94fbd5b` (recomputed in this copy).
Sources: `docs/intent/seat-occupancy.md` (including the user's words of 2026-10-11),
`docs/decisions.md` (later rows win), and `.devrun/so/facts/note-review-round5-report.md`
(both minor findings bind this specification). Revision 1.2 is reused where the note retains it;
its configuration-store and headless-without-Actor decisions are superseded.
Method: superpowers 6.4.2 `brainstorming`, supplied copy
`.devrun/so/facts/superpowers-6.4.2/brainstorming/SKILL.md`, sections After the Design,
Spec Self-Review, Design for isolation and clarity, Working in existing codebases;
`docs/process.md` §2.1, §2.6, §2.9, §2.12, §2.13. Headless: no questions, user gate or commit.
Scope boundary: SO first cut through a ready PR; no merge. This specification changes no process file.
This copy is a detached export of branch `so` at `efa2713`, with no Git history.
Version class: **minor**, for new CLI options/restore, API fields and an operational schema migration.
Baseline evidence supplied by the PM: fresh clone at `8cc9f9e`, Python 3.12.14,
`python3 -m unittest discover -s tests -t tests` → `Ran 723 tests in 106.106s`, `OK`.
Author's interpreter for every Python command: `~/.anjir/venv/bin/python` (3.12.14).
Author discovery only, no suite execution: `unittest.TestLoader().discover('tests', top_level_dir='tests')`
→ `discovered baseline methods: 723`. The historical `647` and text counts are not this baseline.

### In plain words

anjir can work on several projects at the same time on one machine. Each project has its own team
seats (its own project manager, analyst, reviewers, developers), and nothing of one project reaches
another: messages, review verdicts, blocks, handovers and handoff notes stay inside the project.
A seat is no longer the name of a chat session; a session sits in a seat and can leave it without
losing the seat's open work. Every piece of work in a team seat records who did it: a character
with a fixed model, also for background runs in a team seat. A run under a name that is not a
seat of the team file records no character and says so. Before anjir changes its stored data
it makes a copy that can be put back. The team definitions stay in today's text file; moving them
into a configuration database with an editing screen is the second cut.

The team file of today keeps working unchanged after the upgrade. Once the file lists characters
with models, a background run on a model that no character of that seat has is refused until a
line is added to the file, or the refused run is started with a stated reason (`--override REASON`):
it then runs **in a team seat and records no character**. The user approved this refusal on
2026-10-11 at 20:17 WIB. A copy of a project (a fork or a template) counts as the same
project until it gets its own project name. anjir warns only when a project has a project name
file and anjir sees that name with two different remote addresses. A copy without that file or
without a remote address is not told apart from the original and gets no warning.

## 1. Outcome and invariants

Who an agent is (actor), in which capacity it acts (seat), and which runtime and model act for it
now become separate records. Seat and actor definitions are entries of `roster.toml`; seat
contexts, session occupancies and seat state are operational state in `state.db`, keyed by project.
`pm` in project A and `pm` in project B are independent seat contexts sharing a definition. Messages,
verdicts, blocks, handoffs, handovers and profiles attach to the context; they survive a change of
session without crossing projects. One actor may occupy seats in several projects at once. Session
occupancies are new rows; run occupancies are the existing `seat_runs` rows with three new columns.

Terms (one meaning each):

- **Seat definition:** an installation-global `roster.toml` seat entry, with expertise and ordered actors.
- **Actor:** a character entry `[actors.<id>]`, bound to one model; multiple actors may share a model.
  A legacy actor is the explicit transition exception of §3.2, not a model-bound character.
- **Project:** `project_id` (§3.4). Equal, non-null ids mean the same project.
- **Seat address:** `<seat>@<project_id>`, the context of a seat in one project.
- **Runtime:** a live session (`sessions`) or a recorded headless run (`seat_runs`).
- **Handle:** `sessions.name`, naming a session, never a seat for a newly created handle.
- **Party key:** a seat address when a session acts in a seat, otherwise its handle.
- **Occupancy:** a session-only `occupancies` row, with optional actor and model, over a time span.
- **Effective configuration:** `config.effective(conn, project_id)` (§3.2).
- **Installation seats:** every seat of the roster beside the served connection's database.

Invariants:

1. A project-scoped send requires sender, every recipient and conversation to share one **non-null**
   project. D12 replaces the current three-null equality gap. An explicitly cross-project conversation
   retains its bypass; `adopt` and `gate` project comparisons are not changed.
2. A seat address names one project. A bare seat name resolves only in the caller's project.
3. Ledger name columns hold party keys, except `handovers.from_name`, `to_name`, `backup` and
   `handover_notices.recipient`, which hold session handles. `accepted_by` remains a native id.
   Seat state follows its address across a handover without row rewriting.
4. A session holds at most one active occupancy. No run row is inserted into `occupancies`.
5. An active occupancy's project equals its session's project; a breaking bind ends it.
6. A seated session has one party key: its address, even when input names its handle. Exception:
   `handover --to` and `--backup` take handles unchanged.
7. No schema uniqueness constraint on active occupancies per seat address. One function owns the
   carried-over live-session check; runs remain unchecked. Single/pool is SO2, not a new global rule.
8. Session name lookups go through `sessions`; no other module queries `sessions WHERE name` directly.
9. Frozen inventories and scanners of `docs/process.md` §2.8 are unchanged; only owner-map updates apply.
10. anjir never writes `roster.toml`. `state.db` stores no configuration copy: only its hash and a
    project-file path pointer. Roster reading at runtime is intentional; old invariant 11 is removed.
11. Before any first schema/column/seat change of an existing version-0 ledger, a complete safety copy
    exists. Roster validity cannot gate that copy or schema step.

Accepted in this cut (limits, not future promises):

- Legacy actors match all models. Model binding starts when the user lists model-bound actors.
- A session may receive the first actor's persona while its model is unknown, then be recorded under
  another actor after a bind. No persona is delivered again then; SO2 owns persona format/redelivery.
- Unknown session model keeps the first actor indefinitely; a known model with no match leaves no
  actor but never refuses the session its seat. A non-team run has no actor with an explicit warning.
- Existing run rows retain null actor/address/harness_ref; there is no inferred backfill or capture.
- Fork/template identity is manual; the origin warning has only the narrow coverage of §3.4.
- A crash after a complete pre-SO copy but before commit can leave a second complete copy on retry.
- Restore cannot retain a write made between its replacement copy and its restore write; it warns
  before starting. Existing readers are allowed, and checkpoint completion can wait for their end.
- A combined view across projects is not in this cut: office view after FA. One ledger retains every
  project, so it stays possible. Actor context is pointers and seat handoffs, not a memory store.

## 2. Ownership and boundaries

The component/failure model is honest configuration mistakes, concurrent sessions/writers, model
discovery, interrupted migration and restore, and accidental cross-project routing. Sources:
the user's mandatory scenario, note D1-D14 and the note's two §2.2 component reviews. SO does not
add a malicious-agent security boundary, new authority to edit configuration, or automatic fork detection.

| Unit | Responsibility and interface | Dependencies / consumers |
| --- | --- | --- |
| `anjirlib/core/config.py` (new) | Only public read `effective(conn, project_id)`; roster-backed selection/hash | `roster` parsing; `projects` pointer; every seat/actor consumer |
| `anjirlib/core/roster.py` | Parse/validate new and legacy roster; display/read operations | keeps `load_roster(path=None)` and `roster_path()`; SO consumers use an explicit served path through `effective` |
| `anjirlib/core/occupancy.py` (new) | Session occupancy, party resolution, actor selection/normalization, profile delivery, migration, diagnostic findings | `db`, `config`, call-time `sessions`/adapters; no facade/API import |
| `anjirlib/core/sessions.py` | Project identity/pointers, centralized lookup/party view, bind callback | call-time `occupancy.on_bind`; existing adapter seams |
| `anjirlib/core/db.py` | Schema, version-0 snapshot/schema step, restore, transaction and checkpoint helpers | SQLite; no config store; call-time seat migration at version 1 |
| `anjirlib/core/seat_runs.py` | Pure validation/guard/row rules; extra nullable fields | no process launch, no new independence rule |
| `anjirlib/core/seat_recorder.py` | Resolve project, actor and address; bounded run launch and harness_ref input | effective config, actor selector, existing row/child recorder |
| `anjirlib/cli/main.py`, `anjirlib/core/views.py` | CLI arguments, rendering and selected-project views | shared core interfaces, no second config source |
| `send`, `notices`, `handover`, `handoffs`, `outbox`, `identity`, API operations | Replace direct name lookup, use party addresses/provenance; retain seams | `sessions`, `occupancy`, served connection |

`roster.example.toml` stays and gains actors/expertise examples. SO also owns the focused tests,
owner-map change and release records. No `paths.py`, `anjirlib/defaults/`, `config.db`, foundation
amendment, `anjir config`, `anjir run start/end`, or `docs/process.md` edit belongs to this cut.

Not in this cut: **SO2** owns bootstrap/store locations, product defaults, config.db, import/export
and configuration CLI, AD2/AD8, UI CRUD, extended actor fields (description/tags/workspace/avatar/can_ask),
persona format, single/pool and Rooms actor referent. **FH1** owns the health report and backup rotation;
SO merely contributes diagnostic findings. **FH2** owns occupancy archive/GC. **M0** is not a dependency.
Price table/billing modes stay in the ordered FA backlog for the first slice that computes seat-run cost.

Ownership input was rerun with `~/.anjir/venv/bin/python -B scripts/ownership.py --root . _send_profile _seat_of`:
the output equals `ownership-rev2.txt` (exit 0), stored as `ownership-author-rev2.txt`.
Definition `_send_profile`: `anjirlib/cli/main.py:373`; facade re-export `anjir.py:53`, callback binding
`anjir.py:291`, dispatch `anjirlib/cli/main.py:690` and `anjirlib/cli/main.py:704`, API patch
`tests/test_api.py:296`. It moves by identity to `occupancy.send_profile`; owner map changes from
`cli_main` (`tests/support.py:121`) to `occupancy`. Update the F13 ownership assertions, not frozen
scanner inputs. `_seat_of` stays at `anjirlib/core/handoffs.py:178`, owner `handoffs`
(`tests/support.py:118`); its patch target stays `tests/test_handoffs.py:17`.
The AST report's callers are references, not every indirect call: the handover callback is
`anjirlib/core/handover.py:43`, invoked at `anjirlib/core/handover.py:425`.

## 3. Design

Unless explicitly labelled evidence, this section states **required future behavior**, not proof
that SO is implemented. Mechanisms without a run in this copy are labelled assumptions to verify.

### 3.1 Not in this cut

Revision 1.2 bootstrap and store locations move to SO2. The served state path keeps the existing
`db_path` override; there is no new ANJIR_HOME or bootstrap layer in SO.

### 3.2 Roster-backed effective configuration (D1-D3)

`effective(conn, project_id)` is the only production read of seats/actors. It uses the directory of
`roster._served_db_filename(conn)` (`anjirlib/core/roster.py:98`), never the environment-derived
`roster_path()` for this connection. A connection without a main filename has no roster/seats/actors.
Probe E2 confirms the served filename and empty in-memory filename. `load_roster()` keeps its name,
path argument and `roster_path()`; the parser must not recurse into `effective`.

Roster schema:

- `[actors.<id>]`: id `^[a-z][a-z0-9-]{1,31}$`; required `name` (non-empty printable string,
  at most 60 characters), required `model` (one string matching the recorder model-id grammar
  `^[A-Za-z0-9][A-Za-z0-9_.:/@+-]{0,99}$`, excluding case-insensitive `auto`), optional `persona`
  (opaque text, absent means empty). Reject unknown fields. Expertise is not an Actor field.
- `[seats.<id>]`: existing seat-id grammar; `position` required non-empty string; `duties`,
  `profile`, `character` optional strings; `nickname` optional non-empty string when `actors` exists,
  required otherwise. `expertise` optional list of strings (absent = empty), `actors` optional
  ordered list of actor ids. Reject unknown seat fields and unknown actor references. Duplicate ids
  in one list are rejected to keep ordering/default selection unambiguous. Multiple actors may use
  the same model. Empty `actors=[]` is valid, distinct from absent `actors`.
- A seat **without** `actors` gets one legacy actor: id exactly its seat id, name = nickname,
  persona = character or empty, model = null, matching every model. No lowercasing or D2 id validation
  applies to that id. Reject an explicit actor id equal to a legacy seat id (exact string collision).
  A seat **with** `actors`, including an empty list, never gains a legacy fallback.
- `[team] name` keeps its existing optional printable, trimmed, non-empty, 40-character rule.
  Unknown top-level keys remain ignored for compatibility; field validation is per seat/actor,
  not a claim that arbitrary keys cannot exist anywhere in TOML (corrected F36).

The raw parser raises `RosterError` with error code 2; diagnostics name path, entity and field.
Production `effective` catches this and unreadable-file `OSError`, returning empty seats/actors
and `roster_error` instead of blocking a command/hook at any schema version. This closes the old
narrow parser catch (`anjirlib/core/roster.py:28`). Missing file gives empty configuration without
an error. Commands report an invalid roster once per process (recorder uses its specific gap
line); hooks suppress that warning. The extra deferred-migration wording applies only at version1.
Invalid roster does not prevent plain-name operation or migration step 0→1 (§3.13).

Project keys: `schema=1`, `id`, optional `name` (string ≤60 characters), `seats` and `actors`
(lists of ids, absent = all). Reject other keys/types via §3.4 errors. Unknown selection ids are
ignored and listed by doctor, not parser errors (one tracked file can serve different installations).
For every selected seat, effective actors preserve its roster order after filtering **explicit**
actor ids by the project's actor selection. Legacy actors are never filtered. An emptied list
means no actor: session none, run no-actor; doctor reports it. No implicit fallback.

Project lookup retains the path-pointer design:

```sql
CREATE TABLE IF NOT EXISTS projects(
  project_id TEXT PRIMARY KEY, file TEXT, seen_at REAL NOT NULL, origin TEXT);
```

`sessions.resolve_project(conn, cwd)` returns the §3.4 id and, on a writable connection, updates
file (absolute counted project file, else null) and seen_at; origin follows §3.4. Callers resolving
a cwd use it: binds, recorder (cwd then log-directory fallback), handoff write/list, gate, views,
doctor. The gate's read-only path never writes. API callers use the caller's recorded project, not cwd.
`effective` reads selection only if the pointer file still parses with the same id; stale, gone or
invalid pointer means no selection and a doctor finding. `None` means no selection, not a project.
Two checkouts with one id and different selections share the latest resolved pointer (ceiling d).

Output: `{seats, actors, team, ignored, hash, roster_error}`; roster_error is null or diagnostic
text, and is excluded from the hash. Seat values contain position/duties/profile/character/
nickname/expertise/actors; actors map includes selected explicit and selected seats' legacy actors;
`ignored` lists `{kind,id}` unknown selection entries. `team` is display metadata. Hash = first 16
hex characters of SHA-256 of UTF-8 canonical JSON of `{seats,actors}` (`sort_keys=True`,
`separators=(',', ':')`, `ensure_ascii=False`); nulls explicit, list order retained, **no version suffix**.
Hash excludes display-time nickname fallback, path, timestamp, ignored ids and team label.

Nickname display at every CLI/view/API seat display: roster nickname when present; otherwise the
active occupancy actor's name; otherwise the first effective actor's name; otherwise the seat id.
It is always a string. Persona/character is the occupancy actor's persona when it has an actor;
without an actor it is absent in delivered profiles. See §3.10 and §3.12.

### 3.3 Not in this cut

Revision 1.2 foundation AD2/AD8 and user-config text amendments move to SO2. No second store or
configuration write API is introduced now.

### 3.4 Project identity (D9)

The following is the retained identity contract, not a claim that this export already implements it.
**Assumptions to verify, G1:** Git's index/top-level/common-directory and root-commit commands below
identify the intended checkout, tracked file and linked worktree on supported Git installations. This
export has no history; no Git fixture was written here. `test_t11_project_git_matrix` must execute every
Git command below in QA's disposable fixture. The fork/worktree ceilings are part of the product contract.

`sessions.project_id(cwd)` resolves, in order:

1. Inside a git working tree T (`git -C cwd rev-parse --show-toplevel`): the nearest `.anjir/project.toml` in
   `cwd` or an ancestor up to T. It counts only when it is in T's git index (`git -C T ls-files --error-unmatch
   <path>`); otherwise exit 2 `<path> is not in the git index; git add and commit it so every clone and worktree
   shares one project id (when .anjir/ is ignored, un-ignore it with !.anjir/project.toml)`. Reason: `.anjir/` is
   commonly ignored; an ignored file would give one checkout a different project than the others.
2. Else, when T is a linked worktree (`git rev-parse --git-dir` differs from `--git-common-dir`, and the common dir
   is a directory named `.git`): the main working tree M = the parent of the absolute common dir; the same search
   as rule 1 from the directory of M at cwd's path relative to T (or its nearest existing ancestor) up to M, counting
   only files in M's index. Reason: a slice worktree whose branch predates the file stays in the main checkout's
   project (BA finding 4).
3. Else inside git: the lexically lowest root-commit sha (sort all roots; retain current fallback).
4. Outside git: `.anjir/project.toml` in `cwd` itself only; else `None`.

`project.toml` format: TOML with `schema` (integer, must be `1`, booleans rejected), `id` (string matching `^[a-z][a-z0-9-]{1,31}$`)
and the allow-listed keys of §3.2. A missing `schema` or `id`, another type, a `schema` above 1 or a bad id raises
`AnjirError` exit 2 naming the file and the key. The length cap keeps an id distinct from a 40-character sha.

Raise sites of the error of rule 1 or of the format check:

- Every bind (`register` with or without `--name`, the SessionStart hook, `name`, the Codex Stop hook, handover accept) raises it
  before any session/occupancy write (the independent safety-copy/schema startup may already have run),
  so the session keeps its previous row, or stays unregistered, until the file is fixed; the
  hook shows the message through its existing error path.
- `seat-run`, and the views that resolve a cwd (`status`, `standup`, `roster`, `doctor`) exit 2
  with the message.
- `gate` stays fail-open: it must catch the error and return 0 with the line
  `anjir gate: <message>; not gating` (static catch site re-read:
  `anjirlib/core/protocol.py:246`; installed gate handling is assumption H1 to verify).
- The SessionStart handoff claim and `wrap` keep their existing handling: the hook path
  attempts `session_start_failed` when a connection exists and the exception is neither a timeout nor a locked database; `wrap` from a terminal exits 2 with the message.

Behavior per case: a worktree or clone shares its repository's project (same tracked file, the main checkout's
file by rule 2, or the same root sha); a monorepo gets one project per tracked `project.toml`; a fork without its
own `id` shares the upstream project; a folder without git and without the file has no project. Known ceilings,
stated in the CHANGELOG: (a) a fork keeps the upstream project until it sets its own `id`; (b) a worktree whose
branch carries a different `id` than the main checkout, or a main checkout on a branch without the file while a
worktree has it, is a different project; (c) adding, changing or removing `project.toml` changes the project of
every session bound afterwards: at its next bind a seated session's occupancy ends (`project_changed`, §3.6), and
all seat state under the old address (open blocks, verdict requests, handoffs, provenance) stays with the old
address and is not re-keyed. The CHANGELOG advises adding the file while no seat of the project has open blocks,
verdict requests or handoffs (`status --inbox` and `wrap list` empty); (d) two checkouts that share one `id` but
carry different `seats`/`actors` selections use the selection of the latest resolved file (§3.2 "Project
lookup").

Display form of a project (`project_key`): the explicit id, or the first 12 characters of the sha; a null project key is `none`.


**Origin warning (D9):** `projects.origin` stores the first non-null normalized remote origin and
is never overwritten by a later resolve. Normalize without retaining credentials: for a URL,
remove scheme and userinfo up to the final `@` in its authority, lowercase host, retain port and
path case; for SCP `userinfo@host:path`, remove userinfo and replace the separator colon with `/`.
Remove trailing slash, then trailing `.git`. Local absolute/relative/drive/`file:` paths yield null.
Malformed origins yield null and are never echoed raw. Examples: `git@github.com:o/r.git` and
`https://token@github.com/o/r` → `github.com/o/r`; `https://u:p@HOST:8443/o/r.git` → `host:8443/o/r`.

A bind resolving an explicit file id with non-null origin differing from stored origin must print
`anjir: project <id> origin differs: <stored> -> <new>` on stderr and record event
`project_origin_differs` with `{project_id,stored_origin,new_origin}` once per (id,new_origin),
checked in its write transaction. No raw credential enters state, output or events. Doctor lists
every recorded pair each time. No warning for root-commit ids or absent remote; no id re-keying.
No accept-moved-origin command in SO; that command belongs to SO2. The anjir repository adds no
project.toml in this cut. Git remote lookup is also assumption G1 to verify; normalization is a
specified pure transformation, not a claim about installed Git behavior.

**Send with no project (D12):** in `_check_scope`, after the cross_project bypass, any null project
among sender/recipient/conversation gives exit 2 `this send needs a project (a git repository or a
tracked .anjir/project.toml)`. Non-null mismatch keeps the existing project-crossing error. Apply
at all callers, including new CLI conversation and Codex outbox drain; no refused send creates a
conversation/message. Three-null current behavior was executed in probe E2 (`current three-null
scope: passes`; source `anjirlib/core/protocol.py:214`), not presumed safe. `adopt`/`gate` retain
their project comparisons. A folder without Git gains identity via §3.4 rule 4; cross_project
still permits a projectless sender.

### 3.5 Addresses, handles and the party view (D12)

Grammar: seat address `<seat>@<project>`; `<seat>` matches `^[A-Za-z0-9][A-Za-z0-9_.-]*$`, which contains no `@`.

Handle rule: a new handle matches `^[A-Za-z0-9][A-Za-z0-9_.-]*$`, is not `anjir`, and is not an installation seat id (§1), so
a later change of a project selection never turns a handle into a seat. A violation raises `AnjirError` exit 2.
Existing rows are not re-validated.

Recipient resolution, `occupancy.resolve(conn, token, caller_project)`, returns a party key:

1. `token` contains `@`: split at the last `@` into seat and project part. The project part matches a project when
   it equals a `project_id` or is a prefix of at least 7 characters of exactly one `project_id` present in
   `occupancies` or `sessions`. No match or several matches: exit 2 `unknown project <part>` or `ambiguous project
   <part>: <candidates>`. The seat part must be a seat of `config.effective(conn, <matched project id>)` (§3.2),
   else exit 2 `<seat> is not a seat` (not an installation seat) or `<seat> is not a seat of project
   <project_key>` (an installation seat outside that project's selection).
2. `token` is an installation seat id: when it is a seat of `config.effective(conn, caller_project)`, the result
   is `<token>@<caller_project>`; else exit 2 `<token> is not a seat of project <project_key>`. A caller without
   project gets exit 2 `seats need a project (a git repository or a tracked .anjir/project.toml)`.
3. Otherwise `token` is a handle. When that session holds an active occupancy, the result is its seat address
   (invariant 6); else the handle.

Every CLI and API input that names a party goes through `resolve`: `send --to`, `outbox-write --to` (resolved at
drain time against the sender's project), `send --resend-of ... --to`, `watch --session`, `doctor --session`.
`handover --to` and `--backup` go through `occupancy.resolve_handle(conn, token)`: an installation seat id is exit 2
`handover --to/--backup take a session handle; <token> is a seat`, a handle is returned unchanged (invariant 3).
Callers identified from the environment (`adopt`, `gate`, `status --inbox`, `wrap`) use their party view.

Party view: the sessions module returns every session it looks up as a dict of the `sessions` columns plus
`handle` (= `sessions.name`), `name` (= the party key), `occupancy` (occupancy id or `None`) and `seat` (seat id or
`None`). `get_session(conn, key)` accepts a party key: a seat address resolves to the session of its active session
occupancy, and exits 2 `seat <seat> in project <project_key> is vacant` when there is none (a send to a vacant
seat must fail); a handle retains its existing lookup contract. A non-raising
`find_session(conn, key)` returns `None` instead. `session_by_native`, `caller_session`, `_caller_row`,
`_caller_name` and `identity.from_env` return or use the party view. All name lookup sites switch to these functions
(invariant 8). Code that writes `sessions` uses `handle`.

Liveness of a party key, `_session_dead(conn, key, ...)`: a seat address with no active session occupancy, or
whose occupancy's session row is gone, must be definitely dead (`True`; probe E2, source `anjirlib/core/sessions.py:90`), so
`adopt` may take over the blocks of a vacant seat; otherwise use the session's existing liveness contract (assumption H1 for real adapters).

Display rule: a party key `<seat>@<p>` renders as `<seat>` when `p` is the viewer's project, else as
`<seat>@<project_key>`. The envelope `from=` field uses the recipient's view, so a reply to `from=` resolves back
to the sender through rule 1 or 2.

### 3.6 Session occupancy ledger and actor binding (D4, D10, D13)

```sql
CREATE TABLE IF NOT EXISTS occupancies(
  id TEXT PRIMARY KEY, seat TEXT NOT NULL, project_id TEXT NOT NULL, actor TEXT,
  harness TEXT NOT NULL, native_id TEXT NOT NULL, model TEXT,
  state TEXT NOT NULL DEFAULT 'active', started_at REAL NOT NULL, started_by TEXT NOT NULL,
  ended_at REAL, ended_reason TEXT, config_hash TEXT);
CREATE INDEX IF NOT EXISTS occupancies_seat ON occupancies(seat, project_id, state);
CREATE INDEX IF NOT EXISTS occupancies_runtime ON occupancies(harness, native_id, state);
```

`id` = `o-` plus 12 hex; states active/ended; started_by = register, name, migration,
`handover:<offer>`, `continued:<old>`. Reasons = `handover:<offer>`, rebound, released, continued,
project_changed. No runtime, source or artifact columns: sessions only. No uniqueness constraint
on active seats; D10 keeps one live session per address and unchecked run rows, not single/pool.

Shared `occupancy.normalize_model(text)`: text after the last `/`, lowercased, every `.` → `-`.
`matches(actor, model)` is normalized equality; legacy actor always matches. Examples:
`kenari/glm-5-3-flash` = `glm-5-3-flash`; `atria/Atria-Dawn-Preview` = `Atria-Dawn-Preview`;
`glm-5.3` = `glm-5-3`; `glm-5-3` ≠ `glm-5-3-flash`; `gpt-6-luna` ≠ `gpt-5.6-luna`.
Session model null, empty or `?` is unknown. Recorder models remain validated non-empty ids.
This normalization serves D4/D5 and session `--actor`, **not** PX7's retained exact model guard
or the handover offer's existing substring model constraint.

`occupancy.select_actor(effective_seat, actors, model, explicit=None)` is pure. Explicit actor
must be in that seat's effective list (including its legacy actor), else exit 2 `unknown actor
<id> for seat <seat>`; known mismatching session model gives exit 2 `actor <id> model <actor model>
does not match session model <model>`. Unknown model permits explicit choice. Without explicit
choice: unknown model → first actor, known model → first match, no list/match → null.

`occupancy.occupy(conn, session, seat, actor, started_by)` runs in one existing `db.tx` (never nests):

Explicit registration/name binds and their occupancy change must share one transaction. Validate
the requested actor against the newly resolved project/model before altering the session or its
occupancy; a refused --actor leaves both unchanged. Snapshot/schema startup is a separate operation.

1. Require non-null session project and an effective seat (§3.5 error messages).
2. Validate explicit actor and known-model match; otherwise select by D4, except step 3.
3. Same session already holds this address: absent actor keeps current occupancy/actor unless
   the known-model correction below applies; same explicit actor keeps it; different valid actor
   ends it released and starts a successor. No churn from repeated registration.
4. Another session holds this address: live or unknown liveness refuses, exit 2 `seat <seat> in
   project <project_key> is held by a live session (<harness> <native8>)`. Definitely dead/gone ends
   rebound. Run rows never participate in this check. Liveness adapters keep their existing seams;
   real harness liveness is assumption H1 to verify, not established by a fake-adapter test.
5. End the caller's other active occupancy released; insert new occupancy with config hash.
   Events `occupancy_started` contain id, seat address, actor, harness, native id, model,
   started_by, hash; `occupancy_ended` contain id/reason.
6. Move handle-keyed `messages.sender`, recipient, verdict_adopted_by and `notices.recipient`
   into the address only for its project's conversations or cross_project conversations. Retain
   `UPDATE OR IGNORE` for messages: conflicts may leave a row at the handle, and are not a promise
   that every conflicting duplicate moved. Notices keep their transaction failure behavior.

Start CLI: `anjir register --name NAME [--actor ID]` and
`anjir name --codex-thread T NAME [--actor ID]`. Seat NAME keeps the session handle (new handles
`claude-<sid8>` / `codex-<thread8>`, collision suffix -2, -3, …) and starts occupancy. Non-seat NAME
becomes a handle and releases occupancy; `--actor` there is exit 2 `--actor needs a seat`.
First stdout line = handle; a seat command also prints `seat <address> actor=<id or ->`, then
the profile result line if a profile was attempted. `register` without `--name` never takes a new seat.
API register keeps its existing no-profile side effects and returns the recorded handle fields.

**Every bind counts:** `_bind_session` calls `occupancy.on_bind(conn, replaced_rows, new_row)`
at call time inside its transaction. This includes upsert/register/SessionStart, Codex Stop and
handover accept. Static call sites re-read: `anjirlib/core/outbox.py:211`,
`anjirlib/core/handover.py:417`; their installed-hook operation is assumption H1 to verify.

- Same Claude socket, new native id (`/clear`): end old occupancy continued, start successor
  on the new identity with same address/actor, started_by continued:<old>, new recorded model.
  This is a specified bind transition; real socket reuse is H1. No profile is redelivered.
- After continuation, a different/null new project ends occupancy project_changed, prints
  `anjir: seat <seat>@<old project_key> released: this session is now in project <new key>`
  (null new key displays `none`), and takes no seat in the new project.
- Then, for a seated session in the same project, a bind storing a **known** model corrects
  only a null or mismatching actor. Take the first effective actor matching that model. If found,
  end released and start successor continued:<old>, in the same transaction. If none and old actor
  was non-null, start a null-actor successor. If none and old actor already null, change nothing.
  A matching actor survives every bind even when another actor on its model is earlier in the list.
  An unknown-model bind does not correct. No correction delivers a profile again.
- A reused handle from another runtime leaves that dead runtime's occupancy untouched until rebound.

Round-5 shape: actors a and b on different models; seat taken with `--actor b` while model unknown;
first bind supplies a's model → released old occupancy and successor holding **a**. b survives only
while no known model contradicts it. This is not a permanent override of model binding.

Lifecycle: active → ended only for the named reasons, never by age. An occupancy referenced by
messages.sender_occupancy or handoffs.author_occupancy is never deleted. FH2 may archive after a
backup. No run lifecycle lives in this table.

### 3.7 Headless run actor and pointers (D5-D7, D11)

Only the existing command is extended:
`anjir seat-run --slice S --phase P --seat SEAT --model M --log PATH
[--env NAME=VALUE] [--override REASON] [--harness-ref TEXT] -- COMMAND...`.
No new run start/end or headless `--actor`; actor is the first matching effective actor, legacy
always matches. `--harness-ref` is optional, single-occurrence, non-empty one-line text (reject
NUL/CR/LF; ≤4096 characters), stored verbatim; no interpretation or automatic harness capture.
Existing options/phase/env validation and child status contract remain. All options precede `--`.

Project resolution: resolve cwd first; resolve log directory only if cwd returned null. Malformed
project file exits 2 with the §3.4 error, not a no-project fallback. The current no-project guard
still fires independently of actor exemption. Append no-actor after existing guards. A null project
prints `no project: no actor recorded` but starts only if the existing no-project rule is overridden.

For an effective roster seat with no matching actor, rule no-actor refuses before child spawn,
with no run row and exit 2. Stderr:
`anjir: seat-run: refused: no-actor: seat <seat> model <model> has no actor; add [actors.<id>]
name="<name>", model="<model>" and include <id> in seats.<seat>.actors in <roster path>`
(one physical line), followed by the existing `not started; --override REASON starts it` line.
Use a valid new id in place of `<id>` (`a-` plus 12 hex) so the suggested entry can be applied.
`--override REASON` permits all fired recorder rules and stores their ordered names plus reason
in override_reason; for no-actor it keeps seat_address and sets actor null. It prints overridden
no-actor and `seat <seat> model <model>: no actor recorded (--override)` on stderr.
It runs in a team seat and records no character (round-5 finding 2). If no rule fires,
override is not stored. Existing reason validation is 1–200 chars, non-blank, one line.

Non-effective seat (missing roster, invalid/unreadable roster, outside selection or unknown name)
is exempt from **no-actor only**, with actor/address null. Exactly one gap line, priority no project,
then invalid roster, then non-seat:
`no project: no actor recorded`; `roster.toml invalid: <error>: no actor recorded`;
`seat <name> is not a roster seat of this project: no actor recorded`.
Other fired rules still refuse. The invalid roster line substitutes for the process's general
roster warning; do not print that error twice.

Add nullable TEXT columns to seat_runs: `actor`, `seat_address`, `harness_ref`. Existing rows retain
nulls (no backfill). New effective-seat rows store full address, selected actor or null for override,
and the supplied harness_ref or null. No rows create messaging parties: seat held only by runs is
vacant for messaging. Run completion updates the same row; start/end stdout keeps the existing
recorder lines, with start gaining `actor=<id or -> seat_address=<address or ->` before `log=`.
Child exit status is returned, including existing signal/launch-error handling; recorder refusals
return 2. Best-effort log deletion on refusal is not guaranteed (corrected N2.6).

`runs=<n>` counts this project's address rows with ended_at null and started_at ≥ now−86400.
Doctor lists every older open row (strictly < now−86400) with id/address/start time as stale and
does not end it. D11 keeps existing model-separation and the PM's code-review comparison duty;
actor id does not substitute for model independence. Metrics retains its cross-project per-slice
report; guard history remains scoped by project. The office view after FA is a separate feature.

Context: live-session transcript pointers in lineages; seat_runs.log and harness_ref for runs;
existing per-seat handoff. No transcript/content copying, parser, automatic capture, memory store
or claim that every harness emits a transcript. Doctor lists missing referenced transcript/log
files as warnings without failing a command. harness_ref is opaque; existence is checked only
when it is an absolute filesystem path, otherwise displayed as a harness id. Historical recorded
counts in the note (878 sessions, 264 runs, transcript/log existence) are supplied replay evidence,
not live observations of this export and are not migration predicates.

### 3.8 Handover as occupancy transfer

Offer: caller party key must be `<SEAT>@<caller project>`, else exit 2 `handover: you do not hold
seat SEAT in this project`. `handovers.seat` stores the address: one open offer per address **per
database**. from_name = handle; to_name/backup take handles through resolve_handle. A --to session
with active occupancy is refused; backup only requires a sessions row and is refused if it later
tries accepting while seated. Original model/permission/liveness checks keep their ordering.

`anjir handover accept --seat SEAT [--actor ID]`: lookup by caller-project address; another project
gets exit 2 `handover accept: no open offer for seat SEAT`. Require receiver without occupancy.
Recheck offer/rebound and actor validation inside the accept transaction; failure leaves sender
seated and offer open. Bind receiver with its recorded model, end sender with handover:<id>, start
receiver through occupy with started_by handover:<id>, explicit actor else D4. No session rename;
messages/blocks/pending requests/seat handoff retain address. accepted_by remains native id.
Rebound means offer's recorded sender identity no longer holds the active occupancy of that address.
Keep post-commit order: profile, claim wait, accepted notice, seat-handoff claim, best effort for
each. No failed delivery rolls back a committed transfer. CLI/API use the same transfer function;
API accepts optional actor and retains no-stdout/profile suppression.

### 3.9 Handoffs

Seat key = `seat:<seat address>`; one open handoff per non-null key per database.
`handoffs._seat_of(name)` keeps its signature and owner, returning the address iff it is a seat
address whose seat part is an installation seat. Callers pass party keys. To retain the connectionless
signature without reading the wrong ANJIR_DB, `occupancy.party_scope(conn)` establishes a call-scoped
ContextVar of installation seat ids from `effective(conn, None)`; each production caller of _seat_of
(handoff key/start/delivery and outbox validation) enters it. _seat_of reads only that scope and
address syntax; absent scope returns None, fail closed. Scope resets on normal/exception exit,
contains no persistent configuration copy and never validates a foreign project's selection.
`resolve`/`occupy` must already validate that project's effective seat before producing a party key;
hand-edited outbox seat keys undergo resolve and identity checks before _seat_of.
`_seat_handoff(conn,address)` looks up the address key; author_name/claimed_by store party keys.

### 3.10 Profile delivery

`occupancy.send_profile(conn, address, adapters=None)` replaces CLI `_send_profile`, preserving
its return/event/delivery contract. The initial header is `[anjir profile seat=<display address>]`;
then the existing information-only paragraph, blank line, labelled position/duties/nickname,
character (actor persona when present), expertise (one `expertise: <comma-separated strings>` line
when non-empty), blank line, and roster profile text. Omit absent optional lines; use §3.2 display
nickname even for no actor, but omit character when actor null. Do not deliver if profile is empty.
Deliver only to address's active session. None when no profile; False for best-effort failure;
True for delivery; event profile_sent/profile_failed and existing result line with display address.

Delivery points retained: register --name, name and handover accept, including repeated explicit
registration that keeps occupancy. Never on continuation, model correction or migration. Headless
briefs keep the roster profile attached by the operator; `docs/process.md` §2.21 explicitly
requires this for the Co-PM. No profile_text or new delivery flow for runs. This spec does not
amend that process rule.
The occupancy module exposes `_send_profile = send_profile` by identity for the owner-map
contract. Facade identity re-export remains `_send_profile`; bind handover callback to occupancy.send_profile
at facade startup; update MOVED_NAME_OWNERS to occupancy and API patch target to occupancy.send_profile.

### 3.11 Provenance

Add nullable TEXT `messages.sender_occupancy`, `handoffs.author_occupancy` through checked column
migrations. New seated writes capture occupancy id; unseated writes null. Historical rows stay null.
Joining occupancies recovers session harness/model/actor/hash even after release. Verdicts are
messages and inherit that provenance. Run actor/address/harness_ref and log stay on seat_runs.

### 3.12 Views, API and findings

`roster_data(conn, project_id)` lists only effective seats: name/nickname/position/character/duties/
profile plus actors (id list), expertise (string list), occupant (harness,last_model,actor
`{id,name}` or null,occupancy id or null), runs (integer). No default_actor. CLI seat lines append
` actor=<name>` or ` actor=none`, and runs=<n> only when nonzero. A caller without project sees
installation seats vacant and zero runs. `whoami_data`: name stays handle; seat null without active
occupancy, else seat object without occupant/runs plus address/project/actor/occupancy. whoami/
roster/doctor explicitly say no actor for null seated actor. status uses the same actor display.

status/status --inbox/standup/wrap list/log keep project scoping and §3.5 display. `sessions` API
retains seven recorded handle fields. API send/handover/claim resolve parties with caller's recorded
project through the same core functions, no cwd read and no config_show operation. Wire schemas
must reflect actors/expertise and always-string nickname. No config write/read operation is added.

`occupancy.doctor_findings(conn)` contributes sorted non-mutating findings: active occupancy with
actor no longer effective or mismatching known model; active occupancy with no actor; removed seat;
empty effective actor list; unknown project selection ids/stale pointer; existing handle newly
colliding with a roster seat; deferred migration roster error; stale open runs; missing pointer
files; origin-differs pairs; every pre-so file. Fields `{kind,project_id,seat_address,detail}`,
null when not applicable, sorted by kind/project/address/detail. Doctor prints one line per finding;
warning-only findings do not change its success exit. Full health report/rotation are FH1.

### 3.13 Snapshot, restore and migration (D8, D14)

Schema versions: 0 = pre-SO; 1 = copied/new schema, seat migration pending;
2 = seat migration done. Fresh installs go through 1 without a copy and normally to 2.

**Step 0→1:** a writable connect finding an existing file with sessions at version 0 must take
BEGIN IMMEDIATE and re-read version. If still 0, create `<state.db>.pre-so-<UTC YYYYmmddTHHMMSSffffffZ>-<pid>`
beside it (exclusive new filename; retry a timestamp collision). Backup from a **second** connection
to the same file into a new SQLite destination; every backup uses pages=128, sleep=0.05 and progress
callback raising TimeoutError at a monotonic **2.0 second deadline per call**. Close the complete
copy and verify integrity_check=`ok` and sessions before touching source schema. Execute schema
statements individually (sqlite3.complete_statement splitting, no executescript), then checked
column additions using table_info, indexes and the retained hops_auto backfill only when that
column is newly added. Set user_version=1 and event `so_snapshot` with path; commit, release lock.
No repeated copy at version 1/2. Snapshot failure/timeout rolls back, removes partial file (if
removal fails name it in stderr), exits 2 `SO snapshot failed: <error>; no migration`, version stays
0. Gate retains fail-open error path. Missing/empty file or no sessions has no ledger to copy;
apply schema and set 1 in the same transaction. No ALTER duplicate-error swallowing under the lock.
No journal-mode change to an existing ledger before copy; preserve its current mode for this step.
Only after commit may normal WAL setup/checkpoint occur. `:memory:` is fresh, no copy, no roster.

The implementation must not run db.connect recursively for the backup-source connection; open it
with raw sqlite3.connect. Copy before any old migration backfill too: the broad note assertion
"only add tables, columns and indexes" is false for `anjirlib/core/db.py:81`; probe E2 prints
`legacy hops_auto backfill: 0`. This does not change D8's before-first-change invariant.
Concurrent connects serialize/re-read; one successful 0→1 transition leaves exactly one copy.
Crash after completed copy/before commit leaves a complete copy and unchanged ledger; retry may
add another. Exact crash/concurrent-writer behavior remains assumption S1 to verify by subprocess
tests, not established by the rollback-only probe. Every pre-so copy is visible to doctor.

**Step 1→2:** every writable connect at 1 rereads the served roster. Missing roster → S empty,
complete migration. Invalid/unreadable roster → remain 1 with new schema/copy retained; no copy
repeated, no command/hook blocked solely by that roster error. Commands report
`anjir: roster.toml invalid: <error>; seat migration deferred; showing plain names` once per
process; hooks suppress this warning. Typed direct roster queries return empty seat data with
the diagnostic, not an exception at the deferred stage. Recorder uses its §3.7 gap line once.
Plain handles keep working. The next valid read migrates in one BEGIN IMMEDIATE with version
recheck. S = installation seats at that moment, never historical or inferred headless labels.

1. Every sessions row whose name N is in S gets `<harness>-<native_id[:8]>`, suffix -2/-3 for
   collisions. If project non-null, start N@project occupancy (migration, actor by D4 from
   last_model and project effective actors, started_at=last_seen; missing timestamp uses migration
   time). Retain revision 1.2's historical occupancy even when that seat is now outside the
   project's selection: actor null when no effective actor can be selected; doctor reports the
   excluded active seat. Migration inserts directly, bypassing ordinary occupy's selected-seat
   admission check. A step-1 row with null project yields no occupancy.
2. Messages.sender/recipient/verdict_adopted_by equal N become N@p for project-scoped non-null
   conversation p; cross_project uses N's step-1 session project when non-null. Notices follow
   their message's conversation. Use UPDATE OR IGNORE for messages as retained, and report count
   of conflicting rows left bare in seat_migration; do not silently delete duplicates.
3. seat:N handoffs with project p become seat:N@p; author_name/claimed_by equal N become N@p.
4. Open handovers seat N become N@step-1-project; from_name/to_name/backup equal M become M's
   step-1 handle; handover_notices.recipient follows that mapping. With no non-null step-1 project
   cancel the offer `seat migration`. Closed handovers/events stay history; accepted_by stays native.
5. Null-project conversation names and cross_project names without step-1 project stay bare.
   No `@None` is ever produced. A bare seat left without a sessions row is dead for lookup,
   not a new seat party; display unchanged. Historical provenance columns remain null.
6. Set user_version=2; record seat_migration counts per step, conflicts and selected-out active seats;
   commit atomically. Repeat connects do not rename/backfill again. Later added seat matching an
   existing handle does not rename it; doctor reports collision.

Read-only: version 0, or version 1 with valid/missing roster → exit 2
`state.db predates the seat migration; run any anjir command outside the sandbox once`;
gate remains fail-open. Version 1 with invalid/unreadable roster is **not refused**, reads plain
names/no seats using new schema; version 2 reads normally. Read-only never copies/migrates.

**Restore CLI:** `anjir restore PATH` only (no --force, no API). Requires protocol.by_user_allowed
(TTY without harness marker); otherwise exit 2 `restore needs the user's terminal (AD8)`.
Validate readable SQLite source by read-only connect, integrity_check=`ok`, sessions table;
reject source resolving to served DB or its WAL/SHM (same-file check; support existing destination only) with exit 2 `invalid restore
source: <reason>`. Use raw connections, not migrating db.connect. Restore must not migrate the
restored content in this invocation. Before writes print on stderr
`restore: writes made between the replacement copy and restore write are in neither file`.

A missing destination is exit 2 `state.db does not exist`; SO restore replaces an existing ledger,
not an installation initializer. Destination initial lock check: raw connection timeout=0, BEGIN IMMEDIATE then immediate ROLLBACK;
failure → exit 2 `state.db is in use`, no replaced copy/write. Do not hold own destination
transaction during backup. Save current database as `<state.db>.replaced-<UTC time>-<pid>` with
the same bounded backup+integrity check as safety copy; failed save removes partial and exits 2
`restore copy failed: <error>` before restore write. Then source.backup(destination) with the
same progress deadline. Later writer/timeout → exit 2 `state.db is in use`, replacement copy
retained, no unlink of DB/WAL/SHM. Other backup errors exit 2 `restore failed: <error>` with copy
path for recovery. On success verify integrity and run wal_checkpoint(TRUNCATE) with
busy_timeout=2000. A busy checkpoint after successful restore is **not** a refused restore:
exit 0 plus stderr `restore complete; WAL checkpoint pending: a reader is active`. No file removal;
immutable readers may see pre-checkpoint content (E2); the normal checkpoint at the next writable
connect must retry, with busy handling that does not block a plain-name command. No restore-pending
configuration or second recovery store is introduced. Full checkpoint success prints
`restored <PATH>; previous ledger saved as <replacement path>` on stdout, exit 0; pending case
prints the same success line as well. Next writable connect of restored version 0 copies/migrates again.

Evidence, quoted command outputs (not implementation proof):

- **E1:** `~/.anjir/venv/bin/python -B .devrun/so/facts/backup-probe-2.py`, run in an isolated
  directory under facts by the author's wrapper. Output in author-backup-probe.txt, exit 0:
  `A own-connection source: TimeoutError limit 2s status=5 2.1s`;
  `B after ROLLBACK user_version 0 tables ['sessions']`; `B after COMMIT user_version 1`;
  `B copy content [('cur',)] 0 ok ['sessions']`;
  `C restore under writer lock: TimeoutError limit 2s status=5 2.2s`;
  `C after abort: content [('cur',)] ok`;
  `D restore ok; wal bytes 28872 checkpoint (0, 0, 0)`.
  Original recorded backup-probe-2.txt reports 2.1s for C; the bounded result agrees.
- **E2:** `~/.anjir/venv/bin/python -B .devrun/so/facts/author-mechanism-probe.py`, exit 0,
  Python 3.12.14 / SQLite 3.53.1, author-mechanism-probe.txt:
  `exclusive destination: destination database is in use`;
  `reader before: [('cur',)]`; `reader during: [('cur',)]`; `reader after: [('old',)]`;
  `restore integrity/mode: ok wal`; `checkpoint active reader: (1, 5, 3)`;
  `immutable before checkpoint: no such table: sessions`;
  `checkpoint reader ended: (0, 0, 0)`; `immutable after checkpoint: [('old',)]`;
  `executescript transaction: False`;
  `served filename: state.db`; `memory filename: ''`; `authority terminal/harness: True False`;
  `current three-null scope: passes`; `gone session dead: True`;
  `guard model-separation: ['model-separation']`; `other project guard: []`;
  `recorder child status: 7`; `legacy hops_auto backfill: 0`;
  `schema split inside lock: True 10`; `schema split rollback tables: 0`;
  `initial write lock check: database is locked under .1s= True`;
  `call scope: ['pm']`; `call scope after exception: None`.
- Supplied restore-backup-probe.txt: own BEGIN EXCLUSIVE destination →
  `OperationalError: destination database is in use`; reader unchanged until COMMIT, integrity
  `ok`, journal `wal`; writer-held unbounded backup did not return in 120s, timeout 0.2s did
  not bound it. The safe named test must use the deadline, never reproduce an unbounded hang.

**Assumptions to verify:** G1 Git fixture mechanics; H1 actual hook/socket/adapter integration;
S1 process-kill/concurrent migration, restore lock race and partial-file failure behavior. These
are verification obligations with named tests below, not open product decisions or claims of success.
New CLI rendering and API output contracts above also await implementation tests.

## 4. Requirements

- **R1** (D1) Configuration follows §3.2: served-connection roster, project selection/pointers, effective-only read and canonical hash; no config.db/import/bootstrap in SO.
- **R2** (D2, D3) Actor/seat schema, legacy compatibility, collisions, expertise, ordered lists and nickname display follow §3.2; the example roster remains.
- **R3** (D4) Actor selection, explicit actor validation, every-bind correction, stable null/matching actor and round-5 unknown-model shape follow §3.6, with no correction profile.
- **R4** (D5) Headless roster-seat match/refusal/override and non-team exemption/messages follow §3.7; the user approved no-actor refusal/override on 2026-10-11 at 20:17 WIB.
- **R5** (D6) Runs use only seat_runs with nullable actor/address/harness_ref, no historical backfill, 24-hour count/stale diagnostic and unchanged recorder child status.
- **R6** (D9) Project identity, origins, warning deduplication, credential removal and explicit ceilings follow §3.4; no alias table or automatic fork distinction.
- **R7** (D12) Addresses, handles, recipient/handle resolution and display follow §3.5; projectless sends are refused at all _check_scope paths (§3.4), retaining cross_project bypass.
- **R8** (D1, D12) Central session lookup/party view, vacant-seat and liveness contracts follow §3.5; direct name lookups outside sessions are removed.
- **R9** (D4, D10) Session-only occupancy schema, steps, start commands and continued/project_changed binds follow §3.6; carried-over live check, no uniqueness constraint, runs unchecked.
- **R10** (D7) Actor context consists only of lineages/log/optional harness_ref and per-seat handoff pointers; missing files are warnings, never errors, no automatic capture.
- **R11** (D4) Handover offer/accept/rebound follow §3.8: project-scoped address, handle targets, transactional actor transfer, no rename, pending work retained.
- **R12** (D6, D10) Occupancy lifecycle follows §3.6, with no age ending or deletion of referenced ids; run rows retain their own completion and stale reporting.
- **R13** (D1) Handoff keys, _seat_of signature/owner and connection-scoped validation follow §3.9; no cross-project supersede/claim or ANJIR_DB misread.
- **R14** (D3, D4) _send_profile moves by identity with its seam/owner-map updates, expertise/persona text and exactly the §3.10 session delivery points; briefs retain roster profile.
- **R15** (D4, D6) Provenance follows §3.11: nullable occupancy pointers/hash, historical nulls, run provenance on seat_runs; handover preserves original action provenance.
- **R16** (D3, D6) Views/API/findings follow §3.12 with effective project scoping, actor-none visibility, always-string nickname, no config_show and read-only warning diagnostics.
- **R17** (D14) Seat migration and read-only/deferred-roster behavior follow §3.13, versions 1→2 and no repeated copy/rename, including null-project/conflict leftovers.
- **R18** (D1, D2, D9, D12) One executable six-project scenario proves the user AC1–AC5, same Actor across projects and independence of routing/handover/provenance/obligations/verdicts/blocks/profile/state.
- **R19** (D1, D9) Six concurrent project writers each send to their own ba through one ledger with no misroute or uncaught database-is-locked error; §5 fixes the load.
- **R20** (D1, D12) All §1 invariants and frozen inventories/scanners hold at final SO code; no roster write or weakened project isolation.
- **R21** (D1-D14) Minor release via scripts/release.sh; CHANGELOG documents §5 release contract; roadmap identifies SO first cut and SO2 remaining completion. No process/foundation amendment or merge authority.
- **R22** (D1-D14) Preserve 723 baseline test methods, add every named §5 method exactly once, verify discovered total and suite OK by PM gate; no whole-suite author run.
- **R23** (D11, D13) One model normalizer serves session/run/explicit actor match; model separation retains existing PX7 comparison and PM duty, actor adds no independence authority.
- **R24** (D8) Before-first-change safety copy, bounded backup/restore/lock checks, terminal authority, recovery errors, WAL checkpoint and versions 0→1 follow §3.13; every recorded probe case is tested.

## 5. Acceptance criteria

All criteria are future QA obligations. No SO feature test was run by this author. Exactly
66 new methods are specified below, one per named code-test criterion; cases within a method
are subtests. Required total expectation: **723 + 66 = 789**. This is a normative test
inventory, not a claim that future tests are discovered already. Production behavior must be asserted
through entry points, persistent state, output and child sentinels, not by mirroring implementation.

For any named `FILE:test_METHOD` criterion, the named command is
`~/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests -p FILE -k test_METHOD`.
It must exit 0 and run exactly one method (subtests permitted); a zero-test success fails the AC.
Example: FILE=`test_snapshot_so.py`, test_METHOD=`test_b01_busy_source_deadline`.
New files: tests/test_config.py, test_occupancy.py, test_seat_actor.py, test_migration_so.py,
test_snapshot_so.py, test_multiproject.py. Methods are table-specified contracts, not existent code.
Real harness H1 is verified at QA by the same bind scenarios using supported Claude/Codex sessions
in a disposable project; record payload/session ids, actual model, occupancy ids and absence of
correction profile. No fake-adapter result substitutes for installed-hook evidence.

Additional named command in AC t33:
`~/.anjir/venv/bin/python -B scripts/verify_frozen_items.py`, required output `OK`.
Probe regression tests carry a progress callback **on every backup**, including negative cases;
bound each case by an outer subprocess deadline so a removed callback fails safely.

- **AC1** (R1) `test_config.py:test_c01_served_path`: Use a file connection whose roster differs from ANJIR_DB/cwd; effective reads its sibling only; :memory: has no seats. Missing roster empty, file bytes unchanged after reads.

- **AC2** (R1) `test_config.py:test_c02_selection`: Track project selections; preserve actor ordering, never filter legacy actors, empty explicit list stays empty, unknown ids ignored/doctor-listed, stale pointer gets no selection, latest pointer wins.

- **AC3** (R1) `test_config.py:test_c03_hash`: Compute specified canonical hash independently; changes in seat/actor data or ordered list change it; path/version/time/team changes do not. No suffix.

- **AC4** (R2) `test_config.py:test_c04_roster_schema`: Valid new/legacy/empty lists parse; invalid actor name/id/model auto, types, unknown seat/actor keys, references, duplicate ids and exact legacy collision raise parser error code 2 naming field; production effective returns empty data with roster_error, plain-name commands remain usable. Top-level unrelated keys stay accepted.

- **AC5** (R2) `test_config.py:test_c05_display_expertise`: Exercise all four nickname fallback cases and legacy mixed-case id; profile contains seat expertise and actor persona. Read roster.example.toml against §3.2 new schema without retiring it.

- **AC6** (R3, R4, R23) `test_occupancy.py:test_t01_shape_legacy`: Shape 1: no actors key; session/run at any model get seat legacy actor, repeated binds never correct, run never no-actor. --actor exact legacy seat id works.

- **AC7** (R3, R4) `test_occupancy.py:test_t02_shape_one_match`: Shape 2: one actor, matching model; session/run select it; repeated known-model binds preserve occupancy id.

- **AC8** (R3, R4) `test_occupancy.py:test_t03_shape_one_mismatch`: Shape 3: start one-actor session unknown, then bind other model: exactly one null-actor successor; repeated same-model bind stable; matching-model later bind starts actor successor. Known mismatch at initial take yields null. Run refuses no-actor before child, override starts with null actor/address retained.

- **AC9** (R3, R4) `test_occupancy.py:test_t04_shape_two_same_model`: Shape 4: a/b share model; session/run default a, session --actor b survives every same-model bind and repeated register, no successor churn.

- **AC10** (R3, R4) `test_occupancy.py:test_t05_shape_two_models`: Shape 5: a/b different models; session takes a, bind b model moves once to b, repeated b bind stable; runs on a/b models select respectively; --actor b with known a model refused without writes.

- **AC11** (R1, R3, R4) `test_occupancy.py:test_t06_shape_empty_selection`: Shape 6: project selection removes every explicit actor of seat: session null, known-model binds stable, run no-actor, doctor names seat. Legacy actor survives same selection; no legacy fallback on explicit empty list.

- **AC12** (R3, R4) `test_occupancy.py:test_t07_shape_unknown_model`: Shape 7: session model unknown selects first a and unknown binds preserve it; first known b model corrects once; run selects from required known --model, invalid/absent run model exits 2. No correction profile.

- **AC13** (R3) `test_occupancy.py:test_t08_shape_explicit_unknown_then_contradiction`: Round-5 finding 1: a/b different models, take --actor b while session model unknown; unknown binds keep b; first bind with a model releases b occupancy and starts a successor, same transaction, no profile. Later same-a bind stable.

- **AC14** (R3) `test_occupancy.py:test_t09_every_bind_caller`: Drive upsert/register, SessionStart, Codex Stop and handover accept core entry points with adapters recording model; each known mismatch triggers same correction. Matching explicit actor stable. Installed harness operation remains H1 separately.

- **AC15** (R4) `test_seat_actor.py:test_r01_refusal_override`: No-actor: subprocess sentinel child never starts, no row, exit 2 and seat/model/valid suggested actor entry in stderr. Override starts sentinel, stores ordered rule names/reason, actor null/address non-null, prints no-character line; bad reason refused.

- **AC16** (R4) `test_seat_actor.py:test_r02_exemptions`: Missing/invalid/unreadable roster, outside effective seat/selection, and no project each give exactly specified gap line, null actor/address; other guards retain effect. Projectless run still no-project refuses unless override.

- **AC17** (R5) `test_seat_actor.py:test_r03_run_columns`: Migrate fixture old rows: all three new columns null; new effective-seat run stores selected actor/address; repeated runs and a seated session allowed. No run row in occupancies or messaging runtime.

- **AC18** (R5, R12, R16) `test_seat_actor.py:test_r04_count_stale`: At fixed now, open starts at now−86400 counted; older open row excluded and reported stale; completed excluded; foreign project excluded; doctor ends nothing.

- **AC19** (R5) `test_seat_actor.py:test_r05_child_contract`: Run a child exiting 7: recorder returns 7, records completion and error verdict; check start/end output with actor/address. Existing signal/launch/env/override assertions remain in baseline tests.

- **AC20** (R10) `test_seat_actor.py:test_r06_harness_ref`: Provided session-id/path stored verbatim; absent null; CR/LF/NUL/blank/oversize and duplicate flag refused before child. Harness files are not automatically captured or read.

- **AC21** (R10) `test_occupancy.py:test_t10_context_pointers`: Existing lineages/log and per-seat handoff references remain readable; removed transcript/log and absolute-path harness_ref reported warning without exit failure; opaque harness id displayed without filesystem error.

- **AC22** (R6) `test_occupancy.py:test_t11_project_git_matrix`: In disposable Git fixtures execute §3.4 commands: root fallback, clone/main+linked worktree same file, pre-file branch using main, monorepo nearest files, divergent branch ceiling, untracked rejected/staged accepted, malformed keys rejected, non-Git file/none. This verifies G1, not this author run.

- **AC23** (R6) `test_occupancy.py:test_t12_origin_normalization`: Test SCP, HTTPS user/password/token, mixed host case, port, suffix/slash, local path/file URL, malformed origin. No credential substring in DB/event/stdout/stderr.

- **AC24** (R6) `test_occupancy.py:test_t13_origin_warning`: Explicit id seen at different origins emits warning/event once per pair, never overwrites non-null stored origin; doctor repeats pair; root SHA and no remote emit neither. One id retains state until manually changed.

- **AC25** (R6, R9) `test_occupancy.py:test_t14_project_error_sites`: Untracked/malformed project file: all bind rows unchanged, seat-run/views exit 2; gate returns 0 with not-gating line; handoff failure attempts session_start_failed only with connection and non-timeout/non-lock error.

- **AC26** (R7) `test_occupancy.py:test_t15_party_grammar`: Bare seat resolves caller project; foreign address full/unique ≥7-char prefix resolves, 6-char/unknown/ambiguous refuses with §3.5 messages. New handles reject @/seat/anjir; existing handles not revalidated.

- **AC27** (R7) `test_occupancy.py:test_t16_handle_normalization`: Send to seated handle stores recipient address, shows in that inbox and blocking reply gates requester; handover --to/backup reject bare seats and preserve handle; display local/foreign forms.

- **AC28** (R7, R8) `test_occupancy.py:test_t17_foreign_selection_vacant`: CLI/API refuse selected-out ba@Q identically even in cross-project conv; registration in Q also refuses. Vacant/row-gone seat send exit 2, find_session null, _session_dead True.

- **AC29** (R7, R20) `test_occupancy.py:test_t18_projectless_scope`: All-three-null and each one-null project cases refuse specified error via send, CLI new and Codex outbox drain with no message/conversation creation. Non-null mismatch refused. Explicit cross_project permits null sender; adopt/gate comparisons retained.

- **AC30** (R8) `test_occupancy.py:test_t19_party_view_centralization`: Seated/unseated lookups expose handle/name/occupancy/seat; identity/caller/native paths use party view, writes use handle. AST-inspect anjirlib/ and anjir.py: no direct sessions name query outside sessions module.

- **AC31** (R9) `test_occupancy.py:test_t20_start_retake`: CLI seat take keeps handle, outputs specified lines; repeated no-actor-option take preserves actor/id; explicit different valid actor releases; taking ba releases pm; non-seat rename releases; invalid actor/non-project/non-seat actor exits 2.

- **AC32** (R9) `test_occupancy.py:test_t21_live_rebound`: Alive and unknown liveness refuse second live session; definitely dead/missing-row permits rebound; adapter error fails closed. Schema has no active-seat UNIQUE; check SQL via table/index metadata.

- **AC33** (R9) `test_occupancy.py:test_t22_clear_project_change`: Simulate /clear same socket/new id: continued successor, same actor unless known-model correction, no profile, same party address; bind another/null project releases project_changed, stderr line and no new occupancy; old-state send refused.

- **AC34** (R9) `test_occupancy.py:test_t23_handle_history`: Pre-seat handle inbox/verdict/request follows address for same project/cross_project; foreign-project handle rows stay. Duplicate recipient key follows OR IGNORE without deleting message; notices conflict rolls transaction back.

- **AC35** (R11) `test_occupancy.py:test_t24_handover_transfer`: Accept changes occupancy without any session-name mutation; open block/request still gates receiver; author/sender provenance unchanged; new actor from explicit or receiver model. Failed validation/concurrent accept leaves sender/offer intact.

- **AC36** (R11) `test_occupancy.py:test_t25_handover_scope_targets`: Other-project accept finds no offer; seated --to refused, seated backup permitted but accepting refused; unseated correct target accepts. Preserve substring-model/permission/liveness ordering and best-effort postcommit sequence.

- **AC37** (R12) `test_occupancy.py:test_t26_lifecycle`: Assert timestamps/reasons for handover/rebound/released/continued/project_changed; age alone never ends occupancy; referenced provenance id remains readable. No delete path in occupancy module; stale runs unchanged.

- **AC38** (R13) `test_occupancy.py:test_t27_handoff_scope`: Wrap in B does not supersede A, claim only own address; _seat_of remains handoffs-owned, return tested in party_scope from served DB despite foreign ANJIR_DB; absent context fails closed; scope reset on exception.

- **AC39** (R14) `test_occupancy.py:test_t28_profile_points`: Spy proves delivery at initial/repeated register/name/handover only; verify header/fields/persona/nickname/expertise/profile; no delivery for empty profile; failing adapter returns False/event without undoing bind; no profile for model correction/continuation/migration.

- **AC40** (R14) `test_occupancy.py:test_t29_profile_ownership`: Assert facade _send_profile is occupancy.send_profile, handover callback same function, owner map occupancy, no CLI definition; update API patch/F13 assertions. Frozen names/scanners unchanged.

- **AC41** (R15) `test_occupancy.py:test_t30_provenance`: New seated send/verdict/wrap stores occupancy id/hash; unseated and preexisting records null; release/handover preserve recoverable actor/model/harness/hash. Runs recover from seat_runs only.

- **AC42** (R16) `test_occupancy.py:test_t31_views_api`: Project A roster/whoami/status show own actor/address/count; no-project shows vacant/zero, null actor says so, all fallback nicknames strings. Wire fields exactly §3.12; sessions unchanged handles; API uses caller project, not cwd; no config_show registry entry.

- **AC43** (R16) `test_occupancy.py:test_t32_doctor_findings`: Exercise every §3.12 finding with sorted shape, warnings-only exit 0 and no changed ledger/roster file; diagnostics include emptied actor list and pending origin pairs.

- **AC44** (R17) `test_migration_so.py:test_m01_seat_mapping`: Fixture with seats/messages/notices/handoffs/open+closed handovers/seat backup/handover notices/null-project session/cross_project/no-project/conflicting recipient/excluded selection migrates steps 1–6 exactly; no @None, accepted_by unchanged, old provenance null, counts include conflicts, repeat unchanged.

- **AC45** (R17) `test_migration_so.py:test_m02_invalid_deferred`: Invalid/unreadable roster: first writable connect leaves 1, one safety copy; repeat remains 1/no new copy; plain-name commands usable, one error per process, hooks silent. Fix roster then goes 2 without extra copy; missing roster S empty completes.

- **AC46** (R17) `test_migration_so.py:test_m03_readonly`: Readonly 0 and 1-valid/missing refuse specified migration message; 1-invalid/unreadable reads plain names/no seats, writes nothing; 2 reads. Gate fail-open throughout migration refusal.

- **AC47** (R17) `test_migration_so.py:test_m04_post_migration_seat`: Add roster seat equal an existing handle after version 2: no rename/backfill, doctor collision warning. No repeat migration.

- **AC48** (R18) `test_multiproject.py:test_s01_six_projects`: One executable scenario file creates six concurrently seated pm/ba pairs with same actor in ba of projects 1 and 2. Preserve actor entry identity across projects, not merely equal free text.

- **AC49** (R18) `test_multiproject.py:test_s02_route_isolation`: Own A→ba succeeds; accidental ba@B and handle-of-B refused by project scope. Explicit authorized cross_project new conversation with qualified address succeeds.

- **AC50** (R18) `test_multiproject.py:test_s03_state_isolation`: Exercise handover/provenance/pending requests/verdicts/blocks/profile/brief/wrap/seat state in A; none changes B inbox, handoff, offer, gate, actor or received profile. Assert existing project_id safety invariant.

- **AC51** (R18) `test_multiproject.py:test_s04_cardinality_boundary`: Scenario covers user AC1–AC5; neither requires nor forbids parallel session occupancy of one address. Read this file against §1 D10: live refusal/unchecked-run tests reside outside mandatory scenario, single/pool absent.

- **AC52** (R19) `test_multiproject.py:test_s05_six_writers`: Six subprocesses against one temporary ledger, one/project, shared start barrier; each sends 10 own-pm→own-ba messages in separate new convs through send.send and fake adapter per-recipient files. All exit 0, each file exactly own 10 messages, no stderr database is locked; captures process exit/stderr/delivery evidence.

- **AC53** (R20) `test_occupancy.py:test_t33_invariant_inventory`: Run verify_frozen_items.py (Python command below) → OK, unchanged frozen inventories/scanner bodies; instrument roster writes during all tested flows: none. Structural review of config consumers against §2 effective-only boundary.

- **AC54** (R23) `test_occupancy.py:test_t34_normalization_independence`: Assert all D13 equal/unequal examples and suffix/version distinctions; same function used session/run/--actor. Seed guard history: same actor different model cannot replace model comparison, different actors same exact model still model-separation; cross-project history excluded, PM code-review duty remains.

- **AC55** (R24) `test_snapshot_so.py:test_b01_busy_source_deadline`: Named recorded case A: source itself holds BEGIN IMMEDIATE; backup with mandatory progress deadline raises in ≤2.5s, status busy, partial removed. Never run unbounded 120s case.

- **AC56** (R24) `test_snapshot_so.py:test_b02_second_connection_lock`: Named recorded case B: first connection BEGIN IMMEDIATE, second source backup completes original sessions/version/WAL data; first schema/version rollback restores 0, commit retains 1; copy integrity ok and old schema. No executescript inside lock.

- **AC57** (R24) `test_snapshot_so.py:test_b03_restore_writer_deadline`: Named recorded restore case 3 and C: another writer acquires lock after initial check; restore callback deadline ≤2.5s, exit 2 state.db is in use, data unchanged/integrity ok, replacement retained. Connection timeout alone is not the bound.

- **AC58** (R24) `test_snapshot_so.py:test_b04_wal_after_restore`: Named recorded case D: restored destination journal mode WAL, new data initially in WAL; checkpoint(TRUNCATE) returns (0,0,0) after readers end, independent immutable reader sees restored content.

- **AC59** (R24) `test_snapshot_so.py:test_b05_exclusive_destination`: Named recorded restore case 1: destination holding its own BEGIN EXCLUSIVE refuses backup with destination database is in use even with callback; actual restore holds no own destination transaction during backup.

- **AC60** (R24) `test_snapshot_so.py:test_b06_reader_restore`: Named recorded restore case 2: open reader retains old rows across backup and sees restored rows after COMMIT, integrity ok/mode wal; checkpoint-active-reader busy produces exit-0 pending warning, after end checkpoint complete and next writable connect retries.

- **AC61** (R24) `test_snapshot_so.py:test_b07_before_first_change`: Existing legacy version 0 snapshot taken before schema/columns/hops_auto backfill; inject fail at each step, rollback leaves ledger unchanged/version0. Copy source has original columns/data and integrity ok; fresh/empty install has no safety copy.

- **AC62** (R17, R24) `test_snapshot_so.py:test_b08_two_connects`: Two processes concurrently connect to old DB with invalid roster: exactly one pre-so copy/event, version1, no duplicate schema errors; further connect no new copy. This supplies S1 concurrency evidence.

- **AC63** (R24) `test_snapshot_so.py:test_b09_crash_copy_commit`: Kill writer after completed copy and before commit; independently read unchanged ledger/version0; next connect migrates, may leave two complete copies, doctor lists both. This supplies S1 crash evidence.

- **AC64** (R24) `test_snapshot_so.py:test_b10_restore_authority_source`: TTY/no markers allowed; each harness marker/non-TTY exits 2 before writes. Invalid/corrupt/no-sessions/same-file/WAL/SHM source refused; valid source stays unmodified; restore reads no migrating db.connect.

- **AC65** (R24) `test_snapshot_so.py:test_b11_restore_copy_failure`: Inject replacement/snapshot copy failure and cleanup failure: no source migration/write, named partial file diagnostic when cleanup fails; initial writer lock exits2/no replacement, progress callback present on every backup call.

- **AC66** (R24) `test_snapshot_so.py:test_b12_restore_old_retry`: Successful valid restore prints pre-write loss-window warning plus success/copy path, no unlink of DB/WAL/SHM, restores old version0 exactly; next writable connect takes new safety copy and migrates; preserve replacement copy.

- **AC67** (R21) Read `CHANGELOG.md` against this spec at release: new minor section states
  one operational migration (two schema/seat stages), safety copy/restore and deadlines, new roster
  actors/expertise/legacy rules, no-actor refusal/override and exempt runs, --actor/--harness-ref,
  project.toml origin warning and ceilings (a)–(d), deferred migration, 24-hour run count, accepted
  persona lag and restore loss/checkpoint windows. No claim of shipped SO2 or retired roster.
  Read `docs/roadmap.md`: SO first cut/PR-ready, SO2 remaining, _send_profile closure; release via
  `scripts/release.sh VERSION SO` with PM-selected next minor. `docs/process.md` and foundation
  spec are unchanged by SO. Tag/merge are user's later authorization, not this spec run.

- **AC68** (R22) PM gate runs the full suite on implementation, `sh scripts/gate.sh so
  <scratch> <ref> 789` (with PATH selecting Python 3.12.14). It must report `Ran
  789 tests` and `OK`: 723 baseline plus exactly 66 named new methods above. Discover
  methods with unittest TestLoader, verify the original 723 identifiers still exist and each
  named method appears once; do not use `rg -c def test_`. The author does not run this gate.
  A changed discovered count requires correcting the evidence/contract before review, not a
  plan author guessing a replacement number. Read this spec against the named-method inventory.

## 6. Decisions and open questions

- **Decided D5 (2026-10-11 20:17 WIB):** the user approved the no-actor refusal of a roster-seat
  run: a run in a seat of the project's effective seats that resolves no actor is refused; started
  with `--override REASON` it runs and records no actor. §3.7 and AC15–AC16 state that behavior.

- **O1 — unresolved for SO2:** exact single/pool schema/cardinality, handover window and reviewer
  clearing rules. The user approved the **direction** per kind of seat at 17:24 on 2026-10-11;
  this cut retains one live session per address, unchecked runs and no seat attribute. It does
  not reopen or contradict that direction and does not claim the feature is implemented.
- **O3 — unresolved, outside SO:** persona-format/A-B results and delivery after a correction are
  SO2; Rooms actor referent/config UI also SO2. No persona content format is decided here.
- **O4 — unresolved, outside SO:** clean-install trial machine has not been named by the user.
  It is not a dependency or a completion claim of this specification revision.

No open implementation design is delegated to the plan: argument shapes, errors, outputs, module
interfaces, schema and migration stages are fixed above. G1/H1/S1 are assumptions to verify with
the named commands, not questions for the user. Full Seat/Occupancy completion still requires SO2.

## 7. Revision table and author checks

Revision-1.1/1.2 rows below retain the history of the larger cut; their valid outcomes are
carried into §§3.4–3.13. Section and requirement numbers in those archival rows refer to that
revision, not the renumbered R1–R24 below. Obsolete configuration/headless requirements have no
authority over revision 2. Historical F labels are review provenance, not current fact citations.

| Revision | Source: note decision or review finding | Section changed | Evidence |
| --- | --- | --- | --- |
| 1.1 | BA 1 (blocking): /clear drops the seat | §3.6 Binds/end reasons, R9, AC9 T21 | Historical F22; retained continued transition |
| 1.1 | BA 2 (blocking): project change of seated session | invariant5, §3.6, §3.4 ceiling(c), R9/AC9 T22 | Historical F23/F25; retained project_changed |
| 1.1 | BA 3 (blocking): two party keys for one session | invariant6, §3.5 rule3, §3.6 step8, R7/R9 | Historical F24/F9; retained handle normalization |
| 1.1 | BA 4 (blocking): worktree branch predating file | §3.4 rule2/ceiling(b), R6/AC6 T3 | Retained contract, now G1 verification obligation |
| 1.1 | BA 5: AC13 hop cap | AC19 separate conversation per send | Historical F27; retained six-writer shape |
| 1.1 | BA 6: fixed 679 count | R22/AC22 | Superseded by revision2 723 baseline and method inventory |
| 1.1 | BA 7: backup and handover names | invariant3, §3.5 resolve_handle, §3.8 | Historical F26; retained handle columns |
| 1.1 | BA 8: migration leftovers | §3.13 steps4–5/AC17 T36 | Historical F33; retained null-project leftovers |
| 1.1 | BA 9: profile on kept occupancy | §3.10/AC14 T32 | Historical F28; retained explicit re-delivery |
| 1.1 | BA 10: seat state after project file | §3.4 ceiling(c), R21 | Retained no-rekey ceiling |
| 1.1 | BA 11: vacant seat | §3.5 lookup/liveness, AC8 T16 | Retained vacant-seat contract |
| 1.1 | BA 12: inspection-only criteria | AC9/AC12/AC20 | Retained behavioral and named-file checks |
| 1.1 | BA 13: staged file and hook handling | §3.4 rule1, AC6 T5 | Retained index contract; G1/H1 verification |
| 1.1 | BA 14: superpowers version | header | Historical F35; supplied 6.4.2 copy reread now |
| 1.1 | BA 15: actor id free text | §3.2, §3.6, AC18 S2 | config.db decision superseded by D2 roster actor entries |
| 1.1 | BA 16: copied frozen count | invariant9 | Retained process §2.8 pointer |
| 1.1 | BA Q1/PM: no configuration split | header, §1–§3.3, R1–R5 | Superseded by user first-cut/SO2 decision 2026-10-11 |
| 1.1 | BA Q2/PM: headless not deferred | §3.6–§3.7, R10 | Retained run provenance, replaced representation by D6 |
| 1.1 | Self-review: persona and briefs | §3.2 import/default_actor, §3.10 | Import/default_actor moved to SO2; D3/D4 apply now |
| 1.2 | BA-2 N1 (blocking): effective has no input/file lookup | terms/invariant10, §3.2, §3.4–§3.6, §3.9, §3.12–§3.13, R2 | Retained served connection/project path pointer; D1 replaces backing store |
| 1.2 | BA-2 N2: unknown selection ids | §3.2, §3.4, AC2/AC4 | Retained ignored ids/doctor finding |
| 1.2 | BA-2 N3: absent actor swaps actor | §3.6 steps3–4, AC9 T17 | Retained id stability, narrowed by D4 known-model correction |
| 1.2 | BA-2 N4: import base/force/second home/nickname | §3.2 import, R3/R21, AC3 | Not in this cut, SO2 |
| 1.2 | BA-2 N5: rm seat in use/dangling seat | §3.2, R4/AC4 | Configuration writes SO2; dangling occupancy finding retained |
| 1.2 | BA-2 N6: foundation text | §2–§3.3, R5/AC5 | Historical F40; not in this cut, SO2 |
| 1.2 | BA-2 N7: invariant6 vs handover handles | invariant6 exception | Retained invariant3/resolve_handle |
| 1.2 | BA-2 N8: bad project file at gate/views/run | §3.4, R6/AC6 | Historical F37/F38; run replaced by seat-run; corrected conditional event |
| 1.2 | BA-2 N9: step1 null project | §3.13, AC17 | Retained no @None |
| 1.2 | BA-2 N10: run never ended | §3.6, §3.2 findings | D6 replaces run occupancy with stale seat_runs diagnostic; GC FH2 |
| 1.2 | BA-2 N11: narrow inspection checks | AC1/AC21 | Updated named-file/command criteria for first cut |
| 1.2 | BA-2 N12: process ownership | §2, §3.7, R10/R21 | Historical F42; D6 keeps process unchanged |
| 1.2 | PM Q3: price table FA backlog | header, §2/§6 | Retained first-cost-slice owner |
| 1.2 | PM Q4: no persistent headless actor | import/run/profile design, AC3/AC10 | Superseded by user 18:32 and D2–D7 |
| 1.2 | PM Q5: invalid roster never aborts | §3.2 import/doctor, AC3 | Import SO2; D14 retains non-blocking deferred migration |
| 1.2 | Self-review: count/missing PS artifacts | R22/AC22/§6 | Historical F43; artifacts now present, discovery run 723 |
| 2 | D1 configuration source; later split decision | §1, §2, §§3.1–3.3, R1, AC1–3 | note Revision 6 D1; served-file probe E2; roster.py source reread |
| 2 | D2 thin Actor | terms, §3.2, R2 | user 18:32/18:37; note D2; AC4 and roster shapes |
| 2 | D3 legacy, expertise, display | §3.2, §3.10, §3.12, R2/R14/R16 | note D3; corrected F36; E2 parser probe; AC5/AC6 |
| 2 | D4 every bind, stable correction | §3.6, §3.8, R3/R9/R11 | note D4/Actor walk; `anjirlib/core/outbox.py:211`, `anjirlib/core/handover.py:417` reread; AC6–14 |
| 2 | D5 run refusal/exemption, user-approved | plain words, §3.7, §6, R4 | note D5, decisions Revision 5; AC15–16; user approval on 2026-10-11 at 20:17 WIB is recorded in revision 2.1 |
| 2 | D6 run occupancy on seat_runs | §1, §3.7, lifecycle/views/provenance, R5 | note D6; `anjirlib/core/db.py:43` and `anjirlib/core/seat_recorder.py:66` reread; E2 row probe; AC17–19 |
| 2 | D7 pointers only | §3.7, R10 | user 17:47; lineages/recorder sources reread; AC20–21 |
| 2 | D8 bounded safety copy/restore | §3.13, R24 | both supplied probes, E1/E2; named b01–b12 cases |
| 2 | D9 retained identity plus origin | §3.4, R6 | note D9; G1 explicitly assumption; AC22–25 |
| 2 | D10 cardinality carried over; SO2 direction | invariant7, §3.6, §6, R9 | latest 17:24 decision and note D10; AC32/AC51 |
| 2 | D11 independence | §3.7, R23 | note D11; seat_runs guard E2; AC54 |
| 2 | D12 projectless send refusal | invariant1, §3.4, R7 | `anjirlib/core/protocol.py:214` reread; E2 three-null passes; AC29 |
| 2 | D13 normalization | §3.6, R23 | note D13; exact normalization examples in AC54 |
| 2 | D14 deferred seat migration | §3.13, R17 | note D14; corrected F38/OSError catch limitation; AC44–47 |
| 2 | round-5 finding1 unknown-model explicit b → a | §3.6, R3, own AC13 | note-review-round5-report.md; follows D4 predicate without inventing override authority |
| 2 | round-5 finding2 override runs in team seat/no character | plain words, §3.7, R4, AC15 | note-review-round5-report.md; explicit address non-null/actor-null contract |
| 2 | author additional fact: not only additive migration | §3.13, R24, AC61 | `anjirlib/core/db.py:81` reread; E2 legacy backfill=0 |
| 2 | author additional mechanism: busy checkpoint with reader | §3.13 restore, AC60 | E2 checkpoint (1,5,3) then (0,0,0); success/pending output fixed |
| 2.1 | BA 1: D5 approval state | plain words, §6, R4 | User 2026-10-11 20:17 WIB: “setuju juga penolakan no-actor”; `docs/decisions.md` latest row; BA round 1 |
| 2.1 | BA 2: release wording for D5 | AC67 | User approval above; BA round 1 finding 2 |
| 2.1 | BA 3: headless-brief profile pointer | §3.10 | `docs/process.md` §2.21 states the Co-PM brief carries its roster profile; BA round 1 finding 3 |

Manual D→R trace (all 14 covered): D1→R1/R13/R19/R20; D2→R2/R18; D3→R2/R14/R16;
D4→R3/R9/R11/R14/R15; D5→R4; D6→R5/R12/R15/R16; D7→R10; D8→R24;
D9→R6/R18/R19; D10→R9/R12; D11→R23; D12→R7/R8/R18/R20; D13→R23/R3/R4;
D14→R17. R21/R22 cover release/verification of the entire cut. Every R has named ACs.

Self-review: placeholder scan, internal consistency, first-cut scope and ambiguity checked.
No unfilled design placeholder: angle-bracket names are explicit CLI/output parameters; O1, O3
and O4 are labelled unresolved. Deferred roster at version1 neither recopies nor blocks a reader;
no-actor exemption does not bypass no-project; D4 preserves matching explicit actor but corrects
a contradictory known model; restore checkpoint-busy is distinguished from write refusal.
No unrelated refactor; parser/config, occupancy, recorder and ledger responsibilities stay isolated.
Spec checker/manual inventory verification outputs are in `.devrun/so/facts/author-checks-rev2.txt`.
This self-review and spec-only `OK` are not the BA review or executable SO QA.
