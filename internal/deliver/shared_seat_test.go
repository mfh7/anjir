package deliver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/seathold"
)

// sharedAdmission is what Admit reports for a manager pane /a shares with us.
var sharedAdmission = herdr.Admission{Tag: "[b] ", Seat: "manager", Home: "/a"}

// TestDeliverSharedSeat: a shared seat pane gets its tag once on the native
// text (derived Claude socket or Pi frame); the inbox file and the pointer stay
// untagged, as Send and QueueMessage tag them; a held seat queues its pointer
// and dials no socket; a pane shared as the other seat is refused, nothing written.
func TestDeliverSharedSeat(t *testing.T) {
	const pid = 4242
	// claude returns a Claude pane admitted as a and the socket path its process derives.
	claude := func(t *testing.T, a herdr.Admission) (*derivedPanes, string) {
		return &derivedPanes{fakePanes: &fakePanes{session: claudeSession("sess-1"), admission: a},
			procs: []herdr.ForegroundProc{{PID: pid, Name: "claude"}}}, filepath.Join(claudeDir(t), fmt.Sprintf("%d.sock", pid))
	}
	t.Run("claude native", func(t *testing.T) {
		env(t)
		fp, sock := claude(t, sharedAdmission)
		srv := newSocketServerAt(t, sock)
		res, err := Deliver(context.Background(), fp, target(t, ""), "pm", "pm: hello")
		if err != nil || !res.Native {
			t.Fatalf("Deliver = %+v, %v; want native", res, err)
		}
		if line := srv.got(); !strings.Contains(line, `"content":"[b] pm: hello"`) {
			t.Errorf("the socket received %q, want the text with one tag", line)
		}
		if len(fp.sent) != 0 || len(fp.queued) != 0 {
			t.Errorf("sent %v, queued %v; want nothing beside the socket line", fp.sent, fp.queued)
		}
	})
	t.Run("fallback", func(t *testing.T) {
		env(t)
		fp := &fakePanes{admission: sharedAdmission}
		res, err := Deliver(context.Background(), fp, target(t, ""), "pm", "pm: hello")
		if err != nil || res.Path == "" {
			t.Fatalf("Deliver = %+v, %v; want the inbox file", res, err)
		}
		if len(fp.sent) != 1 || fp.sent[0] != "anjir2: message from pm, read "+res.Path {
			t.Errorf("sent %q, want the untagged pointer line (Send tags it)", fp.sent)
		}
		if data, err := os.ReadFile(res.Path); err != nil || string(data) != "pm: hello\n" {
			t.Errorf("inbox file = %q, %v; want the untagged text", data, err)
		}
	})
	t.Run("held", func(t *testing.T) {
		env(t)
		held := sharedAdmission
		held.Held = true
		fp, sock := claude(t, held)
		lc := listenCount(t, sock)
		res, err := Deliver(context.Background(), fp, target(t, ""), "", "hello")
		if err != nil || res.Native || !res.Held || !res.Queued || res.QueueOnly || res.Path == "" {
			t.Fatalf("Deliver = %+v, %v; want the held inbox path with a queued pointer", res, err)
		}
		if n := lc.stop(t); n != 0 {
			t.Errorf("the socket of a held seat took %d connections, want none", n)
		}
		wantPointerQueued(t, fp.fakePanes, res)
	})
	t.Run("other seat", func(t *testing.T) {
		env(t)
		other := sharedAdmission
		other.Seat = "architect"
		fp, sock := claude(t, other)
		lc := listenCount(t, sock)
		tgt := target(t, "")
		_, err := Deliver(context.Background(), fp, tgt, "", "hello")
		if err == nil || err.Error() != "deliver: pane p1 is shared as the architect seat, not the manager seat" {
			t.Fatalf("Deliver = %v; want the seat refusal", err)
		}
		if n := lc.stop(t); n != 0 || len(fp.sent) != 0 || len(fp.queued) != 0 {
			t.Errorf("socket took %d, sent %v, queued %v; want nothing", n, fp.sent, fp.queued)
		}
		if _, err := os.Stat(tgt.InboxDir); !os.IsNotExist(err) {
			t.Errorf("inbox stat = %v; want no inbox for a refused message", err)
		}
	})
	t.Run("pi native", func(t *testing.T) {
		env(t)
		dir := piDir(t)
		file := filepath.Join(dir, "session.jsonl")
		t.Setenv(PiDirEnv, dir)
		recv := newPiAckServer(t, dir, piTestTerminal, file)
		fp := &piPanes{fakePanes: &fakePanes{session: piSession(file), admission: sharedAdmission}}
		res, err := Deliver(context.Background(), fp, target(t, ""), "", "hello")
		if err != nil || !res.Native {
			t.Fatalf("Deliver = %+v, %v; want native", res, err)
		}
		var req piRequest
		if err := json.Unmarshal([]byte(recv.next()), &req); err != nil || req.Text != "[b] hello" {
			t.Errorf("frame text = %q, %v; want the text with one tag", req.Text, err)
		}
	})
	t.Run("pi refusal", func(t *testing.T) {
		env(t)
		dir := piDir(t)
		t.Setenv(PiDirEnv, dir)
		fp := &piPanes{fakePanes: &fakePanes{session: piSession(filepath.Join(dir, "session.jsonl")), admission: sharedAdmission}}
		res, err := Deliver(context.Background(), fp, target(t, ""), "", "hello")
		if err != nil || !res.QueueOnly {
			t.Fatalf("Deliver = %+v, %v; want the queue-only fallback", res, err)
		}
		wantPointerQueued(t, fp.fakePanes, res)
	})
}

// TestDeliverExpiredHoldAdmitsFirst: a target with an expired hold read is
// admitted before anything is written: a foreign, unlisted or other-seat pane
// is refused with its own text and nothing written; a shared seat is held.
func TestDeliverExpiredHoldAdmitsFirst(t *testing.T) {
	expired := func(t *testing.T) Target {
		tgt := target(t, "")
		tgt.HoldAt = time.Now().Add(-seathold.MaxSend - time.Second)
		return tgt
	}
	otherSeat := sharedAdmission
	otherSeat.Seat = "architect"
	unlisted := &herdr.OtherRepoError{Pane: "p1", Got: "/a", Want: "/b"}
	for name, c := range map[string]struct {
		fp   *fakePanes
		want string
	}{
		"foreign pane":    {&fakePanes{ownsErr: errors.New("pane owner: not in this repo")}, "deliver: pane owner: not in this repo"},
		"unlisted in A":   {&fakePanes{ownsErr: unlisted}, "deliver: " + unlisted.Error()},
		"other seat of A": {&fakePanes{admission: otherSeat}, "deliver: pane p1 is shared as the architect seat, not the manager seat"},
	} {
		t.Run(name, func(t *testing.T) {
			env(t)
			tgt := expired(t)
			_, err := Deliver(context.Background(), c.fp, tgt, "", "hello")
			if err == nil || err.Error() != c.want {
				t.Fatalf("Deliver = %v, want %s", err, c.want)
			}
			if len(c.fp.sent) != 0 || len(c.fp.queued) != 0 || c.fp.ownCalls != 1 {
				t.Errorf("sent %v, queued %v, admitted %d times; want nothing and one admission", c.fp.sent, c.fp.queued, c.fp.ownCalls)
			}
			if _, err := os.Stat(tgt.InboxDir); !os.IsNotExist(err) {
				t.Errorf("inbox stat = %v; want no inbox", err)
			}
		})
	}
	t.Run("admitted shared seat", func(t *testing.T) {
		env(t)
		fp := &fakePanes{session: claudeSession("sess-1"), admission: sharedAdmission}
		res, err := Deliver(context.Background(), fp, expired(t), "", "hello")
		if err != nil || !res.Held || !res.Queued || res.QueueOnly || res.Path == "" {
			t.Fatalf("Deliver = %+v, %v; want the held path with a queued pointer", res, err)
		}
		wantPointerQueued(t, fp, res)
		if data, err := os.ReadFile(res.Path); err != nil || string(data) != "hello\n" {
			t.Errorf("inbox file = %q, %v; want the untagged text", data, err)
		}
		if left := time.Until(fp.deadline); left <= 0 || left > seathold.MaxSend {
			t.Errorf("the admission had %v left, want a fresh bound of at most MaxSend", left)
		}
	})
}

// wantPointerQueued checks that nothing was typed and that the one untagged
// pointer to res.Path was queued (QueueMessage tags it).
func wantPointerQueued(t *testing.T, fp *fakePanes, res Result) {
	t.Helper()
	if len(fp.sent) != 0 || len(fp.queued) != 1 || fp.queued[0] != "anjir2: message, read "+res.Path {
		t.Errorf("sent %q, queued %q; want nothing typed and one untagged pointer queued", fp.sent, fp.queued)
	}
}
