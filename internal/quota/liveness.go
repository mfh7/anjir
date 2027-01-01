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

// ErrLoginEnded is the sentinel of a login-expired error whose account has a
// stored profile answer that is not usable. It is not ErrNotUsable: Read and
// ReadHome keep reporting the expired login, while Machine shows the account
// ended.
var ErrLoginEnded = errors.New("claude login ended")

// endedLoginError attaches ErrLoginEnded to a login-expired error without
// changing its text or its other unwrapped errors.
type endedLoginError struct{ err error }

func (e endedLoginError) Error() string        { return e.err.Error() }
func (e endedLoginError) Unwrap() error        { return e.err }
func (e endedLoginError) Is(target error) bool { return target == ErrLoginEnded }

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
// profile per liveness.TTL, or per 5 minutes while the answer is not usable. A
// nil Client is httpget's client with a 15 second timeout, a nil Now is
// time.Now, and an empty Path gates nothing (the fetcher reads as
// AnthropicFetcher).
type ClaudeGate struct {
	Client *http.Client
	URL    string
	Path   string
	Now    func() time.Time
}

// storedNotUsable reports whether the gate's liveness file holds a valid entry
// for the Claude config dir configDir that says the account is not usable. It
// only reads the file. A nil gate, a gate without a path and an unreadable file
// all report false.
func (g *ClaudeGate) storedNotUsable(configDir string) bool {
	if g == nil || g.Path == "" || configDir == "" {
		return false
	}
	e, ok := liveness.Load(g.Path)["claude:"+filepath.Clean(configDir)]
	return ok && !e.Usable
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
// note and reports an ended subscription reading. A fetch error that is not
// the gate's verdict is returned as it is.
func (b *Builtin) notUsable(err error, provider, harness, borrowed, account string) (Reading, bool, error) {
	var nu *NotUsableError
	if !errors.As(err, &nu) {
		return Reading{}, false, err
	}
	return b.inactiveReading(viaText(provider, harness, borrowed), account)
}
