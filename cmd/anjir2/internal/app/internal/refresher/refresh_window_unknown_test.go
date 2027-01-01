package refresher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
)

// windowRig is a rig whose manager model has no table row; it is measured at
// the 1M default, and the architect is below its gate.
func windowRig(t *testing.T) *refreshRig {
	g := newRefreshRig(t)
	g.unknownWindow = true
	return g
}

// requireUnmeasured fails unless the manager's unmeasured state is want; an
// empty want is no state stored.
func (g *refreshRig) requireUnmeasured(want string) {
	g.t.Helper()
	if got, ok := g.l.settings[WindowUnknownKey("manager")]; got != want || ok != (want != "") {
		g.t.Fatalf("unmeasured state = %q (stored %v), want %q", got, ok, want)
	}
}

// TestWindowUnknownOncePerSession: a seat on a model with no table row is
// measured at the 1M default: the wrap text goes through Deliver at the gate,
// names the default source, stores no unmeasured state and sends no
// notification; a restarted refresher over the same ledger types nothing more
// for the same wrap request.
func TestWindowUnknownOncePerSession(t *testing.T) {
	g := windowRig(t)
	g.must(g.tick())
	g.requireUnmeasured("")
	g.requireSent("m1")
	g.after(refreshIdleFor)
	g.must(g.tick())
	g.requireState("manager", "wrap-requested")
	g.grace()
	want := wrapText("manager", 30, 1000000, "default")
	g.requireSent("m1", want)
	if !g.p.sent[0].direct {
		t.Fatal("the line went through the queue, want Deliver")
	}
	for i := 0; i < 3; i++ {
		g.after(time.Minute)
		g.must(g.tick())
	}
	g.requireSent("m1", want)
	g.requireUnmeasured("")
	if len(g.p.notes) != 0 {
		t.Fatalf("notes = %+v, want none", g.p.notes)
	}
	g.requireSent("a1")

	g.r = New(g.l, g.p, g.clock, g.measure, g.lastPrompt, g.hook, "/default", testSeats)
	g.must(g.tick())
	g.after(refreshIdleFor)
	g.must(g.tick())
	g.requireSent("m1", want)
	g.requireUnmeasured("")
}

// TestWindowUnknownNewModelWarnsAgain: another model with no table row in the
// same session is measured at the 1M default too: no warning, no unmeasured
// state and no notification, whatever the id, a long one and an empty one
// included; the wrap text names the default.
func TestWindowUnknownNewModelWarnsAgain(t *testing.T) {
	g := newRefreshRig(t)
	model := "glm-x"
	g.r = New(g.l, g.p, g.clock, func(string, int) (ctxmeter.Result, error) {
		return ctxmeter.Result{Used: 300000, Model: model}, ctxmeter.ErrUnknownWindow
	}, g.lastPrompt, g.hook, "/default", testSeats)
	prefix := strings.Repeat("g", 100)
	for _, m := range []string{"glm-x", "glm-y", "glm-x", prefix + strings.Repeat("a", 20), prefix + strings.Repeat("b", 20), ""} {
		model = m
		if err := g.tick(); err != nil {
			t.Fatalf("model %q: tick: %v", m, err)
		}
		g.requireUnmeasured("")
		if len(g.p.notes) != 0 {
			t.Fatalf("model %q: notes = %+v, want none", m, g.p.notes)
		}
	}
	g.after(refreshIdleFor)
	g.must(g.tick())
	g.grace()
	g.requireSent("m1", wrapText("manager", 30, 1000000, "default"))
	g.requireUnmeasured("")
}

// TestWindowUnknownLineWaitsForGuard: a draft on the input line holds the wrap
// request of a seat measured at the 1M default, as it holds any other wrap
// request; once the line is empty the wrap text names the default.
func TestWindowUnknownLineWaitsForGuard(t *testing.T) {
	g := windowRig(t)
	g.p.screens["m1"] = "❯ a draft"
	g.must(g.tick())
	g.after(refreshIdleFor)
	g.must(g.tick())
	g.requireSent("m1")
	if got := g.get("refresh.manager.state"); got != "" {
		t.Fatalf("state = %q over a draft, want unset", got)
	}
	g.requireUnmeasured("")
	if len(g.p.notes) != 0 {
		t.Fatalf("notes = %+v, want none", g.p.notes)
	}
	g.p.screens["m1"] = "❯"
	g.must(g.tick())
	g.grace()
	g.requireSent("m1", wrapText("manager", 30, 1000000, "default"))
}

// TestWindowUnknownNotifyRetried: a seat measured at the 1M default sends no
// unmeasured notification at all, so a hanging notification never holds its
// wrap text: no notification is tried and the wrap text goes out once.
func TestWindowUnknownNotifyRetried(t *testing.T) {
	g := windowRig(t)
	g.p.noteBlock = true
	g.must(g.tick())
	g.after(refreshIdleFor)
	g.must(g.tick())
	g.grace()
	g.requireSent("m1", wrapText("manager", 30, 1000000, "default"))
	if g.p.noteTries != 0 {
		t.Fatalf("notification tries = %d, want none for a measured seat", g.p.noteTries)
	}
	if len(g.p.notes) != 0 {
		t.Fatalf("notes = %+v, want none", g.p.notes)
	}
}

// TestWindowUnknownStateCleared: a seat measured at the 1M default never stores
// the unmeasured state, not with usage, not with no usage yet, not with a
// window setting and not with refresh off.
func TestWindowUnknownStateCleared(t *testing.T) {
	g := windowRig(t)
	g.must(g.tick())
	g.requireUnmeasured("")
	g.measureErr["sess-m"] = ctxmeter.ErrNoUsage
	g.must(g.tick())
	g.requireUnmeasured("")
	delete(g.measureErr, "sess-m")
	g.must(g.tick())
	g.requireUnmeasured("")
	g.set(windowKey("manager"), "1000000")
	g.must(g.tick())
	g.requireUnmeasured("")
	delete(g.l.settings, windowKey("manager"))
	g.must(g.tick())
	g.requireUnmeasured("")
	g.set(refreshSwitchKey, "off")
	g.must(g.tick())
	g.requireUnmeasured("")
}

// TestWindowUnknownModelSwitch: a real transcript whose model switches from an
// unlisted one (glm-5-3-flash) to one in the models table (claude-opus-5-5)
// mid-session is measured at the 1M default first and from the table after the
// switch; no unmeasured state is stored, and each wrap text names the source
// of the newest record's window.
func TestWindowUnknownModelSwitch(t *testing.T) {
	g := newRefreshRig(t)
	home := t.TempDir()
	g.set(claudeHomeKey, home)
	path, err := ctxmeter.TranscriptPath(home, testRepoDir, "sess-m")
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
	g.must(g.tick())
	g.requireUnmeasured("")
	g.after(refreshIdleFor)
	g.must(g.tick())
	g.grace()
	g.requireSent("m1", wrapText("manager", 30, 1000000, "default"))

	// The newest record names a model in the table: the table answers, and
	// the wrap text names it.
	write("claude-opus-5-5")
	h := newRefreshRig(t)
	h.set(claudeHomeKey, home)
	h.r = New(h.l, h.p, h.clock, ctxmeter.Measure, h.lastPrompt, h.hook, "/default", testSeats)
	h.must(h.tick())
	h.requireUnmeasured("")
	h.after(refreshIdleFor)
	h.must(h.tick())
	h.grace()
	h.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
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
