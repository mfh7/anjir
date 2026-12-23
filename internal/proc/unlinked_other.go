//go:build !linux

package proc

import "errors"

// procCwd exists on Linux only: no other system has the /proc link.
func procCwd(string) (string, error) { return "", errors.ErrUnsupported }
