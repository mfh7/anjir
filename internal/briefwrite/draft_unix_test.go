//go:build unix

package briefwrite

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// within runs call and fails the test when it does not return within readBound,
// so an open without O_NONBLOCK fails the test instead of hanging it.
func within(t *testing.T, name string, call func() ([]byte, error)) ([]byte, error) {
	t.Helper()
	type result struct {
		data []byte
		err  error
	}
	done := make(chan result, 1)
	go func() {
		data, err := call()
		done <- result{data, err}
	}()
	select {
	case res := <-done:
		return res.data, res.err
	case <-time.After(readBound):
		t.Fatalf("%s did not return within %s", name, readBound)
		return nil, nil
	}
}

// TestDraftRefusesFIFO: a FIFO at the draft path and at the input brief path is
// refused at once, not opened waiting for a writer.
func TestDraftRefusesFIFO(t *testing.T) {
	dir := shortDir(t)
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}

	_, err := within(t, "Draft", func() ([]byte, error) { return Draft(fifo, false, "") })
	wantsErr(t, err, "brief write: the draft "+fifo+" is not a regular file")

	_, err = within(t, "FileSHA256", func() ([]byte, error) {
		sha, err := FileSHA256(fifo)
		return []byte(sha), err
	})
	wantsErr(t, err, "brief write: the input file "+fifo+" is not a regular file")
}
