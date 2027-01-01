package dashboard

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/dashboard/internal/layout"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/term"

	"github.com/mfh7/anjir/v2/internal/quota"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

var t0 = time.Date(2026, 12, 2, 14, 8, 26, 0, time.UTC)

// bound is how long a test waits for an event of the loop before it fails.
const bound = 10 * time.Second

func line(lane, account, window string, p float64, state string) quota.Line {
	return quota.Line{Lane: lane, Account: account, Window: window, UsedPct: p, HasUsedPct: true,
		Resets: t0.Add(2 * time.Hour), ReadAt: t0, Source: "api", State: state}
}

// clock is a settable clock safe for the loop, its reads and the test.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time  { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) set(t time.Time) { c.mu.Lock(); defer c.mu.Unlock(); c.t = t }

// frames is a writer that hands every frame to the test.
type frames chan string

func (f frames) Write(p []byte) (int, error) { f <- string(p); return len(p), nil }

// recv returns the next value of ch, or fails the test after bound.
func recv[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(bound):
		t.Fatalf("no %s within the bound", what)
		var zero T
		return zero
	}
}

// send hands v to the loop, or fails the test after bound.
func send[T any](t *testing.T, ch chan<- T, v T) {
	t.Helper()
	select {
	case ch <- v:
	case <-time.After(bound):
		t.Fatal("the loop took no event within the bound")
	}
}

// fakeReader answers each read with the lines the test sends on answers.
type fakeReader struct{ answers chan []quota.Line }

func (r fakeReader) read(ctx context.Context) []quota.Line {
	select {
	case l := <-r.answers:
		return l
	case <-ctx.Done():
		return nil
	}
}

// newLoop is a loop on clock c whose every read start is reported on spawned
// by the loop goroutine itself, before the read runs, so a test that has seen
// a later frame knows whether a read started.
func newLoop(c *clock, out frames) (*loop, fakeReader, chan struct{}) {
	r := fakeReader{answers: make(chan []quota.Line, 8)}
	spawned := make(chan struct{}, 8)
	l := &loop{read: r.read, now: c.now, size: func() (int, int) { return 100, 24 }, out: out,
		spawn: func(f func()) { spawned <- struct{}{}; go f() }}
	return l, r, spawned
}

func noRead(t *testing.T, spawned chan struct{}, why string) {
	t.Helper()
	select {
	case <-spawned:
		t.Fatal(why)
	default:
	}
}

// The cadence: the first read starts at once, the timer reads every 5
// minutes, r at most once a minute, never while a read runs; "updated" is the
// time the read ended, however late the loop takes its result.
func TestDashboardReadCadence(t *testing.T) {
	c := &clock{t: t0}
	l, r, spawned := newLoop(c, make(frames, 64))
	done := make(chan result, 1)
	ctx := context.Background()
	steps := []struct {
		name  string
		at    time.Duration
		every time.Duration
		want  bool
	}{
		{"first read", 0, readEvery, true},
		{"timer before 5 minutes", 5*time.Minute - time.Second, readEvery, false},
		{"timer at 5 minutes", 5 * time.Minute, readEvery, true},
		{"r within the minute", 5*time.Minute + 59*time.Second, forceEvery, false},
		{"r after a minute", 6 * time.Minute, forceEvery, true},
	}
	for _, s := range steps {
		c.set(t0.Add(s.at))
		l.due(ctx, done, s.every)
		if l.reading != s.want {
			t.Fatalf("%s: reading = %v, want %v", s.name, l.reading, s.want)
		}
		if !s.want {
			noRead(t, spawned, s.name+": a read started")
			continue
		}
		recv(t, spawned, "read start")
		// While it runs, neither the timer nor r starts another.
		c.set(t0.Add(s.at + 10*time.Minute))
		l.due(ctx, done, readEvery)
		l.due(ctx, done, forceEvery)
		noRead(t, spawned, s.name+": a second read started while one ran")
		ended := t0.Add(s.at + 3*time.Second)
		c.set(ended)
		r.answers <- nil
		res := recv(t, done, "read result")
		c.set(ended.Add(time.Hour)) // the loop takes the result late
		l.got(res)
		if !l.updated.Equal(ended) {
			t.Fatalf("%s: updated = %v, want the read's end %v", s.name, l.updated, ended)
		}
	}
}

// A failed account keeps its last lines with a reading, marked stale; an
// empty read keeps every last line that way; anything else is the new read.
func TestDashboardCarry(t *testing.T) {
	a5 := line("claude", "claude:a", "5h", 34, "ok")
	a1 := line("claude", "claude:a", "1wk", 61, "ok")
	aFail := quota.FailedLine("claude", "claude:a", "http 500")
	o5 := line("openai", "", "5h", 43, "stale")
	oFail := quota.FailedLine("openai", "", "no rollout")
	z5 := line("zai", "pi", "5h", 10, "ok")
	zExp := line("zai", "pi", "5h", 10, "expired")
	zFail := quota.FailedLine("zai", "pi", "http 500")
	aEnd := quota.FailedLine("claude", "claude:a", "not-subscribed")
	oEnd := quota.FailedLine("openai", "", "not-subscribed")
	b5 := line("claude", "claude:b", "5h", 55, "ok")
	bFail := quota.FailedLine("claude", "claude:b", "http 500")
	stale := func(l quota.Line) quota.Line { l.State = "stale"; return l }
	cases := []struct {
		name       string
		last, next []quota.Line
		want       []quota.Line
	}{
		{"first read failed", nil, []quota.Line{aFail}, []quota.Line{aFail}},
		{"failed account keeps its lines in place",
			[]quota.Line{a5, a1, z5}, []quota.Line{aFail, z5},
			[]quota.Line{stale(a5), stale(a1), z5}},
		{"stale lines stay stale", []quota.Line{o5}, []quota.Line{oFail}, []quota.Line{o5}},
		{"an account that comes back is new",
			[]quota.Line{stale(a5), stale(a1)}, []quota.Line{a5}, []quota.Line{a5}},
		{"no reading to keep", []quota.Line{zExp}, []quota.Line{zFail}, []quota.Line{zFail}},
		{"empty read keeps every line",
			[]quota.Line{a5, o5, zExp, aFail}, nil,
			[]quota.Line{stale(a5), o5, zExp, aFail}},
		{"an ok account ends", []quota.Line{a5, a1}, []quota.Line{aEnd}, []quota.Line{aEnd}},
		{"a stale account ends", []quota.Line{o5}, []quota.Line{oEnd}, []quota.Line{oEnd}},
		{"ended then failed without Ended", []quota.Line{aEnd}, []quota.Line{aFail}, []quota.Line{aEnd}},
		{"ended then a reading", []quota.Line{aEnd}, []quota.Line{a5}, []quota.Line{a5}},
		{"ended then an empty read", []quota.Line{aEnd}, nil, []quota.Line{aEnd}},
		{"two accounts of one provider, one ends",
			[]quota.Line{a5, b5}, []quota.Line{aEnd, bFail},
			[]quota.Line{aEnd, stale(b5)}},
		{"nothing before, nothing now", nil, nil, []quota.Line{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := carry(tc.last, tc.next); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("carry =\n%v\nwant\n%v", got, tc.want)
			}
		})
	}
}

// want is the bytes show writes for a frame: cursor home, each line erased
// before it is written, the rest cleared.
func want(in layout.Input) string {
	return "\x1b[H\x1b[2K" + strings.ReplaceAll(layout.Frame(in), "\n", "\n\x1b[2K") + "\x1b[J"
}

// show writes the layout's frame for the terminal width and the flags.
func TestDashboardShow(t *testing.T) {
	out := make(frames, 4)
	lines := []quota.Line{line("kenari", "pi:b", "5h", 19.6, "ok"), line("kenari", "pi:b", "1mo", 47.1, "ok")}
	for _, opts := range []Options{{}, {Compact: true}, {Full: true}} {
		l := &loop{now: func() time.Time { return t0 }, size: func() (int, int) { return 56, 24 },
			out: out, opts: opts, lines: lines, updated: t0, color: true}
		l.show()
		in := layout.Input{Lines: lines, Width: 56, Updated: t0, Now: t0, Color: true, Compact: opts.Compact, Full: opts.Full}
		if got := recv(t, out, "frame"); got != want(in) {
			t.Errorf("%+v: show = %q, want %q", opts, got, want(in))
		}
	}
}

// An account with an Ended line leaves the frame, wherever it sits in the
// read, after a first read and after it ends between two reads, while a failed
// account that is not ended stays. Every account ended leaves only the title
// and footer. The loop keeps the Ended lines in its state.
func TestDashboardHidesEnded(t *testing.T) {
	k5 := line("kenari", "kenari:a", "5h", 20, "ok")
	o5 := line("openai", "", "5h", 43, "ok")
	z5 := line("zai", "pi", "5h", 10, "ok")
	a5 := line("claude", "claude:a", "5h", 34, "ok")
	aEnd := quota.FailedLine("claude", "claude:a", "not-subscribed")
	oEnd := quota.FailedLine("openai", "", "not-subscribed")
	zEnd := quota.FailedLine("zai", "pi", "not-subscribed")
	oFail := quota.FailedLine("openai", "", "http 500")
	newLoop := func(out frames) *loop {
		return &loop{
			now:  func() time.Time { return t0 },
			size: func() (int, int) { return 100, 24 },
			out:  out,
		}
	}
	checkFrame := func(t *testing.T, l *loop, out frames, active []quota.Line) string {
		t.Helper()
		l.show()
		got := recv(t, out, "frame")
		in := layout.Input{Lines: active, Width: 100, Updated: t0, Now: t0}
		if got != want(in) {
			t.Errorf("frame = %q, want %q", got, want(in))
		}
		return got
	}

	t.Run("positions and ended accounts", func(t *testing.T) {
		cases := []struct {
			name   string
			next   []quota.Line
			active []quota.Line
		}{
			{"ended first", []quota.Line{aEnd, k5, o5, z5}, []quota.Line{k5, o5, z5}},
			{"ended in the middle", []quota.Line{k5, aEnd, o5, z5}, []quota.Line{k5, o5, z5}},
			{"ended last", []quota.Line{k5, o5, z5, aEnd}, []quota.Line{k5, o5, z5}},
			{"failed account that is not ended stays", []quota.Line{aEnd, oFail, k5}, []quota.Line{oFail, k5}},
			{"every account ended", []quota.Line{aEnd, oEnd, zEnd}, []quota.Line{}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				out := make(frames, 4)
				l := newLoop(out)
				l.got(result{lines: tc.next, at: t0})
				frame := checkFrame(t, l, out, tc.active)
				if !hasEnded(l.lines) {
					t.Errorf("loop lines = %+v, want the Ended lines kept in state", l.lines)
				}
				if tc.name == "failed account that is not ended stays" && !strings.Contains(frame, "waiting…") {
					t.Errorf("frame = %q, want the failed account waiting", frame)
				}
				if tc.name == "every account ended" && (strings.Contains(frame, "Claude") || strings.Contains(frame, "OpenAI") || strings.Contains(frame, "GLM") || strings.Contains(frame, "Kenari")) {
					t.Errorf("frame = %q, want no account", frame)
				}
			})
		}
	})

	t.Run("an account ends between two reads", func(t *testing.T) {
		out := make(frames, 4)
		l := newLoop(out)
		l.got(result{lines: []quota.Line{k5, a5, z5}, at: t0})
		if frame := checkFrame(t, l, out, []quota.Line{k5, a5, z5}); !strings.Contains(frame, "Claude") {
			t.Errorf("first frame = %q, want the claude account", frame)
		}
		l.got(result{lines: []quota.Line{k5, aEnd, z5}, at: t0})
		frame := checkFrame(t, l, out, []quota.Line{k5, z5})
		if strings.Contains(frame, "Claude") {
			t.Errorf("frame after the account ended = %q, want no claude account", frame)
		}
		if !hasEnded(l.lines) {
			t.Errorf("loop lines = %+v, want the Ended line kept in state", l.lines)
		}
	})

	t.Run("real read", func(t *testing.T) {
		ctx := context.Background()
		home := t.TempDir()
		testenv.Home(t, home)
		dir := filepath.Join(home, "profile")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		login := func(expiresAt int64) string {
			return fmt.Sprintf(`{"claudeAiOauth":{"accessToken":"a-test","refreshToken":"r-test","expiresAt":%d,"scopes":["user:inference"],"subscriptionType":"max"}}`, expiresAt)
		}
		creds := filepath.Join(dir, ".credentials.json")
		if err := os.WriteFile(creds, []byte(login(4102444800000)), 0o600); err != nil {
			t.Fatal(err)
		}
		qdir := filepath.Join(home, ".anjir2")
		if err := os.MkdirAll(qdir, 0o755); err != nil {
			t.Fatal(err)
		}
		toml := "[credential.anthropic.claude]\nconfig_dirs = [" + testenv.Quote(dir) + "]\n"
		if err := os.WriteFile(filepath.Join(qdir, "quota.toml"), []byte(toml), 0o644); err != nil {
			t.Fatal(err)
		}
		live, err := json.Marshal(map[string]any{
			"claude:" + filepath.Clean(dir): map[string]any{
				"usable": false, "reason": "subscription_status=canceled", "checked_at": time.Now().Unix(),
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(qdir, "lane-liveness.json"), live, 0o644); err != nil {
			t.Fatal(err)
		}

		out := make(frames, 8)
		l := &loop{
			now:  func() time.Time { return t0 },
			size: func() (int, int) { return 100, 24 },
			out:  out,
		}
		first := readHome(ctx)
		l.got(result{lines: first, at: t0})
		l.show()
		frame := recv(t, out, "frame")
		if !hasEnded(l.lines) {
			t.Fatalf("first read lines = %+v, want the Ended claude line in the loop", l.lines)
		}
		if strings.Contains(frame, "Claude") || strings.Contains(frame, "claude") {
			t.Errorf("first frame = %q, want no claude account", frame)
		}
		for _, label := range []string{"OpenAI", "Kenari", "GLM"} {
			if !strings.Contains(frame, label) {
				t.Errorf("first frame = %q, want the other lane %s", frame, label)
			}
		}

		expired := time.Now().Add(-time.Hour).UnixMilli()
		if err := os.WriteFile(creds, []byte(login(expired)), 0o600); err != nil {
			t.Fatal(err)
		}
		second := readHome(ctx)
		sawEnded := false
		for _, line := range second {
			if line.Lane == "claude" && line.Ended && line.Reason == "not-subscribed" {
				sawEnded = true
			}
		}
		if !sawEnded {
			t.Fatalf("second read lines = %+v, want the claude Ended line", second)
		}
		l.got(result{lines: second, at: t0})
		l.show()
		frame = recv(t, out, "frame")
		if strings.Contains(frame, "Claude") || strings.Contains(frame, "claude") {
			t.Errorf("frame after the ended read = %q, want no claude account", frame)
		}
		if !hasEnded(l.lines) {
			t.Errorf("loop lines = %+v, want the Ended claude line kept", l.lines)
		}

		if err := os.Remove(filepath.Join(qdir, "lane-liveness.json")); err != nil {
			t.Fatal(err)
		}
		third := readHome(ctx)
		sawFailed := false
		for _, line := range third {
			if line.Lane == "claude" && !line.Ended && line.Reason == "login-expired" {
				sawFailed = true
			}
		}
		if !sawFailed {
			t.Fatalf("third read lines = %+v, want the claude login-expired line without Ended", third)
		}
		l.got(result{lines: third, at: t0})
		l.show()
		frame = recv(t, out, "frame")
		if strings.Contains(frame, "Claude") || strings.Contains(frame, "claude") {
			t.Errorf("frame after the failed read = %q, want no claude account", frame)
		}
		if !hasEnded(l.lines) {
			t.Errorf("loop lines = %+v, want the Ended claude line kept", l.lines)
		}
		for _, label := range []string{"OpenAI", "Kenari", "GLM"} {
			if !strings.Contains(frame, label) {
				t.Errorf("frame after the failed read = %q, want the other lane %s", frame, label)
			}
		}
	})
}

// The running loop: a frame at once ("loading…"), the read's frame, a resize
// redraws at once at the new width, r at most once a minute, other keys do
// nothing, a failed account keeps its last reading as stale, and a closed
// input does not end it.
func TestDashboardRun(t *testing.T) {
	c := &clock{t: t0}
	out := make(frames, 64)
	l, r, spawned := newLoop(c, out)
	var width atomic.Int64
	width.Store(100)
	l.size = func() (int, int) { return int(width.Load()), 24 }
	tick, resize, keys := make(chan time.Time), make(chan os.Signal), make(chan term.Input)
	ctx, stop := context.WithCancel(context.Background())
	ended := make(chan error, 1)
	go func() { ended <- l.run(ctx, events{tick: tick, resize: resize, keys: keys}) }()
	defer func() {
		stop()
		recv(t, ended, "end of run")
	}()

	if f := recv(t, out, "frame"); !strings.Contains(f, "loading…") {
		t.Fatalf("first frame = %q, want loading…", f)
	}
	recv(t, spawned, "first read")
	first := []quota.Line{line("claude", "claude:a", "5h", 34.2, "ok")}
	r.answers <- first
	if f := recv(t, out, "frame"); !strings.Contains(f, "updated 14:08:26") || !strings.Contains(f, "34.2%") {
		t.Fatalf("frame after the read = %q", f)
	}
	width.Store(56)
	send(t, resize, os.Signal(os.Interrupt))
	in := layout.Input{Lines: first, Width: 56, Updated: t0, Now: t0}
	if f := recv(t, out, "frame"); f != want(in) {
		t.Fatalf("frame after a resize = %q, want %q", f, want(in))
	}
	// r within the minute does nothing; the tick's frame shows the loop has
	// handled it before the clock moves on a minute.
	send(t, keys, term.Input{Key: term.KeyRune, Rune: 'r'})
	send(t, tick, t0)
	recv(t, out, "frame")
	noRead(t, spawned, "r within a minute started a read")
	c.set(t0.Add(time.Minute))
	// x and Enter are no keys of the dashboard.
	send(t, keys, term.Input{Key: term.KeyRune, Rune: 'x'})
	send(t, keys, term.Input{Key: term.KeyEnter})
	send(t, tick, t0)
	recv(t, out, "frame")
	noRead(t, spawned, "a key other than r started a read")
	send(t, keys, term.Input{Key: term.KeyRune, Rune: 'r'})
	recv(t, spawned, "read on r")
	r.answers <- []quota.Line{quota.FailedLine("claude", "claude:a", "http 500")}
	if f := recv(t, out, "frame"); !strings.Contains(f, "34%") || !strings.Contains(f, "~●") {
		t.Fatalf("frame after a failed read = %q, want the last reading, stale", f)
	}
	close(keys)
	select {
	case tick <- t0:
		recv(t, out, "frame")
	case err := <-ended:
		t.Fatalf("run ended on a closed input: %v", err)
	case <-time.After(bound):
		t.Fatal("the loop took no tick after the input closed")
	}
}

// q, Ctrl-C and the end of the command's context each end the loop with no
// error.
func TestDashboardQuit(t *testing.T) {
	cases := []struct {
		name   string
		key    term.Input
		cancel bool
	}{
		{"q", term.Input{Key: term.KeyRune, Rune: 'q'}, false},
		{"Ctrl-C", term.Input{Key: term.KeyQuit}, false},
		{"context", term.Input{}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l, _, _ := newLoop(&clock{t: t0}, make(frames, 64))
			ctx, stop := context.WithCancel(context.Background())
			defer stop()
			keys := make(chan term.Input)
			ended := make(chan error, 1)
			go func() { ended <- l.run(ctx, events{keys: keys}) }()
			if tc.cancel {
				stop()
			} else {
				send(t, keys, tc.key)
			}
			if err := recv(t, ended, "end of run"); err != nil {
				t.Errorf("run = %v, want nil", err)
			}
		})
	}
}

// A second Run while one runs returns an error and writes nothing to the
// terminal.
func TestDashboardRunOnce(t *testing.T) {
	running.Store(true)
	defer running.Store(false)
	rd, wr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = wr
	err = Run(context.Background(), Options{})
	os.Stdout = old
	wr.Close()
	written, _ := io.ReadAll(rd)
	rd.Close()
	if err == nil || err.Error() != "dashboard: already running" || len(written) != 0 {
		t.Errorf("second Run = %v, wrote %q; want dashboard: already running, nothing", err, written)
	}
}
