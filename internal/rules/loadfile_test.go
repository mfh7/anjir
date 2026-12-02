//go:build unix

package rules

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// goroutineDump logs every goroutine's stack so a flake shows where it sat.
func goroutineDump(t *testing.T) {
	t.Helper()
	var buf [1 << 20]byte
	n := runtime.Stack(buf[:], true)
	if n == 0 {
		return
	}
	t.Log(string(buf[:n]))
}

// loadBound is how long one LoadFile call may take. A call that opens a FIFO
// without O_NONBLOCK waits for a writer, so it never returns on its own; the
// bound only has to outlast a slow call on a busy machine. Four tests use it,
// so a hang in each costs at most 4 minutes, under half of go test's 10 minute
// package timeout.
const loadBound = 60 * time.Second

// shortDir makes a temp directory with a short path: a FIFO path is limited to
// about 100 bytes, and the default temp directory can be longer than that.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "anjfifo-")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// loadWithin runs LoadFile and fails the test when it does not return within
// loadBound.
func loadWithin(t *testing.T, path string) (map[string]Rule, error) {
	t.Helper()
	type result struct {
		rules map[string]Rule
		err   error
	}
	done := make(chan result, 1)
	go func() {
		r, err := LoadFile(path)
		done <- result{r, err}
	}()
	select {
	case res := <-done:
		return res.rules, res.err
	case <-time.After(loadBound):
		goroutineDump(t)
		t.Fatalf("LoadFile(%s) did not return within %s", path, loadBound)
		return nil, nil
	}
}

// TestLoadFileFIFO: a named pipe at the path is refused at once, not read.
func TestLoadFileFIFO(t *testing.T) {
	path := filepath.Join(shortDir(t), "rules.toml")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	_, err := loadWithin(t, path)
	if err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("LoadFile on a FIFO = %v, want the not-regular error", err)
	}
}

// TestLoadFileSymlinkToFIFO: a symlink to a named pipe is refused the same way.
func TestLoadFileSymlinkToFIFO(t *testing.T) {
	dir := shortDir(t)
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	path := filepath.Join(dir, "rules.toml")
	if err := os.Symlink(fifo, path); err != nil {
		t.Fatalf("Symlink: %v", err)
	}
	_, err := loadWithin(t, path)
	if err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("LoadFile on a symlink to a FIFO = %v, want the not-regular error", err)
	}
}

// TestLoadFileRegularAndMissing: a regular file still loads and a missing file
// is still an empty rule set.
func TestLoadFileRegularAndMissing(t *testing.T) {
	dir := shortDir(t)
	path := filepath.Join(dir, "rules.toml")
	body := "[rules.a]\nseats = \"all\"\nwords = \"one\"\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	got, err := loadWithin(t, path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if len(got) != 1 || got["a"].Words != "one" {
		t.Fatalf("LoadFile = %v, want the one rule", got)
	}

	got, err = loadWithin(t, filepath.Join(dir, "missing.toml"))
	if err != nil {
		t.Fatalf("LoadFile on a missing file: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("LoadFile on a missing file = %v, want an empty set", got)
	}
}

// TestLoadFileSwap: a path swapped between a symlink to a regular file and a
// symlink to a FIFO never makes a call hang. Every call returns the rules or
// the not-regular error.
func TestLoadFileSwap(t *testing.T) {
	dir := shortDir(t)
	regular := filepath.Join(dir, "regular.toml")
	body := "[rules.a]\nseats = \"all\"\nwords = \"one\"\n"
	if err := os.WriteFile(regular, []byte(body), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	path := filepath.Join(dir, "rules.toml")
	next := filepath.Join(dir, "next")

	type swap struct {
		target string
		done   chan struct{}
	}
	requests := make(chan swap)
	stop := make(chan struct{})
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		for {
			select {
			case <-stop:
				return
			case req := <-requests:
				if err := os.Symlink(req.target, next); err == nil {
					if err := os.Rename(next, path); err == nil {
						// 20 ms keeps the test's own rename churn from saturating the filesystem.
						time.Sleep(20 * time.Millisecond)
					}
				}
				close(req.done)
			}
		}
	}()
	t.Cleanup(func() {
		close(stop)
		<-workerDone
	})

	// The first rename creates the path; before it the path is missing, which
	// is an empty set and not the case under test.
	first := swap{target: regular, done: make(chan struct{})}
	requests <- first
	<-first.done

	deadline := time.Now().Add(time.Second)
	targets := []string{fifo, regular}
	calls := 0
	for i := 0; time.Now().Before(deadline); i++ {
		req := swap{target: targets[i%2], done: make(chan struct{})}
		requests <- req
		got, err := loadWithin(t, path)
		<-req.done
		calls++
		if err != nil {
			if !strings.Contains(err.Error(), "not a regular file") {
				t.Fatalf("LoadFile during a swap = %v, want the rules or the not-regular error", err)
			}
			continue
		}
		if len(got) != 1 || got["a"].Words != "one" {
			t.Fatalf("LoadFile during a swap = %v, want the one rule", got)
		}
	}
	if calls == 0 {
		t.Fatal("no LoadFile call ran during the swap")
	}
}
