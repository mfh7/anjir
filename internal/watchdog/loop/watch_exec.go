package loop

import (
	"context"
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/decide"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/watchdog"
)

// Executor turns Actions from watchdog.Evaluate into effects and ledger rows.
// It starts no loop: the watchdog command (internal/app/watchdog.go) does.
//
// Interfaces (fakes for testing):
//   - PanePrompter: Prompt(ctx, pane, text string) error
//   - PaneKeys: SendKeys(ctx, pane string, keys ...string) error
//   - Notifier: Notify(ctx, pane, text string) error
//   - EventRecorder: AddEvent(task, kind, line string) error; LastEvent(task, kind string) (string, bool, error); EventLines(kind, prefix string) ([]string, error); Events(task string) ([]ledger.Event, error)
//
// Real adapters: the interfaces below are satisfied directly by *herdr.Client
// (Prompt, SendKeys, Notify) and *ledger.Ledger (AddEvent, LastEvent), so the
// loop of the next ticket wires those values in without any wrapper.
type Executor struct {
	Prompter PanePrompter
	Sender   PaneKeys
	Notify   Notifier
	Recorder EventRecorder
	// Settings stores manager.nudged-after once a nudge after a finished task is
	// carried out (D-10). Required only for an action with a FinishedID.
	Settings SettingWriter
	Chain    decide.Chain
	Manager  string // manager pane id; used only when Seats is nil
	// Seats, when set, is read at nudge time for the manager and architect
	// panes (settings manager.pane and architect.pane), so a manager pane that
	// changed while the watchdog runs is never nudged by its old id. *ledger.Ledger
	// satisfies it directly.
	Seats SeatSettings
	// Warn receives one line when a manager nudge is refused. May be nil.
	Warn   func(string)
	DryRun bool

	// mdlg is the memory of the manager dialog step (watch_exec_decide.go); it
	// lives only in memory, like the observer's.
	mdlg managerDialogMemory
}

// SeatSettings reads ledger settings.
type SeatSettings interface {
	Setting(key string) (value string, ok bool, err error)
}

const (
	execManagerPaneKey   = "manager.pane"
	execArchitectPaneKey = "architect.pane"
)

// managerPane resolves the manager pane now. An empty value means no manager.
// The second result is false when the pane is the architect's: a manager nudge
// must never reach the architect.
func (e *Executor) managerPane() (string, bool) {
	if e.Seats == nil {
		return e.Manager, true
	}
	manager, _, err := e.Seats.Setting(execManagerPaneKey)
	if err != nil || manager == "" {
		return "", true
	}
	architect, _, err := e.Seats.Setting(execArchitectPaneKey)
	if err != nil {
		// Cannot prove the pane is not the architect's: do not send.
		return "", true
	}
	if architect != "" && architect == manager {
		return manager, false
	}
	return manager, true
}

// SettingWriter stores a ledger setting. *ledger.Ledger satisfies it directly.
type SettingWriter interface {
	SetSetting(key, value string) error
}

// PanePrompter prompts an agent in a pane.
type PanePrompter interface {
	Prompt(ctx context.Context, pane, text string) error
}

// PaneKeys sends keys to a pane.
type PaneKeys interface {
	SendKeys(ctx context.Context, pane string, keys ...string) error
}

// Notifier notifies the manager pane.
type Notifier interface {
	Notify(ctx context.Context, pane, text string) error
}

// EventRecorder records events to the ledger and reads them back. Events is
// required, not optional: the executor must be able to read a task's rows in
// order for the decide and escalate dedupe, so a recorder that cannot list
// them cannot be wired in. *ledger.Ledger satisfies it directly.
type EventRecorder interface {
	AddEvent(task, kind, line string) error
	LastEvent(task, kind string) (string, bool, error)
	EventLines(kind, prefix string) ([]string, error)
	Events(task string) ([]ledger.Event, error)
}

// Apply runs every action of one tick in order and returns the first error.
// It is the loop's executor side: one call per tick.
func (e *Executor) Apply(ctx context.Context, actions []watchdog.Action) error {
	for _, action := range actions {
		if err := e.Execute(ctx, action); err != nil {
			return err
		}
	}
	return nil
}

// Execute performs one action and returns an error if it fails.
// It follows the "record first, act second" rule: the ledger row is written
// before the effect; if the effect fails the row stays (the cap is consumed)
// and a second row "<prefix>-failed <pane>: <error text cut to 120 runes>"
// is written; if the ledger write fails the effect is NOT performed and the
// error is returned.
func (e *Executor) Execute(ctx context.Context, action watchdog.Action) error {
	switch action.Kind {
	case "none":
		return nil
	case "relaunch":
		return e.executeRelaunch(ctx, action)
	case "nudge":
		return e.executeNudge(ctx, action)
	case "resume":
		return e.executeResume(ctx, action)
	case "switch-model":
		return e.executeSwitchModel(ctx, action)
	case "decide":
		return e.executeDecide(ctx, action)
	case "answer":
		return e.executeAnswer(ctx, action)
	case "escalate":
		return e.executeEscalate(ctx, action)
	default:
		return e.executeUnknown(ctx, action)
	}
}

// executeRelaunch writes the row and notes it needs the flow.
// relaunch and switch-model are NOT automated in this ticket (they need the
// flow's launch context): write the row with the prefix and a line saying
// "needs the flow: handed to the user", and Notify the manager pane.
func (e *Executor) executeRelaunch(ctx context.Context, action watchdog.Action) error {
	line := withMarkers(fmt.Sprintf("%s %s needs the flow: handed to the user", watchdog.EventRelaunch, action.Pane), action.RunID, e.DryRun)
	if err := e.recordFirst(ctx, action.Task, "watchdog", line); err != nil {
		return err
	}
	if e.DryRun {
		return nil
	}
	if err := e.notify(ctx, e.Manager, fmt.Sprintf("anjir2: %s %s: needs the flow: handed to the user", action.Task, action.Pane)); err != nil {
		_ = e.recordEffectFailure(ctx, action.Task, action.Pane, watchdog.EventRelaunch, action.RunID, err)
		return err
	}
	return nil
}

// executeNudge prompts the pane with a fixed text.
// For a manager nudge (Action.Pane empty, Text "what next?"): Prompt the
// MANAGER pane with Action.Text, row prefix EventManagerNudge.
// A manager nudge after a finished task (Action.FinishedID set, D-10) stores
// manager.nudged-after once it is carried out: after the send, or after the row
// in dry-run, where the row is the only trace. A failed send stores nothing, so
// the next tick retries it.
func (e *Executor) executeNudge(ctx context.Context, action watchdog.Action) error {
	var pane, line, promptText string
	var prefix string

	if action.Pane == "" {
		// Manager nudge. Without a manager pane there is nobody to nudge, so
		// nothing is written and the cap stays free.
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
		pane = manager
		prefix = watchdog.EventManagerNudge
		promptText = action.Text
		line = fmt.Sprintf("%s %s %s", prefix, pane, promptText)
	} else {
		// Regular nudge
		pane = action.Pane
		prefix = watchdog.EventNudge
		promptText = "you went idle without filing a report; if your work is done, file the report with the report command from your first instructions, otherwise continue"
		line = fmt.Sprintf("%s %s %s", prefix, pane, promptText)
	}

	// Without a setting store the once-only mark could not be kept, so the
	// nudge is refused before anything is written or sent.
	if action.FinishedID != "" && e.Settings == nil {
		return fmt.Errorf("nudge after %s: no setting store", action.FinishedID)
	}

	line = withMarkers(line, action.RunID, e.DryRun)
	if err := e.recordFirst(ctx, action.Task, "watchdog", line); err != nil {
		return err
	}
	if e.DryRun {
		return e.markFinished(action)
	}
	if err := e.Prompter.Prompt(ctx, pane, promptText); err != nil {
		// Record the failure row, then return the original error
		_ = e.recordEffectFailure(ctx, action.Task, pane, prefix, action.RunID, err)
		return err
	}
	return e.markFinished(action)
}

// markFinished stores manager.nudged-after as the finished task of a nudge, so
// the observer does not nudge for that task again. An action with no FinishedID
// stores nothing.
func (e *Executor) markFinished(action watchdog.Action) error {
	if action.FinishedID == "" {
		return nil
	}
	if err := e.Settings.SetSetting(managerNudgedAfterKey, action.FinishedID); err != nil {
		return fmt.Errorf("store %s: %w", managerNudgedAfterKey, err)
	}
	return nil
}

// executeResume prompts the pane with a fixed text.
func (e *Executor) executeResume(ctx context.Context, action watchdog.Action) error {
	promptText := "continue where you left off; when done, file your report"
	line := withMarkers(fmt.Sprintf("%s %s %s", watchdog.EventResume, action.Pane, promptText), action.RunID, e.DryRun)
	if err := e.recordFirst(ctx, action.Task, "watchdog", line); err != nil {
		return err
	}
	if e.DryRun {
		return nil
	}
	if err := e.Prompter.Prompt(ctx, action.Pane, promptText); err != nil {
		// Record the failure row, then return the original error
		_ = e.recordEffectFailure(ctx, action.Task, action.Pane, watchdog.EventResume, action.RunID, err)
		return err
	}
	return nil
}

// executeSwitchModel writes the row and notes it needs the flow.
func (e *Executor) executeSwitchModel(ctx context.Context, action watchdog.Action) error {
	line := withMarkers(fmt.Sprintf("%s %s needs the flow: handed to the user", watchdog.EventSwitchModel, action.Pane), action.RunID, e.DryRun)
	if err := e.recordFirst(ctx, action.Task, "watchdog", line); err != nil {
		return err
	}
	if e.DryRun {
		return nil
	}
	if err := e.notify(ctx, e.Manager, fmt.Sprintf("anjir2: %s %s: needs the flow: handed to the user", action.Task, action.Pane)); err != nil {
		_ = e.recordEffectFailure(ctx, action.Task, action.Pane, watchdog.EventSwitchModel, action.RunID, err)
		return err
	}
	return nil
}

// executeAnswer records the answer and notifies the manager.
// Row: `answer <task>: rule <name> answered question <ID>`.
// The delivery channel for user questions does not exist yet.
func (e *Executor) executeAnswer(ctx context.Context, action watchdog.Action) error {
	// The question ID is in the Reason field (format: "rule <name> answered question <ID>")
	// Extract it from the Reason or use action.Task as fallback
	questionID := action.Task
	if strings.HasPrefix(action.Reason, "rule ") {
		// Parse "rule <name> answered question <ID>"
		parts := strings.Split(action.Reason, " answered question ")
		if len(parts) == 2 {
			questionID = parts[1]
		}
	}
	line := withMarkers(fmt.Sprintf("answer %s: rule %s answered question %s", action.Task, action.Rule, questionID), action.RunID, e.DryRun)
	if err := e.recordFirst(ctx, action.Task, "watchdog", line); err != nil {
		return err
	}
	if e.DryRun {
		return nil
	}
	// Notify the manager pane with the answer text
	// The delivery channel for user questions does not exist yet.
	if err := e.notify(ctx, e.Manager, action.Text); err != nil {
		_ = e.recordEffectFailure(ctx, action.Task, e.Manager, "answer", action.RunID, err)
		return err
	}
	return nil
}

// executeEscalate writes an escalate row and notifies the manager.
// Row kind "escalate" with `<task> <pane>: <Reason>` and, for a run, the run
// marker ` [run:<id>]` at the end.
// Notify the manager pane ONE line: `anjir2: <task> needs you: <Reason> (anjir2 show <task>)`.
// Do NOT repeat: an escalate is a duplicate only when the same line already
// appears after the last NON-escalate row of that run (a resume, a nudge, a
// decide, a checkpoint, a report: any other row starts a new episode). A run
// that reuses a pane and a reason therefore escalates again, and a second
// episode of the same run does too. Rows without a run marker (RunID 0: the
// manager row and the user-question rows) dedupe the same way, after the last
// non-escalate row of the task.
// If Notify fails, the escalate row stays (the cap is consumed) and a second
// row `escalate-failed <task> <pane>: <error cut to 120 runes>` is written.
func (e *Executor) executeEscalate(ctx context.Context, action watchdog.Action) error {
	pane := action.Pane
	if pane == "" {
		pane = "manager"
	}
	line := withMarkers(fmt.Sprintf("%s %s: %s", action.Task, pane, action.Reason), action.RunID, e.DryRun)

	// Check for a duplicate escalation before writing anything. Dry-run mode
	// dedupes exactly like mode on: the escalation key keeps the run marker and
	// the mode, so the same stall over many ticks gives ONE row per run and
	// mode. A mode switch escalates the episode again in the mode that takes
	// over, so a dry-run row never suppresses a live notification.
	if e.escalatedBefore(action.Task, action.RunID, line) {
		return nil
	}

	if err := e.recordFirst(ctx, action.Task, "escalate", line); err != nil {
		return err
	}
	if e.DryRun {
		return nil
	}
	// Notify manager: `anjir2: <task> needs you: <Reason> (anjir2 show <task>)`
	notifyLine := fmt.Sprintf("anjir2: %s needs you: %s (anjir2 show %s)", action.Task, action.Reason, action.Task)
	if err := e.notify(ctx, e.Manager, notifyLine); err != nil {
		// Keep the escalate row (the cap is consumed) and record the failure.
		errText := truncateRunes(err.Error(), 120)
		failed := withMarkers(fmt.Sprintf("escalate-failed %s %s: %s", action.Task, pane, errText), action.RunID, e.DryRun)
		_ = e.Recorder.AddEvent(action.Task, "watchdog", failed)
		return err
	}
	return nil
}

// executeUnknown handles unknown action kinds.
// Escalate-style row "unknown action kind" and nothing else.
func (e *Executor) executeUnknown(ctx context.Context, action watchdog.Action) error {
	line := withMarkers(fmt.Sprintf("unknown action kind: %s", action.Kind), action.RunID, e.DryRun)
	return e.recordFirst(ctx, action.Task, "escalate", line)
}

// notify sends one line to a pane, and does nothing when no pane is
// configured. A watchdog started outside herdr has no manager pane; the row it
// records is then the only trace of the decision, which is better than a tick
// that fails on every escalation.
func (e *Executor) notify(ctx context.Context, pane, text string) error {
	if pane == "" || e.Notify == nil {
		return nil
	}
	return e.Notify.Notify(ctx, pane, text)
}

// recordFirst writes the ledger row before the effect (fail closed).
// All rows are kind "watchdog" except escalate rows (kind "escalate").
func (e *Executor) recordFirst(ctx context.Context, task, kind, line string) error {
	if err := e.Recorder.AddEvent(task, kind, line); err != nil {
		return fmt.Errorf("record event: %w", err)
	}
	return nil
}

// recordEffectFailure writes the -failed row when an effect fails.
// The row stays (the cap is consumed) and a second row is written.
// The prefix should be the event prefix for the action kind that failed.
func (e *Executor) recordEffectFailure(ctx context.Context, task, pane, prefix string, runID int64, err error) error {
	errText := truncateRunes(err.Error(), 120)
	line := withMarkers(fmt.Sprintf("%s-failed %s: %s", prefix, pane, errText), runID, e.DryRun)
	// The original row already exists; write the failure row
	return e.Recorder.AddEvent(task, "watchdog", line)
}

// truncateRunes truncates a string to at most n runes.
func truncateRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}
