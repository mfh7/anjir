package quota

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
)

// statusFetcher answers every read with HTTP status.
func statusFetcher(status int) Fetcher {
	return func(context.Context, Credential) ([]Line, error) {
		return nil, &httpget.StatusError{Code: status}
	}
}

// TestJudgeRefusedOwnLogin: Judge gives Refused only for an HTTP 401 or 403 of
// the lane's own login; a borrowed or table login, and any other status, stay
// Unreadable. The error keeps its text and its status for Reason.
func TestJudgeRefusedOwnLogin(t *testing.T) {
	own := Builtins{"kenari": {"pi": {Env: "KENARI_PI"}}}
	borrowed := Builtins{"kenari": {"pi": {Env: "KENARI_PI", TryFirst: "x"}, "x": {Env: "KENARI_X"}}}
	// x's login file is missing, so the lane falls through to its own entry,
	// which names try_first: pi's openai case, never the harness's own login.
	fellThrough := Builtins{"kenari": {"pi": {Env: "KENARI_PI", TryFirst: "x"}, "x": {File: "/nonexistent/auth.json", Token: "t"}}}
	table := Settings{Credentials: map[string]map[string]CredentialSource{"kenari": {"pi": {Env: "KENARI_T"}}}}
	for _, tc := range []struct {
		name     string
		sources  Builtins
		settings Settings
		status   int
		want     Verdict
	}{
		{"own 401", own, Settings{}, 401, Refused},
		{"own 403", own, Settings{}, 403, Refused},
		{"own 500", own, Settings{}, 500, Unreadable},
		{"own 429", own, Settings{}, 429, Unreadable},
		{"borrowed 401", borrowed, Settings{}, 401, Unreadable},
		{"try_first own entry 401", fellThrough, Settings{}, 401, Unreadable},
		{"table 401", own, table, 401, Unreadable},
	} {
		b := &Builtin{Settings: tc.settings, Sources: tc.sources, Getenv: fakeGetenv, Now: fixedNow,
			Fetchers: map[string]Fetcher{"kenari": statusFetcher(tc.status)}}
		v, _, err := Judge(context.Background(), b, config.Lane{Harness: "pi", Model: "kenari/k1"})
		if v != tc.want {
			t.Errorf("%s: verdict %v (%v), want %v", tc.name, v, err, tc.want)
		}
		wantStatus := 0
		if tc.want == Refused {
			wantStatus = tc.status
		}
		if got := RefusedStatus(err); got != wantStatus {
			t.Errorf("%s: RefusedStatus = %d, want %d", tc.name, got, wantStatus)
		}
		var se *httpget.StatusError
		if !errors.As(err, &se) || Reason(err) != Reason(&httpget.StatusError{Code: tc.status}) {
			t.Errorf("%s: err %v lost its status", tc.name, err)
		}
	}
}

// TestReadHomeRefusedOwnLogin: a claude lane read with its pane's home keys
// on the credential actually read: the home's own profile is the harness's own
// login, refused on a 401 even with an unrelated quota.toml table present; the
// table's credential for that home warns as today.
func TestReadHomeRefusedOwnLogin(t *testing.T) {
	lane := config.Lane{Harness: "claude", Model: "claude-opus"}
	home, other := t.TempDir(), t.TempDir()
	table := func(dir string) Settings {
		return Settings{Credentials: map[string]map[string]CredentialSource{"anthropic": {"claude": {ConfigDirs: []string{dir}}}}}
	}
	for _, tc := range []struct {
		name     string
		settings Settings
		want     int
	}{
		{"built-in profile", Settings{}, 401},
		{"own profile beside an unrelated table", table(other), 401},
		{"the table's credential", table(home), 0},
	} {
		b := &Builtin{Settings: tc.settings, Sources: Builtins{"anthropic": {"claude": {ConfigDirs: []string{home}}}},
			Getenv: fakeGetenv, Now: fixedNow, Fetchers: map[string]Fetcher{"anthropic": statusFetcher(401)}}
		_, _, err := b.ReadHome(context.Background(), lane, home)
		if err == nil || RefusedStatus(err) != tc.want {
			t.Errorf("%s: err %v, want refused status %d", tc.name, err, tc.want)
		}
	}
}

// TestReadCodexRolloutRefused: a 401 to the codex lane's own login is refused
// at a gate though the Codex rollout answers; Machine still shows the rollout,
// and the pi lane that borrows that login still reads it.
func TestReadCodexRolloutRefused(t *testing.T) {
	ctx := context.Background()
	home := openAIHome(t)
	sessions := t.TempDir()
	writeRollout(t, sessions, "rollout-1.jsonl", rolloutLine, testNow.Add(-time.Hour))
	srv := newOpenAIServer(t, http.StatusUnauthorized, "")
	b := openAIBuiltin(home, srv, sessions)

	v, _, err := Judge(ctx, b, config.Lane{Harness: "codex", Model: "gpt-6.1-sol"})
	if v != Refused || RefusedStatus(err) != 401 || err.Error() != "openai via codex: HTTP 401" {
		t.Fatalf("codex lane: verdict %v err %v, want Refused with HTTP 401", v, err)
	}
	if r, _, err := b.Read(ctx, config.Lane{Harness: "pi", Model: "openai/gpt-6.1-sol"}); err != nil || r.Percent != 30 {
		t.Fatalf("pi lane: %+v %v, want the rollout's 30 percent", r, err)
	}
	var rows []string
	for _, l := range b.Machine(ctx) {
		if l.Lane == "openai" {
			rows = append(rows, l.Account+" "+l.Source+" "+l.Reason)
		}
	}
	if len(rows) != 2 || rows[0] != "codex rollout " || rows[1] != "codex rollout " {
		t.Fatalf("machine openai rows = %q, want the two rollout windows of codex", rows)
	}
}

// TestPickLaneSkipsRefused: PickLane skips a refused lane with one line naming
// its status, and with every lane refused the *UnderError is all empty, so no
// quota question opens.
func TestPickLaneSkipsRefused(t *testing.T) {
	r := &fakeReader{percent: map[string]int{"next": 80}, errs: map[string]error{"own": &LoginRefusedError{Status: 403, Err: errors.New("HTTP 403")}}}
	got, skipped, warnings, err := PickLane(context.Background(), r, []config.Lane{{Harness: "codex", Model: "own"}, {Harness: "pi", Model: "next"}}, nil)
	if err != nil || got.Model != "next" || len(warnings) != 0 || len(skipped) != 1 || skipped[0] != "codex/own: not logged in (HTTP 403)" {
		t.Fatalf("PickLane = %+v, %q, %q, %v; want pi/next after one skip", got, skipped, warnings, err)
	}
	_, _, _, err = PickLane(context.Background(), r, []config.Lane{{Harness: "codex", Model: "own"}}, nil)
	var ue *UnderError
	if !errors.As(err, &ue) || !ue.AllEmpty() || err.Error() != "quota: no lane at or above its ask line: codex/own: not logged in (HTTP 403)" {
		t.Fatalf("PickLane of one refused lane: %v, want an all-empty *UnderError", err)
	}
}
