package loop

import (
	"context"
	"fmt"
	"hash/fnv"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop/internal/dialog"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/decide"
)

// executeDecide resolves the question through watchdog.Resolve and applies the
// Choice to the pane, but only after the answer is validated.
//
// Order (validate first): resolve -> validate that the answered Choice is
// applicable -> write the decide row -> send the key. A validation failure
// writes ONE escalate row (kind escalate) and notifies the manager ONCE, with
// NO decide row and ZERO keys: a decision that was never applied must not be
// counted by the end summary.
//
// Answered and valid:
//   - When the question has numbered Options, send EXACTLY ONE key: the digit
//     of the chosen option (its 1-based position) and NEVER Enter. Only
//     positions 1..9 are allowed: a digit selects and confirms at once in the
//     Claude Code menu, and a following Enter could approve the default of the
//     NEXT dialog without any decision. An option above 9 is escalated instead
//     of sending a multi-digit key.
//   - A folder-trust question without options: send Enter only (the proceed
//     option is the default of the dialog). Claude Code 2.1.355 starts its menu
//     on "No, exit", where Enter would close the agent: that menu gets "down",
//     and Enter on a later tick that reads the cursor on the yes. Any other menu
//     whose cursor starts on a no is escalated: Enter would close the agent.
//   - A plain choice without options: nothing is sent and the case is escalated
//     (the executor never types free text into a pane).
//
// Not answered, or a decider panics: escalate (rule 7) with the UserLine, or
// with "decider panicked".
//
// The loop of the next ticket (5c) reads the pane again on its next tick and,
// if the same dialog is still there, ESCALATES without sending a second key.
func (e *Executor) executeDecide(ctx context.Context, action watchdog.Action) error {
	if action.Question == nil {
		return e.executeEscalate(ctx, escalateFrom(action, "decide action without question"))
	}

	// Validate first: resolve the question. A panic inside Resolve or inside a
	// decider is recovered and treated as "not decided".
	resolved, eventLine, panicked := e.resolve(ctx, *action.Question)
	if panicked {
		return e.executeEscalate(ctx, escalateFrom(action, "decider panicked"))
	}
	if resolved.Kind != "answer" {
		// Undecided (or chain error): escalate with the UserLine.
		return e.executeEscalate(ctx, escalateFrom(action, eventLine))
	}

	// Validate the answer against the question before writing any decide row.
	q := *action.Question
	choice := resolved.Text
	trustKey, trustMenu := dialog.TrustKey(q.Text)
	var keys []string
	switch {
	case len(q.Options) > 0:
		idx := optionIndex(q.Options, choice)
		if idx < 0 {
			return e.executeEscalate(ctx, escalateFrom(action,
				fmt.Sprintf("choice %q is not among the options", choice)))
		}
		position := idx + 1
		if position > 9 {
			return e.executeEscalate(ctx, escalateFrom(action,
				fmt.Sprintf("option %d is above 9: no single key", position)))
		}
		keys = []string{strconv.Itoa(position)}
	case q.Kind == "folder-trust" && trustMenu:
		// One key a tick: "down" moves the cursor to the yes, and only a later
		// read that shows it there sends Enter.
		keys = []string{trustKey}
	case q.Kind == "folder-trust" && cursorOnNo(q.Text):
		return e.executeEscalate(ctx, escalateFrom(action, "the trust menu starts on No: answer it in the pane"))
	case q.Kind == "folder-trust":
		// Folder-trust without options: the proceed option is the default, so
		// Enter is the only key.
		keys = []string{"Enter"}
	default:
		// A plain choice without options has no key the executor may send.
		return e.executeEscalate(ctx, escalateFrom(action, "plain choice without options: no key to send"))
	}

	// A dialog that is still on screen after the answer must not get a second
	// key: the same fingerprint in the last decide row for this pane means the
	// answer did not take, so escalate without sending another key and without
	// writing a new decide row. An unreadable history fails closed: escalate
	// once, notify once, send no key.
	fp := dialogFingerprint(q)
	same, err := e.dialogStillPresent(action.Pane, fp, action.RunID)
	if err != nil {
		return e.executeEscalate(ctx, escalateFrom(action,
			"cannot read decide history: "+truncateRunes(err.Error(), 120)))
	}
	if same {
		return e.executeEscalate(ctx, escalateFrom(action, "dialog still present after the answer"))
	}

	// Accepted: write the decide row, then send the key. The row carries the
	// real question ID through the EventLine and the dialog fingerprint, so a
	// restarted executor still recognises the same dialog from the ledger.
	line := decideLine(action.Pane, eventLine, fp, action.RunID, e.DryRun)
	if err := e.recordFirst(ctx, action.Task, "watchdog", line); err != nil {
		return err
	}
	if e.DryRun {
		return nil
	}

	if err := e.Sender.SendKeys(ctx, action.Pane, keys...); err != nil {
		// Record the failure row, then return the original error.
		_ = e.recordEffectFailure(ctx, action.Task, action.Pane, "decide", action.RunID, err)
		return err
	}
	return nil
}

// cursorOnNo reports whether the menu cursor of a dialog text stands on an
// option that starts with "No".
func cursorOnNo(text string) bool {
	for line := range strings.SplitSeq(text, "\n") {
		option, ok := strings.CutPrefix(strings.TrimSpace(line), "❯")
		if ok && strings.HasPrefix(strings.ToLower(strings.TrimSpace(option)), "no") {
			return true
		}
	}
	return false
}

// dialogStillPresent reports whether the last decide row OF THIS RUN for a pane
// carries the same dialog fingerprint. A pane can be reused by another run, so
// a decide row of another run proves nothing about this one and is skipped. A
// read error is returned, so the caller can fail closed.
func (e *Executor) dialogStillPresent(pane string, fp uint64, runID int64) (bool, error) {
	lines, err := e.Recorder.EventLines("watchdog", decideRowPrefix(pane))
	if err != nil {
		return false, fmt.Errorf("read decide rows: %w", err)
	}
	for i := len(lines) - 1; i >= 0; i-- {
		if !rowInRun(lines[i], runID) {
			continue
		}
		prev, ok := decideFingerprint(lines[i])
		return ok && prev == fp, nil
	}
	return false, nil
}

// decideRowPrefix is the prefix of a pane's decide rows.
func decideRowPrefix(pane string) string { return "decide " + pane + ":" }

// decideLine builds a decide row that keeps the fingerprint and the run marker
// inside the ledger's 200-rune limit.
func decideLine(pane, eventLine string, fp uint64, runID int64, dryRun bool) string {
	prefix := decideRowPrefix(pane) + " "
	suffix := fmt.Sprintf(" [fp:%016x]", fp) + watchdog.RunMarker(runID)
	if dryRun {
		suffix += watchdog.DryRunMarker
	}
	room := 200 - len([]rune(prefix)) - len([]rune(suffix))
	if room < 0 {
		room = 0
	}
	return prefix + truncateRunes(eventLine, room) + suffix
}

// decideFingerprint reads the fingerprint marker from a decide row.
func decideFingerprint(line string) (uint64, bool) {
	const marker = "[fp:"
	i := strings.LastIndex(line, marker)
	if i < 0 {
		return 0, false
	}
	rest := line[i+len(marker):]
	j := strings.IndexByte(rest, ']')
	if j < 0 {
		return 0, false
	}
	v, err := strconv.ParseUint(rest[:j], 16, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// dialogFingerprint hashes a dialog's text and options, so the same dialog on
// the next tick gives the same value and a different dialog does not.
func dialogFingerprint(q decide.Question) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(q.Text))
	_, _ = h.Write([]byte{0})
	for _, opt := range q.Options {
		_, _ = h.Write([]byte(opt))
		_, _ = h.Write([]byte{0})
	}
	return h.Sum64()
}

// resolve runs watchdog.Resolve and recovers a panic inside Resolve or inside
// any decider. panicked is true when a panic happened; the caller then treats
// the question as not decided.
func (e *Executor) resolve(ctx context.Context, q decide.Question) (action watchdog.Action, eventLine string, panicked bool) {
	defer func() {
		if r := recover(); r != nil {
			panicked = true
		}
	}()
	action, eventLine = watchdog.Resolve(ctx, e.Chain, q)
	return action, eventLine, false
}

// optionIndex returns the 0-based index of choice in options, or -1 if not found.
func optionIndex(options []string, choice string) int {
	for i, opt := range options {
		if opt == choice {
			return i
		}
	}
	return -1
}

// managerDialogGrace is how long the same manager dialog must have been open
// before a decider's answer is typed (D-99): the dialog is a question meant for
// the user, who may be at the screen. The gate and the no-answer event do not
// wait. A constant, not a setting.
const managerDialogGrace = 2 * time.Minute

// ManagerDialogApplier is the executor side of the manager dialog step. The
// loop calls it once per tick with the dialog the observer saw, nil when the
// manager pane is not blocked.
type ManagerDialogApplier interface {
	ApplyManagerDialog(ctx context.Context, now time.Time, md *ManagerDialog) error
}

var _ ManagerDialogApplier = (*Executor)(nil)

// managerDialogMemory is what the executor remembers about the dialog now open
// in the manager pane. Zero means no dialog.
type managerDialogMemory struct {
	active bool
	fp     uint64
	since  time.Time // the first tick that saw this fingerprint
	// done is set once the dialog has had its one event and needs no more.
	done bool
	// answered is set once a key was sent: a later tick that still sees the
	// dialog writes "still present" and sends nothing.
	answered bool
	// readErr is set once an unreadable tail was reported in this blocked episode.
	readErr bool
	// resolved caches the decider's answer, so a model decider is asked once
	// per dialog and not on every tick of the grace period.
	resolved *managerAnswer
}

// managerAnswer is a decider answer that passed the checks and waits for the
// grace period.
type managerAnswer struct {
	position int
	decider  string
	why      string
}

// ApplyManagerDialog is the step of D-98 for the MANAGER pane. md nil clears the
// memory. Otherwise, once per dialog: the seat gate first, then the decider
// chain at the project's threshold; a gate hit or no answer writes ONE taskless
// watchdog event and types nothing; an answer is typed (one digit, never Enter)
// only after the dialog has been open for managerDialogGrace. In dry-run the
// event is written and no key is sent.
func (e *Executor) ApplyManagerDialog(ctx context.Context, now time.Time, md *ManagerDialog) error {
	if md == nil {
		e.mdlg = managerDialogMemory{}
		return nil
	}
	if e.isArchitectPane(md.Pane) {
		return nil
	}
	if md.Question == nil {
		// The tail could not be read: fail closed, one event per blocked episode.
		// The fingerprint and answered memory of the dialog stay as they are, so
		// a read error between two ticks never allows a second key.
		if e.mdlg.readErr {
			return nil
		}
		e.mdlg.active = true
		e.mdlg.readErr = true
		return e.managerDialogEvent("manager dialog: needs the user (pane tail unreadable)")
	}
	q := *md.Question
	fp := dialogFingerprint(q)
	if !e.mdlg.active || e.mdlg.fp != fp {
		e.mdlg = managerDialogMemory{active: true, fp: fp, since: now, readErr: e.mdlg.readErr}
	}
	mem := &e.mdlg
	if mem.done {
		return nil
	}
	if mem.answered {
		mem.done = true
		return e.managerDialogEvent("manager dialog: still present after the answer")
	}

	// Gate first, before any decider.
	if md.TooLong {
		// The dialog text was cut: it is not readable whole, so no decider sees it.
		mem.done = true
		return e.managerDialogEvent("manager dialog: needs the user (dialog too long to read whole)")
	}
	reason, user := decide.SeatGate(q)
	if user {
		mem.done = true
		return e.managerDialogEvent("manager dialog: needs the user (" + reason + ")")
	}

	if mem.resolved == nil {
		ans, reason := e.resolveManagerDialog(ctx, q)
		if ans == nil {
			mem.done = true
			return e.managerDialogEvent("manager dialog: needs the user (" + reason + ")")
		}
		mem.resolved = ans
	}
	if now.Sub(mem.since) < managerDialogGrace {
		return nil
	}

	ans := mem.resolved
	line := fmt.Sprintf("manager dialog answered by %s: option %d (%s)", ans.decider, ans.position, ans.why)
	if e.DryRun {
		mem.done = true
		return e.managerDialogEvent(line + watchdog.DryRunMarker)
	}
	mem.answered = true
	if err := e.managerDialogEvent(line); err != nil {
		return err
	}
	if err := e.Sender.SendKeys(ctx, md.Pane, strconv.Itoa(ans.position)); err != nil {
		mem.done = true
		_ = e.managerDialogEvent("manager dialog: answer failed: " + truncateRunes(err.Error(), 120))
		return err
	}
	return nil
}

// resolveManagerDialog runs the decider chain on a dialog that passed the gate.
// The gate is what makes the question safe to put to a model decider, so the
// question is marked reversible here; Chain.Decide still applies its own word
// list. A chain error, a decider panic, an answer below the threshold, a choice
// that is not among the options and an option above 9 are all "no answer", with
// the reason.
func (e *Executor) resolveManagerDialog(ctx context.Context, q decide.Question) (ans *managerAnswer, reason string) {
	defer func() {
		if r := recover(); r != nil {
			ans, reason = nil, "decider panicked"
		}
	}()
	q.Reversible = true
	res, err := e.Chain.Decide(ctx, q)
	if err != nil {
		return nil, "decider error: " + truncateRunes(err.Error(), 100)
	}
	if !res.Decided {
		reason = "no answer above the threshold"
		if len(res.Trail) > 0 {
			reason += ": " + truncateRunes(strings.Join(res.Trail, "; "), 100)
		}
		return nil, reason
	}
	idx := optionIndex(q.Options, res.Answer.Choice)
	if idx < 0 {
		return nil, fmt.Sprintf("choice %q is not among the options", truncateRunes(res.Answer.Choice, 60))
	}
	if idx+1 > 9 {
		return nil, fmt.Sprintf("option %d is above 9: no single key", idx+1)
	}
	return &managerAnswer{
		position: idx + 1,
		decider:  res.Answer.Source,
		why:      truncateRunes(res.Answer.EventLine(q), 100),
	}, ""
}

// managerDialogEvent writes one taskless watchdog event, cut to the ledger's
// 200 runes.
func (e *Executor) managerDialogEvent(line string) error {
	return e.recordFirst(context.Background(), "", "watchdog", truncateRunes(line, 200))
}

// isArchitectPane reports whether pane is the architect's: the manager dialog
// step never acts on it. Without a seat reader, or when the reader fails, the
// answer is "not proven": a pane that cannot be shown to differ is the
// architect's only when the reader says so, so a missing reader allows the
// manager pane the observer named.
func (e *Executor) isArchitectPane(pane string) bool {
	if e.Seats == nil {
		return false
	}
	architect, _, err := e.Seats.Setting(execArchitectPaneKey)
	if err != nil {
		return true
	}
	return architect != "" && architect == pane
}
