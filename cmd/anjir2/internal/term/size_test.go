package term

import (
	"os"
	"testing"
)

// TestSizeFallbacks: a pipe is not a terminal, so the size comes from COLUMNS
// and LINES, then from 80 by 24; a bad value falls back too.
func TestSizeFallbacks(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	env := func(m map[string]string) func(string) (string, bool) {
		return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
	}
	if got, h := sizeFrom(r, env(map[string]string{"COLUMNS": "100", "LINES": "30"})); got != 100 || h != 30 {
		t.Errorf("COLUMNS/LINES: %dx%d, want 100x30", got, h)
	}
	if got, h := sizeFrom(r, env(map[string]string{})); got != 80 || h != 24 {
		t.Errorf("no environment: %dx%d, want 80x24", got, h)
	}
	if got, h := sizeFrom(nil, env(map[string]string{"COLUMNS": "abc", "LINES": "0"})); got != 80 || h != 24 {
		t.Errorf("bad values: %dx%d, want 80x24", got, h)
	}
	if got, _ := sizeFrom(nil, env(map[string]string{"COLUMNS": "1"})); got != 1 {
		t.Errorf("COLUMNS=1: width %d, want 1", got)
	}
}

// TestColorOnHonorsNoColor: NO_COLOR, when set to a non-empty value, turns
// colors off; unset or empty leaves them on.
func TestColorOnHonorsNoColor(t *testing.T) {
	env := func(m map[string]string) func(string) (string, bool) {
		return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
	}
	if ColorOn(env(map[string]string{"NO_COLOR": "1"})) {
		t.Error("NO_COLOR=1: colors on")
	}
	if !ColorOn(env(map[string]string{})) {
		t.Error("NO_COLOR unset: colors off")
	}
	if !ColorOn(env(map[string]string{"NO_COLOR": ""})) {
		t.Error("NO_COLOR empty: colors off")
	}
}
