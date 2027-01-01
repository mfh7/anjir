// Package remotetest runs one shell command on the last commit of a worktree on
// an SSH host and returns its output and one of three outcomes: passed, command
// failed, or machine failed when the host delivered no result.
package remotetest

import (
	"archive/tar"
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/mfh7/anjir/v2/internal/gitx"
)

const (
	defaultHomeLimit, serviceSlack = int64(10 << 30), int64(5 * 60)
	stopTimeout                    = 10 * time.Second
	waitDelay                      = time.Second
)

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
var rootName = ".anjir2-tests"

// Input is one remote test run. Host, Dir and Command are required and Env
// holds NAME=value entries to export before Command; HOME, TMPDIR and PATH are
// refused. TimeLimit is the command's limit, QueueLimit waits for the host
// lock (zero does not wait) and HomeLimit caps the host home in bytes (zero
// uses the default).
type Input struct {
	Host       string
	Dir        string
	Command    string
	Env        []string
	TimeLimit  time.Duration
	QueueLimit time.Duration
	HomeLimit  int64
}

// Outcome is one of Passed, CommandFailed or MachineFailed.
type Outcome interface{ outcome() }

// Passed says the command exited zero.
type Passed struct{}

func (Passed) outcome() {}

// CommandFailed says the command failed with ExitCode, or went over the time
// limit when TimedOut is true.
type CommandFailed struct {
	ExitCode int
	TimedOut bool
}

func (CommandFailed) outcome() {}

// MachineFailed says the host delivered no result; Reason says why and
// Unreachable says ssh ended with 255 and nothing on its standard output.
type MachineFailed struct {
	Reason      error
	Unreachable bool
}

func (MachineFailed) outcome()        {}
func (m MachineFailed) Error() string { return "machine failed: " + fmt.Sprint(m.Reason) }
func (m MachineFailed) Unwrap() error { return m.Reason }

// Result is the output of the command and the outcome of the run.
type Result struct {
	Output  []byte
	Outcome Outcome
}
type limits struct{ time, queue, home, service int64 }

// Run validates the input, clones the worktree HEAD, sends it with the command
// to the host and returns the result.
func Run(ctx context.Context, in Input) Result {
	if err := validate(in); err != nil {
		return failed(err)
	}
	if err := ctx.Err(); err != nil {
		return failed(fmt.Errorf("context: %w", err))
	}
	dirty, err := gitx.DirtyPaths(in.Dir)
	if err != nil {
		return failed(fmt.Errorf("check worktree: %w", err))
	}
	if len(dirty) > 0 {
		return failed(fmt.Errorf("worktree is dirty: %s", strings.Join(dirty, ", ")))
	}
	if err := exec.CommandContext(ctx, "git", "-C", in.Dir, "rev-parse", "--verify", "HEAD^{commit}").Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return failed(fmt.Errorf("context: %w", ctxErr))
		}
		return failed(fmt.Errorf("worktree has no commit: %w", err))
	}
	id := newID()
	tmp, err := os.MkdirTemp("", "anjir2-remotetest-")
	if err != nil {
		return failed(fmt.Errorf("temp folder: %w", err))
	}
	defer os.RemoveAll(tmp)
	repo := filepath.Join(tmp, "repo")
	if err := cloneRepo(ctx, in.Dir, repo); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return failed(fmt.Errorf("context: %w", ctxErr))
		}
		return failed(err)
	}
	stream, err := writeTar(repo, buildScript(in))
	if err != nil {
		return failed(fmt.Errorf("tar stream: %w", err))
	}
	return runRemote(ctx, in.Host, id, makeLimits(in), stream)
}
func failed(err error) Result { return Result{Outcome: MachineFailed{Reason: err}} }

func validate(in Input) error {
	if in.Host == "" || strings.HasPrefix(in.Host, "-") || strings.ContainsFunc(in.Host, unicode.IsSpace) {
		return fmt.Errorf("bad host %q", in.Host)
	}
	if in.Dir == "" {
		return errors.New("worktree folder is empty")
	}
	for _, entry := range in.Env {
		name, _, ok := strings.Cut(entry, "=")
		if !ok {
			return fmt.Errorf("bad environment entry %q", entry)
		}
		if !envName.MatchString(name) || envRefusedName(name) {
			return fmt.Errorf("bad environment name %q", name)
		}
	}
	if in.TimeLimit < time.Second {
		return fmt.Errorf("time limit %v is under one second", in.TimeLimit)
	}
	if in.QueueLimit < 0 || in.HomeLimit < 0 {
		return errors.New("negative limit")
	}
	return nil
}
func envRefusedName(name string) bool {
	return name == "HOME" || name == "TMPDIR" || name == "PATH"
}
func makeLimits(in Input) limits {
	t, q := int64(in.TimeLimit/time.Second), int64(in.QueueLimit/time.Second)
	return limits{t, q, cmp.Or(in.HomeLimit, defaultHomeLimit), q + t + serviceSlack}
}
func newID() string { return strings.ToLower(rand.Text()[:12]) }
func cloneRepo(ctx context.Context, src, dst string) error {
	out, err := exec.CommandContext(ctx, "git", "clone", "--bare", "--depth", "1", "--no-local", src, dst).CombinedOutput()
	if err != nil {
		return fmt.Errorf("git clone: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
func buildScript(in Input) string {
	var b strings.Builder
	for _, entry := range in.Env {
		name, value, _ := strings.Cut(entry, "=")
		fmt.Fprintf(&b, "export %s=%s\n", name, shellQuote(value))
	}
	fmt.Fprintf(&b, "exec sh -c %s\n", shellQuote(in.Command))
	return b.String()
}
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
func writeTar(repo, script string) (*bytes.Buffer, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	err := filepath.Walk(repo, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(repo, p)
		if err != nil {
			return err
		}
		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(filepath.Join("repo", rel))
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		rf, err := os.Open(p)
		if err != nil {
			return err
		}
		defer rf.Close()
		_, err = io.Copy(tw, rf)
		return err
	})
	if err == nil {
		err = tw.WriteHeader(&tar.Header{Name: "cmd.sh", Mode: 0o700, Size: int64(len(script))})
	}
	if err == nil {
		_, err = tw.Write([]byte(script))
	}
	if cerr := tw.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}
	return &buf, nil
}
func sshArgs(host, remote string) []string {
	return []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "ServerAliveInterval=15", host, remote}
}
func runRemote(ctx context.Context, host, id string, lim limits, input io.Reader) Result {
	cmd := exec.CommandContext(ctx, "ssh", sshArgs(host, remoteCommand(id, lim))...)
	cmd.Stdin = input
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.WaitDelay = waitDelay
	err := cmd.Run()
	if ctxErr := ctx.Err(); ctxErr != nil {
		stopErr := stopService(host, id)
		if stopErr != nil {
			return failed(fmt.Errorf("context: %w (stop service: %v)", ctxErr, stopErr))
		}
		return failed(fmt.Errorf("context: %w", ctxErr))
	}
	if out, outcome, ok := parseResult(stdout.Bytes(), id); ok {
		return Result{Output: out, Outcome: outcome}
	}
	detail := strings.TrimSpace(stdout.String() + "\n" + stderr.String())
	if detail == "" {
		detail = "no output"
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 255 && stdout.Len() == 0 {
		return Result{Outcome: MachineFailed{Reason: fmt.Errorf("host unreachable: %s", detail), Unreachable: true}}
	}
	return failed(fmt.Errorf("no result line: %v: %s", err, detail))
}
func stopService(host, id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ssh", sshArgs(host, "systemctl --user stop "+unitName(id))...)
	cmd.WaitDelay = waitDelay
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	if msg := strings.TrimSpace(string(out)); msg != "" {
		return fmt.Errorf("%w: %s", err, msg)
	}
	return err
}
func parseResult(out []byte, id string) ([]byte, Outcome, bool) {
	if len(out) == 0 || out[len(out)-1] != '\n' {
		return nil, nil, false
	}
	end := len(out) - 1
	start := bytes.LastIndexByte(out[:end], '\n')
	if start < 0 {
		return nil, nil, false
	}
	line := string(out[start+1 : end])
	rest, ok := strings.CutPrefix(line, "anjir2-tests "+id+" ")
	if !ok {
		return nil, nil, false
	}
	output := out[:start]
	if rest == "limit" {
		return output, CommandFailed{TimedOut: true}, true
	}
	codeText, ok := strings.CutPrefix(rest, "exit ")
	if !ok || codeText == "" || strings.Trim(codeText, "0123456789") != "" {
		return nil, nil, false
	}
	code, err := strconv.Atoi(codeText)
	if err != nil {
		return nil, nil, false
	}
	if code == 0 {
		return output, Passed{}, true
	}
	return output, CommandFailed{ExitCode: code}, true
}
func unitName(id string) string { return "anjir2-tests-" + id }
func mainScript(id string, lim limits) string {
	return fmt.Sprintf(`umask 077; r="$HOME/%s"
for p in "$r" "$r/runs" "$r/home"; do if test -L "$p"; then echo "$p is a link" >&2; exit 9; fi; done
mkdir -p "$r/runs" "$r/home" "$r/bin" || { echo "cannot make $r" >&2; exit 9; }
exec 9>"$r/lock"; flock -w %d 9 || { echo "lock busy" >&2; exit 9; }; ls -A "$r/runs" >/dev/null 2>&1 || { echo "cannot list $r/runs" >&2; exit 9; }
d="$r/runs/%s"; mkdir "$d" || { echo "cannot make $d" >&2; exit 9; }; cd "$d" || { echo "cannot enter $d" >&2; exit 9; }
%s
chmod u+rx "$r/home" || { echo "cannot chmod $r/home" >&2; exit 9; }; find "$r/home" -type d -exec chmod u+rx {} \; || { echo "cannot chmod folders in $r/home" >&2; exit 9; }
kb=$(du -sk "$r/home" | cut -f1); case "$kb" in ""|*[!0-9]*) echo "cannot measure $r/home" >&2; exit 9 ;; esac
if [ $((kb * 1024)) -gt %d ]; then
  chmod u+rwx "$r/home" || { echo "cannot chmod $r/home" >&2; exit 9; }; find "$r/home" -type d -exec chmod u+rwx {} \; || { echo "cannot chmod folders in $r/home" >&2; exit 9; }
  for e in "$r/home"/* "$r/home"/.*; do test -e "$e" || test -L "$e" || continue; case "$e" in "$r/home/."|"$r/home/..") continue ;; esac; rm -rf "$e" || { echo "cannot remove $e" >&2; exit 9; }; done
fi
umask 022; tar -xf - -C "$d" || { echo "cannot unpack" >&2; exit 9; }; git clone --quiet --no-local "$d/repo" "$d/tree" >/dev/null 2>&1 || { echo "cannot check out" >&2; exit 9; }
mkdir -p "$d/tmp" || { echo "cannot make tmp" >&2; exit 9; }; cd "$d/tree" || { echo "cannot enter tree" >&2; exit 9; }
HOME="$r/home" TMPDIR="$d/tmp" PATH="$r/bin:$PATH" timeout -k 1 %d sh -c "trap \"while :; do sleep 1; done\" TERM; sh \"\$1\"; echo \$? >\"\$2\"" _ "$d/cmd.sh" "$d/status" </dev/null 2>&1
s=$?
if test -f "$d/status"; then printf "\nanjir2-tests %%s exit %%s\n" "%s" "$(cat "$d/status")"; elif test "$s" = 124 || test "$s" = 137; then printf "\nanjir2-tests %%s limit\n" "%s"; else echo "command did not give a result: timeout status $s" >&2; exit 9; fi
exit 0
`, rootName, lim.queue, id, sweepRuns(), lim.home, lim.time, id, id)
}
func sweepRuns() string {
	return `for e in "$r/runs"/* "$r/runs"/.*; do test -e "$e" || test -L "$e" || continue; case "$e" in "$r/runs/."|"$r/runs/.."|"$d") continue ;; esac; n=0; while test -e "$e" || test -L "$e"; do find "$e" -type d -exec chmod u+rwx {} \; ; rm -rf "$e"; test -e "$e" || test -L "$e" || break; n=$((n+1)); test "$n" -ge 5 && { echo "cannot remove $e" >&2; exit 9; }; sleep 1; done; done`
}
func remoteCommand(id string, lim limits) string {
	main := mainScript(id, lim)
	stop := fmt.Sprintf(`ExecStopPost=-/bin/sh -c 'r=\$HOME/%s; test -L \"\$r\" || test -L \"\$r/runs\" || { find \"\$r/runs/%s\" -type d -exec chmod u+rwx {} +; rm -rf \"\$r/runs/%s\"; }'`, rootName, id, id)
	return fmt.Sprintf(`systemd-run --user --quiet --collect --pipe --wait --unit=%s -p RuntimeMaxSec=%d -p Nice=10 -p TimeoutStopSec=5 -p "%s" -- /bin/sh -c '%s'`, unitName(id), lim.service, stop, main)
}
