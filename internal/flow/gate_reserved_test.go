package flow

import (
	"context"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// docPaths is the reserved set the app builds for a run in the code-writer
// seat: the paths of the doc-writer.
var docPaths = []Reserved{{Seat: "doc-writer", Globs: []string{"README.md", "docs/**", "CHANGELOG.md", "SECURITY.md"}}}

func reservedReq(scope ...string) Request {
	r := scoped(scope...)
	r.Reserved = docPaths
	return r
}

// TestReservedPathGetsOneFixRoundThenStops: a code-writer run that changes a
// document of the doc-writer is told once to restore it; when it stays, the
// task stops with the scope error that names the doc-writer seat.
func TestReservedPathGetsOneFixRoundThenStops(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	for _, file := range []string{"README.md", "docs/x.md"} {
		e := newEnv(t)
		e.herdr.onRun = e.workerReports("did it")
		e.git.changed = changedSeq([]string{"main.go", file})
		e.herdr.onPrompt = e.workerReportsAgain("still did it")

		id, err := Run(context.Background(), e.deps, e.repo, e.project, reservedReq())
		if err == nil || !strings.Contains(err.Error(), "outside the scope: "+file) || !strings.Contains(err.Error(), file+" belong to the doc-writer seat") {
			t.Fatalf("%s: Run error = %v, want the scope stop naming the doc-writer seat", file, err)
		}
		wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "dispatch", "report", "test", "escalate")
		if len(e.herdr.prompts) != 1 {
			t.Fatalf("%s: fix prompts = %d, want exactly one", file, len(e.herdr.prompts))
		}
		p := e.herdr.prompts[0]
		if !strings.Contains(p, "git checkout main -- '"+file+"'") || !strings.Contains(p, "belong to the doc-writer seat") || !strings.Contains(p, "list the document changes") {
			t.Fatalf("%s: fix prompt = %q", file, p)
		}
		if len(e.git.landed) != 0 {
			t.Fatalf("%s: landed = %v, want nothing landed", file, e.git.landed)
		}
		wantStatus(t, e.led, id, "stopped")
	}
}

// TestReservedPathBeatsADeclaredScope: --scope that covers the document does
// not let a code-writer run change it.
func TestReservedPathBeatsADeclaredScope(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did it")
	e.git.changed = changedSeq([]string{"main.go", "README.md"}, []string{"main.go"})
	e.herdr.onPrompt = e.workerReportsAgain("restored README.md")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reservedReq("main.go", "README.md"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := eventLines(t, e.led, id, "test"); len(got) != 2 || got[0] != "scope: fail: README.md" {
		t.Fatalf("test events = %q, want the scope failure of README.md first", got)
	}
	wantStatus(t, e.led, id, "done")
}

// TestChangeInsideScopeOutsideDocPathsPasses: a path in the scope that no other
// seat owns passes the gate without a fix round.
func TestChangeInsideScopeOutsideDocPathsPasses(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did it")
	e.git.changed = changedSeq([]string{"internal/a.go", "docsmith/b.go"})

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reservedReq("internal/", "docsmith/"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(e.herdr.prompts) != 0 {
		t.Fatalf("fix prompts = %d, want none", len(e.herdr.prompts))
	}
	wantStatus(t, e.led, id, "done")
}

// TestDocWriterRunMayChangeItsOwnPaths: a run in the doc-writer seat has no
// reserved paths of its own, so README.md passes.
func TestDocWriterRunMayChangeItsOwnPaths(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("wrote the docs")
	e.git.changed = changedSeq([]string{"README.md", "docs/x.md"})
	req := scoped("README.md", "docs/")
	req.Seat = "doc-writer"

	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(e.herdr.prompts) != 0 {
		t.Fatalf("fix prompts = %d, want none", len(e.herdr.prompts))
	}
	wantStatus(t, e.led, id, "done")
}

// TestDocReviewerPromptCarriesTheHumanizerRule: the reviewer prompt the flow
// builds for the doc-writer's reviewer holds the seat's text rule, which blocks a missing
// humanizer or antislop pass, since the flow does not load the skill file.
func TestDocReviewerPromptCarriesTheHumanizerRule(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	seat, ok := config.Project{}.Seat("doc-reviewer")
	if !ok {
		t.Fatal("doc-reviewer seat is missing")
	}
	prompt := reviewerPrompt(seat.PromptProfile(), seat.TextRule, "write the docs", promptAgent("/bin/anjir2", "T-1"), "main", nil, "")
	for _, want := range []string{"You are Doc Reviewer on this team.", "the verdict is BLOCKING", "with humanizer", "Use antislop after for this session."} {
		if !strings.Contains(prompt, want) {
			t.Errorf("reviewer prompt lacks %q", want)
		}
	}
}
