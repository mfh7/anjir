package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/architect"
	"github.com/mfh7/anjir/v2/internal/deliver"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// noticeSender records the notices instead of sending them to herdr.
type noticeSender struct {
	err   error
	calls []struct{ pane, text string }
}

func (s *noticeSender) Notify(_ context.Context, pane, text string) error {
	s.calls = append(s.calls, struct{ pane, text string }{pane, text})
	return s.err
}

func useNoticeSender(t *testing.T, s *noticeSender) {
	t.Helper()
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	saved := decisionNotifier
	decisionNotifier = func(*App, string, deliver.Settings) architect.Notifier { return s }
	t.Cleanup(func() { decisionNotifier = saved })
}

// TestAddOpenDecisionNotifiesArchitect: one short line goes to the architect
// pane, the question flattened and cut to 200 runes.
func TestAddOpenDecisionNotifiesArchitect(t *testing.T) {
	s := &noticeSender{}
	useNoticeSender(t, s)
	repo := t.TempDir()
	turnSettings(t, repo, map[string]string{architectPaneKey: "arch-pane"})

	id, err := New(Opts{}).AddOpenDecision(repo, "line one\nline two "+strings.Repeat("x", 300), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.calls) != 1 || s.calls[0].pane != "arch-pane" {
		t.Fatalf("calls = %+v, want one to arch-pane", s.calls)
	}
	text := s.calls[0].text
	if !strings.HasPrefix(text, "decision D-1 open: line one line two xxx") || id != 1 {
		t.Errorf("text = %q, id = %d", text, id)
	}
	if got := len([]rune(strings.TrimPrefix(text, "decision D-1 open: "))); got != 200 {
		t.Errorf("question has %d runes, want 200", got)
	}
}

// TestAddOpenDecisionNoticeIsBestEffort: no pane sends nothing; a send error
// does not fail the command.
func TestAddOpenDecisionNoticeIsBestEffort(t *testing.T) {
	s := &noticeSender{err: errors.New("pane gone")}
	useNoticeSender(t, s)

	if _, err := New(Opts{}).AddOpenDecision(t.TempDir(), "q?", ""); err != nil {
		t.Fatalf("no pane: %v", err)
	}
	if len(s.calls) != 0 {
		t.Errorf("no pane: calls = %+v, want none", s.calls)
	}

	repo := t.TempDir()
	turnSettings(t, repo, map[string]string{architectPaneKey: "arch-pane"})
	if _, err := New(Opts{}).AddOpenDecision(repo, "q?", ""); err != nil {
		t.Fatalf("send error failed the command: %v", err)
	}
	if len(s.calls) != 1 {
		t.Errorf("calls = %+v, want one attempt", s.calls)
	}
}
