package flow

import (
	"context"
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/report"
)

const (
	fixMoveLine  = "lane writer fake/model-a -> fake/model-b: provider blocked (usage_limit_reached)"
	fixBlockStop = "waiting for the worker report failed: wait for report: provider error: usage_limit_reached"
)

// fixSite is one of the four places a fix round waits for the writer.
type fixSite struct {
	name    string
	review  bool // the fix of a blocking review, not of a failing gate
	restart bool // the round starts in a continue
}

var fixSites = []fixSite{
	{"gate fix", false, false}, {"review fix", true, false},
	{"gate fix of a continue", false, true}, {"review fix of a continue", true, true},
}

// livePanes answers a closed pane's state as herdr does: the pane is gone.
type livePanes struct{ *orderedHerdr }

func (h livePanes) PaneState(ctx context.Context, pane string) (herdr.PaneState, error) {
	if slices.Contains(h.closed, pane) {
		return herdr.PaneState{}, nil
	}
	return h.fakeHerdr.PaneState(ctx, pane)
}

// fixMove runs a task to the fix round of site, whose first blocks writer
// sessions hit a provider block; the next one files its report.
type fixMove struct {
	env
	h       *orderedHerdr
	site    fixSite
	blocks  int
	first   bool     // the first writing is blocked once, too
	fixes   []string // the prompts of the fix sessions
	blocked bool
	harness string   // the writer's
	home    string   // the writer's Claude home
	ids     []string // the session ids of the writer launches
	ctx     context.Context
}

func newFixMove(t *testing.T, site fixSite, blocks int) *fixMove {
	t.Helper()
	m := &fixMove{env: newEnv(t), site: site, blocks: blocks, harness: "fake", ctx: context.Background()}
	withWriterModel(&m.env)
	h := m.deps.Harnesses["fake"]
	h.SessionArgs = []string{"--session", "{session}"}
	m.deps.Harnesses["fake"] = h
	withOther(&m.env)
	blockRig(&m.env)
	m.h = useOrderedHerdr(&m.env)
	m.deps.Herdr = livePanes{m.h}
	block := APIRecord{ID: "e1", Status: 429, Code: moveBlockLabel}
	// The newest record of the worktree: in a fix round it is the reviewer's.
	m.deps.APIError = func(string, string) (APIRecord, bool, error) {
		return block, m.blocked || len(m.fixes) > 0, nil
	}
	m.deps.SessionAPIError = func(_, _, _, session string) (APIRecord, bool, error) {
		if len(m.ids) == 0 || session != m.ids[len(m.ids)-1] {
			t.Errorf("session read = %q, want the last of %q", session, m.ids)
		}
		return block, m.blocked, nil
	}
	m.deps.FailoverPick = moveAnswer(Lane{Harness: "fake", Model: moveTestNewLane, Effort: "low"}, moveTestHome)
	failed := site.review
	m.deps.TestRunner = func(context.Context, string, string) (string, error) {
		if !failed {
			failed = true
			return "x_test.go: boom", errors.New("exit status 1")
		}
		return "ok", nil
	}
	fix := func(prompt string) {
		m.fixes = append(m.fixes, prompt)
		if m.blocked = len(m.fixes) <= m.blocks; !m.blocked {
			_ = report.Write(m.reportDir, "T-1", "", "fixed it")
		}
	}
	m.herdr.onPrompt = fix
	m.herdr.onRun = func(_ string, argv []string) {
		if i := slices.Index(argv, "--session"); i > 0 {
			m.ids = append(m.ids, argv[i+1])
		}
		p := argv[len(argv)-1]
		switch {
		case strings.Contains(p, verificationMarker):
			_ = report.Write(m.reportDir, "T-1", "reviewer", verifyOK)
		case strings.Contains(p, reviewerMarker):
			text := okVerdict
			if site.review {
				text = blockVerdict
			}
			_ = report.Write(m.reportDir, "T-1", "reviewer", text)
		case strings.Contains(p, "fix the problems above") || strings.Contains(p, "found blocking problems"):
			fix(p)
		case m.first:
			m.first, m.blocked = false, true
		default:
			m.blocked = false
			_ = report.Write(m.reportDir, "T-1", "", "did the thing")
		}
	}
	return m
}

// start runs the task, or continues one that stopped before its fix round.
func (m *fixMove) start(t *testing.T) error {
	t.Helper()
	r := reviewedReq()
	r.Harness, r.Model, r.Effort, r.WriterClaudeHome = m.harness, "model-a", "high", m.home
	if !m.site.restart {
		_, err := Run(m.ctx, m.deps, m.repo, m.project, r)
		return err
	}
	id, _ := seedStopped(t, m.env, r)
	addCheckpoint(t, m.env, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: m.harness, Model: "model-a"})
	if m.site.review {
		reportID := addVerdict(t, m.env, id, "VERDICT: blocking: parse drops the last byte")
		addCheckpoint(t, m.env, id, checkpoint{Stage: "reviewed", SHA: "sha-1", ReportID: reportID, Harness: "other", Model: "rev-model", Effort: "high"})
		if err := report.Write(m.reportDir, id, "reviewer", blockVerdict); err != nil {
			t.Fatal(err)
		}
	}
	_, err := Continue(m.ctx, m.deps, m.repo, m.project, id, false)
	return err
}

// writerRuns lists the writer runs as model/status.
func (m *fixMove) writerRuns(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, r := range taskRuns(t, m.env, "T-1") {
		if r.Role == "code-writer" {
			out = append(out, r.Model+"/"+r.Status)
		}
	}
	return out
}

// wantPanesClosedOnce checks that every opened pane was closed, and once.
func (m *fixMove) wantPanesClosedOnce(t *testing.T) {
	t.Helper()
	var opened, closed []string
	for _, ev := range m.h.events {
		if pane, ok := strings.CutPrefix(ev, "open "); ok {
			opened = append(opened, pane)
		} else {
			closed = append(closed, strings.TrimPrefix(ev, "close "))
		}
	}
	slices.Sort(opened)
	slices.Sort(closed)
	if !slices.Equal(opened, closed) {
		t.Errorf("panes opened %q, closed %q; want each closed once", opened, closed)
	}
}

// TestFixWriterMovesToFailoverLane: a writer its provider stops in a fix round
// moves to the failover lane, which gets the same fix prompt in a new session,
// and the task goes on with that lane.
func TestFixWriterMovesToFailoverLane(t *testing.T) {
	for _, site := range fixSites {
		t.Run(site.name, func(t *testing.T) {
			m := newFixMove(t, site, 1)
			if err := m.start(t); err != nil {
				t.Fatalf("start: %v", err)
			}
			wantStatus(t, m.led, "T-1", "done")
			want := []string{"model-a/stopped", "model-b/done"}
			if !site.restart {
				want = append([]string{"model-a/done"}, want...)
			}
			if got := m.writerRuns(t); !slices.Equal(got, want) {
				t.Errorf("writer runs = %q, want %q", got, want)
			}
			if got := eventLines(t, m.led, "T-1", "lane"); !slices.Equal(got, []string{fixMoveLine}) {
				t.Errorf("lane events = %q, want %q", got, fixMoveLine)
			}
			if len(m.fixes) != 2 || !strings.HasPrefix(m.fixes[1], m.fixes[0]) || !strings.HasSuffix(m.fixes[1], strings.ReplaceAll(continueWriterNote, "%s", "sha-1")) {
				t.Errorf("fix prompts = %q, want the first one again with the note on the work left", m.fixes)
			}
			if r := storedRequest(t, m.env, "T-1"); r.Model != moveTestNewLane || r.WriterClaudeHome != moveTestHome {
				t.Errorf("stored writer = %s, home %q; want the new lane's", r.Model, r.WriterClaudeHome)
			}
			for _, cp := range checkpoints(t, m.led, "T-1") {
				if cp.Stage == "fixed" && (cp.Model != moveTestNewLane || cp.Effort != "low" || !cp.FixUsed) {
					t.Errorf("fixed checkpoint = %+v, want the new lane's", cp)
				}
			}
			if got := countStage(checkpoints(t, m.led, "T-1"), "fixed"); got != 1 {
				t.Errorf("fixed checkpoints = %d, want 1", got)
			}
			m.wantPanesClosedOnce(t)
			if i := slices.Index(m.h.events, "open pane-2"); site.restart && m.h.events[i-1] != "close pane-1" {
				t.Errorf("pane order = %q, want pane-1 closed before pane-2 opens", m.h.events)
			}
		})
		t.Run(site.name+"/writer with its own home", func(t *testing.T) {
			wantMoveFromOwnHome(t, site)
		})
	}
}

// wantMoveFromOwnHome moves a claude writer whose home the default activity
// source does not find.
func wantMoveFromOwnHome(t *testing.T, site fixSite) {
	t.Helper()
	m := newFixMove(t, site, 1)
	addClaudeHarness(&m.env)
	h := m.deps.Harnesses["claude"]
	h.SessionArgs = []string{"--session", "{session}"}
	m.deps.Harnesses["claude"] = h
	m.harness, m.home = "claude", "/profiles/writer"
	m.deps.WorkerTimeout = 5 * time.Minute // on the rig's stepped clock
	m.deps.FailoverPick = moveAnswer(Lane{Harness: "claude", Model: moveTestNewLane, Effort: "low"}, moveTestHome)
	m.deps.Activity = func(string, string) (time.Time, error) { return time.Time{}, errors.New("no session directory") }
	var homes []string
	m.deps.SessionActivity = func(home, _, _, _ string) (time.Time, bool, error) {
		homes = append(homes, home)
		return time.Time{}, true, nil
	}
	if err := m.start(t); err != nil {
		t.Fatalf("start: %v", err)
	}
	wantStatus(t, m.led, "T-1", "done")
	if got := slices.Compact(homes); len(got) == 0 || got[0] != m.home {
		t.Errorf("activity read in homes %q, want %q first", got, m.home)
	}
	if got := eventLines(t, m.led, "T-1", "lane"); len(got) != 1 {
		t.Errorf("lane events = %q, want one move", got)
	}
}

// TestFixWriterMoveStops: a fix round allows one move, a stop before, in or
// after it is written once, and only the moves themselves excuse a lane change.
func TestFixWriterMoveStops(t *testing.T) {
	for _, tc := range []struct {
		name, stage, cp, stored string
		moves                   []string
		refused                 bool
	}{
		{"the writer moved there", "written", "model-a", "model-b", []string{"model-a -> fake/model-b"}, false},
		{"the writer moved there twice", "tested", "model-a", "model-c", []string{"model-a -> fake/model-b", "model-b -> fake/model-c"}, false},
		{"the writer moved elsewhere", "written", "model-a", "model-c", []string{"model-a -> fake/model-b"}, true},
		{"a reviewer checkpoint", "reviewed", "model-a", "model-b", []string{"model-a -> fake/model-b"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := reviewedReq()
			r.Harness, r.Model = "fake", tc.stored
			r.Reviewer = Lane{Harness: "fake", Model: tc.stored}
			var events []ledger.Event
			for _, move := range tc.moves {
				events = append(events, ledger.Event{Kind: "lane", Line: "lane writer fake/" + move + ": provider blocked (x)"})
			}
			cp := checkpoint{Stage: tc.stage, Harness: "fake", Model: tc.cp}
			plan := planFromCheckpoint(ContinueInput{Request: r, Events: events}, cp)
			if got := strings.Contains(plan.Reason, "lane changed"); got != tc.refused {
				t.Errorf("reason = %q, want a lane refusal: %v", plan.Reason, tc.refused)
			}
		})
	}
	for _, tc := range []struct {
		name   string
		blocks int
		set    func(*fixMove)
		stop   string
		lanes  []string
		runs   []string // after the first writing of a run
	}{
		{"no list", 1, func(m *fixMove) { m.deps.FailoverPick = moveAnswer(Lane{}, "") }, fixBlockStop + "; worktree kept", nil, []string{"model-a/stopped"}},
		{"no pick", 1, func(m *fixMove) { m.deps.FailoverPick = nil }, fixBlockStop + "; worktree kept", nil, []string{"model-a/stopped"}},
		{"no session id", 1, func(m *fixMove) { withWriterModel(&m.env) }, fixBlockStop + "; worktree kept", nil, []string{"model-a/stopped"}},
		{"no session reader", 1, func(m *fixMove) { m.deps.SessionAPIError = nil }, fixBlockStop + "; worktree kept", nil, []string{"model-a/stopped"}},
		{"no report and no provider error", 1, func(m *fixMove) {
			m.deps.SessionAPIError = func(_, _, _, _ string) (APIRecord, bool, error) { return APIRecord{}, false, nil }
			m.deps.WorkerTimeout = 5 * time.Minute // on the rig's stepped clock
		}, "worker timeout after 5m0s", nil, []string{"model-a/stopped"}},
		{"cancelled at the block", 1, func(m *fixMove) {
			ctx, cancel := context.WithCancel(m.ctx)
			m.ctx = ctx
			read := m.deps.SessionAPIError
			m.deps.SessionAPIError = func(home, harness, dir, session string) (APIRecord, bool, error) {
				if m.blocked {
					cancel()
				}
				return read(home, harness, dir, session)
			}
		}, "", nil, []string{"model-a/stopped"}},
		{"no lane left", 1, func(m *fixMove) {
			m.deps.FailoverPick = moveAnswer(Lane{}, "", "fake/model-c passed over: 0 percent left")
		},
			fixBlockStop + "; no failover lane left; worktree kept", []string{"lane writer fake/model-c passed over: 0 percent left"}, []string{"model-a/stopped"}},
		{"blocked again after the move", 2, nil, fixBlockStop + "; worktree kept", []string{fixMoveLine}, []string{"model-a/stopped", "model-b/stopped"}},
		{"the list cannot be read", 1, func(m *fixMove) {
			m.deps.FailoverPick = func(context.Context, Request, Lane) (Failover, error) { return Failover{}, errors.New("bad list") }
		}, fixBlockStop + "; failover list not read: bad list; worktree kept", nil, []string{"model-a/stopped"}},
		{"the new session does not start", 1, func(m *fixMove) {
			pick := m.deps.FailoverPick
			m.deps.FailoverPick = func(ctx context.Context, r Request, l Lane) (Failover, error) {
				m.herdr.runErr = errors.New("no pty")
				return pick(ctx, r, l)
			}
		}, "start fix: no pty", []string{fixMoveLine}, []string{"model-a/stopped"}},
		{"the new agent does not show up", 1, func(m *fixMove) {
			pick := m.deps.FailoverPick
			m.deps.FailoverPick = func(ctx context.Context, r Request, l Lane) (Failover, error) {
				m.herdr.waitFails = func(int) error { return errors.New("no agent detected") }
				return pick(ctx, r, l)
			}
		}, "agent did not start after relaunch: no agent detected", []string{fixMoveLine}, []string{"model-a/stopped", "model-b/stopped"}},
	} {
		for _, site := range fixSites {
			t.Run(tc.name+"/"+site.name, func(t *testing.T) {
				m := newFixMove(t, site, tc.blocks)
				if tc.set != nil {
					tc.set(m)
				}
				if err := m.start(t); err == nil {
					t.Fatalf("start: want stop %q", tc.stop)
				}
				if got := eventLines(t, m.led, "T-1", "lane"); !slices.Equal(got, tc.lanes) {
					t.Errorf("lane events = %q, want %q", got, tc.lanes)
				}
				want := tc.runs
				if !site.restart {
					want = append([]string{"model-a/done"}, want...)
				}
				if got := m.writerRuns(t); !slices.Equal(got, want) {
					t.Errorf("writer runs = %q, want %q", got, want)
				}
				wantStatus(t, m.led, "T-1", "stopped")
				if esc := singleEscalate(t, m.env, "T-1"); !strings.HasPrefix(esc, tc.stop) {
					t.Errorf("escalate = %q, want %q", esc, tc.stop)
				}
				m.wantPanesClosedOnce(t)
				if cp, _, err := lastCheckpoint(m.led, "T-1"); err != nil || !cp.FixUsed {
					t.Errorf("last checkpoint = %+v, %v; want the round marked as used", cp, err)
				}
				// The round is used, and the move is no lane change to decide on.
				refusal := "stopped inside the fix stage"
				if m.ctx.Err() != nil {
					refusal = "the last stop was not an outside cause"
				}
				if _, err := Continue(context.Background(), m.deps, m.repo, m.project, "T-1", true); err == nil || !strings.Contains(err.Error(), refusal) {
					t.Errorf("Continue after the stop: %v, want %q", err, refusal)
				}
			})
		}
	}
}

// TestFixWriterMovesAfterAnEarlierMove: each writing stage has a move of its own.
func TestFixWriterMovesAfterAnEarlierMove(t *testing.T) {
	for _, site := range fixSites[:2] {
		t.Run(site.name, func(t *testing.T) {
			m := newFixMove(t, site, 1)
			m.first = true
			m.deps.FailoverPick = func(_ context.Context, _ Request, stopped Lane) (Failover, error) {
				next := map[string]string{"model-a": "model-b", "model-b": "model-c"}[stopped.Model]
				return Failover{Lane: Lane{Harness: "fake", Model: next}}, nil
			}
			if err := m.start(t); err != nil {
				t.Fatalf("Run: %v", err)
			}
			want := []string{fixMoveLine, "lane writer fake/model-b -> fake/model-c: provider blocked (usage_limit_reached)"}
			if got := eventLines(t, m.led, "T-1", "lane"); !slices.Equal(got, want) {
				t.Errorf("lane events = %q, want %q", got, want)
			}
			if got, want := m.writerRuns(t), []string{"model-a/stopped", "model-b/done", "model-b/stopped", "model-c/done"}; !slices.Equal(got, want) {
				t.Errorf("writer runs = %q, want %q", got, want)
			}
		})
	}
}

// TestFixWriterReadsOwnSession: the wait of a fix round reads the session the
// writer was launched with, so a reviewer's error never moves or stops it.
func TestFixWriterReadsOwnSession(t *testing.T) {
	for _, site := range fixSites {
		t.Run(site.name, func(t *testing.T) {
			m := newFixMove(t, site, 0)
			if site.restart {
				run := m.herdr.onRun
				m.herdr.onRun = func(pane string, argv []string) {
					if len(m.ids) > 0 || !slices.Contains(argv, "--session") {
						run(pane, argv)
						return
					}
					m.ids, m.fixes = append(m.ids, argv[slices.Index(argv, "--session")+1]), []string{"held"}
				}
			}
			m.herdr.onPrompt = func(prompt string) { m.fixes = append(m.fixes, prompt) }
			reads := 0
			m.deps.SessionAPIError = func(_, _, _, session string) (APIRecord, bool, error) {
				if session != m.ids[0] {
					t.Errorf("session read = %q, want %q", session, m.ids[0])
				}
				runs := taskRuns(t, m.env, "T-1")
				last := runs[len(runs)-1]
				if v, ok, err := m.led.Setting(ledger.RunSessionKey(last.ID)); err != nil || !ok || v != m.ids[0] {
					t.Errorf("session of the fix run = %q, %v, %v; want %q", v, ok, err, m.ids[0])
				}
				if reads++; reads == 3 {
					_ = report.Write(m.reportDir, "T-1", "", "fixed it")
				}
				return APIRecord{}, false, nil
			}
			if err := m.start(t); err != nil {
				t.Fatalf("start: %v", err)
			}
			if reads < 3 {
				t.Errorf("session reads = %d, want 3", reads)
			}
			if got := eventLines(t, m.led, "T-1", "lane"); len(got) != 0 {
				t.Errorf("lane events = %q, want no move", got)
			}
			for _, run := range taskRuns(t, m.env, "T-1") {
				if _, ok, err := m.led.Setting(ledger.RunSessionKey(run.ID)); err != nil || ok {
					t.Errorf("session of the ended run %d: %v, %v; want none", run.ID, ok, err)
				}
			}
		})
	}
}

// TestMovedFixWriterWithoutSessionID: the lane a fix writer moved to takes no
// session id. The newest error of the worktree may be the stopped writer's, so
// none is read.
func TestMovedFixWriterWithoutSessionID(t *testing.T) {
	m := newFixMove(t, fixSites[0], 1)
	h := m.deps.Harnesses["fake"]
	h.SessionArgs = nil
	m.deps.Harnesses["plain"] = h
	m.deps.FailoverPick = moveAnswer(Lane{Harness: "plain", Model: moveTestNewLane}, "")
	run := m.herdr.onRun
	m.herdr.onRun = func(pane string, argv []string) {
		if !strings.Contains(argv[len(argv)-1], "fix the problems above") {
			run(pane, argv)
			return
		}
		m.fixes, m.blocked = append(m.fixes, "moved"), false
	}
	m.reportAfter(3, func() bool { return len(m.fixes) == 2 })
	if err := m.start(t); err != nil {
		t.Fatalf("start: %v", err)
	}
	if got := m.writerRuns(t); !slices.Equal(got, []string{"model-a/done", "model-a/stopped", "model-b/done"}) {
		t.Errorf("writer runs = %q, want the fix done on the new lane", got)
	}
}

// reportAfter files the writer's report at the n-th guard check for which when
// holds, so the wait reads its sources first.
func (m *fixMove) reportAfter(n int, when func() bool) {
	m.deps.Activity = func(string, string) (time.Time, error) {
		if when() {
			if n--; n == 0 {
				_ = report.Write(m.reportDir, "T-1", "", "did it")
			}
		}
		return time.Now().Add(24 * time.Hour), nil // ahead of the rig's stepped clock
	}
}

// TestMovedWriterReadsOwnSession: the wait after a move in the first writing
// reads the new session, not the newest record or one found by its start time.
func TestMovedWriterReadsOwnSession(t *testing.T) {
	m := newFixMove(t, fixSites[0], 0)
	m.first = true
	run := m.herdr.onRun
	m.herdr.onRun = func(pane string, argv []string) {
		i := slices.Index(argv, "--session")
		if m.first || i < 0 {
			run(pane, argv)
			return
		}
		m.ids, m.blocked = append(m.ids, argv[i+1]), false
	}
	m.reportAfter(3, func() bool { return len(m.ids) == 2 })
	m.deps.WriterAPIErrorSince = func(_, _, _ string, _ time.Time) (APIRecord, bool, error) {
		t.Error("the moved writer's session was looked up by its start time")
		return APIRecord{}, false, nil
	}
	reads, check := 0, m.deps.SessionAPIError
	m.deps.SessionAPIError = func(home, harness, dir, session string) (APIRecord, bool, error) {
		reads++
		return check(home, harness, dir, session)
	}
	if err := m.start(t); err != nil {
		t.Fatalf("start: %v", err)
	}
	if reads == 0 {
		t.Error("the moved writer's session was never read")
	}
}

// TestWatchSessionActivity: the newest of the two activity sources counts, and
// one that fails or finds no file leaves the answer to the other.
func TestWatchSessionActivity(t *testing.T) {
	old, late, gone := time.Unix(100, 0), time.Unix(200, 0), errors.New("no directory")
	for _, tc := range []struct {
		name        string
		at, own     time.Time
		err, ownErr error
		noFile      bool
		want        time.Time
		wantErr     error
	}{
		{"own is newer", old, late, nil, nil, false, late, nil},
		{"another session of the pane is newer", late, old, nil, nil, false, late, nil},
		{"only own is found", time.Time{}, old, gone, nil, false, old, nil},
		{"own has no file", old, time.Time{}, nil, nil, true, old, nil},
		{"own cannot be read", old, time.Time{}, nil, gone, false, old, nil},
		{"none is found", time.Time{}, time.Time{}, gone, nil, true, time.Time{}, gone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := Deps{
				SessionAPIError: func(_, _, _, _ string) (APIRecord, bool, error) { return APIRecord{}, false, nil },
				SessionActivity: func(_, _, _, _ string) (time.Time, bool, error) { return tc.own, !tc.noFile, tc.ownErr },
			}
			w := watched{activity: func(string, string) (time.Time, error) { return tc.at, tc.err }}
			if !(&taskState{session: "own"}).watchSession(d, &w) {
				t.Fatal("watchSession = false, want the session watched")
			}
			if got, err := w.activity("claude", "/w"); !got.Equal(tc.want) || !errors.Is(err, tc.wantErr) {
				t.Errorf("activity = %v, %v; want %v, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}

// TestWriterSessionID: every launch of a writer has a new session id, the
// relaunch of an agent that did not start included, and the run holds the id of
// the session it works in.
func TestWriterSessionID(t *testing.T) {
	uuid := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	for name, launches := range map[string]int{"started": 1, "relaunched": 2} {
		t.Run(name, func(t *testing.T) {
			m := newFixMove(t, fixSites[0], 0)
			m.herdr.waitFails = func(n int) error {
				if n < launches {
					return errors.New("no agent detected")
				}
				return nil
			}
			m.herdr.onRun = func(_ string, argv []string) {
				m.ids = append(m.ids, argv[slices.Index(argv, "--session")+1])
			}
			task := &taskState{id: "T-1", dir: m.repo, runs: newRunBook(m.led), req: Request{Harness: "fake", Model: "model-a"}}
			if _, err := m.led.NewTask("a task", "one-shot", "t/1-x"); err != nil {
				t.Fatal(err)
			}
			if _, err := task.startWriter(context.Background(), m.deps, workerSession{prompt: "do it", label: "worker"}); err != nil {
				t.Fatalf("startWriter: %v", err)
			}
			if len(m.ids) != launches || m.ids[0] == m.ids[len(m.ids)-1] && launches > 1 {
				t.Fatalf("session ids = %q, want %d different ones", m.ids, launches)
			}
			last := m.ids[launches-1]
			if !uuid.MatchString(last) {
				t.Errorf("session id = %q, want a version 4 UUID", last)
			}
			if v, _, err := m.led.Setting(ledger.RunSessionKey(task.run)); err != nil || v != last || task.session != last {
				t.Errorf("session = %q, recorded %q, %v; want %q", task.session, v, err, last)
			}
			wantPane := "pane-1"
			if launches == 2 {
				wantPane = "pane-2"
			}
			runs, err := m.led.Runs("T-1")
			if err != nil {
				t.Fatal(err)
			}
			if len(runs) != 1 || runs[0].Pane != wantPane || task.pane != wantPane {
				t.Errorf("run pane = %+v, task pane = %q; want live pane %q", runs, task.pane, wantPane)
			}
		})
	}
}

// TestResumedFixWriterReadsOwnSession: a resume takes the session and the home
// from the run it adopts, and a fix round after it reads that session too.
func TestResumedFixWriterReadsOwnSession(t *testing.T) {
	m := newFixMove(t, fixSites[0], 0)
	deadClient(&m.env)
	addClaudeHarness(&m.env)
	r := resumeRequest()
	r.Harness, r.Model, r.WriterActor, r.WriterClaudeHome = "claude", "model-a", "", ""
	id, err := m.led.NewTask(r.Title, r.tier(), "t/1-resume-me")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(resumeDir(m.env), 0o755); err != nil {
		t.Fatal(err)
	}
	run, err := m.led.StartRun(id, seatWriter, "claude", "model-a", "pane-1", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{
		m.led.SetTaskRequest(id, mustJSON(t, r), resumeDir(m.env)),
		m.led.SetClientPID(id, 100),
		m.led.SetSetting(ledger.RunClaudeHomeKey(run), "/profiles/writer"),
		m.led.SetSetting(ledger.RunSessionKey(run), "own"),
		m.led.SetStatus(id, "working"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	addCheckpoint(t, m.env, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "claude", Model: "model-a"})
	m.deps.PID = func() int { return 777 }
	m.herdr.onPrompt = func(prompt string) { m.fixes = append(m.fixes, prompt) }
	// The default search does not find the writer's home.
	m.deps.Activity = func(string, string) (time.Time, error) { return time.Time{}, errors.New("no session directory") }
	m.deps.SessionActivity = func(string, string, string, string) (time.Time, bool, error) {
		return time.Now().Add(24 * time.Hour), true, nil // ahead of the rig's stepped clock
	}
	reads := map[int]int{} // by fix round
	m.deps.SessionAPIError = func(home, _, _, session string) (APIRecord, bool, error) {
		if home != "/profiles/writer" || session != "own" {
			t.Errorf("read session %q in %q, want the adopted run's", session, home)
		}
		runs := taskRuns(t, m.env, id)
		if v, _, err := m.led.Setting(ledger.RunClaudeHomeKey(runs[len(runs)-1].ID)); err != nil || v != home {
			t.Errorf("home of the run that is waited for = %q, %v; want %q", v, err, home)
		}
		if reads[len(m.fixes)]++; reads[len(m.fixes)] == 2 {
			_ = report.Write(m.reportDir, id, "", "did it")
		}
		return APIRecord{}, false, nil
	}
	if _, err := Resume(context.Background(), m.deps, m.repo, m.project, id); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if reads[0] != 2 || reads[1] != 2 {
		t.Errorf("session reads by round = %v, want 2 in the resumed wait and 2 in the fix round", reads)
	}
}

// TestFixWriterStaysWhenCancelled: a run cancelled as its writer's provider
// block arrives picks no lane.
func TestFixWriterStaysWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	e := newEnv(t)
	e.deps.FailoverPick = func(context.Context, Request, Lane) (Failover, error) {
		t.Error("a lane was picked for a cancelled run")
		return Failover{}, nil
	}
	task := &taskState{id: "T-1"}
	if moved, err := task.moveFix(ctx, e.deps, providerBlock{label: moveBlockLabel}, "fix it"); moved || err != nil {
		t.Errorf("moveFix = %v, %v; want no move and no error", moved, err)
	}
}
