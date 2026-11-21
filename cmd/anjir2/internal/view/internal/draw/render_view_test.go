package draw

import (
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/board"
)

// TestRenderViewGoldenFrames: the frames of frameSnapshot at three sizes, with
// the selection on a first, a middle and a last task, plain. The selected row
// has ">" in its first column; the other task rows have two spaces there. The
// wide pane draws the grid, the 80-column one with a selection the by-name rows
// (the grid plus its gutter does not fit), the compact one the by-name rows.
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
			"",
			"  task  title                                    tier      write test review fix verify land   time",
			"> T-4   fix the login                            reviewed    ✓    ✓     ✓     -    ✗     ·    5m09s",
			"        └ stopped: verify: blocking, the retry never clears the session",
			"  T-6   add the board                            one-shot    ✓    ▸     -     -    -     ·    1m09s",
			"        └ code-writer pi/qwen · test running",
			"  T-7   tidy the ledger notes and the board do…  reviewed    ▸    ·     ·     -    -     ·    0m29s",
			"        └ code-writer opencode/nemotron · writing",
			"",
			"  ✓ T-3  old change  3m00s  landed",
			"  ✓ T-2  bump the ledger  22m10s  landed",
			"  ✓ T-1  rename the board  20m00s  landed",
			"  - T-5  retired idea  30m00s  no longer needed",
			"",
			"ACTIVITY",
			"14:04:40 T-7 dispatch code-writer opencode / nemotron",
			"14:04:30 T-6 test go test: running",
			"14:04:05 T-6 dispatch code-writer pi / qwen",
			"14:03:00 T-4 escalate verify: blocking, the retry never clears the session",
			"14:00:00 T-4 tier reviewed: touches several modules",
			"13:52:10 T-2 merge landed on main",
			"13:20:00 T-1 merge landed on main",
			"watchdog: running (heartbeat 12s ago)",
		}},
		{"100x40 middle", 100, 40, "T-6", []string{
			"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
			"TEAM",
			"? manager        claude / model not observed  unknown",
			"✗ architect      claude / model not observed  gone",
			"● code-writer    pi / qwen                    working  T-6",
			"● code-writer    opencode / nemotron          working  T-7",
			"○ code-reviewer  claude / sonnet              idle",
			"",
			"  task  title                                    tier      write test review fix verify land   time",
			"  T-4   fix the login                            reviewed    ✓    ✓     ✓     -    ✗     ·    5m09s",
			"        └ stopped: verify: blocking, the retry never clears the session",
			"> T-6   add the board                            one-shot    ✓    ▸     -     -    -     ·    1m09s",
			"        └ code-writer pi/qwen · test running",
			"  T-7   tidy the ledger notes and the board do…  reviewed    ▸    ·     ·     -    -     ·    0m29s",
			"        └ code-writer opencode/nemotron · writing",
			"",
			"  ✓ T-3  old change  3m00s  landed",
			"  ✓ T-2  bump the ledger  22m10s  landed",
			"  ✓ T-1  rename the board  20m00s  landed",
			"  - T-5  retired idea  30m00s  no longer needed",
			"",
			"ACTIVITY",
			"14:04:40 T-7 dispatch code-writer opencode / nemotron",
			"14:04:30 T-6 test go test: running",
			"14:04:05 T-6 dispatch code-writer pi / qwen",
			"14:03:00 T-4 escalate verify: blocking, the retry never clears the session",
			"14:00:00 T-4 tier reviewed: touches several modules",
			"13:52:10 T-2 merge landed on main",
			"13:20:00 T-1 merge landed on main",
			"watchdog: running (heartbeat 12s ago)",
		}},
		{"100x40 last", 100, 40, "T-7", []string{
			"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
			"TEAM",
			"? manager        claude / model not observed  unknown",
			"✗ architect      claude / model not observed  gone",
			"● code-writer    pi / qwen                    working  T-6",
			"● code-writer    opencode / nemotron          working  T-7",
			"○ code-reviewer  claude / sonnet              idle",
			"",
			"  task  title                                    tier      write test review fix verify land   time",
			"  T-4   fix the login                            reviewed    ✓    ✓     ✓     -    ✗     ·    5m09s",
			"        └ stopped: verify: blocking, the retry never clears the session",
			"  T-6   add the board                            one-shot    ✓    ▸     -     -    -     ·    1m09s",
			"        └ code-writer pi/qwen · test running",
			"> T-7   tidy the ledger notes and the board do…  reviewed    ▸    ·     ·     -    -     ·    0m29s",
			"        └ code-writer opencode/nemotron · writing",
			"",
			"  ✓ T-3  old change  3m00s  landed",
			"  ✓ T-2  bump the ledger  22m10s  landed",
			"  ✓ T-1  rename the board  20m00s  landed",
			"  - T-5  retired idea  30m00s  no longer needed",
			"",
			"ACTIVITY",
			"14:04:40 T-7 dispatch code-writer opencode / nemotron",
			"14:04:30 T-6 test go test: running",
			"14:04:05 T-6 dispatch code-writer pi / qwen",
			"14:03:00 T-4 escalate verify: blocking, the retry never clears the session",
			"14:00:00 T-4 tier reviewed: touches several modules",
			"13:52:10 T-2 merge landed on main",
			"13:20:00 T-1 merge landed on main",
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
			"",
			"> T-4 ✗ verify  fix the login                                             5m09s",
			"      └ stopped: verify: blocking, the retry never clears the session",
			"  T-6 ▸ test    add the board                                             1m09s",
			"      └ code-writer pi/qwen · test running",
			"  T-7 ▸ write   tidy the ledger notes and the board docs for the next r…  0m29s",
			"      └ code-writer opencode/nemotron · writing",
			"",
			"  ✓ T-3  old change  3m00s  landed",
			"  ✓ T-2  bump the ledger  22m10s  landed",
			"",
			"ACTIVITY",
			"14:04:40 T-7 dispatch code-writer opencode / nemotron",
			"14:04:30 T-6 test go test: running",
			"14:04:05 T-6 dispatch code-writer pi / qwen",
			"14:03:00 T-4 escalate verify: blocking, the retry never clears the session",
			"watchdog: running (heartbeat 12s ago)",
		}},
		{"80x24 middle", 80, 24, "T-6", []string{
			"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
			"TEAM",
			"? manager        claude / model not observed  unknown",
			"✗ architect      claude / model not observed  gone",
			"● code-writer    pi / qwen                    working  T-6",
			"● code-writer    opencode / nemotron          working  T-7",
			"○ code-reviewer  claude / sonnet              idle",
			"",
			"  T-4 ✗ verify  fix the login                                             5m09s",
			"      └ stopped: verify: blocking, the retry never clears the session",
			"> T-6 ▸ test    add the board                                             1m09s",
			"      └ code-writer pi/qwen · test running",
			"  T-7 ▸ write   tidy the ledger notes and the board docs for the next r…  0m29s",
			"      └ code-writer opencode/nemotron · writing",
			"",
			"  ✓ T-3  old change  3m00s  landed",
			"  ✓ T-2  bump the ledger  22m10s  landed",
			"",
			"ACTIVITY",
			"14:04:40 T-7 dispatch code-writer opencode / nemotron",
			"14:04:30 T-6 test go test: running",
			"14:04:05 T-6 dispatch code-writer pi / qwen",
			"14:03:00 T-4 escalate verify: blocking, the retry never clears the session",
			"watchdog: running (heartbeat 12s ago)",
		}},
		{"80x24 last", 80, 24, "T-7", []string{
			"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
			"TEAM",
			"? manager        claude / model not observed  unknown",
			"✗ architect      claude / model not observed  gone",
			"● code-writer    pi / qwen                    working  T-6",
			"● code-writer    opencode / nemotron          working  T-7",
			"○ code-reviewer  claude / sonnet              idle",
			"",
			"  T-4 ✗ verify  fix the login                                             5m09s",
			"      └ stopped: verify: blocking, the retry never clears the session",
			"  T-6 ▸ test    add the board                                             1m09s",
			"      └ code-writer pi/qwen · test running",
			"> T-7 ▸ write   tidy the ledger notes and the board docs for the next r…  0m29s",
			"      └ code-writer opencode/nemotron · writing",
			"",
			"  ✓ T-3  old change  3m00s  landed",
			"  ✓ T-2  bump the ledger  22m10s  landed",
			"",
			"ACTIVITY",
			"14:04:40 T-7 dispatch code-writer opencode / nemotron",
			"14:04:30 T-6 test go test: running",
			"14:04:05 T-6 dispatch code-writer pi / qwen",
			"14:03:00 T-4 escalate verify: blocking, the retry never clears the session",
			"watchdog: running (heartbeat 12s ago)",
		}},
		{"60x14 first", 60, 14, "T-4", []string{
			"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
			"team  ? unknown  ✗ gone  ● working  ● working  ○ idle",
			"> T-4 ✗ verify  fix the login                         5m09s",
			"      └ stopped: verify: blocking, the retry never clears …",
			"  T-6 ▸ test    add the board                         1m09s",
			"      └ code-writer pi/qwen · test running",
			"  T-7 ▸ write   tidy the ledger notes and the board…  0m29s",
			"      └ code-writer opencode/nemotron · writing",
			"done: 3  T-3  landed",
			"14:04:40 T-7 dispatch code-writer opencode / nemotron",
			"14:04:30 T-6 test go test: running",
			"14:04:05 T-6 dispatch code-writer pi / qwen",
			"watchdog: running (heartbeat 12s ago)",
		}},
		{"60x14 middle", 60, 14, "T-6", []string{
			"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
			"team  ? unknown  ✗ gone  ● working  ● working  ○ idle",
			"  T-4 ✗ verify  fix the login                         5m09s",
			"      └ stopped: verify: blocking, the retry never clears …",
			"> T-6 ▸ test    add the board                         1m09s",
			"      └ code-writer pi/qwen · test running",
			"  T-7 ▸ write   tidy the ledger notes and the board…  0m29s",
			"      └ code-writer opencode/nemotron · writing",
			"done: 3  T-3  landed",
			"14:04:40 T-7 dispatch code-writer opencode / nemotron",
			"14:04:30 T-6 test go test: running",
			"14:04:05 T-6 dispatch code-writer pi / qwen",
			"watchdog: running (heartbeat 12s ago)",
		}},
		{"60x14 last", 60, 14, "T-7", []string{
			"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
			"team  ? unknown  ✗ gone  ● working  ● working  ○ idle",
			"  T-4 ✗ verify  fix the login                         5m09s",
			"      └ stopped: verify: blocking, the retry never clears …",
			"  T-6 ▸ test    add the board                         1m09s",
			"      └ code-writer pi/qwen · test running",
			"> T-7 ▸ write   tidy the ledger notes and the board…  0m29s",
			"      └ code-writer opencode/nemotron · writing",
			"done: 3  T-3  landed",
			"14:04:40 T-7 dispatch code-writer opencode / nemotron",
			"14:04:30 T-6 test go test: running",
			"14:04:05 T-6 dispatch code-writer pi / qwen",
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
