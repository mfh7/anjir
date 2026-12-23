package proc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

type exitErr int

func (e exitErr) Error() string { return "exit status" }
func (e exitErr) ExitCode() int { return int(e) }

// TestCwdsParsesLsof checks the lsof call and parser with a fake runner,
// including exit 1 with and without entries and other failures.
func TestCwdsParsesLsof(t *testing.T) {
	rows := []struct {
		name    string
		pids    []int
		out     string
		runErr  error
		want    map[int]string
		wantErr bool
	}{
		{name: "two pids", pids: []int{10, 20}, out: "p10\nfcwd\nn/tmp/a\np20\nfcwd\nn/tmp/b\n", want: map[int]string{10: "/tmp/a", 20: "/tmp/b"}},
		{name: "path with space", pids: []int{30}, out: "p30\nfcwd\nn/tmp/my dir/T-1\n", want: map[int]string{30: "/tmp/my dir/T-1"}},
		{name: "exit 1 with entries", pids: []int{10, 20}, out: "p10\nfcwd\nn/tmp/a\np20\nfcwd\nn/tmp/b\n", runErr: exitErr(1), want: map[int]string{10: "/tmp/a", 20: "/tmp/b"}},
		{name: "exit 1 without entries", pids: []int{10, 20}, runErr: exitErr(1), wantErr: true},
		{name: "exit 2 with entries", pids: []int{10, 20}, out: "p10\nfcwd\nn/tmp/a\n", runErr: exitErr(2), wantErr: true},
		{name: "killed with entries", pids: []int{10, 20}, out: "p10\nfcwd\nn/tmp/a\n", runErr: errors.New("lsof: killed"), wantErr: true},
		{name: "pid with no n line", pids: []int{40, 41}, out: "p40\nfcwd\np41\nfcwd\nn/tmp/ok\n", want: map[int]string{41: "/tmp/ok"}},
		{name: "escaped raw names", pids: []int{50, 51, 52, 53}, out: "p50\nfcwd\nn/s/new\\nline\np51\nfcwd\nn/s/back\\\\slash\np52\nfcwd\nn/s/caf\\xc3\\xa9\np53\nfcwd\nn/s/ok\n", want: map[int]string{53: "/s/ok"}},
	}
	for _, tc := range rows {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			var got []string
			run := func(_ context.Context, name string, args ...string) (string, error) {
				calls++
				got = append([]string{name}, args...)
				return tc.out, tc.runErr
			}
			cwds, err := lsofCwds(context.Background(), run, tc.pids)
			if tc.wantErr {
				if err == nil || cwds != nil {
					t.Fatalf("lsofCwds = %v, %v; want nil and a failure", cwds, err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(cwds, tc.want) {
				t.Fatalf("lsofCwds = %v, %v; want %v", cwds, err, tc.want)
			}
			var ps []string
			for _, pid := range tc.pids {
				ps = append(ps, strconv.Itoa(pid))
			}
			want := []string{"lsof", "-w", "-n", "-P", "-a", "-d", "cwd", "-p", strings.Join(ps, ","), "-Fpn"}
			if calls != 1 || !reflect.DeepEqual(got, want) {
				t.Errorf("lsof calls, args = %d, %q; want 1, %q", calls, got, want)
			}
		})
	}
}

// TestCwdsReadsARealProcess checks a child's folder is found before and after
// removal, for a plain name and for a name ending with " (deleted)".
func TestCwdsReadsARealProcess(t *testing.T) {
	ctx := context.Background()
	pid := os.Getpid()
	if self, err := Cwds(ctx, ExecRunner, []int{pid}); err != nil || self[pid] == "" {
		t.Skip("no /proc cwd link and no working lsof on this platform")
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"T-10", "T-10 (deleted)"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(base, name)
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("sleep", "60")
			cmd.Dir = dir
			if err := cmd.Start(); err != nil {
				t.Fatalf("start child: %v", err)
			}
			t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
			child := cmd.Process.Pid
			check := func() {
				t.Helper()
				got, err := Cwds(ctx, ExecRunner, []int{child})
				if err != nil || got[child] != dir {
					t.Fatalf("Cwds = %v, %v; want %q in %d", got, err, dir, child)
				}
			}
			check()
			if err := os.Remove(dir); err != nil {
				t.Fatalf("remove folder: %v", err)
			}
			check()
		})
	}
}

// TestFolderName: the marker is dropped only when the kernel says the folder has
// no name left, never because the link count is zero or the text looks marked.
func TestFolderName(t *testing.T) {
	const live, marked = "/s/T-10 (deleted)", "/s/T-10 (deleted) (deleted)"
	failed := errors.New("failed")
	for _, tc := range []struct {
		name     string
		texts    []string
		unlinked bool
		cwd      string
		gone     bool
		cwdErr   error
		want     string
		wantErr  bool
	}{
		{name: "plain live", texts: []string{"/s/T-10"}, want: "/s/T-10"},
		{name: "live with the marker in its name", texts: []string{live}, want: live},
		{name: "removed", texts: []string{live, live}, unlinked: true, gone: true, want: "/s/T-10"},
		{name: "removed with the marker in its name", texts: []string{marked, marked}, unlinked: true, gone: true, want: live},
		{name: "zero links before the marker is added", texts: []string{live}, unlinked: true, cwd: live, want: live},
		{name: "marker added before the kernel is asked", texts: []string{live, marked}, unlinked: true, gone: true, want: live},
		{name: "folder cannot be entered", texts: []string{live}, unlinked: true, cwdErr: failed, wantErr: true},
		{name: "second read fails", texts: []string{live}, unlinked: true, gone: true, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reads := 0
			got, err := folderName(func() (string, error) {
				reads++
				if reads > len(tc.texts) {
					return "", failed
				}
				return tc.texts[reads-1], nil
			}, func() bool { return tc.unlinked }, func() (string, bool, error) { return tc.cwd, tc.gone, tc.cwdErr })
			if got != tc.want || (err != nil) != tc.wantErr || reads > len(tc.texts)+1 {
				t.Errorf("folderName = %q, %v after %d reads; want %q, error %v", got, err, reads, tc.want, tc.wantErr)
			}
		})
	}
}

// TestCwdsUnreadableParent: under a folder that cannot be searched, a live
// "T-10 (deleted)" keeps its full name, so it never aliases the mark T-10, and
// a removed T-10 is still found under its own name.
func TestCwdsUnreadableParent(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux marks a removed folder in its /proc link")
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores folder permissions")
	}
	for _, tc := range []struct {
		name   string
		remove bool
	}{{"T-10 (deleted)", false}, {"T-10", true}, {"T-10 (deleted)", true}} {
		t.Run(fmt.Sprintf("%s removed %v", tc.name, tc.remove), func(t *testing.T) {
			base, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			hidden := filepath.Join(base, "hidden")
			dir := filepath.Join(hidden, tc.name)
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("sleep", "60")
			cmd.Dir = dir
			if err := cmd.Start(); err != nil {
				t.Fatalf("start child: %v", err)
			}
			t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
			if tc.remove {
				if err := os.Remove(dir); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Chmod(hidden, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(hidden, 0o700) })
			child := cmd.Process.Pid
			got, err := Cwds(context.Background(), ExecRunner, []int{child})
			if err != nil || got[child] != dir {
				t.Fatalf("Cwds = %v, %v; want %q in %d", got, err, dir, child)
			}
		})
	}
}
