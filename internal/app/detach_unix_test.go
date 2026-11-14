//go:build unix

package app

import (
	"path/filepath"
	"testing"
)

// TestDetachedAttrIsItsOwnSession: the watchdog leaves the run's session, so it
// survives the terminal and the signals the run gets. The command is built but
// never started.
func TestDetachedAttrIsItsOwnSession(t *testing.T) {
	attr := detachedAttr()
	if attr == nil || !attr.Setsid {
		t.Fatalf("detachedAttr() = %+v, want Setsid", attr)
	}
	// The attribute reaches the command a start would run.
	cmd, log, err := startCommand(StartSpec{
		Argv: []string{"/x/anjir2", "watchdog"},
		Dir:  t.TempDir(),
		Log:  filepath.Join(t.TempDir(), "watchdog.log"),
	})
	if err != nil {
		t.Fatalf("startCommand: %v", err)
	}
	defer log.Close()
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setsid {
		t.Errorf("command SysProcAttr = %+v, want Setsid", cmd.SysProcAttr)
	}
}
