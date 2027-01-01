package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/proc"
	"github.com/mfh7/anjir/v2/internal/reap"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// gcRepo builds a git repository whose project.toml puts the worktrees dir at
// wtDir (GitHub #45 stage 2, the gc command).
func gcRepo(t *testing.T, wtDir string) string {
	t.Helper()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	toml := "test_cmd = \"true\"\nworktrees_dir = " + testenv.Quote(wtDir) + "\n"
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-b", "main")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(repo, "base.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "base.txt")
	git("commit", "-m", "base")
	return repo
}

// gcFile writes a file of n bytes under dir, creating dir.
func gcFile(t *testing.T, dir string, n int) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "f.bin"), make([]byte, n), 0o644); err != nil {
		t.Fatal(err)
	}
}

// gcTask makes a task with the status and a real worktree under wtDir (or a
// plain folder when repo is empty), storing branch and path in the ledger.
func gcTask(t *testing.T, l *ledger.Ledger, repo, wtDir, status string) (id, branch string) {
	t.Helper()
	var err error
	id, err = l.NewTask("Gc work", "one-shot", "")
	if err != nil {
		t.Fatal(err)
	}
	branch = "t/" + strings.TrimPrefix(id, "T-") + "-work"
	if err := l.SetBranch(id, branch); err != nil {
		t.Fatal(err)
	}
	if repo != "" {
		cmd := exec.Command("git", "worktree", "add", "-b", branch, wtDir, "main")
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git worktree add: %v\n%s", err, out)
		}
	} else if err := os.MkdirAll(wtDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := l.SetTaskRequest(id, "{}", wtDir); err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, status); err != nil {
		t.Fatal(err)
	}
	return id, branch
}

// gcBranchGone reports whether repo no longer has the branch.
func gcBranchGone(t *testing.T, repo, branch string) bool {
	t.Helper()
	cmd := exec.Command("git", "rev-parse", "--verify", "--quiet", branch)
	cmd.Dir = repo
	out, err := cmd.Output()
	return err != nil || strings.TrimSpace(string(out)) == ""
}

// gcReaper records the reap calls (plan, stop, look) of the gc removals. Left
// sets looking, so the next Plan records "look" and returns no target.
type gcReaper struct {
	seq     *[]string
	looking bool
}

func (r *gcReaper) Plan(context.Context, string, []string) ([]proc.Proc, error) {
	if r.looking {
		r.looking = false
		*r.seq = append(*r.seq, "look")
		return nil, nil
	}
	*r.seq = append(*r.seq, "plan")
	return []proc.Proc{{PID: 4242, Command: "gc fixture"}}, nil
}

func (r *gcReaper) Stop(_ context.Context, targets []proc.Proc) (reap.Report, error) {
	if len(targets) == 1 && targets[0].PID == 4242 {
		*r.seq = append(*r.seq, "stop")
	}
	return reap.Report{}, nil
}

func (r *gcReaper) Left(context.Context, []proc.Proc) ([]proc.Proc, error) {
	r.looking = true
	return nil, nil
}

// TestGCListsProjectsAndTasks: gc names the worktrees root, sizes every project
// folder under it, and lists this repository's folders with the ledger status
// (or untracked when no row names them).
func TestGCListsProjectsAndTasks(t *testing.T) {
	repo := gcRepo(t, "wtroot/proj-own")
	root, own := filepath.Join(repo, "wtroot"), filepath.Join(repo, "wtroot", "proj-own")
	t.Chdir(t.TempDir())
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	gcFile(t, filepath.Join(own, "T-1"), 3<<20)
	if _, err := l.NewTask("Listed", "one-shot", "t/1-listed"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus("T-1", "closed"); err != nil {
		t.Fatal(err)
	}
	gcFile(t, filepath.Join(root, "proj-other"), 2<<20)
	gcFile(t, filepath.Join(own, "b-stray"), 1<<20)

	var buf bytes.Buffer
	if err := New(Opts{Herdr: failRunner{t}}).GC(repo, false, false, nil, &buf); err != nil {
		t.Fatalf("GC: %v", err)
	}
	out := buf.String()
	for _, want := range []string{
		"anjir2 gc: " + root,
		"2.0 MiB  " + filepath.Join(root, "proj-other"),
		"4.0 MiB  " + own,
		"3.0 MiB  " + filepath.Join(own, "T-1") + "  closed",
		"1.0 MiB  " + filepath.Join(own, "b-stray") + "  untracked",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("gc output lacks %q:\n%s", want, out)
		}
	}
}

// TestGCWithoutLedgerListsOnlyProjects: a target without a ledger.db lists the
// project sizes and nothing else — the listing never creates or migrates a
// ledger — and --closed removes nothing.
func TestGCWithoutLedgerListsOnlyProjects(t *testing.T) {
	root := filepath.Join(t.TempDir(), "wtroot")
	own := filepath.Join(root, "proj-own")
	repo := gcRepo(t, own)
	gcFile(t, filepath.Join(own, "T-9"), 1<<20)
	gcFile(t, filepath.Join(root, "proj-other"), 2<<20)
	var buf bytes.Buffer
	if err := New(Opts{Herdr: failRunner{t}}).GC(repo, true, false, nil, &buf); err != nil {
		t.Fatalf("GC: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "2.0 MiB  "+filepath.Join(root, "proj-other")) {
		t.Errorf("gc output misses the project list:\n%s", out)
	}
	if strings.Contains(out, "T-9") || strings.Contains(out, "removed") {
		t.Errorf("gc listed or removed task folders without a ledger:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(repo, ".anjir2", "ledger.db")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the listing created a ledger (stat: %v)", err)
	}
}

// TestGCClosedRemovesOwnTicketsKeepsTheRest: gc --closed reaps by verified
// marks and removes this repository's done and closed tickets (size line on
// the report), keeping a stopped task's worktree and a folder no row names.
func TestGCClosedRemovesOwnTicketsKeepsTheRest(t *testing.T) {
	root := filepath.Join(t.TempDir(), "wtroot")
	own := filepath.Join(root, "proj-own")
	repo := gcRepo(t, own)
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, doneBranch := gcTask(t, l, repo, filepath.Join(own, "T-1"), "done")
	_, closedBranch := gcTask(t, l, repo, filepath.Join(own, "T-2"), "closed")
	_, stoppedBranch := gcTask(t, l, repo, filepath.Join(own, "T-3"), "stopped")
	stray := filepath.Join(own, "b-stray")
	gcFile(t, stray, 1<<20)

	var seq []string
	var out, stderr bytes.Buffer
	if err := New(Opts{Reap: &gcReaper{seq: &seq}, Herdr: failRunner{t}, Stderr: &stderr}).GC(repo, true, false, nil, &out); err != nil {
		t.Fatalf("GC: %v", err)
	}
	for _, want := range []string{"removed T-1 (", "removed T-2 ("} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("gc output lacks %q:\n%s", want, out.String())
		}
	}
	if strings.Join(seq, ",") != "plan,stop,look,plan,stop,look" {
		t.Errorf("reap order = %v, want plan,stop,look before each removal", seq)
	}
	for _, gone := range []string{filepath.Join(own, "T-1"), filepath.Join(own, "T-2")} {
		if _, err := os.Stat(gone); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s still exists (stat: %v), want it removed", gone, err)
		}
	}
	for _, branch := range []string{doneBranch, closedBranch} {
		if !gcBranchGone(t, repo, branch) {
			t.Errorf("branch %s still exists, want it deleted", branch)
		}
	}
	for _, keep := range []string{filepath.Join(own, "T-3"), stray} {
		if _, err := os.Stat(keep); err != nil {
			t.Errorf("%s was removed (stat: %v)", keep, err)
		}
	}
	if gcBranchGone(t, repo, stoppedBranch) {
		t.Errorf("stopped task branch %s was deleted", stoppedBranch)
	}
}

// TestGCProjectModeAsksBeforeEveryRemoval: with confirm set (the --project
// route) every removal asks first; not-yes keeps the folder, yes removes it.
func TestGCProjectModeAsksBeforeEveryRemoval(t *testing.T) {
	root := filepath.Join(t.TempDir(), "wtroot")
	own := filepath.Join(root, "proj-own")
	repo := gcRepo(t, own)
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, _ = gcTask(t, l, repo, filepath.Join(own, "T-1"), "closed")

	var seq []string
	var buf, stderr bytes.Buffer
	asked := []string{}
	if err := New(Opts{Reap: &gcReaper{seq: &seq}, Herdr: failRunner{t}, Stderr: &stderr}).GC(repo, true, true, func(wt, id string) bool {
		asked = append(asked, id+"@"+wt)
		return false
	}, &buf); err != nil {
		t.Fatalf("GC: %v", err)
	}
	if len(asked) != 1 || asked[0] != "T-1@"+filepath.Join(own, "T-1") {
		t.Fatalf("asked = %v, want one ask naming T-1 and its worktree", asked)
	}
	if !strings.Contains(buf.String(), "kept T-1") || len(seq) != 0 {
		t.Errorf("refused answer must not reap or remove: out=%q seq=%v", buf.String(), seq)
	}
	if _, err := os.Stat(filepath.Join(own, "T-1")); err != nil {
		t.Fatalf("refused removal still took the folder (stat: %v)", err)
	}

	buf.Reset()
	if err := New(Opts{Reap: &gcReaper{seq: &seq}, Herdr: failRunner{t}, Stderr: &stderr}).GC(repo, true, true, func(string, string) bool { return true }, &buf); err != nil {
		t.Fatalf("GC: %v", err)
	}
	if _, err := os.Stat(filepath.Join(own, "T-1")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("answered-yes removal left the folder (stat: %v)", err)
	}
}

// TestGCRefusesOffRailStoredWorktrees: an unprovable stored path — a folder
// elsewhere, a symlink into the root, or a ../ traversal — is kept, with the
// rail warning of the shared removal rule and no removed line.
func TestGCRefusesOffRailStoredWorktrees(t *testing.T) {
	root := filepath.Join(t.TempDir(), "wtroot")
	own := filepath.Join(root, "proj-own")
	repo := gcRepo(t, own)
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	_, _ = gcTask(t, l, repo, elsewhere, "closed")
	_, _ = gcTask(t, l, repo, filepath.Clean(filepath.Join(own, "..", "escaped")), "closed")
	if err := l.SetTaskRequest("T-2", "{}", filepath.Join(own, "..", "escaped")); err != nil {
		t.Fatal(err)
	}
	gcFile(t, own, 1024)
	realT3 := filepath.Join(t.TempDir(), "t3")
	id3, _ := gcTask(t, l, repo, realT3, "closed")
	link := filepath.Join(own, "T-3-link")
	if err := os.Symlink(realT3, link); err != nil {
		t.Fatal(err)
	}
	if err := l.SetTaskRequest(id3, "{}", link); err != nil {
		t.Fatal(err)
	}

	var seq []string
	var buf, stderr bytes.Buffer
	if err := New(Opts{Reap: &gcReaper{seq: &seq}, Herdr: failRunner{t}, Stderr: &stderr}).GC(repo, true, false, nil, &buf); err != nil {
		t.Fatalf("GC: %v", err)
	}
	if strings.Contains(buf.String(), "removed") {
		t.Errorf("gc removed an off-rail ticket:\n%s", buf.String())
	}
	if n := strings.Count(stderr.String(), "left in place"); n != 3 {
		t.Errorf("stderr = %q, want three outside warnings", stderr.String())
	}
	for _, keep := range []string{elsewhere, filepath.Clean(filepath.Join(own, "..", "escaped")), realT3} {
		if _, err := os.Stat(keep); err != nil {
			t.Errorf("off-rail folder %s was removed (stat: %v)", keep, err)
		}
	}
}
