package app

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/refresher"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/occupancy"
)

// statusSeats are the seats the Seats section lists, in order: the seats of the
// manager and architect roles.
func statusSeats(p config.Project) []string {
	return []string{p.Role(config.RoleManager), p.Role(config.RoleArchitect)}
}

// statusRoles are the roles of statusSeats, in its order. The refresher names
// its seats by role, so its unmeasured key takes the role, not the seat name.
var statusRoles = []string{config.RoleManager, config.RoleArchitect}

// writerTiers are the per-tier model overrides of the writer seat the Seats
// section shows after its configured model.
var writerTiers = []string{flow.TierOneShot, flow.TierReviewed, flow.TierSpec}

// StatusDefaultSeat returns the seat whose recorded pane equals HERDR_PANE_ID:
// "manager" or "architect". It returns "manager" when HERDR_PANE_ID is empty,
// there is no ledger, or no seat records that pane. The ledger is opened
// read-only and never created; a read error is returned with an empty seat.
func (a *App) StatusDefaultSeat(repo string) (string, error) {
	l, err := openTurnLedger(repo)
	if err != nil {
		return "", err
	}
	if l == nil {
		return "manager", nil
	}
	defer l.Close()
	seat, err := seatOfPane(l, os.Getenv("HERDR_PANE_ID"))
	if err != nil {
		return "", err
	}
	if seat == "" {
		return "manager", nil
	}
	return seat, nil
}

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
		causes    map[string]string
	)
	p := settingsProject(repo)
	l, err := openTurnLedger(repo)
	if err != nil {
		return err
	}
	if l != nil {
		defer l.Close()
		if tasks, err = l.Tasks(); err != nil {
			return err
		}
		if causes, err = stoppedCauses(l, tasks); err != nil {
			return err
		}
		for i, name := range statusSeats(p) {
			for _, key := range []string{"seat." + name + ".model", "seat." + name + ".observed-model", refresher.WindowUnknownKey(statusRoles[i])} {
				v, ok, err := l.Setting(key)
				if err != nil {
					return err
				}
				if ok {
					settings[key] = v
				}
			}
		}
		writer := p.Role(config.RoleWriter)
		keys := []string{"seat." + writer + ".model"}
		for _, tier := range writerTiers {
			keys = append(keys, "seat."+writer+".model."+tier)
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
		if rows, err = occupancyOf(l, p); err != nil {
			return err
		}
		if decisions, err = l.Decisions(); err != nil {
			return err
		}
	}
	block, err := a.seatContextBlock(repo, seat, "status", tasks, decisions, causes)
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
	b.WriteString(seatsSection(settings, p))
	b.WriteString("\n")
	b.WriteString(occupancySection(rows))
	b.WriteString("\n")
	b.WriteString(a.watchdogSection(l, p, time.Now()))
	b.WriteString("\n")
	b.WriteString(questionsSection(decisions))
	b.WriteString(idleHeldSection(l))
	b.WriteString(managerWaitSection(l))
	_, err = io.WriteString(stdout, b.String())
	return err
}

// seatsSection is the Seats block: per seat the configured model and the model
// the watchdog observed, then the refresher's unmeasured line when it stored
// one for the seat's role.
func seatsSection(settings map[string]string, p config.Project) string {
	var b strings.Builder
	b.WriteString("Seats\n")
	for i, seat := range statusSeats(p) {
		fmt.Fprintf(&b, "%s  configured: %s  observed: %s", seat,
			lanekeys.FirstSet(settings["seat."+seat+".model"], "not set"),
			lanekeys.FirstSet(settings["seat."+seat+".observed-model"], "not observed"))
		if m, ok := settings[refresher.WindowUnknownKey(statusRoles[i])]; ok {
			b.WriteString("  " + refresher.WindowUnknownLine(statusRoles[i], flatLine(m)))
		}
		b.WriteString("\n")
	}
	writer := p.Role(config.RoleWriter)
	fmt.Fprintf(&b, "%s  model: %s", writer, lanekeys.FirstSet(settings["seat."+writer+".model"], "-"))
	for _, tier := range writerTiers {
		fmt.Fprintf(&b, "  %s: %s", tier, lanekeys.FirstSet(settings["seat."+writer+".model."+tier], "-"))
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
// line each, or "none". A question with details names the command that lists
// them.
func questionsSection(decisions []ledger.Decision) string {
	var b strings.Builder
	for _, d := range decisions {
		if d.Open {
			line := fmt.Sprintf("D-%d %s", d.ID, flatLine(d.Question))
			if d.Details != "" {
				line += " (details: anjir2 decision ls --open)"
			}
			b.WriteString(line + "\n")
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
