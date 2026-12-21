package seathold

import (
	"errors"
	"testing"
)

// homeSettings answers Setting from a map; a key set in errKey fails the read.
// (The package's other test file owns mapSettings, a plain map Settings.)
type homeSettings struct {
	values map[string]string
	errKey string
}

func (m homeSettings) Setting(key string) (string, bool, error) {
	if key == m.errKey {
		return "", false, errors.New("ledger read failed for " + key)
	}
	v, ok := m.values[key]
	return v, ok, nil
}

func TestClaudeHomeKeyShape(t *testing.T) {
	if got, want := ClaudeHomeKey("manager"), "refresh.manager.claude-home"; got != want {
		t.Errorf("ClaudeHomeKey(manager) = %q, want %q", got, want)
	}
	if got, want := ClaudeHomeKey("architect"), "refresh.architect.claude-home"; got != want {
		t.Errorf("ClaudeHomeKey(architect) = %q, want %q", got, want)
	}
}

func TestClaudeHomeResolution(t *testing.T) {
	tests := []struct {
		name       string
		seatHome   string // "" with set: present and empty; use present to tell
		present    bool   // refresh.manager.claude-home is in the settings
		claudeHome string // "" with set: present and empty
		cpPresent  bool   // claude.home is in the settings
		want       string
	}{
		{"seat absolute wins over claude.home", "/mh", true, "/h", true, "/mh"},
		{"seat absolute wins with no claude.home", "/mh", true, "", false, "/mh"},
		{"seat absolute wins over relative claude.home", "/mh", true, "rel-home", true, "/mh"},
		{"relative seat home falls to claude.home", "mh", true, "/h", true, "/h"},
		{"empty seat home falls to claude.home", "", true, "/h", true, "/h"},
		{"unset seat home falls to claude.home", "", false, "/h", true, "/h"},
		{"relative seat home, empty claude.home, default", "mh", true, "", true, "/d"},
		{"relative seat home, unset claude.home, default", "mh", true, "", false, "/d"},
		{"empty seat home, unset claude.home, default", "", true, "", false, "/d"},
		{"unset seat home, unset claude.home, default", "", false, "", false, "/d"},
		{"unset seat home, empty claude.home, default", "", false, "", true, "/d"},
		{"unset seat home, relative claude.home, default", "", false, "rel-home", true, "/d"},
		{"empty seat home, relative claude.home, default", "", true, "rel-home", true, "/d"},
		{"relative seat home, relative claude.home, default", "mh", true, "rel-home", true, "/d"},
		{"root as seat home is absolute", "/", true, "/h", true, "/"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			values := map[string]string{}
			if tc.present {
				values[ClaudeHomeKey("manager")] = tc.seatHome
			}
			if tc.cpPresent {
				values[claudeHomeSetting] = tc.claudeHome
			}
			s := homeSettings{values: values}
			fallback, err := ClaudeHomeFallback(s, "/d")
			if err != nil {
				t.Fatalf("ClaudeHomeFallback: %v", err)
			}
			got, err := ClaudeHome(s, "manager", fallback)
			if err != nil {
				t.Fatalf("ClaudeHome: %v", err)
			}
			if got != tc.want {
				t.Errorf("ClaudeHome = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestClaudeHomeErrorsPropagate(t *testing.T) {
	seatKey := ClaudeHomeKey("manager")
	if _, err := ClaudeHome(homeSettings{values: map[string]string{}, errKey: seatKey}, "manager", "/d"); err == nil {
		t.Errorf("ClaudeHome with a failing %q read = nil error, want the read error unchanged", seatKey)
	} else if err.Error() != "ledger read failed for "+seatKey {
		t.Errorf("ClaudeHome error = %q, want the unchanged read error for %q", err, seatKey)
	}
	if _, err := ClaudeHomeFallback(homeSettings{values: map[string]string{}, errKey: claudeHomeSetting}, "/d"); err == nil {
		t.Errorf("ClaudeHomeFallback with a failing %q read = nil error, want the read error unchanged", claudeHomeSetting)
	} else if err.Error() != "ledger read failed for "+claudeHomeSetting {
		t.Errorf("ClaudeHomeFallback error = %q, want the unchanged read error for %q", err, claudeHomeSetting)
	}
}
