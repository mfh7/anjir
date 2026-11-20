package install

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

// herdrStatusTimeout is the bound of the one read-only status call of the herdr
// integration note, the same as the plugin list call.
const herdrStatusTimeout = listTimeout

// herdrHarnesses are the harnesses whose herdr agent integration this note
// checks: the two whose seats anjir2 say reaches over a session socket.
var herdrHarnesses = []string{"claude", "pi"}

// OfferHerdrIntegration is the herdr integration step of install: one read-only
// `herdr integration status`, and one line per planned harness that says
// whether herdr binds its sessions. It writes nothing, and nothing it reads is
// parsed into a write.
//
// The status runs with CLAUDE_CONFIG_DIR and PI_CODING_AGENT_DIR set to this
// install's targets, the way the profile line of the harness would: that is how
// herdr resolves the folder it reports on.
func OfferHerdrIntegration(d Dirs, o Options, p PluginDeps, out io.Writer) {
	if o.Dest != "" {
		return
	}
	planned, none := herdrPlanned(d, o.Names)
	if none {
		return
	}
	if o.DryRun {
		fmt.Fprintln(out, "herdr integration: not checked (dry-run)")
		return
	}
	if _, err := p.LookPath("herdr"); err != nil {
		fmt.Fprintln(out, "herdr integration: not checked (herdr not found)")
		return
	}
	raw, err := run(p, herdrStatusTimeout, herdrStatusEnv(d, planned), "herdr", "integration", "status")
	if err != nil {
		fmt.Fprintf(out, "herdr integration: not checked (%v)\n", err)
		return
	}
	for _, name := range herdrHarnesses {
		if !planned[name] {
			continue
		}
		state, ok := herdrState(string(raw), name)
		if !ok {
			continue
		}
		switch {
		case state == "not installed":
			fmt.Fprint(out, herdrNotInstalledNote(d, name))
		case state == "current" || strings.HasPrefix(state, "current ("):
			fmt.Fprintf(out, "herdr integration: %s ok\n", name)
		default:
			// A state anjir2 does not know names no cure: the reader checks it.
			fmt.Fprintf(out, "herdr integration: %s %s (not checked)\n", name, state)
		}
	}
}

// herdrState returns the state herdr reported for name, wherever its line sits
// in the output.
func herdrState(raw, name string) (string, bool) {
	for _, line := range strings.Split(raw, "\n") {
		got, state, ok := parseHerdrStatusLine(line)
		if ok && got == name {
			return state, true
		}
	}
	return "", false
}

// herdrPlanned reports which of herdrHarnesses gets a step, by the same
// planning as the hook and receiver steps, and whether neither does.
func herdrPlanned(d Dirs, names []string) (map[string]bool, bool) {
	planned := map[string]bool{
		"claude": PlansClaudeStep(names, claudeTarget(d)),
		"pi":     plansPiStep(names, piTarget(d)),
	}
	return planned, !planned["claude"] && !planned["pi"]
}

// herdrStatusEnv is the environment the status call adds to this process's, so
// herdr reports on the profiles install targets.
func herdrStatusEnv(d Dirs, planned map[string]bool) []string {
	var env []string
	if planned["claude"] {
		env = append(env, "CLAUDE_CONFIG_DIR="+claudeTarget(d))
	}
	if planned["pi"] {
		env = append(env, "PI_CODING_AGENT_DIR="+piTarget(d))
	}
	return env
}

// parseHerdrStatusLine reads one line of `herdr integration status`, which is
// "<name>: <state> (<path>)". The state is the text between the name and the
// last " (" of the line, so a version stays in it. A line without ": ", or
// without a closing ")" after that last " (", is not a status line.
func parseHerdrStatusLine(line string) (name, state string, ok bool) {
	line = strings.TrimSpace(line)
	i := strings.Index(line, ": ")
	if i < 0 {
		return "", "", false
	}
	name = line[:i]
	last := strings.LastIndex(line, " (")
	if last < i+2 || !strings.HasSuffix(line, ")") {
		return "", "", false
	}
	state = line[i+2 : last]
	if state == "" {
		return "", "", false
	}
	return name, state, true
}

// herdrNotInstalledNote is the line of a harness herdr does not bind: what that
// costs and the one command that installs it.
func herdrNotInstalledNote(d Dirs, harness string) string {
	return fmt.Sprintf("herdr integration: %s is not installed in %s; anjir2 say reaches a %s seat directly only with it. Run: %sherdr integration install %s, then restart the %s seat sessions.\n",
		harness, herdrProfile(d, harness), harness, herdrInstallPrefix(d, harness), harness, harness)
}

// herdrProfile is the profile herdr looks at for harness, as printed.
func herdrProfile(d Dirs, harness string) string {
	if harness == "claude" {
		return ShellPath(claudeTarget(d))
	}
	return ShellPath(piTarget(d))
}

// herdrInstallPrefix is the shell prefix the printed install command needs so
// it runs against the profile install targets: the plugin offers' rule for
// claude, and the receiver warning's test for pi.
func herdrInstallPrefix(d Dirs, harness string) string {
	switch harness {
	case "claude":
		return EnvPrefix(d.claudePluginTarget())
	case "pi":
		target := piTarget(d)
		if d.InheritedAgentDir == "" || filepath.Clean(d.InheritedAgentDir) == filepath.Clean(target) {
			return ""
		}
		return "PI_CODING_AGENT_DIR=" + ShellPath(target) + " "
	}
	return ""
}
