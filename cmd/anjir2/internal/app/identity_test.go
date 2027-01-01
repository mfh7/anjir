package app_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// identityEnv lists the variables that give git an identity without config.
var identityEnv = []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL", "EMAIL", "GIT_AUTHOR_DATE", "GIT_COMMITTER_DATE"}

// dropGitIdentity leaves repo with no identity git may use: no user.name or
// user.email in any config, user.useConfigOnly so git does not guess one from
// the account and host, and none of identityEnv set. It fails the test when
// git still finds an author, so no case can pass by skipping.
func dropGitIdentity(t *testing.T, repo string) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git(t, repo, "config", "--unset", "user.email")
	git(t, repo, "config", "--unset", "user.name")
	git(t, repo, "config", "user.useConfigOnly", "true")
	// An empty GIT_*_EMAIL is an identity to git, so these are unset, not
	// emptied; t.Setenv restores each after the test.
	for _, k := range identityEnv {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	if !gitFails(t, repo, "var", "GIT_AUTHOR_IDENT") || !gitFails(t, repo, "var", "GIT_COMMITTER_IDENT") {
		t.Fatal("git still finds an identity after it was dropped")
	}
}

// identityRefusal fails the test unless err is the refusal for a missing
// identity that names the git config cure.
func identityRefusal(t *testing.T, what string, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s without a git identity succeeded", what)
	}
	for _, want := range []string{"has no git identity for commits", "git config user.name", "git config user.email", "--global"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%s error %q lacks %q", what, err, want)
		}
	}
}

// dirtyAfterIdentity makes repo dirty and runs: the dirty refusal comes after
// the identity check, so getting it shows the run passed that check, and no
// flow starts.
func dirtyAfterIdentity(t *testing.T, a *app.App, repo string, briefOnly bool) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, "work.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := a.Run(context.Background(), repo, flow.Request{Title: "Past identity", Prompt: "work", Harness: "pi", BriefOnly: briefOnly})
	if err == nil || !strings.Contains(err.Error(), "is not clean") {
		t.Fatalf("Run = %v, want the dirty refusal that follows the identity check", err)
	}
}

func TestRunRefusesWithoutGitIdentity(t *testing.T) {
	isolateSessions(t)
	a, _, repo := readyRepo(t)
	dropGitIdentity(t, repo)
	// The repository is dirty too: the identity refusal comes first, and a run
	// without the check stops at the dirty refusal instead of starting a flow.
	if err := os.WriteFile(filepath.Join(repo, "work.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := a.Run(context.Background(), repo, flow.Request{Title: "No identity", Prompt: "work", Harness: "pi"})
	identityRefusal(t, "Run", err)
	if tasks, err := a.List(repo); err != nil || len(tasks) != 0 {
		t.Fatalf("tasks after a refused run = %+v, %v; want none", tasks, err)
	}

	// An author from the environment and no committer: the committer check
	// refuses with the same cure.
	t.Setenv("GIT_AUTHOR_NAME", "Env Author")
	t.Setenv("GIT_AUTHOR_EMAIL", "author@example.com")
	_, err = a.Run(context.Background(), repo, flow.Request{Title: "No committer", Prompt: "work", Harness: "pi"})
	identityRefusal(t, "Run without a committer", err)
	if !strings.Contains(err.Error(), "the committer is unknown") || !strings.Contains(err.Error(), "auto-detection is disabled") {
		t.Errorf("Run without a committer: error %q does not name the committer and git's own reason", err)
	}

	// An empty name from the environment: git refuses it without its hint
	// line, and the cure still applies.
	t.Setenv("GIT_COMMITTER_NAME", "")
	t.Setenv("GIT_COMMITTER_EMAIL", "committer@example.com")
	_, err = a.Run(context.Background(), repo, flow.Request{Title: "Empty name", Prompt: "work", Harness: "pi"})
	identityRefusal(t, "Run with an empty committer name", err)
	if !strings.Contains(err.Error(), "empty ident name") {
		t.Errorf("Run with an empty committer name: error %q lacks git's own reason", err)
	}
}

func TestGitIdentityCheckOtherFailuresHaveNoCure(t *testing.T) {
	isolateSessions(t)
	a, _, repo := readyRepo(t)
	dropGitIdentity(t, repo)
	t.Setenv("GIT_AUTHOR_NAME", "Env Author")
	t.Setenv("GIT_AUTHOR_EMAIL", "author@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Env Committer")
	t.Setenv("GIT_COMMITTER_EMAIL", "committer@example.com")

	// A date git cannot read fails git var and git commit alike, but no
	// identity setting cures it: the error is git's text, without the cure.
	t.Setenv("GIT_COMMITTER_DATE", "not a date")
	_, err := a.Run(context.Background(), repo, flow.Request{Title: "Bad date", Prompt: "work", Harness: "pi"})
	if err == nil || !strings.Contains(err.Error(), "invalid date format") || strings.Contains(err.Error(), "git config user.email") {
		t.Fatalf("Run with a bad committer date = %v, want git's invalid date error without the identity cure", err)
	}

	// No git on PATH: Windows looks for a sh first, so an empty PATH gives
	// gitx.ErrNoShell; elsewhere git prints nothing and the exec error is
	// returned.
	t.Setenv("PATH", t.TempDir())
	_, err = a.Run(context.Background(), repo, flow.Request{Title: "No git", Prompt: "work", Harness: "pi"})
	if err == nil || strings.Contains(err.Error(), "git config user.email") {
		t.Fatalf("Run without git = %v, want an error without the identity cure", err)
	}
	if runtime.GOOS == "windows" {
		if !errors.Is(err, gitx.ErrNoShell) && !strings.Contains(err.Error(), "no sh found") {
			t.Fatalf("Run without git = %v, want gitx.ErrNoShell", err)
		}
	} else if !strings.Contains(err.Error(), "git var GIT_AUTHOR_IDENT") {
		t.Fatalf("Run without git = %v, want the exec error", err)
	}
}

func TestRunAcceptsGitIdentityFromEnvironment(t *testing.T) {
	isolateSessions(t)
	a, _, repo := readyRepo(t)
	dropGitIdentity(t, repo)
	t.Setenv("GIT_AUTHOR_NAME", "Env Author")
	t.Setenv("GIT_AUTHOR_EMAIL", "author@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Env Committer")
	t.Setenv("GIT_COMMITTER_EMAIL", "committer@example.com")
	dirtyAfterIdentity(t, a, repo, false)
}

func TestBriefOnlyRunSkipsGitIdentity(t *testing.T) {
	isolateSessions(t)
	a, _, repo := readyRepo(t)
	dropGitIdentity(t, repo)
	dirtyAfterIdentity(t, a, repo, true)
}

func TestContinueAndResumeRefuseWithoutGitIdentity(t *testing.T) {
	isolateSessions(t)
	a, _, repo := readyRepo(t)
	dropGitIdentity(t, repo)

	// The check runs before the task is looked up, so an unknown id shows it.
	var out bytes.Buffer
	identityRefusal(t, "Continue", a.Continue(context.Background(), repo, "T-999", false, flow.Lane{}, &out))
	_, err := a.Resume(context.Background(), repo, "T-999")
	identityRefusal(t, "Resume", err)

	// A dry-run continue writes nothing, so it is not refused for the identity.
	err = a.Continue(context.Background(), repo, "T-999", true, flow.Lane{}, &out)
	if err == nil || strings.Contains(err.Error(), "has no git identity") {
		t.Fatalf("dry-run Continue = %v, want the unknown-task error, not the identity refusal", err)
	}
}

// refusingStarter fails the test's expectation by counting starts and
// starting nothing.
type refusingStarter struct{ starts int }

var errNoStart = errors.New("test starter: no child")

func (s *refusingStarter) StartDetached(app.StartSpec) (app.DetachedChild, error) {
	s.starts++
	return nil, errNoStart
}

func TestDetachRefusesWithoutGitIdentity(t *testing.T) {
	isolateSessions(t)
	_, _, repo := readyRepo(t)
	dropGitIdentity(t, repo)
	starter := &refusingStarter{}
	a := app.New(app.Opts{DetachStarter: starter})
	var stdout, stderr bytes.Buffer

	// The parent refuses before it opens the ledger or starts a child.
	identityRefusal(t, "DetachRun", a.DetachRun(context.Background(), repo, []string{"run", "--", "work"}, &stdout, &stderr))
	identityRefusal(t, "DetachContinue", a.DetachContinue(context.Background(), repo, "T-999", []string{"continue", "--", "T-999"}, &stdout, &stderr))
	if starter.starts != 0 {
		t.Fatalf("a child started %d times without a git identity", starter.starts)
	}

	// A detached brief-only run is not refused for the identity: it reaches the starter.
	err := a.DetachRun(context.Background(), repo, []string{"run", "--brief-only=true", "--", "work"}, &stdout, &stderr)
	if !errors.Is(err, errNoStart) || starter.starts != 1 {
		t.Fatalf("detached brief-only run = %v after %d starts, want the starter's error after one start", err, starter.starts)
	}
}
