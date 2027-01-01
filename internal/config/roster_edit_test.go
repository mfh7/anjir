package config_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// rosterFile is a project.toml with two commented roster lanes, a comment
// right after the second that belongs to the next table, and lines around
// them.
const rosterFile = `test_cmd = "true"

# lane A: the writer fallback
[[roster]]
harness = "pi"
model = "m1"
effort = "low"

# lane B
# reviewer fallback
[[roster]] # second
harness = "pi"
model = "m2"
# about the seats
[seats.code-reviewer]
models = ["m2"]
`

// rosterRepo writes text as repo/.anjir2/project.toml with mode 0640, which a new temporary file (0600) lacks.
func rosterRepo(t *testing.T, text string) (string, string) {
	t.Helper()
	repo := t.TempDir()
	path := filepath.Join(repo, ".anjir2", "project.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o640); err != nil {
		t.Fatal(err)
	}
	return repo, path
}

// TestWriteRoster: the kept lanes' blocks move byte for byte with their
// comments and effort, a new lane gets a block of its own, an unpicked lane
// goes, every other line stays, and the file keeps its permissions. A file
// changed since it was read, or a layout the rewrite cannot keep, writes
// nothing.
func TestWriteRoster(t *testing.T) {
	t.Run("reorder, add and drop", func(t *testing.T) {
		repo, path := rosterRepo(t, rosterFile)
		f, err := config.ReadRoster(repo)
		if err != nil {
			t.Fatal(err)
		}
		if len(f.Lanes) != 2 || f.Lanes[0] != (config.Lane{Harness: "pi", Model: "m1", Effort: "low"}) {
			t.Fatalf("lanes = %+v", f.Lanes)
		}
		order := []config.RosterPick{{Old: 1}, {Old: -1, Lane: config.Lane{Harness: "claude", Model: "opus"}}, {Old: -1, Lane: config.Lane{Harness: "omp"}}}
		if err := config.WriteRoster(f, order); err != nil {
			t.Fatal(err)
		}
		want := `test_cmd = "true"

# lane B
# reviewer fallback
[[roster]] # second
harness = "pi"
model = "m2"

[[roster]]
harness = "claude"
model = "opus"

[[roster]]
harness = "omp"

# about the seats
[seats.code-reviewer]
models = ["m2"]
`
		got, _ := os.ReadFile(path)
		if string(got) != want {
			t.Fatalf("project.toml =\n%s\nwant\n%s", got, want)
		}
		if info, _ := os.Stat(path); !testenv.HasPerm(info, 0o640) {
			t.Errorf("mode = %v; want 0640", info.Mode().Perm())
		}
		p, err := config.ReadRoster(repo)
		if err != nil || len(p.Lanes) != 3 || p.Lanes[0].Model != "m2" || p.Lanes[2] != (config.Lane{Harness: "omp"}) {
			t.Fatalf("read back = %+v, %v", p.Lanes, err)
		}
	})
	t.Run("kept lane keeps its effort", func(t *testing.T) {
		repo, path := rosterRepo(t, rosterFile)
		f, _ := config.ReadRoster(repo)
		if err := config.WriteRoster(f, []config.RosterPick{{Old: 1}, {Old: 0}}); err != nil {
			t.Fatal(err)
		}
		got, _ := os.ReadFile(path)
		if !strings.Contains(string(got), "model = \"m2\"\n\n# lane A: the writer fallback\n[[roster]]\nharness = \"pi\"\nmodel = \"m1\"\neffort = \"low\"\n") {
			t.Fatalf("project.toml =\n%s", got)
		}
	})
	t.Run("middle lane dropped", func(t *testing.T) {
		text := "[[roster]]\nharness = \"a\"\n\n[[roster]]\nharness = \"b\"\n\n[[roster]]\nharness = \"c\"\n\n[seats.x]\nmodels = [\"m\"]\n"
		repo, path := rosterRepo(t, text)
		f, _ := config.ReadRoster(repo)
		if err := config.WriteRoster(f, []config.RosterPick{{Old: 0}, {Old: 2}}); err != nil {
			t.Fatal(err)
		}
		want := "[[roster]]\nharness = \"a\"\n\n[[roster]]\nharness = \"c\"\n\n[seats.x]\nmodels = [\"m\"]\n"
		if got, _ := os.ReadFile(path); string(got) != want {
			t.Fatalf("project.toml = %q; want %q", got, want)
		}
	})
	t.Run("last lane dropped", func(t *testing.T) {
		repo, path := rosterRepo(t, "test_cmd = \"true\"\n\n[[roster]]\nharness = \"a\"\n\n[[roster]]\nharness = \"b\"\n")
		f, _ := config.ReadRoster(repo)
		if err := config.WriteRoster(f, []config.RosterPick{{Old: 0}}); err != nil {
			t.Fatal(err)
		}
		if got, want := fileBytes(t, path), "test_cmd = \"true\"\n\n[[roster]]\nharness = \"a\"\n"; got != want {
			t.Fatalf("project.toml = %q; want %q, no blank line at the end", got, want)
		}
	})
	t.Run("no roster yet", func(t *testing.T) {
		repo, path := rosterRepo(t, "test_cmd = \"true\"")
		f, _ := config.ReadRoster(repo)
		if err := config.WriteRoster(f, []config.RosterPick{{Old: -1, Lane: config.Lane{Harness: "pi", Model: "m1"}}}); err != nil {
			t.Fatal(err)
		}
		got, _ := os.ReadFile(path)
		if want := "test_cmd = \"true\"\n\n[[roster]]\nharness = \"pi\"\nmodel = \"m1\"\n"; string(got) != want {
			t.Fatalf("project.toml = %q; want %q", got, want)
		}
	})
	t.Run("changed since read", func(t *testing.T) {
		repo, path := rosterRepo(t, rosterFile)
		f, _ := config.ReadRoster(repo)
		changed := rosterFile + "keep_panes = true\n"
		if err := os.WriteFile(path, []byte(changed), 0o640); err != nil {
			t.Fatal(err)
		}
		err := config.WriteRoster(f, []config.RosterPick{{Old: 1}})
		if err == nil || !strings.HasSuffix(err.Error(), "project.toml changed while picking; nothing changed") {
			t.Fatalf("WriteRoster = %v", err)
		}
		if got, _ := os.ReadFile(path); string(got) != changed {
			t.Errorf("file changed:\n%s", got)
		}
	})
	for _, tc := range []struct {
		name, want string
		order      []config.RosterPick
	}{
		{"new lane without a harness", "roster lane 2 has no harness; nothing written", []config.RosterPick{{Old: 0}, {Old: -1, Lane: config.Lane{Model: "m3"}}}},
		{"old lane twice", "is not there or picked twice; nothing written", []config.RosterPick{{Old: 1}, {Old: 1}}},
		{"old lane out of range", "is not there or picked twice; nothing written", []config.RosterPick{{Old: 2}}},
		{"index below -1", "is not there or picked twice; nothing written", []config.RosterPick{{Old: -2, Lane: config.Lane{Harness: "omp"}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, path := rosterRepo(t, rosterFile)
			f, _ := config.ReadRoster(repo)
			if err := config.WriteRoster(f, tc.order); err == nil || !strings.HasSuffix(err.Error(), tc.want) {
				t.Fatalf("WriteRoster = %v; want %q", err, tc.want)
			}
			if got, _ := os.ReadFile(path); string(got) != rosterFile {
				t.Errorf("file changed:\n%s", got)
			}
		})
	}
	// Keys the line split leaves outside their block: each rewrite would move
	// them into another lane or table, so the decode check refuses it.
	for _, tc := range []struct {
		name, text, want string
		order            []config.RosterPick
	}{
		{"key after a blank line", "[[roster]]\nharness = \"pi\"\n\nmodel = \"m1\"\n", "would not hold the picked lanes",
			[]config.RosterPick{{Old: -1, Lane: config.Lane{Harness: "omp"}}}},
		{"empty model after a blank line", "[[roster]]\nharness = \"pi\"\n\nmodel = \"\"\n", "would not hold the picked lanes",
			[]config.RosterPick{{Old: -1, Lane: config.Lane{Harness: "omp"}}}},
		{"key the lane decoder drops, after a comment", "[[roster]]\nharness = \"a\"\n# c\nweight = 3\n\n[[roster]]\nharness = \"b\"\n", "would not hold the picked lanes",
			[]config.RosterPick{{Old: 1}}},
		{"key of a dropped lane lands in another table", "[[roster]]\nharness = \"a\"\n[seats.x]\nmodels = []\n[[roster]]\nharness = \"b\"\n\nweight = 3\n", "would change more than [[roster]]",
			[]config.RosterPick{{Old: 0}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, path := rosterRepo(t, tc.text)
			f, err := config.ReadRoster(repo)
			if err != nil {
				t.Fatal(err)
			}
			err = config.WriteRoster(f, tc.order)
			if err == nil || !strings.Contains(err.Error(), "cannot rewrite [[roster]]") || !strings.Contains(err.Error(), tc.want) || !strings.HasSuffix(err.Error(), "edit the file by hand") {
				t.Fatalf("WriteRoster = %v; want %q", err, tc.want)
			}
			if got := fileBytes(t, path); got != tc.text {
				t.Errorf("file changed:\n%s", got)
			}
		})
	}
}

// TestWriteRosterExactBytes: the byte cases of a rewrite, each pinned by the
// whole output and by every decoded key of every lane.
func TestWriteRosterExactBytes(t *testing.T) {
	for _, tc := range []struct {
		name, text, want string
		order            []config.RosterPick
		lanes            []map[string]any
	}{
		{"kept block without a final newline",
			"[[roster]]\nharness = \"a\"\n\n[[roster]]\nharness = \"b\"\nmodel = \"m\"",
			"[[roster]]\nharness = \"b\"\nmodel = \"m\"\n\n[[roster]]\nharness = \"a\"\n",
			[]config.RosterPick{{Old: 1}, {Old: 0}},
			[]map[string]any{{"harness": "b", "model": "m"}, {"harness": "a"}}},
		{"CRLF file with a trailing blank line left",
			"test_cmd = \"true\"\r\n\r\n[[roster]]\r\nharness = \"a\"\r\n\r\n[[roster]]\r\nharness = \"b\"\r\n",
			"test_cmd = \"true\"\r\n\r\n[[roster]]\r\nharness = \"a\"\r\n\r\n[[roster]]\r\nharness = \"omp\"\r\n",
			[]config.RosterPick{{Old: 0}, {Old: -1, Lane: config.Lane{Harness: "omp"}}},
			[]map[string]any{{"harness": "a"}, {"harness": "omp"}}},
		{"CRLF file, roster appended",
			"test_cmd = \"true\"\r\n",
			"test_cmd = \"true\"\r\n\r\n[[roster]]\r\nharness = \"pi\"\r\nmodel = \"m1\"\r\n",
			[]config.RosterPick{{Old: -1, Lane: config.Lane{Harness: "pi", Model: "m1"}}},
			[]map[string]any{{"harness": "pi", "model": "m1"}}},
		{"keys the lane decoder drops move with their block",
			"[[roster]]\nharness = \"a\"\nweight = 3\nactor = \"x\"\n\n[[roster]]\nharness = \"b\"\n",
			"[[roster]]\nharness = \"b\"\n\n[[roster]]\nharness = \"a\"\nweight = 3\nactor = \"x\"\n",
			[]config.RosterPick{{Old: 1}, {Old: 0}},
			[]map[string]any{{"harness": "b"}, {"harness": "a", "weight": int64(3), "actor": "x"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, path := rosterRepo(t, tc.text)
			f, err := config.ReadRoster(repo)
			if err != nil {
				t.Fatal(err)
			}
			if err := config.WriteRoster(f, tc.order); err != nil {
				t.Fatal(err)
			}
			got := fileBytes(t, path)
			if got != tc.want {
				t.Fatalf("project.toml = %q; want %q", got, tc.want)
			}
			var v struct {
				Roster []map[string]any `toml:"roster"`
			}
			if _, err := toml.Decode(got, &v); err != nil || !reflect.DeepEqual(v.Roster, tc.lanes) {
				t.Errorf("decoded roster = %v (%v); want %v", v.Roster, err, tc.lanes)
			}
		})
	}
}

// TestReadRosterRefusesInlineRoster: a roster written inline, empty or not,
// has no [[roster]] lines to rewrite, and a header line inside a multi-line
// string is no lane; ReadRoster refuses each.
func TestReadRosterRefusesInlineRoster(t *testing.T) {
	inline := "writes the roster inline (roster = [...]); edit the file by hand"
	for _, tc := range []struct{ text, want string }{
		{"roster = []\n", inline},
		{"roster = [{harness = \"pi\", model = \"m1\"}]\n", inline},
		{"x = \"\"\"\n[[roster]]\n\"\"\"\n", "holds 0 roster lanes in 1 [[roster]] lines; edit the file by hand"},
	} {
		repo, _ := rosterRepo(t, tc.text)
		if _, err := config.ReadRoster(repo); err == nil || !strings.HasSuffix(err.Error(), tc.want) {
			t.Errorf("ReadRoster(%q) = %v; want %q", tc.text, err, tc.want)
		}
	}
}

// fileBytes reads path; a read error fails the test.
func fileBytes(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
