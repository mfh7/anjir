package app

import "testing"

// TestRepoDiskFloorIs20: this repository's project.toml sets the free disk
// floor to 20 GiB, so a run refuses at 19 GiB free and starts at 20.
func TestRepoDiskFloorIs20(t *testing.T) {
	p, _ := repoProject(t)
	if p.MinFreeDiskGB != 20 {
		t.Fatalf("min_free_disk_gb = %d, want 20", p.MinFreeDiskGB)
	}
	fakeFree(t, p.WorktreesDir, 19*diskGiB, 100*diskGiB)
	if err := checkFreeDisk(p); err == nil {
		t.Error("checkFreeDisk at 19 GiB free: nil, want a refusal")
	}
	fakeFree(t, p.WorktreesDir, 20*diskGiB, 100*diskGiB)
	if err := checkFreeDisk(p); err != nil {
		t.Errorf("checkFreeDisk at 20 GiB free: %v, want nil", err)
	}
}
