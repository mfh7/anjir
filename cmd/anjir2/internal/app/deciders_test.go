package app_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/decide"
)

// With no [[deciders]] the chain is rules only: no network by default.
func TestBuildChainNoDecidersIsRulesOnly(t *testing.T) {
	c := app.BuildChain(config.Project{})
	if len(c.Deciders) != 1 {
		t.Fatalf("got %d deciders, want 1", len(c.Deciders))
	}
	if _, ok := c.Deciders[0].(decide.Rules); !ok {
		t.Fatalf("first decider = %T, want decide.Rules", c.Deciders[0])
	}
}

// The chain keeps the file order and passes every field through.
func TestBuildChainOrderAndFields(t *testing.T) {
	p := config.Project{
		DecideThreshold: 0.5,
		Deciders: []config.DeciderConfig{
			{Name: "kenari", Type: "openai_compat", BaseURL: "https://api.kenari.id/v1", Model: "qwen", KeyEnv: "KENARI_API_KEY", TimeoutSeconds: 30},
			{Name: "imajev", Type: "openai_compat", BaseURL: "http://127.0.0.1:8080/v1", Model: "imajev", TimeoutSeconds: 20},
		},
	}
	c := app.BuildChain(p)
	if c.Threshold != 0.5 {
		t.Fatalf("threshold = %v, want 0.5", c.Threshold)
	}
	if len(c.Deciders) != 3 {
		t.Fatalf("got %d deciders, want 3", len(c.Deciders))
	}
	if _, ok := c.Deciders[0].(decide.Rules); !ok {
		t.Fatalf("first decider = %T, want decide.Rules", c.Deciders[0])
	}
	first, ok := c.Deciders[1].(decide.OpenAICompat)
	if !ok {
		t.Fatalf("second decider = %T, want decide.OpenAICompat", c.Deciders[1])
	}
	if first.Label != "kenari" || first.BaseURL != "https://api.kenari.id/v1" || first.Model != "qwen" ||
		first.KeyEnv != "KENARI_API_KEY" || first.Timeout.Seconds() != 30 {
		t.Fatalf("first model decider = %+v", first)
	}
	second, ok := c.Deciders[2].(decide.OpenAICompat)
	if !ok {
		t.Fatalf("third decider = %T, want decide.OpenAICompat", c.Deciders[2])
	}
	if second.Label != "imajev" || second.BaseURL != "http://127.0.0.1:8080/v1" || second.Model != "imajev" ||
		second.KeyEnv != "" || second.Timeout.Seconds() != 20 {
		t.Fatalf("second model decider = %+v", second)
	}
}

// The built chain really calls the configured model and base_url, with the key
// read from the environment variable named by key_env.
func TestBuildChainCallsConfiguredEndpoint(t *testing.T) {
	const key = "test-key-value"
	t.Setenv("ANJIR_TEST_DECIDER_KEY", key)

	var gotPath, gotAuth, gotModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		var body struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		gotModel = body.Model
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"yes"}}]}`))
	}))
	defer srv.Close()

	p := config.Project{
		DecideThreshold: 0.8,
		Deciders: []config.DeciderConfig{{
			Name: "fake", Type: "openai_compat", BaseURL: srv.URL + "/v1",
			Model: "test-model", KeyEnv: "ANJIR_TEST_DECIDER_KEY", TimeoutSeconds: 20,
		}},
	}
	c := app.BuildChain(p)
	q := decide.Question{Kind: "choice", Text: "pick one", Options: []string{"yes", "no"}, Reversible: true}
	res, err := c.Decide(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Decided || res.Answer.Choice != "yes" || res.Answer.Source != "fake" {
		t.Fatalf("result = %+v, want the fake decider answer", res)
	}
	if gotPath != "/v1/chat/completions" {
		t.Fatalf("path = %q, want /v1/chat/completions", gotPath)
	}
	if gotAuth != "Bearer "+key {
		t.Fatalf("Authorization = %q, want the key from the environment", gotAuth)
	}
	if gotModel != "test-model" {
		t.Fatalf("model = %q, want test-model", gotModel)
	}
}
