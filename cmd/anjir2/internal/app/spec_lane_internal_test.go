package app

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// specResolveEnv is a bare App, an open ledger and a project, enough to call
// resolveRequest: with a harness in the request no roster and no quota command
// are ever read, so no herdr is built.
type specResolveEnv struct {
	a   *App
	l   *ledger.Ledger
	p   config.Project
	req flow.Request
}

func newSpecResolveEnv(t *testing.T) *specResolveEnv {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	l, err := ledger.Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return &specResolveEnv{
		// A nil Herdr client: resolveRequest must never need one before it
		// refuses or fills the lanes.
		a: New(Opts{Stderr: io.Discard}),
		l: l,
		p: config.Project{TestCmd: "true"},
		req: flow.Request{
			Title:  "Build it",
			Prompt: "build it",
			// The code-writer lane comes from the request here, so no roster.
			Harness: "pi", Model: "m1", Effort: "high",
			Tier: flow.TierSpec, TierReason: "set with --tier",
			// The spec tier resolves its reviewer lane up front; this lane is
			// the request's reviewer flag.
			Reviewer: flow.Lane{Harness: "codex", Model: "rev", Effort: "low"},
		},
	}
}

func (e *specResolveEnv) resolve(t *testing.T) (flow.Request, error) {
	t.Helper()
	return e.a.resolveRequest(context.Background(), e.l, e.p, e.req)
}

// TestSpecResolveProfiles: the spec and plan phases open with the profiles of
// their own seats, while the writer profile stays the code-writer's.
func TestSpecResolveProfiles(t *testing.T) {
	e := newSpecResolveEnv(t)
	e.p.Seats = map[string]config.SeatOverride{
		"spec-writer": {Profile: "SPEC PROFILE"},
		"plan-writer": {Profile: "PLAN PROFILE"},
	}
	got, err := e.resolve(t)
	if err != nil {
		t.Fatalf("resolveRequest: %v", err)
	}
	if want := seatProfile(e.p, seatSpecWriter); got.SpecProfile != want || !strings.HasSuffix(want, ". SPEC PROFILE") || got.PlanProfile != seatProfile(e.p, seatPlanWriter) || !strings.HasSuffix(got.PlanProfile, ". PLAN PROFILE") {
		t.Fatalf("profiles = %q, %q; want the spec-writer and plan-writer profiles", got.SpecProfile, got.PlanProfile)
	}
	if want := seatProfile(e.p, seatWriter); got.WriterProfile != want {
		t.Fatalf("writer profile = %q, want %q", got.WriterProfile, want)
	}
}

// TestSpecResolveLaneFieldByField: the spec lane is the seat.spec-writer
// setting of each field, falling back field by field to the code-writer lane.
func TestSpecResolveLaneFieldByField(t *testing.T) {
	cases := []struct {
		name     string
		settings [][2]string
		want     flow.Lane
	}{
		{
			name: "no setting: the code-writer lane",
			want: flow.Lane{Harness: "pi", Model: "m1", Effort: "high"},
		},
		{
			name:     "model only",
			settings: [][2]string{{"seat.spec-writer.model", "spec-model"}},
			want:     flow.Lane{Harness: "pi", Model: "spec-model", Effort: "high"},
		},
		{
			name:     "effort only",
			settings: [][2]string{{"seat.spec-writer.effort", "low"}},
			want:     flow.Lane{Harness: "pi", Model: "m1", Effort: "low"},
		},
		{
			name: "all three",
			settings: [][2]string{
				{"seat.spec-writer.harness", "codex"},
				{"seat.spec-writer.model", "spec-model"},
				{"seat.spec-writer.effort", "low"},
			},
			want: flow.Lane{Harness: "codex", Model: "spec-model", Effort: "low"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newSpecResolveEnv(t)
			for _, kv := range c.settings {
				if err := e.l.SetSetting(kv[0], kv[1]); err != nil {
					t.Fatalf("SetSetting %s: %v", kv[0], err)
				}
			}
			got, err := e.resolve(t)
			if err != nil {
				t.Fatalf("resolveRequest: %v", err)
			}
			if got.SpecLane != c.want {
				t.Fatalf("SpecLane = %+v, want %+v", got.SpecLane, c.want)
			}
			// The code-writer lane, which the children use, is unchanged.
			if got.Harness != "pi" || got.Model != "m1" || got.Effort != "high" {
				t.Fatalf("code-writer lane = %s/%s/%s, want pi/m1/high", got.Harness, got.Model, got.Effort)
			}
		})
	}
}

// TestSpecResolveRefusesACrossHarnessInheritedModel: a model belongs to the
// harness that knows it, so a spec harness that differs from the code-writer's
// is refused while seat.spec-writer.model is unset, before anything starts. A
// spec harness with its own model, and the same harness with the inherited
// model, are accepted.
func TestSpecResolveRefusesACrossHarnessInheritedModel(t *testing.T) {
	cases := []struct {
		name     string
		settings [][2]string
		want     flow.Lane
		wantErr  bool
	}{
		{
			name:     "different harness, no spec model",
			settings: [][2]string{{"seat.spec-writer.harness", "codex"}},
			wantErr:  true,
		},
		{
			name: "different harness with its own model",
			settings: [][2]string{
				{"seat.spec-writer.harness", "codex"},
				{"seat.spec-writer.model", "rev"},
			},
			want: flow.Lane{Harness: "codex", Model: "rev", Effort: "high"},
		},
		{
			name:     "same harness, inherited model",
			settings: [][2]string{{"seat.spec-writer.harness", "pi"}},
			want:     flow.Lane{Harness: "pi", Model: "m1", Effort: "high"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newSpecResolveEnv(t)
			for _, kv := range c.settings {
				if err := e.l.SetSetting(kv[0], kv[1]); err != nil {
					t.Fatalf("SetSetting %s: %v", kv[0], err)
				}
			}
			got, err := e.resolve(t)
			if c.wantErr {
				if err == nil {
					t.Fatalf("resolveRequest accepted %+v without a spec model", got.SpecLane)
				}
				for _, want := range []string{"seat.spec-writer.model", "codex", "pi"} {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("error = %q, want it to name %q", err, want)
					}
				}
				if got.SpecLane != (flow.Lane{}) {
					t.Errorf("SpecLane = %+v, want none on a refusal", got.SpecLane)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveRequest: %v", err)
			}
			if got.SpecLane != c.want {
				t.Fatalf("SpecLane = %+v, want %+v", got.SpecLane, c.want)
			}
		})
	}
}

// TestSpecResolveNeedsAReviewerUpFront: with no reviewer flag, no reviewer
// setting and no other roster lane, the spec tier is refused before anything
// starts, with the reviewed tier's own message, and the refusal reads no herdr.
func TestSpecResolveNeedsAReviewerUpFront(t *testing.T) {
	e := newSpecResolveEnv(t)
	e.req.Reviewer = flow.Lane{}
	if _, err := e.resolve(t); err == nil {
		t.Fatal("resolveRequest accepted the spec tier without a reviewer lane")
	} else if !strings.Contains(err.Error(), "reviewed tier needs a reviewer") {
		t.Fatalf("error = %v, want the reviewed tier's reviewer message", err)
	}
}

// TestSpecResolveAcceptsReviewerFlags: a reviewer flag is allowed for the spec
// tier, and it fills the reviewer lane the children may use.
func TestSpecResolveAcceptsReviewerFlags(t *testing.T) {
	e := newSpecResolveEnv(t)
	got, err := e.resolve(t)
	if err != nil {
		t.Fatalf("resolveRequest: %v", err)
	}
	if want := e.req.Reviewer; got.Reviewer != want {
		t.Fatalf("Reviewer = %+v, want the flag's lane %+v", got.Reviewer, want)
	}
}

// TestResolveRequestCarriesWriterClaudeHome: the code-writer seat's claude-home
// setting reaches the request; unset gives an empty field.
func TestResolveRequestCarriesWriterClaudeHome(t *testing.T) {
	e := newSpecResolveEnv(t)
	e.req.Tier = flow.TierOneShot
	e.req.Reviewer = flow.Lane{}
	got, err := e.resolve(t)
	if err != nil {
		t.Fatal(err)
	}
	if got.WriterClaudeHome != "" {
		t.Fatalf("unset: WriterClaudeHome = %q, want empty", got.WriterClaudeHome)
	}
	if err := e.l.SetSetting(lanekeys.WriterClaudeHomeKey(config.Project{}), "/profiles/my home"); err != nil {
		t.Fatal(err)
	}
	got, err = e.resolve(t)
	if err != nil {
		t.Fatal(err)
	}
	if got.WriterClaudeHome != "/profiles/my home" {
		t.Fatalf("WriterClaudeHome = %q, want the setting", got.WriterClaudeHome)
	}
}
