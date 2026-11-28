package install

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Dirs locates the folders install writes into. DirsFromEnv fills Home and the
// inherited variables from the real environment; the caller sets ClaudeDir from
// the target it resolved. Tests set them to temp dirs.
type Dirs struct {
	Home string // the user's home directory
	// ClaudeDir is the Claude profile install targets when it is not the
	// default <Home>/.claude, that is when the repository's claude.home names
	// it. Empty means the default.
	ClaudeDir string
	// InheritedConfigDir is the CLAUDE_CONFIG_DIR this process inherited, or
	// "" when it is unset. It never chooses the target; it only makes the
	// plugin offer pass the target to the claude CLI.
	InheritedConfigDir string
	// InheritedAgentDir is the PI_CODING_AGENT_DIR this process inherited, or
	// "" when it is unset. Like InheritedConfigDir it never chooses the
	// target: it only makes the receiver offer warn that a bare pi in this
	// shell would load another profile.
	InheritedAgentDir string
}

// DirsFromEnv returns the real home directory and the inherited
// CLAUDE_CONFIG_DIR. The inherited value is never the install target.
func DirsFromEnv() (Dirs, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Dirs{}, fmt.Errorf("home directory: %w", err)
	}
	return Dirs{
		Home:               home,
		InheritedConfigDir: os.Getenv("CLAUDE_CONFIG_DIR"),
		InheritedAgentDir:  os.Getenv("PI_CODING_AGENT_DIR"),
	}, nil
}

// target is one harness. Config is its config folder, which must exist for an
// unnamed install to write there; Skills is the folder the skill goes into.
type target struct {
	Name   string
	Config string
	Skills string
}

// targets lists the harnesses in install order. Claude Code reads its skills
// from ClaudeDir/skills when the caller resolved a claude.home target, else
// from <home>/.claude/skills.
func targets(d Dirs) []target {
	h := func(parts ...string) string { return filepath.Join(append([]string{d.Home}, parts...)...) }
	claudeDir := claudeTarget(d)
	claude := target{"claude", claudeDir, filepath.Join(claudeDir, "skills")}
	return []target{
		claude,
		{"codex", h(".codex"), h(".codex", "skills")},
		{"agents", h(".agents"), h(".agents", "skills")},
		{"opencode", h(".config", "opencode"), h(".config", "opencode", "skills")},
		{"pi", h(".pi", "agent"), h(".pi", "agent", "skills")},
		{"omp", h(".omp", "agent"), h(".omp", "agent", "skills")},
	}
}

// claudeTarget is the Claude profile install writes into: the resolved
// claude.home target when there is one, else <home>/.claude.
func claudeTarget(d Dirs) string {
	if d.ClaudeDir != "" {
		return d.ClaudeDir
	}
	return filepath.Join(d.Home, ".claude")
}

// PlansClaudeStep reports whether install plans a Claude step: claude is named,
// or nothing is named and the target folder is there.
func PlansClaudeStep(names []string, target string) bool {
	if len(names) > 0 {
		for _, n := range names {
			if n == "claude" {
				return true
			}
		}
		return false
	}
	return isDir(target)
}

// HarnessNames lists the harness names install accepts, in install order.
func HarnessNames() []string {
	var names []string
	for _, t := range targets(Dirs{}) {
		names = append(names, t.Name)
	}
	return names
}

// Status values of a Step.
const (
	Written    = "written"
	WouldWrite = "would write"
	Skipped    = "skipped"
)

// Step is what install did, or with a dry run would do, for one file. Path is
// the SKILL.md file and Skill its skill name; Harness is empty for --dest. Note
// says why a file was skipped. Refused marks the one step of a harness found by
// its folder that was skipped because a file of it was refused.
type Step struct {
	Harness string
	Skill   string
	Path    string
	Status  string
	Note    string
	Refused bool
}

// Options selects which harnesses install writes and whether it writes at all.
// Names are the harnesses named on the command line: when empty, every harness
// whose config folder exists is used. Dest, when set, writes
// <Dest>/<skill name>/SKILL.md for each skill only and takes no harness names.
type Options struct {
	Names  []string
	Dest   string
	DryRun bool
	// NoPlugins turns the plugin step (OfferPlugins) off.
	NoPlugins bool
	// RepoRoot is the repository install runs in. When it has a
	// .anjir2/project.toml, the skills of the seats that file defines are
	// installed too. Empty means the built-in seats only.
	RepoRoot string
}

// plan is one file install will write, checked before anything is written.
type plan struct {
	harness string
	skill   string
	folder  string
	file    string
	text    string
}

// Install writes the skills as o says. Every target is checked first: an
// unknown name, a foreign file, or a symlink at a target of a named harness or
// of --dest stops the whole run before anything is written, and every planned
// file is still reported. With no harness named, a harness found by its folder
// that holds a refused file is skipped alone (skipRefused) and the others are
// written. A named harness gets its folder created; an unnamed one without a
// config folder is skipped. Nothing is ever deleted.
func Install(d Dirs, o Options) ([]Step, error) {
	skills, err := builtSkills(o.RepoRoot)
	if err != nil {
		return nil, err
	}
	texts := make(map[string]string, len(skills))
	names := make([]string, 0, len(skills))
	for _, s := range skills {
		texts[s.name] = s.text
		names = append(names, s.name)
	}
	plans, skipped, err := planTargets(d, o, names)
	if err != nil {
		return nil, err
	}
	for i := range plans {
		plans[i].text = texts[plans[i].skill]
	}
	refused := make(map[int]error)
	var errs []error
	for i, p := range plans {
		if err := checkTarget(p); err != nil {
			refused[i] = err
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 && len(o.Names) == 0 && o.Dest == "" {
		var dropped []Step
		plans, dropped = skipRefused(plans, refused)
		skipped = append(skipped, dropped...)
		errs = nil
	}
	if len(errs) > 0 {
		steps := skipped
		for i, p := range plans {
			s := Step{Harness: p.harness, Skill: p.skill, Path: p.file, Status: Skipped}
			if err, ok := refused[i]; ok {
				s.Note = err.Error()
			} else {
				s.Note = "not written: another file was refused"
			}
			steps = append(steps, s)
		}
		return steps, errors.Join(errs...)
	}
	steps := skipped
	for _, p := range plans {
		s := Step{Harness: p.harness, Skill: p.skill, Path: p.file, Status: WouldWrite}
		if !o.DryRun {
			if err := writeSkill(p); err != nil {
				return steps, err
			}
			s.Status = Written
		}
		steps = append(steps, s)
	}
	return steps, nil
}

// skipRefused drops every plan of a harness that has a refused file. It returns
// the plans kept and one skipped step per dropped harness, in install order,
// naming the first refusal (quoted, so a path with a newline stays on one line)
// and the count of refused files. Nothing is written through the dropped
// harness's paths; a file there that is a link to a file another harness
// writes still changes with that write.
func skipRefused(plans []plan, refused map[int]error) ([]plan, []Step) {
	bad := map[string][]error{}
	var order []string
	for i, p := range plans {
		if err, ok := refused[i]; ok {
			if bad[p.harness] == nil {
				order = append(order, p.harness)
			}
			bad[p.harness] = append(bad[p.harness], err)
		}
	}
	var kept []plan
	for _, p := range plans {
		if bad[p.harness] == nil {
			kept = append(kept, p)
		}
	}
	var steps []Step
	for _, h := range order {
		errs := bad[h]
		steps = append(steps, Step{Harness: h, Status: Skipped, Refused: true,
			Note: fmt.Sprintf("%q; nothing written through %s's paths (%d of its files refused); name %s to see each one", errs[0].Error(), h, len(errs), h)})
	}
	return kept, steps
}

// planTargets turns the options into the files to write and the harnesses
// skipped. It validates the names and the destination, and writes nothing.
func planTargets(d Dirs, o Options, skills []string) ([]plan, []Step, error) {
	if o.Dest != "" {
		if len(o.Names) > 0 {
			return nil, nil, errors.New("--dest takes no harness names: it writes one folder and nothing else")
		}
		var plans []plan
		for _, name := range skills {
			folder := filepath.Join(o.Dest, name)
			plans = append(plans, plan{skill: name, folder: folder, file: filepath.Join(folder, "SKILL.md")})
		}
		return plans, nil, nil
	}
	if d.Home == "" {
		return nil, nil, errors.New("install: no home directory")
	}
	named := map[string]bool{}
	for _, n := range o.Names {
		if !isHarness(n) {
			return nil, nil, fmt.Errorf("unknown harness %q: the harnesses are %s", n, strings.Join(HarnessNames(), ", "))
		}
		named[n] = true
	}
	var plans []plan
	var skipped []Step
	for _, t := range targets(d) {
		if len(o.Names) > 0 {
			if !named[t.Name] {
				continue
			}
		} else if !isDir(t.Config) {
			skipped = append(skipped, Step{Harness: t.Name, Status: Skipped,
				Note: fmt.Sprintf("no %s folder; name %s to install there anyway", t.Config, t.Name)})
			continue
		}
		for _, name := range skills {
			folder := filepath.Join(t.Skills, name)
			plans = append(plans, plan{harness: t.Name, skill: name, folder: folder, file: filepath.Join(folder, "SKILL.md")})
		}
	}
	return plans, skipped, nil
}

// isHarness reports whether name is a harness install knows.
func isHarness(name string) bool {
	for _, n := range HarnessNames() {
		if n == name {
			return true
		}
	}
	return false
}

// isDir reports whether path is an existing folder (a symlink to one counts).
func isDir(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}

// checkTarget refuses a target that install must not write: a symlink at the
// folder or the file, a non-folder in the folder's place, a non-regular file,
// or a file without the marker line.
func checkTarget(p plan) error {
	if fi, err := os.Lstat(p.folder); err == nil {
		if fi.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symlink: not written", p.folder)
		}
		if !fi.IsDir() {
			return fmt.Errorf("%s is not a folder: not written", p.folder)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	fi, err := os.Lstat(p.file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if fi.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("%s is a symlink: not written", p.file)
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file: not written", p.file)
	}
	data, err := os.ReadFile(p.file)
	if err != nil {
		return err
	}
	if !hasMarker(string(data)) {
		return fmt.Errorf("%s exists and was not written by anjir2 install (no marker line): not overwritten", p.file)
	}
	return nil
}

// hasMarker reports whether one line of text is the install marker.
func hasMarker(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == Marker {
			return true
		}
	}
	return false
}

// writeSkill creates the folder chain and writes the file with mode 0644 (the
// folders 0755). The modes are set explicitly, so the umask does not change them.
func writeSkill(p plan) error {
	if err := makeDirs(p.folder); err != nil {
		return err
	}
	if err := os.WriteFile(p.file, []byte(p.text), 0o644); err != nil {
		return err
	}
	return os.Chmod(p.file, 0o644)
}

// makeDirs creates dir and any missing parent, each new folder with mode 0755.
func makeDirs(dir string) error {
	var missing []string
	for p := dir; ; p = filepath.Dir(p) {
		_, err := os.Lstat(p)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		missing = append(missing, p)
		if filepath.Dir(p) == p {
			break
		}
	}
	for i := len(missing) - 1; i >= 0; i-- {
		if err := os.Mkdir(missing[i], 0o755); err != nil {
			return err
		}
		if err := os.Chmod(missing[i], 0o755); err != nil {
			return err
		}
	}
	return nil
}
