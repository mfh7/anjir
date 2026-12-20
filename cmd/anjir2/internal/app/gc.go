package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
)

// GC lists the worktrees root: one size line per project folder and, for this
// repository, one line per task folder with its ledger status. With closed it
// removes the done and closed tickets through removeTicketWork — no asking for
// this repository (D-2856(a)), one yes per removal when confirm is set
// (--project). The ledger opens read-only: a repository without one lists the
// project sizes only and removes nothing. Each removed ticket has its orphans
// reaped by verified pids first. The report goes to out; a config or read
// failure is the returned error.
func (a *App) GC(repo string, closed, confirm bool, ask func(worktree, id string) bool, out io.Writer) error {
	p, err := config.Load(repo)
	if err != nil {
		return fmt.Errorf("gc: %w", err)
	}
	own := p.WorktreesDir
	if !filepath.IsAbs(own) {
		own = filepath.Join(repo, own)
	}
	own = filepath.Clean(own)
	root := filepath.Dir(own)
	l, err := openTurnLedger(repo)
	if err != nil {
		return fmt.Errorf("gc: %w", err)
	}
	if l == nil {
		fmt.Fprintf(out, "anjir2 gc: %s\n", root)
		return gcListDirs(out, root, nil)
	}
	defer l.Close()
	tasks, err := l.Tasks()
	if err != nil {
		return fmt.Errorf("gc: %w", err)
	}
	status := map[string]string{}
	for _, t := range tasks {
		status[t.ID] = t.Status
	}
	fmt.Fprintf(out, "anjir2 gc: %s\n", root)
	if err := gcListDirs(out, root, nil); err != nil {
		return fmt.Errorf("gc: %w", err)
	}
	fmt.Fprintf(out, "anjir2 gc: %s\n", own)
	if err := gcListDirs(out, own, status); err != nil {
		return fmt.Errorf("gc: %w", err)
	}
	if !closed {
		return nil
	}
	for _, t := range tasks {
		if t.Status != "done" && t.Status != "closed" {
			continue
		}
		_, worktree, ok, err := l.TaskRequest(t.ID)
		if err != nil || !ok || strings.TrimSpace(worktree) == "" {
			continue
		}
		if _, serr := os.Stat(worktree); serr != nil {
			continue
		}
		if confirm && (ask == nil || !ask(worktree, t.ID)) {
			fmt.Fprintf(out, "kept %s (%s): not answered yes\n", t.ID, worktree)
			continue
		}
		size := dirSpace(worktree)
		a.reapOrphans(l, repo, []string{t.ID})
		if a.removeTicketWork(l, repo, t.ID) {
			fmt.Fprintf(out, "removed %s (%s): %s freed\n", t.ID, worktree, spaceText(size))
		}
	}
	return nil
}

// gcListDirs lists the immediate folders of dir by size, largest first, ties
// by name; with statuses each line carries its folder's status or untracked.
// A dir that does not exist lists nothing.
func gcListDirs(out io.Writer, dir string, statuses map[string]string) error {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	type owner struct {
		name string
		size uint64
	}
	var owners []owner
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sub := filepath.Join(dir, e.Name())
		owners = append(owners, owner{sub, dirSpace(sub)})
	}
	sort.Slice(owners, func(i, j int) bool {
		if owners[i].size != owners[j].size {
			return owners[i].size > owners[j].size
		}
		return owners[i].name < owners[j].name
	})
	for _, o := range owners {
		tail := ""
		if statuses != nil {
			tail = "  untracked"
			if st, ok := statuses[filepath.Base(o.name)]; ok {
				tail = "  " + st
			}
		}
		fmt.Fprintf(out, "  %s  %s%s\n", spaceText(o.size), o.name, tail)
	}
	return nil
}
