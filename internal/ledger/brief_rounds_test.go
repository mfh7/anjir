package ledger

import (
	"errors"
	"strings"
	"testing"
)

// eventsOf is an events function over a fixed map: a missing task has no
// events.
func eventsOf(m map[string][]Event) func(string) ([]Event, error) {
	return func(id string) ([]Event, error) { return m[id], nil }
}

// blockingEvents is a task's events with one brief blocking verdict.
func blockingEvents(reason string) []Event {
	return []Event{{Kind: "verdict", Line: "brief: blocking: " + reason}}
}

// TestBlockedBriefRounds: the goal is the title plus the supersedes chain, a
// task counts once by its newest blocking verdict, done tasks of the title drop
// the rounds before them, and a failed read comes back.
func TestBlockedBriefRounds(t *testing.T) {
	t.Run("same title", func(t *testing.T) {
		tasks := []Task{
			{ID: "T-1", Title: "Goal", Status: "stopped"},
			{ID: "T-2", Title: "Goal", Status: "stopped"},
			{ID: "T-3", Title: "Other", Status: "stopped"},
		}
		events := map[string][]Event{
			"T-1": blockingEvents("first reason"),
			"T-2": blockingEvents("second reason"),
			"T-3": blockingEvents("other goal"),
		}
		got, err := BlockedBriefRounds(tasks, "Goal", "", eventsOf(events))
		if err != nil {
			t.Fatal(err)
		}
		// The reason is the whole text after the verdict prefix, not cut.
		want := []BlockedBriefRound{
			{ID: "T-1", Reason: " first reason"},
			{ID: "T-2", Reason: " second reason"},
		}
		if len(got) != len(want) {
			t.Fatalf("rounds = %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("round %d = %+v, want %+v", i, got[i], want[i])
			}
		}
	})

	t.Run("empty title counts only the chain", func(t *testing.T) {
		tasks := []Task{
			{ID: "T-1", Title: "Goal", Status: "stopped"},
			{ID: "T-2", Title: "Goal", Status: "stopped"},
		}
		events := map[string][]Event{
			"T-1": blockingEvents("not on the chain"),
			"T-2": blockingEvents("not on the chain either"),
			"T-5": blockingEvents("on the chain"),
		}
		got, err := BlockedBriefRounds(tasks, "", "T-5", eventsOf(events))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].ID != "T-5" {
			t.Fatalf("rounds = %v, want only T-5", got)
		}
	})

	t.Run("done task of the title drops the older ones", func(t *testing.T) {
		tasks := []Task{
			{ID: "T-1", Title: "Goal", Status: "stopped"},
			{ID: "T-2", Title: "Goal", Status: "stopped"},
			{ID: "T-3", Title: "Goal", Status: "done"},
			{ID: "T-4", Title: "Goal", Status: "stopped"},
		}
		events := map[string][]Event{
			"T-1": blockingEvents("old"),
			"T-2": blockingEvents("old too"),
			"T-4": blockingEvents("new"),
		}
		got, err := BlockedBriefRounds(tasks, "Goal", "T-2", eventsOf(events))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].ID != "T-4" {
			t.Fatalf("rounds = %v, want only T-4", got)
		}
	})

	t.Run("chain through changed titles", func(t *testing.T) {
		tasks := []Task{
			{ID: "T-1", Title: "First", Status: "stopped"},
			{ID: "T-2", Title: "Second", Status: "stopped"},
		}
		events := map[string][]Event{
			"T-1": blockingEvents("one"),
			"T-2": append(blockingEvents("two"),
				Event{Kind: "supersedes", Line: "T-1"}),
		}
		got, err := BlockedBriefRounds(tasks, "Third", "T-2", eventsOf(events))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || got[0].ID != "T-1" || got[1].ID != "T-2" {
			t.Fatalf("rounds = %v, want T-1 then T-2", got)
		}
	})

	t.Run("last of two supersedes events wins", func(t *testing.T) {
		tasks := []Task{
			{ID: "T-1", Title: "A", Status: "stopped"},
			{ID: "T-2", Title: "B", Status: "stopped"},
			{ID: "T-5", Title: "C", Status: "stopped"},
		}
		events := map[string][]Event{
			"T-1": blockingEvents("not the newest link"),
			"T-2": blockingEvents("the newest link"),
			"T-5": {
				{Kind: "supersedes", Line: "T-1"},
				{Kind: "supersedes", Line: "T-2"},
			},
		}
		got, err := BlockedBriefRounds(tasks, "", "T-5", eventsOf(events))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].ID != "T-2" {
			t.Fatalf("rounds = %v, want only T-2", got)
		}
	})

	t.Run("a chain that loops ends", func(t *testing.T) {
		tasks := []Task{
			{ID: "T-1", Title: "A", Status: "stopped"},
			{ID: "T-2", Title: "B", Status: "stopped"},
		}
		events := map[string][]Event{
			"T-1": append(blockingEvents("one"), Event{Kind: "supersedes", Line: "T-2"}),
			"T-2": append(blockingEvents("two"), Event{Kind: "supersedes", Line: "T-1"}),
		}
		got, err := BlockedBriefRounds(tasks, "", "T-1", eventsOf(events))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || got[0].ID != "T-1" || got[1].ID != "T-2" {
			t.Fatalf("rounds = %v, want T-1 and T-2 once each", got)
		}
	})

	t.Run("two verdicts on one task count once with the newest reason", func(t *testing.T) {
		tasks := []Task{{ID: "T-1", Title: "Goal", Status: "stopped"}}
		events := map[string][]Event{
			"T-1": {
				{Kind: "verdict", Line: "brief: blocking: first reason"},
				{Kind: "verdict", Line: "brief: blocking: second reason"},
			},
		}
		got, err := BlockedBriefRounds(tasks, "Goal", "", eventsOf(events))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].Reason != " second reason" {
			t.Fatalf("rounds = %v, want one round with the newest reason", got)
		}
	})

	t.Run("T-9 comes before T-10", func(t *testing.T) {
		tasks := []Task{
			{ID: "T-10", Title: "Goal", Status: "stopped"},
			{ID: "T-9", Title: "Goal", Status: "stopped"},
		}
		events := map[string][]Event{
			"T-9":  blockingEvents("nine"),
			"T-10": blockingEvents("ten"),
		}
		got, err := BlockedBriefRounds(tasks, "Goal", "", eventsOf(events))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || got[0].ID != "T-9" || got[1].ID != "T-10" {
			t.Fatalf("rounds = %v, want T-9 then T-10", got)
		}
	})

	t.Run("an error of the events function comes back", func(t *testing.T) {
		wantErr := errors.New("events table is gone")
		tasks := []Task{{ID: "T-1", Title: "Goal", Status: "stopped"}}
		got, err := BlockedBriefRounds(tasks, "Goal", "", func(string) ([]Event, error) {
			return nil, wantErr
		})
		if !errors.Is(err, wantErr) {
			t.Fatalf("error = %v, want %v", err, wantErr)
		}
		if len(got) != 0 {
			t.Errorf("rounds = %v, want none on a failed read", got)
		}
	})
}

// TestNewestBriefVerdict: the newest `brief: OK` or `brief: blocking`
// verdict is the task's brief review result; other lines never count.
func TestNewestBriefVerdict(t *testing.T) {
	ok := Event{Kind: "verdict", Line: "brief: OK"}
	cases := []struct {
		name   string
		events []Event
		want   BriefVerdict
	}{
		{
			"no verdict",
			nil,
			BriefVerdict{},
		},
		{
			"blocking",
			[]Event{{Kind: "verdict", Line: "brief: blocking: first reason"}},
			BriefVerdict{Found: true, Blocking: true, Reason: " first reason"},
		},
		{
			"blocking then OK",
			[]Event{{Kind: "verdict", Line: "brief: blocking: no timeout named"}, ok},
			BriefVerdict{Found: true, EarlierBlock: true},
		},
		{
			"OK then blocking",
			[]Event{ok, {Kind: "verdict", Line: "brief: blocking: second reason"}},
			BriefVerdict{Found: true, Blocking: true, Reason: " second reason"},
		},
		{
			"blocking then code review verdict",
			[]Event{
				{Kind: "verdict", Line: "brief: blocking: first reason"},
				{Kind: "verdict", Line: "VERDICT: blocking: the code misses a case"},
			},
			BriefVerdict{Found: true, Blocking: true, Reason: " first reason"},
		},
		{
			"blocking then answered gaps",
			[]Event{
				{Kind: "verdict", Line: "brief: blocking: first reason"},
				{Kind: "verdict", Line: "brief: gaps of T-1 answered"},
			},
			BriefVerdict{Found: true, Blocking: true, Reason: " first reason"},
		},
		{
			"blocking then skipped round",
			[]Event{
				{Kind: "verdict", Line: "brief: blocking: first reason"},
				{Kind: "verdict", Line: "brief: skipped, --no-brief-round"},
			},
			BriefVerdict{Found: true, Blocking: true, Reason: " first reason"},
		},
		{
			"bare blocking keeps its line as reason",
			[]Event{{Kind: "verdict", Line: "brief: blocking"}},
			BriefVerdict{Found: true, Blocking: true, Reason: "brief: blocking"},
		},
		{
			"two blocking lines report the newest reason",
			[]Event{
				{Kind: "verdict", Line: "brief: blocking: first reason"},
				{Kind: "verdict", Line: "brief: blocking: second reason"},
			},
			BriefVerdict{Found: true, Blocking: true, EarlierBlock: true, Reason: " second reason"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := NewestBriefVerdict(tc.events); got != tc.want {
				t.Errorf("NewestBriefVerdict = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestBlockedBriefRoundsSkipsPassedBrief: a task whose newest brief review
// result passed is not a blocked round, even after an earlier block.
func TestBlockedBriefRoundsSkipsPassedBrief(t *testing.T) {
	tasks := []Task{
		{ID: "T-1", Title: "Goal", Status: "stopped"},
		{ID: "T-2", Title: "Goal", Status: "stopped"},
	}
	events := map[string][]Event{
		"T-1": {
			{Kind: "verdict", Line: "brief: blocking: no timeout named"},
			{Kind: "verdict", Line: "brief: OK"},
		},
		"T-2": blockingEvents("still blocked"),
	}
	got, err := BlockedBriefRounds(tasks, "Goal", "", eventsOf(events))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "T-2" {
		t.Fatalf("rounds = %v, want only T-2", got)
	}
}

// TestBriefRoundsText: the one sentence, from none to seven rounds, with at
// most the five newest ids and the closing words from BriefRoundsLimit on.
func TestBriefRoundsText(t *testing.T) {
	if BriefRoundsLimit != 2 {
		t.Fatalf("BriefRoundsLimit = %d, want 2", BriefRoundsLimit)
	}
	mk := func(ids ...string) []BlockedBriefRound {
		out := make([]BlockedBriefRound, 0, len(ids))
		for _, id := range ids {
			out = append(out, BlockedBriefRound{ID: id, Reason: "a reason"})
		}
		return out
	}
	cases := []struct {
		name   string
		rounds []BlockedBriefRound
		want   string
	}{
		{"none", nil, ""},
		{"one", mk("T-1409"), "1 blocked brief round on this goal: T-1409"},
		{"two", mk("T-1402", "T-1409"), "2 blocked brief rounds on this goal: T-1402, T-1409; the next one needs a yes"},
		{"five", mk("T-1", "T-2", "T-3", "T-4", "T-5"), "5 blocked brief rounds on this goal: T-1, T-2, T-3, T-4, T-5; the next one needs a yes"},
		{"seven", mk("T-1", "T-2", "T-3", "T-4", "T-5", "T-6", "T-7"), "7 blocked brief rounds on this goal: T-3, T-4, T-5, T-6, T-7, +2 more; the next one needs a yes"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := BriefRoundsText(tc.rounds); got != tc.want {
				t.Errorf("BriefRoundsText = %q\nwant %q", got, tc.want)
			}
		})
	}

	// The listed ids keep the input order, oldest of the five first.
	if got := BriefRoundsText(mk("T-9", "T-10", "T-11", "T-12", "T-13", "T-14")); !strings.Contains(got, "T-10, T-11, T-12, T-13, T-14, +1 more") {
		t.Errorf("six rounds sentence = %q", got)
	}
}
