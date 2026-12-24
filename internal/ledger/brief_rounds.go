package ledger

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// BriefRoundsLimit is the count of blocked brief rounds on one goal after
// which another round needs the user's or a delegate's recorded yes.
const BriefRoundsLimit = 2

// briefRoundsListed is how many blocked rounds a text or a refusal lists.
const briefRoundsListed = 5

// BlockedBriefRound is one blocked brief round of a goal: the task id and the
// whole reason after the verdict prefix, not cut.
type BlockedBriefRound struct {
	ID     string
	Reason string
}

// BriefRoundsListed is how many blocked rounds a refusal lists.
func BriefRoundsListed() int { return briefRoundsListed }

// briefTaskNumber is the number after "T-" in a task id, or 0 when there is
// none. Tasks sort by id text elsewhere, which puts T-10 before T-9.
func briefTaskNumber(id string) int64 {
	if !strings.HasPrefix(id, "T-") {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimPrefix(id, "T-"), 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// BriefVerdict is a task's newest brief review result: whether one exists,
// whether it blocks, whether an earlier one blocked, and the blocking reason
// after the prefix.
type BriefVerdict struct {
	Found        bool
	Blocking     bool
	EarlierBlock bool
	Reason       string
}

// NewestBriefVerdict finds the newest `brief: OK` or `brief: blocking` verdict
// of a task, oldest event first. Other verdict lines and other event kinds are
// not brief review results.
func NewestBriefVerdict(events []Event) BriefVerdict {
	var v BriefVerdict
	for _, ev := range events {
		if ev.Kind != "verdict" {
			continue
		}
		blocking := strings.HasPrefix(ev.Line, "brief: blocking")
		if !blocking && !strings.HasPrefix(ev.Line, "brief: OK") {
			continue
		}
		if v.Found && v.Blocking {
			v.EarlierBlock = true
		}
		v.Found = true
		v.Blocking = blocking
		if blocking {
			v.Reason = strings.TrimPrefix(ev.Line, "brief: blocking:")
		} else {
			v.Reason = ""
		}
	}
	return v
}

// BlockedBriefRounds returns the goal's blocked brief rounds, oldest first by
// task number, and the first error of events. The goal is every task titled
// title that is not done (none when title is empty) plus the supersedes chain
// that starts at from; a task counts only above the newest done task of the
// title, and once, when its newest brief review result blocks.
// The next id of the chain is the line of the task's last supersedes event,
// read from the same events function.
func BlockedBriefRounds(tasks []Task, title, from string, events func(id string) ([]Event, error)) ([]BlockedBriefRound, error) {
	goal := map[string]bool{}
	var newestDone int64
	if title != "" {
		for _, task := range tasks {
			if task.Title != title {
				continue
			}
			if task.Status == "done" {
				if n := briefTaskNumber(task.ID); n > newestDone {
					newestDone = n
				}
				continue
			}
			goal[task.ID] = true
		}
	}
	chain := map[string]bool{}
	for id := strings.TrimSpace(from); id != "" && !chain[id]; {
		chain[id] = true
		goal[id] = true
		evs, err := events(id)
		if err != nil {
			return nil, err
		}
		next := ""
		found := false
		for i := len(evs) - 1; i >= 0; i-- {
			if evs[i].Kind == "supersedes" {
				next, found = evs[i].Line, true
				break
			}
		}
		if !found {
			break
		}
		id = strings.TrimSpace(next)
	}
	var blocked []BlockedBriefRound
	for id := range goal {
		if briefTaskNumber(id) <= newestDone {
			continue
		}
		evs, err := events(id)
		if err != nil {
			return nil, err
		}
		if v := NewestBriefVerdict(evs); v.Blocking {
			blocked = append(blocked, BlockedBriefRound{ID: id, Reason: v.Reason})
		}
	}
	slices.SortStableFunc(blocked, func(a, b BlockedBriefRound) int {
		return cmp.Compare(briefTaskNumber(a.ID), briefTaskNumber(b.ID))
	})
	return blocked, nil
}

// BriefRoundsText is the one sentence the board and anjir2 show print for a
// goal's blocked brief rounds, and "" when there is no round.
func BriefRoundsText(rounds []BlockedBriefRound) string {
	if len(rounds) == 0 {
		return ""
	}
	noun := "rounds"
	if len(rounds) == 1 {
		noun = "round"
	}
	listed := rounds
	if len(listed) > briefRoundsListed {
		listed = listed[len(listed)-briefRoundsListed:]
	}
	ids := make([]string, 0, len(listed))
	for _, r := range listed {
		ids = append(ids, r.ID)
	}
	list := strings.Join(ids, ", ")
	if more := len(rounds) - len(listed); more > 0 {
		list += fmt.Sprintf(", +%d more", more)
	}
	text := fmt.Sprintf("%d blocked brief %s on this goal: %s", len(rounds), noun, list)
	if len(rounds) >= BriefRoundsLimit {
		text += "; the next one needs a yes"
	}
	return text
}
