package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/install"
)

// The install command registers itself, so its line in the command table stays
// out of commands.go.
func init() {
	commands["install"] = cmdInstall
}

// installPluginDeps returns the seams of the plugin step; tests replace it
// with fakes, so no test reaches a harness CLI.
var installPluginDeps = install.RealPluginDeps

// cmdInstall writes the three skills into the skill folder of each named
// harness, or of every harness whose config folder exists. It does not need a
// repository. A harness found by its folder whose files are refused is skipped
// alone: the others are written and the offers still run.
func cmdInstall(_ context.Context, args []string) error {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	dest := fs.String("dest", "", "write <DIR>/<skill name>/SKILL.md for each skill and nothing else")
	dryRun := fs.Bool("dry-run", false, "print what would be written; write nothing")
	printHooks := fs.Bool("print-hooks", false, "print the Claude Code hook JSON of anjir2 (SessionStart, PreToolUse and UserPromptSubmit) for this executable; write nothing")
	noPlugins := fs.Bool("no-plugins", false, "do not offer the humanizer and antislop plugins")
	names, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if *printHooks {
		// The snippet is text for the user to add to a harness profile by
		// hand: no file and no folder is written here. A harness name is
		// accepted and ignored; any other flag is a usage error, even one
		// set to its default value (--dry-run=false, --dest=), so the
		// check reads which flags were supplied, not their values.
		other := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name != "print-hooks" {
				other = true
			}
		})
		if other {
			return errors.New("usage: anjir2 install claude --print-hooks")
		}
		exe, err := os.Executable()
		if err != nil {
			return fmt.Errorf("find executable: %w", err)
		}
		fmt.Print(install.HookSnippet(exe))
		return nil
	}
	d, err := install.DirsFromEnv()
	if err != nil {
		return err
	}
	opts := install.Options{Names: names, Dest: *dest, DryRun: *dryRun, NoPlugins: *noPlugins}
	// Inside a repository with a project.toml, the skills of its own seats are
	// installed too; elsewhere install needs no repository. A copy of a worktree
	// is refused before anything is written.
	repo, err := repoRoot()
	if errors.Is(err, errNotWorktree) {
		return err
	}
	if err == nil {
		opts.RepoRoot = repo
	} else {
		repo = ""
	}
	// --dest names its own folder: it plans no Claude profile step, so the
	// target is not read at all.
	if *dest == "" {
		target, fromHome, err := app.New(app.Opts{}).InstallClaudeHome(repo)
		if err != nil {
			return err
		}
		if fromHome {
			d.ClaudeDir = target
		}
		if plansClaudeStep(names, target) {
			printClaudeProfile(os.Stdout, d, target, fromHome)
		}
	}
	steps, err := install.Install(d, opts)
	written, refused := 0, false
	for _, s := range steps {
		fmt.Println(formatStep(s))
		if s.Status != install.Skipped {
			written++
		}
		refused = refused || s.Refused
	}
	if err != nil {
		return err
	}
	// One reader for the plugin step and the hook step, so an answer typed
	// ahead survives the first one: bufio.NewReader hands an existing reader
	// back unchanged.
	deps := installPluginDeps()
	in := bufio.NewReader(deps.In)
	deps.In = in
	install.OfferPlugins(d, opts, steps, deps, os.Stdout)
	exe, exeErr := os.Executable()
	install.OfferSessionStartHook(d, opts, exe, exeErr, in, deps.Terminal, os.Stdout)
	install.OfferBypassNote(d, opts, os.Stdout)
	install.OfferPiReceiver(d, opts, in, deps.Terminal, os.Stdout)
	install.OfferHerdrIntegration(d, opts, deps, os.Stdout)
	if written == 0 && !refused && len(names) == 0 && *dest == "" {
		fmt.Fprintln(os.Stderr, "anjir2: no harness folder found; name one, for example: anjir2 install claude")
	}
	return nil
}

// plansClaudeStep reports whether install plans a Claude step: claude is
// named, or nothing is named and the target's config folder exists.
func plansClaudeStep(names []string, target string) bool {
	return install.PlansClaudeStep(names, target)
}

// printClaudeProfile prints the profile install targets first, and, when a
// bare claude in this shell would use another profile, one line naming both
// and the start command of a seat session.
func printClaudeProfile(w io.Writer, d install.Dirs, target string, fromHome bool) {
	source := "default"
	bare := filepath.Join(d.Home, ".claude")
	if fromHome {
		source = "claude.home"
	}
	fmt.Fprintf(w, "Claude profile: %s (%s)\n", target, source)
	inherited := d.InheritedConfigDir
	if inherited != "" {
		bare = inherited
	}
	if filepath.Clean(bare) == filepath.Clean(target) {
		return
	}
	if inherited != "" {
		fmt.Fprintf(w, "warning: this shell has CLAUDE_CONFIG_DIR=%s; install targets %s. Start each seat session with: %sclaude (or keep %s on purpose: anjir2 set claude.home %s)\n",
			install.ShellPath(inherited), install.ShellPath(target), install.EnvPrefix(target),
			install.ShellPath(inherited), install.ShellPath(inherited))
		return
	}
	fmt.Fprintf(w, "note: a bare claude in this shell uses %s; install targets %s (claude.home). Start each seat session with: %sclaude\n",
		install.ShellPath(bare), install.ShellPath(target), install.EnvPrefix(target))
}

// formatStep is one output line of anjir2 install.
func formatStep(s install.Step) string {
	switch s.Status {
	case install.Skipped:
		// A file skipped by the refusal report has a path; a harness skipped
		// for a missing folder has only its name.
		if s.Path != "" {
			return fmt.Sprintf("skipped %s: %s", s.Path, s.Note)
		}
		return fmt.Sprintf("skipped %s: %s", s.Harness, s.Note)
	case install.WouldWrite:
		return fmt.Sprintf("would write %s", s.Path)
	default:
		return fmt.Sprintf("wrote %s", s.Path)
	}
}
