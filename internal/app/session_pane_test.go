package app

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// paneListRunner is a fake herdr: it answers `pane list` with a literal capture
// (or an error) and records whether it was called.
type paneListRunner struct {
	out   string
	err   error
	calls int
}

func (r *paneListRunner) Run(_ context.Context, args ...string) (string, error) {
	r.calls++
	if len(args) < 2 || args[0] != "pane" || args[1] != "list" {
		return "", errors.New("unexpected herdr call")
	}
	return r.out, r.err
}

// paneListWith is a `pane list` capture where the pane carries the session.
func paneListWith(pane, session string) string {
	return `{"result":{"panes":[` +
		`{"agent":null,"agent_session":null,"pane_id":"w8:pOTHER"},` +
		`{"agent":"claude","agent_session":{"agent":"claude","kind":"id","source":"herdr:claude","value":"` + session + `"},"pane_id":"` + pane + `"}]}}`
}

const noSessionPaneList = `{"result":{"panes":[{"agent":null,"agent_session":null,"pane_id":"w8:pOTHER"}]}}`

func hookSettings() map[string]string {
	return map[string]string{managerPaneKey: "w8:pMGR", architectPaneKey: "w8:pEX"}
}

func startWith(t *testing.T, repo, envPane string, r *paneListRunner, stdin string) (string, error) {
	t.Helper()
	t.Setenv("HERDR_PANE_ID", envPane)
	var out bytes.Buffer
	err := New(Opts{Herdr: r}).SessionStartContext(context.Background(), repo, strings.NewReader(stdin), &out)
	return out.String(), err
}

// TestSessionStartMovedPane: the architect started in wC:p1 and was moved to
// w8:pEX; the env is stale, herdr names the pane, the session is the architect
// and a clear records the refresh.
func TestSessionStartMovedPane(t *testing.T) {
	repo := sessionLedger(t, hookSettings())
	r := &paneListRunner{out: paneListWith("w8:pEX", "sess-1")}
	out, err := startWith(t, repo, "wC:p1", r, `{"source":"clear","session_id":"sess-1"}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "anjir2 context refresh for the architect seat (clear)\n") {
		t.Fatalf("output = %q", out)
	}
	if _, ok := sessionRefresh(t, repo, "architect"); !ok {
		t.Error("refresh.architect.confirmed not recorded")
	}
}

// TestSessionStartHerdrOverridesEnv: the env names the manager pane, but herdr
// says the session is in another pane, which is no seat.
func TestSessionStartHerdrOverridesEnv(t *testing.T) {
	repo := sessionLedger(t, hookSettings())
	r := &paneListRunner{out: paneListWith("w8:pSOMEWHERE", "sess-1")}
	out, err := startWith(t, repo, "w8:pMGR", r, `{"source":"clear","session_id":"sess-1"}`)
	if err != nil || out != "" {
		t.Fatalf("out = %q, err = %v, want nothing", out, err)
	}
	if _, ok := sessionRefresh(t, repo, "manager"); ok {
		t.Error("refresh recorded for a non-seat pane")
	}
	// And the other way: herdr names the architect pane while env is the manager's.
	r = &paneListRunner{out: paneListWith("w8:pEX", "sess-1")}
	out, _ = startWith(t, repo, "w8:pMGR", r, `{"source":"startup","session_id":"sess-1"}`)
	if !strings.Contains(out, "for the architect seat") {
		t.Errorf("herdr pane did not decide: %q", out)
	}
}

// TestSessionStartEnvFallback: herdr failing, or no pane carrying the session,
// or an empty session_id all fall back to the env.
func TestSessionStartEnvFallback(t *testing.T) {
	repo := sessionLedger(t, hookSettings())
	cases := []struct {
		name  string
		r     *paneListRunner
		stdin string
	}{
		{"herdr fails", &paneListRunner{err: errors.New("socket closed")}, `{"source":"startup","session_id":"sess-1"}`},
		{"no pane has the session", &paneListRunner{out: noSessionPaneList}, `{"source":"startup","session_id":"sess-1"}`},
		{"empty session id", &paneListRunner{out: paneListWith("w8:pEX", "sess-1")}, `{"source":"startup"}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := startWith(t, repo, "w8:pMGR", c.r, c.stdin)
			if err != nil || !strings.Contains(out, "for the manager seat") {
				t.Errorf("matching env: out = %q, err = %v", out, err)
			}
			out, err = startWith(t, repo, "w8:pNONE", c.r, c.stdin)
			if err != nil || out != "" {
				t.Errorf("non-matching env: out = %q, err = %v", out, err)
			}
		})
	}
	r := &paneListRunner{out: paneListWith("w8:pEX", "sess-1")}
	startWith(t, repo, "w8:pMGR", r, `{"source":"startup"}`)
	if r.calls != 0 {
		t.Errorf("herdr called %d times with an empty session id", r.calls)
	}
}

// TestSessionPaneTwoPanesFallsBack: more than one pane with the session is not
// a pane; the env decides.
func TestSessionPaneTwoPanesFallsBack(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pENV")
	two := `{"result":{"panes":[` +
		`{"agent_session":{"kind":"id","value":"s"},"pane_id":"w8:p1"},` +
		`{"agent_session":{"kind":"id","value":"s"},"pane_id":"w8:p2"}]}}`
	got := New(Opts{Herdr: &paneListRunner{out: two}}).sessionPane(context.Background(), t.TempDir(), "s")
	if got != "w8:pENV" {
		t.Errorf("pane = %q, want env", got)
	}
}

// slowRunner blocks until its context ends.
type slowRunner struct{}

func (slowRunner) Run(ctx context.Context, _ ...string) (string, error) {
	<-ctx.Done()
	return "", ctx.Err()
}

// TestSessionPaneTimeout: a hung herdr costs about the timeout, then the env.
func TestSessionPaneTimeout(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pENV")
	start := time.Now()
	got := New(Opts{Herdr: slowRunner{}}).sessionPane(context.Background(), t.TempDir(), "s")
	if got != "w8:pENV" || time.Since(start) > 4*time.Second {
		t.Errorf("pane = %q after %v", got, time.Since(start))
	}
}

func forwardWith(t *testing.T, repo, envPane string, r *paneListRunner) int {
	t.Helper()
	t.Setenv("HERDR_PANE_ID", envPane)
	fake := recordTurnSends(t)
	if err := New(Opts{Herdr: r}).ForwardManagerTurn(context.Background(), repo, turnInput(t, false, "hello")); err != nil {
		t.Fatal(err)
	}
	return len(fake.calls)
}

// TestForwardManagerTurnMovedPane: the manager pane moved (env stale), the
// session still forwards; a session in another pane does not, even when the env
// names the manager pane.
func TestForwardManagerTurnMovedPane(t *testing.T) {
	repo := t.TempDir()
	turnSettings(t, repo, map[string]string{architectPaneKey: "arch-pane", managerPaneKey: "w8:pMGR"})
	if n := forwardWith(t, repo, "wC:p1", &paneListRunner{out: paneListWith("w8:pMGR", "session-1")}); n != 1 {
		t.Errorf("moved manager pane: %d sends, want 1", n)
	}
	if n := forwardWith(t, repo, "w8:pMGR", &paneListRunner{out: paneListWith("w8:pELSE", "session-1")}); n != 0 {
		t.Errorf("non-manager session: %d sends, want 0", n)
	}
	if n := forwardWith(t, repo, "w8:pMGR", &paneListRunner{err: errors.New("down")}); n != 1 {
		t.Errorf("herdr down, env matches: %d sends, want 1", n)
	}
}

// paneReply is one answer of a sequenced fake herdr.
type paneReply struct {
	out string
	err error
}

// seqRunner answers its n-th `pane list` call with replies[n], and the last
// reply once they run out; it counts the calls.
type seqRunner struct {
	replies []paneReply
	calls   int
}

func (r *seqRunner) Run(_ context.Context, args ...string) (string, error) {
	if len(args) < 2 || args[0] != "pane" || args[1] != "list" {
		return "", errors.New("unexpected herdr call")
	}
	i := min(r.calls, len(r.replies)-1)
	r.calls++
	return r.replies[i].out, r.replies[i].err
}

// fastRetry runs the retry loop with a 1 ms wait for the rest of the test.
func fastRetry(t *testing.T) {
	t.Helper()
	old := sessionPaneRetry
	sessionPaneRetry = time.Millisecond
	t.Cleanup(func() { sessionPaneRetry = old })
}

// TestSessionPaneRetriesUntilPaneAppears: herdr has not tied the session to its
// pane on the first two calls; the third names it, and that pane is the answer,
// not the environment.
func TestSessionPaneRetriesUntilPaneAppears(t *testing.T) {
	fastRetry(t)
	t.Setenv("HERDR_PANE_ID", "w8:pENV")
	r := &seqRunner{replies: []paneReply{
		{out: noSessionPaneList},
		{out: noSessionPaneList},
		{out: paneListWith("w8:pEX", "s")},
	}}
	got := New(Opts{Herdr: r}).sessionPane(context.Background(), t.TempDir(), "s")
	if got != "w8:pEX" || r.calls != 3 {
		t.Errorf("pane = %q after %d calls, want w8:pEX after 3", got, r.calls)
	}
}

// TestSessionPaneFallsBackWhenNeverAppears: no pane ever carries the session;
// herdr is asked again within the bound, then the environment answers.
func TestSessionPaneFallsBackWhenNeverAppears(t *testing.T) {
	fastRetry(t)
	t.Setenv("HERDR_PANE_ID", "w8:pENV")
	r := &seqRunner{replies: []paneReply{{out: noSessionPaneList}}}
	start := time.Now()
	got := New(Opts{Herdr: r}).sessionPane(context.Background(), t.TempDir(), "s")
	elapsed := time.Since(start)
	if got != "w8:pENV" || r.calls < 2 {
		t.Errorf("pane = %q after %d calls, want env after a retry", got, r.calls)
	}
	if elapsed > sessionPaneTimeout+time.Second {
		t.Errorf("retry ran %v, past the %v bound", elapsed, sessionPaneTimeout)
	}
}

// TestSessionPaneErrorNoRetry: a herdr error on the first call is the
// environment at once.
func TestSessionPaneErrorNoRetry(t *testing.T) {
	fastRetry(t)
	t.Setenv("HERDR_PANE_ID", "w8:pENV")
	r := &seqRunner{replies: []paneReply{{err: errors.New("socket closed")}}}
	got := New(Opts{Herdr: r}).sessionPane(context.Background(), t.TempDir(), "s")
	if got != "w8:pENV" || r.calls != 1 {
		t.Errorf("pane = %q after %d calls, want env after 1", got, r.calls)
	}
}

// TestSessionPaneTwoPanesNoRetry: two panes carry the session; that is not a
// pane, so the environment answers at once.
func TestSessionPaneTwoPanesNoRetry(t *testing.T) {
	fastRetry(t)
	t.Setenv("HERDR_PANE_ID", "w8:pENV")
	two := `{"result":{"panes":[` +
		`{"agent_session":{"kind":"id","value":"s"},"pane_id":"w8:p1"},` +
		`{"agent_session":{"kind":"id","value":"s"},"pane_id":"w8:p2"}]}}`
	r := &seqRunner{replies: []paneReply{{out: two}, {out: paneListWith("w8:pEX", "s")}}}
	got := New(Opts{Herdr: r}).sessionPane(context.Background(), t.TempDir(), "s")
	if got != "w8:pENV" || r.calls != 1 {
		t.Errorf("pane = %q after %d calls, want env after 1", got, r.calls)
	}
}
