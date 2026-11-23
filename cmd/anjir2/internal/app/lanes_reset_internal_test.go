package app

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// wib is the zone the reset times below are written in, so the stored UTC form
// shows the conversion. wibAt is a wall-clock time in it.
var wib = time.FixedZone("WIB", 7*3600)

func wibAt(year int, month time.Month, day, hour, minute int) time.Time {
	return time.Date(year, month, day, hour, minute, 0, 0, wib)
}

// resetTable is a quotaTable that also reports a reset time for the lanes named
// in resets, so a read can carry one the way a checked quota command does.
type resetTable struct {
	*quotaTable
	resets map[string]time.Time
}

func newResetTable(percent map[string]int, fails map[string]error, resets map[string]time.Time) *resetTable {
	return &resetTable{quotaTable: newQuotaTable(percent, fails), resets: resets}
}

func (q *resetTable) Read(ctx context.Context, lane config.Lane) (quota.Reading, bool, error) {
	reading, checked, err := q.quotaTable.Read(ctx, lane)
	if !checked || err != nil {
		return reading, checked, err
	}
	if reset, ok := q.resets[lane.Harness+"/"+lane.Model]; ok {
		reading.Reset, reading.HasReset = reset, true
	}
	return reading, checked, nil
}

// mustSetting reads one ledger setting, failing the test on an error.
func mustSetting(t *testing.T, l *ledger.Ledger, key string) (string, bool) {
	t.Helper()
	value, ok, err := l.Setting(key)
	if err != nil {
		t.Fatalf("Setting %q: %v", key, err)
	}
	return value, ok
}

// TestQuotaResetKey: the key is "quota.reset." plus the lane form a skip or a
// warning prints: the model keeps its slashes, and a lane with no model takes
// the harness alone.
func TestQuotaResetKey(t *testing.T) {
	cases := []struct {
		lane config.Lane
		want string
	}{
		{config.Lane{Harness: "claude", Model: "opus", Effort: "high"}, "quota.reset.claude/opus"},
		{config.Lane{Harness: "pi", Model: "kenari/deepseek-v4-1-flash"}, "quota.reset.pi/kenari/deepseek-v4-1-flash"},
		{config.Lane{Harness: "codex"}, "quota.reset.codex"},
	}
	for _, c := range cases {
		if got := quotaResetKey(c.lane); got != c.want {
			t.Errorf("quotaResetKey(%+v) = %q, want %q", c.lane, got, c.want)
		}
	}
}

// TestResetRecorderStoresReset: a checked read with a reset time stores that
// time as RFC3339 UTC and comes back as it came, a newer read overwrites it, a
// read with no reset time leaves it, and a read with no reset time, a failed
// read and an unchecked lane store nothing.
func TestResetRecorderStoresReset(t *testing.T) {
	e := newSpecResolveEnv(t)
	q := newResetTable(map[string]int{"claude/m1": 0, "pi/m2": 40}, map[string]error{"codex/m3": errors.New("boom")}, map[string]time.Time{"claude/m1": wibAt(2026, time.November, 25, 10, 33)})
	r := resetRecorder{r: q, l: e.l}
	lane := func(harness, model string) config.Lane {
		return config.Lane{Harness: harness, Model: model}
	}

	reading, checked, err := r.Read(context.Background(), lane("claude", "m1"))
	if err != nil || !checked {
		t.Fatalf("read = checked %v, err %v; want a checked read with no error", checked, err)
	}
	if !reading.HasReset || reading.Percent != 0 || !reading.Reset.Equal(wibAt(2026, time.November, 25, 10, 33)) {
		t.Fatalf("reading = %+v; want 0 percent with the reset the fake reported", reading)
	}
	if got, ok := mustSetting(t, e.l, "quota.reset.claude/m1"); !ok || got != "2026-11-25T03:33:00Z" {
		t.Fatalf("quota.reset.claude/m1 = %q, %v; want 2026-11-25T03:33:00Z", got, ok)
	}

	// A newer answer of the provider replaces the older one.
	q.resets["claude/m1"] = time.Date(2026, time.November, 24, 8, 0, 0, 0, time.UTC)
	if _, _, err := r.Read(context.Background(), lane("claude", "m1")); err != nil {
		t.Fatalf("second read: %v", err)
	}
	if got, _ := mustSetting(t, e.l, "quota.reset.claude/m1"); got != "2026-11-24T08:00:00Z" {
		t.Fatalf("quota.reset.claude/m1 = %q; want the second read's 2026-11-24T08:00:00Z", got)
	}

	// A read that says nothing about the reset leaves the stored time.
	delete(q.resets, "claude/m1")
	if _, _, err := r.Read(context.Background(), lane("claude", "m1")); err != nil {
		t.Fatalf("third read: %v", err)
	}
	if got, _ := mustSetting(t, e.l, "quota.reset.claude/m1"); got != "2026-11-24T08:00:00Z" {
		t.Fatalf("quota.reset.claude/m1 = %q; want the older read's 2026-11-24T08:00:00Z", got)
	}

	// No reset time, a failed read and an unchecked lane store nothing.
	for _, l := range []config.Lane{lane("pi", "m2"), lane("omp", "m4")} {
		r.Read(context.Background(), l)
	}
	if _, _, err := r.Read(context.Background(), lane("codex", "m3")); err == nil {
		t.Fatal("the failed read came back without an error")
	}
	for _, l := range []config.Lane{lane("pi", "m2"), lane("codex", "m3"), lane("omp", "m4")} {
		if got, ok := mustSetting(t, e.l, quotaResetKey(l)); ok {
			t.Fatalf("%s = %q, want no setting", quotaResetKey(l), got)
		}
	}
}

// TestLaunchReaderNoLedger: no ledger, and no reader at all, keep the reader a
// lane read goes through as it was; a ledger wraps it in the reset recorder.
func TestLaunchReaderNoLedger(t *testing.T) {
	e := newSpecResolveEnv(t)
	q := newQuotaTable(map[string]int{"claude/m1": 50}, nil)
	e.a = New(Opts{Quota: q})
	p := config.Project{}

	got, ok := e.a.launchReader(nil, p, "").(*quotaTable)
	if !ok || got != q {
		t.Fatalf("launchReader with no ledger = %T, want the fake reader itself", e.a.launchReader(nil, p, ""))
	}
	if _, ok := e.a.launchReader(e.l, p, "").(resetRecorder); !ok {
		t.Fatalf("launchReader with a ledger = %T, want the reset recorder", e.a.launchReader(e.l, p, ""))
	}
	if got := New(Opts{}).launchReader(e.l, p, ""); got != nil {
		t.Fatalf("launchReader with no reader = %T, want nil", got)
	}
}

// TestResolveRequestStoresResets: the writer's fallback read and the roster
// lane it falls back to both store their reset time in the run's ledger, and a
// lane whose read carries none stores nothing.
func TestResolveRequestStoresResets(t *testing.T) {
	e := newSpecResolveEnv(t)
	e.req.Tier = flow.TierReviewed
	e.req.Harness, e.req.Model = "claude", "m1"
	e.p.Roster = []config.Lane{{Harness: "pi", Model: "kenari/deepseek-v4-1-flash", Effort: "high"}}
	q := newResetTable(
		map[string]int{"claude/m1": 0, "pi/kenari/deepseek-v4-1-flash": 80, "codex/rev": 90},
		nil,
		map[string]time.Time{
			"claude/m1":                     wibAt(2026, time.November, 25, 10, 33),
			"pi/kenari/deepseek-v4-1-flash": time.Date(2026, time.November, 23, 18, 0, 5, 0, time.UTC),
		},
	)
	e.a = New(Opts{Stderr: io.Discard, Quota: q})
	req, err := e.resolve(t)
	if err != nil {
		t.Fatalf("resolveRequest: %v", err)
	}
	if req.Harness != "pi" || req.Model != "kenari/deepseek-v4-1-flash" {
		t.Fatalf("writer lane = %s/%s, want the fallback pi/kenari/deepseek-v4-1-flash", req.Harness, req.Model)
	}
	for key, want := range map[string]string{
		"quota.reset.claude/m1":                     "2026-11-25T03:33:00Z",
		"quota.reset.pi/kenari/deepseek-v4-1-flash": "2026-11-23T18:00:05Z",
	} {
		if got, ok := mustSetting(t, e.l, key); !ok || got != want {
			t.Errorf("%s = %q, %v; want %q", key, got, ok, want)
		}
	}
	if got, ok := mustSetting(t, e.l, "quota.reset.codex/rev"); ok {
		t.Errorf("quota.reset.codex/rev = %q, want no setting for a read with no reset time", got)
	}
}

// TestGivenLaneUnderStoresReset: the reset time of a lane that ends up asking
// the user is stored all the same, because the store happens at the read.
func TestGivenLaneUnderStoresReset(t *testing.T) {
	e := newSpecResolveEnv(t)
	q := newResetTable(map[string]int{"claude/m1": 5}, nil, map[string]time.Time{"claude/m1": wibAt(2026, time.November, 25, 10, 33)})
	e.a = New(Opts{Stderr: io.Discard, Quota: q})

	_, _, err := e.a.givenLane(context.Background(), e.l, e.p, flow.Lane{Harness: "claude", Model: "m1"}, nil, "")
	var under *quota.UnderError
	if !errors.As(err, &under) {
		t.Fatalf("givenLane under the ask line = %v, want an UnderError", err)
	}
	if got, ok := mustSetting(t, e.l, "quota.reset.claude/m1"); !ok || got != "2026-11-25T03:33:00Z" {
		t.Fatalf("quota.reset.claude/m1 = %q, %v; want 2026-11-25T03:33:00Z", got, ok)
	}
}
