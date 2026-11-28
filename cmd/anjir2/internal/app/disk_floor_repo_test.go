package app

import "testing"

// TestRepoDiskFloorIs10: this repository's project.toml sets the free disk
// floor to 10 GiB, so a run refuses at 9 GiB free and starts at 10.
func TestRepoDiskFloorIs10(t *testing.T) {
	p, _ := repoProject(t)
	if p.MinFreeDiskGB != 10 {
		t.Fatalf("min_free_disk_gb = %d, want 10", p.MinFreeDiskGB)
	}
	fakeFree(t, p.WorktreesDir, 9*diskGiB, 100*diskGiB)
	if err := checkFreeDisk(p); err == nil {
		t.Error("checkFreeDisk at 9 GiB free: nil, want a refusal")
	}
	fakeFree(t, p.WorktreesDir, 10*diskGiB, 100*diskGiB)
	if err := checkFreeDisk(p); err != nil {
		t.Errorf("checkFreeDisk at 10 GiB free: %v, want nil", err)
	}
}
