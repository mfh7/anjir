package loop

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// testManagerKey is the manager pane setting the observer tests use. The loop
// takes the key from its caller, so any name serves here.
const testManagerKey = "test.manager"

// TestInboxReportsFiled checks the inbox rule of report.Filed through the
// adapter: a worker report and a consumed worker report of this run count, a
// reviewer report counts only for the reviewer role, and a report filed before
// the run started (an older attempt) or a name that does not parse does not
// count.
func TestInboxReportsFiled(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "T-1")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	src := inboxReports{dir: dir}
	since := time.Unix(0, 1000)
	if src.Filed("T-1", "", since) {
		t.Fatal("Filed = true for an empty inbox")
	}
	write := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(folder, name), []byte("done"), 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}

	write("1.txt") // before the run's start
	if src.Filed("T-1", "", since) {
		t.Error("Filed = true for a report filed before the run started")
	}
	write("1000.txt") // at the run's start
	if !src.Filed("T-1", "", since) {
		t.Error("Filed = false for a report at the run's start")
	}
	if src.Filed("T-1", "reviewer", since) {
		t.Error("Filed = true for the reviewer with only a worker report")
	}

	write("1001.reviewer.txt")
	if !src.Filed("T-1", "reviewer", since) {
		t.Error("Filed = false for an unconsumed reviewer report")
	}
	if err := os.Rename(filepath.Join(folder, "1000.txt"), filepath.Join(folder, "1000.read")); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if !src.Filed("T-1", "", since) {
		t.Error("Filed = false for a consumed report")
	}
	if err := os.Rename(filepath.Join(folder, "1001.reviewer.txt"), filepath.Join(folder, "1001.reviewer.read")); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	// Only an old consumed report is left; it must not count.
	if err := os.Remove(filepath.Join(folder, "1000.read")); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	write("7.read")
	if src.Filed("T-1", "", since) {
		t.Error("Filed = true for a consumed report of an earlier run")
	}
	if !src.Filed("T-1", "reviewer", since) {
		t.Error("Filed = false for a consumed reviewer report")
	}

	// A gate log of a failing test command is not a report: the observer must
	// keep waiting for the agent's own report. A fresh inbox holds only the log.
	gateFolder := filepath.Join(dir, "T-gate")
	if err := os.MkdirAll(gateFolder, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(gateFolder, "gate-1000.log"), []byte("FAIL"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if src.Filed("T-gate", "", since) {
		t.Error("Filed = true for a gate log")
	}
	if src.Filed("T-gate", "reviewer", since) {
		t.Error("Filed = true for a gate log as a reviewer report")
	}

	write("not-a-report.txt")
	if src.Filed("T-1", "other", since) {
		t.Error("Filed = true for a name that does not parse as that role")
	}
	if src.Filed("T-missing", "", since) {
		t.Error("Filed = true for a task without an inbox folder")
	}
}

// TestEventPane checks the action line parser: the prefix, a separator, then
// the pane id.
func TestEventPane(t *testing.T) {
	for _, tc := range []struct {
		line   string
		prefix string
		pane   string
		ok     bool
	}{
		{"relaunch p1", watchdog.EventRelaunch, "p1", true},
		{"nudge: p2", watchdog.EventNudge, "p2", true},
		{"resume\tp3", watchdog.EventResume, "p3", true},
		{"switch-model p4", watchdog.EventSwitchModel, "p4", true},
		{"relaunched p1", watchdog.EventRelaunch, "", false},
		{"nudge", watchdog.EventNudge, "", false},
		{"manager-nudge", watchdog.EventNudge, "", false},
	} {
		pane, ok := eventPane(tc.line, tc.prefix)
		if pane != tc.pane || ok != tc.ok {
			t.Errorf("eventPane(%q, %q) = %q, %v, want %q, %v", tc.line, tc.prefix, pane, ok, tc.pane, tc.ok)
		}
	}
}

// TestNumberedOptions checks that only a clear 1, 2, ... list is parsed.
func TestNumberedOptions(t *testing.T) {
	if got := numberedOptions("1. yes\n2. no"); len(got) != 2 || got[0] != "yes" || got[1] != "no" {
		t.Errorf("options = %v, want yes and no", got)
	}
	if got := numberedOptions("1. only"); got != nil {
		t.Errorf("options = %v, want none for a single option", got)
	}
	if got := numberedOptions("1. yes\n3. no"); got != nil {
		t.Errorf("options = %v, want none for a gap", got)
	}
}

// TestLastLines checks that the dialog text keeps the last lines within the
// rune bound and keeps the tail of one overlong line.
func TestLastLines(t *testing.T) {
	if got := lastLines("a\n\nb\n", 10); got != "a\nb" {
		t.Errorf("lastLines = %q, want a\\nb", got)
	}
	if got := lastLines("first\nsecond\nthird", 12); got != "second\nthird" {
		t.Errorf("lastLines = %q, want second\\nthird", got)
	}
	long := strings.Repeat("x", 20)
	if got := lastLines(long, 5); got != "xxxxx" {
		t.Errorf("lastLines = %q, want the last 5 runes", got)
	}
}

// TestCountEvents checks that each action line counts for its own pane only.
func TestCountEvents(t *testing.T) {
	got := countEvents([]string{"relaunch p1", "nudge p1", "resume p2", "switch-model p2", "manager-nudge"})
	if got["p1"] != (watchdog.Counts{Relaunches: 1, Nudges: 1}) {
		t.Errorf("p1 = %+v", got["p1"])
	}
	if got["p2"] != (watchdog.Counts{Resumes: 1, ModelSwitches: 1}) {
		t.Errorf("p2 = %+v", got["p2"])
	}
	if len(got) != 2 {
		t.Errorf("counts = %v, want two panes", got)
	}
}

// stubPanes is a PaneSource with one fixed state.
type stubPanes struct{ state PaneState }

func (s stubPanes) State(context.Context, string) (PaneState, error)  { return s.state, nil }
func (s stubPanes) Tail(context.Context, string, int) (string, error) { return "", nil }

// TestLedgerAdapters checks the real adapters over a ledger: running runs,
// open tasks, watchdog event lines and the manager pane setting.
func TestLedgerAdapters(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	task, err := l.NewTask("watch", "one-shot", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	runID, err := l.StartRun(task, "code-writer", "pi", "m", "p1", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if err := l.AddEvent(task, "watchdog", "nudge p1"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	if err := l.AddEvent(task, "watchdog", "manager-nudge"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	if err := l.AddEvent(task, "dispatch", "not a watchdog line"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	if err := l.SetSetting(testManagerKey, "m1"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}

	infos, err := ledgerRuns{l: l}.RunningRuns()
	if err != nil {
		t.Fatalf("RunningRuns: %v", err)
	}
	if len(infos) != 1 || infos[0].RunID != runID || infos[0].Pane != "p1" || infos[0].Started.IsZero() {
		t.Fatalf("infos = %+v, want the running run", infos)
	}

	n, err := ledgerTasks{l: l}.OpenTasks()
	if err != nil || n != 1 {
		t.Fatalf("OpenTasks = %d, %v, want 1", n, err)
	}

	lines, err := ledgerEvents{l: l}.WatchdogEvents(task)
	if err != nil {
		t.Fatalf("WatchdogEvents: %v", err)
	}
	if len(lines) != 2 || lines[0] != "nudge p1" || lines[1] != "manager-nudge" {
		t.Fatalf("lines = %v, want the two watchdog lines only", lines)
	}

	managerLines, err := ledgerEvents{l: l}.ManagerEventsSince(time.Time{})
	if err != nil {
		t.Fatalf("ManagerEventsSince: %v", err)
	}
	if len(managerLines) != 1 || managerLines[0] != "manager-nudge" {
		t.Fatalf("manager lines = %v, want the manager nudge only", managerLines)
	}

	// The nudge time row c waits for: the pane must match exactly, so a nudge
	// of pane p10 never dates pane p1.
	events := ledgerEvents{l: l}
	at, ok, err := events.LastWatchdogAction(task, watchdog.EventNudge, "p1")
	if err != nil || !ok || at.IsZero() {
		t.Fatalf("LastWatchdogAction = %v, %v, %v; want the nudge time", at, ok, err)
	}
	if _, ok, err := events.LastWatchdogAction(task, watchdog.EventNudge, "p10"); err != nil || ok {
		t.Fatalf("LastWatchdogAction for p10 = %v, %v; want none", ok, err)
	}

	panes := stubPanes{state: PaneState{Exists: true, HasAgent: true, Status: "idle"}}
	st, configured, err := managerPane{l: l, panes: panes, key: testManagerKey}.State(context.Background())
	if err != nil || !configured || st.Status != "idle" {
		t.Fatalf("manager state = %+v, %v, %v, want the idle manager", st, configured, err)
	}
}

// TestManagerPaneUnconfigured checks that a ledger without the setting reports
// no manager pane and no error.
func TestManagerPaneUnconfigured(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	_, configured, err := managerPane{l: l, panes: stubPanes{}, key: testManagerKey}.State(context.Background())
	if err != nil || configured {
		t.Fatalf("configured = %v, err = %v, want false and nil", configured, err)
	}
}

// TestSystemClock checks that the real clock is not the zero time.
func TestSystemClock(t *testing.T) {
	if (SystemClock{}).Now().IsZero() {
		t.Fatal("SystemClock.Now is zero")
	}
}

// TestObserverRowAStartGrace drives the whole tick (observer, Evaluate, dry-run
// executor over the real ledger sources) across the flow's start window: a run
// whose pane shows no agent 5 seconds after its start is HEALTHY to the
// watchdog (the flow waits up to 90 seconds for the agent), so no relaunch row
// is written; the same run 100 seconds after its start writes the relaunch
// once. The bug this pins: the observer always set Launched, so row a fired on
// the first tick after a dispatch and burned the one relaunch on a healthy run.
func TestObserverRowAStartGrace(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	task, err := l.NewTask("watch", "one-shot", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if _, err := l.StartRun(task, "code-writer", "pi", "m", "p1", ""); err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	runs := ledgerRuns{l: l}
	infos, err := runs.RunningRuns()
	if err != nil {
		t.Fatalf("RunningRuns: %v", err)
	}
	if len(infos) != 1 {
		t.Fatalf("infos = %+v, want the running run", infos)
	}
	started := infos[0].Started

	// The pane exists but herdr has not detected the agent yet.
	panes := stubPanes{state: PaneState{Exists: true, HasAgent: false, Status: "unknown"}}
	clock := &loopClock{now: started.Add(5 * time.Second)}
	obs := NewObserver(runs, panes, inboxReports{dir: t.TempDir()}, ledgerTasks{l: l}, ledgerEvents{l: l}, nil, clock, 10*time.Minute).WithRoles("code-writer", "code-reviewer")
	exec := &Executor{
		Prompter: &fakePrompter{}, Sender: &fakeSender{}, Notify: &fakeNotifier{},
		Recorder: l, Manager: "m", DryRun: true,
	}

	// tick runs one full tick and returns the actions it executed.
	tick := func() []watchdog.Action {
		t.Helper()
		res, err := obs.Tick(context.Background())
		if err != nil {
			t.Fatalf("Tick: %v", err)
		}
		actions := watchdog.Evaluate(res.Input)
		if err := exec.Apply(context.Background(), actions); err != nil {
			t.Fatalf("Apply: %v", err)
		}
		return actions
	}
	relaunchRows := func() []string {
		t.Helper()
		lines, err := ledgerEvents{l: l}.WatchdogEvents(task)
		if err != nil {
			t.Fatalf("WatchdogEvents: %v", err)
		}
		var out []string
		for _, line := range lines {
			if strings.HasPrefix(line, watchdog.EventRelaunch+" ") {
				out = append(out, line)
			}
		}
		return out
	}

	// 5 seconds after the start: the run is inside the flow's start window.
	res, err := obs.Tick(context.Background())
	if err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if got := res.Runs[0].StartedAt; !got.Equal(started) {
		t.Fatalf("Run.StartedAt = %v, want the run's start %v", got, started)
	}
	if actions := tick(); len(actions) != 0 {
		t.Fatalf("actions 5s after the start = %+v, want none", actions)
	}
	if rows := relaunchRows(); len(rows) != 0 {
		t.Fatalf("relaunch rows 5s after the start = %v, want none", rows)
	}

	// 100 seconds after the start the pane still has no agent: row a acts.
	clock.set(started.Add(100 * time.Second))
	if actions := tick(); len(actions) != 1 || actions[0].Kind != "relaunch" {
		t.Fatalf("actions 100s after the start = %+v, want one relaunch", actions)
	}
	rows := relaunchRows()
	if len(rows) != 1 {
		t.Fatalf("relaunch rows 100s after the start = %v, want exactly one", rows)
	}
	if !strings.HasSuffix(rows[0], watchdog.DryRunMarker) {
		t.Fatalf("relaunch row = %q, want the dry-run marker", rows[0])
	}
}

// breakStart overwrites a run's started_at with text that is not RFC3339, the
// kind of row a hand-edited or very old ledger can hold. The ledger's own API
// only writes well-formed times, so the row is edited through SQLite.
func breakStart(t *testing.T, path string, runID int64) {
	t.Helper()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	defer raw.Close()
	if _, err := raw.Exec("UPDATE runs SET started_at = ? WHERE id = ?", "not-rfc3339", runID); err != nil {
		t.Fatalf("update started_at: %v", err)
	}
}

// TestLedgerRunsMalformedStart checks the adapter's rule for a started_at the
// ledger cannot parse: that run's start is unknown (zero) and the other running
// runs are still listed, in run id order. Before the fix the ledger's parse
// error aborted the whole call, so the watchdog saw no run at all.
func TestLedgerRunsMalformedStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "l.db")
	l, err := ledger.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	task, err := l.NewTask("watch", "one-shot", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	badID, err := l.StartRun(task, "code-writer", "pi", "m", "p1", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	goodID, err := l.StartRun(task, "code-reviewer", "pi", "m", "p2", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	breakStart(t, path, badID)

	infos, err := (ledgerRuns{l: l}).RunningRuns()
	if err != nil {
		t.Fatalf("RunningRuns: %v; a malformed start must leave the start unknown, not abort", err)
	}
	if len(infos) != 2 {
		t.Fatalf("infos = %+v, want both running runs", infos)
	}
	if infos[0].RunID != badID || !infos[0].Started.IsZero() {
		t.Fatalf("first info = %+v, want run %d with an unknown start", infos[0], badID)
	}
	if infos[1].RunID != goodID || infos[1].Started.IsZero() {
		t.Fatalf("second info = %+v, want run %d with its start", infos[1], goodID)
	}
}

// TestObserverMalformedStartKeepsOtherRuns drives a full tick over a ledger
// whose first running run has a started_at that does not parse: the tick must
// not fail, that run gets no row-a relaunch (its start is unknown, fail
// closed), and the other run is still watched and relaunched once its start
// window has passed.
func TestObserverMalformedStartKeepsOtherRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "l.db")
	l, err := ledger.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	task, err := l.NewTask("watch", "one-shot", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	badID, err := l.StartRun(task, "code-writer", "pi", "m", "p1", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	goodID, err := l.StartRun(task, "code-reviewer", "pi", "m", "p2", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	breakStart(t, path, badID)

	runs := ledgerRuns{l: l}
	infos, err := runs.RunningRuns()
	if err != nil {
		t.Fatalf("RunningRuns: %v", err)
	}
	if len(infos) != 2 || infos[1].RunID != goodID {
		t.Fatalf("infos = %+v, want the two running runs", infos)
	}
	goodStart := infos[1].Started

	// Both panes exist and show no agent yet; the clock is past the good run's
	// start window, so only that run may be relaunched.
	clock := &loopClock{now: goodStart.Add(2 * time.Minute)}
	obs := NewObserver(runs, stubPanes{state: PaneState{Exists: true, HasAgent: false, Status: "unknown"}}, inboxReports{dir: t.TempDir()}, ledgerTasks{l: l}, ledgerEvents{l: l}, nil, clock, 10*time.Minute).WithRoles("code-writer", "code-reviewer")
	exec := &Executor{
		Prompter: &fakePrompter{}, Sender: &fakeSender{}, Notify: &fakeNotifier{},
		Recorder: l, Manager: "m", DryRun: true,
	}

	res, err := obs.Tick(context.Background())
	if err != nil {
		t.Fatalf("Tick: %v; a malformed start must not abort the tick", err)
	}
	if len(res.Runs) != 2 {
		t.Fatalf("runs = %+v, want both runs observed", res.Runs)
	}
	if !res.Runs[0].StartedAt.IsZero() {
		t.Fatalf("run %d StartedAt = %v, want unknown", badID, res.Runs[0].StartedAt)
	}
	if got := res.Runs[1].StartedAt; !got.Equal(goodStart) {
		t.Fatalf("run %d StartedAt = %v, want %v", goodID, got, goodStart)
	}

	actions := watchdog.Evaluate(res.Input)
	if len(actions) != 1 || actions[0].Kind != "relaunch" || actions[0].RunID != goodID {
		t.Fatalf("actions = %+v, want one relaunch for run %d only", actions, goodID)
	}
	if err := exec.Apply(context.Background(), actions); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	lines, err := ledgerEvents{l: l}.WatchdogEvents(task)
	if err != nil {
		t.Fatalf("WatchdogEvents: %v", err)
	}
	var relaunches []string
	for _, line := range lines {
		if strings.HasPrefix(line, watchdog.EventRelaunch+" ") {
			relaunches = append(relaunches, line)
		}
	}
	if len(relaunches) != 1 || !strings.Contains(relaunches[0], " p2 ") {
		t.Fatalf("relaunch rows = %v, want exactly one for pane p2", relaunches)
	}
}

// TestLedgerRunsMarksTheRequestsWriterSeat: a run in the seat its task's
// request names is a writer run; the same role without that request is not,
// and the code-writer needs no request.
func TestLedgerRunsMarksTheRequestsWriterSeat(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	l, err := ledger.Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	with, _ := l.NewTask("docs", "reviewed", "b")
	without, _ := l.NewTask("other", "reviewed", "b")
	if err := l.SetTaskRequest(with, `{"Seat":"doc-writer"}`, "/w"); err != nil {
		t.Fatal(err)
	}
	for _, r := range [][2]string{{with, "doc-writer"}, {without, "doc-writer"}, {without, "code-writer"}} {
		if _, err := l.StartRun(r[0], r[1], "pi", "m", "p-"+r[0]+r[1], ""); err != nil {
			t.Fatal(err)
		}
	}
	infos, err := ledgerRuns{l: l}.RunningRuns()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, i := range infos {
		got[i.Task+"/"+i.Role] = i.Writer
	}
	if !got[with+"/doc-writer"] || got[without+"/doc-writer"] || got[without+"/code-writer"] {
		t.Errorf("Writer flags = %v", got)
	}
}
