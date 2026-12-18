package app_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// TestSeatOpenDecisionNamesSeat: seat open refuses a doc-reviewer lane whose
// decision does not name doc-reviewer; one that does passes the decision check
// and fails only at the next step, the prompt file read.
func TestSeatOpenDecisionNamesSeat(t *testing.T) {
	for _, tc := range []struct {
		name, answer, want string
	}{
		{"names no seat", "review on pi m-rev", "does not name seat doc-reviewer"},
		{"names the seat", "doc-reviewer: review on pi m-rev", "seat open: read the prompt file: open /nonexistent/prompt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _, repo := readyRepo(t)
			l := openLedger(t, repo)
			id := handTaskIn(t, l, "stopped")
			if err := l.SetTaskRequest(id, `{"Seat":"doc-writer"}`, t.TempDir()); err != nil {
				t.Fatal(err)
			}
			if _, err := l.AddDecision("lane?", tc.answer, "user", ""); err != nil {
				t.Fatal(err)
			}
			err := a.SeatOpen(context.Background(), repo, app.SeatOpenRequest{Task: "T-1", Seat: "doc-reviewer",
				Harness: "pi", Model: "m-rev", Decision: "D-1", PromptFile: "/nonexistent/prompt"})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

// seatOpenQuota reads 0 percent for the lanes it lists and 100 for any other.
type seatOpenQuota map[string]bool

func (q seatOpenQuota) Read(_ context.Context, lane config.Lane) (quota.Reading, bool, error) {
	if q[lane.Harness+"/"+lane.Model] {
		return quota.Reading{Percent: 0}, true, nil
	}
	return quota.Reading{Percent: 100}, true, nil
}

// seatOpenRepo is a stopped doc task with the doc-reviewer table seat added to
// the project, and an App whose quota reads 0 percent for the lanes empty lists.
func seatOpenRepo(t *testing.T, seat string, empty seatOpenQuota) (*app.App, *bytes.Buffer, string, string) {
	t.Helper()
	_, f, repo := readyRepo(t)
	path := filepath.Join(repo, ".anjir2", "project.toml")
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(text, seat...), 0o644); err != nil {
		t.Fatal(err)
	}
	l := openLedger(t, repo)
	id := handTaskIn(t, l, "stopped")
	if err := l.SetTaskRequest(id, `{"Seat":"doc-writer"}`, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, SkipOverrideGuard: true, Stderr: &stderr, Quota: empty,
		LookPath: func(cmd string) (string, error) { return "/bin/" + cmd, nil }, HarnessOverrides: filepath.Join(t.TempDir(), "none.toml")})
	return a, &stderr, repo, id
}

// TestSeatOpenFallsBackInSeatLanes: seat open fills a doc reviewer in its own
// lanes: its own lane with no quota left falls back in them, never the roster,
// and the open goes on to the prompt file read (D-2634).
func TestSeatOpenFallsBackInSeatLanes(t *testing.T) {
	seat := "\n[seats.doc-reviewer]\nharness = \"pi\"\nmodel = \"m-a\"\nlanes = [{ harness = \"pi\", model = \"m-a\" }, { harness = \"claude\", model = \"m-b\" }]\n"
	a, stderr, repo, id := seatOpenRepo(t, seat, seatOpenQuota{"pi/m-a": true})
	err := a.SeatOpen(context.Background(), repo, app.SeatOpenRequest{Task: id, Seat: "doc-reviewer", PromptFile: "/nonexistent/prompt"})
	if want := "seat open: read the prompt file"; err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("SeatOpen error = %v, want %q", err, want)
	}
	if want := "quota: pi/m-a has 0 percent left; falling back in seat order to claude/m-b"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}

// TestSeatOpenJudgedBySeatRules: the lane seat open launches is judged by the
// seat's own models list and by the not_during windows (D-2634).
func TestSeatOpenJudgedBySeatRules(t *testing.T) {
	// A window around noon at an offset where it is noon now.
	utc := time.Now().UTC()
	off := (12*60-(utc.Hour()*60+utc.Minute())+1440+720)%1440 - 720
	sign := "+"
	if off < 0 {
		sign, off = "-", -off
	}
	window := fmt.Sprintf("Sun-Sat 11:00-13:00 %s%02d:%02d", sign, off/60, off%60)
	for _, tc := range []struct{ name, extra, want string }{
		{"models list", "models = [\"m-b\"]\n", "seat doc-reviewer takes only the models m-b; the lane gives pi/m-a"},
		{"not_during window", "[models.\"m-a\"]\nnot_during = [\"" + window + "\"]\n", "model m-a is not used during " + window},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _, repo, id := seatOpenRepo(t, "\n[seats.doc-reviewer]\nharness = \"pi\"\nmodel = \"m-a\"\n"+tc.extra, nil)
			err := a.SeatOpen(context.Background(), repo, app.SeatOpenRequest{Task: id, Seat: "doc-reviewer", PromptFile: "/nonexistent/prompt"})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("SeatOpen error = %v, want %q", err, tc.want)
			}
		})
	}
}

// TestSeatOpenActorEmptyFallsBackInSeatLanes: seat open fills a doc reviewer
// whose actor has no workstation with quota left from its own seat lanes
// (D-2634).
func TestSeatOpenActorEmptyFallsBackInSeatLanes(t *testing.T) {
	seat := "\n[[actors]]\nname = \"Ann\"\nmodel = \"m-a\"\nworkstations = [\"pi\"]\n\n[seats.doc-reviewer]\nactor = \"Ann\"\nlanes = [{ harness = \"pi\", model = \"m-a\" }, { harness = \"claude\", model = \"m-b\" }]\n"
	a, stderr, repo, id := seatOpenRepo(t, seat, seatOpenQuota{"pi/m-a": true})
	err := a.SeatOpen(context.Background(), repo, app.SeatOpenRequest{Task: id, Seat: "doc-reviewer", PromptFile: "/nonexistent/prompt"})
	if want := "seat open: read the prompt file"; err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("SeatOpen error = %v, want %q", err, want)
	}
	if want := "falling back in seat order to claude/m-b"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}

// TestSeatOpenFallbackSkipsWriterModel: a doc reviewer's own lane with no
// quota left falls back in its seat lanes past the lane on the model of the
// task's recorded writer run (D-2634).
func TestSeatOpenFallbackSkipsWriterModel(t *testing.T) {
	seat := "\n[seats.doc-reviewer]\nharness = \"claude\"\nmodel = \"m-b\"\nlanes = [{ harness = \"claude\", model = \"m-b\" }, { harness = \"pi\", model = \"m-a\" }, { harness = \"pi\", model = \"m-c\" }]\n"
	a, stderr, repo, id := seatOpenRepo(t, seat, seatOpenQuota{"claude/m-b": true})
	if _, err := openLedger(t, repo).StartRun(id, "doc-writer", "pi", "m-a", "pane-w", ""); err != nil {
		t.Fatal(err)
	}
	err := a.SeatOpen(context.Background(), repo, app.SeatOpenRequest{Task: id, Seat: "doc-reviewer", PromptFile: "/nonexistent/prompt"})
	if want := "seat open: read the prompt file"; err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("SeatOpen error = %v, want %q", err, want)
	}
	if want := "quota: claude/m-b has 0 percent left; falling back in seat order to pi/m-c"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}
