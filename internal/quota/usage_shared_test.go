package quota

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/quota/internal/liveness"
	"github.com/mfh7/anjir/v2/internal/quota/internal/provtable"
	"github.com/mfh7/anjir/v2/internal/quota/internal/usagecache"
)

// sharedAnswer is what the fake usage endpoint does for one request.
type sharedAnswer struct {
	mode   string
	status int
	body   string
}

// sharedServer answers /usage and /profile and counts usage GETs.
type sharedServer struct {
	srv      *httptest.Server
	mu       sync.Mutex
	ans      sharedAnswer
	auth     map[string]sharedAnswer
	profile  gateAnswer
	usageGot int
	hook     func()
}

func newSharedServer(t *testing.T) *sharedServer {
	t.Helper()
	s := &sharedServer{ans: sharedAnswer{body: claudeBody}, profile: gateAnswer{http.StatusOK, activeProfileBody}}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		if r.URL.Path == "/profile" {
			a := s.profile
			s.mu.Unlock()
			w.WriteHeader(a.status)
			io.WriteString(w, a.body)
			return
		}
		if r.URL.Path != "/usage" {
			s.mu.Unlock()
			http.Error(w, "unexpected path", http.StatusNotFound)
			return
		}
		s.usageGot++
		a, hook := s.ans, s.hook
		if by, ok := s.auth[r.Header.Get("Authorization")]; ok {
			a = by
		}
		s.mu.Unlock()
		if hook != nil {
			hook()
		}
		s.writeUsage(w, r, a)
	}))
	s.srv.Client().Timeout = 200 * time.Millisecond
	t.Cleanup(s.srv.Close)
	return s
}

func sharedNew(t *testing.T) (*sharedServer, *mutableClock) {
	t.Helper()
	return newSharedServer(t), &mutableClock{at: testNow}
}

func (s *sharedServer) setAnswer(a sharedAnswer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ans = a
}

func (s *sharedServer) setProfile(a gateAnswer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.profile = a
}

func (s *sharedServer) setHook(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hook = f
}

func (s *sharedServer) usageCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.usageGot
}

// writeUsage answers one usage request in the configured mode.
func (s *sharedServer) writeUsage(w http.ResponseWriter, r *http.Request, a sharedAnswer) {
	switch a.mode {
	case "neterr":
		if hj, ok := w.(http.Hijacker); ok {
			if conn, _, err := hj.Hijack(); err == nil {
				conn.Close()
			}
		}
	case "timeout":
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	case "cut":
		w.Header().Set("Content-Length", strconv.Itoa(len(a.body)+64))
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, a.body)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		panic(http.ErrAbortHandler)
	default:
		if a.status != 0 {
			w.WriteHeader(a.status)
		}
		io.WriteString(w, a.body)
	}
}

// fetcher builds the anthropic fetcher of home the way tableFetchers does:
// the embedded table read through the shared wrapper, after the login and the
// gate when gate is true.
func (s *sharedServer) fetcher(t *testing.T, home string, now func() time.Time, gate bool) Fetcher {
	t.Helper()
	ps, err := provtable.Defaults()
	if err != nil {
		t.Fatal(err)
	}
	p := ps["anthropic"]
	p.URL = s.srv.URL + "/usage"
	api := sharedUsage(TableFetcher(s.srv.Client(), p), home, now)
	var g *ClaudeGate
	if gate {
		g = &ClaudeGate{Client: s.srv.Client(), URL: s.srv.URL + "/profile", Path: liveness.Path(home), Now: now}
	}
	return claudeLogin(api, filepath.Join(home, ".claude"), newClaudeKeychain().read, g)
}

type mutableClock struct {
	mu sync.Mutex
	at time.Time
}

func (c *mutableClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *mutableClock) advance(d time.Duration) {
	c.mu.Lock()
	c.at = c.at.Add(d)
	c.mu.Unlock()
}

func sharedLogin(t *testing.T, dir, token string) {
	t.Helper()
	writeClaudeLogin(t, dir, token, time.Now().Add(time.Hour))
}

func sharedCredential(dir, account string) Credential {
	return Credential{Provider: "anthropic", Harness: "claude", Account: account, ConfigDir: dir}
}

func sharedSetup(t *testing.T, s *sharedServer, clock *mutableClock, gate bool) (home, dir string, fetch Fetcher) {
	t.Helper()
	home = t.TempDir()
	dir = filepath.Join(home, ".claude")
	sharedLogin(t, dir, "f-test")
	return home, dir, s.fetcher(t, home, clock.Now, gate)
}

func sharedStore(t *testing.T, home, dir string, readAt, reset time.Time) {
	t.Helper()
	if err := usagecache.StoreAnswer(usagecache.Path(home), "claude:"+filepath.Clean(dir), readAt,
		[]usagecache.Window{{Name: "5h", UsedPct: 9, Resets: reset}}); err != nil {
		t.Fatalf("store answer: %v", err)
	}
}

func sharedPrimed(t *testing.T, s *sharedServer, clock *mutableClock) (Fetcher, Credential) {
	t.Helper()
	_, dir, fetch := sharedSetup(t, s, clock, false)
	cred := sharedCredential(dir, "claude:a")
	if _, err := fetch(context.Background(), cred); err != nil {
		t.Fatalf("prime cache: %v", err)
	}
	return fetch, cred
}

func sharedStored(t *testing.T, s *sharedServer, clock *mutableClock, readAt, reset time.Time) (home, dir string, fetch Fetcher, cred Credential) {
	t.Helper()
	home = t.TempDir()
	dir = filepath.Join(home, ".claude")
	sharedLogin(t, dir, "f-test")
	sharedStore(t, home, dir, readAt, reset)
	return home, dir, s.fetcher(t, home, clock.Now, false), sharedCredential(dir, "claude:a")
}

type sharedFailure struct {
	name, reason, text string
	ans                sharedAnswer
	eof                bool
}

func (f sharedFailure) check(t *testing.T, err error) {
	t.Helper()
	if f.eof {
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("err = %v, want unexpected EOF", err)
		}
		return
	}
	if err == nil || Reason(err) != f.reason || (f.text != "" && err.Error() != f.text) {
		t.Fatalf("err = %v (reason %q), want reason %q text %q", err, Reason(err), f.reason, f.text)
	}
}

// oneResetBody has two windows: 5h with no reset time and 7d with one.
const oneResetBody = `{"five_hour":{"utilization":12,"resets_at":null},"seven_day":{"utilization":20,"resets_at":"2026-12-03T10:00:00Z"}}`

// TestSharedUsageOneRequest: two readers make one request and get the same
// windows, resets and real whole-second read time, with no-reset windows too.
func TestSharedUsageOneRequest(t *testing.T) {
	ctx := context.Background()
	srv, clock := sharedNew(t)
	srv.setAnswer(sharedAnswer{body: oneResetBody})
	_, dir, fetch := sharedSetup(t, srv, clock, false)
	cred := sharedCredential(dir, "claude:a")
	srv.setHook(func() { clock.advance(2 * time.Second) })
	first, err := fetch(ctx, cred)
	if err != nil {
		t.Fatal(err)
	}
	clock.advance(time.Minute)
	second, err := fetch(ctx, cred)
	if err != nil {
		t.Fatal(err)
	}
	if got := srv.usageCount(); got != 1 {
		t.Fatalf("usage GETs = %d, want 1", got)
	}
	if len(first) != 2 || len(second) != 2 {
		t.Fatalf("lines = %d and %d, want two each", len(first), len(second))
	}
	readAt := testNow.Add(2 * time.Second)
	reset := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	for i := range first {
		if first[i].Window != second[i].Window || first[i].UsedPct != second[i].UsedPct || !first[i].Resets.Equal(second[i].Resets) {
			t.Errorf("line %d: first %+v, second %+v; want the same window, percent and reset", i, first[i], second[i])
		}
		if second[i].Source != "api" || !second[i].ReadAt.Equal(readAt) || second[i].ReadAt.Nanosecond() != 0 {
			t.Errorf("line %d: source %q ReadAt %v, want api and whole-second read %v", i, second[i].Source, second[i].ReadAt, readAt)
		}
	}
	if !second[0].Resets.IsZero() || !second[1].Resets.Equal(reset) || second[0].UsedPct != 12 {
		t.Errorf("second windows = %+v, want 5h used 12 with no reset and 1wk reset %v", second, reset)
	}
}

// TestSharedUsageAge: one second under 2 minutes makes no request, at 2 minutes one does.
func TestSharedUsageAge(t *testing.T) {
	ctx := context.Background()
	srv, clock := sharedNew(t)
	fetch, cred := sharedPrimed(t, srv, clock)
	clock.advance(2*time.Minute - time.Second)
	if _, err := fetch(ctx, cred); err != nil {
		t.Fatal(err)
	}
	if got := srv.usageCount(); got != 1 {
		t.Fatalf("usage GETs at 1 second under 2 minutes = %d, want 1", got)
	}
	clock.advance(time.Second)
	if _, err := fetch(ctx, cred); err != nil {
		t.Fatal(err)
	}
	if got := srv.usageCount(); got != 2 {
		t.Fatalf("usage GETs at exactly 2 minutes = %d, want 2", got)
	}
}

// TestSharedUsageFallback: 429, network error, timeout and a cut body use a
// stored answer under 10 minutes, else give today's error; a network error
// leaves no silence behind.
func TestSharedUsageFallback(t *testing.T) {
	ctx := context.Background()
	failures := []sharedFailure{
		{name: "429", ans: sharedAnswer{mode: "status", status: http.StatusTooManyRequests}, reason: "HTTP 429", text: "HTTP 429"},
		{name: "network error", ans: sharedAnswer{mode: "neterr"}, reason: "network"},
		{name: "timeout", ans: sharedAnswer{mode: "timeout"}, reason: "timeout"},
		{name: "cut body", ans: sharedAnswer{mode: "cut", body: claudeBody}, eof: true},
	}
	for _, f := range failures {
		t.Run(f.name, func(t *testing.T) {
			t.Run("stored answer", func(t *testing.T) {
				srv, clock := sharedNew(t)
				fetch, cred := sharedPrimed(t, srv, clock)
				srv.setAnswer(f.ans)
				clock.advance(10*time.Minute - time.Second)
				before := srv.usageCount()
				lines, err := fetch(ctx, cred)
				if err != nil || len(lines) != 2 || lines[0].Window != "5h" || lines[0].UsedPct != 9 ||
					lines[1].Window != "1wk" || lines[1].UsedPct != 35.5 {
					t.Fatalf("fallback = %+v, %v; want the stored windows", lines, err)
				}
				if srv.usageCount() <= before {
					t.Fatal("failure made no request")
				}
				if !lines[0].ReadAt.Equal(testNow) || lines[0].Source != "api" {
					t.Fatalf("fallback line = %+v, want ReadAt %v and source api", lines[0], testNow)
				}
				if f.name == "network error" {
					before := srv.usageCount()
					if _, err := fetch(ctx, cred); err != nil {
						t.Fatalf("next after a network error: %v", err)
					}
					if srv.usageCount() <= before {
						t.Error("next reader after a network error did not ask at once")
					}
				}
			})
			t.Run("stored answer at 10 minutes", func(t *testing.T) {
				srv, clock := sharedNew(t)
				fetch, cred := sharedPrimed(t, srv, clock)
				srv.setAnswer(f.ans)
				clock.advance(10 * time.Minute)
				before := srv.usageCount()
				_, err := fetch(ctx, cred)
				if srv.usageCount() <= before {
					t.Fatal("failure made no request")
				}
				f.check(t, err)
			})
			t.Run("no stored answer", func(t *testing.T) {
				srv, clock := sharedNew(t)
				srv.setAnswer(f.ans)

				_, dir, fetch := sharedSetup(t, srv, clock, false)
				cred := sharedCredential(dir, "claude:a")
				before := srv.usageCount()
				_, err := fetch(ctx, cred)
				if srv.usageCount() <= before {
					t.Fatal("failure made no request")
				}
				f.check(t, err)
				if f.name == "network error" {
					before := srv.usageCount()
					_, _ = fetch(ctx, cred)
					if srv.usageCount() <= before {
						t.Error("next reader after a network error did not ask at once")
					}
				}
			})
		})
	}
	t.Run("clock advances during failure past 10 minutes", func(t *testing.T) {
		srv, clock := sharedNew(t)
		fetch, cred := sharedPrimed(t, srv, clock)
		srv.setAnswer(sharedAnswer{mode: "status", status: http.StatusTooManyRequests})
		srv.setHook(func() { clock.advance(2 * time.Second) })
		clock.advance(10*time.Minute - time.Second)
		if _, err := fetch(ctx, cred); err == nil || err.Error() != "HTTP 429" {
			t.Fatalf("err = %v, want HTTP 429 because the answer is past 10 minutes at reuse", err)
		}
	})
}

// TestSharedUsageSilentMinute: after a 429 no request is made one second under
// a minute from receipt, with and without a stored answer; at a minute one is.
func TestSharedUsageSilentMinute(t *testing.T) {
	ctx := context.Background()
	t.Run("with stored answer", func(t *testing.T) {
		srv, clock := sharedNew(t)
		fetch, cred := sharedPrimed(t, srv, clock)
		clock.advance(2 * time.Minute)
		srv.setAnswer(sharedAnswer{mode: "status", status: http.StatusTooManyRequests})
		srv.setHook(func() { clock.advance(2 * time.Second) })
		lines, err := fetch(ctx, cred)
		if err != nil || len(lines) != 2 || !lines[0].ReadAt.Equal(testNow) {
			t.Fatalf("after the 429 = %+v, %v; want the stored answer", lines, err)
		}
		if got := srv.usageCount(); got != 2 {
			t.Fatalf("usage GETs after the 429 = %d, want 2", got)
		}
		srv.setHook(nil)
		clock.advance(59 * time.Second)
		lines, err = fetch(ctx, cred)
		if err != nil || len(lines) != 2 || !lines[0].ReadAt.Equal(testNow) {
			t.Fatalf("one second under a minute = %+v, %v; want the stored answer without a request", lines, err)
		}
		if got := srv.usageCount(); got != 2 {
			t.Fatalf("usage GETs one second under a minute = %d, want no request", got)
		}
		srv.setAnswer(sharedAnswer{body: claudeBody})
		clock.advance(time.Second)
		lines, err = fetch(ctx, cred)
		readAt := testNow.Add(3*time.Minute + 2*time.Second)
		if err != nil || len(lines) != 2 || !lines[0].ReadAt.Equal(readAt) {
			t.Fatalf("at exactly a minute = %+v, %v; want a new answer at %v", lines, err, readAt)
		}
		if got := srv.usageCount(); got != 3 {
			t.Fatalf("usage GETs at exactly a minute = %d, want 3", got)
		}
	})
	t.Run("without stored answer", func(t *testing.T) {
		srv, clock := sharedNew(t)
		srv.setAnswer(sharedAnswer{mode: "status", status: http.StatusTooManyRequests})

		_, dir, fetch := sharedSetup(t, srv, clock, false)
		cred := sharedCredential(dir, "claude:a")
		if _, err := fetch(ctx, cred); err == nil || err.Error() != "HTTP 429" {
			t.Fatalf("first 429 err = %v, want HTTP 429", err)
		}
		clock.advance(59 * time.Second)
		if _, err := fetch(ctx, cred); err == nil || err.Error() != "HTTP 429" {
			t.Fatalf("one second under a minute err = %v, want HTTP 429", err)
		}
		if got := srv.usageCount(); got != 1 {
			t.Fatalf("usage GETs one second under a minute = %d, want no request", got)
		}
		srv.setAnswer(sharedAnswer{body: claudeBody})
		clock.advance(time.Second)
		lines, err := fetch(ctx, cred)
		if err != nil || len(lines) != 2 || srv.usageCount() != 2 {
			t.Fatalf("at exactly a minute = %+v, %v, %d GETs; want a request and the answer", lines, err, srv.usageCount())
		}
	})
}

// TestSharedUsageNoFallback: 401, 500, changed shape and a body over 1 MiB
// never fall back; a 500 leaves no silence, and expired logins or not usable
// profiles still fail whatever is stored.
func TestSharedUsageNoFallback(t *testing.T) {
	ctx := context.Background()
	failures := []sharedFailure{
		{name: "401", ans: sharedAnswer{mode: "status", status: http.StatusUnauthorized}, reason: "HTTP 401", text: "HTTP 401"},
		{name: "500", ans: sharedAnswer{mode: "status", status: http.StatusInternalServerError}, reason: "HTTP 500", text: "HTTP 500"},
		{name: "changed shape", ans: sharedAnswer{body: `{"five_hour":{}}`}, reason: "parse"},
		{name: "body over 1 MiB", ans: sharedAnswer{body: strings.Repeat("x", 1<<20+1)}, reason: "error", text: "response over 1 MiB"},
	}
	for _, f := range failures {
		t.Run(f.name, func(t *testing.T) {
			srv, clock := sharedNew(t)
			fetch, cred := sharedPrimed(t, srv, clock)
			srv.setAnswer(f.ans)
			clock.advance(2 * time.Minute)
			_, err := fetch(ctx, cred)
			if got := srv.usageCount(); got != 2 {
				t.Fatalf("usage GETs = %d, want the failed request", got)
			}
			f.check(t, err)
			if f.name == "500" {
				srv.setAnswer(sharedAnswer{body: claudeBody})
				if _, err := fetch(ctx, cred); err != nil {
					t.Fatalf("next after a 500: %v", err)
				}
				if got := srv.usageCount(); got != 3 {
					t.Fatalf("usage GETs after a 500 = %d, want the next reader to ask at once", got)
				}
			}
		})
	}
	t.Run("expired login with stored answer", func(t *testing.T) {
		srv := newSharedServer(t)
		home := t.TempDir()
		dir := filepath.Join(home, ".claude")
		writeClaudeLogin(t, dir, "f-test", time.Now().Add(-time.Hour))
		sharedStore(t, home, dir, testNow, testNow.Add(time.Hour))
		clock := &mutableClock{at: testNow}
		_, err := srv.fetcher(t, home, clock.Now, false)(ctx, sharedCredential(dir, "claude:a"))
		if !errors.Is(err, ErrLoginExpired) || Reason(err) != "login-expired" || srv.usageCount() != 0 {
			t.Fatalf("err = %v, GETs %d; want login-expired and no GET", err, srv.usageCount())
		}
	})
	t.Run("not usable profile with stored answer", func(t *testing.T) {
		srv := newSharedServer(t)
		srv.setProfile(gateAnswer{http.StatusOK, canceledProfileBody})
		home := t.TempDir()
		dir := filepath.Join(home, ".claude")
		sharedLogin(t, dir, "f-test")
		sharedStore(t, home, dir, testNow, testNow.Add(time.Hour))
		clock := &mutableClock{at: testNow}
		_, err := srv.fetcher(t, home, clock.Now, true)(ctx, sharedCredential(dir, "claude:a"))
		if !errors.Is(err, ErrNotUsable) || srv.usageCount() != 0 {
			t.Fatalf("err = %v, GETs %d; want not usable and no GET", err, srv.usageCount())
		}
	})
}

// TestSharedUsageUnusable: passed resets and future times do not turn a stored
// answer into a reading, a future 429 gives no silence, and null percents fail.
func TestSharedUsageUnusable(t *testing.T) {
	ctx := context.Background()
	t.Run("passed reset asks", func(t *testing.T) {
		srv, clock := sharedNew(t)
		_, _, fetch, cred := sharedStored(t, srv, clock, testNow, testNow)
		lines, err := fetch(ctx, cred)
		if err != nil || len(lines) != 2 || srv.usageCount() != 1 {
			t.Fatalf("lines = %+v, err %v, GETs %d; want a fresh read", lines, err, srv.usageCount())
		}
	})
	t.Run("passed reset does not fall back", func(t *testing.T) {
		srv, clock := sharedNew(t)
		srv.setAnswer(sharedAnswer{mode: "status", status: http.StatusTooManyRequests})

		_, _, fetch, cred := sharedStored(t, srv, clock, testNow, testNow.Add(-time.Second))
		_, err := fetch(ctx, cred)
		if err == nil || err.Error() != "HTTP 429" || srv.usageCount() != 1 {
			t.Fatalf("err = %v, GETs %d; want HTTP 429 with no fallback", err, srv.usageCount())
		}
	})
	t.Run("future read time is no stored answer", func(t *testing.T) {
		srv, clock := sharedNew(t)
		_, _, fetch, cred := sharedStored(t, srv, clock, testNow.Add(time.Minute), testNow.Add(time.Hour))
		lines, err := fetch(ctx, cred)
		if err != nil || len(lines) != 2 || srv.usageCount() != 1 || !lines[0].ReadAt.Equal(testNow) {
			t.Fatalf("lines = %+v, err %v, GETs %d; want a fresh read at %v", lines, err, srv.usageCount(), testNow)
		}
	})
	t.Run("future read time does not fall back", func(t *testing.T) {
		srv, clock := sharedNew(t)
		srv.setAnswer(sharedAnswer{mode: "neterr"})

		_, _, fetch, cred := sharedStored(t, srv, clock, testNow.Add(time.Minute), testNow.Add(time.Hour))
		_, err := fetch(ctx, cred)
		if err == nil || Reason(err) != "network" || srv.usageCount() != 1 {
			t.Fatalf("err = %v, GETs %d; want the network error", err, srv.usageCount())
		}
	})
	t.Run("future 429 time is ignored", func(t *testing.T) {
		srv, clock := sharedNew(t)
		home, dir, fetch, cred := sharedStored(t, srv, clock, testNow.Add(-3*time.Minute), testNow.Add(time.Hour))
		if err := usagecache.StoreLimit(usagecache.Path(home), "claude:"+filepath.Clean(dir), testNow.Add(time.Minute)); err != nil {
			t.Fatalf("pre-store a future 429: %v", err)
		}
		lines, err := fetch(ctx, cred)
		if err != nil || len(lines) != 2 || srv.usageCount() != 1 || !lines[0].ReadAt.Equal(testNow) {
			t.Fatalf("lines = %+v, err %v, GETs %d; want a request, not silence from a future 429", lines, err, srv.usageCount())
		}
	})
	t.Run("clock advances during failure past reset", func(t *testing.T) {
		srv, clock := sharedNew(t)
		srv.setAnswer(sharedAnswer{mode: "status", status: http.StatusTooManyRequests})

		_, _, fetch, cred := sharedStored(t, srv, clock, testNow.Add(-3*time.Minute), testNow.Add(time.Second))
		srv.setHook(func() { clock.advance(2 * time.Second) })
		if _, err := fetch(ctx, cred); err == nil || err.Error() != "HTTP 429" {
			t.Fatalf("err = %v, want HTTP 429 after the window reset at reuse", err)
		}
	})
	t.Run("null used_pct is no stored answer", func(t *testing.T) {
		srv, clock := sharedNew(t)
		home, dir, fetch, cred := sharedStored(t, srv, clock, testNow, testNow.Add(time.Hour))
		raw := `{` + strconv.Quote("claude:"+filepath.Clean(dir)) + `:{"read_at":` + strconv.FormatInt(testNow.Unix(), 10) + `,"windows":[{"name":"5h","used_pct":null}]}}`
		if err := os.WriteFile(usagecache.Path(home), []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		lines, err := fetch(ctx, cred)
		if err != nil || len(lines) != 2 || srv.usageCount() != 1 {
			t.Fatalf("lines = %+v, err %v, GETs %d; want a request because a null percent is no answer", lines, err, srv.usageCount())
		}
	})
}

// TestSharedUsageKeys: two config dirs stay apart and a token credential is
// not shared.
func TestSharedUsageKeys(t *testing.T) {
	ctx := context.Background()
	srv := newSharedServer(t)
	srv.auth = map[string]sharedAnswer{
		"Bearer a-test": {body: `{"five_hour":{"utilization":9,"resets_at":"2026-12-03T10:00:00Z"}}`},
		"Bearer b-test": {body: `{"five_hour":{"utilization":33,"resets_at":"2026-12-03T10:00:00Z"}}`},
	}
	clock := &mutableClock{at: testNow}
	home := t.TempDir()
	dirA := filepath.Join(home, ".claude")
	dirB := filepath.Join(home, ".claude-b")
	sharedLogin(t, dirA, "a-test")
	sharedLogin(t, dirB, "b-test")
	fetch := srv.fetcher(t, home, clock.Now, false)
	a1, err := fetch(ctx, sharedCredential(dirA, "claude:a"))
	if err != nil || len(a1) != 1 || a1[0].UsedPct != 9 {
		t.Fatalf("dir a first = %+v, %v; want used_pct 9", a1, err)
	}
	b1, err := fetch(ctx, sharedCredential(dirB, "claude:b"))
	if err != nil || len(b1) != 1 || b1[0].UsedPct != 33 || srv.usageCount() != 2 {
		t.Fatalf("dir b = %+v, %v, GETs %d; want its own used_pct 33", b1, err, srv.usageCount())
	}
	a2, err := fetch(ctx, sharedCredential(dirA, "claude:a"))
	if err != nil || len(a2) != 1 || a2[0].UsedPct != 9 || !a2[0].ReadAt.Equal(testNow) || srv.usageCount() != 2 {
		t.Fatalf("dir a second = %+v, %v, GETs %d; want the stored answer of dir a", a2, err, srv.usageCount())
	}
	tok := Credential{Provider: "anthropic", Harness: "claude", Account: "claude", Token: "a-test"}
	for i := 0; i < 2; i++ {
		lines, err := fetch(ctx, tok)
		if err != nil || len(lines) != 1 || lines[0].UsedPct != 9 {
			t.Fatalf("token read %d = %+v, %v; want the token's answer", i, lines, err)
		}
	}
	if got := srv.usageCount(); got != 4 {
		t.Fatalf("usage GETs with two token reads = %d, want 2 more (no sharing)", got)
	}
}

// TestSharedUsageBadFile: a broken or over-1-MiB file and a read-only dir still read.
func TestSharedUsageBadFile(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct{ name, content string }{
		{"broken file", "not json"},
		{"file over 1 MiB", strings.Repeat("a", 1<<20+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, clock := sharedNew(t)
			home, dir, fetch := sharedSetup(t, srv, clock, false)
			path := usagecache.Path(home)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			lines, err := fetch(ctx, sharedCredential(dir, "claude:a"))
			if err != nil || len(lines) != 2 || srv.usageCount() != 1 {
				t.Fatalf("read = %+v, %v, %d GETs; want two lines from one GET", lines, err, srv.usageCount())
			}
		})
	}
	t.Run("read-only directory", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("a read-only directory does not stop a write as root or on Windows")
		}
		srv, clock := sharedNew(t)
		home, dir, fetch := sharedSetup(t, srv, clock, false)
		cacheDir := filepath.Dir(usagecache.Path(home))
		if err := os.MkdirAll(cacheDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(cacheDir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(cacheDir, 0o700) })
		lines, err := fetch(ctx, sharedCredential(dir, "claude:a"))
		if err != nil || len(lines) != 2 || srv.usageCount() != 1 {
			t.Fatalf("read = %+v, %v, %d GETs; want two lines from one GET", lines, err, srv.usageCount())
		}
	})
}

// TestSharedUsageDefaultFetchers: two DefaultFetchers share one request; two
// NewBuiltin readers with an edited [provider.anthropic] table make two.
func TestSharedUsageDefaultFetchers(t *testing.T) {
	rt := &recordTransport{bodies: map[string]string{
		"api.anthropic.com/api/oauth/profile": activeProfileBody,
		"api.anthropic.com/api/oauth/usage":   `{"five_hour":{"utilization":9,"resets_at":"2099-01-01T00:00:00Z"},"seven_day":{"utilization":35.5,"resets_at":"2099-01-07T00:00:00Z"}}`,
	}}
	saved := http.DefaultTransport
	http.DefaultTransport = rt
	t.Cleanup(func() { http.DefaultTransport = saved })
	usageSeen := func() int {
		n := 0
		for _, seen := range rt.seen {
			if strings.Contains(seen, "/api/oauth/usage") {
				n++
			}
		}
		return n
	}
	ctx := context.Background()
	home := t.TempDir()
	dir := filepath.Join(home, ".claude")
	sharedLogin(t, dir, "f-test")
	cred := sharedCredential(dir, "claude:a")
	for i := 0; i < 2; i++ {
		lines, err := DefaultFetchers(home)["anthropic"](ctx, cred)
		if err != nil || len(lines) != 2 {
			t.Fatalf("DefaultFetchers read %d = %+v, %v; want two lines", i, lines, err)
		}
	}
	if got := usageSeen(); got != 1 {
		t.Fatalf("usage GETs from two DefaultFetchers = %d, want 1", got)
	}
	other := t.TempDir()
	otherDir := filepath.Join(other, ".claude")
	sharedLogin(t, otherDir, "f-test")
	writeQuotaFile(t, other, `
[provider.anthropic]
lane = "claude"
url = "https://api.anthropic.com/api/oauth/usage"
headers = { Authorization = "Bearer {token}" }
window = [
  { path = "five_hour", name = "5h" },
  { path = "seven_day", name = "1wk" },
]
used_pct = "utilization"
resets = "resets_at"
resets_format = "rfc3339"
color = "#123456"
`)
	s := loadSettingsFor(t, other)
	rt.seen = nil
	lane := config.Lane{Harness: "claude", Model: "sonnet"}
	for i := 0; i < 2; i++ {
		if _, checked, err := NewBuiltin(other, s).Read(ctx, lane); err != nil || !checked {
			t.Fatalf("NewBuiltin read %d: checked %v err %v", i, checked, err)
		}
	}
	if got := usageSeen(); got != 2 {
		t.Fatalf("usage GETs from two NewBuiltin readers with an edited table = %d, want 2", got)
	}
}
