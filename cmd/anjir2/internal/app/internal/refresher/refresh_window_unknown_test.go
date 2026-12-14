package refresher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
)

// windowRig is a rig whose manager model has no known window; the architect
// is measured through refresh.architect.window.
func windowRig(t *testing.T) *refreshRig {
	g := newRefreshRig(t)
	g.unknownWindow = true
	g.set(windowKey("architect"), "1000000")
	return g
}

// requireNotes fails unless the manager got n unmeasured notifications, each
// with the pane line's text.
func (g *refreshRig) requireNotes(n int, model string) {
	g.t.Helper()
	if len(g.p.notes) != n {
		g.t.Fatalf("notes = %+v, want %d", g.p.notes, n)
	}
	for _, note := range g.p.notes {
		if note.title != "anjir2: manager refresh is unmeasured" || note.body != windowUnknownText("manager", model) {
			g.t.Fatalf("note = %+v", note)
		}
	}
}

// requireUnmeasured fails unless the manager's unmeasured state is want; an
// empty want is no state stored.
func (g *refreshRig) requireUnmeasured(want string) {
	g.t.Helper()
	if got, ok := g.l.settings[WindowUnknownKey("manager")]; got != want || ok != (want != "") {
		g.t.Fatalf("unmeasured state = %q (stored %v), want %q", got, ok, want)
	}
}

// TestWindowUnknownOncePerSession: the user is notified at once and the idle
// pane gets one direct line, once per session; the state holds the model; a
// new session warns again; a restarted refresher stays silent for the same
// session; the old per-model watchdog warning still comes once.
func TestWindowUnknownOncePerSession(t *testing.T) {
	g := windowRig(t)
	text := windowUnknownText("manager", "claude-mystery")
	if err := g.tick(); err == nil || !strings.Contains(err.Error(), `[models."claude-mystery"]`) {
		t.Fatalf("first tick err = %v, want the per-model warning", err)
	}
	g.requireNotes(1, "claude-mystery")
	g.requireSent("m1")
	g.requireUnmeasured("claude-mystery")
	g.after(refreshIdleFor)
	g.must(g.tick())
	g.requireSent("m1", text)
	if !g.p.sent[0].direct {
		t.Fatal("the line went through the queue, want Deliver")
	}
	for i := 0; i < 3; i++ {
		g.after(time.Minute)
		g.must(g.tick())
	}
	g.requireSent("m1", text)
	g.requireNotes(1, "claude-mystery")
	g.requireSent("a1")

	ps := g.p.sessions["m1"]
	ps.SessionID = "sess-m2"
	g.p.sessions["m1"] = ps
	g.must(g.tick())
	g.requireSent("m1", text, text)
	g.requireNotes(2, "claude-mystery")

	g.r = New(g.l, g.p, g.clock, g.measure, g.lastPrompt, g.hook, "/default", testSeats)
	g.must(g.tick())
	g.after(refreshIdleFor)
	g.must(g.tick())
	g.requireSent("m1", text, text)
	g.requireNotes(2, "claude-mystery")
}

// TestWindowUnknownNewModelWarnsAgain: another unknown model in the same
// session is told again and replaces the stored model; the same session and
// model tell once while they stay the same, so a return to an earlier model
// after another one tells again. Two long ids that share their first 100 runes
// are told apart; the state shows the cut id, and an empty id as (none).
func TestWindowUnknownNewModelWarnsAgain(t *testing.T) {
	g := newRefreshRig(t)
	model := "glm-x"
	g.r = New(g.l, g.p, g.clock, func(string, int) (ctxmeter.Result, error) {
		return ctxmeter.Result{Model: model}, ctxmeter.ErrUnknownWindow
	}, g.lastPrompt, g.hook, "/default", testSeats)
	_ = g.tick()
	g.after(refreshIdleFor)
	prefix := strings.Repeat("g", 100)
	var want []string
	for _, c := range []struct{ model, state string }{
		{"glm-x", "glm-x"}, {"glm-y", "glm-y"}, {"glm-x", "glm-x"},
		{prefix + strings.Repeat("a", 20), prefix}, {prefix + strings.Repeat("b", 20), prefix}, {"", "(none)"},
	} {
		model = c.model
		_ = g.tick()
		want = append(want, windowUnknownText("manager", c.model))
		g.requireUnmeasured(c.state)
	}
	g.requireSent("m1", want...)
	if n := len(g.p.notes); n != 12 {
		t.Fatalf("notes = %d, want one per seat and model change", n)
	}
}

// TestWindowUnknownLineWaitsForGuard: a draft on the input line holds the
// line, as it holds the wrap request; the notification is not held.
func TestWindowUnknownLineWaitsForGuard(t *testing.T) {
	g := windowRig(t)
	g.p.screens["m1"] = "❯ a draft"
	_ = g.tick()
	g.after(refreshIdleFor)
	g.must(g.tick())
	g.requireSent("m1")
	g.requireNotes(1, "claude-mystery")
	g.p.screens["m1"] = "❯"
	g.must(g.tick())
	g.requireSent("m1", windowUnknownText("manager", "claude-mystery"))
}

// TestWindowUnknownNotifyRetried: a notification that hangs returns at the
// refresher's own bound as a failed send, warned about once, tried again on
// every tick and sent once it works; the pane line is not held by it.
func TestWindowUnknownNotifyRetried(t *testing.T) {
	g := windowRig(t)
	g.r.noteBound = 10 * time.Millisecond
	g.p.noteBlock = true
	if err := g.tick(); err == nil || !strings.Contains(err.Error(), "refresh manager seat: unmeasured note not sent, tried again next tick: context deadline exceeded") {
		t.Fatalf("first tick err = %v", err)
	}
	g.after(refreshIdleFor)
	g.must(g.tick())
	g.requireSent("m1", windowUnknownText("manager", "claude-mystery"))
	g.p.noteBlock = false
	g.must(g.tick())
	g.must(g.tick())
	if g.p.noteTries != 3 {
		t.Fatalf("notification tries = %d, want 3", g.p.noteTries)
	}
	g.requireNotes(1, "claude-mystery")
}

// TestWindowUnknownStateCleared: the state goes when the session has no usage
// yet, after a good measurement and when refresh is turned off.
func TestWindowUnknownStateCleared(t *testing.T) {
	g := windowRig(t)
	_ = g.tick()
	g.measureErr["sess-m"] = ctxmeter.ErrNoUsage
	g.must(g.tick())
	g.requireUnmeasured("")
	delete(g.measureErr, "sess-m")
	_ = g.tick()
	g.set(windowKey("manager"), "1000000")
	g.must(g.tick())
	g.requireUnmeasured("")
	delete(g.l.settings, windowKey("manager"))
	_ = g.tick()
	g.set(refreshSwitchKey, "off")
	g.must(g.tick())
	g.requireUnmeasured("")
}

// TestWindowUnknownModelSwitch: a real transcript whose model switches from an
// unknown one to a known one (claude-opus-5-5 in assets/models.toml) mid-session
// is measured with the known window from the newest record, the unmeasured
// state is cleared, and the wrap request comes at the gate.
func TestWindowUnknownModelSwitch(t *testing.T) {
	g := newRefreshRig(t)
	home := t.TempDir()
	g.set(claudeHomeKey, home)
	path, err := ctxmeter.TranscriptPath(home, "/repo", "sess-m")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	var records string
	write := func(model string) {
		records += `{"type":"assistant","message":{"model":"` + model + `","usage":{"input_tokens":300000}}}` + "\n"
		if err := os.WriteFile(path, []byte(records), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("glm-5-3-flash")
	g.r = New(g.l, g.p, g.clock, ctxmeter.Measure, g.lastPrompt, g.hook, "/default", testSeats)
	_ = g.tick()
	g.requireUnmeasured("glm-5-3-flash")
	write("claude-opus-5-5")
	g.after(refreshIdleFor)
	g.must(g.tick())
	g.requireUnmeasured("")
	g.grace()
	g.requireSent("m1", wrapText("manager", 30))
}

// TestWindowUnknownTextLiteral: the pane line, the status line, the key and the
// notification bound are literal; a model is quoted in the typed line, so a
// newline in it cannot end the line; a model past 100 runes is shown cut with
// no [models] fix; an empty one is shown as (none).
func TestWindowUnknownTextLiteral(t *testing.T) {
	const head = "anjir2: refresh cannot measure this session: the context window of model "
	for _, c := range []struct{ seat, model, want string }{
		{"manager", "a\nb", head + `"a\nb" is not known, so no handoff request will come. Run anjir2 set refresh.manager.window <tokens>, or add [models."a\nb"] window = <tokens> to .anjir2/project.toml.`},
		{"manager", strings.Repeat("é", 101), head + `"` + strings.Repeat("é", 100) + `" is not known, so no handoff request will come. Run anjir2 set refresh.manager.window <tokens>.`},
		{"architect", "", head + `(none) is not known, so no handoff request will come. Run anjir2 set refresh.architect.window <tokens>, or add [models.""] window = <tokens> to .anjir2/project.toml.`},
	} {
		if got := windowUnknownText(c.seat, c.model); got != c.want {
			t.Errorf("pane line = %q, want %q", got, c.want)
		}
	}
	if got, want := WindowUnknownLine("architect", "m"), "refresh: unmeasured (model m: window unknown; anjir2 set refresh.architect.window <tokens>)"; got != want {
		t.Errorf("status line = %q, want %q", got, want)
	}
	if got := WindowUnknownKey("manager"); got != "refresh.manager.unmeasured" {
		t.Errorf("key = %q", got)
	}
	if got := New(nil, nil, nil, nil, nil, nil, "", testSeats).noteBound; got != 5*time.Second {
		t.Errorf("notification bound = %v, want 5s", got)
	}
}
