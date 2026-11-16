package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// UnsetKey is one seat setting that no key of its fallback chain sets, with
// the placeholder of the value to give it.
type UnsetKey struct {
	Key, Value string
}

// InitReport is what anjir2 init tells the user after it has written the
// project config: the unset seat settings and whether git ignores the config.
type InitReport struct {
	Unset         []UnsetKey
	ConfigIgnored bool
	// warnings are the project.toml warnings ReportInit prints once.
	warnings []string
	// Writer is the lane the code writer has before a run, from the settings,
	// the seat override or the roster. Its fields are empty where nothing
	// gives them.
	Writer flow.Lane
	// WriterSeat and ReviewerSeat are the seats of the writer and reviewer
	// roles, and WriterClaudeHomeKey is the optional setting that names the
	// Claude home of the writer: the seats and the key the report is about.
	WriterSeat, ReviewerSeat, WriterClaudeHomeKey string
}

// ReportInit reads the repository's ledger read-only (a missing or unreadable
// ledger means no ledger setting; it is never created) and the project config
// (a load failure or a missing file means no project help; it is never
// written). A seat's harness or model is reported unset only when the lane
// chain of lanes.go gives nothing for it before a run. It also checks whether
// git ignores .anjir2/project.toml. A git failure reports no warning.
func ReportInit(repo string) InitReport {
	rep := reportSeats(repo)
	for _, w := range rep.warnings {
		fmt.Fprintf(os.Stderr, "anjir2: warning: %s\n", w)
	}
	rep.ConfigIgnored = configIgnored(repo)
	return rep
}

// reportSeats is ReportInit without the git check, so it starts no process.
func reportSeats(repo string) InitReport {
	var rep InitReport
	var l *ledger.Ledger
	if err := guardRepo(repo); err == nil {
		if ro, err := ledger.OpenReadOnly(filepath.Join(repo, ledgerPath)); err == nil {
			l = ro
			defer l.Close()
		}
	}
	value := func(keys []string) string {
		if l == nil {
			return ""
		}
		v, err := fromSettings(l, "", keys)
		if err != nil {
			return ""
		}
		return v
	}
	p, warnings, err := config.LoadForRead(repo)
	if err != nil {
		p = config.Project{}
	}
	rep.warnings = warnings
	// The writer's lane as a run fills it before the quota check: a roster
	// lane gives the harness and the model when neither a key nor an actor
	// does, and the first roster lane stands in for the one the quota check
	// picks.
	rep.WriterSeat, rep.ReviewerSeat = p.Role(config.RoleWriter), p.Role(config.RoleReviewer)
	rep.WriterClaudeHomeKey = writerClaudeHomeKey(p)
	wHarness, wModel, wActor := seatHelp(rep.WriterSeat, value, p)
	worker := flow.Lane{Harness: wHarness, Model: wModel}
	if !wActor && wHarness == "" && len(p.Roster) > 0 {
		worker = flow.Lane{Harness: p.Roster[0].Harness, Model: firstSet(wModel, p.Roster[0].Model)}
	}
	if wActor {
		worker = actorLane(rep.WriterSeat, value, p, worker)
	}
	rep.Writer = worker
	writerRoster := len(p.Roster) > 0
	rep.addUnset(p, rep.WriterSeat,
		wActor || wHarness != "" || writerRoster,
		wActor || wModel != "" || (wHarness == "" && writerRoster))

	// The reviewer's candidates are the roster lanes that differ from the
	// writer's lane (otherLanes), so a roster of one lane, or of lanes that
	// all match the writer's, gives the reviewer nothing.
	rHarness, rModel, rActor := seatHelp(rep.ReviewerSeat, value, p)
	rosterFills := len(otherLanes(p.Roster, worker)) > 0
	rep.addUnset(p, rep.ReviewerSeat,
		rActor || rHarness != "" || rosterFills,
		rActor || rModel != "" || (rHarness == "" && rosterFills))

	return rep
}

// actorLane is the lane that an actor gives a seat before a run, without the
// quota check: the settings win, then the actor's model, then the seat
// override. The actor's first workstation stands in for the harness the quota
// check would pick. It returns fallback when the actor is not defined.
func actorLane(seat string, value func([]string) string, p config.Project, fallback flow.Lane) flow.Lane {
	s, _ := p.Seat(seat)
	actor, ok := p.Actor(firstSet(value(keysOf(p, seat, "").actor), s.Lane.Actor))
	if !ok {
		return fallback
	}
	harness := value(keysOf(p, seat, "").harness)
	if harness == "" && len(actor.Workstations) > 0 {
		harness = actor.Workstations[0]
	}
	return flow.Lane{
		Harness: firstSet(harness, s.Lane.Harness),
		Model:   firstSet(value(modelKeysOf(p, seat)), actor.Model, s.Lane.Model),
	}
}

// seatHelp returns the harness and the model that the ledger or the project's
// seat override gives a seat, and whether an actor is set for it (in the ledger
// or the override). It reads the keys in the order lanes.go reads them.
func seatHelp(seat string, value func([]string) string, p config.Project) (harness, model string, actor bool) {
	s, _ := p.Seat(seat)
	harness = firstSet(value(keysOf(p, seat, "").harness), s.Lane.Harness)
	model = firstSet(value(modelKeysOf(p, seat)), s.Lane.Model)
	actor = firstSet(value(keysOf(p, seat, "").actor), s.Lane.Actor) != ""
	return harness, model, actor
}

// modelKeysOf are the model keys of a seat in the order a run reads them: the
// per-tier keys of the code writer first (its tier is known only at run time,
// so each tier counts), then the seat and legacy keys.
func modelKeysOf(p config.Project, seat string) []string {
	var keys []string
	for _, tier := range []string{flow.TierOneShot, flow.TierReviewed, flow.TierSpec, ""} {
		keys = append(keys, keysOf(p, seat, tier).model...)
	}
	return keys
}

// addUnset appends the unset harness and model keys of a seat to the report.
func (rep *InitReport) addUnset(p config.Project, seat string, harnessSet, modelSet bool) {
	keys := keysOf(p, seat, "")
	if !harnessSet {
		rep.Unset = append(rep.Unset, UnsetKey{keys.harness[0], "<claude|pi|opencode|codex|omp>"})
	}
	if !modelSet {
		rep.Unset = append(rep.Unset, UnsetKey{keys.model[0], "<model name>"})
	}
}

// configIgnored reports whether git ignores .anjir2/project.toml. Exit code 0 of
// check-ignore means ignored; any other result, including a failure to run git
// or a directory that is not a repository, means no warning.
func configIgnored(repo string) bool {
	cmd := exec.Command("git", "check-ignore", "-q", filepath.Join(config.StateDir, "project.toml"))
	cmd.Dir = repo
	return cmd.Run() == nil
}
