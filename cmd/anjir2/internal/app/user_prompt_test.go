package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// userPromptStdin is the hook JSON of a message the user sent. The session id
// is the one herdr ties to a pane.
func userPromptStdin(session string) string {
	if session == "" {
		return `{"hook_event_name":"UserPromptSubmit","prompt":"hello"}`
	}
	return `{"session_id":"` + session + `","hook_event_name":"UserPromptSubmit","prompt":"hello"}`
}

// runUserPrompt runs UserPromptContext for the pane and the hook JSON, and
// returns what was printed and the error.
func runUserPrompt(t *testing.T, repo, pane, stdin string, r *paneListRunner) (string, error) {
	t.Helper()
	t.Setenv("HERDR_PANE_ID", pane)
	var out bytes.Buffer
	err := New(Opts{Herdr: r}).UserPromptContext(context.Background(), repo, strings.NewReader(stdin), &out)
	return out.String(), err
}

// writeUserProject writes a project.toml into the repository's state folder.
func writeUserProject(t *testing.T, repo, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(body), 0o644); err != nil {
		t.Fatalf("write project.toml: %v", err)
	}
}

// TestUserPromptManagerWithUserLanguage: the manager seat gets one line with the
// user language and the seat language, and the seat language is the built-in
// default when the project names none.
func TestUserPromptManagerWithUserLanguage(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	writeUserProject(t, repo, "test_cmd = \"true\"\n\n[language]\nuser = \"Indonesian\"\n")
	out, err := runUserPrompt(t, repo, "mgr-pane", userPromptStdin(""), nil)
	if err != nil {
		t.Fatalf("UserPromptContext: %v", err)
	}
	want := "Answer the user in Indonesian ([language] user); write to other seats and files in English ([language] seats).\n"
	if out != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
	if strings.Count(out, "\n") != 1 {
		t.Errorf("output is not one line: %q", out)
	}
}

// TestUserPromptManagerWithoutUserLanguage: with no user language the manager
// gets the seats half alone, and the seat language is the project's when it sets
// one.
func TestUserPromptManagerWithoutUserLanguage(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{
			"unset seats",
			"test_cmd = \"true\"\n",
			"Write to other seats and files in English ([language] seats).\n",
		},
		{
			"German seats",
			"test_cmd = \"true\"\n\n[language]\nseats = \"German\"\n",
			"Write to other seats and files in German ([language] seats).\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := sessionLedger(t, sessionSettings())
			writeUserProject(t, repo, tc.body)
			out, err := runUserPrompt(t, repo, "mgr-pane", userPromptStdin(""), nil)
			if err != nil {
				t.Fatalf("UserPromptContext: %v", err)
			}
			if out != tc.want {
				t.Fatalf("output = %q, want %q", out, tc.want)
			}
		})
	}
}

// TestUserPromptArchitectSeatLanguage: the architect gets the seat language
// alone, and the line never names the user language.
func TestUserPromptArchitectSeatLanguage(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	writeUserProject(t, repo, "test_cmd = \"true\"\n\n[language]\nuser = \"Indonesian\"\nseats = \"German\"\n")
	out, err := runUserPrompt(t, repo, "arch-pane", userPromptStdin(""), nil)
	if err != nil {
		t.Fatalf("UserPromptContext: %v", err)
	}
	want := "Write in German ([language] seats); quote the user's words verbatim.\n"
	if out != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
	if strings.Contains(out, "Indonesian") {
		t.Errorf("the architect line names the user language: %q", out)
	}
}

// TestUserPromptFromHerdrPane: the pane herdr ties the session to decides the
// seat, not HERDR_PANE_ID, which is stale here.
func TestUserPromptFromHerdrPane(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	writeUserProject(t, repo, "test_cmd = \"true\"\n\n[language]\nuser = \"Indonesian\"\n")
	r := &paneListRunner{out: paneListWith("mgr-pane", "sess-1")}
	out, err := runUserPrompt(t, repo, "wC:p1", userPromptStdin("sess-1"), r)
	if err != nil {
		t.Fatalf("UserPromptContext: %v", err)
	}
	want := "Answer the user in Indonesian ([language] user); write to other seats and files in English ([language] seats).\n"
	if out != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
	if r.calls != 1 {
		t.Errorf("herdr called %d times, want 1", r.calls)
	}
}

// TestUserPromptNotASeatPrintsNothing: every case that is no seat of this
// repository, or has nothing to read, prints nothing and returns nil.
func TestUserPromptNotASeatPrintsNothing(t *testing.T) {
	for _, tc := range []struct {
		name  string
		repo  func(t *testing.T) string
		pane  string
		stdin string
		r     *paneListRunner
		calls int
	}{
		{
			name: "another pane",
			repo: func(t *testing.T) string {
				repo := sessionLedger(t, sessionSettings())
				writeUserProject(t, repo, "test_cmd = \"true\"\n")
				return repo
			},
			pane:  "w8:pOTHER",
			stdin: userPromptStdin(""),
		},
		{
			name: "no herdr pane",
			repo: func(t *testing.T) string {
				repo := sessionLedger(t, sessionSettings())
				writeUserProject(t, repo, "test_cmd = \"true\"\n")
				return repo
			},
			pane:  "",
			stdin: userPromptStdin("sess-1"),
			// The gate comes before any herdr call: no pane, no call.
			r:     &paneListRunner{out: paneListWith("mgr-pane", "sess-1")},
			calls: 0,
		},
		{
			name: "no ledger file",
			repo: func(t *testing.T) string {
				repo := t.TempDir()
				if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
					t.Fatalf("make state folder: %v", err)
				}
				writeUserProject(t, repo, "test_cmd = \"true\"\n")
				return repo
			},
			pane:  "mgr-pane",
			stdin: userPromptStdin(""),
		},
		{
			name:  "empty repository",
			repo:  func(t *testing.T) string { return "" },
			pane:  "mgr-pane",
			stdin: userPromptStdin(""),
		},
		{
			name: "no project.toml",
			repo: func(t *testing.T) string {
				return sessionLedger(t, sessionSettings())
			},
			pane:  "mgr-pane",
			stdin: userPromptStdin(""),
		},
		{
			name: "unparsable stdin",
			repo: func(t *testing.T) string {
				repo := sessionLedger(t, sessionSettings())
				writeUserProject(t, repo, "test_cmd = \"true\"\n")
				return repo
			},
			pane:  "mgr-pane",
			stdin: `{"session_id":`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := runUserPrompt(t, tc.repo(t), tc.pane, tc.stdin, tc.r)
			if err != nil {
				t.Fatalf("UserPromptContext: %v", err)
			}
			if out != "" {
				t.Errorf("output = %q, want none", out)
			}
			if tc.r != nil && tc.r.calls != tc.calls {
				t.Errorf("herdr called %d times, want %d", tc.r.calls, tc.calls)
			}
		})
	}
}

// TestUserPromptBrokenProjectFailsOpen: a project.toml that does not load is an
// error with no line, and the hook still exits 0.
func TestUserPromptBrokenProjectFailsOpen(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"bad TOML", "test_cmd = \n"},
		{"invalid seat language", "test_cmd = \"true\"\n\n[language]\nseats = \"1nvalid!\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := sessionLedger(t, sessionSettings())
			writeUserProject(t, repo, tc.body)
			out, err := runUserPrompt(t, repo, "mgr-pane", userPromptStdin(""), nil)
			if err == nil {
				t.Fatal("UserPromptContext returned nil, want an error")
			}
			if out != "" {
				t.Errorf("output = %q, want none", out)
			}
		})
	}
}

// TestUserPromptWritesNothing: the hook reads the ledger and writes nothing: the
// file keeps its bytes and its time, and a repository without a ledger gets
// none.
func TestUserPromptWritesNothing(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	writeUserProject(t, repo, "test_cmd = \"true\"\n\n[language]\nuser = \"Indonesian\"\n")
	path := filepath.Join(repo, ".anjir2", "ledger.db")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	beforeInfo, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat ledger: %v", err)
	}
	if out, err := runUserPrompt(t, repo, "mgr-pane", userPromptStdin(""), nil); err != nil || out == "" {
		t.Fatalf("UserPromptContext = %q, %v; want a line and no error", out, err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Errorf("the ledger bytes changed")
	}
	afterInfo, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat ledger: %v", err)
	}
	if !afterInfo.ModTime().Equal(beforeInfo.ModTime()) {
		t.Errorf("the ledger time changed: %v, want %v", afterInfo.ModTime(), beforeInfo.ModTime())
	}

	bare := t.TempDir()
	if err := os.MkdirAll(filepath.Join(bare, ".anjir2"), 0o755); err != nil {
		t.Fatalf("make state folder: %v", err)
	}
	writeUserProject(t, bare, "test_cmd = \"true\"\n")
	if out, err := runUserPrompt(t, bare, "mgr-pane", userPromptStdin(""), nil); err != nil || out != "" {
		t.Fatalf("UserPromptContext = %q, %v; want no line and no error", out, err)
	}
	if _, err := os.Stat(filepath.Join(bare, ".anjir2", "ledger.db")); !os.IsNotExist(err) {
		t.Errorf("a ledger was created: %v", err)
	}
}
