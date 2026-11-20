package deliver

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

// The cures a pane session refusal names: herdr's agent integration records
// the session binding the native send needs.
const (
	claudeIntegrationCure = "(run `herdr integration install claude`, then restart the claude session in the manager pane)"
	piIntegrationCure     = "(run `herdr integration install pi`, then restart the pi session in the manager pane)"
)

// sessionPanes is a herdr stand-in with one pane session and one read error:
// fakePanes reports a nil error only, so the error case needs its own type.
type sessionPanes struct {
	*fakePanes
	err error
}

func (p *sessionPanes) PaneSession(context.Context, string) (herdr.PaneSession, error) {
	return p.session, p.err
}

// sessionResult delivers into a pane with nothing recorded, so the reason comes
// from the pane session the client reports. piDir is the Pi socket directory
// the environment names, "" for the sender's default one.
func sessionResult(t *testing.T, p Panes, pane, piDir string) Result {
	t.Helper()
	env(t)
	t.Setenv(PiDirEnv, piDir)
	tgt := target(t, "")
	tgt.Pane = pane
	tgt.Socket, tgt.SocketPane, tgt.SocketSession = "", "", ""
	res, err := Deliver(context.Background(), p, tgt, "", "the whole message")
	if err != nil {
		t.Fatalf("Deliver: %v", err)
	}
	if res.Native || res.Path == "" {
		t.Fatalf("result = %+v, want the inbox file", res)
	}
	return res
}

// TestSayClaudeCureWhenNoSessionID: a Claude pane herdr binds to no session id
// names herdr's Claude integration; a herdr read error, an unknown pane and
// another agent keep their reason bare.
func TestSayClaudeCureWhenNoSessionID(t *testing.T) {
	for _, tc := range []struct {
		name    string
		session herdr.PaneSession
		err     error
		want    string
		cure    bool
	}{
		{
			name:    "no session id",
			session: herdr.PaneSession{Exists: true, Agent: "claude"},
			want:    "herdr reports no session id for the pane " + claudeIntegrationCure,
			cure:    true,
		},
		{
			name: "herdr read error",
			err:  errors.New("socket closed"),
			want: "herdr could not read the pane session: socket closed",
		},
		{
			name:    "unknown pane",
			session: herdr.PaneSession{},
			want:    "herdr does not know the pane",
		},
		{
			name:    "other agent",
			session: herdr.PaneSession{Exists: true, Agent: "codex", SessionID: "sess-1"},
			want:    `the pane holds agent "codex", not claude`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := sessionResult(t, &sessionPanes{fakePanes: &fakePanes{session: tc.session}, err: tc.err}, "p1", "")
			if res.Why != tc.want {
				t.Errorf("Why = %q, want %q", res.Why, tc.want)
			}
			if !tc.cure && strings.Contains(res.Why, "herdr integration install") {
				t.Errorf("Why = %q, want no herdr integration cure", res.Why)
			}
		})
	}
}

// TestSayPiCureWhenNoSessionFile: a Pi pane herdr binds to no session file
// names herdr's Pi integration; a missing socket directory and an absent
// endpoint keep the receiver cure they named before.
func TestSayPiCureWhenNoSessionFile(t *testing.T) {
	dir := piDir(t)
	file := filepath.Join(dir, "session.jsonl")

	for _, tc := range []struct {
		name    string
		dir     string
		session herdr.PaneSession
		want    string
	}{
		{
			name:    "no session file",
			dir:     dir,
			session: herdr.PaneSession{Exists: true, Agent: "pi"},
			want:    "herdr reports no Pi session file for the pane " + piIntegrationCure,
		},
		{
			name:    "default directory missing",
			session: piSession(file),
			want:    "the Pi socket directory is not usable",
		},
		{
			name:    "endpoint absent",
			dir:     dir,
			session: piSession(filepath.Join(dir, "other.jsonl")),
			want:    "the Pi endpoint",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := sessionResult(t, &sessionPanes{fakePanes: &fakePanes{session: tc.session}}, "w8:pM", tc.dir)
			if !strings.Contains(res.Why, tc.want) {
				t.Errorf("Why = %q, want it to name %q", res.Why, tc.want)
			}
			if tc.name == "no session file" {
				if !strings.Contains(res.Why, "herdr integration install") {
					t.Errorf("Why = %q, want the herdr integration cure", res.Why)
				}
				return
			}
			if strings.Contains(res.Why, "herdr integration install") {
				t.Errorf("Why = %q, want no herdr integration cure", res.Why)
			}
			if !strings.HasSuffix(res.Why, piCure("manager")) {
				t.Errorf("Why = %q, want the receiver cure", res.Why)
			}
		})
	}
}
