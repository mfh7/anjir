package draw

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The card box is the approved Narrow and BusyNarrow frames' own box: BL3a's
// cards with the detail rows under them, and no blank row between the cards
// (Q3 a). The goldens are BL3a's, read as they are.

// TestCardsBoxMatchesMockup: the whole card box at 60 columns is the mockup's
// box, byte for byte, detail rows and row count included.
func TestCardsBoxMatchesMockup(t *testing.T) {
	cases := []struct {
		name   string
		snap   board.Snapshot
		now    time.Time
		golden []string
	}{
		{"Narrow", mainTicketsSnap(), wideNow(), mainCardsGolden},
		{"BusyNarrow", busyCardSnap(), busyNow(), busyCardsGolden},
	}
	for _, tc := range cases {
		got := plainBox(cardsBox(tc.snap, ticketsTasks(tc.snap), 60, tc.now))
		if len(got) != len(tc.golden) {
			t.Fatalf("%s: the box has %d rows, want %d:\n%s",
				tc.name, len(got), len(tc.golden), strings.Join(got, "\n"))
		}
		if !slices.Equal(got, tc.golden) {
			t.Errorf("%s: box rows differ\n got:\n%s\nwant:\n%s",
				tc.name, strings.Join(got, "\n"), strings.Join(tc.golden, "\n"))
		}
	}
}

// cardDetailLines is the text of a task's card detail rows in a box of the
// given content width, borders and padding left out: "<label>  <text>".
func cardDetailLines(t *testing.T, s board.Snapshot, it board.Item, inner int) []string {
	t.Helper()
	var out []string
	for _, r := range cardDetailRows(s, it, inner) {
		line := plainText(r.parts)
		cells := []rune(line)
		if len(cells) < 4 {
			t.Fatalf("card detail row %q is too short", line)
		}
		out = append(out, strings.TrimSpace(string(cells[2:len(cells)-2])))
	}
	return out
}

// TestCardNowRow: the seat that works on a task, from its team member without
// the harness and the pane, else from the task's own run; an applying task and
// one outside the working group have no row.
func TestCardNowRow(t *testing.T) {
	base := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	working := board.Item{
		ID: "T-7", Title: "a task", Tier: "reviewed", Status: "working", Created: base,
		Stages: []board.Stage{waitingStage("write"), waitingStage("land")},
	}
	applying := working
	applying.Stages = []board.Stage{waitingStage("write"), {Name: "land", State: board.StateActive}}
	withRun := working
	withRun.Run = "code-writer pi / kenari/deepseek-v4-1-flash"
	outside := board.Snapshot{
		Groups: []board.Group{{Name: board.GroupNeeds, Items: []board.Item{working}}},
		Team:   []board.Member{{Seat: "code-writer", Model: "qwen", Task: "T-7"}},
	}
	cases := []struct {
		name string
		snap board.Snapshot
		it   board.Item
		want []string
	}{
		{"a member with an actor", workingSnap(working, board.Member{
			Seat: "code-writer", Actor: "ada", Agent: "pi", Model: "qwen", Pane: "w8:p1", Task: "T-7",
		}), working, []string{"now  code-writer ada · qwen"}},
		{"a member without an actor", workingSnap(working, board.Member{
			Seat: "code-reviewer", Agent: "pi", Model: "kenari/glm-5-3", Task: "T-7",
		}), working, []string{"now  code-reviewer · kenari/glm-5-3"}},
		{"a member with no model", workingSnap(working, board.Member{
			Seat: "code-writer", Agent: "pi", Task: "T-7",
		}), working, []string{"now  code-writer"}},
		{"a member with a model and no seat", workingSnap(working, board.Member{
			Model: "qwen", Task: "T-7",
		}), working, []string{"now  qwen"}},
		{"an actor-only member before an eligible one", workingSnap(working,
			board.Member{Actor: "orphan", Task: "T-7"},
			board.Member{Seat: "code-writer", Model: "qwen", Task: "T-7"},
		), working, []string{"now  code-writer · qwen"}},
		{"an actor-only member before the task's run", workingSnap(withRun,
			board.Member{Actor: "orphan", Task: "T-7"},
		), withRun, []string{"now  code-writer · kenari/deepseek-v4-1-flash"}},
		{"an actor-only member alone", workingSnap(working,
			board.Member{Actor: "orphan", Task: "T-7"},
		), working, nil},
		{"the task's own run", workingSnap(withRun), withRun,
			[]string{"now  code-writer · kenari/deepseek-v4-1-flash"}},
		{"neither a member nor a run", workingSnap(working), working, nil},
		{"a member of another task", workingSnap(working, board.Member{
			Seat: "code-writer", Task: "T-8",
		}), working, nil},
		{"applying", workingSnap(applying, board.Member{
			Seat: "code-writer", Agent: "pi", Model: "qwen", Task: "T-7",
		}), applying, nil},
		{"outside the working group", outside, working, nil},
	}
	for _, tc := range cases {
		if got := cardDetailLines(t, tc.snap, tc.it, 56); !slices.Equal(got, tc.want) {
			t.Errorf("%s: detail rows = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestCardLaneRowWords: every cause of a lane hop in the card's words, the lane
// names of two and three segments, the two endings of a chain, and the newest
// round only.
func TestCardLaneRowWords(t *testing.T) {
	// The lane lines of internal/board/testdata/events_real.tsv, copied
	// verbatim, each with the card row it draws.
	lines := []struct{ line, want string }{
		{"lane review pi/kenari/glm-5-3 -> pi/openai/gpt-6.1-sol: 816 changed lines over cap 600",
			"lane kenari over cap 600 → openai"},
		{"lane review pi/zai/glm-5.3 -> pi/openai/gpt-6.1-sol: provider blocked (1308)",
			"lane zai 1308 → openai"},
		{`lane review pi/openai/gpt-6.1-sol -> pi/kenari/glm-5-3: provider blocked ("The ChatGPT user has reached their Subscription Sharing usage limit. Ask the use")`,
			"lane openai blocked → kenari"},
		{"lane brief pi/zai/glm-5.3 -> pi/openai/gpt-6.1-sol: provider blocked (1308)",
			"lane zai 1308 → openai"},
		{"lane review other/glm -> sol/sol-model: not during Mon-Fri 13:00-17:00 +00:00",
			"lane glm off → sol-model"},
		{"lane review other/glm kept over cap 300 (512 lines) by D-9",
			"lane glm kept"},
		{"lane review alpha/m-a skipped: provider blocked at 2026-11-22T01:00:00Z (usage_limit_reached)",
			"lane m-a skipped"},
		{"lane review pi/zai/glm-5.3 -> pi/openai/gpt-6.1-sol: a new reason",
			"lane zai a new reason → openai"},
	}
	for _, c := range lines {
		it := board.Item{ID: "T-7", Status: "working", Lanes: laneChain(c.line)}
		if got := cardDetailLines(t, board.Snapshot{}, it, 56); !slices.Equal(got, []string{c.want}) {
			t.Errorf("%q: detail rows = %q, want %q", c.line, got, c.want)
		}
	}

	// A cause the drawer reads without a Why to parse: the cap's number is
	// missing, and the provider label is too long for the card.
	hops := []struct {
		name string
		hop  board.LaneHop
		want string
	}{
		{
			"a cap without the numbers",
			board.LaneHop{Kind: "review", From: "pi/zai/glm-5.3", To: "pi/openai/gpt-6.1-sol",
				Cause: "cap", Why: "the diff outgrew the cap"},
			"lane zai the diff outgrew the cap → openai",
		},
		{
			"a blocked label of more than 8 cells",
			board.LaneHop{Kind: "review", From: "pi/zai/glm-5.3", To: "pi/openai/gpt-6.1-sol",
				Cause: "blocked", Label: "usage_limit_reached", Why: "provider blocked (usage_limit_reached)"},
			"lane zai blocked → openai",
		},
	}
	for _, c := range hops {
		it := board.Item{ID: "T-7", Status: "working", Lanes: []board.LaneHop{c.hop}}
		if got := cardDetailLines(t, board.Snapshot{}, it, 56); !slices.Equal(got, []string{c.want}) {
			t.Errorf("%s: detail rows = %q, want %q", c.name, got, c.want)
		}
	}

	// Only the newest round's hops are drawn, oldest first.
	twoRounds := board.Item{ID: "T-7", Status: "working", Lanes: laneChain(
		"lane review pi/kenari/glm-5-3 -> pi/openai/gpt-6.1-sol: 816 changed lines over cap 600",
		"lane brief pi/zai/glm-5.3 -> pi/kenari/glm-5-3: provider blocked (1308)",
	)}
	if got, want := cardDetailLines(t, board.Snapshot{}, twoRounds, 56), []string{"lane zai 1308 → kenari"}; !slices.Equal(got, want) {
		t.Errorf("two rounds: detail rows = %q, want %q", got, want)
	}

	// A cleared block and a lane that started inside its own block are no
	// moves, so they leave no lane row at all.
	for _, line := range []string{
		"lane review pi/zai/glm-5.3 block of 2026-11-22T01:00:00Z cleared: quota reads 40 percent left",
		"lane review pi/zai/glm-5.3 started inside the provider block of 2026-11-22T01:00:00Z (usage_limit_reached): named by the user",
	} {
		it := board.Item{ID: "T-7", Status: "working", Lanes: laneChain(line)}
		if got := cardDetailLines(t, board.Snapshot{}, it, 56); len(got) != 0 {
			t.Errorf("%q: detail rows = %q, want none", line, got)
		}
	}

	// The lane a round reached last is green and the only green piece; a chain
	// whose last hop did not move has no green piece at all.
	cases := []struct {
		name  string
		lanes []string
		want  []string
	}{
		{
			"a move",
			[]string{"lane review pi/zai/glm-5.3 -> pi/openai/gpt-6.1-sol: provider blocked (1308)"},
			[]string{"openai"},
		},
		{
			"two moves",
			[]string{
				"lane review pi/zai/glm-5.3 -> pi/openai/gpt-6.1-sol: provider blocked (1308)",
				"lane review pi/openai/gpt-6.1-sol -> pi/kenari/glm-5-3: provider blocked (out of quota)",
			},
			[]string{"kenari"},
		},
		{
			"no move",
			[]string{"lane review other/glm kept over cap 300 (512 lines) by D-9"},
			nil,
		},
	}
	for _, c := range cases {
		it := board.Item{ID: "T-7", Status: "working", Lanes: laneChain(c.lanes...)}
		rows := cardDetailRows(board.Snapshot{}, it, 56)
		if len(rows) != 1 {
			t.Fatalf("%s: %d detail rows, want its lane row", c.name, len(rows))
		}
		var greens []string
		for i, p := range rows[0].parts {
			if p.sgr == green {
				greens = append(greens, p.text)
				continue
			}
			if i == 0 || i == len(rows[0].parts)-1 {
				continue
			}
			if p.sgr != dim && p.sgr != "" {
				t.Errorf("%s: the piece %q has the style %q, want dim", c.name, p.text, p.sgr)
			}
		}
		if !slices.Equal(greens, c.want) {
			t.Errorf("%s: the green pieces are %q, want %q", c.name, greens, c.want)
		}
	}
}

// TestCardLandRow: the apply's own line without its prefix; no row without an
// apply line, and none for a failed land.
func TestCardLandRow(t *testing.T) {
	base := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	active := board.Stage{Name: "land", State: board.StateActive, Start: base}
	failed := board.Stage{Name: "land", State: board.StateFailed}
	cases := []struct {
		name string
		it   board.Item
		want []string
	}{
		{
			"active with an apply",
			board.Item{ID: "T-7", Status: "working", Apply: "apply: onto main at 9075d2b",
				Stages: []board.Stage{waitingStage("write"), active}},
			[]string{"land onto main at 9075d2b"},
		},
		{
			"active without an apply",
			board.Item{ID: "T-7", Status: "working", Stages: []board.Stage{waitingStage("write"), active}},
			nil,
		},
		{
			"a failed land",
			board.Item{ID: "T-7", Status: "stopped", Apply: "apply: onto main at 9075d2b",
				Line:   board.Line{Kind: "escalate", Text: "apply refused: git apply found conflicts in a.go"},
				Stages: []board.Stage{waitingStage("write"), failed}},
			nil,
		},
	}
	for _, tc := range cases {
		if got := cardDetailLines(t, board.Snapshot{}, tc.it, 56); !slices.Equal(got, tc.want) {
			t.Errorf("%s: detail rows = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestCardReadyRow: the verified commit when the merge line names it, else the
// bare wait; the row has no label and no command.
func TestCardReadyRow(t *testing.T) {
	cases := []struct {
		name string
		it   board.Item
		want string
	}{
		{
			"with the commit",
			board.Item{ID: "T-567", Status: "ready",
				Line: board.Line{Kind: "merge", Text: "ready: verified b93adaf, waits for a clean checkout"}},
			"verified b93adaf · waits for a clean checkout",
		},
		{
			"without the commit",
			board.Item{ID: "T-567", Status: "ready", Line: board.Line{Kind: "merge", Text: "ready: merged"}},
			"waits for a clean checkout",
		},
	}
	for _, tc := range cases {
		if got := cardDetailLines(t, board.Snapshot{}, tc.it, 56); !slices.Equal(got, []string{tc.want}) {
			t.Errorf("%s: detail rows = %q, want %q", tc.name, got, tc.want)
			continue
		}
		rows := cardDetailRows(board.Snapshot{}, tc.it, 56)
		plain := plainText(rows[0].parts)
		if want := "│   " + tc.want; !strings.HasPrefix(plain, want) {
			t.Errorf("%s: the row is %q, want it to start %q", tc.name, plain, want)
		}
	}
	if got := cardDetailLines(t, board.Snapshot{}, board.Item{ID: "T-567", Status: "working"}, 56); len(got) != 0 {
		t.Errorf("a task that is not ready: detail rows = %q, want none", got)
	}
}

// TestCardStoppedHasNoDetailRows: a task that waits for you has no detail row,
// even with a member, lanes and an apply: its why and next are the needs-you
// box's (Q6 a). Its card is the head, the title and the track.
func TestCardStoppedHasNoDetailRows(t *testing.T) {
	base := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	stopped := board.Item{
		ID: "T-566", Title: "a stop", Tier: "reviewed", Status: "stopped", Created: base,
		Run:   "code-reviewer pi / zai/glm-5.3",
		Apply: "apply: onto main at 9075d2b",
		Line:  board.Line{Kind: "escalate", Text: "no reviewer lane started: worktree kept"},
		Stages: []board.Stage{
			doneStage("write", base, time.Minute),
			{Name: "review", State: board.StateFailed},
		},
		Lanes: laneChain("lane review pi/zai/glm-5.3 -> pi/openai/gpt-6.1-sol: 841 changed lines over cap 600"),
	}
	blocked := stopped
	blocked.ID = "T-565"
	blocked.Status = "working"
	blocked.Line = board.Line{Kind: "api-block", Text: "api call blocked"}
	blocked.Stages = []board.Stage{
		doneStage("write", base, time.Minute),
		{Name: "land", State: board.StateActive, Start: base},
	}
	cases := []struct {
		name string
		it   board.Item
	}{
		{"stopped", stopped},
		{"api-block", blocked},
	}
	for _, tc := range cases {
		s := workingSnap(tc.it, board.Member{Seat: "code-writer", Model: "qwen", Task: tc.it.ID})
		if got := cardDetailRows(s, tc.it, 56); len(got) != 0 {
			t.Errorf("%s: %d detail rows, want none", tc.name, len(got))
		}
		rows := ticketCard(tc.it, cardIDCells([]board.Item{tc.it}), 56, wideNow())
		if len(rows) != 3 {
			t.Fatalf("%s: the card has %d rows, want head, title and track", tc.name, len(rows))
		}
		if !rows[0].title {
			t.Errorf("%s: the first row is not the card's head row", tc.name)
		}
		if !strings.Contains(plainText(rows[1].parts), tc.it.Title) {
			t.Errorf("%s: the title row is %q", tc.name, plainText(rows[1].parts))
		}
	}
}

// TestCardDetailRowsAreDetailRows: every detail row drops as a detail row and
// carries its task's id, so the fit gives up the lowest task's row first and
// keeps the head, the title, the track and the borders.
func TestCardDetailRowsAreDetailRows(t *testing.T) {
	s := busyCardSnap()
	tasks := ticketsTasks(s)
	for _, it := range tasks {
		for _, r := range cardDetailRows(s, it, 56) {
			if r.drop != dropJoinRow {
				t.Errorf("%s: a detail row drops as %v, want dropJoinRow", it.ID, r.drop)
			}
			if r.id != it.ID {
				t.Errorf("%s: a detail row carries the id %q, want %q", it.ID, r.id, it.ID)
			}
		}
	}

	box := cardsBox(s, tasks, 60, busyNow())
	var want []string
	for _, r := range box {
		if r.drop == dropJoinRow {
			want = append(want, r.id)
		}
	}
	slices.SortFunc(want, board.IDCmp)
	if !slices.Equal(want, []string{"T-562", "T-567", "T-569", "T-570"}) {
		t.Fatalf("the box's detail rows are %q, want one per task that has one", want)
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

// TestCardsBoxWidths: every row of the card box is exactly the box's width, at
// the narrow end of the card and at a pane wider than the box, and the title
// counts the open tasks.
func TestCardsBoxWidths(t *testing.T) {
	one := mainTicketsSnap()
	one.Groups = one.Groups[1:]
	cases := []struct {
		name string
		snap board.Snapshot
		now  time.Time
		open string
	}{
		{"Narrow", mainTicketsSnap(), wideNow(), "tickets · 2 open"},
		{"BusyNarrow", busyCardSnap(), busyNow(), "tickets · 6 open"},
		{"one task", one, wideNow(), "tickets · 1 open"},
	}
	for _, tc := range cases {
		tasks := ticketsTasks(tc.snap)
		for _, width := range []int{12, 40, 60, 80, 96} {
			rows := cardsBox(tc.snap, tasks, width, tc.now)
			for i, r := range rows {
				if w := Cells(plainText(r.parts)); w != width {
					t.Errorf("%s at %d: row %d is %d cells: %q", tc.name, width, i, w, plainText(r.parts))
				}
			}
			if width < 40 {
				continue
			}
			if top := plainText(rows[0].parts); !strings.Contains(top, tc.open) {
				t.Errorf("%s at %d: the title is %q, want %q", tc.name, width, top, tc.open)
			}
		}
	}
}

// TestCardsBoxColor: the title, the borders, the labels and the detail rows'
// own words keep their styles, and colour never changes a row's text.
func TestCardsBoxColor(t *testing.T) {
	cases := []struct {
		name string
		snap board.Snapshot
		now  time.Time
	}{
		{"Narrow", mainTicketsSnap(), wideNow()},
		{"BusyNarrow", busyCardSnap(), busyNow()},
	}
	for _, tc := range cases {
		tasks := ticketsTasks(tc.snap)
		box := cardsBox(tc.snap, tasks, 60, tc.now)

		// The title: "tickets" bold and the count dim; the borders dim.
		if !hasPart(box[0].parts, "tickets", bold) {
			t.Errorf("%s: the title is not bold: %q", tc.name, box[0].parts)
		}
		if !hasPart(box[0].parts, fmt.Sprintf(" · %d open", len(tasks)), dim) {
			t.Errorf("%s: the count is not dim: %q", tc.name, box[0].parts)
		}
		if !hasPart(box[0].parts, "╭─ ", dim) {
			t.Errorf("%s: the top border is not dim: %q", tc.name, box[0].parts)
		}
		if bottom := box[len(box)-1].parts; len(bottom) != 1 || bottom[0].sgr != dim {
			t.Errorf("%s: the bottom border is not dim: %q", tc.name, bottom)
		}

		// Colour never changes the text of a row.
		for i, r := range box {
			plain := plainText(r.parts)
			if got := sgrRE.ReplaceAllString(fit(r.parts, 60, true), ""); got != plain {
				t.Errorf("%s row %d: colours change the text\n got: %q\nwant: %q", tc.name, i, got, plain)
			}
		}

		for _, it := range tasks {
			rows := cardDetailRows(tc.snap, it, 56)
			// The now row: two blanks, the dim label, the seat magenta and the
			// model dim.
			if r, ok := cardRowWith(rows, "now  "); ok {
				if len(r.parts) < 6 {
					t.Fatalf("%s %s: the now row has %d pieces", tc.name, it.ID, len(r.parts))
				}
				if r.parts[1] != (part{"  ", ""}) || r.parts[2] != (part{"now  ", dim}) {
					t.Errorf("%s %s: the now row starts %q", tc.name, it.ID, r.parts[:3])
				}
				if r.parts[3].sgr != ticketSeat || r.parts[3].text == "" {
					t.Errorf("%s %s: the seat is %q, want %q", tc.name, it.ID, r.parts[3], ticketSeat)
				}
				if !strings.HasPrefix(r.parts[4].text, " · ") || r.parts[4].sgr != dim {
					t.Errorf("%s %s: the model is %q, want dim after \" · \"", tc.name, it.ID, r.parts[4])
				}
			}
			// The lane row: the label and the reasons dim, the lane the round
			// reached last green.
			if r, ok := cardRowWith(rows, "lane "); ok {
				if r.parts[2] != (part{"lane ", dim}) {
					t.Errorf("%s %s: the lane row's label is %q, want dim", tc.name, it.ID, r.parts[2])
				}
				var greens []string
				for i, p := range r.parts {
					if p.sgr == green {
						greens = append(greens, p.text)
						continue
					}
					if i == 0 || i == len(r.parts)-1 {
						continue
					}
					if p.sgr != dim && p.sgr != "" {
						t.Errorf("%s %s: the lane piece %q has the style %q", tc.name, it.ID, p.text, p.sgr)
					}
				}
				if len(greens) > 1 {
					t.Errorf("%s %s: the lane row has %d green pieces: %q", tc.name, it.ID, len(greens), greens)
				}
			}
			// The land row and the ready row: the label and the text dim.
			if r, ok := cardRowWith(rows, "land "); ok {
				if r.parts[2] != (part{"land ", dim}) || r.parts[3].sgr != dim {
					t.Errorf("%s %s: the land row is %q, want dim", tc.name, it.ID, r.parts[:4])
				}
			}
			if r, ok := cardRowWith(rows, "waits for a clean checkout"); ok {
				if r.parts[2].sgr != dim {
					t.Errorf("%s %s: the ready row is %q, want dim", tc.name, it.ID, r.parts[2])
				}
			}
		}
	}
}

// cardRowWith is the first of rows whose plain text holds text.
func cardRowWith(rows []row, text string) (row, bool) {
	for _, r := range rows {
		if strings.Contains(plainText(r.parts), text) {
			return r, true
		}
	}
	return row{}, false
}

// TestCardReadyRowHeld: a held ready task's card row reads the durable ready
// line, names the verified commit and says continue lands it, with no id and
// no command; the apply row stays byte-identical.
func TestCardReadyRowHeld(t *testing.T) {
	it := board.Item{
		ID: "T-567", Status: "ready",
		ReadyLine: "ready: held b93adaf, continue lands it as a squash commit",
		Line:      board.Line{Kind: "report", Text: "later note"},
	}
	got := cardDetailLines(t, board.Snapshot{}, it, 56)
	want := []string{"verified b93adaf · held; continue lands it"}
	if !slices.Equal(got, want) {
		t.Fatalf("held card ready row = %q, want %q", got, want)
	}
	for _, bad := range []string{"anjir2", "waits", "ready to apply"} {
		if strings.Contains(got[0], bad) {
			t.Errorf("held card ready row %q must not contain %q", got[0], bad)
		}
	}

	apply := board.Item{
		ID: "T-567", Status: "ready",
		ReadyLine: "ready: verified b93adaf, waits for a clean checkout",
		Line:      board.Line{Kind: "merge", Text: "ready: verified b93adaf, waits for a clean checkout"},
	}
	if got := cardDetailLines(t, board.Snapshot{}, apply, 56); !slices.Equal(got, []string{"verified b93adaf · waits for a clean checkout"}) {
		t.Errorf("apply card ready row = %q, want unchanged apply wording", got)
	}
}
