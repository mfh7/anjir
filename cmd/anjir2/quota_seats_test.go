package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// seatsRepo is a repository whose project quotas pi/m1 and pi/m2 from a
// script echoing out, with pi installed on a fake PATH.
func seatsRepo(t *testing.T, out string) string {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	repo := initRepo(t)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "pi"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	script := writeCmdScript(t, t.TempDir(), "echo "+out+"\n")
	project := `test_cmd = "true"
quota_cmd = ` + testenv.Quote(script) + `

[[roster]]
harness = "pi"
model = "m1"

[[roster]]
harness = "pi"
model = "m2"
`
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(project), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)
	return repo
}

func TestQuotaSeatsCommand(t *testing.T) {
	t.Run("flag mix refused in one line", func(t *testing.T) {
		t.Chdir(t.TempDir())
		code, out, errOut := executeBoth(t, "quota", "--seats", "--machine")
		if code != 1 || out != "" || strings.Count(errOut, "\n") != 1 || !strings.Contains(errOut, "--seats") {
			t.Errorf("flag mix = code %d stdout %q stderr %q, want 1, empty stdout, one line", code, out, errOut)
		}
	})
	t.Run("outside repository refused in one line", func(t *testing.T) {
		t.Chdir(t.TempDir())
		code, out, errOut := executeBoth(t, "quota", "--seats")
		if code != 1 || out != "" || strings.Count(errOut, "\n") != 1 {
			t.Errorf("outside repo = code %d stdout %q stderr %q, want 1, empty stdout, one line", code, out, errOut)
		}
	})
	t.Run("missing project config refused in one line", func(t *testing.T) {
		repo := initRepo(t)
		t.Chdir(repo)
		code, out, errOut := executeBoth(t, "quota", "--seats")
		if code != 1 || out != "" || strings.Count(errOut, "\n") != 1 {
			t.Errorf("no config = code %d stdout %q stderr %q, want 1, empty stdout, one line", code, out, errOut)
		}
	})
	t.Run("printed form", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("needs /bin/sh quota script")
		}
		seatsRepo(t, "50")
		code, out, errOut := executeBoth(t, "quota", "--seats")
		want := `code-reviewer
  pi/m1: the writer's model
  pi/m2: 50 percent left
  takes: pi/m2
code-writer
  pi/m1: 50 percent left
  pi/m2: 50 percent left
  takes: pi/m1
`
		if code != 0 || errOut != "" || out != want {
			t.Errorf("printed form = code %d stdout %q stderr %q, want code 0 and %q", code, out, errOut, want)
		}
	})
	t.Run("refused seat still exits zero", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("needs /bin/sh quota script")
		}
		seatsRepo(t, "0")
		code, out, errOut := executeBoth(t, "quota", "--seats")
		if code != 0 || errOut != "" || !strings.Contains(out, "  refused: ") || strings.Contains(out, "  takes: ") {
			t.Errorf("refused seats = code %d stdout %q stderr %q, want 0, no stderr, refused lines", code, out, errOut)
		}
	})
}
