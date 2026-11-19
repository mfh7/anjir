package deliver

import (
	"fmt"
	"os"
	"path/filepath"
)

// PiSocketDir returns the directory the Pi receiver listens in: the value of
// PiDirEnv when the environment sets it and not empty, and <home>/.anjir2/pi
// otherwise. Both sides of the delivery use this one rule, so a seat started
// in a clean environment still has an endpoint the sender derives.
//
// The sender never creates the directory: a missing one is a refusal, and the
// receiver creates it when it is about to listen. Only the default path is the
// receiver's to create, so only a missing default path takes that cure. A home
// directory that cannot be read is a refusal with that error.
func PiSocketDir() (string, error) {
	dir, _, err := piSocketDir()
	return dir, err
}

// piSocketDir is PiSocketDir with the source of the path: true when the
// environment named it, false for the default <home>/.anjir2/pi.
func piSocketDir() (dir string, fromEnv bool, err error) {
	if dir := os.Getenv(PiDirEnv); dir != "" {
		return dir, true, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", false, fmt.Errorf("the Pi socket directory: %w", err)
	}
	return filepath.Join(home, ".anjir2", "pi"), false, nil
}
