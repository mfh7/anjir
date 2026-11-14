package ctxmeter

import (
	"fmt"

	"github.com/mfh7/anjir/v2/assets"
)

// Window returns the context window of model in tokens. A positive override
// wins; otherwise the table of assets/models.toml answers; otherwise the
// window is unknown and ok is false.
func Window(model string, override int) (int, bool) {
	return WindowWith(model, override, nil)
}

// WindowWith is Window with a project table between the override and the
// embedded table: a positive override wins, then project[model], then the
// embedded table. A window in project that is not positive is ignored.
func WindowWith(model string, override int, project map[string]int) (int, bool) {
	if override > 0 {
		return override, true
	}
	if w, ok := project[model]; ok && w > 0 {
		return w, true
	}
	table, err := assets.ModelWindows()
	if err != nil {
		return 0, false // a broken asset is a test failure, see assets.TestModelsParse
	}
	w, ok := table[model]
	return w, ok
}

// MeasureWith is Measure with a project window table, as WindowWith takes it.
func MeasureWith(path string, overrideWindow int, project map[string]int) (Result, error) {
	u, err := LastUsage(path)
	if err != nil {
		return Result{}, err
	}
	res := Result{Used: u.Used, Model: u.Model}
	w, ok := WindowWith(u.Model, overrideWindow, project)
	if !ok {
		return res, fmt.Errorf("%w: model %q", ErrUnknownWindow, u.Model)
	}
	res.Window = w
	res.Percent = Percent(u.Used, w)
	return res, nil
}
