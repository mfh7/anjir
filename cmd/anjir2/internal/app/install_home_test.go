package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// ledgerWithClaudeHome creates repo/.anjir2/ledger.db holding claude.home.
func ledgerWithClaudeHome(t *testing.T, repo, home string) {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ledgerPath))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting(claudeHomeKey, home); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
}

// TestWatchdogClaudeHomeIgnoresInheritedEnv: an inherited CLAUDE_CONFIG_DIR
// does not choose the watchdog's Claude home; the default is <home>/.claude.
func TestWatchdogClaudeHomeIgnoresInheritedEnv(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(t.TempDir(), "bench"))
	if got, want := defaultClaudeHome(), filepath.Join(home, ".claude"); got != want {
		t.Fatalf("defaultClaudeHome = %q, want %q", got, want)
	}
}

// TestInstallClaudeHomeFromLedger: a repository whose ledger holds claude.home
// gives that folder as the target, whatever CLAUDE_CONFIG_DIR says.
func TestInstallClaudeHomeFromLedger(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(t.TempDir(), "bench"))
	repo := t.TempDir()
	dev := filepath.Join(t.TempDir(), "dev")
	ledgerWithClaudeHome(t, repo, dev)
	got, fromHome, err := New(Opts{}).InstallClaudeHome(repo)
	if err != nil {
		t.Fatalf("InstallClaudeHome: %v", err)
	}
	if got != dev || !fromHome {
		t.Errorf("InstallClaudeHome = %q, %v, want %q from claude.home", got, fromHome, dev)
	}
}

// TestInstallClaudeHomeDefault: no repository, an empty claude.home and a
// missing ledger all give <home>/.claude, and no ledger is created.
func TestInstallClaudeHomeDefault(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	bench := filepath.Join(t.TempDir(), "bench")
	t.Setenv("CLAUDE_CONFIG_DIR", bench)
	want := filepath.Join(home, ".claude")

	got, fromHome, err := New(Opts{}).InstallClaudeHome("")
	if err != nil || got != want || fromHome {
		t.Fatalf("outside a repository: %q, %v, %v; want %q, false", got, fromHome, err, want)
	}

	empty := t.TempDir()
	ledgerWithClaudeHome(t, empty, "")
	if got, fromHome, err := New(Opts{}).InstallClaudeHome(empty); err != nil || got != want || fromHome {
		t.Fatalf("empty claude.home: %q, %v, %v; want %q, false", got, fromHome, err, want)
	}

	missing := filepath.Join(t.TempDir(), "repo")
	if got, fromHome, err := New(Opts{}).InstallClaudeHome(missing); err != nil || got != want || fromHome {
		t.Fatalf("no ledger: %q, %v, %v; want %q, false", got, fromHome, err, want)
	}
	if _, err := os.Stat(filepath.Join(missing, ledgerPath)); !os.IsNotExist(err) {
		t.Errorf("InstallClaudeHome created a ledger: %v", err)
	}
}

// TestInstallClaudeHomeUnreadableLedger: a broken ledger is an error, so
// install stops before it writes anything.
func TestInstallClaudeHomeUnreadableLedger(t *testing.T) {
	testenv.Home(t, t.TempDir())
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ledgerPath), []byte("not a ledger"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := New(Opts{}).InstallClaudeHome(repo); err == nil {
		t.Error("a broken ledger gave no error")
	}
}
