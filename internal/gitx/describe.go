package gitx

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Description is where HEAD stands, for display.
type Description struct {
	// Version is the nearest tag, "<tag>+N" when HEAD is N commits after it,
	// and the short sha when the repository has no tag.
	Version string
	// Sha is the 7-character sha of HEAD.
	Sha string
}

// afterTag matches the suffix git describe adds after a tag: "-N-g<sha>".
var afterTag = regexp.MustCompile(`^(.+)-(\d+)-g[0-9a-f]+$`)

// Describe reads HEAD's version in the form of git describe --tags. It only
// reads: no fetch, no network.
func Describe(repo string) (Description, error) {
	sha, err := run(repo, "rev-parse", "--short=7", "HEAD")
	if err != nil {
		return Description{}, err
	}
	d := Description{Version: sha, Sha: sha}
	out, err := run(repo, "describe", "--tags")
	if err != nil {
		// No tag reachable: the short sha is the version.
		return d, nil
	}
	if m := afterTag.FindStringSubmatch(out); m != nil {
		n, _ := strconv.Atoi(m[2])
		d.Version = m[1] + "+" + strconv.Itoa(n)
	} else {
		d.Version = out
	}
	return d, nil
}

// AheadBehind counts the commits HEAD is ahead of and behind its upstream, as
// of the last fetch. hasUpstream is false, with no error, when the branch has
// no upstream (or HEAD is detached). It only reads: no fetch, no network.
func AheadBehind(repo string) (ahead, behind int, hasUpstream bool, err error) {
	if _, uerr := run(repo, "rev-parse", "--verify", "--quiet", "@{u}"); uerr != nil {
		// Without an upstream the command exits 1 with no output.
		return 0, 0, false, nil
	}
	out, err := run(repo, "rev-list", "--left-right", "--count", "@{u}...HEAD")
	if err != nil {
		return 0, 0, false, err
	}
	f := strings.Fields(out)
	if len(f) != 2 {
		return 0, 0, false, fmt.Errorf("git rev-list --count: unexpected output %q", out)
	}
	behind, errB := strconv.Atoi(f[0])
	ahead, errA := strconv.Atoi(f[1])
	if errA != nil || errB != nil {
		return 0, 0, false, fmt.Errorf("git rev-list --count: unexpected output %q", out)
	}
	return ahead, behind, true, nil
}
