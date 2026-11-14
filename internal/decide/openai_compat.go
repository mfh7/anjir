package decide

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	// defaultOpenAICompatTimeout is used when Timeout is zero and Client is nil.
	defaultOpenAICompatTimeout = 20 * time.Second
	// maxReplyEcho is how many runes of an unusable reply an error may show.
	maxReplyEcho = 40
	// maxBodyEcho is how many runes of a non-2xx body an error may show.
	maxBodyEcho = 120
	// maxResponseBytes caps how much of a response body is read.
	maxResponseBytes = 1 << 20
	// redacted replaces the API key value in any text that leaves the adapter.
	redacted = "[redacted]"
)

// systemInstruction is the fixed English instruction sent to the model.
const systemInstruction = "You are a decision helper. Reply with EXACTLY one of the offered options and nothing else."

// OpenAICompat is a Decider for any OpenAI-compatible chat completions endpoint.
// Label is the configuration name (for example "kenari" or "imajev").
// BaseURL is the endpoint root, for example https://api.kenari.id/v1.
// Model is the model id sent in the request.
// KeyEnv is the NAME of the environment variable that holds the API key; the
// key itself is never stored, logged, or put into an error, an Answer or a
// trail line. An empty KeyEnv means no Authorization header.
// Timeout is used only when Client is nil; zero means 20 seconds.
// Getenv defaults to os.Getenv.
type OpenAICompat struct {
	Label   string
	BaseURL string
	Model   string
	KeyEnv  string
	Timeout time.Duration
	Client  *http.Client
	Getenv  func(string) string
}

// Name returns the configuration label.
func (o OpenAICompat) Name() string {
	return o.Label
}

// chatMessage is one message in a chat completions request.
type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// chatRequest is the request body sent to the endpoint.
type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	MaxTokens   int           `json:"max_tokens"`
}

// chatResponse is the part of the response body the adapter reads.
type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// Decide answers a "choice" question with at least two options.
// Any other question returns (Answer{}, false, nil) and sends nothing.
// Every failure returns (Answer{}, false, err) so the Chain skips this decider.
func (o OpenAICompat) Decide(ctx context.Context, q Question) (Answer, bool, error) {
	if q.Kind != "choice" || len(q.Options) < 2 {
		return Answer{}, false, nil
	}

	key, err := o.apiKey()
	if err != nil {
		return Answer{}, false, err
	}

	body, err := json.Marshal(chatRequest{
		Model: o.Model,
		Messages: []chatMessage{
			{Role: "system", Content: systemInstruction},
			{Role: "user", Content: userPrompt(q)},
		},
		Temperature: 0,
		MaxTokens:   16,
	})
	if err != nil {
		return Answer{}, false, fmt.Errorf("encode request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.endpoint(), bytes.NewReader(body))
	if err != nil {
		return Answer{}, false, fmt.Errorf("build request: %s", o.redact(err.Error(), key))
	}
	req.Header.Set("Content-Type", "application/json")
	if o.KeyEnv != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}

	resp, err := o.httpClient().Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Answer{}, false, ctxErr
		}
		return Answer{}, false, fmt.Errorf("request failed: %s", o.redact(err.Error(), key))
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Answer{}, false, ctxErr
		}
		return Answer{}, false, fmt.Errorf("read response: %s", o.redact(err.Error(), key))
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		// Redact the whole body first, then truncate: truncating first could
		// leave a prefix of the key in the error text.
		return Answer{}, false, fmt.Errorf("unexpected status %d: %s",
			resp.StatusCode, truncateRunes(o.redact(string(raw), key), maxBodyEcho))
	}

	var parsed chatResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		// encoding/json errors do not echo the body, but redact anyway so no
		// upstream error path can carry the key.
		return Answer{}, false, fmt.Errorf("malformed response JSON: %s", o.redact(err.Error(), key))
	}
	if len(parsed.Choices) == 0 {
		return Answer{}, false, errors.New("response has no choices")
	}

	reply := strings.TrimSpace(parsed.Choices[0].Message.Content)
	choice, ok := matchOption(reply, q.Options)
	if !ok {
		return Answer{}, false, fmt.Errorf("reply is not one of the options: %q",
			truncateRunes(o.redact(reply, key), maxReplyEcho))
	}

	return Answer{
		Choice:   choice,
		Source:   o.Label,
		Provider: o.provider(),
		Model:    o.Model,
	}, true, nil
}

// apiKey reads the key from the environment variable named by KeyEnv.
// An empty KeyEnv means no key is needed. The error names the variable only.
func (o OpenAICompat) apiKey() (string, error) {
	if o.KeyEnv == "" {
		return "", nil
	}
	getenv := o.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	key := getenv(o.KeyEnv)
	if key == "" {
		return "", fmt.Errorf("environment variable %s is not set or empty", o.KeyEnv)
	}
	return key, nil
}

// httpClient returns a client that does not follow redirects.
// A provided Client is copied, never mutated, so its CheckRedirect is left as
// the caller set it. A 3xx response is returned as-is and then rejected by the
// non-2xx check, so a redirect can never turn into a second request or answer.
func (o OpenAICompat) httpClient() *http.Client {
	base := o.Client
	if base == nil {
		base = &http.Client{Timeout: o.timeout()}
	}
	c := *base
	c.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &c
}

// timeout returns Timeout, or the 20 second default when it is zero.
func (o OpenAICompat) timeout() time.Duration {
	if o.Timeout == 0 {
		return defaultOpenAICompatTimeout
	}
	return o.Timeout
}

// endpoint returns BaseURL without a trailing slash plus /chat/completions.
func (o OpenAICompat) endpoint() string {
	return strings.TrimRight(o.BaseURL, "/") + "/chat/completions"
}

// provider returns the host of BaseURL, or "" when it cannot be parsed.
func (o OpenAICompat) provider() string {
	u, err := url.Parse(o.BaseURL)
	if err != nil {
		return ""
	}
	return u.Host
}

// redact removes the key value from s when it appears.
func (o OpenAICompat) redact(s, key string) string {
	if key == "" {
		return s
	}
	return strings.ReplaceAll(s, key, redacted)
}

// userPrompt builds the user message: the question text and numbered options.
func userPrompt(q Question) string {
	var sb strings.Builder
	sb.WriteString(q.Text)
	sb.WriteString("\n\nOptions:")
	for i, opt := range q.Options {
		sb.WriteString("\n")
		sb.WriteString(strconv.Itoa(i + 1))
		sb.WriteString(". ")
		sb.WriteString(opt)
	}
	return sb.String()
}

// matchOption maps a reply to one of the options.
// It accepts an option equal to the reply ignoring case and surrounding space,
// or a reply like "2" or "2." meaning the second option.
// It returns the option exactly as it appears in options.
func matchOption(reply string, options []string) (string, bool) {
	trimmed := strings.TrimSpace(reply)
	if trimmed == "" {
		return "", false
	}
	for _, opt := range options {
		if strings.EqualFold(strings.TrimSpace(opt), trimmed) {
			return opt, true
		}
	}
	number := strings.TrimSuffix(trimmed, ".")
	n, err := strconv.Atoi(number)
	if err != nil {
		return "", false
	}
	if n < 1 || n > len(options) {
		return "", false
	}
	return options[n-1], true
}
