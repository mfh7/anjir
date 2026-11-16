package seat

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

// Literal session lines. apiErrUsage is a usage-limit record (label
// usage_limit_reached, id u-usage); apiErr503 a plain 503 record (label 503, id
// u-503); apiOK a normal assistant record that ends an error.
const (
	apiErrUsage = `{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":429,"apiError":"usage_limit_reached","error":"rate_limit","timestamp":"2026-11-13T05:20:00.000Z","uuid":"u-usage","message":{"content":[{"type":"text","text":"You've hit your session limit"}]}}`
	apiErr503   = `{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":503,"timestamp":"2026-11-13T05:22:00.000Z","uuid":"u-503","message":{"content":[{"type":"text","text":"API Error: 503"}]}}`
	apiOK       = `{"type":"assistant","uuid":"u-ok","message":{"content":[{"type":"text","text":"fine"}]}}`
)

// apiFixture is a seat observer over fake panes, a fake ledger, a fake notify
// runner and a temp Claude home. The manager runs session sess-manager in pane
// p-manager and the architect sess-architect in p-architect, both idle. The
// clock moves 30 seconds per tick.
type apiFixture struct {
	t        *testing.T
	home     string
	cwd      string
	panes    *fakeSeatPanes
	settings *fakeSeatSettings
	rows     *fakeJobRows
	run      *fakeNotify
	obs      *Seats
	now      time.Time
	warnings []string

	jobPanes   *fakeJobPanes
	queuePanes *fakeQueuePanes
}

func newAPIFixture(t *testing.T, notifyCmd string) *apiFixture {
	t.Helper()
	// No code here runs a command or reads the real Claude folders; the variables
	// are pointed at temp folders anyway, as every test in this repository does.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	f := &apiFixture{
		t:    t,
		home: t.TempDir(),
		cwd:  t.TempDir(),
		panes: &fakeSeatPanes{
			sessions: map[string]herdr.PaneSession{},
			errs:     map[string]error{},
		},
		settings: &fakeSeatSettings{values: map[string]string{
			"manager.pane":   "p-manager",
			"architect.pane": "p-architect",
		}},
		rows: &fakeJobRows{},
		run:  &fakeNotify{},
		now:  time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC),
	}
	f.obs = New(Config{
		Panes:      f.panes,
		Settings:   f.settings,
		ClaudeHome: f.home,
		Seats:      DefaultSeats("manager", "manager.pane", "architect", "architect.pane"),
		Rows:       f.rows,
	})
	if notifyCmd != "" {
		f.obs.WithNotify(notifyCmd, f.run.run)
	}
	f.session("p-manager", "sess-manager", "idle")
	f.session("p-architect", "sess-architect", "idle")
	// Every way the observer can type into a pane is a fake: the job sender
	// (prompt and notice) and the queue sender (delivery).
	f.jobPanes = &fakeJobPanes{}
	f.queuePanes = &fakeQueuePanes{}
	f.obs.jobPanes = f.jobPanes
	f.obs.queuePanes = f.queuePanes
	return f
}

// session makes pane run claude in session id, in the fixture's project folder,
// with the given herdr status.
func (f *apiFixture) session(pane, id, status string) {
	f.panes.sessions[pane] = herdr.PaneSession{Exists: true, Agent: "claude", SessionID: id, Cwd: f.cwd, Status: status}
}

// write sets the transcript of session id to the given lines.
func (f *apiFixture) write(id string, lines ...string) {
	f.t.Helper()
	path, err := ctxmeter.TranscriptPath(f.home, f.cwd, id)
	if err != nil {
		f.t.Fatalf("TranscriptPath: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		f.t.Fatalf("write transcript: %v", err)
	}
}

// tick runs one ObserveAPIErrors step and returns the warnings it added.
func (f *apiFixture) tick() []string {
	f.t.Helper()
	f.now = f.now.Add(30 * time.Second)
	before := len(f.warnings)
	f.obs.ObserveAPIErrors(context.Background(), f.now, &f.warnings)
	return f.warnings[before:]
}

// events returns the text of each watchdog row written, in order.
func (f *apiFixture) events() []string {
	var out []string
	for _, r := range f.rows.rows {
		if strings.HasPrefix(r.pane, "|watchdog") {
			out = append(out, r.text)
		}
	}
	return out
}

// label is the ledger setting of a seat's API error label.
func (f *apiFixture) label(seat string) string {
	return f.settings.values["seat."+seat+".api-error"]
}

func TestAPIErrorEpisodeStartSetsLabelAndOneEvent(t *testing.T) {
	f := newAPIFixture(t, "")
	f.write("sess-manager", apiOK, apiErrUsage)
	if w := f.tick(); len(w) != 0 {
		t.Fatalf("warnings = %v", w)
	}
	if got := f.label("manager"); got != "usage_limit_reached" {
		t.Fatalf("manager label = %q", got)
	}
	if got := f.events(); len(got) != 1 || got[0] != "seat api error: manager usage_limit_reached" {
		t.Fatalf("events = %q", got)
	}
	if _, ok := f.settings.values["seat.architect.api-error"]; ok {
		t.Fatal("architect label set without an architect error")
	}
}

func TestAPIErrorEpisodeEventWrittenOnceAcrossTicks(t *testing.T) {
	f := newAPIFixture(t, "")
	f.write("sess-manager", apiErrUsage)
	for range 5 {
		f.tick()
	}
	if got := f.events(); len(got) != 1 {
		t.Fatalf("events after 5 ticks of one episode = %q, want 1", got)
	}
	if n := len(f.settings.writes); n != 1 {
		t.Fatalf("setting writes = %v, want one", f.settings.writes)
	}
}

// TestAPIErrorEpisodeLifecycleIsTwoEvents covers the whole episode: start, a
// recovery and the next tick. It proves the count of events per episode: one at
// the start and one at the end.
func TestAPIErrorEpisodeLifecycleIsTwoEvents(t *testing.T) {
	f := newAPIFixture(t, "")
	f.write("sess-manager", apiErrUsage)
	f.tick()
	f.tick()
	f.write("sess-manager", apiErrUsage, apiOK)
	f.tick()
	f.tick()
	want := []string{"seat api error: manager usage_limit_reached", "seat api error cleared: manager"}
	if got := f.events(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("events = %q, want %q", got, want)
	}
	if got := f.label("manager"); got != "" {
		t.Fatalf("label after the episode = %q, want empty", got)
	}
}

func TestAPIErrorEpisodeEndsWhenAgentWorksAgain(t *testing.T) {
	f := newAPIFixture(t, "")
	f.write("sess-manager", apiErrUsage)
	f.tick()
	f.session("p-manager", "sess-manager", "working")
	f.tick()
	if got := f.label("manager"); got != "" {
		t.Fatalf("label while working = %q, want empty", got)
	}
	if got := f.events(); len(got) != 2 || got[1] != "seat api error cleared: manager" {
		t.Fatalf("events = %q", got)
	}
}

func TestAPIErrorOnlyWaitingPaneCountsAsEpisode(t *testing.T) {
	f := newAPIFixture(t, "")
	f.write("sess-manager", apiErrUsage)
	for _, status := range []string{"working", "blocked", "unknown", ""} {
		f.session("p-manager", "sess-manager", status)
		f.tick()
		if got := f.label("manager"); got != "" {
			t.Fatalf("status %q: label = %q, want none", status, got)
		}
	}
	f.session("p-manager", "sess-manager", "done")
	f.tick()
	if got := f.label("manager"); got != "usage_limit_reached" {
		t.Fatalf("status done: label = %q", got)
	}
}

// TestAPIErrorReplacedRecordEndsThenStartsEpisode: a second error record ends the
// first episode (its setting cleared, one cleared event) and starts a new one.
func TestAPIErrorReplacedRecordEndsThenStartsEpisode(t *testing.T) {
	f := newAPIFixture(t, "")
	f.write("sess-manager", apiErrUsage)
	f.tick()
	f.write("sess-manager", apiErrUsage, apiErr503)
	f.tick()
	want := "seat api error: manager usage_limit_reached|seat api error cleared: manager|seat api error: manager 503"
	if got := strings.Join(f.events(), "|"); got != want {
		t.Fatalf("events = %q, want %q", got, want)
	}
	if got := f.label("manager"); got != "503" {
		t.Fatalf("label = %q, want 503", got)
	}
}

func TestAPIErrorNoClaudeRunningIsNotRead(t *testing.T) {
	f := newAPIFixture(t, "")
	f.write("sess-manager", apiErrUsage)
	// The pane runs pi, not claude: its transcript must not be read.
	f.panes.sessions["p-manager"] = herdr.PaneSession{Exists: true, Agent: "pi", SessionID: "sess-manager", Cwd: f.cwd, Status: "idle"}
	f.tick()
	if got := f.label("manager"); got != "" || len(f.rows.rows) != 0 {
		t.Fatalf("pi pane: label %q, rows %v; want nothing", got, f.rows.rows)
	}
	// A pane that does not exist, and a claude pane without a session id.
	f.panes.sessions["p-manager"] = herdr.PaneSession{Exists: false, Agent: "claude", SessionID: "sess-manager", Cwd: f.cwd, Status: "idle"}
	f.tick()
	f.panes.sessions["p-manager"] = herdr.PaneSession{Exists: true, Agent: "claude", Cwd: f.cwd, Status: "idle"}
	f.tick()
	if got := f.label("manager"); got != "" || len(f.rows.rows) != 0 {
		t.Fatalf("absent pane or no session id: label %q, rows %v; want nothing", got, f.rows.rows)
	}
}

func TestAPIErrorNoTranscriptIsNoError(t *testing.T) {
	f := newAPIFixture(t, "")
	f.session("p-manager", "sess-new", "idle")
	if w := f.tick(); len(w) != 0 {
		t.Fatalf("warnings = %v, want none", w)
	}
	if got := f.label("manager"); got != "" || len(f.rows.rows) != 0 {
		t.Fatalf("label %q, rows %v; want nothing", got, f.rows.rows)
	}
}

func TestAPIErrorNoPaneSettingIsNoError(t *testing.T) {
	f := newAPIFixture(t, "")
	f.write("sess-manager", apiErrUsage)
	delete(f.settings.values, "manager.pane")
	f.tick()
	if got := f.label("manager"); got != "" || len(f.rows.rows) != 0 {
		t.Fatalf("no pane setting: label %q, rows %v; want nothing", got, f.rows.rows)
	}
}

// TestAPIErrorPaneReadErrorKeepsEpisode: a failed pane read is one warning and
// keeps the open episode; the episode ends only on a successful read.
func TestAPIErrorPaneReadErrorKeepsEpisode(t *testing.T) {
	f := newAPIFixture(t, "")
	f.write("sess-manager", apiErrUsage)
	f.tick()
	f.panes.errs["p-manager"] = errors.New("herdr down")
	for range 3 {
		f.tick()
	}
	if got := f.label("manager"); got != "usage_limit_reached" {
		t.Fatalf("label after a read error = %q, want kept", got)
	}
	if got := f.warnings; len(got) != 1 || !strings.Contains(got[0], "herdr down") {
		t.Fatalf("warnings = %v, want one herdr warning", got)
	}
	delete(f.panes.errs, "p-manager")
	f.tick()
	if got := f.events(); len(got) != 1 {
		t.Fatalf("events = %q: the kept episode must not write again", got)
	}
}

// TestAPIErrorTranscriptReadErrorKeepsEpisode: a transcript that cannot be read
// is one warning and keeps the open episode.
func TestAPIErrorTranscriptReadErrorKeepsEpisode(t *testing.T) {
	f := newAPIFixture(t, "")
	f.write("sess-manager", apiErrUsage)
	f.tick()
	path, err := ctxmeter.TranscriptPath(f.home, f.cwd, "sess-manager")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		f.tick()
	}
	if got := f.label("manager"); got != "usage_limit_reached" {
		t.Fatalf("label after a transcript read error = %q, want kept", got)
	}
	if n := len(f.warnings); n != 1 {
		t.Fatalf("warnings = %v, want one", f.warnings)
	}
}

func TestAPIErrorRowFailureIsWarningNotFailure(t *testing.T) {
	f := newAPIFixture(t, "")
	f.rows.err = errors.New("ledger locked")
	f.write("sess-manager", apiErrUsage)
	f.tick()
	f.tick()
	if got := f.label("manager"); got != "usage_limit_reached" {
		t.Fatalf("label = %q, want set despite the failed row", got)
	}
	if n := len(f.warnings); n != 1 {
		t.Fatalf("warnings = %v, want one (warnOnce)", f.warnings)
	}
}

func TestAPIErrorNotifyRunsOncePerEpisode(t *testing.T) {
	f := newAPIFixture(t, "notify-tool --quiet")
	f.write("sess-manager", apiErrUsage)
	for range 5 {
		f.tick()
	}
	if n := len(f.run.calls); n != 1 {
		t.Fatalf("notify runs over 5 ticks = %d, want 1", n)
	}
	c := f.run.calls[0]
	msg := "anjir2: manager api error: usage_limit_reached"
	if strings.Join(c.argv, " ") != "notify-tool --quiet "+msg {
		t.Fatalf("argv = %q", c.argv)
	}
	if !contains(c.env, "ANJIR2_NOTIFY_SEAT=manager") || !contains(c.env, "ANJIR2_NOTIFY_MESSAGE="+msg) {
		t.Fatalf("env = %q", c.env)
	}
	// The episode ends, and a new one runs the notice again.
	f.write("sess-manager", apiErrUsage, apiOK)
	f.tick()
	f.write("sess-manager", apiErrUsage, apiOK, apiErr503)
	f.tick()
	if n := len(f.run.calls); n != 2 {
		t.Fatalf("notify runs after a new episode = %d, want 2", n)
	}
	if got := f.run.calls[1].argv[len(f.run.calls[1].argv)-1]; got != "anjir2: manager api error: 503" {
		t.Fatalf("second message = %q", got)
	}
}

func TestAPIErrorNotifyFailureIsOneEventPerEpisode(t *testing.T) {
	f := newAPIFixture(t, "notify-tool")
	f.run.err = errors.New("exit status 2")
	f.write("sess-manager", apiErrUsage)
	for range 4 {
		f.tick()
	}
	want := []string{"seat api error: manager usage_limit_reached", "notify: manager command failed: exit status 2"}
	if got := f.events(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("events = %q, want %q", got, want)
	}
}

func TestAPIErrorNoNotifyCommandRunsNothing(t *testing.T) {
	f := newAPIFixture(t, "")
	f.write("sess-manager", apiErrUsage)
	f.tick()
	if n := len(f.run.calls); n != 0 {
		t.Fatalf("notify runs = %d, want 0 with no notify_cmd", n)
	}
}

// TestAPIErrorStaleLabelClearedOnFirstTick: a label left by an earlier watchdog,
// with no current episode, is cleared on the first tick, with one event. A
// later tick writes nothing more.
func TestAPIErrorStaleLabelClearedOnFirstTick(t *testing.T) {
	f := newAPIFixture(t, "")
	f.settings.values["seat.architect.api-error"] = "503"
	f.settings.values["seat.manager.api-error"] = "usage_limit_reached"
	f.write("sess-architect", apiOK)
	f.tick()
	if got := f.label("architect"); got != "" {
		t.Fatalf("architect label after the first tick = %q, want empty", got)
	}
	if got := f.label("manager"); got != "" {
		t.Fatalf("manager label after the first tick = %q, want empty", got)
	}
	want := []string{"seat api error cleared: manager", "seat api error cleared: architect"}
	if got := f.events(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("events = %q, want %q", got, want)
	}
	f.tick()
	if got := f.events(); len(got) != 2 {
		t.Fatalf("events after the second tick = %q, want still 2", got)
	}
}

// TestAPIErrorFirstTickKeepsCurrentError: on the first tick a label that a
// current error explains starts an episode as usual, and is not cleared.
func TestAPIErrorFirstTickKeepsCurrentError(t *testing.T) {
	f := newAPIFixture(t, "")
	f.settings.values["seat.manager.api-error"] = "usage_limit_reached"
	f.write("sess-manager", apiErrUsage)
	f.tick()
	if got := f.label("manager"); got != "usage_limit_reached" {
		t.Fatalf("label = %q, want kept", got)
	}
	want := []string{"seat api error: manager usage_limit_reached"}
	if got := f.events(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("events = %q, want %q", got, want)
	}
}

// TestAPIErrorFirstTickReadErrorKeepsStaleLabel: when the first tick cannot read
// the transcript, the stale label is not judged yet.
func TestAPIErrorFirstTickReadErrorKeepsStaleLabel(t *testing.T) {
	f := newAPIFixture(t, "")
	f.settings.values["seat.manager.api-error"] = "usage_limit_reached"
	f.panes.errs["p-manager"] = errors.New("herdr down")
	f.tick()
	if got := f.label("manager"); got != "usage_limit_reached" || len(f.events()) != 0 {
		t.Fatalf("label %q, events %q; want kept and no event", got, f.events())
	}
}

func TestAPIErrorNilObserverAndNilSourcesDoNothing(t *testing.T) {
	var none *Seats
	var warnings []string
	none.ObserveAPIErrors(context.Background(), time.Now(), &warnings)
	New(Config{}).ObserveAPIErrors(context.Background(), time.Now(), &warnings)
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v", warnings)
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// TestAPIErrorNothingIsTypedIntoASeat: a seat is never prompted automatically
// (D-83). Over a whole episode of each seat, with the notify command set, no
// prompt, notice or delivery reaches any pane.
func TestAPIErrorNothingIsTypedIntoASeat(t *testing.T) {
	f := newAPIFixture(t, "notify-tool")
	f.write("sess-manager", apiErrUsage)
	f.write("sess-architect", apiErr503)
	f.tick()
	f.tick()
	f.write("sess-manager", apiErrUsage, apiOK)
	f.write("sess-architect", apiErr503, apiOK)
	f.tick()
	f.tick()
	if len(f.run.calls) != 2 {
		t.Fatalf("notify runs = %d, want 2 (one per seat)", len(f.run.calls))
	}
	if n := f.queuePanes.attempts; n != 0 {
		t.Errorf("queued deliveries attempted = %d, want 0", n)
	}
	if n := len(f.jobPanes.prompted) + len(f.jobPanes.notified); n != 0 {
		t.Errorf("prompts %v and notices %v typed; want none", f.jobPanes.prompted, f.jobPanes.notified)
	}
}
