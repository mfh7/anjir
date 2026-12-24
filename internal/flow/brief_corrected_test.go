package flow

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// correctedReq is briefReq with a corrected brief stored beside the brief's
// text before the correction, its findings and the lane that wrote it.
func correctedReq() Request {
	r := briefReq()
	r.Prompt = "fix x without a timeout; the correction sets the timeout to 30s"
	r.BriefOriginal = "fix x without a timeout"
	r.BriefFindings = "the brief never says what the timeout is"
	r.BriefCorrector = Lane{Harness: "other", Model: "model-corr"}
	return r
}

// scratchBriefPath is the path of name in the scratch folder of task id.
func scratchBriefPath(e env, id, name string) string {
	return filepath.Join(wantScratchDir(e, id), name)
}

// launchPrompt is the prompt argument of a launch argv: the last argument.
func launchPrompt(argv []string) string {
	return argv[len(argv)-1]
}

func TestBriefPromptUnchangedWithoutCorrection(t *testing.T) {
	t.Run("prompt and events", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
		r := briefReq()

		id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		wantEvents(t, e.led, id, "tier", "dispatch", "verdict", "dispatch", "report", "test", "merge")
		if len(e.herdr.argvs) == 0 {
			t.Fatal("no launch was recorded")
		}
		got := launchPrompt(e.herdr.argvs[0])
		wtDir := filepath.Join(e.project.WorktreesDir, id)
		want := briefPromptWithRules(r.ReviewerProfile, r.ReviewerTextRule, r.ReviewerUserRules, r.Prompt, e.deps.agentPrompt(id, wtDir), r.Scope)
		if got != want {
			t.Fatalf("brief prompt changed without a correction:\ngot:\n%s\nwant:\n%s", got, want)
		}
	})
	t.Run("block reason", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), blockVerdict)

		id, err := Run(context.Background(), e.deps, e.repo, e.project, briefReq())
		if err == nil {
			t.Fatal("Run: want an error for a blocking brief")
		}
		wantStatus(t, e.led, id, "stopped")
		escalate := eventLines(t, e.led, id, "escalate")
		want := briefGaps + "; worktree kept at " + filepath.Join(e.project.WorktreesDir, id)
		if len(escalate) != 1 || escalate[0] != want {
			t.Fatalf("escalate = %q, want %q", escalate, want)
		}
		if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != causeBrief {
			t.Fatalf("cause = %q, want %q", got, causeBrief)
		}
		if got := eventLines(t, e.led, id, "verdict"); len(got) != 1 || got[0] != "brief: blocking: parse drops the last byte" {
			t.Fatalf("verdict events = %q, want the blocking brief", got)
		}
		if e.herdr.panes != 1 || e.herdr.runs != 1 {
			t.Fatalf("panes = %d, launches = %d; want only the brief reviewer", e.herdr.panes, e.herdr.runs)
		}
	})
}

func TestCorrectedBriefOKStartsWriter(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	reviewPrompt := ""
	files := map[string]string{}
	route := routeRuns(e, e.workerReports("did the thing"), okVerdict)
	e.herdr.onRun = func(dir string, argv []string) {
		prompt := launchPrompt(argv)
		if strings.Contains(prompt, reviewerMarker) {
			reviewPrompt = prompt
			if m := reportID.FindStringSubmatch(prompt); m != nil {
				for _, name := range []string{briefBeforeFile, briefFindingsFile, briefCorrectedFile} {
					data, err := os.ReadFile(scratchBriefPath(e, m[1], name))
					if err != nil {
						t.Errorf("read %s: %v", name, err)
						continue
					}
					files[name] = string(data)
				}
			}
		}
		route(dir, argv)
	}
	r := correctedReq()

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if files[briefBeforeFile] != r.BriefOriginal || files[briefFindingsFile] != r.BriefFindings || files[briefCorrectedFile] != r.Prompt {
		t.Fatalf("scratch brief files = %+v, want the original, findings and corrected text", files)
	}
	for _, path := range []string{
		scratchBriefPath(e, id, briefBeforeFile),
		scratchBriefPath(e, id, briefFindingsFile),
	} {
		if !strings.Contains(reviewPrompt, path) {
			t.Errorf("brief prompt lacks scratch path %q:\n%s", path, reviewPrompt)
		}
	}
	if !strings.Contains(reviewPrompt, "this brief was corrected once after a blocking review") {
		t.Errorf("brief prompt lacks the corrected-brief rule:\n%s", reviewPrompt)
	}
	var writerPrompt string
	for _, argv := range e.herdr.argvs {
		if !strings.Contains(launchPrompt(argv), reviewerMarker) {
			writerPrompt = launchPrompt(argv)
		}
	}
	if !strings.Contains(writerPrompt, r.Prompt) {
		t.Fatalf("writer prompt lacks the corrected brief:\n%s", writerPrompt)
	}
	got, ok, err := e.led.Setting(BriefPassedKey(r.Prompt, r.Scope))
	if err != nil || !ok || got != id {
		t.Fatalf("passed setting = %q, %v, %v; want %s", got, ok, err, id)
	}
}

func TestCorrectedBriefBlockStops(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), blockVerdict)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, correctedReq())
	if err == nil {
		t.Fatal("Run: want an error for a blocking corrected brief")
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != causeBrief {
		t.Fatalf("cause = %q, want %q", got, causeBrief)
	}
	escalate := eventLines(t, e.led, id, "escalate")
	correctedPath := scratchBriefPath(e, id, briefCorrectedFile)
	if len(escalate) != 1 || !strings.HasPrefix(escalate[0], briefGaps) || !strings.Contains(escalate[0], correctedPath) {
		t.Fatalf("escalate = %q, want a %q reason that names %s", escalate, briefGaps, correctedPath)
	}
	if runs, err := e.led.Runs(id); err != nil || len(runs) != 1 || runs[0].Role != briefSeat {
		t.Fatalf("runs = %+v (%v), want only the brief reviewer", runs, err)
	}
	if e.herdr.panes != 1 || e.herdr.runs != 1 {
		t.Fatalf("panes = %d, launches = %d; want only the brief reviewer", e.herdr.panes, e.herdr.runs)
	}
}

func TestCorrectedBriefLeavesCorrectorModel(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
	r := correctedReq()
	r.BriefReviewer = Lane{Harness: "other", Model: "model-corr"}
	r.BriefAlts = []Lane{
		{Harness: "other", Model: "model-corr"},
		{Harness: "other", Model: "model-ok"},
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if runs, err := e.led.Runs(id); err != nil || len(runs) != 2 || runs[0].Role != briefSeat || runs[0].Model != "model-ok" {
		t.Fatalf("runs = %+v (%v), want the brief reviewer on model-ok then the writer", runs, err)
	}
	for i, argv := range e.herdr.argvs {
		if hasPair(argv, "--model", "model-corr") {
			t.Fatalf("launch %d ran on the corrector's model: %v", i, argv)
		}
	}
	if len(e.herdr.argvs) == 0 || !hasPair(e.herdr.argvs[0], "--model", "model-ok") {
		t.Fatalf("first launch = %v, want the alternative model-ok", e.herdr.argvs)
	}
}

func TestCorrectedBriefNoOtherModelStops(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*Request)
	}{
		{
			name: "all lanes on the corrector model",
			mutate: func(r *Request) {
				r.BriefReviewer = Lane{Harness: "other", Model: "model-corr"}
				r.BriefAlts = []Lane{{Harness: "other", Model: "model-corr"}}
			},
		},
		{
			name: "empty reviewer and empty seat",
			mutate: func(r *Request) {
				r.BriefReviewer = Lane{}
				r.ReviewerSeat = ""
				r.BriefAlts = nil
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			withOther(&e)
			e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
			r := correctedReq()
			tc.mutate(&r)

			id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
			if err == nil {
				t.Fatal("Run succeeded; want an outside stop with no lane on another model")
			}
			wantStatus(t, e.led, id, "stopped")
			if e.herdr.panes != 0 || e.herdr.runs != 0 {
				t.Fatalf("panes = %d, launches = %d; want none", e.herdr.panes, e.herdr.runs)
			}
			if runs, err := e.led.Runs(id); err != nil || len(runs) != 0 {
				t.Fatalf("runs = %+v (%v), want none", runs, err)
			}
			if got := eventLines(t, e.led, id, "verdict"); len(got) != 0 {
				t.Fatalf("verdict events = %q, want none", got)
			}
			if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != causeOutside {
				t.Fatalf("cause = %q, want %q", got, causeOutside)
			}
			escalate := eventLines(t, e.led, id, "escalate")
			if len(escalate) != 1 || !strings.Contains(escalate[0], r.BriefCorrector.Model) {
				t.Fatalf("escalate = %q, want the corrector's model %q named", escalate, r.BriefCorrector.Model)
			}
		})
	}
}

func TestCorrectedBriefProviderBlock(t *testing.T) {
	t.Run("next allowed alternative", func(t *testing.T) {
		bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
		e := blockEnv(t, bl)
		r := correctedReq()
		r.BriefCorrector = laneC
		r.BriefReviewer = laneA
		r.BriefAlts = []Lane{laneC, laneB}

		id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if want := []string{"alpha/m-a", "beta/m-b"}; !slices.Equal(bl.launched, want) {
			t.Fatalf("launched = %v, want %v and never the corrector's lane", bl.launched, want)
		}
	})
	t.Run("none left", func(t *testing.T) {
		bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
		e := blockEnv(t, bl)
		r := correctedReq()
		r.BriefCorrector = laneC
		r.BriefReviewer = laneA
		r.BriefAlts = []Lane{laneC}

		id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
		if err == nil {
			t.Fatal("Run succeeded; want an outside stop once no allowed lane is left")
		}
		wantStatus(t, e.led, id, "stopped")
		if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != causeOutside {
			t.Fatalf("cause = %q, want %q", got, causeOutside)
		}
		if want := []string{"alpha/m-a"}; !slices.Equal(bl.launched, want) {
			t.Fatalf("launched = %v, want only %v", bl.launched, want)
		}
		if e.herdr.panes != 1 || e.herdr.runs != 1 {
			t.Fatalf("panes = %d, launches = %d; want only the blocked brief reviewer", e.herdr.panes, e.herdr.runs)
		}
	})
}

func TestCorrectedBriefScratchFileFails(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
	// Create makes the folder before the brief round, so make the write of the
	// corrected brief itself fail with a folder of that name already there.
	dir := wantScratchDir(e, "T-1")
	if err := os.MkdirAll(filepath.Join(dir, briefCorrectedFile), 0o755); err != nil {
		t.Fatalf("make %s folder: %v", briefCorrectedFile, err)
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, correctedReq())
	if err == nil {
		t.Fatal("Run succeeded; want an outside stop when the scratch write fails")
	}
	wantStatus(t, e.led, id, "stopped")
	if e.herdr.panes != 0 || e.herdr.runs != 0 {
		t.Fatalf("panes = %d, launches = %d; want no pane opened", e.herdr.panes, e.herdr.runs)
	}
	if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != causeOutside {
		t.Fatalf("cause = %q, want %q", got, causeOutside)
	}
	if got := eventLines(t, e.led, id, "verdict"); len(got) != 0 {
		t.Fatalf("verdict events = %q, want none", got)
	}
}
