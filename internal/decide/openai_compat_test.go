package decide

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeKey is a distinctive value used to prove the key never leaks.
const fakeKey = "sk-test-DEADBEEF-1234567890"

// recordedRequest is one request the fake endpoint received.
type recordedRequest struct {
	method string
	path   string
	header http.Header
	body   []byte
}

// fakeEndpoint is an httptest server that records requests and replies with a
// fixed status and body.
type fakeEndpoint struct {
	mu       sync.Mutex
	requests []recordedRequest
	status   int
	body     string
	delay    time.Duration
}

func (f *fakeEndpoint) handler(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.requests = append(f.requests, recordedRequest{
		method: r.Method,
		path:   r.URL.Path,
		header: r.Header.Clone(),
		body:   body,
	})
	f.mu.Unlock()

	if f.delay > 0 {
		time.Sleep(f.delay)
	}
	status := f.status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	io.WriteString(w, f.body)
}

func (f *fakeEndpoint) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func (f *fakeEndpoint) last(t *testing.T) recordedRequest {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		t.Fatal("no request reached the fake endpoint")
	}
	return f.requests[len(f.requests)-1]
}

// startFake starts a fake endpoint and returns it with its server.
func startFake(t *testing.T, status int, body string) (*fakeEndpoint, *httptest.Server) {
	t.Helper()
	f := &fakeEndpoint{status: status, body: body}
	srv := httptest.NewServer(http.HandlerFunc(f.handler))
	t.Cleanup(srv.Close)
	return f, srv
}

// chatReply builds a chat completions response body with one choice.
func chatReply(t *testing.T, content string) string {
	t.Helper()
	payload := map[string]any{
		"choices": []any{
			map[string]any{"message": map[string]any{"role": "assistant", "content": content}},
		},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal reply: %v", err)
	}
	return string(raw)
}

// choiceQuestion is a reversible choice question with two options.
func choiceQuestion() Question {
	return Question{
		Kind:       "choice",
		Text:       "Which colour should the banner use?",
		Options:    []string{"red", "blue"},
		Reversible: true,
	}
}

// TestOpenAICompatRequestShape checks method, path, body and auth header.
func TestOpenAICompatRequestShape(t *testing.T) {
	f, srv := startFake(t, http.StatusOK, chatReply(t, "blue"))
	d := OpenAICompat{
		Label:   "kenari",
		BaseURL: srv.URL + "/v1",
		Model:   "qwen3-5-397b-a17b:free",
		KeyEnv:  "ANJIR_TEST_KEY",
		Getenv:  func(string) string { return fakeKey },
	}

	ans, ok, err := d.Decide(context.Background(), choiceQuestion())
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if !ok {
		t.Fatal("Decide did not answer a valid choice question")
	}

	req := f.last(t)
	if req.method != http.MethodPost {
		t.Errorf("method = %q, want POST", req.method)
	}
	if req.path != "/v1/chat/completions" {
		t.Errorf("path = %q, want /v1/chat/completions", req.path)
	}
	if got := req.header.Get("Authorization"); got != "Bearer "+fakeKey {
		t.Errorf("Authorization = %q, want Bearer <key from ANJIR_TEST_KEY>", got)
	}
	if got := req.header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}

	var body struct {
		Model       string  `json:"model"`
		Temperature float64 `json:"temperature"`
		MaxTokens   int     `json:"max_tokens"`
		Messages    []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(req.body, &body); err != nil {
		t.Fatalf("request body is not JSON: %v", err)
	}
	if body.Model != "qwen3-5-397b-a17b:free" {
		t.Errorf("model = %q, want the configured model", body.Model)
	}
	if body.Temperature != 0 {
		t.Errorf("temperature = %v, want 0", body.Temperature)
	}
	if body.MaxTokens != 16 {
		t.Errorf("max_tokens = %d, want 16", body.MaxTokens)
	}
	if len(body.Messages) != 2 {
		t.Fatalf("messages = %d, want 2", len(body.Messages))
	}
	if body.Messages[0].Role != "system" {
		t.Errorf("first message role = %q, want system", body.Messages[0].Role)
	}
	if !strings.Contains(body.Messages[0].Content, "EXACTLY one of the offered options") {
		t.Errorf("system message does not carry the fixed instruction: %q", body.Messages[0].Content)
	}
	if body.Messages[1].Role != "user" {
		t.Errorf("second message role = %q, want user", body.Messages[1].Role)
	}
	user := body.Messages[1].Content
	if !strings.Contains(user, "Which colour should the banner use?") {
		t.Errorf("user message does not carry the question text: %q", user)
	}
	if !strings.Contains(user, "1. red") || !strings.Contains(user, "2. blue") {
		t.Errorf("user message does not carry the numbered options: %q", user)
	}

	if ans.Choice != "blue" {
		t.Errorf("Choice = %q, want blue", ans.Choice)
	}
	if ans.Source != "kenari" {
		t.Errorf("Source = %q, want kenari", ans.Source)
	}
	if ans.Model != "qwen3-5-397b-a17b:free" {
		t.Errorf("Model = %q, want the configured model", ans.Model)
	}
	if ans.Provider != strings.TrimPrefix(srv.URL, "http://") {
		t.Errorf("Provider = %q, want the host of BaseURL", ans.Provider)
	}
	if ans.Probability != nil {
		t.Errorf("Probability = %v, want nil", *ans.Probability)
	}
}

// TestOpenAICompatNoKeyNoHeader checks an empty KeyEnv sends no Authorization.
func TestOpenAICompatNoKeyNoHeader(t *testing.T) {
	f, srv := startFake(t, http.StatusOK, chatReply(t, "red"))
	d := OpenAICompat{
		Label:   "imajev",
		BaseURL: srv.URL + "/v1",
		Model:   "imajev-2b",
		Getenv:  func(string) string { t.Fatal("Getenv must not be called when KeyEnv is empty"); return "" },
	}

	if _, ok, err := d.Decide(context.Background(), choiceQuestion()); err != nil || !ok {
		t.Fatalf("Decide = (%v, %v), want an answer", ok, err)
	}
	if got := f.last(t).header.Get("Authorization"); got != "" {
		t.Errorf("Authorization = %q, want no header", got)
	}
}

// TestOpenAICompatMissingKeyEnv checks the error names the variable, not a value.
func TestOpenAICompatMissingKeyEnv(t *testing.T) {
	f, srv := startFake(t, http.StatusOK, chatReply(t, "red"))
	d := OpenAICompat{
		Label:   "kenari",
		BaseURL: srv.URL + "/v1",
		Model:   "m",
		KeyEnv:  "ANJIR_TEST_KEY_UNSET",
		Getenv:  func(string) string { return "" },
	}

	_, ok, err := d.Decide(context.Background(), choiceQuestion())
	if err == nil {
		t.Fatal("Decide returned no error for an unset key variable")
	}
	if ok {
		t.Error("Decide answered despite an unset key variable")
	}
	if !strings.Contains(err.Error(), "ANJIR_TEST_KEY_UNSET") {
		t.Errorf("error does not name the variable: %q", err.Error())
	}
	if f.count() != 0 {
		t.Errorf("endpoint received %d requests, want 0", f.count())
	}
}

// TestOpenAICompatKeyNeverLeaks checks the key value never appears in any
// produced string, even when the endpoint echoes it in an error body.
func TestOpenAICompatKeyNeverLeaks(t *testing.T) {
	leaky := `{"error":"invalid api key ` + fakeKey + `"}`
	f, srv := startFake(t, http.StatusUnauthorized, leaky)
	d := OpenAICompat{
		Label:   "kenari",
		BaseURL: srv.URL + "/v1",
		Model:   "m",
		KeyEnv:  "ANJIR_TEST_KEY",
		Getenv:  func(string) string { return fakeKey },
	}

	_, ok, err := d.Decide(context.Background(), choiceQuestion())
	if err == nil {
		t.Fatal("Decide returned no error for a 401")
	}
	if ok {
		t.Error("Decide answered despite a 401")
	}
	if strings.Contains(err.Error(), fakeKey) {
		t.Errorf("error text contains the key value: %q", err.Error())
	}
	if !strings.Contains(err.Error(), redacted) {
		t.Errorf("error text does not show the key was removed: %q", err.Error())
	}
	if f.count() != 1 {
		t.Errorf("endpoint received %d requests, want 1", f.count())
	}

	// The same failure through the Chain must not leak into the trail either.
	c := Chain{Deciders: []Decider{d}}
	result, chainErr := c.Decide(context.Background(), choiceQuestion())
	if chainErr != nil {
		t.Fatalf("Chain.Decide returned error: %v", chainErr)
	}
	if result.Decided {
		t.Error("Chain decided despite the decider failing")
	}
	for _, line := range result.Trail {
		if strings.Contains(line, fakeKey) {
			t.Errorf("trail line contains the key value: %q", line)
		}
	}
	if strings.Contains(UserLine(choiceQuestion(), result.Trail), fakeKey) {
		t.Error("user line contains the key value")
	}
}

// TestOpenAICompatReplyParsing checks the accepted reply forms.
func TestOpenAICompatReplyParsing(t *testing.T) {
	tests := []struct {
		name  string
		reply string
		want  string
	}{
		{"exact option", "blue", "blue"},
		{"case difference", "BLUE", "blue"},
		{"surrounding space", "  blue\n", "blue"},
		{"number", "2", "blue"},
		{"number with dot", "2.", "blue"},
		{"first number", "1", "red"},
		{"option with different case in list", "Red", "red"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, srv := startFake(t, http.StatusOK, chatReply(t, tt.reply))
			d := OpenAICompat{Label: "kenari", BaseURL: srv.URL + "/v1", Model: "m"}

			ans, ok, err := d.Decide(context.Background(), choiceQuestion())
			if err != nil {
				t.Fatalf("Decide returned error: %v", err)
			}
			if !ok {
				t.Fatal("Decide did not answer")
			}
			if ans.Choice != tt.want {
				t.Errorf("Choice = %q, want %q", ans.Choice, tt.want)
			}
		})
	}
}

// TestOpenAICompatJunkReply checks an unusable reply is an error, not an answer.
func TestOpenAICompatJunkReply(t *testing.T) {
	tests := []struct {
		name  string
		reply string
	}{
		{"prose", "I think blue is nicer"},
		{"out of range number", "3"},
		{"zero", "0"},
		{"empty", "   "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, srv := startFake(t, http.StatusOK, chatReply(t, tt.reply))
			d := OpenAICompat{Label: "kenari", BaseURL: srv.URL + "/v1", Model: "m"}

			_, ok, err := d.Decide(context.Background(), choiceQuestion())
			if err == nil {
				t.Fatal("Decide returned no error for a junk reply")
			}
			if ok {
				t.Error("Decide answered with a junk reply")
			}
			if !strings.Contains(err.Error(), "reply is not one of the options") {
				t.Errorf("error = %q, want it to say the reply is not an option", err.Error())
			}
		})
	}
}

// TestOpenAICompatJunkReplyTruncated checks the echoed reply is at most 40 runes.
func TestOpenAICompatJunkReplyTruncated(t *testing.T) {
	long := strings.Repeat("x", 200)
	_, srv := startFake(t, http.StatusOK, chatReply(t, long))
	d := OpenAICompat{Label: "kenari", BaseURL: srv.URL + "/v1", Model: "m"}

	_, _, err := d.Decide(context.Background(), choiceQuestion())
	if err == nil {
		t.Fatal("Decide returned no error for a junk reply")
	}
	if strings.Contains(err.Error(), long) {
		t.Error("error echoes the whole reply, want at most 40 runes")
	}
	if !strings.Contains(err.Error(), strings.Repeat("x", 40)) {
		t.Errorf("error does not echo the first 40 runes: %q", err.Error())
	}
	if strings.Contains(err.Error(), strings.Repeat("x", 41)) {
		t.Error("error echoes more than 40 runes of the reply")
	}
}

// TestOpenAICompatNon2xx checks the status code and a truncated body are reported.
func TestOpenAICompatNon2xx(t *testing.T) {
	long := strings.Repeat("y", 300)
	_, srv := startFake(t, http.StatusBadGateway, long)
	d := OpenAICompat{Label: "kenari", BaseURL: srv.URL + "/v1", Model: "m"}

	_, ok, err := d.Decide(context.Background(), choiceQuestion())
	if err == nil {
		t.Fatal("Decide returned no error for a 502")
	}
	if ok {
		t.Error("Decide answered despite a 502")
	}
	if !strings.Contains(err.Error(), "502") {
		t.Errorf("error does not carry the status code: %q", err.Error())
	}
	if strings.Contains(err.Error(), long) {
		t.Error("error echoes the whole body, want at most 120 runes")
	}
	if !strings.Contains(err.Error(), strings.Repeat("y", 120)) {
		t.Errorf("error does not echo the first 120 runes: %q", err.Error())
	}
	if strings.Contains(err.Error(), strings.Repeat("y", 121)) {
		t.Error("error echoes more than 120 runes of the body")
	}
}

// TestOpenAICompatMalformedJSON checks a broken body is an error.
func TestOpenAICompatMalformedJSON(t *testing.T) {
	_, srv := startFake(t, http.StatusOK, `{"choices": [`)
	d := OpenAICompat{Label: "kenari", BaseURL: srv.URL + "/v1", Model: "m"}

	_, ok, err := d.Decide(context.Background(), choiceQuestion())
	if err == nil {
		t.Fatal("Decide returned no error for malformed JSON")
	}
	if ok {
		t.Error("Decide answered with malformed JSON")
	}
	if !strings.Contains(err.Error(), "malformed response JSON") {
		t.Errorf("error = %q, want it to name malformed JSON", err.Error())
	}
}

// TestOpenAICompatEmptyChoices checks a response with no choices is an error.
func TestOpenAICompatEmptyChoices(t *testing.T) {
	_, srv := startFake(t, http.StatusOK, `{"choices": []}`)
	d := OpenAICompat{Label: "kenari", BaseURL: srv.URL + "/v1", Model: "m"}

	_, ok, err := d.Decide(context.Background(), choiceQuestion())
	if err == nil {
		t.Fatal("Decide returned no error for empty choices")
	}
	if ok {
		t.Error("Decide answered with empty choices")
	}
	if !strings.Contains(err.Error(), "no choices") {
		t.Errorf("error = %q, want it to say there are no choices", err.Error())
	}
}

// TestOpenAICompatTimeout checks a short Timeout fails instead of hanging.
func TestOpenAICompatTimeout(t *testing.T) {
	f := &fakeEndpoint{body: chatReply(t, "blue"), delay: 300 * time.Millisecond}
	srv := httptest.NewServer(http.HandlerFunc(f.handler))
	t.Cleanup(srv.Close)

	d := OpenAICompat{
		Label:   "kenari",
		BaseURL: srv.URL + "/v1",
		Model:   "m",
		Timeout: 30 * time.Millisecond,
	}

	start := time.Now()
	_, ok, err := d.Decide(context.Background(), choiceQuestion())
	if err == nil {
		t.Fatal("Decide returned no error for a slow endpoint")
	}
	if ok {
		t.Error("Decide answered despite a timeout")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("Decide took %v, want it to stop at the configured timeout", elapsed)
	}
}

// TestOpenAICompatContextCancel checks a cancelled context returns its error.
func TestOpenAICompatContextCancel(t *testing.T) {
	f, srv := startFake(t, http.StatusOK, chatReply(t, "blue"))
	d := OpenAICompat{Label: "kenari", BaseURL: srv.URL + "/v1", Model: "m"}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, ok, err := d.Decide(ctx, choiceQuestion())
	if err == nil {
		t.Fatal("Decide returned no error for a cancelled context")
	}
	if ok {
		t.Error("Decide answered with a cancelled context")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
	if err != context.Canceled {
		t.Errorf("error = %v, want the context error itself", err)
	}
	if f.count() != 0 {
		t.Errorf("endpoint received %d requests, want 0", f.count())
	}
}

// TestOpenAICompatContextCancelDuringRequest checks a cancel mid-flight returns
// the context error, not a transport error.
func TestOpenAICompatContextCancelDuringRequest(t *testing.T) {
	f := &fakeEndpoint{body: chatReply(t, "blue"), delay: 300 * time.Millisecond}
	srv := httptest.NewServer(http.HandlerFunc(f.handler))
	t.Cleanup(srv.Close)
	d := OpenAICompat{Label: "kenari", BaseURL: srv.URL + "/v1", Model: "m"}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()

	_, ok, err := d.Decide(ctx, choiceQuestion())
	if err == nil {
		t.Fatal("Decide returned no error for a cancelled request")
	}
	if ok {
		t.Error("Decide answered a cancelled request")
	}
	if err != context.Canceled {
		t.Errorf("error = %v, want the context error itself", err)
	}
}

// TestOpenAICompatGetenvDefault checks a nil Getenv reads the real environment.
func TestOpenAICompatGetenvDefault(t *testing.T) {
	t.Setenv("ANJIR_TEST_KEY_DEFAULT", fakeKey)
	f, srv := startFake(t, http.StatusOK, chatReply(t, "red"))
	d := OpenAICompat{Label: "kenari", BaseURL: srv.URL + "/v1", Model: "m", KeyEnv: "ANJIR_TEST_KEY_DEFAULT"}

	if _, ok, err := d.Decide(context.Background(), choiceQuestion()); err != nil || !ok {
		t.Fatalf("Decide = (%v, %v), want an answer", ok, err)
	}
	if got := f.last(t).header.Get("Authorization"); got != "Bearer "+fakeKey {
		t.Errorf("Authorization = %q, want the key from the environment", got)
	}
}

// TestOpenAICompatClientUsed checks a provided Client is used as it is.
func TestOpenAICompatClientUsed(t *testing.T) {
	f := &fakeEndpoint{body: chatReply(t, "blue"), delay: 300 * time.Millisecond}
	srv := httptest.NewServer(http.HandlerFunc(f.handler))
	t.Cleanup(srv.Close)
	d := OpenAICompat{
		Label:   "kenari",
		BaseURL: srv.URL + "/v1",
		Model:   "m",
		Client:  &http.Client{Timeout: 30 * time.Millisecond},
	}

	_, ok, err := d.Decide(context.Background(), choiceQuestion())
	if err == nil {
		t.Fatal("Decide returned no error for a slow endpoint with a short client timeout")
	}
	if ok {
		t.Error("Decide answered despite the client timeout")
	}
}

// TestOpenAICompatNotAnswered checks other questions are not sent.
func TestOpenAICompatNotAnswered(t *testing.T) {
	tests := []struct {
		name string
		q    Question
	}{
		{"one option", Question{Kind: "choice", Text: "Pick", Options: []string{"only"}, Reversible: true}},
		{"no options", Question{Kind: "choice", Text: "Pick", Reversible: true}},
		{"action kind", Question{Kind: "action", Text: "Run it", Action: "run", Reversible: true}},
		{"folder-trust kind", Question{Kind: "folder-trust", Text: "Allow?", Path: "/w", Worktree: "/w", Reversible: true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, srv := startFake(t, http.StatusOK, chatReply(t, "blue"))
			d := OpenAICompat{Label: "kenari", BaseURL: srv.URL + "/v1", Model: "m"}

			ans, ok, err := d.Decide(context.Background(), tt.q)
			if err != nil {
				t.Fatalf("Decide returned error: %v", err)
			}
			if ok {
				t.Error("Decide answered a question that is not a choice with two options")
			}
			if ans != (Answer{}) {
				t.Errorf("Answer = %+v, want the zero value", ans)
			}
			if f.count() != 0 {
				t.Errorf("endpoint received %d requests, want 0", f.count())
			}
		})
	}
}

// TestOpenAICompatTrailingSlash checks a trailing slash in BaseURL is handled.
func TestOpenAICompatTrailingSlash(t *testing.T) {
	f, srv := startFake(t, http.StatusOK, chatReply(t, "red"))
	d := OpenAICompat{Label: "kenari", BaseURL: srv.URL + "/v1/", Model: "m"}

	if _, ok, err := d.Decide(context.Background(), choiceQuestion()); err != nil || !ok {
		t.Fatalf("Decide = (%v, %v), want an answer", ok, err)
	}
	if got := f.last(t).path; got != "/v1/chat/completions" {
		t.Errorf("path = %q, want /v1/chat/completions", got)
	}
}

// TestOpenAICompatImajevStyle checks a local endpoint with no key uses the same code.
func TestOpenAICompatImajevStyle(t *testing.T) {
	f, srv := startFake(t, http.StatusOK, chatReply(t, "2"))
	d := OpenAICompat{
		Label:   "imajev",
		BaseURL: srv.URL + "/v1",
		Model:   "imajev-2b",
	}

	ans, ok, err := d.Decide(context.Background(), choiceQuestion())
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if !ok {
		t.Fatal("Decide did not answer")
	}
	if ans.Choice != "blue" {
		t.Errorf("Choice = %q, want blue", ans.Choice)
	}
	if ans.Source != "imajev" {
		t.Errorf("Source = %q, want imajev", ans.Source)
	}
	if got := f.last(t).header.Get("Authorization"); got != "" {
		t.Errorf("Authorization = %q, want no header for a local endpoint", got)
	}
}

// TestOpenAICompatBehindChainGate checks the Chain's Reversible gate applies to
// this adapter: no request when not reversible, one request when reversible.
func TestOpenAICompatBehindChainGate(t *testing.T) {
	f, srv := startFake(t, http.StatusOK, chatReply(t, "blue"))
	d := OpenAICompat{Label: "kenari", BaseURL: srv.URL + "/v1", Model: "qwen3-5-397b-a17b:free"}
	c := Chain{Deciders: []Decider{d}}

	blocked := choiceQuestion()
	blocked.Reversible = false
	result, err := c.Decide(context.Background(), blocked)
	if err != nil {
		t.Fatalf("Chain.Decide returned error: %v", err)
	}
	if result.Decided {
		t.Error("Chain decided a question that is not marked reversible")
	}
	if f.count() != 0 {
		t.Errorf("endpoint received %d requests, want 0", f.count())
	}
	if !trailContains(result.Trail, "kenari: skipped, not marked reversible") {
		t.Errorf("trail = %v, want the skip reason", result.Trail)
	}

	result, err = c.Decide(context.Background(), choiceQuestion())
	if err != nil {
		t.Fatalf("Chain.Decide returned error: %v", err)
	}
	if !result.Decided {
		t.Fatalf("Chain did not decide a reversible question, trail = %v", result.Trail)
	}
	if f.count() != 1 {
		t.Errorf("endpoint received %d requests, want 1", f.count())
	}
	if result.Answer.Choice != "blue" {
		t.Errorf("Choice = %q, want blue", result.Answer.Choice)
	}

	host := strings.TrimPrefix(srv.URL, "http://")
	want := "choice: blue by kenari (" + host + "/qwen3-5-397b-a17b:free) p=empty"
	if got := result.Answer.EventLine(choiceQuestion()); got != want {
		t.Errorf("EventLine = %q, want %q", got, want)
	}
}

// TestOpenAICompatTimeoutDefault checks a zero Timeout means 20 seconds.
func TestOpenAICompatTimeoutDefault(t *testing.T) {
	d := OpenAICompat{Label: "kenari"}
	if got := d.timeout(); got != 20*time.Second {
		t.Errorf("timeout() = %v, want 20s", got)
	}
	d.Timeout = 3 * time.Second
	if got := d.timeout(); got != 3*time.Second {
		t.Errorf("timeout() = %v, want the configured 3s", got)
	}
}

// boundaryKey is a key with no common substrings, so a test can search for any
// prefix of it without false positives.
const boundaryKey = "sk-Zq7Xv3Kp9Wm2Rt5Yb8Nc4Ld6"

// assertNoKeyPrefix fails when text contains any substring of key of 4 or more
// bytes. A truncated key prefix is a leak even when the whole key is not there.
func assertNoKeyPrefix(t *testing.T, text, key string) {
	t.Helper()
	for i := 0; i+4 <= len(key); i++ {
		for l := 4; i+l <= len(key); l++ {
			if strings.Contains(text, key[i:i+l]) {
				t.Fatalf("text contains a %d-byte piece of the key at offset %d: %q", l, i, text)
			}
		}
	}
}

// TestOpenAICompatKeyAtTruncationBoundary checks redaction happens before
// truncation, so a key cut by the 120-rune body cap or the 40-rune reply cap
// leaves no prefix behind, in the error or in the Chain trail.
func TestOpenAICompatKeyAtTruncationBoundary(t *testing.T) {
	t.Run("body", func(t *testing.T) {
		body := strings.Repeat("a", 110) + boundaryKey + strings.Repeat("b", 100)
		_, srv := startFake(t, http.StatusUnauthorized, body)
		d := OpenAICompat{
			Label:   "kenari",
			BaseURL: srv.URL + "/v1",
			Model:   "m",
			KeyEnv:  "ANJIR_TEST_KEY",
			Getenv:  func(string) string { return boundaryKey },
		}

		_, _, err := d.Decide(context.Background(), choiceQuestion())
		if err == nil {
			t.Fatal("Decide returned no error for a 401")
		}
		assertNoKeyPrefix(t, err.Error(), boundaryKey)

		result, chainErr := Chain{Deciders: []Decider{d}}.Decide(context.Background(), choiceQuestion())
		if chainErr != nil {
			t.Fatalf("Chain.Decide returned error: %v", chainErr)
		}
		for _, line := range result.Trail {
			assertNoKeyPrefix(t, line, boundaryKey)
		}
	})

	t.Run("reply", func(t *testing.T) {
		reply := strings.Repeat("x", 30) + boundaryKey + strings.Repeat("y", 100)
		_, srv := startFake(t, http.StatusOK, chatReply(t, reply))
		d := OpenAICompat{
			Label:   "kenari",
			BaseURL: srv.URL + "/v1",
			Model:   "m",
			KeyEnv:  "ANJIR_TEST_KEY",
			Getenv:  func(string) string { return boundaryKey },
		}

		_, _, err := d.Decide(context.Background(), choiceQuestion())
		if err == nil {
			t.Fatal("Decide returned no error for a junk reply")
		}
		assertNoKeyPrefix(t, err.Error(), boundaryKey)

		result, chainErr := Chain{Deciders: []Decider{d}}.Decide(context.Background(), choiceQuestion())
		if chainErr != nil {
			t.Fatalf("Chain.Decide returned error: %v", chainErr)
		}
		for _, line := range result.Trail {
			assertNoKeyPrefix(t, line, boundaryKey)
		}
	})
}

// errorTransport is a RoundTripper that always fails with a fixed error.
type errorTransport struct{ err error }

func (e errorTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, e.err
}

// TestOpenAICompatTransportErrorRedacted checks a transport error that carries
// the key is redacted, and that a cancelled context still wins.
func TestOpenAICompatTransportErrorRedacted(t *testing.T) {
	client := &http.Client{Transport: errorTransport{err: errors.New("dial failed for " + boundaryKey)}}
	d := OpenAICompat{
		Label:   "kenari",
		BaseURL: "http://127.0.0.1:1/v1",
		Model:   "m",
		KeyEnv:  "ANJIR_TEST_KEY",
		Getenv:  func(string) string { return boundaryKey },
		Client:  client,
	}

	_, ok, err := d.Decide(context.Background(), choiceQuestion())
	if err == nil {
		t.Fatal("Decide returned no error for a failing transport")
	}
	if ok {
		t.Error("Decide answered despite a failing transport")
	}
	assertNoKeyPrefix(t, err.Error(), boundaryKey)
	if !strings.Contains(err.Error(), redacted) {
		t.Errorf("error does not show the key was removed: %q", err.Error())
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err = d.Decide(ctx, choiceQuestion())
	if err != context.Canceled {
		t.Errorf("error = %v, want the context error itself", err)
	}
}

// TestOpenAICompatRedirectNotFollowed checks a 3xx is an error, not a second
// request, and that an injected client is not mutated.
func TestOpenAICompatRedirectNotFollowed(t *testing.T) {
	tests := []struct {
		name   string
		client *http.Client
	}{
		{"default client", nil},
		{"injected client", &http.Client{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var targetHits int
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				targetHits++
				io.WriteString(w, chatReply(t, "blue"))
			}))
			t.Cleanup(target.Close)

			redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, target.URL, http.StatusFound)
			}))
			t.Cleanup(redirector.Close)

			d := OpenAICompat{
				Label:   "kenari",
				BaseURL: redirector.URL + "/v1",
				Model:   "m",
				Client:  tt.client,
			}

			_, ok, err := d.Decide(context.Background(), choiceQuestion())
			if err == nil {
				t.Fatal("Decide returned no error for a 302")
			}
			if ok {
				t.Error("Decide answered a redirect")
			}
			if !strings.Contains(err.Error(), "302") {
				t.Errorf("error does not carry the status code: %q", err.Error())
			}
			if targetHits != 0 {
				t.Errorf("redirect target received %d requests, want 0", targetHits)
			}
			if tt.client != nil && tt.client.CheckRedirect != nil {
				t.Error("injected client was mutated: CheckRedirect is set")
			}
		})
	}
}

// errorReader is a response body whose Read always fails.
type errorReader struct{ err error }

func (e errorReader) Read([]byte) (int, error) { return 0, e.err }
func (e errorReader) Close() error             { return nil }

// bodyTransport returns a fixed response with the given body.
type bodyTransport struct{ body io.ReadCloser }

func (b bodyTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: b.body, Header: make(http.Header)}, nil
}

// TestOpenAICompatReadErrorRedacted checks a body read error carrying the key
// is redacted.
func TestOpenAICompatReadErrorRedacted(t *testing.T) {
	client := &http.Client{Transport: bodyTransport{body: errorReader{err: errors.New("read broke on " + boundaryKey)}}}
	d := OpenAICompat{
		Label:   "kenari",
		BaseURL: "http://127.0.0.1:1/v1",
		Model:   "m",
		KeyEnv:  "ANJIR_TEST_KEY",
		Getenv:  func(string) string { return boundaryKey },
		Client:  client,
	}

	_, ok, err := d.Decide(context.Background(), choiceQuestion())
	if err == nil {
		t.Fatal("Decide returned no error for a failing body read")
	}
	if ok {
		t.Error("Decide answered despite a failing body read")
	}
	assertNoKeyPrefix(t, err.Error(), boundaryKey)
	if !strings.Contains(err.Error(), redacted) {
		t.Errorf("error does not show the key was removed: %q", err.Error())
	}
}

// TestOpenAICompatBuildErrorRedacted checks a request build error carrying the
// key in the URL is redacted.
func TestOpenAICompatBuildErrorRedacted(t *testing.T) {
	d := OpenAICompat{
		Label:   "kenari",
		BaseURL: "http://[::1/" + boundaryKey,
		Model:   "m",
		KeyEnv:  "ANJIR_TEST_KEY",
		Getenv:  func(string) string { return boundaryKey },
	}

	_, ok, err := d.Decide(context.Background(), choiceQuestion())
	if err == nil {
		t.Fatal("Decide returned no error for an invalid BaseURL")
	}
	if ok {
		t.Error("Decide answered despite an invalid BaseURL")
	}
	assertNoKeyPrefix(t, err.Error(), boundaryKey)
	if !strings.Contains(err.Error(), redacted) {
		t.Errorf("error does not show the key was removed: %q", err.Error())
	}
}
