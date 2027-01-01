package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// svQuota is a controllable quota reader: readings and fails override copies,
// percent gives other lanes, and reads counts each lane read.
type svQuota struct {
	readings map[string]quota.Reading
	fails    map[string]error
	percent  map[string]int
	reads    map[string]int
}

func (q *svQuota) Read(_ context.Context, l config.Lane) (quota.Reading, bool, error) {
	id := l.Harness + "/" + l.Model
	if q.reads != nil {
		q.reads[id]++
	}
	if err, ok := q.fails[id]; ok {
		return quota.Reading{}, true, err
	}
	if r, ok := q.readings[id]; ok {
		return r, true, nil
	}
	if p, ok := q.percent[id]; ok {
		return quota.Reading{Percent: p}, true, nil
	}
	return quota.Reading{Percent: 50}, true, nil
}

// svWindow is a not_during window that contains the current time: a fixed
// offset puts now at 12:00 local, inside 00:00-23:59.
func svWindow(t *testing.T) string {
	t.Helper()
	now := time.Now().UTC()
	off := 12*time.Hour - time.Duration(now.Hour())*time.Hour - time.Duration(now.Minute())*time.Minute
	for off >= 12*time.Hour {
		off -= 24 * time.Hour
	}
	for off < -12*time.Hour {
		off += 24 * time.Hour
	}
	sign := "+"
	if off < 0 {
		sign = "-"
		off = -off
	}
	return fmt.Sprintf("Sun-Sat 00:00-23:59 %s%02d:%02d", sign, int(off/time.Hour), int(off%time.Hour/time.Minute))
}

func svRepo(t *testing.T, project string) string {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "test_cmd = \"true\"\n" + project
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

func svApp(t *testing.T, q quota.Reader, missing ...string) *App {
	t.Helper()
	bad := map[string]bool{}
	for _, m := range missing {
		bad[m] = true
	}
	return New(Opts{
		Stderr: io.Discard, Quota: q,
		LookPath: func(cmd string) (string, error) {
			if bad[cmd] {
				return "", errors.New("not installed")
			}
			return "/bin/" + cmd, nil
		},
		HarnessOverrides: filepath.Join(t.TempDir(), "none.toml"),
	})
}

func svLedger(t *testing.T, repo string, settings map[string]string) *ledger.Ledger {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	for k, v := range settings {
		if err := l.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

func svRows(t *testing.T, a *App, repo string) map[string][]string {
	t.Helper()
	var buf bytes.Buffer
	if err := a.SeatViews(context.Background(), repo, &buf); err != nil {
		t.Fatalf("SeatViews: %v", err)
	}
	rows := map[string][]string{}
	name := ""
	for _, line := range strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n") {
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "  ") {
			name = line
			rows[name] = nil
			continue
		}
		rows[name] = append(rows[name], line)
	}
	return rows
}

func svHasLine(t *testing.T, row []string, want string) {
	t.Helper()
	if !slices.Contains(row, want) {
		t.Errorf("row %q lacks %q", row, want)
	}
}

func svNoLineContaining(t *testing.T, row []string, sub string) {
	t.Helper()
	for _, l := range row {
		if strings.Contains(l, sub) {
			t.Errorf("row %q has %q, want none", row, sub)
		}
	}
}

func svTakes(t *testing.T, row []string) string {
	t.Helper()
	for _, l := range row {
		if strings.HasPrefix(l, "  takes: ") {
			return strings.TrimPrefix(l, "  takes: ")
		}
	}
	t.Fatalf("row %q has no takes line", row)
	return ""
}

func svLineContaining(row []string, sub string) string {
	for _, l := range row {
		if strings.Contains(l, sub) {
			return l
		}
	}
	return ""
}

// svLaunchLane calls the launch function the table assigns to a seat on a
// fresh App.
func svLaunchLane(t *testing.T, a *App, l *ledger.Ledger, p config.Project, name string) flow.Lane {
	t.Helper()
	ctx := context.Background()
	s, _ := p.Seat(name)
	def := p.Role(config.RoleWriter)
	switch {
	case name == briefWriterSeat:
		lane, _, err := a.briefWriterLane(ctx, l, p)
		if err != nil {
			t.Fatalf("briefWriterLane: %v", err)
		}
		return lane
	case name == briefReviewerSeat:
		out, err := a.resolveRequest(ctx, l, p, flow.Request{Seat: def, Tier: flow.TierReviewed})
		if err != nil {
			t.Fatalf("resolveRequest for brief-reviewer: %v", err)
		}
		w := flow.Lane{Harness: out.Harness, Model: out.Model, Effort: out.Effort}
		lane, _, reason, err := a.briefSeatLaneResolve(ctx, l, p, w, out.ReviewerSeat, flow.Lane{})
		if err != nil || reason != nil {
			t.Fatalf("briefSeatLaneResolve = lane %+v reason %v err %v", lane, reason, err)
		}
		return lane
	case s.Does == config.DoesWrite:
		out, err := a.resolveRequest(ctx, l, p, flow.Request{Seat: name})
		if err != nil {
			t.Fatalf("resolveRequest %s: %v", name, err)
		}
		return flow.Lane{Harness: out.Harness, Model: out.Model, Effort: out.Effort}
	default:
		v := &seatViewer{p: p}
		if w := v.reviewerWriter(name); w != "" {
			out, err := a.resolveRequest(ctx, l, p, flow.Request{Seat: w, Tier: flow.TierReviewed})
			if err != nil {
				t.Fatalf("resolveRequest reviewer %s through %s: %v", name, w, err)
			}
			return out.Reviewer
		}
		if name == p.Role(config.RoleSpec) {
			out, err := a.resolveRequest(ctx, l, p, flow.Request{Seat: def, Tier: flow.TierSpec})
			if err != nil {
				t.Fatalf("resolveRequest spec for %s: %v", name, err)
			}
			return out.SpecLane
		}
		lane, _, err := a.handLane(ctx, l, p, s, flow.Lane{}, nil, func() error { return errors.New("no lane") })
		if err != nil {
			t.Fatalf("handLane %s: %v", name, err)
		}
		if err := checkSeatModels(p, name, lane); err != nil {
			t.Fatalf("checkSeatModels %s: %v", name, err)
		}
		if err := checkModelTime(p, lane, time.Now()); err != nil {
			t.Fatalf("checkModelTime %s: %v", name, err)
		}
		return lane
	}
}

func TestSeatViewTakesLaunchLane(t *testing.T) {
	const roster = `
[[roster]]
harness = "pi"
model = "m1"

[[roster]]
harness = "pi"
model = "m2"
`
	for _, tc := range []struct {
		name     string
		project  string
		settings map[string]string
		percent  map[string]int
		missing  []string
		compare  []string
		want     map[string]string
	}{
		{
			name:    "roster only",
			project: roster,
			percent: map[string]int{"pi/m1": 80, "pi/m2": 80},
			compare: []string{"code-writer", "code-reviewer"},
			want:    map[string]string{"code-writer": "pi/m1", "code-reviewer": "pi/m2"},
		},
		{
			name:     "stored setting",
			project:  roster,
			settings: map[string]string{"seat.code-writer.harness": "claude", "seat.code-writer.model": "opus"},
			percent:  map[string]int{"claude/opus": 80, "pi/m1": 80, "pi/m2": 80},
			compare:  []string{"code-writer", "code-reviewer"},
			want:     map[string]string{"code-writer": "claude/opus"},
		},
		{
			name: "actor",
			project: roster + `
[[actors]]
name = "ann"
model = "m1"
workstations = ["claude", "pi"]

[seats.code-writer]
actor = "ann"
`,
			percent: map[string]int{"claude/m1": 80, "pi/m1": 80, "pi/m2": 80},
			compare: []string{"code-writer", "code-reviewer"},
			want:    map[string]string{"code-writer": "claude/m1", "code-reviewer": "pi/m2"},
		},
		{
			name: "seat lanes",
			project: roster + `
[seats.extra-writer]
position = "Extra Writer"
duties = "writes"
does = "write"
lanes = [{ harness = "claude", model = "c1" }, { harness = "pi", model = "p1" }]
`,
			percent: map[string]int{"claude/c1": 80, "pi/p1": 80, "pi/m1": 80, "pi/m2": 80},
			compare: []string{"extra-writer", "code-writer", "code-reviewer"},
			want:    map[string]string{"extra-writer": "claude/c1"},
		},
		{
			name: "skipped first lane",
			project: `
[[roster]]
harness = "pi"
model = "m2"

[[roster]]
harness = "pi"
model = "m3"
`,
			settings: map[string]string{"seat.code-writer.harness": "pi", "seat.code-writer.model": "m1"},
			percent:  map[string]int{"pi/m1": 0, "pi/m2": 80, "pi/m3": 80},
			compare:  []string{"code-writer", "code-reviewer"},
			want:     map[string]string{"code-writer": "pi/m2", "code-reviewer": "pi/m3"},
		},
		{
			name: "spec takes its tier model",
			project: `
[[roster]]
harness = "pi"
model = "m1"

[[roster]]
harness = "pi"
model = "rev1"

[seats.spec-writer]
lanes = [{ harness = "pi", model = "m1" }]
`,
			settings: map[string]string{
				"seat.code-writer.harness":    "pi",
				"seat.code-writer.model":      "m1",
				"seat.code-writer.model.spec": "spec2",
			},
			percent: map[string]int{"pi/m1": 80, "pi/spec2": 80, "pi/rev1": 80},
			compare: []string{"code-writer", "code-reviewer", "spec-writer"},
			want:    map[string]string{"spec-writer": "pi/spec2"},
		},
		{
			name: "brief-reviewer skips reviewed writer model",
			project: `
[[roster]]
harness = "pi"
model = "m2"

[[roster]]
harness = "pi"
model = "rev1"

[seats.brief-reviewer]
lanes = [{ harness = "pi", model = "m2" }, { harness = "pi", model = "other" }]
`,
			settings: map[string]string{
				"seat.code-writer.harness":        "pi",
				"seat.code-writer.model":          "m1",
				"seat.code-writer.model.reviewed": "m2",
			},
			percent: map[string]int{"pi/m1": 80, "pi/m2": 80, "pi/rev1": 80, "pi/other": 80},
			compare: []string{"code-writer", "code-reviewer", "brief-reviewer"},
			want:    map[string]string{"brief-reviewer": "pi/other"},
		},
		{
			name: "default writer names another reviewer",
			project: `
[[roster]]
harness = "pi"
model = "rev"

[seats.alt-reviewer]
position = "Alt Reviewer"
duties = "reviews"
does = "review"

[seats.zeta-writer]
position = "Zeta Writer"
duties = "writes"
does = "write"
lanes = [{ harness = "pi", model = "w1" }]

[seats.code-writer]
reviewer = "alt-reviewer"
`,
			percent: map[string]int{"pi/rev": 80, "pi/w1": 80},
			compare: []string{"code-writer", "code-reviewer", "zeta-writer"},
			want:    map[string]string{"code-reviewer": "pi/rev", "zeta-writer": "pi/w1"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := svRepo(t, tc.project)
			var l *ledger.Ledger
			if tc.settings != nil {
				l = svLedger(t, repo, tc.settings)
			}
			q := &svQuota{percent: tc.percent}
			rows := svRows(t, svApp(t, q, tc.missing...), repo)
			p, _, err := config.LoadForRead(repo)
			if err != nil {
				t.Fatal(err)
			}
			if l == nil {
				var err error
				l, err = ledger.Open(filepath.Join(t.TempDir(), "ledger.db"))
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { l.Close() })
			}
			for _, seat := range tc.compare {
				row, ok := rows[seat]
				if !ok {
					t.Fatalf("view has no %q row; rows %v", seat, rows)
				}
				fresh := svApp(t, &svQuota{percent: tc.percent}, tc.missing...)
				want := laneName(svLaunchLane(t, fresh, l, p, seat))
				if got := svTakes(t, row); got != want {
					t.Errorf("%s takes %q, launch takes %q", seat, got, want)
				}
				if w, ok := tc.want[seat]; ok && w != want {
					t.Errorf("%s launch takes %q, want %q", seat, want, w)
				}
			}
		})
	}
}

func TestSeatViewStates(t *testing.T) {
	const lane = `[[roster]]
harness = "pi"
model = "m1"
`
	t.Run("states", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			project string
			q       quota.Reader
			missing []string
			seat    string
			want    string
		}{
			{"harness missing", `[[roster]]
harness = "codex"
model = "m1"
`, &svQuota{percent: map[string]int{"codex/m1": 50}}, []string{"codex"}, "code-writer", "  codex/m1: harness codex is not installed"},
			{"not in models", lane + `
[[roster]]
harness = "pi"
model = "m2"

[seats.code-writer]
models = ["m2"]
`, &svQuota{percent: map[string]int{"pi/m1": 50, "pi/m2": 50}}, nil, "code-writer", "  pi/m1: not in the seat's models"},
			{"not during", lane + "\n[models.\"m1\"]\nnot_during = [\"" + svWindow(t) + "\"]\n", &svQuota{percent: map[string]int{"pi/m1": 50}}, nil, "code-writer", "  pi/m1: not during " + svWindow(t)},
			{"subscription inactive", lane, &svQuota{readings: map[string]quota.Reading{"pi/m1": {Percent: 0, Inactive: true}}}, nil, "code-writer", "  pi/m1: subscription not active"},
			{"login refused", lane, &svQuota{fails: map[string]error{"pi/m1": &quota.LoginRefusedError{Status: 401, Err: errors.New("refused")}}}, nil, "code-writer", "  pi/m1: not logged in (HTTP 401)"},
			{"unreadable", lane, &svQuota{fails: map[string]error{"pi/m1": errors.New("boom")}}, nil, "code-writer", "  pi/m1: unreadable (error), launches with a warning"},
			{"zero percent", lane, &svQuota{percent: map[string]int{"pi/m1": 0}}, nil, "code-writer", "  pi/m1: 0 percent left"},
			{"under ask line", lane, &svQuota{percent: map[string]int{"pi/m1": 5}}, nil, "code-writer", "  pi/m1: 5 percent left, under its ask line 10"},
			{"percent left", lane, &svQuota{percent: map[string]int{"pi/m1": 50}}, nil, "code-writer", "  pi/m1: 50 percent left"},
			{"no quota check", lane, nil, nil, "code-writer", "  pi/m1: no quota check"},
			{"writer's model on reviewer", lane + `
[[roster]]
harness = "pi"
model = "m2"
`, &svQuota{percent: map[string]int{"pi/m1": 80, "pi/m2": 80}}, nil, "code-reviewer", "  pi/m1: the writer's model"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo := svRepo(t, tc.project)
				rows := svRows(t, svApp(t, tc.q, tc.missing...), repo)
				row, ok := rows[tc.seat]
				if !ok {
					t.Fatalf("view has no %q row; rows %v", tc.seat, rows)
				}
				svHasLine(t, row, tc.want)
			})
		}
	})
	t.Run("failover lines", func(t *testing.T) {
		project := lane + `
[seats.code-writer]
failover = [{ harness = "pi", model = "f1" }, { harness = "claude", model = "f2" }]
`
		q := &svQuota{percent: map[string]int{"pi/m1": 80, "pi/f1": 80, "claude/f2": 0}}
		rows := svRows(t, svApp(t, q), svRepo(t, project))
		row := rows["code-writer"]
		svHasLine(t, row, "  failover pi/f1: 80 percent left")
		svHasLine(t, row, "  failover claude/f2: 0 percent left")
		if i, j := slices.Index(row, "  pi/m1: 80 percent left"), slices.Index(row, "  failover pi/f1: 80 percent left"); i < 0 || j <= i {
			t.Errorf("failover lines come after normal lanes: row %q", row)
		}
	})
	t.Run("brief-reviewer skips brief author's model", func(t *testing.T) {
		project := `
[[roster]]
harness = "pi"
model = "m1"

[[roster]]
harness = "pi"
model = "rev"

[seats.brief-reviewer]
lanes = [{ harness = "pi", model = "author" }, { harness = "pi", model = "m1" }]
`
		repo := svRepo(t, project)
		svLedger(t, repo, map[string]string{"seat.brief-writer.model": "author"})
		q := &svQuota{percent: map[string]int{"pi/m1": 80, "pi/rev": 80, "pi/author": 80}}
		row := svRows(t, svApp(t, q), repo)["brief-reviewer"]
		svHasLine(t, row, "  pi/author: the brief author's model")
		svHasLine(t, row, "  pi/m1: 80 percent left")
		if got := svTakes(t, row); got != "pi/m1" {
			t.Errorf("brief-reviewer takes %q, want pi/m1", got)
		}
	})
	t.Run("brief-reviewer skips writer model without brief-writer model", func(t *testing.T) {
		project := `
[[roster]]
harness = "pi"
model = "m1"

[[roster]]
harness = "pi"
model = "rev"

[seats.brief-reviewer]
lanes = [{ harness = "pi", model = "m1" }, { harness = "pi", model = "other" }]
`
		q := &svQuota{percent: map[string]int{"pi/m1": 80, "pi/rev": 80, "pi/other": 80}}
		row := svRows(t, svApp(t, q), svRepo(t, project))["brief-reviewer"]
		svHasLine(t, row, "  pi/m1: the writer's model")
		svHasLine(t, row, "  pi/other: 80 percent left")
		if got := svTakes(t, row); got != "pi/other" {
			t.Errorf("brief-reviewer takes %q, want pi/other", got)
		}
	})
	t.Run("spec skips seat lane on writer model", func(t *testing.T) {
		project := `
[[roster]]
harness = "pi"
model = "m1"

[[roster]]
harness = "pi"
model = "rev"

[seats.spec-writer]
harness = "claude"
model = "s1"
lanes = [{ harness = "pi", model = "m1" }, { harness = "pi", model = "other" }]
`
		q := &svQuota{percent: map[string]int{"pi/m1": 80, "pi/rev": 80, "claude/s1": 0, "pi/other": 80}}
		row := svRows(t, svApp(t, q), svRepo(t, project))["spec-writer"]
		svHasLine(t, row, "  claude/s1: 0 percent left")
		svHasLine(t, row, "  pi/m1: the writer's model")
		svHasLine(t, row, "  pi/other: 80 percent left")
		if got := svTakes(t, row); got != "pi/other" {
			t.Errorf("spec-writer takes %q, want pi/other", got)
		}
	})
	t.Run("spec first lane is writer's own shows no model state", func(t *testing.T) {
		project := `
[[roster]]
harness = "pi"
model = "m1"

[[roster]]
harness = "pi"
model = "rev"

[seats.spec-writer]
lanes = [{ harness = "pi", model = "other" }]
`
		q := &svQuota{percent: map[string]int{"pi/m1": 80, "pi/rev": 80, "pi/other": 80}}
		row := svRows(t, svApp(t, q), svRepo(t, project))["spec-writer"]
		svHasLine(t, row, "  pi/m1: 80 percent left")
		svNoLineContaining(t, row, "the writer's model")
		if got := svTakes(t, row); got != "pi/m1" {
			t.Errorf("spec-writer takes %q, want pi/m1", got)
		}
	})
	t.Run("actor in role seat workstations at zero", func(t *testing.T) {
		project := `
[[actors]]
name = "ann"
model = "m1"
workstations = ["claude"]

[[roster]]
harness = "claude"
model = "m1"

[[roster]]
harness = "pi"
model = "good"

[seats.code-writer]
actor = "ann"
`
		q := &svQuota{percent: map[string]int{"claude/m1": 0, "pi/good": 80}}
		row := svRows(t, svApp(t, q), svRepo(t, project))["code-writer"]
		if svLineContaining(row, "  refused: ") == "" {
			t.Errorf("code-writer row %q lacks refused", row)
		}
		svHasLine(t, row, "  pi/good: 80 percent left; not tried for this seat")
	})
	t.Run("spec actor workstation is first lane and shows no model state", func(t *testing.T) {
		project := `
[[roster]]
harness = "pi"
model = "m1"

[[roster]]
harness = "pi"
model = "m2"

[[actors]]
name = "ann"
model = "m1"
workstations = ["pi"]

[seats.spec-writer]
actor = "ann"
lanes = [{ harness = "pi", model = "m1" }, { harness = "pi", model = "other" }]
`
		row := svRows(t, svApp(t, &svQuota{}), svRepo(t, project))["spec-writer"]
		svHasLine(t, row, "  pi/m1: 50 percent left")
		svHasLine(t, row, "  pi/other: 50 percent left")
		svNoLineContaining(t, row, "the writer's model")
		if got := svTakes(t, row); got != "pi/m1" {
			t.Errorf("spec-writer takes %q, want pi/m1", got)
		}
	})
	t.Run("spec first lane is exempt even when also in lanes", func(t *testing.T) {
		project := `
[[roster]]
harness = "pi"
model = "m1"

[[roster]]
harness = "pi"
model = "rev"

[seats.spec-writer]
lanes = [{ harness = "pi", model = "m1" }, { harness = "pi", model = "other" }]
`
		row := svRows(t, svApp(t, &svQuota{}), svRepo(t, project))["spec-writer"]
		svHasLine(t, row, "  pi/m1: 50 percent left")
		svHasLine(t, row, "  pi/other: 50 percent left")
		svNoLineContaining(t, row, "the writer's model")
		if got := svTakes(t, row); got != "pi/m1" {
			t.Errorf("spec-writer takes %q, want pi/m1", got)
		}
	})
	t.Run("reviewer refused without a reviewer lane still compares writer", func(t *testing.T) {
		project := `
[[roster]]
harness = "pi"
model = "m1"
`
		row := svRows(t, svApp(t, &svQuota{}), svRepo(t, project))["code-reviewer"]
		if svLineContaining(row, "  refused: ") == "" {
			t.Errorf("code-reviewer row %q lacks refused", row)
		}
		svHasLine(t, row, "  pi/m1: the writer's model")
		svNoLineContaining(t, row, "50 percent left")
	})
	t.Run("reviewer refused with reviewer lane at zero still compares writer", func(t *testing.T) {
		project := `
[[roster]]
harness = "pi"
model = "m1"

[[roster]]
harness = "pi"
model = "rev"
`
		q := &svQuota{percent: map[string]int{"pi/rev": 0}}
		row := svRows(t, svApp(t, q), svRepo(t, project))["code-reviewer"]
		if svLineContaining(row, "  refused: ") == "" {
			t.Errorf("code-reviewer row %q lacks refused", row)
		}
		svHasLine(t, row, "  pi/m1: the writer's model")
		svHasLine(t, row, "  pi/rev: 0 percent left")
	})
	t.Run("refused spec still compares writer lane", func(t *testing.T) {
		project := `
[[roster]]
harness = "pi"
model = "m1"

[[roster]]
harness = "pi"
model = "rev"

[seats.spec-writer]
harness = "claude"
model = "s1"
lanes = [{ harness = "pi", model = "m1" }]
`
		q := &svQuota{percent: map[string]int{"claude/s1": 0}}
		row := svRows(t, svApp(t, q), svRepo(t, project))["spec-writer"]
		if svLineContaining(row, "  refused: ") == "" {
			t.Errorf("spec-writer row %q lacks refused", row)
		}
		svHasLine(t, row, "  claude/s1: 0 percent left")
		svHasLine(t, row, "  pi/m1: the writer's model")
	})
	t.Run("refused brief-reviewer still compares writer", func(t *testing.T) {
		project := `
[[roster]]
harness = "pi"
model = "m1"

[seats.brief-reviewer]
lanes = [{ harness = "pi", model = "m1" }]
`
		row := svRows(t, svApp(t, &svQuota{}), svRepo(t, project))["brief-reviewer"]
		if svLineContaining(row, "  refused: ") == "" {
			t.Errorf("brief-reviewer row %q lacks refused", row)
		}
		svHasLine(t, row, "  pi/m1: the writer's model")
	})
	t.Run("brief-writer with only model lists no half lane", func(t *testing.T) {
		project := `
[[roster]]
harness = "pi"
model = "m1"
`
		repo := svRepo(t, project)
		svLedger(t, repo, map[string]string{"seat.brief-writer.model": "author"})
		row := svRows(t, svApp(t, &svQuota{}), repo)["brief-writer"]
		if svLineContaining(row, "  refused: ") == "" {
			t.Errorf("brief-writer row %q lacks refused", row)
		}
		svNoLineContaining(t, row, "/author")
		svNoLineContaining(t, row, "harness  is unknown")
	})
	t.Run("seat with only harness lists no half lane", func(t *testing.T) {
		project := `
[[roster]]
harness = "pi"
model = "m1"

[[roster]]
harness = "pi"
model = "rev"

[seats.doc-writer]
harness = "pi"
lanes = [{ harness = "claude", model = "a" }, { harness = "pi", model = "b" }]
`
		q := &svQuota{reads: map[string]int{}}
		row := svRows(t, svApp(t, q), svRepo(t, project))["doc-writer"]
		if svLineContaining(row, "  refused: ") == "" {
			t.Errorf("doc-writer row %q lacks refused", row)
		}
		svNoLineContaining(t, row, "pi/:")
		if n := q.reads["pi/"]; n != 0 {
			t.Errorf("half lane pi/ read %d times, want 0", n)
		}
	})
}

func TestSeatViewReadOnly(t *testing.T) {
	t.Run("settings decisions and reset unchanged", func(t *testing.T) {
		repo := svRepo(t, laneConfig("m1"))
		l := svLedger(t, repo, map[string]string{"seat.code-writer.harness": "pi", "seat.code-writer.model": "m1"})
		if _, err := l.AddDecision("q", "a", "user", ""); err != nil {
			t.Fatal(err)
		}
		before, err := l.Decisions()
		if err != nil {
			t.Fatal(err)
		}
		reset := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
		q := &svQuota{readings: map[string]quota.Reading{"pi/m1": {Percent: 40, Reset: reset, HasReset: true}}}
		rows := svRows(t, svApp(t, q), repo)
		if got := svTakes(t, rows["code-writer"]); got != "pi/m1" {
			t.Errorf("code-writer takes %q, want pi/m1", got)
		}
		if v, ok, err := l.Setting("seat.code-writer.model"); err != nil || !ok || v != "m1" {
			t.Errorf("setting = %q, %v, %v; want m1 unchanged", v, ok, err)
		}
		if _, ok, err := l.Setting(quotaResetKey(config.Lane{Harness: "pi", Model: "m1"})); err != nil || ok {
			t.Errorf("view stored a reset time: ok %v err %v", ok, err)
		}
		after, err := l.Decisions()
		if err != nil {
			t.Fatal(err)
		}
		if len(after) != len(before) || len(after) == 0 || after[0].ID != before[0].ID || after[0].Answer != before[0].Answer {
			t.Errorf("decisions changed: before %+v after %+v", before, after)
		}
	})
	t.Run("one read per lane for three seats", func(t *testing.T) {
		project := `
[[roster]]
harness = "pi"
model = "rev"

[seats.s1]
position = "S1"
duties = "writes"
does = "write"
lanes = [{ harness = "pi", model = "m1" }]

[seats.s2]
position = "S2"
duties = "writes"
does = "write"
lanes = [{ harness = "pi", model = "m1" }]

[seats.s3]
position = "S3"
duties = "writes"
does = "write"
lanes = [{ harness = "pi", model = "m1" }]
`
		q := &svQuota{percent: map[string]int{"pi/m1": 80, "pi/rev": 80}, reads: map[string]int{}}
		svRows(t, svApp(t, q), svRepo(t, project))
		if n := q.reads["pi/m1"]; n != 1 {
			t.Errorf("pi/m1 read %d times, want 1", n)
		}
	})
	t.Run("no ledger prints and creates no file", func(t *testing.T) {
		root := testenv.TempDir(t)
		repo := svRepo(t, laneConfig("m1"))
		var buf bytes.Buffer
		if err := svApp(t, &svQuota{percent: map[string]int{"pi/m1": 80}}).SeatViews(context.Background(), repo, &buf); err != nil {
			t.Fatalf("SeatViews: %v", err)
		}
		if !strings.Contains(buf.String(), "code-writer\n") || !strings.Contains(buf.String(), "  takes: pi/m1\n") {
			t.Errorf("view output = %q, want the code-writer row and its take", buf.String())
		}
		entries, err := os.ReadDir(filepath.Join(repo, ".anjir2"))
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "project.toml" {
			names := make([]string, len(entries))
			for i, e := range entries {
				names[i] = e.Name()
			}
			t.Errorf(".anjir2 entries = %v, want only project.toml", names)
		}
		temps, err := os.ReadDir(root)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range temps {
			if strings.HasPrefix(e.Name(), "anjir2-seat-view-") {
				t.Errorf("temporary seat view folder left behind: %s", e.Name())
			}
		}
	})
}

func laneConfig(model string) string {
	return "\n[[roster]]\nharness = \"pi\"\nmodel = \"" + model + "\"\n"
}

func TestSeatViewRefusedSeat(t *testing.T) {
	t.Run("refused seat beside a good one", func(t *testing.T) {
		project := `
[[roster]]
harness = "pi"
model = "m1"

[[roster]]
harness = "pi"
model = "rev"

[seats.extra-writer]
position = "Extra Writer"
duties = "writes"
does = "write"
lanes = [{ harness = "claude", model = "ok" }]

[seats.bad-writer]
position = "Bad Writer"
duties = "writes"
does = "write"
lanes = [{ harness = "codex", model = "x" }]
`
		q := &svQuota{percent: map[string]int{"pi/m1": 80, "pi/rev": 80, "claude/ok": 80, "codex/x": 80}}
		rows := svRows(t, svApp(t, q, "codex"), svRepo(t, project))
		bad, ok := rows["bad-writer"]
		if !ok {
			t.Fatalf("view has no bad-writer row; rows %v", rows)
		}
		if svLineContaining(bad, "  refused: ") == "" {
			t.Errorf("bad-writer row %q lacks a refused line", bad)
		}
		svNoLineContaining(t, bad, "takes:")
		good := rows["extra-writer"]
		if got := svTakes(t, good); got != "claude/ok" {
			t.Errorf("extra-writer takes %q, want claude/ok", got)
		}
	})
	t.Run("default writer refused at zero", func(t *testing.T) {
		project := `
[[roster]]
harness = "pi"
model = "m1"

[[roster]]
harness = "pi"
model = "m2"

[seats.spec-writer]
lanes = [{ harness = "pi", model = "s1" }]

[seats.brief-reviewer]
lanes = [{ harness = "pi", model = "b1" }]

[seats.extra-writer]
position = "Extra Writer"
duties = "writes"
does = "write"
lanes = [{ harness = "claude", model = "ok" }]
`
		q := &svQuota{percent: map[string]int{"pi/m1": 0, "pi/m2": 0, "pi/s1": 0, "pi/b1": 0, "claude/ok": 80}}
		rows := svRows(t, svApp(t, q), svRepo(t, project))
		refused := func(seat string) string {
			row, ok := rows[seat]
			if !ok {
				t.Fatalf("view has no %q row; rows %v", seat, rows)
			}
			svNoLineContaining(t, row, "takes:")
			l := svLineContaining(row, "  refused: ")
			if l == "" {
				t.Fatalf("%s row %q lacks a refused line", seat, row)
			}
			return strings.TrimPrefix(l, "  refused: ")
		}
		want := refused("code-writer")
		for _, seat := range []string{"spec-writer", "brief-reviewer"} {
			if got := refused(seat); got != want {
				t.Errorf("%s refused with %q, want the writer's error %q", seat, got, want)
			}
		}
		if got := svTakes(t, rows["extra-writer"]); got != "claude/ok" {
			t.Errorf("extra-writer takes %q, want claude/ok", got)
		}
	})
}
