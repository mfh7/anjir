package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// detachTestWait bounds DetachRun's wait for the fake child to register or exit
// and waitRegistration's wait for its report. Both end as soon as that happens,
// so only a failing test waits this long. A busy machine can need far more than
// the usual second to register a task.
const detachTestWait = 60 * time.Second

// fakeDetachStarter records the start and answers with its child instead of
// running a process; afterStart is the child's own work, run in a goroutine.
type fakeDetachStarter struct {
	spec       StartSpec
	starts     int
	child      *fakeDetachedChild
	err        error
	afterStart func(spec StartSpec)
}

func (f *fakeDetachStarter) StartDetached(spec StartSpec) (DetachedChild, error) {
	f.spec = spec
	f.starts++
	if f.afterStart != nil {
		go f.afterStart(spec)
	}
	if f.err != nil {
		return nil, f.err
	}
	return f.child, nil
}

// fakeDetachedChild is a child a test drives. The fields are set before done
// is closed, so a reader of Done sees them.
type fakeDetachedChild struct {
	pid  int
	done chan struct{}
	code int
}

func newFakeChild(pid int) *fakeDetachedChild {
	return &fakeDetachedChild{pid: pid, done: make(chan struct{})}
}

func (c *fakeDetachedChild) Pid() int              { return c.pid }
func (c *fakeDetachedChild) Done() <-chan struct{} { return c.done }
func (c *fakeDetachedChild) ExitCode() int         { return c.code }

// finish ends the child with code.
func (c *fakeDetachedChild) finish(code int) {
	c.code = code
	close(c.done)
}

// registration is what the fake child's goroutine reports to the test.
type registration struct {
	id  string
	err error
}

// registerTask makes a new task and gives it pid: the two writes flow.Run does
// before its agent starts.
func registerTask(repo, title string, pid int) (string, error) {
	l, err := ledgerFor(repo)
	if err != nil {
		return "", err
	}
	defer l.Close()
	id, err := l.NewTask(title, "one-shot", "")
	if err != nil {
		return "", err
	}
	if pid > 0 {
		if err := l.SetClientPID(id, pid); err != nil {
			return "", err
		}
	}
	return id, nil
}

// appendLog writes one line to the child's log the way the child would.
func appendLog(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Errorf("open log: %v", err)
		return
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Errorf("write log: %v", err)
	}
}

// detachLedger opens the repository's ledger for the test.
func detachLedger(t *testing.T, repo string) *ledger.Ledger {
	t.Helper()
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	return l
}

// detachTask makes one task and, when pid is positive, records it as the
// client pid.
func detachTask(t *testing.T, l *ledger.Ledger, pid int) string {
	t.Helper()
	id, err := l.NewTask("old", "one-shot", "")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if pid > 0 {
		if err := l.SetClientPID(id, pid); err != nil {
			t.Fatalf("SetClientPID: %v", err)
		}
	}
	return id
}

// registrationState samples ch without waiting: it names what the fake child
// has reported so far, for the message of a DetachRun that failed.
func registrationState(ch <-chan registration) string {
	select {
	case got := <-ch:
		return fmt.Sprintf("the child registered %q, error %v", got.id, got.err)
	default:
		return "the child reported nothing"
	}
}

// TestRegistrationState: the message names the child's error, its task, or that
// no report has arrived.
func TestRegistrationState(t *testing.T) {
	for _, tc := range []struct {
		name   string
		report *registration
		want   string
	}{
		{"error", &registration{err: errors.New("database is locked")}, `the child registered "", error database is locked`},
		{"registered", &registration{id: "T-2"}, `the child registered "T-2", error <nil>`},
		{"no report", nil, "the child reported nothing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ch := make(chan registration, 1)
			if tc.report != nil {
				ch <- *tc.report
			}
			if got := registrationState(ch); got != tc.want {
				t.Errorf("registrationState = %q, want %q", got, tc.want)
			}
		})
	}
}

// waitRegistration reads what the fake child reported.
func waitRegistration(t *testing.T, ch <-chan registration) string {
	t.Helper()
	select {
	case got := <-ch:
		if got.err != nil {
			t.Fatalf("child registration: %v", got.err)
		}
		return got.id
	case <-time.After(detachTestWait):
		t.Fatal("the fake child never reported its registration")
		return ""
	}
}

// TestDetachRunPrintsTheRegisteredID: the child registers a task with its pid;
// the parent prints that id and returns, keeping the child's log and argv.
func TestDetachRunPrintsTheRegisteredID(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("HERDR_PANE_ID", "pane-7")
	repo := applyTestRepo(t)
	child := newFakeChild(4242)
	reported := make(chan registration, 1)
	starter := &fakeDetachStarter{child: child}
	starter.afterStart = func(spec StartSpec) {
		appendLog(t, spec.Log, "starting\n")
		id, err := registerTask(repo, "detached", child.pid)
		reported <- registration{id: id, err: err}
	}
	a := New(Opts{DetachStarter: starter, DetachWait: detachTestWait, DetachPoll: 5 * time.Millisecond})
	argv := []string{"run", "--no-board=true", "--", "work"}

	var stdout, stderr bytes.Buffer
	err := a.DetachRun(context.Background(), repo, argv, &stdout, &stderr)
	if err != nil {
		t.Fatalf("DetachRun: %v; %s", err, registrationState(reported))
	}
	want := waitRegistration(t, reported)
	if got := stdout.String(); got != want+"\n" {
		t.Errorf("stdout = %q, want %q", got, want+"\n")
	}
	for _, text := range []string{
		"starting\n",
		"anjir2: " + want + " runs detached; log " + starter.spec.Log + "\n",
	} {
		if !strings.Contains(stderr.String(), text) {
			t.Errorf("stderr lacks %q:\n%s", text, stderr.String())
		}
	}
	if len(starter.spec.Argv) == 0 || starter.spec.Argv[0] == "" {
		t.Fatalf("child argv = %q, want the executable first", starter.spec.Argv)
	}
	if got := starter.spec.Argv[1:]; !slices.Equal(got, argv) {
		t.Errorf("child argv = %q, want %q", got, argv)
	}
	if starter.spec.Dir != repo {
		t.Errorf("child dir = %q, want %q", starter.spec.Dir, repo)
	}
	if !slices.Contains(starter.spec.Env, "HERDR_PANE_ID=pane-7") {
		t.Errorf("child env lacks the caller's HERDR_PANE_ID: %q", starter.spec.Env)
	}
	if !strings.HasPrefix(starter.spec.Log, filepath.Join(os.Getenv("HOME"), ".anjir2", "logs")) {
		t.Errorf("log %q is not under the user's log directory", starter.spec.Log)
	}
}

// TestDetachRunIgnoresOtherTasks: only a task that is new since the start and
// carries the child's pid registers it.
func TestDetachRunIgnoresOtherTasks(t *testing.T) {
	t.Run("an old task with the child's pid is not taken", func(t *testing.T) {
		testenv.Home(t, t.TempDir())
		repo := applyTestRepo(t)
		child := newFakeChild(4242)
		l := detachLedger(t, repo)
		for range 9 {
			detachTask(t, l, 0)
		}
		// T-9 already carries the child's pid, as a reused pid would.
		if err := l.SetClientPID("T-9", child.pid); err != nil {
			t.Fatalf("SetClientPID: %v", err)
		}
		l.Close()
		reported := make(chan registration, 1)
		starter := &fakeDetachStarter{child: child}
		starter.afterStart = func(spec StartSpec) {
			id, err := registerTask(repo, "detached", child.pid)
			reported <- registration{id: id, err: err}
		}
		a := New(Opts{DetachStarter: starter, DetachWait: detachTestWait, DetachPoll: 5 * time.Millisecond})
		var stdout, stderr bytes.Buffer
		if err := a.DetachRun(context.Background(), repo, []string{"run"}, &stdout, &stderr); err != nil {
			t.Fatalf("DetachRun: %v; %s", err, registrationState(reported))
		}
		want := waitRegistration(t, reported)
		if want != "T-10" {
			t.Fatalf("new task id = %q, want T-10", want)
		}
		if got := stdout.String(); got != "T-10\n" {
			t.Errorf("stdout = %q, want the new task, not the old one", got)
		}
	})

	t.Run("a new task with another pid is not taken", func(t *testing.T) {
		testenv.Home(t, t.TempDir())
		repo := applyTestRepo(t)
		child := newFakeChild(4242)
		reported := make(chan registration, 1)
		starter := &fakeDetachStarter{child: child}
		starter.afterStart = func(spec StartSpec) {
			if _, err := registerTask(repo, "other", child.pid+1000); err != nil {
				reported <- registration{err: err}
				return
			}
			id, err := registerTask(repo, "detached", child.pid)
			reported <- registration{id: id, err: err}
		}
		a := New(Opts{DetachStarter: starter, DetachWait: detachTestWait, DetachPoll: 5 * time.Millisecond})
		var stdout, stderr bytes.Buffer
		if err := a.DetachRun(context.Background(), repo, []string{"run"}, &stdout, &stderr); err != nil {
			t.Fatalf("DetachRun: %v; %s", err, registrationState(reported))
		}
		want := waitRegistration(t, reported)
		if want != "T-2" {
			t.Fatalf("new task id = %q, want T-2", want)
		}
		if got := stdout.String(); got != "T-2\n" {
			t.Errorf("stdout = %q, want the child's own task", got)
		}
	})
}

// TestDetachRunRefusalKeepsExitCode: a child that stops before registering
// returns its exit code, with its log on stderr and nothing on stdout.
func TestDetachRunRefusalKeepsExitCode(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		want int
	}{
		{"refusal", 2, 2},
		{"killed", -1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testenv.Home(t, t.TempDir())
			repo := applyTestRepo(t)
			child := newFakeChild(4242)
			starter := &fakeDetachStarter{child: child}
			starter.afterStart = func(spec StartSpec) {
				appendLog(t, spec.Log, "anjir2: run: no lane\n")
				child.finish(tc.code)
			}
			a := New(Opts{DetachStarter: starter, DetachWait: detachTestWait, DetachPoll: 5 * time.Millisecond})
			var stdout, stderr bytes.Buffer
			err := a.DetachRun(context.Background(), repo, []string{"run"}, &stdout, &stderr)
			var exit *ChildExitError
			if !errors.As(err, &exit) {
				t.Fatalf("DetachRun error = %v, want a ChildExitError", err)
			}
			if exit.Code != tc.want {
				t.Errorf("exit code = %d, want %d", exit.Code, tc.want)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout = %q, want nothing", stdout.String())
			}
			if !strings.Contains(stderr.String(), "anjir2: run: no lane") {
				t.Errorf("stderr = %q, want the child's log", stderr.String())
			}
		})
	}
}

// TestDetachRunRegisteredThenExited: a child that registers and exits inside
// one poll interval still counts as registered.
func TestDetachRunRegisteredThenExited(t *testing.T) {
	testenv.Home(t, t.TempDir())
	repo := applyTestRepo(t)
	child := newFakeChild(4242)
	reported := make(chan registration, 1)
	starter := &fakeDetachStarter{child: child}
	starter.afterStart = func(spec StartSpec) {
		id, err := registerTask(repo, "detached", child.pid)
		reported <- registration{id: id, err: err}
		child.finish(5)
	}
	a := New(Opts{DetachStarter: starter, DetachWait: detachTestWait, DetachPoll: 100 * time.Millisecond})
	var stdout, stderr bytes.Buffer
	if err := a.DetachRun(context.Background(), repo, []string{"run"}, &stdout, &stderr); err != nil {
		t.Fatalf("DetachRun: %v; %s", err, registrationState(reported))
	}
	want := waitRegistration(t, reported)
	if got := stdout.String(); got != want+"\n" {
		t.Errorf("stdout = %q, want %q", got, want+"\n")
	}
}

// TestDetachRunNotRegisteredInTime: a child that neither registers nor exits
// within the wait leaves an honest message, and is not killed.
func TestDetachRunNotRegisteredInTime(t *testing.T) {
	testenv.Home(t, t.TempDir())
	repo := applyTestRepo(t)
	child := newFakeChild(4242)
	starter := &fakeDetachStarter{child: child}
	starter.afterStart = func(spec StartSpec) {
		appendLog(t, spec.Log, "waiting\n")
	}
	a := New(Opts{DetachStarter: starter, DetachWait: 50 * time.Millisecond, DetachPoll: 5 * time.Millisecond})
	var stdout, stderr bytes.Buffer
	err := a.DetachRun(context.Background(), repo, []string{"run"}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "not registered after 50ms; it may still start: check anjir2 ls") {
		t.Fatalf("DetachRun error = %v, want the not-registered text", err)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want nothing", stdout.String())
	}
	if !strings.Contains(stderr.String(), "anjir2: run not registered after 50ms") {
		t.Errorf("stderr = %q, want the not-registered text", stderr.String())
	}
	if !strings.Contains(stderr.String(), "waiting\n") {
		t.Errorf("stderr = %q, want the child's log", stderr.String())
	}
	select {
	case <-child.Done():
		t.Error("the parent ended the child it started")
	default:
	}
}

// TestDetachLogPathOutsideRepo: the log stays under the user's home, never in
// the repository, and two starts in one second get two files.
func TestDetachLogPathOutsideRepo(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	repo := t.TempDir()
	first, err := detachLogPath(repo)
	if err != nil {
		t.Fatalf("detachLogPath: %v", err)
	}
	second, err := detachLogPath(repo)
	if err != nil {
		t.Fatalf("detachLogPath: %v", err)
	}
	if first == second {
		t.Errorf("both starts got the log %q, want two files", first)
	}
	dir := filepath.Join(home, ".anjir2", "logs")
	for _, path := range []string{first, second} {
		if !strings.HasPrefix(path, dir+string(filepath.Separator)) {
			t.Errorf("log %q is not under %q", path, dir)
		}
		if rel, err := filepath.Rel(repo, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Errorf("log %q is inside the repository", path)
		}
	}
}

// TestExecDetachStarterRefusesInsideATest: the real starter never starts a
// process when the guard says the process is under test, in both modes of the
// switch.
func TestExecDetachStarterRefusesInsideATest(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("ANJIR_UNDER_TEST", "")
	spec := StartSpec{Argv: []string{os.Args[0], "-test.run=^$"}, Dir: t.TempDir(), Log: filepath.Join(t.TempDir(), "log")}
	withUnderTest(t, true)
	if _, err := (ExecDetachStarter{}).StartDetached(spec); err == nil || !strings.Contains(err.Error(), "refusing to start a process") {
		t.Fatalf("StartDetached under test = %v, want the refusal", err)
	}
	// Child mode: not a test binary itself, marked by the variable.
	withUnderTest(t, false)
	t.Setenv("ANJIR_UNDER_TEST", "1")
	if _, err := (ExecDetachStarter{}).StartDetached(spec); err == nil || !strings.Contains(err.Error(), "refusing to start a process") {
		t.Fatalf("StartDetached in a child = %v, want the refusal", err)
	}
}

// TestContinueDetachPrintsTheClaimedID: the child claims the stopped task with
// its pid; the parent prints that id, the log so far and the continue line.
func TestContinueDetachPrintsTheClaimedID(t *testing.T) {
	testenv.Home(t, t.TempDir())
	repo := applyTestRepo(t)
	child := newFakeChild(4242)
	l := detachLedger(t, repo)
	id := detachTask(t, l, 999)
	l.Close()
	starter := &fakeDetachStarter{child: child}
	starter.afterStart = func(spec StartSpec) {
		appendLog(t, spec.Log, "continuing\n")
		cl, err := ledgerFor(repo)
		if err != nil {
			t.Errorf("ledgerFor: %v", err)
			return
		}
		defer cl.Close()
		if _, err := cl.ClaimClientPID(id, 999, child.pid); err != nil {
			t.Errorf("ClaimClientPID: %v", err)
		}
	}
	a := New(Opts{DetachStarter: starter, DetachWait: detachTestWait, DetachPoll: 5 * time.Millisecond})
	argv := []string{"continue", "--decision=D-9", "--", id}

	var stdout, stderr bytes.Buffer
	if err := a.DetachContinue(context.Background(), repo, id, argv, &stdout, &stderr); err != nil {
		t.Fatalf("DetachContinue: %v", err)
	}
	if got := stdout.String(); got != id+"\n" {
		t.Errorf("stdout = %q, want %q", got, id+"\n")
	}
	for _, text := range []string{
		"continuing\n",
		"anjir2: " + id + " continues detached; log " + starter.spec.Log + "\n",
	} {
		if !strings.Contains(stderr.String(), text) {
			t.Errorf("stderr lacks %q:\n%s", text, stderr.String())
		}
	}
	if got := starter.spec.Argv[1:]; !slices.Equal(got, argv) {
		t.Errorf("child argv = %q, want %q", got, argv)
	}
}

// TestContinueDetachRefusal: a child that stops before the claim returns its
// exit code, with its log on stderr and nothing on stdout.
func TestContinueDetachRefusal(t *testing.T) {
	testenv.Home(t, t.TempDir())
	repo := applyTestRepo(t)
	child := newFakeChild(4242)
	l := detachLedger(t, repo)
	id := detachTask(t, l, 999)
	l.Close()
	starter := &fakeDetachStarter{child: child}
	starter.afterStart = func(spec StartSpec) {
		appendLog(t, spec.Log, "anjir2: continue refused: nothing to continue\n")
		child.finish(1)
	}
	a := New(Opts{DetachStarter: starter, DetachWait: detachTestWait, DetachPoll: 5 * time.Millisecond})
	var stdout, stderr bytes.Buffer
	err := a.DetachContinue(context.Background(), repo, id, []string{"continue", "--", id}, &stdout, &stderr)
	var exit *ChildExitError
	if !errors.As(err, &exit) {
		t.Fatalf("DetachContinue error = %v, want a ChildExitError", err)
	}
	if exit.Code != 1 {
		t.Errorf("exit code = %d, want 1", exit.Code)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want nothing", stdout.String())
	}
	if !strings.Contains(stderr.String(), "anjir2: continue refused: nothing to continue") {
		t.Errorf("stderr = %q, want the child's log", stderr.String())
	}
}
