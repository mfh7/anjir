package refresher

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/seathold"
)

// continueCount counts the continue prompts typed into the manager pane.
func (g *refreshRig) continueCount() int {
	n := 0
	for _, s := range g.sentTo("m1") {
		if s == continueTextFor("manager", testSeats.ManagerRole, testSeats.Language, "") {
			n++
		}
	}
	return n
}

// confirmAt stores the SessionStart confirmation of the manager /clear at t.
func (g *refreshRig) confirmAt(t time.Time) { g.set("refresh.manager.confirmed", ts(t)) }

// failResumedLedger fails to store the resumed key and passes everything else
// to the wrapped ledger.
type failResumedLedger struct{ *fakeRefreshLedger }

func (f failResumedLedger) SetSetting(key, value string) error {
	if key == seathold.ResumedKey("manager") {
		return errors.New("disk full")
	}
	return f.fakeRefreshLedger.SetSetting(key, value)
}

// TestRefreshContinueTextExact pins the manager continue prompt text.
func TestRefreshContinueTextExact(t *testing.T) {
	want := "anjir2: this session was cleared and your handoff was loaded; your skill is anjir2-manager; say in one line, in the user's language named in your handoff, that you continued from it, then go on with the next step."
	if got := continueTextFor("manager", testSeats.ManagerRole, testSeats.Language, ""); got != want {
		t.Fatalf("continue text\n got %q\nwant %q", got, want)
	}
}

// TestRefresherLineNamesLanguage: the manager line names the user's language
// from its handoff, and the architect line names the seat language.
func TestRefresherLineNamesLanguage(t *testing.T) {
	manager := "anjir2: this session was cleared and your handoff was loaded; your skill is anjir2-manager; say in one line, in the user's language named in your handoff, that you continued from it, then go on with the next step."
	if got := continueTextFor("manager", testSeats.ManagerRole, "English", ""); got != manager {
		t.Errorf("manager line = %q, want %q", got, manager)
	}
	architect := "anjir2: this session was cleared and your handoff was loaded; your skill is anjir2-architect; say in one line, in Bahasa Indonesia, that you continued from it, then go on with the next step."
	if got := continueTextFor("architect", testSeats.ArchitectRole, "Bahasa Indonesia", ""); got != architect {
		t.Errorf("architect line = %q, want %q", got, architect)
	}
}

// TestRefresherManagerLineNamesUserLanguage: the manager line names the user
// language when the project sets it.
func TestRefresherManagerLineNamesUserLanguage(t *testing.T) {
	want := "anjir2: this session was cleared and your handoff was loaded; your skill is anjir2-manager; say in one line, in Indonesian, that you continued from it, then go on with the next step."
	if got := continueTextFor("manager", testSeats.ManagerRole, "English", "Indonesian"); got != want {
		t.Errorf("manager line = %q, want %q", got, want)
	}
}

// TestRefresherLineNamesSkill: the line names the skill of the seat that fills
// the role, and an empty role falls back to the seat name.
func TestRefresherLineNamesSkill(t *testing.T) {
	for _, c := range []struct {
		name, seat, role, seatLanguage, userLanguage, want string
	}{
		{
			"manager role", "manager", "manager", "English", "",
			"anjir2: this session was cleared and your handoff was loaded; your skill is anjir2-manager; say in one line, in the user's language named in your handoff, that you continued from it, then go on with the next step.",
		},
		{
			"architect role", "architect", "architect", "English", "",
			"anjir2: this session was cleared and your handoff was loaded; your skill is anjir2-architect; say in one line, in English, that you continued from it, then go on with the next step.",
		},
		{
			"project manager role", "manager", "alt-manager", "English", "",
			"anjir2: this session was cleared and your handoff was loaded; your skill is anjir2-alt-manager; say in one line, in the user's language named in your handoff, that you continued from it, then go on with the next step.",
		},
		{
			"project architect role", "architect", "alt-architect", "English", "",
			"anjir2: this session was cleared and your handoff was loaded; your skill is anjir2-alt-architect; say in one line, in English, that you continued from it, then go on with the next step.",
		},
		{
			"empty architect role", "architect", "", "English", "",
			"anjir2: this session was cleared and your handoff was loaded; your skill is anjir2-architect; say in one line, in English, that you continued from it, then go on with the next step.",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := continueTextFor(c.seat, c.role, c.seatLanguage, c.userLanguage); got != c.want {
				t.Errorf("line = %q, want %q", got, c.want)
			}
		})
	}
	for _, c := range []struct {
		name, field, want string
	}{
		{"zero value manager", "manager", "manager"},
		{"zero value architect", "architect", "architect"},
		{"zero value other seat", "reviewer", "reviewer"},
	} {
		t.Run("roleFor "+c.name, func(t *testing.T) {
			if got := (Seats{}).roleFor(c.field); got != c.want {
				t.Errorf("roleFor(%q) = %q, want %q", c.field, got, c.want)
			}
		})
	}
	seats := Seats{ManagerRole: "alt-manager", ArchitectRole: "alt-architect"}
	for field, want := range map[string]string{"manager": "alt-manager", "architect": "alt-architect", "reviewer": "reviewer"} {
		if got := seats.roleFor(field); got != want {
			t.Errorf("roleFor(%q) = %q, want %q", field, got, want)
		}
	}
}

// TestRefreshContinueNamesProjectRole: the resume step names the role stored in
// the refresher's seats, not the seat name.
func TestRefreshContinueNamesProjectRole(t *testing.T) {
	g := newRefreshRig(t)
	seats := testSeats
	seats.ManagerRole = "alt-manager"
	g.r = New(g.l, g.p, g.clock, g.measure, g.lastPrompt, g.hook, "/default", seats)
	clearAt := g.runToClear()
	g.confirmAt(clearAt.Add(time.Second))
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear", continueTextFor("manager", "alt-manager", "English", ""))
}

// TestRefreshContinueAfterConfirmed: a confirmed /clear and an idle pane give
// exactly one continue prompt, in the cooldown too, and the resumed key is stored.
func TestRefreshContinueAfterConfirmed(t *testing.T) {
	g := newRefreshRig(t)
	clearAt := g.runToClear()
	g.confirmAt(clearAt.Add(3 * time.Second))
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear", continueTextFor("manager", testSeats.ManagerRole, testSeats.Language, ""))
	if got := g.get("refresh.manager.resumed"); got != ts(clearAt) {
		t.Fatalf("resumed = %q, want %q", got, ts(clearAt))
	}
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear", continueTextFor("manager", testSeats.ManagerRole, testSeats.Language, ""))
}

// TestRefreshContinueOncePerRefresher: a second tick and a new refresher on the
// same ledger send nothing more.
func TestRefreshContinueOncePerRefresher(t *testing.T) {
	g := newRefreshRig(t)
	clearAt := g.runToClear()
	g.confirmAt(clearAt.Add(time.Second))
	g.must(g.tick())
	g.after(time.Minute)
	g.must(g.tick())
	g.r = New(g.l, g.p, g.clock, g.measure, g.lastPrompt, g.hook, "/default", testSeats)
	g.after(time.Minute)
	g.must(g.tick())
	if n := g.continueCount(); n != 1 {
		t.Fatalf("continue prompts = %d, want 1", n)
	}
}

// TestRefreshContinueExactlyAtClearTime: a confirmation equal to the /clear time counts.
func TestRefreshContinueExactlyAtClearTime(t *testing.T) {
	g := newRefreshRig(t)
	clearAt := g.runToClear()
	g.confirmAt(clearAt)
	g.must(g.tick())
	if n := g.continueCount(); n != 1 {
		t.Fatalf("continue prompts = %d, want 1 for a confirmation at the clear time", n)
	}
}

// TestRefreshContinueNotBeforeClear: a confirmation before the /clear time does
// not count, and nothing is typed.
func TestRefreshContinueNotBeforeClear(t *testing.T) {
	g := newRefreshRig(t)
	clearAt := g.runToClear()
	g.confirmAt(clearAt.Add(-time.Second))
	g.must(g.tick())
	if n := g.continueCount(); n != 0 {
		t.Fatalf("continue prompts = %d, want 0 for a confirmation before the clear", n)
	}
	if _, ok := g.l.settings["refresh.manager.resumed"]; ok {
		t.Fatalf("resumed key stored without a prompt")
	}
}

// TestRefreshContinueNoConfirmedKey: without a confirmation nothing is typed to
// the manager, and the existing not-confirmed notice to the architect is unchanged.
func TestRefreshContinueNoConfirmedKey(t *testing.T) {
	g := newRefreshRig(t)
	g.runToClear()
	g.after(61 * time.Second)
	g.must(g.tick())
	if n := g.continueCount(); n != 0 {
		t.Fatalf("continue prompts = %d, want 0 without a confirmation", n)
	}
	noticeText := "anjir2: the manager session was cleared but the SessionStart hook did not confirm; check what the session received"
	g.requireSent("a1", noticeText)
	if len(g.p.notes) != 1 || g.p.notes[0].title != "anjir2: manager refresh not confirmed" {
		t.Fatalf("notes = %+v, want the one not-confirmed notification", g.p.notes)
	}
}

// TestRefreshContinueStatusDone: a pane whose agent finished in an unfocused
// pane (status done) gets the prompt.
func TestRefreshContinueStatusDone(t *testing.T) {
	g := newRefreshRig(t)
	clearAt := g.runToClear()
	g.p.sessions["m1"] = withStatus(g.p.sessions["m1"], "done")
	g.confirmAt(clearAt.Add(time.Second))
	g.must(g.tick())
	if n := g.continueCount(); n != 1 {
		t.Fatalf("continue prompts = %d with status done, want 1", n)
	}
}

// TestRefreshContinueBusyPaneNone: a working or blocked pane gets nothing; once
// it is idle again the prompt is sent.
func TestRefreshContinueBusyPaneNone(t *testing.T) {
	g := newRefreshRig(t)
	clearAt := g.runToClear()
	g.confirmAt(clearAt.Add(time.Second))
	for _, status := range []string{"working", "blocked"} {
		g.p.sessions["m1"] = withStatus(g.p.sessions["m1"], status)
		g.must(g.tick())
		if n := g.continueCount(); n != 0 {
			t.Fatalf("continue prompts = %d with status %s, want 0", n, status)
		}
	}
	g.p.sessions["m1"] = withStatus(g.p.sessions["m1"], "idle")
	g.must(g.tick())
	if n := g.continueCount(); n != 1 {
		t.Fatalf("continue prompts = %d after idle, want 1", n)
	}
}

// TestRefreshContinueDraftBlocks: a draft in the input line types nothing, records
// the busy time and notifies after ten minutes; a free line then gets the prompt.
func TestRefreshContinueDraftBlocks(t *testing.T) {
	g := newRefreshRig(t)
	clearAt := g.runToClear()
	g.confirmAt(clearAt.Add(time.Second))
	g.p.screens["m1"] = "❯ a draft"
	g.must(g.tick())
	if n := g.continueCount(); n != 0 {
		t.Fatalf("continue prompts = %d over a draft, want 0", n)
	}
	if g.get("refresh.manager.blocked-since") == "" {
		t.Fatalf("blocked time not recorded")
	}
	g.after(blockedNoticeAfter)
	g.must(g.tick())
	if len(g.p.notes) != 1 || !strings.Contains(g.p.notes[0].body, "waits to refresh the manager session") {
		t.Fatalf("notes = %+v, want one busy-line notification", g.p.notes)
	}
	if n := g.continueCount(); n != 0 {
		t.Fatalf("continue prompts = %d after the notice, want 0", n)
	}
	g.p.screens["m1"] = "❯"
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear", continueTextFor("manager", testSeats.ManagerRole, testSeats.Language, ""))
}

// TestRefreshContinuePromptErrorRetries: a failed send stores nothing and the
// next tick sends it.
func TestRefreshContinuePromptErrorRetries(t *testing.T) {
	g := newRefreshRig(t)
	clearAt := g.runToClear()
	g.confirmAt(clearAt.Add(time.Second))
	g.p.sendErr = errors.New("pane gone")
	if err := g.tick(); err == nil || !strings.Contains(err.Error(), "continue prompt") {
		t.Fatalf("tick error = %v, want the continue prompt error", err)
	}
	if _, ok := g.l.settings["refresh.manager.resumed"]; ok {
		t.Fatalf("resumed key stored after a failed send")
	}
	g.p.sendErr = nil
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear", continueTextFor("manager", testSeats.ManagerRole, testSeats.Language, ""))
	if got := g.get("refresh.manager.resumed"); got != ts(clearAt) {
		t.Fatalf("resumed = %q, want %q", got, ts(clearAt))
	}
}

// TestRefreshContinueStoreErrorReturned: the prompt was typed but the key could
// not be stored; the error is returned.
func TestRefreshContinueStoreErrorReturned(t *testing.T) {
	g := newRefreshRig(t)
	clearAt := g.runToClear()
	g.confirmAt(clearAt.Add(time.Second))
	g.r = New(failResumedLedger{g.l}, g.p, g.clock, g.measure, g.lastPrompt, g.hook, "/default", testSeats)
	if err := g.tick(); err == nil || !strings.Contains(err.Error(), "store resumed") {
		t.Fatalf("tick error = %v, want the store error", err)
	}
	if n := g.continueCount(); n != 1 {
		t.Fatalf("continue prompts = %d, want 1 (typed before the store failed)", n)
	}
}

// TestRefreshContinueOtherStatesNone: wrap-requested, stuck and an empty state
// never get the continue prompt, even with a confirmation at or after the since.
func TestRefreshContinueOtherStatesNone(t *testing.T) {
	for _, state := range []string{"wrap-requested", "stuck", ""} {
		t.Run("state="+state, func(t *testing.T) {
			g := newRefreshRig(t)
			g.set("refresh.manager.since", ts(g.now()))
			if state != "" {
				g.set("refresh.manager.state", state)
			}
			g.confirmAt(g.now())
			g.must(g.tick())
			if n := g.continueCount(); n != 0 {
				t.Fatalf("continue prompts = %d in state %q, want 0", n, state)
			}
		})
	}
}

// TestRefreshContinueSecondClear: a later /clear with a newer confirmation gets
// its own continue prompt; the old confirmation does not count for it.
func TestRefreshContinueSecondClear(t *testing.T) {
	g := newRefreshRig(t)
	clear1 := g.runToClear()
	g.confirmAt(clear1.Add(3 * time.Second))
	g.must(g.tick())

	g.pct["sess-m"] = 50
	g.after(31 * time.Minute)
	g.must(g.tick())
	g.grace()
	g.after(time.Second)
	g.setHandoff("manager", g.now())
	g.after(clearIdleFor)
	g.must(g.tick())
	clear2 := g.now()
	g.requireState("manager", "cleared")

	g.must(g.tick())
	if n := g.continueCount(); n != 1 {
		t.Fatalf("continue prompts = %d before the second confirmation, want 1", n)
	}
	g.confirmAt(clear2.Add(2 * time.Second))
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear", continueTextFor("manager", testSeats.ManagerRole, testSeats.Language, ""), wrapText("manager", 50, 1000000, "the models table"), "/clear", continueTextFor("manager", testSeats.ManagerRole, testSeats.Language, ""))
	if got := g.get("refresh.manager.resumed"); got != ts(clear2) {
		t.Fatalf("resumed = %q, want %q", got, ts(clear2))
	}
}
