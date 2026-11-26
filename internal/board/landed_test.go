package board

import (
	"database/sql"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestLandingsNewestFirst: the landed box's rows are the "landed " merge
// events, newest first, the higher task id first on the same time, at most
// landedLimit; an apply line, a ready line and a "landed " line of another kind
// are none. Each row carries the commit, the hand mark, the tier and the time
// from created to finished.
func TestLandingsNewestFirst(t *testing.T) {
	flowLine := realLine(t, "merge", "landed t/754-")
	handLine := realLine(t, "merge", "landed t/696-")
	oldLine := realLine(t, "merge", "landed ")
	at := func(min int) string {
		return time.Date(2026, 11, 26, 10, min, 0, 0, time.UTC).Format(time.RFC3339Nano)
	}
	task := func(id, tier, created, finished string) ledger.Task {
		return ledger.Task{ID: id, Title: "title of " + id, Tier: tier, Status: "done", CreatedAt: created,
			FinishedAt: sql.NullString{String: finished, Valid: finished != ""}}
	}
	tasks := []ledger.Task{
		task("T-1", "reviewed", at(0), at(28)),
		task("T-2", "one-shot", at(10), at(40)),
		task("T-3", "reviewed", at(20), ""),
		task("T-4", "reviewed", at(30), at(41)),
		task("T-5", "reviewed", at(35), at(45)),
		task("T-6", "reviewed", at(36), at(46)),
		task("T-7", "reviewed", at(37), at(47)),
		task("T-8", "reviewed", at(38), at(48)),
	}
	merge := func(id string, min int, line string) []ledger.Event {
		return []ledger.Event{{Task: id, Kind: "merge", Time: at(min), Line: line}}
	}
	events := map[string][]ledger.Event{
		"T-1": merge("T-1", 30, flowLine),
		"T-2": merge("T-2", 41, handLine),
		"T-3": merge("T-3", 41, oldLine),
		"T-4": merge("T-4", 42, flowLine),
		"T-5": merge("T-5", 46, flowLine),
		"T-6": merge("T-6", 47, realLine(t, "merge", "applied ")),
		"T-7": merge("T-7", 48, realLine(t, "merge", "ready: ")),
		"T-8": {{Task: "T-8", Kind: "dispatch", Time: at(49), Line: flowLine}},
	}
	got := landingsOf(tasks, events)
	var ids []string
	for _, l := range got {
		ids = append(ids, l.Task)
	}
	if want := []string{"T-5", "T-4", "T-3", "T-2", "T-1"}; !slices.Equal(ids, want) {
		t.Fatalf("landings %v, want %v", ids, want)
	}
	want := Landing{At: time.Date(2026, 11, 26, 10, 41, 0, 0, time.UTC), Task: "T-2", Title: "title of T-2",
		SHA: "f76c0f1", Took: 30 * time.Minute, ByHand: true, Tier: "one-shot"}
	if got[3] != want {
		t.Errorf("hand landing %+v, want %+v", got[3], want)
	}
	if l := got[4]; l.SHA != "5037a80" || l.ByHand || l.Took != 28*time.Minute {
		t.Errorf("flow landing %+v, want 5037a80, not by hand, 28m", l)
	}
	if l := got[2]; l.SHA != "" || l.Took != 0 {
		t.Errorf("landing without a commit or a finish %+v, want no SHA and no time", l)
	}

	if n := len(landingsOf(tasks[:2], events)); n != 2 {
		t.Errorf("two landings give %d rows", n)
	}
	if got := landingsOf(nil, nil); len(got) != 0 {
		t.Errorf("no task gives %v, want no landing", got)
	}
}

// TestLandedSHA: the commit after " as ", cut to 7, only when it is a hex word
// of 7 or more characters.
func TestLandedSHA(t *testing.T) {
	cases := []struct{ line, want string }{
		{realLine(t, "merge", "landed t/754-"), "5037a80"},
		{realLine(t, "merge", "landed t/696-"), "f76c0f1"},
		{realLine(t, "merge", "landed "), ""},
		{"landed t/1-x into main as abc12", ""},
		{"landed t/1-x into main as 0123456", "0123456"},
		{"landed t/1-x into main", ""},
	}
	for _, tc := range cases {
		if got := landedSHA(tc.line); got != tc.want {
			t.Errorf("landedSHA(%q) = %q, want %q", tc.line, got, tc.want)
		}
	}
}

// TestReviewOfNewestVerdictAndReviewer: the newest code-review verdict says
// whether the review passed, a brief verdict never does, and the newest
// reviewer or verification reviewer dispatch names the model without its
// harness; a newest dispatch whose lane names no model leaves no model, even
// when an older round named one.
func TestReviewOfNewestVerdictAndReviewer(t *testing.T) {
	ev := func(kind, line string) ledger.Event { return ledger.Event{Kind: kind, Line: line} }
	reviewer := realLine(t, "dispatch", "reviewer ")
	verifier := realLine(t, "dispatch", "verification reviewer ")
	ok := realLine(t, "verdict", "VERDICT: OK")
	blocking := realLine(t, "verdict", "VERDICT: blocking")
	verifyBlocking := realLine(t, "verdict", "verify: VERDICT: blocking")
	cases := []struct {
		name   string
		events []ledger.Event
		ok     bool
		model  string
	}{
		{"none", nil, false, ""},
		{"review ok", []ledger.Event{ev("dispatch", reviewer), ev("verdict", ok)}, true, "openai/gpt-6.1-sol"},
		{"blocking then ok", []ledger.Event{ev("verdict", blocking), ev("verdict", ok)}, true, ""},
		{"ok then verify blocking", []ledger.Event{ev("verdict", ok), ev("dispatch", verifier), ev("verdict", verifyBlocking)}, false, "openai/gpt-6.1-sol"},
		{"brief ok after blocking", []ledger.Event{ev("verdict", blocking), ev("verdict", realLine(t, "verdict", "brief: OK"))}, false, ""},
		{"brief reviewer", []ledger.Event{ev("dispatch", realLine(t, "dispatch", "brief-reviewer ")), ev("verdict", ok)}, true, ""},
		{"split round", []ledger.Event{ev("dispatch", "reviewer part A pi/zai/glm-5.3 pane w8:p1"), ev("verdict", ok)}, true, "zai/glm-5.3"},
		{"harness only", []ledger.Event{ev("dispatch", "reviewer claude pane w8:p2"), ev("verdict", ok)}, true, ""},
		{"harness only verify clears", []ledger.Event{ev("dispatch", reviewer), ev("verdict", ok),
			ev("dispatch", "verification reviewer claude pane w8:p2"), ev("verdict", ok)}, true, ""},
	}
	for _, tc := range cases {
		gotOK, gotModel := reviewOf(tc.events)
		if gotOK != tc.ok || gotModel != tc.model {
			t.Errorf("%s: reviewOf = %v, %q, want %v, %q", tc.name, gotOK, gotModel, tc.ok, tc.model)
		}
	}
}

// TestRelaunchedFromBriefFixedClaims: a landing whose task holds the
// brief-fixed claim of a closed task is listed as that task's relaunch, in the
// landed order; a claim of a task that is not closed is not read, and the
// snapshot of the ledger carries the same list.
func TestRelaunchedFromBriefFixedClaims(t *testing.T) {
	repo := t.TempDir()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for i := 1; i <= 5; i++ {
		if _, err := l.NewTask("task", "reviewed", "t/x"); err != nil {
			t.Fatal(err)
		}
	}
	for id, status := range map[string]string{"T-1": "closed", "T-2": "done", "T-3": "closed", "T-4": "done", "T-5": "done"} {
		if err := l.SetStatus(id, status); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range [][2]string{{"T-1", "T-2"}, {"T-3", "T-4"}, {"T-5", "T-2"}} {
		if _, err := l.Claim(briefFixedPrefix+c[0], c[1], time.Hour); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"T-2", "T-4"} {
		if err := l.AddEvent(id, "merge", realLine(t, "merge", "landed t/754-")); err != nil {
			t.Fatal(err)
		}
	}
	tasks, err := l.Tasks()
	if err != nil {
		t.Fatal(err)
	}
	landings := []Landing{{Task: "T-4"}, {Task: "T-2"}, {Task: "T-5"}}
	want := []Relaunch{{From: "T-3", To: "T-4"}, {From: "T-1", To: "T-2"}}
	if got := relaunchesOf(l, tasks, landings); !slices.Equal(got, want) {
		t.Errorf("relaunches %v, want %v", got, want)
	}
	if got := relaunchesOf(l, tasks, nil); got != nil {
		t.Errorf("no landing gives %v", got)
	}

	snap, err := Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	var landed []string
	for _, ld := range snap.Landed {
		landed = append(landed, ld.Task)
	}
	// Both landed in the same second or T-4 later, so T-4 comes first.
	if !slices.Equal(landed, []string{"T-4", "T-2"}) || !slices.Equal(snap.Relaunched, want) {
		t.Errorf("snapshot landed %v and relaunched %v, want [T-4 T-2] and %v", landed, snap.Relaunched, want)
	}
}
