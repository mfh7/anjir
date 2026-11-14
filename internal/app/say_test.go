package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/mfh7/anjir/v2/internal/architect"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

// fakeSayPanes stands in for herdr in the Say tests. It records every Notify
// and PaneAlive call. alive gives the PaneAlive answers in call order; after
// the list is used up the last answer repeats, and an empty list means alive.
// failAt, when > 0, makes the Notify call with that 1-based number fail.
type fakeSayPanes struct {
	notified   []sayNotify
	alivePanes []string
	alive      []bool
	failAt     int
}

type sayNotify struct {
	pane string
	text string
}

func (f *fakeSayPanes) Notify(ctx context.Context, pane, text string) error {
	f.notified = append(f.notified, sayNotify{pane: pane, text: text})
	if f.failAt > 0 && len(f.notified) == f.failAt {
		return errors.New("herdr refused the part")
	}
	return nil
}

func (f *fakeSayPanes) Send(ctx context.Context, pane, text string) (herdr.Result, error) {
	return herdr.Sent, f.Notify(ctx, pane, text)
}

func (f *fakeSayPanes) PaneAlive(ctx context.Context, pane string) bool {
	f.alivePanes = append(f.alivePanes, pane)
	if len(f.alive) == 0 {
		return true
	}
	i := len(f.alivePanes) - 1
	if i >= len(f.alive) {
		i = len(f.alive) - 1
	}
	return f.alive[i]
}

// installSayFake puts fake in place of the herdr client Say uses, for the
// duration of the test.
func installSayFake(t *testing.T, fake *fakeSayPanes) {
	t.Helper()
	saved := sayPaneClient
	sayPaneClient = func(*App, string) sayPanes { return fake }
	t.Cleanup(func() { sayPaneClient = saved })
}

// sayRepo returns a fresh temp repository. When settings is non-nil they are
// written into a new ledger, which is closed before Say runs.
func sayRepo(t *testing.T, settings map[string]string) string {
	t.Helper()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if settings != nil {
		turnSettings(t, repo, settings)
	}
	return repo
}

// bothSayPanes is the settings pair every case uses unless it says otherwise:
// the two panes are different, so a test can tell which one was used.
func bothSayPanes() map[string]string {
	return map[string]string{architectPaneKey: "arch-pane", managerPaneKey: "mgr-pane"}
}

// runeText returns n runes of 'a', a text that has no space to break at.
func runeText(n int) string {
	return strings.Repeat("a", n)
}

func TestSay_ShortMessageSentOnce(t *testing.T) {
	fake := &fakeSayPanes{}
	installSayFake(t, fake)
	repo := sayRepo(t, bothSayPanes())

	n, err := New(Opts{}).Say(context.Background(), repo, "manager", "", "hello there")
	if err != nil {
		t.Fatalf("Say: %v", err)
	}
	if n != 1 {
		t.Errorf("Say returned %d parts, want 1", n)
	}
	want := []sayNotify{{pane: "mgr-pane", text: "hello there"}}
	if len(fake.notified) != 1 || fake.notified[0] != want[0] {
		t.Errorf("notified = %+v, want %+v", fake.notified, want)
	}
}

func TestSay_FromPrefixOnTheText(t *testing.T) {
	fake := &fakeSayPanes{}
	installSayFake(t, fake)
	repo := sayRepo(t, bothSayPanes())

	if _, err := New(Opts{}).Say(context.Background(), repo, "architect", "test-user", "hello"); err != nil {
		t.Fatalf("Say: %v", err)
	}
	if len(fake.notified) != 1 {
		t.Fatalf("notified %d times, want 1", len(fake.notified))
	}
	if got := fake.notified[0].text; got != "test-user: hello" {
		t.Errorf("text = %q, want %q", got, "test-user: hello")
	}
}

func TestSay_LongMessageThreeNumberedParts(t *testing.T) {
	fake := &fakeSayPanes{}
	installSayFake(t, fake)
	repo := sayRepo(t, bothSayPanes())
	text := runeText(1500)

	n, err := New(Opts{}).Say(context.Background(), repo, "manager", "", text)
	if err != nil {
		t.Fatalf("Say: %v", err)
	}
	if n != 3 || len(fake.notified) != 3 {
		t.Fatalf("Say sent %d parts (returned %d), want 3", len(fake.notified), n)
	}
	var body strings.Builder
	for i, sent := range fake.notified {
		if sent.pane != "mgr-pane" {
			t.Errorf("part %d pane = %q, want mgr-pane", i+1, sent.pane)
		}
		prefix := "(" + string(rune('1'+i)) + "/3) "
		if !strings.HasPrefix(sent.text, prefix) {
			t.Errorf("part %d = %.12q..., want prefix %q", i+1, sent.text, prefix)
		}
		if got := len([]rune(sent.text)); got > architect.MaxMessageRunes {
			t.Errorf("part %d is %d runes, limit %d", i+1, got, architect.MaxMessageRunes)
		}
		body.WriteString(strings.TrimPrefix(sent.text, prefix))
	}
	if body.String() != text {
		t.Errorf("the parts joined do not give the text back (%d runes, want %d)",
			len([]rune(body.String())), len([]rune(text)))
	}
}

func TestSay_ToArchitectSendsToArchitectPane(t *testing.T) {
	fake := &fakeSayPanes{}
	installSayFake(t, fake)
	repo := sayRepo(t, bothSayPanes())

	if _, err := New(Opts{}).Say(context.Background(), repo, "architect", "", "hi"); err != nil {
		t.Fatalf("Say: %v", err)
	}
	if len(fake.notified) != 1 || fake.notified[0].pane != "arch-pane" {
		t.Errorf("notified = %+v, want one send to arch-pane", fake.notified)
	}
	if len(fake.alivePanes) == 0 || fake.alivePanes[0] != "arch-pane" {
		t.Errorf("liveness checked %v, want arch-pane", fake.alivePanes)
	}
}

func TestSay_ToManagerSendsToManagerPane(t *testing.T) {
	fake := &fakeSayPanes{}
	installSayFake(t, fake)
	repo := sayRepo(t, bothSayPanes())

	if _, err := New(Opts{}).Say(context.Background(), repo, "manager", "", "hi"); err != nil {
		t.Fatalf("Say: %v", err)
	}
	if len(fake.notified) != 1 || fake.notified[0].pane != "mgr-pane" {
		t.Errorf("notified = %+v, want one send to mgr-pane", fake.notified)
	}
}

func TestSay_ManagerPaneUnset(t *testing.T) {
	fake := &fakeSayPanes{}
	installSayFake(t, fake)
	repo := sayRepo(t, map[string]string{architectPaneKey: "arch-pane"})

	_, err := New(Opts{}).Say(context.Background(), repo, "manager", "", "hello")
	want := "no manager pane is known yet; it is set by anjir2 run"
	if err == nil || err.Error() != want {
		t.Errorf("Say error = %v, want %q", err, want)
	}
	if len(fake.notified) != 0 || len(fake.alivePanes) != 0 {
		t.Errorf("sent %+v, checked %v; want nothing", fake.notified, fake.alivePanes)
	}
}

func TestSay_ArchitectPaneUnset(t *testing.T) {
	fake := &fakeSayPanes{}
	installSayFake(t, fake)
	repo := sayRepo(t, map[string]string{managerPaneKey: "mgr-pane"})

	_, err := New(Opts{}).Say(context.Background(), repo, "architect", "", "hello")
	want := "no architect pane is set (anjir2 set architect.pane <pane id>)"
	if err == nil || err.Error() != want {
		t.Errorf("Say error = %v, want %q", err, want)
	}
	if len(fake.notified) != 0 || len(fake.alivePanes) != 0 {
		t.Errorf("sent %+v, checked %v; want nothing", fake.notified, fake.alivePanes)
	}
}

func TestSay_DeadPaneBeforeSendingSendsNothing(t *testing.T) {
	fake := &fakeSayPanes{alive: []bool{false}}
	installSayFake(t, fake)
	repo := sayRepo(t, bothSayPanes())

	_, err := New(Opts{}).Say(context.Background(), repo, "manager", "", "hello")
	want := "the manager pane mgr-pane is gone or holds no agent; nothing was sent"
	if err == nil || err.Error() != want {
		t.Errorf("Say error = %v, want %q", err, want)
	}
	if len(fake.notified) != 0 {
		t.Errorf("sent %+v to a dead pane; want nothing", fake.notified)
	}
}

func TestSay_PaneDiesAfterLastPartReportsAllAccepted(t *testing.T) {
	fake := &fakeSayPanes{alive: []bool{true, false}}
	installSayFake(t, fake)
	repo := sayRepo(t, bothSayPanes())

	n, err := New(Opts{}).Say(context.Background(), repo, "manager", "", runeText(1500))
	if n != 3 {
		t.Errorf("Say returned %d, want 3 (all parts were accepted)", n)
	}
	if err == nil {
		t.Fatal("Say: got nil error, want the pane-gone error")
	}
	for _, want := range []string{"all 3 part(s) were accepted by herdr", "do not resend"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to contain %q", err, want)
		}
	}
	if len(fake.notified) != 3 {
		t.Errorf("notified %d parts, want 3", len(fake.notified))
	}
}

func TestSay_SecondPartFailsStopsAndNamesPartTwo(t *testing.T) {
	fake := &fakeSayPanes{failAt: 2}
	installSayFake(t, fake)
	repo := sayRepo(t, bothSayPanes())

	n, err := New(Opts{}).Say(context.Background(), repo, "manager", "", runeText(1500))
	if n != 1 {
		t.Errorf("Say returned %d, want 1 (part 1 was sent)", n)
	}
	if err == nil {
		t.Fatal("Say: got nil error, want part 2 failure")
	}
	for _, want := range []string{"part 2 of 3 failed", "part 1 was already sent"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to contain %q", err, want)
		}
	}
	if len(fake.notified) != 2 {
		t.Errorf("notified %d parts, want 2: sending must stop at the failed part", len(fake.notified))
	}
	if len(fake.alivePanes) != 1 {
		t.Errorf("liveness checked %d times, want 1: no check after a failed send", len(fake.alivePanes))
	}
}

func TestSay_BadInputIsRejectedBeforeSending(t *testing.T) {
	tests := []struct {
		name string
		to   string
		from string
		text string
	}{
		{"bad --to", "invalid", "", "hello"},
		{"--from of 21 characters", "manager", strings.Repeat("a", 21), "hello"},
		{"--from with a space", "manager", "a b", "hello"},
		{"blank text", "manager", "", "  \n\t"},
		{"empty text", "manager", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeSayPanes{}
			installSayFake(t, fake)
			repo := sayRepo(t, bothSayPanes())

			if _, err := New(Opts{}).Say(context.Background(), repo, tt.to, tt.from, tt.text); err == nil {
				t.Fatal("Say: got nil error, want a usage error")
			}
			if len(fake.notified) != 0 || len(fake.alivePanes) != 0 {
				t.Errorf("sent %+v, checked %v; want nothing", fake.notified, fake.alivePanes)
			}
		})
	}
}

// TestSay_NoLedgerCreatesNothing: Say reads the ledger and never creates one.
func TestSay_NoLedgerCreatesNothing(t *testing.T) {
	fake := &fakeSayPanes{}
	installSayFake(t, fake)
	repo := sayRepo(t, nil)

	_, err := New(Opts{}).Say(context.Background(), repo, "manager", "", "hello")
	want := "no manager pane is known yet; it is set by anjir2 run"
	if err == nil || err.Error() != want {
		t.Errorf("Say error = %v, want %q", err, want)
	}
	if _, statErr := os.Stat(filepath.Join(repo, ledgerPath)); !os.IsNotExist(statErr) {
		t.Errorf("ledger file exists after Say (stat error %v); Say must not create it", statErr)
	}
	entries, err := os.ReadDir(filepath.Join(repo, ".anjir2"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf(".anjir2 has %d entries after Say, want none", len(entries))
	}
	if len(fake.notified) != 0 {
		t.Errorf("sent %+v; want nothing", fake.notified)
	}
}

// fileDigests maps each of the ledger's files (the file, and -wal and -shm when
// they exist) to its SHA-256, and lists the directory's entry names.
func fileDigests(t *testing.T, repo string) (map[string]string, []string) {
	t.Helper()
	base := filepath.Join(repo, ledgerPath)
	digests := map[string]string{}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		data, err := os.ReadFile(base + suffix)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		digests[suffix] = hex.EncodeToString(sum[:])
	}
	entries, err := os.ReadDir(filepath.Dir(base))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return digests, names
}

// TestSay_LedgerIsNotWritten: Say reads the pane settings and writes nothing.
// The ledger file keeps its SHA-256, and so does every file that existed before
// (-wal and -shm included, when they existed). SQLite may add its own -wal and
// -shm next to a WAL ledger for a reader; no other file may appear.
func TestSay_LedgerIsNotWritten(t *testing.T) {
	fake := &fakeSayPanes{}
	installSayFake(t, fake)
	repo := sayRepo(t, bothSayPanes())
	beforeDigests, beforeNames := fileDigests(t, repo)

	if _, err := New(Opts{}).Say(context.Background(), repo, "architect", "", "hello"); err != nil {
		t.Fatalf("Say: %v", err)
	}
	afterDigests, afterNames := fileDigests(t, repo)

	for suffix, sum := range beforeDigests {
		if afterDigests[suffix] != sum {
			t.Errorf("ledger file%s changed: SHA-256 %s before, %s after", suffix, sum, afterDigests[suffix])
		}
	}
	if _, ok := afterDigests[""]; !ok {
		t.Error("the ledger file is gone after Say")
	}
	before := map[string]bool{}
	for _, name := range beforeNames {
		before[name] = true
	}
	for _, name := range afterNames {
		if before[name] {
			continue
		}
		if name != "ledger.db-wal" && name != "ledger.db-shm" {
			t.Errorf("Say created %q; only SQLite's own -wal and -shm may appear", name)
		}
	}
	if len(fake.notified) != 1 {
		t.Errorf("notified %d times, want 1", len(fake.notified))
	}
}

// TestSayFromStdin: a pipe may return short reads, so the input goes through
// iotest.OneByteReader, one byte per Read.
func TestSayFromStdin(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr string
	}{
		{"simple", "hello", "hello", ""},
		{"trailing newlines trimmed", "hello\n\n", "hello", ""},
		{"inner newlines kept", "a\nb\n", "a\nb", ""},
		{"exactly 8 KiB accepted", runeText(8192), runeText(8192), ""},
		{"8193 bytes rejected", runeText(8193), "", "stdin exceeds 8 KiB limit"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SayFromStdin(iotest.OneByteReader(strings.NewReader(tt.input)))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("SayFromStdin error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("SayFromStdin: %v", err)
			}
			if got != tt.want {
				t.Errorf("SayFromStdin = %d bytes, want %d", len(got), len(tt.want))
			}
		})
	}
}

// TestSayFromStdinReadError: a reader that fails is an error, not an empty text.
func TestSayFromStdinReadError(t *testing.T) {
	boom := errors.New("pipe broke")
	_, err := SayFromStdin(io.MultiReader(strings.NewReader("hi"), errReader{boom}))
	if !errors.Is(err, boom) {
		t.Errorf("SayFromStdin error = %v, want it to wrap %v", err, boom)
	}
}

type errReader struct{ err error }

func (r errReader) Read([]byte) (int, error) { return 0, r.err }

func TestValidFromName(t *testing.T) {
	tests := []struct {
		name string
		s    string
		want bool
	}{
		{"empty", "", false},
		{"too long", strings.Repeat("a", 21), false},
		{"exactly 20", strings.Repeat("a", 20), true},
		{"with dash", "test-user", true},
		{"with underscore", "test_user", true},
		{"with numbers", "user123", true},
		{"with at sign", "user@domain", false},
		{"with space", "user name", false},
		{"mixed valid", "test-user_123", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := validFromName(tt.s); got != tt.want {
				t.Errorf("validFromName(%q) = %v, want %v", tt.s, got, tt.want)
			}
		})
	}
}

func TestSplitMessage(t *testing.T) {
	tests := []struct {
		name string
		text string
		max  int
		want int // expected number of parts
	}{
		{"short", "hello", 600, 1},
		{"exact max", strings.Repeat("a", 600), 600, 1},
		{"one over max", strings.Repeat("a", 601), 600, 2},
		{"1500 runes", strings.Repeat("a", 1500), 600, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parts := architect.SplitMessage(tt.text, tt.max)
			if len(parts) != tt.want {
				t.Errorf("splitMessage() = %d parts, want %d", len(parts), tt.want)
			}
			for i, part := range parts {
				if len([]rune(part)) > tt.max {
					t.Errorf("part %d length = %d runes, max %d", i, len([]rune(part)), tt.max)
				}
			}
		})
	}
}
