package seat

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

// fakeNotify records each run of the notify command: its argv and environment.
// err is returned by every run.
type fakeNotify struct {
	calls []notifyCall
	err   error
}

type notifyCall struct {
	argv []string
	env  []string
}

func (f *fakeNotify) run(_ context.Context, argv, env []string) error {
	f.calls = append(f.calls, notifyCall{
		argv: append([]string(nil), argv...),
		env:  append([]string(nil), env...),
	})
	return f.err
}

// notifyFixture is a seat observer over fake panes, a fake ledger and a fake
// notify runner. The clock moves 30 seconds per tick.
type notifyFixture struct {
	panes    *fakeSeatPanes
	settings *fakeSeatSettings
	rows     *fakeJobRows
	run      *fakeNotify
	obs      *Seats
	now      time.Time
	warnings []string
}

func newNotifyFixture(cmd string) *notifyFixture {
	f := &notifyFixture{
		panes: &fakeSeatPanes{
			sessions: map[string]herdr.PaneSession{
				"p-manager":   {Exists: true, Agent: "claude", Status: "working"},
				"p-architect": {Exists: true, Agent: "claude", Status: "working"},
			},
			errs: map[string]error{},
		},
		settings: &fakeSeatSettings{values: map[string]string{
			"manager.pane":   "p-manager",
			"architect.pane": "p-architect",
		}},
		rows: &fakeJobRows{},
		run:  &fakeNotify{},
		now:  time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC),
	}
	f.obs = New(Config{
		Panes:    f.panes,
		Settings: f.settings,
		Seats:    DefaultSeats("manager", "manager.pane", "architect", "architect.pane"),
		Rows:     f.rows,
	})
	f.obs.WithNotify(cmd, f.run.run)
	return f
}

// set gives a seat's pane the status (the pane exists and runs claude).
func (f *notifyFixture) set(pane, status string) {
	f.panes.sessions[pane] = herdr.PaneSession{Exists: true, Agent: "claude", Status: status}
}

// tick moves the clock and runs one ObserveBlocked step.
func (f *notifyFixture) tick() {
	f.now = f.now.Add(30 * time.Second)
	f.obs.ObserveBlocked(context.Background(), f.now, &f.warnings)
}

// message is the message of a seat's episode, as the command gets it.
func message(seat string) string {
	return "anjir2: " + seat + " waits for the user (dialog open)"
}

// TestNotifyRunsOnceAtStartOfBlockedEpisode is (b): a blocked seat with the
// command set runs it once, with the split command and the message as the last
// argument, and the two environment variables.
func TestNotifyRunsOnceAtStartOfBlockedEpisode(t *testing.T) {
	f := newNotifyFixture(`notify-tool --title "anjir2 alert"`)
	f.set("p-manager", "blocked")
	f.tick()
	if len(f.run.calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(f.run.calls))
	}
	call := f.run.calls[0]
	wantArgv := []string{"notify-tool", "--title", "anjir2 alert", message("manager")}
	if strings.Join(call.argv, "|") != strings.Join(wantArgv, "|") {
		t.Errorf("argv = %q, want %q", call.argv, wantArgv)
	}
	wantEnv := []string{"ANJIR2_NOTIFY_SEAT=manager", "ANJIR2_NOTIFY_MESSAGE=" + message("manager")}
	if strings.Join(call.env, "|") != strings.Join(wantEnv, "|") {
		t.Errorf("env = %q, want %q", call.env, wantEnv)
	}
	if len(f.rows.rows) != 0 || len(f.warnings) != 0 {
		t.Errorf("a success wrote rows %v or warnings %v", f.rows.rows, f.warnings)
	}
}

// TestNotifyNotRepeatedWhileBlocked is (c): the ticks that follow, while the
// seat stays blocked, run nothing.
func TestNotifyNotRepeatedWhileBlocked(t *testing.T) {
	f := newNotifyFixture("notify-tool")
	f.set("p-manager", "blocked")
	for i := 0; i < 5; i++ {
		f.tick()
	}
	if len(f.run.calls) != 1 {
		t.Errorf("calls over 5 blocked ticks = %d, want 1", len(f.run.calls))
	}
}

// TestNotifyNewEpisodeAfterIdle is (d): idle ends the episode, and blocked
// again starts a new one that runs the command once more.
func TestNotifyNewEpisodeAfterIdle(t *testing.T) {
	f := newNotifyFixture("notify-tool")
	f.set("p-manager", "blocked")
	f.tick()
	f.set("p-manager", "idle")
	f.tick()
	if len(f.run.calls) != 1 {
		t.Fatalf("calls after idle = %d, want 1", len(f.run.calls))
	}
	f.set("p-manager", "blocked")
	f.tick()
	if len(f.run.calls) != 2 {
		t.Errorf("calls after the second blocked = %d, want 2", len(f.run.calls))
	}
}

// TestNotifyOtherStatusesEndEpisode is (e): done, working and unknown end an
// episode, so each one followed by blocked starts a new episode.
func TestNotifyOtherStatusesEndEpisode(t *testing.T) {
	for _, status := range []string{"done", "working", "unknown"} {
		t.Run(status, func(t *testing.T) {
			f := newNotifyFixture("notify-tool")
			f.set("p-manager", "blocked")
			f.tick()
			f.set("p-manager", status)
			f.tick()
			f.set("p-manager", "blocked")
			f.tick()
			if len(f.run.calls) != 2 {
				t.Errorf("calls with %s between = %d, want 2", status, len(f.run.calls))
			}
		})
	}
}

// TestNotifyPaneGoneEndsEpisode covers a pane herdr no longer knows: it is not
// blocked, so it ends the episode, like any other status.
func TestNotifyPaneGoneEndsEpisode(t *testing.T) {
	f := newNotifyFixture("notify-tool")
	f.set("p-manager", "blocked")
	f.tick()
	f.panes.sessions["p-manager"] = herdr.PaneSession{Exists: false}
	f.tick()
	f.set("p-manager", "blocked")
	f.tick()
	if len(f.run.calls) != 2 {
		t.Errorf("calls = %d, want 2", len(f.run.calls))
	}
}

// TestNotifySeatsHaveIndependentEpisodes is (f): the manager and the architect
// each start and end their own episode, and each message names its own seat.
func TestNotifySeatsHaveIndependentEpisodes(t *testing.T) {
	f := newNotifyFixture("notify-tool")
	f.set("p-manager", "blocked")
	f.set("p-architect", "blocked")
	f.tick()
	if len(f.run.calls) != 2 {
		t.Fatalf("calls with both blocked = %d, want 2", len(f.run.calls))
	}
	if got := f.run.calls[0].argv[len(f.run.calls[0].argv)-1]; got != message("manager") {
		t.Errorf("first message = %q, want the manager's", got)
	}
	if got := f.run.calls[1].argv[len(f.run.calls[1].argv)-1]; got != message("architect") {
		t.Errorf("second message = %q, want the architect's", got)
	}
	if f.run.calls[1].env[0] != "ANJIR2_NOTIFY_SEAT=architect" {
		t.Errorf("architect env = %q, want the architect seat", f.run.calls[1].env)
	}

	// The manager's episode ends; the architect's goes on and runs nothing.
	f.set("p-manager", "idle")
	f.tick()
	f.tick()
	if len(f.run.calls) != 2 {
		t.Errorf("calls after the manager went idle = %d, want 2", len(f.run.calls))
	}
	// The manager blocks again: only the manager's new episode runs.
	f.set("p-manager", "blocked")
	f.tick()
	if len(f.run.calls) != 3 {
		t.Fatalf("calls after the manager blocked again = %d, want 3", len(f.run.calls))
	}
	if f.run.calls[2].env[0] != "ANJIR2_NOTIFY_SEAT=manager" {
		t.Errorf("third env = %q, want the manager seat", f.run.calls[2].env)
	}
}

// TestNotifyOffRunsAndWritesNothing is (g): an absent (empty or blank) command
// runs nothing and writes nothing, however long the seats are blocked.
func TestNotifyOffRunsAndWritesNothing(t *testing.T) {
	for _, cmd := range []string{"", "   "} {
		f := newNotifyFixture(cmd)
		f.set("p-manager", "blocked")
		f.set("p-architect", "blocked")
		f.tick()
		f.tick()
		if len(f.run.calls) != 0 || len(f.rows.rows) != 0 || len(f.warnings) != 0 {
			t.Errorf("cmd %q: calls %d, rows %v, warnings %v; want none", cmd, len(f.run.calls), f.rows.rows, f.warnings)
		}
	}
}

// TestNotifyFailureIsOneEventPerEpisode is (h): a failing run writes exactly one
// watchdog event per episode, and the tick goes on to the next seat.
func TestNotifyFailureIsOneEventPerEpisode(t *testing.T) {
	f := newNotifyFixture("notify-tool")
	f.run.err = errors.New("exit status 3")
	f.set("p-manager", "blocked")
	f.set("p-architect", "blocked")
	f.tick()
	if len(f.run.calls) != 2 {
		t.Fatalf("calls = %d, want the architect to run after the manager failed", len(f.run.calls))
	}
	want := []string{
		"|watchdog notify: manager command failed: exit status 3",
		"|watchdog notify: architect command failed: exit status 3",
	}
	got := []string{}
	for _, r := range f.rows.rows {
		got = append(got, r.pane+" "+r.text)
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("rows = %q, want %q", got, want)
	}
	if len(f.warnings) != 0 {
		t.Errorf("warnings = %v, want none: a failed run is an event", f.warnings)
	}

	// Still blocked: no retry and no second event.
	f.tick()
	f.tick()
	if len(f.run.calls) != 2 || len(f.rows.rows) != 2 {
		t.Errorf("after blocked ticks: calls %d, rows %d; want 2 and 2", len(f.run.calls), len(f.rows.rows))
	}

	// A new episode runs the command again and, failing again, writes one more.
	f.set("p-manager", "idle")
	f.tick()
	f.set("p-manager", "blocked")
	f.tick()
	if len(f.run.calls) != 3 || len(f.rows.rows) != 3 {
		t.Errorf("after a new episode: calls %d, rows %d; want 3 and 3", len(f.run.calls), len(f.rows.rows))
	}
}

// TestNotifyFailureTextIsCut checks the event line: the error text is cut to 120
// runes.
func TestNotifyFailureTextIsCut(t *testing.T) {
	f := newNotifyFixture("notify-tool")
	f.run.err = errors.New(strings.Repeat("é", 200))
	f.set("p-manager", "blocked")
	f.tick()
	if len(f.rows.rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(f.rows.rows))
	}
	want := "notify: manager command failed: " + strings.Repeat("é", 120)
	if f.rows.rows[0].text != want {
		t.Errorf("line = %q, want %q", f.rows.rows[0].text, want)
	}
}

// TestNotifyRowWriteFailureIsWarning: a failed event write is one warning, and
// the tick goes on.
func TestNotifyRowWriteFailureIsWarning(t *testing.T) {
	f := newNotifyFixture("notify-tool")
	f.run.err = errors.New("boom")
	f.rows.err = errors.New("ledger closed")
	f.set("p-manager", "blocked")
	f.tick()
	if len(f.warnings) != 1 || !strings.Contains(f.warnings[0], "ledger closed") {
		t.Errorf("warnings = %v, want the ledger error once", f.warnings)
	}
}

// TestNotifyUnreadStatusKeepsEpisode: a status that cannot be read is no status,
// so the episode neither starts nor ends on it.
func TestNotifyUnreadStatusKeepsEpisode(t *testing.T) {
	f := newNotifyFixture("notify-tool")
	f.set("p-manager", "blocked")
	f.tick()
	f.panes.errs["p-manager"] = errors.New("herdr down")
	f.tick()
	delete(f.panes.errs, "p-manager")
	f.tick()
	if len(f.run.calls) != 1 {
		t.Errorf("calls = %d, want 1: the read error must not end the episode", len(f.run.calls))
	}
	if len(f.warnings) != 1 {
		t.Errorf("warnings = %v, want the read error once", f.warnings)
	}
}

// TestNotifyShellCharactersAreNotInterpreted is (i): the command is split into
// argv and run without a shell, so shell syntax in it is words, not commands.
// The message is one argument of its own.
func TestNotifyShellCharactersAreNotInterpreted(t *testing.T) {
	f := newNotifyFixture(`notify "x; rm -rf /" $(echo hi) | cat`)
	f.set("p-manager", "blocked")
	f.tick()
	if len(f.run.calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(f.run.calls))
	}
	argv := f.run.calls[0].argv
	want := []string{"notify", "x; rm -rf /", "$(echo", "hi)", "|", "cat", message("manager")}
	if strings.Join(argv, "\x00") != strings.Join(want, "\x00") {
		t.Errorf("argv = %q, want %q", argv, want)
	}
	if argv[0] == "sh" || argv[0] == "/bin/sh" || argv[0] == "bash" || argv[0] == "zsh" {
		t.Errorf("argv[0] = %q: the command must not run through a shell", argv[0])
	}
}

// TestNotifyNilPiecesDoNothing is (j): a nil observer, a nil runner, and a
// missing pane source or settings each do nothing and do not panic.
func TestNotifyNilPiecesDoNothing(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)

	var nilObs *Seats
	var w []string
	nilObs.ObserveBlocked(ctx, now, &w)

	run := &fakeNotify{}
	noRunner := New(Config{
		Panes:    &fakeSeatPanes{sessions: map[string]herdr.PaneSession{"p-manager": {Exists: true, Status: "blocked"}}, errs: map[string]error{}},
		Settings: &fakeSeatSettings{values: map[string]string{"manager.pane": "p-manager"}},
		Seats:    DefaultSeats("manager", "manager.pane", "architect", "architect.pane"),
	})
	noRunner.WithNotify("notify-tool", nil)
	noRunner.ObserveBlocked(ctx, now, &w)

	noPanes := New(Config{
		Settings: &fakeSeatSettings{values: map[string]string{"manager.pane": "p-manager"}},
		Seats:    DefaultSeats("manager", "manager.pane", "architect", "architect.pane"),
	})
	noPanes.WithNotify("notify-tool", run.run)
	noPanes.ObserveBlocked(ctx, now, &w)

	noSettings := New(Config{
		Panes: &fakeSeatPanes{sessions: map[string]herdr.PaneSession{"p-manager": {Exists: true, Status: "blocked"}}, errs: map[string]error{}},
		Seats: DefaultSeats("manager", "manager.pane", "architect", "architect.pane"),
	})
	noSettings.WithNotify("notify-tool", run.run)
	noSettings.ObserveBlocked(ctx, now, &w)

	if len(run.calls) != 0 || len(w) != 0 {
		t.Errorf("calls = %d, warnings = %v; want none", len(run.calls), w)
	}
}

// TestExecNotifyRejectsBadArgv: the real runner refuses an empty argv and a
// command that does not exist, and both are errors, not panics. Neither starts
// a process.
func TestExecNotifyRejectsBadArgv(t *testing.T) {
	if err := ExecNotify(context.Background(), nil, nil); err == nil {
		t.Error("empty argv: want an error")
	}
	if err := ExecNotify(context.Background(), []string{"anjir2-no-such-notify-command"}, nil); err == nil {
		t.Error("missing command: want an error")
	}
}
