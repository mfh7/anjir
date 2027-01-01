package board

import (
	"database/sql"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// The ledger lines below are real rows, copied as they are, except for two
// worktree paths cut to /r/T-571 and /r/T-566; a comment names the rows only
// where a test shortens a task's history.

// TestStopFromStopEvent: an `anjir2 stop --outside` writes a stop line before it
// signals, and that line is the WHY; the cause and the tip come along. The
// events are T-571's rows 6165, 6186, 6187 and 6188, and nothing after 6188.
func TestStopFromStopEvent(t *testing.T) {
	events := []ledger.Event{
		{ID: 6165, Task: "T-571", Time: "2026-11-21T22:24:53Z", Kind: "checkpoint", Line: `{"stage":"tested","sha":"9e9c7cbc3b05804370832f7626f1a09ae2bed365","harness":"pi","model":"kenari/deepseek-v4-1-flash","fix_used":false}`},
		{ID: 6186, Task: "T-571", Time: "2026-11-21T22:39:00Z", Kind: "stop", Line: "stop (outside): SIGTERM to client pid 80902: user USR-2498: no board UI change from words only; mockup first, execute only after the user approves the mockup"},
		{ID: 6187, Task: "T-571", Time: "2026-11-21T22:39:00Z", Kind: "cause", Line: "outside"},
		{ID: 6188, Task: "T-571", Time: "2026-11-21T22:39:00Z", Kind: "escalate", Line: "cancelled while waiting for the worker report; worktree kept at /r/T-571"},
	}
	want := Stop{
		Why:          "user USR-2498: no board UI change from words only; mockup first, execute only after the user approves the mockup",
		From:         "stop",
		At:           time.Date(2026, time.November, 21, 22, 39, 0, 0, time.UTC),
		Cause:        "outside",
		WorktreeKept: true,
		Tip:          "9e9c7cbc3b05804370832f7626f1a09ae2bed365",
		TipStage:     "tested",
	}
	got := item(task("T-571", "stopped", "2026-11-21T22:39:00Z"), nil, events).Stop
	if got != want {
		t.Errorf("Stop = %+v, want %+v", got, want)
	}
}

// TestStopFromEscalate: a flow stop has no stop line, so its newest real
// escalate line is the WHY, cut at the worktree note and the lane list. The
// event is T-566's row 6092.
func TestStopFromEscalate(t *testing.T) {
	events := []ledger.Event{
		{ID: 6092, Task: "T-566", Time: "2026-11-21T19:41:33Z", Kind: "escalate", Line: `provider error: "The ChatGPT user has reached their Subscription Sharing usage limit. Ask the use"; no reviewer lane left (tried: pi/openai/gpt-6.1-sol); worktree kept; worktree kept at /r/T-566`},
	}
	want := Stop{
		Why:          `provider error: "The ChatGPT user has reached their Subscription Sharing usage limit. Ask the use"; no reviewer lane left`,
		From:         "escalate",
		At:           time.Date(2026, time.November, 21, 19, 41, 33, 0, time.UTC),
		WorktreeKept: true,
	}
	got := item(task("T-566", "stopped", "2026-11-21T19:41:33Z"), nil, events).Stop
	if got != want {
		t.Errorf("Stop = %+v, want %+v", got, want)
	}
}

// TestStopSkipsDryRunAndOldStop: a stop line a dispatch follows, a dry-run
// escalate and the app's "not sent to pid" line are not a WHY; the walk takes
// the newest real escalate line, or none, after them.
func TestStopSkipsDryRunAndOldStop(t *testing.T) {
	stop := task("T-1", "stopped", "2026-11-10T10:30:00Z")
	cases := []struct {
		name   string
		events []ledger.Event
		want   Stop
	}{
		{
			name: "stop followed by a dispatch",
			events: []ledger.Event{
				{Kind: "stop", Time: "2026-11-10T10:20:00Z", Line: "stop: SIGTERM to client pid 4242: user said stop"},
				{Kind: "dispatch", Time: "2026-11-10T10:21:00Z", Line: "write: DEGEN1a"},
				{Kind: "escalate", Time: "2026-11-10T10:29:00Z", Line: "quota reached"},
			},
			want: Stop{Why: "quota reached", From: "escalate", At: time.Date(2026, time.November, 10, 10, 29, 0, 0, time.UTC)},
		},
		{
			name: "dry-run escalate",
			events: []ledger.Event{
				{Kind: "escalate", Time: "2026-11-10T10:28:00Z", Line: "quota reached"},
				{Kind: "escalate", Time: "2026-11-10T10:29:00Z", Line: "quota reached again [dry-run]"},
			},
			want: Stop{Why: "quota reached", From: "escalate", At: time.Date(2026, time.November, 10, 10, 28, 0, 0, time.UTC)},
		},
		{
			name: "not sent to pid",
			events: []ledger.Event{
				{Kind: "stop", Time: "2026-11-10T10:20:00Z", Line: "stop: SIGTERM to client pid 4242: user said stop"},
				{Kind: "stop", Time: "2026-11-10T10:20:01Z", Line: "stop: not sent to pid 4242: operation not permitted"},
				{Kind: "escalate", Time: "2026-11-10T10:29:00Z", Line: "cancelled while waiting for the worker report; worktree kept at /r/T-1"},
			},
			want: Stop{Why: "cancelled while waiting for the worker report", From: "escalate", At: time.Date(2026, time.November, 10, 10, 29, 0, 0, time.UTC), WorktreeKept: true},
		},
		{
			name: "only a not sent line",
			events: []ledger.Event{
				{Kind: "stop", Time: "2026-11-10T10:20:01Z", Line: "stop: not sent to pid 4242: operation not permitted"},
			},
			want: Stop{},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := item(stop, nil, c.events).Stop; got != c.want {
				t.Errorf("Stop = %+v, want %+v", got, c.want)
			}
		})
	}
}

// TestStopFromRunReason: with no stop and no escalate line the last run's reason
// is the WHY, and its time is zero: a reason carries no event time.
func TestStopFromRunReason(t *testing.T) {
	runs := []ledger.Run{
		{Role: "code-writer", Status: "failed", Reason: sql.NullString{String: "test failed", Valid: true}},
		{Role: "code-writer", Status: "failed"},
	}
	want := Stop{Why: "test failed", From: "run"}
	if got := item(task("T-1", "stopped", "2026-11-10T10:30:00Z"), runs, nil).Stop; got != want {
		t.Errorf("Stop = %+v, want %+v", got, want)
	}
}

// TestStopOfAPIBlockTask: a working task the flow stopped on an API error waits
// for the user, and the api-block line, not its last event, is the WHY.
func TestStopOfAPIBlockTask(t *testing.T) {
	events := []ledger.Event{
		{Kind: "api-block", Time: "2026-11-10T10:20:00Z", Line: "api error: 429 too many requests"},
		{Kind: "watchdog", Time: "2026-11-10T10:21:00Z", Line: "silent"},
	}
	it := item(task("T-1", "working", ""), nil, events)
	want := Stop{Why: "api error: 429 too many requests", From: "api-block", At: time.Date(2026, time.November, 10, 10, 20, 0, 0, time.UTC)}
	if it.Stop != want {
		t.Errorf("Stop = %+v, want %+v", it.Stop, want)
	}
	if it.Line.Kind != kindAPIBlock {
		t.Errorf("Line.Kind = %q, want %q", it.Line.Kind, kindAPIBlock)
	}
}

// TestStopOnlyForNeedsItems: a task that does not wait for the user carries no
// stop data, though its ledger has a cause and an escalate line.
func TestStopOnlyForNeedsItems(t *testing.T) {
	events := []ledger.Event{
		{Kind: "cause", Time: "2026-11-10T10:20:00Z", Line: "outside"},
		{Kind: "escalate", Time: "2026-11-10T10:21:00Z", Line: "quota reached"},
	}
	for _, status := range []string{"open", "working", "ready", "done", "closed"} {
		it := item(task("T-1", status, "2026-11-10T10:30:00Z"), nil, events)
		if it.Stop != (Stop{}) {
			t.Errorf("%s: Stop = %+v, want the zero Stop", status, it.Stop)
		}
	}
}

// TestStopFromGoneClientStop: the gone-client stop line that `anjir2 stop`
// records without a signal (GitHub #40, #41) is the WHY, in its plain and
// --outside form; the escalate still carries the worktree note. A stop line
// whose pid is not digits is no stop of a process, so the walk falls back to
// the newest escalate.
func TestStopFromGoneClientStop(t *testing.T) {
	rows := []struct {
		name   string
		events []ledger.Event
		want   Stop
	}{
		{
			name: "plain stop",
			events: []ledger.Event{
				{Kind: "stop", Time: "2026-12-19T09:00:00Z", Line: "stop: client pid 4321 is gone: user asked"},
				{Kind: "cause", Time: "2026-12-19T09:00:00Z", Line: "unset"},
				{Kind: "escalate", Time: "2026-12-19T09:00:00Z", Line: "the client is gone: user asked; worktree kept at /r/T-1"},
			},
			want: Stop{Why: "user asked", From: "stop",
				At:    time.Date(2026, time.December, 19, 9, 0, 0, 0, time.UTC),
				Cause: "unset", WorktreeKept: true},
		},
		{
			name: "outside stop",
			events: []ledger.Event{
				{Kind: "stop", Time: "2026-12-19T09:00:00Z", Line: "stop (outside): client pid 4321 is gone: machine reboot"},
				{Kind: "cause", Time: "2026-12-19T09:00:00Z", Line: "outside"},
				{Kind: "escalate", Time: "2026-12-19T09:00:00Z", Line: "the client is gone: machine reboot"},
			},
			want: Stop{Why: "machine reboot", From: "stop",
				At:    time.Date(2026, time.December, 19, 9, 0, 0, 0, time.UTC),
				Cause: "outside"},
		},
		{
			name: "pid is not digits",
			events: []ledger.Event{
				{Kind: "stop", Time: "2026-12-19T09:00:00Z", Line: "stop: client pid x is gone: user asked"},
				{Kind: "cause", Time: "2026-12-19T09:00:00Z", Line: "unset"},
				{Kind: "escalate", Time: "2026-12-19T09:00:01Z", Line: "the client is gone: user asked; worktree kept at /r/T-1"},
			},
			want: Stop{Why: "the client is gone: user asked", From: "escalate",
				At:    time.Date(2026, time.December, 19, 9, 0, 1, 0, time.UTC),
				Cause: "unset", WorktreeKept: true},
		},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			got := item(task("T-1", "stopped", "2026-12-19T09:00:02Z"), nil, row.events).Stop
			if got != row.want {
				t.Errorf("Stop = %+v, want %+v", got, row.want)
			}
		})
	}
}

// TestStopSurvivesGateHost: a gate-host event after a stop is not a dispatch,
// so the board still gives the reason of the stop event.
func TestStopSurvivesGateHost(t *testing.T) {
	events := []ledger.Event{
		{ID: 1, Task: "T-1", Kind: "stop", Time: "2026-12-23T09:00:00Z", Line: "stop: SIGTERM to client pid 4242: user asked"},
		{ID: 2, Task: "T-1", Kind: "gate-host", Time: "2026-12-23T09:00:01Z", Line: "tests ran on a"},
	}
	want := Stop{
		Why:  "user asked",
		From: "stop",
		At:   time.Date(2026, time.December, 23, 9, 0, 0, 0, time.UTC),
	}
	if got := item(task("T-1", "stopped", "2026-12-23T09:01:00Z"), nil, events).Stop; got != want {
		t.Errorf("Stop = %+v, want %+v", got, want)
	}
}

// TestStopReasonReadsStopRequestLine: the board reads the Windows stop request
// line as well as the SIGTERM line, plain and --outside, so a stop made on
// Windows keeps its reason.
func TestStopReasonReadsStopRequestLine(t *testing.T) {
	rows := []struct {
		name string
		line string
		why  string
	}{
		{"SIGTERM plain", "stop: SIGTERM to client pid 4242: user asked", "user asked"},
		{"SIGTERM outside", "stop (outside): SIGTERM to client pid 4242: machine reboot", "machine reboot"},
		{"stop request plain", "stop: stop request to client pid 4242: user asked", "user asked"},
		{"stop request outside", "stop (outside): stop request to client pid 4242: machine reboot", "machine reboot"},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			events := []ledger.Event{{ID: 1, Task: "T-1", Kind: "stop", Time: "2026-12-23T09:00:00Z", Line: row.line}}
			want := Stop{
				Why:  row.why,
				From: "stop",
				At:   time.Date(2026, time.December, 23, 9, 0, 0, 0, time.UTC),
			}
			if got := item(task("T-1", "stopped", "2026-12-23T09:01:00Z"), nil, events).Stop; got != want {
				t.Errorf("Stop = %+v, want %+v", got, want)
			}
		})
	}
}

// TestStopReasonKeptAfterReviewDecision: a review-decision event after a stop is
// not a dispatch, so the board still gives the reason of the stop event.
func TestStopReasonKeptAfterReviewDecision(t *testing.T) {
	events := []ledger.Event{
		{ID: 1, Task: "T-1", Kind: "stop", Time: "2026-12-23T09:00:00Z", Line: "stop: SIGTERM to client pid 4242: user asked"},
		{ID: 2, Task: "T-1", Kind: "cause", Time: "2026-12-23T09:00:00Z", Line: "outside"},
		{ID: 3, Task: "T-1", Kind: "review-decision", Time: "2026-12-23T09:01:00Z", Line: "D-12 by architect"},
	}
	want := Stop{
		Why:   "user asked",
		From:  "stop",
		At:    time.Date(2026, time.December, 23, 9, 0, 0, 0, time.UTC),
		Cause: "outside",
	}
	if got := item(task("T-1", "stopped", "2026-12-23T09:01:00Z"), nil, events).Stop; got != want {
		t.Errorf("Stop = %+v, want %+v", got, want)
	}
}
