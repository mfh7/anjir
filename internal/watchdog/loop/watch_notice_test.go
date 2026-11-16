package loop

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// noticeLedger serves fixed tasks and escalate lines over a real ledger, which
// still holds the settings, so a test controls finished_at without the clock.
type noticeLedger struct {
	*ledger.Ledger
	tasks  []ledger.Task
	lines  map[string]string
	lastEr error
}

func (n *noticeLedger) Tasks() ([]ledger.Task, error) { return n.tasks, nil }

func (n *noticeLedger) LastEvent(task, kind string) (string, bool, error) {
	if n.lastEr != nil {
		return "", false, n.lastEr
	}
	line, ok := n.lines[task+"/"+kind]
	return line, ok, nil
}

func noticeTask(id, status, finished string) ledger.Task {
	return ledger.Task{ID: id, Status: status, FinishedAt: sql.NullString{String: finished, Valid: finished != ""}}
}

// noticeFixture is the finished-task fixture with its task source replaced.
func noticeFixture(t *testing.T, nl *noticeLedger) *finFixture {
	t.Helper()
	f := newFinFixture(t)
	nl.Ledger = f.l
	f.obs = NewObserver(ledgerRuns{l: f.l}, herdrPanes{}, inboxReports{dir: t.TempDir()}, ledgerTasks{l: nl}, ledgerEvents{l: f.l}, finManager{}, f.clock, 10*time.Minute).WithRoles("code-writer", "code-reviewer")
	return f
}

// TestNewestFinishedByTimeLowerNumberLater: T-352 stopped after T-353 was done
// and nudged; the row names T-352 once.
func TestNewestFinishedByTimeLowerNumberLater(t *testing.T) {
	nl := &noticeLedger{
		tasks: []ledger.Task{
			noticeTask("T-353", "done", "2026-11-16T02:47:00Z"),
			noticeTask("T-352", "stopped", "2026-11-16T03:00:00Z"),
		},
		lines: map[string]string{"T-352/escalate": "stalled twice; worktree kept at /x"},
	}
	f := noticeFixture(t, nl)
	if err := f.l.SetSetting(managerNudgedAfterKey, "T-353"); err != nil {
		t.Fatal(err)
	}
	got, err := ledgerTasks{l: nl}.Finished()
	if err != nil || got.Newest != (FinishedTask{ID: "T-352", Status: "stopped", Reason: "stalled twice"}) {
		t.Fatalf("Finished = %+v, %v; want T-352 stopped with its cut reason", got, err)
	}

	prompter := &fakePrompter{}
	exec := &Executor{Prompter: prompter, Sender: &fakeSender{}, Notify: &fakeNotifier{}, Recorder: f.l, Settings: f.l, Manager: "mgr"}
	finLoop(t, f.obs, exec)
	for _, m := range []time.Duration{2, 4, 6} {
		f.clock.now = f.start.Add(m * time.Minute)
		finLoop(t, f.obs, exec)
	}
	if len(prompter.prompts) != 1 || !strings.Contains(prompter.prompts[0].text, "T-352 stopped: stalled twice;") {
		t.Fatalf("prompts = %+v, want one nudge naming T-352 as stopped", prompter.prompts)
	}
}

// TestNewestFinishedTimedBeforeUntimed: an equal finished_at ranks by the
// higher task number; a parseable finished_at ranks above a missing or
// unparseable one; two without a time rank by number.
func TestNewestFinishedTimedBeforeUntimed(t *testing.T) {
	cases := map[string]struct {
		tasks []ledger.Task
		want  string
	}{
		"equal":        {[]ledger.Task{noticeTask("T-9", "done", "2026-11-16T02:00:00Z"), noticeTask("T-10", "stopped", "2026-11-16T02:00:00Z")}, "T-10"},
		"missing":      {[]ledger.Task{noticeTask("T-10", "done", ""), noticeTask("T-9", "done", "2026-11-16T02:00:00Z")}, "T-9"},
		"unparseable":  {[]ledger.Task{noticeTask("T-9", "done", "2026-11-16T02:00:00Z"), noticeTask("T-10", "closed", "yesterday")}, "T-9"},
		"both missing": {[]ledger.Task{noticeTask("T-9", "done", ""), noticeTask("T-10", "closed", "yesterday")}, "T-10"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := ledgerTasks{l: &noticeLedger{tasks: c.tasks}}.Finished()
			if err != nil || got.Newest.ID != c.want {
				t.Fatalf("Finished = %+v, %v; want %s", got, err, c.want)
			}
		})
	}
}

// TestFinishedRankingMixedTimesTotal: a task with a time ranks above one
// without, whatever the input order, so the ranking has no cycle.
func TestFinishedRankingMixedTimesTotal(t *testing.T) {
	t1 := noticeTask("T-1", "stopped", "2026-11-16T10:00:00Z")
	t2 := noticeTask("T-2", "stopped", "")
	t3 := noticeTask("T-3", "stopped", "2026-11-16T09:00:00Z")
	orders := [][]ledger.Task{{t1, t2, t3}, {t1, t3, t2}, {t2, t1, t3}, {t2, t3, t1}, {t3, t1, t2}, {t3, t2, t1}}
	for i, tasks := range orders {
		got, err := ledgerTasks{l: &noticeLedger{tasks: tasks}}.Finished()
		if err != nil || got.Newest.ID != "T-1" {
			t.Fatalf("order %d: newest = %+v, %v; want T-1", i, got.Newest, err)
		}
		var ids []string
		for _, s := range got.Stopped {
			ids = append(ids, s.ID)
		}
		if strings.Join(ids, ",") != "T-1,T-3,T-2" {
			t.Fatalf("order %d: stopped = %v, want T-1,T-3,T-2", i, ids)
		}
	}
}

// TestStopReasonCut: the worktree suffix goes, and a long line keeps 120 runes.
func TestStopReasonCut(t *testing.T) {
	if got := stopReason("blocking after the hand writer; worktree kept at /x"); got != "blocking after the hand writer" {
		t.Errorf("stopReason = %q", got)
	}
	if got := stopReason(strings.Repeat("é", 300)); len([]rune(got)) != 120 {
		t.Errorf("long line: %d runes, want 120", len([]rune(got)))
	}
}

// TestFinishedReadErrorNoRowFNudge: a failed escalate read gives a warning and
// no row (f) nudge, even long after the idle bound.
func TestFinishedReadErrorNoRowFNudge(t *testing.T) {
	nl := &noticeLedger{
		tasks:  []ledger.Task{noticeTask("T-2", "stopped", "2026-11-16T02:00:00Z")},
		lastEr: errors.New("events down"),
	}
	f := noticeFixture(t, nl)
	prompter := &fakePrompter{}
	exec := &Executor{Prompter: prompter, Sender: &fakeSender{}, Notify: &fakeNotifier{}, Recorder: f.l, Settings: f.l, Manager: "mgr"}
	finLoop(t, f.obs, exec)
	f.clock.now = f.start.Add(11 * time.Minute)
	res, err := f.obs.Tick(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) == 0 || res.Input.NewestFinished != "" {
		t.Fatalf("warnings = %v, NewestFinished = %q; want a warning and none", res.Warnings, res.Input.NewestFinished)
	}
	finLoop(t, f.obs, exec)
	if len(prompter.prompts) != 0 {
		t.Fatalf("prompts = %+v, want none", prompter.prompts)
	}
}
