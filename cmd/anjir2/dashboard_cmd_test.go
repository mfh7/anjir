package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/dashboard"
)

// dashboardCall is one call of the fake loop: its options and its context.
type dashboardCall struct {
	opts dashboard.Options
	ctx  context.Context
}

// fakeDashboard replaces dashboardRun for one test and records each call.
func fakeDashboard(t *testing.T, err error) *[]dashboardCall {
	t.Helper()
	var calls []dashboardCall
	old := dashboardRun
	dashboardRun = func(ctx context.Context, opts dashboard.Options) error {
		if ctx == nil || ctx.Err() != nil {
			t.Errorf("dashboardRun got context %v, want the command's live context", ctx)
		}
		calls = append(calls, dashboardCall{opts, ctx})
		return err
	}
	t.Cleanup(func() { dashboardRun = old })
	return &calls
}

// The flags reach the loop by value; the pair is refused only when both are
// true, so --compact=false --full runs with Full. The loop gets the command's
// context, which execute cancels when the command returns.
func TestDashboardFlags(t *testing.T) {
	cases := []struct {
		args []string
		want dashboard.Options
	}{
		{nil, dashboard.Options{}},
		{[]string{"--compact"}, dashboard.Options{Compact: true}},
		{[]string{"--full"}, dashboard.Options{Full: true}},
		{[]string{"--compact=false", "--full"}, dashboard.Options{Full: true}},
	}
	for _, c := range cases {
		calls := fakeDashboard(t, nil)
		code, out, errOut := executeBoth(t, append([]string{"dashboard"}, c.args...)...)
		if code != 0 || out != "" || errOut != "" {
			t.Errorf("dashboard %q = %d, %q, %q; want 0 and no output", c.args, code, out, errOut)
		}
		if len(*calls) != 1 || (*calls)[0].opts != c.want {
			t.Fatalf("dashboard %q ran %+v, want one run with %+v", c.args, *calls, c.want)
		}
		if err := (*calls)[0].ctx.Err(); !errors.Is(err, context.Canceled) {
			t.Errorf("dashboard %q: the loop's context after the command = %v, want canceled with it", c.args, err)
		}
	}
}

// Both flags true, an unknown flag and a positional argument are usage
// errors: exit 1, the usage line, and the loop never runs.
func TestDashboardUsageErrors(t *testing.T) {
	const want = "anjir2: usage: anjir2 dashboard [--compact | --full]\n"
	for _, args := range [][]string{
		{"--compact", "--full"},
		{"--full", "--compact"},
		{"--compact=true", "--full=true"},
		{"--wide"},
		{"now"},
	} {
		calls := fakeDashboard(t, nil)
		code, out, errOut := executeBoth(t, append([]string{"dashboard"}, args...)...)
		if code != 1 || out != "" || !strings.HasSuffix(errOut, want) {
			t.Errorf("dashboard %q = %d, %q, %q; want exit 1, no stdout, stderr ending %q", args, code, out, errOut, want)
		}
		if len(*calls) != 0 {
			t.Errorf("dashboard %q ran the loop %d times, want 0", args, len(*calls))
		}
	}
}

func TestDashboardRunError(t *testing.T) {
	fakeDashboard(t, errors.New("dashboard: already running"))
	code, out, errOut := executeBoth(t, "dashboard")
	if code != 1 || out != "" || errOut != "anjir2: dashboard: already running\n" {
		t.Errorf("dashboard = %d, %q, %q; want 1, no stdout, the error line", code, out, errOut)
	}
}

// The help names the keys and the read interval the user chose, on the line
// just before the quota line.
func TestDashboardHelpLine(t *testing.T) {
	const line = "  dashboard [--compact | --full]   the quota of every account whose subscription is active, live: q or Ctrl-C quits, r reads now (at most once a minute), a read every 5 minutes\n"
	const next = "  quota [--machine | --seats]"
	i := strings.Index(usage, line)
	if i < 0 || strings.Count(usage, line) != 1 {
		t.Fatalf("usage has the dashboard line %d times, want once:\n%s", strings.Count(usage, line), usage)
	}
	if !strings.HasPrefix(usage[i+len(line):], next) {
		t.Errorf("the line after the dashboard line starts %q, want %q", usage[i+len(line):][:min(len(next), len(usage)-i-len(line))], next)
	}
}
