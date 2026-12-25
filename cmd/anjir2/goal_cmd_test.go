package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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
			end: func(repo, verb, decision string) (string, error) {
				t.Fatalf("end seam was called on a usage error: %q %q %q", repo, verb, decision)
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
		{"goal stop", []string{"stop"}, usageGoal},
		{"show extra", []string{"show", "extra"}, usageGoalShow},
		{"set without positional", []string{"set"}, usageGoalSet},
		{"set two positionals", []string{"set", "a", "b", "--decision", "D-1"}, usageGoalSet},
		{"set missing decision", []string{"set", "a"}, usageGoalSet},
		{"set empty decision", []string{"set", "a", "--decision", ""}, usageGoalSet},
		{"set unknown flag", []string{"set", "a", "--decision", "D-1", "--nope"}, usageGoalSet},
		{"done missing decision", []string{"done"}, usageGoalDone},
		{"done blank decision", []string{"done", "--decision", "  "}, usageGoalDone},
		{"done positional", []string{"done", "D-1"}, usageGoalDone},
		{"done unknown flag", []string{"done", "--decision", "D-1", "--nope"}, usageGoalDone},
		{"clear missing decision", []string{"clear"}, usageGoalClear},
		{"clear blank decision", []string{"clear", "--decision", ""}, usageGoalClear},
		{"clear positional", []string{"clear", "D-1"}, usageGoalClear},
		{"clear unknown flag", []string{"clear", "--decision", "D-1", "--nope"}, usageGoalClear},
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

	t.Run("show without a line end", func(t *testing.T) {
		d := goalDeps{
			repo: func() (string, error) { return "repo", nil },
			show: func(repo string) (string, error) { return "no goal is set", nil },
		}
		var out bytes.Buffer
		if err := runGoal([]string{"show"}, &out, d); err != nil {
			t.Fatalf("runGoal: %v", err)
		}
		if want := "no goal is set\n"; out.String() != want {
			t.Errorf("output = %q; want %q", out.String(), want)
		}
	})

	t.Run("usage lists all four subcommands", func(t *testing.T) {
		for _, want := range []string{usageGoalSet, usageGoalShow, usageGoalDone, usageGoalClear} {
			if !strings.Contains(usageGoal, want) {
				t.Errorf("usageGoal lacks %q:\n%s", want, usageGoal)
			}
		}
	})
}

// TestGoalEndCommandUsage: a valid done or clear line passes repo, verb and
// decision to the end seam and prints its line with one newline.
func TestGoalEndCommandUsage(t *testing.T) {
	for _, c := range []struct {
		verb string
		line string
	}{
		{"done", "goal G-1 is done: ship v2.1"},
		{"clear", "goal G-1 is cleared: ship v2.1"},
	} {
		t.Run(c.verb, func(t *testing.T) {
			var repoCalls int
			var gotRepo, gotVerb, gotDecision string
			d := goalDeps{
				repo: func() (string, error) {
					repoCalls++
					return "repo", nil
				},
				end: func(repo, verb, decision string) (string, error) {
					gotRepo, gotVerb, gotDecision = repo, verb, decision
					return c.line, nil
				},
			}
			var out bytes.Buffer
			if err := runGoal([]string{c.verb, "--decision", "D-1"}, &out, d); err != nil {
				t.Fatalf("runGoal: %v", err)
			}
			if repoCalls != 1 {
				t.Errorf("repo seam called %d times; want 1", repoCalls)
			}
			if gotRepo != "repo" || gotVerb != c.verb || gotDecision != "D-1" {
				t.Errorf("end seam got (%q, %q, %q); want (repo, %q, D-1)", gotRepo, gotVerb, gotDecision, c.verb)
			}
			if want := c.line + "\n"; out.String() != want {
				t.Errorf("output = %q; want %q", out.String(), want)
			}
		})
	}
}

// TestGoalCheckCommandUsage: an argument to `goal check` returns its usage and
// touches no seam; the valid line passes the repository to the check seam and
// prints the returned line with one line end.
func TestGoalCheckCommandUsage(t *testing.T) {
	t.Run("argument", func(t *testing.T) {
		d := goalDeps{
			repo: func() (string, error) {
				t.Fatal("repo seam was called on a usage error")
				return "", nil
			},
			check: func(repo string) (string, error) {
				t.Fatalf("check seam was called on a usage error: %q", repo)
				return "", nil
			},
		}
		var out bytes.Buffer
		err := runGoal([]string{"check", "extra"}, &out, d)
		if err == nil || err.Error() != usageGoalCheck {
			t.Fatalf("runGoal(check extra) error = %v; want %q", err, usageGoalCheck)
		}
		if out.Len() != 0 {
			t.Errorf("output on a usage error = %q; want empty", out.String())
		}
	})

	t.Run("valid line", func(t *testing.T) {
		var repoCalls int
		var gotRepo string
		wantLine := "goal G-1 check: met: 12 (accept: < 3600 s) at 3da8ab2"
		d := goalDeps{
			repo: func() (string, error) {
				repoCalls++
				return "repo", nil
			},
			check: func(repo string) (string, error) {
				gotRepo = repo
				return wantLine, nil
			},
		}
		var out bytes.Buffer
		if err := runGoal([]string{"check"}, &out, d); err != nil {
			t.Fatalf("runGoal: %v", err)
		}
		if repoCalls != 1 {
			t.Errorf("repo seam called %d times; want 1", repoCalls)
		}
		if gotRepo != "repo" {
			t.Errorf("check seam got repo %q; want %q", gotRepo, "repo")
		}
		if want := wantLine + "\n"; out.String() != want {
			t.Errorf("output = %q; want %q", out.String(), want)
		}
	})
}

// TestGoalCheckAfterFlag: `goal check --after T-12` passes the repository and
// the task to the checkAfter seam and prints the returned line with one line
// end; a blank or invalid --after is a usage error before the repo lookup, and
// a plain check still uses the check seam.
func TestGoalCheckAfterFlag(t *testing.T) {
	t.Run("valid after", func(t *testing.T) {
		var repoCalls int
		var gotRepo, gotTask string
		wantLine := "goal G-1 check after T-12: met: 12 (accept: < 3600 s) at 3da8ab2"
		d := goalDeps{
			repo: func() (string, error) {
				repoCalls++
				return "repo", nil
			},
			check: func(repo string) (string, error) {
				t.Fatalf("check seam was called with --after: %q", repo)
				return "", nil
			},
			checkAfter: func(repo, task string) (string, error) {
				gotRepo, gotTask = repo, task
				return wantLine + "\n", nil
			},
		}
		var out bytes.Buffer
		if err := runGoal([]string{"check", "--after", "T-12"}, &out, d); err != nil {
			t.Fatalf("runGoal: %v", err)
		}
		if repoCalls != 1 {
			t.Errorf("repo seam called %d times; want 1", repoCalls)
		}
		if gotRepo != "repo" || gotTask != "T-12" {
			t.Errorf("checkAfter seam got (%q, %q); want (repo, T-12)", gotRepo, gotTask)
		}
		if want := wantLine + "\n"; out.String() != want {
			t.Errorf("output = %q; want %q", out.String(), want)
		}
	})

	for _, c := range []struct {
		name string
		args []string
	}{
		{"after without value", []string{"check", "--after"}},
		{"after blank value", []string{"check", "--after", ""}},
		{"after invalid id", []string{"check", "--after", "x"}},
		{"after and positional", []string{"check", "--after", "T-12", "extra"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := goalDeps{
				repo: func() (string, error) {
					t.Fatal("repo seam was called on a usage error")
					return "", nil
				},
				check: func(repo string) (string, error) {
					t.Fatalf("check seam was called on a usage error: %q", repo)
					return "", nil
				},
				checkAfter: func(repo, task string) (string, error) {
					t.Fatalf("checkAfter seam was called on a usage error: %q %q", repo, task)
					return "", nil
				},
			}
			var out bytes.Buffer
			err := runGoal(c.args, &out, d)
			if err == nil || err.Error() != usageGoalCheck {
				t.Fatalf("runGoal(%v) error = %v; want %q", c.args, err, usageGoalCheck)
			}
			if out.Len() != 0 {
				t.Errorf("output on a usage error = %q; want empty", out.String())
			}
		})
	}

	t.Run("plain check uses check seam", func(t *testing.T) {
		var gotRepo string
		wantLine := "goal G-1 check: met: 12 (accept: < 3600 s) at 3da8ab2"
		d := goalDeps{
			repo: func() (string, error) { return "repo", nil },
			check: func(repo string) (string, error) {
				gotRepo = repo
				return wantLine, nil
			},
			checkAfter: func(repo, task string) (string, error) {
				t.Fatalf("checkAfter seam was called without --after: %q %q", repo, task)
				return "", nil
			},
		}
		var out bytes.Buffer
		if err := runGoal([]string{"check"}, &out, d); err != nil {
			t.Fatalf("runGoal: %v", err)
		}
		if gotRepo != "repo" {
			t.Errorf("check seam got repo %q; want repo", gotRepo)
		}
		if want := wantLine + "\n"; out.String() != want {
			t.Errorf("output = %q; want %q", out.String(), want)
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
	if err := runGoal(args, &out, realGoalDeps(context.Background())); err != nil {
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
