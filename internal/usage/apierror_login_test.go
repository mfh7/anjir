package usage

import (
	"encoding/json"
	"testing"
)

// loginPiLine is one pi error record with the whole message as its errorMessage.
func loginPiLine(t *testing.T, message string) string {
	t.Helper()
	line := map[string]any{
		"type":      "message",
		"id":        "m-login",
		"timestamp": "2026-12-01T10:00:00.000Z",
		"message": map[string]any{
			"role":         "assistant",
			"stopReason":   "error",
			"responseId":   "r-login",
			"errorMessage": message,
		},
	}
	b, err := json.Marshal(line)
	if err != nil {
		t.Fatalf("marshal pi line: %v", err)
	}
	return string(b)
}

// loginClaudeLine is one claude API error record with the given status and text.
func loginClaudeLine(t *testing.T, status int, text string) string {
	t.Helper()
	line := map[string]any{
		"type":              "assistant",
		"isApiErrorMessage": true,
		"apiErrorStatus":    status,
		"timestamp":         "2026-12-01T10:00:00.000Z",
		"uuid":              "u-login",
		"message": map[string]any{
			"content": []map[string]string{{"type": "text", "text": text}},
		},
	}
	b, err := json.Marshal(line)
	if err != nil {
		t.Fatalf("marshal claude line: %v", err)
	}
	return string(b)
}

func TestLoginRefusedClassified(t *testing.T) {
	longName := "OAuth refresh failed for " +
		"openai-organization-with-a-very-long-name-that-pushes-the-failure-past-the-text-cut: OpenAI OAuth token request failed (401): token expired"
	for _, c := range []struct {
		name       string
		harness    string
		status     int
		text       string
		wantRefuse bool
		wantStatus int
	}{
		{"claude 401", "claude", 401, "API Error: unauthorized", true, 401},
		{"claude 403", "claude", 403, "API Error: forbidden", true, 403},
		{"claude 500 mentions 401", "claude", 500, "upstream said 401 invalid token", false, 500},
		{"pi 401 json", "pi", 0, `401 {"type":"error","error":{"type":"authentication_error","message":"invalid token"}}`, true, 0},
		{"pi 403 json", "pi", 0, `403 {"type":"error","error":{"type":"authentication_error","message":"forbidden"}}`, true, 0},
		{"pi named 403", "pi", 0, `OpenAI API error (403): 403 {"detail":{"error_code":"access_denied"}}`, true, 0},
		{"pi named 401", "pi", 0, `Anthropic API error (401): unauthorized`, true, 0},
		{"pi named with space 401", "pi", 0, `Azure OpenAI API error (401): 401 {"x":1}`, true, 0},
		{"pi oauth 400", "pi", 0, `OAuth refresh failed for openai: OpenAI OAuth token request failed (400): {"error":"invalid_grant"}`, true, 0},
		{"pi oauth 401 past text cut", "pi", 0, longName, true, 0},
		{"pi oauth timeout", "pi", 0, `OAuth refresh failed for openai: request timed out`, false, 0},
		{"pi oauth 503", "pi", 0, `OAuth refresh failed for openai: OpenAI OAuth token request failed (503): upstream unavailable`, false, 0},
		{"pi 429 body", "pi", 0, `429 {"code":"rate_limit_exceeded","message":"slow down"}`, false, 0},
		{"pi usage limit", "pi", 0, `The ChatGPT user has reached their Subscription Sharing usage limit`, false, 0},
		{"pi 500 body mentions 401", "pi", 0, `500 {"error":{"message":"token 401 is invalid"}}`, false, 0},
		{"pi 500 body names API error 401", "pi", 0, `500 {"m":"Foo API error (401): x"}`, false, 0},
		{"pi named 503", "pi", 0, `API error (503): 503 {"error":"unavailable"}`, false, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			var (
				e   APIError
				ok  bool
				err error
			)
			if c.harness == "pi" {
				loc, cwd := piSessionWith(t, loginPiLine(t, c.text)+"\n")
				e, ok, err = loc.LastAPIError("pi", cwd)
			} else {
				loc, cwd := sessionWith(t, loginClaudeLine(t, c.status, c.text)+"\n")
				e, ok, err = loc.LastAPIError("claude", cwd)
			}
			if err != nil || !ok {
				t.Fatalf("LastAPIError = %+v, %v, %v", e, ok, err)
			}
			if e.LoginRefused != c.wantRefuse {
				t.Errorf("LoginRefused = %v, want %v (record %+v)", e.LoginRefused, c.wantRefuse, e)
			}
			if e.Status != c.wantStatus {
				t.Errorf("Status = %d, want %d", e.Status, c.wantStatus)
			}
		})
	}
}
