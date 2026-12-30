package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestUsageNamesSetKeys: the help text names every key set takes outside
// seat.*, and no wildcard that would also cover a field set refuses.
func TestUsageNamesSetKeys(t *testing.T) {
	for _, key := range app.SettingKeys(config.Project{}) {
		if !strings.Contains(usage, key) {
			t.Errorf("usage lacks the settings key %q", key)
		}
	}
	for _, wild := range []string{"worker.*", "reviewer.*"} {
		if strings.Contains(usage, wild) {
			t.Errorf("usage still names %q, which suggests worker.actor works", wild)
		}
	}
}

// TestCmdUnset: set refuses an unknown key with exit 1; unset with no key
// prints its usage; unset removes a stored key, and a second unset says the key
// is not set.
func TestCmdUnset(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	testenv.Home(t, t.TempDir())
	t.Chdir(repo)
	if code, _, errOut := executeBoth(t, "set", "min_free_disk_gb", "10"); code != 1 || errOut == "" {
		t.Errorf("set min_free_disk_gb = %d, stderr %q; want 1 and the unknown key error", code, errOut)
	}
	if code, _, errOut := executeBoth(t, "unset"); code != 1 || errOut != "anjir2: usage: anjir2 unset <key>\n" {
		t.Errorf("unset with no key = %d, stderr %q; want 1 and the usage", code, errOut)
	}
	if code, _, errOut := executeBoth(t, "set", "board", "off"); code != 0 {
		t.Fatalf("set board off = %d, stderr %q", code, errOut)
	}
	if code, out, errOut := executeBoth(t, "unset", "board"); code != 0 || out != "" || errOut != "" {
		t.Errorf("unset board = %d, stdout %q, stderr %q; want 0 and no output", code, out, errOut)
	}
	if code, _, errOut := executeBoth(t, "unset", "board"); code != 1 || errOut != "anjir2: setting \"board\" is not set\n" {
		t.Errorf("second unset board = %d, stderr %q; want 1 and the not set error", code, errOut)
	}
}
