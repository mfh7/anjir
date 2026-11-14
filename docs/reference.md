# anjir operational reference

This reference documents the current CLI behavior. Run `anjir --help` for the complete
argument list.

## Project scope and sessions

Commands use the Git root commit of the current working directory as the project identity.
Run them from the repository whose work is being coordinated. A new conversation is scoped
to that project unless it is opened with `send --new --cross-project`.

- `anjir register [--name NAME]` registers the current Claude Code session.
- `anjir name --codex-thread THREAD NAME` assigns a name or seat to a Codex thread.
- `anjir whoami` shows the calling registered session and its roster seat, if any.
- `anjir status [--conv ID] [--all-projects] [--all-sessions]` shows sessions and
  conversations. `--all-sessions` includes dead default-named sessions.
- `anjir status --inbox` lists messages awaiting the calling session's reply.
- `anjir log --conv ID` prints one conversation.

`status`'s `UNDELIVERED EVENTS` section follows event ownership: a conversation owns its events, so an
event with a conversation appears only for the project that conversation belongs to, and a project stamp on
that event never overrides the conversation's owner. An event with no conversation is stamped with the
project resolved from the hook payload's cwd when the writer could resolve one; default status therefore
shows such an event only in that project. An orphan is an event with no extant conversation, either with
no conversation at all or with a dangling id that names a missing conversation. An orphan whose stamp
matches the current project shows by default, also under `--conv`; an unstamped or foreign-stamped orphan
shows only with `--all-projects`. `--conv ID` narrows the section to one conversation and does not widen
owner visibility: an extant conversation is selected even when it belongs to another project, while a
dangling id follows the orphan rule. A ledger written
before event ownership existed has no `events.project_id` column, so every conversationless event in it
is an unstamped orphan; it is read without migration, its conversation-backed events still show in their
project, and its historical orphans are listed only with `--all-projects`. A failed hook from an older
record that no longer appears in default status is therefore found that way.

## Roster and seats

Seats, actors and the team name come from the effective configuration (see
"Configuration" below): the shipped defaults, plus the user's replacements in `config.db`,
plus the project's selection. Nothing is copied from a sample file; a fresh installation
already has the 21 shipped seats and their actors. `roster.toml` is a retired file, read only by the
one-time import.

`anjir roster` displays the configured seats and their occupancy. `anjir whoami` displays the
current session's seat profile. `anjir standup [--since 90m|24h|7d|ISO-DATETIME]
[--all-projects]` summarizes team activity. Roster, `whoami` and the profiles also show each seat's
`division`, `reports_to` and `allowed_models` (`anjirlib/core/roster.py:219,266`); `division` and
`reports_to` are informational and grant no authority.

### Seat names and the alias window

A seat is a kind of work; an actor is one worker with one model. Several seats may list the same actor,
and one session still occupies one seat at a time. Use the canonical name whenever you type a seat
(`anjirlib/core/seat_names.py:33-50`):

| Old name | Canonical seat |
| --- | --- |
| `pm` | `project-manager` |
| `co-pm` | `senior-advisor` |
| `spec-author` | `spec-writer` |
| `ba`, `fabian` | `spec-reviewer` |
| `plan-author` | `plan-writer` |
| `plan-review` | `plan-reviewer` |
| `dry-run` | `plan-dry-runner` |
| `dev`, `arya`, `developer-routine`, `developer-standard` | `code-writer` |
| `code-review` | `code-reviewer` |
| `qa`, `luna-maya` | `behavior-verifier` |
| `helper` | `mechanical-worker` |

While the PI-N1 compatibility window is open, an old name typed as a seat operand (CLI or API) succeeds
and prints `anjir: seat OLD is renamed NEW; use NEW` on stderr; the notice never appears in JSON output.
The window is a source constant, `ALIAS_WINDOW_OPEN` in `seat_names.py:21`, shipped open because PI-N1
has no closing record; its closure event flips it in a release, never a date or a network check. After
that, an old name typed as input exits 2 with `anjir: seat OLD was renamed NEW; use NEW` and no model call.
Names already stored (project selections, configuration keys, occupancy addresses, handoffs, offers,
seat-run rows, actor ids) are never rewritten and keep resolving to the canonical seat afterwards, so
history, metrics, the Claude review guards and Pi resume are unaffected by the rename. The seat `reviewer`
is retired: its history stays readable, a new use exits 2 and names `spec-reviewer`, `plan-reviewer` and
`code-reviewer` as the choices (`seat_names.py:118-126`).

A project's selection file lists seat and actor ids under `seats` and `actors`. An omitted list takes the
installation default; an explicit list selects only what it names, and a seat or actor left out is not
added back. An old name in an older selection file selects the same seat as the canonical name.

## Configuration

Configuration is anjir-managed. It has three layers, in this order: the shipped product
defaults (`anjirlib/defaults/`, immutable, found relative to the code and independent of the
current directory), the user's full replacements of entities in `config.db`, and a project's
selection of IDs (a project file can only select IDs; it cannot change entities, paths or
authority). `config.db` and `state.db` are separate stores with separate recovery goals:
operational history versus configuration. Neither holds the other's data, and no atomic
backup of both is claimed. Nothing moves old state, config or external files for you.

### Shipped defaults

The defaults hold 21 seats in six divisions (`anjirlib/defaults/manifest.toml`), in this order:

| Division | Seats |
| --- | --- |
| manage | `project-manager`, `senior-advisor`, `process-auditor` |
| design | `external-researcher`, `spike-investigator`, `design-writer`, `ui-designer`, `spec-writer`, `spec-reviewer`, `plan-writer`, `plan-reviewer`, `plan-dry-runner` |
| build | `code-writer`, `code-reviewer` |
| test | `behavior-verifier`, `test-suite-runner`, `test-quality-auditor`, `security-reviewer` |
| operate | `system-operator` |
| documents-support | `document-writer`, `mechanical-worker` |

There is no `reviewer` seat. Each seat carries a generic brief and limit, a `division`, an informational `reports_to` (`project-manager`, null for the
manager itself), an ordered `actors` list and an `allowed_models` list. Briefs name no language or stack:
domain knowledge belongs to an actor or the project brief. The defaults hold ten actors and no default
team name.

| Actor | Model |
| --- | --- |
| `opus` | `claude-opus-5-5` |
| `sol` | `openai/gpt-6.1-sol` |
| `terra` | `openai/gpt-5.6-terra` |
| `glm` | `zai/glm-5.3` |
| `glm-kenari` | `kenari/glm-5-3` |
| `code-writer-high` | `claude-sonnet-5-5` (Claude B; hard logic, processes, security) |
| `code-writer-cloud` | `claude-sonnet-5-5` (cloud credit; independent parallel tasks) |
| `code-writer-mid` | `zai/glm-5.3` (Z.ai; pattern code and scripts, not weekdays 13:00-17:00 WIB) |
| `code-writer-budget` | `kenari/deepseek-v4-1-flash` (medium non-urgent, overnight or parallel work) |
| `code-writer-low` | `claude-haiku-5-5` (Claude B; docs, rename, tables, versions) |

`code-writer` lists the five `code-writer-*` actors in that order and defaults to `code-writer-high`;
DeepSeek is no longer the default. `terra` is not on its list: Terra stays permitted by the seat's
policy for the code-review fix route, and you assign it explicitly by editing the seat's actor list
(`anjir config export DIR; edit DIR; anjir config import DIR`) before that route is used. The other
seats start with their default actor and include the shared actors whose models their policy permits,
so a standing different-model substitute can be selected without an override. The actor descriptions
state routing facts only (lane, window, credit); they are not quota enforcement and do not promise that
Claude B, Z.ai or kenari is available at any moment.

Two cloud constraints from the ROSTER design note stay routing documentation: work that touches the runner
or tmux stays local, and the cloud credit expires on 2026-11-04 and is spent in full (there is no reserve
to keep back). No placement widens a sandbox grant.

The `manifest.toml` beside the seats carries the release version; `scripts/release.sh` keeps it equal to
the `pyproject.toml` version. A release changes only the defaults you have not replaced.

A fresh or default-selected project has no `so:empty-actors` warning. An explicit selection that filters out
every actor of a seat still gets that warning; nothing invents an actor to hide it.

### Seat policy and actor selection

A seat's `allowed_models` is its policy: the list of exact model ids it may run. An actor is the ability
side: one worker with one model. An actor placed on a seat is not a grant. `anjir seat-run` resolves the
project's current configuration at the trusted host boundary, before any model child starts and again when
the run row is inserted (`anjirlib/core/seat_runs.py:89-119`, `seat_runner.py:1112-1127,1148-1153`). It refuses
with exit 2 when the seat is not selected for the project, the requested model is not exactly in
`allowed_models` (full-id equality: `zai/glm-5.3` and `kenari/glm-5-3` are different ids), or no effective
actor of the seat has that model. The message names the seat, the requested model, the permitted models and
the available actors. `--override` does not bypass this check. A null-model legacy actor never matches and
grants no wildcard permission. Cloud and local actors on one model are one model for independence:
first-pass, develop and QA separation and the Claude review guards compare models, not actor ids.

With OpenAI quota out, work moves to a permitted substitute on a model other than the author's (Opus on
account B or Sonnet for review) without waiting for the reset; the PM records the choice. A custom seat gets
no division or `reports_to`, and its initial `allowed_models` are derived from its actors' concrete models.

### Locations

The fixed bootstrap file is `~/.config/anjir/bootstrap.toml`, expanded with the process
`HOME`. It is not looked up through `XDG_CONFIG_HOME`, the current directory or
`ANJIR_HOME`. A missing file is valid. A present file must be a TOML table with integer
`schema = 1`, optional `home`, optional `[stores]` keys `state`, `memory`, `backups`, `cache`,
and optional `[integrations]` keys `venv`, `claude_home`, `codex_home`:

```toml
schema = 1
home = "/data/anjir"

[stores]
state = "/data/anjir/ledger"

[integrations]
venv = "/data/anjir/venv"
```

Every path must be a nonempty absolute string with no NUL, CR or LF; `~` and environment
variables are not expanded in the file. Any other key is rejected, including `stores.config`:
`config.db` is not placed separately, it follows the served `state.db` (set `stores.state` or
`ANJIR_DB` to move both). The whole file is validated even when `ANJIR_HOME` overrides
`home`. A bad file, key or path is an error with exit 2 that names `bootstrap.toml` and the
key (`<document>` for a read or parse error). A writable open records a `bootstrap_read`
event (path and SHA-256, never the content) once per distinct file content. anjir never
writes the file.

Precedence, highest first:

| Location | Order |
| --- | --- |
| home | `ANJIR_HOME`, bootstrap `home`, `~/.anjir` |
| state file | `ANJIR_DB`, bootstrap `stores.state` + `/state.db`, home + `/state.db` |
| `memory`, `backups` stores | bootstrap `stores.<kind>`, else home + `/memory`, `/backups` |
| `cache` store | bootstrap `stores.cache`, else home |
| managed venv | `ANJIR_VENV`, bootstrap `integrations.venv`, home + `/venv` |
| Claude home | `CLAUDE_HOME`, bootstrap `integrations.claude_home`, `~/.claude` |
| Codex home | `CODEX_HOME`, bootstrap `integrations.codex_home`, `~/.codex` |

Location variables follow the same absolute-path rule and an error names the variable.
`ANJIR_DB=:memory:` remains the in-memory special case: it has no `config.db`, so effective
configuration is empty. An empty `CLAUDE_HOME` or `CODEX_HOME` counts as unset; an empty
`ANJIR_VENV` is invalid. Project files (`.anjir/project.toml`, the outbox and delivery
directories) stay relative to the project.

### Served-sibling isolation

`config.db` is the sibling of the **served** state file: the main filename of the open
connection, never an ambient `ANJIR_DB` or the current directory once a connection exists.
`db.connect('/elsewhere/custom.db')` uses `/elsewhere/config.db` whatever the environment says.
Two state files in one directory share one `config.db`. The first writable open of a
directory creates `config.db` and imports `roster.toml` once (below); a read-only open
(a sandbox, or a `mode=ro` connection) never creates or migrates it and exits 2 with
`config.db missing or not migrated; run any anjir command outside the sandbox once`.

### The eight commands

`anjir config` has exactly this grammar: no stdin, no prompt, no other flags.

```
anjir config show [--json]
anjir config export DIR
anjir config import DIR [--replace]
anjir config rm seat|actor|setting ID
anjir config diff seat|actor|setting ID
anjir config reset seat|actor|setting ID
anjir config acknowledge seat|actor|setting ID
anjir config import-roster [PATH] [--force]
```

A failure prints one line to stderr, prints nothing to stdout and exits 2. The line is
`anjir config: <usage>` for a grammar error (unknown KIND, missing ID, extra flag) and
`anjir: <error>` for a refusal or error from the store, the core helpers, SQLite or the
filesystem (including the terminal refusal and an invalid bootstrap).
There is no "no action" exit 1.

- `show` resolves the current directory's project and prints `project <id or ->`, then one
  line per entity, `seat|actor|setting <id> source=<default|user|user override of BASE>
  <canonical body JSON>` (the team name is the setting `team.name`), then `ignored <kind> <id>`
  for each selected ID that does not exist, and `hash <hash>`. `--json` prints one JSON document
  with the keys `schema`, `project_id`, `seats`, `actors`, `team`, `ignored`, `hash`, `sources`
  and `selection`. The hash is the first 16 hex characters of a SHA-256 over seats and actors
  only; team, sources, paths and versions are not hashed.
- `export DIR` writes **only the user's rows** (never defaults, the project or any path) and
  prints `exported configuration to <DIR>`. `DIR` must not exist or be an empty directory; nothing
  is overwritten. The layout is `manifest.toml`, `seats.toml`, `settings.toml` and
  `actors/<ID>.md` (TOML front matter between two `+++` lines, then the persona). Export
  changes no configuration, so any caller may run it.
- `import DIR` validates the whole directory and the merged installation, then upserts its
  rows in one transaction. `--replace` also removes user rows that are absent from `DIR` and
  takes the manifest order. It prints `imported configuration: seat=<n> actor=<n> setting=<n>
  removed=<n>`; the counts are affected rows, including equal-value upserts.
- `rm KIND ID` removes the user row only (revealing a default if one exists) and prints
  `removed <kind> <id>`. A shipped default cannot be removed.
- `diff KIND ID` prints sorted-key JSON `{base, default, id, kind, user}` and exits 0 even
  when the bodies differ.
- `reset KIND ID` deletes the user override of a **current** default, revealing it, and prints
  `reset <kind> <id>`. A row that is not an override of a current default is refused:
  `<kind> <id> is not an override of a current default` (use `rm` for a pure user row).
- `acknowledge KIND ID` records that you saw the current shipped default version of one **overridden**
  entity, so `anjir doctor` stops warning `config:base-changed` for it until the next shipped version
  changes it again. It prints `acknowledged <kind> <id> at default version <version>` and changes only that
  entity's recorded base version: the override body, actors, provenance and edited status stay as they were,
  no other entity is touched and warnings are not reset globally. Repeating it is harmless. For a seat the
  logical override is addressed through the canonical id or any old spelling of it. A missing entity, a
  shipped default with no override, a dropped default and the retired `reviewer` are refused with exit 2
  before any write. `diff` and `doctor` are reads and never acknowledge.
- `import-roster [PATH] [--force]` is the repair path for the roster import, below; it
  prints `imported roster: seat=<n> actor=<n> setting=<n>`.

`show`, `export` and `diff` are reads: they work for every caller, including a harness
session, and a writable open creates a missing `config.db` for them too. `import`, `rm`,
`reset`, `acknowledge` and `import-roster` need the user's terminal: a harness session (or a call with no
terminal) is refused with `config writes need the user's terminal (AD8)` before any input file
is read and before the store is touched. No option overrides this. `rm actor` and
`import --replace` that would remove an actor still named by a seat are refused with the
sorted seat IDs (a plain `import` only upserts and removes nothing; `reset` reveals the
shipped default, so it never removes an ID);
removing a seat with an active occupancy, open handover or open seat handoff is refused with
the addresses. Editing an actor's persona or model, or a seat's actor order, is allowed while
it is in use; it rewrites no history and redelivers nothing.

### Replacing a shipped default

A user row is a full replacement of the shipped entity, never a field patch. It records its
base, `<id>@<default release version>`. After a release, `anjir doctor` warns when a
replacement's base differs from the shipped version or the default was dropped. Use
`anjir config diff seat code-writer` to compare, `reset` to return to the current default,
`acknowledge` to keep the override and silence the warning for the current shipped version, and
`rm` for a replacement whose default no longer exists.

An override saved under an old seat name (for example `dev`) replaces the renamed shipped seat
(`code-writer`) rather than becoming a second seat, in every project, whichever spelling a project's
selection uses. Stored bodies, base ids and actor ids are not rewritten, and a body that predates
`division`, `reports_to` or `allowed_models` inherits the shipped values for them. A seat imported from the
old roster and never edited by you (`roster.toml` migration evidence with the owning `legacy_seat` actor) is
not an override: it contributes nothing and the full shipped seat applies, with the old text still
inspectable. Edited means a changed body; a replace of an unchanged body and an acknowledgment are not
edits. When the stored evidence cannot prove the original body, the status shows as `unknown` and the seat is
treated as a possible override. If two different edited bodies for one seat were saved before the rename,
the runtime does not pick a winner and never fails: it uses the complete shipped seat and
`config show` reports an `alias-conflict` diagnostic naming every source id and status (the originals stay in
`retained`). A new `import` that would leave such a conflict is refused with exit 2, both ids and the
export/edit/import repair steps, and writes nothing.

### The one-time roster import

The first writable open of a directory with a missing or version-0 `config.db` imports the sibling
`roster.toml` (the file beside the served state file, not one found through the home or the
current directory) and records the outcome: `roster_imported`, `roster_import_absent` (no file;
the shipped defaults apply) or `roster_import_skipped`. Afterwards the file is retired: editing
or deleting it changes nothing, and anjir never writes or deletes it.

- Every seat keeps its ID, order and fields. A seat with no `actors` key gets a legacy
  actor whose ID is exactly the seat ID, with `model` null, the seat's nickname as its name and
  its character as its persona (also for a headless position). Explicit `[actors.*]` entries keep
  their ID, name, model and persona. IDs are never slugified or merged by nickname, and no model
  is guessed. `[team] name` becomes the setting `team.name`.
- A roster that cannot be parsed or validated is **skipped**, not fatal: `config.db` starts with
  no user rows, the defaults apply, and each process prints once `anjir: roster.toml not
  imported: <error>; fix it, then run anjir config import-roster`. `anjir doctor` keeps
  warning until it is repaired.
- `anjir config import-roster` re-reads the sibling `roster.toml` (or `PATH`). Without
  `--force` it is refused with `roster already imported; use --force` after any successful
  import, and works after a skipped or absent one. With `--force` it overwrites equal IDs and
  keeps unrelated rows. A missing or invalid source exits 2 and changes nothing.
- For an installation whose ledger still needs the old seat-handle migration, only the seats
  that the import validated take part; a skipped or absent import migrates none.

### Second host

Move the configuration with text, not with the store: on the first host run
`anjir config export DIR`, copy `DIR`, and on the second host run `anjir config import DIR`
from a terminal. The export holds no paths, so the second host keeps its own bootstrap and
locations. The persona is the bytes after the closing `+++` line, unchanged: it may be empty,
multi-line or contain `+++`, and anjir interprets and reformats none of it. With the same
shipped release and the same project selection the effective hash is equal.

### Pi

Pi facts stay under the process `HOME`, `~/.anjir/pi/<native-id>/`, unless `ANJIR_PI_HOME` is
set (non-empty). They are independent of `ANJIR_HOME` and the bootstrap file, because the Pi
extension cannot read the bootstrap. To use another Pi root, set `ANJIR_PI_HOME` for both
anjir and Pi explicitly.

## Messages, hop budget, and delivery

Open a conversation with `anjir send --new --conv ID --to NAME TEXT`. Additional `--to NAME`
flags add recipients. `--max-hops N` is accepted only while opening and fixes a budget from
1 through 30; otherwise the budget starts at six hops per counterpart, grows as participants
join, and is capped at 30.

Codex writes via `anjir outbox-write` because its sandbox may not write the database. The
Stop hook runs `anjir codex-stop` and drains records from `.anjir/outbox/`. A Codex final
answer may also begin with `[reply_to=<message-id>]`.

A drain writes `.anjir/delivery/<thread-id>.json` in the project after a turn. Handle the
report, then rename it to the same name with `.read` appended. Common result statuses are:

| Status | Meaning |
| --- | --- |
| `sent` | The message was delivered. |
| `capped` | The conversation had no hop remaining. |
| `failed` | Delivery was attempted and failed. |
| `unmatched` | A reply did not match a pending question. |
| `duplicate` | The delivery was already recorded. |
| `unknown` | Delivery outcome could not be determined. |
| `outbox_failed` | The queued record could not be processed. |
| `extended` | An outbox extension was applied. |
| `handoff_saved` | A queued Codex wrap was saved. |
| `reply_failed` | A final-answer reply could not be accepted. |

`status` puts delivery failures in **NEEDS ATTENTION**. Its **UNANSWERED** section lists
sent messages that are stale, seen without a reply, or expired; it is diagnostic rather
than a delivery failure. `log` shows a sent message's reply state such as `answered`,
`unacked`, `stale`, `seen`, or `expired`.

Use `--fyi` only for a message that expects no reply. Nothing is retried automatically;
`anjir send --resend-of MESSAGE_ID` deliberately retries a previous message. `--deadline
MINUTES` applies to non-FYI sends and outbox sends.

One peer extension is available with:

```bash
anjir extend --conv <id> --reason "<reason>"
```

After that, only the user may extend from their own terminal:

```bash
anjir extend --conv <id> --reason "<reason>" --by-user
```

## Verdicts, blocks, and adoption

`send --verdict` and `outbox-write --verdict` request an explicit decision. Their reply
must start with `OK` or `blocking: <reason>`; synonyms are not verdicts.

A `blocking:` reply from reviewer R to requester S opens S's block. While it is open,
S cannot send `--fyi` in that conversation, and `anjir gate` refuses **S's** commits and
pushes in that project. A later `OK` from the same reviewer clears it only if it answers a
revision that S sent with `--verdict`. The user may waive it from their own terminal:

```bash
anjir waive --msg <message-id> --reason "<reason>" --by-user
```

If the requester is definitely dead, the block is orphaned and gates project sessions until
a live session adopts it or the user waives it:

```bash
anjir adopt --block <message-id>
```

Install Git hooks for a project with `anjir gate --install-hooks`. It creates gate entries
for pre-commit, pre-merge-commit, pre-push, and pre-rebase. This is not a security
boundary: `--no-verify` and repositories without the hooks bypass it.

## Watchers and notices

For a non-FYI Claude send, and after a Codex Stop drain with open messages, anjir starts at
most one detached watcher per sender. `anjir watch --session NAME` is the command it runs;
normally an agent does not need to start it manually.

The watcher can send informational notices such as `seen, no reply`, `dead`, `busy for 30
min`, and `expired`. They do not answer a question or approve work, and are rate-limited to
at most one notice per sender every five minutes.

## Handoffs and session start

Write a concise State / Next / Context handoff on standard input:

```bash
anjir wrap --title "<title>" <<'EOF'
State: ...
Next: ...
Context: ...
EOF
```

Bodies must be 1–8000 characters; anjir warns above 4000. Use `anjir wrap list [--all]` to
see open handoffs and `anjir wrap claim ID` to print and claim one. `--unkeyed` creates a
handoff without the caller's seat or pane key.

`anjir session-start claude` and `anjir session-start codex` are hook-only commands. On a
startup or clear, they may inject one matching handoff: first the current seat/pane, then
the prior session in that pane, then its claimed handoff or transcript tail on startup, or
finally a short open-handoff list. They inject nothing on resume or compact.

## Seat handover

A current seat holder can offer a handover with a file or the seat's open wrap:

```bash
anjir handover --seat <seat> --file <path> \
  --permission-mode auto --to <receiver-name> --backup <backup-name>
```

`--to` restricts the intended receiver; `--backup` names a registered fallback session.
The recipient runs:

```bash
anjir handover accept --seat <seat>
```

The original holder keeps the seat until acceptance. Cancel an open offer with
`anjir handover cancel --seat <seat>`; the user can cancel from their own terminal with
`--by-user`.

The `project-manager` seat can replace its own session with one command, run in the foreground in the PM's tmux pane
(a PM occupancy recorded under the old name `pm` counts as the same seat, and an already issued
`anjir handover accept --seat pm` still works with the rename notice while the alias window is open;
`refresh.py:327`, `handover.py:521`):

```bash
anjir refresh [--title TITLE] [--file PATH] [--model MODEL] [--permission-mode MODE] [--wait [SECONDS]]
```

Only the `project-manager` seat may run it. The handoff body comes from `--file` or standard input. The command refuses (exit 3)
and lists every background job the session started that is still running; `--wait` waits for them (default and
maximum 540 seconds; give the Bash call a timeout of at least (SECONDS + 60) * 1000 ms) and adds them to the
handoff. Exit codes: 0 relay started, 2 input or precondition error, 3 refused for active background jobs, 4 the
caller's seat is not `project-manager`. When it succeeds, end the turn: the relay exits the session, starts the successor in the
same pane with the caller's current model (`--model` overrides) and waits for accept; its log is
`relay-<offer id>.log` beside the anjir database. If the job check is wrong or the transcript cannot be read, use the
manual path: `anjir wrap`, `anjir handover --seat project-manager`, then pm-relay by hand.

## Pi-native boundary (PI-N1)

The Pi extension `pi-extension/anjir.ts` owns the Pi runtime and its UX: session start, facts, tool
registration, the `/anjir-refresh` command and the notices. The Python core stays the only authority for
seats, occupancy, verdicts, handovers, configuration and records; the extension holds none of it and never
retries a write. This slice does not move the PM seat to Pi and does not change Claude or Codex behavior except
for the Pi additions below. Design: `docs/specs/2026-10-26-anjir-pi-n1-design.md`; plan:
`docs/plans/2026-10-27-anjir-pi-n1.md`; retro: `docs/reviews/pi-n1-retro.md`; the PI4 disposition matrix:
`docs/evidence/pi-n1/`.

### `anjir operation`

```bash
echo '{"api_version":1,"operation":"health","args":{}}' | anjir operation --request -
```

The command reads exactly one UTF-8 JSON request on stdin and writes exactly one JSON response plus LF on stdout;
diagnostics go to stderr. `--request` accepts only `-`. Extra input after the request, a non-object request,
other keys than `api_version`, `operation`, `args`, or the JSON constants `NaN` and `Infinity` are refused. The
caller is resolved in Python with `identity.from_env`; nothing in the request names a caller. An input called
`cwd` must equal the process working directory after realpath. The command never creates, migrates or opens for
write a missing database: a missing or unreadable database or an old state version is `CORE_UNAVAILABLE`.

Success is `{"api_version":1,"ok":true,"result":{...}}`. Failure is `{"api_version":1,"ok":false,"error":
{"code":CODE,"message":TEXT,"details":{...}}}`, with no traceback or secret in `details`. The codes are closed:

| Code | Exit | Meaning | Extension handling |
| --- | --- | --- | --- |
| `INVALID_REQUEST` | 2 | malformed JSON or envelope, wrong `api_version`, unknown operation, registry input error, `cwd` mismatch | throws |
| `DOMAIN_REFUSED` | 3 | non-allow-listed operation, a write by a caller that is not a registered Pi session, or a refusal by the operation body (`ValueError`, `AnjirError`, `RosterError`) | returns the envelope as `structuredContent` with `isError:true` |
| `CORE_UNAVAILABLE` | 4 | database missing, unreadable or old; startup failure; any other exception | throws |

Allow-list. Reads, open to any identity under the registry's `ANY` rule (a registered Pi, an unregistered Pi, a
terminal, Claude or Codex): `health`, `roster`, `sessions`, `whoami`, `handoffs_list`. Writes, registered Pi
session only: `wrap`, `claim`, `handover_offer`, `handover_accept`, `handover_cancel`. The same five writes also
accept a registered Claude session through the registry, as before. `register` is not an operation (a Pi session
registers through the extension's `anjir register --harness pi` at `session_start`), and `send` stays Claude-only.
Each opened write keeps its core domain and occupancy refusals. A Pi `handover_offer` result carries the
`launch` string with launcher `pi` and no `--permission-mode`.

### Deferred tools in Pi

At extension start, in TUI mode only, the extension runs `anjir serve --schema` once and registers the allow-list
as tools `anjir_<operation>` with namespace `anjir` and `exposure:"deferred"`, with input and output schemas
generated from that document. Reads carry `readOnlyHint:true`; writes carry `readOnlyHint:false` and
`destructiveHint:true`. Each call spawns one `anjir operation --request -` in the inherited cwd and environment,
once, and parses one response.

- Trust and setup: the repository file `.pi/settings.json` holds `"defaultTools": ["+tool_search"]` so the model
  can discover deferred tools. Pi applies project settings only after the project is trusted, so trusting the
  project is a setup precondition. Load the extension as in the PI1 install notes
  (`pi -e <anjir repo>/pi-extension/anjir.ts`, or reference the file from the Pi settings); `anjir` must be on PATH
  for the Pi process.
- Failure notice: an unsupported `api_version`, a missing `anjir` executable, an invalid schema document, an
  unsupported schema, a failed registration or a failed `anjir serve --schema` registers no anjir tool (a tool
  already attempted is withdrawn with `exposure:"hidden"`) and shows one notice `anjir tools unavailable:
  <reason>`. Pi stays usable. Under `pi -p`, JSON or rpc the extension registers nothing.

### `anjir context` for Pi

A Pi caller is measured from the extension's facts file, never from a transcript or `sessions.last_model`. Facts
schema 2 (written atomically) holds session id, pid, `pid_ns` (the link text of `/proc/self/ns/pid`, or null where
the platform has none, such as macOS), cwd, `{provider,id}` model, context `{used,window}` when Pi supplied it,
idle, `endpoint` and observed-at. Schema 1 (a `provider/id` string model, no cwd) is still read. There is no
30-second expiry on the model fact; the extension republishes on lifecycle and model events and before it spawns a
child. Output:

| Case | Line | Exit |
| --- | --- | --- |
| usage supplied | `context: <percent>% (<used>/<window>) model=<provider>/<id>` | 0 |
| usage not supplied | `context: unavailable (Pi did not supply context usage) model=<provider>/<id>` | 0 |
| facts invalid, missing, dead or not matching the registered session | `context: unavailable (<reason>)` | 2 |

`<percent>` is the integer `100*used//window`. A Pi PM has no context gate (`pm_refresh_gate` is Claude-only).

### Result flags of `anjir seat-run`

```bash
anjir seat-run ... [--pi-json] [--result-root ROOT --result-file RELPATH] -- pi --mode json ...
```

The runner decides on the authorized child argv, not on the flag: a run is Pi JSON when the executable basename is
`pi` and the argv holds `--mode json` or `--mode=json`. For such a run, stdout is the evaluated JSONL log and
stderr is a separate artifact `<log-path>.stderr` (created exclusively; never merged). The verdict is set by
this fixed order and nothing else: no end, `open`; nonzero exit, `error(exit N)`; missing or empty stdout,
`no-evidence`; a non-LF-terminated or non-JSON-object line, or a last record that is not `agent_settled` with a
boolean `aborted`, `unevaluable`; `aborted`; no assistant `message_end`, `incomplete`; a last stop reason `error`,
`error(stop)`; any other stop reason than `stop`, or a final tool call, `incomplete`; and only then the last
nonempty line of the final assistant text, read by the unchanged verdict reader. These classes store the verdict
`none` (`error(...)` stores `error`) and put the class in `verdict_line`; none of them can store `ok` or
`blocking`. When both result flags are given, a regular UTF-8 file beneath the realpath of ROOT is also read
(absent then created, or a changed hash; an unchanged or outside-root file counts as no evidence). If the final
text and the fresh file both give a verdict and the two differ, the verdict is `none` with a diagnostic; a text
`none` with a fresh file `OK` records `OK`. Without the flags only the final text counts. Historical rows are
never rewritten; no prose is scanned.

### Report-file verdicts and the optional task id

```bash
anjir seat-run ... [--result-root ROOT --result-file RELPATH] [--task ID] -- <command>
```

`--result-root`/`--result-file` do not need `--pi-json`: a review brief that names its report as the result file
uses the same pair on an ordinary run, with the same rules as above (the snapshot is taken before the child
starts, and the file must be new or changed and inside the root). On a run that is not Pi JSON the pair is the
**only** verdict evidence: the verdict is `parse_verdict` of the **first nonempty line** of the fresh file, and
the child's final chat text is never read. A missing, stale or outside-root file, or a first line with no
verdict, records `none` with one `result file evidence unavailable: ...` line on stderr; a nonzero exit still
records `error`. Without the pair the whole-log scan is unchanged. Historical rows are never rewritten.

`--task ID` is optional and given at most once; `ID` matches `[A-Za-z0-9._-]{1,64}`. A repeated `--task` is an
argument error with no row, like a repeated `--brief`; an empty or malformed value is a recorded refusal (one
ended `kind=refusal` row, task NULL) that starts no child. The value is stored in the nullable `seat_runs.task`
column. When a run names a task, the Claude rules `claude-after-ok` and `claude-two-blocks` count only the runs of
the same project, slice, phase, canonical seat **and task**, and the refusal message names the task; a run without
`--task` reads the whole slice exactly as before. `model-separation`, `no-first-pass`, `no-project` and the
`senior-advisor` exemption are unchanged, and a non-Claude round still leaves the pm's rounds ledger (rule 97) as
its only count.

### `anjir seat-run-close`

```bash
anjir seat-run-close RUN_ID --reason TEXT
```

Closes one seat run whose process died without an end row, so it stops being `active` for containment. `--reason`
is required, stripped, 1-200 characters and one line. The command exits 0 and prints
`seat-run <id> closed orphan started=<UTC ISO> reason=<reason>`. It exits 2 with one stderr line naming the rule
on any refusal, and a refusal writes nothing. The refusals are checked in this order against the row as read
inside the write transaction. `unknown-run` (no row with that id), `already-ended` (`ended_at` is not null) and
`refused-row` (a recorder refusal row, which never ran a child) come first. Then `too-recent` and `process-alive`
follow the row's shape. A row that recorded a `leader_pid` is judged by that child: a `leader_pid` that is a
live process whose start matches the stored `leader_started_at` refuses `process-alive` at any age; otherwise (the
leader is dead, or the pid is reused with a different start) the run is closable once `started_at` is strictly
older than 60 s before now, else `too-recent` names that 60 s bound, and `runner_pid` is never consulted because
the shared `seat_runner --serve` daemon outlives the run. A recorded `process_group` that is not NULL also
refuses `process-alive` while that group still has a live member (`os.killpg(pgid, 0)` succeeds; a missing group
means gone and a permission error means alive), and the explanation names the group, so a tree that is still
ending is never closed as an orphan. A row with no `leader_pid` keeps the older rule:
`too-recent` when `started_at` is not strictly older than the 24-hour window `anjir metrics` uses, then
`process-alive` when `runner_pid` is a live process whose start is at or before the row's `started_at` (a dead
pid, or a reused pid with a later start, does not refuse). On success
the same transaction writes exactly `ended_at`, `exit_code` (NULL), `verdict` (`error`) and
`verdict_line` (`orphan closed: <reason>`), changes no other column, and appends the normal run-close competence
event where a normal end writes one, so the run counts as an error rather than a success. Containment needs no
change: the closed row is ended and follows its existing precedence.

### Pi refresh

Inside the Pi session, `/anjir-refresh {"title":"...","body":"..."}` or `/anjir-refresh {"file":"..."}` runs
exactly one command, `anjir pi-refresh [--title T --body B | --file F]`. TypeScript builds no launch line and
picks no branch; it shows Python's own output as one notice. Exit codes: 0 relay started, 1 the relay window did
not start (the offer stays open), 2 a precondition refused.

Python checks, in this order and before any write: a registered Pi session; a held seat; no open offer; inside
tmux (`refresh: not inside tmux; use anjir wrap and anjir handover`); a tmux binary (`tmux not found`). For the
`project-manager` seat it then reads `tmux show-environment` and `tmux show-environment -g` on the sender's
socket and refuses, naming the key, if either sets any of `PI_CODING_AGENT_SESSION_DIR`, `PI_CODING_AGENT_DIR`,
`PI_SESSION_DIR`, `PI_CONFIG_DIR`, `XDG_CONFIG_HOME` (a line `<key>=<value>` counts as set even with an empty
value; a `-<key>` line does not; each environment is judged alone), and it requires a nonempty
`ANJIR_PI_REFRESH_COMMAND` carrier. For every seat it requires the sender's current Pi model from the facts as
`provider/id`. Only then does it write the wrap (or take `--file`), create the ordinary core offer and start the
detached relay `anjir pi-refresh-relay` in its own tmux window (log `pi-relay-<offer id>.log` beside the anjir
database). A refusal prints its reason and the manual path `anjir wrap`, then `anjir handover`, and leaves no
handoff, offer, relay or launch line.

The relay opens a new window in the sender's tmux session with the sender's cwd, `ANJIR_DB` and a nonempty
`ANJIR_PI_HOME` (plus the sender's `PI_CODING_AGENT_DIR` for a non-pm seat that sets it), types the launch line
there, and waits in order: the core accept (`handovers.state`, 120 s), the accepted-notice outcome (120 s), the
sender's facts `idle` (120 s). Only then does it send `/quit` to the sender's pane and wait at most 60 s for the
sender to go. The launch line is `pi --model <provider/id> <accept prompt>` for a non-pm seat. For the pm seat it
is `<ANJIR_PI_REFRESH_COMMAND> --model <provider/id> <accept prompt>`, where the carrier is the per-session script
that `pm-launch` writes for a Pi PM (`<anjir home>/bin/anjir-pm-pi --project-root <root> --worktrees-root <dir>
--model <launched-model> -- <pm executable>`). The successor therefore starts with the sender's current model,
while the carrier keeps the launched model in its wrapper `--model`; known limit, as for Claude: the successor's
pm-session row `model` column holds the launched value. No `--permission-mode` is ever added.

Failure and manual recovery (the seat only moves at core accept, so a failed relay never leaves two holders):

- The relay window or a launch `send-keys` fails, or there is no accept within 120 s: the offer stays open, the
  sender stays alive and the launch line is shown; type it in a new window of the same tmux session, or cancel
  with `anjir handover cancel --seat <seat>`. After the sender has exited, cancel with
  `anjir handover cancel --seat <seat> --by-user`.
- No accepted-notice outcome or no sender idle within 120 s, a failed `/quit` send, or the sender still alive 60 s
  after `/quit`: the accepted state stays, the sender stays alive, and the reason is written to the relay log and
  its window. Quit the sender by hand.
- A successful refresh emits no `sender_dead` and no `handover_unowned`; the accepted notice uses the normal
  routing.

A pm refresh does not apply `pm_refresh_gate` and does not change the C4 pane lineage; the tmux resolver is used only
by `anjir refresh`, `anjir pi-refresh` and their relays. `handoffs.TMUX_BIN` stays the literal
`/opt/homebrew/bin/tmux`.

### The accepted notice for a backup

The `accepted` notice body follows the selected recipient; routing, the `(as backup for <seat>) ` prefix and the
tail are unchanged. Configured backup who is the receiver: `handover of <seat> accepted by <receiver-native-id>; you
are the backup recipient and now hold <seat>.` Backup who is not the receiver: `... you are the backup recipient and
do not hold <seat>.` The sender: `... you no longer hold <seat>.`

### Acceptance evidence

Committed: `docs/evidence/pi-n1/` (the PI4 disposition matrix over 12 requirements, 246 rules and 17 hooks, its
generator, its validator and the byte-equal PI4 inputs with `MANIFEST.md`), the unit commands named in section 7
of the spec, and `scripts/pi_n1_live_driver.py`. Live evidence is untracked
(`.devrun/pi-n1/facts/acceptance/`, not part of the repository) and is summarized in
`docs/reviews/pi-n1-retro.md`. On the VPS as `dev` through PX8 the live cases `tools`, `context`, `verdict`,
`seat-result` and `refresh` ran; on the Mac the four cost cases (`pi-first`, `pi-workflow`, `claude-first`,
`claude-workflow`) ran. The cost runs record raw usage and are not a savings claim: the harnesses and models
differ, and nothing here states that Pi is cheaper.

## Local API

`anjir serve [--host 127.0.0.1|localhost] [--port NUMBER]` starts the localhost server.
`anjir serve --schema` prints the registered contract. The current API offers `health`, the
read operations `roster`, `whoami` and `config_show`, and `/v1/events`, requires the local
bearer token, and refuses writes with `403`. `roster` and `whoami` are recorded-state reads:
`roster` returns the seats and their recorded occupancy from the effective configuration of
the served database, and `whoami` returns the supplied identity's recorded session and seat.
Neither probes liveness. `config_show` returns the `anjir config show --json` document for
the calling session's recorded project (no project for a terminal or unknown session). A
configuration error is returned as an error, never as an empty roster. There is no
configuration write operation.

## Packaging

`anjir` runs from a uv-managed Python 3.12 venv at `~/.anjir/venv` through a wrapper at
`~/.anjir/bin/anjir`; `~/.local/bin/anjir` symlinks to the wrapper. (These are the default
locations; `ANJIR_HOME` and `bootstrap.toml` move the home, the wrapper directory and the
venv.) The installer and the wrapper ask the system `python3` for these locations through
`python3 anjirlib/core/paths.py home|state|venv`, which needs `tomllib`: install needs a system
Python 3.11+ on `PATH`, next to the product's Python 3.12+, and refuses before writing
anything otherwise. PX8's own artefacts (the `anjir-pm-*` wrappers and the Seatbelt helper)
stay at the fixed `~/.anjir`. The repo itself supplies
`anjir.py`—the venv only supplies the interpreter, so edits in the checkout are live and there
is no build step. `sh scripts/install.sh` renders the wrapper, installs the venv, and wires the
symlink; `sh scripts/install.sh --render-only` renders only the wrappers (used by tests).

## Contained seat runs (PX8)

A headless seat runs only through `anjir seat-run ... --log .devrun/<slice>/<file> --brief <brief>
[--resume-run RUN_ID] [--stack STACK --tier TIER] -- <command>`, from a git root (developer worktree or PM-created clone).
A detached runner starts the command in a write sandbox: Seatbelt (`sandbox-exec`) on Mac,
bubblewrap plus strace on Linux. The one write policy is `anjirlib/core/seat-write-list.json`;
each run also gets its own area under `/private/tmp/anjir/` (Mac) or `/tmp/anjir/` (Linux), and
a self-test before the command proves the sandbox refuses an outside write. Brief, `--resume-run`
(Pi only), refusal rows and run areas: `docs/process.md` §2.6 and §2.18.

### Upgrading while a runner is running

The runner is a long-lived daemon, and an install never touches it: `sh scripts/install.sh` publishes the
wrapper and the venv and leaves any running runner serving the code it loaded when it started. Each runner
records the digest of that code in `runner.json` as `code_digest`, and an installed client — one whose own
checkout is the checkout the wrapper names in its exported `REPO` — compares that digest with its own. When the
builds differ, the client prints one line on stderr and carries on:

```
anjir: a newer build is installed; restart the runner when idle
```

The request is still served by the running runner, on its old code; nothing is refused, retried or replaced, so
the same line appears on each such request until the runner is restarted. `anjir pm-launch` prints the same
line when it launches a PM, and `anjir status` shows it as a `RUNNER` line. A client that is not an installed
client, such as a worktree process or a copy run from another checkout, prints nothing, because it does not name
an install; neither does a client that cannot read the runner's identity. This check only ever prints a line:
a seat run, a PM launch and `status` behave the same whether it can read an identity or not.

Restart when no seat run is running, with the route that already exists. Identity and idleness both have to be
proved before a signal is sent; a stale record can name a pid the host has since reused, and an idle ledger or
one project's containment result does not show that the recorded pid is still the runner.

1. Prove the endpoint owner and the record name the same live daemon: read `runner.json` (in
   `/private/tmp/anjir-runner-<uid>/` on Mac, `/tmp/anjir-runner-<uid>/` on Linux) and confirm all three of
   these. Its `pid` is alive. The process's start time still matches the record's `start` epoch (compare
   `ps -p PID -o lstart=` with the record, allowing the one-second `ps` granularity) — a reused pid passes the
   liveness check alone but never this one. And that pid holds the socket at the endpoint path the record
   names, for example from `lsof -p PID`; a check that cannot answer has proved nothing. If the record is
   missing or unreadable, the pid is gone or reused, the start identity differs, or socket ownership is
   unproved, the record does not name a daemon you may signal: wait and re-check, or refuse the operation
   rather than signalling.
2. Prove idleness host-wide, across every project on this host, not just the slice or project in front of you:
   run `anjir containment` for the affected slice and read the seat ledger for affirmative evidence that no
   seat run is live anywhere, including runs of other projects that share this runner. A single project's
   containment exit 0, its ledger state, a null end time, or a missing end row alone is not that proof.
3. Only with both proofs in hand, signal that confirmed pid. The daemon takes the default SIGTERM
   disposition, so its socket and record are left for the next start to reclaim. If either proof cannot be
   established, wait and re-check or refuse; never signal a pid you cannot tie to this daemon and this idle
   state. Then start the new runner by launching a PM, `anjir pm-launch ...`, which bootstraps the host runner
   from the installed checkout; there is no separate start command. Nothing here ends a running seat run or
   stops the Mac stream recorder, and a restart is never automatic: a seat that is running keeps its sandbox
   and its run until it ends.

`anjir containment --root ROOT --slice SLICE --stamp FILE` reads the slice's seat rows since the
stamp's mtime: exit 0 when every run had a sandbox and a passing self-test (`seats=0` passes),
exit 1 when that evidence is missing or failed, exit 2 on bad input or an active run. Denied
writes are listed but never change the exit. `sh scripts/gate.sh SLICE SCRATCH REF
EXPECTED_TESTS` runs it before the suite; it has no override (§2.16).

The PM starts its harness through `anjir pm-launch --project-root ROOT --worktrees-root DIR
--model MODEL -- <claude|pi argv...>`, or the installed wrappers `~/.anjir/bin/anjir-pm-claude`
and `~/.anjir/bin/anjir-pm-pi`. PM grants are wider than seat grants and never replace seat-run.

`anjir pm start [--harness claude|pi] [--model MODEL] [-- extra harness argv]` is the short form, run from
inside a repo. The project root is the git toplevel of the working directory (exit 2 outside a git
repository), the worktrees root is `~/work/worktrees/<repo name>` (created when absent; the main repository's
name, taken from the git common directory, also when run from a linked worktree), and the launch is the
`pm-launch` path above, unchanged: `claude --model MODEL --permission-mode auto <extra>` or
`pi --model MODEL <extra>`. The extra argv follows `--`; a `--permission-mode` in it replaces the `auto`
default, and a `--model` in it is refused (use `pm start --model`).

- Harness and model: a given `--harness`/`--model` wins, then the choice remembered for the project, then the
  first-use default, which exists only for Claude (`claude-opus-5-5`). Pi has no default: without a given or
  remembered model it refuses with exit 2 and names `--model`. A remembered model belongs to its harness, so
  naming another harness drops it. A default is never written down. With only `--model` given, the harness is
  derived from the model id (`claude-*` is Claude, `provider/model` is Pi), replacing a remembered harness. The
  pair must fit: a `provider/...` model under Claude, a `claude-*` model under Pi, or any other id shape is
  refused with exit 2 before anything is written, and a remembered pair that does not fit is refused, not used.
- Remembering: a given flag is stored per project id in `pm-start.json`, a sidecar file beside the state
  database (so it follows `ANJIR_DB`). It is not part of the ledger: no `user_version`, table or column, so an
  older runner ignores it. A missing or invalid file counts as nothing remembered and is replaced by the next
  write. A refused choice is not remembered.
- Policy: the model must be one of the effective seat `project-manager`'s `allowed_models` with an effective
  actor (the same check `seat-run` applies); otherwise exit 2, and the message lists the permitted models and
  the available actors. The shipped seat allows `claude-opus-5-5` (actor `opus`) and `openai/gpt-6.1-sol`
  (actor `sol`).

`pm start` itself writes no occupancy; the started session takes the seat. For that, `pm start` appends one
initial prompt as the last harness argv: claude `Run: anjir register --name project-manager`, pi
`Run: anjir register --harness pi --name project-manager`. The prompt is not appended when the extra argv (after
`--`) already holds a positional prompt of your own, or holds `--resume`, `-r`, `--continue`, `-c`, `--print` or
`-p` (exact tokens, or the `--resume=...` form): a resumed or print session keeps its own input and does not
register by itself. The end command is `pm done`.

`anjir pm done --title TITLE` (body on stdin) closes the PM lifecycle from inside the PM session. It writes the
handoff keyed to the project-manager seat, then releases the seat. Only the session holding `project-manager` in
this project may run it; any other caller exits 2 and nothing is written. A sqlite or OS error exits 1 and names
the saved handoff id. The next PM receives the handoff on `anjir register --name project-manager`. The worktrees,
branches and the remembered `pm start` choice stay; close the harness session afterwards. A Pi PM has no context
gate; its refresh is the explicit `/anjir-refresh` command (see "Pi-native boundary (PI-N1)").

A full `sh scripts/install.sh` also renders the PM wrappers and checks the host prerequisites:
on Mac it compiles `~/.anjir/lib/seat_sandbox_check.dylib`; on Linux it requires `bwrap`
0.12.0 and strace with the needed options. The installer finds `bwrap` on PATH, while the runner
always executes `/usr/bin/bwrap`: on a host where PATH finds another copy, check
`/usr/bin/bwrap --version` by hand. It never elevates, so the system packages (bubblewrap,
AppArmor userns profile) are a separate operator step (§16 of
`docs/specs/2026-10-17-anjir-px8-design.md`).

Limits: containment restricts writes only, not reads or networking. External servers are
outside the seat tree, PM grants are wider, shared harness and cache paths stay shared, Mac
denial reporting is best-effort, Linux paths may be inaccurate and Linux parent grants are
wider, and a developer seat can still write the operator files under its cwd's
`.devrun/<slice>/`.

The wrapper's broken-venv rule:

| command                              | broken venv exit | notes                          |
|---------------------------------------|:---:|-----------------------------------------|
| `gate`                                 | 0 | `anjir gate: venv broken (run uv sync); NOT gating` (only the bare `gate`; `gate --install-hooks` etc. exit 2 like any other command) |
| `session-start`, `codex-stop`          | 0 | names the fix on stderr; never blocks a session or turn |
| anything else (e.g. `status`, `doctor`)| 2 | one stderr line naming the venv/repo, that the checkout may have moved, and the fix |

The fix hint on the `session-start`/`codex-stop`/other-command lines is the installer:
`sh '<repo>/scripts/install.sh'` (re-running it re-syncs the venv and re-renders the wrapper).

When broken, the wrapper touches a marker file `venv_was_broken` next to the database
(the directory of the resolved state file, see "Configuration"; none for `:memory:`); the next run through a *working* venv turns that
marker into an event `venv_was_broken` (`anjir standup` then shows "venv was broken (hooks and
gate skipped)..."), and removes the marker. `anjir doctor` reports `fail  venv` for a missing or
non-executable venv Python, `warn  venv` when the current run isn't using the venv (normal for
hands-on tests: `uv run --project <worktree> python anjir.py ...`), and `ok  venv` otherwise.

`anjir doctor` also reports `warn  gate hooks` when a repo's pre-commit hook is still in the
older, pre-wrapper form (calls `python` on a non-`.py` `A=` path, i.e. the wrapper): run
`anjir gate --install-hooks` in that repo to move it to the current direct-wrapper form.

Rollback to the old direct-`.py` invocation: `ln -sfn <repo>/anjir.py ~/.local/bin/anjir`. The
venv can stay; nothing reads it once the symlink points elsewhere.

After moving the checkout to a new path, run `sh scripts/install.sh` again—the wrapper records
the repo path at render time, so a moved checkout is a broken venv (`anjir doctor` names the
missing path) until it is re-rendered.

`anjir gate --install-hooks` writes gate hooks that exec the wrapper (or, for a `.py` entry
point, invoke it with `python3`); reinstalling rewrites a hook already carrying anjir's marker
whose content differs (e.g. an older hook form), so any local customization belongs in
`<hook>.local`, never in the marked hook body itself, which `anjir gate --install-hooks` may
overwrite on the next reinstall.

## Competence: stack and tier labels

Each task has a stack and a tier. `anjir` judges an actor from immutable result events, not from a
setting, and refuses a `develop` run whose actor is outside its competence for that stack and tier. The
seat's `allowed_models` (what a job permits) and competence (what a worker can do) stay two separate
answers: neither changes the other, and no competence event changes the effective configuration hash.
Rules for plans and briefs: `docs/process.md` §2.24.

### Labels on `anjir seat-run`

- `--stack STACK` matches `[a-z][a-z0-9-]{0,19}`; `--tier` is `low`, `mid` or `high` (`low` < `mid` <
  `high`). Give both or neither. One alone, a repeat of either, or a bad value exits 2 before the CLI
  contacts the runner.
- Phase `develop` needs both. The host runner refuses a `develop` request without them, naming the missing
  flags, and `--override` never bypasses that refusal or any competence refusal.
- On every other phase the labels are optional and are never a reason to refuse: they are stored on the run
  row and feed the events written when the run closes. No event is read and `decide` is not called for
  those phases.
- With neither flag the request is byte-identical to one sent before this feature. With both it carries one
  extra key, `competence`. A runner built before 0.29.0 runs an unlabelled `develop` unchecked and refuses a
  labelled one with `unknown run payload fields: competence`, so restart idle runners before any `develop`
  run.

### Events

The ledger table `competence_events` is append-only (triggers abort UPDATE and DELETE). Nothing computed is
stored. Every event has a random id, a machine id (file `machine-id` beside the ledger, created once, mode
0600), a time, the actor, the exact model id, stack and tier, a source and a result.

| Kind | Source | Written by |
| --- | --- | --- |
| `run` | `real-task` | run close of a labelled `develop` run with an actor: `ok` for verdict `ok`, `fail` for `blocked` or `blocking`, `neutral` for `error` or `none` |
| `review` | `review` | run close of a labelled `first-pass`, `code-review` or `qa` run of seat `code-reviewer` or `behavior-verifier` with verdict `ok` or `blocking`: one event per distinct (actor, tier) of the stack's `develop` runs since its previous review |
| `calibration`, `defect` | `calibration`, `production-defect` | `anjir competence` |
| `declare`, `retire`, `reinstate` | `decision` | `anjir competence` |

A failed event append rolls back alone: the run still closes with its own exit code and verdict, and one
diagnostic line is printed.

### Ceiling and status

The ceiling of actor A for stack S is the latest `declare` for (A, S), else the latest for (A, `*`), else the
shipped baseline row: `code-writer-high`, `code-writer-cloud`, `code-writer-mid`, `code-writer-budget`,
`opus`, `sol`, `terra`, `glm` and `glm-kenari` at `mid`, `code-writer-low` at `low`. A wildcard declare and
the baseline never exceed `mid`. `high` needs a stack-specific `declare` of `high`, or a `proven` record at
`high` and no stack-specific declare; a stack-specific lowering withdraws it.

Status of a cell (actor, stack, tier), first match wins: `retired`, `probation`, `stale`, `proven`,
`unproven`. The numbers are the constant `THRESHOLDS` in `anjirlib/core/competence.py`; their basis is the
replay `.devrun/competence/replay.txt`, which was thin, so they are conservative:

| Name | Value |
| --- | --- |
| source weights (`calibration`, `review`, `real-task`, `production-defect`) | 0.5, 1, 2, 4 |
| `half_life_days` | 30 |
| `proven_n`, `proven_fail` | 15 non-neutral, non-calibration events; weighted fail fraction below 0.25 |
| `window`, `probation_fail`, `probation_min` | the last 10 non-neutral events; fail fraction at least 0.5; at least 3 events |
| `defect_days` | 60 (a `defect` enters probation at once) |
| `unused_days`, `retest_n` | 60; 3 `ok` events of the current model |

- `retired`: the latest `retire` or `reinstate` of the actor is `retire`.
- `probation`: entered by the fail fraction (with at least `probation_min` events) or by a young `defect`;
  left only when `retest_n` `ok` events of the actor's current model are newer than the latest `fail` or
  `defect` (`calibration` counts). A model change never erases it.
- `stale`: an event of another model with fewer than `retest_n` current-model `ok` events, or the latest
  event older than `unused_days`.
- `proven`: `proven_n` real events below `proven_fail`. Calibration alone never proves.

### Admission at the host runner

Only for phase `develop`, after the seat policy passes, at the precheck and again under the insertion
lock. Candidates are the seat's actors whose model equals the requested model. A candidate's effective
ceiling is lowered below the lowest tier where its cell is on probation. If any candidate is `retired` or on
probation at or below the requested tier, every candidate is refused. Otherwise the first candidate the
table admits runs: no ceiling or a tier above it is refused; `stale` at `high` is refused; `stale` at `low` or
`mid` and `unproven` are admitted with one notice line (printed once, at the precheck); `proven` is
admitted. A refusal exits 2, starts no model, writes one ended refusal row and names the seat, model,
stack, tier, each candidate's declared and effective ceiling, status and cause, and the actors that would
fit.

### `anjir competence`

| Command | Does |
| --- | --- |
| `fit --seat SEAT --stack S --tier T` | per effective actor of the seat: model, lane (`claude`, `codex`, `kenari`, `zai`, `?`; static, no quota read), whether the model is in `allowed_models`, declared and effective ceiling, status, score, age of the latest event, and the admission decision with its reason. Same function as the host refusal. |
| `show [ACTOR]` | every cell with events, with the count of `neutral` events |
| `declare ACTOR --stack S\|* --tier T` | ceiling claim; `*` only here and never with `high` |
| `calibration ACTOR --stack S --tier T --result ok\|fail` | a calibration result |
| `defect ACTOR --stack S --tier T [--run RUN_ID]` | a production defect; the run must exist with that actor |
| `retire ACTOR`, `reinstate ACTOR` | take an actor out of use, bring it back |

`fit` and `show` also work against a read-only or an unmigrated ledger. `declare`, `calibration` and
`defect` need the user's terminal or a caller occupying `project-manager`; `retire` and `reinstate` need the
user's terminal. A refused write exits 2 and writes nothing. ACTOR must be an installation actor; the event
records its model at write time and who wrote it.

## Sync: events and seat differences between machines

Each machine keeps its own append-only competence events. `anjir sync` exchanges them through one hub: a
directory on a remote host reached over ssh (`events.jsonl`, one JSON event per line, and `seats/<machine-id>.json`,
one seat snapshot per machine). There is no service and no daemon; sync is a command that `project-manager` or
the user runs (`docs/process.md` §2.25). Scores are never exchanged; each machine recomputes standing from the
union of events. Sync changes no `config.db` byte, no schema and no runner payload.

### `anjir sync`

| Command | Does |
| --- | --- |
| `hub [SPEC \| --clear]` | print, set or clear the hub. SPEC is `TARGET:PATH`; TARGET matches `[A-Za-z0-9._@-]+` and does not start with `-`; PATH matches `[A-Za-z0-9._/-]+`, does not start with `-` or `/`, has no `..` segment, and is relative to the remote home. It is stored in the file `sync-hub` beside the ledger (per home, so `ANJIR_DB` homes stay separate). Setting or clearing needs the user's terminal; clearing also removes `sync-state`, and a different SPEC removes it too. An invalid or refused call exits 2 and writes nothing. |
| `sync` | pull, merge, push, in that order. Prints one line: hub, lines read, events added and known, `invalid`, `newer` and `partial` counts (with the first line numbers), events pushed, hub clock skew; a warning line when the skew exceeds 60 s; then seat differences. Exit 0 on success even with skipped lines, 1 on a transport failure with the cause, 2 on refusal or usage. With no hub it exits 2 and uses no network. |
| `status` | read-only, works against a read-only ledger, no network: hub or "no hub", time since the last success and its skew, the number of events and machines, and the event count per machine. |
| `seats-export MACHINE DIR` | reads that machine's seat snapshot from the hub (MACHINE is a full id or a unique prefix of at least 8 hex), validates it, writes it as a portable configuration directory with the config codec only when DIR does not exist or is an empty directory, and prints the command `anjir config import DIR`. It never imports. |

`sync` and `seats-export` need the user's terminal or a caller occupying `project-manager`; any other caller
exits 2 before anything is read or written. The only network use is
`ssh -o BatchMode=yes -o ConnectTimeout=10 -- TARGET COMMAND` with a 30 s limit per call: no password prompt,
no stored credential, no other protocol. The validated PATH is placed single-quoted in a fixed command text.

### Events on the hub

- A hub line holds the 18 event fields plus an integer `v` (this build writes and reads only `v` = 1), sorted
  compact keys, at most 8 KiB. Every pulled line is checked field by field before it is inserted. A line is
  `valid`, `invalid` (not JSON, wrong type or value, over 8 KiB) or `newer` (`v` above 1, or an unknown key);
  `invalid` and `newer` lines are counted and never merged. A last line without a newline is `partial` and
  ignored for this sync. A pull is refused whole (exit 1, nothing merged) when ssh fails or times out, when
  `events.jsonl` exceeds 32 MiB, or when a seat snapshot rule below is broken.
- Valid events are inserted with `INSERT OR IGNORE` in one transaction; a row the ledger already holds counts
  as `known`. Authority is checked where an event is written, not at merge: anyone who holds the ssh target can
  append a valid-looking `retire` or `declare` (spec open question 1).
- Push sends every local event whose id the same pull did not return, in (`at`, `id`) order, under `flock` on
  the hub. The hub holds nothing that is not in some machine's ledger: an emptied hub is refilled by the next
  sync, and a wiped ledger regains its events from the hub. A failed push keeps the merge and is retried by the
  next sync.
- Clock skew is the hub clock minus the midpoint of the local time before and after the pull. Over 60 s it is a
  warning and is stored; no `at` is rewritten and the (`at`, `id`) order is unchanged.

### Seat differences

Each machine publishes its own seat and actor definitions (the user-layer records of `anjir config export`,
at most 256 KiB, never the shipped defaults, settings, paths or credentials) as `seats/<machine-id>.json`, only
when they differ from the copy already on the hub, and never writes another machine's file. Pulled snapshots are
validated like events (at most 64 files; a bad name, a `machine` that differs from the file name or an unknown
field is `invalid`; a higher `v` or another top-level key is `newer`). `anjir sync` lists, for every valid
snapshot of another machine, one line `seat|actor ID FIELD: machine <first 8 hex>` per differing field and per
id present on one side only (values shortened to 60 characters, at most 40 lines, then `+N more`). Nothing is
written. Adoption is the user's `anjir config import` (or `seats-export` and then that import).

### The age line and the admission notice

A fully successful sync writes `sync-state` (hub, time, skew; mode 0600, atomic replace); a failed sync leaves
it as it was, and an unreadable or malformed file reads as "never synced". `anjir competence fit` and
`anjir competence show` end with one of these lines, read from the two files beside the ledger with no network
call and no write:

- `events: local only (no hub)`
- `events: never synced with HUB`
- `events: synced AGE ago with HUB`, followed by `(hub clock skew +N s)` when the skew exceeds 60 s

When a hub is set and the last success is missing or older than 24 h, an admitted run that is labelled or in
phase `develop` prints the same line once as a notice, together with the competence admit notice. With no hub
it prints nothing. It reads only `sync-hub` and `sync-state`, makes no network call, and in no case changes an
admit or a refuse decision, the exit code or the refusal text.

Upgrade: set the hub with `anjir sync hub` on every machine. A machine on a build before this one keeps
working and is simply not synced; no runner restart is required.

## Office web view (R3, extended in R3.1)

The office web view is a local, read-only page: five read operations on the existing registry, a static page served
by `anjir serve`, and `anjir ui`, which prints the page's token-bearing link. Nothing here writes: the page sends
no request to a write operation, HTTP writes still answer `403`, and Pi's allow-list is unchanged. R3.1 (slice
`r3-1`) replaced the first-cut page with the six-region console (Needs you, Unanswered, Projects, Floor, Recent
seat runs, Competence) served from the committed static build, on the same operations.

### The read operations the page uses

All are kind `read`, use default principals, need the existing bearer token like every other `/v1/*` route, and
appear in `anjir serve --schema`. Their output schemas are closed (`additionalProperties: false`): a result
carries exactly the fields below and nothing else. A bad input value is a `ValueError`, answered as `400` with
its message; a missing token is still `401` and a write is still `403`.

- `status` — input `{all_sessions?: boolean, dead_older_than_days?: integer}` (no other key). Result
  `{now, sessions, hidden_dead_auto, projects, hidden_dead_old}`. Every session of every project, judged with the
  installation roster and actors (`config.effective(conn, None)`), not the cwd project's selected roster; liveness
  and the live model come from the core adapter map read at call time. Each session item has exactly `name, seat,
  actor, actor_id, nickname, position, harness, alive, model, model_source, project_id, last_seen`. `last_seen` is
  captured from the same session row in the loop that builds the row, never joined back by name, so a concurrent
  bind or rename cannot fail the join or mix timestamps; `actor_id` is captured with the same row (R3.1 R1), so
  the desk actor line correlates with Runs and Competence by id, never by name. `hidden_dead_auto` counts the dead
  default-named sessions that `all_sessions: true` adds to the list. `dead_older_than_days` (R3.1) additionally
  hides dead sessions older than that strict day cutoff — a supplied value below 1 is refused — and counts them
  per project in `hidden_dead_old` (an array of `{project_id, count}`); the page sends 7 by default and `{}` when
  the Show dead over 7 d toggle is on. `projects` labels every known project id from its own read, independent of
  the filters; the page's project strip falls back to the display key when a project has no label.
- `inbox` — input `{older_than_days?: integer}` (no other key). Result `{now, open_verdicts: {items, not_migrated},
  unanswered: {items, more, hidden_old}}` over all projects, from the same functions the CLI uses, with the same
  late adapter read. Every item also carries `project_id` of its conversation, `null` when the conversation has
  none, and the nullable `sender_kind`/`recipient_kind` (`seat`, `session` or null; R3.1 R3) — the page prints a
  kind word only for a known kind and never guesses one. Item shapes:
  - open block: `kind` = `block`, `conv_id, msg_id, sender, requester, created_at, body, project_id`;
  - pending verdict request: `kind` = `pending`, `conv_id, msg_id, sender, recipient, reply_state, updated_at,
    project_id`;
  - unanswered message: `conv_id, msg_id, sender, recipient, state, updated_at, body, project_id`.
  `not_migrated` is true for a read-only ledger without the verdict columns. `older_than_days` (R3.1) hides
  unanswered messages older than that strict day cutoff — below 1 is refused — and `hidden_old` counts them;
  `more` counts the unanswered messages beyond the 20-item display cap. The page sends 7 by default and `{}` when
  the Show messages over 7 d toggle is on; the two toggles mark only their own source dirty, and a late answer to
  an older filter is discarded without blocking the latest read. Message bodies are returned; the `error` text of
  attention items and the `detail` of undelivered events never is.
- `runs` — input `{slice?: string, limit?: integer}`. Result `{runs}`: the `seat_runs` rows whose kind is null,
  `seat` or `refusal` (never a `pm-session` row), newest first by (`started_at`, `id`), at most `limit` rows.
  `limit` defaults to 50; below 1 or above 200 is a `ValueError`, as is a `slice` that does not match
  `seat_runs.SLICE_RE`. Each item has exactly `id, slice, phase, seat, model, actor, project_id, kind, stack,
  tier, started_at, ended_at, exit_code, verdict, verdict_line, override_reason, containment`; `seat` is
  canonical, a column the ledger lacks is null, and a ledger without the table gives `{"runs": []}`. The page
  reads this operation twice with two distinct bodies: the Recent seat runs panel sends `{limit: 50}` (plus the
  exact `slice` when one is set), while the Projects strip sends `{limit: 200}` and never takes the slice, so a
  slice change repaints only the Runs panel and never the strip's latest-run figures.
- `competence` — input `{actor?: string}`. Result `{now, rows, actors, sync}` with the rows `anjir competence show
  [ACTOR]` prints, from the same `competence.show_report` call with the installation actor models: each row has
  exactly `actor, stack, tier, model, status, score, events, neutral, age_days, declared, ceiling`. `actors`
  (R3.1 R4) is the full configured actor list, one `{id, name, model}` entry per actor in configuration order —
  never a persona, source, hash or selection — so Runs and the Floor can name an actor from its id; a configured
  name falls back to the id and a missing model to null. An input actor filters the evidence rows only. An actor
  that is neither an installation actor nor in any event is a `ValueError` naming it; an unmigrated ledger gives
  `rows: []`. `sync` is the ledger's sync state: `{hub: string|null, synced_at: number|null, skew: number|null}`,
  where `hub` is the stored hub spec (null when there is none); `synced_at` and `skew` come from the stored state
  only when its `hub` equals the spec (null otherwise, the CLI's "never synced" case).

The operations return only the R1-R4 field allow-lists: no `socket`, `native_id`, `cwd`, handover
`from_native_short`, attention `error`, undelivered-event `detail`, and from `seat_runs` none of `command`,
`cwd`, `log`, `run_area`, `pi_session_dir`, `pf_json`, `write_list_json`, `self_test_detail`,
`containment_detail`, `refusal_reason`, process ids or `harness_ref`. This is field selection, not redaction of
stored free text: `verdict_line` and `override_reason` are returned as stored and may contain paths, including
on a refusal row. A default session name's embedded native-id prefix is already public through `sessions` and
is outside this exclusion. The existing `/v1/events` stream keeps its foundation detail (which may hold paths
or errors); the page uses it only as a refresh signal and id cursor and never renders that detail. The read
operations answer any method routed to them (the server routes each to a read op; only `events` is
GET-specific), while the page itself sends POST for status/inbox/runs and GET for competence and health — a
request outside the page's own method set is rejected by the page's browser-side rule, not by the server.

Every request does live probe work: `lsof` per Codex session for `status`, reply-state probes per sent
unanswered message for `inbox`. On the live ledger on 2026-11-03 `status` took 6281 ms and `inbox` 2541-3039
ms, above the 2 s trigger of spec open question 2, so probe cost and caching are a later slice (roadmap
backlog row 38). No cache, cap or semantic change was added in R3.

### The `/ui` routes

`anjir serve` answers two routes without a bearer token, after the unchanged `Host` check (`LOCAL_HOSTS` only):
`GET /ui` with `anjirlib/ui/static/index.html`, and `GET /ui/assets/NAME` with
`anjirlib/ui/static/assets/NAME`, byte for byte, when `NAME` matches `^[A-Za-z0-9][A-Za-z0-9_-]*\.(js|css|woff2)$`
and that file's real path lies inside the assets directory. The `.woff2` extension (R3.1) serves the page's
self-hosted IBM Plex Sans and Plex Mono faces as `font/woff2`, token-free like the rest of the static set. The
directory is the module attribute `anjirlib.api.http.UI_STATIC` (default `anjirlib/ui/static/`), read at request
time; the request path is never joined to a file path before it matches the pattern, and the path is taken
undecoded. A query string is not part of the asset pattern: `/ui` itself may carry the page's own view-key
query (`scheme`, `dead`, `old`, `slice`; see below), which the server answers the same way as a bare `/ui`.

Every such `200` carries the content type by extension (`text/html; charset=utf-8` for the page,
`text/javascript; charset=utf-8` for `.js`, `text/css; charset=utf-8` for `.css`, `font/woff2` for `.woff2`),
`Content-Length`, `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`
and `Content-Security-Policy: default-src 'none'; script-src 'self'; connect-src 'self'; style-src 'self'
'unsafe-inline'; font-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`
(`http.py:UI_CSP`; the `font-src 'self'` term is R3.1, so the page loads its fonts from `/ui/assets/` only and
no data: or remote font URL is allowed).

Any other path under `/ui/` is `404` with the request path only in the body: `/ui/`, `/ui/index.html`,
`/ui/app.js`, `/ui/assets/`, a name outside the pattern (other extensions, `.map`, a dot-leading name, `..`,
`%`-encoded bytes, a further `/`), and a matching name with no file or with a real path outside the assets
directory (a symlink leading out included). A `POST` to `/ui` or to any path under it is `405`. Neither route
reads the token, and no error body names a file-system path. Every other path, `/uix` included, keeps today's
order: `Host`, token, route.

### `anjir ui`

`anjir ui [--host HOST] [--port PORT] [--open]` prints exactly one stdout line
`http://HOST:PORT/ui#token=TOKEN`, with the defaults `127.0.0.1` and `7788` (the same as `serve`) and the token
from the read-token file beside the ledger. It reads the token without creating one: a missing token file exits
2 with the line "anjir: no read token at PATH; start `anjir serve` first", and a token `read_token` refuses
exits 2 with its message. A host outside `LOCAL_HOSTS` exits 2. When the server is not running it prints one
stderr line "server not running: start `anjir serve`" and still exits 0, because the link is what the page
needs. `--open` calls `webbrowser.open(URL)` after printing; when it returns false, one stderr line says so and
the exit is 1. The command writes nothing.

### Building and testing the page (authoring Mac)

Node 22.18 or later and pnpm are needed only on the authoring Mac. No Node, pnpm or `node_modules` is needed on
the VPS, in the Python tests or in `anjir serve`; runtime stays Python stdlib plus a browser.

| Command | Does |
| --- | --- |
| `pnpm --dir ui install --frozen-lockfile` | installs exactly the committed `ui/pnpm-lock.yaml`; never `pnpm add` |
| `pnpm --dir ui build` | `tsc --noEmit && vite build`; writes `anjirlib/ui/static/index.html` and `assets/` |
| `pnpm --dir ui test` | `node --test 'test/*.test.ts'`: the SSE parser, backoff, scheduler and panel cases, with no test package |
| `python3 scripts/ui_types.py > ui/src/api-types.ts` | regenerates the committed page types from `registry.schema()` |
| `python3 scripts/ui_checks.py --root .` | the build and security guards: exit 0 clean, 1 with `path: problem` lines |

The lock fixes TypeScript major 7, exactly 7.0.2, with Vite 8.3.5, React / React DOM 19.3.1,
`@vitejs/plugin-react` 6.1.2 and `@types/react` / `@types/react-dom` 19.3.0. R3.1 adds the runtime dependencies
`@radix-ui/react-collapsible` 1.2.1, `@radix-ui/react-select` 2.4.1, `@radix-ui/react-separator` 1.2.0,
`@radix-ui/react-slot` 1.5.0, `@radix-ui/react-toggle` 1.2.1, `@radix-ui/react-toggle-group` 1.2.1,
`class-variance-authority` 0.7.1, `clsx` 2.1.1, `tailwind-merge` 3.7.0 and the two self-hosted Fontsource
packages `@fontsource/ibm-plex-mono` and `@fontsource/ibm-plex-sans` (both 5.3.0) — the build tools
(`@tailwindcss/vite` and `tailwindcss` 4.3.4) stay dev-only and never sit in `dependencies`. The frozen-lockfile
install runs offline with no registry access. `ui/tsconfig.json` keeps
`types: ["vite/client"]` together with `noUncheckedSideEffectImports`, which is what lets `main.tsx` import
`./app.css` under TypeScript 7; the other compiler options are `target: "ES2022"`, `module: "ESNext"`,
`moduleResolution: "bundler"`, `lib: ["ES2022", "DOM", "DOM.Iterable"]`, `strict`, `noEmit`,
`jsx: "react-jsx"`, `allowImportingTsExtensions` and `erasableSyntaxOnly`, with `include: ["src"]`.

The built `anjirlib/ui/static/` is committed: `index.html` plus `assets/` holding the app `.js` chunk,
the single `vendor-*.js` chunk, the `rolldown-runtime-*.js` chunk, one `.css` file and exactly the five
self-hosted woff2 faces (Plex Sans 400/500/600, Plex Mono 400/500), nothing else; a rebuild from the lockfile
reproduces it with no new or changed hashed name. `ui/node_modules/` is ignored by git. The guards check the
package and script sets, the locked versions, the tsconfig options, the built file set, the forbidden-token
scans over the sources, app chunks and vendor chunk, and that the built `index.html` references only existing
`/ui/assets/` files (one module script, no inline script or style). No request the page makes leaves the local
origin: the five font loads are the committed `/ui/assets/*.woff2` files and there is no third-party request,
preconnect or favicon construct anywhere in the build.

### Using the page

The page reads the token from `location.hash` (`#token=...`), immediately replaces the current history entry
with `/ui` (keeping any view-key query) so the fragment is gone, and sends the token only as
`Authorization: Bearer` on `/v1/*` requests; the fragment never reaches the server, and no query string, cookie
or storage holds the token. Removing the fragment means a **reload has no token**: the page shows the line
"No token: open the console with `anjir ui`." in every region, sends no `/v1` request, and you get back in by
opening the printed `anjir ui` link again. A rejected token shows "Token rejected: reopen the console with
`anjir ui`." instead, stops every region and aborts the in-flight stream; neither state offers a Retry button.

The page's view state lives in the URL search, on four keys: `scheme=system|light|dark`, `dead=1`, `old=1` and
`slice=<text>` (the exact runs slice; an empty `slice=` key means none). `dead=1` and `old=1` mean show all
rows; every other value, including an absent key, is the default, so a typo such as `dead=x` or
`scheme=bogus` falls back to the default rather than being an error. The page writes these keys back into the
URL as the controls change, and they survive the fragment removal, so a copied token-free link still carries
your view. Only the colour scheme persists, separately from the token and the view keys, under the one
`localStorage` key `anjir.scheme` (Light or Dark; System is stored as the key's absence). Precedence: an
explicit valid URL `scheme` key beats the saved choice, which beats the OS preference; on System the page
follows the OS setting live without a reload. Any other query key — the study-style names — changes nothing on
the page: no data or connection state is faked from them.

Open **one tab**: the server speaks HTTP/1.0 and each open page holds one long-lived `/v1/events` stream, while
a browser allows only about six connections per host, so several tabs can leave no connection for panel
requests (they then hit the 20 s panel timeout and retry). The server also caps concurrent streams at 16, and a
closed tab's stream is freed only at the next write.

The page refreshes itself: it holds one long-lived events stream open rather than polling it, and a new
ledger event marks all five sources dirty and refetches them without rendering the stream's detail. A
stream network failure — the open or a read rejects, or no byte arrives for 45 s — shows the disconnected
line; only a non-200 stream answer such as a 503 backs off silently. The page also refreshes `status` on
its own every 30 s. A failing panel never invents numbers: an unread figure reads
`…` (not 0), a failed region keeps its last snapshot when one exists, and the count of failed panels is named
in the top line (`N of 6 panels failed to read`). Each region's Retry button refetches only that region's own
source and returns focus to the region head; toggles and the slice input own their own keys in the request
bodies, and a stale answer to an earlier filter is discarded in favour of the latest read.

A missing or wrong token shows the `anjir ui` line and stops all requests. A network failure on a source read
shows the disconnected banner ("The stream was lost, the snapshot holds event N; the page reconnects in N s."),
keeps every region's snapshot data and retries the stream with the 1, 2, 4, 8, 16, 30, 30... s backoff, clearing
the line on success. Each panel request has a 20 s timeout and shows `POST /v1/<op> did not answer within the 20
s timeout. Retry reads this region again.` in that panel only; a non-200 answer shows its `error` text in that
panel only, and the other panels keep working. A timed-out panel keeps its slot held behind a 20 s floor before
an automatic retry. Ledger text reaches the DOM only as React text children or string attributes, never as
markup, `href`, `src` or a handler, and stream event detail is never rendered; a body or refusal reason that
looks like HTML stays the literal characters the ledger holds, and the long ones are single-line clamped
previews (`-webkit-line-clamp: 1`) that expand in place to the full wrapped text through a 44px button with
`aria-expanded`/`aria-controls`. The page is keyboard-operable: a skip link is the first Tab stop, the Tab order
follows the visual order (rail regions then the main column), every focus target shows a 2px ring that no
ancestor clips, and every control's hit target is at least 44px.

**The printed URL is a secret.** It carries the read token, so anyone who can read it (a screenshot, a shell
history, a copied line) can read the API. `--open` keeps the decided one-step `webbrowser.open(URL)`: while the
browser launcher runs, the token may be visible in its process argv to other local users. This local exposure
is accepted per spec D13 / R7 rather than changing the launch transport; removing the fragment reduces
history and sync persistence but is not a guarantee against an observer before removal. Do not paste the URL
anywhere shared.

## Releasing

Every merge to master bumps `version` in `pyproject.toml` (a feature slice bumps the minor
version, a fix, refactor or docs change bumps the patch; 0.x until the CLI/API contract is
declared stable), runs `uv lock`, and adds the `CHANGELOG.md` entry, all in the same branch;
then tags the merge commit `vX.Y.Z` (annotated). `test_changelog_top_entry_is_the_version`
and `test_uv_lock_records_the_version` keep `pyproject.toml`, `uv.lock` and the top
`CHANGELOG.md` entry in agreement, but do not catch a release where none of the three was
bumped. Every slice plan ends with this release step.

