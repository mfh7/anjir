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
	// prints ("claude", "openai", "kenari", "zai"); the model's provider part,
	// or the model itself, when the run maps to no lane.
	Lane string
	// Cap is max_changed_lines of the model's [models] table; 0 means no cap,
	// either no table at all or a table without the key.
	Cap int
	// NoTable is true when the model names a provider and the settings of the
	// usage read have no quota reader for it; a model with no "/" is never
	// marked.
	NoTable bool
	// Blocked is true while a block of the model is at or after the end of the
	// model's newest done run (or while it has a block and no done run). A block
	// also stops counting once a stored quota reading of the model's machine
	// lane that is newer than the block is ok; a fallback lane name never
	// retires a block.
	Blocked bool
	// Since is the time of the first block that still counts, after the
	// done-run rule and the ok-reading recovery; zero when the model is not
	// blocked.
	Since time.Time
	// Label is the text of the newest block that still counts, without
	// apiErrorPrefix; empty when the model is not blocked.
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

// usedModels is the set of models that a run of today or a running run uses,
// from the runs of every task: a model the board has a provider for.
func usedModels(runs map[string][]ledger.Run, now time.Time) map[string]bool {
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
	return used
}

// hasUsedModels reports whether the board has a provider, so the usage read is
// worth its seconds: a run of today or a running run names a model.
func hasUsedModels(runs map[string][]ledger.Run, now time.Time) bool {
	return len(usedModels(runs, now)) > 0
}

// providersOf derives one Provider per model that a run started today or a
// running run uses, sorted by model. usage holds the quota lines the board
// already read for the providers box: an ok reading of a model's machine lane
// that is newer than a block retires that block. It is pure: the board reads
// no config and no clock here.
func providersOf(runs map[string][]ledger.Run, events map[string][]ledger.Event, usage []quota.Line, now time.Time) []Provider {
	used := usedModels(runs, now)
	if len(used) == 0 {
		return nil
	}
	blocks := blocksByModel(runs, events)
	out := make([]Provider, 0, len(used))
	for model := range used {
		out = append(out, providerOf(model, runs, blocks[model], usage))
	}
	slices.SortFunc(out, func(a, b Provider) int { return cmp.Compare(a.Model, b.Model) })
	return out
}

// providerOf is the state of one model, from the runs of every task, the
// model's blocks and the quota lines of the board.
func providerOf(model string, runs map[string][]ledger.Run, blocks []block, usage []quota.Line) Provider {
	p := Provider{Model: model}
	var newestDoneID int64
	var newestDoneEnd time.Time
	// laneID is the id of the run that named the lane, so two runs that start
	// in the same instant name it by the lower id whatever the map order; lane
	// is that run's machine lane, "" when it maps to none.
	var laneID int64
	var lane string
	for _, taskRuns := range runs {
		for _, r := range taskRuns {
			if r.Model != model {
				continue
			}
			if start := parseTime(r.StartedAt); p.Lane == "" || start.After(p.LastStart) || (start.Equal(p.LastStart) && r.ID < laneID) {
				p.LastStart = start
				p.Lane = laneOf(r.Harness, model)
				laneID = r.ID
				lane = machineLane(r.Harness, model)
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

	// recovered is the newest ok reading of the lane when the lane-selecting
	// run mapped to a machine lane, zero otherwise: a block before it stops
	// counting. A fallback lane name can equal a machine lane's name, so the
	// eligibility comes from the run's own mapping, never from the name.
	var recovered time.Time
	if lane != "" {
		recovered = newestOkRead(p.Lane, usage)
	}
	counted := make([]block, 0, len(blocks))
	for _, b := range blocks {
		if (newestDoneID == 0 || !b.at.Before(newestDoneEnd)) && !recovered.After(b.at) {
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

// markNoTable sets NoTable on every provider whose model names a provider the
// settings have no reader for. A model with no "/" names no provider and is
// never marked.
func markNoTable(providers []Provider, s quota.Settings) {
	for i := range providers {
		provider := quota.Provider(config.Lane{Model: providers[i].Model})
		if provider != "" && !s.HasReader(provider) {
			providers[i].NoTable = true
		}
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

// newestOkRead is the newest ReadAt of an ok line of lane, zero when the lane
// has none. A line that is not ok never counts, whatever its time, and a line
// with no ReadAt is never newer than a block.
func newestOkRead(lane string, usage []quota.Line) time.Time {
	var newest time.Time
	for _, l := range usage {
		if l.Lane != lane || l.State != "ok" || l.ReadAt.IsZero() {
			continue
		}
		if l.ReadAt.After(newest) {
			newest = l.ReadAt
		}
	}
	return newest
}

// machineLane is the quota lane anjir2 quota prints for a run of model under
// harness, "" when the run maps to none.
func machineLane(harness, model string) string {
	return quota.MachineLane(quota.Provider(config.Lane{Harness: harness, Model: model}))
}

// laneOf is the quota lane name of a run of model under harness: the lane
// anjir2 quota prints, else the model's provider part, else the model.
func laneOf(harness, model string) string {
	if lane := machineLane(harness, model); lane != "" {
		return lane
	}
	if provider, _, ok := strings.Cut(model, "/"); ok {
		return provider
	}
	return model
}
