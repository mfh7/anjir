package app_test

import (
	"bytes"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/ledger"
	_ "modernc.org/sqlite"
)

// goroutineDump logs every goroutine's stack so a flake shows where it sat.
func goroutineDump(t *testing.T) {
	t.Helper()
	var buf [1 << 20]byte
	n := runtime.Stack(buf[:], true)
	if n == 0 {
		return
	}
	t.Log(string(buf[:n]))
}

// pushGit runs git in dir and returns its trimmed output.
func pushGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

// pushFixture is a repository on main with a bare repository under the same
// temp directory as its remote, already holding the first commit. The
// repository has one newer commit, head, that is not pushed yet.
type pushFixture struct {
	repo   string
	remote string
	head   string
}

func newPushFixture(t *testing.T, extraConfig string) pushFixture {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	remote := filepath.Join(root, "remote.git")
	for _, d := range []string{repo, remote} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	pushGit(t, remote, "init", "--bare", "-b", "main")
	pushGit(t, repo, "init", "-b", "main")
	pushGit(t, repo, "config", "user.name", "Test")
	pushGit(t, repo, "config", "user.email", "test@example.com")
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".anjir2/project.toml", "test_cmd = \"true\"\nbase_branch = \"main\"\n"+extraConfig)
	write(".gitignore", ".anjir2/*.db\n.anjir2/*.db-*\n")
	write("file.txt", "one\n")
	pushGit(t, repo, "add", "-A")
	pushGit(t, repo, "commit", "-m", "first")
	pushGit(t, repo, "remote", "add", "origin", remote)
	pushGit(t, repo, "remote", "add", "up", remote)
	pushGit(t, repo, "push", "origin", "main")
	write("file.txt", "two\n")
	pushGit(t, repo, "commit", "-am", "second")
	return pushFixture{repo: repo, remote: remote, head: pushGit(t, repo, "rev-parse", "HEAD")}
}

func (f pushFixture) remoteHead(t *testing.T) string {
	t.Helper()
	return pushGit(t, f.remote, "rev-parse", "main")
}

// approve records a decision answered by who with the answer text.
func (f pushFixture) approve(t *testing.T, who, answer string) int64 {
	t.Helper()
	id, err := app.New(app.Opts{}).AddDecision(f.repo, "May I push?", answer, who, "")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (f pushFixture) pushes(t *testing.T) []ledger.Push {
	t.Helper()
	l, err := ledger.Open(filepath.Join(f.repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	rows, err := l.Pushes()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// TestPushOnceThenUsed: a user approval that names the head pushes it, the
// result is in the ledger, and the same approval is refused the second time.
func TestPushOnceThenUsed(t *testing.T) {
	f := newPushFixture(t, "")
	a := app.New(app.Opts{})
	id := f.approve(t, "user", "Yes, push "+f.head+" now.")

	res, err := a.Push(f.repo, id)
	if err != nil {
		t.Fatalf("Push: %v", err)
	}
	if res.SHA != f.head || res.Remote != "origin" || res.Branch != "main" || res.Approval != id {
		t.Errorf("result = %+v, want sha %s on origin/main for D-%d", res, f.head, id)
	}
	if got := f.remoteHead(t); got != f.head {
		t.Errorf("remote main = %s, want %s", got, f.head)
	}
	rows := f.pushes(t)
	if len(rows) != 1 || rows[0].State != ledger.PushOK || rows[0].SHA != f.head || rows[0].Remote != "origin" || rows[0].Approval != id || rows[0].Time.IsZero() {
		t.Errorf("ledger rows = %+v, want one ok row for the push", rows)
	}

	_, err = a.Push(f.repo, id)
	if err == nil || !strings.Contains(err.Error(), "already used") {
		t.Errorf("second Push error = %v, want already used", err)
	}
	if n := len(f.pushes(t)); n != 1 {
		t.Errorf("%d ledger rows after a refused push, want 1", n)
	}
}

// TestPushShortShaAndOtherText: a short sha of 7 digits, in any case, inside
// other text, names the head.
func TestPushShortShaAndOtherText(t *testing.T) {
	f := newPushFixture(t, "")
	id := f.approve(t, "user", "ok, ship "+strings.ToUpper(f.head[:7])+" (the second commit)")
	if _, err := app.New(app.Opts{}).Push(f.repo, id); err != nil {
		t.Fatalf("Push: %v", err)
	}
	if got := f.remoteHead(t); got != f.head {
		t.Errorf("remote main = %s, want %s", got, f.head)
	}
}

// TestPushRefusals: every approval that does not name the head, or is not the
// user's, is refused with a one-line error and pushes nothing.
func TestPushRefusals(t *testing.T) {
	f := newPushFixture(t, "")
	before := f.remoteHead(t)
	// Same first 4 and 6 digits as the head, then different: not the head.
	nearMiss := f.head[:7]
	if nearMiss[6] == '0' {
		nearMiss = f.head[:6] + "1"
	} else {
		nearMiss = f.head[:6] + "0"
	}
	tests := []struct {
		name, who, answer, want string
	}{
		{"no sha", "user", "Yes, push it.", "names no commit"},
		{"other sha", "user", "push 1234567 please", "names 1234567"},
		{"same first four digits only", "user", "push " + f.head[:4] + "0000000", "names " + f.head[:4] + "0000000"},
		{"near miss in the seventh digit", "user", "push " + nearMiss, "but the head is " + f.head},
		{"six digits is too short", "user", "push " + f.head[:6], "names no commit"},
		{"architect", "architect", "push " + f.head, "answered by architect"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id := f.approve(t, tt.who, tt.answer)
			_, err := app.New(app.Opts{}).Push(f.repo, id)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Push error = %v, want it to contain %q", err, tt.want)
			}
			if strings.Contains(err.Error(), "\n") {
				t.Errorf("error is not one line: %q", err)
			}
			if got := f.remoteHead(t); got != before {
				t.Errorf("remote main moved to %s", got)
			}
		})
	}
}

// TestPushMissingAndOpenDecision: a decision that does not exist or is still
// open approves nothing.
func TestPushMissingAndOpenDecision(t *testing.T) {
	f := newPushFixture(t, "")
	a := app.New(app.Opts{})
	if _, err := a.Push(f.repo, 99); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("missing decision: error = %v", err)
	}
	open, err := a.AddOpenDecision(f.repo, "May I push?", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Push(f.repo, open); err == nil || !strings.Contains(err.Error(), "not answered") {
		t.Errorf("open decision: error = %v", err)
	}
	if got := f.remoteHead(t); got == f.head {
		t.Error("remote was pushed")
	}
}

// TestPushFailureDoesNotUseApproval: a push the remote never saw is written to
// the ledger as failed and leaves the approval unused, so it can be retried.
func TestPushFailureDoesNotUseApproval(t *testing.T) {
	f := newPushFixture(t, "")
	a := app.New(app.Opts{})
	id := f.approve(t, "user", "push "+f.head)
	pushGit(t, f.repo, "remote", "set-url", "origin", filepath.Join(filepath.Dir(f.remote), "missing.git"))

	if _, err := a.Push(f.repo, id); err == nil {
		t.Fatal("Push to a missing remote succeeded")
	}
	rows := f.pushes(t)
	if len(rows) != 1 || rows[0].State != ledger.PushFailed || rows[0].Error == "" {
		t.Fatalf("ledger rows = %+v, want one failed row with its error", rows)
	}

	pushGit(t, f.repo, "remote", "set-url", "origin", f.remote)
	if _, err := a.Push(f.repo, id); err != nil {
		t.Fatalf("retry with the same approval: %v", err)
	}
	if got := f.remoteHead(t); got != f.head {
		t.Errorf("remote main = %s, want %s", got, f.head)
	}
}

// TestPushNotFastForward: a remote that moved on is never overwritten.
func TestPushNotFastForward(t *testing.T) {
	f := newPushFixture(t, "")
	other := filepath.Join(filepath.Dir(f.repo), "other")
	pushGit(t, filepath.Dir(f.repo), "clone", "-b", "main", f.remote, other)
	pushGit(t, other, "config", "user.name", "Test")
	pushGit(t, other, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(other, "elsewhere.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pushGit(t, other, "add", "-A")
	pushGit(t, other, "commit", "-m", "elsewhere")
	pushGit(t, other, "push", "origin", "main")
	moved := f.remoteHead(t)

	id := f.approve(t, "user", "push "+f.head)
	_, err := app.New(app.Opts{}).Push(f.repo, id)
	if err == nil || !strings.Contains(err.Error(), "fast-forward") {
		t.Fatalf("Push error = %v, want a fast-forward failure", err)
	}
	if got := f.remoteHead(t); got != moved {
		t.Errorf("remote main = %s, want it left at %s", got, moved)
	}
	if rows := f.pushes(t); len(rows) != 1 || rows[0].State != ledger.PushFailed {
		t.Errorf("ledger rows = %+v, want one failed row", rows)
	}
}

// TestPushUsesConfiguredRemote: the project's remote key names the remote.
func TestPushUsesConfiguredRemote(t *testing.T) {
	f := newPushFixture(t, "remote = \"up\"\n")
	id := f.approve(t, "user", "push "+f.head)
	res, err := app.New(app.Opts{}).Push(f.repo, id)
	if err != nil || res.Remote != "up" {
		t.Fatalf("Push = %+v, %v; want remote up", res, err)
	}
}

// TestPushPreconditions: a dirty tree, another branch and a linked worktree
// are refused before anything is pushed.
func TestPushPreconditions(t *testing.T) {
	f := newPushFixture(t, "")
	a := app.New(app.Opts{})
	id := f.approve(t, "user", "push "+f.head)

	if err := os.WriteFile(filepath.Join(f.repo, "dirty.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Push(f.repo, id); err == nil || !strings.Contains(err.Error(), "uncommitted") {
		t.Errorf("dirty tree: error = %v", err)
	}
	if err := os.Remove(filepath.Join(f.repo, "dirty.txt")); err != nil {
		t.Fatal(err)
	}

	linked := filepath.Join(filepath.Dir(f.repo), "linked")
	pushGit(t, f.repo, "worktree", "add", "-b", "side", linked)
	if _, err := a.Push(linked, id); err == nil || !strings.Contains(err.Error(), "main worktree") {
		t.Errorf("linked worktree: error = %v", err)
	}

	pushGit(t, f.repo, "checkout", "-b", "feature")
	if _, err := a.Push(f.repo, id); err == nil || !strings.Contains(err.Error(), "not on the base branch") {
		t.Errorf("other branch: error = %v", err)
	}
	if got := f.remoteHead(t); got == f.head {
		t.Error("remote was pushed")
	}
}

// TestPushNeverSendsTags: push.followTags in the user's configuration does not
// make an unapproved tag reach the remote.
func TestPushNeverSendsTags(t *testing.T) {
	f := newPushFixture(t, "")
	pushGit(t, f.repo, "config", "push.followTags", "true")
	pushGit(t, f.repo, "tag", "-a", "v1", "-m", "release")
	id := f.approve(t, "user", "push "+f.head)
	if _, err := app.New(app.Opts{}).Push(f.repo, id); err != nil {
		t.Fatalf("Push: %v", err)
	}
	if tags := pushGit(t, f.remote, "tag", "-l"); tags != "" {
		t.Errorf("remote has tags %q, want none", tags)
	}
}

// TestPushRefusesPushURLOutsideTemp: a push URL that differs from the fetch
// URL is judged too; the refusal comes before any push.
func TestPushRefusesPushURLOutsideTemp(t *testing.T) {
	f := newPushFixture(t, "")
	pushGit(t, f.repo, "remote", "set-url", "--push", "origin", "https://example.invalid/x.git")
	id := f.approve(t, "user", "push "+f.head)
	_, err := app.New(app.Opts{}).Push(f.repo, id)
	if err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatalf("Push error = %v, want a refusal", err)
	}
	if rows := f.pushes(t); len(rows) != 1 || rows[0].State != ledger.PushFailed {
		t.Errorf("ledger rows = %+v, want one failed row", rows)
	}
}

// pushHookBound is how long the first push may take to reach its pre-push
// hook: a wall-clock deadline, so a slow loop on a loaded machine does not
// shorten it the way a fixed count of polls did.
const pushHookBound = 30 * time.Second

// TestPushConcurrentApprovalPushesOnce: while the first push is paused in a
// pre-push hook, a second push with the same approval is refused and its hook
// never runs.
func TestPushConcurrentApprovalPushesOnce(t *testing.T) {
	f := newPushFixture(t, "")
	dir := t.TempDir()
	started, release, runs := filepath.Join(dir, "started"), filepath.Join(dir, "release"), filepath.Join(dir, "runs")
	hook := "#!/bin/sh\necho x >> " + filepath.ToSlash(runs) + "\ntouch " + filepath.ToSlash(started) + "\nwhile [ ! -f " + filepath.ToSlash(release) + " ]; do sleep 0.05; done\n"
	if err := os.WriteFile(filepath.Join(f.repo, ".git", "hooks", "pre-push"), []byte(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Opts{})
	id := f.approve(t, "user", "push "+f.head)

	done := make(chan error, 1)
	go func() { _, err := a.Push(f.repo, id); done <- err }()
	// The bound only has to outlast a slow git push on a busy machine; a
	// passing run leaves the loop as soon as the hook starts.
	deadline := time.Now().Add(pushHookBound)
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			goroutineDump(t)
			t.Fatalf("the first push never reached its hook within %s", pushHookBound)
		}
		time.Sleep(25 * time.Millisecond)
	}
	_, err := a.Push(f.repo, id)
	if err == nil || !strings.Contains(err.Error(), "already used") {
		t.Errorf("second Push error = %v, want already used", err)
	}
	if err := os.WriteFile(release, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("first Push: %v", err)
	}
	if data, _ := os.ReadFile(runs); strings.Count(string(data), "x") != 1 {
		t.Errorf("the hook ran %q times, want once", string(data))
	}
	if got := f.remoteHead(t); got != f.head {
		t.Errorf("remote main = %s, want %s", got, f.head)
	}
}

// TestPushExplicitRefspecIgnoresPushConfig: a remote.<name>.push mapping to
// another branch name does not move the destination; nothing else is created.
func TestPushExplicitRefspecIgnoresPushConfig(t *testing.T) {
	f := newPushFixture(t, "")
	pushGit(t, f.repo, "config", "remote.origin.push", "refs/heads/*:refs/heads/other-*")
	pushGit(t, f.repo, "config", "push.default", "nothing")
	id := f.approve(t, "user", "push "+f.head)
	if _, err := app.New(app.Opts{}).Push(f.repo, id); err != nil {
		t.Fatalf("Push: %v", err)
	}
	if got := f.remoteHead(t); got != f.head {
		t.Errorf("remote main = %s, want %s", got, f.head)
	}
	if refs := pushGit(t, f.remote, "for-each-ref", "--format=%(refname)"); refs != "refs/heads/main" {
		t.Errorf("remote refs = %q, want only refs/heads/main", refs)
	}
}

// TestPushLedgerFailureAfterSuccessfulPush: the push reached the remote but
// the ledger cannot record it; the error says so and the approval stays pending.
func TestPushLedgerFailureAfterSuccessfulPush(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 not installed")
	}
	f := newPushFixture(t, "")
	id := f.approve(t, "user", "push "+f.head)
	// The pre-push hook makes every push update in the ledger abort.
	db := filepath.Join(f.repo, ".anjir2", "ledger.db")
	hook := "#!/bin/sh\nsqlite3 '" + db + "' \"CREATE TRIGGER block_finish BEFORE UPDATE ON pushes BEGIN SELECT RAISE(ABORT, 'ledger closed'); END;\"\n"
	if err := os.WriteFile(filepath.Join(f.repo, ".git", "hooks", "pre-push"), []byte(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := app.New(app.Opts{}).Push(f.repo, id)
	want := "push: pushed " + f.head[:7] + " to origin/main, but not recorded in the ledger (approval D-" + strconv.FormatInt(id, 10) + " stays pending): "
	if err == nil || !strings.HasPrefix(err.Error(), want) || !strings.Contains(err.Error(), "ledger closed") {
		t.Fatalf("Push error = %v, want prefix %q and the ledger error", err, want)
	}
	if got := f.remoteHead(t); got != f.head {
		t.Errorf("remote main = %s, want %s", got, f.head)
	}
	if rows := f.pushes(t); len(rows) != 1 || rows[0].State != ledger.PushPending {
		t.Errorf("ledger rows = %+v, want one pending row", rows)
	}
}

// approvalNulls counts the push rows whose approval column is NULL, and all.
func (f pushFixture) approvalNulls(t *testing.T) (nulls, total int) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(f.repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.QueryRow(`SELECT COALESCE(SUM(approval IS NULL), 0), COUNT(*) FROM pushes`).Scan(&nulls, &total); err != nil {
		t.Fatal(err)
	}
	return nulls, total
}

// TestPushNoApprovalLands: a flagless push reaches the bare remote and writes
// an ok row with a NULL approval; a second one with nothing new is fine too.
func TestPushNoApprovalLands(t *testing.T) {
	f := newPushFixture(t, "")
	res, err := app.New(app.Opts{}).PushNoApproval(f.repo)
	if err != nil {
		t.Fatalf("PushNoApproval: %v", err)
	}
	if res.SHA != f.head || res.Remote != "origin" || res.Branch != "main" || res.Approval != 0 {
		t.Errorf("result = %+v", res)
	}
	if got := f.remoteHead(t); got != f.head {
		t.Errorf("remote main = %s, want %s", got, f.head)
	}
	rows := f.pushes(t)
	if len(rows) != 1 || rows[0].State != ledger.PushOK || rows[0].SHA != f.head || rows[0].Remote != "origin" || rows[0].Branch != "main" || rows[0].Time.IsZero() || rows[0].Approval != 0 {
		t.Fatalf("rows = %+v", rows)
	}
	if nulls, total := f.approvalNulls(t); nulls != 1 || total != 1 {
		t.Errorf("rows with NULL approval = %d of %d, want 1 of 1", nulls, total)
	}
}

// TestPushNoApprovalRefusals: a dirty tree, another branch, a linked worktree
// and a non-fast-forward are refused and no ok row is written.
func TestPushNoApprovalRefusals(t *testing.T) {
	f := newPushFixture(t, "")
	a := app.New(app.Opts{})
	okRows := func() int {
		n := 0
		for _, r := range f.pushes(t) {
			if r.State == ledger.PushOK {
				n++
			}
		}
		return n
	}

	if err := os.WriteFile(filepath.Join(f.repo, "dirty.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := a.PushNoApproval(f.repo); err == nil || !strings.Contains(err.Error(), "uncommitted") {
		t.Errorf("dirty tree: error = %v", err)
	}
	if err := os.Remove(filepath.Join(f.repo, "dirty.txt")); err != nil {
		t.Fatal(err)
	}

	linked := filepath.Join(filepath.Dir(f.repo), "linked")
	pushGit(t, f.repo, "worktree", "add", "-b", "side", linked)
	if _, err := a.PushNoApproval(linked); err == nil || !strings.Contains(err.Error(), "main worktree") {
		t.Errorf("linked worktree: error = %v", err)
	}

	pushGit(t, f.repo, "checkout", "-b", "feature")
	if _, err := a.PushNoApproval(f.repo); err == nil || !strings.Contains(err.Error(), "not on the base branch") {
		t.Errorf("other branch: error = %v", err)
	}
	pushGit(t, f.repo, "checkout", "main")

	// Make the remote diverge: a commit pushed from a second clone.
	other := filepath.Join(filepath.Dir(f.repo), "other")
	pushGit(t, filepath.Dir(f.repo), "clone", "-b", "main", f.remote, other)
	pushGit(t, other, "config", "user.name", "Test")
	pushGit(t, other, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(other, "x.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	pushGit(t, other, "add", "-A")
	pushGit(t, other, "commit", "-m", "diverge")
	pushGit(t, other, "push", "origin", "main")
	diverged := f.remoteHead(t)
	if _, err := a.PushNoApproval(f.repo); err == nil {
		t.Error("non-fast-forward was pushed")
	}
	if got := f.remoteHead(t); got != diverged {
		t.Errorf("remote moved to %s", got)
	}
	if n := okRows(); n != 0 {
		t.Errorf("%d ok rows after refusals, want 0", n)
	}
}

// TestPushesListsApprovedAndFree: Pushes reads both kinds, oldest first, and
// returns none and creates no ledger in a repository that has none.
func TestPushesListsApprovedAndFree(t *testing.T) {
	f := newPushFixture(t, "")
	a := app.New(app.Opts{})
	if rows, err := a.Pushes(f.repo); err != nil || rows == nil || len(rows) != 0 {
		t.Fatalf("Pushes without ledger = %v, %v, want an empty list", rows, err)
	}
	if _, err := os.Stat(filepath.Join(f.repo, ".anjir2", "ledger.db")); err == nil {
		t.Fatal("Pushes created the ledger file")
	}
	id := f.approve(t, "user", "push "+f.head)
	if _, err := a.Push(f.repo, id); err != nil {
		t.Fatal(err)
	}
	if _, err := a.PushNoApproval(f.repo); err != nil {
		t.Fatal(err)
	}
	rows, err := a.Pushes(f.repo)
	if err != nil || len(rows) != 2 || rows[0].Approval != id || rows[1].Approval != 0 {
		t.Fatalf("Pushes = %+v, %v", rows, err)
	}
}

// TestPushesEmptyAndOldLedger: an empty current ledger and a ledger without
// the pushes table both list no pushes, and listing changes neither file.
func TestPushesEmptyAndOldLedger(t *testing.T) {
	a := app.New(app.Opts{})
	f := newPushFixture(t, "")
	l, err := ledger.Open(filepath.Join(f.repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	l.Close()
	if rows, err := a.Pushes(f.repo); err != nil || len(rows) != 0 {
		t.Errorf("empty ledger: %v, %v", rows, err)
	}

	old := newPushFixture(t, "")
	path := filepath.Join(old.repo, ".anjir2", "ledger.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE decisions (id INTEGER PRIMARY KEY, time TEXT, question TEXT, answer TEXT, decided_by TEXT, why TEXT); PRAGMA user_version=5`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if rows, err := a.Pushes(old.repo); err != nil || len(rows) != 0 {
		t.Errorf("ledger without pushes table: %v, %v", rows, err)
	}
	db, err = sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var v int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil || v != 5 {
		t.Errorf("user_version = %d, %v; listing migrated the ledger", v, err)
	}
}

// TestPushRefusesDelegateApproval: a delegate is not the user, so a push
// approval written by delegate is refused with the user's-answer text.
func TestPushRefusesDelegateApproval(t *testing.T) {
	f := newPushFixture(t, "")
	before := f.remoteHead(t)
	id := f.approve(t, "delegate", "push "+f.head)
	_, err := app.New(app.Opts{}).Push(f.repo, id)
	if err == nil || !strings.Contains(err.Error(), "a push needs the user's own answer") {
		t.Fatalf("Push error = %v, want the user's-own-answer refusal", err)
	}
	if got := f.remoteHead(t); got != before {
		t.Errorf("remote main moved to %s", got)
	}
}

// addGate records one gate row for the fixture's head.
func (f pushFixture) addGate(t *testing.T, status string, pid int) {
	t.Helper()
	l, err := ledger.Open(filepath.Join(f.repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if pid == 0 {
		pid = 1
	}
	id, err := l.StartGate(f.head, pid)
	if err != nil {
		t.Fatal(err)
	}
	if status != ledger.GateRunning {
		if err := l.EndGate(id, status, ""); err != nil {
			t.Fatal(err)
		}
	}
}

// TestPushNamesGate: push prints one gate line on stderr for each state of the
// newest gate row of the head.
func TestPushNamesGate(t *testing.T) {
	tests := []struct {
		name   string
		status string
		pid    int
		alive  bool
		want   string
	}{
		{name: "none", want: "gate: none for "},
		{name: "pass", status: ledger.GatePass, want: "gate: pass "},
		{name: "fail", status: ledger.GateFail, want: "gate: FAIL "},
		{name: "running", status: ledger.GateRunning, pid: 777, alive: true, want: "gate: running "},
		{name: "lost", status: ledger.GateRunning, pid: 777, alive: false, want: "gate: lost "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newPushFixture(t, "")
			if tt.status != "" {
				f.addGate(t, tt.status, tt.pid)
			}
			var stderr bytes.Buffer
			a := app.New(app.Opts{Stderr: &stderr, Alive: func(int) bool { return tt.alive }})
			if _, err := a.PushNoApproval(f.repo); err != nil {
				t.Fatalf("PushNoApproval: %v", err)
			}
			if got, want := stderr.String(), tt.want+f.head[:7]+"\n"; got != want {
				t.Errorf("stderr = %q, want %q", got, want)
			}
		})
	}
}

// TestPushRefusesWhenGateRequired: with required = true a gate that is not
// pass refuses the push before any push row is written.
func TestPushRefusesWhenGateRequired(t *testing.T) {
	f := newPushFixture(t, "\n[gate]\nrequired = true\n")
	f.addGate(t, ledger.GateFail, 0)
	var stderr bytes.Buffer
	a := app.New(app.Opts{Stderr: &stderr})
	_, err := a.PushNoApproval(f.repo)
	if err == nil || !strings.Contains(err.Error(), "push: gate of "+f.head[:7]+" is fail; [gate] required is true") {
		t.Fatalf("PushNoApproval = %v, want the required-gate refusal", err)
	}
	if pushes := f.pushes(t); len(pushes) != 0 {
		t.Errorf("pushes = %+v, want none for a refused push", pushes)
	}
	if got := stderr.String(); got != "gate: FAIL "+f.head[:7]+"\n" {
		t.Errorf("stderr = %q, want the FAIL line", got)
	}
}

// TestPushGoesOnWhenNotRequired: required = false leaves push unchanged even
// when the gate failed.
func TestPushGoesOnWhenNotRequired(t *testing.T) {
	f := newPushFixture(t, "\n[gate]\nrequired = false\n")
	f.addGate(t, ledger.GateFail, 0)
	var stderr bytes.Buffer
	a := app.New(app.Opts{Stderr: &stderr})
	res, err := a.PushNoApproval(f.repo)
	if err != nil {
		t.Fatalf("PushNoApproval: %v", err)
	}
	if res.SHA != f.head {
		t.Errorf("pushed %s, want %s", res.SHA, f.head)
	}
	if pushes := f.pushes(t); len(pushes) != 1 || pushes[0].SHA != f.head {
		t.Errorf("pushes = %+v, want the one free push", pushes)
	}
	if got := stderr.String(); got != "gate: FAIL "+f.head[:7]+"\n" {
		t.Errorf("stderr = %q, want the FAIL line", got)
	}
}

// TestPushRefusesInApplyMode: with [land] mode = "apply" a free push and an
// approved one both refuse with one line before the gate line, the ledger or
// git; the repository's own tool pushes in that mode.
func TestPushRefusesInApplyMode(t *testing.T) {
	const refusal = "push: land mode apply: the repo's own tool pushes"
	tests := []struct {
		name         string
		withApproval bool
	}{
		{name: "no approval"},
		{name: "approval", withApproval: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newPushFixture(t, "\n[land]\nmode = \"apply\"\n")
			before := f.remoteHead(t)
			var stderr bytes.Buffer
			a := app.New(app.Opts{Stderr: &stderr})
			var err error
			if tt.withApproval {
				id := f.approve(t, "user", "push "+f.head)
				_, err = a.Push(f.repo, id)
			} else {
				_, err = a.PushNoApproval(f.repo)
			}
			if err == nil || err.Error() != refusal {
				t.Fatalf("push = %v, want %q", err, refusal)
			}
			if pushes := f.pushes(t); len(pushes) != 0 {
				t.Errorf("pushes = %+v, want none for a refused push", pushes)
			}
			if got := stderr.String(); got != "" {
				t.Errorf("stderr = %q, want empty: no gate line before the refusal", got)
			}
			if got := f.remoteHead(t); got != before {
				t.Errorf("remote main moved to %s", got)
			}
		})
	}
}

// TestPushLandsInSquashMode: an explicit [land] mode = "squash" pushes as
// today.
func TestPushLandsInSquashMode(t *testing.T) {
	f := newPushFixture(t, "\n[land]\nmode = \"squash\"\n")
	var stderr bytes.Buffer
	res, err := app.New(app.Opts{Stderr: &stderr}).PushNoApproval(f.repo)
	if err != nil {
		t.Fatalf("PushNoApproval: %v", err)
	}
	if res.SHA != f.head {
		t.Errorf("pushed %s, want %s", res.SHA, f.head)
	}
	if got := f.remoteHead(t); got != f.head {
		t.Errorf("remote main = %s, want %s", got, f.head)
	}
	if pushes := f.pushes(t); len(pushes) != 1 || pushes[0].SHA != f.head {
		t.Errorf("pushes = %+v, want the one free push", pushes)
	}
	if got, want := stderr.String(), "gate: none for "+f.head[:7]+"\n"; got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
}
