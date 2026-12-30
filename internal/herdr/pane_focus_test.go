package herdr

import (
	"context"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestPaneStateFocused: the focused field of `pane get` is read; a reply
// without it is not focused.
func TestPaneStateFocused(t *testing.T) {
	tests := []struct {
		name  string
		reply string
		want  bool
	}{
		{"focused", `{"result":{"pane":{"pane_id":"p1","agent_status":"idle","focused":true}}}`, true},
		{"not focused", `{"result":{"pane":{"pane_id":"p1","agent_status":"idle","focused":false}}}`, false},
		{"field missing", `{"result":{"pane":{"pane_id":"p1","agent_status":"idle"}}}`, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			testenv.Home(t, t.TempDir())
			t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
			got, err := New(&paneStateRunner{out: tc.reply}).PaneState(context.Background(), "p1")
			if err != nil {
				t.Fatalf("PaneState: %v", err)
			}
			if got.Focused != tc.want {
				t.Errorf("Focused = %v, want %v", got.Focused, tc.want)
			}
		})
	}
}
