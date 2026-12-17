package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

func applyModeRepo(t *testing.T) string {
	t.Helper()
	testenv.TempDir(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	repo := applyTestRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "test_cmd = \"true\"\n[land]\nmode = \"apply\"\n"
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

// TestRunHoldRefusedInApplyMode: a held run is refused in apply mode before any ledger row.
func TestRunHoldRefusedInApplyMode(t *testing.T) {
	repo := applyModeRepo(t)
	_, err := New(Opts{SkipOverrideGuard: true}).Run(context.Background(), repo, flow.Request{Title: "Hold", Prompt: "work", Hold: true})
	if err == nil || err.Error() != flow.HoldInApplyRefusal {
		t.Fatalf("Run error = %v, want %q", err, flow.HoldInApplyRefusal)
	}
	if _, err := os.Stat(filepath.Join(repo, ".anjir2", "ledger.db")); err == nil {
		t.Fatal("ledger.db exists, want no ledger row or task")
	}
}

// TestDetachRunHoldRefusedInApplyMode: the parent refuses a held detached run before the ledger.
func TestDetachRunHoldRefusedInApplyMode(t *testing.T) {
	repo := applyModeRepo(t)
	starter := &fakeDetachStarter{child: newFakeChild(4242)}
	var stdout, stderr bytes.Buffer
	err := New(Opts{DetachStarter: starter}).DetachRun(context.Background(), repo, []string{"run", "--hold=true", "--", "work"}, &stdout, &stderr)
	if err == nil || err.Error() != flow.HoldInApplyRefusal {
		t.Fatalf("DetachRun error = %v, want %q", err, flow.HoldInApplyRefusal)
	}
	if starter.starts != 0 {
		t.Fatalf("detach starts = %d, want 0", starter.starts)
	}
	if _, err := os.Stat(filepath.Join(repo, ".anjir2", "ledger.db")); err == nil {
		t.Fatal("ledger.db exists, want no ledger row or task")
	}
}
