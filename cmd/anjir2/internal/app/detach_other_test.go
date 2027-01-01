//go:build !unix && !windows

package app

import "testing"

// TestDetachedAttrIsNilElsewhere: without sessions the child is still detached
// from the terminal, because it gets no stdin and its own log streams.
func TestDetachedAttrIsNilElsewhere(t *testing.T) {
	if attr := detachedAttr(); attr != nil {
		t.Fatalf("detachedAttr() = %+v, want nil on this platform", attr)
	}
}
