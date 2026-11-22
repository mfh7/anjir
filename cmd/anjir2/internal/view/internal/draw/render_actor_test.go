package draw

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/board"
)

// actorTeam is a team of four with two actors: the writer is ada, the second
// writer has a model and no actor, the reviewer has no name, and the manager has
// nothing.
func actorTeam() []board.Member {
	return []board.Member{
		{Seat: "manager", Role: board.RoleManager, Agent: "claude", State: "idle"},
		{Seat: "code-writer", Role: board.RoleWriter, Agent: "pi", Model: "qwen", Actor: "ada", State: "working", Task: "T-6"},
		{Seat: "code-writer", Role: board.RoleWriter, Agent: "opencode", Model: "nemotron", State: "working", Task: "T-7"},
		{Seat: "code-reviewer", Role: board.RoleReviewer, Agent: "claude", Model: "sonnet", State: "idle"},
	}
}

// stripFrame is the seat strip at width, plain; empty when it would not start
// with "seats", which happens only at a width that cuts the word.
func stripFrame(team []board.Member, width int) string {
	line := fit(seatStrip(team, LineWidth(width)), LineWidth(width), false)
	if !strings.HasPrefix(line, "seats") {
		return ""
	}
	return line
}

// joinRows are the "now" rows of a frame with team that name a seat, without
// the box's borders and the row's indent.
func joinRows(team []board.Member, width int) []string {
	s := frameSnapshot()
	s.Team = team
	var out []string
	for _, line := range strings.Split(Render(s, width, 40, frameNow(), false), "\n") {
		if !strings.Contains(line, "now   code-writer") {
			continue
		}
		cells := []rune(line)
		out = append(out, strings.TrimSpace(string(cells[2:len(cells)-2])))
	}
	return out
}

// TestStripFoldsSameSeats: members that share a seat, a state word, an
// api-error label and a stored job fold into one entry "<seat> ×<n>", in
// first-seen order.
func TestStripFoldsSameSeats(t *testing.T) {
	got := stripFrame(frameSnapshot().Team, 100)
	if want := "seats ? manager  ✗ architect  ● code-writer ×2  ○ code-reviewer"; got != want {
		t.Errorf("strip = %q, want %q", got, want)
	}
}

// TestStripPresence: no strip row without a team, "seats ● code-writer" with
// one member.
func TestStripPresence(t *testing.T) {
	if got := stripFrame(nil, 100); got != "" {
		t.Errorf("no team: strip row %q, want none", got)
	}
	one := []board.Member{{Seat: "code-writer", Role: board.RoleWriter, Agent: "pi", Model: "qwen", State: "working"}}
	if got := stripFrame(one, 100); got != "seats ● code-writer" {
		t.Errorf("one member: strip row %q, want %q", got, "seats ● code-writer")
	}
}

// TestStripWaitingBG: the waiting (bg) entry has idle's "○" in dim, and the
// stored job follows as " (bg: <job>)", cut to bgWhatMax cells.
func TestStripWaitingBG(t *testing.T) {
	m := board.Member{Seat: "manager", Role: board.RoleManager, Agent: "claude", Model: "opus", State: "waiting (bg)", Background: "make all (+1 more)"}
	if got := stripFrame([]board.Member{m}, 100); got != "seats ○ manager (bg: make all (+1 more))" {
		t.Errorf("strip = %q, want the job after the seat", got)
	}
	long := strings.Repeat("x", 100)
	m.Background = long
	got := stripFrame([]board.Member{m}, 200)
	if !strings.Contains(got, " (bg: ") {
		t.Fatalf("strip lacks the job: %q", got)
	}
	job := strings.TrimSuffix(strings.TrimPrefix(strings.SplitAfter(got, " (bg: ")[1], ""), ")")
	if n := utf8.RuneCountInString(job); n > bgWhatMax {
		t.Errorf("job is %d runes, want at most %d: %q", n, bgWhatMax, job)
	}
}

// TestStripJobGivesUpBeforeTheSeat: the "(bg: …)" job gives up before the full
// seat word: a line too narrow for the job still holds the full seat, whole.
func TestStripJobGivesUpBeforeTheSeat(t *testing.T) {
	m := board.Member{Seat: "manager", Role: board.RoleManager, Agent: "claude", State: "waiting (bg)", Background: "make all (+1 more)"}
	team := []board.Member{m}
	if got := stripFrame(team, 41); got != "seats ○ manager (bg: make all (+1 more))" {
		t.Errorf("width 41: %q, want the whole strip", got)
	}
	// The job makes the strip 40 cells, one more than width 40 draws.
	if got := stripFrame(team, 40); got != "seats ○ manager" {
		t.Errorf("width 40: %q, want the full seat without the job", got)
	}
	if got := stripFrame(team, 12); got != "seats ○ mgr" {
		t.Errorf("width 12: %q, want the short seat", got)
	}
}

// TestStripAPIErrorLabel: the manager's and the architect's entry carries
// " api error: <label>" in red right after the seat; a worker never does, and
// an empty label changes nothing. The strip is read from seatStrip, since no
// frame draws the seat strip any more.
func TestStripAPIErrorLabel(t *testing.T) {
	strip := func(team []board.Member, color bool) string {
		return fit(seatStrip(team, LineWidth(60)), LineWidth(60), color)
	}
	m := board.Member{Seat: "manager", Role: board.RoleManager, Agent: "claude", State: "idle", APIError: "usage_limit_reached"}
	if got := strip([]board.Member{m}, true); !strings.Contains(got, red+" api error: usage_limit_reached"+reset) {
		t.Errorf("label not in red after the seat:\n%q", got)
	}
	if got := strip([]board.Member{m}, false); !strings.Contains(got, "seats ○ manager api error: usage_limit_reached") {
		t.Errorf("plain strip lacks the label: %q", got)
	}
	arch := board.Member{Seat: "architect", Role: board.RoleArchitect, Agent: "claude", State: "idle", APIError: "503"}
	if got := strip([]board.Member{arch}, true); !strings.Contains(got, " api error: 503") {
		t.Errorf("architect label missing:\n%q", got)
	}
	worker := board.Member{Seat: "code-writer", Role: board.RoleWriter, Agent: "pi", State: "working", APIError: "503"}
	if got := strip([]board.Member{worker}, true); strings.Contains(got, "api error") {
		t.Errorf("worker shows the label:\n%q", got)
	}
	// A narrow frame of the team draws no seat strip.
	for _, row := range strings.Split(Render(frameSnapshot(), 60, 40, frameNow(), false), "\n") {
		if strings.HasPrefix(row, "seats") {
			t.Errorf("the narrow frame draws a seat strip: %q", row)
		}
	}
}

// TestStripShortening: the strip gives up, in order, the "(bg: …)" jobs, the
// short seat words, the seat words, and then whole entries from the end. Each
// step is checked at a fixed width with frameSnapshot's team.
func TestStripShortening(t *testing.T) {
	team := frameSnapshot().Team
	for _, tc := range []struct {
		width int
		want  string
	}{
		{70, "seats ? manager  ✗ architect  ● code-writer ×2  ○ code-reviewer"},
		{64, "seats ? manager  ✗ architect  ● code-writer ×2  ○ code-reviewer"},
		{63, "seats ? mgr  ✗ arch  ● writer ×2  ○ reviewer"},
		{45, "seats ? mgr  ✗ arch  ● writer ×2  ○ reviewer"},
		{44, "seats ?  ✗  ● ×2  ○"},
		{20, "seats ?  ✗  ● ×2  ○"},
		{19, "seats ?  ✗  …"},
		{10, "seats"},
	} {
		if got := stripFrame(team, tc.width); got != tc.want {
			t.Errorf("width %d: %q, want %q", tc.width, got, tc.want)
		}
	}
}

// TestStripNeverTooWide: at every width from 1 to 120 the strip is no wider
// than the width, and every entry is a whole full or short seat word, or a
// marker. No model, "model not observed", actor or state word is in it.
func TestStripNeverTooWide(t *testing.T) {
	team := actorTeam()
	team[1].Actor = strings.Repeat("長", 200)
	for w := 1; w <= 120; w++ {
		text := stripFrame(team, w)
		if n := utf8.RuneCountInString(text); n > w {
			t.Fatalf("width %d: strip is %d runes: %q", w, n, text)
		}
		for _, banned := range []string{"qwen", "nemotron", "sonnet", "claude", "model not observed", "ada", "working", "idle"} {
			if strings.Contains(text, banned) {
				t.Fatalf("width %d: strip has %q: %q", w, banned, text)
			}
		}
		entries := strings.Split(strings.TrimPrefix(text, "seats"), "  ")
		for _, seg := range entries {
			seg = strings.TrimSpace(seg)
			if seg == "" || seg == "…" {
				continue
			}
			m := entry.FindStringSubmatch(seg)
			if m == nil {
				t.Fatalf("width %d: entry %q is cut or unknown in %q", w, seg, text)
			}
		}
	}
}

// entry matches one whole strip entry: a marker, optionally a full or short
// seat word (with a fold count) and an api-error label.
var entry = regexp.MustCompile(`^[?✗●○✓!]( (manager|mgr|architect|arch|code-writer|writer|code-reviewer|reviewer))?( ×\d+)?( api error: .+)?$`)

// TestStripSanitized: a control character in an actor or a model never reaches
// the strip.
func TestStripSanitized(t *testing.T) {
	team := actorTeam()
	team[1].Actor = "ada\x1b[31m\x07x"
	s := frameSnapshot()
	s.Team = team
	for _, width := range []int{100, 60} {
		got := Render(s, width, 40, frameNow(), false)
		if strings.Contains(got, "\x1b") || strings.Contains(got, "\x07") {
			t.Errorf("width %d: control character reached the frame: %q", width, got)
		}
	}
}

// TestActorShowsOnTheJoinRow: the actor name shows on the task's "now" row of
// the box, not on the strip.
func TestActorShowsOnTheJoinRow(t *testing.T) {
	rows := joinRows(actorTeam(), 100)
	want := []string{"now   code-writer ada · pi qwen", "now   code-writer · opencode nemotron"}
	if !slices.Equal(rows, want) {
		t.Errorf("now rows %q, want %q", rows, want)
	}
	team := actorTeam()
	for i := range team {
		team[i].Actor = ""
	}
	rows = joinRows(team, 100)
	if !slices.Equal(rows, []string{"now   code-writer · pi qwen", "now   code-writer · opencode nemotron"}) {
		t.Errorf("now rows without actors %q", rows)
	}
}

// TestLongActorKeepsTheRowsWhole: a very long actor name keeps every frame row
// within the frame's width, at 60, 80 and 100 columns. The box rows of a wide
// frame fill the pane, so they take its last cell.
func TestLongActorKeepsTheRowsWhole(t *testing.T) {
	team := actorTeam()
	team[1].Actor = strings.Repeat("長", 200)
	s := frameSnapshot()
	s.Team = team
	for _, width := range []int{60, 80, 100} {
		for _, line := range strings.Split(Render(s, width, 40, frameNow(), false), "\n") {
			if !strings.Contains(line, "長") {
				continue
			}
			limit := width - 1
			if strings.HasPrefix(line, "│") {
				limit = width
			}
			if n := utf8.RuneCountInString(line); n > limit {
				t.Errorf("width %d: row is %d runes, want at most %d: %q", width, n, limit, line)
			}
		}
	}
}
