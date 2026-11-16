package seat

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota"
)

// The blocked-episode notice (D-75 Q2). When a seat pane's agent is blocked on a
// dialog, the user is told once by the command the project sets in notify_cmd.
// The command is empty by default, so nothing leaves the machine unless the user
// sets it. An episode of a seat starts when its status becomes blocked and ends
// when it becomes anything else; the command runs at the start only. The episode
// state lives in memory: a restarted watchdog starts a new episode. A failed run
// is one watchdog event per episode and never an error of the tick.
//
// Watchdog mode: the notice runs in every mode, dry-run included. It informs the
// user and acts on no task, like the job notices and the queued delivery.

const (
	// statusBlocked is the herdr agent status of a pane that waits on a dialog.
	statusBlocked = "blocked"
	// notifyTimeout bounds one run of the notify command.
	notifyTimeout = 10 * time.Second
	// notifyWaitDelay is how long a run waits for the output pipes to close after
	// the command exited; a background child may keep them open.
	notifyWaitDelay = 2 * time.Second
	// notifyErrRunes bounds the error text of a failed run in its event.
	notifyErrRunes = 120
)

// NotifyRunner runs argv without a shell, with env appended to the environment.
// ExecNotify is the real one; a test passes a fake.
type NotifyRunner func(ctx context.Context, argv []string, env []string) error

// WithNotify turns on the blocked-episode notice. cmd is the notify_cmd of the
// project and run runs it. An empty cmd or a nil run leaves it off.
func (o *Seats) WithNotify(cmd string, run NotifyRunner) {
	if o.blocked == nil {
		o.blocked = map[string]bool{}
	}
	o.notifyCmd = cmd
	o.notifyRun = run
}

// ObserveBlocked runs the notify command once at the start of each blocked
// episode of a seat pane, manager first, and tracks when each episode ends. now
// is the tick time; episodes do not depend on it. It never fails the tick: an
// unread status is a warning and keeps the episode as it was. A nil Seats, an
// empty notify_cmd or a nil runner does nothing.
func (o *Seats) ObserveBlocked(ctx context.Context, now time.Time, warnings *[]string) {
	if o == nil || strings.TrimSpace(o.notifyCmd) == "" || o.notifyRun == nil || o.seatPanes == nil || o.settings == nil {
		return
	}
	for _, s := range o.seats {
		o.observeBlockedSeat(ctx, s, warnings)
	}
}

// observeBlockedSeat reads one seat's status and moves its episode state. The
// state changes before the command runs, so a failed run cannot start the
// episode again.
func (o *Seats) observeBlockedSeat(ctx context.Context, s Seat, warnings *[]string) {
	pane, ok, err := o.settings.Setting(s.PaneKey)
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s blocked check: %v", s.Name, err))
		return
	}
	blocked := false
	if ok && pane != "" {
		ps, err := o.seatPanes.PaneSession(ctx, pane)
		if err != nil {
			o.warnOnce(warnings, fmt.Sprintf("seat %s pane %s: %v", s.Name, pane, err))
			return
		}
		blocked = ps.Exists && ps.Status == statusBlocked
	}
	if blocked == o.blocked[s.Name] {
		return
	}
	o.blocked[s.Name] = blocked
	if blocked {
		o.notifyEpisode(ctx, s, warnings)
	}
}

// notifyEpisode runs the notify command for the start of a seat's episode. The
// message names the seat only; the dialog's own text never goes into it. A
// failed run writes one watchdog event; a success writes nothing.
func (o *Seats) notifyEpisode(ctx context.Context, s Seat, warnings *[]string) {
	msg := fmt.Sprintf("anjir2: %s waits for the user (dialog open)", s.Name)
	env := []string{"ANJIR2_NOTIFY_SEAT=" + s.Name, "ANJIR2_NOTIFY_MESSAGE=" + msg}
	if err := o.runNotify(ctx, msg, env); err != nil {
		line := fmt.Sprintf("notify: %s command failed: %s", s.Name, truncateRunes(err.Error(), notifyErrRunes))
		if err := o.writeTasklessRow("watchdog", line); err != nil {
			o.warnOnce(warnings, fmt.Sprintf("seat %s notify row: %v", s.Name, err))
		}
	}
}

// runNotify splits notify_cmd into argv without a shell and runs it with msg as
// one extra last argument. The message is an argument, never part of a shell
// string.
func (o *Seats) runNotify(ctx context.Context, msg string, env []string) error {
	argv, err := quota.SplitArgv(o.notifyCmd)
	if err != nil {
		return err
	}
	return o.notifyRun(ctx, append(argv, msg), env)
}

// ExecNotify runs argv without a shell, with the extra environment appended to
// the parent's, and a 10 second timeout. Its output is discarded. It is the real
// NotifyRunner.
func ExecNotify(ctx context.Context, argv []string, env []string) error {
	if len(argv) == 0 {
		return errors.New("empty command")
	}
	ctx, cancel := context.WithTimeout(ctx, notifyTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = append(cmd.Environ(), env...)
	cmd.WaitDelay = notifyWaitDelay
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("timed out after %s", notifyTimeout)
		}
		return err
	}
	return nil
}
