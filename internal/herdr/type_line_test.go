package herdr

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// pieceFailRunner fails the failAt-th "pane send-text" call with err.
type pieceFailRunner struct {
	*ownerRunner
	failAt int
	err    error
	pieces int
}

func (r *pieceFailRunner) Run(ctx context.Context, args ...string) (string, error) {
	if len(args) >= 2 && args[0] == "pane" && args[1] == "send-text" {
		r.pieces++
		if r.pieces == r.failAt {
			r.calls = append(r.calls, args)
			return "", r.err
		}
	}
	return r.ownerRunner.Run(ctx, args...)
}

// cancelAfterPieceRunner cancels ctx once the first "pane send-text" call
// returns.
type cancelAfterPieceRunner struct {
	*ownerRunner
	cancel context.CancelFunc
}

func (r *cancelAfterPieceRunner) Run(ctx context.Context, args ...string) (string, error) {
	out, err := r.ownerRunner.Run(ctx, args...)
	if err == nil && len(args) >= 2 && args[0] == "pane" && args[1] == "send-text" {
		r.cancel()
	}
	return out, err
}

// scanTyped counts the calls that type into a pane: pieces lists the "pane
// send-text" pieces, enters counts "agent send-keys", prompts counts "agent
// prompt".
func scanTyped(calls [][]string) (pieces []string, enters, prompts int) {
	for _, c := range calls {
		if len(c) < 2 {
			continue
		}
		switch {
		case c[0] == "pane" && c[1] == "send-text":
			if len(c) >= 4 {
				pieces = append(pieces, c[3])
			}
		case c[0] == "agent" && c[1] == "send-keys":
			enters++
		case c[0] == "agent" && c[1] == "prompt":
			prompts++
		}
	}
	return pieces, enters, prompts
}

func TestDeliverLongCommandInPieces(t *testing.T) {
	main := t.TempDir()
	other := t.TempDir()
	mains := map[string]string{main: main, other: other}
	text := "/goal " + strings.Repeat("é", 1201-len([]rune("/goal ")))
	if n := len([]rune(text)); n != 1201 {
		t.Fatalf("test text has %d runes, want 1201", n)
	}

	o, f, _, _ := ownedFixture(t, main, main, mains)
	if err := o.Deliver(context.Background(), "p1", text); err != nil {
		t.Fatalf("Deliver = %v", err)
	}
	pieces, enters, prompts := scanTyped(f.calls)
	if len(pieces) != 3 {
		t.Fatalf("sent %d pieces, want 3: %v", len(pieces), f.calls)
	}
	for i, p := range pieces {
		if n := len([]rune(p)); n > 500 {
			t.Errorf("piece %d has %d runes, want at most 500", i, n)
		}
	}
	if got := strings.Join(pieces, ""); got != text {
		t.Errorf("pieces join to %q, want the exact text", got)
	}
	if enters != 1 || prompts != 0 {
		t.Errorf("enters %d, prompts %d; want 1 and 0", enters, prompts)
	}
	last := f.calls[len(f.calls)-1]
	if len(last) != 4 || last[0] != "agent" || last[1] != "send-keys" ||
		last[2] != "p1" || last[3] != "enter" {
		t.Errorf("last call = %v, want agent send-keys p1 enter", last)
	}
	for _, c := range f.calls {
		if len(c) >= 2 && c[0] == "pane" && c[1] == "send-text" &&
			(len(c) != 4 || c[2] != "p1") {
			t.Errorf("send-text call = %v, want pane send-text p1 piece", c)
		}
	}

	fo, ff, _, _ := ownedFixture(t, main, other, mains)
	if err := fo.Deliver(context.Background(), "p1", text); err == nil {
		t.Fatal("Deliver to a pane of another repository returned nil")
	}
	if got := ff.typed(); len(got) != 0 {
		t.Errorf("foreign pane typed %v, want nothing", got)
	}
}

func TestDeliverShortOrPlainTextUnchanged(t *testing.T) {
	main := t.TempDir()
	mains := map[string]string{main: main}
	cases := []struct {
		name   string
		text   string
		prompt bool
		pieces int
	}{
		{"500-rune command", "/" + strings.Repeat("a", 499), true, 0},
		{"501-rune plain text", strings.Repeat("p", 501), true, 0},
		{"600-rune command with newline", "/" + strings.Repeat("b", 598) + "\n", true, 0},
		{"501-rune command", "/" + strings.Repeat("c", 500), false, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o, f, _, _ := ownedFixture(t, main, main, mains)
			if err := o.Deliver(context.Background(), "p1", c.text); err != nil {
				t.Fatalf("Deliver = %v", err)
			}
			pieces, enters, prompts := scanTyped(f.calls)
			if c.prompt {
				if prompts != 1 || len(pieces) != 0 || enters != 0 {
					t.Fatalf("prompts %d, pieces %d, enters %d; want 1, 0, 0",
						prompts, len(pieces), enters)
				}
				got := prompted(f)
				if len(got) != 1 || got[0] != c.text {
					t.Errorf("agent prompt texts = %q, want the whole text", got)
				}
				return
			}
			if prompts != 0 || len(pieces) != c.pieces || enters != 1 {
				t.Fatalf("prompts %d, pieces %d, enters %d; want 0, %d, 1",
					prompts, len(pieces), enters, c.pieces)
			}
			if got := strings.Join(pieces, ""); got != c.text {
				t.Errorf("pieces join to %q, want the exact text", got)
			}
		})
	}
}

func TestDeliverLongCommandFailure(t *testing.T) {
	main := t.TempDir()
	mains := map[string]string{main: main}
	text := "/goal " + strings.Repeat("z", 1201-len([]rune("/goal ")))

	t.Run("second piece fails", func(t *testing.T) {
		cause := errors.New("herdr: socket closed")
		f := &pieceFailRunner{
			ownerRunner: &ownerRunner{cwd: main},
			failAt:      2,
			err:         cause,
		}
		res := &resolverMap{mains: mains}
		o := NewOwned(New(f), main, res.resolve, nil)
		err := o.Deliver(context.Background(), "p1", text)
		if err == nil {
			t.Fatal("Deliver = nil, want the piece error")
		}
		if !errors.Is(err, cause) {
			t.Errorf("error %q does not wrap the runner error", err)
		}
		if !strings.HasPrefix(err.Error(), "pane send-text: ") {
			t.Errorf("error %q lacks prefix pane send-text: ", err)
		}
		pieces, enters, prompts := scanTyped(f.calls)
		if len(pieces) != 2 || f.pieces != 2 {
			t.Errorf("pieces sent %d, attempts %d; want 2 and 2", len(pieces), f.pieces)
		}
		if enters != 0 || prompts != 0 {
			t.Errorf("enters %d, prompts %d; want 0, 0", enters, prompts)
		}
	})

	t.Run("ctx ends after first piece", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		f := &cancelAfterPieceRunner{
			ownerRunner: &ownerRunner{cwd: main},
			cancel:      cancel,
		}
		res := &resolverMap{mains: mains}
		o := NewOwned(New(f), main, res.resolve, nil)
		err := o.Deliver(ctx, "p1", text)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Deliver = %v, want context.Canceled", err)
		}
		pieces, enters, prompts := scanTyped(f.calls)
		if len(pieces) != 1 || enters != 0 || prompts != 0 {
			t.Errorf("pieces %d, enters %d, prompts %d; want 1, 0, 0",
				len(pieces), enters, prompts)
		}
	})
}
