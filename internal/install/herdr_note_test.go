package install

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// herdrStatusSample is the `herdr integration status` output of the trial
// machine, the sample the parse and the note are pinned on.
const herdrStatusSample = `pi: not installed (/tmp/ac2/.pi/agent/extensions/herdr-agent-state.ts)
omp: not installed (/tmp/ac2/.omp/agent/extensions/herdr-omp-agent-state.ts)
claude: current (v11) (/tmp/ac2/.claude/hooks/herdr-agent-state.sh)
codex: not installed (/tmp/ac2/.codex/herdr-agent-state.sh)
`

// herdrDeps is a plugin seam whose status call answers with out, or fails, and
// that records every call and the environment it got.
type herdrDeps struct {
	lookErr error
	out     string
	runErr  error
	calls   []string
	envs    [][]string
}

func (h *herdrDeps) deps() PluginDeps {
	return PluginDeps{
		LookPath: func(name string) (string, error) {
			if name == "herdr" && h.lookErr == nil {
				return "/bin/herdr", nil
			}
			if name == "herdr" {
				return "", h.lookErr
			}
			return "/bin/x", nil
		},
		Run: func(_ context.Context, env []string, name string, args ...string) ([]byte, error) {
			h.calls = append(h.calls, name+" "+strings.Join(args, " "))
			h.envs = append(h.envs, env)
			if h.runErr != nil {
				return []byte(h.out), h.runErr
			}
			return []byte(h.out), nil
		},
		In: strings.NewReader(""),
	}
}

// notInstalledLine is the install note of harness under the profile of d, with
// the prefix the printed command needs.
func notInstalledLine(d Dirs, harness, prefix string) string {
	profile := claudeTarget(d)
	if harness == "pi" {
		profile = piTarget(d)
	}
	return fmt.Sprintf("herdr integration: %s is not installed in %s; anjir2 say reaches a %s seat directly only with it. Run: %sherdr integration install %s, then restart the %s seat sessions.",
		harness, ShellPath(profile), harness, prefix, harness, harness)
}

// TestInstallHerdrIntegrationNote: the status call runs once, on the profiles
// install targets, and each planned harness gets the line its state names.
func TestInstallHerdrIntegrationNote(t *testing.T) {
	t.Run("sample: claude current, pi not installed", func(t *testing.T) {
		home := t.TempDir()
		d := Dirs{Home: home}
		if err := mkdirProfile(claudeTarget(d), piTarget(d)); err != nil {
			t.Fatal(err)
		}
		h := &herdrDeps{out: herdrStatusSample}
		var out strings.Builder
		OfferHerdrIntegration(d, Options{}, h.deps(), &out)

		want := "herdr integration: claude ok\n" +
			"herdr integration: pi is not installed in " + ShellPath(piTarget(d)) +
			"; anjir2 say reaches a pi seat directly only with it. Run: herdr integration install pi, then restart the pi seat sessions.\n"
		if out.String() != want {
			t.Errorf("output =\n%s\nwant:\n%s", out.String(), want)
		}
		if len(h.calls) != 1 || h.calls[0] != "herdr integration status" {
			t.Errorf("calls = %v, want one status call", h.calls)
		}
		if got, want := strings.Join(h.envs[0], " "), "CLAUDE_CONFIG_DIR="+claudeTarget(d)+" PI_CODING_AGENT_DIR="+piTarget(d); got != want {
			t.Errorf("status env = %q, want %q", got, want)
		}
	})

	t.Run("both not installed, other claude target", func(t *testing.T) {
		d := Dirs{Home: t.TempDir(), ClaudeDir: filepath.Join(t.TempDir(), "dev")}
		if err := mkdirProfile(piTarget(d)); err != nil {
			t.Fatal(err)
		}
		out_status := "claude: not installed (" + claudeTarget(d) + "/hooks/herdr-agent-state.sh)\n" +
			"pi: not installed (" + piTarget(d) + "/extensions/herdr-agent-state.ts)\n"
		h := &herdrDeps{out: out_status}
		var out strings.Builder
		OfferHerdrIntegration(d, Options{Names: []string{"claude", "pi"}}, h.deps(), &out)

		want := notInstalledLine(d, "claude", "CLAUDE_CONFIG_DIR="+ShellPath(claudeTarget(d))+" ") + "\n" +
			notInstalledLine(d, "pi", "") + "\n"
		if out.String() != want {
			t.Errorf("output =\n%s\nwant:\n%s", out.String(), want)
		}
	})

	t.Run("herdr not found", func(t *testing.T) {
		d := Dirs{Home: t.TempDir()}
		if err := mkdirProfile(claudeTarget(d), piTarget(d)); err != nil {
			t.Fatal(err)
		}
		h := &herdrDeps{lookErr: errors.New("executable file not found in $PATH")}
		var out strings.Builder
		OfferHerdrIntegration(d, Options{}, h.deps(), &out)
		if got, want := out.String(), "herdr integration: not checked (herdr not found)\n"; got != want {
			t.Errorf("output = %q, want %q", got, want)
		}
		if len(h.calls) != 0 {
			t.Errorf("calls = %v, want none without herdr", h.calls)
		}
	})

	t.Run("status fails", func(t *testing.T) {
		d := Dirs{Home: t.TempDir()}
		if err := mkdirProfile(claudeTarget(d), piTarget(d)); err != nil {
			t.Fatal(err)
		}
		h := &herdrDeps{out: "boom", runErr: errors.New("exit status 1")}
		var out strings.Builder
		OfferHerdrIntegration(d, Options{}, h.deps(), &out)
		if got, want := out.String(), "herdr integration: not checked (exit status 1)\n"; got != want {
			t.Errorf("output = %q, want %q", got, want)
		}
	})

	t.Run("state pins", func(t *testing.T) {
		d := Dirs{Home: t.TempDir()}
		if err := mkdirProfile(claudeTarget(d)); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			name   string
			status string
			want   string
		}{
			{
				name:   "current with a version",
				status: "claude: current (v11) (/p/herdr-agent-state.sh)\n",
				want:   "herdr integration: claude ok\n",
			},
			{
				name:   "not installed",
				status: "claude: not installed (/p/herdr-agent-state.sh)\n",
				want:   notInstalledLine(d, "claude", "") + "\n",
			},
			{
				name:   "outdated",
				status: "claude: outdated (v9) (/p/herdr-agent-state.sh)\n",
				want:   "herdr integration: claude outdated (v9) (not checked)\n",
			},
			{
				name:   "malformed line",
				status: "claude: current (/p/herdr-agent-state.sh\nnot a status line\nwrong (/p)\n",
				want:   "",
			},
			{
				name:   "other harness only",
				status: "codex: current (v11) (/p/herdr-agent-state.sh)\n",
				want:   "",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				h := &herdrDeps{out: tc.status}
				var out strings.Builder
				OfferHerdrIntegration(d, Options{Names: []string{"claude"}}, h.deps(), &out)
				if got := out.String(); got != tc.want {
					t.Errorf("output = %q, want %q", got, tc.want)
				}
			})
		}
	})

	t.Run("dry-run", func(t *testing.T) {
		d := Dirs{Home: t.TempDir()}
		if err := mkdirProfile(claudeTarget(d)); err != nil {
			t.Fatal(err)
		}
		h := &herdrDeps{out: herdrStatusSample}
		var out strings.Builder
		OfferHerdrIntegration(d, Options{DryRun: true}, h.deps(), &out)
		if got, want := out.String(), "herdr integration: not checked (dry-run)\n"; got != want {
			t.Errorf("output = %q, want %q", got, want)
		}
		if len(h.calls) != 0 {
			t.Errorf("calls = %v, want none on a dry run", h.calls)
		}
	})

	t.Run("dest", func(t *testing.T) {
		d := Dirs{Home: t.TempDir()}
		if err := mkdirProfile(claudeTarget(d), piTarget(d)); err != nil {
			t.Fatal(err)
		}
		h := &herdrDeps{out: herdrStatusSample}
		var out strings.Builder
		OfferHerdrIntegration(d, Options{Dest: t.TempDir()}, h.deps(), &out)
		if out.String() != "" || len(h.calls) != 0 {
			t.Errorf("output = %q calls %v, want nothing for --dest", out.String(), h.calls)
		}
	})

	t.Run("neither harness planned", func(t *testing.T) {
		d := Dirs{Home: t.TempDir()}
		h := &herdrDeps{out: herdrStatusSample}
		var out strings.Builder
		OfferHerdrIntegration(d, Options{Names: []string{"codex"}}, h.deps(), &out)
		if out.String() != "" || len(h.calls) != 0 {
			t.Errorf("output = %q calls %v, want nothing", out.String(), h.calls)
		}
	})

	t.Run("inherited CLAUDE_CONFIG_DIR on the default target", func(t *testing.T) {
		d := Dirs{Home: t.TempDir(), InheritedConfigDir: filepath.Join(t.TempDir(), "bench")}
		if err := mkdirProfile(claudeTarget(d)); err != nil {
			t.Fatal(err)
		}
		h := &herdrDeps{out: "claude: not installed (" + claudeTarget(d) + "/hooks/herdr-agent-state.sh)\n"}
		var out strings.Builder
		OfferHerdrIntegration(d, Options{Names: []string{"claude"}}, h.deps(), &out)
		prefix := "CLAUDE_CONFIG_DIR=" + ShellPath(claudeTarget(d)) + " "
		if got, want := out.String(), notInstalledLine(d, "claude", prefix)+"\n"; got != want {
			t.Errorf("output = %q, want %q", got, want)
		}
		if got, want := strings.Join(h.envs[0], " "), "CLAUDE_CONFIG_DIR="+claudeTarget(d); got != want {
			t.Errorf("status env = %q, want %q", got, want)
		}
	})

	t.Run("inherited PI_CODING_AGENT_DIR", func(t *testing.T) {
		d := Dirs{Home: t.TempDir(), InheritedAgentDir: filepath.Join(t.TempDir(), "other")}
		if err := mkdirProfile(piTarget(d)); err != nil {
			t.Fatal(err)
		}
		h := &herdrDeps{out: "pi: not installed (" + piTarget(d) + "/extensions/herdr-agent-state.ts)\n"}
		var out strings.Builder
		OfferHerdrIntegration(d, Options{Names: []string{"pi"}}, h.deps(), &out)
		prefix := "PI_CODING_AGENT_DIR=" + ShellPath(piTarget(d)) + " "
		if got, want := out.String(), notInstalledLine(d, "pi", prefix)+"\n"; got != want {
			t.Errorf("output = %q, want %q", got, want)
		}
		if got, want := strings.Join(h.envs[0], " "), "PI_CODING_AGENT_DIR="+piTarget(d); got != want {
			t.Errorf("status env = %q, want %q", got, want)
		}
	})

	t.Run("inherited PI_CODING_AGENT_DIR equal to the target", func(t *testing.T) {
		d := Dirs{Home: t.TempDir()}
		d.InheritedAgentDir = piTarget(d)
		if err := mkdirProfile(piTarget(d)); err != nil {
			t.Fatal(err)
		}
		h := &herdrDeps{out: "pi: not installed (" + piTarget(d) + "/extensions/herdr-agent-state.ts)\n"}
		var out strings.Builder
		OfferHerdrIntegration(d, Options{Names: []string{"pi"}}, h.deps(), &out)
		if got, want := out.String(), notInstalledLine(d, "pi", "")+"\n"; got != want {
			t.Errorf("output = %q, want no prefix for a matching environment", got)
		}
	})
}

// mkdirProfile creates the harness config folders install targets, so an
// unnamed install plans their steps.
func mkdirProfile(dirs ...string) error {
	for _, dir := range dirs {
		if err := makeDirs(dir); err != nil {
			return err
		}
	}
	return nil
}

// TestParseHerdrStatusLine: the state is what sits between the name and the
// path group, and a line that is not of the status shape is not a status line.
func TestParseHerdrStatusLine(t *testing.T) {
	for _, tc := range []struct {
		line  string
		name  string
		state string
		ok    bool
	}{
		{"claude: current (v11) (/p/h.sh)", "claude", "current (v11)", true},
		{"claude: current (/p/h.sh)", "claude", "current", true},
		{"pi: not installed (/p/h.ts)", "pi", "not installed", true},
		{"claude: outdated (v9) (/p/h.sh)\n", "claude", "outdated (v9)", true},
		{"claude: current (/p/h.sh", "", "", false},
		{"no separator (/p/h.sh)", "", "", false},
		{"wrong (/p)", "", "", false},
		{"claude: (/p/h.sh)", "", "", false},
		{"", "", "", false},
	} {
		name, state, ok := parseHerdrStatusLine(tc.line)
		if name != tc.name || state != tc.state || ok != tc.ok {
			t.Errorf("parseHerdrStatusLine(%q) = %q, %q, %v; want %q, %q, %v",
				tc.line, name, state, ok, tc.name, tc.state, tc.ok)
		}
	}
}
