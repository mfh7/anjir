package gitx

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// syncTimeout bounds all git commands of one BaseSync read together: they share
// one context, so the whole read cannot take longer than this.
const syncTimeout = 2 * time.Second

// BaseSync counts the commits the configured local base branch is ahead of and
// behind its configured remote-tracking ref, as of the last fetch. It never
// fetches and never writes.
//
// remote names a remote and base a branch; both are checked as complete refs
// first, so revision syntax such as "main~1" cannot resolve to a commit other
// than the one the ref names. The local ref is refs/heads/<base>, the tracking
// ref refs/remotes/<remote>/<base>.
//
// ok is false when the count is unknown: an empty remote or base, a ref that is
// not a valid ref name and a ref that does not resolve are unknown without an
// error, because a board with nothing to compare draws no comparison. Every
// other failure, a timeout and a canceled context included, returns an error and
// leaves ok false.
func BaseSync(repo, remote, base string) (ahead, behind int, ok bool, err error) {
	if remote == "" || base == "" {
		return 0, 0, false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), syncTimeout)
	defer cancel()
	return baseSync(ctx, repo, remote, base)
}

// baseSync is BaseSync under a caller's context, so a test can cancel it.
func baseSync(ctx context.Context, repo, remote, base string) (int, int, bool, error) {
	localRef := "refs/heads/" + base
	trackingRef := "refs/remotes/" + remote + "/" + base
	for _, ref := range []string{localRef, trackingRef} {
		_, err := runBounded(ctx, repo, "check-ref-format", ref)
		if err == nil {
			continue
		}
		if cerr := contextErr(ctx); cerr != nil {
			return 0, 0, false, cerr
		}
		if exitCode(err) == 1 {
			return 0, 0, false, nil
		}
		return 0, 0, false, err
	}
	local, err := verifyCommit(ctx, repo, localRef)
	if err != nil || local == "" {
		return 0, 0, false, err
	}
	tracking, err := verifyCommit(ctx, repo, trackingRef)
	if err != nil || tracking == "" {
		return 0, 0, false, err
	}
	// The OIDs are resolved once, so refs that move between the two reads and
	// the count cannot change what is compared. The pair is not an atomic
	// snapshot of the repository.
	out, err := runBounded(ctx, repo, "rev-list", "--left-right", "--count", tracking+"..."+local)
	if err != nil {
		if cerr := contextErr(ctx); cerr != nil {
			return 0, 0, false, cerr
		}
		return 0, 0, false, err
	}
	f := strings.Fields(out)
	if len(f) != 2 {
		return 0, 0, false, fmt.Errorf("git rev-list --left-right --count: unexpected output %q", out)
	}
	behind, errB := strconv.Atoi(f[0])
	ahead, errA := strconv.Atoi(f[1])
	if errA != nil || errB != nil || behind < 0 || ahead < 0 {
		return 0, 0, false, fmt.Errorf("git rev-list --left-right --count: unexpected output %q", out)
	}
	return ahead, behind, true, nil
}

// verifyCommit is the commit OID the exact ref points at, "" when the ref does
// not exist.
func verifyCommit(ctx context.Context, repo, ref string) (string, error) {
	out, err := runBounded(ctx, repo, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err == nil {
		return out, nil
	}
	if cerr := contextErr(ctx); cerr != nil {
		return "", cerr
	}
	if exitCode(err) == 1 {
		return "", nil
	}
	return "", err
}

// runBounded runs one git command in repo under ctx and returns its trimmed
// output. A failure wraps the exit error and git's output. A context that ended
// fails closed: the error says so instead of the killed process.
func runBounded(ctx context.Context, repo string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return string(out), fmt.Errorf("git %s: %w", strings.Join(args, " "), ctx.Err())
		}
		return string(out), fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// contextErr wraps ctx's error when ctx has ended, nil otherwise.
func contextErr(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("base sync: %w", err)
	}
	return nil
}

// exitCode is the exit status of a failed command, or -1 when it has none.
func exitCode(err error) int {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return -1
}
