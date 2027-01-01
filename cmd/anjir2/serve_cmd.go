package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"syscall"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/api"
)

func init() {
	commands["serve"] = cmdServe
}

// usageServe is the one line a bad serve command line returns.
const usageServe = "usage: anjir2 serve [--port N]"

// defaultServePort is the port `anjir2 serve` binds when --port is absent.
const defaultServePort = 8787

// serveOut is where the one startup line goes. A test replaces it, so the
// command can be driven in process.
var serveOut io.Writer = os.Stdout

// cmdServe serves the read-only API on 127.0.0.1 until the context is
// cancelled (SIGINT or SIGTERM), then shuts down gracefully and returns nil.
// The port is 8787 by default; 0 picks a free one, and the line printed on
// stdout names the real port in both cases.
func cmdServe(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	// The flag package's own diagnostics would escape the one-line contract:
	// every bad command line returns usageServe and nothing else.
	fs.SetOutput(io.Discard)
	port := fs.Int("port", defaultServePort, "port on 127.0.0.1; 0 picks a free one")
	pos, err := parseArgs(fs, args)
	if err != nil || len(pos) != 0 {
		return errors.New(usageServe)
	}
	if *port < 0 || *port > 65535 {
		return errors.New(usageServe)
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	s := &api.Server{Repo: repo, Version: version}
	ln, err := s.Listen(*port)
	if err != nil {
		return listenError(*port, err)
	}
	_, portText, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		ln.Close()
		return fmt.Errorf("api: listener address %q: %w", ln.Addr(), err)
	}
	fmt.Fprintf(serveOut, "anjir2: serving the read-only API on http://127.0.0.1:%s\n", portText)
	return s.Serve(ctx, ln)
}

// listenError is the error a failed bind returns. An address already in use
// becomes the one line portInUseError builds; every other error keeps its text.
func listenError(port int, err error) error {
	if addrInUse(err) {
		return portInUseError(port)
	}
	return err
}

// addrInUse reports whether err is an address-in-use error. Windows reports
// it as Winsock error 10048 (WSAEADDRINUSE), which is not EADDRINUSE there.
func addrInUse(err error) bool {
	return errors.Is(err, syscall.EADDRINUSE) || errors.Is(err, syscall.Errno(10048))
}

// portInUseError names the taken port and the port to try instead: the next
// one, or the one before at 65535. main prints it after "anjir2: ".
func portInUseError(port int) error {
	alt := port + 1
	if port == 65535 {
		alt = port - 1
	}
	return fmt.Errorf("port %d is in use (another anjir2 serve?); use --port %d, or --port 0 for a free one", port, alt)
}
