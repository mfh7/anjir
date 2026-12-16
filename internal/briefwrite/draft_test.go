package briefwrite

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
	"testing"
)

// hexSum is the lowercase hex sha256 of body, computed here rather than with
// the package's helper, so the tests trust their own sum.
func hexSum(body []byte) string {
	h := sha256.Sum256(body)
	return hex.EncodeToString(h[:])
}

func TestDraftReturnsBytes(t *testing.T) {
	dir := t.TempDir()
	const body = "a new brief\n"
	path := writeInputFile(t, dir, "brief.md", body)

	t.Run("new mode", func(t *testing.T) {
		draft, err := Draft(path, false, "")
		if err != nil {
			t.Fatalf("Draft returned error: %v", err)
		}
		if string(draft) != body {
			t.Fatalf("Draft = %q, want %q", draft, body)
		}
	})

	t.Run("new mode ignores the sha", func(t *testing.T) {
		draft, err := Draft(path, false, hexSum([]byte(body)))
		if err != nil {
			t.Fatalf("Draft returned error: %v", err)
		}
		if string(draft) != body {
			t.Fatalf("Draft = %q, want %q", draft, body)
		}
	})

	t.Run("symlink", func(t *testing.T) {
		symlink(t, dir, "link.md", "brief.md")
		draft, err := Draft(filepath.Join(dir, "link.md"), false, "")
		if err != nil {
			t.Fatalf("Draft returned error: %v", err)
		}
		if string(draft) != body {
			t.Fatalf("Draft = %q, want the target's %q", draft, body)
		}
	})
}

func TestDraftRefusesMissing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "draft.md")
	_, err := Draft(path, false, "")
	wantsErr(t, err, "brief write: the brief-writer reported but wrote no draft at "+path)
}

func TestDraftRefusesNonRegular(t *testing.T) {
	dir := t.TempDir()
	_, err := Draft(dir, false, "")
	wantsErr(t, err, "brief write: the draft "+dir+" is not a regular file")
}

// TestDraftReportsReadError uses a path with a NUL byte, which the OS refuses
// before any file is looked at. The os text differs by platform, so only the
// prefix is pinned.
func TestDraftReportsReadError(t *testing.T) {
	const path = "a\x00b"
	_, err := Draft(path, false, "")
	wantsReadErrPrefix(t, err, "brief write: read the draft "+path+": ")
}

func TestDraftRefusesEmpty(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name string
		body string
	}{
		{"zero bytes", ""},
		{"only whitespace", " \n\t\r\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := writeInputFile(t, dir, "draft.md", tc.body)
			_, err := Draft(path, false, "")
			wantsErr(t, err, "brief write: the draft is empty")
		})
	}
}

func TestDraftCapEdge(t *testing.T) {
	dir := t.TempDir()
	atCap := strings.Repeat("a", MaxBytes)
	draft, err := Draft(writeInputFile(t, dir, "cap.md", atCap), false, "")
	if err != nil {
		t.Fatalf("Draft returned error at the cap: %v", err)
	}
	if string(draft) != atCap {
		t.Fatalf("Draft returned %d bytes, want all %d", len(draft), MaxBytes)
	}

	over := writeInputFile(t, dir, "over.md", strings.Repeat("a", MaxBytes+1))
	_, err = Draft(over, false, "")
	wantsErr(t, err, "brief write: the draft is over 128 KiB (131072 bytes)")
}

func TestDraftRefusesUnchangedFix(t *testing.T) {
	dir := t.TempDir()
	const body = "a fixed brief\n"
	path := writeInputFile(t, dir, "draft.md", body)

	_, err := Draft(path, true, hexSum([]byte(body)))
	wantsErr(t, err, "brief write: the fixed brief is unchanged from its input brief (same sha256)")

	tests := []struct {
		name     string
		inputSHA string
	}{
		{"another sum", hexSum([]byte("the input brief\n"))},
		{"the same digest in uppercase hex", strings.ToUpper(hexSum([]byte(body)))},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			draft, err := Draft(path, true, tc.inputSHA)
			if err != nil {
				t.Fatalf("Draft returned error: %v", err)
			}
			if string(draft) != body {
				t.Fatalf("Draft = %q, want %q", draft, body)
			}
		})
	}
}

// TestDraftRefusalOrder pins that the cap is checked before the empty check and
// the empty check before the unchanged one.
func TestDraftRefusalOrder(t *testing.T) {
	dir := t.TempDir()

	spaces := writeInputFile(t, dir, "spaces.md", strings.Repeat(" ", MaxBytes+1))
	_, err := Draft(spaces, false, "")
	wantsErr(t, err, "brief write: the draft is over 128 KiB (131072 bytes)")

	empty := writeInputFile(t, dir, "empty.md", "")
	_, err = Draft(empty, true, hexSum(nil))
	wantsErr(t, err, "brief write: the draft is empty")
}

func TestFileSHA256MatchesBytes(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name string
		body []byte
	}{
		{"a short brief", []byte("a brief\n")},
		{"a brief at the cap", []byte(strings.Repeat("a", MaxBytes))},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := writeInputFile(t, dir, "brief.md", string(tc.body))
			got, err := FileSHA256(path)
			if err != nil {
				t.Fatalf("FileSHA256 returned error: %v", err)
			}
			if want := hexSum(tc.body); got != want {
				t.Fatalf("FileSHA256 = %q, want %q", got, want)
			}
		})
	}
}

func TestFileSHA256Refusals(t *testing.T) {
	dir := t.TempDir()

	missing := filepath.Join(dir, "missing.md")
	_, err := FileSHA256(missing)
	wantsErr(t, err, "brief write: the input file "+missing+" does not exist")

	_, err = FileSHA256(dir)
	wantsErr(t, err, "brief write: the input file "+dir+" is not a regular file")

	over := writeInputFile(t, dir, "over.md", strings.Repeat("a", MaxBytes+1))
	_, err = FileSHA256(over)
	wantsErr(t, err, "brief write: the input file "+over+" is over 128 KiB (131072 bytes)")
}
