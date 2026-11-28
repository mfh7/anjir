package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/architect"
	"github.com/mfh7/anjir/v2/internal/deliver"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

const (
	// openDecisionRunes is the most runes of the question in the notice.
	openDecisionRunes = 200
	// openDecisionTimeout bounds the notice, so a hung herdr cannot hold the command.
	openDecisionTimeout = 5 * time.Second
)

// decisionNotifier returns the sender of the open-decision notice: the same
// deliver path the event feed uses, reading the seat's socket settings from l.
// A variable so a test records the send without a herdr.
var decisionNotifier = func(a *App, repo string, l deliver.Settings) architect.Notifier {
	return architectSender(repo, a.herdrClient(repo), l)
}

// AddDecision records a project decision in the repository's ledger and returns
// its id. The ledger checks the text and the decided-by value.
func (a *App) AddDecision(repo, question, answer, by, why string) (int64, error) {
	l, err := ledgerFor(repo)
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.AddDecision(question, answer, by, why)
}

// ArchitectPane returns the architect pane the repository's ledger names, or ""
// when it names none: a missing setting, a missing ledger and a read error all
// mean no architect seat. The read leaves the ledger untouched.
func ArchitectPane(repo string) string {
	return rememberedArchitectPane(repo)
}

// AddOpenDecision records a question with no answer yet and returns its id.
// It then sends one desktop notification to the user and one line to the
// architect pane, both best effort: no pane, a failed send
// or a timeout never fails the command.
func (a *App) AddOpenDecision(repo, question, why string) (int64, error) {
	l, err := ledgerFor(repo)
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return a.openDecisionIn(repo, l, question, why)
}

// decisionTaskKey is the ledger setting that links an open decision to the
// stopped task that waits for it: decision.task.D-<id> = T-<n>.
func decisionTaskKey(id int64) string {
	return fmt.Sprintf("decision.task.D-%d", id)
}

// AddOpenDecisionForTask records a question with no answer yet and links it to
// the stopped task that waits for it. The task must exist in the ledger and be
// stopped; a refused task records no decision and sends no notice. The link is
// written after the decision and its notices; a failed write leaves the
// decision open and unlinked, and the error says so.
func (a *App) AddOpenDecisionForTask(repo, question, why, task string) (int64, error) {
	l, err := ledgerFor(repo)
	if err != nil {
		return 0, err
	}
	defer l.Close()
	t, err := l.Task(task)
	if err != nil {
		if errors.Is(err, ledger.ErrTaskNotFound) {
			return 0, fmt.Errorf("--task %s: unknown task", task)
		}
		return 0, err
	}
	if t.Status != "stopped" {
		return 0, fmt.Errorf("--task %s: the task is %s, not stopped", task, t.Status)
	}
	id, err := a.openDecisionIn(repo, l, question, why)
	if err != nil {
		return 0, err
	}
	if err := l.SetSetting(decisionTaskKey(id), task); err != nil {
		return 0, fmt.Errorf("D-%d is recorded but not linked to %s: %w", id, task, err)
	}
	return id, nil
}

// openDecisionIn records an open decision in an already open ledger and sends
// its two notices: one desktop notification to the user and one line to the
// architect pane. Both are best effort: no pane, a failed send or a timeout
// never fails the command.
func (a *App) openDecisionIn(repo string, l *ledger.Ledger, question, why string) (int64, error) {
	id, err := l.AddOpenDecision(question, why)
	if err != nil {
		return 0, err
	}
	a.notifyUserOfDecision(repo, l, id, question)
	pane, ok, err := l.Setting(architectPaneKey)
	if err != nil || !ok || pane == "" {
		return id, nil
	}
	line := strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(question)
	if r := []rune(line); len(r) > openDecisionRunes {
		line = string(r[:openDecisionRunes])
	}
	ctx, cancel := context.WithTimeout(context.Background(), openDecisionTimeout)
	defer cancel()
	_ = decisionNotifier(a, repo, l).Notify(ctx, pane, fmt.Sprintf("decision D-%d open: %s", id, line))
	return id, nil
}

// AnswerDecision fills the answer of the open decision id. The ledger refuses a
// decision that does not exist or is already answered.
func (a *App) AnswerDecision(repo string, id int64, answer, by string) error {
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()
	return l.AnswerDecision(id, answer, by)
}

// MarkQuotaYes records that the user's answer to decision id is a yes, so
// `anjir2 run --quota-ok D-<id>` and `anjir2 continue --quota-ok D-<id>` let one
// run go under its ask line whatever the answer's first word (D-391). Only an
// answered decision of the user can be marked; a second mark changes nothing.
func (a *App) MarkQuotaYes(repo string, id int64) error {
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()
	decisions, err := l.Decisions()
	if err != nil {
		return err
	}
	var d *ledger.Decision
	for i := range decisions {
		if decisions[i].ID == id {
			d = &decisions[i]
		}
	}
	switch {
	case d == nil:
		return fmt.Errorf("D-%d does not exist", id)
	case d.Open:
		return fmt.Errorf("D-%d is not answered yet", id)
	case d.DecidedBy != "user":
		return fmt.Errorf("D-%d was answered by %s; --quota-yes marks only the user's own answer", id, d.DecidedBy)
	}
	return l.SetSetting(quotaYesKey(id), "user")
}

// Decisions returns the repository's recorded decisions, oldest first. It reads
// the ledger read-only and never creates one: with no ledger file there are no
// decisions and the list is empty.
func (a *App) Decisions(repo string) ([]ledger.Decision, error) {
	path := filepath.Join(repo, ledgerPath)
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return []ledger.Decision{}, nil
	}
	l, err := ledger.OpenReadOnly(path)
	if err != nil {
		return nil, err
	}
	defer l.Close()
	return l.Decisions()
}

// DecisionBlocks returns the text `anjir2 decision ls` prints for decisions:
// a block per decision (an open one shows OPEN in place of the answer), oldest first, with a blank line between blocks. It
// returns "" for no decisions; the caller says so in its own words. The
// session-start hook prints the same text, so the two never disagree.
func DecisionBlocks(decisions []ledger.Decision) string {
	var b strings.Builder
	for i, x := range decisions {
		if i > 0 {
			b.WriteString("\n")
		}
		if x.Open {
			fmt.Fprintf(&b, "D-%d  %s\n", x.ID, x.Time.Format("2006-01-02 15:04"))
			fmt.Fprintln(&b, indentLines(x.Question))
			fmt.Fprintln(&b, indentLines("OPEN"))
			if x.Why != "" {
				fmt.Fprintln(&b, indentLines(x.Why))
			}
			continue
		}
		fmt.Fprintf(&b, "D-%d  %s  by %s\n", x.ID, x.Time.Format("2006-01-02 15:04"), x.DecidedBy)
		fmt.Fprintln(&b, indentLines(x.Question))
		fmt.Fprintln(&b, indentLines(x.Answer))
		if x.Why != "" {
			fmt.Fprintln(&b, indentLines(x.Why))
		}
	}
	return b.String()
}

// indentLines indents every line of s by two spaces, so a text with line breaks
// stays one block.
func indentLines(s string) string {
	return "  " + strings.ReplaceAll(s, "\n", "\n  ")
}
