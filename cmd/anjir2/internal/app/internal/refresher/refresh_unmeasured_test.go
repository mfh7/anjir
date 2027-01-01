package refresher

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

// notice is one Notify call of the fake notifier.
type notice struct{ seat, pane, text string }

// fakeNotifier records every Notify call and fails each one while err is set.
type fakeNotifier struct {
	sent []notice
	err  error
}

func (f *fakeNotifier) Notify(_ context.Context, seat, pane, text string) error {
	f.sent = append(f.sent, notice{seat: seat, pane: pane, text: text})
	return f.err
}

// claimOn is a Claimer over the rig's fake ledger: insert-if-absent.
func claimOn(g *refreshRig) Claimer {
	return func(key, value string) (bool, error) {
		if _, ok := g.l.settings[key]; ok {
			return false, nil
		}
		g.l.settings[key] = value
		return true, nil
	}
}

// unmeasuredRig is a rig whose manager stays below the gate, with a notifier.
func unmeasuredRig(t *testing.T) (*refreshRig, *fakeNotifier) {
	g := newRefreshRig(t)
	g.pct["sess-m"] = 10
	n := &fakeNotifier{}
	g.r.WithNotifier(n, claimOn(g))
	return g, n
}

// piArchitect makes the architect pane a1 an idle pi session at path.
func piArchitect(g *refreshRig, path string) {
	g.p.sessions["a1"] = herdr.PaneSession{Exists: true, Agent: "pi", Status: "idle", SessionPath: path, Cwd: testRepoDir}
}

// TestUnmeasuredSeatToldOnce: an idle pi seat is told once, through the
// notifier, with the literal notice and one watchdog line; the literal key is
// stored; later ticks send nothing and nothing is typed.
func TestUnmeasuredSeatToldOnce(t *testing.T) {
	g, n := unmeasuredRig(t)
	piArchitect(g, "/s/one.jsonl")
	err := g.tick()
	if err == nil || !strings.Contains(err.Error(), "refresh: the architect seat (pane a1, agent pi) is not measured; it was told to write its handoff by hand") {
		t.Fatalf("first tick err = %v, want the one watchdog line", err)
	}
	for i := 0; i < 3; i++ {
		g.after(time.Minute)
		g.must(g.tick())
	}
	want := notice{seat: "architect", pane: "a1", text: "anjir2: refresh does not measure this architect seat's context. Its agent is pi, and only Claude Code sessions are measured, so no handoff request will come. Write your handoff by hand with `anjir2 handoff write --seat architect` before your context fills up."}
	if len(n.sent) != 1 || n.sent[0] != want {
		t.Fatalf("notices = %v, want one %v", n.sent, want)
	}
	if _, ok := g.l.settings["refresh.unmeasured.72a2ff0a2c2eefc7"]; !ok {
		t.Errorf("once-key refresh.unmeasured.72a2ff0a2c2eefc7 not stored: %v", g.l.settings)
	}
	if len(g.p.sent) != 0 {
		t.Errorf("typed %v, want nothing typed", g.p.sent)
	}
}

// TestUnmeasuredKeySurvivesRestart: a new refresher on the same ledger (a
// watchdog restart) does not repeat the notice; a new session path does.
func TestUnmeasuredKeySurvivesRestart(t *testing.T) {
	g, _ := unmeasuredRig(t)
	piArchitect(g, "/s/one.jsonl")
	_ = g.tick()
	n := &fakeNotifier{}
	g.r = New(g.l, g.p, g.clock, g.measure, g.lastPrompt, g.hook, testHomeDefault, testSeats).WithNotifier(n, claimOn(g))
	g.must(g.tick())
	if len(n.sent) != 0 {
		t.Fatalf("restart notices = %v, want none", n.sent)
	}
	piArchitect(g, "/s/two.jsonl")
	if err := g.tick(); err == nil {
		t.Fatal("new session: want the watchdog line")
	}
	if len(n.sent) != 1 {
		t.Fatalf("new session notices = %v, want one", n.sent)
	}
}

// TestUnmeasuredFailedSendNotRetried: a failed Notify (which may still have
// delivered) keeps its claimed key, prints one watchdog line and is never sent
// again.
func TestUnmeasuredFailedSendNotRetried(t *testing.T) {
	g, n := unmeasuredRig(t)
	n.err = errors.New("timeout")
	piArchitect(g, "/s/one.jsonl")
	err := g.tick()
	if err == nil || !strings.Contains(err.Error(), "the notice failed and is not sent again: timeout") {
		t.Fatalf("first tick err = %v, want the failure line", err)
	}
	n.err = nil
	for i := 0; i < 3; i++ {
		g.after(time.Minute)
		g.must(g.tick())
	}
	if len(n.sent) != 1 {
		t.Fatalf("Notify calls = %d, want 1 (no retry)", len(n.sent))
	}
	if _, ok := g.l.settings["refresh.unmeasured.72a2ff0a2c2eefc7"]; !ok {
		t.Error("once-key not kept after the failed send")
	}
}

// TestUnmeasuredClaimDecides: a key another owner holds sends nothing; a claim
// error sends nothing and is returned.
func TestUnmeasuredClaimDecides(t *testing.T) {
	g, n := unmeasuredRig(t)
	piArchitect(g, "/s/one.jsonl")
	g.l.settings["refresh.unmeasured.72a2ff0a2c2eefc7"] = "taken"
	g.must(g.tick())
	if len(n.sent) != 0 {
		t.Fatalf("notices = %v with the key taken, want none", n.sent)
	}
	g2, n2 := unmeasuredRig(t)
	piArchitect(g2, "/s/one.jsonl")
	g2.r.WithNotifier(n2, func(string, string) (bool, error) { return false, errors.New("locked") })
	if err := g2.tick(); err == nil || !strings.Contains(err.Error(), "claim the unmeasured notice: locked") {
		t.Fatalf("claim error tick = %v, want it returned", err)
	}
	if len(n2.sent) != 0 {
		t.Fatalf("notices = %v after a claim error, want none", n2.sent)
	}
}

// TestUnmeasuredKeyAndAgentText: the session id wins over the session path in
// the key, and a long agent name is cut in the notice.
func TestUnmeasuredKeyAndAgentText(t *testing.T) {
	g, _ := unmeasuredRig(t)
	g.p.sessions["a1"] = herdr.PaneSession{Exists: true, Agent: "codex", Status: "idle", SessionID: "sess-x", SessionPath: "/s/other.jsonl", Cwd: testRepoDir}
	_ = g.tick()
	if _, ok := g.l.settings["refresh.unmeasured.ec18988f7556bc3e"]; !ok {
		t.Fatalf("key from the session id not stored: %v", g.l.settings)
	}
	long := strings.Repeat("x", 40)
	g2, n2 := unmeasuredRig(t)
	g2.p.sessions["a1"] = herdr.PaneSession{Exists: true, Agent: long, Status: "idle", Cwd: testRepoDir}
	_ = g2.tick()
	if len(n2.sent) != 1 || !strings.Contains(n2.sent[0].text, "Its agent is "+strings.Repeat("x", 32)+"...,") {
		t.Fatalf("notices = %v, want the agent cut to 32 runes", n2.sent)
	}
}

// TestUnmeasuredEveryNonClaudeAgent: each agent other than claude is told.
func TestUnmeasuredEveryNonClaudeAgent(t *testing.T) {
	for _, agent := range []string{"pi", "codex", "opencode", "omp"} {
		t.Run(agent, func(t *testing.T) {
			g, n := unmeasuredRig(t)
			g.p.sessions["a1"] = herdr.PaneSession{Exists: true, Agent: agent, Status: "idle", Cwd: testRepoDir}
			_ = g.tick()
			if len(n.sent) != 1 || !strings.Contains(n.sent[0].text, "Its agent is "+agent+",") {
				t.Fatalf("notices = %v, want one for %s", n.sent, agent)
			}
		})
	}
}

// TestUnmeasuredSilentCases: a claude pane without a session id, a pane with
// no agent, a working or gone pi pane, an unset seat pane and a refresher
// without a notifier tell nothing and return no error.
func TestUnmeasuredSilentCases(t *testing.T) {
	pi := herdr.PaneSession{Exists: true, Agent: "pi", Status: "idle", SessionPath: "/s/one.jsonl", Cwd: testRepoDir}
	cases := map[string]herdr.PaneSession{
		"claude without session id": {Exists: true, Agent: "claude", Status: "idle", Cwd: testRepoDir},
		"no agent":                  withAgent(pi, ""),
		"pi working":                withStatus(pi, "working"),
		"pi blocked":                withStatus(pi, "blocked"),
		"gone":                      {},
	}
	for name, ps := range cases {
		t.Run(name, func(t *testing.T) {
			g, n := unmeasuredRig(t)
			g.p.sessions["a1"] = ps
			g.must(g.tick())
			if len(n.sent) != 0 {
				t.Fatalf("notices = %v, want none", n.sent)
			}
		})
	}
	t.Run("no seat pane", func(t *testing.T) {
		g, n := unmeasuredRig(t)
		delete(g.l.settings, architectPaneKey)
		piArchitect(g, "/s/one.jsonl")
		g.must(g.tick())
		if len(n.sent) != 0 {
			t.Fatalf("notices = %v, want none", n.sent)
		}
	})
	t.Run("no notifier", func(t *testing.T) {
		g := newRefreshRig(t)
		g.pct["sess-m"] = 10
		piArchitect(g, "/s/one.jsonl")
		g.must(g.tick())
		if len(g.l.settings) != 3 {
			t.Fatalf("settings = %v, want only the rig's three", g.l.settings)
		}
	})
}

// TestClaudeSeatMissingTranscriptNoticed: an idle claude seat whose transcript
// is not found gets the unmeasured notice once, naming the seat, the session
// and the searched path and saying no handoff request will come; the once-key
// is the same ledger key the non-claude notice claims; later ticks and a
// restart on the same ledger send nothing.
func TestClaudeSeatMissingTranscriptNoticed(t *testing.T) {
	g, n := unmeasuredRig(t)
	g.measureErr["sess-m"] = ctxmeter.ErrNoTranscript
	wantPath, perr := ctxmeter.TranscriptPath(testHomeH, testRepoDir, "sess-m")
	g.must(perr)
	err := g.tick()
	if err == nil || !strings.Contains(err.Error(), "refresh: the manager seat (pane m1) has no transcript at "+wantPath+", so it is not measured; it was told to write its handoff by hand") {
		t.Fatalf("first tick err = %v, want the one watchdog line naming the path", err)
	}
	want := "anjir2: refresh does not measure this manager seat's context. No transcript was found at " + wantPath + " for session sess-m, so no handoff request will come. Write your handoff by hand with `anjir2 handoff write --seat manager` before your context fills up."
	if len(n.sent) != 1 || n.sent[0].seat != "manager" || n.sent[0].pane != "m1" || n.sent[0].text != want {
		t.Fatalf("notices = %v, want one %q", n.sent, want)
	}
	if _, ok := g.l.settings[unmeasuredKey("m1", "claude", "sess-m")]; !ok {
		t.Errorf("once-key %s not stored: %v", unmeasuredKey("m1", "claude", "sess-m"), g.l.settings)
	}
	for i := 0; i < 3; i++ {
		g.after(time.Minute)
		g.must(g.tick())
	}
	if len(n.sent) != 1 {
		t.Fatalf("notices = %v after later ticks, want still one", n.sent)
	}
	n2 := &fakeNotifier{}
	g.r = New(g.l, g.p, g.clock, g.measure, g.lastPrompt, g.hook, testHomeDefault, testSeats).WithNotifier(n2, claimOn(g))
	g.must(g.tick())
	if len(n2.sent) != 0 {
		t.Fatalf("restart notices = %v, want none", n2.sent)
	}
}

// TestClaudeSeatErrNoUsageSilent: a session too young to have usage stays
// silent: no notice, no once-key claimed, no tick error.
func TestClaudeSeatErrNoUsageSilent(t *testing.T) {
	g, n := unmeasuredRig(t)
	g.measureErr["sess-m"] = ctxmeter.ErrNoUsage
	for i := 0; i < 3; i++ {
		g.must(g.tick())
		g.after(time.Minute)
	}
	if len(n.sent) != 0 {
		t.Fatalf("notices = %v, want none for a fresh session", n.sent)
	}
	if _, ok := g.l.settings[unmeasuredKey("m1", "claude", "sess-m")]; ok {
		t.Error("an ErrNoUsage session claimed the once-key, want none")
	}
}

// TestClaudeSeatMissingTranscriptNoNotifier: without a notifier a missing
// transcript stays silent, as the non-claude case does.
func TestClaudeSeatMissingTranscriptNoNotifier(t *testing.T) {
	g := newRefreshRig(t)
	g.pct["sess-m"] = 10
	g.measureErr["sess-m"] = ctxmeter.ErrNoTranscript
	g.must(g.tick())
	if len(g.l.settings) != 3 {
		t.Fatalf("settings = %v, want only the rig's three", g.l.settings)
	}
}
