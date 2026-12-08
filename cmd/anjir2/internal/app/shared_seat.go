package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

// servesKey is the local setting of a repository whose seat panes also serve
// other repositories: their main worktrees, comma separated, stored resolved;
// maxServes is how many it may list.
const (
	servesKey = "serves"
	maxServes = 16
)

// servesValue checks a serves value and returns it as stored, each entry
// resolved to its main worktree; empty clears. A relative path, an empty entry,
// a path in no git repository, a resolved path with a comma and more than
// maxServes entries are refused.
func servesValue(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	entries := strings.Split(value, ",")
	if len(entries) > maxServes {
		return "", fmt.Errorf("serves lists %d repositories; it takes at most %d", len(entries), maxServes)
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		e = strings.TrimSpace(e)
		if !filepath.IsAbs(e) {
			return "", fmt.Errorf("serves entry %q is not an absolute path", e)
		}
		main, err := mainWorktree(e)
		if err != nil {
			return "", fmt.Errorf("serves entry %s is not in a git repository: %w", e, err)
		}
		if strings.Contains(main, ",") {
			return "", fmt.Errorf("serves entry %s resolves to %s, which holds a comma", e, main)
		}
		out = append(out, main)
	}
	return strings.Join(out, ","), nil
}

// sharedSeat is the herdr.SharedSeat of repo, the repository B that sends. A
// pane whose directory is in another repository H takes B's message only when
// all three hold, read at send time:
//
//  1. exactly one of B's manager.pane and architect.pane names the pane (both
//     naming it is ambiguous and refused);
//  2. an entry of H's serves resolves to B's main worktree (an entry that no
//     longer resolves is skipped, the others still count);
//  3. H's setting of the same seat names the same pane.
//
// The tag is "[<base of B>] ". A missing or unreadable ledger or setting and a
// done ctx refuse (fail closed). The reads leave both ledgers untouched.
func sharedSeat(repo string) herdr.SharedSeat {
	return func(ctx context.Context, pane string, refused *herdr.OtherRepoError) (string, bool) {
		b, ok := sharedSettings(ctx, repo, managerPaneKey, architectPaneKey)
		if !ok || (b[managerPaneKey] == pane) == (b[architectPaneKey] == pane) {
			return "", false
		}
		key := managerPaneKey
		if b[architectPaneKey] == pane {
			key = architectPaneKey
		}
		h, ok := sharedSettings(ctx, refused.Got, key, servesKey)
		if !ok || h[key] != pane {
			return "", false
		}
		for _, e := range strings.Split(h[servesKey], ",") {
			if e != "" && sameResolved(e, refused.Want) {
				return sharedTag(refused.Want), true
			}
		}
		return "", false
	}
}

// sharedTag is the tag a shared seat puts before a message of the repository
// whose main worktree is main: "[<base of main>] ".
func sharedTag(main string) string {
	return "[" + filepath.Base(main) + "] "
}

// sharedSettings reads keys from repo's ledger in one query (ledger.Settings, one
// snapshot), opened read-only with its 5000 ms busy timeout; ctx is checked
// before the open and after the read. A missing ledger is not ok.
func sharedSettings(ctx context.Context, repo string, keys ...string) (map[string]string, bool) {
	if ctx.Err() != nil {
		return nil, false
	}
	l, err := openTurnLedger(repo)
	if err != nil || l == nil {
		return nil, false
	}
	defer l.Close()
	m, err := l.Settings(keys...)
	return m, err == nil && ctx.Err() == nil
}

// sameResolved reports whether a and b name the same directory once symbolic
// links are resolved; a path that does not resolve matches nothing.
func sameResolved(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}
