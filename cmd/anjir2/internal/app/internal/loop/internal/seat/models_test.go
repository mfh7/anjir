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
		{Name: "manager", PaneKey: managerPaneKeyForTest, Manager: true},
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

// writeUnder writes the transcript of session id under the given Claude home,
// creating its folder.
func (f *modelFixture) writeUnder(t *testing.T, home, id string, lines ...string) {
	t.Helper()
	path, err := ctxmeter.TranscriptPath(home, f.cwd, id)
	if err != nil {
		t.Fatalf("TranscriptPath: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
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

// TestObservedModelSeatClaudeHome: refresh.<seat>.claude-home gives one seat its
// own home; its transcript is found there (not under the observer's home) and
// updates its observed-model; the other seat keeps its own home.
func TestObservedModelSeatClaudeHome(t *testing.T) {
	f := newModelFixture(t)
	mh := t.TempDir()
	f.settings.values["refresh.manager.claude-home"] = mh
	// The observer's own home holds a different model: only the seat home wins.
	f.write(t, "sess-manager", usageLine("claude-opus-5-5"))
	f.writeUnder(t, mh, "sess-manager", usageLine("deepseek-v4.1-flash-1214"))
	f.write(t, "sess-architect", usageLine("claude-haiku-5-5"))
	if warnings := f.tick(t); len(warnings) != 0 {
		t.Fatalf("warnings = %v, want none", warnings)
	}
	if got := f.settings.values["seat.manager.observed-model"]; got != "deepseek-v4.1-flash-1214" {
		t.Fatalf("seat.manager.observed-model = %q, want the model read from refresh.manager.claude-home", got)
	}
	if got := f.settings.values["seat.architect.observed-model"]; got != "claude-haiku-5-5" {
		t.Fatalf("seat.architect.observed-model = %q, want claude-haiku-5-5 read under the observer home", got)
	}
}

// TestObservedModelSeatClaudeHomeIgnored: an empty or relative
// refresh.<seat>.claude-home is ignored; the transcript under the fallback home
// is still read. An empty value falls to claude.home; a relative value falls to
// the observer home when claude.home is unset.
func TestObservedModelSeatClaudeHomeIgnored(t *testing.T) {
	for _, bad := range []string{"", "relative/home"} {
		t.Run("value "+fmt.Sprintf("%q", bad), func(t *testing.T) {
			f := newModelFixture(t)
			f.settings.values["refresh.manager.claude-home"] = bad
			f.write(t, "sess-manager", usageLine("claude-opus-5-5"))
			f.tick(t)
			if got := f.settings.values["seat.manager.observed-model"]; got != "claude-opus-5-5" {
				t.Fatalf("seat.manager.observed-model = %q, want claude-opus-5-5 read under the fallback home (%q is not absolute)", got, bad)
			}
		})
	}
}

// TestObservedModelSeatClaudeHomeFallsBackToClaudeHome: with a relative seat home
// and a claude.home setting, the model is read under claude.home, not under the
// observer's own home.
func TestObservedModelSeatClaudeHomeFallsBackToClaudeHome(t *testing.T) {
	f := newModelFixture(t)
	other := t.TempDir()
	f.settings.values["refresh.manager.claude-home"] = "relative/home"
	f.settings.values["claude.home"] = other
	f.writeUnder(t, other, "sess-manager", usageLine("claude-opus-5-5"))
	f.writeUnder(t, other, "sess-architect", usageLine("claude-haiku-5-5"))
	f.write(t, "sess-manager", usageLine("claude-old"))
	f.tick(t)
	if got := f.settings.values["seat.manager.observed-model"]; got != "claude-opus-5-5" {
		t.Fatalf("seat.manager.observed-model = %q, want claude-opus-5-5 read under claude.home", got)
	}
	if got := f.settings.values["seat.architect.observed-model"]; got != "claude-haiku-5-5" {
		t.Fatalf("seat.architect.observed-model = %q, want claude-haiku-5-5 too: claude.home is not seat-scoped", got)
	}
}

// TestObservedModelRemappedRoleUsesRoleClaudeHome: with the manager role filled
// by another seat (alt-manager), the home comes from the fixed role key
// refresh.manager.claude-home, not from the occupant name, while the row keeps
// the configured occupant name seat.alt-manager.observed-model.
func TestObservedModelRemappedRoleUsesRoleClaudeHome(t *testing.T) {
	f := newModelFixture(t)
	f.obs.seats = DefaultSeats("alt-manager", managerPaneKeyForTest, "alt-architect", architectPaneKeyForTest)
	roleHome := t.TempDir()
	nameHome := t.TempDir()
	f.settings.values["refresh.manager.claude-home"] = roleHome
	f.settings.values["refresh.alt-manager.claude-home"] = nameHome
	f.write(t, "sess-manager", usageLine("claude-opus-5-5"))
	f.writeUnder(t, roleHome, "sess-manager", usageLine("deepseek-v4.1-flash-1214"))
	f.writeUnder(t, nameHome, "sess-manager", usageLine("claude-sonnet-5-5"))
	f.write(t, "sess-architect", usageLine("claude-haiku-5-5"))
	if warnings := f.tick(t); len(warnings) != 0 {
		t.Fatalf("warnings = %v, want none", warnings)
	}
	if got := f.settings.values["seat.alt-manager.observed-model"]; got != "deepseek-v4.1-flash-1214" {
		t.Fatalf("seat.alt-manager.observed-model = %q, want the model read from refresh.manager.claude-home", got)
	}
	if got, ok := f.settings.values["seat.manager.observed-model"]; ok {
		t.Fatalf("seat.manager.observed-model = %q, want the configured occupant row only", got)
	}
}

// switchHomeSettings answers claude.home with the next path of homes on each
// read, so a tick that reads it more than once would split the fallback homes.
type switchHomeSettings struct {
	*fakeSeatSettings
	homes []string
	reads int
}

func (s *switchHomeSettings) Setting(key string) (string, bool, error) {
	if key == "claude.home" {
		h := s.homes[len(s.homes)-1]
		if s.reads < len(s.homes) {
			h = s.homes[s.reads]
		}
		s.reads++
		return h, true, nil
	}
	return s.fakeSeatSettings.Setting(key)
}

// TestObservedModelSamplesClaudeHomeOnce: one observer pass reads claude.home
// once and both seats fall back to that same sample.
func TestObservedModelSamplesClaudeHomeOnce(t *testing.T) {
	f := newModelFixture(t)
	first, second := t.TempDir(), t.TempDir()
	f.writeUnder(t, first, "sess-manager", usageLine("claude-opus-5-5"))
	f.writeUnder(t, first, "sess-architect", usageLine("claude-haiku-5-5"))
	f.writeUnder(t, second, "sess-manager", usageLine("claude-sonnet-5-5"))
	f.writeUnder(t, second, "sess-architect", usageLine("claude-sonnet-5-5"))
	sw := &switchHomeSettings{fakeSeatSettings: f.settings, homes: []string{first, second}}
	f.obs.settings = sw
	if warnings := f.tick(t); len(warnings) != 0 {
		t.Fatalf("warnings = %v, want none", warnings)
	}
	if sw.reads != 1 {
		t.Fatalf("claude.home reads = %d, want 1 per observer pass", sw.reads)
	}
	if got := f.settings.values["seat.manager.observed-model"]; got != "claude-opus-5-5" {
		t.Fatalf("seat.manager.observed-model = %q, want the first sampled home's model", got)
	}
	if got := f.settings.values["seat.architect.observed-model"]; got != "claude-haiku-5-5" {
		t.Fatalf("seat.architect.observed-model = %q, want the same sampled home's model", got)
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
