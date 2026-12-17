package app

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

const (
	// notifyTitleRunes is the most runes of a task title in the result line.
	notifyTitleRunes = 80
	// notifyEscalateRunes is the most runes of a stop reason in the result line.
	notifyEscalateRunes = 160
	// notifyTimeout bounds the result message even when the run context was
	// cancelled by a signal; the manager still has to hear about a stop.
	notifyTimeout = 10 * time.Second
	// notifyProbeTimeout is the budget of the pane probe that decides between
	// a printed line and an agent prompt: short, so a herdr that hangs on
	// pane get leaves the notification most of its own budget.
	notifyProbeTimeout = 2 * time.Second
)

// notifyResult sends the one-line result of a finished task to the manager
// pane, unless --no-notify was given, the process is not inside herdr, the
// task did not land, go ready or stop, or the pane is the board itself. When
// Opts.ResultOut is set and a short pane probe finds no agent in the pane, the
// line is printed there instead of prompted. A notify error is ignored.
func (a *App) notifyResult(ctx context.Context, c *herdr.Owned, l *ledger.Ledger, id string) {
	a.notifyResultIn(ctx, c, l, "", id)
}

// notifyResultIn is notifyResult with the repository, so an outside stop also
// names its next step. An empty repo keeps the line unchanged.
func (a *App) notifyResultIn(ctx context.Context, c *herdr.Owned, l *ledger.Ledger, repo, id string) {
	manager := os.Getenv("HERDR_PANE_ID")
	if a.opts.NoNotify || manager == "" || id == "" {
		return
	}
	if board, ok, err := l.Setting(boardPaneKey); err == nil && ok && board == manager {
		return
	}
	task, err := l.Task(id)
	if err != nil {
		return
	}
	events, err := l.Events(id)
	if err != nil {
		events = nil
	}
	text := notification(task, events)
	if text == "" {
		return
	}
	if task.Status == "stopped" && repo != "" && lastCause(events) == "outside" {
		text = a.outsideStopText(ctx, l, repo, id, text)
	}
	// The run context is cancelled when the user sends SIGINT or SIGTERM, and
	// that is exactly when a stopped task must still reach the manager. A
	// notification context detached from the run keeps its values but not its
	// cancellation, and the timeout bounds the herdr call.
	//
	// The pane probe runs first, under its own short budget: a probe that
	// fails or ends in time proves nothing about the pane, and the prompt
	// follows under the full notification budget.
	if a.opts.ResultOut != nil {
		pctx, pcancel := context.WithTimeout(context.WithoutCancel(ctx), notifyProbeTimeout)
		shell := noAgentIn(pctx, c, manager)
		pcancel()
		if shell {
			fmt.Fprintln(a.opts.ResultOut, text)
			return
		}
	}
	nctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), notifyTimeout)
	defer cancel()
	_ = c.Notify(nctx, manager, text)
}

// noAgentIn reports whether herdr knows pane and reports no agent in it, as for
// a plain shell, where an agent prompt fails (agent_not_found) and a queued
// line is never delivered. A read that fails or ends in time, or an unknown
// pane, is false, so the caller keeps the agent prompt.
func noAgentIn(ctx context.Context, c *herdr.Owned, pane string) bool {
	ps, err := c.PaneSession(ctx, pane)
	return err == nil && ps.Exists && ps.Agent == ""
}

// outsideStopText replaces the decision tail of an outside stop with its next
// step: the dry-run continue line, or the continue refusal.
func (a *App) outsideStopText(ctx context.Context, l *ledger.Ledger, repo, id, text string) string {
	plan, refused, err := a.continuePlanLine(ctx, l, repo, id)
	if err != nil {
		return text
	}
	head, ok := strings.CutSuffix(text, ". It needs a decision: anjir2 show "+id)
	if !ok {
		return text
	}
	if refused {
		return head + ". Continue refused: " + plan + "; close it and relaunch"
	}
	return head + ". Next: anjir2 continue " + id + " (dry run: " + oneLine(plan, len([]rune(plan))) + ")"
}

// continuePlanLine returns the dry-run continue line of a task, or the refusal
// reason when the plan refuses it. It writes nothing.
func (a *App) continuePlanLine(ctx context.Context, l *ledger.Ledger, repo, id string) (string, bool, error) {
	p, err := config.Load(repo)
	if err != nil {
		return "", false, err
	}
	d, err := a.flowDeps(l, repo, p, a.herdrClient(repo))
	if err != nil {
		return "", false, err
	}
	line, err := flow.ContinueWith(ctx, d, repo, p, id, true, flow.ContinueOptions{})
	if err != nil {
		const refused = "continue refused: "
		if reason, ok := strings.CutPrefix(err.Error(), refused); ok {
			return reason, true, nil
		}
		return "", false, err
	}
	return line, false, nil
}

// notification is the line the manager pane gets for task: the result and the
// duration when it landed, the ready line when it waits for the apply stage,
// or the last escalate line when it stopped. A spec tier parent names its
// ticket count instead of a duration, and a parent whose child went ready
// names that child. Other statuses have no line.
func notification(task ledger.Task, events []ledger.Event) string {
	switch task.Status {
	case "done":
		tier := task.Tier
		if tier == "" {
			tier = "one-shot"
		}
		ready := readyChildNotice(events)
		if tier == flow.TierSpec {
			if n, ok := specTickets(events); ok {
				line := fmt.Sprintf("anjir2: %s done (spec, %d tickets): %s. Details: anjir2 show %s",
					task.ID, n, oneLine(task.Title, notifyTitleRunes), task.ID)
				if ready != "" {
					line += "; " + ready
				}
				return line
			}
		}
		return fmt.Sprintf("anjir2: %s done (%s, %s): %s. Details: anjir2 show %s",
			task.ID, tier, taskDuration(task), oneLine(task.Title, notifyTitleRunes), task.ID)
	case "ready":
		tier := task.Tier
		if tier == "" {
			tier = "one-shot"
		}
		if strings.HasPrefix(newestMergeLine(events), "ready: held ") {
			return fmt.Sprintf("anjir2: %s ready (%s): %s. It is held: anjir2 continue %s lands it as a squash commit",
				task.ID, tier, oneLine(task.Title, notifyTitleRunes), task.ID)
		}
		return fmt.Sprintf("anjir2: %s ready (%s): %s. It applies on a clean main checkout: anjir2 continue %s",
			task.ID, tier, oneLine(task.Title, notifyTitleRunes), task.ID)
	case "stopped":
		return fmt.Sprintf("anjir2: %s stopped: %s. It needs a decision: anjir2 show %s",
			task.ID, lastEscalate(events), task.ID)
	}
	return ""
}

// newestMergeLine returns the newest merge event line of events, or "".
func newestMergeLine(events []ledger.Event) string {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == "merge" {
			return events[i].Line
		}
	}
	return ""
}

// readyChildNotice is the ready-child part of a spec parent's done notice:
// one sentence per child the parent reported as ready or held, "" when there
// is none.
func readyChildNotice(events []ledger.Event) string {
	var parts []string
	for _, ev := range events {
		f := strings.Fields(ev.Line)
		if ev.Kind != "report" || len(f) != 4 || f[0] != "child" {
			continue
		}
		switch f[3] {
		case "ready":
			parts = append(parts, fmt.Sprintf("child %s is ready to apply", f[2]))
		case "held":
			parts = append(parts, fmt.Sprintf("child %s is held; anjir2 continue %s lands it", f[2], f[2]))
		}
	}
	return strings.Join(parts, ",")
}

// specTickets reads the ticket count of a spec tier parent from the plan
// dispatch event the spec phase records ("plan: <n> tickets: <ids>").
func specTickets(events []ledger.Event) (int, bool) {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind != "dispatch" {
			continue
		}
		rest, ok := strings.CutPrefix(events[i].Line, "plan: ")
		if !ok {
			continue
		}
		num, _, ok := strings.Cut(rest, " tickets: ")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(num)
		if err != nil || n < 0 {
			continue
		}
		return n, true
	}
	return 0, false
}

// taskDuration is the rounded run time of a landed task, such as "6m19s".
func taskDuration(task ledger.Task) string {
	if !task.FinishedAt.Valid {
		return "0s"
	}
	start, err := time.Parse(time.RFC3339, task.CreatedAt)
	if err != nil {
		return "0s"
	}
	end, err := time.Parse(time.RFC3339, task.FinishedAt.String)
	if err != nil || end.Before(start) {
		return "0s"
	}
	return end.Sub(start).Round(time.Second).String()
}

// lastEscalate is the last escalate event's line, with its bookkeeping markers
// stripped, flattened to one line and cut to notifyEscalateRunes. The manager
// pane reads what happened, never a [run:<id>] or [dry-run] marker.
func lastEscalate(events []ledger.Event) string {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == "escalate" {
			return oneLine(watchdog.StripMarkers(events[i].Line), notifyEscalateRunes)
		}
	}
	return "no reason recorded"
}

// oneLine replaces line breaks with spaces and cuts s to at most n runes.
func oneLine(s string, n int) string {
	s = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s)
	return cutRunes(s, n)
}

// cutRunes truncates s to at most n runes.
func cutRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) > n {
		return string(runes[:n])
	}
	return s
}
