package draw

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestRenderShowsTeam: a snapshot with a team draws the TEAM section and the
// member's row; a snapshot without one draws neither.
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
	frame1 := Render(snap, 80, 24, time.Now(), false)
	if strings.Contains(frame1, "TEAM") {
		t.Errorf("frame without a team has a TEAM section:\n%s", frame1)
	}

	snap.Team = []board.Member{
		{Seat: "code-writer", Role: board.RoleWriter, Agent: "pi", Model: "qwen", State: "working", Task: id},
	}
	frame2 := Render(snap, 80, 24, time.Now(), false)
	if !strings.Contains(frame2, "\nTEAM\n") {
		t.Errorf("frame with a team lacks the TEAM section:\n%s", frame2)
	}
	if !strings.Contains(frame2, "● code-writer  pi / qwen  working  "+id) {
		t.Errorf("frame lacks the member's row:\n%s", frame2)
	}
}

// waitingSnapshot is a snapshot whose team is one manager in the waiting (bg)
// state, with a model and no actor.
func waitingSnapshot(state string) board.Snapshot {
	return board.Snapshot{Team: []board.Member{
		{Seat: "manager", Role: board.RoleManager, Agent: "claude", Model: "opus", Pane: "m1", State: state},
	}}
}

// TestRenderWaitingBGFullLine: the full layout shows the state word whole, with
// the marker and color of idle.
func TestRenderWaitingBGFullLine(t *testing.T) {
	frame := Render(waitingSnapshot("waiting (bg)"), 80, 24, time.Now(), false)
	if !strings.Contains(frame, "○ manager  claude / opus  waiting (bg)") {
		t.Errorf("full line lacks the waiting (bg) row:\n%s", frame)
	}

	idle := Render(waitingSnapshot("idle"), 80, 24, time.Now(), true)
	bg := Render(waitingSnapshot("waiting (bg)"), 80, 24, time.Now(), true)
	if !strings.Contains(bg, dim+"  waiting (bg)"+reset) {
		t.Errorf("waiting (bg) is not drawn in the idle color:\n%q", bg)
	}
	if !strings.Contains(bg, dim+"○ "+reset) {
		t.Errorf("waiting (bg) marker is not the idle marker in the idle color:\n%q", bg)
	}
	if !strings.Contains(idle, dim+"  idle"+reset) {
		t.Errorf("idle is not drawn in the dim color:\n%q", idle)
	}
}

// teamLineOf is the compact team row of a frame.
func teamLineOf(frame string) string {
	for _, line := range strings.Split(frame, "\n") {
		if strings.HasPrefix(line, "team") {
			return line
		}
	}
	return ""
}

// TestRenderWaitingBGCompactLine: the compact line shows the full state when it
// fits and wait(bg) when it does not; no line is wider than the width.
func TestRenderWaitingBGCompactLine(t *testing.T) {
	s := waitingSnapshot("waiting (bg)")

	// "team  ○ manager opus waiting (bg)" fits at width 40 (pane 41) with the full state.
	if got := teamLineOf(Render(s, 41, 10, time.Now(), false)); got != "team  ○ manager opus waiting (bg)" {
		t.Errorf("wide compact line = %q, want the full state", got)
	}

	// At width 20 (pane 21) the seat and name are gone and the full state still fits.
	if got := teamLineOf(Render(s, 21, 10, time.Now(), false)); got != "team  ○ waiting (bg)" {
		t.Errorf("width 20 compact line = %q, want the full state", got)
	}

	// At width 19 (pane 20) the full state does not fit: wait(bg).
	if got := teamLineOf(Render(s, 20, 10, time.Now(), false)); got != "team  ○ wait(bg)" {
		t.Errorf("width 19 compact line = %q, want wait(bg)", got)
	}

	for w := 10; w <= 60; w++ {
		for _, line := range strings.Split(Render(s, w, 10, time.Now(), false), "\n") {
			if n := utf8.RuneCountInString(line); n > w {
				t.Errorf("width %d: line of %d runes: %q", w, n, line)
			}
		}
	}
}

// TestRenderWaitingBGCompactColor: the compact line keeps the idle color for
// the wait(bg) state.
func TestRenderWaitingBGCompactColor(t *testing.T) {
	frame := Render(waitingSnapshot("waiting (bg)"), 19, 10, time.Now(), true)
	if !strings.Contains(frame, dim+" wait(bg)"+reset) {
		t.Errorf("compact wait(bg) is not in the idle color:\n%q", frame)
	}
}

// apiErrorSnapshot is a snapshot whose team is one manager with the given state
// and API error label, the way buildTeam gives them.
func apiErrorSnapshot(seat, state, label string) board.Snapshot {
	return board.Snapshot{Team: []board.Member{
		{Seat: seat, Role: seat, Agent: "claude", Model: "opus", Pane: "m1", State: state, APIError: label},
	}}
}

// TestRenderAPIErrorLabelAfterStatus: a manager or architect row with an API
// error label shows "api error: <label>" in red after the status.
func TestRenderAPIErrorLabelAfterStatus(t *testing.T) {
	frame := Render(apiErrorSnapshot("manager", "idle", "usage_limit_reached"), 100, 24, time.Now(), true)
	if !strings.Contains(frame, "manager  claude / opus") {
		t.Errorf("row lacks its name and model:\n%q", frame)
	}
	if !strings.Contains(frame, dim+"  idle"+reset+red+"  api error: usage_limit_reached"+reset) {
		t.Errorf("label is not drawn in red after the status:\n%q", frame)
	}
	arch := Render(apiErrorSnapshot("architect", "idle", "503"), 100, 24, time.Now(), true)
	if !strings.Contains(arch, red+"  api error: 503"+reset) {
		t.Errorf("architect label is not drawn in red:\n%q", arch)
	}
}

// TestRenderAPIErrorLabelAbsentWhenEmpty: an empty label changes nothing: the row
// is the same as a row that never had a label.
func TestRenderAPIErrorLabelAbsentWhenEmpty(t *testing.T) {
	plain := Render(apiErrorSnapshot("manager", "idle", ""), 100, 24, time.Now(), true)
	if strings.Contains(plain, "api error") {
		t.Errorf("empty label drawn:\n%q", plain)
	}
	none := Render(board.Snapshot{Team: []board.Member{
		{Seat: "manager", Role: board.RoleManager, Agent: "claude", Model: "opus", Pane: "m1", State: "idle"},
	}}, 100, 24, time.Now(), true)
	if plain != none {
		t.Errorf("empty label changes the frame:\n%q\n%q", plain, none)
	}
}

// TestRenderAPIErrorLabelNotOnWorkerRow: a worker row never shows the label.
func TestRenderAPIErrorLabelNotOnWorkerRow(t *testing.T) {
	frame := Render(apiErrorSnapshot("code-writer", "working", "503"), 100, 24, time.Now(), true)
	if strings.Contains(frame, "api error") {
		t.Errorf("worker row shows the label:\n%q", frame)
	}
}
