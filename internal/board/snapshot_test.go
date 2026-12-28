package board

import (
	"bytes"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// task makes a ledger task with a creation time and, when finished is set, a
// finish time.
func task(id, status string, finished string) ledger.Task {
	t := ledger.Task{ID: id, Title: "title " + id, Tier: "one-shot", Status: status, CreatedAt: "2026-11-10T10:00:00Z"}
	if finished != "" {
		t.FinishedAt = sql.NullString{String: finished, Valid: true}
	}
	return t
}

// ids lists the task ids of a group in order.
func ids(s Snapshot, name string) []string {
	var out []string
	for _, g := range s.Groups {
		if g.Name != name {
			continue
		}
		for _, it := range g.Items {
			out = append(out, it.ID)
		}
	}
	return out
}

func eq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestGroupsAndOrder: stopped tasks go to NEEDS YOU, open, working and review to
// WORKING in id order (T-2 before T-10), queued is not shown.
func TestGroupsAndOrder(t *testing.T) {
	tasks := []ledger.Task{
		task("T-10", "working", ""),
		task("T-2", "review", ""),
		task("T-4", "stopped", "2026-11-10T10:30:00Z"),
		task("T-1", "open", ""),
		task("T-7", "queued", ""),
	}
	s := Build("/r", tasks, nil, nil)
	if got := ids(s, GroupNeeds); !eq(got, []string{"T-4"}) {
		t.Errorf("NEEDS YOU = %v, want [T-4]", got)
	}
	if got := ids(s, GroupWorking); !eq(got, []string{"T-1", "T-2", "T-10"}) {
		t.Errorf("WORKING = %v, want [T-1 T-2 T-10]", got)
	}
	for _, g := range s.Groups {
		for _, it := range g.Items {
			if it.ID == "T-7" {
				t.Errorf("queued task T-7 shown in %s", g.Name)
			}
		}
	}
}

// TestDoneLimitedToFiveMostRecent: DONE keeps the five most recently finished
// tasks, shown in id order.
func TestDoneLimitedToFiveMostRecent(t *testing.T) {
	var tasks []ledger.Task
	for i := 1; i <= 7; i++ {
		tasks = append(tasks, task(fmt.Sprintf("T-%d", i), "done",
			fmt.Sprintf("2026-11-10T11:%02d:00Z", i)))
	}
	s := Build("/r", tasks, nil, nil)
	if got := ids(s, GroupDone); !eq(got, []string{"T-3", "T-4", "T-5", "T-6", "T-7"}) {
		t.Errorf("DONE = %v, want the last five [T-3 T-4 T-5 T-6 T-7]", got)
	}
}

// TestDoneLimitIsFive: a sixth finished task drops the oldest one; exactly
// five stay (catches an off-by-one limit).
func TestDoneLimitIsFive(t *testing.T) {
	var tasks []ledger.Task
	for i := 1; i <= 6; i++ {
		tasks = append(tasks, task(fmt.Sprintf("T-%d", i), "done", fmt.Sprintf("2026-11-10T11:%02d:00Z", i)))
	}
	if got := ids(Build("/r", tasks, nil, nil), GroupDone); len(got) != 5 || got[0] != "T-2" {
		t.Errorf("DONE = %v, want five tasks starting at T-2", got)
	}
}

// TestDoneKeepsByFinishTimeNotId: the five kept are the latest to finish, which
// need not be the highest ids; a tie in finish time is broken by id.
func TestDoneKeepsByFinishTimeNotId(t *testing.T) {
	tasks := []ledger.Task{task("T-1", "done", "2026-11-10T12:00:00Z")}
	for i := 2; i <= 6; i++ {
		tasks = append(tasks, task(fmt.Sprintf("T-%d", i), "done", fmt.Sprintf("2026-11-10T11:%02d:00Z", i)))
	}
	if got := ids(Build("/r", tasks, nil, nil), GroupDone); !eq(got, []string{"T-1", "T-3", "T-4", "T-5", "T-6"}) {
		t.Errorf("DONE = %v, want the five latest to finish", got)
	}
	var tied []ledger.Task
	for i := 1; i <= 6; i++ {
		tied = append(tied, task(fmt.Sprintf("T-%d", i), "done", "2026-11-10T11:00:00Z"))
	}
	if got := ids(Build("/r", tied, nil, nil), GroupDone); !eq(got, []string{"T-2", "T-3", "T-4", "T-5", "T-6"}) {
		t.Errorf("tied finish times: DONE = %v, want the highest ids", got)
	}
}

// TestIDOrderIsNumeric: T-2 sorts before T-10.
func TestIDOrderIsNumeric(t *testing.T) {
	if IDCmp("T-2", "T-10") >= 0 || IDCmp("T-10", "T-2") <= 0 {
		t.Error("idCmp: T-2 must come before T-10")
	}
}

// TestWaitLine: a stopped task shows its last escalate line; without one, its
// run's reason; without either, "stopped".
func TestWaitLine(t *testing.T) {
	stopped := task("T-1", "stopped", "2026-11-10T10:30:00Z")
	reason := []ledger.Run{{Role: "code-writer", Status: "failed", Reason: sql.NullString{String: "test failed", Valid: true}}}
	escalate := []ledger.Event{
		{Kind: "test", Line: "go test: fail"},
		{Kind: "escalate", Line: "tests still fail after one fix"},
		{Kind: "report", Line: "I tried"},
	}
	if it := item(stopped, reason, escalate); it.Line != (Line{Kind: "escalate", Text: "[cause not set] tests still fail after one fix"}) {
		t.Errorf("escalate line = %+v", it.Line)
	}
	if it := item(stopped, reason, nil); it.Line != (Line{Kind: "stopped", Text: "[cause not set] test failed"}) {
		t.Errorf("reason line = %+v", it.Line)
	}
	if it := item(stopped, nil, nil); it.Line != (Line{Kind: "stopped", Text: "[cause not set] stopped"}) {
		t.Errorf("bare stopped line = %+v", it.Line)
	}
	// A run without a reason, and an escalate as the only event, both reach
	// their loops' first index.
	if it := item(stopped, []ledger.Run{{Role: "code-writer"}}, nil); it.Line != (Line{Kind: "stopped", Text: "[cause not set] stopped"}) {
		t.Errorf("run without reason: line = %+v", it.Line)
	}
	first := []ledger.Event{{Kind: "escalate", Line: "only event"}}
	if it := item(stopped, nil, first); it.Line != (Line{Kind: "escalate", Text: "[cause not set] only event"}) {
		t.Errorf("escalate as first event: line = %+v", it.Line)
	}
}

// TestItemTimes: the creation and finish times are read from the ledger text.
func TestItemTimes(t *testing.T) {
	tk := task("T-1", "done", "2026-11-10T10:30:00Z")
	it := item(tk, nil, nil)
	if !it.Created.Equal(time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("Created = %v, want 10:00 UTC", it.Created)
	}
	if !it.Finished.Equal(time.Date(2026, 11, 10, 10, 30, 0, 0, time.UTC)) {
		t.Errorf("Finished = %v, want 10:30 UTC", it.Finished)
	}
}

// TestIDCmpFallsBackToText: ids that are not T-n compare as text.
func TestIDCmpFallsBackToText(t *testing.T) {
	if IDCmp("A-1", "B-1") >= 0 || IDCmp("B-1", "A-1") <= 0 {
		t.Error("non-numeric ids must compare as text")
	}
}

// TestRunTextRunningAndFinished: a task shows the running run (seat, harness,
// model); a finished task shows its last run.
func TestRunTextRunningAndFinished(t *testing.T) {
	runs := []ledger.Run{
		{Role: "code-writer", Harness: "claude", Model: "sonnet", Status: "done"},
		{Role: "code-reviewer", Harness: "pi", Model: "qwen", Status: "running"},
	}
	if got := runText(runs); got != "code-reviewer pi / qwen" {
		t.Errorf("running runText = %q, want the running reviewer", got)
	}
	done := []ledger.Run{
		{Role: "code-writer", Harness: "claude", Model: "sonnet", Status: "done"},
		{Role: "code-reviewer", Harness: "pi", Model: "qwen", Status: "done"},
	}
	if got := runText(done); got != "code-reviewer pi / qwen" {
		t.Errorf("finished runText = %q, want the last run", got)
	}
	if got := runText(nil); got != "" {
		t.Errorf("no runs: runText = %q, want empty", got)
	}
}

// TestLatestLine: a working task's line is its newest event.
func TestLatestLine(t *testing.T) {
	events := []ledger.Event{{Kind: "tier", Line: "one-shot"}, {Kind: "test", Line: "go test: running"}}
	if got := latestLine(events); got != (Line{Kind: "test", Text: "go test: running"}) {
		t.Errorf("latestLine = %+v", got)
	}
	if got := latestLine(nil); got != (Line{}) {
		t.Errorf("no events: latestLine = %+v, want zero", got)
	}
}

// TestLatestLineSkipsTheReapLine: the reap watchdog line does not hide the
// event before it; another watchdog line is still shown, and only reap lines
// give the zero Line.
func TestLatestLineSkipsTheReapLine(t *testing.T) {
	escalate := ledger.Event{Kind: "escalate", Line: "worker timeout"}
	reapLine := ledger.Event{Kind: "watchdog", Line: "reap: stopped 1 process (pids 7); checked, no process of this task is left"}
	if got := latestLine([]ledger.Event{escalate, reapLine}); got != (Line{Kind: "escalate", Text: "worker timeout"}) {
		t.Errorf("latestLine with a reap line = %+v, want the escalate line", got)
	}
	watch := ledger.Event{Kind: "watchdog", Line: "warning: scratch dir not removed: boom"}
	if got := latestLine([]ledger.Event{escalate, reapLine, watch}); got != (Line{Kind: "watchdog", Text: watch.Line}) {
		t.Errorf("latestLine with another watchdog line = %+v, want it", got)
	}
	if got := latestLine([]ledger.Event{reapLine}); got != (Line{}) {
		t.Errorf("latestLine with only a reap line = %+v, want the zero Line", got)
	}
}

// TestBoardSkipsTheScratchLine: a watchdog scratch line is skipped by latestLine
// and routeOf, so the line before it and a routed stop stay; a flow warning
// still changes both.
func TestBoardSkipsTheScratchLine(t *testing.T) {
	escalate := ledger.Event{Kind: "escalate", Line: "worker timeout"}
	route := ledger.Event{Kind: kindRoute, Line: "D-7: continue after T-9"}
	scratchLine := ledger.Event{Kind: "watchdog", Line: "scratch: removed T-1 (1.0 KiB), left behind after the task was done"}
	if got := latestLine([]ledger.Event{escalate, scratchLine}); got != (Line{Kind: "escalate", Text: "worker timeout"}) {
		t.Errorf("latestLine with a scratch line = %+v, want the escalate line", got)
	}
	if got := latestLine([]ledger.Event{scratchLine}); got != (Line{}) {
		t.Errorf("latestLine with only a scratch line = %+v, want the zero Line", got)
	}
	if got := routeOf([]ledger.Event{route, scratchLine}); got != route.Line {
		t.Errorf("routeOf with a scratch line = %q, want %q", got, route.Line)
	}

	tasks := []ledger.Task{{ID: "T-1", Title: "A task", Tier: "one-shot", Status: "stopped"}}
	s := Build("/repo", tasks, nil, map[string][]ledger.Event{"T-1": {route, scratchLine}})
	var gotGroup, gotRoute string
	for _, g := range s.Groups {
		for _, it := range g.Items {
			if it.ID == "T-1" {
				gotGroup, gotRoute = g.Name, it.Route
			}
		}
	}
	if gotGroup != GroupWorking || gotRoute != route.Line {
		t.Errorf("routed stop after a scratch line = group %q route %q, want %q and %q", gotGroup, gotRoute, GroupWorking, route.Line)
	}

	warning := ledger.Event{Kind: "watchdog", Line: "warning: scratch dir not removed: boom"}
	if got := latestLine([]ledger.Event{escalate, scratchLine, warning}); got != (Line{Kind: "watchdog", Text: warning.Line}) {
		t.Errorf("latestLine with a flow warning = %+v, want the warning line", got)
	}
	if got := routeOf([]ledger.Event{route, scratchLine, warning}); got != "" {
		t.Errorf("routeOf with a flow warning = %q, want empty", got)
	}
}

// TestItemReadyLineSurvivesLaterEvent: a held ready task keeps its held ready
// line on Item.ReadyLine and its held land note when a later non-merge event
// follows, so the held evidence is durable and does not depend on the latest
// event of any kind.
func TestItemReadyLineSurvivesLaterEvent(t *testing.T) {
	const held = "ready: held b93adaf, continue lands it as a squash commit"
	tasks := []ledger.Task{task("T-7", "ready", "")}
	events := map[string][]ledger.Event{"T-7": {
		{ID: 1, Kind: "merge", Line: held},
		{ID: 2, Kind: "dispatch", Line: "apply: main moved"},
		{ID: 3, Kind: "report", Line: "later note"},
	}}
	s := Build("/r", tasks, nil, events)
	var it Item
	for _, g := range s.Groups {
		if g.Name != GroupReady {
			continue
		}
		for _, candidate := range g.Items {
			if candidate.ID == "T-7" {
				it = candidate
			}
		}
	}
	if it.ID == "" {
		t.Fatal("T-7 missing from READY")
	}
	if it.ReadyLine != held {
		t.Errorf("ReadyLine = %q, want the held line %q", it.ReadyLine, held)
	}
	if it.Line != (Line{Kind: "report", Text: "later note"}) {
		t.Errorf("Line = %+v, want the later non-merge event", it.Line)
	}
	land := stageNamed(it.Stages, "land")
	if land.State != StateWaiting || land.Note != NoteHeld {
		t.Errorf("land stage = %+v, want waiting with note %q", land, NoteHeld)
	}
}

// TestActivityOrderAndLimit: the feed merges all tasks' events oldest first
// (by event id) and keeps only the newest activityKeep.
func TestActivityOrderAndLimit(t *testing.T) {
	tasks := []ledger.Task{task("T-1", "working", ""), task("T-2", "working", "")}
	events := map[string][]ledger.Event{}
	var id int64
	for i := 0; i < activityKeep+10; i++ {
		id++
		task := "T-1"
		if i%2 == 1 {
			task = "T-2"
		}
		events[task] = append(events[task], ledger.Event{ID: id, Task: task, Kind: "report", Line: fmt.Sprint("line ", id)})
	}
	feed := activity(tasks, events)
	if len(feed) != activityKeep {
		t.Fatalf("feed length = %d, want %d", len(feed), activityKeep)
	}
	if feed[len(feed)-1].Line != fmt.Sprint("line ", activityKeep+10) {
		t.Errorf("last entry = %q, want the newest", feed[len(feed)-1].Line)
	}
	if feed[0].Line != "line 11" {
		t.Errorf("first entry = %q, want line 11 (oldest kept)", feed[0].Line)
	}
}

// TestLoadMissingLedger: no ledger is an empty board, and no ledger file or
// directory is created.
func TestLoadMissingLedger(t *testing.T) {
	repo := t.TempDir()
	s, err := Load(repo)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !s.Empty {
		t.Error("missing ledger: Empty = false, want true")
	}
	if _, err := os.Stat(filepath.Join(repo, ".anjir2")); err == nil {
		t.Error("Load created .anjir2")
	}
}

// TestLoadRealLedger: Load reads a ledger written by the ledger package.
func TestLoadRealLedger(t *testing.T) {
	repo := t.TempDir()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	id, _ := l.NewTask("add the board", "one-shot", "t/1-board")
	run, _ := l.StartRun(id, "code-writer", "pi", "qwen", "p1", "")
	l.AddEvent(id, "dispatch", "started")
	l.SetStatus(id, "working")
	_ = run
	id2, _ := l.NewTask("old change", "one-shot", "t/2-old")
	l.SetStatus(id2, "done")
	l.Close()

	s, err := Load(repo)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if s.Empty {
		t.Fatal("Empty = true for a ledger with tasks")
	}
	if got := ids(s, GroupWorking); !eq(got, []string{"T-1"}) {
		t.Errorf("WORKING = %v, want [T-1]", got)
	}
	if got := ids(s, GroupDone); !eq(got, []string{"T-2"}) {
		t.Errorf("DONE = %v, want [T-2]", got)
	}
	var working Item
	for _, g := range s.Groups {
		for _, it := range g.Items {
			if it.ID == "T-1" {
				working = it
			}
		}
	}
	if working.Run != "code-writer pi / qwen" || working.Line != (Line{Kind: "dispatch", Text: "started"}) {
		t.Errorf("T-1 = run %q, line %+v", working.Run, working.Line)
	}
}

// TestLoadEmptyLedgerIsEmpty: a ledger with no tasks is the empty board too.
func TestLoadEmptyLedgerIsEmpty(t *testing.T) {
	repo := t.TempDir()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	l.Close()
	s, err := Load(repo)
	if err != nil || !s.Empty {
		t.Errorf("Load = empty %v, err %v; want an empty board", s.Empty, err)
	}
}

// schemaV2 is a ledger at schema v2: diffstat on tasks, no actor on runs. A
// read-only board must read it without migrating the file.
const schemaV2 = `
CREATE TABLE tasks (
	id TEXT PRIMARY KEY,
	title TEXT NOT NULL,
	tier TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'open',
	branch TEXT NOT NULL,
	created_at TEXT NOT NULL,
	finished_at TEXT,
	diffstat TEXT
);
CREATE TABLE runs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	task TEXT NOT NULL,
	role TEXT NOT NULL,
	harness TEXT NOT NULL,
	model TEXT NOT NULL,
	pane TEXT NOT NULL,
	status TEXT NOT NULL,
	started_at TEXT NOT NULL,
	ended_at TEXT,
	reason TEXT
);
CREATE TABLE events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	task TEXT NOT NULL,
	time TEXT NOT NULL,
	kind TEXT NOT NULL,
	line TEXT NOT NULL
);
CREATE TABLE settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
INSERT INTO tasks (id, title, tier, status, branch, created_at) VALUES ('T-1', 'Old task', 'one-shot', 'working', 't/1-old', '2026-11-08T10:00:00Z');
INSERT INTO runs (task, role, harness, model, pane, status, started_at) VALUES ('T-1', 'code-writer', 'pi', 'glm', 'p1', 'running', '2026-11-08T10:00:00Z');
PRAGMA user_version=2;
`

// TestLoadOldSchemaLedgerWithoutActor: a v2 ledger (no actor column) loads
// read-only, shows its task and run, and is not migrated.
func TestLoadOldSchemaLedgerWithoutActor(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(repo, ".anjir2", "ledger.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schemaV2); err != nil {
		t.Fatalf("create v2 schema: %v", err)
	}
	db.Close()
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	s, err := Load(repo)
	if err != nil {
		t.Fatalf("Load on a v2 ledger: %v", err)
	}
	if s.Empty || !eq(ids(s, GroupWorking), []string{"T-1"}) {
		t.Fatalf("board = %+v, want T-1 in WORKING", s)
	}
	if got := s.Groups[1].Items[0].Run; got != "code-writer pi / glm" {
		t.Errorf("run text = %q, want code-writer pi / glm", got)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("Load changed the v2 ledger file")
	}
}

// TestReadyGroup: a ready task has its own group at index 2, after WORKING and
// before DONE, in id order. The idle rule stays today's: a ready task alone
// does not empty FlowLast.
func TestReadyGroup(t *testing.T) {
	tasks := []ledger.Task{
		task("T-3", "ready", ""),
		task("T-1", "working", ""),
		task("T-5", "ready", ""),
		task("T-2", "done", "2026-11-10T11:00:00Z"),
	}
	s := Build("/r", tasks, nil, nil)
	var names []string
	for _, g := range s.Groups {
		names = append(names, g.Name)
	}
	want := []string{GroupNeeds, GroupWorking, GroupReady, GroupDone, GroupClosed}
	if !eq(names, want) {
		t.Errorf("groups %v, want %v", names, want)
	}
	if got := ids(s, GroupReady); !eq(got, []string{"T-3", "T-5"}) {
		t.Errorf("READY ids %v, want [T-3 T-5]", got)
	}
	if got := ids(s, GroupWorking); !eq(got, []string{"T-1"}) {
		t.Errorf("WORKING ids %v, want [T-1]", got)
	}
	if got := flowIDs(s); len(got) != 0 {
		t.Errorf("FlowLast %v with a working task, want none", got)
	}

	only := Build("/r", []ledger.Task{
		task("T-2", "done", "2026-11-10T11:00:00Z"),
		task("T-3", "ready", ""),
	}, nil, nil)
	if got := flowIDs(only); !eq(got, []string{"T-2"}) {
		t.Errorf("FlowLast %v, want [T-2]: a ready task does not make the board idle", got)
	}
	if got := ids(only, GroupReady); !eq(got, []string{"T-3"}) {
		t.Errorf("READY ids %v, want [T-3]", got)
	}
}
