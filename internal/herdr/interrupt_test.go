package herdr

import (
	"context"
	"errors"
	"testing"
)

func TestInterruptSendsEscape(t *testing.T) {
	c, f := newFake(t, reply{out: ""})
	if err := c.Interrupt(context.Background(), "w8:p1"); err != nil {
		t.Fatalf("Interrupt: %v", err)
	}
	want := []string{"agent", "send-keys", "w8:p1", "esc"}
	if len(f.calls) != 1 || !equalArgs(f.calls[0], want) {
		t.Fatalf("args = %v, want %v", f.calls, want)
	}
}

func TestInterruptErrors(t *testing.T) {
	boom := errors.New("kaboom")
	c, _ := newFake(t, reply{err: boom})
	if err := c.Interrupt(context.Background(), "w8:p1"); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want kaboom", err)
	}
	c, f := newFake(t)
	if err := c.Interrupt(context.Background(), ""); err == nil {
		t.Fatal("empty pane: want an error")
	}
	if len(f.calls) != 0 {
		t.Fatalf("empty pane ran herdr: %v", f.calls)
	}
}
