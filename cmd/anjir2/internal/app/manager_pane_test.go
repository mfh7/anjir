package app

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// storeRunner answers `pane get` as herdr does for one pane: with the cwd it
// is given, or as an unknown pane. Any other call is a test failure, since
// storing the manager pane types no text. `pane rename` is the one accepted
// write: a stored pane is labelled.
type storeRunner struct {
	cwd      string
	notFound bool
	t        *testing.T
}

func (r storeRunner) Run(_ context.Context, args ...string) (string, error) {
	if len(args) >= 3 && args[0] == "pane" && args[1] == "get" {
		if r.notFound {
			return "", errors.New("herdr: pane_not_found")
		}
		return `{"result":{"pane":{"pane_id":"` + args[2] + `","cwd":` + testenv.Quote(r.cwd) + `}}}`, nil
	}
	if len(args) == 4 && args[0] == "pane" && args[1] == "rename" {
		return "", nil
	}
	r.t.Errorf("unexpected herdr call while storing the manager pane: %v", args)
	return "", nil
}

// TestRememberManagerPaneStoresOnlyAnOwnPane: run stores manager.pane only when
// its own pane passes the owner check. A pane of another repository, or one
// herdr does not know, leaves the setting as it was and prints one line; a pane
// of this repository is stored.
func TestRememberManagerPaneStoresOnlyAnOwnPane(t *testing.T) {
	repo := notifyRepo(t)
	other := notifyRepo(t)
	ctx := context.Background()
	cases := []struct {
		name     string
		cwd      string
		notFound bool
		stored   bool
	}{
		{"pane of another repository", other, false, false},
		{"unknown pane", repo, true, false},
		{"pane of this repository", repo, false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l, err := ledgerFor(repo)
			if err != nil {
				t.Fatalf("ledgerFor: %v", err)
			}
			t.Cleanup(func() { l.Close() })
			if err := l.SetSetting(managerPaneKey, "old-pane"); err != nil {
				t.Fatalf("SetSetting: %v", err)
			}
			var stderr bytes.Buffer
			a := New(Opts{Herdr: storeRunner{cwd: c.cwd, notFound: c.notFound, t: t}, Stderr: &stderr})

			if _, err := a.rememberManagerPane(ctx, a.herdrClient(repo), l, repo, "new-pane"); err != nil {
				t.Fatalf("rememberManagerPane: %v", err)
			}
			got, _, err := l.Setting(managerPaneKey)
			if err != nil {
				t.Fatalf("Setting: %v", err)
			}
			if c.stored {
				if got != "new-pane" {
					t.Fatalf("manager.pane = %q, want new-pane", got)
				}
				if stderr.Len() != 0 {
					t.Fatalf("a stored pane printed %q, want nothing", stderr.String())
				}
				return
			}
			if got != "old-pane" {
				t.Fatalf("manager.pane = %q, want the old value kept", got)
			}
			lines := strings.Split(strings.TrimRight(stderr.String(), "\n"), "\n")
			if len(lines) != 1 || !strings.Contains(lines[0], "manager.pane not stored") {
				t.Fatalf("stderr = %q, want one line saying manager.pane was not stored", stderr.String())
			}
		})
	}
}
