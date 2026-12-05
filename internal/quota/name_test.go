package quota

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOrgName(t *testing.T) {
	for raw, want := range map[string]string{
		"Team 1":                "Team 1",
		"  Acme \t Labs ":       "Acme Labs",
		"":                      "",
		"bad\x1b[31m":           "",
		strings.Repeat("é", 40): strings.Repeat("é", 40),
		strings.Repeat("a", 41): "",
	} {
		if got := OrgName(raw); got != want {
			t.Errorf("OrgName(%q) = %q, want %q", raw, got, want)
		}
	}
}

// TestAnthropicGatedFetcherName: the organization name of the gate's profile
// answer goes on every usage line as its display name, and on the failed line
// of a usage read that fails, with the plan; the machine form shows neither.
func TestAnthropicGatedFetcherName(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	writeClaudeLogin(t, dir, "f-test", time.Now().Add(time.Hour))
	srv := newGateServer(t)
	srv.setProfile("f-test", gateAnswer{http.StatusOK, `{"organization":{"subscription_status":"active",` +
		`"rate_limit_tier":"default_claude_max_5x","name":"Team 1"},"account":{"has_claude_max":true,"has_claude_pro":false}}`})
	kc := newClaudeKeychain()
	gate := ClaudeGate{Client: srv.srv.Client(), URL: srv.srv.URL + "/profile",
		Path: filepath.Join(t.TempDir(), "lane-liveness.json"), Now: func() time.Time { return testNow }}
	c := Credential{Provider: "anthropic", Harness: "claude", Account: "claude:a", ConfigDir: dir}

	lines, err := AnthropicGatedFetcher(srv.srv.Client(), srv.srv.URL+"/usage", dir, kc.read, gate)(ctx, c)
	if err != nil || len(lines) != 2 {
		t.Fatalf("fetch: %+v, %v; want two lines", lines, err)
	}
	for _, l := range lines {
		if l.Name != "Team 1" || l.Plan != "Max 5x" {
			t.Errorf("%s: Name %q Plan %q, want Team 1 and Max 5x", l.Window, l.Name, l.Plan)
		}
		bare := l
		bare.Name = ""
		if l.String() != bare.String() {
			t.Errorf("String = %q with a name, want %q", l.String(), bare.String())
		}
	}

	_, err = AnthropicGatedFetcher(srv.srv.Client(), srv.srv.URL+"/gone", dir, kc.read, gate)(ctx, c)
	if err == nil {
		t.Fatal("fetch of a failing usage URL: no error")
	}
	l := failedLine("claude", "claude:a", err)
	if l.Name != "Team 1" || l.Plan != "Max 5x" || l.Reason != "HTTP 404" {
		t.Errorf("failed line = %+v, want Name Team 1, Plan Max 5x, Reason HTTP 404", l)
	}
	if want := FailedLine("claude", "claude:a", "HTTP 404").String(); l.String() != want {
		t.Errorf("String = %q, want %q", l.String(), want)
	}
	if prof, _ := srv.counts(); prof != 1 {
		t.Errorf("server saw %d profile GETs, want 1", prof)
	}
}
