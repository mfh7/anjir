package usage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestSessionFileByID: only the file of the asked session is read, whatever
// other sessions of the worktree started or wrote, and a missing one is no error
// record.
func TestSessionFileByID(t *testing.T) {
	t.Setenv("PI_CODING_AGENT_DIR", "")
	const cwd = "/work/fix"
	at := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	claudeBlock := `{"type":"assistant","timestamp":"2026-12-28T09:00:00Z","uuid":"u1","isApiErrorMessage":true,"apiErrorStatus":429}`
	for _, tc := range []struct{ harness, prefix, healthy, block string }{
		{"claude", "", `{"type":"user"}`, claudeBlock},
		{"pi", "2026-12-28T09-00-00-000Z_", piSessionHeader("2026-12-28T09:00:00Z"), piErrorFreeQuota},
	} {
		t.Run(tc.harness, func(t *testing.T) {
			home := t.TempDir()
			// For claude, the writer home is searched first and holds another
			// session of the same worktree; the own file is in a later home,
			// found by the glob.
			loc := Locator{Home: home, WriterHome: filepath.Join(home, "profile")}
			dirs := []string{claudeSessionDir(Locator{ClaudeDir: loc.WriterHome}, cwd), claudeSessionDir(Locator{ClaudeDir: filepath.Join(home, ".claude-x")}, cwd)}
			if tc.harness == "pi" {
				dirs = []string{piSessionDir(loc, cwd), piSessionDir(loc, cwd)}
			}
			for _, dir := range dirs {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			check := func(when string, wantFile, wantErr bool) {
				t.Helper()
				_, blocked, err := loc.SessionAPIError(tc.harness, cwd, "own")
				if err != nil || blocked != wantErr {
					t.Errorf("%s: provider error = %v, %v; want %v", when, blocked, err, wantErr)
				}
				got, ok, err := loc.SessionActivity(tc.harness, cwd, "own")
				if err != nil || ok != wantFile || ok && !got.Equal(at) {
					t.Errorf("%s: activity = %v, %v, %v; want a file: %v", when, got, ok, err, wantFile)
				}
			}
			check("no session", false, false)
			writeLines(t, filepath.Join(dirs[0], tc.prefix+"reviewer.jsonl"), tc.healthy, tc.block)
			writeLines(t, filepath.Join(dirs[0], tc.prefix+"not-own.jsonl"), tc.healthy, tc.block)
			check("only other sessions", false, false)
			own := filepath.Join(dirs[1], tc.prefix+"own.jsonl")
			for _, step := range []struct {
				when  string
				lines []string
				want  bool
			}{{"healthy", []string{tc.healthy}, false}, {"blocked", []string{tc.healthy, tc.block}, true}} {
				writeLines(t, own, step.lines...)
				if err := os.Chtimes(own, at, at); err != nil {
					t.Fatal(err)
				}
				check(step.when, true, step.want)
			}
		})
	}
	loc := Locator{Home: t.TempDir()}
	for _, args := range [][3]string{{"codex", cwd, "own"}, {"pi", "", "own"}, {"pi", cwd, ""}} {
		if _, _, err := loc.SessionAPIError(args[0], args[1], args[2]); err == nil {
			t.Errorf("SessionAPIError(%q): want an error", args)
		}
	}
}

// TestSessionFileByIDPiAgentDir: Pi keeps its sessions in the profile
// PI_CODING_AGENT_DIR names, not only in the default profile, and expands a
// leading ~ in that setting.
func TestSessionFileByIDPiAgentDir(t *testing.T) {
	const cwd = "/work/fix"
	for _, tc := range []struct {
		name    string
		setting func(home string) string
		dir     func(home string) string
	}{
		{"absolute", func(home string) string { return filepath.Join(home, "custom-pi") }, func(home string) string { return filepath.Join(home, "custom-pi") }},
		{"tilde", func(string) string { return "~/custom" }, func(home string) string { return filepath.Join(home, "custom") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("PI_CODING_AGENT_DIR", tc.setting(home))
			loc := Locator{Home: home}
			at := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
			own := filepath.Join(tc.dir(home), "sessions", "--work-fix--", "2026-12-28T09-00-00-000Z_own.jsonl")
			writeLines(t, own, piSessionHeader("2026-12-28T09:00:00Z"), piErrorFreeQuota)
			if err := os.Chtimes(own, at, at); err != nil {
				t.Fatal(err)
			}
			e, ok, err := loc.SessionAPIError("pi", cwd, "own")
			if err != nil || !ok || e.Status != 429 {
				t.Errorf("provider error = %+v, %v, %v; want the session under PI_CODING_AGENT_DIR", e, ok, err)
			}
			got, ok, err := loc.SessionActivity("pi", cwd, "own")
			if err != nil || !ok || !got.Equal(at) {
				t.Errorf("activity = %v, %v, %v; want %v", got, ok, err, at)
			}
		})
	}
}

// TestSessionFileByIDPiProfileDirErrorIsolation: a non-directory at one Pi
// profile's session path does not hide the session of the other profile.
func TestSessionFileByIDPiProfileDirErrorIsolation(t *testing.T) {
	const cwd = "/work/fix"
	at := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	check := func(t *testing.T, loc Locator) {
		t.Helper()
		e, ok, err := loc.SessionAPIError("pi", cwd, "own")
		if err != nil || !ok || e.Status != 429 {
			t.Errorf("provider error = %+v, %v, %v; want the session of the other profile", e, ok, err)
		}
		got, ok, err := loc.SessionActivity("pi", cwd, "own")
		if err != nil || !ok || !got.Equal(at) {
			t.Errorf("activity = %v, %v, %v; want %v", got, ok, err, at)
		}
	}
	writeOwn := func(t *testing.T, dir string) {
		t.Helper()
		own := filepath.Join(dir, "2026-12-28T09-00-00-000Z_own.jsonl")
		writeLines(t, own, piSessionHeader("2026-12-28T09:00:00Z"), piErrorFreeQuota)
		if err := os.Chtimes(own, at, at); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("custom profile path is a file", func(t *testing.T) {
		home := t.TempDir()
		loc := Locator{Home: home}
		writeOwn(t, piSessionDir(loc, cwd))
		custom := filepath.Join(home, "custom-pi")
		if err := os.WriteFile(custom, []byte("not a directory"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PI_CODING_AGENT_DIR", custom)
		check(t, loc)
	})

	t.Run("default profile path is a file", func(t *testing.T) {
		home := t.TempDir()
		loc := Locator{Home: home}
		custom := filepath.Join(home, "custom-pi")
		t.Setenv("PI_CODING_AGENT_DIR", custom)
		writeOwn(t, filepath.Join(custom, "sessions", "--work-fix--"))
		def := piSessionDir(loc, cwd)
		if err := os.MkdirAll(filepath.Dir(def), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(def, []byte("not a directory"), 0o600); err != nil {
			t.Fatal(err)
		}
		check(t, loc)
	})
}
