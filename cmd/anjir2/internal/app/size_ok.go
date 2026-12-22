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

// continueSizePrefix is the question prefix of a continue's size ask: the
// decision that lets the task stopped by its size go on.
func continueSizePrefix(id string) string {
	return "size: continue " + id + ":"
}

// checkSizeOK checks Opts.SizeOK against prefix and returns the decision id, or
// 0 when the command carries none; the ledger records no delegation (D-978), so
// a delegate's answer is taken as written. byArchitect is the project's [size]
// architect_ok: when set, the architect's answer passes too.
func (a *App) checkSizeOK(l *ledger.Ledger, prefix, cmd string, byArchitect bool) (int64, error) {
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
	case d.DecidedBy != "user" && d.DecidedBy != "delegate" && !(byArchitect && d.DecidedBy == "architect"):
		return 0, fmt.Errorf("%s: --size-ok D-%d was answered by %s; going over the ticket cap needs the user's or a delegate's answer", cmd, id, d.DecidedBy)
	case !strings.HasPrefix(d.Question, prefix):
		return 0, fmt.Errorf("%s: --size-ok D-%d is not the size question of this %s", cmd, id, cmd)
	}
	optionStored, err := checkDecisionOption(l, d, cmd, "--size-ok")
	if err != nil {
		return 0, err
	}
	if !optionStored && !quotaYes(d.Answer) {
		accepted, err := quotaYesAccepted(l, d)
		if err != nil {
			return 0, err
		}
		if !accepted {
			if d.DecidedBy == "user" {
				return 0, fmt.Errorf("%s: --size-ok D-%d is not a yes: %q; going over the ticket cap needs a yes; if the user's words are a yes, mark them with anjir2 decision answer D-%d --by user --quota-yes", cmd, id, d.Answer, id)
			}
			return 0, fmt.Errorf("%s: --size-ok D-%d is not a yes: %q; going over the ticket cap needs a yes; start the answer with yes", cmd, id, d.Answer)
		}
	}
	if v, ok, err := l.Setting(sizeOKKey(id)); err != nil {
		return 0, err
	} else if ok {
		return 0, fmt.Errorf("%s: --size-ok D-%d is already used by %s; every ticket over the cap needs its own answer", cmd, id, v)
	}
	return id, nil
}

// markSizeOK marks the size answer used by id, once the continue stored it in
// the task's request: an answer refused before the claim, or one whose store
// failed, stays free for the retry.
func (a *App) markSizeOK(l *ledger.Ledger, id string, sizeID int64) {
	if sizeID == 0 {
		return
	}
	stored, err := storedRequest(l, id)
	if err != nil || stored.SizeOK != fmt.Sprintf("D-%d", sizeID) {
		return
	}
	_ = l.SetSetting(sizeOKKey(sizeID), id)
}
