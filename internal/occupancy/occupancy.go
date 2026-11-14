package occupancy

import (
	"sort"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// Row represents aggregated occupancy data for a (seat, model) pair.
type Row struct {
	Seat          string
	Model         string
	Workstations  []string       // sorted, unique, each "harness" or "harness via provider"
	Runs          int            // total runs
	Done          int            // runs with status "done"
	Stopped       int            // runs with status "stopped"
	Landed        map[string]int // tier -> tasks that landed
	LandedNoFix   int            // landed tasks with no "fix:" dispatch
	TasksWithFix  int            // count of tasks that had a "fix:" dispatch event (once per task)
	Verdicts      map[string]int // "ok" or "blocking"
	MedianSeconds float64
	LastUsed      string
	Ceiling       string
}

// evidenceN is the number of consecutive "done" runs and landed tasks needed for ceiling.
const evidenceN = 3

// tierOrder defines the order of tiers from lowest to highest.
var tierOrder = []string{"one-shot", "reviewed", "spec"}

// runKey is the key for grouping runs by (seat, model).
type runKey struct {
	seat  string
	model string
}

// legacyReviewerRole is the role word earlier ledgers stored for a reviewer run.
const legacyReviewerRole = "reviewer"

// Compute aggregates tasks, runs, and events into occupancy rows.
// The inputs are plain slices; the function does no IO.
// Key = (run.Role, NormalizeModel(run.Model)).
// reviewerSeats are the names of every seat that reviews (does = review): only
// their runs count verdicts. The caller reads them from the project.
// Output is sorted by Seat, then Model.
func Compute(tasks []ledger.Task, runs []ledger.Run, events []ledger.Event, reviewerSeats ...string) []Row {
	reviewers := make(map[string]bool, len(reviewerSeats))
	for _, n := range reviewerSeats {
		reviewers[n] = true
	}
	// Rows of earlier ledgers carry the role word instead of a seat name.
	reviewers[legacyReviewerRole] = true
	// Build task map for quick lookup
	taskMap := make(map[string]ledger.Task)
	for _, t := range tasks {
		taskMap[t.ID] = t
	}

	// Build event map: task -> events
	eventMap := make(map[string][]ledger.Event)
	for _, e := range events {
		eventMap[e.Task] = append(eventMap[e.Task], e)
	}

	// Group runs by (role, normalized model)
	runGroups := make(map[runKey][]ledger.Run)

	for _, r := range runs {
		key := runKey{seat: r.Role, model: NormalizeModel(r.Model)}
		runGroups[key] = append(runGroups[key], r)
	}

	// Build rows
	var rows []Row
	for key, groupRuns := range runGroups {
		row := buildRow(key, groupRuns, taskMap, eventMap, runs, reviewers)
		rows = append(rows, row)
	}

	// Sort by Seat, then Model
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Seat != rows[j].Seat {
			return rows[i].Seat < rows[j].Seat
		}
		return rows[i].Model < rows[j].Model
	})

	return rows
}

func buildRow(key runKey, groupRuns []ledger.Run, taskMap map[string]ledger.Task, eventMap map[string][]ledger.Event, allRuns []ledger.Run, reviewers map[string]bool) Row {
	row := Row{
		Seat:     key.seat,
		Model:    key.model,
		Landed:   make(map[string]int),
		Verdicts: make(map[string]int),
	}

	// Collect workstations (harness or "harness via provider")
	workstationSet := make(map[string]struct{})
	for _, r := range groupRuns {
		ws := r.Harness
		// Check if model had a provider prefix
		if strings.Contains(r.Model, "/") {
			ws = r.Harness + " via " + strings.Split(r.Model, "/")[0]
		}
		workstationSet[ws] = struct{}{}
	}
	row.Workstations = sortedUnique(workstationSet)

	// Count runs, done, stopped
	for _, r := range groupRuns {
		row.Runs++
		switch r.Status {
		case "done":
			row.Done++
		case "stopped":
			row.Stopped++
		}
	}

	// Collect task IDs this row has runs in, and track the last run per task
	// For landing credit: only the last run (latest StartedAt, then highest ID) of each seat in a task
	// gets credit, and only when that last run has status "done" and the task is "done"
	taskIDs := make(map[string]struct{})
	taskLastRun := make(map[string]ledger.Run) // taskID -> last run in that task for this (seat, model)
	for _, r := range groupRuns {
		taskIDs[r.Task] = struct{}{}
		existing, ok := taskLastRun[r.Task]
		if !ok {
			taskLastRun[r.Task] = r
		} else {
			// Compare: later StartedAt wins, then higher ID
			if r.StartedAt > existing.StartedAt || (r.StartedAt == existing.StartedAt && r.ID > existing.ID) {
				taskLastRun[r.Task] = r
			}
		}
	}

	// Compute landed, landedNoFix, tasksWithFix
	// Only credit tasks where this row's last run is the one that gets landing credit
	landedTasks := make(map[string]string) // taskID -> tier
	for taskID, lastRun := range taskLastRun {
		task, ok := taskMap[taskID]
		if !ok {
			continue
		}
		// Only credit if task is done AND the last run for this seat in this task is done
		if task.Status == "done" && lastRun.Status == "done" {
			landedTasks[taskID] = task.Tier
			row.Landed[task.Tier]++
		}
	}

	// Count landedNoFix and tasksWithFix
	for taskID := range landedTasks {
		taskEvents := eventMap[taskID]
		hasFix := false
		for _, e := range taskEvents {
			if e.Kind == "dispatch" && strings.HasPrefix(e.Line, "fix:") {
				hasFix = true
				break
			}
		}
		if !hasFix {
			row.LandedNoFix++
		}
	}

	// TasksWithFix: count tasks with "fix:" dispatch events (once per task)
	for taskID := range taskIDs {
		taskEvents := eventMap[taskID]
		for _, e := range taskEvents {
			if e.Kind == "dispatch" && strings.HasPrefix(e.Line, "fix:") {
				row.TasksWithFix++
				break // count once per task
			}
		}
	}

	// Verdicts: only for reviewer-seat runs, when all reviewer runs in a task normalize to one model
	// First, collect all reviewer-seat runs per task to check model consistency
	taskReviewerModels := make(map[string]map[string]struct{}) // task -> set of normalized models
	for _, r := range allRuns {
		if reviewers[r.Role] {
			if taskReviewerModels[r.Task] == nil {
				taskReviewerModels[r.Task] = make(map[string]struct{})
			}
			taskReviewerModels[r.Task][NormalizeModel(r.Model)] = struct{}{}
		}
	}

	// Group runs by task
	taskRuns := make(map[string][]ledger.Run)
	for _, r := range groupRuns {
		taskRuns[r.Task] = append(taskRuns[r.Task], r)
	}

	for taskID, taskRunList := range taskRuns {
		// Check if all runs in this task are reviewer-seat runs
		allCodeReviewer := true
		for _, r := range taskRunList {
			if !reviewers[r.Role] {
				allCodeReviewer = false
				break
			}
		}
		if !allCodeReviewer {
			continue
		}

		// Check if all reviewer-seat runs for this task normalize to the same model
		if len(taskReviewerModels[taskID]) != 1 {
			continue // Skip verdicts if multiple models
		}

		// Get task events
		taskEvents := eventMap[taskID]
		for _, e := range taskEvents {
			if e.Kind == "verdict" || strings.HasPrefix(e.Line, "verify: ") {
				line := e.Line
				if strings.Contains(line, "VERDICT: OK") {
					row.Verdicts["ok"]++
				} else if strings.Contains(line, "VERDICT: blocking") {
					row.Verdicts["blocking"]++
				}
			}
		}
	}

	// MedianSeconds
	var durations []float64
	for _, r := range groupRuns {
		if r.EndedAt.Valid {
			started, err1 := time.Parse(time.RFC3339, r.StartedAt)
			ended, err2 := time.Parse(time.RFC3339, r.EndedAt.String)
			if err1 == nil && err2 == nil {
				dur := ended.Sub(started).Seconds()
				durations = append(durations, dur)
			}
		}
	}
	row.MedianSeconds = median(durations)

	// LastUsed: latest StartedAt
	var latestStart string
	for _, r := range groupRuns {
		if r.StartedAt > latestStart {
			latestStart = r.StartedAt
		}
	}
	row.LastUsed = latestStart

	// Ceiling: highest tier with Landed[tier] >= 3 AND last 3 runs all "done"
	row.Ceiling = computeCeiling(groupRuns, row.Landed)

	return row
}

func sortedUnique(set map[string]struct{}) []string {
	result := make([]string, 0, len(set))
	for ws := range set {
		result = append(result, ws)
	}
	sort.Strings(result)
	return result
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := make([]float64, len(values))
	copy(sorted, values)
	sort.Float64s(sorted)

	n := len(sorted)
	if n%2 == 1 {
		return sorted[n/2]
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2
}

func computeCeiling(runs []ledger.Run, landed map[string]int) string {
	// Filter to only "done" or "stopped" runs (ignore "running")
	var filteredRuns []ledger.Run
	for _, r := range runs {
		if r.Status == "done" || r.Status == "stopped" {
			filteredRuns = append(filteredRuns, r)
		}
	}

	// Sort runs by StartedAt, then ID, descending to get the most recent
	sortedRuns := make([]ledger.Run, len(filteredRuns))
	copy(sortedRuns, filteredRuns)
	sort.Slice(sortedRuns, func(i, j int) bool {
		if sortedRuns[i].StartedAt != sortedRuns[j].StartedAt {
			return sortedRuns[i].StartedAt > sortedRuns[j].StartedAt
		}
		return sortedRuns[i].ID > sortedRuns[j].ID
	})

	// Check each tier from highest to lowest
	for i := len(tierOrder) - 1; i >= 0; i-- {
		tier := tierOrder[i]
		if landed[tier] < evidenceN {
			continue
		}

		// Check if last 3 runs are all "done"
		if len(sortedRuns) < evidenceN {
			continue
		}

		allDone := true
		for j := 0; j < evidenceN; j++ {
			if sortedRuns[j].Status != "done" {
				allDone = false
				break
			}
		}

		if allDone {
			return tier
		}
	}

	return "none yet"
}
