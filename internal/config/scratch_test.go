package config_test

import (
	"strings"
	"testing"
)

// TestLoadStoppedScratchDays: 7 days when the key is absent, 0, 2 and 1000 are
// accepted, and anything outside 0 to 1000 is refused with the key's message.
func TestLoadStoppedScratchDays(t *testing.T) {
	p, err := loadStall(t, "")
	if err != nil || p.StoppedScratchDays != 7 {
		t.Fatalf("absent key: StoppedScratchDays = %d, %v; want 7", p.StoppedScratchDays, err)
	}
	for _, tc := range []struct {
		line string
		want int
	}{
		{"stopped_scratch_days = 0\n", 0},
		{"stopped_scratch_days = 2\n", 2},
		{"stopped_scratch_days = 1000\n", 1000},
	} {
		p, err := loadStall(t, tc.line)
		if err != nil || p.StoppedScratchDays != tc.want {
			t.Errorf("%q: StoppedScratchDays = %d, %v; want %d", tc.line, p.StoppedScratchDays, err, tc.want)
		}
	}
	for _, bad := range []struct {
		line string
		got  string
	}{
		{"stopped_scratch_days = -1\n", "-1"},
		{"stopped_scratch_days = 1001\n", "1001"},
	} {
		_, err := loadStall(t, bad.line)
		if err == nil {
			t.Errorf("%q: Load accepted the value", bad.line)
			continue
		}
		want := "stopped_scratch_days must be between 0 and 1000, got " + bad.got
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %q lacks %q", bad.line, err, want)
		}
	}
}

// TestLoadMaxScratchGB: 20 GiB when the key is absent, 0, 1 and 1000 are
// accepted, and anything outside 0 to 1000 is refused with the key's message.
func TestLoadMaxScratchGB(t *testing.T) {
	p, err := loadStall(t, "")
	if err != nil || p.MaxScratchGB != 20 {
		t.Fatalf("absent key: MaxScratchGB = %d, %v; want 20", p.MaxScratchGB, err)
	}
	for _, tc := range []struct {
		line string
		want int
	}{
		{"max_scratch_gb = 0\n", 0},
		{"max_scratch_gb = 1\n", 1},
		{"max_scratch_gb = 1000\n", 1000},
	} {
		p, err := loadStall(t, tc.line)
		if err != nil || p.MaxScratchGB != tc.want {
			t.Errorf("%q: MaxScratchGB = %d, %v; want %d", tc.line, p.MaxScratchGB, err, tc.want)
		}
	}
	for _, bad := range []struct {
		line string
		got  string
	}{
		{"max_scratch_gb = -1\n", "-1"},
		{"max_scratch_gb = 1001\n", "1001"},
	} {
		_, err := loadStall(t, bad.line)
		if err == nil {
			t.Errorf("%q: Load accepted the value", bad.line)
			continue
		}
		want := "max_scratch_gb must be between 0 and 1000, got " + bad.got
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %q lacks %q", bad.line, err, want)
		}
	}
}
