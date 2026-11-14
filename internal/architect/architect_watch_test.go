package architect

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// fakeArchitectLedger is a test fake for Ledger.
type fakeArchitectLedger struct {
	settings map[string]string
}

func (f *fakeArchitectLedger) Setting(key string) (string, bool, error) {
	v, ok := f.settings[key]
	return v, ok, nil
}

func (f *fakeArchitectLedger) SetSetting(key, value string) error {
	if f.settings == nil {
		f.settings = make(map[string]string)
	}
	f.settings[key] = value
	return nil
}

func (f *fakeArchitectLedger) Claim(key, owner string, ttl time.Duration) (bool, error) {
	return true, nil
}

func (f *fakeArchitectLedger) ReleaseClaim(key, owner string) (bool, error) {
	return true, nil
}

func (f *fakeArchitectLedger) MaxEventID() (int64, error) {
	return 100, nil
}

func (f *fakeArchitectLedger) EventsSince(cursor int64, limit int) ([]ledger.Event, error) {
	return nil, nil
}

// fakeArchitectLiveness is a test fake for Liveness.
type fakeArchitectLiveness struct {
	alive bool
}

func (f *fakeArchitectLiveness) PaneAlive(ctx context.Context, pane string) bool {
	return f.alive
}

// fakeArchitectNotifier is a test fake for Notifier.
type fakeArchitectNotifier struct {
	notifyFunc  func(ctx context.Context, pane, text string) error
	notifyCalls []struct {
		pane string
		text string
	}
}

func (f *fakeArchitectNotifier) Notify(ctx context.Context, pane, text string) error {
	f.notifyCalls = append(f.notifyCalls, struct {
		pane string
		text string
	}{pane, text})
	if f.notifyFunc != nil {
		return f.notifyFunc(ctx, pane, text)
	}
	return nil
}

// fakeArchitectUserNotifier is a test fake for UserNotifier.
type fakeArchitectUserNotifier struct {
	showFunc  func(ctx context.Context, title, body string) error
	showCalls []struct {
		title string
		body  string
	}
}

func (f *fakeArchitectUserNotifier) ShowNotification(ctx context.Context, title, body string) error {
	f.showCalls = append(f.showCalls, struct {
		title string
		body  string
	}{title, body})
	if f.showFunc != nil {
		return f.showFunc(ctx, title, body)
	}
	return nil
}

// TestArchitectWatcherPaneUnset does nothing when architect.pane is not set.
func TestArchitectWatcherPaneUnset(t *testing.T) {
	l := &fakeArchitectLedger{settings: map[string]string{}}
	w := &Watcher{
		ledger:       l,
		liveness:     &fakeArchitectLiveness{alive: false},
		notifier:     &fakeArchitectNotifier{},
		userNotifier: &fakeArchitectUserNotifier{},
	}
	if err := w.Tick(context.Background()); err != nil {
		t.Fatalf("Tick with unset pane returned error: %v", err)
	}
}

// TestArchitectWatcherAlivePane feeds when pane is alive.
func TestArchitectWatcherAlivePane(t *testing.T) {
	l := &fakeArchitectLedger{settings: map[string]string{
		PaneKey: "pane1",
	}}
	var fed bool
	w := &Watcher{
		ledger:       l,
		liveness:     &fakeArchitectLiveness{alive: true},
		notifier:     &fakeArchitectNotifier{},
		userNotifier: &fakeArchitectUserNotifier{},
		feed: func(ctx context.Context, send Notifier, l Ledger, owner string) (int, error) {
			fed = true
			return 1, nil
		},
	}
	if err := w.Tick(context.Background()); err != nil {
		t.Fatalf("Tick with alive pane returned error: %v", err)
	}
	if !fed {
		t.Fatal("Tick did not call feed")
	}
}

// TestArchitectWatcherDeadPane sends exactly one notice across two ticks and skips feed.
func TestArchitectWatcherDeadPane(t *testing.T) {
	l := &fakeArchitectLedger{settings: map[string]string{
		PaneKey: "pane1",
	}}
	n := &fakeArchitectNotifier{}
	u := &fakeArchitectUserNotifier{}
	w := &Watcher{
		ledger:       l,
		liveness:     &fakeArchitectLiveness{alive: false},
		notifier:     n,
		userNotifier: u,
		manager:      "manager1",
		feed: func(ctx context.Context, send Notifier, l Ledger, owner string) (int, error) {
			t.Fatal("feed should not be called when pane is down")
			return 0, nil
		},
	}
	// First tick: should send notice and store architect.down
	if err := w.Tick(context.Background()); err != nil {
		t.Fatalf("first Tick returned error: %v", err)
	}
	if len(n.notifyCalls) != 1 {
		t.Fatalf("expected 1 notify call, got %d", len(n.notifyCalls))
	}
	if len(u.showCalls) != 1 {
		t.Fatalf("expected 1 show call, got %d", len(u.showCalls))
	}
	if u.showCalls[0].title != "anjir2: architect pane is down" {
		t.Fatalf("notification title = %q, want %q", u.showCalls[0].title, "anjir2: architect pane is down")
	}
	if l.settings[downKey] != "pane1" {
		t.Fatalf("expected architect.down to be pane1, got %q", l.settings[downKey])
	}
	// Second tick: should not send another notice
	if err := w.Tick(context.Background()); err != nil {
		t.Fatalf("second Tick returned error: %v", err)
	}
	if len(n.notifyCalls) != 1 {
		t.Fatalf("expected 1 notify call after second tick, got %d", len(n.notifyCalls))
	}
	if len(u.showCalls) != 1 {
		t.Fatalf("expected 1 show call after second tick, got %d", len(u.showCalls))
	}
}

// TestArchitectWatcherRecovery clears architect.down and a second outage sends a second notice.
func TestArchitectWatcherRecovery(t *testing.T) {
	l := &fakeArchitectLedger{settings: map[string]string{
		PaneKey: "pane1",
		downKey: "pane1",
	}}
	n := &fakeArchitectNotifier{}
	u := &fakeArchitectUserNotifier{}
	liveness := &fakeArchitectLiveness{alive: true}
	w := &Watcher{
		ledger:       l,
		liveness:     liveness,
		notifier:     n,
		userNotifier: u,
		manager:      "manager1",
		feed: func(ctx context.Context, send Notifier, l Ledger, owner string) (int, error) {
			return 1, nil
		},
	}
	// First tick: pane is alive, should clear architect.down
	if err := w.Tick(context.Background()); err != nil {
		t.Fatalf("first Tick returned error: %v", err)
	}
	if l.settings[downKey] != "" {
		t.Fatalf("expected architect.down to be cleared, got %q", l.settings[downKey])
	}
	// Second tick: pane is dead, should send notice again
	liveness.alive = false
	if err := w.Tick(context.Background()); err != nil {
		t.Fatalf("second Tick returned error: %v", err)
	}
	if len(n.notifyCalls) != 1 {
		t.Fatalf("expected 1 notify call after recovery and second outage, got %d", len(n.notifyCalls))
	}
	if len(u.showCalls) != 1 {
		t.Fatalf("expected 1 show call after recovery and second outage, got %d", len(u.showCalls))
	}
}

// TestArchitectWatcherNoManager shows notification and returns error when notification also fails.
func TestArchitectWatcherNoManager(t *testing.T) {
	l := &fakeArchitectLedger{settings: map[string]string{
		PaneKey: "pane1",
	}}
	u := &fakeArchitectUserNotifier{}
	w := &Watcher{
		ledger:       l,
		liveness:     &fakeArchitectLiveness{alive: false},
		notifier:     &fakeArchitectNotifier{},
		userNotifier: u,
		manager:      "",
	}
	err := w.Tick(context.Background())
	// Notification should succeed, so no error
	if err != nil {
		t.Fatalf("expected no error when notification succeeds, got %v", err)
	}
	if len(u.showCalls) != 1 {
		t.Fatalf("expected 1 show call, got %d", len(u.showCalls))
	}
	if u.showCalls[0].title != "anjir2: architect pane is down" {
		t.Fatalf("notification title = %q, want %q", u.showCalls[0].title, "anjir2: architect pane is down")
	}
	if l.settings[downKey] != "pane1" {
		t.Fatalf("expected architect.down to be pane1, got %q", l.settings[downKey])
	}
}

// TestArchitectWatcherNoManagerNotificationFails returns error and does not store setting.
func TestArchitectWatcherNoManagerNotificationFails(t *testing.T) {
	l := &fakeArchitectLedger{settings: map[string]string{
		PaneKey: "pane1",
	}}
	u := &fakeArchitectUserNotifier{
		showFunc: func(ctx context.Context, title, body string) error {
			return errors.New("notification boom")
		},
	}
	w := &Watcher{
		ledger:       l,
		liveness:     &fakeArchitectLiveness{alive: false},
		notifier:     &fakeArchitectNotifier{},
		userNotifier: u,
		manager:      "",
	}
	err := w.Tick(context.Background())
	if err == nil || !strings.Contains(err.Error(), "notification boom") {
		t.Fatalf("expected notification boom error, got %v", err)
	}
	// architect.down should NOT be stored when both fail
	if _, ok := l.settings[downKey]; ok {
		t.Fatalf("architect.down should not be stored when both fail, got %q", l.settings[downKey])
	}
}

// TestArchitectWatcherFailedSend does not store architect.down on failed send.
func TestArchitectWatcherFailedSend(t *testing.T) {
	l := &fakeArchitectLedger{settings: map[string]string{
		PaneKey: "pane1",
	}}
	n := &fakeArchitectNotifier{
		notifyFunc: func(ctx context.Context, pane, text string) error {
			return errors.New("transient failure")
		},
	}
	u := &fakeArchitectUserNotifier{}
	w := &Watcher{
		ledger:       l,
		liveness:     &fakeArchitectLiveness{alive: false},
		notifier:     n,
		userNotifier: u,
		manager:      "manager1",
	}
	err := w.Tick(context.Background())
	// Notification should succeed, so no error
	if err != nil {
		t.Fatalf("expected no error when notification succeeds, got %v", err)
	}
	// architect.down should be stored when notification succeeded
	if l.settings[downKey] != "pane1" {
		t.Fatalf("expected architect.down to be pane1, got %q", l.settings[downKey])
	}
}

// TestArchitectWatcherFailedNotification still stores architect.down on manager success.
func TestArchitectWatcherFailedNotification(t *testing.T) {
	l := &fakeArchitectLedger{settings: map[string]string{
		PaneKey: "pane1",
	}}
	n := &fakeArchitectNotifier{}
	u := &fakeArchitectUserNotifier{
		showFunc: func(ctx context.Context, title, body string) error {
			return errors.New("notification transient failure")
		},
	}
	w := &Watcher{
		ledger:       l,
		liveness:     &fakeArchitectLiveness{alive: false},
		notifier:     n,
		userNotifier: u,
		manager:      "manager1",
	}
	err := w.Tick(context.Background())
	// Manager notice succeeded, so no error (notification failure is tolerated)
	if err != nil {
		t.Fatalf("expected no error when manager notice succeeds, got %v", err)
	}
	// architect.down should be stored when manager notice succeeded
	if l.settings[downKey] != "pane1" {
		t.Fatalf("expected architect.down to be pane1, got %q", l.settings[downKey])
	}
}

// TestArchitectWatcherBothFail does not store architect.down and retries next tick.
func TestArchitectWatcherBothFail(t *testing.T) {
	l := &fakeArchitectLedger{settings: map[string]string{
		PaneKey: "pane1",
	}}
	n := &fakeArchitectNotifier{
		notifyFunc: func(ctx context.Context, pane, text string) error {
			return errors.New("manager boom")
		},
	}
	u := &fakeArchitectUserNotifier{
		showFunc: func(ctx context.Context, title, body string) error {
			return errors.New("notification boom")
		},
	}
	w := &Watcher{
		ledger:       l,
		liveness:     &fakeArchitectLiveness{alive: false},
		notifier:     n,
		userNotifier: u,
		manager:      "manager1",
	}
	err := w.Tick(context.Background())
	if err == nil || !strings.Contains(err.Error(), "manager boom") || !strings.Contains(err.Error(), "notification boom") {
		t.Fatalf("expected both errors, got %v", err)
	}
	// architect.down should NOT be stored when both fail
	if _, ok := l.settings[downKey]; ok {
		t.Fatalf("architect.down should not be stored when both fail, got %q", l.settings[downKey])
	}
	// Second tick should try both again
	n.notifyCalls = nil
	u.showCalls = nil
	err = w.Tick(context.Background())
	if err == nil || !strings.Contains(err.Error(), "manager boom") || !strings.Contains(err.Error(), "notification boom") {
		t.Fatalf("second tick expected both errors, got %v", err)
	}
	if len(n.notifyCalls) != 1 {
		t.Fatalf("expected 1 notify call on second tick, got %d", len(n.notifyCalls))
	}
	if len(u.showCalls) != 1 {
		t.Fatalf("expected 1 show call on second tick, got %d", len(u.showCalls))
	}
}

// TestArchitectWatcherNilUserNotifierManagerOK stores architect.down when the
// manager notice succeeds, even though there is no user notifier.
func TestArchitectWatcherNilUserNotifierManagerOK(t *testing.T) {
	l := &fakeArchitectLedger{settings: map[string]string{
		PaneKey: "pane1",
	}}
	n := &fakeArchitectNotifier{}
	w := &Watcher{
		ledger:   l,
		liveness: &fakeArchitectLiveness{alive: false},
		notifier: n,
		manager:  "manager1",
	}
	if err := w.Tick(context.Background()); err != nil {
		t.Fatalf("expected no error when manager notice succeeds, got %v", err)
	}
	if len(n.notifyCalls) != 1 {
		t.Fatalf("expected 1 notify call, got %d", len(n.notifyCalls))
	}
	if l.settings[downKey] != "pane1" {
		t.Fatalf("expected architect.down to be pane1, got %q", l.settings[downKey])
	}
}

// TestArchitectWatcherNilUserNotifierManagerFails treats a nil user notifier as
// a failed notification: no architect.down and an error.
func TestArchitectWatcherNilUserNotifierManagerFails(t *testing.T) {
	l := &fakeArchitectLedger{settings: map[string]string{
		PaneKey: "pane1",
	}}
	n := &fakeArchitectNotifier{
		notifyFunc: func(ctx context.Context, pane, text string) error {
			return errors.New("manager boom")
		},
	}
	w := &Watcher{
		ledger:   l,
		liveness: &fakeArchitectLiveness{alive: false},
		notifier: n,
		manager:  "manager1",
	}
	err := w.Tick(context.Background())
	if err == nil || !strings.Contains(err.Error(), "no user notifier") {
		t.Fatalf("expected error mentioning no user notifier, got %v", err)
	}
	if _, ok := l.settings[downKey]; ok {
		t.Fatalf("architect.down should not be stored when both fail, got %q", l.settings[downKey])
	}
}

// TestArchitectWatcherNilUserNotifierNoManager treats a nil user notifier with
// no manager pane as a double failure: no architect.down and an error.
func TestArchitectWatcherNilUserNotifierNoManager(t *testing.T) {
	l := &fakeArchitectLedger{settings: map[string]string{
		PaneKey: "pane1",
	}}
	w := &Watcher{
		ledger:   l,
		liveness: &fakeArchitectLiveness{alive: false},
		notifier: &fakeArchitectNotifier{},
		manager:  "",
	}
	err := w.Tick(context.Background())
	if err == nil {
		t.Fatal("expected an error when there is no manager pane and no user notifier")
	}
	if _, ok := l.settings[downKey]; ok {
		t.Fatalf("architect.down should not be stored when both fail, got %q", l.settings[downKey])
	}
}

// TestArchitectWatcherNilUserNotifierRetriesAndTells runs after a failed tick
// with a nil user notifier: a second tick with a working manager notifier tells
// the outage and stores architect.down.
func TestArchitectWatcherNilUserNotifierRetriesAndTells(t *testing.T) {
	l := &fakeArchitectLedger{settings: map[string]string{
		PaneKey: "pane1",
	}}
	failing := &fakeArchitectNotifier{
		notifyFunc: func(ctx context.Context, pane, text string) error {
			return errors.New("manager boom")
		},
	}
	w := &Watcher{
		ledger:   l,
		liveness: &fakeArchitectLiveness{alive: false},
		notifier: failing,
		manager:  "manager1",
	}
	if err := w.Tick(context.Background()); err == nil {
		t.Fatal("first Tick expected an error")
	}
	if _, ok := l.settings[downKey]; ok {
		t.Fatalf("architect.down should not be stored after failed tick, got %q", l.settings[downKey])
	}

	working := &fakeArchitectNotifier{}
	w.notifier = working
	if err := w.Tick(context.Background()); err != nil {
		t.Fatalf("second Tick returned error: %v", err)
	}
	if len(working.notifyCalls) != 1 {
		t.Fatalf("expected 1 notify call on second tick, got %d", len(working.notifyCalls))
	}
	if l.settings[downKey] != "pane1" {
		t.Fatalf("expected architect.down to be pane1 after second tick, got %q", l.settings[downKey])
	}
}
