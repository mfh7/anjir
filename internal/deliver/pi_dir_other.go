//go:build !unix && !windows

package deliver

// errNoPiSockets, declared in pi_system.go, is the refusal of every Pi native
// path on a platform without unix sockets or named pipes.

func checkPiDir(string) error                 { return errNoPiSockets }
func checkPiEndpoint(string) error            { return errNoPiSockets }
func checkPrivateDir(string, string) error    { return errNoPiSockets }
func checkPrivateSocket(string, string) error { return errNoPiSockets }
