package ledger

import "testing"

// TestSetSettingsIfUnchanged: the pairs are stored together when every wanted
// state holds; a value that changed, a setting that appeared and one that went
// each store nothing and come back as they are now; an empty key is an error.
func TestSetSettingsIfUnchanged(t *testing.T) {
	pair := map[string]string{"seat.w.harness": "pi", "seat.w.model": "m"}
	unset := []SettingState{{Key: "seat.w.harness"}, {Key: "seat.w.model"}}
	for _, tc := range []struct {
		name  string
		setup map[string]string
		want  []SettingState
		now   SettingState
	}{
		{"value changed", map[string]string{"seat.w.model": "b"}, []SettingState{{Key: "seat.w.harness"}, {Key: "seat.w.model", Value: "a", Set: true}},
			SettingState{Key: "seat.w.model", Value: "b", Set: true}},
		{"setting appeared", map[string]string{"seat.w.harness": "claude"}, unset, SettingState{Key: "seat.w.harness", Value: "claude", Set: true}},
		{"setting went", nil, []SettingState{{Key: "seat.w.harness", Value: "", Set: true}}, SettingState{Key: "seat.w.harness"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := openTestLedger(t)
			for k, v := range tc.setup {
				if err := l.SetSetting(k, v); err != nil {
					t.Fatal(err)
				}
			}
			now, ok, err := l.SetSettingsIfUnchanged(tc.want, pair)
			if err != nil || ok || now != tc.now {
				t.Fatalf("SetSettingsIfUnchanged = %+v, %v, %v; want %+v, false", now, ok, err, tc.now)
			}
			got, err := l.Settings("seat.w.harness", "seat.w.model")
			if err != nil {
				t.Fatal(err)
			}
			for k, v := range got {
				if tc.setup[k] != v {
					t.Errorf("%s = %q after a refused store; want %q", k, v, tc.setup[k])
				}
			}
		})
	}
	t.Run("unchanged", func(t *testing.T) {
		l := openTestLedger(t)
		if _, ok, err := l.SetSettingsIfUnchanged(unset, pair); err != nil || !ok {
			t.Fatalf("SetSettingsIfUnchanged = %v, %v; want stored", ok, err)
		}
		got, err := l.Settings("seat.w.harness", "seat.w.model")
		if err != nil || got["seat.w.harness"] != "pi" || got["seat.w.model"] != "m" {
			t.Fatalf("settings = %v, %v; want both stored", got, err)
		}
	})
	t.Run("empty key", func(t *testing.T) {
		if _, _, err := openTestLedger(t).SetSettingsIfUnchanged(nil, map[string]string{"": "x"}); err == nil {
			t.Fatal("an empty key was accepted")
		}
	})
}
