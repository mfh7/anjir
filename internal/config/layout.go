package config

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// oldStateDir is the folder anjir2 used before StateDir; only CheckLayout names it.
const oldStateDir = ".anjir"

// errOldLayout is the one error CheckLayout returns.
var errOldLayout = errors.New("this repository still uses .anjir/ (anjir2 now uses .anjir2/): run 'mkdir -p .anjir2 && git mv .anjir/project.toml .anjir2/project.toml', then move the local state by hand: 'mv .anjir/ledger.db* .anjir2/' and 'mv .anjir/inbox .anjir2/inbox' (only the files that exist)")

// CheckLayout returns an error with the exact moves when repo still keeps its
// anjir2 state in the old folder: <repo>/.anjir2/ does not exist and
// <repo>/.anjir/project.toml is valid TOML and has the key test_cmd, roster or seats, of any type. A
// file that does not parse, or holds none of them, is not an anjir2 file.
func CheckLayout(repo string) error {
	if _, err := os.Stat(filepath.Join(repo, StateDir)); err == nil {
		return nil
	}
	var old map[string]any
	if _, err := toml.DecodeFile(filepath.Join(repo, oldStateDir, "project.toml"), &old); err != nil {
		return nil
	}
	for _, key := range []string{"test_cmd", "roster", "seats"} {
		if _, ok := old[key]; ok {
			return errOldLayout
		}
	}
	return nil
}
