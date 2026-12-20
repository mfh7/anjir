package refresher

import (
	"slices"
	"testing"
)

// TestSettingKeysAreTheReadKeys: SettingKeys names the switch, the gate, the
// window and, for each seat, the window and the Claude home readConfig reads.
func TestSettingKeysAreTheReadKeys(t *testing.T) {
	want := []string{"refresh", "refresh.gate", "refresh.window", "refresh.manager.window", "refresh.manager.claude-home", "refresh.architect.window", "refresh.architect.claude-home"}
	if got := SettingKeys(); !slices.Equal(got, want) {
		t.Errorf("SettingKeys = %v, want %v", got, want)
	}
}
