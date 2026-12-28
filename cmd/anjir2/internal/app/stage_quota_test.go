package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// openOfPrefix lists the open decisions of l whose question starts with prefix.
func openOfPrefix(t *testing.T, l *ledger.Ledger, prefix string) []ledger.Decision {
	t.Helper()
	ds, err := l.Decisions()
	if err != nil {
		t.Fatalf("Decisions: %v", err)
	}
	var out []ledger.Decision
	for _, d := range ds {
		if d.Open && strings.HasPrefix(d.Question, prefix) {
			out = append(out, d)
		}
	}
	return out
}

// TestStageQuotaJudge: a round is judged by the continue's rule. A lane at or
// above its ask line runs, an unchecked or unreadable lane runs, and a lane
// under its line with no yes opens one decision that the next call reuses. The
// run's --quota-ok answer drops the line to 0, and 0 percent stops without a
// question.
func TestStageQuotaJudge(t *testing.T) {
	useUserNotifier(t, &fakeUserNotifier{}, &noticeSender{})
	l := boardTestLedger(t)
	fake := &homeTable{quotaTable: newQuotaTable(map[string]int{"codex/rev": 80}, nil)}
	var stderr bytes.Buffer
	a := New(Opts{Stderr: &stderr, Quota: fake})
	id := storedQuotaTask(t, l, flow.Request{
		Title: "Stage", Prompt: "work", Tier: flow.TierReviewed,
		Reviewer: flow.Lane{Harness: "codex", Model: "rev"}, ReviewerSeat: "code-reviewer",
	})
	check := a.stageQuota("", l, config.Project{})
	lane := flow.Lane{Harness: "codex", Model: "rev"}
	ctx := context.Background()
	prefix := continueQuotaPrefix(id) + " the review round:"

	if err := check(ctx, id, "review", lane); err != nil {
		t.Fatalf("at 80: %v, want the round to run", err)
	}
	if got := openOfPrefix(t, l, prefix); len(got) != 0 {
		t.Fatalf("at 80: open decisions = %+v, want none", got)
	}

	// A lane no reader answers is unchecked: the round runs.
	fake.percent = map[string]int{}
	if err := check(ctx, id, "review", lane); err != nil {
		t.Fatalf("unchecked: %v, want the round to run", err)
	}

	// An unreadable lane warns once and runs; its second read stays quiet.
	fake.fails = map[string]error{"codex/rev": errors.New("boom")}
	for i := 0; i < 2; i++ {
		if err := check(ctx, id, "review", lane); err != nil {
			t.Fatalf("unreadable: %v, want the round to run", err)
		}
	}
	if got := strings.Count(stderr.String(), "codex/rev: quota unreadable, launching anyway: boom"); got != 1 {
		t.Fatalf("stderr = %q, want one unreadable warning", stderr.String())
	}

	// Under the line with no yes: one open decision, reused by the next call.
	fake.fails = nil
	fake.percent = map[string]int{"codex/rev": 5}
	err := check(ctx, id, "review", lane)
	if err == nil {
		t.Fatal("at 5: want the round to stop")
	}
	for _, want := range []string{
		"the review round's lane codex/rev has 5 percent left, under its ask line 10",
		"waiting on D-1",
		"continue " + id + " again with --quota-ok D-1",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("at 5: err = %q, want %q", err, want)
		}
	}
	ds := openOfPrefix(t, l, prefix)
	if len(ds) != 1 {
		t.Fatalf("at 5: open decisions = %+v, want one", ds)
	}
	for _, want := range []string{"codex/rev 5 percent left", "(ask line 10)", "launch it anyway?"} {
		if !strings.Contains(ds[0].Question, want) {
			t.Errorf("question = %q, want %q", ds[0].Question, want)
		}
	}
	if err := check(ctx, id, "review", lane); err == nil || !strings.Contains(err.Error(), "waiting on D-1") {
		t.Fatalf("second at 5: err = %v, want the same D-1", err)
	}
	if got := openOfPrefix(t, l, prefix); len(got) != 1 {
		t.Fatalf("second at 5: open decisions = %+v, want the one", got)
	}

	// The run carries the user's yes: its rounds are not asked again.
	a.quotaOK = 1
	if err := check(ctx, id, "review", lane); err != nil {
		t.Fatalf("at 5 with the yes: %v, want the round to run", err)
	}

	// A lane with no quota left stops without a question.
	a.quotaOK = 0
	fake.percent = map[string]int{"codex/rev": 0}
	err = check(ctx, id, "review", lane)
	if err == nil || !strings.Contains(err.Error(), "the review round's lane codex/rev has 0 percent left; continue after its reset; this run keeps the account it started with, and after an account switch only a new anjir2 command uses the new one") {
		t.Fatalf("at 0: err = %v, want the empty stop", err)
	}
	if got := openOfPrefix(t, l, prefix); len(got) != 1 {
		t.Fatalf("at 0: open decisions = %+v, want no new one", got)
	}
}

// TestStageQuotaReadsReviewerSeatHome: every round's check reads with the run's
// reviewer seat home, the one the round's pane launches with.
func TestStageQuotaReadsReviewerSeatHome(t *testing.T) {
	l := boardTestLedger(t)
	fake := &homeTable{quotaTable: newQuotaTable(map[string]int{"codex/rev": 80}, nil)}
	a := New(Opts{Stderr: io.Discard, Quota: fake})
	p := config.Project{}
	if err := l.SetSetting("seat.code-reviewer.claude-home", "/profiles/r"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	id := storedQuotaTask(t, l, flow.Request{
		Title: "Stage", Prompt: "work", Tier: flow.TierReviewed, ReviewerSeat: "code-reviewer",
	})
	check := a.stageQuota("", l, p)
	lane := flow.Lane{Harness: "codex", Model: "rev"}
	ctx := context.Background()

	for _, stage := range []string{"brief", "review", "verification"} {
		if err := check(ctx, id, stage, lane); err != nil {
			t.Fatalf("%s: %v", stage, err)
		}
	}
	got := homesOf(fake, "codex/rev")
	if len(got) != 3 || got[0] != "/profiles/r" || got[1] != "/profiles/r" || got[2] != "/profiles/r" {
		t.Fatalf("homes = %v, want the reviewer seat's home on every round", got)
	}

	// A stored request without a ReviewerSeat reads the home of the seat the
	// flow resolves for its writer seat.
	fake.lanes, fake.homes = nil, nil
	if err := l.SetSetting("seat.doc-reviewer.claude-home", "/profiles/d"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	id = storedQuotaTask(t, l, flow.Request{
		Title: "Stage", Prompt: "work", Tier: flow.TierReviewed, Seat: "doc-writer",
	})
	if err := check(ctx, id, "review", lane); err != nil {
		t.Fatalf("fallback seat: %v", err)
	}
	if got := homesOf(fake, "codex/rev"); len(got) != 1 || got[0] != "/profiles/d" {
		t.Fatalf("homes = %v, want the doc-reviewer home", got)
	}
}

// TestStageQuotaReadsFresh: every check reads through a fresh built-in reader,
// so a round can stop after the launch read memoized its own value.
func TestStageQuotaReadsFresh(t *testing.T) {
	useUserNotifier(t, &fakeUserNotifier{}, &noticeSender{})
	home := t.TempDir()
	auth := filepath.Join(home, ".codex", "auth.json")
	if err := os.MkdirAll(filepath.Dir(auth), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(auth, []byte(`{"tokens":{"access_token":"c-test"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	readAt := time.Date(2026, 11, 22, 4, 0, 0, 0, time.UTC)
	var stderr bytes.Buffer
	used, fetches, source := 20, 0, "api"
	b := builtinFor(home, quota.Settings{}, &stderr)
	b.Now = func() time.Time { return readAt }
	b.Fetchers = map[string]quota.Fetcher{"openai": func(context.Context, quota.Credential) ([]quota.Line, error) {
		fetches++
		return []quota.Line{
			{Lane: "openai", Window: "5h", UsedPct: float64(used), HasUsedPct: true, ReadAt: readAt, Resets: readAt.Add(time.Hour), Source: source},
		}, nil
	}}
	d := &defaultQuota{home: home, stderr: &stderr}
	d.once.Do(func() { d.reader = b })

	l := boardTestLedger(t)
	id := storedQuotaTask(t, l, flow.Request{
		Title: "Stage", Prompt: "work", Tier: flow.TierReviewed,
		Reviewer: flow.Lane{Harness: "codex", Model: "gpt-6.1-sol"},
	})
	a := New(Opts{Stderr: &stderr, BuiltinQuota: d})
	check := a.stageQuota("", l, config.Project{})
	ctx := context.Background()
	lane := flow.Lane{Harness: "codex", Model: "gpt-6.1-sol"}

	// The launch read memoizes its own value for the life of the process.
	if r, checked, err := d.Read(ctx, lane); err != nil || !checked || r.Percent != 80 {
		t.Fatalf("launch read = %+v checked %v err %v, want 80 percent", r, checked, err)
	}
	if fetches != 1 {
		t.Fatalf("fetches = %d after the launch read, want 1", fetches)
	}

	// A round check is a new read of the provider.
	if err := check(ctx, id, "review", lane); err != nil {
		t.Fatalf("review at 80: %v, want the round to run", err)
	}
	if fetches != 2 {
		t.Fatalf("fetches = %d after the review check, want 2", fetches)
	}

	// The launch reader still answers from its memo.
	used = 95
	if r, _, err := d.Read(ctx, lane); err != nil || r.Percent != 80 {
		t.Fatalf("second launch read = %+v err %v, want the memoized 80", r, err)
	}
	if fetches != 2 {
		t.Fatalf("fetches = %d after the memoized read, want 2", fetches)
	}

	// The next round reads 5 percent and stops.
	err := check(ctx, id, "verification", lane)
	if err == nil {
		t.Fatal("verification at 5: want the round to stop")
	}
	if want := "the verification round's lane codex/gpt-6.1-sol has 5 percent left, under its ask line 10"; !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %q, want %q", err, want)
	}
	if fetches != 3 {
		t.Fatalf("fetches = %d after the verification check, want 3", fetches)
	}

	// The memoized 80 percent and a rollout can both predate a stored provider
	// block, so neither may clear it.
	laneQuota := a.laneQuota(l, config.Project{})
	for _, c := range []struct {
		used    int
		source  string
		percent int
		ok      bool
	}{{100, "api", 0, false}, {40, "api", 60, true}, {40, "rollout", 0, false}} {
		used, source = c.used, c.source
		if percent, ok := laneQuota(ctx, id, lane); percent != c.percent || ok != c.ok {
			t.Errorf("lane quota at %d used from %s = %d, %v; want %d, %v", c.used, c.source, percent, ok, c.percent, c.ok)
		}
	}

	// A lane a review round may go back to must not be under its ask line of 10;
	// an answer that opens the ask line still leaves a lane at 0 percent.
	laneReturn := a.laneReturn(l, config.Project{})
	for _, c := range []struct {
		used    int
		source  string
		quotaOK int64
		ok      bool
	}{{90, "api", 0, true}, {91, "api", 0, false}, {91, "api", 7, true}, {100, "api", 7, false}, {40, "rollout", 0, false}} {
		used, source, a.quotaOK = c.used, c.source, c.quotaOK
		if percent, ok := laneReturn(ctx, id, lane); ok != c.ok || ok && percent != 100-c.used {
			t.Errorf("lane return at %d used from %s with answer %d = %d, %v; want ok %v", c.used, c.source, c.quotaOK, percent, ok, c.ok)
		}
	}
}

// TestStageQuotaEmptyIsTheFlowError: the 0 percent stop wraps flow.ErrLaneEmpty
// and keeps its whole text; the under-line open question and the refused login
// do not match the flow value.
func TestStageQuotaEmptyIsTheFlowError(t *testing.T) {
	useUserNotifier(t, &fakeUserNotifier{}, &noticeSender{})
	l := boardTestLedger(t)
	fake := &homeTable{quotaTable: newQuotaTable(map[string]int{"codex/rev": 0}, map[string]error{"codex/own": refusedLogin(401)})}
	a := New(Opts{Stderr: &bytes.Buffer{}, Quota: fake})
	id := storedQuotaTask(t, l, flow.Request{
		Title: "Stage", Prompt: "work", Tier: flow.TierReviewed,
		Reviewer: flow.Lane{Harness: "codex", Model: "rev"}, ReviewerSeat: "code-reviewer",
	})
	check := a.stageQuota("", l, config.Project{})
	ctx := context.Background()

	err := check(ctx, id, "review", flow.Lane{Harness: "codex", Model: "rev"})
	if err == nil || !errors.Is(err, flow.ErrLaneEmpty) {
		t.Fatalf("at 0: err = %v, want flow.ErrLaneEmpty", err)
	}
	if want := "the review round's lane codex/rev has 0 percent left; continue after its reset; this run keeps the account it started with, and after an account switch only a new anjir2 command uses the new one"; !strings.Contains(err.Error(), want) {
		t.Fatalf("at 0: err = %q, want %q", err, want)
	}

	fake.percent = map[string]int{"codex/rev": 5}
	err = check(ctx, id, "review", flow.Lane{Harness: "codex", Model: "rev"})
	if err == nil || errors.Is(err, flow.ErrLaneEmpty) {
		t.Fatalf("at 5: err = %v, want the open question and not flow.ErrLaneEmpty", err)
	}

	err = check(ctx, id, "review", flow.Lane{Harness: "codex", Model: "own"})
	if err == nil || errors.Is(err, flow.ErrLaneEmpty) || !strings.Contains(err.Error(), "not logged in (HTTP 401)") {
		t.Fatalf("refused: err = %v, want the refused stop and not flow.ErrLaneEmpty", err)
	}
}
