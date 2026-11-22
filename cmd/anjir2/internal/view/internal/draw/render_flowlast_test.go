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

// noStripLine is the count strip of an idle board: nothing open and nothing
// landed today.
const noStripLine = " NOTHING OPEN    ▸ 0 running   ◆ 0 ready   ? 0 open decisions"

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
// finished tasks, newest first, each stage in its column, and no task is drawn
// twice: the wide frame has no landed line.
func TestFlowLastShownAfterTeam(t *testing.T) {
	got := frameLines(idleSnapshot(), View{}, 40, false)
	want := []string{
		noStripLine,
		"",
		"task  title                 tier      write test review fix verify land    time",
		"T-4   fourth                one-shot    ✓    ✓     -     -    -     ✓    10m00s",
		"T-3   third                 one-shot    ✓    ✗     -     -    -     ·    10m00s",
		"T-2   second                one-shot    ✓    ✓     -     -    -     ✓    10m00s",
	}
	i := slices.Index(got, noStripLine)
	if i < 0 {
		t.Fatalf("no count strip:\n%s", strings.Join(got, "\n"))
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
// is bold red and a done stage's cell is green. The frame is 80 columns wide:
// below the tickets box's boundary the grid keeps its cells (Q1 (e)).
func TestFlowLastFailedStageIsRedWithName(t *testing.T) {
	out := RenderView(frameSnapshot(), View{}, 80, 40, frameNow(), true)
	if !strings.Contains(out, "\x1b[1;31m  ✗   \x1b[0m") {
		t.Errorf("no red failed stage cell:\n%q", out)
	}
	if !strings.Contains(out, "\x1b[32m  ✓  \x1b[0m") {
		t.Errorf("done stage cell not green:\n%q", out)
	}
}

// TestFlowLastFewerThanThreeAndNone: what exists is drawn in the idle grid;
// none, no grid and, at 60 cells where the frame is narrow, the landed line
// alone.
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
	narrow := RenderView(s, View{}, 60, 40, frameNow(), false)
	if !strings.Contains(narrow, "landed  T-4 · T-2 · T-1   closed  T-3") {
		t.Errorf("the narrow frame's landed line is gone:\n%s", narrow)
	}
}

// TestFlowLastCompactUnchanged: the compact frame lists the finished tasks by
// name when FlowLast is set and drops them with it; the strip and the wide
// footer stay.
func TestFlowLastCompactUnchanged(t *testing.T) {
	s := idleSnapshot()
	with := RenderView(s, View{}, 80, 14, frameNow(), false)
	s.FlowLast = nil
	without := RenderView(s, View{}, 80, 14, frameNow(), false)
	if !strings.Contains(with, "T-4 ✓ land  fourth") || strings.Contains(without, "fourth  ") {
		t.Errorf("compact frames:\nwith:\n%s\nwithout:\n%s", with, without)
	}
	// The rest of the frame is the new output, literally: the wide header, the
	// strip and the wide footer, and nothing else.
	if want := "ʕ•ᴥ•ʔ shop                                                watchdog ○ off   14:05\n" + noStripLine + "\n ↑↓ select   enter details   esc back   q quit                      board 80×14"; without != want {
		t.Errorf("compact frame without FlowLast\n got: %q\nwant: %q", without, want)
	}
}

// TestFlowLastSelection: the gutter is on the idle grid's by-name rows, and the
// keys walk the tasks in drawn order, each ticket once; the landed line's ids
// are not selectable.
func TestFlowLastSelection(t *testing.T) {
	s := idleSnapshot()
	want := []string{"T-4", "T-3", "T-2"}
	if !slices.Equal(selectable(s, false, 40), want) {
		t.Errorf("selectable %v, want %v", selectable(s, false, 40), want)
	}
	if got := selectable(s, true, 14); !slices.Equal(got, want) {
		t.Errorf("compact selectable %v, want %v too: the idle by-name rows are drawn there", got, want)
	}
	lines := strings.Split(RenderView(s, View{Selected: "T-3"}, 60, 40, frameNow(), false), "\n")
	var title []string
	for _, l := range lines {
		if strings.Contains(l, "T-") && !strings.HasPrefix(l, "    ") {
			title = append(title, l)
		}
	}
	wantMarks := []string{"  T-4 ✓ land", "> T-3 ✗ test", "  T-2 ✓ land", "landed  T-1"}
	if len(title) != len(wantMarks) {
		t.Fatalf("title rows %q", title)
	}
	for i, w := range wantMarks {
		if !strings.HasPrefix(title[i], w) {
			t.Errorf("title row %d %q, want prefix %q", i, title[i], w)
		}
	}
	// Keys: Down from the first goes T-4, T-3, T-2 and stops at the last.
	v := View{}.Place(s, 60, 40)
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

// TestTeamSeatDrawing: the strip draws marks and seat words only; no model, no
// "model not observed", with or without a model.
func TestTeamSeatDrawing(t *testing.T) {
	team := []board.Member{
		{Seat: "manager", Role: board.RoleManager, Agent: "claude", Model: "opus", ModelSource: "observed", State: "idle"},
		{Seat: "architect", Role: board.RoleArchitect, Agent: "claude", Model: "sonnet", ModelSource: "configured", State: "idle"},
		{Seat: "code-writer", Role: board.RoleWriter, Agent: "pi", State: "idle"},
	}
	s := board.Snapshot{Repo: "/r", Team: team}
	plain := RenderView(s, View{}, 60, 40, frameNow(), false)
	for _, banned := range []string{"opus", "sonnet", "model not observed"} {
		if strings.Contains(plain, banned) {
			t.Errorf("strip shows %q:\n%s", banned, plain)
		}
	}
	if !strings.Contains(plain, "seats ○ manager  ○ architect  ○ code-writer") {
		t.Errorf("strip lacks its entries:\n%s", plain)
	}
	// A seat with neither a model nor an actor draws the same strip.
	s.Team = []board.Member{{Seat: "manager", Role: board.RoleManager, Agent: "claude", State: "idle"}}
	if got := RenderView(s, View{}, 60, 40, frameNow(), false); !strings.Contains(got, "seats ○ manager") || strings.Contains(got, "\x1b") {
		t.Errorf("plain frame:\n%q", got)
	}
}
