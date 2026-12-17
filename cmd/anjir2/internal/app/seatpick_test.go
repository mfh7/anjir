package app

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// seatEnv is an environment that resolves a request without a roster: the
// writer lane comes from the project table or the request, as in the tests of
// the independence rule.
func seatEnv(t *testing.T) *specResolveEnv {
	t.Helper()
	e := independenceEnv(t, "")
	e.req.Harness, e.req.Model, e.req.Effort = "", "", ""
	e.req.Tier, e.req.TierReason = "", ""
	e.p.Seats = map[string]config.SeatOverride{
		"doc-writer":    {Harness: "claude", Model: "opus"},
		"code-writer":   {Harness: "pi", Model: "glm"},
		"code-reviewer": {Harness: "codex", Model: "gpt"},
		"doc-reviewer":  {Harness: "codex", Model: "gpt"},
	}
	return e
}

// TestPickWriterSeat: the seat choice of D-139: --seat, one scope match, two
// matches refused, no scope, a seat that does not write, an unknown seat, and
// the brief-writer seat (D-2340).
func TestPickWriterSeat(t *testing.T) {
	isolateHome(t)
	e := seatEnv(t)
	e.p.Seats["guide-writer"] = config.SeatOverride{
		Position: "Guide Writer", Duties: "writes the guide", Does: "write", Paths: []string{"docs/guide/**"},
	}
	e.p.Seats["both"] = config.SeatOverride{
		Position: "Both", Duties: "d", Does: "write", Paths: []string{"main.go", "README.md"},
	}
	cases := []struct {
		name    string
		seat    string
		scope   []string
		want    string
		wantErr string
	}{
		{"--seat names a write seat", "doc-writer", nil, "doc-writer", ""},
		{"--seat wins over the scope", "code-writer", []string{"README.md"}, "code-writer", ""},
		{"one match", "", []string{"CHANGELOG.md"}, "doc-writer", ""},
		{"one match with a dir", "", []string{"docs/a/", "SECURITY.md"}, "doc-writer", ""},
		{"no scope", "", nil, "code-writer", ""},
		{"a scope no seat covers", "", []string{"main.go", "README.md"}, "both", ""},
		{"a scope with a path outside", "", []string{"README.md", "internal/x.go"}, "code-writer", ""},
		{"two matches", "", []string{"README.md"}, "", "doc-writer and both: use --seat <name>"},
		{"--seat on a reviewer", "code-reviewer", nil, "", `seat "code-reviewer" does "review"`},
		{"--seat on a seat that does nothing", "architect", nil, "", `seat "architect" does nothing a run uses`},
		{"--seat unknown", "nobody", nil, "", `unknown seat "nobody"`},
		{"--seat on the brief-writer", "brief-writer", nil, "", `seat "brief-writer" writes briefs only through anjir2 brief write: --seat takes a seat that writes a run's work`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := flow.Request{Seat: c.seat, Scope: c.scope}
			seat, got, err := pickWriterSeat(e.p, req)
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("error = %v, want it to contain %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if seat.Name != c.want || got.Seat != c.want {
				t.Errorf("seat = %q, request seat = %q, want %q", seat.Name, got.Seat, c.want)
			}
		})
	}
}

// TestPickWriterSeatTierFloor: the tier is the higher of the chosen tier and
// the seat's minimum; an explicit lower --tier is refused naming both.
func TestPickWriterSeatTierFloor(t *testing.T) {
	isolateHome(t)
	e := seatEnv(t)
	for _, c := range []struct {
		tier, want string
		forced     bool
		wantErr    string
	}{
		{"", "reviewed", false, ""},
		{flow.TierOneShot, "reviewed", false, ""},
		{flow.TierReviewed, "reviewed", true, ""},
		{flow.TierSpec, "spec", true, ""},
		{flow.TierOneShot, "", true, "--tier one-shot is below the minimum tier reviewed of seat \"doc-writer\""},
	} {
		req := flow.Request{Seat: "doc-writer", Tier: c.tier, TierForced: c.forced}
		_, got, err := pickWriterSeat(e.p, req)
		if c.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Errorf("tier %q forced: error = %v, want %q", c.tier, err, c.wantErr)
			}
			continue
		}
		if err != nil || got.Tier != c.want {
			t.Errorf("tier %q: got %q, %v; want %q", c.tier, got.Tier, err, c.want)
		}
	}
	// The code-writer has no minimum.
	_, got, err := pickWriterSeat(e.p, flow.Request{Tier: flow.TierOneShot, TierForced: true})
	if err != nil || got.Tier != flow.TierOneShot {
		t.Errorf("code-writer: tier %q, %v", got.Tier, err)
	}
}

// TestRunRefusesBriefWriterSeat: resolveRequest refuses the brief-writer seat
// even when it has a lane of its own, so the name decides, not a missing lane.
func TestRunRefusesBriefWriterSeat(t *testing.T) {
	isolateHome(t)
	e := seatEnv(t)
	e.p.Seats["brief-writer"] = config.SeatOverride{Harness: "claude", Model: "opus"}
	e.req.Seat = "brief-writer"
	_, err := e.resolve(t)
	want := `seat "brief-writer" writes briefs only through anjir2 brief write: --seat takes a seat that writes a run's work`
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

// TestDocWriterRunTakesItsLaneAndAReviewer: through resolveRequest, a doc-writer
// run takes the lane of the doc-writer table, its own profile, the reviewed
// tier and a reviewer on another model.
func TestDocWriterRunTakesItsLaneAndAReviewer(t *testing.T) {
	isolateHome(t)
	e := seatEnv(t)
	e.req.Seat = "doc-writer"
	got, err := e.resolve(t)
	if err != nil {
		t.Fatal(err)
	}
	if got.Harness != "claude" || got.Model != "opus" {
		t.Errorf("writer lane = %s/%s, want claude/opus (the doc-writer table, not the code-writer's)", got.Harness, got.Model)
	}
	if got.Seat != "doc-writer" || got.Tier != flow.TierReviewed {
		t.Errorf("seat %q tier %q, want doc-writer at the reviewed tier", got.Seat, got.Tier)
	}
	if !strings.HasPrefix(got.WriterProfile, "You are Doc Writer on this team. Your duties: writes documents for a reader who is new to the project") {
		t.Errorf("writer profile = %q", got.WriterProfile)
	}
	if got.Reviewer.Harness != "codex" || got.Reviewer.Model != "gpt" {
		t.Errorf("reviewer = %+v, want the doc-reviewer lane", got.Reviewer)
	}
	if !strings.HasPrefix(got.ReviewerProfile, "You are Doc Reviewer on this team. Your duties: independent review of documents") {
		t.Errorf("reviewer profile = %q", got.ReviewerProfile)
	}
}

// TestDocWriterRunWithTheReviewersModelIsRefused: the independence check stays
// per model, whichever seat writes.
func TestDocWriterRunWithTheReviewersModelIsRefused(t *testing.T) {
	isolateHome(t)
	e := seatEnv(t)
	e.req.Seat = "doc-writer"
	e.p.Seats["doc-reviewer"] = config.SeatOverride{Harness: "claude", Model: "opus"}
	_, err := e.resolve(t)
	if err == nil || !strings.Contains(err.Error(), "needs a reviewer on a different model than the writer (claude/opus)") ||
		!strings.Contains(err.Error(), "seat.doc-writer.model") {
		t.Fatalf("error = %v, want the independence refusal naming claude/opus and seat.doc-writer.model", err)
	}
}

// TestSeatSettingsFollowTheSeatName: the settings of a writer seat, the tier
// model key included, are read under the seat's own name; the code-writer's
// settings do not leak into it.
func TestSeatSettingsFollowTheSeatName(t *testing.T) {
	isolateHome(t)
	e := seatEnv(t)
	e.req.Seat = "doc-writer"
	for _, kv := range [][2]string{
		{"seat.doc-writer.model", "sonnet"},
		{"seat.doc-writer.model.reviewed", "haiku"},
		{"seat.code-writer.model", "ignored"},
		{"seat.code-writer.model.reviewed", "ignored"},
	} {
		if err := e.l.SetSetting(kv[0], kv[1]); err != nil {
			t.Fatal(err)
		}
	}
	got, err := e.resolve(t)
	if err != nil {
		t.Fatal(err)
	}
	if got.Model != "haiku" || got.Harness != "claude" {
		t.Errorf("writer lane = %s/%s, want claude/haiku (the tier key of doc-writer, the harness of its table)", got.Harness, got.Model)
	}
}

// TestSeatOfAnotherReviewer: a writer seat whose reviewer key names another
// review seat gets that seat's lane and profile.
func TestSeatOfAnotherReviewer(t *testing.T) {
	isolateHome(t)
	e := seatEnv(t)
	e.req.Seat = "doc-writer"
	e.p.Seats["guide-reviewer"] = config.SeatOverride{Position: "Guide Reviewer", Duties: "reviews docs", Does: "review", Harness: "codex", Model: "gpt-doc"}
	o := e.p.Seats["doc-writer"]
	o.Reviewer = "guide-reviewer"
	e.p.Seats["doc-writer"] = o
	got, err := e.resolve(t)
	if err != nil {
		t.Fatal(err)
	}
	if got.Reviewer.Model != "gpt-doc" || !strings.HasPrefix(got.ReviewerProfile, "You are Guide Reviewer on this team.") {
		t.Errorf("reviewer = %+v, profile %q", got.Reviewer, got.ReviewerProfile)
	}
}

// TestSetKeysOfWriterSeats: the settings keys of a write seat, the tier model
// key included, are accepted for a built-in and for a project seat; a
// claude-home is accepted for a seat that writes or reviews; both are refused
// for a seat that neither writes nor reviews, and for one that does not exist.
func TestSetKeysOfWriterSeats(t *testing.T) {
	isolateHome(t)
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := "test_cmd = \"true\"\n[seats.test-writer]\nposition = \"Test Writer\"\nduties = \"writes tests\"\ndoes = \"write\"\n"
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	a := New(Opts{})
	for _, key := range []string{"seat.doc-writer.model.reviewed", "seat.test-writer.model", "seat.test-writer.model.spec", "seat.test-writer.claude-home", "seat.doc-writer.harness", "seat.code-reviewer.claude-home", "seat.doc-reviewer.claude-home"} {
		value := "m"
		if strings.HasSuffix(key, "claude-home") {
			value = filepath.Join(repo, "home")
		}
		if strings.HasSuffix(key, ".harness") {
			value = "pi"
		}
		if err := a.Set(repo, key, value); err != nil {
			t.Errorf("Set %s: %v", key, err)
		}
	}
	for _, key := range []string{"seat.code-reviewer.model.spec", "seat.architect.model.spec", "seat.nobody.model", "seat.nobody.model.spec", "seat.architect.claude-home", "seat.manager.claude-home"} {
		if err := a.Set(repo, key, "x"); err == nil {
			t.Errorf("Set %s: no error", key)
		}
	}
}

// TestPromptProfilesKeepPositionAndDuties: the profiles a run opens its prompt
// with name the position and the duties of the seat, for a writer, a reviewer
// and the doc seats, now that the profile data no longer repeats them.
func TestPromptProfilesKeepPositionAndDuties(t *testing.T) {
	isolateHome(t)
	for _, c := range []struct{ seat, position string }{{"code-writer", "Code Writer"}, {"doc-writer", "Doc Writer"}} {
		e := seatEnv(t)
		e.req.Seat = c.seat
		got, err := e.resolve(t)
		if err != nil {
			t.Fatal(err)
		}
		s, _ := e.p.Seat(c.seat)
		if !strings.HasPrefix(got.WriterProfile, "You are "+c.position+" on this team. Your duties: "+s.Duties+". ") {
			t.Errorf("%s writer profile = %q", c.seat, got.WriterProfile)
		}
		r, _ := e.p.Seat(e.p.ReviewerName(s))
		if !strings.HasPrefix(got.ReviewerProfile, "You are "+r.Position+" on this team. Your duties: "+r.Duties+". ") {
			t.Errorf("%s reviewer profile = %q", c.seat, got.ReviewerProfile)
		}
	}
}

// TestReservedPathsFollowTheSeat: a run in the code-writer seat reserves the
// paths of the doc-writer, whether --seat or the automatic choice picked it; a
// run in the doc-writer seat reserves nothing of its own.
func TestReservedPathsFollowTheSeat(t *testing.T) {
	isolateHome(t)
	docGlobs := []string{"README.md", "docs/**", "CHANGELOG.md", "SECURITY.md"}
	for _, c := range []struct {
		name, seat string
		scope      []string
		want       []flow.Reserved
	}{
		{"automatic code-writer", "", nil, []flow.Reserved{{Seat: "doc-writer", Globs: docGlobs}}},
		{"--seat code-writer", "code-writer", []string{"main.go"}, []flow.Reserved{{Seat: "doc-writer", Globs: docGlobs}}},
		{"doc-writer", "doc-writer", nil, nil},
	} {
		e := seatEnv(t)
		e.req.Seat, e.req.Scope = c.seat, c.scope
		got, err := e.resolve(t)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !reflect.DeepEqual(got.Reserved, c.want) {
			t.Errorf("%s: Reserved = %+v, want %+v", c.name, got.Reserved, c.want)
		}
	}
}
