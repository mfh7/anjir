package briefwrite

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// testHarness is a minimal harness whose argv names the model it runs, so a test
// can read the model off the pane's command line.
var testHarness = harness.Harness{
	Name:       "fake",
	Cmd:        "agent",
	ModelArgs:  []string{"--model", "{model}"},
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

// fakeGit is a Git a test holds in place of *Gitx. The steps after the task row
// call it; this part of the package calls none of them.
type fakeGit struct{}

func (fakeGit) CurrentBranch(string) (string, error) { return "main", nil }
func (fakeGit) AddWorktree(_, _, _, _ string) error  { return nil }
func (fakeGit) RemoveWorktree(_, _, _ string) error  { return nil }

// world is one test's temp root, git repository, ledger and Deps.
type world struct {
	t    *testing.T
	dir  string
	repo string
	deps Deps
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
	runGit(t, repo, "-c", "user.name=test", "-c", "user.email=test@example.invalid",
		"commit", "-q", "--allow-empty", "-m", "init")

	led, err := ledger.Open(filepath.Join(dir, "ledger.db"))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	t.Cleanup(func() { led.Close() })

	return &world{
		t:    t,
		dir:  dir,
		repo: repo,
		deps: Deps{
			Ledger:       led,
			Git:          Gitx{},
			Exe:          "/opt/anjir2",
			Harnesses:    map[string]harness.Harness{testHarness.Name: testHarness},
			ReportDir:    filepath.Join(dir, "reports"),
			WorktreesDir: filepath.Join(dir, "worktrees"),
		},
	}
}

// runGit runs git in dir, or fails the test.
func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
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

// wantsAbsent fails unless path does not exist.
func (w *world) wantsAbsent(path string) {
	w.t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		w.t.Fatalf("%s = %v, want the path absent", path, err)
	}
}
