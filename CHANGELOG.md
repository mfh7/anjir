# Changelog

## v2.0.0: first public release (date set when tagged)
- AnjiR! orchestrates coding agents (Claude Code, pi, opencode, codex, omp) in herdr panes for any git repository.
- seats: project-manager, code-writer, code-reviewer, spec-writer and plan-writer; actors; roster lanes chosen by quota.
- tiers: one-shot; reviewed (one read-only review, one fix, one verification of that fix); spec (a multi-session build of up to 12 tickets).
- one ticket, one worktree and branch, one squash commit on the base branch with the ticket id; the project's test command gates every landing.
- watchdog with a rules table and optional model deciders; a stall guard; a disk guard; `anjir2 resume` after a lost client.
- `anjir2 board`, a terminal board read from the ledger; `anjir2 serve`, a read-only JSON API on 127.0.0.1.
- decisions (`anjir2 decision add` and `ls`), occupancy (`anjir2 occupancy`), and the architect seat with its event feed.
- manager and architect refresh (handoff, `/clear`, one continue prompt), with an input-line guard.
- `anjir2 install` writes the skills of each harness; `scripts/install.sh` installs a release and checks its SHA256.
- names: AnjiR! branding; binary `anjir2`; state folder `.anjir2/`; module path `github.com/mfh7/anjir/v2`; repository `mfh7/anjir`.
- credit: anjir2 was bootstrapped with rig (https://github.com/zanuartri/herdr-rig, by Zanuar Tri Romadon, MIT License) and took ideas from it, such as the harness table as data, one worktree and branch per ticket, squash landing and the first board layout; anjir2 is a new build and contains no rig code.
- quality: gremlins mutation runs on report, ledger, config, gitx, harness, proc and flow; the survivors went to test tickets S5 to S9, with the counts in docs/release.md (section A). The mutation runs were made on 2026-11-13 and 2026-11-14.
- `anjir2 init` finds the harnesses on PATH and proposes the writer and reviewer lanes, with a yes or no question for each seat.
- A reviewed or spec run is refused when its reviewer runs the same model as its writer. The refusal names the settings to change.
- `anjir2 install` offers the humanizer and antislop plugins through each harness's own installer, one yes or no question each. Nothing installs without a yes. Claude and pi get both plugins; codex gets antislop only.
- The harness override file is `~/.config/anjir2/harnesses.toml`.
- `anjir2 install` writes the Claude skills to the repository's `claude.home` when it is set, else to `~/.claude`, and names that profile on its first output line. It does not follow a `CLAUDE_CONFIG_DIR` inherited from the shell; it warns about one and prints how to start each seat session with the right profile.
- `anjir2 install claude` offers to add the SessionStart hook, which the refresh after `/clear` needs, to the profile's `settings.json`. It shows the hook and asks yes or no; only a yes writes it, merged into the existing file. Otherwise it prints the snippet to add by hand.
- `anjir2 install pi` offers the Pi delivery receiver, one file in `~/.pi/agent/extensions/`, and writes it only on a yes. With it, `anjir2 say` reaches a Pi seat directly on a private socket in `~/.anjir2/pi`, with no environment variable to set.
- `anjir2 run` refuses at launch a `--scope` entry that lies inside another write seat's paths, and the error names the seat to use.
- `anjir2 install` ends with two read-only notes. One says how to accept Claude's bypass mode once per profile, when the profile's `settings.json` has not recorded it yet. The other says, for claude and pi, whether herdr's agent integration is installed, and prints the `herdr integration install` command when it is not.
- When herdr reports a Claude or Pi seat pane with no session, `anjir2 say` falls back to the inbox and its reason names the cure: install herdr's integration for that agent, then restart the session in the seat's pane.
- `anjir2 run` labels the manager pane `<repo folder name> manager`, and `anjir2 set architect.pane` labels the architect pane `<repo folder name> architect`, when the pane belongs to the repository.
- The manager skill no longer contradicts itself about waiting.
- docs/seats.md says which harness and model to choose for each seat, and why a reviewer needs a different model from the writer.
- `anjir2 board` shows a one-line seat strip, the open tasks as a grid of the six stages write, test, review, fix, verify and land (each task's current stage by name when the pane is narrow), and one landed line and one ledger line, in place of the team rows, the grouped task lists, the done and closed rows and the activity feed.
- apply mode: `[land] mode = "apply"` in `.anjir2/project.toml` (default `"squash"`) leaves each verified task uncommitted for the repository's own tool to commit and push. A run starts on a dirty main checkout, the checkout guard watches only the task's own paths, the prompts name the repository's rule files (`CLAUDE.md`, `AGENTS.md`, `CONTRIBUTING.md`, `.github/CONTRIBUTING.md`), and `anjir2 push` refuses.
- apply mode: a task that passed its last check ends `ready` (`ready: verified <sha>, waits for a clean checkout`) with its worktree and branch kept, and the manager gets `anjir2: <id> ready (<tier>): <title>. It applies on a clean main checkout: anjir2 continue <id>`. `anjir2 clean` skips a ready task; `anjir2 close` and `anjir2 wait` accept one.
- apply mode: `anjir2 continue <id>` on a ready task takes the repository's apply lock, needs a clean main checkout, re-tests the change when the head is not the task's fork, writes it with `git apply` into the working tree only, checks the result against the tested tree, and records `applied <id> onto <branch> at <short head>: <n> files, not committed`. `--dry-run` prints the plan. An apply cut off while the checkout is dirty is refused with the two ways out.
- apply mode: the watchdog applies the oldest ready task when no apply holds the lock and the main checkout is clean, retries a silent start after 5 minutes, writes `would apply <id> [dry-run]` in dry-run mode, logs the detached continue to `~/.anjir2/logs/apply-<hash>/<id>.log`, and stays up while a ready task waits. Its idle nudges name the tasks that are ready to apply.
- apply mode limit: a path in the task's change that the main checkout's ignore rules match is written but not compared, so the task stops with `the applied tree differs from the tested tree; the applied files stay in the main checkout`.
- `anjir2 init` writes anjir2's paths to `<git common dir>/info/exclude` instead of `.gitignore`, and `.anjir2/project.toml` too while git does not track it, so nothing must be committed before the first run.
- odd output on run panes: the watchdog marks degenerate output, a cycling screen and a screen frozen behind a timer (`odd-output <pane> <O>: <what> [run:<id>]`); the flow interrupts the agent once and asks it to continue, and a second odd stretch or stall in the same wait stops the task with cause outside.
- odd output on the manager and architect panes: one `notify_cmd` run and one row per sighting (`odd-output <pane> <O>: <what> in the <seat> pane; <outcome>`), and an Escape for degenerate or cycling output only when the input line is empty, the seat is not held for a refresh and the watchdog is not in dry-run mode. A seat is never stopped.
- `anjir2 stop T-n --outside "<reason>"` stops a task for a reason that is not the work's fault, with cause outside, so `anjir2 continue` can pick it up; a stall stop after a provider error is also recorded as outside.
- not in it: a Homebrew tap (no tap repository exists yet); a Linux or VPS run with herdr (not tested in production).

## Unreleased (2026-11-29)

- Each tier starts with a read-only brief round. `brief-reviewer` supplies its lane. A blocking verdict stops the task before the writer starts; `--brief-fixed` launches the corrected brief without repeating the round.
- `doc-writer` and `doc-reviewer` use separate built-in lane orders when they have no lane of their own. The project's writer and reviewer roles use the roster.
- Lane flags for seats outside the project's writer and reviewer roles require a decision that names the seat as well as the flag values.
- `anjir2 set seat.<seat>.harness` without a value opens a pick list of known harnesses, with installed ones and their versions first.
- `anjir2 init` offers harness and model pick lists for unset writer and reviewer seats in a terminal. Esc skips the seat. When init asks for a missing test command, Esc cancels init before anything is written.
- `anjir2 set` refuses unknown keys. `anjir2 unset` removes stored settings, including keys that `set` refuses, except locks and live claims.
- `anjir2 set roster` lets you reorder, add or drop `[[roster]]` entries from a terminal. Esc leaves the file unchanged.
- `anjir2 decision add --task T-n` can record how to proceed with a stopped task. The board lists it with the running tasks while the route is its latest event.
- A model's `quota_ask` takes precedence over the top-level setting. Both accept `0` to skip the low-quota question.
- The `[size]` table sets task and package line limits. Pass a decision with a yes answer to `--size-ok` to let one task exceed the task limit.
- `anjir2 brief check --review` checks a brief file, then runs `--brief-only` if the checks pass. That run records the result without starting a writer.

## Unreleased (2026-11-28): user rules, manager edit guard, install skip, model pick list, board names the seats at work
- `anjir2 rule` manages rules in `~/.anjir2/rules.toml` and keeps their history in `~/.anjir2/user.db`. A repository can override a rule by ID unless you lock it. Agents get the rules for their seats.
- The Claude Code guard blocks the manager's question menu while work runs or a timed wait is active. It blocks the manager's file-editing tools inside the repository and its Git worktrees even when idle. Both per-call hooks return before running Git outside herdr.
- `anjir2 install` without a harness name skips skill writes for a harness with a refused target and carries on with the rest. If you name a harness or use `--dest`, a refusal stops the run before it writes anything.
- `anjir2 set seat.<seat>.model` without a value opens a model pick list in a terminal. You can filter the list or enter a name of your own. Without a terminal the command prints the choices and usage without saving anything.
- The board's `now` box lists what the manager or architect is doing when there is activity to show. In a short pane, the board opens with `needs you` as the first box when something requires your attention.

## Unreleased (2026-11-24): built-in quota readers
- Launches use built-in quota readers by default when no project `quota_cmd` is set; a per-user `cmd` can override lane reads.
- Kenari and z.ai use pi's configured keys, ChatGPT uses Codex or pi OAuth, and Claude uses its profile login. A failed ChatGPT read with Codex credentials can use a stale rollout for launch.
- `~/.anjir2/quota.toml` supplies per-user provider and harness credential overrides, replacing each pair's built-in source.
- A Claude writer's `claude-home` selects its quota profile; unbound reads can list that home and the default with `config_dirs`.
- The Claude profile check caches definite verdicts for 6 hours and can retain a stale unusable verdict on refresh failure. An unusable profile reads as 0 percent and its machine rows are omitted; the separate cache does not write the login.
- `anjir2 quota` and `anjir2 quota --machine` show built-in and per-user credential readings without a repository.
- Model `quota_ask` defaults to 10 percent; below it, fallback precedes an explicit user yes through `--quota-ok D-n` and, when needed, `--quota-yes`. Zero quota cannot be overridden. The old `quota_threshold` is refused.

## Unreleased (2026-11-21): board look
- the seat strip under the header is `seats` and one `<marker> <seat>` entry per member: `●` working, `○` idle or waiting on a background job, `✓` done, `✗` gone or no agent, `!` blocked, `?` any other state; members with the same seat, state, API error and job fold into `<seat> ×<n>`; a manager or architect with an open API error gets `api error: <label>`, and one waiting on a background job `(bg: <job>)`; a narrow strip drops the jobs, then uses `mgr`, `arch`, `writer` and `reviewer`, then the markers alone, then whole entries from the end with `…`;
- the tasks form a grid with the columns task, title, tier (`one-shot`, `reviewed` or `spec`), write, test, review, fix, verify, land and time; a stage cell is `✓` done, `▸` active, `✗` failed or a blocking review, `·` waiting, `-` where the tier has no such stage; a spec task's stage columns hold one text of its stages;
- when the pane is too narrow for the grid's columns and a 20-cell title, and in every compact frame, each task is one row `<id> <symbol> <stage>  <title>  <time>`, with the current stage: the active one, else the failed one, else the next waiting one, else the last; there are no single-letter stage columns;
- under each task a `└` row shows `stopped: <reason>`, `api-block: <line>`, or the seat, actor, agent and model and `writing`, `<stage> running`, `<stage> failed` or `waits for <stage>`; the manager and architect models are no longer on the board (`anjir2 status` shows them);
- an idle board shows its three newest finished tasks as dimmed rows with no `└` row, in both layouts;
- the landed line, `landed  <id> · …` and `closed  <id> · …`, holds up to five done tasks newest first and the closed tasks when one is among the five newest finished ones, whole ids as fit, without the ids an idle board shows; it replaces the DONE and CLOSED rows;
- the ledger line, full layout only, holds the newest events of all tasks as `<HH:MM> <task> <kind>`, or `ledger  no events yet`; it replaces the ACTIVITY feed;
- the full layout is above 16 rows, the compact one at 16 or fewer, with no blank lines and no ledger line; a compact list that does not fit drops the `└` rows of the lowest task ids first, then scrolls; the stale watchdog line goes right above the first task row when a task waits for the user; only task rows can be selected, not the landed ids.

## Unreleased (2026-11-19): install profile, SessionStart hook, Pi delivery and scope check
- `anjir2 install` picks the Claude profile from the repository's `claude.home`, else `~/.claude`, and prints `Claude profile: <dir> (claude.home)` or `Claude profile: <dir> (default)` first; an inherited `CLAUDE_CONFIG_DIR` is not followed; when a bare `claude` in this shell would use another profile, the next line says `Start each seat session with: CLAUDE_CONFIG_DIR=<dir> claude`, as a warning for an inherited variable;
- `anjir2 install claude` offers the SessionStart hook after the plugin offers (not with `--dest` or `--print-hooks`): at a terminal it prints the group and the target `settings.json` and asks `[y/N]`; on `y` it appends the group to `hooks.SessionStart`, keeps every other key with an equal JSON value, writes the file atomically with its mode kept (a new file gets 0600) and follows a symlink; a file that is not JSON, or whose top level is null or not an object, is refused;
- on no, an empty answer, EOF, no terminal, `--dry-run` or a failed merge it leaves `settings.json` unchanged (the skills are still written, except with `--dry-run`) and prints the snippet to add by hand; a hook already present prints `already in <file>: skipped`; there is no flag that answers yes;
- `anjir2 install claude --print-hooks` prints the SessionStart hook only; there is no Stop hook any more, and `anjir2 event manager-turn` forwards nothing and exits 0, so a Stop hook added earlier does not fail;
- the refresh warning for a missing hook says to run `anjir2 install claude` in a terminal and answer y, or to add the `--print-hooks` snippet by hand.
- `anjir2 install pi` prints `Pi profile: <dir> (default)` (always `<home>/.pi/agent`; an inherited `PI_CODING_AGENT_DIR` is not followed, and a different one prints a warning that ends with `Start each Pi seat session with: PI_CODING_AGENT_DIR=<dir> pi`), then shows the receiver file `extensions/anjir2-delivery.ts` with its size and sha256 and asks `[y/N]`; only `y` writes it (mode 0644), a same file prints `already in <file>: skipped`, a different one gets a replace question; no, an empty answer, EOF, no terminal or `--dry-run` writes no receiver; the step is skipped with `--dest` and when install does not plan pi (not named, or a bare install with no `~/.pi/agent` folder);
- the Pi socket folder is `ANJIR2_PI_SOCKET_DIR` when set, else `<home>/.anjir2/pi`; the receiver listens only in a TUI Pi session inside a herdr pane and creates only the default folder (mode 0700); the sender never creates it; a missing default folder or endpoint makes `anjir2 say` print the cure ``(install the receiver with `anjir2 install pi`, then restart the pi session in the <seat> pane)``, a missing folder named by the variable does not; unix only;
- `anjir2 run` refuses a `--scope` entry inside another write seat's paths before a worktree exists: `scope: <path> belongs to the <seat> seat; this run is in the <seat> seat. Drop it from --scope and give that change to a ticket of the <seat> seat (--seat <seat>)`.
- `anjir2 install` prints, after the hook offer, `note: anjir2 starts Claude workers with --dangerously-skip-permissions. Claude asks once per profile to accept that mode, and a worker pane waits on that question. Accept it before your first run: <prefix>claude --dangerously-skip-permissions, answer 'Yes, I accept', then /exit.` when the target profile's `settings.json` lacks `"skipDangerousModePermissionPrompt": true` (a missing file counts as lacking it); nothing when the key is there; `note: Claude bypass-mode acceptance not checked (<file>: <err>)` for a file that cannot be read or is not a JSON object; skipped with `--dest` and when no Claude step is planned; it writes nothing;
- after the Pi receiver offer, `anjir2 install` runs `herdr integration status` once and prints, per planned claude or pi, `herdr integration: <h> ok`, `herdr integration: <h> is not installed in <profile>; anjir2 say reaches a <h> seat directly only with it. Run: <prefix>herdr integration install <h>, then restart the <h> seat sessions.`, or `herdr integration: <h> <state> (not checked)` for any other state; a harness with no status line prints nothing; `herdr integration: not checked (dry-run)`, `not checked (herdr not found)` or `not checked (<err>)` when the check cannot run; skipped with `--dest` and when neither claude nor pi is planned; it installs nothing;
- `anjir2 say` adds ``(run `herdr integration install claude`, then restart the claude session in the <seat> pane)`` to its `why not native:` reason when herdr reports a Claude pane with no session id, and ``(run `herdr integration install pi`, then restart the pi session in the <seat> pane)`` when herdr reports a Pi pane with no session file (the Pi case is not yet seen on a live pane);
- `anjir2 run` labels the manager pane `<repo base> manager` after it stores `manager.pane`, and `anjir2 set architect.pane <id>` labels the architect pane `<repo base> architect`, both only for a pane of the repository; an empty value and a pane of another repository get no label; a failed rename prints `anjir2: manager pane not labelled: <err>` or `anjir2: architect pane not labelled: <err>` and changes nothing else.

## Unreleased (2026-11-13): pane owner check, scratch and disk guard, watchdog nudges
- structure (architect decision D-9): the architect watcher is `internal/architect`, the context refresher is
  `internal/refresher` and the watchdog loop is `internal/watchdog/loop`; `internal/app` keeps the wiring and the
  small commands; the loop sits above `internal/watchdog`, so `watchdog` must not import it (the levels are
  `dependencyLevels` in `internal/depcheck/depcheck_test.go`: `watchdog/loop` 4, `watchdog` 3);
- the manager nudge with no open task (row f, architect decisions D-10 and D-14): one nudge per finished task, for the
  task with the HIGHEST number (T-100 is newer than T-99, not the latest finish); a finished task is `done`, `closed`
  or `stopped`; its id is the ledger setting `manager.nudged-after`; the nudge waits 60 seconds after the manager
  starts waiting for input (`managerFinishedWait`), or the full stall bound when the manager has a background job this
  tick (`ManagerBackground`, from the process tree; see the seat background jobs below); it never escalates;
- the manager nudge with open tasks (row f, architect decision D-18): the idle time runs from the LATER of the idle
  start and `LastRunLive` (the last tick with a live run; at watchdog start, the start time), so the gap between two
  runs of one flow is not idle time; known deviation: the nudge COUNT is still taken from the idle start, so a dead
  flow whose manager was nudged earlier in that idle episode escalates at twice the stall bound from `LastRunLive`,
  with no fresh nudge;
- the board TEAM (B7, architect decision D-13): a member shows its ACTOR name when exactly one `[[actors]]` entry in
  `.anjir/project.toml` has its model (an exact match, for example `claude-opus-5-5`), and its model otherwise; the
  manager and architect models are the settings `seat.manager.observed-model` and `seat.architect.observed-model`,
  which the watchdog writes on each tick from the last usage record of the seat transcript (`ctxmeter.LastModel`),
  whatever the refresh switch says; an unreadable transcript leaves the old value, and a value is written only when it
  changes (O2);
- the pane owner check (architect decision D-11): every Prompt, Notify, SendKeys, Interrupt and RunCommand through
  `herdr.Owned` first checks that the pane's cwd (the `foreground_cwd` field of `herdr pane get`, the agent's directory,
  or `cwd` when that is empty) resolves to the same main worktree as the repository (`gitx.MainWorktree`); no match or an
  unreadable cwd types nothing, returns an error and gives one warning per pane and repo per process; `NewBoardPane`
  checks the pane it splits from and the new pane, and
  `anjir2 run` stores `manager.pane` only when its own pane passes; reads are not checked;
- pane labels (architect decision D-12, L1): task panes are labelled `<task id> <seat>` (for example `T-160
  code-writer`), the board pane `board`, set with `herdr pane rename` right after the pane is created; a failed rename
  is one warning and never fails a launch; the manager and architect panes are not labelled by anjir2;
- scratch folders (architect decision D-17, T-166, T-169): the flow creates `<temp dir>/anjir2-<repo key>/T-n` for
  each task and starts the writer, the reviewer, the spec-writer and the plan-writer with `TMPDIR` set to it; `T-n` is
  removed when the task ends (done after landing, stopped once its escalate row is written, closed by `anjir2 close`),
  and `anjir2 clean` removes the leftovers of finished tasks; the removal refuses any path that is not strictly under
  the resolved temp dir with the task id as its name; the empty parent `anjir2-<key>` stays on purpose; tests that
  reach the scratch use their own temp dir (`testenv.TempDir`), and `testenv.Env` passes the real GOCACHE and
  GOMODCACHE;
- the disk guard (architect decision D-17): `min_free_disk_gb` in `.anjir/project.toml` (default 5 GiB; 0 turns it
  off; 0 to 1000); `anjir2 run` refuses to start below it and names the worktrees dir and TMPDIR with their free
  space; the watchdog sends the manager ONE notice per low episode and ONE escalate once the episode has lasted the
  stall bound;
- `internal/proc` (one `ps` call, the process tree, the CPU time of a subtree) and `herdr.Client.ProcessInfo` (the
  shell pid and the foreground processes of a pane) are read-only building blocks (O1, D-16); the seat observer uses
  them for the seat background jobs below;
- the test event line of a failing gate stays within 200 runes; the command text is cut first, so a test must not
  depend on the length of the temp path (T-172);
- the foreground cwd (D-19, T-175): `herdr.PaneSession` takes the agent's directory from `foreground_cwd` of `pane get`
  (falling back to `cwd`), so the owner check and the transcript readers see where the agent runs; the raw shell value
  is `ShellCwd`;
- the seat background jobs (O3 and O3b, architect decision D-16, D-15): each tick, for the manager and architect panes
  that run claude and wait for input, the watchdog finds the background jobs below the claude process (its descendants
  whose command holds `/shell-snapshots/`, from at most one `ps` call); it records `seat.<seat>.background` for the
  board, and the manager's job count feeds row f; a job whose CPU shows no progress for 30 minutes gets ONE notice typed
  into its seat pane through the input-line guard, and 30 minutes after that, if still no progress, ONE escalate: a line
  to the manager pane and one taskless escalate row; a job is the same across ticks while its pid and start time match
  (within 2 seconds);
- permission prompts (P1, T-179): a blocked pane whose dialog holds `Do you want to proceed?` is a tool
  permission prompt of its own kind, `permission`; the watchdog never answers it; while `automatically block this
  request in` is on screen it does nothing, because the harness blocks the request by itself; otherwise it escalates
  once, with the command line cut to 120 runes;
- the scratch rule in the prompts (D-20, T-178): the worker, reviewer, verify, spec and plan prompts of the flow
  say that `$TMPDIR` is the task's scratch folder, where copies are kept and nothing is deleted (`scratchRule`,
  `internal/flow/prompts.go`); the fix and stall prompts, which go to the same live session, do not repeat it;
- the input-line guard in one package (G1, T-181): `internal/inputline` (`inputline.Clear`, level 1, standard library
  only) decides whether text may be typed into a pane without joining a draft; the refresher and the watchdog's job
  notices (`loop.InputClear`) both call it; the behaviour is unchanged;
- the board shows `waiting (bg)` (compact `wait(bg)`, B8, T-180) for a manager or architect that herdr reports as `idle`
  or `done` while its `seat.<seat>.background` is within 60 seconds; the board only reads the ledger;
- follow-ups (F5, T-182): the disk guard keeps an active episode until the free space is at least the floor plus 1 GiB;
  `anjir2 resume` runs the free-space check first; `NewBoardPane` closes the new pane when the owner check refuses it;
  the spec and plan prompts carry the scratch rule;

## Unreleased (2026-11-12): structure and refresh fixes
- the board is three packages (structure S1 and S2, architect decision D-5), with the same frames and keys:
  `internal/term` holds the raw mode, the key parser (`term.ReadKeys`) and the terminal size and imports nothing of this
  module; `internal/board` keeps the model (`Snapshot`, `Load`, `LoadWith`, stages, status, team, liveness);
  `internal/board/view` holds the frames, the detail state and the live loop (`view.Run`, `view.RunWith`,
  `view.RunWithDetail`, `view.Once`, `view.OnceWith`, `view.DetailFunc`); `cmd/anjir2` calls `view` for the live board
  and for `--once`; the dependencies are `view` -> `board` -> `ledger` and `config`, and `view` -> `term`;
- the refresher, its peer notice and the watchdog's manager-idle check (`internal/app/watch_observe.go`) treat herdr
  status `done` like `idle`, through `herdr.WaitsForInput` (architect decision D-6): herdr reports `done` for a turn
  that finished in a pane that is not focused, so an unfocused seat was never acted on; the worker rules are unchanged;
- a handoff is stale when the session took a user prompt after `handoff.<seat>.at` (architect decision D-7): before it
  types `/clear`, the refresher reads the time of the last real user prompt in the transcript
  (`ctxmeter.LastUserPrompt`: a user record that is not a sidechain and not meta, whose content is a non-empty string or
  holds at least one text block; a tool result is not a prompt); if that prompt is later than the handoff, no `/clear`
  is typed and ONE new wrap request is sent (state `wrap-requested`, since = now), and the stuck state works the same
  way; if the transcript cannot be read, nothing is typed and the watchdog gets one warning per seat and text:
  `refresh: cannot check the <seat> seat transcript for new input: <error>`;
- after a `/clear` the refresher sends ONE continue prompt (architect decision D-8): when the state is `cleared`,
  `refresh.<seat>.confirmed` is at or after `refresh.<seat>.since`, the pane waits for input and the input-line guard
  passes, it types the constant `continueText` (`internal/app/refresh.go`),
  `anjir2: this session was cleared and your handoff was loaded; say in one line that you continued from it, then go on with the next step.`,
  and it stores `refresh.<seat>.resumed` = the `/clear` time only after the prompt was typed; a failed send is retried
  on the next tick; a restarted watchdog does not send it twice for one `/clear`; a later `/clear` gets its own prompt;
  without confirmation no prompt is typed; the 30 minute cooldown does not delay it; the kept settings per seat are now
  `refresh.<seat>.state`, `since`, `confirmed`, `blocked-since` and `resumed`; in memory stay the idle clock and the
  other once-only flags (warnings, the not-confirmed notice, the busy-line notification), and the continue prompt's mark
  is in the ledger;

## Unreleased (2026-11-12): more than one project
- the default worktrees directory is unique per repository (M1, M1b): `DefaultWorktreesDir`
  (`internal/config/worktrees.go`) gives `~/.anjir/worktrees/<base>-<h>`, where `<base>` is the last element of the
  repository root after symlinks are resolved and `<h>` the first 8 hex digits of the sha256 of that path (when the root
  cannot be resolved, the cleaned absolute path is used for both); two repositories with the same folder name get
  different folders, and a symlink to a repository gets the folder of the real path; an explicit `worktrees_dir` in
  `.anjir/project.toml` still wins, with `~` expanded;
- no migration: worktrees under the old default `~/.anjir/worktrees/<repo>` stay where they are; anjir2 neither reads
  nor deletes that folder, so a repository that used the old default gets a new, empty folder for new tasks;
- `anjir2 serve` on a taken port (M2): the default port 8787 and `--port N` are unchanged (0 picks a free one); when the
  port is in use the command fails with one line,
  `anjir2: port N is in use (another anjir2 serve?); use --port M, or --port 0 for a free one` (M is N+1, N-1 at 65535),
  and any other listen error keeps its text; two projects that serve at once need different ports, for example
  `--port 8788` or `--port 0` for the second one;

## Unreleased (2026-11-12): refresh of the manager and architect sessions
- `anjir2 handoff write --seat manager|architect` reads the handoff from stdin (at most 16 KiB; a longer input or a blank text is an error; trailing whitespace is dropped) and stores it in the settings `handoff.<seat>` and `handoff.<seat>.at`; `anjir2 handoff show --seat manager|architect` prints the stored text exactly, opens the ledger read-only and fails with `no handoff stored for <seat>`; no schema change;
- the manager and architect skills have a section "When your context fills up": write the handoff when anjir2 asks, then do nothing else; after the clear, read what anjir2 injected;
- `anjir2 event session-start`, the Claude Code SessionStart hook command: only in the seat's pane (HERDR_PANE_ID equals `manager.pane` or `architect.pane`) it prints the seat context: the handoff (or `HANDOFF: none stored`), the decisions (cut after 32 KiB), the open tickets (at most 50, titles cut to 80 runes) and the skill to continue with; for source `clear` it records `refresh.<seat>.confirmed`; in any other pane, outside a repository or without a ledger file it prints nothing and creates nothing; it always exits 0;
- `anjir2 install claude --print-hooks` prints two hooks, Stop (`event manager-turn`) and SessionStart (matcher `clear|compact|startup|resume`, `event session-start`), and writes nothing; the user adds them by hand (anjir2 never writes a hook); `install.HasSessionStartHook` reads the Claude home's `settings.json` read-only and reports whether the SessionStart hook is there;
- `internal/ctxmeter` measures a session's context from its transcript (the last qualifying assistant record: input, cache-creation and cache-read tokens; the window table holds only `claude-opus-5-5`, 1,000,000 tokens, or the override); `herdr` gains `PaneSession` (read-only `pane get`) and the ANSI screen read;
- the refresher, in the watchdog tick in every mode including dry-run, for the manager and architect seats: at the gate (`refresh.gate`, 25 percent by default) it sends ONE wrap request; it types `/clear` once a handoff newer than the request is stored and the pane is idle; without the hook confirming 60 seconds after the `/clear` it sends one notice to the other seat (only when that pane is idle and its input line is free) and one desktop notification; with no handoff within 10 minutes the seat is stuck, and no `/clear` is sent without a handoff; 30 minute cooldown after a `/clear`;
- the input-line guard: nothing is typed into a pane unless its input line is empty or holds only dim text; a user's draft blocks the refresh, and after 10 minutes the user gets one desktop notification (`anjir2: <seat> input line is busy`); the refresher never clears a line;
- settings `refresh` (on or off, default on), `refresh.gate` (5 to 90, else 25), `refresh.window` (tokens; the window of
  both seats, in place of the table window), `refresh.manager.window` and `refresh.architect.window` (tokens; a seat's
  own window, in place of `refresh.window` for that seat; an invalid value is ignored) and `claude.home` (default
  `CLAUDE_CONFIG_DIR`, else `~/.claude`); kept per seat: `refresh.<seat>.state`, `refresh.<seat>.since`,
  `refresh.<seat>.confirmed` and `refresh.<seat>.blocked-since`;
- limits: the idle clock and the once-only flags live in memory, so a restarted watchdog starts again; the refresh acts in dry-run too; `/clear` is typed as a prompt, so the refresh requires an idle pane;
- not built: automatic installation of the hook; `/compact`; refresh of worker sessions; measuring Pi, Codex or other non-Claude sessions; a window for any model other than `claude-opus-5-5`.

## Unreleased (2026-11-12): architect seat
- the built-in seat `architect` and the skill `anjir2-architect` (`anjir2 install` writes four skills); the user starts the architect session in its own herdr pane, and no flow code launches it;
- settings `architect.pane` (set with `anjir2 set architect.pane <id>`; a value with whitespace is refused, an empty value clears it), `architect.cursor` and `architect.down` (kept by anjir2);
- the event feed: the run process feeds the pane every 3 seconds and once more when the run ends, and the watchdog tick feeds in every mode including dry-run; the first use sets the cursor to the newest event, so no history is replayed; kinds pushed: report, merge, escalate, close, verdict, watchdog, and test lines that start with "fail"; a long line goes as numbered parts of at most 600 runes; a failed send keeps the cursor; `--no-notify` stops the run process's feed, and the watchdog tick is not affected by the flag;
- a dead architect pane (gone or no agent) gives the manager pane one notice and the user one herdr notification (title "anjir2: architect pane is down") per outage; the feed is skipped while the pane is down;
- `anjir2 event manager-turn`, the Claude Code Stop hook command: it forwards "manager turn: <first 500 runes>" to the architect pane only when `HERDR_PANE_ID` equals the ledger setting `manager.pane`; it writes no ledger row and always exits 0; `anjir2 install claude --print-hooks` prints the hook snippet and writes nothing (anjir2 never writes a hook into a Claude profile);
- `anjir2 say --to manager|architect [--from NAME] TEXT...` (TEXT may be `-` for stdin, at most 8 KiB): checks the target pane is alive, sends numbered parts and prints `sent N part(s) to <target>`; that is acceptance by herdr, not proof of reading; if the pane dies after the last part, the error says all parts were accepted and not to resend;
- ledger schema v5 adds the table `decisions`; `anjir2 decision add "<question>" "<answer>" --by user|architect [--why "..."]` and `anjir2 decision ls [--json]`; limits are 500, 2000 and 1000 runes for the question, answer and why; a read-only open does not migrate an older ledger and shows no decisions; the next write open migrates it;
- the manager skill section "Ask the architect first": the manager asks with `anjir2 say --to architect --from manager` and waits; a `blocking: <reason>` answer binds until the user says otherwise; after 10 minutes without an answer the manager asks the user;

## Unreleased (2026-11-12): watchdog fixes
- row a (relaunch, and the escalate after a relaunch) acts only after a start grace of 90 seconds from the run's start; the flow waits the same window; a run whose start is unknown never gets this action; a `started_at` that does not parse counts as a zero start;
- manager nudge (row f): acts only when no run is live; one nudge per idle episode, counted from the ledger since the episode started; a manager still idle after twice the stall bound from the episode start gets one escalate; the episode start lives in memory, so a restarted observer starts a new episode and may nudge once more.
- the idle exit (`--idle-exit`) no longer cuts the seats: a watchdog with no running run and no open task keeps running while the manager or the architect pane (settings `manager.pane`, `architect.pane`) is set and alive (herdr: it exists and holds an agent); an unset, dead or unreadable seat pane counts as not live, and with no live seat the exit is as before; `--idle-exit 0` never exits and never asks the seat panes; the idle clock starts again at the first tick after the seat goes away.

## Unreleased (2026-11-12): board
- `internal/board` derives each task's stages from its events (`stages.go`: dry-run escalates are ignored; an escalate only stops a stopped or closed task); the snapshot carries the team and each item's stages, and the live board shows them;
- the live board no longer quits when the user scrolls: escape sequences are ignored; Esc alone, `q` and Ctrl-C quit.
- board render v2 (`internal/board/render*.go`): a TEAM section with one row per member (marker, seat, agent, model, state, task); the manager and architect rows come from `manager.pane` and `architect.pane` and a read-only herdr probe, with no model; NEEDS YOU and FLOW show a title row and a stages row per task (✓ done, ▸ active, ✗ failed, · waiting); DONE and CLOSED show one row per task; the ACTIVITY feed shows only when at least 6 rows are free;
- board layouts: full at 17 rows or more, compact at 16 or fewer (one team line, NEEDS YOU, FLOW, one done row, the status line); under 60 columns the tier and elapsed columns of the title rows are dropped; text is cut with "…", a stage row by whole stages;
- the board keys and selection (B4): Up, Down, PageUp, PageDown, Home and End move the selection of the list (it stops at the ends) and scroll the detail; the selected ticket's row starts with `>` (reverse video with colors) and keeps its place across refreshes; Esc, `q` and Ctrl-C quit; the mouse is not read; other escape sequences are ignored;
- the board detail view (B5): Enter opens the text `anjir2 show T-n` prints for the selected ticket, reloaded every second; Esc, `q` or Enter goes back to the list; a loader error shows as `error: <message>`; `board.RunWithDetail` takes the loader from `cmd/anjir2`, so `internal/board` does not import `internal/app`;
- the `landed` result (B4): a DONE or CLOSED row and the compact `done: N` row show `landed` for a merged ticket instead of the merge line;
- the compact team line (B4): when the full `<marker> <seat> <state>` members are too wide, the seats take the short words `mgr`, `arch`, `writer` and `reviewer`, and when that is still too wide each member is `<marker> <state>`.

## Unreleased (2026-11-12): M4 in progress
- `.goreleaser.yaml`: draft release, four targets (darwin/amd64, darwin/arm64, linux/amd64, linux/arm64), wrapped archives;
- `scripts/cross-build.sh`: fixed OUTDIR resolution to create parent directory before resolving, fail closed on resolution failure;
- `scripts/install.sh`: install script for GitHub releases with checksum verification;
- `scripts/install_test.sh`: end-to-end tests for install.sh including relative OUTDIR test;
- `docs/release.md`: release process documentation;

## Unreleased (2026-11-12): Occupancy
- `anjir2 occupancy [--json]`: per seat and model aggregation of runs, landed tasks, verdicts and evidence ceiling (advisory only; internal/occupancy);
- `internal/occupancy`: Compute function, Row type, NormalizeModel alias table;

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

## Unreleased (2026-11-10): UX parity
- seats replace the fixed worker and reviewer slots (settings seat.<name>.harness|model|effort, built-in seat profiles);
- `anjir2 board`, a terminal board that reads the ledger (the board opens by itself at the top right of the worker column; setting `board off` or flag --no-board turns it off);
- `anjir2 install` and the /anjir2-manager skill (the project-manager seat);
- `anjir2 close T-n "<reason>"` and the CLOSED group on the board;
- the manager pane gets one line per finished task (flag --no-notify turns it off);
- a worker is told its worktree, and a run stops when the main checkout changes underneath it;
- project key `worker_timeout_minutes`, and long task titles no longer make long branch names;
- the automatic board pane is created below the manager's worker column top by splitting down and moving the worker pane under it, because herdr has no split up; herdr's pane move needs the tab id, and the board pane id is stored even when the move fails, so a second board never opens.
- reports are bound to a role: `anjir2 report T-n --role reviewer -` (positional grammar; any other text is taken literally), so a late worker report can no longer answer a reviewer;
- actors: `[[actors]]` in .anjir/project.toml (name, model, effort, workstations), a seat is filled by an actor (`[seats.<name>] actor`, setting `seat.<name>.actor`; order flags, settings, actor, seat override), `runs.actor` is recorded (ledger migration to version 3) and `anjir2 show` prints the actor; `anjir2 set` refuses seat keys of unknown seats, fields or actors.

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
