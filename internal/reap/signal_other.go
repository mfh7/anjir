//go:build !unix && !windows

package reap

import "errors"

// signal signals nothing on this platform: every target is one warning.
func signal(int, Sig) error { return errors.ErrUnsupported }
