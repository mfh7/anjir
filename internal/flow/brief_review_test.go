package flow

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/harness"
)

// briefReq is a one-shot request whose brief is reviewed on another model than
// the writer's.
func briefReq() Request {
	return Request{
		WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule,
		Title:           "Fix x",
		Prompt:          "fix x without a timeout",
		Harness:         "fake",
		Model:           "",
		ReviewerProfile: "You are Code Reviewer.",
		ReviewerSeat:    "code-reviewer",
		BriefReviewer:   Lane{Harness: "other", Model: "model-b"},
	}
}

// withWriterModel lets the fake writer harness take a model.
func withWriterModel(e *env) {
	e.deps.Harnesses["fake"] = harness.Harness{
		Name:       "fake",
		Cmd:        "fake-agent",
		ModelArgs:  []string{"--model", "{model}"},
		EffortArgs: []string{"--effort", "{effort}"},
		PromptArgs: []string{"--prompt", "{prompt}"},
	}
}

func TestBriefReviewOKStartsWriter(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, briefReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	wantEvents(t, e.led, id, "tier", "dispatch", "verdict", "dispatch", "report", "test", "merge")
	if e.herdr.panes != 2 {
		t.Fatalf("panes = %d, want the brief reviewer and the writer", e.herdr.panes)
	}
	if got := eventLines(t, e.led, id, "verdict"); len(got) != 1 || got[0] != "brief: OK" {
		t.Fatalf("verdict events = %q, want one brief: OK", got)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0].Role != briefSeat || runs[0].Harness != "other" || runs[0].Model != "model-b" || runs[1].Role != "code-writer" {
		t.Fatalf("runs = %+v, want the brief reviewer then the writer", runs)
	}
}

func TestBriefReviewBlockingStopsBeforeWriter(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), blockVerdict)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, briefReq())
	if err == nil {
		t.Fatal("Run: want an error for a blocking brief")
	}
	wantStatus(t, e.led, id, "stopped")
	if e.herdr.panes != 1 || e.herdr.runs != 1 {
		t.Fatalf("panes = %d, launches = %d; want only the brief reviewer", e.herdr.panes, e.herdr.runs)
	}
	if got := eventLines(t, e.led, id, "verdict"); len(got) != 1 || got[0] != "brief: blocking: parse drops the last byte" {
		t.Fatalf("verdict events = %q, want the blocking brief", got)
	}
	escalate := eventLines(t, e.led, id, "escalate")
	if len(escalate) != 1 || !strings.HasPrefix(escalate[0], briefGaps) {
		t.Fatalf("escalate = %q, want the reason %q", escalate, briefGaps)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing", e.git.landed)
	}
	closedPane(t, e.herdr, "pane-1")
}

func TestBriefFixedSkipsReview(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), blockVerdict)
	blocked, err := Run(context.Background(), e.deps, e.repo, e.project, briefReq())
	if err == nil {
		t.Fatal("first Run: want the blocking brief to stop the task")
	}
	wantStatus(t, e.led, blocked, "stopped")

	// The fixed brief skips the review: only the writer launches.
	e.herdr.panes, e.herdr.runs = 0, 0
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
	r := briefReq()
	r.BriefFixed = blocked
	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if e.herdr.panes != 1 || e.herdr.runs != 1 {
		t.Fatalf("panes = %d, launches = %d; want only the writer", e.herdr.panes, e.herdr.runs)
	}
	if got := eventLines(t, e.led, id, "verdict"); len(got) != 1 || got[0] != "brief: gaps of "+blocked+" answered" {
		t.Fatalf("verdict events = %q, want the answered brief", got)
	}
}

func TestBriefFixedAnswersOnce(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), blockVerdict)
	blocked, err := Run(context.Background(), e.deps, e.repo, e.project, briefReq())
	if err == nil {
		t.Fatal("first Run: want the blocking brief to stop the task")
	}

	e.herdr.panes, e.herdr.runs = 0, 0
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
	first := briefReq()
	first.BriefFixed = blocked
	if _, err := Run(context.Background(), e.deps, e.repo, e.project, first); err != nil {
		t.Fatalf("first answered run: %v", err)
	}

	// The claim makes the answer single-use: the second run stops before its
	// writer, even when the app's own check is skipped.
	e.herdr.panes, e.herdr.runs = 0, 0
	second := briefReq()
	second.BriefFixed = blocked
	secondID, err := Run(context.Background(), e.deps, e.repo, e.project, second)
	if err == nil {
		t.Fatal("second answered run: want a refusal")
	}
	if e.herdr.runs != 0 {
		t.Fatalf("launches = %d, want none for the refused answer", e.herdr.runs)
	}
	if got := eventLines(t, e.led, secondID, "escalate"); len(got) != 1 || !strings.Contains(got[0], "already answered") {
		t.Fatalf("escalate = %q, want the already-answered refusal", got)
	}
}

func TestBriefReviewUsesDifferentModel(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	withWriterModel(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
	r := briefReq()
	r.Model = "model-a"
	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("runs = %+v, want the brief reviewer and the writer", runs)
	}
	if runs[0].Role != briefSeat || runs[0].Model != "model-b" || runs[0].Model == runs[1].Model {
		t.Fatalf("brief run = %+v, writer = %+v; want the brief reviewer on another model", runs[0], runs[1])
	}
	if len(e.herdr.argvs) == 0 || !strings.Contains(strings.Join(e.herdr.argvs[0], " "), "model-b") {
		t.Fatalf("first launch = %v, want the brief reviewer's model", e.herdr.argvs)
	}
}

func TestBriefReviewSkippedWithoutReviewer(t *testing.T) {
	e := newEnv(t)
	var notice strings.Builder
	old := briefNotice
	briefNotice = func(line string) { notice.WriteString(line) }
	t.Cleanup(func() { briefNotice = old })
	e.herdr.onRun = e.workerReports("did the thing")
	r := briefReq()
	r.BriefReviewer = Lane{}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if got := notice.String(); !strings.Contains(got, briefSkipNotice) {
		t.Fatalf("notice = %q, want %q", got, briefSkipNotice)
	}
	wantEvents(t, e.led, id, "tier", "verdict", "dispatch", "report", "test", "merge")
	if got := eventLines(t, e.led, id, "verdict"); len(got) != 1 || got[0] != "brief: skipped, no reviewer on another model" {
		t.Fatalf("verdict events = %q, want the skipped brief", got)
	}
	if e.herdr.panes != 1 {
		t.Fatalf("panes = %d, want only the writer", e.herdr.panes)
	}
}

// recordSpecOrder logs each brief round and the spec phase of a spec run.
func recordSpecOrder(s *specRun) {
	wrap := s.e.herdr.onRun
	s.e.herdr.onRun = func(dir string, argv []string) {
		prompt := argv[len(argv)-1]
		if m := reportID.FindStringSubmatch(prompt); m != nil && strings.Contains(prompt, briefAsk) {
			s.order = append(s.order, "brief:"+m[1])
		} else if strings.Contains(prompt, "you are the spec-writer") {
			s.order = append(s.order, "spec")
		}
		wrap(dir, argv)
	}
}

func TestSpecChildBriefReviewed(t *testing.T) {
	s := newSpecRun(t, "# spec", twoTickets)
	recordSpecOrder(s)
	r := specReq()
	r.BriefReviewer = r.Reviewer

	if _, err := Run(context.Background(), s.e.deps, s.e.repo, s.e.project, r); err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := []string{"brief:T-1", "spec", "brief:T-2", "launch T-2", "land", "brief:T-3", "launch T-3", "land"}
	if strings.Join(s.order, ",") != strings.Join(want, ",") {
		t.Fatalf("launch order = %v, want %v", s.order, want)
	}
	if s.reviewer != 3 {
		t.Fatalf("reviewer launches = %d, want one brief per task and child", s.reviewer)
	}
}

func TestSpecChildBriefBlockingStopsParent(t *testing.T) {
	s := newSpecRun(t, "# spec", twoTickets)
	recordSpecOrder(s)
	s.verdict = func(n int) string {
		if n == 2 { // the second reviewer launch is child a's brief
			return blockVerdict
		}
		return okVerdict
	}
	r := specReq()
	r.BriefReviewer = r.Reviewer

	id, err := Run(context.Background(), s.e.deps, s.e.repo, s.e.project, r)
	if err == nil {
		t.Fatal("Run: want an error when a child's brief is blocking")
	}
	wantStatus(t, s.e.led, id, "stopped")
	for _, entry := range s.order {
		if entry == "launch T-2" {
			t.Fatalf("child a's writer started: order = %v", s.order)
		}
	}
	if want := []string{"brief:T-1", "spec", "brief:T-2"}; strings.Join(s.order, ",") != strings.Join(want, ",") {
		t.Fatalf("order = %v, want %v", s.order, want)
	}
	if got := eventLines(t, s.e.led, id, "escalate"); len(got) != 1 || !strings.Contains(got[0], briefGaps) {
		t.Fatalf("parent escalate = %q, want %q", got, briefGaps)
	}
}

func TestResumeRefusesBriefReviewRun(t *testing.T) {
	e := newEnv(t)
	id, err := e.led.NewTask("Brief review", TierOneShot, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.led.SetStatus(id, "review"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.led.StartRun(id, briefSeat, "other", "model-b", "pane-1", ""); err != nil {
		t.Fatal(err)
	}
	task, err := e.led.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	plan := PlanResume(PlanInput{
		Task:         task,
		Runs:         runs,
		ClientPID:    100,
		ClientAlive:  func(int) bool { return false },
		PaneState:    func(string) (PaneStatus, error) { return PaneStatus{Exists: true, HasAgent: true}, nil },
		WriterSeat:   "code-writer",
		ReviewerSeat: "code-reviewer",
		Reports:      func(string, string, time.Time) bool { return false },
	})
	if plan.Stage != StageNone {
		t.Fatalf("stage = %v, want none for a brief review run", plan.Stage)
	}
	if !strings.Contains(plan.Reason, briefSeat) {
		t.Fatalf("reason = %q, want it to name the brief reviewer run", plan.Reason)
	}
}

// TestBriefPromptAcceptsAnOldLaunchPath: an old path in a Launch line is no gap (GitHub #72).
func TestBriefPromptAcceptsAnOldLaunchPath(t *testing.T) {
	const want = "a path to a brief file in its Launch section that names another or an earlier copy is not a gap."
	const marker = "the brief under review"
	got := briefPromptWithRules("", "", "", marker, agentPrompt{exe: "anjir2", id: "T-1", dir: t.TempDir()}, nil)
	rule, brief := strings.Index(got, want), strings.Index(got, marker)
	if strings.Count(got, want) != 1 || brief < 0 || rule < brief {
		t.Fatalf("the brief prompt names the Launch path rule at %d, want it once and after the brief (%d):\n%s", rule, brief, got)
	}
}
