//go:build !unix

package deliver

import "errors"

// errNoPiSockets is the refusal of every Pi native path on a platform without
// unix sockets: nothing is sent and the caller keeps its own path.
var errNoPiSockets = errors.New("this platform has no unix socket delivery")

func checkPiDir(string) error      { return errNoPiSockets }
func checkPiEndpoint(string) error { return errNoPiSockets }

func checkPrivateDir(string, string) error    { return errNoPiSockets }
func checkPrivateSocket(string, string) error { return errNoPiSockets }
