//go:build !windows

package proc

import (
	"context"
	"fmt"
)

// psFormat is the single ps call List makes: pid, ppid, cpu time, elapsed
// time and command, with no header.
const psFormat = "pid=,ppid=,time=,etime=,command="

// List runs `ps -A -o pid=,ppid=,time=,etime=,command=` through run on macOS
// and Linux and parses the output. A runner error is returned wrapped as
// "ps: ...".
func List(ctx context.Context, run func(ctx context.Context, name string, args ...string) (string, error)) ([]Proc, error) {
	out, err := run(ctx, "ps", "-A", "-o", psFormat)
	if err != nil {
		return nil, fmt.Errorf("ps: %w", err)
	}
	procs, err := Parse(out)
	if err != nil {
		return nil, fmt.Errorf("ps: %w", err)
	}
	return procs, nil
}
