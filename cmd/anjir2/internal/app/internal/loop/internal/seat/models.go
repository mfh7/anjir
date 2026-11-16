package seat

import (
	"context"
	"errors"
	"fmt"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
)

// claudeHomeSetting is the ledger setting that overrides the Claude config home.
// The refresher reads the same setting, so both find the same transcript.
const claudeHomeSetting = "claude.home"

// observedModelKey is the ledger setting that holds the model a seat really runs.
// The board reads the same key.
func observedModelKey(seat string) string {
	return "seat." + seat + ".observed-model"
}

// ObserveModels records the model each seat pane really runs (D-13 part 2). It
// runs on every tick, whatever the refresh switch says. A failure of one seat
// is a warning and does not stop the other seat. A nil Seats, or one with no
// pane source or ledger, does nothing.
func (o *Seats) ObserveModels(ctx context.Context, warnings *[]string) {
	if o == nil || o.seatPanes == nil || o.settings == nil {
		return
	}
	for _, s := range o.seats {
		if err := o.recordModel(ctx, s); err != nil {
			*warnings = append(*warnings, fmt.Sprintf("seat %s model: %v", s.Name, err))
		}
	}
}

// recordModel stores the model of the seat's last usage record when the seat
// pane is set, exists and runs claude, and the transcript has such a record.
// Any other case leaves the setting as it was: an unset or missing pane, a
// pane that runs no claude, a missing or unreadable transcript, and a record
// with no model. The setting is written only when its value changes.
func (o *Seats) recordModel(ctx context.Context, s Seat) error {
	pane, ok, err := o.settings.Setting(s.PaneKey)
	if err != nil {
		return err
	}
	if !ok || pane == "" {
		return nil
	}
	ps, err := o.seatPanes.PaneSession(ctx, pane)
	if err != nil {
		return err
	}
	if !ps.Exists || ps.Agent != "claude" || ps.SessionID == "" {
		return nil
	}
	home, err := o.home()
	if err != nil {
		return err
	}
	path, err := ctxmeter.TranscriptPath(home, ps.Cwd, ps.SessionID)
	if err != nil {
		return err
	}
	model, err := ctxmeter.LastModel(path)
	if errors.Is(err, ctxmeter.ErrNoTranscript) || errors.Is(err, ctxmeter.ErrNoUsage) {
		return nil
	}
	if err != nil {
		return err
	}
	if model == "" {
		return nil
	}
	key := observedModelKey(s.Name)
	current, ok, err := o.settings.Setting(key)
	if err != nil {
		return err
	}
	if ok && current == model {
		return nil
	}
	return o.settings.SetSetting(key, model)
}

// home returns the Claude config home: the claude.home setting when it is set,
// else the home the observer was given.
func (o *Seats) home() (string, error) {
	h, ok, err := o.settings.Setting(claudeHomeSetting)
	if err != nil {
		return "", err
	}
	if ok && h != "" {
		return h, nil
	}
	return o.claudeHome, nil
}
