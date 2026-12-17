package draw

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The card goldens come from the D-628 mockup's Narrow and BusyNarrow frames,
// through the extractor command of the BL3 brief (run 2026-11-23 on the mockup
// files):
//
//	cd <D-628 mockup project dir> && for f in Narrow:16:27 BusyNarrow:31:55; do n=${f%%:*}; r=${f#*:}; python3 -I ../rows.py $n.dc.html | sed -n "${r%%:*},${r#*:}p" | python3 -I -c "import sys,re; n=sys.argv[1]; D=[(r' · median run \d+m\d+',''),(r' · tests on the merge',''),(r'gpt-6\.1-sol quota','openai blocked'),(r'total (?=\d)','      '),(r'^  write ✓ › test ✓ › review ✓ › ready ◆','  brief ✓ › write ✓ › test ✓ › review ✓ › ready ◆')]; R=[l.rstrip('\n')[4:-1] for l in sys.stdin]; C=[(lambda c:[c:=re.sub(p,s,c) for p,s in D][-1])(x[2:-2]) for x in R[1:-1]]; C=[c for c in C if c.strip() and not re.match(r' {7}(median run|◎ )',c)]; K=[]; [K.append([c]) if c[0] in '■✗▸↻◆' else K[-1].append(c) for c in C]; K=K[::-1] if n=='Narrow' else K; [print(repr(x)) for x in [R[0]]+['│ '+c.rstrip().ljust(len(R[0])-4)+' │' for k in K for c in k]+[R[-1]]]" $n; done`
//
// Its output is the 34 rows below, each exactly 60 cells: the 10 rows of
// Narrow's box and the 24 of BusyNarrow's. Each derivation is the architect's
// recommended answer to one question: no median run and no "tests on the
// merge" (no board source), no odd mark (BL4), "openai blocked" for the long
// provider label, the total without "total", the brief word on T-567's track,
// no blank rows between cards, and Narrow's two cards in T-571, T-572 order.
var (
	mainCardsGolden = []string{
		`╭─ tickets · 2 open ───────────────────────────────────────╮`,
		`│ ■ T-571  review stopped                            30m13 │`,
		`│   LANDMODE L4b1 "board ready row"                        │`,
		`│   brief ✓ › write ✓ › test ✓ › review ■ › land ·         │`,
		`│ ▸ T-572  review 8m25                               31m09 │`,
		`│   DEGEN1c1 "seat odd detection"                          │`,
		`│   brief ✓ › write ✓ › test ✓ › review ▸ › land ·         │`,
		`│   now  code-reviewer · kenari/glm-5-3                    │`,
		`│   lane zai 1308 → openai blocked → kenari                │`,
		`╰──────────────────────────────────────────────────────────╯`,
	}
	busyCardsGolden = []string{
		`╭─ tickets · 6 open ───────────────────────────────────────╮`,
		`│ ■ T-566  review: no lane                           22m08 │`,
		`│   DEGEN1a "odd detection"                                │`,
		`│   brief ✓ › write ✓ › test ✓ › review ■ › land ·         │`,
		`│ ✗ T-565  apply failed                              49m07 │`,
		`│   LANDMODE L4a2c1 "apply crash safety"                   │`,
		`│   write ✓ › test ✓ › review ✓ › apply ✗                  │`,
		`│ ▸ T-569  review 4m27                               28m05 │`,
		`│   DEGEN1b1 "odd mark"                                    │`,
		`│   write ✓ › test ✓ › review ▸ › land ·                   │`,
		`│   now  code-reviewer · zai/glm-5.3                       │`,
		`│ ▸ T-570  write 13m52                               17m15 │`,
		`│   DEGEN1b2 "odd run-pane action"                         │`,
		`│   brief ✓ › write ▸ › test · › review · › land ·         │`,
		`│   now  code-writer · kenari/deepseek-v4-1-flash          │`,
		`│ ↻ T-562  applying 0m40                             37m50 │`,
		`│   LANDMODE L4a2b1 "apply gate"                           │`,
		`│   write ✓ › test ✓ › review ✓ › apply ↻                  │`,
		`│   land onto main at 9075d2b                              │`,
		`│ ◆ T-567  ready                                     47m42 │`,
		`│   LANDMODE L4a2c2 "apply parallel safety"                │`,
		`│   brief ✓ › write ✓ › test ✓ › review ✓ › ready ◆        │`,
		`│   verified b93adaf · waits for a clean checkout          │`,
		`╰──────────────────────────────────────────────────────────╯`,
	}
)

// busyCardSnap is busyDetailSnap with T-567's title as the frames write it. The
// BL2b fixture says "apply parallel gate" (Q16); the card tests set the frame's
// own title on their copy so the title row matches the golden.
func busyCardSnap() board.Snapshot {
	s := busyDetailSnap()
	for gi := range s.Groups {
		for i := range s.Groups[gi].Items {
			if s.Groups[gi].Items[i].ID == "T-567" {
				s.Groups[gi].Items[i].Title = `LANDMODE L4a2c2 "apply parallel safety"`
			}
		}
	}
	return s
}

// TestCardPhrase: the head row's state word follows the phrase table of G1, one
// rule at a time, with and without a known stage start.
func TestCardPhrase(t *testing.T) {
	now := wideNow()
	cases := []struct {
		name string
		item board.Item
		want string
	}{
		{
			"ready",
			board.Item{Status: "ready", Stages: []board.Stage{
				{Name: "land", State: board.StateWaiting, Note: board.NoteReady},
			}},
			"ready",
		},
		{
			"applying with a start",
			board.Item{Status: "working", Stages: []board.Stage{
				{Name: "land", State: board.StateActive, Start: now.Add(-40 * time.Second)},
			}},
			"applying 0m40",
		},
		{
			"applying without a start",
			board.Item{Status: "working", Stages: []board.Stage{
				{Name: "land", State: board.StateActive},
			}},
			"applying",
		},
		{
			"apply failed",
			board.Item{Status: "stopped", Stages: []board.Stage{
				{Name: "land", State: board.StateFailed},
			}},
			"apply failed",
		},
		{
			"no lane",
			board.Item{
				Status: "stopped",
				Line:   board.Line{Kind: "escalate", Text: "no reviewer lane started: nothing open"},
				Stages: []board.Stage{{Name: "review", State: board.StateFailed}},
			},
			"review: no lane",
		},
		{
			"failed stage with an end",
			board.Item{Status: "stopped", Stages: []board.Stage{
				{Name: "review", State: board.StateFailed, Start: now.Add(-time.Minute), End: now},
			}},
			"review failed",
		},
		{
			"failed stage without an end",
			board.Item{Status: "stopped", Stages: []board.Stage{
				{Name: "review", State: board.StateFailed},
			}},
			"review stopped",
		},
		{
			"stopped with no failed stage",
			board.Item{Status: "stopped"},
			"stopped",
		},
		{
			"api-block with no failed stage",
			board.Item{Status: "working", Line: board.Line{Kind: "api-block"}},
			"api-block",
		},
		{
			"active stage with a start",
			board.Item{Status: "working", Stages: []board.Stage{
				{Name: "write", State: board.StateDone},
				{Name: "review", State: board.StateActive, Start: now.Add(-(8*time.Minute + 25*time.Second))},
			}},
			"review 8m25",
		},
		{
			"active stage without a start",
			board.Item{Status: "working", Stages: []board.Stage{
				{Name: "review", State: board.StateActive},
			}},
			"review",
		},
		{
			"brief round before the stages",
			board.Item{Status: "working",
				Brief:  board.Stage{Name: "brief", State: board.StateActive, Start: now.Add(-time.Minute)},
				Stages: []board.Stage{{Name: "write", State: board.StateActive}},
			},
			"brief 1m00",
		},
		{
			"waits for the next stage",
			board.Item{Status: "working", Stages: []board.Stage{
				{Name: "write", State: board.StateDone},
				{Name: "test", State: board.StateWaiting},
			}},
			"waits for test",
		},
		{
			"no stage and no brief round",
			board.Item{},
			"",
		},
	}
	for _, tc := range cases {
		if got := cardPhrase(tc.item, now); got != tc.want {
			t.Errorf("%s: phrase %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestCardTrack: the word track names every stage, one case per row of G1's
// track table, with the brief round left out when it ran nothing.
func TestCardTrack(t *testing.T) {
	now := wideNow()
	cases := []struct {
		name string
		item board.Item
		want []part
	}{
		{
			"done stage",
			board.Item{Stages: []board.Stage{{Name: "write", State: board.StateDone}}},
			[]part{{"write", ""}, {" ✓", green}},
		},
		{
			"done blocking review",
			board.Item{Stages: []board.Stage{{Name: "review", State: board.StateDone, Note: "blocking"}}},
			[]part{{"review ✗", ticketRed}},
		},
		{
			"active stage",
			board.Item{Stages: []board.Stage{{Name: "review", State: board.StateActive}}},
			[]part{{"review ▸", ticketCyan}},
		},
		{
			"active land",
			board.Item{Stages: []board.Stage{{Name: "land", State: board.StateActive}}},
			[]part{{"apply ↻", ticketCyan}},
		},
		{
			"failed land",
			board.Item{Stages: []board.Stage{{Name: "land", State: board.StateFailed}}},
			[]part{{"apply ✗", ticketRed}},
		},
		{
			"failed stage with an end",
			board.Item{Stages: []board.Stage{
				{Name: "verify", State: board.StateFailed, Start: now, End: now},
			}},
			[]part{{"verify ✗", ticketRed}},
		},
		{
			"failed stage without an end",
			board.Item{Stages: []board.Stage{{Name: "review", State: board.StateFailed}}},
			[]part{{"review ■", ticketRed}},
		},
		{
			"ready land",
			board.Item{Stages: []board.Stage{
				{Name: "land", State: board.StateWaiting, Note: board.NoteReady},
			}},
			[]part{{"ready ◆", ticketYellow}},
		},
		{
			"waiting stage",
			board.Item{Stages: []board.Stage{{Name: "test", State: board.StateWaiting}}},
			[]part{{"test ·", dim}},
		},
		{
			"brief round then stages",
			board.Item{
				Brief:  doneStage("brief", now, time.Minute),
				Stages: []board.Stage{{Name: "write", State: board.StateWaiting}},
			},
			[]part{{"brief", ""}, {" ✓", green}, {" › ", dim}, {"write ·", dim}},
		},
		{
			"reused brief left out",
			board.Item{
				Brief:  reusedBrief(now),
				Stages: []board.Stage{{Name: "write", State: board.StateWaiting}},
			},
			[]part{{"write ·", dim}},
		},
		{
			"skipped brief left out",
			board.Item{
				Brief:  board.Stage{Name: "brief", State: board.StateDone, Note: "skipped", Start: now, End: now},
				Stages: []board.Stage{{Name: "write", State: board.StateWaiting}},
			},
			[]part{{"write ·", dim}},
		},
		{
			"no brief round",
			board.Item{Stages: []board.Stage{{Name: "write", State: board.StateWaiting}}},
			[]part{{"write ·", dim}},
		},
		{
			"spec span",
			board.Item{
				Tier:   "spec",
				Stages: []board.Stage{doneStage("write", now, time.Minute), doneStage("test", now, time.Minute)},
			},
			[]part{{"write ✓ · test ✓", dim}},
		},
		{
			"no stage",
			board.Item{},
			nil,
		},
	}
	for _, tc := range cases {
		if got := cardTrack(tc.item); !slices.Equal(got, tc.want) {
			t.Errorf("%s: track %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestCardRowsMatchMockup: the head, title and track rows of every task are the
// mockup's own rows, byte for byte at the 60-cell card width.
func TestCardRowsMatchMockup(t *testing.T) {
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
		tasks := ticketsTasks(tc.snap)
		idCells := cardIDCells(tasks)
		for _, it := range tasks {
			rows := ticketCard(it, idCells, 56, tc.now)
			want := cardGoldenRows(t, tc.golden, it.ID, len(rows))
			for i, r := range rows {
				if got := plainText(r.parts); got != want[i] {
					t.Errorf("%s %s row %d:\n got: %q\nwant: %q", tc.name, it.ID, i, got, want[i])
				}
			}
		}
	}
}

// cardGoldenRows is the golden rows of one card: its head row, found by the id
// in the 5-cell id column, and the rows under it.
func cardGoldenRows(t *testing.T, golden []string, id string, n int) []string {
	t.Helper()
	for i, r := range golden {
		cells := []rune(r)
		if len(cells) < 9 || strings.TrimSpace(string(cells[4:9])) != id {
			continue
		}
		if i+n > len(golden) {
			t.Fatalf("%s: the golden has %d rows after the head, want %d", id, len(golden)-i, n)
		}
		return golden[i : i+n]
	}
	t.Fatalf("no golden head row for %s", id)
	return nil
}

// TestCardHeadKeepsTheTotal: a phrase too long for the head row is cut with "…"
// and the total stays right aligned at the inner end.
func TestCardHeadKeepsTheTotal(t *testing.T) {
	now := wideNow()
	it := board.Item{
		ID: "T-900", Title: "a long stop", Tier: "reviewed", Status: "stopped",
		Created: now.Add(-(59*time.Minute + 59*time.Second)),
		Stages: []board.Stage{{
			Name:  strings.Repeat("v", 60),
			State: board.StateFailed,
		}},
	}
	idCells := cardIDCells([]board.Item{it})
	for inner := 20; inner <= 60; inner++ {
		head := plainText(ticketCard(it, idCells, inner, now)[0].parts)
		if w := Cells(head); w != inner+4 {
			t.Errorf("inner %d: head row is %d cells, want %d", inner, w, inner+4)
		}
		if !strings.HasSuffix(head, " 59m59 │") {
			t.Errorf("inner %d: the total is not right aligned: %q", inner, head)
		}
		if !strings.Contains(head, "…") {
			t.Errorf("inner %d: the cut phrase has no ellipsis: %q", inner, head)
		}
	}
}

// TestCardCutsByCells: emoji and CJK titles give rows of exactly the card's
// width, so a wide rune never pushes the border out of its column.
func TestCardCutsByCells(t *testing.T) {
	tasks := ticketsTasks(wideTitleSnapshot())
	idCells := cardIDCells(tasks)
	for _, inner := range []int{56, 40, 20, 12} {
		for _, it := range tasks {
			for _, r := range ticketCard(it, idCells, inner, frameNow()) {
				if w := Cells(plainText(r.parts)); w != inner+4 {
					t.Errorf("%s inner %d: row is %d cells, want %d: %q", it.ID, inner, w, inner+4, plainText(r.parts))
				}
			}
		}
	}
}

// TestCardIDColumn: the id column holds the longest id, or "task", and two
// blanks, so every card of a box starts its phrase in the same column.
func TestCardIDColumn(t *testing.T) {
	now := wideNow()
	item := func(id string) board.Item {
		return board.Item{
			ID: id, Title: "x", Status: "working", Created: now,
			Stages: []board.Stage{waitingStage("write")},
		}
	}
	cases := []struct {
		ids  []string
		want int
	}{
		{[]string{"T-1"}, 6},
		{[]string{"T-571"}, 7},
		{[]string{"T-5712"}, 8},
	}
	for _, tc := range cases {
		var tasks []board.Item
		for _, id := range tc.ids {
			tasks = append(tasks, item(id))
		}
		if got := cardIDCells(tasks); got != tc.want {
			t.Errorf("ids %v: id column %d, want %d", tc.ids, got, tc.want)
		}
	}
	tasks := []board.Item{item("T-1"), item("T-571"), item("T-5712")}
	idCells := cardIDCells(tasks)
	if idCells != 8 {
		t.Fatalf("id column %d, want 8", idCells)
	}
	for _, it := range tasks {
		head := []rune(plainText(ticketCard(it, idCells, 56, now)[0].parts))
		phrase := cardPhrase(it, now)
		if got := string(head[4+idCells:]); !strings.HasPrefix(got, phrase) {
			t.Errorf("%s: the phrase does not start in column %d: %q", it.ID, 4+idCells, got)
		}
		if got := strings.TrimSpace(string(head[4 : 4+idCells])); got != it.ID {
			t.Errorf("%s: the id column reads %q", it.ID, got)
		}
	}
}

// TestCardRowsAreTicketRows: the head row is the task's own row, every row
// carries the task's id and no row drops as a detail row. A task with no stage
// has no track row.
func TestCardRowsAreTicketRows(t *testing.T) {
	cases := []struct {
		snap board.Snapshot
		now  time.Time
	}{
		{mainTicketsSnap(), wideNow()},
		{busyCardSnap(), busyNow()},
	}
	for _, tc := range cases {
		tasks := ticketsTasks(tc.snap)
		idCells := cardIDCells(tasks)
		for _, it := range tasks {
			rows := ticketCard(it, idCells, 56, tc.now)
			if !rows[0].title {
				t.Errorf("%s: the head row is not the task's title row", it.ID)
			}
			for i, r := range rows {
				if r.id != it.ID {
					t.Errorf("%s row %d: id %q", it.ID, i, r.id)
				}
				if r.drop != dropNone {
					t.Errorf("%s row %d: drops as %v", it.ID, i, r.drop)
				}
			}
		}
	}
	bare := board.Item{ID: "T-9", Title: "no stages", Status: "working", Created: wideNow()}
	rows := ticketCard(bare, cardIDCells([]board.Item{bare}), 56, wideNow())
	if len(rows) != 2 {
		t.Fatalf("a task with no stage draws %d rows, want head and title", len(rows))
	}
	if !rows[0].title || rows[1].title {
		t.Error("only the head row is the task's title row")
	}
}

// TestCardColors: the head row's glyph, id and phrase take the row colour and
// the total is dim; a done stage keeps its word plain with a green ✓. With the
// styles stripped, every row is the plain row.
func TestCardColors(t *testing.T) {
	now := wideNow()
	tasks := ticketsTasks(mainTicketsSnap())
	idCells := cardIDCells(tasks)
	rows := ticketCard(tasks[0], idCells, 56, now)
	head := rows[0].parts
	want := []part{
		{"│ ", dim},
		{"■ ", ticketRed},
		{padCells("T-571", idCells), ticketRed},
		{"review stopped", ticketRed},
		{strings.Repeat(" ", 56-2-idCells-Cells("review stopped")-Cells("30m13")), ""},
		{"30m13", dim},
		{" │", dim},
	}
	if !slices.Equal(head, want) {
		t.Errorf("head row parts:\n got: %q\nwant: %q", head, want)
	}
	wantTrack := []part{
		{"│ ", dim}, {"  ", ""},
		{"brief", ""}, {" ✓", green},
		{" › ", dim},
		{"write", ""}, {" ✓", green},
		{" › ", dim},
		{"test", ""}, {" ✓", green},
		{" › ", dim},
		{"review ■", ticketRed},
		{" › ", dim},
		{"land ·", dim},
	}
	track := rows[2].parts
	if len(track) < len(wantTrack)+1 {
		t.Fatalf("track row has %d parts", len(track))
	}
	if !slices.Equal(track[:len(wantTrack)], wantTrack) {
		t.Errorf("track row parts:\n got: %q\nwant: %q", track[:len(wantTrack)], wantTrack)
	}
	if last := track[len(track)-1]; last != (part{" │", dim}) {
		t.Errorf("track row does not end on its border: %q", last)
	}

	busy := busyCardSnap()
	busyTasks := ticketsTasks(busy)
	busyID := cardIDCells(busyTasks)
	for _, it := range busyTasks {
		glyph, sgr := rowGlyph(it)
		row := ticketCard(it, busyID, 56, busyNow())[0].parts
		if row[1] != (part{glyph + " ", sgr}) {
			t.Errorf("%s: glyph is %q, want %q", it.ID, row[1], part{glyph + " ", sgr})
		}
		if row[2] != (part{padCells(sanitize(it.ID), busyID), sgr}) {
			t.Errorf("%s: id is %q, want the row colour %q", it.ID, row[2], sgr)
		}
		if phrase := cardPhrase(it, busyNow()); phrase != "" && row[3] != (part{phrase, sgr}) {
			t.Errorf("%s: phrase is %q, want the row colour %q", it.ID, row[3], sgr)
		}
		if total := totalCell(it, busyNow()); total != "" && row[len(row)-2] != (part{total, dim}) {
			t.Errorf("%s: total is %q, want dim %q", it.ID, row[len(row)-2], dim)
		}
	}

	sgrRe := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	for _, tc := range []struct {
		snap board.Snapshot
		now  time.Time
	}{
		{mainTicketsSnap(), wideNow()},
		{busyCardSnap(), busyNow()},
	} {
		tasks := ticketsTasks(tc.snap)
		idCells := cardIDCells(tasks)
		for _, it := range tasks {
			for _, r := range ticketCard(it, idCells, 56, tc.now) {
				colored := fit(r.parts, 60, true)
				plain := fit(r.parts, 60, false)
				if got := sgrRe.ReplaceAllString(colored, ""); got != plain {
					t.Errorf("%s: coloured text differs from the plain row\n got: %q\nwant: %q", it.ID, got, plain)
				}
				if strings.ContainsRune(plain, '\x1b') {
					t.Errorf("%s: the plain row carries an escape", it.ID)
				}
			}
		}
	}
}

// TestTicketCardHeld: a held task's card track draws the held waiting row,
// "held ◆", and not the ready row.
func TestTicketCardHeld(t *testing.T) {
	now := wideNow()
	it := board.Item{
		ID: "T-567", Title: "a held task", Tier: "one-shot", Status: "ready",
		ReadyLine: "ready: held b93adaf, continue lands it as a squash commit",
		Line:      board.Line{Kind: "report", Text: "later note"},
		Stages: []board.Stage{
			doneStage("write", now.Add(-20*time.Minute), 5*time.Minute),
			doneStage("test", now.Add(-15*time.Minute), 5*time.Minute),
			{Name: "land", State: board.StateWaiting, Note: board.NoteHeld},
		},
	}
	rows := ticketCard(it, cardIDCells([]board.Item{it}), 56, now)
	if len(rows) < 3 {
		t.Fatalf("held card has %d rows, want head, title and track", len(rows))
	}
	track := rows[2].parts
	if !hasPart(track, "held ◆", ticketYellow) {
		t.Errorf("held card track = %q, want held ◆ in %q", plainText(track), ticketYellow)
	}
	if strings.Contains(plainText(track), "ready ◆") {
		t.Errorf("held card track still says ready ◆: %q", plainText(track))
	}
}
