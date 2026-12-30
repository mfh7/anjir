package remotetest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

var startedHome = os.Getenv("HOME")

func hostSSHRaw(host, command string) (string, error) {
	out, err := exec.Command("ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", host, command).CombinedOutput()
	return string(out), err
}
func hostSSH(t *testing.T, host, command string) string {
	t.Helper()
	out, err := hostSSHRaw(host, command)
	require(t, err == nil, "ssh host command failed: %v\n%s", err, out)
	return out
}
func cleanupHostScript(root, target string) string {
	return fmt.Sprintf(`r="$HOME/%s"; t="$HOME/%s"; if test -L "$r"; then rm -f "$r"; elif test -e "$r"; then find "$r" -type d -exec chmod u+rwx {} ";" 2>/dev/null; rm -rf "$r"; fi; if test -L "$t"; then rm -f "$t"; elif test -e "$t"; then find "$t" -type d -exec chmod u+rwx {} ";" 2>/dev/null; rm -rf "$t"; fi`, root, target)
}
func cleanupHost(t *testing.T, host, root, target string) {
	t.Helper()
	out, err := hostSSHRaw(host, cleanupHostScript(root, target))
	if err != nil {
		t.Errorf("cleanup host: %v\n%s", err, out)
	}
}
func parseKB(t *testing.T, s string) int64 {
	t.Helper()
	fields := strings.Fields(s)
	require(t, len(fields) == 1, "du output = %q", s)
	kb, err := strconv.ParseInt(fields[0], 10, 64)
	require(t, err == nil, "du output = %q: %v", s, err)
	return kb
}
func pidFromOutput(t *testing.T, out []byte) int {
	t.Helper()
	s, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	pid, err := strconv.Atoi(s)
	require(t, err == nil, "pid output = %q: %v", out, err)
	return pid
}
func TestRemoteHost(t *testing.T) {
	host := os.Getenv("ANJIR2_REMOTE_TEST_HOST")
	if host == "" {
		t.Skip("ANJIR2_REMOTE_TEST_HOST is not set")
	}
	testenv.Home(t, startedHome)
	repo := newRepo(t)
	oldRoot := rootName
	rootName = ".anjir2-tests-host-" + newID()
	own, target := rootName, rootName+"-target"
	t.Cleanup(func() { rootName = oldRoot; cleanupHost(t, host, own, target) })
	script := func(body string) string { return fmt.Sprintf("r=\"$HOME/%s\"; t=\"$HOME/%s\"\n%s", own, target, body) }
	sshRun := func(t *testing.T, body string) string { t.Helper(); return hostSSH(t, host, script(body)) }
	fresh := func(t *testing.T) { t.Helper(); cleanupHost(t, host, own, target) }
	run := func(t *testing.T, command string, modify ...func(*Input)) Result {
		t.Helper()
		in := Input{Host: host, Dir: repo, Command: command, TimeLimit: 8 * time.Second, QueueLimit: 2 * time.Second}
		for _, f := range modify {
			f(&in)
		}
		return Run(t.Context(), in)
	}
	waitRunsEmpty := func(t *testing.T) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			out := sshRun(t, `if test -d "$r/runs"; then find "$r/runs" -mindepth 1 -maxdepth 1 | wc -l; else echo 0; fi`)
			if strings.TrimSpace(out) == "0" {
				return
			}
			require(t, !time.Now().After(deadline), "runs is not empty: %s", out)
			time.Sleep(100 * time.Millisecond)
		}
	}
	waitHost := func(t *testing.T, body string) string {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for {
			if out := strings.TrimSpace(sshRun(t, body)); out != "" {
				return out
			}
			require(t, !time.Now().After(deadline), "host condition not met")
			time.Sleep(100 * time.Millisecond)
		}
	}
	waitGone := func(t *testing.T, pid int) {
		t.Helper()
		waitHost(t, fmt.Sprintf(`if kill -0 %d 2>/dev/null; then :; else echo gone; fi`, pid))
	}
	for _, tc := range []struct {
		name, command, output string
		passed                bool
		code                  int
	}{
		{"pass", "echo ok", "ok\n", true, 0},
		{"exit code", "printf oops; exit 3", "oops", false, 3},
		{"command exit 124", "exit 124", "", false, 124},
		{"command exit 137", "exit 137", "", false, 137},
		{"command exit 255", "exit 255", "", false, 255},
		{"output without final newline", "printf abc", "abc", true, 0},
		{"output with final newline", "printf 'abc\\n'", "abc\n", true, 0},
		{"empty output", "true", "", true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fresh(t)
			res := run(t, tc.command)
			if tc.passed {
				assertPassed(t, res, tc.output)
			} else {
				assertCommandFailed(t, res, tc.code, false)
				require(t, string(res.Output) == tc.output, "output = %q, want %q", res.Output, tc.output)
			}
			waitRunsEmpty(t)
		})
	}
	t.Run("umask and modes", func(t *testing.T) {
		fresh(t)
		res := run(t, `printf '%s\n' "$(umask)"; ls -ld a.txt | cut -c1-10; cd .. && ls -ld . | cut -c1-10`)
		assertPassed(t, res, "0022\n-rw-r--r--\ndrwx------\n")
		waitRunsEmpty(t)
	})
	for _, tc := range []struct{ name, command string }{
		{"time limit", "echo $$; sleep 20"},
		{"time limit exits 0 on TERM", "echo $$; trap 'exit 0' TERM; while :; do sleep 1; done"},
		{"time limit ignores TERM", "echo $$; trap '' TERM; while :; do sleep 1; done"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fresh(t)
			res := run(t, tc.command, func(in *Input) { in.TimeLimit = 2 * time.Second })
			assertCommandFailed(t, res, 0, true)
			waitGone(t, pidFromOutput(t, res.Output))
			waitRunsEmpty(t)
		})
	}
	t.Run("process leaves its group", func(t *testing.T) {
		fresh(t)
		command := `setsid sh -c 'echo $$ > "$HOME/setsid.pid"; sleep 20' </dev/null >/dev/null 2>&1 & i=0; while test ! -s "$HOME/setsid.pid"; do i=$((i+1)); test $i -lt 100 || exit 1; sleep 0.05; done; cat "$HOME/setsid.pid"`
		res := run(t, command)
		_, ok := res.Outcome.(Passed)
		require(t, ok, "outcome = %v, want Passed", res.Outcome)
		waitGone(t, pidFromOutput(t, res.Output))
		waitRunsEmpty(t)
	})

	t.Run("busy lock", func(t *testing.T) {
		fresh(t)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan Result, 1)
		go func() {
			done <- Run(ctx, Input{Host: host, Dir: repo, Command: `touch "$HOME/running"; sleep 30`, TimeLimit: 20 * time.Second, QueueLimit: 2 * time.Second})
		}()
		waitHost(t, `if test -f "$r/home/running"; then echo yes; fi`)
		res := Run(t.Context(), Input{Host: host, Dir: repo, Command: "true", TimeLimit: 5 * time.Second, QueueLimit: time.Second})
		mf, ok := res.Outcome.(MachineFailed)
		require(t, ok && mf.Reason != nil && !mf.Unreachable, "outcome = %#v, want reachable MachineFailed", res.Outcome)
		require(t, strings.Contains(strings.ToLower(mf.Reason.Error()), "lock"), "reason %q lacks lock", mf.Reason)
		cancel()
		select {
		case r := <-done:
			mf, ok := r.Outcome.(MachineFailed)
			require(t, ok && errors.Is(mf, context.Canceled), "first run outcome = %#v, want canceled", r.Outcome)
		case <-time.After(15 * time.Second):
			t.Fatal("first run did not stop")
		}
		waitRunsEmpty(t)
	})
	t.Run("cancelled context", func(t *testing.T) {
		fresh(t)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan Result, 1)
		command := `echo $$ > "$HOME/pid"; mkdir -p ../ro/sub; touch ../ro/sub/f; chmod 555 ../ro/sub ../ro; sleep 30`
		go func() {
			done <- Run(ctx, Input{Host: host, Dir: repo, Command: command, TimeLimit: 25 * time.Second, QueueLimit: 2 * time.Second})
		}()
		out := waitHost(t, `if test -s "$r/home/pid"; then cat "$r/home/pid"; fi`)
		pid, err := strconv.Atoi(out)
		require(t, err == nil, "pid %q: %v", out, err)
		cancel()
		var res Result
		select {
		case res = <-done:
		case <-time.After(15 * time.Second):
			t.Fatal("Run did not return after cancel")
		}
		mf, ok := res.Outcome.(MachineFailed)
		require(t, ok && errors.Is(mf, context.Canceled) && !mf.Unreachable, "outcome = %#v, want canceled MachineFailed", res.Outcome)
		waitGone(t, pid)
		waitRunsEmpty(t)
	})

	t.Run("old entries in runs", func(t *testing.T) {
		fresh(t)
		sshRun(t, `mkdir -p "$r/runs/oldzero/a/b" "$r/bin" "$t"; printf old > "$r/runs/oldzero/a/b/file"; chmod 000 "$r/runs/oldzero/a/b"; chmod 000 "$r/runs/oldzero/a"; printf safe > "$t/safe"; ln -s "$t" "$r/runs/oldlink"; printf keepbin > "$r/bin/tool"; printf keepoutside > "$r/outside.txt"`)
		assertPassed(t, run(t, "true"), "")
		waitRunsEmpty(t)
		out := sshRun(t, `left=""; if test -e "$r/runs/oldzero" || test -L "$r/runs/oldzero"; then left="${left}oldzero "; fi; if test -e "$r/runs/oldlink" || test -L "$r/runs/oldlink"; then left="${left}oldlink "; fi; printf "left=%s safe=%s bin=%s outside=%s" "$left" "$(cat "$t/safe")" "$(cat "$r/bin/tool")" "$(cat "$r/outside.txt")"`)
		require(t, out == "left= safe=safe bin=keepbin outside=keepoutside", "host state = %q", out)
	})
	t.Run("runs cannot be listed", func(t *testing.T) {
		fresh(t)
		sshRun(t, `mkdir -p "$r/runs"; chmod 300 "$r/runs"`)
		res := run(t, "true")
		mf, ok := res.Outcome.(MachineFailed)
		require(t, ok && mf.Reason != nil && !mf.Unreachable && strings.Contains(mf.Reason.Error(), "list"), "outcome = %v, want list MachineFailed", res.Outcome)
	})
	for _, which := range []string{"root", "runs", "home"} {
		t.Run(which+" is a link", func(t *testing.T) {
			fresh(t)
			linkPath := "$r"
			if which == "root" {
				sshRun(t, `mkdir -p "$t"; printf safe > "$t/safe"; ln -s "$t" "$r"`)
			} else {
				linkPath = "$r/" + which
				sshRun(t, fmt.Sprintf(`mkdir -p "$r" "$t"; printf safe > "$t/safe"; ln -s "$t" "%s"`, linkPath))
			}
			res := run(t, "true")
			mf, ok := res.Outcome.(MachineFailed)
			require(t, ok && mf.Reason != nil && !mf.Unreachable && strings.Contains(mf.Reason.Error(), "link"), "outcome = %#v, want link MachineFailed", res.Outcome)
			require(t, strings.TrimSpace(sshRun(t, `cat "$t/safe"`)) == "safe" && strings.TrimSpace(sshRun(t, `ls -A "$t"`)) == "safe", "link target changed")
			require(t, strings.TrimSpace(sshRun(t, fmt.Sprintf(`if test -L "%s"; then echo yes; else echo no; fi`, linkPath))) == "yes", "link removed")
			if which != "root" {
				require(t, strings.TrimSpace(sshRun(t, `ls -A "$r"`)) == which, "root entries changed")
			}
		})
	}

	scenarios := []struct{ name, setup, check string }{
		{"basic", `mkdir -p "$r/home/cache"; dd if=/dev/zero of="$r/home/cache/file" bs=1024 count=16 2>/dev/null; du -sk "$r/home" | cut -f1`, `test -f "$r/home/cache/file"`},
		{"read-only folders", `mkdir -p "$r/home/cache" "$r/home/ro/sub"; dd if=/dev/zero of="$r/home/cache/file" bs=1024 count=16 2>/dev/null; dd if=/dev/zero of="$r/home/ro/sub/file" bs=1024 count=16 2>/dev/null; du -sk "$r/home" | cut -f1; chmod 555 "$r/home/ro/sub" "$r/home/ro"`, `test -f "$r/home/ro/sub/file"`},
		{"read-only home", `mkdir -p "$r/home/cache"; dd if=/dev/zero of="$r/home/cache/file" bs=1024 count=16 2>/dev/null; du -sk "$r/home" | cut -f1; chmod 555 "$r/home"`, `test -f "$r/home/cache/file"`},
		{"nested 000 folders", `mkdir -p "$r/home/visible" "$r/home/a/b/c"; dd if=/dev/zero of="$r/home/visible/file" bs=1024 count=1 2>/dev/null; dd if=/dev/zero of="$r/home/a/b/c/big" bs=1024 count=64 2>/dev/null; du -sk "$r/home" | cut -f1; chmod 000 "$r/home/a/b"; chmod 000 "$r/home/a"`, `test -f "$r/home/a/b/c/big"`},
	}
	for _, sc := range scenarios {
		for _, over := range []bool{false, true} {
			name := sc.name + " under limit"
			if over {
				name = sc.name + " over limit"
			}
			t.Run(name, func(t *testing.T) {
				fresh(t)
				kb := parseKB(t, sshRun(t, sc.setup))
				limit := kb*1024 + 1
				if over {
					limit = kb*1024 - 1
				}
				assertPassed(t, run(t, "true", func(in *Input) { in.HomeLimit = limit }), "")
				if over {
					require(t, strings.TrimSpace(sshRun(t, `find "$r/home" -mindepth 1 -maxdepth 1 | wc -l`)) == "0", "home not empty")
				} else {
					require(t, strings.TrimSpace(sshRun(t, `if `+sc.check+`; then echo yes; else echo no; fi`)) == "yes", "home file removed")
				}
			})
		}
	}

	for _, tc := range []struct {
		name, command string
		fail          bool
		code          int
		timedOut      bool
		limit         time.Duration
	}{
		{"pass removes read-only run folder", `mkdir -p ../ro/sub; touch ../ro/sub/f; chmod 555 ../ro/sub ../ro`, false, 0, false, 0},
		{"fail removes read-only run folder", `mkdir -p ../ro/sub; touch ../ro/sub/f; chmod 555 ../ro/sub ../ro; exit 4`, true, 4, false, 0},
		{"time limit removes read-only run folder", `mkdir -p ../ro; touch ../ro/f; chmod 555 ../ro; sleep 20`, true, 0, true, 2 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fresh(t)
			var modify []func(*Input)
			if tc.limit > 0 {
				modify = append(modify, func(in *Input) { in.TimeLimit = tc.limit })
			}
			res := run(t, tc.command, modify...)
			if tc.fail {
				assertCommandFailed(t, res, tc.code, tc.timedOut)
			} else {
				assertPassed(t, res, "")
			}
			waitRunsEmpty(t)
		})
	}
}
