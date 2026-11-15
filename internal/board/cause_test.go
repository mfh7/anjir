package board

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestBoardStoppedShowsCause: a stopped task's row starts with its cause.
func TestBoardStoppedShowsCause(t *testing.T) {
	tasks := []ledger.Task{task("T-1", "stopped", "2026-11-10T10:30:00Z")}
	events := map[string][]ledger.Event{
		"T-1": {{Kind: "cause", Line: "outside"}, {Kind: "escalate", Line: "quota reached"}},
	}
	s := Build("/r", tasks, nil, events)
	line := s.Groups[0].Items[0].Line.Text
	if !strings.HasPrefix(line, "[cause: outside] ") {
		t.Fatalf("stopped line = %q, want the cause prefix", line)
	}
}

// TestBoardUnsetCauseNotSet: an unset cause and a missing cause event both say
// the cause is not set.
func TestBoardUnsetCauseNotSet(t *testing.T) {
	tasks := []ledger.Task{task("T-1", "stopped", "2026-11-10T10:30:00Z"), task("T-2", "stopped", "2026-11-10T10:31:00Z")}
	events := map[string][]ledger.Event{
		"T-1": {{Kind: "cause", Line: "unset"}, {Kind: "escalate", Line: "review failed"}},
		"T-2": {{Kind: "escalate", Line: "no cause row"}},
	}
	s := Build("/r", tasks, nil, events)
	for _, it := range s.Groups[0].Items {
		if !strings.HasPrefix(it.Line.Text, "[cause not set] ") {
			t.Errorf("%s line = %q, want the not-set prefix", it.ID, it.Line.Text)
		}
	}
}

// TestBoardCauseOnlyForStopped: a working and a closed task carry no prefix.
func TestBoardCauseOnlyForStopped(t *testing.T) {
	tasks := []ledger.Task{task("T-1", "working", ""), task("T-2", "closed", "2026-11-10T10:31:00Z")}
	events := map[string][]ledger.Event{
		"T-1": {{Kind: "cause", Line: "outside"}, {Kind: "dispatch", Line: "started"}},
		"T-2": {{Kind: "cause", Line: "outside"}, {Kind: "close", Line: "closed it"}},
	}
	s := Build("/r", tasks, nil, events)
	for _, g := range s.Groups {
		for _, it := range g.Items {
			if strings.Contains(it.Line.Text, "[cause") {
				t.Errorf("%s (%s) line = %q, want no cause prefix", it.ID, g.Name, it.Line.Text)
			}
		}
	}
}
