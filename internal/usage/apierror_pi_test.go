package usage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

const (
	piErrorFreeQuota = `{"type":"message","id":"m1","timestamp":"2026-11-15T10:00:00.000Z","message":{"role":"assistant","stopReason":"error","responseId":"r1","errorMessage":"429: {\"code\":\"free_quota_rpm\",\"message\":\"free-model rate limit reached; slow down and retry\",\"param\":null,\"type\":\"rate_limit_exceeded\"}"}}`
	piNormal         = `{"type":"message","id":"m2","timestamp":"2026-11-15T10:00:05.000Z","message":{"role":"assistant","stopReason":"stop"}}`
)

// piSessionWith writes a pi session file for cwd under a fresh home.
func piSessionWith(t *testing.T, content string) (Locator, string) {
	t.Helper()
	home := t.TempDir()
	loc := Locator{Home: home}
	cwd := "/work/pi"
	dir := piSessionDir(loc, cwd)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return loc, cwd
}

func TestPiAPIErrorNewestRecord(t *testing.T) {
	loc, cwd := piSessionWith(t, piErrorFreeQuota+"\n")
	e, ok, err := loc.LastAPIError("pi", cwd)
	if err != nil || !ok {
		t.Fatalf("LastAPIError = %+v, %v, %v", e, ok, err)
	}
	if e.Status != 429 || e.Code != "free_quota_rpm" {
		t.Fatalf("status = %d, code = %q", e.Status, e.Code)
	}
	if e.Text != "free-model rate limit reached; slow down and retry" {
		t.Fatalf("Text = %q", e.Text)
	}
	if e.ID != "r1" {
		t.Fatalf("ID = %q", e.ID)
	}
	if want := time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC); !e.At.Equal(want) {
		t.Fatalf("At = %v, want %v", e.At, want)
	}
	if e.Transient == nil || !*e.Transient {
		t.Fatalf("Transient = %v, want true", e.Transient)
	}
}

func TestPiAPIErrorRecoveredRetry(t *testing.T) {
	loc, cwd := piSessionWith(t, piErrorFreeQuota+"\n"+piNormal+"\n")
	if e, ok, err := loc.LastAPIError("pi", cwd); e != (APIError{}) || ok || err != nil {
		t.Fatalf("recovered retry = %+v, %v, %v; want zero, false, nil", e, ok, err)
	}
}

func TestPiAPIErrorAbortedIgnored(t *testing.T) {
	aborted := `{"type":"message","id":"m3","timestamp":"2026-11-15T10:00:06.000Z","message":{"role":"assistant","stopReason":"error","errorMessage":"This operation was aborted"}}`
	interrupted := `{"type":"message","id":"m4","timestamp":"2026-11-15T10:00:07.000Z","message":{"role":"assistant","stopReason":"aborted"}}`
	for name, line := range map[string]string{"aborted message": aborted, "aborted stop": interrupted} {
		loc, cwd := piSessionWith(t, line+"\n")
		if e, ok, err := loc.LastAPIError("pi", cwd); e != (APIError{}) || ok || err != nil {
			t.Errorf("%s = %+v, %v, %v; want zero, false, nil", name, e, ok, err)
		}
	}
}

func TestPiAPIErrorNoSession(t *testing.T) {
	loc := Locator{Home: t.TempDir()}
	if e, ok, err := loc.LastAPIError("pi", "/work/missing"); e != (APIError{}) || ok || err != nil {
		t.Fatalf("no session = %+v, %v, %v; want zero, false, nil", e, ok, err)
	}
}

func TestPiAPIErrorClassify(t *testing.T) {
	for _, c := range []struct {
		name      string
		message   string
		transient bool
	}{
		{"all providers failed", `503: {"code":"all_providers_failed","message":"upstream unavailable for model deepseek-v4-1-flash","param":null,"type":"all_providers_failed"}`, true},
		{"free tier rate limit", `429: {"code":"","message":"You've reached the API rate limit for free users. Upgrade to a Token Plan to unlock higher limits.","type":"AgnesAI_error"}`, true},
		{"free quota rpm", `429: {"code":"free_quota_rpm","message":"free-model rate limit reached; slow down and retry","param":null,"type":"rate_limit_exceeded"}`, true},
		{"overloaded", `Our servers are currently overloaded. Please try again later.`, true},
		{"aborted", `This operation was aborted`, false},
		{"terminated", `terminated`, true},
		{"connection error", `Connection error.`, true},
		{"interrupted response", `the model's provider interrupted the response before it finished. send the request again as a new request`, true},
		{"usage limit 1308", `429: {"code":"1308","message":"Usage limit reached for 5 hour. Your limit will reset at 2026-11-06 17:09:43"}`, false},
		{"text quota", `429: {"code":"rate_limit_exceeded","message":"You have used up today's text quota and are now limited to 1 request every 3 minutes.","type":"AgnesAI_error"}`, false},
		{"model not found", `503: {"code":"model_not_found","message":"No available channel for model agnes-3-0-flash under group default (distributor)","type":"AgnesAI_error"}`, false},
	} {
		status, code, message := piErrorFields(c.message)
		if message == "" {
			message = c.message
		}
		got := piAPIErrorTransient(APIError{Status: status, Code: code, Text: message})
		if got != c.transient {
			t.Errorf("%s: transient = %v, want %v", c.name, got, c.transient)
		}
	}
}

func TestPiAPIErrorClassifyFreeQuotaRPMInText(t *testing.T) {
	e := APIError{Status: 429, Code: "", Text: "free_quota_rpm: slow down and retry"}
	if !piAPIErrorTransient(e) {
		t.Fatalf("transient = false, want true for free_quota_rpm in text")
	}
}

func TestPiAPIErrorClassifyQuotaNeeds429(t *testing.T) {
	for _, c := range []struct {
		name      string
		e         APIError
		transient bool
	}{
		{"5xx quota text", APIError{Status: 502, Text: "upstream quota service unavailable"}, true},
		{"429 quota text", APIError{Status: 429, Text: "used up today's text quota"}, false},
		{"429 code 1308", APIError{Status: 429, Code: "1308"}, false},
	} {
		if got := piAPIErrorTransient(c.e); got != c.transient {
			t.Errorf("%s: transient = %v, want %v", c.name, got, c.transient)
		}
	}
}

func TestPiUsageLimitWithoutStatusIsNonTransient(t *testing.T) {
	line := `{"type":"message","id":"m5","timestamp":"2026-11-16T10:00:00.000Z","message":{"role":"assistant","stopReason":"error","responseId":"r5","errorMessage":"The ChatGPT user has reached their Subscription Sharing usage limit. Ask the user to try again after their usage limit resets or use an API key instead."}}`
	loc, cwd := piSessionWith(t, line+"\n")
	e, ok, err := loc.LastAPIError("pi", cwd)
	if err != nil || !ok {
		t.Fatalf("LastAPIError = %+v, %v, %v", e, ok, err)
	}
	if e.Transient == nil || *e.Transient {
		t.Fatalf("Transient = %v, want false", e.Transient)
	}
	if e.Status != 0 || e.Code != "" {
		t.Fatalf("status = %d, code = %q; want 0 and \"\"", e.Status, e.Code)
	}
}
