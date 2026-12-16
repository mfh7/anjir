package briefwrite

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mfh7/anjir/v2/internal/briefwrite/internal/lock"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TaskOut reports whether task id is a brief-writing task, by the kind of its
// stored request, and returns the output that request names. A task with no
// stored request, or with one that is not a brief-writing call's, is not one.
func TaskOut(l *ledger.Ledger, id string) (string, bool, error) {
	encoded, _, ok, err := l.TaskRequest(id)
	if err != nil || !ok {
		return "", false, err
	}
	var r storedRequest
	if json.Unmarshal([]byte(encoded), &r) != nil || r.Kind != storedKind {
		return "", false, nil
	}
	return r.Out, true, nil
}

// Abandon readies a brief-writing task that no live call owns for a close. It
// takes the lock of the task's output, which a call holds from before its task
// row until it returns, so a lock with a live owner refuses with the busy text
// and changes nothing, whether the task is open or working. A stored output
// that is empty or relative is refused before the lock: its lock cannot be
// found from here. Under the lock a task still working gets what a stop
// records, in stop's order with the status last: the cause unset, an escalate
// line with reason, its running runs ended stopped, and the status stopped. An
// interrupted Abandon leaves the task working, and a retry writes the cause and
// escalate events again and skips runs already stopped. Any other task, and a
// task that is not a brief-writing one, is left as it is. Abandon never
// touches the output, the worktree, the branch, the scratch folder or the pane.
func Abandon(l *ledger.Ledger, id, reason string) (err error) {
	out, ok, err := TaskOut(l, id)
	if err != nil || !ok {
		return err
	}
	if out == "" {
		return fmt.Errorf("brief write: %s stored no output; its lock cannot be found", id)
	}
	if !filepath.IsAbs(out) {
		return fmt.Errorf("brief write: %s stored a relative output %s; its lock cannot be found from here", id, out)
	}
	held, err := lock.Take(out)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, held.Release()) }()
	task, err := l.Task(id)
	if err != nil || task.Status != "working" {
		return err
	}
	line := "the brief-writing client is gone: " + reason
	if _, wt, _, err := l.TaskRequest(id); err == nil && wt != "" {
		if _, statErr := os.Stat(wt); statErr == nil {
			line = fmt.Sprintf("%s; worktree kept at %s", line, wt)
		}
	}
	if err := l.AddEvent(id, "cause", "unset"); err != nil {
		return err
	}
	if err := l.AddEvent(id, "escalate", line); err != nil {
		return err
	}
	runs, err := l.Runs(id)
	if err != nil {
		return err
	}
	for _, r := range runs {
		if r.Status == "running" {
			if err := l.EndRun(r.ID, "stopped", "client gone"); err != nil {
				return err
			}
		}
	}
	return l.SetStatus(id, "stopped")
}

// rawAbs returns out absolute without cleaning it: an absolute out as given, a
// relative one as the working folder, a separator and out, as raw text. The
// kernel resolves "link/../b.md" through the link, while filepath.Abs would
// drop "link/..", so a cleaned path could name another file and another lock.
func rawAbs(out string) (string, error) {
	if filepath.IsAbs(out) {
		return out, nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return cwd + string(os.PathSeparator) + out, nil
}
