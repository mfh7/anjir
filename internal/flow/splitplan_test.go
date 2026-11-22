package flow

import (
	"reflect"
	"testing"
	"time"
)

// TestPlanSplitParts: the test files go to part B and the rest to part A, each
// with sorted paths and its lines summed, under a Go glob and under
// any-language globs.
func TestPlanSplitParts(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]int
		globs []string
		a, b  splitPart
	}{
		{
			name: "go glob",
			files: map[string]int{
				"internal/a.go":      30,
				"internal/a_test.go": 50,
				"docs/x.md":          5,
				"b.bin":              0,
				"pkg/z_test.go":      10,
			},
			globs: []string{"**/*_test.go"},
			a:     splitPart{paths: []string{"b.bin", "docs/x.md", "internal/a.go"}, lines: 35},
			b:     splitPart{paths: []string{"internal/a_test.go", "pkg/z_test.go"}, lines: 60},
		},
		{
			name: "any language",
			files: map[string]int{
				"app/m.py":      20,
				"app/test_m.py": 9,
				"tests/e2e.js":  4,
			},
			globs: []string{"**/test_*.py", "tests/**"},
			a:     splitPart{paths: []string{"app/m.py"}, lines: 20},
			b:     splitPart{paths: []string{"app/test_m.py", "tests/e2e.js"}, lines: 13},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, b, noSplit := planSplit(c.files, c.globs)
			if noSplit != "" {
				t.Fatalf("planSplit noSplit = %q, want none", noSplit)
			}
			if !reflect.DeepEqual(a, c.a) {
				t.Fatalf("planSplit A = %+v, want %+v", a, c.a)
			}
			if !reflect.DeepEqual(b, c.b) {
				t.Fatalf("planSplit B = %+v, want %+v", b, c.b)
			}
		})
	}
}

// TestPlanSplitNoSplit: each reason no split helps is named, and the parts are
// filled anyway.
func TestPlanSplitNoSplit(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]int
		globs []string
		want  string
	}{
		{name: "nil globs", files: map[string]int{"a.go": 1}, globs: nil, want: "test globs are off"},
		{name: "empty globs", files: map[string]int{"a.go": 1}, globs: []string{}, want: "test globs are off"},
		{name: "only code files", files: map[string]int{"internal/a.go": 10}, globs: []string{"**/*_test.go"}, want: "no changed file matches the test globs"},
		{name: "no files", files: map[string]int{}, globs: []string{"**/*_test.go"}, want: "no changed file matches the test globs"},
		{name: "only test files", files: map[string]int{"internal/a_test.go": 10}, globs: []string{"**/*_test.go"}, want: "every changed file matches the test globs"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, b, noSplit := planSplit(c.files, c.globs)
			if noSplit != c.want {
				t.Fatalf("planSplit noSplit = %q, want %q", noSplit, c.want)
			}
			wantLines := 0
			for _, n := range c.files {
				wantLines += n
			}
			if a.lines+b.lines != wantLines {
				t.Fatalf("planSplit dropped the counts: A %+v, B %+v, want %d lines", a, b, wantLines)
			}
		})
	}
}

// TestFitSplitOrder: the first lane in order, primary then alternatives, that
// is free and whose cap covers the larger part, a cap of 0 covering anything.
func TestFitSplitOrder(t *testing.T) {
	a, b := splitPart{lines: 300}, splitPart{lines: 500}
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	offA := func(model string, now time.Time) (string, bool) {
		if model == "m-a" {
			return "22:00-06:00", true
		}
		return "", false
	}
	cases := []struct {
		name    string
		caps    map[string]int
		off     func(model string, now time.Time) (string, bool)
		blocked map[string]laneBlock
		want    Lane
	}{
		{name: "primary fits", caps: map[string]int{"m-a": 600}, want: laneA},
		{name: "alternative fits", caps: map[string]int{"m-a": 100, "m-b": 600}, want: laneB},
		{name: "cap 0 covers anything", caps: map[string]int{"m-a": 100, "m-b": 400}, want: laneC},
		{name: "equal cap fits", caps: map[string]int{"m-a": 500}, want: laneA},
		{name: "primary off", caps: map[string]int{}, off: offA, want: laneB},
		{name: "alternative blocked", caps: map[string]int{"m-a": 100}, blocked: map[string]laneBlock{laneID(laneB): {}}, want: laneC},
		{name: "nil off and blocked", caps: map[string]int{}, want: laneA},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lane, noSplit, ok := fitSplit(laneA, []Lane{laneB, laneC}, c.caps, c.off, now, c.blocked, a, b)
			if !ok || noSplit != "" {
				t.Fatalf("fitSplit = %v, %q, %v; want %v", lane, noSplit, ok, c.want)
			}
			if lane != c.want {
				t.Fatalf("fitSplit lane = %v, want %v", lane, c.want)
			}
		})
	}
}

// TestFitSplitNoFit: no free lane and no covering cap are named apart, and a
// blocked lane is not returned even when its cap would cover.
func TestFitSplitNoFit(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	offAll := func(model string, now time.Time) (string, bool) { return "22:00-06:00", true }

	lane, noSplit, ok := fitSplit(laneA, []Lane{laneB, laneC}, map[string]int{"m-a": 100, "m-b": 200, "m-c": 300}, nil, now, nil, splitPart{lines: 700}, splitPart{lines: 20})
	if ok || noSplit != "the larger part has 700 changed lines and no free lane's cap covers it" {
		t.Fatalf("fitSplit over cap = %v, %q, %v", lane, noSplit, ok)
	}

	blocked := map[string]laneBlock{laneID(laneA): {}, laneID(laneB): {}, laneID(laneC): {}}
	lane, noSplit, ok = fitSplit(laneA, []Lane{laneB, laneC}, map[string]int{}, nil, now, blocked, splitPart{lines: 700}, splitPart{lines: 20})
	if ok || noSplit != "no reviewer lane is free (off or blocked)" {
		t.Fatalf("fitSplit blocked = %v, %q, %v", lane, noSplit, ok)
	}

	lane, noSplit, ok = fitSplit(laneA, []Lane{laneB, laneC}, map[string]int{}, offAll, now, nil, splitPart{lines: 700}, splitPart{lines: 20})
	if ok || noSplit != "no reviewer lane is free (off or blocked)" {
		t.Fatalf("fitSplit off = %v, %q, %v", lane, noSplit, ok)
	}

	lane, noSplit, ok = fitSplit(laneA, []Lane{laneB, laneC}, map[string]int{"m-a": 600, "m-b": 100, "m-c": 100}, nil, now, map[string]laneBlock{laneID(laneA): {}}, splitPart{lines: 500}, splitPart{lines: 10})
	if ok || lane == laneA {
		t.Fatalf("fitSplit returned the blocked lane %v, %q, %v", lane, noSplit, ok)
	}
	if noSplit != "the larger part has 500 changed lines and no free lane's cap covers it" {
		t.Fatalf("fitSplit blocked primary noSplit = %q", noSplit)
	}
}
