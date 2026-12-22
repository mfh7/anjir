package app

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// queueRetireTextRunes is how much of a row's text the command prints.
const queueRetireTextRunes = 60

// QueueRetire retires the queued messages from..to so the watchdog never
// delivers them: each row keeps its text and gains a record with the reason and
// the approving decision. It prints one line per row of the range with the
// state the row reads after the call, then the count. The count is the records
// this run inserted, so a repeat counts 0; a dry run counts the rows that read
// "pending" and writes nothing.
//
// A missing ledger is refused before anything opens it, so this command never
// creates one. The decision must be an answered yes of the user or a delegate,
// in a dry run too, and a real run is refused while a watchdog runs.
func (a *App) QueueRetire(repo string, from, to int64, reason, decision string, dryRun bool, w io.Writer) error {
	path := filepath.Join(repo, ledgerPath)
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("no ledger at %s: nothing to retire", path)
		}
		return fmt.Errorf("read %s: %w", path, err)
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()

	if err := checkRetireDecision(l, decision); err != nil {
		return err
	}
	if !dryRun && a.readWatchdog(l, 0).Running() {
		return errors.New("a watchdog runs; stop it before retiring queue rows")
	}

	rows, n, err := l.RetirePaneMessages(from, to, reason, decision, time.Now(), dryRun)
	if err != nil {
		return err
	}
	if dryRun {
		n = 0
		for _, r := range rows {
			if r.State == "pending" {
				n++
			}
		}
	}
	for _, r := range rows {
		text := r.Text
		if runes := []rune(text); len(runes) > queueRetireTextRunes {
			text = string(runes[:queueRetireTextRunes])
		}
		line := fmt.Sprintf("%d %s %s %s %s %q\n", r.ID, r.State, r.Pane, r.Seat,
			r.QueuedAt.UTC().Format(time.RFC3339), text)
		if _, err := io.WriteString(w, line); err != nil {
			return err
		}
	}
	verb := "retired"
	if dryRun {
		verb = "would retire"
	}
	_, err = fmt.Fprintf(w, "%s %d of %d rows in %d-%d\n", verb, n, len(rows), from, to)
	return err
}

// checkRetireDecision refuses a decision that does not allow the retirement:
// it must be an answered decision of the user or a delegate that stores a yes
// option and whose recorded choice is that option.
func checkRetireDecision(l *ledger.Ledger, decision string) error {
	id, err := ParseDecisionID(decision)
	if err != nil {
		return fmt.Errorf("queue retire: --decision %q is not a decision id (use D-n)", decision)
	}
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
		return fmt.Errorf("queue retire: decision D-%d does not exist", id)
	case d.Open:
		return fmt.Errorf("queue retire: decision D-%d is not answered yet", id)
	case d.DecidedBy != "user" && d.DecidedBy != "delegate":
		return fmt.Errorf("queue retire: decision D-%d was answered by %s; retiring queue rows needs the user's or a delegate's answer", id, d.DecidedBy)
	}
	stored, err := checkDecisionOption(l, d, "queue retire", "--decision")
	if err != nil {
		return err
	}
	if !stored {
		return fmt.Errorf("queue retire: decision D-%d stores no yes option; ask again with anjir2 decision add \"<question with (a) and (b)>\" --open --yes-option a", id)
	}
	return nil
}
