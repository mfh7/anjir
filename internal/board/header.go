package board

import (
	"strings"
	"sync"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/disk"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// Results of the last landed task's test event.
const (
	TestPass = "pass"
	TestFail = "fail"
)

const (
	// gitEvery and diskEvery are how often the header reads git and the disk.
	// The live board reloads every second; these keep git and statfs off most
	// of those reloads.
	gitEvery  = 5 * time.Second
	diskEvery = 30 * time.Second
	// defaultMinFreeDiskGB is the project's floor when it sets none.
	defaultMinFreeDiskGB = 5
)

// Header is the data of the board's header line. A field that could not be
// read is left empty; the view then leaves it out.
type Header struct {
	// Version is the tag, "<tag>+N" after it, or the short sha without a tag.
	Version string
	// Branch is the checked-out branch, or the short sha on a detached HEAD.
	Branch string
	// Sha is the 7-character sha of HEAD; empty when Describe failed.
	Sha string
	// HasUpstream is true when the branch has an upstream; Ahead and Behind are
	// then counted as of the last fetch.
	HasUpstream   bool
	Ahead, Behind int
	// Dirty is the number of changed files.
	Dirty int
	// Test is TestPass or TestFail from the last landed task, "" when no task
	// has landed.
	Test string
	// HasDisk is true when DiskFree is known.
	HasDisk  bool
	DiskFree uint64
	// MinFreeDiskGB is the project's floor for DiskFree, in GiB.
	MinFreeDiskGB int
}

// HeaderReader is what the header reads. The real one is gitx and disk; tests
// inject a fake.
type HeaderReader interface {
	Describe(repo string) (version, sha string, err error)
	Branch(repo string) (string, error)
	AheadBehind(repo string) (ahead, behind int, hasUpstream bool, err error)
	Dirty(repo string) (int, error)
	Free(repo string) (uint64, error)
}

// GitDisk is the HeaderReader of the real repository and disk.
type GitDisk struct{}

// Describe is gitx.Describe.
func (GitDisk) Describe(repo string) (string, string, error) {
	d, err := gitx.Describe(repo)
	return d.Version, d.Sha, err
}

// Branch is gitx.CurrentBranch.
func (GitDisk) Branch(repo string) (string, error) { return gitx.CurrentBranch(repo) }

// AheadBehind is gitx.AheadBehind.
func (GitDisk) AheadBehind(repo string) (int, int, bool, error) { return gitx.AheadBehind(repo) }

// Dirty is the number of files gitx.DirtyFiles reports.
func (GitDisk) Dirty(repo string) (int, error) {
	files, err := gitx.DirtyFiles(repo)
	return len(files), err
}

// Free is the free space of the filesystem of repo.
func (GitDisk) Free(repo string) (uint64, error) { return disk.FreeBytes(disk.Nearest(repo)) }

// HeaderCache keeps the header's git and disk reads off the frame path: git is
// read at most every five seconds and the disk at most every thirty, whatever
// the number of frames. A failed read is kept for the same time, so a broken
// repository is not asked again every second. It is safe for concurrent use.
type HeaderCache struct {
	r HeaderReader

	mu      sync.Mutex
	repo    string
	gitAt   time.Time
	diskAt  time.Time
	git     Header
	free    uint64
	freeOK  bool
	started bool
}

// NewHeaderCache returns a cache over r.
func NewHeaderCache(r HeaderReader) *HeaderCache { return &HeaderCache{r: r} }

// get returns the git and disk fields of repo at now, reading only the parts
// whose last read is older than their period. Only the clock now decides.
func (c *HeaderCache) get(repo string, now time.Time) Header {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.started || c.repo != repo {
		c.repo, c.started = repo, true
		c.gitAt, c.diskAt = time.Time{}, time.Time{}
	}
	if c.gitAt.IsZero() || now.Sub(c.gitAt) >= gitEvery || now.Before(c.gitAt) {
		c.git = c.readGit(repo)
		c.gitAt = now
	}
	if c.diskAt.IsZero() || now.Sub(c.diskAt) >= diskEvery || now.Before(c.diskAt) {
		c.free, c.freeOK = 0, false
		if n, err := c.r.Free(repo); err == nil {
			c.free, c.freeOK = n, true
		}
		c.diskAt = now
	}
	h := c.git
	h.HasDisk, h.DiskFree = c.freeOK, c.free
	return h
}

// readGit reads the git fields one by one; a failed read leaves only its own
// field empty.
func (c *HeaderCache) readGit(repo string) Header {
	var h Header
	version, sha, derr := c.r.Describe(repo)
	if derr == nil {
		h.Version = version
		h.Sha = sha
	}
	if b, err := c.r.Branch(repo); err == nil && b != "" {
		h.Branch = b
	} else if derr == nil {
		h.Branch = sha
	}
	if a, b, ok, err := c.r.AheadBehind(repo); err == nil && ok {
		h.HasUpstream, h.Ahead, h.Behind = true, a, b
	}
	if n, err := c.r.Dirty(repo); err == nil {
		h.Dirty = n
	}
	return h
}

// loadHeader adds the cached git and disk fields and the project's disk floor
// to h, which already holds the test result. A nil cache adds nothing.
func loadHeader(repo string, h Header, opts Options) Header {
	if opts.Header == nil {
		return h
	}
	g := opts.Header.get(repo, opts.Now)
	g.Test = h.Test
	g.MinFreeDiskGB = defaultMinFreeDiskGB
	if p, _, err := config.LoadForRead(repo); err == nil {
		g.MinFreeDiskGB = p.MinFreeDiskGB
	}
	return g
}

// test event lines written by internal/flow. These are local copies of the
// prefixes; internal/board must not import internal/flow.
const (
	// internal/flow/gate.go reviewTestsLine: a note for the reviewer, not a
	// test result; the next older test event decides.
	reviewerTestNotePrefix = "scope: tests for the reviewer: "
	// internal/flow/land_merge.go:166: the base moved during the run and the
	// tests passed on the merge.
	landTestsPassedSuffix = "; the tests passed on the merge"
	// internal/flow/land_merge.go:160: the tests failed on the merge with the
	// base <base> <sha>.
	landPrefix = "land: "
	// internal/flow/apply.go: the re-test line of an apply onto a moved head.
	applyPrefix = "apply: "
)

// lastLandedTest is the result of the test event of the task that reached done
// last (by end time, then id): TestPass when its newest test event says
// "pass", or is a land or apply line reporting the tests passed on the merge;
// TestFail when it says "fail" or is a land or apply line reporting the tests
// failed. A "scope: tests for the reviewer: ..." note is skipped, and the next
// older test event decides. "" when no task is done or it has no deciding test
// event.
func lastLandedTest(tasks []ledger.Task, events map[string][]ledger.Event) string {
	var best *ledger.Task
	var bestAt time.Time
	for i := range tasks {
		t := &tasks[i]
		if t.Status != "done" {
			continue
		}
		at := time.Time{}
		if t.FinishedAt.Valid {
			at = parseTime(t.FinishedAt.String)
		}
		if best == nil || at.After(bestAt) || (at.Equal(bestAt) && IDCmp(t.ID, best.ID) > 0) {
			best, bestAt = t, at
		}
	}
	if best == nil {
		return ""
	}
	ev := events[best.ID]
	for i := len(ev) - 1; i >= 0; i-- {
		if ev[i].Kind == "test" {
			line := ev[i].Line
			if strings.HasPrefix(line, reviewerTestNotePrefix) {
				continue
			}
			if strings.HasPrefix(line, landPrefix) || strings.HasPrefix(line, applyPrefix) {
				if strings.HasSuffix(line, landTestsPassedSuffix) {
					return TestPass
				}
				return TestFail
			}
			if strings.HasPrefix(line, "pass") {
				return TestPass
			}
			return TestFail
		}
	}
	return ""
}
