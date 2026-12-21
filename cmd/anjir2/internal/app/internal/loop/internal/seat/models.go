package seat

import (
	"context"
	"errors"
	"fmt"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/seathold"
)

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
	homes := &homeResolver{settings: o.settings, defaultHome: o.claudeHome}
	for _, s := range o.seats {
		if err := o.recordModel(ctx, s, homes); err != nil {
			*warnings = append(*warnings, fmt.Sprintf("seat %s model: %v", s.Name, err))
		}
	}
}

// recordModel stores the model of the seat's last usage record when the seat
// pane is set, exists and runs claude, and the transcript has such a record.
// Any other case leaves the setting as it was: an unset or missing pane, a
// pane that runs no claude, a missing or unreadable transcript, and a record
// with no model. The setting is written only when its value changes.
func (o *Seats) recordModel(ctx context.Context, s Seat, homes *homeResolver) error {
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
	home, err := homes.resolve(seatRole(s))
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

// homeResolver samples the shared Claude home once for the seats of one
// observer pass and resolves each seat's home with the shared resolver, so all
// seats of a pass read under the same claude.home value.
type homeResolver struct {
	settings    seathold.Settings
	defaultHome string
	fallback    string
	read        bool
	err         error
}

// seatRole returns the fixed role key of a seat: manager for the manager-role
// seat, architect otherwise. The refresher's seat settings are keyed by these
// role names, whatever seat fills the role.
func seatRole(s Seat) string {
	if s.Manager {
		return "manager"
	}
	return "architect"
}

// resolve returns the Claude home for the seat with the given role key: the
// seat's own refresh.<role>.claude-home when it is set, non-empty and
// absolute, else the sampled claude.home, else the observer's home. The
// refresher resolves the same keys with the same seathold functions.
func (r *homeResolver) resolve(role string) (string, error) {
	if !r.read {
		r.read = true
		r.fallback, r.err = seathold.ClaudeHomeFallback(r.settings, r.defaultHome)
	}
	if r.err != nil {
		return "", r.err
	}
	return seathold.ClaudeHome(r.settings, role, r.fallback)
}
