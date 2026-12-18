package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// seatsHeader matches a [seats.<name>] header line, the name bare (group 1),
// double-quoted (group 2) or literal-quoted (group 3), a trailing comment
// allowed.
var seatsHeader = regexp.MustCompile(`^[ \t]*\[[ \t]*seats[ \t]*\.[ \t]*(?:([A-Za-z0-9_-]+)|"([^"\\]*)"|'([^']*)')[ \t]*\][ \t]*(#.*)?$`)

// bareKey matches a TOML key that needs no quotes.
var bareKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// SeatLanesText is the lanes line of a [seats.<name>] table holding lanes in
// their order: lanes = [{ harness = "h", model = "m" }, ...].
func SeatLanesText(lanes []Lane) string {
	parts := make([]string, len(lanes))
	for i, l := range lanes {
		parts[i] = "{ harness = " + tomlString(l.Harness) + ", model = " + tomlString(l.Model) + " }"
	}
	return "lanes = [" + strings.Join(parts, ", ") + "]"
}

func tomlString(s string) string {
	var buf bytes.Buffer
	_ = toml.NewEncoder(&buf).Encode(struct {
		S string `toml:"s"`
	}{s})
	return strings.TrimSuffix(strings.TrimPrefix(buf.String(), "s = "), "\n")
}

// HasSeatLanesKey reports whether the seat's [seats.<name>] table sets the
// lanes key, an empty list included: the decoder gives lanes = [] a non-nil
// empty SeatOverride.Lanes and leaves it nil when the key is absent.
func (p Project) HasSeatLanesKey(name string) bool {
	return p.Seats[name].Lanes != nil
}

// SetSeatLanes writes lanes as the lanes of the seat's [seats.<seat>] table in
// repoRoot's project.toml: one lanes line right under the table's header, or
// the table with that line at the end of the file when there is none; every
// other line stays byte for byte. It writes nothing when lanes is empty or an
// entry lacks a harness or a model, when the seat already has lanes, or when
// the rewritten file would decode to anything but the old file with these
// lanes (a seat written as a dotted key or an inline table, for example). The
// new file replaces the old one in one rename, with the old file's
// permissions.
func SetSeatLanes(repoRoot, seat string, lanes []Lane) error {
	path := filepath.Join(repoRoot, StateDir, "project.toml")
	if len(lanes) == 0 {
		return fmt.Errorf("seat %q: no lanes to write in %s", seat, path)
	}
	for i, l := range lanes {
		if l.Harness == "" || l.Model == "" {
			return fmt.Errorf("seat %q: lanes entry at index %d needs a harness and a model; nothing written", seat, i)
		}
	}
	old, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var v struct {
		Seats map[string]map[string]any `toml:"seats"`
	}
	if _, err := toml.Decode(string(old), &v); err != nil {
		return fmt.Errorf("failed to parse %s: %w", path, err)
	}
	if _, ok := v.Seats[seat]["lanes"]; ok {
		return fmt.Errorf("[seats.%s] in %s already has lanes; nothing written", seat, path)
	}
	eol := "\n"
	if i := bytes.IndexByte(old, '\n'); i > 0 && old[i-1] == '\r' {
		eol = "\r\n"
	}
	line := SeatLanesText(lanes) + eol
	lines := strings.SplitAfter(string(old), "\n")
	at := slices.IndexFunc(lines, func(l string) bool {
		m := seatsHeader.FindStringSubmatch(strings.TrimRight(l, "\r\n"))
		return m != nil && m[1]+m[2]+m[3] == seat
	})
	var updated string
	if at >= 0 {
		if !strings.HasSuffix(lines[at], "\n") {
			lines[at] += eol
		}
		updated = strings.Join(slices.Insert(lines, at+1, line), "")
	} else {
		key := seat
		if !bareKey.MatchString(seat) {
			key = tomlString(seat)
		}
		updated = string(old)
		if updated != "" && !strings.HasSuffix(updated, "\n") {
			updated += eol
		}
		if updated != "" {
			updated += eol
		}
		updated += "[seats." + key + "]" + eol + line
	}
	if err := sameExceptSeatLanes(string(old), updated, seat, lanes); err != nil {
		return fmt.Errorf("cannot write the lanes of [seats.%s] in %s, nothing written: %w; edit the file by hand", seat, path, err)
	}
	return replaceFile(path, updated)
}

// sameExceptSeatLanes reports an error unless updated decodes to old with the
// seat's lanes set to lanes.
func sameExceptSeatLanes(old, updated, seat string, lanes []Lane) error {
	var want, got map[string]any
	if _, err := toml.Decode(old, &want); err != nil {
		return err
	}
	if _, err := toml.Decode(updated, &got); err != nil {
		return err
	}
	if want == nil {
		want = map[string]any{}
	}
	seats, _ := want["seats"].(map[string]any)
	if seats == nil {
		seats = map[string]any{}
		want["seats"] = seats
	}
	table, _ := seats[seat].(map[string]any)
	if table == nil {
		table = map[string]any{}
		seats[seat] = table
	}
	entries := make([]any, len(lanes))
	for i, l := range lanes {
		entries[i] = map[string]any{"harness": l.Harness, "model": l.Model}
	}
	table["lanes"] = entries
	if !reflect.DeepEqual(want, got) {
		return errors.New("the rewritten file would change more than the seat's lanes")
	}
	return nil
}
