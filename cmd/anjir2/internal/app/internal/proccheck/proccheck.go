// Package proccheck holds the pid-safety checks shared by the watchdog stop
// and the task stop: is this pid really the process we mean. Both stops take
// the pid from a record, look it up in one process list by number only, and
// refuse to signal it unless every check passes. Nothing here signals or
// searches the process list.
package proccheck

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/cmdline"
	"github.com/mfh7/anjir/v2/internal/proc"
)

const (
	// StartTolerance is how much later than the lock time a process may
	// have started and still be taken for the lock's owner (ps reports whole
	// seconds).
	StartTolerance = 5 * time.Second
	// CommandCut is how much of a foreign command line the refusal prints.
	CommandCut = 100
)

// ParseLockValue reads "<unix expiry>:<pid>:<token>".
func ParseLockValue(value string) (expiry time.Time, pid int, err error) {
	expText, owner, found := strings.Cut(value, ":")
	if !found {
		return time.Time{}, 0, errors.New("no owner")
	}
	secs, err := strconv.ParseInt(expText, 10, 64)
	if err != nil {
		return time.Time{}, 0, errors.New("no expiry")
	}
	pidText, _, _ := strings.Cut(owner, ":")
	pid, err = strconv.Atoi(pidText)
	if err != nil || pid <= 1 {
		return time.Time{}, 0, errors.New("no pid")
	}
	return time.Unix(secs, 0), pid, nil
}

// LockOwner is the owner part ("<pid>:<token>") of a lock value. A renewal
// changes the expiry but not the owner, so only the owner tells a release (or a
// takeover) from a renewal by the process that is still running.
func LockOwner(value string) string {
	_, owner, _ := strings.Cut(value, ":")
	return owner
}

// Listed reports whether pid is in procs.
func Listed(procs []proc.Proc, pid int) bool {
	for _, p := range procs {
		if p.PID == pid {
			return true
		}
	}
	return false
}

// CheckWatchdogProc is the identity check of the lock's pid. The pid is looked
// up by number only.
func CheckWatchdogProc(procs []proc.Proc, pid int, repo string, lockTime, now time.Time) error {
	return checkWatchdogProc(procs, pid, repo, lockTime, now, cmdline.System())
}

// checkWatchdogProc is CheckWatchdogProc with an explicit command-line
// reading, so tests can pass the Windows reading anywhere.
func checkWatchdogProc(procs []proc.Proc, pid int, repo string, lockTime, now time.Time, reading cmdline.Reading) error {
	var p *proc.Proc
	for i := range procs {
		if procs[i].PID == pid {
			p = &procs[i]
			break
		}
	}
	if p == nil {
		return fmt.Errorf("watchdog: lock names pid %d but it is not in the process list: not signalled", pid)
	}
	refuse := func(why string) error {
		return fmt.Errorf("watchdog: lock names pid %d but %s: not signalled", pid, why)
	}
	words, err := cmdline.Words(reading, p.Command)
	if err != nil || len(words) < 2 || cmdline.ProgramName(reading, words[0]) != "anjir2" || words[1] != "watchdog" {
		return refuse(fmt.Sprintf("its command line is %q", Cut(p.Command, CommandCut)))
	}
	var repos []string
	if reading == cmdline.Windows {
		repos = repoArgsWindows(words[2:])
	} else {
		repos = repoArgs(p.Command)
	}
	if len(repos) > 1 {
		return refuse("its command line names --repo more than once")
	}
	if len(repos) == 0 {
		return refuse("its command line has no --repo (a watchdog started by hand: stop that one by hand)")
	}
	if len(repos) == 1 {
		// A relative path would be resolved against the target's working
		// directory, which is not known here, so it is refused.
		if !filepath.IsAbs(repos[0]) {
			return refuse(fmt.Sprintf("its --repo %q is relative", Cut(repos[0], CommandCut)))
		}
		if !sameDir(repos[0], repo) {
			return refuse(fmt.Sprintf("its --repo is %q, not this repository", Cut(repos[0], CommandCut)))
		}
	}
	if started := now.Add(-p.Elapsed); started.After(lockTime.Add(StartTolerance)) {
		return refuse("it started after the lock was taken (a reused pid)")
	}
	return nil
}

// repoArgsWindows returns the value of every --repo argument in the words
// after "watchdog", in both forms: "--repo X" and "--repo=X". A --repo with
// no following word counts, with an empty value.
func repoArgsWindows(words []string) []string {
	var out []string
	for i := 0; i < len(words); i++ {
		if v, cut := strings.CutPrefix(words[i], "--repo="); cut {
			out = append(out, v)
			continue
		}
		if words[i] == "--repo" {
			v := ""
			if i+1 < len(words) {
				i++
				v = words[i]
			}
			out = append(out, v)
		}
	}
	return out
}

// repoArgs returns the value of every --repo argument of a Unix command line.
// A value runs to the next " --" so a directory with spaces stays whole.
func repoArgs(command string) []string {
	var out []string
	for _, sep := range []string{" --repo ", " --repo="} {
		rest := command
		for {
			i := strings.Index(rest, sep)
			if i < 0 {
				break
			}
			rest = rest[i+len(sep):]
			v := rest
			if j := strings.Index(v, " --"); j >= 0 {
				v = v[:j]
			}
			out = append(out, strings.TrimSpace(v))
		}
	}
	return out
}

// sameDir reports whether two paths are one directory after EvalSymlinks; a
// path that cannot be resolved is compared as given.
func sameDir(a, b string) bool {
	resolve := func(p string) string {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return filepath.Clean(p)
	}
	return resolve(a) == resolve(b)
}

// Cut shortens s to n bytes.
func Cut(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
