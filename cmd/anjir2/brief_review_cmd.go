package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// briefReviewRun starts the review's brief-only run and returns its task ID; a
// test replaces it.
var briefReviewRun = startRun

// briefReviewDrop are the run flags the review run leaves out: detach, because
// the check waits for the verdict; the single-use answers the real launch still
// needs (brief-fixed, quota-ok, size-ok, rounds-ok) and its link to the task it replaces
// (supersedes); and the flags the review sets itself.
var briefReviewDrop = map[string]bool{
	"detach": true, "brief-fixed": true, "supersedes": true, "quota-ok": true, "size-ok": true, "rounds-ok": true,
	"brief-only": true, "no-brief-round": true, "hold": true, "merge": true, "no-board": true, "no-watchdog": true, "no-notify": true,
}

// briefReviewArgs is the review run's command line: the launch line's flags
// minus briefReviewDrop, then --brief-only and the three quiet flags, and the
// brief's own text as the task. It refuses a launch line whose task is not
// $(cat <path>) of the checked file, by the same path, since the review would
// then judge other bytes than the launch runs.
func briefReviewArgs(words []string, path, brief string) ([]string, error) {
	r, err := parseRunArgs(words, io.Discard)
	if r.fs == nil {
		return nil, err
	}
	if !catsPath(r.task, path) {
		return nil, fmt.Errorf("the launch line's task %q is not $(cat %s)", r.task, path)
	}
	var args []string
	r.fs.Visit(func(fl *flag.Flag) {
		if !briefReviewDrop[fl.Name] {
			args = append(args, "--"+fl.Name+"="+fl.Value.String())
		}
	})
	return append(args, "--brief-only", "--no-board", "--no-watchdog", "--no-notify", "--", brief), nil
}

// catsPath reports whether task is $(cat <p>) with p the same cleaned
// absolute path as path.
func catsPath(task, path string) bool {
	p, ok := strings.CutPrefix(task, "$(cat ")
	if !ok {
		return false
	}
	p, ok = strings.CutSuffix(p, ")")
	return ok && filepath.IsAbs(p) && filepath.Clean(p) == filepath.Clean(path)
}

// briefReviewLine runs the brief-reviewer seat's round on the brief before its
// launch (brief check --review) and returns the report's review line. It runs
// only on a brief with no finding, because a failing brief is fixed first; a
// run that cannot start (quota, no lane, a refused flag) is a warning, not a
// finding.
func briefReviewLine(ctx context.Context, words []string, path string, brief []byte, findings int) app.BriefLine {
	if findings > 0 {
		return app.BriefLine{Tag: app.BriefTagSkip, Text: "review: not run, the brief has findings"}
	}
	if words == nil {
		return app.BriefLine{Tag: app.BriefTagSkip, Text: "review: no launch line"}
	}
	args, err := briefReviewArgs(words, path, string(brief))
	if err != nil {
		return app.BriefLine{Tag: app.BriefTagWarn, Text: fmt.Sprintf("review: not run: %v", err)}
	}
	repo, err := repoRoot()
	if err != nil {
		return app.BriefLine{Tag: app.BriefTagWarn, Text: fmt.Sprintf("review: not run: %v", err)}
	}
	id, err := briefReviewRun(ctx, args)
	return app.BriefReviewLine(repo, id, err)
}
