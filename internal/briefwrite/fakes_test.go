package briefwrite

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/report"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// testHarness is a minimal harness whose argv names the model it runs, so a test
// can read the model off the pane's command line.
var testHarness = harness.Harness{
	Name:       "fake",
	Cmd:        "agent",
	ModelArgs:  []string{"--model", "{model}"},
	EffortArgs: []string{"--effort", "{effort}"},
	PromptArgs: []string{"{prompt}"},
}

// testSeat and testLane fill the seat and the lane the seam carries.
var (
	testSeat = PromptSeat{
		Position: "Brief Writer",
		Duties:   "write the brief",
		Profile:  "profile",
		TextRule: "rule",
	}
	testLane = Lane{Harness: "fake", Model: "fake-model", Effort: "high", Actor: "brief-writer"}
)

// testDraft is the brief the world's stand-in agent writes; it differs from
// every input brief the tests write, so a fix-mode draft is a change.
const testDraft = "# Drafted brief\n"

// fakeHerdr is the Herdr a test holds in place of *herdr.Client. It opens no
// pane: NewPane returns "p1" after it records the cwd, or paneErr when it is
// set. NewPane, RunCommand and ClosePane each call a callback when one is set,
// so a test reads the world at the moment the pane starts, its command runs and
// it closes. RunCommand then runs agent, the stand-in for the seat's agent,
// unless runErr is set: then it returns runErr and runs neither callback.
// ClosePane records its context's error and the time left before its deadline.
type fakeHerdr struct {
	renameErr error
	paneErr   error
	runErr    error
	closeErr  error
	onNewPane func()
	seat      func(argv []string)
	agent     func(argv []string)
	onClose   func()
	cwd       string
	argv      []string
	closed    []string
	// What the last ClosePane saw: its context's error and the time left
	// before its deadline (0 for none).
	closeCtxErr error
	closeLeft   time.Duration
}

func (f *fakeHerdr) NewPane(_ context.Context, cwd string) (string, error) {
	f.cwd = cwd
	if f.paneErr != nil {
		return "", f.paneErr
	}
	if f.onNewPane != nil {
		f.onNewPane()
	}
	return "p1", nil
}

func (f *fakeHerdr) Rename(context.Context, string, string) error { return f.renameErr }

func (f *fakeHerdr) RunCommand(_ context.Context, _ string, argv []string) error {
	f.argv = argv
	if f.runErr != nil {
		return f.runErr
	}
	if f.seat != nil {
		f.seat(argv)
	}
	if f.agent != nil {
		f.agent(argv)
	}
	return nil
}

func (f *fakeHerdr) ClosePane(ctx context.Context, pane string) error {
	f.closed = append(f.closed, pane)
	f.closeCtxErr, f.closeLeft = ctx.Err(), 0
	if dl, ok := ctx.Deadline(); ok {
		f.closeLeft = time.Until(dl)
	}
	if f.onClose != nil {
		f.onClose()
	}
	return f.closeErr
}

// world is one test's temp root, git repository, ledger and Deps.
type world struct {
	t     *testing.T
	dir   string
	repo  string
	herdr *fakeHerdr
	deps  Deps
}

// newWorld builds a world whose repository has one empty commit on main and
// whose ledger is a fresh database in the test's temp root.
func newWorld(t *testing.T) *world {
	t.Helper()
	dir := testenv.TempDir(t)
	repo := filepath.Join(dir, "repo")
	// The -c flags, not GIT_AUTHOR_*/GIT_COMMITTER_*: TestMain gives the test an
	// empty HOME, so git has no identity of its own.
	runGit(t, dir, "init", "-q", "-b", "main", repo)
	commit(t, repo, "init")

	led, err := ledger.Open(filepath.Join(dir, "ledger.db"))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	t.Cleanup(func() { led.Close() })

	herdr := &fakeHerdr{}
	// A wait that never sees its report fails the test in seconds instead of
	// after DefaultWorkerTimeout.
	w := &world{
		t:     t,
		dir:   dir,
		repo:  repo,
		herdr: herdr,
		deps: Deps{
			Ledger:        led,
			Git:           Gitx{},
			Herdr:         herdr,
			Exe:           "/opt/anjir2",
			Harnesses:     map[string]harness.Harness{testHarness.Name: testHarness},
			ReportDir:     filepath.Join(dir, "reports"),
			Poll:          time.Millisecond,
			WorkerTimeout: 5 * time.Second,
			WorktreesDir:  filepath.Join(dir, "worktrees"),
		},
	}
	herdr.agent = w.agent([]byte(testDraft), "")
	return w
}

// agent returns a stand-in for the seat's agent: it reads the scratch folder
// from argv and, unless draft is nil, writes draft at brief.md in it, then
// files the report "drafted" under role.
func (w *world) agent(draft []byte, role string) func([]string) {
	return func(argv []string) {
		dir := strings.TrimPrefix(argv[1], "TMPDIR=")
		if draft != nil {
			if err := os.WriteFile(filepath.Join(dir, "brief.md"), draft, 0o644); err != nil {
				w.t.Errorf("write draft: %v", err)
				return
			}
		}
		if err := report.Write(w.deps.ReportDir, filepath.Base(dir), role, "drafted"); err != nil {
			w.t.Errorf("write report: %v", err)
		}
	}
}

// runGit runs git in dir and returns its trimmed combined output, or fails the
// test.
func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit makes one empty commit in dir and returns its sha.
func commit(t *testing.T, dir, msg string) string {
	t.Helper()
	runGit(t, dir, "-c", "user.name=test", "-c", "user.email=test@example.invalid",
		"commit", "-q", "--allow-empty", "-m", msg)
	return runGit(t, dir, "rev-parse", "HEAD")
}

// newRequest builds and reads a new-mode call: note.md holds the note and out.md
// does not exist.
func (w *world) newRequest(note string) (Request, Inputs) {
	w.t.Helper()
	req := Request{
		Mode: ModeNew,
		From: writeInputFile(w.t, w.dir, "note.md", note),
		Out:  filepath.Join(w.dir, "out.md"),
	}
	in, err := Read(req, nil)
	if err != nil {
		w.t.Fatalf("Read: %v", err)
	}
	return req, in
}

// fixRequest builds and reads an in-place fix-mode call: brief.md, a fix-list
// file, and an output path equal to the brief.
func (w *world) fixRequest(brief, fixList string) (Request, Inputs) {
	w.t.Helper()
	briefPath := writeInputFile(w.t, w.dir, "brief.md", brief)
	req := Request{
		Mode:  ModeFix,
		Brief: briefPath,
		Fix:   writeInputFile(w.t, w.dir, "fixes.md", fixList),
		Out:   briefPath,
	}
	in, err := Read(req, nil)
	if err != nil {
		w.t.Fatalf("Read: %v", err)
	}
	return req, in
}

// taskCount is how many task rows the ledger holds.
func (w *world) taskCount() int {
	w.t.Helper()
	tasks, err := w.deps.Ledger.Tasks()
	if err != nil {
		w.t.Fatalf("Tasks: %v", err)
	}
	return len(tasks)
}

// request reads the stored request of task id, decoded, and the worktree path
// stored with it.
func (w *world) request(id string) (map[string]any, string) {
	w.t.Helper()
	raw, wtDir, ok, err := w.deps.Ledger.TaskRequest(id)
	if err != nil {
		w.t.Fatalf("TaskRequest(%s): %v", id, err)
	}
	if !ok {
		w.t.Fatalf("task %s has no stored request", id)
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		w.t.Fatalf("stored request of %s = %q: %v", id, raw, err)
	}
	return decoded, wtDir
}

// event returns the newest event line of kind on task id, "" when there is
// none.
func (w *world) event(id, kind string) string {
	w.t.Helper()
	line, _, err := w.deps.Ledger.LastEvent(id, kind)
	if err != nil {
		w.t.Fatalf("LastEvent(%s, %s): %v", id, kind, err)
	}
	return line
}

// wantsAbsent fails unless path does not exist.
func (w *world) wantsAbsent(path string) {
	w.t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		w.t.Fatalf("%s = %v, want the path absent", path, err)
	}
}

// wantsErr fails unless err's text is exactly want.
func wantsErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("Parse returned no error, want %q", want)
	}
	if got := err.Error(); got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
}

// writeInputFile writes body to name in dir and returns the path.
func writeInputFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return path
}

// wantsExistsErr fails unless err's text is the existing-output refusal for the
// path out, spelled as the caller gave it.
func wantsExistsErr(t *testing.T, err error, out string) {
	t.Helper()
	wantsErr(t, err, "brief write: the output file "+out+" exists; new mode never overwrites (use --fix with --out equal to --brief for a rewrite)")
}

// symlink creates dir/name as a symbolic link to target and skips the test on a
// platform that cannot make one.
func symlink(t *testing.T, dir, name, target string) {
	t.Helper()
	if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
		t.Skipf("os.Symlink: %v", err)
	}
}

// lockSuffix is the suffix the lock appends to an output path. The lock package
// keeps it unexported, so a test spells it here.
const lockSuffix = ".brief-write.lock"

// wantsTask fails unless task id has the given title, tier one-shot, status and
// the brief-writing branch.
func (w *world) wantsTask(id, title, status string) {
	w.t.Helper()
	task, err := w.deps.Ledger.Task(id)
	if err != nil {
		w.t.Fatalf("Task(%s): %v", id, err)
	}
	branch := "t/" + id + "-brief-write"
	if task.Title != title || task.Tier != "one-shot" || task.Status != status || task.Branch != branch {
		w.t.Fatalf("task %s = %+v, want title %q, tier one-shot, status %s, branch %q", id, task, title, status, branch)
	}
}

// runCount is how many run rows the ledger holds for task id.
func (w *world) runCount(id string) int {
	w.t.Helper()
	runs, err := w.deps.Ledger.Runs(id)
	if err != nil {
		w.t.Fatalf("Runs(%s): %v", id, err)
	}
	return len(runs)
}
