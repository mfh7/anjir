package install

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// Runner runs one program with argv (no shell) and returns its combined
// output. env is added to the environment of the real process. Tests pass a
// fake, so no test starts a process.
type Runner func(ctx context.Context, env []string, name string, args ...string) ([]byte, error)

// PluginDeps are the seams of the plugin step: the command runner, the PATH
// lookup and the answer source. Terminal says whether In is a terminal.
type PluginDeps struct {
	Run      Runner
	LookPath func(name string) (string, error)
	In       io.Reader
	Terminal bool
}

// RealPluginDeps wires the real runner, exec.LookPath and stdin.
func RealPluginDeps() PluginDeps {
	fi, err := os.Stdin.Stat()
	return PluginDeps{
		Run:      runCommand,
		LookPath: exec.LookPath,
		In:       os.Stdin,
		Terminal: err == nil && fi.Mode()&os.ModeCharDevice != 0,
	}
}

// runCommand is the real Runner.
func runCommand(ctx context.Context, env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), env...)
	return cmd.CombinedOutput()
}

const (
	listTimeout    = 30 * time.Second
	installTimeout = 5 * time.Minute
)

// offer is one plugin of one harness: its install commands, the token that
// says it is installed, and the marketplace whose name a marketplace list
// shows (claude and codex).
type offer struct {
	harness     string
	plugin      string
	marketplace string
	cmds        [][]string
	id          string
}

// harnessOffers is the table of offers, in the order they are asked.
var harnessOffers = []struct {
	harness string
	cli     string
	list    []string
	lines   []string // printed first, no question
	offers  []offer
}{
	{"claude", "claude", []string{"plugin", "list", "--json"}, nil, []offer{
		{"claude", "humanizer", "humanizer", [][]string{
			{"claude", "plugin", "marketplace", "add", "https://github.com/blader/humanizer.git"},
			{"claude", "plugin", "install", "humanizer@humanizer"}}, "humanizer@humanizer"},
		{"claude", "antislop", "anti-slop", [][]string{
			{"claude", "plugin", "marketplace", "add", "https://github.com/miqdadbadjuber/anti-slop.git"},
			{"claude", "plugin", "install", "antislop@anti-slop"}}, "antislop@anti-slop"},
	}},
	// codex: plain `plugin list` shows plugins available from marketplaces, so
	// the installed check uses `--json` without --available, which lists only
	// installed ones; only the full id counts.
	{"codex", "codex", []string{"plugin", "list", "--json"}, []string{
		"plugin: codex humanizer: no codex plugin upstream; see https://github.com/blader/humanizer"}, []offer{
		{"codex", "antislop", "anti-slop", [][]string{
			{"codex", "plugin", "marketplace", "add", "https://github.com/miqdadbadjuber/anti-slop.git"},
			{"codex", "plugin", "add", "antislop@anti-slop"}}, "antislop@anti-slop"},
	}},
	{"pi", "pi", []string{"list"}, nil, []offer{
		{"pi", "humanizer", "", [][]string{{"pi", "install", "https://github.com/blader/humanizer"}}, "https://github.com/blader/humanizer"},
		{"pi", "antislop", "", [][]string{{"pi", "install", "https://github.com/miqdadbadjuber/anti-slop"}}, "https://github.com/miqdadbadjuber/anti-slop"},
	}},
}

// pluginDoes is what an installed plugin gives the user, in the words of its
// offer. Every plugin of harnessOffers has an entry; TestPluginDoesCoversEveryOffer
// holds the table to that.
var pluginDoes = map[string]string{
	"humanizer": "a check that finds and rewrites text that sounds machine-written",
	"antislop":  "rules that keep agent output free of generic AI habits",
}

// noInstaller is the harnesses with a CLI but no installer anjir2 knows.
var noInstaller = map[string]bool{"opencode": true, "omp": true}

func joinCmd(argv []string) string { return strings.Join(argv, " ") }

// commands joins the commands for display, each behind prefix.
func (o offer) commands(prefix string) string {
	var parts []string
	for _, c := range o.cmds {
		parts = append(parts, prefix+joinCmd(c))
	}
	return strings.Join(parts, " && ")
}

// EnvPrefix is the `CLAUDE_CONFIG_DIR=<dir> ` prefix a printed command needs;
// empty for no dir. The path is shell-quoted when it needs it.
func EnvPrefix(dir string) string {
	if dir == "" {
		return ""
	}
	return "CLAUDE_CONFIG_DIR=" + ShellPath(dir) + " "
}

// ShellPath quotes path for a shell command line when it holds a character
// outside the set the prefix leaves bare.
func ShellPath(path string) string {
	if strings.IndexFunc(path, func(r rune) bool {
		return !(r < 128 && isAlnum(r) || strings.ContainsRune("/._-", r))
	}) < 0 {
		return path
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

// claudePluginTarget is the Claude profile the claude CLI must be given, or
// "" when a bare claude would pick the target by itself (the target is the
// default and no CLAUDE_CONFIG_DIR is inherited).
func (d Dirs) claudePluginTarget() string {
	if d.ClaudeDir != "" {
		return d.ClaudeDir
	}
	if d.InheritedConfigDir != "" {
		return filepath.Join(d.Home, ".claude")
	}
	return ""
}

// OfferPlugins is the plugin step of install. steps are the result of Install;
// the targets are the harnesses that have a planned skill file. It writes the
// plugin lines and questions to out and never returns an error: a plugin
// result does not change the outcome of install.
func OfferPlugins(d Dirs, o Options, steps []Step, p PluginDeps, out io.Writer) {
	if o.NoPlugins || o.Dest != "" {
		return
	}
	present := map[string]bool{}
	for _, s := range steps {
		if s.Harness != "" && s.Path != "" {
			present[s.Harness] = true
		}
	}
	in := bufio.NewReader(p.In)
	for _, h := range harnessOffers {
		if !present[h.harness] {
			continue
		}
		var henv []string
		prefix := ""
		if h.harness == "claude" {
			if target := d.claudePluginTarget(); target != "" {
				henv = []string{"CLAUDE_CONFIG_DIR=" + target}
				prefix = EnvPrefix(target)
			}
		}
		for _, l := range h.lines {
			fmt.Fprintln(out, l)
		}
		if _, err := p.LookPath(h.cli); err != nil {
			for _, of := range h.offers {
				fmt.Fprintf(out, "plugin: %s: %s not found on PATH; to get %s run: %s\n", h.harness, h.cli, of.plugin, of.commands(prefix))
			}
			continue
		}
		for _, of := range h.offers {
			offerOne(out, in, p, o.DryRun, henv, prefix, h.list, of)
		}
	}
	for _, name := range HarnessNames() {
		if noInstaller[name] && present[name] {
			fmt.Fprintf(out, "plugin: %s: no plugin installer known to anjir2; get humanizer from https://github.com/blader/humanizer and antislop from https://github.com/miqdadbadjuber/anti-slop\n", name)
		}
	}
}

func offerOne(out io.Writer, in *bufio.Reader, p PluginDeps, dryRun bool, env []string, prefix string, list []string, of offer) {
	cli := of.harness
	if raw, err := run(p, listTimeout, env, cli, list...); err == nil && hasToken(string(raw), of.id) {
		fmt.Fprintf(out, "plugin: %s %s: already installed: skipped\n", of.harness, of.plugin)
		return
	}
	reason := ""
	switch {
	case dryRun:
		reason = "dry-run"
	case !p.Terminal:
		reason = "not a terminal"
	default:
		fmt.Fprintf(out, "plugin: %s %s: install runs: %s\n", of.harness, of.plugin, of.commands(prefix))
		fmt.Fprintf(out, "Add %s to %s (%s)? Yes: agents you run in %s can use it. No: %s works as before, without it. [y/N] ", of.plugin, of.harness, pluginDoes[of.plugin], of.harness, of.harness)
		line, err := in.ReadString('\n')
		ans := strings.ToLower(strings.TrimSpace(line))
		switch {
		case err != nil:
			// A read error or EOF is no answer, even after "y" without a newline.
			reason = "no answer"
			fmt.Fprintln(out)
		case ans == "y" || ans == "yes":
		case ans == "":
			reason = "no answer"
		default:
			reason = "answered no"
		}
	}
	if reason != "" {
		fmt.Fprintf(out, "plugin: %s %s: not installed (%s); to install run: %s\n", of.harness, of.plugin, reason, of.commands(prefix))
		return
	}
	cmds := of.cmds
	note := ""
	if of.marketplace != "" {
		if raw, err := run(p, listTimeout, env, cli, "plugin", "marketplace", "list"); err == nil && hasToken(string(raw), of.marketplace) {
			cmds = cmds[1:]
			note = " (marketplace already added)"
		}
	}
	for _, c := range cmds {
		if raw, err := run(p, installTimeout, env, c[0], c[1:]...); err != nil {
			fmt.Fprintf(out, "plugin: %s %s: failed at %s: %v: %s\n", of.harness, of.plugin, prefix+joinCmd(c), err, firstLine(string(raw)))
			return
		}
	}
	fmt.Fprintf(out, "plugin: %s %s: installed%s\n", of.harness, of.plugin, note)
}

// run calls the runner under a timeout.
func run(p PluginDeps, timeout time.Duration, env []string, name string, args ...string) ([]byte, error) {
	if p.Run == nil {
		return nil, errors.New("no command runner")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return p.Run(ctx, env, name, args...)
}

func firstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

// hasToken reports whether tok occurs in text as a whole token: the characters
// next to it are not part of an id (letters, digits, @ _ - / :), and a dot
// followed by a letter or digit continues the token.
func hasToken(text, tok string) bool {
	for i := 0; ; {
		j := strings.Index(text[i:], tok)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(tok)
		i = start + 1
		if start > 0 && isTokenChar(rune(text[start-1])) {
			continue
		}
		if end < len(text) {
			c := rune(text[end])
			if isTokenChar(c) || (c == '.' && end+1 < len(text) && isAlnum(rune(text[end+1]))) {
				continue
			}
		}
		return true
	}
}

func isAlnum(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func isTokenChar(r rune) bool {
	return isAlnum(r) || strings.ContainsRune("@_-/:", r)
}
