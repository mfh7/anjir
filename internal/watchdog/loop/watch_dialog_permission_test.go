package loop

import (
	"strings"
	"testing"
)

// The T-177 capture: the tool permission prompt with the harness countdown.
const permissionCountdownCapture = "Dangerous rm operation on possibly-empty variable path: $S/$m in `rm -rf $S/$m` (rewrite it as \"${S:?}\"/\"${m:?}\" or use a literal path)\n" +
	"⚠ Claude Code will automatically block this request in 1:54, to avoid holding up an unattended session\n" +
	"\n" +
	"Do you want to proceed?\n" +
	"❯ 1. Yes\n" +
	"  2. No\n"

// permissionNoCountdownCapture is the same prompt without the countdown line.
const permissionNoCountdownCapture = "Dangerous rm operation on possibly-empty variable path: $S/$m in `rm -rf $S/$m` (rewrite it as \"${S:?}\"/\"${m:?}\" or use a literal path)\n" +
	"\n" +
	"Do you want to proceed?\n" +
	"❯ 1. Yes\n" +
	"  2. No\n"

// TestDialogFromTailPermission proves a tail with the permission line is the
// permission kind, whatever its countdown, options or trust words, and keeps
// its text. Reversible stays false.
func TestDialogFromTailPermission(t *testing.T) {
	tests := []struct {
		name      string
		tail      string
		worktree  string
		wantCount bool
	}{
		{"countdown", permissionCountdownCapture, "", true},
		{"no countdown", permissionNoCountdownCapture, "", false},
		{"numbered options", "Do you want to proceed?\n1. Yes\n2. No\n", "", false},
		{"worktree given", permissionNoCountdownCapture, "/w/T-1", false},
		{"trust words in the tail", "Do you trust the files in /w/T-1?\n" + permissionNoCountdownCapture, "/w/T-1", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := dialogFromTail(tt.tail, tt.worktree)
			if q == nil || q.Kind != "permission" {
				t.Fatalf("dialog = %+v, want kind permission", q)
			}
			if q.Reversible {
				t.Error("Reversible = true, want false")
			}
			if q.Path != "" || q.Worktree != "" {
				t.Errorf("Path/Worktree = %q/%q, want empty for a permission prompt", q.Path, q.Worktree)
			}
			if got := strings.Contains(q.Text, "automatically block this request in"); got != tt.wantCount {
				t.Errorf("Text keeps the countdown = %v, want %v; Text = %q", got, tt.wantCount, q.Text)
			}
			if !strings.Contains(q.Text, "Do you want to proceed?") {
				t.Errorf("Text = %q, want the proceed line kept", q.Text)
			}
		})
	}
}
