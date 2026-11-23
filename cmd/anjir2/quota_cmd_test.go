package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// executeBoth runs one command line and returns the code, stdout and stderr.
func executeBoth(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	or, ow, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	er, ew, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = ow, ew
	code := execute(args)
	os.Stdout, os.Stderr = oldOut, oldErr
	ow.Close()
	ew.Close()
	out, _ := io.ReadAll(or)
	errb, _ := io.ReadAll(er)
	or.Close()
	er.Close()
	return code, string(out), string(errb)
}

func quotaHome(t *testing.T, toml string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Chdir(t.TempDir())
	if toml == "" {
		return
	}
	dir := filepath.Join(home, ".anjir2")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "quota.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestQuotaMachineNoReaders(t *testing.T) {
	quotaHome(t, "")
	code, out, errOut := executeBoth(t, "quota", "--machine")
	want := ""
	for _, l := range []string{"claude", "chatgpt", "kenari", "zai"} {
		want += quotaFailed(l) + "\n"
	}
	if code != 3 || out != want || errOut != "" {
		t.Errorf("code %d\nstdout %q\nwant   %q\nstderr %q", code, out, want, errOut)
	}
}

// quotaFailed is the failed machine line of one lane in a home with no login
// at all. openai has two built-in logins, so it gets one row each; the claude
// lane reads the default Claude Code profile, so its row names that account.
func quotaFailed(lane string) string {
	switch lane {
	case "claude":
		return "lane=claude account=claude:a window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=no-key"
	case "kenari":
		return "lane=kenari account=pi window=5h used_pct=- remaining_rp=- resets=- read_at=- source=- state=unknown reason=no-key"
	case "zai":
		return "lane=zai account=pi window=5h used=- limit=- resets=- read_at=- source=- state=unknown reason=no-key"
	case "chatgpt":
		return "lane=chatgpt account=codex window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=no-key\n" +
			"lane=chatgpt account=pi window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=no-key"
	}
	return "lane=" + lane + " account=- window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=no-reader"
}

func TestQuotaPlainAndUsage(t *testing.T) {
	quotaHome(t, "")
	code, out, _ := executeBoth(t, "quota")
	// The claude lane has a reader now but no login in this home, and the two
	// openai logins, kenari's and zai's are missing too, so pi's rows are the
	// three no-key ones.
	if code != 0 || strings.Count(out, "unreadable (no-reader)") != 0 ||
		strings.Count(out, "pi: unreadable (no-key)") != 3 ||
		strings.Count(out, "chatgpt codex: unreadable (no-key)") != 1 ||
		!strings.HasPrefix(out, "claude claude:a: unreadable (no-key)") {
		t.Errorf("plain: code %d out %q", code, out)
	}
	for _, args := range [][]string{{"quota", "extra"}, {"quota", "--bad"}} {
		code, _, errOut := executeBoth(t, args...)
		if code != 1 || !strings.Contains(errOut, "usage: anjir2 quota [--machine]") {
			t.Errorf("%v: code %d stderr %q", args, code, errOut)
		}
	}
	quotaHome(t, "foo = 1\n")
	code, _, errOut := executeBoth(t, "quota")
	if code != 0 || !strings.Contains(errOut, "warning: ") || !strings.Contains(errOut, `unknown key "foo"`) {
		t.Errorf("warning: code %d stderr %q", code, errOut)
	}
	code, _, errOut = executeBoth(t, "quota", "--machine")
	if code != 3 || !strings.Contains(errOut, "warning: ") {
		t.Errorf("machine warning: code %d stderr %q", code, errOut)
	}
}

// TestLaunchCommandsSetBuiltinQuota: run and continue hand the App the per-user
// built-in reader, so a launch reads its lanes with no project quota_cmd set.
// The seat open command has no seam; its line is read in review.
func TestLaunchCommandsSetBuiltinQuota(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	t.Chdir(repo)

	f := withRunApp(t)
	if err := cmdRun(context.Background(), []string{"work"}); err != nil {
		t.Fatalf("cmdRun: %v", err)
	}
	if f.opts.BuiltinQuota == nil {
		t.Error("run: BuiltinQuota is nil")
	}

	c := &fakeContinue{}
	withContinueApp(t, func(opts app.Opts) appContinuer { c.opts = opts; return c })
	if err := cmdContinue(context.Background(), []string{"T-1"}); err != nil {
		t.Fatalf("cmdContinue: %v", err)
	}
	if c.opts.BuiltinQuota == nil {
		t.Error("continue: BuiltinQuota is nil")
	}
}
