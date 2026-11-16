package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// fakePush records the push call and answers with the result and error given.
type fakePush struct {
	calls []int64
	free  int // calls of the no-approval push
	res   app.PushResult
	err   error
	rows  []ledger.Push
	lists int
}

func (f *fakePush) deps() pushDeps {
	return pushDeps{
		repo:   func() (string, error) { return "/fake/repo", nil },
		lsRepo: func() (string, error) { return "/fake/repo", nil },
		push: func(repo string, approval int64) (app.PushResult, error) {
			f.calls = append(f.calls, approval)
			return f.res, f.err
		},
		pushFree: func(repo string) (app.PushResult, error) {
			f.free++
			return f.res, f.err
		},
		list: func(repo string) ([]ledger.Push, error) {
			f.lists++
			return f.rows, f.err
		},
	}
}

func TestPushPrintsOneLine(t *testing.T) {
	f := &fakePush{res: app.PushResult{SHA: "0123456789abcdef0123456789abcdef01234567", Remote: "origin", Branch: "main", Approval: 7}}
	var out bytes.Buffer
	if err := runPush([]string{"--approval", "D-7"}, &out, f.deps()); err != nil {
		t.Fatal(err)
	}
	if want := "pushed 0123456 to origin/main (approval D-7)\n"; out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
	if len(f.calls) != 1 || f.calls[0] != 7 {
		t.Errorf("calls = %v, want one call for 7", f.calls)
	}
}

func TestPushBadCommandLine(t *testing.T) {
	for _, args := range [][]string{{"D-7"}, {"--approval"}, {"--approval", "7"}, {"--approval", "D-0"}, {"--approval", "D-1", "extra"},
		{"--force"}, {"--force-with-lease"}, {"--tags"}, {"--remote", "x"}, {"--branch", "main"}, {"--approval", "D-1", "--force"}, {"ls", "--force"}, {"ls", "x"}} {
		f := &fakePush{}
		err := runPush(args, &bytes.Buffer{}, f.deps())
		if err == nil || len(f.calls) != 0 || f.free != 0 {
			t.Errorf("args %v: error = %v, calls = %v, free = %d; want an error and no push", args, err, f.calls, f.free)
		}
	}
	err := runPush([]string{"--force"}, &bytes.Buffer{}, (&fakePush{}).deps())
	if err == nil || !strings.Contains(err.Error(), "usage: anjir2 push [--approval D-n]") {
		t.Errorf("unknown flag: error = %v, want the usage line", err)
	}
}

func TestPushWithoutApproval(t *testing.T) {
	f := &fakePush{res: app.PushResult{SHA: "0123456789abcdef0123456789abcdef01234567", Remote: "origin", Branch: "main"}}
	var out bytes.Buffer
	if err := runPush(nil, &out, f.deps()); err != nil {
		t.Fatal(err)
	}
	if want := "pushed 0123456 to origin/main (no approval needed, D-40)\n"; out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
	if f.free != 1 || len(f.calls) != 0 {
		t.Errorf("free = %d, approved calls = %v; want one free call", f.free, f.calls)
	}
}

func TestPushLs(t *testing.T) {
	at := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	sha := "0123456789abcdef0123456789abcdef01234567"
	f := &fakePush{rows: []ledger.Push{
		{ID: 1, Time: at, Approval: 7, SHA: sha, Remote: "origin", Branch: "main", State: "ok"},
		{ID: 2, Time: at, SHA: sha, Remote: "origin", Branch: "main", State: "failed", Error: "rejected\nnon-fast-forward"},
	}}
	var out bytes.Buffer
	if err := runPush([]string{"ls"}, &out, f.deps()); err != nil {
		t.Fatal(err)
	}
	want := "1  2026-11-13T10:00:00Z  D-7  0123456  origin/main  ok\n2  2026-11-13T10:00:00Z  -  0123456  origin/main  failed  rejected non-fast-forward\n"
	if out.String() != want {
		t.Errorf("table = %q, want %q", out.String(), want)
	}
	out.Reset()
	if err := runPush([]string{"ls", "--json"}, &out, f.deps()); err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || len(got) != 2 {
		t.Fatalf("json = %q, %v", out.String(), err)
	}
	if got[0]["approval"] != float64(7) || got[1]["approval"] != nil || got[0]["sha"] != sha || got[1]["state"] != "failed" || got[1]["error"] != "rejected\nnon-fast-forward" || got[0]["time"] != "2026-11-13T10:00:00Z" {
		t.Errorf("json rows = %v", got)
	}
	if !strings.Contains(out.String(), "\n  ") || f.free != 0 || len(f.calls) != 0 {
		t.Errorf("json not indented or ls pushed: %q", out.String())
	}

	empty := &fakePush{}
	out.Reset()
	if err := runPush([]string{"ls"}, &out, empty.deps()); err != nil || out.String() != "no pushes recorded\n" {
		t.Errorf("empty = %q, %v", out.String(), err)
	}
	out.Reset()
	if err := runPush([]string{"ls", "--json"}, &out, empty.deps()); err != nil || strings.TrimSpace(out.String()) != "[]" {
		t.Errorf("empty json = %q, %v", out.String(), err)
	}
}

func TestPushErrorIsReturned(t *testing.T) {
	f := &fakePush{err: errors.New("push: nope")}
	var out bytes.Buffer
	if err := runPush([]string{"--approval=D-2"}, &out, f.deps()); err == nil || out.Len() != 0 {
		t.Errorf("error = %v, output = %q; want the error and no output", err, out.String())
	}
}

func TestUsageMentionsPush(t *testing.T) {
	if !strings.Contains(usage, "push [--approval D-n]") || !strings.Contains(usage, "push ls [--json]") || !strings.Contains(usage, "D-40") {
		t.Errorf("usage lacks the push command:\n%s", usage)
	}
}

// TestPushRepoKeepsLinkedWorktree: from a linked worktree pushRepo answers that
// worktree, not the main one, so the app can refuse it.
func TestPushRepoKeepsLinkedWorktree(t *testing.T) {
	root := t.TempDir()
	main := filepath.Join(root, "main")
	linked := filepath.Join(root, "linked")
	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.MkdirAll(main, 0o755); err != nil {
		t.Fatal(err)
	}
	run(main, "init", "-b", "main")
	run(main, "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "--allow-empty", "-m", "x")
	run(main, "worktree", "add", "-b", "side", linked)
	t.Chdir(linked)
	got, err := pushRepo()
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(linked)
	if g, _ := filepath.EvalSymlinks(got); g != want {
		t.Errorf("pushRepo = %q, want the linked worktree %q", got, want)
	}
}

// TestPushLsMissingLedger: with the real app in a repository that has no
// ledger, `push ls` prints "no pushes recorded" (JSON []), succeeds and creates
// no file.
func TestPushLsMissingLedger(t *testing.T) {
	repo := t.TempDir()
	a := app.New(app.Opts{})
	d := pushDeps{lsRepo: func() (string, error) { return repo, nil }, list: a.Pushes}
	for args, want := range map[string]string{"ls": "no pushes recorded\n", "ls --json": "[]\n"} {
		var out bytes.Buffer
		if err := runPush(strings.Fields(args), &out, d); err != nil || out.String() != want {
			t.Errorf("%q: error = %v, output = %q; want %q", args, err, out.String(), want)
		}
	}
	if entries, _ := os.ReadDir(repo); len(entries) != 0 {
		t.Errorf("push ls created %d entries in the repo", len(entries))
	}
}

// TestPushLsFromLinkedWorktree: run from a linked worktree, `push ls` lists the
// pushes of the main repository's ledger, through the real command wiring.
func TestPushLsFromLinkedWorktree(t *testing.T) {
	root := t.TempDir()
	main := filepath.Join(root, "main")
	linked := filepath.Join(root, "linked")
	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.MkdirAll(main, 0o755); err != nil {
		t.Fatal(err)
	}
	run(main, "init", "-b", "main")
	run(main, "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "--allow-empty", "-m", "x")
	run(main, "worktree", "add", "-b", "side", linked)
	if err := os.MkdirAll(filepath.Join(main, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	l, err := ledger.Open(filepath.Join(main, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.RecordPush("0123456789abcdef0123456789abcdef01234567", "origin", "main"); err != nil {
		l.Close()
		t.Fatal(err)
	}
	l.Close()
	t.Chdir(linked)
	var out bytes.Buffer
	if err := runPush([]string{"ls"}, &out, realPushDeps()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "0123456") {
		t.Errorf("push ls from the linked worktree = %q, want the main ledger's push", out.String())
	}
}
