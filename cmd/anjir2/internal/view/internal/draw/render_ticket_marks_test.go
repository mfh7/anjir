package draw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The marks of the tickets box and the card come from the D-628 mockup's Busy
// and BusyNarrow frames, through one command (run 2026-11-23):
//
//	cd ~/work/anjir2-bootstrap/mockup-D628/project && python3 -I -c "
//	import subprocess
//	R=lambda f:[l[4:-1] for l in subprocess.run(['python3','-I','../rows.py',f+'.dc.html'],capture_output=True,text=True).stdout.splitlines()]
//	B,BN=R('Busy'),R('BusyNarrow')
//	box=lambda c,w:'│ '+c.ljust(w-4)+' │'
//	L1=[B[33]];L2=[box(B[35][2:-2].replace(' · tests run on the merge','').rstrip(),110)];L3=BN[41:46]
//	for k,L in (('wideNowOddGolden',L1),('wideLandLockGolden',L2),('cardOddGolden',L3)):
//	 print(k);[print('    '+repr(x)) for x in L]
//	"
//
// Its output is the seven rows below, each exactly 110 or 60 cells: the wide
// "now" row with its mark (Busy L34), the wide "land" row with the lock
// (Busy L36 less " · tests run on the merge", a BL7e item), and the five rows of
// T-570's card (BusyNarrow L42-L46). The card's first four rows are BL3's own;
// only the fifth is new here.
var (
	wideNowOddGolden   = `│          now   code-writer · pi kenari/deepseek-v4-1-flash · w8:p1AC · ◎ O2 cycling, interrupted once      │`
	wideLandLockGolden = `│          land  apply: onto main at 9075d2b · apply lock held                                               │`
	cardOddGolden      = []string{
		`│ ▸ T-570  write 13m52                               17m15 │`,
		`│   DEGEN1b2 "odd run-pane action"                         │`,
		`│   brief ✓ › write ▸ › test · › review · › land ·         │`,
		`│   now  code-writer · kenari/deepseek-v4-1-flash          │`,
		`│        ◎ O2 cycling, interrupted once                    │`,
	}
)

// marksBusySnap is the Busy frame's board with the two marks the frames draw:
// T-570's run odd mark (the ledger's row 6554, with its guard note 6555) and the
// apply lock T-562 holds (flow/apply.go:76 claims it with the task's id).
func marksBusySnap() board.Snapshot {
	s := needsBusySnap()
	s.ApplyLock = "T-562"
	for gi := range s.Groups {
		for i := range s.Groups[gi].Items {
			if it := &s.Groups[gi].Items[i]; it.ID == "T-570" {
				it.Odd = board.OddMark{
					Pane: "w8:p1AC", Kind: "O2", What: "cycling screen", Interrupted: true,
				}
			}
		}
	}
	return s
}

// marksNowItem is a working task that has a "now" row and no other detail row.
func marksNowItem() board.Item {
	return board.Item{
		ID: "T-7", Title: "a task", Tier: "reviewed", Status: "working",
		Created: time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC),
		Stages:  []board.Stage{waitingStage("write"), waitingStage("land")},
	}
}

// marksRowIndex is the index of the one row of lines whose text holds the task
// id, so a test reads the rows under that task's own row.
func marksRowIndex(t *testing.T, lines []string, id string) int {
	t.Helper()
	found := -1
	for i, line := range lines {
		if strings.Contains(line, id+"  ") {
			if found >= 0 {
				t.Fatalf("%s is on rows %d and %d: %q", id, found, i, line)
			}
			found = i
		}
	}
	if found < 0 {
		t.Fatalf("no row holds %s in:\n%s", id, strings.Join(lines, "\n"))
	}
	return found
}

// TestWideNowRowOddMark: the wide "now" row of a task the watchdog marked ends
// with the mark, in the Busy frame's own words; a task without a kind, and one
// with no "now" row, draw no mark.
func TestWideNowRowOddMark(t *testing.T) {
	s := marksBusySnap()
	lines := plainBox(ticketsBox(s, ticketsTasks(s), 110, busyNow(), false))
	at := marksRowIndex(t, lines, "T-570")
	if at+1 >= len(lines) {
		t.Fatalf("T-570 has no row under it in:\n%s", strings.Join(lines, "\n"))
	}
	if got := lines[at+1]; got != wideNowOddGolden {
		t.Errorf("T-570's now row = %q, want %q", got, wideNowOddGolden)
	}

	base := marksNowItem()
	member := board.Member{Seat: "code-writer", Agent: "pi", Model: "qwen", Pane: "w8:p1", Task: "T-7"}
	withMark := base
	withMark.Odd = board.OddMark{Pane: "w8:p1", Kind: "O2", What: "cycling screen", Interrupted: true}
	noNote := base
	noNote.Odd = board.OddMark{Kind: "O2", What: "cycling screen"}
	noWhat := base
	noWhat.Odd = board.OddMark{Kind: "O2"}
	oneWord := base
	oneWord.Odd = board.OddMark{Kind: "O2", What: "frozen"}
	noKind := base
	noKind.Odd = board.OddMark{What: "cycling screen"}
	runForm := base
	runForm.Run = "code-writer pi / kenari/deepseek-v4-1-flash"
	runForm.Odd = board.OddMark{Kind: "O3", What: "frozen behind a timer"}
	applying := base
	applying.Apply = "apply: onto main at 9075d2b"
	applying.Stages = []board.Stage{waitingStage("write"), {Name: "land", State: board.StateActive}}
	applying.Odd = withMark.Odd

	cases := []struct {
		name string
		snap board.Snapshot
		it   board.Item
		want []string
	}{
		{"a mark with the interrupt note", workingSnap(withMark, member), withMark,
			[]string{"now   code-writer · pi qwen · w8:p1 · ◎ O2 cycling, interrupted once"}},
		{"a mark without the note", workingSnap(noNote, member), noNote,
			[]string{"now   code-writer · pi qwen · w8:p1 · ◎ O2 cycling"}},
		{"no text to take a word from", workingSnap(noWhat, member), noWhat,
			[]string{"now   code-writer · pi qwen · w8:p1 · ◎ O2"}},
		{"a text of one word", workingSnap(oneWord, member), oneWord,
			[]string{"now   code-writer · pi qwen · w8:p1 · ◎ O2 frozen"}},
		{"no kind", workingSnap(noKind, member), noKind,
			[]string{"now   code-writer · pi qwen · w8:p1"}},
		{"the run form", workingSnap(runForm), runForm,
			[]string{"now   code-writer · pi kenari/deepseek-v4-1-flash · ◎ O3 frozen"}},
		{"an applying task has no now row", workingSnap(applying, member), applying,
			[]string{"land  apply: onto main at 9075d2b"}},
	}
	for _, c := range cases {
		if got := detailLines(t, c.snap, c.it); !slices.Equal(got, c.want) {
			t.Errorf("%s: detail rows = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestWideLandRowApplyLock: the wide "land" row of an applying task says the
// lock is held when the board names the task as its owner, in the Busy frame's
// own words; another owner, a free lock and a refused apply draw no lock.
func TestWideLandRowApplyLock(t *testing.T) {
	s := marksBusySnap()
	lines := plainBox(ticketsBox(s, ticketsTasks(s), 110, busyNow(), false))
	at := marksRowIndex(t, lines, "T-562")
	if at+1 >= len(lines) {
		t.Fatalf("T-562 has no row under it in:\n%s", strings.Join(lines, "\n"))
	}
	if got := lines[at+1]; got != wideLandLockGolden {
		t.Errorf("T-562's land row = %q, want %q", got, wideLandLockGolden)
	}

	applying := board.Item{
		ID: "T-7", Status: "working", Apply: "apply: onto main at 9075d2b",
		Stages: []board.Stage{waitingStage("write"), {Name: "land", State: board.StateActive}},
	}
	refused := board.Item{
		ID: "T-7", Status: "stopped", Apply: "apply: onto main at 9075d2b",
		Line:   board.Line{Kind: "escalate", Text: "apply refused: git apply found conflicts in internal/flow/continue.go; nothing was written"},
		Stages: []board.Stage{waitingStage("write"), {Name: "land", State: board.StateFailed}},
	}
	held := workingSnap(applying)
	held.ApplyLock = "T-7"
	other := workingSnap(applying)
	other.ApplyLock = "T-8"
	refusedHeld := workingSnap(refused)
	refusedHeld.ApplyLock = "T-7"

	cases := []struct {
		name string
		snap board.Snapshot
		it   board.Item
		want []string
	}{
		{"the task holds the lock", held, applying,
			[]string{"land  apply: onto main at 9075d2b · apply lock held"}},
		{"another task holds the lock", other, applying,
			[]string{"land  apply: onto main at 9075d2b"}},
		{"the lock is free", workingSnap(applying), applying,
			[]string{"land  apply: onto main at 9075d2b"}},
		{"a refused apply holds no lock", refusedHeld, refused,
			[]string{"land  apply: onto main at 9075d2b → refused: conflicts in internal/flow/continue.go"}},
	}
	for _, c := range cases {
		if got := detailLines(t, c.snap, c.it); !slices.Equal(got, c.want) {
			t.Errorf("%s: detail rows = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestCardOddRow: T-570's card is the BusyNarrow frame's own rows, the mark row
// under the "now" row included; the card's "land" row shows no lock, and a task
// with no "now" row gets no mark row.
func TestCardOddRow(t *testing.T) {
	s := marksBusySnap()
	tasks := ticketsTasks(s)
	lines := plainBox(cardsBox(s, tasks, 60, busyNow()))
	at := marksRowIndex(t, lines, "T-570")
	if at+len(cardOddGolden) > len(lines) {
		t.Fatalf("T-570's card runs past the box:\n%s", strings.Join(lines, "\n"))
	}
	if got := lines[at : at+len(cardOddGolden)]; !slices.Equal(got, cardOddGolden) {
		t.Errorf("T-570's card rows differ\n got:\n%s\nwant:\n%s",
			strings.Join(got, "\n"), strings.Join(cardOddGolden, "\n"))
	}

	// The card's land row: the lock is the wide box's, not the card's.
	if got := cardDetailLines(t, s, itemNamed(t, s, "T-562"), 56); !slices.Equal(got, []string{"land onto main at 9075d2b"}) {
		t.Errorf("T-562's card rows = %q, want its land row without a lock", got)
	}

	// No "now" row, no mark row: an applying task the watchdog marked.
	applying := marksNowItem()
	applying.Apply = "apply: onto main at 9075d2b"
	applying.Stages = []board.Stage{waitingStage("write"), {Name: "land", State: board.StateActive}}
	applying.Odd = board.OddMark{Pane: "w8:p1", Kind: "O2", What: "cycling screen", Interrupted: true}
	if got := cardDetailLines(t, workingSnap(applying), applying, 56); !slices.Equal(got, []string{"land onto main at 9075d2b"}) {
		t.Errorf("an applying task's card rows = %q, want its land row alone", got)
	}
}

// TestMarksAreDetailRows: the wide mark rides on the "now" row and adds no row;
// the card's mark row is a detail row of its task, with the 7 blanks of the
// indent and the label column before it, so the fit gives it up with the task's
// other detail rows.
func TestMarksAreDetailRows(t *testing.T) {
	s := marksBusySnap()
	it := itemNamed(t, s, "T-570")

	now := detailRows(s, it, 9, 106)
	if len(now) != 1 {
		t.Fatalf("T-570 has %d detail rows, want its now row alone", len(now))
	}
	if now[0].drop != dropJoinRow || now[0].id != "T-570" {
		t.Errorf("the now row drops as %v with the id %q, want dropJoinRow and T-570",
			now[0].drop, now[0].id)
	}
	if !hasPart(now[0].parts, " · ", dim) {
		t.Errorf("the now row's separator is not dim: %q", now[0].parts)
	}
	if !hasPart(now[0].parts, "◎ O2 cycling, interrupted once", yellow) {
		t.Errorf("the now row's mark is not yellow: %q", now[0].parts)
	}

	card := cardDetailRows(s, it, 56)
	if len(card) != 2 {
		t.Fatalf("T-570's card has %d detail rows, want its now row and the mark row", len(card))
	}
	mark := card[1]
	if mark.drop != dropJoinRow || mark.id != "T-570" {
		t.Errorf("the mark row drops as %v with the id %q, want dropJoinRow and T-570",
			mark.drop, mark.id)
	}
	if got := plainText(mark.parts); !strings.HasPrefix(got, "│        ◎ O2 cycling, interrupted once") {
		t.Errorf("the mark row is %q, want 7 blanks before the mark", got)
	}

	box := cardsBox(s, ticketsTasks(s), 60, busyNow())
	var want []string
	for _, r := range box {
		if r.drop == dropJoinRow {
			want = append(want, r.id)
		}
	}
	slices.SortFunc(want, board.IDCmp)
	if !slices.Equal(want, []string{"T-562", "T-567", "T-569", "T-570", "T-570"}) {
		t.Fatalf("the box's detail rows are %q, want one per task that has one and two for T-570", want)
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

// TestMarksColor: the separator is dim, both marks are yellow, and colour never
// changes a row's text, in the box and in the card alike.
func TestMarksColor(t *testing.T) {
	s := marksBusySnap()
	tasks := ticketsTasks(s)

	box := ticketsBox(s, tasks, 110, busyNow(), false)
	for i, r := range box {
		plain := plainText(r.parts)
		if got := sgrRE.ReplaceAllString(fit(r.parts, 110, true), ""); got != plain {
			t.Errorf("box row %d: colours change the text\n got: %q\nwant: %q", i, got, plain)
		}
	}

	now := detailRows(s, itemNamed(t, s, "T-570"), 9, 106)
	if len(now) != 1 {
		t.Fatalf("T-570 has %d detail rows, want its now row alone", len(now))
	}
	if !hasPart(now[0].parts, " · ", dim) {
		t.Errorf("the now row's separator is not dim: %q", now[0].parts)
	}
	if got := rowPart(t, now[0].parts, "◎ O2 cycling, interrupted once"); got.sgr != yellow {
		t.Errorf("the now row's mark is %q, want %q", got.sgr, yellow)
	}

	land := detailRows(s, itemNamed(t, s, "T-562"), 9, 106)
	if len(land) != 1 {
		t.Fatalf("T-562 has %d detail rows, want its land row alone", len(land))
	}
	if !hasPart(land[0].parts, " · apply lock held", dim) {
		t.Errorf("the lock is not dim: %q", land[0].parts)
	}

	card := cardsBox(s, tasks, 60, busyNow())
	for i, r := range card {
		plain := plainText(r.parts)
		if got := sgrRE.ReplaceAllString(fit(r.parts, 60, true), ""); got != plain {
			t.Errorf("card row %d: colours change the text\n got: %q\nwant: %q", i, got, plain)
		}
	}
	mark := cardDetailRows(s, itemNamed(t, s, "T-570"), 56)[1]
	if got := rowPart(t, mark.parts, "◎ O2 cycling, interrupted once"); got.sgr != yellow {
		t.Errorf("the card's mark is %q, want %q", got.sgr, yellow)
	}
}
