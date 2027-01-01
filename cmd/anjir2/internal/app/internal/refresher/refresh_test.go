package refresher

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/seathold"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// The seat pane settings, as the watchdog wiring in app passes them to New.
// These are the test's own copies of the names; the app package owns them.
const (
	managerPaneKey   = "manager.pane"
	architectPaneKey = "architect.pane"
)

// refreshClock is a Clock the test moves by hand (a copy of the app test fake).
type refreshClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *refreshClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *refreshClock) set(t time.Time) {
	c.mu.Lock()
	c.now = t
	c.mu.Unlock()
}

// testSeats are the seat settings every test refresher is built with.
var testSeats = Seats{Manager: managerPaneKey, Architect: architectPaneKey, ManagerRole: "manager", ArchitectRole: "architect", Language: "English"}

// refreshT0 is the fake clock's start: a fixed UTC time.
var refreshT0 = time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)

// testRepoDir is the repository folder the pane sessions and transcripts of
// these tests share. filepath.Abs gives it a drive letter on Windows, where
// "/repo" is not absolute.
var testRepoDir = func() string {
	dir, err := filepath.Abs("/repo")
	if err != nil {
		panic(err)
	}
	return dir
}()

// testAbsPath makes a test path absolute on every system, as testRepoDir does.
func testAbsPath(p string) string {
	dir, err := filepath.Abs(p)
	if err != nil {
		panic(err)
	}
	return dir
}

// The Claude homes the refresher tests use; each is absolute on every system.
var (
	testHomeH       = testAbsPath("/h")
	testHomeM       = testAbsPath("/mh")
	testHomeAH      = testAbsPath("/ah")
	testHomeDefault = testAbsPath("/default")
	testHomeCustom  = testAbsPath("/custom")
	testHomeFirst   = testAbsPath("/first")
	testHomeSecond  = testAbsPath("/second")
)

// projectsPrefix is the prefix of a transcript path under home.
func projectsPrefix(home string) string {
	return filepath.Join(home, "projects") + string(filepath.Separator)
}

// refreshSent is one text typed into a pane. direct marks the refresher's own
// line, typed through Deliver, never through the queue.
type refreshSent struct {
	pane, text string
	direct     bool
}

// refreshNote is one desktop notification.
type refreshNote struct{ title, body string }

// ledgerCall is one SetSetting or one ReplaceSettings of the fake ledger.
type ledgerCall struct {
	set map[string]string
	del []string
}

// fakeRefreshLedger is an in-memory settings store that records every write.
type fakeRefreshLedger struct {
	settings   map[string]string
	sets       []string
	replaces   []ledgerCall
	replaceErr error
}

func (f *fakeRefreshLedger) Setting(key string) (string, bool, error) {
	v, ok := f.settings[key]
	return v, ok, nil
}

func (f *fakeRefreshLedger) SetSetting(key, value string) error {
	f.sets = append(f.sets, key)
	f.settings[key] = value
	return nil
}

func (f *fakeRefreshLedger) ReplaceSettings(set map[string]string, del []string) error {
	cp := map[string]string{}
	for k, v := range set {
		cp[k] = v
	}
	f.replaces = append(f.replaces, ledgerCall{set: cp, del: del})
	if f.replaceErr != nil {
		return f.replaceErr
	}
	for _, k := range del {
		delete(f.settings, k)
	}
	for k, v := range set {
		f.settings[k] = v
	}
	return nil
}

// fakeRefreshPanes records every herdr effect and answers from maps.
type fakeRefreshPanes struct {
	owns       map[string]error // pane -> the owner check's refusal; none owns it
	sessions   map[string]herdr.PaneSession
	sessionErr map[string]error
	screens    map[string]string // pane -> ANSI screen; default is an empty prompt
	readErr    error
	sendErr    error    // when set, Prompt fails and records nothing
	noteBlock  bool     // when set, ShowNotification waits for its ctx (at most a second) and fails
	noteTries  int      // ShowNotification calls
	pending    int      // queued lines: Prompt queues while it is above zero
	calls      []string // panes asked for PaneSession
	sent       []refreshSent
	queued     []refreshSent
	notes      []refreshNote
}

func (f *fakeRefreshPanes) Owns(_ context.Context, pane string) error {
	return f.owns[pane]
}

func (f *fakeRefreshPanes) PaneSession(_ context.Context, pane string) (herdr.PaneSession, error) {
	f.calls = append(f.calls, pane)
	if err := f.sessionErr[pane]; err != nil {
		return herdr.PaneSession{}, err
	}
	return f.sessions[pane], nil
}

func (f *fakeRefreshPanes) ReadANSI(_ context.Context, pane string, _ int) (string, error) {
	if f.readErr != nil {
		return "", f.readErr
	}
	if s, ok := f.screens[pane]; ok {
		return s, nil
	}
	return "❯", nil
}

func (f *fakeRefreshPanes) Prompt(_ context.Context, pane, text string) error {
	if f.sendErr != nil {
		return f.sendErr
	}
	if f.pending > 0 {
		f.queued = append(f.queued, refreshSent{pane: pane, text: text})
		return nil
	}
	f.sent = append(f.sent, refreshSent{pane: pane, text: text})
	return nil
}

// Deliver is the refresher's direct line: it never queues and is marked direct.
func (f *fakeRefreshPanes) Deliver(_ context.Context, pane, text string) error {
	if f.sendErr != nil {
		return f.sendErr
	}
	f.sent = append(f.sent, refreshSent{pane: pane, text: text, direct: true})
	return nil
}

func (f *fakeRefreshPanes) ShowNotification(ctx context.Context, title, body string) error {
	f.noteTries++
	if f.noteBlock {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
			return errors.New("the notification hung with no bound")
		}
	}
	f.notes = append(f.notes, refreshNote{title: title, body: body})
	return nil
}

// refreshRig wires a refresher to the fakes. The manager pane is m1 with
// session sess-m at 30 percent; the architect pane is a1 with sess-a at 10.
type refreshRig struct {
	t             *testing.T
	r             *Refresher
	l             *fakeRefreshLedger
	p             *fakeRefreshPanes
	clock         *refreshClock
	pct           map[string]float64   // session id -> percent
	measureErr    map[string]error     // session id -> error from the measurer
	unknownWindow bool                 // the model window is unknown unless refresh.window is set
	paths         []string             // transcript paths the measurer was given
	prompts       map[string]time.Time // session id -> time of its last user prompt; absent is the zero time
	promptErr     error                // error from the prompt reader, when set
	promptPaths   []string             // transcript paths the prompt reader was given
	hasHook       bool
	hookErr       error
	hookHomes     []string
}

func newRefreshRig(t *testing.T) *refreshRig {
	t.Helper()
	g := &refreshRig{
		t: t,
		l: &fakeRefreshLedger{settings: map[string]string{
			managerPaneKey:   "m1",
			architectPaneKey: "a1",
			claudeHomeKey:    testHomeH,
		}},
		p: &fakeRefreshPanes{
			sessions: map[string]herdr.PaneSession{
				"m1": {Exists: true, Agent: "claude", Status: "idle", SessionID: "sess-m", Cwd: testRepoDir},
				"a1": {Exists: true, Agent: "claude", Status: "idle", SessionID: "sess-a", Cwd: testRepoDir},
			},
			sessionErr: map[string]error{},
			screens:    map[string]string{},
		},
		clock:      &refreshClock{now: refreshT0},
		pct:        map[string]float64{"sess-m": 30, "sess-a": 10},
		measureErr: map[string]error{},
		prompts:    map[string]time.Time{},
		hasHook:    true,
	}
	g.r = New(g.l, g.p, g.clock, g.measure, g.lastPrompt, g.hook, testHomeDefault, testSeats)
	return g
}

// lastPrompt answers from prompts by session id, as ctxmeter.LastUserPrompt would.
func (g *refreshRig) lastPrompt(path string) (time.Time, error) {
	g.promptPaths = append(g.promptPaths, path)
	if g.promptErr != nil {
		return time.Time{}, g.promptErr
	}
	return g.prompts[strings.TrimSuffix(filepath.Base(path), ".jsonl")], nil
}

// promptAt records that the session of the manager seat got a user prompt at t.
func (g *refreshRig) promptAt(sess string, t time.Time) { g.prompts[sess] = t }

// measure answers from pct by session id, as ctxmeter.Measure would; the source
// is the override when a window was passed, else the models table.
func (g *refreshRig) measure(path string, window int) (ctxmeter.Result, error) {
	g.paths = append(g.paths, path)
	id := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	if err := g.measureErr[id]; err != nil {
		return ctxmeter.Result{Model: "claude-opus-5-5"}, err
	}
	if g.unknownWindow && window <= 0 {
		return ctxmeter.Result{Used: int(g.pct[id] * 10000), Model: "claude-mystery"}, ctxmeter.ErrUnknownWindow
	}
	pct, ok := g.pct[id]
	if !ok {
		return ctxmeter.Result{}, ctxmeter.ErrNoTranscript
	}
	w, source := window, "override"
	if w <= 0 {
		w, source = 1000000, "table"
	}
	return ctxmeter.Result{Used: int(pct * 10000), Window: w, Model: "claude-opus-5-5", Percent: pct, Source: source}, nil
}

func (g *refreshRig) hook(home string) (bool, error) {
	g.hookHomes = append(g.hookHomes, home)
	return g.hasHook, g.hookErr
}

// tick runs one refresh pass and returns its error.
func (g *refreshRig) tick() error {
	return g.r.Tick(context.Background())
}

// must fails the test on an unexpected tick error.
func (g *refreshRig) must(err error) {
	g.t.Helper()
	if err != nil {
		g.t.Fatalf("tick: %v", err)
	}
}

// after moves the fake clock forward.
func (g *refreshRig) after(d time.Duration) {
	g.clock.set(g.clock.Now().Add(d))
}

func (g *refreshRig) now() time.Time { return g.clock.Now() }

func (g *refreshRig) set(key, value string) { g.l.settings[key] = value }

func (g *refreshRig) get(key string) string { return g.l.settings[key] }

// setHandoff stores the seat's handoff, written at the given time.
func (g *refreshRig) setHandoff(seat string, at time.Time) {
	g.set(HandoffKey(seat), "handoff text")
	g.set(HandoffAtKey(seat), at.UTC().Format(time.RFC3339Nano))
}

// sentTo returns the texts typed into one pane, in order.
func (g *refreshRig) sentTo(pane string) []string {
	var out []string
	for _, s := range g.p.sent {
		if s.pane == pane {
			out = append(out, s.text)
		}
	}
	return out
}

// requireSent fails unless the pane got exactly the texts given.
func (g *refreshRig) requireSent(pane string, want ...string) {
	g.t.Helper()
	got := g.sentTo(pane)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		g.t.Fatalf("texts to %s = %q, want %q", pane, got, want)
	}
}

// requireState checks a seat's stored refresh state.
func (g *refreshRig) requireState(seat, want string) {
	g.t.Helper()
	got := g.get("refresh." + seat + ".state")
	if got != want {
		g.t.Fatalf("%s state = %q, want %q", seat, got, want)
	}
}

// startWrap runs the manager to its wrap request and returns the state write
// time; one WrapGrace after it the wrap text is typed.
func (g *refreshRig) startWrap() time.Time {
	g.t.Helper()
	g.must(g.tick())
	g.after(refreshIdleFor)
	g.must(g.tick())
	wrapAt := g.now()
	g.grace()
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
	return wrapAt
}

// grace moves the fake clock one WrapGrace past the wrap state write and runs
// the tick that types the wrap text.
func (g *refreshRig) grace() {
	g.t.Helper()
	g.after(seathold.WrapGrace)
	g.must(g.tick())
}

// runToClear runs the manager through a handoff and its /clear. It returns
// the time of the /clear: the wrap request, then a handoff one second later,
// then the clear ten seconds after that.
func (g *refreshRig) runToClear() time.Time {
	g.t.Helper()
	g.startWrap()
	g.after(time.Second)
	g.setHandoff("manager", g.now())
	g.after(clearIdleFor)
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear")
	g.requireState("manager", "cleared")
	return g.now()
}

// ts formats a time the way the ledger stores it.
func ts(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// TestRefreshWrapTextExact pins the wrap request text, with the percent, the
// window and the source filled in: one case per source of the window.
func TestRefreshWrapTextExact(t *testing.T) {
	const tail = " Write your handoff now: pipe it to `anjir2 handoff write --seat manager` (the goal, the state of the work, the decisions still open, the next steps; at most about 150 lines). Run it in the directory this session was started in, not in another repository: anjir2 waits for the handoff in this one only. Then end your turn with one line in this session, in the language you write in it: anjir2 clears this session in about 2 minutes, and text typed into this input line and left unsent keeps it. Do nothing else. anjir2 clears this session 2 minutes after the handoff is stored."
	for _, c := range []struct {
		name         string
		pct          int
		window       int
		source, want string
	}{
		{"default", 30, 1000000, "default", "anjir2: your context is at 30% of the 1M manager window (default)."},
		{"seat key 128k", 55, 128000, "refresh.manager.window", "anjir2: your context is at 55% of the 128k manager window (refresh.manager.window)."},
		{"global setting", 30, 200000, "refresh.window", "anjir2: your context is at 30% of the 200k manager window (refresh.window)."},
		{"project entry", 30, 100000, `[models."gpt-x"] window in project.toml`, `anjir2: your context is at 30% of the 100k manager window ([models."gpt-x"] window in project.toml).`},
		{"models table", 30, 1000000, "the models table", "anjir2: your context is at 30% of the 1M manager window (the models table)."},
		{"plain number window", 30, 123456, "refresh.window", "anjir2: your context is at 30% of the 123456 manager window (refresh.window)."},
		{"long project model id", 30, 100000, projectSource(strings.Repeat("g", 60)), `anjir2: your context is at 30% of the 100k manager window ([models."` + strings.Repeat("g", 40) + `..."] window in project.toml).`},
	} {
		t.Run(c.name, func(t *testing.T) {
			want := c.want + tail
			if got := wrapText("manager", c.pct, c.window, c.source); got != want {
				t.Fatalf("wrap text\n got %q\nwant %q", got, want)
			}
		})
	}
}

// TestRefreshWrapNamesRepo: with the repository's path set, the wrap request
// names it in place of the directory the session was started in.
func TestRefreshWrapNamesRepo(t *testing.T) {
	g := newRefreshRig(t)
	g.r.seats.Repo = "/work/100% mine"
	g.must(g.tick())
	g.after(refreshIdleFor)
	g.must(g.tick())
	g.grace()
	const old = "Run it in the directory this session was started in, not in another repository: anjir2 waits for the handoff in this one only."
	const named = "Run it in /work/100% mine, not in another repository: anjir2 looks for the handoff in /work/100% mine."
	want := strings.Replace(wrapText("manager", 30, 1000000, "the models table"), old, named, 1)
	if !strings.Contains(want, named) {
		t.Fatalf("wrapText does not hold the sentence %q", old)
	}
	g.requireSent("m1", want)
}

// TestRefreshFullPath proves normal -> wrap request -> /clear -> confirmed,
// with the exact texts and the state values at each step.
func TestRefreshFullPath(t *testing.T) {
	g := newRefreshRig(t)
	wrapAt := g.startWrap()
	g.requireState("manager", "wrap-requested")
	if got := g.get("refresh.manager.since"); got != ts(wrapAt) {
		t.Fatalf("since = %q, want %q", got, ts(wrapAt))
	}
	g.after(time.Second)
	g.setHandoff("manager", g.now())
	g.after(clearIdleFor)
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear")
	g.requireState("manager", "cleared")
	clearAt := g.now()
	if got := g.get("refresh.manager.since"); got != ts(clearAt) {
		t.Fatalf("since after /clear = %q, want %q", got, ts(clearAt))
	}
	g.set("refresh.manager.confirmed", ts(clearAt.Add(5*time.Second)))
	g.after(61 * time.Second)
	g.must(g.tick())
	if len(g.p.notes) != 0 {
		t.Fatalf("notifications = %v, want none after a confirmed /clear", g.p.notes)
	}
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear", continueTextFor("manager", testSeats.ManagerRole, testSeats.Language, ""))
	if len(g.sentTo("a1")) != 0 {
		t.Fatalf("architect got text %q, want none (10 percent)", g.sentTo("a1"))
	}
}

// TestRefreshSkipsSeatOfAnotherRepository: a seat pane in another repository,
// such as a manager pane that repository shares with this one, is not read,
// typed into or given a state by this refresher, and the other seat still
// refreshes. An owner check that fails for another reason does not skip.
func TestRefreshSkipsSeatOfAnotherRepository(t *testing.T) {
	g := newRefreshRig(t)
	g.p.owns = map[string]error{"m1": &herdr.OtherRepoError{Pane: "m1", Got: "/a", Want: "/repo"}}
	g.pct["sess-a"] = 30
	g.must(g.tick())
	g.after(refreshIdleFor)
	g.must(g.tick())
	g.grace()
	for _, pane := range g.p.calls {
		if pane == "m1" {
			t.Fatal("the shared manager pane was read")
		}
	}
	if len(g.sentTo("m1")) != 0 || g.get("refresh.manager.state") != "" {
		t.Fatalf("manager got %q, state %q; want nothing", g.sentTo("m1"), g.get("refresh.manager.state"))
	}
	g.requireSent("a1", wrapText("architect", 30, 1000000, "the models table"))

	g = newRefreshRig(t)
	g.p.owns = map[string]error{"m1": errors.New("pane owner: pane m1 reports no cwd")}
	g.startWrap()
}

// TestRefreshForeignSeatIsNoPeer: a seat pane in another repository is no
// notice target for the other seat either: the handoff-missing and the
// not-confirmed notices of the running seat still reach the user, and the
// foreign pane is neither read nor typed into, in both seat orders.
func TestRefreshForeignSeatIsNoPeer(t *testing.T) {
	foreign := func(pane string) error {
		return &herdr.OtherRepoError{Pane: pane, Got: "/a", Want: "/repo"}
	}
	cases := []struct {
		name, seat, peer, sess string
		stuck                  bool
	}{
		{"manager stuck, foreign architect", "manager", "a1", "sess-m", true},
		{"architect stuck, foreign manager", "architect", "m1", "sess-a", true},
		{"manager not confirmed, foreign architect", "manager", "a1", "sess-m", false},
		{"architect not confirmed, foreign manager", "architect", "m1", "sess-a", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := newRefreshRig(t)
			g.p.owns = map[string]error{c.peer: foreign(c.peer)}
			g.pct[c.sess] = 30
			// Drive the running seat through its wrap request and text.
			g.must(g.tick())
			g.after(refreshIdleFor)
			g.must(g.tick())
			g.after(seathold.WrapGrace)
			g.must(g.tick())
			title := "anjir2: " + c.seat + " handoff missing"
			if c.stuck {
				g.after(handoffWait)
				g.must(g.tick())
			} else {
				// A /clear that the SessionStart hook does not confirm.
				g.after(time.Second)
				g.setHandoff(c.seat, g.now())
				g.after(clearIdleFor)
				g.must(g.tick())
				g.requireState(c.seat, "cleared")
				g.after(confirmWait + time.Second)
				g.must(g.tick())
				title = "anjir2: " + c.seat + " refresh not confirmed"
			}
			for _, pane := range g.p.calls {
				if pane == c.peer {
					t.Errorf("the foreign pane %s was read", c.peer)
				}
			}
			if got := g.sentTo(c.peer); len(got) != 0 {
				t.Errorf("the foreign pane %s got %q, want nothing", c.peer, got)
			}
			if len(g.p.notes) != 1 || g.p.notes[0].title != title {
				t.Errorf("notifications = %+v, want one %q", g.p.notes, title)
			}
		})
	}
}

// TestRefreshBelowGateNothing: a context below the gate sends nothing and
// leaves no state.
func TestRefreshBelowGateNothing(t *testing.T) {
	g := newRefreshRig(t)
	g.pct["sess-m"] = 19
	for i := 0; i < 40; i++ {
		g.must(g.tick())
		g.after(time.Minute)
	}
	if len(g.p.sent) != 0 || len(g.p.notes) != 0 {
		t.Fatalf("sent %v notes %v, want nothing below the gate", g.p.sent, g.p.notes)
	}
	if g.get("refresh.manager.state") != "" {
		t.Fatalf("state = %q, want unset", g.get("refresh.manager.state"))
	}
}

// TestRefreshGateAndIdleTime: at the gate (20 percent exactly) an idle pane
// is refreshed after 30 s of idle, not 29 s.
func TestRefreshGateAndIdleTime(t *testing.T) {
	g := newRefreshRig(t)
	g.pct["sess-m"] = 20
	g.must(g.tick())
	g.after(29 * time.Second)
	g.must(g.tick())
	if len(g.p.sent) != 0 {
		t.Fatalf("sent %v at 29 s idle, want nothing", g.p.sent)
	}
	g.after(time.Second)
	g.must(g.tick())
	g.grace()
	g.requireSent("m1", wrapText("manager", 20, 1000000, "the models table"))
}

// TestRefreshPaneNotIdleNothing: a pane that is not an idle claude session
// with a session id gets nothing, however high its context.
func TestRefreshPaneNotIdleNothing(t *testing.T) {
	base := herdr.PaneSession{Exists: true, Agent: "claude", Status: "idle", SessionID: "sess-m", Cwd: testRepoDir}
	cases := map[string]herdr.PaneSession{
		"working":       withStatus(base, "working"),
		"blocked":       withStatus(base, "blocked"),
		"unknown":       withStatus(base, "unknown"),
		"gone":          {},
		"no session id": withSessionID(base, ""),
		"not claude":    withAgent(base, "pi"),
		"no agent":      withAgent(base, ""),
	}
	for name, ps := range cases {
		t.Run(name, func(t *testing.T) {
			g := newRefreshRig(t)
			g.pct["sess-m"] = 80
			g.p.sessions["m1"] = ps
			for i := 0; i < 5; i++ {
				g.must(g.tick())
				g.after(2 * time.Minute)
			}
			if len(g.p.sent) != 0 {
				t.Fatalf("sent %v, want nothing", g.p.sent)
			}
		})
	}
}

func withStatus(p herdr.PaneSession, s string) herdr.PaneSession {
	p.Status = s
	return p
}

func withSessionID(p herdr.PaneSession, s string) herdr.PaneSession {
	p.SessionID = s
	return p
}

func withAgent(p herdr.PaneSession, s string) herdr.PaneSession {
	p.Agent = s
	return p
}

// TestRefreshIdleClockRestarts: a tick that sees another status clears the
// idle run, so the 30 s count starts again.
func TestRefreshIdleClockRestarts(t *testing.T) {
	g := newRefreshRig(t)
	g.must(g.tick())
	g.after(25 * time.Second)
	g.p.sessions["m1"] = withStatus(g.p.sessions["m1"], "working")
	g.must(g.tick())
	g.after(time.Second)
	g.p.sessions["m1"] = withStatus(g.p.sessions["m1"], "idle")
	g.must(g.tick())
	g.after(24 * time.Second)
	g.must(g.tick())
	if len(g.p.sent) != 0 {
		t.Fatalf("sent %v at 24 s of a new idle run, want nothing", g.p.sent)
	}
	g.after(7 * time.Second)
	g.must(g.tick())
	g.grace()
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
}

// TestRefreshHookMissingOneWarning: without the SessionStart hook nothing is
// sent, and the warning comes once across five ticks.
func TestRefreshHookMissingOneWarning(t *testing.T) {
	g := newRefreshRig(t)
	g.hasHook = false
	warnings := 0
	for i := 0; i < 5; i++ {
		if err := g.tick(); err != nil {
			warnings++
			if !strings.Contains(err.Error(), "refresh needs the SessionStart hook in "+testHomeH+"/settings.json; run `anjir2 install claude` in a terminal and answer y, or add the snippet from `anjir2 install claude --print-hooks` by hand") {
				t.Fatalf("warning = %v", err)
			}
		}
		g.after(time.Minute)
	}
	if warnings != 1 {
		t.Fatalf("warnings = %d, want 1", warnings)
	}
	if len(g.p.sent) != 0 {
		t.Fatalf("sent %v without the hook, want nothing", g.p.sent)
	}
}

// TestRefreshHookErrorIsWarned: an error from the hook check is part of the warning.
func TestRefreshHookErrorIsWarned(t *testing.T) {
	g := newRefreshRig(t)
	g.hookErr = errors.New("settings.json is not JSON")
	g.must(g.tick())
	g.after(refreshIdleFor)
	err := g.tick()
	if err == nil || !strings.Contains(err.Error(), "settings.json is not JSON") {
		t.Fatalf("err = %v, want the hook error in the warning", err)
	}
	if len(g.p.sent) != 0 {
		t.Fatalf("sent %v, want nothing", g.p.sent)
	}
}

// TestRefreshUnknownWindowOneWarning: a model whose window is in no table and
// no setting is measured at the 1M default: no watchdog warning, no unmeasured
// state, no notification, and the seat wraps at its gate naming the default;
// setting refresh.window changes the source the wrap text names.
func TestRefreshUnknownWindowOneWarning(t *testing.T) {
	g := newRefreshRig(t)
	g.unknownWindow = true
	g.pct["sess-m"] = 10
	for i := 0; i < 5; i++ {
		g.must(g.tick())
		g.after(time.Minute)
	}
	g.requireUnmeasured("")
	if len(g.p.sent) != 0 || len(g.p.notes) != 0 {
		t.Fatalf("sent %v notes %v, want nothing below the gate", g.p.sent, g.p.notes)
	}
	g.pct["sess-m"] = 30
	g.must(g.tick())
	g.grace()
	g.requireSent("m1", wrapText("manager", 30, 1000000, "default"))
	g.requireUnmeasured("")

	g2 := newRefreshRig(t)
	g2.unknownWindow = true
	g2.set(refreshWindowKey, "1000000")
	g2.must(g2.tick())
	g2.after(refreshIdleFor)
	g2.must(g2.tick())
	g2.grace()
	g2.requireSent("m1", wrapText("manager", 30, 1000000, "refresh.window"))
}

// TestRefreshInvalidGateFallsBackTo20 covers the gate values that are not valid.
func TestRefreshInvalidGateFallsBackTo20(t *testing.T) {
	cases := []struct {
		gate string
		pct  float64
		want bool
	}{
		{"95", 21, true},
		{"abc", 21, true},
		{"4", 21, true},
		{"", 21, true},
		{"90", 21, false}, // valid: the gate is 90
		{"5", 6, true},    // valid: the gate is 5
	}
	for _, tc := range cases {
		t.Run("gate "+tc.gate, func(t *testing.T) {
			g := newRefreshRig(t)
			g.set(refreshGateKey, tc.gate)
			g.pct["sess-m"] = tc.pct
			g.must(g.tick())
			g.after(refreshIdleFor)
			g.must(g.tick())
			g.grace()
			if got := len(g.sentTo("m1")) == 1; got != tc.want {
				t.Fatalf("wrap sent = %v, want %v (texts %q)", got, tc.want, g.sentTo("m1"))
			}
		})
	}
}

// TestRefreshSwitchOffDoesNothing: refresh off skips everything; any other
// value is off with one warning.
func TestRefreshSwitchOffDoesNothing(t *testing.T) {
	t.Run("off", func(t *testing.T) {
		g := newRefreshRig(t)
		g.set("refresh", "off")
		g.pct["sess-m"] = 99
		for i := 0; i < 4; i++ {
			g.must(g.tick())
			g.after(time.Minute)
		}
		if len(g.p.sent) != 0 || len(g.p.notes) != 0 {
			t.Fatalf("sent %v notes %v with refresh off", g.p.sent, g.p.notes)
		}
	})
	t.Run("other value warns once", func(t *testing.T) {
		g := newRefreshRig(t)
		g.set("refresh", "maybe")
		g.pct["sess-m"] = 99
		warnings := 0
		for i := 0; i < 3; i++ {
			if err := g.tick(); err != nil {
				warnings++
			}
			g.after(time.Minute)
		}
		if warnings != 1 {
			t.Fatalf("warnings = %d, want 1", warnings)
		}
		if len(g.p.sent) != 0 {
			t.Fatalf("sent %v with refresh=maybe, want nothing", g.p.sent)
		}
	})
}

// TestRefreshCooldown: after a /clear, no new wrap request for 30 minutes.
func TestRefreshCooldown(t *testing.T) {
	g := newRefreshRig(t)
	clearAt := g.runToClear()
	g.set("refresh.manager.confirmed", ts(clearAt.Add(time.Second)))
	g.pct["sess-m"] = 50
	g.after(29 * time.Minute)
	g.must(g.tick())
	if got := len(g.sentTo("m1")); got != 3 {
		t.Fatalf("texts to m1 = %d at 29 min after /clear, want 3 (wrap, /clear, continue; no wrap request)", got)
	}
	g.after(time.Minute)
	g.must(g.tick())
	g.grace()
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear", continueTextFor("manager", testSeats.ManagerRole, testSeats.Language, ""), wrapText("manager", 50, 1000000, "the models table"))
}

// TestRefreshNoHandoffStuck: no handoff within 10 minutes gives one notice to
// the other seat's pane, one notification, state stuck, and no /clear.
func TestRefreshNoHandoffStuck(t *testing.T) {
	g := newRefreshRig(t)
	wrapAt := g.startWrap()
	for g.now().Sub(wrapAt) < 9*time.Minute {
		g.after(time.Minute)
		g.must(g.tick())
	}
	if len(g.p.notes) != 0 || len(g.sentTo("a1")) != 0 {
		t.Fatalf("notice before 10 minutes: notes %v, a1 %q", g.p.notes, g.sentTo("a1"))
	}
	g.after(time.Minute)
	g.must(g.tick())
	noticeText := "anjir2: the manager session did not write its handoff within 10 minutes after the wrap request; no /clear was sent. Look at the manager pane."
	g.requireSent("a1", noticeText)
	if len(g.p.notes) != 1 || g.p.notes[0].title != "anjir2: manager handoff missing" || g.p.notes[0].body != noticeText {
		t.Fatalf("notes = %+v", g.p.notes)
	}
	g.requireState("manager", "stuck")
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
	for i := 0; i < 5; i++ {
		g.after(time.Minute)
		g.must(g.tick())
	}
	if len(g.sentTo("a1")) != 1 || len(g.p.notes) != 1 {
		t.Fatalf("repeat notice: a1 %q notes %v, want one each", g.sentTo("a1"), g.p.notes)
	}
	if got := g.sentTo("m1"); len(got) != 1 {
		t.Fatalf("texts to m1 = %q, want only the wrap request (no /clear)", got)
	}
}

// TestRefreshNoticeSkippedWhenPeerBusy: the notice is typed only into an idle
// peer pane; the user is still notified.
func TestRefreshNoticeSkippedWhenPeerBusy(t *testing.T) {
	g := newRefreshRig(t)
	g.startWrap()
	g.p.sessions["a1"] = withStatus(g.p.sessions["a1"], "working")
	g.after(10 * time.Minute)
	g.must(g.tick())
	if len(g.sentTo("a1")) != 0 {
		t.Fatalf("notice typed into a working pane: %q", g.sentTo("a1"))
	}
	if len(g.p.notes) != 1 {
		t.Fatalf("notes = %+v, want the one notification", g.p.notes)
	}
	g.requireState("manager", "stuck")
}

// TestRefreshNoticeMustNotSubmitPeerDraft: an idle peer pane whose input line
// holds an unsent draft gets no notice text (the guard applies to every text
// typed into a pane); the user notification is still sent.
func TestRefreshNoticeMustNotSubmitPeerDraft(t *testing.T) {
	g := newRefreshRig(t)
	g.startWrap()
	g.p.screens["a1"] = "❯ unsent user draft"
	g.after(10 * time.Minute)
	g.must(g.tick())
	if got := g.sentTo("a1"); len(got) != 0 {
		t.Fatalf("notice typed into a pane with a draft: %q", got)
	}
	if len(g.p.notes) != 1 {
		t.Fatalf("notes = %+v, want the one notification", g.p.notes)
	}
	g.requireState("manager", "stuck")
}

// TestRefreshOldHandoffDoesNotClear: a handoff at or before the wrap request
// does not trigger /clear.
func TestRefreshOldHandoffDoesNotClear(t *testing.T) {
	for _, tc := range []struct {
		name string
		at   func(wrapAt time.Time) time.Time
	}{
		{"equal to the wrap request", func(w time.Time) time.Time { return w }},
		{"an hour before", func(w time.Time) time.Time { return w.Add(-time.Hour) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newRefreshRig(t)
			wrapAt := g.startWrap()
			g.setHandoff("manager", tc.at(wrapAt))
			g.after(5 * time.Minute)
			g.must(g.tick())
			if got := len(g.sentTo("m1")); got != 1 {
				t.Fatalf("texts to m1 = %d, want only the wrap request", got)
			}
			g.requireState("manager", "wrap-requested")
		})
	}
}

// TestRefreshStuckThenHandoffClears: a handoff written after the stuck time
// starts a fresh hold, and clears only after its grace.
func TestRefreshStuckThenHandoffClears(t *testing.T) {
	g := newRefreshRig(t)
	wrapAt := g.startWrap()
	g.after(10 * time.Minute)
	g.must(g.tick())
	g.requireState("manager", "stuck")
	g.setHandoff("manager", wrapAt.Add(12*time.Minute))
	g.after(2 * time.Minute)
	g.must(g.tick())
	g.requireState("manager", "wrap-requested")
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
	if !seathold.HeldFrom(g.l.settings, "manager", g.now()) {
		t.Fatal("the late handoff did not establish a hold")
	}
	g.after(clearIdleFor) // the /clear waits clearIdleFor after the handoff
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear")
	g.requireState("manager", "cleared")
}

// TestRefreshEarlyHandoffWaitsGrace: a handoff that arrives before the grace
// does not clear the session before the grace has passed.
func TestRefreshEarlyHandoffWaitsGrace(t *testing.T) {
	g := newRefreshRig(t)
	g.must(g.tick())
	g.after(refreshIdleFor)
	g.must(g.tick())
	wrapAt := g.now()
	g.after(2 * time.Second)
	g.setHandoff("manager", g.now())
	g.must(g.tick())
	g.requireSent("m1")
	g.requireState("manager", "wrap-requested")
	g.after(seathold.WrapGrace - 3*time.Second)
	g.must(g.tick())
	g.requireSent("m1")
	g.after(clearIdleFor)
	g.must(g.tick())
	g.requireSent("m1", "/clear")
	g.requireState("manager", "cleared")
	if got := g.get("refresh.manager.since"); got == ts(wrapAt) {
		t.Fatal("the /clear did not move the state's since")
	}
}

// TestRefreshStuckBelowGateIsNormal: a stuck seat whose context falls below
// the gate returns to normal, and nothing is sent.
func TestRefreshStuckBelowGateIsNormal(t *testing.T) {
	g := newRefreshRig(t)
	g.startWrap()
	g.after(10 * time.Minute)
	g.must(g.tick())
	g.requireState("manager", "stuck")
	g.pct["sess-m"] = 10
	g.after(time.Minute)
	g.must(g.tick())
	g.requireState("manager", "normal")
	if got := len(g.sentTo("m1")); got != 1 {
		t.Fatalf("texts to m1 = %d, want only the wrap request", got)
	}
}

// TestRefreshConfirmationNoticeOnce: without the hook's confirmation, one
// notice and one notification 60 s after the /clear, and no repeat.
func TestRefreshConfirmationNoticeOnce(t *testing.T) {
	g := newRefreshRig(t)
	g.runToClear()
	g.after(59 * time.Second)
	g.must(g.tick())
	if len(g.p.notes) != 0 {
		t.Fatalf("notification at 59 s: %+v", g.p.notes)
	}
	g.after(2 * time.Second)
	g.must(g.tick())
	noticeText := "anjir2: the manager session was cleared but the SessionStart hook did not confirm; check what the session received"
	g.requireSent("a1", noticeText)
	if len(g.p.notes) != 1 || g.p.notes[0].title != "anjir2: manager refresh not confirmed" || g.p.notes[0].body != noticeText {
		t.Fatalf("notes = %+v", g.p.notes)
	}
	for i := 0; i < 4; i++ {
		g.after(time.Minute)
		g.must(g.tick())
	}
	if len(g.sentTo("a1")) != 1 || len(g.p.notes) != 1 {
		t.Fatalf("repeat: a1 %q notes %v, want one each", g.sentTo("a1"), g.p.notes)
	}
}

// TestRefreshConfirmedInTimeNoNotice: a confirmation in time sends nothing.
func TestRefreshConfirmedInTimeNoNotice(t *testing.T) {
	g := newRefreshRig(t)
	clearAt := g.runToClear()
	g.set("refresh.manager.confirmed", ts(clearAt.Add(3*time.Second)))
	g.after(2 * time.Minute)
	g.must(g.tick())
	if len(g.p.notes) != 0 || len(g.sentTo("a1")) != 0 {
		t.Fatalf("notes %v a1 %q, want none after a timely confirmation", g.p.notes, g.sentTo("a1"))
	}
}

// TestRefreshGuardDraftBlocksWrapRequest: a typed draft blocks the wrap
// request: nothing typed, state unchanged, the busy time recorded; after ten
// minutes one notification, still nothing typed; a free line then gets the request.
func TestRefreshGuardDraftBlocksWrapRequest(t *testing.T) {
	g := newRefreshRig(t)
	g.p.screens["m1"] = "❯ hello, I was typing"
	g.must(g.tick())
	g.after(refreshIdleFor)
	g.must(g.tick())
	if len(g.sentTo("m1")) != 0 {
		t.Fatalf("texts typed over a draft: %q", g.sentTo("m1"))
	}
	if got := g.get("refresh.manager.state"); got != "" {
		t.Fatalf("state = %q while blocked, want unchanged (unset)", got)
	}
	blockedAt := g.now()
	if got := g.get("refresh.manager.blocked-since"); got != ts(blockedAt) {
		t.Fatalf("blocked-since = %q, want %q", got, ts(blockedAt))
	}
	g.after(10 * time.Minute)
	g.must(g.tick())
	if len(g.p.notes) != 1 || g.p.notes[0].title != "anjir2: manager input line is busy" ||
		g.p.notes[0].body != "anjir2 waits to refresh the manager session while its input line holds text; empty the line to let it go on, or send the text as a request" {
		t.Fatalf("notes = %+v", g.p.notes)
	}
	g.after(time.Minute)
	g.must(g.tick())
	if len(g.p.notes) != 1 || len(g.sentTo("m1")) != 0 {
		t.Fatalf("notes %v texts %q, want one notification and no text", g.p.notes, g.sentTo("m1"))
	}
	g.p.screens["m1"] = "❯"
	g.must(g.tick())
	g.grace()
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
	if got := g.get("refresh.manager.blocked-since"); got != "" {
		t.Fatalf("blocked-since = %q after the line was freed, want cleared", got)
	}
}

// TestRefreshGuardDraftBlocksClear: a draft that appears after the handoff
// postpones /clear (D-1477). The state stays wrap-requested, the seat stays
// held past HoldMax, the busy notice comes once, and /clear comes clearIdleFor
// after the line is empty.
func TestRefreshGuardDraftBlocksClear(t *testing.T) {
	g := newRefreshRig(t)
	wrapAt := g.startWrap()
	g.p.screens["m1"] = "❯ a draft"
	g.after(time.Second)
	g.setHandoff("manager", g.now())
	g.after(clearIdleFor)
	g.must(g.tick())
	if got := len(g.sentTo("m1")); got != 1 {
		t.Fatalf("texts to m1 = %d over a draft, want only the wrap request", got)
	}
	g.requireState("manager", "wrap-requested")
	if got := g.get("refresh.manager.since"); got != ts(wrapAt) {
		t.Fatalf("since changed to %q", got)
	}
	g.after(10 * time.Minute)
	g.must(g.tick())
	g.after(time.Minute)
	g.must(g.tick())
	if len(g.p.notes) != 1 || len(g.sentTo("m1")) != 1 {
		t.Fatalf("notes %v texts %q, want one notification and no /clear", g.p.notes, g.sentTo("m1"))
	}
	g.after(clearIdleFor)
	g.must(g.tick())
	if got := g.get(seathold.HoldUntilKey("manager")); got != ts(g.now().Add(seathold.HoldRenew)) {
		t.Fatalf("hold-until = %q, want %q", got, ts(g.now().Add(seathold.HoldRenew)))
	}
	if g.now().Sub(wrapAt) < seathold.HoldMax {
		t.Fatalf("test clock %v after the wrap, want past HoldMax", g.now().Sub(wrapAt))
	}
	if held, err := seathold.Held(g.l, "manager", g.now()); err != nil || !held {
		t.Fatalf("Held = %v, %v past HoldMax with a postponed /clear, want true", held, err)
	}
	g.p.screens["m1"] = "❯"
	g.after(clearIdleFor)
	g.must(g.tick())
	g.after(clearIdleFor - time.Second)
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
	g.after(time.Second)
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear")
}

// TestRefreshClearWaitsFromHandoff: idle time before the handoff does not
// count; /clear goes out clearIdleFor after the stored handoff.
func TestRefreshClearWaitsFromHandoff(t *testing.T) {
	g := newRefreshRig(t)
	g.startWrap()
	g.after(3 * time.Minute)
	g.must(g.tick())
	g.setHandoff("manager", g.now())
	g.after(clearIdleFor - time.Second)
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
	g.after(time.Second)
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear")
}

// TestRefreshClearReadErrorKeepsNoHold: an input line that cannot be read
// stops the /clear but does not renew the hold.
func TestRefreshClearReadErrorKeepsNoHold(t *testing.T) {
	g := newRefreshRig(t)
	g.startWrap()
	g.after(time.Second)
	g.setHandoff("manager", g.now())
	g.p.readErr = errors.New("pane gone")
	g.after(clearIdleFor)
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
	if got := g.get(seathold.HoldUntilKey("manager")); got != "" {
		t.Fatalf("hold-until = %q after a read error, want none", got)
	}
}

// TestRefreshDimSuggestionIsTyped: a dim placeholder does not block either text.
func TestRefreshDimSuggestionIsTyped(t *testing.T) {
	g := newRefreshRig(t)
	g.p.screens["m1"] = "❯ \x1b[2mTry \"fix the bug\"\x1b[0m"
	g.startWrap()
	g.after(time.Second)
	g.setHandoff("manager", g.now())
	g.after(clearIdleFor)
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear")
}

// TestRefreshGuardReadErrorIsBusy: an input line that cannot be read counts as
// busy, so the wrap request is not typed.
func TestRefreshGuardReadErrorIsBusy(t *testing.T) {
	g := newRefreshRig(t)
	g.p.readErr = errors.New("pane gone")
	g.must(g.tick())
	g.after(refreshIdleFor)
	g.must(g.tick())
	if len(g.sentTo("m1")) != 0 {
		t.Fatalf("texts typed over an unreadable line: %q", g.sentTo("m1"))
	}
}

// TestRefreshSeatsAreIndependent: each seat has its own state and handoff.
func TestRefreshSeatsAreIndependent(t *testing.T) {
	g := newRefreshRig(t)
	g.pct["sess-a"] = 30
	g.must(g.tick())
	g.after(refreshIdleFor)
	g.must(g.tick())
	g.grace()
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
	g.requireSent("a1", wrapText("architect", 30, 1000000, "the models table"))
	g.after(time.Second)
	g.setHandoff("manager", g.now())
	g.after(clearIdleFor)
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear")
	g.requireSent("a1", wrapText("architect", 30, 1000000, "the models table"))
	g.requireState("manager", "cleared")
	g.requireState("architect", "wrap-requested")
}

// TestRefreshSeatWithoutPaneSkipped: an unset pane setting is skipped: no herdr
// call for it and no error.
func TestRefreshSeatWithoutPaneSkipped(t *testing.T) {
	g := newRefreshRig(t)
	g.set(architectPaneKey, "")
	g.must(g.tick())
	g.after(refreshIdleFor)
	g.must(g.tick())
	g.grace()
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
	for _, pane := range g.p.calls {
		if pane == "a1" || pane == "" {
			t.Fatalf("herdr was asked about pane %q", pane)
		}
	}
}

// TestRefreshHerdrErrorOtherSeatRuns: a herdr error for one seat is returned
// after the other seat has run.
func TestRefreshHerdrErrorOtherSeatRuns(t *testing.T) {
	g := newRefreshRig(t)
	g.pct["sess-a"] = 30
	g.p.sessionErr["m1"] = errors.New("herdr down")
	_ = g.tick() // the manager's error is returned here too; the architect's idle run starts
	g.after(refreshIdleFor)
	err := g.tick()
	if err == nil || !strings.Contains(err.Error(), "manager seat") {
		t.Fatalf("err = %v, want the manager seat error", err)
	}
	g.after(seathold.WrapGrace)
	_ = g.tick()
	g.requireSent("a1", wrapText("architect", 30, 1000000, "the models table"))
	if len(g.sentTo("m1")) != 0 {
		t.Fatalf("texts to m1 during a herdr error: %q", g.sentTo("m1"))
	}
}

// TestRefreshClaudeHomeSetting: the claude.home setting is used for the hook
// check and the transcript path; without it the default home is used.
func TestRefreshClaudeHomeSetting(t *testing.T) {
	g := newRefreshRig(t)
	g.set(claudeHomeKey, testHomeCustom)
	g.must(g.tick())
	g.after(refreshIdleFor)
	g.must(g.tick())
	if len(g.hookHomes) == 0 || g.hookHomes[len(g.hookHomes)-1] != testHomeCustom {
		t.Fatalf("hook homes = %v, want %s", g.hookHomes, testHomeCustom)
	}
	if !strings.HasPrefix(g.paths[len(g.paths)-1], projectsPrefix(testHomeCustom)) {
		t.Fatalf("transcript path = %q, want under %s", g.paths[len(g.paths)-1], testHomeCustom)
	}

	d := newRefreshRig(t)
	delete(d.l.settings, claudeHomeKey)
	d.must(d.tick())
	d.after(refreshIdleFor)
	d.must(d.tick())
	if d.hookHomes[len(d.hookHomes)-1] != testHomeDefault {
		t.Fatalf("hook home = %v, want the default home", d.hookHomes)
	}
}

// TestRefreshWindowOverride: refresh.window is passed to the measurer.
func TestRefreshWindowOverride(t *testing.T) {
	g := newRefreshRig(t)
	g.set(refreshWindowKey, "200000")
	var windows []int
	g.r.measure = func(path string, window int) (ctxmeter.Result, error) {
		windows = append(windows, window)
		return g.measure(path, window)
	}
	g.must(g.tick())
	if len(windows) == 0 || windows[0] != 200000 {
		t.Fatalf("windows = %v, want 200000", windows)
	}
}

// windowsSeen records the window the measurer is given, by session id.
func windowsSeen(g *refreshRig) map[string]int {
	got := map[string]int{}
	g.r.measure = func(path string, window int) (ctxmeter.Result, error) {
		got[strings.TrimSuffix(filepath.Base(path), ".jsonl")] = window
		return g.measure(path, window)
	}
	return got
}

// TestRefreshSeatWindowWins: refresh.<seat>.window replaces refresh.window for
// its seat; the other seat keeps the global window; the wrap text names the
// seat key as its source.
func TestRefreshSeatWindowWins(t *testing.T) {
	g := newRefreshRig(t)
	g.set(refreshWindowKey, "1000000")
	g.set(windowKey("manager"), "200000")
	got := windowsSeen(g)
	g.must(g.tick())
	if got["sess-m"] != 200000 || got["sess-a"] != 1000000 {
		t.Fatalf("windows = %v, want manager 200000 and architect 1000000", got)
	}
	g.after(refreshIdleFor)
	g.must(g.tick())
	g.grace()
	g.requireSent("m1", wrapText("manager", 30, 200000, "refresh.manager.window"))
}

// TestRefreshGlobalWindowBothSeats: refresh.window alone gives both seats the window.
func TestRefreshGlobalWindowBothSeats(t *testing.T) {
	g := newRefreshRig(t)
	g.set(refreshWindowKey, "200000")
	got := windowsSeen(g)
	g.must(g.tick())
	if got["sess-m"] != 200000 || got["sess-a"] != 200000 {
		t.Fatalf("windows = %v, want 200000 for both seats", got)
	}
}

// TestRefreshOneSeatWindowOnly: a window set for one seat only; the other seat
// gets 0, the ctxmeter table.
func TestRefreshOneSeatWindowOnly(t *testing.T) {
	g := newRefreshRig(t)
	g.set(windowKey("architect"), "500000")
	got := windowsSeen(g)
	g.must(g.tick())
	if got["sess-m"] != 0 || got["sess-a"] != 500000 {
		t.Fatalf("windows = %v, want manager 0 and architect 500000", got)
	}
}

// TestRefreshSeatWindowInvalidFallsBack: an invalid refresh.manager.window is
// ignored, and the manager gets refresh.window.
func TestRefreshSeatWindowInvalidFallsBack(t *testing.T) {
	for _, bad := range []string{"abc", "0", "-5", ""} {
		t.Run(bad, func(t *testing.T) {
			g := newRefreshRig(t)
			g.set(refreshWindowKey, "200000")
			g.set(windowKey("manager"), bad)
			got := windowsSeen(g)
			g.must(g.tick())
			if got["sess-m"] != 200000 || got["sess-a"] != 200000 {
				t.Fatalf("windows = %v, want 200000 for both seats", got)
			}
		})
	}
}

// TestRefreshNoWindowSetIsTable: with no window setting, both seats get 0.
func TestRefreshNoWindowSetIsTable(t *testing.T) {
	g := newRefreshRig(t)
	got := windowsSeen(g)
	g.must(g.tick())
	if got["sess-m"] != 0 || got["sess-a"] != 0 {
		t.Fatalf("windows = %v, want 0 for both seats", got)
	}
}

// TestRefreshUnlistedModelDefaultWindow: a manager or architect seat on a
// model that is in no table, with no window setting, is measured by the real
// ctxmeter at the 1M default: 300000 used tokens are 30 percent, so the seat
// wraps at its gate and the typed text names the 1M window and the default
// source; no unmeasured state, notification or warning appears.
func TestRefreshUnlistedModelDefaultWindow(t *testing.T) {
	for _, seat := range []struct {
		name, pane, sess string
	}{
		{"manager", "m1", "sess-m"},
		{"architect", "a1", "sess-a"},
	} {
		t.Run(seat.name, func(t *testing.T) {
			testenv.Home(t, t.TempDir())
			t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
			g := newRefreshRig(t)
			home := t.TempDir()
			g.set(claudeHomeKey, home)
			path, err := ctxmeter.TranscriptPath(home, testRepoDir, seat.sess)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			rec := `{"type":"assistant","message":{"model":"glm-5-3-flash","usage":{"input_tokens":300000}}}` + "\n"
			if err := os.WriteFile(path, []byte(rec), 0o600); err != nil {
				t.Fatal(err)
			}
			g.r = New(g.l, g.p, g.clock, ctxmeter.Measure, g.lastPrompt, g.hook, testHomeDefault, testSeats)
			// The seat under test has this transcript; the other seat has none.
			g.must(g.tick())
			g.after(refreshIdleFor)
			g.must(g.tick())
			g.grace()
			g.requireSent(seat.pane, wrapText(seat.name, 30, 1000000, "default"))
			if _, ok := g.l.settings[WindowUnknownKey(seat.name)]; ok {
				t.Fatalf("%s unmeasured state stored: %v", seat.name, g.l.settings)
			}
			if len(g.p.notes) != 0 {
				t.Fatalf("notes = %+v, want none", g.p.notes)
			}
		})
	}
}

// TestRefreshMeasureErrorOneWarning: an unreadable transcript gives one warning
// per seat and text, and nothing is sent.
func TestRefreshMeasureErrorOneWarning(t *testing.T) {
	g := newRefreshRig(t)
	g.measureErr["sess-m"] = ctxmeter.ErrUnreadable
	warnings := 0
	for i := 0; i < 4; i++ {
		if err := g.tick(); err != nil {
			warnings++
		}
		g.after(time.Minute)
	}
	if warnings != 1 || len(g.p.sent) != 0 {
		t.Fatalf("warnings = %d sent = %v, want 1 and nothing", warnings, g.p.sent)
	}
}

// TestRefreshFreshSessionNoWarning: no transcript or no usage yet is a fresh
// session, with no warning.
func TestRefreshFreshSessionNoWarning(t *testing.T) {
	g := newRefreshRig(t)
	g.measureErr["sess-m"] = ctxmeter.ErrNoUsage
	delete(g.pct, "sess-a")
	for i := 0; i < 3; i++ {
		if err := g.tick(); err != nil {
			t.Fatalf("tick %d: %v", i, err)
		}
		g.after(time.Minute)
	}
}

// TestRefresherKeysFromSeathold pins that the refresher reads and writes the
// seathold key names, so the hold and the refresher share one set of keys.
func TestRefresherKeysFromSeathold(t *testing.T) {
	g := newRefreshRig(t)
	g.must(g.tick())
	g.after(refreshIdleFor)
	g.must(g.tick())
	if len(g.l.replaces) != 1 {
		t.Fatalf("ReplaceSettings calls = %d, want 1", len(g.l.replaces))
	}
	set := g.l.replaces[0].set
	if set[seathold.StateKey("manager")] != seathold.StateWrapRequested {
		t.Errorf("state key %q = %q, want %q", seathold.StateKey("manager"), set[seathold.StateKey("manager")], seathold.StateWrapRequested)
	}
	if _, ok := set[seathold.SinceKey("manager")]; !ok {
		t.Errorf("the state write does not carry %q: %v", seathold.SinceKey("manager"), set)
	}

	// The refresher reads the same keys: a wrap-requested state older than
	// handoffWait, written under the seathold names, goes stuck.
	g.set(seathold.StateKey("manager"), seathold.StateWrapRequested)
	g.set(seathold.SinceKey("manager"), ts(g.now().Add(-handoffWait-time.Second)))
	g.set(wrapTypedKey("manager"), g.get(seathold.SinceKey("manager")))
	g.after(time.Second)
	g.must(g.tick())
	g.requireState("manager", "stuck")
}

// TestRefresherTypesDirect: the refresher's own wrap request, /clear and
// continue line go through Deliver, never the queue, even with a line waiting.
func TestRefresherTypesDirect(t *testing.T) {
	g := newRefreshRig(t)
	g.p.pending = 1 // a queued line waits for the seat
	clearAt := g.runToClear()
	g.confirmAt(clearAt.Add(time.Second))
	g.must(g.tick())
	direct := map[string]bool{}
	for _, s := range g.p.sent {
		if s.pane == "m1" {
			direct[s.text] = s.direct
		}
	}
	for _, text := range []string{wrapText("manager", 30, 1000000, "the models table"), "/clear", continueTextFor("manager", testSeats.ManagerRole, testSeats.Language, "")} {
		if !direct[text] {
			t.Errorf("%q was not typed through Deliver (direct)", text)
		}
	}
	if len(g.p.queued) != 0 {
		t.Errorf("the refresher queued %v behind the waiting line", g.p.queued)
	}
}

// TestAlertKeepsPrompt: the stuck notice to the peer goes through Prompt, so
// the peer's guard and hold apply to it.
func TestAlertKeepsPrompt(t *testing.T) {
	g := newRefreshRig(t)
	g.startWrap()
	g.after(10 * time.Minute)
	g.must(g.tick())
	found := false
	for _, s := range g.p.sent {
		if s.pane == "a1" {
			found = true
			if s.direct {
				t.Errorf("the stuck notice went through Deliver, want Prompt")
			}
		}
	}
	if !found {
		t.Fatal("the peer got no stuck notice")
	}
}

// TestWrapGraceOrder: the state write types nothing; the wrap text follows one
// WrapGrace later, past the MaxSend bound of a send that read the hold before it.
func TestWrapGraceOrder(t *testing.T) {
	g := newRefreshRig(t)
	g.must(g.tick())
	g.after(refreshIdleFor)
	g.must(g.tick())
	g.requireState("manager", "wrap-requested")
	if len(g.p.sent) != 0 {
		t.Fatalf("texts at the state write = %q, want none", g.sentTo("m1"))
	}
	g.after(seathold.WrapGrace - time.Second)
	g.must(g.tick())
	if got := g.sentTo("m1"); len(got) != 0 {
		t.Fatalf("texts before the grace = %q, want none", got)
	}
	g.after(time.Second)
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
	g.after(time.Second)
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
}

// TestSetStateIsOneWrite: a state change is one ReplaceSettings call carrying
// the state, the since and the cleared blocked time; a failed write changes nothing.
func TestSetStateIsOneWrite(t *testing.T) {
	g := newRefreshRig(t)
	g.must(g.tick())
	g.after(refreshIdleFor)
	g.must(g.tick())
	if len(g.l.replaces) != 1 {
		t.Fatalf("ReplaceSettings calls = %d, want 1", len(g.l.replaces))
	}
	set := g.l.replaces[0].set
	if set[seathold.StateKey("manager")] != seathold.StateWrapRequested {
		t.Errorf("state = %q, want %q", set[seathold.StateKey("manager")], seathold.StateWrapRequested)
	}
	if set[seathold.SinceKey("manager")] != ts(g.now()) {
		t.Errorf("since = %q, want %q", set[seathold.SinceKey("manager")], ts(g.now()))
	}
	if v, ok := set[blockedKey("manager")]; !ok || v != "" {
		t.Errorf("blocked key = %q, %v; want it set to empty", v, ok)
	}
	for _, k := range g.l.sets {
		if k == seathold.StateKey("manager") || k == seathold.SinceKey("manager") {
			t.Errorf("SetSetting wrote %q; the state and since are one write", k)
		}
	}

	g2 := newRefreshRig(t)
	g2.must(g2.tick())
	g2.after(refreshIdleFor)
	g2.l.replaceErr = errors.New("disk full")
	if err := g2.tick(); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("tick error = %v, want the store error", err)
	}
	if got := g2.get(seathold.StateKey("manager")); got != "" {
		t.Errorf("state = %q after a failed write, want unset", got)
	}
	if got := g2.get(seathold.SinceKey("manager")); got != "" {
		t.Errorf("since = %q after a failed write, want unset", got)
	}
	if len(g2.p.sent) != 0 {
		t.Fatalf("texts after a failed write = %q, want none", g2.sentTo("m1"))
	}
	g2.l.replaceErr = nil
	g2.must(g2.tick())
	if got := g2.get(seathold.StateKey("manager")); got != seathold.StateWrapRequested {
		t.Fatalf("state = %q after the retry, want %q", got, seathold.StateWrapRequested)
	}
	g2.after(seathold.WrapGrace - time.Second)
	g2.must(g2.tick())
	if len(g2.p.sent) != 0 {
		t.Fatalf("texts before the grace = %q, want none", g2.sentTo("m1"))
	}
	g2.after(time.Second)
	g2.must(g2.tick())
	g2.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
}
