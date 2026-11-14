package view

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/term"

	"github.com/mfh7/anjir/v2/internal/board"
)

// TestRenderViewGoldenFrames: the frames of frameSnapshot at three sizes, with
// the selection on a first, a middle and a last task, plain. The selected row
// has ">" in its first column; the other task rows have two spaces there.
func TestRenderViewGoldenFrames(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height int
		sel           string
		want          []string
	}{
		{"100x40 first", 100, 40, "T-4", []string{
			"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
			"TEAM",
			"? manager        claude / model not observed  unknown",
			"✗ architect      claude / model not observed  gone",
			"● code-writer    pi / qwen                    working  T-6",
			"● code-writer    opencode / nemotron          working  T-7",
			"○ code-reviewer  claude / sonnet              idle",
			"NEEDS YOU (1)",
			"> T-4  fix the login  reviewed  5m09s",
			"    write ✓  test ✓  review ✓ (ok)  verify ✗  land ·",
			"    escalate verify: blocking, the retry never clears the session",
			"FLOW (2)",
			"  T-6  add the board  one-shot  1m09s",
			"    write ✓  test ▸  land ·",
			"  T-7  tidy the ledger notes and the board docs for the next release  reviewed  0m29s",
			"    write ▸  test ·  review ·  land ·",
			"DONE (3)",
			"  ✓ T-1  rename the board  20m00s  landed",
			"  ✓ T-2  bump the ledger  22m10s  landed",
			"  ✓ T-3  old change  3m00s  landed",
			"CLOSED (1)",
			"  - T-5  retired idea  30m00s  no longer needed",
			"",
			"ACTIVITY",
			"13:20:00 T-1 merge landed on main",
			"13:52:10 T-2 merge landed on main",
			"14:00:00 T-4 tier reviewed: touches several modules",
			"14:03:00 T-4 escalate verify: blocking, the retry never clears the session",
			"14:04:05 T-6 dispatch code-writer pi / qwen",
			"14:04:30 T-6 test go test: running",
			"14:04:40 T-7 dispatch code-writer opencode / nemotron",
			"watchdog: running (heartbeat 12s ago)",
		}},
		{"100x40 middle", 100, 40, "T-1", []string{
			"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
			"TEAM",
			"? manager        claude / model not observed  unknown",
			"✗ architect      claude / model not observed  gone",
			"● code-writer    pi / qwen                    working  T-6",
			"● code-writer    opencode / nemotron          working  T-7",
			"○ code-reviewer  claude / sonnet              idle",
			"NEEDS YOU (1)",
			"  T-4  fix the login  reviewed  5m09s",
			"    write ✓  test ✓  review ✓ (ok)  verify ✗  land ·",
			"    escalate verify: blocking, the retry never clears the session",
			"FLOW (2)",
			"  T-6  add the board  one-shot  1m09s",
			"    write ✓  test ▸  land ·",
			"  T-7  tidy the ledger notes and the board docs for the next release  reviewed  0m29s",
			"    write ▸  test ·  review ·  land ·",
			"DONE (3)",
			"> ✓ T-1  rename the board  20m00s  landed",
			"  ✓ T-2  bump the ledger  22m10s  landed",
			"  ✓ T-3  old change  3m00s  landed",
			"CLOSED (1)",
			"  - T-5  retired idea  30m00s  no longer needed",
			"",
			"ACTIVITY",
			"13:20:00 T-1 merge landed on main",
			"13:52:10 T-2 merge landed on main",
			"14:00:00 T-4 tier reviewed: touches several modules",
			"14:03:00 T-4 escalate verify: blocking, the retry never clears the session",
			"14:04:05 T-6 dispatch code-writer pi / qwen",
			"14:04:30 T-6 test go test: running",
			"14:04:40 T-7 dispatch code-writer opencode / nemotron",
			"watchdog: running (heartbeat 12s ago)",
		}},
		{"100x40 last", 100, 40, "T-5", []string{
			"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
			"TEAM",
			"? manager        claude / model not observed  unknown",
			"✗ architect      claude / model not observed  gone",
			"● code-writer    pi / qwen                    working  T-6",
			"● code-writer    opencode / nemotron          working  T-7",
			"○ code-reviewer  claude / sonnet              idle",
			"NEEDS YOU (1)",
			"  T-4  fix the login  reviewed  5m09s",
			"    write ✓  test ✓  review ✓ (ok)  verify ✗  land ·",
			"    escalate verify: blocking, the retry never clears the session",
			"FLOW (2)",
			"  T-6  add the board  one-shot  1m09s",
			"    write ✓  test ▸  land ·",
			"  T-7  tidy the ledger notes and the board docs for the next release  reviewed  0m29s",
			"    write ▸  test ·  review ·  land ·",
			"DONE (3)",
			"  ✓ T-1  rename the board  20m00s  landed",
			"  ✓ T-2  bump the ledger  22m10s  landed",
			"  ✓ T-3  old change  3m00s  landed",
			"CLOSED (1)",
			"> - T-5  retired idea  30m00s  no longer needed",
			"",
			"ACTIVITY",
			"13:20:00 T-1 merge landed on main",
			"13:52:10 T-2 merge landed on main",
			"14:00:00 T-4 tier reviewed: touches several modules",
			"14:03:00 T-4 escalate verify: blocking, the retry never clears the session",
			"14:04:05 T-6 dispatch code-writer pi / qwen",
			"14:04:30 T-6 test go test: running",
			"14:04:40 T-7 dispatch code-writer opencode / nemotron",
			"watchdog: running (heartbeat 12s ago)",
		}},
		{"80x24 first", 80, 24, "T-4", []string{
			"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
			"TEAM",
			"? manager        claude / model not observed  unknown",
			"✗ architect      claude / model not observed  gone",
			"● code-writer    pi / qwen                    working  T-6",
			"● code-writer    opencode / nemotron          working  T-7",
			"○ code-reviewer  claude / sonnet              idle",
			"NEEDS YOU (1)",
			"> T-4  fix the login  reviewed  5m09s",
			"    write ✓  test ✓  review ✓ (ok)  verify ✗  land ·",
			"    escalate verify: blocking, the retry never clears the session",
			"FLOW (2)",
			"  T-6  add the board  one-shot  1m09s",
			"    write ✓  test ▸  land ·",
			"  T-7  tidy the ledger notes and the board docs for the next …  reviewed  0m29s",
			"    write ▸  test ·  review ·  land ·",
			"DONE (3)",
			"  ✓ T-1  rename the board  20m00s  landed",
			"  ✓ T-2  bump the ledger  22m10s  landed",
			"  ✓ T-3  old change  3m00s  landed",
			"CLOSED (1)",
			"  - T-5  retired idea  30m00s  no longer needed",
			"watchdog: running (heartbeat 12s ago)",
		}},
		{"80x24 middle", 80, 24, "T-1", []string{
			"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
			"TEAM",
			"? manager        claude / model not observed  unknown",
			"✗ architect      claude / model not observed  gone",
			"● code-writer    pi / qwen                    working  T-6",
			"● code-writer    opencode / nemotron          working  T-7",
			"○ code-reviewer  claude / sonnet              idle",
			"NEEDS YOU (1)",
			"  T-4  fix the login  reviewed  5m09s",
			"    write ✓  test ✓  review ✓ (ok)  verify ✗  land ·",
			"    escalate verify: blocking, the retry never clears the session",
			"FLOW (2)",
			"  T-6  add the board  one-shot  1m09s",
			"    write ✓  test ▸  land ·",
			"  T-7  tidy the ledger notes and the board docs for the next …  reviewed  0m29s",
			"    write ▸  test ·  review ·  land ·",
			"DONE (3)",
			"> ✓ T-1  rename the board  20m00s  landed",
			"  ✓ T-2  bump the ledger  22m10s  landed",
			"  ✓ T-3  old change  3m00s  landed",
			"CLOSED (1)",
			"  - T-5  retired idea  30m00s  no longer needed",
			"watchdog: running (heartbeat 12s ago)",
		}},
		{"80x24 last", 80, 24, "T-5", []string{
			"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
			"TEAM",
			"? manager        claude / model not observed  unknown",
			"✗ architect      claude / model not observed  gone",
			"● code-writer    pi / qwen                    working  T-6",
			"● code-writer    opencode / nemotron          working  T-7",
			"○ code-reviewer  claude / sonnet              idle",
			"NEEDS YOU (1)",
			"  T-4  fix the login  reviewed  5m09s",
			"    write ✓  test ✓  review ✓ (ok)  verify ✗  land ·",
			"    escalate verify: blocking, the retry never clears the session",
			"FLOW (2)",
			"  T-6  add the board  one-shot  1m09s",
			"    write ✓  test ▸  land ·",
			"  T-7  tidy the ledger notes and the board docs for the next …  reviewed  0m29s",
			"    write ▸  test ·  review ·  land ·",
			"DONE (3)",
			"  ✓ T-1  rename the board  20m00s  landed",
			"  ✓ T-2  bump the ledger  22m10s  landed",
			"  ✓ T-3  old change  3m00s  landed",
			"CLOSED (1)",
			"> - T-5  retired idea  30m00s  no longer needed",
			"watchdog: running (heartbeat 12s ago)",
		}},
		{"60x14 first", 60, 14, "T-4", []string{
			"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
			"team  ? unknown  ✗ gone  ● working  ● working  ○ idle",
			"NEEDS YOU (1)",
			"> T-4  fix the login  reviewed  5m09s",
			"    write ✓  test ✓  review ✓ (ok)  verify ✗  land ·",
			"    escalate verify: blocking, the retry never clears the s",
			"FLOW (2)",
			"  T-6  add the board  one-shot  1m09s",
			"    write ✓  test ▸  land ·",
			"  T-7  tidy the ledger notes and the boar…  reviewed  0m29s",
			"    write ▸  test ·  review ·  land ·",
			"done: 3  T-3  landed",
			"watchdog: running (heartbeat 12s ago)",
		}},
		{"60x14 middle", 60, 14, "T-6", []string{
			"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
			"team  ? unknown  ✗ gone  ● working  ● working  ○ idle",
			"NEEDS YOU (1)",
			"  T-4  fix the login  reviewed  5m09s",
			"    write ✓  test ✓  review ✓ (ok)  verify ✗  land ·",
			"    escalate verify: blocking, the retry never clears the s",
			"FLOW (2)",
			"> T-6  add the board  one-shot  1m09s",
			"    write ✓  test ▸  land ·",
			"  T-7  tidy the ledger notes and the boar…  reviewed  0m29s",
			"    write ▸  test ·  review ·  land ·",
			"done: 3  T-3  landed",
			"watchdog: running (heartbeat 12s ago)",
		}},
		{"60x14 last", 60, 14, "T-7", []string{
			"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
			"team  ? unknown  ✗ gone  ● working  ● working  ○ idle",
			"NEEDS YOU (1)",
			"  T-4  fix the login  reviewed  5m09s",
			"    write ✓  test ✓  review ✓ (ok)  verify ✗  land ·",
			"    escalate verify: blocking, the retry never clears the s",
			"FLOW (2)",
			"  T-6  add the board  one-shot  1m09s",
			"    write ✓  test ▸  land ·",
			"> T-7  tidy the ledger notes and the boar…  reviewed  0m29s",
			"    write ▸  test ·  review ·  land ·",
			"done: 3  T-3  landed",
			"watchdog: running (heartbeat 12s ago)",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := RenderView(frameSnapshot(), View{Selected: tc.sel}, tc.width, tc.height, frameNow(), false)
			if want := strings.Join(tc.want, "\n"); got != want {
				t.Errorf("frame mismatch\n got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// TestRenderViewGoldenScrolledList: a compact list of ten FLOW tasks in 60 by 14,
// with the last task selected through Apply. The body starts at row 2 (Top 2):
// the team line and the NEEDS YOU heading scroll out of the body, and the
// header and the status line stay.
func TestRenderViewGoldenScrolledList(t *testing.T) {
	s := frameSnapshot()
	for i := 20; i < 28; i++ {
		s.Groups[1].Items = append(s.Groups[1].Items, board.Item{
			ID: fmt.Sprintf("T-%d", i), Title: "queued task", Tier: "one-shot", Status: "working",
			Stages: []board.Stage{{Name: "write", State: board.StateActive}},
			Line:   board.Line{Kind: "dispatch", Text: "x"},
		})
	}
	v, _ := View{}.place(s, 14).Apply(term.KeyEnd, s, bodyRoom(s, 14))
	if v.Selected != "T-27" || v.Top != 2 {
		t.Fatalf("End: selected %q, Top %d; want T-27 and 2", v.Selected, v.Top)
	}
	got := RenderView(s, v, 60, 14, frameNow(), false)
	want := strings.Join([]string{
		"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
		"  T-4  fix the login  reviewed  5m09s",
		"FLOW (10)",
		"  T-6  add the board  one-shot  1m09s",
		"  T-7  tidy the ledger notes and the boar…  reviewed  0m29s",
		"  T-20  queued task  one-shot",
		"  T-21  queued task  one-shot",
		"  T-22  queued task  one-shot",
		"  T-23  queued task  one-shot",
		"  T-24  queued task  one-shot",
		"  T-25  queued task  one-shot",
		"  T-26  queued task  one-shot",
		"> T-27  queued task  one-shot",
		"watchdog: running (heartbeat 12s ago)",
	}, "\n")
	if got != want {
		t.Errorf("scrolled frame mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
}

// trimLines is the frame with the trailing blanks of each line removed.
func trimLines(frame string) string {
	lines := strings.Split(frame, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
}

// sgrRE matches the styles of a frame.
var sgrRE = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// TestRenderViewColorKeepsPlainText: with colors, every frame of the golden set
// is the plain frame once its styles are removed, the selected row is in reverse
// video from its first column to the width, and no other task row is.
func TestRenderViewColorKeepsPlainText(t *testing.T) {
	s := frameSnapshot()
	for _, size := range [][2]int{{100, 40}, {80, 24}, {60, 14}} {
		// The compact layout has no row for CLOSED, and its DONE summary is not
		// a task row: those tasks are not selectable there.
		sels := []string{"T-4", "T-1", "T-5", "T-6", "T-7"}
		if size[1] <= compactHeight {
			sels = []string{"T-4", "T-6", "T-7"}
		}
		for _, sel := range sels {
			v := View{Selected: sel}
			plain := RenderView(s, v, size[0], size[1], frameNow(), false)
			colored := RenderView(s, v, size[0], size[1], frameNow(), true)
			// The selected row is padded with blanks to the width, so trailing
			// blanks are not compared.
			if got := trimLines(sgrRE.ReplaceAllString(colored, "")); got != trimLines(plain) {
				t.Errorf("%dx%d %s: colored frame without its styles differs from the plain frame", size[0], size[1], sel)
			}
			marked := 0
			for _, line := range strings.Split(colored, "\n") {
				if !strings.Contains(line, "\x1b[7m") {
					continue
				}
				marked++
				if !strings.HasPrefix(line, "\x1b[7m> ") {
					t.Errorf("%dx%d %s: reverse row does not start with the marker: %q", size[0], size[1], sel, line)
				}
				if n := utf8.RuneCountInString(sgrRE.ReplaceAllString(line, "")); n != size[0]-1 {
					t.Errorf("%dx%d %s: reverse row is %d runes, want %d", size[0], size[1], sel, n, size[0]-1)
				}
			}
			if marked != 1 {
				t.Errorf("%dx%d %s: %d reverse rows, want 1", size[0], size[1], sel, marked)
			}
		}
	}
}

// TestRenderViewStaleSelectionNotMarked: a selection the frame does not show (a
// CLOSED task in the compact layout, or an id that is not in the snapshot) marks
// no row.
func TestRenderViewStaleSelectionNotMarked(t *testing.T) {
	s := frameSnapshot()
	for _, tc := range []struct {
		sel           string
		width, height int
	}{{"T-5", 60, 14}, {"T-99", 100, 40}} {
		got := RenderView(s, View{Selected: tc.sel}, tc.width, tc.height, frameNow(), false)
		if strings.Contains(got, "> ") {
			t.Errorf("%s at %dx%d: a row is marked:\n%s", tc.sel, tc.width, tc.height, got)
		}
	}
}

// TestFinishedResultIsLanded: a merge line that starts with "landed " shows only
// "landed" in a DONE or CLOSED row and in the compact DONE summary; other lines
// keep their text.
func TestFinishedResultIsLanded(t *testing.T) {
	done := board.Item{
		ID: "T-143", Title: "board slice", Tier: "one-shot", Status: "done",
		Created: at(12, 59, 0), Finished: at(13, 0, 0),
		Line: board.Line{Kind: "merge", Text: `landed t/143-board-slice into main as "board slice"`},
	}
	closed := board.Item{
		ID: "T-9", Title: "retired idea", Status: "closed",
		Created: at(12, 0, 0), Finished: at(12, 30, 0),
		Line: board.Line{Kind: "report", Text: "landed on main, not a merge"},
	}
	now := frameNow()
	if got := fit(finishedRow(done, "✓", green, 100, now).parts, 100, false); got != "✓ T-143  board slice  1m00s  landed" {
		t.Errorf("merge row: %q", got)
	}
	if got := fit(finishedRow(closed, "-", cyan, 100, now).parts, 100, false); got != "- T-9  retired idea  30m00s  landed on main, not a merge" {
		t.Errorf("non-merge row: %q", got)
	}
	if got := fit(doneSummary([]board.Item{done}, 60).parts, 60, false); got != "done: 1  T-143  landed" {
		t.Errorf("done summary: %q", got)
	}
}

// teamText is the plain text of the team line at width.
func teamText(width int) string {
	team := frameSnapshot().Team
	var b strings.Builder
	for _, p := range teamLine(team, width) {
		b.WriteString(p.text)
	}
	return b.String()
}

// TestTeamLineForms: the compact team line of the frame fixture, whose members
// have models and no actors, so each shows its model as its name. It drops the
// seat words first (the full line needs 130 runes, the short one 108), then the
// names are cut to six runes, then they are dropped, then whole members go.
func TestTeamLineForms(t *testing.T) {
	for _, tc := range []struct {
		width int
		want  string
	}{
		{100, "team  ? unknown  ✗ gone  ● qwen working  ● nemotron working  ○ sonnet idle"},
		{85, "team  ? unknown  ✗ gone  ● qwen working  ● nemotron working  ○ sonnet idle"},
		{84, "team  ? unknown  ✗ gone  ● qwen working  ● nemotron working  ○ sonnet idle"},
		{72, "team  ? unknown  ✗ gone  ● qwen working  ● nemot… working  ○ sonnet idle"},
		{60, "team  ? unknown  ✗ gone  ● working  ● working  ○ idle"},
		{40, "team  ? unknown  ✗ gone  ● working  …"},
	} {
		if got := teamText(tc.width); got != tc.want {
			t.Errorf("width %d: %q, want %q", tc.width, got, tc.want)
		}
	}
}

// TestTeamLineNeverCutsASeatWord: at every width from 1 to 120 the team line is
// no wider than the width, and every member is whole: its seat word is one of
// the full or short words, or it is left out entirely. A name is whole or cut
// with "…" to six runes, and it is left out before a member is.
func TestTeamLineNeverCutsASeatWord(t *testing.T) {
	member := regexp.MustCompile(`^(\S) (?:(manager|mgr|architect|arch|code-writer|writer|code-reviewer|reviewer|…) )?(?:(\S+) )?(unknown|gone|working|idle)$`)
	for w := 1; w <= 120; w++ {
		text := teamText(w)
		if n := utf8.RuneCountInString(text); n > w {
			t.Fatalf("width %d: team line is %d runes: %q", w, n, text)
		}
		if w < 4 {
			continue // too narrow for the label or any member
		}
		if !strings.HasPrefix(text, "team") {
			t.Fatalf("width %d: team line lacks its label: %q", w, text)
		}
		for _, seg := range strings.Split(strings.TrimPrefix(text, "team"), "  ") {
			if seg == "" || seg == "…" {
				continue
			}
			m := member.FindStringSubmatch(seg)
			if m == nil {
				t.Fatalf("width %d: member %q is cut or unknown in %q", w, seg, text)
			}
			if name := m[3]; utf8.RuneCountInString(name) > 10 && !strings.HasSuffix(name, "…") {
				t.Fatalf("width %d: name %q in %q is longer than ten runes", w, name, text)
			}
		}
	}
}
