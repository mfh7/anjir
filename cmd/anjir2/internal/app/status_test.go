package app

import (
	"bytes"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// insertOpenDecisionAt writes an open decision row with a fixed time.
func insertOpenDecisionAt(t *testing.T, repo, when, question, why string) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(
		`INSERT INTO decisions (time, question, answer, decided_by, why, open) VALUES (?, ?, '', '', ?, 1)`,
		when, question, why,
	); err != nil {
		t.Fatalf("insert open decision: %v", err)
	}
}

func runStatus(t *testing.T, repo string) string {
	t.Helper()
	var out bytes.Buffer
	if err := New(Opts{}).Status(repo, "manager", &out); err != nil {
		t.Fatalf("Status: %v", err)
	}
	return out.String()
}

// TestStatusLiteral: the hook block, then Seats with the configured and the
// observed model apart, Occupancy, and the open questions.
func TestStatusLiteral(t *testing.T) {
	repo := fullSessionFixture(t)
	insertOpenDecisionAt(t, repo, "2026-11-12T07:00:00Z", "Which port\nfor serve?", "")
	withLedger(t, repo, func(l *ledger.Ledger) {
		for k, v := range map[string]string{
			"seat.manager.model":            "cfg-manager",
			"seat.manager.observed-model":   "obs-manager",
			"seat.architect.observed-model": "obs-architect",
		} {
			if err := l.SetSetting(k, v); err != nil {
				t.Fatal(err)
			}
		}
	})
	got := runStatus(t, repo)
	want := "anjir2 status for the manager seat\n" +
		"\n" +
		"DECISIONS\n" +
		"D-1  2026-11-12 05:00  by user  Which model?\n" +
		"D-2  2026-11-12 06:30  by architect  Cut the cap?\n" +
		"D-3  2026-11-12 07:00  by -  OPEN Which port for serve?\n" +
		"Full text: anjir2 decision ls\n" +
		"Decisions win over the handoff.\n" +
		"\n" +
		"HANDOFF (written 2026-11-12T00:00:00Z)\n" +
		"goal: finish T-136\n" +
		"next: 6c\n" +
		"\n" +
		"OPEN TICKETS\n" +
		"T-3  stopped  halted one (cause not set)\n" +
		"T-1  open  first open\n" +
		"T-5  working  busy\n" +
		"T-6  review  in review\n" +
		"\n" +
		"Your skill: anjir2-manager. Continue from the handoff above.\n" +
		"Your duties: coordination, state, routing, closing work; writes no work artifacts. Every code change goes through anjir2 run; never edit code in this repository or its worktrees yourself.\n" +
		"\n" +
		"Seats\n" +
		"manager  configured: cfg-manager  observed: obs-manager\n" +
		"architect  configured: not set  observed: obs-architect\n" +
		"code-writer  model: -  one-shot: -  reviewed: -  spec: -\n" +
		"\n" +
		"Occupancy: no runs yet\n" +
		"\n" +
		"watchdog: not running\n" +
		"\n" +
		"Questions waiting for the user\n" +
		"D-3 Which port for serve?\n"
	if got != want {
		t.Fatalf("status mismatch\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

// TestStatusSeatsDefaults: unset settings read "not set" and "not observed".
func TestStatusSeatsDefaults(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	got := runStatus(t, repo)
	for _, line := range []string{
		"manager  configured: not set  observed: not observed\n",
		"architect  configured: not set  observed: not observed\n",
		"code-writer  model: -  one-shot: -  reviewed: -  spec: -\n",
		"Questions waiting for the user: none\n",
	} {
		if !strings.Contains(got, line) {
			t.Errorf("status lacks %q:\n%s", line, got)
		}
	}
}

// TestStatusOccupancyLine: a run shows as one line of the Occupancy section.
func TestStatusOccupancyLine(t *testing.T) {
	repo := sessionLedger(t, nil)
	withLedger(t, repo, func(l *ledger.Ledger) {
		id, err := l.NewTask("t", "one-shot", "t/x")
		if err != nil {
			t.Fatal(err)
		}
		runID, err := l.StartRun(id, "code-writer", "pi", "model-x", "pane-1", "")
		if err != nil {
			t.Fatal(err)
		}
		if err := l.EndRun(runID, "done", ""); err != nil {
			t.Fatal(err)
		}
	})
	got := runStatus(t, repo)
	if !strings.Contains(got, "Occupancy\ncode-writer  model-x  runs 1  done 1  stopped 0  ceiling none yet\n") {
		t.Errorf("occupancy section missing:\n%s", got)
	}
}

// TestStatusNoLedgerCreatesNothing: status reads only; with no ledger it prints
// and creates no file.
func TestStatusNoLedgerCreatesNothing(t *testing.T) {
	repo := t.TempDir()
	got := runStatus(t, repo)
	if !strings.Contains(got, "HANDOFF: none stored") || !strings.Contains(got, "Questions waiting for the user: none") {
		t.Errorf("status of a bare repo:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(repo, ".anjir2")); err == nil {
		t.Error("status created .anjir2")
	}
}

// TestSessionStartShowsOpenDecision: the hook block marks an open decision OPEN
// and has none of the status sections.
func TestSessionStartShowsOpenDecision(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	insertOpenDecisionAt(t, repo, "2026-11-12T07:00:00Z", "Which port?", "")
	out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "DECISIONS\nD-1  2026-11-12 07:00  by -  OPEN Which port?\nFull text: anjir2 decision ls\n") {
		t.Errorf("hook block lacks the OPEN decision:\n%s", out)
	}
	if strings.Contains(out, "Seats") || strings.Contains(out, "Questions waiting") {
		t.Errorf("hook block has status sections:\n%s", out)
	}
}

// TestAppOpenDecisionFlow: add open, answer, and the answer errors.
func TestAppOpenDecisionFlow(t *testing.T) {
	repo := t.TempDir()
	a := New(Opts{})
	id, err := a.AddOpenDecision(repo, "Q?", "why")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.AnswerDecision(repo, id, "A", "architect"); err != nil {
		t.Fatal(err)
	}
	if err := a.AnswerDecision(repo, id, "B", "user"); err == nil {
		t.Error("second answer accepted")
	}
	got, err := a.Decisions(repo)
	if err != nil || len(got) != 1 || got[0].Open || got[0].Answer != "A" || got[0].DecidedBy != "architect" {
		t.Fatalf("Decisions = %+v, %v", got, err)
	}
}

// TestStatusCodeWriterLine: the code-writer line shows the model and each
// per-tier override that is set.
func TestStatusCodeWriterLine(t *testing.T) {
	repo := sessionLedger(t, map[string]string{
		"seat.code-writer.model":          "haiku",
		"seat.code-writer.model.reviewed": "sonnet",
	})
	got := runStatus(t, repo)
	if want := "code-writer  model: haiku  one-shot: -  reviewed: sonnet  spec: -\n"; !strings.Contains(got, want) {
		t.Errorf("status lacks %q:\n%s", want, got)
	}
	if !strings.HasPrefix(got, "anjir2 status for the manager seat\n") {
		t.Errorf("status header wrong:\n%s", got)
	}
}

// TestStatusArchitectSeat: --seat architect prints the architect header and
// the architect's stored handoff, not the manager's.
func TestStatusArchitectSeat(t *testing.T) {
	repo := fullSessionFixture(t)
	if _, err := New(Opts{}).HandoffWrite(repo, "architect", "goal: guard D-42"); err != nil {
		t.Fatal(err)
	}
	got := func() string {
		var out bytes.Buffer
		if err := New(Opts{}).Status(repo, "architect", &out); err != nil {
			t.Fatalf("Status architect: %v", err)
		}
		return out.String()
	}()
	if !strings.HasPrefix(got, "anjir2 status for the architect seat\n") {
		t.Errorf("header missing:\n%s", got)
	}
	if !strings.Contains(got, "goal: guard D-42\n") || strings.Contains(got, "goal: finish T-136") {
		t.Errorf("architect handoff not read:\n%s", got)
	}
	if !strings.Contains(got, "Your skill: anjir2-architect.") || !strings.Contains(got, "Seats\n") {
		t.Errorf("architect status lacks its skill line or the Seats section:\n%s", got)
	}
}

// TestStatusDefaultSeatArchitectPane: with HERDR_PANE_ID set to the architect
// pane of the ledger, the default seat is the architect, and Status with that
// seat prints the architect header and handoff.
func TestStatusDefaultSeatArchitectPane(t *testing.T) {
	repo := fullSessionFixture(t)
	if _, err := New(Opts{}).HandoffWrite(repo, "architect", "goal: guard D-42"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HERDR_PANE_ID", "arch-pane")
	seat, err := New(Opts{}).StatusDefaultSeat(repo)
	if err != nil || seat != "architect" {
		t.Fatalf("StatusDefaultSeat = %q, %v; want architect", seat, err)
	}
	var out bytes.Buffer
	if err := New(Opts{}).Status(repo, seat, &out); err != nil {
		t.Fatalf("Status architect: %v", err)
	}
	got := out.String()
	if !strings.HasPrefix(got, "anjir2 status for the architect seat\n") {
		t.Errorf("header missing:\n%s", got)
	}
	if !strings.Contains(got, "goal: guard D-42\n") || strings.Contains(got, "goal: finish T-136") {
		t.Errorf("architect handoff not read:\n%s", got)
	}
}

// TestStatusDefaultSeatFallsBackToManager: the manager pane, an unknown pane
// and an empty HERDR_PANE_ID give the manager; a repository with no ledger also
// gives the manager and no .anjir2 folder is created.
func TestStatusDefaultSeatFallsBackToManager(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	for _, pane := range []string{"mgr-pane", "p9:none", ""} {
		t.Setenv("HERDR_PANE_ID", pane)
		seat, err := New(Opts{}).StatusDefaultSeat(repo)
		if err != nil || seat != "manager" {
			t.Errorf("StatusDefaultSeat with HERDR_PANE_ID=%q = %q, %v; want manager", pane, seat, err)
		}
	}
	bare := t.TempDir()
	t.Setenv("HERDR_PANE_ID", "arch-pane")
	seat, err := New(Opts{}).StatusDefaultSeat(bare)
	if err != nil || seat != "manager" {
		t.Errorf("StatusDefaultSeat of a bare repo = %q, %v; want manager", seat, err)
	}
	if _, err := os.Stat(filepath.Join(bare, ".anjir2")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("StatusDefaultSeat left .anjir2: os.Stat err = %v, want ErrNotExist", err)
	}
}

// TestStatusDefaultSeatBrokenLedger: a ledger file that is no database is an
// error from the default lookup and from Status for either seat, with no view
// printed.
func TestStatusDefaultSeatBrokenLedger(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "ledger.db"), []byte("not a database\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HERDR_PANE_ID", "arch-pane")
	seat, err := New(Opts{}).StatusDefaultSeat(repo)
	if err == nil || !strings.Contains(err.Error(), "read ledger schema") || seat != "" {
		t.Fatalf("StatusDefaultSeat = %q, %v; want empty seat and read ledger schema", seat, err)
	}
	for _, s := range []string{"manager", "architect"} {
		var out bytes.Buffer
		if err := New(Opts{}).Status(repo, s, &out); err == nil || out.Len() != 0 {
			t.Errorf("Status(%s) on a broken ledger: err = %v, output %q; want error and no output", s, err, out.String())
		}
	}
}

// TestStatusManagerIsDefaultAndOtherSeatsRefused: the manager output is the
// same block as before; a seat that is not manager or architect is refused and
// writes nothing.
func TestStatusManagerIsDefaultAndOtherSeatsRefused(t *testing.T) {
	repo := fullSessionFixture(t)
	if !strings.HasPrefix(runStatus(t, repo), "anjir2 status for the manager seat\n") {
		t.Error("manager header missing")
	}
	var out bytes.Buffer
	if err := New(Opts{}).Status(repo, "code-writer", &out); err == nil || out.Len() != 0 {
		t.Errorf("code-writer: err = %v, output %q; want refusal and no output", err, out.String())
	}
}
