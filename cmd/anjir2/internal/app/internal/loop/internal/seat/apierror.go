package seat

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/usage"
)

// The API error notice of a seat (D-83). When a seat pane waits for input and
// its newest transcript record is a Claude API error, the seat is in an error
// episode. At the start of the episode the observer sets the ledger setting
// seat.<seat>.api-error to the error's label (the board shows it), writes one
// watchdog event, and runs the notify command once when notify_cmd is set. At
// the end it clears the setting and writes one event.
//
// A transient error also nudges the seat (D-2289): the observer types one
// continue line directly into the pane, once per error record, and sends the
// user one desktop notification. A record that is not transient, such as a
// quota or credit limit, gets the desktop notification only. The typed line
// waits for an empty input line (U-17); dry-run writes a marked would-be row
// and types nothing.
//
// An episode is identified by the key of its record (usage.APIError.Key). It
// ends when the record is replaced or the pane works again. The episode memory
// lives in memory: a restarted watchdog starts a new episode, and on its first
// tick a label that no current episode explains is cleared. The nudge marks
// live in memory in the same way, so a restart can repeat one nudge or one
// notification for a record that has not changed.
//
// Watchdog mode: the observer acts in every mode, like the job notices and the
// blocked-episode notice. Dry-run types nothing.

const (
	// apiNudgeAttempts is how many Deliver calls one record gets before its
	// nudge path ends; an error may follow an actual typing, so a second call
	// is one attempt too many.
	apiNudgeAttempts = 2
	// apiNudgeStall is the notification delay of a transient record when the
	// caller gives no stall bound.
	apiNudgeStall = 10 * time.Minute
	// apiLabelRunes bounds the one-line label of the nudge text.
	apiLabelRunes = 80
)

// apiErrorKey is the ledger setting that holds the label of a seat's open API
// error episode; empty when there is none. The board reads the same key.
func apiErrorKey(seat string) string {
	return "seat." + seat + ".api-error"
}

// apiSeatError is the current error record of a seat with the pane and session
// it was read from. The nudge rechecks that session before it types, so a line
// cannot land in a new session.
type apiSeatError struct {
	record  usage.APIError
	pane    string
	session string
}

// key identifies the record for the nudge marks: the seat, its pane and its
// session, and the record's own identity (its ID, else its time and label). A
// new session or pane is a new record.
func (e apiSeatError) key(seat string) string {
	id := e.record.Key()
	if e.record.ID == "" {
		id += "\x00" + e.record.Label()
	}
	return strings.Join([]string{seat, e.pane, e.session, id}, "\x00")
}

// ObserveAPIErrors runs the API error notice of each seat, manager first. now is
// the tick time; episodes do not depend on it, and the nudge notification uses
// it. It never fails the tick: an unreadable pane or transcript is a warning and
// keeps the episode as it was. A nil Seats, or one with no pane source or
// ledger, does nothing.
func (o *Seats) ObserveAPIErrors(ctx context.Context, now time.Time, warnings *[]string) {
	if o == nil || o.seatPanes == nil || o.settings == nil {
		return
	}
	homes := &homeResolver{settings: o.settings, defaultHome: o.claudeHome}
	for _, s := range o.seats {
		o.observeAPISeat(ctx, now, s, homes, warnings)
	}
	o.apiTicked = true
}

// observeAPISeat reads the current error of one seat, moves its episode and runs
// the nudge of a transient error on every tick the record is current.
func (o *Seats) observeAPISeat(ctx context.Context, now time.Time, s Seat, homes *homeResolver, warnings *[]string) {
	cur, err := o.currentAPIError(ctx, s, homes)
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s api error: %v", s.Name, err))
		return
	}
	open, wasOpen := o.apiEpisode[s.Name]
	if cur == nil {
		if wasOpen {
			o.endAPIEpisode(s, warnings)
		} else if !o.apiTicked {
			o.clearStaleLabel(s, warnings)
		}
		return
	}
	if wasOpen && open != cur.record.Key() {
		// A replaced record ends the open episode before the new one starts.
		o.endAPIEpisode(s, warnings)
		wasOpen = false
	}
	if !wasOpen {
		o.startAPIEpisode(ctx, s, cur.record, warnings)
	}
	o.actAPIError(ctx, now, s, *cur, warnings)
}

// currentAPIError returns the API error that is current for a seat, with the
// pane and session it was read from, or nil when there is none. An error is
// current when the seat's pane is set, exists, runs claude with a session id,
// waits for input, and the newest message record of its own transcript is an
// API error. A missing transcript is no error; the newest-file-in-cwd reader is
// never used, because two seats may share one cwd.
func (o *Seats) currentAPIError(ctx context.Context, s Seat, homes *homeResolver) (*apiSeatError, error) {
	pane, ok, err := o.settings.Setting(s.PaneKey)
	if err != nil {
		return nil, err
	}
	if !ok || pane == "" {
		return nil, nil
	}
	ps, err := o.seatPanes.PaneSession(ctx, pane)
	if err != nil {
		return nil, err
	}
	if !ps.Exists || ps.Agent != "claude" || ps.SessionID == "" || !herdr.WaitsForInput(ps.Status) {
		return nil, nil
	}
	home, err := homes.resolve(seatRole(s))
	if err != nil {
		return nil, err
	}
	path, err := ctxmeter.TranscriptPath(home, ps.Cwd, ps.SessionID)
	if err != nil {
		return nil, err
	}
	e, ok, err := usage.LastAPIErrorInFile(path)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	return &apiSeatError{record: e, pane: pane, session: ps.SessionID}, nil
}

// startAPIEpisode opens the episode of e for a seat. The episode state changes
// before the setting, the event and the command, so a failed write cannot start
// the episode again. A failed write is a warning; a failed notify run is one
// notify event.
func (o *Seats) startAPIEpisode(ctx context.Context, s Seat, e usage.APIError, warnings *[]string) {
	if o.apiEpisode == nil {
		o.apiEpisode = map[string]string{}
	}
	o.apiEpisode[s.Name] = e.Key()
	label := e.Label()
	if err := o.settings.SetSetting(apiErrorKey(s.Name), label); err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s api error setting: %v", s.Name, err))
	}
	if err := o.writeTasklessRow("watchdog", fmt.Sprintf("seat api error: %s %s", s.Name, label)); err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s api error row: %v", s.Name, err))
	}
	if strings.TrimSpace(o.notifyCmd) != "" && o.notifyRun != nil {
		o.notifyAPIError(ctx, s, label, warnings)
	}
}

// endAPIEpisode closes the open episode of a seat: the setting is cleared and
// one event is written. The nudge marks stay: a record seen again after the
// pane worked is the same record and must not type again.
func (o *Seats) endAPIEpisode(s Seat, warnings *[]string) {
	delete(o.apiEpisode, s.Name)
	if err := o.settings.SetSetting(apiErrorKey(s.Name), ""); err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s api error setting: %v", s.Name, err))
	}
	if err := o.writeTasklessRow("watchdog", "seat api error cleared: "+s.Name); err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s api error row: %v", s.Name, err))
	}
}

// clearStaleLabel clears a label that an earlier watchdog left on a seat with no
// current episode, and writes the end event for it. It runs on the first tick
// only.
func (o *Seats) clearStaleLabel(s Seat, warnings *[]string) {
	v, ok, err := o.settings.Setting(apiErrorKey(s.Name))
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s api error setting: %v", s.Name, err))
		return
	}
	if !ok || v == "" {
		return
	}
	o.endAPIEpisode(s, warnings)
}

// actAPIError nudges a transient error once per record and sends the user one
// desktop notification. It runs on every tick whose record is current, so a
// busy input line, a failed delivery or the stall delay get a later attempt.
// The mark of the newest record is replaced by a new record and never grows.
func (o *Seats) actAPIError(ctx context.Context, now time.Time, s Seat, e apiSeatError, warnings *[]string) {
	if o.apiPanes == nil {
		return
	}
	if o.apiNudge == nil {
		o.apiNudge = map[string]*apiNudgeMark{}
	}
	key := e.key(s.Name)
	mark := o.apiNudge[s.Name]
	if mark == nil || mark.record != key {
		mark = &apiNudgeMark{record: key, firstSeen: now}
		o.apiNudge[s.Name] = mark
	}
	label := apiNudgeLabel(e.record)
	transient := apiErrorTransient(e.record)
	if transient {
		o.nudgeAPISeat(ctx, s, e, mark, label, warnings)
	}
	o.notifyAPISeat(ctx, now, s, mark, label, transient, warnings)
}

// nudgeAPISeat types the continue line of one transient record, once. Every
// check that fails before the typing leaves the mark alone, so the next tick
// retries. A dry-run writes one marked would-be row instead of typing.
func (o *Seats) nudgeAPISeat(ctx context.Context, s Seat, e apiSeatError, mark *apiNudgeMark, label string, warnings *[]string) {
	if mark.ended || mark.typed || mark.attempts >= apiNudgeAttempts {
		return
	}
	line := apiNudgeLine(label)
	if o.apiDryMarker != "" {
		row := fmt.Sprintf("seat api nudge: %s %s%s", s.Name, line, o.apiDryMarker)
		if mark.dryRunRow == row {
			return
		}
		if err := o.writeTasklessRow("watchdog", row); err != nil {
			o.warnOnce(warnings, fmt.Sprintf("seat %s api nudge row: %v", s.Name, err))
			return
		}
		mark.dryRunRow = row
		return
	}
	screen, err := o.readANSIAPIError(ctx, e.pane)
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s api nudge input line: %v", s.Name, err))
		return
	}
	if !o.apiGuard(screen) {
		return
	}
	// Immediately before the typing, the pane must still be the same session
	// and still wait for input; otherwise the line waits for the next tick.
	ps, err := o.seatPanes.PaneSession(ctx, e.pane)
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s api nudge pane: %v", s.Name, err))
		return
	}
	if !ps.Exists || ps.SessionID != e.session || !herdr.WaitsForInput(ps.Status) {
		return
	}
	mark.attempts++
	if err := o.deliverAPIError(ctx, e.pane, line); err != nil {
		var other *herdr.OtherRepoError
		if errors.As(err, &other) {
			mark.ended = true
			o.warnOnce(warnings, fmt.Sprintf("seat %s api nudge: %v", s.Name, err))
			return
		}
		if mark.attempts >= apiNudgeAttempts {
			mark.ended = true
		}
		o.warnOnce(warnings, fmt.Sprintf("seat %s api nudge: %v", s.Name, err))
		return
	}
	mark.typed = true
}

// notifyAPISeat sends the user one desktop notification of a record. A record
// that is not transient is due at its first sighting; a transient one is due
// one full stall bound after its first sighting, whether or not the nudge was
// postponed. A failed notification is a warning and stays due.
func (o *Seats) notifyAPISeat(ctx context.Context, now time.Time, s Seat, mark *apiNudgeMark, label string, transient bool, warnings *[]string) {
	if mark.notified {
		return
	}
	if transient && now.Before(mark.firstSeen.Add(o.apiStall)) {
		return
	}
	title := fmt.Sprintf("anjir2: %s seat api error", s.Name)
	body := fmt.Sprintf("the last turn ended with an error (%s)", label)
	nctx, cancel := context.WithTimeout(ctx, notifyTimeout)
	err := o.apiPanes.ShowNotification(nctx, title, body)
	cancel()
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s api notification: %v", s.Name, err))
		return
	}
	mark.notified = true
}

// readANSIAPIError reads the seat pane's screen for the input-line guard, under
// its own timeout.
func (o *Seats) readANSIAPIError(ctx context.Context, pane string) (string, error) {
	rctx, cancel := context.WithTimeout(ctx, notifyTimeout)
	defer cancel()
	return o.apiPanes.ReadANSI(rctx, pane, guardLines)
}

// deliverAPIError types the line directly into the pane, never through the
// queue, under its own timeout. The owned client's Deliver checks the
// repository ownership first; a refusal is an OtherRepoError.
func (o *Seats) deliverAPIError(ctx context.Context, pane, text string) error {
	dctx, cancel := context.WithTimeout(ctx, notifyTimeout)
	defer cancel()
	return o.apiPanes.Deliver(dctx, pane, text)
}

// apiErrorTransient reports whether one continue prompt can help the error. It
// follows the flow's apiTransient without importing that higher package: an
// explicit false, a usage or credit limit, and 401 or 403 are non-transient even
// when another field says otherwise; an explicit true is transient; without the
// key a 5xx status, 529 included, is transient. Everything else, unknown
// included, is non-transient.
func apiErrorTransient(e usage.APIError) bool {
	if e.Transient != nil && !*e.Transient {
		return false
	}
	switch e.Code {
	case "usage_limit_reached", "model_requires_usage_credits":
		return false
	}
	if e.Status == 401 || e.Status == 403 {
		return false
	}
	if e.Transient != nil {
		return true
	}
	return e.Status >= 500 && e.Status <= 599
}

// apiNudgeLine is the one typed continue line of a transient error. The label is
// already one line and at most 80 runes.
func apiNudgeLine(label string) string {
	return fmt.Sprintf("the last turn ended with an error (%s); continue from where you stopped", label)
}

// apiNudgeLabel is the one-line label of the nudge text: the record's Code, else
// its Text, else "unknown". Every control character becomes a space and the
// result is cut to 80 runes, so the typed line stays one line.
func apiNudgeLabel(e usage.APIError) string {
	s := e.Code
	if s == "" {
		s = e.Text
	}
	if s == "" {
		s = "unknown"
	}
	var b strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) {
			b.WriteByte(' ')
			continue
		}
		b.WriteRune(r)
	}
	out := b.String()
	if r := []rune(out); len(r) > apiLabelRunes {
		out = string(r[:apiLabelRunes])
	}
	return out
}

// notifyAPIError runs the notify command for the start of a seat's API error
// episode, through the same runner and argv rule as the blocked notice. The
// message names the seat and the label only. A failed run writes one watchdog
// event.
func (o *Seats) notifyAPIError(ctx context.Context, s Seat, label string, warnings *[]string) {
	msg := fmt.Sprintf("anjir2: %s api error: %s", s.Name, label)
	env := []string{"ANJIR2_NOTIFY_SEAT=" + s.Name, "ANJIR2_NOTIFY_MESSAGE=" + msg}
	if err := o.runNotify(ctx, msg, env); err != nil {
		line := fmt.Sprintf("notify: %s command failed: %s", s.Name, truncateRunes(err.Error(), notifyErrRunes))
		if err := o.writeTasklessRow("watchdog", line); err != nil {
			o.warnOnce(warnings, fmt.Sprintf("seat %s notify row: %v", s.Name, err))
		}
	}
}
