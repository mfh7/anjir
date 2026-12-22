package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// realDecisionDeps runs the decision commands on the real app against a temp
// directory, so the ledger is a real one in the temp directory.
func realDecisionDeps(dir string) decisionDeps {
	// A failing herdr: --open must never reach a real desktop notification.
	a := app.New(app.Opts{Herdr: failingHerdr{}})
	return decisionDeps{
		repo:    func() (string, error) { return dir, nil },
		add:     a.AddDecision,
		addOpen: a.AddOpenDecision,
		answer:  a.AnswerDecision,
		list:    a.Decisions,
		// The temp repository has an architect seat; a test without one
		// replaces this.
		architectPane: func(string) string { return "w1:p1" },
	}
}

// fakeDecision records each add call and answers with the id and error given.
type fakeDecision struct {
	calls []string
	id    int64
	err   error
}

func (f *fakeDecision) deps() decisionDeps {
	return decisionDeps{
		repo: func() (string, error) { return "/fake/repo", nil },
		add: func(repo, question, answer, by, why string) (int64, error) {
			f.calls = append(f.calls, strings.Join([]string{repo, question, answer, by, why}, "|"))
			return f.id, f.err
		},
		list:          func(string) ([]ledger.Decision, error) { return nil, nil },
		architectPane: func(string) string { return "w1:p1" },
	}
}

// runDecisionWith runs runDecision and returns what was printed and the error.
func runDecisionWith(t *testing.T, d decisionDeps, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := runDecision(args, &out, d)
	return out.String(), err
}

// TestDecisionAddThenLs: the flags work before and after the two positionals;
// the ids are printed; ls lists the decisions oldest first with their block.
func TestDecisionAddThenLs(t *testing.T) {
	d := realDecisionDeps(t.TempDir())

	out, err := runDecisionWith(t, d, "add", "Which harness for docs?", "pi", "--by", "user", "--why", "cheapest")
	if err != nil || out != "recorded decision D-1\n" {
		t.Fatalf("add (flags after) = %q, %v", out, err)
	}
	out, err = runDecisionWith(t, d, "add", "--by", "architect", "Is the watchdog allowed to override?", "yes, recorded")
	if err != nil || out != "recorded decision D-2\nthe manager is not told of D-2: send it with anjir2 say --to manager --from architect \"<text>\"\n" {
		t.Fatalf("add (flags before) = %q, %v", out, err)
	}

	out, err = runDecisionWith(t, d, "ls")
	if err != nil {
		t.Fatalf("ls: %v", err)
	}
	block := regexp.MustCompile(`D-1  \d{4}-\d{2}-\d{2} \d{2}:\d{2}  by user\n  Which harness for docs\?\n  pi\n  cheapest\n\nD-2  \d{4}-\d{2}-\d{2} \d{2}:\d{2}  by architect\n  Is the watchdog allowed to override\?\n  yes, recorded\n$`)
	if !block.MatchString(out) {
		t.Fatalf("ls output = %q; want two blocks, oldest first, the why only on D-1", out)
	}
}

// TestDecisionAddUsageErrors: a bad command line returns the usage line and
// records nothing.
func TestDecisionAddUsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"no --by", []string{"add", "Q", "A"}},
		{"one positional", []string{"add", "Q", "--by", "user"}},
		{"three positionals", []string{"add", "Q", "A", "B", "--by", "user"}},
		{"no subcommand", []string{}},
		{"unknown subcommand", []string{"remove", "Q"}},
		{"unknown flag", []string{"add", "Q", "A", "--by", "user", "--what", "x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeDecision{id: 1}
			_, err := runDecisionWith(t, fake.deps(), tt.args...)
			if err == nil || !strings.Contains(err.Error(), "usage: anjir2 decision") {
				t.Fatalf("error = %v, want a decision usage line", err)
			}
			if len(fake.calls) != 0 {
				t.Errorf("recorded %v on a usage error; want nothing", fake.calls)
			}
		})
	}
}

// TestDecisionAddInvalidBy: --by must be user, architect or delegate; an
// unknown or explicitly empty value is an error, and nothing is recorded.
func TestDecisionAddInvalidBy(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"add unknown", []string{"add", "Q", "A", "--by", "manager"}},
		{"add empty", []string{"add", "Q", "A", "--by", ""}},
		{"answer empty", []string{"answer", "D-1", "A", "--by", ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeDecision{id: 1}
			_, err := runDecisionWith(t, fake.deps(), tt.args...)
			if err == nil || !strings.Contains(err.Error(), "--by must be user, architect or delegate") {
				t.Fatalf("error = %v, want the --by message", err)
			}
			if len(fake.calls) != 0 {
				t.Errorf("recorded %v; want nothing", fake.calls)
			}
		})
	}
}

// TestDecisionAddPassesFieldsAndReportsErrors: the fields reach add in order,
// and an error from add is returned with nothing printed.
func TestDecisionAddPassesFieldsAndReportsErrors(t *testing.T) {
	fake := &fakeDecision{id: 7, err: errors.New("answer is 2001 characters; the limit is 2000")}
	out, err := runDecisionWith(t, fake.deps(), "add", "Q", "A", "--by", "user", "--why", "W")
	if err == nil || !strings.Contains(err.Error(), "limit is 2000") {
		t.Fatalf("error = %v, want the add error", err)
	}
	if out != "" {
		t.Errorf("stdout = %q on an error; want nothing", out)
	}
	if want := []string{"/fake/repo|Q|A|user|W"}; strings.Join(fake.calls, ";") != strings.Join(want, ";") {
		t.Errorf("add calls = %v, want %v", fake.calls, want)
	}
}

// TestDecisionAddValidationFromLedger: the ledger refuses a blank question and
// a too long answer; the error comes back and ls still shows none.
func TestDecisionAddValidationFromLedger(t *testing.T) {
	d := realDecisionDeps(t.TempDir())
	if _, err := runDecisionWith(t, d, "add", "   ", "A", "--by", "user"); err == nil {
		t.Fatal("blank question: no error")
	}
	if _, err := runDecisionWith(t, d, "add", "Q", strings.Repeat("x", 2001), "--by", "user"); err == nil {
		t.Fatal("answer of 2001 characters: no error")
	}
	out, err := runDecisionWith(t, d, "ls")
	if err != nil || out != "no decisions recorded\n" {
		t.Fatalf("ls after refused adds = %q, %v; want no decisions", out, err)
	}
}

// TestDecisionLsEmpty: no ledger prints the one line and no error.
func TestDecisionLsEmpty(t *testing.T) {
	d := realDecisionDeps(t.TempDir())
	out, err := runDecisionWith(t, d, "ls")
	if err != nil || out != "no decisions recorded\n" {
		t.Fatalf("ls = %q, %v", out, err)
	}
}

// TestDecisionLsJSON: --json prints an indented array of the six fields; with
// no decisions it prints an empty list.
func TestDecisionLsJSON(t *testing.T) {
	d := realDecisionDeps(t.TempDir())

	out, err := runDecisionWith(t, d, "ls", "--json")
	if err != nil || strings.TrimSpace(out) != "[]" {
		t.Fatalf("ls --json on empty = %q, %v; want []", out, err)
	}

	if _, err := runDecisionWith(t, d, "add", "Q", "A", "--by", "architect", "--why", "W"); err != nil {
		t.Fatal(err)
	}
	out, err = runDecisionWith(t, d, "ls", "--json")
	if err != nil {
		t.Fatalf("ls --json: %v", err)
	}
	if !strings.HasPrefix(out, "[\n  {\n") {
		t.Errorf("ls --json is not indented: %q", out)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) != 1 {
		t.Fatalf("ls --json = %q, %v; want one row", out, err)
	}
	row := rows[0]
	for _, key := range []string{"id", "time", "question", "answer", "decided_by", "why"} {
		if _, ok := row[key]; !ok {
			t.Errorf("json row lacks %q: %v", key, row)
		}
	}
	if row["question"] != "Q" || row["answer"] != "A" || row["decided_by"] != "architect" || row["why"] != "W" || row["id"] != float64(1) {
		t.Errorf("json row = %v", row)
	}
}

// TestDecisionLsRejectsPositionals: ls takes no positional argument.
func TestDecisionLsRejectsPositionals(t *testing.T) {
	fake := &fakeDecision{}
	_, err := runDecisionWith(t, fake.deps(), "ls", "extra")
	if err == nil || !strings.Contains(err.Error(), "usage: anjir2 decision ls") {
		t.Fatalf("error = %v, want the ls usage line", err)
	}
}

// TestDecisionLsJSONAnsweredAt: answered_at is empty for a decision that was
// never open or is still open, and RFC3339 once an open one is answered.
func TestDecisionLsJSONAnsweredAt(t *testing.T) {
	d := realDecisionDeps(t.TempDir())
	for _, args := range [][]string{
		{"add", "Q1", "A1", "--by", "user"},
		{"add", "Q2", "--open"},
		{"add", "Q3", "--open"},
		{"answer", "D-3", "A3", "--by", "user"},
	} {
		if _, err := runDecisionWith(t, d, args...); err != nil {
			t.Fatal(err)
		}
	}
	out, err := runDecisionWith(t, d, "ls", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) != 3 {
		t.Fatalf("ls --json = %q, %v", out, err)
	}
	for i, wantSet := range []bool{false, false, true} {
		got, ok := rows[i]["answered_at"].(string)
		if !ok {
			t.Fatalf("row %d lacks a string answered_at: %v", i, rows[i])
		}
		if wantSet {
			if _, err := time.Parse(time.RFC3339, got); err != nil {
				t.Errorf("row %d answered_at = %q, want RFC3339", i, got)
			}
		} else if got != "" {
			t.Errorf("row %d answered_at = %q, want empty", i, got)
		}
	}
}

// TestDecisionAddByDelegate: --by delegate reaches the add func unchanged.
func TestDecisionAddByDelegate(t *testing.T) {
	fake := &fakeDecision{id: 3}
	out, err := runDecisionWith(t, fake.deps(), "add", "Q", "A", "--by", "delegate")
	if err != nil || out != "recorded decision D-3\n" {
		t.Fatalf("add = %q, %v; want the recorded line", out, err)
	}
	if want := []string{"/fake/repo|Q|A|delegate|"}; strings.Join(fake.calls, ";") != strings.Join(want, ";") {
		t.Errorf("add calls = %v, want %v", fake.calls, want)
	}
}

// TestDecisionByArchitectSaysManagerNotTold: add and answer by the architect
// print that the manager is not told; by the user or a delegate they do not.
func TestDecisionByArchitectSaysManagerNotTold(t *testing.T) {
	const notTold = "the manager is not told of D-1: send it with anjir2 say --to manager --from architect \"<text>\"\n"
	for _, by := range []string{"architect", "user", "delegate"} {
		want := ""
		if by == "architect" {
			want = notTold
		}
		out, err := runDecisionWith(t, realDecisionDeps(t.TempDir()), "add", "Q", "A", "--by", by)
		if err != nil || out != "recorded decision D-1\n"+want {
			t.Errorf("add --by %s = %q, %v; want the note only for the architect", by, out, err)
		}
		d := realDecisionDeps(t.TempDir())
		if out, err := runDecisionWith(t, d, "add", "Open?", "--open"); err != nil || out != "recorded open decision D-1\n" {
			t.Fatalf("add --open = %q, %v", out, err)
		}
		out, err = runDecisionWith(t, d, "answer", "D-1", "yes", "--by", by)
		if err != nil || out != "answered decision D-1\n"+want {
			t.Errorf("answer --by %s = %q, %v; want the note only for the architect", by, out, err)
		}
	}
}

// TestDecisionByArchitectNeedsArchitectSeat: in a repository whose ledger names
// no architect pane, add and answer refuse --by architect with the whole
// message and write nothing; --by user still records.
func TestDecisionByArchitectNeedsArchitectSeat(t *testing.T) {
	dir := t.TempDir()
	d := realDecisionDeps(dir)
	d.architectPane = func(string) string { return "" }
	want := "--by architect: this repository has no architect seat (architect.pane is not set); record the user's words --by user, another person's --by delegate, or set the architect pane first: anjir2 set architect.pane <pane id>"

	if _, err := runDecisionWith(t, d, "add", "Q", "A", "--by", "architect"); err == nil || err.Error() != want {
		t.Fatalf("add --by architect error = %v, want %q", err, want)
	}
	if out, err := runDecisionWith(t, d, "add", "Open?", "--open"); err != nil || out != "recorded open decision D-1\n" {
		t.Fatalf("add --open = %q, %v", out, err)
	}
	if _, err := runDecisionWith(t, d, "answer", "D-1", "yes", "--by", "architect"); err == nil || err.Error() != want {
		t.Fatalf("answer --by architect error = %v, want %q", err, want)
	}
	ds, err := d.list(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 1 || !ds[0].Open {
		t.Fatalf("decisions after the refusals = %+v, want only the open D-1", ds)
	}
	if out, err := runDecisionWith(t, d, "answer", "D-1", "ya", "--by", "user"); err != nil || out != "answered decision D-1\n" {
		t.Fatalf("answer --by user = %q, %v", out, err)
	}
}
