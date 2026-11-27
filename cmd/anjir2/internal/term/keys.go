package term

import (
	"io"
	"strconv"
	"strings"
	"time"
)

// Key is one key the terminal sends.
type Key int

// The keys ReadKeys reports. KeyEsc is a lone Esc; the arrows, Home, End and the
// page keys are also read from their escape sequences.
const (
	KeyUp Key = iota
	KeyDown
	KeyPageUp
	KeyPageDown
	KeyHome
	KeyEnd
	KeyEnter
	KeyEsc
	// KeyQ is the key q.
	KeyQ
	// KeyQuit is Ctrl-C (byte 0x03).
	KeyQuit
	// KeyH is the key h.
	KeyH
)

// EscWait is how long to wait for the next byte after seeing Esc,
// to decide whether it is a lone Esc or the start of an escape sequence.
const EscWait = 50 * time.Millisecond

// csiMax is the most bytes of one CSI sequence, Esc and "[" included.
const csiMax = 32

// ReadKeys reads the keys of r on the returned channel and closes it when r
// ends. A lone Esc (no byte within wait, or the end of r) is KeyEsc; a
// sequence that is not one of these keys is dropped, and reading goes on.
func ReadKeys(r io.Reader, wait time.Duration) <-chan Key {
	out := make(chan Key)
	go func() {
		defer close(out)
		kr := &keyReader{in: byteChan(r), wait: wait}
		kr.run(out)
	}()
	return out
}

// byteChan reads r one byte at a time on the returned channel, and closes it
// when r ends.
func byteChan(r io.Reader) <-chan byte {
	ch := make(chan byte)
	go func() {
		defer close(ch)
		buf := make([]byte, 1)
		for {
			n, err := r.Read(buf)
			if n == 1 {
				ch <- buf[0]
			}
			if err != nil {
				return
			}
		}
	}()
	return ch
}

// keyReader turns bytes into keys. back holds bytes given back to be read
// again before the next byte of in.
type keyReader struct {
	in   <-chan byte
	wait time.Duration
	back []byte
}

// read returns the next byte. With timeout it waits at most wait; a false
// result means no byte came in time or the input has ended.
func (kr *keyReader) read(timeout bool) (byte, bool) {
	if n := len(kr.back); n > 0 {
		b := kr.back[n-1]
		kr.back = kr.back[:n-1]
		return b, true
	}
	if !timeout {
		b, ok := <-kr.in
		return b, ok
	}
	select {
	case b, ok := <-kr.in:
		return b, ok
	case <-time.After(kr.wait):
		return 0, false
	}
}

// run reads keys until the input ends.
func (kr *keyReader) run(out chan<- Key) {
	for {
		b, ok := kr.read(false)
		if !ok {
			return
		}
		switch b {
		case 'q':
			out <- KeyQ
		case 'h':
			out <- KeyH
		case 0x03:
			out <- KeyQuit
		case '\r', '\n':
			out <- KeyEnter
		case 0x1b:
			kr.escape(out)
		}
	}
}

// escape reads what follows an Esc: nothing (a lone Esc), another Esc (the
// first is a lone Esc), a CSI or SS3 sequence, or an Alt+key pair, which is
// dropped.
func (kr *keyReader) escape(out chan<- Key) {
	b, ok := kr.read(true)
	switch {
	case !ok:
		out <- KeyEsc
	case b == 0x1b:
		out <- KeyEsc
		kr.back = append(kr.back, b)
	case b == '[':
		kr.csi(out)
	case b == 'O':
		kr.ss3(out)
	}
}

// csi reads the rest of a CSI sequence after "Esc [" and sends its key. The
// sequence is at most csiMax bytes; a control byte ends it early and is read
// again as a key, so Ctrl-C after a broken sequence is still KeyQuit.
func (kr *keyReader) csi(out chan<- Key) {
	var params []byte
	for n := 2; n < csiMax; n++ {
		b, ok := kr.read(true)
		if !ok {
			return
		}
		if b >= 0x40 && b <= 0x7e {
			if key, ok := csiKey(params, b); ok {
				out <- key
			}
			return
		}
		if b < 0x20 || b > 0x3f {
			kr.back = append(kr.back, b)
			return
		}
		params = append(params, b)
	}
}

// csiKey is the key of a CSI sequence with the given parameter bytes and final
// byte. A modifier parameter (ESC [ 1 ; 2 A) does not change the key.
func csiKey(params []byte, final byte) (Key, bool) {
	switch final {
	case 'A':
		return KeyUp, true
	case 'B':
		return KeyDown, true
	case 'H':
		return KeyHome, true
	case 'F':
		return KeyEnd, true
	case '~':
		code, _, _ := strings.Cut(string(params), ";")
		n, err := strconv.Atoi(code)
		if err != nil {
			return 0, false
		}
		switch n {
		case 1, 7:
			return KeyHome, true
		case 4, 8:
			return KeyEnd, true
		case 5:
			return KeyPageUp, true
		case 6:
			return KeyPageDown, true
		}
	}
	return 0, false
}

// ss3 reads the byte of an SS3 sequence after "Esc O" and sends its key.
func (kr *keyReader) ss3(out chan<- Key) {
	b, ok := kr.read(true)
	if !ok {
		return
	}
	switch b {
	case 'A':
		out <- KeyUp
	case 'B':
		out <- KeyDown
	case 'H':
		out <- KeyHome
	case 'F':
		out <- KeyEnd
	}
}
