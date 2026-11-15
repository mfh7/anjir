package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// TestRunRequireTestsReachesApp: --require-tests parses and reaches app.Run as
// the request's required names.
func TestRunRequireTestsReachesApp(t *testing.T) {
	f := withRunApp(t)
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	t.Chdir(repo)

	if err := cmdRun(context.Background(), []string{"work", "--require-tests", "TestA,TestB"}); err != nil {
		t.Fatalf("cmdRun: %v", err)
	}
	if got := strings.Join(f.req.RequiredTests, ","); got != "TestA,TestB" {
		t.Fatalf("required tests = %q, want TestA,TestB", got)
	}
}

// TestRunRequireTestsRejectedBeforeRepo: a bad name fails while parsing the
// flag, before the repository is looked up or anything is recorded.
func TestRunRequireTestsRejectedBeforeRepo(t *testing.T) {
	thirtyOne := make([]string, 31)
	for i := range thirtyOne {
		thirtyOne[i] = fmt.Sprintf("Test%02d", i)
	}
	for _, tc := range []struct {
		flag, want string
	}{
		{"TestA/Child", "top-level"},
		{"Test-A", "top-level"},
		{"TestA,TestA", "twice"},
		{strings.Join(thirtyOne, ","), "at most 30"},
	} {
		err := cmdRun(context.Background(), []string{"work", "--require-tests", tc.flag})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("--require-tests %q: error = %v, want one containing %q", tc.flag, err, tc.want)
		}
	}
}

// TestRunUsageNamesRequireTests: the run usage line names the flag.
func TestRunUsageNamesRequireTests(t *testing.T) {
	err := cmdRun(context.Background(), nil)
	if err == nil || !strings.Contains(err.Error(), "[--require-tests TestA,TestB]") {
		t.Fatalf("run usage line = %v, want it to name --require-tests", err)
	}
}
