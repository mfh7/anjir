package flow

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// applyStartName is the file in a task's inbox that keeps the state an
// apply-mode run started from: the fork sha of the task branch on the first
// line, then the paths that were dirty in the main checkout at that moment, one
// per field, NUL-separated.
const applyStartName = "apply-start"

// appliedListName is the file in a task's inbox that keeps the paths an apply
// wrote into the main checkout, one per field, NUL-separated. It has no fork
// line: the applied merge event beside it says what the list belongs to.
const appliedListName = "applied"

// applyStartMaxBytes caps the start state and the applied list. A main checkout
// with more dirty paths than this is one the user has to clean before apply mode
// can tell the task's paths from theirs.
const applyStartMaxBytes = 4 << 20

// applyStart is the state an apply-mode run started from: the fork sha its
// change is measured against, and the paths the main checkout was already
// dirty with.
type applyStart struct {
	fork  string
	paths []string
}

// applyStartTooBig is the stop of a main checkout holding more dirty paths than
// apply mode keeps.
func applyStartTooBig() error {
	return fmt.Errorf("main checkout has more dirty paths than apply mode keeps (over %d MiB); clean or ignore some", applyStartMaxBytes>>20)
}

// applyStartPath is where the start state of task id lives.
func applyStartPath(reportDir, id string) string {
	return filepath.Join(reportDir, id, applyStartName)
}

// appliedListPath is where the applied list of task id lives.
func appliedListPath(reportDir, id string) string {
	return filepath.Join(reportDir, id, appliedListName)
}

// writeInboxFile keeps content as the inbox file name of task id. The file is
// written beside its place and renamed, so a run that dies mid-write leaves no
// half file for a reader to take for the whole.
func writeInboxFile(reportDir, id, name, content string) error {
	folder := filepath.Join(reportDir, id)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return fmt.Errorf("create the report inbox %s: %w", folder, err)
	}
	path := filepath.Join(folder, name)
	tmp, err := os.CreateTemp(folder, name+".*")
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// writeApplyStart keeps the start state of task id in its inbox folder.
func writeApplyStart(reportDir, id, fork string, paths []string) error {
	var b strings.Builder
	b.WriteString(fork)
	b.WriteString("\n")
	for _, p := range paths {
		b.WriteString(p)
		b.WriteByte(0)
	}
	if b.Len() > applyStartMaxBytes {
		return applyStartTooBig()
	}
	return writeInboxFile(reportDir, id, applyStartName, b.String())
}

// writeAppliedList keeps the paths an apply of task id wrote into the main
// checkout, in the order ApplyTree answered them. A list over the cap is
// refused and nothing is written.
func writeAppliedList(reportDir, id string, paths []string) error {
	var b strings.Builder
	for _, p := range paths {
		b.WriteString(p)
		b.WriteByte(0)
	}
	if b.Len() > applyStartMaxBytes {
		return fmt.Errorf("the applied list has more paths than apply mode keeps (over %d MiB)", applyStartMaxBytes>>20)
	}
	return writeInboxFile(reportDir, id, appliedListName, b.String())
}

// readApplyStart reads the start state of task id, or names the file it cannot
// read. It fails closed: a wrong start set would let the guard miss a path the
// task stole.
func readApplyStart(reportDir, id string) (applyStart, error) {
	path := applyStartPath(reportDir, id)
	f, err := os.Open(path)
	if err != nil {
		return applyStart{}, fmt.Errorf("apply-start %s cannot be read: %w", path, err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, applyStartMaxBytes+1))
	if err != nil {
		return applyStart{}, fmt.Errorf("apply-start %s cannot be read: %w", path, err)
	}
	start, reason := parseApplyStart(string(data))
	if reason != "" {
		return applyStart{}, fmt.Errorf("apply-start %s is malformed: %s", path, reason)
	}
	return start, nil
}

// readAppliedList reads the paths an apply of task id wrote, or names the file
// it cannot read. It fails closed: a list taken short would leave a parallel
// task's guard with the applied files in its own set, and it would stop on them.
func readAppliedList(reportDir, id string) ([]string, error) {
	path := appliedListPath(reportDir, id)
	data, err := readCappedFile(path)
	if err != nil {
		return nil, fmt.Errorf("applied list %s cannot be read: %w", path, err)
	}
	paths, reason := parseAppliedList(string(data))
	if reason != "" {
		return nil, fmt.Errorf("applied list %s is malformed: %s", path, reason)
	}
	return paths, nil
}

// readCappedFile reads path whole, at most one byte over the inbox cap, so a
// file over the cap is refused by its parser instead of read into memory.
func readCappedFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, applyStartMaxBytes+1))
}

// parseAppliedList splits the applied list into its paths. A non-empty reason
// says what makes the content unusable. An empty list is never written, because
// an apply that writes nothing is refused before the list.
func parseAppliedList(content string) ([]string, string) {
	if len(content) > applyStartMaxBytes {
		return nil, fmt.Sprintf("it is larger than %d MiB", applyStartMaxBytes>>20)
	}
	if content == "" {
		return nil, "it is empty"
	}
	return parsePathFields(content)
}

// parseApplyStart splits the file content into the fork sha and the start paths.
// A non-empty reason says what makes the content unusable.
func parseApplyStart(content string) (applyStart, string) {
	if len(content) > applyStartMaxBytes {
		return applyStart{}, fmt.Sprintf("it is larger than %d MiB", applyStartMaxBytes>>20)
	}
	if content == "" {
		return applyStart{}, "it is empty"
	}
	fork, rest, ok := strings.Cut(content, "\n")
	if !ok {
		return applyStart{}, "it has no fork line"
	}
	if !isFullSHA(fork) {
		return applyStart{}, "its fork sha is not 40 or 64 lowercase hex characters"
	}
	paths, reason := parsePathFields(rest)
	if reason != "" {
		return applyStart{}, reason
	}
	return applyStart{fork: fork, paths: paths}, ""
}

// parsePathFields splits the NUL-separated path fields of an inbox file. A
// non-empty reason says what makes them unusable.
func parsePathFields(rest string) ([]string, string) {
	fields := strings.Split(rest, "\x00")
	// Every path the writer writes ends with a NUL, so the field after the last
	// one is empty; a missing NUL means the file was cut short.
	if fields[len(fields)-1] != "" {
		return nil, "its last path is not terminated"
	}
	fields = fields[:len(fields)-1]
	paths := make([]string, 0, len(fields))
	for _, p := range fields {
		if p == "" {
			return nil, "a path field is empty"
		}
		paths = append(paths, p)
	}
	return paths, ""
}

// isFullSHA reports whether s is a 40 or 64 character lowercase hexadecimal sha.
func isFullSHA(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// recordApplyStart keeps the state this task starts from in its inbox: the tip
// of its own branch, which cannot move while the task runs, and the dirty paths
// the main checkout had at start.
func (t *taskState) recordApplyStart(d Deps, branch string) error {
	fork, err := d.Git.Head(t.repo, branch)
	if err != nil {
		return fmt.Errorf("read the fork sha: %w", err)
	}
	paths, err := d.Git.DirtyPaths(t.repo)
	if err != nil {
		return fmt.Errorf("read the dirty paths of the main checkout: %w", err)
	}
	return writeApplyStart(d.ReportDir, t.id, fork, paths)
}

// applyHit answers the apply-mode guard: the main checkout's new dirty paths that
// the task also changed, or all of them when the task changed nothing itself.
func (d Deps) applyHit(repo, dir string, start applyStart) ([]string, error) {
	committed, err := d.Git.ChangedFiles(dir, start.fork)
	if err != nil {
		return nil, err
	}
	uncommitted, err := d.Git.DirtyPaths(dir)
	if err != nil {
		return nil, err
	}
	own := make(map[string]bool, len(committed)+len(uncommitted))
	for _, p := range committed {
		own[p] = true
	}
	for _, p := range uncommitted {
		own[p] = true
	}
	mainDirty, err := d.Git.DirtyPaths(repo)
	if err != nil {
		return nil, err
	}
	wasDirty := make(map[string]bool, len(start.paths))
	for _, p := range start.paths {
		wasDirty[p] = true
	}
	var fresh, hit []string
	for _, p := range mainDirty {
		if wasDirty[p] {
			continue
		}
		fresh = append(fresh, p)
		if own[p] {
			hit = append(hit, p)
		}
	}
	if len(own) == 0 {
		sort.Strings(fresh)
		return fresh, nil
	}
	sort.Strings(hit)
	return hit, nil
}
