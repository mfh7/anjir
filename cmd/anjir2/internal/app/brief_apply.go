package app

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// briefApply applies the brief's diff block to a fresh worktree of the base
// branch and runs the project's test_cmd there under the worker timeout, with
// TMPDIR set to a scratch folder. The output goes to a log under ~/.anjir2 that
// a finding names. A brief with no diff block gets one skip line. The worktree,
// its branch and the scratch folder are removed on every path. Each run's four
// names carry its own id, so concurrent checks of one brief share no name and
// a run removes only what it created (GitHub #28).
func briefApply(repo string, text []byte, p config.Project) (out []briefcheck.Line) {
	diff, ok := briefcheck.DiffBlock(text)
	if !ok {
		return []briefcheck.Line{{Tag: briefcheck.TagSkip, Text: "apply: no diff block"}}
	}
	fail := func(format string, args ...any) []briefcheck.Line {
		return []briefcheck.Line{{Tag: briefcheck.TagFail, Text: "apply: " + fmt.Sprintf(format, args...)}}
	}
	base, err := briefBase(repo, p)
	if err != nil {
		return fail("no base branch: %v", err)
	}
	sum := sha256.Sum256([]byte(diff))
	id, named := briefRunId(sum)
	if !named {
		return fail("no free run name: all %d run names of this process are live brief checks", briefRunWrap)
	}
	defer briefRunFree(id)
	scratchDir, err := scratch.Create(repo, id)
	if err != nil {
		return fail("no scratch folder: %v", err)
	}
	defer func() { _ = scratch.Remove(repo, id) }()
	patch := filepath.Join(scratchDir, "brief.diff")
	if err := os.WriteFile(patch, []byte(diff), 0o600); err != nil {
		return fail("write the diff block: %v", err)
	}
	dir, branch := filepath.Join(p.WorktreesDir, id), "anjir2/"+id
	// A leftover of this exact name can only be an interrupted run whose pid
	// came back: a live run carries another number.
	if err := gitx.RemoveLandWorktree(repo, dir, branch); err != nil {
		return fail("remove a leftover worktree: %v", err)
	}
	// Registered before the add: git can register the worktree and its branch
	// and still fail, for example in a post-checkout hook.
	defer func() {
		if err := gitx.RemoveLandWorktree(repo, dir, branch); err != nil {
			out = append(out, briefcheck.Line{Tag: briefcheck.TagWarn, Text: fmt.Sprintf(
				"apply: the worktree or branch %s may be left: %s", branch, errLine(err))})
		}
	}()
	if err := gitx.AddLandWorktree(repo, dir, branch, base); err != nil {
		return fail("add a worktree of %s: %v", base, err)
	}
	if err := gitx.ApplyPatch(dir, patch); err != nil {
		return fail("the diff block does not apply to %s: %v", base, err)
	}
	logDir, err := repoLogPath(repo, "briefs")
	if err != nil {
		return fail("%v", err)
	}
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return fail("create the log directory: %v", err)
	}
	logPath := filepath.Join(logDir, id+".log")
	log, err := os.Create(logPath)
	if err != nil {
		return fail("open the log: %v", err)
	}
	defer log.Close()
	timeout := time.Duration(p.WorkerTimeoutMinutes) * time.Minute
	cmd := gitx.ShellCommand(context.Background(), p.TestCmd)
	cmd.Dir = dir
	cmd.Stdout = log
	cmd.Stderr = log
	cmd.SysProcAttr = gateProcAttr()
	cmd.Env = p.Environ(os.Environ(), "TMPDIR="+scratchDir)
	started := time.Now()
	timedOut, err := runTree(cmd, timeout)
	switch {
	case timedOut:
		return fail("test_cmd did not finish within %s on %s with the diff block (output in %s)", timeout, base, logPath)
	case err != nil:
		return fail("test_cmd fails on %s with the diff block: %v (output in %s)", base, err, logPath)
	}
	return []briefcheck.Line{{Tag: briefcheck.TagOK, Text: fmt.Sprintf(
		"apply: the diff block applies to %s and test_cmd passes (%s)", base, time.Since(started).Round(time.Second))}}
}

// briefRunWrap is the size of the run-number space of one process: 36^3.
const briefRunWrap = 46656

// briefRunSeq counts the briefApply runs of one process; briefRunLive marks
// the numbers its live runs hold.
var (
	briefRunSeq  atomic.Uint64
	briefRunMu   sync.Mutex
	briefRunLive = map[uint64]bool{}
)

// briefRunId names one run's scratch folder, worktree and branch, and log: the
// 8-hex diff hash, then the base-36 process id and a base-36 run number. The
// number advances modulo 36^3 but is never reused while its run lives: a live
// number is skipped, and one with no number free - 46656 live checks at once
// in one process - takes no name at all (GitHub #28). briefRunFree returns a
// number when its run is done.
//
// short like the hash name it replaces: a test socket under TMPDIR must stay
// under 104 bytes. The bounds are by construction: a pid is a positive int
// under 2^31 < 36^6, and a number under 36^3, so the id is at most
// 2+8+1+6+1+3 = 21 bytes. TestBriefApplyRunNamesPerRun measures the budget
// and tests the live-number skip and the refusal.
func briefRunId(sum [sha256.Size]byte) (string, bool) {
	head := fmt.Sprintf("b-%x-%s-", sum[:4], strconv.FormatInt(int64(os.Getpid()), 36))
	briefRunMu.Lock()
	defer briefRunMu.Unlock()
	for range briefRunWrap {
		n := briefRunSeq.Add(1) % briefRunWrap
		if !briefRunLive[n] {
			briefRunLive[n] = true
			return head + strconv.FormatUint(n, 36), true
		}
	}
	return "", false
}

// briefRunFree releases the run number of id after its run cleaned up.
func briefRunFree(id string) {
	tail := id[strings.LastIndexByte(id, '-')+1:]
	if n, err := strconv.ParseUint(tail, 36, 32); err == nil {
		briefRunMu.Lock()
		delete(briefRunLive, n)
		briefRunMu.Unlock()
	}
}
