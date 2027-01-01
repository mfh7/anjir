package proc

import (
	"context"
	"errors"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

// macCapture is a literal capture of `ps -A -o pid=,ppid=,time=,etime=,command=`
// on macOS: the CPU time is minutes:seconds.fraction.
const macCapture = `    1     0 115:01.71 08-01:17:19 /sbin/launchd
  331     1   0:01.23 08-01:17:12 /usr/libexec/logd
  612     1   0:00.04 01:17:19 /System/Library/CoreServices/Finder.app/Contents/MacOS/Finder
33581   612   0:00.31 25:20 -zsh
33590 33581   0:02.10 25:19 /opt/homebrew/bin/herdr --socket /Users/u/.herdr/herdr.sock
34720 33581   0:05.00 0:05 claude --model sonnet --add-dir /Users/u/VSCode/a --add-dir /Users/u/VSCode/b --append-system-prompt Read the notes in NOTES.md then go on
`

// linuxCapture is a literal capture of the same ps call on Linux (procps): the
// CPU time is hh:mm:ss, or days-hh:mm:ss once it passes a day.
const linuxCapture = `      1       0 00:00:12       1-02:03:04 /sbin/init splash
    512       1 1-02:03:04       1-02:03:04 /usr/lib/systemd/systemd-journald
   1042       1 01:02:03       01:02:03 /usr/bin/gnome-shell --mode=user
  20110    1042 00:00:00       00:00:05 bash -c make test
  20355   20110 00:00:04       00:00:04 go test ./... -count=1 -run TestX -v -timeout 10m0s
  20401   20355 00:00:00       00:00:00 /tmp/go-build/x.test -test.v -test.paniconexit0 -test.timeout=10m0s -test.run=TestX --flag-one a --flag-two b --flag-three c
`

const (
	day  = 24 * time.Hour
	hour = time.Hour
	min1 = time.Minute
	sec  = time.Second
)

// TestParseMacOS checks every field of the macOS capture, including the CPU
// time with minutes above an hour's worth and the command with spaces.
func TestParseMacOS(t *testing.T) {
	got, err := Parse(macCapture)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := []Proc{
		{PID: 1, PPID: 0, CPU: 115*min1 + 1710*time.Millisecond, Elapsed: 8*day + hour + 17*min1 + 19*sec, Command: "/sbin/launchd"},
		{PID: 331, PPID: 1, CPU: 1230 * time.Millisecond, Elapsed: 8*day + hour + 17*min1 + 12*sec, Command: "/usr/libexec/logd"},
		{PID: 612, PPID: 1, CPU: 40 * time.Millisecond, Elapsed: hour + 17*min1 + 19*sec, Command: "/System/Library/CoreServices/Finder.app/Contents/MacOS/Finder"},
		{PID: 33581, PPID: 612, CPU: 310 * time.Millisecond, Elapsed: 25*min1 + 20*sec, Command: "-zsh"},
		{PID: 33590, PPID: 33581, CPU: 2100 * time.Millisecond, Elapsed: 25*min1 + 19*sec, Command: "/opt/homebrew/bin/herdr --socket /Users/u/.herdr/herdr.sock"},
		{PID: 34720, PPID: 33581, CPU: 5 * sec, Elapsed: 5 * sec, Command: "claude --model sonnet --add-dir /Users/u/VSCode/a --add-dir /Users/u/VSCode/b --append-system-prompt Read the notes in NOTES.md then go on"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Parse(macOS) =\n%+v\nwant\n%+v", got, want)
	}
}

// TestParseLinux checks every field of the Linux capture, including the CPU
// time with days and the long argument list.
func TestParseLinux(t *testing.T) {
	got, err := Parse(linuxCapture)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := []Proc{
		{PID: 1, PPID: 0, CPU: 12 * sec, Elapsed: day + 2*hour + 3*min1 + 4*sec, Command: "/sbin/init splash"},
		{PID: 512, PPID: 1, CPU: 26*hour + 3*min1 + 4*sec, Elapsed: day + 2*hour + 3*min1 + 4*sec, Command: "/usr/lib/systemd/systemd-journald"},
		{PID: 1042, PPID: 1, CPU: hour + 2*min1 + 3*sec, Elapsed: hour + 2*min1 + 3*sec, Command: "/usr/bin/gnome-shell --mode=user"},
		{PID: 20110, PPID: 1042, CPU: 0, Elapsed: 5 * sec, Command: "bash -c make test"},
		{PID: 20355, PPID: 20110, CPU: 4 * sec, Elapsed: 4 * sec, Command: "go test ./... -count=1 -run TestX -v -timeout 10m0s"},
		{PID: 20401, PPID: 20355, CPU: 0, Elapsed: 0, Command: "/tmp/go-build/x.test -test.v -test.paniconexit0 -test.timeout=10m0s -test.run=TestX --flag-one a --flag-two b --flag-three c"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Parse(Linux) =\n%+v\nwant\n%+v", got, want)
	}
}

// TestParseDurations checks each duration form, as the CPU time and as the
// elapsed time, from a one-line capture.
func TestParseDurations(t *testing.T) {
	cpuCases := []struct {
		in   string
		want time.Duration
	}{
		{"0:01.23", 1230 * time.Millisecond},
		{"115:01.71", 115*min1 + 1710*time.Millisecond},
		{"0:01.5", 1500 * time.Millisecond},
		{"00:00:01", sec},
		{"01:02:03", hour + 2*min1 + 3*sec},
		{"1-02:03:04", day + 2*hour + 3*min1 + 4*sec},
	}
	for _, tc := range cpuCases {
		got, err := Parse("1 0 " + tc.in + " 0:05 x")
		if err != nil {
			t.Fatalf("CPU %q: Parse: %v", tc.in, err)
		}
		if got[0].CPU != tc.want {
			t.Errorf("CPU %q = %v, want %v", tc.in, got[0].CPU, tc.want)
		}
	}
	elapsedCases := []struct {
		in   string
		want time.Duration
	}{
		{"08-01:17:19", 8*day + hour + 17*min1 + 19*sec},
		{"01:17:19", hour + 17*min1 + 19*sec},
		{"25:20", 25*min1 + 20*sec},
		{"0:05", 5 * sec},
	}
	for _, tc := range elapsedCases {
		got, err := Parse("1 0 0:00.01 " + tc.in + " x")
		if err != nil {
			t.Fatalf("elapsed %q: Parse: %v", tc.in, err)
		}
		if got[0].Elapsed != tc.want {
			t.Errorf("elapsed %q = %v, want %v", tc.in, got[0].Elapsed, tc.want)
		}
	}
}

// TestParseBadLines checks the errors: too few fields, a non-number pid or
// ppid, and a bad duration. Each error names the line number.
func TestParseBadLines(t *testing.T) {
	tests := []struct {
		name string
		out  string
		line string
	}{
		{"four fields", "1 0 0:00.01 0:05\n", "line 1"},
		{"no fields", "1 0 0:00.01 0:05 x\n   \n2 3\n", "line 3"},
		{"pid not a number", "1 0 0:00.01 0:05 x\nabc 0 0:00.01 0:05 x\n", "line 2"},
		{"ppid not a number", "1 xyz 0:00.01 0:05 x\n", "line 1"},
		{"bad cpu time", "1 0 0:00.x 0:05 x\n", "line 1"},
		{"bad elapsed", "1 0 0:00.01 1:2:3:4 x\n", "line 1"},
		{"negative pid", "-1 0 0:00.01 0:05 x\n", "line 1"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.out)
			if err == nil {
				t.Fatalf("Parse(%q): want an error", tc.out)
			}
			if !strings.Contains(err.Error(), tc.line) {
				t.Fatalf("error %q does not name %s", err, tc.line)
			}
		})
	}
}

// TestParseBlankLinesSkipped checks that blank lines are skipped and that a
// command with spaces stays whole.
func TestParseBlankLinesSkipped(t *testing.T) {
	got, err := Parse("\n\n  7   1 0:00.02 00:10 sleep 60 and more\n\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 1 || got[0].Command != "sleep 60 and more" || got[0].PID != 7 {
		t.Fatalf("Parse = %+v, want one proc pid 7 with command %q", got, "sleep 60 and more")
	}
}

// fakeRun is a runner that records its call and returns one canned reply.
type fakeRun struct {
	name string
	args []string
	out  string
	err  error
}

func (f *fakeRun) run(_ context.Context, name string, args ...string) (string, error) {
	f.name = name
	f.args = args
	return f.out, f.err
}

// TestList checks the one ps call and its parse, and that a runner error comes
// back wrapped as "ps: ...". Windows does not use the ps runner, so it skips
// there.
func TestList(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows List does not use the ps runner")
	}
	f := &fakeRun{out: "7 1 0:00.02 00:10 sleep 60\n"}
	got, err := List(context.Background(), f.run)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if f.name != "ps" || !reflect.DeepEqual(f.args, []string{"-A", "-o", "pid=,ppid=,time=,etime=,command="}) {
		t.Fatalf("ran %s %v, want ps -A -o pid=,ppid=,time=,etime=,command=", f.name, f.args)
	}
	want := []Proc{{PID: 7, PPID: 1, CPU: 20 * time.Millisecond, Elapsed: 10 * sec, Command: "sleep 60"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("List = %+v, want %+v", got, want)
	}

	boom := errors.New("exit status 1")
	f = &fakeRun{err: boom}
	_, err = List(context.Background(), f.run)
	if err == nil || !strings.HasPrefix(err.Error(), "ps: ") || !errors.Is(err, boom) {
		t.Fatalf("List error = %v, want ps: wrapping %v", err, boom)
	}

	f = &fakeRun{out: "bad line\n"}
	if _, err := List(context.Background(), f.run); err == nil || !strings.HasPrefix(err.Error(), "ps: ") {
		t.Fatalf("List on bad output error = %v, want ps: ...", err)
	}
}

// descendantsWithin runs Descendants and fails the test if it does not return
// within a second, so a loop on a cycle fails instead of hanging.
func descendantsWithin(t *testing.T, all []Proc, pid int) []Proc {
	t.Helper()
	done := make(chan []Proc, 1)
	go func() { done <- Descendants(all, pid) }()
	select {
	case got := <-done:
		return got
	case <-time.After(time.Second):
		t.Fatalf("Descendants(%d) did not return within 1s", pid)
		return nil
	}
}

// pids returns the PIDs of procs in order, for comparing trees.
func pids(procs []Proc) []int {
	var out []int
	for _, p := range procs {
		out = append(out, p.PID)
	}
	return out
}

// TestDescendants checks a three-level tree, a leaf, an unknown pid, a process
// that is its own parent and a two-process cycle. pid itself is never in the
// result, and every case terminates.
func TestDescendants(t *testing.T) {
	tree := []Proc{
		{PID: 1, PPID: 0},
		{PID: 2, PPID: 1},
		{PID: 3, PPID: 2},
		{PID: 4, PPID: 3},
		{PID: 5, PPID: 2},
		{PID: 6, PPID: 1},
		{PID: 7, PPID: 99},
	}
	tests := []struct {
		name string
		all  []Proc
		pid  int
		want []int
	}{
		{"three levels below the root", tree, 1, []int{2, 3, 4, 5, 6}},
		{"middle node: children and grandchildren", tree, 2, []int{3, 4, 5}},
		{"leaf has none", tree, 4, nil},
		{"unknown pid has none", tree, 42, nil},
		{"self-parent does not loop", []Proc{{PID: 8, PPID: 8}, {PID: 9, PPID: 1}}, 8, nil},
		{"self-parent child of the root", []Proc{{PID: 10, PPID: 10}, {PID: 9, PPID: 1}}, 1, []int{9}},
		{"two-process cycle terminates (from 20)", []Proc{{PID: 20, PPID: 21}, {PID: 21, PPID: 20}}, 20, []int{21}},
		{"two-process cycle terminates (from 21)", []Proc{{PID: 20, PPID: 21}, {PID: 21, PPID: 20}}, 21, []int{20}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := pids(descendantsWithin(t, tc.all, tc.pid))
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Descendants(%d) = %v, want %v", tc.pid, got, tc.want)
			}
		})
	}
}

// TestSubtreeCPU checks that the CPU of pid and its descendants is summed, and
// that an unknown pid gives 0.
func TestSubtreeCPU(t *testing.T) {
	all := []Proc{
		{PID: 2, PPID: 1, CPU: 1 * sec},
		{PID: 3, PPID: 2, CPU: 2 * sec},
		{PID: 4, PPID: 3, CPU: 3 * sec},
		{PID: 5, PPID: 2, CPU: 4 * sec},
		{PID: 6, PPID: 1, CPU: 100 * sec},
	}
	if got := SubtreeCPU(all, 2); got != 10*sec {
		t.Fatalf("SubtreeCPU(2) = %v, want 10s", got)
	}
	if got := SubtreeCPU(all, 4); got != 3*sec {
		t.Fatalf("SubtreeCPU(4) = %v, want 3s", got)
	}
	if got := SubtreeCPU(all, 99); got != 0 {
		t.Fatalf("SubtreeCPU(99) = %v, want 0", got)
	}
}
