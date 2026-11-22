package quota

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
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
