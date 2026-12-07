package layout

import (
	"slices"
	"strings"
	"testing"
)

// TestLayoutProviderDisplay: a provider's display name heads its block in
// place of the lane, for a command provider and for a built-in lane alike;
// without one the built-in name or the lane stays. The narrow forms cut a long
// display name at narrowName, as they cut a long account name.
func TestLayoutProviderDisplay(t *testing.T) {
	lines := mockupLines()
	for i := range lines {
		switch lines[i].Lane {
		case "sample":
			lines[i].Display = "Qwen"
		case "zai":
			lines[i].Display = "Z.ai"
		}
	}
	heads := map[int][]string{
		120: {"Qwen  updated 14:08:26  ok", "Z.ai - Lite  updated 14:08:26  ok", "Claude a - Max 5x  updated 14:08:26  ok", "Kenari - Studio  updated 14:08:26  ok"},
		64:  {"Qwen  updated 14:08  ●", "Z.ai - Lite  updated 14:08  ●", "Claude a - Max 5x  updated 14:08  ●", "Kenari - Studio  updated 14:08  ●"},
		56:  {"Qwen      ●  5h   25% · 1wk  50%  cmd", "Z.ai      ●  5h    0% · 1wk 100%  api", "Claude a  ●  5h    8% · 1wk  30%  api", "Kenari    ●  1mo   8% · 1wk   1%  api"},
	}
	for _, width := range []int{120, 64, 56} {
		got := strings.Split(Frame(Input{Lines: lines, Width: width, Updated: now, Now: now}), "\n")
		for _, want := range heads[width] {
			if !slices.Contains(got, want) {
				t.Errorf("width %d: no whole line %q:\n%s", width, want, strings.Join(got, "\n"))
			}
		}
		for _, gone := range []string{"sample", "GLM"} {
			if slices.ContainsFunc(got, func(line string) bool { return strings.Contains(line, gone) }) {
				t.Errorf("width %d: a line still has %q:\n%s", width, gone, strings.Join(got, "\n"))
			}
		}
	}
	plain := strings.Split(Frame(Input{Lines: mockupLines(), Width: 120, Updated: now, Now: now}), "\n")
	if !slices.Contains(plain, "sample  updated 14:08:26  ok") || !slices.Contains(plain, "GLM - Lite  updated 14:08:26  ok") {
		t.Errorf("without display names the frame lacks the lane or built-in name:\n%s", strings.Join(plain, "\n"))
	}

	long := strings.Repeat("Q", maxTestDisplay)
	for i := range lines {
		if lines[i].Lane == "sample" {
			lines[i].Display = long
		}
	}
	whole := long + "  updated 14:08:26  ok"
	cut := strings.Repeat("Q", narrowName-1) + "…"
	for _, width := range []int{120, 64, 56} {
		frame := Frame(Input{Lines: lines, Width: width, Updated: now, Now: now})
		row := strings.Split(frame, "\n")
		if width == 120 {
			if !slices.Contains(row, whole) {
				t.Errorf("width 120: no whole line %q:\n%s", whole, frame)
			}
			continue
		}
		if !slices.ContainsFunc(row, func(line string) bool { return strings.HasPrefix(line, cut+" ") }) {
			t.Errorf("width %d: the provider name is not cut to %q:\n%s", width, cut, frame)
		}
		if strings.Contains(frame, strings.Repeat("Q", narrowName)) {
			t.Errorf("width %d: a 40-rune display name shows whole:\n%s", width, frame)
		}
	}
}

// maxTestDisplay is the longest display name a provider table keeps, as
// provtable's maxDisplay.
const maxTestDisplay = 40
