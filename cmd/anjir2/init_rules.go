package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/testrules"
	"github.com/mfh7/anjir/v2/internal/config"
)

// usageInit is init's usage line, the refusal of an unknown argument.
const usageInit = "usage: anjir2 init [--test-rules]"

// initDetect returns the test command init offers for repo: the first of the
// user's rules (~/.anjir2/testcmd.toml) whose marker exists, else the built-in
// detection, and ruled, the rule's command alone ("" when no rule matched). A
// rule file that does not load fails init before anything is written.
func initDetect(repo string) (detected, ruled string, err error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", err
	}
	rules, err := testrules.Load(testrules.Path(home))
	if err != nil {
		return "", "", err
	}
	if ruled = testrules.Match(rules, repo); ruled != "" {
		return ruled, ruled, nil
	}
	return config.DetectTestCmd(repo), "", nil
}

// initTestRules writes the example rule file when the user has none and prints
// it; an existing file is kept and the example printed for pasting.
func initTestRules(out io.Writer) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	path := testrules.Path(home)
	wrote, err := testrules.WriteExample(path)
	if err != nil {
		return err
	}
	if wrote {
		fmt.Fprintf(out, "wrote %s; edit it to add your rules:\n\n%s", path, testrules.Example)
		return nil
	}
	fmt.Fprintf(out, "%s exists; kept as it is. A ready example to paste:\n\n%s", path, testrules.Example)
	return nil
}

// initHasConfig reports whether repo already has .anjir2/project.toml.
func initHasConfig(repo string) bool {
	_, err := os.Stat(filepath.Join(repo, config.StateDir, "project.toml"))
	return err == nil
}
