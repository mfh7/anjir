package app_test

import (
	"bytes"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// handNoticeRepo is readyRepo with the manager pane set to managerPane, and an
// App whose stderr is the test's buffer.
func handNoticeRepo(t *testing.T, managerPane string) (*app.App, *ledger.Ledger, string, *bytes.Buffer) {
	t.Helper()
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	a := app.New(app.Opts{})
	if _, err := a.Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := a.Set(repo, "watchdog", "off"); err != nil {
		t.Fatalf("Set watchdog: %v", err)
	}
	commitAll(t, repo, "config")
	l := openLedger(t, repo)
	if managerPane != "" {
		if err := l.SetSetting("manager.pane", managerPane); err != nil {
			t.Fatalf("SetSetting: %v", err)
		}
	}
	var stderr bytes.Buffer
	return app.New(app.Opts{Stderr: &stderr, SkipOverrideGuard: true}), l, repo, &stderr
}

// queued returns the messages waiting for pane.
func queued(t *testing.T, l *ledger.Ledger, pane string) []ledger.PaneMessage {
	t.Helper()
	msgs, err := l.PendingPaneMessages(pane)
	if err != nil {
		t.Fatalf("PendingPaneMessages: %v", err)
	}
	return msgs
}

// TestHandNoticeWriterReport: a hand writer's report queues one notice for the
// manager pane that names the next step.
func TestHandNoticeWriterReport(t *testing.T) {
	a, l, repo, _ := handNoticeRepo(t, "pane-manager")
	id := handTaskIn(t, l, "stopped")
	run, err := l.StartHandRun(id, "code-writer", "pi", "m1", "pane-hand", "")
	if err != nil {
		t.Fatalf("StartHandRun: %v", err)
	}
	if err := a.Report(repo, id, "work is done\nverify: the project test command"); err != nil {
		t.Fatalf("Report: %v", err)
	}
	msgs := queued(t, l, "pane-manager")
	if len(msgs) != 1 {
		t.Fatalf("queued = %+v, want one row", msgs)
	}
	want := "anjir2: " + id + " hand code-writer reported: work is done. Next: anjir2 continue " + id
	if msgs[0].Text != want || msgs[0].Seat != "manager" {
		t.Fatalf("row = %+v, want %q from the manager seat", msgs[0], want)
	}
	runs, err := l.Runs(id)
	if err != nil || len(runs) != 1 || runs[0].ID != run || runs[0].Status != "done" {
		t.Fatalf("runs = %+v, %v, want the hand run ended done", runs, err)
	}
}

// TestHandNoticeReviewerReport: a hand reviewer's report queues one notice that
// points at the details.
func TestHandNoticeReviewerReport(t *testing.T) {
	a, l, repo, _ := handNoticeRepo(t, "pane-manager")
	id := handTaskIn(t, l, "stopped")
	if _, err := l.StartHandRun(id, "code-reviewer", "pi", "m1", "pane-hand", ""); err != nil {
		t.Fatalf("StartHandRun: %v", err)
	}
	if err := a.ReportWithRole(repo, id, "reviewer", "the code looks right"); err != nil {
		t.Fatalf("ReportWithRole: %v", err)
	}
	msgs := queued(t, l, "pane-manager")
	if len(msgs) != 1 {
		t.Fatalf("queued = %+v, want one row", msgs)
	}
	want := "anjir2: " + id + " hand code-reviewer reported: the code looks right. Details: anjir2 show " + id
	if msgs[0].Text != want {
		t.Fatalf("text = %q, want %q", msgs[0].Text, want)
	}
}

// TestHandNoticeFlowReportQueuesNothing: a report for a flow run ends no hand
// run, so it queues nothing.
func TestHandNoticeFlowReportQueuesNothing(t *testing.T) {
	a, l, repo, _ := handNoticeRepo(t, "pane-manager")
	id := handTaskIn(t, l, "stopped")
	if _, err := l.StartRun(id, "worker", "pi", "m1", "pane-flow", ""); err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if err := a.Report(repo, id, "the work is done"); err != nil {
		t.Fatalf("Report: %v", err)
	}
	if msgs := queued(t, l, "pane-manager"); len(msgs) != 0 {
		t.Fatalf("queued = %+v, want nothing", msgs)
	}
}

// TestHandNoticeNoManagerPane: no manager pane set queues nothing and the
// report still succeeds.
func TestHandNoticeNoManagerPane(t *testing.T) {
	a, l, repo, _ := handNoticeRepo(t, "")
	id := handTaskIn(t, l, "stopped")
	if _, err := l.StartHandRun(id, "code-writer", "pi", "m1", "pane-hand", ""); err != nil {
		t.Fatalf("StartHandRun: %v", err)
	}
	if err := a.Report(repo, id, "the work is done"); err != nil {
		t.Fatalf("Report: %v", err)
	}
	if msgs := queued(t, l, ""); len(msgs) != 0 {
		t.Fatalf("queued = %+v, want nothing", msgs)
	}
}

// TestHandNoticeEnqueueFailure: a queue that cannot take the row is one line on
// stderr, and the report still succeeds.
func TestHandNoticeEnqueueFailure(t *testing.T) {
	a, l, repo, stderr := handNoticeRepo(t, "pane-manager")
	id := handTaskIn(t, l, "stopped")
	if _, err := l.StartHandRun(id, "code-writer", "pi", "m1", "pane-hand", ""); err != nil {
		t.Fatalf("StartHandRun: %v", err)
	}
	dropPaneQueue(t, repo)
	if err := a.Report(repo, id, "the work is done"); err != nil {
		t.Fatalf("Report must succeed without the notice: %v", err)
	}
	if got := stderr.String(); !strings.Contains(got, "report: manager notice not queued: ") {
		t.Fatalf("stderr = %q, want the notice line", got)
	}
}

// dropPaneQueue removes the queue table, so the next enqueue fails while the
// settings stay readable.
func dropPaneQueue(t *testing.T, repo string) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("DROP TABLE pane_queue"); err != nil {
		t.Fatalf("DROP TABLE pane_queue: %v", err)
	}
}

// TestHandNoticeFirstLineCut: the notice keeps 120 runes of a long first line and
// marks the cut.
func TestHandNoticeFirstLineCut(t *testing.T) {
	a, l, repo, _ := handNoticeRepo(t, "pane-manager")
	id := handTaskIn(t, l, "stopped")
	if _, err := l.StartHandRun(id, "code-writer", "pi", "m1", "pane-hand", ""); err != nil {
		t.Fatalf("StartHandRun: %v", err)
	}
	long := strings.Repeat("é", 200)
	if err := a.Report(repo, id, long); err != nil {
		t.Fatalf("Report: %v", err)
	}
	msgs := queued(t, l, "pane-manager")
	if len(msgs) != 1 {
		t.Fatalf("queued = %+v, want one row", msgs)
	}
	want := "anjir2: " + id + " hand code-writer reported: " + strings.Repeat("é", 120) + "…" +
		". Next: anjir2 continue " + id
	if msgs[0].Text != want {
		t.Fatalf("text = %q, want %q", msgs[0].Text, want)
	}
}

// TestHandNoticeFirstNonEmptyLine: blank lines before the text do not make the
// notice empty.
func TestHandNoticeFirstNonEmptyLine(t *testing.T) {
	a, l, repo, _ := handNoticeRepo(t, "pane-manager")
	id := handTaskIn(t, l, "stopped")
	if _, err := l.StartHandRun(id, "code-writer", "pi", "m1", "pane-hand", ""); err != nil {
		t.Fatalf("StartHandRun: %v", err)
	}
	if err := a.Report(repo, id, "\n   \n  the work is done  \nmore"); err != nil {
		t.Fatalf("Report: %v", err)
	}
	msgs := queued(t, l, "pane-manager")
	if len(msgs) != 1 {
		t.Fatalf("queued = %+v, want one row", msgs)
	}
	if !strings.Contains(msgs[0].Text, "reported: the work is done. ") {
		t.Fatalf("text = %q, want the first non-empty line", msgs[0].Text)
	}
}

// TestHandNoticeSecondReportQueuesNothing: once the hand run is done, a later
// report finds no running hand run and queues nothing.
func TestHandNoticeSecondReportQueuesNothing(t *testing.T) {
	a, l, repo, _ := handNoticeRepo(t, "pane-manager")
	id := handTaskIn(t, l, "stopped")
	if _, err := l.StartHandRun(id, "code-writer", "pi", "m1", "pane-hand", ""); err != nil {
		t.Fatalf("StartHandRun: %v", err)
	}
	if err := a.Report(repo, id, "the work is done"); err != nil {
		t.Fatalf("first Report: %v", err)
	}
	if err := a.Report(repo, id, "the work is done, again"); err != nil {
		t.Fatalf("second Report: %v", err)
	}
	if msgs := queued(t, l, "pane-manager"); len(msgs) != 1 {
		t.Fatalf("queued = %+v, want one row for the two reports", msgs)
	}
}
