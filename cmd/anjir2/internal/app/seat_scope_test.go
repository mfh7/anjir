package app

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// TestRunRefusesScopeOfAnotherSeat: a --scope entry inside the paths of another
// write seat fails the run at launch, naming the entries, the seat that owns
// them and the cure, and it leaves no task row and no worktree behind.
func TestRunRefusesScopeOfAnotherSeat(t *testing.T) {
	isolateHome(t)
	repo := archRepo(t)
	// The refusal lands before the manager pane is read, so no herdr runs.
	t.Setenv("HERDR_PANE_ID", "")
	a := New(Opts{
		Stderr:            io.Discard,
		Herdr:             &archHerdr{},
		HerdrBin:          "/nonexistent/anjir2-tests-must-not-run-herdr",
		NoBoard:           true,
		NoWatchdog:        true,
		SkipOverrideGuard: true,
	})
	_, err := a.Run(context.Background(), repo, flow.Request{
		Title:  "Scope",
		Prompt: "work",
		Scope:  []string{"internal/x.go", "README.md", "docs/a.md"},
	})
	want := "scope: README.md, docs/a.md belongs to the doc-writer seat; this run is in the code-writer seat. Drop it from --scope and give that change to a ticket of the doc-writer seat (--seat doc-writer)"
	if err == nil || err.Error() != want {
		t.Fatalf("Run error = %v, want %q", err, want)
	}

	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	tasks, err := l.Tasks()
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 0 {
		t.Fatalf("tasks after a refused run = %+v, want none", tasks)
	}
	p, err := config.Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(p.WorktreesDir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("worktrees after a refused run = %d, want none", len(entries))
	}
}

// TestRunScopeInsideOwnSeatLaunches: a doc-writer run that declares the
// document it writes meets no scope refusal.
func TestRunScopeInsideOwnSeatLaunches(t *testing.T) {
	isolateHome(t)
	e := seatEnv(t)
	e.req.Seat = "doc-writer"
	e.req.Scope = []string{"README.md"}
	got, err := e.resolve(t)
	if err != nil {
		t.Fatalf("resolveRequest refused a scope of the running seat: %v", err)
	}
	if len(got.Scope) != 1 || got.Scope[0] != "README.md" {
		t.Fatalf("Scope = %v, want README.md kept", got.Scope)
	}
	if len(got.Reserved) != 0 {
		t.Fatalf("Reserved = %+v, want none in the doc-writer seat", got.Reserved)
	}
}

// TestRunScopeWithoutReservedOverlapLaunches: a scope with nothing of another
// seat in it starts, whether it names a file, a directory that only contains
// reserved paths, or nothing at all. The reserved paths stay reserved.
func TestRunScopeWithoutReservedOverlapLaunches(t *testing.T) {
	isolateHome(t)
	for _, c := range []struct {
		name  string
		scope []string
	}{
		{"a file outside every seat", []string{"internal/x.go"}},
		{"a directory that holds no glob", []string{"cmd/"}},
		{"no scope at all", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := seatEnv(t)
			e.req.Scope = c.scope
			got, err := e.resolve(t)
			if err != nil {
				t.Fatalf("resolveRequest with scope %v: %v", c.scope, err)
			}
			if len(got.Reserved) != 1 || got.Reserved[0].Seat != "doc-writer" {
				t.Fatalf("Reserved = %+v, want the doc-writer paths kept", got.Reserved)
			}
		})
	}
}

// TestRunScopeRefusalGroupsPerSeat: an entry of each of two write seats is one
// refusal with a line per seat, in --scope order.
func TestRunScopeRefusalGroupsPerSeat(t *testing.T) {
	isolateHome(t)
	e := seatEnv(t)
	e.p.Seats["guide-writer"] = config.SeatOverride{
		Position: "Guide Writer", Duties: "writes the guide", Does: "write", Paths: []string{"guide/**"},
	}
	err := checkScopeReserved([]string{"guide/a.md", "README.md", "guide/b.md"}, "code-writer",
		reservedPaths(e.p, "code-writer"))
	if err == nil {
		t.Fatal("checkScopeReserved accepted entries of two other seats")
	}
	want := "scope: guide/a.md, guide/b.md belongs to the guide-writer seat; this run is in the code-writer seat. Drop it from --scope and give that change to a ticket of the guide-writer seat (--seat guide-writer)\n" +
		"scope: README.md belongs to the doc-writer seat; this run is in the code-writer seat. Drop it from --scope and give that change to a ticket of the doc-writer seat (--seat doc-writer)"
	if err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
	if strings.Contains(err.Error(), "internal/") {
		t.Fatalf("error = %q, want no entry of the running seat", err.Error())
	}
}
