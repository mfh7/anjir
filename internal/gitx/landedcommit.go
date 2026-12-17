package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// landedCommitTimeout bounds one git command of LandedCommit: each rev-parse
// read, the log read and every candidate's diff read. It is a package variable
// so tests run fast, like mergeReadTimeout.
var landedCommitTimeout = 2 * time.Minute

// Limits on LandedCommit's git output. The per-record cap bounds one log line
// or one raw diff record; the total cap covers stdout and stderr of every git
// read of one call together.
const (
	landedMaxRecordBytes = 64 << 10
	landedMaxTotalBytes  = 1 << 20
)

// landedBudget is the total byte budget shared by every git read of one
// LandedCommit call. It is safe for concurrent use because stdout is read on
// the calling goroutine while stderr is copied on exec's goroutine.
type landedBudget struct {
	mu   sync.Mutex
	used int
}

// charge adds n bytes to the budget and reports an error past the total cap.
func (b *landedBudget) charge(n int) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.used += n
	if b.used > landedMaxTotalBytes {
		return fmt.Errorf("git output exceeds %d bytes in total", landedMaxTotalBytes)
	}
	return nil
}

// landedStderr captures git's diagnostics under the shared budget so a noisy
// or looping git can neither grow memory without bound nor hide overflow.
type landedStderr struct {
	budget *landedBudget
	buf    bytes.Buffer
	err    error
}

func (w *landedStderr) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	if err := w.budget.charge(len(p)); err != nil {
		w.err = err
		return 0, err
	}
	return w.buf.Write(p)
}

// landedReader reads delimiter-terminated records from a git stdout stream
// under the per-record limit, charging every byte read to the call budget.
type landedReader struct {
	r       io.Reader
	budget  *landedBudget
	pending []byte
	eof     bool
}

// next returns the next delimiter-terminated record without its delimiter.
func (lr *landedReader) next(delim byte) (string, bool, error) {
	for {
		if i := bytes.IndexByte(lr.pending, delim); i >= 0 {
			rec := lr.pending[:i]
			lr.pending = lr.pending[i+1:]
			if len(rec) > landedMaxRecordBytes {
				return "", false, fmt.Errorf("git output record exceeds %d bytes", landedMaxRecordBytes)
			}
			return string(rec), true, nil
		}
		if len(lr.pending) > landedMaxRecordBytes {
			return "", false, fmt.Errorf("git output record exceeds %d bytes", landedMaxRecordBytes)
		}
		if lr.eof {
			if len(lr.pending) == 0 {
				return "", false, nil
			}
			return "", false, fmt.Errorf("git output record is not terminated by %q", delim)
		}
		var chunk [32 * 1024]byte
		n, err := lr.r.Read(chunk[:])
		if n > 0 {
			if err := lr.budget.charge(n); err != nil {
				return "", false, err
			}
			lr.pending = append(lr.pending, chunk[:n]...)
		}
		if err == io.EOF {
			lr.eof = true
		} else if err != nil {
			return "", false, err
		}
	}
}

// runLandedBounded runs git in repo under landedCommitTimeout and returns its
// stdout split on delim. Output past the record or total limit is an error, and
// a git that hangs is killed and reported as a timeout, never as absent output.
func runLandedBounded(repo string, budget *landedBudget, delim byte, args ...string) ([]string, error) {
	command := strings.Join(args, " ")
	ctx, cancel := context.WithTimeout(context.Background(), landedCommitTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = repo
	cmd.WaitDelay = time.Second
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w", command, err)
	}
	stderr := &landedStderr{budget: budget}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("git %s: timed out after %s", command, landedCommitTimeout)
		}
		return nil, fmt.Errorf("git %s: %w", command, err)
	}
	lr := &landedReader{r: stdout, budget: budget}
	var records []string
	var readErr error
	for {
		rec, ok, err := lr.next(delim)
		if err != nil {
			readErr = err
			cancel()
			break
		}
		if !ok {
			break
		}
		records = append(records, rec)
	}
	waitErr := cmd.Wait()
	if readErr != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("git %s: timed out after %s", command, landedCommitTimeout)
		}
		return nil, fmt.Errorf("git %s: %w", command, readErr)
	}
	if stderr.err != nil {
		return nil, fmt.Errorf("git %s: %w", command, stderr.err)
	}
	if waitErr != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("git %s: timed out after %s", command, landedCommitTimeout)
		}
		return nil, fmt.Errorf("git %s: %w: %s", command, waitErr, strings.TrimSpace(stderr.buf.String()))
	}
	return records, nil
}

// resolveLandedCommit pins name to one commit id with rev-parse and no fetch.
func resolveLandedCommit(repo, name string, budget *landedBudget) (string, error) {
	records, err := runLandedBounded(repo, budget, '\n', "rev-parse", "--verify", "--quiet", name+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", name, err)
	}
	if len(records) != 1 || !objectID(records[0]) {
		return "", fmt.Errorf("resolve %s: rev-parse printed %d records, not one commit id", name, len(records))
	}
	return records[0], nil
}

// contentEntry is one record of a commit's new side. The old side is ignored,
// so a base that moved elsewhere still matches while a changed new blob does
// not.
type contentEntry struct {
	path string
	mode string
	blob string
}

// parseRawDiff reads git diff --raw -z --no-renames --no-abbrev fields into the
// set of new-side entries. Every record is a header field and a path field.
func parseRawDiff(fields []string) (map[contentEntry]struct{}, error) {
	if len(fields)%2 != 0 {
		return nil, errors.New("git diff --raw: truncated record")
	}
	entries := make(map[contentEntry]struct{})
	for i := 0; i < len(fields); i += 2 {
		header, path := fields[i], fields[i+1]
		if len(header)+len(path) > landedMaxRecordBytes {
			return nil, fmt.Errorf("git diff --raw: record exceeds %d bytes", landedMaxRecordBytes)
		}
		if !strings.HasPrefix(header, ":") || path == "" {
			return nil, fmt.Errorf("git diff --raw: malformed record %q %q", header, path)
		}
		parts := strings.Fields(header[1:])
		if len(parts) != 5 || !validMode(parts[0]) || !validMode(parts[1]) ||
			!objectID(parts[2]) || !objectID(parts[3]) || !validStatus(parts[4]) {
			return nil, fmt.Errorf("git diff --raw: malformed header %q", header)
		}
		entries[contentEntry{path: path, mode: parts[1], blob: parts[3]}] = struct{}{}
	}
	return entries, nil
}

// validMode reports whether s is a six digit octal file mode.
func validMode(s string) bool {
	if len(s) != 6 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '7' {
			return false
		}
	}
	return true
}

// validStatus reports whether s is a one-letter raw diff status.
func validStatus(s string) bool {
	return len(s) == 1 && s[0] >= 'A' && s[0] <= 'Z'
}

// diffBlobSet returns the new-side entries of git diff from to.
func diffBlobSet(repo, from, to string, budget *landedBudget) (map[contentEntry]struct{}, error) {
	fields, err := runLandedBounded(repo, budget, '\x00',
		"diff", "--raw", "-z", "--no-renames", "--no-abbrev", from, to)
	if err != nil {
		return nil, err
	}
	return parseRawDiff(fields)
}

// sameBlobSet reports whether a and b hold the same entries.
func sameBlobSet(a, b map[contentEntry]struct{}) bool {
	if len(a) != len(b) {
		return false
	}
	for entry := range a {
		if _, ok := b[entry]; !ok {
			return false
		}
	}
	return true
}

// exactSubjectCandidates parses git log --format=%H%x00%s lines and returns the
// commit ids whose subject equals message. A malformed record is an error.
func exactSubjectCandidates(records []string, message string) ([]string, error) {
	var candidates []string
	for _, rec := range records {
		sha, subject, ok := strings.Cut(rec, "\x00")
		if !ok || !objectID(sha) || strings.Contains(subject, "\x00") {
			return nil, fmt.Errorf("git log record %q: malformed", rec)
		}
		if subject == message {
			candidates = append(candidates, sha)
		}
	}
	return candidates, nil
}

// LandedCommit proves whether base already holds a commit with message's
// subject whose content matches the diff from fork to verifiedSHA. It searches
// only first-parent commits of fork..base, compares each candidate's new-side
// blob set against that diff, and never writes or fetches.
//
// A single matching candidate returns its sha and found true; no exact-subject
// candidate returns found false with a nil error. Empty arguments, an
// unresolvable revision, a git failure, malformed output, a timeout, an output
// cap overrun, a candidate whose content differs and two matching candidates
// are errors.
func LandedCommit(repo, base, fork, verifiedSHA, message string) (sha string, found bool, err error) {
	switch {
	case base == "":
		return "", false, errors.New("landed commit: base is empty")
	case fork == "":
		return "", false, errors.New("landed commit: fork is empty")
	case verifiedSHA == "":
		return "", false, errors.New("landed commit: verified sha is empty")
	case message == "":
		return "", false, errors.New("landed commit: message is empty")
	}
	budget := &landedBudget{}
	forkSHA, err := resolveLandedCommit(repo, fork, budget)
	if err != nil {
		return "", false, err
	}
	baseSHA, err := resolveLandedCommit(repo, base, budget)
	if err != nil {
		return "", false, err
	}
	verified, err := resolveLandedCommit(repo, verifiedSHA, budget)
	if err != nil {
		return "", false, err
	}
	records, err := runLandedBounded(repo, budget, '\n',
		"log", "--first-parent", "--fixed-strings", "--grep="+message,
		"--format=%H%x00%s", forkSHA+".."+baseSHA)
	if err != nil {
		return "", false, err
	}
	candidates, err := exactSubjectCandidates(records, message)
	if err != nil {
		return "", false, err
	}
	if len(candidates) == 0 {
		return "", false, nil
	}
	var verifiedSet map[contentEntry]struct{}
	matched := ""
	for _, candidate := range candidates {
		if verifiedSet == nil {
			verifiedSet, err = diffBlobSet(repo, forkSHA, verified, budget)
			if err != nil {
				return "", false, err
			}
		}
		candidateSet, err := diffBlobSet(repo, candidate+"^", candidate, budget)
		if err != nil {
			return "", false, err
		}
		if !sameBlobSet(candidateSet, verifiedSet) {
			return "", false, fmt.Errorf("commit %s has the task's subject and its content does not match verified %s", candidate, verifiedSHA)
		}
		if matched != "" {
			return "", false, fmt.Errorf("commits %s and %s both have the task's subject and matching content: ambiguous", matched, candidate)
		}
		matched = candidate
	}
	return matched, true, nil
}
