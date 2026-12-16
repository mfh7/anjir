//go:build unix

package briefwrite

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// readBound is how long one Read call may take. A call that opens a FIFO
// without O_NONBLOCK waits for a writer, so it never returns on its own; the
// bound only has to outlast a slow call on a busy machine.
const readBound = 60 * time.Second

// shortDir makes a temp directory with a short path: a FIFO path is limited to
// about 100 bytes, and the default temp directory can be longer than that.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "anjbw-")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// readWithin runs Read and fails the test when it does not return within
// readBound.
func readWithin(t *testing.T, req Request, lookup Lookup) (Inputs, error) {
	t.Helper()
	type result struct {
		in  Inputs
		err error
	}
	done := make(chan result, 1)
	go func() {
		in, err := Read(req, lookup)
		done <- result{in, err}
	}()
	select {
	case res := <-done:
		return res.in, res.err
	case <-time.After(readBound):
		t.Fatalf("Read(%+v) did not return within %s", req, readBound)
		return Inputs{}, nil
	}
}

// TestReadRefusesFIFOInput: a FIFO, a symlink to a FIFO and a FIFO as the
// fix-list file are each refused at once, not opened waiting for a writer.
func TestReadRefusesFIFOInput(t *testing.T) {
	dir := shortDir(t)
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(fifo, link); err != nil {
		t.Fatalf("Symlink: %v", err)
	}
	brief := filepath.Join(dir, "brief.md")
	if err := os.WriteFile(brief, []byte("a brief\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	out := filepath.Join(dir, "out.md")
	tests := []struct {
		name string
		req  Request
		path string
	}{
		{"fifo as From", Request{Mode: ModeNew, From: fifo, Out: out}, fifo},
		{"symlink to a fifo as From", Request{Mode: ModeNew, From: link, Out: out}, link},
		{"fifo as the fix list", Request{Mode: ModeFix, Brief: brief, Fix: fifo, Out: out}, fifo},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := readWithin(t, tc.req, nil)
			wantsReadErr(t, err, "brief write: the input file "+tc.path+" is not a regular file")
		})
	}
}
