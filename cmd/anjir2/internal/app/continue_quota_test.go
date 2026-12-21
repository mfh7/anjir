package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/quota"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// quotaContinueRepo creates a committed repository with a worktree and one
// commit on its branch, ready for the stopped task a quota continue test seeds.
func quotaContinueRepo(t *testing.T) (repo, worktree string) {
	t.Helper()
	isolateSessions(t)
	repo = initRepo(t)
	worktrees := filepath.Join(t.TempDir(), "wt")
	writeProject(t, repo, "true", worktrees)
	bootstrap := app.New(app.Opts{})
	if _, err := bootstrap.Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := bootstrap.Set(repo, "watchdog", "off"); err != nil {
		t.Fatalf("Set watchdog: %v", err)
	}
	commitAll(t, repo, "config")

	worktree = filepath.Join(worktrees, "T-1")
	git(t, repo, "worktree", "add", "-b", "t/1-quota", worktree, "main")
	if err := os.WriteFile(filepath.Join(worktree, "marker.txt"), []byte("worker work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, worktree, "add", "marker.txt")
	git(t, worktree, "commit", "-m", "worker: marker")
	return repo, worktree
}

// quotaSeed leaves task T-1 stopped by an outside stop after its checkpoint, on
// the lane pi/test/model: a one-shot task after the written checkpoint, so a
// continue runs the gate, or a reviewed task after the tested one, so it runs
// the review.
func quotaSeed(t *testing.T, tier string) (repo, id string) {
	t.Helper()
	repo, worktree := quotaContinueRepo(t)
	req := flow.Request{Title: "Quota continue", Prompt: "add marker", Harness: "pi", Model: "test/model", Tier: tier}
	stages := []string{"written"}
	if tier == flow.TierReviewed {
		req.Reviewer = flow.Lane{Harness: "pi", Model: "old-rev"}
		stages = []string{"written", "tested"}
	}
	l := openLedger(t, repo)
	id, err := l.NewTask("Quota continue", tier, "t/1-quota")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	encoded, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("encode request: %v", err)
	}
	if err := l.SetTaskRequest(id, string(encoded), worktree); err != nil {
		t.Fatalf("SetTaskRequest: %v", err)
	}
	sha := git(t, worktree, "rev-parse", "HEAD")
	for _, stage := range stages {
		cp := fmt.Sprintf(`{"stage":%q,"sha":%q,"harness":"pi","model":"test/model"}`, stage, sha)
		if err := l.AddEvent(id, "checkpoint", cp); err != nil {
			t.Fatalf("AddEvent checkpoint: %v", err)
		}
	}
	if err := l.AddEvent(id, "cause", "outside"); err != nil {
		t.Fatalf("AddEvent cause: %v", err)
	}
	if err := l.SetStatus(id, "stopped"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	return repo, id
}

// quotaContinueOn builds a continue's App on the fake herdr, with q as its
// whole lane check, the user's answer and the decision that backs a reviewer
// lane change.
func quotaContinueOn(t *testing.T, repo, decision, quotaOK string, q quota.Reader, stderr io.Writer) (*app.App, *resumeHerdr) {
	t.Helper()
	f := &resumeHerdr{fakeHerdr: &fakeHerdr{t: t, repo: repo}, alive: true}
	a := app.New(app.Opts{
		Herdr: f, HerdrBin: noRealHerdr, Stderr: stderr, Quota: q,
		QuotaOK: quotaOK, Decision: decision, SkipOverrideGuard: true,
		HarnessOverrides: filepath.Join(t.TempDir(), "none.toml"),
	})
	return a, f
}

// reviewerOK answers a launched reviewer with an OK verdict, so the reviewed
// continue lands.
func reviewerOK(t *testing.T, a *app.App, repo string) func(_, cmd string) {
	t.Helper()
	return func(_, cmd string) {
		m := reportRef.FindStringSubmatch(cmd)
		if m == nil {
			t.Fatalf("launch command has no report instruction: %s", cmd)
		}
		if err := a.ReportWithRole(repo, m[1], "reviewer", "looks good\nVERDICT: OK"); err != nil {
			t.Fatalf("reviewer report: %v", err)
		}
	}
}

// askLane is the lane the reviewer flags name in these tests.
var askLane = flow.Lane{Harness: "codex", Model: "rev2"}

// askLaneDecision records the decision a reviewer lane change needs.
func askLaneDecision(t *testing.T, repo string) {
	t.Helper()
	if _, err := app.New(app.Opts{}).AddDecision(repo, "which reviewer?", "use codex rev2 on this task", "user", ""); err != nil {
		t.Fatalf("AddDecision: %v", err)
	}
}

// quotaContinueQuestion is the question a continue asks about pi/test/model at
// 5 percent left: the writer lane of the seeded task.
const quotaContinueQuestion = "quota: continue T-1: pi/test/model 5 percent left (ask line 10): launch it anyway?"

// TestContinueNoFlagsEmptyLaneRefused: the stored writer lane at 0 percent is
// refused before the claim, with no question and no launch.
func TestContinueNoFlagsEmptyLaneRefused(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	repo, id := quotaSeed(t, flow.TierOneShot)
	a, _ := quotaContinueOn(t, repo, "", "", newQuotaRead(map[string]int{"pi/test/model": 0}, nil), &stderr)

	var out bytes.Buffer
	err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, &out)
	if err == nil {
		t.Fatal("Continue: want the refusal of the empty lane")
	}
	want := "continue refused: quota: pi/test/model has 0 percent left; the continue at gate needs it: continue after its reset"
	if err.Error() != want {
		t.Fatalf("error = %q, want %q", err, want)
	}
	if out.Len() != 0 {
		t.Fatalf("printed %q, want nothing on a refusal", out.String())
	}
	if ds := decisionsOf(t, repo); len(ds) != 0 {
		t.Fatalf("decisions = %+v, want none", ds)
	}
	l := openLedger(t, repo)
	if got := countEvents(t, l, id, "dispatch"); got != 0 {
		t.Fatalf("dispatch events = %d, want none: no claim taken", got)
	}
	if pid, ok, err := l.ClientPID(id); err != nil || ok || pid != 0 {
		t.Fatalf("client pid = %d, %v, %v; want the task unclaimed", pid, ok, err)
	}
	task, err := l.Task(id)
	if err != nil || task.Status != "stopped" {
		t.Fatalf("status = %v, %v; want stopped", task.Status, err)
	}
}

// TestContinueNoFlagsUnderAskLineAsks: a stored writer lane at 5 percent with
// no fallback records one open decision and names it in the refusal; a second
// continue reuses it.
func TestContinueNoFlagsUnderAskLineAsks(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	repo, id := quotaSeed(t, flow.TierOneShot)
	a, _ := quotaContinueOn(t, repo, "", "", newQuotaRead(map[string]int{"pi/test/model": 5}, nil), &stderr)

	for i := 1; i <= 2; i++ {
		err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, io.Discard)
		if err == nil {
			t.Fatal("Continue: want the ask step")
		}
		// The refusal must send the manager to `anjir2 continue`, not to a run.
		want := "waiting on D-1 (open: the user decides); after the user's answer continue T-1 again with --quota-ok D-1"
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Continue %d error = %q, want %q", i, err, want)
		}
		if strings.Contains(err.Error(), "run again") {
			t.Errorf("Continue %d error = %q, want no run-again instruction", i, err)
		}
	}
	ds := decisionsOf(t, repo)
	if len(ds) != 1 || !ds[0].Open {
		t.Fatalf("decisions = %+v, want the one open question reused", ds)
	}
	if !strings.HasPrefix(ds[0].Question, "quota: continue T-1:") {
		t.Errorf("question = %q, want the continue's prefix", ds[0].Question)
	}
	if want := "pi/test/model 5 percent left (ask line 10)"; !strings.Contains(ds[0].Question, want) {
		t.Errorf("question = %q, want %q", ds[0].Question, want)
	}
	l := openLedger(t, repo)
	if got := countEvents(t, l, id, "dispatch"); got != 0 {
		t.Fatalf("dispatch events = %d, want none: no claim taken", got)
	}
}

// TestContinueQuotaOKContinues: the user's answered question lets the continue
// run the lane at 5 percent, and the answer is marked used with the task.
func TestContinueQuotaOKContinues(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	repo, id := quotaSeed(t, flow.TierOneShot)
	a, _ := quotaContinueOn(t, repo, "", "D-1", newQuotaRead(map[string]int{"pi/test/model": 5}, nil), &stderr)
	if _, err := a.AddDecision(repo, quotaContinueQuestion, "yes", "user", ""); err != nil {
		t.Fatalf("AddDecision: %v", err)
	}

	var out bytes.Buffer
	if err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, &out); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	if want := "continue T-1: gate after the written checkpoint (1 of 3)\n"; out.String() != want {
		t.Fatalf("printed %q, want %q", out.String(), want)
	}
	if v, ok := settingOfRepo(t, repo, "quota-ok.D-1"); !ok || v != "T-1" {
		t.Errorf("quota-ok.D-1 = %q, %v; want %q", v, ok, "T-1")
	}
	if strings.Contains(stderr.String(), "falling back") {
		t.Errorf("stderr = %q, want no fallback line", stderr.String())
	}
}

// TestContinueQuotaOKYesForms: an answer whose first word is a yes lets the
// continue run the lane at 5 percent, and the answer is marked used with the
// task.
func TestContinueQuotaOKYesForms(t *testing.T) {
	for _, answer := range []string{"ya, lanjut", "Yes."} {
		t.Run(answer, func(t *testing.T) {
			testenv.TempDir(t)
			var stderr bytes.Buffer
			repo, id := quotaSeed(t, flow.TierOneShot)
			a, _ := quotaContinueOn(t, repo, "", "D-1", newQuotaRead(map[string]int{"pi/test/model": 5}, nil), &stderr)
			if _, err := a.AddDecision(repo, quotaContinueQuestion, answer, "user", ""); err != nil {
				t.Fatalf("AddDecision: %v", err)
			}

			var out bytes.Buffer
			if err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, &out); err != nil {
				t.Fatalf("Continue: %v", err)
			}
			if want := "continue T-1: gate after the written checkpoint (1 of 3)\n"; out.String() != want {
				t.Fatalf("printed %q, want %q", out.String(), want)
			}
			if v, ok := settingOfRepo(t, repo, "quota-ok.D-1"); !ok || v != "T-1" {
				t.Errorf("quota-ok.D-1 = %q, %v; want %q", v, ok, "T-1")
			}
		})
	}
}

// TestContinueQuotaOKRefusals: a --quota-ok answer that is not the user's own
// answered question of this continue refuses it, one text each.
func TestContinueQuotaOKRefusals(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, repo string)
		want  string
	}{
		{
			name:  "missing",
			setup: func(t *testing.T, repo string) {},
			want:  "continue: --quota-ok D-9 does not exist",
		},
		{
			name: "open",
			setup: func(t *testing.T, repo string) {
				if _, err := openLedger(t, repo).AddOpenDecision(quotaContinueQuestion, ""); err != nil {
					t.Fatal(err)
				}
			},
			want: "continue: --quota-ok D-1 is not answered yet",
		},
		{
			name: "answered by a delegate",
			setup: func(t *testing.T, repo string) {
				if _, err := openLedger(t, repo).AddDecision(quotaContinueQuestion, "yes", "delegate", ""); err != nil {
					t.Fatal(err)
				}
			},
			want: "continue: --quota-ok D-1 was answered by delegate; a continue under its quota ask line needs the user's own answer (D-391)",
		},
		{
			name: "answered no",
			setup: func(t *testing.T, repo string) {
				if _, err := openLedger(t, repo).AddDecision(quotaContinueQuestion, "no", "user", ""); err != nil {
					t.Fatal(err)
				}
			},
			want: `continue: --quota-ok D-1 is not a yes: "no"; the continue starts only on the user's yes (D-391); if the user's words are a yes, mark them with anjir2 decision answer D-1 --by user --quota-yes`,
		},
		{
			name: "answered tidak",
			setup: func(t *testing.T, repo string) {
				if _, err := openLedger(t, repo).AddDecision(quotaContinueQuestion, "tidak", "user", ""); err != nil {
					t.Fatal(err)
				}
			},
			want: `continue: --quota-ok D-1 is not a yes: "tidak"; the continue starts only on the user's yes (D-391); if the user's words are a yes, mark them with anjir2 decision answer D-1 --by user --quota-yes`,
		},
		{
			name: "already used",
			setup: func(t *testing.T, repo string) {
				if _, err := openLedger(t, repo).AddDecision(quotaContinueQuestion, "yes", "user", ""); err != nil {
					t.Fatal(err)
				}
				if err := openLedger(t, repo).SetSetting("quota-ok.D-1", "T-7"); err != nil {
					t.Fatal(err)
				}
			},
			want: "continue: --quota-ok D-1 is already used by T-7; every continue under its ask line needs the user's own answer",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			testenv.TempDir(t)
			var stderr bytes.Buffer
			repo, id := quotaSeed(t, flow.TierOneShot)
			c.setup(t, repo)
			quotaOK := "D-1"
			if c.name == "missing" {
				quotaOK = "D-9"
			}
			a, _ := quotaContinueOn(t, repo, "", quotaOK, newQuotaRead(map[string]int{"pi/test/model": 5}, nil), &stderr)

			err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, io.Discard)
			if err == nil || err.Error() != c.want {
				t.Fatalf("Continue error = %v, want %q", err, c.want)
			}
			l := openLedger(t, repo)
			if got := countEvents(t, l, id, "dispatch"); got != 0 {
				t.Fatalf("dispatch events = %d, want none: no claim taken", got)
			}
			if pid, ok, err := l.ClientPID(id); err != nil || ok || pid != 0 {
				t.Fatalf("client pid = %d, %v, %v; want the task unclaimed", pid, ok, err)
			}
		})
	}
}

// TestContinueReviewerFlagsUnderAskLineAsks: the reviewer flags' lane under its
// ask line with no roster lane to fall back to asks the user for this continue.
func TestContinueReviewerFlagsUnderAskLineAsks(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	repo, id := quotaSeed(t, flow.TierOneShot)
	a, _ := quotaContinueOn(t, repo, "D-1", "", newQuotaRead(map[string]int{"codex/rev2": 5}, nil), &stderr)
	askLaneDecision(t, repo)

	err := a.Continue(context.Background(), repo, id, false, askLane, io.Discard)
	if err == nil {
		t.Fatal("Continue: want the ask step")
	}
	// The flags' path asks for this continue too, not for a run.
	want := "waiting on D-2 (open: the user decides); after the user's answer continue T-1 again with --quota-ok D-2"
	if !strings.Contains(err.Error(), want) {
		t.Errorf("Continue error = %q, want %q", err, want)
	}
	if strings.Contains(err.Error(), "run again") {
		t.Errorf("Continue error = %q, want no run-again instruction", err)
	}
	ds := decisionsOf(t, repo)
	if len(ds) != 2 || !ds[1].Open {
		t.Fatalf("decisions = %+v, want the answered override and one open quota question", ds)
	}
	for _, want := range []string{"quota: continue T-1:", "codex/rev2 5 percent left (ask line 10)", "launch it anyway?"} {
		if !strings.Contains(ds[1].Question, want) {
			t.Errorf("question = %q, want %q", ds[1].Question, want)
		}
	}
	l := openLedger(t, repo)
	if got := countEvents(t, l, id, "dispatch"); got != 0 {
		t.Fatalf("dispatch events = %d, want none: no claim taken", got)
	}
}

// TestContinueDryRunOpensNoDecision: a dry run with the reviewer flags on a
// lane under its ask line returns the refusal and opens nothing.
func TestContinueDryRunOpensNoDecision(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	repo, id := quotaSeed(t, flow.TierOneShot)
	a, _ := quotaContinueOn(t, repo, "D-1", "", newQuotaRead(map[string]int{"codex/rev2": 5}, nil), &stderr)
	askLaneDecision(t, repo)

	var out bytes.Buffer
	err := a.Continue(context.Background(), repo, id, true, askLane, &out)
	if err == nil {
		t.Fatal("Continue: want the refusal of the lane under its ask line")
	}
	if want := "quota: no lane at or above its ask line: codex/rev2: 5 percent, under its ask line 10"; err.Error() != want {
		t.Fatalf("error = %q, want %q", err, want)
	}
	if strings.Contains(err.Error(), "waiting on D-") {
		t.Errorf("error = %q, want no ask step on a dry run", err)
	}
	if out.Len() != 0 {
		t.Fatalf("printed %q, want nothing on a refusal", out.String())
	}
	if ds := decisionsOf(t, repo); len(ds) != 1 {
		t.Fatalf("decisions = %+v, want only the answered override", ds)
	}
	if _, ok := settingOfRepo(t, repo, "quota-ok.D-1"); ok {
		t.Error("a dry run marked the answer used")
	}
	for _, key := range []string{"decision.notified.D-2", "decision.notified.D-1"} {
		if _, ok := settingOfRepo(t, repo, key); ok {
			t.Errorf("%s is set, want no notice from a dry run", key)
		}
	}
	l := openLedger(t, repo)
	if got := countEvents(t, l, id, "dispatch"); got != 0 {
		t.Fatalf("dispatch events = %d, want none", got)
	}
}

// quotaFirstThenError answers a lane's first read with percent and every later
// read with err.
type quotaFirstThenError struct {
	lane    string
	percent int
	err     error
	reads   int
}

func (q *quotaFirstThenError) Read(_ context.Context, lane config.Lane) (quota.Reading, bool, error) {
	if lane.Harness+"/"+lane.Model != q.lane {
		return quota.Reading{}, false, nil
	}
	q.reads++
	if q.reads == 1 {
		return quota.Reading{Percent: q.percent}, true, nil
	}
	return quota.Reading{}, true, q.err
}

// TestContinueUnreadableWarnsOnce: one unreadable lane prints one warning,
// whether the flags' lane was read once or twice (D-395 a, D-742).
func TestContinueUnreadableWarnsOnce(t *testing.T) {
	const warning = "quota unreadable, launching anyway"
	cases := []struct {
		name  string
		tier  string
		flags bool
		q     func() quota.Reader
	}{
		{
			name:  "the reading changes between the two reads",
			tier:  flow.TierReviewed,
			flags: true,
			q: func() quota.Reader {
				return &quotaFirstThenError{lane: "codex/rev2", percent: 80, err: errors.New("quota service down")}
			},
		},
		{
			name:  "the flags' lane is never readable",
			tier:  flow.TierReviewed,
			flags: true,
			q: func() quota.Reader {
				return newQuotaRead(nil, map[string]error{"codex/rev2": errors.New("quota service down")})
			},
		},
		{
			name: "no flags, the writer lane is never readable",
			tier: flow.TierOneShot,
			q: func() quota.Reader {
				return newQuotaRead(nil, map[string]error{"pi/test/model": errors.New("quota service down")})
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			testenv.TempDir(t)
			var stderr bytes.Buffer
			repo, id := quotaSeed(t, c.tier)
			decision := ""
			lane := flow.Lane{}
			if c.flags {
				decision, lane = "D-1", askLane
				askLaneDecision(t, repo)
			}
			a, f := quotaContinueOn(t, repo, decision, "", c.q(), &stderr)
			f.onRun = reviewerOK(t, a, repo)

			if err := a.Continue(context.Background(), repo, id, false, lane, io.Discard); err != nil {
				t.Fatalf("Continue: %v", err)
			}
			if got := strings.Count(stderr.String(), warning); got != 1 {
				t.Fatalf("stderr = %q, want one unreadable-quota warning", stderr.String())
			}
		})
	}
}

// specQuotaRepo returns a committed repository whose roster holds the spec
// lane claude/m1 and codex/r9, whose spec seat lanes hold the fallback omp/m3,
// with the spec seat on claude/m1 and the App's lane check q.
func specQuotaRepo(t *testing.T, percent map[string]int, stderr io.Writer) (*app.App, *fakeHerdr, string) {
	t.Helper()
	seat := "\n[seats.spec-writer]\nlanes = [{ harness = \"omp\", model = \"m3\" }]\n"
	_, f, repo := rosterRepo(t, "", rosterLane("claude", "m1")+rosterLane("codex", "r9")+seat, stderr)
	a := askApp(t, f, stderr, newQuotaRead(percent, nil), "")
	if err := a.Set(repo, "seat.spec-writer.harness", "claude"); err != nil {
		t.Fatalf("Set spec harness: %v", err)
	}
	if err := a.Set(repo, "seat.spec-writer.model", "m1"); err != nil {
		t.Fatalf("Set spec model: %v", err)
	}
	allowSpecTier(t, repo)
	return a, f, repo
}

// specRunRequest is a spec-tier run whose writer is pi/m2 and whose reviewer
// is codex/rev, neither of which the lane check reads.
func specRunRequest() flow.Request {
	return flow.Request{
		Title: "Build it", Prompt: "build it", Harness: "pi", Model: "m2",
		Tier: flow.TierSpec, TierReason: "set with --tier",
		Reviewer: flow.Lane{Harness: "codex", Model: "rev"},
	}
}

// TestSpecLaneUnderAskLineFallsBack: a spec lane under its ask line falls back
// in the spec seat's own lanes, never the roster, and the stored request keeps
// the fallback lane (D-2634, D-2636).
func TestSpecLaneUnderAskLineFallsBack(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	a, f, repo := specQuotaRepo(t, map[string]int{"claude/m1": 5, "omp/m3": 80}, &stderr)
	if err := app.New(app.Opts{}).Set(repo, "watchdog", "off"); err != nil {
		t.Fatalf("Set watchdog: %v", err)
	}
	// The brief round blocks, so the run stops after its request is stored.
	f.onRun = briefAndWorker(t, a, repo, "the brief is unclear\nVERDICT: blocking: the brief is unclear")

	id, err := a.Run(context.Background(), repo, specRunRequest())
	if err == nil {
		t.Fatal("Run: want the brief round's stop")
	}
	want := "quota: claude/m1 has 5 percent left, under its ask line 10; falling back in seat order to omp/m3"
	if !strings.Contains(stderr.String(), want) {
		t.Fatalf("stderr = %q, want %q", stderr.String(), want)
	}
	if got := briefStored(t, repo, id).SpecLane; got != (flow.Lane{Harness: "omp", Model: "m3"}) {
		t.Fatalf("stored spec lane = %+v, want the fallback omp/m3", got)
	}
}

// TestSpecLaneNoFallbackAsks: a spec lane under its ask line with no allowed
// fallback records one open decision and starts no task.
func TestSpecLaneNoFallbackAsks(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	_, f, repo := rosterRepo(t, "", rosterLane("claude", "m1"), &stderr)
	a := askApp(t, f, &stderr, newQuotaRead(map[string]int{"claude/m1": 5}, nil), "")
	for _, kv := range [][2]string{{"seat.spec-writer.harness", "claude"}, {"seat.spec-writer.model", "m1"}} {
		if err := a.Set(repo, kv[0], kv[1]); err != nil {
			t.Fatalf("Set %s: %v", kv[0], err)
		}
	}
	allowSpecTier(t, repo)

	if _, err := a.Run(context.Background(), repo, specRunRequest()); err == nil {
		t.Fatal("Run: want the ask step")
	} else if !strings.Contains(err.Error(), "waiting on D-1") {
		t.Fatalf("Run error = %q, want the ask step naming D-1", err)
	}
	if tasks, err := a.List(repo); err != nil || len(tasks) != 0 {
		t.Fatalf("tasks = %+v, %v; want none", tasks, err)
	}
	ds := decisionsOf(t, repo)
	if len(ds) != 1 || !ds[0].Open {
		t.Fatalf("decisions = %+v, want one open decision", ds)
	}
	for _, want := range []string{`quota: run "Build it":`, "claude/m1 5 percent left (ask line 10)", "launch it anyway?"} {
		if !strings.Contains(ds[0].Question, want) {
			t.Errorf("question = %q, want %q", ds[0].Question, want)
		}
	}
}

// TestContinueQuotaOKMarkedAnswer: a decision of the user whose words are not a
// yes continues the lane under its line when it carries the user's yes mark;
// without the mark the same words are refused, and a marked decision still
// cannot be used twice.
func TestContinueQuotaOKMarkedAnswer(t *testing.T) {
	// seed records D-1 as the continue's question answered by by, with the
	// user's yes mark when mark is true.
	seed := func(t *testing.T, answer, by string, mark bool) (*app.App, string, string) {
		t.Helper()
		testenv.TempDir(t)
		var stderr bytes.Buffer
		repo, id := quotaSeed(t, flow.TierOneShot)
		a, _ := quotaContinueOn(t, repo, "", "D-1", newQuotaRead(map[string]int{"pi/test/model": 5}, nil), &stderr)
		if _, err := a.AddDecision(repo, quotaContinueQuestion, answer, by, ""); err != nil {
			t.Fatalf("AddDecision: %v", err)
		}
		if mark {
			if err := openLedger(t, repo).SetSetting("quota-yes.D-1", "user"); err != nil {
				t.Fatal(err)
			}
		}
		return a, repo, id
	}

	t.Run("B with the mark", func(t *testing.T) {
		a, repo, id := seed(t, "B", "user", true)
		var out bytes.Buffer
		if err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, &out); err != nil {
			t.Fatalf("Continue: %v", err)
		}
		if want := "continue T-1: gate after the written checkpoint (1 of 3)\n"; out.String() != want {
			t.Fatalf("printed %q, want %q", out.String(), want)
		}
		if v, ok := settingOfRepo(t, repo, "quota-ok.D-1"); !ok || v != "T-1" {
			t.Errorf("quota-ok.D-1 = %q, %v; want %q", v, ok, "T-1")
		}
	})

	t.Run("B without the mark", func(t *testing.T) {
		a, repo, id := seed(t, "B", "user", false)
		err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, io.Discard)
		want := `continue: --quota-ok D-1 is not a yes: "B"; the continue starts only on the user's yes (D-391); if the user's words are a yes, mark them with anjir2 decision answer D-1 --by user --quota-yes`
		if err == nil || err.Error() != want {
			t.Fatalf("Continue error = %v, want %q", err, want)
		}
	})

	t.Run("marked but already used", func(t *testing.T) {
		a, repo, id := seed(t, "B", "user", true)
		if err := openLedger(t, repo).SetSetting("quota-ok.D-1", "T-7"); err != nil {
			t.Fatal(err)
		}
		err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, io.Discard)
		want := "continue: --quota-ok D-1 is already used by T-7; every continue under its ask line needs the user's own answer"
		if err == nil || err.Error() != want {
			t.Fatalf("Continue error = %v, want %q", err, want)
		}
	})
}
