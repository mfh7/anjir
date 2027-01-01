// Package proc lists the processes of the machine with one `ps` call, builds
// the process tree in Go, and reads the working folder of a process. It is
// read-only: it never signals a process; signal 0 delivers nothing and only
// asks whether the process exists. It imports the standard library only.
package proc

import (
	"context"
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Proc is one process as ps reports it. CPU is the CPU time the process has
// used, and Elapsed is the time since it started. Command is the whole command
// line, spaces kept. Cwd is its working folder, empty unless Cwds filled it.
type Proc struct {
	PID, PPID int
	CPU       time.Duration
	Elapsed   time.Duration
	Command   string
	Cwd       string
}

// psFormat is the single ps call List makes: pid, ppid, cpu time, elapsed
// time and command, with no header.
const psFormat = "pid=,ppid=,time=,etime=,command="

// Parse reads the output of `ps -A -o pid=,ppid=,time=,etime=,command=`. Each
// non-blank line has five fields; the rest of the line after the fourth is the
// command. A line with fewer than five fields, or a pid or ppid that is not a
// number, is an error that names its line number.
func Parse(out string) ([]Proc, error) {
	var procs []Proc
	for i, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		p, err := parseLine(line)
		if err != nil {
			return nil, fmt.Errorf("ps line %d: %w", i+1, err)
		}
		procs = append(procs, p)
	}
	return procs, nil
}

// parseLine reads one ps line.
func parseLine(line string) (Proc, error) {
	toks, rest, ok := splitFields(line, 4)
	if !ok {
		return Proc{}, fmt.Errorf("want 5 fields, got fewer than 4 before the command")
	}
	pid, err := parseID(toks[0])
	if err != nil {
		return Proc{}, fmt.Errorf("pid %q: %w", toks[0], err)
	}
	ppid, err := parseID(toks[1])
	if err != nil {
		return Proc{}, fmt.Errorf("ppid %q: %w", toks[1], err)
	}
	cpu, err := parseClock(toks[2])
	if err != nil {
		return Proc{}, fmt.Errorf("cpu time %q: %w", toks[2], err)
	}
	elapsed, err := parseClock(toks[3])
	if err != nil {
		return Proc{}, fmt.Errorf("elapsed %q: %w", toks[3], err)
	}
	if rest == "" {
		return Proc{}, fmt.Errorf("want 5 fields, got 4 (no command)")
	}
	return Proc{PID: pid, PPID: ppid, CPU: cpu, Elapsed: elapsed, Command: rest}, nil
}

// splitFields returns the first n whitespace-separated fields of line and the
// remainder after them, with surrounding spaces trimmed. ok is false when line
// has fewer than n fields.
func splitFields(line string, n int) (toks []string, rest string, ok bool) {
	s := line
	for range n {
		s = strings.TrimLeft(s, " \t")
		end := strings.IndexAny(s, " \t")
		if end < 0 {
			if s == "" {
				return nil, "", false
			}
			end = len(s)
		}
		toks = append(toks, s[:end])
		s = s[end:]
	}
	return toks, strings.TrimSpace(s), true
}

// parseID reads a non-negative pid or ppid.
func parseID(s string) (int, error) {
	if !allDigits(s) {
		return 0, fmt.Errorf("not a number")
	}
	return strconv.Atoi(s)
}

// parseClock reads a CPU time or an elapsed time: [days-] followed by one to
// three colon-separated parts. One part is seconds, two are minutes and
// seconds, three are hours, minutes and seconds. The CPU time forms are the
// macOS "0:01.23" and "115:01.71" and the Linux "00:00:01" and "1-02:03:04";
// the elapsed forms are "08-01:17:19", "01:17:19", "25:20" and "0:05". Only the
// seconds part may have a fraction, kept to nanoseconds.
func parseClock(s string) (time.Duration, error) {
	var days int
	if i := strings.IndexByte(s, '-'); i >= 0 {
		d, err := parseID(s[:i])
		if err != nil {
			return 0, fmt.Errorf("days: %w", err)
		}
		days = d
		s = s[i+1:]
	}
	parts := strings.Split(s, ":")
	var hours, mins int
	var secs string
	switch len(parts) {
	case 1:
		secs = parts[0]
	case 2:
		m, err := parseID(parts[0])
		if err != nil {
			return 0, fmt.Errorf("minutes: %w", err)
		}
		mins, secs = m, parts[1]
	case 3:
		h, err := parseID(parts[0])
		if err != nil {
			return 0, fmt.Errorf("hours: %w", err)
		}
		m, err := parseID(parts[1])
		if err != nil {
			return 0, fmt.Errorf("minutes: %w", err)
		}
		hours, mins, secs = h, m, parts[2]
	default:
		return 0, fmt.Errorf("too many colons")
	}
	sec, err := parseSeconds(secs)
	if err != nil {
		return 0, fmt.Errorf("seconds: %w", err)
	}
	total := time.Duration(days)*24*time.Hour +
		time.Duration(hours)*time.Hour +
		time.Duration(mins)*time.Minute + sec
	return total, nil
}

// parseSeconds reads "ss" or "ss.fraction" as an exact duration.
func parseSeconds(s string) (time.Duration, error) {
	whole, frac, hasFrac := strings.Cut(s, ".")
	if !allDigits(whole) {
		return 0, fmt.Errorf("not a number")
	}
	n, err := strconv.Atoi(whole)
	if err != nil {
		return 0, err
	}
	d := time.Duration(n) * time.Second
	if !hasFrac {
		return d, nil
	}
	if !allDigits(frac) {
		return 0, fmt.Errorf("bad fraction")
	}
	if len(frac) > 9 {
		frac = frac[:9]
	}
	f, err := strconv.Atoi(frac + strings.Repeat("0", 9-len(frac)))
	if err != nil {
		return 0, err
	}
	return d + time.Duration(f), nil
}

// allDigits reports whether s is a non-empty run of ASCII digits.
func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// ExecRunner runs name with args through os/exec and returns its stdout. On a
// failure the error carries the exit status and stderr.
func ExecRunner(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			return string(out), fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(ee.Stderr)))
		}
		return string(out), fmt.Errorf("%s: %w", name, err)
	}
	return string(out), nil
}

// List runs `ps -A -o pid=,ppid=,time=,etime=,command=` through run and parses
// the output. A runner error is returned wrapped as "ps: ...".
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

// Descendants returns every process below pid in all: its children,
// grandchildren and so on. pid itself is not in the result. The result is in
// pid order. A cycle in the ppid links, or a process that is its own parent,
// does not loop: each process is visited once.
func Descendants(all []Proc, pid int) []Proc {
	children := make(map[int][]int, len(all))
	byPID := make(map[int]Proc, len(all))
	for _, p := range all {
		children[p.PPID] = append(children[p.PPID], p.PID)
		byPID[p.PID] = p
	}
	visited := map[int]bool{pid: true}
	queue := []int{pid}
	var out []Proc
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, c := range children[cur] {
			if visited[c] {
				continue
			}
			visited[c] = true
			queue = append(queue, c)
			out = append(out, byPID[c])
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PID < out[j].PID })
	return out
}

// SubtreeCPU is the CPU time of pid plus that of all its descendants. It is 0
// when pid is not in all.
func SubtreeCPU(all []Proc, pid int) time.Duration {
	var total time.Duration
	found := false
	for _, p := range all {
		if p.PID == pid {
			total += p.CPU
			found = true
			break
		}
	}
	if !found {
		return 0
	}
	for _, d := range Descendants(all, pid) {
		total += d.CPU
	}
	return total
}
