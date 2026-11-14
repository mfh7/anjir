package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestDecisionOpenAddAnswerLs: an open question is listed as OPEN, ls --open
// lists only open ones, answering closes it, and the answered row keeps its
// place.
func TestDecisionOpenAddAnswerLs(t *testing.T) {
	d := realDecisionDeps(t.TempDir())
	if out, err := runDecisionWith(t, d, "add", "Settled?", "yes", "--by", "user"); err != nil || out != "recorded decision D-1\n" {
		t.Fatalf("add = %q, %v", out, err)
	}
	if out, err := runDecisionWith(t, d, "add", "Which port?", "--open", "--why", "for serve"); err != nil || out != "recorded open decision D-2\n" {
		t.Fatalf("add --open = %q, %v", out, err)
	}

	out, err := runDecisionWith(t, d, "ls", "--open")
	if err != nil || !strings.Contains(out, "D-2") || strings.Contains(out, "D-1") || !strings.Contains(out, "  OPEN\n") {
		t.Fatalf("ls --open = %q, %v", out, err)
	}
	all, err := runDecisionWith(t, d, "ls")
	if err != nil || !strings.Contains(all, "D-1") || !strings.Contains(all, "D-2") || !strings.Contains(all, "  OPEN\n") {
		t.Fatalf("ls = %q, %v", all, err)
	}
	js, err := runDecisionWith(t, d, "ls", "--json")
	var rows []decisionJSON
	if err != nil || json.Unmarshal([]byte(js), &rows) != nil || len(rows) != 2 || rows[0].Open || !rows[1].Open {
		t.Fatalf("ls --json = %q, %v", js, err)
	}

	if out, err := runDecisionWith(t, d, "answer", "D-2", "8787", "--by", "user"); err != nil || out != "answered decision D-2\n" {
		t.Fatalf("answer = %q, %v", out, err)
	}
	if out, err := runDecisionWith(t, d, "ls", "--open"); err != nil || out != "no open decisions\n" {
		t.Fatalf("ls --open after answer = %q, %v", out, err)
	}
	all, _ = runDecisionWith(t, d, "ls")
	if strings.Contains(all, "OPEN") || !strings.Contains(all, "8787") {
		t.Errorf("ls after answer = %q", all)
	}
}

// TestDecisionAnswerErrors: a missing or answered decision is an error and the
// stored answer stays.
func TestDecisionAnswerErrors(t *testing.T) {
	d := realDecisionDeps(t.TempDir())
	runDecisionWith(t, d, "add", "Q?", "--open")
	if _, err := runDecisionWith(t, d, "answer", "D-9", "x", "--by", "user"); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("missing id error = %v", err)
	}
	if _, err := runDecisionWith(t, d, "answer", "D-1", "first", "--by", "user"); err != nil {
		t.Fatal(err)
	}
	if _, err := runDecisionWith(t, d, "answer", "D-1", "second", "--by", "architect"); err == nil || !strings.Contains(err.Error(), "already answered") {
		t.Errorf("second answer error = %v", err)
	}
	all, _ := runDecisionWith(t, d, "ls")
	if !strings.Contains(all, "first") || strings.Contains(all, "second") {
		t.Errorf("answer changed: %q", all)
	}
}

// TestDecisionOpenUsage: --open takes one positional and no --by; answer needs
// D-n, an answer and --by.
func TestDecisionOpenUsage(t *testing.T) {
	d := realDecisionDeps(t.TempDir())
	for _, args := range [][]string{
		{"add", "Q?", "A", "--open"},
		{"add", "--open"},
		{"add", "Q?", "--open", "--by", "user"},
		{"answer", "D-1", "a"},
		{"answer", "D-1", "--by", "user"},
		{"answer", "3", "a", "--by", "user"},
		{"answer", "D-1", "a", "--by", "nobody"},
		{"ls", "extra"},
	} {
		if _, err := runDecisionWith(t, d, args...); err == nil {
			t.Errorf("%v: no error", args)
		}
	}
}
