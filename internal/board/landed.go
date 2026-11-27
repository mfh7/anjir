package board

import (
	"slices"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// landedLimit is how many landings the landed box lists, newest first.
const landedLimit = 5

// handMark is what close --landed adds after the commit of a hand landing's
// merge line (cmd/anjir2/internal/app/close_landed.go).
const handMark = " (by hand)"

// briefFixedPrefix starts the ledger claim that ties a task stopped by brief
// gaps to the task whose --brief-fixed answered them (flow.BriefFixedKey).
const briefFixedPrefix = "brief-fixed:"

// Landing is one landed task of the landed box: a "merge" event whose line
// starts "landed ".
type Landing struct {
	// At is the merge event's time.
	At    time.Time
	Task  string
	Title string
	// SHA is the commit the line names, cut to 7 characters; empty when the
	// line names no hex commit.
	SHA string
	// Took is the task's time from created to finished; 0 when either is
	// missing.
	Took time.Duration
	// ByHand is true for a landing close --landed recorded.
	ByHand bool
	// Tier is the task's tier, so a one-shot landing reads as one.
	Tier string
	// ReviewOK is true when the task's newest code-review verdict, of the
	// review or of the verification, is OK.
	ReviewOK bool
	// Reviewer is the model of the task's newest reviewer round, without its
	// harness; empty when the task had none.
	Reviewer string
}

// Relaunch is a task that did not land because its brief had blocking gaps,
// and the task whose --brief-fixed answered them.
type Relaunch struct{ From, To string }

// landingsOf is the newest landedLimit landings of allLandings.
func landingsOf(tasks []ledger.Task, events map[string][]ledger.Event) []Landing {
	out := allLandings(tasks, events)
	return out[:min(len(out), landedLimit)]
}

// allLandings is every landing, newest first; on the same time the higher task
// id comes first.
func allLandings(tasks []ledger.Task, events map[string][]ledger.Event) []Landing {
	var out []Landing
	for _, t := range tasks {
		for _, ev := range events[t.ID] {
			if ev.Kind != "merge" || !strings.HasPrefix(ev.Line, landedLinePrefix) {
				continue
			}
			l := Landing{
				At:     parseTime(ev.Time),
				Task:   t.ID,
				Title:  t.Title,
				SHA:    landedSHA(ev.Line),
				ByHand: strings.Contains(ev.Line, handMark),
				Tier:   t.Tier,
			}
			if t.FinishedAt.Valid {
				created, finished := parseTime(t.CreatedAt), parseTime(t.FinishedAt.String)
				if !created.IsZero() && !finished.IsZero() {
					l.Took = max(finished.Sub(created), 0)
				}
			}
			l.ReviewOK, l.Reviewer = reviewOf(events[t.ID])
			out = append(out, l)
		}
	}
	slices.SortStableFunc(out, func(a, b Landing) int {
		if c := b.At.Compare(a.At); c != 0 {
			return c
		}
		return IDCmp(b.Task, a.Task)
	})
	return out
}

// landedSHA is the commit a landed line names after " as ", cut to 7
// characters, or "" when that word is not a hex commit of 7 characters or more
// (an early flow wrote the commit subject there).
func landedSHA(line string) string {
	_, rest, ok := strings.Cut(line, " as ")
	if !ok {
		return ""
	}
	word := rest
	if i := strings.IndexAny(rest, " ;"); i >= 0 {
		word = rest[:i]
	}
	if len(word) < 7 || strings.Trim(word, "0123456789abcdef") != "" {
		return ""
	}
	return word[:7]
}

// reviewOf reads a task's events for its newest code-review verdict, of the
// review or of the verification, and the model of its newest reviewer round.
// Brief verdicts do not count.
func reviewOf(events []ledger.Event) (ok bool, model string) {
	for _, ev := range events {
		switch {
		case ev.Kind == "verdict" && !strings.HasPrefix(ev.Line, "brief: "):
			ok = strings.HasSuffix(ev.Line, "VERDICT: OK")
		case ev.Kind == "dispatch":
			if m, found := reviewerModel(ev.Line); found {
				model = m
			}
		}
	}
	return ok, model
}

// reviewerModel is the model of a reviewer dispatch line, "<label>
// <harness>/<model> pane <pane>" (internal/flow/review.go
// reviewerDispatchLine), without the harness. found is true for such a
// dispatch even when its lane names no model (laneName writes the harness
// alone then), so the caller can clear the model of an older round.
func reviewerModel(line string) (model string, found bool) {
	var rest string
	for _, label := range []string{"verification reviewer ", "reviewer part A ", "reviewer part B ", "reviewer "} {
		if r, ok := strings.CutPrefix(line, label); ok {
			rest = r
			break
		}
	}
	lane, _, ok := strings.Cut(rest, " pane ")
	if !ok {
		return "", false
	}
	_, model, _ = strings.Cut(lane, "/")
	return model, true
}

// relaunchesOf is the relaunch of each listed landing whose task answered the
// blocking brief gaps of a closed task, in the order of landings. It reads the
// brief-fixed claim of every closed task in one query; a failed read leaves
// none.
func relaunchesOf(l *ledger.Ledger, tasks []ledger.Task, landings []Landing) []Relaunch {
	var keys []string
	for _, t := range tasks {
		if t.Status == "closed" {
			keys = append(keys, briefFixedPrefix+t.ID)
		}
	}
	if len(keys) == 0 || len(landings) == 0 {
		return nil
	}
	claims, err := l.Settings(keys...)
	if err != nil {
		return nil
	}
	from := map[string]string{}
	for key, value := range claims {
		// A claim's value is "<unix expiry>:<owner>" (ledger.Claim).
		if _, to, ok := strings.Cut(value, ":"); ok {
			from[to] = strings.TrimPrefix(key, briefFixedPrefix)
		}
	}
	var out []Relaunch
	for _, ld := range landings {
		if f, ok := from[ld.Task]; ok {
			out = append(out, Relaunch{From: f, To: ld.Task})
		}
	}
	return out
}
