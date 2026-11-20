package setup

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/harness"
)

func detectTable() map[string]harness.Harness {
	v := []string{"--version"}
	return map[string]harness.Harness{
		"claude":   {Name: "claude", Cmd: "claude", VersionArgs: v, SuggestedModels: []string{"m1", "m2"}},
		"codex":    {Name: "codex", Cmd: "codex", VersionArgs: v},
		"opencode": {Name: "opencode", Cmd: "opencode", VersionArgs: v},
		"pi":       {Name: "pi", Cmd: "pi", VersionArgs: v, SuggestedModels: []string{"m3"}},
		"omp":      {Name: "omp", Cmd: "omp"},
		"zed":      {Name: "zed", Cmd: "zed", VersionArgs: v},
	}
}

func lookIn(present ...string) func(string) (string, error) {
	return func(cmd string) (string, error) {
		if slices.Contains(present, cmd) {
			return "/bin/" + cmd, nil
		}
		return "", errors.New("not found")
	}
}

func runWith(out map[string]string, fail ...string) func(context.Context, string, ...string) (string, error) {
	return func(_ context.Context, name string, args ...string) (string, error) {
		if slices.Contains(fail, name) {
			return "", errors.New("exit 1")
		}
		return out[name], nil
	}
}

func foundNames(f []FoundHarness) []string {
	var n []string
	for _, h := range f {
		n = append(n, h.Name+" "+h.Version)
	}
	return n
}

func TestDetectHarnessesNoneFound(t *testing.T) {
	isolateHome(t)
	if got := DetectHarnesses(t.Context(), detectTable(), lookIn(), runWith(nil)); len(got) != 0 {
		t.Fatalf("found %v, want none", got)
	}
}

func TestDetectHarnessesFixedOrderAndVersions(t *testing.T) {
	isolateHome(t)
	run := runWith(map[string]string{"pi": "0.7.1\n", "claude": "2.1.325 (Claude Code)\n"})
	got := DetectHarnesses(t.Context(), detectTable(), lookIn("pi", "zed", "claude", "omp"), run)
	// omp has no version_args and zed prints nothing: both are unknown. zed is not in the fixed order, so it comes last.
	want := []string{"claude 2.1.325 (Claude Code)", "pi 0.7.1", "omp unknown", "zed unknown"}
	if g := foundNames(got); !slices.Equal(g, want) {
		t.Fatalf("found = %q, want %q", g, want)
	}
	if got[0].Path != "/bin/claude" || got[0].Cmd != "claude" || !slices.Equal(got[0].SuggestedModels, []string{"m1", "m2"}) {
		t.Errorf("claude = %+v", got[0])
	}
}

func TestDetectHarnessesVersionShapes(t *testing.T) {
	isolateHome(t)
	long := strings.Repeat("é", 100)
	for name, tc := range map[string]struct {
		out  string
		fail bool
		want string
	}{
		"multi-line":     {out: "\n  \n 1.2.3 \nsecond\n", want: "1.2.3"},
		"empty":          {out: "  \n", want: "unknown"},
		"command fails":  {fail: true, want: "unknown"},
		"longer than 80": {out: long + "\n", want: strings.Repeat("é", 80)},
	} {
		t.Run(name, func(t *testing.T) {
			var fail []string
			if tc.fail {
				fail = []string{"pi"}
			}
			got := DetectHarnesses(t.Context(), detectTable(), lookIn("pi"), runWith(map[string]string{"pi": tc.out}, fail...))
			if len(got) != 1 || got[0].Version != tc.want {
				t.Fatalf("found = %+v, want one with version %q", got, tc.want)
			}
		})
	}
}

func TestDetectHarnessesVersionCommandHasDeadline(t *testing.T) {
	isolateHome(t)
	var hasDeadline bool
	run := func(ctx context.Context, name string, args ...string) (string, error) {
		_, hasDeadline = ctx.Deadline()
		return "1", nil
	}
	DetectHarnesses(t.Context(), detectTable(), lookIn("pi"), run)
	if !hasDeadline {
		t.Error("the version command ran without a timeout")
	}
}
