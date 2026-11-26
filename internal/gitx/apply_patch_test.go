package gitx

import (
	"os"
	"path/filepath"
	"testing"
)

// TestApplyPatch: a patch that applies changes the working tree; one with a
// part that does not apply is an error and changes nothing.
func TestApplyPatch(t *testing.T) {
	r := repo(t)
	patch := filepath.Join(t.TempDir(), "add.diff")
	add := "diff --git a/added.txt b/added.txt\nnew file mode 100644\n--- /dev/null\n+++ b/added.txt\n@@ -0,0 +1 @@\n+added\n"
	if err := os.WriteFile(patch, []byte(add), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ApplyPatch(r, patch); err != nil {
		t.Fatalf("ApplyPatch: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(r, "added.txt")); err != nil || string(data) != "added\n" {
		t.Fatalf("added.txt = %q, %v; want the patch's line", data, err)
	}

	bad := filepath.Join(t.TempDir(), "bad.diff")
	mixed := "diff --git a/second.txt b/second.txt\nnew file mode 100644\n--- /dev/null\n+++ b/second.txt\n@@ -0,0 +1 @@\n+second\n" +
		"diff --git a/missing.txt b/missing.txt\n--- a/missing.txt\n+++ b/missing.txt\n@@ -1 +1 @@\n-old\n+new\n"
	if err := os.WriteFile(bad, []byte(mixed), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ApplyPatch(r, bad); err == nil {
		t.Fatal("ApplyPatch of a patch on a missing file: nil error, want one")
	}
	if _, err := os.Stat(filepath.Join(r, "second.txt")); !os.IsNotExist(err) {
		t.Errorf("second.txt exists after a failed apply (%v): git apply must change nothing", err)
	}
}
