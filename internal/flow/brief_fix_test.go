package flow

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/report"
)

// briefFixPromptMarker is a phrase only the brief corrector's prompt carries,
// so a test can tell the corrector from the reviewer and the writer.
const briefFixPromptMarker = "the brief review blocked this brief"

// briefFixReq is briefReq with a corrector lane and the brief-writer seat's
// texts.
func briefFixReq() Request {
	r := briefReq()
	r.BriefFixers = []Lane{{Harness: "other", Model: "model-fix", Effort: "low", Actor: "fixer"}}
	r.BriefFixProfile = "You are Brief Writer."
	r.BriefFixTextRule = "fix the brief and keep it short"
	r.BriefFixUserRules = "U-1: keep the brief in English"
	return r
}

// isBriefFixPrompt reports whether p is the brief corrector's prompt.
func isBriefFixPrompt(p string) bool {
	return strings.Contains(p, briefFixPromptMarker)
}

// promptTaskID is the task id named in a launch prompt's report command.
func promptTaskID(t *testing.T, prompt string) string {
	t.Helper()
	m := reportID.FindStringSubmatch(prompt)
	if m == nil {
		t.Fatalf("prompt has no report command for a task id: %q", prompt)
	}
	return m[1]
}

// writeDraft writes the corrected brief of the task named in prompt.
func writeDraft(t *testing.T, e env, prompt, text string) {
	t.Helper()
	id := promptTaskID(t, prompt)
	if err := os.WriteFile(scratchBriefPath(e, id, briefCorrectedFile), []byte(text), 0o600); err != nil {
		t.Fatalf("write draft: %v", err)
	}
}

// writeReport files a report of role under the task named in prompt.
func writeReport(t *testing.T, e env, prompt, role, text string) {
	t.Helper()
	id := promptTaskID(t, prompt)
	if err := report.Write(e.reportDir, id, role, text); err != nil {
		t.Fatalf("write report: %v", err)
	}
}

// briefFixRoute routes launches of a task with a brief correction: reviewer
// calls answer verdicts in order (the last repeats), the corrector calls
// corrector, and any other launch is the code writer.
func briefFixRoute(t *testing.T, e env, verdicts []string, corrector func(*testing.T, env, string)) func(string, []string) {
	n := 0
	return func(dir string, argv []string) {
		prompt := launchPrompt(argv)
		switch {
		case strings.Contains(prompt, reviewerMarker):
			i := n
			if i >= len(verdicts) {
				i = len(verdicts) - 1
			}
			n++
			writeReport(t, e, prompt, "reviewer", verdicts[i])
		case isBriefFixPrompt(prompt):
			if corrector != nil {
				corrector(t, e, prompt)
			}
		default:
			e.workerReports("did the thing")(dir, argv)
		}
	}
}

func TestBriefFixOKStartsWriter(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	r := briefFixReq()
	r.Prompt = "fix x without a timeout\n"
	alt := Lane{Harness: "other", Model: "model-alt", Effort: "low"}
	r.BriefAlts = []Lane{alt}
	draft := "fix x without a timeout\nadd a test for the timeout\n\n"
	e.herdr.onRun = briefFixRoute(t, e, []string{blockVerdict, okVerdict}, func(t *testing.T, e env, prompt string) {
		writeDraft(t, e, prompt, draft)
		writeReport(t, e, prompt, "", "wrote the corrected brief")
	})

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.herdr.argvs) != 4 {
		t.Fatalf("launches = %d, want the brief reviewer, the corrector, the check and the writer", len(e.herdr.argvs))
	}
	for i, want := range []string{reviewerMarker, briefFixPromptMarker, reviewerMarker, "fix x without a timeout\nadd a test for the timeout"} {
		if got := launchPrompt(e.herdr.argvs[i]); !strings.Contains(got, want) {
			t.Fatalf("launch %d lacks %q:\n%s", i+1, want, got)
		}
	}
	corrected := strings.TrimRight(draft, "\n")
	old := strings.TrimRight(r.Prompt, "\n")
	stored := storedRequest(t, e, id)
	if stored.Prompt != corrected {
		t.Fatalf("stored Prompt = %q, want %q", stored.Prompt, corrected)
	}
	if stored.BriefOriginal != r.Prompt {
		t.Fatalf("stored BriefOriginal = %q, want %q", stored.BriefOriginal, r.Prompt)
	}
	if stored.BriefFindings != blockVerdict {
		t.Fatalf("stored BriefFindings = %q, want the blocking verdict", stored.BriefFindings)
	}
	if stored.BriefCorrector != r.BriefFixers[0] {
		t.Fatalf("stored BriefCorrector = %+v, want %+v", stored.BriefCorrector, r.BriefFixers[0])
	}
	if stored.BriefReviewer != r.BriefReviewer {
		t.Fatalf("stored BriefReviewer = %+v, want %+v", stored.BriefReviewer, r.BriefReviewer)
	}
	if want := []Lane{r.BriefReviewer, alt}; !slices.Equal(stored.BriefAlts, want) {
		t.Fatalf("stored BriefAlts = %+v, want %+v", stored.BriefAlts, want)
	}
	dispatches := eventLines(t, e.led, id, "dispatch")
	wantFixer := "brief-writer other/model-fix pane pane-2"
	newSum := fmt.Sprintf("%x", sha256.Sum256([]byte(corrected)))
	oldSum := fmt.Sprintf("%x", sha256.Sum256([]byte(old)))
	wantCorrected := fmt.Sprintf("brief corrected: sha256 %s, was %s", newSum, oldSum)
	if !slices.Contains(dispatches, wantFixer) {
		t.Fatalf("dispatch events = %q, want %q", dispatches, wantFixer)
	}
	if !slices.Contains(dispatches, wantCorrected) {
		t.Fatalf("dispatch events = %q, want %q", dispatches, wantCorrected)
	}
	reports := eventLines(t, e.led, id, "report")
	if len(reports) != 1 || reports[0] != "did the thing" {
		t.Fatalf("report events = %q, want only the code writer's", reports)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 4 || runs[1].Role != briefWriterSeat || runs[1].Status != "done" || runs[1].Actor.String != "fixer" || runs[1].Harness != "other" || runs[1].Model != "model-fix" {
		t.Fatalf("runs = %+v, want the brief-writer run done on other/model-fix with actor fixer", runs)
	}
	closedPane(t, e.herdr, "pane-2")
}

func TestBriefFixSecondBlockStops(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	r := briefFixReq()
	r.Prompt = "fix x without a timeout"
	draft := "fix x without a timeout\nwith a clearer detail"
	e.herdr.onRun = briefFixRoute(t, e, []string{blockVerdict, blockVerdict}, func(t *testing.T, e env, prompt string) {
		writeDraft(t, e, prompt, draft)
		writeReport(t, e, prompt, "", "wrote the corrected brief")
	})

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err == nil {
		t.Fatal("Run succeeded; want the second blocking check to stop the task")
	}
	wantStatus(t, e.led, id, "stopped")
	escalate := eventLines(t, e.led, id, "escalate")
	correctedPath := scratchBriefPath(e, id, briefCorrectedFile)
	if len(escalate) != 1 || !strings.HasPrefix(escalate[0], briefGaps) || !strings.Contains(escalate[0], correctedPath) {
		t.Fatalf("escalate = %q, want a %q reason naming %s", escalate, briefGaps, correctedPath)
	}
	if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != causeBrief {
		t.Fatalf("cause = %q, want %q", got, causeBrief)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	correctors := 0
	for _, run := range runs {
		if run.Role == briefWriterSeat {
			correctors++
		}
		if run.Role == "code-writer" {
			t.Fatalf("runs = %+v, want no code-writer run", runs)
		}
	}
	if correctors != 1 {
		t.Fatalf("brief-writer runs = %d, want exactly one", correctors)
	}
	if len(e.herdr.argvs) != 3 {
		t.Fatalf("launches = %d, want the brief reviewer, the corrector and the second check", len(e.herdr.argvs))
	}
}

func TestBriefFixSkipped(t *testing.T) {
	cases := []struct {
		name       string
		build      func(*testing.T) (env, Request)
		wantNotice bool
	}{
		{
			name: "no fixers",
			build: func(t *testing.T) (env, Request) {
				e := newEnv(t)
				withOther(&e)
				r := briefFixReq()
				r.BriefFixers = nil
				return e, r
			},
		},
		{
			name: "every fixer on the reviewer's model",
			build: func(t *testing.T) (env, Request) {
				e := newEnv(t)
				withOther(&e)
				r := briefFixReq()
				r.BriefFixers = []Lane{{Harness: "other", Model: r.BriefReviewer.Model}}
				return e, r
			},
			wantNotice: true,
		},
		{
			name: "brief only",
			build: func(t *testing.T) (env, Request) {
				e := newEnv(t)
				withOther(&e)
				r := briefFixReq()
				r.BriefOnly = true
				return e, r
			},
		},
		{
			name: "merge request",
			build: func(t *testing.T) (env, Request) {
				e := newEnv(t)
				withOther(&e)
				r := briefFixReq()
				r.MergeSHA = mergeSHA1
				return e, r
			},
		},
		{
			name: "spec tier",
			build: func(t *testing.T) (env, Request) {
				e := newEnv(t)
				withOther(&e)
				r := specReq()
				r.BriefReviewer = Lane{Harness: "other", Model: "model-b"}
				r.BriefFixers = briefFixReq().BriefFixers
				return e, r
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var notice strings.Builder
			old := briefNotice
			briefNotice = func(line string) { notice.WriteString(line + "\n") }
			t.Cleanup(func() { briefNotice = old })
			e, r := tc.build(t)
			e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), blockVerdict)

			id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
			if err == nil {
				t.Fatal("Run succeeded; want the plain brief gaps stop")
			}
			wantStatus(t, e.led, id, "stopped")
			if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != causeBrief {
				t.Fatalf("cause = %q, want %q", got, causeBrief)
			}
			escalate := eventLines(t, e.led, id, "escalate")
			want := briefGaps + "; worktree kept at " + filepath.Join(e.project.WorktreesDir, id)
			if len(escalate) != 1 || escalate[0] != want {
				t.Fatalf("escalate = %q, want %q", escalate, want)
			}
			if got := eventLines(t, e.led, id, "verdict"); len(got) != 1 || got[0] != "brief: blocking: parse drops the last byte" {
				t.Fatalf("verdict events = %q, want the one blocking brief verdict", got)
			}
			if e.herdr.panes != 1 || e.herdr.runs != 1 {
				t.Fatalf("panes = %d, launches = %d; want only the brief reviewer", e.herdr.panes, e.herdr.runs)
			}
			runs, err := e.led.Runs(id)
			if err != nil {
				t.Fatal(err)
			}
			if len(runs) != 1 || runs[0].Role != briefSeat {
				t.Fatalf("runs = %+v, want only the brief reviewer", runs)
			}
			for _, line := range eventLines(t, e.led, id, "dispatch") {
				if strings.HasPrefix(line, "brief-writer ") || strings.HasPrefix(line, "brief corrected: ") {
					t.Fatalf("dispatch events include %q, want no correction", line)
				}
			}
			gotNotice := notice.String()
			if tc.wantNotice {
				if strings.Count(gotNotice, "\n") != 1 || !strings.Contains(gotNotice, "brief correction skipped") {
					t.Fatalf("notice = %q, want one skip notice line", gotNotice)
				}
			} else if gotNotice != "" {
				t.Fatalf("notice = %q, want none", gotNotice)
			}
		})
	}
}

func TestBriefFixUsesLaneThatReviewed(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}, first: blockVerdict}
	e := blockEnv(t, bl)
	r := briefFixReq()
	r.BriefReviewer = laneA
	r.BriefAlts = []Lane{laneB}
	r.BriefFixers = []Lane{laneB, laneC}
	r.BriefFixProfile = ""
	r.BriefFixTextRule = ""
	r.BriefFixUserRules = ""
	draft := "fix x without a timeout\ncorrected by gamma"
	base := e.herdr.onRun
	e.herdr.onRun = func(dir string, argv []string) {
		prompt := launchPrompt(argv)
		if isBriefFixPrompt(prompt) {
			writeDraft(t, e, prompt, draft)
			writeReport(t, e, prompt, "", "wrote the corrected brief")
			bl.first = okVerdict
			return
		}
		base(dir, argv)
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "beta/m-b", "beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("reviewer launches = %v, want %v", bl.launched, want)
	}
	var fixLaunch []string
	for _, argv := range e.herdr.argvs {
		if isBriefFixPrompt(launchPrompt(argv)) {
			fixLaunch = argv
		}
	}
	if len(fixLaunch) == 0 || !hasPair(fixLaunch, "--model", "m-c") {
		t.Fatalf("corrector launch = %v, want the gamma/m-c lane", fixLaunch)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	var correctors int
	for _, run := range runs {
		if run.Role == briefWriterSeat {
			correctors++
			if run.Harness != "gamma" || run.Model != "m-c" {
				t.Fatalf("brief-writer run = %+v, want gamma/m-c", run)
			}
		}
	}
	if correctors != 1 {
		t.Fatalf("brief-writer runs = %d, want one", correctors)
	}
	stored := storedRequest(t, e, id)
	if stored.BriefReviewer != laneB {
		t.Fatalf("stored BriefReviewer = %+v, want laneB", stored.BriefReviewer)
	}
	if stored.BriefCorrector != laneC {
		t.Fatalf("stored BriefCorrector = %+v, want laneC", stored.BriefCorrector)
	}
	if want := []Lane{laneA}; !slices.Equal(stored.BriefAlts, want) {
		t.Fatalf("stored BriefAlts = %+v, want %+v", stored.BriefAlts, want)
	}
}

func TestBriefFixDropsLateReport(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	r := briefFixReq()
	r.Prompt = "fix x without a timeout"
	draft := "fix x without a timeout\nwith a test"
	reviews := 0
	e.herdr.onRun = func(dir string, argv []string) {
		prompt := launchPrompt(argv)
		switch {
		case strings.Contains(prompt, reviewerMarker):
			text := blockVerdict
			if reviews > 0 {
				text = okVerdict
			}
			reviews++
			writeReport(t, e, prompt, "reviewer", text)
		case isBriefFixPrompt(prompt):
			writeDraft(t, e, prompt, draft)
			writeReport(t, e, prompt, "", "late report one")
			writeReport(t, e, prompt, "", "late report two")
		default:
			writeReport(t, e, prompt, "", "the writer's own report")
		}
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	reports := eventLines(t, e.led, id, "report")
	if len(reports) != 1 || reports[0] != "the writer's own report" {
		t.Fatalf("report events = %q, want only the writer's own report", reports)
	}
	if n := pendingReports(t, e.reportDir, id); n != 0 {
		t.Fatalf("pending reports = %d, want none left after the corrector's late report was dropped", n)
	}
	if got := storedRequest(t, e, id).Prompt; got != draft {
		t.Fatalf("stored Prompt = %q, want %q", got, draft)
	}
}

func TestBriefFixContinueChecksOnly(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.deps.APIBackoff = time.Nanosecond
	e.deps.StallAfter = 20 * time.Millisecond
	blockSecond := false
	e.deps.ReviewerAPIError = func(harness, dir string, since time.Time) (APIRecord, bool, error) {
		if blockSecond {
			return APIRecord{ID: "b", Status: 429, Code: "usage_limit_reached"}, true, nil
		}
		return APIRecord{}, false, nil
	}
	r := briefFixReq()
	r.Prompt = "fix x without a timeout"
	draft := "fix x without a timeout\nwith a test"
	e.herdr.onRun = func(dir string, argv []string) {
		prompt := launchPrompt(argv)
		switch {
		case strings.Contains(prompt, reviewerMarker):
			if blockSecond {
				return
			}
			writeReport(t, e, prompt, "reviewer", blockVerdict)
		case isBriefFixPrompt(prompt):
			writeDraft(t, e, prompt, draft)
			writeReport(t, e, prompt, "", "wrote the corrected brief")
			blockSecond = true
		default:
			t.Errorf("unexpected launch before the continue: %s", prompt)
		}
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err == nil {
		t.Fatal("Run succeeded; want the second check to stop outside")
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != causeOutside {
		t.Fatalf("cause = %q, want %q", got, causeOutside)
	}
	stored := storedRequest(t, e, id)
	if stored.BriefOriginal != r.Prompt || stored.Prompt != draft {
		t.Fatalf("stored corrected fields = %q / %q, want a corrected brief", stored.BriefOriginal, stored.Prompt)
	}

	blockSecond = false
	// The provider block of the second check has expired when the continue runs.
	e.deps.Now = func() time.Time { return time.Now().Add(laneBlockTTL + time.Hour) }
	var contPrompts []string
	e.herdr.onRun = func(dir string, argv []string) {
		prompt := launchPrompt(argv)
		contPrompts = append(contPrompts, prompt)
		switch {
		case strings.Contains(prompt, reviewerMarker):
			writeReport(t, e, prompt, "reviewer", okVerdict)
		case isBriefFixPrompt(prompt):
			t.Fatalf("continue launched a second correction: %s", prompt)
		default:
			e.workerReports("did the thing")(dir, argv)
		}
	}
	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if len(contPrompts) != 2 {
		t.Fatalf("continue launches = %d, want the check and the writer", len(contPrompts))
	}
	if !strings.Contains(contPrompts[0], reviewerMarker) || !strings.Contains(contPrompts[0], draft) || !strings.Contains(contPrompts[0], "this brief was corrected once after a blocking review") {
		t.Fatalf("continue brief prompt lacks the corrected check:\n%s", contPrompts[0])
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	correctors := 0
	for _, run := range runs {
		if run.Role == briefWriterSeat {
			correctors++
		}
	}
	if correctors != 1 {
		t.Fatalf("brief-writer runs = %d, want only the first correction", correctors)
	}
}

func TestBriefFixPrompt(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.project.RequiredTests = requiredProject()
	r := briefFixReq()
	r.BriefFixProfile = "You are the Brief Writer seat."
	r.BriefFixTextRule = "CUSTOM BRIEF TEXT RULE"
	r.BriefFixUserRules = "U-77: custom user rule for the brief fixer"
	r.Prompt = "fix x first line\nrest of brief"
	r.Scope = []string{"internal/a.go", "internal/b.go"}
	r.RequiredTests = []string{"TestAlpha", "TestBeta"}
	r.TestCmd = "go test ./internal/custom"
	e.deps.TestRunner = requiredResult(r.TestCmd, "--- PASS: TestAlpha (0.00s)\n--- PASS: TestBeta (0.00s)\n", nil)
	draft := "fix x first line\nrest of brief corrected\n"
	var fixPrompt string
	e.herdr.onRun = briefFixRoute(t, e, []string{blockVerdict, okVerdict}, func(t *testing.T, e env, prompt string) {
		fixPrompt = prompt
		writeDraft(t, e, prompt, draft)
		writeReport(t, e, prompt, "", "wrote the corrected brief")
	})

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if fixPrompt == "" {
		t.Fatal("the corrector did not launch")
	}
	if !strings.HasPrefix(fixPrompt, r.BriefFixProfile+"\n\n") {
		t.Fatalf("corrector prompt does not open with the profile:\n%s", fixPrompt)
	}
	for _, want := range []string{
		r.BriefFixTextRule,
		scratchBriefPath(e, id, briefBeforeFile),
		scratchBriefPath(e, id, briefFindingsFile),
		scratchBriefPath(e, id, briefCorrectedFile),
		"write that file and no other; change nothing in the worktree and commit nothing",
		"fix x first line",
		"internal/a.go",
		"internal/b.go",
		"TestAlpha",
		"TestBeta",
		r.TestCmd,
		"one-shot",
		"User rules (they win over this prompt where they apply):",
		r.BriefFixUserRules,
	} {
		if !strings.Contains(fixPrompt, want) {
			t.Errorf("corrector prompt lacks %q:\n%s", want, fixPrompt)
		}
	}
	if strings.Contains(fixPrompt, reviewerMarker) {
		t.Fatalf("corrector prompt contains %q:\n%s", reviewerMarker, fixPrompt)
	}
}
