package main

import (
	"context"
	"slices"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
)

// TestNoBriefRoundRefusals: every repo-free refusal of --no-brief-round is
// reported with the same exact text by run and by the brief check, with no App
// call; the two valid lines reach the request with NoBriefRound true.
func TestNoBriefRoundRefusals(t *testing.T) {
	f := withRunApp(t)
	briefRepo(t)
	ctx := context.Background()

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"brief-only", []string{"work", "--no-brief-round", "--brief-only"},
			"run: --no-brief-round and --brief-only do not go together: --brief-only runs only the brief round this flag skips"},
		{"brief-fixed", []string{"work", "--no-brief-round", "--brief-fixed", "T-1"},
			"run: --no-brief-round and --brief-fixed do not go together: --brief-fixed already skips the brief round"},
		{"merge", []string{"work", "--no-brief-round", "--merge", "main"},
			"run: --no-brief-round and --merge do not go together: a merge is not a one-file change"},
		{"reviewer-harness", []string{"work", "--no-brief-round", "--reviewer-harness", "pi"},
			"run: --no-brief-round and --reviewer-harness do not go together: on the one-shot tier that flag names only the brief round's lane"},
		{"reviewer-model", []string{"work", "--no-brief-round", "--reviewer-model", "test/model"},
			"run: --no-brief-round and --reviewer-model do not go together: on the one-shot tier that flag names only the brief round's lane"},
		{"reviewer-effort", []string{"work", "--no-brief-round", "--reviewer-effort", "high"},
			"run: --no-brief-round and --reviewer-effort do not go together: on the one-shot tier that flag names only the brief round's lane"},
		{"tier reviewed", []string{"work", "--no-brief-round", "--tier", "reviewed"},
			"run: --no-brief-round needs the one-shot tier: the resolved tier is reviewed"},
		{"facts security", []string{"work", "--no-brief-round", "--facts", "security"},
			"run: --no-brief-round needs the one-shot tier: the resolved tier is reviewed"},
		{"no scope", []string{"work", "--no-brief-round"},
			"run: --no-brief-round takes exactly one --scope path: the one file the change touches"},
		{"two scope paths with --new outside", []string{"work", "--no-brief-round", "--scope", "a.go,base.txt", "--new", "new.go"},
			"run: --no-brief-round takes exactly one --scope path: the one file the change touches"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f.req = flow.Request{}
			err := cmdRun(ctx, tc.args)
			if err == nil || err.Error() != tc.want || f.req.Prompt != "" {
				t.Fatalf("cmdRun(%q) = %v, request %+v; want exactly %q and no App call", tc.args, err, f.req, tc.want)
			}
			_, errs := briefParse(tc.args)
			if len(errs) != 1 || errs[0].Error() != tc.want {
				t.Fatalf("briefParse(%q) errors = %v, want exactly %q", tc.args, errs, tc.want)
			}
		})
	}

	for _, tc := range []struct {
		name  string
		args  []string
		scope []string
	}{
		{"tracked file", []string{"work", "--no-brief-round", "--scope", "a.go"}, []string{"a.go"}},
		{"new file", []string{"work", "--no-brief-round", "--scope", "new.go", "--new", "new.go"}, []string{"new.go"}},
	} {
		t.Run("valid "+tc.name, func(t *testing.T) {
			f.req = flow.Request{}
			if err := cmdRun(ctx, tc.args); err != nil {
				t.Fatalf("cmdRun(%q): %v", tc.args, err)
			}
			if !f.req.NoBriefRound || !slices.Equal(f.req.Scope, tc.scope) {
				t.Fatalf("request NoBriefRound = %v, Scope = %q; want true and %q", f.req.NoBriefRound, f.req.Scope, tc.scope)
			}
			if _, errs := briefParse(tc.args); len(errs) != 0 {
				t.Fatalf("briefParse(%q) errors = %v, want none", tc.args, errs)
			}
		})
	}
}
