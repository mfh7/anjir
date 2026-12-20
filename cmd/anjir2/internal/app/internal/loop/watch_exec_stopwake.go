package loop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
)

// executeStopWake carries out one STOPWAKE wake action: it records the
// truncated wake row first, prompts the manager pane with the whole wake
// text, and spends the attempt on a nil Prompt error (herdr's enqueue on a
// busy input line included). A failed Prompt records the manager-wake-failed
// sibling and keeps the attempts unchanged with the failure row's ledger time
// as the pacing clock. The mark store is best-effort: a lost mark leaves the
// observer's recount of the wake rows.
func (e *Executor) executeStopWake(ctx context.Context, action watchdog.Action) error {
	manager, ok := e.managerPane()
	if manager == "" {
		return nil
	}
	if !ok {
		if e.Warn != nil {
			e.Warn(fmt.Sprintf("manager nudge refused: manager.pane %s is the architect pane", manager))
		}
		return nil
	}
	if e.Settings == nil {
		return fmt.Errorf("manager wake: no setting store")
	}
	line := withMarkers(fmt.Sprintf("%s %s %s", watchdog.EventManagerWake, manager, watchdog.ManagerWakeText), 0, e.DryRun)
	if err := e.recordFirst(ctx, action.Task, "watchdog", line); err != nil {
		return err
	}
	rowTime, haveRowTime := e.latestTasklessTime()
	attempts, _, escalated, _ := e.stopWakeMarkState(action.WakePeriod)
	if e.DryRun {
		if haveRowTime {
			e.storeStopWakeMark(action.WakePeriod, attempts+1, rowTime, escalated)
		}
		return nil
	}
	if err := e.Prompter.Prompt(ctx, manager, watchdog.ManagerWakeText); err != nil {
		if ferr := e.recordEffectFailure(ctx, action.Task, manager, watchdog.EventManagerWake, 0, err); ferr != nil {
			return ferr
		}
		if failTime, ok := e.latestTasklessTime(); ok {
			e.storeStopWakeMark(action.WakePeriod, attempts, failTime, escalated)
		}
		return err
	}
	if haveRowTime {
		e.storeStopWakeMark(action.WakePeriod, attempts+1, rowTime, escalated)
	}
	return nil
}

// executeStopWakeEscalate carries out the exhausted-wakes escalate of one idle
// episode, at most once per episode: a mark fourth field, or a taskless row
// with the same escalation key at or after the episode start (a recovery that
// retries the mark store), stops it. Otherwise it writes the escalate row and
// notify, keeping the row on a failed notify, and stores the row's time.
func (e *Executor) executeStopWakeEscalate(ctx context.Context, action watchdog.Action) error {
	if e.Settings == nil || e.Seats == nil {
		return fmt.Errorf("stopwake-escalate: no setting store")
	}
	value, _, err := e.Seats.Setting(managerWokenSinceKey)
	if err != nil {
		return fmt.Errorf("read %s: %w", managerWokenSinceKey, err)
	}
	attempts, last, ok := parseWakeMark(value, action.WakePeriod)
	escalated := time.Time{}
	if ok {
		if f := strings.Split(value, "|"); f[3] != "" {
			escalated, _ = time.Parse(time.RFC3339, f[3])
		}
	}
	if !escalated.IsZero() {
		return nil
	}
	line := withMarkers(fmt.Sprintf("%s %s: %s", action.Task, "manager", action.Reason), 0, e.DryRun)
	since := action.WakePeriod.Truncate(time.Second)
	events, err := e.Recorder.Events("")
	if err != nil {
		return fmt.Errorf("read taskless rows: %w", err)
	}
	want := escalationKeyOf(line)
	for _, ev := range events {
		if ev.Kind != "escalate" || escalationKeyOf(ev.Line) != want {
			continue
		}
		t, perr := time.Parse(time.RFC3339, ev.Time)
		if perr != nil {
			// An unreadable row time cannot date the row; the same reason is
			// treated as the episode's escalate, never repeated.
			return nil
		}
		if t.Before(since) {
			continue
		}
		e.storeStopWakeMark(action.WakePeriod, attempts, last, t)
		return nil
	}
	if err := e.recordFirst(ctx, action.Task, "escalate", line); err != nil {
		return err
	}
	rowTime, haveRowTime := e.latestTasklessTime()
	if !e.DryRun {
		notifyLine := fmt.Sprintf("anjir2: %s needs you: %s (anjir2 show %s)", action.Task, action.Reason, action.Task)
		if err := e.notify(ctx, e.Manager, notifyLine); err != nil {
			errText := truncateRunes(err.Error(), 120)
			_ = e.Recorder.AddEvent(action.Task, "watchdog", withMarkers(fmt.Sprintf("escalate-failed %s %s: %s", action.Task, "manager", errText), 0, e.DryRun))
			if haveRowTime {
				e.storeStopWakeMark(action.WakePeriod, attempts, last, rowTime)
			}
			return err
		}
	}
	if haveRowTime {
		e.storeStopWakeMark(action.WakePeriod, attempts, last, rowTime)
	}
	return nil
}

// stopWakeMarkState reads the stored wake mark for the episode; an unusable or
// other-episode mark reads as no state.
func (e *Executor) stopWakeMarkState(period time.Time) (attempts int, last, escalated time.Time, ok bool) {
	if e.Seats == nil {
		return 0, time.Time{}, time.Time{}, false
	}
	value, _, err := e.Seats.Setting(managerWokenSinceKey)
	a, l, valid := parseWakeMark(value, period)
	if err != nil || !valid {
		return 0, time.Time{}, time.Time{}, false
	}
	f := strings.Split(value, "|")
	if f[3] != "" {
		escalated, _ = time.Parse(time.RFC3339, f[3])
	}
	return a, l, escalated, true
}

// storeStopWakeMark stores the four-field wake mark (whole-second ledger row
// times, the contract parseWakeMark reads), best-effort: the recount stands in.
func (e *Executor) storeStopWakeMark(period time.Time, attempts int, last, escalated time.Time) {
	value := fmt.Sprintf("%s|%d|%s|%s", period.UTC().Format(time.RFC3339), attempts, formatWakeTime(last), formatWakeTime(escalated))
	_ = e.Settings.SetSetting(managerWokenSinceKey, value)
}

// formatWakeTime formats a mark time as whole-second RFC3339; zero is empty.
func formatWakeTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// latestTasklessTime returns the ledger time of the newest taskless row, never
// the executor's clock; ok is false when the rows cannot be read or parsed.
func (e *Executor) latestTasklessTime() (time.Time, bool) {
	events, err := e.Recorder.Events("")
	if err != nil || len(events) == 0 {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, events[len(events)-1].Time)
	return t.UTC(), err == nil
}
