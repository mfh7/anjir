package view

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/ledger"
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

// teamFrame is the TEAM section of a frame with team at width, as lines.
func teamFrame(team []board.Member, width int) []string {
	s := frameSnapshot()
	s.Team = team
	lines := strings.Split(Render(s, width, 40, frameNow(), false), "\n")
	var out []string
	for i, line := range lines {
		if line == "TEAM" {
			for _, l := range lines[i+1:] {
				if l == "" || strings.HasPrefix(l, "NEEDS") || strings.HasPrefix(l, "FLOW") {
					break
				}
				out = append(out, l)
			}
			break
		}
	}
	return out
}

// TestTeamRowsActorColumn: with one actor name the full layout has the actor
// column, padded so the state words line up. A member without a name has blank
// space there and shows its model in the agent column as before.
func TestTeamRowsActorColumn(t *testing.T) {
	got := teamFrame(actorTeam(), 100)
	sp := func(n int) string { return strings.Repeat(" ", n) }
	// The column order is: marker, seat, actor, agent and model, state, task.
	// Seats pad to "code-reviewer" (13), the agent column to "claude / model not observed" (27).
	want := []string{
		"○ manager" + sp(13) + "claude / model not observed" + sp(2) + "idle",
		"● code-writer" + sp(4) + "ada" + sp(2) + "pi / qwen" + sp(20) + "working  T-6",
		"● code-writer" + sp(9) + "opencode / nemotron" + sp(10) + "working  T-7",
		"○ code-reviewer" + sp(7) + "claude / sonnet" + sp(14) + "idle",
	}
	if len(got) != len(want) {
		t.Fatalf("team has %d rows, want %d:\n%s", len(got), len(want), strings.Join(got, "\n"))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d:\n got %q\nwant %q", i, got[i], want[i])
		}
	}
}

// TestTeamRowsNoActorNoColumn: with no actor names in the team the layout is
// exactly the one it had before the actor column.
func TestTeamRowsNoActorNoColumn(t *testing.T) {
	team := actorTeam()
	for i := range team {
		team[i].Actor = ""
	}
	got := teamFrame(team, 100)
	for _, line := range got {
		if strings.Contains(line, "ada") {
			t.Errorf("actor column drawn with no actors: %q", line)
		}
	}
	if len(got) != 4 || got[1] != "● code-writer    pi / qwen                    working  T-6" || got[3] != "○ code-reviewer  claude / sonnet              idle" {
		t.Errorf("team without actors changed:\n%s", strings.Join(got, "\n"))
	}
}

// TestTeamRowsNarrowDropsActor: a narrow frame has no actor column, nor agent
// and model.
func TestTeamRowsNarrowDropsActor(t *testing.T) {
	for _, line := range teamFrame(actorTeam(), 40) {
		if strings.Contains(line, "ada") || strings.Contains(line, "qwen") {
			t.Errorf("narrow team row keeps actor or model: %q", line)
		}
	}
}

// TestTeamRowsLongActorIsCutByRow: a very long actor name keeps every frame row
// exactly the width of the frame, with multi-byte runes.
func TestTeamRowsLongActorIsCutByRow(t *testing.T) {
	team := actorTeam()
	team[1].Actor = strings.Repeat("長", 200)
	s := frameSnapshot()
	s.Team = team
	for _, width := range []int{60, 80, 100} {
		for _, line := range strings.Split(Render(s, width, 40, frameNow(), false), "\n") {
			if strings.HasPrefix(line, "●") && strings.Contains(line, "長") {
				if n := runeLen(line); n > width {
					t.Errorf("width %d: row is %d runes: %q", width, n, line)
				}
			}
		}
	}
}

// TestTeamLineNamesWhenNoActor: the compact line names a member by its model
// when it has no actor, and by the actor when it has one.
func TestTeamLineNamesWhenNoActor(t *testing.T) {
	team := actorTeam()
	got := compactText(team, 120)
	want := "team  ○ manager idle  ● code-writer ada working  ● code-writer nemotron working  ○ code-reviewer sonnet idle"
	if got != want {
		t.Errorf("compact at 120:\n got %q\nwant %q", got, want)
	}
	// At 100 the seat words give way, and the names stay.
	if got := compactText(team, 100); got != "team  ○ mgr idle  ● writer ada working  ● writer nemotron working  ○ reviewer sonnet idle" {
		t.Errorf("compact at 100: %q", got)
	}
}

// namedTeam is the compact-line fixture of the degradation steps: a writer with
// a multi-byte actor name, a reviewer with a long model and no actor, and a
// manager with neither.
func namedTeam() []board.Member {
	return []board.Member{
		{Seat: "code-writer", Role: board.RoleWriter, Agent: "pi", Model: "qwen", Actor: "Zoë Ångström", State: "working", Task: "T-6"},
		{Seat: "code-reviewer", Role: board.RoleReviewer, Agent: "claude", Model: "nemotron-4-340b", State: "idle"},
		{Seat: "manager", Role: board.RoleManager, Agent: "claude", State: "unknown"},
	}
}

// compactText is the plain text of the compact team line of team at width.
func compactText(team []board.Member, width int) string {
	var b strings.Builder
	for _, p := range teamLine(team, width) {
		b.WriteString(p.text)
	}
	return b.String()
}

// TestTeamLineDegradesInOrder: the compact line gives up, in order, the full
// seat words, the short seat words, the seat word, the name cut to six runes,
// the name, and then whole members. Each step is checked at a fixed width.
func TestTeamLineDegradesInOrder(t *testing.T) {
	for _, tc := range []struct {
		step  string
		width int
		want  string
	}{
		// (a) everything: names cut to ten runes
		{"a", 90, "team  ● code-writer Zoë Ångst… working  ○ code-reviewer nemotron-… idle  ? manager unknown"},
		// (b) the short seat words, then no seat word; the name stays
		{"b short seats", 76, "team  ● writer Zoë Ångst… working  ○ reviewer nemotron-… idle  ? mgr unknown"},
		{"b no seat word", 56, "team  ● Zoë Ångst… working  ○ nemotron-… idle  ? unknown"},
		// (c) the name cut to six runes
		{"c", 48, "team  ● Zoë Å… working  ○ nemot… idle  ? unknown"},
		// (d) the name dropped: marker and state only
		{"d", 34, "team  ● working  ○ idle  ? unknown"},
		// (e) whole members from the end, with "…"
		{"e two", 26, "team  ● working  ○ idle  …"},
		{"e one", 18, "team  ● working  …"},
	} {
		if got := compactText(namedTeam(), tc.width); got != tc.want {
			t.Errorf("step %s at width %d:\n got %q\nwant %q", tc.step, tc.width, got, tc.want)
		}
	}
}

// TestTeamLineNoNamesIsTodaysText: with no actors and no models the compact line
// is the text it was before names, at every step.
func TestTeamLineNoNamesIsTodaysText(t *testing.T) {
	team := []board.Member{
		{Seat: "manager", Role: board.RoleManager, Agent: "claude", State: "unknown"},
		{Seat: "architect", Role: board.RoleArchitect, Agent: "claude", State: "gone"},
		{Seat: "code-writer", Role: board.RoleWriter, Agent: "pi", State: "working", Task: "T-6"},
		{Seat: "code-reviewer", Role: board.RoleReviewer, Agent: "claude", State: "idle"},
	}
	for _, tc := range []struct {
		width int
		want  string
	}{
		{100, "team  ? manager unknown  ✗ architect gone  ● code-writer working  ○ code-reviewer idle"},
		{70, "team  ? mgr unknown  ✗ arch gone  ● writer working  ○ reviewer idle"},
		{60, "team  ? unknown  ✗ gone  ● working  ○ idle"},
		{30, "team  ? unknown  ✗ gone  …"},
	} {
		if got := compactText(team, tc.width); got != tc.want {
			t.Errorf("width %d: %q, want %q", tc.width, got, tc.want)
		}
	}
}

// TestActorNameIsSanitized: a control character in an actor name never reaches
// the terminal, in the full layout or the compact line.
func TestActorNameIsSanitized(t *testing.T) {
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

// TestOnceShowsActor: anjir2 board --once writes the actor name of a running
// run in the TEAM section, with no escape codes.
func TestOnceShowsActor(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	toml := "test_cmd = \"go test ./...\"\n\n[[actors]]\nname = \"ada\"\nmodel = \"qwen\"\nworkstations = [\"pi\"]\n"
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	id, err := l.NewTask("add the board", "one-shot", "t/1-board")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.StartRun(id, "code-writer", "pi", "qwen", "p1", ""); err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "working"); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := OnceWith(repo, &out, 100, 40, nil); err != nil {
		t.Fatalf("OnceWith: %v", err)
	}
	if strings.Contains(out.String(), "\x1b") {
		t.Errorf("--once output has escape codes: %q", out.String())
	}
	want := "● code-writer    ada  pi / qwen  working  T-1"
	if !strings.Contains(out.String(), want) {
		t.Errorf("--once output lacks the actor row %q:\n%s", want, out.String())
	}
}
