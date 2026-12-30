# Seats and models

A seat is one job in anjir2, such as writing code or reviewing it. A run starts the seats its task needs. You start
the manager and architect seats yourself, each in its own session. Every seat has a position, duties and a profile,
and it runs on a lane: one harness (`claude`, `pi`, `codex`, `opencode` or `omp`), one model, and an optional effort
level.

The commands are in the [usage reference](usage.md#usage).

## The seats

- `manager` coordinates the work, keeps the project state and closes finished work. It writes no work artifacts.
- `code-writer` writes code, configuration and tests to the plan.
- `code-reviewer` reviews a change against the spec and verifies the fix. It never reviews its own change.
- `spec-writer` turns needs and evidence into a numbered spec.
- `plan-writer` turns the approved spec into an ordered work plan.
- `architect` checks design notes and specs against the goal, reads a ticket's diff before the push only when the ticket
  changes security or stored data, deletes files by itself, or its review gave a blocking verdict, and sends the
  irreversible choices to you.
- `doc-writer` writes documents for a reader who is new to the project and runs the humanizer skill over them.
- `doc-reviewer` reviews those documents for a new reader and checks every claim against the code. It never reviews
  its own documents.
- `brief-reviewer` gives the harness and model for the brief round: a read-only review of the task text before the
  writer starts. It writes nothing. Its prompt opens with the profile of the run's reviewer seat.
- `brief-writer` writes a brief, or one fix round of a brief, when you call `anjir2 brief write`. It commits nothing,
  and a run uses it once, to correct a blocked brief. `anjir2 run --seat brief-writer` is still refused.

### Who does what for a brief

When a project has an architect seat, a brief passes through three hands:

| Step | Who |
|---|---|
| Write the brief | The brief writer the manager starts: the `brief-writer` seat through `anjir2 brief write`, or a helper of the manager's own, such as its subagent. |
| Set its boundaries and give the OK | The architect, who never writes the brief. It reads the brief, the code it cites and the manager's `anjir2 brief check` output, changes no file, gives goal, boundaries, files and required tests, never a patch or a diff block, and records the OK as its decision `OK. sha256 <full sha256 of the brief file>`. That hash matches at launch only when the file ends in at most one newline ([usage](usage.md)). |
| Launch it | The manager, after the architect's OK. The flow's brief round at launch is the one model review of the brief and, when it blocks, one correction and one check of the corrected brief ([when a run corrects a brief](#the-brief-writers-lane)), unless the run skips the round ([usage](usage.md)). |

## Pick a harness and a model

Run `anjir2 init` once in each repository. It looks for the known harnesses on your PATH and lists the ones it finds,
each with its version, on a `harnesses found:` line. If it finds none, it writes the project configuration, sets no
seat, and says so:

```
no harness found on PATH: install one of claude, codex, opencode, pi, omp; init is done, the project config is written
```

### In a terminal

For each seat that has no harness yet, writer first, init opens two pick lists: the harness, then the model. These are
the same lists that `anjir2 set` opens. The model list comes from the harness itself when it can list its models
(`codex`, `pi` and `opencode` can). For a harness that cannot list them, the list shows the suggested names from
anjir2's harness table. When the listing fails, the list shows the same suggested names and init prints
`could not read <harness>'s model list (<reason>); showing anjir2's suggested names`.

- Esc skips the seat and prints
  `seat.<seat>: nothing changed (later: anjir2 set seat.<seat>.harness, then anjir2 set seat.<seat>.model)`.
- When you pick both values, init saves them together, and only if neither setting changed while the lists were open.
- When the harness offers no model, init saves the harness alone and prints
  `no suggested model for <harness>: set seat.<seat>.model yourself`.
- A reviewer pick on the writer's model is refused with
  `the reviewer must run a different model than the writer (<writer>)`, and nothing is saved for that seat.
- When the writer still has no harness, for example because you skipped it with Esc, init skips the reviewer and
  prints `cannot tell the writer's model: set seat.<reviewer seat>.harness and model yourself`.

### Without the pick lists

When the lists cannot open, init proposes one lane for each unset seat:

- The writer gets the first harness found that has a suggested model, with its first suggested model. When no harness
  found has one, the writer gets the first harness found, with no model.
- The reviewer gets the first suggested model, in order, that differs from the writer's model. A harness found with no
  suggested model comes last, with no model.

The suggested models live in `internal/harness/harnesses.toml`. In order, `claude` suggests `sonnet`, `opus` and
`fable`, and `pi` suggests `sonnet` and `haiku`. The other harnesses suggest none. So when init finds `claude` and both
seats are unset, it proposes `claude/sonnet` for the writer and `claude/opus` for the reviewer. You can change the table
in `~/.config/anjir2/harnesses.toml`. That file changes only the keys you write in it; the rest of the default table
stays.

On a terminal, each unset seat gets one question:

```
Set the code-writer to claude/sonnet (anjir2 set seat.code-writer.harness claude && anjir2 set seat.code-writer.model sonnet)? [y/N]
```

Answer `y` or `yes` to save the proposal. Any other answer leaves the seat unchanged and prints
`to do it later: anjir2 set ...`. Without a terminal, init prints the proposals and their commands, asks nothing and
saves no seat setting.

### Seat lanes

After the writer and reviewer, init turns to the seats that read their lanes from `.anjir2/project.toml` (see
[How a seat gets its lane](#how-a-seat-gets-its-lane)). It skips a seat whose table already has a `lanes` key, even
`lanes = []`. It also skips the plan seat when nothing else uses its lane, because the plan phase uses the spec seat's
lane. So init skips a manager that fills the plan role, but it still asks about a doc-writer that fills it, because a
doc-writer also writes docs. Init also skips the seats that fill the writer and reviewer roles, because they use the roster, unless one of
them also fills the spec role. With the built-in roles that leaves `manager`, `spec-writer`, `architect`,
`doc-writer`, `doc-reviewer`, `brief-reviewer` and `brief-writer`.

When the pick lists open, init asks for each such seat one lane at a time: `<Seat> seat lane 1: pick a harness`, from the
harnesses it found, then that harness's model, from the same lists `anjir2 set` opens. Esc or the end of input ends
the seat. A lane already picked for the seat is refused with `<harness>/<model> is already a lane of seat <seat>`.
Init writes the picks, in order, to the seat's table and prints them, for example
`[seats.doc-writer] lanes = [{ harness = "pi", model = "openai/gpt-6.2-sol" }]`.

For a seat with no pick, and for every such seat when the pick lists cannot open, init writes no entry and prints one
line:

```
seat <seat> has no lanes: to do it later, add lanes = [{ harness = "<harness>", model = "<model>" }, ...] under [seats.<seat>] in .anjir2/project.toml, in fallback order
```

When init finds no harness, it skips this step.

### The test command

When init detects a command for a new project and can open an editable line, it fills in the command for you. Press
Enter to save a complete command. Esc, Ctrl-C or the end of input keep the detected command. If that command still
holds a `<...>` placeholder, init fails and writes nothing. Arrow keys do nothing on this line.

If init cannot open the editable line, it saves a complete detected command without asking. If init finds no command,
or cannot open the editable line for a template with `<...>`, it asks you to type a command on a plain line. An
answer with Esc or an arrow key in it cancels init before anything is written. The message starts with
`init cancelled; nothing written:`. If the input ends before you type a command, for example with `/dev/null`, init
writes nothing and shows how to pass the command on stdin: `echo 'go test ./...' | anjir2 init`.

If `.anjir2/project.toml` already exists and init can open an editable line, it lets you edit the saved test command.

## Set the seats by hand

```
anjir2 set seat.code-writer.harness claude
anjir2 set seat.code-writer.model <model>
anjir2 set seat.code-writer.effort high
anjir2 set seat.code-reviewer.harness pi
anjir2 set seat.code-reviewer.model <model>
```

`anjir2 set seat.<writer seat>.model.<tier>` sets the writer's model for one tier only (`one-shot`, `reviewed` or
`spec`), for example a cheaper model for one-shot tasks.

Leave out the value to pick from a list on a terminal:

- `anjir2 set seat.<seat>.harness` lists every harness anjir2 knows, installed ones first with their versions. You
  cannot type a new harness name into the list, because anjir2 needs that harness's command line in its table.
- `anjir2 set seat.<seat>.model` lists the models of the seat's harness, so set the harness first.

Two errors come before any list. When anjir2 knows no harness, the harness command fails with
`anjir2 knows no harness`. When the seat's harness lists no models and has no suggested ones, the model command fails
with `<harness> lists no models and anjir2 suggests none for it`.

Esc saves nothing. Without a terminal, or when raw input cannot start, the command prints the list and its usage,
exits with an error and saves nothing.

`anjir2 set` checks a harness name in `seat.<seat>.harness`, `worker.harness` or `reviewer.harness` against the default
harness table plus `~/.config/anjir2/harnesses.toml`, so a harness defined only in that file counts too. If `set`
cannot parse that file, it refuses the change and prints the settings key and the parse error. An empty value clears
the setting without a check. For an unknown name, `set` stores nothing and lists every harness name in alphabetical
order.

A provider such as `kenari` or `openai` belongs in the model key, with a harness that can reach it:

```
anjir2 set seat.code-writer.harness pi
anjir2 set seat.code-writer.model kenari/deepseek-v4-1-flash
```

With the default table, putting the provider in the harness key fails:

```
unknown harness "kenari" in settings key "seat.code-writer.harness": the harnesses are claude, codex, omp, opencode, pi; a model provider goes in the model key, not the harness
```

## How a seat gets its lane

The project's writer and reviewer roles take their defaults from the roster in `.anjir2/project.toml`. With a `models`
list on the writer or reviewer seat, only the roster lanes that list allows are candidates, and a lane named by a flag or
a setting that the list refuses is refused before any quota fallback. `failover` is a separate list for a writer that a
provider stops, not a quota fallback order ([usage](usage.md)).

Every other seat looks first for its own harness, model or named actor, in the `seat.<name>.*` settings or in the
seat's table in `.anjir2/project.toml`. Without one, it takes the first available lane of the `lanes` list in its
table. That list is also the seat's only fallback order: when its lane runs out of quota, the seat falls back in it,
never in the roster, and prints `falling back in seat order to <lane>`. A lane is available when all of these hold:

- its harness is installed;
- its model is in the seat's `models` list, when the seat has one;
- its model is outside any `not_during` window;
- for a review, its model differs from the writer's;
- its quota check does not skip it. A lane whose quota anjir2 cannot read still qualifies, with a warning.

When the seat sets only a harness or only a model, anjir2 keeps that value and takes the first available lane that
matches it. When no lane qualifies for the writer or the reviewer of the change, anjir2 refuses the run and says why it
skipped each lane.

anjir2 ships no lane order. The project writes each one, in fallback order; `anjir2 init` can write them for you
([Seat lanes](#seat-lanes)):

```toml
[seats.doc-reviewer]
lanes = [
  { harness = "claude", model = "opus" },
  { harness = "pi", model = "openai/gpt-6.2-sol", effort = "high" },
]
```

An entry takes `harness` and `model`, both required, and `effort`. Any other key in an entry is an error for a
command that loads the file strictly, such as `anjir2 run`, and only a warning for a command that just reads it.
`lanes = []` means no lanes. A seat with no lane of its own and no lane left in its list is refused before launch, and the message names
each skipped lane, or says `no lanes in its [seats.<seat>] table of .anjir2/project.toml`.

### The brief round's lane

The brief round picks its lane from the `brief-reviewer` seat, independently of the run's reviewer. It tries the
seat's own lane first (`seat.brief-reviewer.*` settings or `[seats.brief-reviewer]`), then the seat's `lanes`. It never
runs on the brief author's model: `seat.brief-writer.model` when set
(`anjir2 set seat.brief-writer.model <model>`), else `model` under `[seats.brief-writer]`, else the writer's model. An
actor or a `lanes` list of the brief-writer seat does not count, and `seat.architect.model` plays no part. When a lane
has 0 percent left, a provider blocks the round, or the reviewer stays idle twice, the retries use the rest of that
order; each lane runs at most once per round. At launch only a refused login drops a brief round alternative; one at
0 percent is kept and read again when a round reaches it.

On the reviewed tier, `anjir2 run` refuses the launch when no lane of the `brief-reviewer` seat qualifies, also when a
seat raised the tier to reviewed. No task, worktree or agent pane is made, and `--detach` and `--brief-only` are
refused the same way. The text is

```
run: the reviewed tier needs a brief round and it has no reviewer: <reason>; give the brief-reviewer seat a lane on another model, or wait for quota
```

No flag turns this check off. A `--brief-fixed` run, or a launch whose task text and scope already passed a brief
round or had its gaps answered, is not refused; a `--brief-only` run does not use such a pass. When a lane was passed
over because it is under its quota ask line, the refusal also records one open question and ends with the line that
names it. After your yes, the same launch with `--quota-ok D-n` starts and runs its brief round. When every lane is at
0 percent or refused at login, no question is asked.

On the one-shot and spec tiers, when no lane qualifies at launch, the run still starts without a brief round. anjir2
prints a line that names the skipped model, for example:

```
seat "brief-reviewer" has no lane on a model other than the brief author's (<model>, seat.brief-writer.model); the brief round has no reviewer
```

When the model comes from the seat's table the bracket reads `[seats.brief-writer]`; when neither source names a model,
the line says `other than the writer's (<lane>)` before `; the brief round has no reviewer`. It then prints
`brief review skipped: no reviewer on a model other than the writer's`, with the same words whichever model was
skipped, and records `brief: skipped, no reviewer on another model`. On every tier, when the same brief already passed
a brief round, a run without `--brief-only` or `--brief-fixed` skips the round for that reason instead, lane or no
lane: it prints
`brief review skipped: the same brief passed the brief round of T-n` and records `brief: skipped, passed in T-n`.

On a one-shot run, `--reviewer-harness` and `--reviewer-model` with `--decision D-n` set the brief round's lane.

### The brief-writer's lane

The `brief-writer` seat has no lane until the project gives it one, so set one before `anjir2 brief write` can run:

```
anjir2 set seat.brief-writer.harness <harness>
anjir2 set seat.brief-writer.model <model>
```

You can also put `harness` and `model`, or a `lanes` list, under `[seats.brief-writer]` in `.anjir2/project.toml`, or
name an actor for the seat. A `models` list in that table limits the models that may fill the seat. The seat falls back
only in its own `lanes`, never in the roster, and it needs a model: a lane without one is refused, so the harness's default model never writes a brief.
The `not_during` windows and the lane's quota check apply as for any seat.

The two brief seats do different jobs. `brief-reviewer` chooses the lane of a run's brief round, the review of a task
text before a writer starts. `brief-writer` writes a brief when you call `anjir2 brief write`, outside any run, and
its lanes also give a run the corrector of a blocked brief, under the same lane rules.

To get corrections, give the `brief-writer` seat a lane on another model than your brief reviewer's. Without one, a
blocked brief stops the task before any writer starts. [Usage](usage.md) describes the correction and its stops.

### Lane flags for other seats

For a seat outside the project's writer and reviewer roles, a `--harness`, `--model` or `--effort` flag, or its
reviewer counterpart, needs `--decision D-n` whose answer names that seat. A longer name such as `doc-writer-2` does not
count as naming `doc-writer`. When the answer does not name the seat, the run is refused:

```
run: decision D-n does not name seat <seat>; a lane for <seat> needs a decision about that seat, not about <role seat>
```

## Independence is decided by the model

The reviewer must run a different model from the writer. A seat name, an actor name or a harness name does not make a
review independent; only the model does. Effort never matters.

anjir2 compares the two lanes like this:

| Writer and reviewer | Result |
|---|---|
| Both models set, with the same name, on any harnesses | Same: refused |
| Both models set, with different names | Different: allowed |
| Same harness, and one or both models empty | Same: refused, because an empty model is the harness's default, which may be the writer's model |
| Different harnesses, and one or both models empty | Allowed: anjir2 cannot tell which model the empty one runs |

When a reviewed or spec run has its reviewer on the writer's model, the run is refused before it starts:

```
reviewed needs a reviewer on a different model than the writer (claude/sonnet): set seat.code-reviewer.model (and seat.code-writer.model if it is empty), or add a roster lane with another model
```

For a spec run the first word is `spec`. When there is no reviewer at all, the run is refused with:

```
reviewed tier needs a reviewer: set "anjir2 set seat.code-reviewer.harness <name>" (the old key reviewer.harness still works), pass --reviewer-harness, or add a roster lane that differs from claude/sonnet
```

To fix either refusal, do one of these:

- Set `seat.code-reviewer.model` to a model that differs from the writer's.
- Set the reviewer's harness and model with `anjir2 set`, or pass `--reviewer-harness` and `--reviewer-model`.
- Add a roster lane with another model to `.anjir2/project.toml`.

## With one model, only one-shot runs

With one model, anjir2 runs one-shot tasks. The reviewed tier needs a second model and is refused with the messages
above. The spec tier also needs a second model, but it runs only when `.anjir2/project.toml` sets `spec_tier = true`;
with the key absent or `false` (the default), a run that would use the spec tier is refused before any lane is read.
That includes a run raised to the spec tier by a writer seat whose `tier` is `spec`. The error tells you to
`set spec_tier = true in .anjir2/project.toml to use the spec tier` ([Spec tier](usage.md#spec-tier)). A change that
needs an independent review is never reviewed by the model that wrote it: anjir2 has no self-review fallback.

When init proposes lanes without the pick lists and finds no second model for the reviewer, it tells you before the
first run:

```
reviewed needs a second model: only claude/sonnet is available; one-shot runs work, a reviewed run is refused
```

## Many providers through one harness

`pi` and `opencode` reach models of many providers through one harness. Use one of them as the reviewer's harness to
get a second model without installing a second harness. Each provider still needs its own account or API key, which
anjir2 neither checks nor sets up.

The default `pi` entry passes the model with `--model`. The default `opencode` entry has no model flag, so anjir2
refuses a model for `opencode` until your `~/.config/anjir2/harnesses.toml` gives it `model_args`.

## What `anjir2 occupancy` shows

`anjir2 occupancy` prints one row per seat and model, or JSON with `--json`. The columns:

```
SEAT  MODEL  WORKSTATIONS  RUNS  DONE  STOPPED  LANDED  NOFIX  TASKS-WITH-FIX  VERDICTS  MEDIAN  LAST USED  CEILING
```

- `LANDED` counts the landed tasks by tier (`one-shot`, `reviewed`, `spec`).
- `NOFIX` counts the landed tasks that needed no fix.
- `VERDICTS` counts the reviewer's `ok` and `blocking` verdicts, only for tasks whose reviewer runs all used one model.
- `CEILING` is the highest tier with enough evidence. A tier has enough when at least 3 of its tasks landed for this
  seat and model, and the last 3 finished runs of this seat and model all ended `done`. Without such a tier the column
  shows `none yet`.

The ceiling is advice only and has no effect on any run. Section 2.1 of
[docs/design.md](design.md#21-occupancy) has the full rule. With no runs yet, the command prints `no runs yet`.

## Plugins

`anjir2 install` writes the seven seat skills into each harness's skill folder. Then it offers two plugins, humanizer and
antislop, for each harness it handled:

- `claude`: humanizer and antislop.
- `pi`: humanizer and antislop.
- `codex`: antislop only. codex has no humanizer plugin upstream, so anjir2 prints the humanizer link instead.
- `opencode` and `omp`: anjir2 knows no installer for them. When one of them is installed, anjir2 prints the two
  upstream links.

Install asks `[y/N]` for each plugin and installs nothing without `y` or `yes`. An install runs the harness's own
commands against the upstream repositories, for example `claude plugin install humanizer@humanizer`. anjir2 embeds no
plugin code.

anjir2 skips a plugin that is already installed. When you answer no, when stdin is not a terminal, or in a dry run, it
prints the command to run later. A failed plugin command does not fail `anjir2 install`. Pass `--no-plugins` to skip
this step.
