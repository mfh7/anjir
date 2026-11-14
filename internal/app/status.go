package app

import (
	"fmt"
	"io"
	"strings"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/occupancy"
)

// statusSeats are the seats the Seats section lists, in order.
var statusSeats = []string{"manager", "architect"}

// codeWriterTiers are the per-tier model overrides of the code-writer seat the
// Seats section shows after its configured model.
var codeWriterTiers = []string{"one-shot", "reviewed", "spec"}

// Status prints what a seat (manager or architect) needs to know in one place:
// the block the SessionStart hook injects for that seat, then the Seats,
// Occupancy and "Questions waiting for the user" sections. It only reads the
// ledger (read-only, never created) and its settings; it reads no screen,
// transcript or process.
func (a *App) Status(repo, seat string, stdout io.Writer) error {
	if err := handoffSeat(seat); err != nil {
		return err
	}
	var (
		tasks     []ledger.Task
		decisions = []ledger.Decision{}
		settings  = map[string]string{}
		rows      []occupancy.Row
	)
	l, err := openTurnLedger(repo)
	if err != nil {
		return err
	}
	if l != nil {
		defer l.Close()
		if tasks, err = l.Tasks(); err != nil {
			return err
		}
		for _, name := range statusSeats {
			for _, key := range []string{"seat." + name + ".model", "seat." + name + ".observed-model"} {
				v, ok, err := l.Setting(key)
				if err != nil {
					return err
				}
				if ok {
					settings[key] = v
				}
			}
		}
		keys := []string{"seat.code-writer.model"}
		for _, tier := range codeWriterTiers {
			keys = append(keys, "seat.code-writer.model."+tier)
		}
		for _, key := range keys {
			v, ok, err := l.Setting(key)
			if err != nil {
				return err
			}
			if ok {
				settings[key] = v
			}
		}
		if rows, err = occupancyOf(l); err != nil {
			return err
		}
		if decisions, err = l.Decisions(); err != nil {
			return err
		}
	}
	block, err := a.seatContextBlock(repo, seat, "status", tasks, decisions)
	if err != nil {
		return err
	}
	// The hook's header says "context refresh"; this view is not one.
	block = strings.Replace(block,
		fmt.Sprintf("anjir2 context refresh for the %s seat (status)\n", seat),
		fmt.Sprintf("anjir2 status for the %s seat\n", seat), 1)
	var b strings.Builder
	b.WriteString(block)
	b.WriteString("\n")
	b.WriteString(seatsSection(settings))
	b.WriteString("\n")
	b.WriteString(occupancySection(rows))
	b.WriteString("\n")
	b.WriteString(questionsSection(decisions))
	_, err = io.WriteString(stdout, b.String())
	return err
}

// seatsSection is the Seats block: per seat the configured model and the model
// the watchdog observed.
func seatsSection(settings map[string]string) string {
	var b strings.Builder
	b.WriteString("Seats\n")
	for _, seat := range statusSeats {
		fmt.Fprintf(&b, "%s  configured: %s  observed: %s\n", seat,
			firstSet(settings["seat."+seat+".model"], "not set"),
			firstSet(settings["seat."+seat+".observed-model"], "not observed"))
	}
	fmt.Fprintf(&b, "code-writer  model: %s", firstSet(settings["seat.code-writer.model"], "-"))
	for _, tier := range codeWriterTiers {
		fmt.Fprintf(&b, "  %s: %s", tier, firstSet(settings["seat.code-writer.model."+tier], "-"))
	}
	b.WriteString("\n")
	return b.String()
}

// occupancySection is the Occupancy block: one short line per (seat, model) row
// that `anjir2 occupancy` computes.
func occupancySection(rows []occupancy.Row) string {
	if len(rows) == 0 {
		return "Occupancy: no runs yet\n"
	}
	var b strings.Builder
	b.WriteString("Occupancy\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "%s  %s  runs %d  done %d  stopped %d  ceiling %s\n", r.Seat, r.Model, r.Runs, r.Done, r.Stopped, r.Ceiling)
	}
	return b.String()
}

// questionsSection is the block of open decisions, as `D-n <question>` on one
// line each, or "none".
func questionsSection(decisions []ledger.Decision) string {
	var b strings.Builder
	for _, d := range decisions {
		if d.Open {
			fmt.Fprintf(&b, "D-%d %s\n", d.ID, flatLine(d.Question))
		}
	}
	if b.Len() == 0 {
		return "Questions waiting for the user: none\n"
	}
	return "Questions waiting for the user\n" + b.String()
}

// flatLine is a text on one line, not cut.
func flatLine(s string) string {
	return strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s)
}
