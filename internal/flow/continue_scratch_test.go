package flow

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/report"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// TestContinueAfterStopSeesTheScratchFile: a stop keeps the agents' TMPDIR, so
// a continue of that task finds the file the stopped run's writer wrote still in
// it. The reviewer's TMPDIR is its round's folder beside that folder.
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
		if _, err := os.Stat(filepath.Join(strings.TrimSuffix(tmpdir, ".review"), scratchFile)); err == nil {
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
		t.Fatalf("the continue did not see %s in the task's folder", scratchFile)
	}
	if len(dirs) != 3 {
		t.Fatalf("launches = %d, want the 2 of the first run and the 1 of the continue", len(dirs))
	}
	if dirs[0] != wantScratchDir(e, id) || dirs[2] != wantRoundDir(e, id) {
		t.Fatalf("TMPDIRs = %v, want the task's folder for the writer and its review folder for the reviewer", dirs)
	}
	wantStatus(t, e.led, id, "done")
}

// TestContinueAfterTheScratchFolderIsGone: a continue after the watchdog removed
// a stopped task's scratch folder starts its agent with a TMPDIR that exists,
// and the task ends done.
func TestContinueAfterTheScratchFolderIsGone(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.deps.WorkerTimeout = 20 * time.Millisecond // the first run's reviewer never reports
	var dirs []string
	stopped := false
	tmpdirExisted := false
	e.herdr.onRun = func(dir string, argv []string) {
		tmpdir := tmpdirOf(t, argv)
		dirs = append(dirs, tmpdir)
		prompt := argv[len(argv)-1]
		if !strings.Contains(prompt, reviewerMarker) {
			e.workerReports("did the thing")(dir, argv)
			return
		}
		if !stopped {
			return // the stop that leaves the folder behind
		}
		if _, err := os.Stat(tmpdir); err == nil {
			tmpdirExisted = true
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
	if err := scratch.Remove(e.repo, id); err != nil {
		t.Fatalf("remove scratch folder: %v", err)
	}
	if _, err := os.Stat(scratch.Dir(e.repo, id)); !os.IsNotExist(err) {
		t.Fatalf("scratch folder still there after removal: %v", err)
	}
	stopped = true

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	if !tmpdirExisted {
		t.Fatal("the continue's agent started with a TMPDIR that does not exist")
	}
	if len(dirs) != 3 {
		t.Fatalf("launches = %d, want the 2 of the first run and the 1 of the continue", len(dirs))
	}
	wantStatus(t, e.led, id, "done")
}
