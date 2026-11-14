package gitx

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// ErrNotFastForward is returned when the remote refuses a push because the
// branch is not a fast-forward of what the remote holds.
var ErrNotFastForward = errors.New("not a fast-forward")

// Push pushes branch to remote with `git push <remote> refs/heads/<branch>:refs/heads/<branch>`:
// an explicit refspec, so remote.<name>.push or push.default cannot map the push
// to another destination. One branch, no tags, never forced (no leading +), so
// the remote takes it only as a fast-forward.
// push.followTags from the user's git configuration is switched off, so no tag
// goes along. A refusal for that reason is reported as ErrNotFastForward. Under test the
// repository must be inside the temp directory and the remote must be a local
// path inside it too: Push sends commits out of the repository.
func Push(repo, remote, branch string) error {
	if err := guardWrites(repo); err != nil {
		return err
	}
	if err := guardRemote(repo, remote); err != nil {
		return err
	}
	if _, err := run(repo, "push", "--no-follow-tags", remote, "refs/heads/"+branch+":refs/heads/"+branch); err != nil {
		if s := err.Error(); strings.Contains(s, "non-fast-forward") || strings.Contains(s, "fetch first") {
			return fmt.Errorf("%w: %w", ErrNotFastForward, err)
		}
		return err
	}
	return nil
}

// guardRemote refuses, inside a test binary, a remote whose URL is not an
// absolute local path inside the temp directory (a file:// URL counts as its
// path). A remote that is a network URL, or that cannot be read, fails closed.
func guardRemote(repo, remote string) error {
	if !underTestBinary() {
		return nil
	}
	// The fetch URL and every push URL (a pushurl or pushInsteadOf can differ
	// from it) must be inside the temp directory.
	for _, args := range [][]string{{"remote", "get-url", "--all", remote}, {"remote", "get-url", "--push", "--all", remote}} {
		out, err := run(repo, args...)
		if err != nil {
			return fmt.Errorf("gitx %s: refusing to push inside a test: %w", repo, err)
		}
		for url := range strings.SplitSeq(out, "\n") {
			path := strings.TrimPrefix(strings.TrimSpace(url), "file://")
			if !filepath.IsAbs(path) {
				return fmt.Errorf("gitx %s: refusing to push to remote %q (%s) inside a test: not a local absolute path", repo, remote, url)
			}
			if outside, err := outsideTemp(path); err != nil || outside {
				return fmt.Errorf("gitx %s: refusing to push to remote %q (%s) outside the temp directory inside a test", repo, remote, url)
			}
		}
	}
	return nil
}
