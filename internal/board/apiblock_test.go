package board

import (
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

func apiEvents(kinds ...string) []ledger.Event {
	var out []ledger.Event
	for i, k := range kinds {
		out = append(out, ledger.Event{ID: int64(i + 1), Task: "T-1", Kind: k, Line: k + " line"})
	}
	return out
}

func TestAPIBlockMovesWorkingTaskToNeedsYou(t *testing.T) {
	for _, status := range []string{"working", "review", "open"} {
		tasks := []ledger.Task{task("T-1", status, "")}
		events := map[string][]ledger.Event{"T-1": {
			{Kind: "dispatch", Line: "d"},
			{Kind: "api-block", Line: "api error: usage_limit_reached"},
			{Kind: "watchdog", Line: "something later"},
		}}
		s := Build("/r", tasks, nil, events)
		if got := ids(s, GroupNeeds); !eq(got, []string{"T-1"}) {
			t.Fatalf("%s: NEEDS YOU = %v", status, got)
		}
		if got := ids(s, GroupWorking); len(got) != 0 {
			t.Fatalf("%s: WORKING = %v, want none", status, got)
		}
		want := Line{Kind: "api-block", Text: "api error: usage_limit_reached"}
		if got := s.Groups[0].Items[0].Line; got != want {
			t.Fatalf("%s: Line = %v, want %v", status, got, want)
		}
	}
}

func TestAPIClearBringsTaskBackToWorking(t *testing.T) {
	tasks := []ledger.Task{task("T-1", "working", "")}
	s := Build("/r", tasks, nil, map[string][]ledger.Event{"T-1": apiEvents("api-block", "api-clear")})
	if got := ids(s, GroupWorking); !eq(got, []string{"T-1"}) {
		t.Fatalf("WORKING = %v", got)
	}
	if got := ids(s, GroupNeeds); len(got) != 0 {
		t.Fatalf("NEEDS YOU = %v, want none", got)
	}
	// A new block after a clear is a new episode.
	s = Build("/r", tasks, nil, map[string][]ledger.Event{"T-1": apiEvents("api-block", "api-clear", "api-block")})
	if got := ids(s, GroupNeeds); !eq(got, []string{"T-1"}) {
		t.Fatalf("NEEDS YOU after a second block = %v", got)
	}
}

func TestAPIBlockLeavesStoppedDoneAndClosedAlone(t *testing.T) {
	ev := map[string][]ledger.Event{
		"T-1": {{Kind: "api-block", Line: "api error: x"}, {Kind: "escalate", Line: "stopped for real"}},
		"T-2": {{Kind: "api-block", Line: "api error: x"}},
		"T-3": {{Kind: "api-block", Line: "api error: x"}, {Kind: "close", Line: "closed it"}},
	}
	tasks := []ledger.Task{task("T-1", "stopped", "2026-11-10T10:30:00Z"), task("T-2", "done", "2026-11-10T10:31:00Z"), task("T-3", "closed", "2026-11-10T10:32:00Z")}
	s := Build("/r", tasks, nil, ev)
	if got := ids(s, GroupNeeds); !eq(got, []string{"T-1"}) {
		t.Fatalf("NEEDS YOU = %v", got)
	}
	if l := s.Groups[0].Items[0].Line; l != (Line{Kind: "escalate", Text: "[cause not set] stopped for real"}) {
		t.Fatalf("stopped Line = %v", l)
	}
	if got := ids(s, GroupDone); !eq(got, []string{"T-2"}) {
		t.Fatalf("DONE = %v", got)
	}
	if got := ids(s, GroupClosed); !eq(got, []string{"T-3"}) {
		t.Fatalf("CLOSED = %v", got)
	}
}
