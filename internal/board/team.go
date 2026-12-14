package board

import (
	"context"
	"errors"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/seatbg"
)

// PaneStatus is the status of one pane as reported by a probe.
type PaneStatus struct {
	Exists   bool
	HasAgent bool
	Status   string
}

// PaneProbe reads the state of a pane. A nil probe means "no herdr".
// The State method returns an error when the probe fails to read the pane.
type PaneProbe interface {
	State(ctx context.Context, pane string) (PaneStatus, error)
}

// Member is one member of the board's team, drawn on the seat strip.
type Member struct {
	Seat string // the seat that fills the row, as a run records it
	// Role is the role the seat fills: RoleManager, RoleArchitect, RoleWriter
	// or RoleReviewer, empty for any other seat.
	Role  string
	Agent string // the harness: claude, pi, etc.
	Model string // the model name; for manager/architect the observed or else the configured one, empty when neither
	// ModelSource says where Model of a manager or architect comes from:
	// "observed", "configured", or "" when there is no model (not observed).
	// Worker rows leave it empty: their model comes from the run.
	ModelSource string
	Actor       string // the actor's name, empty when none applies
	Pane        string // the pane id, empty for idle seats without a pane
	State       string // working, idle, blocked, done, waiting (bg), unknown, gone, no agent
	// Background is what a waiting (bg) seat waits for (seat.<seat>.background-what);
	// empty when the state is another one or the watchdog stored nothing.
	Background string
	// Activity is what a manager or architect records it does outside a ticket
	// (ActivityKey), and ActivitySince when it started; empty and zero when
	// nothing is recorded or the value is malformed.
	Activity      string
	ActivitySince time.Time
	Task          string // the task id, empty when not working
	// APIError is the label of the seat's open API error episode (D-83): set
	// only for a manager or architect while its seat.<seat>.api-error setting is
	// non-empty; empty otherwise.
	APIError string
	// Unmeasured is the model of a manager or architect whose session refresh
	// cannot measure, because the model's context window is not known
	// (refreshUnmeasuredKey); empty otherwise.
	Unmeasured string
}

// refreshUnmeasuredKey is the ledger setting the refresher stores the model of
// an unmeasured manager or architect in (refresher.WindowUnknownKey; the board
// imports none of the writer's packages, so the key is copied here). role is
// RoleManager or RoleArchitect.
func refreshUnmeasuredKey(role string) string { return "refresh." + role + ".unmeasured" }

// waitingBG is the state of a manager or architect that waits for input while a
// background job of the seat runs.
const waitingBG = "waiting (bg)"

// buildTeam builds the team members from settings, running runs, and probe results.
// It is a pure function so it can be tested without a ledger. now is the
// snapshot time, against which the background settings are judged.
//
// Settings keys, with <seat> the seat of each role:
//   - manager.pane, seat.<seat>.observed-model, seat.<seat>.model, seat.<seat>.background,
//     seat.<seat>.background-what
//   - architect.pane, seat.<seat>.observed-model, seat.<seat>.model, seat.<seat>.background,
//     seat.<seat>.background-what
//   - seat.<seat>.api-error for the manager and architect seats
//   - refresh.manager.unmeasured and refresh.architect.unmeasured (refreshUnmeasuredKey)
//   - manager.activity and architect.activity (ActivityKey)
//   - seat.<seat>.harness, seat.<seat>.model for the writer and reviewer seats
//
// roles names the seat of each role; the caller reads it from the project.
// runningRuns: runs with status "running", ordered by run id.
// probeResults: map[pane]PaneStatus, may be nil.
// actors: model to actor name, from actorsByModel, may be nil. A member's actor
// is its run's stored actor, else the name for its model.
func buildTeam(settings map[string]string, runningRuns []runInfo, probeResults map[string]PaneStatus, actors map[string]string, roles Roles, now time.Time) []Member {
	var team []Member

	// Manager row: only when manager.pane is set
	if managerPane, ok := settings["manager.pane"]; ok && managerPane != "" {
		state := seatState(probeState(managerPane, probeResults), settings[seatbg.Key(roles.Manager)], now)
		model, source := seatModel(settings, roles.Manager)
		team = append(team, Member{
			Seat:        roles.Manager,
			Role:        RoleManager,
			Agent:       "claude",
			Model:       model,
			ModelSource: source,
			Actor:       actorFor(model, actors),
			Pane:        managerPane,
			State:       state,
			Background:  backgroundWhat(settings, roles.Manager, state),
			APIError:    settings["seat."+roles.Manager+".api-error"],
			Unmeasured:  settings[refreshUnmeasuredKey(RoleManager)],
		})
		withActivity(&team[len(team)-1], settings[ActivityKey("manager")])
	}

	// Architect row: only when architect.pane is set
	if architectPane, ok := settings["architect.pane"]; ok && architectPane != "" {
		state := seatState(probeState(architectPane, probeResults), settings[seatbg.Key(roles.Architect)], now)
		model, source := seatModel(settings, roles.Architect)
		team = append(team, Member{
			Seat:        roles.Architect,
			Role:        RoleArchitect,
			Agent:       "claude",
			Model:       model,
			ModelSource: source,
			Actor:       actorFor(model, actors),
			Pane:        architectPane,
			State:       state,
			Background:  backgroundWhat(settings, roles.Architect, state),
			APIError:    settings["seat."+roles.Architect+".api-error"],
			Unmeasured:  settings[refreshUnmeasuredKey(RoleArchitect)],
		})
		withActivity(&team[len(team)-1], settings[ActivityKey("architect")])
	}

	// Running runs: one row per run, ordered by run id
	for _, run := range runningRuns {
		actor := run.Actor
		if actor == "" {
			actor = actorFor(run.Model, actors)
		}
		team = append(team, Member{
			Seat:  run.Role,
			Role:  roles.roleOf(run.Role),
			Agent: run.Harness,
			Model: run.Model,
			Actor: actor,
			Pane:  run.Pane,
			State: "working",
			Task:  run.Task,
		})
	}

	// Idle seats: the writer and reviewer seats that have no running run
	for _, seatName := range []string{roles.Writer, roles.Reviewer} {
		hasRunning := false
		for _, run := range runningRuns {
			if run.Role == seatName {
				hasRunning = true
				break
			}
		}
		if hasRunning {
			continue
		}

		harnessKey := "seat." + seatName + ".harness"
		modelKey := "seat." + seatName + ".model"
		harness := settings[harnessKey]
		model := settings[modelKey]

		// Always add idle seat rows, even with empty settings
		team = append(team, Member{
			Seat:  seatName,
			Role:  roles.roleOf(seatName),
			Agent: harness,
			Model: model,
			Actor: actorFor(model, actors),
			State: "idle",
		})
	}

	return team
}

// seatModel is the model shown for a manager or architect: the observed model
// (seat.<seat>.observed-model), else the configured one (seat.<seat>.model),
// else none. It never invents a model.
func seatModel(settings map[string]string, seat string) (model, source string) {
	if m := settings["seat."+seat+".observed-model"]; m != "" {
		return m, "observed"
	}
	if m := settings["seat."+seat+".model"]; m != "" {
		return m, "configured"
	}
	return "", ""
}

// runInfo holds a running run's data for buildTeam.
type runInfo struct {
	ID      int64 // the run's database ID
	Task    string
	Role    string
	Harness string
	Model   string
	Actor   string // the run's stored actor, empty when none
	Pane    string
}

// actorsByModel maps each model to the name of the one [[actors]] entry that
// has it. A model that two or more actors share has no entry, so no name is
// shown for it.
func actorsByModel(actors []config.Actor) map[string]string {
	count := make(map[string]int)
	names := make(map[string]string)
	for _, a := range actors {
		count[a.Model]++
		names[a.Model] = a.Name
	}
	out := make(map[string]string)
	for model, n := range count {
		if model != "" && n == 1 {
			out[model] = names[model]
		}
	}
	return out
}

// actorFor is the actor name for a model; empty when the model is empty or has
// no single actor.
func actorFor(model string, actors map[string]string) string {
	if model == "" {
		return ""
	}
	return actors[model]
}

// seatState is the state of a manager or architect row. It is waitingBG when
// seatbg.Waiting says the seat waits for a background job (the rule the
// watchdog's all-idle check uses too); any other case leaves state as it is.
func seatState(state, background string, now time.Time) string {
	if seatbg.Waiting(state, background, now) {
		return waitingBG
	}
	return state
}

// backgroundWhat is the job a seat waits for, only while its state is waitingBG.
func backgroundWhat(settings map[string]string, seat, state string) string {
	if state != waitingBG {
		return ""
	}
	return settings[seatbg.WhatKey(seat)]
}

// withActivity sets m's Activity and ActivitySince from a value of ActivityKey;
// an empty or malformed value leaves both empty.
func withActivity(m *Member, value string) {
	if since, text, ok := ParseActivity(value); ok {
		m.Activity, m.ActivitySince = text, since
	}
}

// probeState returns the state string for a pane from probe results.
// probe nil or probe error -> "unknown"
// !Exists -> "gone"
// Exists && !HasAgent -> "no agent"
// otherwise herdr's Status text as is ("unknown" when empty)
func probeState(pane string, probeResults map[string]PaneStatus) string {
	if probeResults == nil {
		return "unknown"
	}
	st, ok := probeResults[pane]
	if !ok {
		// Not probed: treat as unknown
		return "unknown"
	}
	if !st.Exists {
		return "gone"
	}
	if !st.HasAgent {
		return "no agent"
	}
	if st.Status == "" {
		return "unknown"
	}
	return st.Status
}

// errNoProbe is what probePane returns for a nil probe. It is not a result: the
// caller records nothing for the pane, so the pane's state is "unknown", never
// "gone".
var errNoProbe = errors.New("no herdr probe")

// probePane probes a pane with a context timeout of one second.
func probePane(ctx context.Context, probe PaneProbe, pane string) (PaneStatus, error) {
	if probe == nil {
		return PaneStatus{}, errNoProbe
	}
	probeCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	return probe.State(probeCtx, pane)
}
