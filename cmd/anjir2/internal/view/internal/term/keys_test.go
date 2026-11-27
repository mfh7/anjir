package term

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// keysOf reads the keys of in until the parser ends, and fails the test if it
// does not end within a second.
func keysOf(t *testing.T, in string) []Key {
	t.Helper()
	var got []Key
	keys := ReadKeys(strings.NewReader(in), EscWait)
	timeout := time.After(time.Second)
	for {
		select {
		case k, ok := <-keys:
			if !ok {
				return got
			}
			got = append(got, k)
		case <-timeout:
			t.Fatalf("input %q: the parser did not end", in)
		}
	}
}

// TestKeyMappings: every key term reads from a literal byte string, with the
// modifier and SS3 forms of the arrows and the Home, End, PageUp and PageDown
// keys in their common encodings.
func TestKeyMappings(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want []Key
	}{
		{"q", []Key{KeyQ}},
		{"h", []Key{KeyH}},
		{"\x03", []Key{KeyQuit}},
		{"\r", []Key{KeyEnter}},
		{"\n", []Key{KeyEnter}},
		{"\x1b[A", []Key{KeyUp}},
		{"\x1b[B", []Key{KeyDown}},
		{"\x1b[1;2A", []Key{KeyUp}},
		{"\x1b[1;5B", []Key{KeyDown}},
		{"\x1b[5~", []Key{KeyPageUp}},
		{"\x1b[6~", []Key{KeyPageDown}},
		{"\x1b[5;2~", []Key{KeyPageUp}},
		{"\x1b[H", []Key{KeyHome}},
		{"\x1b[1~", []Key{KeyHome}},
		{"\x1b[7~", []Key{KeyHome}},
		{"\x1b[F", []Key{KeyEnd}},
		{"\x1b[4~", []Key{KeyEnd}},
		{"\x1b[8~", []Key{KeyEnd}},
		{"\x1bOA", []Key{KeyUp}},
		{"\x1bOB", []Key{KeyDown}},
		{"\x1bOH", []Key{KeyHome}},
		{"\x1bOF", []Key{KeyEnd}},
		{"\x1b\x1b", []Key{KeyEsc, KeyEsc}},
		{"\x1b", []Key{KeyEsc}},
		{"k", nil},
		{"j", nil},
		{"x", nil},
		{"\x1bx", nil},
		{"\x1bOP", nil},
		{"\x1b[<64;10;5M\x1b[<65;10;5M", nil},
		{"\x1b[2 q", nil},
		{"\x1b[9Z", nil},
		{"\x1b[A\x1b[Bq", []Key{KeyUp, KeyDown, KeyQ}},
		{"xyq", []Key{KeyQ}},
	} {
		if got := keysOf(t, tc.in); !slices.Equal(got, tc.want) {
			t.Errorf("input %q: keys %v, want %v", tc.in, got, tc.want)
		}
	}
}

// TestKeyMalformedSequences: a sequence that is not one of these keys, or a sequence
// cut short by the end of input, is dropped and reading goes on.
func TestKeyMalformedSequences(t *testing.T) {
	long := "\x1b[" + strings.Repeat("0", 38) + "q"
	for _, tc := range []struct {
		name string
		in   string
		want []Key
	}{
		// The CSI is 32 bytes at most: the forty-byte one stops after 30
		// parameter bytes, and the rest of it is read as plain bytes, so the q
		// is read as KeyQ.
		{"forty byte CSI", long, []Key{KeyQ}},
		{"CSI ended by Ctrl-C", "\x1b[\x03", []Key{KeyQuit}},
		{"CSI ended by Enter", "\x1b[\r", []Key{KeyEnter}},
		{"input ends in a CSI", "\x1b[1;2", nil},
		{"input ends after Esc O", "\x1bO", nil},
		{"input ends after Esc [", "\x1b[", nil},
		{"unknown SS3 byte then arrow", "\x1bOPx\x1bOA", []Key{KeyUp}},
	} {
		if got := keysOf(t, tc.in); !slices.Equal(got, tc.want) {
			t.Errorf("%s: keys %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestKeyLoneEscInTime: an Esc with no byte after it within the wait is a lone
// Esc, even while the input is still open; the input read afterwards goes on.
func TestKeyLoneEscInTime(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	keys := ReadKeys(r, 20*time.Millisecond)
	if _, err := w.Write([]byte{0x1b}); err != nil {
		t.Fatal(err)
	}
	select {
	case k := <-keys:
		if k != KeyEsc {
			t.Errorf("lone Esc: key %v, want KeyEsc", k)
		}
	case <-time.After(time.Second):
		t.Fatal("lone Esc: no key within a second")
	}
	if _, err := w.Write([]byte("q")); err != nil {
		t.Fatal(err)
	}
	if k := <-keys; k != KeyQ {
		t.Errorf("q after the lone Esc: key %v, want KeyQ", k)
	}
}

// TestKeyEscThenSequenceInTime: the bytes of a sequence that arrive within the
// wait make one key, not a lone Esc.
func TestKeyEscThenSequenceInTime(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	keys := ReadKeys(r, 50*time.Millisecond)
	if _, err := w.Write([]byte{0x1b}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if _, err := w.Write([]byte("[A")); err != nil {
		t.Fatal(err)
	}
	w.Close()
	var got []Key
	for k := range keys {
		got = append(got, k)
	}
	if !slices.Equal(got, []Key{KeyUp}) {
		t.Errorf("Esc then [A within the wait: keys %v, want [KeyUp]", got)
	}
}
