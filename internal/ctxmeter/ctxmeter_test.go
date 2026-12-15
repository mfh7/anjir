package ctxmeter

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The fixture testdata/ok.jsonl holds six lines: a user record, two assistant
// records that qualify (sums 574808 and 600105), a sidechain record, an API
// error record and a "<synthetic>" record. The last qualifying one is 600105.
const (
	okFile      = "testdata/ok.jsonl"
	okUsed      = 600105 // 5 + 100 + 600000
	okModel     = "claude-opus-5-5"
	floatTolPct = 1e-9
)

// assistant returns one assistant record line for a model and usage object.
// extra is spliced in after "type" for flags such as "isSidechain":true.
func assistant(extra, model, usage string) string {
	m := `"model":` + model + `,`
	if model == "" {
		m = ""
	}
	return `{"type":"assistant",` + extra + `"message":{` + m + `"role":"assistant","usage":` + usage + `}}`
}

// usageObj builds a usage object with the three counted fields.
func usageObj(input, create, read string) string {
	return `{"input_tokens":` + input + `,"cache_creation_input_tokens":` + create + `,"cache_read_input_tokens":` + read + `,"output_tokens":1}`
}

// good is an assistant record that qualifies, summing to 1+2+3 = 6.
var good = assistant("", `"claude-opus-5-5"`, usageObj("1", "2", "3"))

// writeTranscript writes lines to a new file in a temp dir, each followed by a
// newline, and returns its path.
func writeTranscript(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}
	return path
}

func TestEncodeCwd(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"/Users/x/My Proj_1", "-Users-x-My-Proj-1"},
		{"/a/b", "-a-b"},
		{"/a/é/b", "-a---b"}, // "/", "a", "/", "é" (one rune, one "-"), "/", "b"
		{"/a.b/c-d", "-a-b-c-d"},
		{"", ""},
	}
	for _, tc := range tests {
		if got := EncodeCwd(tc.in); got != tc.want {
			t.Errorf("EncodeCwd(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestTranscriptPath(t *testing.T) {
	home := t.TempDir()
	// A real directory, so EvalSymlinks resolves it to itself.
	cwd := t.TempDir()
	resolved, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}

	t.Run("good", func(t *testing.T) {
		got, err := TranscriptPath(home, cwd, "1c63d2a3-dc0b-45d0-b789-b8929dce97b6")
		if err != nil {
			t.Fatalf("TranscriptPath: %v", err)
		}
		want := filepath.Join(home, "projects", EncodeCwd(resolved), "1c63d2a3-dc0b-45d0-b789-b8929dce97b6.jsonl")
		if got != want {
			t.Fatalf("TranscriptPath = %q, want %q", got, want)
		}
	})
	t.Run("missing cwd falls back to the cleaned path", func(t *testing.T) {
		missing := filepath.Join(home, "no", "such", "dir")
		got, err := TranscriptPath(home, missing, "abc")
		if err != nil {
			t.Fatalf("TranscriptPath: %v", err)
		}
		want := filepath.Join(home, "projects", EncodeCwd(missing), "abc.jsonl")
		if got != want {
			t.Fatalf("TranscriptPath = %q, want %q", got, want)
		}
	})
	t.Run("relative cwd is an error", func(t *testing.T) {
		if _, err := TranscriptPath(home, "proj/dir", "abc"); err == nil {
			t.Fatal("TranscriptPath with relative cwd: want error")
		}
	})
	bad := []string{"", "a/b", "..", "../x", "a..b/", "a.b", "a b", strings.Repeat("a", 65)}
	for _, id := range bad {
		t.Run("bad session id "+id, func(t *testing.T) {
			if _, err := TranscriptPath(home, cwd, id); err == nil {
				t.Fatalf("TranscriptPath with session id %q: want error", id)
			}
		})
	}
	t.Run("empty home is an error", func(t *testing.T) {
		if _, err := TranscriptPath("", cwd, "abc"); err == nil {
			t.Fatal("TranscriptPath with empty home: want error")
		}
	})
}

func TestLastUsageFixture(t *testing.T) {
	got, err := LastUsage(okFile)
	if err != nil {
		t.Fatalf("LastUsage: %v", err)
	}
	if got.Used != okUsed || got.Model != okModel {
		t.Fatalf("LastUsage = %+v, want Used %d Model %q", got, okUsed, okModel)
	}
}

// TestLastUsageSkipsRecords gives each skip rule a file where the skipped record
// is the LAST one, so a rule that stops working changes the answer.
func TestLastUsageSkipsRecords(t *testing.T) {
	huge := usageObj("900000", "900000", "900000")
	tests := []struct {
		name string
		last string
	}{
		{"sidechain", assistant(`"isSidechain":true,`, `"claude-opus-5-5"`, huge)},
		{"api error", assistant(`"isApiErrorMessage":true,`, `"claude-opus-5-5"`, huge)},
		{"synthetic model", assistant("", `"<synthetic>"`, huge)},
		{"non-assistant", `{"type":"user","message":{"role":"user","content":"x","usage":` + huge + `}}`},
		{"no usage object", `{"type":"assistant","message":{"model":"claude-opus-5-5"}}`},
		{"message not an object", `{"type":"assistant","message":"text"}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := writeTranscript(t, good, tc.last)
			got, err := LastUsage(path)
			if err != nil {
				t.Fatalf("LastUsage: %v", err)
			}
			if got.Used != 6 || got.Model != okModel {
				t.Fatalf("LastUsage = %+v, want the record before the skipped one (Used 6)", got)
			}
		})
	}
	t.Run("only skipped records is ErrNoUsage", func(t *testing.T) {
		path := writeTranscript(t, tests[0].last, tests[1].last, tests[2].last)
		if _, err := LastUsage(path); !errors.Is(err, ErrNoUsage) {
			t.Fatalf("LastUsage err = %v, want ErrNoUsage", err)
		}
	})
}

func TestLastUsageUnusableField(t *testing.T) {
	tests := []struct {
		name  string
		usage string
	}{
		{"negative", usageObj("-1", "0", "0")},
		{"string", usageObj(`"5"`, "0", "0")},
		{"null", usageObj("null", "0", "0")},
		{"fraction", usageObj("1.5", "0", "0")},
		{"exponent", usageObj("1e3", "0", "0")},
		{"cache read string", usageObj("1", "1", `"x"`)},
		{"overflow", usageObj("9223372036854775808", "0", "0")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			bad := assistant("", `"claude-opus-5-5"`, tc.usage)
			path := writeTranscript(t, good, bad)
			got, err := LastUsage(path)
			if err != nil {
				t.Fatalf("LastUsage: %v", err)
			}
			if got.Used != 6 {
				t.Fatalf("LastUsage Used = %d, want 6 (the previous record)", got.Used)
			}
		})
	}
}

func TestLastUsageMissingFieldCountsZero(t *testing.T) {
	onlyInput := assistant("", `"claude-opus-5-5"`, `{"input_tokens":42}`)
	path := writeTranscript(t, onlyInput)
	got, err := LastUsage(path)
	if err != nil {
		t.Fatalf("LastUsage: %v", err)
	}
	if got.Used != 42 {
		t.Fatalf("LastUsage Used = %d, want 42", got.Used)
	}
}

func TestLastUsageModelNotString(t *testing.T) {
	// A model that is not a string does not trigger the "<" rule; Model stays "".
	rec := `{"type":"assistant","message":{"model":7,"usage":` + usageObj("1", "0", "0") + `}}`
	got, err := LastUsage(writeTranscript(t, rec))
	if err != nil {
		t.Fatalf("LastUsage: %v", err)
	}
	if got.Used != 1 || got.Model != "" {
		t.Fatalf("LastUsage = %+v, want Used 1 and empty Model", got)
	}
}

func TestLastUsageMalformedMiddleLine(t *testing.T) {
	path := writeTranscript(t, good, "{not json", good)
	if _, err := LastUsage(path); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("LastUsage err = %v, want ErrUnreadable", err)
	}
}

func TestLastUsageNonObjectJSONLineIsSkipped(t *testing.T) {
	path := writeTranscript(t, good, `[1,2,3]`, `"text"`)
	got, err := LastUsage(path)
	if err != nil {
		t.Fatalf("LastUsage: %v", err)
	}
	if got.Used != 6 {
		t.Fatalf("LastUsage Used = %d, want 6", got.Used)
	}
}

func TestLastUsagePartialLastLineIgnored(t *testing.T) {
	// The record Claude Code is still writing: no trailing newline.
	partial := `{"type":"assistant","message":{"model":"claude-opus-5-5","usage":{"input_tokens":99`
	complete := `{"type":"assistant","message":{"model":"claude-opus-5-5","usage":{"input_tokens":99}}}`
	tests := []struct {
		name string
		last string
	}{
		{"truncated", partial},
		{"complete JSON without newline", complete},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "s.jsonl")
			if err := os.WriteFile(path, []byte(good+"\n"+tc.last), 0o644); err != nil {
				t.Fatalf("write: %v", err)
			}
			got, err := LastUsage(path)
			if err != nil {
				t.Fatalf("LastUsage: %v", err)
			}
			if got.Used != 6 {
				t.Fatalf("LastUsage Used = %d, want 6 (partial line ignored)", got.Used)
			}
		})
	}
}

func TestLastUsageMissingFile(t *testing.T) {
	_, err := LastUsage(filepath.Join(t.TempDir(), "none.jsonl"))
	if !errors.Is(err, ErrNoTranscript) {
		t.Fatalf("LastUsage err = %v, want ErrNoTranscript", err)
	}
}

func TestLastUsageOnlyUserRecords(t *testing.T) {
	path := writeTranscript(t,
		`{"type":"user","message":{"role":"user","content":"hello"},"isSidechain":false,"sessionId":"abc"}`,
		`{"type":"user","message":{"role":"user","content":"again"},"isSidechain":false,"sessionId":"abc"}`,
	)
	if _, err := LastUsage(path); !errors.Is(err, ErrNoUsage) {
		t.Fatalf("LastUsage err = %v, want ErrNoUsage", err)
	}
}

func TestLastUsageLongLineDoesNotFail(t *testing.T) {
	// A 20 MiB line is skipped; the record after it still counts.
	long := `{"type":"user","message":{"role":"user","content":"` + strings.Repeat("a", 20<<20) + `"}}`
	path := writeTranscript(t, good, long, good)
	got, err := LastUsage(path)
	if err != nil {
		t.Fatalf("LastUsage: %v", err)
	}
	if got.Used != 6 {
		t.Fatalf("LastUsage Used = %d, want 6", got.Used)
	}
}

func TestWindow(t *testing.T) {
	tests := []struct {
		name     string
		model    string
		override int
		want     int
		wantOK   bool
	}{
		{"override wins over a known model", "claude-opus-5-5", 200000, 200000, true},
		{"override makes an unknown model known", "claude-x", 500000, 500000, true},
		{"known model", "claude-opus-5-5", 0, 1000000, true},
		{"unknown model without override", "claude-x", 0, 0, false},
		{"negative override is no override", "claude-x", -5, 0, false},
		{"empty model without override", "", 0, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := Window(tc.model, tc.override)
			if got != tc.want || ok != tc.wantOK {
				t.Fatalf("Window(%q, %d) = %d, %v; want %d, %v", tc.model, tc.override, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestPercent(t *testing.T) {
	tests := []struct {
		used, window int
		want         float64
	}{
		{574808, 1000000, 57.4808},
		{0, 1000000, 0},
		{1000000, 1000000, 100},
		{5, 0, 0},
		{5, -1, 0},
	}
	for _, tc := range tests {
		got := Percent(tc.used, tc.window)
		if math.Abs(got-tc.want) > floatTolPct {
			t.Errorf("Percent(%d, %d) = %v, want %v", tc.used, tc.window, got, tc.want)
		}
	}
}

func TestMeasureKnownWindow(t *testing.T) {
	got, err := Measure(okFile, 0)
	if err != nil {
		t.Fatalf("Measure: %v", err)
	}
	if got.Used != okUsed || got.Model != okModel || got.Window != 1000000 || got.Source != "table" {
		t.Fatalf("Measure = %+v", got)
	}
	if math.Abs(got.Percent-60.0105) > floatTolPct {
		t.Fatalf("Measure Percent = %v, want 60.0105", got.Percent)
	}
}

func TestMeasureOverride(t *testing.T) {
	got, err := Measure(okFile, 200000)
	if err != nil {
		t.Fatalf("Measure: %v", err)
	}
	if got.Window != 200000 || got.Source != "override" || math.Abs(got.Percent-300.0525) > floatTolPct {
		t.Fatalf("Measure = %+v, want Window 200000, Source override and Percent 300.0525", got)
	}
}

func TestMeasureUnknownWindow(t *testing.T) {
	unknown := assistant("", `"claude-test-9"`, usageObj("10", "20", "30"))
	path := writeTranscript(t, unknown)
	got, err := Measure(path, 0)
	if !errors.Is(err, ErrUnknownWindow) {
		t.Fatalf("Measure err = %v, want ErrUnknownWindow", err)
	}
	if got.Used != 60 || got.Model != "claude-test-9" {
		t.Fatalf("Measure result = %+v, want Used 60 and Model claude-test-9", got)
	}
	// The override answers the same file.
	if got, err := Measure(path, 100); err != nil || got.Percent != 60 {
		t.Fatalf("Measure with override = %+v, %v; want Percent 60", got, err)
	}
}

func TestMeasureMissingFile(t *testing.T) {
	_, err := Measure(filepath.Join(t.TempDir(), "none.jsonl"), 0)
	if !errors.Is(err, ErrNoTranscript) {
		t.Fatalf("Measure err = %v, want ErrNoTranscript", err)
	}
}
