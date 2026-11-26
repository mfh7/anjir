package draw

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestRenderShowsTeam: no narrow frame draws a seat strip, with or without a
// team; a frame with a team draws the seats box instead (BL5e2). The strip
// itself is read from seatStrip, which no frame calls any more.
func TestRenderShowsTeam(t *testing.T) {
	repo := t.TempDir()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}

	id, err := l.NewTask("test task", "one-shot", "t/test")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AddEvent(id, "dispatch", "worker pi"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "working"); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	snap, err := board.Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	snap.Team = nil
	frame1 := Render(snap, 60, 24, time.Now(), false)
	if hasStripLine(frame1) || strings.Contains(frame1, "╭─ seats") {
		t.Errorf("frame without a team has a seat strip or a seats box:\n%s", frame1)
	}

	snap.Team = []board.Member{
		{Seat: "code-writer", Role: board.RoleWriter, Agent: "pi", Model: "qwen", State: "working", Task: id},
	}
	frame2 := Render(snap, 60, 24, time.Now(), false)
	if hasStripLine(frame2) {
		t.Errorf("frame with a team has a seat strip:\n%s", frame2)
	}
	if !strings.Contains(frame2, "╭─ seats") || !strings.Contains(frame2, "│ ● code-writer qwen") {
		t.Errorf("frame with a team draws no seats box with its writer:\n%s", frame2)
	}
	if got, want := stripFrame(snap.Team, 60), "seats ● code-writer"; got != want {
		t.Errorf("strip = %q, want %q", got, want)
	}
}

// hasStripLine reports whether a frame has a line that starts with the seat
// strip's word, as seatStrip draws it.
func hasStripLine(frame string) bool {
	for _, line := range strings.Split(frame, "\n") {
		if strings.HasPrefix(line, "seats ") {
			return true
		}
	}
	return false
}

// waitingSnapshot is a snapshot whose team is one manager in the waiting (bg)
// state, with a model and no actor.
func waitingSnapshot(state string) board.Snapshot {
	return board.Snapshot{Team: []board.Member{
		{Seat: "manager", Role: board.RoleManager, Agent: "claude", Model: "opus", Pane: "m1", State: state},
	}}
}

// TestRenderWaitingBGStrip: the waiting (bg) entry keeps idle's "○" marker and
// dim color, and no other state word is drawn on the strip. The strip is read
// from seatStrip, since no frame draws it.
func TestRenderWaitingBGStrip(t *testing.T) {
	strip := fit(seatStrip(waitingSnapshot("waiting (bg)").Team, LineWidth(60)), LineWidth(60), true)
	if !strings.Contains(strip, dim+" ○"+reset) {
		t.Errorf("waiting (bg) marker is not the idle marker in the idle color:\n%q", strip)
	}
	for _, state := range []string{"waiting (bg)", "idle"} {
		if strings.Contains(strip, state) {
			t.Errorf("strip shows the state word %q:\n%q", state, strip)
		}
	}
	// A wide frame draws the count strip, never a seat line.
	for _, line := range strings.Split(Render(waitingSnapshot("waiting (bg)"), 80, 24, time.Now(), false), "\n") {
		if strings.HasPrefix(line, "seats") {
			t.Errorf("wide frame draws a seat line: %q", line)
		}
	}
}

// apiErrorSnapshot is a snapshot whose team is one manager with the given state
// and API error label, the way buildTeam gives them.
func apiErrorSnapshot(seat, state, label string) board.Snapshot {
	return board.Snapshot{Team: []board.Member{
		{Seat: seat, Role: seat, Agent: "claude", Model: "opus", Pane: "m1", State: state, APIError: label},
	}}
}

// TestRenderAPIErrorLabelAbsentWhenEmpty: an empty label changes nothing: the row
// is the same as a row that never had a label.
func TestRenderAPIErrorLabelAbsentWhenEmpty(t *testing.T) {
	plain := Render(apiErrorSnapshot("manager", "idle", ""), 60, 24, time.Now(), true)
	if strings.Contains(plain, "api error") {
		t.Errorf("empty label drawn:\n%q", plain)
	}
	none := Render(board.Snapshot{Team: []board.Member{
		{Seat: "manager", Role: board.RoleManager, Agent: "claude", Model: "opus", Pane: "m1", State: "idle"},
	}}, 60, 24, time.Now(), true)
	if plain != none {
		t.Errorf("empty label changes the frame:\n%q\n%q", plain, none)
	}
}

// TestRenderAPIErrorLabelNotOnWorkerRow: a worker row never shows the label.
func TestRenderAPIErrorLabelNotOnWorkerRow(t *testing.T) {
	frame := Render(apiErrorSnapshot("code-writer", "working", "503"), 60, 24, time.Now(), true)
	if strings.Contains(frame, "api error") {
		t.Errorf("worker row shows the label:\n%q", frame)
	}
}
