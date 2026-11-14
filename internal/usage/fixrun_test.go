package usage

import (
	"testing"
	"time"
)

// TestFixRunWindowsKeepTheTaskTotal pins the token accounting of the flow's new
// run rows: the writer's run ends when its report is consumed, and a fix round
// is a new run whose window starts there. Measuring the same session data with
// the old single window and with the new two windows gives the SAME task total,
// because a call belongs to exactly one span, and each call is counted once.
func TestFixRunWindowsKeepTheTaskTotal(t *testing.T) {
	home := t.TempDir()
	cwd := "/work/wt/T-1"
	base := time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC)
	at := func(s int) string { return base.Add(time.Duration(s) * time.Second).Format(time.RFC3339Nano) }
	writePiSession(t, home, cwd,
		modelLine("w1", at(5), "glm", 10),  // the writer's call
		modelLine("w2", at(15), "glm", 7),  // another writer call, before its report
		modelLine("f1", at(25), "glm", 15), // the fix round's call
		modelLine("f2", at(35), "glm", 3),  // another fix call
		// The call written exactly when the writer's report was consumed: that
		// moment is the writer run's end AND the fix run's start, so the two
		// windows both cover it and the seen set must count it once.
		modelLine("edge", at(20), "glm", 5),
	)
	loc := Locator{Home: home}
	total := func(spans []Span) int64 {
		t.Helper()
		tokens, errs := loc.MeasureSpans(cwd, spans)
		var sum int64
		for i, tok := range tokens {
			if errs[i] != nil {
				t.Fatalf("span %d: %v", i, errs[i])
			}
			sum += tok.Input
		}
		return sum
	}

	// Before the change: one run, its window open across both rounds.
	single := []Span{{Harness: "pi", Model: "glm", From: base, To: base.Add(time.Minute)}}
	want := total(single)
	if want != 40 {
		t.Fatalf("single-window total = %d, want 40", want)
	}

	// After the change: the writer's run and the fix run, their windows meeting
	// at the report that ended the first.
	split := []Span{
		{Harness: "pi", Model: "glm", From: base, To: base.Add(20 * time.Second)},
		{Harness: "pi", Model: "glm", From: base.Add(20 * time.Second), To: base.Add(time.Minute)},
	}
	if got := total(split); got != want {
		t.Fatalf("split-window total = %d, want %d: the fix run must not change the task total", got, want)
	}
	tokens, errs := loc.MeasureSpans(cwd, split)
	for i, err := range errs {
		if err != nil {
			t.Fatalf("span %d: %v", i, err)
		}
	}
	if tokens[0].Input != 22 || tokens[1].Input != 18 {
		t.Fatalf("split input = %d and %d, want 22 for the writer and 18 for the fix (the boundary call counted once, in the first span)", tokens[0].Input, tokens[1].Input)
	}
}
