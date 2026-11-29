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

// rosterHeader matches a [[roster]] header line, a trailing comment allowed.
var rosterHeader = regexp.MustCompile(`^[ \t]*\[\[[ \t]*roster[ \t]*\]\][ \t]*(#.*)?$`)

// RosterFile is repoRoot's project.toml as read for a roster rewrite: its
// bytes, its [[roster]] lanes in file order and the text of each lane's block.
type RosterFile struct {
	Path  string
	Text  []byte
	Lanes []Lane
	// blocks[i] is the line range of Lanes[i]: the comment lines directly
	// above its header, the header and its key lines.
	blocks [][2]int
	lines  []string
	// raw[i] is Lanes[i] as the file decodes it, every key included.
	raw []map[string]any
	// eol is the file's line ending, "\r\n" when its first line ends so.
	eol string
}

// RosterPick is one lane of a new roster order: Old is the index of a lane
// of the file, whose block is kept byte for byte, or -1 for a new Lane, of
// which only the harness and the model are written. Any other index is
// refused.
type RosterPick struct {
	Old  int
	Lane Lane
}

// ReadRoster reads repoRoot's project.toml and finds its [[roster]] blocks.
// A block is the header line, the key lines after it up to the first blank
// line, comment line or table header, and the comment lines directly above
// the header. A roster written inline (roster = [...], empty included), or a
// count of header lines that differs from the decoded lanes, is refused.
func ReadRoster(repoRoot string) (RosterFile, error) {
	path := filepath.Join(repoRoot, StateDir, "project.toml")
	text, err := os.ReadFile(path)
	if err != nil {
		return RosterFile{}, err
	}
	var v struct {
		Roster []Lane `toml:"roster"`
	}
	md, err := toml.Decode(string(text), &v)
	if err != nil {
		return RosterFile{}, fmt.Errorf("failed to parse %s: %w", path, err)
	}
	if md.IsDefined("roster") && md.Type("roster") != "ArrayHash" {
		return RosterFile{}, fmt.Errorf("%s writes the roster inline (roster = [...]); edit the file by hand", path)
	}
	var raw struct {
		Roster []map[string]any `toml:"roster"`
	}
	if _, err := toml.Decode(string(text), &raw); err != nil {
		return RosterFile{}, fmt.Errorf("failed to parse %s: %w", path, err)
	}
	f := RosterFile{Path: path, Text: text, Lanes: v.Roster, raw: raw.Roster, eol: "\n", lines: strings.SplitAfter(string(text), "\n")}
	if i := bytes.IndexByte(text, '\n'); i > 0 && text[i-1] == '\r' {
		f.eol = "\r\n"
	}
	for i := 0; i < len(f.lines); i++ {
		if !rosterHeader.MatchString(strings.TrimRight(f.lines[i], "\r\n")) {
			continue
		}
		start := i
		for start > 0 && strings.HasPrefix(strings.TrimSpace(f.lines[start-1]), "#") {
			start--
		}
		end := i + 1
		for end < len(f.lines) {
			l := strings.TrimSpace(f.lines[end])
			if l == "" || strings.HasPrefix(l, "#") || strings.HasPrefix(l, "[") {
				break
			}
			end++
		}
		f.blocks = append(f.blocks, [2]int{start, end})
		i = end - 1
	}
	if len(f.blocks) != len(f.Lanes) {
		return RosterFile{}, fmt.Errorf("%s holds %d roster lanes in %d [[roster]] lines; edit the file by hand", path, len(f.Lanes), len(f.blocks))
	}
	return f, nil
}

// WriteRoster writes order as f's [[roster]]: the blocks of the old lanes it
// keeps, in its order, and a new block per new lane, all where the first old
// block stood (at the end of the file when there was none); every other line
// stays byte for byte. It writes nothing when the file changed since f was
// read, or when the rewritten file would decode to anything but the old file
// with the new roster. The new file replaces the old one in one rename, with
// the old file's permissions.
func WriteRoster(f RosterFile, order []RosterPick) error {
	now, err := os.ReadFile(f.Path)
	if err != nil {
		return err
	}
	if !bytes.Equal(now, f.Text) {
		return fmt.Errorf("%s changed while picking; nothing changed", f.Path)
	}
	var blocks []string
	want := make([]map[string]any, len(order))
	for i, p := range order {
		if p.Old == -1 {
			if p.Lane.Harness == "" {
				return fmt.Errorf("roster lane %d has no harness; nothing written", i+1)
			}
			want[i] = map[string]any{"harness": p.Lane.Harness}
			if p.Lane.Model != "" {
				want[i]["model"] = p.Lane.Model
			}
			blocks = append(blocks, strings.ReplaceAll(newRosterBlock(p.Lane), "\n", f.eol))
			continue
		}
		if p.Old < 0 || p.Old >= len(f.blocks) || slices.ContainsFunc(order[:i], func(q RosterPick) bool { return q.Old == p.Old }) {
			return fmt.Errorf("roster lane %d of %s is not there or picked twice; nothing written", p.Old+1, f.Path)
		}
		b := strings.Join(f.lines[f.blocks[p.Old][0]:f.blocks[p.Old][1]], "")
		if !strings.HasSuffix(b, "\n") {
			b += f.eol
		}
		want[i] = f.raw[p.Old]
		blocks = append(blocks, b)
	}
	updated := rosterText(f, strings.Join(blocks, f.eol))
	if err := sameExceptRoster(string(f.Text), updated, want); err != nil {
		return fmt.Errorf("cannot rewrite [[roster]] in %s, nothing written: %w; edit the file by hand", f.Path, err)
	}
	return replaceFile(f.Path, updated)
}

// rosterText is f's text with its roster blocks taken out and roster put
// where the first of them stood, or at the end.
func rosterText(f RosterFile, roster string) string {
	var out strings.Builder
	next, placed := 0, false
	for i := 0; i < len(f.lines); i++ {
		if next < len(f.blocks) && i == f.blocks[next][0] {
			i = f.blocks[next][1] - 1
			next++
			if !placed {
				out.WriteString(roster)
				placed = true
				continue
			}
			for i+1 < len(f.lines) && strings.TrimSpace(f.lines[i+1]) == "" && (next >= len(f.blocks) || i+1 < f.blocks[next][0]) {
				i++
			}
			continue
		}
		out.WriteString(f.lines[i])
	}
	if !placed && roster != "" {
		s := out.String()
		if s != "" && !strings.HasSuffix(s, "\n") {
			out.WriteString(f.eol)
		}
		out.WriteString(f.eol + roster)
	}
	s := out.String()
	if endsBlank(s) && !endsBlank(string(f.Text)) {
		s = strings.TrimRight(s, "\r\n") + f.eol
	}
	return s
}

// endsBlank reports whether s ends in a blank line, LF or CRLF.
func endsBlank(s string) bool {
	return strings.HasSuffix(s, "\n\n") || strings.HasSuffix(s, "\n\r\n")
}

// newRosterBlock is the [[roster]] block of a new lane: its harness and, when
// set, its model.
func newRosterBlock(l Lane) string {
	var buf bytes.Buffer
	_ = toml.NewEncoder(&buf).Encode(struct {
		Harness string `toml:"harness"`
		Model   string `toml:"model,omitempty"`
	}{l.Harness, l.Model})
	return "[[roster]]\n" + buf.String()
}

// sameExceptRoster reports an error unless updated decodes to old with its
// roster replaced by want, every key of every lane compared.
func sameExceptRoster(old, updated string, want []map[string]any) error {
	var was, got map[string]any
	if _, err := toml.Decode(old, &was); err != nil {
		return err
	}
	if _, err := toml.Decode(updated, &got); err != nil {
		return err
	}
	roster, _ := got["roster"].([]map[string]any)
	delete(was, "roster")
	delete(got, "roster")
	if !reflect.DeepEqual(was, got) {
		return errors.New("the rewritten file would change more than [[roster]]")
	}
	if len(roster) != len(want) || len(want) > 0 && !reflect.DeepEqual(roster, want) {
		return errors.New("the rewritten [[roster]] would not hold the picked lanes")
	}
	return nil
}

// replaceFile writes text to a temporary file next to path and renames it over
// path, keeping path's permissions.
func replaceFile(path, text string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".project.toml-*")
	if err != nil {
		return err
	}
	_, werr := tmp.WriteString(text)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr, os.Chmod(tmp.Name(), info.Mode().Perm())); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}
