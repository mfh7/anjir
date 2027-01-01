package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/briefwrite"
	"github.com/mfh7/anjir/v2/internal/proc"
	"github.com/mfh7/anjir/v2/internal/reap"
	"github.com/mfh7/anjir/v2/internal/scratch"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// briefSeatLane is a brief-writer lane in the project config.
const briefSeatLane = "\n[seats.brief-writer]\nharness = \"claude\"\nmodel = \"m1\"\n"

// seatHerdr stands in for herdr behind the command's App. pane split fails, so
// the client opens a tab; pane get reports the repository, so the owner check
// passes. pane run plays the brief-writer seat of T-1, the first task of a
// fresh ledger: it writes draft at brief.md in the task's scratch folder and
// files the worker report.
type seatHerdr struct {
	repo   string
	draft  string
	panes  int
	closed int
	ran    string
}

func (f *seatHerdr) Run(_ context.Context, args ...string) (string, error) {
	switch strings.Join(args[:min(2, len(args))], " ") {
	case "pane split":
		return "", errors.New("no workspace to split")
	case "tab create":
		f.panes++
		return `{"result":{"root_pane":{"pane_id":"p1"}}}`, nil
	case "pane get":
		return `{"result":{"pane":{"pane_id":"p1","cwd":` + testenv.Quote(f.repo) + `}}}`, nil
	case "pane close":
		f.closed++
	case "pane run":
		f.ran = ranText(args[3])
		if err := os.WriteFile(filepath.Join(scratch.Dir(f.repo, "T-1"), "brief.md"), []byte(f.draft), 0o600); err != nil {
			return "", err
		}
		return "", app.New(app.Opts{}).Report(f.repo, "T-1", "drafted")
	}
	return "", nil
}

// ranText returns a pane run line with the text of a Windows launcher script
// appended, so the test finds the launch words on every system.
func ranText(line string) string {
	const prefix = `powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "`
	if p, ok := strings.CutPrefix(line, prefix); ok {
		p = strings.TrimSuffix(p, `"`)
		if b, err := os.ReadFile(p); err == nil {
			line += "\n" + string(b)
		}
	}
	return line
}

// briefWriteRepo is a repository whose project config holds seat, with the
// working folder in it and the command's App on a seatHerdr whose seat writes
// draft. The worktrees folder is the default one under the test's HOME.
func briefWriteRepo(t *testing.T, seat, draft string) (string, *seatHerdr) {
	t.Helper()
	repo := initRepo(t)
	if err := os.Mkdir(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repo, ".anjir2"), "project.toml", "test_cmd = \"true\"\n"+seat)
	t.Chdir(repo)
	h := &seatHerdr{repo: repo, draft: draft}
	old := briefWriteApp
	t.Cleanup(func() { briefWriteApp = old })
	briefWriteApp = func(opts app.Opts) briefWriter {
		opts.Herdr, opts.HerdrBin, opts.BuiltinQuota = h, "/nonexistent/anjir2-tests-must-not-run-herdr", nil
		return app.New(opts)
	}
	return repo, h
}

// writeFile writes text at dir/name and returns the path.
func writeFile(t *testing.T, dir, name, text string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestBriefWriteBothModes: new mode and an in-place fix round through the real
// command entry point write the seat's draft to --out, print the task id and
// the success line, close the task with one brief-writer run and record no
// decision; then the real brief check, without --review, reads the output and
// names its sha256. The draft has no launch line, so the check finds that and
// exits 1. The fixed brief's sha256 differs from the input brief's. The
// project's worktrees folder is relative, and the task stores it absolute. The
// pane ran the lane's harness and model, and the seat lane, which sets no
// effort, took the effort of the roster lane with its harness and model. The
// brief of both rounds sits untracked in the repository beside the tracked
// base.txt.
func TestBriefWriteBothModes(t *testing.T) {
	const draft = "Write the thing.\n"
	for _, mode := range []string{"new", "fix"} {
		t.Run(mode, func(t *testing.T) {
			roster := "\n[[roster]]\nharness = \"claude\"\nmodel = \"m1\"\neffort = \"high\"\n"
			repo, h := briefWriteRepo(t, "worktrees_dir = \"../wt\""+briefSeatLane+roster, draft)
			dir := repo
			out := filepath.Join(dir, "brief.md")
			args := []string{"brief", "write", "--from", writeFile(t, dir, "note.md", "facts\n"), "--out", out}
			if mode == "fix" {
				writeFile(t, dir, "brief.md", "Old brief.\n")
				args = []string{"brief", "write", "--fix", writeFile(t, dir, "fixes.md", "- say the thing\n"), "--brief", out, "--out", out}
			}
			before := sha256.Sum256([]byte("Old brief.\n"))
			code, stdout, stderr := executeBoth(t, args...)
			if code != 0 || stdout != "T-1\n" || !strings.Contains(stderr, "anjir2: brief written to "+out+"\n") {
				t.Fatalf("exit %d, stdout %q, stderr %q; want 0, T-1 and the success line", code, stdout, stderr)
			}
			got, err := os.ReadFile(out)
			if err != nil || string(got) != draft || sha256.Sum256(got) == before {
				t.Fatalf("output = %q (%v), want the draft %q, unlike the input brief", got, err, draft)
			}
			l := decisionQuotaYesLedger(t, repo)
			task, err := l.Task("T-1")
			if err != nil || task.Status != "closed" {
				t.Fatalf("task = %+v (%v), want closed", task, err)
			}
			if _, wt, _, err := l.TaskRequest("T-1"); err != nil || !filepath.IsAbs(wt) {
				t.Fatalf("stored worktree = %q (%v), want an absolute path", wt, err)
			}
			runs, err := l.Runs("T-1")
			if err != nil || len(runs) != 1 || runs[0].Role != "brief-writer" {
				t.Fatalf("runs = %+v (%v), want one brief-writer run", runs, err)
			}
			if ds, err := l.Decisions(); err != nil || len(ds) != 0 {
				t.Fatalf("decisions = %+v (%v), want none", ds, err)
			}
			if !strings.Contains(h.ran, "'claude' ") || !strings.Contains(h.ran, " '--model' 'm1' '--effort' 'high' ") {
				t.Fatalf("pane ran %q, want the lane's harness claude, model m1 and the roster's effort high", h.ran)
			}
			if h.panes != 1 || h.closed != 1 {
				t.Fatalf("panes %d, closed %d; want 1 and 1", h.panes, h.closed)
			}
			code, stdout, _ = executeBoth(t, "brief", "check", out)
			if want := fmt.Sprintf("brief: %s sha256 %x\n", out, sha256.Sum256(got)); code != 1 || !strings.HasPrefix(stdout, want) {
				t.Fatalf("brief check: exit %d, stdout %q; want 1 and %q first", code, stdout, want)
			}
		})
	}
}

// TestBriefWriteRefusals: every refusal that reaches the command prints its
// text after "anjir2: " on stderr, exits 2, creates no task and starts no
// pane: the inputs, the output (also one git tracks, or a case alias of it or
// of its folder on a case-insensitive file system, which leaves the tracked
// files' bytes as committed), the lock, and the lane, which never
// falls back to the roster, is refused by its seat's lanes when it has none
// to take, and needs a known harness.
// {d} is the test's folder and {r} the repository, which tracks tracked.md;
// the ledger holds the open decision D-1.
func TestBriefWriteRefusals(t *testing.T) {
	lock := fmt.Sprintf("%d \n", os.Getpid())
	for _, tc := range []struct {
		name, seat string
		files      map[string]string
		args       string
		want       string
	}{
		{"missing input", "", nil, "--from {d}/none.md --out {d}/out.md", "brief write: the input file {d}/none.md does not exist"},
		{"empty input", "", map[string]string{"note.md": ""}, "--from {d}/note.md --out {d}/out.md", "brief write: the input file {d}/note.md is empty"},
		{"over-cap input", "", map[string]string{"note.md": strings.Repeat("x", briefwrite.MaxBytes+1)}, "--from {d}/note.md --out {d}/out.md", "brief write: the input file {d}/note.md is over 128 KiB (131072 bytes)"},
		{"no out", "", map[string]string{"note.md": "f"}, "--from {d}/note.md", "brief write: --out is required in new mode"},
		{"unknown decision", "", map[string]string{"brief.md": "b"}, "--fix D-9 --brief {d}/brief.md --out {d}/out.md", "brief write: there is no decision D-9"},
		{"open decision", "", map[string]string{"brief.md": "b"}, "--fix D-1 --brief {d}/brief.md --out {d}/out.md", "brief write: decision D-1 is still open; the user has not answered it"},
		{"empty fix list", "", map[string]string{"brief.md": "b", "fixes.md": ""}, "--fix {d}/fixes.md --brief {d}/brief.md --out {d}/out.md", "brief write: the fix list {d}/fixes.md is empty"},
		{"existing output", "", map[string]string{"note.md": "f", "out.md": "kept"}, "--from {d}/note.md --out {d}/out.md", "brief write: the output file {d}/out.md exists; new mode never overwrites"},
		{"held lock", "", map[string]string{"note.md": "f", "out.md.brief-write.lock": lock}, "--from {d}/note.md --out {d}/out.md",
			fmt.Sprintf("brief write: another call is writing {d}/out.md (lock {d}/out.md.brief-write.lock held by pid %d)", os.Getpid())},
		{"no lane", "\n[[roster]]\nharness = \"claude\"\nmodel = \"m1\"\n", map[string]string{"note.md": "f"}, "--from {d}/note.md --out {d}/out.md",
			`seat "brief-writer" has no lane of its own and no available lane in its lane order (no lanes in its [seats.brief-writer] table of .anjir2/project.toml)`},
		{"model outside the list", briefSeatLane + "models = [\"m2\"]\n", map[string]string{"note.md": "f"}, "--from {d}/note.md --out {d}/out.md",
			"seat brief-writer takes only the models m2; the lane gives claude/m1"},
		{"unknown harness", "\n[seats.brief-writer]\nharness = \"nosuch\"\nmodel = \"m1\"\n", map[string]string{"note.md": "f"}, "--from {d}/note.md --out {d}/out.md",
			"brief write: the brief-writer lane's harness \"nosuch\" is not in the harness table"},
		{"tracked output", "", map[string]string{"fixes.md": "- fix\n"}, "--fix {d}/fixes.md --brief {r}/tracked.md --out {r}/tracked.md",
			"brief write: the output {r}/tracked.md is a file git tracks in this repository"},
		{"tracked output via symlink", "", map[string]string{"fixes.md": "- fix\n"}, "--fix {d}/fixes.md --brief {r}/sub/secret.md --out {r}/review-alias/../secret.md",
			"brief write: the output {r}/review-alias/../secret.md is a file git tracks in this repository"},
		{"tracked output via case alias", "", map[string]string{"fixes.md": "- fix\n"}, "--fix {d}/fixes.md --brief {r}/Tracked.md --out {r}/Tracked.md",
			"brief write: the output {r}/Tracked.md is a file git tracks in this repository"},
		{"tracked output via folder case alias", "", map[string]string{"fixes.md": "- fix\n"}, "--fix {d}/fixes.md --brief {r}/Sub/secret.md --out {r}/Sub/secret.md",
			"brief write: the output {r}/Sub/secret.md is a file git tracks in this repository"},
		{"lane without model", "\n[seats.brief-writer]\nharness = \"claude\"\n", map[string]string{"note.md": "f"}, "--from {d}/note.md --out {d}/out.md",
			`seat "brief-writer" has only the harness claude of its own and no available lane in its lane order (no lanes in its [seats.brief-writer] table of .anjir2/project.toml)`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.seat == "" {
				tc.seat = briefSeatLane
			}
			repo, h := briefWriteRepo(t, tc.seat, "draft\n")
			l, dir := decisionQuotaYesLedger(t, repo), t.TempDir()
			if _, err := l.AddOpenDecision("which way?", ""); err != nil {
				t.Fatal(err)
			}
			writeFile(t, repo, "tracked.md", "Committed brief.\n")
			if err := os.MkdirAll(filepath.Join(repo, "sub", "inner"), 0o755); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(repo, "sub"), "secret.md", "Committed brief.\n")
			if err := os.Symlink(filepath.Join("sub", "inner"), filepath.Join(repo, "review-alias")); err != nil {
				t.Fatal(err)
			}
			git(t, repo, "add", "tracked.md", "sub/secret.md")
			git(t, repo, "commit", "-qm", "tracked")
			if alias := map[string]string{"tracked output via case alias": "Tracked.md", "tracked output via folder case alias": "Sub"}[tc.name]; alias != "" {
				if _, err := os.Stat(filepath.Join(repo, alias)); errors.Is(err, os.ErrNotExist) {
					t.Skipf("case-sensitive file system: %v", err)
				} else if err != nil {
					t.Fatal(err)
				}
			}
			for name, text := range tc.files {
				writeFile(t, dir, name, text)
			}
			r := strings.NewReplacer("{d}", dir, "{r}", repo)
			args := strings.Fields("brief write " + r.Replace(tc.args))
			code, stdout, stderr := executeBoth(t, args...)
			if want := "anjir2: " + r.Replace(tc.want); code != 2 || stdout != "" || !strings.HasPrefix(stderr, want) {
				t.Fatalf("exit %d, stdout %q, stderr %q; want 2, nothing and %q", code, stdout, stderr, want)
			}
			if tasks, err := l.Tasks(); err != nil || len(tasks) != 0 || h.panes != 0 {
				t.Fatalf("tasks %+v (%v), panes %d; want none", tasks, err, h.panes)
			}
			for _, name := range []string{"tracked.md", filepath.Join("sub", "secret.md")} {
				if got, err := os.ReadFile(filepath.Join(repo, name)); string(got) != "Committed brief.\n" || err != nil {
					t.Fatalf("%s = %q (%v), want the committed bytes", name, got, err)
				}
			}
		})
	}
}

// TestBriefWriteStopExitsOne: a seat that reports with an empty draft stops
// the task after its row: execute prints the stop's reason and exits 1, and
// the output is not created. anjir2 show reads the stop back, as a detached
// call's caller does: the cause word and the escalate line.
func TestBriefWriteStopExitsOne(t *testing.T) {
	repo, _ := briefWriteRepo(t, briefSeatLane, "")
	dir := t.TempDir()
	out := filepath.Join(dir, "out.md")
	code, stdout, stderr := executeBoth(t, "brief", "write", "--from", writeFile(t, dir, "note.md", "facts\n"), "--out", out)
	if want := "anjir2: task T-1 stopped: brief write: the draft is empty"; code != 1 || stdout != "" || !strings.HasPrefix(stderr, want) {
		t.Fatalf("exit %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
	if task, err := decisionQuotaYesLedger(t, repo).Task("T-1"); err != nil || task.Status != "stopped" {
		t.Fatalf("task = %+v (%v), want stopped", task, err)
	}
	if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("output stat = %v, want not created", err)
	}
	code, stdout, _ = executeBoth(t, "show", "T-1")
	if want := "stop cause: unset\nstop reason: brief write: the draft is empty"; code != 0 || !strings.Contains(stdout, want) {
		t.Fatalf("show: exit %d, stdout %q; want 0 and %q", code, stdout, want)
	}
}

// detachWriter records the calls of the command's App and answers DetachBrief
// with err.
type detachWriter struct {
	err             error
	writes, detachs []briefwrite.Request
}

func (f *detachWriter) BriefWrite(_ context.Context, _ string, req briefwrite.Request, _, _ io.Writer) error {
	f.writes = append(f.writes, req)
	return nil
}

func (f *detachWriter) DetachBrief(_ context.Context, _ string, req briefwrite.Request, _, _ io.Writer) error {
	f.detachs = append(f.detachs, req)
	return f.err
}

// TestBriefWriteDetach: --detach reaches DetachBrief once with the parsed
// request and never BriefWrite; a child that exits before it registers exits
// with the child's code.
func TestBriefWriteDetach(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		code int
	}{
		{"registered", nil, 0},
		{"child exit", &app.ChildExitError{Code: 3}, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			briefWriteRepo(t, briefSeatLane, "draft\n")
			f := &detachWriter{err: tc.err}
			briefWriteApp = func(app.Opts) briefWriter { return f }
			dir := t.TempDir()
			note, out := writeFile(t, dir, "note.md", "f"), filepath.Join(dir, "out.md")
			code, _, _ := executeBoth(t, "brief", "write", "--from", note, "--out", out, "--detach")
			want := briefwrite.Request{Mode: briefwrite.ModeNew, From: note, Out: out, Detach: true}
			if code != tc.code || len(f.writes) != 0 || len(f.detachs) != 1 || f.detachs[0] != want {
				t.Fatalf("exit %d, writes %+v, detaches %+v; want %d, none and one of %+v", code, f.writes, f.detachs, tc.code, want)
			}
		})
	}
}

// TestBriefWriteCapMatchesBriefCheck: the input cap of brief write is the cap
// of brief check, so a brief one accepts the other reads whole.
func TestBriefWriteCapMatchesBriefCheck(t *testing.T) {
	if briefwrite.MaxBytes != app.BriefMaxBytes {
		t.Fatalf("briefwrite.MaxBytes = %d, app.BriefMaxBytes = %d", briefwrite.MaxBytes, app.BriefMaxBytes)
	}
}

// briefReap records the marks of each plan and returns no target, so every
// look ends checked.
type briefReap struct {
	plans [][]string
}

func (r *briefReap) Plan(_ context.Context, _ string, marks []string) ([]proc.Proc, error) {
	r.plans = append(r.plans, marks)
	return nil, nil
}

func (r *briefReap) Stop(context.Context, []proc.Proc) (reap.Report, error) {
	return reap.Report{}, nil
}

func (r *briefReap) Left(context.Context, []proc.Proc) ([]proc.Proc, error) {
	return nil, nil
}

// TestBriefWriteReaps: a brief write that reached its task row reaps at the
// end and records the line as a watchdog event, without printing it: a good
// draft exits 0 with only the task id on stdout and closes the task, an empty
// draft exits 1 and stops it, the marks holding the stored worktree path, and a
// refused call exits 2 with no reaper call and no task.
func TestBriefWriteReaps(t *testing.T) {
	const reapLine = "reap: checked, no process of this task is left"
	rows := []struct {
		name, draft string
		refused     bool
		wantCode    int
		wantStatus  string
		wantStdout  string
	}{
		{name: "good draft", draft: "Write the thing.\n", wantCode: 0, wantStatus: "closed", wantStdout: "T-1\n"},
		{name: "empty draft", draft: "", wantCode: 1, wantStatus: "stopped", wantStdout: ""},
		{name: "refused", refused: true, wantCode: 2},
	}
	for _, tc := range rows {
		t.Run(tc.name, func(t *testing.T) {
			repo, h := briefWriteRepo(t, "worktrees_dir = \"../wt\""+briefSeatLane, tc.draft)
			r := &briefReap{}
			briefWriteApp = func(opts app.Opts) briefWriter {
				opts.Herdr, opts.HerdrBin, opts.BuiltinQuota = h, "/nonexistent/anjir2-tests-must-not-run-herdr", nil
				opts.Reap = r
				return app.New(opts)
			}
			dir := t.TempDir()
			out := filepath.Join(dir, "out.md")
			args := []string{"brief", "write", "--from", writeFile(t, dir, "note.md", "facts\n"), "--out", out}
			if tc.refused {
				tracked := writeFile(t, repo, "tracked.md", "Committed brief.\n")
				git(t, repo, "add", "tracked.md")
				git(t, repo, "commit", "-qm", "tracked")
				args = []string{"brief", "write", "--fix", writeFile(t, dir, "fixes.md", "- fix\n"), "--brief", tracked, "--out", tracked}
			}
			code, stdout, stderr := executeBoth(t, args...)
			if code != tc.wantCode || stdout != tc.wantStdout {
				t.Fatalf("exit %d, stdout %q; want %d, %q", code, stdout, tc.wantCode, tc.wantStdout)
			}
			l := decisionQuotaYesLedger(t, repo)
			if tc.refused {
				if len(r.plans) != 0 {
					t.Errorf("reaper plans = %v, want none", r.plans)
				}
				if tasks, err := l.Tasks(); err != nil || len(tasks) != 0 {
					t.Fatalf("tasks = %+v (%v), want none", tasks, err)
				}
				return
			}
			if tc.wantCode == 0 && stderr != "anjir2: brief written to "+out+"\n" {
				t.Errorf("stderr = %q, want only the success line", stderr)
			}
			task, err := l.Task("T-1")
			if err != nil || task.Status != tc.wantStatus {
				t.Fatalf("task = %+v (%v), want %s", task, err, tc.wantStatus)
			}
			events, err := l.Events("T-1")
			if err != nil {
				t.Fatal(err)
			}
			var reaps []string
			for _, e := range events {
				if e.Kind == "watchdog" && strings.HasPrefix(e.Line, "reap: ") {
					reaps = append(reaps, e.Line)
				}
			}
			if len(reaps) != 1 || reaps[0] != reapLine {
				t.Errorf("watchdog events = %q, want one %q", reaps, reapLine)
			}
			if tc.wantStatus == "stopped" {
				_, wt, _, err := l.TaskRequest("T-1")
				if err != nil || !filepath.IsAbs(wt) {
					t.Fatalf("stored worktree = %q (%v), want an absolute path", wt, err)
				}
				if len(r.plans) == 0 || !slices.Contains(r.plans[0], wt) {
					t.Errorf("plan marks = %v, want the stored worktree %s", r.plans, wt)
				}
			}
		})
	}
}
