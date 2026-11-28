package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// deadlineRunner is a fake herdr that answers each `pane list` with out and
// records, for every call, how far its context's deadline lies ahead.
type deadlineRunner struct {
	out   string
	calls int
	ahead []time.Duration
}

func (r *deadlineRunner) Run(ctx context.Context, args ...string) (string, error) {
	r.calls++
	if len(args) < 2 || args[0] != "pane" || args[1] != "list" {
		return "", errors.New("unexpected herdr call")
	}
	if d, ok := ctx.Deadline(); ok {
		r.ahead = append(r.ahead, time.Until(d))
	} else {
		r.ahead = append(r.ahead, -1)
	}
	return r.out, nil
}

// TestHookPaneOneCallNoRetry: the per-call hooks ask herdr at most once,
// under hookPaneTimeout, and never wait for a pane to appear.
func TestHookPaneOneCallNoRetry(t *testing.T) {
	t.Run("session no pane carries", func(t *testing.T) {
		t.Setenv("HERDR_PANE_ID", "w8:pENV")
		r := &deadlineRunner{out: noSessionPaneList}
		got := New(Opts{Herdr: r}).hookPane(context.Background(), t.TempDir(), "sess-x")
		if got != "w8:pENV" || r.calls != 1 {
			t.Fatalf("pane = %q after %d calls, want w8:pENV after 1", got, r.calls)
		}
		if a := r.ahead[0]; a <= 0 || a > hookPaneTimeout {
			t.Errorf("the call's deadline lies %v ahead, want at most %v", a, hookPaneTimeout)
		}
	})
	t.Run("a miss falls back to the env pane", func(t *testing.T) {
		t.Setenv("HERDR_PANE_ID", "w8:pENV")
		r := &seqRunner{replies: []paneReply{
			{out: noSessionPaneList},
			{out: paneListWith("w8:pNEW", "s")},
		}}
		got := New(Opts{Herdr: r}).hookPane(context.Background(), t.TempDir(), "s")
		if got != "w8:pENV" || r.calls != 1 {
			t.Errorf("pane = %q after %d calls, want w8:pENV after 1 (no second list)", got, r.calls)
		}
	})
	t.Run("outside herdr", func(t *testing.T) {
		t.Setenv("HERDR_PANE_ID", "")
		r := &paneListRunner{out: paneListWith("mgr-pane", "sess-1")}
		got := New(Opts{Herdr: r}).hookPane(context.Background(), t.TempDir(), "sess-1")
		if got != "" || r.calls != 0 {
			t.Errorf("pane = %q after %d calls, want \"\" and no call", got, r.calls)
		}
		repo, _ := gitRepoLedger(t)
		out, err := runPreToolUse(t, repo, "", `{"session_id":"sess-1","tool_name":"Write","tool_input":{"file_path":"main.go"}}`, r)
		if err != nil || out != "" || r.calls != 0 {
			t.Errorf("pre-tool-use outside herdr: out = %q, err = %v, calls = %d; want nothing and no call", out, err, r.calls)
		}
	})
	t.Run("manager edit from a listed pane", func(t *testing.T) {
		repo, _ := gitRepoLedger(t)
		r := &paneListRunner{out: paneListWith("mgr-pane", "sess-1")}
		out, err := runPreToolUse(t, repo, "w8:pSTALE", `{"session_id":"sess-1","tool_name":"Write","tool_input":{"file_path":"main.go"}}`, r)
		if err != nil || out != editDenyLine(t) || r.calls != 1 {
			t.Errorf("out = %q, err = %v, calls = %d; want the edit deny after 1 call", out, err, r.calls)
		}
	})
	t.Run("non-seat session pays one call", func(t *testing.T) {
		repo, _ := gitRepoLedger(t)
		r := &paneListRunner{out: noSessionPaneList}
		out, err := runPreToolUse(t, repo, "w8:pOTHER", `{"session_id":"made-up","tool_name":"Write","tool_input":{"file_path":"main.go"}}`, r)
		if err != nil || out != "" || r.calls != 1 {
			t.Errorf("out = %q, err = %v, calls = %d; want nothing after 1 call", out, err, r.calls)
		}
	})
	t.Run("user prompt from a listed pane", func(t *testing.T) {
		repo := sessionLedger(t, sessionSettings())
		writeUserProject(t, repo, "test_cmd = \"true\"\n")
		r := &paneListRunner{out: paneListWith("mgr-pane", "sess-1")}
		out, err := runUserPrompt(t, repo, "w8:pSTALE", userPromptStdin("sess-1"), r)
		if err != nil || !strings.Contains(out, "([language] seats)") || r.calls != 1 {
			t.Errorf("out = %q, err = %v, calls = %d; want the seat's language line after 1 call", out, err, r.calls)
		}
	})
}
