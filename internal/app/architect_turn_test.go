package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/architect"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// turnSettings writes settings into a fresh ledger under repo and closes it,
// so ForwardManagerTurn reads the file the way the hook finds it.
func turnSettings(t *testing.T, repo string, settings map[string]string) {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	defer l.Close()
	for key, value := range settings {
		if err := l.SetSetting(key, value); err != nil {
			t.Fatalf("set %s: %v", key, err)
		}
	}
}

// turnSettingsBoth is the settings pair a forwarding turn needs.
func turnSettingsBoth() map[string]string {
	return map[string]string{architectPaneKey: "arch-pane", managerPaneKey: "mgr-pane"}
}

// fakePaneSender is a test double that records Notify calls and can be told to fail.
// It is a copy of the fake the architect package tests use; fakes are not logic.
type fakePaneSender struct {
	notifyFunc func(ctx context.Context, pane, text string) error
	calls      []call
}

type call struct {
	pane string
	text string
}

func (f *fakePaneSender) Notify(ctx context.Context, pane, text string) error {
	f.calls = append(f.calls, call{pane: pane, text: text})
	if f.notifyFunc != nil {
		return f.notifyFunc(ctx, pane, text)
	}
	return nil
}

// recordTurnSends puts a recording fake in place of the real herdr sender for
// the duration of the test.
func recordTurnSends(t *testing.T) *fakePaneSender {
	t.Helper()
	fake := &fakePaneSender{}
	saved := managerTurnSender
	managerTurnSender = func(*App, string) architect.Notifier { return fake }
	t.Cleanup(func() { managerTurnSender = saved })
	return fake
}

// turnInput is the Stop hook JSON Claude Code writes on stdin.
func turnInput(t *testing.T, active bool, message string) io.Reader {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"session_id":             "session-1",
		"transcript_path":        "/tmp/transcript.jsonl",
		"stop_hook_active":       active,
		"last_assistant_message": message,
	})
	if err != nil {
		t.Fatalf("marshal hook input: %v", err)
	}
	return bytes.NewReader(data)
}

// TestForwardManagerTurnSendsToArchitect: a manager turn is sent once to the
// architect pane, with the prefix and the line breaks flattened, and no ledger
// row is written.
func TestForwardManagerTurnSendsToArchitect(t *testing.T) {
	repo := t.TempDir()
	turnSettings(t, repo, turnSettingsBoth())
	t.Setenv("HERDR_PANE_ID", "mgr-pane")
	fake := recordTurnSends(t)

	if err := New(Opts{}).ForwardManagerTurn(context.Background(), repo,
		turnInput(t, false, "first line\nsecond line")); err != nil {
		t.Fatalf("ForwardManagerTurn: %v", err)
	}
	if len(fake.calls) != 1 {
		t.Fatalf("calls = %+v, want one", fake.calls)
	}
	if fake.calls[0].pane != "arch-pane" {
		t.Errorf("pane = %q, want arch-pane", fake.calls[0].pane)
	}
	if want := "manager turn: first line second line"; fake.calls[0].text != want {
		t.Errorf("text = %q, want %q", fake.calls[0].text, want)
	}
	if strings.ContainsAny(fake.calls[0].text, "\r\n") {
		t.Errorf("text has a line break: %q", fake.calls[0].text)
	}

	l, err := ledger.OpenReadOnly(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("open ledger read-only: %v", err)
	}
	defer l.Close()
	if id, err := l.MaxEventID(); err != nil || id != 0 {
		t.Errorf("max event id = %d, %v, want 0: a turn writes no ledger row", id, err)
	}
}

// TestForwardManagerTurnCutsAt500Runes: a long message is cut to 500 runes and
// gets an ellipsis.
func TestForwardManagerTurnCutsAt500Runes(t *testing.T) {
	repo := t.TempDir()
	turnSettings(t, repo, turnSettingsBoth())
	t.Setenv("HERDR_PANE_ID", "mgr-pane")
	fake := recordTurnSends(t)

	if err := New(Opts{}).ForwardManagerTurn(context.Background(), repo,
		turnInput(t, false, strings.Repeat("a", 700))); err != nil {
		t.Fatalf("ForwardManagerTurn: %v", err)
	}
	if len(fake.calls) != 1 {
		t.Fatalf("calls = %+v, want one", fake.calls)
	}
	want := "manager turn: " + strings.Repeat("a", 500) + "…"
	if fake.calls[0].text != want {
		t.Errorf("text = %q, want 500 runes and an ellipsis", fake.calls[0].text)
	}
	if runes := len([]rune(fake.calls[0].text)); runes != len([]rune(want)) {
		t.Errorf("text has %d runes, want %d", runes, len([]rune(want)))
	}
}

// TestForwardManagerTurnSendsNothing: every rule that makes the hook do
// nothing sends nothing.
func TestForwardManagerTurnSendsNothing(t *testing.T) {
	tests := []struct {
		name     string
		badJSON  bool
		active   bool
		message  string
		settings map[string]string
		pane     string
		anjirDir bool // create .anjir2 but no ledger
		noLedger bool // create neither .anjir2 nor a ledger
	}{
		{name: "bad JSON", badJSON: true, settings: turnSettingsBoth(), pane: "mgr-pane"},
		{name: "stop hook active", active: true, message: "hello", settings: turnSettingsBoth(), pane: "mgr-pane"},
		{name: "blank message", message: "  \n\t ", settings: turnSettingsBoth(), pane: "mgr-pane"},
		{name: "no architect pane", message: "hello", settings: map[string]string{managerPaneKey: "mgr-pane"}, pane: "mgr-pane"},
		{name: "no manager pane", message: "hello", settings: map[string]string{architectPaneKey: "arch-pane"}, pane: "mgr-pane"},
		{name: "another pane", message: "hello", settings: turnSettingsBoth(), pane: "other-pane"},
		{name: "no pane id", message: "hello", settings: turnSettingsBoth(), pane: ""},
		{name: "no ledger file", message: "hello", pane: "mgr-pane", anjirDir: true},
		{name: "no .anjir2", message: "hello", pane: "mgr-pane", noLedger: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := t.TempDir()
			switch {
			case tc.noLedger:
			case tc.anjirDir:
				if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
					t.Fatal(err)
				}
			default:
				turnSettings(t, repo, tc.settings)
			}
			t.Setenv("HERDR_PANE_ID", tc.pane)
			fake := recordTurnSends(t)

			var stdin io.Reader
			if tc.badJSON {
				stdin = strings.NewReader("{not json")
			} else {
				stdin = turnInput(t, tc.active, tc.message)
			}
			if err := New(Opts{}).ForwardManagerTurn(context.Background(), repo, stdin); err != nil {
				t.Fatalf("ForwardManagerTurn: %v", err)
			}
			if len(fake.calls) != 0 {
				t.Errorf("calls = %+v, want none", fake.calls)
			}
		})
	}
}

// TestForwardManagerTurnSendErrorReturned: a failed send is returned, so the
// command can print it (and still exit 0).
func TestForwardManagerTurnSendErrorReturned(t *testing.T) {
	repo := t.TempDir()
	turnSettings(t, repo, turnSettingsBoth())
	t.Setenv("HERDR_PANE_ID", "mgr-pane")
	fake := recordTurnSends(t)
	fake.notifyFunc = func(context.Context, string, string) error {
		return errors.New("herdr: pane gone")
	}

	err := New(Opts{}).ForwardManagerTurn(context.Background(), repo, turnInput(t, false, "hello"))
	if err == nil || !strings.Contains(err.Error(), "pane gone") {
		t.Fatalf("error = %v, want the send error", err)
	}
}

// countingReader counts the bytes read through it.
type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

// TestForwardManagerTurnReadsAtMostOneMiB: a 1.5 MiB stdin is read only up to
// the 1 MiB limit and the call returns instead of hanging.
func TestForwardManagerTurnReadsAtMostOneMiB(t *testing.T) {
	repo := t.TempDir()
	turnSettings(t, repo, turnSettingsBoth())
	t.Setenv("HERDR_PANE_ID", "mgr-pane")
	fake := recordTurnSends(t)

	stdin := &countingReader{r: bytes.NewReader(bytes.Repeat([]byte("a"), 3<<19))}
	done := make(chan error, 1)
	go func() {
		done <- New(Opts{}).ForwardManagerTurn(context.Background(), repo, stdin)
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("ForwardManagerTurn: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ForwardManagerTurn did not return: it hung on stdin")
	}
	if stdin.n > managerTurnStdinLimit {
		t.Errorf("read %d bytes, want at most %d", stdin.n, managerTurnStdinLimit)
	}
	if stdin.n == 0 {
		t.Error("read nothing from stdin")
	}
	if len(fake.calls) != 0 {
		t.Errorf("calls = %+v, want none for a truncated JSON", fake.calls)
	}
}
