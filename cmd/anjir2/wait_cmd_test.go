package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

func noHold(t *testing.T) holdFunc {
	return func(context.Context, string, string, string, string, func(string)) (string, error) {
		t.Fatal("hold run")
		return "", nil
	}
}

func TestRunWaitRecordsAndConfirms(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	var gotTask, gotText string
	rec := func(repo, task, text string) (string, error) {
		gotTask, gotText = task, text
		return "recorded: waiting for " + task, nil
	}
	noUntil := func(string, string, string) (string, error) { t.Fatal("wait-until recorded"); return "", nil }
	var out bytes.Buffer
	err := runWait(context.Background(), []string{"T-4", "review", "it"}, &out, func() (string, error) { return "/repo", nil }, rec, noUntil, noHold(t))
	if err != nil || gotTask != "T-4" || gotText != "review it" || out.String() != "recorded: waiting for T-4\n" {
		t.Errorf("err %v task %q text %q out %q", err, gotTask, gotText, out.String())
	}
}

func TestRunWaitRefusesBadCommandLines(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	rec := func(string, string, string) (string, error) { t.Fatal("recorded"); return "", nil }
	noUntil := func(string, string, string) (string, error) { t.Fatal("wait-until recorded"); return "", nil }
	repo := func() (string, error) { return "/repo", nil }
	for _, args := range [][]string{nil, {"T-4"}, {"T-4", "  "}, {"x", "text"}} {
		var out bytes.Buffer
		if err := runWait(context.Background(), args, &out, repo, rec, noUntil, noHold(t)); err == nil || !strings.HasPrefix(err.Error(), "usage: anjir2 wait") {
			t.Errorf("%q: err %v", args, err)
		}
	}
	err := runWait(context.Background(), []string{"T-4", "x"}, &bytes.Buffer{}, repo, func(string, string, string) (string, error) { return "", errors.New("T-4 is done, not open") }, noUntil, noHold(t))
	if err == nil || !strings.Contains(err.Error(), "not open") {
		t.Errorf("err %v", err)
	}
}

func TestRunWaitUntilForm(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	var gotHHMM, gotText string
	until := func(repo, hhmm, text string) (string, error) {
		gotHHMM, gotText = hhmm, text
		return "recorded: waiting until " + hhmm + ": " + text, nil
	}
	noRecord := func(string, string, string) (string, error) { t.Fatal("task form recorded"); return "", nil }
	repo := func() (string, error) { return "/repo", nil }

	var out bytes.Buffer
	err := runWait(context.Background(), []string{"--until", "14:00", "waiting", "for", "reset"}, &out, repo, noRecord, until, noHold(t))
	if err != nil || gotHHMM != "14:00" || gotText != "waiting for reset" || out.String() != "recorded: waiting until 14:00: waiting for reset\n" {
		t.Errorf("err %v hhmm %q text %q out %q", err, gotHHMM, gotText, out.String())
	}

	for _, args := range [][]string{{"--until"}, {"--until", "14:00"}, {"--until", "14:00", "  "}} {
		called := false
		badUntil := func(string, string, string) (string, error) { called = true; return "", nil }
		badRecord := func(string, string, string) (string, error) { called = true; return "", nil }
		if err := runWait(context.Background(), args, &bytes.Buffer{}, repo, badRecord, badUntil, noHold(t)); err == nil || !strings.HasPrefix(err.Error(), "usage: anjir2 wait") {
			t.Errorf("%q: err %v", args, err)
		}
		if called {
			t.Errorf("%q: a record was called", args)
		}
	}
}

func TestRunWaitHoldForms(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	noRecord := func(string, string, string) (string, error) { t.Fatal("record called"); return "", nil }
	noUntil := func(string, string, string) (string, error) { t.Fatal("until called"); return "", nil }
	for _, c := range []struct {
		args            []string
		kind, arg, text string
	}{
		{[]string{"--hold", "T-4", "review", "it"}, "task", "T-4", "review it"},
		{[]string{"--hold", "--until", "14:00", "wait", "it"}, "until", "14:00", "wait it"},
		{[]string{"--hold", "D-3", "do", "it"}, "decision", "D-3", "do it"},
	} {
		var gotKind, gotArg, gotText string
		hold := func(ctx context.Context, repo, kind, arg, text string, confirm func(string)) (string, error) {
			gotKind, gotArg, gotText = kind, arg, text
			confirm("recorded: hold " + kind)
			return "wait ended: " + kind, nil
		}
		repoCalled := false
		repo := func() (string, error) { repoCalled = true; return "/repo", nil }
		var out bytes.Buffer
		err := runWait(context.Background(), c.args, &out, repo, noRecord, noUntil, hold)
		if err != nil || gotKind != c.kind || gotArg != c.arg || gotText != c.text || !repoCalled {
			t.Errorf("%q: err %v kind %q arg %q text %q repo %v", c.args, err, gotKind, gotArg, gotText, repoCalled)
		}
		want := "recorded: hold " + c.kind + "\nwait ended: " + c.kind + "\n"
		if out.String() != want {
			t.Errorf("%q: out %q, want %q", c.args, out.String(), want)
		}
	}
}

func TestRunWaitHoldParserRefusals(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	for _, args := range [][]string{
		{"--hold"}, {"--hold", "T-4"}, {"--hold", "T-4", "  "},
		{"--hold", "--until", "14:00"}, {"--hold", "--until", "14:00", "  "},
		{"--hold", "nope", "x"}, {"--hold", "D-3"}, {"--hold", "D-x", "x"}, {"T-4", "--hold", "x"},
	} {
		called := false
		mark := func(string, string, string) (string, error) { called = true; return "", nil }
		hold := func(context.Context, string, string, string, string, func(string)) (string, error) {
			called = true
			return "", nil
		}
		repo := func() (string, error) { called = true; return "/repo", nil }
		err := runWait(context.Background(), args, &bytes.Buffer{}, repo, mark, mark, hold)
		if err == nil || !strings.HasPrefix(err.Error(), "usage: anjir2 wait") {
			t.Errorf("%q: err %v", args, err)
		}
		if called {
			t.Errorf("%q: a callback was called", args)
		}
	}
}

func TestRunWaitDecisionNeedsHold(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	called := false
	mark := func(string, string, string) (string, error) { called = true; return "", nil }
	hold := func(context.Context, string, string, string, string, func(string)) (string, error) {
		called = true
		return "", nil
	}
	repo := func() (string, error) { called = true; return "/repo", nil }
	err := runWait(context.Background(), []string{"D-3", "x"}, &bytes.Buffer{}, repo, mark, mark, hold)
	want := `wait: D-n waits on an open decision and needs --hold; run anjir2 wait --hold D-n "<step>"`
	if err == nil || err.Error() != want {
		t.Errorf("err %v, want %q", err, want)
	}
	if called {
		t.Error("a callback was called")
	}
}
