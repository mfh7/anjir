package term

import (
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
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
	// KeyRune is a typed character; Input.Rune holds it. ReadInput reports it,
	// ReadKeys never does.
	KeyRune
	// KeyBackspace is Backspace (byte 0x7f or 0x08).
	KeyBackspace
)

// Input is one key or one typed character: Rune is set when Key is KeyRune.
type Input struct {
	Key  Key
	Rune rune
}

// EscWait is how long to wait for the next byte after seeing Esc,
// to decide whether it is a lone Esc or the start of an escape sequence.
const EscWait = 50 * time.Millisecond

// csiMax is the most bytes of one CSI sequence, Esc and "[" included.
const csiMax = 32

// ReadKeys reads the keys of r on the returned channel and closes it when r
// ends. A lone Esc (no byte within wait, or the end of r) is KeyEsc; a
// sequence that is not one of these keys is dropped, and reading goes on. Of
// the typed characters only q and h are keys (KeyQ, KeyH); the others and
// Backspace are dropped.
func ReadKeys(r io.Reader, wait time.Duration) <-chan Key {
	out := make(chan Key)
	go func() {
		defer close(out)
		// The parser sends each key itself, so it waits for the reader of out
		// before it reads the next byte, as it always has.
		kr := &keyReader{in: byteChan(r), wait: wait, emit: func(in Input) {
			switch {
			case in.Key == KeyRune && in.Rune == 'q':
				out <- KeyQ
			case in.Key == KeyRune && in.Rune == 'h':
				out <- KeyH
			case in.Key != KeyRune && in.Key != KeyBackspace:
				out <- in.Key
			}
		}}
		kr.run()
	}()
	return out
}

// ReadInput reads the keys and typed characters of r on the returned channel
// and closes it when r ends, for a field the user types into. Keys are read as
// ReadKeys reads them; a printable character, UTF-8 included, is KeyRune with
// its Rune, so q and h are characters here; Backspace is KeyBackspace. A byte
// sequence that is not valid UTF-8, and any other control byte, is dropped.
func ReadInput(r io.Reader, wait time.Duration) <-chan Input {
	out := make(chan Input)
	go func() {
		defer close(out)
		kr := &keyReader{in: byteChan(r), wait: wait, emit: func(in Input) { out <- in }}
		kr.run()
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

// keyReader turns bytes into keys and characters and hands each to emit.
// back holds bytes given back to be read again before the next byte of in.
type keyReader struct {
	in   <-chan byte
	wait time.Duration
	back []byte
	emit func(Input)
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

// run reads keys and characters until the input ends.
func (kr *keyReader) run() {
	for {
		b, ok := kr.read(false)
		if !ok {
			return
		}
		switch {
		case b == 0x03:
			kr.emit(Input{Key: KeyQuit})
		case b == '\r' || b == '\n':
			kr.emit(Input{Key: KeyEnter})
		case b == 0x1b:
			kr.escape()
		case b == 0x7f || b == 0x08:
			kr.emit(Input{Key: KeyBackspace})
		case b >= 0x20 && b < 0x7f:
			kr.emit(Input{Key: KeyRune, Rune: rune(b)})
		case b >= 0x80:
			if r, ok := kr.utf8(b); ok {
				kr.emit(Input{Key: KeyRune, Rune: r})
			}
		}
	}
}

// utf8 reads the rest of a UTF-8 character that starts with first and returns
// it when it is valid and printable. The bytes of the character come within
// wait of each other; a byte that cannot continue it is read again.
func (kr *keyReader) utf8(first byte) (rune, bool) {
	buf := []byte{first}
	for len(buf) < utf8.UTFMax && !utf8.FullRune(buf) {
		b, ok := kr.read(true)
		if !ok {
			return 0, false
		}
		if b&0xc0 != 0x80 {
			kr.back = append(kr.back, b)
			return 0, false
		}
		buf = append(buf, b)
	}
	r, n := utf8.DecodeRune(buf)
	// RuneError of width 1 is invalid input; U+FFFD itself, three bytes, is a
	// character.
	if (r == utf8.RuneError && n == 1) || n != len(buf) || !unicode.IsPrint(r) {
		return 0, false
	}
	return r, true
}

// escape reads what follows an Esc: nothing (a lone Esc), another Esc (the
// first is a lone Esc), a CSI or SS3 sequence, or an Alt+key pair, which is
// dropped.
func (kr *keyReader) escape() {
	b, ok := kr.read(true)
	switch {
	case !ok:
		kr.emit(Input{Key: KeyEsc})
	case b == 0x1b:
		kr.emit(Input{Key: KeyEsc})
		kr.back = append(kr.back, b)
	case b == '[':
		kr.csi()
	case b == 'O':
		kr.ss3()
	}
}

// csi reads the rest of a CSI sequence after "Esc [" and sends its key. The
// sequence is at most csiMax bytes; a control byte ends it early and is read
// again as a key, so Ctrl-C after a broken sequence is still KeyQuit.
func (kr *keyReader) csi() {
	var params []byte
	for n := 2; n < csiMax; n++ {
		b, ok := kr.read(true)
		if !ok {
			return
		}
		if b >= 0x40 && b <= 0x7e {
			if key, ok := csiKey(params, b); ok {
				kr.emit(Input{Key: key})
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
func (kr *keyReader) ss3() {
	b, ok := kr.read(true)
	if !ok {
		return
	}
	switch b {
	case 'A':
		kr.emit(Input{Key: KeyUp})
	case 'B':
		kr.emit(Input{Key: KeyDown})
	case 'H':
		kr.emit(Input{Key: KeyHome})
	case 'F':
		kr.emit(Input{Key: KeyEnd})
	}
}
