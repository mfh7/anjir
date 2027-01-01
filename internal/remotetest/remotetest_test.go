package remotetest

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func require(t *testing.T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Fatalf(format, args...)
	}
}
func newRepo(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "repo")
	gitCmd(t, "", "init", "-q", dir)
	writeRepoFile(t, dir, "a.txt", "one\n")
	gitCmd(t, dir, "add", "a.txt")
	gitCmd(t, dir, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-qm", "one")
	return dir
}
func writeRepoFile(t *testing.T, dir, name, content string) {
	t.Helper()
	require(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644) == nil, "write %s", name)
}
func gitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require(t, err == nil, "git %s: %v\n%s", strings.Join(args, " "), err, out)
	return strings.TrimSpace(string(out))
}
func assertPassed(t *testing.T, res Result, want string) {
	t.Helper()
	_, ok := res.Outcome.(Passed)
	require(t, ok && string(res.Output) == want, "result = %v %q, want Passed %q", res.Outcome, res.Output, want)
}
func assertCommandFailed(t *testing.T, res Result, code int, timedOut bool) {
	t.Helper()
	cf, ok := res.Outcome.(CommandFailed)
	require(t, ok && cf.TimedOut == timedOut && (timedOut || cf.ExitCode == code), "outcome = %#v, want code=%d timedOut=%v", res.Outcome, code, timedOut)
}
func installFakeSSH(t *testing.T, body string) {
	bin := t.TempDir()
	require(t, os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\n"+body+"\n"), 0o755) == nil, "write fake ssh")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}
func TestRemoteRefusesBeforeSSH(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "ssh-called")
	t.Setenv("RT_SSH_MARK", mark)
	installFakeSSH(t, `printf called >> "$RT_SSH_MARK"`)
	tests := []struct {
		name, dirty string
		unborn      bool
		modify      func(*Input)
	}{
		{"dirty worktree", "a.txt", false, nil},
		{"untracked file", "new.txt", false, nil},
		{"unborn worktree", "", true, nil},
		{"empty host", "", false, func(in *Input) { in.Host = "" }},
		{"host starts with dash", "", false, func(in *Input) { in.Host = "-x" }},
		{"host holds white space", "", false, func(in *Input) { in.Host = "bad host" }},
		{"bad environment name", "", false, func(in *Input) { in.Env = []string{"A;B=1"} }},
		{"environment name starts with digit", "", false, func(in *Input) { in.Env = []string{"1A=1"} }},
		{"environment entry without equals", "", false, func(in *Input) { in.Env = []string{"NOVALUE"} }},
		{"environment HOME", "", false, func(in *Input) { in.Env = []string{"HOME=/tmp"} }},
		{"environment TMPDIR", "", false, func(in *Input) { in.Env = []string{"TMPDIR=/tmp"} }},
		{"environment PATH", "", false, func(in *Input) { in.Env = []string{"PATH=/bin"} }},
		{"zero time limit", "", false, func(in *Input) { in.TimeLimit = 0 }},
		{"time limit under one second", "", false, func(in *Input) { in.TimeLimit = 500 * time.Millisecond }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			os.Remove(mark)
			in := Input{Host: "test-host", Dir: newRepo(t), Command: "true", TimeLimit: 5 * time.Second}
			if tc.dirty != "" {
				writeRepoFile(t, in.Dir, tc.dirty, "changed\n")
			}
			if tc.unborn {
				in.Dir = filepath.Join(t.TempDir(), "unborn")
				gitCmd(t, "", "init", "-q", in.Dir)
			}
			if tc.modify != nil {
				tc.modify(&in)
			}
			res := Run(context.Background(), in)
			mf, ok := res.Outcome.(MachineFailed)
			require(t, ok && mf.Reason != nil && !mf.Unreachable, "outcome = %#v, want reachable MachineFailed", res.Outcome)
			data, err := os.ReadFile(mark)
			require(t, os.IsNotExist(err), "ssh started: %s", data)
		})
	}
}
func TestRemoteCancelDuringHeadCheck(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot start a shell script by name")
	}
	repo := newRepo(t)
	realGit, err := exec.LookPath("git")
	require(t, err == nil, "look up git: %v", err)
	bin := t.TempDir()
	mark := filepath.Join(t.TempDir(), "git-started")
	sshMark := filepath.Join(t.TempDir(), "ssh-called")
	t.Setenv("RT_GIT_MARK", mark)
	t.Setenv("RT_GIT_REAL", realGit)
	t.Setenv("RT_SSH_MARK", sshMark)
	installFakeSSH(t, `printf called >> "$RT_SSH_MARK"`)
	wrapper := `#!/bin/sh
if [ "$1" = "-C" ] && [ "$3" = "rev-parse" ]; then
  echo started > "$RT_GIT_MARK"
  kill -STOP $$
fi
exec "$RT_GIT_REAL" "$@"
`
	require(t, os.WriteFile(filepath.Join(bin, "git"), []byte(wrapper), 0o755) == nil, "write git wrapper")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if _, err := os.Stat(mark); err == nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		cancel()
	}()
	res := Run(ctx, Input{Host: "test-host", Dir: repo, Command: "true", TimeLimit: 5 * time.Second})
	mf, ok := res.Outcome.(MachineFailed)
	require(t, ok && errors.Is(mf.Reason, context.Canceled), "outcome = %#v, want context.Canceled", res.Outcome)
	_, err = os.Stat(sshMark)
	require(t, os.IsNotExist(err), "ssh started after cancel")
}

func TestRemoteEnvRefusedReasonHidesValue(t *testing.T) {
	for _, name := range []string{"HOME", "TMPDIR", "PATH"} {
		t.Run(name, func(t *testing.T) {
			res := Run(context.Background(), Input{
				Host: "test-host", Dir: newRepo(t), Command: "true",
				TimeLimit: 5 * time.Second, Env: []string{name + "=review-private-value"},
			})
			mf, ok := res.Outcome.(MachineFailed)
			require(t, ok && mf.Reason != nil, "outcome = %#v, want MachineFailed", res.Outcome)
			reason := mf.Reason.Error()
			require(t, strings.Contains(reason, name) && !strings.Contains(reason, "review-private-value"), "reason = %q, want only the name %s", reason, name)
		})
	}
}

func TestRemoteResultLine(t *testing.T) {
	id := "runid123"
	mk := func(output []byte, rest string) []byte {
		b := append([]byte{}, output...)
		b = append(b, '\n')
		b = append(b, "anjir2-tests "+id+" "+rest+"\n"...)
		return b
	}
	tests := []struct {
		name string
		out  []byte
		want []byte
		res  Outcome
	}{
		{"pass empty output", mk(nil, "exit 0"), []byte{}, Passed{}},
		{"pass without final newline", mk([]byte("abc"), "exit 0"), []byte("abc"), Passed{}},
		{"pass with final newline", mk([]byte("hello\n"), "exit 0"), []byte("hello\n"), Passed{}},
		{"pass bytes unchanged", mk([]byte("a\x00\xff\nb"), "exit 0"), []byte("a\x00\xff\nb"), Passed{}},
		{"exit 3", mk([]byte("oops\n"), "exit 3"), []byte("oops\n"), CommandFailed{ExitCode: 3}},
		{"exit 124", mk(nil, "exit 124"), []byte{}, CommandFailed{ExitCode: 124}},
		{"exit 137", mk(nil, "exit 137"), []byte{}, CommandFailed{ExitCode: 137}},
		{"exit 255", mk(nil, "exit 255"), []byte{}, CommandFailed{ExitCode: 255}},
		{"time limit", mk([]byte("part"), "limit"), []byte("part"), CommandFailed{TimedOut: true}},
		{"time limit empty output", mk(nil, "limit"), []byte{}, CommandFailed{TimedOut: true}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, res, ok := parseResult(tc.out, id)
			require(t, ok, "parseResult(%q) found no result", tc.out)
			require(t, bytes.Equal(got, tc.want) && res == tc.res, "got %q %#v, want %q %#v", got, res, tc.want, tc.res)
		})
	}
	t.Run("bad streams", func(t *testing.T) {
		for _, out := range [][]byte{
			[]byte(""),
			[]byte("just output\n"),
			[]byte("anjir2-tests " + id + " exit 0\n"),
			[]byte("hello anjir2-tests " + id + " exit 0\n"),
			[]byte("hello\nprefix anjir2-tests " + id + " exit 0\n"),
			[]byte("\nanjir2-tests otherid exit 0\n"),
			[]byte("\nanjir2-tests " + id + " exit 0 extra\n"),
			[]byte("\nanjir2-tests " + id + " exit 0\nmore\n"),
			[]byte("\nanjir2-tests " + id + " exit 0"),
			[]byte("\nanjir2-tests " + id + " exit x\n"),
			[]byte("\nanjir2-tests " + id + " exit \n"),
		} {
			_, _, ok := parseResult(out, id)
			require(t, !ok, "parseResult(%q) accepted a bad stream", out)
		}
	})
}

func TestRemoteSendsTheCommit(t *testing.T) {
	mainDir := newRepo(t)
	branchWT := filepath.Join(t.TempDir(), "wt-branch")
	gitCmd(t, mainDir, "worktree", "add", "-q", "-b", "topic", branchWT)
	writeRepoFile(t, branchWT, ".gitattributes", "secret.txt export-ignore\n")
	writeRepoFile(t, branchWT, "secret.txt", "keep me\n")
	writeRepoFile(t, branchWT, "a.txt", "two\n")
	writeRepoFile(t, branchWT, "topic.txt", "topic\n")
	gitCmd(t, branchWT, "add", ".")
	gitCmd(t, branchWT, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-qm", "topic")
	branchHead := gitCmd(t, branchWT, "rev-parse", "HEAD")
	writeRepoFile(t, mainDir, "main-only.txt", "main\n")
	gitCmd(t, mainDir, "add", "main-only.txt")
	gitCmd(t, mainDir, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-qm", "main-only")
	detachedWT := filepath.Join(t.TempDir(), "wt-detached")
	gitCmd(t, mainDir, "worktree", "add", "-q", "--detach", detachedWT, branchHead)
	check := func(t *testing.T, repo, label string) {
		t.Helper()
		require(t, gitCmd(t, repo, "rev-parse", "HEAD") == branchHead, "%s HEAD != %s", label, branchHead)
		require(t, gitCmd(t, repo, "rev-list", "--count", "HEAD") == "1", "%s commit count != 1", label)
	}
	for _, tc := range []struct{ name, dir string }{
		{"linked worktree on a branch", branchWT},
		{"detached linked worktree", detachedWT},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			repo := filepath.Join(tmp, "repo")
			require(t, cloneRepo(context.Background(), tc.dir, repo) == nil, "cloneRepo")
			check(t, repo, "bare")
			script := buildScript(Input{Command: "true"})
			buf, err := writeTar(repo, script)
			require(t, err == nil, "writeTar: %v", err)
			extract := filepath.Join(tmp, "extract")
			extractTar(t, buf.Bytes(), extract)
			data, err := os.ReadFile(filepath.Join(extract, "cmd.sh"))
			require(t, err == nil && string(data) == script, "cmd.sh = %q, %v", data, err)
			tree := filepath.Join(extract, "tree")
			out, err := exec.Command("git", "clone", "--quiet", "--no-local", filepath.Join(extract, "repo"), tree).CombinedOutput()
			require(t, err == nil, "host clone: %v\n%s", err, out)
			check(t, tree, "tree")
			for rel, want := range map[string]string{"secret.txt": "keep me\n", "a.txt": "two\n", "topic.txt": "topic\n"} {
				data, err := os.ReadFile(filepath.Join(tree, rel))
				require(t, err == nil && string(data) == want, "%s = %q, %v; want %q", rel, data, err, want)
			}
			_, err = os.Stat(filepath.Join(tree, "main-only.txt"))
			require(t, os.IsNotExist(err), "main-only.txt exists in the checked out tree")
		})
	}
}

func extractTar(t *testing.T, data []byte, dst string) {
	t.Helper()
	tr := tar.NewReader(bytes.NewReader(data))
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return
		}
		require(t, err == nil, "tar next: %v", err)
		path := filepath.Join(dst, filepath.FromSlash(hdr.Name))
		if hdr.Typeflag == tar.TypeDir {
			require(t, os.MkdirAll(path, 0o755) == nil, "mkdir %s", path)
			continue
		}
		require(t, os.MkdirAll(filepath.Dir(path), 0o755) == nil, "mkdir %s", filepath.Dir(path))
		b, err := io.ReadAll(tr)
		require(t, err == nil, "read %s: %v", hdr.Name, err)
		require(t, os.WriteFile(path, b, 0o644) == nil, "write %s", path)
	}
}

func TestRemoteArgumentsArrive(t *testing.T) {
	v1 := `it's "quoted" $HOME spaces café 日本語`
	v2 := `x=1; y='two'`
	command := `printf '%s|%s' "$WEIRD" "$SECOND"`
	script := buildScript(Input{Command: command, Env: []string{"WEIRD=" + v1, "SECOND=" + v2}})
	path := filepath.Join(t.TempDir(), "cmd.sh")
	require(t, os.WriteFile(path, []byte(script), 0o700) == nil, "write script")
	out, err := exec.Command("sh", path).Output()
	require(t, err == nil && string(out) == v1+"|"+v2, "script output = %q, %v; want %q", out, err, v1+"|"+v2)
	remote := remoteCommand("runid123", makeLimits(Input{TimeLimit: 7 * time.Second, QueueLimit: 3 * time.Second, HomeLimit: 123456}))
	for _, want := range []string{"RuntimeMaxSec=310", "flock -w 3 9", "timeout -k 1 7", "-gt 123456"} {
		require(t, strings.Contains(remote, want), "remote command lacks %q:\n%s", want, remote)
	}
	require(t, !strings.Contains(remote, "${"), "remote command contains ${:\n%s", remote)
	for _, v := range []string{v1, v2, command} {
		require(t, !strings.Contains(remote, v), "remote command holds project value %q", v)
	}
	sshLine := strings.Join(sshArgs("test-host", remote), " ")
	for _, want := range []string{"BatchMode=yes", "ConnectTimeout=10", "ServerAliveInterval="} {
		require(t, strings.Contains(sshLine, want), "ssh line lacks %q:\n%s", want, sshLine)
	}
}

func TestRemoteUnreachable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot start a shell script by name")
	}
	repo := newRepo(t)
	for _, tc := range []struct {
		name, script string
		unreachable  bool
	}{
		{"ssh exits 255 with no output", `cat >/dev/null; echo 'ssh: connect refused' >&2; exit 255`, true},
		{"ssh exits 255 after output", `cat >/dev/null; echo some output; exit 255`, false},
		{"ssh exits 9", `cat >/dev/null; echo oops >&2; exit 9`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			installFakeSSH(t, tc.script)
			res := Run(context.Background(), Input{Host: "test-host", Dir: repo, Command: "true", TimeLimit: 5 * time.Second})
			mf, ok := res.Outcome.(MachineFailed)
			require(t, ok && mf.Reason != nil && mf.Unreachable == tc.unreachable, "outcome = %#v, want MachineFailed unreachable=%v", res.Outcome, tc.unreachable)
		})
	}
}
