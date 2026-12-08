package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/seathold"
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
	return func(ctx context.Context, pane string, refused *herdr.OtherRepoError) (string, string, bool) {
		b, ok := sharedSettings(ctx, repo, managerPaneKey, architectPaneKey)
		if !ok || (b[managerPaneKey] == pane) == (b[architectPaneKey] == pane) {
			return "", "", false
		}
		key, seat := managerPaneKey, "manager"
		if b[architectPaneKey] == pane {
			key, seat = architectPaneKey, "architect"
		}
		if !servedSeat(ctx, refused, key, pane) {
			return "", "", false
		}
		return sharedTag(refused.Want), seat, true
	}
}

// sharedTag is the tag a shared seat puts before a message of the repository
// whose main worktree is main: "[<base of main>] ".
func sharedTag(main string) string {
	return "[" + filepath.Base(main) + "] "
}

// servedSeat is rules 2 and 3 of sharedSeat for the seat setting key: H, the
// repository of the refused pane, names pane as that seat, and an entry of H's
// serves resolves to B, the repository that sends; both read in one snapshot.
func servedSeat(ctx context.Context, refused *herdr.OtherRepoError, key, pane string) bool {
	h, ok := sharedSettings(ctx, refused.Got, key, servesKey)
	return ok && h[key] == pane && servesLists(h[servesKey], refused.Want)
}

// servesLists reports whether an entry of a serves value resolves to repo; an
// entry that no longer resolves is skipped.
func servesLists(serves, repo string) bool {
	for _, e := range strings.Split(serves, ",") {
		if e != "" && sameResolved(e, repo) {
			return true
		}
	}
	return false
}

// servesHint is the text added to a refusal of a pane of another repository H
// when H's serves lists no entry that resolves to B, the repository that sends
// (H without a ledger lists none): " (<H> does not list <B> in serves)". It is
// empty when H lists B, so the refusal has another cause, and when H's ledger
// cannot be read or ctx is done.
func servesHint(ctx context.Context, refused *herdr.OtherRepoError) string {
	if ctx.Err() != nil {
		return ""
	}
	l, err := openTurnLedger(refused.Got)
	if err != nil {
		return ""
	}
	serves := ""
	if l != nil {
		defer l.Close()
		if serves, _, err = l.Setting(servesKey); err != nil || ctx.Err() != nil {
			return ""
		}
	}
	if servesLists(serves, refused.Want) {
		return ""
	}
	return fmt.Sprintf(" (%s does not list %s in serves)", refused.Got, refused.Want)
}

// refusalHint is servesHint for err when it is the owner check's refusal of a
// pane of another repository, else "".
func refusalHint(ctx context.Context, err error) string {
	var other *herdr.OtherRepoError
	if !errors.As(err, &other) {
		return ""
	}
	return servesHint(ctx, other)
}

// seatHold is the hold check of repo's client. An empty home is repo's own
// refresh hold: a hold that cannot be read is not held. A non-empty home is the
// repository of a shared seat: a done ctx, a missing or unreadable ledger and a
// malformed hold (homeHeld) count as held, so the line waits.
func seatHold(repo string) func(ctx context.Context, seat, home string) bool {
	return func(ctx context.Context, seat, home string) bool {
		if home == "" {
			l, err := openTurnLedger(repo)
			if err != nil || l == nil {
				return false
			}
			defer l.Close()
			held, err := seathold.Held(l, seat, time.Now())
			return err == nil && held
		}
		v, ok := sharedSettings(ctx, home, seathold.Keys(seat)...)
		return !ok || homeHeld(v, seat, time.Now())
	}
}

// homeHeld is seathold.HeldFrom for the repository of a shared seat, where a
// malformed hold counts as held: a state none of the refresher's, a
// wrap-requested or cleared state without a since, or a since that does not
// parse.
func homeHeld(v map[string]string, seat string, now time.Time) bool {
	state, since := v[seathold.StateKey(seat)], v[seathold.SinceKey(seat)]
	switch state {
	case "", "normal", "stuck":
	case seathold.StateWrapRequested, seathold.StateCleared:
		if since == "" {
			return true
		}
	default:
		return true
	}
	if _, err := time.Parse(time.RFC3339Nano, since); since != "" && err != nil {
		return true
	}
	return seathold.HeldFrom(v, seat, now)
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
