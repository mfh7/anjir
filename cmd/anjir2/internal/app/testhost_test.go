package app

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// TestSetTestsHost: set one name and a list, an empty value turns the setting
// off, unset removes it, and every bad list is refused with nothing stored.
func TestSetTestsHost(t *testing.T) {
	a := New(Opts{})
	repo := settingsRepo(t)
	for _, tc := range []struct {
		name, value string
	}{
		{"one name", "a"},
		{"a list", "a,b"},
		{"empty value", ""},
	} {
		if err := a.Set(repo, "tests.host", tc.value); err != nil {
			t.Fatalf("Set tests.host %q: %v", tc.value, err)
		}
		v, ok, err := a.Get(repo, "tests.host")
		if err != nil || !ok || v != tc.value {
			t.Fatalf("Get tests.host after %s = %q, %v, %v; want %q stored", tc.name, v, ok, err, tc.value)
		}
	}
	if err := a.Unset(repo, "tests.host"); err != nil {
		t.Fatalf("Unset tests.host: %v", err)
	}
	if v, ok, err := a.Get(repo, "tests.host"); err != nil || ok || v != "" {
		t.Fatalf("Get tests.host after Unset = %q, %v, %v; want not set", v, ok, err)
	}
	for _, value := range []string{"a,", ",a", "a,,b", ",", "-a", "a,-b", "a b", "a, b", "a\tb", "a,a", "a, a", "a,a,b"} {
		if err := a.Set(repo, "tests.host", value); err == nil {
			t.Errorf("Set tests.host %q = nil, want a refusal", value)
		}
		if v, ok, err := a.Get(repo, "tests.host"); err != nil || ok || v != "" {
			t.Errorf("Get tests.host after refused %q = %q, %v, %v; want nothing stored", value, v, ok, err)
		}
	}
}

// TestFlowDepsTestHosts: the flow Deps read tests.host on every call, so a
// setting changed after they were built reaches the next gate round, and they
// carry the project's [env] entries.
func TestFlowDepsTestHosts(t *testing.T) {
	repo := settingsRepo(t)
	a := New(Opts{HarnessOverrides: filepath.Join(t.TempDir(), "none.toml")})
	project := config.Project{Env: map[string]string{"B": "2", "A": "1"}}
	d, err := a.flowDeps(mustLedger(t, repo), repo, project, nil)
	if err != nil {
		t.Fatalf("flowDeps: %v", err)
	}
	if d.TestHosts == nil {
		t.Fatal("flowDeps: TestHosts is nil")
	}
	if d.RunRemote == nil {
		t.Fatal("flowDeps: RunRemote is nil")
	}
	if hosts, err := d.TestHosts(); err != nil || len(hosts) != 0 {
		t.Fatalf("TestHosts with no setting = %q, %v; want none", hosts, err)
	}
	if err := a.Set(repo, "tests.host", "a,b"); err != nil {
		t.Fatalf("Set tests.host: %v", err)
	}
	if hosts, err := d.TestHosts(); err != nil || !slices.Equal(hosts, []string{"a", "b"}) {
		t.Fatalf("TestHosts after set = %q, %v; want [a b]", hosts, err)
	}
	if err := a.Set(repo, "tests.host", "b"); err != nil {
		t.Fatalf("Set tests.host: %v", err)
	}
	if hosts, err := d.TestHosts(); err != nil || !slices.Equal(hosts, []string{"b"}) {
		t.Fatalf("TestHosts after change = %q, %v; want [b]", hosts, err)
	}
	if err := a.Set(repo, "tests.host", ""); err != nil {
		t.Fatalf("Set tests.host empty: %v", err)
	}
	if hosts, err := d.TestHosts(); err != nil || len(hosts) != 0 {
		t.Fatalf("TestHosts after empty value = %q, %v; want none", hosts, err)
	}
	wantEnv := []string{"A=1", "B=2"}
	if !slices.Equal(d.TestEnv, wantEnv) || !slices.Equal(d.TestEnv, project.EnvEntries()) {
		t.Fatalf("TestEnv = %q, want %q (Project.EnvEntries) %q", d.TestEnv, wantEnv, project.EnvEntries())
	}
}
