# Usage reference

This page is the command reference of anjir2: running tasks, quota, the spec tier, land modes, merge tickets, the skills, user rules, the watchdog, the board, the architect pane and the read-only API; the README covers install and the first run.

## Usage

Run every command inside the git repository you want anjir2 to work on. A task's worktree is outside the
repository; commands run from there still reach the repository's ledger.

```bash
# One time per repository: writes .anjir2/project.toml (asks for test_cmd when it cannot detect one)
# and adds the ledger, the report inbox and the gate folder to the repository's own exclude file,
# <git common dir>/info/exclude, not to .gitignore. While git does not track .anjir2/project.toml, that file
# goes into the exclude file too, so nothing must be committed before the first run. Committing
# .anjir2/project.toml to share the settings is your choice.
anjir2 init

# Set the default lane of a seat once, or pass --harness, --model and --effort per run;
# a run with any of those flags also needs --decision D-n, a recorded decision that names each value
anjir2 set seat.code-writer.harness claude
# In a terminal, anjir2 set seat.<seat>.harness with no value opens a harness pick list.
anjir2 set seat.code-writer.model <model>
# On a terminal, anjir2 set seat.code-writer.model with no value opens the model pick list.
anjir2 set seat.code-writer.effort <effort>
# With no value, anjir2 set roster lets you choose the order of the project's roster in a terminal.
```

In the model pick list, use the arrow keys to move, type to filter, and press Enter to save your choice or Esc to leave
it unchanged. To use a name that is missing from the list, type it and select `use "<name>" as typed`.
anjir2 gives the harness's model list command 30 seconds. If the harness cannot list its models, anjir2 shows
its suggestions instead, labeled `<harness> cannot list its models; anjir2's suggestions`. When the listing fails,
it shows the same suggestions and prints `could not read <harness>'s model list (<reason>); showing anjir2's suggested
names`.

Without a terminal, `anjir2 set seat.<seat>.model` prints a numbered list and the usage line without saving anything.
With no harness set for the seat, it fails with `set seat.<seat>.harness first: the model list comes from the seat's
harness`. With no names to offer, it fails with `<harness> lists no models and anjir2 suggests none for it`. Both
errors add the usage line. Cancelling while
picking or changing the seat's harness setting while the list is open leaves the model unchanged. If a hard kill
leaves the terminal in raw mode, run `stty sane`.

`anjir2 set` refuses keys it does not recognize and points you to `.anjir2/project.toml` for project settings.
Apart from seat settings and the `roster` picker, it accepts `watchdog`, `board`, `architect.pane`, `manager.pane`,
`claude.home`, `serves`, `tests.host`, `worker.*` and `reviewer.*` (`harness`, `model`, `effort`), and `refresh`, `refresh.gate`,
`refresh.window`, `refresh.manager.window`, `refresh.architect.window`, `refresh.manager.claude-home` and
`refresh.architect.claude-home`. `manager.pane` and `serves` are described in
[One manager for two repositories](#one-manager-for-two-repositories), and `tests.host` in [Test machines](#test-machines).
`anjir2 unset` removes a stored setting even if `set` does not accept the key. It refuses a key that is not set,
the apply lock, any key ending in `.lock`, or a live claim held by a running anjir2.

Run `anjir2 set roster` to order the `[[roster]]` blocks in `.anjir2/project.toml`. For each place, choose a lane,
shown as `<place>. <harness> <model>` with a shortened effort note if set. The list can also show a named actor
or an `(empty lane)`. Choose `another lane: pick a harness and a model` to open those two lists. An added block
sets only the harness and, if picked, the model. Choose `done` to save the order. anjir2 drops unpicked blocks
and the comments directly above them. It keeps the text of each selected block and the lines outside the roster,
with spacing adjustments around the blocks.

Esc on any list, end of input or cancellation leaves the file unchanged. The picker refuses inline `roster = [...]`
and does not save if `.anjir2/project.toml` changed while you were picking. Without a terminal or if raw input cannot
start, it prints the numbered roster, exits 1 without saving, and says
`set roster picks the roster order on a terminal; without one, edit [[roster]] in .anjir2/project.toml`.

```bash
# Run one task: a worker in a herdr pane, the project's test_cmd, then a squash
# landing on the base branch. Prints the task ID (T-n). The tier is one-shot unless
# --facts names a reviewed fact (security, data, public-interface, several-modules,
# review), and --facts multi-session decides the spec tier; --tier forces one-shot,
# reviewed or spec and wins over --facts. The tier and
# its reason are in the task's summary. --scope limits the paths the task may change
# (comma-separated, relative to the repo root: a file, or a directory with or without
# a trailing slash). A change outside the scope gets the one fix round; if it stays
# there, the task stops and nothing lands. Without --scope there is no limit. A --scope
# entry inside the paths of another write seat (by default README.md, docs/**, CHANGELOG.md and
# SECURITY.md belong to the doc-writer seat, so a code-writer run may not name them) is refused at
# launch, and the error names the seat to use with --seat.
# --test-cmd "<cmd>" replaces the project test_cmd for this task, for example a frontend
# task checked by its build while the project test_cmd runs the backend tests.
# --require-tests TestA,TestB names tests that must run and pass before the task can land. It needs a
# [required_tests] section in .anjir2/project.toml, described below the command list.
# On every tier, run tries one read-only review of the task text before writing: the brief round.
# A blocking verdict stops the task with cause brief before any writer starts, unless the brief-writer seat has a
# usable lane on another model than the lane that reviewed. Then the run corrects the brief once inside the task: one
# brief-writer run in a pane of its own gets the brief and the blocking findings and writes a corrected brief. The
# first line, the scope, the required test names, the test command and the tier cannot change. A brief reviewer on
# another model than the corrector checks the corrected brief once. When that check passes, the writer starts on the
# corrected text; there is no second correction. The spec tier, --brief-only and --merge never correct a brief, and
# a --brief-fixed or --no-brief-round run has no round at all.
# When every corrector lane is on the model of the lane that reviewed, the task stops as before and the run prints
#   brief correction skipped: no corrector lane on another model than <lane>
# With no corrector lane at all it prints nothing about it. A correction that fails, writes no usable brief, changes
# the first line or touches the worktree stops the task with cause brief and the reason after "brief gaps: ", also
# when a pane, a timeout or a file was the reason. When the check of the corrected brief blocks, the reason is
# "brief gaps: the corrected brief at <path>"; that file is in the task's scratch folder and goes when the folder
# does (see Temporary folders). Copy it if you need it; --brief-fixed T-n still works from the ledger.
# After a correction, anjir2 show T-n lists a brief-writer run between two brief-reviewer runs, the board's brief
# stage runs again, and the ledger records: brief corrected: sha256 <new>, was <old>
# After a stop with cause brief, fix the text and launch it with --brief-fixed T-n to skip that round on the next run.
# The flag requires a stopped task with a blocking brief verdict and changed text. A brief identical to the one
# T-n ran is refused, and the error gives its size, for example "(1 line, 326 bytes)". A size of 1 line shows that
# T-n ran a single line: pass the whole patched brief from its file, for example "$(cat msgs/fix.md)".
# If T-n corrected its brief, the corrected text is refused too, because T-n ran both texts. A task whose correction
# passed has no open gaps, so the flag is refused with
#   its brief passed after a correction, so it has no open gaps; relaunch without --brief-fixed
# Only one run can claim or answer that blocked brief.
# The run also skips the round when an earlier run with the same task text and --scope passed it, or answered the gaps
# with that text through --brief-fixed. So when the writer fails after the round, launch the same brief again without
# --brief-fixed: it goes straight to the writer.
# --no-brief-round skips the round for a change of at most 10 lines (added plus removed) in one file. It needs the
# one-shot tier and exactly one --scope path, a regular file (a new file is also named in --new). It is refused with
# --brief-only, --brief-fixed, --merge or a --reviewer-harness, --reviewer-model or --reviewer-effort flag, and when
# the seat raises the tier. If the writer changes more lines or a second file, the task stops and nothing lands: launch
# it again without the flag, with --supersedes T-n. Neither --size-ok nor [size] exclude lifts this limit.
# After two blocked brief rounds on one goal, a run that would start another is refused, and the refusal prints the
# question to ask, which starts: brief: run "<title>":. Record it with
# anjir2 decision add "<question>" --open --yes-option a. When the user or a delegate has answered (a), run again with
# --rounds-ok D-n; each answer works for one run. The goal is every task with the same title (the first line of the
# task text) plus the tasks this run replaces through --supersedes. Each task counts once, and only tasks newer than
# the last done task with that title count. anjir2 show prints the count after "Brief rounds:", and the board's
# needs-you box shows it for a task that a blocked brief round stopped.
# --supersedes T-n records the stopped task this run replaces (anjir2 show prints Supersedes: T-n);
# --brief-fixed T-n records the same link. When the run lands, anjir2 walks that chain back and closes
# each stopped task with the cause superseded, up to the first task that is not stopped or a read error.
# anjir2 run refuses the two flags when they name different tasks.
# The brief round runs on a model other than the brief author's: seat.brief-writer.model when set
# (anjir2 set seat.brief-writer.model <model>), else model under [seats.brief-writer], else the writer's model.
# An actor or a lanes list of that seat does not count.
# The round moves to the next lane of the brief-reviewer seat's lanes list when its lane has 0 percent left,
# at a provider block, or when its reviewer stays idle twice.
# That can be the same model on another harness, which may use another account with its own quota.
# On the reviewed tier, no qualifying brief-reviewer lane refuses the launch, also when a seat raised the tier.
# No task, worktree or agent pane is made, --detach and --brief-only are refused too, and no flag turns it off.
# A lane under its ask line leaves one open question, and --quota-ok D-n after your yes runs it.
# A lane at 0 percent or refused at login asks no question.
# --brief-only runs the brief round without starting a writer; it cannot be used with --brief-fixed.
# --merge <rev> merges a branch, a tag or a full sha into the task's worktree, on the one-shot tier only,
# and the writer resolves the conflicts there. See Merge tickets for the rest.
anjir2 run "add a --version flag to the CLI" --harness claude --model <model> --effort high --decision D-n
anjir2 run "rotate the signing key" --facts security --reviewer-harness pi --reviewer-model <model> --decision D-n
anjir2 run "add the settings page" --scope frontend/

# The code writer comes from the flags, else the seat.code-writer.* settings (or the
# old worker.* keys), else the project's [seats.code-writer] override, else the first
# roster lane in .anjir2/project.toml that passes its quota check (skipped lanes are
# printed as "skipped lane: ..."; see Quota below). A reviewed run takes the code-reviewer lane the same
# way (seat.code-reviewer.*, reviewer.*, [seats.code-reviewer]), else the first roster
# lane that differs from the writer. A run in a dirty repository is refused, and the
# error names the dirty files (in squash mode; apply mode starts on a dirty checkout,
# see Land modes). When .anjir2/project.toml sets base_branch, a run is also refused while the main checkout is
# on another branch or on none, because the task could not land there; the error names both branches. That check is
# skipped in apply mode, with --hold and with --brief-only. Every prompt names the task's worktree and pins every
# command to it. A run also checks after each worker report, and again right before
# landing, that the main checkout is still clean (a dirty answer is retried briefly, for
# another run landing at the same moment): if it stays changed, the task stops, nothing
# lands, and the work stays in the worktree.
# Three more run flags:
# --quota-ok D-n runs although a lane is under its quota ask line, after the user answered D-n (see Quota).
# --reviewer-over-cap keeps the reviewer lane even when the diff is over that lane's max_changed_lines cap;
# it needs --decision D-n, and the decision must name it.
# --fix-hold makes the review fix wait up to 10 minutes for a note (anjir2 note); it goes on as soon as one arrives,
# and without one it goes on with the review findings alone.
# One flag for squash mode only, with the help text
# "in squash mode, end ready with the branch and worktree kept; anjir2 continue lands it as a squash commit":
# --hold makes a verified task end ready instead of landing. Nothing reaches the base branch until you run
# anjir2 continue <id>, which lands it as one squash commit, or anjir2 continue <id> --to-branch <name>, which
# lands its own commits on a new branch <name> created from the current base and leaves the base branch
# untouched. The flag is stored with the task, so it survives a restart and a continue, a spec run
# with --hold holds every ticket child, and --detach passes it on unchanged. See Held tasks under Land modes.
# anjir2 run refuses it in three cases, before anything is recorded:
#   run: --hold works only in squash mode: in apply mode every task already ends ready and continue applies it uncommitted, not as a commit
#   run: --hold and --merge do not go together: a merge ticket lands with its own merge proof, not as an ordinary held squash task
#   run: --hold and --brief-only do not go together: a brief-only run has no work to hold
# Sources: the flag and its help at cmd/anjir2/commands.go:211; the refusals at internal/flow/flow.go:549
# (returned by cmd/anjir2/internal/app/run.go:88 and internal/flow/flow.go:577), cmd/anjir2/commands.go:260 and
# cmd/anjir2/commands.go:263; Request.Hold at internal/flow/flow.go:207-208; the spec child copy at
# internal/flow/specrun.go:228; --detach forwarding pinned by TestRunDetachHoldFlagForwarded
# (cmd/anjir2/detach_cmd_test.go:413).
anjir2 run "rework the export format" --hold

anjir2 ls          # every task with its status
anjir2 show T-1    # a task's summary: tier, runs, events, and the diffstat
anjir2 get seat.code-writer.harness
anjir2 unset <key>  # remove a stored setting, including a key that set does not accept
anjir2 occupancy [--json]  # per seat and model: what the ledger shows each model has done, and its advisory evidence ceiling
anjir2 quota [--machine | --seats]  # plain quota lines, capacity.sh-compatible rows with --machine,
                    # or with --seats each seat's lanes and the lane a launch would take (see Quota)
anjir2 say --to architect --from manager "<text>"  # send to the manager or architect pane; accepted by herdr, not proof of reading
anjir2 decision add "<question>" "<answer>" --by user --why "<reason>" [--task T-n]  # record a decision (--by user|architect|delegate); --task records how to proceed with a stopped task
anjir2 decision add "<question>" --open [--yes-option x] [--details "..."] [--why "<reason>"] [--task T-n]  # ask a question;
                    # --yes-option names the lettered option that means yes; --details holds the long text with the options;
                    # --task links the stopped task waiting for the answer
anjir2 decision ls [--open] [--json]  # the recorded decisions, oldest first (open ones show OPEN)
anjir2 brief check [--review] <file>  # check a brief before launch; --review also asks a model to review it if the checks pass
anjir2 brief write --from <file> --out <file> [--detach]  # write a new brief on the brief-writer seat's lane
anjir2 brief write --fix <D-n|file> --brief <file> --out <file> [--detach]  # one fix round of a brief; --out may equal --brief
anjir2 rule add <id> --words "<text>" | --words-file <path> [--seats all|a,b] [--text "<text>"] [--translation "<text>"] [--locked] [--source "<text>"]  # add a user rule
anjir2 rule change <id> [--words "<text>" | --words-file <path>] [--seats all|a,b] [--text "<text>"] [--translation "<text>"] [--source "<text>"]  # replace at least one field
anjir2 rule lock <id> [--off]  # block project overrides, or allow them again
anjir2 rule retire <id>       # remove the rule from the file and keep its history
anjir2 rule ls [--json]       # list rules and differences from history without writing
anjir2 rule record            # after a hand edit, write one history entry per difference
anjir2 event manager-turn    # the old Claude Code Stop hook command; does nothing and exits 0 (see Architect pane)
anjir2 event session-start   # the Claude Code SessionStart hook command; prints the seat context in a seat pane (see Refresh)
anjir2 event pre-tool-use    # blocks the question menu of the manager and architect seats while work runs, and the manager's edits inside the repo or its worktrees at any time; prints nothing outside a herdr pane (see Refresh)
anjir2 event user-prompt     # the Claude Code UserPromptSubmit hook command; prints one language line for the manager or architect seat (see Refresh)
anjir2 handoff write --seat manager|architect   # store the handoff read from stdin (at most 16 KiB); when the seat's
                    # pane belongs to another repository that shares it, store it there too and say so on a second line
anjir2 handoff show --seat manager|architect    # print the stored handoff
anjir2 init --test-rules     # write ~/.anjir2/testcmd.toml, your own test-command rules, once, and print an example
anjir2 decision answer D-n "<answer>" --by user|architect|delegate [--option x | --no-option | --quota-yes]
                    # answer an open decision; --option records the letter chosen on a question with --yes-option;
                    # --no-option closes such a question with words that choose none of its options, never a yes;
                    # --quota-yes marks the user's answer as a yes, only on an old question without lettered options
anjir2 status [--seat manager|architect]  # one seat's view: handoff, decisions, open tickets, seats, occupancy,
                    # open questions; without --seat: the seat of the current pane, else the manager
anjir2 gate [--again]        # start a gate run of the base branch tip in the background and return at once;
                    # --again reruns a gate that passed
anjir2 gate ls [--json]      # the recorded gate runs, newest last
anjir2 goal set "<target>" --decision D-n [--evidence "<command>" --accept "<op> <number> [unit]"]
                    # store the repository's active goal through the ledger; one goal is active at a time
anjir2 goal show    # print the repository's active goal and the decision behind it
anjir2 goal check   # run the active goal's evidence command once and store the check;
                    # the command runs in the main checkout for at most 10 minutes
anjir2 goal done --decision D-n   # end the repository's active goal as done on the user's decision
anjir2 goal clear --decision D-n  # end the repository's active goal as cleared on the user's decision
anjir2 push [--approval D-n]  # push the base branch to the remote, fast-forward only; --approval records the
                    # user's decision that names the head sha, used once
anjir2 push ls [--json]      # the recorded pushes, oldest first
anjir2 note T-1 <file|-> [--from <seat>]  # file a note for the task's review-fix round (at most 16 KiB)
anjir2 note T-1 --none [--from <seat>]  # say that there is no note; takes no file
anjir2 note T-1 --hold [--from <seat>]  # hold the fix for a note, as run --fix-hold does; takes no file and
                    # applies only if the review fix has not started
anjir2 note T-1 --decision D-n[,D-m] [--from <seat>]  # give answered decisions to the task's next review and
                    # verification; where one differs from the task text, the decision wins. At most 5 different
                    # ones per task; refused on a done or closed task. A review that already runs does not read them
anjir2 queue retire --ids A-B --reason "<text>" --decision D-n [--dry-run]  # retire stale queued pane messages
                    # without sending them; each row keeps its text, gains the reason and the decision, and is never
                    # delivered; a real run is refused while a watchdog runs
anjir2 seat open T-1 --seat <name> --prompt-file <path>  # open a reviewing seat by hand on a stopped or done task,
                    # or the task's own writing seat on a stopped task, as a tracked run the watchdog watches;
                    # a prompt file over 64 KiB is refused
anjir2 seat answer T-1 --allow-once | --deny  # answer the permission prompt of the task's one running claude run:
                    # --allow-once presses Yes once, only for a command on the repository's [permissions] list;
                    # --deny presses No (see Permission prompts under Watchdog and deciders)
anjir2 wait --until HH:MM "<reason>"  # the manager waits on purpose until the next local HH:MM: the watchdog
                    # holds its manager nudges until then. At the first tick after it while the manager pane waits
                    # for input, it delivers one reminder with the reason, cut to 300 runes. A blank reason is refused
anjir2 wait --hold T-n|D-n "<step>" | wait --hold --until HH:MM "<step>"  # the same record (D-n writes no
                    # mark), then this command keeps running (read-only ledger every 5 s) until the ticket ends, the time
                    # comes, or the open decision is answered, and prints one line; start it in the background when
                    # Claude Code has an active /goal
# Hold under an active Claude Code /goal: because Claude Code does not check its /goal while a background command runs,
# end every waiting turn with a hold form started as ONE background command. The three forms are
# `anjir2 wait --hold T-n "<step>"`, `anjir2 wait --hold D-n "<step>"` and `anjir2 wait --hold --until HH:MM "<step>"`.
# A bare `anjir2 wait D-n "<step>"` is refused: `wait: D-n waits on an open decision and needs --hold; run anjir2 wait --hold D-n "<step>"`.
# With T-n or D-n the hold reads the ledger every 5 seconds; with --until it only watches the clock. D-n writes no wait mark.
# It prints the record line of the plain form first (`recorded: waiting for T-n at HH:MM: <step>`, `recorded: waiting
# until HH:MM: <step>`, or for a decision `holding for D-n: <step>`), then one end line: `wait ended: T-1 is <status>` (a
# task ready at the start ends when it leaves ready), `wait ended: D-7 is answered: <first answer line>`, or
# `wait ended: 14:30 has come: <reason>`. With T-n or D-n, 60 seconds of ledger read errors in a row end it with
# `wait hold: the ledger of <repo> failed to read for 60 s: <error>`.

anjir2 clean        # close the panes of finished tasks (done, stopped or closed) that keep_panes left open,
                    # remove the worktrees and branches of done and closed tasks that a close left behind
                    # once their panes stopped, and remove the temporary folders T-n and T-n.review of done
                    # and closed tasks unless a hand run of the task is still running; ignores panes that are
                    # already gone, rebalances once, prints the count
anjir2 clean T-1    # the same, limited to one task; never touches open, working, review or ready tasks
anjir2 gc [--project DIR] [--closed]  # list the worktrees root by project and by task with sizes; --closed
                    # attempts the cleanup of done and closed tickets whose stored path passes the checks:
                    # without asking for this repository, one y/N per removal for a --project DIR one
anjir2 close T-1 "<reason>"  # close a stopped, open or ready task with a reason; the close removes the
                    # ticket's own worktree and branch. --cause brief|scope|design|writer|outside
                    # records the cause of a stopped task
anjir2 close T-1 --landed <sha> "<reason>"  # mark an open, stopped or ready task done whose work you landed by
                    # hand; <sha> must be on the base branch (local refs, no fetch)
anjir2 continue T-1 [--dry-run]  # run a stopped task on from its stage boundary after an outside stop; on a
                    # ready task, apply its change to the main checkout (see Land modes)
anjir2 continue T-1 --to-branch feature/x  # land a ready task held with run --hold as its own commits onto one
                    # new branch feature/x created from the current base; the base branch stays untouched (see
                    # Held tasks)
anjir2 continue T-1 --fix-ok D-n  # after a stop by a blocking verification, one more fix round and one more
                    # verification, once per task, on the user's or a delegate's yes (see below)
anjir2 continue T-1 --fix-ok D-n --findings <file>  # after a blocking review outside anjir2, one fix round and one
                    # verification of a ready task held with run --hold, once per task, on its own yes (see below)
anjir2 wait T-1 "<what I do when it ends>"  # record that the manager waits for an open or ready task
anjir2 stop T-1 [--outside] "<reason>"  # stop an open, working or review task: SIGTERM to its recorded
                    # client (on Windows a stop request, not a signal: the client stops by itself, and an
                    # older anjir2 or one in another logon session cannot be reached; see Windows). When a
                    # successful, nonempty process list lacks that pid,
                    # stop signals nothing and records the stop itself, so anjir2 close takes the task.
                    # --outside records cause outside (not the work's fault), so anjir2 continue can pick
                    # the task up again
anjir2 resume T-1 [--no-notify]  # pick a task up again after the client that ran it died: the writer's
                    # pane still holds its agent and no report is filed yet. Anything else is refused
                    # (a live client, a dead pane, a reviewer stage, a report already filed, several running
                    # runs, a terminal status, a lost race) and the worktree is kept. A resume launches
                    # nothing, opens no board and starts no watchdog; it follows the same path as a run
                    # from the wait for the writer's report. After a herdr server stop or crash the panes come
                    # back as empty shells (or the herdr integration relaunches the agent idle): make sure the
                    # agent is present in the restored pane (start it with its --continue option if not), send it
                    # the prompt "continue", then run anjir2 resume T-1 (the refusal prints these two steps).

anjir2 watchdog [--repo DIR] [--once] [--interval 30s] [--idle-exit 15m] [--dry-run]
                    # the one long-running process that watches the running agents and applies the rules table,
                    # ONE watchdog per repository (a second process prints "another watchdog is running (pid N)"
                    # and exits 1). It reads the project's stall_after_minutes (default 10), the same value the
                    # flow's live stall guard uses; there is no flag for it. A run's worktree is its task's
                    # directory under the project's worktrees_dir, so the folder-trust rule answers only for that
                    # path. A fresh Claude profile asks once per repository to trust the whole repository and
                    # names the main checkout: the watchdog says yes when the screen also names the task's worktree
                    # as the folder it was opened from (see Install the skills). --once runs one tick and exits, and a
                    # failed tick exits 1 with the error text. --dry-run writes the ledger rows instead of acting
                    # on run panes, so every row it writes ends with the internal marker [dry-run]; the manager and
                    # architect refresh and the architect's ticket summaries still run. Rules only by default:
                    # a [[deciders]] entry in .anjir2/project.toml adds a model decider. And the note: dry-run rows
                    # and manager-nudge-failed rows count toward the action caps, which is safe and fails closed
                    # (the watchdog acts less, never twice). The end summary lists every decision the watchdog made
                    # under "Watchdog decisions:", so the user can revert any of them. --idle-exit (default 15m,
                    # 0 means never) makes it exit 0 once there has been no running run, no open task, no ready
                    # task waiting for the apply trigger and no live manager or architect pane for that long, so a
                    # watchdog never outlives the last task or the seat sessions it serves.
anjir2 watchdog stop [--repo DIR]  # stop the repository's watchdog through its ledger lock: SIGINT to the
                    # lock's pid, never by process name (on Windows a stop request, not a signal: the watchdog
                    # stops by itself, and an older anjir2 or one in another logon session cannot be reached;
                    # see Windows). It waits up to 60 seconds for the watchdog to let go of
                    # its lock, which happens when its current tick ends. After a timeout, run it again, and start
                    # a new watchdog only after it prints "stopped pid" or "not running (no lock)"

# The watchdog starts by itself: anjir2 run starts one detached watchdog when it runs inside herdr, so runs
# are watched without a second command. anjir2 set watchdog off (or --no-watchdog on the run) turns that off,
# and anjir2 set watchdog dry-run starts it in dry-run mode, which writes its decisions instead of acting on
# run panes; the manager and architect refresh and the architect's ticket summaries still run. The detached
# process logs to ~/.anjir2/logs/watchdog-<repository hash>.log, outside the repository, and exits 0 after
# --idle-exit with no running run, no open task, no ready task waiting for the apply trigger and no live
# manager or architect pane.
# A ready task keeps the watchdog alive only while the apply trigger is on: [land] mode = "apply" with
# apply_trigger true or absent. Then every ready task counts, a held one included, even though the trigger never
# applies a held task. With apply_trigger = false, or in squash mode, no ready task counts, so the watchdog can
# exit while one waits (see Land modes).

# Run by the worker agent, not by you: files its report for the task.
anjir2 report T-1 "done: <short summary>"
# Agents hand in free text through stdin and a quoted heredoc, so the shell never
# expands backticks or dollar signs in it:
#   anjir2 report T-1 - <<'ANJIR_REPORT'
#   <message>
#   ANJIR_REPORT

# When the gate's test command fails, its full output is kept in the task's report
# inbox as <inbox>/<task>/gate-<unix nanoseconds>.log, and the test event names that path
# (as inbox/<task>/gate-<...>.log when the absolute path does not fit the event line).

anjir2 version     # also --version
```

`anjir2 brief check <file>` checks the five sections a brief must hold, each with text: `## Goal`,
`## Behaviour and boundaries`, `## Scope`, `## Required tests` and `## Acceptance`. `## Brief questions` and
`## Gap checks` are no longer required. It also checks the single `anjir2 run` line, scope, required tests, pins
(text the brief expects to find in tests), the diff form, and the `## Size` estimate when the ticket cap is on.
When a brief holds a `## ` heading outside fenced blocks and its `anjir2 run` line parses a task word that is not
the whole-word `$(cat <path>)` task form, the check gives a finding, `launch: line N passes only the title "<task>",
not the brief file; use "$(cat <brief file>)" as the task: a launch that passes only a title carries no brief to the
writer`; a brief with no such heading gets no such finding. A finding gives exit 1. A brief with more than 40 prose
lines (outside fenced blocks, not blank, not starting with `#`) gets one `prose:` warning, never a finding.

The name checks work for any language, because they read the project's `[files]` patterns:

- each `--scope` path must be tracked by git, or be listed in `--new` or sit under a directory listed there;
- each `--require-tests` name must appear as a whole word in a file of the `[files] tests` set, or be declared new
  in `## Required tests` with a line `- Name (new)` while the launch line names a place to hold it (a test file in
  `--new` or `--scope`, a `--scope` directory, or a `--new` path without an extension); a name found only in a test
  file outside `--scope` is a warning (fine when that test runs unchanged);
- test-like names in the backtick spans and command blocks of `## Acceptance` that no test file holds and the brief
  does not declare new give a warning.

The check also warns when the scope looks too narrow. It takes the names the brief puts in backticks or writes with a
dot, such as `store.Open`, and prints a `scope:` line for each one that a file in the scope declares and a file outside
it uses. In Go files it follows package-level declarations and methods; when the brief holds an exact diff, it adds the
Go declarations whose signature or definition that diff changes. In JavaScript, TypeScript, Python, Rust, shell, ABAP,
Java, Kotlin, C#, C, C++, Ruby, PHP and Swift files it follows declarations too. In any other source file it searches
for the whole word, for names of three letters or more; XML and HTML files in the scope are skipped. These lines are
warnings and never refuse a run.

The manager's skill ends each brief with `## Launch`, one line
`anjir2 run --detach "$(cat <absolute path of the brief file>)" --scope ...`. The check gives a finding for each
backtick and each `$` form (`$NAME`, `${NAME}`, `$(...)`) on that line, except that one `$(cat <path>)` task word; it
does not catch other shell syntax, such as an unquoted glob. When the ledger has an architect pane
(`architect.pane`), `anjir2 run` refuses a brief unless an answered architect decision starts its answer with `OK`
and names, in its question or its answer, `sha256 <hex>` with 8 to 64 hex digits that starts one of two hashes:
the sha256 of the task text run receives, or of that text plus one newline. Because `"$(cat <path>)"` drops every
trailing newline, the full sha256 of the brief file matches only when the file ends in at most one newline; for a
file that ends in a blank line, the OK must name the sha256 of its text with the trailing newlines removed, or of
that text plus one newline. A
`--brief-only` run skips the architect OK check. The architect reads the brief, the code it cites and the brief check
output the manager sends, and records its OK as `OK. sha256 <full sha256>`, so a brief patched outside the task and
launched again needs a new OK. A correction inside the task needs none, because the OK covers the text that was
launched. The skills no longer use `--review`, so the flow's brief round at launch is the one model review of a brief.
When it blocks and the run corrects the brief, the round runs a second time as the one check of the corrected brief.
The run skips that round with `--brief-fixed`, with `--no-brief-round`, for a brief whose same text and scope passed
the round of any earlier run or answered its gaps through `--brief-fixed`, and, on the one-shot and spec tiers, when
it finds no brief reviewer lane on another model. On the reviewed tier, a run with no such lane refuses the launch.

`--review` still exists. If the check finds nothing, `--review` runs the brief's launch line with `--brief-only` and adds one `review:` line to the report.
The launch line must pass `$(cat <absolute path of the checked file>)` as its task. If the line sets a harness,
model or effort through flags, it must also carry its own `--decision D-n`. Otherwise the report says
`review: not run: <reason>`. Ctrl-C during the review exits 1 without printing the report.

A brief-only run that does not block closes its task with `brief only: the brief round did not block; no writer started`.
For a successful review, the check prints `review: OK (T-n, closed; a launch of the same brief skips its own brief round)`.
A later launch with the same task text and scope, without `--brief-fixed` or `--brief-only`, prints
`brief review skipped: the same brief passed the brief round of T-n`, records `brief: skipped, passed in T-n` and
goes on without the round, with or without a reviewer lane: it starts the writer, or, for a spec-tier task, the spec
and plan phases. A repeated `--brief-only` check does not take
this shortcut and starts no writer. If the pass could not be recorded, the line ends
`the pass is not stored; the launch runs its own brief round` instead.
A blocking brief review leaves a stopped task. The check reports a finding and names `--brief-fixed T-n` to use
after you fix the brief.

`anjir2 brief write` has the `brief-writer` seat write a brief for you, on that seat's own lane. You set that lane,
so it can be another model than the one your manager runs on; anjir2 does not compare the two. `anjir2 brief write`
has two modes:

- `anjir2 brief write --from <file> --out <file>` writes a new brief from a design note or a facts file. The output
  file must not exist yet.
- `anjir2 brief write --fix <D-n|file> --brief <file> --out <file>` runs one fix round on the brief in `--brief`.
  `--fix` names an answered decision or a file that holds the fix list. A value that is `D-` followed by one or
  more ASCII digits, such as `D-12`, is a decision id; any other value, such as `D-example`, is a file path. `--out`
  may name the same file as `--brief`, and the fixed brief then replaces it. Any other existing output is refused.

`--from` cannot be combined with `--brief` or `--fix`. A flag takes its value as the next word or after an equals
sign, as in `--out=<file>`.

The call records a task, starts the seat in its own pane and worktree, and waits for the report the seat files
with `anjir2 report T-n -`. The seat writes its draft to `brief.md` in the task's scratch folder. anjir2 then checks the
draft: it must exist, must not be empty, may hold at most 128 KiB (131072 bytes) and, in fix mode, must differ from
the input brief (a different sha256). It moves the draft to `--out`, closes the task, and removes the task's worktree,
branch and scratch folder. It also closes the pane unless `keep_panes` is set. It prints the task id on stdout and
`anjir2: brief written to <out>` on stderr.

The command records no decision and starts no run. The architect checks a written brief the same way as any other:
it reads the brief, its sha256 and the `anjir2 brief check <file>` output the manager sends, and records its OK.

A call is refused before it records a task, with exit code 2, when:

- the flags do not form one of the two modes: no `--from` and no `--fix`, `--from` with `--brief` or `--fix`,
  `--fix` without `--brief`, an unknown flag, a flag given twice, or a flag that requires a value is missing one;
- an input file is missing, is not a regular file, cannot be read, is empty, or is over 128 KiB;
- `--out` is missing, or the output's folder does not exist or is not a folder;
- in fix mode, the decision does not exist or is still open, or the fix-list file is empty;
- the output already exists (only the input brief of an in-place fix may), is a symbolic link, is a file git tracks
  in this repository, or lies inside the worktrees folder or the scratch folders, which the call cleans up;
- another call is writing the same output, for example
  `brief write: another call is writing <out> (lock <out>.brief-write.lock held by pid <n>)`;
- the `brief-writer` seat has no lane of its own and none left in its `lanes`, or no model, its model is outside the
  seat's `models` list or falls in a `not_during` window of `.anjir2/project.toml`, or its harness is not in anjir2's
  harness table.

A call that fails after its task exists and before the task is closed stops the task and exits 1 with
`anjir2: task T-n stopped: <reason>`. A stop before the draft moves leaves the output as it was. The worktree, the
branch and the scratch folder stay for you to read, as far as the call had created them, and the pane closes unless
`keep_panes` is set. The draft in the scratch folder goes with the folder when the watchdog removes the stopped
task's folder under the rules in [Temporary folders](#temporary-folders), or when you close the task, so copy it if
you need it. The wait for the report is bounded by `worker_timeout_minutes` (default 30). A timeout stops
the task with the cause `outside` and the reason
`worker timeout after <time> (set worker_timeout_minutes in .anjir2/project.toml, 1 to 240)`. A draft over 128 KiB
also stops it with the cause `outside`. A draft that is missing, empty, or unchanged in fix mode stops it with the
cause `unset`. `anjir2 show T-n` prints the cause and the
reason.

The draft moves to `--out` before the task is closed, so a rare failure after the move leaves the new output in place.
If recording the close fails, the task stops and its stop reason names the failed write. If removing the pane, the
worktree or the scratch folder fails, the task is already closed and does not stop: the call exits 1 with that error,
prints no `task T-n stopped` line and no `brief written` line. `anjir2 show T-n` then prints `Status: closed` and `Closed: <out>`.

`--detach` starts the same call in the background, in your current folder, and returns once the call has recorded
its task. It prints what the call has logged so far, the task id, and `anjir2: T-n writes detached; log <path>`. A
call refused before its task exits with the same code it would have without `--detach`. The wait for the task is 30
seconds. When it runs out, `--detach` prints `anjir2: brief write not registered after 30s; it may still start: check
anjir2 ls` and exits 1, while the call may still be starting. Check `anjir2 ls` for the new task before you call again.
Follow a detached call with `anjir2 show T-n`.

A brief-writing task is never picked up again. `anjir2 continue T-n` and `anjir2 resume T-n` refuse it: start a new
call with `anjir2 brief write` instead. `anjir2 stop T-n` refuses a running one: end the call with Ctrl-C in its
terminal. `anjir2 close T-n "<reason>"` closes a brief-writing task. When its call died and left the task working,
close first stops the task with the reason `the brief-writing client is gone: <reason>` and keeps the output. While
the call still runs, close is refused with the same `another call is writing` text. No run can be launched on the seat:
`anjir2 run --seat brief-writer` is refused, and so is a brief whose launch line names it.

A blocking verification also leaves a stopped task, and no fix follows it on its own. Until its one fix round has run,
a plain `anjir2 continue T-n` or `anjir2 run --brief-fixed T-n` of that task is refused, and the refusal names the
step left:
`continue it once with anjir2 continue T-n --fix-ok D-n, the user's or a delegate's yes to the question fix: continue T-n: (one fix round on the kept worktree, then one verification)`.
`--fix-ok D-n` takes a decision whose question starts `fix: continue T-n:` and that the user or a delegate answered
yes; `D-n` or a bare number both work. The question needs lettered options (see
[Architect pane](#architect-pane)). The checks run in this order, before the continue starts and also on
`--dry-run`:

- A ready task is refused before the decision is read, with
  `continue refused: --fix-ok continues only a stop by a blocking verification; the last stop of this task was not one`.
  For a ready task held with `run --hold` and no `--findings`, the text goes on:
  `; a held ready task takes one fix round after a review outside anjir2 with --fix-ok D-n --findings <file>`.
- After the round ran and a second blocking verification stopped the task, the decision is not read either: the
  continue is refused with a refusal that ends
  `its one fix round after a blocking verification is spent, so it goes to the user: close it with anjir2 close T-n "<reason>", or relaunch it with anjir2 run --supersedes T-n`.
- Otherwise the decision is checked: an unknown, unanswered or malformed id, an answer from anyone but the user or a
  delegate, another question or an answer other than yes is refused with its own `continue: --fix-ok` error.
- A valid yes on a task whose last stop is not a blocking verification is then refused with the same text as a ready
  task that is not held.

A failing test after the review fix stops the task with cause unset, in the review's own fix round and in a
`--fix-ok` round alike. A plain `anjir2 continue T-n` refuses that stop with its own text:
`the last stop was a failing test after the review fix; continue does not run the tests again, and the review's one
fix round is spent, so it goes to the user: close it with anjir2 close T-n "<reason>", or relaunch it with anjir2
run "<task>" --supersedes T-n, which closes T-n when it lands`.

The other checks of `anjir2 continue` keep their own refusal text, for example a wrong `--size-ok`, checked before
`--fix-ok`, or the limit of three continues (`continue is limited to 3; this task already used 3`), checked after
these. A continue whose reviewer round started no reviewer lane (the stop reason starts `no reviewer lane started: `)
and during which no agent run started does not count toward the three. When every check passes, the
continue records `continue: at review fix after a blocking verification by D-n (k of 3)`, which counts as one of the
three continues, and gives the findings of the blocking verification's report to a new writer session on the kept
worktree. The project test runs on its work: a failing test stops the task, and a passing one leads to one more
verification on the model that reviewed; it may run on another lane with that model, never on another model.

A stop inside a fix round, after a writer failover move or not, ends that fix round for good:
`anjir2 continue T-n` refuses it with `stopped inside the fix stage; continue cannot pick that up yet`. A stop that did
not come from outside, such as a cancelled client or a plain stall with no provider error, is refused with
`the last stop was not an outside cause (cause: <cause>)`. A stop in the first writing, for example a provider block,
is an outside stop: continue picks it up as other outside stops do, and that writing does not move a second time.

A review outside anjir2, such as one on a pull request, can block a task that waits `ready` after `run --hold`. To have
it fixed, write the findings to a file and run `anjir2 continue T-n --fix-ok D-n --findings <file>`. The file holds at
most 16 KiB of UTF-8 text and may not be blank. `D-n` is a yes to a question that starts `fix: continue T-n:`; a
decision that already backed a fix round of the task is refused, so ask a new one. The writer gets the findings, the
project test runs, and a lane of the model that reviewed the task verifies the fix; it may be another lane with that
model, never another model. When both pass, the task is `ready` and held again. A failing test or a blocking
verification stops it. The round works once per task and counts as one of the three
continues.

The round is refused when the task is not both ready and held, had no reviewer, has uncommitted changes in its
worktree, or has a landing in progress. It does not go with `--to-branch`, `--onto-branch`, `--size-ok` or a reviewer
lane flag. anjir2 pushes nothing in this round and does not see commits added outside the task, for example to a pull
request branch. A commit added by hand to the task's own branch also refuses the round, because the branch no longer
ends at the commit anjir2 checked.

Config keys: `test_cmd` (required), `worktrees_dir` (default `~/.anjir2/worktrees/<base>-<h>`, where `<base>` is the name
of the repository folder with symlinks resolved and `<h>` the first 8 hex digits of the sha256 of that path, so two
repositories never share a folder; an explicit value is used with `~` expanded; there is no migration: a repository that
used the old default `~/.anjir/worktrees/<repo>` gets a new, empty folder, and anjir2 neither reads nor deletes the old
one), and `base_branch`
(default: the branch checked out when the task starts). Optional: `keep_panes` (default false) leaves the panes of
a finished task (landed or stopped) open, so its worker and reviewer sessions stay inspectable; the run then prints
`anjir2: panes of T-n kept open; close them with: anjir2 clean`. Optional top-level keys, above the first table,
`stopped_scratch_days` (default 7) and `max_scratch_gb` (default 20 GiB) control when the watchdog removes the
temporary folder of a stopped task; see [Temporary folders](#temporary-folders). Harness commands live in
`internal/harness` and can
be overridden in `~/.config/anjir2/harnesses.toml`. A table can set `kind` to a built-in harness name so anjir2 reads
its session files in that harness's format for the writer's last activity and provider errors; an unknown kind is an
error that lists the built-in names, and without `kind` a harness is its own kind. A harness table can set
`session_args` with the placeholder `{session}`, the arguments that give a new writer session its own id; the built-in
`claude` and `pi` tables set `["--session-id", "{session}"]`. A table you add that does not set `session_args` takes
the value of its `kind`, and `session_args = []` turns that off. A pi older than 0.76.0 needs `session_args = []`,
because every writer launch passes the id. For a pi session, anjir2 searches the folder named by
`PI_CODING_AGENT_DIR` first, then the default profile. For example:

```toml
[pi-b]
cmd = "pi"
prompt_args = ["--", "{prompt}"]
kind = "pi"
```

### The `[env]` table

`.anjir2/project.toml` can have a `[env]` table of `NAME = "value"` pairs. Values are strings passed as written:
nothing expands `$NAME`. For example:

```toml
[env]
APP_ENV = "staging"
FEATURE_FLAGS = "beta=1"
```

Every pane anjir2 opens for an agent gets these entries, hand runs included. The board pane does not, and neither does
a pane you opened yourself, such as the one where you start the manager or the architect. The entries also reach the
test command (`test_cmd`, a ticket's own test command and `[required_tests]`), the test run of a brief's diff block,
the gate command and the goal's evidence command. The entries reach the test machine too, and no other variable of
this computer is sent there (see [Test machines](#test-machines)). Nothing else gets them: anjir2's own git calls, its
quota reads and the watchdog process do not.

A table entry wins over the same name in the inherited environment, and anjir2's own values win over the table. In a
pane, the shell's startup files run afterwards and can replace a value they set themselves.

Names use letters `A-Z` and `a-z`, digits and `_`, must not be empty and must not start with a digit. anjir2 refuses
`TMPDIR`, `CLAUDE_CONFIG_DIR`, `DISABLE_AUTO_UPDATE`, `HOME`, `PATH`, `PI_CODING_AGENT_DIR` and
`CLAUDE_CODE_MESSAGING_SOCKET`, every name starting `HERDR_`, `ANJIR_` or `ANJIR2_`, and any value with a line feed,
carriage return or NUL byte.

Do not put secrets in `[env]`: the pane entries appear on herdr's command line. `anjir2 init` adds
`.anjir2/project.toml` to the repository's exclude file only while git does not track it, and committing the file is
your choice; if you commit it, the `[env]` values are in the repository too.

`--require-tests` guards against a test that was never written, was skipped or did not run, which a green test command
does not show. After the task's test command passes, anjir2 runs the `cmd` of the `[required_tests]` section and looks
in its output for one `pass` line per named test. A name without that line fails the check like a failing test:
`required tests missing, skipped or failing: <names>`. For Go the section is:

```toml
[required_tests]
cmd = "go test ./... -count=1 -v -run '^({names})$'"
pass = "--- PASS: {name} "
```

`{names}` becomes all the names joined with `|`, and `{name}` one name. Both keys are needed. For another language, fill
in your own test runner's command and the text it prints for a passed test. A run takes at most 30 names, each made of
letters, digits and `_`. Without the section, a run with the flag is refused with a message that starts
`required tests need a [required_tests] section in .anjir2/project.toml:` and says what to add.

A seat is one job in anjir2. You start the `manager` and `architect` seats by hand; a run starts the others its
task needs. Ten are built in: `manager`, `architect`, `code-writer` (writes the change),
`code-reviewer` (reviews it and verifies the fix), `spec-writer` and `plan-writer` (share a lane in the spec tier),
`doc-writer` (writes README.md, docs/**, CHANGELOG.md and SECURITY.md, at least in the reviewed tier), `doc-reviewer`
(reviews the doc-writer's change), `brief-reviewer` (supplies the lane for the read-only review of the task text) and
`brief-writer` (writes a brief for `anjir2 brief write`; a run uses it once, to correct a blocked brief, but
`anjir2 run --seat brief-writer` is refused).
Each seat has a position, duties and a profile that opens its prompts. In `.anjir2/project.toml`, a table like
`[seats.code-writer]` can override `position`, `duties`, `profile`, `does`, `paths`, `tier`, `reviewer`, `skill`,
`text_rule`, `models`, `lanes`, `failover`, `harness`, `model`, `effort` and `actor`. An unknown key is an error for a command that loads the
file strictly, such as `anjir2 run`, and only a warning for a command that just reads it. A table for a seat you
define must set `position`, `duties` and `does`. `anjir2 run` records the seat, and `anjir2 show` prints it before the
harness and model.

A seat outside the project's writer and reviewer roles takes the first available lane of the `lanes` list in its
`[seats.<name>]` table when it has no lane of its own, and falls back only in that list, never in the roster. anjir2
ships no such list. For those seats, lane flags need a `--decision D-n` whose answer names the seat as well as the
flag values. See [docs/seats.md](seats.md) for the lists, selection rules and how the brief round chooses its model.

**Writer failover:** A writer seat can give a separate `failover` list in its `[seats.<name>]` table: entries with
`harness`, `model` and optional `effort`. A list with entries is accepted only on a seat with `does = "write"`, each
entry needs a harness and a model, and a model outside the seat's `models` list is refused; all three are checked when
the file loads. `failover = []` loads on any seat, a review seat too, and does nothing. Without a list, or with an
empty one, the writer never moves. The list read is that of the seat writing the run.

The writer moves when its provider blocks it (a provider error that one more prompt cannot cure), or when a transient
provider error comes after the wait has used its one interrupt (the single time a stalled agent is interrupted and asked
to continue). A plain stall with no provider error never moves.
Provider errors are read only for harnesses of kind `claude` or `pi`. A task moves once in its first writing and once in
each fix round (the gate's fix, the review's fix and the fix rounds of a continue), so it can move more than once. Each
move takes the first entry of the list that passes, so a later move can go back to an earlier lane.

An entry passes when it is not the harness and model that stopped, when its model is not the model of a code-review lane
of the task (the reviewer, its alternatives, and the lanes passed over at launch for quota; the brief round's lanes are
not checked), when it is outside its model's `not_during` window, when its harness is known and installed, and when its
quota read is not 0 percent left, not a refused login, and not under its ask line. No quota question is asked, and a
lane whose quota cannot be read is taken with a warning, unless an `[[inactive]]` entry without `plan` names its
provider; then the read counts as ended and the entry does not pass. A Claude entry uses the writer seat's `claude-home`. Stored
provider blocks are not consulted here; only the quota read is.

The old pane closes also with `keep_panes = true`, its unread reports are dropped, and a new session starts in the same
worktree with the same prompt (the task, or the same fix prompt in a fix round) plus a note to read the uncommitted
changes and commits first. The stored writer lane becomes the new one, and a continue does not treat that as a lane
change.

A fix round moves only when two things exist: the writer's own session id, which anjir2 gives to every new writer
session of a harness whose table has `session_args`, whatever its kind, and a reader for that session's errors, which
exists only for kinds `claude` and `pi`. In a fix round only the errors of that one session count, so the stopped
lane's error does not cause a second move. Without either one, the writer does not move in a fix round. For each
refused entry a `lane` event is written, `lane writer <harness/model> passed over: <reason>`; a move then writes
`lane writer <from> -> <to>: provider blocked (<label>)` or `provider error (<label>)`. The reasons, as printed, are
`the lane that stopped`, `the model of reviewer <lane>`, `not during <window>`, `harness <name> is unknown`,
`harness <name> is not installed`, `0 percent left`, `not logged in (HTTP <status>)`, and
`<n> percent left, under its ask line <m>`. `anjir2 show` does not print `lane` events; the board's `lane` row shows
them.

With a list and no entry passing, the stop reason gains `; no failover lane left`; when the list cannot be read, it
gains `; failover list not read: <error>`. A second stop in the same round stops the task as before. A stop inside a
fix round, after a move or not, ends that round for good and `anjir2 continue` refuses it with
`stopped inside the fix stage; continue cannot pick that up yet`. A stop in the first writing continues as other
outside stops do, with no second move in that writing.

**Actors**: An actor is a character bound to one model (Opick = Opus, Sule = Sol, Tora = Terra, Sonny = Sonnet).
Workstations (harnesses) are an actor's attribute, chosen at run time by quota. Define actors in `.anjir2/project.toml`:
```toml
[[actors]]
name = "Sule"
model = "gpt-6.1-sol"
effort = "high"
workstations = ["pi", "codex"]

[seats.code-reviewer]
actor = "Sule"
```
At run time, the first workstation that passes the quota check is used (see Quota below). The actor is recorded only when the final
model matches the actor's model (flags or settings can override). `anjir2 show` prints the actor in parentheses:
`- code-reviewer (Sule) pi / openai/gpt-6.1-sol: 45s (done)`.

### Goal of the repository

A repository has one active goal at a time: a one-line target kept in the ledger.
`anjir2 goal set "<target>" --decision D-n` stores it and prints `goal G-1 is set: <target>`. The goal ends as done or
cleared, and an ended goal stays in the ledger. While a goal is active, a second `goal set` is refused with
`goal G-1 is already active: "<target>"`.

A goal needs a decision that the user answered, and one decision backs one goal action. The decision must exist, be
answered, be recorded `--by user`, and not already back a goal as its set or end decision. A decision that someone
else answered is refused with `decision D-7 was answered by architect; a goal must come from the user`. A decision
that does not exist, is still open, or already backs a goal is refused too.

Limits: the target holds at most 500 runes on one line, and the evidence command at most 1000 runes. A longer text is
an error, never cut. Evidence and acceptance come together: an evidence command without an acceptance is refused, and
so is an acceptance without an evidence command. `--accept` takes an operator (`<`, `<=`, `>`, `>=` or `=`), a decimal
number with an optional sign and no exponent, and optionally one unit word after a space, for example `"< 3600 s"`.
Anything else is refused with the error text of the parser.

`anjir2 goal check` runs the evidence command once and stores the result. The command runs under `sh -c` in the main
checkout for at most 10 minutes. A timeout is stored as an error check with the detail
`the command did not finish within 10m0s`, and a check detail is cut to 200 runes. A check stopped mid-run stores
nothing (`goal check: stopped, nothing is stored`).

A `goal check` of a goal without evidence, and the check line of `goal show` and of the seat block, read
`unmeasurable: the goal names no evidence command, so the manager judges it`.

The check reads the last non-blank line of the evidence command's stdout. That line is the number alone, or the
number, a space and the acceptance's unit; a number alone is judged even when the acceptance names a unit. Anything
else gives an error check: `the command printed no line`, `the last line is not a number: "<line>"`, the two unit
mismatches (`the last line has the unit "<unit>"; the acceptance has none` and `the last line has the unit "<unit>";
the acceptance has "<unit>"`), `the number on the last line is too long`, or `the number on the last line is too
large`. The exit status counts too: a command that ends with a non-zero status gives an error check, also when it
printed a number, with a detail such as `the command ended with exit status 3`. Watch out for a command such as
`grep -c`: it ends with status 1 when it counts 0.

Stored checks are `met`, `not met` and `error`. A goal without an evidence command is never stored as a check: it is
`unmeasurable`, shown with the reason quoted above.

`anjir2 goal show` prints `goal G-1 (active, set 2026-12-25 18:31)` on its first line, where the word in the brackets
is `met`, `active` or `blocked`. Then come the target, the decision with its question, details and answer, the evidence
and acceptance, and the check line: `not checked yet`, the latest check as
`met: 3500 at <sha> (2006-01-02 15:04, by hand)` or `met: 3500 at <sha> (2006-01-02 15:04, after T-7)`, an error check
as `error: <detail> at <sha> (2006-01-02 15:04, by hand)`, or the unmeasurable line. With no ledger or no active goal
it prints `no goal is set`. The state is computed when it is read: `met` when the latest stored check says met (goals
with evidence only); `active` while any task is open, working or review; `blocked` when none is and a task waits
stopped or ready or a decision is open; and `active` otherwise.

`anjir2 goal done --decision D-n` and `anjir2 goal clear --decision D-n` each need the user's answered decision whose
question starts with `goal: done G-1:` or `goal: clear G-1:`, that records a yes option, and whose answer chose that
option. Such a question is a permission question, so `--open` without `--yes-option` is refused. When the decision is
not that question or records no yes option, the refusal names the exact command to record it:
`record it with anjir2 decision add "goal: done G-1: <question with (a) yes and (b) no>" --open --yes-option a` (with
`clear` in place of `done` for `goal clear`). Success prints `goal G-1 is done: <target>` or
`goal G-1 is cleared: <target>`. With no active goal, so also after the goal ended, both commands answer
`no goal is set`.

When a task lands as done and an active goal names evidence, anjir2 starts one detached goal check for that task by
itself. The check never holds or fails the landing; if it cannot start, you get one warning on stderr,
`anjir2: goal check after T-n did not start: <error>`. When a goal with an evidence command is active, the manager gets
one line through `say` from `goal` after a landing when the new check is the first one or its result differs from the
latest stored check (which may be a check by hand); a changed line ends `; before: <previous result>`. `anjir2 goal
check` by hand prints its result and sends the manager nothing. The detached check logs to
`~/.anjir2/logs/goals-<hash>/check.log`.

You see the goal in `anjir2 goal show`; in the seat block of `anjir2 status`; at the start of a manager or architect
session, where the SessionStart hook prints the same block; and in the idle nudge for a blocked goal. The GOAL line of
the seat block reads `GOAL G-1 (active): <target> (D-7, only the user changes it; check: <check>)`, and
`GOAL: not readable: <error>` when the ledger cannot be read. The idle nudge for a blocked goal adds the clause
`; goal G-1: <target> is blocked: ask the user one question about it with anjir2 decision add --open`, with the target
cut to 120 runes. The clause appears only while no task is open, working or review. An open decision holds the
all-idle nudge, so there the clause comes with a stopped or ready task; the nudge after a finished or stopped task is
not held by it.

### Leftover processes

An agent can leave processes running, such as a development server or a test runner. anjir2 stops them when a task
lands, is applied, goes ready, stops, passes a `--brief-only` run or is closed, and when `anjir2 brief write` ends. It
takes the processes of the pane it closes, plus processes whose own parent is gone and that belong to the task: their
command line names the task's worktree or scratch folder, or they stand in one of those folders and a process below
them names it. The system gives a process whose parent is gone a new parent: process 1, or on Linux often the user's
own systemd (`systemd --user`). anjir2 looks below these two; when another program takes such processes over, they are
not found. It asks each process it finds to end and kills what is still there after 5 seconds. On Windows, a
process is ended at once, with no polite request (`internal/reap/signal_windows.go:11-13`), and working folders are
unknown, so an orphan is found only by its command line (`internal/reap/reap.go:1-7`; see [Windows](#windows)).

Then it looks again and records one line that starts with `reap: ` among the task's events, which `anjir2 show T-n`
prints. For example: `reap: stopped 1 process (pids 4242); checked, no process of this task is left`. The end of the
line is the result:

- `checked, no process of this task is left`: nothing was left at the second look.
- `still running after the stop: <pid> <command>`: these processes survived; end them yourself.
- `not checked: <reason>`: a step failed, for example the process list could not be read, so something may still run.
- `pid <n> left alone: "<command>" in <folder> names no mark in its tree`: this process only stands in the task's folder
  and nothing in its tree names that folder. anjir2 reports it and never stops it, since it can be your own shell.

The result never changes how the task ends. With `keep_panes = true`, a run that stops or goes ready keeps its
processes along with its pane, and no line is recorded. `anjir2 close` also prints the line. `anjir2 clean` and `anjir2
gc --closed` stop and look in the same way but only print on stderr and record no event; when they find nothing to
stop, they print only problems and processes left alone.

### Temporary folders

Each task gets a temporary folder `<os temp dir>/anjir2-<repo key>/T-n`, which the agent sees as `TMPDIR`. A review
round has its own folder `T-n.review` beside `T-n`, because a reviewer's copy and build can take gigabytes. The review
round's folder is removed when the round ends, unless `keep_panes = true`. A stopped task's `T-n` stays at first: it
holds the files the agents left there, such as copies, notes and saved test output, and a continue can still use it.
A later sweep can remove it under the rules below. The worktree, the branch and the ledger stay when the folder goes.

A done task and `anjir2 close` remove both folders. `anjir2 clean` removes both for done and closed tasks, except while
a hand run of the task is still running.

Two top-level keys in `.anjir2/project.toml`, above the first table, limit the temporary folders of stopped tasks:
`stopped_scratch_days` (default 7) and `max_scratch_gb` (default 20 GiB, per repository). Both take a whole number
from 0 to 1000; 0 turns the rule off. The watchdog does the removing and reads both keys when it starts.

- `stopped_scratch_days`: the watchdog removes `T-n` of a stopped task once its newest entry and the task's stop time
  are both at least that many days old.
- `max_scratch_gb`: the watchdog counts `T-n` and `T-n.review` of every task in the ledger, as file lengths. When the
  total is over the limit, it removes `T-n` of stopped tasks, oldest first by the later of newest entry and stop
  time, until the total is at or below the limit. A folder is removed under this rule only when its newest entry and
  the task's stop time are both at least an hour old.

A stopped task's `T-n` stays while a run of the task is running, a process of the task is still there or the check
for one fails, `keep_panes = true`, its `T-n.review` is still there, or its folder cannot be read. Neither rule
removes anything of a task that is not stopped. `keep_panes = true` stops these removals of a stopped task's `T-n`
but not the size check: with `max_scratch_gb` above 0 the watchdog still measures the folders and can log the warning
below.

The watchdog lists the tasks at most once an hour, and only after it has judged the last list, one task per tick. The
size check follows each list once that work is done, and one check can remove several folders. So folders can stay
over the limit for a while. In a dry run the size rule can name more folders than a real run would remove, because
nothing else is removed either and the total stays higher.

The existing rule for `T-n.review` of a stopped task does not depend on the two keys. That folder goes when nothing in
it changed for an hour, it can be read, no run is running, a check that succeeds finds no process of the task left,
and `keep_panes` is not true. For a done or closed task the watchdog removes both folders, unless a hand run is
running. A process that still belongs to the task keeps the folders.

A continue still works after the folder is gone. When `anjir2 continue` starts an agent (a writer, a fix or a
reviewer), it creates the scratch folder again, empty where it was removed. A continue that only lands creates none.
The old files do not come back.

The corrected brief of a `brief gaps: the corrected brief at <path>` stop is in `T-n` (the file is `brief.md`) and
goes with it. That stop has cause `brief`, which `anjir2 continue` refuses, so no continue writes the file again: copy
it before the folder goes. `--brief-fixed T-n` still works, because it compares with the brief text in the ledger. A
brief round stopped by an outside cause is different: its continue writes the corrected brief files again. The draft
a stopped `anjir2 brief write` leaves in its folder goes the same way.

Each removal is recorded as a task event. The line for `T-n.review` and for done or closed folders starts
`scratch: removed <name> (<size>), left behind after the task was <status>`; a dry run writes `scratch: would remove`
in its place. The two rules for a stopped task's `T-n` write:

- `scratch: removed <id> (<size>), the task was stopped and its folders were unchanged for <n> days or more`
- `scratch: removed <id> (<size>), the repository's temporary folders were over max_scratch_gb <n>`

A dry run writes the same lines with `would remove` instead of `removed`. When the total stays over the limit and no
folder can go, the watchdog log has a line starting `anjir2: watchdog: scratch sweep: ` followed by:
`temporary folders hold <size>, over max_scratch_gb <n>, and no stopped task's folder can be removed`. The board does
not take the task event lines as the task's last line or as an answer to a stop.

### anjir2 gc

`anjir2 gc [--project DIR] [--closed]` inspects and tidies the anjir2 worktrees root: the folder that holds each
repository's worktrees directory (the parent of the project's `worktrees_dir`, default `~/.anjir2/worktrees/`). It
prints the root, then one line per project folder with its size, largest first and ties broken by name; then, for
the repository it works on (the current one, or the directory named by `--project DIR`), one line per task folder
in that repository's own worktrees directory, each tagged with its ledger status or `untracked`. A size sums the
regular files of the folder and follows no symlink. A repository without a ledger lists the project sizes only and
removes nothing. The `untracked` tag on a listed folder only says its name is no task id of this repository: what
is safe from removal is decided by the ledger rows and the path check below, not by the tag. A configuration that
will not load, or a ledger or folder listing that cannot be read, stops the command with a `gc:` error and removes
nothing. One case prints the plain error instead: in a repository without a ledger, an unreadable worktrees root
stops the command with the read error itself, such as `anjir2: open <path>: not a directory`. A worktrees
directory that does not exist is listed as empty.

With `--closed` the command also removes the worktree folder and the branch of each ticket whose ledger status is
`done` or `closed` and whose stored path passes the same path test a close uses; the ticket's ledger record stays.
The removal pass skips a ticket silently, with no prompt, warning or result line, when its row cannot be read or
stores no worktree path, or when that stored path is missing, unreadable, or a symlink that points nowhere.
The listing is its own pass: a folder that is still there is listed with its status even when its row stores no path,
and a folder that is gone is not listed at all. gc never cleans a branch whose worktree folder is missing:
that retry belongs to `anjir2 close` and `anjir2 clean`. Before each removal gc tries to stop that ticket's
[leftover processes](#leftover-processes) and looks again; it prints the result and each problem on stderr, and the
removal goes ahead.
For the repository you are in it does not ask; for a `--project DIR` repository it prompts once per removal on stderr,
`anjir2: gc: remove <worktree> (<id>)? [y/N] `, and removes only on a yes line: `y` alone, either case, with any
surrounding spaces ignored; any other answer, or the end of input, keeps the folder and prints
`kept <id> (<worktree>): not answered yes`. A removal prints `removed <id> (<worktree>): <size> freed`.

A stored worktree is removed only when its stored entry is no link and it resolves, symlinks included, to
exactly the configured worktrees directory plus its own folder name; the removal runs on the path the ledger row stores, never on a name the
listing shows. A relative `worktrees_dir` in `.anjir2/project.toml` resolves against the repository directory
here and in the close's rule. gc applies this path test to every stored path the pass can read, folder or file;
for a `--project DIR` repository the prompt comes first, so the test runs only after a yes. A path that fails it,
such as a symlinked path, a deeper path or one that escapes with `../`, stays where it is, and gc prints
`anjir2: warning: <id>: worktree <path> is outside <dir>; left in place`. When the configured worktrees directory
itself cannot be resolved, the test cannot run: gc removes nothing and prints no warning or result line for that
ticket, though the process stop before it can still print its own stderr lines. When git fails to remove a
worktree that passed the test, gc prints `anjir2: warning: <id>: worktree <path> not removed: <error>` and goes
on with the next ticket.

### Ticket size

In `.anjir2/project.toml`, `[size] max_changed_lines` caps the changed lines in one task (default 600).
`max_package_lines` sets the package source line limit (default 400). `brief check` warns about packages over it.
Set either limit to `0` to turn it off. `exclude` lists path patterns that neither limit counts.

With the task limit on, split a brief when you write it if it holds more than one separately testable behaviour,
whatever its size, or if its non-test lines, generated and lockfile churn included, exceed half the limit. Test lines
do not count toward that half, but the total estimate includes them, and the limit itself still counts code and tests.
This rule is guidance in the seat skills: no command enforces the half. Decide a total over the limit before the
launch, by a split or by a yes for `--size-ok`, described next. A brief without a `## Size` section is refused either
way.

If a brief's estimate exceeds the task limit, `anjir2 run` refuses it before recording the task. To let one task
exceed that limit, pass `--size-ok D-n` with an unused decision whose answer is yes, from the user or a delegate.
With `architect_ok = true` under `[size]`, the architect can also give that answer. The question must start with
`size: run "<first line of the task, at most 80 characters>":` or, for `continue`, `size: continue T-n:`. A question for
the user or a delegate needs lettered options (see [Architect pane](#architect-pane)).
An unanswered or used decision is an error.

anjir2 also counts the real change once the writer is done, and stops the task when it is over the limit without such a
yes. A reviewer model can have its own limit (`max_changed_lines` under `[models."<model>"]`). For a reviewed task,
when no reviewer lane's cap covers the change, neither whole nor split into code and test files, or when it cannot be
split that way (a lane with no cap takes any size; `--reviewer-over-cap` turns this part off), the size stop adds
`that yes alone is not enough`: next to `--size-ok D-n`, the same `anjir2 continue` must name a reviewer that can take
the change, with `--reviewer-harness`, `--reviewer-model` and `--decision D-n`. That `--decision` may be the size
decision itself, when its answer is a yes and names the reviewer.

## Windows

anjir2 builds and runs on Windows x64 and arm64. The tests, `scripts/install_test.ps1` in Windows PowerShell 5.1 and
PowerShell 7, and `cmd/herdrcheck` against a real herdr v0.9.5 run in CI on both processors. Nobody has tried anjir2
by hand on a Windows computer yet.

What Windows needs:

- herdr and at least one harness on PATH, as on every system; see [Prerequisites](../README.md#prerequisites).
- Git for Windows. It supplies `git` and the `sh` that `test_cmd`, the gate and the goal evidence command run in:
  anjir2 uses `sh` from PATH if there is one, and otherwise Git's `bin\sh.exe` (`internal/gitx/shell_windows.go:12-28`).
  Without one, `anjir2 run`, `anjir2 continue` and `anjir2 resume` refuse and name Git for Windows
  (`internal/gitx/shell.go:11-13`, `cmd/anjir2/internal/app/run.go:110`, `cmd/anjir2/internal/app/continue.go:28`,
  `cmd/anjir2/internal/app/resume.go:36`).
- Windows PowerShell, through which anjir2 starts each agent in its pane (`internal/herdr/winline.go:39`).

What works differently:

- After an update of anjir2, the board ends with one line and must be started again (`cmd/anjir2/board.go:80-89`,
  `cmd/anjir2/internal/exewatch/exec_other.go:5-8`).
- Ctrl-Z ends the board's key input while the board stays up; Ctrl-C still ends it. Go's console read treats 0x1A as
  end of input (`cmd/anjir2/internal/term/keys.go:93-110`, `cmd/anjir2/internal/view/internal/live/live.go:114`,
  `cmd/anjir2/internal/term/tty_windows.go:136`).
- An argument whose only spaces are inside double quotes is refused with an error; a sentence with quoted words in it
  is fine. `"hello world"` and `x"a b` are refused; `say "hello world"` and `fix the "a b" and "c d" texts` pass
  (`internal/herdr/winline.go:116-122`, `internal/herdr/winline.go:160-174`).
- A `.cmd` or `.bat` program is not started with an argument that holds a newline or a double quote
  (`internal/herdr/winline.go:43`, `internal/herdr/winline.go:108-131`).
- A junction in a folder above the repository or the worktree makes the permission check refuse, because the root
  cannot be resolved (`cmd/anjir2/internal/app/internal/permcheck/permcheck.go:64-69`,
  `cmd/anjir2/internal/app/internal/permcheck/permcheck_windows_test.go:76-77`).
- anjir2 does not look for a Claude session's socket on Windows
  (`internal/deliver/claude_socket.go:74-82`, `internal/deliver/pi_dir_windows.go:54-55`). For a Claude pane the
  message goes to an inbox file and a pointer line is typed into the pane; a socket the session itself reports is
  still tried (`cmd/anjir2/internal/app/session_start.go:255`, `internal/deliver/deliver.go:146-148`).
- A Pi seat on Windows gets messages through a named pipe; the receiver part under
  [Install the skills](#install-the-skills) gives the details. Start Pi with `pi.cmd`: PowerShell's execution policy
  can block `pi.ps1`. Install the receiver with `anjir2 install pi` and run `herdr integration install pi`; without
  it herdr names no Pi session and nothing goes to the pipe (`assets/pi/anjir2-delivery.ts:487`,
  `internal/deliver/pi_native.go:77-83`). `ANJIR2_PI_SOCKET_DIR` must name a folder strictly below the home folder,
  with no link or junction on the way; a folder that breaks this rule is refused with a reason
  (`internal/deliver/pi_system.go:236-286`, `assets/pi/anjir2-delivery.ts:379`). A Pi pane takes no typed line
  (`internal/herdr/owner.go:390-399`), so a refused Pi message waits in its inbox file and the queue, as on macOS and
  Linux (`cmd/anjir2/internal/app/internal/loop/internal/seat/deliver.go:177-185`).
- A stop is a request, not a signal: `anjir2 stop` and `anjir2 watchdog stop` ask the other process to stop and it
  stops by itself (`internal/stopreq/send_windows.go:65-85`). An older anjir2 or a process in another logon session
  cannot be reached (`internal/stopreq/send_windows.go:61-63`).
- A leftover process is ended at once, with no polite request (`internal/reap/signal_windows.go:11-13`), and working
  folders are unknown, so an orphan is found only by its command line (`internal/reap/reap.go:1-7`; see
  [Leftover processes](#leftover-processes)).

## Test machines

By default the test commands run on the computer where you run anjir2. A repository can name one or more SSH hosts as
its test machines, and the test commands of each gate round then run there. The setting is stored in the repository's
ledger on that computer, not as a key of `.anjir2/project.toml`.

### Turning it on and off

```bash
anjir2 set tests.host a,b
anjir2 unset tests.host
```

The names are SSH names, tried in that order; one working machine is enough. `set` refuses an empty name in the list,
a name that starts with `-`, a name with white space (so no space after a comma) and the same name twice. An empty
value is accepted and means off.

anjir2 reads the setting at the start of each gate round, each landing on the base branch and each apply, so a change
reaches a running task at its next such step. A `--to-branch` or `--onto-branch` landing does not read it.

### What runs on the machine

The test commands of each gate round of a task run on the test machines: the first writing, a fix round and the
re-test at a continue. In each round they run in this order: the test command; the ticket's own extra test command,
only when the ticket has one and the test command passed; the `[required_tests]` command, only when the project sets
it, the ticket names required tests and the commands before passed.

Each command runs on the last commit of the task's worktree, sent as a clone of depth 1. No history reaches the
machine, and no uncommitted, untracked or ignored file reaches it. A test that needs history (older commits or older
tags) therefore fails there, and that red result counts. The same happens to a test that needs an ignored file or
folder, such as installed dependencies (`node_modules`), a build result or a local settings file: the test command
itself must install or build what it needs. This is what a project in another language meets first.

When the worktree has uncommitted or untracked files that git does not ignore (for example, files left by an earlier
test command), nothing is sent and that command runs on this computer.

Everything else stays on this computer: what the agents run by themselves, `anjir2 brief check`, the gate command, the
goal's evidence command, the test run of a landing on a moved base and the re-test of an apply onto a moved head.

### Order, limits and results

anjir2 starts each command at the first machine. It tries the next machine only when it cannot reach the one before:
ssh ends with status 255 and writes nothing to its standard output. A message on standard error does not change this.
When no machine is left, anjir2 runs the command on this computer.

When a machine gives no result for another reason, anjir2 runs that command on this computer and does not try the
later machines. Examples: the wait for the machine's turn runs out, or a program the run itself needs there (see
[What the machine needs](#what-the-machine-needs)) is missing. A dirty worktree has the same end, but anjir2 sees it
before it contacts any machine. None of these counts as a failing test.

A missing tool of the project is different: the test command itself meets it there. When that makes the test command
end with a status other than 0 (often 127), it is a red result, with no fallback to this computer.

A red test is a result: it is not run again elsewhere. So is a command over the time limit. The limit is
`worker_timeout_minutes`, per command. The gate log then ends with `remote test on a: exit status 1` or
`remote test on a: over the time limit`.

A machine runs one command at a time for each SSH user, whichever repository or computer sends it. A command waits up
to 20 minutes for its turn.

### The last run on this computer

With the setting on, the tests run once more on this computer before an ordinary landing (also the landing of a held
task), a merge landing and an apply. The machine may be another system or processor. If the setting cannot be read,
anjir2 counts it as on for this last run, because the gate may have run on a machine.

On an unmoved base (or a head that is the task's fork), this is the added run. On a moved base or head, the existing
test on the new commit already runs on this computer, and there is no second run. Both runs use a separate temporary worktree with
the task's change on the base or head, not the task's own worktree, so files that exist only in the task's worktree
are not there.

A red last run stops the task: nothing lands, and an apply leaves the main checkout as it was. `--to-branch` and
`--onto-branch` landings have no such run.

### What the machine needs

The machine runs Linux with systemd user services. It needs SSH login by key with no prompt at all: anjir2 uses
BatchMode, so ssh cannot ask about an unknown host key either. Log in once by hand first. The connect timeout is 10
seconds.

The machine needs `systemd-run`, `systemctl`, `sh`, `flock`, `git`, `tar`, `timeout`, `du`, `cut`, `find` and the usual
file tools (`mkdir`, `chmod`, `rm`, `ls`, `cat`, `sleep`).

The command's PATH is `~/.anjir2-tests/bin` followed by the PATH the service gets. No login shell runs, so a PATH line
in a shell startup file does not reach the command. Tools can be unpacked or linked into `bin` without administrator
rights. For Go, unpack a Go release in the user's home and link `go` and `gofmt` into `~/.anjir2-tests/bin`. For
another language, put its compiler or test runner and any tool the test command calls there in the same way. A
missing project tool makes the test command fail on the machine (often with status 127), and that is a red result
(see [Order, limits and results](#order-limits-and-results)).

Lingering is not needed. An SSH login starts the user's systemd manager when none runs yet (pam_systemd; see its
manual page), and that manager ends after the user's last session; anjir2 keeps its SSH connection open until the
result is back. `systemd-run --wait` only waits for the run: it does not start the manager. What is needed is a user
manager that runs during the SSH login. Without one, `systemd-run --user` fails and the command runs on this computer.

The command's HOME is `~/.anjir2-tests/home` and its TMPDIR is a folder of the run, so the SSH user's own tool
settings in the real home are not read through HOME.

### Environment and secrets

The project's `[env]` entries are sent to the machine and exported before each command; no other variable of this
computer is sent. `HOME`, `TMPDIR` and `PATH` are refused (`project.toml` refuses them already). The values are
written to a file there for the run, so put no secrets in `[env]`. A command there runs with the rights of that SSH
user.

### What stays on the machine, and removal

Everything is in `~/.anjir2-tests`: `bin` for your tools (anjir2 never empties it), `home` for tool caches, `runs` and
a lock file.

At the start of a run, when `home` is over 10 GiB, everything in it is removed, not only old files. `runs` keeps a
folder for each run; a run's folder is removed when the run ends, and a leftover is removed at the start of a later
run.

To remove everything again, unset the setting in every repository that names the machine, on every computer that uses
it; wait until the gate rounds that started before that have ended (`anjir2 ls` on each computer) and no run is
active or waiting for its turn under that SSH user; then delete the one folder. Unsetting does not stop a run already
sent, and the lock file and the run's files are inside the folder. On the machine, the command
`systemctl --user list-units 'anjir2-tests-*'` lists such runs.

Tool caches can hold read-only folders (Go's module cache does), so make them writable first:

```bash
chmod -R u+rwX ~/.anjir2-tests && rm -rf ~/.anjir2-tests
```

Linked tools outside the folder stay.

### Where to see where tests ran

Each gate round records at most one `gate-host` event. There is none when the setting cannot be read, when the round is
cancelled or ends in an error before its result is recorded, or when no command ran. Its text is `tests ran on a`,
`tests ran on b (a: unreachable)`, `tests ran on this computer (a: unreachable, b: unreachable)`, or the same with
another reason after a machine's name. Different texts of one round are joined with `; ` and the line is cut at 200
characters.

`anjir2 show T-n` prints each one as a `Gate: <text>` line, for example `Gate: tests ran on a`. The task's detail in
`anjir2 serve` holds it too, as long as it is among the task's last 200 events. There is no `anjir2 log` command.

The last run's lines are test events, so `anjir2 show T-n` prints them. On a moved base or head today's texts stay:
`land: <base> moved to <short sha>; the tests passed on the merge` and
`apply: <branch> at <short head> is not the fork; the tests passed on the merge`. On an unmoved base or fork head
they are:

- `land: last run on this computer at <base> <short sha>; the tests passed on the merge`
- a red one starts `land: last run on this computer failed, <base> <short sha>`
- `apply: last run on this computer at <branch> <short head>; the tests passed on the merge`
- `apply: last run on this computer failed on <branch> at <short head>: <test command>`
- the stop reason of a red one: `last run on this computer failed: tests fail on <base or branch> at <short sha>`

## Quota

For a launch, the project's `quota_cmd` takes precedence; otherwise anjir2 uses
built-in readers and the user's `~/.anjir2/quota.toml`. A top-level `cmd` in that
file overrides built-in lane reads. Either command can be anjir v1's `capacity.sh`.
A missing user file is normal. Malformed TOML warns at launch and makes lane
reads unreadable; unknown keys warn, and a wrong `[[inactive]]` entry gives one
warning and is left out. An unreadable lane ordinarily stays selected with a warning,
unless an `[[inactive]]` entry without `plan` ends it (see
[Subscription accounts](#subscription-accounts)). A lane whose own login the
provider refuses is skipped instead, as described after the paragraph on the
`quota_ask` threshold below.

The provider is the model prefix before `/`; without a prefix, `claude` means
Anthropic and `codex` means OpenAI. Other unprefixed combinations have no provider.
A provider and harness without a built-in credential source need a per-pair table.

| Provider and harness | Built-in credential source |
| --- | --- |
| Kenari or z.ai on pi | `~/.pi/agent/models.json`, under `providers.kenari.apiKey` or `providers.zai.apiKey` |
| OpenAI on codex | `~/.codex/auth.json` login and account ID |
| OpenAI on pi | Codex login first; pi's `~/.pi/agent/auth.json` OAuth login only if the Codex login file is missing |
| Anthropic on claude | The `~/.claude` profile |

For pi's OpenAI lane, anjir2 assumes the Codex login is the same ChatGPT account;
it does not verify that assumption. Other Codex login errors do not fall through to
pi. A warning or error for a pi run can say `read with the codex login`.

For machine output without named accounts, anjir2 reads a provider's harnesses
in name order, with `codex` before `pi`. It uses each login's account ID, or its
token if it has no account ID, to skip duplicate accounts in the lane. If codex
and pi reach the same account, only `codex` gets rows. If they reach different
accounts, pi's borrowed login gets its own rows as `pi:codex-login`. For example, `[credential.openai.codex]` can point codex at a different login
while pi borrows the built-in Codex login. If anjir2 cannot read the borrowed
login, `pi:codex-login` gets its own failed row alongside the `codex` output.

Quota belongs to an API key, not to the harness whose file holds it: a source with `pi_key`, `key_file` or `env`,
such as Kenari's and z.ai's keys in pi's `models.json`. When a provider's key sources come to one key, its rows
carry no account: `account=-` in machine output, the lane alone (`kenari`, `zai`) in `anjir2 quota` and the board,
and the display name alone (`Kenari`, `GLM`) on the dashboard. Two different keys keep the harness as the account (`kenari opencode`, `kenari pi`), so each
key keeps its own rows.

On a failed ChatGPT usage request, Codex credentials, including borrowed ones,
can use the newest Codex rollout as a stale reading. It counts for launch with a
warning naming its time; it is not fresh API data. A stale machine row causes
exit 3. To give pi its own quota login, set `[credential.openai.pi]`. The codex
lane's own login is the exception in the quota checks of `run`, `continue` and
`resume`: when its usage request gets HTTP 401 or 403, the lane is treated as a
refused login (see below), even if a readable rollout exists. `anjir2 quota`,
`anjir2 quota --machine` and the dashboard still show the rollout reading for it.
A rollout that is malformed is an unreadable read instead: the lane is kept with a
warning, and those views show no rollout reading. If an `[[inactive]]` entry without
`plan` names the provider, the malformed read counts as ended (see
[Subscription accounts](#subscription-accounts)).

Pi's Kenari and z.ai keys can be literals or whole `$NAME`/`${NAME}` environment
references; `$$` and `$!` escape the leading character. A leading `!` command is
refused, not executed. Pi's `auth.json` is not read for these two providers.

### Claude profiles

The profile directory must exist. On macOS anjir2 reads its Keychain item first,
then `<profile>/.credentials.json` if the Keychain read does not supply a token.
The default item is `Claude Code-credentials`; another absolute profile path uses
a suffixed Keychain item: that name, a hyphen and the first eight SHA-256 hex digits
of the absolute path. An expired Keychain token does not fall through to the file.
`/usr/bin/security` has a 5-second timeout; macOS may show an access dialog before
the read falls through. Off macOS only the file supplies the token. The existing
no-login warning still says `no Claude login in the Keychain item <item> or <profile>/.credentials.json`.

A writer seat's `claude-home`, falling back to the code-writer seat setting, sets
`CLAUDE_CONFIG_DIR` for a Claude writer and selects the profile for its quota read,
including a login stored only in its suffixed Keychain item. A reviewer seat can also
use `anjir2 set seat.<reviewer seat>.claude-home <absolute path>` to set
`CLAUDE_CONFIG_DIR` for its Claude brief, review and verification panes and search that
profile first for provider errors (no writer-home fallback; unset keeps the pane's own
environment). Quota reads for a reviewer's brief round, review and verification use
that reviewer seat's home. The quota reads that clear a stored provider block or bring a passed-over lane back also
use that reviewer seat's home. A `continue` reads the home of the stage it starts:
the stored writer home for a writer stage, or the reviewer seat's home for a
reviewer stage. Spec reads and plain `anjir2 quota` or `anjir2 quota --machine` bind
no seat home. `anjir2 quota --seats` reads the lanes of a writer or reviewer seat
with that seat's Claude home (for `brief-reviewer`, the home of the writer's
reviewer); the spec, brief-writer and hand seats bind none, and a project
`quota_cmd` takes no home. To read a selected
home first for those unbound reads and list it in quota output, configure both the
selected home and the default profile below. This is separate from the repository's
`claude.home` install setting; an inherited `CLAUDE_CONFIG_DIR` is not a quota source.

```toml
# ~/.anjir2/quota.toml
[credential.anthropic.claude]
config_dirs = ["~/selected-claude-home", "~/.claude"]

[credential.kenari.opencode]
env = "KENARI_API_KEY"
```

Each `credential.<provider>.<harness>` table replaces that pair's source whole.
Choose exactly one source: `file` with a dotted JSON `token` path and optional
`expires` path, `key_file`, `env`, or Anthropic-only `config_dirs`. A leading
`~/` expands to the user's home. Anthropic and OpenAI refuse `key_file` and `env`:
an API key has no plan quota.

The default Claude reader checks the profile after acquiring a login and before
reading usage. Only credentials with a `ConfigDir` are checked; token-only credentials
and an empty gate path bypass the check. A definite inactive subscription without
Max or Pro is unusable; missing or wrongly typed required fields give no verdict.
The separate `~/.anjir2/lane-liveness.json` cache keeps a usable verdict for
6 hours and a not-usable verdict for 5 minutes; an entry exactly that age is stale.
If a refresh fails or gives no verdict, an existing valid entry is reused at any
age, including an unusable verdict. With no entry, usage proceeds. A cache write
failure is ignored. A not-usable Claude harness login reads as 0 percent with the words
`subscription not active`; plain `anjir2 quota` and the board show it that way,
`--machine` prints no row for it and does not count it toward exit 3, and the
dashboard hides it. A named account that has ended keeps its failed row in
`--machine` (see [Subscription accounts](#subscription-accounts)). A lane read warns once per text per process with
`warning: quota: <login>: subscription not active; read as 0 percent left`. A
canceled account whose login has expired is listed the
same way once a stored not-usable answer exists, while a lane read still reports the
expired login. Login and profile/usage reads never refresh or write the login; the
liveness verdict cache is a separate write. The Claude endpoints are undocumented.

The built-in Claude reader also shares its usage answer between processes through
`~/.anjir2/claude-usage.json`. The file holds, per Claude config dir, the window names,
percents, reset times, the read time and the time of the last HTTP 429. It holds no token
and no account name, is written with mode 0600 and is safe to delete. An answer under
2 minutes old is used with no usage request. An answer under 10 minutes old is used after
exactly these usage request failures: HTTP 429, a network error, a timeout, and a response
cut off before its end (`io.ErrUnexpectedEOF`). Every other failure is shown, never replaced.
For 1 minute after a stored 429, later reads of the same config dir send no usage request:
they use an answer under 10 minutes old or report HTTP 429. An answer whose reset time has
passed is not used.

Every command and screen that reads the built-in Claude quota of a config dir shares this
answer. A token credential, a `[provider.anthropic]` table that differs from the built-in
one and a `cmd` provider do not share it. The login and profile checks still run first.

The read time shown with an account (`read_at` in machine output, `updated` in a dashboard
block header) is the time of the real read. `r` in the dashboard can show an answer up to
2 minutes old. After a new login in the same config dir, the old account's numbers show for
up to 2 minutes, and up to 10 minutes while the new reads fail in the ways above. A reused
answer can clear a stored provider block, so a clear does not always come from a new read.

A lane with 0 percent left is not started, even with consent. The threshold comes from `quota_ask` in
`[models."<model>"]`, then from the top-level `quota_ask` in `.anjir2/project.toml`, or from the default of 10 percent
if neither is set. Both settings accept 0 to 100. Set `quota_ask = 0` to never ask about low quota and skip the lane on
quota grounds only at 0 percent left. Below the threshold, anjir2 tries other candidates in order, including when a
lane was named explicitly: the roster for the seats of the writer and reviewer roles, and the seat's own `lanes` for
any other seat. The spec lane always falls back in the spec seat's own `lanes`, even when that seat also fills the
writer or reviewer role. With a `models` list on the writer or reviewer seat, only the roster lanes that list allows are
candidates, and a lane named by a flag or a setting that the list refuses is refused before any quota fallback, with
`seat <seat> takes only the models <models>; the lane gives <lane>`. If none qualifies, it asks when quota remains and
refuses when all are empty. Use `--quota-ok
D-n` only with an explicitly recorded user yes: answer the question with `--option a`. `--quota-yes` marks a yes only
on an old question without lettered options; existing identity and consumption checks apply. The old `quota_threshold`
is refused.

At launch a reviewer alternative with 0 percent left is kept, with
`quota: reviewer alternative <lane> has 0 percent left now; kept, and a review round that reaches it reads its quota
again`; a reviewer alternative whose login is refused or that is under its ask line is dropped, with
`quota: dropped reviewer alternative <lane>: not logged in (HTTP <status>)` or
`quota: dropped reviewer alternative <lane>: <n> percent, under its ask line <m>`. A brief round alternative drops only
a refused login.

A lane whose own login the provider refuses is never taken, even with the user's yes, and when every lane passed over
is refused or at 0 percent, anjir2 refuses without asking. This happens when the usage
request gets HTTP 401 or 403 with the harness's own login from its built-in source: the Claude profile (for a pane
with a Claude home, that home's own profile), the Codex login in `~/.codex/auth.json`, or pi's own Kenari or z.ai key
in `~/.pi/agent/models.json`. The lines name the lane and the status:

- a roster pick prints `skipped lane: <harness>/<model>: not logged in (HTTP <status>)` and tries the next lane;
- a lane named by a flag, a setting or the seat falls back to another lane that passes the check and prints
  `quota: <lane>: not logged in (HTTP <status>); falling back in <list> order to <lane>`; when no other lane
  passes, no such line is printed and the launch stops as for the lanes a pick passes over, above;
- `anjir2 continue` stops with
  `quota: <lane>: not logged in (HTTP <status>); the continue at <stage> needs it: log in, then continue again`;
- a reviewer round of `run`, `continue` or `resume` stops with
  `no reviewer lane started: quota: the <stage> round's lane <lane>: not logged in (HTTP <status>); log in, then continue again`.

These logins are never treated as refused: a login that pi's OpenAI lane borrows from Codex, pi's own OpenAI login,
and a credential from a `[credential.<provider>.<harness>]` table (also one whose `config_dirs` names the pane's
Claude home). These failures are never treated as a refused login either: a network error, an HTTP 5xx answer and an
expired login. A read that fails for one of these reasons warns and keeps the lane, as above, unless an `[[inactive]]`
entry without `plan` names that provider (and harness, if set): then the read counts as ended and the lane is skipped
as `subscription not active`. A `quota_cmd`, the top-level `cmd` and a command provider read no login, so they never
skip a lane as a refused login.

### When a provider or an account runs out

**At launch.** When the chosen lane falls back for quota, the launch prints one line on stderr for each replaced lane,
and sends one desktop notification per run for the first replaced lane only. The notification title is
`anjir2 <repo folder name>: a lane fell back`, and its text is the line without `quota: `. The lines are:

- `quota: <lane> has 0 percent left; falling back in <order> order to <lane>`
- `quota: <lane>: not logged in (HTTP <status>); falling back in <order> order to <lane>`
- `quota: <lane> has <n> percent left, under its ask line <m>; falling back in <order> order to <lane>`
- `quota: no workstation of seat <seat>'s actor passes its quota check; falling back in <order> order to <lane>`

`<order>` is `roster` or `seat`. The task stores one dispatch event per replaced lane,
`launch lane: <from> -> <to>: <reason>`, or for a seat whose actor has no usable workstation,
`launch lane: seat <seat> -> <lane>: no workstation of its actor passes its quota check`. `anjir2 show` does not print
dispatch events.

**A round during a task.** Before each reviewer round (the brief round, a review, each split review and a verification),
anjir2 reads the round's lane again with the reviewer seat's `claude-home`. At or above the ask line, unreadable, or
unchecked, the round starts. A lane under its ask line without the user's yes, or a lane whose login is refused, stops
the round even when other lanes remain. The stop reason starts `no reviewer lane started: quota: `; for a lane under its
ask line the task records one open question and a later `anjir2 continue T-n --quota-ok D-n` resumes the round.

At 0 percent left a review, brief or verification round that has another lane moves to the next lane without opening a
pane, and the `lane` event is `lane <review|brief|verification> <from> -> <to>: 0 percent left`. At a provider block the
round ends the reviewer's run, closes its pane unless `keep_panes = true`, and moves with
`lane <kind> <from> -> <to>: provider blocked (<label>)`. A reviewer that stays idle twice also moves, with
`lane <kind> <from> -> <to>: reviewer idle twice (stall after <duration>)`. Each lane runs at most once per round. A
review's next lane must also fit the changed-line cap and its `not_during` window.

The check of a fix stays on the model that reviewed. It may run on another lane with that same model, never on another
model. An earlier lane of that model that is usable again goes first, then the reviewer's lane, then the later ones.
With only one lane of that model, 0 percent or a provider block stops it, and it does not look at a stored provider
block: it starts on that lane.

When no lane is left, the stop reason depends on what happened:

- A single lane at 0 percent: the stop reason starts `no reviewer lane started: quota: ` and continues
  `the <stage> round's lane <lane> has 0 percent left; continue after its reset; this run keeps the account it started
  with, and after an account switch only a new anjir2 command uses the new one`.
- Several lanes and none started: `no reviewer lane started: <lane>: 0 percent left, ...; worktree kept`. Each lane is
  named with its reason, for example `<lane>: 0 percent left` or
  `<lane> skipped by the provider block of <time> (<label>)`, and a lane no rule picked follows `; not picked: ` with
  `(changed-line cap or not_during)`. A continue that started no agent run and whose stop reason starts
  `no reviewer lane started: ` does not count toward the three continues.
- After a lane ran: `provider error: <label>; no reviewer lane left (tried: <lanes>); worktree kept`, or for an idle
  reviewer `stalled: reviewer idle for <duration> after the interrupt; no reviewer lane left (tried: <lanes>); worktree
  kept`. A skipped lane adds `; skipped: <lanes>`.

A stored provider block makes review rounds skip a lane whose provider blocked a run less than 6 hours ago, in any task
and seat: `lane <kind> <lane> skipped: provider blocked at <time> (<label>)`. A later done run of that lane ends the
block, and so does a quota read above 0 percent:
`lane <kind> <lane> block of <time> cleared: quota reads <n> percent left`. For Claude a
reused shared answer can clear the block (see [Claude profiles](#claude-profiles)). A lane the command line named with its
decision starts inside its block, with
`lane <kind> <lane> started inside the provider block of <time> (<label>): named by <decision>`.

Before a code review round, the first lane the launch passed over for quota that now has quota at or above its ask
line, no stored block and no `not_during` window becomes the reviewer again:
`lane review <from> -> <to>: quota is back (<n> percent left)`. This does not happen with `--reviewer-over-cap` or a
lane named with its decision, and the brief round does not do it.

A continue at 0 percent goes on when its review or brief round has another lane, or its check of a fix has another lane
of the same model; otherwise it is refused with
`quota: <lane> has 0 percent left; the continue at <stage> needs it: continue after its reset`. A refused login refuses
it with `quota: <lane>: not logged in (HTTP <status>); the continue at <stage> needs it: log in, then continue again`.

### Subscription accounts

To show subscriptions by name, add `[account.<provider>.<name>]` tables to
`~/.anjir2/quota.toml`. An account is one login; a second subscription needs its
own login file (for Codex, use a second Codex home logged in to that subscription).

```toml
# ~/.anjir2/quota.toml
[account.openai.A]
file = "~/.codex/auth.json"
token = "tokens.access_token"
account_id = "tokens.account_id"

[account.openai.B]
file = "~/.codex-b/auth.json"
token = "tokens.access_token"
account_id = "tokens.account_id"
```

An account table takes the same keys as a credential table: `file`, `token`,
`expires`, `type`, `account_id`, `key_file`, `env` and `config_dirs`. A leading
`~/` in a path expands to your home directory. An unknown key produces a warning
that names its table. anjir2 skips a table with more than one `config_dirs` entry
and warns about that table. It also skips all accounts for an unknown provider or
a command provider, with one warning per provider for that omission.

For a provider with account tables, `anjir2 quota --machine` shows one set of
rows per account in name order, labeled `account=<name>`. The board uses the
same account readings in that order for the providers it shows. Each account uses
its own login, and neither view shows rows for that provider's harness logins.
A missing, expired or refused login leaves one failed row in machine output with
`state=unknown` and a `reason=...` field. The board shows the failed account as
`unreadable (<reason>)`. An ended account shows `subscription not active` in plain
`anjir2 quota` and on the board instead, not `unreadable (<reason>)`; `--machine`
keeps its failed row. A named account never falls back to a Codex rollout,
whatever its name. Account tables only affect quota display. The quota check
before a run still uses the credential source for that run's harness.

**Inactive subscriptions.** Add `[[inactive]]` tables to `~/.anjir2/quota.toml` to
declare that a subscription has ended. Each table takes `provider` (required) and
the optional `harness` and `plan`; every value must be a non-empty string, and
`provider` is the provider name (`anthropic`, `openai`, `kenari`, `zai` or an added
provider), not a harness. A wrong
entry, an unknown key or a single `[inactive]` table included, gives one warning and
is left out; the rest of the file still loads. A TOML syntax error fails the load.

With `plan`, the entry applies while a read succeeds and reports that plan, written
as anjir2 shows it (`Free`, `Max 5x`), case ignored. A failed read does not match,
and a command provider reports no plan, so such an entry never matches it. Without
`plan`, the entry applies while the quota cannot be read, for any reason, a network
error included. An entry stops applying by itself when another plan is reported or
the quota reads again; the entry stays in the file. `harness` limits an entry to that
harness's lanes; in quota output it also reaches a row of the same login, such as a
named account. No entry applies under a top-level `cmd`, and a project `quota_cmd`
replaces the built-in reader for launches.

A matching entry reads the lane as 0 percent left, so the lane is not started. A list
pick prints `skipped lane: <harness>/<model>: subscription not active`, and stderr
prints `warning: quota: <login>: subscription not active; read as 0 percent left`,
once per text per process. The fallback, review-round and continue lines keep their
`0 percent left` wording.

### Quota providers

anjir2 reads plan quota from usage endpoints described by provider tables. The
built-in tables are `anthropic` (lane `claude`), `openai` (lane `openai`),
`kenari` (lane `kenari`) and `zai` (lane `zai`). They and the built-in credential
sources listed above live in `internal/quota/internal/provtable/providers.toml`.
A lane is the name used in quota output. A model uses quota from the provider
named by its prefix before `/`, so `acme/model-x` uses `acme` quota. Without a
prefix, the `claude` harness uses `anthropic` quota and `codex` uses `openai` quota.

A `[provider.<name>]` table in `~/.anjir2/quota.toml` adds a provider or replaces
the built-in table of that name whole. A replacement must keep the built-in lane;
a table naming another lane is left out. Lane names start with a lower-case letter
or digit and contain only lower-case letters, digits and `-`. Two providers cannot
share a lane. Machine output puts `claude`, `openai`, `kenari`, `zai` first, then
the added lanes sorted by name.

If `[provider.openai]` says `lane = "chatgpt"`, anjir2 reads it as lane `openai`
and warns you to write `lane = "openai"`.

An HTTP provider table takes these keys:

- `lane` and `url`: the URL must use HTTPS, have a host, contain no username or
  password, and have no placeholders.
- `headers`: request headers whose values can contain `{token}` and `{account_id}`.
  No other text in braces is allowed.
- Exactly one window form: `window`, a list of `{ path, name }` entries at fixed
  dotted paths; `list`, a path to an array with one window per item; or `keys`, a
  path to an object with one window per member. Paths are dotted, and `list = ""`
  or `keys = ""` reads the top of the response body. With `list`, `name` is the
  path to the item's name, optional `names` maps raw names, and `name_other` names
  an unmapped item using `{path}` placeholders read from that item. With `keys`,
  optional `names` maps member names; unmapped names stay unchanged.
- With `window`, an entry whose value in the response is missing or null is left
  out, and the read fails when none is left.
- Optional `window_seconds`, valid with `window` only, is the dotted path, relative
  to each window, of its length in seconds. A length of one or more whole minutes
  names the window: `5h`, `1wk`, `1mo`, otherwise a number with `mo`, `wk`, `d`,
  `hr` or `min`. Without such a length the window keeps its configured name, the
  `name` of its `window` entry. When two windows of a response would get the same
  name, all of them keep their configured names. The built-in openai table uses
  `limit_window_seconds`.
- Exactly one measure: `used_pct`, or `used` with `limit`, or `used` with
  `remaining`. These paths are relative to each window.
- Optional `resets`, the reset time's path, with `resets_format` set to `unix_s`,
  `unix_ms` or `rfc3339`.
- Optional `plan`, the dotted path of the plan name in the response body. The built-in
  tables read openai `plan_type`, kenari `plan.name` and zai `data.level`. Only a JSON
  string counts, shown with underscores as spaces and each word capitalised (`max_5x`
  shows as `Max 5x`). After that, a character that is not printable or more than 40
  characters shows no plan, as does any other value; a plan never fails the read. The dashboard shows the plan after the account.
- Optional `color`, the provider's dashboard colour as `#rrggbb`. The built-in tables set
  anthropic `#d97757`, openai `#4cc79f`, kenari `#ffcd00` and zai `#6f9dff`. The anthropic and
  kenari colours are the main colour of each provider's logo. The openai and zai logos are
  black and white, so openai and zai keep colours that show on dark and light terminals. The dashboard
  draws the header's name and plan (bold), the filled bar cells and the percent in the
  nearest of the terminal's 256 colours; empty cells are faint. Under 60 columns only the
  name takes the colour; a row cut at the right edge gets no provider colour on its name,
  while its `●`, if it fits, keeps the status colour. A provider without `color` is drawn
  plain. Any other value, `""` included, gives a warning naming the file and provider and
  draws that provider plain; its quota still reads.
- Optional `display`, the provider's name on the dashboard, for example `display = "Qwen"`.
  The dashboard shows it in place of the built-in name (`Claude`, `OpenAI`, `Kenari`,
  `GLM`) or, for an added provider, in place of the lane. It must be a string of 1 to 40
  printable characters, not only spaces. Any other value, `""` included, gives one warning
  naming the file and provider, and the dashboard shows the built-in name or the lane
  instead; the table is kept and its quota still reads. Machine output does not show the name.

An HTTP provider reads its token from `[credential.<provider>.<harness>]`, using
`file` with `token`, `key_file` or `env` as described above. Only `anthropic` and
`openai` refuse `key_file` and `env`, because their API keys have no plan quota.
Without a credential table or built-in source, the provider's machine row fails
with `no-key`.

A command provider takes only `lane`, `cmd` and the optional `color` and `display`, and needs no credential. anjir2
runs it without a shell, with a 10-second timeout and `ANJIR_QUOTA_PROVIDER` and
`ANJIR_QUOTA_LANE` set. It prints one window per non-blank line: `window=<name>`
with `used_pct=<0-100>`, or with `used=<n> limit=<n>` (non-negative whole usage,
whole limit above zero). A line can also have `resets=<RFC 3339 time>` or
`resets=-`. Window names start with a letter or digit and contain only letters,
digits, `.`, `_` and `-`. An unknown key or a key given twice is an error naming
the line; output with no window line is also an error. A command can report a failed
login, a missing key or an ended subscription by printing `error=login-expired`,
`error=no-key` or `error=not-subscribed` as the only non-blank line of its stdout and
ending with status 0; the row then has that reason, and `not-subscribed` reads as
ended. Any other value, or the `error=` line beside another non-blank line or key,
gives reason `error`. A status other than 0 discards the output. The command's stderr
is never read or shown. Machine rows use account `cmd`, and a failed command produces
one failed row for its lane.

A provider table with an error is left out with a warning naming the file and
table. An unknown key in a kept table produces a warning. Among provider-table
content errors, only a TOML syntax error fails the load.

This example adds an HTTP provider with an environment credential for pi and a
command provider. The endpoint and command path are placeholders to replace with
your own. `cmd` is split on whitespace with simple double quotes for grouping,
without escaped quotes; `~` and `$NAME` are not expanded, so the example uses an
absolute command path.

```toml
[provider.acme]
lane = "acme"
url = "https://api.acme.example/v1/usage"
headers = { Authorization = "Bearer {token}" }
window = [{ path = "limits.daily", name = "1d" }]
used_pct = "percent_used"
resets = "reset_at"
resets_format = "rfc3339"

[credential.acme.pi]
env = "ACME_API_KEY"

[provider.local]
lane = "local"
cmd = "/usr/local/bin/local-quota"
```

### Inspect quota

```sh
anjir2 quota
anjir2 quota --machine
anjir2 quota --seats
```

Plain `anjir2 quota` and `anjir2 quota --machine` need no repository. They read
built-ins, per-user credential tables and `[provider.<name>]` tables, including
command providers. Those two forms use neither the top-level `cmd` in
`~/.anjir2/quota.toml` nor the project's `quota_cmd`.

Plain output gives usage, reset and state or an unreadable reason, and exits 0. An
ended row prints `<lane> <account>: subscription not active`, or
`<lane>: subscription not active` without an account. Plain output shows a
provider's short code beside `parse` as `unreadable (parse, code <c>)` when the
top-level `code` of the provider's answer is a number or a string of 1 to 32 ASCII
letters, digits, `_`, `-` or `.`; the board shows it too, and machine output does
not print the code.

Machine output uses `capacity.sh`-compatible `key=value` rows, in order `claude`,
`openai`, `kenari`, `zai`, then added lanes sorted by name, one per window or failed
credential; Kenari includes `remaining_rp` and z.ai includes `used` and `limit`.
Reasons are quoted when needed. Machine mode exits 3 if any emitted row is not `ok`;
a declared ended row and a `not-subscribed` row have
`state=unknown reason=not-subscribed` and exit 3, while the not-usable Claude login
of [Claude profiles](#claude-profiles) prints no row and does not count.

Malformed user TOML is a command error for plain and `--machine` only.

`anjir2 quota --seats` needs a repository and cannot be used with `--machine`. It
reads its lane states as a launch does: the project's `quota_cmd` wins, else the
built-in reader, where a top-level `cmd` applies. It does not read
`CAPACITY_SECTIONS`, and the `no quota table for provider <name>` warning is not
printed for it. With a `~/.anjir2/quota.toml` that does not load, it warns, ends
with `unused accounts: not checked, ~/.anjir2/quota.toml does not load` and exits
0; without a project `quota_cmd`, the lanes it reads show
`unreadable (error), launches with a warning`.

Per seat, `--seats` prints the seat name, each lane and each failover lane with its
state, then `takes: <harness>/<model>`, or `refused: <reason>` when a launch would be
refused (a reviewer seat whose writer has no lane prints the writer's refusal). The
states are `harness <name> is unknown`, `harness <name> is not installed`,
`not in the seat's models`, `the writer's model`, `the brief author's model`,
`not during <window>`, `no quota check`, `unreadable (<reason>), launches with a
warning`, `not logged in (HTTP <status>)`, `subscription not active`,
`0 percent left`, `<n> percent left, under its ask line <m>`, and
`<n> percent left`. A usable non-failover lane adds `; not tried for this seat` when
the seat is refused, or when it comes before the lane the seat takes. A lane whose
last run stopped on a refused login adds `; login refused in its last run, <time>`;
nothing is skipped for it, and a later done run removes the note.

After the seats, `--seats` prints one `unused:` line per readable account that no
seat uses. The line names the account and says what to add: the `.anjir2/project.toml`
lane, for example
`unused: zai pi: add { harness = "pi", model = "zai/<model>" } to .anjir2/project.toml`,
or the `claude-home` setting, for example
`unused: claude claude:b: set seat.<seat>.claude-home to <dir> for a seat that runs claude`.
When a lane a seat names cannot be read, the line ends
`; may be in use: the login of <lane> cannot be read` if that lane has the account's
provider, or no provider at all. These lines come from the
built-in account reads, also when a project `quota_cmd` reads the lane states. With
a `~/.anjir2/quota.toml` that does not load, one line says they were not checked.

See [Quota in the design](design.md#8-quota-u8) for sources and details.

Inside a repository, `anjir2 quota` and `anjir2 quota --machine` also print one warning on stderr for each provider
without a quota table that the project's roster or a seat's `lanes`, `failover` or `models` lists name:
`warning: no quota table for provider <name>: looked for [provider.<name>] in <path> and the built-in tables`.
A non-blank top-level `cmd` in `~/.anjir2/quota.toml` counts as a reader for every provider. The warning needs a
`~/.anjir2/quota.toml` that decodes or is absent, and project settings that can be read. To fix it, add a valid
`[provider.<name>]` table to `~/.anjir2/quota.toml`, in the HTTP or command form described under
[Quota providers](#quota-providers). An empty table is not enough: a table with an error is left out with a warning.
An HTTP provider also needs a credential.

`CAPACITY_SECTIONS` picks the lanes as anjir v1's `capacity.sh` does: a comma list of v1
section names gives those lanes in that order, in plain and machine output only;
`--seats` does not read it. The names are
`claude`, `codex` and `chatgpt` (both the `openai` lane), `kenari` and `zai`; blanks around a
name and empty names are skipped, and a repeated name repeats its lane. Unset, every lane is
read. A value that leaves no name prints `capacity: CAPACITY_SECTIONS selects no section`, and
an unknown name prints `capacity: unknown section: <name>`; both exit 2.

```sh
CAPACITY_SECTIONS=claude,kenari anjir2 quota --machine
```

### Dashboard

```sh
anjir2 dashboard
anjir2 dashboard --compact
anjir2 dashboard --full
```

`anjir2 dashboard` reads the machine lanes with `CAPACITY_SECTIONS` unset, the same
built-in read as `anjir2 quota --machine`, and shows only accounts whose subscription
has not ended, live in the terminal, as one bar per window. An account that ends
while the dashboard runs disappears at the read that says so; one failed read does not
bring it back; a read with a reading shows it again. It reads at
start and then every 5 minutes, and redraws every second and when the terminal is resized.
Keys: `q` or Ctrl-C quits; `r` reads at once, at most once a minute. For Claude, `r` can show a
shared answer up to 2 minutes old (see [Claude profiles](#claude-profiles)). A row's status is `ok`,
`stale` or `waiting…`. When every read of an account fails, the account keeps its last reading,
marked `stale`; an account with no reading yet, or whose reset time has passed, shows `waiting…`.

From 60 columns each account is a block: a header line with the provider's name (`Claude`, `OpenAI`, `Kenari`,
`GLM`, or the lane of an added provider), the account, ` - ` and the plan when one is known, `updated` with the time
of its reading, and its status; then one row per window with the bar, the used percent, the time left to the reset
(`3h48m`, `4d9h`, `-` without a reset time) and the row end: Kenari's remaining rupiah, GLM's used and limit counts,
or the source (`api`, `rollout`, `cmd`). At 80 columns and more, bars take the columns the widest row leaves, from
8 to 30 cells, and text stays whole. Under 80 columns percents print whole, the header time drops its seconds, the
status shows as a coloured `●`; names are not shortened. Under 60 columns each account takes one line with no
header, bar or reset time: its name, the `●` (`~●` when stale), each window's percent and the source; the title
carries the read time. `--compact` draws the
under-80 form on a wider screen; `--full` draws bars of 30 cells at every width, cutting long rows
at the right edge. The two flags together are a usage error.

## Spec tier

Use the spec tier for a multi-session build: work too large for one session, or a requirement that needs a spec and an
ordered set of tickets before code is written. It is chosen by `--tier spec`, or by the `multi-session` fact
(`--facts multi-session`); no new flag is needed. A spec build costs two extra agents (spec-writer and plan-writer)
before the children start, so a one-session task stays one-shot or reviewed.

The spec tier is off by default. To use it, set this top-level key in `.anjir2/project.toml`:

```toml
spec_tier = true
```

With the key set, start a spec build with `anjir2 run "build the settings page" --tier spec` or
`anjir2 run "build the settings page" --facts multi-session`.

When the key is absent or set to `false`, `anjir2 run` refuses any run that would use the spec tier. That covers
`--tier spec`, the `multi-session` fact, and a writer seat whose `tier` under `[seats.<name>]` is `spec`, which raises
the run to the spec tier. The run is refused before anjir2 reads the quota or starts a worktree or an agent. The error
names what asked for the spec tier and tells you how to turn it on, for example:
`run: --tier spec asks for the spec tier, which is off; set spec_tier = true in .anjir2/project.toml to use the spec tier`.
For a seat, the error starts with `run: seat <name> needs at least the spec tier`. `anjir2 continue` (a dry run too)
and `anjir2 resume` refuse a stored spec-tier task the same way.

Turning the key on does not let you continue or resume the spec task itself. `anjir2 continue` still refuses it
because its tickets run as tasks of their own, and `anjir2 resume` still refuses it; each ticket can be continued or
resumed like any other task. The spec code and seats are compiled
into anjir2 in every repository, whether the key is on or off.

The spec phase and the plan phase run inside the task's own worktree, in `.anjir-plan/`: the spec-writer writes
`spec.md`, then the plan-writer reads it and writes `tickets.toml` (1 to 12 tickets, with blocking edges). Nothing is
committed there; both files are copied into the task's inbox folder, `.anjir2/inbox/<task>/`, and the phase's worktree
and branch are removed. Both agents use one lane, the spec seat's. Without an actor, each field comes from the
`seat.spec-writer.harness`, `.model` and `.effort` settings, then from `harness`, `model` and `effort` under
`[seats.spec-writer]`, then from the code-writer lane. A different harness must name its own model, because a model
name belongs to the harness that knows it: a spec harness other than the writer's without a spec model is refused
before anything starts.

An actor comes from `seat.spec-writer.actor`, or else from `actor` under `[seats.spec-writer]`. The settings still
come first, and each one replaces only its own field: `seat.spec-writer.harness` fixes the harness,
`seat.spec-writer.model` replaces the actor's model, and `seat.spec-writer.effort` replaces the effort. Without a
harness setting, the harness is still the first of the actor's workstations that passes the quota check. That check
uses the lane's model, so with a model setting it checks that model on each workstation. When the lane's model is the actor's, both the spec and
the plan runs record the actor, so `anjir2 show` prints `spec-writer (<actor>)`; a lane on another model records no
actor.

A spec lane low on quota, or an actor with no workstation that passes, falls back only in the spec seat's `lanes`
(`[seats.spec-writer]` with the built-in roles), never on the writer's model, even when the spec seat also fills the
writer or reviewer role. A lane taken that way records no actor either. With none left, the [Quota](#quota) rules
apply; without an actor, a refusal says to add a lane there.

The plan-writer has no lane of its own: `seat.plan-writer.harness`, `.model`, `.effort` and `.actor` are refused by
`anjir2 set`, and the same keys under `[seats.plan-writer]`, even empty, fail to load, each with a message naming the
spec seat's key instead; `anjir2 init` does not ask for its lanes. The code-writer and code-reviewer lanes are
unchanged, and the children run on them.

```bash
anjir2 set seat.spec-writer.harness claude
anjir2 set seat.spec-writer.model <model>
anjir2 set seat.spec-writer.effort high
```

A spec build is sequential and bounded: at most 12 tickets, strictly one at a time, each a full task of its own that
lands on the base branch before the next starts. A ticket is one-shot or reviewed (never spec) and may be reviewed by
the code-reviewer lane, so the reviewer lane is resolved before the build starts and the run is refused up front when
no reviewer can be found. A child that stops stops the build, and the remaining tickets are not started. The project's
test command always runs for every ticket, and a ticket's `test_cmd` is only an additional check after it. The spec
tier itself cannot be resumed (its children can, like any other task). The result names the ticket count, and
`anjir2 ls` lists the children with their `[<parent>/<ticket>]` titles.

A spec run started with `--hold` passes it to every ticket child, so each child ends held instead of landing (see
[Held tasks](#held-tasks)). A held child with tickets still to run stops the parent, because the next ticket would build
on a change that is not on the base branch:
`child <ticket> (<child id>) is held; the next ticket builds on it and it is not on <base> until it is landed, so the parent stops: land <child id> with anjir2 continue <child id>, then run the rest (<remaining>)`.
When the held child was the last ticket, the parent ends `done`, records `child <ticket> <child id> held`, and its
done notice adds `child <child id> is held; anjir2 continue <child id> lands it`. A child that ends neither ready nor
done, for example closed, stops the parent in both land modes, even as the last ticket. Sources: the stop text and
the report at `internal/flow/specrun.go:147` and `internal/flow/specrun.go:158`, the notice at
`cmd/anjir2/internal/app/notify.go:203`.

## Land modes

A project chooses how verified work reaches the repository in `.anjir2/project.toml`:

```toml
[land]
mode = "apply"
```

`squash` is the default, used when `[land]` or its `mode` is absent: a task lands on the base branch as one squash
commit, as described above. In both modes, a task whose branch holds no change against its base stops with
`empty diff: the worker changed no file` before it goes ready or lands. The stop leaves the cause unset and keeps the
worktree. Merge and adopt tasks are exempt. If the diff cannot be read, the task stops with cause outside.
Any `mode` value other than `"squash"` or `"apply"` stops the config load with
`[land] mode in <path> must be "squash" or "apply", got "<value>"`.

`merge_style` only affects merge tickets (see [Merge tickets](#merge-tickets)). `"merge"` is the default, used when the
key is absent, and `"squash"` is the other value. Any other value stops the config load with
`[land] merge_style in <path> must be "merge" or "squash", got "<value>"`.

`apply_trigger` decides whether the watchdog applies ready tasks by itself in apply mode (see Apply by the watchdog
below). It is `true` when the key is absent, and an explicit `true` or `false` loads as written. Both modes accept the
key; in squash mode it changes nothing.

```toml
[land]
mode = "apply"
apply_trigger = false
```

The watchdog reads `mode` and `apply_trigger` once, when it starts, so restart it after you change either one.

`[land]` takes `mode`, `merge_style` and `apply_trigger`, and another key is refused with
`unknown key "<key>" in [land] in <path>: it takes mode, merge_style and apply_trigger`. A run's config load adds
`; an anjir2 older than this project.toml does not know the key: update anjir2`. Source:
`internal/config/land.go:37-58`.

In apply mode anjir2 never commits a task. A verified task waits as ready, and its change is later written into the
working tree of the main checkout, uncommitted; you, or the repository's own tooling, commit and push it. Apply mode
also changes these things:

- `anjir2 run` starts on the main checkout as it is, dirty or not.
- The checkout guard stops a task only for a path that was clean when the run started and that the task itself
  changed. Paths another task applied after this one started count as already dirty.
- When the worktree root holds `CLAUDE.md`, `AGENTS.md`, `CONTRIBUTING.md` or `.github/CONTRIBUTING.md`, the writer
  and reviewer prompts name those files for code style, formatting and tests. For git, anjir2's rule wins: the writer
  is told not to run the repository's commit, push, PR, merge or release steps, and a fix prompt has no commit step.
- `anjir2 push` refuses with `push: land mode apply: the repo's own tool pushes`.
- In both modes, `anjir2 init` writes anjir2's own paths to `<git common dir>/info/exclude` (see Usage), so they
  never make the checkout dirty.

A repository that works through pull requests has two more ways to keep anjir2 from writing on its own. In apply mode
with `apply_trigger = false`, nothing is applied until you run `anjir2 continue <id>`. In squash mode, `run --hold`
keeps each verified task off the base branch until you run `anjir2 continue <id>` (see [Held tasks](#held-tasks)). In
both cases anjir2 writes the work into the main checkout only on that explicit continue, the repository's own tool
handles the rest, such as the push or the pull request, and `anjir2 push` still refuses in apply mode.

**Ready.** When the task's last check passes, it records `ready: verified <sha>, waits for a clean checkout`, closes
its pane (unless `keep_panes` is set), keeps its worktree, branch and scratch folder, and takes the status `ready`. The
manager pane gets `anjir2: <id> ready (<tier>): <title>. It applies on a clean main checkout: anjir2 continue <id>`. A
spec build stops when a child goes ready while tickets remain, because the next ticket would build on a change that is
not on the base branch yet. `anjir2 clean` skips a ready task, `anjir2 wait <id>` accepts one, and
`anjir2 close <id> "<reason>"` closes one and removes its worktree and branch with it: a close of a ready task
takes its unapplied change with them, so a ready task whose work you landed on the base branch by hand is marked
done with `anjir2 close <id> --landed <sha> "<reason>"` (the reason is required), and one you want kept unapplied
stays ready (GitHub #45 stage 2).

These commands treat a held task (see [Held tasks](#held-tasks)) the same way. `anjir2 wait <id> "<text>"` needs a
text, and a blank one is refused with `wait: the text is blank; say what you do when the ticket ends`.
`anjir2 close --cause` refuses a ready task, and `anjir2 stop <id>` on one fails with
`stop: <id> has status "ready": nothing signalled`. `anjir2 ls`, `anjir2 status` and `anjir2 show` print `ready` as
the status of a held task too. Sources: `cmd/anjir2/internal/app/wait.go:23`,
`cmd/anjir2/internal/app/stop_task.go:77`, the removal rule at `cmd/anjir2/internal/app/close_cause.go:82-127`, and
`TestCloseReadyTaskRemovesItsWork` and `TestCloseWithCauseRefusesReady`
(`cmd/anjir2/internal/app/close_ready_test.go:82` and `:129`).

**Apply by hand.** `anjir2 continue <id>` applies a ready task. It is refused with a reviewer lane flag, when `[land]`
is no longer apply (`set mode = "apply" again or close it`), and when the worktree is missing. `--dry-run` changes
nothing and prints `continue <id>: apply onto <branch> at <short head>`, then `; the head is the fork, no re-test`
(with `tests.host` set: `; the head is the fork, one run on this computer before the write`) or
`; re-test on <branch> at <short head>`, and `; the main checkout is not clean, <id> stays ready` when that holds;
`<branch>` reads `detached HEAD` when no branch is checked out. A real apply runs these steps:

1. It takes the repository's apply lock, once. A held lock prints `continue <id>: an apply runs (<holder>); <id> stays
   ready`, and a main checkout with any change or untracked file prints `continue <id>: the main checkout is not
   clean; <id> stays ready`. Neither records anything.
2. It records `apply: onto <branch> at <short head>`.
3. When that head is not the commit the task forked from, it tests the change merged onto the head. A red test stops
   the task with cause outside (`apply: tests fail on <branch> at <short head>: <test command>`); a head that moved
   during the test sends the task back to ready. With `tests.host` set, a head that is the fork is tested too, once
   more on this computer before the write (see [Test machines](#test-machines)).
4. It checks again that the checkout is clean (if not, the task goes back to ready), records
   `apply: writing onto <branch> at <short head>`, and writes the change with `git apply` into the working tree only:
   no index change, no commit. A conflict stops the task with
   `apply refused: git apply found conflicts in <paths>; nothing was written`.
5. It compares the working tree with the tested tree. A difference stops the task with `the applied tree differs from
   the tested tree; the applied files stay in the main checkout`.
6. It records `applied <id> onto <branch> at <short head>: <n> files, not committed`, removes the worktree and the
   branch, sets the status `done` and removes the scratch folder.

If an apply is cut off after it started writing and the main checkout is not clean, the next continue is refused with
`an apply of <id> may have written into the main checkout, which is not clean; check git status there, then discard
those files and continue <id>, or keep them and close <id>`. A task whose newest merge event is its `applied` line
only gets its cleanup finished.

**Apply by the watchdog.** With `mode = "apply"` the watchdog applies ready tasks itself. It reads the mode once when
it starts, so restart it after you change the mode. Each tick it takes the ready task with the oldest ready line. When
the apply lock is held or the main checkout is not clean (untracked files count), it does nothing and tries again on
the next tick. Otherwise it starts `anjir2 continue <id>` as a detached process in the main checkout, and that continue
makes its own lock and clean checks. A start that left no new event on the task is not repeated for 5 minutes. A
dry-run watchdog starts nothing and writes one row `would apply <id> [dry-run]` per ready line. The detached continue
appends its output to `~/.anjir2/logs/apply-<hash>/<id>.log`, where `<hash>` is the first 12 hex characters of the
SHA-256 of the repository's absolute path. When the ledger knows the manager pane, the continue runs with that pane as
its `HERDR_PANE_ID`, so its result line goes there; a continue that stops before it claims the task sends none.

**Trigger off.** With `apply_trigger = false` the watchdog starts no continue for a ready task, and a ready task no
longer keeps it from its `--idle-exit`. With no other work the watchdog can exit while the task waits, and a manual
`anjir2 continue <id>` is the only way to apply it. A held task is never a trigger candidate in either mode: the
trigger reads the task's newest ready line and acts only on one that starts `ready: verified `, so a held line
(`ready: held `) leaves the task alone. While the trigger is on, a held ready task still keeps the watchdog from its
idle exit, like any ready task. The watchdog's idle nudges to the manager name held tasks with
`held, waiting for continue: <ids>; `, next to the `ready to apply on a clean main checkout: <ids>; ` part for ready
tasks that wait to be applied. Sources: the wiring at `cmd/anjir2/internal/app/watchdog.go:200`, the candidate rule
at `cmd/anjir2/internal/app/internal/loop/watch_apply.go:194` (`newestReadyLine`), the waiting answer for any ready
task at `watch_apply.go:109-151` (pinned by `TestWatchdogApplyTriggerHeldNotCandidate`,
`cmd/anjir2/internal/app/watchdog_apply_test.go:452`), the idle rule at
`cmd/anjir2/internal/app/internal/loop/watch_loop.go:288` and the held nudge at
`cmd/anjir2/internal/app/internal/watchdog/allidle.go:84`.

The result line of `anjir2 run` and `anjir2 continue` is typed only into a pane whose directory belongs to the same
repository, or into a seat pane that the pane's own repository shares (see
[One manager for two repositories](#one-manager-for-two-repositories)). For any other pane nothing is typed or
queued, and the process prints once
`anjir2: pane owner: pane <pane> is in <dir>, not in repo <repo>; nothing is typed into it` on its stderr: the run's
terminal, or the apply log for the watchdog's continue. The result stays in `anjir2 show <id>`.

A plain shell in the manager pane has no agent to take the line. So when `anjir2 run`, `anjir2 continue` or
`anjir2 resume` runs in the foreground with its output on a terminal, it first asks herdr what runs in its pane,
with a 2-second timeout. If herdr reports the pane with no agent in it, the command prints the result line on its
own terminal and types or queues nothing; the pane owner rule above applies only to typing into a pane. In every
other case the line is typed or queued to the pane as described above, under the pane owner rule: an agent such as
Claude or pi runs there, herdr does not answer before the timeout or cannot read the pane, or the output goes to a
pipe or a log file, as for `--detach` and the watchdog's continue. With `--no-notify` (on `run` and `resume`), or
when the manager pane is the board, no result line is sent or printed.

**Known limit.** The clean check (`git status`) and the tree comparison both honour `.gitignore` and `info/exclude`,
so ignored files in the main checkout never make it dirty and are not compared. When the task's change holds a path
that the main checkout's ignore rules match, such as a force-added file or a file under a rule the change itself adds,
`git apply` writes the file but the comparison leaves it out. The trees then differ, and the task stops with the
mismatch line of step 5, its files left in place.

### Held tasks

In squash mode, `anjir2 run "<task>" --hold` runs the task as usual, but a verified task does not land. Use it when
you want to decide yourself when the work reaches the base branch. When the last
check passes, the task records `ready: held <sha>, continue lands it as a squash commit`, takes the status `ready`,
keeps its worktree, branch and scratch folder, and makes no commit on the base branch. The manager pane gets
`anjir2: <id> ready (<tier>): <title>. It is held: anjir2 continue <id> lands it as a squash commit` (source:
`cmd/anjir2/internal/app/notify.go:166-168`). A new held run gets the same empty-diff check as any other task (see
[Land modes](#land-modes)) before it goes ready; a continue of a task that is already held ready does not repeat it.
When a review outside anjir2 blocks a held task, `anjir2 continue <id> --fix-ok D-n --findings <file>` gives it one fix
round and one verification, described under [Usage](#usage) after the command list.

**Land it.** `anjir2 continue <id>` lands a held task as one squash commit through the ordinary land path: the land
lock, the checkout guard, the check that the branch tip is still the verified commit, and a new run of the project's
test command when the base branch moved since the task forked, or, with `tests.host` set, also when it did not move
(the last run on this computer; see [Test machines](#test-machines)). `--dry-run` changes nothing and prints
`continue <id>: land onto <branch> at <short head>`, plus `; the main checkout is not clean, <id> stays ready` when
that holds. On a task with the status `ready`, a real continue on a main checkout with any change or untracked file
prints `continue <id>: the main checkout is not clean; <id> stays ready` and records nothing, and a landing prints
`continue <id>: landed held task onto <base>`. The task then ends `done`, its worktree, branch and scratch folder
removed. These two lines belong to a task with the status `ready`; a successful recovery of a task left `working` by a
crashed client prints the crash line described under After a crash.

Before it changes anything, the continue is refused in these cases:

- `[land]` is no longer squash:
  `continue refused: task <id> was held with --hold in squash mode, but [land] mode is not squash; set mode = "squash" again or close it`.
- The task has no held ready line: `continue refused: task <id> has no held-ready event; close it`.
- The base branch name does not fit in an event line:
  `continue refused: base branch name too long for the landing record`.
- Another live anjir2 client holds the task: `continue refused: another client took the task`.
- A reviewer lane flag, or a missing worktree, as for an apply.

Before it lands, the continue records the dispatch event `land: held task onto <base>`. A later continue checks that
the base branch is still the one recorded there; when it is not, the task stops with cause outside and keeps its
worktree and branch. The continue then looks for a commit on the base branch that already holds this landing: a
commit on the first-parent history from the fork point to the base head whose subject is the task's commit subject.
For each such commit it compares the path, file mode and file content (blob) of every file the commit wrote with
the same set for the task's change, from the fork point to the verified commit. One match counts as landed, and no
second commit is made. A commit with the same
subject and other contents, two matches, a failed merge-base read or any other Git read error stops the task with
cause outside, with its worktree and branch kept. A held task whose change turns out to be empty fails on this
continue with `nothing to land` and stops with cause outside; it records no `landed` line.

**Land it on a branch.** `anjir2 continue <id> --to-branch <name>` lands a held task without touching the base
branch: the task's own commits become one new local branch `<name>`, created at the verified commit, whose history
starts at the base head the task forked from. A plain continue still lands the squash commit, unchanged. Push the
new branch or open its pull request with your own git tooling: anjir2 writes no remote ref for it, and `anjir2
push` keeps pushing only the base branch. `--dry-run` adds the target to its line: `continue <id>: land onto
<branch> at <short head> to branch <name>`. On a clean checkout a dry run gives the refusals the name alone decides
(a merge task, the base named as an `--onto-branch` target, the reserved `anjir2-` prefix, a name too long for the
ledger lines, or one git rejects), and for a fresh landing with no dispatch recorded yet the target refusals too:
for `--to-branch` the branch already exists or the base moved since the fork, and for `--onto-branch` the branch is
missing or the task branch holds no commit past the base. An `--onto-branch` target that is checked out in a
worktree and does not carry the work yet, or that conflicts with the task, is
refused by the real landing, not the dry line. A real landing records the dispatch event
`land: held task onto <base> to branch <name>`, creates the branch, records the merge proof
`landed <task branch> onto branch <name> as <sha>; verified <sha>`, ends the task `done` with its worktree,
branch and scratch folder removed, and prints `continue <id>: landed held task to branch <name>`.

Before it records anything, a `--to-branch` continue is refused, on top of the plain cases above, when:

- the value is blank or only spaces: the command prints its usage line and starts nothing; `--to-branch ""` and
  `--to-branch=` both count as given;
- the task was not held with `run --hold`: on a ready task `continue refused: --to-branch lands a task held with
  run --hold; this task was not held, plain anjir2 continue applies it`; on any other status the refusal drops
  the plain-continue advice and reads `continue refused: --to-branch lands a task held with run --hold; task
  <id> was not held`;
- the task is held and `working` or `stopped`, and neither a landing dispatch nor a `landed` line of its own is
  recorded yet: the refusal says the task is at that status before any landing dispatch and to run the plain
  continue to reach the landing first;
- the task is held and its status is none of `ready`, `working` and `stopped`: the refusal says to run the plain
  continue, then continue `--to-branch` once the task is stopped or ready, whatever the ledger records;
- the task is a merge ticket: `continue refused: --to-branch does not land a merge task; plain anjir2 continue
  <id> lands it on <base>`;
- the name opens with the reserved prefix: `continue refused: --to-branch <name>: anjir2 reserves the anjir2-
  branch prefix`;
- git does not accept the name as a local branch name (a leading `-`, `HEAD`, or a name
  `git check-ref-format --branch` would rewrite; a blank name never gets this far, see the first case): `continue refused: --to-branch: git branch: "<name>" is not a
  valid branch name`;
- the name does not fit the ledger's 1000-rune line bound, in the dispatch or in the proof: `continue refused:
  branch name too long for the landing record`, or the same text ending `for the landing proof line`;
- on a fresh attempt, when no landing dispatch of the task is recorded yet, a local branch of that name
  exists: `continue refused: branch <name> already exists: pick another name or remove it; the base, the task
  and its worktree are untouched`;
- the base branch moved past the commit the task forked from: `continue refused: --to-branch lands the task's own
  commits from the base it forked at, and <base> moved to <sha> since; plain anjir2 continue <id> lands the squash
  commit on it, or close it`. The task stays ready.

**Land it on an existing branch.** `anjir2 continue <id> --onto-branch <name>` (GitHub #62) joins the task's own
commits to the local branch `<name>` that already exists, so serial tickets share one branch and one pull request: a
behind branch fast-forwards, a diverged one gains exactly one merge commit on top, and one that already carries the
work proves the landing alone. The history is never rewritten or force-moved, the base stays untouched, and a missing
name is refused with a pointer to the `--to-branch` line that creates it. The dispatch reads `land: held task onto
<base> onto branch <name>`; the proof keeps the format above, `as <sha>` naming the resulting tip (which may be the
merge commit). A target checked out in a worktree is refused before the move, unless it already carries the work,
which proves the landing with no move. A checkout that appears during the landing, or a failed re-scan,
reverts the move to the branch tip it started from, and when the revert fails too the refusal names the landed sha
for by-hand work. A merge conflict stops the task with cause outside and moves nothing; the same line retries after
the user's git step.

Sources: the status refusals at `internal/flow/continue.go:112-158`, the name and target refusals at
`internal/flow/continue_held.go:236-295` (`nameRefusal` and `targetRefusal`, run before the dry plan on a clean
checkout only, `:297-305`), the dry-run line at `:307-318`, the branch landing and its proof at `:494-595`
(`heldToBranchCommit`), the existing-branch landing at `internal/gitx/onto.go:95-171` (the already-carries check at
`:114-115`, the checkout and conflict refusals at `:119-121` and `:134`, the post-move re-scan and revert at
`:157-170`), and the new-branch writes at `internal/gitx/branch.go:15-45`, pinned by
`internal/flow/continue_to_branch_test.go`, `internal/flow/continue_onto_test.go`, `internal/gitx/onto_test.go` and
`internal/gitx/branch_test.go`.

**Known limit.** The content check compares whole file contents and stops on any difference. Say a continue landed
the task and was cut off before it recorded `landed`, and the base branch had moved since the fork with an edit to a
file the task also changed, in other lines. The landed commit then holds that edit too, so its contents differ from
the task's change, and the next continue stops the task with cause outside although the work is on the base branch.
Check the base branch by hand in that case.

**After a crash.** The end of a held run, or a continue, can be cut off at any point. Before any landing dispatch,
and for a squash landing, run `anjir2 continue <id>` to recover; each case below names what that continue does.
After a branch dispatch and before the `landed` line, run the recorded flag's line with the recorded name instead:
`anjir2 continue <id> --to-branch <name>` after a `--to-branch` dispatch, or `anjir2 continue <id> --onto-branch
<name>` after an `--onto-branch` dispatch. A plain continue there stops the task with cause outside and names the
recorded command (see the branch cases after the squash ones). The other flag's line on a task that is `stopped` or
`working` is refused before anything is recorded: the status and the events stay as they were, and the refusal names
the recorded command. A task cut off between the dispatch and the status `working` is still `ready`, and there the
other flag's line stops it with cause outside, naming the same command. Once the `landed` line is written, a plain
continue and a named one both run only the cleanup. `anjir2 resume` does not apply here, and refuses every case
with `no running run; the ledger does not say where the task stopped`.

- Cut off before the status `ready` was set: the next continue reuses the held ready line when the run had already
  recorded it, or records it when it had not, and the task ends `ready` once more.
- Cut off after the squash landing dispatch: on a clean main checkout, the next continue lands the task once and ends it
  `done`. When the cut-off continue had already staged the squash in the main checkout, the next continue stops on the
  checkout guard with `the main checkout changed during the run: <paths>`. Nothing lands a second time, and the
  worktree and branch stay. Clean the main checkout, then run `anjir2 continue <id>` again, which takes the same
  recovery path.
- Cut off after the commit but before the `landed` line: the content check finds the commit. When its contents
  match, the continue records it as landed and no second landing runs; when they do not, the task stops with cause
  outside (see Known limit).
- Cut off after the `landed` line: only the cleanup runs. The task branch is removed even when the worktree is
  already gone.
- Cut off between the branch dispatch and the branch creation: `anjir2 continue <id> --to-branch <name>`
  naming the recorded branch resumes the landing itself, never a rerun stage. While the base still sits at the
  task's fork and the task branch holds at least one commit past it, anjir2 creates the branch and records its
  proof. A base that moved past the fork stops the task with cause outside, writing nothing. A task branch with no
  commit past the base also stops it with cause outside and creates no branch: `land refused: branch <task
  branch> holds no commit past <base>: nothing to land onto a new branch; run anjir2 close <id>, or re-run the
  ticket with anjir2 run "..." --supersedes <id>`.
- Cut off between the branch creation and the `landed` line: the same continue reads the branch of the recorded
  name back. A branch that holds the verified commit proves the landing: the `landed` line and the cleanup
  follow, no branch is made a second time, and a base that moved since does not change that. A branch that
  holds another commit stops the task with cause outside and moves nothing.
- An `--onto-branch` landing resumes only on the same `--onto-branch` line: the recorded mode stands (a swapped
  flag is handled as described above and names the onto line), a target gone since the dispatch stops it, and an
  already-carrying tip proves the landing without a second move.
- A `--to-branch` continue naming another branch than the recorded one, a plain continue of a recorded branch
  landing, and a `--to-branch` continue of a task whose lines name both the base and a branch each stop the
  task with cause outside while its `landed` line is absent (run the recorded command, finish the landing on
  the base, or close it). A plain continue of such a mixed record is the recovery those instructions name: it
  writes a fresh base dispatch line and finishes the landing on the base. Once anjir2 has written the `landed`
  line, any of these continues runs only the cleanup, which removes the task branch and its worktree; the new
  branch `<name>` stays.

When the crashed client had already set the status `working`, the continue takes the crash recovery path, which
counts toward the limit of three continues, and on success prints
`continue <id>: <next step> after a client crash (pid <pid>) (<n> of 3)`. When it stops instead, such as on the
checkout guard, the CLI prints the error and not this line. When the crash came after the landing dispatch but before
the status changed, the task is still `ready`: the continue takes the ordinary path for a ready task, reuses the
recorded dispatch and counts no continue. Sources: `internal/flow/ready.go:28` and `:33` (the held ready line and its
reuse), `internal/flow/continue_held.go:20`, `:167`, `:185`, `:199-210`, `:219`, `:257`, `:288`, `:295`, `:316` and
`:402-407`, `internal/flow/continue.go:509`, `internal/gitx/gitx.go:14`, `internal/gitx/landedcommit.go:270-331`
(first-parent search and the path, mode and blob comparison), `internal/flow/checkout.go:53` and
`internal/flow/resume_plan.go:205`. The tests in `internal/flow/continue_hold_test.go` pin each case: W1 on a clean
checkout by `TestHeldContinueCrashW1BeforeLock` (`:506`), W1 with a staged squash by `TestHeldContinueCrashW1Staged`
(`:535`), W2 by `TestHeldContinueCrashW2LandedCommit` (`:571`) and `TestHeldContinueCollisionStops` (`:616`), W3 by
`TestHeldContinueCrashW3Cleanup` (`:691`), the resume refusal by `TestHeldContinueCrashResumeRefuses` (`:775`) and
`nothing to land` by `TestHeldContinueNoChangeStops` (`:838`), and the uncounted retry of a ready task with a
recorded dispatch by `TestHeldContinueReusesDispatch` (`:327`).

**On the board.** A held task is listed with the other ready tasks, and its land stage carries the note `held`. Each
part of the board words it in its own way:

- In the tickets box the land column shows `◆ held`.
- On a ticket card, which a pane too narrow for the columns shows instead, the land stage reads `held ◆`, and the
  ready row reads `verified <sha> · held; continue lands it`.
- The ticket detail's ready row reads `verified <sha> · held; anjir2 continue <id> lands it`.
- In the heads-up box the task shows `held` where an apply-mode task shows `ready to apply`, with the continue
  command right after it and no wait for a clean checkout. A narrow frame shows `◆ <id> held` on one row and
  `then anjir2 continue <id>` on the next. A wide frame shows one row: `◆ <id>  held`, then `, verified <sha>` when
  the sha is known, then ` · then anjir2 continue <id>`.

Sources: the note at `internal/board/stages.go:27`, and in `cmd/anjir2/internal/view/internal/draw/` the five draw
sites `render_ticket_cells.go:82`, `render_ticket_card.go:135`, `render_ticket_card_detail.go:216`,
`render_ticket_detail.go:342` and `render_headsup_box.go:184-215`.

The watchdog never starts a continue for a held task, in either mode; see Trigger off above.

## Merge tickets

`anjir2 run --merge <rev> "<task>"` merges `<rev>` (a branch, a tag or a full sha) into the task's worktree, and the
writer resolves the conflicts there. A refusal on the command line is printed on stderr behind `anjir2: `, and a task
stop is recorded as the stop line followed by `; worktree kept at <dir>`; the texts below leave both parts out.

### Start a merge ticket

The run resolves the revision to the full sha of a commit once, at launch, and works on that sha from then on;
`--detach` hands the resolved sha to the detached run. A revision that names no commit is refused with
`run: --merge "<rev>" names no commit`. These refusals also come before anything is recorded:

- `--merge` with nothing after it fails flag parsing before any anjir2 check, with Go's flag text
  `flag needs an argument: -merge`.
- An empty or blank value (`--merge=` or `--merge "  "`):
  `run: --merge needs a revision: name a branch, a tag or a full sha`.
- A revision that starts with `-`:
  `run: --merge "<rev>" begins with "-", which git reads as an option, not a revision`.
- With `--brief-only`: `run: --merge and --brief-only do not go together: the merge has no writer to resolve`.
- A tier other than one-shot, from `--tier` or `--facts`: `run: --merge runs on the one-shot tier only, not "<tier>"`.
- Apply mode (`[land] mode = "apply"`): `run: merge cannot run in apply mode, which commits nothing in the worktree`.
  A stored merge task is refused the same way by `continue`
  (`continue refused: a merge request cannot be continued in apply mode; run the merge in squash mode`) and by
  `resume` (`resume refused: a stored merge request cannot be resumed in apply mode; run the merge in squash mode`).

A merge ticket therefore runs in squash mode only, and the main checkout must be clean, as for every squash-mode run,
unless it is in the middle of that same merge (see [Adopt a merge in progress](#adopt-a-merge-in-progress)). The run
adds the worktree, stores the request with the commit the merge starts from, and runs `git merge --no-ff <sha>` in the
worktree. A conflict is the expected case and goes to the writer. A merge without conflicts is committed by git, and
the task goes on. A failed merge stops the task with `merge <sha>: <git error>`. For a sha that is already merged,
that is `merge <sha>: merge: <sha> is already merged into HEAD`.

The writer's prompt names both shas and the unmerged paths git holds. It tells the writer to resolve every conflict,
run the project's test command, leave no unmerged path and conclude the merge with `git commit` in the worktree. When
git already made the merge commit, the prompt says that nothing is left to conclude. anjir2 never commits an open merge
for the writer: a worktree that still holds MERGE_HEAD or an unmerged path stops the task with
`merge <sha> is still open: MERGE_HEAD holds "<sha>"; the writer concludes it with git commit in the worktree` or
`merge <sha> is still open: unmerged paths <paths>`.

### Landing, scope and size

Before it lands, anjir2 checks that the verified tip holds a merge commit whose second parent is the merged sha; if
not, the task stops with `the verified tip holds no merge of <sha>; worktree kept`. A sha that is already on the base
is refused with `land refused: <sha> is already merged into <base>; worktree kept`.

`merge_style` in `[land]` takes `"merge"` (the default when the key is absent) or `"squash"`; any other value stops the
config load with `[land] merge_style in <path> must be "merge" or "squash", got "<value>"`. The two styles land like
this:

- `"merge"`: the ticket lands as one merge commit with the message `<title> (T-n)`. Its parents are the base head and
  the merged sha, and its tree is the verified tree. anjir2 builds it with `git commit-tree` and moves the base onto it
  with a fast-forward in the clean main checkout, under the land lock.
- `"squash"`: the ticket lands as its usual squash commit (`<title> (T-n)`). anjir2 then adds one record commit with
  the same tree, whose parents are that squash commit and the merged sha, with the message
  `record merge of <short sha> (T-n)`, where the short sha is the first 7 characters. The base head is then the record
  commit and its first parent is the squash commit, so following first parents the base history shows the squash
  commit and then the record commit, both naming the ticket. Two checks guard the record commit. The squash commit's
  tree must equal the tested tree, or the task stops with `the landed tree differs from the tested merge`. The merged
  sha must not already be an ancestor of the base, and the base head must still be the squash commit. When the base
  already holds the tested tree (after a crash between the two commits, or for a merge that changes no file), anjir2
  makes no squash commit, only the record commit, with the base head as its first parent. This style suits a
  repository that wants each ticket's whole change in one squash commit on the base.

When the base moved after the verify, anjir2 first tests the verified tip on the new base in a separate land worktree.
A red test stops the task with `tests fail on the merge with <base> at <short sha>`. Otherwise the landed commits carry
the tree tested on the new base, not the verified tip's tree, and with `"merge"` the merge commit's first parent is the
new base. With `tests.host` set, a base that did not move gets one last run of the tests on this computer before the
landing, in the same separate worktree; see [Test machines](#test-machines).

Scope and size count only the resolution, not every path the merge brings in. The scope gate judges the paths of the
merge's combined diff (`git diff-tree --cc`: the conflicted paths, without a path taken whole from one side) plus every
path that differs between the merge commit and the worktree's tip (`git diff <merge>..HEAD`, so a path changed and
then changed back does not count). The size check counts the changed lines of those paths only. The count is taken
against the merge's first parent, so a selected file's count also holds the upstream's hunks in that file that did not
conflict. The land step tries to store the same per-path counts, then `<n> paths, <m> lines`; a failed read of them
does not stop the landing. `anjir2 show` prints the stored counts when the task has them. Otherwise it tries the live
diffstat of the task's branch against the base, and prints `unavailable (...)` when there is no branch to read.

### Adopt a merge in progress

When a `git merge` stopped on conflicts in the main checkout, run `anjir2 run --merge MERGE_HEAD "<task>"`, or
`--merge` with the same sha. `MERGE_HEAD` resolves to the sha of the merge in progress, and the run adopts that merge
instead of refusing the dirty checkout. Only this adopt check can skip the dirty check; nothing else on the command
line can. The check only reads, before anything is recorded, and refuses in this order:

- a MERGE_HEAD with several commits (an octopus merge) or an unreadable line:
  `repo <repo> holds a MERGE_HEAD run cannot adopt (several commits, as an octopus merge leaves, or an unreadable
  line): run git merge --abort there, then run anjir2 run --merge <sha> "<task>" from a clean checkout`;
- a merge in progress on another commit: `repo <repo> is mid-merge on <head>, not on the --merge commit <sha>: run
  anjir2 run --merge MERGE_HEAD "<task>" to adopt that merge, or run git merge --abort there and rerun`;
- an entry the run cannot carry:
  `repo <repo> is mid-merge with changes run cannot carry: <entries>; stage or revert each of them, then rerun
  anjir2 run --merge <sha> "<task>"`. Each entry shows its two `git status` columns and the
  path. Conflicted paths and staged paths whose file equals the index are carried. An unstaged edit (for example
  `MM`), an untracked file (`??`) and any rename, copy or type change are refused, because `git merge --abort` refuses
  or loses an unstaged edit.

After the worktree merge described in [Start a merge ticket](#start-a-merge-ticket), the run goes through these steps:

1. It takes a lock for the main checkout, so one adopt runs at a time. It does not wait for a held lock.
2. It reads again that the main checkout still holds that MERGE_HEAD and still stands on the base at the commit the
   worktree started from.
3. It reads the merge state again and stops on new entries it cannot carry, with the refusal above inside the adopt
   stop: `adopt merge <sha>: repo <repo> is mid-merge with changes run cannot carry: <entries>;
   stage or revert each of them, then rerun anjir2 run --merge <sha> "<task>"; this run wrote nothing in the main
   checkout <repo>`.
4. It copies the main checkout's current content of every merge path over the worktree's file, so a partial
   resolution already typed in the main checkout is kept, and conflicted paths stay conflicted for the writer.
5. It records `adopt: carried from <repo>: <n> unmerged, <m> changed: <paths>`.
6. It checks the main checkout again against what it carried (see the next part).
7. It runs `git merge --abort` in the main checkout, checks that the abort left no MERGE_HEAD and no change, and
   records `adopt: aborted the merge in <repo>; the main checkout is clean`.

From there the task is an ordinary merge ticket. Every adopt stop starts with `adopt merge <sha>: `. A stop before the
abort reads `adopt merge <sha>: <cause>; this run wrote nothing in the main checkout <repo>`, and you can rerun the same
line. A stop at or after the abort reads `adopt merge <sha>: <cause>; the worktree <dir> holds the merge and the carried
paths; rerun anjir2 run --merge <sha> "<task>" from a clean checkout`. A `continue` of an adopted task whose abort line
is missing is refused, because the main checkout may still be mid-merge: `continue refused: merge <sha> was adopted
from the main checkout, but the ledger records no abort of that merge there, so the main checkout may still be
mid-merge; check it, then rerun anjir2 run --merge <sha> "<task>"`. A `resume` is refused with the same text:
`resume refused: merge <sha> was adopted from the main checkout, but the ledger records no abort of that merge there,
so the main checkout may still be mid-merge; check it, then rerun anjir2 run --merge <sha> "<task>"`.

Right before the abort, the run checks the main checkout against what it carried. It first compares every carried path
(the conflicted and the staged paths) between the main checkout and the worktree, then reads the merge state of the
main checkout again, then checks for a cancel, a lost adopt lock and the deadline. These edits stop the run, each
before the abort:

- a carried path whose entry in the main checkout no longer matches the worktree's copy: other bytes, another size,
  other permission bits, a symbolic link with another target, another kind of entry (a directory, a file replaced by a
  link), or a path present on one side only;
- a new entry the carry refuses: an unstaged edit, an untracked file, or a rename, copy or type change;
- a path that entered or left the conflicted list or the staged list, for example a conflicted path resolved with
  `git add`, or a newly staged path. A path the worktree's merge touched but the main checkout did not list needs no
  byte compare: an edit of it in the main checkout shows up as staged or unstaged in the merge state read.

The stop reads `adopt merge <sha>: the main checkout <repo> changed since the carry: <paths>; this run wrote nothing in
the main checkout <repo>`. After the merge state read, refused entries come first as status columns and path (for
example ` M extra.txt`), then the other paths sorted, each once. A failed compare or read stops with `adopt merge <sha>:
compare the carried paths with <repo> before the abort: <error>; this run wrote nothing in the main checkout <repo>` or
`adopt merge <sha>: read the merge state of <repo> before the abort: <error>; this run wrote nothing in the main
checkout <repo>`. Clear the change and rerun the same line.

Two kinds of hand edit still get through. The first is a byte edit of a carried path made after that path's own compare
and before `git merge --abort`. Every path compared after it, and the merge state read, give such an edit more time to
land unseen; a change of the lists or an unstaged entry is caught only up to the merge state read. The second is an
edit of the index alone that keeps a conflicted path conflicted with the same file content: neither the carry nor this
check sees it. Do not edit the main checkout while an adopt runs.

### Other work while the main checkout is mid-merge

Other tasks see a main checkout that is mid-merge only through `git status`: the dirty check and the checkout check
below read the paths it lists and never read MERGE_HEAD. A merge stopped on conflicts lists its conflicted and staged
paths, and the checkout is dirty for other tasks only while `git status` lists at least one path. A merge whose paths
were all resolved back to the content of HEAD lists none, so the checkout reads clean while the merge is still open.

In squash mode, the default, a new `anjir2 run` without `--merge` on a dirty checkout is refused by the dirty check:
`repo <repo> is not clean: <paths>; commit or stash these changes before the first run; run needs a clean repository`. A
running squash-mode task checks the main checkout after each writer report, after a fix and right before it lands. The
check reads the checkout up to 5 times, 400 ms apart, and counts it as changed only when every read is dirty, so a
checkout that an adopt cleans with its abort between two reads lets the task go on. When all five reads are dirty, the
task stops with `the main checkout changed during the run: <paths>`, nothing lands, and the work stays in the task's
worktree. The cause of that stop is outside, so `anjir2 continue` can run the task on once the main checkout is clean.
The adopt's lock is not the land lock, so a land of another task does not wait for an adopt, and its checkout check
works as above. In apply mode a run starts on the checkout as it is, dirty or not, and its check watches only the paths
of its own change.

## Install the skills

`anjir2 install` writes seven skills into the skill folder of each agent harness: `/anjir2-manager`,
`/anjir2-code-writer`, `/anjir2-code-reviewer`, `/anjir2-architect`, `/anjir2-doc-writer`, `/anjir2-doc-reviewer` and
`/anjir2-brief-writer`.
Those are the Claude Code commands; in Pi, type `/skill:<name>`, for example `/skill:anjir2-manager`.
Each is for a session started by hand that takes that seat of anjir2
for a task: a manager session can ask for work in plain words and anjir2 runs it, while a code-writer or code-reviewer
session writes or reviews one task under the same rules, and the architect session guards the goal and decides reversible choices.
A doc-writer session writes the documents of one task for a reader new to the project, and a doc-reviewer session
reviews them and checks each claim against the code. A brief-writer session writes a brief, or one fix round of a brief.
When install runs inside a repository whose
`.anjir2/project.toml` gives one of its own seats a skill file, that seat's skill is written too.
The flow does not need them: it gives its agents those rules in their prompt. The spec-writer and the plan-writer have no skill, because the flow calls them and no session takes their
seat by hand.

Each skill is built from its seat (position, duties and profile) and the rules of its work. Each harness has its own
folder:

| Harness | Skill folder |
|---|---|
| `claude` | `<claude.home>/skills` when install runs inside a repository whose `claude.home` is set, else `~/.claude/skills` |
| `codex` | `~/.codex/skills` |
| `agents` | `~/.agents/skills` |
| `opencode` | `~/.config/opencode/skills` |
| `pi` | `~/.pi/agent/skills` |
| `omp` | `~/.omp/agent/skills` |

Install does not follow a `CLAUDE_CONFIG_DIR` inherited from your shell. When it writes Claude skills, its first
output line names the profile and where that choice came from: `Claude profile: <dir> (claude.home)` or
`Claude profile: <dir> (default)`. If a bare `claude` in this shell would use another profile, because the shell
has a different `CLAUDE_CONFIG_DIR` or because `claude.home` is not `~/.claude`, the next line names both profiles
and says `Start each seat session with: CLAUDE_CONFIG_DIR=<dir> claude`. For an inherited variable that line is a
warning, and it adds how to keep the inherited profile on purpose: `anjir2 set claude.home <inherited dir>`. A bare
`anjir2 install` skips Claude when the profile folder does not exist yet and then prints no profile line;
`--dest` and `--print-hooks` print none either.

For Pi, `anjir2 install pi` prints `Pi profile: <dir> (default)`, where `<dir>` is `.pi/agent` in your home folder.
Install always writes there, even when the shell sets `PI_CODING_AGENT_DIR`. If the shell sets it to another folder,
a warning follows that ends with `Start each Pi seat session with: PI_CODING_AGENT_DIR=<dir> pi`; start every Pi
seat with that command. Install then offers the delivery receiver: it prints the file it would write
(`~/.pi/agent/extensions/anjir2-delivery.ts`) with its size and sha256, and asks `[y/N]` (default no). On `y` it
writes that one file. Pi loads every file in its `extensions/` folder in each session, so no settings file is
changed. If the file is already there and the same, install prints `already in <file>: skipped`; if it differs,
install asks whether to replace it. The receiver listens only in a Pi session that runs inside a herdr pane. On
macOS and Linux it listens on a private unix socket in `~/.anjir2/pi`, a folder it creates with mode 0700. On
Windows it writes an address file `p-<16 hex>.pipe` in `~/.anjir2/pi` (or in the folder named by
`ANJIR2_PI_SOCKET_DIR`), holding one line with a random named pipe `\\.\pipe\anjir2-pi-<32 lower-case hex>`; it
creates the default folder itself (`assets/pi/anjir2-delivery.ts:419`, `assets/pi/anjir2-delivery.ts:965-980`,
`internal/deliver/pi_system.go:153-158`). The Windows folder must be a real directory strictly below your home
folder with no link or junction on the way, or it is refused with a reason; there is no check by owner or mode 0700
(`internal/deliver/pi_dir_windows.go:17-36`). The sender refuses a pipe of another user
(`internal/winpipe/dial_windows.go:58-75`). With the receiver in place, `anjir2 say` and task delivery reach a Pi
seat directly, with no environment variable to set. When `anjir2 say` cannot reach the receiver, it falls back to
the inbox: the message goes to a file and its pointer line waits in the queue until the receiver can be reached
(`internal/herdr/owner.go:390-399`, `cmd/anjir2/internal/app/internal/loop/internal/seat/deliver.go:177-185`), and
the command prints `why not native: <reason>`. When the seat's socket (unix) or address file (Windows) is missing, when the
Windows pipe is gone because Pi was closed, or when the default folder `~/.anjir2/pi` is missing, the reason ends with
``(install the receiver with `anjir2 install pi`, then restart the pi session in the <seat> pane)``
(`internal/deliver/deliver.go:178`, `internal/deliver/pi_native.go:73-75`).
When herdr reports the seat's pane but cannot tie it to a session, the reason names herdr's agent integration
instead: ``(run `herdr integration install claude`, then restart the claude session in the <seat> pane)`` for a
Claude pane with no session id, and ``(run `herdr integration install pi`, then restart the pi session in the <seat>
pane)`` for a Pi pane with no session file. A look at Pi in a Windows virtual machine saw herdr report no Pi session
before `herdr integration install pi` and a session path after it; no anjir2 message has reached a Pi pane there
yet.
`ANJIR2_PI_SOCKET_DIR` overrides the socket folder. If you use it, set it to the same value in the shell that sends
(the manager's) and in every Pi seat session, and create the folder yourself: neither anjir2 nor the receiver
creates a folder named by the variable, so when that folder is missing the reason names no cure
(`internal/deliver/pi_native.go:63-68`). On macOS and Linux, create it with mode 0700. On Windows it must be a real
directory strictly below your home folder with no link or junction on the way, or it is refused with a reason. A
missing socket or address file inside it still gets the cure above. If only one side sets the variable, the two
sides look in different folders and native delivery fails; the message waits in its inbox file and the queue. Installing the
receiver and restarting does not fix that: first set the variable to the same value on both sides, or unset it on
both, then restart the Pi seat session. On `n`, an empty answer, end of input or a run
without a terminal, install writes no receiver; the skills it wrote before the question stay. With `--dry-run` it
writes nothing. To add the receiver later, run `anjir2 install pi` in a terminal, answer `y`, then restart each Pi
seat session.

The receiver also tells herdr when Pi opens or closes a dialog, so that herdr reports the pane as blocked while the
dialog is open. herdr does not read the screen of a Pi pane, so the rules for blocked panes (see **Stall threshold**
and **Worker timeout** under [Watchdog and deciders](#watchdog-and-deciders)) cover a Pi seat only when both the
receiver and herdr's own Pi integration (`herdr integration install pi`) are in place. They cover dialogs of Pi and
its extensions, but not a question that a shell command prints inside a tool call. If an older receiver file is
installed, run `anjir2 install pi`, answer `y` to replace it, then restart the Pi session.

Install ends with two checks that only read and never write. The first is the Claude bypass mode. anjir2 starts Claude
workers with `--dangerously-skip-permissions`, and Claude asks once per profile to accept that mode. When the profile's
`settings.json` does not contain `"skipDangerousModePermissionPrompt": true` (a missing file counts as not containing
it), install prints `note: anjir2 starts Claude workers with --dangerously-skip-permissions. Claude asks once per
profile to accept that mode, and a worker pane waits on that question. Accept it before your first run: <prefix>claude
--dangerously-skip-permissions, answer 'Yes, I accept', then /exit.` Run that command once before your first run;
`<prefix>` is the `CLAUDE_CONFIG_DIR=<dir> ` of the profile, or empty when a bare `claude` already uses it. When the
key is there, install prints nothing. A fresh Claude profile asks one more question, once per repository: whether you
trust it. In a task's worktree, Claude Code 2.1.355 shows `Trust this repository?`, the main checkout and `Opened from
<worktree>`, with the cursor on `No, exit`. A running watchdog answers that screen, and `Trust this folder?` for the
task's own worktree: it moves the cursor to the yes and presses Enter only after it has read the cursor there. Any
other trust menu whose cursor starts on No gets no key: the manager gets a notice, and you answer it in the pane. To
settle both questions before the first run, run `<prefix>claude --dangerously-skip-permissions` once in the repository,
answer yes to the trust question and then `Yes, I accept`, then `/exit`. herdr reports a pane that shows the trust
question as blocked (checked with Claude Code 2.1.355), so a pane whose trust question nobody answers waits with no
time limit. For the bypass question that is not verified: if herdr does not report it as blocked, the worker timeout
(`worker_timeout_minutes`, 30 minutes by default) stops the task. When the file cannot be read or is not a JSON object,
it prints `note: Claude bypass-mode acceptance not checked (<file>: <error>)`. The second check is herdr's agent
integration, which lets `anjir2 say` find the session in a Claude or Pi pane. Install runs `herdr integration status`
and prints one line for each of claude and pi it set up: `herdr integration: <h> ok` when the integration is current,
or `herdr integration: <h> is not installed in <profile>; anjir2 say reaches a <h> seat directly only with it. Run:
<prefix>herdr integration install <h>, then restart the <h> seat sessions.` when it is missing. For claude the prefix
is the same as above; for pi it is `PI_CODING_AGENT_DIR=<dir> ` only when the shell sets that variable to another
folder. Any other state prints `herdr integration: <h> <state> (not checked)`, and a harness that herdr does not list
gets no line. When the check cannot run, install prints `herdr integration: not checked (dry-run)`, `herdr integration:
not checked (herdr not found)` or `herdr integration: not checked (<error>)`. Both checks are skipped with `--dest`;
the bypass check runs only when install sets up Claude, and the herdr check only when it sets up claude or pi.

```
anjir2 install                   # every harness whose config folder exists (claude, codex, ...)
anjir2 install claude pi         # the named harnesses; a missing folder is created
anjir2 install --dry-run         # print what would be written; write nothing
anjir2 install --dest DIR        # write DIR/<skill name>/SKILL.md for each skill; no harness, no other file
anjir2 install claude --print-hooks   # print the three anjir2 Claude Code hooks for this executable; write nothing
```

Each skill file is `<skill name>/SKILL.md` inside the folder, so a named harness gets one folder per skill. Every file starts
with a marker line after the frontmatter. Install can overwrite a file with the marker. It refuses files without the
marker and symlinks at the target, and it never deletes anything. If you name a harness or use `--dest`, a refusal
stops the whole run before any write, and install reports every planned file.

If you run `anjir2 install` without naming a harness, it skips only the harnesses whose folders have refused targets.
It writes skills for the others and continues to the plugin and hook offers. The skip message is
`skipped <harness>: "<first refusal>"; nothing written through <harness>'s paths (<n> of its files refused); name <harness> to see each one`.
If a file in a skipped harness links to a file another harness writes, the linked content still changes. Install does
not prevent two installs from running at once. If one skips a harness or stops, run install again after both finish.

Install also offers humanizer and antislop for Claude and Pi, and antislop for Codex, through their own installers. For
Claude, it uses the profile named on the first output line. Each plugin needs a yes; `--no-plugins` skips the offers.
After the plugins, `anjir2 install claude` offers three hooks for the profile's `settings.json`: SessionStart restores
seat context, PreToolUse guards the question menu of the manager and the architect and the manager's repository edits,
and UserPromptSubmit reminds the manager and architect which language to write in. One `[y/N]` question covers the
hooks that need to be added or updated. See [Refresh of the manager and architect
sessions](#refresh-of-the-manager-and-architect-sessions).

## User rules

Keep rules you want agents to follow across repositories in `~/.anjir2/rules.toml`, with one `[rules.<id>]` table per
rule. Use 1 to 40 lowercase letters, digits or hyphens for each ID. A missing file means no user rules; a file that
cannot be parsed is a load error. Rule history is in `~/.anjir2/user.db`. Use the `anjir2 rule` commands under
[Usage](#usage) to manage rules or record changes made by hand.

`words` keeps your original wording. Only the selected seats get the rule. They read the first nonempty field in
this order: `text`, `translation`, `words`. In `rules.toml`, `seats` takes the string `"all"` or a TOML list of seat
names. A comma-separated string fails with `seats "manager,architect": want "all" or a list of names`. On the command
line, use `--seats all` or `--seats a,b`.

```toml
[rules.reply-language]
seats = ["manager", "architect"]
words = "Answer me in Indonesian."
text = "Answer the user in Indonesian."

[rules.no-force-push]
seats = "all"
words = "Never force push."
```

A repository can add `[rules.<id>]` tables to `.anjir2/project.toml` with `seats`, `words`, `text`, `translation` and
`source`, but no `locked` key. Here `seats` takes one string, either `"all"` or comma-separated names. A TOML list
prevents the project file from loading. anjir2 skips a rule with an invalid ID or seat string and prints a note.
A project rule replaces a user rule with the same ID unless the user rule is locked, in which case anjir2 ignores
the project rule.

```toml
[rules.usage-pin]
seats = "manager, architect"
words = "A new command needs its usage line in main.go."
source = "the team's decision"
```

The manager and architect get their matching rules in the `USER RULES` section at session start. Run prompts show
matching rules under `User rules (they win over this prompt where they apply):`. The built-in skills include the
matching user rules at install time. If those skills are older than the user rules file, the session context says
`rules: the installed seat skills are older than ~/.anjir2/rules.toml; run anjir2 install`.

## Watchdog and deciders

The watchdog (`anjir2 watchdog`) is a long-running process that watches running agents and applies a rules table. Configuration and usage are documented in [docs/design.md §7.1](design.md#71-as-built-in-m3). It also sweeps leftover temporary folders; see [Temporary folders](#temporary-folders).

**Known gap:** the rules table has rows for switching the model of a stalled run and for answering a user question
with a recorded rule, but the watchdog loop does not fill their inputs (`RosterLeft`, `UserQuestions` and `Rules`). So
a run that stalls after its resume escalates at once, with no switch-model step, and a recorded rule never answers a
user question, because nothing supplies user questions yet.

**Mode:** Set with `anjir2 set watchdog off|dry-run|on` (default `on`), or pass `--no-watchdog` on `anjir2 run`. The setting is stored in the ledger, not in `.anjir2/project.toml`. A running watchdog keeps its mode until it exits; a changed setting applies only to newly started watchdogs. Automatic startup (when `on`) starts a detached watchdog in herdr runs; `--no-watchdog` or `off` disables it.

**Subscription notice:** A running watchdog reads the subscriptions at start and then
hourly; a start within 10 minutes of the last stored read waits for the hour. It stores
the last read time and, per account, the stored state `ended` or `active` and a pending
state in the ledger setting `subscription.state`. It sends the manager one message per
read that has something to report, for information only; no lane is ever changed. The
message starts `anjir2 subscription notice, for information only: lanes change only on
the user's choice.` An account already stored changes state only after two equal
readings: the line is `subscription ended: <account>; used by <seats>` or
`subscription active again: <account>; used by <seats>`, and for an account no seat
uses it ends `; no seat uses it` instead. On the first reading, an ended account that
a seat uses is reported at once, and an active account that no seat uses is reported
once as `account not used: <account>: <advice>`, unless its use is in doubt. An
unreadable read reports and stores nothing for that account. The notice needs a
manager pane: without one it reads nothing. `--once` reads nothing. In dry-run mode
the watchdog records one marked event row and sends nothing. The notice is off with a
top-level `cmd` or a `~/.anjir2/quota.toml` that does not load; an edit to that file
counts from the next watchdog start. It runs only while a watchdog runs.

**Stall threshold:** `stall_after_minutes = 10` (default, range 1-240) in `.anjir2/project.toml`. The same value is used by the live stall guard and the watchdog. When herdr reports a silent pane as blocked on a dialog, the live stall guard does not interrupt it for its silence and restarts the stall clock. A pane whose state cannot be read does not count as blocked. The watchdog still handles the dialog: it answers by rule or through the deciders, or escalates.

**Permission prompts:** Claude Code can stop at `Do you want to proceed?` before it runs a command. The watchdog never
answers that prompt. When Claude shows a countdown and will block the request by itself, the watchdog does nothing;
otherwise it sends the manager one notice, `permission prompt waits for the user: <command>`. When anjir2 can read the
prompt, the notice holds the whole command, cut at 600 characters, and names the two ways to answer:

```bash
anjir2 seat answer T-n --allow-once   # press Yes once, for a command on the repository's list
anjir2 seat answer T-n --deny         # press No; the agent then waits, so tell it what to do instead
```

Each answer is recorded as an event of the task, `permission allowed once: <command>` or
`permission denied: <command>`. Both forms are refused when the task does not have exactly one running run, when that
run is not Claude, when the prompt on the screen cannot be read, or when it changes during the check. `--allow-once` is
also refused when the command on the screen is not the one the Claude session is waiting on, when it asks to run outside
the sandbox, or when the list does not allow it. The user then answers in the pane, or you use `--deny`.

The list is in `.anjir2/project.toml`. It is empty by default, so `--allow-once` allows nothing until you fill it:

```toml
[permissions]
allow = [
  { command = "npm test" },
  { command = "git diff", options = ["--stat", "--name-only"] },
]
```

An entry matches a command that starts with the same words, unquoted. Every option in the command must be in `options`,
written the same way; `--name=value` is listed as `--name`. Other words may follow, such as file names. So the second
entry allows `git diff --stat src/` and refuses `git diff --output=x`. List only commands and options you would accept
with any argument.

The check refuses a command of several lines, and pipes, redirections, `;`, `&`, `$` and wildcards outside quotes. It
also refuses a path that leads outside the repository and the task's worktree, a path with `..` or `.git` in it, and a
file git ignores. The folder the command runs in must pass the same path rules.

**Disk floor:** `min_free_disk_gb = 5` (default, in GiB, range 0 to 1000; 0 turns the guard off) in
`.anjir2/project.toml`. `anjir2 run` refuses to start while the worktrees dir or TMPDIR has less free space than that,
and its error names both paths with their free space. The run refusal also names up to three of the largest
folders under the worktrees root, each with its size, flattened onto the same line, and closes that list with a
pointer to `anjir2 gc` (see [anjir2 gc](#anjir2-gc)); a root that cannot be read or holds no folder adds nothing.
The worktrees root here is the parent of `worktrees_dir` as written. A relative `worktrees_dir` is read from the
directory you run the command in, not from the repository, so the refusal can name other folders than
`anjir2 gc` lists.
A running watchdog sends the manager one notice per low episode,
and one escalate when the episode has lasted as long as `stall_after_minutes`. Every low-disk line names the time the
space was measured. For each volume, one watchdog sends that notice and one the later reminder for all
repositories of the user, so the other managers get none of their own. `anjir2 resume` runs the same check
first. Once an episode has started, a path counts as low until its free space is at least the floor plus 1 GiB, so an
escalate can show 5.4 GiB free against a floor of 5.

**Worker timeout:** `worker_timeout_minutes = 30` (default, range 1 to 240) in `.anjir2/project.toml`. It bounds each
wait for an agent's report: the writer's report and each fix report, each reviewer report and a spec phase's report.
The same bound applies to the test command when a task lands, when `anjir2 brief check` applies a brief's diff block,
and to each test command that runs on a test machine (see [Test machines](#test-machines)). When a report wait runs out,
the task stops with cause outside and keeps its worktree, so `anjir2 continue T-n` can pick it up again (not for a
spec-tier task); its pane closes unless `keep_panes = true`. `anjir2 run`,
`anjir2 continue` and `anjir2 resume` read the value when they start, so a changed value does not reach a task that is
already running. There is no per-user default: set the key in each repository that needs a different bound.

Time a pane is blocked on a dialog does not count toward the timeout of a report wait. anjir2 reads the pane about
every 30 seconds (every tenth of `stall_after_minutes` when that is shorter), and once more when the deadline has
passed. The state found at a read counts for the whole time since the read before it, so the blocked time is an
approximation. A state that cannot be read counts as working time. Blocked time has no upper limit: answer the
dialog, or run `anjir2 stop T-n "<reason>"` and then `anjir2 close T-n "<reason>"`. The test command of a landing and
of `anjir2 brief check` has no such allowance and keeps its plain bound.

**Odd output:** The watchdog also looks at what a working pane shows, on run panes and on the manager and architect
panes, and knows three kinds. `O1` degenerate output: the last 20 non-blank lines hold at most 2 distinct characters,
or one line occurs 10 times among them. `O2` cycling screen: two screens alternate within a 4-tick window (about 2
minutes at the default 30 s interval). `O3` frozen behind a timer: one screen stays unchanged for 5 minutes, with
spinner glyphs and digits masked. A kind counts once it has held on 3 consecutive working ticks; then that pane's
memory starts over, and a pane that stops working resets it too.

On a run pane the watchdog writes the row `odd-output <pane> <O>: <what> [run:<id>]`, ending in ` [dry-run]` in dry-run
mode, and the flow acts on it while it waits for the agent. The first row of a wait is only a baseline. A newer one
interrupts the agent and asks it to continue (`odd output (<O>): interrupted the agent and asked it to continue`).
After that interrupt, another odd row or a stall in the same wait stops the task with cause outside (an odd row gives
`stalled: odd output (<O>) after the interrupt`). The worktree is kept, so `anjir2 continue` can take the task up
again. A dry-run row never acts. One false positive is known: a Claude Code agent that thinks for over five minutes
shows only a line like `✻ Thinking… (5m 12s · ↓ 3.4k tokens)`, which reads as `O3` once the digits are masked. It
costs one interrupt, never a stop on its own.

On the manager or architect pane, each sighting runs the project's `notify_cmd` (when set) once, with the message
`anjir2: odd output in the <seat> pane (<O>: <what>)` as its last argument and in `ANJIR2_NOTIFY_MESSAGE`, and the seat
in `ANJIR2_NOTIFY_SEAT`. Then the watchdog writes one row without a task,
`odd-output <pane> <O>: <what> in the <seat> pane; <outcome>` (ending in ` [dry-run]` in dry-run mode). For `O1` and
`O2` it sends Escape, but only outside dry-run, only while the seat is not held for a refresh, and only when the input
line, read right before, is empty or holds only dim text. The outcome is one of `frozen screen: notice only` (for
`O3`), `dry-run: not interrupted`, `seat held for a refresh: not interrupted`, `input line unreadable: not
interrupted`, `input line not empty: not interrupted`, `interrupted` and `interrupt failed: <error>`. No continue
prompt is typed, and a seat is never stopped. A pane that keeps the odd screen while it works counts again after 3
more ticks, and each count runs `notify_cmd` again.

**Deciders:** Model deciders are optional and configured in `.anjir2/project.toml`. Order: rules, then model deciders in file order, then the user. A model decider acts only on reversible questions; `delete`, `install`, `push` and `merge` always go to the user. Example:

```toml
decide_threshold = 0.8

[[deciders]]
name = "kenari"
type = "openai_compat"
base_url = "https://kenari.id/v1"
model = "qwen3-5-397b-a17b:free"
key_env = "KENARI_API_KEY"
timeout_seconds = 20
```

A local imajev endpoint:

```toml
[[deciders]]
name = "imajev"
type = "openai_compat"
base_url = "http://127.0.0.1:8080/v1"
model = "imajev"
```

`key_env` names the environment variable that holds the API key, never the key itself. Swapping provider or model is a config change only. Ledger rows show source, provider/model and probability.

## Board

`anjir2 board` shows the tasks of the repository in a terminal, read from the ledger, and redraws every second.
Frames are wide at 61 columns or more and narrow at 60 or fewer. The full layout is for panes above 16 rows;
compact is for 16 or fewer. These examples use neutral repository and task names, with the shape of a 120-column
wide frame and a 60-column narrow frame.

```text
ʕ•ᴥ•ʔ AnjiR! shop  🌿 main a1b2c3d                                                        ✓ test   🐕 ●   💾 44G   08:22
 NEEDS YOU 0    ▸ 1 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output   ✓ 2 landed today

╭─ tickets · 1 open ───────────────────────────────────────────────────────────────────────────────────────────────────╮
│   task   title                                      brief    write    test     review    fix   verify land     total │
│ ▸ T-3    document quota providers                   ✓ 1m07   ▸ 0m48   ·        ·         –     –      ·         1m58 │
│          now   doc-writer · pi openai/gpt-6.1-sol                                                                    │
│                                                                                                                      │
│ ✓ done  ▸ running  ■ stopped  ✗ failed  ◆ ready  ↻ applying  · next  – not needed  (time per stage)                  │
╰──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────╯

╭─ seats · who works ─────────────────────────────────────╮  ╭─ providers · quota and errors ──────────────────────────╮
│ ● doc-writer    pi openai/gpt-6.1-sol T-3 write         │  │ ✓ openai   in use by T-3                                │
│ ○ code-reviewer claude opus          idle               │  │     A      48% 5h · 17% 1wk                             │
╰─────────────────────────────────────────────────────────╯  │     B      0% 5h · 100% 1wk                             │
                                                             │ ✓ claude   9% 5h · 49% 1wk                              │
                                                             │ ✓ kenari   1% 1mo · 7% 1wk                              │
                                                             │   zai/* off Mon-Fri 13:00-17:00 WIB (not_during)        │
                                                             ╰─────────────────────────────────────────────────────────╯

╭─ landed · 2 today, newest first · h history ─────────────────────────────────────────────────────────────────────────╮
│ 08:11  T-2    a1b2c3d  explain account usage                                                   12m46  ok gpt-6.1-sol │
│ 07:35  T-1    d4e5f6a  add a version flag                                                      15m42  one-shot       │
╰──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────╯
 ↑↓ select   enter details   h history   esc back   q quit                                         board w1:p2 · 120×40
```

```text
ʕ•ᴥ•ʔ AnjiR! shop  🌿 main a1b2c3d                     08:22
✓ test  🐕 ●  💾 44G
 NEEDS YOU 0    ▸ 1 running   ✓ 2 today

╭─ tickets · 1 open ───────────────────────────────────────╮
│ ▸ T-3    write 0m48                                 1m58 │
│   document quota providers                               │
│   brief ✓ › write ▸ › test · › review · › land ·         │
│   now  doc-writer · openai/gpt-6.1-sol                   │
╰──────────────────────────────────────────────────────────╯

╭─ seats ──────────────────────────────────────────────────╮
│ ● doc-writer    openai/gpt-6.1-sol  T-3                  │
│ ○ code-reviewer opus               idle                  │
╰──────────────────────────────────────────────────────────╯
╭─ providers ──────────────────────────────────────────────╮
│ ✓ openai   in use by T-3                                 │
│     A      48% 5h · 17% 1wk                              │
│     B      0% 5h · 100% 1wk                              │
│ ✓ claude   9% 5h · 49% 1wk                               │
│ ✓ kenari   1% 1mo · 7% 1wk                               │
╰──────────────────────────────────────────────────────────╯
╭─ landed · 2 today ───────────────────────────────────────╮
│ 08:11 T-2   a1b2c3d explain account usage                │
│ 07:35 T-1   d4e5f6a add a version flag                   │
╰──────────────────────────────────────────────────────────╯
 ↑↓ select  enter details  h history  q quit          60×34
```

A wide frame draws a one-line header, the count strip, a blank line in the full layout, the body and the key-hint
footer. A narrow frame uses a two-line header and narrow forms of the strip and footer. Neither frame draws a seat
strip, a landed line, a ledger line or a watchdog line.

The header has the mascot and logo, repository, branch, commit SHA and repository state on the left. Test status,
the watchdog (`🐕 ●`), free disk and clock are on the right. A short line drops test status, then disk, keeping
the watchdog and clock. The narrow header puts the left group and clock on line one, and test, watchdog and disk
on line two. A read error or empty-ledger message appears under the header when needed.

The watchdog dot is green when the heartbeat is on time. It is yellow before the first tick or when the last
heartbeat is more than two tick intervals old, and red when the heartbeat is stale or no watchdog is running.
Only the green dot blinks, switching between `●` and `○` every half second. `anjir2 board --once` draws it solid.
`anjir2 status` shows the heartbeat age in the watchdog line, for example `watchdog: running (heartbeat 12s ago)`,
`watchdog: stale (heartbeat 2h00m ago) - runs are not watched` or `watchdog: not running` if there is no running
watchdog or stale heartbeat to report.

The count strip starts with ` NEEDS YOU <n> ` in reverse red when rows wait for you, ` NEEDS YOU 0 ` dim while tasks
run or wait to land, or ` NOTHING OPEN ` in reverse green otherwise. It then counts running tasks, applying tasks
(when any), ready tasks, open decisions, odd output and landings today. Whole counts drop from the right when space
runs out. The narrow strip leaves out zero counts and calls the landed count `today`.

The body contains these boxes when they have something to show:

- `needs you`: each open decision with its question and answer command, and each task waiting for you with its stop
  reason and the command to move it on. A task stopped on a provider API error resumes when the provider answers,
  so it shows no command. After a new agent starts, an old provider block no longer keeps the task in `needs you`:
  anjir2 records `api error over: a new agent started`, an event that `anjir2 show` does not print. An answered decision
  with `--task T-n` adds a `route` event, `D-<id>: <answer>` on one line. The board lists that stop with the running
  tasks while the route is its latest event. Any later event puts it back in `needs you` if it is still stopped. An
  unknown task or one that is not stopped records no decision. If the decision is saved but the route event cannot be
  written, the error says the decision is not linked.
- `heads-up`: odd output the watchdog saw in run and seat panes, and ready tasks with what each waits for.
- `tickets`: open tasks, one row each with stage columns `brief`, `write`, `test`, `review`, `fix`, `verify`, `land`
  and total time. Detail rows under each task are `now`, `last`, `lane`, `land` and `ready`, each only when it has
  something to say. A pane too narrow for the columns uses a ticket card box instead.

  The `lane` detail row shows the moves of the newest kind of round: `review`, `brief`, `verification` or `writer`. With
  two rounds of that kind it shows the moves of both together. The row starts `<kind> fell back: `; when the task stopped
  with `no reviewer lane left` or `no reviewer lane started: ...`, it starts `<kind>: ` and ends `no lane left`. Each hop
  shows the lane left and its reason: a blocked hop reads `error <label>` (or `blocked`), a skipped one reads `skipped`,
  and other moves read their reason, such as `0 percent left` or `quota is back (<n> percent left)`. Lines that only
  clear a stored provider block or record a lane started inside its block are left out.
- `now`: on an idle board with nothing to ask and nothing to watch, this replaces the tickets box. It shows the most
  recently landed task, if any, and where to start the next one. When it has a busy manager or architect to list,
  the box starts with `Seats at work.` instead of `All quiet.` and lists one line per busy seat. A recorded activity
  reads `<seat> running <age>: <activity>`. For example, `anjir2 brief check` in a manager or architect pane records
  `brief check <file name>` while it runs. If the check is force-killed, its line can remain until that seat's next
  brief check. The box shows `architect working` for a working architect pane, or `<seat> waits on a background job`
  for a seat waiting on a job, with `: <job>` if the job is known. The manager pane is where you talk to anjir2, so
  its working state alone does not add a line. The wide form puts the landed task's title on its own rows; the
  narrow form wraps the text.
- `seats`: one row per team member, with glyph, seat, model and state.
- `providers`: one row per quota lane, with a glyph showing whether a model is blocked and usage such as
  `27% 5h · 9% 1wk`, `10004/10000 1wk`, `unreadable (<reason>)`, `subscription not active` or `usage not read`. When the quota settings load, a
  lane with no usage lines whose models all name a provider with no quota table reads `no quota table` instead of
  `usage not read`. A lane with two or more accounts
  puts the lane on its own row, with any block or in-use text, then each account on a row indented four cells in the
  order `anjir2 quota` prints them. Such a box aligns all states in one column; a state that does not fit moves to
  a row under four blanks. The wide form also lists off-hours rows such as `zai/* off ... (not_during)`.
- `landed`: the newest landings, newest first, at most five, with time, task, commit and title. The wide form adds
  time taken and a review column: `ok <model>` without the provider prefix, `one-shot`, or `by hand` in yellow.
  The review column fits its widest text within 8 to 22 cells and cuts longer text with `…`. The narrow form marks
  a hand landing `hand`. A row below lists tasks that did not land because their brief had gaps, each with the task
  relaunched in its place. The wide title is `landed · N today, newest first · h history`; with no landing today it
  omits `N today`.

The wide frame puts seats and providers side by side; the narrow frame stacks them. A frame too short for its body
gives up blank gaps, then landed rows from the bottom, then the providers box, then the seats box, then detail rows
of the lowest task ids. The board keeps the `needs you` and `heads-up` rows and scrolls if the body still cannot fit.
When you open the board in a short pane, the body starts at the top, with `needs you` as the first box if present.
The board follows the selected task after you use a key to move the selection. An idle wide frame too short for
the boxes, and a narrow idle frame with something waiting, keep rows of the last finished tasks with their stage
by name instead. Compact layout omits the blank line under the strip and uses the same body-fitting order.

The board pane is kept at 23 rows or more when its column has room (every other pane keeps at least 5), so it shows the
full layout; in a shorter pane or tab, `anjir2 board` falls back to the compact layout.

The board opens by itself at the top right when you run a task, unless you run `anjir2 set board off` or pass
`--no-board`. The manager pane gets one line per finished task with the result, unless you pass `--no-notify`. Open it
by hand in a second pane or tab: `anjir2 board` in the repository, or `anjir2 board --repo DIR` from anywhere.

### Board keys

In the task list, Up and Down move the selection one task. PageUp and PageDown move by the body rows minus one (at
least one task); Home and End select the first and last. At the first task Up and PageUp scroll the board instead, and
at the last task Down and PageDown do, by one row or one page, so you can read the rows above and below the tasks. The
selection stays on that task while you scroll. The opposite key first scrolls back until the selected task is in view,
then moves the selection again. With no task in the list, these four keys always scroll. Enter opens the selected
task's detail, `h` opens landed history, and `q` or Ctrl-C quits. Esc does nothing in the list.

History is a box of every landing, newest first, titled `landed history · N landings, newest first`. Each row shows
time, task, commit, time taken, review and title; `▶` marks the selected row. Up, Down, PageUp, PageDown, Home and End
move the selection. Enter opens that task's detail; going back returns to the same history row. Esc closes history,
and `q` or Ctrl-C quits the board.

Detail shows the text `anjir2 show T-n` prints, reloaded every second. Up, Down, PageUp, PageDown, Home and End scroll.
Esc, `q` and Enter go back to the list or history with its selection kept; Ctrl-C quits the board.

The wide footer reads `↑↓ select   enter details   h history   esc back   q quit`, followed at the right by
`board <pane> · <width>×<height>` (without a pane, `board <width>×<height>`). A short line drops whole hints from the
right and keeps the tag. The narrow footer reads `↑↓ select  enter details  h history  q quit` and the frame size,
with the same hint-dropping rule. The watchdog is in the header; the footer is the last line.

`anjir2 board --once` prints one frame without colors and exits, for scripts. `NO_COLOR` turns colors
off. The board only reads the ledger and never changes it.

## Architect pane

The architect seat is a persistent Claude session in its own herdr pane that guards the goal, checks design notes and
specs, and decides reversible choices. It writes nothing. It reads a ticket's diff before the push only when the ticket
changes security or stored data, deletes files by itself, or its review gave a blocking verdict. For a brief it gives
goal, boundaries, files and required tests, never a patch or a diff block. You start that session yourself in its pane;
anjir2 launches nothing for it. Then set the pane id:

```bash
anjir2 set architect.pane <pane id>   # no whitespace; an empty value clears it
```

anjir2 feeds the pane with ledger events: report, merge, escalate, close, verdict, watchdog, and test lines that start
with "fail". The run process feeds every 3 seconds and once more when the run ends; the watchdog feeds on every tick,
dry-run included. A long line goes as numbered parts of at most 600 runes. A failed send keeps its event for the next
feed. `--no-notify` stops the run's own feed; the watchdog tick is not affected by the flag.

If the architect pane is gone or holds no agent, the manager pane gets one notice and you get one herdr notification
per outage. The feed waits until the pane is back.

Messages between the seats go through `say`. It prints `sent to <target> (native)` when it reached the seat's session
directly, or `sent to <target> (inbox file <path>)` when it wrote the message to a file and typed a pointer line into
the pane; a held message prints a line that starts with `queued:`. That is not proof the agent read it.

```bash
anjir2 say --to architect --from manager "<one question and the options>"
anjir2 say --to manager -    # the text comes from stdin, 8 KiB at most
```

The architect no longer gets the manager's finished turns. `anjir2 install claude --print-hooks` prints no Stop hook,
and anjir2 writes none. The command `anjir2 event manager-turn` still exists so that a Stop hook added by an earlier
version keeps working: it forwards nothing and always exits 0. You can remove that Stop hook from your Claude
profile.

Project decisions are recorded with `anjir2 decision add` and listed with `anjir2 decision ls`. Limits: 2000 runes for
the question, 2000 for the answer, 1000 for the why. An open question takes `--details "<text>"`, the long text with the
options, up to 8000 characters; `--details` is refused when blank and refused on an answered decision add. An open
question over its 2000 runes is refused with the advice `put the rest in --details (up to 8000)`. An open question
takes `--why` too, and `anjir2 decision ls` prints it. A read-only open does not migrate a ledger older than schema 5
and shows it no decisions; the next write open migrates it.

A question can offer lettered options, and `--yes-option` names the one that means yes:

```bash
anjir2 decision add "size: continue T-3: keep the task over the line limit? (a) yes, (b) no" --open --yes-option a
anjir2 decision answer D-7 "yes, keep it" --by user --option a   # a bare letter as the answer works without --option
```

A question that gives permission needs such options: one that starts with `quota: `, `size: `, `fix: continue `,
`brief: run `, `goal: done ` or `goal: clear ` is refused without `--yes-option`, and so is recording it already
answered `--by user` or `--by delegate`. Lettered options may stand in the question or in the details, but a question
that gives permission must show its yes option in the question itself. The decision for `anjir2 queue retire` needs a
yes option too. The commands that use the answer compare the recorded letter with the yes option and ignore the words.
An old question without options still passes on an answer that starts with yes, or on the user's answer marked with
`--quota-yes`, except for `queue retire` and `--rounds-ok`, which always need the letter. `--quota-yes` is refused on a
question with options.

The board shows the details under the question in the needs-you box. `anjir2 decision ls` prints the details under the
question, open and answered alike, and `--json` holds them as `details`; `--open` lists only the questions still
waiting for an answer. `anjir2 status` points at them with `(details: anjir2 decision ls --open)`.

The manager skill asks the architect first. A `blocking: <reason>` answer binds it until you say otherwise.

### One manager for two repositories

The manager pane of one repository can also take the messages of a second repository. In this section, A is the
repository the manager pane runs in, and B is the second repository. Every anjir2 command acts on the repository of
its working directory, so B's commands run from A's manager pane with B as the working directory, for example
`cd /path/to/B && anjir2 run "<task>"`. To set it up:

1. Run `anjir2 init` in each repository that does not have its anjir2 setup yet.
2. In A, run `anjir2 set serves /path/to/B`. The value takes absolute paths, comma separated, at most 16; an empty
   value clears it. anjir2 stores each entry as the main checkout of its repository and refuses a relative path or
   a path outside a git repository. A's `manager.pane` must name the manager pane: A's own `anjir2 run` from that
   pane stores it.
3. In B, run `anjir2 set manager.pane <pane id>` with the id of A's manager pane (`echo $HERDR_PANE_ID` in that
   pane prints it), or let B's first `anjir2 run` from that pane store it. That run stores the pane only when step 2
   is done.
4. Give B an architect pane: in B, run `anjir2 set architect.pane <pane id>`, either for a pane whose directory is
   in B or for A's architect pane, which then takes B's messages under the same conditions (below).

B sends a message to a pane in A only when all three of these conditions hold at the moment it sends:

- B's `manager.pane` or B's `architect.pane` names the pane, but not both;
- A's `serves` lists B;
- A's setting for the same seat, `manager.pane` or `architect.pane`, names the same pane.

A message that passes starts with `[<B base>] `, where `<B base>` is the folder name of B's main checkout, so the
agent can tell B's tasks from A's. This covers every message B sends to the pane, whether it runs claude or pi: the
result line of B's tasks, B's watchdog nudges and notices, the queued lines that B's watchdog delivers later,
`anjir2 say`, the architect's event feed and ticket summaries, and the notice of an open decision. When a message
goes through the inbox, its file stays in B without the tag and the line that points to the file carries it. While A
refreshes that seat, B's lines wait in B's queue. They also wait when B cannot read A's refresh state. A queued line
without the tag, for a pane that is now A's shared seat for the same seat (a reused pane id, for example), is marked
delivered by B's watchdog without being sent, with one warning,
`seat <seat> queued message <n>: pane <pane> is a seat of <A> now and the row has no tag "<tag>"; dropped, not typed`.

Everything else stays with A, the pane's own repository. Keys, Escape and commands from B are refused for the pane. B
never labels it and never moves a pane under it, and B's refresh never touches it: no handoff request, no `/clear` and
no continue line. A handoff is the one thing stored in both: when `anjir2 handoff write` runs in B for a seat whose
pane belongs to A, it stores the handoff in B and in A, so A's refresh finds it, and prints a second line, `also stored
in <A>, the repository of the <seat> pane`. If B names A's pane but the conditions above do not hold, it stores the
handoff in B only and says why on stderr. `anjir2 status` shows the seats' models, not their panes, so it does not say
that a pane is shared.

When B is refused a pane in A and A's `serves` does not list B, anjir2 adds `(<A> does not list <B> in serves)`, with
the main checkout path of each repository, to the line that says so: to the `anjir2: pane owner: ...` warning of a
refused message, before `; nothing is typed into it`; to `anjir2: manager.pane not stored: <reason>` from
`anjir2 run`; to `anjir2: <seat> pane not labelled: <reason>` from `anjir2 set`; and to
`anjir2: send to <seat> failed: deliver: pane owner: ...` from `anjir2 say`, before `; nothing was sent`.

B's board opens on its own as well, when the board is on for B: B's run is inside herdr, without `--no-board`, and B
has no `anjir2 set board off`. When the worker column already has A's board at the top, B's run opens its board
directly below it, in B's directory, and later runs of B use it. Each board names its repository in its header
(`📦 <base>`). Both boards keep at least 23 rows, so the column needs 46 rows plus 5 for each other pane in it. In a
shorter column no second board opens: the run prints a line that starts with `anjir2: board pane: second board:`,
names the rows the column has and needs, and ends with `make the tab taller and run again`. No board opens under
A's board either when the pane right below it already runs a board.

### Refresh of the manager and architect sessions

The refresh keeps the manager and architect sessions short. When a seat's context reaches the gate (`refresh.gate`,
20 percent by default), anjir2 asks that session to write a handoff, waits until the handoff is stored, then types
`/clear` into the pane once the session waits for input (idle or done). The SessionStart hook prints the unanswered
reports of the manager, the user rules with their notices, the header, the user's language line and, when a goal is
active, its GOAL line, the decisions, the handoff, the open tickets and the skill line with the seat's duties back into
the cleared session, and the session carries on. The session is not exited. Worker sessions are not refreshed.

The refresh also keeps the seat's Claude Code `/goal`. Before `/clear` it reads the goal from the seat's transcript and
stores an active one with the session id it was set in; a goal that is not active any more drops the stored copy.
After the clear, once the continue prompt went in, the refresh types `/goal <condition>` back once. When that fails (a
control character, a transcript that cannot be read, or no goal record one minute after the typing), the condition goes
whole to the setting `refresh.<seat>.goal-lost`, the goal keys are dropped, and you get one desktop notification,
`anjir2: <seat> goal not restored`, whose body names the command that reads it:
``Run `anjir2 get refresh.<seat>.goal-lost` to see all of it.`` `anjir2 get` reads any setting.

Before the `/clear` of the manager session, anjir2 reads that session's transcript and stores the finished answers no
person has replied to since; this happens only for the manager seat and only in a Claude Code session, and the answer
to the wrap request is not one of them. After the clear, the hook prints those reports into the session between two
marker lines, before the rest of the start-of-session text, with the order to show them to the user word for word.
Across refreshes, they are kept until a person has written something in the session: when the user stays away over
several refreshes, each new session gets them again, the older ones first; a `/clear`, a line anjir2 types and a
message of another session are not a person's input. At most 6000 bytes are stored: the older reports are left out
first, and the text then starts with a line such as `(2 older reports left out)` (for one report it says `report`);
when the newest report alone does not fit, it is cut short and ends with `[cut]`.

Refresh is on by default, but it sends no wrap request until the SessionStart hook is in place. To switch it on:

1. Add the SessionStart hook to the `settings.json` of the Claude profile. This hook is what gives the context back
   after `/clear`. Run `anjir2 install claude` in a terminal. After the skills and the plugin questions it looks for
   its three hooks: SessionStart, the PreToolUse guard for the two seats' question menu and the manager's file
   edits, and the UserPromptSubmit language reminder. For hooks it needs to add or update, it prints
   `hook: <label>: this group is added to <file>:`, the JSON, and one `it runs ...` line per hook, for example
   `hook: claude SessionStart: it runs <exe> event session-start on clear, compact, startup and resume`. One `[y/N]`
   answer covers them all. The label is `claude <event>` for one hook or `claude hooks` for several. On `y`, install
   adds the missing groups and widens an existing anjir2 group whose matcher is exactly `AskUserQuestion` in place
   to `AskUserQuestion|Edit|Write|MultiEdit|NotebookEdit`. It replaces the file in one write, keeps its permissions
   (0600 if it creates the file), and preserves other settings and hooks. Key order and spacing may change. If
   `settings.json` is a symlink, install writes to its target and keeps the link. If the file is not a JSON object,
   install leaves it alone.

   The guard blocks Claude Code's question menu (`AskUserQuestion`) for the manager and the architect, and only while a
   task is open, working or in review, or the manager has a wait set for a future time. The hook tells the manager to
   record the question with `anjir2 decision add "<question>" --open`. It tells the architect to look in `anjir2
   decision ls` first, then to record the question the same way and tell the manager. At any time, the guard blocks the
   manager's `Edit`, `Write`, `MultiEdit` and `NotebookEdit` calls on files inside the repository or any of its Git
   worktrees. It says `anjir2: the manager seat writes no code; start the change with anjir2 run "<task>"`. Edits
   elsewhere, calls from other seats and errors in the check do not trigger a denial.

   With `HERDR_PANE_ID` unset or empty, `anjir2 event pre-tool-use` and `anjir2 event user-prompt` print nothing and
   return before any Git call. In a herdr pane, when a hook looks up the session's pane, it asks herdr once without
   retrying. The call is bounded at 500 ms, about 2.5 s on a hung herdr because the runner can wait another 2 s for
   the output pipes.

   If some of the three hooks are in place, install shows, asks about and adds only the missing ones. When exactly
   one is missing, the label names that event. With `--dry-run`, install writes no skills and no hooks; it prints
   the snippet for any missing hooks. If you answer no or press Enter, the input is not a terminal, or install
   cannot read or merge `settings.json`, install still writes the skills. It leaves `settings.json` unchanged and
   prints the snippet to add by hand.
   If install cannot find its executable, it points to `--print-hooks` without printing the snippet. If all three
   hooks are in place, install prints `hook: claude: already in <file>: skipped`. Without SessionStart, the refresh
   warns and names the same two ways to add it. To see only the snippet:

   ```bash
   anjir2 install claude --print-hooks   # the three hook groups (SessionStart, PreToolUse, UserPromptSubmit); writes nothing
   ```
2. Both seats must run their Claude sessions in the Claude home that anjir2 reads, and the SessionStart hook must be in
   that home's `settings.json`. The default home is `~/.claude`; an inherited `CLAUDE_CONFIG_DIR` is not used.
   For another home:

   ```bash
   anjir2 set claude.home /path/to/claude/home
   ```

   Each seat resolves its own home: `refresh.manager.claude-home` or `refresh.architect.claude-home` when it holds an
   absolute path, else the shared `claude.home`. An empty or relative value is ignored. To give a seat its own home:

   ```bash
   anjir2 set refresh.manager.claude-home /path/to/manager/claude/home
   anjir2 set refresh.architect.claude-home /path/to/architect/claude/home
   ```

   The refresher measures the seat's transcript, reads its last prompt and checks its SessionStart hook in the home
   the seat resolves to. `anjir2 install claude` asks before it writes any hook, and it writes only into the
   repository's home (`claude.home`, or `~/.claude` when unset); when the SessionStart hook is already in that
   `settings.json`, nothing more is needed. For a seat with its own home, add the SessionStart hook to that home's
   `settings.json` by hand, from the snippet `anjir2 install claude --print-hooks` prints.

   When no transcript is found in the seat's home, the refresher sends the seat
   one notice naming the seat, the session and the searched path, at most once per pane, agent and session, and asks
   the seat to write its handoff by hand. The watchdog log gets a line naming the seat, its pane and the path.
3. If a model's context window is not in anjir2's table and you have not set one, anjir2 measures the seat against
   the default, 1,000,000 tokens, and sends the wrap request at the gate as usual. Set the window when the model's real
   one is smaller than the default; otherwise the wrap request comes too late. A model in the table uses the table's
   window unless you set one. Each seat has its own setting:

   ```bash
   anjir2 set refresh.manager.window <tokens>     # the manager seat only
   anjir2 set refresh.architect.window <tokens>   # the architect seat only
   anjir2 set refresh.window <tokens>             # both seats, for any seat without its own setting
   ```

   A seat's own value wins over `refresh.window`. A value that is not a positive whole number is ignored, and the global
   value applies to that seat. A project can also give a model's window in `.anjir2/project.toml`, as
   `window = <tokens>` in a `[models."<model>"]` table; the settings above win over it, and it wins over anjir2's table.
   The watchdog reads the project's windows when it starts, so a change to `.anjir2/project.toml` takes effect after a
   watchdog restart; the `anjir2 set` values are read at each check. The table is `assets/models.toml`:
   `claude-opus-5-5`, `claude-sonnet-5-5`, `claude-haiku-5-5`, `claude-fable-5-2`, `claude-opus-5`, `claude-sonnet-5`
   and `glm-5-3` at 1,000,000 tokens, and `claude-haiku-4-5` at 200,000.

To switch it off, `anjir2 set refresh off`; `anjir2 set refresh on` switches it back on. Any other value turns the
refresh off with a warning. `anjir2 set refresh.gate <5-90>` changes the gate; any other value gives 20.

What you see:

- In the seat's pane, one wrap request: `anjir2: your context is at N% of the <window> <seat> window (<source>). Write
  your handoff now: ...`. `<window>` is the window the seat was measured against, such as `1M` or `200k`. `<source>`
  says where that window came from: the name of the setting, the project's `[models."<model>"]` entry,
  `the models table`, or `default` for a model with no known window (step 3), whose window shows as `1M`. The session
  pipes its handoff into `anjir2 handoff write --seat <seat>` and does nothing else.
- A handoff is checked for staleness once the pane has been idle for at least 30 seconds. If a message reached the
  session after its handoff was stored (any user prompt in its transcript, not a tool result), the handoff is stale.
  No `/clear` is typed then: anjir2 starts one new wrap request then, and types it at least 20 seconds later, as it
  does for any first request; the session writes a new handoff. The same holds in the stuck state. If the transcript
  cannot be read, nothing is typed and the watchdog reports one warning per seat and text.
- Then `/clear`. With a current handoff, `/clear` goes to the seat's session at the earliest 2 minutes after the handoff
  and after the last turn. The handoff itself is not cleared. The hook prints the unanswered reports of the manager, the user rules with their notices, the header,
  the user's language line and the GOAL line of an active goal, the decisions, the handoff, the open tickets and the
  skill line with the seat's duties into the session, and the session continues from the handoff.
- After the hook confirms the clear, the continue prompt: `anjir2: this session was cleared and your handoff was loaded;
  your skill is anjir2-<role>; say in one line, <language>, that you continued from it, then go on with the next step.`
  `<role>` is the seat that fills the manager or architect role in the `[roles]` table of `.anjir2/project.toml`, else
  the built-in `manager` or `architect`. For the architect, `<language>` is `in ` and the project's `[language] seats`
  value (English when the key is missing). For the manager, it is `in ` and the `[language] user` value, or `in the
  user's language named in your handoff` when that value is empty. The watchdog types it for each `/clear`, only when
  the pane waits for input (idle or done) and its input line is free, and after the send it saves the mark
  `refresh.<seat>.resumed`. Once the watchdog has saved that mark, it does not type the prompt again for that `/clear`.
  Until then it can send the prompt again on each eligible tick: when the watchdog stops between the send and the
  save, or when it fails to write the mark. The 30 minute cooldown does not hold the prompt back. The watchdog tries a
  failed send again on the next eligible tick. Without the hook's confirmation the watchdog types no continue prompt;
  the notice in the next item can still go out.
- If the hook has not confirmed the clear 60 seconds later: one notice in the other seat's pane (only when that pane
  waits for input, idle or done, and its input line is free) and one desktop notification.
- If no handoff is stored within 10 minutes after the wrap request: the same two notices, the seat is marked stuck, and
  nothing is cleared. A handoff stored later clears it; a context back below the gate makes it normal again.
- After a clear, no new wrap request is sent for 30 minutes.
- A draft in the input line: anjir2 types nothing into a pane whose input line holds text. It waits. After 10 minutes
  you get one desktop notification, `anjir2: <seat> input line is busy`. Send or clear your draft yourself; anjir2
  never clears it.

Limits: the idle clock and the once-only flags (warnings, notices) live in memory. A restarted watchdog starts counting
again and may repeat one of them. Some are kept in the ledger instead. The watchdog tries the notice to a seat whose
agent is not Claude Code at most once per pane, agent and session: it records the notice in the ledger before the
send, so it never tries a failed send again. The watchdog also keeps the continue prompt's mark
`refresh.<seat>.resumed` in the ledger, so a restart repeats the prompt only in the unsaved-mark cases described above.
In dry-run mode the watchdog still runs the refresh. For the actions of the rules table, the nudge after a seat API
error and the interrupt of odd output in a seat pane it writes a row marked `[dry-run]` and types nothing.

## Read-only API

`anjir2 serve [--port N]` serves the ledger of the repository as JSON on 127.0.0.1 (default port 8787; `--port 0` picks
a free one, and the startup line prints the real port). If the port is already in use, the command fails with exactly
one line, `anjir2: port N is in use (another anjir2 serve?); use --port M, or --port 0 for a free one`, where M is N+1
(N-1 when N is 65535); any other listen error keeps its text. Two projects that serve at the same time need different
ports: give the second one `--port 8788` or `--port 0`. It has three GET routes:

```
curl http://127.0.0.1:8787/v1/health
curl http://127.0.0.1:8787/v1/tasks
curl http://127.0.0.1:8787/v1/tasks/T-1
```

The first answers the API's health and version, the second the newest 200 tasks newest first, the third one task with all
its runs and its last 200 events. Ctrl-C or SIGTERM stops it cleanly. The contract, with every schema and every error
response, is `api/openapi.yaml`. The API is read-only, listens on loopback only and has no authentication. Anyone with a
local account that can reach the port can read every task it returns: the title, tier, status and branch, each run's
harness, model and pane, and the event lines. It refuses a request whose Host header is not a loopback name.
