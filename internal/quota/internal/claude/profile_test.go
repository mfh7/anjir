package claude

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
)

// profileBody is an active profile with both plan flags off, the answer that
// makes a login usable.
const profileBody = `{"organization":{"subscription_status":"active"},` +
	`"account":{"has_claude_max":false,"has_claude_pro":false}}`

func TestProfileReadSendsBearer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		// One header, the bearer token, and nothing else (v1 sends one).
		if got := r.Header.Values("Authorization"); len(got) != 1 || got[0] != "Bearer p-test" {
			t.Errorf("Authorization = %q, want one bearer token", got)
		}
		w.Write([]byte(profileBody))
	}))
	defer srv.Close()

	got, err := ReadProfile(context.Background(), srv.Client(), srv.URL, "p-test")
	if err != nil {
		t.Fatalf("ReadProfile: %v", err)
	}
	if want := (Standing{Usable: true}); got != want {
		t.Errorf("Standing = %+v, want %+v", got, want)
	}
}

// TestProfileClassify pins v1's R1 rule branch for branch, both reason forms
// and the narrowing of a status that could carry an escape sequence.
func TestProfileClassify(t *testing.T) {
	cases := []struct {
		name string
		body string
		want Standing
	}{
		{
			"active",
			`{"organization":{"subscription_status":"active"},"account":{"has_claude_max":false,"has_claude_pro":false}}`,
			Standing{Usable: true},
		},
		{
			"canceled with max",
			`{"organization":{"subscription_status":"canceled"},"account":{"has_claude_max":true,"has_claude_pro":false}}`,
			Standing{Usable: true, Plan: "Max"},
		},
		{
			"canceled with pro",
			`{"organization":{"subscription_status":"canceled"},"account":{"has_claude_max":false,"has_claude_pro":true}}`,
			Standing{Usable: true, Plan: "Pro"},
		},
		{
			"canceled with billing",
			`{"organization":{"subscription_status":"canceled","billing_type":"stripe_subscription"},` +
				`"account":{"has_claude_max":false,"has_claude_pro":false}}`,
			Standing{Reason: "subscription_status=canceled billing_type=stripe_subscription"},
		},
		{
			"canceled without billing",
			`{"organization":{"subscription_status":"canceled"},"account":{"has_claude_max":false,"has_claude_pro":false}}`,
			Standing{Reason: "subscription_status=canceled"},
		},
		{
			"canceled with a numeric billing",
			`{"organization":{"subscription_status":"canceled","billing_type":5},` +
				`"account":{"has_claude_max":false,"has_claude_pro":false}}`,
			Standing{Reason: "subscription_status=canceled"},
		},
		{
			"hostile status",
			`{"organization":{"subscription_status":"bad\u001b[31m"},"account":{"has_claude_max":false,"has_claude_pro":false}}`,
			Standing{Reason: "subscription_status=other"},
		},
		{
			"hostile billing",
			`{"organization":{"subscription_status":"canceled","billing_type":"a b"},` +
				`"account":{"has_claude_max":false,"has_claude_pro":false}}`,
			Standing{Reason: "subscription_status=canceled billing_type=other"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ClassifyProfile([]byte(c.body))
			if err != nil {
				t.Fatalf("ClassifyProfile: %v", err)
			}
			if got != c.want {
				t.Errorf("Standing = %+v, want %+v", got, c.want)
			}
		})
	}

	// Every "no answer" branch of v1 R1 (quota_lib.py:374-384).
	for _, c := range []struct{ name, body string }{
		{"array", `[]`},
		{"null", `null`},
		{"string", `"x"`},
		{"number", `5`},
		{"empty object", `{}`},
		{"organization null", `{"organization":null,"account":{}}`},
		{"organization string", `{"organization":"x","account":{}}`},
		{"account absent", `{"organization":{"subscription_status":"active"}}`},
		{"account string", `{"organization":{"subscription_status":"active"},"account":"x"}`},
		{"status absent", `{"organization":{},"account":{"has_claude_max":false,"has_claude_pro":false}}`},
		{"status number", `{"organization":{"subscription_status":5},"account":{"has_claude_max":false,"has_claude_pro":false}}`},
		{"has_max string", `{"organization":{"subscription_status":"active"},"account":{"has_claude_max":"true","has_claude_pro":false}}`},
		{"has_max null", `{"organization":{"subscription_status":"active"},"account":{"has_claude_max":null,"has_claude_pro":false}}`},
		{"has_max absent", `{"organization":{"subscription_status":"active"},"account":{"has_claude_pro":false}}`},
		{"has_pro absent", `{"organization":{"subscription_status":"active"},"account":{"has_claude_max":false}}`},
		{"has_pro number", `{"organization":{"subscription_status":"active"},"account":{"has_claude_max":false,"has_claude_pro":1}}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := ClassifyProfile([]byte(c.body))
			if !errors.Is(err, httpget.ErrShape) {
				t.Fatalf("err = %v, want ErrShape", err)
			}
			if got := err.Error(); !strings.HasPrefix(got, "claude profile has no verdict") {
				t.Errorf("err = %q, want it to start with the no-verdict text", got)
			}
		})
	}

	// A broken body is a JSON error, not a shape one.
	_, err := ClassifyProfile([]byte(`{`))
	var se *json.SyntaxError
	if !errors.As(err, &se) {
		t.Fatalf("err = %v (%T), want *json.SyntaxError", err, err)
	}
	if errors.Is(err, httpget.ErrShape) {
		t.Errorf("err = %v, want no ErrShape", err)
	}
}

func TestProfileReadErrors(t *testing.T) {
	cases := []struct {
		name   string
		status int
		header map[string]string
	}{
		{"unauthorized", http.StatusUnauthorized, nil},
		{"rate limited", http.StatusTooManyRequests, map[string]string{"Retry-After": "30"}},
		{"redirect", http.StatusFound, map[string]string{"Location": "https://example.invalid/elsewhere"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if got := r.Header.Get("Authorization"); got != "Bearer p-test" {
					t.Errorf("Authorization = %q, want the bearer token", got)
				}
				for name, value := range c.header {
					w.Header().Set(name, value)
				}
				w.WriteHeader(c.status)
			}))
			defer srv.Close()

			_, err := ReadProfile(context.Background(), srv.Client(), srv.URL, "p-test")
			var se *httpget.StatusError
			if !errors.As(err, &se) || se.Code != c.status {
				t.Fatalf("err = %v, want *httpget.StatusError %d", err, c.status)
			}
			if strings.Contains(err.Error(), "p-test") {
				t.Errorf("err = %q leaks the token", err)
			}
		})
	}

	// A body that does not parse is the JSON error, and its text is the body's
	// offset, never the token.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{`))
	}))
	defer srv.Close()
	_, err := ReadProfile(context.Background(), srv.Client(), srv.URL, "p-test")
	var se *json.SyntaxError
	if !errors.As(err, &se) {
		t.Fatalf("err = %v (%T), want *json.SyntaxError", err, err)
	}
	if errors.Is(err, httpget.ErrShape) {
		t.Errorf("err = %v, want no ErrShape", err)
	}
	if strings.Contains(err.Error(), "p-test") {
		t.Errorf("err = %q leaks the token", err)
	}
}

// TestProfilePlan pins v1's claude_plan_from_profile order (quota_lib.py:309-324)
// before titling: the tier without default_ and claude_, then Max, then Pro,
// then the organization type without claude_; a not usable profile carries
// its plan too.
func TestProfilePlan(t *testing.T) {
	for _, tc := range []struct {
		name, org, account, want string
	}{
		{"tier", `"rate_limit_tier":"default_claude_max_5x"`, `false,"has_claude_pro":false`, "max_5x"},
		{"tier without prefixes", `"rate_limit_tier":"team_1"`, `false,"has_claude_pro":false`, "team_1"},
		{"generic tier, max", `"rate_limit_tier":"default_claude_ai"`, `true,"has_claude_pro":false`, "Max"},
		{"no tier, pro", `"billing_type":"x"`, `false,"has_claude_pro":true`, "Pro"},
		{"numeric tier, organization type", `"rate_limit_tier":5,"organization_type":"claude_team"`, `false,"has_claude_pro":false`, "team"},
		{"nothing", `"organization_type":null`, `false,"has_claude_pro":false`, ""},
	} {
		body := `{"organization":{"subscription_status":"active",` + tc.org + `},"account":{"has_claude_max":` + tc.account + `}}`
		got, err := ClassifyProfile([]byte(body))
		if err != nil || !got.Usable || got.Plan != tc.want {
			t.Errorf("%s: Standing = %+v, %v; want usable with plan %q", tc.name, got, err, tc.want)
		}
	}
	got, err := ClassifyProfile([]byte(`{"organization":{"subscription_status":"canceled","organization_type":"claude_team"},` +
		`"account":{"has_claude_max":false,"has_claude_pro":false}}`))
	if err != nil || got.Usable || got.Plan != "team" {
		t.Errorf("not usable: Standing = %+v, %v; want plan %q", got, err, "team")
	}
}

// TestProfileOrg: the organization's name is read with the verdict, also for a
// not usable standing; a missing name or one that is not a string is "".
func TestProfileOrg(t *testing.T) {
	for body, want := range map[string]string{
		`{"organization":{"subscription_status":"active","name":"Team 1"},"account":{"has_claude_max":false,"has_claude_pro":false}}`: "Team 1",
		`{"organization":{"subscription_status":"active"},"account":{"has_claude_max":false,"has_claude_pro":false}}`:                 "",
		`{"organization":{"subscription_status":"active","name":7},"account":{"has_claude_max":false,"has_claude_pro":false}}`:        "",
	} {
		if got, err := ClassifyProfile([]byte(body)); err != nil || !got.Usable || got.Org != want {
			t.Errorf("ClassifyProfile(%s) = %+v, %v; want usable, Org %q", body, got, err, want)
		}
	}
	got, err := ClassifyProfile([]byte(`{"organization":{"subscription_status":"canceled","name":"Old"},` +
		`"account":{"has_claude_max":false,"has_claude_pro":false}}`))
	if err != nil || got.Usable || got.Org != "Old" {
		t.Errorf("canceled = %+v, %v; want not usable, Org Old", got, err)
	}
}
