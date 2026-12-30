package herdr

import (
	"context"
	"errors"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// guardFixture is queueFixture with an unblocked agent and a fake input guard
// that counts its calls.
func guardFixture(t *testing.T, clear bool) (*Owned, *blockedRunner, *fakeQueue, *int) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	o, br, q := queueFixture(t, true)
	br.blocked = false
	calls := 0
	o.SetInputGuard(func(_ context.Context, pane string) bool {
		calls++
		return clear
	})
	return o, br, q, &calls
}

func TestSendTypedTextQueuesAndTypesNothing(t *testing.T) {
	o, br, q, calls := guardFixture(t, false)
	res, err := o.Send(context.Background(), "mgr", "hello")
	if err != nil || res != QueuedTyping {
		t.Fatalf("Send = %v, %v; want QueuedTyping, nil", res, err)
	}
	if br.prompts() != 0 || *calls != 1 {
		t.Errorf("prompts %d, guard calls %d; want 0 and 1", br.prompts(), *calls)
	}
	if len(q.msgs) != 1 || q.msgs[0] != (queuedMsg{"mgr", "manager", "hello"}) {
		t.Errorf("queue = %+v", q.msgs)
	}
	if err := o.Prompt(context.Background(), "arch", "x"); err != nil {
		t.Errorf("Prompt = %v, want nil for a queued message", err)
	}
}

func TestSendClearLineTypes(t *testing.T) {
	o, br, q, calls := guardFixture(t, true)
	res, err := o.Send(context.Background(), "mgr", "hello")
	if err != nil || res != Sent || br.prompts() != 1 || q.enqueues != 0 || *calls != 1 {
		t.Fatalf("Send = %v, %v; prompts %d, enqueues %d, guard %d", res, err, br.prompts(), q.enqueues, *calls)
	}
}

func TestSendNoSeatPaneSkipsGuard(t *testing.T) {
	o, br, q, calls := guardFixture(t, false)
	res, err := o.Send(context.Background(), "worker", "go")
	if err != nil || res != Sent || br.prompts() != 1 || *calls != 0 || q.enqueues != 0 {
		t.Fatalf("Send = %v, %v; prompts %d, guard %d", res, err, br.prompts(), *calls)
	}
}

func TestSendPendingQueuesFirstWithoutGuard(t *testing.T) {
	o, br, q, calls := guardFixture(t, true)
	q.msgs = []queuedMsg{{"mgr", "manager", "older"}}
	res, err := o.Send(context.Background(), "mgr", "newer")
	if err != nil || res != Queued || br.prompts() != 0 || *calls != 0 || len(q.msgs) != 2 {
		t.Fatalf("Send = %v, %v; prompts %d, guard %d, queue %d", res, err, br.prompts(), *calls, len(q.msgs))
	}
}

func TestSendClearLineBlockedAgentStillQueues(t *testing.T) {
	o, br, q, _ := guardFixture(t, true)
	br.blocked = true
	res, err := o.Send(context.Background(), "mgr", "hello")
	if err != nil || res != Queued || len(q.msgs) != 1 {
		t.Fatalf("Send = %v, %v; queue %+v", res, err, q.msgs)
	}
}

func TestSendTypedTextEnqueueErrorIsReturned(t *testing.T) {
	o, br, q, _ := guardFixture(t, false)
	q.enqueueErr = errors.New("disk full")
	if _, err := o.Send(context.Background(), "mgr", "hello"); err == nil || br.prompts() != 0 {
		t.Fatalf("Send err = %v, prompts %d; want an error and no typing", err, br.prompts())
	}
}

func TestDeliverNeverCallsGuard(t *testing.T) {
	o, br, _, calls := guardFixture(t, false)
	if err := o.Deliver(context.Background(), "mgr", "older"); err != nil {
		t.Fatalf("Deliver = %v", err)
	}
	if *calls != 0 || br.prompts() != 1 {
		t.Errorf("guard calls %d, prompts %d; want 0 and 1", *calls, br.prompts())
	}
}
