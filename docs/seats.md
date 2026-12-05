# Seats and models

A seat is one job in anjir2. A run starts the seats its task needs; you start the manager and architect seats by
hand, each in its own session. Each seat has a position, duties and a profile. It runs on a lane: one harness
(`claude`, `pi`, `codex`, `opencode` or `omp`), a model, and optionally an effort level.

## The seats

- `manager`: coordinates the work, keeps the project state and closes finished work. Writes no work artifacts.
- `code-writer`: writes code, configuration and tests to the plan.
- `code-reviewer`: reviews a change against the spec and verifies the fix. It is never the change's author.
- `spec-writer`: turns needs and evidence into a numbered spec.
- `plan-writer`: turns the approved spec into an ordered work plan.
- `architect`: checks design notes and specs against the goal, reads the diff of each ticket, and sends the
  irreversible choices to you.
- `doc-writer`: writes documents for a reader who is new to the project, and runs the humanizer skill over them.
- `doc-reviewer`: reviews documents for a new reader and checks every claim against the code. It is never the
  documents' author.
- `brief-reviewer`: supplies the harness and model for the brief round, a read-only review of the task text before
  the writer starts. It writes nothing. The prompt comes from the run's reviewer seat.

For the commands, see the [README](../README.md#usage).

## Pick a harness and a model

Run `anjir2 init` once in each repository. It looks for known harnesses on your PATH and prints the version of each
one it finds on the `harnesses found:` line. If it finds none, it sets up the project without choosing seat settings.

In a terminal, init opens the same harness and model pick lists as `anjir2 set` for each seat with no harness set,
writer first. If init cannot tell what the writer runs, it tells you to set the reviewer by hand. Esc skips the seat
you are picking for and prints
`seat.<seat>: nothing changed (later: anjir2 set seat.<seat>.harness, then anjir2 set seat.<seat>.model)`.
If you pick both values, init saves them together, and only if neither setting changed while the lists were open.
It refuses a reviewer pick on the writer's model with `the reviewer must run a different model than the writer (<writer>)`.

If the harness has no model to offer, init can save the harness on its own and prints
`no suggested model for <harness>: set seat.<seat>.model yourself`.

If the lists cannot open in a terminal, init proposes a lane for each unset seat and asks for a yes or no:

- The writer: the first harness found that has a suggested model, with its first one; if none has one, the first harness found, with an empty model.
- The reviewer: the first suggested model, in order, that runs a different model from the writer's. A found harness
  with no suggested model comes last, with an empty model.

The suggested models come from `internal/harness/harnesses.toml`, the default table. In order, `claude` suggests
`sonnet`, `opus` and `fable`, and `pi` suggests `sonnet` and `haiku`. The other harnesses suggest none. With the
default table, if `anjir2 init` finds `claude` and both seats are unset, it proposes `claude/sonnet` for the writer
and `claude/opus` for the reviewer. You can change the table in `~/.config/anjir2/harnesses.toml`. That file sets
only the keys you write; the rest of the default stays.

Each unset seat gets one question:

```
Set the code-writer to claude/sonnet (anjir2 set seat.code-writer.harness claude && anjir2 set seat.code-writer.model sonnet)? [y/N]
```

Answer `y` or `yes` to save the proposal. Any other answer leaves the seat unchanged and prints
`to do it later: anjir2 set ...`. Without a terminal, init prints the proposals and commands without waiting for an
answer or saving seat settings.

If init asks you to supply a missing test command, entering Esc or an arrow key cancels init without writing anything.
The error starts with `init cancelled; nothing written:`. If input ends before you supply the command (for example,
with `/dev/null`), init writes nothing and shows how to pass it: `echo 'go test ./...' | anjir2 init`.

To set the seats by hand:

```
anjir2 set seat.code-writer.harness claude
anjir2 set seat.code-writer.model <model>
anjir2 set seat.code-writer.effort high
anjir2 set seat.code-reviewer.harness pi
anjir2 set seat.code-reviewer.model <model>
```

Omit the value in `anjir2 set seat.<seat>.harness` to pick from all known harnesses, with installed ones first and
with their versions. You cannot type a harness name into the list: anjir2 needs a command for that harness in its
table. Esc or cancellation saves nothing. Without a terminal or if raw input cannot start, the command prints the
list and usage, exits with an error and saves nothing. If no harness is known, it returns an error.

`anjir2 set` checks the value of `seat.<seat>.harness` and the keys `worker.harness` and `reviewer.harness`
against the default harness table plus `~/.config/anjir2/harnesses.toml`. Names defined only in that file count
too. If the file is missing, only the defaults apply. If `set` cannot parse the file, it refuses the change and
prints the settings key followed by the parse error. An empty value clears the setting without checking the
table. For an unknown name, `set` stores nothing and lists all harness names in alphabetical order. Put a provider
such as `kenari` or `openai` in the model key and choose a harness that can reach it. For example, run
`anjir2 set seat.code-writer.harness pi` and `anjir2 set seat.code-writer.model kenari/deepseek-v4-1-flash`.
With the default table, setting the harness to `kenari` gives this error:

```
unknown harness "kenari" in settings key "seat.code-writer.harness": the harnesses are claude, codex, omp, opencode, pi; a model provider goes in the model key, not the harness
```

The project's writer and reviewer roles use the roster for their defaults. For other seats, anjir2 looks for a
harness, model or named actor in `seat.<name>.*` settings or the seat's table in `.anjir2/project.toml`. Without one,
it takes the first available lane in the seat's built-in order. The harness must be installed. The model must be
allowed by the seat's `models` list if set, outside any `not_during` window, and different from the writer's for a
review. The lane must pass the quota check. If the seat sets only a harness or only a model, anjir2 keeps that value
and looks for the first available match. If no entry qualifies for the writer or the change reviewer, anjir2
refuses the run and reports why it skipped the entries. These `lanes` orders are set only in the built-in table:

- `doc-writer`: `pi openai/gpt-6.2-sol`, `claude opus`, then `pi zai/glm-5.3`.
- `doc-reviewer`: `claude opus`, `pi openai/gpt-6.2-sol`, then `pi zai/glm-5.3`.
- `brief-reviewer`: `pi openai/gpt-6.2-sol`, `claude opus`, then `pi zai/glm-5.3`.

The brief round picks from `brief-reviewer` independently of the run's reviewer. It checks the seat's own lane first
(`seat.brief-reviewer.*` settings or `[seats.brief-reviewer]`), then its built-in order. It never runs on the brief
author's model: the setting `seat.architect.model` when it is set, else the writer's model. If a provider blocks the round,
retries use only the remaining choices from that order. If no lane qualifies at launch, anjir2 prints
`brief review skipped: no reviewer on a model other than the writer's` and records
`brief: skipped, no reviewer on another model`. The line before it names the model skipped, for example
`seat "brief-reviewer" has no lane on a model other than the brief author's (<model>, seat.architect.model); the brief
round has no reviewer`; the `brief review skipped` line says `the writer's` in both cases. On a one-shot run, `--reviewer-harness` and `--reviewer-model`
with `--decision D-n` set the brief round's lane instead.

For seats outside the project's writer and reviewer roles, a `--harness`, `--model` or `--effort` override (including
its reviewer counterpart) needs `--decision D-n` with an answer that names the seat. A name such as `doc-writer-2`
does not count for `doc-writer`. If the answer does not name the seat, the error reads
`run: decision D-n does not name seat <seat>; a lane for <seat> needs a decision about that seat, not about <role seat>`.

## Independence is decided by the model

The reviewer must run on a different model than the writer. A seat name, an actor name or a harness name does not
make a review independent. Only the model counts. Effort never matters.

anjir2 compares the two lanes this way:

| Writer and reviewer | Result |
|---|---|
| Both models set, and the names are equal, on any harness | Same: refused |
| Both models set, and the names differ | Different: allowed |
| Same harness, and one or both models empty | Same: refused, because an empty model is the harness's default, which may be the writer's model |
| Different harnesses, and one or both models empty | Allowed: anjir2 cannot tell which model the empty one runs |

When a reviewed or spec run has a reviewer on the writer's model, the run is refused before it starts:

```
reviewed needs a reviewer on a different model than the writer (claude/sonnet): set seat.code-reviewer.model (and seat.code-writer.model if it is empty), or add a roster lane with another model
```

The word in front is `spec` for a spec run. When there is no reviewer at all, the run is refused with:

```
reviewed tier needs a reviewer: set "anjir2 set seat.code-reviewer.harness <name>" (the old key reviewer.harness still works), pass --reviewer-harness, or add a roster lane that differs from claude/sonnet
```

To fix either refusal, do one of these:

- Set `seat.code-reviewer.model` to a model that differs from the writer's.
- Set the reviewer's harness and model with `anjir2 set`, or pass `--reviewer-harness` and `--reviewer-model`.
- Add a roster lane with another model to `.anjir2/project.toml`.

## One model only: one-shot runs

With one model, anjir2 runs one-shot tasks. The reviewed and spec tiers need a second model, so they are refused with
the messages above. A change that needs an independent review is never reviewed by the model that wrote it, and
anjir2 does not fall back to self-review.

`anjir2 init` says so before any run when it finds no second model:

```
reviewed needs a second model: only claude/sonnet is available; one-shot runs work, a reviewed run is refused
```

## Many providers through one harness

`pi` and `opencode` reach models from many providers through one harness. Use one of them as the reviewer's harness
to get a second model without installing a second harness.

Each provider still needs its own account or API key. anjir2 does not check or set them up.

The default `pi` entry passes the model with `--model`. The default `opencode` entry has no model flag, so anjir2
refuses a model for it until your `~/.config/anjir2/harnesses.toml` sets `model_args` for `opencode`.

## What `anjir2 occupancy` shows

`anjir2 occupancy` prints one row per seat and model. Add `--json` for JSON. The columns are:

```
SEAT  MODEL  WORKSTATIONS  RUNS  DONE  STOPPED  LANDED  NOFIX  TASKS-WITH-FIX  VERDICTS  MEDIAN  LAST USED  CEILING
```

- `LANDED` counts tasks that landed, by tier (`one-shot`, `reviewed`, `spec`).
- `NOFIX` counts landed tasks that needed no fix.
- `VERDICTS` counts the reviewer's `ok` and `blocking` verdicts, for tasks whose reviewer runs all used one model.
- `CEILING` is the highest tier that has enough evidence. A tier qualifies when at least 3 of its tasks landed for
  this seat and model, and the last 3 finished runs of this seat and model are all `done`. When no tier qualifies,
  it shows `none yet`.

The ceiling is advice only: it routes nothing, dispatches nothing and blocks nothing. Section 2.1 of
`docs/design.md` has the full rule. With no runs yet, the command prints `no runs yet`.

## Plugins

`anjir2 install` writes the six seat skills into each harness's skill folder. It then offers two plugins, humanizer
and antislop, for each harness that it handled:

- `claude`: humanizer and antislop.
- `pi`: humanizer and antislop.
- `codex`: antislop only. anjir2 prints the humanizer link, because codex has no humanizer plugin upstream.
- `opencode` and `omp`: no installer is known to anjir2. When one of them is installed, anjir2 prints the two upstream
  links.

For each plugin, install asks `[y/N]`. Nothing installs without a `y` or `yes`. An install runs the harness's own
commands against the upstream repositories, for example `claude plugin install humanizer@humanizer`. anjir2 embeds no
plugin code.

anjir2 skips a plugin that is already installed. When the answer is no, stdin is not a terminal, or the run is
a dry run, it prints the command to run later. A failed plugin command does not fail `anjir2 install`. Pass
`--no-plugins` to skip this step.
