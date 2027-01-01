# anjir 2 orchestrator: design note

Status: approved by the user 2026-11-09 09:34 WIB ("ya, kerjakan"); open items in "Open questions". Written 2026-11-09 from the user's answers at 08:30 WIB.
Replaces the open parts of the 2026-11-08 orchestrator draft where they conflict.

Goal (user): this time it must not fail. Keep it simple like rig (https://github.com/zanuartri/herdr-rig), but with results; not as big as anjir v1 with zero
result. No over-engineering.

## User decisions (2026-11-09 08:30 WIB), each mapped below

| # | Decision | Where |
|---|---|---|
| U1 | One-shot is faster and cheaper (benchmark); there must be a basis for when spec and plan are really needed. Superpowers is not used. References: addyosmani/agent-skills, mattpocock/skills | §1 |
| U2 | Seats and roster stay, optional, depending on U1 | §2 |
| U3 | No harness dependency like anjir v1; herdr makes it almost free. rig is a reference proven with Claude Code, pi and opencode | §3 |
| U4 | Decide what the ledger records; it must not bloat and become hard to read | §4 |
| U5 | No LLM for notes: a short note at the end like rig, or a script that summarizes | §5 |
| U6 | The review loop repeated anjir v1's collapse; it depends on U1 | §1, §6 |
| U7 | The watchdog monitors everything, including items that need the user's decision, which it may override and must record (requested in anjir v1 as SUP, 2026-11-04). Consider Jev for decisions | §7 |
| U8 | Quota check: anjir v1's, do not make it hard | §8 |
| U9 | Runs in any project: required from day 0 | §9 |
| U10 | Human gate: see U7 | §7 |
| U11 | GitHub: asked why the conclusion became "without GitHub" | §10 |
| U12 | Keep simple like rig, results over size | whole note |
| U13 (08:52) | Fork rig only if the stack is the same and its code quality holds; if a new build is more feasible, build new; pick a stack that needs no extra installs | §11 |
| U14 (08:52) | Jev: check kenari.id plans; imajev was tested on the Mac mini with weak results; find the cheapest Jev option | §7 |
| U15 (08:52) | The day 0 real repo is chosen later by mood and work; anjir 2 must be ready for any repo | §9 |
| U16 (08:52) | Spec and plan are for the model, not for the user; the user approves and sets requirements and goals; spec and plan (if any) must match them and must not block while requirements and goals are clear enough | §1 |

## 1. When spec and plan are needed (U1, U6)

Basis from the two references (read 2026-11-09):
- addyosmani `spec-driven-development`: spec when starting a new project or feature, requirements are ambiguous, the
  change touches multiple files or modules, an architectural decision is made, or the work takes more than 30 minutes;
  not for single-line fixes or unambiguous, self-contained changes. `planning-and-task-breakdown`: plan when a spec
  exists and the work must be split or parallelized; not for single-file changes with obvious scope.
- mattpocock `ask-matt` main flow: align first (grill), then one question decides: "is this a multi-session build?"
  Yes: `to-spec`, then `to-tickets` (tickets with blocking edges), implement per ticket. No: implement right here, in
  the same context. Either way: test-first slices and one two-axis code review (standards + spec) before commit.

Rule for anjir 2, three tiers, default one-shot:

| Tier | When | Steps |
|---|---|---|
| one-shot (default) | one session can hold it; requirement clear | implement, run `test_cmd`, commit. No spec, no plan, no reviewer |
| reviewed | one session, but risky: touches several modules, public interface, data or migration, security, or the user asks | one-shot steps, then one read-only review by a different model; a blocking review gets one fix by the code-writer and one verification of that fix, in a new pane, on a lane of the reviewer's model (another lane with that model may run it, never another model); a blocking verification stops the task; no further round, except one more fix and one more verification, once per task, after the user or a delegate answers yes to `fix: continue T-n:` (section 6) |
| spec | multi-session build | short spec for the model, tickets with blocking edges, each ticket runs as one-shot or reviewed; no user approval |

The ticket plan format: a spec tier plan is one `tickets.toml` file of 1 to 12 `[[ticket]]` tables. Each ticket has a local
`id` (1 to 32 characters of `[a-z0-9_-]`, starting with a letter or digit), a `title` (1 to 80 runes, one line), a
`prompt` (1 to 20000 runes), an optional `tier` of `one-shot` (the default) or `reviewed` (a spec cannot nest), an
optional `blocks` list of ids that must wait for this ticket, an optional `scope` of at most 20 repository-relative
paths (each 1 to 200 characters, no leading `/`, no `..` element, no backslash, no trailing space) and an optional
one-line `test_cmd` of at most 300 characters. Unknown keys, duplicate ids, unknown or repeated `blocks` entries and
cycles are refused, and a file over 256 KiB is refused before parsing. `Plan.Order` gives a deterministic
topological order (file order among ready tickets).

The spec tier runs in two phases inside the task's own git worktree, in the folder `.anjir-plan/`: the spec phase, where the spec-writer
writes a short `.anjir-plan/spec.md` (1 byte to 64 KiB), and the plan phase, where the plan-writer reads that spec and the code and
writes `.anjir-plan/tickets.toml` in the format above. The two agents fill one lane and run one after the other, each in a new pane. After
every report the worktree must be unchanged outside `.anjir-plan/`, and nothing is ever committed: both files are copied into the task's
report inbox and the phase's worktree and branch are removed. The phase produces the spec and the plan, not a diff.

After the plan, the spec tier runs its tickets in `Plan.Order`, strictly one at a time: each ticket is a full task of its own (one-shot or
reviewed, never spec), it lands on the base branch before the next ticket starts, and the repository must be clean before each one. A
ticket's own `test_cmd` is only an extra check: the gate always runs the project's (or the request's) test command first, and the extra
check runs after it passed, so a plan can add a check but never replace, skip or shorten the project's command. A child that stops stops
the parent, and the remaining tickets are not started. The spec tier cannot be resumed in M3; a child task resumes like any other task.

As built (M3-9d): the spec tier is reachable from the command line by `--tier spec` or by the `multi-session` fact,
with no new flag. The spec phase and the plan phase share one lane (`flow.Request.SpecLane`). Without a spec seat
actor, each field comes from the `seat.spec-writer.harness|model|effort` settings, then the `[seats.spec-writer]`
fields, then the code-writer lane, and a spec harness other than the writer's needs a spec model, so a model name is
never inherited across harnesses. With an actor (`seat.spec-writer.actor`, else `actor` in the table), the settings
still come first, and each one replaces only its own field: a harness setting fixes the harness, a model setting
replaces the actor's model, and an effort setting replaces the effort. Without a harness setting, the harness is
still the first of the actor's workstations that passes the quota check, checked with the lane's model, which is the
model setting when there is one. The table's fields fill any field still empty. Both runs record the actor (`flow.Request.SpecActor`) only when the lane's model is the actor's. The two
seat profiles open the two prompts. A spec lane low on quota, or an actor with no workstation that passes, falls back
only in the spec seat's `lanes`, even when that seat also fills the writer or reviewer role, and a lane taken that way
records no actor. The plan-writer's harness, model,
effort and actor are refused, by `anjir2 set` and in its table, because the plan phase uses the spec seat's lane. The code-writer and
code-reviewer lanes are resolved exactly as for the other tiers, and the reviewer lane is resolved before the spec
phase starts, so a spec build never begins without the lane its reviewed children may need. Children keep the
request's own writer lane, reviewer lane, profiles and actors; `SpecLane` is never a child's lane.

The user's gate is before the tiers: the user sets and approves the requirement and the goal of a task (U16). If
they are not clear enough, the project-manager asks the user about them, never about the spec. A spec or plan is the model's
working basis: it is written only when the tier needs it, it is checked against the requirement and goal (each goal
maps to an acceptance check), and it never waits for the user.

Who decides the tier: the project-manager seat applies the table and states the tier and the one reason in one line before
dispatch (like igor/crew-skill's `ROUTE:` line); the user can veto. Optional: Jev Choice as a second opinion (§7).
No fix loop: a failed test after one fix attempt stops the task and escalates. In the reviewed tier a blocking review
finding gets one fix and one verification of that fix (section 6); a blocking verification stops the task, and only
the user's or a delegate's recorded yes gives it one more fix round, once per task (section 6). Nothing loops
(anjir v1 R3.1: 16 fixes and 8 review rounds).

## 2. Seats and roster (U2)

Kept as data: seat to harness, model and effort, as in rig's harness table plus anjir's roster. The seats are
project-manager, code-writer, code-reviewer, spec-writer and plan-writer; the first three run in a task, the last two
run the spec and plan phases of a spec-tier task. A seat's lane comes from the settings `seat.<name>.harness|model|effort|actor` or from a
`[seats.<name>]` override in `.anjir2/project.toml`; with no lane, the roster decides for the seats of the writer and
reviewer roles, and the `lanes` list of the seat's table for every other seat (one seat, one order: it falls back only
in that list). In the spec and plan phases the spec seat falls back only in its own `lanes`, even when it also fills
the writer or reviewer role. The binary ships no lane order. Code-reviewer independence
(different model) is checked in the reviewed and spec tiers.

**Actors**: An actor is a character bound to ONE model (from anjir v1 user decisions 2026-10-11 and 2026-11-04). The
provider, lane or harness is the actor's WORKSTATION, an attribute and never a second identity. Mnemonic names:
Opick = Opus, Sule = Sol, Tora = Terra, Sonny = Sonnet. anjir2's `Lane {Harness, Model, Effort}` is an actor without
a name, with the workstation mixed in.

Actors are defined in `.anjir2/project.toml` as an array of tables:
```toml
[[actors]]
name = "Sule"
model = "gpt-6.1-sol"
effort = "high"
workstations = ["pi", "codex"]

[[actors]]
name = "Opick"
model = "opus-4.5"
workstations = ["claude"]
```

A seat can be filled by an actor:
```toml
[seats.code-reviewer]
actor = "Sule"
```

At run time, the workstation is chosen by quota: the first workstation in the actor's list that passes the quota
check is used. The check is made for the model the run will really use, so a model from a flag or a setting is the
one the workstation is judged on. The resolution order for a seat lane, per field, first non-empty wins: command flags, settings
`seat.<name>.harness|model|effort`, the old `worker.*`/`reviewer.*` keys, then the seat's actor (its model and its
picked workstation), then the seat override lane. If a flag or setting overrides the model, the actor is NOT
recorded (an actor is bound to one model). `anjir2 set` refuses a `seat.<name>.<field>` key whose seat, field or actor
the project does not define.

### Harness choice and independence

anjir2 works with any harness stack. No harness is forced. A user with one model gets one-shot runs only. The reviewed
and spec tiers need a reviewer on a different model, and anjir2 never falls back to self-review.

Harnesses are data. The suggested models and `version_args` of each harness live in `internal/harness/harnesses.toml`,
and a user file at `~/.config/anjir2/harnesses.toml` overrides only the keys it sets. An embedded suggested model is
only an alias that the harness's own help shows; otherwise the list is empty.

`anjir2 init` finds the harnesses through two seams: a PATH lookup and a version runner. A found harness shows the
first non-empty line of its version command, cut to 80 runes, or `unknown`. Harnesses are walked in a fixed order:
claude, codex, opencode, pi, omp, then any other harness in the table, sorted by name.

The proposal:

- Writer: the first found harness with a suggested model, with its first suggestion. With none, the first found
  harness with an empty model.
- Reviewer: the first candidate, walking the found harnesses and their suggestions in order, that `sameModel` does not
  match to the writer's lane. A found harness with no suggestion is one candidate after all the others, with an empty
  model; init then tells the user to set the model.
- No candidate: init says that a reviewed run needs a second model.

Without a terminal, init writes nothing. It prints the `anjir2 set` commands. With a terminal, it asks one `[y/N]`
question per unset seat, and only `y` or `yes` writes the settings.

The lane step comes next. Init asks about each seat that has no `lanes` key in its table yet and reads its lanes
from that table: every seat outside the writer and reviewer roles, and a role seat that also fills the spec role.
Init skips the plan seat only when nothing else uses its lane, because the plan phase uses the spec seat's lane: init
skips a manager that fills the plan role, but still asks a doc-writer that fills it, because it writes docs. When the
pick lists open, init asks for each seat's lanes and writes the picks to `[seats.<name>] lanes`. Otherwise it prints one line per seat saying how to add them.

Independence (`sameModel`), with effort ignored:

- Both models set: the same when the names are equal, on any harness.
- Same harness, a model empty on either side: the same. An empty model is the harness's default.
- Different harnesses, a model empty: allowed. The model cannot be known here.

At run time, the reviewer lane is checked after it is filled, for the reviewed and spec tiers only. A reviewer on the
writer's model is refused before the run starts. One-shot runs never check it.

**Not built:** automatic model routing, by occupancy or any score; a catalogue of models in code; a check that a
provider account or key exists; a model list read from the harness itself.

### Writer failover and session ids

A seat that writes (`does = "write"`) may take a `failover` list in its `[seats.<name>]` table, in addition to its
`lanes`: entries of `harness`, `model` and optional `effort`. A list with entries on any other seat, an entry without a
harness or model, and a model outside the seat's `models` list fail at load. `failover = []` loads anywhere and does
nothing. The writer moves on a provider block or on a transient provider error after the wait has used its one interrupt (the
single time a stalled agent is interrupted and asked to continue), once in the first writing and once in each fix
round; a plain stall with no provider error never moves. The
first entry of the list that passes the task's checks and quota is taken. An entry is refused for the stopped lane
itself, for the model of a code-review lane of the task (its reviewer, the reviewer alternatives and the lanes the
launch passed over for quota), for a `not_during` window, for an unknown or missing harness, and for 0 percent, a
refused login or a lane under its ask line; an unreadable quota is taken with a warning, unless an `[[inactive]]` entry
without `plan` names its provider and counts it as ended. Stored provider blocks are not
consulted, only the quota read. The old pane closes even with `keep_panes`, its unread reports are dropped, and a new
session starts in the same worktree with the same prompt plus a note to read the uncommitted changes and commits. The
stored writer lane becomes the new one, and a continue does not treat it as a lane change. Every refusal writes one
`lane` event with its reason, and the move writes `lane writer <from> -> <to>: provider blocked (<label>)` or
`provider error (<label>)`. Without a passing entry the stop reason gains `; no failover lane left`, or
`; failover list not read: <error>` when the
list cannot be read. A stop inside a fix round is not continued (`stopped inside the fix stage; continue cannot pick
that up yet`); a stop in the first writing continues as an outside stop with no second move.

A new writer session gets its own id only when its harness table sets `session_args` with the `{session}` placeholder;
the built-in `claude` and `pi` tables set it. A table with a `kind` and no `session_args` takes its kind's value, and
`session_args = []` turns it off, which a pi older than 0.76.0 needs. A fix round moves only when the writer's session id
exists and a reader for that session's provider errors exists, which only the kinds `claude` and `pi` have; only errors
of that one session count, so the stopped lane's error causes no second move. Pi session files are searched under the
profile named by `PI_CODING_AGENT_DIR` first, then under the default profile.

## 2.1 Occupancy

Occupancy is a read-only view of what each model has done in a repository, aggregated per (seat, model) pair. The
command `anjir2 occupancy` prints a table (or JSON with `--json`) with one row per seat and model. The model name is
normalized: provider prefix dropped, lowercase, aliases applied (the alias table lives in `internal/occupancy/model.go`).
The workstation column shows the harness, or "harness via provider" when the run had a provider prefix.

**Evidence ceiling (advisory only)**: A tier reaches ceiling when at least 3 tasks of that tier have landed, and the
last 3 finished runs of that seat and model are all "done" (runs still "running" are ignored). The ceiling is advisory:
it does not route, dispatch or block; it is evidence only. No score, price or token figures are shown (next slice).

**Not built in this slice**: no automatic routing, model choice or dispatch block by the ceiling; no score, price or token
figures; no stack or language dimension; no board panel or API route; no cross-repo aggregation.

**Landing credit limit**: Landing credit is counted per (seat, model) from the last run of each seat in a done task.
If one task changes model within the same seat and both runs end done, both rows get credit (the ledger holds no such
case today).

## 2.2 Architect seat (built)

The user approved this seat on 2026-11-12 11:27 WIB. This section is the design; each ticket of the slice updates it as the part is built.

**What it is.** `architect` is a seat like `project-manager`: a profile and a skill, filled by a persistent Claude
session on Opus (actor Opick) in its own herdr pane. No code of the flow launches that session; it runs outside the
flow, like the manager. It is an active guard: it checks design notes and specs against the goal (verdict `OK` or
`blocking: <reason>`), reads a ticket's diff before the push only when the ticket changes security or stored data,
deletes files by itself, or its review gave a blocking verdict, decides the reversible choices that are inside
the goal, sends the irreversible ones (install, push, public, remote, cost) to the user with options, and does the
holistic review at the end of a slice. For a brief it gives goal, boundaries, files and required tests, never a patch
or a diff block. It never writes code, docs or tickets, and never merges, commits, pushes, rebuilds or installs.

**How it is fed (as built).** The user starts the architect session in its own herdr pane and sets the pane with
`anjir2 set architect.pane <id>`. The run process feeds the pane every 3 seconds and once more when the run ends, before
the result notification; the watchdog tick feeds it in every mode, dry-run included. The feed pushes one line per ledger
event of the kinds report, merge, escalate, close, verdict and watchdog, and per test line that starts with "fail"; a
long line goes as numbered parts of at most 600 runes. While the pane is down (gone or no agent) the feed is skipped.
The manager's finished turns are no longer forwarded: `anjir2 install claude --print-hooks` prints no Stop hook, and
`anjir2 event manager-turn` stays only so that a Stop hook added earlier exits 0; it forwards nothing.
`anjir2 say --to manager|architect [--from NAME] TEXT...` sends numbered parts and prints `sent N part(s) to
<target>`; that is acceptance by herdr, not proof that the agent read the message.

Native delivery to a Pi seat on Windows uses a named pipe. The folder is `ANJIR2_PI_SOCKET_DIR` or
`<home>\.anjir2\pi`: an absolute real directory strictly below the home folder, with no link or junction on the way
from home, and no owner or mode check (`internal/deliver/pi_system.go:236-286`,
`internal/deliver/pi_dir_windows.go:17-36`). The receiver writes `p-<16 hex>.pipe`, named with the same sha256 hash
as the unix socket, holding one line with a random pipe name `\\.\pipe\anjir2-pi-<32 lower-case hex>`
(`assets/pi/anjir2-delivery.ts:965-980`, `internal/deliver/pi_system.go:153-158`). The sender dials the named pipe with
`winpipe.DialOwn` and sends nothing unless the pipe belongs to its own user (`internal/winpipe/dial_windows.go:58-75`).
A pane is a Pi target only when the foreground process list holds exactly one process and its name, argv0 or command
line names Pi (`internal/deliver/pi_system.go:515`), and the receiver accepts its own pid or its parent pid
(`assets/pi/anjir2-delivery.ts:1107`). The pipe name is random because every user of the machine sees pipe names; a
fixed name could be opened by another user first.

**Knowledge and refresh (as built).** `anjir2 decision add "<question>" "<answer>" --by
user|architect|delegate [--why "..."]` writes a row to the ledger table `decisions` (schema v5: question, answer,
decided by user, architect or delegate, why); `anjir2 decision ls [--json]` lists them, oldest first. The manager
skill asks the architect first (section "Ask the architect first" of the manager skill): it sends the question with
`anjir2 say --to architect --from manager` and waits. A `blocking: <reason>` answer binds until the user says
otherwise; after 10 minutes without an answer the manager asks the user. A question and an answer hold at most 2000
characters each and a why 1000; a longer text is refused, never cut (`internal/ledger/decisions.go`).

A question with lettered options stores which letter means yes. `anjir2 decision add "<question>" --open --yes-option
a` records the open question, and the question must show that option as `(a)`. `anjir2 decision answer D-n "<answer>"
--by user|architect|delegate --option b` records the letter chosen; `--option` can be left out when the answer is only
the letter. An answer that names no option of the question is refused, and nothing is recorded, unless `--no-option` is
given: the question then closes with the words and no letter, which no check below takes as a yes
(`AnswerDecisionInWords`, `cmd/anjir2/internal/app/decisions_words.go`). The ledger writes the
question with its yes letter, and the answer with its chosen letter, in one transaction each, as the settings
`decision.yes-option.D-<n>` and `decision.choice.D-<n>` (`internal/ledger/decisions_option.go`). The checks of
`--quota-ok`, `--fix-ok`, `--size-ok`, `--rounds-ok` and `anjir2 queue retire --decision` compare the two letters and
do not read the words of the answer (`checkDecisionOption`, `cmd/anjir2/internal/app/quota_ask.go`). A decision that
stores no yes letter still passes `--quota-ok`, `--fix-ok` and `--size-ok` by its first word or the `--quota-yes`
mark; the other two refuse it. `anjir2 decision add` refuses a question that starts with `quota: `, `size: `, `fix:
continue `, `brief: run `, `goal: done ` or `goal: clear ` when it has no `--yes-option` (`permissionQuestion`,
`cmd/anjir2/decision_cmd.go`); only an answer recorded `--by architect` in the same command is exempt.

**Handoff and the refresh (as built).** `anjir2 handoff write --seat manager|architect` reads the handoff from stdin (at
most 16 KiB; a longer input or a blank text is an error; trailing whitespace is dropped) and stores it in the ledger
settings `handoff.<seat>` and `handoff.<seat>.at` (UTC, RFC3339Nano), both in one transaction. A second
write replaces the first. `anjir2 handoff show --seat X` prints the stored text exactly, opens the ledger read-only and
fails with `no handoff stored for <seat>` when there is none. No schema change. The manager and architect skills have a
section "When your context fills up": write the handoff when anjir2 asks, then do nothing else; after the clear, read
what anjir2 injected.

When the seat's pane belongs to another repository that shares it (see "Shared seat panes" in section 7.1), the same
command stores the handoff a second time, in the ledger of that repository, because the session start after a `/clear`
reads it there. It then prints `also stored in <repository>, the repository of the <seat> pane`. A pane that is not
shared as the same seat, or whose repository cannot be read within 15 seconds, gets no second copy and one note on
stderr that starts with `anjir2: handoff not stored in`. A failed second write is an error that says the handoff is
stored in the first repository only (`HandoffWriteHome`, `cmd/anjir2/internal/app/handoff.go`).

The SessionStart hook `anjir2 event session-start` prints the seat context only in the seat's pane, the pane equal to
`manager.pane` or `architect.pane`. The pane is the one herdr says carries the hook's session id, and `HERDR_PANE_ID`
only when herdr cannot say. The text holds these parts, in this order:

1. The stored unanswered reports, between two marker lines: only for the manager, after a `/clear`, when reports are
   stored that no earlier start has shown. Only the first line of a long text (below) stands before them.
2. The user rules that apply to the seat and notices about the rules files, when there are any.
3. The header `anjir2 context refresh for the <seat> seat (<source>)`.
4. The user language line: only for the manager, when `[language] user` is set.
5. The GOAL line, when a goal is active: `GOAL G-1 (active): <target> (D-7, only the user changes it; check: <check>)`.
   When the ledger or the goal cannot be read, it is `GOAL: not readable: <error>`.
6. The decisions, or `DECISIONS: none recorded`.
7. `Decisions win over the handoff.`
8. The handoff, or `HANDOFF: none stored`.
9. The open tickets: every ticket that is not done or closed, stopped ones first, at most 50, titles cut to 80 runes; or
   `OPEN TICKETS: none`.
10. `Your skill: anjir2-<seat>. Continue from the handoff above.`, where `<seat>` is the seat the project puts in the
    manager or architect role, and then that seat's duties, if it has any. For the manager, the rule that every code
    change goes through `anjir2 run` always follows.

The block without the reports and the user rules is kept to 16 KiB unless the handoff alone is larger: the handoff is
never cut, the decisions get at most half of the room left after the fixed parts, and the tickets get the rest. Over
10,000 bytes Claude Code shows the session only the start of a hook's plain text and saves the whole of it to a file;
the hook's text then starts with the line `anjir2: this text is longer than 10,000 characters, so Claude Code may show
you only its start. If it ends early here, read the whole saved file before anything else: the handoff is in it.` For
source `clear` only it then records `refresh.<seat>.confirmed`. In any other pane, outside a repository or without a
ledger file it prints nothing and creates nothing; it always exits 0. `anjir2 install claude --print-hooks` prints three
groups and writes nothing: SessionStart (matcher `clear|compact|startup|resume`, command `<exe> event session-start`),
PreToolUse (matcher `AskUserQuestion|Edit|Write|MultiEdit|NotebookEdit`, command `<exe> event pre-tool-use`) and
UserPromptSubmit (no matcher, command `<exe> event user-prompt`), with the executable path shell-quoted. `anjir2 install
claude` offers the groups after the plugin offers (skipped with `--dest` and `--print-hooks`): at a terminal it shows
the groups still missing and the target `settings.json`, prints one `it runs ...` line per missing hook and asks one
`[y/N]` question that names only those hooks; there is no choice per hook. On `y` it appends each missing group to its
own list (`hooks.SessionStart`, `hooks.PreToolUse`, `hooks.UserPromptSubmit`) in one read and one atomic write (a guard
group of an earlier version, with the matcher `AskUserQuestion` alone, gets the new matcher in place), keeps every other
key with an equal JSON value, keeps the file's mode (a new file gets 0600) and follows a symlink. A file that is not
JSON or whose top level is null or not an object is refused. On no, an empty answer, EOF, no terminal, `--dry-run` or a
failed merge it leaves `settings.json` unchanged and prints the snippet to add by hand (when the executable cannot be
found, it names `--print-hooks` instead); the skills written before the offer stay written. A hook already present is
left out of the snippet and the question; only when all three are present does install print `hook: claude: already in
<file>: skipped`. The three detectors read `<claudeHome>/settings.json` read-only. `install.HasSessionStartHook` and
`install.HasUserPromptHook` are true when a command under their event contains `event session-start` or `event
user-prompt`; matcher and type are ignored. `install.HasPreToolUseGuard` counts a group only when its matcher is absent,
empty, `*` or exactly the one above and it holds a hook of type `command` whose command contains `event pre-tool-use`; a
regex matcher such as `Ask.*` and the earlier matcher `AskUserQuestion` count as absent.

**The two other hook commands (as built).** `anjir2 event pre-tool-use` reads the PreToolUse hook JSON. It denies the
tool `AskUserQuestion` in the manager and architect seats, and only while something runs: a task that is open, working
or in review, or a manager mark set with `anjir2 wait --until HH:MM "<reason>"` whose time has not come
(`managerBusy`, `cmd/anjir2/internal/app/pre_tool_use.go`). It then prints one decision with `hookEventName`
`PreToolUse`, `permissionDecision` `deny` and a reason. The manager's reason is `anjir2: the manager seat does not
open a menu for the user while a task runs or a wait mark holds. Record the question with anjir2 decision add
"<question>" --open instead, so the user gets a desktop notification: every option with its pro and con, then your
recommendation.` The architect's is `anjir2: the architect seat does not open a menu for the user while a task runs or
a wait mark holds. Look first whether the ledger already holds the answer: anjir2 decision ls. If it does not, record
the question with anjir2 decision add "<question>" --open and tell the manager with anjir2 say --to manager --from
architect "<text>".` For the manager seat it also denies, at any time, a file edit (`Edit`, `Write`, `MultiEdit`,
`NotebookEdit`) inside the repository or one of its worktrees (`cmd/anjir2/internal/app/pre_tool_use_edit.go`). In
every other case it prints nothing, so the call goes through; an error goes to stderr and the call goes through as
well. It writes nothing, opens the ledger read-only and always exits 0. `anjir2 event user-prompt` prints one line,
which Claude Code adds to the context of the turn, only inside a herdr pane (`HERDR_PANE_ID` set), only for the
manager and architect seats and only when `.anjir2/project.toml` exists. The manager gets `Answer the user in <user>
([language] user); write to other seats and files in <seats> ([language] seats).`, or `Write to other seats and files
in <seats> ([language] seats).` when `[language] user` is not set; the architect gets `Write in <seats> ([language]
seats); quote the user's words verbatim.` Every other case prints nothing. Only a broken `project.toml` or an
unreadable ledger is an error: it goes to stderr and the command still exits 0. It writes nothing.

The context is measured by `internal/ctxmeter` from the session's transcript
`<claude home>/projects/<cwd with every character outside [A-Za-z0-9] replaced by "-">/<session id>.jsonl`: the last
assistant record that is not a sidechain, not an API error and whose model does not start with `<` counts its input,
cache-creation and cache-read tokens; a partial last line is ignored. The window comes from the seat's
`refresh.<seat>.window` or `refresh.window` override, else from the project's `[models."<model>"] window`, else from
the table in `assets/models.toml` (`ctxmeter.WindowWith`). `herdr.Client.PaneSession` (read-only
`pane get`) gives the session id and cwd of a pane.

The refresher runs in the watchdog tick, in every mode including dry-run, after the architect watcher; an error becomes a
watchdog warning. It handles the manager seat (`manager.pane`) and the architect seat (`architect.pane`); a seat with no
pane is skipped, and it acts only on a pane that is a Claude session with a known session id and that waits for input,
that is herdr status `idle` or `done` (`herdr.WaitsForInput`). The flow per seat: when the context is at or above the gate
(`refresh.gate`), the pane has waited for input at least 30 seconds and the SessionStart hook is installed in the Claude
home, it sends ONE wrap request into the pane. It checks a stored handoff for staleness once the pane has waited for
input at least 30 seconds (next paragraph). With a current handoff, when the handoff is at least 2 minutes old and the
pane has waited for input at least 2 minutes (`clearIdleFor`), it types `/clear` (with `herdr agent prompt`). The hook
then re-injects the handoff and records `refresh.<seat>.confirmed`. If the hook has not confirmed 60 seconds after the
`/clear`, the other seat's pane gets ONE
notice (only when that pane waits for input and its input line is free) and the user ONE desktop notification. If no
handoff is stored within 10 minutes after the wrap request, the same two notices go out, the state becomes `stuck`, and
no `/clear` is sent: NO `/clear` is ever typed without a handoff written after the wrap request. After a `/clear` no new
wrap request is sent for 30 minutes. The state is kept per seat in `refresh.<seat>.state` (normal, wrap-requested,
cleared, stuck), with `refresh.<seat>.since`, `refresh.<seat>.confirmed`, `refresh.<seat>.blocked-since` and
`refresh.<seat>.resumed` (the time of the `/clear` that the continue prompt was sent for).

A handoff is stale when the session took a user prompt after `handoff.<seat>.at`. Before it types `/clear`, the refresher
reads the time of the last real user prompt in the seat's transcript (`ctxmeter.LastUserPrompt`: a user record that is
not a sidechain and not meta, whose content is a non-empty string or holds at least one text block; a tool result is not a
prompt). If that prompt is later than the handoff, no `/clear` is typed; instead ONE new wrap request is started then, with the state
set to `wrap-requested` and its since set to now, and its text is typed one `WrapGrace` (20 seconds) later, as for any
first request. If the transcript cannot be read, nothing is typed and the watchdog
gets ONE warning per seat and text: `refresh: cannot check the <seat> seat transcript for new input: <error>`. The stuck
state works the same way once a handoff newer than the stuck time exists. The handoff itself is not cleared.

After a `/clear`, when the state is `cleared`, `refresh.<seat>.confirmed` is at or after the `/clear` time
(`refresh.<seat>.since`), the pane waits for input and the input-line guard passes, the watchdog types the continue prompt,
built by `continueTextFor` in `cmd/anjir2/internal/app/internal/refresher/refresh.go`: `anjir2: this session was
cleared and your handoff was loaded; your skill is anjir2-<role>; say in one line, <where>, that you continued from
it, then go on with the next step.` `<role>` is the seat that fills the manager or architect role in the project's
`[roles]` table, else the built-in `manager` or `architect`. For the architect, `<where>` is `in <seat language>`, the
`[language] seats` value (English when the key is missing). For the manager, it is `in <user language>` when
`[language] user` is set, else `in the user's language named in your handoff`. The watchdog writes
`refresh.<seat>.resumed` = the `/clear` time only after it typed the prompt, so it tries a failed send again on the
next eligible tick (the pane waits for input and its input line is free). A restarted watchdog does not send the
prompt again for the same `/clear` once `refresh.<seat>.resumed` is saved; while the mark stays unsaved, the watchdog
can send the prompt again on each eligible tick (when it stops between the send and the save, or fails to write the
mark). A later `/clear` gets its own prompt.
Without the confirmation no prompt is typed, and the notice above still goes out. The 30 minute cooldown does not
delay the prompt.

The refresh also keeps the seat's Claude Code `/goal` over a `/clear`. Before typing `/clear` it reads the goal from
the seat's transcript and stores an active one with the session id it was set in in `refresh.<seat>.goal` and
`refresh.<seat>.goal-session`; a goal that is no longer active drops the stored copy (`storeGoal`,
`cmd/anjir2/internal/app/internal/refresher/refresh_goal.go`; called before the `/clear` type at `refresh.go:493-500`).
After the clear, once the continue prompt went in, `restoreGoal` types `/goal <condition>` back once and records the
time in `refresh.<seat>.goal-typed`; when the new transcript already holds a goal record it drops the keys. When it
fails (a control character, a transcript that cannot be read, or no goal record one minute after the typing), it stores
the condition whole in `refresh.<seat>.goal-lost`, drops the other goal keys, and sends one desktop notification
`anjir2: <seat> goal not restored` whose body names `anjir2 get refresh.<seat>.goal-lost`
(`cmd/anjir2/internal/app/internal/refresher/refresh_goal_restore.go:14-31,123-135`).

The refresh also keeps the manager's unanswered reports over a refresh. Before typing `/clear` it reads the manager
seat's transcript and stores the finished answers no person has replied to since in `refresh.<seat>.unread`;
`refresh.<seat>.unread-shown` holds the time the SessionStart hook printed them, and `refresh.<seat>.unread-carry`
holds what the next refresh needs to keep them (`storeUnread`, `eraseUnread`,
`cmd/anjir2/internal/app/internal/refresher/refresh_unread.go`). When no person has written in the session, the next
store carries over the base of the last store in the same session, or what the last store kept for a new session; a
person's input empties it. A later `/clear`, or a new start of the session, after the text was shown and without a
refresh in between deletes all three keys; a new store drops the shown mark, so the next clear shows the carried
payload again (`session_start.go:218,232-237`; `refresh_unread.go:213`).

THE GUARD: before anything is typed into a pane (the wrap request, `/clear`, a notice to the other seat), the refresher
reads the pane's visible screen with colour codes and looks at the input line, the last line whose first visible
character is the prompt marker `❯`. An empty input line, or one that holds only dim text (Claude Code's suggestion and
placeholder, SGR 2), lets it type. Any other text on that line (a draft of the user), no prompt marker, or a read error
blocks it for this tick: nothing is typed and the state does not change. After 10 minutes of a blocked input line the
user gets ONE desktop notification (`anjir2: <seat> input line is busy`); the refresher never types into or clears a
busy line. A no-break space after the marker counts as a space. Test captures of the screen are in
`internal/inputline/testdata`.

Settings, read at each tick: `refresh` (`on` or `off`; default on; any other value turns the refresh off with a warning);
`refresh.gate` (percent, 5 to 90; any other value, or an unset one, gives 20); `claude.home` (default:
`<home>/.claude`; an inherited `CLAUDE_CONFIG_DIR` is not used); `refresh.window` (tokens; the window of both seats,
in place of the table's); `refresh.manager.window` and `refresh.architect.window` (tokens; a seat's own window, in place
of `refresh.window` for that seat; a value that is not a positive integer is ignored, so the global one applies);
`refresh.manager.claude-home` and `refresh.architect.claude-home` (a seat's own Claude home, measured and checked for
the SessionStart hook instead of `claude.home`; a value that is empty or not an absolute path is ignored, so
`claude.home` applies to that seat).

Without the SessionStart hook in the Claude home the refresher sends no wrap request and warns once per process when a
seat reaches the gate. A claude seat whose transcript is missing from its home gets one notice naming the seat, its
session and the searched path, at most once per pane, agent and session. The notice is one line in the seat's pane, sent
through the seat notifier. Its once-key is `refresh.unmeasured.` plus the first 16 hex digits of the SHA-256 of pane id,
agent and session, and the watchdog claims it in the ledger before the send
(`cmd/anjir2/internal/app/internal/refresher/refresh_unmeasured.go`). A session with no usage yet stays quiet.

A seat whose model has no known window (no override, no project entry, not in the table) is measured at the default of
1,000,000 tokens (`measureSeat`, `cmd/anjir2/internal/app/internal/refresher/refresh.go`) and gets its wrap request at
the gate like any other seat. The request names the window and its source (`wrapText`, same file): `1M` and `default`
for such a seat.

Limits: the idle clock and the other once-only flags (warnings, the not-confirmed notice, the busy-line notification)
live in memory, so a restarted watchdog starts counting again and may repeat one of them. The continue prompt keeps
its mark in the ledger (`refresh.<seat>.resumed`), which keeps a restart from sending it again for the same `/clear`
only when the mark is saved, while an unsaved mark allows another send on each tick (see above). The notice to a seat
whose agent is not Claude Code is tried at most once per pane, agent and session: the watchdog claims its ledger key
(`refresh.unmeasured.<key>`) before the send, so it never tries a failed send again. In dry-run the watchdog still runs
the refresh. For the actions of the rules table, the seat API-error nudge and the seat odd-output interrupt it writes
a row marked `[dry-run]` and types nothing. `/clear` is typed as a prompt, so Claude Code queues it when the session
is busy; that is why the refresh requires a pane that waits for input.

**As built.** Settings: `architect.pane` (the pane id; a value with whitespace is refused, an empty value clears it),
`architect.cursor` (last event id fed) and `architect.down` (pane id while the pane is down, empty when it recovered).
The first use sets the cursor to the newest event so history is not replayed; a failed send keeps the cursor. A dead
pane gives the manager pane one notice and the user one herdr notification per outage. `--no-notify` stops the feed of
the run process; the watchdog tick is not affected by the flag. New settings: `handoff.<seat>` and `handoff.<seat>.at`
(written by `anjir2 handoff write`), `refresh` (on or off), `refresh.gate`, `refresh.window`, `refresh.manager.window`,
`refresh.architect.window`, `refresh.manager.claude-home`, `refresh.architect.claude-home` and `claude.home` (set by
the user), and `refresh.<seat>.state`, `refresh.<seat>.since`,
`refresh.<seat>.confirmed` (written by the SessionStart hook), and `refresh.<seat>.blocked-since`,
`refresh.<seat>.resumed`, `refresh.<seat>.goal`, `refresh.<seat>.goal-session`, `refresh.<seat>.goal-typed`,
`refresh.<seat>.goal-lost`, `refresh.<seat>.unread`, `refresh.<seat>.unread-shown` and
`refresh.<seat>.unread-carry` (kept by anjir2). Nothing sets `refresh.<seat>.unmeasured` any more; the watchdog deletes
one that an older anjir2 left, when it next checks the seat for a wrap request or finds the refresh switched off.

**Built:** installation of the SessionStart hook, together with the PreToolUse menu guard and the UserPromptSubmit
language hook, under one y/N offer of `anjir2 install claude` (written only on `y`).

**Not built:** `/compact` (the refresh only ever types `/clear`); a refresh of worker sessions; measuring Pi, Codex or
other non-Claude sessions; headless calls; a fuller "second brain"; any merge, commit, push, install or rebuild by the
architect.

## 2.3 Board (as built)

`anjir2 board` is the read-only face of anjir2: one screen with the seats and the tasks, redrawn every second from the
ledger, the herdr pane states and the watchdog heartbeat. It never changes the ledger or a pane.

A frame is, top to bottom: the header; the seat strip; the questions waiting for the user; in the full layout, the
stale watchdog line in red when a task waits for the user; the tasks, as a grid or as by-name rows, each with its "└"
row; the rows of a seat that waits for the user; the landed line; the ledger line; and the watchdog line, always last
(user decisions D-564 and D-565). Two layouts, chosen by the frame height: full above 16 rows (`compactHeight`), with a blank
line under the strip and above the bottom lines, and compact at 16 or fewer, with no blank lines, no ledger line and
never the grid; a compact body that does not fit drops the "└" rows of the lowest task ids first, then scrolls. A frame
too short for its fixed lines gives up the ledger line, the two blank lines, the landed line and the strip, in that
order (`RenderView`, `cmd/anjir2/internal/view/internal/draw/render.go`). `anjir2 board --once` writes one frame without
colors or escape codes.

Seat strip (D-564; D-13, B7): `seats`, then one entry `<marker> <seat>` per member, with the marker and color of its
state; members with the same seat, state, API error label and job fold into `<seat> ×<n>`. The strip names no state
word, model, actor or task. A strip too wide for the line drops, in order, the `(bg: <job>)` jobs, the full seat names
for the short words `mgr`, `arch`, `writer` and `reviewer` (another seat keeps its name cut to six runes), every seat
word (markers only), and finally whole entries from the end, followed by `…`
(`cmd/anjir2/internal/view/internal/draw/render_team.go`). A task's "└" row carries who works on it: the seat, the
actor, the agent and model, and the stage it is at. The actor is the running run's stored actor, else the name of the
only `[[actors]]` entry of `.anjir2/project.toml` with the member's model (an exact match), else none (`buildTeam`,
`internal/board/team.go`). The manager and architect models are not drawn on the board; the watchdog still writes
them to `seat.manager.observed-model` and `seat.architect.observed-model`
(`cmd/anjir2/internal/app/internal/loop/internal/seat/models.go`), and `anjir2 status` shows them in its Seats block.

Grid and by-name rows (D-564, D-565): the grid has the columns task, title, tier, the six stages write, test, review,
fix, verify and land in flow order, and time. A stage cell is `✓` done, `▸` active, `✗` failed (or a review that ended
blocking), `·` waiting, and `-` where the tier has no such stage; a spec task's stage columns hold one text of its
stages. The grid is drawn only when the line holds its fixed columns plus a 20-cell title (`gridWidth`, `minTitle`);
otherwise, and in every compact frame, each task is one row `<id> <symbol> <stage>  <title>  <time>` with its current
stage by name (`board.CurrentStage`: the active stage, else the failed one, else the first waiting one, else the last).
The "└" row of a stopped task is `└ stopped: <reason>`, of an API-blocked task `└ api-block: <line>`. An idle board (no
stopped, open, working or review task) shows its three newest finished tasks as dimmed rows with no "└" row
(`cmd/anjir2/internal/view/internal/draw/render_grid.go`).

Landed and ledger lines (D-564): `landed  <id> · …` holds the newest done tasks, at most five, then `closed  <id> · …`
when a closed task is among the five newest finished tasks; whole ids as fit, without the ids an idle board already
shows, and no line when no id is left. The ledger line, full layout only, is `ledger  ` and the newest events of all
tasks as `<HH:MM> <task> <kind>`, whole entries as fit, or `ledger  no events yet`
(`cmd/anjir2/internal/view/internal/draw/render_fit.go`). Only the task rows can be selected.

WAITING (architect decision D-15, B8): a manager or architect whose herdr state is `idle` or `done` is `waiting (bg)`
while its `seat.<seat>.background` setting is within 60 seconds of now. The setting is the time (RFC3339, UTC) the
watchdog's seat observer last saw a background job of the seat (section 7.1). A value up to 60 seconds in the future
counts, for clock skew. Any other state is shown as it is, and an empty, unparsable or older value leaves the state
alone (`seatState`, `internal/board/team.go`). The strip draws `waiting (bg)` with the idle marker `○` and, in its
widest form, the job as ` (bg: <job>)`, cut to 40 cells (`cmd/anjir2/internal/view/internal/draw/render_team.go`). The
board only reads the ledger.

The list is interactive. Up and Down move the selection one ticket; PageUp and PageDown move it by the body rows minus
one, in tickets; Home and End select the first and the last ticket. The selection is kept by ticket id across the
refresh, and the first ticket is selected when the selected one is gone. Enter opens the detail of the selected ticket:
the text `anjir2 show T-n` prints, reloaded every second. Esc, `q` and Enter go back to the list, and Ctrl-C quits. Keys
are read in raw mode. The mouse is not read, and an unknown escape sequence is dropped.

The detail text enters the board view as a function (`view.DetailFunc`). `cmd/anjir2/board.go` passes a function that
calls `App.Show` to `view.RunWithDetail`, so `cmd/anjir2/internal/view` does not import `cmd/anjir2/internal/app` (lower
packages never import higher ones). `view.Run` and `view.RunWith` pass no function, so Enter does nothing there.

The board is four packages (structure S1 and S2, architect decision D-5), with the same frames and keys as before.
`cmd/anjir2/internal/term` holds the raw mode, the key parser (`term.ReadKeys`) and the terminal size, and
imports nothing of this module. `internal/board` keeps the model: the snapshot read from the ledger (`Load`,
`LoadWith`), the stages, the status, the team and the liveness of the watchdog. `cmd/anjir2/internal/view/internal/draw`
holds the frames and the detail state, and `cmd/anjir2/internal/view` holds the live loop (`view.Run`, `view.RunWith`,
`view.RunWithDetail`, `view.Once`, `view.OnceWith`). `cmd/anjir2` calls `view` for the live board and
for `board --once`.

The automatic board pane opens at the top of the worker column with a floor of 23 rows when the column has room
(`boardMinRows`, `cmd/anjir2/internal/app/board.go`), so the full layout is the usual one. A board in a shorter
pane or tab, for example one started by hand with `anjir2 board` in a small terminal, falls back to the compact layout
at 16 rows or fewer. When the topmost pane of the worker column runs the board of another repository, as when a
second repository runs from the manager pane of the first, the run splits its own board below that board with
`--cwd` set to its repository (`newBoardPane`, `internal/herdr/board.go`). Both boards keep the floor
(`floorCount`, `internal/herdr/internal/layout/rebalance.go`), so the split needs twice the floor plus 5 rows for
each other pane of the column; with less room, or with a board already under that board, nothing is split
(`roomForSecondBoard`). Each board names its repository in its header.

**Not built:** any action from the board (it only reads); quota figures; the Occupancy table on the board; mouse clicks
and mouse-wheel parsing; a web UI; themes.

## 3. Harness independence (U3)

Copy the approach of rig: harnesses are data, not code (`claude`, `codex`, `omp`, `pi`, `opencode`, with
model and effort argument templates; prompt passed at launch so a TUI dialog cannot eat it). herdr gives every
harness the same pane, status and wait primitives. No code path may assume Claude Code; benchmark run 6 already ran
Sonnet manager, pi workers and opencode reviewers.

## 4. Ledger: what is recorded (U4)

One SQLite file per project, ten tables, nothing else:
- `tasks`: id, title, tier, status (`open`, `working`, `review`, `done`, `stopped`, `closed`), branch, created, finished.
- `runs`: id, task, role, harness, model, pane, status, started, ended, exit reason.
- `events`: id, task, time, kind, text. The text may span several lines. The ledger cuts the text of every kind
  but `report` to its first 1000 runes. It keeps a `report` text whole up to at most 16000 runes, and past that
  keeps its head and tail around a cut marker. `anjir2 report` already clips a filed report to 12000 runes plus
  its own cut marker, so the ledger stores a filed report whole.
  Kinds: `tier` (with its reason), `dispatch`,
  `report` (the whole report the writer filed), `test` (pass or fail and the command), `gate-host` (where the test
  commands of a gate round ran), `verdict`, `watchdog` (what it saw, what it
  did, and who decided: rule, Jev with probability, or user), `escalate`, `merge`, `close`.
  close = a task that stopped is closed with a reason by the user or the manager. anjir2 closes a task itself in two
  cases: a brief-only run whose round does not block closes its own task (`internal/flow/brief_only.go`), and a
  landing walks its supersedes chain back and closes each stopped task with the cause `superseded`, up to the first
  task that is not stopped or a read error (`cmd/anjir2/internal/app/supersede_close.go`).
- `settings`: key, value. The details text of a decision is not a table: it is the setting row
  `decision.details.D-<n>`, read with the decisions (`internal/ledger/decisions.go:220`).
- `decisions`: id, time, question, answer, decided_by, why, and since v6 `open` and `answered_at`.
- `pushes`: id, time, approval, sha, remote, branch, state, error.
- `pane_queue`: id, pane, seat, text, queued_at, delivered_at.
- `gates`: id, sha, status, pid, started_at, ended_at, detail.
- `goals`: id, set_at, target, set_decision, evidence, accept, state, ended_at, end_decision. One active row at a time
  through the partial unique index `goals_one_active`; added at schema v14 (`internal/ledger/migrate.go:147-173`).
- `goal_checks`: goal, time, task, sha, result, value, detail; added at schema v14.
Not recorded: prompts, transcripts, screen dumps, diffs (git has them). Readable with one `anjir show T-n`.

Since schema v4 `tasks` also carries what a resume needs when the client (`anjir2 run`) dies while the agent panes
live: `request` (the request that started the task, as opaque JSON; the ledger does not know its shape and it holds
no secret), `worktree` (the worktree path) and `client_pid` (the pid of the client process). A row written before v4
reads as not set.

## 5. Notes and summary (U5)

No LLM for notes. Workers end with a short report message (rig sent it to the manager with a `say` command). At the end, a script
prints the summary from the ledger and git: tier, runs (harness, model, time), test result, verdict, diffstat,
watchdog decisions. Tokens per run from the session files (the benchmark's `tokens.py`).

## 6. Review (U6)

Only in the reviewed tier, one round, read-only reviewer, findings as a short list ending with a verdict line
(`OK` or `blocking: <reason>`), like herdr-workflows' `expect:` final-line verdict. One fix by the worker, then the
project test decides. Then the verification: a lane of the same model as the reviewer, in a new pane, checks once that each blocking finding is really fixed by running the project, and that the fix broke nothing else. Its verdict is recorded as a verdict event with the prefix `verify: `. OK lands the task; blocking stops it (escalate names the verification reason, nothing lands, the worktree is kept). No fix follows the verification on its own. After this stop, the user can close the task, relaunch it with `anjir2 run --supersedes T-n`, or, once per task and while the task has one of its three continues left, run `anjir2 continue T-n --fix-ok D-n` with a decision whose question starts `fix: continue T-n:` and that the user or a delegate answered yes. That continue records the dispatch `continue: at review fix after a blocking verification by D-n (k of 3)` and gives the findings of the blocking verification's report to a new writer session on the kept worktree. The project test runs on its work: a failing test stops the task, and a passing one leads to one more verification on the model that reviewed, on any lane of that model but never another model. A second blocking verification stops the task for good: a later continue is refused with `the last stop was a blocking verification; its one fix round after a blocking verification is spent, so it goes to the user: close it with anjir2 close T-n "<reason>", or relaunch it with anjir2 run --supersedes T-n`, unless one of the command's earlier checks refuses it first. A failing test after the review fix, in the review's own fix round or in a `--fix-ok` round, stops the task with cause unset: a later continue is refused with `the last stop was a failing test after the review fix; continue does not run the tests again, and the review's one fix round is spent, so it goes to the user: close it with anjir2 close T-n "<reason>", or relaunch it with anjir2 run "<task>" --supersedes T-n, which closes T-n when it lands`, unless one of the command's earlier checks refuses it first. A first review that is OK has no verification.

A held ready task (`anjir2 run --hold`) can also get one fix round when a review outside anjir2, such as one on a pull
request, blocks it. Put the blocking findings in a file (UTF-8, not blank, at most 16 KiB) and run `anjir2 continue
T-n --fix-ok D-n --findings <file>`. The decision is of the same kind as above: its question starts `fix: continue
T-n:` and the user or a delegate answered yes. A decision that already backed a fix round of the task is refused. The
findings go to a new writer session on the kept worktree, the project test runs, and a lane of the model that reviewed
the task verifies the fix, never a lane of another model. When that passes, the task ends ready and held again; a failing
test or a blocking verification
stops it. The round happens once per task and uses one of its three continues. It needs squash mode, a task of the
reviewed tier with a recorded review, a clean worktree and no landing begun; otherwise the continue is refused before
anything is written (`fixHeld`, `internal/flow/outside_fix.go`; the answer and the file are checked in
`cmd/anjir2/internal/app/fix_ok.go`).

The reviewer judges the work against the stored request of the task. When a later decision changes that request,
`anjir2 note T-n --decision D-n[,D-m] [--from <seat>]` puts the decision into the prompt of the task's next review and
verification, with its question and answer and the rule that the decision wins where it differs from the request. A
review that already runs does not read it. An open or unknown decision, a done or closed task, and more than 5
different decisions on one task are refused (`cmd/anjir2/internal/app/note.go`, `internal/flow/review_decisions.go`).

### Brief contract (D-2577)

A brief is a task text with a whole line `## Goal`; a text with the earlier heading `## Brief questions` counts as a
brief too (`IsBrief`, `cmd/anjir2/internal/app/internal/briefcheck/brief.go`). `anjir2 brief check` requires five
sections, each a heading line outside fenced blocks with at least one non-blank line under it: `## Goal`,
`## Behaviour and boundaries`, `## Scope`, `## Required tests` and `## Acceptance`. It no longer requires
`## Brief questions` or `## Gap checks`. It also reads `## Size` (below) and exactly one `anjir2 run` line, which the
manager skill puts under `## Launch` as `anjir2 run --detach "$(cat <absolute path of the brief file>)" --scope ...`.
The check scans that line for backticks and `$` forms (`$NAME`, `${NAME}`, `$(...)`) and gives a FAIL for each,
except that one `$(cat <path>)` task word (`launch.go`); it does not detect other shell syntax, such as an unquoted
glob. When the brief holds a `## ` heading outside fenced blocks and the line parses a task word that is not the
whole-word `$(cat <path>)` task form, the check gives one FAIL, `launch: line N passes only the title "<task>", not
the brief file; use "$(cat <brief file>)" as the task: a launch that passes only a title carries no brief to the
writer` (`hasSections`, `launch.go`); a brief with no heading gets no title-only FAIL; the other launch-line
findings, such as a shell expansion in the task word, still apply. More than 40 prose lines (lines
outside fenced blocks that are not blank and do not start with `#`) give one warning, never a FAIL.

The name checks read the project's `[files]` patterns, not one language's test syntax. Each `--scope` path must be
tracked by git, or be listed in `--new` or sit under a directory listed there
(`cmd/anjir2/internal/app/internal/scopecheck/scope_check.go`). Each
`--require-tests` name must be a whole word in a file of the `[files] tests` set, or be declared new in
`## Required tests` as `- Name (new)` with a place to hold it: a test file in `--new` or `--scope`, a `--scope`
directory, or a `--new` path without an extension. The
search covers every test file, so an unchanged test outside the scope is a warning, not a FAIL. Test-like names in
the Acceptance section's backtick spans and command blocks that no test file holds and the brief does not declare
new are warnings (`cmd/anjir2/internal/app/internal/flagcheck/tests.go`).

The scope check also looks for uses outside the scope: a name that the brief mentions, that a source file in the scope
declares and that a file outside the scope uses. Each one gives the warning `scope: <name> (defined in <file>) is used
outside the scope: <files>`, with at most five files named; the verb is `declared in` or `named in` for the other
languages below. `anjir2 brief check` and `anjir2 run` both print it, and it never refuses a run. The names are the
identifiers in backticks and the last part of dotted names such as `pkg.Name`, at most 40 of three letters or more
(`cmd/anjir2/internal/app/internal/scopecheck/scope_grep.go`). How a name is followed depends on the language of the
file:

- Go: the check parses the files with `go/parser` and follows package-level declarations and methods, so a local
  variable of the same name does not count (`scope_ast.go`). When the brief holds an exact diff, it also follows the
  Go declarations whose signature or spec the diff changes, even when the text does not name them; a change only
  inside a function body adds no name (`scope_diff.go`). A Go file that does not parse, or that
  belongs to no Go module, falls back to a text match.
- JavaScript and TypeScript, Python, Rust, shell, ABAP, Java, Kotlin, C#, C and C++, Ruby, PHP and Swift: a scope file
  counts only when it declares the name in a form of its language, such as `def`, `class`, `fn` or `export NAME=`.
  Comments are ignored, and so are most string contents. Outside the scope, files of the same language family, shell
  files, XML and HTML files and files of an unknown type can count as a use (`internal/langdecl/langdecl.go`).
- Any other file, except XML and HTML in the scope, which declare no names: the name counts wherever it stands as a
  whole word, when it has at least three letters.

Before the launch the architect reads the brief, the code it cites and the manager's brief check output, changes
no file, and blocks only on a concrete blocker. It records its OK as an answered decision whose answer is
`OK. sha256 <full sha256 of the brief file>` (`assets/skills/architect.md`). With an architect pane set,
`anjir2 run` refuses a brief unless an answered architect decision starts its answer with `OK` and names, in its
question or its answer, `sha256 <hex>` with 8 to 64 hex digits. Run never reads the file: it hashes the task text it
receives, and that text plus one newline, and the hex must start one of those two hashes
(`cmd/anjir2/internal/app/brief_ok.go`). Because `"$(cat <path>)"` drops every trailing newline, the full sha256 of
the brief file matches only when the file ends in at most one newline; a file that ends in a blank line needs an OK
that names the sha256 of its text with the trailing newlines removed, or of that text plus one newline. A `--brief-only` run skips the architect OK check
(`run.go`). The skills no longer use
`anjir2 brief check --review`, which the command still accepts, so the flow's brief round at launch is the one model
review of a brief; when it blocks, the run can correct the brief once and check it once (below). That round is skipped
for `--brief-fixed`, for `--no-brief-round` (below), and for a brief
whose same text and scope need no further round: they passed the round of any earlier run with a reviewer's OK,
`--brief-only` or not, or an earlier `--brief-fixed` run answered the gaps of a round with them. On the one-shot and
spec tiers it is also skipped when no reviewer lane on another model is found. On the reviewed tier,
`briefLaneRequired` (`cmd/anjir2/internal/app/brief_required.go`) refuses the launch instead. A relaunch of such a
brief, for example after the writer's provider failed, goes straight to the writer (`BriefPassedKey`,
`internal/flow/brief_review.go`; `internal/flow/brief_only.go`).

The brief round runs on the lane of the `brief-reviewer` seat. It never runs on the brief author's model: the setting
`seat.brief-writer.model` when set, else `model` under `[seats.brief-writer]`, else the writer's model. An actor or a
`lanes` list of the brief-writer seat does not count, and `seat.architect.model` plays no part; the refusal line names
the source. When the lane has 0 percent left, the provider blocks the round, or the reviewer stays idle twice, the
round moves to the next lane in the seat's `lanes`. That can be the same model on another harness, which may use another
account with its own quota. At launch only a refused login drops a brief round alternative; an alternative at 0 percent
is kept, and the round reads its quota again when it reaches it. Each lane runs at most once per round (`briefAlts`,
`cmd/anjir2/internal/app/brief_lane.go`).

A blocking verdict stops the task with cause `brief`, unless the `brief-writer` seat has a usable lane on another
model than the lane that reviewed. Then the run corrects the brief once inside the task (`briefFix`,
`internal/flow/brief_fix.go`). One brief-writer run in a pane of its own gets the brief and the blocking findings and
writes a corrected brief. The first line, the scope, the required test names, the test command and the tier cannot
change. The corrected text replaces the task's stored text, and a brief reviewer on another model than the corrector
checks it once (`correctedBriefLanes`, `internal/flow/brief_corrected.go`). When the check passes, the writer starts
on the corrected text. When it blocks, the task stops with cause `brief` and a reason that names the corrected
brief's file; there is no second correction. The spec tier, `--brief-only` and `--merge` never correct a brief.

Where a correction stops decides whether `anjir2 continue` can pick it up:

- Before the corrected text is stored, every failure of the correction has cause `brief`, with the reason after
  `brief gaps: `, also when a pane, a timeout or a file was the reason. Continue does not pick it up.
- Once the corrected text is stored, a stop because no brief reviewer on another model than the corrector is left, or
  because the brief files for the check cannot be written, is an outside stop. Continue then checks the corrected
  brief again and does not correct it again (`internal/flow/brief_review.go`; `briefRoundOnly`,
  `internal/flow/continue_plan.go`).

The corrector lanes are the `brief-writer` seat's own lane first, then its `lanes`. A lane that is not installed, not
in the seat's `models`, inside a `not_during` window or without quota is left out at launch. The first of them on
another model than the lane that reviewed runs the correction. When all of them are on that lane's model, the run
prints `brief correction skipped: no corrector lane on another model than <lane>` and the task stops. A problem with
the seat never refuses a run: anjir2 prints one line that starts with `brief correction: seat "brief-writer": ` and
goes on with the lanes that are left. A seat nobody set up means no correction and no line, so a project that wants
corrections gives the seat a lane on another model than its brief reviewer's (`briefFixers`,
`cmd/anjir2/internal/app/brief_fixers.go`).

One goal gets two blocked brief rounds; the next one needs a yes. The goal is every task with the same title that is
not done, plus the stopped tasks the run replaces through `--supersedes`; rounds from before the newest done task of
that title do not count. A task counts once, also when both its first verdict and the check of its corrected brief
block (`internal/ledger/brief_rounds.go`). At the limit `anjir2 run` refuses, lists the blocked
rounds and prints the question to record: `brief: run "<task title>": start another brief round? (a) yes, (b) no`.
Record it with `--open --yes-option a`; after the user or a delegate chose (a), run again with `--rounds-ok D-n`. One
answer allows one round (`cmd/anjir2/internal/app/brief_rounds.go`). `anjir2 show T-n` and the board print the count.
A small change can go without the round: `--no-brief-round` is for the one-shot tier with exactly one `--scope` path,
a regular file or a new file named in `--new`. It is refused together with `--brief-only`, `--brief-fixed`, `--merge`
or a `--reviewer-*` lane flag (`cmd/anjir2/no_brief_round.go`). After the writer, a change of more than 10 lines
(added plus removed) or of more than one file stops the task, and neither `[size] exclude` nor `--size-ok` lifts that
limit (`internal/flow/size.go`).

### Ticket size (D-1028)

The project's `.anjir2/project.toml` can have a `[size]` table (`internal/config/size.go`).
`max_changed_lines` caps one ticket's diff, code and tests, at 600 changed lines by default.
`max_package_lines` is a package's non-test source-line signal, default 400.
`exclude` lists path globs left out of the ticket count; its default is empty. A limit of 0 turns
that limit off, and a negative value is refused. An unknown key is refused by `Load`,
used by run, brief check and writing commands; only `LoadForRead`, used by read-only
commands, turns it into a warning (`internal/config/config.go`).

The ticket count is added plus deleted lines from `git diff --numstat`, between the ticket's
base and its HEAD (`internal/gitx/numstat.go`). Git's rename detection applies: a renamed
file counts its changed lines under the new path. Binary files count 0, as do paths matching
`exclude`. The git read has a two-minute bound; a partial or failed read is never a count.

Before launch, every brief (as defined in Brief contract above) carries
`## Size`, with its first non-blank line starting `Estimate: N changed lines`. With the
ticket cap enabled, `anjir2 brief check` reports FAIL for a missing or malformed estimate
or one over the cap, and `anjir2 run` refuses such a brief before anything is recorded.
A plain task is not checked at launch. The parser is
`cmd/anjir2/internal/app/internal/briefcheck/size.go`; the checks are wired in
`cmd/anjir2/internal/app/brief_check.go` and `cmd/anjir2/internal/app/run.go`.

With the ticket cap enabled, the manager or the brief writer splits the ticket at brief time
when it holds more than one separately testable behaviour, whatever its size, or when its
non-test lines, generated and lockfile churn included, exceed half the cap. Test lines do not
count toward that half, but the total estimate includes them, and the cap itself still counts
code and tests. If the total is over the cap, the manager settles it before launching: split
the ticket, or get a yes for `--size-ok` (below).
This is guidance in the seat skills (`assets/skills/brief-writer.md`, `manager.md` and
`architect.md`): no command enforces the half.

After the writer, once the test and scope gate passes and before the first review (or,
for a one-shot, before landing), the flow counts the real diff (`internal/flow/size.go`,
`internal/flow/task.go`, `internal/flow/continue.go`). Over the cap, it stops with
`size: N changed lines (code and tests) over the ticket cap M: T in test files, O in other files; split the ticket by testable behaviour, or if it cannot be split, get a yes to a decision whose question starts with "size: continue T-n:" and run anjir2 continue T-n --size-ok D-n`.
For a reviewed task the line goes on when no reviewer lane's cap covers the change, neither whole nor split into code
and test files, or when it cannot be split that way (`noLanePart`; not with `--reviewer-over-cap`). It then says that
the size yes alone is not enough and asks to name a lane that fits in the same `anjir2 continue`, with
`--reviewer-harness`, `--reviewer-model` and `--decision`, beside `--size-ok`.
The stop leaves the cause unset and keeps the worktree for the split. A one-shot continued
from its `tested` checkpoint is counted too. The flow does not count again after a review
verdict. A failed or timed-out count is an outside stop; continuing retries the count.

Before a task goes ready or lands, `emptyDiffCheck` (`internal/flow/task.go`) stops one whose
branch holds no change against its base with `empty diff: the worker changed no file`. The
stop leaves the cause unset and keeps the worktree. A merge or adopt task is exempt, and a
failed diff read is an outside stop. A fresh held task runs the same check inside
`heldLandStage` (`internal/flow/continue_held.go`) before it goes held-ready; a continue of a
task already held-ready does not run it again.

For a diff that cannot be split by testable behaviour, `anjir2 run --size-ok D-n`
lets a brief's estimate exceed the cap and keeps the over-cap diff after the writer;
a brief without `## Size` is still refused. The decision must exist, be answered by
the user or a delegate (or by the architect when `[size] architect_ok = true`), be a yes
(the stored yes letter, or a yes word when the question stores no letter), and not have
been used before (the setting `size-ok.D-n` records its use). Its question must start with
`size: run "<title>":`, where `<title>` is the task title's first line cut to 80 runes.
To keep a task stopped by its size, use `anjir2 continue T-n --size-ok D-n` with a
decision whose question starts `size: continue T-n:` and whose answer meets the same
checks. The flag is also accepted after an outside stop or a crash, but refused after
any other stop; other continue checks still apply. The decision is stored with the
task, so a later continue of that task keeps the over-cap diff without a new answer.
A continue marks the answer used only once it is stored. When the size check keeps an
over-cap diff, its dispatch line ends `, kept by D-n`. The answer checks are in
`cmd/anjir2/internal/app/size_ok.go`, the launch check in
`cmd/anjir2/internal/app/run.go`, and the continue rules and storage in
`internal/flow/continue_plan.go` and `internal/flow/continue.go`.

Package size is a signal, not a gate. The stored diffstat marks a package over
`max_package_lines` with `*` (`internal/report/sizes.go`). Brief check warns when a
`--scope` directory already holds more source lines at HEAD than the limit; it never
reports FAIL for that package count. Use the signal to ask whether the package has more
than one job.

The ticket cap is judged before the per-model reviewer cap,
`[models."<model>"] max_changed_lines` (`internal/config/models.go`). For a diff that
passes the ticket cap, reviewer caps still choose among reviewer lanes (harness and model
combinations). With no excluded changed lines, a ticket cap no higher than the available
reviewer lane caps avoids a size-driven split review. Ticket exclusions do not reduce the
reviewer lane's count (`internal/flow/lanecap.go`).

## 7. Watchdog and human gate (U7, U10)

One long-running process, not a model session (the SUP request of 2026-11-04). It subscribes to herdr's event
stream (`events.subscribe`, `pane.agent_status_changed`) and reads pane state and tail via herdr.

| Sees | Does |
|---|---|
| pane has no agent after launch | relaunch once, then escalate (M1 does this in flow at dispatch; in M3 the watchdog applies the same rule to runs that disappear later) |
| agent `blocked` on a dialog or question | decides by rule (folder trust in the task's own worktree: yes, within the known limits of section 7.1); else asks Jev Choice over the offered options; acts when the probability is at or above the threshold and the action is reversible; records it; otherwise asks the user |
| agent idle or done without a report | nudges once; then escalates |
| no output for 20 minutes | resumes once; then another model from the roster; then escalates |
| project-manager idle with open tasks | nudges ("what next?") |
| question to the user that recorded rules or decisions answer | answers it, records the rule used |

Never decided by the watchdog, always the user: delete, install, push or merge to a shared branch, anything
irreversible (global CLAUDE.md rules). Every override is an `events` row with the source and probability, and the
end summary lists them so the user can revert.

Jev (TypeSafe, typed Choice and Score answers with probabilities) is optional: without a key the watchdog uses rules
and asks the user for the rest. Access options checked 2026-11-09:
- kenari.id: not offered (106 models in `/v1/models`, none Jev or TypeSafe; public pricing has no Jev).
- TypeSafe direct (`api.typesafe.ai/v1/systemone`, key from `console.typesafe.ai`): $42 per billion input tokens
  ($0.042 per million), output free (typesafe.ai). Cheapest: a watchdog decision is about 1-2 k input tokens, so
  1,000 decisions cost about $0.08. Minimum top-up not stated in the public docs; seen only after login.
- OpenRouter: `typesafe/jev-router` listed with variable pricing.
- thejevai.com: packs from $10 for 100,000 credits; the site says it is independently operated and not affiliated;
  not recommended.
- imajev (open weights 2B/4B/9B): free and local, but the user's test on the Mac mini was weak.
Decision (user 09:07 WIB): rules only, plus a pilot of imajev as the decider, replaceable by Jev when its quality is
better. Shape: `decide.Decider` interface (question, options, state -> choice, probability); adapters `rules`,
`imajev` (local model served as an OpenAI-compatible endpoint, as imajev's own docs run it with MLX or vLLM), `jev`
(TypeSafe). The decider is a config value; the ledger records which decider answered and its probability, so the
pilot can be compared before switching.

Addition (user 2026-11-10 10:59 and 11:00 WIB, option a): a hosted model decider runs beside the imajev pilot; the
09:07 decision stands. Provider and model are configuration, not code (user 11:00: "pilihan provider dan model bisa
dicustomize, jadi kalau satu saat udah ngga pake kenari atau model qwen hilang bisa diganti"). One adapter
`openai_compat` takes `base_url`, `model` and the name of the environment variable that holds the key (never the key
itself); kenari with `qwen3-5-397b-a17b:free` is the first default. imajev, served as an OpenAI-compatible endpoint,
uses the same adapter with a local `base_url`. Several deciders can be listed in order; the first that answers
wins, and swapping a provider or model is a config change only. Order: rules, then the configured model deciders,
then the user. A model decider acts only on reversible actions; delete, install, push and merge always go to the
user. A decider without typed probability records probability empty plus its provider and model, so the ledger
compares deciders on the same questions. A withdrawn model or unreachable provider falls through to the next
decider, then the user.

## 7.1 As built in M3

**What runs:** `anjir2 watchdog` is a long-running process that subscribes to herdr's event stream (`events.subscribe`, `pane.agent_status_changed`). Flags: `--repo DIR` (repository root), `--once` (one tick and exit), `--interval 30s` (tick interval), `--idle-exit 15m` (exit after this long with no running run, no open task and no live manager or architect pane; 0 means never, and the seat panes are not asked), `--dry-run` (write ledger rows without touching panes). One instance per repository is enforced through the ledger claim `watchdog.lock` (holds the PID). The heartbeat setting `watchdog.heartbeat` is written as RFC3339 UTC after each completed tick. A clean stop (SIGTERM, SIGINT, idle exit, context cancel) deletes the heartbeat and then releases the lock, in that order, in ONE ledger transaction, and only while the process still owns the lock: the ownership test, the delete and the release cannot be separated by a successor that claims the key in that window. A crash (`kill -9`) leaves the heartbeat, and the next watchdog reports the gap. `anjir2 run` starts a watchdog only when the lock is NOT held by a live process (a dead pid, a lapsed claim or an unparsable owner all start one): a fresh heartbeat alone no longer counts as a running watchdog, because a stopped one leaves its last stamp behind and a clean stop now clears it. The heartbeat remains for the board's status line and for the gap notice. The loop runs: observer (reads running runs from the ledger and herdr pane state/tail) -> rules table (decides actions) -> executor (carries them out). Per-pane herdr subscriptions require a `pane_id` for `pane.agent_status_changed`. Checkpoint rows are written every 30 minutes. The always-armed rule: a loop that is dead or does not complete a tick for `StallAfter` is reported with a heartbeat gap notice and a stuck-loop notice.

**Mode and rollout:** The setting `watchdog` takes values `off` | `dry-run` | `on` (default `on`); the flag `--no-watchdog` on `anjir2 run` turns it off. `anjir2 run` starts the watchdog detached with its log in `~/.anjir/logs/watchdog-<hash>.log`, outside the repository. A changed setting applies only to a watchdog that starts AFTER the change; a running one keeps its mode until it exits by idle exit or is restarted. ROLLOUT: dry-run first (decision rows are written to the ledger, no pane is touched), read the `Watchdog decisions:` block of `anjir2 show` and the log, then switch to `on`.

**Stall threshold:** ONE value, `stall_after_minutes` (default 10 minutes), used by the live stall guard of `internal/flow` and by the watchdog. The original design text in section 7 said 20 minutes: 10 is what was proven in practice (a kenari stream that stalled for 10 minutes in one turn was caught correctly); the config key is the single source. The first sighting of a pane starts its silence clock at the observer's Now (a restarted or late watchdog never judges a run stalled at once; observed 2026-11-11). The live stall guard sends no plain stall interrupt to a pane herdr reports as blocked, and restarts its stall clock instead (`paneBlocked`, `internal/flow/guard.go`); a failed pane read is not blocked, so it never hides a stall. The watchdog still handles the blocked pane by row b below.

**Rules table:** One line per row of design section 7, as the code implements them today:
- **Row a (no agent):** relaunch once, then escalate. NOT automated: the executor records the row and hands over to the user; the table escalates at the next step.
- **Row b (blocked dialog):** decides by rule (folder trust in the task's own worktree: yes, except a menu whose cursor does not start on a yes, see "Known limits" below); else asks the decider chain over the offered options; acts when the probability is at or above the threshold and the action is reversible; records it; otherwise escalates. A model decider acts ONLY on a question marked `Reversible`; `delete`, `install`, `push` and `merge` always go to the user (fail closed; a word list is a second layer, matched per word on `Action`, `Text` and `Options`).
- **Row c (idle/done without report):** acts only after `StallAfter` of silence, like row e (a freshly launched pane is idle for a moment before it processes its brief; observed 2026-11-11, a reviewer nudged 2 seconds after dispatch). A zero `LastOutput` is unknown silence and gets no action. Then: nudges once, then escalates. The escalate needs ANOTHER `StallAfter` of silence counted from the nudge itself (`Run.LastNudge`, the time of the newest `nudge` row of that pane, read back from the ledger by the observer): the silence that earned the nudge is already old, so without that second clock the very next tick (30s later) would escalate. An unknown nudge time (zero `Run.LastNudge`, a failed or empty lookup) does not silence the row: the escalate then counts the silence from `Run.LastOutput`, as it did before the nudge time existed, and the observer keeps a warning about the failed lookup. The nudge counter is the per-pane `nudge` row count (`Counts.Nudges`), shared with row e, so one nudge on a pane is spent for both rows. Exception: a writer whose report is filed while its reviewer is active is never nudged or escalated (waiting for review).
- **Row d (stall):** resumes once, then switches model (when the roster has alternatives), then escalates. Uses the single `stall_after_minutes` threshold (default 10 minutes). In production the switch-model step is never reached (see the capabilities gap below).
- **Row e (writer idle with report):** nudges once then escalates, with the SAME counter as row c (`Counts.Nudges`, one nudge per pane, not a separate cap): an earlier nudge written by row c already spends it, so a newly filed report on an idle writer with `Nudges=1` escalates once its silence reaches StallAfter, with no second nudge (watchdog.go:264-266). Only applies when the reviewer is not active.
- **Row f (manager idle):** nudges ("what next?") with a cap of 3, then escalates.
- **Row g/h (recorded questions):** the forbidden-word check reads the QUESTION TEXT only (`q.Text`, per word, case-insensitive): a question text containing `delete`, `install`, `push`, `merge` etc. always escalates to the user, and the rule name or the rule's answer is never checked, so a benign question is answered by a rule whose name or answer contains such a word. Otherwise the first rule whose `Contains` matcher appears in the question text (case-insensitive) answers it. In production no user question reaches the table yet (see the capabilities gap below).

**Relaunch and switch-model are not automated.** The executor of rows a and d only RECORDS the row (prefix `relaunch` or `switch-model`, with the line `needs the flow: handed to the user`) and notifies the manager pane; it never starts or restarts a run itself. The handover goes to the user, and the table escalates at the following step (source: `cmd/anjir2/internal/app/internal/loop/watch_exec.go`, `executeRelaunch`, `executeSwitchModel`).

**Escalate dedupe: ONE row per episode, per run, per mode.** The key of an escalate row is three parts kept apart: the reason text cut to at most 120 runes, the mode that wrote it (dry-run or live), and the run marker `[run:<id>]` the row carries. An escalate row is a duplicate only when a row with the same key appears after the last non-escalate row that ends that run's episode: a resume, a nudge, a decide, a checkpoint or a report starts a new episode, so a stall that comes back after progress escalates again, and progress of ANOTHER run leaves this episode alone. For RunID 0 (the manager row and the user-question rows) every non-escalate row of the task ends the episode, whatever run marker it carries; a stored row without a run marker can belong to any run, so it ends every run's episode too. Dry-run and live are separate modes: a dry-run row never suppresses a live row of the same episode, and switching the mode (dry-run -> on, or back) escalates once again in the new mode. Within one mode, dry-run writes ONE escalate row per episode, the same as mode `on` (it touches no pane, so it notifies nobody). Because the run marker is its own part of the key, a long reason is truncated without losing it, and two runs that reuse a pane and a reason never dedupe against each other. When the ledger read fails, the executor falls back to the last escalate row of the task, so a transient read error does not repeat one (source: `cmd/anjir2/internal/app/internal/loop/watch_escalate.go`, `escalationKeyOf`, `duplicateEscalate`, `rowEndsEpisode`, `lastEscalateMatches`).

**Report accounting after the dry-run fix.** The observer counts a report as filed when the inbox of the task holds a report of that role whose stamp is at or after the run's start, whether it is still unconsumed (`<stamp>.txt`, `<stamp>.<role>.txt`) or already consumed (`<stamp>.read`, `<stamp>.<role>.read`): the flow consumes the report before the watchdog looks, and a consumed report is still the report of that run (a report of an earlier run of the task has an earlier stamp and does not count). The flow ends the writer's run when it consumes the writer's report, and the reviewer's run when it consumes the verdict; a review fix round is a NEW code-writer run on the writer's pane (source: `internal/report/report.go`, `Filed`; `internal/flow/flow.go`, `internal/flow/task.go`, `internal/flow/review.go`, `internal/flow/gate.go`).

**Resume (`internal/flow/resume.go`).** `flow.Resume` picks a task up again after the client (`anjir2 run`) died while
the writer's pane lived on. It loads the task, its stored request and worktree, and asks `PlanResume`
(`internal/flow/resume_plan.go`) whether the state is resumable: the status is `working` or `review`, the recorded
`client_pid` is dead (on macOS and Linux signal 0, where EPERM counts as alive; on Windows the process handle
answers, `internal/proc/alive_windows.go`), exactly one run is running, its pane still exists and holds an
agent (`herdr.Client.PaneAlive` over `pane get`), and no report of that role was filed at or after the run's start
(`report.Filed`). Only the writer stage continues: ownership is first claimed with one compare-and-swap of `client_pid`
(`ledger.ClaimClientPID`, from the pid the plan read, `NULL` included), so two `anjir2 resume` processes that planned
from the same dead client pid cannot both take the task; the loser returns `resume refused: another client took the
task` and writes nothing. The winner records the new client pid, records a `dispatch` event
(`resume: reattached to the writer on pane <pane>`), adopts the running writer run as it is (no new run, harness, model,
actor or start time), sets the status `working` and then follows exactly the path `Run` follows from the wait for the
writer's report (same stall guard, timeout, test and scope gate, review, diffstat, land and cleanup; `Run` and `Resume`
share it in `internal/flow/task.go`). Every other state is refused fail-closed: a live or unknown client, a reviewer
stage, a pane that no longer exists, a pane that exists but holds no agent, a pane state that cannot be read, a report already filed, several running runs, another status, an unknown task, a task without a
stored request. A refusal launches nothing, opens no pane, touches no worktree and changes no status; it records ONE
`escalate` event with the reason and returns `resume refused: <reason>`, and a repeated refusal of the same episode
writes no second row (the dedupe key is cut to the 1000 runes the ledger keeps, so a long reason still dedupes, and a
whole recovery refusal fits: the ledger keeps the instructions, not a cut that loses them).
Reviewer resume is not supported in M3: the verdict round cannot be inferred from the ledger and the inbox (a reviewer report does not say which review round it answers), so a review that was in flight is left as an
escalation for the user rather than run twice. The command is `anjir2 resume T-n [--no-notify]` (`cmd/anjir2/resume_cmd.go`): it prints the task id on stdout and exits 0 when the task lands, returns a refusal as `anjir2: resume refused: <reason>` with exit 1, opens no board, starts no watchdog and launches nothing.

**D3: the herdr server stopped or crashed.** The research of 2026-11-09 (D2, D3, D3b) found that a herdr server stop or crash kills every agent, and that a restart restores the layout and the cwd only: without integrations the panes come back as EMPTY SHELLS with agent status `unknown` and nothing is relaunched; with the herdr integrations installed (D3b) herdr relaunches the agent into its conversation, but it comes back idle, without the pane's launch env and flags, and waits for a prompt. Two different things are therefore kept apart: the HERDR INTEGRATION may relaunch an agent, and ANJIR2 never does. The recovery is MANUAL and has two steps: 1) in the restored pane, in the task's worktree, make sure the agent is present (already relaunched by the herdr integration, or start it with its `--continue` option: `claude --continue`, `pi --continue`), then send the prompt `continue` to the agent; 2) then run `anjir2 resume T-n`. Automatic relaunch by anjir2 is NOT planned in M3. `PlanResume` reads the pane with `herdr.Client.PaneState` (`pane get`) and tells the two restored states apart: a pane that EXISTS but holds no agent is refused with the two steps above, naming the pane, the worktree, the harness of the running writer run and the task; a pane that does NOT exist is refused with the manual close or land, because herdr may have restored it under another id and no pane is guessed by its cwd. A herdr failure while reading the pane is refused with `cannot read the state of pane <id>: <error>`. The pane id after a restore is NOT verified by anjir2: if it differs from the stored one, the task cannot be resumed in M3 and the refusal says so. Each refusal is one `escalate` row per episode, as every other refusal is, and the row keeps the whole message.

**Evaluate and observer wiring:** `watchdog.Evaluate` takes an `Input` struct (runs, manager state, user questions, rules) and returns `Action` recommendations. The observer (`cmd/anjir2/internal/app/internal/loop/watch_observe.go`) wires the real sources: `Observer.Tick` reads `RunningRuns` from the ledger, pane state and tail from herdr (`herdrPanes.State/Tail`), report files from the inbox, and event history for caps. It fills `Now`, `StallAfter`, `Runs`, `ManagerIdle`, `OpenTasks`, `ManagerNudges` and `ManagerIdleSince`. The executor's `executeAnswer` only notifies the manager; there is no user-question delivery channel built yet.

**Capabilities of the rules table versus what is wired in production:** `watchdog.Evaluate` SUPPORTS three inputs that the production loop does NOT fill yet:
- `RosterLeft` (the function that answers "does the roster have another model for this task?", used by row d for switch-model);
- `UserQuestions` (the questions of the user waiting for an answer, input of rows g/h);
- `Rules` (the recorded rules, the other input of rows g/h).

The observer leaves all three at their zero value, and the loop passes the observer's `Input` to `Evaluate` unchanged (`cmd/anjir2/internal/app/watchdog.go` around lines 160 to 162, `cmd/anjir2/internal/app/internal/loop/watch_loop.go` around line 190, `cmd/anjir2/internal/app/internal/loop/watch_observe.go` around lines 293 to 310). The table behaviour of these three names is tested through `Evaluate` itself, not through the production loop. Two consequences, both a known gap and not a bug in the table:
- a run that stalls after the resume escalates immediately, because `RosterLeft` is nil and nil counts as "no alternatives": the switch-model step is never reached in production;
- a recorded rule never answers a user question, because no source of user questions exists yet.

Escalating immediately is the conservative behaviour (safe: it hands over to the user instead of choosing a model). The gap is open: it is not done, and no part of it is implemented. Known gap; not planned for M3 (ticket T-63 cancelled 2026-11-11); revisit when a user-question source exists.

**Deciders:** The Chain order is: rules, then the configured model deciders in file order, then the user. A model decider acts ONLY on a question marked `Reversible`, and `delete`, `install`, `push` and `merge` always go to the user (fail closed; a word list is a second layer, matched per word on `Action`, `Text` and `Options`). The threshold `decide_threshold` (default 0.8) applies ONLY to a typed probability; a decider without a typed probability (`openai_compat`) records `p=empty` and may act when the question is `Reversible`. No built-in model decider and no network by default. Ready-to-copy examples (key names checked against `internal/config`):

```toml
[[deciders]]
name = "kenari"
type = "openai_compat"
base_url = "https://kenari.id/v1"
model = "qwen3-5-397b-a17b:free"
key_env = "KENARI_API_KEY"      # the NAME of the environment variable, never the key
timeout_seconds = 20
```

and a local imajev served as an OpenAI-compatible endpoint:

```toml
[[deciders]]
name = "imajev"
type = "openai_compat"
base_url = "http://127.0.0.1:8080/v1"
model = "imajev"
```

kenari needs a key in the environment variable named by `key_env`. Swapping a provider or a model is a config change only. The ledger rows show `source`, `provider/model` and `probability`.

**Override summary:** `anjir2 show T-n` prints a `Watchdog decisions:` block (`decide`, `answer`, `nudge`, `resume`, `relaunch`, `switch-model`, `checkpoint` rows and `escalate` rows; internal markers `[fp:...]`, `[dry-run]` and `[run:...]` are stripped). dry-run rows and the manager-nudge-failed rows COUNT toward the caps (safe: fails closed).

**Known limits:**
- A trust menu whose cursor starts on No, or on anything else that is not a yes, is not answered by the rule, since Enter on No closes the agent: it escalates to the manager and no key is sent. The one exception is Claude Code's own trust screen, read line by line, with `No, exit` above the yes: the watchdog sends `down`, and sends Enter only on a later tick that reads the cursor on the yes (`cmd/anjir2/internal/app/internal/loop/watch_exec_decide.go`; `TrustMenu` and `TrustKey` in `cmd/anjir2/internal/app/internal/loop/internal/dialog/trust.go`).
- In any other trust dialog, a path that contains a quote character is not answered by the rules and goes to the user (the quote parser fails closed).
- Folder-trust is answered only when the dialog path equals the run's worktree exactly (never a subdirectory). Claude Code's trust screen may also name the repository's main checkout, when its next line says that it was opened from that worktree.
- `anjir2 land` for a stopped task does not exist (landing a stopped task is done by hand).
- The first stall guard gap for reviewers (the live guard of a reviewer wait is off because the reviewer's own session cannot be identified) is closed by the watchdog loop, which judges every running run, reviewers included, from its own pane.

**INCIDENT 2026-11-11 13:50 WIB:** A worker's own test run or script reached the REAL ledger of the main repository and the REAL herdr: a `resume` row, a `watchdog.lock` (pid 19434) and a `watchdog.heartbeat` were written and one real prompt was sent to a real pane; the old rows stay in the ledger (the lock expires by its TTL). Causes: tests/scripts could open the real ledger and use the real herdr; the observer judged a run stalled at its first sighting. Fixes: the isolation guards (the herdr runner and socket, ledger paths outside the temp directory, the repository helpers of `cmd/anjir2/internal/app`, the git writers of `internal/gitx`; inside a test binary or with `ANJIR_UNDER_TEST=1`), the shared child-process helper `internal/testenv`, a scan that rejects unguarded test code, first sighting = Now. Rule: scripts that break production lines live inside the worktree.

**Debt of T-44:** The debt of task T-44 (herdr pane-state and ledger running-runs code placed in `cmd/anjir2/internal/app`) was PAID in the command ticket: the code lives in `internal/herdr` and `internal/ledger` now (checked with `rg`).

### Later changes (2026-11-12)

- Row a (relaunch, and the escalate after a relaunch) acts only after a start grace of 90 seconds from the run's start; the flow waits the same window. A run whose start is unknown never gets this action, and a `started_at` that does not parse counts as a zero start.
- Manager nudge (row f) acts only when no run is live. It nudges once per idle episode (the count is per episode, read from the ledger since the episode started). A manager still idle after twice the stall bound from the episode start gets one escalate. The episode start lives in memory, so a restarted observer starts a new episode and may nudge once more.

### Later changes (2026-11-13)

- Manager nudge with no open task (row f, D-10, D-14): `evaluateFinishedManager`
  (`cmd/anjir2/internal/app/internal/watchdog/manager_rows.go`) nudges the idle manager ONCE per finished task. The task
  is the one with the highest number, not the latest finish, and a finished task is `done`, `closed` or `stopped`; its
  id is stored as `manager.nudged-after`. The nudge waits 60 seconds after the manager starts waiting for input
  (`managerFinishedWait`, `cmd/anjir2/internal/app/internal/watchdog/manager_rows.go`), or the full stall bound when the
  manager has a seat background job this tick (`ManagerBackground`, set by the observer from the process tree; see "Seat
  background jobs" below). It never escalates.
- Manager nudge with open tasks (row f, D-18): `evaluateManager` measures the idle time from `managerIdleStart`, the
  later of `ManagerIdleSince` and `LastRunLive`. `LastRunLive` is the last tick with a live run, kept in memory by the
  observer, and at watchdog start it is the start time, so the gap between two runs of one flow is not idle time.
- Seat background jobs (O3, O3b, D-15, D-16): each watchdog tick, for the manager and architect panes that exist, the
  observer reads the pane (`herdr.Client.ProcessInfo`, `herdr pane process-info`) and takes the claude process: the
  foreground process whose argv0 or command line is `claude`. It reads the seat only when the pane runs claude and
  waits for input (`herdr.WaitsForInput`). At most ONE `ps -A -o pid=,ppid=,time=,etime=,command=` call per tick on
  macOS and Linux, and on Windows one process snapshot (`internal/proc/list_windows.go`), gives the tree
  (`internal/proc`). A JOB is a descendant of that claude pid whose command contains `/shell-snapshots/`
  (the shell Claude's Bash tool starts; helpers such as caffeinate are not jobs). A process running `anjir2 wait` (or
  `anjir2 watchdog` or `anjir2 board`) below claude is not a job: the seat does not wait for it, and a wait hold can run
  for hours and is not a stuck job (`ownDaemon`,
  `cmd/anjir2/internal/app/internal/loop/internal/seat/jobs.go:190-192,214-231`). The observer sets
  `seat.<seat>.background` to the time (RFC3339, UTC) the seat was last seen with a job, and to the empty string ONCE
  when none is seen; a tick that does not read the seat (not waiting, not claude, or a failed read) changes nothing. For
  the manager, `ManagerBackground` is "the manager has a job this tick" (row f). Progress is the CPU time of a job's
  subtree. No growth for 30 minutes (`jobNoticeAfter`) gives ONE notice typed into the job's own seat pane through the
  input-line guard (`inputline.Clear`, on the last 20 lines, `guardLines`):
  `anjir2: background job <pid> has made no progress for 30 minutes: <command, cut to 120 runes>; is it still needed?`
  Still no progress 30 minutes after the notice (`jobEscalateAfter`) gives ONE escalate: the line
  `anjir2: needs you: background job <pid> of the <seat> seat has made no progress for <idle time>: <command>; stop it
  or say it is still needed` to the manager pane, and one taskless `escalate` event row whose line is the same text
  without the prefix. The manager line goes first: when it fails, no row is written and no mark is stored, so the next
  tick retries both. Marks live in memory, per job. A job is identified by its seat, its pid and its start time: the
  tick time minus `etime`, which has whole seconds. A later tick's start within 2 seconds (`jobStartTolerance`) is the
  same job, and a pid with a start further away is another job. Constants:
  `cmd/anjir2/internal/app/internal/loop/internal/seat/jobs.go` (`shellSnapshotsMarker`, `claudeCommand`, `guardLines` =
  20, `seatManager`) and `jobs_act.go` (`jobNoticeAfter`, `jobEscalateAfter`, `jobCommandRunes` = 120,
  `jobStartTolerance`).
- Permission prompts (P1, T-179): a blocked pane whose dialog text contains `Do you want to proceed?`
  (`permissionPrompt`, `cmd/anjir2/internal/app/internal/loop/internal/dialog/dialog.go`) is a tool permission prompt,
  kind `permission`. It never reaches the decide chain, and the watchdog never answers it (`permissionAction`,
  `cmd/anjir2/internal/app/internal/watchdog/permission.go`). While the dialog text contains `automatically block this
  request in` the action is `none` and no ledger row is written: the harness blocks the request by itself. Without
  that countdown the row escalates ONCE. When `internal/permprompt` can read the whole prompt from the screen, the
  reason is `permission prompt waits for the user: <command, cut to 600 runes>; anjir2 seat answer T-n --allow-once or
  --deny, outside the list ask the user`; else it is `permission prompt waits for the user: <command line, cut to 120
  runes>`. The dialog text is the last 400 runes of the pane's last 40 lines (`dialogTextRunes`, `tailLines`).
- Answering a permission prompt: the manager can answer for a running Claude Code seat with `anjir2 seat answer T-n
  --allow-once` or `anjir2 seat answer T-n --deny` (`cmd/anjir2/internal/app/seat_answer.go`). The task must have
  exactly one running run. `--allow-once` presses Yes once, and only for a command that the repository lists in
  `.anjir2/project.toml`; with no list, no command is allowed:

  ```toml
  [[permissions.allow]]
  command = "git status"
  options = ["--short"]
  ```

  `command` is the first words of the command, and every option used must be in `options`. The check refuses shell
  syntax such as pipes, `;`, `$` and redirections outside quotes, and any path that leads outside the repository and
  the worktree, into `.git` or to an ignored file (`cmd/anjir2/internal/app/internal/permcheck`). The command on the
  screen must also be the one Bash call the agent's session is waiting on, and that call must not ask to run without
  the sandbox. Outside the list, ask the user. `--deny` presses No and needs no list; the agent then waits, so tell it
  what to do instead. Right before the key the prompt is read again, and a changed prompt is refused. The answer is
  recorded first, as the watchdog row `permission allowed once: <command>` or `permission denied: <command>`, and then
  the key is sent.
- Pane owner check (D-11): every Prompt, Notify, SendKeys, Interrupt and RunCommand through `herdr.Owned`
  (`internal/herdr/owner.go`) first checks that the pane's cwd resolves to the same main worktree as the repository
  (`gitx.MainWorktree`: the parent of the git common directory, symlinks resolved). The cwd is the `foreground_cwd`
  field of `herdr pane get`, the directory of the agent process, falling back to `cwd` when that is empty; the raw
  shell value stays readable as `ShellCwd`, and `herdr.Client.PaneSession` reads both. The owner check and the
  transcript readers use the same field, `PaneSession.Cwd`. A pane that fails the check gets nothing typed and an
  error, and one warning per pane and repo per process; the one exception is a message to a shared seat pane (next
  bullet). `NewBoardPane` checks the pane it splits from and the new pane;
  the pane it splits from may also be another repository's board at the top of the worker column (`boardFrom`);
  when the check refuses the new pane, that pane is closed and no id is returned (`internal/herdr/board.go`).
  `anjir2 run` stores `manager.pane` only when its own pane passes, or when the pane's repository shares it as its
  manager (`servedSeat`), which stores it with no label. Reads (`Read`, `PaneState`, `PaneSession`,
  `ProcessInfo`) are not checked.
- Shared seat panes (D-2178): a repository A whose local setting `serves` lists repository B lets B's messages, and
  only messages, reach A's manager or architect pane. Every message path admits a pane Owns refuses as another
  repository's only when exactly one of B's `manager.pane` and `architect.pane` names it, an entry of A's `serves`
  resolves to B and A names the same pane as the same seat: the same shared-seat check (`admission` in `herdr.Owned`,
  with `sharedSeat`, `cmd/anjir2/internal/app/shared_seat.go`, read at send time; `Owned.Admit` exposes it with the
  tag, the seat, A's main worktree and A's hold). Prompt, Notify, Send, QueueMessage and the typed drain's Deliver of
  `herdr.Owned` run that check themselves, and the seat route of a Pi seat gets the line after it; `deliver.Deliver`
  (`say`, the architect feed and summaries, the open-decision notice) and the native queue drain call `Owned.Admit`,
  and `deliver.Deliver` also refuses a pane admitted as the other seat. Each admitted message starts with
  `[<base of B>] ` exactly once: the native text (Claude socket or Pi frame) gets it in `deliver.Deliver`, the line
  that points to the inbox file gets it in Send or QueueMessage, and a queued row at its enqueue; the inbox file
  stays in B, untagged. A line to a seat that A is refreshing, or whose refresh state B cannot read, waits in B; a
  held `deliver.Deliver` writes the inbox file and queues the line that points to it, without typing it. `anjir2
  handoff write` run in B for a shared pane also stores the handoff in A's ledger (`HandoffWriteHome`,
  `cmd/anjir2/internal/app/handoff.go`). The typed drain types only rows that carry the tag. In the native drain a
  tagged row keeps its tag on whichever path sends it, native or typed; the row waits when the pane is now shared as
  the other seat; and a queued row without the tag, for a pane that is now A's shared seat of that seat, is marked
  delivered, its native record dropped, with one warning that names it, and is never typed. Owns stays strict for keys
  (SendKeys), Escape (Interrupt), commands (RunCommand), labels, the stack, a board split from a pane that runs no
  board and the board's new pane; B's refresher skips a seat pane of another repository. When A's `serves` is read and
  lists no B, the refused-message warning gets ` (<A> does not list <B> in serves)` before `; nothing is typed into
  it`, say's refusal gets it before `; nothing was sent`, and run's not-stored line and set's label line end with it;
  a failed read of A adds nothing.
- Scratch folders (D-17, T-166, T-169): the flow creates `<os temp dir>/anjir2-<repo key>/T-n` for each task (the repo
  key is `config.RepoKey`, the key of the default worktrees dir) and starts the writer, the reviewer, the spec-writer
  and the plan-writer with `TMPDIR` set to it, and each launch prompt says so too (`scratchRule` in the worker,
  reviewer, verify, spec and plan prompts of `internal/flow/prompts.go`; the fix and stall prompts, which go to the same
  live session, do not repeat it). Each review round has its own folder `T-n.review` beside `T-n`, removed when the round
  ends unless `keep_panes = true`. A done task and `anjir2 close` remove both folders. A stopped task's `T-n` stays at
  first: it is the agents' TMPDIR and holds the files they left there (copies, notes, saved test output), and a
  continue creates it again, empty, when it starts a writer, fix or reviewer; a continue that only lands creates none,
  and the worktree, branch and ledger stay. `anjir2 clean` removes both folders of done and closed tasks only, except
  while a hand run is running. The watchdog sweeps leftovers once an hour, one task per tick, after it has judged the
  last list: both folders for a done or closed task unless a hand run is running; for a stopped task `T-n.review` when
  no run is running, nothing in it changed for an hour, it can be read, a process check that succeeds finds none and
  `keep_panes` is not true (independent of the two keys below); and a stopped task's `T-n` under two top-level keys
  read when the watchdog starts:
  `stopped_scratch_days` (default 7, 0 off, 0 to 1000) removes `T-n` once its newest entry and the task's stop time are
  at least that many days old, and `max_scratch_gb` (default 20 GiB, 0 off, 0 to 1000, per repository) counts `T-n` and
  `T-n.review` of every ledger task as file lengths and over the limit removes `T-n` of stopped tasks oldest first by
  the later of newest entry and stop time until the total is at or below the limit, only when that entry and the stop
  time are at least an hour old. A stopped task's `T-n` stays while a run of the task is running, a process of the
  task is still there or its check fails, `keep_panes = true`, its `T-n.review` is still there, or the folder cannot be
  read; neither rule touches a task that is not stopped. `keep_panes = true` still lets the size check measure and log
  its warning. The size check follows each list once the list work is done and one check can remove several folders,
  so folders can stay over the limit for a while; in a dry run it can name more folders because nothing else is
  removed and the total stays higher. A removal records one of `scratch: removed <id> (<size>), the task was stopped
  and its folders were unchanged for <n> days or more` or `scratch: removed <id> (<size>), the repository's temporary
  folders were over max_scratch_gb <n>` (the existing `scratch: removed <name> (<size>), left behind after the task was
  <status>` stays for `T-n.review` and done or closed folders); a dry-run watchdog removes nothing and records the same
  line with `would remove`. When the total stays over the limit and no folder can go, the warning is `temporary folders
  hold <size>, over max_scratch_gb <n>, and no stopped task's folder can be removed`, prefixed by `anjir2: watchdog:
  scratch sweep: `; the board ignores the event lines for the task's last line and for a stop's route. The corrected brief
  of a `brief gaps: the corrected brief at <path>` stop (`brief.md`, cause `brief`, which continue refuses;
  `--brief-fixed` still works from the ledger) and the draft of a stopped `anjir2 brief write` are in `T-n` and go
  with it; a brief round stopped by an outside cause writes its corrected brief files again on continue.
  `internal/scratch` makes entries writable first, deletes in Go, and refuses any path that is not strictly under the
  resolved temp dir with the task id as its base name. The empty parent `anjir2-<key>` stays on purpose: parallel
  tasks share it, and removing it would race. Tests that reach the scratch use their own TMPDIR (`testenv.TempDir`);
  `testenv.Env` passes the real GOCACHE and GOMODCACHE to test children.
- Leftover processes (`internal/reap`, called from `internal/flow/reap.go` and `cmd/anjir2/internal/app/reap.go`):
  when a task ends, anjir2 stops what it left running, such as a dev server. The task's paths are its scratch folder
  and its worktree. An orphan here is a process whose parent is pid 1 or the systemd of a user (`systemd --user`, a
  child of pid 1, which takes the orphans below it on Linux; `orphanParents`); on Windows an orphan is a process whose
  parent is gone: its PPID is 1 because the parent is not in the list (`internal/proc/parent.go:5-11`), and working
  folders stay unknown, so only the command line finds it (`internal/reap/reap.go:1-7`). A reap picks the process tree of the
  task's pane; every orphan whose command line names one of these paths; and every orphan that stands in one of these
  folders, or below it, when a process under it names such a path in its command line. The processes below a picked one
  go with it. An orphan that stands in such a folder but has no such path in its tree is only named (`left alone`),
  never stopped. anjir2 itself and the processes above it are never picked. Each process gets a request to
  end, and a kill when it is still there after 5 seconds; a pid that now belongs to another command is skipped. On
  Windows a process is ended at once, with no polite request (`internal/reap/signal_windows.go:11-13`).
- The order at the end of a task: the flow picks the processes before the worktree and the pane go, stops them after,
  looks again and records one watchdog line that starts with `reap: `. The line ends with what the second look found,
  for example `reap: checked, no process of this task is left`, `reap: still running after the stop: <pid> <command>`
  or `reap: not checked: <error>`. The result never changes how the task ends. This covers a stopped, landed, applied,
  ready, brief-only and spec task, and `anjir2 close` and `anjir2 brief write` record the same line; close stops the
  processes before it removes the scratch folder. With `keep_panes = true` a task that stops or becomes ready keeps
  its pane and is not reaped then. `anjir2 clean` and `anjir2 gc --closed` also stop leftovers and look again, but
  they end no task, so they print the line and record nothing.
- Disk guard (D-17): `min_free_disk_gb` in `.anjir2/project.toml` (default 5 GiB; 0 turns it off; 0 to 1000;
  `internal/config`). `anjir2 run` refuses to start when the worktrees dir or TMPDIR is below the floor, and names both
  paths with their free space (`checkFreeDisk`, `cmd/anjir2/internal/app/disk_guard.go`); a path that cannot be read
  never refuses. The watchdog watches the same two paths (`cmd/anjir2/internal/app/internal/loop/watch_disk.go`). An
  episode starts only when a path first drops below the floor. Once it has started, a path counts as still low until its
  free space reaches the floor plus `diskRecoverMargin` (1 GiB), so the episode ends only when every path is readable
  and at or above that (F5, T-182); an unreadable path leaves the episode as it is. Because of the margin, an escalate
  can show a path with e.g. 5.4 GiB free against a floor of 5 GiB. `anjir2 resume` now runs the same `checkFreeDisk`
  first (`cmd/anjir2/internal/app/resume.go`). Per episode the manager gets ONE notice, and ONE escalate once the
  episode has lasted the stall bound: an escalate row on each running task, and one line to the manager that asks for
  the user. `ONE notice` and `ONE escalate` stand per episode here, not per repository. The marks live in ledger
  settings (`disk.low-since`, `disk.low-noticed`, `disk.low-escalate-rows`, `disk.low-escalate-notice`), so a restarted
  watchdog neither repeats the notice nor escalates twice. Every low-disk line names the time the space was measured
  (`, measured <RFC3339>`), and `DiskMeasured` reads it back (`watch_disk.go:44-46,236,242-256`). A queued low-disk
  notice or needs-you line for the manager pane is dropped when its episode is over, or when it was measured before the
  current episode began; a broken read fails open, so the line is delivered
  (`cmd/anjir2/internal/app/stale_notice.go:101-128`; the drain rule at
  `cmd/anjir2/internal/app/watchdog.go:169-175`). The watchdogs of all repositories of one user share one record per
  volume, a small JSON file under `~/.anjir2/disk-low/`
  (`cmd/anjir2/internal/app/internal/diskclaim/diskclaim.go:1-5,230-232`; the directory at `watchdog.go:212`). The first
  watchdog sends the notice, and one sends the later escalate line; the managers of the other repositories get no line
  of their own, and their marks `disk.low-noticed` and `disk.low-escalate-notice` then hold
  `by <path of the repository that sent it>` instead of `yes` (`diskLine` at
  `cmd/anjir2/internal/app/internal/loop/watch_disk_claim.go:36-70`, `by ` at :60, `yes` at :41 and :58;
  `watch_disk.go:130-137,170-177`). The escalate rows on running tasks are still written in each repository
  (`watch_disk.go:152-161`). A record counts for 10 minutes after a watchdog last saw the volume low, and the tick moves
  the seen time of a live record forward while the volume is low (`liveWindow` at `diskclaim.go:30,255-258`; `Seen` at
  :166-207, the tick call at `watch_disk.go:109-113`). When the record cannot be used (no home directory, a file error,
  a system without file locks), each repository sends its own line as before (`watchdog.go:210-213`; the error cases at
  `watch_disk_claim.go:37-42,63-68`; `diskclaim.go:117-123` with
  `cmd/anjir2/internal/app/internal/diskclaim/lock_other.go:10-15`; Windows has its own `lock_windows.go`).
- Worker timeout: `worker_timeout_minutes` in `.anjir2/project.toml` (default 30; 1 to 240; `internal/config`), handed
  to the flow as `Deps.WorkerTimeout` by `flowDeps` (`cmd/anjir2/internal/app/run.go`) for run, continue and resume, so
  the value is read when one of them starts. It bounds every report wait (`waitReport`, `internal/flow/guard.go`), the
  test command of the land merge (`internal/flow/land_merge.go`; the land lock expires 5 minutes after that bound), the
  test run of `anjir2 brief check`'s apply step (`cmd/anjir2/internal/app/brief_apply.go`) and each command on a test
  machine (`internal/flow/testhost.go`, as the `remotetest.Input.TimeLimit`). An expired report wait
  stops the task with cause outside (`reportCause`, `internal/flow/cause.go`) and keeps the worktree, so
  `anjir2 continue` picks it up (not for a spec-tier task). No per-user default exists.
  Time a pane is blocked does not count toward a report wait (`timedOut`, `internal/flow/guard_timeout.go`). The pane
  is read about every 30 seconds (every tenth of `stall_after_minutes` when that is shorter) and once more when the
  deadline has passed. The state found at a read counts for the whole time since the read before it, so the blocked
  time is an approximation; a state that cannot be read counts as working time. There is no upper limit: answer the
  dialog, or run `anjir2 stop T-n "<reason>"` and then `anjir2 close T-n "<reason>"`. The watchdog still handles the
  pane by row b; the land merge test and the `anjir2 brief check` apply test above keep their plain bound.
- Blocked Pi panes: herdr reads no screen of a Pi pane. The receiver file that `anjir2 install pi` offers
  (`assets/pi/anjir2-delivery.ts`) turns Pi's `ui_prompt_start` and `ui_prompt_end` events into herdr's
  `herdr:blocked` event, which herdr's own Pi integration reports. The blocked-pane rules of the stall guard and the
  worker timeout therefore cover a Pi seat only with both in place. They cover dialogs of Pi and its extensions, not a
  question a shell command prints inside a tool call. An older installed file must be replaced (install asks) and the
  Pi session restarted.
- Known limits (2026-11-13):
  - the nudge count (`ManagerNudges`) is still counted from `ManagerIdleSince`, not from the new anchor: a dead flow
    whose manager was nudged earlier in the same idle episode escalates at twice the stall bound from `LastRunLive`,
    with no fresh nudge;
  - the 30 minute job bounds look at CPU time only: a job that waits on the network makes no progress, so it gets the
    notice and, if it stays quiet, the escalate, although the notice only asks;
  - the permission markers are Claude Code text: prompts of pi, opencode or codex take the old path, a dialog question
    to the decide chain;
  - a fresh session started by hand does not see the flow prompts; the code-writer and code-reviewer skills
    (`assets/skills`) carry the scratch rule, while the spec-writer and plan-writer have no skill;
  - `anjir2 close T-n "<reason>"` is the only command that sets `closed` (open or stopped tasks only). A task landed
    by hand is closed that way; the ledger keeps the reason text only, cut to 200 runes, and no commit link. (Later:
    a passing brief-only run closes its own task, and a landing closes the stopped tasks it supersedes, see §4.)

### Later changes (2026-11-22)

- Odd output (D-563, D-565): the observer runs one detector (`cmd/anjir2/internal/app/internal/loop/odd.go`) on every
  run pane and on the manager and architect panes, from the tail it already reads while a pane works. `O1` degenerate
  output: the last 20 non-blank lines hold at most 2 distinct characters, or one line occurs 10 times among them. `O2`
  cycling screen: exactly two screens, alternating, in a 4-tick window (D-565: "O2: window 4 ticks (2 min), not 10,
  then the usual 3-tick confirm"). `O3` frozen behind a timer: one screen unchanged for 5 minutes, with spinner glyphs
  and digits masked (D-565: "O3: 5 min, not stall_after_minutes (10)"; `stall_after_minutes` itself is unchanged). A
  kind counts after 3 consecutive working ticks (ticks closer than 25 seconds are one tick), and then the memory of
  that pane resets; a tick that is not working or not readable resets it too. The memory lives in the process only.
- Run-pane mark and guard: each count writes the watchdog row `odd-output <pane> <O>: <what> [run:<id>]` (plus
  ` [dry-run]`), and nothing else (`cmd/anjir2/internal/app/internal/loop/watch_odd.go`). The flow guard
  (`internal/flow/guard_odd.go`) reads the newest mark of the pane while it waits for a report. The first mark of a
  wait is the baseline; a newer one interrupts the agent and asks it to continue, noted as `odd output (<O>):
  interrupted the agent and asked it to continue`; a second action in the same wait (another mark, or a stall) stops
  the task with cause outside, an odd one as `stalled: odd output (<O>) after the interrupt`, worktree kept. A dry-run
  mark never acts. Known false positive: a hidden Claude Code think over five minutes reads as `O3` and costs one
  interrupt.
- Seat-pane notice (`cmd/anjir2/internal/app/internal/loop/watch_odd_seat.go`,
  `cmd/anjir2/internal/app/internal/loop/internal/seat/odd_act.go`): each sighting runs `notify_cmd` once with
  `anjir2: odd output in the <seat> pane (<O>: <what>)` (also in `ANJIR2_NOTIFY_MESSAGE`, the seat in
  `ANJIR2_NOTIFY_SEAT`), then writes one taskless row `odd-output <pane> <O>: <what> in the <seat> pane; <outcome>`.
  Escape is sent for `O1` and `O2` only, outside dry-run, while the seat is not held for a refresh, and when the input
  line read right before is empty or dim (U-3). Outcomes: `frozen screen: notice only` (`O3`, D-623), `dry-run: not
  interrupted`, `seat held for a refresh: not interrupted`, `input line unreadable: not interrupted`, `input line not
  empty: not interrupted`, `interrupted`, `interrupt failed: <err>`, and the wiring cases `no pane client: not
  interrupted` and `refresh state unreadable: not interrupted`. No continue prompt is typed (D-622) and a seat is never
  stopped.
- Apply trigger (D-564 A2; `cmd/anjir2/internal/app/internal/loop/watch_apply.go`,
  `cmd/anjir2/internal/app/watchdog_apply.go`): only when `[land] mode = "apply"`, read once at watchdog start. It is
  wired only when `[land] apply_trigger` is also true, the default when the key is absent (`internal/config/land.go`,
  `checkLand`); `apply_trigger` is read once at start too, and `false` leaves the trigger unwired
  (`cmd/anjir2/internal/app/watchdog.go`, `watchdogLoop`), so only a manual `anjir2 continue <id>` applies a ready
  task. Each tick takes the ready task whose newest `ready: verified <sha>, waits for a clean checkout` line has the
  lowest event id. The candidate rule reads only the newest merge line that starts `ready: ` (`newestReadyLine`) and
  accepts it only when it starts `ready: verified `, so a newer held line (`ready: held `) excludes the task. A held
  apply lock or a main checkout that `gitx.Clean` finds dirty (untracked files count) writes nothing and is
  tried next tick. The trigger starts the detached `anjir2 continue <id>` in the main checkout, with the ledger's
  `manager.pane` as `HERDR_PANE_ID` when set and its output appended to `~/.anjir2/logs/apply-<hash>/<id>.log`; the
  continue keeps its own lock and clean checks. A start that got no new event is not repeated for 5 minutes. Dry run
  writes `would apply <id> [dry-run]` once per ready line and starts nothing. The continue's result line passes the
  pane owner check (`internal/herdr/owner.go`): a manager pane whose cwd is in another main worktree gets nothing,
  unless that repository shares it as a seat pane (shared seat panes, above), and the refusal line
  `anjir2: pane owner: pane <pane> is in <dir>, not in repo <repo>; nothing is typed into it` lands in the apply log.
  That warning gets the serves hint before `; nothing is typed into it` only when the hint's read of the other
  repository succeeds and finds this repository missing from its `serves`.
  While the trigger is wired (`apply_trigger` true or absent, and mode apply), a waiting ready task keeps the watchdog
  from its idle exit (`cmd/anjir2/internal/app/internal/loop/watch_loop.go`, `checkIdle`). Idle blocking and
  eligibility differ: `Tick` answers waiting for every task with status `ready`, held ones included, even when no
  candidate passes the newest-line rule (`watch_apply.go:109-151`, pinned by
  `TestWatchdogApplyTriggerHeldNotCandidate`), so a held task keeps a wired trigger's watchdog alive without ever
  being applied. With the trigger off (`apply_trigger = false`, or squash mode) no ready task keeps the loop alive:
  `OpenTasks` counts only open, working and review tasks, so the watchdog may exit on `--idle-exit` while a ready or
  held task waits for a manual continue.
- Ready nudges (`cmd/anjir2/internal/app/internal/watchdog/allidle.go`): with a ready task, the all-idle nudge reads
  `nobody is working and no ticket is running; ready to apply on a clean main checkout: <ids>; ...` and row (f) reads
  `no ticket is running; ready to apply on a clean main checkout: <ids>; ...` or `<n> other ticket(s) open; ready to
  apply on a clean main checkout: <ids>; ...`. Without a ready task the ready part of both texts is unchanged. For a
  blocked goal, the all-idle nudge and the finished line append `; goal G-1: <target> is blocked: ask the user one
  question about it with anjir2 decision add --open` while no task is open, with the target cut to 120 runes
  (`cmd/anjir2/internal/app/internal/watchdog/allidle.go:103,108-115,142`;
  `cmd/anjir2/internal/app/internal/loop/watch_goal.go:11,45-53`). A held ready task
  (`FinishedTasks.Held`, newest merge line starting `ready: held `) adds `held, waiting for continue: <ids>; ` after
  the apply sentence, in both nudges and in either land mode.

### Later changes (2027-01-01)

- Subscription notice (`cmd/anjir2/internal/app/watchdog_subscriptions.go`, `internal/quota/notice.go`,
  `notice_judge.go`): a running watchdog reads the user's accounts at watchdog start and then hourly; a start within
  10 minutes of the last stored read waits for the hour. It sends the manager one message per read that has something
  to report, for information only; no lane is ever changed. The ledger setting `subscription.state` holds the last
  read time (`read_at`) and, per account, the stored state `ended` or `active` and a pending state. An account already
  stored reports `subscription ended:` or `subscription active again:` only after two equal readings; on the first
  reading, an ended account that a seat uses is reported at once, and an active account that no seat uses once unless
  its use is in doubt. The lines name the seats, or end `; no seat uses it` when none does; a new unused account
  reports `account not used: <name>: <advice>`. An unreadable read reports and stores nothing for that account. The
  notice runs only while a watchdog runs and needs a manager pane; `--once` reads nothing; dry-run records a marked
  event row and sends nothing. It is off with a top-level `cmd` or a `~/.anjir2/quota.toml` that does not load; an
  edit to that file counts from the next watchdog start.

## 8. Quota (U8)

For ordinary CLI launches, the project's `quota_cmd` wins; otherwise the per-user built-in reader is used. Internally,
`Opts.Quota` injection takes precedence over both. The built-in reader loads `~/.anjir2/quota.toml` lazily; its
optional top-level `cmd` overrides every lane read. Either command can be anjir v1's `capacity.sh`. A missing user file
is normal. Malformed TOML warns at launch and makes lane reads unreadable; unknown keys warn, and a wrong
`[[inactive]]` entry gives one warning and is left out. An unreadable read ordinarily warns and keeps the lane,
unless an `[[inactive]]` entry without `plan` names its provider (and harness, if set): then it counts as ended and
the lane is skipped as `subscription not active`.

The model prefix before `/` selects the provider. Without a prefix, `claude` implies `anthropic` and `codex` implies
`openai`; other harnesses have no implied provider. A provider/harness pair without a built-in source needs a
`[credential.<provider>.<harness>]` table. Remaining percent is the ceiling of 100 minus the highest used percentage
across windows. Unknown or expired windows are rejected; stale rollout readings are accepted.

A provider that has no `[provider.<name>]` table in the user file and no built-in table has no reader, unless a
non-blank top-level `cmd` in `~/.anjir2/quota.toml` reads every provider (`Settings.HasReader`). When the quota settings
load, the board's `providers` box shows `no quota table` instead of `usage not read` for a lane with no usage lines
whose models all name such a provider (`markNoTable` in `internal/board/providers.go`, `laneState` in
`cmd/anjir2/internal/view/internal/draw/render_providers_box.go`). Inside a repository, `anjir2 quota` and
`anjir2 quota --machine` warn once per such provider named by the project's roster or a seat's `lanes`, `failover`
or `models`; `--seats` does not print this warning:
`warning: no quota table for provider <name>: looked for [provider.<name>] in <path> and the built-in tables`, when
`~/.anjir2/quota.toml` decodes or is absent and the project settings can be read
(`cmd/anjir2/internal/app/quota_read.go`, `cmd/anjir2/quota_cmd.go`). A valid `[provider.<name>]` table of the HTTP or
command form adds the reader; an empty or invalid table does not, since a table with an error is left out with a
warning, and an HTTP provider also needs a credential. See the "Quota providers" section of `docs/usage.md`.

A lane at 0 percent is not started, even with consent. Below `models.<model>.quota_ask` (default 10 percent), the
picker tries other candidates in order: the roster for the writer and reviewer roles, the seat's own `lanes` for every
other seat and for the spec lane, even when the spec seat fills one of those roles (notice `falling back in seat
order`). With a `models` list on the writer or reviewer seat, only the roster lanes that list allows are candidates, and
a lane named by a flag or a setting that the list refuses is refused before any quota fallback
(`seat <seat> takes only the models <models>; the lane gives <lane>`). If none qualifies, it asks when quota remains and
refuses when all are empty. Skipped roster lanes print `skipped lane: ...`; an explicitly named lane can also be
replaced, with a fallback notice. `--quota-ok D-n` requires an explicitly recorded user yes, with `--quota-yes` for the
decision answer when needed; identity and consumption checks still apply. Consent neither refreshes logins nor permits
zero quota or reuse of consumed consent. The retired `quota_threshold` key is refused. A lane whose own login is refused
is not taken. At launch a reviewer alternative whose login is refused or that is under its ask line is dropped with
`quota: dropped reviewer alternative <lane>: not logged in (HTTP <status>)` or
`quota: dropped reviewer alternative <lane>: <n> percent, under its ask line <m>`; one at 0 percent is kept with
`quota: reviewer alternative <lane> has 0 percent left now; kept, and a review round that reaches it reads its quota
again`. The brief round drops only refused logins from its alternatives.

Before every reviewer round of a running task (the brief round, the review, each split review and the verification),
the flow checks that round's reviewer lane against the same ask line, using a quota read (for Claude, a reused
shared answer may count) and the reviewer seat's home. At or above the line, unreadable (with one warning per lane) or unchecked, the round starts. Below the
line without the user's yes, or with a refused login, no reviewer pane starts: the task stops, the stop reason starts
`no reviewer lane started: quota: `, and a lane under its ask line records one open question beginning
`quota: continue T-<n>: the <stage> round:`. A later check reuses that open question. After the user's own yes,
`anjir2 continue T-<n> --quota-ok D-<n>` resumes the round. A run started with `--quota-ok` has an ask line of 0 for
its rounds, so only 0 percent stops them.

At 0 percent left a review, brief or verification round with another lane moves to the next lane without opening a pane
(`lane <kind> <from> -> <to>: 0 percent left`); with no other lane it stops, naming `continue after its reset` and
asking nothing. At a provider block the round ends the reviewer's run, closes its pane unless `keep_panes = true`, and
moves (`lane <kind> <from> -> <to>: provider blocked (<label>)`); a reviewer idle twice also moves
(`: reviewer idle twice (stall after <duration>)`). Each lane runs at most once per round, and a review's next lane must
fit the changed-line cap and `not_during`. The check of a fix stays on the model that reviewed: another lane with that
model may run it (an earlier usable lane first, then the reviewer's lane, then later ones), never another model; with
one lane of that model, 0 percent or a block stops it, and a stored block is not read.

A stored provider block skips a lane in a reviewer round for 6 hours after a provider blocked a run of that lane in any
task and seat (`lane <kind> <lane> skipped: provider blocked at <time> (<label>)`). A later done run of the lane ends
the block, and so does a quota read above 0 percent (for Claude, a reused shared answer can count)
(`lane <kind> <lane> block of <time> cleared: quota reads <n> percent left`). A lane named with its decision starts
inside its block. Before a code review round, a lane the launch passed over for quota that is usable again (at or above
its ask line, no block, no `not_during` window) becomes the reviewer again
(`lane review <from> -> <to>: quota is back (<n> percent left)`), unless `--reviewer-over-cap` or a lane named with its
decision is in force; the brief round does not do this. The quota reads that clear a block or bring a lane back use the
reviewer seat's home. When no lane is left, the stop names each lane's reason and ends `; worktree kept`; a continue
whose round started no lane and started no agent run does not count toward the three continues. A continue at 0 percent
goes on when its review or brief round has another lane, or its verification another lane of the model; a refused login
refuses it. The `lane` events are shown on the board's `lane` row and are not printed by `anjir2 show`.

### Sources and overrides

The built-in sources are pi's `~/.pi/agent/models.json` keys `providers.kenari.apiKey` and
`providers.zai.apiKey`, Codex's `~/.codex/auth.json` fields `tokens.access_token` and `tokens.account_id`,
pi's `~/.pi/agent/auth.json` OpenAI OAuth login, and the default `~/.claude` profile. Pi keys may be literals,
whole `$NAME` or `${NAME}` environment references, or escaped literals beginning `$$` or `$!`; a leading `!` command
is refused. Pi's `auth.json` is not read for Kenari or z.ai. The readers call
`https://kenari.id/v1/account/quota`, `https://api.z.ai/api/monitor/usage/quota/limit`,
`https://chatgpt.com/backend-api/wham/usage`, and the undocumented Claude usage endpoint
`https://api.anthropic.com/api/oauth/usage` (5h and 1wk windows when supplied).

For OpenAI on pi, the Codex login is tried first under the assumption of one ChatGPT account. Only a missing Codex
login file falls through to pi's own OAuth source; other Codex errors do not. A `credential.openai.pi` table replaces
this choice whole. Borrowed reads name `read with the codex login` in warnings or errors and use `pi:codex-login` as
the machine account. A failed usage GET with Codex credentials, including borrowed credentials, may use the newest
Codex rollout as a stale reading. It counts for launch with a warning naming its time; a stale machine row exits 3.
Use an override when the accounts differ; equality is not verified.

A per-user credential table replaces the built-in source for its pair whole. Exactly one source kind is allowed:
`file` with a dotted JSON `token` path and optional `expires` path, `key_file`, `env`, or Anthropic-only
`config_dirs`. Leading `~/` expands to the user's home. Anthropic and OpenAI refuse `key_file` and `env` because API
keys have no plan quota.

With `file` and `token` only, a table may also name `account_id`, the dotted JSON path of the ChatGPT account id,
which the usage request sends in the `ChatGPT-Account-Id` header. The optional `type` key names the dotted JSON
path of the credential type: a value of `oauth` is accepted, `api_key` is refused as an API key, and any other value
is refused. Omitting either key leaves it unset; a missing JSON path also leaves its value unset. For example:

```toml
[credential.anthropic.claude]
config_dirs = ["~/selected-claude-home", "~/.claude"]

[credential.kenari.opencode]
env = "KENARI_API_KEY"
```

For a second ChatGPT account, read the Codex login from its own `CODEX_HOME`:

```toml
[credential.openai.pi]
file = "~/.codex-b/auth.json"
token = "tokens.access_token"
account_id = "tokens.account_id"
```

### Claude login, home and profile gate

The profile directory must exist before Keychain access. The login reader tries the Keychain item, then
`<profile>/.credentials.json`, reading `claudeAiOauth.accessToken`. The default item is `Claude Code-credentials`;
for another absolute profile path the suffixed Keychain item adds a hyphen and the first eight SHA-256 hex digits of
the path. An expired Keychain token does not fall through. On macOS `/usr/bin/security` has a 5-second timeout; an
access dialog may appear, after which a timeout falls through to the file. Off macOS only the file supplies a token,
but the existing no-login warning still reads `no Claude login in the Keychain item <item> or <profile>/.credentials.json`.

A writer seat's `claude-home`, falling back to the code-writer seat setting, sets `CLAUDE_CONFIG_DIR` for a Claude
writer and binds its quota read to that home. The reader matches a configured profile or constructs a credential for
the home, including a login held only in its suffixed Keychain item. A reviewer seat can set its own Claude profile
with `seat.<seat>.claude-home`, with no fallback to the writer's home; when unset, the pane keeps its own environment.
Quota reads for the brief round, review, each split review, verification and their roster alternatives use the
reviewer seat's home. The quota reads that clear a stored provider block or bring a passed-over lane back use the
reviewer seat's home too. For a stored task, this is its recorded reviewer seat, or the reviewer of its writer seat if
none is recorded. A `continue` quota check uses the stored writer's home for a writer stage and the reviewer seat's
home for a reviewer stage; spec reads and plain `anjir2 quota` or `anjir2 quota --machine` bind no seat home.
`anjir2 quota --seats` reads a writer or reviewer seat's lanes with that seat's Claude home (for `brief-reviewer`, the
home of the writer's reviewer); the spec, brief-writer and hand seats bind none, and a project `quota_cmd` takes no
home. The `config_dirs` example puts the selected
home first for unbound reads and lists it in quota output while retaining the default profile. This is not the repository's
`claude.home` install setting, and inherited `CLAUDE_CONFIG_DIR` is not itself a quota credential source.

The default Anthropic fetcher obtains the token, then checks the profile before the usage GET. Only credentials with
`ConfigDir` are checked; token-only credentials and an empty gate path bypass it. The undocumented
`https://api.anthropic.com/api/oauth/profile` endpoint receives the Bearer token. A definite inactive subscription
with neither Max nor Pro is unusable; missing or wrongly typed required fields yield no verdict.

The separate `~/.anjir2/lane-liveness.json` cache keys verdicts by `claude:` and the cleaned config directory. A
usable verdict is cached for 6 hours and a not-usable verdict for 5 minutes; an entry exactly that old is stale. On
refresh failure or no verdict, an existing valid entry is reused at any age, including an unusable one; without an
entry usage proceeds. Cache-write failure is ignored. A not-usable verdict gives lane `Read` and `ReadHome` a readable
0-percent result with the words `subscription not active`; plain output and the board show it that way, machine
output omits a not-usable Claude harness login (a named account keeps its failed row) and the dashboard hides the
account. The one warning is `warning: quota: <login>:
subscription not active; read as 0 percent left`, once per text per process. A
canceled account whose login has expired is listed the same way once a stored not-usable answer exists, while a lane
read still reports the expired login. Login and profile/usage readers never refresh or write the login; the liveness
cache stores a separate verdict, reason and time.

The built-in Claude usage answer is shared between processes through `~/.anjir2/claude-usage.json`. The file holds,
per Claude config dir, window names, percents, reset times, the read time and the time of the last HTTP 429; it holds no
token and no account name, has mode 0600 and is safe to delete. An answer under 2 minutes old is used with no usage
request. An answer under 10 minutes old is used after HTTP 429, a network error, a timeout or a response cut off before
its end (`io.ErrUnexpectedEOF`); any other failure is shown and never replaced. For 1 minute after a stored 429, later
reads of that config dir send no usage request: they use an answer under 10 minutes old or report HTTP 429. An answer
whose reset time has passed is not used. Every command and screen reading the built-in Claude quota of a config dir
shares the answer; a token credential, a `[provider.anthropic]` table that differs from the built-in one and a `cmd`
provider do not, and login and profile checks still run first. The read time shown with an account (`read_at` in
machine output, `updated` in a dashboard block header) is the time of the real read. After a new login in the same
config dir, the old account's numbers show for up to 2 minutes, and up to 10 minutes while new reads fail in the four
ways above. A reused answer can clear a stored provider block. `r` in the dashboard can show an answer up to 2 minutes
old.

### Quota command and code map

`anjir2 quota` and `anjir2 quota --machine` need no repository; `anjir2 quota --seats` needs a repository and cannot be
used with `--machine`. Plain and `--machine` use built-ins and per-user credential tables, not the project `quota_cmd`
or per-user `cmd`; `--seats` reads its lane states as a launch does (the project `quota_cmd` wins, else the built-in
reader, where a top-level `cmd` applies) and its `unused:` lines come from the built-in account reads. Malformed user
TOML is a command error for plain and `--machine` only; `--seats` warns, ends with `unused accounts: not checked,
~/.anjir2/quota.toml does not load` and exits 0, and without a project `quota_cmd` its lanes read `unreadable
(error), launches with a warning`. Rows are ordered `claude`, `chatgpt`, `kenari`, `zai`: one per window per
credential or one failed row, and machine output omits a not-usable Claude login (plain output and the board show it
as `subscription not active`; the dashboard hides it). Plain mode prints usage, reset and state, an unreadable reason,
or `<lane> <account>: subscription not active` with exit 0. Machine mode prints `capacity.sh`-compatible `key=value`
lines, including Kenari `remaining_rp` or z.ai `used` and `limit`, quoting reasons as needed; a declared ended row or
one from `error=not-subscribed` has `state=unknown reason=not-subscribed` and exits 3. It exits 3 when any emitted row
is not `ok`; plain mode does not apply that rule. Plain output shows the provider's short code beside `parse` as
`unreadable (parse, code <c>)` when the top-level `code` of the answer is a number or a string of 1 to 32 ASCII
letters, digits, `_`, `-` or `.`; the board shows it too, and machine output does not print it. Reasons include
`no-key`, `login-expired`, `not-subscribed`, `api-key`, `no-reader`, `HTTP <code>`, `config`, `timeout`, `network`,
`parse` and `error`.

`~/.anjir2/quota.toml` takes `[[inactive]]` entries with `provider` (required), `harness` and `plan`, all non-empty
strings; `provider` is the provider name, not a harness. With `plan` an entry ends the lane while a read succeeds and
reports that plan, written as anjir2 shows it (`Free`, `Max 5x`), case ignored; a failed read does not match, and a
command provider reports no plan, so such an entry never matches it. Without `plan` it ends the lane while the quota
cannot be read, for any reason, a network error included. An entry stops applying by itself when another plan is
reported or the quota reads again, and stays in the file. `harness` limits it to that harness's lanes; in quota output
it also reaches a row of the same login, such as a named account. No entry applies under a top-level `cmd`, and a
project `quota_cmd` replaces the built-in reader for launches. A matching lane reads as 0 percent left with
`subscription not active`; a list pick prints `skipped lane: <harness>/<model>: subscription not active`, and stderr
prints `warning: quota: <login>: subscription not active; read as 0 percent left`, once per text per process. The
fallback, review-round and continue lines keep their `0 percent left` wording.

Code map: `internal/quota/settings.go`, `credential.go`, `sources.go` and `provider.go` load and select sources;
`rules.go` and `percent.go` judge lanes; `builtin.go`, `machine.go`, `home.go`, `fetchers.go`, `usage_shared.go`,
`liveness.go`, `inactive.go`, `ended.go` and `unused.go` read and gate them; `notice.go` and `notice_judge.go` read
accounts for the subscription notice. `internal/quota/internal/claude` and `openai` hold the provider readers,
`engine` the generic HTTP engine, `provtable` the provider tables, `usagecache` the Claude usage cache, `httpget` the
HTTP helper and `liveness` the verdict cache.
`cmd/anjir2/internal/app/lanes.go`, `lanes_quota.go`, `quota_read.go`, `stage_quota.go`, `reviewer_home.go`,
`seat_view.go`, `seat_unused.go` and `watchdog_subscriptions.go` wire launch, reviewer-round, continue, command reads,
`--seats`, the unused list and the subscription notice; `cmd/anjir2/quota_cmd.go` wires the CLI.

### Dashboard: standalone TUI on the single engine (draft 2026-11-26)

Status: approved (D-1880 the draft, D-1900 the mockup); the amendments below win where they differ. The
user decisions below are the user's own words from the 2026-11-26 session;
the manager records them as decisions before the build starts. Board integration (a quota strip inside the
board pane, a pane below the board) is out of scope here: it goes through the anjir2 manager as a separate
ticket after the standalone dashboard lands. Mockup: `docs/mockups/quota-dashboard.html` (standalone only).

Goal: `aiquota` (anjir v1's `scripts/quota` TUI) and `anjir2 quota` read through one engine,
`internal/quota`, so only one reader is maintained. The v1 Python engine
(`scripts/quota_lib.py`, `scripts/capacity.sh`, `tests/test_quota*.py`, `tests/test_capacity.py`) retires;
anjir v1's preflight switches `CAPACITY_SCRIPT` to `anjir2 quota --machine`, whose lines are byte-compatible,
and `~/.local/bin/aiquota` becomes `exec anjir2 dashboard "$@"`.

User decisions (2026-11-26):

1. One engine: `internal/quota` (Go) is the only quota reader. The dashboard is a thin client: render +
   keyboard only.
2. Multi-account per provider, generic: `config_dirs` opens from Anthropic-only to per-(provider,harness);
   defaults are `~/.claude` (account `a`), `~/.claude-b` (account `b`), and the pi / pi-b profiles.
   Machine rows keep `account=a|b|<name>` so old preflight parsing still works.
3. No Atria lane in the engine. No SSH, no subprocess reader in Go.
4. No paid paths. The engine reads free endpoints plus the Codex rollout fallback only. The dashboard never
   spends a token: an API outage renders `waiting…`/`stale`, never a harness probe or a Responses probe.
   (This drops v1's `tiered_fetch`, `SEEN`/`RATE_AT`/`PROBE_AT`, and the `c`/`x` forced-check keys.)
5. The command is `anjir2 dashboard`. Flags: `--compact` forces the under-80 rendering on a wide screen;
   `--full` forces bar 30 (rows may clip right, never wrap).
6. Every mode shows every window: 5h plus 1wk (1mo for kenari). There is no hide-windows toggle.
7. Responsive rendering is continuous, inherited 1:1 from v1's `render()` (`bar_width_global` +
   `fit_extra`), not stepped modes: `bar = min(30, term_w - label_max - 32)` with floor 8 (v1: 10,
   two columns of air before the narrow corrections bite). Bars stay aligned, extras clip with `…`.
   Narrow corrections only: under 80 columns percent prints whole, `updated HH:MM:SS` prints `HH:MM`,
   the status word drops (colour only), account labels keep their names (D-2017; at first `kenari-pi-b`
   shortened to `knr-pi-b`); under 60
   columns the bar drops and each account renders one line (`5h 34% · 1wk 61%`), resets hidden, `~` marks stale.

Since the approved mockup (D-1979, `docs/mockups/quota-dashboard.html`) the frame from 60 columns is a block per
account: a header (display name, account, ` - ` plan, `updated` time, status) and one row per window (bar, percent,
countdown to the reset, then rupiah, counts or the source). The narrow corrections show the status as a coloured `●`
and keep every name whole (Kenari stays `Kenari`, D-2017); under 60 columns the line form drops the headers. Code:
`cmd/anjir2/internal/dashboard/internal/layout/layout.go`.

Engine deltas (small, no architecture change): `QuotaMachine(sections)` with v1's `CAPACITY_SECTIONS`
name validation (unknown name errors as v1's exit 2); generic multi-account credentials with the `a`/`b`
defaults above. Fallback chain, reason vocabulary, liveness gate, `MachineState` precedence and the 0/3 exit
rule are unchanged.

Acceptance: `anjir2 quota --machine` diffs empty against `capacity.sh --machine` on shared fixtures;
`anjir2 dashboard` runs side by side with `aiquota` for one week with no token spend attributable to it;
board integration is a separate manager ticket.

Amendments (user decisions after the draft, in English; the user's words in quotes):

- D-1879 ("pertahankan"): decision 3 reads "No Atria lane and no SSH. The dashboard never runs a harness or a paid
  probe. A user's command reader (D-1341) stays allowed."
- D-1880 ("1 setuju. mock up dulu"): the draft is approved with decision 3 as D-1879 words it; the multi-account part
  of decision 2 was already built and is no new work.
- D-1895 ("1"): decision 7's bar rule. Text stays whole; the bar takes the columns left after every other field of
  the widest row, floor 8; text clips with `…` only when the bar is at its floor.
- D-1897 ("1"): the bar keeps its cap of 30 cells. With D-1895: `bar = max(8, min(30, term_w - other_max))`.
- D-1900 ("1 setuju"): the mockup `docs/mockups/quota-dashboard.html` is approved.
- D-1904 ("P1 1, P2 1, P3 2"): `q` and Ctrl-C quit; `r` reads at once, at most once a minute; the dashboard reads
  every 5 minutes; kenari's "monthly allowance" leaves its bar row for the legend line
  `1mo: kenari monthly allowance` (placement D-1905).
- D-1914 ("1"): `--full` wins under 60 columns too: bars of 30 cells, long rows cut at the right edge.

Code map: `cmd/anjir2/dashboard_cmd.go` wires the CLI (`--compact` and `--full` together are a usage error);
`cmd/anjir2/internal/dashboard` runs the live loop and reads the machine lanes itself with `quota.Builtin.Machine`,
the same built-in read as `anjir2 quota --machine` with `CAPACITY_SECTIONS` unset, and shows active accounts only:
every account whose lines hold an ended one is hidden;
`cmd/anjir2/internal/dashboard/internal/layout` draws one frame; `internal/quota/sections.go` parses
`CAPACITY_SECTIONS` for `anjir2 quota`. Not built: the board strip (a later ticket) and a restart of the dashboard on
a new binary.

## 9. Any project from day 0 (U9)

`.anjir2/project.toml` with one required key, `test_cmd`; optional `worktrees_dir` (default
`~/.anjir/worktrees/<base>-<h>`, unique per repository and outside the repo), roster, thresholds. Day 0 acceptance:
`anjir2 init` in any git repo writes
`.anjir2/project.toml` (detecting `test_cmd` from the repo or asking once), and the benchmark repo (`tally`) plus a
fresh scratch repo run with no anjir-specific path. The real repo is chosen later by the user (U15), so nothing may
assume one.

`[env]` is an optional table of `NAME = "value"` pairs. Values are strings passed as written; nothing expands `$NAME`.
Every pane anjir2 opens for an agent gets the entries, hand runs included; the board pane and a pane the user opened
(such as the manager or architect pane) do not. The test command (`test_cmd`, a ticket's own test command and
`[required_tests]`), the test run of a brief's diff block, the gate command, the goal's evidence command and the test
machine get them too; anjir2's own git calls, quota reads and watchdog process do not. A table entry wins over the same
name inherited from the environment, anjir2's own values win over the table, and in a pane the shell's startup files run afterwards
and can replace a value they set themselves. Names match `[A-Za-z_][A-Za-z0-9_]*`; `TMPDIR`, `CLAUDE_CONFIG_DIR`,
`DISABLE_AUTO_UPDATE`, `HOME`, `PATH`, `PI_CODING_AGENT_DIR`, `CLAUDE_CODE_MESSAGING_SOCKET` and names starting
`HERDR_`, `ANJIR_` or `ANJIR2_` are refused, as are values with a line feed, carriage return or NUL byte. Pane entries
are on herdr's command line and a committed `project.toml` carries them, so the table is not for secrets.

**Test machines.** `tests.host` is a stored setting of one repository on one computer, not a key of `project.toml`: the
SSH names of the test machines in order, set with `anjir2 set tests.host a,b` and removed with `anjir2 unset tests.host`.
anjir2 reads it at the start of each gate round, each landing on the base branch and each apply, so a change reaches a
running task at its next such step; a `--to-branch` or `--onto-branch` landing does not read it. Each gate round's
test commands (`test_cmd`, the ticket's own extra test command and `[required_tests]`) run on the last commit of the
task's worktree, sent as a depth-1 clone, at the first machine that answers. anjir2 tries the next machine only when
ssh ends with status 255 and writes nothing to stdout. When no machine is left, or a machine fails for another reason
(the wait for its turn runs out, a missing program, a dirty worktree seen before any contact), the command runs on this
computer. A red result or a timeout (`worker_timeout_minutes`, per command) is a result and is not retried elsewhere. A
missing project tool is met by the test command on the machine, and its non-zero status is red with no fallback.
Everything else stays on this computer: what agents run themselves, `anjir2 brief check`, the gate command, the goal's
evidence command, and the tests of a landing on a moved base or an apply onto a moved head. `internal/remotetest` runs
one command on a commit on an SSH host and returns passed, command failed or machine failed; `internal/flow` calls it.
The project's `[env]` entries are exported before each command on the machine, and no other variable of this computer
is sent. Each round records at most one `gate-host` event saying where the commands ran (`tests ran on a`,
`tests ran on b (a: unreachable)`, `tests ran on this computer (...)`), distinct texts joined with `; ` and cut at 200
characters; `anjir2 show` prints it as `Gate: <text>` and `anjir2 serve` holds it among the task's last 200 events. With
`tests.host` set, an ordinary landing (a held one too), a merge landing and an apply run the tests once more on this
computer when the base or head has not moved, in a separate land worktree with the task's change on the base or head;
on a moved base or head the existing local test on the new commit is the only run, and a red last run stops the task.

## 10. GitHub (U11)

Correction: "without GitHub" in the landscape note overreached. The user said about 1% of work starts from a GitHub
issue. So: work starts from the user's request, never requires an issue; merge happens locally into the base branch;
GitHub stays optional for push and pull requests where a repo uses it (anjir's own PR flow per slice keeps working).

## 11. Shape and first milestone

Decision basis for U13, checked 2026-11-09:
- Stack on the machines: Mac mini has Bun 1.4.4, Node 22, Python 3.15, sqlite3; the VPS has Node 24, Python 3.12
  (with `sqlite3` 3.45), no Bun, no herdr. Python 3 with its built-in `sqlite3` needs no install anywhere; Bun does.
- rig was checked against U13 on 2026-11-09 (commit 9024859).
- Verdict: build new (U13). Copy from rig the ideas, not the code: harness table as data, prompt
  passed at launch, one worktree and branch per ticket, short report messages, squash landing on the base branch.
- Stack (user 09:07 WIB: anjir must be easy to distribute as a public product, not only on the user's machines;
  Python withdrawn because users would need a runtime). Proposal: Go. One static binary per OS and CPU from one
  machine (`GOOS`/`GOARCH`), SQLite without cgo (`modernc.org/sqlite`), shipped like herdr itself (Homebrew tap,
  `curl | sh` installer, GitHub release archives, later winget/scoop). Most deterministic herdr orchestrators found
  are Go (herdr-workflows, sean1588, argus, herdr-tasks). Cost: Go is not on the Mac mini yet (`brew install go`,
  developer side only, needs the user's OK). Alternative without an install today: TypeScript compiled with
  `bun build --compile` (Bun 1.4.4 is on the mini; single file, about 60-100 MB, younger runtime). Rust (cargo 1.99
  is on the mini, herdr's own language): best binaries, slowest to write and to review, harder for cheap models.

References given by the user (09:26 WIB), checked 2026-11-09:
- `google/styleguide` Go guide (`go/guide.md` 495 lines of core rules, `decisions.md` 4,059, `best-practices.md`
  4,164): proposed as anjir 2's coding standard. Mechanical parts by `gofmt` and `go vet` in CI; the reviewer's
  standards axis cites the guide's section, not taste.
- `google/adk-go` (Apache-2.0, 8,946 stars, v2.7.1 of 2026-11-04): a Go framework for agents that call model APIs in
  process (Gemini, Anthropic, OpenAI with `BaseURL` for compatible gateways such as kenari). Its `workflow` package
  is a graph engine with function nodes, join, retry, parallel workers with a concurrency cap, human-in-the-loop
  input, and persistence with resume markers (sessions through GORM on pure-Go SQLite). anjir 2 drives CLI agents in
  herdr panes, not in-process model calls, and `go.mod` pulls 106 modules (Google Cloud, OpenTelemetry, GORM). Use as
  a design reference for the flow engine (graph, retry, resume without repeating side effects, human input
  requests), not as a dependency; revisit if a later need is in-process model calls.

### Proposed file structure (Go)

This section held the proposal of 2026-11-09. The tree now shows the packages as they are on main on 2026-11-21,
plus `permcheck`, `langdecl`, `internal/permprompt`, `internal/reap` and `internal/remotetest`, and later
`internal/cmdline`, `internal/stopreq` and `cmd/herdrcheck`, each with its job and its level in `dependencyLevels`
(see the dependency rule below). A nested `internal/` package marked "from <parent>" has no key of its own and takes
its parent's level.

```
anjir/
  cmd/
    anjir2/                  the entry package: parses flags and calls app in-process (level 6)
      internal/
        api/                 `anjir2 serve`: the read-only localhost HTTP + JSON view of the ledger (level 6)
        app/                 the operation registry: one function per operation (task new/show/list, dispatch, report,
                             land, watchdog status, ...); the only layer the CLI and the API call (level 5)
          internal/
            architect/       watches the architect pane and sends the architect one summary per finished ticket
                             (level 3)
            handseat/        opens a seat by hand as a tracked hand run (level 5, from app)
            lanekeys/        the ledger settings keys of a seat's lane and the rules that read them (level 5, from app)
            loop/            the long-running watchdog loop: observer, executor, lock, heartbeat, checkpoints (level 4)
              internal/
                dialog/      reads the dialog of a blocked pane from its last lines (level 4, from loop)
                seat/        observes the manager and architect seats: their model and background jobs (level 2)
            permcheck/       checks a command against the `[permissions]` allow list of the project (level 2)
            proccheck/       the pid-safety checks of the watchdog stop and the task stop (level 5, from app)
            push/            `anjir2 push`: pushes the base branch to its remote (level 5, from app)
            refresher/       keeps the manager and architect sessions under their context limit (level 3)
            scopecheck/      the scope check of `anjir2 run` and `anjir2 brief check`: the --scope paths, and the
                             uses of the brief's names outside them (level 5, from app)
              internal/
                langdecl/    tells whether a non-Go file declares or uses a name (level 5, from scopecheck)
            seatblock/       builds the seat block text that the session start prints (level 5, from app)
            setup/           the seat report of `anjir2 init`, the seat proposals and the harness detection
                             (level 5, from app)
            tier/            tier rule: request facts -> one-shot | reviewed | spec, with one reason (level 2)
            watchdog/        the rules table: pure, no I/O, no clock, no goroutines (level 3)
        e2e/                 test only: the end-to-end test
        exewatch/            tells whether the running executable's file changed and replaces the process with it
                             (level 1)
        view/                the board's live loop and `board --once` (level 3)
          internal/
            draw/            the board's frames, detail and view state (level 3, from view)
            term/            terminal input and size: raw mode, the key parser, the terminal size; imports nothing of
                             ours (level 1)
    herdrcheck/              checks anjir2 against a real herdr on Windows: pane, start, agent, board and frame (level 6)
  internal/
    board/                   the board's model: snapshot from the ledger, stages, status, team, liveness (level 2)
    cmdline/                 splits a process command line and names a program the way each system reads them
                             (level 1)
    config/                  .anjir2/project.toml and ~/.config/anjir2/config.toml: load, defaults, validate, init
                             (level 1)
    ctxmeter/                a Claude session's context and last model, from its transcript (level 1)
    decide/                  Decider interface + adapters: rules and any OpenAI-compatible endpoint (level 2)
    deliver/                 sends one message to one seat the way that seat's harness takes it, with the inbox
                             fallback (level 2)
    depcheck/                test only: the dependency direction test, with the level map (dependencyLevels)
    disk/                    free space of a path, for the disk guard (level 1)
    flow/                    per-tier state machine: states, transitions, caps; calls the packages below it (level 3)
      internal/
        plan/                the ticket plan of the spec tier: parse and validate (level 1)
    gitx/                    worktree and branch create, squash land, cleanup, diffstat (level 1)
    harness/                 harness table as data (embedded harnesses.toml, user overrides) and argv building
                             (level 1)
    herdr/                   herdr client: CLI calls (pane, agent start/prompt) + socket events.subscribe (level 1)
      internal/
        layout/              pane geometry: Read, Rebalance, SplitTarget, WidenManager; herdr.Client keeps forwards
                             (level 1, from herdr)
    inputline/               the one input-line guard: may text be typed into a pane without joining a draft (level 1)
    install/                 writes the skills into the harness folders (level 2)
    ledger/                  SQLite: schema + migrations, tasks, runs, events, settings; nothing else touches SQL
                             (level 1)
    occupancy/               read-only view: per (seat, model) aggregation of runs, landed tasks and evidence ceiling
                             (level 2)
    permprompt/              reads the command and the options of a Claude Code permission prompt from a pane screen
                             (level 1)
    proc/                    the processes of the machine: one ps call on macOS and Linux, a process snapshot on Windows
                             (list_windows.go), the process tree, the working folders (level 1)
    quota/                   built-in and command quota reads, credentials and lane rules (level 2)
    reap/                    picks and stops the processes an ended task left running (level 2)
    remotetest/              runs one command on a commit on an SSH host and says passed, command failed or machine
                             failed; called by flow (level 1)
    report/                  durable worker reports (inbox files) and the end summary (level 2)
    rules/                   the user layer of rules: ~/.anjir2/rules.toml and its history (level 1)
    scratch/                 the per-task scratch folder: create and remove (level 1)
    seatbg/                  the one rule for a seat that waits for a background job (level 1)
    seathold/                the one rule for a seat that is being refreshed (level 1)
    stopreq/                 carries the stop request of one anjir2 process to another: a signal on macOS and Linux, a
                             named event on Windows (level 1)
    testenv/                 test only: the environment of every child process a test starts (level 0)
    usage/                   token usage per run from each harness's session files (level 2)
    watchdogstate/           the staleness rule of the watchdog: heartbeat, lock, mode, interval (level 1)
    winpipe/                 dials Windows named pipes and checks which user owns a pipe (level 1)
  api/openapi.yaml           the API contract of `anjir2 serve`
  assets/                    embedded text assets: seats.toml, models.toml, skills/<seat>.md for architect,
                             code-reviewer, code-writer, doc-reviewer, doc-writer and manager, brief/questions.md, pi/
                             (level 0)
  docs/                      design.md, herdr.md, seats.md, release.md
  scripts/                   install.sh and install.ps1 (install a release binary), cross-build.sh, notices.sh
  .goreleaser.yaml           release builds for macOS, Linux and Windows
```

Pane layout rule (user, 2026-11-09): whenever anjir adds or removes a pane, it rebalances the tab so panes in a column
have equal height (`herdr.Client.Rebalance`, called from `NewPane` and `ClosePane`); herdr alone halves the newest pane
and sizes drift.

Pane labels (architect decision D-12, L1): task panes are labelled `<task id> <seat>`, for example `T-160 code-writer`
(the reviewer, spec-writer and plan-writer panes alike), and the board pane `board`. The label is set with `herdr pane
rename` right after the pane is created; a failed rename is one warning and never fails a launch. The seat panes get
a label when anjir2 stores them and the pane belongs to the repository (`herdr.Owned.Owns`): `anjir2 run` and
`anjir2 set manager.pane <id>` label the manager pane `manager` after they store `manager.pane`, and
`anjir2 set architect.pane <id>` labels the architect pane `architect`. A pane of another repository and an empty
value get no label (the architect setting is still stored; `anjir2 run` stores the manager setting only when that
repository shares the pane as its manager); a failed rename is one stderr line,
`anjir2: manager pane not labelled: <err>` or `anjir2: architect pane not labelled: <err>`, and changes nothing else.
No code reads a label.

Read-only building blocks of the seat observer (D-16; O3 uses them for the seat background jobs, section 7.1):
- `internal/proc`: the processes of the machine (one `ps` call on macOS and Linux, a process snapshot on Windows,
  `internal/proc/list_windows.go`, the process tree, a subtree's CPU time) and their working folders (one `lsof` call
  on macOS, the `/proc/<pid>/cwd` links on Linux, nothing on other systems; `internal/proc/cwd.go`); it never signals.
  `internal/reap` does (see "Leftover processes" in section 7.1).
- `herdr.Client.ProcessInfo`: the shell pid and the foreground processes of a pane; a read, so not owner-checked.

Rules that keep it from becoming anjir v1's monolith:
- One package, one job; a package over the project's `[size] max_package_lines` source lines (default 400) or with a second job is split before merge.
- API first, as in anjir v1's foundation decision (2026-09-25): every action is an operation in `app/`; the CLI calls it
  in-process (works without the server), `anjir serve` exposes the same operations over HTTP for a UI, phone, or another
  agent. The entry package `cmd/anjir2` parses flags and calls app; the operations live in `cmd/anjir2/internal/app` and
  the packages below it, and `cmd/anjir2/internal/api` holds no operation logic.
- M3's API is read-only and has no authentication: it binds 127.0.0.1 only, and the ledger holds task titles, run rows
  and event lines, no prompts, transcripts or diffs, so any process of the local user may read it. The command is
  `anjir2 serve [--port N]` (default port 8787) and its contract is `api/openapi.yaml`. When the port is taken, it
  fails with one line that names the next port to try; two projects that serve at once need different ports.
- Dependencies point one way, from the highest level to the lowest: level 6 `cmd/anjir2`, `cmd/herdrcheck` and `api`;
  level 5 `app`; level 4 `loop`; level 3 `flow`, `watchdog`, `architect`, `refresher` and `view`; level 2 `tier`,
  `report`, `decide`, `quota`, `usage`, `board`, `deliver`, `install`, `occupancy`, `permcheck`, `reap` and `seat`; level 1 `ledger`,
  `herdr`, `harness`, `gitx`, `config`, `rules`, `ctxmeter`, `term`, `disk`, `scratch`, `proc`, `permprompt`,
  `inputline`, `seatbg`, `seathold`, `watchdogstate`, `exewatch`, `remotetest`, `plan`, `cmdline`, `stopreq` and
  `winpipe`; level 0
  `testenv` and `assets`. The tree above gives each one's directory. Lower packages never import higher ones. CI checks
  this with `internal/depcheck`; its level map is `dependencyLevels` in `internal/depcheck/depcheck_test.go`.
- Sizes (non-test Go lines per package, `wc -l`, 2026-11-21): `flow` 6,925, `app` 6,413, `loop` 3,962, `herdr` 2,230,
  `draw` 1,748, `board` 1,509, `refresher` 946, `watchdog` 922, `handseat` 437, `architect` 424, `term` 325, `view` 266.
  `app`, `flow` and `loop` are still well over 400 lines. Their previously parked splits (D-457, D-554)
  are now scheduled (D-1028, D-1030): the architect makes a read-only analysis of package boundaries,
  and the user approves a cut list before any split ticket runs.
- Every outside system sits behind one small interface (`herdr`, `decide`, `quota`, `harness`), so herdr's protocol
  changes, a new harness, or a new decider touch one package.
- Tests live next to each package; `flow` and `watchdog` are tested with fakes of those interfaces, without herdr.

Then add: the tier rule, `.anjir2/project.toml`, the lean ledger, the end summary script, the quota call, and the
watchdog process. Acceptance for milestone 1: the `tally` benchmark with the same prompt and
models reaches hidden tests 29/29 and UI 5/5, with time and tokens at or below herdr plain run 6 (9 min 18 s,
2.53 M tokens) plus or minus 20%.

## 12. Fastest timeline, bootstrapped with rig (user 09:31 WIB)

Working method from hour 0 is anjir 2's own: the user sets requirement and goal per milestone; the project-manager seat states
the tier and one reason before each ticket; one-shot by default; reviewed tier gets one read-only review, one fix,
no loop; tickets end with a short report; acceptance is a command that passes, not a model's word.

Bootstrap tool until anjir 2 can build itself: rig (Bun is on the Mac mini) with the benchmark run 6 line-up:
Sonnet manager (rig's manager role, the project-manager seat's ancestor) in Claude Code with the clean profile, pi code-writers on
`kenari/qwen3-5-397b-a17b:free`, opencode code-reviewers on `kenari/nemotron-3-ultra-550b-a55b:free`. The tier rule goes
into the project-manager's first prompt; rig
was not modified. Its own ledger and reports are the record until M2.

| Milestone | Target | Built | Acceptance (all by command) |
|---|---|---|---|
| M0 | day 0, about 3 h | Go installed, compile cost measured; new repo with `go.mod`, CI (`gofmt`, `go vet`, `go test`, dependency-direction check), empty package tree from §11, `.anjir2/project.toml` for itself | CI green; `go build` peak memory recorded |
| M1 | day 1 | `config`, `ledger`, `harness`, `herdr`, `gitx`, `report`, `flow` (one-shot tier), `app`, `cmd` | `anjir2 init` + `anjir2 run "<task>"` lands a one-shot change with `test_cmd` green in the `tally` repo and in a fresh scratch repo |
| M2 | day 2 | `tier`, reviewed tier, `quota` (configured command), `usage`, end summary; switch: from here anjir 2 builds itself, rig retired | `tally` benchmark: hidden 29/29, UI 5/5, time and tokens within 20% of herdr plain run 6; one change in a cloned outside open-source repo |
| M3 | day 3 | `watchdog` (herdr events, rules), `decide` (rules + imajev adapter), spec tier, `api` read-only + `api/openapi.yaml` | D1 to D3 style tests (client gone, stall, server crash) recover from the ledger; outside repo again |
| M4 | day 4 | release: `.goreleaser.yaml`, `scripts/install.sh`, Homebrew tap, docs; gremlins mutation run (4 workers) on `flow`, `tier`, `ledger` | install from the release on the VPS (Linux) and run the scratch repo there; v0.1.0 tagged |

Guards against "anjir only fits the anjir repo" (anjir v1's end state):
- Every milestone from M1 is accepted in at least two repos that are not anjir 2 (`tally`, scratch, from M2 an
  outside open-source repo). Building itself is never the acceptance on its own.
- anjir 2's own repo is configured only through its `.anjir2/project.toml`, like any other repo; no code path checks
  for its own name or paths.
- Nothing from anjir v1 is read at run time: no `~/.anjir`, no `docs/process.md`, no v1 hooks.
- CI runs an end-to-end test against a fixture repo created in a temp directory.

How the plan was carried out: rig was used only as the bootstrap tool, until anjir 2 could build itself (from M2 on);
milestones M0 to M4 were reached by tickets, not on the days of the table, and the Homebrew tap of M4 is not done (see
docs/release.md). The table above stays as the original plan.

## 13. Git

- Repository `mfh7/anjir` (decided: D-70, the public repository; D-71, anjir v1 enters it as one snapshot commit on a
  `v1` branch and tag, and its full history stays in a private archive). The first public release is v2.0.0 (D-67);
  the older tags v0.0.1 to v0.0.4 are internal history. The Go module path is `github.com/mfh7/anjir/v2` (D-70, with
  `/v2` for a v2.x tag).
- Binary name `anjir2` until cut-over: anjir v1's `anjir` is on PATH and used by hooks and handovers.
- Per ticket: one worktree and branch `t/<n>-<slug>` outside the repo (`worktrees_dir`), squash-landed locally onto
  `main` after `test_cmd` passes; one commit per ticket with the ticket id. Push `main` after each landing. Every
  landing starts one detached goal check when a goal with evidence is active; the four paths that start it are the run
  landing (`cmd/anjir2/internal/app/run.go:298`), continue (`continue.go:110`), a resume that finishes the task
  (`resume.go:62`) and a landed close (`close_landed.go:90`), all through `startGoalCheck`
  (`cmd/anjir2/internal/app/goal_check_start.go:15-51`).
- The main checkout must be on `base_branch` when a squash run starts. On another branch or a detached HEAD, `anjir2
  run` refuses before it launches or records anything: `run: a task lands on base_branch "<base>", but the main
  checkout is on "<branch>"; switch the checkout or change base_branch in .anjir2/project.toml before the run`
  (`checkBaseCheckout`, `cmd/anjir2/internal/app/dirty.go`). A `--hold` run and a `--brief-only` run are not checked,
  nor is apply mode or a project without `base_branch`.
- In apply mode (`[land] mode = "apply"`, D-564) a task ends `ready` instead of landing, and `anjir2 continue <id>` or
  the watchdog's apply trigger writes it uncommitted into the working tree of the main checkout. The repository's own
  tool commits and pushes; `anjir2 push` refuses in that mode.
- A held squash task (`[land] mode = "squash"` with `anjir2 run --hold`, stored as `Request.Hold`) ends `ready` with
  `ready: held <sha>, continue lands it as a squash commit` (`internal/flow/ready.go:28`) and keeps its branch and
  worktree; nothing reaches the base branch. `anjir2 continue <id>` lands it as one squash commit through the ordinary
  land path (`internal/flow/continue_held.go`, `landHeld`), after the dispatch event `land: held task onto <base>`.
  `anjir2 continue <id> --to-branch <name>` (GitHub #59) lands it instead as its own commits onto one new local
  branch created at the verified commit, from the base head the task forked at, and leaves the base branch
  untouched: the dispatch reads `land: held task onto <base> to branch <name>` and the proof merge event reads
  `landed <branch> onto branch <name> as <sha>; verified <sha>`; pushing that branch or opening its pull request
  stays the user's own git step. A fresh landing whose base moved past that fork is refused with the task still
  ready, and a crash after the branch dispatch is recovered by a continue naming the recorded branch: a branch
  of that name holding the verified commit proves the landing and skips its creation, before the base is read;
  another tip, a base that moved while the branch was missing, a task branch with no commit past the base, a
  name other than the recorded one and a plain
  continue of a recorded branch landing each stop the task with cause outside before its `landed` line exists,
  and once that line exists only the cleanup runs; a plain continue of a record naming both targets writes a
  fresh base dispatch and finishes it on the base. For a squash landing, a
  crash at any of four points is recovered by the next plain continue: before the status `ready` (W0, ready again), after
  the dispatch (W1, one landing on a clean checkout; a staged squash in the main checkout stops on the checkout guard
  with no second land), after the commit (W2, the content proof `gitx.LandedCommit` records it) and after `landed`
  (W3, cleanup only). `anjir2 resume` refuses each window with
  `no running run; the ledger does not say where the task stopped`. The content proof compares blob sets and stops
  closed on any mismatch, including a moved base that edited the same file in other lines. The board shows `held`, and
  the watchdog never auto-continues a held task in either mode.
- A merge ticket (`anjir2 run --merge <rev>`, one-shot tier and squash mode only) resolves `<rev>` to a full sha at
  launch, runs `git merge --no-ff <sha>` in the task worktree and leaves the conflicts to the writer, who concludes the
  merge with `git commit`; the flow never commits an open merge. The refusals before anything is recorded live in
  `cmd/anjir2/commands.go` and the gate in `cmd/anjir2/internal/app/run.go`. A main checkout that is mid-merge on the
  same sha (`--merge MERGE_HEAD`) is adopted instead of refused for its dirt: the gate refuses an octopus or unreadable
  MERGE_HEAD, a merge on another commit and an entry that cannot be carried (an unstaged edit, an untracked file, a
  rename, copy or type change). `internal/flow/adopt.go` then takes the adopt lock (not the land lock), reads the main
  checkout again, copies every merge path into the worktree, re-checks the main checkout against the carry and runs
  `git merge --abort` there. The re-check compares the bytes, size, permission bits and kind of every carried path
  (`gitx.SameFiles` in `internal/gitx/adopt_check.go`), then reads the merge state again for a changed list or a new
  refused entry. It narrows the window for a hand edit but does not close it: a byte edit after a path's own compare
  and an index-only edit that keeps a conflicted path conflicted with the same bytes are not caught. A stop before the
  abort wrote nothing in the main checkout; a continue or resume without the recorded abort line is refused.
  Scope and size judge only the resolution (`internal/gitx/resolution.go`): the paths of `git diff-tree --cc` plus the
  paths of the net diff from the merge commit to the tip, counted against the first parent. Landing (`internal/flow/land_merge.go`)
  first proves that the verified tip holds a merge whose second parent is the sha and that the sha is not already on
  the base. With `[land] merge_style = "merge"`, the default, the ticket lands as one merge commit built with
  `git commit-tree` and fast-forwarded (`internal/gitx/landmerge.go`). With `merge_style = "squash"`
  (`internal/flow/land_merge_squash.go`) it lands as the squash commit plus one record commit,
  `record merge of <short sha> (T-n)`, whose parents are the squash commit and the sha and whose tree is the squash
  tree. The base head is then the record commit and its first parent the squash commit, so first parents show both,
  each naming the ticket. When the base already holds the tested tree (a crash between the two commits, or a merge
  that changes no file), only the record commit is made. For both styles, a base that moved after the verify gets the
  verified tip retested on it in a land worktree, and the commits carry the tree tested there. With `tests.host` set,
  an unmoved base gets one last run on this computer before the landing, in the same kind of land worktree, and a red
  run stops the task. Other work sees a
  mid-merge main checkout only through `git status` paths (`cmd/anjir2/internal/app/dirty.go`,
  `internal/flow/checkout.go`); neither check reads MERGE_HEAD. While conflicted or staged paths are listed, a new
  squash-mode run without `--merge` is refused as dirty, and a running squash-mode task whose checkout check reads
  dirty on all of up to 5 reads, 400 ms apart, stops with cause outside, its work kept in the worktree for a continue.
  An apply-mode run guards only its own paths. The adopt lock is not the land lock, so no land waits for an adopt.
- Per milestone: SemVer tag (`v0.0.x` for M0-M3, `v0.1.0` at M4) and a CHANGELOG entry, as in anjir v1's rule; pull
  requests optional (anjir v1's PR-per-slice rule is not carried over unless the user says so).
- anjir 2 itself needs only local git; GitHub is used for push, CI and releases.

## Open questions for the user

1. OK on this note as a whole, so the build can start.
2. Stack: Go (needs `brew install go` on the Mac mini, developer side only), TypeScript compiled with Bun (no
   install today), or Rust (no install today). User concern (09:15): the Mac mini already runs ABAPReach in Rust and
   once went down from overload during Rust builds and mutation tests. Go's compiler has its own backend (no LLVM,
   no monomorphisation of generics per type), so builds should be far lighter, but no trustworthy published numbers
   exist (web search 2026-11-09 found only unsourced blog tables); to measure on this machine: with Go installed,
   `/usr/bin/time -l` on `go build` of herdr-workflows (Go, 304 code files) against `cargo build --release` of
   herdr-dagr (Rust), peak memory and wall time, cold cache. Mutation testing in Go exists: `go-gremlins/gremlins`
   (461 stars), `avito-tech/go-mutesting` (283), `gtramontina/ooze` (290); gremlins has `unleash --workers`
   (default 0, all CPUs), so it can start at 4 and ramp like the mutmut rule; go-mutesting has no parallel option
   in its source (`exec-timeout` only), so it runs one mutant at a time.
3. Git (§13): repo `mfh7/anjir` (decided, D-70), binary `anjir2` until cut-over, local squash per ticket, PR optional.
   Creating the GitHub repo is an outside action and needs the user's OK.

Answered 2026-11-08/09 and folded in: fork vs new (U13: new; stack open, question 2), Jev (U14 and 09:07: rules
first, imajev pilot, Jev swap later), day 0 repo (U15: chosen later), spec approval (U16: none; the user owns requirement and goal).

Proposals in this note that are the architect's design, not the user's decisions: the three-tier table, the ledger tables, the watchdog rules,
the milestone-1 acceptance numbers, Go as the stack, the file structure.
