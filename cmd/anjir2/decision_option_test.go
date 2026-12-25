package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

func decisionOptionDeps(dir string) decisionDeps {
	a := app.New(app.Opts{Herdr: failingHerdr{}})
	return decisionDeps{repo: func() (string, error) { return dir, nil }, add: a.AddDecision, addOpen: a.AddOpenDecision, addOpenOption: a.AddOpenDecisionWithOption, addOpenTask: a.AddOpenDecisionForTask, addOpenTaskOption: a.AddOpenDecisionForTaskWithOption, addTask: a.AddDecisionForTask, answer: a.AnswerDecision, answerOption: a.AnswerDecisionWithOption, answerWords: a.AnswerDecisionInWords,
		checkQuotaYes: a.CheckQuotaYesMark, markQuotaYes: a.MarkQuotaYes, list: a.Decisions, marks: app.QuotaYesMarks, options: app.DecisionOptionLetters, architectPane: func(string) string { return "w1:p1" }}
}

func letteredRepo(t *testing.T, question string) (string, decisionDeps) {
	t.Helper()
	repo := t.TempDir()
	d := decisionOptionDeps(repo)
	if out, err := runDecisionWith(t, d, "add", question, "--open", "--yes-option", "a"); err != nil || out != "recorded open decision D-1\n" {
		t.Fatalf("add lettered = %q, %v", out, err)
	}
	return repo, d
}

func TestDecisionAddOpenYesOption(t *testing.T) {
	repo := t.TempDir()
	d := decisionOptionDeps(repo)
	const q = "Ship it? (a) yes, (b) no"
	out, err := runDecisionWith(t, d, "add", q, "--open", "--yes-option", "a")
	if err != nil || out != "recorded open decision D-1\n" {
		t.Fatalf("add --yes-option = %q, %v", out, err)
	}
	if ds := decisionsIn(t, repo); len(ds) != 1 || !ds[0].Open || ds[0].Question != q {
		t.Fatalf("decisions = %+v", ds)
	}
	if v, ok := settingIn(t, repo, ledger.YesOptionKey(1)); !ok || v != "a" {
		t.Errorf("decision.yes-option.D-1 = %q, %v; want a", v, ok)
	}
	if out, err := runDecisionWith(t, d, "add", "No z here? (a) yes, (b) no", "--open", "--yes-option", "z"); err == nil || !strings.Contains(err.Error(), "shows no option (z)") || out != "" {
		t.Fatalf("--yes-option z = %q, %v; want the unshown-option refusal", out, err)
	}
	if ds := decisionsIn(t, repo); len(ds) != 1 {
		t.Fatalf("decisions after the refusal = %+v", ds)
	}

	repo2 := t.TempDir()
	d2 := decisionOptionDeps(repo2)
	l, err := ledger.Open(filepath.Join(repo2, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	l.Close()
	dropDecisionSettingsTable(t, repo2)
	if out, err := runDecisionWith(t, d2, "add", q, "--open", "--yes-option", "a"); err == nil || out != "" {
		t.Fatalf("add with settings table dropped = %q, %v", out, err)
	}
	if ds := decisionsIn(t, repo2); len(ds) != 0 {
		t.Fatalf("decisions = %+v after the failed add", ds)
	}
}

func TestDecisionAddOpenPermissionRefusal(t *testing.T) {
	const shown = `record it with anjir2 decision add "<question>" --open --yes-option a`
	qs := []string{`quota: run "Ask": (a) yes, (b) no`, `size: run "Ask": (a) yes, (b) no`, `fix: continue T-1: (a) yes, (b) no`, `brief: run "Ask": start another brief round? (a) yes, (b) no`}
	repo := t.TempDir()
	d := decisionOptionDeps(repo)
	opened := false
	d.repo = func() (string, error) { opened = true; return repo, nil }
	for _, q := range qs {
		if out, err := runDecisionWith(t, d, "add", q, "--open"); err == nil || !strings.Contains(err.Error(), shown) || out != "" {
			t.Fatalf("add %q = %q, %v; want refusal showing %q", q, out, err, shown)
		}
	}
	for _, by := range []string{"user", "delegate"} {
		for _, extra := range [][]string{nil, {"--task", "T-1"}} {
			for _, q := range []string{qs[1], qs[3]} {
				args := append([]string{"add", q, "yes", "--by", by}, extra...)
				if out, err := runDecisionWith(t, d, args...); err == nil || !strings.Contains(err.Error(), shown) || out != "" {
					t.Fatalf("add %q --by %s %v = %q, %v; want refusal showing %q", q, by, extra, out, err, shown)
				}
			}
		}
	}
	if opened {
		t.Error("the repository was opened before a permission refusal")
	}
	if ds := decisionsIn(t, repo); len(ds) != 0 {
		t.Fatalf("decisions = %+v; want none", ds)
	}
	if _, err := runDecisionWith(t, d, "add", qs[1], "yes", "--by", "architect"); err != nil {
		t.Fatalf("add --by architect: %v", err)
	}
	if ds := decisionsIn(t, repo); len(ds) != 1 || ds[0].DecidedBy != "architect" {
		t.Fatalf("decisions after architect add = %+v", ds)
	}
	if _, err := runDecisionWith(t, d, "add", "Ship? (a) yes", "a", "--by", "user", "--yes-option", "a"); err == nil || !strings.Contains(err.Error(), "usage: anjir2 decision") {
		t.Fatalf("--yes-option without --open = %v; want usage", err)
	}
}

func TestGoalPrefixNeedsYesOption(t *testing.T) {
	const shown = `record it with anjir2 decision add "<question>" --open --yes-option a`
	qs := []string{
		`goal: done G-1: ship v2.1? (a) yes, (b) no`,
		`goal: clear G-1: ship v2.1? (a) yes, (b) no`,
	}
	repo := t.TempDir()
	d := decisionOptionDeps(repo)
	for _, q := range qs {
		if out, err := runDecisionWith(t, d, "add", q, "--open"); err == nil || !strings.Contains(err.Error(), shown) || out != "" {
			t.Fatalf("add %q = %q, %v; want refusal showing %q", q, out, err, shown)
		}
		if out, err := runDecisionWith(t, d, "add", q, "yes", "--by", "user"); err == nil || !strings.Contains(err.Error(), shown) || out != "" {
			t.Fatalf("answered add %q = %q, %v; want refusal showing %q", q, out, err, shown)
		}
	}
	if ds := decisionsIn(t, repo); len(ds) != 0 {
		t.Fatalf("decisions after the refusals = %+v; want none", ds)
	}
	if out, err := runDecisionWith(t, d, "add", "goal: ship it", "--open"); err != nil || out != "recorded open decision D-1\n" {
		t.Fatalf("add goal: ship it = %q, %v; want it recorded", out, err)
	}
	if out, err := runDecisionWith(t, d, "add", qs[0], "--open", "--yes-option", "a"); err != nil || out != "recorded open decision D-2\n" {
		t.Fatalf("add with --yes-option = %q, %v; want it recorded", out, err)
	}
	if ds := decisionsIn(t, repo); len(ds) != 2 {
		t.Fatalf("decisions = %+v; want the two recorded ones", ds)
	}
}

func TestDecisionAnswerRecordsChoice(t *testing.T) {
	repo, d := letteredRepo(t, "Deploy? (a) yes, (b) no")
	if out, err := runDecisionWith(t, d, "answer", "D-1", "A.", "--by", "user"); err != nil || out != "answered decision D-1\n" {
		t.Fatalf("answer A. = %q, %v", out, err)
	}
	if ds := decisionsIn(t, repo); len(ds) != 1 || ds[0].Open || ds[0].Answer != "A." {
		t.Fatalf("decisions = %+v", ds)
	}
	if v, ok := settingIn(t, repo, ledger.ChoiceKey(1)); !ok || v != "a" {
		t.Fatalf("decision.choice.D-1 = %q, %v; want a", v, ok)
	}
	if _, err := runDecisionWith(t, d, "answer", "D-1", "b", "--by", "user"); err == nil || !strings.Contains(err.Error(), "already answered") {
		t.Fatalf("second answer = %v; want already answered", err)
	}
	if v, ok := settingIn(t, repo, ledger.ChoiceKey(1)); !ok || v != "a" {
		t.Errorf("choice after second answer = %q, %v; want a kept", v, ok)
	}

	unlettered := t.TempDir()
	ud := decisionOptionDeps(unlettered)
	if _, err := runDecisionWith(t, ud, "add", "Plain? (a) yes, (b) no", "--open"); err != nil {
		t.Fatal(err)
	}
	if _, err := runDecisionWith(t, ud, "answer", "D-1", "yes", "--by", "user", "--option", "a"); err == nil || !strings.Contains(err.Error(), "D-1 asks no lettered options") {
		t.Fatalf("--option on unlettered = %v", err)
	}
	if _, err := runDecisionWith(t, ud, "answer", "D-1", "yes", "--by", "user", "--option="); err == nil || !strings.Contains(err.Error(), "--option must be a single letter") {
		t.Fatalf("--option= on unlettered = %v; want refusal", err)
	}
	if ds := decisionsIn(t, unlettered); len(ds) != 1 || !ds[0].Open || ds[0].Answer != "" {
		t.Fatalf("decisions after --option= = %+v; want open", ds)
	}

	for _, tc := range []struct {
		name, answer, option, wantErr string
	}{
		{"option not shown", "ok", "z", "options: a, b"},
		{"answer letter conflicts", "a", "b", "not --option b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, d := letteredRepo(t, "Deploy? (a) yes, (b) no")
			if _, err := runDecisionWith(t, d, "answer", "D-1", tc.answer, "--by", "user", "--option", tc.option); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("answer = %v; want %q", err, tc.wantErr)
			}
			if ds := decisionsIn(t, repo); len(ds) != 1 || !ds[0].Open || ds[0].Answer != "" {
				t.Fatalf("decisions = %+v; want open", ds)
			}
			if _, ok := settingIn(t, repo, ledger.ChoiceKey(1)); ok {
				t.Fatal("choice stored on the refused answer")
			}
		})
	}

	t.Run("settings table dropped", func(t *testing.T) {
		repo, d := letteredRepo(t, "Deploy? (a) yes, (b) no")
		dropDecisionSettingsTable(t, repo)
		if _, err := runDecisionWith(t, d, "answer", "D-1", "a", "--by", "user"); err == nil {
			t.Fatal("answer succeeded with settings table dropped")
		}
		if ds := decisionsIn(t, repo); len(ds) != 1 || !ds[0].Open {
			t.Fatalf("decisions = %+v; want open", ds)
		}
	})

	t.Run("quota-yes on lettered refused", func(t *testing.T) {
		repo, d := letteredRepo(t, "Deploy? (a) yes, (b) no")
		if _, err := runDecisionWith(t, d, "answer", "D-1", "a", "--by", "user", "--quota-yes"); err == nil || !strings.Contains(err.Error(), "--option") {
			t.Fatalf("--quota-yes on lettered = %v; want refusal naming --option", err)
		}
		if ds := decisionsIn(t, repo); len(ds) != 1 || !ds[0].Open || ds[0].Answer != "" {
			t.Fatalf("decisions = %+v; want open", ds)
		}
	})

	_, d = letteredRepo(t, "Deploy? (a) yes, (b) no")
	for _, args := range [][]string{
		{"answer", "D-1", "--by", "user", "--option", "a"},
		{"answer", "D-1", "--by", "user", "--option="},
		{"answer", "D-1", "--by", "user", "--option", "bad"},
		{"answer", "D-1", "a", "--by", "user", "--quota-yes", "--option", "a"},
	} {
		if _, err := runDecisionWith(t, d, args...); err == nil || err.Error() != usageDecisionAnswer {
			t.Errorf("%v = %v; want the answer usage line", args, err)
		}
	}
}

func TestDecisionListShowsChoice(t *testing.T) {
	legacy := t.TempDir()
	ld := decisionOptionDeps(legacy)
	if _, err := runDecisionWith(t, ld, "add", "Old question?", "yes", "--by", "user"); err != nil {
		t.Fatal(err)
	}
	want := regexp.MustCompile(`^D-1  \d{4}-\d{2}-\d{2} \d{2}:\d{2}  by user\n  Old question\?\n  yes\n$`)
	if out, err := runDecisionWith(t, ld, "ls"); err != nil || !want.MatchString(out) {
		t.Fatalf("legacy ls = %q, %v", out, err)
	}

	repo := t.TempDir()
	d := decisionOptionDeps(repo)
	if _, err := runDecisionWith(t, d, "add", "Old?", "yes", "--by", "user"); err != nil {
		t.Fatal(err)
	}
	if _, err := runDecisionWith(t, d, "add", "Ship? (a) yes, (b) no", "--open", "--yes-option", "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := runDecisionWith(t, d, "answer", "D-2", "a", "--by", "user"); err != nil {
		t.Fatal(err)
	}
	out, err := runDecisionWith(t, d, "ls")
	if err != nil || !strings.Contains(out, "  yes-option: a\n  option: a\n") {
		t.Fatalf("ls = %q, %v; want both option lines", out, err)
	}
	jsonOut, err := runDecisionWith(t, d, "ls", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(jsonOut), &rows); err != nil || len(rows) != 2 {
		t.Fatalf("ls --json = %q, %v", jsonOut, err)
	}
	for _, row := range rows {
		if row["id"] == float64(1) {
			if _, ok := row["yes_option"]; ok {
				t.Errorf("legacy row has yes_option: %v", row)
			}
			if _, ok := row["choice"]; ok {
				t.Errorf("legacy row has choice: %v", row)
			}
		}
		if row["id"] == float64(2) && (row["yes_option"] != "a" || row["choice"] != "a") {
			t.Errorf("lettered row = %v", row)
		}
	}

	open := t.TempDir()
	od := decisionOptionDeps(open)
	if _, err := runDecisionWith(t, od, "add", "Ship? (a) yes, (b) no", "--open", "--yes-option", "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := runDecisionWith(t, od, "add", "Old?", "yes", "--by", "user"); err != nil {
		t.Fatal(err)
	}
	dropDecisionSettingsTable(t, open)
	if out, err := runDecisionWith(t, od, "ls", "--open"); err != nil || !strings.Contains(out, "Ship?") || strings.Contains(out, "Old?") {
		t.Fatalf("ls --open = %q, %v", out, err)
	}
	if _, err := runDecisionWith(t, od, "ls"); err == nil || !strings.Contains(err.Error(), "settings") {
		t.Fatalf("full ls = %v; want the settings error", err)
	}
}

func TestAnswerChoiceFromFreeWords(t *testing.T) {
	repo, d := letteredRepo(t, "Deploy? (a) yes, (b) no")
	for _, words := range []string{"ja", "land", "ok, tapi jangan dulu"} {
		if out, err := runDecisionWith(t, d, "answer", "D-1", words, "--by", "user"); err == nil || !strings.Contains(err.Error(), "options: a, b") || !strings.Contains(err.Error(), "--option x") || strings.Contains(err.Error(), "--option a") || out != "" {
			t.Fatalf("answer %q = %q, %v; want option refusal with --option x", words, out, err)
		}
		if ds := decisionsIn(t, repo); len(ds) != 1 || !ds[0].Open || ds[0].Answer != "" {
			t.Fatalf("decisions after %q = %+v; want open", words, ds)
		}
	}
	if _, err := runDecisionWith(t, d, "answer", "D-1", "land", "--by", "user", "--option", "a"); err != nil {
		t.Fatalf("answer land --option a: %v", err)
	}
	if ds := decisionsIn(t, repo); len(ds) != 1 || ds[0].Open || ds[0].Answer != "land" {
		t.Fatalf("decisions = %+v; want land verbatim", ds)
	}
	if v, ok := settingIn(t, repo, ledger.ChoiceKey(1)); !ok || v != "a" {
		t.Fatalf("decision.choice.D-1 = %q, %v; want a", v, ok)
	}
}

func enqueueQueueRow(t *testing.T, repo string) {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.EnqueuePaneMessage("p", "manager", "queued message", time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)); err != nil {
		l.Close()
		t.Fatal(err)
	}
	l.Close()
}

func pendingQueueRows(t *testing.T, repo string) int {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	n, err := l.PendingPaneCount("p")
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestQueueRetireNeedsTheLetter(t *testing.T) {
	repo := initRepo(t)
	t.Chdir(repo)
	enqueueQueueRow(t, repo)
	d := decisionOptionDeps(repo)
	const q = "retire the stale queue rows? (a) yes, (b) no"
	if _, err := runDecisionWith(t, d, "add", q, "--open"); err != nil {
		t.Fatal(err)
	}
	if _, err := runDecisionWith(t, d, "answer", "D-1", "ok, tapi jangan dulu", "--by", "user"); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	err := runQueue([]string{"retire", "--ids", "1-1", "--reason", "stale", "--decision", "D-1"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "stores no yes option") || buf.Len() != 0 {
		t.Fatalf("unlettered retire = %q, %v; want stores-no-yes-option refusal", buf.String(), err)
	}
	if got := pendingQueueRows(t, repo); got != 1 {
		t.Fatalf("pending = %d after refused retire; want 1", got)
	}
	if _, err := runDecisionWith(t, d, "add", q, "--open", "--yes-option", "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := runDecisionWith(t, d, "answer", "D-2", "a", "--by", "user"); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	if err := runQueue([]string{"retire", "--ids", "1-1", "--reason", "stale", "--decision", "D-2"}, &buf); err != nil {
		t.Fatalf("lettered retire: %v", err)
	}
	if got := pendingQueueRows(t, repo); got != 0 || !strings.Contains(buf.String(), "retired 1 of 1 rows in 1-1") {
		t.Fatalf("pending = %d, output = %q; want the row retired", got, buf.String())
	}
}
