package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/scratch"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// appendProjectEnv appends body to the fixture's project.toml and commits it.
func appendProjectEnv(t *testing.T, repo, body string) {
	t.Helper()
	path := filepath.Join(repo, config.StateDir, "project.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, []byte("\n"+body)...)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	gateGit(t, repo, "add", "-A")
	gateGit(t, repo, "commit", "-m", "project env")
}

// gateEnvFixture builds a gate fixture whose command checks the table's value
// and writes TMPDIR to out, with [env] committed after the fixture commit.
func gateEnvFixture(t *testing.T, out string) gateFixture {
	t.Helper()
	tmpdir := `"$TMPDIR"`
	if runtime.GOOS == "windows" {
		// Git's sh shows TMPDIR in its own slash form; cygpath -w gives back
		// the Windows path the test compares with.
		tmpdir = `"$(cygpath -w "$TMPDIR")"`
	}
	cmd := "[ \"$PROJENV_MARKER\" = from-table ] || exit 7; printf '%s' " + tmpdir + " > " + shQuote(out)
	f := newGateFixture(t, cmd)
	appendProjectEnv(t, f.repo, "[env]\nPROJENV_MARKER = \"from-table\"\n")
	f.head = gateGit(t, f.repo, "rev-parse", "HEAD")
	return f
}

func TestProjectEnvReachesGateBriefCheckAndGoal(t *testing.T) {
	t.Run("gate with scratch", func(t *testing.T) {
		t.Setenv("PROJENV_MARKER", "inherited")
		testenv.TempDir(t)
		out := filepath.Join(t.TempDir(), "tmpdir.txt")
		f := gateEnvFixture(t, out)
		installSayFake(t, &fakeSayPanes{})
		setManagerPane(t, f.repo)
		a := New(Opts{Stderr: &bytes.Buffer{}})
		if err := a.GateRun(f.repo, f.head); err != nil {
			t.Fatalf("GateRun: %v", err)
		}
		gates, err := a.Gates(f.repo)
		if err != nil || len(gates) != 1 || gates[0].Status != ledger.GatePass {
			t.Fatalf("gates = %+v, %v; want one pass", gates, err)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		want := scratch.Dir(f.repo, "gate-"+gateShortSHA(f.head))
		if string(data) != want {
			t.Errorf("gate TMPDIR = %q, want %q", data, want)
		}
	})

	t.Run("gate with no scratch", func(t *testing.T) {
		inherited := filepath.Dir(t.TempDir())
		t.Setenv("TMPDIR", inherited)
		out := filepath.Join(t.TempDir(), "tmpdir.txt")
		f := gateEnvFixture(t, out)
		t.Setenv("PROJENV_MARKER", "inherited")
		root := scratch.Root(f.repo)
		if err := os.WriteFile(root, []byte("plain file"), 0o644); err != nil {
			t.Fatal(err)
		}
		installSayFake(t, &fakeSayPanes{})
		setManagerPane(t, f.repo)
		a := New(Opts{Stderr: &bytes.Buffer{}})
		if err := a.GateRun(f.repo, f.head); err != nil {
			t.Fatalf("GateRun: %v", err)
		}
		gates, err := a.Gates(f.repo)
		if err != nil || len(gates) != 1 || gates[0].Status != ledger.GatePass {
			t.Fatalf("gates = %+v, %v; want one pass", gates, err)
		}
		if log := gateLog(t, f.repo, f.head); !strings.Contains(log, "no scratch dir") {
			t.Errorf("gate log = %q, want the no scratch dir warning", log)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != inherited {
			t.Errorf("gate TMPDIR = %q, want inherited %q", data, inherited)
		}
	})

	t.Run("brief check", func(t *testing.T) {
		inherited := filepath.Dir(t.TempDir())
		t.Setenv("PROJENV_MARKER", "inherited")
		t.Setenv("TMPDIR", inherited)
		tmpdir := `"$TMPDIR"`
		if runtime.GOOS == "windows" {
			// Compare in one form: cygpath -w turns the shell's slash TMPDIR
			// into the Windows path the test set in the environment.
			tmpdir = `"$(cygpath -w "$TMPDIR")"`
		}
		testCmd := "grep -qx added added.txt && [ \"$PROJENV_MARKER\" = from-table ] && [ " + tmpdir + " != " + shQuote(inherited) + " ]"
		repo, p := runFixture(t, testCmd)
		p.Env = map[string]string{"PROJENV_MARKER": "from-table"}
		lines := briefApply(repo, []byte(runBrief), p)
		if len(lines) != 1 || lines[0].Tag != briefcheck.TagOK {
			t.Fatalf("briefApply lines = %+v, want one ok line", lines)
		}
	})

	t.Run("goal evidence", func(t *testing.T) {
		testenv.Home(t, t.TempDir())
		t.Setenv("PROJENV_MARKER", "inherited")
		repo := t.TempDir()
		if err := os.MkdirAll(filepath.Join(repo, config.StateDir), 0o755); err != nil {
			t.Fatal(err)
		}
		body := "test_cmd = \"true\"\n[env]\nPROJENV_MARKER = \"from-table\"\n"
		if err := os.WriteFile(filepath.Join(repo, config.StateDir, "project.toml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		stdout, failure, err := runGoalEvidence(context.Background(), repo, `printf '%s\n' "$PROJENV_MARKER"`, 30*time.Second)
		if err != nil || failure != "" {
			t.Fatalf("runGoalEvidence = %q, %q, %v; want success", stdout, failure, err)
		}
		if stdout != "from-table\n" {
			t.Errorf("goal evidence stdout = %q, want from-table", stdout)
		}
	})
}

// TestProjectEnvWithoutTableKeepsPWD checks that a command whose directory is
// a symlink keeps the base environment's PWD when [env] is absent or empty,
// instead of inheriting os/exec's PWD derived from Cmd.Dir.
func TestProjectEnvWithoutTableKeepsPWD(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("os/exec adds no PWD from Cmd.Dir on Windows (Cmd.environ), so there is no such value to keep out")
	}
	symlinkDir := func(t *testing.T) (physical, link string) {
		t.Helper()
		physical = t.TempDir()
		var err error
		physical, err = filepath.EvalSymlinks(physical)
		if err != nil {
			t.Fatal(err)
		}
		link = filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(physical, link); err != nil {
			t.Fatal(err)
		}
		return physical, link
	}
	tables := map[string]map[string]string{
		"no table":    nil,
		"empty table": {},
	}

	t.Run("goal evidence", func(t *testing.T) {
		for name, env := range tables {
			t.Run(name, func(t *testing.T) {
				testenv.Home(t, t.TempDir())
				physical, link := symlinkDir(t)
				if err := os.MkdirAll(filepath.Join(physical, config.StateDir), 0o755); err != nil {
					t.Fatal(err)
				}
				body := "test_cmd = \"true\"\n"
				if env != nil {
					body += "[env]\n"
				}
				if err := os.WriteFile(filepath.Join(physical, config.StateDir, "project.toml"), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
				t.Setenv("PWD", physical)
				stdout, failure, err := runGoalEvidence(context.Background(), link, `[ "$PWD" = "$(pwd -P)" ] && printf ok`, 30*time.Second)
				if err != nil || failure != "" || stdout != "ok" {
					t.Errorf("runGoalEvidence = %q, %q, %v; want ok", stdout, failure, err)
				}
			})
		}
	})

	t.Run("gate", func(t *testing.T) {
		for name, env := range tables {
			t.Run(name, func(t *testing.T) {
				physical, link := symlinkDir(t)
				log, err := os.Create(filepath.Join(t.TempDir(), "gate.log"))
				if err != nil {
					t.Fatal(err)
				}
				defer log.Close()
				p := config.Project{
					Env:  env,
					Gate: config.Gate{Command: `[ "$PWD" = "$(pwd -P)" ]`, TimeoutMinutes: 1},
				}
				a := New(Opts{Stderr: &bytes.Buffer{}})
				status, reason := a.runGateCommand(p, log, link, physical)
				if status != ledger.GatePass {
					t.Errorf("runGateCommand status = %q, reason = %q; want pass", status, reason)
				}
			})
		}
	})

	t.Run("brief check", func(t *testing.T) {
		for name, env := range tables {
			t.Run(name, func(t *testing.T) {
				_, linkWT := symlinkDir(t)
				repo, p := runFixture(t, `[ "$PWD" = "$(pwd -P)" ]`)
				p.Env = env
				p.WorktreesDir = linkWT
				lines := briefApply(repo, []byte(runBrief), p)
				if len(lines) != 1 || lines[0].Tag != briefcheck.TagOK {
					t.Fatalf("briefApply lines = %+v, want one ok line", lines)
				}
			})
		}
	})
}
