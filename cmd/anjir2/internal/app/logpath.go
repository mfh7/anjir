package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// repoLogPath is the log file of one repository under the user's home, never
// inside the repository, and stable for one repository.
func repoLogPath(repo, name string) (string, error) {
	if abs, err := filepath.Abs(repo); err == nil {
		repo = abs
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("log path: %w", err)
	}
	if home == "" {
		return "", fmt.Errorf("log path: no home directory")
	}
	sum := sha256.Sum256([]byte(repo))
	log := filepath.Join(home, watchdogLogDir, name+"-"+hex.EncodeToString(sum[:])[:12])
	if rel, err := filepath.Rel(repo, log); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("log path %s is inside the repository", log)
	}
	return log, nil
}
