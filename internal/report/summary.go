package report

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// RunTokens is the token usage of one run, read from the harness's session
// files. Err says why the usage is unavailable; when it is set the counts are
// not meaningful.
type RunTokens struct {
	Calls      int
	Input      int64
	Output     int64
	CacheRead  int64
	CacheWrite int64
	Err        string
}

// Summary writes a deterministic plain-text account of a task's work.
// tokens is aligned with runs: tokens[i] belongs to runs[i]. Empty tokens
// means usage was not measured; any other length must match runs.
// decisions are the printable decision lines, already stripped of their
// internal markers and in time order (see watchdog.DecisionLines).
func Summary(w io.Writer, t ledger.Task, runs []ledger.Run, events []ledger.Event, tokens []RunTokens, diffstat string, decisions []string) error {
	if len(tokens) != 0 && len(tokens) != len(runs) {
		return fmt.Errorf("summary: %d token entries for %d runs", len(tokens), len(runs))
	}
	if _, err := fmt.Fprintf(w, "Task: %s — %s\nTier: %s\nStatus: %s\n", t.ID, t.Title, t.Tier, t.Status); err != nil {
		return err
	}
	if t.Status == "stopped" {
		cause, reason := "", ""
		for _, event := range events {
			switch event.Kind {
			case "cause":
				cause = event.Line
			case "escalate":
				reason = event.Line
			}
		}
		if cause != "" {
			if _, err := fmt.Fprintf(w, "stop cause: %s\n", cause); err != nil {
				return err
			}
		}
		if reason != "" {
			if _, err := fmt.Fprintf(w, "stop reason: %s\n", reason); err != nil {
				return err
			}
		}
	}
	if t.Status == "closed" {
		for _, event := range events {
			if event.Kind == "close" {
				if _, err := fmt.Fprintf(w, "Closed: %s\n", event.Line); err != nil {
					return err
				}
				break
			}
		}
	}
	for _, event := range events {
		if event.Kind == "tier" {
			if _, err := fmt.Fprintf(w, "Tier reason: %s\n", event.Line); err != nil {
				return err
			}
			break
		}
	}
	for _, event := range events {
		if event.Kind == "required" {
			if _, err := fmt.Fprintf(w, "%s\n", event.Line); err != nil {
				return err
			}
			break
		}
	}
	for _, event := range events {
		if event.Kind == "supersedes" {
			if _, err := fmt.Fprintf(w, "Supersedes: %s\n", event.Line); err != nil {
				return err
			}
			break
		}
	}
	if t.Decision != 0 {
		if _, err := fmt.Fprintf(w, "Decision: D-%d\n", t.Decision); err != nil {
			return err
		}
	}
	if _, err := io.WriteString(w, "Runs:\n"); err != nil {
		return err
	}
	for i, run := range runs {
		duration := "unknown"
		start, startErr := time.Parse(time.RFC3339, run.StartedAt)
		if run.EndedAt.Valid && startErr == nil {
			if end, err := time.Parse(time.RFC3339, run.EndedAt.String); err == nil {
				duration = end.Sub(start).String()
			}
		}
		// The seat comes first, so the run line names who did the work; an old
		// run keeps its stored role. When an actor is recorded, it is shown in
		// parentheses after the seat.
		who := run.Harness + " / " + run.Model
		if run.Role != "" {
			who = run.Role
			if run.Actor.Valid && run.Actor.String != "" {
				who = run.Role + " (" + run.Actor.String + ")"
			}
			who = who + " " + run.Harness + " / " + run.Model
		}
		hand := ""
		if run.Origin == ledger.OriginHand {
			hand = " (hand)"
		}
		if _, err := fmt.Fprintf(w, "- %s: %s (%s)%s\n", who, duration, run.Status, hand); err != nil {
			return err
		}
		if _, err := io.WriteString(w, runTokensLine(tokens, i)+"\n"); err != nil {
			return err
		}
	}
	if len(tokens) != 0 {
		if _, err := io.WriteString(w, totalTokensLine(tokens)+"\n"); err != nil {
			return err
		}
	}
	for _, event := range events {
		switch event.Kind {
		case "test":
			if _, err := fmt.Fprintf(w, "Test result: %s\n", event.Line); err != nil {
				return err
			}
		case "gate-host":
			if _, err := fmt.Fprintf(w, "Gate: %s\n", event.Line); err != nil {
				return err
			}
		case "verdict":
			if _, err := fmt.Fprintf(w, "Verdict: %s\n", event.Line); err != nil {
				return err
			}
		case "merge":
			if _, err := fmt.Fprintf(w, "Merge: %s\n", event.Line); err != nil {
				return err
			}
		case "watchdog":
			// The bookkeeping markers of a row ([fp:...], [run:...], [dry-run])
			// are internal: the summary prints the line a person wrote.
			if _, err := fmt.Fprintf(w, "Watchdog: %s\n", ledger.StripMarkers(event.Line)); err != nil {
				return err
			}
		}
	}
	if err := decisionBlock(w, decisions); err != nil {
		return err
	}
	_, err := fmt.Fprintf(w, "Diffstat:\n%s", diffstat)
	return err
}

// decisionBlock writes the "Watchdog decisions:" block: every decision the
// watchdog or a decider made for the task, one line per row in time order, so
// the user can revert any of them. The internal markers ([fp:...], [dry-run],
// [run:...]) are stripped. A task without a decision gets no block at all.
func decisionBlock(w io.Writer, lines []string) error {
	if len(lines) == 0 {
		return nil
	}
	if _, err := io.WriteString(w, "Watchdog decisions:\n"); err != nil {
		return err
	}
	for _, line := range lines {
		if _, err := fmt.Fprintf(w, "- %s\n", line); err != nil {
			return err
		}
	}
	return nil
}

// runTokensLine is the token line under run i: its usage, the reason it is
// unavailable, or that usage was not measured at all.
func runTokensLine(tokens []RunTokens, i int) string {
	if len(tokens) == 0 {
		return "  tokens: not measured"
	}
	if tokens[i].Err != "" {
		return "  tokens unavailable: " + tokens[i].Err
	}
	return "  tokens: " + countsText(tokens[i].Input, tokens[i].Output, tokens[i].CacheRead)
}

// totalTokensLine sums the runs whose usage is available and says how many
// runs are left out.
func totalTokensLine(tokens []RunTokens) string {
	var sum RunTokens
	missing := 0
	for _, tk := range tokens {
		if tk.Err != "" {
			missing++
			continue
		}
		sum.Input += tk.Input
		sum.Output += tk.Output
		sum.CacheRead += tk.CacheRead
	}
	line := "Tokens total: " + countsText(sum.Input, sum.Output, sum.CacheRead)
	if missing > 0 {
		line += fmt.Sprintf(" (%d of %d runs unavailable)", missing, len(tokens))
	}
	return line
}

// countsText formats token counts as "in <n> / out <n> (cached <n>)".
func countsText(in, out, cached int64) string {
	return fmt.Sprintf("in %d / out %d (cached %d)", in, out, cached)
}

// ReviewSection writes the task's review section to w: the newest reviewer
// report's path, its body clipped to reviewBodyLines lines, and the paths of
// every older reviewer report. When the task has no reviewer report, it writes
// nothing and returns nil.
func ReviewSection(w io.Writer, inboxDir, task string) error {
	reports := ReviewerReports(inboxDir, task)
	if len(reports) == 0 {
		return nil
	}
	newest := reports[0]
	if _, err := fmt.Fprintf(w, "\nREVIEW:\n%s\n", newest.Path); err != nil {
		return err
	}
	data, err := os.ReadFile(newest.Path)
	if err != nil {
		return fmt.Errorf("read review report: %w", err)
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) > reviewBodyLines {
		if _, err := fmt.Fprintf(w, "%s\n... %d more lines\n", strings.Join(lines[:reviewBodyLines], "\n"), len(lines)-reviewBodyLines); err != nil {
			return err
		}
	} else {
		if _, err := fmt.Fprintf(w, "%s\n", strings.Join(lines, "\n")); err != nil {
			return err
		}
	}
	for _, older := range reports[1:] {
		if _, err := fmt.Fprintf(w, "older: %s\n", older.Path); err != nil {
			return err
		}
	}
	return nil
}

// reviewBodyLines is how many lines of the newest reviewer report ReviewSection
// prints before clipping with "... N more lines".
const reviewBodyLines = 40
