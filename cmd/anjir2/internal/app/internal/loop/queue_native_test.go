package loop

import (
	"context"
	"errors"
	"testing"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

// admitPanes is a deliver.Panes fake whose Admit reports a fixed answer.
type admitPanes struct {
	a   herdr.Admission
	err error
}

func (p admitPanes) Admit(context.Context, string) (herdr.Admission, error) { return p.a, p.err }
func (p admitPanes) PaneSession(context.Context, string) (herdr.PaneSession, error) {
	return herdr.PaneSession{}, nil
}
func (p admitPanes) Send(context.Context, string, string) (herdr.Result, error) {
	return herdr.Sent, nil
}

// TestQueueNativeAdmit: the drain's native route admits a pane exactly as the
// owned client does, the shared seat's tag, seat, home and hold included.
func TestQueueNativeAdmit(t *testing.T) {
	shared := herdr.Admission{Tag: "[b] ", Seat: "manager", Home: "/a", Held: true}
	if a, err := QueueNative(admitPanes{a: shared}, "/b").Admit(context.Background(), "p1"); err != nil || a != shared {
		t.Errorf("Admit = %+v, %v; want %+v", a, err, shared)
	}
	refused := errors.New("pane owner: refused")
	if _, err := QueueNative(admitPanes{err: refused}, "/b").Admit(context.Background(), "p1"); err != refused {
		t.Errorf("Admit = %v; want the client's refusal", err)
	}
}
