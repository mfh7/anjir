package term

import (
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

// literalWait is the wait the tests of literal input give the parser: longer
// than their guard, so a scheduler stall can never end an escape sequence or a
// UTF-8 character early; the input's end ends it at once.
const literalWait = 30 * time.Second

// inputsOf reads the input of in until the parser ends, and fails the test if
// it does not end within ten seconds.
func inputsOf(t *testing.T, in string) []Input {
	t.Helper()
	var got []Input
	inputs := ReadInput(strings.NewReader(in), literalWait)
	timeout := time.After(10 * time.Second)
	for {
		select {
		case i, ok := <-inputs:
			if !ok {
				return got
			}
			got = append(got, i)
		case <-timeout:
			t.Fatalf("input %q: the parser did not end", in)
		}
	}
}

// TestReadInput: typed characters, UTF-8 included, are KeyRune with their
// rune, q and h among them; Backspace in both encodings is KeyBackspace; keys
// read as ReadKeys reads them; invalid UTF-8 and other control bytes are
// dropped, and the byte after a broken character is read again.
func TestReadInput(t *testing.T) {
	r := func(c rune) Input { return Input{Key: KeyRune, Rune: c} }
	k := func(key Key) Input { return Input{Key: key} }
	for _, tc := range []struct {
		name string
		in   string
		want []Input
	}{
		{"ascii", "sol 6.2/", []Input{r('s'), r('o'), r('l'), r(' '), r('6'), r('.'), r('2'), r('/')}},
		{"q and h are characters", "qh", []Input{r('q'), r('h')}},
		{"utf8", "é→日", []Input{r('é'), r('→'), r('日')}},
		{"replacement character", "\xef\xbf\xbd", []Input{r('\uFFFD')}},
		{"invalid byte", "\xffa", []Input{r('a')}},
		{"backspace", "a\x7f\x08", []Input{r('a'), k(KeyBackspace), k(KeyBackspace)}},
		{"keys", "\x1b[A\x1b[B\r\x03", []Input{k(KeyUp), k(KeyDown), k(KeyEnter), k(KeyQuit)}},
		{"lone esc", "\x1b", []Input{k(KeyEsc)}},
		{"control bytes dropped", "\t\x01a", []Input{r('a')}},
		{"broken utf8 then a byte", "\xe6a", []Input{r('a')}},
		{"stray continuation byte", "\x80b", []Input{r('b')}},
		{"truncated utf8 at the end", "\xe6\x97", nil},
		{"non-printable rune", "​", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := inputsOf(t, tc.in); !slices.Equal(got, tc.want) {
				t.Errorf("ReadInput(%q) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

// TestReadKeysDropsCharacters: ReadKeys keeps its keys: of the characters only
// q and h, and Backspace and UTF-8 are dropped.
func TestReadKeysDropsCharacters(t *testing.T) {
	var got []Key
	for k := range ReadKeys(strings.NewReader("aq\x7fhé\x1b[A"), literalWait) {
		got = append(got, k)
	}
	if want := []Key{KeyQ, KeyH, KeyUp}; !slices.Equal(got, want) {
		t.Errorf("ReadKeys = %v, want %v", got, want)
	}
}

// TestReadKeysWaitsForReader: ReadKeys reads no further than the key its
// reader has not taken, as it always has: with q not yet taken, an Esc whose
// "[A" comes 200 ms later, past EscWait, is still read as the arrow once q is
// taken, because the parser reads the Esc only then.
func TestReadKeysWaitsForReader(t *testing.T) {
	pr, pw := io.Pipe()
	go func() {
		_, _ = pw.Write([]byte("q\x1b"))
		time.Sleep(200 * time.Millisecond)
		_, _ = pw.Write([]byte("[A"))
		_ = pw.Close()
	}()
	keys := ReadKeys(pr, EscWait)
	time.Sleep(400 * time.Millisecond)
	var got []Key
	for k := range keys {
		got = append(got, k)
	}
	if want := []Key{KeyQ, KeyUp}; !slices.Equal(got, want) {
		t.Errorf("ReadKeys = %v, want %v", got, want)
	}
}
