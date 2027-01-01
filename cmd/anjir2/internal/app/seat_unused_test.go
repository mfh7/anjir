package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

var suNow = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)

func suFetcher(lane string) quota.Fetcher {
	return func(_ context.Context, c quota.Credential) ([]quota.Line, error) {
		return []quota.Line{{
			Lane: lane, Account: c.Account, Window: "5h",
			UsedPct: 10, HasUsedPct: true,
			Resets: suNow.Add(time.Hour), ReadAt: suNow, Source: "api",
		}}, nil
	}
}

func suBuiltin(home string, s quota.Settings) *quota.Builtin {
	b := quota.NewBuiltin(home, s)
	b.Now = func() time.Time { return suNow }
	b.Getenv = func(k string) string { return "tok-" + k }
	b.Fetchers = map[string]quota.Fetcher{
		"anthropic": suFetcher("claude"),
		"openai":    suFetcher("openai"),
		"kenari":    suFetcher("kenari"),
		"zai":       suFetcher("zai"),
	}
	return b
}

func suRepo(t *testing.T, home, project string) string {
	t.Helper()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "test_cmd = \"true\"\n" + project
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

func suApp(t *testing.T, r quota.Reader) *App {
	t.Helper()
	return New(Opts{
		Stderr: io.Discard, BuiltinQuota: r,
		LookPath:         func(cmd string) (string, error) { return "/bin/" + cmd, nil },
		HarnessOverrides: filepath.Join(t.TempDir(), "none.toml"),
	})
}

func suUnused(t *testing.T, a *App, repo string) []string {
	t.Helper()
	var buf bytes.Buffer
	if err := a.SeatViews(context.Background(), repo, &buf); err != nil {
		t.Fatalf("SeatViews: %v", err)
	}
	var lines []string
	for _, line := range strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n") {
		if strings.HasPrefix(line, "unused:") {
			lines = append(lines, line)
		}
	}
	return lines
}

func suControl() string {
	return `unused: zai other: add { harness = "other", model = "zai/<model>" } to .anjir2/project.toml`
}

func suBase() quota.Settings {
	return quota.Settings{Credentials: map[string]map[string]quota.CredentialSource{
		"zai": {"other": {Env: "SU_OTHER"}},
	}}
}

func TestSeatViewUnused(t *testing.T) {
	t.Run("sources reach the account", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			project  string
			settings map[string]string
		}{
			{
				name: "roster",
				project: `
[[roster]]
harness = "pi"
model = "zai/glm-5.3"
`,
			},
			{
				name: "seat lanes",
				project: `
[seats.lane-seat]
position = "Lane Seat"
duties = "writes"
does = "write"
lanes = [{ harness = "pi", model = "zai/glm-5.3" }]
`,
			},
			{
				name: "failover",
				project: `
[seats.fail-seat]
position = "Fail Seat"
duties = "writes"
does = "write"
failover = [{ harness = "pi", model = "zai/glm-5.3" }]
`,
			},
			{
				name: "actor",
				project: `
[[actors]]
name = "ann"
model = "zai/glm-5.3"
workstations = ["pi"]
`,
			},
			{
				name:     "stored tier setting",
				settings: map[string]string{"seat.code-writer.harness": "pi", "seat.code-writer.model.one-shot": "zai/glm-5.3"},
			},
			{
				name:     "legacy key",
				settings: map[string]string{"worker.harness": "pi", "worker.model": "zai/glm-5.3"},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				home := t.TempDir()
				s := suBase()
				s.Credentials["zai"]["pi"] = quota.CredentialSource{Env: "SU_PI"}
				repo := suRepo(t, home, tc.project)
				if tc.settings != nil {
					svLedger(t, repo, tc.settings)
				}
				got := suUnused(t, suApp(t, suBuiltin(home, s)), repo)
				if want := []string{suControl()}; !slices.Equal(got, want) {
					t.Fatalf("unused lines = %q, want %q", got, want)
				}
			})
		}
	})

	t.Run("seat claude home", func(t *testing.T) {
		home := t.TempDir()
		def := filepath.Join(home, ".claude")
		seatHome := filepath.Join(home, "seat-home")
		s := suBase()
		s.Credentials["anthropic"] = map[string]quota.CredentialSource{
			"claude": {ConfigDirs: []string{def, seatHome}},
		}
		repo := suRepo(t, home, `
[[roster]]
harness = "claude"
model = "sonnet"
`)
		svLedger(t, repo, map[string]string{"seat.code-writer.claude-home": seatHome})
		got := suUnused(t, suApp(t, suBuiltin(home, s)), repo)
		if want := []string{suControl()}; !slices.Equal(got, want) {
			t.Fatalf("unused lines = %q, want %q", got, want)
		}
	})

	t.Run("manager and architect homes", func(t *testing.T) {
		const renamedRoles = `
[roles]
manager = "boss"
architect = "vault"

[seats.boss]
position = "Boss"
duties = "watches"
does = "write"

[seats.vault]
position = "Vault"
duties = "watches"
does = "write"
`
		for _, tc := range []struct{ name, key, project string }{
			{"refresh.manager.claude-home", "refresh.manager.claude-home", ""},
			{"refresh.architect.claude-home", "refresh.architect.claude-home", ""},
			{"claude.home", "claude.home", ""},
			{"renamed manager role", "refresh.manager.claude-home", renamedRoles},
			{"renamed architect role", "refresh.architect.claude-home", renamedRoles},
		} {
			t.Run(tc.name, func(t *testing.T) {
				home := t.TempDir()
				def := filepath.Join(home, ".claude")
				dir := filepath.Join(home, "target-home")
				s := suBase()
				s.Credentials["anthropic"] = map[string]quota.CredentialSource{
					"claude": {ConfigDirs: []string{def, dir}},
				}
				repo := suRepo(t, home, tc.project)
				svLedger(t, repo, map[string]string{tc.key: dir})
				got := suUnused(t, suApp(t, suBuiltin(home, s)), repo)
				if want := []string{suControl()}; !slices.Equal(got, want) {
					t.Fatalf("unused lines = %q, want %q", got, want)
				}
			})
		}
	})

	t.Run("exact lines after seats", func(t *testing.T) {
		home := t.TempDir()
		s := suBase()
		s.Credentials["zai"]["pi"] = quota.CredentialSource{Env: "SU_PI"}
		repo := suRepo(t, home, `
[[roster]]
harness = "pi"
model = "zai/glm-5.3"
`)
		var buf bytes.Buffer
		if err := suApp(t, suBuiltin(home, s)).SeatViews(context.Background(), repo, &buf); err != nil {
			t.Fatalf("SeatViews: %v", err)
		}
		out := strings.TrimSuffix(buf.String(), "\n")
		want := suControl()
		if !strings.HasSuffix(out, "\n"+want) {
			t.Fatalf("view = %q, want it to end with the unused line %q", out, want)
		}
		if strings.Count(out, "unused:") != 1 {
			t.Errorf("view = %q, want one unused line", out)
		}
	})

	t.Run("broken quota.toml", func(t *testing.T) {
		home := t.TempDir()
		if err := os.MkdirAll(filepath.Join(home, ".anjir2"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, ".anjir2", "quota.toml"), []byte("cmd = [\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		repo := suRepo(t, home, "")
		var readerStderr bytes.Buffer
		var buf bytes.Buffer
		if err := suApp(t, DefaultQuota(home, &readerStderr)).SeatViews(context.Background(), repo, &buf); err != nil {
			t.Fatalf("SeatViews: %v", err)
		}
		last := strings.TrimSuffix(buf.String(), "\n")
		if i := strings.LastIndex(last, "\n"); i >= 0 {
			last = last[i+1:]
		}
		if last != unusedBrokenLine {
			t.Fatalf("last line = %q, want %q", last, unusedBrokenLine)
		}
		if strings.Count(buf.String(), unusedBrokenLine) != 1 {
			t.Errorf("view = %q, want one not-checked line", buf.String())
		}
		if !strings.Contains(readerStderr.String(), "warning: quota: ") {
			t.Errorf("reader stderr = %q, want the quota.toml warning", readerStderr.String())
		}
	})

	t.Run("ended lane stays quiet on the reader's stderr", func(t *testing.T) {
		home := t.TempDir()
		if err := os.MkdirAll(filepath.Join(home, ".anjir2"), 0o755); err != nil {
			t.Fatal(err)
		}
		body := `[provider.suuniqueprov]
lane = "suuniqueprov"
url = "https://example.invalid/usage"
window = [{ path = "five_hour", name = "5h" }]
used_pct = "utilization"

[[inactive]]
provider = "suuniqueprov"

[credential.suuniqueprov.omp]
env = "SU_ENDED"
`
		if err := os.WriteFile(filepath.Join(home, ".anjir2", "quota.toml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		s, warnings, err := quota.LoadSettings(home)
		if err != nil || len(warnings) != 0 {
			t.Fatalf("LoadSettings: warnings %v err %v", warnings, err)
		}
		b := suBuiltin(home, s)
		b.Fetchers["suuniqueprov"] = func(context.Context, quota.Credential) ([]quota.Line, error) {
			return nil, errors.New("down")
		}
		var readerStderr bytes.Buffer
		b.StaleNote = func(note string) { fmt.Fprintf(&readerStderr, "warning: %s\n", note) }
		repo := suRepo(t, home, `
[[roster]]
harness = "omp"
model = "suuniqueprov/m1"
`)
		var buf bytes.Buffer
		if err := suApp(t, b).SeatViews(context.Background(), repo, &buf); err != nil {
			t.Fatalf("SeatViews: %v", err)
		}
		if readerStderr.Len() != 0 {
			t.Fatalf("reader stderr = %q, want nothing", readerStderr.String())
		}
		if b.StaleNote == nil {
			t.Error("StaleNote was not restored after the seat view")
		}
	})
}
