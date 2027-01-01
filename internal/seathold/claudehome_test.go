package seathold

import (
	"errors"
	"path/filepath"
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
	home := func(p string) string {
		h, err := filepath.Abs(p)
		if err != nil {
			t.Fatalf("filepath.Abs(%q): %v", p, err)
		}
		return h
	}
	tests := []struct {
		name       string
		seatHome   string // "" with set: present and empty; use present to tell
		present    bool   // refresh.manager.claude-home is in the settings
		claudeHome string // "" with set: present and empty
		cpPresent  bool   // claude.home is in the settings
		want       string
	}{
		{"seat absolute wins over claude.home", home("/mh"), true, home("/h"), true, home("/mh")},
		{"seat absolute wins with no claude.home", home("/mh"), true, "", false, home("/mh")},
		{"seat absolute wins over relative claude.home", home("/mh"), true, "rel-home", true, home("/mh")},
		{"relative seat home falls to claude.home", "mh", true, home("/h"), true, home("/h")},
		{"empty seat home falls to claude.home", "", true, home("/h"), true, home("/h")},
		{"unset seat home falls to claude.home", "", false, home("/h"), true, home("/h")},
		{"relative seat home, empty claude.home, default", "mh", true, "", true, home("/d")},
		{"relative seat home, unset claude.home, default", "mh", true, "", false, home("/d")},
		{"empty seat home, unset claude.home, default", "", true, "", false, home("/d")},
		{"unset seat home, unset claude.home, default", "", false, "", false, home("/d")},
		{"unset seat home, empty claude.home, default", "", false, "", true, home("/d")},
		{"unset seat home, relative claude.home, default", "", false, "rel-home", true, home("/d")},
		{"empty seat home, relative claude.home, default", "", true, "rel-home", true, home("/d")},
		{"relative seat home, relative claude.home, default", "mh", true, "rel-home", true, home("/d")},
		{"root as seat home is absolute", home("/"), true, home("/h"), true, home("/")},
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
			fallback, err := ClaudeHomeFallback(s, home("/d"))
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
