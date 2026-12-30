package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

const (
	seatPane      = "w8:p9"
	seatStartedAt = "2026-11-15T14:00:00Z"
	seatSessionTs = "2026-11-15T14:06:47Z"
	seatAllowTOML = `test_cmd = "true"
[permissions]
allow = [
  { command = "go test", options = ["-run", "-count", "-timeout", "-v", "-race", "-short"] },
  { command = "go vet" },
]
`
)

// simpleScreen is the prompt block of the recorded simple screen, from the
// solid line to the footer (copied from internal/permprompt/permprompt_test.go).
const simpleScreen = `───────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
 Bash command
 Run all Go tests in the project

╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌
 go test ./...
╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌

 Do you want to proceed?
 ❯ 1. Yes
   2. Yes, and don’t ask again for: go test *
   3. Yes, and switch to auto mode · auto mode handles these prompts for you
   4. No

 tab to amend · ctrl+x r to report unwanted prompt · esc to cancel
`

// seatScreen is the recorded simple screen with its command line replaced.
func seatScreen(command string) string {
	return strings.Replace(simpleScreen, " go test ./...", " "+command, 1)
}

// seatCursorOn2 is the recorded simple screen with the cursor on option 2.
func seatCursorOn2() string {
	s := strings.Replace(simpleScreen, " ❯ 1. Yes", "   1. Yes", 1)
	return strings.Replace(s, "   2. Yes, and don’t ask again for: go test *", " ❯ 2. Yes, and don’t ask again for: go test *", 1)
}

// seatAnswerFake is the herdr runner of the seat answer tests: pane get names a
// repository cwd, pane read answers from screens and agent send-keys is
// recorded.
type seatAnswerFake struct {
	repo      string
	screens   []string
	reads     int
	readErr   error
	keyErr    error
	keys      [][]string
	beforeKey func()
}

func (f *seatAnswerFake) Run(_ context.Context, args ...string) (string, error) {
	switch {
	case hasPrefix(args, "pane", "get"):
		return fmt.Sprintf(`{"result":{"pane":{"pane_id":%q,"cwd":%q}}}`, args[2], f.repo), nil
	case hasPrefix(args, "pane", "read"):
		if f.readErr != nil {
			return "", f.readErr
		}
		i := f.reads
		if i >= len(f.screens) {
			i = len(f.screens) - 1
		}
		f.reads++
		return f.screens[i], nil
	case hasPrefix(args, "agent", "send-keys"):
		if f.beforeKey != nil {
			f.beforeKey()
		}
		f.keys = append(f.keys, append([]string(nil), args[2:]...))
		return "", f.keyErr
	}
	return "", fmt.Errorf("seat answer test: unexpected herdr call %v", args)
}

// seatAnswerFixture is one seat answer test's world: a repository with a
// permission list, one running claude run with its worktree stored, a pending
// Bash call in the run's session and the recorded screen on its pane.
type seatAnswerFixture struct {
	t         *testing.T
	repo      string
	wt        string
	claudeDir string
	l         *ledger.Ledger
	task      string
	runID     int64
	fake      *seatAnswerFake
}

func newSeatAnswerFixture(t *testing.T) *seatAnswerFixture {
	t.Helper()
	t.Setenv("HERDR_PANE_ID", "")
	testenv.Home(t, t.TempDir())
	claudeDir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", claudeDir)
	repo := initRepo(t)
	seatWriteProject(t, repo, seatAllowTOML)
	wt := filepath.Join(repo, "wt")
	if err := os.MkdirAll(wt, 0o755); err != nil {
		t.Fatal(err)
	}
	l := mustLedger(t, repo)
	if err := l.SetSetting("watchdog", "off"); err != nil {
		t.Fatal(err)
	}
	task, err := l.NewTask("seat answer", "one-shot", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetTaskRequest(task, "{}", wt); err != nil {
		t.Fatal(err)
	}
	runID, err := l.StartRun(task, "code-writer", "claude", "opus", seatPane, "")
	if err != nil {
		t.Fatal(err)
	}
	seatExec(t, repo, "UPDATE runs SET started_at = ? WHERE id = ?", seatStartedAt, runID)
	f := &seatAnswerFixture{t: t, repo: repo, wt: wt, claudeDir: claudeDir, l: l, task: task, runID: runID,
		fake: &seatAnswerFake{repo: repo, screens: []string{simpleScreen}}}
	f.writeSession("go test ./...", false)
	return f
}

// writeSession writes the run's claude session file with one pending Bash call
// for command, optionally unsandboxed.
func (f *seatAnswerFixture) writeSession(command string, unsandboxed bool) {
	f.t.Helper()
	extra := ""
	if unsandboxed {
		extra = `,"dangerouslyDisableSandbox":true`
	}
	cwd := strconv.Quote(f.wt)
	user := `{"type":"user","cwd":` + cwd + `,"timestamp":"` + seatSessionTs + `","message":{"role":"user","content":"run it"}}`
	use := `{"type":"assistant","cwd":` + cwd + `,"timestamp":"` + seatSessionTs + `","message":{"id":"m1","role":"assistant","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":` + strconv.Quote(command) + extra + `}}]}}`
	claudeLocSession(f.t, f.claudeDir, f.wt, user, use)
}

// seatAnswer calls SeatAnswer on the fixture's App.
func (f *seatAnswerFixture) seatAnswer(allow bool) (string, error) {
	return New(Opts{Herdr: f.fake}).SeatAnswer(context.Background(), f.repo, SeatAnswerRequest{Task: f.task, Allow: allow})
}

// seatWriteProject writes the repository's project.toml.
func seatWriteProject(t *testing.T, repo, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// seatExec runs one SQL statement on the repository's ledger file.
func seatExec(t *testing.T, repo, query string, args ...any) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(repo, ".anjir2", "ledger.db")+"?_busy_timeout=5000")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func TestSeatAnswerAllowOnce(t *testing.T) {
	f := newSeatAnswerFixture(t)
	marker := watchdog.RunMarker(f.runID)
	wantEvent := "permission allowed once: go test ./..." + marker
	eventsAtKey := -1
	f.fake.beforeKey = func() {
		evs, err := f.l.Events(f.task)
		if err != nil {
			t.Fatalf("Events before key: %v", err)
		}
		eventsAtKey = len(evs)
		if len(evs) != 1 || evs[0].Kind != "watchdog" || evs[0].Line != wantEvent {
			t.Errorf("events before key = %+v, want one %q", evs, wantEvent)
		}
	}
	command, err := f.seatAnswer(true)
	if err != nil {
		t.Fatalf("SeatAnswer: %v", err)
	}
	if command != "go test ./..." {
		t.Errorf("command = %q, want go test ./...", command)
	}
	if eventsAtKey != 1 {
		t.Errorf("send-keys saw %d events, want 1", eventsAtKey)
	}
	evs, err := f.l.Events(f.task)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 1 || evs[0].Kind != "watchdog" || evs[0].Line != wantEvent {
		t.Errorf("events = %+v, want one %q", evs, wantEvent)
	}
	if len(f.fake.keys) != 1 || len(f.fake.keys[0]) != 2 || f.fake.keys[0][0] != seatPane || f.fake.keys[0][1] != "1" {
		t.Errorf("keys = %v, want one send-keys of pane %s and key 1", f.fake.keys, seatPane)
	}
}

func TestSeatAnswerDeny(t *testing.T) {
	f := newSeatAnswerFixture(t)
	// --deny needs neither a session file nor a permission list.
	if err := os.RemoveAll(filepath.Join(f.claudeDir, "projects")); err != nil {
		t.Fatal(err)
	}
	seatWriteProject(t, f.repo, "test_cmd = \"true\"\n")
	command, err := f.seatAnswer(false)
	if err != nil {
		t.Fatalf("SeatAnswer: %v", err)
	}
	if command != "go test ./..." {
		t.Errorf("command = %q, want go test ./...", command)
	}
	if len(f.fake.keys) != 1 || len(f.fake.keys[0]) != 2 || f.fake.keys[0][0] != seatPane || f.fake.keys[0][1] != "4" {
		t.Errorf("keys = %v, want one send-keys of pane %s and key 4", f.fake.keys, seatPane)
	}
	evs, err := f.l.Events(f.task)
	if err != nil {
		t.Fatal(err)
	}
	want := "permission denied: go test ./..." + watchdog.RunMarker(f.runID)
	if len(evs) != 1 || evs[0].Kind != "watchdog" || evs[0].Line != want {
		t.Errorf("events = %+v, want one %q", evs, want)
	}
}

func TestSeatAnswerRefusals(t *testing.T) {
	rows := []struct {
		name  string
		setup func(t *testing.T, f *seatAnswerFixture)
		want  []string
	}{
		{"no running run", func(t *testing.T, f *seatAnswerFixture) {
			if err := f.l.EndRun(f.runID, "done", ""); err != nil {
				t.Fatal(err)
			}
		}, []string{"0 running runs"}},
		{"two running runs", func(t *testing.T, f *seatAnswerFixture) {
			if _, err := f.l.StartRun(f.task, "code-writer", "claude", "opus", "w8:p10", ""); err != nil {
				t.Fatal(err)
			}
		}, []string{"2 running runs"}},
		{"pi run", func(t *testing.T, f *seatAnswerFixture) {
			seatExec(t, f.repo, "UPDATE runs SET harness = 'pi' WHERE id = ?", f.runID)
		}, []string{`"pi"`, "claude"}},
		{"pane of another repository", func(t *testing.T, f *seatAnswerFixture) {
			f.fake.repo = initRepo(t)
		}, []string{"pane owner"}},
		{"unreadable screen", func(t *testing.T, f *seatAnswerFixture) {
			f.fake.readErr = errors.New("screen gone")
		}, []string{"screen gone", "; ask the user to answer in the pane"}},
		{"cursor on option 2", func(t *testing.T, f *seatAnswerFixture) {
			f.fake.screens = []string{seatCursorOn2()}
		}, []string{"cursor"}},
		{"no stored worktree", func(t *testing.T, f *seatAnswerFixture) {
			seatExec(t, f.repo, "UPDATE tasks SET request = NULL, worktree = NULL WHERE id = ?", f.task)
		}, []string{"no stored worktree"}},
		{"start time does not parse", func(t *testing.T, f *seatAnswerFixture) {
			seatExec(t, f.repo, "UPDATE runs SET started_at = 'yesterday' WHERE id = ?", f.runID)
		}, []string{"does not parse"}},
		{"no session file", func(t *testing.T, f *seatAnswerFixture) {
			if err := os.RemoveAll(filepath.Join(f.claudeDir, "projects")); err != nil {
				t.Fatal(err)
			}
		}, []string{"no single pending Bash call"}},
		{"another command in the session", func(t *testing.T, f *seatAnswerFixture) {
			f.writeSession("go vet ./...", false)
		}, []string{"is not the screen's"}},
		{"unsandboxed", func(t *testing.T, f *seatAnswerFixture) {
			f.writeSession("go test ./...", true)
		}, []string{"unsandboxed"}},
		{"command outside the list", func(t *testing.T, f *seatAnswerFixture) {
			f.fake.screens = []string{seatScreen("git status")}
			f.writeSession("git status", false)
		}, []string{"match no entry", "; ask the user, or use --deny"}},
		{"empty list", func(t *testing.T, f *seatAnswerFixture) {
			seatWriteProject(t, f.repo, "test_cmd = \"true\"\n")
		}, []string{"no command is allowed"}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			f := newSeatAnswerFixture(t)
			row.setup(t, f)
			command, err := f.seatAnswer(true)
			if err == nil {
				t.Fatalf("SeatAnswer = %q, nil; want a refusal", command)
			}
			if !strings.HasPrefix(err.Error(), "seat answer: ") {
				t.Errorf("error = %q, want prefix %q", err, "seat answer: ")
			}
			for _, w := range row.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error = %q, lacks %q", err, w)
				}
			}
			if command != "" {
				t.Errorf("command = %q on a refusal, want empty", command)
			}
			evs, e := f.l.Events(f.task)
			if e != nil {
				t.Fatal(e)
			}
			if len(evs) != 0 {
				t.Errorf("events = %+v, want none", evs)
			}
			if len(f.fake.keys) != 0 {
				t.Errorf("keys = %v, want none", f.fake.keys)
			}
		})
	}
}

func TestSeatAnswerScreenChanged(t *testing.T) {
	rows := []struct {
		name    string
		allow   bool
		screens []string
	}{
		{"allow, another command", true, []string{simpleScreen, seatScreen("go vet ./...")}},
		{"deny, another command", false, []string{simpleScreen, seatScreen("go vet ./...")}},
		{"allow, another cursor", true, []string{simpleScreen, seatCursorOn2()}},
		{"deny, another cursor", false, []string{simpleScreen, seatCursorOn2()}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			f := newSeatAnswerFixture(t)
			f.fake.screens = row.screens
			command, err := f.seatAnswer(row.allow)
			if err == nil || !strings.Contains(err.Error(), "the prompt changed while it was checked; run the command again") {
				t.Fatalf("SeatAnswer = %q, %v; want the changed prompt refusal", command, err)
			}
			evs, e := f.l.Events(f.task)
			if e != nil {
				t.Fatal(e)
			}
			if len(evs) != 0 || len(f.fake.keys) != 0 {
				t.Errorf("events = %+v, keys = %v; want none", evs, f.fake.keys)
			}
		})
	}
}

func TestSeatAnswerEventFirst(t *testing.T) {
	t.Run("failed event write sends no key", func(t *testing.T) {
		f := newSeatAnswerFixture(t)
		seatExec(t, f.repo, "CREATE TRIGGER refuse_event BEFORE INSERT ON events BEGIN SELECT RAISE(ABORT, 'refused'); END")
		command, err := f.seatAnswer(true)
		if err == nil {
			t.Fatalf("SeatAnswer = %q, nil; want the write error", command)
		}
		if len(f.fake.keys) != 0 {
			t.Errorf("keys = %v, want none after a failed event write", f.fake.keys)
		}
		evs, e := f.l.Events(f.task)
		if e != nil {
			t.Fatal(e)
		}
		if len(evs) != 0 {
			t.Errorf("events = %+v, want none", evs)
		}
	})
	t.Run("failed key keeps both events", func(t *testing.T) {
		f := newSeatAnswerFixture(t)
		f.fake.keyErr = errors.New("send boom")
		command, err := f.seatAnswer(true)
		if err == nil {
			t.Fatalf("SeatAnswer = %q, nil; want the key error", command)
		}
		evs, e := f.l.Events(f.task)
		if e != nil {
			t.Fatal(e)
		}
		marker := watchdog.RunMarker(f.runID)
		first := "permission allowed once: go test ./..." + marker
		second := "permission answer failed: pane send-keys: send boom" + marker
		if len(evs) != 2 || evs[0].Kind != "watchdog" || evs[0].Line != first || evs[1].Kind != "watchdog" || evs[1].Line != second {
			t.Errorf("events = %+v, want %q and %q", evs, first, second)
		}
	})
}
