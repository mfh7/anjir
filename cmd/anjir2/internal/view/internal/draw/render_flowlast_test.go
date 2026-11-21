package draw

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

// TestFullFrameKeepsStageRowsOfActiveTickets pins that the full-height, the
// ordinary and the compact frame draw the open tasks' grid or by-name rows with
// their "└" rows: the stopped one at its failed verify, the working one at its
// running test.
func TestFullFrameKeepsStageRowsOfActiveTickets(t *testing.T) {
	s := frameSnapshot()
	for _, height := range []int{40, 24} {
		got := strings.Join(frameLines(s, View{}, height, false), "\n")
		for _, want := range []string{
			"T-4   fix the login",
			"      └ stopped: verify: blocking, the retry never clears the session",
			"T-6   add the board",
			"      └ code-writer pi/qwen · test running",
			"T-7   tidy the ledger note",
			"      └ code-writer opencode/nemotron · writing",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("height %d: frame lacks %q:\n%s", height, want, got)
			}
		}
	}
	// Compact, with room: the by-name rows and their "└" rows stay.
	got := strings.Join(frameLines(s, View{}, 16, false), "\n")
	for _, want := range []string{
		"T-6 ▸ test    add the board",
		"    └ code-writer pi/qwen · test running",
		"    └ stopped: verify: blocking, the retry never clears the session",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("compact frame lacks %q:\n%s", want, got)
		}
	}
}

// TestFlowLastShownAfterTeam: an idle board's grid draws the last three
// finished tasks, newest first, each stage in its column; not repeated in DONE
// or CLOSED.
func TestFlowLastShownAfterTeam(t *testing.T) {
	got := frameLines(idleSnapshot(), View{}, 40, false)
	want := []string{
		"TEAM",
		"○ code-writer  pi / qwen  idle",
		"",
		"task  title                 tier      write test review fix verify land    time",
		"T-4   fourth                one-shot    ✓    ✓     -     -    -     ✓    10m00s",
		"T-3   third                 one-shot    ✓    ✗     -     -    -     ·    10m00s",
		"T-2   second                one-shot    ✓    ✓     -     -    -     ✓    10m00s",
		"",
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
		t.Errorf("CLOSED shown though its only ticket is in the idle grid:\n%s", text)
	}
	if n := strings.Count(text, "T-4"); n != 1 {
		t.Errorf("T-4 drawn %d times:\n%s", n, text)
	}
}

// TestFlowLastFailedStageIsRedWithName: with colours a failed stage's grid cell
// is bold red and a done stage's cell is green.
func TestFlowLastFailedStageIsRedWithName(t *testing.T) {
	out := RenderView(frameSnapshot(), View{}, 100, 40, frameNow(), true)
	if !strings.Contains(out, "\x1b[1;31m  ✗   \x1b[0m") {
		t.Errorf("no red failed stage cell:\n%q", out)
	}
	if !strings.Contains(out, "\x1b[32m  ✓  \x1b[0m") {
		t.Errorf("done stage cell not green:\n%q", out)
	}
}

// TestFlowLastFewerThanThreeAndNone: what exists is drawn in the idle grid;
// none, no grid and the finished rows alone.
func TestFlowLastFewerThanThreeAndNone(t *testing.T) {
	s := idleSnapshot()
	s.FlowLast = s.FlowLast[:1]
	text := strings.Join(frameLines(s, View{}, 40, false), "\n")
	if !strings.Contains(text, "T-4   fourth") || strings.Contains(text, "T-3   third") {
		t.Errorf("one idle grid row expected:\n%s", text)
	}
	s.FlowLast = nil
	text = strings.Join(frameLines(s, View{}, 40, false), "\n")
	if strings.Contains(text, "task  title") || strings.Contains(text, "T-4   fourth") {
		t.Errorf("grid shown with no tickets:\n%s", text)
	}
	if !strings.Contains(text, "✓ T-4  fourth  10m00s  landed") {
		t.Errorf("the finished rows are gone:\n%s", text)
	}
}

// TestFlowLastCompactUnchanged: the compact frame lists the finished tasks by
// name when FlowLast is set and drops them with it; the rest of the frame, the
// team line and the done summary, stays the same.
func TestFlowLastCompactUnchanged(t *testing.T) {
	s := idleSnapshot()
	with := RenderView(s, View{}, 80, 14, frameNow(), false)
	s.FlowLast = nil
	without := RenderView(s, View{}, 80, 14, frameNow(), false)
	if !strings.Contains(with, "T-4 ✓ land  fourth") || strings.Contains(without, "fourth  ") {
		t.Errorf("compact frames:\nwith:\n%s\nwithout:\n%s", with, without)
	}
	// The rest of the frame is the old output, literally.
	if want := "ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off\nteam  ○ code-writer qwen idle\ndone: 3  T-4  landed"; without != want {
		t.Errorf("compact frame without FlowLast\n got: %q\nwant: %q", without, want)
	}
}

// TestFlowLastSelection: the gutter is on the idle grid's by-name rows, and the
// keys walk the tasks in drawn order, each ticket once; the finished row below
// is not selectable.
func TestFlowLastSelection(t *testing.T) {
	s := idleSnapshot()
	want := []string{"T-4", "T-3", "T-2"}
	if !slices.Equal(selectable(s, false, 40), want) {
		t.Errorf("selectable %v, want %v", selectable(s, false, 40), want)
	}
	if got := selectable(s, true, 14); !slices.Equal(got, want) {
		t.Errorf("compact selectable %v, want %v too: the idle by-name rows are drawn there", got, want)
	}
	lines := frameLines(s, View{Selected: "T-3"}, 40, false)
	var title []string
	for _, l := range lines {
		if strings.Contains(l, "T-") && !strings.HasPrefix(l, "    ") {
			title = append(title, l)
		}
	}
	wantMarks := []string{"  T-4 ✓ land", "> T-3 ✗ test", "  T-2 ✓ land", "  ✓ T-1"}
	if len(title) != len(wantMarks) {
		t.Fatalf("title rows %q", title)
	}
	for i, w := range wantMarks {
		if !strings.HasPrefix(title[i], w) {
			t.Errorf("title row %d %q, want prefix %q", i, title[i], w)
		}
	}
	// Keys: Down from the first goes T-4, T-3, T-2 and stops at the last.
	v := View{}.Place(s, 40)
	var seen []string
	seen = append(seen, v.Selected)
	for range 4 {
		v, _ = v.Apply(term.KeyDown, s, 30)
		seen = append(seen, v.Selected)
	}
	if want := []string{"T-4", "T-3", "T-2", "T-2", "T-2"}; !slices.Equal(seen, want) {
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
