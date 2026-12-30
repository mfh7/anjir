package flow

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/remotetest"
)

// remoteQueueLimit is how long one gate command waits for a test machine's
// lock.
const remoteQueueLimit = 20 * time.Minute

// lastRunOn reports whether a landing or an apply runs the tests once more on
// this computer. A nil reader and an empty list are off; a failed read counts
// as on, because the gate may have run on a test machine and one run too many
// is the safe cost.
func (d Deps) lastRunOn() bool {
	if d.TestHosts == nil {
		return false
	}
	hosts, err := d.TestHosts()
	if err != nil {
		return true
	}
	return len(hosts) > 0
}

// hostRunner runs the commands of one gate round on the test machines, in
// order per command, falling back as tests.host says. It also builds the
// gate-host event line from where the commands ran.
type hostRunner struct {
	hosts     []string
	env       []string
	remote    func(context.Context, remotetest.Input) remotetest.Result
	local     func(context.Context, string, string) (string, error)
	timeLimit time.Duration
	// seen holds each command's distinct "tests ran on ..." text in command
	// order.
	seen []string
	// ctxErr is the first error of an ended context, returned by verify in
	// place of gate.testErr.
	ctxErr error
	// diagnostic is the remote test line of a failed command, kept so verify
	// can leave it at the end of the output the fix prompt carries.
	diagnostic string
}

// gateHostRunner builds the runner of one gate round from tests.host, or
// returns nil when the setting is off or cannot be read.
func (d Deps) gateHostRunner() *hostRunner {
	if d.TestHosts == nil {
		return nil
	}
	hosts, err := d.TestHosts()
	if err != nil || len(hosts) == 0 {
		return nil
	}
	local := d.TestRunner
	if local == nil {
		local = ShellTestRunner
	}
	remote := d.RunRemote
	if remote == nil {
		remote = remotetest.Run
	}
	return &hostRunner{
		hosts:     hosts,
		env:       d.TestEnv,
		remote:    remote,
		local:     local,
		timeLimit: d.workerTimeout(),
	}
}

// run runs one command: each machine from the first one, then this computer
// when a machine is unreachable and no machine is left, or when a machine
// fails for another reason. An ended context stops the command at once.
func (r *hostRunner) run(ctx context.Context, dir, cmd string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", r.contextError(err)
	}
	var failures []string
	for _, host := range r.hosts {
		if err := ctx.Err(); err != nil {
			return "", r.contextError(err)
		}
		res := r.remote(ctx, remotetest.Input{
			Host:       host,
			Dir:        dir,
			Command:    cmd,
			Env:        r.env,
			TimeLimit:  r.timeLimit,
			QueueLimit: remoteQueueLimit,
		})
		if err := ctx.Err(); err != nil {
			return "", r.contextError(err)
		}
		switch outcome := res.Outcome.(type) {
		case remotetest.Passed:
			r.note("tests ran on " + place(host, failures))
			return string(res.Output), nil
		case remotetest.CommandFailed:
			reason := "over the time limit"
			if !outcome.TimedOut {
				reason = fmt.Sprintf("exit status %d", outcome.ExitCode)
			}
			line := fmt.Sprintf("remote test on %s: %s", host, reason)
			r.note("tests ran on " + place(host, failures))
			r.diagnostic = line
			return remoteTestOutput(string(res.Output), line), fmt.Errorf("%s", line)
		case remotetest.MachineFailed:
			if outcome.Unreachable {
				failures = append(failures, host+": unreachable")
				continue
			}
			failures = append(failures, host+": "+reasonOneLine(fmt.Sprint(outcome.Reason)))
			return r.runLocal(ctx, dir, cmd, failures)
		default:
			failures = append(failures, host+": unknown outcome")
			return r.runLocal(ctx, dir, cmd, failures)
		}
	}
	return r.runLocal(ctx, dir, cmd, failures)
}

// runLocal runs the command on this computer through the task's own runner
// and checks the context before and after, as a remote run does.
func (r *hostRunner) runLocal(ctx context.Context, dir, cmd string, failures []string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", r.contextError(err)
	}
	out, err := r.local(ctx, dir, cmd)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", r.contextError(ctxErr)
	}
	r.note("tests ran on " + place("this computer", failures))
	return out, err
}

// contextError records and returns the error of an ended context.
func (r *hostRunner) contextError(err error) error {
	if r.ctxErr == nil {
		r.ctxErr = fmt.Errorf("context: %w", err)
	}
	return r.ctxErr
}

// note records one command's "tests ran on ..." text once, in command order.
func (r *hostRunner) note(text string) {
	if !slices.Contains(r.seen, text) {
		r.seen = append(r.seen, text)
	}
}

// line is the gate-host event line: the distinct command texts joined in
// order and cut at maxGateLine. Empty when no command ran.
func (r *hostRunner) line() string {
	if len(r.seen) == 0 {
		return ""
	}
	return cutLine(strings.Join(r.seen, "; "), maxGateLine)
}

// place names where a command ran and why not on the machines before it.
func place(host string, failures []string) string {
	if len(failures) == 0 {
		return host
	}
	return host + " (" + strings.Join(failures, ", ") + ")"
}

// reasonOneLine puts a machine failure reason on one line.
func reasonOneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// remoteTestOutput ends the remote output with the line naming the machine
// and the failure, so it survives in the gate log and the fix prompt.
func remoteTestOutput(out, line string) string {
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return out + line + "\n"
}
