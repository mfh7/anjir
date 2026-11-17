package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/scratch"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestIgnoreAnjirFilesEmptyGitignore: an empty .gitignore receives the lines
// without a leading blank line, and a file without a final newline gets one
// before the lines.
func TestIgnoreAnjirFilesEmptyGitignore(t *testing.T) {
	wantLines := strings.Join(gitignoreLines, "\n") + "\n"

	empty := t.TempDir()
	if err := os.WriteFile(filepath.Join(empty, ".gitignore"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ignoreAnjirFiles(empty); err != nil {
		t.Fatalf("ignoreAnjirFiles on an empty file: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(empty, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != wantLines {
		t.Fatalf("empty .gitignore = %q, want %q", got, wantLines)
	}

	unterminated := t.TempDir()
	if err := os.WriteFile(filepath.Join(unterminated, ".gitignore"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ignoreAnjirFiles(unterminated); err != nil {
		t.Fatalf("ignoreAnjirFiles without a final newline: %v", err)
	}
	got, err = os.ReadFile(filepath.Join(unterminated, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "keep\n" + wantLines; string(got) != want {
		t.Fatalf(".gitignore = %q, want %q", got, want)
	}
}

// TestEnsureBoardOffSetting: the board setting "off" opens no board, and an
// absent setting opens one.
func TestEnsureBoardOffSetting(t *testing.T) {
	t.Run("off", func(t *testing.T) {
		t.Setenv("HERDR_PANE_ID", "w8:pA")
		f := &boardFake{paneExists: true}
		l := boardTestLedger(t)
		if err := l.SetSetting(boardSettingKey, "off"); err != nil {
			t.Fatal(err)
		}
		repo := notifyRepo(t)
		f.repo = repo
		a := boardApp(f, &bytes.Buffer{}, Opts{})

		a.ensureBoard(context.Background(), a.herdrClient(repo), l, repo, "/bin/anjir2")

		if n := f.splitCalls(); n != 0 {
			t.Fatalf("split calls = %d, want 0 while the board is off; calls = %v", n, f.calls)
		}
		if _, ok, _ := l.Setting(boardPaneKey); ok {
			t.Error("board.pane was stored while the board is off")
		}
	})

	t.Run("unset", func(t *testing.T) {
		t.Setenv("HERDR_PANE_ID", "w8:pA")
		f := &boardFake{paneExists: true}
		l := boardTestLedger(t)
		repo := notifyRepo(t)
		f.repo = repo
		a := boardApp(f, &bytes.Buffer{}, Opts{})

		a.ensureBoard(context.Background(), a.herdrClient(repo), l, repo, "/bin/anjir2")

		if n := f.splitCalls(); n != 1 {
			t.Fatalf("split calls = %d, want 1 when the setting is unset; calls = %v", n, f.calls)
		}
		if pane, ok, _ := l.Setting(boardPaneKey); !ok || pane != "w8:pG" {
			t.Errorf("board.pane = %q, %v; want w8:pG", pane, ok)
		}
	})
}

// TestBriefClaimHeldExpiry: a claim that expires now is not held, and one a
// minute ahead is.
func TestBriefClaimHeldExpiry(t *testing.T) {
	l := boardTestLedger(t)
	id := "T-1"
	key := flow.BriefFixedKey(id)

	now := time.Now().Unix()
	if err := l.SetSetting(key, fmt.Sprintf("%d:owner", now)); err != nil {
		t.Fatal(err)
	}
	held, err := briefClaimHeld(l, id)
	if err != nil {
		t.Fatalf("briefClaimHeld at the expiry second: %v", err)
	}
	if held {
		t.Fatal("a claim that expires now is held")
	}

	if err := l.SetSetting(key, fmt.Sprintf("%d:owner", now+60)); err != nil {
		t.Fatal(err)
	}
	held, err = briefClaimHeld(l, id)
	if err != nil {
		t.Fatalf("briefClaimHeld a minute ahead: %v", err)
	}
	if !held {
		t.Fatal("a claim a minute ahead is not held")
	}
}

// TestBriefLaneReviewerSeat: an empty reviewer seat uses the project's
// reviewer seat, and a named one is kept.
func TestBriefLaneReviewerSeat(t *testing.T) {
	e := newBriefLaneEnv(t)
	e.p.Seats = map[string]config.SeatOverride{
		"code-reviewer": {Harness: "claude", Model: "m1"},
		"doc-reviewer":  {Harness: "codex", Model: "m3"},
	}
	req := flow.Request{Title: "One", Prompt: "work", Harness: "pi", Model: "m2"}
	got, err := e.a.briefLane(context.Background(), e.l, e.p, req)
	if err != nil {
		t.Fatalf("briefLane with an empty reviewer seat: %v", err)
	}
	if want := (flow.Lane{Harness: "claude", Model: "m1"}); got.BriefReviewer != want {
		t.Fatalf("BriefReviewer = %+v, want the reviewer seat's %+v", got.BriefReviewer, want)
	}

	req.ReviewerSeat = "doc-reviewer"
	got, err = e.a.briefLane(context.Background(), e.l, e.p, req)
	if err != nil {
		t.Fatalf("briefLane with a named reviewer seat: %v", err)
	}
	if want := (flow.Lane{Harness: "codex", Model: "m3"}); got.BriefReviewer != want {
		t.Fatalf("BriefReviewer = %+v, want the named seat's %+v", got.BriefReviewer, want)
	}
}

// TestRemoveFinishedScratchSilentOnSuccess: removing an existing scratch
// folder writes no warning.
func TestRemoveFinishedScratchSilentOnSuccess(t *testing.T) {
	testenv.TempDir(t)
	repo := t.TempDir()
	id := "T-1"
	dir, err := scratch.Create(repo, id)
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	New(Opts{Stderr: &stderr}).removeFinishedScratch(repo, []string{id})
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("the scratch folder still exists: %v", err)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want no warning on a clean removal", stderr.String())
	}
}

// TestCloseScratchSilentOnSuccess: closeScratch removes the folder and writes
// no warning.
func TestCloseScratchSilentOnSuccess(t *testing.T) {
	testenv.TempDir(t)
	repo := t.TempDir()
	id := "T-2"
	dir, err := scratch.Create(repo, id)
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	a := New(Opts{Stderr: &stderr})
	if err := a.closeScratch(repo, id); err != nil {
		t.Fatalf("closeScratch: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("the scratch folder still exists: %v", err)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want no warning on a clean removal", stderr.String())
	}
}

// TestStoppedCausesForReadsLedger: the stop cause comes back from the ledger,
// and a repository without a ledger gives a nil map and no error.
func TestStoppedCausesForReadsLedger(t *testing.T) {
	repo := t.TempDir()
	l, err := ledger.Open(filepath.Join(repo, ledgerPath))
	if err != nil {
		t.Fatal(err)
	}
	id, err := l.NewTask("stopped", flow.TierOneShot, "t/stopped")
	if err != nil {
		l.Close()
		t.Fatal(err)
	}
	if err := l.AddEvent(id, "cause", "scope"); err != nil {
		l.Close()
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "stopped"); err != nil {
		l.Close()
		t.Fatal(err)
	}
	l.Close()

	tasks := []ledger.Task{{ID: id, Status: "stopped"}}
	causes, err := stoppedCausesFor(repo, tasks)
	if err != nil {
		t.Fatalf("stoppedCausesFor: %v", err)
	}
	if causes == nil || causes[id] != "scope" {
		t.Fatalf("causes = %v, want %s: scope", causes, id)
	}

	// Without a ledger the function answers nil and no error, even when the
	// caller passes a stopped task.
	causes, err = stoppedCausesFor(t.TempDir(), tasks)
	if err != nil {
		t.Fatalf("stoppedCausesFor without a ledger: %v", err)
	}
	if causes != nil {
		t.Fatalf("causes = %v, want nil", causes)
	}

	// A broken ledger file is an error, not a silent nil map.
	broken := t.TempDir()
	if err := os.MkdirAll(filepath.Join(broken, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, ledgerPath), []byte("not a ledger"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := stoppedCausesFor(broken, nil); err == nil {
		t.Fatal("a broken ledger returned no error")
	}
}

// TestContinueSameModelErrorNamesWriterSeat: the same-model refusal names the
// stored writer seat, else the project's writer seat.
func TestContinueSameModelErrorNamesWriterSeat(t *testing.T) {
	l := boardTestLedger(t)
	if _, err := l.AddDecision("continue the reviewer", "reviewer pi m2", "user", ""); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ stored, want string }{
		{"", "code-writer"},
		{"doc-writer", "doc-writer"},
	} {
		t.Run("stored seat "+c.stored, func(t *testing.T) {
			id, err := l.NewTask("Continue", flow.TierOneShot, "t/continue")
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(flow.Request{
				Title: "Continue", Prompt: "work", Harness: "pi", Model: "m2",
				Tier: flow.TierOneShot, ReviewerSeat: "code-reviewer", Seat: c.stored,
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := l.SetTaskRequest(id, string(encoded), ""); err != nil {
				t.Fatal(err)
			}
			a := New(Opts{Decision: "D-1"})
			_, err = a.continueOptions(context.Background(), l, config.Project{}, id, flow.Lane{Harness: "pi", Model: "m2"})
			if err == nil {
				t.Fatal("continueOptions accepted a reviewer on the writer's model")
			}
			if !strings.Contains(err.Error(), "needs a reviewer on a different model than the writer") {
				t.Fatalf("error = %q, want the same-model refusal", err)
			}
			if want := "seat." + c.want + ".model"; !strings.Contains(err.Error(), want) {
				t.Errorf("error = %q, want it to name %s", err, want)
			}
		})
	}
}

// TestOpenDecisionLineAtLimit: the architect notice keeps a 200-rune question
// whole and cuts a 201-rune one to 200.
func TestOpenDecisionLineAtLimit(t *testing.T) {
	s := &noticeSender{}
	u := &fakeUserNotifier{}
	useUserNotifier(t, u, s)
	for _, n := range []int{openDecisionRunes, openDecisionRunes + 1} {
		repo := t.TempDir()
		turnSettings(t, repo, map[string]string{architectPaneKey: "arch-pane"})
		question := strings.Repeat("a", n)
		id, err := New(Opts{}).AddOpenDecision(repo, question, "")
		if err != nil {
			t.Fatalf("%d runes: AddOpenDecision: %v", n, err)
		}
		text := s.calls[len(s.calls)-1].text
		prefix := fmt.Sprintf("decision D-%d open: ", id)
		if !strings.HasPrefix(text, prefix) {
			t.Fatalf("%d runes: text = %q, want prefix %q", n, text, prefix)
		}
		if got := len([]rune(strings.TrimPrefix(text, prefix))); got != openDecisionRunes {
			t.Errorf("%d runes: notice has %d, want %d", n, got, openDecisionRunes)
		}
	}
}

// TestUserNotifyLineAtLimit: the notification body keeps a 200-rune question
// whole and cuts a 201-rune one to 200.
func TestUserNotifyLineAtLimit(t *testing.T) {
	u := &fakeUserNotifier{}
	useUserNotifier(t, u, &noticeSender{})
	repo := t.TempDir()
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for _, n := range []int{openDecisionRunes, openDecisionRunes + 1} {
		id, err := l.AddOpenDecision(strings.Repeat("b", n), "")
		if err != nil {
			t.Fatalf("%d runes: AddOpenDecision: %v", n, err)
		}
		New(Opts{}).notifyUserOfDecision(repo, l, id, strings.Repeat("b", n))
		call := u.calls[len(u.calls)-1]
		want := strings.Repeat("b", openDecisionRunes) + fmt.Sprintf(" (answer: anjir2 decision answer D-%d \"<answer>\")", id)
		if call.body != want {
			t.Errorf("%d runes: body = %q, want 200 runes and the answer hint", n, call.body)
		}
	}
}

// TestHandoffRuleMarkerShownAt80: an 80-rune marker is shown whole and an
// 81-rune one is cut to 80.
func TestHandoffRuleMarkerShownAt80(t *testing.T) {
	full := "RULES: " + strings.Repeat("x", 80-len("RULES: "))
	err := handoffRuleMarker(full)
	if err == nil {
		t.Fatal("an 80-rune marker was not refused")
	}
	if !strings.Contains(err.Error(), fmt.Sprintf("%q", full)) {
		t.Fatalf("error = %q, want the whole 80-rune line", err)
	}

	long := "RULES: " + strings.Repeat("x", 81-len("RULES: "))
	err = handoffRuleMarker(long)
	if err == nil {
		t.Fatal("an 81-rune marker was not refused")
	}
	if !strings.Contains(err.Error(), fmt.Sprintf("%q", full)) {
		t.Fatalf("error = %q, want the line cut to 80 runes", err)
	}
	if strings.Contains(err.Error(), strings.Repeat("x", 81-len("RULES: "))) {
		t.Fatalf("error = %q, want no 81-rune line", err)
	}
}

// TestHarnessVersionAtMaxRunes: an 80-rune version is kept whole and an
// 81-rune one is cut to 80.
func TestHarnessVersionAtMaxRunes(t *testing.T) {
	h := harness.Harness{Name: "x", Cmd: "x", VersionArgs: []string{"--version"}}
	for _, n := range []int{maxVersionRunes, maxVersionRunes + 1} {
		line := strings.Repeat("v", n)
		run := func(context.Context, string, ...string) (string, error) {
			return line + "\n", nil
		}
		got := harnessVersion(context.Background(), h, run)
		if want := strings.Repeat("v", maxVersionRunes); got != want {
			t.Errorf("%d runes: version = %q, want %d runes", n, got, maxVersionRunes)
		}
	}
}

// TestActorLaneNoWorkstations: an actor without workstations falls back to
// the seat lane's harness, and with workstations the first one is used.
func TestActorLaneNoWorkstations(t *testing.T) {
	p := config.Project{
		Seats:  map[string]config.SeatOverride{"code-writer": {Actor: "A", Harness: "seat-harness"}},
		Actors: []config.Actor{{Name: "A", Model: "am"}},
	}
	value := func([]string) string { return "" }
	got := actorLane("code-writer", value, p, flow.Lane{Harness: "fallback"})
	if got.Harness != "seat-harness" || got.Model != "am" {
		t.Fatalf("lane = %+v, want the seat harness and the actor model", got)
	}

	p.Actors[0].Workstations = []string{"pi", "claude"}
	got = actorLane("code-writer", value, p, flow.Lane{Harness: "fallback"})
	if got.Harness != "pi" {
		t.Fatalf("lane = %+v, want the actor's first workstation pi", got)
	}
}

// TestRepoLogPathRelativeAndInside: a relative repository gives the same log
// path as its absolute form, a log inside the repository is refused, and a
// repository outside is accepted.
func TestRepoLogPathRelativeAndInside(t *testing.T) {
	t.Run("relative equals absolute", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "repo"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Chdir(root)
		abs, err := filepath.Abs("repo")
		if err != nil {
			t.Fatal(err)
		}
		fromRel, err := repoLogPath("repo", "watchdog")
		if err != nil {
			t.Fatalf("repoLogPath with a relative repo: %v", err)
		}
		fromAbs, err := repoLogPath(abs, "watchdog")
		if err != nil {
			t.Fatalf("repoLogPath with the absolute repo: %v", err)
		}
		if fromRel != fromAbs {
			t.Fatalf("relative log = %q, absolute log = %q; want one path", fromRel, fromAbs)
		}
	})

	t.Run("inside refused", func(t *testing.T) {
		repo := t.TempDir()
		home := filepath.Join(repo, "home")
		if err := os.MkdirAll(home, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("HOME", home)
		_, err := repoLogPath(repo, "watchdog")
		if err == nil || !strings.Contains(err.Error(), "inside the repository") {
			t.Fatalf("repoLogPath = %v, want the inside-the-repository refusal", err)
		}
	})

	t.Run("outside accepted", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		repo := t.TempDir()
		log, err := repoLogPath(repo, "watchdog")
		if err != nil {
			t.Fatalf("repoLogPath outside: %v", err)
		}
		if rel, err := filepath.Rel(repo, log); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Fatalf("log = %q is inside the repository %q", log, repo)
		}
	})
}

// flushPanes answers the architect pane's session so a socket send is native,
// and records whether any call on that pane saw a done context.
type flushPanes struct {
	*archHerdr
	session     string
	done        bool
	archPointer string
}

func (r *flushPanes) Run(ctx context.Context, args ...string) (string, error) {
	if len(args) >= 3 && args[0] == "pane" && args[1] == "get" && args[2] == "arch:pane" {
		if ctx.Err() != nil {
			r.done = true
		}
		return `{"result":{"pane":{"pane_id":"arch:pane","cwd":"` + r.repo + `","agent":"claude","agent_session":{"kind":"id","value":"` + r.session + `"}}}}`, nil
	}
	if len(args) >= 4 && args[0] == "agent" && args[1] == "prompt" && args[2] == "arch:pane" && strings.Contains(args[3], "anjir2: message, read") {
		r.archPointer = args[3]
	}
	return r.archHerdr.Run(ctx, args...)
}

// TestRunFinalFlushSendsDirect: the final flush reaches the architect's
// socket, writes no inbox file and sees a live context.
func TestRunFinalFlushSendsDirect(t *testing.T) {
	old := architectFeedInterval
	architectFeedInterval = time.Hour
	defer func() { architectFeedInterval = old }()

	repo := archRepo(t)
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	sock, received := listenFake(t)
	f := &archHerdr{repo: repo}
	r := &flushPanes{archHerdr: f, session: "sess-x"}

	l := mustLedger(t, repo)
	for key, value := range map[string]string{
		architectPaneKey:           "arch:pane",
		"architect.socket":         sock,
		"architect.socket-pane":    "arch:pane",
		"architect.socket-session": "sess-x",
		"architect.summary.after":  "0",
	} {
		if err := l.SetSetting(key, value); err != nil {
			t.Fatal(err)
		}
	}

	var stderr bytes.Buffer
	a := New(Opts{Herdr: r, HerdrBin: "/nonexistent/anjir2-tests-must-not-run-herdr", Stderr: &stderr, NoBoard: true, NoWatchdog: true})
	if err := a.Set(repo, "worker.harness", "pi"); err != nil {
		t.Fatal(err)
	}
	if err := a.Set(repo, "worker.model", "test/model"); err != nil {
		t.Fatal(err)
	}
	f.onRun = archWorker(t, a, repo, nil)
	if _, err := a.Run(context.Background(), repo, flow.Request{Title: "Wired", Prompt: "work"}); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if r.done {
		t.Error("the final flush saw a done context")
	}
	if got := received(); !strings.Contains(got, "T-1 Wired | tier") {
		t.Fatalf("socket got %q, want the final flush's summary", got)
	}
	if files := inboxFiles(t, repo, "architect"); len(files) != 0 {
		t.Fatalf("inbox files = %v, want none: the flush was held", files)
	}
	if r.archPointer != "" {
		t.Fatalf("a pointer line was typed into the architect pane: %q", r.archPointer)
	}
}
