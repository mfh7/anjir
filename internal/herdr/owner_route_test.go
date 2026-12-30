package herdr

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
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
	o.SetHold(func(_ context.Context, seat, _ string) bool { return seat == "manager" })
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

// piPaneRunner is blockedRunner whose pane get reports the agent the test
// names, so Owned can identify a Pi seat.
type piPaneRunner struct {
	*blockedRunner
	agent string
}

func (r *piPaneRunner) Run(ctx context.Context, args ...string) (string, error) {
	if len(args) >= 3 && args[0] == "pane" && args[1] == "get" {
		r.calls = append(r.calls, args)
		return fmt.Sprintf(`{"result":{"pane":{"pane_id":%q,"cwd":%q,"agent":%q,"agent_status":"idle"}}}`, args[2], r.cwd, r.agent), nil
	}
	return r.blockedRunner.Run(ctx, args...)
}

// piRouteFixture is guardFixture with a pane herdr reports as the given agent.
func piRouteFixture(t *testing.T, agent string, clear bool) (*Owned, *piPaneRunner, *fakeQueue, *int) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	main := t.TempDir()
	br := &blockedRunner{ownerRunner: &ownerRunner{cwd: main}, blocked: false}
	pr := &piPaneRunner{blockedRunner: br, agent: agent}
	res := &resolverMap{mains: map[string]string{main: main}}
	o := NewOwned(New(pr), main, res.resolve, nil)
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
	calls := 0
	o.SetInputGuard(func(context.Context, string) bool { calls++; return clear })
	return o, pr, q, &calls
}

// TestPiSeatRefusalQueuesWithoutEditor: every Pi seat message that the native
// route does not take is queued exactly once, with no editor read, no typed
// line and no key. A worker and a known non-Pi seat keep the old typed path.
func TestPiSeatRefusalQueuesWithoutEditor(t *testing.T) {
	t.Run("prompt", func(t *testing.T) {
		o, pr, q, calls := piRouteFixture(t, "pi", true)
		if err := o.Prompt(context.Background(), "mgr", "hello"); err != nil {
			t.Fatalf("Prompt: %v", err)
		}
		if len(q.msgs) != 1 || q.msgs[0] != (queuedMsg{"mgr", "manager", "hello"}) {
			t.Errorf("queue = %+v, want the one line", q.msgs)
		}
		if *calls != 0 || pr.prompts() != 0 || len(pr.typed()) != 0 {
			t.Errorf("guard %d, prompts %d, typed %v; want nothing typed or read", *calls, pr.prompts(), pr.typed())
		}
	})

	t.Run("notify", func(t *testing.T) {
		o, pr, q, calls := piRouteFixture(t, "pi", true)
		if err := o.Notify(context.Background(), "arch", "hello"); err != nil {
			t.Fatalf("Notify: %v", err)
		}
		if len(q.msgs) != 1 || q.msgs[0] != (queuedMsg{"arch", "architect", "hello"}) {
			t.Errorf("queue = %+v, want the one line", q.msgs)
		}
		if *calls != 0 || pr.prompts() != 0 {
			t.Errorf("guard %d, prompts %d; want nothing typed or read", *calls, pr.prompts())
		}
	})

	t.Run("declined route", func(t *testing.T) {
		o, pr, q, calls := piRouteFixture(t, "pi", true)
		routed := 0
		o.SetSeatRoute(func(context.Context, string, string) bool { routed++; return false })
		if err := o.Prompt(context.Background(), "mgr", "hello"); err != nil {
			t.Fatalf("Prompt: %v", err)
		}
		if routed != 1 || len(q.msgs) != 1 {
			t.Errorf("route calls %d, queue %+v; want one declined route and one queued line", routed, q.msgs)
		}
		if *calls != 0 || pr.prompts() != 0 {
			t.Errorf("guard %d, prompts %d; want nothing typed or read", *calls, pr.prompts())
		}
	})

	t.Run("send", func(t *testing.T) {
		o, pr, q, calls := piRouteFixture(t, "pi", true)
		res, err := o.Send(context.Background(), "mgr", "anjir2: message, read /x")
		if err != nil || res != Queued {
			t.Fatalf("Send = %v, %v; want Queued", res, err)
		}
		if len(q.msgs) != 1 {
			t.Errorf("queue = %+v, want the one line", q.msgs)
		}
		if *calls != 0 || pr.prompts() != 0 {
			t.Errorf("guard %d, prompts %d; want nothing typed or read", *calls, pr.prompts())
		}
	})

	t.Run("queue failure is returned", func(t *testing.T) {
		o, pr, q, _ := piRouteFixture(t, "pi", true)
		q.enqueueErr = errors.New("disk full")
		if err := o.Prompt(context.Background(), "mgr", "hello"); err == nil {
			t.Fatal("Prompt: want the failed enqueue")
		}
		if pr.prompts() != 0 {
			t.Errorf("prompts = %d, want nothing typed", pr.prompts())
		}
	})

	t.Run("worker keeps the typed path", func(t *testing.T) {
		o, pr, q, calls := piRouteFixture(t, "pi", true)
		if err := o.Prompt(context.Background(), "worker", "go"); err != nil {
			t.Fatalf("Prompt: %v", err)
		}
		if len(q.msgs) != 0 || pr.prompts() != 1 || *calls != 0 {
			t.Errorf("queue %+v, prompts %d, guard %d; want the worker line typed", q.msgs, pr.prompts(), *calls)
		}
	})

	t.Run("known non-Pi keeps the guard", func(t *testing.T) {
		o, pr, q, calls := piRouteFixture(t, "claude", false)
		res, err := o.Send(context.Background(), "mgr", "hello")
		if err != nil || res != QueuedTyping {
			t.Fatalf("Send = %v, %v; want QueuedTyping", res, err)
		}
		if *calls != 1 || pr.prompts() != 0 || len(q.msgs) != 1 {
			t.Errorf("guard %d, prompts %d, queue %+v; want one guarded read and one queue", *calls, pr.prompts(), q.msgs)
		}
	})
}

// TestQueueMessageNeverTypes: the queue-only operation checks ownership and the
// configured seat, propagates failures and never types or reads the editor.
func TestQueueMessageNeverTypes(t *testing.T) {
	t.Run("foreign pane", func(t *testing.T) {
		o, pr, q, calls := piRouteFixture(t, "pi", true)
		o.Client = New(&ownerRunner{cwd: t.TempDir()})
		if err := o.QueueMessage(context.Background(), "mgr", "hello"); err == nil {
			t.Fatal("QueueMessage on a foreign pane: want an error")
		}
		if len(q.msgs) != 0 || *calls != 0 || pr.prompts() != 0 {
			t.Errorf("queue %+v, guard %d, prompts %d; want nothing", q.msgs, *calls, pr.prompts())
		}
	})

	t.Run("not a seat", func(t *testing.T) {
		o, _, q, _ := piRouteFixture(t, "pi", true)
		if err := o.QueueMessage(context.Background(), "worker", "hello"); err == nil {
			t.Fatal("QueueMessage on a worker: want an error")
		}
		if len(q.msgs) != 0 {
			t.Errorf("queue = %+v, want nothing", q.msgs)
		}
	})

	t.Run("no queue", func(t *testing.T) {
		testenv.Home(t, t.TempDir())
		main := t.TempDir()
		pr := &piPaneRunner{blockedRunner: &blockedRunner{ownerRunner: &ownerRunner{cwd: main}}, agent: "pi"}
		res := &resolverMap{mains: map[string]string{main: main}}
		o := NewOwned(New(pr), main, res.resolve, nil)
		if err := o.QueueMessage(context.Background(), "mgr", "hello"); err == nil {
			t.Fatal("QueueMessage without a queue: want an error")
		}
		if pr.prompts() != 0 {
			t.Errorf("prompts = %d, want nothing typed", pr.prompts())
		}
	})

	t.Run("enqueue failure is returned", func(t *testing.T) {
		o, pr, q, _ := piRouteFixture(t, "pi", true)
		q.enqueueErr = errors.New("disk full")
		if err := o.QueueMessage(context.Background(), "mgr", "hello"); err == nil {
			t.Fatal("QueueMessage: want the failed enqueue")
		}
		if pr.prompts() != 0 {
			t.Errorf("prompts = %d, want nothing typed", pr.prompts())
		}
	})

	t.Run("queued once without typing", func(t *testing.T) {
		o, pr, q, calls := piRouteFixture(t, "pi", true)
		if err := o.QueueMessage(context.Background(), "mgr", "hello"); err != nil {
			t.Fatalf("QueueMessage: %v", err)
		}
		if len(q.msgs) != 1 || q.msgs[0] != (queuedMsg{"mgr", "manager", "hello"}) {
			t.Errorf("queue = %+v, want the one line", q.msgs)
		}
		if *calls != 0 || pr.prompts() != 0 || len(pr.typed()) != 0 {
			t.Errorf("guard %d, prompts %d, typed %v; want nothing typed or read", *calls, pr.prompts(), pr.typed())
		}
	})
}
