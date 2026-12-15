package board

import (
	"database/sql"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// The runs and events below are real rows of the ledger at 2026-11-21 22:0xZ
// (tasks T-571 and T-572): runs 1245-1256 and api-block events 6156, 6159,
// 6167, 6170, 6180, 6183. Run 1256 ended done at 22:50:57Z in the ledger; the
// tests hold it running, the state it had at the Main frame's moment.

// mainZone is the zone of the frames' moments, WIB.
var mainZone = time.FixedZone("WIB", 7*3600)

// mainNow is the Main frame's moment: 2026-11-22 05:41 WIB.
var mainNow = time.Date(2026, 11, 22, 5, 41, 0, 0, mainZone)

// solLabel is the text of the sol block line after "api error: "
// (event 6159 and its siblings).
const solLabel = `"The ChatGPT user has reached their Subscription Sharing usage limit. Ask the use"`

// provRun is one ledger run row; ended and reason are empty for a run still
// running or a run the ledger ended without a reason.
func provRun(id int64, task, role, harness, model, status, started, ended, reason string) ledger.Run {
	r := ledger.Run{ID: id, Task: task, Role: role, Harness: harness, Model: model, Status: status, StartedAt: started}
	if ended != "" {
		r.EndedAt = sql.NullString{String: ended, Valid: true}
	}
	if reason != "" {
		r.Reason = sql.NullString{String: reason, Valid: true}
	}
	return r
}

// provEvent is one api-block event row at a whole second.
func provEvent(id int64, task, at, label string) ledger.Event {
	return ledger.Event{ID: id, Task: task, Time: at, Kind: "api-block", Line: "api error: " + label}
}

// mainLedger is the ledger of the Main frame's moment: every run of T-571 and
// T-572, and the api-block events the runs wait on.
func mainLedger() (map[string][]ledger.Run, map[string][]ledger.Event) {
	const (
		blocked1308 = "provider blocked: 1308"
		blockedSol  = "provider blocked: " + solLabel
	)
	runs := map[string][]ledger.Run{
		"T-571": {
			provRun(1245, "T-571", "brief-reviewer", "pi", "zai/glm-5.3", "done", "2026-11-21T22:08:48.070379000Z", "2026-11-21T22:13:05.487434000Z", ""),
			provRun(1247, "T-571", "code-writer", "pi", "kenari/deepseek-v4-1-flash", "done", "2026-11-21T22:13:06.070018000Z", "2026-11-21T22:22:57.004230000Z", ""),
			provRun(1250, "T-571", "code-reviewer", "pi", "zai/glm-5.3", "stopped", "2026-11-21T22:24:54.101184000Z", "2026-11-21T22:25:27.568823000Z", blocked1308),
			provRun(1251, "T-571", "code-reviewer", "pi", "openai/gpt-6.1-sol", "stopped", "2026-11-21T22:25:28.139826000Z", "2026-11-21T22:26:02.945433000Z", blockedSol),
			provRun(1253, "T-571", "code-reviewer", "pi", "kenari/glm-5-3", "stopped", "2026-11-21T22:26:04.029682000Z", "2026-11-21T22:39:00.553478000Z", "cancelled while waiting for the worker report"),
		},
		"T-572": {
			provRun(1246, "T-572", "brief-reviewer", "pi", "zai/glm-5.3", "stopped", "2026-11-21T22:10:22.092665000Z", "2026-11-21T22:17:59.932871000Z", blocked1308),
			provRun(1248, "T-572", "brief-reviewer", "pi", "openai/gpt-6.1-sol", "stopped", "2026-11-21T22:18:00.579303000Z", "2026-11-21T22:18:37.048240000Z", blockedSol),
			provRun(1249, "T-572", "brief-reviewer", "pi", "kenari/glm-5-3", "done", "2026-11-21T22:18:37.433425000Z", "2026-11-21T22:26:03.069125000Z", ""),
			provRun(1252, "T-572", "code-writer", "pi", "kenari/deepseek-v4-1-flash", "done", "2026-11-21T22:26:03.563036000Z", "2026-11-21T22:30:55.807712000Z", ""),
			provRun(1254, "T-572", "code-reviewer", "pi", "zai/glm-5.3", "stopped", "2026-11-21T22:33:05.229401000Z", "2026-11-21T22:33:38.206339000Z", blocked1308),
			provRun(1255, "T-572", "code-reviewer", "pi", "openai/gpt-6.1-sol", "stopped", "2026-11-21T22:33:38.953313000Z", "2026-11-21T22:34:14.687502000Z", blockedSol),
			provRun(1256, "T-572", "code-reviewer", "pi", "kenari/glm-5-3", "running", "2026-11-21T22:34:15.657592000Z", "", ""),
		},
	}
	events := map[string][]ledger.Event{
		"T-571": {
			provEvent(6167, "T-571", "2026-11-21T22:25:27Z", "1308"),
			provEvent(6170, "T-571", "2026-11-21T22:26:02Z", solLabel),
		},
		"T-572": {
			provEvent(6156, "T-572", "2026-11-21T22:17:59Z", "1308"),
			provEvent(6159, "T-572", "2026-11-21T22:18:37Z", solLabel),
			provEvent(6180, "T-572", "2026-11-21T22:33:38Z", "1308"),
			provEvent(6183, "T-572", "2026-11-21T22:34:14Z", solLabel),
		},
	}
	return runs, events
}

// blockAt is the moment of the shared blocked-ledger fixture's block.
var blockAt = time.Date(2026, 11, 21, 22, 20, 5, 0, time.UTC)

// blockedLedger is one model of today, zai/glm-5.3 under the pi harness (the
// machine lane "zai"), whose stopped run hit an api block at blockAt. No run of
// the model ends done, so the block counts until a lane reading retires it.
func blockedLedger() (map[string][]ledger.Run, map[string][]ledger.Event) {
	runs := map[string][]ledger.Run{"T-1": {
		provRun(1, "T-1", "code-writer", "pi", "zai/glm-5.3", "stopped", "2026-11-21T22:20:00Z", "2026-11-21T22:20:30Z", "provider blocked: 1308"),
	}}
	events := map[string][]ledger.Event{"T-1": {provEvent(1, "T-1", "2026-11-21T22:20:05Z", "1308")}}
	return runs, events
}

// blockedWant is the provider the shared blocked ledger gives while its block
// still counts.
func blockedWant() Provider {
	return Provider{
		Model:     "zai/glm-5.3",
		Blocked:   true,
		Since:     blockAt,
		Label:     "1308",
		LastStart: time.Date(2026, 11, 21, 22, 20, 0, 0, time.UTC),
		LastUsed:  time.Date(2026, 11, 21, 22, 20, 30, 0, time.UTC),
	}
}

// clearedWant is blockedWant once its block no longer counts.
func clearedWant() Provider {
	p := blockedWant()
	p.Blocked, p.Since, p.Label = false, time.Time{}, ""
	return p
}

// okRead is one ok quota line of lane, read at.
func okRead(lane string, readAt time.Time) quota.Line {
	return quota.Line{
		Lane: lane, Account: "a", Window: "5h", UsedPct: 10, HasUsedPct: true,
		Source: "api", State: "ok", ReadAt: readAt,
	}
}

// findEvent is the event with the given id, from one task's events.
func findEvent(t *testing.T, events []ledger.Event, id int64) ledger.Event {
	t.Helper()
	for _, e := range events {
		if e.ID == id {
			return e
		}
	}
	t.Fatalf("event %d not staged", id)
	return ledger.Event{}
}

// checkProviders compares the providers of a snapshot with want, field by
// field, so a time compares as a moment and not as a struct.
func checkProviders(t *testing.T, got, want []Provider) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("providers = %+v, want %+v", got, want)
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.Model != w.Model || g.Blocked != w.Blocked || g.Label != w.Label {
			t.Errorf("providers[%d] = {Model %q, Blocked %v, Label %q}, want {%q, %v, %q}",
				i, g.Model, g.Blocked, g.Label, w.Model, w.Blocked, w.Label)
		}
		if !g.Since.Equal(w.Since) {
			t.Errorf("%s: Since = %v, want %v", w.Model, g.Since, w.Since)
		}
		if !g.LastStart.Equal(w.LastStart) {
			t.Errorf("%s: LastStart = %v, want %v", w.Model, g.LastStart, w.LastStart)
		}
		if !g.LastUsed.Equal(w.LastUsed) {
			t.Errorf("%s: LastUsed = %v, want %v", w.Model, g.LastUsed, w.LastUsed)
		}
		if !eq(g.InUse, w.InUse) {
			t.Errorf("%s: InUse = %v, want %v", w.Model, g.InUse, w.InUse)
		}
	}
}

// TestBlockModelOfEvent: an api-block event names the model of the task's
// stopped run that spans it. Two runs can span one event when both cut to the
// second; the one that ends first decides. A run that starts in the event's
// second but is not stopped does not count, and an event no stopped run spans
// names no model.
func TestBlockModelOfEvent(t *testing.T) {
	runs, events := mainLedger()
	tests := []struct {
		name string
		id   int64
		want string
	}{
		// 6180 falls in run 1254 (zai/glm-5.3, ends 22:33:38.206) and in run
		// 1255 (openai/gpt-6.1-sol, starts 22:33:38.953): both cut to the
		// second, so the run that ends first decides.
		{"6180", 6180, "zai/glm-5.3"},
		// 6159 is the sol block, inside run 1248. Run 1249 starts in the same
		// second, ends done and does not count.
		{"6159", 6159, "openai/gpt-6.1-sol"},
		// 6156 is the zai block of run 1246, whose end lands in the event's
		// second only after the cut.
		{"6156", 6156, "zai/glm-5.3"},
	}
	for _, tc := range tests {
		e := findEvent(t, events["T-572"], tc.id)
		if got, ok := blockModel(runs["T-572"], e); !ok || got != tc.want {
			t.Errorf("%s = %q, %v, want %q", tc.name, got, ok, tc.want)
		}
	}
	late := ledger.Event{ID: 9999, Task: "T-572", Time: "2026-11-21T23:00:00Z", Kind: "api-block", Line: "api error: 1308"}
	if got, ok := blockModel(runs["T-572"], late); ok {
		t.Errorf("event after every run = %q, true, want no model", got)
	}
}

// TestProvidersAtTheMainFrame: the real rows of the Main moment give four
// providers by model. kenari/deepseek-v4-1-flash ends ok, kenari/glm-5-3 runs
// T-572, and both zai/glm-5.3 and openai/gpt-6.1-sol stay blocked: no done run
// of sol is newer than its blocks, and zai's newest done run (1245) ended
// before its first block. The tie rule: two blocks of one model in the same
// second name the higher event id in the label, whatever the map order. The
// last case: the newest done run of a model is the one that ended last,
// whatever its id.
func TestProvidersAtTheMainFrame(t *testing.T) {
	runs, events := mainLedger()
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			t.Fatalf("time %q: %v", s, err)
		}
		return v
	}
	want := []Provider{
		{
			Model:     "kenari/deepseek-v4-1-flash",
			LastStart: at("2026-11-21T22:26:03.563036000Z"),
			LastUsed:  at("2026-11-21T22:30:55.807712000Z"),
		},
		{
			Model:     "kenari/glm-5-3",
			InUse:     []string{"T-572"},
			LastStart: at("2026-11-21T22:34:15.657592000Z"),
			LastUsed:  at("2026-11-21T22:39:00.553478000Z"),
		},
		{
			Model:     "openai/gpt-6.1-sol",
			Blocked:   true,
			Since:     at("2026-11-21T22:18:37Z"),
			Label:     solLabel,
			LastStart: at("2026-11-21T22:33:38.953313000Z"),
			LastUsed:  at("2026-11-21T22:34:14.687502000Z"),
		},
		{
			Model:     "zai/glm-5.3",
			Blocked:   true,
			Since:     at("2026-11-21T22:17:59Z"),
			Label:     "1308",
			LastStart: at("2026-11-21T22:33:05.229401000Z"),
			LastUsed:  at("2026-11-21T22:33:38.206339000Z"),
		},
	}
	checkProviders(t, providersOf(runs, events, nil, mainNow), want)

	tieRuns := map[string][]ledger.Run{
		"T-1": {provRun(1, "T-1", "code-writer", "pi", "zai/glm-5.3", "stopped", "2026-11-21T22:20:00Z", "2026-11-21T22:20:30Z", "provider blocked: 1308")},
		"T-2": {provRun(2, "T-2", "code-reviewer", "pi", "zai/glm-5.3", "stopped", "2026-11-21T22:20:01Z", "2026-11-21T22:20:40Z", "provider blocked: 1302")},
	}
	tieEvents := map[string][]ledger.Event{
		"T-1": {provEvent(7001, "T-1", "2026-11-21T22:20:05Z", "1308")},
		"T-2": {provEvent(7002, "T-2", "2026-11-21T22:20:05Z", "1302")},
	}
	for range 10 {
		tie := []Provider{{
			Model:     "zai/glm-5.3",
			Blocked:   true,
			Since:     at("2026-11-21T22:20:05Z"),
			Label:     "1302",
			LastStart: at("2026-11-21T22:20:01Z"),
			LastUsed:  at("2026-11-21T22:20:40Z"),
		}}
		checkProviders(t, providersOf(tieRuns, tieEvents, nil, mainNow), tie)
	}

	// The newest done run is the one that ended last, not the one with the
	// highest id: run 10 (ends 22:10:00Z) ends after run 11 (ends 22:02:00Z),
	// so its end cuts the 22:05:00Z block of the stopped run 12.
	cutRuns := map[string][]ledger.Run{
		"T-1": {provRun(10, "T-1", "code-writer", "pi", "zai/glm-5.3", "done", "2026-11-21T22:00:00Z", "2026-11-21T22:10:00Z", "")},
		"T-2": {provRun(11, "T-2", "code-reviewer", "pi", "zai/glm-5.3", "done", "2026-11-21T22:01:00Z", "2026-11-21T22:02:00Z", "")},
		"T-3": {provRun(12, "T-3", "code-reviewer", "pi", "zai/glm-5.3", "stopped", "2026-11-21T22:04:00Z", "2026-11-21T22:06:00Z", "provider blocked: 1308")},
	}
	cutEvents := map[string][]ledger.Event{
		"T-3": {provEvent(7003, "T-3", "2026-11-21T22:05:00Z", "1308")},
	}
	checkProviders(t, providersOf(cutRuns, cutEvents, nil, mainNow), []Provider{{
		Model:     "zai/glm-5.3",
		LastStart: at("2026-11-21T22:04:00Z"),
		LastUsed:  at("2026-11-21T22:10:00Z"),
	}})
}

// TestProvidersOkAfterADoneRun: a done run of the model after its block clears
// the block.
func TestProvidersOkAfterADoneRun(t *testing.T) {
	runs := map[string][]ledger.Run{"T-1": {
		provRun(1, "T-1", "code-writer", "pi", "zai/glm-5.3", "stopped", "2026-11-21T22:20:00Z", "2026-11-21T22:20:30Z", "provider blocked: 1308"),
		provRun(2, "T-1", "code-writer", "pi", "zai/glm-5.3", "done", "2026-11-21T22:21:00Z", "2026-11-21T22:30:00Z", ""),
	}}
	events := map[string][]ledger.Event{"T-1": {provEvent(1, "T-1", "2026-11-21T22:20:05Z", "1308")}}
	want := []Provider{{
		Model:     "zai/glm-5.3",
		LastStart: time.Date(2026, 11, 21, 22, 21, 0, 0, time.UTC),
		LastUsed:  time.Date(2026, 11, 21, 22, 30, 0, 0, time.UTC),
	}}
	checkProviders(t, providersOf(runs, events, nil, mainNow), want)
}

// TestProvidersRunningRunKeepsTheBlock: a running run after the block does not
// clear it; the model stays blocked and the run's task is in use.
func TestProvidersRunningRunKeepsTheBlock(t *testing.T) {
	runs := map[string][]ledger.Run{"T-1": {
		provRun(1, "T-1", "code-writer", "pi", "zai/glm-5.3", "stopped", "2026-11-21T22:20:00Z", "2026-11-21T22:20:30Z", "provider blocked: 1308"),
		provRun(2, "T-1", "code-reviewer", "pi", "zai/glm-5.3", "running", "2026-11-21T22:21:00Z", "", ""),
	}}
	events := map[string][]ledger.Event{"T-1": {provEvent(1, "T-1", "2026-11-21T22:20:05Z", "1308")}}
	want := []Provider{{
		Model:     "zai/glm-5.3",
		Blocked:   true,
		Since:     time.Date(2026, 11, 21, 22, 20, 5, 0, time.UTC),
		Label:     "1308",
		InUse:     []string{"T-1"},
		LastStart: time.Date(2026, 11, 21, 22, 21, 0, 0, time.UTC),
		LastUsed:  time.Date(2026, 11, 21, 22, 20, 30, 0, time.UTC),
	}}
	checkProviders(t, providersOf(runs, events, nil, mainNow), want)
}

// TestBlockAfterNewestDoneRunStaysWithoutOkReading: a block at or after the end
// of the model's newest done run keeps the provider blocked when the board
// passes no usage line, and when the lane's ok reading is older than the block.
func TestBlockAfterNewestDoneRunStaysWithoutOkReading(t *testing.T) {
	runs, events := blockedLedger()
	checkProviders(t, providersOf(runs, events, nil, mainNow), []Provider{blockedWant()})
	older := []quota.Line{okRead("zai", blockAt.Add(-time.Minute))}
	checkProviders(t, providersOf(runs, events, older, mainNow), []Provider{blockedWant()})
}

// TestOkReadingNewerThanBlockClearsIt: an ok reading of the model's lane that
// is strictly newer than the block retires it; a reading of another lane, or
// one older than the block, does not; a block that sits after the reading still
// counts.
func TestOkReadingNewerThanBlockClearsIt(t *testing.T) {
	runs, events := blockedLedger()
	newer := []quota.Line{okRead("zai", blockAt.Add(time.Minute))}
	checkProviders(t, providersOf(runs, events, newer, mainNow), []Provider{clearedWant()})

	checkProviders(t, providersOf(runs, events, []quota.Line{okRead("claude", blockAt.Add(time.Minute))}, mainNow), []Provider{blockedWant()})
	checkProviders(t, providersOf(runs, events, []quota.Line{okRead("zai", blockAt.Add(-time.Minute))}, mainNow), []Provider{blockedWant()})

	// The 22:20:05 block sits before the reading and no longer counts; the
	// 22:40:05 block sits after it, so the provider stays blocked, Since is that
	// later block and Label is its text.
	laterRuns := map[string][]ledger.Run{"T-1": {
		provRun(1, "T-1", "code-writer", "pi", "zai/glm-5.3", "stopped", "2026-11-21T22:20:00Z", "2026-11-21T22:20:30Z", "provider blocked: 1308"),
		provRun(2, "T-1", "code-writer", "pi", "zai/glm-5.3", "stopped", "2026-11-21T22:40:00Z", "2026-11-21T22:40:30Z", "provider blocked: 1302"),
	}}
	laterEvents := map[string][]ledger.Event{"T-1": {
		provEvent(1, "T-1", "2026-11-21T22:20:05Z", "1308"),
		provEvent(2, "T-1", "2026-11-21T22:40:05Z", "1302"),
	}}
	want := blockedWant()
	want.Since = time.Date(2026, 11, 21, 22, 40, 5, 0, time.UTC)
	want.Label = "1302"
	want.LastStart = time.Date(2026, 11, 21, 22, 40, 0, 0, time.UTC)
	want.LastUsed = time.Date(2026, 11, 21, 22, 40, 30, 0, time.UTC)
	checkProviders(t, providersOf(laterRuns, laterEvents, newer, mainNow), []Provider{want})
}

// TestFailedReadingNewerThanBlockKeepsIt: a failed reading of the lane, however
// new, keeps the block; so does a line that is not ok and an ok line with no
// ReadAt.
func TestFailedReadingNewerThanBlockKeepsIt(t *testing.T) {
	runs, events := blockedLedger()
	failed := quota.FailedLine("zai", "a", "http 402")
	failed.ReadAt = blockAt.Add(time.Minute)
	checkProviders(t, providersOf(runs, events, []quota.Line{failed}, mainNow), []Provider{blockedWant()})

	// FailedLine itself carries no ReadAt, so it is never newer than a block.
	checkProviders(t, providersOf(runs, events, []quota.Line{quota.FailedLine("zai", "a", "http 402")}, mainNow), []Provider{blockedWant()})

	stale := okRead("zai", blockAt.Add(time.Minute))
	stale.State = "stale"
	checkProviders(t, providersOf(runs, events, []quota.Line{stale}, mainNow), []Provider{blockedWant()})

	timeless := okRead("zai", time.Time{})
	checkProviders(t, providersOf(runs, events, []quota.Line{timeless}, mainNow), []Provider{blockedWant()})
}

// TestFallbackLaneOkReadingDoesNotClear: pi with the model claude/foo maps to
// no machine lane, so laneOf falls back to the provider part "claude". A
// healthy real-Claude ok reading carries that name and must not retire the
// block: the block fields prove the recovery never ran.
func TestFallbackLaneOkReadingDoesNotClear(t *testing.T) {
	runs := map[string][]ledger.Run{"T-1": {
		provRun(1, "T-1", "code-writer", "pi", "claude/foo", "stopped", "2026-11-21T22:20:00Z", "2026-11-21T22:20:30Z", "provider blocked: 1308"),
	}}
	events := map[string][]ledger.Event{"T-1": {provEvent(1, "T-1", "2026-11-21T22:20:05Z", "1308")}}
	want := blockedWant()
	want.Model = "claude/foo"
	got := providersOf(runs, events, []quota.Line{okRead("claude", blockAt.Add(time.Minute))}, mainNow)
	if len(got) != 1 || got[0].Lane != "claude" {
		t.Fatalf("providers = %+v, want one with lane %q", got, "claude")
	}
	checkProviders(t, got, []Provider{want})
}

// TestProviderLaneTieBreaksByRunID: two runs of one unprefixed model that start
// in the same instant name the lane of the run with the lower id, whatever the
// map order. Model gpt-x is lane "openai" under codex and "claude" under
// claude, so the lower id (the codex run) names "openai" either way.
func TestProviderLaneTieBreaksByRunID(t *testing.T) {
	const start, end = "2026-11-21T22:20:00Z", "2026-11-21T22:30:00Z"
	codex := provRun(1, "T-1", "code-writer", "codex", "gpt-x", "done", start, end, "")
	claude := provRun(2, "T-2", "code-writer", "claude", "gpt-x", "done", start, end, "")
	orders := []map[string][]ledger.Run{
		{"T-1": {codex}, "T-2": {claude}},
		{"T-2": {claude}, "T-1": {codex}},
	}
	for i, runs := range orders {
		got := providersOf(runs, nil, nil, mainNow)
		if len(got) != 1 || got[0].Lane != "openai" {
			t.Errorf("map order %d: providers = %+v, want one with lane %q", i, got, "openai")
		}
	}
}

// TestProvidersTodayOnly: a model whose runs all started before local midnight
// has no row, one whose run from before midnight still runs has one.
func TestProvidersTodayOnly(t *testing.T) {
	runs := map[string][]ledger.Run{
		// 22:00 and 23:00 WIB on the 21st, before local midnight of mainNow.
		"T-1": {provRun(1, "T-1", "code-writer", "pi", "old/model", "done", "2026-11-21T15:00:00Z", "2026-11-21T16:00:00Z", "")},
		"T-2": {provRun(2, "T-2", "code-reviewer", "pi", "still/running", "running", "2026-11-21T16:30:00Z", "", "")},
	}
	want := []Provider{{
		Model:     "still/running",
		InUse:     []string{"T-2"},
		LastStart: time.Date(2026, 11, 21, 16, 30, 0, 0, time.UTC),
	}}
	checkProviders(t, providersOf(runs, nil, nil, mainNow), want)
}

// TestBuildCarriesProviders: Build sets the providers, and a board without a
// run has none.
func TestBuildCarriesProviders(t *testing.T) {
	started := time.Now().Add(-time.Minute).UTC()
	runs := map[string][]ledger.Run{"T-1": {
		provRun(1, "T-1", "code-writer", "pi", "kenari/glm-5-3", "running", started.Format(time.RFC3339Nano), "", ""),
	}}
	s := Build("/r", []ledger.Task{task("T-1", "working", "")}, runs, nil)
	checkProviders(t, s.Providers, []Provider{{
		Model:     "kenari/glm-5-3",
		InUse:     []string{"T-1"},
		LastStart: started,
	}})
	if got := Build("/r", nil, nil, nil); len(got.Providers) != 0 {
		t.Errorf("Build without runs: Providers = %+v, want none", got.Providers)
	}
	real, events := mainLedger()
	tasks := []ledger.Task{task("T-571", "working", ""), task("T-572", "working", "")}
	if got := buildWith("/r", tasks, real, events, nil, Options{Now: mainNow}); len(got.Providers) != 4 {
		t.Errorf("buildWith at the Main moment: %d providers, want 4", len(got.Providers))
	}
}

// checkCaps compares each provider's cap with want, by model.
func checkCaps(t *testing.T, got []Provider, want map[string]int) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("providers = %+v, want %d of them", got, len(want))
	}
	for _, p := range got {
		wantCap, ok := want[p.Model]
		if !ok {
			t.Errorf("provider %s: not in want", p.Model)
			continue
		}
		if p.Cap != wantCap {
			t.Errorf("%s: Cap = %d, want %d", p.Model, p.Cap, wantCap)
		}
	}
}

// TestProviderCapFromOptions: Options.Models sets each provider's cap from its
// [models] table, on the LoadWith path and the Build path alike. A model with
// no table, or a table without max_changed_lines, has no cap.
func TestProviderCapFromOptions(t *testing.T) {
	runs, events := mainLedger()
	models := map[string]config.ModelOverride{
		"zai/glm-5.3":        {MaxChangedLines: 600},
		"kenari/glm-5-3":     {MaxChangedLines: 600},
		"openai/gpt-6.1-sol": {NotDuring: []string{"Mon-Fri 13:00-17:00 +07:00"}},
	}
	capped := map[string]int{
		"kenari/deepseek-v4-1-flash": 0,
		"kenari/glm-5-3":             600,
		"openai/gpt-6.1-sol":         0,
		"zai/glm-5.3":                600,
	}
	checkCaps(t, buildWith("/r", nil, runs, events, nil, Options{Now: mainNow, Models: models}).Providers, capped)

	uncapped := map[string]int{
		"kenari/deepseek-v4-1-flash": 0,
		"kenari/glm-5-3":             0,
		"openai/gpt-6.1-sol":         0,
		"zai/glm-5.3":                0,
	}
	checkCaps(t, buildWith("/r", nil, runs, events, nil, Options{Now: mainNow}).Providers, uncapped)

	// Build takes no options, so its providers carry no cap even when the
	// project sets one.
	now := time.Now().UTC().Format(time.RFC3339Nano)
	today := map[string][]ledger.Run{"T-1": {
		provRun(1, "T-1", "code-writer", "pi", "zai/glm-5.3", "running", now, "", ""),
	}}
	s := Build("/r", []ledger.Task{task("T-1", "working", "")}, today, nil)
	checkCaps(t, s.Providers, map[string]int{"zai/glm-5.3": 0})
}

// checkOffHours compares the off-hours rows with want, model by model and
// window by window.
func checkOffHours(t *testing.T, got, want []OffHours) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("off hours = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].Model != want[i].Model || !eq(got[i].Windows, want[i].Windows) {
			t.Errorf("off hours[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// TestOffHoursFromOptions: Snapshot.OffHours carries one row per [models] table
// with a not_during, sorted by model, with the windows as written, whether or
// not the model ran today. A table without not_during gives no row, and nil
// Models gives none.
func TestOffHoursFromOptions(t *testing.T) {
	const zaiWindow = "Mon-Fri 13:00-17:00 +07:00"
	models := map[string]config.ModelOverride{
		"zai/glm-5.3":       {MaxChangedLines: 600, NotDuring: []string{zaiWindow}},
		"zai/glm-5.3-flash": {NotDuring: []string{zaiWindow}},
		"kenari/glm-5-3":    {MaxChangedLines: 600},
		"a/b":               {NotDuring: []string{"Sat 00:00-23:59 +00:00", "Sun 00:00-23:59 +00:00"}},
	}
	want := []OffHours{
		{Model: "a/b", Windows: []string{"Sat 00:00-23:59 +00:00", "Sun 00:00-23:59 +00:00"}},
		{Model: "zai/glm-5.3", Windows: []string{zaiWindow}},
		{Model: "zai/glm-5.3-flash", Windows: []string{zaiWindow}},
	}
	runs, events := mainLedger()
	checkOffHours(t, buildWith("/r", nil, runs, events, nil, Options{Now: mainNow, Models: models}).OffHours, want)
	// No run used these models: the windows are still carried.
	checkOffHours(t, buildWith("/r", nil, nil, nil, nil, Options{Now: mainNow, Models: models}).OffHours, want)
	checkOffHours(t, buildWith("/r", nil, runs, events, nil, Options{Now: mainNow}).OffHours, nil)

	// A board with no ledger returns before buildWith, so it has no rows and no
	// error.
	s, err := LoadWith(t.TempDir(), Options{Models: map[string]config.ModelOverride{
		"zai/glm-5.3": {MaxChangedLines: 600, NotDuring: []string{zaiWindow}},
	}})
	if err != nil {
		t.Fatalf("LoadWith: %v", err)
	}
	if s.OffHours != nil {
		t.Errorf("LoadWith without a ledger: off hours = %+v, want nil", s.OffHours)
	}
}
