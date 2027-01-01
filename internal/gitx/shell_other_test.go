//go:build !windows

package gitx

import (
	"context"
	"reflect"
	"testing"
)

// TestShellCommandArgvUnchanged: on macOS and Linux the command is exactly sh
// -c <command>, with no lookup and no extra argument.
func TestShellCommandArgvUnchanged(t *testing.T) {
	command := `printf '%s' "a b"`
	cmd := ShellCommand(context.Background(), command)
	want := []string{"sh", "-c", command}
	if !reflect.DeepEqual(cmd.Args, want) {
		t.Errorf("Args = %q, want %q", cmd.Args, want)
	}
	if cmd.Err != nil {
		t.Errorf("Err = %v, want nil", cmd.Err)
	}
}
