package draw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The detail rows are the approved frame's own: the "last", "now", "lane",
// "land" and "ready" rows of the Main and Busy goldens in
// render_ticket_cells_test.go, after the same derivations the golden command
// makes.

// busyDetailSnap is busyTicketsSnap with the two land lines set: the frame's
// land rows take their text from Item.Apply (BL1d), and the BL2b1 fixture
// leaves it empty.
func busyDetailSnap() board.Snapshot {
	s := busyTicketsSnap()
	for gi := range s.Groups {
		for i := range s.Groups[gi].Items {
			switch s.Groups[gi].Items[i].ID {
			case "T-562", "T-565":
				s.Groups[gi].Items[i].Apply = "apply: onto main at 9075d2b"
			}
		}
	}
	return s
}

// workingSnap is a board whose only task is in WORKING.
func workingSnap(it board.Item, team ...board.Member) board.Snapshot {
	return board.Snapshot{
		Groups: []board.Group{{Name: board.GroupWorking, Items: []board.Item{it}}},
		Team:   team,
	}
}

// detailLines is the text of a task's detail rows in the 110-column box,
// borders, indent and padding left out: "<label>  <text>".
func detailLines(t *testing.T, s board.Snapshot, it board.Item) []string {
	t.Helper()
	return detailLinesAt(t, s, it, 106)
}

// detailLinesAt is detailLines in a box of the given content width, so a test
// reads a line the 110-column box would cut.
func detailLinesAt(t *testing.T, s board.Snapshot, it board.Item, inner int) []string {
	t.Helper()
	var out []string
	for _, r := range detailRows(s, it, 9, inner) {
		line := plainText(r.parts)
		cells := []rune(line)
		if len(cells) < 4 {
			t.Fatalf("detail row %q is too short", line)
		}
		out = append(out, strings.TrimSpace(string(cells[2:len(cells)-2])))
	}
	return out
}

// itemNamed is the box task with this id.
func itemNamed(t *testing.T, s board.Snapshot, id string) board.Item {
	t.Helper()
	for _, it := range ticketsTasks(s) {
		if it.ID == id {
			return it
		}
	}
	t.Fatalf("no task %s", id)
	return board.Item{}
}

// TestTicketDetailRowsMatchMockup: at 110 columns the box is the Main and Busy
// frames' own rows, detail rows and all.
func TestTicketDetailRowsMatchMockup(t *testing.T) {
	cases := []struct {
		name string
		snap board.Snapshot
		now  time.Time
		rows []string
	}{
		{"main", mainTicketsSnap(), wideNow(), mainTicketsGolden},
		{"busy", busyDetailSnap(), busyNow(), busyTicketsGolden},
	}
	for _, c := range cases {
		got := plainBox(ticketsBox(c.snap, ticketsTasks(c.snap), 110, c.now, false))
		if !slices.Equal(got, c.rows) {
			t.Errorf("%s: box rows differ\n got:\n%s\nwant:\n%s",
				c.name, strings.Join(got, "\n"), strings.Join(c.rows, "\n"))
		}
	}
}

// TestTicketNowRow: the seat that works on a task, from its team member with
// the actor and the pane, else from its run; an applying task has no "now" row.
func TestTicketNowRow(t *testing.T) {
	base := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	working := board.Item{
		ID: "T-7", Title: "a task", Tier: "reviewed", Status: "working", Created: base,
		Stages: []board.Stage{waitingStage("write"), waitingStage("land")},
	}
	applying := working
	applying.Stages = []board.Stage{waitingStage("write"), {Name: "land", State: board.StateActive}}
	withRun := working
	withRun.Run = "code-writer pi / kenari/deepseek-v4-1-flash"
	cases := []struct {
		name string
		snap board.Snapshot
		it   board.Item
		want []string
	}{
		{"a member with an actor and a pane", workingSnap(working, board.Member{
			Seat: "code-writer", Actor: "ada", Agent: "pi", Model: "qwen", Pane: "w8:p1", Task: "T-7",
		}), working, []string{"now   code-writer ada · pi qwen · w8:p1"}},
		{"a member without an actor and a pane", workingSnap(working, board.Member{
			Seat: "code-reviewer", Agent: "pi", Model: "kenari/glm-5-3", Task: "T-7",
		}), working, []string{"now   code-reviewer · pi kenari/glm-5-3"}},
		{"the task's own run", workingSnap(withRun), withRun,
			[]string{"now   code-writer · pi kenari/deepseek-v4-1-flash"}},
		{"neither a member nor a run", workingSnap(working), working, nil},
		{"a member of another task", workingSnap(working, board.Member{
			Seat: "code-writer", Task: "T-8",
		}), working, nil},
		{"applying", workingSnap(applying, board.Member{
			Seat: "code-writer", Agent: "pi", Model: "qwen", Task: "T-7",
		}), applying, nil},
	}
	for _, c := range cases {
		if got := detailLines(t, c.snap, c.it); !slices.Equal(got, c.want) {
			t.Errorf("%s: detail rows = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestTicketLastRow: the seat and model of a task the stop ended, but only for
// a stop at a stage that has a start, and never for a stop at the land stage.
func TestTicketLastRow(t *testing.T) {
	base := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	stopped := func(stages ...board.Stage) board.Item {
		return board.Item{
			ID: "T-7", Title: "a task", Tier: "reviewed", Status: "stopped",
			Run:     "code-reviewer pi / kenari/glm-5-3",
			Created: base, Finished: base.Add(30 * time.Minute),
			Stages: stages,
		}
	}
	noRun := stopped(board.Stage{Name: "review", State: board.StateFailed, Start: base})
	noRun.Run = ""
	withBrief := stopped()
	withBrief.Brief = board.Stage{Name: "brief", State: board.StateFailed, Start: base}
	working := stopped(board.Stage{Name: "review", State: board.StateFailed, Start: base})
	working.Status = "working"
	cases := []struct {
		name string
		it   board.Item
		want []string
	}{
		{"a stop at a stage with a start", stopped(
			doneStage("write", base, time.Minute),
			board.Stage{Name: "review", State: board.StateFailed, Start: base.Add(2 * time.Minute)},
		), []string{"last  code-reviewer · pi kenari/glm-5-3 · ended by the stop"}},
		{"a stop at a stage without a start", stopped(
			board.Stage{Name: "review", State: board.StateFailed},
		), nil},
		{"a stop at the land stage", stopped(
			board.Stage{Name: "review", State: board.StateFailed, Start: base},
			board.Stage{Name: "land", State: board.StateFailed},
		), nil},
		{"a stop at the brief round", withBrief,
			[]string{"last  code-reviewer · pi kenari/glm-5-3 · ended by the stop"}},
		{"a stop with no run", noRun, nil},
		{"a task that is not stopped", working, nil},
	}
	for _, c := range cases {
		if got := detailLines(t, board.Snapshot{}, c.it); !slices.Equal(got, c.want) {
			t.Errorf("%s: detail rows = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestTicketLaneRowWords: every lane line of the real fixture in the box's
// words, the two endings of a chain, and a cause the board does not name.
func TestTicketLaneRowWords(t *testing.T) {
	// The lane lines of internal/board/testdata/events_real.tsv, copied
	// verbatim, each with the row it draws.
	lines := []struct{ line, want string }{
		{"lane review pi/kenari/glm-5-3 -> pi/openai/gpt-6.1-sol: 816 changed lines over cap 600",
			"lane  review fell back: kenari/glm-5-3 816 lines over its cap 600 → openai/gpt-6.1-sol"},
		{"lane review pi/zai/glm-5.3 -> pi/openai/gpt-6.1-sol: provider blocked (1308)",
			"lane  review fell back: zai/glm-5.3 error 1308 → openai/gpt-6.1-sol"},
		{`lane review pi/openai/gpt-6.1-sol -> pi/kenari/glm-5-3: provider blocked ("The ChatGPT user has reached their Subscription Sharing usage limit. Ask the use")`,
			"lane  review fell back: openai/gpt-6.1-sol blocked → kenari/glm-5-3"},
		{"lane brief pi/zai/glm-5.3 -> pi/openai/gpt-6.1-sol: provider blocked (1308)",
			"lane  brief fell back: zai/glm-5.3 error 1308 → openai/gpt-6.1-sol"},
		{"lane review other/glm -> sol/sol-model: not during Mon-Fri 13:00-17:00 +00:00",
			"lane  review fell back: glm off → sol-model"},
		{"lane review other/glm kept over cap 300 (512 lines) by D-9",
			"lane  review fell back: glm kept over cap"},
		{"lane review alpha/m-a skipped: provider blocked at 2026-11-22T01:00:00Z (usage_limit_reached)",
			"lane  review fell back: m-a skipped"},
	}
	for _, c := range lines {
		it := board.Item{ID: "T-7", Status: "working", Lanes: laneChain(c.line)}
		if got := detailLines(t, board.Snapshot{}, it); !slices.Equal(got, []string{c.want}) {
			t.Errorf("%q: detail rows = %q, want %q", c.line, got, c.want)
		}
	}

	// A task that stopped on no lane names the last lane it had and the lane
	// it never reached.
	noLane := board.Item{
		ID: "T-566", Status: "stopped",
		Line: board.Line{Kind: "escalate", Text: "no reviewer lane started: openai/gpt-6.1-sol skipped by the provider block of 2026-11-22T01:00:00Z (usage_limit_reached); worktree kept"},
		Lanes: laneChain(
			"lane review pi/zai/glm-5.3 -> pi/openai/gpt-6.1-sol: 841 changed lines over cap 600",
			"lane review pi/openai/gpt-6.1-sol: provider blocked (out of quota)",
		),
	}
	want := []string{"lane  review: zai/glm-5.3 841 lines over its cap 600 → openai/gpt-6.1-sol blocked → no lane left"}
	if got := detailLines(t, board.Snapshot{}, noLane); !slices.Equal(got, want) {
		t.Errorf("a stop on no lane: detail rows = %q, want %q", got, want)
	}

	// A round can run out of lanes right after a move: the flow writes the
	// switch and then the stop, so the last hop has a lane it moved to and no
	// hop names why that lane ended. The row still ends with the block and the
	// stop, not with a lane the round reached.
	for _, c := range []struct {
		name  string
		lanes []string
		inner int
		want  string
	}{
		{
			"one move",
			[]string{"lane review pi/zai/glm-5.3 -> pi/openai/gpt-6.1-sol: provider blocked (1308)"},
			106,
			"lane  review: zai/glm-5.3 error 1308 → openai/gpt-6.1-sol blocked → no lane left",
		},
		{
			// Two moves do not fit the 110-column box, which cuts such a row
			// with "…", so the test reads it in a wider one.
			"two moves",
			[]string{
				"lane review pi/zai/glm-5.3 -> pi/openai/gpt-6.1-sol: provider blocked (1308)",
				`lane review pi/openai/gpt-6.1-sol -> pi/kenari/glm-5-3: provider blocked ("The ChatGPT user has reached their Subscription Sharing usage limit. Ask the use")`,
			},
			130,
			"lane  review: zai/glm-5.3 error 1308 → openai/gpt-6.1-sol blocked → kenari/glm-5-3 blocked → no lane left",
		},
	} {
		moved := board.Item{
			ID: "T-7", Status: "stopped",
			Line:  board.Line{Kind: "escalate", Text: "provider error: 1308; no reviewer lane left (tried: zai/glm-5.3); worktree kept"},
			Lanes: laneChain(c.lanes...),
		}
		if got := detailLinesAt(t, board.Snapshot{}, moved, c.inner); !slices.Equal(got, []string{c.want}) {
			t.Errorf("a stop on no lane after %s: detail rows = %q, want %q", c.name, got, c.want)
		}
	}

	// A hop whose cause the board does not name keeps the line's own words.
	unknown := board.Item{ID: "T-7", Status: "working", Lanes: laneChain("lane review pi/a/b -> pi/c/d: a new reason")}
	want = []string{"lane  review fell back: a/b a new reason → c/d"}
	if got := detailLines(t, board.Snapshot{}, unknown); !slices.Equal(got, want) {
		t.Errorf("an unknown cause: detail rows = %q, want %q", got, want)
	}

	// A cleared block and a lane that started inside its own block are no
	// moves, so they leave no lane row at all (Q1 (a), R1).
	for _, line := range []string{
		"lane review pi/zai/glm-5.3 block of 2026-11-22T01:00:00Z cleared: quota reads 40 percent left",
		"lane review pi/zai/glm-5.3 started inside the provider block of 2026-11-22T01:00:00Z (usage_limit_reached): named by the user",
	} {
		it := board.Item{ID: "T-7", Status: "working", Lanes: laneChain(line)}
		if got := detailLines(t, board.Snapshot{}, it); len(got) != 0 {
			t.Errorf("%q: detail rows = %q, want none", line, got)
		}
	}
}

// TestTicketLandRow: the apply's own line, and the flow's refusal in the
// frame's words; no row without an apply line.
func TestTicketLandRow(t *testing.T) {
	base := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	landed := func(apply, line string, land board.Stage) board.Item {
		return board.Item{
			ID: "T-7", Status: "stopped", Apply: apply,
			Line:   board.Line{Kind: "escalate", Text: line},
			Stages: []board.Stage{land},
		}
	}
	active := board.Stage{Name: "land", State: board.StateActive, Start: base}
	failed := board.Stage{Name: "land", State: board.StateFailed}
	cases := []struct {
		name  string
		it    board.Item
		inner int
		want  []string
	}{
		{"an apply that is running", landed("apply: onto main at 9075d2b", "", active), 106,
			[]string{"land  apply: onto main at 9075d2b"}},
		{"the conflicts refusal", landed("apply: onto main at 9075d2b",
			"[cause: outside] apply refused: git apply found conflicts in internal/flow/continue.go; nothing was written",
			failed), 106,
			[]string{"land  apply: onto main at 9075d2b → refused: conflicts in internal/flow/continue.go"}},
		// The refusal is longer than the 110-column box draws, so the test
		// gives it a wider one; the box cuts such a line with "…".
		{"the nothing-to-apply refusal", landed("apply: onto main at 9075d2b",
			"apply refused: nothing to apply, the tested tree equals main at 9075d2b",
			failed), 130,
			[]string{"land  apply: onto main at 9075d2b → refused: nothing to apply, the tested tree equals main at 9075d2b"}},
		{"a refusal without the cause prefix", landed("apply: onto main at 9075d2b",
			"apply refused: nothing to apply, the tested tree equals main at 9075d2b",
			failed), 130,
			[]string{"land  apply: onto main at 9075d2b → refused: nothing to apply, the tested tree equals main at 9075d2b"}},
		{"no apply line", landed("", "apply refused: nothing to apply", failed), 106, nil},
		{"a landed task", landed("apply: onto main at 9075d2b", "",
			board.Stage{Name: "land", State: board.StateDone}), 106, nil},
	}
	for _, c := range cases {
		if got := detailLinesAt(t, board.Snapshot{}, c.it, c.inner); !slices.Equal(got, c.want) {
			t.Errorf("%s: detail rows = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestTicketReadyRow: the verified commit and the command that applies it, and
// the command alone when the board has no merge line.
func TestTicketReadyRow(t *testing.T) {
	ready := func(line string) board.Item {
		return board.Item{
			ID: "T-567", Status: "ready",
			Line: board.Line{Kind: "merge", Text: line},
		}
	}
	cases := []struct {
		name string
		it   board.Item
		want []string
	}{
		{"with the ready line", ready("ready: verified b93adaf, waits for a clean checkout"),
			[]string{"ready verified b93adaf · waits for a clean checkout; anjir2 continue T-567 applies it"}},
		{"without it", ready(""),
			[]string{"ready waits for a clean checkout; anjir2 continue T-567 applies it"}},
		{"a task that is not ready", board.Item{
			ID: "T-567", Status: "working",
			Line: board.Line{Kind: "merge", Text: "ready: verified b93adaf, waits for a clean checkout"},
		}, nil},
	}
	for _, c := range cases {
		if got := detailLines(t, board.Snapshot{}, c.it); !slices.Equal(got, c.want) {
			t.Errorf("%s: detail rows = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestTicketDetailRowsAreDetailRows: every detail row drops as a detail row and
// carries its task's id, so the fit gives up the lowest task's rows first.
func TestTicketDetailRowsAreDetailRows(t *testing.T) {
	s := busyDetailSnap()
	tasks := ticketsTasks(s)
	for _, it := range tasks {
		for _, r := range detailRows(s, it, 9, 106) {
			if r.drop != dropJoinRow {
				t.Errorf("%s: a detail row drops as %v, want dropJoinRow", it.ID, r.drop)
			}
			if r.id != it.ID {
				t.Errorf("%s: a detail row carries the id %q, want %q", it.ID, r.id, it.ID)
			}
		}
	}

	box := ticketsBox(s, tasks, 110, busyNow(), false)
	var want []string
	for _, r := range box {
		if r.drop == dropJoinRow {
			want = append(want, r.id)
		}
	}
	slices.SortFunc(want, board.IDCmp)
	if !slices.Equal(want, []string{"T-562", "T-565", "T-566", "T-567", "T-569", "T-570"}) {
		t.Fatalf("the box's detail rows are %q, want one per task", want)
	}
	for drop := 0; drop <= len(want); drop++ {
		fitted := fitSections([]section{{rows: box, step: stepKeep}}, len(box)-drop)
		var got []string
		for _, r := range fitted {
			if r.drop == dropJoinRow {
				got = append(got, r.id)
			}
		}
		slices.SortFunc(got, board.IDCmp)
		if !slices.Equal(got, want[drop:]) {
			t.Errorf("%d rows given up: detail rows %q, want %q", drop, got, want[drop:])
		}
		if len(fitted) != len(box)-drop {
			t.Errorf("%d rows given up: the box has %d rows, want %d", drop, len(fitted), len(box)-drop)
		}
	}
}

// TestTicketDetailColor: the detail rows' colours leave their text alone, and
// every word of the frame keeps its own style.
func TestTicketDetailColor(t *testing.T) {
	s := mainTicketsSnap()
	tasks := ticketsTasks(s)
	for i, r := range ticketsBox(s, tasks, 110, wideNow(), false) {
		plain := plainText(r.parts)
		if got := sgrRE.ReplaceAllString(fit(r.parts, 110, true), ""); got != plain {
			t.Errorf("row %d: colours change the text\n got: %q\nwant: %q", i, got, plain)
		}
	}

	// The last row: the seat magenta, the label and the rest dim.
	last := detailRows(s, itemNamed(t, s, "T-571"), 9, 106)
	if len(last) != 1 {
		t.Fatalf("T-571 has %d detail rows, want its last row", len(last))
	}
	if got := rowPart(t, last[0].parts, "code-reviewer"); got.sgr != ticketSeat {
		t.Errorf("the last row's seat is %q, want %q", got.sgr, ticketSeat)
	}
	if !hasPart(last[0].parts, " · pi kenari/glm-5-3 · ended by the stop", dim) {
		t.Errorf("the last row's rest is not dim: %q", last[0].parts)
	}
	if !hasPart(last[0].parts, "last  ", dim) {
		t.Errorf("the last row's label is not dim: %q", last[0].parts)
	}

	// The now row: the seat magenta, the harness, model and pane plain.
	now := detailRows(s, itemNamed(t, s, "T-572"), 9, 106)
	if len(now) != 2 {
		t.Fatalf("T-572 has %d detail rows, want its now and lane rows", len(now))
	}
	if got := rowPart(t, now[0].parts, "code-reviewer"); got.sgr != ticketSeat {
		t.Errorf("the now row's seat is %q, want %q", got.sgr, ticketSeat)
	}
	if got := rowPart(t, now[0].parts, " · pi kenari/glm-5-3 · w8:p1AS"); got.sgr != "" {
		t.Errorf("the now row's harness is %q, want no colour", got.sgr)
	}

	// The lane row: every lane yellow, the lane the round reached green, the
	// head and the reasons dim.
	if !hasPart(now[1].parts, "review fell back: ", dim) {
		t.Errorf("the lane row's head is not dim: %q", now[1].parts)
	}
	if got := rowPart(t, now[1].parts, "zai/glm-5.3"); got.sgr != yellow {
		t.Errorf("a lane name is %q, want %q", got.sgr, yellow)
	}
	if got := rowPart(t, now[1].parts, "kenari/glm-5-3"); got.sgr != green {
		t.Errorf("the last lane is %q, want %q", got.sgr, green)
	}
	if !hasPart(now[1].parts, " error 1308", dim) {
		t.Errorf("a lane reason is not dim: %q", now[1].parts)
	}

	// A lane row that ended on no lane draws its last lane like every other
	// lane, never as the lane the round reached: no green cell, and the
	// "blocked → no lane left" tail dim.
	stuck := board.Item{
		ID: "T-7", Status: "stopped",
		Line:  board.Line{Kind: "escalate", Text: "provider error: 1308; no reviewer lane left (tried: zai/glm-5.3); worktree kept"},
		Lanes: laneChain("lane review pi/zai/glm-5.3 -> pi/openai/gpt-6.1-sol: provider blocked (1308)"),
	}
	lane := detailRows(board.Snapshot{}, stuck, 9, 106)
	if len(lane) != 1 {
		t.Fatalf("a stop on no lane has %d detail rows, want its lane row", len(lane))
	}
	if got := rowPart(t, lane[0].parts, "openai/gpt-6.1-sol"); got.sgr != yellow {
		t.Errorf("the lane a round ran out on is %q, want %q", got.sgr, yellow)
	}
	if !hasPart(lane[0].parts, " blocked → no lane left", dim) {
		t.Errorf("the no-lane tail is not dim: %q", lane[0].parts)
	}
	for _, p := range lane[0].parts {
		if p.sgr == green {
			t.Errorf("a stop on no lane draws a green cell: %q", p.text)
		}
	}

	// The land rows: the apply dim, a refusal red; the ready row's command
	// cyan.
	busy := busyDetailSnap()
	land := detailRows(busy, itemNamed(t, busy, "T-565"), 9, 106)
	if len(land) != 1 {
		t.Fatalf("T-565 has %d detail rows, want its land row", len(land))
	}
	if !hasPart(land[0].parts, "apply: onto main at 9075d2b → ", dim) {
		t.Errorf("the land row's apply is not dim: %q", land[0].parts)
	}
	if !hasPart(land[0].parts, "refused: conflicts in internal/flow/continue.go", red) {
		t.Errorf("the refusal is not red: %q", land[0].parts)
	}
	running := detailRows(busy, itemNamed(t, busy, "T-562"), 9, 106)
	if len(running) != 1 || !hasPart(running[0].parts, "apply: onto main at 9075d2b", dim) {
		t.Errorf("the applying task's land row is %q, want the apply dim", plainBox(running))
	}
	readyRow := detailRows(busy, itemNamed(t, busy, "T-567"), 9, 106)
	if len(readyRow) != 1 {
		t.Fatalf("T-567 has %d detail rows, want its ready row", len(readyRow))
	}
	if got := rowPart(t, readyRow[0].parts, "anjir2 continue T-567"); got.sgr != ticketCyan {
		t.Errorf("the ready command is %q, want %q", got.sgr, ticketCyan)
	}
}

// TestTicketReadyRowHeld: a held ready task's detail row reads the durable
// ready line and names the commit and the continue command that lands it.
func TestTicketReadyRowHeld(t *testing.T) {
	it := board.Item{
		ID: "T-567", Status: "ready",
		ReadyLine: "ready: held b93adaf, continue lands it as a squash commit",
		Line:      board.Line{Kind: "report", Text: "later note"},
	}
	want := []string{"ready verified b93adaf · held; anjir2 continue T-567 lands it"}
	if got := detailLines(t, board.Snapshot{}, it); !slices.Equal(got, want) {
		t.Errorf("held ticket ready row = %q, want %q", got, want)
	}
}
