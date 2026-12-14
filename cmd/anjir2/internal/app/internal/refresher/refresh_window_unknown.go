package refresher

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"
	"unicode/utf8"
)

// maxModelRunes caps the model id the unmeasured state and its texts show.
const maxModelRunes = 100

// windowNoteBound bounds one unmeasured notification: the watchdog tick gives
// the refresher no deadline, and a herdr that hangs must not hold the pane line
// or the next tick. A timeout is a failed send.
const windowNoteBound = 5 * time.Second

// WindowUnknownKey is the ledger setting that holds the model of a seat whose
// session refresh cannot measure because the model's context window is not
// known; it is absent when the seat is measured. anjir2 status and the board
// read it.
func WindowUnknownKey(seat string) string { return "refresh." + seat + ".unmeasured" }

// WindowUnknownLine is the line status shows for such a seat.
func WindowUnknownLine(seat, model string) string {
	return fmt.Sprintf("refresh: unmeasured (model %s: window unknown; anjir2 set refresh.%s.window <tokens>)", model, seat)
}

// windowToldKey is the ledger setting that holds the session and model the
// seat was told about on one channel (line: its pane, note: the user).
func windowToldKey(seat, channel string) string {
	return "refresh." + seat + ".unmeasured-" + channel
}

// windowUnknownText is the line typed into the seat's pane. It names the
// [models."<m>"] fix only for a model short enough to show whole.
func windowUnknownText(seat, model string) string {
	shown := shownModel(model)
	if model != "" {
		shown = strconv.Quote(shown)
	}
	text := fmt.Sprintf("anjir2: refresh cannot measure this session: the context window of model %s is not known, so no handoff request will come. Run anjir2 set refresh.%s.window <tokens>", shown, seat)
	if utf8.RuneCountInString(model) <= maxModelRunes {
		text += fmt.Sprintf(", or add [models.%q] window = <tokens> to .anjir2/project.toml", model)
	}
	return text + "."
}

func shownModel(model string) string {
	if model == "" {
		return "(none)"
	}
	if r := []rune(model); len(r) > maxModelRunes {
		return string(r[:maxModelRunes])
	}
	return model
}

// windowUnknown makes a seat whose model has no known window visible: it
// stores the unmeasured state, notifies the user once and types one line into
// the pane once, per seat, session and model. The line waits, as the wrap
// request does, for the pane to be idle for refreshIdleFor with a clear input
// line. Each channel is marked only after its send succeeded, so a failed or
// held one is tried again on the next tick.
func (r *Refresher) windowUnknown(ctx context.Context, s refreshSeat, session, model string, idleFor time.Duration) error {
	told := session + "\n" + model
	shown := shownModel(model)
	var errs []error
	cur, ok, err := r.ledger.Setting(WindowUnknownKey(s.name))
	if err == nil && (!ok || cur != shown) {
		err = r.ledger.SetSetting(WindowUnknownKey(s.name), shown)
	}
	if err != nil {
		errs = append(errs, fmt.Errorf("refresh %s seat: store the unmeasured state: %w", s.name, err))
	}
	text := windowUnknownText(s.name, model)
	errs = append(errs, r.tellOnce(s.name, "note", told, func() error {
		nctx, cancel := context.WithTimeout(ctx, r.noteBound)
		defer cancel()
		return r.panes.ShowNotification(nctx, fmt.Sprintf("anjir2: %s refresh is unmeasured", s.name), text)
	}))
	if idleFor >= refreshIdleFor && r.inputClear(ctx, s.pane) {
		errs = append(errs, r.tellOnce(s.name, "line", told, func() error {
			return r.panes.Deliver(ctx, s.pane, text)
		}))
	}
	return errors.Join(errs...)
}

// tellOnce runs send unless the channel's told key already holds told, and
// stores told after a send that succeeded. A send that fails is tried on every
// tick but warned about once per seat, channel, session and model.
func (r *Refresher) tellOnce(seat, channel, told string, send func() error) error {
	key := windowToldKey(seat, channel)
	cur, ok, err := r.ledger.Setting(key)
	if err != nil {
		return fmt.Errorf("refresh %s seat: read %s: %w", seat, key, err)
	}
	if ok && cur == told {
		return nil
	}
	if err := send(); err != nil {
		failed := "unmeasured\x00" + key + "\x00" + told
		if r.warned[failed] {
			return nil
		}
		r.warned[failed] = true
		return fmt.Errorf("refresh %s seat: unmeasured %s not sent, tried again next tick: %w", seat, channel, err)
	}
	if err := r.ledger.SetSetting(key, told); err != nil {
		return fmt.Errorf("refresh %s seat: store %s: %w", seat, key, err)
	}
	return nil
}

// clearWindowUnknown deletes the seat's unmeasured state when it is stored.
func (r *Refresher) clearWindowUnknown(seat string) error {
	key := WindowUnknownKey(seat)
	if _, ok, err := r.ledger.Setting(key); err != nil || !ok {
		return err
	}
	if err := r.ledger.ReplaceSettings(nil, []string{key}); err != nil {
		return fmt.Errorf("refresh %s seat: clear the unmeasured state: %w", seat, err)
	}
	return nil
}
