package dialog

import (
	"strings"
	"testing"
)

func TestReadingForSystem(t *testing.T) {
	for _, tc := range []struct {
		goos    string
		windows bool
	}{
		{"windows", true},
		{"darwin", false},
		{"linux", false},
	} {
		t.Run(tc.goos, func(t *testing.T) {
			r := readingForSystem(tc.goos)
			if r.windows != tc.windows {
				t.Fatalf("readingForSystem(%q) = %+v, want windows=%v", tc.goos, r, tc.windows)
			}
			if got := r.isAbs(`C:\w\T-1`); got != tc.windows {
				t.Errorf("isAbs(C:\\w\\T-1) = %v, want %v", got, tc.windows)
			}
			if got := r.isAbs("/w/T-1"); got == tc.windows {
				t.Errorf("isAbs(/w/T-1) = %v, want %v", got, !tc.windows)
			}
			if got := r.clean("C:/w"); tc.windows && got != `C:\w` || !tc.windows && got != "C:/w" {
				t.Errorf("clean(C:/w) = %q, want the %s reading", got, tc.goos)
			}
		})
	}
}

func TestDialogPathUnixReading(t *testing.T) {
	for _, goos := range []string{"darwin", "linux"} {
		r := readingForSystem(goos)
		if got, _, ok := dialogPath("/w/T-1", r); !ok || got != "/w/T-1" {
			t.Errorf("%s: dialogPath(/w/T-1) = %q, %v; want /w/T-1", goos, got, ok)
		}
		if got, _, ok := dialogPath(`C:\w\T-1`, r); ok {
			t.Errorf("%s: dialogPath(C:\\w\\T-1) = %q, true; want no path", goos, got)
		}
	}
}

func TestDialogPathWindowsReading(t *testing.T) {
	r := readingForSystem("windows")
	const (
		wt      = `C:\w\T-1`
		wtSpace = `C:\w\T 1`
		repo    = `C:\src\repo`
	)
	for _, tc := range []struct {
		name     string
		worktree string
		tail     string
		want     bool
	}{
		// The table of TestObserverDialogPathQuoting, with drive paths.
		{"sibling in quotes", wt, `trust "C:\w\T-1 sibling"`, false},
		{"sibling unquoted", wt, `trust C:\w\T-1 sibling`, false},
		{"quoted path with spaces equals worktree", wtSpace, `trust "C:\w\T 1"`, true},
		{"subdirectory", wt, `trust C:\w\T-1\sub`, false},
		{"path with spaces outside", wt, `trust "C:\w\T 2"`, false},
		{"unbalanced opening quote", wt, `trust "C:\w\T-1`, false},
		{"unbalanced trailing quote", wt, `trust C:\w\T-1"`, false},
		{"unbalanced trailing single quote", wt, `trust C:\w\T-1'`, false},
		{"unbalanced trailing backtick", wt, "trust C:\\w\\T-1`", false},
		{"unbalanced quote before path", wt, `trust " C:\w\T-1`, false},
		{"two paths", wt, `trust C:\w\T-1 and C:\w\T-2`, false},
		{"no path", wt, "trust this folder", false},
		{"backticks", wt, "trust `C:\\w\\T-1`", true},
		{"single quotes", wt, `trust 'C:\w\T-1'`, true},
		{"trailing question mark", wt, `trust C:\w\T-1?`, true},
		{"trailing period", wt, `trust C:\w\T-1.`, true},
		{"quoted with trailing period", wt, `trust "C:\w\T-1".`, true},
		{"quoted with trailing question mark", wt, `trust "C:\w\T-1"?`, true},
		{"extra words after closing quote", wt, `trust "C:\w\T-1" now`, false},
		{"path equals worktree", wt, `trust C:\w\T-1`, true},
		// Windows path rules.
		{"forward slash separators", wt, `trust C:/w/T-1`, true},
		{"another drive", wt, `trust D:\w\T-1`, false},
		{"another letter case in a folder", wt, `trust C:\w\t-1`, false},
		{"drive letter case", wt, `trust c:\w\T-1`, true},
		{"slash before drive", wt, `trust /c/w/T-1`, false},
		{"second path with a drive", wt, `trust C:\w\T-1 D:\x`, false},
		{"second path with a slash", wt, `trust C:\w\T-1 /x`, false},
		{"second path with a backslash", wt, `trust C:\w\T-1 \x`, false},
		{"second path with a UNC prefix", wt, `trust C:\w\T-1 \\s\x`, false},
		{"UNC does not match a single leading separator", `\\s\x`, `trust \s\x`, false},
		{"UNC path matches itself", `\\s\x`, `trust \\s\x`, true},
		{"a quoted .. never removes the drive", "C:\\", `trust "C:\.."`, true},
		{"lower drive letter under a prompt cursor", wt, "❯ codex\nDo you trust the files in c:\\w\\T-1?\n", true},
		{"forward slash under a prompt cursor", wt, "❯ codex\nDo you trust the files in C:/w/T-1?\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := fromRunTail(tc.tail, repo, tc.worktree, r)
			if tc.want {
				if q.Kind != "folder-trust" || q.Path != tc.worktree || q.Worktree != tc.worktree || q.Reversible {
					t.Fatalf("fromRunTail() = %+v, want folder-trust for %s", q, tc.worktree)
				}
				return
			}
			if q.Kind != "choice" || q.Path != "" || q.Worktree != "" || q.Reversible {
				t.Fatalf("fromRunTail() = %+v, want a plain choice for tail %q", q, tc.tail)
			}
		})
	}
}

func TestTrustMenuWindowsReading(t *testing.T) {
	r := readingForSystem("windows")
	const (
		repo     = `C:\src\repo`
		worktree = `C:\w\T-1`
	)
	lower := func(s string) string { return strings.Replace(s, `C:`, `c:`, 1) }
	repository := testTrustRepositoryScreen(repo, worktree)
	folder := testTrustFolderScreen(worktree)
	for _, tc := range []struct {
		name     string
		tail     string
		accepted bool
	}{
		{"repository screen", repository, true},
		{"folder screen", folder, true},
		{"repository screen with a lower drive letter", testTrustRepositoryScreen(lower(repo), lower(worktree)), true},
		{"repository screen with a lower worktree drive letter", testTrustRepositoryScreen(repo, lower(worktree)), true},
		{"folder screen with a lower drive letter", testTrustFolderScreen(lower(worktree)), true},
		{"repository screen with another folder case", testTrustRepositoryScreen(repo, `C:\w\t-1`), false},
		{"folder screen with another folder case", testTrustFolderScreen(`C:\w\t-1`), false},
		{"repository screen with another worktree drive", testTrustRepositoryScreen(repo, `D:\w\T-1`), false},
		{"repository screen with another repository drive", testTrustRepositoryScreen(`D:\src\repo`, worktree), false},
		{"folder screen with another drive", testTrustFolderScreen(`D:\w\T-1`), false},
		{"repository screen with slash separators", testTrustRepositoryScreen(`C:/src/repo`, `C:/w/T-1`), false},
		{"folder screen with slash separators", testTrustFolderScreen(`C:/w/T-1`), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := trustMenu(tc.tail, repo, worktree, r)
			if !tc.accepted {
				if q != nil {
					t.Fatalf("trustMenu() = %+v, want nil", q)
				}
				return
			}
			if q == nil || q.Kind != "folder-trust" || q.Path != worktree || q.Worktree != worktree || q.Reversible {
				t.Fatalf("trustMenu() = %+v, want folder-trust for %s", q, worktree)
			}
			if key, ok := TrustKey(q.Text); !ok || key != "down" {
				t.Fatalf("TrustKey() = %q, %v; want down", key, ok)
			}
		})
	}
}
