package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/reap"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// scratchSweepInterval is how often the sweeper lists the ledger again.
const scratchSweepInterval = time.Hour

// scratchRoundSuffix is the suffix of a task's review-round scratch folder.
const scratchRoundSuffix = ".review"

// scratchSweeper removes scratch folders that finished tasks left behind. It
// lists candidates at most once an hour, judges one task per tick, and deletes
// trash in a goroutine that nobody waits for.
type scratchSweeper struct {
	l          *ledger.Ledger
	repo       string
	reaper     flow.Reaper
	dryRun     bool
	keepPanes  bool
	emptyTrash func(string) error

	queue    []string
	listed   bool
	lastList time.Time

	mu       sync.Mutex
	deleting bool
	delErrs  []string
	seenErrs map[string]bool

	dryNoted map[string]bool
}

// scratchSweep builds the sweeper of watchdogLoop.
func (a *App) scratchSweep(l *ledger.Ledger, repo string, p config.Project, dryRun bool) *scratchSweeper {
	return &scratchSweeper{
		l:          l,
		repo:       repo,
		reaper:     a.reaper(nil),
		dryRun:     dryRun,
		keepPanes:  p.KeepPanes,
		emptyTrash: scratch.EmptyTrash,
		seenErrs:   map[string]bool{},
		dryNoted:   map[string]bool{},
	}
}

// Tick lists when due, judges one task of the list, and returns any sweep
// error and the error of a finished trash delete.
func (s *scratchSweeper) Tick(ctx context.Context, now time.Time) error {
	delErr := s.takeDeleteErrors()
	var errs []error
	if !s.listed || now.Sub(s.lastList) >= scratchSweepInterval {
		s.startDelete()
		listed, err := s.list()
		if err != nil {
			errs = append(errs, err)
		} else {
			s.listed = true
			s.lastList = now
			s.addListed(listed)
		}
	}
	if id, ok := s.nextTask(); ok {
		if err := s.judge(ctx, id, now); err != nil {
			errs = append(errs, err)
		}
	}
	if delErr != nil {
		errs = append(errs, delErr)
	}
	return errors.Join(errs...)
}

// list returns the tasks of this repository's ledger that have a scratch
// folder to judge: done or closed with T-n or T-n.review, stopped with
// T-n.review. A link counts as there.
func (s *scratchSweeper) list() ([]string, error) {
	if err := scratch.CheckRoot(s.repo); err != nil {
		return nil, err
	}
	tasks, err := s.l.Tasks()
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	var ids []string
	for _, t := range tasks {
		switch t.Status {
		case "done", "closed":
			if scratchExists(scratch.Dir(s.repo, t.ID)) || scratchExists(scratch.RoundDir(s.repo, t.ID)) {
				ids = append(ids, t.ID)
			}
		case "stopped":
			if scratchExists(scratch.RoundDir(s.repo, t.ID)) {
				ids = append(ids, t.ID)
			}
		}
	}
	return ids, nil
}

// scratchExists reports whether path is there, a link included, without
// following it.
func scratchExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// addListed appends new ids behind the tasks still waiting, without duplicates.
func (s *scratchSweeper) addListed(ids []string) {
	seen := make(map[string]bool, len(s.queue))
	for _, id := range s.queue {
		seen[id] = true
	}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		s.queue = append(s.queue, id)
	}
}

// nextTask removes and returns the first waiting task.
func (s *scratchSweeper) nextTask() (string, bool) {
	if len(s.queue) == 0 {
		return "", false
	}
	id := s.queue[0]
	s.queue = s.queue[1:]
	return id, true
}

// sweepFolder is one candidate folder of a task, with what its walk found.
type sweepFolder struct {
	name    string
	path    string
	present bool
	size    uint64
	newest  time.Time
	readErr error
}

// judge measures the task's folders, runs the process check, reads the ledger
// and removes what the task's status allows.
func (s *scratchSweeper) judge(ctx context.Context, id string, now time.Time) error {
	if err := scratch.CheckRoot(s.repo); err != nil {
		return err
	}
	folders := []sweepFolder{
		{name: id, path: scratch.Dir(s.repo, id)},
		{name: id + scratchRoundSuffix, path: scratch.RoundDir(s.repo, id)},
	}
	found := false
	for i := range folders {
		if !scratchExists(folders[i].path) {
			continue
		}
		found = true
		folders[i].present = true
		folders[i].size, folders[i].newest, folders[i].readErr = measureScratch(folders[i].path)
	}
	if !found {
		return nil
	}

	keepProcess, err := s.checkProcess(ctx, id)
	var errs []error
	if err != nil {
		errs = append(errs, err)
	}
	t, err := s.l.Task(id)
	if err != nil {
		errs = append(errs, err)
		return errors.Join(errs...)
	}
	runs, err := s.l.Runs(id)
	if err != nil {
		errs = append(errs, err)
		return errors.Join(errs...)
	}
	if keepProcess {
		return errors.Join(errs...)
	}

	var taken []int
	switch t.Status {
	case "done", "closed":
		if handRunRunning(runs) {
			return errors.Join(errs...)
		}
		for i := range folders {
			if folders[i].present {
				taken = append(taken, i)
			}
		}
	case "stopped":
		if anyRunRunning(runs) || s.keepPanes {
			return errors.Join(errs...)
		}
		review := -1
		for i := range folders {
			if folders[i].name == id+scratchRoundSuffix && folders[i].present {
				review = i
			}
		}
		if review < 0 {
			return errors.Join(errs...)
		}
		f := folders[review]
		if f.readErr != nil {
			errs = append(errs, f.readErr)
			return errors.Join(errs...)
		}
		if now.Sub(f.newest) < time.Hour {
			return errors.Join(errs...)
		}
		taken = append(taken, review)
	default:
		return errors.Join(errs...)
	}

	if s.dryRun {
		if err := s.noteDryRun(id, t.Status, folders, taken); err != nil {
			errs = append(errs, err)
		}
		return errors.Join(errs...)
	}
	var moved []sweepFolder
	for _, i := range taken {
		f := folders[i]
		ok, err := scratch.Discard(s.repo, f.name)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if ok {
			moved = append(moved, f)
		}
	}
	for _, f := range moved {
		line := fmt.Sprintf("scratch: removed %s (%s), left behind after the task was %s", f.name, spaceText(f.size), t.Status)
		if err := s.l.AddEvent(id, "watchdog", line); err != nil {
			errs = append(errs, err)
		}
	}
	if len(moved) > 0 {
		s.startDelete()
	}
	return errors.Join(errs...)
}

// measureScratch walks path without following a link and returns the size of
// its regular files and the newest modification time of any entry, the folder
// itself included. Any entry it cannot read is returned as an error.
func measureScratch(path string) (uint64, time.Time, error) {
	var size uint64
	var newest time.Time
	var errs []error
	walkErr := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		info, err := d.Info()
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		if info.ModTime().After(newest) {
			newest = info.ModTime()
		}
		if info.Mode().IsRegular() {
			size += uint64(info.Size())
		}
		return nil
	})
	if walkErr != nil {
		errs = append(errs, walkErr)
	}
	return size, newest, errors.Join(errs...)
}

// checkProcess plans the reap targets of task id with no pane. A nil reaper
// turns the check off. Any target or error keeps the folders; an error that is
// only a LeftAlone is silent, every other one is returned.
func (s *scratchSweeper) checkProcess(ctx context.Context, id string) (bool, error) {
	if s.reaper == nil {
		return false, nil
	}
	_, worktree, _, reqErr := s.l.TaskRequest(id)
	marks, markErr := flow.ReapMarks(s.repo, id, worktree)
	targets, planErr := flow.PlanReap(ctx, s.reaper, "", marks)
	keep := len(targets) > 0 || reqErr != nil || markErr != nil || planErr != nil
	var errs []error
	if reqErr != nil {
		errs = append(errs, reqErr)
	}
	if markErr != nil {
		errs = append(errs, markErr)
	}
	if planErr != nil && !reap.OnlyLeftAlone(planErr) {
		errs = append(errs, planErr)
	}
	return keep, errors.Join(errs...)
}

// handRunRunning reports whether a hand run of the task is still running.
func handRunRunning(runs []ledger.Run) bool {
	for _, r := range runs {
		if r.Origin == ledger.OriginHand && r.Status == "running" {
			return true
		}
	}
	return false
}

// anyRunRunning reports whether any run of the task, either origin, is
// still running.
func anyRunRunning(runs []ledger.Run) bool {
	for _, r := range runs {
		if r.Status == "running" {
			return true
		}
	}
	return false
}

// noteDryRun writes the one dry-run event of a task and process, naming every
// folder the sweep would move.
func (s *scratchSweeper) noteDryRun(id, status string, folders []sweepFolder, taken []int) error {
	if s.dryNoted[id] {
		return nil
	}
	parts := make([]string, 0, len(taken))
	for _, i := range taken {
		f := folders[i]
		parts = append(parts, fmt.Sprintf("%s (%s)", f.name, spaceText(f.size)))
	}
	line := fmt.Sprintf("scratch: would remove %s, left behind after the task was %s", strings.Join(parts, ", "), status)
	if err := s.l.AddEvent(id, "watchdog", line); err != nil {
		return err
	}
	s.dryNoted[id] = true
	return nil
}

// startDelete starts one trash delete goroutine unless one is running. No
// ledger, lock or context is used, and nobody waits for it.
func (s *scratchSweeper) startDelete() {
	if s.dryRun || s.emptyTrash == nil {
		return
	}
	s.mu.Lock()
	if s.deleting {
		s.mu.Unlock()
		return
	}
	s.deleting = true
	s.mu.Unlock()
	go func() {
		err := s.emptyTrash(s.repo)
		s.mu.Lock()
		s.deleting = false
		if err != nil {
			text := err.Error()
			if !s.seenErrs[text] {
				s.seenErrs[text] = true
				s.delErrs = append(s.delErrs, text)
			}
		}
		s.mu.Unlock()
	}()
}

// takeDeleteErrors returns the trash errors that finished since the last tick,
// once per error text per process.
func (s *scratchSweeper) takeDeleteErrors() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.delErrs) == 0 {
		return nil
	}
	texts := s.delErrs
	s.delErrs = nil
	errs := make([]error, len(texts))
	for i, text := range texts {
		errs[i] = errors.New(text)
	}
	return errors.Join(errs...)
}
