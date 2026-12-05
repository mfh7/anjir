package quota

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/claude"
	"github.com/mfh7/anjir/v2/internal/quota/internal/liveness"
)

// ErrNotUsable is the sentinel of a claude credential whose profile answer is
// "not usable". Every other fetch error is something else (v1 LANE-PRUNE,
// quota_lib.py:976-977).
var ErrNotUsable = errors.New("claude account not usable")

// NotUsableError is the one error the gate returns for a profile that says the
// account is not usable. It names the account and the profile's reason, never
// a token or a body.
type NotUsableError struct {
	Account   string
	Reason    string
	CheckedAt time.Time
}

func (e *NotUsableError) Error() string {
	return fmt.Sprintf("%s is not usable (%s, checked %s)", e.Account, e.Reason, machineTime(e.CheckedAt))
}

func (e *NotUsableError) Unwrap() error { return ErrNotUsable }

// ClaudeGate asks the profile endpoint of a claude credential before its usage
// is read, and keeps the answer in the liveness file: one profile GET per
// profile per liveness.TTL. A nil Client is httpget's client with a 15 second
// timeout, a nil Now is time.Now, and an empty Path gates nothing (the fetcher
// reads as AnthropicFetcher).
type ClaudeGate struct {
	Client *http.Client
	URL    string
	Path   string
	Now    func() time.Time
}

// check returns a *NotUsableError when the profile behind token is not usable,
// and nil for a usable one or when there is nothing to gate: a gate without a
// path, or a token credential without a config dir, which is not a login the
// gate can key on. With a usable profile it also returns the plan and
// organization names the cached or fresh answer holds, "" when it holds none.
func (g *ClaudeGate) check(ctx context.Context, c Credential, token string) (plan, org string, err error) {
	if g == nil || g.Path == "" || c.ConfigDir == "" {
		return "", "", nil
	}
	now := time.Now()
	if g.Now != nil {
		now = g.Now()
	}
	ask := func() (bool, string, string, string, bool) {
		s, err := claude.ReadProfile(ctx, g.Client, g.URL, token)
		return s.Usable, s.Reason, s.Plan, s.Org, err == nil
	}
	e := liveness.Check(g.Path, "claude:"+filepath.Clean(c.ConfigDir), now, ask)
	if !e.Usable {
		return "", "", &NotUsableError{Account: c.Account, Reason: e.Reason, CheckedAt: e.CheckedAt}
	}
	return e.Plan, e.Org, nil
}

// notUsable handles the gate's verdict for Read and ReadHome: it writes the one
// note and reports a 0 percent reading. A fetch error that is not the gate's
// verdict is returned as it is.
func (b *Builtin) notUsable(err error, provider, harness, borrowed string) (Reading, bool, error) {
	var nu *NotUsableError
	if !errors.As(err, &nu) {
		return Reading{}, false, err
	}
	note := fmt.Sprintf("quota: %s: %s; read as 0 percent left",
		viaText(provider, harness, borrowed), nu.Error())
	b.noteOnce(provider, nu.Account, note)
	return Reading{}, true, nil
}
