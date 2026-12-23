package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// cmdNoteDecisions handles note T-n --decision D-n[,D-m] [--from <seat>].
func cmdNoteDecisions(taskID string, args []string, usageLine string) error {
	if len(args) == 0 {
		return errors.New(usageLine)
	}
	ids, err := parseDecisionIDs(args[0])
	if err != nil {
		return err
	}
	from := ""
	if len(args) > 1 {
		if len(args) != 3 || args[1] != "--from" {
			return errors.New(usageLine)
		}
		from = args[2]
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	if err := app.New(app.Opts{}).NoteDecisions(repo, taskID, from, ids); err != nil {
		return err
	}
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = fmt.Sprintf("D-%d", id)
	}
	fmt.Printf("note: the next review of %s reads %s; a review that already runs does not\n", taskID, strings.Join(names, ", "))
	return nil
}

// parseDecisionIDs parses a comma list of D-n ids, each a number of at least 1,
// and drops repeats.
func parseDecisionIDs(value string) ([]int64, error) {
	var ids []int64
	seen := map[int64]bool{}
	for _, part := range strings.Split(value, ",") {
		num, cut := strings.CutPrefix(part, "D-")
		id, err := strconv.ParseInt(num, 10, 64)
		if !cut || err != nil || id < 1 {
			return nil, fmt.Errorf("%q is not a decision id like D-3", part)
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids, nil
}
