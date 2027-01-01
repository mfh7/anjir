package permcheck

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestMain points HOME at a temp dir so no test reads the real home.
func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

var testAllow = []config.PermissionAllow{
	{Command: "go test", Options: []string{"-run", "-count", "-timeout", "-v", "-race", "-short"}},
	{Command: "go vet"},
	{Command: "go build", Options: []string{"-v"}},
	{Command: "gofmt", Options: []string{"-l", "-d"}},
	{Command: "git status", Options: []string{"--short", "-s", "--porcelain"}},
	{Command: "git diff", Options: []string{"--stat", "--name-only", "--name-status", "--cached"}},
	{Command: "git log", Options: []string{"--oneline", "--stat", "-n", "-p"}},
	{Command: "git show", Options: []string{"--stat", "--name-only", "-p"}},
	{Command: "rg", Options: []string{"-n", "-i", "-l", "-w", "-F", "-c", "-g"}},
	{Command: "ls", Options: []string{"-l", "-a", "-la", "-1"}},
	{Command: "cat"},
}

// tree is a temp repo, worktree, outside folder and look-alike folder.
type tree struct{ root, repo, wt, out, look string }

func newTree(t *testing.T) tree {
	t.Helper()
	root := t.TempDir()
	tr := tree{root, filepath.Join(root, "repo"), filepath.Join(root, "wt"), filepath.Join(root, "out"), filepath.Join(root, "wt-other")}
	fatal := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range []string{"repo/x", "wt/.git/config", "wt/.git/hooks/x", "wt/ok.txt", "wt/ignored.txt", "wt/internal/config/config.go", "wt/sub/only.txt", "wt/sub/.env", "wt-other/ok.txt", "out/file.txt"} {
		p := filepath.Join(root, filepath.FromSlash(rel))
		fatal(os.MkdirAll(filepath.Dir(p), 0o755))
		fatal(os.WriteFile(p, []byte("x\n"), 0o644))
	}
	for name, target := range map[string]string{"broken": filepath.Join(root, "missing"), "link-git": filepath.Join(tr.wt, ".git", "config"), "link-ignored": filepath.Join(tr.wt, "ignored.txt"), "outlink": tr.out, "sub/link": tr.out} {
		fatal(os.Symlink(target, filepath.Join(tr.wt, name)))
	}
	return tr
}
func (tr tree) p(cwd string) Paths {
	if cwd == "" {
		cwd = tr.wt
	} else if !filepath.IsAbs(cwd) {
		cwd = filepath.Join(tr.wt, cwd)
	}
	return Paths{Repo: tr.repo, Worktree: tr.wt, Cwd: cwd, Ignored: noIgnore}
}
func (tr tree) real(t *testing.T, rel string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(filepath.Join(tr.wt, rel))
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func noIgnore(root, path string) (bool, error) { return false, nil }
func ignoreOnly(paths ...string) func(root, path string) (bool, error) {
	return func(root, path string) (bool, error) { return slices.Contains(paths, path), nil }
}
func ignoreErr(want string) func(root, path string) (bool, error) {
	return func(root, path string) (bool, error) {
		if path == want {
			return false, errors.New("ignore boom")
		}
		return false, nil
	}
}
func TestCheckAllowed(t *testing.T) {
	tr := newTree(t)
	for _, tc := range []struct{ command, cwd string }{
		{"go test ./internal/config -run '^(TestA|TestB)$' -count=1", ""},
		{"go vet ./...", ""},
		{"go build -v ./internal", ""},
		{"gofmt -l .", ""},
		{"git status --short", ""},
		{"git diff main..HEAD --stat", ""},
		{"git log --oneline -n 5", ""},
		{"git show HEAD~1", ""},
		{`rg -n "a b" internal`, ""},
		{"ls -la", ""},
		{"cat ok.txt", ""},
		{"cat only.txt", "sub"},
		{"go test ./...", "sub"},
	} {
		if err := Check(tc.command, testAllow, tr.p(tc.cwd)); err != nil {
			t.Errorf("Check(%q) = %v, want nil", tc.command, err)
		}
	}
}

type refused struct {
	name, command string
	cwd           string
	p             Paths
	empty         bool
	wantExact     string
	want          []string
}

func TestCheckRefused(t *testing.T) {
	tr := newTree(t)
	rows := []refused{
		{name: "empty list", command: "cat ok.txt", empty: true, wantExact: "no command is allowed: [[permissions.allow]] in .anjir2/project.toml is empty"},
		{name: "zsh equals word", command: "cat =ls", want: []string{`"=ls"`, "'='", "start of a word"}},
		{name: "tilde word", command: "cat ~/x", want: []string{`"~/x"`, "'~'", "start of a word"}},
		{name: "tab", command: "cat a\tb", want: []string{`"a\tb"`, "control character"}},
		{name: "unclosed quote", command: `rg "a internal`, want: []string{`"\"a internal"`, "unclosed quote"}},
		{name: "invalid UTF-8", command: "cat ok\xff.txt", want: []string{"invalid UTF-8"}},
		{name: "wrong command", command: "go testx ./internal", want: []string{"go testx", "match no entry"}},
		{name: "quoted command word", command: `"go" test ./internal`, want: []string{`"go"`, "may not be quoted"}},
		{name: "unlisted option", command: "go test -exec x", want: []string{"-exec", "not listed"}},
		{name: "quoted unlisted option", command: `go test "-exec" x`, want: []string{"-exec", "not listed"}},
		{name: "go build writes a file", command: "go build -o x", want: []string{"-o", "not listed"}},
		{name: "gofmt writes a file", command: "gofmt -w x", want: []string{"-w", "not listed"}},
		{name: "option behind equals", command: "git diff --output=x", want: []string{"--output", "not listed"}},
		{name: "rg runs a program", command: "rg --pre x", want: []string{"--pre", "not listed"}},
		{name: "environment assignment", command: "GOFLAGS=-exec go test", want: []string{"GOFLAGS=-exec go", "match no entry"}},
		{name: "cat parent", command: "cat ../x", want: []string{`"../x"`, `".."`}},
		{name: "cat dotdot inside a path", command: "cat internal/../..", want: []string{`"internal/../.."`, `".."`}},
		{name: "cat .git", command: "cat .git/config", want: []string{".git/config", ".git"}},
		{name: "cat .GIT", command: "cat .GIT/config", want: []string{".GIT/config", ".git"}},
		{name: "broken link", command: "cat broken", want: []string{"broken", "link cannot be resolved"}},
		{name: "link to .git/config", command: "cat link-git", want: []string{"link-git", "below .git"}},
		{name: "ignored file", command: "cat ignored.txt", p: Paths{Repo: tr.repo, Worktree: tr.wt, Cwd: tr.wt, Ignored: ignoreOnly(tr.real(t, "ignored.txt"))}, want: []string{"ignored.txt", "is ignored"}},
		{name: "ignored error", command: "cat ok.txt", p: Paths{Repo: tr.repo, Worktree: tr.wt, Cwd: tr.wt, Ignored: ignoreErr(tr.real(t, "ok.txt"))}, want: []string{"ok.txt", "ignore boom"}},
		{name: "link to an ignored file", command: "cat link-ignored", p: Paths{Repo: tr.repo, Worktree: tr.wt, Cwd: tr.wt, Ignored: ignoreOnly(tr.real(t, "ignored.txt"))}, want: []string{"link-ignored", "is ignored"}},
		{name: "cwd subfolder resolves .env from there", command: "cat .env", cwd: "sub", p: Paths{Repo: tr.repo, Worktree: tr.wt, Cwd: filepath.Join(tr.wt, "sub"), Ignored: ignoreOnly(tr.real(t, "sub/.env"))}, want: []string{".env", "is ignored"}},
		{name: "cwd subfolder link to outside only there", command: "cat link", cwd: "sub", want: []string{"link", "outside the repository"}},
		{name: "folder whose name only starts with the worktree name", command: "cat '" + filepath.Join(tr.look, "ok.txt") + "'", want: []string{strconv.Quote(filepath.Join(tr.look, "ok.txt")), "outside the repository"}},
		{name: "absolute path outside", command: "cat '" + filepath.Join(tr.out, "file.txt") + "'", want: []string{strconv.Quote(filepath.Join(tr.out, "file.txt")), "outside the repository"}},
		{name: "absolute path outside behind equals", command: "rg -g='" + filepath.Join(tr.out, "file.txt") + "' internal", want: []string{strconv.Quote("-g=" + filepath.Join(tr.out, "file.txt")), "outside the repository"}},
		{name: "absolute missing path outside", command: "cat '" + filepath.Join(tr.out, "missing.txt") + "'", want: []string{strconv.Quote(filepath.Join(tr.out, "missing.txt")), "outside the repository"}},
		{name: "working folder empty", command: "go test", p: Paths{Repo: tr.repo, Worktree: tr.wt, Cwd: "", Ignored: noIgnore}, want: []string{`working folder ""`, "empty"}},
		{name: "working folder relative", command: "go test", p: Paths{Repo: tr.repo, Worktree: tr.wt, Cwd: "sub", Ignored: noIgnore}, want: []string{`"sub"`, "not absolute"}},
		{name: "working folder missing", command: "go test", p: tr.p("missing"), want: []string{"missing", "cannot be resolved"}},
		{name: "working folder outside", command: "go test", p: tr.p(tr.out), want: []string{"out", "lies outside the repository"}},
		{name: "working folder lookalike", command: "go test", p: tr.p(tr.look), want: []string{"wt-other", "lies outside the repository"}},
		{name: "working folder below .git", command: "go test", p: tr.p(".git/hooks"), want: []string{".git", "below .git"}},
		{name: "working folder ignored", command: "go test", p: Paths{Repo: tr.repo, Worktree: tr.wt, Cwd: tr.wt, Ignored: ignoreOnly(tr.real(t, "."))}, want: []string{"wt", "is ignored"}},
		{name: "working folder ignored error", command: "go test", p: Paths{Repo: tr.repo, Worktree: tr.wt, Cwd: tr.wt, Ignored: ignoreErr(tr.real(t, "."))}, want: []string{"wt", "ignore boom"}},
		{name: "working folder link leads outside", command: "go test", p: tr.p("outlink"), want: []string{"outlink", "lies outside the repository"}},
	}
	for _, c := range ";&|<>$`\\(){}*?[]#!" {
		w := "a" + string(c) + "b"
		rows = append(rows, refused{name: "outside quotes " + strconv.QuoteRune(c), command: "cat " + w, want: []string{strconv.Quote(w), strconv.QuoteRune(c), "outside quotes"}})
	}
	for _, c := range "$`\\!" {
		raw := `"a` + string(c) + `b"`
		rows = append(rows, refused{name: "double quotes " + strconv.QuoteRune(c), command: "cat " + raw, want: []string{strconv.Quote(raw), strconv.QuoteRune(c), "double quotes"}})
	}
	for _, tc := range rows {
		t.Run(tc.name, func(t *testing.T) {
			p := tc.p
			if p.Repo == "" {
				p = tr.p(tc.cwd)
			}
			allow := testAllow
			if tc.empty {
				allow = nil
			}
			err := Check(tc.command, allow, p)
			if err == nil {
				t.Fatalf("Check(%q) = nil, want refused", tc.command)
			}
			if tc.wantExact != "" && err.Error() != tc.wantExact {
				t.Errorf("error = %q, want %q", err, tc.wantExact)
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q lacks %q", err, w)
				}
			}
		})
	}
	lt := newTree(t)
	if err := os.Symlink(lt.out, filepath.Join(lt.wt, "link")); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"cat link", "go test ./link/..."} {
		if err := Check(cmd, testAllow, lt.p("")); err == nil || !strings.Contains(err.Error(), "link") || !strings.Contains(err.Error(), "outside the repository") {
			t.Errorf("Check(%q) = %v, want refusal naming link outside", cmd, err)
		}
	}
}

// TestProjectListRefusesGlob: the repository's own list has no -g for rg, so a
// quoted glob that overrides the ignore rules is refused and the error names -g.
func TestProjectListRefusesGlob(t *testing.T) {
	repo, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	p, err := config.Load(repo)
	if err != nil {
		t.Fatalf("Load of the repository project.toml: %v", err)
	}
	const command = `rg -g '.en?' SECRET`
	err = Check(command, p.Permissions.Allow, Paths{Repo: repo, Worktree: repo, Cwd: repo, Ignored: GitIgnored})
	if err == nil || !strings.Contains(err.Error(), "-g") {
		t.Fatalf("Check(%q) = %v, want a refusal naming -g", command, err)
	}
}

func TestGitIgnored(t *testing.T) {
	base := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", base)
	repo := filepath.Join(base, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{".gitignore": "ignored.txt\n", "ignored.txt": "secret\n", "tracked.txt": "tracked\n"} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("add", ".gitignore", "tracked.txt")
	if got, err := GitIgnored(repo, filepath.Join(repo, "ignored.txt")); err != nil || !got {
		t.Errorf("GitIgnored(ignored file) = %v, %v; want true, nil", got, err)
	}
	if got, err := GitIgnored(repo, filepath.Join(repo, "tracked.txt")); err != nil || got {
		t.Errorf("GitIgnored(tracked file) = %v, %v; want false, nil", got, err)
	}
	plain := filepath.Join(base, "plain")
	if err := os.MkdirAll(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := GitIgnored(plain, filepath.Join(plain, "x")); err == nil {
		t.Error("GitIgnored(no repository) = nil error, want an error")
	}
}
