package view

import (
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/term"
	"github.com/mfh7/anjir/v2/internal/board"
)

func stagesOK() []board.Stage {
	return []board.Stage{{Name: "write", State: board.StateDone}, {Name: "test", State: board.StateDone}, {Name: "land", State: board.StateDone}}
}

// idleSnapshot is a board with no active task: three finished tasks go to FlowLast,
// newest first, and DONE and CLOSED hold all the finished ones as the snapshot
// builds them.
func idleSnapshot() board.Snapshot {
	t1 := board.Item{ID: "T-1", Title: "first", Tier: "one-shot", Status: "done", Created: at(10, 0, 0), Finished: at(10, 10, 0), Stages: stagesOK(), Line: board.Line{Kind: "merge", Text: "landed on main"}}
	t2 := board.Item{ID: "T-2", Title: "second", Tier: "one-shot", Status: "done", Created: at(11, 0, 0), Finished: at(11, 10, 0), Stages: stagesOK(), Line: board.Line{Kind: "merge", Text: "landed on main"}}
	t3 := board.Item{ID: "T-3", Title: "third", Tier: "one-shot", Status: "closed", Created: at(12, 0, 0), Finished: at(12, 10, 0), Line: board.Line{Kind: "close", Text: "not needed"},
		Stages: []board.Stage{{Name: "write", State: board.StateDone}, {Name: "test", State: board.StateFailed}, {Name: "land", State: board.StateWaiting}}}
	t4 := board.Item{ID: "T-4", Title: "fourth", Tier: "one-shot", Status: "done", Created: at(13, 0, 0), Finished: at(13, 10, 0), Stages: stagesOK(), Line: board.Line{Kind: "merge", Text: "landed on main"}}
	return board.Snapshot{
		Repo:     "/r/shop",
		Team:     []board.Member{{Seat: "code-writer", Role: board.RoleWriter, Agent: "pi", Model: "qwen", State: "idle"}},
		FlowLast: []board.Item{t4, t3, t2},
		Groups: []board.Group{
			{Name: board.GroupNeeds}, {Name: board.GroupWorking},
			{Name: board.GroupDone, Items: []board.Item{t1, t2, t4}},
			{Name: board.GroupClosed, Items: []board.Item{t3}},
		},
	}
}

func frameLines(s board.Snapshot, v View, height int, color bool) []string {
	return strings.Split(RenderView(s, v, 80, height, frameNow(), color), "\n")
}

// TestFullFrameKeepsStageRowsOfActiveTickets pins that the full-height and the
// compact frame show the stage row of a working and of a NEEDS YOU ticket.
func TestFullFrameKeepsStageRowsOfActiveTickets(t *testing.T) {
	s := frameSnapshot()
	for _, height := range []int{40, 24} {
		got := strings.Join(frameLines(s, View{}, height, false), "\n")
		for _, want := range []string{
			"FLOW (2)", "    write ✓  test ▸  land ·",
			"NEEDS YOU (1)", "    write ✓  test ✓  review ✓ (ok)  verify ✗  land ·",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("height %d: frame lacks %q:\n%s", height, want, got)
			}
		}
	}
	// Compact, with room: the team is one row, the stage rows stay.
	got := strings.Join(frameLines(s, View{}, 16, false), "\n")
	if !strings.Contains(got, "FLOW (2)") || !strings.Contains(got, "    write ✓  test ▸  land ·") {
		t.Errorf("compact frame lacks the FLOW stage row:\n%s", got)
	}
}

// TestFlowLastShownAfterTeam: three tickets, newest first, each with its final
// stage row; a failed stage shows its name; not repeated in DONE or CLOSED.
func TestFlowLastShownAfterTeam(t *testing.T) {
	got := frameLines(idleSnapshot(), View{}, 40, false)
	want := []string{
		"TEAM",
		"○ code-writer  pi / qwen  idle",
		"FLOW (last 3)",
		"T-4  fourth  one-shot  10m00s",
		"    write ✓  test ✓  land ✓",
		"T-3  third  one-shot  10m00s",
		"    write ✓  test ✗  land ·",
		"T-2  second  one-shot  10m00s",
		"    write ✓  test ✓  land ✓",
		"DONE (1)",
		"✓ T-1  first  10m00s  landed",
	}
	i := slices.Index(got, "TEAM")
	if i < 0 {
		t.Fatalf("no TEAM:\n%s", strings.Join(got, "\n"))
	}
	body := got[i:]
	if len(body) < len(want) {
		t.Fatalf("frame too short:\n%s", strings.Join(got, "\n"))
	}
	for j, w := range want {
		if strings.TrimSpace(body[j]) != strings.TrimSpace(w) {
			t.Errorf("row %d: %q, want %q\n%s", j, body[j], w, strings.Join(got, "\n"))
		}
	}
	text := strings.Join(got, "\n")
	if strings.Contains(text, "CLOSED") {
		t.Errorf("CLOSED shown though its only ticket is in FLOW (last 3):\n%s", text)
	}
	if n := strings.Count(text, "T-4"); n != 1 {
		t.Errorf("T-4 drawn %d times:\n%s", n, text)
	}
}

// TestFlowLastFailedStageIsRedWithName: with colours a failed stage is bold red
// and keeps its name.
func TestFlowLastFailedStageIsRedWithName(t *testing.T) {
	out := RenderView(idleSnapshot(), View{}, 80, 40, frameNow(), true)
	if !strings.Contains(out, "\x1b[1;31mtest ✗\x1b[0m") {
		t.Errorf("no red failed stage with its name:\n%q", out)
	}
	if !strings.Contains(out, "\x1b[32mwrite ✓\x1b[0m") {
		t.Errorf("done stage not green:\n%q", out)
	}
}

// TestFlowLastFewerThanThreeAndNone: what exists is shown; none, no group.
func TestFlowLastFewerThanThreeAndNone(t *testing.T) {
	s := idleSnapshot()
	s.FlowLast = s.FlowLast[:1]
	text := strings.Join(frameLines(s, View{}, 40, false), "\n")
	if !strings.Contains(text, "FLOW (last 3)") || strings.Count(text, "    write") != 1 {
		t.Errorf("one ticket expected:\n%s", text)
	}
	s.FlowLast = nil
	if text := strings.Join(frameLines(s, View{}, 40, false), "\n"); strings.Contains(text, "FLOW") {
		t.Errorf("group shown with no tickets:\n%s", text)
	}
}

// TestFlowLastCompactUnchanged: the compact frame is what it was without the
// group: the same text with and without FlowLast, with its done summary.
func TestFlowLastCompactUnchanged(t *testing.T) {
	s := idleSnapshot()
	with := RenderView(s, View{}, 80, 14, frameNow(), false)
	s.FlowLast = nil
	without := RenderView(s, View{}, 80, 14, frameNow(), false)
	if with != without {
		t.Errorf("compact frame changed:\n%s\n---\n%s", with, without)
	}
	if strings.Contains(with, "FLOW") {
		t.Errorf("compact frame has a FLOW group:\n%s", with)
	}
	// The old output, literally.
	if want := "ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off\nteam  ○ code-writer qwen idle\ndone: 3  T-4  landed"; with != want {
		t.Errorf("compact frame\n got: %q\nwant: %q", with, want)
	}
}

// TestFlowLastSelection: the gutter is on the rows of the group, and the keys
// walk the rows in drawn order, each ticket once.
func TestFlowLastSelection(t *testing.T) {
	s := idleSnapshot()
	full := selectable(s, false, 40)
	if want := []string{"T-4", "T-3", "T-2", "T-1"}; !slices.Equal(full, want) {
		t.Errorf("selectable %v, want %v", full, want)
	}
	if got := selectable(s, true, 14); !slices.Equal(got, nil) {
		t.Errorf("compact selectable %v, want none", got)
	}
	lines := frameLines(s, View{Selected: "T-3"}, 40, false)
	var title []string
	for _, l := range lines {
		if strings.Contains(l, "T-") && !strings.HasPrefix(l, "    ") {
			title = append(title, l)
		}
	}
	wantMarks := []string{"  T-4", "> T-3", "  T-2", "  ✓ T-1"}
	if len(title) != len(wantMarks) {
		t.Fatalf("title rows %q", title)
	}
	for i, w := range wantMarks {
		if !strings.HasPrefix(title[i], w) {
			t.Errorf("title row %d %q, want prefix %q", i, title[i], w)
		}
	}
	// Stage rows are not narrowed by the gutter.
	if !slices.Contains(lines, "    write ✓  test ✗  land ·") {
		t.Errorf("stage row missing:\n%s", strings.Join(lines, "\n"))
	}
	// Keys: Down from the first goes T-4, T-3, T-2, T-1 and stops.
	v := View{}.place(s, 40)
	var seen []string
	seen = append(seen, v.Selected)
	for range 4 {
		v, _ = v.Apply(term.KeyDown, s, 30)
		seen = append(seen, v.Selected)
	}
	if want := []string{"T-4", "T-3", "T-2", "T-1", "T-1"}; !slices.Equal(seen, want) {
		t.Errorf("Down walk %v, want %v", seen, want)
	}
}

// TestTeamSeatModelDrawing: the observed or configured model reads as the model;
// a seat with neither shows "model not observed", dim with colours, plain
// without, and no model name.
func TestTeamSeatModelDrawing(t *testing.T) {
	team := []board.Member{
		{Seat: "manager", Role: board.RoleManager, Agent: "claude", Model: "opus", ModelSource: "observed", State: "idle"},
		{Seat: "architect", Role: board.RoleArchitect, Agent: "claude", Model: "sonnet", ModelSource: "configured", State: "idle"},
		{Seat: "code-writer", Role: board.RoleWriter, Agent: "pi", State: "idle"},
	}
	s := board.Snapshot{Repo: "/r", Team: team}
	plain := RenderView(s, View{}, 100, 40, frameNow(), false)
	if !strings.Contains(plain, "claude / opus") || !strings.Contains(plain, "claude / sonnet") {
		t.Errorf("models missing:\n%s", plain)
	}
	if strings.Contains(plain, "model not observed") {
		t.Errorf("model not observed shown though models exist:\n%s", plain)
	}
	if !strings.Contains(plain, "code-writer  ") || strings.Contains(plain, "pi /") {
		t.Errorf("worker row without a model changed:\n%s", plain)
	}
	s.Team = []board.Member{{Seat: "manager", Role: board.RoleManager, Agent: "claude", State: "idle"}}
	plain = RenderView(s, View{}, 100, 40, frameNow(), false)
	if !strings.Contains(plain, "claude / model not observed") || strings.Contains(plain, "\x1b") {
		t.Errorf("plain frame:\n%q", plain)
	}
	colored := RenderView(s, View{}, 100, 40, frameNow(), true)
	if !strings.Contains(colored, "\x1b[2mmodel not observed\x1b[0m") {
		t.Errorf("model not observed not dim:\n%q", colored)
	}
	if strings.Contains(colored, "\x1b[2mclaude") {
		t.Errorf("agent drawn dim:\n%q", colored)
	}
}
