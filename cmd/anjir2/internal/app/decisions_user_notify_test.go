package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/architect"
	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/deliver"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

type fakeUserNotifier struct {
	err   error
	calls []struct{ title, body string }
}

func (f *fakeUserNotifier) ShowNotification(_ context.Context, title, body string) error {
	f.calls = append(f.calls, struct{ title, body string }{title, body})
	return f.err
}

// useUserNotifier swaps both senders for fakes and gives the test a temp HOME.
func useUserNotifier(t *testing.T, u *fakeUserNotifier, arch *noticeSender) {
	t.Helper()
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	savedU, savedA := decisionUserNotifier, decisionNotifier
	decisionUserNotifier = func(*App, string) userNotifier { return u }
	decisionNotifier = func(*App, string, deliver.Settings) architect.Notifier { return arch }
	t.Cleanup(func() { decisionUserNotifier, decisionNotifier = savedU, savedA })
}

func settingOf(t *testing.T, repo, key string) (string, bool) {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	v, ok, err := l.Setting(key)
	if err != nil {
		t.Fatal(err)
	}
	return v, ok
}

func TestOpenDecisionNotifiesUserOnce(t *testing.T) {
	u, arch := &fakeUserNotifier{}, &noticeSender{}
	useUserNotifier(t, u, arch)
	repo := filepath.Join(t.TempDir(), "myrepo")
	turnSettings(t, repo, map[string]string{architectPaneKey: "arch-pane"})

	q := "please log in\nto the portal " + strings.Repeat("x", 300)
	id, err := New(Opts{}).AddOpenDecision(repo, q, "")
	if err != nil || id != 1 {
		t.Fatalf("id %d err %v", id, err)
	}
	if len(u.calls) != 1 {
		t.Fatalf("notifications = %d, want 1", len(u.calls))
	}
	if want := "anjir2 myrepo: a question waits for you"; u.calls[0].title != want {
		t.Errorf("title = %q, want %q", u.calls[0].title, want)
	}
	want := "please log in to the portal " + strings.Repeat("x", 200-len("please log in to the portal ")) +
		` (answer: anjir2 decision answer D-1 "<answer>")`
	if u.calls[0].body != want {
		t.Errorf("body = %q, want %q", u.calls[0].body, want)
	}
	if _, ok := settingOf(t, repo, "decision.notified.D-1"); !ok {
		t.Error("notified setting not set after a good send")
	}
	// The architect line is unchanged.
	if len(arch.calls) != 1 || !strings.HasPrefix(arch.calls[0].text, "decision D-1 open: please log in to the portal x") {
		t.Errorf("architect calls = %+v", arch.calls)
	}
}

func TestNotifyUserSkipsMarkedDecision(t *testing.T) {
	u := &fakeUserNotifier{}
	useUserNotifier(t, u, &noticeSender{})
	repo := t.TempDir()
	a := New(Opts{})
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	id, err := l.AddOpenDecision("q", "")
	if err != nil {
		t.Fatal(err)
	}
	a.notifyUserOfDecision(repo, l, id, "q")
	a.notifyUserOfDecision(repo, l, id, "q")
	if len(u.calls) != 1 {
		t.Fatalf("notifications = %d, want 1", len(u.calls))
	}
}

func TestFailedUserNotifyLeavesSettingUnset(t *testing.T) {
	u := &fakeUserNotifier{err: errors.New("no herdr")}
	useUserNotifier(t, u, &noticeSender{})
	repo := t.TempDir()
	id, err := New(Opts{}).AddOpenDecision(repo, "q", "")
	if err != nil || id != 1 {
		t.Fatalf("id %d err %v", id, err)
	}
	if len(u.calls) != 1 {
		t.Errorf("calls = %d, want 1", len(u.calls))
	}
	if _, ok := settingOf(t, repo, "decision.notified.D-1"); ok {
		t.Error("setting set after a failed send")
	}
}

// TestStatusAndBoardListTheSameQuestions: one function of each side, same lines.
func TestStatusAndBoardListTheSameQuestions(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	repo := t.TempDir()
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	l.AddOpenDecision("first\nquestion", "")
	l.AddDecision("settled", "yes", "user", "")
	l.AddOpenDecision("second", "")
	ds, err := l.Decisions()
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join(board.QuestionLines(ds), "\n") + "\n"
	if got := strings.TrimPrefix(questionsSection(ds), "Questions waiting for the user\n"); got != want {
		t.Errorf("status lines = %q, board lines = %q", got, want)
	}
	snap, err := board.Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(snap.Questions, "\n") + "\n"; got != want {
		t.Errorf("snapshot lines = %q, want %q", got, want)
	}
	if want != "D-1 first question\nD-3 second\n" {
		t.Errorf("lines = %q", want)
	}
}
