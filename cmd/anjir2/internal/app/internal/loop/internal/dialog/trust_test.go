package dialog

import (
	"strings"
	"testing"
)

// trustScreen is the screen of Claude Code 2.1.356 in a linked worktree, below
// the shell line that launched it.
const trustScreen = `$ CLAUDE_CONFIG_DIR=/home/u/.claude claude --settings '/home/u/s.json'

────────────────────
 Trust this repository?

 /src/repo
 Opened from /w/T-1

 Files here can run code without asking. Learn more: https://code.claude.com/docs/en/permissions

 ❯ No, exit
   Yes, I trust this repository

 enter to confirm · esc to cancel
`

func TestTrustMenu(t *testing.T) {
	folder := strings.NewReplacer("Trust this repository?", "Trust this folder?", " /src/repo\n Opened from /w/T-1", " /w/T-1", "trust this repository", "trust this folder").Replace(trustScreen)
	onYes := strings.NewReplacer("❯ No, exit\n  ", "  No, exit\n ❯").Replace(trustScreen)
	for _, tc := range []struct {
		name, tail, repo, worktree string
		key                        string // "" wants no question
	}{
		{"repository, cursor on no", trustScreen, "/src/repo", "/w/T-1", "down"},
		{"repository, cursor on yes", onYes, "/src/repo", "/w/T-1", "Enter"},
		{"folder, cursor on no", folder, "/src/repo", "/w/T-1", "down"},
		{"another repository", trustScreen, "/src/other", "/w/T-1", ""},
		{"another worktree", trustScreen, "/src/repo", "/w/T-2", ""},
		{"a parent of the repository", strings.Replace(trustScreen, "/src/repo", "/src", 1), "/src/repo", "/w/T-1", ""},
		{"the main checkout alone", strings.Replace(folder, "/w/T-1", "/src/repo", 1), "/src/repo", "/w/T-1", ""},
		{"no repository known", trustScreen, "", "/w/T-1", ""},
		{"no worktree known", trustScreen, "/src/repo", "", ""},
		{"a wrapped path", strings.Replace(trustScreen, "/w/T-1", "/w/\nT-1", 1), "/src/repo", "/w/T-1", ""},
		{"an extra option", strings.Replace(trustScreen, " enter to", "   Yes, and my home\n enter to", 1), "/src/repo", "/w/T-1", ""},
		{"options swapped", strings.Replace(trustScreen, " ❯ No, exit\n   Yes, I trust this repository", " ❯ Yes, I trust this repository\n   No, exit", 1), "/src/repo", "/w/T-1", ""},
		{"text after the screen", trustScreen + "$ ls\n", "/src/repo", "/w/T-1", ""},
		{"text after the folder screen", folder + "$ ls\n", "/src/repo", "/w/T-1", ""},
		{"no cursor", strings.Replace(folder, "❯", " ", 1), "/src/repo", "/w/T-1", ""},
		{"another footer", strings.Replace(folder, "enter to confirm", "press y", 1), "/src/repo", "/w/T-1", ""},
		{"a footer with 400 more characters", strings.Replace(trustScreen, "esc to cancel", "esc to cancel "+strings.Repeat("x", 400), 1), "/src/repo", "/w/T-1", "down"},
		{"a footer with only the required words", strings.Replace(trustScreen, "enter to confirm · esc to cancel", "enter to confirm", 1), "/src/repo", "/w/T-1", "down"},
		{"a footer with a short suffix", strings.Replace(trustScreen, "enter to confirm · esc to cancel", "enter to confirm · press y", 1), "/src/repo", "/w/T-1", "down"},
		{"a yes option padded with unicode spaces", strings.Replace(trustScreen, "Yes, I trust this repository", "Yes, I trust this repository"+strings.Repeat("\u00a0", 500), 1), "/src/repo", "/w/T-1", "down"},
		{"a yes option led by unicode spaces", strings.Replace(trustScreen, "Yes, I trust this repository", strings.Repeat("\u00a0", 500)+"Yes, I trust this repository", 1), "/src/repo", "/w/T-1", "down"},
		{"unicode spaces between the cursor and the yes", strings.Replace(onYes, "❯ Yes", "❯"+strings.Repeat("\u00a0", 500)+"Yes", 1), "/src/repo", "/w/T-1", "Enter"},
		{"unicode spaces between the cursor and the no", strings.Replace(trustScreen, "❯ No", "❯"+strings.Repeat("\u00a0", 500)+"No", 1), "/src/repo", "/w/T-1", "down"},
		{"the worktree path with a trailing space", strings.Replace(trustScreen, " /w/T-1\n", " /w/T-1 \n", 1), "/src/repo", "/w/T-1", ""},
		{"the no label changed to cancel", strings.Replace(folder, "No, exit", "Cancel", 1), "/src/repo", "/w/T-1", ""},
		{"a yes label with 400 more characters", strings.Replace(trustScreen, "Yes, I trust this repository", "Yes, I trust this repository "+strings.Repeat("x", 400), 1), "/src/repo", "/w/T-1", ""},
		{"the explanation replaced by another option", strings.Replace(trustScreen, " Files here can run code without asking. Learn more: https://code.claude.com/docs/en/permissions", " Open another folder", 1), "/src/repo", "/w/T-1", ""},
		{"a repository screen with the folder yes label", strings.Replace(trustScreen, "Yes, I trust this repository", "Yes, I trust this folder", 1), "/src/repo", "/w/T-1", ""},
		{"a folder screen with the repository yes label", strings.Replace(folder, "Yes, I trust this folder", "Yes, I trust this repository", 1), "/src/repo", "/w/T-1", ""},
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
	const ask = "Do you trust the files in this folder?\n /w/T-1\n"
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
			if q := FromRunTail(tc.tail, "/src/repo", "/w/T-1"); q == nil || q.Kind != tc.kind {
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
