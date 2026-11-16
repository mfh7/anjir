package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// loadWorkerTimeout writes a project.toml with the given worker timeout line
// and loads it.
func loadWorkerTimeout(t *testing.T, line string) (config.Project, error) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "test_cmd = \"go test ./...\"\n" + line
	if err := os.WriteFile(filepath.Join(dir, ".anjir2", "project.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return config.Load(dir)
}

func TestLoadWorkerTimeoutMinutes(t *testing.T) {
	p, err := loadWorkerTimeout(t, "")
	if err != nil || p.WorkerTimeoutMinutes != 30 {
		t.Fatalf("absent key: WorkerTimeoutMinutes = %d, %v; want 30", p.WorkerTimeoutMinutes, err)
	}
	p, err = loadWorkerTimeout(t, "worker_timeout_minutes = 45\n")
	if err != nil || p.WorkerTimeoutMinutes != 45 {
		t.Fatalf("worker_timeout_minutes = 45: got %d, %v", p.WorkerTimeoutMinutes, err)
	}
	for _, edge := range []string{"worker_timeout_minutes = 1\n", "worker_timeout_minutes = 240\n"} {
		if _, err := loadWorkerTimeout(t, edge); err != nil {
			t.Fatalf("%q: unexpected error %v", edge, err)
		}
	}
}

// An explicit 0 is a mistake, not "absent"; 241 is above the bound. Both are
// refused with an error naming the key.
func TestLoadWorkerTimeoutMinutesOutOfRangeIsRefused(t *testing.T) {
	for _, bad := range []string{"worker_timeout_minutes = 0\n", "worker_timeout_minutes = 241\n", "worker_timeout_minutes = -1\n"} {
		_, err := loadWorkerTimeout(t, bad)
		if err == nil || !strings.Contains(err.Error(), "worker_timeout_minutes") {
			t.Fatalf("%q: error = %v, want one naming worker_timeout_minutes", bad, err)
		}
	}
}

// Init writes only its own keys: worker_timeout_minutes stays absent, so Load
// after Init yields the 30 minute default.
func TestInitDoesNotWriteWorkerTimeoutMinutes(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := config.Init(dir, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(dir, ".anjir2", "project.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "worker_timeout_minutes") {
		t.Errorf("Init wrote worker_timeout_minutes into project.toml:\n%s", b)
	}
	p, err := config.Load(dir)
	if err != nil || p.WorkerTimeoutMinutes != 30 {
		t.Fatalf("Load after Init = %+v, %v; want the default 30", p, err)
	}
}

// app.Run hands the project's worker_timeout_minutes to flow as
// Deps.WorkerTimeout, the same way stall_after_minutes reaches it, and there is
// no CLI flag. The check reads the wiring line because the
// cmd/anjir2/internal/app tests are owned by another change at the same time;
// dropping the field from the Deps literal (or renaming the key) fails here
// instead of going unnoticed.
func TestRunWiresWorkerTimeoutIntoFlow(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "cmd", "anjir2", "internal", "app", "run.go"))
	if err != nil {
		t.Fatalf("read app.Run: %v", err)
	}
	wiring := strings.Join(strings.Fields(string(src)), "")
	if !strings.Contains(wiring, "WorkerTimeout:") || !strings.Contains(wiring, "(p.WorkerTimeoutMinutes)") {
		t.Errorf("app/run.go does not set flow.Deps.WorkerTimeout from p.WorkerTimeoutMinutes")
	}
}
