package config_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// writeEnvRepo writes body as the project.toml of a fresh repository.
func writeEnvRepo(t *testing.T, body string) string {
	t.Helper()
	testenv.Home(t, t.TempDir())
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

func TestLoadEnvTable(t *testing.T) {
	p, err := config.Load(writeEnvRepo(t, "test_cmd = \"true\"\n"))
	if err != nil {
		t.Fatalf("Load without [env]: %v", err)
	}
	if entries := p.EnvEntries(); len(entries) != 0 {
		t.Errorf("EnvEntries without [env] = %q, want none", entries)
	}

	p, err = config.Load(writeEnvRepo(t, "test_cmd = \"true\"\n[env]\n"))
	if err != nil {
		t.Fatalf("Load with empty [env]: %v", err)
	}
	if entries := p.EnvEntries(); len(entries) != 0 {
		t.Errorf("EnvEntries with empty [env] = %q, want none", entries)
	}

	p, err = config.Load(writeEnvRepo(t, "test_cmd = \"true\"\n[env]\nSECOND = \"two\"\nFIRST = \"one\"\nEMPTY = \"\"\n"))
	if err != nil {
		t.Fatalf("Load with [env]: %v", err)
	}
	want := []string{"EMPTY=", "FIRST=one", "SECOND=two"}
	if got := p.EnvEntries(); !slices.Equal(got, want) {
		t.Errorf("EnvEntries = %q, want %q", got, want)
	}
}

func TestLoadEnvRefusals(t *testing.T) {
	refusedNames := []string{
		"TMPDIR", "CLAUDE_CONFIG_DIR", "DISABLE_AUTO_UPDATE", "HOME", "PATH",
		"HERDR_X", "PI_CODING_AGENT_DIR", "CLAUDE_CODE_MESSAGING_SOCKET",
		"ANJIR_X", "ANJIR2_X",
	}
	type refusal struct {
		name string
		body string
		key  string
	}
	var refusals []refusal
	for _, name := range refusedNames {
		refusals = append(refusals, refusal{
			name: "refused " + name,
			body: "test_cmd = \"true\"\n[env]\n" + name + " = \"v\"\n",
			key:  name,
		})
	}
	refusals = append(refusals,
		refusal{"uppercase table HOME", "test_cmd = \"true\"\n[ENV]\nHOME = \"other-home\"\n", "HOME"},
		refusal{"mixed-case table line feed", "test_cmd = \"true\"\n[Env]\nMARK = \"a\\nb\"\n", "MARK"},
		refusal{"name with space", "test_cmd = \"true\"\n[env]\n\"my var\" = \"x\"\n", "my var"},
		refusal{"name starting with digit", "test_cmd = \"true\"\n[env]\n\"1var\" = \"x\"\n", "1var"},
		refusal{"empty name", "test_cmd = \"true\"\n[env]\n\"\" = \"x\"\n", ""},
		refusal{"line feed", "test_cmd = \"true\"\n[env]\nMARK = \"a\\nb\"\n", "MARK"},
		refusal{"carriage return", "test_cmd = \"true\"\n[env]\nMARK = \"a\\rb\"\n", "MARK"},
		refusal{"NUL byte", "test_cmd = \"true\"\n[env]\nMARK = \"a\\u0000b\"\n", "MARK"},
	)
	for _, tc := range refusals {
		t.Run(tc.name, func(t *testing.T) {
			repo := writeEnvRepo(t, tc.body)
			path := filepath.Join(repo, ".anjir2", "project.toml")
			_, err := config.Load(repo)
			if err == nil {
				t.Fatalf("Load accepted [env] %q", tc.name)
			}
			if !strings.Contains(err.Error(), "env."+tc.key) {
				t.Errorf("error %q does not name env.%s", err, tc.key)
			}
			if !strings.Contains(err.Error(), path) {
				t.Errorf("error %q does not name %s", err, path)
			}
			if tc.key == "" && strings.Contains(err.Error(), "must be a table") {
				t.Errorf("empty key error %q is about the table, want the name", err)
			}
			if strings.HasPrefix(tc.name, "refused ") && !strings.Contains(err.Error(), "anjir2") {
				t.Errorf("error %q does not say anjir2 needs the name", err)
			}
			if _, _, readErr := config.LoadForRead(repo); readErr == nil {
				t.Errorf("LoadForRead accepted [env] %q", tc.name)
			}
		})
	}

	for _, body := range []string{
		"test_cmd = \"true\"\nenv = \"x\"\n",
		"test_cmd = \"true\"\nenv = 1\n",
		"test_cmd = \"true\"\nenv = [1]\n",
		"test_cmd = \"true\"\n[[env]]\n",
	} {
		t.Run("not a table, "+strings.Split(strings.TrimSpace(body), "\n")[1], func(t *testing.T) {
			repo := writeEnvRepo(t, body)
			path := filepath.Join(repo, ".anjir2", "project.toml")
			_, err := config.Load(repo)
			want := "[env] in " + path + " must be a table of name = \"value\""
			if err == nil || err.Error() != want {
				t.Errorf("Load error = %v, want %q", err, want)
			}
			if _, _, readErr := config.LoadForRead(repo); readErr == nil {
				t.Errorf("LoadForRead accepted %q", body)
			}
		})
	}

	for _, body := range []string{
		"test_cmd = \"true\"\n[env]\nN = 1\n",
		"test_cmd = \"true\"\n[env]\nA.B = \"x\"\n",
	} {
		repo := writeEnvRepo(t, body)
		if _, err := config.Load(repo); err == nil {
			t.Errorf("Load accepted %q", body)
		}
		if _, _, readErr := config.LoadForRead(repo); readErr == nil {
			t.Errorf("LoadForRead accepted %q", body)
		}
	}
}

func TestProjectEnviron(t *testing.T) {
	base := []string{"A=1", "B=2"}
	got := config.Project{}.Environ(base, "C=3", "D=4")
	want := []string{"A=1", "B=2", "C=3", "D=4"}
	if !slices.Equal(got, want) {
		t.Errorf("empty Env Environ = %q, want %q", got, want)
	}

	p := config.Project{Env: map[string]string{
		"A":      "table-a",
		"BOTH":   "table-both",
		"SHARED": "table-shared",
	}}
	base = []string{"SHARED=base", "BOTH=base", "ONLYBASE=1", "ONLYBASE=1", "A=base", "OWNONLY=base"}
	own := []string{"BOTH=own", "A=own", "OWNONLY=own"}
	got = p.Environ(base, own...)
	want = []string{"ONLYBASE=1", "ONLYBASE=1", "SHARED=table-shared", "BOTH=own", "A=own", "OWNONLY=own"}
	if !slices.Equal(got, want) {
		t.Errorf("Environ = %q, want %q", got, want)
	}
}
