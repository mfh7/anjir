package app

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/setup"
)

// OfferSeats proposes a lane for each unset seat that found can fill and, on a
// terminal, asks whether to set it. The writer comes first, so the reviewer
// proposal is built against the writer's lane: the proposal when the writer
// answer was no. Only "y" or "yes" writes the two ledger settings through
// App.Set; any other answer, a read error or a stdin that is not a terminal
// writes nothing and prints the commands for later. in is the one reader of
// stdin that init uses for its other questions.
func (a *App) OfferSeats(repo string, found []FoundHarness, in *bufio.Reader, out io.Writer, terminal bool) error {
	if len(found) == 0 {
		return nil
	}
	rep := reportSeats(repo)
	writer := rep.Writer
	if rep.SeatUnset(rep.WriterSeat) {
		if p, ok := setup.ProposeWriter(found, rep.WriterSeat); ok {
			if err := a.offer(repo, p, in, out, terminal); err != nil {
				return err
			}
			writer = p.Lane()
		}
	}
	if rep.SeatUnset(rep.ReviewerSeat) {
		if writer.Harness == "" {
			fmt.Fprintln(out, "cannot tell the writer's model: set seat."+rep.ReviewerSeat+".harness and model yourself")
			return nil
		}
		p, ok := setup.ProposeReviewer(found, writer, rep.ReviewerSeat)
		if !ok {
			fmt.Fprintln(out, setup.NoSecondModelText(writer))
			return nil
		}
		return a.offer(repo, p, in, out, terminal)
	}
	return nil
}

// offer prints the question of p and acts on the answer.
func (a *App) offer(repo string, p SeatProposal, in *bufio.Reader, out io.Writer, terminal bool) error {
	if note := p.Note(); note != "" {
		fmt.Fprintln(out, note)
	}
	fmt.Fprint(out, p.Question())
	yes := false
	if terminal {
		line, err := in.ReadString('\n')
		if err != nil {
			// No newline ended the question line, so move the terminal on.
			fmt.Fprintln(out)
		} else {
			switch strings.ToLower(strings.TrimSpace(line)) {
			case "y", "yes":
				yes = true
			}
		}
	} else {
		fmt.Fprintln(out)
	}
	cmds := p.Commands()
	if !yes {
		for _, c := range cmds {
			fmt.Fprintf(out, "to do it later: %s\n", c)
		}
		return nil
	}
	values := []string{p.Harness, p.Model}
	for i, c := range cmds {
		key := fmt.Sprintf("seat.%s.%s", p.Seat, [...]string{"harness", "model"}[i])
		if err := a.Set(repo, key, values[i]); err != nil {
			return fmt.Errorf("%s: %w", c, err)
		}
		fmt.Fprintf(out, "set %s %s\n", key, values[i])
	}
	return nil
}
