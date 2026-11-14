package usage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// modelLine is one pi assistant record by model, with input tokens only.
func modelLine(id, ts, model string, in int64) string {
	return fmt.Sprintf(`{"type":"message","id":%q,"timestamp":%q,"message":{"role":"assistant","model":%q,"usage":{"input":%d,"output":0,"cacheRead":0,"cacheWrite":0}}}`,
		id, ts, model, in)
}

// writePiSession writes the pi session file of cwd under home with the lines.
func writePiSession(t *testing.T, home, cwd string, lines ...string) {
	t.Helper()
	dir := harnesses["pi"].dir(Locator{Home: home}, cwd)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestMeasureSpansCountsCallOnceAcrossOverlappingRuns pins that two runs of
// the same harness and model whose windows overlap never both count one call:
// the first span takes the call inside both windows.
func TestMeasureSpansCountsCallOnceAcrossOverlappingRuns(t *testing.T) {
	home := t.TempDir()
	cwd := "/work/wt/T-1"
	base := time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC)
	at := func(s int) string { return base.Add(time.Duration(s) * time.Second).Format(time.RFC3339Nano) }
	writePiSession(t, home, cwd,
		modelLine("a", at(5), "glm", 10),
		modelLine("b", at(15), "glm", 20),
		modelLine("c", at(25), "glm", 40),
	)
	spans := []Span{
		{Harness: "pi", Model: "glm", From: base, To: base.Add(20 * time.Second)},
		{Harness: "pi", Model: "glm", From: base.Add(10 * time.Second), To: base.Add(30 * time.Second)},
	}
	tokens, errs := Locator{Home: home}.MeasureSpans(cwd, spans)
	for i, err := range errs {
		if err != nil {
			t.Fatalf("span %d: %v", i, err)
		}
	}
	if tokens[0].Input != 30 || tokens[1].Input != 40 {
		t.Fatalf("spans = %d and %d input tokens, want 30 and 40 (call b counted once)", tokens[0].Input, tokens[1].Input)
	}
}

// TestMeasureSpansSplitsOneWindowByModel pins that a worker and a reviewer on
// the same harness and window each count only their own model's calls.
func TestMeasureSpansSplitsOneWindowByModel(t *testing.T) {
	home := t.TempDir()
	cwd := "/work/wt/T-2"
	base := time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC)
	at := func(s int) string { return base.Add(time.Duration(s) * time.Second).Format(time.RFC3339Nano) }
	writePiSession(t, home, cwd,
		modelLine("w", at(5), "glm-5.3-flash", 10),
		modelLine("r", at(15), "gpt-6.1-sol", 20),
	)
	win := []Span{{Harness: "pi", Model: "zai/glm-5.3-flash", From: base, To: base.Add(time.Minute)}}
	rev := []Span{{Harness: "pi", Model: "openai/gpt-6.1-sol", From: base, To: base.Add(time.Minute)}}
	worker, errs := Locator{Home: home}.MeasureSpans(cwd, win)
	if errs[0] != nil || worker[0].Input != 10 {
		t.Fatalf("worker = %+v, %v; want 10 input", worker[0], errs[0])
	}
	reviewer, errs := Locator{Home: home}.MeasureSpans(cwd, rev)
	if errs[0] != nil || reviewer[0].Input != 20 {
		t.Fatalf("reviewer = %+v, %v; want 20 input", reviewer[0], errs[0])
	}
}

// TestMeasureSpansModelNameIgnoresProviderAndCase pins the model match: the
// part after the last slash, lower-cased, so a provider prefix and case in
// the ledger do not stop a match.
func TestMeasureSpansModelNameIgnoresProviderAndCase(t *testing.T) {
	home := t.TempDir()
	cwd := "/work/wt/T-3"
	base := time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC)
	writePiSession(t, home, cwd, modelLine("x", base.Format(time.RFC3339Nano), "glm-5.3-flash", 7))
	span := []Span{{Harness: "pi", Model: "ZAI/GLM-5.3-Flash", From: base, To: base}}
	tokens, errs := Locator{Home: home}.MeasureSpans(cwd, span)
	if errs[0] != nil || tokens[0].Input != 7 {
		t.Fatalf("tokens = %+v, %v; want 7 input", tokens[0], errs[0])
	}
}

// TestMeasureSpansModelFilterSkipsCallsWithoutModel pins that a span with a
// model takes only calls that name a model: a call without one cannot be
// attributed to a run.
func TestMeasureSpansModelFilterSkipsCallsWithoutModel(t *testing.T) {
	home := t.TempDir()
	cwd := "/work/wt/T-4"
	base := time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC)
	writePiSession(t, home, cwd,
		fmt.Sprintf(`{"type":"message","id":"n","timestamp":%q,"message":{"role":"assistant","usage":{"input":99,"output":0,"cacheRead":0,"cacheWrite":0}}}`, base.Format(time.RFC3339Nano)))
	span := []Span{{Harness: "pi", Model: "glm", From: base, To: base}}
	tokens, errs := Locator{Home: home}.MeasureSpans(cwd, span)
	if errs[0] != nil || tokens[0].Calls != 0 {
		t.Fatalf("tokens = %+v, %v; want no calls", tokens[0], errs[0])
	}
}

// TestMeasureSpansClaudeModel pins that Claude Code records carry their model
// the same way: a span takes only its model's calls.
func TestMeasureSpansClaudeModel(t *testing.T) {
	claude := t.TempDir()
	cwd := "/work/wt/T-5"
	base := time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC)
	line := func(id, model string, in int64) string {
		return fmt.Sprintf(`{"timestamp":%q,"message":{"id":%q,"model":%q,"usage":{"input_tokens":%d,"output_tokens":0}}}`,
			base.Format(time.RFC3339Nano), id, model, in)
	}
	dir := harnesses["claude"].dir(Locator{ClaudeDir: claude}, cwd)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(line("m1", "claude-haiku-5-5", 3)+"\n"+line("m2", "claude-sonnet-5-5", 5)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	span := []Span{{Harness: "claude", Model: "claude-sonnet-5-5", From: base, To: base}}
	tokens, errs := Locator{ClaudeDir: claude}.MeasureSpans(cwd, span)
	if errs[0] != nil || tokens[0].Input != 5 || tokens[0].Calls != 1 {
		t.Fatalf("tokens = %+v, %v; want one sonnet call with 5 input", tokens[0], errs[0])
	}
}

// TestMeasureSpansFailsOnlyTheUnsupportedSpan pins that a span with an
// unsupported harness reports its error while the other spans still measure.
func TestMeasureSpansFailsOnlyTheUnsupportedSpan(t *testing.T) {
	home := t.TempDir()
	cwd := "/work/wt/T-6"
	base := time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC)
	writePiSession(t, home, cwd, modelLine("x", base.Format(time.RFC3339Nano), "glm", 4))
	spans := []Span{
		{Harness: "codex", From: base, To: base},
		{Harness: "pi", Model: "glm", From: base, To: base},
	}
	tokens, errs := Locator{Home: home}.MeasureSpans(cwd, spans)
	if errs[0] == nil || !strings.Contains(errs[0].Error(), `harness "codex" is not supported yet`) {
		t.Fatalf("codex error = %v", errs[0])
	}
	if errs[1] != nil || tokens[1].Input != 4 {
		t.Fatalf("pi span = %+v, %v; want 4 input", tokens[1], errs[1])
	}
}

func TestSameModel(t *testing.T) {
	for _, c := range []struct {
		recorded, want string
		ok             bool
	}{
		{"claude-haiku-5-5", "haiku", true},
		{"claude-opus-5-5", "haiku", false},
		{"claude-haiku-5-5", "claude-haiku-5-5", true},
		{"claude-haiku-5-5", "anthropic/claude-haiku-5-5", true},
		{"glm-5.3-flash", "glm-5.3", false},
		{"glm-5.3", "glm-5.3-flash", false},
		{"GLM-5.3-Flash", "zai/glm-5.3-flash", true},
		{"gpt-6.1-sol", "openai/gpt-6.1-sol", true},
		{"gpt-6.1-sol", "sol", false},
		{"", "haiku", false},
	} {
		if got := sameModel(c.recorded, c.want); got != c.ok {
			t.Errorf("sameModel(%q, %q) = %v, want %v", c.recorded, c.want, got, c.ok)
		}
	}
}
