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
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// Literal session lines. apiErrUsage is a usage-limit record (label
// usage_limit_reached, id u-usage); apiErr503 a plain 503 record (label 503, id
// u-503); apiOK a normal assistant record that ends an error.
const (
	apiErrUsage = `{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":429,"apiError":"usage_limit_reached","error":"rate_limit","timestamp":"2026-11-13T05:20:00.000Z","uuid":"u-usage","message":{"content":[{"type":"text","text":"You've hit your session limit"}]}}`
	apiErr503   = `{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":503,"timestamp":"2026-11-13T05:22:00.000Z","uuid":"u-503","message":{"content":[{"type":"text","text":"API Error: 503"}]}}`
	apiOK       = `{"type":"assistant","uuid":"u-ok","message":{"content":[{"type":"text","text":"fine"}]}}`

	// apiErr503b is a second 503 record with its own id. apiErr503NoID and
	// apiErr502NoID share one timestamp and differ only in their label, so the
	// nudge identity falls back to time plus label.
	apiErr503b    = `{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":503,"timestamp":"2026-11-13T05:24:00.000Z","uuid":"u-503b","message":{"content":[{"type":"text","text":"API Error: 503"}]}}`
	apiErr503NoID = `{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":503,"timestamp":"2026-11-13T06:00:00.000Z","message":{"content":[{"type":"text","text":"API Error: 503"}]}}`
	apiErr502NoID = `{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":502,"timestamp":"2026-11-13T06:00:00.000Z","message":{"content":[{"type":"text","text":"API Error: 502"}]}}`

	// apiErrCodeNewline has a code with a newline. apiErrTextNewline has an
	// explicit transient flag and a text with a newline, a tab and more than 80
	// runes, so the nudge label must become one line and be cut.
	apiErrCodeNewline = `{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":503,"apiError":"rate\nlimit","timestamp":"2026-11-13T07:00:00.000Z","uuid":"u-code-nl","message":{"content":[{"type":"text","text":"x"}]}}`
	apiErrTextNewline = `{"type":"assistant","isApiErrorMessage":true,"apiErrorIsTransient":true,"timestamp":"2026-11-13T07:10:00.000Z","uuid":"u-text-nl","message":{"content":[{"type":"text","text":"line one\nline two\twith a control and a tail that is long enough to be cut at eighty runes for sure"}]}}`

	// The non-transient records of the quota, credit, auth, explicit-false and
	// unknown cases. apiErrForbidden says transient true, but 403 wins.
	apiErrCredits          = `{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":429,"apiError":"model_requires_usage_credits","timestamp":"2026-11-13T08:00:00.000Z","uuid":"u-credits","message":{"content":[{"type":"text","text":"no credits"}]}}`
	apiErr503ExplicitFalse = `{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":503,"apiErrorIsTransient":false,"timestamp":"2026-11-13T08:05:00.000Z","uuid":"u-503-false","message":{"content":[{"type":"text","text":"API Error: 503"}]}}`
	apiErrUnauthorized     = `{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":401,"apiErrorIsTransient":true,"timestamp":"2026-11-13T08:10:00.000Z","uuid":"u-401","message":{"content":[{"type":"text","text":"unauthorized"}]}}`
	apiErrForbidden        = `{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":403,"apiErrorIsTransient":true,"timestamp":"2026-11-13T08:15:00.000Z","uuid":"u-403","message":{"content":[{"type":"text","text":"forbidden"}]}}`
	apiErrUnknown          = `{"type":"assistant","isApiErrorMessage":true,"timestamp":"2026-11-13T08:20:00.000Z","uuid":"u-unknown","message":{"content":[{"type":"text","text":"something odd"}]}}`

	// apiErr529 and apiErr429ExplicitTrue are transient. The former has no flag
	// and a 529 status; the latter says so explicitly.
	apiErr529             = `{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":529,"timestamp":"2026-11-13T08:25:00.000Z","uuid":"u-529","message":{"content":[{"type":"text","text":"overloaded"}]}}`
	apiErr429ExplicitTrue = `{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":429,"apiErrorIsTransient":true,"timestamp":"2026-11-13T08:30:00.000Z","uuid":"u-429-true","message":{"content":[{"type":"text","text":"try again"}]}}`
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
	act      *fakeAPIErrorNudge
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
	testenv.Home(t, t.TempDir())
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
		act:  &fakeAPIErrorNudge{},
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
	// The nudge path is a fake too. Its screen is empty (no prompt line), which
	// the input-line guard reads as busy, so a test must set a clear screen to
	// let a transient error type.
	f.obs.WithAPIErrorNudge(f.act, nil, "", 10*time.Minute)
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
	return f.tickAt(f.now)
}

// tickAt observes at the given tick time, so a test controls the stall clock
// without a wait.
func (f *apiFixture) tickAt(now time.Time) []string {
	f.t.Helper()
	f.now = now
	before := len(f.warnings)
	f.obs.ObserveAPIErrors(context.Background(), now, &f.warnings)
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

// apiNotification is one desktop notification the fake recorded.
type apiNotification struct{ title, body string }

// fakeAPIErrorNudge is the pane client of the nudge path: one screen, per-call
// error lists for the reads, the deliveries and the notifications, and the
// calls it received. A call consumes the next error of its list; an exhausted
// list is a success.
type fakeAPIErrorNudge struct {
	screen       string
	readErrs     []error
	deliverErrs  []error
	notifyErrs   []error
	lines        []int
	readCalls    int
	deliverCalls int
	notifyCalls  int
	delivered    []jobSend
	notified     []apiNotification
}

func (p *fakeAPIErrorNudge) ReadANSI(_ context.Context, _ string, lines int) (string, error) {
	p.readCalls++
	p.lines = append(p.lines, lines)
	if len(p.readErrs) > 0 {
		err := p.readErrs[0]
		p.readErrs = p.readErrs[1:]
		return "", err
	}
	return p.screen, nil
}

func (p *fakeAPIErrorNudge) Deliver(_ context.Context, pane, text string) error {
	p.deliverCalls++
	if len(p.deliverErrs) > 0 {
		err := p.deliverErrs[0]
		p.deliverErrs = p.deliverErrs[1:]
		return err
	}
	p.delivered = append(p.delivered, jobSend{pane: pane, text: text})
	return nil
}

func (p *fakeAPIErrorNudge) ShowNotification(_ context.Context, title, body string) error {
	p.notifyCalls++
	if len(p.notifyErrs) > 0 {
		err := p.notifyErrs[0]
		p.notifyErrs = p.notifyErrs[1:]
		return err
	}
	p.notified = append(p.notified, apiNotification{title: title, body: body})
	return nil
}

// nudgeLabelOf reads the label back out of a nudge line; ok is false when the
// line does not have the fixed shape of the typed line.
func nudgeLabelOf(line string) (label string, ok bool) {
	const prefix = "the last turn ended with an error ("
	const suffix = "); continue from where you stopped"
	if !strings.HasPrefix(line, prefix) || !strings.HasSuffix(line, suffix) {
		return "", false
	}
	return strings.TrimSuffix(strings.TrimPrefix(line, prefix), suffix), true
}

// managerNotifications counts the desktop notifications addressed to the
// manager seat, so a test can tell the seats apart.
func (f *apiFixture) managerNotifications() []apiNotification {
	var out []apiNotification
	for _, n := range f.act.notified {
		if strings.Contains(n.title, "manager") {
			out = append(out, n)
		}
	}
	return out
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

// TestAPIErrorNudgeTransientOnce: one typed continue line per transient error
// record and seat, never through the queue or a job prompt. A new id, a new
// label at the same time and a new session are new records; a working tick or a
// recovery does not type the old one again. Code and Text labels become one
// line of at most 80 runes.
func TestAPIErrorNudgeTransientOnce(t *testing.T) {
	f := newAPIFixture(t, "")
	f.act.screen = "❯ "
	want := "the last turn ended with an error (API Error: 503); continue from where you stopped"

	f.write("sess-manager", apiErr503)
	for range 3 {
		f.tick()
	}
	if len(f.act.delivered) != 1 {
		t.Fatalf("deliveries after 3 ticks = %v, want one", f.act.delivered)
	}
	if got := f.act.delivered[0]; got.pane != "p-manager" || got.text != want {
		t.Fatalf("manager delivery = %+v, want p-manager %q", got, want)
	}
	if f.queuePanes.attempts != 0 || len(f.jobPanes.prompted) != 0 || len(f.jobPanes.notified) != 0 {
		t.Fatalf("typed through another path: queue %d, prompts %v, notices %v",
			f.queuePanes.attempts, f.jobPanes.prompted, f.jobPanes.notified)
	}

	// A done architect with another session gets its own line for the same
	// record id.
	f.session("p-architect", "sess-architect", "done")
	f.write("sess-architect", apiErr503)
	f.tick()
	if len(f.act.delivered) != 2 || f.act.delivered[1].pane != "p-architect" || f.act.delivered[1].text != want {
		t.Fatalf("deliveries after the architect error = %v", f.act.delivered)
	}

	// A second record with the same label and a new id types again.
	f.write("sess-manager", apiErr503, apiErr503b)
	f.tick()
	if len(f.act.delivered) != 3 || f.act.delivered[2].pane != "p-manager" {
		t.Fatalf("deliveries after a new record id = %v", f.act.delivered)
	}

	// An id-less record uses its time and label. Seeing it again types
	// nothing, while a different label at the same time is a new record.
	f.write("sess-manager", apiErr503, apiErr503b, apiErr503NoID)
	f.tick()
	if len(f.act.delivered) != 4 {
		t.Fatalf("deliveries after an id-less record = %v", f.act.delivered)
	}
	f.tick()
	if len(f.act.delivered) != 4 {
		t.Fatalf("deliveries after seeing the id-less record again = %v", f.act.delivered)
	}
	f.write("sess-manager", apiErr503, apiErr503b, apiErr502NoID)
	f.tick()
	if len(f.act.delivered) != 5 || f.act.delivered[4].text != "the last turn ended with an error (API Error: 502); continue from where you stopped" {
		t.Fatalf("deliveries after a same-time new label = %v", f.act.delivered)
	}

	// The same record id in a new session is a new record.
	f.session("p-manager", "sess-manager2", "idle")
	f.write("sess-manager2", apiErr503)
	f.tick()
	if len(f.act.delivered) != 6 || f.act.delivered[5].pane != "p-manager" {
		t.Fatalf("deliveries after a new session = %v", f.act.delivered)
	}

	// A working tick and the same old record after it type nothing.
	f.session("p-manager", "sess-manager2", "working")
	f.tick()
	f.session("p-manager", "sess-manager2", "idle")
	f.tick()
	if len(f.act.delivered) != 6 {
		t.Fatalf("deliveries after a working tick = %v, want still 6", f.act.delivered)
	}

	// A normal newest record clears the episode and types nothing.
	f.write("sess-manager2", apiErr503, apiOK)
	f.tick()
	if got := f.label("manager"); got != "" {
		t.Fatalf("label after a recovery = %q, want empty", got)
	}
	if len(f.act.delivered) != 6 {
		t.Fatalf("deliveries after a recovery = %v, want still 6", f.act.delivered)
	}

	// A code with a newline becomes one line.
	f.write("sess-manager2", apiErrCodeNewline)
	f.tick()
	if len(f.act.delivered) != 7 {
		t.Fatalf("deliveries after the code record = %v", f.act.delivered)
	}
	if got, wantCode := f.act.delivered[6].text, "the last turn ended with an error (rate limit); continue from where you stopped"; got != wantCode {
		t.Fatalf("code label line = %q, want %q", got, wantCode)
	}

	// A text label with controls is one line, and its label at most 80 runes.
	f.write("sess-manager2", apiErrTextNewline)
	f.tick()
	if len(f.act.delivered) != 8 {
		t.Fatalf("deliveries after the text record = %v", f.act.delivered)
	}
	textLine := f.act.delivered[7].text
	if strings.ContainsAny(textLine, "\n\r\t") {
		t.Fatalf("text label line has a control: %q", textLine)
	}
	label, ok := nudgeLabelOf(textLine)
	if !ok {
		t.Fatalf("text label line = %q, want the nudge shape", textLine)
	}
	if !strings.HasPrefix(label, "line one line two with a control") {
		t.Fatalf("text label = %q, want the controls as spaces", label)
	}
	if n := len([]rune(label)); n > 80 {
		t.Fatalf("text label has %d runes, want at most 80: %q", n, label)
	}
}

// TestAPIErrorNudgeOwnSession: the reader follows the seat's own session id, so
// a newer file of the other seat in the same cwd is never read. A missing
// session id or transcript, a pane that is not waiting, an absent pane and a Pi
// session path give no line and no error notification.
func TestAPIErrorNudgeOwnSession(t *testing.T) {
	f := newAPIFixture(t, "")
	f.act.screen = "❯ "
	f.write("sess-manager", apiErr503)
	// The architect's file is written last, so it is the newest file in the
	// shared cwd with a different error. The manager must read only its own.
	f.write("sess-architect", apiErrUsage)
	f.tick()
	want := "the last turn ended with an error (API Error: 503); continue from where you stopped"
	if len(f.act.delivered) != 1 || f.act.delivered[0].pane != "p-manager" || f.act.delivered[0].text != want {
		t.Fatalf("deliveries = %v, want only the manager's 503 line", f.act.delivered)
	}
	if got := f.managerNotifications(); len(got) != 0 {
		t.Fatalf("manager notifications = %v, want none at the first sighting", got)
	}
	if len(f.act.notified) != 1 || !strings.Contains(f.act.notified[0].title, "architect") {
		t.Fatalf("notifications = %v, want only the architect's quota notification", f.act.notified)
	}

	// No session id, no transcript, a pane that is not waiting, an absent pane
	// and a Pi session path all give no line and no manager notification.
	base := len(f.act.delivered)
	f.panes.sessions["p-manager"] = herdr.PaneSession{Exists: true, Agent: "claude", Cwd: f.cwd, Status: "idle"}
	f.tick()
	f.session("p-manager", "sess-missing", "idle")
	f.tick()
	for _, ps := range []herdr.PaneSession{
		{Exists: true, Agent: "claude", SessionID: "sess-manager", Cwd: f.cwd, Status: "working"},
		{Exists: true, Agent: "claude", SessionID: "sess-manager", Cwd: f.cwd, Status: "blocked"},
		{Exists: true, Agent: "claude", SessionID: "sess-manager", Cwd: f.cwd, Status: "unknown"},
		{Exists: true, Agent: "claude", SessionID: "sess-manager", Cwd: f.cwd, Status: ""},
		{Exists: false, Agent: "claude", SessionID: "sess-manager", Cwd: f.cwd, Status: "idle"},
		{Exists: true, Agent: "pi", SessionPath: "/tmp/pi-session.jsonl", Cwd: f.cwd, Status: "idle"},
	} {
		f.panes.sessions["p-manager"] = ps
		f.tick()
	}
	if len(f.act.delivered) != base {
		t.Fatalf("deliveries after invalid panes = %v, want only %d", f.act.delivered, base)
	}
	if got := f.managerNotifications(); len(got) != 0 {
		t.Fatalf("manager notifications after invalid panes = %v, want none", got)
	}
}

// TestAPIErrorNudgeInputGuard covers the typing rule (U-17) and the ways a
// delivery fails: a draft, a read error, a clear screen, a dim screen, an
// ownership refusal, a timeout, an attempt cap and a transcript read error that
// keeps the mark.
func TestAPIErrorNudgeInputGuard(t *testing.T) {
	want := "the last turn ended with an error (API Error: 503); continue from where you stopped"

	f := newAPIFixture(t, "")
	f.act.screen = "❯ hello"
	f.write("sess-manager", apiErr503)
	f.tick()
	if len(f.act.delivered) != 0 {
		t.Fatalf("delivered into a draft: %v", f.act.delivered)
	}
	f.act.readErrs = []error{errors.New("screen gone")}
	if w := f.tick(); len(w) != 1 || !strings.Contains(w[0], "screen gone") {
		t.Fatalf("warnings on a screen read error = %v, want one screen warning", w)
	}
	if len(f.act.delivered) != 0 {
		t.Fatalf("delivered after a screen read error: %v", f.act.delivered)
	}
	f.act.screen = "❯ "
	f.tick()
	f.tick()
	if len(f.act.delivered) != 1 || f.act.delivered[0].text != want {
		t.Fatalf("deliveries after a clear screen = %v, want one line", f.act.delivered)
	}
	for _, n := range f.act.lines {
		if n != 20 {
			t.Fatalf("screen line counts = %v, want 20", f.act.lines)
		}
	}
	// Dim suggestion text counts as empty, so a new record types.
	f.act.screen = "❯ \x1b[2mTry \"fix\"\x1b[0m"
	f.write("sess-manager", apiErr503, apiErr503b)
	f.tick()
	if len(f.act.delivered) != 2 {
		t.Fatalf("deliveries after a dim screen = %v, want the new record", f.act.delivered)
	}
	if f.queuePanes.attempts != 0 || len(f.jobPanes.prompted) != 0 || len(f.jobPanes.notified) != 0 {
		t.Fatalf("typed through another path: queue %d, prompts %v, notices %v",
			f.queuePanes.attempts, f.jobPanes.prompted, f.jobPanes.notified)
	}

	// A transcript read error keeps the mark: the delivered record does not
	// type again after the transcript comes back.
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
	f.tick()
	f.tick()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	f.write("sess-manager", apiErr503, apiErr503b)
	f.tick()
	if len(f.act.delivered) != 2 {
		t.Fatalf("deliveries after a transcript read error = %v, want still 2", f.act.delivered)
	}

	// An ownership refusal ends the nudge path of that record at once.
	g := newAPIFixture(t, "")
	g.act.screen = "❯ "
	g.act.deliverErrs = []error{&herdr.OtherRepoError{Pane: "p-manager", Got: "/other", Want: "/repo"}}
	g.write("sess-manager", apiErr503)
	if w := g.tick(); len(w) != 1 || !strings.Contains(w[0], "not in repo") {
		t.Fatalf("warnings on an ownership refusal = %v, want one", w)
	}
	g.tick()
	g.tick()
	if g.act.deliverCalls != 1 {
		t.Fatalf("deliver calls after OtherRepoError = %d, want 1 (no retry)", g.act.deliverCalls)
	}

	// A ReadANSI deadline is a warning, not a mark; a later tick retries.
	d := newAPIFixture(t, "")
	d.act.screen = "❯ "
	d.act.readErrs = []error{context.DeadlineExceeded}
	d.write("sess-manager", apiErr503)
	if w := d.tick(); len(w) != 1 || !strings.Contains(w[0], "deadline exceeded") {
		t.Fatalf("warnings on a read deadline = %v, want one", w)
	}
	if len(d.act.delivered) != 0 {
		t.Fatalf("delivered after a read deadline: %v", d.act.delivered)
	}
	d.tick()
	if len(d.act.delivered) != 1 {
		t.Fatalf("deliveries after the read deadline = %v, want one", d.act.delivered)
	}

	// Two failed Deliver calls end the nudge path of the record.
	e := newAPIFixture(t, "")
	e.act.screen = "❯ "
	e.act.deliverErrs = []error{context.DeadlineExceeded, errors.New("deliver failed")}
	e.write("sess-manager", apiErr503)
	e.tick()
	e.tick()
	e.tick()
	if e.act.deliverCalls != 2 {
		t.Fatalf("deliver calls after two failures = %d, want 2", e.act.deliverCalls)
	}
	if len(e.act.delivered) != 0 {
		t.Fatalf("delivered after two failures = %v", e.act.delivered)
	}
}

// TestAPIErrorNudgeNotificationBound: a transient record's desktop
// notification is due one full stall bound after its first sighting, marks once
// and does not depend on the input line. A different record gets its own clock;
// a failed notification warns and stays due.
func TestAPIErrorNudgeNotificationBound(t *testing.T) {
	f := newAPIFixture(t, "")
	f.act.screen = "❯ draft"
	f.write("sess-manager", apiErr503)
	base := f.now.Add(30 * time.Second)
	stall := 10 * time.Minute

	f.tickAt(base)
	if n := len(f.managerNotifications()); n != 0 {
		t.Fatalf("manager notifications at the first sighting = %d, want 0", n)
	}
	f.tickAt(base.Add(stall - 30*time.Second))
	if n := len(f.managerNotifications()); n != 0 {
		t.Fatalf("manager notifications just before the bound = %d, want 0", n)
	}
	f.tickAt(base.Add(stall))
	got := f.managerNotifications()
	if len(got) != 1 {
		t.Fatalf("manager notifications at the bound = %v, want 1", got)
	}
	wantBody := "the last turn ended with an error (API Error: 503)"
	if got[0].body != wantBody {
		t.Fatalf("notification body = %q, want %q", got[0].body, wantBody)
	}
	f.tickAt(base.Add(stall + 30*time.Second))
	f.tickAt(base.Add(2 * stall))
	if n := len(f.managerNotifications()); n != 1 {
		t.Fatalf("manager notifications after the bound = %d, want still 1", n)
	}
	if len(f.act.delivered) != 0 {
		t.Fatalf("deliveries with a draft = %v, want none", f.act.delivered)
	}

	// A different record gets its own clock and its own notification.
	start := base.Add(2 * stall)
	f.write("sess-manager", apiErr503, apiErr503b)
	f.tickAt(start)
	if n := len(f.managerNotifications()); n != 1 {
		t.Fatalf("manager notifications at the new record = %d, want 1", n)
	}
	f.tickAt(start.Add(stall - 30*time.Second))
	if n := len(f.managerNotifications()); n != 1 {
		t.Fatalf("manager notifications before the new bound = %d, want 1", n)
	}
	f.tickAt(start.Add(stall))
	if n := len(f.managerNotifications()); n != 2 {
		t.Fatalf("manager notifications at the new bound = %d, want 2", n)
	}

	// A failed notification warns and stays due; one success marks it.
	g := newAPIFixture(t, "")
	g.act.screen = f.act.screen
	g.write("sess-manager", apiErrUsage)
	g.act.notifyErrs = []error{errors.New("notification down")}
	if w := g.tick(); len(w) != 1 || !strings.Contains(w[0], "notification down") {
		t.Fatalf("warnings on a failed notification = %v, want one", w)
	}
	if n := len(g.managerNotifications()); n != 0 {
		t.Fatalf("manager notifications after a failure = %d, want 0", n)
	}
	g.tick()
	if n := len(g.managerNotifications()); n != 1 {
		t.Fatalf("manager notifications after a retry = %d, want 1", n)
	}
	g.tick()
	if n := len(g.managerNotifications()); n != 1 {
		t.Fatalf("manager notifications after a success = %d, want still 1", n)
	}
}

// TestAPIErrorNudgeQuotaAndProviderStop: a quota, credit, auth, explicit-false
// or unknown record notifies immediately and never types, even when another
// field says transient. A 5xx without a flag and a 429 with an explicit true
// are transient and nudge.
func TestAPIErrorNudgeQuotaAndProviderStop(t *testing.T) {
	cases := []struct {
		name      string
		record    string
		transient bool
	}{
		{"usage_limit_reached", apiErrUsage, false},
		{"model_requires_usage_credits", apiErrCredits, false},
		{"explicit false", apiErr503ExplicitFalse, false},
		{"401 with explicit true", apiErrUnauthorized, false},
		{"403 with explicit true", apiErrForbidden, false},
		{"unknown fields", apiErrUnknown, false},
		{"503 without flag", apiErr503, true},
		{"529 without flag", apiErr529, true},
		{"429 with explicit true", apiErr429ExplicitTrue, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newAPIFixture(t, "")
			f.act.screen = "❯ "
			f.write("sess-manager", tc.record)
			f.tick()
			f.tick()
			if tc.transient {
				if len(f.act.delivered) != 1 || f.act.delivered[0].pane != "p-manager" {
					t.Fatalf("transient deliveries = %v, want one", f.act.delivered)
				}
				if n := len(f.managerNotifications()); n != 0 {
					t.Fatalf("transient notifications at the first tick = %d, want 0", n)
				}
				return
			}
			if len(f.act.delivered) != 0 {
				t.Fatalf("non-transient deliveries = %v, want none", f.act.delivered)
			}
			if n := len(f.managerNotifications()); n != 1 {
				t.Fatalf("non-transient notifications = %d, want 1", n)
			}
		})
	}

	// The existing notify_cmd runs once per D-83 episode, separately from the
	// new desktop notification.
	f := newAPIFixture(t, "notify-tool")
	f.act.screen = "❯ "
	f.write("sess-manager", apiErrUsage)
	f.tick()
	f.tick()
	if len(f.run.calls) != 1 {
		t.Fatalf("notify_cmd calls = %d, want 1", len(f.run.calls))
	}
	if n := len(f.managerNotifications()); n != 1 {
		t.Fatalf("desktop notifications = %d, want 1", n)
	}
	if len(f.act.delivered) != 0 {
		t.Fatalf("deliveries = %v, want none", f.act.delivered)
	}
}

// TestAPIErrorNudgeDryRun: dry-run writes one whole would-be-line row, reads no
// screen and types nothing. Switching the same Seats value to live lets the same
// record nudge, so the dry-run mark does not suppress it. The notification keeps
// its own clock across the switch.
func TestAPIErrorNudgeDryRun(t *testing.T) {
	f := newAPIFixture(t, "")
	f.act.screen = "❯ "
	f.obs.WithAPIErrorNudge(f.act, nil, " [dry-run]", 10*time.Minute)
	f.write("sess-manager", apiErr503)
	base := f.now.Add(30 * time.Second)
	f.tickAt(base)
	wantRow := "seat api nudge: manager the last turn ended with an error (API Error: 503); continue from where you stopped [dry-run]"
	wantEvents := []string{"seat api error: manager 503", wantRow}
	if got := f.events(); strings.Join(got, "|") != strings.Join(wantEvents, "|") {
		t.Fatalf("rows after the dry-run tick = %q, want %q", got, wantEvents)
	}
	if f.act.readCalls != 0 || f.act.deliverCalls != 0 {
		t.Fatalf("dry-run touched the pane: reads %d, delivers %d", f.act.readCalls, f.act.deliverCalls)
	}
	f.tickAt(base.Add(30 * time.Second))
	if got := f.events(); len(got) != 2 {
		t.Fatalf("rows after a second dry-run tick = %q, want still 2", got)
	}
	if n := len(f.managerNotifications()); n != 0 {
		t.Fatalf("notifications in dry-run before the bound = %d, want 0", n)
	}

	// The live switch on the same Seats value nudges the same record.
	f.obs.WithAPIErrorNudge(f.act, nil, "", 10*time.Minute)
	f.tickAt(base.Add(time.Minute))
	if len(f.act.delivered) != 1 || f.act.delivered[0].text != "the last turn ended with an error (API Error: 503); continue from where you stopped" {
		t.Fatalf("live deliveries after the dry-run = %v, want one", f.act.delivered)
	}
	if got := f.events(); len(got) != 2 {
		t.Fatalf("rows after switching to live = %q, want the two episode and dry-run rows", got)
	}
	f.tickAt(base.Add(10 * time.Minute))
	if n := len(f.managerNotifications()); n != 1 {
		t.Fatalf("notifications at the bound after the switch = %d, want 1", n)
	}
}

// TestAPIErrorNothingIsTypedIntoASeat: a quota or other non-transient API error
// never prompts a seat automatically (D-83, D-2289). Over a whole episode of
// each seat, with the notify command set and a free input line, no prompt,
// notice or delivery reaches any pane; only the desktop notification does.
func TestAPIErrorNothingIsTypedIntoASeat(t *testing.T) {
	f := newAPIFixture(t, "notify-tool")
	f.act.screen = "❯ "
	f.write("sess-manager", apiErrUsage)
	f.write("sess-architect", apiErrForbidden)
	f.tick()
	f.tick()
	f.write("sess-manager", apiErrUsage, apiOK)
	f.write("sess-architect", apiErrForbidden, apiOK)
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
	if n := len(f.act.delivered); n != 0 {
		t.Errorf("api error deliveries = %v, want none for non-transient records", f.act.delivered)
	}
}
