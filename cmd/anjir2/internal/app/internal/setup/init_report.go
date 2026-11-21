package setup

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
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
	Unset []UnsetKey
	// ConfigIgnored is true when git ignores .anjir2/project.toml by any rule.
	// ConfigExcluded is true when that rule is the info/exclude file init
	// writes, not one of the user's.
	ConfigIgnored  bool
	ConfigExcluded bool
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

// ReportInit reads the ledger file read-only (a missing or unreadable ledger
// means no ledger setting; it is never created) and the project config (a load
// failure or a missing file means no project help; it is never written). A
// seat's harness or model is reported unset only when the lane chain gives
// nothing for it before a run. It also checks whether git ignores
// .anjir2/project.toml. A git failure reports no warning.
func ReportInit(repo, ledgerFile string) InitReport {
	rep := ReportSeats(repo, ledgerFile)
	for _, w := range rep.warnings {
		fmt.Fprintf(os.Stderr, "anjir2: warning: %s\n", w)
	}
	rep.ConfigIgnored, rep.ConfigExcluded = configIgnore(repo)
	return rep
}

// ReportSeats is ReportInit without the git check, so it starts no process. It
// reads the ledger only when ledgerFile names one.
func ReportSeats(repo, ledgerFile string) InitReport {
	var rep InitReport
	var l *ledger.Ledger
	if ledgerFile != "" {
		if ro, err := ledger.OpenReadOnly(ledgerFile); err == nil {
			l = ro
			defer l.Close()
		}
	}
	value := func(keys []string) string {
		if l == nil {
			return ""
		}
		v, err := lanekeys.FromSettings(l, "", keys)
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
	rep.WriterClaudeHomeKey = lanekeys.WriterClaudeHomeKey(p)
	wHarness, wModel, wActor := seatHelp(rep.WriterSeat, value, p)
	worker := flow.Lane{Harness: wHarness, Model: wModel}
	if !wActor && wHarness == "" && len(p.Roster) > 0 {
		worker = flow.Lane{Harness: p.Roster[0].Harness, Model: lanekeys.FirstSet(wModel, p.Roster[0].Model)}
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
	// writer's lane (lanekeys.OtherLanes), so a roster of one lane, or of lanes
	// that all match the writer's, gives the reviewer nothing.
	rHarness, rModel, rActor := seatHelp(rep.ReviewerSeat, value, p)
	rosterFills := len(lanekeys.OtherLanes(p.Roster, worker)) > 0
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
	actor, ok := p.Actor(lanekeys.FirstSet(value(lanekeys.KeysOf(p, seat, "").Actor), s.Lane.Actor))
	if !ok {
		return fallback
	}
	harness := value(lanekeys.KeysOf(p, seat, "").Harness)
	if harness == "" && len(actor.Workstations) > 0 {
		harness = actor.Workstations[0]
	}
	return flow.Lane{
		Harness: lanekeys.FirstSet(harness, s.Lane.Harness),
		Model:   lanekeys.FirstSet(value(modelKeysOf(p, seat)), actor.Model, s.Lane.Model),
	}
}

// seatHelp returns the harness and the model that the ledger or the project's
// seat override gives a seat, and whether an actor is set for it (in the ledger
// or the override). It reads the keys in the order the run path reads them.
func seatHelp(seat string, value func([]string) string, p config.Project) (harness, model string, actor bool) {
	s, _ := p.Seat(seat)
	harness = lanekeys.FirstSet(value(lanekeys.KeysOf(p, seat, "").Harness), s.Lane.Harness)
	model = lanekeys.FirstSet(value(modelKeysOf(p, seat)), s.Lane.Model)
	actor = lanekeys.FirstSet(value(lanekeys.KeysOf(p, seat, "").Actor), s.Lane.Actor) != ""
	return harness, model, actor
}

// modelKeysOf are the model keys of a seat in the order a run reads them: the
// per-tier keys of the code writer first (its tier is known only at run time,
// so each tier counts), then the seat and legacy keys.
func modelKeysOf(p config.Project, seat string) []string {
	var keys []string
	for _, tier := range []string{flow.TierOneShot, flow.TierReviewed, flow.TierSpec, ""} {
		keys = append(keys, lanekeys.KeysOf(p, seat, tier).Model...)
	}
	return keys
}

// addUnset appends the unset harness and model keys of a seat to the report.
func (rep *InitReport) addUnset(p config.Project, seat string, harnessSet, modelSet bool) {
	keys := lanekeys.KeysOf(p, seat, "")
	if !harnessSet {
		rep.Unset = append(rep.Unset, UnsetKey{keys.Harness[0], "<claude|pi|opencode|codex|omp>"})
	}
	if !modelSet {
		rep.Unset = append(rep.Unset, UnsetKey{keys.Model[0], "<model name>"})
	}
}

// configIgnore reports whether git ignores .anjir2/project.toml and whether
// the rule that does is the info/exclude file init writes. A check-ignore
// failure, including a directory that is not a repository, means neither.
func configIgnore(repo string) (ignored, byExclude bool) {
	cmd := exec.Command("git", "check-ignore", "-v", "--", filepath.Join(config.StateDir, "project.toml"))
	cmd.Dir = repo
	out, err := cmd.Output()
	if err != nil {
		return false, false
	}
	// The line is <source>:<linenum>:<pattern>\t<pathname>. The source may
	// contain a colon (a Windows drive), so cut it from the right.
	line, _, ok := strings.Cut(strings.TrimSpace(string(out)), "\t")
	if !ok {
		return true, false
	}
	i := strings.LastIndex(line, ":")
	if i < 0 {
		return true, false
	}
	j := strings.LastIndex(line[:i], ":")
	if j < 0 {
		return true, false
	}
	source := filepath.ToSlash(line[:j])
	return true, source == "info/exclude" || strings.HasSuffix(source, "/info/exclude")
}
