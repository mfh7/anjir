package e2e_test

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestKeepPanesThenClean runs a one-shot task with keep_panes and checks the
// pane survives the landing with the keep notice on stderr, then cleans it.
func TestKeepPanesThenClean(t *testing.T) {
	testenv.TempDir(t)
	skipUnlessTools(t)
	bin := buildBinary(t)
	repo := newFixture(t, "grep -qx done feature.txt")
	// Turn keep_panes on in the committed config, so Run loads it.
	cfg := repo + "/.anjir2/project.toml"
	appendLine(t, cfg, "keep_panes = true")
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-m", "keep panes")

	f := &fakeHerdr{t: t, repo: repo, bin: bin, launch: "done", fix: "done"}
	var stderr bytes.Buffer
	a := app.New(app.Opts{
		LookPath:          noHarness,
		SkipOverrideGuard: true,
		Herdr:             f,
		HerdrBin:          "/nonexistent/anjir2-tests-must-not-run-herdr",
		HarnessOverrides:  filepath2(t),
		Stderr:            &stderr,
	})

	id, err := a.Run(context.Background(), repo, flow.Request{
		Title:   "add feature.txt",
		Prompt:  "write feature.txt containing done",
		Harness: "claude",
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if f.closed {
		t.Error("the worker pane was closed despite keep_panes")
	}
	want := "anjir2: panes of " + id + " kept open; close them with: anjir2 clean"
	if !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want the keep notice %q", stderr.String(), want)
	}

	// clean closes the pane the run left open.
	n, err := a.Clean(context.Background(), repo, "")
	if err != nil {
		t.Fatalf("Clean: %v", err)
	}
	if n != 1 || !f.closed {
		t.Errorf("Clean closed %d panes (fake saw close: %v), want 1", n, f.closed)
	}
}

// filepath2 is a harness override path that does not exist, so the harness
// table stays at its defaults.
func filepath2(t *testing.T) string {
	t.Helper()
	return t.TempDir() + "/no-overrides.toml"
}

// appendLine appends one line to a file.
func appendLine(t *testing.T, path, line string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	if _, err := f.WriteString(line + "\n"); err != nil {
		t.Fatalf("append to %s: %v", path, err)
	}
}
