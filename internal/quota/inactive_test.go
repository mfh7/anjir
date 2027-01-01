package quota

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
)

// zaiTOML is the credential tables of the two zai harnesses the inactive tests
// read; the fake fetcher never touches the env values.
const zaiTOML = `
[credential.zai.pi]
env = "ZAI_PI"

[credential.zai.pi-b]
env = "ZAI_PIB"
`

// acctFetcher is a Fetcher that answers per account, so the two harnesses of
// one provider can be driven apart. calls is optional: it counts the reads of
// each account when the test initialises it.
type acctFetcher struct {
	lines map[string][]Line
	errs  map[string]error
	calls map[string]int
}

func (f *acctFetcher) fetch(_ context.Context, c Credential) ([]Line, error) {
	if f.calls != nil {
		f.calls[c.Account]++
	}
	if err, ok := f.errs[c.Account]; ok && err != nil {
		return nil, err
	}
	return f.lines[c.Account], nil
}

// apiLines is one window line a fake fetch returns: 25 used, so 75 left, with
// an optional plan name.
func apiLines(plan string) []Line {
	return []Line{
		{Window: "5h", UsedPct: 25, HasUsedPct: true, Resets: testNow.Add(time.Hour), ReadAt: testNow, Source: "api", Plan: plan},
	}
}

// inactiveBuiltin loads home's quota file and returns a reader whose zai fetch
// is f, collecting the notes it wants shown.
func inactiveBuiltin(t *testing.T, home string, f *acctFetcher, notes *[]string) *Builtin {
	t.Helper()
	s := loadSettingsFor(t, home)
	b := &Builtin{
		Settings: s,
		Fetchers: map[string]Fetcher{"zai": f.fetch},
		Now:      func() time.Time { return testNow },
		Getenv:   func(string) string { return "t" },
	}
	b.StaleNote = func(note string) { *notes = append(*notes, note) }
	return b
}

// entryTable is one [[inactive]] table as quota.toml holds it.
func entryTable(body string) string {
	if body == "" {
		return ""
	}
	return "[[inactive]]\n" + body + "\n"
}

// endedNote is the note of an ended subscription read via.
func endedNote(via string) string {
	return "quota: " + via + ": subscription not active; read as 0 percent left"
}

// TestInactiveEntries: the [[inactive]] tables of quota.toml end a lane's
// subscription on the side they name, warn about a wrong entry without failing
// the load, reach a Claude pane home through ReadHome, and leave the override
// command alone. The note names the ended login once, not the active one.
func TestInactiveEntries(t *testing.T) {
	ctx := context.Background()
	lanePI := config.Lane{Harness: "pi", Model: "zai/m"}
	lanePIB := config.Lane{Harness: "pi-b", Model: "zai/m"}
	boom := errors.New("boom")

	for _, tc := range []struct {
		name     string
		entry    string
		lane     config.Lane
		err      error  // the fake fetch's error for the lane's account
		plan     string // the Plan the fake lines carry
		kind     string // ended, active or unreadable
		wantNote string
	}{
		{"no plan, failed read ends", entryTable(`provider = "zai"`), lanePI, boom, "", "ended", endedNote("zai via pi")},
		{"no plan, working read stays", entryTable(`provider = "zai"`), lanePI, nil, "", "active", ""},
		{"plan, same plan ends", entryTable("provider = \"zai\"\nplan = \"Pro\""), lanePI, nil, "Pro", "ended", endedNote("zai via pi")},
		{"plan, case ignored", entryTable("provider = \"zai\"\nplan = \"pro\""), lanePI, nil, "PRO", "ended", endedNote("zai via pi")},
		{"plan, other plan stays", entryTable("provider = \"zai\"\nplan = \"Pro\""), lanePI, nil, "Max", "active", ""},
		{"plan, no plan name stays", entryTable("provider = \"zai\"\nplan = \"Pro\""), lanePI, nil, "", "active", ""},
		{"plan, failed read stays", entryTable("provider = \"zai\"\nplan = \"Pro\""), lanePI, boom, "", "unreadable", ""},
		{"harness entry ends its harness", entryTable("provider = \"zai\"\nharness = \"pi-b\""), lanePIB, boom, "", "ended", endedNote("zai via pi-b")},
		{"harness entry spares the other", entryTable("provider = \"zai\"\nharness = \"pi-b\""), lanePI, boom, "", "unreadable", ""},
		{"missing reader is ended", entryTable(`provider = "noreal"`), config.Lane{Harness: "pi", Model: "noreal/m"}, nil, "", "ended", endedNote("noreal via pi")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resetInactiveNotes()
			home := t.TempDir()
			writeQuotaFile(t, home, zaiTOML+tc.entry)
			f := &acctFetcher{
				lines: map[string][]Line{"pi": apiLines(tc.plan), "pi-b": apiLines(tc.plan)},
				errs:  map[string]error{"pi": tc.err, "pi-b": tc.err},
			}
			var notes []string
			b := inactiveBuiltin(t, home, f, &notes)
			r, checked, err := b.Read(ctx, tc.lane)
			switch tc.kind {
			case "ended":
				if err != nil || !checked || !r.Inactive || r.Percent != 0 || r.HasReset {
					t.Fatalf("Read = %+v checked %v err %v, want an ended reading", r, checked, err)
				}
				if len(notes) != 1 || notes[0] != tc.wantNote {
					t.Fatalf("notes = %q, want one %q", notes, tc.wantNote)
				}
			case "active":
				if err != nil || !checked || r.Inactive || r.Percent != 75 {
					t.Fatalf("Read = %+v checked %v err %v, want 75 left", r, checked, err)
				}
				if len(notes) != 0 {
					t.Fatalf("notes = %q, want none", notes)
				}
			case "unreadable":
				if err == nil || !checked || r != (Reading{}) {
					t.Fatalf("Read = %+v checked %v err %v, want the error", r, checked, err)
				}
				if len(notes) != 0 {
					t.Fatalf("notes = %q, want none", notes)
				}
			default:
				t.Fatalf("bad case kind %q", tc.kind)
			}
		})
	}

	for _, tc := range []struct{ name, toml, want string }{
		{"provider is not a string", "[[inactive]]\nprovider = 5\n", "[[inactive]] entry 1 ignored: provider is not a string"},
		{"provider is missing", "[[inactive]]\nharness = \"pi\"\n", "[[inactive]] entry 1 ignored: provider is required"},
		{"provider is empty", "[[inactive]]\nprovider = \"\"\n", "[[inactive]] entry 1 ignored: provider is empty"},
		{"harness is not a string", "[[inactive]]\nprovider = \"zai\"\nharness = 5\n", "[[inactive]] entry 1 ignored: harness is not a string"},
		{"unknown key", "[[inactive]]\nprovider = \"zai\"\nfoo = 1\n", `[[inactive]] entry 1 ignored: unknown key "foo"`},
		{"not an array of tables", "inactive = 5\n", "[[inactive]] entry 1 ignored: inactive is not an array of tables"},
		{"one table, not an array", "[inactive]\nprovider = \"zai\"\n", "[[inactive]] entry 1 ignored: inactive is not an array of tables"},
	} {
		t.Run("wrong: "+tc.name, func(t *testing.T) {
			// A scalar inactive = value can only sit at the top level before
			// any table header, so the entry text comes first.
			home := t.TempDir()
			path := writeQuotaFile(t, home, tc.toml+zaiTOML)
			s, warnings, err := LoadSettings(home)
			if err != nil {
				t.Fatalf("load: %v", err)
			}
			if len(warnings) != 1 || !strings.HasPrefix(warnings[0], path+": ") || !strings.HasSuffix(warnings[0], tc.want) {
				t.Fatalf("warnings = %q, want one %q", warnings, path+": "+tc.want)
			}
			// The wrong entry never ends a lane: the read stays as it was.
			f := &acctFetcher{lines: map[string][]Line{"pi": apiLines("")}}
			var notes []string
			b := &Builtin{
				Settings: s,
				Fetchers: map[string]Fetcher{"zai": f.fetch},
				Now:      func() time.Time { return testNow },
				Getenv:   func(string) string { return "t" },
			}
			b.StaleNote = func(note string) { notes = append(notes, note) }
			if r, checked, err := b.Read(ctx, lanePI); err != nil || !checked || r.Percent != 75 || len(notes) != 0 {
				t.Fatalf("Read = %+v checked %v err %v notes %q, want 75 left and no note", r, checked, err, notes)
			}
		})
	}

	t.Run("entry number counts from 1", func(t *testing.T) {
		home := t.TempDir()
		path := writeQuotaFile(t, home, zaiTOML+
			"[[inactive]]\nprovider = 5\n\n[[inactive]]\nprovider = \"zai\"\n")
		s, warnings, err := LoadSettings(home)
		if err != nil {
			t.Fatalf("load: %v", err)
		}
		want := path + ": [[inactive]] entry 1 ignored: provider is not a string"
		if len(warnings) != 1 || warnings[0] != want {
			t.Fatalf("warnings = %q, want %q", warnings, want)
		}
		// The valid second entry still ends a failed read of the provider.
		f := &acctFetcher{errs: map[string]error{"pi": boom}}
		var notes []string
		b := &Builtin{
			Settings: s,
			Fetchers: map[string]Fetcher{"zai": f.fetch},
			Now:      func() time.Time { return testNow },
			Getenv:   func(string) string { return "t" },
		}
		b.StaleNote = func(note string) { notes = append(notes, note) }
		if r, checked, err := b.Read(ctx, lanePI); err != nil || !checked || !r.Inactive {
			t.Fatalf("Read = %+v checked %v err %v, want an ended reading", r, checked, err)
		}
		if len(notes) != 1 || notes[0] != endedNote("zai via pi") {
			t.Fatalf("notes = %q, want one %q", notes, endedNote("zai via pi"))
		}
	})

	t.Run("ReadHome", func(t *testing.T) {
		resetInactiveNotes()
		home := t.TempDir()
		writeQuotaFile(t, home, "[[inactive]]\nprovider = \"anthropic\"\n")
		s := loadSettingsFor(t, home)
		var notes []string
		// The built-in sources resolve the lane's credential, so ReadHome can
		// tell the pane home apart from it.
		b := &Builtin{
			Settings: s,
			Sources:  DefaultSources(home),
			Fetchers: map[string]Fetcher{"anthropic": func(context.Context, Credential) ([]Line, error) {
				return nil, errf(ErrNoKey, nil, "anthropic via claude: no login")
			}},
			Now: func() time.Time { return testNow },
		}
		b.StaleNote = func(note string) { notes = append(notes, note) }
		claudeHome := filepath.Join(home, "profiles", "w")
		r, checked, err := b.ReadHome(ctx, config.Lane{Harness: "claude", Model: "opus"}, claudeHome)
		if err != nil || !checked || !r.Inactive || r.Percent != 0 {
			t.Fatalf("ReadHome = %+v checked %v err %v, want an ended reading", r, checked, err)
		}
		// The pane home is another Claude home, so the note names it.
		want := fmt.Sprintf("quota: anthropic via claude: claude:%s: subscription not active; read as 0 percent left",
			filepath.Clean(claudeHome))
		if len(notes) != 1 || notes[0] != want {
			t.Fatalf("notes = %q, want one %q", notes, want)
		}
	})

	t.Run("override command ignores entries", func(t *testing.T) {
		resetInactiveNotes()
		home := t.TempDir()
		writeQuotaFile(t, home, "cmd = \"echo 42\"\n\n[[inactive]]\nprovider = \"openai\"\n")
		s := loadSettingsFor(t, home)
		var notes []string
		b := &Builtin{Settings: s, Run: func(context.Context, []string, []string) (string, error) { return "42\n", nil }}
		b.StaleNote = func(note string) { notes = append(notes, note) }
		r, checked, err := b.Read(ctx, config.Lane{Harness: "codex", Model: "openai/m"})
		if err != nil || !checked || r.Inactive || r.Percent != 42 || len(notes) != 0 {
			t.Fatalf("Read = %+v checked %v err %v notes %q, want the command's 42", r, checked, err, notes)
		}
	})

	t.Run("note names the ended harness only", func(t *testing.T) {
		resetInactiveNotes()
		home := t.TempDir()
		writeQuotaFile(t, home, zaiTOML+"[[inactive]]\nprovider = \"zai\"\nharness = \"pi-b\"\n")
		f := &acctFetcher{
			lines: map[string][]Line{"pi": apiLines("")},
			errs:  map[string]error{"pi-b": boom},
		}
		var notes []string
		b := inactiveBuiltin(t, home, f, &notes)
		if r, checked, err := b.Read(ctx, lanePIB); err != nil || !checked || !r.Inactive {
			t.Fatalf("pi-b: Read = %+v checked %v err %v, want ended", r, checked, err)
		}
		if r, checked, err := b.Read(ctx, lanePI); err != nil || !checked || r.Percent != 75 || r.Inactive {
			t.Fatalf("pi: Read = %+v checked %v err %v, want 75 left", r, checked, err)
		}
		if _, _, err := b.Read(ctx, lanePIB); err != nil {
			t.Fatalf("pi-b again: %v", err)
		}
		want := endedNote("zai via pi-b")
		if len(notes) != 1 || notes[0] != want {
			t.Fatalf("notes = %q, want one %q", notes, want)
		}
	})
}

// TestPickLaneInactive: a pick passes an ended lane with its skip text and
// takes the next one; when every lane is ended the error says so; a lane that
// fails without an entry is taken with the usual warning.
func TestPickLaneInactive(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("boom")
	lanes := []config.Lane{
		{Harness: "pi", Model: "zai/a"},
		{Harness: "pi-b", Model: "zai/b"},
	}

	// pickBuiltin loads home's quota file (zaiTOML plus entry) and reads both
	// harnesses through one fake fetcher; errs fails the accounts it names.
	pickBuiltin := func(t *testing.T, entry string, errs map[string]error) *Builtin {
		t.Helper()
		resetInactiveNotes()
		home := t.TempDir()
		writeQuotaFile(t, home, zaiTOML+entry)
		f := &acctFetcher{
			lines: map[string][]Line{"pi": apiLines(""), "pi-b": apiLines("")},
			errs:  errs,
		}
		var notes []string
		return inactiveBuiltin(t, home, f, &notes)
	}

	t.Run("ended first, active second", func(t *testing.T) {
		b := pickBuiltin(t, entryTable("provider = \"zai\"\nharness = \"pi\""), map[string]error{"pi": boom})
		lane, skipped, warnings, err := PickLane(ctx, b, lanes, askFixed(10))
		if err != nil || lane != lanes[1] || len(warnings) != 0 {
			t.Fatalf("PickLane = %v, %q, %q, %v; want the second lane", lane, skipped, warnings, err)
		}
		if want := []string{"pi/zai/a: subscription not active"}; !sameStrings(skipped, want) {
			t.Fatalf("skipped %q, want %q", skipped, want)
		}
	})

	t.Run("all ended", func(t *testing.T) {
		b := pickBuiltin(t, entryTable(`provider = "zai"`), map[string]error{"pi": boom, "pi-b": boom})
		_, skipped, _, err := PickLane(ctx, b, lanes, askFixed(10))
		var ue *UnderError
		if !errors.As(err, &ue) {
			t.Fatalf("PickLane err = %v, want an *UnderError", err)
		}
		if !ue.AllEmpty() {
			t.Errorf("AllEmpty = false, want true when every lane is ended")
		}
		want := []string{"pi/zai/a: subscription not active", "pi-b/zai/b: subscription not active"}
		if !sameStrings(skipped, want) {
			t.Errorf("skipped %q, want %q", skipped, want)
		}
		wantErr := "quota: no lane at or above its ask line: pi/zai/a: subscription not active; pi-b/zai/b: subscription not active"
		if err.Error() != wantErr {
			t.Errorf("error = %q, want %q", err.Error(), wantErr)
		}
	})

	t.Run("sentinel ends without an entry", func(t *testing.T) {
		b := pickBuiltin(t, "", map[string]error{"pi": fmt.Errorf("acme: %w", ErrNotSubscribed)})
		lane, skipped, warnings, err := PickLane(ctx, b, lanes, askFixed(10))
		if err != nil || lane != lanes[1] || len(warnings) != 0 {
			t.Fatalf("PickLane = %v, %q, %q, %v; want the second lane", lane, skipped, warnings, err)
		}
		if want := []string{"pi/zai/a: subscription not active"}; !sameStrings(skipped, want) {
			t.Fatalf("skipped %q, want %q", skipped, want)
		}
	})

	t.Run("unreadable without an entry is taken", func(t *testing.T) {
		b := pickBuiltin(t, "", map[string]error{"pi": boom})
		lane, skipped, warnings, err := PickLane(ctx, b, lanes, askFixed(10))
		if err != nil || lane != lanes[0] || len(skipped) != 0 {
			t.Fatalf("PickLane = %v, %q, %q, %v; want the first lane", lane, skipped, warnings, err)
		}
		if want := []string{"pi/zai/a: quota unreadable, launching anyway: zai via pi: boom"}; !sameStrings(warnings, want) {
			t.Fatalf("warnings %q, want %q", warnings, want)
		}
	})
}
