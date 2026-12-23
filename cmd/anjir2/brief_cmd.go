package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

func init() {
	commands["brief"] = cmdBrief
}

const briefUsage = "usage: anjir2 brief check [--review] <file>\n" +
	"       anjir2 brief write --from <file> --out <file> [--detach]\n" +
	"       anjir2 brief write --fix <D-n|file> --brief <file> --out <file> [--detach]"

// markActivity records what the check checks for the board while it runs; a
// test replaces it.
var markActivity = app.MarkActivity

// cmdBrief checks a brief file before its launch: the mechanical part of the
// brief review, on the flags of the brief's own `anjir2 run` line. It runs no
// command the brief names, and it writes only the activity mark of the seat
// that runs it (markActivity), emptied again when the check ends. With
// --review it then runs the launch line as a brief-only task
// (briefReviewLine): the one model run, task and worktree the check makes.
func cmdBrief(ctx context.Context, args []string) error {
	if len(args) > 0 && args[0] == "write" {
		return cmdBriefWrite(ctx, args[1:])
	}
	review := len(args) == 3 && args[1] == "--review"
	if review {
		args = []string{args[0], args[2]}
	}
	if len(args) != 2 || args[0] != "check" {
		fmt.Fprintln(os.Stderr, briefUsage)
		return exitCodeError{2}
	}
	path := args[1]
	text, err := readBrief(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "anjir2: brief check: %v\n", err)
		return exitCodeError{2}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	if len(text) > app.BriefMaxBytes {
		return briefResult(app.BriefOverSize(abs), abs)
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	defer markActivity(repo, "brief check "+filepath.Base(abs), time.Now())()
	var words []string
	rep, err := app.BriefCheck(repo, text, func(w []string) (app.BriefLaunch, []error) {
		words = w
		return briefParse(w)
	})
	if err != nil {
		return fmt.Errorf("brief check: %w", err)
	}
	if review {
		line := briefReviewLine(ctx, words, abs, text, rep.Findings())
		// A cancelled review prints no report: its line would describe a
		// round the user stopped.
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("brief check: review cancelled: %w", err)
		}
		rep.Lines = append(rep.Lines, line)
	}
	return briefResult(rep, abs)
}

// readBrief reads a brief, one byte past the cap so a larger file is refused
// instead of cut.
func readBrief(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, app.BriefMaxBytes+1))
}

// briefResult prints the report and returns the exit code its findings ask
// for.
func briefResult(rep app.BriefReport, path string) error {
	if err := rep.Print(os.Stdout, path); err != nil {
		return err
	}
	if rep.Findings() > 0 {
		return exitCodeError{1}
	}
	return nil
}

// briefParse reads the words after "anjir2 run" with run's own parser, then
// makes the refusals run makes before it launches. Each error is one finding.
// It also names the task word, so the shell-expansion check knows where the one
// allowed form may sit; a line with two positional words still has its first
// one as the task it meant. A flag that does not parse reads no task, so the
// error is marked: the launch check then leaves the first whole-word cat form
// to it (D-755).
func briefParse(words []string) (app.BriefLaunch, []error) {
	r, err := parseRunArgs(words, io.Discard)
	var errs []error
	if err != nil {
		if r.f == nil {
			err = app.BriefFlagError{Err: err}
		}
		errs = append(errs, err)
	}
	l := app.BriefLaunch{Scope: r.scope, New: r.newPaths, RequiredTests: r.requiredTests, Task: r.task}
	if l.Task == "" && len(r.pos) > 0 {
		l.Task = strings.TrimSpace(r.pos[0])
	}
	if r.f == nil {
		return l, errs
	}
	if mergeErr := mergeRefusal(r.fs, r.f); mergeErr != nil {
		errs = append(errs, mergeErr)
	} else if err == nil {
		if nerr := noBriefRoundRefusal(r); nerr != nil {
			errs = append(errs, nerr)
		}
	}
	l.Decision = *r.f.decision
	l.Seat = *r.f.seat
	tier, _, err := app.ResolveTier(*r.f.tier, *r.f.facts)
	if err != nil {
		errs = append(errs, err)
	}
	l.Tier, l.TierForced = tier, *r.f.tier != ""
	if *r.f.overCap && strings.TrimSpace(*r.f.decision) == "" {
		errs = append(errs, errors.New(overCapNeedsDecision))
	}
	if *r.f.briefOnly && strings.TrimSpace(*r.f.briefFixed) != "" {
		errs = append(errs, errors.New(briefOnlyWithFixed))
	}
	if supersedesOther(r.f) {
		errs = append(errs, errors.New(supersedesWithFixed))
	}
	if len(errs) == 0 {
		if err := holdRefusal(r.fs, r.f); err != nil {
			errs = append(errs, err)
		}
	}
	return l, errs
}
