// Package assets holds the text assets that are embedded in the binary: the
// built-in seats as data and the skill of each seat that has one. It imports
// no package of this module.
package assets

import (
	"embed"
	"fmt"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"
)

// Files holds the skill markdown, one file per seat.
//
//go:embed skills/*.md
var Files embed.FS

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
	// TextRule replaces the flow's fixed text rule in the prompts of runs in
	// this seat; empty keeps the fixed rule.
	TextRule string `toml:"text_rule"`
	// Models are the models that may fill the seat; empty means any.
	Models []string `toml:"models"`
}

var (
	seatsOnce sync.Once
	seatsList []BuiltinSeat
	seatsErr  error
)

// BuiltinSeats returns the built-in seats in the order of seats.toml. The
// result is a copy, so a caller may change it.
func BuiltinSeats() ([]BuiltinSeat, error) {
	seatsOnce.Do(func() { seatsList, seatsErr = parseSeats(seatsTOML) })
	if seatsErr != nil {
		return nil, seatsErr
	}
	out := make([]BuiltinSeat, len(seatsList))
	for i, s := range seatsList {
		s.Paths = append([]string(nil), s.Paths...)
		s.Models = append([]string(nil), s.Models...)
		out[i] = s
	}
	return out, nil
}

// parseSeats decodes the text of seats.toml and refuses a key a seat does not
// take.
func parseSeats(text string) ([]BuiltinSeat, error) {
	var doc struct {
		Seats map[string]BuiltinSeat `toml:"seats"`
	}
	md, err := toml.Decode(text, &doc)
	if err != nil {
		return nil, fmt.Errorf("assets/seats.toml: %w", err)
	}
	if u := md.Undecoded(); len(u) > 0 {
		return nil, fmt.Errorf("assets/seats.toml: unknown key %q", u[0].String())
	}
	var out []BuiltinSeat
	for _, k := range md.Keys() {
		if len(k) != 2 || k[0] != "seats" {
			continue
		}
		s := doc.Seats[k[1]]
		s.Name = k[1]
		out = append(out, s)
	}
	return out, nil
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
