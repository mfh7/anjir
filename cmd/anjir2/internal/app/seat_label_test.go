package app

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// seatLabelRunner is the herdr runner of the seat-label tests. It answers
// `pane get` with the pane's cwd, records every call, and can refuse the
// rename. No test in this file runs a real herdr.
type seatLabelRunner struct {
	cwd      string
	notFound bool
	renameEr error
	calls    [][]string
}

func (r *seatLabelRunner) Run(_ context.Context, args ...string) (string, error) {
	r.calls = append(r.calls, append([]string(nil), args...))
	if len(args) >= 3 && args[0] == "pane" && args[1] == "get" {
		if r.notFound {
			return "", errors.New("herdr: pane_not_found")
		}
		return `{"result":{"pane":{"pane_id":"` + args[2] + `","cwd":` + testenv.Quote(r.cwd) + `}}}`, nil
	}
	if len(args) == 4 && args[0] == "pane" && args[1] == "rename" {
		if r.renameEr != nil {
			return "", r.renameEr
		}
		return "", nil
	}
	return "", nil
}

// renames returns the pane rename calls, each as pane then label.
func (r *seatLabelRunner) renames() [][2]string {
	var got [][2]string
	for _, c := range r.calls {
		if len(c) == 4 && c[0] == "pane" && c[1] == "rename" {
			got = append(got, [2]string{c[2], c[3]})
		}
	}
	return got
}

// seatLabelLines returns the non-empty stderr lines.
func seatLabelLines(s string) []string {
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// seatLabelApp is an App whose herdr is f and whose HerdrBin never runs.
func seatLabelApp(t *testing.T, f *seatLabelRunner) (*App, *bytes.Buffer) {
	t.Helper()
	var stderr bytes.Buffer
	return New(Opts{Herdr: f, HerdrBin: "/nonexistent/anjir2-tests-must-not-run-herdr", Stderr: &stderr}), &stderr
}

// TestRunLabelsManagerPane: a manager pane that belongs to the repository is
// stored and labelled "manager", without the repository base, with one rename call.
func TestRunLabelsManagerPane(t *testing.T) {
	repo := notifyRepo(t)
	f := &seatLabelRunner{cwd: repo}
	a, stderr := seatLabelApp(t, f)
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	t.Cleanup(func() { l.Close() })

	if _, err := a.rememberManagerPane(context.Background(), a.herdrClient(repo), l, repo, "m1"); err != nil {
		t.Fatalf("rememberManagerPane: %v", err)
	}
	if got, _, err := l.Setting(managerPaneKey); err != nil || got != "m1" {
		t.Fatalf("manager.pane = %q, %v; want m1 stored", got, err)
	}
	want := [2]string{"m1", "manager"}
	if got := f.renames(); len(got) != 1 || got[0] != want {
		t.Fatalf("pane rename calls = %v, want exactly %v", got, want)
	}
	if strings.Contains(f.renames()[0][1], filepath.Base(repo)) {
		t.Fatalf("pane label %q contains the repository base %q", f.renames()[0][1], filepath.Base(repo))
	}
	if lines := seatLabelLines(stderr.String()); len(lines) != 0 {
		t.Fatalf("stderr = %q, want nothing", stderr.String())
	}
}

// TestSetArchitectPaneLabels: `anjir2 set architect.pane` labels a pane of this
// repository, keeps the value and warns once when the pane is of another
// repository, and touches no herdr for an empty value or another key.
func TestSetArchitectPaneLabels(t *testing.T) {
	t.Run("owned pane", func(t *testing.T) {
		repo := notifyRepo(t)
		f := &seatLabelRunner{cwd: repo}
		a, stderr := seatLabelApp(t, f)

		if err := a.Set(repo, architectPaneKey, "w1:p2"); err != nil {
			t.Fatalf("Set: %v", err)
		}
		if v, ok, err := a.Get(repo, architectPaneKey); err != nil || !ok || v != "w1:p2" {
			t.Fatalf("Get = %q, %v, %v; want w1:p2 stored", v, ok, err)
		}
		want := [2]string{"w1:p2", "architect"}
		if got := f.renames(); len(got) != 1 || got[0] != want {
			t.Fatalf("pane rename calls = %v, want exactly %v", got, want)
		}
		if strings.Contains(f.renames()[0][1], filepath.Base(repo)) {
			t.Fatalf("pane label %q contains the repository base %q", f.renames()[0][1], filepath.Base(repo))
		}
		if lines := seatLabelLines(stderr.String()); len(lines) != 0 {
			t.Fatalf("stderr = %q, want nothing", stderr.String())
		}
	})

	t.Run("pane of another repository", func(t *testing.T) {
		repo := notifyRepo(t)
		f := &seatLabelRunner{cwd: notifyRepo(t)}
		a, stderr := seatLabelApp(t, f)

		if err := a.Set(repo, architectPaneKey, "w1:p2"); err != nil {
			t.Fatalf("Set: %v", err)
		}
		if v, ok, err := a.Get(repo, architectPaneKey); err != nil || !ok || v != "w1:p2" {
			t.Fatalf("Get = %q, %v, %v; want w1:p2 stored", v, ok, err)
		}
		if got := f.renames(); len(got) != 0 {
			t.Fatalf("pane rename calls = %v, want none", got)
		}
		lines := seatLabelLines(stderr.String())
		if len(lines) != 1 || !strings.Contains(lines[0], "architect pane not labelled") {
			t.Fatalf("stderr = %q, want one line saying the architect pane was not labelled", stderr.String())
		}
	})

	t.Run("empty value", func(t *testing.T) {
		repo := notifyRepo(t)
		f := &seatLabelRunner{cwd: repo}
		a, _ := seatLabelApp(t, f)

		if err := a.Set(repo, architectPaneKey, "w1:p2"); err != nil {
			t.Fatalf("Set: %v", err)
		}
		f.calls = nil
		if err := a.Set(repo, architectPaneKey, ""); err != nil {
			t.Fatalf("Set of an empty value: %v", err)
		}
		if v, _, err := a.Get(repo, architectPaneKey); err != nil || v != "" {
			t.Fatalf("Get = %q, %v; want an empty value stored", v, err)
		}
		if len(f.calls) != 0 {
			t.Fatalf("herdr calls = %v, want none for an empty value", f.calls)
		}
	})

	t.Run("another key", func(t *testing.T) {
		repo := notifyRepo(t)
		f := &seatLabelRunner{cwd: repo}
		a, _ := seatLabelApp(t, f)

		if err := a.Set(repo, "worker.harness", "pi"); err != nil {
			t.Fatalf("Set: %v", err)
		}
		if len(f.calls) != 0 {
			t.Fatalf("herdr calls = %v, want none for another key", f.calls)
		}
	})
}

// TestSeatLabelRenameFailureWarns: a refused rename leaves the store in place,
// returns no error for either seat, and prints exactly one line.
func TestSeatLabelRenameFailureWarns(t *testing.T) {
	t.Run("manager", func(t *testing.T) {
		repo := notifyRepo(t)
		f := &seatLabelRunner{cwd: repo, renameEr: errors.New("rename refused")}
		a, stderr := seatLabelApp(t, f)
		l, err := ledgerFor(repo)
		if err != nil {
			t.Fatalf("ledgerFor: %v", err)
		}
		t.Cleanup(func() { l.Close() })

		if _, err := a.rememberManagerPane(context.Background(), a.herdrClient(repo), l, repo, "m1"); err != nil {
			t.Fatalf("rememberManagerPane: %v", err)
		}
		if got, _, err := l.Setting(managerPaneKey); err != nil || got != "m1" {
			t.Fatalf("manager.pane = %q, %v; want m1 stored", got, err)
		}
		lines := seatLabelLines(stderr.String())
		if len(lines) != 1 || !strings.Contains(lines[0], "manager pane not labelled") {
			t.Fatalf("stderr = %q, want one line saying the manager pane was not labelled", stderr.String())
		}
	})

	t.Run("architect", func(t *testing.T) {
		repo := notifyRepo(t)
		f := &seatLabelRunner{cwd: repo, renameEr: errors.New("rename refused")}
		a, stderr := seatLabelApp(t, f)

		if err := a.Set(repo, architectPaneKey, "w1:p2"); err != nil {
			t.Fatalf("Set: %v", err)
		}
		if v, ok, err := a.Get(repo, architectPaneKey); err != nil || !ok || v != "w1:p2" {
			t.Fatalf("Get = %q, %v, %v; want w1:p2 stored", v, ok, err)
		}
		lines := seatLabelLines(stderr.String())
		if len(lines) != 1 || !strings.Contains(lines[0], "architect pane not labelled") {
			t.Fatalf("stderr = %q, want one line saying the architect pane was not labelled", stderr.String())
		}
	})
}
