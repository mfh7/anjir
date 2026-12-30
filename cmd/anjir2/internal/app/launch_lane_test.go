package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/quota"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// launchLaneApp is quotaApp with a LookPath that finds every harness, so the
// brief-reviewer and brief-writer seat lanes resolve as installed.
func launchLaneApp(t *testing.T, f *fakeHerdr, stderr io.Writer, q quota.Reader) *app.App {
	t.Helper()
	return app.New(app.Opts{
		Herdr: f, HerdrBin: noRealHerdr, Stderr: stderr, SkipOverrideGuard: true,
		HarnessOverrides: filepath.Join(t.TempDir(), "none.toml"), Quota: q,
		LookPath: func(string) (string, error) { return "/bin/true", nil },
	})
}

// TestLaunchLaneReplacementRecorded: a launch that replaces one of the run's
// own lanes records one launch-lane line per replaced lane in the stored
// request, in pick order: writer, reviewer and brief reviewer at 0 percent,
// under the ask line, a refused login, two replacements at once, no
// replacement, and a brief-writer corrector candidate that falls back with no
// launch line.
func TestLaunchLaneReplacementRecorded(t *testing.T) {
	for _, tc := range []struct {
		name       string
		project    string
		percent    map[string]int
		fails      map[string]error
		req        flow.Request
		want       []string
		wantStderr string
	}{
		{
			name:    "writer lane at 0 percent",
			project: rosterLane("claude", "m1") + rosterLane("pi", "m2"),
			percent: map[string]int{"claude/m1": 0, "pi/m2": 80},
			req:     flow.Request{Title: "WriterZero", Prompt: "work", Harness: "claude", Model: "m1"},
			want:    []string{"launch lane: claude/m1 -> pi/m2: 0 percent left"},
		},
		{
			name:    "writer lane under its ask line",
			project: rosterLane("claude", "m1") + rosterLane("pi", "m2"),
			percent: map[string]int{"claude/m1": 5, "pi/m2": 80},
			req:     flow.Request{Title: "WriterLow", Prompt: "work", Harness: "claude", Model: "m1"},
			want:    []string{"launch lane: claude/m1 -> pi/m2: 5 percent left, under its ask line 10"},
		},
		{
			name:    "writer lane refused login",
			project: rosterLane("claude", "m1") + rosterLane("pi", "m2"),
			percent: map[string]int{"pi/m2": 80},
			fails:   map[string]error{"claude/m1": &quota.LoginRefusedError{Status: 401, Err: errors.New("openai via codex: HTTP 401")}},
			req:     flow.Request{Title: "WriterRefused", Prompt: "work", Harness: "claude", Model: "m1"},
			want:    []string{"launch lane: claude/m1 -> pi/m2: not logged in (HTTP 401)"},
		},
		{
			name:    "reviewer lane at 0 percent",
			project: rosterLane("claude", "m1") + rosterLane("pi", "m2") + rosterLane("codex", "m3"),
			percent: map[string]int{"claude/m1": 80, "pi/m2": 0, "codex/m3": 80},
			req: flow.Request{
				Title: "ReviewerZero", Prompt: "work", Tier: flow.TierReviewed, TierReason: "security",
				Reviewer: flow.Lane{Harness: "pi", Model: "m2"},
			},
			want: []string{"launch lane: pi/m2 -> codex/m3: 0 percent left"},
		},
		{
			name: "brief reviewer lane at 0 percent",
			project: rosterLane("claude", "m1") + `
[seats.brief-reviewer]
harness = "pi"
model = "m2"
lanes = [{ harness = "codex", model = "m3" }]
`,
			percent: map[string]int{"claude/m1": 80, "pi/m2": 0, "codex/m3": 80},
			req:     flow.Request{Title: "BriefZero", Prompt: "work", Harness: "claude", Model: "m1"},
			want:    []string{"launch lane: pi/m2 -> codex/m3: 0 percent left"},
		},
		{
			name:    "writer and reviewer lanes at 0 percent",
			project: rosterLane("claude", "m1") + rosterLane("pi", "m2") + rosterLane("codex", "m3") + rosterLane("pi", "m4"),
			percent: map[string]int{"claude/m1": 0, "pi/m2": 80, "codex/m3": 0, "pi/m4": 80},
			req: flow.Request{
				Title: "BothZero", Prompt: "work", Tier: flow.TierReviewed, TierReason: "security",
				Harness: "claude", Model: "m1", Reviewer: flow.Lane{Harness: "codex", Model: "m3"},
			},
			want: []string{
				"launch lane: claude/m1 -> pi/m2: 0 percent left",
				"launch lane: codex/m3 -> pi/m4: 0 percent left",
			},
		},
		{
			name:    "no replacement",
			project: rosterLane("claude", "m1") + rosterLane("pi", "m2"),
			percent: map[string]int{"claude/m1": 80, "pi/m2": 80},
			req:     flow.Request{Title: "NoReplacement", Prompt: "work", Harness: "claude", Model: "m1"},
		},
		{
			name: "brief-writer corrector candidate falls back",
			project: rosterLane("claude", "w1") + rosterLane("codex", "brev") + `
[seats.brief-reviewer]
harness = "codex"
model = "brev"

[seats.brief-writer]
harness = "pi"
model = "wb-fix"
lanes = [{ harness = "claude", model = "wfix" }]
`,
			percent:    map[string]int{"claude/w1": 80, "codex/brev": 80, "pi/wb-fix": 0, "claude/wfix": 80},
			req:        flow.Request{Title: "CorrectorFallback", Prompt: "work"},
			wantStderr: "quota: pi/wb-fix has 0 percent left; falling back in seat order to claude/wfix",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testenv.TempDir(t)
			var stderr bytes.Buffer
			_, f, repo := rosterRepo(t, "", tc.project, &stderr)
			a := launchLaneApp(t, f, &stderr, newQuotaRead(tc.percent, tc.fails))
			work := workerCommitsAndReports(t, a, repo)
			f.onRun = func(cwd, cmd string) {
				if !strings.Contains(cmd, "read-only reviewer") {
					work(cwd, cmd)
					return
				}
				m := reportRef.FindStringSubmatch(cmd)
				if m == nil {
					t.Fatalf("reviewer command has no report instruction: %s", cmd)
				}
				if err := a.ReportWithRole(repo, m[1], "reviewer", "looks right\nVERDICT: OK"); err != nil {
					t.Fatalf("reviewer report: %v", err)
				}
			}

			if tc.req.Tier == flow.TierReviewed {
				passBrief(t, repo, tc.req.Prompt)
			}
			id, err := a.Run(context.Background(), repo, tc.req)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			l := openLedger(t, repo)
			encoded, _, ok, err := l.TaskRequest(id)
			if err != nil || !ok {
				t.Fatalf("TaskRequest(%s) = %q, %v, %v; want a stored request", id, encoded, ok, err)
			}
			var stored flow.Request
			if err := json.Unmarshal([]byte(encoded), &stored); err != nil {
				t.Fatalf("stored request of %s is not JSON: %v", id, err)
			}
			if !slices.Equal(stored.LaunchLanes, tc.want) {
				t.Errorf("LaunchLanes = %q, want %q", stored.LaunchLanes, tc.want)
			}
			if tc.wantStderr != "" && !strings.Contains(stderr.String(), tc.wantStderr) {
				t.Errorf("stderr = %q, want %q", stderr.String(), tc.wantStderr)
			}
		})
	}
}
