package quota

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
)

// quotaServer answers every request with one fixture body and records the calls
// and the Authorization header it saw.
type quotaServer struct {
	srv   *httptest.Server
	mu    sync.Mutex
	calls int
	auth  string
}

func newQuotaServer(t *testing.T, body string) *quotaServer {
	t.Helper()
	s := &quotaServer{}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.calls++
		s.auth = r.Header.Get("Authorization")
		s.mu.Unlock()
		io.WriteString(w, body)
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *quotaServer) seen() (int, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls, s.auth
}

// kenariBody is the shape kenari.id answers with, in fake values: a month and a
// week window.
const kenariBody = `{"plan":{"windows":{
	"month":{"budget_rp":1000,"used_rp":100,"remaining_rp":900,"resets_at":"2026-12-01T00:00:00Z"},
	"week":{"budget_rp":1000,"used_rp":600,"remaining_rp":400,"resets_at":"2026-12-01T00:00:00Z"}}}}`

// zaiBody is the shape api.z.ai answers with, in fake values: a 5 hour and a
// week window.
const zaiBody = `{"data":{"limits":[
	{"type":"tokens","unit":3,"number":5,"usage":2000,"currentValue":1935,"remaining":65,"percentage":97,"nextResetTime":1796083200000},
	{"type":"tokens","unit":6,"number":1,"usage":100,"currentValue":10,"remaining":90,"percentage":10,"nextResetTime":1796083200000}],
	"level":"test"}}`

func TestKenariFetcherLines(t *testing.T) {
	ctx := context.Background()
	srv := newQuotaServer(t, kenariBody)
	lines, err := KenariFetcher(srv.srv.Client(), srv.srv.URL)(ctx, Credential{Provider: "kenari", Harness: "pi", Account: "pi", Token: "k-test"})
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0].Window != "1mo" || lines[1].Window != "1wk" {
		t.Fatalf("windows = %v, want 1mo and 1wk", lines)
	}
	week := lines[1]
	if week.Lane != "kenari" || week.Account != "pi" || week.Source != "api" {
		t.Fatalf("line = %+v, want lane kenari, account pi, source api", week)
	}
	if !week.HasUsedPct || week.UsedPct != 60 || !week.HasRemaining || week.RemainingRp != 400 {
		t.Fatalf("line = %+v, want used_pct 60 and remaining_rp 400", week)
	}
	if week.ReadAt.IsZero() {
		t.Fatal("ReadAt is zero, want the time of the read")
	}
	if calls, auth := srv.seen(); calls != 1 || auth != "Bearer k-test" {
		t.Fatalf("server saw %d calls with Authorization %q, want one with Bearer k-test", calls, auth)
	}

	line := judge(lines, testNow)[1]
	line.ReadAt = testNow
	want := "lane=kenari account=pi window=1wk used_pct=60.0 remaining_rp=400 resets=2026-12-01T00:00:00Z read_at=2026-11-22T04:00:00Z source=api state=ok"
	if got := line.String(); got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}

	// 57 of 100 used leaves 43, not 44: the percent is multiplied first.
	srv = newQuotaServer(t, `{"plan":{"windows":{"week":{"used_rp":57,"remaining_rp":43}}}}`)
	lines, err = KenariFetcher(srv.srv.Client(), srv.srv.URL)(ctx, Credential{Account: "pi", Token: "k-test"})
	if err != nil {
		t.Fatal(err)
	}
	r, _, err := Left(judge(lines, testNow))
	if err != nil {
		t.Fatal(err)
	}
	if r.Percent != 43 {
		t.Fatalf("Percent = %d, want 43", r.Percent)
	}
}

func TestZaiFetcherLines(t *testing.T) {
	ctx := context.Background()
	srv := newQuotaServer(t, zaiBody)
	lines, err := ZaiFetcher(srv.srv.Client(), srv.srv.URL)(ctx, Credential{Provider: "zai", Harness: "pi", Account: "pi", Token: "z-test"})
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0].Window != "5h" || lines[1].Window != "1wk" {
		t.Fatalf("windows = %v, want 5h and 1wk", lines)
	}
	five := lines[0]
	if five.Lane != "zai" || five.Account != "pi" || five.Source != "api" {
		t.Fatalf("line = %+v, want lane zai, account pi, source api", five)
	}
	if !five.HasUsed || five.Used != 1935 || five.Limit != 2000 {
		t.Fatalf("line = %+v, want used 1935 of limit 2000", five)
	}
	if five.ReadAt.IsZero() {
		t.Fatal("ReadAt is zero, want the time of the read")
	}
	if calls, auth := srv.seen(); calls != 1 || auth != "z-test" {
		t.Fatalf("server saw %d calls with Authorization %q, want one with the bare key", calls, auth)
	}

	line := judge(lines, testNow)[0]
	line.ReadAt = testNow
	want := "lane=zai account=pi window=5h used=1935 limit=2000 resets=2026-12-01T00:00:00Z read_at=2026-11-22T04:00:00Z source=api state=ok"
	if got := line.String(); got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}
}

func TestNewBuiltinReadsPiLane(t *testing.T) {
	home := t.TempDir()
	writePiModels(t, home, `{"providers":{"zai":{"apiKey":"$ZK"}}}`)
	srv := newQuotaServer(t, zaiBody)
	b := NewBuiltin(home, Settings{})
	b.Getenv = func(name string) string {
		if name == "ZK" {
			return "z-test"
		}
		return ""
	}
	b.Now = func() time.Time { return testNow }
	b.Fetchers = map[string]Fetcher{"zai": ZaiFetcher(srv.srv.Client(), srv.srv.URL)}

	ctx := context.Background()
	r, checked, err := b.Read(ctx, config.Lane{Harness: "pi", Model: "zai/glm-5.3"})
	if err != nil || !checked || r.Percent != 4 {
		t.Fatalf("glm-5.3: %+v checked %v err %v, want 4 percent", r, checked, err)
	}
	if calls, auth := srv.seen(); calls != 1 || auth != "z-test" {
		t.Fatalf("server saw %d calls with Authorization %q, want one with pi's key", calls, auth)
	}
	r, checked, err = b.Read(ctx, config.Lane{Harness: "pi", Model: "zai/glm-5-turbo"})
	if err != nil || !checked || r.Percent != 4 {
		t.Fatalf("glm-5-turbo: %+v checked %v err %v, want 4 percent", r, checked, err)
	}
	if calls, _ := srv.seen(); calls != 1 {
		t.Fatalf("server saw %d calls, want the memo to keep it at one", calls)
	}
}

func TestNewBuiltinNoCrossHarness(t *testing.T) {
	home := t.TempDir()
	writePiModels(t, home, `{"providers":{"zai":{"apiKey":"$ZK"}}}`)
	srv := newQuotaServer(t, zaiBody)
	b := NewBuiltin(home, Settings{})
	b.Getenv = func(string) string { return "z-test" }
	b.Now = func() time.Time { return testNow }
	b.Fetchers = map[string]Fetcher{"zai": ZaiFetcher(srv.srv.Client(), srv.srv.URL)}

	_, checked, err := b.Read(context.Background(), config.Lane{Harness: "opencode", Model: "zai/glm-5.3"})
	if !checked || !errors.Is(err, ErrNoKey) {
		t.Fatalf("opencode: checked %v err %v, want ErrNoKey", checked, err)
	}
	if !strings.Contains(err.Error(), "[credential.zai.opencode]") {
		t.Fatalf("opencode: %v, want the missing table named", err)
	}
	if calls, _ := srv.seen(); calls != 0 {
		t.Fatalf("server saw %d calls, want none: another harness's key was used", calls)
	}
}

// openAIBody is the shape wham/usage answers with, in fake values: a 5 hour and
// a week window, the week one written first.
const openAIBody = `{"plan_type":"plus","rate_limit":{
	"secondary_window":{"used_percent":70.5,"limit_window_seconds":604800,"reset_at":1796083200},
	"primary_window":{"used_percent":40,"limit_window_seconds":18000,"reset_at":1796083200}}}`

// piAuthDoc is pi's own openai login, in fake values, and codexAuthDoc is the
// Codex CLI's. The expiry is far in the future so no clock makes it expired.
const (
	piAuthDoc    = `{"openai":{"type":"oauth","access":"p-test","expires":4102444800000}}`
	codexAuthDoc = `{"tokens":{"access_token":"c-test","account_id":"acct-test"}}`
)

// rolloutLine is one Codex rollout line holding the rate_limits record. It is
// one line on purpose: a rollout line is one JSON object.
const rolloutLine = `{"timestamp":"2026-11-22T03:00:00Z","payload":{"rate_limits":{"primary":{"used_percent":40,"window_minutes":300,"resets_at":1796083200},"secondary":{"used_percent":70.5,"window_minutes":10080,"resets_at":1796083200}}}}`

// openAICall is one request the fake usage endpoint saw.
type openAICall struct {
	auth string
	acct []string
}

// openAIServer answers every request with one status and body, and records the
// Authorization and ChatGPT-Account-Id header of each call.
type openAIServer struct {
	srv   *httptest.Server
	mu    sync.Mutex
	calls []openAICall
}

func newOpenAIServer(t *testing.T, status int, body string) *openAIServer {
	t.Helper()
	s := &openAIServer{}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.calls = append(s.calls, openAICall{auth: r.Header.Get("Authorization"), acct: r.Header.Values("ChatGPT-Account-Id")})
		s.mu.Unlock()
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	t.Cleanup(s.srv.Close)
	return s
}

// seen returns a copy of the calls the server saw.
func (s *openAIServer) seen() []openAICall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]openAICall(nil), s.calls...)
}

// writeRollout writes one rollout file under sessions with the given mtime and
// returns that mtime in whole seconds, UTC.
func writeRollout(t *testing.T, sessions, name, line string, mod time.Time) time.Time {
	t.Helper()
	dir := filepath.Join(sessions, "2026", "11", "22")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mod, mod); err != nil {
		t.Fatal(err)
	}
	return mod.UTC().Truncate(time.Second)
}

// openAIHome writes both logins under a temp home and returns it.
func openAIHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	writePiAuth(t, home, piAuthDoc)
	writeCodexAuth(t, home, codexAuthDoc)
	return home
}

// openAIBuiltin is a built-in reader of home whose openai fetcher answers from
// srv and whose clock is testNow.
func openAIBuiltin(home string, srv *openAIServer, sessions string) *Builtin {
	b := NewBuiltin(home, Settings{})
	b.Now = func() time.Time { return testNow }
	b.Fetchers = map[string]Fetcher{"openai": OpenAIFetcher(srv.srv.Client(), srv.srv.URL, sessions)}
	return b
}

func TestOpenAIFetcherLines(t *testing.T) {
	ctx := context.Background()
	srv := newOpenAIServer(t, http.StatusOK, openAIBody)
	lines, err := OpenAIFetcher(srv.srv.Client(), srv.srv.URL, "")(ctx, Credential{Provider: "openai", Harness: "pi", Account: "pi", Token: "o-test"})
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0].Window != "5h" || lines[1].Window != "1wk" {
		t.Fatalf("windows = %v, want 5h and 1wk", lines)
	}
	five := lines[0]
	if five.Lane != "chatgpt" || five.Account != "pi" || five.Source != "api" || !five.HasUsedPct || five.UsedPct != 40 {
		t.Fatalf("line = %+v, want lane chatgpt, account pi, source api, used_pct 40", five)
	}
	if five.ReadAt.IsZero() {
		t.Fatal("ReadAt is zero, want the time of the read")
	}

	line := judge(lines, testNow)[0]
	line.ReadAt = testNow
	want := "lane=chatgpt account=pi window=5h used_pct=40.0 resets=2026-12-01T00:00:00Z read_at=2026-11-22T04:00:00Z source=api state=ok"
	if got := line.String(); got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}

	// The week window is the fuller one: 70.5 used leaves 30.
	r, stale, err := Left(judge(lines, testNow))
	if err != nil || stale || r.Percent != 30 {
		t.Fatalf("%+v stale %v err %v, want 30 percent from the api", r, stale, err)
	}

	calls := srv.seen()
	if len(calls) != 1 || calls[0].auth != "Bearer o-test" {
		t.Fatalf("server saw %+v, want one call with Bearer o-test", calls)
	}
	if len(calls[0].acct) != 0 {
		t.Fatalf("server saw account header %v, want none for a credential without one", calls[0].acct)
	}
}

func TestOpenAIFetcherRolloutCodexOnly(t *testing.T) {
	ctx := context.Background()
	sessions := t.TempDir()
	mod := time.Date(2026, 11, 22, 3, 30, 0, 0, time.UTC)
	writeRollout(t, sessions, "rollout-1.jsonl", rolloutLine, mod)
	srv := newOpenAIServer(t, http.StatusUnauthorized, "")
	fetch := OpenAIFetcher(srv.srv.Client(), srv.srv.URL, sessions)

	// The codex lane falls back to its own rollout, a stale reading.
	lines, err := fetch(ctx, Credential{Provider: "openai", Harness: "codex", Account: "codex", Token: "c-test"})
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0].Source != "rollout" || !lines[0].ReadAt.Equal(mod) || lines[0].Account != "codex" {
		t.Fatalf("lines = %+v, want two rollout lines read at %v on account codex", lines, mod)
	}
	if state := judge(lines, testNow)[0].State; state != "stale" {
		t.Fatalf("state = %q, want stale", state)
	}

	// A pi lane never reads the rollout: the GET error is its answer.
	_, err = fetch(ctx, Credential{Provider: "openai", Harness: "pi", Account: "pi", Token: "p-test"})
	var se *httpget.StatusError
	if !errors.As(err, &se) || se.Code != http.StatusUnauthorized {
		t.Fatalf("pi lane: %v, want the 401 and no rollout", err)
	}

	// No rollout at all leaves the API error.
	_, err = OpenAIFetcher(srv.srv.Client(), srv.srv.URL, t.TempDir())(ctx, Credential{Provider: "openai", Harness: "codex", Account: "codex", Token: "c-test"})
	if !errors.As(err, &se) || Reason(err) != "HTTP 401" {
		t.Fatalf("codex lane without a rollout: %v, want the API error", err)
	}

	// A rollout of the wrong shape is the more specific cause.
	bad := t.TempDir()
	writeRollout(t, bad, "rollout-2.jsonl", `{"payload":{"rate_limits":{"primary":5}}}`, mod)
	_, err = OpenAIFetcher(srv.srv.Client(), srv.srv.URL, bad)(ctx, Credential{Provider: "openai", Harness: "codex", Account: "codex", Token: "c-test"})
	if !errors.Is(err, httpget.ErrShape) || Reason(err) != "parse" {
		t.Fatalf("codex lane with a broken rollout: %v, want the shape error", err)
	}
}

func TestNewBuiltinReadsOpenAILanes(t *testing.T) {
	home := openAIHome(t)
	srv := newOpenAIServer(t, http.StatusOK, openAIBody)
	ctx := context.Background()

	// The Codex login comes first for a pi lane, so both lanes share one GET.
	b := openAIBuiltin(home, srv, "")
	for _, lane := range []config.Lane{
		{Harness: "pi", Model: "openai/gpt-6.1-sol"},
		{Harness: "codex", Model: "gpt-6.1-sol"},
	} {
		r, checked, err := b.Read(ctx, lane)
		if err != nil || !checked || r.Percent != 30 {
			t.Fatalf("%s/%s: %+v checked %v err %v, want 30 percent", lane.Harness, lane.Model, r, checked, err)
		}
	}
	calls := srv.seen()
	if len(calls) != 1 {
		t.Fatalf("server saw %d calls, want one shared request", len(calls))
	}
	if calls[0].auth != "Bearer c-test" || len(calls[0].acct) != 1 || calls[0].acct[0] != "acct-test" {
		t.Fatalf("server saw %+v, want the codex login", calls)
	}

	// The machine rows name the login each lane read with.
	m := openAIBuiltin(home, srv, "")
	var rows []Line
	for _, l := range m.Machine(ctx) {
		if l.Lane == "chatgpt" && l.Window == "5h" {
			rows = append(rows, l)
		}
	}
	if len(rows) != 2 || rows[0].Account != "codex" || rows[1].Account != "pi:codex-login" {
		t.Fatalf("rows = %+v, want codex then pi:codex-login", rows)
	}
	if rows[0].UsedPct != 40 || rows[1].UsedPct != 40 {
		t.Fatalf("rows = %+v, want the same 5h reading on both", rows)
	}
	if got := len(srv.seen()); got != 2 {
		t.Fatalf("server saw %d calls, want the second Builtin's one", got)
	}

	borrowed := rows[1]
	borrowed.ReadAt = testNow
	want := "lane=chatgpt account=pi:codex-login window=5h used_pct=40.0 resets=2026-12-01T00:00:00Z read_at=2026-11-22T04:00:00Z source=api state=ok"
	if got := borrowed.String(); got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}

	// The default fetchers cover the three providers that have a reader.
	fetchers := DefaultFetchers(home)
	if len(fetchers) != 3 || fetchers["kenari"] == nil || fetchers["openai"] == nil || fetchers["zai"] == nil {
		t.Fatalf("fetchers = %v, want kenari, openai and zai", fetchers)
	}
}

func TestNewBuiltinPiLaneCodexLogin401(t *testing.T) {
	home := openAIHome(t)
	srv := newOpenAIServer(t, http.StatusUnauthorized, "")
	ctx := context.Background()
	b := openAIBuiltin(home, srv, "")

	// The borrowed login's 401 is the pi lane's one error, and it is memoised.
	_, checked, err := b.Read(ctx, config.Lane{Harness: "pi", Model: "openai/gpt-6.1-sol"})
	if !checked || err == nil {
		t.Fatalf("checked %v err %v, want the failed read", checked, err)
	}
	var se *httpget.StatusError
	if !errors.As(err, &se) || se.Code != http.StatusUnauthorized {
		t.Fatalf("err = %v, want the 401", err)
	}
	if want := "openai via pi, read with the codex login: HTTP 401"; err.Error() != want {
		t.Fatalf("err = %q, want %q", err.Error(), want)
	}
	texts := []string{err.Error()}
	if calls := srv.seen(); len(calls) != 1 || calls[0].auth != "Bearer c-test" ||
		len(calls[0].acct) != 1 || calls[0].acct[0] != "acct-test" {
		t.Fatalf("server saw %+v, want one call with the codex login", calls)
	}

	// A codex lane read afterwards is the same memoised failure: no second GET.
	_, _, err = b.Read(ctx, config.Lane{Harness: "codex", Model: "gpt-6.1-sol"})
	if err == nil {
		t.Fatal("codex lane: got no error, want the memoised 401")
	}
	texts = append(texts, err.Error())
	if calls := srv.seen(); len(calls) != 1 {
		t.Fatalf("server saw %d calls, want no GET after a 401", len(calls))
	}

	var failed *Line
	for _, l := range b.Machine(ctx) {
		if l.Lane == "chatgpt" && l.Account == "pi:codex-login" && l.Window == "5h" {
			row := l
			failed = &row
		}
	}
	if failed == nil {
		t.Fatal("no chatgpt row on account pi:codex-login")
	}
	want := `lane=chatgpt account=pi:codex-login window=5h used_pct=- resets=- read_at=- source=- state=unknown reason="HTTP 401"`
	if got := failed.String(); got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}

	// A stale reading through the Codex login names itself once.
	sessions := t.TempDir()
	mod := writeRollout(t, sessions, "rollout-1.jsonl", rolloutLine, time.Date(2026, 11, 22, 3, 30, 0, 0, time.UTC))
	fresh := openAIBuiltin(home, srv, sessions)
	var notes []string
	fresh.StaleNote = func(note string) { notes = append(notes, note) }
	_, checked, err = fresh.Read(ctx, config.Lane{Harness: "pi", Model: "openai/gpt-6.1-sol"})
	if err != nil || !checked {
		t.Fatalf("stale read: checked %v err %v, want a reading", checked, err)
	}
	if len(notes) != 1 {
		t.Fatalf("notes = %q, want one stale note", notes)
	}
	wantNote := "quota: openai via pi, read with the codex login: stale reading from the codex rollout of " +
		mod.Format(machineTimeLayout) + ", used as is"
	if notes[0] != wantNote {
		t.Fatalf("note = %q, want %q", notes[0], wantNote)
	}

	texts = append(append(texts, notes...), failed.String())
	for _, text := range texts {
		if !noSecret(text, "p-test", "c-test", "acct-test") {
			t.Fatalf("text %q holds a login value", text)
		}
	}
}

func TestNewBuiltinPiLaneOwnEntry(t *testing.T) {
	ctx := context.Background()

	// No Codex login: pi's own entry is read, and it sends no account header.
	home := t.TempDir()
	writePiAuth(t, home, piAuthDoc)
	srv := newOpenAIServer(t, http.StatusOK, openAIBody)
	r, checked, err := openAIBuiltin(home, srv, "").Read(ctx, config.Lane{Harness: "pi", Model: "openai/gpt-6.1-sol"})
	if err != nil || !checked || r.Percent != 30 {
		t.Fatalf("%+v checked %v err %v, want 30 percent from pi's entry", r, checked, err)
	}
	calls := srv.seen()
	if len(calls) != 1 || calls[0].auth != "Bearer p-test" || len(calls[0].acct) != 0 {
		t.Fatalf("server saw %+v, want one call with pi's token and no account header", calls)
	}

	// A 401 from pi's own entry is the lane's one warning, with no borrow text.
	denied := newOpenAIServer(t, http.StatusUnauthorized, "")
	_, _, err = openAIBuiltin(home, denied, "").Read(ctx, config.Lane{Harness: "pi", Model: "openai/gpt-6.1-sol"})
	if err == nil || err.Error() != "openai via pi: HTTP 401" {
		t.Fatalf("err = %v, want %q", err, "openai via pi: HTTP 401")
	}
	if calls := denied.seen(); len(calls) != 1 {
		t.Fatalf("server saw %d calls, want one", len(calls))
	}
	if !noSecret(err.Error(), "p-test") {
		t.Fatalf("err = %q, want no login value", err.Error())
	}

	// A quota.toml table wins whole over both logins.
	table := t.TempDir()
	writePiAuth(t, table, piAuthDoc)
	writeCodexAuth(t, table, codexAuthDoc)
	tok := writeFixture(t, filepath.Join(table, "tok.json"), `{"openai":{"access":"t-test"}}`)
	s := Settings{Credentials: map[string]map[string]CredentialSource{
		"openai": {"pi": {File: tok, Token: "openai.access"}},
	}}
	own := newOpenAIServer(t, http.StatusOK, openAIBody)
	b := NewBuiltin(table, s)
	b.Now = func() time.Time { return testNow }
	b.Fetchers = map[string]Fetcher{"openai": OpenAIFetcher(own.srv.Client(), own.srv.URL, "")}
	if r, checked, err = b.Read(ctx, config.Lane{Harness: "pi", Model: "openai/gpt-6.1-sol"}); err != nil || !checked || r.Percent != 30 {
		t.Fatalf("table: %+v checked %v err %v, want 30 percent", r, checked, err)
	}
	calls = own.seen()
	if len(calls) != 1 || calls[0].auth != "Bearer t-test" || len(calls[0].acct) != 0 {
		t.Fatalf("server saw %+v, want one call with the table's token", calls)
	}

	m := NewBuiltin(table, s)
	m.Now = func() time.Time { return testNow }
	m.Fetchers = map[string]Fetcher{"openai": OpenAIFetcher(own.srv.Client(), own.srv.URL, "")}
	var piRow *Line
	for _, l := range m.Machine(ctx) {
		if l.Lane == "chatgpt" && l.Account == "pi" && l.Window == "5h" {
			row := l
			piRow = &row
		}
	}
	if piRow == nil || piRow.UsedPct != 40 {
		t.Fatalf("pi row = %+v, want the table's reading on account pi", piRow)
	}
	for _, c := range own.seen() {
		if c.auth == "Bearer p-test" {
			t.Fatalf("server saw %+v, want pi's own entry unused behind the table", own.seen())
		}
	}

	// Neither login: the pi lane names pi's file only, and no request is made.
	empty := t.TempDir()
	none := newOpenAIServer(t, http.StatusOK, openAIBody)
	_, checked, err = openAIBuiltin(empty, none, "").Read(ctx, config.Lane{Harness: "pi", Model: "openai/gpt-6.1-sol"})
	if !checked || !errors.Is(err, ErrNoKey) {
		t.Fatalf("checked %v err %v, want ErrNoKey", checked, err)
	}
	if piFile := filepath.Join(empty, ".pi", "agent", "auth.json"); !strings.Contains(err.Error(), piFile) {
		t.Fatalf("err = %v, want it to name %s", err, piFile)
	}
	if strings.Contains(err.Error(), ".codex") {
		t.Fatalf("err = %v, want no codex path", err)
	}
	if calls := none.seen(); len(calls) != 0 {
		t.Fatalf("server saw %d calls, want none", len(calls))
	}
	if !noSecret(err.Error(), "p-test", "c-test", "t-test", "acct-test") {
		t.Fatalf("err = %q, want no login value", err.Error())
	}
}

func TestNewBuiltinPiLaneCodexLoginBroken(t *testing.T) {
	home := t.TempDir()
	writePiAuth(t, home, piAuthDoc)
	codexFile := writeCodexAuth(t, home, `{`)
	srv := newOpenAIServer(t, http.StatusOK, openAIBody)
	ctx := context.Background()
	b := openAIBuiltin(home, srv, "")

	// The broken Codex login is the lane's one error: pi's entry is not tried.
	_, checked, err := b.Read(ctx, config.Lane{Harness: "pi", Model: "openai/gpt-6.1-sol"})
	if !checked || err == nil {
		t.Fatalf("checked %v err %v, want the broken login's error", checked, err)
	}
	const prefix = "openai via pi, read with the codex login: "
	if !strings.HasPrefix(err.Error(), prefix) {
		t.Fatalf("err = %q, want the %q prefix", err.Error(), prefix)
	}
	if !strings.Contains(err.Error(), codexFile) || strings.Contains(err.Error(), "openai.access") {
		t.Fatalf("err = %q, want the codex file named and pi's entry not read", err.Error())
	}
	if calls := srv.seen(); len(calls) != 0 {
		t.Fatalf("server saw %d calls, want none", len(calls))
	}

	var row *Line
	for _, l := range b.Machine(ctx) {
		if l.Lane == "chatgpt" && l.Account == "pi:codex-login" && l.Window == "5h" {
			failed := l
			row = &failed
		}
	}
	if row == nil || row.Reason != "no-key" {
		t.Fatalf("row = %+v, want the borrowed login's no-key row", row)
	}
	if !noSecret(err.Error(), "p-test", "c-test", "acct-test") {
		t.Fatalf("err = %q, want no login value", err.Error())
	}
}

// TestNewBuiltinCodexTableIsolation: a [credential.openai.codex] table is its
// own source. It never feeds a pi lane, and it never shares a fetch with the
// built-in Codex login, whichever lane reads first.
func TestNewBuiltinCodexTableIsolation(t *testing.T) {
	ctx := context.Background()
	home := openAIHome(t)
	tok := writeFixture(t, filepath.Join(home, "tok.json"), `{"openai":{"access":"t-test"}}`)
	s := Settings{Credentials: map[string]map[string]CredentialSource{
		"openai": {"codex": {File: tok, Token: "openai.access"}},
	}}
	srv := newOpenAIServer(t, http.StatusOK, openAIBody)
	builtin := func() *Builtin {
		b := NewBuiltin(home, s)
		b.Now = func() time.Time { return testNow }
		b.Fetchers = map[string]Fetcher{"openai": OpenAIFetcher(srv.srv.Client(), srv.srv.URL, "")}
		return b
	}
	tokens := func() []string {
		var out []string
		for _, c := range srv.seen() {
			out = append(out, c.auth)
		}
		return out
	}
	read := func(b *Builtin, harness, model string) {
		t.Helper()
		if _, checked, err := b.Read(ctx, config.Lane{Harness: harness, Model: model}); err != nil || !checked {
			t.Fatalf("%s: checked %v err %v", harness, checked, err)
		}
	}

	// The codex lane first: its own token, then the built-in login for pi.
	b := builtin()
	read(b, "codex", "gpt-6.1-sol")
	read(b, "pi", "openai/gpt-6.1-sol")
	if got := tokens(); len(got) != 2 || got[0] != "Bearer t-test" || got[1] != "Bearer c-test" {
		t.Fatalf("codex first: server saw %v, want the table's token then the Codex login", got)
	}

	// The pi lane first: the built-in login for it, then the table for codex.
	srv.calls = nil
	b = builtin()
	read(b, "pi", "openai/gpt-6.1-sol")
	read(b, "codex", "gpt-6.1-sol")
	if got := tokens(); len(got) != 2 || got[0] != "Bearer c-test" || got[1] != "Bearer t-test" {
		t.Fatalf("pi first: server saw %v, want the Codex login then the table's token", got)
	}

	// The machine rows keep the same two sources apart.
	srv.calls = nil
	m := builtin()
	var rows []Line
	for _, l := range m.Machine(ctx) {
		if l.Lane == "chatgpt" && l.Window == "5h" {
			rows = append(rows, l)
		}
	}
	if len(rows) != 2 || rows[0].Account != "codex" || rows[1].Account != "pi:codex-login" {
		t.Fatalf("rows = %+v, want codex then pi:codex-login", rows)
	}
	if got := tokens(); len(got) != 2 || got[0] != "Bearer t-test" || got[1] != "Bearer c-test" {
		t.Fatalf("machine: server saw %v, want the table's token then the Codex login", got)
	}
}
