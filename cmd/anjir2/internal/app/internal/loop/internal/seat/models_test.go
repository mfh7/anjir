package seat

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

// usageLine is a literal assistant record that qualifies, with the given model.
func usageLine(model string) string {
	return fmt.Sprintf(`{"type":"assistant","message":{"model":%q,"role":"assistant","usage":{"input_tokens":1,"cache_creation_input_tokens":2,"cache_read_input_tokens":3,"output_tokens":4}}}`, model)
}

// noModelLine is a literal assistant record with usage and no model.
const noModelLine = `{"type":"assistant","message":{"role":"assistant","usage":{"input_tokens":1,"cache_creation_input_tokens":0,"cache_read_input_tokens":0,"output_tokens":1}}}`

// fakeSeatPanes answers PaneSession from a map; a pane missing from the map is
// reported as absent, and an error pane fails.
type fakeSeatPanes struct {
	sessions map[string]herdr.PaneSession
	errs     map[string]error
}

func (f *fakeSeatPanes) PaneSession(_ context.Context, pane string) (herdr.PaneSession, error) {
	if err := f.errs[pane]; err != nil {
		return herdr.PaneSession{}, err
	}
	return f.sessions[pane], nil
}

// fakeSeatSettings is an in-memory ledger for the seat settings. writes lists
// each SetSetting call as key=value, in order.
type fakeSeatSettings struct {
	values map[string]string
	writes []string
}

func (f *fakeSeatSettings) Setting(key string) (string, bool, error) {
	v, ok := f.values[key]
	return v, ok, nil
}

func (f *fakeSeatSettings) SetSetting(key, value string) error {
	f.values[key] = value
	f.writes = append(f.writes, key+"="+value)
	return nil
}

// modelFixture wires an observer to the fakes. Both seat panes are set; a test
// changes the sessions and settings it needs.
type modelFixture struct {
	home     string
	cwd      string
	panes    *fakeSeatPanes
	settings *fakeSeatSettings
	obs      *Seats
}

func newModelFixture(t *testing.T) *modelFixture {
	t.Helper()
	f := &modelFixture{
		home: t.TempDir(),
		cwd:  t.TempDir(),
		panes: &fakeSeatPanes{
			sessions: map[string]herdr.PaneSession{},
			errs:     map[string]error{},
		},
		settings: &fakeSeatSettings{values: map[string]string{
			managerPaneKeyForTest:   "p-manager",
			architectPaneKeyForTest: "p-architect",
		}},
	}
	f.obs = New(Config{})
	f.obs.seatPanes = f.panes
	f.obs.settings = f.settings
	f.obs.claudeHome = f.home
	f.obs.seats = []Seat{
		{Name: "manager", PaneKey: managerPaneKeyForTest},
		{Name: "architect", PaneKey: architectPaneKeyForTest},
	}
	f.session("p-manager", "sess-manager")
	f.session("p-architect", "sess-architect")
	return f
}

// Setting names used by the fixture; the app passes the real keys in.
const (
	managerPaneKeyForTest   = "manager.pane"
	architectPaneKeyForTest = "architect.pane"
)

// session makes pane run claude in session id, in the fixture's project folder.
func (f *modelFixture) session(pane, id string) {
	f.panes.sessions[pane] = herdr.PaneSession{Exists: true, Agent: "claude", SessionID: id, Cwd: f.cwd}
}

// transcript returns the transcript file of session id, creating its folder.
func (f *modelFixture) transcript(t *testing.T, id string) string {
	t.Helper()
	path, err := ctxmeter.TranscriptPath(f.home, f.cwd, id)
	if err != nil {
		t.Fatalf("TranscriptPath: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	return path
}

// write sets the transcript of session id to the given lines.
func (f *modelFixture) write(t *testing.T, id string, lines ...string) {
	t.Helper()
	path := f.transcript(t, id)
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}
}

// tick runs the model record once and returns its warnings.
func (f *modelFixture) tick(t *testing.T) []string {
	t.Helper()
	var warnings []string
	f.obs.ObserveModels(context.Background(), &warnings)
	return warnings
}

func TestObservedModelStoredUnderSeatKey(t *testing.T) {
	f := newModelFixture(t)
	f.write(t, "sess-manager", usageLine("claude-opus-5-5"))
	f.tick(t)
	if got := f.settings.values["seat.manager.observed-model"]; got != "claude-opus-5-5" {
		t.Fatalf("seat.manager.observed-model = %q, want claude-opus-5-5", got)
	}
	if _, ok := f.settings.values["seat.architect.observed-model"]; ok {
		t.Fatalf("architect model written with no architect transcript")
	}
}

func TestObservedModelLaterRecordUpdates(t *testing.T) {
	f := newModelFixture(t)
	f.write(t, "sess-manager", usageLine("claude-opus-5-5"))
	f.tick(t)
	f.write(t, "sess-manager", usageLine("claude-opus-5-5"), usageLine("claude-sonnet-5-5"))
	f.tick(t)
	if got := f.settings.values["seat.manager.observed-model"]; got != "claude-sonnet-5-5" {
		t.Fatalf("seat.manager.observed-model = %q, want claude-sonnet-5-5 (the later record)", got)
	}
	want := []string{"seat.manager.observed-model=claude-opus-5-5", "seat.manager.observed-model=claude-sonnet-5-5"}
	if !equalStrings(f.settings.writes, want) {
		t.Fatalf("writes = %v, want %v", f.settings.writes, want)
	}
}

func TestObservedModelSameTwiceWritesOnce(t *testing.T) {
	f := newModelFixture(t)
	f.write(t, "sess-manager", usageLine("claude-opus-5-5"))
	f.tick(t)
	f.tick(t)
	f.tick(t)
	if n := len(f.settings.writes); n != 1 {
		t.Fatalf("writes = %v, want exactly one", f.settings.writes)
	}
}

func TestObservedModelUnreadableKeepsOld(t *testing.T) {
	f := newModelFixture(t)
	f.settings.values["seat.manager.observed-model"] = "claude-old"
	// A directory where the transcript should be: it opens but cannot be read.
	if err := os.MkdirAll(f.transcript(t, "sess-manager"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	warnings := f.tick(t)
	if got := f.settings.values["seat.manager.observed-model"]; got != "claude-old" {
		t.Fatalf("seat.manager.observed-model = %q, want claude-old kept", got)
	}
	if len(f.settings.writes) != 0 {
		t.Fatalf("writes = %v, want none", f.settings.writes)
	}
	if !containsPrefix(warnings, "seat manager model") {
		t.Fatalf("warnings = %v, want the manager model failure named", warnings)
	}
}

func TestObservedModelEmptyTranscriptKeepsOld(t *testing.T) {
	f := newModelFixture(t)
	f.settings.values["seat.manager.observed-model"] = "claude-old"
	f.write(t, "sess-manager")
	warnings := f.tick(t)
	if got := f.settings.values["seat.manager.observed-model"]; got != "claude-old" {
		t.Fatalf("seat.manager.observed-model = %q, want claude-old kept", got)
	}
	if len(warnings) != 0 {
		t.Fatalf("an empty transcript is not a warning, got %v", warnings)
	}
}

func TestObservedModelMissingTranscriptKeepsOld(t *testing.T) {
	f := newModelFixture(t)
	f.settings.values["seat.manager.observed-model"] = "claude-old"
	warnings := f.tick(t)
	if got := f.settings.values["seat.manager.observed-model"]; got != "claude-old" {
		t.Fatalf("seat.manager.observed-model = %q, want claude-old kept", got)
	}
	if len(warnings) != 0 {
		t.Fatalf("a missing transcript is not a warning, got %v", warnings)
	}
}

func TestObservedModelNoModelRecordKeepsOld(t *testing.T) {
	f := newModelFixture(t)
	f.settings.values["seat.manager.observed-model"] = "claude-old"
	f.write(t, "sess-manager", usageLine("claude-opus-5-5"), noModelLine)
	f.tick(t)
	if got := f.settings.values["seat.manager.observed-model"]; got != "claude-old" {
		t.Fatalf("seat.manager.observed-model = %q, want claude-old kept (the last record names no model)", got)
	}
	if len(f.settings.writes) != 0 {
		t.Fatalf("writes = %v, want none", f.settings.writes)
	}
}

func TestObservedModelRefreshOffStillRecords(t *testing.T) {
	f := newModelFixture(t)
	f.settings.values["refresh"] = "off"
	f.write(t, "sess-manager", usageLine("claude-opus-5-5"))
	f.tick(t)
	if got := f.settings.values["seat.manager.observed-model"]; got != "claude-opus-5-5" {
		t.Fatalf("with refresh off, seat.manager.observed-model = %q, want claude-opus-5-5", got)
	}
}

func TestObservedModelNoPaneRecordsNothing(t *testing.T) {
	cases := []struct {
		name  string
		setup func(f *modelFixture)
	}{
		{"manager pane unset", func(f *modelFixture) { delete(f.settings.values, managerPaneKeyForTest) }},
		{"manager pane empty", func(f *modelFixture) { f.settings.values[managerPaneKeyForTest] = "" }},
		{"manager pane missing", func(f *modelFixture) { delete(f.panes.sessions, "p-manager") }},
		{"manager pane runs no claude", func(f *modelFixture) {
			f.panes.sessions["p-manager"] = herdr.PaneSession{Exists: true, Agent: "codex", SessionID: "sess-manager", Cwd: f.cwd}
		}},
		{"manager pane has no session id", func(f *modelFixture) {
			f.panes.sessions["p-manager"] = herdr.PaneSession{Exists: true, Agent: "claude", Cwd: f.cwd}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newModelFixture(t)
			f.write(t, "sess-manager", usageLine("claude-opus-5-5"))
			tc.setup(f)
			f.tick(t)
			if _, ok := f.settings.values["seat.manager.observed-model"]; ok {
				t.Fatalf("seat.manager.observed-model written: %v", f.settings.writes)
			}
		})
	}
}

func TestObservedModelSeatsKeptApart(t *testing.T) {
	f := newModelFixture(t)
	f.write(t, "sess-manager", usageLine("claude-opus-5-5"))
	f.write(t, "sess-architect", usageLine("claude-haiku-5-5"))
	f.tick(t)
	if got := f.settings.values["seat.manager.observed-model"]; got != "claude-opus-5-5" {
		t.Fatalf("seat.manager.observed-model = %q, want claude-opus-5-5", got)
	}
	if got := f.settings.values["seat.architect.observed-model"]; got != "claude-haiku-5-5" {
		t.Fatalf("seat.architect.observed-model = %q, want claude-haiku-5-5", got)
	}
}

func TestObservedModelSeatErrorDoesNotStopTheOther(t *testing.T) {
	f := newModelFixture(t)
	f.panes.errs["p-manager"] = fmt.Errorf("herdr unreachable")
	f.write(t, "sess-architect", usageLine("claude-haiku-5-5"))
	warnings := f.tick(t)
	if got := f.settings.values["seat.architect.observed-model"]; got != "claude-haiku-5-5" {
		t.Fatalf("seat.architect.observed-model = %q, want claude-haiku-5-5", got)
	}
	if !containsPrefix(warnings, "seat manager model") {
		t.Fatalf("warnings = %v, want the manager failure", warnings)
	}
}

func TestObservedModelUsesClaudeHomeSetting(t *testing.T) {
	f := newModelFixture(t)
	other := t.TempDir()
	f.settings.values["claude.home"] = other
	path, err := ctxmeter.TranscriptPath(other, f.cwd, "sess-manager")
	if err != nil {
		t.Fatalf("TranscriptPath: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(usageLine("claude-opus-5-5")+"\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	f.tick(t)
	if got := f.settings.values["seat.manager.observed-model"]; got != "claude-opus-5-5" {
		t.Fatalf("seat.manager.observed-model = %q, want claude-opus-5-5 read from the claude.home setting", got)
	}
}

func TestSeatModelsPairsPanesWithSeats(t *testing.T) {
	got := DefaultSeats("manager", "manager.pane", "architect", "architect.pane")
	want := []Seat{
		{Name: "manager", PaneKey: "manager.pane", Manager: true},
		{Name: "architect", PaneKey: "architect.pane"},
	}
	if len(got) != len(want) {
		t.Fatalf("Seats = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Seats[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

// containsPrefix reports whether any line starts with prefix.
func containsPrefix(lines []string, prefix string) bool {
	for _, l := range lines {
		if strings.HasPrefix(l, prefix) {
			return true
		}
	}
	return false
}

// equalStrings reports whether two string slices hold the same values in order.
func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
