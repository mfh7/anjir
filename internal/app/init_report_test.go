package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

func reportRepo(t *testing.T) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_SYSTEM", "/dev/null")
	repo := t.TempDir()
	cmd := exec.Command("git", "init", "-b", "main")
	cmd.Dir = repo
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	return repo
}

func unsetKeys(r InitReport) []string {
	var keys []string
	for _, u := range r.Unset {
		keys = append(keys, u.Key)
	}
	return keys
}

var allSeatKeys = []string{"seat.code-writer.harness", "seat.code-writer.model", "seat.code-reviewer.harness", "seat.code-reviewer.model"}

func TestReportInitNoLedgerAllUnsetAndCreatesNone(t *testing.T) {
	repo := reportRepo(t)
	r := ReportInit(repo)
	if !reflect.DeepEqual(unsetKeys(r), allSeatKeys) {
		t.Fatalf("unset = %v, want all four", unsetKeys(r))
	}
	if _, err := os.Stat(filepath.Join(repo, ledgerPath)); !os.IsNotExist(err) {
		t.Fatalf("the report created a ledger (stat err = %v)", err)
	}
}

func setSettings(t *testing.T, repo string, kv map[string]string) {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ledgerPath))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for k, v := range kv {
		if err := l.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReportInitSetKeyIsNotUnset(t *testing.T) {
	repo := reportRepo(t)
	setSettings(t, repo, map[string]string{"seat.code-writer.harness": "claude", "seat.code-reviewer.model": "m"})
	want := []string{"seat.code-writer.model", "seat.code-reviewer.harness"}
	if got := unsetKeys(ReportInit(repo)); !reflect.DeepEqual(got, want) {
		t.Fatalf("unset = %v, want %v", got, want)
	}
}

func TestReportInitOldKeysCount(t *testing.T) {
	repo := reportRepo(t)
	setSettings(t, repo, map[string]string{"worker.harness": "pi", "worker.model": "m", "reviewer.harness": "codex", "reviewer.model": "r"})
	if got := unsetKeys(ReportInit(repo)); len(got) != 0 {
		t.Fatalf("unset = %v, want none: the old keys count as set", got)
	}
}

func TestReportInitEmptyValueIsUnset(t *testing.T) {
	repo := reportRepo(t)
	setSettings(t, repo, map[string]string{"seat.code-writer.harness": ""})
	if got := unsetKeys(ReportInit(repo)); !reflect.DeepEqual(got, allSeatKeys) {
		t.Fatalf("unset = %v", got)
	}
}

func TestReportInitIgnoredConfig(t *testing.T) {
	repo := reportRepo(t)
	if ReportInit(repo).ConfigIgnored {
		t.Fatal("not ignored, but reported ignored")
	}
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte(".anjir2/project.toml\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !ReportInit(repo).ConfigIgnored {
		t.Fatal("ignored file not reported")
	}
}

func TestReportInitNotAGitRepoNoWarning(t *testing.T) {
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(t.TempDir()))
	dir := t.TempDir()
	if ReportInit(dir).ConfigIgnored {
		t.Fatal("a directory that is not a repository reported ignored")
	}
}
