package refresher

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/seathold"
)

// TestRefreshDoneCountsAsIdle: herdr reports done for a finished turn in an
// unfocused pane. The manager seat in done runs the whole path, as idle does.
func TestRefreshDoneCountsAsIdle(t *testing.T) {
	g := newRefreshRig(t)
	g.p.sessions["m1"] = withStatus(g.p.sessions["m1"], "done")
	g.runToClear()
	g.requireState("manager", "cleared")
}

// TestRefreshDonePeerGetsNotice: a peer seat in done receives the stuck notice
// like an idle peer does.
func TestRefreshDonePeerGetsNotice(t *testing.T) {
	g := newRefreshRig(t)
	g.p.sessions["a1"] = withStatus(g.p.sessions["a1"], "done")
	g.startWrap()
	g.after(10 * time.Minute)
	g.must(g.tick())
	noticeText := "anjir2: the manager session did not write its handoff within 10 minutes after the wrap request; no /clear was sent. Look at the manager pane."
	g.requireSent("a1", noticeText)
}

// TestRefreshPromptBeforeHandoffClears: a user prompt before the handoff does
// not make it stale; /clear is typed.
func TestRefreshPromptBeforeHandoffClears(t *testing.T) {
	for _, tc := range []struct {
		name string
		at   func(now time.Time) time.Time // the prompt time, given the handoff time
	}{
		{"an hour before", func(h time.Time) time.Time { return h.Add(-time.Hour) }},
		{"equal to the handoff", func(h time.Time) time.Time { return h }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newRefreshRig(t)
			g.startWrap()
			g.after(time.Second)
			handoffAt := g.now()
			g.setHandoff("manager", handoffAt)
			g.promptAt("sess-m", tc.at(handoffAt))
			g.after(clearIdleFor)
			g.must(g.tick())
			g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear")
			g.requireState("manager", "cleared")
		})
	}
}

// TestRefreshZeroPromptClears: a transcript with no user prompt at all is not
// stale; /clear is typed.
func TestRefreshZeroPromptClears(t *testing.T) {
	g := newRefreshRig(t)
	g.promptAt("sess-m", time.Time{})
	g.runToClear()
	g.requireState("manager", "cleared")
}

// TestRefreshStaleHandoffRewraps: a prompt after the handoff makes it stale.
// Nothing is cleared; one new wrap request is typed and the seat waits for a
// handoff from then on. A newer handoff with no later prompt clears.
func TestRefreshStaleHandoffRewraps(t *testing.T) {
	for _, status := range []string{"idle", "done"} {
		t.Run(status, func(t *testing.T) {
			g := newRefreshRig(t)
			g.p.sessions["m1"] = withStatus(g.p.sessions["m1"], status)
			g.startWrap()
			g.after(time.Second)
			g.setHandoff("manager", g.now())
			g.after(time.Second)
			g.promptAt("sess-m", g.now())
			g.after(clearIdleFor)
			g.must(g.tick())
			rewrapAt := g.now()
			g.grace()
			g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), wrapText("manager", 30, 1000000, "the models table"))
			g.requireState("manager", "wrap-requested")
			if got := g.get("refresh.manager.since"); got != ts(rewrapAt) {
				t.Fatalf("since after the new wrap request = %q, want %q", got, ts(rewrapAt))
			}

			g.after(time.Second)
			g.setHandoff("manager", g.now())
			g.after(clearIdleFor)
			g.must(g.tick())
			g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), wrapText("manager", 30, 1000000, "the models table"), "/clear")
			g.requireState("manager", "cleared")
		})
	}
}

// TestRefreshStaleHandoffWaits: refreshIdleFor of idle starts the new request
// for a stale handoff. Its text follows a WrapGrace later, also when the pane
// worked in between.
func TestRefreshStaleHandoffWaits(t *testing.T) {
	wrap := wrapText("manager", 30, 1000000, "the models table")
	for _, tc := range []struct {
		name  string
		stale bool
		idle  time.Duration
		asked bool // a new wrap request started at the last tick
		sent  []string
	}{
		{"stale, just under the request's wait", true, refreshIdleFor - time.Second, false, []string{wrap}},
		{"stale, at the request's wait", true, refreshIdleFor, true, []string{wrap}},
		{"current, at the request's wait", false, refreshIdleFor, false, []string{wrap}},
		{"current, just under the clear's wait", false, clearIdleFor - time.Second, false, []string{wrap}},
		{"current, at the clear's wait", false, clearIdleFor, false, []string{wrap, "/clear"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newRefreshRig(t)
			g.startWrap()
			g.after(seathold.WrapGrace)
			// A turn that ends now: the idle time starts at the next idle tick.
			idle := g.p.sessions["m1"]
			g.p.sessions["m1"] = withStatus(idle, "working")
			g.must(g.tick())
			g.setHandoff("manager", g.now())
			if tc.stale {
				g.after(time.Second)
				g.promptAt("sess-m", g.now())
			}
			g.p.sessions["m1"] = idle
			g.must(g.tick())
			g.after(tc.idle)
			g.must(g.tick())
			g.requireSent("m1", tc.sent...)
			if asked := g.get("refresh.manager.since") == ts(g.now()) && g.get("refresh.manager.state") == "wrap-requested"; asked != tc.asked {
				t.Fatalf("asked again = %v, want %v", asked, tc.asked)
			}
			if !tc.asked {
				return
			}
			g.p.sessions["m1"] = withStatus(idle, "working")
			g.after(seathold.WrapGrace)
			g.must(g.tick())
			g.requireSent("m1", tc.sent...)
			g.p.sessions["m1"] = idle
			g.must(g.tick())
			g.requireSent("m1", wrap, wrap)
		})
	}
}

// TestRefreshStaleHandoffNeedsNewHandoffAfterRewrap: after the new wrap
// request, the old handoff does not clear again, however long the seat waits.
func TestRefreshStaleHandoffNeedsNewHandoffAfterRewrap(t *testing.T) {
	g := newRefreshRig(t)
	g.startWrap()
	g.after(time.Second)
	g.setHandoff("manager", g.now())
	g.after(time.Second)
	g.promptAt("sess-m", g.now())
	g.after(clearIdleFor)
	g.must(g.tick())
	for i := 0; i < 5; i++ {
		g.after(time.Minute)
		g.must(g.tick())
	}
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), wrapText("manager", 30, 1000000, "the models table"))
	g.requireState("manager", "wrap-requested")
}

// TestRefreshStaleHandoffNothingTypedWhenBusy: a stale handoff with the pane
// not waiting for input, or with a draft in the input line, types nothing and
// leaves the state as it was.
func TestRefreshStaleHandoffNothingTypedWhenBusy(t *testing.T) {
	tests := map[string]func(g *refreshRig){
		"pane working": func(g *refreshRig) {
			g.p.sessions["m1"] = withStatus(g.p.sessions["m1"], "working")
		},
		"input line holds a draft": func(g *refreshRig) {
			g.p.screens["m1"] = "❯ a draft"
		},
	}
	for name, busy := range tests {
		t.Run(name, func(t *testing.T) {
			g := newRefreshRig(t)
			wrapAt := g.startWrap()
			g.after(time.Second)
			g.setHandoff("manager", g.now())
			g.after(time.Second)
			g.promptAt("sess-m", g.now())
			busy(g)
			g.after(clearIdleFor)
			g.must(g.tick())
			g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
			g.requireState("manager", "wrap-requested")
			if got := g.get("refresh.manager.since"); got != ts(wrapAt) {
				t.Fatalf("since changed to %q, want %q", got, ts(wrapAt))
			}
		})
	}
}

// TestRefreshTranscriptErrorWarnsOnce: a transcript that cannot be read types
// nothing and returns one warning across several ticks.
func TestRefreshTranscriptErrorWarnsOnce(t *testing.T) {
	g := newRefreshRig(t)
	g.startWrap()
	g.promptErr = errors.New("permission denied")
	g.after(time.Second)
	g.setHandoff("manager", g.now())
	g.after(clearIdleFor)
	var warnings []error
	for i := 0; i < 5; i++ {
		if err := g.tick(); err != nil {
			warnings = append(warnings, err)
		}
		g.after(time.Minute)
	}
	if len(warnings) != 1 {
		t.Fatalf("warnings = %v, want exactly one", warnings)
	}
	want := "refresh: cannot check the manager seat transcript for new input: permission denied"
	if warnings[0].Error() != want {
		t.Fatalf("warning = %q, want %q", warnings[0].Error(), want)
	}
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
	g.requireState("manager", "wrap-requested")
}

// TestRefreshUnreadableTranscriptPathWarns: a seat whose transcript path cannot
// be built is treated the same way: no /clear, one warning.
func TestRefreshUnreadableTranscriptPathWarns(t *testing.T) {
	g := newRefreshRig(t)
	g.startWrap()
	g.p.sessions["m1"] = withCwd(g.p.sessions["m1"], "relative/cwd")
	g.after(time.Second)
	g.setHandoff("manager", g.now())
	g.after(clearIdleFor)
	var warnings int
	for i := 0; i < 3; i++ {
		if err := g.tick(); err != nil {
			warnings++
			if !strings.Contains(err.Error(), "cannot check the manager seat transcript for new input") {
				t.Fatalf("warning = %v", err)
			}
		}
	}
	if warnings != 1 {
		t.Fatalf("warnings = %d, want one", warnings)
	}
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
}

// TestRefreshStuckStaleHandoffRewraps: a stuck seat with a handoff that a
// prompt has overtaken sends a new wrap request, not /clear.
func TestRefreshStuckStaleHandoffRewraps(t *testing.T) {
	g := newRefreshRig(t)
	g.startWrap()
	g.after(10 * time.Minute)
	g.must(g.tick())
	g.requireState("manager", "stuck")
	g.after(time.Second)
	g.setHandoff("manager", g.now())
	g.after(time.Second)
	g.promptAt("sess-m", g.now())
	g.after(clearIdleFor)
	g.must(g.tick())
	g.requireState("manager", "wrap-requested")
	g.after(seathold.WrapGrace)
	g.must(g.tick())
	g.grace()
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), wrapText("manager", 30, 1000000, "the models table"))
	g.requireState("manager", "wrap-requested")
}

// TestRefreshStuckPromptBeforeHandoffClears: a stuck seat whose handoff is
// newer than its last prompt clears as before.
func TestRefreshStuckPromptBeforeHandoffClears(t *testing.T) {
	g := newRefreshRig(t)
	g.startWrap()
	g.after(10 * time.Minute)
	g.must(g.tick())
	g.requireState("manager", "stuck")
	g.after(time.Second)
	g.promptAt("sess-m", g.now())
	g.after(time.Second)
	g.setHandoff("manager", g.now())
	g.after(clearIdleFor)
	g.must(g.tick())
	g.requireState("manager", "wrap-requested")
	g.after(seathold.WrapGrace)
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear")
	g.requireState("manager", "cleared")
}

// withCwd returns the pane session with another working directory.
func withCwd(p herdr.PaneSession, cwd string) herdr.PaneSession {
	p.Cwd = cwd
	return p
}
