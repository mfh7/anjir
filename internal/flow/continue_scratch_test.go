package flow

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/report"
)

// TestContinueAfterStopSeesTheScratchFile: a stop keeps the agents' TMPDIR, so
// a continue of that task starts its agents with the same folder, with the
// file the stopped run wrote still in it.
func TestContinueAfterStopSeesTheScratchFile(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.deps.WorkerTimeout = 20 * time.Millisecond // the first run's reviewer never reports
	const scratchFile = "notes.txt"
	var dirs []string
	stopped := false
	fileAtContinue := false
	e.herdr.onRun = func(dir string, argv []string) {
		tmpdir := tmpdirOf(t, argv)
		if len(dirs) == 0 {
			if err := os.WriteFile(filepath.Join(tmpdir, scratchFile), []byte("work"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		dirs = append(dirs, tmpdir)
		prompt := argv[len(argv)-1]
		if !strings.Contains(prompt, reviewerMarker) {
			e.workerReports("did the thing")(dir, argv)
			return
		}
		if !stopped {
			return // the stop that leaves the folder behind
		}
		if _, err := os.Stat(filepath.Join(tmpdir, scratchFile)); err == nil {
			fileAtContinue = true
		}
		if m := reportID.FindStringSubmatch(prompt); m != nil {
			_ = report.Write(e.reportDir, m[1], "reviewer", okVerdict)
		}
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil || !strings.Contains(err.Error(), "worker timeout") {
		t.Fatalf("Run error = %v, want the worker timeout", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(dirs) != 2 {
		t.Fatalf("launches of the first run = %d, want the writer and the reviewer", len(dirs))
	}
	stopped = true

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	if !fileAtContinue {
		t.Fatalf("the continue did not see %s in its TMPDIR", scratchFile)
	}
	if len(dirs) != 3 {
		t.Fatalf("launches = %d, want the 2 of the first run and the 1 of the continue", len(dirs))
	}
	if want := wantScratchDir(e, id); dirs[0] != want || dirs[2] != want {
		t.Fatalf("TMPDIRs = %v, want the task's folder %q before and after the stop", dirs, want)
	}
	wantStatus(t, e.led, id, "done")
}
