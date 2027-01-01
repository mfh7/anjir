package usage

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	line429   = `{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":429,"apiErrorIsTransient":false,"error":"rate_limit","timestamp":"2026-11-13T05:20:00.000Z","uuid":"u-429","message":{"content":[{"type":"text","text":"API Error: Request rejected (429) · Token quota exhausted."}]}}`
	lineUsage = `{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":429,"apiError":"usage_limit_reached","error":"rate_limit","timestamp":"2026-11-13T05:21:00.000Z","uuid":"u-usage","message":{"content":[{"type":"text","text":"You've hit your session limit · resets 12:20pm"}]}}`
	line503   = `{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":503,"timestamp":"2026-11-13T05:22:00.000Z","uuid":"u-503","message":{"content":[{"type":"text","text":"API Error: 503"}]}}`
	lineOK    = `{"type":"assistant","uuid":"u-ok","message":{"content":[{"type":"text","text":"fine"}]}}`
	lineUser  = `{"type":"user","uuid":"u-user","message":{"content":"hi"}}`
)

// sessionWith writes a session file with the content in a fresh claude
// session folder and returns the locator and the worktree path.
func sessionWith(t *testing.T, content string) (Locator, string) {
	t.Helper()
	home := t.TempDir()
	loc := Locator{Home: home, ClaudeDir: filepath.Join(home, ".claude")}
	cwd := "/work/api"
	dir := claudeSessionDir(loc, cwd)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return loc, cwd
}

func TestLastAPIErrorRealShapes(t *testing.T) {
	loc, cwd := sessionWith(t, lineOK+"\n"+line429+"\n")
	e, ok, err := loc.LastAPIError("claude", cwd)
	if err != nil || !ok {
		t.Fatalf("LastAPIError = %v, %v, %v", e, ok, err)
	}
	if e.ID != "u-429" || e.Status != 429 || e.Code != "" || e.ErrorKind != "rate_limit" || e.Transient == nil || *e.Transient {
		t.Fatalf("429 record = %+v", e)
	}
	if !e.At.Equal(time.Date(2026, 11, 13, 5, 20, 0, 0, time.UTC)) {
		t.Fatalf("At = %v", e.At)
	}
	if !strings.HasPrefix(e.Text, "API Error: Request rejected (429)") {
		t.Fatalf("Text = %q", e.Text)
	}

	loc, cwd = sessionWith(t, lineUsage+"\n")
	e, ok, _ = loc.LastAPIError("claude", cwd)
	if !ok || e.Code != "usage_limit_reached" || e.Transient != nil || e.Text != "You've hit your session limit · resets 12:20pm" {
		t.Fatalf("usage record = %+v, %v", e, ok)
	}

	loc, cwd = sessionWith(t, line503+"\n")
	e, ok, _ = loc.LastAPIError("claude", cwd)
	if !ok || e.Status != 503 || e.Transient != nil || e.Code != "" {
		t.Fatalf("503 record = %+v, %v", e, ok)
	}
}

func TestLastAPIErrorTransientKey(t *testing.T) {
	for _, c := range []struct {
		name, key string
		want      string
	}{
		{"absent", ``, "nil"},
		{"false", `"apiErrorIsTransient":false,`, "false"},
		{"true", `"apiErrorIsTransient":true,`, "true"},
	} {
		line := `{"type":"assistant","isApiErrorMessage":true,` + c.key + `"apiErrorStatus":500}`
		loc, cwd := sessionWith(t, line+"\n")
		e, ok, err := loc.LastAPIError("claude", cwd)
		if err != nil || !ok {
			t.Fatalf("%s: %v %v", c.name, ok, err)
		}
		got := "nil"
		if e.Transient != nil {
			got = map[bool]string{true: "true", false: "false"}[*e.Transient]
		}
		if got != c.want {
			t.Errorf("%s: Transient = %s, want %s", c.name, got, c.want)
		}
	}
}

func TestLastAPIErrorNonStringCode(t *testing.T) {
	line := `{"type":"assistant","isApiErrorMessage":true,"apiError":{"x":1},"apiErrorStatus":"oops","error":5}`
	loc, cwd := sessionWith(t, line+"\n")
	e, ok, err := loc.LastAPIError("claude", cwd)
	if err != nil || !ok || e.Code != "" || e.Status != 0 || e.ErrorKind != "" {
		t.Fatalf("got %+v, %v, %v", e, ok, err)
	}
}

func TestLastAPIErrorNewestMessageDecides(t *testing.T) {
	cases := map[string]struct {
		content string
		want    bool
	}{
		"error then normal assistant": {line429 + "\n" + lineOK + "\n", false},
		"error then user":             {line429 + "\n" + lineUser + "\n", false},
		"normal then error":           {lineOK + "\n" + line429 + "\n", true},
		"non-message lines after":     {line429 + "\n" + `{"type":"system"}` + "\n" + `{"type":"api-request-blob","isApiErrorMessage":true}` + "\n" + `{"type":"file-history-snapshot"}` + "\n", true},
		"malformed lines skipped":     {line429 + "\n" + `{"type":"assistant","isApiErr` + "\n" + "garbage\n\n", true},
		"no message record":           {`{"type":"system"}` + "\n", false},
		"empty file":                  {"", false},
		"no trailing newline":         {lineOK + "\n" + line503, true},
	}
	for name, c := range cases {
		loc, cwd := sessionWith(t, c.content)
		_, ok, err := loc.LastAPIError("claude", cwd)
		if err != nil || ok != c.want {
			t.Errorf("%s: ok = %v, err = %v, want %v", name, ok, err, c.want)
		}
	}
}

func TestLastAPIErrorTextCut(t *testing.T) {
	long := strings.Repeat("é", 300)
	line := `{"type":"assistant","isApiErrorMessage":true,"message":{"content":[{"text":"` + long + `"}]}}`
	loc, cwd := sessionWith(t, line+"\n")
	e, _, _ := loc.LastAPIError("claude", cwd)
	if n := len([]rune(e.Text)); n != 120 {
		t.Fatalf("Text has %d runes, want 120", n)
	}
}

func TestLastAPIErrorReadsTailOnly(t *testing.T) {
	// Several MiB of normal lines, then an error at the end: found only by
	// reading the tail. A first line that would be an error but is cut by the
	// tail must not count either.
	filler := strings.Repeat(lineOK+"\n", 60000) // ~ 5 MiB
	loc, cwd := sessionWith(t, line503+"\n"+filler+line429+"\n")
	if len(filler) < 4<<20 {
		t.Fatalf("filler too small: %d", len(filler))
	}
	e, ok, err := loc.LastAPIError("claude", cwd)
	if err != nil || !ok || e.ID != "u-429" {
		t.Fatalf("got %+v, %v, %v", e, ok, err)
	}
	// Error first, normal after: the head must not be read.
	loc, cwd = sessionWith(t, line503+"\n"+filler)
	if _, ok, _ := loc.LastAPIError("claude", cwd); ok {
		t.Fatal("head error found: the tail decides")
	}
}

func TestLastAPIErrorNoSessionIsNotAnError(t *testing.T) {
	home := t.TempDir()
	loc := Locator{Home: home, ClaudeDir: filepath.Join(home, ".claude")}
	// A session directory that does not exist yet.
	if e, ok, err := loc.LastAPIError("claude", "/work/missing"); e != (APIError{}) || ok || err != nil {
		t.Fatalf("missing session directory = %+v, %v, %v; want zero, false, nil", e, ok, err)
	}
	// An existing directory without a session file.
	if err := os.MkdirAll(claudeSessionDir(loc, "/work/empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if e, ok, err := loc.LastAPIError("claude", "/work/empty"); e != (APIError{}) || ok || err != nil {
		t.Fatalf("no session file = %+v, %v, %v; want zero, false, nil", e, ok, err)
	}
	// An existing directory with only files that are not session files.
	dir := claudeSessionDir(loc, "/work/other")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"notes.txt", "s.json", "backup.jsonl.bak"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(line429+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if e, ok, err := loc.LastAPIError("claude", "/work/other"); e != (APIError{}) || ok || err != nil {
		t.Fatalf("only non-jsonl files = %+v, %v, %v; want zero, false, nil", e, ok, err)
	}
	if _, _, err := loc.LastAPIError("codex", "/work/x"); err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Fatalf("codex: err = %v, want not supported", err)
	}
}

func TestLastAPIErrorRealReadErrorIsAnError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows ignores permission bits, so the file stays readable")
	}
	if os.Geteuid() == 0 {
		t.Skip("permission bits do not stop root")
	}
	home := t.TempDir()
	loc := Locator{Home: home, ClaudeDir: filepath.Join(home, ".claude")}
	dir := claudeSessionDir(loc, "/work/locked")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "s.jsonl")
	if err := os.WriteFile(path, []byte(line429+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	// Restore the mode so t.TempDir can be removed.
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
	if _, _, err := loc.LastAPIError("claude", "/work/locked"); err == nil {
		t.Fatal("unreadable session file: want an error")
	}
}

func TestLastAPIErrorInFileRealShapes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(path, []byte(lineOK+"\n"+line429+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e, ok, err := LastAPIErrorInFile(path)
	if err != nil || !ok || e.ID != "u-429" || e.Status != 429 || e.ErrorKind != "rate_limit" {
		t.Fatalf("LastAPIErrorInFile = %+v, %v, %v", e, ok, err)
	}
}

func TestLastAPIErrorInFileMissingAndNoMessage(t *testing.T) {
	dir := t.TempDir()
	if e, ok, err := LastAPIErrorInFile(filepath.Join(dir, "missing.jsonl")); e != (APIError{}) || ok || err != nil {
		t.Fatalf("missing file = %+v, %v, %v; want zero, false, nil", e, ok, err)
	}
	path := filepath.Join(dir, "s.jsonl")
	if err := os.WriteFile(path, []byte(`{"type":"system"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if e, ok, err := LastAPIErrorInFile(path); e != (APIError{}) || ok || err != nil {
		t.Fatalf("no message record = %+v, %v, %v; want zero, false, nil", e, ok, err)
	}
}

// TestLastAPIErrorInFileRefusesAFolder: a folder is not an empty transcript.
func TestLastAPIErrorInFileRefusesAFolder(t *testing.T) {
	dir := t.TempDir()
	e, ok, err := LastAPIErrorInFile(dir)
	if e != (APIError{}) || ok || err == nil {
		t.Fatalf("LastAPIErrorInFile(folder) = %+v, %v, %v; want zero, false, an error", e, ok, err)
	}
	if !strings.Contains(err.Error(), "is a directory") {
		t.Errorf("error = %q, want it to say the path is a directory", err)
	}
}

func TestLastAPIErrorInFileRealReadErrorIsAnError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows ignores permission bits, so the file stays readable")
	}
	if os.Geteuid() == 0 {
		t.Skip("permission bits do not stop root")
	}
	path := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(path, []byte(line429+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
	if _, _, err := LastAPIErrorInFile(path); err == nil {
		t.Fatal("unreadable file: want an error")
	}
}

// TestLastAPIErrorAgreesWithInFile checks that the newest-file rule and the
// one-file rule give the same answer on the same session folder.
func TestLastAPIErrorAgreesWithInFile(t *testing.T) {
	statusless := `{"type":"assistant","isApiErrorMessage":true,"apiError":"model_requires_usage_credits","uuid":"u-cr"}`
	for _, content := range []string{line429 + "\n", lineOK + "\n" + line503 + "\n", lineOK + "\n" + line429 + "\n" + lineUser + "\n", statusless + "\n", ""} {
		loc, cwd := sessionWith(t, content)
		want, wantOK, wantErr := loc.LastAPIError("claude", cwd)
		got, gotOK, gotErr := LastAPIErrorInFile(filepath.Join(claudeSessionDir(loc, cwd), "s.jsonl"))
		if !reflect.DeepEqual(got, want) || gotOK != wantOK || (gotErr == nil) != (wantErr == nil) {
			t.Errorf("content %q: in file = %+v, %v, %v; newest = %+v, %v, %v", content, got, gotOK, gotErr, want, wantOK, wantErr)
		}
	}
}

// flowAPILabel and flowAPIEpisodeKey are the rules of internal/flow's apiLabel
// and apiEpisodeKey, written out here so the usage rules are checked against
// them on the same records.
func flowAPILabel(code string, status int, text string) string {
	switch {
	case code != "":
		return code
	case status > 0:
		return strconv.Itoa(status)
	case text != "":
		return flowAPITextLabel(text)
	}
	return "unknown"
}

// flowAPITextLabel is flow's apiTextLabel: newlines and tabs become spaces, and
// the result is cut to 80 runes and quoted.
func flowAPITextLabel(s string) string {
	s = strings.NewReplacer("\n", " ", "\t", " ").Replace(s)
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80])
	}
	return strconv.Quote(s)
}

func flowAPIEpisodeKey(id string, at time.Time) string {
	if id != "" {
		return "id:" + id
	}
	return "at:" + at.UTC().Format(time.RFC3339Nano)
}

// TestLabelAndKeyMatchFlowRules parses literal records and checks that Label
// and Key give the answers of the flow rules on the same fields.
func TestLabelAndKeyMatchFlowRules(t *testing.T) {
	records := []string{
		line429,
		lineUsage,
		line503,
		`{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":500,"uuid":"","timestamp":"2026-11-13T06:00:00+01:00"}`,
		`{"type":"assistant","isApiErrorMessage":true,"apiError":"","apiErrorStatus":0}`,
		`{"type":"assistant","isApiErrorMessage":true,"apiError":{"x":1},"apiErrorStatus":"oops"}`,
		`{"type":"assistant","isApiErrorMessage":true,"apiError":"model_requires_usage_credits","uuid":"u-cr","timestamp":"not a time"}`,
	}
	for _, line := range records {
		e, ok := newestAPIError([]byte(line))
		if !ok {
			t.Fatalf("%s: not an API error record", line)
		}
		if got, want := e.Label(), flowAPILabel(e.Code, e.Status, e.Text); got != want {
			t.Errorf("%s: Label = %q, flow rule = %q", line, got, want)
		}
		if got, want := e.Key(), flowAPIEpisodeKey(e.ID, e.At); got != want {
			t.Errorf("%s: Key = %q, flow rule = %q", line, got, want)
		}
	}
}

func TestLabelRules(t *testing.T) {
	cases := []struct {
		e    APIError
		want string
	}{
		{APIError{Code: "usage_limit_reached", Status: 429}, "usage_limit_reached"},
		{APIError{Status: 503}, "503"},
		{APIError{Text: "usage limit"}, "\"usage limit\""},
		{APIError{}, "unknown"},
	}
	for _, c := range cases {
		if got := c.e.Label(); got != c.want {
			t.Errorf("Label(%+v) = %q, want %q", c.e, got, c.want)
		}
	}
}

func TestKeyRules(t *testing.T) {
	at := time.Date(2026, 11, 13, 5, 20, 0, 500, time.FixedZone("x", 7*3600))
	if got := (APIError{ID: "u-1", At: at}).Key(); got != "id:u-1" {
		t.Errorf("Key with id = %q", got)
	}
	want := "at:" + at.UTC().Format(time.RFC3339Nano)
	if got := (APIError{At: at}).Key(); got != want {
		t.Errorf("Key without id = %q, want %q", got, want)
	}
	if got := (APIError{}).Key(); got != "at:0001-01-01T00:00:00Z" {
		t.Errorf("Key of zero record = %q", got)
	}
}

// TestAPIErrorIsTransient pins the rule table of APIError.IsTransient, which
// is the seat observer's apiErrorTransient (seat/apierror.go:335-349) and the
// flow's apiTransient (internal/flow/apierror.go:38-53) kept with the record
// (GitHub #60): the limit codes and 401/403 beat a recorded true, a recorded
// answer wins otherwise, and without one only a 5xx is transient.
func TestAPIErrorIsTransient(t *testing.T) {
	yes, no := true, false
	rows := []struct {
		name string
		e    APIError
		want bool
	}{
		{"recorded false wins over a 5xx", APIError{Transient: &no, Status: 500}, false},
		{"recorded true is transient", APIError{Transient: &yes, Status: 429}, true},
		{"usage limit code beats recorded true", APIError{Transient: &yes, Code: "usage_limit_reached"}, false},
		{"credit code beats recorded true", APIError{Transient: &yes, Code: "model_requires_usage_credits"}, false},
		{"401 beats recorded true", APIError{Transient: &yes, Status: 401}, false},
		{"403 without the key is not transient", APIError{Status: 403}, false},
		{"500 without the key is transient", APIError{Status: 500}, true},
		{"529 without the key is transient", APIError{Status: 529}, true},
		{"429 without the key is not transient", APIError{Status: 429}, false},
		{"unknown record is not transient", APIError{}, false},
	}
	for _, row := range rows {
		if got := row.e.IsTransient(); got != row.want {
			t.Errorf("%s: IsTransient = %v, want %v", row.name, got, row.want)
		}
	}
}
