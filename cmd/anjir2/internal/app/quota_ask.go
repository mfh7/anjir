package app

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// maxQuotaQuestion is the ledger's question limit in runes (ledger's
// maxDecisionQuestion): a longer question is refused, so a quota question is
// built to fit.
const maxQuotaQuestion = 500

// quotaQuestionLanes is how many lanes a quota question names before it counts
// the rest.
const quotaQuestionLanes = 5

// quotaQuestionWhy is the why text of a quota question: the user's rule, so an
// answer read later still knows what it settled.
const quotaQuestionWhy = "D-391: a lane under its quota ask line runs only on the user's answer; answer (a) or (b), then run again with --quota-ok D-n (D-661 U2 a)"

// quotaOKKey is the ledger setting that marks a decision as used: one answer
// lets one run go under its ask line.
func quotaOKKey(id int64) string {
	return fmt.Sprintf("quota-ok.D-%d", id)
}

// quotaYesKey is the ledger setting of the user's yes mark: the recorder writes
// it when the user's own words are a yes, so the gate reads that answer as a
// yes whatever its first word (D-391).
func quotaYesKey(id int64) string {
	return fmt.Sprintf("quota-yes.D-%d", id)
}

// beginRun starts the run-scoped quota state: the repository of the run, its
// one fallback notice, the lanes it replaced at launch, its one --quota-ok
// answer, its one --size-ok answer, its one --rounds-ok answer and the lanes it
// warned about. A second run on the same App starts from zero.
func (a *App) beginRun(repo string) {
	a.runRepo = repo
	a.fallbackNotified = false
	a.launchLanes = nil
	a.quotaOK = 0
	a.sizeOK = 0
	a.roundsOK = 0
	a.warnedUnreadable = nil
}

// runQuotaPrefix is the question prefix of a run's quota ask line: the task
// title's first line, cut to 80 runes.
func runQuotaPrefix(title string) string {
	line := firstLine(title)
	if r := []rune(line); len(r) > 80 {
		line = string(r[:80])
	}
	return `quota: run "` + line + `":`
}

// checkQuotaOK reads Opts.QuotaOK, the user's own answer that lets this run go
// under a lane's ask line: it must be an answered decision of the user that
// asks this run's quota question, starts with a yes or carries the user's yes
// mark (D-391), and was not used before (D-391, D-681). It returns the decision
// id, or 0 when the run carries no answer.
func (a *App) checkQuotaOK(l *ledger.Ledger, prefix string) (int64, error) {
	return a.checkQuotaOKAs(l, prefix, "run")
}

// quotaYesWords are the first words of an answer that lets a run or a continue
// go under its ask line: the user's yes, after lower-casing and trimming
// punctuation (D-391).
var quotaYesWords = map[string]bool{
	"yes": true, "y": true, "ya": true, "iya": true, "ok": true,
	"oke": true, "boleh": true, "lanjut": true, "setuju": true,
	"lanjutkan": true, "silakan": true,
}

// quotaYes reports whether answer's first word is one of quotaYesWords.
func quotaYes(answer string) bool {
	fields := strings.Fields(answer)
	if len(fields) == 0 {
		return false
	}
	return quotaYesWords[strings.ToLower(strings.TrimFunc(fields[0], unicode.IsPunct))]
}

// quotaYesAccepted reports whether decision d's answer is a yes for a gate that
// admits the user's yes mark: the first word is a yes word, or d is the user's
// own answered decision whose quota-yes setting is "user". A delegate's or
// architect's answer needs the yes word even when a mark setting exists. A
// setting read error is returned so the gate refuses.
func quotaYesAccepted(l *ledger.Ledger, d *ledger.Decision) (bool, error) {
	if quotaYes(d.Answer) {
		return true, nil
	}
	if d.DecidedBy != "user" {
		return false, nil
	}
	v, ok, err := l.Setting(quotaYesKey(d.ID))
	if err != nil {
		return false, err
	}
	return ok && v == "user", nil
}

// checkDecisionOption runs the shared lettered check of a decision with a
// stored yes option: it passes iff the recorded choice equals the yes option, and
// a stored yes option with no recorded choice is refused. stored reports whether
// the decision has a stored yes option; when it does not, the gate keeps its
// legacy word path. cmd and flag name the gate in every refusal.
func checkDecisionOption(l *ledger.Ledger, d *ledger.Decision, cmd, flag string) (stored bool, err error) {
	yesOption, ok, err := l.Setting(ledger.YesOptionKey(d.ID))
	if err != nil {
		return false, err
	}
	if !ok || yesOption == "" {
		return false, nil
	}
	choice, _, err := l.Setting(ledger.ChoiceKey(d.ID))
	if err != nil {
		return true, err
	}
	if choice == "" {
		return true, fmt.Errorf("%s: %s D-%d was answered without an option letter; ask again with anjir2 decision add \"%s\" --open --yes-option %s", cmd, flag, d.ID, d.Question, yesOption)
	}
	if choice != yesOption {
		return true, fmt.Errorf("%s: %s D-%d is not a yes: the answer chose option %s; option %s is the yes option", cmd, flag, d.ID, choice, yesOption)
	}
	return true, nil
}

// checkQuotaOKAs is checkQuotaOK for one command: cmd names the command in
// every refusal, so a refused continue does not read as a refused run.
func (a *App) checkQuotaOKAs(l *ledger.Ledger, prefix, cmd string) (int64, error) {
	if strings.TrimSpace(a.opts.QuotaOK) == "" {
		return 0, nil
	}
	id, err := ParseDecisionID(a.opts.QuotaOK)
	if err != nil {
		return 0, fmt.Errorf("%s: --quota-ok %q is not a decision id (use D-n)", cmd, a.opts.QuotaOK)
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
		return 0, fmt.Errorf("%s: --quota-ok D-%d does not exist", cmd, id)
	case d.Open:
		return 0, fmt.Errorf("%s: --quota-ok D-%d is not answered yet", cmd, id)
	case d.DecidedBy != "user":
		return 0, fmt.Errorf("%s: --quota-ok D-%d was answered by %s; a %s under its quota ask line needs the user's own answer (D-391)", cmd, id, d.DecidedBy, cmd)
	case !strings.HasPrefix(d.Question, prefix):
		return 0, fmt.Errorf("%s: --quota-ok D-%d is not the quota question of this %s", cmd, id, cmd)
	}
	optionStored, err := checkDecisionOption(l, d, cmd, "--quota-ok")
	if err != nil {
		return 0, err
	}
	if !optionStored && !quotaYes(d.Answer) {
		_, marked, err := l.Setting(quotaYesKey(id))
		if err != nil {
			return 0, err
		}
		if !marked {
			return 0, fmt.Errorf("%s: --quota-ok D-%d is not a yes: %q; the %s starts only on the user's yes (D-391); if the user's words are a yes, mark them with anjir2 decision answer D-%d --by user --quota-yes", cmd, id, d.Answer, cmd, id)
		}
	}
	if v, ok, err := l.Setting(quotaOKKey(id)); err != nil {
		return 0, err
	} else if ok {
		return 0, fmt.Errorf("%s: --quota-ok D-%d is already used by %s; every %s under its ask line needs the user's own answer", cmd, id, v, cmd)
	}
	return id, nil
}

// askUnder sends a pick's *quota.UnderError to the user as one open decision
// and returns the run's refusal; any other error comes back unchanged.
func (a *App) askUnder(repo string, l *ledger.Ledger, prefix string, err error) error {
	return a.askUnderAs(repo, l, prefix, err, "run again")
}

// askUnderAs is askUnder for one command: again names what the user runs after
// answering, as "run again" or "continue T-1 again".
func (a *App) askUnderAs(repo string, l *ledger.Ledger, prefix string, err error, again string) error {
	var ue *quota.UnderError
	if !errors.As(err, &ue) {
		return err
	}
	return a.askQuotaAs(repo, l, prefix, err, ue, again)
}

// askQuota turns a pick's *quota.UnderError into the user's question: it
// reuses the oldest open decision of this run's prefix or records one, and
// returns the cause followed by the line that names the decision. Lanes that
// all have 0 percent left are never asked about: nobody can run them, so the
// refusal stands.
func (a *App) askQuota(repo string, l *ledger.Ledger, prefix string, cause error, ue *quota.UnderError) error {
	return a.askQuotaAs(repo, l, prefix, cause, ue, "run again")
}

// askQuotaAs is askQuota for one command: again names what the user runs after
// answering, so the line does not send a continue to `anjir2 run`.
func (a *App) askQuotaAs(repo string, l *ledger.Ledger, prefix string, cause error, ue *quota.UnderError, again string) error {
	if ue.AllEmpty() {
		return cause
	}
	id, err := a.openQuotaDecision(repo, l, prefix, ue.Lanes)
	if err != nil {
		return err
	}
	return fmt.Errorf("%w; waiting on D-%d (open: the user decides); after the user's answer %s with --quota-ok D-%d", cause, id, again, id)
}

// openQuotaDecision returns the id of the open decision of this run's prefix,
// else records one that names the lanes that did not fit.
func (a *App) openQuotaDecision(repo string, l *ledger.Ledger, prefix string, lanes []quota.Under) (int64, error) {
	decisions, err := l.Decisions()
	if err != nil {
		return 0, err
	}
	for _, d := range decisions {
		if d.Open && strings.HasPrefix(d.Question, prefix) {
			return d.ID, nil
		}
	}
	return a.openDecisionIn(repo, l, quotaQuestion(prefix, lanes), quotaQuestionWhy, "a")
}

// quotaQuestion is the question that names the lanes a pick passed over: at
// most five of them, then the count of the rest, within the ledger's limit.
func quotaQuestion(prefix string, lanes []quota.Under) string {
	const tail = ": launch it anyway? (a) yes, (b) no"
	parts := make([]string, len(lanes))
	for i, u := range lanes {
		parts[i] = quotaLaneLine(u)
	}
	most := len(parts)
	if most > quotaQuestionLanes {
		most = quotaQuestionLanes
	}
	for n := most; n > 0; n-- {
		shown := append([]string{}, parts[:n]...)
		if n < len(parts) {
			shown = append(shown, fmt.Sprintf("and %d more", len(parts)-n))
		}
		if q := prefix + " " + strings.Join(shown, "; ") + tail; len([]rune(q)) <= maxQuotaQuestion {
			return q
		}
	}
	return prefix + " every lane is under its ask line" + tail
}

// quotaLaneLine is one lane of a quota question: its reading, its ask line and
// the reset of its window when the reader reported one.
func quotaLaneLine(u quota.Under) string {
	if u.Status != 0 {
		return fmt.Sprintf("%s/%s %s", u.Lane.Harness, u.Lane.Model, quota.RefusedText(u.Status))
	}
	line := fmt.Sprintf("%s/%s %d percent left", u.Lane.Harness, u.Lane.Model, u.Reading.Percent)
	if u.Reading.Percent > 0 {
		line += fmt.Sprintf(" (ask line %d)", u.Line)
	}
	if u.Reading.HasReset {
		line += ", reset " + u.Reading.Reset.UTC().Format(time.RFC3339)
	}
	return line
}

// underReason is one lane's reason from a pick that passed it over, in the
// pick's own words: the part after "<lane>: " on a skip line.
func underReason(u quota.Under) string {
	if u.Status != 0 {
		return quota.RefusedText(u.Status)
	}
	if u.Reading.Percent == 0 {
		return "0 percent left"
	}
	return fmt.Sprintf("%d percent, under its ask line %d", u.Reading.Percent, u.Line)
}

// underLaneID is the identity of the lane an *UnderError names first, else the
// fallback lane's. A wrapped error (an actor's workstations, say) can come back
// with an unfilled lane beside it, so the name comes from the error.
func underLaneID(u *quota.UnderError, fallback flow.Lane) string {
	if len(u.Lanes) > 0 {
		l := u.Lanes[0].Lane
		if l.Harness != "" || l.Model != "" {
			return laneID(flow.Lane{Harness: l.Harness, Model: l.Model})
		}
	}
	return laneID(fallback)
}
