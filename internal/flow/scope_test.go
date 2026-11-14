package flow

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestParseScopeAcceptsAndCleans(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"frontend/", []string{"frontend"}},
		{"frontend/,README.md", []string{"frontend", "README.md"}},
		{" tally/ , docs//api.md ", []string{"tally", "docs/api.md"}},
	} {
		got, err := ParseScope(tc.in)
		if err != nil {
			t.Errorf("ParseScope(%q): %v", tc.in, err)
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("ParseScope(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseScopeRefusesBadEntries(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"/etc/passwd", "absolute"},
		{"frontend/,/abs", "absolute"},
		{"../x", "contains .."},
		{"a/../../b", "contains .."},
		{"a/../b", "contains .."},
		{"a,,b", "empty path"},
		{"a, ", "empty path"},
		{".", "whole repository"},
		{"./", "whole repository"},
		{`C:\outside`, "backslash"},
		{`frontend\..\backend`, "backslash"},
		{`frontend\src`, "backslash"},
		{"C:/outside", "drive-qualified"},
		{"z:x", "drive-qualified"},
	} {
		if _, err := ParseScope(tc.in); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("ParseScope(%q) error = %v, want one containing %q", tc.in, err, tc.want)
		}
	}
}

func TestInScopeHoldsPathsAtBoundaries(t *testing.T) {
	frontend := []string{"frontend"}
	for file, want := range map[string]bool{
		"frontend/src/a.ts": true,
		"frontend/x":        true,
		"tally/db.py":       false,
		"frontend-evil/x":   false,
		"myfrontend/x":      false,
	} {
		if got := inScope(frontend, file); got != want {
			t.Errorf("inScope(frontend/, %q) = %v, want %v", file, got, want)
		}
	}
	readme := []string{"README.md"}
	if !inScope(readme, "README.md") || inScope(readme, "README.md.bak") || inScope(readme, "docs/README.md") {
		t.Error("a file scope must match that file exactly")
	}
	if !inScope(nil, "anything/at/all") {
		t.Error("an empty scope must hold every path")
	}
}

func TestOutOfScopeKeepsChangedOrder(t *testing.T) {
	got, _, _ := offLimits([]string{"frontend/"}, nil, []string{"tally/db.py", "frontend/a.ts", "README.md"})
	if want := []string{"tally/db.py", "README.md"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("outOfScope = %q, want %q", got, want)
	}
}

// TestRunRefusesBadScopeBeforeSideEffects: a scope that fails validation stops
// Run before a task is created, a worktree is added or a pane is opened.
func TestRunRefusesBadScopeBeforeSideEffects(t *testing.T) {
	e := newEnv(t)
	_, err := Run(context.Background(), e.deps, e.repo, e.project, scoped("../escape"))
	if err == nil || !strings.Contains(err.Error(), "contains ..") {
		t.Fatalf("Run error = %v, want the scope refused", err)
	}
	if len(e.git.worktrees) != 0 || e.herdr.panes != 0 || e.git.changes != 0 {
		t.Fatalf("side effects before refusal: worktrees %v, panes %d, changed-file checks %d",
			e.git.worktrees, e.herdr.panes, e.git.changes)
	}
}
