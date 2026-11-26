package app

import (
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// sizeOKKey is the ledger setting that marks a decision as used: one answer
// lets one ticket go over the [size] ticket cap.
func sizeOKKey(id int64) string {
	return fmt.Sprintf("size-ok.D-%d", id)
}

// runSizePrefix is the question prefix of a run's size ask: the task title's
// first line, cut to 80 runes, the same cut runQuotaPrefix makes.
func runSizePrefix(title string) string {
	line := firstLine(title)
	if r := []rune(line); len(r) > 80 {
		line = string(r[:80])
	}
	return `size: run "` + line + `":`
}

// checkSizeOK reads Opts.SizeOK, the answer that lets this ticket's diff go
// over the project's [size] ticket cap (D-1031 P5 a): it must be an answered
// decision of the user or of a delegate that asks this run's size question,
// starts with a yes, and was not used before. The ledger records no delegation
// (D-978), so a delegate's answer is taken as it is written. It returns the
// decision id, or 0 when the run carries no answer.
func (a *App) checkSizeOK(l *ledger.Ledger, prefix, cmd string) (int64, error) {
	if strings.TrimSpace(a.opts.SizeOK) == "" {
		return 0, nil
	}
	id, err := ParseDecisionID(a.opts.SizeOK)
	if err != nil {
		return 0, fmt.Errorf("%s: --size-ok %q is not a decision id (use D-n)", cmd, a.opts.SizeOK)
	}
	decisions, err := l.Decisions()
	if err != nil {
		return 0, err
	}
	var d *ledger.Decision
	for i := range decisions {
		if decisions[i].ID == id {
			d = &decisions[i]
		}
	}
	switch {
	case d == nil:
		return 0, fmt.Errorf("%s: --size-ok D-%d does not exist", cmd, id)
	case d.Open:
		return 0, fmt.Errorf("%s: --size-ok D-%d is not answered yet", cmd, id)
	case d.DecidedBy != "user" && d.DecidedBy != "delegate":
		return 0, fmt.Errorf("%s: --size-ok D-%d was answered by %s; going over the ticket cap needs the user's or a delegate's answer", cmd, id, d.DecidedBy)
	case !strings.HasPrefix(d.Question, prefix):
		return 0, fmt.Errorf("%s: --size-ok D-%d is not the size question of this %s", cmd, id, cmd)
	case !quotaYes(d.Answer):
		return 0, fmt.Errorf("%s: --size-ok D-%d is not a yes: %q; going over the ticket cap needs a yes", cmd, id, d.Answer)
	}
	if v, ok, err := l.Setting(sizeOKKey(id)); err != nil {
		return 0, err
	} else if ok {
		return 0, fmt.Errorf("%s: --size-ok D-%d is already used by %s; every ticket over the cap needs its own answer", cmd, id, v)
	}
	return id, nil
}
