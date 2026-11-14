package usage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const homeCwd = "/work/wt/T-204"

var homeT0 = time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)

// slugFolder creates the claude project folder of homeCwd under the claude home and puts one small session
// file with the given mtime in it. The file holds one usage record so MeasureSpans counts one call.
func slugFolder(t *testing.T, claudeHome string, mtime time.Time) string {
	t.Helper()
	dir := claudeSessionDir(Locator{ClaudeDir: claudeHome}, homeCwd)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	line := `{"timestamp":"` + homeT0.Format(time.RFC3339Nano) + `","message":{"id":"m-` + filepath.Base(claudeHome) + `","usage":{"input_tokens":7,"output_tokens":1}}}` + "\n"
	path := filepath.Join(dir, "s.jsonl")
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	return dir
}

// claudeSpan is a one-run span wide enough to take the record of slugFolder.
func claudeSpan() []Span {
	return []Span{{Harness: "claude", From: homeT0.Add(-time.Hour), To: homeT0.Add(time.Hour)}}
}

// found reports which home's folder both LastActivity and MeasureSpans read, by the mtime and the message id.
func found(t *testing.T, loc Locator, wantMtime time.Time) {
	t.Helper()
	got, err := loc.LastActivity("claude", homeCwd)
	if err != nil || !got.Equal(wantMtime) {
		t.Fatalf("LastActivity = %v, %v; want %v", got, err, wantMtime)
	}
	tokens, errs := loc.MeasureSpans(homeCwd, claudeSpan())
	if errs[0] != nil || tokens[0].Calls != 1 || tokens[0].Input != 7 {
		t.Fatalf("MeasureSpans = %+v, %v; want one call with 7 input", tokens[0], errs[0])
	}
}

func TestClaudeHomeSettingFirst(t *testing.T) {
	home := t.TempDir()
	setting, env := t.TempDir(), t.TempDir()
	want := homeT0.Add(1 * time.Minute)
	slugFolder(t, setting, want)
	slugFolder(t, env, homeT0.Add(9*time.Minute))
	found(t, Locator{Home: home, ClaudeDir: env, WriterHome: setting}, want)
}

func TestClaudeHomeEnvNext(t *testing.T) {
	home := t.TempDir()
	env := t.TempDir()
	want := homeT0.Add(1 * time.Minute)
	slugFolder(t, env, want)
	slugFolder(t, filepath.Join(home, ".claude"), homeT0.Add(9*time.Minute))
	found(t, Locator{Home: home, ClaudeDir: env}, want)
}

func TestClaudeHomeDefault(t *testing.T) {
	home := t.TempDir()
	want := homeT0.Add(2 * time.Minute)
	slugFolder(t, filepath.Join(home, ".claude"), want)
	found(t, Locator{Home: home, ClaudeDir: t.TempDir()}, want)
}

func TestClaudeHomeGlobHit(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	want := homeT0.Add(3 * time.Minute)
	slugFolder(t, filepath.Join(home, ".claude-bench"), want)
	found(t, Locator{Home: home, ClaudeDir: t.TempDir()}, want)
}

func TestClaudeHomeTwoGlobHitsNewestWins(t *testing.T) {
	for _, aNewer := range []bool{true, false} {
		home := t.TempDir()
		ta, tb := homeT0, homeT0.Add(time.Minute)
		if aNewer {
			ta, tb = tb, ta
		}
		slugFolder(t, filepath.Join(home, ".claude-a"), ta)
		slugFolder(t, filepath.Join(home, ".claude-b"), tb)
		want := tb
		if aNewer {
			want = ta
		}
		found(t, Locator{Home: home, ClaudeDir: t.TempDir()}, want)
	}
}

func TestClaudeHomeNotFoundListsCandidates(t *testing.T) {
	home := t.TempDir()
	setting, env := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".claude-x"), 0o755); err != nil {
		t.Fatal(err)
	}
	// The env home equals Home/.claude, so it must be listed once.
	loc := Locator{Home: home, ClaudeDir: env, WriterHome: setting}
	_, err := loc.LastActivity("claude", homeCwd)
	if err == nil {
		t.Fatal("LastActivity: want an error")
	}
	first := claudeSessionDir(Locator{ClaudeDir: setting}, homeCwd)
	if !strings.HasPrefix(err.Error(), "usage: no readable claude session directory "+first+": ") {
		t.Fatalf("error = %q, want today's text for the setting's folder first", err)
	}
	var want []string
	for _, h := range []string{setting, env, filepath.Join(home, ".claude"), filepath.Join(home, ".claude-x")} {
		want = append(want, claudeSessionDir(Locator{ClaudeDir: h}, homeCwd))
	}
	if !strings.HasSuffix(err.Error(), "; candidates tried: "+strings.Join(want, ", ")) {
		t.Fatalf("error = %q, want candidates %v", err, want)
	}
	_, errs := loc.MeasureSpans(homeCwd, claudeSpan())
	if errs[0] == nil || !strings.Contains(errs[0].Error(), "; candidates tried: ") {
		t.Fatalf("MeasureSpans error = %v, want the candidates list", errs[0])
	}
}

func TestClaudeHomeNoDuplicateCandidates(t *testing.T) {
	home := t.TempDir()
	def := filepath.Join(home, ".claude")
	if err := os.MkdirAll(def, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := Locator{Home: home, ClaudeDir: def, WriterHome: def}.LastActivity("claude", homeCwd)
	if err == nil {
		t.Fatal("want an error")
	}
	dir := claudeSessionDir(Locator{ClaudeDir: def}, homeCwd)
	if n := strings.Count(err.Error(), dir); n != 3 { // the head, the os error and the list
		t.Fatalf("error = %q; folder appears %d times, want 3", err, n)
	}
}

func TestClaudeHomeWithoutSlugFolderIsSkipped(t *testing.T) {
	home := t.TempDir()
	setting := t.TempDir() // exists, lacks the slug folder
	want := homeT0.Add(time.Minute)
	slugFolder(t, filepath.Join(home, ".claude"), want)
	found(t, Locator{Home: home, ClaudeDir: t.TempDir(), WriterHome: setting}, want)
}
