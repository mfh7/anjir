//go:build unix

package proc

import "testing"

// TestAliveAnotherUsersProcess checks that pid 1 reads as alive: the probe
// either succeeds or gets EPERM for a process of another user.
func TestAliveAnotherUsersProcess(t *testing.T) {
	if !Alive(1) {
		t.Fatal("Alive(1) = false, want true for the init process")
	}
}
