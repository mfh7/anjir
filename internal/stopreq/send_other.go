//go:build !windows

package stopreq

import "os"

// Send sends sig to pid, as a stop of one anjir2 process sends to another.
func Send(pid int, sig os.Signal) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Signal(sig)
}

// Listen has no event to watch on macOS and Linux: the command's signal
// handler delivers the stop request, so the channel is nil and close does
// nothing.
func Listen() (<-chan struct{}, func(), error) {
	return nil, func() {}, nil
}
