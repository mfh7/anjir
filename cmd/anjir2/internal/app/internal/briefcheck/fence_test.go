package briefcheck

import "testing"

// TestFenceStep: a block opened with an empty or go info string closes on an
// indented close. A diff or patch block closes only on a diff close: three or
// more backticks at column 0 followed by nothing but spaces, tabs or a CR. A
// suffixed column-0 line, a space close and an indented close stay content in
// such a block, and an unclosed block runs to EOF.
func TestFenceStep(t *testing.T) {
	for _, opener := range []string{"```", "```go"} {
		t.Run("stripped "+opener, func(t *testing.T) {
			for _, close := range []string{"```", " ```", "  ```"} {
				var f fence
				if !f.step(opener) || !f.open {
					t.Fatalf("step(%q) = true, open; got open=%v", opener, f.open)
				}
				if f.step("inside") || !f.open {
					t.Fatalf("step(inside) closed the %q block", opener)
				}
				if !f.step(close) || f.open {
					t.Errorf("step(%q) after %q: open=%v, want close", close, opener, f.open)
				}
			}
		})
	}

	for _, opener := range []string{"```diff", "```patch"} {
		t.Run("diff rule "+opener, func(t *testing.T) {
			for _, tc := range []struct {
				name, close string
				closes      bool
			}{
				{"three backticks", "```", true},
				{"trailing space", "``` ", true},
				{"trailing tab", "```\t", true},
				{"trailing CR", "```\r", true},
				{"four backticks", "````", true},
				{"suffixed column 0", "```go", false},
				{"space close", " ```", false},
				{"indented close", "  ```", false},
			} {
				t.Run(tc.name, func(t *testing.T) {
					var f fence
					if !f.step(opener) || !f.diff {
						t.Fatalf("after opener %q: open=%v diff=%v, want both true", opener, f.open, f.diff)
					}
					if got := f.step(tc.close); got != tc.closes {
						t.Errorf("step(%q) = %v, want %v", tc.close, got, tc.closes)
					}
					if f.open == tc.closes {
						t.Errorf("open after %q = %v, want %v", tc.close, f.open, !tc.closes)
					}
				})
			}
		})
	}

	t.Run("unclosed diff block stays open", func(t *testing.T) {
		var f fence
		if !f.step("```diff") {
			t.Fatal("step on opener diff = false, want true")
		}
		for _, line := range []string{"+line", " ```", "  ```", "```go"} {
			if f.step(line) || !f.open {
				t.Errorf("after %q: open=%v, want still open in the diff block", line, f.open)
			}
		}
	})

	t.Run("opener diff --stat is diff", func(t *testing.T) {
		var f fence
		if !f.step("```diff --stat") || !f.diff {
			t.Errorf("after opener diff --stat: open=%v diff=%v, want both true", f.open, f.diff)
		}
		if f.step(" ```") || !f.open {
			t.Error("a space close ended a diff --stat block")
		}
	})

	t.Run("prose with backticks opens nothing", func(t *testing.T) {
		var f fence
		if f.step("a ```b``` line") || f.open {
			t.Errorf("prose line with backticks: open=%v, want false", f.open)
		}
	})
}
