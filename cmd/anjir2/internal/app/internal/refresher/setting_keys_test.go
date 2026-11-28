package refresher

import (
	"slices"
	"testing"
)

// TestSettingKeysAreTheReadKeys: SettingKeys names the switch, the gate, the
// window and the window of each seat readConfig reads.
func TestSettingKeysAreTheReadKeys(t *testing.T) {
	want := []string{"refresh", "refresh.gate", "refresh.window", "refresh.manager.window", "refresh.architect.window"}
	if got := SettingKeys(); !slices.Equal(got, want) {
		t.Errorf("SettingKeys = %v, want %v", got, want)
	}
}
