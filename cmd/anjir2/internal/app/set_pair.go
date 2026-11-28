package app

import "github.com/mfh7/anjir/v2/internal/ledger"

// SettingState is one setting as a reader saw it (ledger.SettingState).
type SettingState = ledger.SettingState

// SetIfUnchanged stores the pairs of set together, each checked as Set checks
// it, when every setting of want still has its state; otherwise it stores
// nothing and returns the first setting of want as it is now, with ok false
// (ledger.SetSettingsIfUnchanged). It is init's commit of a seat's harness and
// model.
func (a *App) SetIfUnchanged(repo string, want []SettingState, set map[string]string) (SettingState, bool, error) {
	for k, v := range set {
		if err := a.checkSet(repo, k, v); err != nil {
			return SettingState{}, false, err
		}
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return SettingState{}, false, err
	}
	defer l.Close()
	return l.SetSettingsIfUnchanged(want, set)
}
