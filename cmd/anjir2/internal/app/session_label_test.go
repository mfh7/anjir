package app

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

// sessionLabelRunner is the fake herdr of the session-start label tests. `pane
// list` answers list (or listErr); `pane rename` is recorded with how many
// bytes the hook had printed by then, and fails with renameErr. Every other
// call is an error. No test in this file runs a real herdr.
type sessionLabelRunner struct {
	list      string
	listErr   error
	renameErr error
	out       *bytes.Buffer
	calls     [][]string
	printed   []int
}

func (r *sessionLabelRunner) Run(_ context.Context, args ...string) (string, error) {
	r.calls = append(r.calls, append([]string(nil), args...))
	switch {
	case len(args) >= 2 && args[0] == "pane" && args[1] == "list":
		return r.list, r.listErr
	case len(args) == 4 && args[0] == "pane" && args[1] == "rename":
		r.printed = append(r.printed, r.out.Len())
		return "", r.renameErr
	}
	return "", errors.New("unexpected herdr call")
}

// renames returns the pane rename calls, each as pane then label.
func (r *sessionLabelRunner) renames() [][2]string {
	var got [][2]string
	for _, c := range r.calls {
		if len(c) == 4 && c[0] == "pane" && c[1] == "rename" {
			got = append(got, [2]string{c[2], c[3]})
		}
	}
	return got
}

// startLabel runs SessionStartContext with r as herdr and envPane as
// HERDR_PANE_ID, and returns what was printed on stdout and on stderr and
// the error.
func startLabel(t *testing.T, repo, envPane string, r *sessionLabelRunner, stdin string) (string, string, error) {
	t.Helper()
	t.Setenv("HERDR_PANE_ID", envPane)
	var out, errOut bytes.Buffer
	r.out = &out
	err := New(Opts{Herdr: r, Stderr: &errOut}).SessionStartContext(context.Background(), repo, strings.NewReader(stdin), &out)
	return out.String(), errOut.String(), err
}

// TestSessionStartLabelsSeatPane: on every source, a seat session whose pane
// herdr binds to the hook's session id gets exactly one rename to its seat
// label, "architect" or "manager", after the whole block is printed and, for a
// /clear, after the refresh time is recorded.
func TestSessionStartLabelsSeatPane(t *testing.T) {
	for _, source := range []string{"startup", "resume", "clear", "compact"} {
		for _, seat := range []struct{ pane, label string }{{"w8:pEX", "architect"}, {"w8:pMGR", "manager"}} {
			t.Run(source+" "+seat.label, func(t *testing.T) {
				repo := sessionLedger(t, hookSettings())
				r := &sessionLabelRunner{list: paneListWith(seat.pane, "sess-1")}
				out, errOut, err := startLabel(t, repo, "", r, `{"source":"`+source+`","session_id":"sess-1"}`)
				if err != nil || errOut != "" {
					t.Fatalf("SessionStartContext: err = %v, stderr = %q", err, errOut)
				}
				if !strings.Contains(out, "for the "+seat.label+" seat") {
					t.Fatalf("output = %q, want the %s block", out, seat.label)
				}
				want := [2]string{seat.pane, seat.label}
				if got := r.renames(); len(got) != 1 || got[0] != want {
					t.Fatalf("pane rename calls = %v, want exactly %v", got, want)
				}
				if r.printed[0] != len(out) {
					t.Errorf("rename ran after %d of %d printed bytes, want after the whole block", r.printed[0], len(out))
				}
				if _, ok := sessionRefresh(t, repo, seat.label); ok != (source == "clear") {
					t.Errorf("refresh.%s.confirmed recorded = %v for source %s", seat.label, ok, source)
				}
			})
		}
	}
}

// TestSessionStartLabelSilentCases: no session id calls no herdr; a pane from
// the HERDR_PANE_ID fallback (no pane carries the session, the lookup fails,
// or two panes carry it) is never renamed; a failed rename changes neither
// stdout, stderr nor the error; a bound pane that is no seat is not renamed.
func TestSessionStartLabelSilentCases(t *testing.T) {
	repo := sessionLedger(t, hookSettings())
	const withID = `{"source":"startup","session_id":"sess-1"}`
	base := &sessionLabelRunner{list: paneListWith("w8:pEX", "sess-1")}
	want, _, err := startLabel(t, repo, "", base, withID)
	if err != nil || !strings.Contains(want, "for the architect seat") {
		t.Fatalf("baseline: out = %q, err = %v", want, err)
	}

	noID := &sessionLabelRunner{list: paneListWith("w8:pEX", "sess-1")}
	if out, errOut, err := startLabel(t, repo, "w8:pEX", noID, `{"source":"startup"}`); err != nil || errOut != "" || !strings.Contains(out, "for the architect seat") {
		t.Errorf("no session id: out = %q, stderr = %q, err = %v", out, errOut, err)
	}
	if len(noID.calls) != 0 {
		t.Errorf("no session id: herdr calls = %v, want none", noID.calls)
	}

	two := `{"result":{"panes":[` +
		`{"agent":"claude","agent_session":{"agent":"claude","kind":"id","source":"herdr:claude","value":"sess-1"},"pane_id":"w8:pEX"},` +
		`{"agent":"claude","agent_session":{"agent":"claude","kind":"id","source":"herdr:claude","value":"sess-1"},"pane_id":"w8:pTWO"}]}}`
	for _, tc := range []struct {
		name string
		r    *sessionLabelRunner
	}{
		{"no pane carries the session", &sessionLabelRunner{list: noSessionPaneList}},
		{"lookup fails", &sessionLabelRunner{listErr: errors.New("herdr: not running")}},
		{"two panes carry the session", &sessionLabelRunner{list: two}},
	} {
		out, errOut, err := startLabel(t, repo, "w8:pEX", tc.r, withID)
		if err != nil || errOut != "" || out != want {
			t.Errorf("%s: out = %q, stderr = %q, err = %v; want the baseline block only", tc.name, out, errOut, err)
		}
		if got := tc.r.renames(); len(got) != 0 {
			t.Errorf("%s: pane rename calls = %v, want none for a HERDR_PANE_ID fallback", tc.name, got)
		}
	}

	failing := &sessionLabelRunner{list: paneListWith("w8:pEX", "sess-1"), renameErr: errors.New("herdr: rename refused")}
	if out, errOut, err := startLabel(t, repo, "", failing, withID); err != nil || errOut != "" || out != want {
		t.Errorf("failed rename: out = %q, stderr = %q, err = %v; want the baseline block only", out, errOut, err)
	}
	if got := failing.renames(); len(got) != 1 {
		t.Errorf("failed rename: pane rename calls = %v, want one attempt", got)
	}

	other := &sessionLabelRunner{list: paneListWith("w8:pSOMEWHERE", "sess-1")}
	if out, errOut, err := startLabel(t, repo, "", other, withID); err != nil || errOut != "" || out != "" {
		t.Errorf("no seat: out = %q, stderr = %q, err = %v; want nothing", out, errOut, err)
	}
	if got := other.renames(); len(got) != 0 {
		t.Errorf("no seat: pane rename calls = %v, want none", got)
	}
}
