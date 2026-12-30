package app_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// deadPID is a pid that no process holds, as in the lock's own tests
// (internal/briefwrite/internal/lock/lock_test.go).
const deadPID = 1 << 30

// briefTaskFixture is a repository whose ledger holds T-1 with status and one
// running run, stored as a brief-writing call whose output holds "the brief\n".
// A non-empty lockBody is written to the output's lock.
func briefTaskFixture(t *testing.T, status, lockBody string) (string, *ledger.Ledger, string) {
	t.Helper()
	repo, l := cleanFixture(t, status)
	out := filepath.Join(t.TempDir(), "out.md")
	if err := os.WriteFile(out, []byte("the brief\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stored := fmt.Sprintf(`{"kind":"brief-write","mode":"new","from":"/x/note.md","out":%q}`, out)
	if err := l.SetTaskRequest("T-1", stored, ""); err != nil {
		t.Fatal(err)
	}
	if lockBody != "" {
		if err := os.WriteFile(out+".brief-write.lock", []byte(lockBody), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return repo, l, out
}

// TestBriefTaskRefusesContinueAndResume: continue, its dry run and resume
// refuse a brief-writing task by its stored kind with one text, which names a
// new call and the close, and change no status and record no event.
func TestBriefTaskRefusesContinueAndResume(t *testing.T) {
	const want = `brief write: T-1 is a brief-writing task; there is no resume or continue for it: start a new call with anjir2 brief write, and close this task with anjir2 close T-1 "<reason>"`
	for _, status := range []string{"stopped", "working"} {
		for _, call := range []string{"continue", "continue --dry-run", "resume"} {
			t.Run(status+" "+call, func(t *testing.T) {
				repo, l, _ := briefTaskFixture(t, status, "")
				before, err := l.Events("T-1")
				if err != nil {
					t.Fatal(err)
				}
				a := app.New(app.Opts{HerdrBin: noRealHerdr})
				switch call {
				case "resume":
					_, err = a.Resume(context.Background(), repo, "T-1")
				default:
					err = a.Continue(context.Background(), repo, "T-1", call != "continue", flow.Lane{}, io.Discard)
				}
				if err == nil || err.Error() != want {
					t.Fatalf("%s error = %v, want %q", call, err, want)
				}
				task, err := l.Task("T-1")
				after, eerr := l.Events("T-1")
				if err != nil || eerr != nil || task.Status != status || len(after) != len(before) {
					t.Fatalf("task %+v (%v), events %d -> %d (%v); want %s and no new event", task, err, len(before), len(after), eerr, status)
				}
			})
		}
	}
}

// TestCloseBriefTaskLeftWorking: anjir2 close closes a brief-writing task a
// dead client left working, and keeps its output; a live owner of the output's
// lock refuses the close with the busy text and changes nothing, for a working
// and an open task; a blank reason is refused before anything changes; a
// working task that is not a brief-writing one is refused as before.
func TestCloseBriefTaskLeftWorking(t *testing.T) {
	testenv.TempDir(t)
	t.Run("dead client", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("proc_other.go: off Unix the lock counts every positive pid alive")
		}
		repo, l, out := briefTaskFixture(t, "working", fmt.Sprintf("%d T-1\n", deadPID))
		if err := app.New(app.Opts{}).Close(repo, "T-1", "client died"); err != nil {
			t.Fatalf("Close: %v", err)
		}
		task, err := l.Task("T-1")
		runs, rerr := l.Runs("T-1")
		if err != nil || rerr != nil || task.Status != "closed" || len(runs) != 1 || runs[0].Status != "stopped" {
			t.Fatalf("task %+v (%v), runs %+v (%v); want closed and the run stopped", task, err, runs, rerr)
		}
		if got, err := os.ReadFile(out); err != nil || string(got) != "the brief\n" {
			t.Fatalf("output = %q (%v), want it kept", got, err)
		}
	})
	for _, status := range []string{"working", "open"} {
		t.Run(status+", live client", func(t *testing.T) {
			repo, l, out := briefTaskFixture(t, status, fmt.Sprintf("%d T-1\n", os.Getpid()))
			err := app.New(app.Opts{}).Close(repo, "T-1", "client died")
			want := fmt.Sprintf("brief write: another call is writing %s (lock %s.brief-write.lock held by pid %d)", out, out, os.Getpid())
			if err == nil || err.Error() != want {
				t.Fatalf("Close error = %v, want %q", err, want)
			}
			if task, err := l.Task("T-1"); err != nil || task.Status != status {
				t.Fatalf("task %+v (%v), want %s", task, err, status)
			}
		})
	}
	t.Run("blank reason", func(t *testing.T) {
		repo, l, _ := briefTaskFixture(t, "working", "")
		if err := app.New(app.Opts{}).Close(repo, "T-1", "  "); err == nil || err.Error() != "close: reason is empty" {
			t.Fatalf("Close error = %v, want close: reason is empty", err)
		}
		if task, err := l.Task("T-1"); err != nil || task.Status != "working" {
			t.Fatalf("task %+v (%v), want working", task, err)
		}
	})
	t.Run("not a brief task", func(t *testing.T) {
		repo, _ := cleanFixture(t, "working")
		err := app.New(app.Opts{}).Close(repo, "T-1", "client died")
		if want := `close: cannot close task with status "working"`; err == nil || err.Error() != want {
			t.Fatalf("Close error = %v, want %q", err, want)
		}
	})
}
