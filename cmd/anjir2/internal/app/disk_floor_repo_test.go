package app

import "testing"

// TestRepoDiskFloorIs8: this repository's project.toml sets the free disk
// floor to 8 GiB, so a run refuses at 7 GiB free and starts at 8.
func TestRepoDiskFloorIs8(t *testing.T) {
	p, _ := repoProject(t)
	if p.MinFreeDiskGB != 8 {
		t.Fatalf("min_free_disk_gb = %d, want 8", p.MinFreeDiskGB)
	}
	fakeFree(t, p.WorktreesDir, 7*diskGiB, 100*diskGiB)
	if err := checkFreeDisk(p); err == nil {
		t.Error("checkFreeDisk at 7 GiB free: nil, want a refusal")
	}
	fakeFree(t, p.WorktreesDir, 8*diskGiB, 100*diskGiB)
	if err := checkFreeDisk(p); err != nil {
		t.Errorf("checkFreeDisk at 8 GiB free: %v, want nil", err)
	}
}
