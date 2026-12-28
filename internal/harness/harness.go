package harness

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

//go:embed harnesses.toml
var defaultsTOML string

// Harness is one coding agent's command line, as data. Every template field may hold the placeholders
// {model}, {effort}, {session} and {prompt}; no other {name} is allowed.
type Harness struct {
	Name       string
	Cmd        string
	Args       []string
	ModelArgs  []string
	EffortArgs []string
	// SessionArgs give the new session an id of the caller's choice. Empty for a harness that names its
	// sessions itself. A harness that has only a kind takes the args of its kind.
	SessionArgs []string
	PromptArgs  []string
	// SuggestedModels are model names that init may propose, in preference order. May be empty.
	SuggestedModels []string
	// VersionArgs are the args that print the harness version, for example ["--version"]. May be empty.
	VersionArgs []string
	// ListModelsArgs are the args that print the harness's models, and ListModelsFormat names the parser of
	// that output (see ParseModels). Both empty for a harness that cannot list its models.
	ListModelsArgs   []string
	ListModelsFormat string
	// Kind is the built-in harness whose session files this one writes: a built-in harness is its own kind,
	// and a table such as [pi-b] with kind = "pi" is read as pi. Empty for a new harness without kind.
	Kind string
}

// KindOf returns the kind of the harness named name in table: its Kind when set, else name itself.
func KindOf(table map[string]Harness, name string) string {
	if k := table[name].Kind; k != "" {
		return k
	}
	return name
}

// Opts are the values for one launch. Model, Effort and Session may be empty, in which case their args are
// omitted. Session is left out too for a harness without SessionArgs.
// Prompt must not be empty.
type Opts struct {
	Model   string
	Effort  string
	Session string
	Prompt  string
}

// file is the TOML shape of one harness table. Pointers tell an unset key from an empty list, so an
// override changes only the keys it sets.
type file struct {
	Cmd        *string   `toml:"cmd"`
	Args       *[]string `toml:"args"`
	ModelArgs  *[]string `toml:"model_args"`
	EffortArgs *[]string `toml:"effort_args"`
	PromptArgs *[]string `toml:"prompt_args"`

	SessionArgs     *[]string `toml:"session_args"`
	SuggestedModels *[]string `toml:"suggested_models"`
	VersionArgs     *[]string `toml:"version_args"`
	Kind            *string   `toml:"kind"`

	ListModelsArgs   *[]string `toml:"list_models_args"`
	ListModelsFormat *string   `toml:"list_models_format"`
}

const (
	phModel   = "model"
	phEffort  = "effort"
	phSession = "session"
	phPrompt  = "prompt"
)

// Load returns the harness table: the embedded defaults, with the tables in the file at overridePath merged
// over them. An empty overridePath, or a file that does not exist, means defaults only. A table for an
// unknown name defines a new harness, which needs cmd and a {prompt} in prompt_args.
func Load(overridePath string) (map[string]Harness, error) {
	defaults, err := decode(defaultsTOML, "embedded harnesses.toml")
	if err != nil {
		return nil, err
	}
	table := make(map[string]Harness, len(defaults))
	for name, f := range defaults {
		table[name] = apply(Harness{Name: name, Kind: name}, f)
	}

	if overridePath != "" {
		data, err := os.ReadFile(overridePath)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			// No overrides: the defaults stand.
		case err != nil:
			return nil, fmt.Errorf("read harness overrides: %w", err)
		default:
			overrides, err := decode(string(data), overridePath)
			if err != nil {
				return nil, err
			}
			for name, f := range overrides {
				// Checked on the file, not the merged table: a table that sets one key would
				// otherwise take the other from the default and pass.
				if (f.ListModelsArgs == nil) != (f.ListModelsFormat == nil) {
					return nil, fmt.Errorf("harness %q: list_models_args and list_models_format go together", name)
				}
				h, ok := table[name]
				if !ok {
					h = Harness{Name: name}
				}
				table[name] = apply(h, f)
			}
			// After the merge, so the args of a kind that the file overrides count whatever the order of the map.
			for name, f := range overrides {
				if _, builtIn := defaults[name]; !builtIn && f.SessionArgs == nil {
					h := table[name]
					h.SessionArgs = table[h.Kind].SessionArgs
					table[name] = h
				}
			}
		}
	}

	for _, name := range slices.Sorted(maps.Keys(table)) {
		if err := validate(table[name]); err != nil {
			return nil, fmt.Errorf("harness %q: %w", name, err)
		}
		if k := table[name].Kind; k != "" {
			if _, ok := defaults[k]; !ok {
				return nil, fmt.Errorf("harness %q: kind %q is not a built-in harness (built-in: %s)",
					name, k, strings.Join(slices.Sorted(maps.Keys(defaults)), ", "))
			}
		}
	}
	return table, nil
}

// Build returns the argv for launching h with opts: the command first, then the fixed args, the model args
// (when Model is set), the effort args (when Effort is set), the session args (when Session is set), and the prompt args last. The prompt is one
// argument, unchanged, however many quotes or newlines it has.
func Build(h Harness, opts Opts) ([]string, error) {
	if err := validate(h); err != nil {
		return nil, fmt.Errorf("harness %q: %w", h.Name, err)
	}
	if opts.Prompt == "" {
		return nil, errors.New("prompt is empty")
	}
	if opts.Model != "" && len(h.ModelArgs) == 0 {
		return nil, fmt.Errorf("harness %q takes no model", h.Name)
	}
	if opts.Effort != "" && len(h.EffortArgs) == 0 {
		return nil, fmt.Errorf("harness %q takes no effort", h.Name)
	}

	vals := map[string]string{phModel: opts.Model, phEffort: opts.Effort, phSession: opts.Session, phPrompt: opts.Prompt}
	argv := []string{h.Cmd}
	groups := [][]string{h.Args}
	if opts.Model != "" {
		groups = append(groups, h.ModelArgs)
	}
	if opts.Effort != "" {
		groups = append(groups, h.EffortArgs)
	}
	if opts.Session != "" {
		groups = append(groups, h.SessionArgs)
	}
	groups = append(groups, h.PromptArgs)
	for _, g := range groups {
		for _, tmpl := range g {
			out, skip, err := expand(tmpl, vals)
			if err != nil {
				return nil, fmt.Errorf("harness %q: %w", h.Name, err)
			}
			if !skip {
				argv = append(argv, out)
			}
		}
	}
	return argv, nil
}

// decode parses a harness table file. Keys it does not know are an error, so a typo in an override is caught.
func decode(src, origin string) (map[string]file, error) {
	var out map[string]file
	md, err := toml.Decode(src, &out)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", origin, err)
	}
	if keys := md.Undecoded(); len(keys) > 0 {
		return nil, fmt.Errorf("parse %s: unknown key %s", origin, keys[0])
	}
	return out, nil
}

// apply sets on h each field that f sets.
func apply(h Harness, f file) Harness {
	if f.Cmd != nil {
		h.Cmd = *f.Cmd
	}
	if f.Args != nil {
		h.Args = *f.Args
	}
	if f.ModelArgs != nil {
		h.ModelArgs = *f.ModelArgs
	}
	if f.EffortArgs != nil {
		h.EffortArgs = *f.EffortArgs
	}
	if f.SessionArgs != nil {
		h.SessionArgs = *f.SessionArgs
	}
	if f.PromptArgs != nil {
		h.PromptArgs = *f.PromptArgs
	}
	if f.SuggestedModels != nil {
		h.SuggestedModels = *f.SuggestedModels
	}
	if f.VersionArgs != nil {
		h.VersionArgs = *f.VersionArgs
	}
	if f.Kind != nil {
		h.Kind = *f.Kind
	}
	if f.ListModelsArgs != nil {
		h.ListModelsArgs = *f.ListModelsArgs
	}
	if f.ListModelsFormat != nil {
		h.ListModelsFormat = *f.ListModelsFormat
	}
	return h
}

// validate checks the command, every template's placeholders, and that the prompt can reach the command.
func validate(h Harness) error {
	if h.Cmd == "" {
		return errors.New("cmd is empty")
	}
	all := map[string]string{phModel: "x", phEffort: "x", phSession: "x", phPrompt: "x"}
	groups := []struct {
		key  string
		tmpl []string
	}{
		{"args", h.Args},
		{"model_args", h.ModelArgs},
		{"effort_args", h.EffortArgs},
		{"session_args", h.SessionArgs},
		{"prompt_args", h.PromptArgs},
	}
	for _, g := range groups {
		for _, tmpl := range g.tmpl {
			if _, _, err := expand(tmpl, all); err != nil {
				return fmt.Errorf("%s: %w", g.key, err)
			}
		}
	}
	for _, m := range h.SuggestedModels {
		if m == "" || strings.ContainsAny(m, "{}") {
			return fmt.Errorf("suggested_models: %q is empty or has a brace", m)
		}
	}
	if slices.Contains(h.VersionArgs, "") {
		return errors.New("version_args: empty argument")
	}
	if slices.Contains(h.ListModelsArgs, "") {
		return errors.New("list_models_args: empty argument")
	}
	if (len(h.ListModelsArgs) == 0) != (h.ListModelsFormat == "") {
		return errors.New("list_models_args and list_models_format go together")
	}
	if h.ListModelsFormat != "" && !slices.Contains(modelFormats, h.ListModelsFormat) {
		return fmt.Errorf("list_models_format %q is not one of %s", h.ListModelsFormat, strings.Join(modelFormats, ", "))
	}
	if !slices.ContainsFunc(h.PromptArgs, func(t string) bool { return strings.Contains(t, "{prompt}") }) {
		return errors.New("prompt_args has no {prompt}")
	}
	return nil
}

// expand replaces the placeholders in tmpl with vals, in one pass, so a value is never read as a template.
// skip reports that a placeholder had an empty value, so the caller drops the whole argument.
func expand(tmpl string, vals map[string]string) (out string, skip bool, err error) {
	var b strings.Builder
	rest := tmpl
	for {
		i := strings.IndexByte(rest, '{')
		if i < 0 {
			b.WriteString(rest)
			return b.String(), skip, nil
		}
		b.WriteString(rest[:i])
		j := strings.IndexByte(rest[i:], '}')
		if j < 0 {
			return "", false, fmt.Errorf("unclosed placeholder in %q", tmpl)
		}
		name := rest[i+1 : i+j]
		val, ok := vals[name]
		if !ok {
			return "", false, fmt.Errorf("unknown placeholder {%s} in %q", name, tmpl)
		}
		if val == "" {
			skip = true
		} else {
			b.WriteString(val)
		}
		rest = rest[i+j+1:]
	}
}
