package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

// fakeHandoffApp records the calls and answers from fields the test sets.
type fakeHandoffApp struct {
	writeCalls int
	seat, text string
	stored     string
	storedOK   bool
	showSeat   string
	home, note string
	homeErr    error
	homeCalls  int
	onHome     func()
}

func (f *fakeHandoffApp) HandoffWrite(repo, seat, text string) (int, error) {
	f.writeCalls++
	f.seat, f.text = seat, text
	return len(text), nil
}

func (f *fakeHandoffApp) HandoffWriteHome(ctx context.Context, repo, seat, text string) (string, string, error) {
	f.homeCalls++
	if f.onHome != nil {
		f.onHome()
	}
	return f.home, f.note, f.homeErr
}

func (f *fakeHandoffApp) HandoffShow(repo, seat string) (string, time.Time, bool, error) {
	f.showSeat = seat
	return f.stored, time.Time{}, f.storedOK, nil
}

// handoffTestDeps is a deps value with a fixed repository and the fake.
func handoffTestDeps(f *fakeHandoffApp) handoffDeps {
	return handoffDeps{repo: func() (string, error) { return "/repo", nil }, app: f}
}

// TestHandoffWritePrintsExactLine: write stores the stdin text and prints the
// one line with the seat and the byte count.
func TestHandoffWritePrintsExactLine(t *testing.T) {
	f := &fakeHandoffApp{}
	var out bytes.Buffer
	err := runHandoff(context.Background(), []string{"write", "--seat", "manager"}, strings.NewReader("hello\n"), &out, io.Discard, handoffTestDeps(f))
	if err != nil {
		t.Fatalf("runHandoff: %v", err)
	}
	if out.String() != "handoff for manager stored (6 bytes)\n" {
		t.Fatalf("output = %q", out.String())
	}
	if f.seat != "manager" || f.text != "hello\n" {
		t.Fatalf("app got seat %q text %q", f.seat, f.text)
	}
}

// TestHandoffWriteShortReadsAllKept: a reader that returns one byte at a time
// still delivers the whole text.
func TestHandoffWriteShortReadsAllKept(t *testing.T) {
	f := &fakeHandoffApp{}
	var out bytes.Buffer
	in := iotest.OneByteReader(strings.NewReader("one byte at a time"))
	if err := runHandoff(context.Background(), []string{"write", "--seat", "architect"}, in, &out, io.Discard, handoffTestDeps(f)); err != nil {
		t.Fatalf("runHandoff: %v", err)
	}
	if f.text != "one byte at a time" {
		t.Fatalf("app got %q, want the whole text", f.text)
	}
}

// TestHandoffWriteExactLimitAccepted: 16384 bytes on stdin reach the app.
func TestHandoffWriteExactLimitAccepted(t *testing.T) {
	f := &fakeHandoffApp{}
	var out bytes.Buffer
	in := strings.NewReader(strings.Repeat("a", 16384))
	if err := runHandoff(context.Background(), []string{"write", "--seat", "manager"}, in, &out, io.Discard, handoffTestDeps(f)); err != nil {
		t.Fatalf("runHandoff at the limit: %v", err)
	}
	if f.writeCalls != 1 || len(f.text) != 16384 {
		t.Fatalf("app calls = %d, text bytes = %d; want one call with 16384", f.writeCalls, len(f.text))
	}
}

// TestHandoffWriteOverLimitIsError: 16385 bytes on stdin is an error, not a
// silent cut, and nothing is stored.
func TestHandoffWriteOverLimitIsError(t *testing.T) {
	f := &fakeHandoffApp{}
	var out bytes.Buffer
	in := strings.NewReader(strings.Repeat("a", 16385))
	err := runHandoff(context.Background(), []string{"write", "--seat", "manager"}, in, &out, io.Discard, handoffTestDeps(f))
	if err == nil || err.Error() != "handoff exceeds 16 KiB" {
		t.Fatalf("error = %v, want the 16 KiB refusal", err)
	}
	if f.writeCalls != 0 || out.Len() != 0 {
		t.Fatalf("over-limit input reached the app (%d calls) or printed %q", f.writeCalls, out.String())
	}
}

// TestHandoffShowPrintsText: show prints the stored text exactly.
func TestHandoffShowPrintsText(t *testing.T) {
	f := &fakeHandoffApp{stored: "goal: x\nnext: y", storedOK: true}
	var out bytes.Buffer
	if err := runHandoff(context.Background(), []string{"show", "--seat", "architect"}, strings.NewReader(""), &out, io.Discard, handoffTestDeps(f)); err != nil {
		t.Fatalf("runHandoff: %v", err)
	}
	if out.String() != "goal: x\nnext: y" {
		t.Fatalf("output = %q, want the stored text exactly", out.String())
	}
	if f.showSeat != "architect" {
		t.Fatalf("show asked for seat %q", f.showSeat)
	}
}

// TestHandoffShowNothingStoredFails: with nothing stored show fails with the
// exact message and prints nothing.
func TestHandoffShowNothingStoredFails(t *testing.T) {
	f := &fakeHandoffApp{}
	var out bytes.Buffer
	err := runHandoff(context.Background(), []string{"show", "--seat", "architect"}, strings.NewReader(""), &out, io.Discard, handoffTestDeps(f))
	if err == nil || err.Error() != "no handoff stored for architect" {
		t.Fatalf("error = %v, want %q", err, "no handoff stored for architect")
	}
	if out.Len() != 0 {
		t.Fatalf("printed %q with nothing stored", out.String())
	}
}

// TestHandoffWritePrintsHome: write prints the stored line before asking for
// the home store, prints the home line on stdout, prints a note as one line on
// stderr with no error, and returns an error after the stored line when the
// home store fails.
func TestHandoffWritePrintsHome(t *testing.T) {
	t.Run("home line", func(t *testing.T) {
		f := &fakeHandoffApp{home: "/home/a"}
		var out, errOut bytes.Buffer
		err := runHandoff(context.Background(), []string{"write", "--seat", "manager"}, strings.NewReader("hello\n"), &out, &errOut, handoffTestDeps(f))
		if err != nil {
			t.Fatalf("runHandoff: %v", err)
		}
		want := "handoff for manager stored (6 bytes)\nalso stored in /home/a, the repository of the manager pane\n"
		if out.String() != want {
			t.Fatalf("stdout = %q, want %q", out.String(), want)
		}
		if errOut.Len() != 0 {
			t.Fatalf("stderr = %q, want empty", errOut.String())
		}
		if f.homeCalls != 1 {
			t.Fatalf("HandoffWriteHome calls = %d, want 1", f.homeCalls)
		}
	})
	t.Run("note on stderr", func(t *testing.T) {
		const note = "handoff not stored in another repository: the repository of the manager pane is not known"
		f := &fakeHandoffApp{note: note}
		var out, errOut bytes.Buffer
		err := runHandoff(context.Background(), []string{"write", "--seat", "manager"}, strings.NewReader("hello\n"), &out, &errOut, handoffTestDeps(f))
		if err != nil {
			t.Fatalf("runHandoff with a note = %v, want exit 0", err)
		}
		if out.String() != "handoff for manager stored (6 bytes)\n" {
			t.Fatalf("stdout = %q, want only the stored line", out.String())
		}
		if errOut.String() != "anjir2: "+note+"\n" {
			t.Fatalf("stderr = %q, want one line with the note", errOut.String())
		}
	})
	t.Run("error", func(t *testing.T) {
		boom := errors.New("handoff not stored in /home/a: refused; the handoff is stored in /repo only")
		f := &fakeHandoffApp{homeErr: boom}
		var out, errOut bytes.Buffer
		f.onHome = func() {
			if out.String() != "handoff for manager stored (6 bytes)\n" {
				t.Errorf("when HandoffWriteHome runs stdout = %q, want the stored line first", out.String())
			}
		}
		err := runHandoff(context.Background(), []string{"write", "--seat", "manager"}, strings.NewReader("hello\n"), &out, &errOut, handoffTestDeps(f))
		if !errors.Is(err, boom) {
			t.Fatalf("runHandoff error = %v, want the home store error", err)
		}
		if out.String() != "handoff for manager stored (6 bytes)\n" {
			t.Fatalf("stdout = %q, want the stored line before the error", out.String())
		}
	})
}

// TestHandoffUsageErrors: a missing or bad --seat, a missing subcommand, an
// unknown subcommand and a stray argument are usage errors, and reach no app.
func TestHandoffUsageErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"no args", nil, usageHandoff},
		{"unknown subcommand", []string{"list"}, usageHandoff},
		{"write without seat", []string{"write"}, usageHandoffWrite},
		{"write bad seat", []string{"write", "--seat", "reviewer"}, usageHandoffWrite},
		{"write stray argument", []string{"write", "--seat", "manager", "extra"}, usageHandoffWrite},
		{"show without seat", []string{"show"}, usageHandoffShow},
		{"show bad seat", []string{"show", "--seat", "pm"}, usageHandoffShow},
		{"show empty seat", []string{"show", "--seat", ""}, usageHandoffShow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeHandoffApp{}
			var out bytes.Buffer
			err := runHandoff(context.Background(), tc.args, strings.NewReader("text"), &out, io.Discard, handoffTestDeps(f))
			if err == nil {
				t.Fatal("runHandoff returned nil, want a usage error")
			}
			if err.Error() != tc.want {
				t.Fatalf("error = %q, want %q", err.Error(), tc.want)
			}
			if f.writeCalls != 0 || f.showSeat != "" {
				t.Fatalf("usage error reached the app")
			}
		})
	}
}
