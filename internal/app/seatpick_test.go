package app

import (
	"os"
	"path/filepath"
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
	}
	return e
}

// TestPickWriterSeat: the seat choice of D-139: --seat, one scope match, two
// matches refused, no scope, a seat that does not write, and an unknown seat.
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
	if !strings.HasPrefix(got.WriterProfile, "You are Doc Writer on this team.") {
		t.Errorf("writer profile = %q", got.WriterProfile)
	}
	if got.Reviewer.Harness != "codex" || got.Reviewer.Model != "gpt" {
		t.Errorf("reviewer = %+v, want the code-reviewer lane", got.Reviewer)
	}
	if !strings.HasPrefix(got.ReviewerProfile, "You are Code Reviewer on this team.") {
		t.Errorf("reviewer profile = %q", got.ReviewerProfile)
	}
}

// TestDocWriterRunWithTheReviewersModelIsRefused: the independence check stays
// per model, whichever seat writes.
func TestDocWriterRunWithTheReviewersModelIsRefused(t *testing.T) {
	isolateHome(t)
	e := seatEnv(t)
	e.req.Seat = "doc-writer"
	e.p.Seats["code-reviewer"] = config.SeatOverride{Harness: "claude", Model: "opus"}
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
	e.p.Seats["doc-reviewer"] = config.SeatOverride{Position: "Doc Reviewer", Duties: "reviews docs", Does: "review", Harness: "codex", Model: "gpt-doc"}
	o := e.p.Seats["doc-writer"]
	o.Reviewer = "doc-reviewer"
	e.p.Seats["doc-writer"] = o
	got, err := e.resolve(t)
	if err != nil {
		t.Fatal(err)
	}
	if got.Reviewer.Model != "gpt-doc" || !strings.HasPrefix(got.ReviewerProfile, "You are Doc Reviewer on this team.") {
		t.Errorf("reviewer = %+v, profile %q", got.Reviewer, got.ReviewerProfile)
	}
}

// TestSetKeysOfWriterSeats: the settings keys of a write seat, the tier model
// key included, are accepted for a built-in and for a project seat, and are
// refused for a seat that does not write or does not exist.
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
	for _, key := range []string{"seat.doc-writer.model.reviewed", "seat.test-writer.model", "seat.test-writer.model.spec", "seat.test-writer.claude-home", "seat.doc-writer.harness"} {
		value := "m"
		if strings.HasSuffix(key, "claude-home") {
			value = filepath.Join(repo, "home")
		}
		if err := a.Set(repo, key, value); err != nil {
			t.Errorf("Set %s: %v", key, err)
		}
	}
	for _, key := range []string{"seat.code-reviewer.model.spec", "seat.architect.model.spec", "seat.nobody.model", "seat.nobody.model.spec", "seat.code-reviewer.claude-home"} {
		if err := a.Set(repo, key, "x"); err == nil {
			t.Errorf("Set %s: no error", key)
		}
	}
}
