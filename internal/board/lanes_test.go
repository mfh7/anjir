package board

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestLaneChain: one hop per "lane" event, parsed from the forms the flow
// writes, each read from its fixture row.
func TestLaneChain(t *testing.T) {
	tests := []struct {
		name   string
		prefix string
		want   LaneHop
	}{
		{
			name:   "over cap",
			prefix: "lane review pi/kenari/glm-5-3 -> ",
			want:   LaneHop{Kind: "review", From: "pi/kenari/glm-5-3", To: "pi/openai/gpt-6.1-sol", Why: "816 changed lines over cap 600", Cause: "cap"},
		},
		{
			name:   "provider blocked",
			prefix: "lane review pi/zai/glm-5.3 -> ",
			want:   LaneHop{Kind: "review", From: "pi/zai/glm-5.3", To: "pi/openai/gpt-6.1-sol", Why: "provider blocked (1308)", Cause: "blocked", Label: "1308"},
		},
		{
			name:   "blocked with a quoted label",
			prefix: "lane review pi/openai/gpt-6.1-sol -> ",
			want: LaneHop{
				Kind:  "review",
				From:  "pi/openai/gpt-6.1-sol",
				To:    "pi/kenari/glm-5-3",
				Why:   `provider blocked ("The ChatGPT user has reached their Subscription Sharing usage limit. Ask the use")`,
				Cause: "blocked",
				Label: `"The ChatGPT user has reached their Subscription Sharing usage limit. Ask the use"`,
			},
		},
		{
			name:   "brief round",
			prefix: "lane brief ",
			want:   LaneHop{Kind: "brief", From: "pi/zai/glm-5.3", To: "pi/openai/gpt-6.1-sol", Why: "provider blocked (1308)", Cause: "blocked", Label: "1308"},
		},
		{
			name:   "not during",
			prefix: "lane review other/glm -> ",
			want:   LaneHop{Kind: "review", From: "other/glm", To: "sol/sol-model", Why: "not during Mon-Fri 13:00-17:00 +00:00", Cause: "off"},
		},
		{
			name:   "kept over cap",
			prefix: "lane review other/glm kept",
			want:   LaneHop{Kind: "review", From: "other/glm", Why: "kept over cap 300 (512 lines) by D-9", Cause: "kept"},
		},
		{
			name:   "skipped",
			prefix: "lane review alpha/m-a skipped",
			want: LaneHop{
				Kind:  "review",
				From:  "alpha/m-a",
				Why:   "skipped: provider blocked at 2026-11-22T01:00:00Z (usage_limit_reached)",
				Cause: "skipped",
				Label: "usage_limit_reached",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ev := timeline(t, timed{"lane", tc.prefix, 0})[0]
			hops := LaneChain([]ledger.Event{ev})
			if len(hops) != 1 {
				t.Fatalf("hops %v, want one", hops)
			}
			want := tc.want
			want.Time, want.Line = secs(0), ev.Line
			if hops[0] != want {
				t.Errorf("hop %+v, want %+v", hops[0], want)
			}
		})
	}

	// A lane name may hold a colon of its own: the to-lane runs up to the first
	// ": ", so the ":free" of fixture row 5's model stays.
	t.Run("to-lane with a colon of its own", func(t *testing.T) {
		model := strings.Fields(realLine(t, "dispatch", "worker pi/kenari/qwen3-5-397b-a17b:free"))[1]
		line := strings.Replace(realLine(t, "lane", "lane review pi/zai/glm-5.3 -> "), "pi/openai/gpt-6.1-sol", model, 1)
		hops := LaneChain([]ledger.Event{{ID: 1, Kind: "lane", Line: line, Time: secs(0).Format(time.RFC3339)}})
		if len(hops) != 1 {
			t.Fatalf("hops %v, want one", hops)
		}
		if hops[0].To != model {
			t.Errorf("to %q, want %q", hops[0].To, model)
		}
		if hops[0].Why != "provider blocked (1308)" {
			t.Errorf("why %q, want the blocked text", hops[0].Why)
		}
	})

	t.Run("order and time", func(t *testing.T) {
		events := timeline(t,
			timed{"lane", "lane review pi/kenari/glm-5-3 -> ", 0},
			timed{"lane", "lane brief ", 60},
			timed{"lane", "lane review other/glm kept", 120},
		)
		hops := LaneChain(events)
		if len(hops) != len(events) {
			t.Fatalf("hops %v, want one per lane event", hops)
		}
		for i, sec := range []int{0, 60, 120} {
			if !hops[i].Time.Equal(secs(sec)) {
				t.Errorf("hop %d at %v, want %v", i, hops[i].Time, secs(sec))
			}
			if hops[i].Line != events[i].Line {
				t.Errorf("hop %d line %q, want %q", i, hops[i].Line, events[i].Line)
			}
		}
	})

	t.Run("lines that do not fit", func(t *testing.T) {
		events := []ledger.Event{
			{ID: 1, Kind: "lane", Line: "lane review"},
			{ID: 2, Kind: "lane", Line: "something new"},
		}
		hops := LaneChain(events)
		if len(hops) != len(events) {
			t.Fatalf("hops %v, want one per lane event", hops)
		}
		for i, h := range hops {
			if want := (LaneHop{Line: events[i].Line}); h != want {
				t.Errorf("hop %+v, want %+v", h, want)
			}
		}
	})

	t.Run("other kinds are ignored", func(t *testing.T) {
		events := []ledger.Event{
			{ID: 1, Kind: "dispatch", Line: "lane: reviewer alpha/m-a -> beta/m-b by D-1"},
			{ID: 2, Kind: "dispatch", Line: realLine(t, "dispatch", "worker ")},
		}
		if hops := LaneChain(events); hops != nil {
			t.Errorf("hops %v, want nil", hops)
		}
		if hops := LaneChain(nil); hops != nil {
			t.Errorf("hops %v with no event, want nil", hops)
		}
	})
}

// TestItemBriefAndLanes: a task's row carries its brief round and its lane
// chain, and Stages stays the same.
func TestItemBriefAndLanes(t *testing.T) {
	briefEvents := timeline(t,
		timed{"dispatch", "brief-reviewer ", 0},
		timed{"verdict", "brief: OK", 259},
		timed{"lane", "lane review pi/zai/glm-5.3 -> ", 300},
		timed{"lane", "lane review pi/kenari/glm-5-3 -> ", 360},
	)
	plain := timeline(t,
		timed{"tier", "default: ", 0},
		timed{"dispatch", "worker ", 10},
	)
	tasks := []ledger.Task{task("T-1", "working", ""), task("T-2", "working", "")}
	tier := tasks[0].Tier
	s := Build("/r", tasks, nil, map[string][]ledger.Event{"T-1": briefEvents, "T-2": plain})

	items := map[string]Item{}
	for _, g := range s.Groups {
		for _, it := range g.Items {
			items[it.ID] = it
		}
	}

	one, ok := items["T-1"]
	if !ok {
		t.Fatalf("T-1 is not on the board: %v", items)
	}
	if one.Brief.Name != "brief" || one.Brief.State != StateDone {
		t.Errorf("T-1 brief %q %v, want the brief stage done", one.Brief.Name, one.Brief.State)
	}
	if !one.Brief.Start.Equal(secs(0)) || !one.Brief.End.Equal(secs(259)) {
		t.Errorf("T-1 brief starts %v ends %v, want %v and %v", one.Brief.Start, one.Brief.End, secs(0), secs(259))
	}
	if len(one.Lanes) != 2 {
		t.Fatalf("T-1 lanes %v, want two", one.Lanes)
	}
	if one.Lanes[0].From != "pi/zai/glm-5.3" || one.Lanes[1].From != "pi/kenari/glm-5-3" {
		t.Errorf("T-1 lanes %v, want the two rows in event order", one.Lanes)
	}
	if want := Stages(tier, "working", briefEvents); !slices.Equal(one.Stages, want) {
		t.Errorf("T-1 stages %v, want %v", one.Stages, want)
	}

	two := items["T-2"]
	if two.Brief != (Stage{}) {
		t.Errorf("T-2 brief %+v, want the zero stage", two.Brief)
	}
	if two.Lanes != nil {
		t.Errorf("T-2 lanes %v, want nil", two.Lanes)
	}
}
