package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/briefwrite"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestDetachBrief: the child is brief write without --detach, with the
// request's paths in the equals form, started in the caller's working folder.
// A child that registers a new task with its pid prints the task id on stdout
// and the log and the writes line on stderr; an older task with the same pid
// does not count. A child that exits before it registers returns its code.
// The repository has no git identity: a brief-writing call commits nothing.
// The starter does the child's work before it returns, so the first poll
// already sees the outcome and no row races a timer.
func TestDetachBrief(t *testing.T) {
	for _, tc := range []struct {
		name     string
		req      briefwrite.Request
		argv     []string
		register bool
	}{
		{"new", briefwrite.Request{Mode: briefwrite.ModeNew, From: "note.md", Out: "--out.md", Detach: true},
			[]string{"brief", "write", "--from=note.md", "--out=--out.md"}, true},
		{"fix", briefwrite.Request{Mode: briefwrite.ModeFix, Fix: "D-7", Brief: "b.md", Out: "b.md", Detach: true},
			[]string{"brief", "write", "--fix=D-7", "--brief=b.md", "--out=b.md"}, true},
		{"exits first", briefwrite.Request{Mode: briefwrite.ModeNew, From: "note.md", Out: "out.md", Detach: true},
			[]string{"brief", "write", "--from=note.md", "--out=out.md"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := applyTestRepo(t)
			noGitIdentity(t, repo)
			caller := t.TempDir()
			t.Chdir(caller)
			l := detachLedger(t, repo)
			detachTask(t, l, 4242)
			l.Close()
			child := newFakeChild(4242)
			var want string
			starter := &syncStarter{child: child, work: func(spec StartSpec) {
				appendLog(t, spec.Log, "starting\n")
				if !tc.register {
					child.finish(3)
					return
				}
				id, err := registerTask(repo, "brief write: note.md", child.pid)
				if err != nil {
					t.Errorf("registerTask: %v", err)
				}
				want = id
			}}
			a := New(Opts{DetachStarter: starter, DetachWait: detachTestWait, DetachPoll: 5 * time.Millisecond})

			var stdout, stderr bytes.Buffer
			err := a.DetachBrief(context.Background(), repo, tc.req, &stdout, &stderr)
			if got := starter.spec.Argv; starter.starts != 1 || len(got) == 0 || !slices.Equal(got[1:], tc.argv) || starter.spec.Dir != caller {
				t.Fatalf("starts %d, argv %q in %q; want one start of %q in %q", starter.starts, got, starter.spec.Dir, tc.argv, caller)
			}
			if !tc.register {
				var exit *ChildExitError
				if !errors.As(err, &exit) || exit.Code != 3 || stdout.Len() != 0 || stderr.String() != "starting\n" {
					t.Fatalf("err %v, stdout %q, stderr %q; want exit code 3, nothing and the log", err, stdout.String(), stderr.String())
				}
				return
			}
			if err != nil {
				t.Fatalf("DetachBrief: %v", err)
			}
			if stdout.String() != want+"\n" {
				t.Errorf("stdout = %q, want %q", stdout.String(), want+"\n")
			}
			if line := "anjir2: " + want + " writes detached; log " + starter.spec.Log + "\n"; stderr.String() != "starting\n"+line {
				t.Errorf("stderr = %q, want the log then %q", stderr.String(), line)
			}
			if strings.Contains(strings.Join(starter.spec.Argv, " "), "detach") {
				t.Errorf("child argv %q carries --detach", starter.spec.Argv)
			}
		})
	}
}

// syncStarter records the start and runs work, the child's own work, before
// it returns its child.
type syncStarter struct {
	spec   StartSpec
	starts int
	child  *fakeDetachedChild
	work   func(spec StartSpec)
}

func (f *syncStarter) StartDetached(spec StartSpec) (DetachedChild, error) {
	f.spec = spec
	f.starts++
	f.work(spec)
	return f.child, nil
}

// noGitIdentity leaves repo with no identity git may use, as the app_test
// package's dropGitIdentity does, and fails the test if one is still found.
func noGitIdentity(t *testing.T, repo string) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	gateGit(t, repo, "config", "--unset", "user.email")
	gateGit(t, repo, "config", "--unset", "user.name")
	gateGit(t, repo, "config", "user.useConfigOnly", "true")
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL", "EMAIL"} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	if err := checkGitIdentity(repo); err == nil {
		t.Fatal("git still finds an identity")
	}
}
