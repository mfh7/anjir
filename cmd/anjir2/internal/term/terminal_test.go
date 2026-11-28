package term

import (
	"os"
	"testing"
)

// TestIsTerminal: /dev/null, a character device, and a pipe are not terminals,
// so a pick list never waits on them.
func TestIsTerminal(t *testing.T) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	for name, f := range map[string]*os.File{"/dev/null": null, "pipe read end": r, "pipe write end": w} {
		if IsTerminal(f) {
			t.Errorf("IsTerminal(%s) = true; want false", name)
		}
	}
}
