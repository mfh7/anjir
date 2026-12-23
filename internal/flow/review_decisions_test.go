package flow

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

const decisionBlockHead = "\n\nDecisions named for this task after its request was stored. Where one differs from the request, the decision wins. A decision settles only what it names: every other defect is still a finding."

// decisionLedger replaces the env's ledger with one at a known path and returns
// a handle to set decision times directly.
func decisionLedger(t *testing.T, e *env) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ledger.db")
	l, err := ledger.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close(); db.Close() })
	e.led, e.deps.Ledger = l, l
	return db
}

// seedDecisions inserts D-1 (never open, Time) and D-2 (answered open,
// AnsweredAt) with set dates, names both in a review-decision event of the
// first task, and returns the exact block.
func seedDecisions(t *testing.T, e env, db *sql.DB) string {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO decisions (id, time, question, answer, decided_by, why, open, answered_at) VALUES (1, '2026-01-02T10:00:00Z', 'Question one?', 'Answer one.', 'user', '', 0, NULL), (2, '2026-01-05T10:00:00Z', 'Open question?', 'Yes.', 'delegate', '', 0, '2026-02-03T11:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	tasks, _ := e.led.Tasks()
	if err := e.led.AddEvent(tasks[0].ID, "review-decision", ledger.ReviewDecisionLine([]int64{1, 2}, "architect")); err != nil {
		t.Fatal(err)
	}
	return decisionBlockHead + "\n\nD-1 (by user, 2026-01-02): Question one?\nAnswer: Answer one.\n\nD-2 (by delegate, 2026-02-03): Open question?\nAnswer: Yes."
}

// promptRoutes answers a blocking review, one fix and an OK verification, and
// runs seed once at the worker launch, or at the fix prompt when atFix is set.
func promptRoutes(e env, seed func(), atFix bool) *reviewLaunches {
	n := &reviewLaunches{}
	route := verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, n)
	ran := false
	e.herdr.onRun = func(dir string, argv []string) {
		if !ran && !atFix && seed != nil && !strings.Contains(argv[len(argv)-1], reviewerMarker) {
			ran = true
			seed()
		}
		route(dir, argv)
	}
	e.herdr.onPrompt = func(text string) {
		if atFix && seed != nil {
			seed()
		}
		e.workerReportsAgain("fixed it")(text)
	}
	return n
}

// TestReviewDecisionsInPrompts: a decision recorded after the launch reaches
// the first review and the verification, each prompt ending with the block.
func TestReviewDecisionsInPrompts(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	db := decisionLedger(t, &e)
	var want string
	n := promptRoutes(e, func() { want = seedDecisions(t, e, db) }, false)
	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err != nil || n.review != 1 || n.verify != 1 {
		t.Fatalf("Run: %v; launches review %d verify %d", err, n.review, n.verify)
	}
	for _, argv := range e.herdr.argvs {
		if p := argv[len(argv)-1]; strings.Contains(p, reviewerMarker) && !strings.HasSuffix(p, want) {
			t.Errorf("reviewer prompt does not end with the block:\n%q", p)
		}
	}
	wantStatus(t, e.led, id, "done")
}

// TestReviewDecisionsNone: without a review-decision event neither prompt holds
// the block, and reviewDecisions returns "".
func TestReviewDecisionsNone(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	promptRoutes(e, nil, false)
	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err != nil {
		t.Fatal(err)
	}
	for _, argv := range e.herdr.argvs {
		if p := argv[len(argv)-1]; strings.Contains(p, "Decisions named for this task") {
			t.Errorf("prompt holds the decisions block:\n%q", p)
		}
	}
	if got, err := e.deps.reviewDecisions(id); err != nil || got != "" {
		t.Fatalf("reviewDecisions = %q, %v; want \"\", nil", got, err)
	}
}

// TestReviewDecisionsErrorStops: an unreadable line, an unknown id and an open
// decision each stop the first review with cause outside and no reviewer
// launch; an unreadable line added after the review stops the verification.
func TestReviewDecisionsErrorStops(t *testing.T) {
	cases := []struct {
		name, line, want string
		open, atFix      bool
	}{
		{"unreadable line", "not a review decision line", "not a review decision line", false, false},
		{"unknown id", "D-99 by architect", "no decision D-99", false, false},
		{"open decision", "", "is still open", true, false},
		{"unreadable line before verification", "not a review decision line", "not a review decision line", false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			withOther(&e)
			seed := func() {
				line := c.line
				if c.open {
					d, err := e.led.AddOpenDecision("Open?", "")
					if err != nil {
						t.Fatal(err)
					}
					line = ledger.ReviewDecisionLine([]int64{d}, "architect")
				}
				tasks, _ := e.led.Tasks()
				if err := e.led.AddEvent(tasks[0].ID, "review-decision", line); err != nil {
					t.Fatal(err)
				}
			}
			n := promptRoutes(e, seed, c.atFix)
			id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("Run error = %v, want %q", err, c.want)
			}
			wantCause(t, e.led, id, causeOutside)
			if n.verify != 0 || (n.review == 0) != !c.atFix {
				t.Fatalf("launches review %d verify %d; atFix %v", n.review, n.verify, c.atFix)
			}
		})
	}
}

// TestReviewDecisionsAfterHandWriter: a continue after a hand writer gives the
// decisions block to the reviewer.
func TestReviewDecisionsAfterHandWriter(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	db := decisionLedger(t, &e)
	r := reviewedReq()
	r.Seat = "code-writer"
	r.Scope = []string{"internal/flow/"}
	id, _ := seedHandWriter(t, e, r)
	e.deps.Git = &dirtyOnceGit{fakeGit: e.git}
	handReport(t, e, id)
	want := seedDecisions(t, e, db)
	e.herdr.onRun = routeRuns(e, func(string, []string) { t.Error("unexpected worker launch") }, okVerdict)
	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatal(err)
	}
	if len(e.herdr.argvs) != 1 {
		t.Fatalf("launches = %d, want the reviewer only", len(e.herdr.argvs))
	}
	if p := e.herdr.argvs[0][len(e.herdr.argvs[0])-1]; !strings.HasSuffix(p, want) {
		t.Fatalf("reviewer prompt does not end with the decisions block:\n%q", p)
	}
	wantStatus(t, e.led, id, "done")
}
