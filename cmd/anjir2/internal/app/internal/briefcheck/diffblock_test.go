package briefcheck

import "testing"

// TestDiffBlock: the first block that opens with exactly "```diff" is
// returned up to its closing fence, each line ending in a newline; a brief
// with none, or with one never closed, has none.
func TestDiffBlock(t *testing.T) {
	for _, tc := range []struct {
		name, text, want string
		ok               bool
	}{
		{"first block", "a\n```diff\n+x\n -y\n```\n```diff\n+second\n```\n", "+x\n -y\n", true},
		{"other fences first", "```\nnot it\n```\n```go\nx\n```\n```diff\n+z\n```", "+z\n", true},
		{"indented opener is not one", "  ```diff\n+x\n```\n", "", false},
		{"none", "## Design\n\nno block\n", "", false},
		{"never closed", "```diff\n+x\n", "", false},
	} {
		got, ok := DiffBlock([]byte(tc.text))
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: DiffBlock = %q, %v; want %q, %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}
