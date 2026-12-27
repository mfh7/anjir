package refresher

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

func unreadKeyTouched(calls []ledgerCall, seat string) bool {
	key := UnreadKey(seat)
	for _, c := range calls {
		if _, ok := c.set[key]; ok {
			return true
		}
		for _, k := range c.del {
			if k == key {
				return true
			}
		}
	}
	return false
}

func unreadSetCalls(calls []ledgerCall, seat string) int {
	key := UnreadKey(seat)
	n := 0
	for _, c := range calls {
		if _, ok := c.set[key]; ok {
			n++
		}
	}
	return n
}

// unreadMarkDeleted reports whether the call that stores the unread payload
// also deletes the shown mark.
func unreadMarkDeleted(calls []ledgerCall, seat string) bool {
	key, shown := UnreadKey(seat), UnreadShownKey(seat)
	for _, c := range calls {
		if _, ok := c.set[key]; !ok {
			continue
		}
		for _, k := range c.del {
			if k == shown {
				return true
			}
		}
	}
	return false
}

func repeat(n int, s string) string { return strings.Repeat(s, n) }

func TestSelectUnread(t *testing.T) {
	payload := func(texts []string, carried int) string {
		kept, leftOut := selectUnread(texts, carried)
		return unreadPayload(kept, leftOut)
	}
	t.Run("all fit kept whole in transcript order", func(t *testing.T) {
		texts := []string{"first report", "second report", "third report"}
		want := "first report\n\n---\n\nsecond report\n\n---\n\nthird report"
		if got := payload(texts, 0); got != want {
			t.Errorf("payload = %q, want %q", got, want)
		}
	})
	t.Run("no texts", func(t *testing.T) {
		if got := payload(nil, 0); got != "" {
			t.Errorf("payload = %q, want empty", got)
		}
	})
	t.Run("singular left-out line", func(t *testing.T) {
		texts := []string{repeat(6000, "o"), "newest"}
		want := "(1 older report left out)\nnewest"
		if got := payload(texts, 0); got != want {
			t.Errorf("payload = %q, want %q", got, want)
		}
	})
	t.Run("walk stops at the first text that does not fit", func(t *testing.T) {
		texts := []string{"tiny", repeat(6000, "h"), "newest"}
		want := "(2 older reports left out)\nnewest"
		if got := payload(texts, 0); got != want {
			t.Errorf("payload = %q, want %q", got, want)
		}
	})
	t.Run("exactly 6000 kept whole and one byte more leaves the oldest out", func(t *testing.T) {
		atLimit := []string{repeat(3000, "a"), repeat(6000-7-3000, "b")}
		if got, want := payload(atLimit, 0), strings.Join(atLimit, "\n\n---\n\n"); got != want {
			t.Fatalf("at the limit = %q, want %q", got, want)
		}
		over := []string{repeat(3000, "a"), repeat(6000-7-3000+1, "b")}
		got := payload(over, 0)
		want := "(1 older report left out)\n" + over[1]
		if got != want {
			t.Errorf("one byte more = %q, want %q", got, want)
		}
	})
	t.Run("single text over budget is cut at a rune start", func(t *testing.T) {
		text := repeat(5993, "a") + "é" + repeat(10, "b")
		got := payload([]string{text}, 0)
		want := repeat(5993, "a") + "\n[cut]"
		if got != want {
			t.Errorf("cut = %q, want %q", got, want)
		}
		if !utf8.ValidString(got) {
			t.Error("the cut split a multi-byte rune")
		}
		if len(got) > unreadBudget {
			t.Errorf("cut result is %d bytes, over %d", len(got), unreadBudget)
		}
	})
	t.Run("cut counts the left-out line and whole runes", func(t *testing.T) {
		line := "(1 older report left out)\n"
		got := payload([]string{"old", repeat(4000, "é")}, 0)
		if !strings.HasPrefix(got, line) || !strings.HasSuffix(got, "\n[cut]") {
			t.Fatalf("cut result = %q, want the left-out line first and [cut] last", got)
		}
		if len(got) > unreadBudget {
			t.Errorf("cut result is %d bytes, over %d", len(got), unreadBudget)
		}
		if !utf8.ValidString(got) {
			t.Error("the cut split a multi-byte rune")
		}
		avail := unreadBudget - len(line) - len("\n[cut]")
		wantBody := repeat(avail/2, "é")
		body := strings.TrimSuffix(strings.TrimPrefix(got, line), "\n[cut]")
		if body != wantBody {
			t.Errorf("cut body has %d bytes, want %d", len(body), len(wantBody))
		}
	})
	t.Run("texts with left-out lines never exceed the budget", func(t *testing.T) {
		for _, texts := range [][]string{
			{repeat(3001, "x"), repeat(2999, "y"), "z"},
			{repeat(100, "a"), repeat(5999, "b"), repeat(2, "c")},
			{repeat(5900, "a"), repeat(5900, "b"), repeat(5900, "c")},
		} {
			got := payload(texts, 0)
			if len(got) > unreadBudget {
				t.Errorf("len(payload) = %d, over %d", len(got), unreadBudget)
			}
			if texts[len(texts)-1] != "" && !strings.Contains(got, texts[len(texts)-1]) {
				t.Errorf("result %q lost the newest text", got)
			}
		}
	})
	t.Run("kept texts and count of a plain result", func(t *testing.T) {
		texts := []string{"first report", "second report", "third report"}
		kept, leftOut := selectUnread(texts, 0)
		if !reflect.DeepEqual(kept, texts) {
			t.Errorf("kept = %q, want %q", kept, texts)
		}
		if leftOut != 0 {
			t.Errorf("left out = %d, want 0", leftOut)
		}
	})
	t.Run("carried 2 with all texts fitting keeps all and returns 2", func(t *testing.T) {
		texts := []string{"first report", "second report"}
		kept, leftOut := selectUnread(texts, 2)
		if !reflect.DeepEqual(kept, texts) {
			t.Errorf("kept = %q, want %q", kept, texts)
		}
		if leftOut != 2 {
			t.Errorf("left out = %d, want 2", leftOut)
		}
		want := unreadLeftOutLine(2) + strings.Join(texts, unreadSep)
		if got := unreadPayload(kept, leftOut); got != want {
			t.Errorf("payload = %q, want %q", got, want)
		}
	})
	t.Run("carried 2 with one more text left out says 3", func(t *testing.T) {
		texts := []string{repeat(6000, "o"), "newest"}
		kept, leftOut := selectUnread(texts, 2)
		if want := []string{"newest"}; !reflect.DeepEqual(kept, want) {
			t.Errorf("kept = %q, want %q", kept, want)
		}
		if leftOut != 3 {
			t.Errorf("left out = %d, want 3", leftOut)
		}
		want := "(3 older reports left out)\nnewest"
		if got := unreadPayload(kept, leftOut); got != want {
			t.Errorf("payload = %q, want %q", got, want)
		}
	})
	t.Run("no texts returns the carried count and an empty payload", func(t *testing.T) {
		kept, leftOut := selectUnread(nil, 2)
		if len(kept) != 0 {
			t.Errorf("kept = %q, want none", kept)
		}
		if leftOut != 2 {
			t.Errorf("left out = %d, want 2", leftOut)
		}
		if got := unreadPayload(nil, 0); got != "" {
			t.Errorf("unreadPayload(nil, 0) = %q, want empty", got)
		}
		if got := unreadPayload(nil, 2); got != "" {
			t.Errorf("unreadPayload(nil, 2) = %q, want empty", got)
		}
	})
	t.Run("round trip of a plain result", func(t *testing.T) {
		texts := []string{"tiny", repeat(6000, "h"), "newest"}
		kept, leftOut := selectUnread(texts, 0)
		kept2, leftOut2 := selectUnread(kept, leftOut)
		if !reflect.DeepEqual(kept2, kept) || leftOut2 != leftOut {
			t.Fatalf("round trip = %q, %d, want %q, %d", kept2, leftOut2, kept, leftOut)
		}
		if got, want := unreadPayload(kept2, leftOut2), unreadPayload(kept, leftOut); got != want {
			t.Errorf("round trip payload = %q, want %q", got, want)
		}
	})
	t.Run("round trip of a cut result", func(t *testing.T) {
		texts := []string{"old", repeat(4000, "é")}
		kept, leftOut := selectUnread(texts, 0)
		if len(kept) != 1 || !strings.HasSuffix(kept[len(kept)-1], "\n[cut]") {
			t.Fatalf("kept = %q, want one cut text ending with [cut]", kept)
		}
		line := unreadLeftOutLine(leftOut)
		if line == "" || !strings.HasPrefix(unreadPayload(kept, leftOut), line) {
			t.Fatalf("payload = %q, want the left-out line first", unreadPayload(kept, leftOut))
		}
		for _, text := range kept {
			if strings.Contains(text, line) {
				t.Errorf("kept text %q holds the left-out line", text)
			}
		}
		kept2, leftOut2 := selectUnread(kept, leftOut)
		if !reflect.DeepEqual(kept2, kept) || leftOut2 != leftOut {
			t.Fatalf("round trip = %q, %d, want %q, %d", kept2, leftOut2, kept, leftOut)
		}
		if got, want := unreadPayload(kept2, leftOut2), unreadPayload(kept, leftOut); got != want {
			t.Errorf("round trip payload = %q, want %q", got, want)
		}
	})
}

func TestRefreshStoresUnreadBeforeClear(t *testing.T) {
	const want = "first report\n\n---\n\nsecond report"
	texts := []string{"first report", "second report"}
	for _, tc := range []struct {
		name, seat, pane, sess string
		preset                 bool
	}{
		{"manager replaces a stored payload", "manager", "m1", "sess-m", true},
		{"architect writes no unread key", "architect", "a1", "sess-a", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newRefreshRig(t)
			if tc.preset {
				g.set(UnreadKey("manager"), "old unread payload")
			}
			reads := 0
			g.r.lastUnread = func(string) ([]string, bool, error) {
				reads++
				return texts, false, nil
			}
			if tc.seat == "architect" {
				g.pct[tc.sess] = 30
			}
			check := &unreadCheckPanes{Panes: g.p, t: t, l: g.l, seat: tc.seat, want: want}
			g.r.panes = check
			g.must(g.tick())
			g.after(refreshIdleFor)
			g.must(g.tick())
			g.grace()
			g.requireSent(tc.pane, wrapText(tc.seat, 30, 1000000, "the models table"))
			g.after(time.Second)
			g.setHandoff(tc.seat, g.now())
			g.after(clearIdleFor)
			g.must(g.tick())
			g.requireState(tc.seat, "cleared")
			g.requireSent(tc.pane, wrapText(tc.seat, 30, 1000000, "the models table"), "/clear")
			if tc.seat == "manager" {
				if reads != 1 {
					t.Errorf("unread reader calls = %d, want 1", reads)
				}
				if got := g.get(UnreadKey("manager")); got != want {
					t.Errorf("stored unread = %q, want %q", got, want)
				}
				if _, ok := g.l.settings[UnreadKey("architect")]; ok {
					t.Errorf("manager clear wrote %q", UnreadKey("architect"))
				}
				if n := unreadSetCalls(g.l.replaces, "manager"); n != 1 {
					t.Errorf("unread writes = %d, want 1", n)
				}
				if !unreadMarkDeleted(g.l.replaces, "manager") {
					t.Errorf("the unread store did not delete %q", UnreadShownKey("manager"))
				}
			} else {
				if reads != 0 {
					t.Errorf("architect clear called the manager unread reader %d times", reads)
				}
				for _, seat := range []string{"manager", "architect"} {
					if unreadKeyTouched(g.l.replaces, seat) {
						t.Errorf("architect clear wrote %q", UnreadKey(seat))
					}
				}
			}
		})
	}
}

type unreadCheckPanes struct {
	Panes
	t    *testing.T
	l    *fakeRefreshLedger
	seat string
	want string
}

func (p *unreadCheckPanes) Deliver(ctx context.Context, pane, text string) error {
	if text == clearText {
		if p.seat == "manager" {
			if got := p.l.settings[UnreadKey("manager")]; got != p.want {
				p.t.Errorf("unread at /clear = %q, want %q", got, p.want)
			}
		} else {
			for _, seat := range []string{"manager", "architect"} {
				if _, ok := p.l.settings[UnreadKey(seat)]; ok {
					p.t.Errorf("architect clear stored %q", UnreadKey(seat))
				}
			}
		}
	}
	return p.Panes.Deliver(ctx, pane, text)
}

func TestRefreshUnreadEmptied(t *testing.T) {
	noTranscript := fmt.Errorf("%w: missing", ctxmeter.ErrNoTranscript)
	unreadable := fmt.Errorf("%w: damaged transcript", ctxmeter.ErrUnreadable)
	const reportWarn = "refresh: cannot read the reports of the manager seat:"

	for _, tc := range []struct {
		name     string
		texts    []string
		readErr  error
		stored   bool
		wantWarn bool
		badPath  bool
	}{
		{"no texts, key stored", nil, nil, true, false, false},
		{"no texts, nothing stored", nil, nil, false, false, false},
		{"no transcript, key stored", nil, noTranscript, true, false, false},
		{"no transcript, nothing stored", nil, noTranscript, false, false, false},
		{"unreadable, key stored", nil, unreadable, true, true, false},
		{"unreadable, nothing stored", nil, unreadable, false, true, false},
		{"bad path, key stored", nil, nil, true, true, true},
		{"bad path, nothing stored", nil, nil, false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newRefreshRig(t)
			if tc.stored {
				g.set(UnreadKey("manager"), "old unread payload")
			}
			if tc.badPath {
				cfg, err := g.r.readConfig()
				if err != nil {
					t.Fatal(err)
				}
				ps := withCwd(g.p.sessions["m1"], "relative/cwd")
				warn, err := g.r.storeUnread("manager", cfg, ps)
				if err != nil {
					t.Fatalf("storeUnread error = %v", err)
				}
				if warn == nil || !strings.Contains(warn.Error(), reportWarn) {
					t.Fatalf("warning = %v, want one naming the manager reports", warn)
				}
				if len(g.sentTo("m1")) != 0 {
					t.Fatalf("sent = %q, want no /clear", g.sentTo("m1"))
				}
			} else {
				g.r.lastUnread = func(string) ([]string, bool, error) {
					return tc.texts, false, tc.readErr
				}
				if tc.wantWarn {
					g.r.panes = &failOnceDeliverPanes{Panes: g.p, text: clearText, err: errors.New("clear send failed")}
				}
				g.startWrap()
				g.after(time.Second)
				g.setHandoff("manager", g.now())
				g.after(clearIdleFor)
				first := g.tick()
				if tc.wantWarn {
					if first == nil || !strings.Contains(first.Error(), reportWarn) {
						t.Fatalf("first tick error = %v, want the reports warning", first)
					}
					g.must(g.tick())
				} else {
					g.must(first)
				}
				g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear")
				g.requireState("manager", "cleared")
			}
			if _, ok := g.l.settings[UnreadKey("manager")]; ok {
				t.Errorf("unread key still stored: %v", g.l.settings[UnreadKey("manager")])
			}
			if seen := unreadKeyTouched(g.l.replaces, "manager"); seen != tc.stored {
				t.Errorf("unread key written = %v, want %v", seen, tc.stored)
			}
		})
	}

	t.Run("the same warning is not told twice", func(t *testing.T) {
		g := newRefreshRig(t)
		readErr := fmt.Errorf("%w: damaged transcript", ctxmeter.ErrUnreadable)
		g.r.lastUnread = func(string) ([]string, bool, error) { return nil, false, readErr }
		g.r.panes = &failOnceDeliverPanes{Panes: g.p, text: clearText, err: errors.New("clear send failed")}
		g.startWrap()
		g.after(time.Second)
		g.setHandoff("manager", g.now())
		g.after(clearIdleFor)
		warnings := 0
		if err := g.tick(); err != nil && strings.Contains(err.Error(), "reports of the manager seat") {
			warnings++
		}
		if err := g.tick(); err != nil && strings.Contains(err.Error(), "reports of the manager seat") {
			warnings++
		}
		if warnings != 1 {
			t.Fatalf("warnings across ticks = %d, want 1", warnings)
		}
		g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear")
		g.requireState("manager", "cleared")
	})

	t.Run("goal and unread warnings both stay in the tick error", func(t *testing.T) {
		g := newRefreshRig(t)
		goalErr := fmt.Errorf("%w: damaged goal", ctxmeter.ErrUnreadable)
		reportErr := fmt.Errorf("%w: damaged reports", ctxmeter.ErrUnreadable)
		gr := newGoalReader()
		gr.errs["sess-m"] = goalErr
		g.r.lastGoal = gr.read
		g.r.lastUnread = func(string) ([]string, bool, error) { return nil, false, reportErr }
		g.startWrap()
		g.after(time.Second)
		g.setHandoff("manager", g.now())
		g.after(clearIdleFor)
		err := g.tick()
		if err == nil {
			t.Fatal("tick error = nil, want both warnings")
		}
		for _, want := range []string{
			fmt.Sprintf("refresh: cannot read the goal of the manager seat: %v", goalErr),
			fmt.Sprintf("refresh: cannot read the reports of the manager seat: %v", reportErr),
		} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("tick error = %q, want it to contain %q", err, want)
			}
		}
		g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear")
		g.requireState("manager", "cleared")
	})
}

type unreadReplaceErrLedger struct {
	Ledger
	seat string
	err  error
}

func (l *unreadReplaceErrLedger) ReplaceSettings(set map[string]string, del []string) error {
	key := UnreadKey(l.seat)
	if _, ok := set[key]; ok {
		return l.err
	}
	for _, k := range del {
		if k == key {
			return l.err
		}
	}
	return l.Ledger.ReplaceSettings(set, del)
}

type unreadSettingErrLedger struct {
	Ledger
	key string
	err error
}

func (l *unreadSettingErrLedger) Setting(key string) (string, bool, error) {
	if key == l.key {
		return "", false, l.err
	}
	return l.Ledger.Setting(key)
}

func TestRefreshUnreadStoreErrorHoldsClear(t *testing.T) {
	const report = "report one"
	storeErr := errors.New("unread ledger failed")
	for _, tc := range []struct {
		name   string
		inject func(g *refreshRig, err error)
	}{
		{"unread write error", func(g *refreshRig, err error) {
			g.r.ledger = &unreadReplaceErrLedger{Ledger: g.l, seat: "manager", err: err}
		}},
		{"unread read error", func(g *refreshRig, err error) {
			g.r.ledger = &unreadSettingErrLedger{Ledger: g.l, key: UnreadKey("manager"), err: err}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newRefreshRig(t)
			g.r.lastUnread = func(string) ([]string, bool, error) { return []string{report}, false, nil }
			tc.inject(g, storeErr)
			g.startWrap()
			g.after(time.Second)
			g.setHandoff("manager", g.now())
			g.after(clearIdleFor)
			err := g.tick()
			want := "refresh manager seat: store unread reports: " + storeErr.Error()
			if err == nil || err.Error() != want {
				t.Fatalf("tick error = %v, want %q", err, want)
			}
			g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
			g.requireState("manager", "wrap-requested")
			if got := g.get(UnreadKey("manager")); got != "" {
				t.Fatalf("unread = %q after the failed store, want unset", got)
			}
			g.r.ledger = g.l
			g.must(g.tick())
			g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear")
			g.requireState("manager", "cleared")
			if got := g.get(UnreadKey("manager")); got != report {
				t.Fatalf("unread = %q, want %q", got, report)
			}
		})
	}

	t.Run("a failed clear delivery retries the store next tick", func(t *testing.T) {
		g := newRefreshRig(t)
		g.r.lastUnread = func(string) ([]string, bool, error) { return []string{report}, false, nil }
		g.r.panes = &failOnceDeliverPanes{Panes: g.p, text: clearText, err: errors.New("clear send failed")}
		g.startWrap()
		g.after(time.Second)
		g.setHandoff("manager", g.now())
		g.after(clearIdleFor)
		if err := g.tick(); err == nil || !strings.Contains(err.Error(), "clear send failed") {
			t.Fatalf("tick error = %v, want the clear send failure", err)
		}
		g.requireState("manager", "wrap-requested")
		if got := g.get(UnreadKey("manager")); got != report {
			t.Fatalf("unread = %q after the failed clear, want %q", got, report)
		}
		g.must(g.tick())
		g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear")
		g.requireState("manager", "cleared")
		if got := g.get(UnreadKey("manager")); got != report {
			t.Fatalf("unread = %q after the retry, want %q", got, report)
		}
		if n := unreadSetCalls(g.l.replaces, "manager"); n != 2 {
			t.Fatalf("unread writes = %d, want 2 (stored again after the failed clear)", n)
		}
	})
}

func unreadReportLine(text string) string {
	content, _ := json.Marshal([]map[string]string{{"type": "text", "text": text}})
	return `{"type":"assistant","message":{"role":"assistant","stop_reason":"end_turn","content":` + string(content) + `}}`
}

func unreadPromptLine(text string) string {
	content, _ := json.Marshal(text)
	return `{"type":"user","timestamp":"2026-11-12T12:53:30Z","message":{"role":"user","content":` + string(content) + `}}`
}

func TestRefreshUnreadRealTranscript(t *testing.T) {
	g := newRefreshRig(t)
	l, err := ledger.Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	home := t.TempDir()
	for k, v := range map[string]string{managerPaneKey: "m1", claudeHomeKey: home} {
		if err := l.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
	path, err := ctxmeter.TranscriptPath(home, "/repo", "sess-m")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	const report = "the manager report"
	const answer = "the wrap answer"
	wrap := wrapText("manager", 30, 1000000, "the models table")
	lines := []string{unreadReportLine(report), unreadPromptLine(wrap), unreadReportLine(answer)}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	g.r = New(l, g.p, g.clock, g.measure, g.lastPrompt, g.hook, "/default", testSeats)
	g.startWrap()
	g.after(time.Second)
	handoffAt := g.now()
	if err := l.SetSetting(HandoffKey("manager"), "handoff text"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting(HandoffAtKey("manager"), handoffAt.UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	g.after(clearIdleFor)
	g.must(g.tick())
	g.requireSent("m1", wrap, "/clear")
	stored, ok, err := l.Setting(UnreadKey("manager"))
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("unread key was not stored")
	}
	want := unreadPayload(selectUnread([]string{report}, 0))
	if stored != want {
		t.Fatalf("stored unread = %q, want %q", stored, want)
	}
	if strings.Contains(stored, answer) {
		t.Fatalf("stored unread %q holds the wrap answer", stored)
	}
}
