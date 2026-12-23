package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// noBriefRoundRepo makes the briefSetup repository with a tracked directory
// holding a file, a tracked symlink to that file and a careful seat whose
// minimum tier is reviewed.
func noBriefRoundRepo(t *testing.T) (*App, string, *bool) {
	t.Helper()
	a, repo, _, ran := briefSetup(t, Opts{}, "", nil)
	project := filepath.Join(repo, ".anjir2", "project.toml")
	data, err := os.ReadFile(project)
	if err != nil {
		t.Fatal(err)
	}
	extra := "\n[seats.careful]\nposition = \"Careful\"\nduties = \"write carefully\"\ndoes = \"write\"\ntier = \"reviewed\"\nharness = \"pi\"\nmodel = \"test/model\"\n"
	if err := os.WriteFile(project, append(data, []byte(extra)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "dir", "file.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("dir/file.txt", filepath.Join(repo, "link")); err != nil {
		t.Fatal(err)
	}
	archGit(t, repo, "add", "-A")
	archGit(t, repo, "commit", "-m", "no-brief-round fixtures")
	return a, repo, ran
}

// TestNoBriefRoundAppRefusals: App.Run refuses a --no-brief-round run whose
// scope is a tracked directory or a symlink, and one whose seat raises the
// tier, before any ledger row or agent is recorded; the helper accepts a
// tracked file and a path that does not exist yet.
func TestNoBriefRoundAppRefusals(t *testing.T) {
	for _, tc := range []struct {
		name string
		req  flow.Request
		want string
	}{
		{
			"tracked directory",
			flow.Request{Title: "T", Prompt: "work", NoBriefRound: true, Scope: []string{"dir"}},
			"run: --no-brief-round needs one regular file as its scope path: dir is not one",
		},
		{
			"symlink",
			flow.Request{Title: "T", Prompt: "work", NoBriefRound: true, Scope: []string{"link"}},
			"run: --no-brief-round needs one regular file as its scope path: link is not one",
		},
		{
			"seat raises the tier",
			flow.Request{Title: "T", Prompt: "work", NoBriefRound: true, Scope: []string{"base.txt"}, Seat: "careful"},
			"run: --no-brief-round needs the one-shot tier: seat careful raises it to reviewed",
		},
		{
			"two scope paths",
			flow.Request{Title: "T", Prompt: "work", NoBriefRound: true, Scope: []string{"base.txt", "dir/file.txt"}},
			"run: --no-brief-round takes exactly one --scope path: the one file the change touches",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, repo, ran := noBriefRoundRepo(t)
			before := taskCount(t, repo)
			id, err := a.Run(context.Background(), repo, tc.req)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("Run error = %v, want %q", err, tc.want)
			}
			if id != "" || *ran || taskCount(t, repo) != before {
				t.Fatalf("refused run left id %q, ran %v, tasks %d (want %d)", id, *ran, taskCount(t, repo), before)
			}
		})
	}

	t.Run("helper accepts a tracked file and a new path", func(t *testing.T) {
		_, repo, _ := noBriefRoundRepo(t)
		p, err := config.Load(repo)
		if err != nil {
			t.Fatalf("config.Load: %v", err)
		}
		for _, scope := range [][]string{{"base.txt"}, {"new.go"}} {
			req := flow.Request{NoBriefRound: true, Scope: scope}
			if err := refuseNoBriefRound(repo, p, req); err != nil {
				t.Errorf("refuseNoBriefRound(%q) = %v, want nil", scope, err)
			}
		}
	})
}

// TestNoBriefRoundLane: briefLane leaves the brief lane empty for a
// --no-brief-round run and still refuses a repeated title that stopped on a
// blocking brief.
func TestNoBriefRoundLane(t *testing.T) {
	t.Run("no brief lane", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		e.p.Seats = map[string]config.SeatOverride{
			"brief-reviewer": {Harness: "claude", Model: "m1"},
		}
		req := flow.Request{Title: "One", Prompt: "work", Harness: "pi", Model: "m2", ReviewerSeat: "code-reviewer", NoBriefRound: true}
		got, err := e.a.briefLane(context.Background(), e.l, e.p, req)
		if err != nil {
			t.Fatalf("briefLane: %v", err)
		}
		if got.BriefReviewer != (flow.Lane{}) || len(got.BriefAlts) != 0 {
			t.Fatalf("BriefReviewer = %+v, BriefAlts = %+v; want no brief lane", got.BriefReviewer, got.BriefAlts)
		}
	})

	t.Run("blocked same title refused", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		id := stoppedBrief(t, e.l, "Same")
		req := flow.Request{Title: "Same", Prompt: "work", NoBriefRound: true}
		_, err := e.a.briefLane(context.Background(), e.l, e.p, req)
		if err == nil || !strings.Contains(err.Error(), "has the same title") {
			t.Fatalf("briefLane error = %v, want the repeated-title refusal", err)
		}
		if want := repeatRefusal(id); err.Error() != want {
			t.Fatalf("briefLane error = %q, want %q", err, want)
		}
	})
}
