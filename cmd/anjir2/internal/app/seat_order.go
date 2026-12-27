package app

import (
	"context"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// ownFields is the lane a seat has of its own, field by field: the harness
// and the model from a flag, else the ledger settings of lanekeys.KeysOf,
// else the seat's project table; actor is true when a setting or the table
// names an actor. An effort alone names no lane.
func ownFields(l *ledger.Ledger, p config.Project, seat config.Seat, tier string, given flow.Lane) (own flow.Lane, actor bool, err error) {
	keys := lanekeys.KeysOf(p, seat.Name, tier)
	if own.Harness, err = lanekeys.FromSettings(l, given.Harness, keys.Harness); err != nil {
		return own, false, err
	}
	if own.Model, err = lanekeys.FromSettings(l, given.Model, keys.Model); err != nil {
		return own, false, err
	}
	name, err := lanekeys.FromSettings(l, "", keys.Actor)
	if err != nil {
		return own, false, err
	}
	own.Harness = lanekeys.FirstSet(own.Harness, seat.Lane.Harness)
	own.Model = lanekeys.FirstSet(own.Model, seat.Lane.Model)
	return own, name != "" || seat.Lane.Actor != "", nil
}

// lookPath finds a harness command when Opts.LookPath is nil; the package's
// tests replace it, so no test depends on the harnesses of the machine.
var lookPath = exec.LookPath

// harnessMissing is why harness cannot run here, or "" when its command is
// on the PATH.
func (a *App) harnessMissing(name string) string {
	table, err := a.harnessTable()
	if err != nil {
		return err.Error()
	}
	h, ok := table[name]
	if !ok {
		return "harness " + name + " is unknown"
	}
	look := a.opts.LookPath
	if look == nil {
		look = lookPath
	}
	if _, err := look(h.Cmd); err != nil {
		return "harness " + name + " is not installed"
	}
	return ""
}

// seatRefusal is a seat with no lane it can launch: the seat's own refusal,
// not a read error.
type seatRefusal struct{ msg string }

func (e *seatRefusal) Error() string { return e.msg }

// seatLanes is what a seat's lane is filled from: the candidates and fallback
// list, a lane picked ahead for a seat that has only a harness of its own,
// and the refusal when nothing is left.
type seatLanes struct {
	lanes  []config.Lane
	preset flow.Lane
	none   func() error
}

// allowedLanes applies the seat's models list to lanes; an empty list keeps
// them all.
func allowedLanes(seat config.Seat, lanes []config.Lane) []config.Lane {
	if len(seat.Models) == 0 {
		return lanes
	}
	var out []config.Lane
	for _, lane := range lanes {
		if slices.Contains(seat.Models, lane.Model) {
			out = append(out, lane)
		}
	}
	return out
}

// seatCandidates returns the lanes of a seat. The seat that fills role takes
// the roster lanes its models list allows, with no refusal of its own. Any
// other seat takes its lane order, the lanes of its
// [seats.<name>] table in .anjir2/project.toml, without the
// entries whose harness is not installed, whose model the seat's models list
// leaves out, whose model is inside a not_during window at now, or, for a
// reviewer, whose model is the writer's. A seat with only a model or only a
// harness of its own keeps that field and takes the entries consistent with
// it: only a model, the entries with that model; only a harness, the first
// entry with that harness that passes the quota check, picked here. A seat
// with no lane of its own, or a partial one, and no entry left is refused
// before launch with the reason of each entry.
func (a *App) seatCandidates(ctx context.Context, l *ledger.Ledger, p config.Project, seat config.Seat, role, tier string, given flow.Lane, roster []config.Lane, writer *flow.Lane, now time.Time, home string) (seatLanes, error) {
	if seat.Name == role {
		return seatLanes{lanes: allowedLanes(seat, roster)}, nil
	}
	var kept []config.Lane
	var reasons []string
	for _, o := range seat.Order {
		why := a.harnessMissing(o.Harness)
		switch {
		case why != "":
		case len(seat.Models) > 0 && !slices.Contains(seat.Models, o.Model):
			why = "not in the seat's models"
		case writer != nil && lanekeys.SameModel(*writer, flow.Lane{Harness: o.Harness, Model: o.Model}):
			why = "the writer's model"
		default:
			if window, off := p.ModelOff(o.Model, now); off {
				why = "not during " + window
			}
		}
		if why != "" {
			reasons = append(reasons, laneName(flow.Lane{Harness: o.Harness, Model: o.Model})+": "+why)
			continue
		}
		kept = append(kept, o)
	}
	if len(seat.Order) == 0 {
		reasons = append(reasons, "no lanes in its [seats."+seat.Name+"] table of .anjir2/project.toml")
	}
	own, actor, err := ownFields(l, p, seat, tier, given)
	if err != nil {
		return seatLanes{}, err
	}
	refuse := func(what string, lanes []string) func() error {
		return func() error {
			return &seatRefusal{fmt.Sprintf("seat %q has %s and no available lane in its lane order (%s): ask the user which lane it gets, then set it with %q",
				seat.Name, what, strings.Join(lanes, "; "), "anjir2 set seat."+seat.Name+".harness <name>")}
		}
	}
	if actor || (own.Harness != "" && own.Model != "") {
		return seatLanes{lanes: kept, none: refuse("no lane of its own", reasons)}, nil
	}
	if own.Harness == "" && own.Model == "" {
		out := seatLanes{lanes: kept, none: refuse("no lane of its own", lateReasons(reasons, kept))}
		if len(kept) == 0 {
			return out, refuse("no lane of its own", reasons)()
		}
		return out, nil
	}
	what, field := "only the model "+own.Model+" of its own", func(c config.Lane) bool { return c.Model == own.Model }
	if own.Model == "" {
		what, field = "only the harness "+own.Harness+" of its own", func(c config.Lane) bool { return c.Harness == own.Harness }
	}
	var match []config.Lane
	for _, c := range kept {
		if field(c) {
			match = append(match, c)
		} else {
			reasons = append(reasons, laneName(flow.Lane{Harness: c.Harness, Model: c.Model})+": not consistent with it")
		}
	}
	out := seatLanes{lanes: match, none: refuse(what, lateReasons(reasons, match))}
	if len(match) == 0 {
		return out, refuse(what, reasons)()
	}
	if own.Model == "" {
		picked, err := a.pickLane(ctx, l, p, match, home)
		if err != nil {
			return out, err
		}
		out.preset = flow.Lane{Harness: picked.Harness, Model: picked.Model, Effort: lanekeys.FirstSet(given.Effort, picked.Effort)}
	}
	return out, nil
}

// handLane fills a seat's lane outside a run: a seat outside the roles in its
// own lanes, never on writer's model (D-2634); a role seat as before.
func (a *App) handLane(ctx context.Context, l *ledger.Ledger, p config.Project, seat config.Seat, given flow.Lane, writer *flow.Lane, none func() error) (flow.Lane, string, error) {
	if seat.Name == p.Role(config.RoleWriter) || seat.Name == p.Role(config.RoleReviewer) {
		return a.fillLaneWithActor(ctx, l, p, given, seat.Name, "", nil, none)
	}
	sl, err := a.seatCandidates(ctx, l, p, seat, "", "", given, nil, writer, time.Now(), "")
	if err != nil {
		return given, "", err
	}
	return a.fillFrom(true, func() (flow.Lane, string, error) {
		return a.fillLaneFallback(ctx, l, p, withPreset(given, sl.preset), seat.Name, "", sl.lanes, sl.lanes, "", sl.none)
	})
}

// lateReasons adds a reason for each entry that passed the snapshot: fillLane
// reaches the refusal with them only when its own not_during check, a moment
// later, dropped them all.
func lateReasons(reasons []string, passed []config.Lane) []string {
	out := slices.Clone(reasons)
	for _, c := range passed {
		out = append(out, laneName(flow.Lane{Harness: c.Harness, Model: c.Model})+": inside a not_during window at launch")
	}
	return out
}

// withPreset is given, or the lane picked ahead when there is one.
func withPreset(given, preset flow.Lane) flow.Lane {
	if preset.Harness == "" {
		return given
	}
	return preset
}

// laneCure is the cure "add a lane" for an error about seat: a roster lane
// for the seat that fills role, else a lane in the seat's own lanes (D-2634).
func laneCure(p config.Project, seat, role, what string) string {
	if seat == p.Role(role) {
		return "add a roster lane " + what
	}
	return "add a lane " + what + " to the lanes of [seats." + seat + "] in .anjir2/project.toml"
}

// fillFrom runs fill with the quota fallback notices naming the seat order
// when order is true, and the roster otherwise.
func (a *App) fillFrom(order bool, fill func() (flow.Lane, string, error)) (flow.Lane, string, error) {
	if order {
		a.fallbackFrom = "seat"
		defer func() { a.fallbackFrom = "" }()
	}
	return fill()
}

// fallbackList is the list a quota fallback takes its lane from.
func (a *App) fallbackList() string {
	if a.fallbackFrom != "" {
		return a.fallbackFrom
	}
	return "roster"
}
