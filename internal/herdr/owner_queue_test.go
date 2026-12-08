package herdr

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// fakeQueue is an in-memory PaneQueue.
type fakeQueue struct {
	msgs       []queuedMsg
	enqueueErr error
	pendingErr error
	enqueues   int
	pendings   int
}

type queuedMsg struct{ pane, seat, text string }

func (q *fakeQueue) Enqueue(pane, seat, text string) error {
	q.enqueues++
	if q.enqueueErr != nil {
		return q.enqueueErr
	}
	q.msgs = append(q.msgs, queuedMsg{pane, seat, text})
	return nil
}

func (q *fakeQueue) Pending(pane string) (int, error) {
	q.pendings++
	if q.pendingErr != nil {
		return 0, q.pendingErr
	}
	n := 0
	for _, m := range q.msgs {
		if m.pane == pane {
			n++
		}
	}
	return n, nil
}

// blockedRunner is an ownerRunner whose "agent prompt" fails with the herdr
// agent_blocked body while blocked is true.
type blockedRunner struct {
	*ownerRunner
	blocked bool
}

func (b *blockedRunner) Run(ctx context.Context, args ...string) (string, error) {
	if len(args) >= 2 && args[0] == "agent" && args[1] == "prompt" {
		b.calls = append(b.calls, args)
		if b.blocked {
			return "", fmt.Errorf("herdr: %s", blockedBody)
		}
		return `{"result":{"type":"ok"}}`, nil
	}
	return b.ownerRunner.Run(ctx, args...)
}

func (b *blockedRunner) prompts() int {
	n := 0
	for _, c := range b.calls {
		if len(c) >= 2 && c[0] == "agent" && c[1] == "prompt" {
			n++
		}
	}
	return n
}

func queueFixture(t *testing.T, cwdOwned bool) (*Owned, *blockedRunner, *fakeQueue) {
	t.Helper()
	main := t.TempDir()
	cwd := main
	if !cwdOwned {
		cwd = t.TempDir()
	}
	br := &blockedRunner{ownerRunner: &ownerRunner{cwd: cwd}, blocked: true}
	res := &resolverMap{mains: map[string]string{main: main, cwd: cwd}}
	o := NewOwned(New(br), main, res.resolve, nil)
	q := &fakeQueue{}
	o.SetQueue(q, func(pane string) string {
		switch pane {
		case "mgr":
			return "manager"
		case "arch":
			return "architect"
		}
		return ""
	})
	return o, br, q
}

func TestSendBlockedSeatPaneIsQueued(t *testing.T) {
	for pane, seat := range map[string]string{"mgr": "manager", "arch": "architect"} {
		o, br, q := queueFixture(t, true)
		res, err := o.Send(context.Background(), pane, "hello")
		if err != nil || res != Queued {
			t.Fatalf("%s: Send = %v, %v; want Queued, nil", pane, res, err)
		}
		if len(q.msgs) != 1 || q.msgs[0] != (queuedMsg{pane, seat, "hello"}) {
			t.Errorf("%s: queue = %+v", pane, q.msgs)
		}
		if br.prompts() != 1 {
			t.Errorf("%s: herdr prompts = %d, want 1", pane, br.prompts())
		}
		if err := o.Prompt(context.Background(), pane, "again"); err != nil {
			t.Errorf("Prompt of a queued message returned %v, want nil", err)
		}
	}
}

func TestSendBlockedWorkerPaneIsNotQueued(t *testing.T) {
	o, _, q := queueFixture(t, true)
	res, err := o.Send(context.Background(), "worker", "stall prompt")
	if !errors.Is(err, ErrAgentBlocked) || res != Sent {
		t.Fatalf("Send = %v, %v; want the blocked error", res, err)
	}
	if q.enqueues != 0 || q.pendings != 0 {
		t.Errorf("the queue was used for a worker pane: %+v", q)
	}
}

func TestSendPendingMessagesKeepOrderWithoutCallingHerdr(t *testing.T) {
	o, br, q := queueFixture(t, true)
	if _, err := o.Send(context.Background(), "mgr", "m1"); err != nil {
		t.Fatal(err)
	}
	br.blocked = false // the pane is free again, but the older message still waits
	before := br.prompts()
	for _, text := range []string{"m2", "m3"} {
		res, err := o.Send(context.Background(), "mgr", text)
		if err != nil || res != Queued {
			t.Fatalf("Send %s = %v, %v", text, res, err)
		}
	}
	if br.prompts() != before {
		t.Errorf("herdr was called while messages were pending (%d calls, %d before)", br.prompts(), before)
	}
	var got []string
	for _, m := range q.msgs {
		got = append(got, m.text)
	}
	if strings.Join(got, ",") != "m1,m2,m3" {
		t.Errorf("queue order = %v", got)
	}
}

func TestSendFreeSeatPaneIsSent(t *testing.T) {
	o, br, q := queueFixture(t, true)
	br.blocked = false
	res, err := o.Send(context.Background(), "mgr", "hi")
	if err != nil || res != Sent || br.prompts() != 1 || len(q.msgs) != 0 {
		t.Fatalf("Send = %v, %v; prompts %d, queue %v", res, err, br.prompts(), q.msgs)
	}
}

func TestQueueNeverUsedForKeysInterruptRunCommand(t *testing.T) {
	o, _, q := queueFixture(t, true)
	ctx := context.Background()
	_ = o.SendKeys(ctx, "mgr", "enter")
	_ = o.Interrupt(ctx, "mgr")
	_ = o.RunCommand(ctx, "mgr", []string{"anjir2", "board"})
	if q.enqueues != 0 || q.pendings != 0 {
		t.Errorf("queue used by keys/interrupt/run: %+v", q)
	}
}

func TestSendForeignPaneRefusedFirst(t *testing.T) {
	o, br, q := queueFixture(t, false)
	res, err := o.Send(context.Background(), "mgr", "hi")
	if err == nil || res != Sent {
		t.Fatalf("Send to a foreign pane = %v, %v; want an error", res, err)
	}
	if q.enqueues != 0 || q.pendings != 0 || br.prompts() != 0 {
		t.Errorf("foreign pane: queue %+v, prompts %d", q, br.prompts())
	}
}

func TestNotifyGoesThroughTheQueue(t *testing.T) {
	o, _, q := queueFixture(t, true)
	if err := o.Notify(context.Background(), "arch", "note"); err != nil {
		t.Fatal(err)
	}
	if len(q.msgs) != 1 || q.msgs[0].seat != "architect" {
		t.Errorf("queue = %+v", q.msgs)
	}
}

func TestSendEnqueueFailureIsReturned(t *testing.T) {
	o, _, q := queueFixture(t, true)
	q.enqueueErr = errors.New("disk full")
	res, err := o.Send(context.Background(), "mgr", "hi")
	if err == nil || !strings.Contains(err.Error(), "disk full") || res == Queued {
		t.Fatalf("Send = %v, %v; want the enqueue error", res, err)
	}
	// Pending failing is not swallowed either.
	q.enqueueErr, q.pendingErr = nil, errors.New("locked")
	if _, err := o.Send(context.Background(), "mgr", "hi"); err == nil {
		t.Error("a failing Pending check was swallowed")
	}
}

func TestSendWithoutQueueBehavesAsBefore(t *testing.T) {
	main := t.TempDir()
	br := &blockedRunner{ownerRunner: &ownerRunner{cwd: main}, blocked: true}
	res := &resolverMap{mains: map[string]string{main: main}}
	o := NewOwned(New(br), main, res.resolve, nil)
	err := o.Prompt(context.Background(), "mgr", "hi")
	if !errors.Is(err, ErrAgentBlocked) {
		t.Fatalf("Prompt without a queue = %v, want the blocked error", err)
	}
}

func TestDeliverForeignPaneRefused(t *testing.T) {
	o, br, q := queueFixture(t, false)
	br.blocked = false
	if err := o.Deliver(context.Background(), "mgr", "hi"); err == nil {
		t.Fatal("Deliver to a foreign pane returned nil")
	}
	if br.prompts() != 0 || q.enqueues != 0 || q.pendings != 0 {
		t.Errorf("foreign pane: prompts %d, queue %+v", br.prompts(), q)
	}
}

func TestDeliverIgnoresPendingQueue(t *testing.T) {
	o, br, q := queueFixture(t, true)
	br.blocked = false
	q.msgs = []queuedMsg{{"mgr", "manager", "older"}}
	if err := o.Deliver(context.Background(), "mgr", "older"); err != nil {
		t.Fatalf("Deliver = %v", err)
	}
	if br.prompts() != 1 {
		t.Errorf("herdr prompts = %d, want 1", br.prompts())
	}
	if q.enqueues != 0 || q.pendings != 0 || len(q.msgs) != 1 {
		t.Errorf("Deliver touched the queue: %+v", q)
	}
}

func TestDeliverBlockedPaneReturnsErrAgentBlocked(t *testing.T) {
	o, br, q := queueFixture(t, true)
	err := o.Deliver(context.Background(), "arch", "hi")
	if !errors.Is(err, ErrAgentBlocked) {
		t.Fatalf("Deliver = %v, want ErrAgentBlocked", err)
	}
	if q.enqueues != 0 || len(q.msgs) != 0 || br.prompts() != 1 {
		t.Errorf("blocked Deliver: queue %+v, prompts %d", q, br.prompts())
	}
}

func TestSendAndPromptUnchangedByDeliver(t *testing.T) {
	o, br, q := queueFixture(t, true)
	q.msgs = []queuedMsg{{"mgr", "manager", "m1"}}
	br.blocked = false
	res, err := o.Send(context.Background(), "mgr", "m2")
	if err != nil || res != Queued || br.prompts() != 0 {
		t.Fatalf("Send with pending = %v, %v, prompts %d", res, err, br.prompts())
	}
	if err := o.Prompt(context.Background(), "mgr", "m3"); err != nil || br.prompts() != 0 || len(q.msgs) != 3 {
		t.Fatalf("Prompt with pending: err %v, prompts %d, queue %d", err, br.prompts(), len(q.msgs))
	}
}

func TestOwnedSendQueuesWhileHeld(t *testing.T) {
	o, br, q := queueFixture(t, true)
	br.blocked = false
	o.SetHold(func(_ context.Context, seat, _ string) bool { return seat == "manager" })
	res, err := o.Send(context.Background(), "mgr", "hello")
	if err != nil || res != QueuedHold {
		t.Fatalf("Send = %v, %v; want QueuedHold", res, err)
	}
	if len(q.msgs) != 1 || q.msgs[0] != (queuedMsg{"mgr", "manager", "hello"}) {
		t.Errorf("queue = %+v, want one held line", q.msgs)
	}
	if q.enqueues != 1 {
		t.Errorf("enqueues = %d, want one", q.enqueues)
	}
	if br.prompts() != 0 {
		t.Errorf("herdr prompts = %d, want nothing typed", br.prompts())
	}
}
