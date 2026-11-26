package board

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// apiErrorPrefix opens the line of an api-block event, the way
// internal/flow/guard.go:399 writes it ("api error: " + apiLabel). The board
// imports none of the flow, so the prefix is copied here.
const apiErrorPrefix = "api error: "

// Provider is one model's state on the board's providers box: whether a
// provider error blocks it, since when, which tasks run it now, when it last
// started and last ended, and the changed-line cap its table sets.
type Provider struct {
	Model string
	// Lane is the quota lane of the model's newest run, the name anjir2 quota
	// prints ("claude", "chatgpt", "kenari", "zai"); the model's provider part,
	// or the model itself, when the run maps to no lane.
	Lane string
	// Cap is max_changed_lines of the model's [models] table; 0 means no cap,
	// either no table at all or a table without the key.
	Cap int
	// Blocked is true while a block of the model is at or after the end of the
	// model's newest done run (or while it has a block and no done run).
	Blocked bool
	// Since is the time of the first block that still counts; zero when the
	// model is not blocked.
	Since time.Time
	// Label is the text of the newest such block without apiErrorPrefix; empty
	// when the model is not blocked.
	Label string
	// InUse holds the tasks that run the model now, in id order.
	InUse []string
	// LastStart is the newest start of a run of the model; LastUsed the newest
	// end of a run that ended, zero when none ended.
	LastStart, LastUsed time.Time
}

// OffHours is one model's not_during windows from the project config, as the
// config writes them. The board reads them from Options.Models, never from the
// config itself.
type OffHours struct {
	Model   string
	Windows []string
}

// providersOf derives one Provider per model that a run started today or a
// running run uses, sorted by model. It is pure: the board reads no config and
// no clock here.
func providersOf(runs map[string][]ledger.Run, events map[string][]ledger.Event, now time.Time) []Provider {
	y, m, d := now.Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, now.Location())

	used := make(map[string]bool)
	for _, taskRuns := range runs {
		for _, r := range taskRuns {
			if r.Model == "" {
				continue
			}
			if r.Status == "running" || !parseTime(r.StartedAt).Before(midnight) {
				used[r.Model] = true
			}
		}
	}
	if len(used) == 0 {
		return nil
	}
	blocks := blocksByModel(runs, events)
	out := make([]Provider, 0, len(used))
	for model := range used {
		out = append(out, providerOf(model, runs, blocks[model]))
	}
	slices.SortFunc(out, func(a, b Provider) int { return cmp.Compare(a.Model, b.Model) })
	return out
}

// providerOf is the state of one model, from the runs of every task and the
// model's blocks.
func providerOf(model string, runs map[string][]ledger.Run, blocks []block) Provider {
	p := Provider{Model: model}
	var newestDoneID int64
	var newestDoneEnd time.Time
	for _, taskRuns := range runs {
		for _, r := range taskRuns {
			if r.Model != model {
				continue
			}
			if start := parseTime(r.StartedAt); p.Lane == "" || start.After(p.LastStart) {
				p.LastStart = start
				p.Lane = laneOf(r.Harness, model)
			}
			if r.EndedAt.Valid {
				if end := parseTime(r.EndedAt.String); end.After(p.LastUsed) {
					p.LastUsed = end
				}
			}
			if r.Status == "running" && !slices.Contains(p.InUse, r.Task) {
				p.InUse = append(p.InUse, r.Task)
			}
			if r.Status == "done" && (newestDoneID == 0 || parseTime(r.EndedAt.String).After(newestDoneEnd)) {
				// The newest done run is the one that ended last; newestDoneID only
				// marks that one exists.
				newestDoneID, newestDoneEnd = r.ID, parseTime(r.EndedAt.String)
			}
		}
	}
	slices.SortFunc(p.InUse, IDCmp)

	counted := make([]block, 0, len(blocks))
	for _, b := range blocks {
		if newestDoneID == 0 || !b.at.Before(newestDoneEnd) {
			counted = append(counted, b)
		}
	}
	slices.SortStableFunc(counted, func(a, b block) int {
		if c := a.at.Compare(b.at); c != 0 {
			return c
		}
		return cmp.Compare(a.id, b.id)
	})
	if len(counted) > 0 {
		p.Blocked = true
		p.Since = counted[0].at
		p.Label = counted[len(counted)-1].line
	}
	return p
}

// capProviders sets each provider's cap from its [models] table; a model with
// no table gets 0.
func capProviders(providers []Provider, models map[string]config.ModelOverride) {
	for i := range providers {
		providers[i].Cap = models[providers[i].Model].MaxChangedLines
	}
}

// offHoursOf lists every [models] table that has a not_during, sorted by model
// and with the windows as written. It reads no clock and no run, so a model
// that never ran today still has its row.
func offHoursOf(models map[string]config.ModelOverride) []OffHours {
	var out []OffHours
	for model, m := range models {
		if len(m.NotDuring) == 0 {
			continue
		}
		out = append(out, OffHours{Model: model, Windows: slices.Clone(m.NotDuring)})
	}
	if len(out) == 0 {
		return nil
	}
	slices.SortFunc(out, func(a, b OffHours) int { return cmp.Compare(a.Model, b.Model) })
	return out
}

// block is one api-block event of a model: when it happened, its event id and
// its line after apiErrorPrefix.
type block struct {
	at   time.Time
	id   int64
	line string
}

// blocksByModel maps each model to its api-block events, from the events of
// every task. An event no stopped run of its task spans names no model and is
// passed over.
func blocksByModel(runs map[string][]ledger.Run, events map[string][]ledger.Event) map[string][]block {
	out := make(map[string][]block)
	for task, evs := range events {
		for _, e := range evs {
			if e.Kind != kindAPIBlock {
				continue
			}
			model, ok := blockModel(runs[task], e)
			if !ok {
				continue
			}
			at := parseTime(e.Time)
			if at.IsZero() {
				continue
			}
			out[model] = append(out[model], block{
				at:   at,
				id:   e.ID,
				line: strings.TrimPrefix(e.Line, apiErrorPrefix),
			})
		}
	}
	return out
}

// blockModel is the model of the run an api-block event belongs to: the task's
// stopped run that spans the event, the one that ends first, the lower id on a
// tie. Run and event times are cut to whole seconds, because event times are.
// ok is false when no stopped run spans the event or the run names no model.
func blockModel(runs []ledger.Run, e ledger.Event) (string, bool) {
	at := parseTime(e.Time).Truncate(time.Second)
	if at.IsZero() {
		return "", false
	}
	var pick ledger.Run
	var pickEnd time.Time
	for _, r := range runs {
		if r.Status != "stopped" || !r.EndedAt.Valid {
			continue
		}
		start := parseTime(r.StartedAt).Truncate(time.Second)
		end := parseTime(r.EndedAt.String).Truncate(time.Second)
		if start.IsZero() || end.IsZero() || at.Before(start) || at.After(end) {
			continue
		}
		if pickEnd.IsZero() || end.Before(pickEnd) || (end.Equal(pickEnd) && r.ID < pick.ID) {
			pick, pickEnd = r, end
		}
	}
	if pickEnd.IsZero() || pick.Model == "" {
		return "", false
	}
	return pick.Model, true
}

// laneOf is the quota lane name of a run of model under harness: the lane
// anjir2 quota prints, else the model's provider part, else the model.
func laneOf(harness, model string) string {
	if lane := quota.MachineLane(quota.Provider(config.Lane{Harness: harness, Model: model})); lane != "" {
		return lane
	}
	if provider, _, ok := strings.Cut(model, "/"); ok {
		return provider
	}
	return model
}
