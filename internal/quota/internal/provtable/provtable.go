// Package provtable holds the quota providers as data: where each usage
// endpoint is, which headers carry the credential, and where the windows sit in
// the JSON body. The embedded providers.toml holds the built-in providers; a
// [provider.<name>] table in the per-user quota.toml adds a provider or replaces
// one whole. Nothing here makes a request.
package provtable

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
)

//go:embed providers.toml
var defaultsTOML string

// Window is one window at a fixed path in the body, with its name.
type Window struct {
	Path string `toml:"path"`
	Name string `toml:"name"`
}

// Provider is one usage endpoint and the map of its body. The windows come in
// exactly one of three forms: List (a path to an array, each item a window),
// Keys (a path to an object, each member a window, in key order) or Window
// (fixed paths). Paths are dotted; "" in List or Keys is the top of the body.
type Provider struct {
	Name string `toml:"-"`
	// Lane is the machine line's lane name.
	Lane string `toml:"lane"`
	// URL is an https URL with no placeholder in it.
	URL string `toml:"url"`
	// Headers are request headers; a value may hold {token} and {account_id}.
	Headers map[string]string `toml:"headers"`

	List   *string  `toml:"list"`
	Keys   *string  `toml:"keys"`
	Window []Window `toml:"window"`
	// WindowSeconds is the path of a window's length in seconds, relative to
	// each window; nil uses only the table's names.
	WindowSeconds *string `toml:"window_seconds"`
	// NameAt is the path of the window name inside a List item.
	NameAt string `toml:"name"`
	// Names maps a raw name (a List item's name or a Keys member's key) to the
	// machine window name; an unmapped Keys name is kept as it is.
	Names map[string]string `toml:"names"`
	// NameOther names an unmapped List window; each {path} comes from the item.
	NameOther string `toml:"name_other"`

	// The measure is UsedPct, or Used with Limit, or Used with Remaining.
	UsedPct   string `toml:"used_pct"`
	Used      string `toml:"used"`
	Limit     string `toml:"limit"`
	Remaining string `toml:"remaining"`

	// Resets is the reset time's path; ResetsFormat: unix_s, unix_ms or rfc3339.
	Resets       string `toml:"resets"`
	ResetsFormat string `toml:"resets_format"`

	// Plan is the path of the plan name in the body, read once per body; ""
	// reads no plan.
	Plan string `toml:"plan"`

	// Color is the provider's display colour, "#rrggbb"; "" has none.
	Color Color `toml:"color"`
	// Display is the provider's name on the dashboard, such as "Qwen"; ""
	// shows the built-in name or the lane.
	Display Display `toml:"display"`

	// Cmd is a command that prints the windows itself (D-1341); a table with
	// cmd takes lane, cmd, color and display only.
	Cmd string `toml:"cmd"`
}

// Color is a display colour, "#rrggbb". It decodes from any TOML value, so a
// wrong one is a warning in Load, not a table left out.
type Color string

// UnmarshalTOML keeps a string as it is and writes any other value with %v,
// which no colour matches.
func (c *Color) UnmarshalTOML(v any) error {
	s, ok := v.(string)
	if !ok {
		s = fmt.Sprint(v)
	}
	*c = Color(s)
	return nil
}

// Display is a provider's display name. It decodes from any TOML value, so a
// wrong one is a warning in Load, not a table left out.
type Display string

// UnmarshalTOML keeps a string as it is and writes any other value with %v.
func (d *Display) UnmarshalTOML(v any) error {
	s, ok := v.(string)
	if !ok {
		s = fmt.Sprint(v)
	}
	*d = Display(s)
	return nil
}

// maxDisplay is the most runes a display name may have, as for a plan name.
const maxDisplay = 40

// displayOK reports whether d is 1 to maxDisplay printable runes, not all
// spaces: a name from a config file never puts an escape sequence on screen.
func displayOK(d Display) bool {
	s := string(d)
	if strings.TrimSpace(s) == "" || utf8.RuneCountInString(s) > maxDisplay {
		return false
	}
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

// displayKey returns the display key of the user table name as the file
// spells it, nil when the table has none. The decode of a table folds the case
// of a key into its field, DISPLAY into Display, so a lookup of one spelling
// would skip the display rule and Validate would leave the whole table out.
func displayKey(md toml.MetaData, name string) toml.Key {
	for _, k := range md.Keys() {
		if len(k) == 3 && strings.EqualFold(k[0], "provider") && k[1] == name && strings.EqualFold(k[2], "display") {
			return k
		}
	}
	return nil
}

// embedded is the shape of providers.toml.
type embedded struct {
	Provider map[string]Provider          `toml:"provider"`
	Source   map[string]map[string]Source `toml:"source"`
}

// decodeEmbedded reads providers.toml; an unknown key is an error.
func decodeEmbedded() (embedded, error) {
	var t embedded
	md, err := toml.Decode(defaultsTOML, &t)
	if err != nil {
		return embedded{}, fmt.Errorf("parse embedded providers.toml: %w", err)
	}
	if keys := md.Undecoded(); len(keys) > 0 {
		return embedded{}, fmt.Errorf("parse embedded providers.toml: unknown key %s", keys[0])
	}
	return t, nil
}

// Defaults returns the built-in providers of the embedded providers.toml.
func Defaults() (map[string]Provider, error) {
	t, err := decodeEmbedded()
	if err != nil {
		return nil, err
	}
	out := make(map[string]Provider, len(t.Provider))
	for _, name := range slices.Sorted(maps.Keys(t.Provider)) {
		p := t.Provider[name]
		p.Name = name
		if err := check(out, p); err != nil {
			return nil, fmt.Errorf("embedded provider %q: %w", name, err)
		}
		out[name] = p
	}
	return out, nil
}

// Load returns the built-in providers with the [provider.<name>] tables of the
// per-user quota file at path merged over them, each replacing the built-in
// table of its name whole; a table that replaces a built-in one keeps its lane.
// A bad user table is left out with a warning, so a
// broken per-user file never blocks a launch; only a syntax error is an error.
func Load(path string) (map[string]Provider, []string, error) {
	out, err := Defaults()
	if err != nil {
		return nil, nil, err
	}
	defaults := maps.Clone(out)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	var file struct {
		Provider toml.Primitive `toml:"provider"`
	}
	md, err := toml.Decode(string(data), &file)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	if !md.IsDefined("provider") {
		return out, nil, nil
	}
	var tables map[string]toml.Primitive
	typ := md.Type("provider")
	if err := md.PrimitiveDecode(file.Provider, &tables); err != nil || (typ != "" && typ != "Hash") {
		return out, []string{fmt.Sprintf("%s: [provider] left out: want a table, not %s", path, typ)}, nil
	}
	var warnings []string
	kept := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(tables)) {
		p := Provider{Name: name}
		err := md.PrimitiveDecode(tables[name], &p)
		if err == nil && md.IsDefined("provider", name, "color") && !colorRe.MatchString(string(p.Color)) {
			// A wrong colour, "" included, only loses the colour; the
			// quota still reads.
			warnings = append(warnings, fmt.Sprintf("%s: [provider.%s] color %q left out: want #rrggbb", path, name, p.Color))
			p.Color = ""
		}
		if key := displayKey(md, name); err == nil && key != nil && (md.Type(key...) != "String" || !displayOK(p.Display)) {
			// A wrong display name, a number or "" included, only loses the
			// name; the quota still reads.
			warnings = append(warnings, fmt.Sprintf("%s: [provider.%s] display %q left out: want 1 to %d printable characters", path, name, p.Display, maxDisplay))
			p.Display = ""
		}
		if err == nil && name == "openai" && p.Lane == oldOpenAILane {
			// The openai lane was named chatgpt; a table written then keeps
			// working, with a warning that names the new lane.
			p.Lane = defaults[name].Lane
			warnings = append(warnings, fmt.Sprintf("%s: [provider.openai] lane %q is read as %q; write lane = %q", path, oldOpenAILane, p.Lane, p.Lane))
		}
		if err == nil {
			err = check(out, p)
		}
		if builtin, ok := defaults[name]; err == nil && ok && p.Lane != builtin.Lane {
			// v1's lanes keep their positions only while a replaced built-in
			// keeps its lane.
			err = fmt.Errorf("lane %q: the built-in provider %s keeps its lane %q", p.Lane, name, builtin.Lane)
		}
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: [provider.%s] left out: %v", path, name, err))
			continue
		}
		out[name] = p
		kept[name] = true
	}
	for _, k := range md.Undecoded() {
		if len(k) >= 3 && k[0] == "provider" && kept[k[1]] {
			warnings = append(warnings, fmt.Sprintf("%s: unknown key %q in [provider.%s]", path, k[len(k)-1], k[1]))
		}
	}
	return out, warnings, nil
}

// oldOpenAILane is the openai provider's former lane name.
const oldOpenAILane = "chatgpt"

var (
	// laneRe and windowRe keep a name safe inside a machine line.
	laneRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	windowRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	// headerRe is an RFC 7230 token.
	headerRe = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")
	// placeRe finds the {name} placeholders of a template.
	placeRe = regexp.MustCompile(`\{([^{}]*)\}`)
	colorRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
)

// Validate checks one provider table. A token never goes into the URL: the URL
// takes no placeholder at all, and {token} is allowed in header values only.
func Validate(p Provider) error {
	if !laneRe.MatchString(p.Lane) {
		return fmt.Errorf("lane %q: want lower-case letters, digits and -", p.Lane)
	}
	if p.Color != "" && !colorRe.MatchString(string(p.Color)) {
		return fmt.Errorf("color %q: want #rrggbb", p.Color)
	}
	if p.Display != "" && !displayOK(p.Display) {
		return fmt.Errorf("display %q: want 1 to %d printable characters", p.Display, maxDisplay)
	}
	if p.Cmd != "" {
		if strings.TrimSpace(p.Cmd) == "" {
			return errors.New("cmd is blank")
		}
		if !reflect.DeepEqual(p, Provider{Name: p.Name, Lane: p.Lane, Cmd: p.Cmd, Color: p.Color, Display: p.Display}) {
			return errors.New("cmd: a command provider takes lane, cmd, color and display only")
		}
		return nil
	}
	if err := checkURL(p.URL); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(p.Headers)) {
		if err := checkHeader(name, p.Headers[name]); err != nil {
			return err
		}
	}
	if err := checkWindows(p); err != nil {
		return err
	}
	if err := checkMeasure(p); err != nil {
		return err
	}
	if p.Plan != "" {
		if err := checkPath("plan", p.Plan, false); err != nil {
			return err
		}
	}
	switch {
	case p.Resets == "" && p.ResetsFormat != "":
		return errors.New("resets_format without resets")
	case p.Resets != "" && !slices.Contains([]string{"unix_s", "unix_ms", "rfc3339"}, p.ResetsFormat):
		return fmt.Errorf("resets_format %q: want unix_s, unix_ms or rfc3339", p.ResetsFormat)
	case p.Resets != "":
		return checkPath("resets", p.Resets, false)
	}
	return nil
}

func checkURL(raw string) error {
	if strings.ContainsAny(raw, "{}") {
		return fmt.Errorf("url %q: no placeholder may go in the url", raw)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return fmt.Errorf("url %q: want an https url with a host and no user", raw)
	}
	return nil
}

func checkHeader(name, value string) error {
	if !headerRe.MatchString(name) {
		return fmt.Errorf("header name %q is not an HTTP token", name)
	}
	if strings.ContainsAny(value, "\r\n\x00") {
		return fmt.Errorf("header %s: a value may not hold a line break or NUL", name)
	}
	for _, m := range placeRe.FindAllStringSubmatch(value, -1) {
		if m[1] != "token" && m[1] != "account_id" {
			return fmt.Errorf("header %s: unknown placeholder {%s}: it takes {token} and {account_id}", name, m[1])
		}
	}
	if strings.Count(value, "{") != strings.Count(value, "}") || strings.Count(value, "{") != len(placeRe.FindAllString(value, -1)) {
		return fmt.Errorf("header %s: unbalanced braces", name)
	}
	return nil
}

func checkWindows(p Provider) error {
	set := []bool{p.List != nil, p.Keys != nil, len(p.Window) > 0}
	if len(slices.DeleteFunc(set, func(b bool) bool { return !b })) != 1 {
		return errors.New("want exactly one of list, keys and window")
	}
	for _, raw := range slices.Sorted(maps.Keys(p.Names)) {
		if !windowRe.MatchString(p.Names[raw]) {
			return fmt.Errorf("names: window name %q: want letters, digits, ., _ and -", p.Names[raw])
		}
	}
	switch {
	case p.List != nil:
		if p.WindowSeconds != nil {
			return errors.New("window_seconds goes with window only")
		}
		if err := checkPath("name", p.NameAt, false); err != nil {
			return err
		}
		for _, m := range placeRe.FindAllStringSubmatch(p.NameOther, -1) {
			if err := checkPath("name_other", m[1], false); err != nil {
				return err
			}
		}
		return checkPath("list", *p.List, true)
	case p.NameAt != "" || p.NameOther != "":
		return errors.New("name and name_other go with list only")
	case p.Keys != nil:
		if p.WindowSeconds != nil {
			return errors.New("window_seconds goes with window only")
		}
		return checkPath("keys", *p.Keys, true)
	case len(p.Names) > 0:
		return errors.New("names goes with list or keys only")
	}
	if p.WindowSeconds != nil {
		if err := checkPath("window_seconds", *p.WindowSeconds, false); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, w := range p.Window {
		if err := checkPath("window path", w.Path, false); err != nil {
			return err
		}
		if !windowRe.MatchString(w.Name) || seen[w.Name] {
			return fmt.Errorf("window name %q: want a unique name of letters, digits, ., _ and -", w.Name)
		}
		seen[w.Name] = true
	}
	return nil
}

func checkMeasure(p Provider) error {
	switch {
	case p.UsedPct != "" && p.Used == "" && p.Limit == "" && p.Remaining == "":
		return checkPath("used_pct", p.UsedPct, false)
	case p.UsedPct == "" && p.Used != "" && (p.Limit == "") != (p.Remaining == ""):
		if err := checkPath("used", p.Used, false); err != nil {
			return err
		}
		return checkPath("limit or remaining", p.Limit+p.Remaining, false)
	}
	return errors.New("want used_pct, or used with limit, or used with remaining")
}

// checkPath refuses an empty step, and an empty path unless top allows "" (the
// top of the body).
func checkPath(key, path string, top bool) error {
	if (path == "" && !top) || (path != "" && slices.Contains(strings.Split(path, "."), "")) {
		return fmt.Errorf("%s %q: want a dotted path with no empty step", key, path)
	}
	return nil
}

// check validates p and refuses a lane that another provider in ps has.
func check(ps map[string]Provider, p Provider) error {
	if err := Validate(p); err != nil {
		return err
	}
	for _, other := range slices.Sorted(maps.Keys(ps)) {
		if other != p.Name && ps[other].Lane == p.Lane {
			return fmt.Errorf("lane %q is taken by provider %q", p.Lane, other)
		}
	}
	return nil
}
