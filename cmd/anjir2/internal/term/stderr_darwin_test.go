package term

import (
	"io"
	"os"
	"testing"
)

// TestMuteStderr: what is written to the descriptor while it is muted is lost,
// and what is written before and after reaches the file. A file that is no
// terminal is not muted.
func TestMuteStderr(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	io.WriteString(w, "before ")
	restore := mute(w)
	io.WriteString(w, "muted ")
	restore()
	io.WriteString(w, "after ")
	restore = MuteStderr(w)
	io.WriteString(w, "no terminal")
	restore()
	w.Close()
	got, err := io.ReadAll(r)
	if err != nil || string(got) != "before after no terminal" {
		t.Errorf("the file holds %q, %v; want %q", got, err, "before after no terminal")
	}
}
