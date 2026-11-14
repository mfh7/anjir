package herdr

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ownerRunner answers "pane get" with the cwd it is given (or with getErr) and
// every other call with an ok reply. It records every call, so a test can see
// whether anything was typed into a pane.
type ownerRunner struct {
	cwd    string
	getErr error
	calls  [][]string
}

func (f *ownerRunner) Run(ctx context.Context, args ...string) (string, error) {
	f.calls = append(f.calls, args)
	if len(args) >= 2 && args[0] == "pane" && args[1] == "layout" {
		return `{"result":{"layout":{"panes":[` +
			`{"pane_id":"anchor","rect":{"x":0,"y":0,"width":100,"height":100}},` +
			`{"pane_id":"b1","rect":{"x":0,"y":0,"width":100,"height":100}}]}}}`, nil
	}
	if len(args) >= 2 && args[0] == "pane" && args[1] == "split" {
		return `{"result":{"pane":{"pane_id":"b1"}}}`, nil
	}
	if len(args) >= 3 && args[0] == "pane" && args[1] == "get" {
		if f.getErr != nil {
			return "", f.getErr
		}
		return fmt.Sprintf(`{"result":{"pane":{"pane_id":%q,"cwd":%q,"agent_status":"idle"}}}`, args[2], f.cwd), nil
	}
	return `{"result":{"type":"ok"}}`, nil
}

// paneCwdRunner answers "pane get" with a reply that carries both the shell's
// cwd and the agent's foreground_cwd, and every other call with an ok reply.
// It records every call, as ownerRunner does.
type paneCwdRunner struct {
	shellCwd      string
	foregroundCwd string
	calls         [][]string
}

func (f *paneCwdRunner) Run(ctx context.Context, args ...string) (string, error) {
	f.calls = append(f.calls, args)
	if len(args) >= 3 && args[0] == "pane" && args[1] == "get" {
		return fmt.Sprintf(`{"result":{"pane":{"pane_id":%q,"cwd":%q,"foreground_cwd":%q,"agent_status":"idle"}}}`,
			args[2], f.shellCwd, f.foregroundCwd), nil
	}
	return `{"result":{"type":"ok"}}`, nil
}

// typed reports the calls that send something into a pane: anything that is
// not a read ("pane get" is the owner check's own read, "pane read" a screen read).
func (f *ownerRunner) typed() [][]string {
	var out [][]string
	for _, c := range f.calls {
		if len(c) >= 2 && c[0] == "pane" && (c[1] == "get" || c[1] == "read") {
			continue
		}
		out = append(out, c)
	}
	return out
}

// resolverMap is a fake resolver: each directory maps to its main worktree.
// A directory not in the map is not a git repository. It counts its calls.
type resolverMap struct {
	mains map[string]string
	calls int
}

func (r *resolverMap) resolve(dir string) (string, error) {
	r.calls++
	if main, ok := r.mains[dir]; ok {
		return main, nil
	}
	return "", fmt.Errorf("fatal: not a git repository: %s", dir)
}

// ownedFixture returns an Owned for repo, the fake runner that reports cwd for
// the pane, and the warnings it collects.
func ownedFixture(t *testing.T, repo string, cwd string, mains map[string]string) (*Owned, *ownerRunner, *resolverMap, *[]string) {
	t.Helper()
	f := &ownerRunner{cwd: cwd}
	res := &resolverMap{mains: mains}
	var warnings []string
	o := NewOwned(New(f), repo, res.resolve, func(msg string) { warnings = append(warnings, msg) })
	return o, f, res, &warnings
}

// sendMethods are the typing methods of Owned, each called with a pane.
var sendMethods = []struct {
	name string
	call func(o *Owned, pane string) error
}{
	{"Prompt", func(o *Owned, pane string) error { return o.Prompt(context.Background(), pane, "hi") }},
	{"SendKeys", func(o *Owned, pane string) error { return o.SendKeys(context.Background(), pane, "enter") }},
	{"Notify", func(o *Owned, pane string) error { return o.Notify(context.Background(), pane, "hi") }},
	{"Interrupt", func(o *Owned, pane string) error { return o.Interrupt(context.Background(), pane) }},
	{"RunCommand", func(o *Owned, pane string) error {
		return o.RunCommand(context.Background(), pane, []string{"anjir2", "board"})
	}},
}

func TestOwnedMatchingPaneTypes(t *testing.T) {
	main := t.TempDir()
	wt := filepath.Join(main, "worktree")
	mains := map[string]string{main: main, wt: main}
	for _, m := range sendMethods {
		t.Run(m.name, func(t *testing.T) {
			o, f, _, warnings := ownedFixture(t, main, wt, mains)
			if err := m.call(o, "p1"); err != nil {
				t.Fatalf("%s on a matching pane: %v", m.name, err)
			}
			if got := f.typed(); len(got) != 1 {
				t.Fatalf("%s on a matching pane typed %d calls, want 1: %v", m.name, len(got), got)
			}
			if len(*warnings) != 0 {
				t.Fatalf("a matching pane warned: %v", *warnings)
			}
		})
	}
}

func TestOwnedNonMatchingPaneTypesNothing(t *testing.T) {
	main := t.TempDir()
	other := t.TempDir()
	mains := map[string]string{main: main, other: other}
	for _, m := range sendMethods {
		t.Run(m.name, func(t *testing.T) {
			o, f, _, _ := ownedFixture(t, main, other, mains)
			err := m.call(o, "p1")
			if err == nil {
				t.Fatalf("%s on a pane of another repo: want an error", m.name)
			}
			if !strings.Contains(err.Error(), "not in repo") {
				t.Fatalf("error %q does not say the pane is in another repo", err)
			}
			if got := f.typed(); len(got) != 0 {
				t.Fatalf("%s on a pane of another repo typed %v, want nothing", m.name, got)
			}
		})
	}
}

func TestOwnedUnreadableCwdTypesNothing(t *testing.T) {
	main := t.TempDir()
	mains := map[string]string{main: main}
	cases := []struct {
		name   string
		cwd    string
		getErr error
	}{
		{"read error", main, errors.New("herdr: socket closed")},
		{"unknown pane", main, errors.New("herdr: pane_not_found")},
		{"empty cwd", "", nil},
	}
	for _, c := range cases {
		for _, m := range sendMethods {
			t.Run(c.name+"/"+m.name, func(t *testing.T) {
				o, f, _, _ := ownedFixture(t, main, c.cwd, mains)
				f.getErr = c.getErr
				if err := m.call(o, "p1"); err == nil {
					t.Fatalf("%s with %s: want an error", m.name, c.name)
				}
				if got := f.typed(); len(got) != 0 {
					t.Fatalf("%s with %s typed %v, want nothing", m.name, c.name, got)
				}
			})
		}
	}
}

func TestOwnedUnresolvableCwdTypesNothing(t *testing.T) {
	main := t.TempDir()
	notRepo := t.TempDir()
	o, f, _, _ := ownedFixture(t, main, notRepo, map[string]string{main: main})
	if err := o.Prompt(context.Background(), "p1", "hi"); err == nil {
		t.Fatal("Prompt in a cwd that is not a git repository: want an error")
	}
	if got := f.typed(); len(got) != 0 {
		t.Fatalf("typed %v into a pane that is not in a repository", got)
	}
}

func TestOwnedUnresolvableRepoTypesNothing(t *testing.T) {
	main := t.TempDir()
	// The repository itself does not resolve, so no pane can be shown to belong to it.
	o, f, _, _ := ownedFixture(t, filepath.Join(main, "missing"), main, map[string]string{main: main})
	if err := o.Prompt(context.Background(), "p1", "hi"); err == nil {
		t.Fatal("Prompt with an unresolvable repository: want an error")
	}
	if got := f.typed(); len(got) != 0 {
		t.Fatalf("typed %v with an unresolvable repository", got)
	}
}

// TestOwnedSymlinkedPathsCompareResolved checks the compare: the resolver
// returns a symbolic link on one side and the real directory on the other, and
// they still name the same worktree.
func TestOwnedSymlinkedPathsCompareResolved(t *testing.T) {
	target := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	// The fake resolver returns each path as given, so one side is the link
	// and the other the real directory; they must still compare equal.
	mains := map[string]string{target: target, link: link}
	cases := []struct {
		name, repo, cwd string
	}{
		{"cwd through the link", target, link},
		{"repository through the link", link, target},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o, f, _, _ := ownedFixture(t, c.repo, c.cwd, mains)
			if err := o.Prompt(context.Background(), "p1", "hi"); err != nil {
				t.Fatalf("Prompt: %v", err)
			}
			if got := f.typed(); len(got) != 1 {
				t.Fatalf("typed %d calls, want 1", len(got))
			}
		})
	}
}

// TestOwnedWarnsOncePerPaneAndRepo checks that a refused pane is reported once,
// however many sends it refuses, and that a second pane gets its own warning.
func TestOwnedWarnsOncePerPaneAndRepo(t *testing.T) {
	main := t.TempDir()
	other := t.TempDir()
	mains := map[string]string{main: main, other: other}
	o, _, _, warnings := ownedFixture(t, main, other, mains)
	for i := 0; i < 5; i++ {
		if err := o.Prompt(context.Background(), "p1", "hi"); err == nil {
			t.Fatal("refused pane: want an error on every call")
		}
	}
	if len(*warnings) != 1 {
		t.Fatalf("5 refused sends to one pane gave %d warnings, want 1: %v", len(*warnings), *warnings)
	}
	if err := o.SendKeys(context.Background(), "p2", "enter"); err == nil {
		t.Fatal("second refused pane: want an error")
	}
	if len(*warnings) != 2 {
		t.Fatalf("a second pane gave %d warnings in total, want 2: %v", len(*warnings), *warnings)
	}
	if !strings.Contains((*warnings)[1], "p2") {
		t.Fatalf("second warning %q does not name the second pane", (*warnings)[1])
	}
}

// TestOwnedReadsAreNotChecked: reads pass through on a pane of another repo,
// and the resolver is never asked about them.
func TestOwnedReadsAreNotChecked(t *testing.T) {
	main := t.TempDir()
	other := t.TempDir()
	o, f, res, warnings := ownedFixture(t, main, other, map[string]string{main: main, other: other})
	ctx := context.Background()
	if _, err := o.Read(ctx, "p1", 5); err != nil {
		t.Fatalf("Read on a pane of another repo: %v", err)
	}
	if _, err := o.ReadANSI(ctx, "p1", 5); err != nil {
		t.Fatalf("ReadANSI on a pane of another repo: %v", err)
	}
	if _, err := o.PaneState(ctx, "p1"); err != nil {
		t.Fatalf("PaneState on a pane of another repo: %v", err)
	}
	if _, err := o.PaneSession(ctx, "p1"); err != nil {
		t.Fatalf("PaneSession on a pane of another repo: %v", err)
	}
	if res.calls != 0 {
		t.Fatalf("reads asked the resolver %d times, want 0", res.calls)
	}
	if len(*warnings) != 0 {
		t.Fatalf("reads warned: %v", *warnings)
	}
	if got := f.typed(); len(got) != 0 {
		t.Fatalf("reads typed %v, want nothing", got)
	}
}

// TestOwnedBoardPaneTypesWhenOwned: a board of this repository is split and
// typed; the new pane is the one that gets the board command.
func TestOwnedBoardPaneTypesWhenOwned(t *testing.T) {
	main := t.TempDir()
	o, f, _, _ := ownedFixture(t, main, main, map[string]string{main: main})
	o.WorkerColumn = "anchor"
	if _, err := o.NewBoardPane(context.Background(), []string{"anjir2", "board"}, 10); err != nil {
		t.Fatalf("NewBoardPane of this repository: %v", err)
	}
	var sawRun bool
	for _, c := range f.calls {
		if len(c) >= 3 && c[0] == "pane" && c[1] == "run" && c[2] == "b1" {
			sawRun = true
		}
	}
	if !sawRun {
		t.Fatalf("the board command was not typed into the new pane: %v", f.calls)
	}
}

// TestOwnedBoardPaneRefusedTypesAndSplitsNothing: with the repository unresolvable (a stale
// manager of another repo), the board is neither split nor typed.
func TestOwnedBoardPaneRefusedTypesAndSplitsNothing(t *testing.T) {
	main := t.TempDir()
	other := t.TempDir()
	o, f, _, warnings := ownedFixture(t, main, other, map[string]string{main: main, other: other})
	o.WorkerColumn = "anchor"
	if _, err := o.NewBoardPane(context.Background(), []string{"anjir2", "board"}, 10); err == nil {
		t.Fatal("NewBoardPane in a pane of another repo: want an error")
	}
	for _, c := range f.calls {
		if len(c) >= 2 && c[0] == "pane" && (c[1] == "split" || c[1] == "run") {
			t.Fatalf("a refused board split or typed: %v", c)
		}
	}
	if len(*warnings) != 1 {
		t.Fatalf("refused board gave %d warnings, want 1", len(*warnings))
	}
}

// TestOwnedChecksForegroundCwd: the owner check uses the directory of the agent
// (foreground_cwd), not the shell's start directory (cwd). The shell and the
// agent may sit in different repositories; each case names which one counts.
func TestOwnedChecksForegroundCwd(t *testing.T) {
	repoA := t.TempDir()
	repoB := t.TempDir()
	mains := map[string]string{repoA: repoA, repoB: repoB}
	cases := []struct {
		name       string
		repo       string
		shellCwd   string
		foreground string
		accepted   bool
	}{
		// The architect case: the shell started in repo B, the agent runs in repo A.
		{"shell in another repo, agent in this repo is accepted", repoA, repoB, repoA, true},
		// The reverse: the shell started in this repo, the agent runs in another repo.
		{"shell in this repo, agent in another repo is refused", repoA, repoA, repoB, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &paneCwdRunner{shellCwd: c.shellCwd, foregroundCwd: c.foreground}
			res := &resolverMap{mains: mains}
			var warnings []string
			o := NewOwned(New(f), c.repo, res.resolve, func(msg string) { warnings = append(warnings, msg) })
			err := o.Prompt(context.Background(), "w8:pEX", "hi")
			typed := 0
			for _, call := range f.calls {
				if len(call) >= 2 && call[0] == "pane" && (call[1] == "get" || call[1] == "read") {
					continue
				}
				typed++
			}
			if c.accepted {
				if err != nil {
					t.Fatalf("Prompt: %v, want accepted", err)
				}
				if typed != 1 {
					t.Fatalf("accepted send typed %d calls, want 1", typed)
				}
				return
			}
			if err == nil {
				t.Fatal("Prompt: want refused")
			}
			if typed != 0 {
				t.Fatalf("refused send typed %d calls, want 0", typed)
			}
			if len(warnings) != 1 {
				t.Fatalf("refused send gave %d warnings, want 1", len(warnings))
			}
		})
	}
}
