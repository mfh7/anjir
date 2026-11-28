// Package assets holds the text assets that are embedded in the binary: the
// built-in seats as data and the skill of each seat that has one. It imports
// no package of this module.
package assets

import (
	"embed"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"
)

// Files holds the skill markdown, one file per seat.
//
//go:embed skills/*.md
var Files embed.FS

// BriefQuestions is the fixed question list of the brief review, embedded from
// brief/questions.md.
//
//go:embed brief/questions.md
var briefQuestions string

// BriefQuestions returns the fixed questions a brief review answers.
func BriefQuestions() string { return briefQuestions }

// PiReceiver is the anjir2 delivery receiver for Pi, embedded from
// pi/anjir2-delivery.ts. Pi loads every file of its extensions folder by
// itself, so anjir2 install writes this file there and names no settings entry.
// The receiver's test file is not embedded.
//
//go:embed pi/anjir2-delivery.ts
var PiReceiver []byte

//go:embed seats.toml
var seatsTOML string

// BuiltinSeat is one [seats.<name>] table of seats.toml. A key the table does
// not set is empty. Skill is the name of a file in skills/.
type BuiltinSeat struct {
	Name     string
	Position string   `toml:"position"`
	Duties   string   `toml:"duties"`
	Profile  string   `toml:"profile"`
	Does     string   `toml:"does"`
	Paths    []string `toml:"paths"`
	Tier     string   `toml:"tier"`
	Reviewer string   `toml:"reviewer"`
	Harness  string   `toml:"harness"`
	Model    string   `toml:"model"`
	Effort   string   `toml:"effort"`
	Actor    string   `toml:"actor"`
	Skill    string   `toml:"skill"`
	// TextRule replaces the default text rule in the prompts of runs in this
	// seat; empty keeps the default.
	TextRule string `toml:"text_rule"`
	// Models are the models that may fill the seat; empty means any.
	Models []string `toml:"models"`
	// Lanes is the seat's built-in lane order: a seat with no lane of its own
	// takes the first entry that is available.
	Lanes []BuiltinLane `toml:"lanes"`
}

// BuiltinLane is one entry of BuiltinSeat.Lanes.
type BuiltinLane struct {
	Harness string `toml:"harness"`
	Model   string `toml:"model"`
	Effort  string `toml:"effort"`
}

var (
	dataOnce sync.Once
	builtin  Data
	dataErr  error
)

// The role names of [roles]: the seat that fills each one is data.
const (
	RoleWriter    = "writer"
	RoleReviewer  = "reviewer"
	RoleSpec      = "spec"
	RolePlan      = "plan"
	RoleManager   = "manager"
	RoleArchitect = "architect"
)

// Roles is the [roles] table: the seat that fills each role. An empty field
// is not set.
type Roles struct {
	Writer    string `toml:"writer"`
	Reviewer  string `toml:"reviewer"`
	Spec      string `toml:"spec"`
	Plan      string `toml:"plan"`
	Manager   string `toml:"manager"`
	Architect string `toml:"architect"`
}

// RoleNames lists the roles, in the order of [roles].
func RoleNames() []string {
	return []string{RoleWriter, RoleReviewer, RoleSpec, RolePlan, RoleManager, RoleArchitect}
}

// Lookup returns the seat that fills the role, empty when the role is not set
// or is no role.
func (r Roles) Lookup(role string) string {
	switch role {
	case RoleWriter:
		return r.Writer
	case RoleReviewer:
		return r.Reviewer
	case RoleSpec:
		return r.Spec
	case RolePlan:
		return r.Plan
	case RoleManager:
		return r.Manager
	case RoleArchitect:
		return r.Architect
	}
	return ""
}

// DefaultKeys are the keys of one [seat_defaults] table. An empty tier or
// text_rule and a nil or empty models list are not set.
type DefaultKeys struct {
	Tier     string   `toml:"tier"`
	Models   []string `toml:"models"`
	TextRule string   `toml:"text_rule"`
}

// Defaults is the [seat_defaults] table: the keys a seat leaves unset, and
// under write and review the keys of a seat that writes and of a seat that
// reviews. A key of Write or Review wins over the same key of the table.
type Defaults struct {
	DefaultKeys
	Write  DefaultKeys `toml:"write"`
	Review DefaultKeys `toml:"review"`
}

// Data is the whole of seats.toml.
type Data struct {
	Seats    []BuiltinSeat
	Roles    Roles
	Defaults Defaults
	Language Language
}

// Language is the [language] table: the language every seat writes in.
type Language struct {
	Seats string `toml:"seats"`
}

// file is the shape of seats.toml and of the tables of a project file that
// share its names.
type file struct {
	Seats    map[string]BuiltinSeat `toml:"seats"`
	Roles    Roles                  `toml:"roles"`
	Defaults Defaults               `toml:"seat_defaults"`
	Language Language               `toml:"language"`
}

// decode reads the text of seats.toml and refuses a key a table does not take.
func decode(text string) (Data, toml.MetaData, error) {
	var doc file
	md, err := toml.Decode(text, &doc)
	if err != nil {
		return Data{}, md, fmt.Errorf("assets/seats.toml: %w", err)
	}
	if u := md.Undecoded(); len(u) > 0 {
		return Data{}, md, fmt.Errorf("assets/seats.toml: unknown key %q", u[0].String())
	}
	d := Data{Roles: doc.Roles, Defaults: doc.Defaults, Language: doc.Language}
	for _, k := range md.Keys() {
		if len(k) != 2 || k[0] != "seats" {
			continue
		}
		s := doc.Seats[k[1]]
		s.Name = k[1]
		d.Seats = append(d.Seats, s)
	}
	return d, md, nil
}

// parseSeats decodes the text of seats.toml and returns its seats.
func parseSeats(text string) ([]BuiltinSeat, error) {
	d, _, err := decode(text)
	return d.Seats, err
}

// parseData decodes the text of seats.toml and requires every key of [roles]
// and [seat_defaults]: a missing one is a build defect, never a default in code.
func parseData(text string) (Data, error) {
	d, md, err := decode(text)
	if err != nil {
		return Data{}, err
	}
	for _, role := range RoleNames() {
		if d.Roles.Lookup(role) == "" {
			return Data{}, fmt.Errorf("assets/seats.toml: [roles] has no key %q", role)
		}
	}
	for _, key := range [][]string{{"seat_defaults", "tier"}, {"seat_defaults", "models"}, {"seat_defaults", "write", "text_rule"}, {"seat_defaults", "review", "text_rule"}} {
		if !md.IsDefined(key...) {
			return Data{}, fmt.Errorf("assets/seats.toml: [%s] has no key %q", strings.Join(key[:len(key)-1], "."), key[len(key)-1])
		}
	}
	if d.Defaults.Tier == "" || d.Defaults.Write.TextRule == "" || d.Defaults.Review.TextRule == "" {
		return Data{}, errors.New("assets/seats.toml: [seat_defaults] tier and text_rule must not be empty")
	}
	return d, nil
}

// BuiltinData returns the built-in seats, roles and defaults. The result is a
// copy, so a caller may change it.
func BuiltinData() (Data, error) {
	dataOnce.Do(func() { builtin, dataErr = parseData(seatsTOML) })
	if dataErr != nil {
		return Data{}, dataErr
	}
	d := builtin
	d.Seats = make([]BuiltinSeat, len(builtin.Seats))
	for i, s := range builtin.Seats {
		s.Paths = append([]string(nil), s.Paths...)
		s.Models = append([]string(nil), s.Models...)
		s.Lanes = append([]BuiltinLane(nil), s.Lanes...)
		d.Seats[i] = s
	}
	d.Defaults.Models = append([]string(nil), builtin.Defaults.Models...)
	d.Defaults.Write.Models = append([]string(nil), builtin.Defaults.Write.Models...)
	d.Defaults.Review.Models = append([]string(nil), builtin.Defaults.Review.Models...)
	return d, nil
}

// BuiltinSeats returns the built-in seats in the order of seats.toml. The
// result is a copy, so a caller may change it.
func BuiltinSeats() ([]BuiltinSeat, error) {
	d, err := BuiltinData()
	if err != nil {
		return nil, err
	}
	return d.Seats, nil
}

// Seats lists the seats that have a skill, in the order of seats.toml.
func Seats() []string {
	all, err := BuiltinSeats()
	if err != nil {
		return nil
	}
	var names []string
	for _, s := range all {
		if s.Skill != "" {
			names = append(names, s.Name)
		}
	}
	return names
}

// Skill returns the text of the named seat's skill, with its placeholders
// unfilled. It fails for a seat without a skill and for every other name, so a
// seat name can never become a path.
func Skill(seat string) (string, error) {
	all, err := BuiltinSeats()
	if err != nil {
		return "", err
	}
	for _, s := range all {
		if s.Name != seat || s.Skill == "" {
			continue
		}
		b, err := Files.ReadFile("skills/" + s.Skill)
		if err != nil {
			return "", fmt.Errorf("skill of seat %s: %w", seat, err)
		}
		return string(b), nil
	}
	return "", fmt.Errorf("no skill for seat %q: the seats with a skill are %s", seat, strings.Join(Seats(), ", "))
}
