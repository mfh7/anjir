package proccheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/cmdline"
	"github.com/mfh7/anjir/v2/internal/proc"
)

// TestSameDirRelativePath proves sameDir of a relative path and its absolute
// form is true.
func TestSameDirRelativePath(t *testing.T) {
	base := t.TempDir()
	t.Chdir(base)
	if err := os.Mkdir("sub", 0o755); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(base, "sub")
	if !sameDir("sub", abs) {
		t.Fatalf("sameDir(%q, %q) = false, want true", "sub", abs)
	}
}

// TestRepoArgsEdges proves a --repo at the very start of the remaining text and
// an empty value followed by " --flag" are both parsed exactly.
func TestRepoArgsEdges(t *testing.T) {
	if got := repoArgs(" --repo /a"); len(got) != 1 || got[0] != "/a" {
		t.Fatalf("repoArgs at the start of the text = %v, want [/a]", got)
	}
	if got := repoArgs("anjir2 watchdog --repo  --dry-run"); len(got) != 1 || got[0] != "" {
		t.Fatalf("repoArgs with an empty value before --dry-run = %v, want one empty value", got)
	}
	if got := repoArgs("anjir2 watchdog --repo /a --dry-run"); len(got) != 1 || got[0] != "/a" {
		t.Fatalf("repoArgs with a value before --dry-run = %v, want [/a]", got)
	}
}

// TestCutExactLength proves a string of exactly n bytes is returned whole and
// one byte longer is cut to n.
func TestCutExactLength(t *testing.T) {
	s := strings.Repeat("a", 10)
	if got := Cut(s, 10); got != s {
		t.Fatalf("Cut of exactly n = %q, want the whole string", got)
	}
	if got := Cut(s+"b", 10); got != s {
		t.Fatalf("Cut of n+1 = %q, want the first n bytes", got)
	}
}

// TestCheckWatchdogProcWindows checks the watchdog identity check with the
// Windows reading: a quoted program path and a quoted --repo folder with a
// space are accepted in both --repo forms, near misses and two --repo words
// are refused, and the Unix reading of the same quoted line refuses it.
func TestCheckWatchdogProcWindows(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "repo dir")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "other dir")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	quoted := `"C:\Program Files\x\anjir2.exe" watchdog --repo "` + repo + `"`
	cases := []struct {
		name    string
		command string
		reading cmdline.Reading
		wantErr bool
	}{
		{"quoted program and repo, space form", quoted, cmdline.Windows, false},
		{"quoted program and repo, equals form", `"C:\Program Files\x\anjir2.exe" watchdog --repo="` + repo + `"`, cmdline.Windows, false},
		{"plain program, equals form", `anjir2.exe watchdog --repo="` + repo + `"`, cmdline.Windows, false},
		{"upper case program", `ANJIR2.EXE watchdog --repo "` + repo + `"`, cmdline.Windows, false},
		{"unix reading of quoted program", quoted, cmdline.Unix, true},
		{"near name", `"C:\Program Files\x\anjir2-old.exe" watchdog --repo "` + repo + `"`, cmdline.Windows, true},
		{"contained name", `C:\x\notanjir2.exe watchdog --repo "` + repo + `"`, cmdline.Windows, true},
		{"command word not second", `anjir2.exe -x watchdog --repo "` + repo + `"`, cmdline.Windows, true},
		{"two --repo, both forms", `anjir2.exe watchdog --repo "` + repo + `" --repo="` + other + `"`, cmdline.Windows, true},
		{"no --repo", `anjir2.exe watchdog`, cmdline.Windows, true},
		{"--repo with no following word", `anjir2.exe watchdog --repo`, cmdline.Windows, true},
		{"relative --repo", `anjir2.exe watchdog --repo relative`, cmdline.Windows, true},
		{"other repo", `anjir2.exe watchdog --repo "` + other + `"`, cmdline.Windows, true},
		{"unterminated quote", `anjir2.exe watchdog --repo "` + repo, cmdline.Windows, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			procs := []proc.Proc{{PID: 1234, Elapsed: time.Minute, Command: tc.command}}
			err := checkWatchdogProc(procs, 1234, repo, now, now, tc.reading)
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), "not signalled") {
					t.Fatalf("err = %v, want a refusal ending in not signalled", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("err = %v, want accepted", err)
			}
		})
	}
}
