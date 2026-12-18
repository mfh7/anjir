package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestCheckSizeOKByArchitect: the architect's answer counts only where the
// project sets [size] architect_ok, and then every other check still applies.
func TestCheckSizeOKByArchitect(t *testing.T) {
	const title = "Over cap"
	question := sizeOKQuestion(title)
	tests := []struct {
		name        string
		by          string
		question    string
		answer      string
		byArchitect bool
		used        bool
		want        int64
		wantErr     string
	}{
		{name: "the architect's yes with the setting", by: "architect", question: question, answer: "OK. split costs more", byArchitect: true, want: 1},
		{name: "the architect's yes without the setting", by: "architect", question: question, answer: "yes", wantErr: "run: --size-ok D-1 was answered by architect; going over the ticket cap needs the user's or a delegate's answer"},
		{name: "the user's yes with the setting", by: "user", question: question, answer: "ya", byArchitect: true, want: 1},
		{name: "a delegate's yes with the setting", by: "delegate", question: question, answer: "yes", byArchitect: true, want: 1},
		{name: "the architect's no with the setting", by: "architect", question: question, answer: "no, split it", byArchitect: true, wantErr: `run: --size-ok D-1 is not a yes: "no, split it"; going over the ticket cap needs a yes; start the answer with yes`},
		{name: "the architect's yes to another question", by: "architect", question: continueSizePrefix("T-4") + " keep it whole?", answer: "yes", byArchitect: true, wantErr: "run: --size-ok D-1 is not the size question of this run"},
		{name: "the architect's used yes", by: "architect", question: question, answer: "yes", byArchitect: true, used: true, wantErr: "run: --size-ok D-1 is already used by T-2; every ticket over the cap needs its own answer"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l, err := ledgerFor(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			if _, err := l.AddDecision(tc.question, tc.answer, tc.by, ""); err != nil {
				t.Fatal(err)
			}
			if tc.used {
				if err := l.SetSetting(sizeOKKey(1), "T-2"); err != nil {
					t.Fatal(err)
				}
			}
			a := New(Opts{SizeOK: "D-1"})
			id, err := a.checkSizeOK(l, runSizePrefix(title), "run", tc.byArchitect)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr || id != 0 {
					t.Fatalf("checkSizeOK = %d, %v; want 0 and %q", id, err, tc.wantErr)
				}
				return
			}
			if err != nil || id != tc.want {
				t.Fatalf("checkSizeOK = %d, %v; want %d", id, err, tc.want)
			}
		})
	}
}

// TestSizeOKArchitectMarkDoesNotOverrideNo: an architect answer that does not
// begin with a yes is refused even with a stray quota-yes mark; without the
// architect setting the decider refusal still comes first.
func TestSizeOKArchitectMarkDoesNotOverrideNo(t *testing.T) {
	const title = "Over cap"
	dir := t.TempDir()
	l, err := ledgerFor(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if _, err := l.AddDecision(sizeOKQuestion(title), "no, split it", "architect", ""); err != nil {
		t.Fatalf("AddDecision: %v", err)
	}
	if err := l.SetSetting("quota-yes.D-1", "user"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	a := New(Opts{SizeOK: "D-1"})
	want := `run: --size-ok D-1 is not a yes: "no, split it"; going over the ticket cap needs a yes; start the answer with yes`
	if id, err := a.checkSizeOK(l, runSizePrefix(title), "run", true); err == nil || err.Error() != want || id != 0 {
		t.Fatalf("checkSizeOK with architect = %d, %v; want 0 and %q", id, err, want)
	}
	want = "run: --size-ok D-1 was answered by architect; going over the ticket cap needs the user's or a delegate's answer"
	if id, err := a.checkSizeOK(l, runSizePrefix(title), "run", false); err == nil || err.Error() != want || id != 0 {
		t.Fatalf("checkSizeOK without architect = %d, %v; want 0 and %q", id, err, want)
	}
}

// TestRunSizeOKByArchitect: a run reads [size] architect_ok from the project:
// with it the architect's yes keeps a brief over the cap and is stored and
// marked like the user's; without it the same answer starts nothing.
func TestRunSizeOKByArchitect(t *testing.T) {
	const title = "Over cap"
	answer := func(t *testing.T, l *ledger.Ledger) {
		t.Helper()
		if _, err := l.AddDecision(sizeOKQuestion(title), "OK. a split costs more than it saves", "architect", ""); err != nil {
			t.Fatalf("AddDecision: %v", err)
		}
	}
	allow := func(t *testing.T, repo string) {
		t.Helper()
		path := filepath.Join(repo, ".anjir2", "project.toml")
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(body, []byte("[size]\narchitect_ok = true\n")...), 0o644); err != nil {
			t.Fatal(err)
		}
		archGit(t, repo, "commit", "-am", "size: architect_ok")
	}

	t.Run("kept with the setting", func(t *testing.T) {
		a, repo, _, _ := briefSetup(t, Opts{SizeOK: "D-1"}, "", func(l *ledger.Ledger) { answer(t, l) })
		allow(t, repo)
		id, err := a.Run(context.Background(), repo, flow.Request{Title: title, Prompt: sizeOverCapBrief})
		if err != nil && strings.Contains(err.Error(), "--size-ok") {
			t.Fatalf("Run refused the architect's answer: %v", err)
		}
		if id == "" {
			t.Fatalf("Run returned no task id (err %v)", err)
		}
		l, err := ledgerFor(repo)
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		request, _, ok, err := l.TaskRequest(id)
		if err != nil || !ok {
			t.Fatalf("TaskRequest(%s): ok %v, err %v", id, ok, err)
		}
		var stored flow.Request
		if err := json.Unmarshal([]byte(request), &stored); err != nil {
			t.Fatalf("decode stored request %q: %v", request, err)
		}
		if stored.SizeOK != "D-1" {
			t.Errorf("stored Request.SizeOK = %q, want D-1", stored.SizeOK)
		}
		if got, ok, err := l.Setting(sizeOKKey(1)); err != nil || !ok || got != id {
			t.Errorf("setting %s = %q (ok %v, err %v), want the task id %s", sizeOKKey(1), got, ok, err, id)
		}
	})

	t.Run("refused without the setting", func(t *testing.T) {
		a, repo, _, _ := briefSetup(t, Opts{SizeOK: "D-1"}, "", func(l *ledger.Ledger) { answer(t, l) })
		id, err := a.Run(context.Background(), repo, flow.Request{Title: title, Prompt: sizeOverCapBrief})
		want := "run: --size-ok D-1 was answered by architect; going over the ticket cap needs the user's or a delegate's answer"
		if err == nil || err.Error() != want {
			t.Fatalf("Run = %q, %v; want %q", id, err, want)
		}
		if id != "" || taskCount(t, repo) != 0 {
			t.Errorf("refused run left id %q and %d tasks, want none", id, taskCount(t, repo))
		}
	})
}
