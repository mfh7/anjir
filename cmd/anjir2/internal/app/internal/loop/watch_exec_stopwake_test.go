package loop

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop/internal/seat"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// wakeRecorder is a timed EventRecorder: each AddEvent takes the next time
// from times, else rowTime; addErrAt fails that 1-based AddEvent call.
type wakeRecorder struct {
	events    []ledger.Event
	times     []time.Time
	rowTime   time.Time
	eventsErr error
	addErrAt  int
	adds      int
}

func (r *wakeRecorder) AddEvent(task, kind, line string) error {
	r.adds++
	if r.adds == r.addErrAt {
		return errors.New("add event failed")
	}
	t := r.rowTime
	if len(r.times) > 0 {
		t, r.times = r.times[0], r.times[1:]
	}
	r.events = append(r.events, ledger.Event{ID: int64(len(r.events) + 1), Task: task, Time: t.UTC().Format(time.RFC3339), Kind: kind, Line: line})
	return nil
}

func (r *wakeRecorder) LastEvent(task, kind string) (string, bool, error) {
	for i := len(r.events) - 1; i >= 0; i-- {
		if r.events[i].Task == task && r.events[i].Kind == kind {
			return r.events[i].Line, true, nil
		}
	}
	return "", false, nil
}

func (r *wakeRecorder) EventLines(kind, prefix string) ([]string, error) {
	var out []string
	for _, ev := range r.events {
		if ev.Kind == kind && strings.HasPrefix(ev.Line, prefix) {
			out = append(out, ev.Line)
		}
	}
	return out, nil
}

func (r *wakeRecorder) Events(task string) ([]ledger.Event, error) {
	if r.eventsErr != nil {
		return nil, r.eventsErr
	}
	var out []ledger.Event
	for _, ev := range r.events {
		if ev.Task == task {
			out = append(out, ev)
		}
	}
	return out, nil
}

// wakeSettings is the wake mark and manager.pane store with switchable errors.
type wakeSettings struct {
	vals    map[string]string
	setErr  error
	readErr error
}

func (s *wakeSettings) Setting(key string) (string, bool, error) {
	if s.readErr != nil {
		return "", false, s.readErr
	}
	v, ok := s.vals[key]
	return v, ok, nil
}

func (s *wakeSettings) SetSetting(key, value string) error {
	if s.setErr != nil {
		return s.setErr
	}
	if s.vals == nil {
		s.vals = map[string]string{}
	}
	s.vals[key] = value
	return nil
}

// newWakeExec builds an executor whose manager pane is m1 in its settings.
func newWakeExec(rec *wakeRecorder, set *wakeSettings, prompt *fakePrompter, notify *fakeNotifier) *Executor {
	if set.vals == nil {
		set.vals = map[string]string{}
	}
	set.vals["manager.pane"] = "m1"
	return &Executor{
		Prompter: prompt, Sender: &fakeSender{}, Notify: notify,
		Recorder: rec, Settings: set, Seats: set, Manager: "m1",
	}
}

// truncatedWakeRow is the row withMarkers stores: the wake line cut to 200
// runes, and 190 runes plus the dry-run marker in dry-run mode.
func truncatedWakeRow(pane string, dryRun bool) string {
	marker := ""
	if dryRun {
		marker = watchdog.DryRunMarker
	}
	row := string([]rune("manager-wake " + pane + " " + watchdog.ManagerWakeText)[:200-len([]rune(marker))])
	return row + marker
}

// TestExecuteStopWakeRowAndMark pins the writer side of the STOPWAKE row
// contract the observer's wakeRows and parseWakeMark read: the record-first
// row before the Prompt, the accepted attempt, the failed sibling and the
// mark fallbacks, the dry-run row and the pane refusals.
func TestExecuteStopWakeRowAndMark(t *testing.T) {
	period := time.Date(2026, 12, 20, 10, 0, 0, 700_000_000, time.UTC)
	rowT := time.Date(2026, 12, 20, 10, 20, 0, 0, time.UTC)
	failT := time.Date(2026, 12, 20, 10, 25, 5, 0, time.UTC)
	action := watchdog.Action{Kind: "wake", Text: watchdog.ManagerWakeText, Reason: "manager idle with active tickets, no TERHALANG report", WakePeriod: period}
	periodField := period.UTC().Truncate(time.Second).Format(time.RFC3339)

	t.Run("accept", func(t *testing.T) {
		rec, set, prompt := &wakeRecorder{rowTime: rowT}, &wakeSettings{}, &fakePrompter{}
		prompt.onCall = func() {
			if len(rec.events) != 1 || rec.events[0].Line != truncatedWakeRow("m1", false) {
				t.Errorf("events at Prompt = %+v, want the wake row recorded first", rec.events)
			}
		}
		if err := newWakeExec(rec, set, prompt, &fakeNotifier{}).Execute(context.Background(), action); err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if len(rec.events) != 1 || rec.events[0].Kind != "watchdog" || rec.events[0].Line != truncatedWakeRow("m1", false) {
			t.Errorf("events = %+v, want the one truncated wake row", rec.events)
		}
		if len(prompt.prompts) != 1 || prompt.prompts[0].pane != "m1" || prompt.prompts[0].text != watchdog.ManagerWakeText {
			t.Errorf("prompts = %+v, want the full wake text to m1", prompt.prompts)
		}
		wantMark := periodField + "|1|" + rowT.Format(time.RFC3339) + "|"
		if got := set.vals[managerWokenSinceKey]; got != wantMark {
			t.Errorf("mark = %q, want %q (whole-second ledger row time)", got, wantMark)
		}
		if a, last, ok := parseWakeMark(set.vals[managerWokenSinceKey], period); !ok || a != 1 || !last.Equal(rowT) {
			t.Errorf("parseWakeMark = %d, %v, %v; want 1, %v, true (the subsecond period still matches)", a, last, ok, rowT)
		}
	})

	t.Run("prompt failure keeps attempts and stores the failure row time", func(t *testing.T) {
		rec, prior := &wakeRecorder{times: []time.Time{rowT, failT}}, time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
		set := &wakeSettings{vals: map[string]string{managerWokenSinceKey: periodField + "|1|" + prior.Format(time.RFC3339) + "|"}}
		if err := newWakeExec(rec, set, &fakePrompter{fail: true}, &fakeNotifier{}).Execute(context.Background(), action); err == nil {
			t.Fatal("Execute = nil, want the prompt error")
		}
		if len(rec.events) != 2 || rec.events[1].Line != "manager-wake-failed m1: prompt failed" {
			t.Errorf("events = %+v, want the wake row and its failure sibling", rec.events)
		}
		if got, want := set.vals[managerWokenSinceKey], periodField+"|1|"+failT.Format(time.RFC3339)+"|"; got != want {
			t.Errorf("mark = %q, want %q (attempts unchanged, last wake row at the failure row)", got, want)
		}
		if a, last, err := wakeRows(rec.events); err != nil || a != 0 || !last.Equal(failT) {
			t.Errorf("wakeRows = %d, %v, %v; want the pair matched (0 spent) and paced at the failure row", a, last, err)
		}
	})

	t.Run("sibling insert failure skips the mark", func(t *testing.T) {
		rec, set := &wakeRecorder{rowTime: rowT, addErrAt: 2}, &wakeSettings{}
		if err := newWakeExec(rec, set, &fakePrompter{fail: true}, &fakeNotifier{}).Execute(context.Background(), action); err == nil || err.Error() != "add event failed" {
			t.Fatalf("Execute = %v, want the sibling insert error", err)
		}
		if len(rec.events) != 1 || set.vals[managerWokenSinceKey] != "" {
			t.Fatalf("events = %d, mark = %q; want the wake row alone and no mark", len(rec.events), set.vals[managerWokenSinceKey])
		}
		if a, last, rerr := wakeRows(rec.events); rerr != nil || a != 1 || !last.Equal(rowT) {
			t.Errorf("wakeRows = %d, %v, %v; want the unmatched provisional row counted (1)", a, last, rerr)
		}
	})

	t.Run("best-effort mark store leaves the row recount", func(t *testing.T) {
		rec, set, prompt := &wakeRecorder{rowTime: rowT}, &wakeSettings{vals: map[string]string{}, setErr: errors.New("store failed")}, &fakePrompter{}
		if err := newWakeExec(rec, set, prompt, &fakeNotifier{}).Execute(context.Background(), action); err != nil {
			t.Fatalf("Execute = %v, want nil: a lost mark store is best-effort", err)
		}
		if len(rec.events) != 1 || len(prompt.prompts) != 1 || set.vals[managerWokenSinceKey] != "" {
			t.Fatalf("events = %d, prompts = %d, mark = %q; want 1, 1 and no stored mark", len(rec.events), len(prompt.prompts), set.vals[managerWokenSinceKey])
		}
		if a, last, err := wakeRows(rec.events); err != nil || a != 1 || !last.Equal(rowT) {
			t.Errorf("wakeRows = %d, %v, %v; want the unmatched provisional row counted (1) at its row time", a, last, err)
		}
	})

	t.Run("dry run", func(t *testing.T) {
		rec, set, prompt := &wakeRecorder{rowTime: rowT}, &wakeSettings{}, &fakePrompter{}
		exec := newWakeExec(rec, set, prompt, &fakeNotifier{})
		exec.DryRun = true
		if err := exec.Execute(context.Background(), action); err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if len(prompt.prompts) != 0 || len(rec.events) != 1 || rec.events[0].Line != truncatedWakeRow("m1", true) {
			t.Errorf("prompts = %+v, events = %+v; want no prompt and the one dry-run marked row", prompt.prompts, rec.events)
		}
		if got, want := set.vals[managerWokenSinceKey], periodField+"|1|"+rowT.Format(time.RFC3339)+"|"; got != want {
			t.Errorf("mark = %q, want %q (the dry-run attempt is spent)", got, want)
		}
	})

	t.Run("no manager pane writes nothing", func(t *testing.T) {
		rec, prompt := &wakeRecorder{rowTime: rowT}, &fakePrompter{}
		exec := &Executor{Prompter: prompt, Sender: &fakeSender{}, Notify: &fakeNotifier{}, Recorder: rec, Seats: seatMap{"manager.pane": ""}}
		if err := exec.Execute(context.Background(), action); err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if len(rec.events) != 0 || len(prompt.prompts) != 0 {
			t.Errorf("events = %d, prompts = %d; want none", len(rec.events), len(prompt.prompts))
		}
	})

	t.Run("architect pane refused with the warning", func(t *testing.T) {
		rec, prompt, warnings := &wakeRecorder{rowTime: rowT}, &fakePrompter{}, []string(nil)
		exec := &Executor{
			Prompter: prompt, Sender: &fakeSender{}, Notify: &fakeNotifier{}, Recorder: rec,
			Seats: seatMap{"manager.pane": "m1", "architect.pane": "m1"},
			Warn:  func(s string) { warnings = append(warnings, s) },
		}
		if err := exec.Execute(context.Background(), action); err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if len(rec.events) != 0 || len(prompt.prompts) != 0 {
			t.Errorf("events = %d, prompts = %d; want none", len(rec.events), len(prompt.prompts))
		}
		if len(warnings) != 1 || warnings[0] != "manager nudge refused: manager.pane m1 is the architect pane" {
			t.Errorf("warnings = %v, want the reused nudge refusal warning", warnings)
		}
	})
}

// TestExecuteStopWakeQueuedAttempt proves the drain of an accepted (queued)
// wake is an ordinary line: the Prompt call itself enqueued the line and spent
// the attempt, and the later delivery writes no row and moves no mark.
func TestExecuteStopWakeQueuedAttempt(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	if err := l.SetSetting("manager.pane", "p-manager"); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 20, 11, 0, 0, 0, time.UTC)
	period := time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Second)
	action := watchdog.Action{Kind: "wake", Text: watchdog.ManagerWakeText, Reason: "manager idle with active tickets, no TERHALANG report", WakePeriod: period}
	// herdr.Owned.Prompt answers a busy input line by queueing and returning nil.
	prompt := &fakePrompter{onCall: func() {
		if err := l.EnqueuePaneMessage("p-manager", "manager", watchdog.ManagerWakeText, now); err != nil {
			t.Fatalf("enqueue: %v", err)
		}
	}}
	exec := &Executor{Prompter: prompt, Sender: &fakeSender{}, Notify: &fakeNotifier{}, Recorder: l, Settings: l, Seats: l, Manager: "p-manager"}
	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	markBefore, _, err := l.Setting(managerWokenSinceKey)
	if err != nil || len(prompt.prompts) != 1 || !strings.HasPrefix(markBefore, period.Format(time.RFC3339)+"|1|") {
		t.Fatalf("prompts = %+v, mark = %q, %v; want one accepted prompt and one spent attempt", prompt.prompts, markBefore, err)
	}
	if n, err := l.PendingPaneCount("p-manager"); err != nil || n != 1 {
		t.Fatalf("pending = %d, %v; want the one line the Prompt call queued", n, err)
	}
	clock := &jobClock{now: now}
	obs := NewObserver(modelRuns{}, nil, nil, jobTasks{}, jobEvents{}, jobManager{pane: "p-manager"}, clock, 10*time.Minute)
	obs.seats = seat.New(seat.Config{
		Panes:    &fakeSeatPanes{sessions: map[string]herdr.PaneSession{"p-manager": {Exists: true, Agent: "claude", Status: "idle"}}, errs: map[string]error{}},
		Settings: l,
		Seats:    seat.DefaultSeats("manager", "manager.pane", "architect", "architect.pane"),
		Rows:     l,
		Manager:  jobManager{pane: "p-manager"},
	})
	qp := &queuePanes{}
	obs.WithQueue(qp, LedgerQueue(l), func(string) bool { return true })
	var warnings []string
	obs.seats.ObserveQueue(context.Background(), now, &warnings)

	if len(qp.delivered) != 1 || qp.delivered[0].text != watchdog.ManagerWakeText {
		t.Fatalf("delivered = %+v, want the queued wake line once, whole", qp.delivered)
	}
	if rows, err := l.EventLines("watchdog", ""); err != nil || len(rows) != 1 {
		t.Fatalf("watchdog rows = %q, %v; want the one row of the enqueue (the drain writes none)", rows, err)
	}
	if markAfter, _, _ := l.Setting(managerWokenSinceKey); markAfter != markBefore {
		t.Errorf("mark = %q after the drain, want %q: the drain moves no mark", markAfter, markBefore)
	}
}

// TestStopWakeEscalateOnceAcrossTasklessRows pins the exhausted-wakes escalate
// of one episode: its once-per-episode gate, the same-reason recovery, the
// period bound and a failed notify keeping the row.
func TestStopWakeEscalateOnceAcrossTasklessRows(t *testing.T) {
	period := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	rowT := time.Date(2026, 12, 20, 11, 0, 0, 0, time.UTC)
	reason := "manager idle with active tickets after 2 wakes (since " + period.Format(time.RFC3339) + ")"
	action := watchdog.Action{Kind: "stopwake-escalate", Reason: reason, WakePeriod: period}
	wantLine := withMarkers(" manager: "+reason, 0, false)
	wantNotify := "anjir2:  needs you: " + reason + " (anjir2 show )"
	periodField := period.Format(time.RFC3339)
	escalateRow := func(rec *wakeRecorder) int {
		rows, _ := rec.EventLines("escalate", "")
		return len(rows)
	}

	t.Run("writes once then does nothing", func(t *testing.T) {
		rec, set, notify := &wakeRecorder{rowTime: rowT}, &wakeSettings{}, &fakeNotifier{}
		exec := newWakeExec(rec, set, &fakePrompter{}, notify)
		if err := exec.Execute(context.Background(), action); err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if len(rec.events) != 1 || rec.events[0].Kind != "escalate" || rec.events[0].Line != wantLine {
			t.Fatalf("events = %+v, want one escalate row %q", rec.events, wantLine)
		}
		if len(notify.notifies) != 1 || notify.notifies[0].pane != "m1" || notify.notifies[0].text != wantNotify {
			t.Errorf("notifies = %+v, want the one standard manager notify %q", notify.notifies, wantNotify)
		}
		if got, want := set.vals[managerWokenSinceKey], periodField+"|0||"+rowT.Format(time.RFC3339); got != want {
			t.Errorf("mark = %q, want %q (the escalate time in the fourth field)", got, want)
		}
		if err := exec.Execute(context.Background(), action); err != nil {
			t.Fatalf("second Execute: %v", err)
		}
		if len(rec.events) != 1 || len(notify.notifies) != 1 {
			t.Errorf("second call wrote events = %d, notifies = %d; want 1 and 1", len(rec.events), len(notify.notifies))
		}
	})

	t.Run("no setting store refuses", func(t *testing.T) {
		exec := &Executor{Recorder: &wakeRecorder{rowTime: rowT}}
		if err := exec.Execute(context.Background(), action); err == nil || err.Error() != "stopwake-escalate: no setting store" {
			t.Fatalf("Execute = %v, want stopwake-escalate: no setting store", err)
		}
	})

	t.Run("mark field four set skips", func(t *testing.T) {
		rec, notify := &wakeRecorder{rowTime: rowT}, &fakeNotifier{}
		set := &wakeSettings{vals: map[string]string{managerWokenSinceKey: periodField + "|2|" + rowT.Add(-time.Hour).Format(time.RFC3339) + "|" + rowT.Format(time.RFC3339)}}
		if err := newWakeExec(rec, set, &fakePrompter{}, notify).Execute(context.Background(), action); err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if len(rec.events) != 0 || len(notify.notifies) != 0 {
			t.Errorf("events = %d, notifies = %d; want none", len(rec.events), len(notify.notifies))
		}
	})

	t.Run("recovery finds the same-reason row and retries the mark store", func(t *testing.T) {
		rec, set, notify := &wakeRecorder{rowTime: rowT}, &wakeSettings{setErr: errors.New("store failed")}, &fakeNotifier{}
		exec := newWakeExec(rec, set, &fakePrompter{}, notify)
		if err := exec.Execute(context.Background(), action); err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if len(rec.events) != 1 || len(notify.notifies) != 1 {
			t.Fatalf("events = %d, notifies = %d; want the first row and notify", len(rec.events), len(notify.notifies))
		}
		// The mark store failed, so the fourth field is empty. An unrelated
		// taskless row follows, then the store recovers.
		set.setErr = nil
		if err := rec.AddEvent("", "watchdog", "manager-nudge m1 what next?"); err != nil {
			t.Fatal(err)
		}
		if err := exec.Execute(context.Background(), action); err != nil {
			t.Fatalf("recovery Execute: %v", err)
		}
		wantMark := periodField + "|0||" + rowT.Format(time.RFC3339)
		if len(notify.notifies) != 1 || escalateRow(rec) != 1 || set.vals[managerWokenSinceKey] != wantMark {
			t.Errorf("notifies = %d, escalate rows = %d, mark = %q; want 1, 1, %q (the retried store)", len(notify.notifies), escalateRow(rec), set.vals[managerWokenSinceKey], wantMark)
		}
		if err := exec.Execute(context.Background(), action); err != nil {
			t.Fatalf("third Execute: %v", err)
		}
		if len(notify.notifies) != 1 || set.vals[managerWokenSinceKey] != wantMark {
			t.Errorf("after the store stuck: notifies = %d, mark = %q; want 1 and %q", len(notify.notifies), set.vals[managerWokenSinceKey], wantMark)
		}
	})

	t.Run("same reason before the period does not suppress", func(t *testing.T) {
		rec, notify := &wakeRecorder{times: []time.Time{period.Add(-time.Second), rowT}}, &fakeNotifier{}
		if err := rec.AddEvent("", "escalate", wantLine); err != nil {
			t.Fatal(err)
		}
		if err := newWakeExec(rec, &wakeSettings{}, &fakePrompter{}, notify).Execute(context.Background(), action); err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if escalateRow(rec) != 2 || len(notify.notifies) != 1 {
			t.Errorf("escalate rows = %d, notifies = %d; want a new row (the old row is before the period)", escalateRow(rec), len(notify.notifies))
		}
	})

	t.Run("notify failure keeps the row and stores the escalate time", func(t *testing.T) {
		rec, set := &wakeRecorder{rowTime: rowT}, &wakeSettings{}
		if err := newWakeExec(rec, set, &fakePrompter{}, &fakeNotifier{fail: true}).Execute(context.Background(), action); err == nil {
			t.Fatal("Execute = nil, want the notify error")
		}
		if len(rec.events) != 2 || rec.events[1].Line != "escalate-failed  manager: notify failed" {
			t.Errorf("events = %+v, want the escalate row and its failed sibling", rec.events)
		}
		if got, want := set.vals[managerWokenSinceKey], periodField+"|0||"+rowT.Format(time.RFC3339); got != want {
			t.Errorf("mark = %q, want %q", got, want)
		}
	})

	t.Run("mark read failure fails closed", func(t *testing.T) {
		rec, notify := &wakeRecorder{rowTime: rowT}, &fakeNotifier{}
		set := &wakeSettings{readErr: errors.New("read failed")}
		if err := newWakeExec(rec, set, &fakePrompter{}, notify).Execute(context.Background(), action); err == nil {
			t.Fatal("Execute = nil, want the mark read error")
		}
		if len(rec.events) != 0 || len(notify.notifies) != 0 {
			t.Errorf("events = %d, notifies = %d; want none without a readable mark", len(rec.events), len(notify.notifies))
		}
	})
}
