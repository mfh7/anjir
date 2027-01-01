// Command anjir2 is the orchestrator that runs coding agents in herdr panes.
// It parses the command line and calls internal/app; it holds no logic.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"

	"github.com/mfh7/anjir/v2/internal/stopreq"
)

var version = "0.0.0-dev"

const usage = `Usage: anjir2 <command> [args]

Commands:
  init [--test-rules]        write .anjir2/project.toml and ignore the ledger and inbox
                             --test-rules: write ~/.anjir2/testcmd.toml, your own
                             test-command rules, once, and print an example
  run "<task>" [flags]       run one task (one-shot by default, reviewed, or a
                             multi-session spec build)
                             flags: --tier one-shot|reviewed|spec  --facts a,b
                             --harness h  --model m  --effort e
                             --reviewer-harness h  --reviewer-model m  --reviewer-effort e
                             --reviewer-over-cap  keep the reviewer lane even over its max_changed_lines
                             cap (needs --decision; the decision must name it)
                             --decision D-n  (required with any harness, model or effort
                             override above; the decision must name each value)
                             --quota-ok D-n  run although a lane is under its quota ask line, after
                             the user answered D-n
                             --size-ok D-n  let this ticket's diff go over the [size] ticket cap, after the
                             user or a delegate answered D-n (question: size: run "<task title>":)
                             --rounds-ok D-n  start another brief round after two blocked ones on the goal,
                             after the user or a delegate answered D-n (question: brief: run "<task title>": start another brief round? (a) yes, (b) no)
                             --scope a/,b.md  the paths the task may change, relative to the repo root
                             (a file, or a dir with or without a trailing slash; a change outside them
                             gets one fix round, then the task stops and nothing lands; default: no limit)
                             --seat <name>  the seat that writes: a seat with does = "write" (default: the one
                             seat whose paths cover every --scope entry; two such seats are refused; none: the seat of the writer role in [roles]);
                             the run's tier is at least the seat's minimum tier
                             --test-cmd "<cmd>"  test command for this task instead of the project's
                             test_cmd (run in the task worktree)
                             --brief-only  run only the brief round, with no writer: a round that does not
                             block closes the task; a blocking one stops it for a --brief-fixed T-n launch
                             --no-brief-round  skip the check of the task text when the change is at most
                             10 lines in one file on the one-shot tier; a bigger change stops the task
                             --hold  in squash mode, end ready with the branch and worktree kept;
                             anjir2 continue lands it as a squash commit
                             --merge <rev>  merge that commit (a branch, a tag or a full sha) into the task's
                             worktree on the one-shot tier: the main checkout must be clean, or mid-merge on
                             that commit (--merge MERGE_HEAD), which run carries into the worktree and then
                             aborts in the main checkout
                             --supersedes T-n  the stopped task this run replaces (anjir2 show prints
                             Supersedes: T-n); --brief-fixed T-n sets the same link
                             --detach  --no-board  --no-watchdog  --no-notify
                             --detach returns once the task is registered (at most 30 s);
                             the result comes as the done line;
                             (a run starts the board and the watchdog by itself;
                             anjir2 set watchdog off turns the watchdog off)
  seat open T-n --seat <name> --prompt-file <path>
                             open a reviewing seat by hand on a stopped or done task, or the
                             task's own writing seat on a stopped task, as a tracked run the
                             watchdog watches; anjir2 report T-n --role reviewer ends a review,
                             anjir2 report T-n ends a hand writer, anjir2 close T-n ends it and
                             closes its pane
  seat answer T-n --allow-once | --deny
                             answer the permission prompt of the task's one running claude
                             seat: --allow-once presses Yes once when the command passes the
                             repository's permission list, --deny presses No
  show T-n                   print a task's summary
  board [--repo DIR] [--once]  the task board: live (q quits), or one frame with --once
  ls                         list tasks
  queue retire --ids A-B --reason TEXT --decision D-n [--dry-run]
                             retire stale queued pane messages without sending them: each row keeps
                             its text and gains the reason and the decision, and is never delivered;
                             a real run is refused while a watchdog runs
  report T-n "<text>"        file a worker report (the worker agent runs this)
  note T-n <file|->|--none|--hold|--decision D-n[,D-m] [--from <seat>]
                             file a note for the task's review-fix round (at most 16 KiB;
                             --none says there is no note, --hold marks the ticket to hold its
                             fix); with run --fix-hold or note T-n --hold the fix waits up to 10m
                             for a note (it goes on as soon as one arrives), and the note reaches
                             the fix and the verification prompt; --decision gives a recorded
                             decision to the task's next review and verification
  set <key> <value>          store a setting (seat.<name>.harness|model|effort, e.g. seat.<writer seat>.harness,
                             seat.<writer seat>.model.<one-shot|reviewed|spec> sets the writer model for one tier,
                             or seat.<spec seat>.harness for the spec tier; the old keys worker.harness, worker.model,
                             worker.effort, reviewer.harness, reviewer.model and reviewer.effort still work)
                             a seat model key with no value picks the model from the list of the seat's harness
                             (on a terminal; otherwise it prints that list numbered); a seat harness key with
                             no value picks the harness from those anjir2 knows, the installed ones first
                             set roster with no value picks the order of the [[roster]] lanes in
                             .anjir2/project.toml on a terminal. A new lane comes from the same two lists
                             seat.<writer seat>.claude-home or seat.<reviewer seat>.claude-home <absolute path>
                             is the Claude profile folder that a claude pane of that seat runs with
                             CLAUDE_CONFIG_DIR (empty = the pane's own environment);
                             only a seat that writes or reviews has it; the other keys are watchdog,
                             board, architect.pane, manager.pane, claude.home, serves, tests.host (a
                             comma-separated list of SSH names of the test machines, first one first),
                             the six old keys above, refresh, refresh.gate, refresh.window,
                             refresh.manager.window, refresh.architect.window, refresh.manager.claude-home
                             and refresh.architect.claude-home;
                             any other key is refused (a project.toml key goes in that file)
  get <key>                  print a setting
  unset <key>                remove a stored setting, also one an older anjir2 stored that no code reads;
                             a key that is not set is an error, and a lock or a live claim of a running
                             anjir2 is refused
  close T-n [--cause brief|scope|design|writer|outside] "<reason>"
                             close a stopped or open task with a reason; --cause
                             records the cause of a stopped task
  close T-n --landed <sha> "<reason>"
                             mark an open, stopped or ready task done whose work you landed by hand; <sha>
                             must be on the base branch (local refs, no fetch)
  stop T-n [--outside] "<reason>"
                             stop a running task: SIGTERM to its client, which records it stopped; when a nonempty
                             process list does not list the client pid, anjir2 stop records the stop without a signal;
                             --outside: the stop is not the work's fault (cause outside), so
                             anjir2 continue can pick it up
  clean [T-n]                close the panes that finished tasks (done or stopped) left open because
                             keep_panes is on; with T-n, only that task's panes
  gc [--project DIR] [--closed]
                             list the anjir2 worktrees root with sizes, per project and, for this
                             repository, per task; --closed removes the worktrees and branches of the
                             done and closed tickets it can prove from that repository's ledger, after
                             reaping their orphans by verified pids: without asking for this repository,
                             and for a --project DIR repository only after a yes per prompt; a folder no
                             ledger row proves is listed and never removed
  resume T-n [--no-notify]   pick up a task whose client died while its writer's pane lived
  continue T-n [--dry-run] [--detach] [--reviewer-harness H] [--reviewer-model M] [--reviewer-effort E] [--decision D-n] [--quota-ok D-n] [--size-ok D-n] [--fix-ok D-n] [--findings <file>] [--to-branch <name>] [--onto-branch <name>]
                             run a stopped task on from its stage boundary after
                             an outside stop; --dry-run prints the plan; --detach returns once the task is claimed;
                             --quota-ok D-n continues although a lane is under its quota ask line, after the user answered D-n
                             --size-ok D-n continues a task stopped by its size, after the user or a delegate answered D-n (question: size: continue T-n:)
                             --fix-ok D-n gives a task stopped by a blocking verification one fix round, then one verification, after the user or a delegate answered D-n (question: fix: continue T-n:)
                             --to-branch <name> lands a ready task held with run --hold as its own
                             commits on a new branch <name> from the current base, and leaves the base branch untouched
                             --onto-branch <name> lands a ready task held with run --hold as its own
                             commits onto the existing branch <name>, by a fast-forward or one merge commit
                             onto its tip; the branch's history is never rewritten and the base stays untouched
  say --to manager|architect [--from NAME] TEXT...   send a message to the manager or the architect pane (accepted by herdr; not proof of reading; prints the target, not the pane id)
  serve [--port N]           serve the read-only API on 127.0.0.1 (default port 8787,
                             0 picks a free port; the contract is api/openapi.yaml)
  watchdog [--repo DIR] [--once] [--interval 30s] [--idle-exit 15m] [--dry-run]
                             watch the running agents and apply the rules table
                             (the stall bound is the project's stall_after_minutes;
                             it exits 0 after --idle-exit with nothing to watch)
  watchdog stop [--repo DIR] stop the repository's watchdog from its ledger lock (SIGINT to the lock's pid, never by name)
  install [harness...] [--dest DIR] [--dry-run] [--no-plugins] [--print-hooks]
                             write the /anjir2-manager skill into harness skill folders
                             (claude codex agents opencode pi omp; default: each one found)
                             and offer plugins (claude, pi: humanizer and antislop; codex: antislop)
                             through the harness installers; it asks first and never installs without a yes
  occupancy [--json]         per seat and model: what the ledger shows each model has done, and its advisory evidence ceiling
  dashboard [--compact | --full]   the quota of every account whose subscription is active, live: q or Ctrl-C quits, r reads now (at most once a minute), a read every 5 minutes
  quota [--machine | --seats]   per provider and credential source: the quota read from the provider; --machine prints anjir v1's capacity.sh lines and exits 3 when a line is not ok; --seats shows each seat's lanes and the lane a launch would take now
  decision add "<question>" "<answer>" --by user|architect|delegate [--why "..."]   record a project decision
  decision add "<question>" --open [--yes-option x] [--details "..."] [--why "..."] [--task T-n]   record a question with no answer yet; --yes-option names the letter that means yes; --details holds the long text with the options; --task names the stopped task that waits for it
  decision answer D-n "<answer>" --by user|architect|delegate [--quota-yes] [--option x | --no-option]   answer an open decision; --option records the letter of a lettered question's option chosen; --no-option keeps an answer that chooses none of them, never as a yes; --quota-yes marks the user's answer as a yes for --quota-ok, --fix-ok and --size-ok
  decision ls [--open] [--json]   list the recorded decisions, oldest first (open ones show OPEN)
  rule add|change|lock|retire|ls|record   the user's rules in ~/.anjir2/rules.toml and their history
                             (add --words "<text>" | --words-file <path>; lock --off unlocks; ls --json)
  gate [--again]             start a gate run of the base branch tip in the background and return
                             at once; --again reruns a gate that passed
  gate ls [--json]           list the recorded gate runs, newest last
  goal set "<target>" --decision D-n [--evidence "<command>" --accept "<op> <number> [unit]"]
                             store the repository's active goal through the ledger; one goal is active at a time
  goal show                  print the repository's active goal and the decision behind it
  goal check                 run the active goal's evidence command once and store the check;
                             the command runs in the main checkout for at most 10 minutes
  goal done --decision D-n   end the repository's active goal as done on the user's decision
  goal clear --decision D-n  end the repository's active goal as cleared on the user's decision
  push [--approval D-n]      push the base branch to the remote, fast-forward only; it needs no approval (D-40);
                             --approval records the user's decision D-n that names the head sha, used once
  push ls [--json]           list the recorded pushes, oldest first (read-only; no approval is shown as -)
  status [--seat manager|architect]
                             one seat's one-stop view (default: the seat of the current pane, else the manager): handoff, decisions, open tickets, seats,
                             occupancy, open questions
  wait T-n "<what I do when it ends>"   record that the manager waits for an open ticket (the watchdog then does not read the manager as idle)
  wait --until HH:MM "<reason>"   record that the manager waits on purpose until that time: the watchdog holds its manager nudges until then; after it, the watchdog types the reason into the manager pane once, when that pane next waits for input
  wait --hold T-n|D-n "<step>" | wait --hold --until HH:MM "<step>"   the same record (D-n writes no mark), then this command keeps running (read-only ledger every 5 s) until the ticket ends, the time comes, or the open decision is answered, and prints one line; start it in the background when Claude Code has an active /goal
  handoff write --seat manager|architect   store this session's handoff (text on stdin, at most 16 KiB)
  handoff show --seat manager|architect   print the stored handoff
  brief check [--review] <file>   check a brief before its launch: its five contract sections, prose, its one anjir2 run line, scope, required tests, pins, diff form; exit 1 on a finding
                             --review: when nothing failed, also run the launch line with --brief-only (one brief-reviewer model run) and report its verdict
  brief write --from <file> --out <file> [--detach]   write a new brief on the brief-writer seat's lane, from a design note or facts file
                             --fix <D-n|file> --brief <file> --out <file> [--detach]: one fix round of a brief; --out may equal --brief to rewrite it in place
                             --detach: run the call in the background and return once its task is registered
  event manager-turn|session-start|pre-tool-use|user-prompt   Claude Code hook (stdin JSON); not for hand use
  version                    print the version (also --version)
`

// usageText returns the help text for goos. On Windows the help names a stop
// request where macOS and Linux name a signal.
func usageText(goos string) string {
	if goos != "windows" {
		return usage
	}
	return strings.NewReplacer("SIGTERM", "stop request", "SIGINT", "stop request").Replace(usage)
}

func main() {
	info, ok := debug.ReadBuildInfo()
	version = resolveVersion(version, info, ok)
	args, restored := restoreHiddenArgs(os.Args[1:])
	if !restored {
		hideArgs(args)
	}
	os.Exit(execute(args))
}

// execute runs one command line and returns the process exit code. Errors go
// to stderr with exit code 1.
func execute(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usageText(runtime.GOOS))
		return 1
	}
	name, rest := args[0], args[1:]
	switch name {
	case "version", "--version":
		fmt.Println(strings.TrimPrefix(version, "v"))
		return 0
	case "help", "-h", "--help":
		fmt.Print(usageText(runtime.GOOS))
		return 0
	}
	cmd, ok := commands[name]
	if !ok {
		fmt.Fprintf(os.Stderr, "anjir2: unknown command %q\n\n%s", name, usageText(runtime.GOOS))
		return 1
	}
	// A per-call hook outside a herdr pane returns before the layout check:
	// it is no seat, prints nothing and lists no worktree (hookOutsidePane).
	if hookOutsidePane(name, rest) {
		return 0
	}
	// Every command refuses a repository that still keeps its state in the
	// old folder; this is the one place, so no command can forget it.
	if err := checkLayout(); err != nil {
		fmt.Fprintf(os.Stderr, "anjir2: %v\n", err)
		return 1
	}
	ctx, stop := commandContext(os.Stderr)
	defer stop()
	if err := cmd(ctx, rest); err != nil {
		var ec exitCodeError
		if errors.As(err, &ec) {
			return ec.code
		}
		fmt.Fprintf(os.Stderr, "anjir2: %v\n", err)
		return 1
	}
	return 0
}

// commandContext returns the context a command runs under. SIGINT, SIGTERM,
// SIGHUP and a stop request from another anjir2 cancel it, so a task that is
// running is stopped and recorded as stopped instead of being left "working"
// in the ledger by a process that just vanished. The signal or stop request is
// named on w, because a parallel run that is killed otherwise leaves no trace
// of who killed it.
func commandContext(w io.Writer) (context.Context, context.CancelFunc) {
	return commandContextWith(w, stopreq.Listen)
}

// commandContextWith is commandContext with an injectable stop request
// listener, so tests on every system can pass a fake one.
func commandContextWith(w io.Writer, listen func() (requested <-chan struct{}, close func(), err error)) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	requested, closeStop, err := listen()
	if err != nil {
		fmt.Fprintf(w, "anjir2: cannot be stopped from outside: %v\n", err)
		requested = nil
		closeStop = func() {}
	}
	if closeStop == nil {
		closeStop = func() {}
	}
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		select {
		case sig := <-sigs:
			fmt.Fprintf(w, "anjir2: received %v, stopping\n", sig)
			cancel()
		case <-requested:
			fmt.Fprintf(w, "anjir2: received stop request, stopping\n")
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, func() {
		signal.Stop(sigs)
		closeStop()
		cancel()
	}
}
