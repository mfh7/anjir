package quota

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
)

var testNow = time.Date(2026, 11, 22, 4, 0, 0, 0, time.UTC)

func envSettings(provider, harness string) Settings {
	return Settings{Credentials: map[string]map[string]CredentialSource{
		provider: {harness: {Env: "KEY_" + harness}},
	}}
}

func fakeGetenv(string) string { return "k" }

func TestBuiltinReadOverrideAndNoReader(t *testing.T) {
	ctx := context.Background()
	b := &Builtin{
		Settings: Settings{Cmd: "fake"},
		Run: func(context.Context, []string, []string) (string, error) {
			return "42\n", nil
		},
	}
	for _, lane := range []config.Lane{{Harness: "pi", Model: "deepseek-x"}, {Harness: "claude", Model: "claude-opus"}} {
		r, checked, err := b.Read(ctx, lane)
		if err != nil || !checked || r.Percent != 42 {
			t.Errorf("%v: %+v %v %v", lane, r, checked, err)
		}
	}
	b = &Builtin{}
	_, checked, err := b.Read(ctx, config.Lane{Harness: "pi", Model: "deepseek-x"})
	if !checked || !errors.Is(err, ErrNoReader) || err.Error() != "no quota reader for pi/deepseek-x" {
		t.Errorf("no provider: checked %v err %v", checked, err)
	}
	_, checked, err = b.Read(ctx, config.Lane{Harness: "pi", Model: "zai/glm-5.3"})
	if !checked || !errors.Is(err, ErrNoReader) || err.Error() != "zai: no built-in quota reader yet" {
		t.Errorf("no fetcher: checked %v err %v", checked, err)
	}
}

func TestBuiltinReadFetcherMemo(t *testing.T) {
	calls := 0
	fetch := func(_ context.Context, c Credential) ([]Line, error) {
		calls++
		return []Line{
			{Lane: "zai", Account: c.Account, Window: "5h", Used: 12, Limit: 100, HasUsed: true, Source: "api"},
			{Lane: "zai", Account: c.Account, Window: "1wk", Used: 30, Limit: 100, HasUsed: true, Source: "api"},
		}, nil
	}
	b := &Builtin{
		Settings: envSettings("zai", "pi"),
		Fetchers: map[string]Fetcher{"zai": fetch},
		Getenv:   fakeGetenv,
		Now:      func() time.Time { return testNow },
	}
	ctx := context.Background()
	for _, m := range []string{"zai/glm-5.3", "zai/glm-5.2"} {
		r, checked, err := b.Read(ctx, config.Lane{Harness: "pi", Model: m})
		if err != nil || !checked || r.Percent != 70 {
			t.Fatalf("%s: %+v %v %v", m, r, checked, err)
		}
	}
	if calls != 1 {
		t.Errorf("fetches = %d, want 1", calls)
	}
	_, checked, err := b.Read(ctx, config.Lane{Harness: "opencode", Model: "zai/glm-5.3"})
	if !checked || !errors.Is(err, ErrNoKey) {
		t.Errorf("lookup error: checked %v err %v", checked, err)
	}
}

func TestBuiltinMachineLines(t *testing.T) {
	ctx := context.Background()
	none := (&Builtin{}).Machine(ctx)
	if len(none) != 4 {
		t.Fatalf("lines = %d", len(none))
	}
	for i, lane := range MachineLanes {
		want := FailedLine(lane, "", "no-reader").String()
		if none[i].String() != want {
			t.Errorf("line %d = %q, want %q", i, none[i], want)
		}
	}

	past := testNow.Add(-time.Hour)
	fetch := func(_ context.Context, c Credential) ([]Line, error) {
		return []Line{
			{Lane: "kenari", Account: c.Account, Window: "5h", UsedPct: 10, HasUsedPct: true, Source: "api"},
			{Lane: "kenari", Account: c.Account, Window: "1wk", UsedPct: 20, HasUsedPct: true, Source: "api", Resets: past},
		}, nil
	}
	b := &Builtin{
		Settings: Settings{Credentials: map[string]map[string]CredentialSource{
			"kenari": {"pi": {Env: "A"}, "opencode": {}},
		}},
		Fetchers: map[string]Fetcher{"kenari": fetch},
		Getenv:   fakeGetenv,
		Now:      func() time.Time { return testNow },
	}
	lines := b.Machine(ctx)
	if len(lines) != 6 {
		t.Fatalf("lines = %d: %v", len(lines), lines)
	}
	if lines[2].Account != "opencode" || lines[2].Reason != "no-key" {
		t.Errorf("failed lookup line: %+v", lines[2])
	}
	if lines[3].Account != "pi" || lines[3].State != "ok" || lines[4].State != "expired" {
		t.Errorf("states: %+v %+v", lines[3], lines[4])
	}
	if ExitCode(lines) != 3 {
		t.Errorf("exit code = %d", ExitCode(lines))
	}
}

// TestBuiltinStaleNoteOnce: a rollout reading is stale, it counts, and the one
// note names it once per (provider, account); an api reading is not stale and a
// nil StaleNote reads on.
func TestBuiltinStaleNoteOnce(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	tok := writeFixture(t, filepath.Join(home, "tok.json"), `{"openai":{"access":"c-test"}}`)
	s := Settings{Credentials: map[string]map[string]CredentialSource{
		"openai": {"codex": {File: tok, Token: "openai.access"}},
	}}

	reading := func(source string) Fetcher {
		return func(_ context.Context, c Credential) ([]Line, error) {
			return []Line{
				{Lane: "chatgpt", Account: c.Account, Window: "5h", UsedPct: 40, HasUsedPct: true, ReadAt: testNow, Resets: testNow.Add(time.Hour), Source: source},
				{Lane: "chatgpt", Account: c.Account, Window: "1wk", UsedPct: 70.5, HasUsedPct: true, ReadAt: testNow, Resets: testNow.Add(time.Hour), Source: source},
			}, nil
		}
	}
	newBuiltin := func(source string, notes *[]string) *Builtin {
		return &Builtin{
			Settings: s,
			Fetchers: map[string]Fetcher{"openai": reading(source)},
			Now:      func() time.Time { return testNow },
			StaleNote: func(note string) {
				*notes = append(*notes, note)
			},
		}
	}
	read := func(b *Builtin) {
		t.Helper()
		for _, m := range []string{"gpt-6.1-sol", "gpt-6.1-luna"} {
			r, checked, err := b.Read(ctx, config.Lane{Harness: "codex", Model: m})
			if err != nil || !checked || r.Percent != 30 {
				t.Fatalf("%s: %+v checked %v err %v, want 30 percent", m, r, checked, err)
			}
		}
	}

	var notes []string
	read(newBuiltin("rollout", &notes))
	want := "quota: openai via codex: stale reading from the codex rollout of 2026-11-22T04:00:00Z, used as is"
	if len(notes) != 1 || notes[0] != want {
		t.Fatalf("notes = %q, want one %q", notes, want)
	}

	notes = nil
	read(newBuiltin("api", &notes))
	if len(notes) != 0 {
		t.Fatalf("notes = %q, want none for an api reading", notes)
	}

	quiet := newBuiltin("rollout", &notes)
	quiet.StaleNote = nil
	read(quiet)
}
