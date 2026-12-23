package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/briefwrite"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// briefWriterSeat is the built-in seat whose lane writes a brief.
const briefWriterSeat = "brief-writer"

// BriefWriteRefusal is a brief-writing call refused before its task row: an
// input, an output, the lock or the lane. Nothing exists for it, no task, no
// pane and no changed output, so the command exits 2 on it.
type BriefWriteRefusal struct{ Err error }

func (e *BriefWriteRefusal) Error() string { return e.Err.Error() }

func (e *BriefWriteRefusal) Unwrap() error { return e.Err }

// BriefWrite runs one `anjir2 brief write` call on the brief-writer seat's
// lane: it reads and refuses the input, refuses the output and resolves the
// lane, then wires the project into briefwrite.Run, which takes the lock and
// owns the task from its row to its close or stop. On success it prints the
// task id on stdout and one line on stderr; a task that reached its row is
// reaped at its end, its line recorded as a watchdog event and not printed. It
// records no decision and launches no run: the architect's check stays sha256,
// brief check and brief check --review.
func (a *App) BriefWrite(ctx context.Context, repo string, req briefwrite.Request, stdout, stderr io.Writer) error {
	p, err := config.Load(repo)
	if err != nil {
		return err
	}
	if err := checkFreeDisk(p); err != nil {
		return err
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()
	in, err := briefwrite.Read(req, decisionLookup(l))
	if err == nil {
		err = briefwrite.CheckOut(req)
	}
	if err == nil {
		err = checkOutUntracked(repo, req.Out)
	}
	if err != nil {
		return &BriefWriteRefusal{err}
	}
	table, err := a.harnessTable()
	if err != nil {
		return err
	}
	lane, actor, err := a.briefWriterLane(ctx, l, p)
	if _, ok := table[lane.Harness]; err == nil && !ok {
		err = fmt.Errorf("brief write: the brief-writer lane's harness %q is not in the harness table", lane.Harness)
	}
	if err != nil {
		return &BriefWriteRefusal{err}
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find executable: %w", err)
	}
	inbox, err := inboxDir(repo)
	if err != nil {
		return err
	}
	// Absolute in this process, so the worktree path the task stores, which
	// anjir2 show reads back, names one folder from any cwd.
	wt, err := filepath.Abs(p.WorktreesDir)
	if err != nil {
		return err
	}
	d := briefwrite.Deps{
		Ledger: l, Git: briefwrite.Gitx{}, Herdr: a.herdrClient(repo), Harnesses: table, ReportDir: inbox, Exe: exe,
		WorkerTimeout: time.Duration(p.WorkerTimeoutMinutes) * time.Minute,
		KeepPanes:     p.KeepPanes, BaseBranch: p.BaseBranch, WorktreesDir: wt,
	}
	s, _ := p.Seat(briefWriterSeat)
	seat := briefwrite.PromptSeat{Position: s.Position, Duties: s.Duties, Profile: s.Profile, TextRule: s.TextRule}
	res, err := briefwrite.Run(ctx, d, repo, briefwrite.Lane{Harness: lane.Harness, Model: lane.Model, Effort: lane.Effort, Actor: actor}, seat, seatUserRulesBlock(p, briefWriterSeat), req, in)
	if err != nil && res.ID == "" {
		// Run refuses before its task row: the lock and the re-checks under it.
		return &BriefWriteRefusal{err}
	}
	a.reapEnded(l, repo, res.ID)
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, res.ID)
	fmt.Fprintf(stderr, "anjir2: brief written to %s\n", res.Out)
	return nil
}

// briefWriterLane resolves the brief-writer seat's own lane (docs/design.md
// §2): the seat.brief-writer.* settings, then the seat's actor, then
// [seats.brief-writer] for every field still empty. With no lane of its own the
// seat takes the first available entry of its lanes, and a lane with no quota
// left falls back in those lanes (handLane, D-2634). The roster is never a lane
// fallback, which would put the brief on the writer's cheap lane; an empty
// effort still takes the effort of a roster lane with the same harness and
// model, as for every seat. A lane with no model is refused, so the harness's
// default model never writes the brief. The seat's models list, the
// not_during windows and the lane's quota apply as for any seat.
func (a *App) briefWriterLane(ctx context.Context, l *ledger.Ledger, p config.Project) (flow.Lane, string, error) {
	seat, _ := p.Seat(briefWriterSeat)
	lane, actor, err := a.handLane(ctx, l, p, seat, flow.Lane{}, nil, func() error {
		return errors.New("brief write: the brief-writer seat has no lane: set one with anjir2 set seat.brief-writer.harness <name> and anjir2 set seat.brief-writer.model <model>, or with harness and model under [seats.brief-writer] in .anjir2/project.toml")
	})
	if err != nil {
		return lane, "", err
	}
	if lane.Model == "" {
		return lane, "", errors.New("brief write: the brief-writer lane has no model: set one with anjir2 set seat.brief-writer.model <model>, or with model under [seats.brief-writer] in .anjir2/project.toml")
	}
	if err := checkSeatModels(p, briefWriterSeat, lane); err != nil {
		return lane, "", err
	}
	if err := checkModelTime(p, lane, time.Now()); err != nil {
		return lane, "", err
	}
	return lane, actor, nil
}

// checkOutUntracked refuses an output that git tracks in repo: the brief lands
// outside the repository's tracked files (spec R2), and an in-place fix of a
// tracked brief is refused too. git matches the caller's spelling byte for
// byte, so a case or Unicode-normalization alias of a tracked name is also
// refused through the names the folders store. An output outside repo, or
// untracked inside it, passes. It runs before the lock, so a concurrent git
// add is not seen.
func checkOutUntracked(repo, out string) error {
	// Cut the folder without cleaning, as the move and CheckOutTrees do:
	// filepath.Dir turns "link/../b.md" into ".", while the kernel resolves the
	// link first.
	dir, base := ".", out
	if i := strings.LastIndexFunc(out, func(r rune) bool {
		return r == rune(os.PathSeparator) || r == '/'
	}); i >= 0 {
		dir, base = out[:i+1], out[i+1:]
	}
	folder, err := filepath.EvalSymlinks(dir)
	if err == nil {
		folder, err = filepath.Abs(folder)
	}
	if err != nil {
		return err
	}
	root, err := filepath.EvalSymlinks(repo)
	if err == nil {
		root, err = filepath.Abs(root)
	}
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(root, filepath.Join(folder, base))
	if err != nil {
		return err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil
	}
	tracked, err := gitx.Tracked(repo, filepath.ToSlash(rel))
	if err != nil {
		return err
	}
	if !tracked {
		tracked, err = trackedAlias(repo, root, folder, filepath.Join(folder, base))
		if err != nil {
			return err
		}
	}
	if tracked {
		return fmt.Errorf("brief write: the output %s is a file git tracks in this repository; write the brief outside the tracked files", out)
	}
	return nil
}

// trackedAlias reports whether the existing file at path, in folder under
// root, is os.SameFile with an entry of folder that git tracks. The git path
// spells every folder between root and folder, and the entry, as the file
// system stores them, not as the caller typed them. Both sides are Lstat, the
// entry the move replaces; a missing path has no alias. git runs once per
// same-file entry, with no timeout, as for every gitx.Tracked call.
func trackedAlias(repo, root, folder, path string) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	rel, err := filepath.Rel(root, folder)
	if err != nil {
		return false, err
	}
	stored, cur := ".", root
	if rel != "." {
		for _, name := range strings.Split(rel, string(filepath.Separator)) {
			next := filepath.Join(cur, name)
			name, err = storedName(cur, next)
			if err != nil {
				return false, err
			}
			stored, cur = filepath.Join(stored, name), next
		}
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		other, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		if !os.SameFile(info, other) {
			continue
		}
		tracked, err := gitx.Tracked(repo, filepath.ToSlash(filepath.Join(stored, e.Name())))
		if err != nil || tracked {
			return tracked, err
		}
	}
	return false, nil
}

// storedName returns the name under which folder dir stores path, one of its
// entries: the entry that is os.SameFile with path's Lstat; with no such entry,
// path's own base name.
func storedName(dir, path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		other, err := e.Info()
		if err != nil {
			continue
		}
		if os.SameFile(info, other) {
			return e.Name(), nil
		}
	}
	return filepath.Base(path), nil
}

// decisionLookup adapts the ledger's decisions to the brief-writing input read.
func decisionLookup(l *ledger.Ledger) briefwrite.Lookup {
	return func() ([]briefwrite.Decision, error) {
		all, err := l.Decisions()
		if err != nil {
			return nil, err
		}
		out := make([]briefwrite.Decision, len(all))
		for i, d := range all {
			out[i] = briefwrite.Decision{ID: d.ID, Answer: d.Answer, Open: d.Open}
		}
		return out, nil
	}
}
