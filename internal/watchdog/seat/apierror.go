package seat

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/usage"
)

// The API error notice of a seat (D-83). When a seat pane waits for input and
// its newest transcript record is a Claude API error, the seat is in an error
// episode. At the start of the episode the observer sets the ledger setting
// seat.<seat>.api-error to the error's label (the board shows it), writes one
// watchdog event, and runs the notify command once when notify_cmd is set. At
// the end it clears the setting and writes one event. Nothing is ever typed
// into a seat pane: a seat is never prompted automatically.
//
// An episode is identified by the key of its record (usage.APIError.Key). It
// ends when the record is replaced or the pane works again. The episode memory
// lives in memory: a restarted watchdog starts a new episode, and on its first
// tick a label that no current episode explains is cleared.
//
// Watchdog mode: the observer acts in every mode, like the job notices and the
// blocked-episode notice.

// apiErrorKey is the ledger setting that holds the label of a seat's open API
// error episode; empty when there is none. The board reads the same key.
func apiErrorKey(seat string) string {
	return "seat." + seat + ".api-error"
}

// ObserveAPIErrors runs the API error notice of each seat, manager first. now is
// the tick time; episodes do not depend on it. It never fails the tick: an
// unreadable pane or transcript is a warning and keeps the episode as it was. A
// nil Seats, or one with no pane source or ledger, does nothing.
func (o *Seats) ObserveAPIErrors(ctx context.Context, now time.Time, warnings *[]string) {
	if o == nil || o.seatPanes == nil || o.settings == nil {
		return
	}
	for _, s := range o.seats {
		o.observeAPISeat(ctx, s, warnings)
	}
	o.apiTicked = true
}

// observeAPISeat reads the current error of one seat and moves its episode.
func (o *Seats) observeAPISeat(ctx context.Context, s Seat, warnings *[]string) {
	cur, err := o.currentAPIError(ctx, s)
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
	if wasOpen {
		if open == cur.Key() {
			return
		}
		// A replaced record ends the open episode before the new one starts.
		o.endAPIEpisode(s, warnings)
	}
	o.startAPIEpisode(ctx, s, *cur, warnings)
}

// currentAPIError returns the API error that is current for a seat, or nil when
// there is none. An error is current when the seat's pane is set, exists, runs
// claude with a session id, waits for input, and the newest message record of
// its transcript is an API error. A missing transcript is no error.
func (o *Seats) currentAPIError(ctx context.Context, s Seat) (*usage.APIError, error) {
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
	home, err := o.home()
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
	return &e, nil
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
// one event is written.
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
