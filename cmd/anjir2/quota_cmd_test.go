package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/quota"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// captureBoth runs fn with os.Stdout and os.Stderr redirected and returns what
// it wrote to each.
func captureBoth(t *testing.T, fn func()) (stdout, stderr string) {
	t.Helper()
	stdout = captureStdout(t, func() {
		stderr = captureStderr(t, fn)
	})
	return stdout, stderr
}

// executeBoth runs one command line and returns the code, stdout and stderr.
func executeBoth(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var code int
	out, errOut := captureBoth(t, func() { code = execute(args) })
	return code, out, errOut
}

func quotaHome(t *testing.T, toml string) {
	t.Helper()
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv("CAPACITY_SECTIONS", "")
	os.Unsetenv("CAPACITY_SECTIONS")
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

// TestCaptureBothReadsWhileTheCommandWrites: a command that writes more to
// both streams than a pipe holds finishes, and both texts come back whole.
func TestCaptureBothReadsWhileTheCommandWrites(t *testing.T) {
	bigOut := strings.Repeat("o", 1<<20)
	bigErr := strings.Repeat("e", 1<<20)
	out, errOut := captureBoth(t, func() {
		if _, err := os.Stdout.WriteString(bigOut); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stderr.WriteString(bigErr); err != nil {
			t.Fatal(err)
		}
	})
	if out != bigOut {
		t.Errorf("stdout length = %d, want %d", len(out), len(bigOut))
	}
	if errOut != bigErr {
		t.Errorf("stderr length = %d, want %d", len(errOut), len(bigErr))
	}
}

func TestQuotaMachineNoReaders(t *testing.T) {
	quotaHome(t, "")
	code, out, errOut := executeBoth(t, "quota", "--machine")
	want := ""
	for _, l := range []string{"claude", "openai", "kenari", "zai"} {
		want += quotaFailed(l) + "\n"
	}
	if code != 3 || out != want || errOut != "" {
		t.Errorf("code %d\nstdout %q\nwant   %q\nstderr %q", code, out, want, errOut)
	}
}

// quotaFailed is the failed machine line of one lane in a home with no login
// at all. openai has two built-in logins, so it gets one row each; the claude
// lane reads the default Claude Code profile, so its row names that account.
// kenari and zai read an API key, which has no account (D-1998).
func quotaFailed(lane string) string {
	switch lane {
	case "claude":
		return "lane=claude account=claude:a window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=no-key"
	case "kenari":
		return "lane=kenari account=- window=5h used_pct=- remaining_rp=- resets=- read_at=- source=- state=unknown reason=no-key"
	case "zai":
		return "lane=zai account=- window=5h used=- limit=- resets=- read_at=- source=- state=unknown reason=no-key"
	case "openai":
		return "lane=openai account=codex window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=no-key\n" +
			"lane=openai account=pi window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=no-key"
	}
	return "lane=" + lane + " account=- window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=no-reader"
}

// sentinelHome is quotaHome with a command provider acme whose command adds
// one x to a count file on every run, so a test can tell whether anything
// was read.
func sentinelHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	count := filepath.Join(dir, "count")
	script := filepath.Join(dir, "acme.sh")
	body := "#!/bin/sh\nprintf x >> '" + count + "'\necho 'window=5h used_pct=25'\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	quotaHome(t, "[provider.acme]\nlane = \"acme\"\ncmd = "+testenv.Quote(script)+"\n")
	return count
}

// reads is the number of times the sentinel command ran.
func reads(t *testing.T, count string) int {
	t.Helper()
	data, err := os.ReadFile(count)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(data), "x")
}

// TestQuotaSections: CAPACITY_SECTIONS picks the lanes and their order, with
// v1's names (codex is the openai lane), in both output forms; a repeated name
// prints its lane again; lanes it does not name are not read.
func TestQuotaSections(t *testing.T) {
	count := sentinelHome(t)
	t.Setenv("CAPACITY_SECTIONS", " zai, claude ,zai")
	code, out, errOut := executeBoth(t, "quota", "--machine")
	want := quotaFailed("zai") + "\n" + quotaFailed("claude") + "\n" + quotaFailed("zai") + "\n"
	if code != 3 || out != want || errOut != "" {
		t.Errorf("zai,claude,zai: code %d\nstdout %q\nwant   %q\nstderr %q", code, out, want, errOut)
	}
	if n := reads(t, count); n != 0 {
		t.Errorf("acme read %d times, want 0: its lane is not selected", n)
	}
	t.Setenv("CAPACITY_SECTIONS", "codex")
	code, out, errOut = executeBoth(t, "quota", "--machine")
	if want := quotaFailed("openai") + "\n"; code != 3 || out != want || errOut != "" {
		t.Errorf("codex: code %d\nstdout %q\nwant   %q\nstderr %q", code, out, want, errOut)
	}
	t.Setenv("CAPACITY_SECTIONS", "kenari")
	code, out, _ = executeBoth(t, "quota")
	if want := "kenari: unreadable (no-key)\n"; code != 0 || out != want {
		t.Errorf("plain kenari: code %d stdout %q, want %q", code, out, want)
	}
}

// TestQuotaSectionsRefused: a value that selects no lane, or names a section v1
// does not know, exits 2 with v1's line on stderr and reads nothing. The same
// home read without CAPACITY_SECTIONS runs the sentinel once, so the counter
// would see a read.
func TestQuotaSectionsRefused(t *testing.T) {
	count := sentinelHome(t)
	for _, tc := range []struct {
		value string
		args  []string
		want  string
	}{
		{" , ", []string{"quota", "--machine"}, "capacity: CAPACITY_SECTIONS selects no section\n"},
		{"", []string{"quota", "--machine"}, "capacity: CAPACITY_SECTIONS selects no section\n"},
		{"\x1c", []string{"quota", "--machine"}, "capacity: CAPACITY_SECTIONS selects no section\n"},
		{"claude,foo", []string{"quota", "--machine"}, "capacity: unknown section: foo\n"},
		{"openai", []string{"quota"}, "capacity: unknown section: openai\n"},
	} {
		t.Setenv("CAPACITY_SECTIONS", tc.value)
		code, out, errOut := executeBoth(t, tc.args...)
		if code != 2 || out != "" || errOut != tc.want {
			t.Errorf("%q %v: code %d stdout %q stderr %q, want 2, \"\", %q", tc.value, tc.args, code, out, errOut, tc.want)
		}
	}
	if n := reads(t, count); n != 0 {
		t.Errorf("refused values read acme %d times, want 0", n)
	}
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot run the sentinel script")
	}
	os.Unsetenv("CAPACITY_SECTIONS")
	executeBoth(t, "quota", "--machine")
	if n := reads(t, count); n != 1 {
		t.Errorf("unset: acme read %d times, want 1", n)
	}
}

func TestQuotaPlainAndUsage(t *testing.T) {
	quotaHome(t, "")
	code, out, _ := executeBoth(t, "quota")
	// The claude lane has a reader now but no login in this home, and the two
	// openai logins, kenari's and zai's are missing too. kenari's and zai's
	// keys have no account (D-1998), so their rows name the lane alone.
	if code != 0 || strings.Count(out, "unreadable (no-reader)") != 0 ||
		strings.Count(out, "openai pi: unreadable (no-key)") != 1 ||
		strings.Count(out, "\nkenari: unreadable (no-key)\n") != 1 ||
		strings.Count(out, "\nzai: unreadable (no-key)\n") != 1 ||
		strings.Contains(out, "kenari pi") || strings.Contains(out, "zai pi") ||
		strings.Count(out, "openai codex: unreadable (no-key)") != 1 ||
		!strings.HasPrefix(out, "claude claude:a: unreadable (no-key)") {
		t.Errorf("plain: code %d out %q", code, out)
	}
	for _, args := range [][]string{{"quota", "extra"}, {"quota", "--bad"}} {
		code, _, errOut := executeBoth(t, args...)
		if code != 1 || !strings.Contains(errOut, "usage: anjir2 quota [--machine | --seats]") {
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

// TestQuotaNotSubscribedLines: a provider whose command prints the
// error=not-subscribed line shows the ended-subscription line in the plain
// output, keeps v1's machine form, and counts for exit 3.
func TestQuotaNotSubscribedLines(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot start a shell script by name")
	}
	home := t.TempDir()
	script := writeCmdScript(t, home, "echo error=not-subscribed\n")
	quotaHome(t, "[provider.acme]\nlane = \"acme\"\ncmd = "+testenv.Quote(script)+"\n")

	code, out, errOut := executeBoth(t, "quota", "--machine")
	want := "lane=acme account=cmd window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=not-subscribed\n"
	if code != 3 || !strings.HasSuffix(out, want) || errOut != "" {
		t.Errorf("machine: code %d\nstdout %q\nstderr %q\nwant suffix %q", code, out, errOut, want)
	}
	if strings.Contains(out, "subscription not active") {
		t.Errorf("machine line names the plain text: %q", out)
	}

	code, out, errOut = executeBoth(t, "quota")
	wantPlain := "acme cmd: subscription not active\n"
	if code != 0 || !strings.Contains(out, wantPlain) || errOut != "" {
		t.Errorf("plain: code %d\nstdout %q\nstderr %q\nwant suffix %q", code, out, errOut, wantPlain)
	}
}

// writeCmdScript writes an executable /bin/sh script under dir that prints body.
func writeCmdScript(t *testing.T, dir, body string) string {
	t.Helper()
	path := filepath.Join(dir, "quota-cmd")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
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

// TestQuotaWarnsNoTable: inside a repository, quota --machine warns once per
// distinct provider of the roster and seat lanes that has no quota table, in
// first-met order, and says nothing about an unknown project key; outside one
// it warns about no provider, and stdout and the exit code are the same.
func TestQuotaWarnsNoTable(t *testing.T) {
	quotaHome(t, "[provider.qwen]\nlane = \"qwen\"\ncmd = \"false\"\n")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	outsideCode, outsideOut, outsideErr := executeBoth(t, "quota", "--machine")
	if outsideErr != "" {
		t.Fatalf("outside: stderr %q, want none", outsideErr)
	}

	repo := initRepo(t)
	project := `test_cmd = "true"

[[roster]]
harness = "pi"
model = "qwencloud/a"

[[roster]]
harness = "pi"
model = "qwencloud/b"

[[roster]]
harness = "pi"
model = "kenari/c"

[seats.code-writer]
models = ["qwencloud/a", "seatonly/m", "opus"]
no_such_key = 1
`
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(project), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)
	code, out, errOut := executeBoth(t, "quota", "--machine")
	path := quota.SettingsPath(home)
	wantErr := "warning: no quota table for provider qwencloud: looked for [provider.qwencloud] in " + path + " and the built-in tables\n" +
		"warning: no quota table for provider seatonly: looked for [provider.seatonly] in " + path + " and the built-in tables\n"
	if errOut != wantErr {
		t.Errorf("inside: stderr %q, want %q", errOut, wantErr)
	}
	if code != outsideCode || out != outsideOut {
		t.Errorf("inside: code %d stdout %q, want outside's code %d stdout %q", code, out, outsideCode, outsideOut)
	}
}
