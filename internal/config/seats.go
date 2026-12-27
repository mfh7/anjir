package config

import (
	"fmt"
	"sort"
	"strings"
)

// What a seat does in a run. A seat without does is never picked by run:
// the manager, the architect and the spec and plan writers.
const (
	DoesWrite  = "write"
	DoesReview = "review"
)

// The tiers a seat may name as its minimum, from the lowest to the highest.
const (
	TierOneShot  = "one-shot"
	TierReviewed = "reviewed"
	TierSpec     = "spec"
)

// Seat is one role a run is filled by: its position, its duties and its
// profile. The profile holds what the duties do not say; PromptProfile joins
// the three into the text that opens the prompt of the runs in that seat. Lane is the seat's
// own choice of harness, model, effort and actor; an empty field leaves the
// choice to the settings and the roster.
type Seat struct {
	Name     string
	Position string
	Duties   string
	Profile  string
	// Does is DoesWrite, DoesReview or empty.
	Does string
	// Paths are the globs of the files a writer seat is chosen for; see
	// PathsMatch.
	Paths []string
	// Tier is the lowest tier a run in this seat may have; empty means none.
	Tier string
	// Reviewer is the seat that reviews this seat's work; empty means the seat
	// of the reviewer role (Project.ReviewerName).
	Reviewer string
	// Skill is the skill of the seat: a file name in assets/skills when
	// SkillBuiltin is set, else a path relative to the repository root.
	Skill        string
	SkillBuiltin bool
	// TextRule is the text rule in the prompts of runs in this seat: the seat's
	// own, else the default of seat_defaults for a seat that reviews (does =
	// review) or, for every other seat, that writes.
	TextRule string
	// Language is the language of the seat's messages and files, from the
	// project's [language] seats; empty adds no sentence to the prompt.
	Language string
	// Models are the models that may fill the seat's lane; empty means any.
	Models []string
	Lane   Lane
	// Order is the seat's lane order, the lanes of its [seats.<name>] table
	// in .anjir2/project.toml: a seat that fills neither the writer nor the
	// reviewer role and has no lane of its own takes the first available
	// entry. The binary ships no order, so empty means none.
	Order []Lane
	// Failover is the failover list of a seat that writes: the lanes, in order,
	// that a writer stopped by its provider may move to while it works. Empty
	// means it never moves; a launch does not read this list.
	Failover []Lane
}

// SeatOverride is one [seats.<name>] table of .anjir2/project.toml. For a
// built-in name it changes only the keys it sets: an empty key is not set. For
// any other name it defines a new seat, which must set position, duties and
// does.
type SeatOverride struct {
	Position string     `toml:"position"`
	Duties   string     `toml:"duties"`
	Profile  string     `toml:"profile"`
	Does     string     `toml:"does"`
	Paths    []string   `toml:"paths"`
	Tier     string     `toml:"tier"`
	Reviewer string     `toml:"reviewer"`
	Skill    string     `toml:"skill"`
	Harness  string     `toml:"harness"`
	Model    string     `toml:"model"`
	Effort   string     `toml:"effort"`
	Actor    string     `toml:"actor"`
	TextRule string     `toml:"text_rule"`
	Models   []string   `toml:"models"`
	Lanes    []SeatLane `toml:"lanes"`
	Failover []SeatLane `toml:"failover"`
}

// SeatLane is one entry of a seat's lanes or failover list: a lane with no
// actor.
type SeatLane struct {
	Harness string `toml:"harness"`
	Model   string `toml:"model"`
	Effort  string `toml:"effort"`
}

// seatKeys is the list of keys a seat takes, for an error message.
const seatKeys = "position, duties, profile, does, paths, tier, reviewer, skill, text_rule, models, lanes, failover, harness, model, effort and actor"

// Seat returns the named seat: the built-in seat, if there is one, with the
// project's table applied, or the seat the table defines. It returns false for
// a name that is neither.
func (p Project) Seat(name string) (Seat, bool) {
	s, builtin := builtinSeat(name)
	o, hasTable := p.Seats[name]
	if !builtin && !hasTable {
		return Seat{}, false
	}
	s.Name = name
	if hasTable {
		s = applyOverride(s, o)
	}
	s = p.applyDefaults(s)
	s.Language = p.Language.Seats
	return s, true
}

// applyOverride changes the keys of s that the table sets.
func applyOverride(s Seat, o SeatOverride) Seat {
	s.Position = firstSet(o.Position, s.Position)
	s.Duties = firstSet(o.Duties, s.Duties)
	s.Profile = firstSet(o.Profile, s.Profile)
	s.Does = firstSet(o.Does, s.Does)
	if o.Paths != nil {
		s.Paths = append([]string(nil), o.Paths...)
	}
	s.Tier = firstSet(o.Tier, s.Tier)
	s.Reviewer = firstSet(o.Reviewer, s.Reviewer)
	s.TextRule = firstSet(o.TextRule, s.TextRule)
	if len(o.Models) > 0 {
		s.Models = append([]string(nil), o.Models...)
	}
	if len(o.Lanes) > 0 {
		s.Order = seatLanes(o.Lanes)
	}
	if len(o.Failover) > 0 {
		s.Failover = seatLanes(o.Failover)
	}
	if o.Skill != "" {
		s.Skill, s.SkillBuiltin = o.Skill, false
	}
	s.Lane = Lane{
		Harness: firstSet(o.Harness, s.Lane.Harness),
		Model:   firstSet(o.Model, s.Lane.Model),
		Effort:  firstSet(o.Effort, s.Lane.Effort),
		Actor:   firstSet(o.Actor, s.Lane.Actor),
	}
	return s
}

func seatLanes(entries []SeatLane) []Lane {
	lanes := make([]Lane, 0, len(entries))
	for _, e := range entries {
		lanes = append(lanes, Lane{Harness: e.Harness, Model: e.Model, Effort: e.Effort})
	}
	return lanes
}

// firstSet returns the first non-empty of the values.
func firstSet(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// PromptProfile is the text that opens the prompt of a run in this seat: the
// position, the duties, the seat language when set, the profile and the models.
func (s Seat) PromptProfile() string {
	opener := "You are " + s.Position + " on this team. Your duties: " + s.Duties + "."
	text := opener
	if s.Language != "" {
		text += " Write every message, report, comment, commit message and file in " + s.Language + "; quote the user's words verbatim in their own language."
	}
	if s.Profile != "" {
		text += " " + s.Profile
	}
	if len(s.Models) > 0 {
		text += " Only these models may fill this seat: " + strings.Join(s.Models, ", ") + "."
	}
	return text
}

// ReviewerName is the seat that reviews s: its reviewer key, else the seat of
// the reviewer role.
func (p Project) ReviewerName(s Seat) string {
	return firstSet(s.Reviewer, p.Role(RoleReviewer))
}

// IsWriterSeat reports whether the named seat exists and fills the writer lane
// of a run (does = write).
func (p Project) IsWriterSeat(name string) bool {
	s, ok := p.Seat(name)
	return ok && s.Does == DoesWrite
}

// SeatNames lists the built-in seat names, in their built-in order.
func SeatNames() []string {
	return Project{}.SeatNames()
}

// SeatNames lists the built-in seats, in their built-in order, then the seats
// the project defines, in name order.
func (p Project) SeatNames() []string {
	var names []string
	seen := map[string]bool{}
	for _, s := range embeddedSeats() {
		names = append(names, s.Name)
		seen[s.Name] = true
	}
	var extra []string
	for name := range p.Seats {
		if !seen[name] {
			extra = append(extra, name)
		}
	}
	sort.Strings(extra)
	return append(names, extra...)
}

// Actor returns the named actor, and false when no actor has that name.
// The lookup is case-insensitive.
func (p Project) Actor(name string) (Actor, bool) {
	nameLower := strings.ToLower(name)
	for _, a := range p.Actors {
		if strings.ToLower(a.Name) == nameLower {
			return a, true
		}
	}
	return Actor{}, false
}

// checkActors validates the actors array: names are non-empty and unique
// (case-insensitive), model is non-empty, at least one workstation, and each
// workstation is non-empty. path names the file in the error.
func checkActors(p Project, path string) error {
	seen := make(map[string]string) // lower name -> first name
	for i, a := range p.Actors {
		if a.Name == "" {
			return fmt.Errorf("actor at index %d in %s: name is required", i, path)
		}
		lower := strings.ToLower(a.Name)
		if first, ok := seen[lower]; ok {
			return fmt.Errorf("duplicate actor name %q (also used by %q) in %s", a.Name, first, path)
		}
		seen[lower] = a.Name
		if a.Model == "" {
			return fmt.Errorf("actor %q in %s: model is required", a.Name, path)
		}
		if len(a.Workstations) == 0 {
			return fmt.Errorf("actor %q in %s: at least one workstation is required", a.Name, path)
		}
		for j, w := range a.Workstations {
			if w == "" {
				return fmt.Errorf("actor %q in %s: workstation at index %d is empty", a.Name, path, j)
			}
		}
	}
	return nil
}
