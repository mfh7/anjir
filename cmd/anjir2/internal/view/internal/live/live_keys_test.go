package live

import (
	"io"
	"os"
	"testing"
	"time"
)

// keyTimeout is how long the loop may take to return after its quit key; the
// wait ends as soon as the loop returns.
const keyTimeout = 30 * time.Second

// quietWait is how long the loop is given to act on a key that must not quit.
// It is far longer than term.EscWait (50ms), so the bytes written before it
// have been read.
const quietWait = 300 * time.Millisecond

// boardLoop is one RunWithDetail started on pipes: stdin is what the loop reads
// its keys from, and done is closed once RunWithDetail has returned, with its
// error in err.
type boardLoop struct {
	stdin *os.File
	done  chan struct{}
	err   error
}

// startBoardLoop replaces os.Stdin with a pipe and os.Stdout with a second pipe
// that is drained, runs RunWithDetail on an empty repository in a goroutine, and
// restores both streams and closes the pipes when the test ends. A loop still
// running at the end is sent q first, so no goroutine is left blocked.
func startBoardLoop(t *testing.T) *boardLoop {
	t.Helper()
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	origIn, origOut := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = inR, outW

	drained := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, outR)
		close(drained)
	}()

	l := &boardLoop{stdin: inW, done: make(chan struct{})}
	repo := t.TempDir()
	go func() {
		l.err = RunWithDetail(repo, nil, nil)
		close(l.done)
	}()

	t.Cleanup(func() {
		select {
		case <-l.done:
		default:
			// The test failed while the loop runs: stop it with q.
			_, _ = inW.Write([]byte("q"))
			select {
			case <-l.done:
			case <-time.After(keyTimeout):
			}
		}
		_ = inW.Close()
		os.Stdin, os.Stdout = origIn, origOut
		_ = outW.Close()
		<-drained
		_ = inR.Close()
		_ = outR.Close()
	})
	return l
}

// TestRunWithDetailReadsKeysFromStdin: the loop reads its keys from os.Stdin
// through term.ReadKeys. A Down arrow does not quit; q does, and the loop
// returns nil. Ctrl-C, read as a key too, quits the same way.
func TestRunWithDetailReadsKeysFromStdin(t *testing.T) {
	t.Run("down arrow does not quit, q does", func(t *testing.T) {
		l := startBoardLoop(t)
		if _, err := l.stdin.Write([]byte("\x1b[B")); err != nil {
			t.Fatal(err)
		}
		select {
		case <-l.done:
			t.Fatalf("the loop returned after the Down arrow, want it to keep running (err %v)", l.err)
		case <-time.After(quietWait):
		}
		if _, err := l.stdin.Write([]byte("q")); err != nil {
			t.Fatal(err)
		}
		select {
		case <-l.done:
			if l.err != nil {
				t.Fatalf("RunWithDetail after q: %v, want nil", l.err)
			}
		case <-time.After(keyTimeout):
			t.Fatalf("RunWithDetail did not return within %v after q", keyTimeout)
		}
	})

	t.Run("ctrl-c quits", func(t *testing.T) {
		l := startBoardLoop(t)
		if _, err := l.stdin.Write([]byte("\x03")); err != nil {
			t.Fatal(err)
		}
		select {
		case <-l.done:
			if l.err != nil {
				t.Fatalf("RunWithDetail after Ctrl-C: %v, want nil", l.err)
			}
		case <-time.After(keyTimeout):
			t.Fatalf("RunWithDetail did not return within %v after Ctrl-C", keyTimeout)
		}
	})
}
