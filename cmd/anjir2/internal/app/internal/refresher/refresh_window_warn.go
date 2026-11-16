package refresher

import (
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// windowWarnedPrefix starts the ledger setting that remembers a model whose
// unknown window was already warned about; the model id follows.
const windowWarnedPrefix = "window.warned."

var plainModelRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)

// windowWarnedKey is the ledger setting for a model id. An id of plain
// characters is used as it is; any other id, the empty one included, is
// hex-encoded behind "hex-", and a plain id that starts with "hex-" is encoded
// too, so two ids never share a key.
func windowWarnedKey(model string) string {
	if plainModelRe.MatchString(model) && !strings.HasPrefix(model, "hex-") {
		return windowWarnedPrefix + model
	}
	return windowWarnedPrefix + "hex-" + hex.EncodeToString([]byte(model))
}

// warnUnknownWindow returns the warning for a model whose window is unknown,
// once per model, remembered in the ledger. A ledger error comes back joined
// with the warning.
func (r *Refresher) warnUnknownWindow(seat, model string) error {
	key := windowWarnedKey(model)
	_, seen, err := r.ledger.Setting(key)
	if err != nil {
		return errors.Join(unknownWindowWarning(seat, model), err)
	}
	if seen {
		return nil
	}
	warning := unknownWindowWarning(seat, model)
	if err := r.ledger.SetSetting(key, "1"); err != nil {
		return errors.Join(warning, fmt.Errorf("remember the warning for model %q: %w", model, err))
	}
	return warning
}

// unknownWindowWarning is the warning text: the existing advice, and the
// project.toml way.
func unknownWindowWarning(seat, model string) error {
	return fmt.Errorf("refresh: the context window of model %s is not known for the %s seat; set refresh.%s.window <tokens> (or refresh.window for both seats), or add a [models.%q] window = <tokens> to .anjir2/project.toml", model, seat, seat, model)
}
