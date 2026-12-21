package refresher

import (
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/seathold"
)

// pathsBySession maps session id -> the last transcript path the measurer was
// given, by rerouting the rig's measure through its recorder.
func pathsBySession(g *refreshRig) map[string]string {
	got := map[string]string{}
	g.r.measure = func(path string, window int) (ctxmeter.Result, error) {
		res, err := g.measure(path, window)
		got[strings.TrimSuffix(baseName(path), ".jsonl")] = path
		return res, err
	}
	return got
}

func baseName(path string) string {
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		return path[i+1:]
	}
	return path
}

// TestSeatClaudeHomeOverride: refresh.<seat>.claude-home measures one seat under
// its own Claude home and checks its hook there; the other seat keeps the
// repository's claude.home.
func TestSeatClaudeHomeOverride(t *testing.T) {
	g := newRefreshRig(t)
	g.set(homeKey("manager"), "/mh")
	paths := pathsBySession(g)
	g.must(g.tick())
	if !strings.HasPrefix(paths["sess-m"], "/mh/projects/") {
		t.Fatalf("manager transcript path = %q, want it under /mh", paths["sess-m"])
	}
	if !strings.HasPrefix(paths["sess-a"], "/h/projects/") {
		t.Fatalf("architect transcript path = %q, want it under the repo claude.home /h", paths["sess-a"])
	}
	g.after(refreshIdleFor)
	g.must(g.tick()) // the manager is at the gate: the hook check runs under its own home
	if len(g.hookHomes) == 0 || g.hookHomes[len(g.hookHomes)-1] != "/mh" {
		t.Fatalf("hook homes = %v, want the last check under /mh", g.hookHomes)
	}
}

// TestSeatClaudeHomePromptRead: the handoff/clear step reads the seat's last
// prompt from the seat's own home too: with refresh.manager.claude-home set the
// path handed to lastPrompt sits under /mh, and the /clear still runs.
func TestSeatClaudeHomePromptRead(t *testing.T) {
	g := newRefreshRig(t)
	g.set(homeKey("manager"), "/mh")
	g.startWrap()
	g.after(time.Second)
	g.setHandoff("manager", g.now())
	g.after(clearIdleFor)
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear")
	if len(g.promptPaths) == 0 {
		t.Fatal("the handoff step did not read the last prompt")
	}
	last := g.promptPaths[len(g.promptPaths)-1]
	if !strings.HasPrefix(last, "/mh/projects/") || !strings.HasSuffix(last, "sess-m.jsonl") {
		t.Fatalf("last-prompt path = %q, want the seat's own /mh transcript", last)
	}
}

// TestHomeForAgreesWithSharedResolver: the refresher's snapshot home (homeFor
// after readConfig) and the shared seathold.ClaudeHome answer the SAME home for
// every seat under the same settings — the two home readers cannot drift apart.
func TestHomeForAgreesWithSharedResolver(t *testing.T) {
	tests := []struct {
		name       string
		seatHomes  map[string]string // by seat; absent: unset
		claudeHome string            // "" with setClaude: absent
		setClaude  bool
	}{
		{"no seat homes", nil, "/h", true},
		{"manager absolute", map[string]string{"manager": "/mh"}, "/h", true},
		{"manager relative", map[string]string{"manager": "mh"}, "/h", true},
		{"manager empty", map[string]string{"manager": ""}, "/h", true},
		{"architect absolute", map[string]string{"architect": "/ah"}, "/h", true},
		{"both seats absolute", map[string]string{"manager": "/mh", "architect": "/ah"}, "/h", true},
		{"manager empty, architect relative", map[string]string{"manager": "", "architect": "rel"}, "/h", true},
		{"seat home, no claude.home", map[string]string{"manager": "/mh"}, "", false},
		{"no homes at all", nil, "", false},
		{"relative seat home, no claude.home", map[string]string{"architect": "rel"}, "", false},
		{"relative claude.home falls to default", nil, "rel-home", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := newRefreshRig(t)
			if tc.setClaude {
				g.set(claudeHomeKey, tc.claudeHome)
			} else {
				delete(g.l.settings, claudeHomeKey)
			}
			for seat, v := range tc.seatHomes {
				g.set(homeKey(seat), v)
			}
			cfg, err := g.r.readConfig()
			if err != nil {
				t.Fatalf("readConfig: %v", err)
			}
			fallback, err := seathold.ClaudeHomeFallback(g.l, "/default")
			if err != nil {
				t.Fatalf("ClaudeHomeFallback: %v", err)
			}
			for _, seat := range windowSeats {
				want, err := seathold.ClaudeHome(g.l, seat, fallback)
				if err != nil {
					t.Fatalf("ClaudeHome: %v", err)
				}
				if got := cfg.homeFor(seat); got != want {
					t.Errorf("homeFor(%s) = %q, shared resolver = %q: the two home readers disagree", seat, got, want)
				}
			}
		})
	}
}

// TestSeatClaudeHomeFallback: an unset, empty, non-absolute or relative
// refresh.<seat>.claude-home keeps the repository home for that seat; with no
// claude.home either, the seat's own home still wins over the default home.
func TestSeatClaudeHomeFallback(t *testing.T) {
	g := newRefreshRig(t)
	g.set(homeKey("manager"), "")
	g.set(homeKey("architect"), "relative/home")
	paths := pathsBySession(g)
	g.must(g.tick())
	if !strings.HasPrefix(paths["sess-m"], "/h/projects/") {
		t.Fatalf("empty seat home: manager path = %q, want it under /h", paths["sess-m"])
	}
	if !strings.HasPrefix(paths["sess-a"], "/h/projects/") {
		t.Fatalf("relative seat home: architect path = %q, want it under /h", paths["sess-a"])
	}

	d := newRefreshRig(t)
	delete(d.l.settings, claudeHomeKey)
	d.set(homeKey("manager"), "/mh")
	dpaths := pathsBySession(d)
	d.must(d.tick())
	if !strings.HasPrefix(dpaths["sess-m"], "/mh/projects/") {
		t.Fatalf("manager path = %q, want it under /mh without a repo claude.home", dpaths["sess-m"])
	}
	if !strings.HasPrefix(dpaths["sess-a"], "/default/projects/") {
		t.Fatalf("architect path = %q, want it under the default home", dpaths["sess-a"])
	}
	d.after(refreshIdleFor)
	d.must(d.tick())
	if d.hookHomes[len(d.hookHomes)-1] != "/mh" {
		t.Fatalf("hook homes = %v, want the manager's own /mh", d.hookHomes)
	}
	// The missing-transcript notice names the path under the seat's own home.
	n := &fakeNotifier{}
	e := newRefreshRig(t)
	e.r.WithNotifier(n, claimOn(e))
	e.set(homeKey("manager"), "/mh")
	e.measureErr["sess-m"] = ctxmeter.ErrNoTranscript
	_ = e.tick()
	if len(n.sent) != 1 || !strings.Contains(n.sent[0].text, "at /mh/projects/") {
		t.Fatalf("notices = %v, want the searched path under the seat's own home", n.sent)
	}
}

// switchRefreshHomeLedger answers claude.home with a different path on each
// read, so a tick that reads it more than once would split the seat fallbacks.
type switchRefreshHomeLedger struct {
	*fakeRefreshLedger
	homes []string
	reads int
}

func (l *switchRefreshHomeLedger) Setting(key string) (string, bool, error) {
	if key == claudeHomeKey {
		h := l.homes[len(l.homes)-1]
		if l.reads < len(l.homes) {
			h = l.homes[l.reads]
		}
		l.reads++
		return h, true, nil
	}
	return l.fakeRefreshLedger.Setting(key)
}

// TestReadConfigSamplesClaudeHomeOnce: readConfig reads claude.home once and
// every seat falls back to that same sampled value.
func TestReadConfigSamplesClaudeHomeOnce(t *testing.T) {
	g := newRefreshRig(t)
	l := &switchRefreshHomeLedger{fakeRefreshLedger: g.l, homes: []string{"/first", "/second"}}
	g.r.ledger = l
	cfg, err := g.r.readConfig()
	if err != nil {
		t.Fatalf("readConfig: %v", err)
	}
	if l.reads != 1 {
		t.Fatalf("claude.home reads = %d, want 1 per tick", l.reads)
	}
	if cfg.home != "/first" {
		t.Fatalf("cfg.home = %q, want the one sampled fallback /first", cfg.home)
	}
	for _, seat := range windowSeats {
		if got := cfg.homeFor(seat); got != "/first" {
			t.Errorf("homeFor(%s) = %q, want the one sampled fallback /first", seat, got)
		}
	}
}
