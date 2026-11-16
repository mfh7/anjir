package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestRunWaitRecordsAndConfirms(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	var gotTask, gotText string
	rec := func(repo, task, text string) (string, error) {
		gotTask, gotText = task, text
		return "recorded: waiting for " + task, nil
	}
	noUntil := func(string, string, string) (string, error) { t.Fatal("wait-until recorded"); return "", nil }
	var out bytes.Buffer
	err := runWait([]string{"T-4", "review", "it"}, &out, func() (string, error) { return "/repo", nil }, rec, noUntil)
	if err != nil || gotTask != "T-4" || gotText != "review it" || out.String() != "recorded: waiting for T-4\n" {
		t.Errorf("err %v task %q text %q out %q", err, gotTask, gotText, out.String())
	}
}

func TestRunWaitRefusesBadCommandLines(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	rec := func(string, string, string) (string, error) { t.Fatal("recorded"); return "", nil }
	noUntil := func(string, string, string) (string, error) { t.Fatal("wait-until recorded"); return "", nil }
	repo := func() (string, error) { return "/repo", nil }
	for _, args := range [][]string{nil, {"T-4"}, {"T-4", "  "}, {"x", "text"}} {
		var out bytes.Buffer
		if err := runWait(args, &out, repo, rec, noUntil); err == nil || !strings.HasPrefix(err.Error(), "usage: anjir2 wait") {
			t.Errorf("%q: err %v", args, err)
		}
	}
	err := runWait([]string{"T-4", "x"}, &bytes.Buffer{}, repo, func(string, string, string) (string, error) { return "", errors.New("T-4 is done, not open") }, noUntil)
	if err == nil || !strings.Contains(err.Error(), "not open") {
		t.Errorf("err %v", err)
	}
}

func TestRunWaitUntilForm(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	var gotHHMM, gotText string
	until := func(repo, hhmm, text string) (string, error) {
		gotHHMM, gotText = hhmm, text
		return "recorded: waiting until " + hhmm + ": " + text, nil
	}
	noRecord := func(string, string, string) (string, error) { t.Fatal("task form recorded"); return "", nil }
	repo := func() (string, error) { return "/repo", nil }

	var out bytes.Buffer
	err := runWait([]string{"--until", "14:00", "waiting", "for", "reset"}, &out, repo, noRecord, until)
	if err != nil || gotHHMM != "14:00" || gotText != "waiting for reset" || out.String() != "recorded: waiting until 14:00: waiting for reset\n" {
		t.Errorf("err %v hhmm %q text %q out %q", err, gotHHMM, gotText, out.String())
	}

	for _, args := range [][]string{{"--until"}, {"--until", "14:00"}, {"--until", "14:00", "  "}} {
		called := false
		badUntil := func(string, string, string) (string, error) { called = true; return "", nil }
		badRecord := func(string, string, string) (string, error) { called = true; return "", nil }
		if err := runWait(args, &bytes.Buffer{}, repo, badRecord, badUntil); err == nil || !strings.HasPrefix(err.Error(), "usage: anjir2 wait") {
			t.Errorf("%q: err %v", args, err)
		}
		if called {
			t.Errorf("%q: a record was called", args)
		}
	}
}
