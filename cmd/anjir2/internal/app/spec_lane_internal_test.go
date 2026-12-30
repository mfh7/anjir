package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/assets"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
	"github.com/mfh7/anjir/v2/internal/testenv"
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
	testenv.Home(t, t.TempDir())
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

// specQuotaEnv is an App whose quota reads pct percent for the spec lane
// claude/m1 and 100 for any other, and a project whose roster holds codex/r1
// and whose spec seat is seat.
func specQuotaEnv(t *testing.T, pct int, seat config.SeatOverride, models map[string]config.ModelOverride) (*App, *ledger.Ledger, *bytes.Buffer, config.Project) {
	t.Helper()
	a, l, stderr := orderEnv(t, nil, orderQuota{"claude/m1": pct}, nil)
	p := config.Project{TestCmd: "true", Roster: []config.Lane{{Harness: "codex", Model: "r1"}}, Seats: map[string]config.SeatOverride{"spec-writer": seat}, Models: models}
	return a, l, stderr, p
}

// TestSpecQuotaFallsBackInSeatLanes: a spec lane with no quota left falls back
// in the spec seat's own lanes, never the roster, past the lane on the
// writer's model and past a lane the seat's models list or a not_during
// window leaves out (D-2634, D-2636).
func TestSpecQuotaFallsBackInSeatLanes(t *testing.T) {
	// A window around noon at an offset where it is noon now.
	utc := time.Now().UTC()
	off := (12*60-(utc.Hour()*60+utc.Minute())+1440+720)%1440 - 720
	sign := "+"
	if off < 0 {
		sign, off = "-", -off
	}
	window := fmt.Sprintf("Sun-Sat 11:00-13:00 %s%02d:%02d", sign, off/60, off%60)
	lanes := []config.SeatLane{{Harness: "pi", Model: "m2"}, {Harness: "claude", Model: "opus"}, {Harness: "pi", Model: "glm"}}
	for _, tc := range []struct {
		name   string
		seat   config.SeatOverride
		models map[string]config.ModelOverride
		want   string
		stderr string
	}{
		{name: "first seat lane", seat: config.SeatOverride{Lanes: lanes}, want: "claude/opus"},
		{name: "models list", seat: config.SeatOverride{Models: []string{"m1", "glm"}, Lanes: lanes}, want: "pi/glm"},
		{name: "not_during window", seat: config.SeatOverride{Lanes: lanes}, models: map[string]config.ModelOverride{"opus": {NotDuring: []string{window}}},
			want: "pi/glm", stderr: "skipped lane: claude/opus: not during " + window},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, l, stderr, p := specQuotaEnv(t, 0, tc.seat, tc.models)
			got, err := a.specQuota(context.Background(), l, p, flow.Lane{Harness: "claude", Model: "m1"}, flow.Lane{Harness: "pi", Model: "m2"}, "spec-writer")
			if err != nil || laneName(got) != tc.want {
				t.Fatalf("specQuota = %s, %v; want %s", laneName(got), err, tc.want)
			}
			for _, want := range []string{"quota: claude/m1 has 0 percent left; falling back in seat order to " + tc.want, tc.stderr} {
				if !strings.Contains(stderr.String(), want) {
					t.Errorf("stderr = %q, want %q", stderr.String(), want)
				}
			}
		})
	}
}

// TestSpecQuotaNoSeatLaneRefuses: a spec lane with no quota left and no spec
// seat lane to take is refused with the cure in the seat's own lanes, never
// filled from the roster; one under its ask line keeps the user's question
// (D-2634, D-2636).
func TestSpecQuotaNoSeatLaneRefuses(t *testing.T) {
	const cure = "quota: claude/m1 has 0 percent left and no seat lane to fall back to: add a lane to the lanes of [seats.spec-writer] in .anjir2/project.toml"
	for _, tc := range []struct {
		name  string
		pct   int
		lanes []config.SeatLane
		want  string
	}{
		{name: "no lanes", want: cure},
		{name: "only the writer's model", lanes: []config.SeatLane{{Harness: "codex", Model: "m2"}}, want: cure},
		{name: "under the ask line", pct: 5, want: "claude/m1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, l, _, p := specQuotaEnv(t, tc.pct, config.SeatOverride{Lanes: tc.lanes}, nil)
			got, err := a.specQuota(context.Background(), l, p, flow.Lane{Harness: "claude", Model: "m1"}, flow.Lane{Harness: "pi", Model: "m2"}, "spec-writer")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("specQuota = %s, %v; want the error %q", laneName(got), err, tc.want)
			}
			var ue *quota.UnderError
			if under := errors.As(err, &ue); under != (tc.pct > 0) {
				t.Errorf("error %v: UnderError %v, want %v", err, under, tc.pct > 0)
			}
		})
	}
}

// TestSpecQuotaEmptySeatLanesKeepUnderError: a spec lane with no quota left
// whose seat lanes are all at 0 percent too gets the pick's all-empty
// *quota.UnderError, which asks the user nothing and carries no cure, and the
// roster is never read (D-2634, D-2636).
func TestSpecQuotaEmptySeatLanesKeepUnderError(t *testing.T) {
	_, l, _, p := specQuotaEnv(t, 0, config.SeatOverride{Lanes: []config.SeatLane{{Harness: "pi", Model: "glm"}}}, nil)
	a, _, _ := orderEnv(t, nil, orderQuota{"claude/m1": 0, "pi/glm": 0}, nil)
	got, err := a.specQuota(context.Background(), l, p, flow.Lane{Harness: "claude", Model: "m1"}, flow.Lane{Harness: "pi", Model: "m2"}, "spec-writer")
	var ue *quota.UnderError
	if !errors.As(err, &ue) || !ue.AllEmpty() || len(ue.Lanes) != 2 {
		t.Fatalf("specQuota = %s, %v; want an all-empty UnderError for claude/m1 and pi/glm", laneName(got), err)
	}
	if strings.Contains(err.Error(), "add a lane") {
		t.Errorf("error %q carries the cure", err)
	}
}

// TestSpecQuotaRefusedLogin: a spec lane whose own login was refused falls
// back in the spec seat's lanes; with none it gets an all-empty
// *quota.UnderError, so the run asks the user nothing and the error carries no
// cure (D-2147, D-2634).
func TestSpecQuotaRefusedLogin(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lanes []config.SeatLane
		want  string
	}{
		{name: "seat lane", lanes: []config.SeatLane{{Harness: "pi", Model: "glm"}}, want: "quota: claude/m1: not logged in (HTTP 401); falling back in seat order to pi/glm"},
		{name: "no seat lane", want: "claude/m1: not logged in (HTTP 401)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, l, _, p := specQuotaEnv(t, 0, config.SeatOverride{Lanes: tc.lanes}, nil)
			var stderr bytes.Buffer
			a := New(Opts{Stderr: &stderr, Quota: newQuotaTable(map[string]int{"pi/glm": 100, "codex/r1": 100}, map[string]error{"claude/m1": refusedLogin(401)})})
			got, err := a.specQuota(context.Background(), l, p, flow.Lane{Harness: "claude", Model: "m1"}, flow.Lane{Harness: "pi", Model: "m2"}, "spec-writer")
			if tc.lanes != nil {
				if err != nil || laneName(got) != "pi/glm" || !strings.Contains(stderr.String(), tc.want) {
					t.Fatalf("specQuota = %s, %v, stderr %q; want pi/glm and %q", laneName(got), err, stderr.String(), tc.want)
				}
				return
			}
			var ue *quota.UnderError
			if !errors.As(err, &ue) || !ue.AllEmpty() || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "add a lane") {
				t.Fatalf("specQuota = %s, %v; want an all-empty UnderError naming %q without the cure", laneName(got), err, tc.want)
			}
		})
	}
}

// specActor is the actor the spec actor tests name in seat.spec-writer.actor.
var specActor = config.Actor{Name: "Sule", Model: "sol", Effort: "max", Workstations: []string{"codex", "pi"}}

// TestSpecResolveActorSetting: seat.spec-writer.actor is the spec seat's own
// lane source, read as every other seat's actor is: the seat.spec-writer.*
// settings win field by field, then the actor's model and its first
// workstation that passes the quota check (D-2634 a, D-2648).
func TestSpecResolveActorSetting(t *testing.T) {
	for _, c := range []struct {
		name     string
		settings [][2]string
		want     flow.Lane
		actor    string
	}{
		{name: "actor only", want: flow.Lane{Harness: "codex", Model: "sol", Effort: "max"}, actor: "Sule"},
		// Another model than the actor's records no actor, as for the writer.
		{name: "model and effort settings win", settings: [][2]string{{"seat.spec-writer.model", "own"}, {"seat.spec-writer.effort", "low"}},
			want: flow.Lane{Harness: "codex", Model: "own", Effort: "low"}},
		{name: "harness setting wins", settings: [][2]string{{"seat.spec-writer.harness", "pi"}},
			want: flow.Lane{Harness: "pi", Model: "sol", Effort: "max"}, actor: "Sule"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newSpecResolveEnv(t)
			e.p.Actors = []config.Actor{specActor}
			for _, kv := range append([][2]string{{"seat.spec-writer.actor", "Sule"}}, c.settings...) {
				if err := e.l.SetSetting(kv[0], kv[1]); err != nil {
					t.Fatalf("SetSetting %s: %v", kv[0], err)
				}
			}
			got, err := e.resolve(t)
			if err != nil {
				t.Fatalf("resolveRequest: %v", err)
			}
			if got.SpecLane != c.want || got.SpecActor != c.actor {
				t.Fatalf("SpecLane = %+v, actor %q; want %+v, %q", got.SpecLane, got.SpecActor, c.want, c.actor)
			}
			if got.Harness != "pi" || got.Model != "m1" || got.Effort != "high" {
				t.Fatalf("code-writer lane = %s/%s/%s, want pi/m1/high", got.Harness, got.Model, got.Effort)
			}
		})
	}
}

// TestSpecResolveActorUnknownRefused: a seat.spec-writer.actor that names no
// actor of the project is refused before anything starts.
func TestSpecResolveActorUnknownRefused(t *testing.T) {
	e := newSpecResolveEnv(t)
	if err := e.l.SetSetting("seat.spec-writer.actor", "Nobody"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.resolve(t); err == nil || !strings.Contains(err.Error(), `unknown actor "Nobody"`) {
		t.Fatalf("resolveRequest error = %v, want the unknown actor refusal", err)
	}
}

// TestSpecActorEmptyFallsBackInSeatLanes: a spec actor with no workstation
// that passes the quota check falls back only in the spec seat's own lanes,
// never the roster (D-2634 a).
func TestSpecActorEmptyFallsBackInSeatLanes(t *testing.T) {
	a, l, stderr := orderEnv(t, nil, orderQuota{"codex/sol": 0, "pi/sol": 0}, map[string]string{"seat.spec-writer.actor": "Sule"})
	e := newSpecResolveEnv(t)
	p := config.Project{TestCmd: "true", Roster: []config.Lane{{Harness: "codex", Model: "r1"}}, Actors: []config.Actor{specActor},
		Seats: map[string]config.SeatOverride{"spec-writer": {Lanes: []config.SeatLane{{Harness: "claude", Model: "opus"}}}}}
	got, err := a.resolveRequest(context.Background(), l, p, e.req)
	if err != nil || laneName(got.SpecLane) != "claude/opus" || got.SpecActor != "" {
		t.Fatalf("resolveRequest = %s, actor %q, %v; want the spec seat lane claude/opus, no actor", laneName(got.SpecLane), got.SpecActor, err)
	}
	if want := "falling back in seat order to claude/opus"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
}

// TestSpecActorSecondWorkstation: a spec actor whose first workstation has no
// quota left runs on its second one.
func TestSpecActorSecondWorkstation(t *testing.T) {
	a, l, _ := orderEnv(t, nil, orderQuota{"codex/sol": 0}, map[string]string{"seat.spec-writer.actor": "Sule"})
	e := newSpecResolveEnv(t)
	p := config.Project{TestCmd: "true", Actors: []config.Actor{specActor}}
	got, err := a.resolveRequest(context.Background(), l, p, e.req)
	if want := (flow.Lane{Harness: "pi", Model: "sol", Effort: "max"}); err != nil || got.SpecLane != want {
		t.Fatalf("resolveRequest = %+v, %v; want %+v", got.SpecLane, err, want)
	}
}

// TestSpecActorRoleSeatFallsBackInSeatLanes: when [roles] spec names the
// seat that also fills the writer or reviewer role, a spec actor with no
// workstation left still falls back in that seat's own lanes, never the
// roster (D-2634 a, D-2668).
func TestSpecActorRoleSeatFallsBackInSeatLanes(t *testing.T) {
	for _, seat := range []string{"code-writer", "code-reviewer"} {
		t.Run(seat, func(t *testing.T) {
			a, l, stderr := orderEnv(t, nil, orderQuota{"codex/sol": 0, "pi/sol": 0}, map[string]string{"seat." + seat + ".actor": "Sule"})
			e := newSpecResolveEnv(t)
			p := config.Project{TestCmd: "true", Roster: []config.Lane{{Harness: "codex", Model: "r1"}}, Actors: []config.Actor{specActor},
				Roles: assets.Roles{Spec: seat}, Seats: map[string]config.SeatOverride{seat: {Lanes: []config.SeatLane{{Harness: "claude", Model: "opus"}}}}}
			got, err := a.resolveRequest(context.Background(), l, p, e.req)
			if err != nil || laneName(got.SpecLane) != "claude/opus" {
				t.Fatalf("resolveRequest = %s, %v; want the seat lane claude/opus", laneName(got.SpecLane), err)
			}
			if want := "falling back in seat order to claude/opus"; !strings.Contains(stderr.String(), want) {
				t.Errorf("stderr = %q, want %q", stderr, want)
			}
		})
	}
}

// TestSpecResolveFileFields: the [seats.spec-writer] fields are the spec
// seat's own lane source, between its settings and the code-writer lane
// (D-2634 a, D-2666).
func TestSpecResolveFileFields(t *testing.T) {
	for _, c := range []struct {
		name     string
		roles    assets.Roles
		seat     string
		file     config.SeatOverride
		settings [][2]string
		want     flow.Lane
	}{
		{name: "all three from the file", file: config.SeatOverride{Harness: "codex", Model: "rev", Effort: "low"},
			want: flow.Lane{Harness: "codex", Model: "rev", Effort: "low"}},
		{name: "file model only", file: config.SeatOverride{Model: "fm"},
			want: flow.Lane{Harness: "pi", Model: "fm", Effort: "high"}},
		{name: "file effort only", file: config.SeatOverride{Effort: "low"},
			want: flow.Lane{Harness: "pi", Model: "m1", Effort: "low"}},
		{name: "settings win over the file", file: config.SeatOverride{Harness: "codex", Model: "rev", Effort: "low"},
			settings: [][2]string{{"seat.spec-writer.harness", "pi"}, {"seat.spec-writer.model", "own"}, {"seat.spec-writer.effort", "max"}},
			want:     flow.Lane{Harness: "pi", Model: "own", Effort: "max"}},
		{name: "file harness with the setting model", file: config.SeatOverride{Harness: "codex"},
			settings: [][2]string{{"seat.spec-writer.model", "rev"}},
			want:     flow.Lane{Harness: "codex", Model: "rev", Effort: "high"}},
		// [roles] spec on the code-writer seat reads that seat's table, the
		// table its seat.code-writer.* settings already come from.
		{name: "roles spec on the code-writer seat", roles: assets.Roles{Spec: "code-writer"}, seat: "code-writer",
			file: config.SeatOverride{Model: "fm"}, want: flow.Lane{Harness: "pi", Model: "fm", Effort: "high"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newSpecResolveEnv(t)
			seat := lanekeys.FirstSet(c.seat, "spec-writer")
			e.p.Roles = c.roles
			e.p.Seats = map[string]config.SeatOverride{seat: c.file}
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
			if got.Harness != "pi" || got.Model != "m1" || got.Effort != "high" {
				t.Fatalf("code-writer lane = %s/%s/%s, want pi/m1/high", got.Harness, got.Model, got.Effort)
			}
		})
	}
}

// fileHarnessRefusal resolves a spec seat whose file harness differs from the
// code-writer's and has no model, and returns the refusal.
func fileHarnessRefusal(t *testing.T, roles assets.Roles) error {
	t.Helper()
	e := newSpecResolveEnv(t)
	e.p.Roles = roles
	e.p.Seats = map[string]config.SeatOverride{"spec-writer": {Harness: "codex"}}
	got, err := e.resolve(t)
	if err == nil {
		t.Fatalf("resolveRequest accepted %+v without a spec model", got.SpecLane)
	}
	for _, want := range []string{`harness in [seats.spec-writer] is "codex"`, `"pi"`, "set model in [seats.spec-writer] in .anjir2/project.toml"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to name %q", err, want)
		}
	}
	return err
}

func TestSpecResolveFileHarnessNeedsModel(t *testing.T) {
	fileHarnessRefusal(t, assets.Roles{})
}

// TestSpecResolveFileHarnessSharedPlanSeat: when [roles] spec and plan name
// the same seat, seat.<seat>.model is refused (checkSeatSetting), so the
// refusal names only the file's model key as its cure.
func TestSpecResolveFileHarnessSharedPlanSeat(t *testing.T) {
	err := fileHarnessRefusal(t, assets.Roles{Spec: "spec-writer", Plan: "spec-writer"})
	if strings.Contains(err.Error(), "anjir2 set") {
		t.Errorf("error = %q, want no anjir2 set cure", err)
	}
}

// TestSpecResolveFileActor: setting over file, as TestRunActorSettingWinsOverFile
// pins for the code-writer.
func TestSpecResolveFileActor(t *testing.T) {
	opick := config.Actor{Name: "Opick", Model: "opus", Workstations: []string{"claude"}}
	for _, c := range []struct {
		name, setting, actor string
		want                 flow.Lane
	}{
		{name: "file actor", actor: "Opick", want: flow.Lane{Harness: "claude", Model: "opus", Effort: "high"}},
		{name: "setting wins over the file", setting: "Sule", actor: "Sule", want: flow.Lane{Harness: "codex", Model: "sol", Effort: "max"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newSpecResolveEnv(t)
			e.p.Actors = []config.Actor{specActor, opick}
			e.p.Seats = map[string]config.SeatOverride{"spec-writer": {Actor: "Opick", Effort: "high"}}
			if c.setting != "" {
				if err := e.l.SetSetting("seat.spec-writer.actor", c.setting); err != nil {
					t.Fatal(err)
				}
			}
			got, err := e.resolve(t)
			if err != nil {
				t.Fatalf("resolveRequest: %v", err)
			}
			if got.SpecLane != c.want || got.SpecActor != c.actor {
				t.Fatalf("SpecLane = %+v, actor %q; want %+v, %s", got.SpecLane, got.SpecActor, c.want, c.actor)
			}
		})
	}
}

// TestSpecFileActorEmptyFallsBackInSeatLanes: D-2634 a for a file actor.
func TestSpecFileActorEmptyFallsBackInSeatLanes(t *testing.T) {
	a, l, stderr := orderEnv(t, nil, orderQuota{"codex/sol": 0, "pi/sol": 0}, nil)
	e := newSpecResolveEnv(t)
	p := config.Project{TestCmd: "true", Roster: []config.Lane{{Harness: "codex", Model: "r1"}}, Actors: []config.Actor{specActor},
		Seats: map[string]config.SeatOverride{"spec-writer": {Actor: "Sule", Lanes: []config.SeatLane{{Harness: "claude", Model: "opus"}}}}}
	got, err := a.resolveRequest(context.Background(), l, p, e.req)
	if err != nil || laneName(got.SpecLane) != "claude/opus" || got.SpecActor != "" {
		t.Fatalf("resolveRequest = %s, actor %q, %v; want the spec seat lane claude/opus, no actor", laneName(got.SpecLane), got.SpecActor, err)
	}
	if want := "falling back in seat order to claude/opus"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
}
