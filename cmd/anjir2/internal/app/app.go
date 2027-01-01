package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/inputline"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// Paths inside a repository that anjir2 owns, relative to the repository
// root. The ledger and inbox are gitignored (see ignoreAnjirFiles); the
// project config is committed by the user.
var (
	ledgerPath = filepath.Join(config.StateDir, "ledger.db")
	inboxPath  = filepath.Join(config.StateDir, "inbox")
)

// defaultOverrides is the user's harness override file, under the user's
// home directory when Opts.HarnessOverrides is empty.
const defaultOverrides = ".config/anjir2/harnesses.toml"

// gitignoreLines are the anjir2 paths that must never be committed. They go
// to the repository's shared exclude file, never to .gitignore. The ledger
// line needs the sidecar pattern too: the SQLite WAL write-ahead files
// (ledger.db-wal, ledger.db-shm) exist while the ledger is open, and flow
// refuses to dispatch from an unclean repository.
var gitignoreLines = []string{config.StateDir + "/ledger.db", config.StateDir + "/ledger.db-*", config.StateDir + "/inbox/", config.StateDir + "/gates/"}

// Opts are the App's wiring choices. The zero value is production wiring:
// the herdr CLI found on the PATH and the harness defaults overridden by
// ~/.config/anjir2/harnesses.toml. Tests inject Herdr and HarnessOverrides.
type Opts struct {
	// HerdrBin is the herdr binary to exec; empty means "herdr" on the PATH.
	HerdrBin string
	// HarnessOverrides is the user's harness override file; empty means
	// ~/.config/anjir2/harnesses.toml.
	HarnessOverrides string
	// Herdr replaces the herdr runner, for tests; nil means a real runner
	// execing HerdrBin.
	Herdr herdr.Runner
	// Stderr receives the notices that are not errors (skipped lanes, the
	// init hint); nil means os.Stderr.
	Stderr io.Writer
	// StallAfter overrides the project's stall_after_minutes when positive;
	// tests use milliseconds.
	StallAfter time.Duration
	// NoBoard skips opening the board pane before a run.
	NoBoard bool
	// NoWatchdog skips starting the detached watchdog before a run.
	NoWatchdog bool
	// Starter starts the detached watchdog; nil means the real os/exec
	// starter. Tests inject a fake that records what would have been started.
	Starter Starter
	// Handoff bounds how long a run holds the watchdog.starting claim while
	// the started child takes over; zero means the claim TTL. Tests shorten
	// it, so a fake that never writes a heartbeat cannot slow them down.
	Handoff time.Duration
	// ResultOut is where a run, continue or resume that holds its pane's
	// terminal prints the one-line result when herdr reports no agent in that
	// pane, so a plain shell sees it; nil keeps the agent prompt, as for a
	// detached child whose output goes to its log.
	ResultOut io.Writer
	// NoNotify skips the one-line result sent to the manager pane.
	NoNotify bool
	// SkipOverrideGuard turns off the refusal of harness, model and effort
	// overrides (the writer's and the reviewer's) that no Decision backs. The
	// guard is on by default; only tests and internal callers that build lanes
	// from settings set it.
	SkipOverrideGuard bool
	// Decision is the decision (D-n or n) that backs the lane overrides of a
	// run; not read when SkipOverrideGuard is set.
	Decision string
	// QuotaOK is the user's answer (D-n) that lets this run go under a lane's
	// quota ask line; empty means no answer (D-391, D-661 U2 a).
	QuotaOK string
	// SizeOK is the answer (D-n) of the user or of a delegate that lets this
	// ticket go over the [size] ticket cap; empty means no answer (D-1031
	// P5 a).
	SizeOK string
	// RoundsOK is the answer (D-n) of the user or of a delegate that lets
	// this run start another brief round after two blocked ones on the goal;
	// empty means no answer.
	RoundsOK string
	// FixOK is the answer (D-n) of the user or of a delegate that lets a
	// task stopped by a blocking verification take one fix round; empty means
	// no answer.
	FixOK string
	// Findings is the path of the file holding the blocking findings of a
	// review outside anjir2, read with --fix-ok for a held ready task; empty
	// means none.
	Findings string
	// ToBranch is the branch name anjir2 continue --to-branch carries to the
	// landing of a held ready task; empty means the ordinary landing.
	ToBranch string
	// OntoBranch is the existing branch name anjir2 continue --onto-branch
	// carries to the landing of a held ready task (GitHub #62); empty means
	// no landing onto an existing branch.
	OntoBranch string
	// Alive reports whether a pid names a live process; nil means the real
	// kernel check. Tests inject a fake so a dead lock owner is deterministic.
	Alive watchdogstate.AliveFunc
	// GateStarter starts the detached gate process; nil means the real one.
	// Tests inject a fake that records what would have been started.
	GateStarter GateStarter
	// GateTimeout overrides the project's gate timeout when positive; tests
	// use milliseconds.
	GateTimeout time.Duration
	// Quota reads each lane's quota; nil means the project's quota_cmd
	// through quota.Checker, else BuiltinQuota.
	Quota quota.Reader
	// BuiltinQuota is the per-user built-in reader; it is used when Quota is
	// nil and the project has no quota_cmd.
	BuiltinQuota quota.Reader
	// ApplyStarter starts the detached continue of the watchdog's apply
	// trigger; nil means the real one. Tests inject a fake that records what
	// would have been started.
	ApplyStarter ApplyStarter
	// DetachStarter starts the detached child of a --detach command; nil means
	// the real one. Tests inject a fake that records what would have been
	// started.
	DetachStarter DetachStarter
	// DetachWait bounds how long a --detach command waits for the child's
	// registration; zero means 30 s. Tests use milliseconds.
	DetachWait time.Duration
	// DetachPoll is how often a --detach command reads the ledger while it
	// waits; zero means 100 ms.
	DetachPoll time.Duration
	// LookPath finds a harness command on the PATH for a seat's lanes in
	// .anjir2/project.toml; nil means exec.LookPath.
	LookPath func(string) (string, error)
	// ShellCheck reports why the system shell cannot run a task here; nil
	// means gitx.CheckShell, which is nil on macOS and Linux. Tests replace it.
	ShellCheck func() error
	// Reap stops the processes a stopped or closed task leaves running; nil
	// means the real one, or none with a fake Herdr, so no test signals.
	Reap flow.Reaper
}

// App is the operation registry: the only layer cmd and api call. One method
// per operation; every method takes the repository it works on and returns
// plain Go values or errors, never printing.
//
// An App also keeps the state of the run in flight: its repository, its one
// fallback notice, the lanes it replaced at launch and its --quota-ok answer
// (see beginRun). A process runs one run at a time.
type App struct {
	opts Opts
	// runRepo is the repository of the run in flight, so the fallback notice
	// reaches the user through its pane client.
	runRepo string
	// fallbackNotified marks the run's one fallback notice as sent: a second
	// replaced lane only prints its line.
	fallbackNotified bool
	// launchLanes are the lines of the lanes this launch replaced, in pick
	// order, which the request records as the task's dispatch events.
	launchLanes []string
	// passedLanes are the lanes the current fill passed over for their quota, in
	// pick order; resolveRequest empties it before it fills the reviewer.
	passedLanes []flow.Lane
	// quotaOK is the decision that lets the run in flight go under its ask
	// line; 0 means none.
	quotaOK int64
	// sizeOK is the decision that lets the run in flight go over the ticket
	// cap; 0 means none.
	sizeOK int64
	// roundsOK is the decision that lets the run in flight start another brief
	// round after two blocked ones; 0 means none.
	roundsOK int64
	// warnedUnreadable holds the lanes the continue in flight already warned
	// about, so one unreadable quota read prints one warning (D-395 a, D-742).
	warnedUnreadable map[string]bool
	// fallbackFrom names the list a quota fallback takes its lane from, when
	// it is not the roster (fillFrom).
	fallbackFrom string
}

// New returns an App wired per opts.
func New(opts Opts) *App {
	return &App{opts: opts}
}

// checkShell refuses a task when the system shell cannot run it: gitx's own
// check unless a test replaced Opts.ShellCheck.
func (a *App) checkShell() error {
	if a.opts.ShellCheck != nil {
		return a.opts.ShellCheck()
	}
	return gitx.CheckShell()
}

// Init prepares a repository for anjir2: it writes .anjir2/project.toml when
// missing (detecting test_cmd, asking through ask when detection fails and
// again after a blank answer, never overwriting an existing config), and adds
// the ledger, the report inbox and (while it is untracked) the project config
// to the repository's shared exclude file. The .gitignore is never touched.
// Both steps are idempotent.
//
// A repository that has no other change is clean after that, so a run can
// start without a commit. When other changes are present Init prints the
// commit hint to stderr.
func (a *App) Init(repo string, ask func(string) (string, error)) (config.Project, error) {
	return a.InitWith(repo, "", ask)
}

// InitWith is Init with a test command the caller chose (config.InitWith): a
// non-blank testCmd is written in place of the detected one.
func (a *App) InitWith(repo, testCmd string, ask func(string) (string, error)) (config.Project, error) {
	if err := guardRepo(repo); err != nil {
		return config.Project{}, err
	}
	// Init writes .anjir2/project.toml; guard the destination itself, so a
	// temp repository whose .anjir2 links outside is refused before anything
	// is written. The exclude file is guarded where its path is known.
	for _, path := range []string{filepath.Join(repo, config.StateDir), filepath.Join(repo, config.StateDir, "project.toml")} {
		if err := guardPath(path); err != nil {
			return config.Project{}, err
		}
	}
	p, err := config.InitWith(repo, testCmd, ask)
	if err != nil {
		return config.Project{}, err
	}
	if err := ignoreAnjirFiles(repo); err != nil {
		return config.Project{}, err
	}
	dirty, err := dirtyFiles(repo)
	if err != nil {
		return config.Project{}, err
	}
	if len(dirty) > 0 {
		fmt.Fprintf(a.stderr(), "anjir2: %s\n", cleanHint)
	}
	return p, nil
}

// stderr is where notices go: Opts.Stderr, or the process's stderr.
func (a *App) stderr() io.Writer {
	if a.opts.Stderr != nil {
		return a.opts.Stderr
	}
	return os.Stderr
}

// ignoreAnjirFiles writes the anjir2 lines to the repository's shared exclude
// file, <git common dir>/info/exclude: the ledger and the report inbox, and
// .anjir2/project.toml while git does not track it. The common dir is the one
// of the main checkout, so a linked worktree writes the same file. Lines
// already present are left alone, so calling it again changes nothing.
func ignoreAnjirFiles(repo string) error {
	common, err := gitCommonDir(repo)
	if err != nil {
		return err
	}
	tracked, err := projectTracked(repo)
	if err != nil {
		return err
	}
	want := gitignoreLines
	if !tracked {
		// A fresh worktree has no untracked project.toml either way; the
		// line keeps the main checkout's copy out of git status. Use a
		// forward slash: git reads exclude paths that way on Windows too.
		want = append(append([]string{}, gitignoreLines...), config.StateDir+"/project.toml")
	}
	path := filepath.Join(common, "info", "exclude")
	if err := guardPath(path); err != nil {
		return err
	}
	return appendExclude(path, want)
}

// initGit runs one git query of init. The call has no timeout, like the other
// git calls of init: init is an interactive command, and a hung git is ended
// by the user with Ctrl-C. This is an accepted limitation.
func initGit(repo string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = repo
	return cmd.Output()
}

// gitCommonDir returns the repository's common git directory, where the
// shared exclude file lives. The main checkout and every linked worktree
// report the same directory.
func gitCommonDir(repo string) (string, error) {
	out, err := initGit(repo, "rev-parse", "--git-common-dir")
	if err != nil {
		return "", fmt.Errorf("init: find the git common dir: %w", err)
	}
	common := strings.TrimSpace(string(out))
	if common == "" {
		return "", errors.New("init: find the git common dir: git printed no directory")
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(repo, common)
	}
	return common, nil
}

// projectTracked reports whether git tracks .anjir2/project.toml. Exit status
// 1 of ls-files means it is not tracked; any other failure is an error.
func projectTracked(repo string) (bool, error) {
	_, err := initGit(repo, "ls-files", "--error-unmatch", "--", filepath.Join(config.StateDir, "project.toml"))
	if err == nil {
		return true, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	return false, fmt.Errorf("init: check whether .anjir2/project.toml is tracked: %w", err)
}

// appendExclude appends the missing lines to the exclude file, creating the
// file and its directory when missing, and adds a final newline to a file
// that lacks one before the lines.
func appendExclude(path string, want []string) error {
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
	case errors.Is(err, fs.ErrNotExist):
		data = nil
	default:
		return fmt.Errorf("read %s: %w", path, err)
	}
	present := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		present[strings.TrimSpace(line)] = true
	}
	var missing []string
	for _, w := range want {
		if !present[w] {
			missing = append(missing, w)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	var b bytes.Buffer
	b.Write(data)
	if len(data) > 0 && !bytes.HasSuffix(data, []byte("\n")) {
		b.WriteString("\n")
	}
	for _, line := range missing {
		b.WriteString(line)
		b.WriteString("\n")
	}
	return replaceFile(path, b.Bytes())
}

// replaceFile writes data to path through a temp file in the same directory
// and renames it over path, so a crash leaves the old file or the new one,
// never a truncated one. An existing file keeps its mode; a new one is 0o644.
// Two init runs on one repository at the same moment are not supported, and a
// hand edit of the exclude file racing the rename can be lost; neither leaves
// a truncated file.
func replaceFile(path string, data []byte) error {
	mode := fs.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("stat %s: %w", path, err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	f, err := os.CreateTemp(dir, "exclude-*")
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := os.Chmod(name, mode); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := os.Rename(name, path); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// ledgerFor opens the repository's ledger at <repo>/.anjir2/ledger.db,
// creating it when missing. The caller closes it.
func ledgerFor(repo string) (*ledger.Ledger, error) {
	if err := guardRepo(repo); err != nil {
		return nil, err
	}
	l, err := ledger.Open(filepath.Join(repo, ledgerPath))
	if err != nil {
		return nil, fmt.Errorf("open ledger: %w", err)
	}
	return l, nil
}

// inboxFor is the repository's report inbox directory. A repository outside
// the temp directory is refused here too: the returned string carries the
// refusal, so the writer of the inbox reports it. Inside a test binary the
// caller must use inboxDir, which also returns the error.
func inboxFor(repo string) string {
	dir, _ := inboxDir(repo)
	return dir
}

// inboxDir is inboxFor with the guard's error, for a caller that writes the
// inbox and must fail closed.
func inboxDir(repo string) (string, error) {
	if err := guardRepo(repo); err != nil {
		return "", err
	}
	dir := filepath.Join(repo, inboxPath)
	if err := guardPath(dir); err != nil {
		return "", err
	}
	return dir, nil
}

// overrides returns the harness override file path: Opts.HarnessOverrides,
// or the default under the user's home directory.
func (a *App) overrides() (string, error) {
	if a.opts.HarnessOverrides != "" {
		return a.opts.HarnessOverrides, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find harness overrides: %w", err)
	}
	return filepath.Join(home, defaultOverrides), nil
}

// harnessTable loads the harness table: the embedded defaults, overridden by
// the user's file.
func (a *App) harnessTable() (map[string]harness.Harness, error) {
	path, err := a.overrides()
	if err != nil {
		return nil, err
	}
	return harness.Load(path)
}

// herdrClient returns the pane client of repo: the injected runner in tests,
// the real herdr CLI otherwise. Every text or key sent through it passes the
// owner check (see ownedClient). The remembered board pane is the client's top
// pane with boardMinRows as its floor, so a pane closed by any anjir2 process
// leaves the board its room; with no remembered board there is no floor.
func (a *App) herdrClient(repo string) *herdr.Owned {
	r := a.opts.Herdr
	if r == nil {
		r = herdr.NewRunner(a.opts.HerdrBin)
	}
	c := herdr.New(r)
	if p, _, err := config.LoadForRead(repo); err == nil {
		c.PaneEnv = p.EnvEntries()
	}
	// The anjir2 process itself runs in the manager pane; herdr exports its
	// pane id, and using it as the anchor keeps the manager its width.
	c.WorkerColumn = os.Getenv("HERDR_PANE_ID")
	if c.WorkerColumn != "" {
		// The architect belongs under the manager. Outside herdr there is no
		// anchor, so the pane stays where it is.
		c.StackPane = rememberedArchitectPane(repo)
	}
	if pane := rememberedBoardPane(repo); pane != "" {
		c.TopPane = pane
		c.TopPaneMinRows = boardMinRows
	}
	o := a.queuedClient(c, repo)
	// A column stack moves a pane of the user's, so it must be one of this
	// repository's, like every send.
	c.StackCheck = o.Owns
	c.StackMoved = a.architectPaneMoved(repo)
	return o
}

// rememberedArchitectPane returns the architect pane the ledger remembers, or
// "" when there is none: a missing setting, a missing ledger and a read error
// all mean no architect to stack. The read leaves the ledger untouched.
func rememberedArchitectPane(repo string) string {
	l, err := ledger.OpenReadOnly(filepath.Join(repo, ledgerPath))
	if err != nil {
		return ""
	}
	defer l.Close()
	pane, ok, err := l.Setting(architectPaneKey)
	if err != nil || !ok {
		return ""
	}
	return pane
}

// architectPaneMoved stores the new id of a moved architect pane and says so.
// The store keeps the setting only while it still names the pane that was
// moved: a newer value set meanwhile is the user's or another command's and
// stays. The read and the write are two steps on the ledger, so the comparison
// is best effort, not a lock.
func (a *App) architectPaneMoved(repo string) func(movedID, newID string) {
	return func(movedID, newID string) {
		l, err := ledgerFor(repo)
		if err != nil {
			fmt.Fprintf(a.stderr(), "anjir2: architect pane not stacked: %v\n", err)
			return
		}
		defer l.Close()
		stored, _, err := l.Setting(architectPaneKey)
		if err != nil {
			fmt.Fprintf(a.stderr(), "anjir2: architect pane not stacked: %v\n", err)
			return
		}
		if stored != movedID {
			fmt.Fprintf(a.stderr(), "anjir2: architect pane not stacked: architect.pane holds %s, not the moved pane %s\n", stored, movedID)
			return
		}
		if err := l.SetSetting(architectPaneKey, newID); err != nil {
			fmt.Fprintf(a.stderr(), "anjir2: architect pane not stacked: %v\n", err)
			return
		}
		fmt.Fprintf(a.stderr(), "anjir2: architect pane is now %s\n", newID)
	}
}

// queuedClient is ownedClient plus the seat-pane queue and the input guard, so
// every sender that types into a seat pane (the commands and the watchdog)
// queues a line instead of typing over the user's draft.
func (a *App) queuedClient(c *herdr.Client, repo string) *herdr.Owned {
	o := a.ownedClient(c, repo)
	q := ledgerPaneQueue{repo: repo}
	o.SetQueue(q, q.seatOf)
	o.SetInputGuard(paneInputClear(c))
	o.SetSeatRoute(a.seatRoute(o))
	// A seat pane another repository shares with this one takes its messages,
	// tagged; keys, Escape and commands stay with the pane's own repository.
	o.SetShared(sharedSeat(repo))
	o.SetSharedHint(servesHint)
	o.SetHold(seatHold(repo))
	return o
}

// paneInputClear returns the input guard of herdr.Owned: true when the input
// line of the pane is empty or holds only dim text. A screen that cannot be
// read is not clear.
func paneInputClear(c *herdr.Client) func(ctx context.Context, pane string) bool {
	return func(ctx context.Context, pane string) bool {
		screen, err := c.ReadANSI(ctx, pane, inputGuardLines)
		return err == nil && inputline.Clear(screen)
	}
}

// inputGuardLines is how many screen lines the input guard reads.
const inputGuardLines = 40

// mainWorktree resolves a directory to its main worktree for the owner check;
// a variable so a test can inject a literal resolver and run no git process.
var mainWorktree = gitx.MainWorktree

// ownedClient wraps c so that a pane takes text or keys only when it belongs
// to repo (herdr.Owned). The main worktree comes from gitx; a refusal is one
// line on the app's stderr, once per pane and repo per process.
func (a *App) ownedClient(c *herdr.Client, repo string) *herdr.Owned {
	return herdr.NewOwned(c, repo, mainWorktree, func(msg string) {
		fmt.Fprintf(a.stderr(), "anjir2: %s\n", msg)
	})
}
