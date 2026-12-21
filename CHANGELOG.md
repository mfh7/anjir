# Changelog

## Unreleased

- `anjir2 brief write` has the new `brief-writer` seat write a brief on its own lane: a new brief from a design note
  (`--from`), or one fix round of a brief from a decision or a fix list (`--fix`, `--brief`). `--detach` runs it in
  the background. It records no decision and starts no run, so the architect's check of the brief stays the same.
- A `report` event keeps the whole report a writer filed instead of its first 1000 runes, so a reviewer reading
  the task's events sees its OUTCOME line (GitHub #39). `anjir2 report` clips a report to 12000 runes plus a cut
  marker, below the ledger's new bound of 16000 runes for a report event, so a filed report is never cut again.
- `anjir2 continue T-n --to-branch <name>` lands a held ready task as its own commits onto one new branch created
  from the current base, and leaves the base branch untouched; the plain continue still lands the squash commit
  (GitHub #59).
- `anjir2 continue T-n --onto-branch <name>` lands a held ready task's own commits onto an existing local branch by
  a fast-forward or one merge commit, never rewriting or force-moving it; `--to-branch` keeps its own contract. On a
  clean checkout `--dry-run` gives the refusals the branch name decides and, for a fresh landing with no dispatch
  recorded, a missing target or a task branch with no commit past the base; a checked-out target that does not carry
  the work yet, or a conflicting one, is refused by the real landing (GitHub #62).
- Each seat is measured under `refresh.manager.claude-home` or `refresh.architect.claude-home` when set (empty or
  relative falls back to `claude.home`), and a missing transcript raises one notice naming the seat, the session and
  the searched path instead of skipping the seat quietly.
- `anjir2 close`, `anjir2 close --cause`, `anjir2 close --landed`, the close of a superseded ticket and `anjir2 clean`
  remove a ticket's own worktree and branch without asking, when the close's path test proves the path the
  ledger stores as its own. A stored path that exists but fails that test is left in place with one warning;
  when the worktrees directory itself cannot be resolved, the removal does nothing and prints nothing. A
  removal left undone is retried by `anjir2 clean`. A stopped task keeps its worktree until it is closed
  (GitHub #45 stage 2).
- `anjir2 gc [--project DIR] [--closed]` lists the worktrees root by project and by task with sizes, and with
  `--closed` removes the worktree and branch its checks prove for a done or closed ticket of this repository:
  the path the ledger stores must pass the same path test a close uses, and the ledger record stays. It does
  not ask in the current repository, and asks one y/N per removal for a `--project` repository. The
  `anjir2 run` disk-floor refusal now names up to three of the largest owners of the worktrees root, and
  points at `anjir2 gc`. A relative `worktrees_dir` is read from the current directory there, not from the
  repository as in `anjir2 gc` (GitHub #45 stage 2).

## v2.0.0: first public release (2026-12-07)

AnjiR! orchestrates coding agents (Claude Code, pi, opencode, codex, omp) in herdr panes for any git repository.

### How work runs
- A seat is one job in anjir2. Every run starts with a brief round on the brief-reviewer's lane. A one-shot run then starts a code or doc writer and no reviewer; a reviewed run adds a reviewer for one review, one fix and one verification. A spec run starts the spec-writer and the plan-writer and runs each ticket of the plan as a task of its own, with its own writer. You start the manager and architect seats by hand, each in its own session. Each seat runs on a lane, which is a harness (Claude Code, pi, opencode, codex or omp), a model and, optionally, an effort level. An actor is a named character bound to one model; a seat can name an actor instead of a lane. A code writer or reviewer with no lane from a flag, a setting or its seat table takes the first lane of the project's roster that passes its quota check; a reviewer's lane must also differ from the writer's.
- A doc seat with no lane of its own takes the first lane of its built-in order whose harness is installed and whose quota check passes; a doc reviewer also needs a model that differs from the writer's. When no lane is left, the run is refused and the error gives each lane's reason.
- A task runs in one of three tiers: one-shot; reviewed, with one read-only review, one fix and one verification of that fix; or spec, a multi-session build of up to 12 tickets.
- Each ticket gets its own worktree and branch and lands as one squash commit on the base branch, with the ticket id in its message. The project's test command must pass before a ticket lands.
- With `[land] mode = "apply"` in `.anjir2/project.toml` (the default is `"squash"`), anjir2 leaves each verified task uncommitted for the repository's own tool to commit and push. A task that passed its last check ends `ready`; `anjir2 continue <id>` writes it into a clean main checkout with `git apply`, without committing it, and the watchdog applies the oldest ready task when the checkout is clean.
- A reviewed or spec run is refused when its reviewer runs the same model as its writer. The refusal names the settings to change.
- Lane flags (`--harness`, `--model`, `--effort` and the reviewer ones) need `--decision D-n`, a recorded decision that names each value and, for a seat outside the project's writer and reviewer roles, the seat.
- `--scope` limits the paths a task may change. A scope entry inside another write seat's paths is refused at launch, and the error names the seat to use.
- The `[size]` table sets task and package line limits; `--size-ok D-n` lets one task go over the task limit after a yes answer.
- `worker_timeout_minutes` in `.anjir2/project.toml` (default 30, 1 to 240) bounds a writer's wait; the timeout stop line names the key.
- `anjir2 stop T-n --outside "<reason>"` stops a task for a reason that is not the work's fault, so `anjir2 continue` can pick it up. `anjir2 resume T-n` picks up a task whose client died while its writer pane lived.
- `anjir2 close T-n "<reason>"` closes a task and the panes of its ended hand runs; `anjir2 clean` closes the panes of finished tasks that were kept open.
- Every agent that anjir2 starts for a task is told to read the task's state through anjir2 commands and never to change the repository's main checkout.

### Brief round
- Each tier starts with a read-only brief round on the lane of the `brief-reviewer` seat. It never uses the brief author's model (`seat.architect.model`), or the writer's model when that setting is unset. A blocking verdict stops the task before the writer starts; `--brief-fixed T-n` launches the corrected brief without repeating the round.
- `anjir2 brief check <file>` checks a brief before launch, including its ten Brief questions and its `## Gap checks` section of five answers, and whether its diff block applies to the base branch with the test command passing. It also warns about tracked files that use a name the diff defines when neither the diff nor the brief mentions them. `--review` then runs the brief's own launch line as a brief-only round and prints its verdict.
- `anjir2 run --brief-only` runs only the brief round, with no writer. A launch whose brief text and scope already passed a brief-only round skips its own round.
- A run without `--brief-fixed` is refused while a stopped task with the same title has a blocking brief verdict that no run answered.
- `anjir2 run --supersedes T-n` (and `--brief-fixed T-n`) records the stopped task the run replaces; `anjir2 show` prints it. When the run lands, anjir2 walks that chain back and closes each stopped task until it meets one that is not stopped.

### Setup
- `anjir2 init` writes `.anjir2/project.toml`, asks for the test command when it cannot find one, finds the harnesses on PATH and offers a harness and model pick list for each unset writer and reviewer seat. It writes anjir2's paths to `<git common dir>/info/exclude`, not `.gitignore`, and adds `.anjir2/project.toml` there while git does not track it, so nothing must be committed before the first run. Esc skips a seat; Esc at the test command question cancels init before anything is written.
- `anjir2 install` writes the skills of each harness and offers the humanizer and antislop plugins through each harness's own installer, one yes or no question each. It offers Claude's SessionStart hook (needed for the refresh after `/clear`) and pi's delivery receiver, and writes either only on a yes. It ends with notes on Claude's bypass-mode acceptance and herdr's agent integration. A plain `anjir2 install` skips a harness whose skill target is refused and writes the others. When you name a harness or use `--dest`, a refused target stops the install before it writes anything.
- `anjir2 set` refuses unknown keys; `anjir2 unset` removes a stored setting. With no value, `anjir2 set seat.<seat>.harness` and `seat.<seat>.model` open pick lists in a terminal, and `anjir2 set roster` reorders, adds or drops roster lanes.
- `anjir2 rule` manages your rules in `~/.anjir2/rules.toml`, with their history in `~/.anjir2/user.db`. A repository can override a rule by id unless you lock it. Agents get the rules for their seats.
- `scripts/install.sh` installs a release and checks its SHA256.

### Quota
- Built-in quota readers are used when the project sets no `quota_cmd`: Claude through its profile login, ChatGPT through Codex or pi logins, Kenari and z.ai through pi's configured keys. `~/.anjir2/quota.toml` adds providers, accounts and credentials of your own, including command providers.
- A lane under its `quota_ask` line (default 10 percent; 0 never asks) gives way to a fallback lane, or runs after the user's yes (`--quota-ok D-n`); a lane with 0 percent left is never used.
- `anjir2 quota` and `anjir2 quota --machine` show the readings without a repository; `CAPACITY_SECTIONS` picks the lanes and their order. A provider read with one API key shows the provider alone, without the harness.
- Provider tables take an optional `plan` path and `color = "#rrggbb"`; the built-in providers carry their colours, and openai, kenari and zai their plan paths.

### Seeing the work
- `anjir2 board`: a seat strip, the open tasks as a grid of the stages write, test, review, fix, verify and land, a `needs you` box, a providers box with the quota of each provider, and a landed line. A run adopts a board pane of its repository that was started by hand.
- `anjir2 dashboard [--compact | --full]`: a terminal view of the quota of every account. Each account has a header with its name, plan, time of reading and status, and one row per window with a bar, percent, reset countdown and source. Provider colours paint the name, the bars and the percents. A Claude login is named by its organization once the profile has been read. Narrow terminals get a narrow form, and under 60 columns one line per account; `--full` keeps the bars at every width. It reads at start and every 5 minutes; `r` reads at once, at most once a minute.
- `anjir2 ls` lists the tasks and `anjir2 show T-n` prints one task's summary. `anjir2 status` gives one seat's view of its handoff, decisions, open tickets, seats and open questions. `anjir2 occupancy` shows, per seat and model, what the ledger says each model has done. `anjir2 serve` serves a read-only JSON API on 127.0.0.1, port 8787 by default.

### Watchdog and guards
- The watchdog starts with a run and works from a rules table, with optional model deciders that may act only on reversible questions. It types only into panes of the same repository (the pane owner check). `anjir2 set watchdog off` turns it off. With `anjir2 set watchdog dry-run` it records its decisions instead of acting on run panes, but the manager and architect refresh and the architect's ticket summaries still type into their panes. `anjir2 watchdog stop` waits about 60 seconds for it to release its lock.
- It nudges an idle manager, marks odd output on run and seat panes, and escalates a tool permission prompt instead of answering it. anjir2 interrupts a stalled agent or one with odd output once, and a second stall or odd stretch in the same wait stops the task.
- A disk guard (`min_free_disk_gb`, default 5 GiB) refuses a run below the floor. Each task gets its own scratch folder as `TMPDIR`.

### Manager and architect seats
- `anjir2 say --to manager|architect` delivers natively to Claude and pi seats when it can, else queues the message and says why it did not go native.
- When a ticket ends (done, stopped or closed), anjir2 sends the architect pane one summary line: the ticket, its title, tier, result, commit and findings. When the architect pane is gone or holds no agent, the manager gets one notice and you get one desktop notification.
- `anjir2 decision add` and `ls` record decisions; `decision add --task T-n` routes a stopped task, and the board moves a routed stop out of `needs you`.
- The refresh: when a seat's context fills, anjir2 asks for a handoff (`anjir2 handoff write`), types `/clear` and one continue prompt, never over a draft in the input line. A seat whose agent is not Claude Code is told once that the refresh does not reach it.
- The Claude Code guard blocks the manager's file-editing tools inside the repository and its worktrees, and its question menu while work runs.
- anjir2 labels the manager and architect panes.

### Names and credit
- AnjiR! is the product name. Its binary is `anjir2`, its state folder `.anjir2/`, its module path `github.com/mfh7/anjir/v2` and its repository `mfh7/anjir`.
- anjir2 was bootstrapped with rig (https://github.com/zanuartri/herdr-rig, by Zanuar Tri Romadon, MIT License) and took ideas from it, such as the harness table as data, one worktree and branch per ticket, squash landing and the first board layout; anjir2 is a new build and contains no rig code.

### Not in it
- A Homebrew tap (no tap repository exists yet).
- Production testing on Linux. Each release ships Linux binaries (amd64 and arm64), but no Linux or VPS run with herdr has been tested in production yet.

## M3 (2026-11-12), accepted at 30b82c3 (tag v0.0.4)
- `anjir2 install` now writes three skills, `anjir2-manager`, `anjir2-code-writer` and `anjir2-code-reviewer`, one per wired seat, from embedded markdown in `assets/skills/`; the spec-writer and the plan-writer have no skill (the flow calls them);
- the spec tier is usable from the command line: `--tier spec` or `--facts multi-session`, one shared spec-writer lane (`seat.spec-writer.harness|model|effort`; a different spec harness must set its own model; the plan-writer's lane keys are refused in M3 while `seat.plan-writer.actor` is accepted) and the reviewer lane resolved up front, children on the ordinary code-writer and code-reviewer lanes, no resume of a spec parent (M3);
- `internal/decide`: the Decider interface, the Rules adapter, a Chain that fails closed (a model decider acts only on a question marked Reversible; delete, install, push and merge always go to the user), the openai_compat adapter (kenari, imajev: same adapter, config only), `[[deciders]]` and `decide_threshold` in .anjir/project.toml (the threshold applies only to a typed probability; no built-in model decider, no network by default);
- `anjir2 serve [--port N]` serves the read-only API of `internal/api` on 127.0.0.1 (default port 8787), and `api/openapi.yaml` documents its three GET routes, their schemas and their errors;
- `internal/watchdog`: a pure rules table for every row of design section 7;
- `internal/herdr`: the events.subscribe client (per pane subscriptions, reconnect, stream.resumed);
- the watchdog observer in internal/app (builds the table's input from the ledger, herdr and the report inbox);
- the stall guard no longer borrows the writer's session files to judge a reviewer (root cause of the false stalls of T-36 and T-42).
- `anjir2 resume T-n`: picks up a task whose client died while its writer pane lived (writer stage only; everything else refused, nothing relaunched, worktree kept); a pane left as an empty shell after a herdr restart gets a refusal that names the two manual steps; ledger migration to version 4 (tasks.request, worktree, client_pid);
- `anjir2 watchdog [--once --interval --dry-run --idle-exit]`: deterministic rules table plus the decide chain; setting `watchdog` = off|dry-run|on, a run starts it by itself;
- the gate log: the gate output is kept for the task;
- test isolation guards (tests and scripts can no longer reach the real ledger or herdr).
  - Acceptance (2026-11-12, scratch repo outside this repo, real agents and panes):
    - D1: `kill -9` of the `anjir2 run` client while the writer pane lived, then `anjir2 resume`: reattached to the same pane, one writer run, one squash commit;
    - D2: `stall_after_minutes = 2` with a silent command: the guard interrupted at 2m0s, no action before;
    - D3: client and agent both killed, pane left as an empty shell: resume refused with the two-step text, one escalate row, worktree intact; after `pi --continue` and the prompt `continue`, resume landed;
    - spec tier: first attempt failed because the model wrote the `blocks` edge backwards (fixed by T-82, a concrete example in the plan-writer prompt); the second attempt ran min3 then span in order, both landed, tests passed.
  - Known limits:
    - the stall guard of the flow records its event with kind `watchdog`, which is misleading: that line comes from the flow guard (always live), not from the watchdog;
    - the watchdog is still in dry-run: no action row has been proven live yet, only a correct checkpoint row;
    - while the watchdog runs in dry-run, the stall guard of a REVIEWER wait is still off in production (no source of the reviewer's own activity), so a hung reviewer is only logged and ends at worker_timeout_minutes;
    - a stalled run escalates at once because the production loop does not fill RosterLeft, UserQuestions and Rules yet;
    - a spec-writer may prefix ticket scope paths with the package name (seen once: `accept/min3.go`); the gate still passes because scope and files agree;
    - no automatic relaunch after a lost agent (M3 is the manual two-step recovery); the API has no auth, no pagination and listens on 127.0.0.1 only.

## M2 (2026-11-09 to 2026-11-10), accepted at 3630a1c (after tag v0.0.3)
- `tier`, the reviewed tier (reviewer must differ from the worker, one fix, verdict line), `quota` (configured command, lane skip), `usage` (tokens per run from session files), complete end summary with stored diffstat.
- `run` flags: `--facts`, `--tier`, `--scope`, `--test-cmd`, reviewer lane flags; roster lanes with quota check.
- `flow` detects an agent that never started, commits the worker's changes, refuses a reviewer that changes the worktree, enforces the path scope.
- `herdr`: automatic pane rebalance, worker column that keeps the manager width.
- `run --test-cmd`, reports through a quoted heredoc on stdin, long reports keep head and tail, the orchestrator hides its task text from `pkill -f`, SIGTERM stops a run cleanly, stall guard.
- Reviewed tier: one verification of the fix by the reviewer; `keep_panes` and `anjir2 clean`; reviewers are told the base may have moved.
- Acceptance met in attempt 11: hidden 29/29, UI 5/5, 8 min 4 s, about 2.64 M tokens, a clean change in an outside repo.
- The `tally` benchmark: quality met in the measurement (hidden 29/29, UI 5/5), time and tokens outside the band, clean runs in attempts 8 and 9; attempt 9 (glm-5.3-flash low workers, gpt-6.1-sol reviewers): hidden 29/29, UI 4/5, 6 min 19 s, about 1.77 M tokens, below run 6. The measurement was made on 2026-11-09. Open: UI 5/5 and the outside-repo item.

## v0.0.2 - M1 (2026-11-09)
- One-shot tier end to end: `anjir2 init`, `run`, `show`, `ls`, `report`, `set`, `get`, `version`.
- Packages: `config`, `ledger`, `gitx`, `herdr` (with automatic pane rebalance), `harness`, `report`, `flow`, `app`.
- `flow` detects an agent that never started (one relaunch, then escalate), commits the worker's changes before testing, one fix round, no loops.
- Accepted with a real agent in a scratch repo and in a clone of the `tally` benchmark base.
- Mutation baseline and per-model summary were measured.

## v0.0.1 - M0 (2026-11-09)
- Go module `github.com/mfh7/anjir2`, package tree, dependency-direction test, CI, `.anjir/project.toml`.
- Go build cost measured on 2026-11-09.
