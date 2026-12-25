package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"text/tabwriter"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/term"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/proc"
)

// commands maps each subcommand name to its handler. A handler gets the
// arguments after the name and returns an error for the caller to print.
var commands = map[string]func(context.Context, []string) error{
	"init":   cmdInit,
	"run":    cmdRun,
	"show":   cmdShow,
	"ls":     cmdLs,
	"report": cmdReport,
	"set":    cmdSet,
	"get":    cmdGet,
	"unset":  cmdUnset,
	"clean":  cmdClean,
	"gc":     cmdGc,
	"queue":  cmdQueue,
	"board":  cmdBoard,
	"note":   cmdNote,
	"gate":   cmdGate,
	"goal":   cmdGoal,
}

// Seams of init: the PATH lookup, the version command and the terminal check.
// Tests replace them, so init starts no process.
var (
	initLookPath = exec.LookPath
	initRun      = proc.ExecRunner
	initTerminal = func() bool {
		fi, err := os.Stdin.Stat()
		return err == nil && fi.Mode()&os.ModeCharDevice != 0
	}
)

// cmdInit prepares the current repository for anjir2.
func cmdInit(ctx context.Context, args []string) error {
	switch {
	case len(args) == 1 && args[0] == "--test-rules":
		return initTestRules(os.Stdout)
	case len(args) != 0:
		return errors.New(usageInit)
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	detected, ruled, err := initDetect(repo)
	if err != nil {
		return err
	}
	in := bufio.NewReader(os.Stdin)
	ask := func(prompt string) (string, error) {
		fmt.Fprint(os.Stderr, prompt+" ")
		line, err := in.ReadString('\n')
		if err != nil && !(errors.Is(err, io.EOF) && line != "") {
			return "", err
		}
		return strings.TrimSpace(line), nil
	}
	if err := initEditTestCmd(repo, in, os.Stderr, initTerminal()); err != nil {
		return err
	}
	testCmd, err := initPickTestCmd(repo, detected, in, os.Stderr, initTerminal())
	if err != nil {
		return err
	}
	if testCmd == "" && !initHasConfig(repo) {
		// A new file and no line drawn: a matched rule still wins over the
		// built-in detection, and InitWith asks when it holds a placeholder.
		testCmd = ruled
	}
	ap := app.New(app.Opts{})
	p, err := ap.InitWith(repo, testCmd, ask)
	if err != nil {
		return err
	}
	fmt.Printf("test_cmd: %s\n", p.TestCmd)
	rep := app.ReportInit(repo)
	for _, u := range rep.Unset {
		fmt.Printf("unset: %s   anjir2 set %s %s\n", u.Key, u.Key, u.Value)
	}
	fmt.Printf("optional: %s   anjir2 set %s <absolute path of the Claude profile the claude writers use>\n", rep.WriterClaudeHomeKey, rep.WriterClaudeHomeKey)
	switch {
	case rep.ConfigExcluded:
		fmt.Println("note: .anjir2/project.toml is untracked and excluded by init; anjir2 reads it from this checkout; to share it with the repository, git add -f .anjir2/project.toml")
	case rep.ConfigIgnored:
		fmt.Println("warning: .anjir2/project.toml is ignored by git: a fresh worktree will not have it; track it (git add -f .anjir2/project.toml) or the test_cmd and the other keys are lost in the worktrees")
	}
	fmt.Println("note: test_cmd runs in a fresh worktree of the base branch: it must work from a clean checkout (install dependencies in the command itself if needed)")
	return initHarnesses(ctx, ap, repo, in, os.Stdout, initLookPath, initRun, initTerminal())
}

// initHarnesses prints which harnesses are installed and offers lanes for the
// unset seats: on a terminal through the harness and model pick lists
// (initPickSeats), else, or when raw input cannot start, as the yes/no
// question (OfferSeats). It starts no process of its own: look and run are
// the seams.
func initHarnesses(ctx context.Context, ap *app.App, repo string, in *bufio.Reader, out io.Writer,
	look func(string) (string, error),
	run func(context.Context, string, ...string) (string, error), terminal bool) error {
	found, err := ap.DetectInstalled(ctx, look, run)
	if err != nil {
		return err
	}
	if len(found) == 0 {
		fmt.Fprintln(out, "no harness found on PATH: install one of claude, codex, opencode, pi, omp; init is done, the project config is written")
		return nil
	}
	names := make([]string, 0, len(found))
	for _, h := range found {
		names = append(names, h.Name+" "+h.Version)
	}
	fmt.Fprintf(out, "harnesses found: %s\n", strings.Join(names, ", "))
	if terminal && setTerminal() {
		if picked, err := initPickSeats(ctx, ap, repo, found, out); picked || err != nil {
			return err
		}
	}
	if err := ap.OfferSeats(repo, found, in, out, terminal); err != nil {
		return err
	}
	initLaneLines(repo, out)
	return nil
}

// resultOut is where a foreground run, continue or resume prints its result
// line for a pane with no agent: stdout when it is a terminal, else nil (a
// detached child writes to its log, a pipe has no reader in the pane).
var resultOut = func() io.Writer {
	if term.IsTerminal(os.Stdout) {
		return os.Stdout
	}
	return nil
}

// runApp builds the App cmdRun runs on. A test replaces it, so the command can
// be driven in process without a herdr; production builds the real App.
var runApp = func(opts app.Opts) appRunner { return app.New(opts) }

// appRunner is the one operation a run needs from the App.
type appRunner interface {
	Run(ctx context.Context, repo string, req flow.Request) (string, error)
}

// runDetach builds the App a detached run uses. A test replaces it, so the
// command runs in process without starting a process.
var runDetach = func(opts app.Opts) detachRunner { return app.New(opts) }

// detachRunner is the one operation a detached run needs from the App.
type detachRunner interface {
	DetachRun(ctx context.Context, repo string, argv []string, stdout, stderr io.Writer) error
}

// runFlags holds the run command's flag values; newRunFlagSet wires them.
type runFlags struct {
	harness, model, effort *string
	tier, facts            *string
	scope, newPaths        *string
	seat                   *string
	testCmd, requireTests  *string
	rHarness, rModel       *string
	rEffort                *string
	overCap                *bool
	briefFixed             *string
	supersedes             *string
	briefOnly              *bool
	noBriefRound           *bool
	hold                   *bool
	merge                  *string
	fixHold                *bool
	decision               *string
	quotaOK                *string
	sizeOK                 *string
	roundsOK               *string
	noBoard, noWatchdog    *bool
	noNotify, detach       *bool
}

// newRunFlagSet defines the run command's flags once, so a test parses a child
// command line exactly as cmdRun parses the parent's.
func newRunFlagSet() (*flag.FlagSet, *runFlags) {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	f := &runFlags{}
	f.harness = fs.String("harness", "", "writer harness (default: the seat.<writer seat>.harness setting, else the roster)")
	f.model = fs.String("model", "", "writer model (default: the seat.<writer seat>.model setting, else the roster)")
	f.effort = fs.String("effort", "", "writer effort (default: the seat.<writer seat>.effort setting, else the roster)")
	f.tier = fs.String("tier", "", "force the tier: one-shot, reviewed or spec (wins over --facts)")
	f.facts = fs.String("facts", "", "comma-separated tier facts: multi-session, several-modules, public-interface, data, security, review")
	f.scope = fs.String("scope", "", "comma-separated paths the task may change, relative to the repo root (a file, or a dir with or without a trailing slash; default: no limit)")
	f.newPaths = fs.String("new", "", "comma-separated paths the ticket creates, relative to the repo root; a scope entry that does not exist must be listed here")
	f.seat = fs.String("seat", "", "writer seat: a seat that writes (default: the one seat whose paths cover every --scope entry, else the seat of the writer role in [roles])")
	f.testCmd = fs.String("test-cmd", "", "test command for this task instead of the project test_cmd (run in the task worktree)")
	f.requireTests = fs.String("require-tests", "", "comma-separated test names that must exist and pass (needs [required_tests] in .anjir2/project.toml)")
	f.rHarness = fs.String("reviewer-harness", "", "reviewer harness (reviewed tier; on a one-shot with --decision: the brief round only)")
	f.rModel = fs.String("reviewer-model", "", "reviewer model (reviewed tier; on a one-shot with --decision: the brief round only)")
	f.rEffort = fs.String("reviewer-effort", "", "reviewer effort (reviewed tier; on a one-shot with --decision: the brief round only)")
	f.overCap = fs.Bool("reviewer-over-cap", false, "keep the chosen reviewer lane even over its max_changed_lines cap (needs --decision)")
	f.briefFixed = fs.String("brief-fixed", "", "the stopped task (T-n) whose blocking brief gaps this brief answers; the brief review is skipped")
	f.supersedes = fs.String("supersedes", "", "the stopped task (T-n) this run replaces; --brief-fixed T-n sets the same link")
	f.briefOnly = fs.Bool("brief-only", false, "run only the brief round: no writer starts; a round that does not block closes the task, a blocking one stops it for a --brief-fixed launch")
	f.noBriefRound = fs.Bool("no-brief-round", false, "skip the check of the task text for a change of at most 10 lines in one file on the one-shot tier; a bigger change stops the task")
	f.hold = fs.Bool("hold", false, "in squash mode, end ready with the branch and worktree kept; anjir2 continue lands it as a squash commit")
	f.merge = fs.String("merge", "", "merge that commit (a branch, a tag or a full sha) into the task's worktree on the one-shot tier; the main checkout must be clean, or mid-merge on that commit (--merge MERGE_HEAD), which run carries into the worktree and then aborts in the main checkout")
	f.fixHold = fs.Bool("fix-hold", false, "hold the review fix for an architect note, at most 10 minutes")
	f.decision = fs.String("decision", "", "decision (D-n) that names the harness, model and effort overrides; required when any of them is given")
	f.quotaOK = fs.String("quota-ok", "", "the user's answer (D-n) to the quota question of this run: it runs although a lane is under its quota ask line")
	f.sizeOK = fs.String("size-ok", "", "the user's or a delegate's answer (D-n) that lets this ticket go over the [size] ticket cap; its question starts size: run \"<task title>\":")
	f.roundsOK = fs.String("rounds-ok", "", "the user's or a delegate's answer (D-n) that lets this run start another brief round after two blocked ones on the goal; its question starts brief: run \"<task title>\":")
	f.noBoard = fs.Bool("no-board", false, "do not open the board pane automatically")
	f.noWatchdog = fs.Bool("no-watchdog", false, "do not start the watchdog automatically")
	f.noNotify = fs.Bool("no-notify", false, "do not send result notification to the manager pane")
	f.detach = fs.Bool("detach", false, "start the run detached: print the task id once it is registered and return; the result comes as the done line")
	return fs, f
}

// childArgv is the command line of the detached child: the command name, every
// flag the parse set except detach, and a -- before each positional, so a
// positional that reads as a flag stays one. Every run flag is a string or a
// bool, so its value round-trips.
func childArgv(name string, fs *flag.FlagSet, pos []string) []string {
	argv := []string{name}
	fs.Visit(func(fl *flag.Flag) {
		if fl.Name == "detach" {
			return
		}
		argv = append(argv, "--"+fl.Name+"="+fl.Value.String())
	})
	for _, p := range pos {
		argv = append(argv, "--", p)
	}
	return argv
}

// runUsageLine is the run command's usage text.
const runUsageLine = `usage: anjir2 run "<task>" [--tier one-shot|reviewed|spec] [--facts a,b] [--scope a/,b.md] [--new a/,b.go] [--seat <name>] [--test-cmd "<cmd>"] [--require-tests TestA,TestB] [--harness h --model m --effort e] [--reviewer-harness h --reviewer-model m --reviewer-effort e] [--reviewer-over-cap] [--brief-fixed T-n] [--supersedes T-n] [--brief-only] [--no-brief-round] [--hold] [--merge <rev>] [--fix-hold] [--decision D-n] [--quota-ok D-n] [--size-ok D-n] [--rounds-ok D-n] [--detach] [--no-board] [--no-watchdog] [--no-notify]`

// overCapNeedsDecision is run's refusal of --reviewer-over-cap without a
// decision; a brief check reports the same text.
const overCapNeedsDecision = "run: --reviewer-over-cap needs --decision D-n that names it"

// briefOnlyWithFixed is run's refusal of --brief-only with --brief-fixed: the
// answered brief skips the one round --brief-only runs. A brief check reports
// the same text.
const briefOnlyWithFixed = "run: --brief-only and --brief-fixed do not go together: --brief-fixed skips the brief round"

// supersedesWithFixed is run's refusal of --supersedes and --brief-fixed that
// name different tasks: a run replaces one stopped task. A brief check reports
// the same text.
const supersedesWithFixed = "run: --supersedes and --brief-fixed name different tasks: a run replaces one stopped task"

// holdWithMerge refuses --hold with --merge; a brief check reports the same text.
const holdWithMerge = "run: --hold and --merge do not go together: a merge ticket lands with its own merge proof, not as an ordinary held squash task"

// holdWithBriefOnly refuses --hold with --brief-only; a brief check reports the same text.
const holdWithBriefOnly = "run: --hold and --brief-only do not go together: a brief-only run has no work to hold"

// holdRefusal reports run's repo-free refusal of --hold and nil when it is off.
func holdRefusal(fs *flag.FlagSet, f *runFlags) error {
	if !*f.hold {
		return nil
	}
	merge := false
	fs.Visit(func(fl *flag.Flag) {
		if fl.Name == "merge" {
			merge = true
		}
	})
	if merge {
		return errors.New(holdWithMerge)
	}
	if *f.briefOnly {
		return errors.New(holdWithBriefOnly)
	}
	return nil
}

// supersedesOther reports whether --supersedes and --brief-fixed are both given
// and name different tasks.
func supersedesOther(f *runFlags) bool {
	s, b := strings.TrimSpace(*f.supersedes), strings.TrimSpace(*f.briefFixed)
	return s != "" && b != "" && s != b
}

// mergeNoRev is run's refusal of --merge with no revision. A brief check
// reports the same text.
const mergeNoRev = "run: --merge needs a revision: name a branch, a tag or a full sha"

// mergeOptionRev is run's refusal of a merge revision that begins with "-":
// git reads it as an option. A brief check reports the same text.
const mergeOptionRev = "run: --merge %q begins with \"-\", which git reads as an option, not a revision"

// mergeTierRefusal is run's refusal of --merge above the one-shot tier. A
// brief check reports the same text.
const mergeTierRefusal = "run: --merge runs on the one-shot tier only, not %q"

// mergeWithBriefOnly is run's refusal of --merge with --brief-only: a
// brief-only task has no writer to resolve the merge. A brief check reports
// the same text.
const mergeWithBriefOnly = "run: --merge and --brief-only do not go together: the merge has no writer to resolve"

// mergeNoCommit is run's refusal of a revision that names no commit.
func mergeNoCommit(rev string) error {
	return fmt.Errorf("run: --merge %q names no commit", rev)
}

// mergeRefusal reports run's repo-free refusal of a supplied --merge: a
// missing or option-shaped revision, a tier above one-shot, and --brief-only.
// It returns nil when the flag is absent, so a brief check adds no finding for
// a line without it.
func mergeRefusal(fs *flag.FlagSet, f *runFlags) error {
	given := false
	fs.Visit(func(fl *flag.Flag) {
		if fl.Name == "merge" {
			given = true
		}
	})
	if !given {
		return nil
	}
	rev := strings.TrimSpace(*f.merge)
	switch {
	case rev == "":
		return errors.New(mergeNoRev)
	case strings.HasPrefix(rev, "-"):
		return fmt.Errorf(mergeOptionRev, rev)
	}
	if *f.briefOnly {
		return errors.New(mergeWithBriefOnly)
	}
	tier, _, err := app.ResolveTier(*f.tier, *f.facts)
	if err != nil {
		return nil
	}
	if tier != flow.TierOneShot {
		return fmt.Errorf(mergeTierRefusal, tier)
	}
	return nil
}

// resolveMergeRev resolves a supplied --merge revision to the full sha of the
// commit it names, with the only two git reads a launch makes: the revision,
// then the sha it gave. A blob or tree reached through HEAD:<path> passes the
// first read and fails the second, because a full object id cannot be read as
// a path. A second answer that differs from the first is refused too. It
// never fetches; git itself may in a partial clone.
func resolveMergeRev(repo, rev string) (string, error) {
	sha, ok, err := gitx.CommitSHA(repo, rev)
	if err != nil {
		return "", fmt.Errorf("run: --merge %q: %w", rev, err)
	}
	if !ok {
		return "", mergeNoCommit(rev)
	}
	again, ok, err := gitx.CommitSHA(repo, sha)
	if err != nil {
		return "", fmt.Errorf("run: --merge %q: %w", rev, err)
	}
	if !ok || again != sha {
		return "", mergeNoCommit(rev)
	}
	return sha, nil
}

// runArgs is a parsed run command line: the flag set and its values, the
// positional words, the task, and the three lists the flags name.
type runArgs struct {
	fs            *flag.FlagSet
	f             *runFlags
	pos           []string
	task          string
	scope         []string
	newPaths      []string
	requiredTests []string
}

// parseRunArgs parses a run command line and returns at the first error, in
// the order cmdRun always used. Once the flags are parsed, fs and f are set
// even when a later step fails, so a caller can still read what the line said;
// a flag that does not parse leaves both unset, because nothing is known of the
// line then.
func parseRunArgs(args []string, out io.Writer) (runArgs, error) {
	fs, f := newRunFlagSet()
	fs.SetOutput(out)
	pos, err := parseArgs(fs, args)
	if err != nil {
		return runArgs{}, err
	}
	r := runArgs{fs: fs, f: f, pos: pos}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		return r, errors.New(runUsageLine)
	}
	r.task = strings.TrimSpace(pos[0])
	if r.scope, err = flow.ParseScope(*f.scope); err != nil {
		return r, err
	}
	if r.newPaths, err = flow.ParseScope(*f.newPaths); err != nil {
		return r, err
	}
	if r.requiredTests, err = flow.ParseRequiredTests(*f.requireTests); err != nil {
		return r, err
	}
	return r, nil
}

// cmdRun runs one task and prints its ID. The tier comes from --tier, else
// from --facts, else one-shot. A handled failure prints the ID too, then the
// error. With --detach it starts the same command detached and returns as soon
// as the child has registered its task.
func cmdRun(ctx context.Context, args []string) error {
	id, err := startRun(ctx, args)
	if id != "" {
		fmt.Println(id)
	}
	return err
}

// startRun is cmdRun without the ID line: it returns the task ID, also on a
// handled failure, and "" for a detached start, which prints its own.
func startRun(ctx context.Context, args []string) (string, error) {
	r, err := parseRunArgs(args, os.Stderr)
	if err != nil {
		return "", err
	}
	f := r.f
	if err := mergeRefusal(r.fs, f); err != nil {
		return "", err
	}
	if err := noBriefRoundRefusal(r); err != nil {
		return "", err
	}
	repo, err := repoRoot()
	if err != nil {
		return "", err
	}
	mergeSHA := ""
	if *f.merge != "" {
		if mergeSHA, err = resolveMergeRev(repo, strings.TrimSpace(*f.merge)); err != nil {
			return "", err
		}
	}
	warnings, err := app.CheckScope(repo, r.task, r.scope, r.newPaths)
	if err != nil {
		return "", err
	}
	for _, w := range warnings {
		fmt.Fprintln(os.Stderr, w)
	}
	t, reason, err := app.ResolveTier(*f.tier, *f.facts)
	if err != nil {
		return "", err
	}
	if *f.overCap && strings.TrimSpace(*f.decision) == "" {
		return "", errors.New(overCapNeedsDecision)
	}
	if *f.briefOnly && strings.TrimSpace(*f.briefFixed) != "" {
		return "", errors.New(briefOnlyWithFixed)
	}
	if supersedesOther(f) {
		return "", errors.New(supersedesWithFixed)
	}
	if err := holdRefusal(r.fs, f); err != nil {
		return "", err
	}
	overCapDecision := ""
	if *f.overCap {
		overCapDecision = *f.decision
	}
	req := flow.Request{
		Title:           firstLine(r.task),
		Prompt:          r.task,
		MergeSHA:        mergeSHA,
		Harness:         *f.harness,
		Model:           *f.model,
		Effort:          *f.effort,
		Seat:            *f.seat,
		Tier:            t,
		TierForced:      *f.tier != "",
		TierReason:      reason,
		Reviewer:        flow.Lane{Harness: *f.rHarness, Model: *f.rModel, Effort: *f.rEffort},
		ReviewerOverCap: overCapDecision,
		BriefFixed:      *f.briefFixed,
		Supersedes:      strings.TrimSpace(*f.supersedes),
		BriefOnly:       *f.briefOnly,
		NoBriefRound:    *f.noBriefRound,
		Hold:            *f.hold,
		FixHold:         *f.fixHold,
		Scope:           r.scope,
		TestCmd:         *f.testCmd,
		RequiredTests:   r.requiredTests,
	}
	opts := app.Opts{Decision: *f.decision, QuotaOK: *f.quotaOK, SizeOK: *f.sizeOK, RoundsOK: *f.roundsOK, NoBoard: *f.noBoard, NoWatchdog: *f.noWatchdog, NoNotify: *f.noNotify, BuiltinQuota: builtinQuota(), ResultOut: resultOut()}
	if *f.detach {
		if mergeSHA != "" {
			if err := r.fs.Set("merge", mergeSHA); err != nil {
				return "", err
			}
		}
		err := runDetach(opts).DetachRun(ctx, repo, childArgv("run", r.fs, r.pos), os.Stdout, os.Stderr)
		var exit *app.ChildExitError
		if errors.As(err, &exit) {
			return "", exitCodeError{code: exit.Code}
		}
		return "", err
	}
	return runApp(opts).Run(ctx, repo, req)
}

// cmdShow prints a task's summary.
func cmdShow(_ context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: anjir2 show T-n")
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	return app.New(app.Opts{}).Show(repo, args[0], os.Stdout)
}

// cmdLs lists the repository's tasks.
func cmdLs(_ context.Context, args []string) error {
	if len(args) != 0 {
		return errors.New("usage: anjir2 ls")
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	tasks, err := app.New(app.Opts{}).List(repo)
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tSTATUS\tTIER\tTITLE")
	for _, t := range tasks {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", t.ID, t.Status, t.Tier, t.Title)
	}
	return w.Flush()
}

// cmdNote files a note for a task's fix round, or records that there is none.
func cmdNote(_ context.Context, args []string) error {
	const usageLine = "usage: anjir2 note T-n <file|-> [--from <seat>]  or  anjir2 note T-n --none [--from <seat>]  or  anjir2 note T-n --hold [--from <seat>]  or  anjir2 note T-n --decision D-n[,D-m] [--from <seat>]"
	if len(args) < 2 {
		return errors.New(usageLine)
	}
	taskID := strings.TrimSpace(args[0])
	if taskID == "" {
		return errors.New(usageLine)
	}
	if args[1] == "--decision" {
		return cmdNoteDecisions(taskID, args[2:], usageLine)
	}
	source := args[1]
	from := ""
	for i := 2; i < len(args); i++ {
		if args[i] != "--from" || i+1 >= len(args) {
			return errors.New(usageLine)
		}
		from = args[i+1]
		i++
	}
	none := source == "--none"
	hold := source == "--hold"
	var text []byte
	if !none && !hold {
		var err error
		if text, err = readNote(source); err != nil {
			return err
		}
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	path, err := app.New(app.Opts{}).Note(repo, taskID, from, text, none, hold)
	if err != nil {
		return err
	}
	if hold {
		fmt.Println("hold: recorded; it applies only if the review fix has not started")
		return nil
	}
	if none {
		fmt.Println("note: none")
		return nil
	}
	fmt.Printf("note: %s\n", path)
	return nil
}

// readNote reads a note from a file or, for "-", from stdin, one byte past the
// cap so an oversized note is refused instead of cut.
func readNote(source string) ([]byte, error) {
	if source == "-" {
		data, err := io.ReadAll(io.LimitReader(os.Stdin, app.NoteMaxBytes+1))
		if err != nil {
			return nil, fmt.Errorf("read the note from stdin: %w", err)
		}
		return data, nil
	}
	f, err := os.Open(source)
	if err != nil {
		return nil, fmt.Errorf("read the note: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, app.NoteMaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read the note: %w", err)
	}
	return data, nil
}

// cmdReport files a report for a task.
func cmdReport(_ context.Context, args []string) error {
	const usageLine = `usage: anjir2 report T-n "<text>"  or  anjir2 report T-n - (the text on stdin)  or  anjir2 report T-n --role reviewer "<text>"`
	// Fixed positional grammar: no flag scanning.
	// args[0] = task ID
	// If len(args) == 4 and args[1] == "--role": role = args[2], text = args[3]
	// Otherwise len(args) must be 2: text = args[1] (literal, even if it starts with '-')
	// Any other count is a usage error.
	if len(args) == 0 {
		return errors.New(usageLine)
	}
	taskID := args[0]
	if strings.TrimSpace(taskID) == "" {
		return errors.New(usageLine)
	}

	var role, text string
	if len(args) == 4 && args[1] == "--role" {
		role = args[2]
		if role != "reviewer" {
			return fmt.Errorf("unknown role %q; valid roles: reviewer (or omit for worker)", role)
		}
		text = args[3]
	} else if len(args) == 2 {
		text = args[1]
	} else {
		return errors.New(usageLine)
	}

	if text == "-" {
		b, err := io.ReadAll(io.LimitReader(os.Stdin, maxReportStdin))
		if err != nil {
			return fmt.Errorf("read the report from stdin: %w", err)
		}
		text = string(b)
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	return app.New(app.Opts{}).ReportWithRole(repo, taskID, role, text)
}

// maxReportStdin bounds a report read from stdin; the report package keeps only
// the first 2000 characters anyway.
const maxReportStdin = 64 << 10

// setRun starts a harness's model list command for the model check of set.
// Tests replace it, so set starts no process.
var setRun = app.RunModelList

const setUsage = "usage: anjir2 set <key> <value>"

// cmdSet stores a settings key. A seat model key then gets the model check:
// one warning on stderr when the seat's harness does not list the name. A seat
// model key with no value picks the value from a list (setPick), and so does a
// seat harness key (setPickHarness); roster with no value picks the roster
// order (setPickRoster).
func cmdSet(ctx context.Context, args []string) error {
	if len(args) == 1 {
		if _, ok := app.ModelKeySeat(args[0]); ok {
			return setPick(ctx, args[0])
		}
		if _, ok := app.HarnessKeySeat(args[0]); ok {
			return setPickHarness(ctx, args[0])
		}
		if args[0] == "roster" {
			return setPickRoster(ctx)
		}
	}
	if len(args) != 2 {
		return errors.New(setUsage)
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	return storeSetting(ctx, app.New(app.Opts{}), repo, args[0], args[1])
}

// storeSetting stores key and prints the model check's warning, if any.
func storeSetting(ctx context.Context, ap *app.App, repo, key, value string) error {
	if err := ap.Set(repo, key, value); err != nil {
		return err
	}
	if w := ap.ModelWarning(ctx, repo, key, value, setRun); w != "" {
		fmt.Fprintf(os.Stderr, "anjir2: %s\n", w)
	}
	return nil
}

// cmdGet prints a settings key's value; an unset key is an error.
func cmdGet(_ context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: anjir2 get <key>")
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	v, ok, err := app.New(app.Opts{}).Get(repo, args[0])
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("setting %q is not set", args[0])
	}
	fmt.Println(v)
	return nil
}

// cmdUnset removes a stored setting; a key that is not set is an error.
func cmdUnset(_ context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: anjir2 unset <key>")
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	return app.New(app.Opts{}).Unset(repo, args[0])
}

// cmdClean closes the panes of finished tasks (done or stopped) that are
// still open: the panes keep_panes left behind. An optional task ID limits
// it to one task.
func cmdClean(ctx context.Context, args []string) error {
	if len(args) > 1 {
		return errors.New("usage: anjir2 clean [T-n]")
	}
	taskID := ""
	if len(args) == 1 {
		taskID = args[0]
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	n, err := app.New(app.Opts{}).Clean(ctx, repo, taskID)
	if err != nil {
		return err
	}
	fmt.Printf("anjir2: closed %d panes\n", n)
	return nil
}

// parseArgs parses flags that may appear before, between or after the
// positional arguments, and returns the positional arguments in order. The
// flag package alone stops at the first positional argument.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

// firstLine is the first non-empty line of s, trimmed. A task's title is its
// first line; the full text stays the worker's prompt.
func firstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return s
}
