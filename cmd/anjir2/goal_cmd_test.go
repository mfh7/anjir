package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestRunGoalUsage: a bad goal command line returns its exact usage text and
// touches no seam; the valid set and show lines pass each argument to their
// seam and print the returned text.
func TestRunGoalUsage(t *testing.T) {
	unreachable := func(t *testing.T) goalDeps {
		t.Helper()
		return goalDeps{
			repo: func() (string, error) {
				t.Fatal("repo seam was called on a usage error")
				return "", nil
			},
			set: func(repo, target, decision, evidence, accept string) (string, error) {
				t.Fatalf("set seam was called on a usage error: %q %q %q %q %q", repo, target, decision, evidence, accept)
				return "", nil
			},
			show: func(repo string) (string, error) {
				t.Fatalf("show seam was called on a usage error: %q", repo)
				return "", nil
			},
		}
	}
	usageCases := []struct {
		name string
		args []string
		want string
	}{
		{"goal alone", nil, usageGoal},
		{"goal unknown word", []string{"nope"}, usageGoal},
		{"show extra", []string{"show", "extra"}, usageGoalShow},
		{"set without positional", []string{"set"}, usageGoalSet},
		{"set two positionals", []string{"set", "a", "b", "--decision", "D-1"}, usageGoalSet},
		{"set missing decision", []string{"set", "a"}, usageGoalSet},
		{"set empty decision", []string{"set", "a", "--decision", ""}, usageGoalSet},
		{"set unknown flag", []string{"set", "a", "--decision", "D-1", "--nope"}, usageGoalSet},
	}
	for _, c := range usageCases {
		t.Run(c.name, func(t *testing.T) {
			var out bytes.Buffer
			err := runGoal(c.args, &out, unreachable(t))
			if err == nil || err.Error() != c.want {
				t.Fatalf("runGoal(%v) error = %v; want %q", c.args, err, c.want)
			}
			if out.Len() != 0 {
				t.Errorf("output on a usage error = %q; want empty", out.String())
			}
		})
	}

	t.Run("valid set line", func(t *testing.T) {
		var repoCalls int
		var gotRepo, gotTarget, gotDecision, gotEvidence, gotAccept string
		d := goalDeps{
			repo: func() (string, error) {
				repoCalls++
				return "repo", nil
			},
			set: func(repo, target, decision, evidence, accept string) (string, error) {
				gotRepo, gotTarget, gotDecision, gotEvidence, gotAccept = repo, target, decision, evidence, accept
				return "goal G-1 is set: ship v2.1", nil
			},
		}
		var out bytes.Buffer
		args := []string{"set", "ship v2.1", "--decision", "D-1", "--evidence", "go test ./...", "--accept", "< 3600 s"}
		if err := runGoal(args, &out, d); err != nil {
			t.Fatalf("runGoal: %v", err)
		}
		if repoCalls != 1 {
			t.Errorf("repo seam called %d times; want 1", repoCalls)
		}
		if gotRepo != "repo" || gotTarget != "ship v2.1" || gotDecision != "D-1" || gotEvidence != "go test ./..." || gotAccept != "< 3600 s" {
			t.Errorf("set seam got (%q, %q, %q, %q, %q); want the command line values", gotRepo, gotTarget, gotDecision, gotEvidence, gotAccept)
		}
		if want := "goal G-1 is set: ship v2.1\n"; out.String() != want {
			t.Errorf("output = %q; want %q", out.String(), want)
		}
	})

	t.Run("valid show line", func(t *testing.T) {
		var repoCalls int
		var gotRepo, gotShow string
		d := goalDeps{
			repo: func() (string, error) {
				repoCalls++
				return "repo", nil
			},
			show: func(repo string) (string, error) {
				gotRepo = repo
				gotShow = "goal G-1 (active, set 2026-12-25 10:30)\ntarget: ship v2.1\n"
				return gotShow, nil
			},
		}
		var out bytes.Buffer
		if err := runGoal([]string{"show"}, &out, d); err != nil {
			t.Fatalf("runGoal: %v", err)
		}
		if repoCalls != 1 {
			t.Errorf("repo seam called %d times; want 1", repoCalls)
		}
		if gotRepo != "repo" {
			t.Errorf("show seam got repo %q; want %q", gotRepo, "repo")
		}
		if out.String() != gotShow {
			t.Errorf("output = %q; want %q", out.String(), gotShow)
		}
	})
}

// TestGoalSetFromLinkedWorktree: from a linked worktree the command writes the
// goal into the main worktree's ledger and creates no second ledger.
func TestGoalSetFromLinkedWorktree(t *testing.T) {
	requireGit(t)
	repo := initRepo(t)
	linked := addWorktree(t, repo)

	a := app.New(app.Opts{})
	decision, err := a.AddDecision(repo, "Which goal?", "ship v2", "user", "")
	if err != nil {
		t.Fatalf("AddDecision: %v", err)
	}
	decisionArg := "D-" + strconv.FormatInt(decision, 10)

	t.Chdir(linked)
	var out bytes.Buffer
	args := []string{"set", "ship v2.1", "--decision", decisionArg, "--evidence", "go test ./...", "--accept", "< 3600 s"}
	if err := runGoal(args, &out, realGoalDeps()); err != nil {
		t.Fatalf("runGoal in linked worktree: %v", err)
	}
	if want := "goal G-1 is set: ship v2.1\n"; out.String() != want {
		t.Fatalf("output = %q; want %q", out.String(), want)
	}

	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("open main ledger: %v", err)
	}
	defer l.Close()
	active, ok, err := l.ActiveGoal()
	if err != nil || !ok {
		t.Fatalf("ActiveGoal in main ledger = %+v, %v, %v; want the set goal", active, ok, err)
	}
	if active.Target != "ship v2.1" || active.SetDecision != decision || active.Accept != "< 3600 s" {
		t.Errorf("ActiveGoal = %+v; want the goal set from the linked worktree", active)
	}
	if _, err := os.Stat(filepath.Join(linked, ".anjir2", "ledger.db")); !os.IsNotExist(err) {
		t.Errorf("a second ledger was created in the linked worktree: %v", err)
	}
}
