//go:build unix

package stopreq

import (
	"os"
	"os/signal"
	"syscall"
	"testing"
	"time"
)

// TestSendSignalsTheProcess checks that Listen has no event outside Windows and
// that Send delivers the signal to the pid.
func TestSendSignalsTheProcess(t *testing.T) {
	requested, closeFn, err := Listen()
	if err != nil {
		t.Fatal(err)
	}
	if requested != nil {
		t.Errorf("Listen requested = %v, want nil", requested)
	}
	closeFn()
	closeFn()

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM)
	defer signal.Stop(sigs)
	if err := Send(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatalf("Send: %v", err)
	}
	select {
	case sig := <-sigs:
		if sig != syscall.SIGTERM {
			t.Errorf("signal = %v, want SIGTERM", sig)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Send did not deliver SIGTERM to this process")
	}
}
