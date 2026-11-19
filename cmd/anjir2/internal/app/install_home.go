package app

import (
	"fmt"
	"os"
	"path/filepath"
)

// claudeHomeKey is the ledger setting that names the repository's default
// Claude profile.
const claudeHomeKey = "claude.home"

// InstallClaudeHome returns the Claude profile install targets: the
// repository's claude.home setting when its ledger holds a non-empty value,
// else <home>/.claude. The bool reports whether claude.home gave the answer.
// The ledger is opened read-only and never created; an inherited
// CLAUDE_CONFIG_DIR is not consulted.
func (a *App) InstallClaudeHome(repo string) (string, bool, error) {
	if repo != "" {
		l, err := openTurnLedger(repo)
		if err != nil {
			return "", false, fmt.Errorf("read the repository ledger: %w", err)
		}
		if l != nil {
			defer l.Close()
			v, _, err := l.Setting(claudeHomeKey)
			if err != nil {
				return "", false, fmt.Errorf("read %s: %w", claudeHomeKey, err)
			}
			if v != "" {
				return v, true, nil
			}
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", false, fmt.Errorf("home directory: %w", err)
	}
	return filepath.Join(home, ".claude"), false, nil
}
