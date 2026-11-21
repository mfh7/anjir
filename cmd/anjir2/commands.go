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
	"github.com/mfh7/anjir/v2/internal/flow"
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
	"clean":  cmdClean,
	"board":  cmdBoard,
	"note":   cmdNote,
	"gate":   cmdGate,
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
	if len(args) != 0 {
		return errors.New("usage: anjir2 init")
	}
	repo, err := repoRoot()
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
	ap := app.New(app.Opts{})
	p, err := ap.Init(repo, ask)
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

// initHarnesses prints which harnesses are installed and offers lanes from
// them for the unset seats. It starts no process of its own: look and run are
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
	return ap.OfferSeats(repo, found, in, out, terminal)
}

// runApp builds the App cmdRun runs on. A test replaces it, so the command can
// be driven in process without a herdr; production builds the real App.
var runApp = func(opts app.Opts) appRunner { return app.New(opts) }

// appRunner is the one operation a run needs from the App.
type appRunner interface {
	Run(ctx context.Context, repo string, req flow.Request) (string, error)
}

// cmdRun runs one task and prints its ID. The tier comes from --tier, else
// from --facts, else one-shot. A handled failure prints the ID too, then the
// error.
func cmdRun(ctx context.Context, args []string) error {
	const usageLine = `usage: anjir2 run "<task>" [--tier one-shot|reviewed|spec] [--facts a,b] [--scope a/,b.md] [--new a/,b.go] [--seat <name>] [--test-cmd "<cmd>"] [--require-tests TestA,TestB] [--harness h --model m --effort e] [--reviewer-harness h --reviewer-model m --reviewer-effort e] [--reviewer-over-cap] [--brief-fixed T-n] [--fix-hold] [--decision D-n] [--no-board] [--no-watchdog] [--no-notify]`
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	harness := fs.String("harness", "", "writer harness (default: the seat.<writer seat>.harness setting, else the roster)")
	model := fs.String("model", "", "writer model (default: the seat.<writer seat>.model setting, else the roster)")
	effort := fs.String("effort", "", "writer effort (default: the seat.<writer seat>.effort setting, else the roster)")
	tierFlag := fs.String("tier", "", "force the tier: one-shot, reviewed or spec (wins over --facts)")
	facts := fs.String("facts", "", "comma-separated tier facts: multi-session, several-modules, public-interface, data, security, review")
	scopeFlag := fs.String("scope", "", "comma-separated paths the task may change, relative to the repo root (a file, or a dir with or without a trailing slash; default: no limit)")
	newFlag := fs.String("new", "", "comma-separated paths the ticket creates, relative to the repo root; a scope entry that does not exist must be listed here")
	seatFlag := fs.String("seat", "", "writer seat: a seat that writes (default: the one seat whose paths cover every --scope entry, else the seat of the writer role in [roles])")
	testCmd := fs.String("test-cmd", "", "test command for this task instead of the project test_cmd (run in the task worktree)")
	requireTests := fs.String("require-tests", "", "comma-separated test names that must exist and pass (needs [required_tests] in .anjir2/project.toml)")
	rHarness := fs.String("reviewer-harness", "", "reviewer harness (reviewed tier; on a one-shot with --decision: the brief round only)")
	rModel := fs.String("reviewer-model", "", "reviewer model (reviewed tier; on a one-shot with --decision: the brief round only)")
	rEffort := fs.String("reviewer-effort", "", "reviewer effort (reviewed tier; on a one-shot with --decision: the brief round only)")
	overCap := fs.Bool("reviewer-over-cap", false, "keep the chosen reviewer lane even over its max_changed_lines cap (needs --decision)")
	briefFixed := fs.String("brief-fixed", "", "the stopped task (T-n) whose blocking brief gaps this brief answers; the brief review is skipped")
	fixHold := fs.Bool("fix-hold", false, "hold the review fix for an architect note, at most 10 minutes")
	decision := fs.String("decision", "", "decision (D-n) that names the harness, model and effort overrides; required when any of them is given")
	noBoard := fs.Bool("no-board", false, "do not open the board pane automatically")
	noWatchdog := fs.Bool("no-watchdog", false, "do not start the watchdog automatically")
	noNotify := fs.Bool("no-notify", false, "do not send result notification to the manager pane")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		return errors.New(usageLine)
	}
	task := strings.TrimSpace(pos[0])
	scope, err := flow.ParseScope(*scopeFlag)
	if err != nil {
		return err
	}
	newPaths, err := flow.ParseScope(*newFlag)
	if err != nil {
		return err
	}
	requiredTests, err := flow.ParseRequiredTests(*requireTests)
	if err != nil {
		return err
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	warnings, err := app.CheckScope(repo, task, scope, newPaths)
	if err != nil {
		return err
	}
	for _, w := range warnings {
		fmt.Fprintln(os.Stderr, w)
	}
	t, reason, err := app.ResolveTier(*tierFlag, *facts)
	if err != nil {
		return err
	}
	if *overCap && strings.TrimSpace(*decision) == "" {
		return errors.New("run: --reviewer-over-cap needs --decision D-n that names it")
	}
	overCapDecision := ""
	if *overCap {
		overCapDecision = *decision
	}
	req := flow.Request{
		Title:           firstLine(task),
		Prompt:          task,
		Harness:         *harness,
		Model:           *model,
		Effort:          *effort,
		Seat:            *seatFlag,
		Tier:            t,
		TierForced:      *tierFlag != "",
		TierReason:      reason,
		Reviewer:        flow.Lane{Harness: *rHarness, Model: *rModel, Effort: *rEffort},
		ReviewerOverCap: overCapDecision,
		BriefFixed:      *briefFixed,
		FixHold:         *fixHold,
		Scope:           scope,
		TestCmd:         *testCmd,
		RequiredTests:   requiredTests,
	}
	id, err := runApp(app.Opts{Decision: *decision, NoBoard: *noBoard, NoWatchdog: *noWatchdog, NoNotify: *noNotify}).Run(ctx, repo, req)
	if id != "" {
		fmt.Println(id)
	}
	return err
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
	const usageLine = "usage: anjir2 note T-n <file|-> [--from <seat>]  or  anjir2 note T-n --none [--from <seat>]  or  anjir2 note T-n --hold [--from <seat>]"
	if len(args) < 2 {
		return errors.New(usageLine)
	}
	taskID := strings.TrimSpace(args[0])
	if taskID == "" {
		return errors.New(usageLine)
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

// cmdSet stores a settings key.
func cmdSet(_ context.Context, args []string) error {
	if len(args) != 2 {
		return errors.New("usage: anjir2 set <key> <value>")
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	return app.New(app.Opts{}).Set(repo, args[0], args[1])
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
