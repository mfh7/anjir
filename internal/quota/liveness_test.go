package quota

import (
	"context"
	"errors"
	"fmt"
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
	"github.com/mfh7/anjir/v2/internal/quota/internal/liveness"
)

// activeProfileBody is a profile the gate may read usage for: the plan is
// active, whatever Max and Pro say.
const activeProfileBody = `{"organization":{"subscription_status":"active"},"account":{"has_claude_max":false,"has_claude_pro":false}}`

// canceledProfileBody is a profile v1's R1 rule calls not usable: a canceled
// subscription without Max or Pro.
const canceledProfileBody = `{"organization":{"subscription_status":"canceled"},"account":{"has_claude_max":false,"has_claude_pro":false}}`

// gateAnswer is what the profile endpoint says about one token.
type gateAnswer struct {
	status int
	body   string
}

// gateServer answers /profile per token and /usage with claudeBody, and counts
// the GETs of each path with their Authorization headers.
type gateServer struct {
	srv      *httptest.Server
	mu       sync.Mutex
	profile  map[string]gateAnswer
	profGot  int
	profAuth []string
	useGot   int
	useAuth  []string
}

func newGateServer(t *testing.T) *gateServer {
	t.Helper()
	s := &gateServer{profile: map[string]gateAnswer{}}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		switch r.URL.Path {
		case "/profile":
			s.profGot++
			auth := r.Header.Get("Authorization")
			s.profAuth = append(s.profAuth, auth)
			a, ok := s.profile[auth]
			if !ok {
				http.Error(w, "no profile answer for this token", http.StatusNotFound)
				return
			}
			w.WriteHeader(a.status)
			io.WriteString(w, a.body)
		case "/usage":
			s.useGot++
			s.useAuth = append(s.useAuth, r.Header.Get("Authorization"))
			io.WriteString(w, claudeBody)
		default:
			http.Error(w, "unexpected path", http.StatusNotFound)
		}
	}))
	t.Cleanup(s.srv.Close)
	return s
}

// setProfile answers the next reads of token with a.
func (s *gateServer) setProfile(token string, a gateAnswer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.profile["Bearer "+token] = a
}

// counts returns the profile and usage GETs seen so far.
func (s *gateServer) counts() (int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.profGot, s.useGot
}

// gatedBuiltin returns the built-in reader of home whose anthropic fetcher is
// the gated one against srv, with the gate's clock at testNow and its liveness
// file under a temp dir.
func gatedBuiltin(t *testing.T, home string, s Settings, srv *gateServer) *Builtin {
	t.Helper()
	kc := newClaudeKeychain()
	b := NewBuiltin(home, s)
	b.Now = func() time.Time { return testNow }
	b.Fetchers["anthropic"] = AnthropicGatedFetcher(srv.srv.Client(), srv.srv.URL+"/usage",
		filepath.Join(home, ".claude"), kc.read,
		ClaudeGate{Client: srv.srv.Client(), URL: srv.srv.URL + "/profile",
			Path: filepath.Join(t.TempDir(), "lane-liveness.json"),
			Now:  func() time.Time { return testNow }})
	return b
}

// TestAnthropicGatedFetcherUsable: an active profile lets the usage through,
// one profile GET and one usage GET, and the answer is cached for the gate's
// path so a second fetcher skips the profile.
func TestAnthropicGatedFetcherUsable(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	writeClaudeLogin(t, dir, "f-test", time.Now().Add(time.Hour))
	srv := newGateServer(t)
	srv.setProfile("f-test", gateAnswer{http.StatusOK, activeProfileBody})
	kc := newClaudeKeychain()
	path := filepath.Join(t.TempDir(), "lane-liveness.json")
	fetch := AnthropicGatedFetcher(srv.srv.Client(), srv.srv.URL+"/usage", dir, kc.read,
		ClaudeGate{Client: srv.srv.Client(), URL: srv.srv.URL + "/profile", Path: path,
			Now: func() time.Time { return testNow }})

	lines, err := fetch(ctx, Credential{Provider: "anthropic", Harness: "claude", Account: "claude:a", ConfigDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0].Window != "5h" || lines[0].UsedPct != 9 ||
		lines[1].Window != "1wk" || lines[1].UsedPct != 35.5 {
		t.Fatalf("lines = %+v, want the 5h and 1wk windows of claudeBody", lines)
	}
	prof, use := srv.counts()
	if prof != 1 || use != 1 {
		t.Fatalf("server saw %d profile and %d usage GETs, want one of each", prof, use)
	}
	if got := srv.profAuth[0]; got != "Bearer f-test" || srv.useAuth[0] != "Bearer f-test" {
		t.Fatalf("auth headers = %q %q, want the profile's login on both", srv.profAuth[0], srv.useAuth[0])
	}
	e, ok := liveness.Load(path)["claude:"+filepath.Clean(dir)]
	if !ok || !e.Usable || !e.CheckedAt.Equal(testNow) {
		t.Fatalf("liveness entry = %+v ok %v, want usable at %v", e, ok, testNow)
	}

	// A second fetcher on the same path skips the profile GET.
	fetch2 := AnthropicGatedFetcher(srv.srv.Client(), srv.srv.URL+"/usage", dir, kc.read,
		ClaudeGate{Client: srv.srv.Client(), URL: srv.srv.URL + "/profile", Path: path,
			Now: func() time.Time { return testNow }})
	if _, err := fetch2(ctx, Credential{Provider: "anthropic", Harness: "claude", Account: "claude:a", ConfigDir: dir}); err != nil {
		t.Fatal(err)
	}
	prof, use = srv.counts()
	if prof != 1 || use != 2 {
		t.Fatalf("after the second fetch: %d profile and %d usage GETs, want 1 and 2", prof, use)
	}
}

// TestAnthropicGatedFetcherNotUsable: a canceled profile stops the fetch before
// the usage GET, with the account and the profile's reason named and no token
// in the text.
func TestAnthropicGatedFetcherNotUsable(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	writeClaudeLogin(t, dir, "f-test", time.Now().Add(time.Hour))
	srv := newGateServer(t)
	srv.setProfile("f-test", gateAnswer{http.StatusOK, canceledProfileBody})
	kc := newClaudeKeychain()
	fetch := AnthropicGatedFetcher(srv.srv.Client(), srv.srv.URL+"/usage", dir, kc.read,
		ClaudeGate{Client: srv.srv.Client(), URL: srv.srv.URL + "/profile",
			Path: filepath.Join(t.TempDir(), "lane-liveness.json"),
			Now:  func() time.Time { return testNow }})

	_, err := fetch(ctx, Credential{Provider: "anthropic", Harness: "claude", Account: "claude:a", ConfigDir: dir})
	if !errors.Is(err, ErrNotUsable) {
		t.Fatalf("err = %v, want ErrNotUsable", err)
	}
	var nu *NotUsableError
	if !errors.As(err, &nu) || nu.Account != "claude:a" || nu.Reason != "subscription_status=canceled" {
		t.Fatalf("errors.As = %+v, want claude:a with subscription_status=canceled", nu)
	}
	want := "claude:a is not usable (subscription_status=canceled, checked 2026-11-22T04:00:00Z)"
	if err.Error() != want {
		t.Fatalf("err = %q, want %q", err.Error(), want)
	}
	if prof, use := srv.counts(); prof != 1 || use != 0 {
		t.Fatalf("server saw %d profile and %d usage GETs, want 1 and 0", prof, use)
	}
	if strings.Contains(err.Error(), "f-test") {
		t.Fatalf("err = %q, want no token in the text", err.Error())
	}
}

// TestAnthropicGatedFetcherFailOpen: no definite profile answer, whatever its
// cause, reads the usage and writes nothing; a not usable cached entry stands
// even while the profile endpoint is down.
func TestAnthropicGatedFetcherFailOpen(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	writeClaudeLogin(t, dir, "f-test", time.Now().Add(time.Hour))
	srv := newGateServer(t)
	path := filepath.Join(t.TempDir(), "lane-liveness.json")
	newFetch := func(profileURL string) Fetcher {
		kc := newClaudeKeychain()
		return AnthropicGatedFetcher(srv.srv.Client(), srv.srv.URL+"/usage", dir, kc.read,
			ClaudeGate{Client: srv.srv.Client(), URL: profileURL, Path: path,
				Now: func() time.Time { return testNow }})
	}
	cred := Credential{Provider: "anthropic", Harness: "claude", Account: "claude:a", ConfigDir: dir}

	// A 500 profile is no answer: the usage is read and nothing is written.
	srv.setProfile("f-test", gateAnswer{http.StatusInternalServerError, `{"error":"boom"}`})
	if _, err := newFetch(srv.srv.URL+"/profile")(ctx, cred); err != nil {
		t.Fatalf("profile 500: %v, want the usage read anyway", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("profile 500 wrote %s: %v", path, err)
	}

	// A body that answers nothing is no answer either.
	srv.setProfile("f-test", gateAnswer{http.StatusOK, `{}`})
	if _, err := newFetch(srv.srv.URL+"/profile")(ctx, cred); err != nil {
		t.Fatalf("empty profile: %v, want the usage read anyway", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("empty profile wrote %s: %v", path, err)
	}

	// A profile endpoint that cannot be reached at all is no answer.
	dead := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	deadURL := dead.URL
	dead.Close()
	if _, err := newFetch(deadURL)(ctx, cred); err != nil {
		t.Fatalf("closed profile server: %v, want the usage read anyway", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("closed profile server wrote %s: %v", path, err)
	}

	// A cached not usable answer stands: no usage GET while the profile is down.
	if err := liveness.Put(path, "claude:"+filepath.Clean(dir),
		liveness.Entry{Usable: false, Reason: "subscription_status=canceled",
			CheckedAt: testNow.Add(-30 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	_, use := srv.counts()
	_, err := newFetch(srv.srv.URL+"/profile")(ctx, cred)
	if !errors.Is(err, ErrNotUsable) {
		t.Fatalf("err = %v, want ErrNotUsable from the cached entry", err)
	}
	if _, useAfter := srv.counts(); useAfter != use {
		t.Fatalf("usage GETs went from %d to %d, want none for a not usable cache", use, useAfter)
	}
}

// TestAnthropicGatedFetcherTokenCredential: a token from quota.toml has no
// config dir to key the gate on, so it reads without a profile GET; a gate
// without a path gates nothing either, and writes no file anywhere.
func TestAnthropicGatedFetcherTokenCredential(t *testing.T) {
	ctx := context.Background()
	srv := newGateServer(t)
	kc := newClaudeKeychain()
	gate := ClaudeGate{Client: srv.srv.Client(), URL: srv.srv.URL + "/profile",
		Path: filepath.Join(t.TempDir(), "lane-liveness.json"),
		Now:  func() time.Time { return testNow }}
	fetch := AnthropicGatedFetcher(srv.srv.Client(), srv.srv.URL+"/usage", "", kc.read, gate)

	lines, err := fetch(ctx, Credential{Provider: "anthropic", Harness: "claude", Account: "claude", Token: "t-test"})
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 {
		t.Fatalf("lines = %+v, want the two windows of claudeBody", lines)
	}
	if prof, use := srv.counts(); prof != 0 || use != 1 {
		t.Fatalf("server saw %d profile and %d usage GETs, want 0 and 1", prof, use)
	}
	if got := srv.useAuth[0]; got != "Bearer t-test" {
		t.Fatalf("auth = %q, want the table's token", got)
	}

	// A config dir credential through a gate without a path: no profile GET,
	// no liveness file or lock in the working directory.
	dir := t.TempDir()
	writeClaudeLogin(t, dir, "f-test", time.Now().Add(time.Hour))
	ungated := AnthropicGatedFetcher(srv.srv.Client(), srv.srv.URL+"/usage", dir, kc.read,
		ClaudeGate{Client: srv.srv.Client(), URL: srv.srv.URL + "/profile",
			Now: func() time.Time { return testNow }})
	if _, err := ungated(ctx, Credential{Provider: "anthropic", Harness: "claude", Account: "claude:a", ConfigDir: dir}); err != nil {
		t.Fatal(err)
	}
	if prof, use := srv.counts(); prof != 0 || use != 2 {
		t.Fatalf("server saw %d profile and %d usage GETs, want 0 and 2", prof, use)
	}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if name == "lane-liveness.json" || name == "lane-liveness.json.lock" {
			t.Fatalf("%s appeared in the working directory, want none", name)
		}
	}
}

// TestBuiltinReadNotUsableIsEmpty: a lane whose profile is not usable reads as
// an ended subscription, 0 percent with the one note, and the memo keeps the
// second read quiet.
func TestBuiltinReadNotUsableIsEmpty(t *testing.T) {
	ctx := context.Background()
	resetInactiveNotes()
	home := t.TempDir()
	writeClaudeLogin(t, filepath.Join(home, ".claude"), "f-test", time.Now().Add(time.Hour))
	srv := newGateServer(t)
	srv.setProfile("f-test", gateAnswer{http.StatusOK, canceledProfileBody})
	var notes []string
	b := gatedBuiltin(t, home, Settings{}, srv)
	b.StaleNote = func(note string) { notes = append(notes, note) }

	r, checked, err := b.Read(ctx, config.Lane{Harness: "claude", Model: "sonnet"})
	if err != nil || !checked || r.Percent != 0 || !r.Inactive || r.HasReset {
		t.Fatalf("Read = %+v checked %v err %v, want an ended reading", r, checked, err)
	}
	if verdict, _, jerr := Judge(ctx, b, config.Lane{Harness: "claude", Model: "sonnet"}); jerr != nil || verdict != Empty {
		t.Fatalf("Judge = %v err %v, want Empty", verdict, jerr)
	}
	want := "quota: anthropic via claude: subscription not active; read as 0 percent left"
	if len(notes) != 1 || notes[0] != want {
		t.Fatalf("notes = %q, want one %q", notes, want)
	}

	// The memo holds the verdict: the second read asks and notes nothing.
	if _, checked, err := b.Read(ctx, config.Lane{Harness: "claude", Model: "opus"}); err != nil || !checked {
		t.Fatalf("second read: checked %v err %v", checked, err)
	}
	if len(notes) != 1 {
		t.Fatalf("notes = %q, want the first read's note only", notes)
	}
	if prof, use := srv.counts(); prof != 1 || use != 0 {
		t.Fatalf("server saw %d profile and %d usage GETs, want 1 and 0", prof, use)
	}
}

// TestBuiltinMachineSkipsNotUsable: a canceled Claude login prints one ended
// PlainOnly row in the read and no line in v1's machine form, one per canceled
// login, and the other lanes keep their rows.
func TestBuiltinMachineSkipsNotUsable(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	a := filepath.Join(home, ".claude-a")
	bDir := filepath.Join(home, ".claude-b")
	writeClaudeLogin(t, a, "a-test", time.Now().Add(time.Hour))
	writeClaudeLogin(t, bDir, "b-test", time.Now().Add(time.Hour))
	s := Settings{Credentials: map[string]map[string]CredentialSource{
		"anthropic": {"claude": {ConfigDirs: []string{a, bDir}}},
	}}
	srv := newGateServer(t)
	type mrow struct {
		text      string
		plainOnly bool
		ended     bool
	}
	rows := func(b *Builtin) []mrow {
		var out []mrow
		for _, l := range b.Machine(ctx) {
			out = append(out, mrow{
				text:      fmt.Sprintf("%s/%s/%s/%s", l.Lane, l.Account, l.Window, l.Reason),
				plainOnly: l.PlainOnly,
				ended:     l.Ended,
			})
		}
		return out
	}
	machineForm := func(rs []mrow) []string {
		var out []string
		for _, r := range rs {
			if !r.plainOnly {
				out = append(out, r.text)
			}
		}
		return out
	}
	plainOnly := func(rs []mrow) []string {
		var out []string
		for _, r := range rs {
			if r.plainOnly {
				out = append(out, fmt.Sprintf("%s ended=%v", r.text, r.ended))
			}
		}
		return out
	}
	noKey := []string{
		"openai/codex/5h/no-key",
		"openai/pi/5h/no-key",
		"kenari//5h/no-key",
		"zai//5h/no-key",
	}

	// a is canceled, b is active: b's windows and a's ended PlainOnly row.
	srv.setProfile("a-test", gateAnswer{http.StatusOK, canceledProfileBody})
	srv.setProfile("b-test", gateAnswer{http.StatusOK, activeProfileBody})
	got := rows(gatedBuiltin(t, home, s, srv))
	want := append([]string{"claude/claude:b/5h/", "claude/claude:b/1wk/"}, noKey...)
	if strings.Join(machineForm(got), " ") != strings.Join(want, " ") {
		t.Fatalf("machine rows = %q, want %q", machineForm(got), want)
	}
	if wantPlain := []string{"claude/claude:a/5h/not-subscribed ended=true"}; strings.Join(plainOnly(got), " ") != strings.Join(wantPlain, " ") {
		t.Fatalf("plain-only rows = %q, want %q", plainOnly(got), wantPlain)
	}

	// Both canceled: one ended PlainOnly row each, no claude line in the
	// machine form, the rest unchanged.
	prof, use := srv.counts()
	if prof != 2 || use != 1 {
		t.Fatalf("first run saw %d profile and %d usage GETs, want 2 and 1", prof, use)
	}
	srv2 := newGateServer(t)
	srv2.setProfile("a-test", gateAnswer{http.StatusOK, canceledProfileBody})
	srv2.setProfile("b-test", gateAnswer{http.StatusOK, canceledProfileBody})
	got = rows(gatedBuiltin(t, home, s, srv2))
	if strings.Join(machineForm(got), " ") != strings.Join(noKey, " ") {
		t.Fatalf("machine rows = %q, want %q", machineForm(got), noKey)
	}
	wantPlain := []string{
		"claude/claude:a/5h/not-subscribed ended=true",
		"claude/claude:b/5h/not-subscribed ended=true",
	}
	if strings.Join(plainOnly(got), " ") != strings.Join(wantPlain, " ") {
		t.Fatalf("plain-only rows = %q, want %q", plainOnly(got), wantPlain)
	}
	if prof, use := srv2.counts(); prof != 2 || use != 0 {
		t.Fatalf("second run saw %d profile and %d usage GETs, want 2 and 0", prof, use)
	}
}

// TestMachineEndedLogin: a not usable Claude login on a harness prints one
// ended PlainOnly row and does not change the exit code; on a named account it
// keeps reason=error and only gains Ended. A matching [[inactive]] entry makes
// the named account a declared row, while the harness row stays PlainOnly.
func TestMachineEndedLogin(t *testing.T) {
	ctx := context.Background()

	// Harness path: one PlainOnly row, not-subscribed and ended.
	home := t.TempDir()
	dir := filepath.Join(home, ".claude-a")
	writeClaudeLogin(t, dir, "a-test", time.Now().Add(time.Hour))
	s := Settings{Credentials: map[string]map[string]CredentialSource{
		"anthropic": {"claude": {ConfigDirs: []string{dir}}},
	}}
	srv := newGateServer(t)
	srv.setProfile("a-test", gateAnswer{http.StatusOK, canceledProfileBody})
	b := gatedBuiltin(t, home, s, srv)
	claudeLines := func(b *Builtin) []Line {
		var out []Line
		for _, l := range b.Machine(ctx) {
			if l.Lane == "claude" {
				out = append(out, l)
			}
		}
		return out
	}
	got := claudeLines(b)
	if len(got) != 1 {
		t.Fatalf("claude rows = %+v, want one", got)
	}
	l := got[0]
	if l.Account != "claude:a" || l.Reason != "not-subscribed" || !l.Ended || !l.PlainOnly {
		t.Fatalf("claude row = %+v, want ended PlainOnly not-subscribed on claude:a", l)
	}
	if code := ExitCode([]Line{l}); code != 0 {
		t.Errorf("ExitCode of the PlainOnly row = %d, want 0", code)
	}

	// Harness path with a matching entry: still one PlainOnly row.
	s.inactive = []inactiveEntry{{Provider: "anthropic", Harness: "claude"}}
	got = claudeLines(gatedBuiltin(t, home, s, srv))
	if len(got) != 1 || got[0].Reason != "not-subscribed" || !got[0].Ended || !got[0].PlainOnly {
		t.Fatalf("declared harness rows = %+v, want one ended PlainOnly not-subscribed", got)
	}

	// Named account: reason=error and Ended, not PlainOnly.
	home2 := t.TempDir()
	dir2 := filepath.Join(home2, "profiles", "a")
	writeClaudeLogin(t, dir2, "b-test", time.Now().Add(time.Hour))
	s2 := Settings{Accounts: map[string]map[string]CredentialSource{
		"anthropic": {"A": {ConfigDirs: []string{dir2}}},
	}}
	srv2 := newGateServer(t)
	srv2.setProfile("b-test", gateAnswer{http.StatusOK, canceledProfileBody})
	got = claudeLines(gatedBuiltin(t, home2, s2, srv2))
	if len(got) != 1 {
		t.Fatalf("named account rows = %+v, want one", got)
	}
	l = got[0]
	if l.Account != "A" || l.Reason != "error" || !l.Ended || l.PlainOnly {
		t.Fatalf("named account row = %+v, want reason=error and Ended, not PlainOnly", l)
	}

	// Named account with a matching entry: a declared row, not PlainOnly.
	s2.inactive = []inactiveEntry{{Provider: "anthropic"}}
	got = claudeLines(gatedBuiltin(t, home2, s2, srv2))
	if len(got) != 1 {
		t.Fatalf("declared named account rows = %+v, want one", got)
	}
	l = got[0]
	if l.Account != "A" || l.Reason != "not-subscribed" || !l.Ended || l.PlainOnly {
		t.Fatalf("declared named account row = %+v, want ended declared not-subscribed", l)
	}
}

// TestBuiltinReadHomeNotUsable: a pane home whose profile is not usable reads
// as an ended subscription, with the note naming the home, and no usage GET.
func TestBuiltinReadHomeNotUsable(t *testing.T) {
	ctx := context.Background()
	resetInactiveNotes()
	home := t.TempDir()
	writer := filepath.Join(home, "profiles", "w")
	writeClaudeLogin(t, writer, "w-test", time.Now().Add(time.Hour))
	srv := newGateServer(t)
	srv.setProfile("w-test", gateAnswer{http.StatusOK, canceledProfileBody})
	var notes []string
	b := gatedBuiltin(t, home, Settings{}, srv)
	b.StaleNote = func(note string) { notes = append(notes, note) }

	r, checked, err := b.ReadHome(ctx, config.Lane{Harness: "claude", Model: "opus"}, writer)
	if err != nil || !checked || r.Percent != 0 || !r.Inactive {
		t.Fatalf("ReadHome = %+v checked %v err %v, want an ended reading", r, checked, err)
	}
	want := fmt.Sprintf("quota: anthropic via claude: claude:%s: subscription not active; read as 0 percent left",
		filepath.Clean(writer))
	if len(notes) != 1 || notes[0] != want {
		t.Fatalf("notes = %q, want one %q", notes, want)
	}
	if prof, use := srv.counts(); prof != 1 || use != 0 {
		t.Fatalf("server saw %d profile and %d usage GETs, want 1 and 0", prof, use)
	}
}
