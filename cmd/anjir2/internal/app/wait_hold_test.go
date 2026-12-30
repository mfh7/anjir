package app

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// holdFixture is the shared setup of the wait-hold tests.
type holdFixture struct {
	t       *testing.T
	repo    string
	app     *App
	mu      sync.Mutex
	handles []*ledger.Ledger
	opens   int
	// fail returns the error of the n-th openReadOnly call (1-based); nil lets the real open run.
	fail func(n int) error
}

// holdRun is one hold's fake clock, fake sleep and confirm callback.
type holdRun struct {
	f           *holdFixture
	now         time.Time
	passes      int
	order       []string
	confirms    []string
	during      func(l *ledger.Ledger, pass int) error
	beforeSleep func(pass int) error
	cancelOn    int
	cancel      func()
}

// newHoldFixture builds the repository, the App, the wrapping openReadOnly and the first hold run.
func newHoldFixture(t *testing.T) (*holdFixture, *holdRun) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	repo := t.TempDir()
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	l.Close()
	waitLiveWatchdog(t, repo)
	f := &holdFixture{t: t, repo: repo, app: New(Opts{Alive: ownerAlive})}
	old := openReadOnly
	openReadOnly = f.open
	t.Cleanup(func() { openReadOnly = old })
	r := f.newRun(time.Date(2026, 11, 16, 9, 59, 45, 0, time.Local))
	return f, r
}

// newRun returns an independent fake clock and fake sleep on f's repository.
func (f *holdFixture) newRun(start time.Time) *holdRun {
	return &holdRun{f: f, now: start}
}

// addTask adds a task with status and returns its id.
func (f *holdFixture) addTask(status string) string {
	f.t.Helper()
	var id string
	withLedger(f.t, f.repo, func(l *ledger.Ledger) {
		var err error
		id, err = l.NewTask("t", "one-shot", "b")
		if err != nil {
			f.t.Fatal(err)
		}
		if status != "open" {
			if err := l.SetStatus(id, status); err != nil {
				f.t.Fatal(err)
			}
		}
	})
	return id
}

// addDecision adds an open decision and returns its id.
func (f *holdFixture) addDecision() string {
	f.t.Helper()
	var id int64
	withLedger(f.t, f.repo, func(l *ledger.Ledger) {
		var err error
		id, err = l.AddOpenDecisionOption("question", "", "")
		if err != nil {
			f.t.Fatal(err)
		}
	})
	return fmt.Sprintf("D-%d", id)
}

// open wraps the real ledger.OpenReadOnly, injects f.fail's error and keeps every handle it returned.
func (f *holdFixture) open(path string) (*ledger.Ledger, error) {
	f.mu.Lock()
	f.opens++
	n := f.opens
	fail := f.fail
	f.mu.Unlock()
	if fail != nil {
		if err := fail(n); err != nil {
			return nil, err
		}
	}
	l, err := ledger.OpenReadOnly(path)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	f.handles = append(f.handles, l)
	f.mu.Unlock()
	return l, nil
}

// clock returns the run's fake clock value.
func (r *holdRun) clock() time.Time { return r.now }

// confirm records the confirm line and that it fired before any sleep.
func (r *holdRun) confirm(line string) {
	r.order = append(r.order, "confirm")
	r.confirms = append(r.confirms, line)
}

// sleep advances the fake clock by d and counts one pass.
func (r *holdRun) sleep(ctx context.Context, d time.Duration) error {
	r.passes++
	r.order = append(r.order, "sleep")
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.beforeSleep != nil {
		if err := r.beforeSleep(r.passes); err != nil {
			return err
		}
	}
	if r.cancel != nil && r.passes == r.cancelOn {
		r.cancel()
	}
	if r.during != nil {
		l, err := ledgerFor(r.f.repo)
		if err != nil {
			return err
		}
		err = r.during(l, r.passes)
		closeErr := l.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	r.now = r.now.Add(d)
	return ctx.Err()
}

// wantHoldLine fails t when err is set or line is not want.
func wantHoldLine(t *testing.T, line string, err error, want string) {
	t.Helper()
	if err != nil || line != want {
		t.Errorf("line %q err %v, want %q", line, err, want)
	}
}

// wantPasses fails t when r ran a different number of passes than want.
func wantPasses(t *testing.T, r *holdRun, want int) {
	t.Helper()
	if r.passes != want {
		t.Errorf("passes %d, want %d", r.passes, want)
	}
}

// statusOn returns a during callback that sets task to status on the given pass.
func statusOn(pass int, task, status string) func(*ledger.Ledger, int) error {
	return func(l *ledger.Ledger, n int) error {
		if n == pass {
			return l.SetStatus(task, status)
		}
		return nil
	}
}

// parseMark returns the task id (empty for until), text and whether v parses as that mark.
func parseMark(v string, until bool) (id, text string, ok bool) {
	if until {
		_, text, ok = board.ParseWaitUntil(v)
		return "", text, ok
	}
	task, _, text, ok := board.ParseWait(v)
	return task, text, ok
}

// holdByForm runs the task or until hold of f on r.
func holdByForm(ctx context.Context, f *holdFixture, r *holdRun, until bool, arg, text string) (string, error) {
	if until {
		return f.app.WaitHoldUntil(ctx, f.repo, arg, text, r.clock, r.sleep, r.confirm)
	}
	return f.app.WaitHoldTask(ctx, f.repo, arg, text, r.clock, r.sleep, r.confirm)
}

func TestWaitHoldTaskEnds(t *testing.T) {
	cases := []struct{ from, to string }{
		{"open", "done"}, {"open", "stopped"}, {"open", "closed"},
		{"open", "ready"}, {"review", "done"},
		{"ready", "open"}, {"ready", "done"},
	}
	for _, c := range cases {
		t.Run(c.from+" to "+c.to, func(t *testing.T) {
			f, r := newHoldFixture(t)
			f.addTask(c.from)
			r.during = statusOn(1, "T-1", c.to)
			line, err := f.app.WaitHoldTask(context.Background(), f.repo, "T-1", "review it", r.clock, r.sleep, r.confirm)
			wantHoldLine(t, line, err, "wait ended: T-1 is "+c.to)
			if len(r.order) < 2 || r.order[0] != "confirm" || r.order[1] != "sleep" {
				t.Errorf("order %v, want confirm before the first sleep", r.order)
			}
			if len(r.confirms) != 1 || !strings.HasPrefix(r.confirms[0], "recorded: waiting for T-1 at ") || !strings.HasSuffix(r.confirms[0], ": review it") {
				t.Errorf("confirms %v", r.confirms)
			}
		})
	}
}

func TestWaitHoldNewerMarkDoesNotEndHold(t *testing.T) {
	f, r := newHoldFixture(t)
	f.addTask("open")
	f.addTask("open")
	r.during = func(l *ledger.Ledger, pass int) error {
		switch pass {
		case 1:
			if _, err := f.app.Wait(f.repo, "T-2", "newer mark"); err != nil {
				return err
			}
		case 2:
			return l.SetStatus("T-1", "done")
		}
		return nil
	}
	line, err := f.app.WaitHoldTask(context.Background(), f.repo, "T-1", "review it", r.clock, r.sleep, r.confirm)
	wantHoldLine(t, line, err, "wait ended: T-1 is done")
	wantPasses(t, r, 2)
}

func TestWaitHoldUntilReached(t *testing.T) {
	f, r := newHoldFixture(t)
	f.fail = func(int) error {
		t.Fatal("the until hold opened the ledger")
		return errors.New("unreachable")
	}
	line, err := f.app.WaitHoldUntil(context.Background(), f.repo, "10:00", "wait it", r.clock, r.sleep, r.confirm)
	wantHoldLine(t, line, err, "wait ended: 10:00 has come: wait it")
	wantPasses(t, r, 3)
	if len(r.order) < 2 || r.order[0] != "confirm" || r.order[1] != "sleep" {
		t.Errorf("order %v, want confirm before the first sleep", r.order)
	}
	if f.opens != 0 {
		t.Errorf("openReadOnly called %d times, want 0", f.opens)
	}
}

func TestWaitHoldRefusals(t *testing.T) {
	cases := []struct {
		name, form, arg, text string
	}{
		{"unknown ticket", "task", "T-9", "x"}, {"stopped ticket", "task", "T-2", "x"},
		{"finished ticket", "task", "T-3", "x"}, {"blank task step", "task", "T-1", "  "},
		{"blank until step", "until", "14:00", "  "}, {"bad HH:MM", "until", "25:00", "x"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, r := newHoldFixture(t)
			f.addTask("open")
			f.addTask("stopped")
			f.addTask("done")
			var wantErr error
			if c.form == "until" {
				_, wantErr = f.app.WaitUntil(f.repo, c.arg, c.text)
			} else {
				_, wantErr = f.app.Wait(f.repo, c.arg, c.text)
			}
			line, err := holdByForm(context.Background(), f, r, c.form == "until", c.arg, c.text)
			if wantErr == nil {
				t.Fatal("the plain wait accepted the input")
			}
			if err == nil || err.Error() != wantErr.Error() {
				t.Errorf("err %v, want %v", err, wantErr)
			}
			if line != "" {
				t.Errorf("line %q, want empty", line)
			}
			if r.passes != 0 || len(r.confirms) != 0 {
				t.Errorf("passes %d confirms %v, want none", r.passes, r.confirms)
			}
		})
	}
}

func TestWaitHoldReadErrors(t *testing.T) {
	cases := []struct {
		name            string
		fail            func(int) error
		endPass, passes int
		line            string
		parts           []string
	}{
		{
			"two failed reads then good",
			func(n int) error {
				if n <= 2 {
					return errors.New("read failed")
				}
				return nil
			},
			2, 2, "wait ended: T-1 is done", nil,
		},
		{
			"failures separated by a good read do not add up",
			func(n int) error {
				if (n >= 2 && n <= 9) || (n >= 11 && n <= 18) {
					return errors.New("read failed")
				}
				return nil
			},
			17, 17, "wait ended: T-1 is done", nil,
		},
		{
			"failures in a row end after 60 s",
			func(n int) error { return fmt.Errorf("boom %d", n) },
			0, 12, "", []string{"failed to read for 60 s", "boom 14"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, r := newHoldFixture(t)
			f.addTask("open")
			f.fail = c.fail
			if c.endPass != 0 {
				r.during = statusOn(c.endPass, "T-1", "done")
			}
			line, err := f.app.WaitHoldTask(context.Background(), f.repo, "T-1", "review it", r.clock, r.sleep, r.confirm)
			if c.line == "" {
				if err == nil {
					t.Fatalf("err nil, line %q", line)
				}
				if line != "" {
					t.Errorf("line %q, want empty", line)
				}
				if !strings.Contains(err.Error(), c.parts[0]) || !strings.Contains(err.Error(), c.parts[1]) || !strings.Contains(err.Error(), f.repo) {
					t.Errorf("err %v, want the 60 s window, the repository and the last error", err)
				}
			} else {
				wantHoldLine(t, line, err, c.line)
			}
			wantPasses(t, r, c.passes)
		})
	}
}

func TestWaitHoldStopsWithContext(t *testing.T) {
	cases := []struct {
		name, key     string
		until         bool
		arg, text, id string
	}{
		{"task", board.WaitKey("manager"), false, "T-1", "review it", "T-1"},
		{"until", board.WaitUntilKey("manager"), true, "10:00", "wait it", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, r := newHoldFixture(t)
			f.addTask("open")
			ctx, cancel := context.WithCancel(context.Background())
			r.cancel = cancel
			r.cancelOn = 1
			line, err := holdByForm(ctx, f, r, c.until, c.arg, c.text)
			if err == nil || err.Error() != "wait hold: stopped before the wait was over" {
				t.Errorf("err %v, want the stopped error", err)
			}
			if line != "" {
				t.Errorf("line %q, want empty", line)
			}
			wantPasses(t, r, 1)
			withLedger(t, f.repo, func(l *ledger.Ledger) {
				v, ok, err := l.Setting(c.key)
				if err != nil || !ok {
					t.Fatalf("setting: ok %v err %v", ok, err)
				}
				id, text, parsed := parseMark(v, c.until)
				if !parsed || id != c.id || text != c.text {
					t.Errorf("mark %q", v)
				}
			})
		})
	}
}

func TestWaitHoldTwoHoldsEndIndependently(t *testing.T) {
	f, r1 := newHoldFixture(t)
	f.addTask("open")
	f.addTask("open")
	r2 := f.newRun(r1.now)
	t1Done := make(chan struct{})
	type result struct {
		line string
		err  error
	}
	res1 := make(chan result, 1)
	res2 := make(chan result, 1)
	r1.during = statusOn(1, "T-1", "done")
	r2.during = func(l *ledger.Ledger, pass int) error {
		if pass == 1 {
			<-t1Done
			return nil
		}
		if pass == 2 {
			return l.SetStatus("T-2", "done")
		}
		return nil
	}
	go func() {
		line, err := f.app.WaitHoldTask(context.Background(), f.repo, "T-1", "one", r1.clock, r1.sleep, r1.confirm)
		res1 <- result{line, err}
		close(t1Done)
	}()
	go func() {
		line, err := f.app.WaitHoldTask(context.Background(), f.repo, "T-2", "two", r2.clock, r2.sleep, r2.confirm)
		res2 <- result{line, err}
	}()
	got1 := <-res1
	wantHoldLine(t, got1.line, got1.err, "wait ended: T-1 is done")
	got2 := <-res2
	wantHoldLine(t, got2.line, got2.err, "wait ended: T-2 is done")
	if r1.passes != 1 || r2.passes != 2 {
		t.Errorf("passes T-1 %d T-2 %d, want 1 and 2", r1.passes, r2.passes)
	}
}

func TestWaitHoldMarkSameAsPlainWait(t *testing.T) {
	cases := []struct {
		name, key, line string
		until           bool
		arg, text, id   string
		start           time.Time
		during          func(*ledger.Ledger, int) error
	}{
		{
			"task", board.WaitKey("manager"), "wait ended: T-1 is done", false,
			"T-1", "review it", "T-1",
			time.Date(2026, 11, 16, 9, 59, 45, 0, time.Local),
			statusOn(1, "T-1", "done"),
		},
		{
			"until", board.WaitUntilKey("manager"), "wait ended: 10:00 has come: wait it", true,
			"10:00", "wait it", "",
			time.Date(2026, 11, 16, 9, 59, 55, 0, time.Local), nil,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fA, _ := newHoldFixture(t)
			fA.addTask("open")
			fB, rB := newHoldFixture(t)
			fB.addTask("open")
			rB.now = c.start
			rB.during = c.during
			if c.until {
				if _, err := fA.app.WaitUntil(fA.repo, c.arg, c.text); err != nil {
					t.Fatal(err)
				}
			} else if _, err := fA.app.Wait(fA.repo, c.arg, c.text); err != nil {
				t.Fatal(err)
			}
			line, err := holdByForm(context.Background(), fB, rB, c.until, c.arg, c.text)
			wantHoldLine(t, line, err, c.line)
			wantPasses(t, rB, 1)
			var aVal, bVal string
			withLedger(t, fA.repo, func(l *ledger.Ledger) { aVal, _, _ = l.Setting(c.key) })
			withLedger(t, fB.repo, func(l *ledger.Ledger) { bVal, _, _ = l.Setting(c.key) })
			idA, textA, okA := parseMark(aVal, c.until)
			idB, textB, okB := parseMark(bVal, c.until)
			if !okA || !okB || idA != idB || idA != c.id || textA != textB || textA != c.text {
				t.Errorf("plain %q (%q,%q) hold %q (%q,%q)", aVal, idA, textA, bVal, idB, textB)
			}
		})
	}
}

func TestWaitHoldReopensLedger(t *testing.T) {
	f, r := newHoldFixture(t)
	f.addTask("open")
	r.beforeSleep = func(pass int) error {
		if len(f.handles) == 0 {
			t.Errorf("pass %d: no handle was kept", pass)
			return nil
		}
		newest := f.handles[len(f.handles)-1]
		if _, err := newest.Task("T-1"); err == nil {
			t.Errorf("pass %d: the handle of the last check is still open", pass)
		}
		return nil
	}
	r.during = statusOn(2, "T-1", "done")
	line, err := f.app.WaitHoldTask(context.Background(), f.repo, "T-1", "review it", r.clock, r.sleep, r.confirm)
	wantHoldLine(t, line, err, "wait ended: T-1 is done")
	wantPasses(t, r, 2)
	if f.opens != r.passes+2 {
		t.Errorf("openReadOnly called %d times, want %d (one per check plus the read before the record)", f.opens, r.passes+2)
	}
	if len(f.handles) != f.opens {
		t.Errorf("kept %d handles, want %d", len(f.handles), f.opens)
	}
}

// TestWaitHoldDecisionAnswered: an open decision's hold prints its confirm line
// before the first sleep, writes no wait mark, closes every ledger handle and
// ends with the first line of the answer.
func TestWaitHoldDecisionAnswered(t *testing.T) {
	f, r := newHoldFixture(t)
	dec := f.addDecision()
	id, err := strconv.ParseInt(strings.TrimPrefix(dec, "D-"), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	r.during = func(l *ledger.Ledger, pass int) error {
		if pass == 2 {
			return l.AnswerDecisionOption(id, "yes\nsecond line", "user", "")
		}
		return nil
	}
	line, err := f.app.WaitHoldDecision(context.Background(), f.repo, dec, "review   it", r.clock, r.sleep, r.confirm)
	wantHoldLine(t, line, err, "wait ended: "+dec+" is answered: yes")
	wantPasses(t, r, 2)
	if len(r.order) < 2 || r.order[0] != "confirm" || r.order[1] != "sleep" {
		t.Errorf("order %v, want confirm before the first sleep", r.order)
	}
	if len(r.confirms) != 1 || r.confirms[0] != "holding for "+dec+": review it" {
		t.Errorf("confirms %v", r.confirms)
	}
	for _, key := range []string{board.WaitKey("manager"), board.WaitUntilKey("manager")} {
		withLedger(t, f.repo, func(l *ledger.Ledger) {
			if v, ok, err := l.Setting(key); err != nil || ok {
				t.Errorf("setting %s = %q ok %v err %v, want absent", key, v, ok, err)
			}
		})
	}
	if len(f.handles) == 0 {
		t.Fatal("no handle was kept")
	}
	for i, h := range f.handles {
		if _, err := h.Decisions(); err == nil {
			t.Errorf("handle %d is still open", i)
		}
	}
}

// TestWaitHoldDecisionRefusals: each refusal comes before the confirm line and
// the hold loop, with the exact text.
func TestWaitHoldDecisionRefusals(t *testing.T) {
	answer := func(f *holdFixture, dec, text string) {
		f.t.Helper()
		id, err := strconv.ParseInt(strings.TrimPrefix(dec, "D-"), 10, 64)
		if err != nil {
			f.t.Fatal(err)
		}
		withLedger(f.t, f.repo, func(l *ledger.Ledger) {
			if err := l.AnswerDecisionOption(id, text, "user", ""); err != nil {
				f.t.Fatal(err)
			}
		})
	}
	cases := []struct {
		name      string
		setup     func(f *holdFixture) string
		text      string
		fail      func(int) error
		want      func(f *holdFixture, dec string) string
		wantOpens int
	}{
		{
			name:  "blank step",
			setup: func(f *holdFixture) string { return f.addDecision() },
			text:  "  ",
			want: func(*holdFixture, string) string {
				return "wait: the text is blank; say what you do when the decision is answered"
			},
			wantOpens: 0,
		},
		{
			name:  "unknown decision",
			setup: func(*holdFixture) string { return "D-9" },
			text:  "do it",
			want: func(f *holdFixture, dec string) string {
				return fmt.Sprintf("wait: unknown decision %s in the ledger of %s; run anjir2 decision ls", dec, f.repo)
			},
			wantOpens: 1,
		},
		{
			name:  "decision id overflows int64",
			setup: func(*holdFixture) string { return "D-99999999999999999999" },
			text:  "do it",
			want: func(f *holdFixture, dec string) string {
				return fmt.Sprintf("wait: unknown decision %s in the ledger of %s; run anjir2 decision ls", dec, f.repo)
			},
			wantOpens: 0,
		},
		{
			name: "answered decision",
			setup: func(f *holdFixture) string {
				dec := f.addDecision()
				answer(f, dec, "yes")
				return dec
			},
			text:      "do it",
			want:      func(f *holdFixture, dec string) string { return fmt.Sprintf("wait: %s is answered, not open", dec) },
			wantOpens: 1,
		},
		{
			name:  "read error on the first read",
			setup: func(f *holdFixture) string { return f.addDecision() },
			text:  "do it",
			fail: func(n int) error {
				if n == 1 {
					return errors.New("ledger unreadable")
				}
				return nil
			},
			want:      func(*holdFixture, string) string { return "ledger unreadable" },
			wantOpens: 1,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, r := newHoldFixture(t)
			f.fail = c.fail
			dec := c.setup(f)
			line, err := f.app.WaitHoldDecision(context.Background(), f.repo, dec, c.text, r.clock, r.sleep, r.confirm)
			want := c.want(f, dec)
			if err == nil || err.Error() != want {
				t.Errorf("err %v, want %q", err, want)
			}
			if line != "" {
				t.Errorf("line %q, want empty", line)
			}
			if r.passes != 0 || len(r.confirms) != 0 {
				t.Errorf("passes %d confirms %v, want none", r.passes, r.confirms)
			}
			if f.opens != c.wantOpens {
				t.Errorf("openReadOnly called %d times, want %d", f.opens, c.wantOpens)
			}
		})
	}
}

// TestWaitHoldDecisionReadErrors: read errors after the confirm line are
// retried, a row of them ends after 60 s, and a canceled context ends the hold
// with no end line.
func TestWaitHoldDecisionReadErrors(t *testing.T) {
	cases := []struct {
		name       string
		fail       func(int) error
		answerOn   int
		cancel     bool
		wantLine   func(dec string) string
		wantParts  func(f *holdFixture) []string
		wantPasses int
	}{
		{
			name: "two failed reads then answer",
			fail: func(n int) error {
				if n == 2 || n == 3 {
					return errors.New("read failed")
				}
				return nil
			},
			answerOn:   2,
			wantLine:   func(dec string) string { return "wait ended: " + dec + " is answered: yes" },
			wantPasses: 2,
		},
		{
			name: "failures in a row end after 60 s",
			fail: func(n int) error {
				if n == 1 {
					return nil
				}
				return fmt.Errorf("boom %d", n)
			},
			wantParts: func(f *holdFixture) []string {
				return []string{"failed to read for 60 s", "boom 14", f.repo}
			},
			wantPasses: 12,
		},
		{
			name:   "context canceled during a sleep",
			fail:   func(int) error { return nil },
			cancel: true,
			wantParts: func(*holdFixture) []string {
				return []string{errHoldStopped.Error()}
			},
			wantPasses: 1,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, r := newHoldFixture(t)
			dec := f.addDecision()
			id, err := strconv.ParseInt(strings.TrimPrefix(dec, "D-"), 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			f.fail = c.fail
			if c.answerOn != 0 {
				r.during = func(l *ledger.Ledger, pass int) error {
					if pass == c.answerOn {
						return l.AnswerDecisionOption(id, "yes", "user", "")
					}
					return nil
				}
			}
			ctx := context.Background()
			if c.cancel {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				defer cancel()
				r.cancel = cancel
				r.cancelOn = 1
			}
			line, err := f.app.WaitHoldDecision(ctx, f.repo, dec, "do it", r.clock, r.sleep, r.confirm)
			if c.wantLine != nil {
				wantHoldLine(t, line, err, c.wantLine(dec))
			} else {
				if err == nil {
					t.Fatalf("err nil, line %q", line)
				}
				if line != "" {
					t.Errorf("line %q, want empty", line)
				}
				for _, part := range c.wantParts(f) {
					if !strings.Contains(err.Error(), part) {
						t.Errorf("err %v, want it to hold %q", err, part)
					}
				}
			}
			wantPasses(t, r, c.wantPasses)
		})
	}
}
