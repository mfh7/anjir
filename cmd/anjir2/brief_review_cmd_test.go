package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// selfBrief writes a clean brief whose launch line cats the brief's own path,
// with extra appended to that line, and returns the path and the text.
func selfBrief(t *testing.T, extra string) (string, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "brief.md")
	text := briefQuestions + "## Pins\n\n- \"package a\"\n\n```\n" +
		`anjir2 run "$(cat ` + filepath.ToSlash(path) + `)" --scope a.go --decision D-749` + extra + "\n```\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path, text
}

func TestBriefReviewArgs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "brief.md")
	words := []string{"$(cat " + filepath.ToSlash(path) + ")", "--detach", "--scope", "a.go", "--decision", "D-1", "--brief-fixed", "T-2",
		"--quota-ok", "D-3", "--size-ok", "D-4", "--rounds-ok", "D-5", "--no-brief-round", "--harness", "pi", "--no-board"}
	got, err := briefReviewArgs(words, path, "the brief")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--decision=D-1", "--harness=pi", "--scope=a.go",
		"--brief-only", "--no-board", "--no-watchdog", "--no-notify", "--", "the brief"}
	if !slices.Equal(got, want) {
		t.Fatalf("args = %q, want %q", got, want)
	}
	r, err := parseRunArgs(got, nil)
	if err != nil {
		t.Fatalf("the review args do not parse as run's: %v", err)
	}
	if !*r.f.briefOnly || *r.f.detach || r.task != "the brief" {
		t.Fatalf("parsed brief-only=%v detach=%v task=%q", *r.f.briefOnly, *r.f.detach, r.task)
	}
	y := filepath.Join(t.TempDir(), "y.md")
	for _, task := range []string{"$(cat " + filepath.ToSlash(y) + ")", "$(cat x)", "work"} {
		if _, err := briefReviewArgs([]string{task, "--scope", "a.go"}, path, "b"); err == nil || !strings.Contains(err.Error(), "is not $(cat "+path+")") {
			t.Errorf("task %q: err = %v, want the mismatch", task, err)
		}
	}
}

// TestBriefReviewArgsDropMerge: the review's brief-only run leaves out
// --merge: the flow refuses a merge with --brief-only, and the merge belongs to
// the real launch only.
func TestBriefReviewArgsDropMerge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "brief.md")
	words := []string{"$(cat " + filepath.ToSlash(path) + ")", "--scope", "a.go", "--merge", "feature", "--harness", "pi"}
	got, err := briefReviewArgs(words, path, "the brief")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--harness=pi", "--scope=a.go",
		"--brief-only", "--no-board", "--no-watchdog", "--no-notify", "--", "the brief"}
	if !slices.Equal(got, want) {
		t.Fatalf("args = %q, want %q", got, want)
	}
	for _, arg := range got {
		if strings.HasPrefix(arg, "--merge") {
			t.Errorf("review args %q carry %q", got, arg)
		}
	}
}

// fakeReview replaces the review run: it records the args, writes the given
// verdict and status for a new task in the repository's ledger and returns its
// ID, or returns runErr with no task when verdict is "-". It stores no pass.
func fakeReview(t *testing.T, repo, verdict, status string, runErr error) *[]string {
	t.Helper()
	return fakeReviewPass(t, repo, verdict, status, runErr, false)
}

// fakeReviewPass is fakeReview that, with store, also stores the task's
// request and its pass, as a passing brief-only round does.
func fakeReviewPass(t *testing.T, repo, verdict, status string, runErr error, store bool) *[]string {
	t.Helper()
	var got []string
	old := briefReviewRun
	t.Cleanup(func() { briefReviewRun = old })
	briefReviewRun = func(_ context.Context, args []string) (string, error) {
		got = args
		if verdict == "-" {
			return "", runErr
		}
		l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		id, err := l.NewTask("review", "one-shot", "")
		if err != nil {
			t.Fatal(err)
		}
		if verdict != "" {
			if err := l.AddEvent(id, "verdict", verdict); err != nil {
				t.Fatal(err)
			}
		}
		if status != "" {
			if err := l.SetStatus(id, status); err != nil {
				t.Fatal(err)
			}
		}
		if store {
			r := flow.Request{Prompt: args[len(args)-1], Scope: []string{"a.go"}}
			raw, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			if err := l.SetTaskRequest(id, string(raw), ""); err != nil {
				t.Fatal(err)
			}
			if err := l.SetSetting(flow.BriefPassedKey(r.Prompt, r.Scope), id); err != nil {
				t.Fatal(err)
			}
		}
		return id, runErr
	}
	return &got
}

func TestBriefCheckReview(t *testing.T) {
	joined := errors.New("set status stopped: busy\ntask T-1 stopped: no cancel path")
	for _, tc := range []struct {
		name, verdict, status string
		runErr                error
		code                  int
		want                  string
	}{
		{"ok", "brief: OK", "closed", nil, 0, "ok    review: OK (T-1, closed; the pass is not stored; the launch runs its own brief round)"},
		{"ok closed, tree left", "brief: OK", "closed", errors.New("task T-1 closed, worktree /w not removed: busy"), 0,
			"ok    review: OK (T-1, closed: task T-1 closed, worktree /w not removed: busy; the pass is not stored; the launch runs its own brief round)"},
		{"ok not closed", "brief: OK", "stopped", errors.New("record the brief-only close: busy"), 0,
			`warn  review: OK, but T-1 is stopped, not closed (record the brief-only close: busy); close it with anjir2 close T-1 "<reason>"`},
		{"blocking", "brief: blocking: no cancel path", "stopped", errors.New("brief gaps"), 1,
			"FAIL  review: blocking: no cancel path (T-1 stopped: fix the brief, then launch it with --brief-fixed T-1)"},
		{"blocking, not stopped", "brief: blocking: no cancel path", "review", joined, 1,
			"FAIL  review: blocking: no cancel path (T-1 is review, not stopped: set status stopped: busy; task T-1 stopped: no cancel path; --brief-fixed needs a stopped task: fix the brief and launch it without --brief-fixed)"},
		{"skipped", "brief: skipped, no reviewer on another model", "closed", nil, 0, "warn  review: skipped, no reviewer on another model (T-1)"},
		{"not run", "-", "", errors.New("quota: every lane is under its ask line"), 0, "warn  review: not run: quota: every lane is under its ask line"},
		{"no verdict", "", "stopped", errors.New("add worktree: busy"), 0,
			`warn  review: no verdict (T-1 stopped: add worktree: busy; close it with anjir2 close T-1 "<reason>")`},
		{"no verdict, close refused", "", "working", joined, 0,
			"warn  review: no verdict (T-1 working: set status stopped: busy; task T-1 stopped: no cancel path; anjir2 close refuses a task that is working)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := briefRepo(t)
			path, text := selfBrief(t, "")
			args := fakeReview(t, repo, tc.verdict, tc.status, tc.runErr)
			code, out, errOut := executeBoth(t, "brief", "check", "--review", path)
			if code != tc.code {
				t.Fatalf("exit code = %d, want %d\nstdout:\n%s\nstderr:\n%s", code, tc.code, out, errOut)
			}
			if !strings.Contains(out, tc.want+"\n") {
				t.Errorf("stdout lacks %q:\n%s", tc.want, out)
			}
			if a := *args; len(a) < 2 || a[len(a)-1] != text || !slices.Contains(a, "--brief-only") {
				t.Errorf("review args = %q, want --brief-only and the brief's text as the task", a)
			}
		})
	}
}

// TestBriefCheckReviewPassStored: the OK line says a launch skips its brief
// round only when the pass row names the task; a pass whose save failed leaves
// the stored request without that row.
func TestBriefCheckReviewPassStored(t *testing.T) {
	for _, tc := range []struct {
		name string
		lost bool
		want string
	}{
		{"stored", false, "ok    review: OK (T-1, closed; a launch of the same brief skips its own brief round)\n"},
		{"save failed", true, "ok    review: OK (T-1, closed; the pass is not stored; the launch runs its own brief round)\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := briefRepo(t)
			path, _ := selfBrief(t, "")
			fakeReviewPass(t, repo, "brief: OK", "closed", nil, true)
			if tc.lost {
				run := briefReviewRun
				briefReviewRun = func(ctx context.Context, args []string) (string, error) {
					id, err := run(ctx, args)
					l, lerr := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
					if lerr != nil {
						t.Fatal(lerr)
					}
					defer l.Close()
					if lerr := l.SetSetting(flow.BriefPassedKey(args[len(args)-1], []string{"a.go"}), ""); lerr != nil {
						t.Fatal(lerr)
					}
					return id, err
				}
			}
			code, out, errOut := executeBoth(t, "brief", "check", "--review", path)
			if code != 0 || !strings.Contains(out, tc.want) {
				t.Fatalf("exit %d, stdout lacks %q:\n%s\nstderr:\n%s", code, tc.want, out, errOut)
			}
		})
	}
}

func TestBriefCheckReviewSkips(t *testing.T) {
	t.Run("finding", func(t *testing.T) {
		repo := briefRepo(t)
		args := fakeReview(t, repo, "brief: OK", "closed", nil)
		path := writeBrief(t, briefQuestions)
		code, out, _ := executeBoth(t, "brief", "check", "--review", path)
		if code != 1 || !strings.Contains(out, "skip  review: not run, the brief has findings\n") {
			t.Fatalf("exit %d, stdout:\n%s", code, out)
		}
		if *args != nil {
			t.Fatalf("review ran with %q", *args)
		}
	})
	t.Run("no --review", func(t *testing.T) {
		repo := briefRepo(t)
		args := fakeReview(t, repo, "brief: OK", "closed", nil)
		path, _ := selfBrief(t, "")
		code, out, _ := executeBoth(t, "brief", "check", path)
		if code != 0 || strings.Contains(out, "review:") {
			t.Fatalf("exit %d, stdout:\n%s", code, out)
		}
		if *args != nil {
			t.Fatalf("review ran with %q", *args)
		}
	})
}

// TestBriefCheckReviewTaskMismatch: a launch line that cats another file runs
// no review; the warning names both.
func TestBriefCheckReviewTaskMismatch(t *testing.T) {
	repo := briefRepo(t)
	args := fakeReview(t, repo, "brief: OK", "closed", nil)
	text := cleanBriefText(t)
	path := writeBrief(t, text)
	code, out, _ := executeBoth(t, "brief", "check", "--review", path)
	want := "warn  review: not run: the launch line's task \"$(cat "
	if code != 0 || !strings.Contains(out, want) || !strings.Contains(out, "is not $(cat "+path+")\n") {
		t.Fatalf("exit %d, stdout:\n%s", code, out)
	}
	if *args != nil {
		t.Fatalf("review ran with %q", *args)
	}
}

// TestBriefCheckReviewCancelled: a review cancelled while it runs prints no
// report and returns the cancel, so execute exits 1.
func TestBriefCheckReviewCancelled(t *testing.T) {
	briefRepo(t)
	path, _ := selfBrief(t, "")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	old := briefReviewRun
	t.Cleanup(func() { briefReviewRun = old })
	briefReviewRun = func(context.Context, []string) (string, error) {
		cancel()
		return "", context.Canceled
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stdout
	os.Stdout = w
	err = cmdBrief(ctx, []string{"check", "--review", path})
	os.Stdout = saved
	w.Close()
	out, _ := io.ReadAll(r)
	var ec exitCodeError
	if !errors.Is(err, context.Canceled) || errors.As(err, &ec) {
		t.Fatalf("err = %v, want the cancel as a plain error (exit 1)", err)
	}
	if len(out) != 0 {
		t.Fatalf("stdout = %q, want no report", out)
	}
}

func TestBriefCheckReportsBriefOnlyWithFixed(t *testing.T) {
	briefRepo(t)
	line := "```\n" + `anjir2 run "$(cat ` + filepath.Join(t.TempDir(), "t.md") + `)" --scope a.go --brief-only --brief-fixed T-1` + "\n```\n"
	path := writeBrief(t, briefQuestions+line)
	code, out, _ := executeBoth(t, "brief", "check", path)
	if code != 1 || !slices.Contains(findingLines(out), briefOnlyWithFixed) {
		t.Fatalf("exit %d, findings %q, want %q", code, findingLines(out), briefOnlyWithFixed)
	}
}

// TestBriefCheckReviewRunsBriefOnly: the review goes through run's own start
// with a brief-only request, the trimmed brief as its prompt, and quiet
// options with no single-use answer.
func TestBriefCheckReviewRunsBriefOnly(t *testing.T) {
	briefRepo(t)
	f := withRunApp(t)
	f.id = ""
	f.err = errors.New("stopped")
	path, text := selfBrief(t, " --quota-ok D-3 --size-ok D-4 --detach")
	code, out, errOut := executeBoth(t, "brief", "check", "--review", path)
	if code != 0 || !strings.Contains(out, "warn  review: not run: stopped\n") {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	if !f.req.BriefOnly || f.req.Prompt != strings.TrimSpace(text) {
		t.Fatalf("request brief-only=%v prompt=%q, want brief-only and the brief", f.req.BriefOnly, f.req.Prompt)
	}
	if !f.opts.NoBoard || !f.opts.NoWatchdog || !f.opts.NoNotify || f.opts.QuotaOK != "" || f.opts.SizeOK != "" {
		t.Fatalf("opts = %+v, want quiet and no single-use answers", f.opts)
	}
}

// TestRunPrintsIDAfterSplit: cmdRun, now a wrapper of startRun, still prints
// the task ID, also on a handled failure.
func TestRunPrintsIDAfterSplit(t *testing.T) {
	f := withRunApp(t)
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	t.Chdir(repo)
	f.id, f.err = "T-7", errors.New("stopped")
	_, out, _ := executeBoth(t, "run", "build it")
	if out != "T-7\n" {
		t.Fatalf("stdout = %q, want the ID line", out)
	}
}

// TestBriefReviewArgsDropHold: the review's brief-only run leaves out --hold.
func TestBriefReviewArgsDropHold(t *testing.T) {
	path := filepath.Join(t.TempDir(), "brief.md")
	got, err := briefReviewArgs([]string{"$(cat " + filepath.ToSlash(path) + ")", "--scope", "a.go", "--hold", "--harness", "pi"}, path, "the brief")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--harness=pi", "--scope=a.go", "--brief-only", "--no-board", "--no-watchdog", "--no-notify", "--", "the brief"}
	if !slices.Equal(got, want) {
		t.Fatalf("args = %q, want %q", got, want)
	}
	for _, arg := range got {
		if strings.HasPrefix(arg, "--hold") {
			t.Errorf("review args %q carry %q", got, arg)
		}
	}
	r, err := parseRunArgs(got, nil)
	if err != nil || !*r.f.briefOnly || *r.f.hold {
		t.Fatalf("parsed %+v, err %v; want briefOnly true and hold false", r.f, err)
	}
}
