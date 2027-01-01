package install

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/assets"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// piHome gives a test its own home, with no Pi environment inherited.
func piHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("ANJIR2_PI_SOCKET_DIR", "")
	t.Setenv("PI_CODING_AGENT_DIR", "")
	return home
}

// piExt is the receiver file of the default Pi profile under home.
func piExt(home string) string {
	return filepath.Join(home, ".pi", "agent", "extensions", piReceiverFile)
}

// offerReceiver runs the receiver offer for a named pi step and returns its
// output.
func offerReceiver(t *testing.T, home, answers string, terminal, dryRun bool) string {
	t.Helper()
	var out strings.Builder
	OfferPiReceiver(Dirs{Home: home}, Options{Names: []string{"pi"}, DryRun: dryRun},
		bufio.NewReader(strings.NewReader(answers)), terminal, &out)
	return out.String()
}

// piFileLine is the line that shows what a y writes, with the size and hash of
// the embedded receiver.
func piFileLine(ext string) string {
	sum := sha256.Sum256(assets.PiReceiver)
	return fmt.Sprintf("receiver: pi anjir2-delivery: this file is written to %s: %d bytes, sha256 %s\n",
		ShellPath(ext), len(assets.PiReceiver), hex.EncodeToString(sum[:]))
}

// TestPiReceiverOfferWritesOnlyOnYes: only y with a newline at a terminal
// writes, and every run that could ask first shows the file a y writes.
func TestPiReceiverOfferWritesOnlyOnYes(t *testing.T) {
	notAdded := func(reason string) string {
		return "receiver: pi anjir2-delivery: not added (" + reason + ")\n"
	}
	notAddedLater := func(reason string) string {
		return "receiver: pi anjir2-delivery: not added (" + reason + "); to add it run `anjir2 install pi` in a terminal and answer y\n"
	}
	for _, tc := range []struct {
		name     string
		answers  string
		terminal bool
		dryRun   bool
		want     string
		asks     bool
	}{
		{name: "yes", answers: "y\n", terminal: true, asks: true},
		{name: "no", answers: "n\n", terminal: true, want: notAdded("answered no"), asks: true},
		{name: "empty line", answers: "\n", terminal: true, want: notAdded("no answer"), asks: true},
		{name: "eof", answers: "", terminal: true, want: notAdded("no answer"), asks: true},
		{name: "y without a newline", answers: "y", terminal: true, want: notAdded("no answer"), asks: true},
		{name: "not a terminal", answers: "y\n", terminal: false, want: notAddedLater("not a terminal")},
		{name: "dry-run", answers: "y\n", terminal: true, dryRun: true, want: notAddedLater("dry-run")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := piHome(t)
			ext := piExt(home)
			out := offerReceiver(t, home, tc.answers, tc.terminal, tc.dryRun)

			if want := "Pi profile: " + ShellPath(filepath.Join(home, ".pi", "agent")) + " (default)\n"; !strings.HasPrefix(out, want) {
				t.Errorf("output does not start with %q:\n%s", want, out)
			}
			if line := piFileLine(ext); !strings.Contains(out, line) {
				t.Errorf("output lacks the file line %q:\n%s", line, out)
			}
			if asks := strings.Contains(out, "[y/N] "); asks != tc.asks {
				t.Errorf("asks a question = %v, want %v:\n%s", asks, tc.asks, out)
			}
			if tc.asks && strings.Index(out, piFileLine(ext)) > strings.Index(out, "[y/N] ") {
				t.Errorf("the file line does not come before the question:\n%s", out)
			}

			got, err := os.ReadFile(ext)
			if tc.name == "yes" {
				if err != nil {
					t.Fatalf("read the receiver: %v", err)
				}
				if string(got) != string(assets.PiReceiver) {
					t.Errorf("receiver bytes differ from the embedded one (%d vs %d bytes)", len(got), len(assets.PiReceiver))
				}
				fi, err := os.Stat(ext)
				if err != nil {
					t.Fatalf("stat the receiver: %v", err)
				}
				if mode := fi.Mode().Perm(); !testenv.HasPerm(fi, 0o644) {
					t.Errorf("mode = %v, want 0644", mode)
				}
				if want := "receiver: pi anjir2-delivery: added to " + ShellPath(ext) + "\n"; !strings.HasSuffix(out, want) {
					t.Errorf("output does not end with %q:\n%s", want, out)
				}
				return
			}
			if _, err := os.Lstat(ext); !os.IsNotExist(err) {
				t.Errorf("the receiver exists after %q: %v", tc.answers, err)
			}
			if tc.want != "" && !strings.Contains(out, tc.want) {
				t.Errorf("output lacks %q:\n%s", tc.want, out)
			}
		})
	}
}

// TestPiReceiverOfferSkipsSameAndAsksReplace: the same bytes are skipped
// without a question, and a different file is replaced only on y.
func TestPiReceiverOfferSkipsSameAndAsksReplace(t *testing.T) {
	t.Run("same bytes", func(t *testing.T) {
		home := piHome(t)
		ext := piExt(home)
		if err := os.MkdirAll(filepath.Dir(ext), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(ext, assets.PiReceiver, 0o644); err != nil {
			t.Fatal(err)
		}
		out := offerReceiver(t, home, "y\n", true, false)
		want := "Pi profile: " + ShellPath(filepath.Join(home, ".pi", "agent")) + " (default)\n" +
			"receiver: pi anjir2-delivery: already in " + ShellPath(ext) + ": skipped\n"
		if out != want {
			t.Errorf("output = %q, want %q", out, want)
		}
		if got, err := os.ReadFile(ext); err != nil || string(got) != string(assets.PiReceiver) {
			t.Errorf("the skipped receiver changed: %v", err)
		}
	})

	t.Run("different bytes, yes", func(t *testing.T) {
		home := piHome(t)
		ext := piExt(home)
		if err := os.MkdirAll(filepath.Dir(ext), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(ext, []byte("an older receiver"), 0o600); err != nil {
			t.Fatal(err)
		}
		out := offerReceiver(t, home, "y\n", true, false)
		detail := "receiver: pi anjir2-delivery: the file in " + ShellPath(ext) + " differs from this anjir2's\n"
		question := "Replace the anjir2 message receiver in your Pi profile with this anjir2's version? Yes: the file is replaced. No: the receiver you have now stays as it is. [y/N] "
		di, qi := strings.Index(out, detail), strings.Index(out, question)
		if di < 0 {
			t.Errorf("output lacks the replace detail line %q:\n%s", detail, out)
		}
		if qi < 0 {
			t.Errorf("output lacks the replace question %q:\n%s", question, out)
		}
		if di >= 0 && qi >= 0 && di > qi {
			t.Errorf("the replace detail line does not come before the question:\n%s", out)
		}
		if !strings.Contains(out, piFileLine(ext)) {
			t.Errorf("output lacks the file line:\n%s", out)
		}
		got, err := os.ReadFile(ext)
		if err != nil {
			t.Fatalf("read the receiver: %v", err)
		}
		if string(got) != string(assets.PiReceiver) {
			t.Error("the receiver was not replaced with the embedded one")
		}
		fi, err := os.Stat(ext)
		if err != nil {
			t.Fatalf("stat the receiver: %v", err)
		}
		if mode := fi.Mode().Perm(); !testenv.HasPerm(fi, 0o644) {
			t.Errorf("mode = %v, want 0644", mode)
		}
		if want := "receiver: pi anjir2-delivery: replaced in " + ShellPath(ext) + "\n"; !strings.HasSuffix(out, want) {
			t.Errorf("output does not end with %q:\n%s", want, out)
		}
	})

	t.Run("different bytes, no", func(t *testing.T) {
		home := piHome(t)
		ext := piExt(home)
		if err := os.MkdirAll(filepath.Dir(ext), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(ext, []byte("an older receiver"), 0o600); err != nil {
			t.Fatal(err)
		}
		out := offerReceiver(t, home, "n\n", true, false)
		if !strings.Contains(out, "answered no") {
			t.Errorf("output lacks the refusal:\n%s", out)
		}
		got, err := os.ReadFile(ext)
		if err != nil {
			t.Fatalf("read the receiver: %v", err)
		}
		if string(got) != "an older receiver" {
			t.Errorf("the receiver = %q, want it unchanged", got)
		}
	})
}

// TestPiReceiverOfferNeedsAPiStep: the offer runs for a named pi or for an
// existing profile folder, and never with --dest.
func TestPiReceiverOfferNeedsAPiStep(t *testing.T) {
	t.Run("unnamed and absent", func(t *testing.T) {
		home := piHome(t)
		var out strings.Builder
		OfferPiReceiver(Dirs{Home: home}, Options{}, bufio.NewReader(strings.NewReader("y\n")), true, &out)
		if out.Len() != 0 {
			t.Errorf("output = %q, want none", out.String())
		}
	})
	t.Run("unnamed and present", func(t *testing.T) {
		home := piHome(t)
		if err := os.MkdirAll(filepath.Join(home, ".pi", "agent"), 0o755); err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		OfferPiReceiver(Dirs{Home: home}, Options{}, bufio.NewReader(strings.NewReader("n\n")), true, &out)
		if !strings.Contains(out.String(), "Pi profile:") {
			t.Errorf("output = %q, want the profile line", out.String())
		}
	})
	t.Run("dest", func(t *testing.T) {
		home := piHome(t)
		var out strings.Builder
		OfferPiReceiver(Dirs{Home: home}, Options{Names: []string{"pi"}, Dest: t.TempDir()}, bufio.NewReader(strings.NewReader("y\n")), true, &out)
		if out.Len() != 0 {
			t.Errorf("output = %q, want none", out.String())
		}
	})
}
