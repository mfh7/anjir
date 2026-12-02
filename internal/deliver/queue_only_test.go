package deliver

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

// TestQueueOnlyMarksOnlyThePiRefusal: a Pi seat whose native route refused the
// message reports QueueOnly with the refusal in Why; a non-Pi pane that herdr
// queued for a dialog does not (GitHub #7).
func TestQueueOnlyMarksOnlyThePiRefusal(t *testing.T) {
	env(t)
	dir := piDir(t)
	file := filepath.Join(dir, "session.jsonl")
	newPiAckServer(t, dir, piTestTerminal, file)
	t.Setenv(PiDirEnv, dir)

	pi := &piPanes{fakePanes: &fakePanes{session: piSession(file), pending: 1}}
	res, err := Deliver(context.Background(), pi, target(t, ""), "", "the newer message")
	if err != nil {
		t.Fatalf("Pi Deliver: %v", err)
	}
	if !res.Queued || !res.QueueOnly || res.Path == "" || !strings.Contains(res.Why, "the seat has 1 message queued") {
		t.Errorf("Pi result = %+v, want queued, queue-only, a path and the refusal", res)
	}

	other := &fakePanes{result: herdr.Queued}
	res, err = Deliver(context.Background(), other, target(t, ""), "", "hello")
	if err != nil {
		t.Fatalf("Deliver: %v", err)
	}
	if !res.Queued || res.QueueOnly {
		t.Errorf("dialog result = %+v, want queued and not queue-only", res)
	}
}
