package main

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// decisionDetailsDeps is decisionOptionDeps with the spec way wired the way
// cmdDecision wires it, plus a ledgered temp repository.
func decisionDetailsDeps(dir string) decisionDeps {
	d := decisionOptionDeps(dir)
	a := app.New(app.Opts{Herdr: failingHerdr{}})
	d.addOpenSpec = a.AddOpenDecisionWithSpec
	return d
}

// TestDecisionAddDetailsFlagCombinations pins each --details flag combination
// on the add command: what is recorded, what is refused, and that without
// --details the old four-way switch still runs.
func TestDecisionAddDetailsFlagCombinations(t *testing.T) {
	const (
		question = "Ship? (a) yes, (b) no"
		details  = "(a) yes, ship it\n(b) no, hold it"
		permText = `a permission question needs its yes option: record it with anjir2 decision add "<question>" --open --yes-option a`
	)
	for _, tc := range []struct {
		name string
		args func(repo string) []string
		// wantErr, when not empty, is the exact error text; otherwise the
		// add must succeed and wantOut is the whole printed output.
		wantErr string
		wantOut string
		want    string // recorded question, when the add succeeds
		details string
		yes     string
		task    string
	}{
		{
			name:    "open with details",
			args:    func(string) []string { return []string{"add", question, "--open", "--details", details} },
			wantOut: "recorded open decision D-1\n",
			want:    question,
			details: details,
		},
		{
			name: "open with details and yes-option",
			args: func(string) []string {
				return []string{"add", question, "--open", "--details", details, "--yes-option", "a"}
			},
			wantOut: "recorded open decision D-1\n",
			want:    question,
			details: details,
			yes:     "a",
		},
		{
			name: "open with details and why",
			args: func(string) []string {
				return []string{"add", question, "--open", "--details", details, "--why", "cheapest"}
			},
			wantOut: "recorded open decision D-1\n",
			want:    question,
			details: details,
		},
		{
			name: "open with details and stopped task",
			args: func(string) []string {
				return []string{"add", question, "--open", "--details", details, "--task", "T-1"}
			},
			wantOut: "recorded open decision D-1\nT-1 waits for D-1\n",
			want:    question,
			details: details,
			task:    "T-1",
		},
		{
			name: "open with all four",
			args: func(string) []string {
				return []string{"add", question, "--open", "--details", details, "--yes-option", "a", "--why", "cheapest", "--task", "T-1"}
			},
			wantOut: "recorded open decision D-1\nT-1 waits for D-1\n",
			want:    question,
			details: details,
			yes:     "a",
			task:    "T-1",
		},
		{
			name:    "details on an answered add",
			args:    func(string) []string { return []string{"add", question, "yes", "--by", "user", "--details", details} },
			wantErr: usageDecisionAdd,
		},
		{
			name:    "blank details",
			args:    func(string) []string { return []string{"add", question, "--open", "--details", ""} },
			wantErr: "--details needs a text",
		},
		{
			name: "yes-option letter only in details",
			args: func(string) []string {
				return []string{"add", "Ship?", "--open", "--details", details, "--yes-option", "a"}
			},
			wantOut: "recorded open decision D-1\n",
			want:    "Ship?",
			details: details,
			yes:     "a",
		},
		{
			name: "permission yes-option letter only in details",
			args: func(string) []string {
				return []string{"add", "quota: run \"Ask\":", "--open", "--details", details, "--yes-option", "a"}
			},
			wantErr: permText,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := t.TempDir()
			if strings.Contains(tc.name, "stopped task") || strings.Contains(tc.name, "all four") {
				newTaskWithStatus(t, repo, "stopped")
			}
			d := decisionDetailsDeps(repo)
			out, err := runDecisionWith(t, d, tc.args(repo)...)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("error = %v, want %q", err, tc.wantErr)
				}
				if out != "" {
					t.Errorf("printed %q on a refusal; want nothing", out)
				}
				if ds := decisionsIn(t, repo); len(ds) != 0 {
					t.Errorf("decisions = %+v; want none", ds)
				}
				return
			}
			if err != nil || out != tc.wantOut {
				t.Fatalf("add = %q, %v; want %q", out, err, tc.wantOut)
			}
			ds := decisionsIn(t, repo)
			if len(ds) != 1 || !ds[0].Open || ds[0].Question != tc.want || ds[0].Details != tc.details {
				t.Fatalf("decisions = %+v; want one open decision with the question and details", ds)
			}
			if v, ok := settingIn(t, repo, ledger.DetailsKey(1)); !ok || v != tc.details {
				t.Errorf("decision.details.D-1 = %q, %v; want the details", v, ok)
			}
			if v, ok := settingIn(t, repo, ledger.YesOptionKey(1)); tc.yes == "" && ok || tc.yes != "" && (!ok || v != tc.yes) {
				t.Errorf("decision.yes-option.D-1 = %q, %v; want %q", v, ok, tc.yes)
			}
			if v, ok := settingIn(t, repo, "decision.task.D-1"); tc.task == "" && ok || tc.task != "" && (!ok || v != tc.task) {
				t.Errorf("decision.task.D-1 = %q, %v; want %q", v, ok, tc.task)
			}
		})
	}

	t.Run("open without details keeps the four-way switch", func(t *testing.T) {
		repo := t.TempDir()
		d := decisionDetailsDeps(repo)
		called := false
		d.addOpenSpec = func(repo string, spec app.OpenDecisionSpec) (int64, error) {
			called = true
			return 0, nil
		}
		out, err := runDecisionWith(t, d, "add", question, "--open", "--yes-option", "a")
		if err != nil || out != "recorded open decision D-1\n" {
			t.Fatalf("add = %q, %v", out, err)
		}
		if called {
			t.Error("addOpenSpec was called without --details")
		}
		if v, ok := settingIn(t, repo, ledger.YesOptionKey(1)); !ok || v != "a" {
			t.Errorf("decision.yes-option.D-1 = %q, %v; want a", v, ok)
		}
		if v, ok := settingIn(t, repo, ledger.DetailsKey(1)); ok {
			t.Errorf("decision.details.D-1 = %q; want no setting", v)
		}
	})
}

// TestDecisionAnswerDetailsOption pins the answer path of a lettered decision
// whose option letters stand in its details.
func TestDecisionAnswerDetailsOption(t *testing.T) {
	newRepo := func(t *testing.T) (string, decisionDeps) {
		t.Helper()
		repo := t.TempDir()
		d := decisionDetailsDeps(repo)
		if out, err := runDecisionWith(t, d, "add", "Ship?", "--open", "--details", "(a) yes, ship it\n(b) no, hold it", "--yes-option", "a"); err != nil || out != "recorded open decision D-1\n" {
			t.Fatalf("add = %q, %v", out, err)
		}
		return repo, d
	}
	for _, tc := range []struct {
		name    string
		args    []string
		wantErr string
		choice  string
	}{
		{
			name:   "option letter from the details",
			args:   []string{"answer", "D-1", "a", "--by", "user", "--option", "a"},
			choice: "a",
		},
		{
			name:   "bare letter of the details",
			args:   []string{"answer", "D-1", "b", "--by", "user"},
			choice: "b",
		},
		{
			name: "words with no-option",
			args: []string{"answer", "D-1", "ship it next week", "--by", "user", "--no-option"},
		},
		{
			name:    "bare letter with no-option refused",
			args:    []string{"answer", "D-1", "a", "--by", "user", "--no-option"},
			wantErr: "D-1: the answer is option a; record it with --option a, not --no-option",
		},
		{
			name:    "unshown option lists the union",
			args:    []string{"answer", "D-1", "ok", "--by", "user", "--option", "z"},
			wantErr: "options: a, b",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, d := newRepo(t)
			out, err := runDecisionWith(t, d, tc.args...)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("answer = %q, %v; want error containing %q", out, err, tc.wantErr)
				}
				if ds := decisionsIn(t, repo); len(ds) != 1 || !ds[0].Open {
					t.Fatalf("decisions = %+v; want open", ds)
				}
				return
			}
			if err != nil || out != "answered decision D-1\n" {
				t.Fatalf("answer = %q, %v", out, err)
			}
			if ds := decisionsIn(t, repo); len(ds) != 1 || ds[0].Open {
				t.Fatalf("decisions = %+v; want answered", ds)
			}
			if v, ok := settingIn(t, repo, ledger.ChoiceKey(1)); tc.choice == "" && ok || tc.choice != "" && (!ok || v != tc.choice) {
				t.Errorf("decision.choice.D-1 = %q, %v; want %q", v, ok, tc.choice)
			}
		})
	}
}

// TestDecisionLsDetails pins the details block in text and JSON: between the
// question and OPEN or the answer, indented like the question, kept with line
// breaks, and left out entirely when empty.
func TestDecisionLsDetails(t *testing.T) {
	const details = "(a) yes, ship it\n(b) no, hold it"
	repo := t.TempDir()
	d := decisionDetailsDeps(repo)
	for _, args := range [][]string{
		{"add", "Ship?", "--open", "--details", details},
		{"add", "Plain?", "--open"},
		{"add", "Answered?", "--open", "--details", details},
		{"answer", "D-3", "a", "--by", "user"},
	} {
		if _, err := runDecisionWith(t, d, args...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}

	out, err := runDecisionWith(t, d, "ls")
	if err != nil {
		t.Fatal(err)
	}
	wantOpen := regexp.MustCompile(`^D-1  \d{4}-\d{2}-\d{2} \d{2}:\d{2}\n  Ship\?\n  \(a\) yes, ship it\n  \(b\) no, hold it\n  OPEN\n\n`)
	if !wantOpen.MatchString(out) {
		t.Errorf("ls open block = %q; want the details between question and OPEN", out)
	}
	wantPlain := regexp.MustCompile(`(?m)^D-2  \d{4}-\d{2}-\d{2} \d{2}:\d{2}\n  Plain\?\n  OPEN\n\n`)
	if !wantPlain.MatchString(out) {
		t.Errorf("ls no-details block = %q; want the old shape", out)
	}
	wantAnswered := regexp.MustCompile(`(?m)^D-3  \d{4}-\d{2}-\d{2} \d{2}:\d{2}  by user\n  Answered\?\n  \(a\) yes, ship it\n  \(b\) no, hold it\n  a\n`)
	if !wantAnswered.MatchString(out) {
		t.Errorf("ls answered block = %q; want the details between question and answer", out)
	}

	jsonOut, err := runDecisionWith(t, d, "ls", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(jsonOut), &rows); err != nil || len(rows) != 3 {
		t.Fatalf("ls --json = %q, %v", jsonOut, err)
	}
	if rows[0]["details"] != details {
		t.Errorf("row 1 details = %v; want %q", rows[0]["details"], details)
	}
	if _, ok := rows[1]["details"]; ok {
		t.Errorf("row 2 has a details key: %v", rows[1])
	}
	if rows[2]["details"] != details {
		t.Errorf("row 3 details = %v; want %q", rows[2]["details"], details)
	}
}
