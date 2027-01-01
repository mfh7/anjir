package app

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/scratch"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// runBrief is brief text with one diff block that adds added.txt holding the
// line "added"; the test commands of these tests read that file.
const runBrief = "brief\n\n```diff\ndiff --git a/added.txt b/added.txt\n" +
	"new file mode 100644\n--- /dev/null\n+++ b/added.txt\n@@ -0,0 +1 @@\n+added\n```\n"

// runIdShape is the name a briefApply run gives its scratch folder, worktree,
// branch and log: the 8-hex diff hash, then the base-36 process id (at most 6
// digits) and the live-skipping base-36 run number (at most 3 digits) - the
// bounds the socket budget of briefRunId rests on (GitHub #28).
var runIdShape = regexp.MustCompile(`^b-[0-9a-f]{8}-[0-9a-z]{1,6}-[0-9a-z]{1,3}$`)

// runIdCeiling is the longest id those bounds allow: 2+8+1+6+1+3, the length
// of the all-z shape the edge test builds.
const runIdCeiling = 21

// The budget row measures the path a test socket takes under the scratch
// folder: a macOS user temp dir (measured 48 bytes here), the scratch root
// folder for a repository named like this one ("anjir2-" + RepoKey with an
// 8-hex tail: 22 bytes), the longest id, and a socket name.
const (
	nominalTmp  = "/var/folders/s5/q6tl3_k569ldtxlcp65stdvc0000gn/T"
	nominalRoot = "anjir2-anjir2-1a2b3c4d"
	nominalSock = "/test.sock"
)

// runFixture commits a base file in a fresh repository, keeps HOME in the
// test's temp space so the logs of the runs land there too, and answers with
// the project config briefApply needs for it.
func runFixture(t *testing.T, testCmd string) (string, config.Project) {
	t.Helper()
	testenv.Home(t, filepath.Join(t.TempDir(), "home"))
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	gateGit(t, repo, "init", "-b", "main")
	gateGit(t, repo, "config", "user.name", "Test")
	gateGit(t, repo, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(repo, "base.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gateGit(t, repo, "add", "base.txt")
	gateGit(t, repo, "commit", "-m", "base")
	return repo, config.Project{
		TestCmd:              testCmd,
		WorktreesDir:         filepath.Join(t.TempDir(), "wt"),
		BaseBranch:           "main",
		WorkerTimeoutMinutes: 2,
	}
}

// TestBriefApplyConcurrentRunsPass: two briefApply calls on one brief run at
// the same time and both pass. Before the fix every name was the diff hash
// alone, so one run's cleanup deleted the worktree the other was testing in
// and that run failed with a false FAIL (GitHub #28). Overlap is proven by
// the test commands themselves, not by timing: each one marks its own pid in
// a shared directory and exits 9 unless it sees a second mark within 10
// seconds (40 x 0.25s), so an ok line exists only when the two test_cmds ran
// at once, and a run whose partner never starts ends on its own. Afterwards
// the two marks name two pids and no anjir2 branch, no extra worktree and no
// scratch entry stands: each run removed only its own.
func TestBriefApplyConcurrentRunsPass(t *testing.T) {
	meet := t.TempDir()
	repo, p := runFixture(t,
		"touch '"+meet+"/'$$; n=0; while [ $n -lt 40 ] && [ $(ls '"+meet+"' | wc -l) -lt 2 ]; do n=$((n+1)); sleep 0.25; done; [ $(ls '"+meet+"' | wc -l) -ge 2 ] || exit 9; grep -qx added added.txt")
	var out [2][]briefcheck.Line
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range out {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			out[i] = briefApply(repo, []byte(runBrief), p)
		}(i)
	}
	close(start)
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(90 * time.Second):
		t.Fatal("the two concurrent briefApply runs did not finish within 90s")
	}
	for i, lines := range out {
		if len(lines) != 1 || lines[0].Tag != briefcheck.TagOK ||
			!strings.HasPrefix(lines[0].Text, "apply: the diff block applies to main and test_cmd passes (") {
			t.Errorf("run %d: apply lines = %+v, want one ok line", i, lines)
		}
	}
	if entries, err := os.ReadDir(meet); err != nil || len(entries) != 2 {
		t.Errorf("rendezvous marks = %d (%v), want the two pids the ok lines prove ran at once", len(entries), err)
	}
	if got := gateGit(t, repo, "branch", "--list", "anjir2/*"); got != "" {
		t.Errorf("branches left = %q, want none", got)
	}
	if got := gateGit(t, repo, "worktree", "list", "--porcelain"); strings.Count(got, "worktree ") != 1 {
		t.Errorf("worktree list = %q, want the checkout only", got)
	}
	if entries, err := os.ReadDir(scratch.Root(repo)); err == nil && len(entries) != 0 {
		t.Errorf("scratch root %s still holds %d folders, want none", scratch.Root(repo), len(entries))
	}
}

// TestBriefApplyNamesAFailedCleanup: a branch still checked out in a second
// worktree makes git refuse to delete it. The ok line stands and a warning
// after it names the branch and git's error, so the cause is not lost.
func TestBriefApplyNamesAFailedCleanup(t *testing.T) {
	second := filepath.Join(t.TempDir(), "second")
	repo, p := runFixture(t,
		"branch=$(git rev-parse --abbrev-ref HEAD) && git worktree add --force "+
			shQuote(second)+" \"$branch\" && grep -qx added added.txt")
	lines := briefApply(repo, []byte(runBrief), p)
	if len(lines) != 2 {
		t.Fatalf("apply lines = %+v, want the ok line and one cleanup warning", lines)
	}
	if lines[0].Tag != briefcheck.TagOK ||
		!strings.HasPrefix(lines[0].Text, "apply: the diff block applies to main and test_cmd passes (") {
		t.Errorf("first line = %+v, want the ok line unchanged", lines[0])
	}
	branch := gateGit(t, repo, "for-each-ref", "--format=%(refname:short)", "refs/heads/anjir2/")
	if branch == "" {
		t.Fatal("no anjir2 branch is left after the failed cleanup; the test proves nothing")
	}
	want := "apply: the worktree or branch " + branch + " may be left: "
	if lines[1].Tag != briefcheck.TagWarn || !strings.HasPrefix(lines[1].Text, want) ||
		len(lines[1].Text) == len(want) {
		t.Errorf("warning = %+v, want tag %s, prefix %q and git's error", lines[1], briefcheck.TagWarn, want)
	}
}

// TestBriefApplyRunNamesPerRun: two runs of one brief name two logs, each
// holding its own output; the id keeps its pinned shape and the ok budget; and
// at the edges of the number space briefRunId skips a number a live run holds
// and refuses to name itself when no number is free, so a name is never
// repeated while the run that took it is still running.
func TestBriefApplyRunNamesPerRun(t *testing.T) {
	repo, p := runFixture(t, "echo boom; exit 3")
	oneLog := func(t *testing.T) string {
		t.Helper()
		lines := briefApply(repo, []byte(runBrief), p)
		if len(lines) != 1 || lines[0].Tag != briefcheck.TagFail {
			t.Fatalf("apply lines = %+v, want one FAIL line", lines)
		}
		const open = "(output in "
		i := strings.Index(lines[0].Text, open)
		if i < 0 || !strings.HasSuffix(lines[0].Text, ")") {
			t.Fatalf("FAIL line %q names no log", lines[0].Text)
		}
		return lines[0].Text[i+len(open) : len(lines[0].Text)-1]
	}
	a, b := oneLog(t), oneLog(t)
	if a == b {
		t.Fatalf("two runs share the log %s, want one log per run", a)
	}
	id := strings.TrimSuffix(filepath.Base(a), ".log")
	if !runIdShape.MatchString(id) {
		t.Errorf("run id %q breaks b-<8 hash hex>-<pid 1-6 b36>-<run 1-3 b36>", id)
	}
	if len(id) > runIdCeiling {
		t.Errorf("run id %q is %d bytes, over the %d that briefRunId bounds", id, len(id), runIdCeiling)
	}
	if len("b-01234567-zzzzzz-zzz") != runIdCeiling {
		t.Errorf("the all-z worst shape is not %d bytes", runIdCeiling)
	}
	if os.Getpid() >= 2176782336 {
		t.Fatalf("pid %d is not under 2^31: briefRunId's six-digit pid bound breaks", os.Getpid())
	}
	if budget := len(nominalTmp) + 1 + len(nominalRoot) + 1 + runIdCeiling + len(nominalSock); budget > 104 {
		t.Errorf("worst-case socket path is %d bytes: TMPDIR %d, root %d, id %d, socket %d, over 104",
			budget, len(nominalTmp), len(nominalRoot), runIdCeiling, len(nominalSock))
	}
	if filepath.Base(b) == filepath.Base(a) {
		t.Errorf("log names equal: %s", filepath.Base(b))
	}
	for _, path := range []string{a, b} {
		if data, err := os.ReadFile(path); err != nil || string(data) != "boom\n" {
			t.Errorf("log %s = %q, %v; want its own boom line", path, data, err)
		}
	}

	// The edges of briefRunId's number space: at the wrap a number a live run
	// holds is skipped, and when every number is live a run takes no name at
	// all - refused before allocating, never a reuse of the live one.
	sum := sha256.Sum256([]byte("edge"))
	briefRunSeq.Store(0)
	n1, ok := briefRunId(sum)
	if !ok || !strings.HasSuffix(n1, "-1") {
		t.Fatalf("first edge id = %q (%v), want number 1", n1, ok)
	}
	briefRunSeq.Store(0)
	n2, ok := briefRunId(sum)
	if !ok || n2 == n1 || !strings.HasSuffix(n2, "-2") {
		t.Fatalf("wrap onto a live number gave %q (%v), want the live 1 skipped to 2", n2, ok)
	}
	for i := range briefRunWrap {
		briefRunLive[uint64(i)] = true
	}
	if id, ok := briefRunId(sum); ok {
		t.Errorf("full number space gave %q, want the refusal", id)
	}
	delete(briefRunLive, 7)
	if id, ok := briefRunId(sum); !ok || !strings.HasSuffix(id, "-7") {
		t.Errorf("one freed number gave %q (%v), want it handed back as the -7 id", id, ok)
	}
	lines := briefApply(repo, []byte(runBrief), p)
	if len(lines) != 1 || lines[0].Tag != briefcheck.TagFail ||
		!strings.HasPrefix(lines[0].Text, "apply: no free run name: all 46656 run names of this process are live brief checks") {
		t.Errorf("full space: apply lines = %+v, want the no-free-run-name FAIL", lines)
	}
	for i := range briefRunLive {
		delete(briefRunLive, i)
	}
}
