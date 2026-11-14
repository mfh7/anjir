package deliver

import (
	"context"
	"testing"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

func TestTypingQueuedPointerIsMarked(t *testing.T) {
	env(t)
	fp := &fakePanes{result: herdr.QueuedTyping}
	res, err := Deliver(context.Background(), fp, target(t, ""), "", "hello")
	if err != nil || !res.Queued || !res.Typing || res.Path == "" {
		t.Fatalf("Deliver = %+v, %v; want queued, typing, with a path", res, err)
	}
	fp = &fakePanes{result: herdr.Queued}
	res, err = Deliver(context.Background(), fp, target(t, ""), "", "hello")
	if err != nil || res.Typing {
		t.Fatalf("blocked-pane queue = %+v, %v; want Typing false", res, err)
	}
}

func TestNativeSendTypesNothingAndIsNotTyping(t *testing.T) {
	env(t)
	srv := newSocketServer(t)
	fp := &fakePanes{session: claudeSession("sess-new"), result: herdr.QueuedTyping}
	res, err := Deliver(context.Background(), fp, target(t, srv.path), "pm", "hello")
	if err != nil || !res.Native || res.Typing || res.Queued || len(fp.sent) != 0 {
		t.Fatalf("Deliver = %+v, %v, sent %v; want native only", res, err, fp.sent)
	}
}
