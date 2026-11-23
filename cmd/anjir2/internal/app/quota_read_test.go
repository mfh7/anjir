package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// markerReader is a quota reader that reads nothing; a test names it so the
// reader an order returns can be told apart.
type markerReader struct{ name string }

func (m *markerReader) Read(context.Context, config.Lane) (quota.Reading, bool, error) {
	return quota.Reading{}, false, nil
}

// TestQuotaReaderOrder: Opts.Quota wins over both commands, the project's
// quota_cmd beats the per-user built-in reader, and with none of the three the
// lane is unchecked.
func TestQuotaReaderOrder(t *testing.T) {
	given := &markerReader{name: "given"}
	builtin := &markerReader{name: "builtin"}
	project := config.Project{QuotaCmd: "read-quota"}

	if got := New(Opts{Quota: given, BuiltinQuota: builtin}).quotaReader(project); got != given {
		t.Errorf("Opts.Quota: got %v, want the injected reader", got)
	}
	got := New(Opts{BuiltinQuota: builtin}).quotaReader(project)
	checker, ok := got.(quota.Checker)
	if !ok || checker.Cmd != "read-quota" {
		t.Errorf("project quota_cmd: got %v, want quota.Checker{Cmd: read-quota}", got)
	}
	if got := New(Opts{BuiltinQuota: builtin}).quotaReader(config.Project{}); got != builtin {
		t.Errorf("built-in: got %v, want the built-in reader", got)
	}
	if got := New(Opts{}).quotaReader(config.Project{}); got != nil {
		t.Errorf("none: got %v, want nil", got)
	}
}

// quotaToml writes home/.anjir2/quota.toml with body.
func quotaToml(t *testing.T, home, body string) {
	t.Helper()
	dir := filepath.Join(home, ".anjir2")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "quota.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestDefaultQuotaBrokenSettings: a quota.toml that does not decode is one
// warning at the first read, and every lane is then unreadable with a short
// error, so the decode error is never printed twice.
func TestDefaultQuotaBrokenSettings(t *testing.T) {
	home := t.TempDir()
	quotaToml(t, home, "cmd = [\n")
	var stderr bytes.Buffer
	r := DefaultQuota(home, &stderr)
	if stderr.Len() != 0 {
		t.Fatalf("construction wrote %q, want nothing", stderr.String())
	}
	for _, lane := range []config.Lane{
		{Harness: "pi", Model: "zai/glm-5.3"},
		{Harness: "claude", Model: "sonnet"},
	} {
		_, checked, err := r.Read(context.Background(), lane)
		if !checked {
			t.Errorf("%s/%s: checked = false, want true", lane.Harness, lane.Model)
		}
		if err == nil || err.Error() != "~/.anjir2/quota.toml does not load" {
			t.Errorf("%s/%s: err = %v, want the short settings error", lane.Harness, lane.Model, err)
		}
	}
	lines := strings.Split(strings.TrimSuffix(stderr.String(), "\n"), "\n")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "warning: quota: ") ||
		!strings.HasSuffix(lines[0], "every lane's quota is unreadable") {
		t.Fatalf("stderr = %q, want one settings warning", stderr.String())
	}
}

// TestDefaultQuotaWarningsOnce: construction reads no settings file, the first
// read prints the settings warnings once, and later reads print nothing.
func TestDefaultQuotaWarningsOnce(t *testing.T) {
	home := t.TempDir()
	quotaToml(t, home, "foo = 1\n")
	var stderr bytes.Buffer
	r := DefaultQuota(home, &stderr)
	if stderr.Len() != 0 {
		t.Fatalf("construction wrote %q, want nothing", stderr.String())
	}
	lane := config.Lane{Harness: "claude", Model: "sonnet"}
	r.Read(context.Background(), lane)
	first := stderr.String()
	if !strings.HasPrefix(first, "warning: ") || strings.Count(first, "\n") != 1 {
		t.Fatalf("first read stderr = %q, want one warning line", first)
	}
	stderr.Reset()
	r.Read(context.Background(), lane)
	if stderr.Len() != 0 {
		t.Fatalf("second read wrote %q, want nothing", stderr.String())
	}
}

// TestDefaultQuotaNoReaderWarns: an unreadable lane comes back checked with its
// error, so QCHK1 warns once and launches (E1, D-395 a). The claude lane has a
// reader but no profile in this home; the zai lane has no key.
func TestDefaultQuotaNoReaderWarns(t *testing.T) {
	home := t.TempDir()
	r := DefaultQuota(home, &bytes.Buffer{})
	_, checked, err := r.Read(context.Background(), config.Lane{Harness: "claude", Model: "sonnet"})
	if !checked || !errors.Is(err, quota.ErrNoKey) {
		t.Errorf("claude/sonnet: checked %v, err %v; want checked and ErrNoKey", checked, err)
	}
	want := "anthropic via claude: no Claude profile at " + filepath.Join(home, ".claude")
	if err == nil || err.Error() != want {
		t.Errorf("claude/sonnet: err = %v, want %q", err, want)
	}
	_, checked, err = r.Read(context.Background(), config.Lane{Harness: "pi", Model: "zai/glm-5.3"})
	if !checked || !errors.Is(err, quota.ErrNoKey) {
		t.Errorf("pi/zai/glm-5.3: checked %v, err %v; want checked and ErrNoKey", checked, err)
	}
}

// TestDefaultQuotaStaleWarning: a launch reads a stale rollout reading as it
// is, and the reader prints the one warning that names it.
func TestDefaultQuotaStaleWarning(t *testing.T) {
	home := t.TempDir()
	auth := filepath.Join(home, ".codex", "auth.json")
	if err := os.MkdirAll(filepath.Dir(auth), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(auth, []byte(`{"tokens":{"access_token":"c-test"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	readAt := time.Date(2026, 11, 22, 4, 0, 0, 0, time.UTC)

	var stderr bytes.Buffer
	b := builtinFor(home, quota.Settings{}, &stderr)
	b.Now = func() time.Time { return readAt }
	b.Fetchers = map[string]quota.Fetcher{"openai": func(context.Context, quota.Credential) ([]quota.Line, error) {
		return []quota.Line{
			{Lane: "chatgpt", Window: "5h", UsedPct: 40, HasUsedPct: true, ReadAt: readAt, Resets: readAt.Add(time.Hour), Source: "rollout"},
		}, nil
	}}

	for _, model := range []string{"gpt-6.1-sol", "gpt-6.1-luna"} {
		r, checked, err := b.Read(context.Background(), config.Lane{Harness: "codex", Model: model})
		if err != nil || !checked || r.Percent != 60 {
			t.Fatalf("%s: %+v checked %v err %v, want the stale reading", model, r, checked, err)
		}
	}
	want := "warning: quota: openai via codex: stale reading from the codex rollout of 2026-11-22T04:00:00Z, used as is\n"
	if stderr.String() != want {
		t.Fatalf("stderr = %q, want one %q", stderr.String(), want)
	}
}

// TestDefaultQuotaReadHome: the per-user reader reads a claude lane with the
// Claude home its pane runs with, and a home with no profile comes back checked
// with the path in its text, so the launch warns once and goes on. A per-user
// file that does not decode keeps its short error.
func TestDefaultQuotaReadHome(t *testing.T) {
	home := t.TempDir()
	hr, ok := DefaultQuota(home, &bytes.Buffer{}).(quota.HomeReader)
	if !ok {
		t.Fatalf("DefaultQuota's reader has no ReadHome, want a quota.HomeReader")
	}
	writer := filepath.Join(home, "profiles", "w")
	_, checked, err := hr.ReadHome(context.Background(), config.Lane{Harness: "claude", Model: "sonnet"}, writer)
	if !checked || !errors.Is(err, quota.ErrNoKey) {
		t.Fatalf("checked %v err %v, want checked and ErrNoKey", checked, err)
	}
	if want := "anthropic via claude: no Claude profile at " + writer; err.Error() != want {
		t.Fatalf("err = %q, want %q", err, want)
	}

	broken := t.TempDir()
	quotaToml(t, broken, "cmd = [\n")
	hr, ok = DefaultQuota(broken, &bytes.Buffer{}).(quota.HomeReader)
	if !ok {
		t.Fatalf("a broken settings file took the method away, want a quota.HomeReader")
	}
	_, checked, err = hr.ReadHome(context.Background(), config.Lane{Harness: "claude", Model: "sonnet"}, filepath.Join(broken, "profiles", "w"))
	if !checked || err == nil || err.Error() != "~/.anjir2/quota.toml does not load" {
		t.Fatalf("checked %v err %v, want checked and the short settings error", checked, err)
	}
}
