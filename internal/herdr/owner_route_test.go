package herdr

import (
	"context"
	"testing"
)

// routeFixture is guardFixture with a recording seat route.
func routeFixture(t *testing.T) (*Owned, *blockedRunner, *fakeQueue, *[]string) {
	t.Helper()
	o, br, q, _ := guardFixture(t, true)
	var calls []string
	o.SetSeatRoute(func(_ context.Context, pane, text string) bool {
		calls = append(calls, pane+": "+text)
		return true
	})
	return o, br, q, &calls
}

// TestSeatRouteTakesASeatPromptAndTypesNothing: a taken message types nothing.
func TestSeatRouteTakesASeatPromptAndTypesNothing(t *testing.T) {
	o, br, q, calls := routeFixture(t)
	if err := o.Prompt(context.Background(), "mgr", "hello"); err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	if len(*calls) != 1 || (*calls)[0] != "mgr: hello" {
		t.Fatalf("route calls = %v, want one for mgr", *calls)
	}
	if br.prompts() != 0 || q.enqueues != 0 {
		t.Errorf("prompts %d, enqueues %d; want nothing typed and nothing queued", br.prompts(), q.enqueues)
	}
}

// TestSeatRouteNeverRoutesAWorker: a worker pane keeps the typed path.
func TestSeatRouteNeverRoutesAWorker(t *testing.T) {
	o, br, _, calls := routeFixture(t)
	if err := o.Prompt(context.Background(), "worker", "go"); err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	if len(*calls) != 0 {
		t.Errorf("route calls = %v, want none for a worker", *calls)
	}
	if br.prompts() != 1 {
		t.Errorf("prompts = %d, want the worker line typed", br.prompts())
	}
}

// TestSeatRouteFalseKeepsTheTypedPath: a declined route leaves the typed path.
func TestSeatRouteFalseKeepsTheTypedPath(t *testing.T) {
	o, br, _, _ := guardFixture(t, true)
	o.SetSeatRoute(func(context.Context, string, string) bool { return false })
	if err := o.Notify(context.Background(), "mgr", "hello"); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if br.prompts() != 1 {
		t.Errorf("prompts = %d, want the line typed", br.prompts())
	}
}

// TestSeatRouteAfterTheHoldRule: a held seat queues before the route runs.
func TestSeatRouteAfterTheHoldRule(t *testing.T) {
	o, br, q, calls := routeFixture(t)
	o.SetHold(func(seat string) bool { return seat == "manager" })
	if err := o.Prompt(context.Background(), "mgr", "hello"); err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	if len(*calls) != 0 {
		t.Errorf("route calls = %v, want none for a held seat", *calls)
	}
	if len(q.msgs) != 1 || q.msgs[0] != (queuedMsg{"mgr", "manager", "hello"}) {
		t.Errorf("queue = %+v, want the held line", q.msgs)
	}
	if br.prompts() != 0 {
		t.Errorf("prompts = %d, want nothing typed", br.prompts())
	}
}

// TestSeatRouteAfterTheQueueRule: a pending message keeps its order.
func TestSeatRouteAfterTheQueueRule(t *testing.T) {
	o, br, q, calls := routeFixture(t)
	q.msgs = []queuedMsg{{"mgr", "manager", "older"}}
	if err := o.Prompt(context.Background(), "mgr", "hello"); err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	if len(*calls) != 0 || len(q.msgs) != 2 || br.prompts() != 0 {
		t.Errorf("calls %v, queue %+v, prompts %d; want the message queued behind the older one", *calls, q.msgs, br.prompts())
	}
}

// TestSeatRouteBeforeTheTypingGuard: a screen the guard cannot read (a Pi
// screen has no Claude marker) does not stop a native send.
func TestSeatRouteBeforeTheTypingGuard(t *testing.T) {
	o, br, q, calls := routeFixture(t)
	o.SetInputGuard(func(context.Context, string) bool { return false })
	if err := o.Prompt(context.Background(), "mgr", "hello"); err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	if len(*calls) != 1 || br.prompts() != 0 || q.enqueues != 0 {
		t.Errorf("calls %v, prompts %d, enqueues %d; want the native route and nothing typed", *calls, br.prompts(), q.enqueues)
	}
}

// TestSeatRouteDeclinedThenTheTypingGuardQueues: a declined route leaves the
// busy line to the guard, which queues.
func TestSeatRouteDeclinedThenTheTypingGuardQueues(t *testing.T) {
	o, br, q, _ := guardFixture(t, false)
	o.SetSeatRoute(func(context.Context, string, string) bool { return false })
	res, err := o.Send(context.Background(), "mgr", "hello")
	if err != nil || res != QueuedTyping {
		t.Fatalf("Send = %v, %v; want QueuedTyping", res, err)
	}
	if len(q.msgs) != 1 || br.prompts() != 0 {
		t.Errorf("queue %+v, prompts %d; want the message queued and nothing typed", q.msgs, br.prompts())
	}
}

// TestSendNeverTakesTheSeatRoute: the fallback pointer edge types, so a native
// send is never tried twice.
func TestSendNeverTakesTheSeatRoute(t *testing.T) {
	o, br, _, calls := routeFixture(t)
	res, err := o.Send(context.Background(), "mgr", "anjir2: message, read /x")
	if err != nil || res != Sent {
		t.Fatalf("Send = %v, %v", res, err)
	}
	if len(*calls) != 0 {
		t.Errorf("route calls = %v, want none from Send", *calls)
	}
	if br.prompts() != 1 {
		t.Errorf("prompts = %d, want the pointer line typed", br.prompts())
	}
}

// TestSeatRouteNotCalledForAForeignPane: the ownership check runs first.
func TestSeatRouteNotCalledForAForeignPane(t *testing.T) {
	o, br, q, calls := routeFixture(t)
	o.Client = New(&ownerRunner{cwd: t.TempDir()})
	if err := o.Prompt(context.Background(), "mgr", "hello"); err == nil {
		t.Fatal("Prompt on a foreign pane: want the ownership refusal")
	}
	if len(*calls) != 0 || br.prompts() != 0 || q.enqueues != 0 {
		t.Errorf("calls %v, prompts %d, enqueues %d; want nothing", *calls, br.prompts(), q.enqueues)
	}
}
