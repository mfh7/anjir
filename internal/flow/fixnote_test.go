package flow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/report"
)

// advanceClock is a fake clock: every read returns the current time and then
// moves it on by step, so a hold ends without a real sleep. onCall runs on the
// n-th read, 1-based.
type advanceClock struct {
	now    time.Time
	step   time.Duration
	onCall func(n int)
	calls  int
}

func (c *advanceClock) Now() time.Time {
	c.calls++
	if c.onCall != nil {
		c.onCall(c.calls)
	}
	now := c.now
	c.now = c.now.Add(c.step)
	return now
}

// noteOnClose files a note when the fake herdr closes its first pane: the
// reviewer's pane closes after the verdict event and before the fix starts.
type noteOnClose struct {
	*fakeHerdr
	once    *bool
	onClose func()
}

func (h *noteOnClose) ClosePane(ctx context.Context, pane string) error {
	if !*h.once {
		*h.once = true
		h.onClose()
	}
	return h.fakeHerdr.ClosePane(ctx, pane)
}

// newNoteTask creates a task in the env's ledger.
func newNoteTask(t *testing.T, e env) string {
	t.Helper()
	id, err := e.led.NewTask("Fix x", TierReviewed, "t/1-fix-x")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	return id
}

// noteStep is the reviewStep a fix round reads its note from.
func noteStep(e env, id string) reviewStep {
	return reviewStep{id: id, note: func(kind, line string) error { return e.led.AddEvent(id, kind, line) }}
}

// fixHoldStep is noteStep with the ticket's fix hold on.
func fixHoldStep(e env, id string) reviewStep {
	s := noteStep(e, id)
	s.req.FixHold = true
	return s
}

// notifyLog records the lines ArchitectNotify sends; onNotify runs at each send.
type notifyLog struct {
	err      error
	lines    []string
	onNotify func()
}

func (n *notifyLog) notify(_ context.Context, line string) error {
	n.lines = append(n.lines, line)
	if n.onNotify != nil {
		n.onNotify()
	}
	return n.err
}

// blockingVerdict records a blocking verdict as the note boundary.
func blockingVerdict(t *testing.T, e env, id string) {
	t.Helper()
	if err := e.led.AddEvent(id, "verdict", "VERDICT: blocking: x"); err != nil {
		t.Fatal(err)
	}
}

// fileNote writes a note file and records its "note: " event.
func fileNote(t *testing.T, e env, id, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "1.note.md")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatalf("write the note: %v", err)
	}
	if err := e.led.AddEvent(id, "dispatch", "note: architect "+path); err != nil {
		t.Fatalf("file the note event: %v", err)
	}
	return path
}

// runBlockingReviewWithNote runs the reviewed tier with a blocking review and
// files a note when the reviewer's pane closes, after the verdict event.
func runBlockingReviewWithNote(t *testing.T) (env, string) {
	t.Helper()
	e := newEnv(t)
	withOther(&e)
	path := filepath.Join(t.TempDir(), "fix-design.note.md")
	if err := os.WriteFile(path, []byte("FIX DESIGN: parse the last byte\n"), 0o644); err != nil {
		t.Fatalf("write the note: %v", err)
	}
	var once bool
	e.deps.Herdr = &noteOnClose{fakeHerdr: e.herdr, once: &once, onClose: func() {
		if err := e.led.AddEvent("T-1", "dispatch", "note: architect "+path); err != nil {
			t.Errorf("file the note event: %v", err)
		}
	}}
	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")
	if _, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	return e, path
}

// TestFixHoldOffDoesNotWait: with no setting and no note the fix starts at
// once, with the findings as they are and no clock read.
func TestFixHoldOffDoesNotWait(t *testing.T) {
	e := newEnv(t)
	id := newNoteTask(t, e)
	const findings = "found a bug\nVERDICT: blocking: x"
	if err := e.led.AddEvent(id, "verdict", "VERDICT: blocking: x"); err != nil {
		t.Fatal(err)
	}
	clock := &advanceClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), step: time.Minute}
	e.deps.Now = clock.Now

	got, err := e.deps.fixFindings(context.Background(), noteStep(e, id), findings)
	if err != nil {
		t.Fatalf("fixFindings: %v", err)
	}
	if got != findings {
		t.Fatalf("findings = %q, want them unchanged", got)
	}
	if clock.calls != 0 {
		t.Fatalf("clock reads = %d, want none: the hold is off", clock.calls)
	}
	if lines := eventLines(t, e.led, id, "dispatch"); len(lines) != 1 || lines[0] != usesNoNoteLine {
		t.Fatalf("dispatch events = %q, want only %q", lines, usesNoNoteLine)
	}
}

// TestFixNoteAppendedToFixPrompt: a note filed after the blocking verdict is
// named in the fix prompt, and its text is not inlined.
func TestFixNoteAppendedToFixPrompt(t *testing.T) {
	e, path := runBlockingReviewWithNote(t)
	if len(e.herdr.prompts) != 1 {
		t.Fatalf("fix prompts = %d, want one", len(e.herdr.prompts))
	}
	prompt := e.herdr.prompts[0]
	want := "Architect note (architect): read " + path + " before you act; where it differs from the findings above, the note wins."
	if !strings.Contains(prompt, want) {
		t.Fatalf("fix prompt lacks the note reference %q:\n%s", want, prompt)
	}
	if strings.Contains(prompt, "FIX DESIGN: parse the last byte") {
		t.Fatalf("fix prompt inlines the note's text:\n%s", prompt)
	}
}

// TestFixNoteReachesVerification: the verification prompt names the same note
// the fix used.
func TestFixNoteReachesVerification(t *testing.T) {
	e, path := runBlockingReviewWithNote(t)
	var prompt string
	for _, argv := range e.herdr.argvs {
		if p := argv[len(argv)-1]; strings.Contains(p, verificationMarker) {
			prompt = p
		}
	}
	if prompt == "" {
		t.Fatal("no verification launch")
	}
	want := "Architect note (architect): read " + path + " before you act; where it differs from the findings above, the note wins."
	if !strings.Contains(prompt, want) {
		t.Fatalf("verification prompt lacks the note reference %q:\n%s", want, prompt)
	}
}

// TestFixHoldWaitsThenGoesOn: with the fix hold on and no note, the hold is
// recorded, it ends, and the fix goes on with the plain findings.
func TestFixHoldWaitsThenGoesOn(t *testing.T) {
	e := newEnv(t)
	id := newNoteTask(t, e)
	const findings = "found a bug\nVERDICT: blocking: x"
	if err := e.led.AddEvent(id, "verdict", "VERDICT: blocking: x"); err != nil {
		t.Fatal(err)
	}
	notify := &notifyLog{}
	e.deps.ArchitectNotify = notify.notify
	clock := &advanceClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), step: time.Minute}
	e.deps.Now = clock.Now

	got, err := e.deps.fixFindings(context.Background(), fixHoldStep(e, id), findings)
	if err != nil {
		t.Fatalf("fixFindings: %v", err)
	}
	if got != findings {
		t.Fatalf("findings = %q, want them unchanged", got)
	}
	if len(notify.lines) != 1 {
		t.Fatalf("notify lines = %q, want one", notify.lines)
	}
	hold := 10 * time.Minute
	want := []string{
		"fix: holding up to " + hold.String() + " for an architect note (anjir2 note " + id + " <file> or --none)",
		"fix: no note within " + hold.String() + "; the fix goes on with the review findings",
		usesNoNoteLine,
	}
	if lines := eventLines(t, e.led, id, "dispatch"); strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("dispatch events = %q, want %q", lines, want)
	}
}

// TestFixNoteNoneReleasesHold: a "none" note filed during the hold ends it at
// once, with the findings unchanged.
func TestFixNoteNoneReleasesHold(t *testing.T) {
	e := newEnv(t)
	id := newNoteTask(t, e)
	const findings = "found a bug\nVERDICT: blocking: x"
	if err := e.led.AddEvent(id, "verdict", "VERDICT: blocking: x"); err != nil {
		t.Fatal(err)
	}
	notify := &notifyLog{}
	e.deps.ArchitectNotify = notify.notify
	clock := &advanceClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), step: time.Minute}
	clock.onCall = func(n int) {
		if n == 2 {
			if err := e.led.AddEvent(id, "dispatch", "note: architect none"); err != nil {
				t.Errorf("file the none event: %v", err)
			}
		}
	}
	e.deps.Now = clock.Now

	got, err := e.deps.fixFindings(context.Background(), fixHoldStep(e, id), findings)
	if err != nil {
		t.Fatalf("fixFindings: %v", err)
	}
	if got != findings {
		t.Fatalf("findings = %q, want them unchanged", got)
	}
	lines := eventLines(t, e.led, id, "dispatch")
	var fixLines []string
	for _, line := range lines {
		if strings.HasPrefix(line, "fix: ") {
			fixLines = append(fixLines, line)
		}
	}
	want := []string{
		"fix: holding up to 10m0s for an architect note (anjir2 note " + id + " <file> or --none)",
		usesNoNoteLine,
	}
	if strings.Join(fixLines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("fix events = %q, want %q", fixLines, want)
	}
}

// TestFixNoteBeforeVerdictIgnored: a note older than the newest blocking
// verdict is not used.
func TestFixNoteBeforeVerdictIgnored(t *testing.T) {
	e := newEnv(t)
	id := newNoteTask(t, e)
	fileNote(t, e, id, "an old note")
	if err := e.led.AddEvent(id, "verdict", "VERDICT: blocking: x"); err != nil {
		t.Fatal(err)
	}
	const findings = "found a bug\nVERDICT: blocking: x"

	got, err := e.deps.fixFindings(context.Background(), noteStep(e, id), findings)
	if err != nil {
		t.Fatalf("fixFindings: %v", err)
	}
	if got != findings {
		t.Fatalf("findings = %q, want them unchanged", got)
	}
	for _, line := range eventLines(t, e.led, id, "dispatch") {
		if strings.HasPrefix(line, usesNotePrefix) {
			t.Fatalf("the old note was used: %q", line)
		}
	}
}

// TestContinueFixUsesFiledNote: a continue at the fix uses a note filed while
// the task was stopped, without a hold, and the verification gets it too.
func TestContinueFixUsesFiledNote(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	id, _ := seedStopped(t, e, reviewedReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	reportID := addVerdict(t, e, id, "VERDICT: blocking: parse drops the last byte")
	addCheckpoint(t, e, id, checkpoint{Stage: "reviewed", SHA: "sha-1", ReportID: reportID, Harness: "other", Model: "rev-model"})
	if err := report.Write(e.reportDir, id, "reviewer", blockVerdict); err != nil {
		t.Fatalf("write findings: %v", err)
	}
	path := fileNote(t, e, id, "FIX DESIGN: parse the last byte")
	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("fixed it"), blockVerdict, verifyOK, &n)

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	want := "Architect note (architect): read " + path + " before you act; where it differs from the findings above, the note wins."
	fixPrompt, verifyPrompt := "", ""
	for _, argv := range e.herdr.argvs {
		p := argv[len(argv)-1]
		if strings.Contains(p, continueFixNote) {
			fixPrompt = p
		}
		if strings.Contains(p, verificationMarker) {
			verifyPrompt = p
		}
	}
	if !strings.Contains(fixPrompt, want) {
		t.Fatalf("fix prompt lacks the note reference %q:\n%s", want, fixPrompt)
	}
	if !strings.Contains(verifyPrompt, want) {
		t.Fatalf("verification prompt lacks the note reference %q:\n%s", want, verifyPrompt)
	}
	for _, line := range eventLines(t, e.led, id, "dispatch") {
		if strings.HasPrefix(line, "fix: holding up to ") {
			t.Fatalf("the fix held although a note was filed: %q", line)
		}
	}
	if !hasLine(eventLines(t, e.led, id, "dispatch"), usesNotePrefix+path) {
		t.Fatalf("no %q event", usesNotePrefix+path)
	}
}

// TestContinueVerifyUsesSameNote: a continue at the verification uses the note
// the fix used, not a newer one filed later.
func TestContinueVerifyUsesSameNote(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	id, _ := seedStopped(t, e, reviewedReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	reportID := addVerdict(t, e, id, "VERDICT: blocking: parse drops the last byte")
	addCheckpoint(t, e, id, checkpoint{Stage: "reviewed", SHA: "sha-1", ReportID: reportID, Harness: "other", Model: "rev-model"})
	addCheckpoint(t, e, id, checkpoint{Stage: "fixed", SHA: "sha-1", Harness: "fake", FixUsed: true})
	if err := report.Write(e.reportDir, id, "reviewer", blockVerdict); err != nil {
		t.Fatalf("write findings: %v", err)
	}
	noteA := fileNote(t, e, id, "FIX DESIGN A")
	if err := e.led.AddEvent(id, "dispatch", usesNotePrefix+noteA); err != nil {
		t.Fatal(err)
	}
	noteB := fileNote(t, e, id, "FIX DESIGN B")
	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("fixed it"), blockVerdict, verifyOK, &n)

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	var prompt string
	for _, argv := range e.herdr.argvs {
		if p := argv[len(argv)-1]; strings.Contains(p, verificationMarker) {
			prompt = p
		}
	}
	if prompt == "" {
		t.Fatal("no verification launch")
	}
	if !strings.Contains(prompt, noteA) {
		t.Fatalf("verification prompt does not name the note the fix used %q:\n%s", noteA, prompt)
	}
	if strings.Contains(prompt, noteB) {
		t.Fatalf("verification prompt names the newer note %q:\n%s", noteB, prompt)
	}
}

// TestFixNoteSurvivesLongFindings: the note reference and the verdict line
// survive the tail cut of a long findings text.
func TestFixNoteSurvivesLongFindings(t *testing.T) {
	e := newEnv(t)
	id := newNoteTask(t, e)
	findings := strings.Repeat("x", 5000) + "\nVERDICT: blocking: x"
	if err := e.led.AddEvent(id, "verdict", "VERDICT: blocking: x"); err != nil {
		t.Fatal(err)
	}
	path := fileNote(t, e, id, "FIX DESIGN")

	got, err := e.deps.fixFindings(context.Background(), noteStep(e, id), findings)
	if err != nil {
		t.Fatalf("fixFindings: %v", err)
	}
	prompt := reviewFixPrompt(agentPrompt{exe: e.deps.Exe, id: id, dir: e.repo}, got)
	want := "Architect note (architect): read " + path + " before you act; where it differs from the findings above, the note wins."
	if !strings.Contains(prompt, want) {
		t.Fatalf("fix prompt lacks the note reference %q:\n%s", want, prompt)
	}
	if !strings.Contains(prompt, "VERDICT: blocking: x") {
		t.Fatalf("fix prompt lost the verdict line:\n%s", prompt)
	}
}

// TestFixRecordsNoNoteBasis: every no-note branch records the basis once, so a
// recovery verification knows the writer saw no note.
func TestFixRecordsNoNoteBasis(t *testing.T) {
	const findings = "found a bug\nVERDICT: blocking: x"
	blocking := func(t *testing.T, e env, id string) {
		t.Helper()
		if err := e.led.AddEvent(id, "verdict", "VERDICT: blocking: x"); err != nil {
			t.Fatal(err)
		}
	}
	holdLine := func(id string) string {
		return "fix: holding up to 10m0s for an architect note (anjir2 note " + id + " <file> or --none)"
	}

	t.Run("no hold and no note", func(t *testing.T) {
		e := newEnv(t)
		id := newNoteTask(t, e)
		blocking(t, e, id)
		got, err := e.deps.fixFindings(context.Background(), noteStep(e, id), findings)
		if err != nil {
			t.Fatalf("fixFindings: %v", err)
		}
		if got != findings {
			t.Fatalf("findings = %q, want them unchanged", got)
		}
		wantDispatch(t, e, id, usesNoNoteLine)
	})

	t.Run("hold ends with no note", func(t *testing.T) {
		e := newEnv(t)
		id := newNoteTask(t, e)
		blocking(t, e, id)
		notify := &notifyLog{}
		e.deps.ArchitectNotify = notify.notify
		clock := &advanceClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), step: time.Minute}
		e.deps.Now = clock.Now
		got, err := e.deps.fixFindings(context.Background(), fixHoldStep(e, id), findings)
		if err != nil {
			t.Fatalf("fixFindings: %v", err)
		}
		if got != findings {
			t.Fatalf("findings = %q, want them unchanged", got)
		}
		wantDispatch(t, e, id, holdLine(id), "fix: no note within 10m0s; the fix goes on with the review findings", usesNoNoteLine)
	})

	t.Run("none note", func(t *testing.T) {
		e := newEnv(t)
		id := newNoteTask(t, e)
		blocking(t, e, id)
		notify := &notifyLog{}
		e.deps.ArchitectNotify = notify.notify
		clock := &advanceClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), step: time.Minute}
		clock.onCall = func(n int) {
			if n == 2 {
				if err := e.led.AddEvent(id, "dispatch", "note: architect none"); err != nil {
					t.Errorf("file the none event: %v", err)
				}
			}
		}
		e.deps.Now = clock.Now
		got, err := e.deps.fixFindings(context.Background(), fixHoldStep(e, id), findings)
		if err != nil {
			t.Fatalf("fixFindings: %v", err)
		}
		if got != findings {
			t.Fatalf("findings = %q, want them unchanged", got)
		}
		wantDispatch(t, e, id, holdLine(id), "note: architect none", usesNoNoteLine)
	})

	t.Run("unreadable note", func(t *testing.T) {
		e := newEnv(t)
		id := newNoteTask(t, e)
		blocking(t, e, id)
		missing := filepath.Join(t.TempDir(), "missing.note.md")
		if err := e.led.AddEvent(id, "dispatch", "note: architect "+missing); err != nil {
			t.Fatal(err)
		}
		got, err := e.deps.fixFindings(context.Background(), noteStep(e, id), findings)
		if err != nil {
			t.Fatalf("fixFindings: %v", err)
		}
		if got != findings {
			t.Fatalf("findings = %q, want them unchanged", got)
		}
		lines := eventLines(t, e.led, id, "dispatch")
		if len(lines) != 3 || !strings.HasPrefix(lines[1], "fix: warning: the note "+missing+" cannot be read:") || lines[2] != usesNoNoteLine {
			t.Fatalf("dispatch events = %q, want the note, one warning and %q", lines, usesNoNoteLine)
		}
	})
}

// TestContinueVerifyNoNoteBasisIgnoresLateNote: a note filed while the task is
// stopped is not used by a recovery verification after a no-note fix start.
func TestContinueVerifyNoNoteBasisIgnoresLateNote(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	id, _ := seedStopped(t, e, reviewedReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	reportID := addVerdict(t, e, id, "VERDICT: blocking: parse drops the last byte")
	addCheckpoint(t, e, id, checkpoint{Stage: "reviewed", SHA: "sha-1", ReportID: reportID, Harness: "other", Model: "rev-model"})
	addCheckpoint(t, e, id, checkpoint{Stage: "fixed", SHA: "sha-1", Harness: "fake", FixUsed: true})
	if err := report.Write(e.reportDir, id, "reviewer", blockVerdict); err != nil {
		t.Fatalf("write findings: %v", err)
	}
	if err := e.led.AddEvent(id, "dispatch", usesNoNoteLine); err != nil {
		t.Fatal(err)
	}
	late := fileNote(t, e, id, "FIX DESIGN LATE")
	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("fixed it"), blockVerdict, verifyOK, &n)

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	var prompt string
	for _, argv := range e.herdr.argvs {
		if p := argv[len(argv)-1]; strings.Contains(p, verificationMarker) {
			prompt = p
		}
	}
	if prompt == "" {
		t.Fatal("no verification launch")
	}
	if strings.Contains(prompt, late) {
		t.Fatalf("verification prompt names the late note %q:\n%s", late, prompt)
	}
	if strings.Contains(prompt, "Architect note") {
		t.Fatalf("verification prompt carries a note the writer never saw:\n%s", prompt)
	}
}

// TestNoteBoundaryUsesParseVerdict: the boundary parser finds a blocking verdict
// with extra spaces, and a verification verdict still counts.
func TestNoteBoundaryUsesParseVerdict(t *testing.T) {
	for _, line := range []string{"VERDICT:  blocking: x", "verify: VERDICT: blocking: x"} {
		t.Run(line, func(t *testing.T) {
			e := newEnv(t)
			id := newNoteTask(t, e)
			fileNote(t, e, id, "an old note")
			if err := e.led.AddEvent(id, "verdict", line); err != nil {
				t.Fatal(err)
			}
			events, err := e.led.Events(id)
			if err != nil {
				t.Fatal(err)
			}
			if note, filed := noteFor(events); filed {
				t.Fatalf("noteFor = %+v, want no note: the verdict is the boundary", note)
			}
		})
	}
}

// wantDispatch fails unless the task's dispatch events are exactly want, in order.
func wantDispatch(t *testing.T, e env, id string, want ...string) {
	t.Helper()
	lines := eventLines(t, e.led, id, "dispatch")
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("dispatch events = %q, want %q", lines, want)
	}
}

// hasLine reports whether lines holds want.
func hasLine(lines []string, want string) bool {
	for _, line := range lines {
		if line == want {
			return true
		}
	}
	return false
}

// fixHoldLine is the dispatch line that records a fix hold.
func fixHoldLine(id string) string {
	return "fix: holding up to 10m0s for an architect note (anjir2 note " + id + " <file> or --none)"
}

// TestFixHoldFlagNotifiesArchitectOnce: a marked ticket sends exactly one line
// to the architect seat before it records the hold.
func TestFixHoldFlagNotifiesArchitectOnce(t *testing.T) {
	e := newEnv(t)
	id := newNoteTask(t, e)
	blockingVerdict(t, e, id)
	clock := &advanceClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), step: time.Minute}
	e.deps.Now = clock.Now
	var before []string
	notify := &notifyLog{onNotify: func() { before = eventLines(t, e.led, id, "dispatch") }}
	e.deps.ArchitectNotify = notify.notify
	const findings = "found a bug\nVERDICT: blocking: x"

	got, err := e.deps.fixFindings(context.Background(), fixHoldStep(e, id), findings)
	if err != nil {
		t.Fatalf("fixFindings: %v", err)
	}
	if got != findings {
		t.Fatalf("findings = %q, want them unchanged", got)
	}
	if len(notify.lines) != 1 {
		t.Fatalf("notify lines = %q, want exactly one", notify.lines)
	}
	want := id + ": blocking code review held for your note (at most 10m): anjir2 note " + id + " <file> | anjir2 note " + id + " --none; findings: anjir2 show " + id
	if notify.lines[0] != want {
		t.Fatalf("notify line = %q, want %q", notify.lines[0], want)
	}
	if len(before) != 0 {
		t.Fatalf("dispatch events before the notify = %q, want none", before)
	}
	if lines := eventLines(t, e.led, id, "dispatch"); len(lines) == 0 || lines[0] != fixHoldLine(id) {
		t.Fatalf("dispatch events = %q, want the hold first", lines)
	}
}

// TestFixHoldEndsAsSoonAsNoteArrives: a note filed at the second poll ends the
// hold well before 10m, and the fix gets the note.
func TestFixHoldEndsAsSoonAsNoteArrives(t *testing.T) {
	e := newEnv(t)
	id := newNoteTask(t, e)
	blockingVerdict(t, e, id)
	notify := &notifyLog{}
	e.deps.ArchitectNotify = notify.notify
	path := filepath.Join(t.TempDir(), "1.note.md")
	if err := os.WriteFile(path, []byte("FIX DESIGN: parse the last byte"), 0o644); err != nil {
		t.Fatal(err)
	}
	clock := &advanceClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), step: time.Minute}
	clock.onCall = func(n int) {
		if n == 2 {
			if err := e.led.AddEvent(id, "dispatch", "note: architect "+path); err != nil {
				t.Errorf("file the note event: %v", err)
			}
		}
	}
	e.deps.Now = clock.Now
	const findings = "found a bug\nVERDICT: blocking: x"

	got, err := e.deps.fixFindings(context.Background(), fixHoldStep(e, id), findings)
	if err != nil {
		t.Fatalf("fixFindings: %v", err)
	}
	if !strings.Contains(got, path) {
		t.Fatalf("findings = %q, want the note %q appended", got, path)
	}
	if clock.calls >= 10 {
		t.Fatalf("clock reads = %d, want the hold to end before 10m", clock.calls)
	}
	if !hasLine(eventLines(t, e.led, id, "dispatch"), usesNotePrefix+path) {
		t.Fatalf("dispatch events lack %q", usesNotePrefix+path)
	}
}

// TestFixHoldNoneReleasesAtOnce: a --none note ends the hold at the next poll,
// with the findings unchanged.
func TestFixHoldNoneReleasesAtOnce(t *testing.T) {
	e := newEnv(t)
	id := newNoteTask(t, e)
	blockingVerdict(t, e, id)
	notify := &notifyLog{}
	e.deps.ArchitectNotify = notify.notify
	clock := &advanceClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), step: time.Minute}
	clock.onCall = func(n int) {
		if n == 2 {
			if err := e.led.AddEvent(id, "dispatch", "note: architect none"); err != nil {
				t.Errorf("file the none event: %v", err)
			}
		}
	}
	e.deps.Now = clock.Now
	const findings = "found a bug\nVERDICT: blocking: x"

	got, err := e.deps.fixFindings(context.Background(), fixHoldStep(e, id), findings)
	if err != nil {
		t.Fatalf("fixFindings: %v", err)
	}
	if got != findings {
		t.Fatalf("findings = %q, want them unchanged", got)
	}
	if clock.calls >= 10 {
		t.Fatalf("clock reads = %d, want the hold to end before 10m", clock.calls)
	}
	wantDispatch(t, e, id, fixHoldLine(id), "note: architect none", usesNoNoteLine)
}

// TestFixHoldCapIsTenMinutes: no note ends the hold at 10m, and the fix goes
// on with the review findings.
func TestFixHoldCapIsTenMinutes(t *testing.T) {
	e := newEnv(t)
	id := newNoteTask(t, e)
	blockingVerdict(t, e, id)
	notify := &notifyLog{}
	e.deps.ArchitectNotify = notify.notify
	clock := &advanceClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), step: time.Minute}
	e.deps.Now = clock.Now
	const findings = "found a bug\nVERDICT: blocking: x"

	got, err := e.deps.fixFindings(context.Background(), fixHoldStep(e, id), findings)
	if err != nil {
		t.Fatalf("fixFindings: %v", err)
	}
	if got != findings {
		t.Fatalf("findings = %q, want them unchanged", got)
	}
	wantDispatch(t, e, id, fixHoldLine(id), "fix: no note within 10m0s; the fix goes on with the review findings", usesNoNoteLine)
}

// TestFixHoldNoArchitectSeatDoesNotWait: with no notifier the fix goes on at
// once and one event says why.
func TestFixHoldNoArchitectSeatDoesNotWait(t *testing.T) {
	e := newEnv(t)
	id := newNoteTask(t, e)
	blockingVerdict(t, e, id)
	clock := &advanceClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), step: time.Minute}
	e.deps.Now = clock.Now
	const findings = "found a bug\nVERDICT: blocking: x"

	got, err := e.deps.fixFindings(context.Background(), fixHoldStep(e, id), findings)
	if err != nil {
		t.Fatalf("fixFindings: %v", err)
	}
	if got != findings {
		t.Fatalf("findings = %q, want them unchanged", got)
	}
	if clock.calls != 0 {
		t.Fatalf("clock reads = %d, want none: no seat means no wait", clock.calls)
	}
	wantDispatch(t, e, id, "fix: no hold: the architect seat cannot be told (no architect seat)", usesNoNoteLine)
}

// TestFixHoldNotifyFailureDoesNotWait: a failed send records its reason and
// the fix goes on at once.
func TestFixHoldNotifyFailureDoesNotWait(t *testing.T) {
	e := newEnv(t)
	id := newNoteTask(t, e)
	blockingVerdict(t, e, id)
	notify := &notifyLog{err: errors.New("pane gone")}
	e.deps.ArchitectNotify = notify.notify
	clock := &advanceClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), step: time.Minute}
	e.deps.Now = clock.Now
	const findings = "found a bug\nVERDICT: blocking: x"

	got, err := e.deps.fixFindings(context.Background(), fixHoldStep(e, id), findings)
	if err != nil {
		t.Fatalf("fixFindings: %v", err)
	}
	if got != findings {
		t.Fatalf("findings = %q, want them unchanged", got)
	}
	if len(notify.lines) != 1 {
		t.Fatalf("notify lines = %q, want one attempt", notify.lines)
	}
	if clock.calls != 0 {
		t.Fatalf("clock reads = %d, want none: a failed send means no wait", clock.calls)
	}
	wantDispatch(t, e, id, "fix: no hold: the architect seat cannot be told (pane gone)", usesNoNoteLine)
}

// TestNoteHoldEventTurnsHoldOn: a fix-hold event holds the fix without the
// flag, and the event line is not a note.
func TestNoteHoldEventTurnsHoldOn(t *testing.T) {
	e := newEnv(t)
	id := newNoteTask(t, e)
	blockingVerdict(t, e, id)
	if err := e.led.AddEvent(id, "dispatch", "fix-hold: architect"); err != nil {
		t.Fatal(err)
	}
	notify := &notifyLog{}
	e.deps.ArchitectNotify = notify.notify
	clock := &advanceClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), step: time.Minute}
	e.deps.Now = clock.Now
	const findings = "found a bug\nVERDICT: blocking: x"

	got, err := e.deps.fixFindings(context.Background(), noteStep(e, id), findings)
	if err != nil {
		t.Fatalf("fixFindings: %v", err)
	}
	if got != findings {
		t.Fatalf("findings = %q, want them unchanged", got)
	}
	if len(notify.lines) != 1 {
		t.Fatalf("notify lines = %q, want the event to hold", notify.lines)
	}
	if _, _, ok := parseNoteLine("fix-hold: architect"); ok {
		t.Fatal("parseNoteLine accepts a fix-hold event as a note")
	}
	wantDispatch(t, e, id, "fix-hold: architect", fixHoldLine(id), "fix: no note within 10m0s; the fix goes on with the review findings", usesNoNoteLine)
}

// TestFixHoldSettingIgnored: the removed review.fixhold setting no longer
// holds a fix.
func TestFixHoldSettingIgnored(t *testing.T) {
	e := newEnv(t)
	id := newNoteTask(t, e)
	blockingVerdict(t, e, id)
	if err := e.led.SetSetting("review.fixhold", "5m"); err != nil {
		t.Fatal(err)
	}
	notify := &notifyLog{}
	e.deps.ArchitectNotify = notify.notify
	clock := &advanceClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), step: time.Minute}
	e.deps.Now = clock.Now
	const findings = "found a bug\nVERDICT: blocking: x"

	got, err := e.deps.fixFindings(context.Background(), noteStep(e, id), findings)
	if err != nil {
		t.Fatalf("fixFindings: %v", err)
	}
	if got != findings {
		t.Fatalf("findings = %q, want them unchanged", got)
	}
	if len(notify.lines) != 0 {
		t.Fatalf("notify lines = %q, want none", notify.lines)
	}
	if clock.calls != 0 {
		t.Fatalf("clock reads = %d, want none", clock.calls)
	}
	wantDispatch(t, e, id, usesNoNoteLine)
}
