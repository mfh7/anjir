package install

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Dirs locates the folders install writes into. DirsFromEnv fills them from
// the real environment; tests set them to temp dirs.
type Dirs struct {
	Home      string // the user's home directory
	ClaudeDir string // $CLAUDE_CONFIG_DIR, or "" when it is not set
}

// DirsFromEnv returns the real home directory and $CLAUDE_CONFIG_DIR.
func DirsFromEnv() (Dirs, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Dirs{}, fmt.Errorf("home directory: %w", err)
	}
	return Dirs{Home: home, ClaudeDir: os.Getenv("CLAUDE_CONFIG_DIR")}, nil
}

// target is one harness. Config is its config folder, which must exist for an
// unnamed install to write there; Skills is the folder the skill goes into.
type target struct {
	Name   string
	Config string
	Skills string
}

// targets lists the harnesses in install order. Claude Code reads its skills
// from $CLAUDE_CONFIG_DIR/skills when that variable is set.
func targets(d Dirs) []target {
	h := func(parts ...string) string { return filepath.Join(append([]string{d.Home}, parts...)...) }
	claude := target{"claude", h(".claude"), h(".claude", "skills")}
	if d.ClaudeDir != "" {
		claude = target{"claude", d.ClaudeDir, filepath.Join(d.ClaudeDir, "skills")}
	}
	return []target{
		claude,
		{"codex", h(".codex"), h(".codex", "skills")},
		{"agents", h(".agents"), h(".agents", "skills")},
		{"opencode", h(".config", "opencode"), h(".config", "opencode", "skills")},
		{"pi", h(".pi", "agent"), h(".pi", "agent", "skills")},
		{"omp", h(".omp", "agent"), h(".omp", "agent", "skills")},
	}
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
// says why a file was skipped.
type Step struct {
	Harness string
	Skill   string
	Path    string
	Status  string
	Note    string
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
// unknown name, a foreign file, or a symlink at a target stops the whole run
// before anything is written, and every planned file is still reported. A
// named harness gets its folder created; an unnamed one without a config
// folder is skipped. Nothing is ever deleted.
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
