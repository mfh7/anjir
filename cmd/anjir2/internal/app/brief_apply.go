package app

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
// its branch and the scratch folder are removed on every path.
func briefApply(repo string, text []byte, p config.Project) []briefcheck.Line {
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
	id := fmt.Sprintf("b-%x", sum[:4]) // short: a test socket under TMPDIR must stay under 104 bytes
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
	if err := gitx.RemoveLandWorktree(repo, dir, branch); err != nil {
		return fail("remove a leftover worktree: %v", err)
	}
	// Registered before the add: git can register the worktree and its branch
	// and still fail, for example in a post-checkout hook.
	defer func() { _ = gitx.RemoveLandWorktree(repo, dir, branch) }()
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
	cmd := exec.Command("sh", "-c", p.TestCmd)
	cmd.Dir = dir
	cmd.Stdout = log
	cmd.Stderr = log
	cmd.SysProcAttr = gateProcAttr()
	cmd.Env = append(os.Environ(), "TMPDIR="+scratchDir)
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
