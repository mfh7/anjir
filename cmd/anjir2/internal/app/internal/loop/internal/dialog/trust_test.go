package dialog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testAbsPath returns parts joined under an absolute root of the running
// system, so a test path stays absolute on Unix and Windows alike.
func testAbsPath(parts ...string) string {
	root := string(filepath.Separator)
	if v := filepath.VolumeName(os.TempDir()); v != "" {
		root = v + string(filepath.Separator)
	}
	return filepath.Join(append([]string{root}, parts...)...)
}

// testTrustRepositoryScreen is the screen of Claude Code 2.1.356 in a linked
// worktree, below the shell line that launched it.
func testTrustRepositoryScreen(repo, worktree string) string {
	return fmt.Sprintf(`$ CLAUDE_CONFIG_DIR=/home/u/.claude claude --settings '/home/u/s.json'

────────────────────
 Trust this repository?

 %s
 Opened from %s

 Files here can run code without asking. Learn more: https://code.claude.com/docs/en/permissions

 ❯ No, exit
   Yes, I trust this repository

 enter to confirm · esc to cancel
`, repo, worktree)
}

// testTrustFolderScreen is the folder trust screen for one worktree.
func testTrustFolderScreen(worktree string) string {
	return fmt.Sprintf(`$ CLAUDE_CONFIG_DIR=/home/u/.claude claude --settings '/home/u/s.json'

────────────────────
 Trust this folder?

 %s

 Files here can run code without asking. Learn more: https://code.claude.com/docs/en/permissions

 ❯ No, exit
   Yes, I trust this folder

 enter to confirm · esc to cancel
`, worktree)
}

func TestTrustMenu(t *testing.T) {
	repo := testAbsPath("src", "repo")
	worktree := testAbsPath("w", "T-1")
	screen := testTrustRepositoryScreen(repo, worktree)
	folder := testTrustFolderScreen(worktree)
	onYes := strings.NewReplacer("❯ No, exit\n  ", "  No, exit\n ❯").Replace(screen)
	for _, tc := range []struct {
		name, tail, repo, worktree string
		key                        string // "" wants no question
	}{
		{"repository, cursor on no", screen, repo, worktree, "down"},
		{"repository, cursor on yes", onYes, repo, worktree, "Enter"},
		{"folder, cursor on no", folder, repo, worktree, "down"},
		{"another repository", screen, testAbsPath("src", "other"), worktree, ""},
		{"another worktree", screen, repo, testAbsPath("w", "T-2"), ""},
		{"a parent of the repository", strings.Replace(screen, repo, testAbsPath("src"), 1), repo, worktree, ""},
		{"the main checkout alone", strings.Replace(folder, worktree, repo, 1), repo, worktree, ""},
		{"no repository known", screen, "", worktree, ""},
		{"no worktree known", screen, repo, "", ""},
		{"a wrapped path", strings.Replace(screen, worktree, testAbsPath("w")+string(filepath.Separator)+"\nT-1", 1), repo, worktree, ""},
		{"an extra option", strings.Replace(screen, " enter to", "   Yes, and my home\n enter to", 1), repo, worktree, ""},
		{"options swapped", strings.Replace(screen, " ❯ No, exit\n   Yes, I trust this repository", " ❯ Yes, I trust this repository\n   No, exit", 1), repo, worktree, ""},
		{"text after the screen", screen + "$ ls\n", repo, worktree, ""},
		{"text after the folder screen", folder + "$ ls\n", repo, worktree, ""},
		{"no cursor", strings.Replace(folder, "❯", " ", 1), repo, worktree, ""},
		{"another footer", strings.Replace(folder, "enter to confirm", "press y", 1), repo, worktree, ""},
		{"a footer with 400 more characters", strings.Replace(screen, "esc to cancel", "esc to cancel "+strings.Repeat("x", 400), 1), repo, worktree, "down"},
		{"a footer with only the required words", strings.Replace(screen, "enter to confirm · esc to cancel", "enter to confirm", 1), repo, worktree, "down"},
		{"a footer with a short suffix", strings.Replace(screen, "enter to confirm · esc to cancel", "enter to confirm · press y", 1), repo, worktree, "down"},
		{"a yes option padded with unicode spaces", strings.Replace(screen, "Yes, I trust this repository", "Yes, I trust this repository"+strings.Repeat("\u00a0", 500), 1), repo, worktree, "down"},
		{"a yes option led by unicode spaces", strings.Replace(screen, "Yes, I trust this repository", strings.Repeat("\u00a0", 500)+"Yes, I trust this repository", 1), repo, worktree, "down"},
		{"unicode spaces between the cursor and the yes", strings.Replace(onYes, "❯ Yes", "❯"+strings.Repeat("\u00a0", 500)+"Yes", 1), repo, worktree, "Enter"},
		{"unicode spaces between the cursor and the no", strings.Replace(screen, "❯ No", "❯"+strings.Repeat("\u00a0", 500)+"No", 1), repo, worktree, "down"},
		{"the worktree path with a trailing space", strings.Replace(screen, " "+worktree+"\n", " "+worktree+" \n", 1), repo, worktree, ""},
		{"the no label changed to cancel", strings.Replace(folder, "No, exit", "Cancel", 1), repo, worktree, ""},
		{"a yes label with 400 more characters", strings.Replace(screen, "Yes, I trust this repository", "Yes, I trust this repository "+strings.Repeat("x", 400), 1), repo, worktree, ""},
		{"the explanation replaced by another option", strings.Replace(screen, " Files here can run code without asking. Learn more: https://code.claude.com/docs/en/permissions", " Open another folder", 1), repo, worktree, ""},
		{"a repository screen with the folder yes label", strings.Replace(screen, "Yes, I trust this repository", "Yes, I trust this folder", 1), repo, worktree, ""},
		{"a folder screen with the repository yes label", strings.Replace(folder, "Yes, I trust this folder", "Yes, I trust this repository", 1), repo, worktree, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := TrustMenu(tc.tail, tc.repo, tc.worktree)
			if tc.key == "" {
				if q != nil {
					t.Fatalf("TrustMenu() = %+v, want nil", q)
				}
				if q := FromRunTail(tc.tail, tc.repo, tc.worktree); q == nil || q.Kind != "choice" || q.Path != "" || q.Worktree != "" {
					t.Fatalf("FromRunTail() = %+v, want a plain choice", q)
				}
				return
			}
			if q == nil || q.Kind != "folder-trust" || q.Path != tc.worktree || q.Worktree != tc.worktree || q.Reversible {
				t.Fatalf("TrustMenu() = %+v, want the folder-trust question of %s", q, tc.worktree)
			}
			if key, ok := TrustKey(q.Text); !ok || key != tc.key {
				t.Fatalf("TrustKey() = %q, %v; want %q", key, ok, tc.key)
			}
		})
	}
}

// TestFromRunTailOtherTrustScreens: a trust screen this code does not know is a
// folder-trust question, which gets Enter, only when no cursor stands on
// something other than a yes.
func TestFromRunTailOtherTrustScreens(t *testing.T) {
	repo := testAbsPath("src", "repo")
	worktree := testAbsPath("w", "T-1")
	ask := "Do you trust the files in this folder?\n " + worktree + "\n"
	long := "\n" + strings.Repeat("x", 500) + "\n"
	for _, tc := range []struct{ name, tail, kind string }{
		{"no menu", ask, "folder-trust"},
		{"cursor on a yes", ask + " ❯ Yes, proceed\n   No\n", "folder-trust"},
		{"cursor on a numbered yes", ask + " ❯ 1. Yes, proceed\n   2. No, exit\n", "folder-trust"},
		{"another cursor sign below a shell prompt", "❯ codex\n" + ask + "› 1. Yes, continue\n  2. No, quit\n", "folder-trust"},
		{"cursor on cancel", ask + " ❯ Cancel\n   Trust it\n", "choice"},
		{"cursor on another word that starts with yes", ask + " ❯ Yesterday's settings\n   Trust it\n", "choice"},
		{"cursor on a numbered no", ask + " ❯ 1. No, exit\n   2. Yes, proceed\n", "choice"},
		{"cursor on a no above a long text", ask + " ❯ Not now\n   Yes" + long, "choice"},
		{"cursor without a label", ask + " ❯\n   Yes, proceed\n", "choice"},
		{"the known footer under another menu", ask + "   Cancel\n   Trust it\n enter to confirm\n", "choice"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if q := FromRunTail(tc.tail, repo, worktree); q == nil || q.Kind != tc.kind {
				t.Fatalf("FromRunTail() = %+v, want kind %s", q, tc.kind)
			}
		})
	}
}

func TestTrustKeyNeedsOneCursor(t *testing.T) {
	for _, text := range []string{
		"", "No, exit", "No, exit\nYes, I trust this folder",
		"❯ No, exit\n❯ Yes, I trust this folder", "❯ No, exit\nYes, always trust it",
		"Trust this repository?\n❯ No, exit\n   Yes, I trust this folder",
		"Trust this folder?\n❯ No, exit\n   Yes, I trust this repository",
	} {
		if key, ok := TrustKey(text); ok || key != "" {
			t.Errorf("TrustKey(%q) = %q, %v; want none", text, key, ok)
		}
	}
}
