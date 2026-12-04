package quota

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/provtable"
)

func TestPlanName(t *testing.T) {
	for raw, want := range map[string]string{
		"max_5x":                "Max 5x",
		"plus":                  "Plus",
		"lite":                  "Lite",
		"Max":                   "Max",
		"":                      "",
		"  team_ 1 ":            "Team 1",
		"bad\x1b[31m":           "",
		strings.Repeat("a", 40): "A" + strings.Repeat("a", 39),
		strings.Repeat("a", 41): "",
	} {
		if got := PlanName(raw); got != want {
			t.Errorf("PlanName(%q) = %q, want %q", raw, got, want)
		}
	}
}

// TestTableFetcherPlan: the built-in openai, kenari and zai tables read the plan
// name from the usage body they already fetch and put it on every line; no
// second request is made.
func TestTableFetcherPlan(t *testing.T) {
	ps, err := provtable.Defaults()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		provider, body, want string
		lines                int
	}{
		{"openai", `{"plan_type":"plus","rate_limit":{"primary_window":{"used_percent":17},"secondary_window":{"used_percent":3}}}`, "Plus", 2},
		{"kenari", `{"plan":{"name":"studio","windows":{"month":{"used_rp":1,"remaining_rp":9},"week":{"used_rp":1,"remaining_rp":3}}}}`, "Studio", 2},
		{"zai", `{"data":{"level":"lite","limits":[{"unit":3,"number":5,"currentValue":1,"usage":10}]}}`, "Lite", 1},
		{"openai", `{"rate_limit":{"primary_window":{"used_percent":17}}}`, "", 1},
	} {
		gets := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gets++
			io.WriteString(w, tc.body)
		}))
		p := ps[tc.provider]
		p.URL = srv.URL
		lines, err := TableFetcher(srv.Client(), p)(context.Background(), Credential{Account: "a"})
		srv.Close()
		if err != nil || len(lines) != tc.lines || gets != 1 {
			t.Fatalf("%s: %d lines, %v, %d GETs; want %d lines and one GET", tc.provider, len(lines), err, gets, tc.lines)
		}
		for _, l := range lines {
			if l.Plan != tc.want {
				t.Errorf("%s %s: Plan = %q, want %q", tc.provider, l.Window, l.Plan, tc.want)
			}
		}
	}
}

// TestAnthropicGatedFetcherPlan: the gate's profile answer names the plan; it
// goes on every usage line, from the fresh answer and from the cached one, with
// one profile GET in all.
func TestAnthropicGatedFetcherPlan(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	writeClaudeLogin(t, dir, "f-test", time.Now().Add(time.Hour))
	srv := newGateServer(t)
	srv.setProfile("f-test", gateAnswer{http.StatusOK, `{"organization":{"subscription_status":"active",` +
		`"rate_limit_tier":"default_claude_max_5x"},"account":{"has_claude_max":true,"has_claude_pro":false}}`})
	kc := newClaudeKeychain()
	path := filepath.Join(t.TempDir(), "lane-liveness.json")
	for i := 0; i < 2; i++ {
		fetch := AnthropicGatedFetcher(srv.srv.Client(), srv.srv.URL+"/usage", dir, kc.read,
			ClaudeGate{Client: srv.srv.Client(), URL: srv.srv.URL + "/profile", Path: path,
				Now: func() time.Time { return testNow }})
		lines, err := fetch(ctx, Credential{Provider: "anthropic", Harness: "claude", Account: "claude:a", ConfigDir: dir})
		if err != nil || len(lines) != 2 {
			t.Fatalf("fetch %d: %+v, %v; want two lines", i, lines, err)
		}
		for _, l := range lines {
			if l.Plan != "Max 5x" {
				t.Errorf("fetch %d %s: Plan = %q, want Max 5x", i, l.Window, l.Plan)
			}
		}
	}
	if prof, use := srv.counts(); prof != 1 || use != 2 {
		t.Errorf("server saw %d profile and %d usage GETs, want 1 and 2", prof, use)
	}
}

// TestLineStringIgnoresPlan: the machine form of a line is the same with and
// without a plan, so `anjir2 quota` output does not change.
func TestLineStringIgnoresPlan(t *testing.T) {
	l := Line{Lane: "openai", Account: "a", Window: "5h", UsedPct: 17, HasUsedPct: true, Source: "api", State: "ok"}
	withPlan := l
	withPlan.Plan = "Plus"
	if l.String() != withPlan.String() {
		t.Errorf("String = %q with a plan, want %q", withPlan.String(), l.String())
	}
}
