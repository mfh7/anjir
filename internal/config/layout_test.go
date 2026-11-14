package config

import (
	"os"
	"path/filepath"
	"testing"
)

const wantLayoutError = "this repository still uses .anjir/ (anjir2 now uses .anjir2/): run 'mkdir -p .anjir2 && git mv .anjir/project.toml .anjir2/project.toml', then move the local state by hand: 'mv .anjir/ledger.db* .anjir2/' and 'mv .anjir/inbox .anjir2/inbox' (only the files that exist)"

func TestCheckLayout(t *testing.T) {
	tests := []struct {
		name    string
		old     string // content of .anjir/project.toml; "-" means no file
		newDir  bool   // .anjir2/ exists
		wantErr bool
	}{
		{"neither folder", "-", false, false},
		{"v1 file without anjir2 keys", "name = \"x\"\n[hooks]\nfoo = 1\n", false, false},
		{"file that does not parse", "this is not = [toml", false, false},
		{"test_cmd", "test_cmd = \"go test ./...\"\n", false, true},
		{"test_cmd of the wrong type", "test_cmd = 42\n", false, true},
		{"roster of the wrong type", "test_cmd = \"true\"\nroster = 1\n", false, true},
		{"seats of the wrong type", "seats = \"x\"\n", false, true},
		{"roster", "[[roster]]\nharness = \"pi\"\n", false, true},
		{"seats", "[seats.code-writer]\nmodel = \"m\"\n", false, true},
		{"new folder present", "test_cmd = \"go test ./...\"\n", true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := t.TempDir()
			if tc.old != "-" {
				if err := os.MkdirAll(filepath.Join(repo, ".anjir"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(repo, ".anjir", "project.toml"), []byte(tc.old), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if tc.newDir {
				if err := os.MkdirAll(filepath.Join(repo, StateDir), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			err := CheckLayout(repo)
			if (err != nil) != tc.wantErr {
				t.Fatalf("CheckLayout error = %v, want error %v", err, tc.wantErr)
			}
			if err != nil && err.Error() != wantLayoutError {
				t.Errorf("error text = %q, want %q", err.Error(), wantLayoutError)
			}
		})
	}
}

func TestStateDirIsAnjir2(t *testing.T) {
	if StateDir != ".anjir2" {
		t.Errorf("StateDir = %q", StateDir)
	}
}
