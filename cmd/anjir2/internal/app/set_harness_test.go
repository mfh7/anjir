package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// TestSetRefusesUnknownHarness: a provider name in a seat harness key or an old
// harness key is refused with the harness list and a pointer to the model key,
// and nothing is stored.
func TestSetRefusesUnknownHarness(t *testing.T) {
	a, repo := setRepo(t)
	for key, value := range map[string]string{
		"seat.code-writer.harness":   "kenari",
		"seat.code-reviewer.harness": "openai",
		"worker.harness":             "kenari",
		"reviewer.harness":           "openai",
	} {
		err := a.Set(repo, key, value)
		if err == nil {
			t.Fatalf("Set %s %s = nil, want an unknown harness error", key, value)
		}
		want := `unknown harness "` + value + `" in settings key "` + key + `": the harnesses are claude, codex, omp, opencode, pi; a model provider goes in the model key, not the harness`
		if err.Error() != want {
			t.Errorf("Set %s error =\n%q\nwant\n%q", key, err, want)
		}
		if _, ok, err := a.Get(repo, key); err != nil || ok {
			t.Errorf("Get %s = ok %v, err %v; want not stored", key, ok, err)
		}
	}
}

// TestSetKeepsKnownHarnessAndClear: a harness of the table is stored, and an
// empty value still clears the key.
func TestSetKeepsKnownHarnessAndClear(t *testing.T) {
	a, repo := setRepo(t)
	key := "seat.code-writer.harness"
	if err := a.Set(repo, key, "pi"); err != nil {
		t.Fatalf("Set %s pi: %v", key, err)
	}
	if v, ok, err := a.Get(repo, key); err != nil || !ok || v != "pi" {
		t.Fatalf("Get %s = %q, %v, %v; want pi", key, v, ok, err)
	}
	if err := a.Set(repo, key, ""); err != nil {
		t.Fatalf("Set %s empty: %v", key, err)
	}
	if v, _, err := a.Get(repo, key); err != nil || v != "" {
		t.Fatalf("Get %s after clear = %q, %v; want empty", key, v, err)
	}
}

// TestSetTakesHarnessOfOverride: a harness that only the user's override file
// defines is a harness, so set stores it.
func TestSetTakesHarnessOfOverride(t *testing.T) {
	_, repo := setRepo(t)
	path := filepath.Join(t.TempDir(), "harnesses.toml")
	h := "[myh]\ncmd = \"myh\"\nargs = []\nmodel_args = [\"--model\", \"{model}\"]\nprompt_args = [\"{prompt}\"]\n"
	if err := os.WriteFile(path, []byte(h), 0o644); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Opts{HarnessOverrides: path})
	key := "seat.code-writer.harness"
	if err := a.Set(repo, key, "myh"); err != nil {
		t.Fatalf("Set %s myh: %v", key, err)
	}
	if v, ok, err := a.Get(repo, key); err != nil || !ok || v != "myh" {
		t.Fatalf("Get %s = %q, %v, %v; want myh", key, v, ok, err)
	}
	err := a.Set(repo, key, "kenari")
	want := `unknown harness "kenari" in settings key "seat.code-writer.harness": the harnesses are claude, codex, myh, omp, opencode, pi; a model provider goes in the model key, not the harness`
	if err == nil || err.Error() != want {
		t.Fatalf("Set %s kenari error =\n%v\nwant\n%q", key, err, want)
	}
	if v, _, err := a.Get(repo, key); err != nil || v != "myh" {
		t.Fatalf("Get %s after refusal = %q, %v; want myh kept", key, v, err)
	}
}

// TestSetRefusesWhenHarnessTableBroken: an override file that does not load
// refuses the set with the key and the load error, and nothing is stored.
func TestSetRefusesWhenHarnessTableBroken(t *testing.T) {
	_, repo := setRepo(t)
	path := filepath.Join(t.TempDir(), "harnesses.toml")
	if err := os.WriteFile(path, []byte("[myh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Opts{HarnessOverrides: path})
	key := "seat.code-writer.harness"
	err := a.Set(repo, key, "pi")
	if err == nil {
		t.Fatalf("Set %s pi = nil, want the load error", key)
	}
	want := `settings key "seat.code-writer.harness": parse ` + path + `: toml: line 2: expected '.' or ']' to end table name, but got '\n' instead`
	if err.Error() != want {
		t.Errorf("Set %s error =\n%q\nwant\n%q", key, err, want)
	}
	if _, ok, err := a.Get(repo, key); err != nil || ok {
		t.Errorf("Get %s = ok %v, err %v; want not stored", key, ok, err)
	}
}
