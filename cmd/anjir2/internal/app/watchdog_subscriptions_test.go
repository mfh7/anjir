package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

var subNow = time.Date(2027, 1, 2, 3, 0, 0, 0, time.UTC)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type subNotifier struct {
	calls       int
	sent, panes []string
	errs        []error
}

func (n *subNotifier) Notify(_ context.Context, _, pane, text string) error {
	n.calls++
	n.sent, n.panes = append(n.sent, text), append(n.panes, pane)
	if len(n.errs) == 0 {
		return nil
	}
	err := n.errs[0]
	n.errs = n.errs[1:]
	return err
}

type subEnv struct {
	home, repo string
	l          *ledger.Ledger
	p          config.Project
	b          *quota.Builtin
	calls      atomic.Int64
}

func subActiveZai(_ context.Context, c quota.Credential) ([]quota.Line, error) {
	return []quota.Line{{Lane: "zai", Account: c.Account, Window: "5h", Used: 10, Limit: 100, HasUsed: true, Resets: subNow.Add(time.Hour), ReadAt: subNow, Source: "api"}}, nil
}

func newSubEnv(t *testing.T, project string, fetch func(context.Context, quota.Credential) ([]quota.Line, error)) *subEnv {
	t.Helper()
	home := t.TempDir()
	repo := suRepo(t, home, project)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	p, err := config.Load(repo)
	must(t, err)
	l := svLedger(t, repo, map[string]string{managerPaneKey: "mgr"})
	tok := filepath.Join(home, "tok.json")
	must(t, os.WriteFile(tok, []byte(`{"access":"t"}`), 0o600))
	e := &subEnv{home: home, repo: repo, l: l, p: p}
	e.b = &quota.Builtin{
		Settings: quota.Settings{Credentials: map[string]map[string]quota.CredentialSource{"zai": {"pi": {File: tok, Token: "access"}}}},
		Sources:  quota.DefaultSources(home),
		Fetchers: map[string]quota.Fetcher{"zai": func(ctx context.Context, c quota.Credential) ([]quota.Line, error) {
			e.calls.Add(1)
			if fetch != nil {
				return fetch(ctx, c)
			}
			return subActiveZai(ctx, c)
		}},
		Getenv: func(string) string { return "t" },
		Now:    func() time.Time { return subNow },
	}
	return e
}

func (e *subEnv) set(t *testing.T, k, v string) { t.Helper(); must(t, e.l.SetSetting(k, v)) }
func (e *subEnv) state() quota.SubscriptionState {
	raw, _, _ := e.l.Setting(subscriptionStateKey)
	return quota.DecodeSubscriptionState(raw)
}

func (e *subEnv) store(t *testing.T, st quota.SubscriptionState) string {
	t.Helper()
	raw, err := quota.EncodeSubscriptionState(st)
	must(t, err)
	e.set(t, subscriptionStateKey, raw)
	return raw
}

func (e *subEnv) none(t *testing.T) {
	t.Helper()
	if _, ok, _ := e.l.Setting(subscriptionStateKey); ok {
		t.Fatal("state stored")
	}
}

func (e *subEnv) worker(n *subNotifier, dry, once bool) *subscriptionWorker {
	return newSubscriptionWorker(e.l, e.p, e.b, e.home, n, dry, once)
}

func subWait(t *testing.T, w *subscriptionWorker) {
	t.Helper()
	for i := 0; i < 30000 && w.reads != nil && len(w.reads) == 0; i++ {
		time.Sleep(time.Millisecond)
	}
	if w.reads != nil && len(w.reads) == 0 {
		t.Fatal("read result not ready")
	}
}

func subCalls(t *testing.T, e *subEnv, want int64) {
	t.Helper()
	for i := 0; i < 30000 && e.calls.Load() < want; i++ {
		time.Sleep(time.Millisecond)
	}
	if e.calls.Load() < want {
		t.Fatalf("fetch calls = %d, want %d", e.calls.Load(), want)
	}
}

func readAndJudge(t *testing.T, w *subscriptionWorker, now time.Time) error {
	t.Helper()
	if err := w.Tick(context.Background(), now); err != nil {
		return err
	}
	subWait(t, w)
	return w.Tick(context.Background(), now)
}

func subNoticeMessage() string {
	return quota.SubscriptionNoticeHeader + "\n" + `account not used: zai pi: add { harness = "pi", model = "zai/<model>" } to .anjir2/project.toml`
}

func TestSubscriptionWorker(t *testing.T) {
	ctx := context.Background()
	t.Run("slow read does not hold the tick and no second read while one runs", func(t *testing.T) {
		block := make(chan struct{})
		e := newSubEnv(t, "", func(ctx context.Context, c quota.Credential) ([]quota.Line, error) {
			<-block
			return subActiveZai(ctx, c)
		})
		n := &subNotifier{}
		w := e.worker(n, false, false)
		if err := w.Tick(ctx, subNow); err != nil {
			t.Fatalf("Tick failed: %v", err)
		}
		subCalls(t, e, 1)
		if err := w.Tick(ctx, subNow.Add(2*time.Hour)); err != nil || e.calls.Load() != 1 {
			t.Fatalf("calls = %d err = %v", e.calls.Load(), err)
		}
		close(block)
		subWait(t, w)
		if err := w.Tick(ctx, subNow.Add(2*time.Hour)); err != nil || n.calls != 1 || n.sent[0] != subNoticeMessage() {
			t.Fatalf("err = %v sent = %q", err, n.sent)
		}
	})
	t.Run("restart within 10 minutes waits for the hour; future is not recent", func(t *testing.T) {
		for _, tc := range []struct {
			at, now time.Time
			read    bool
		}{
			{subNow.Add(-2 * time.Minute), subNow, false},
			{subNow.Add(-2 * time.Minute), subNow.Add(58 * time.Minute), true},
			{subNow.Add(5 * time.Minute), subNow, true},
		} {
			e := newSubEnv(t, "", nil)
			e.store(t, quota.SubscriptionState{ReadAt: tc.at})
			w := e.worker(&subNotifier{}, false, false)
			must(t, w.Tick(ctx, tc.now))
			if !tc.read && (e.calls.Load() != 0 || w.inFlight) {
				t.Fatal("read started within 10 minutes")
			}
			if tc.read {
				subCalls(t, e, 1)
				subWait(t, w)
			}
		}
		e := newSubEnv(t, "", nil)
		e.store(t, quota.SubscriptionState{ReadAt: subNow.Add(-2 * time.Minute)})
		w := e.worker(&subNotifier{}, false, false)
		for i := 0; i < 58; i++ {
			must(t, w.Tick(ctx, subNow.Add(time.Duration(i)*time.Minute)))
			if e.calls.Load() != 0 || w.inFlight {
				t.Fatalf("read started %d minutes after the stored read, want 60", i+2)
			}
		}
		must(t, w.Tick(ctx, subNow.Add(58*time.Minute)))
		subCalls(t, e, 1)
		subWait(t, w)
	})
	t.Run("time limit discards the read with a warning", func(t *testing.T) {
		e := newSubEnv(t, "", func(ctx context.Context, _ quota.Credential) ([]quota.Line, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		})
		n := &subNotifier{}
		w := e.worker(n, false, false)
		w.readTimeout = 20 * time.Millisecond
		must(t, w.Tick(ctx, subNow))
		subWait(t, w)
		err := w.Tick(ctx, subNow)
		if err == nil || !strings.Contains(err.Error(), "timed out") || w.inFlight || n.calls != 0 {
			t.Fatalf("err = %v inFlight = %v notifies = %d", err, w.inFlight, n.calls)
		}
		e.none(t)
	})
	t.Run("failed delivery is sent again without a new read; deadline is not resent", func(t *testing.T) {
		e := newSubEnv(t, "", nil)
		n := &subNotifier{errs: []error{errors.New("send failed")}}
		w := e.worker(n, false, false)
		if err := readAndJudge(t, w, subNow); err == nil || n.calls != 1 || w.pending == "" {
			t.Fatalf("err = %v notifies = %d pending = %q", err, n.calls, w.pending)
		}
		e.none(t)
		first := n.sent[0]
		if err := w.Tick(ctx, subNow.Add(2*time.Hour)); err != nil || n.calls != 2 || n.sent[1] != first || e.calls.Load() != 1 {
			t.Fatalf("retry: notifies = %d calls = %d err = %v", n.calls, e.calls.Load(), err)
		}
		if _, ok := e.state().Accounts["zai pi"]; !ok {
			t.Fatal("state not stored")
		}
		e2 := newSubEnv(t, "", nil)
		n2 := &subNotifier{errs: []error{fmt.Errorf("deliver: %w", context.DeadlineExceeded)}}
		w2 := e2.worker(n2, false, false)
		if err := readAndJudge(t, w2, subNow); !errors.Is(err, context.DeadlineExceeded) || w2.pending != "" || n2.calls != 1 {
			t.Fatalf("deadline err = %v pending = %q calls = %d", err, w2.pending, n2.calls)
		}
		if err := w2.Tick(ctx, subNow.Add(30*time.Minute)); err != nil || n2.calls != 1 {
			t.Fatal("unsure delivery was resent")
		}
		e3 := newSubEnv(t, "", nil)
		n3 := &subNotifier{errs: []error{errors.New("send failed"), fmt.Errorf("deliver: %w", context.DeadlineExceeded)}}
		w3 := e3.worker(n3, false, false)
		if err := readAndJudge(t, w3, subNow); err == nil || n3.calls != 1 || w3.pending == "" {
			t.Fatalf("first send err = %v calls = %d pending = %q", err, n3.calls, w3.pending)
		}
		if err := w3.Tick(ctx, subNow.Add(5*time.Minute)); !errors.Is(err, context.DeadlineExceeded) || n3.calls != 2 || w3.pending != "" {
			t.Fatalf("retry deadline err = %v calls = %d pending = %q", err, n3.calls, w3.pending)
		}
		if _, ok := e3.state().Accounts["zai pi"]; !ok {
			t.Fatal("state not stored after unsure retry")
		}
		if err := w3.Tick(ctx, subNow.Add(10*time.Minute)); err != nil || n3.calls != 2 || e3.calls.Load() != 1 {
			t.Fatalf("third tick err = %v calls = %d fetches = %d", err, n3.calls, e3.calls.Load())
		}
	})
	t.Run("state store failure keeps a delivered message without resending", func(t *testing.T) {
		e := newSubEnv(t, "", nil)
		must(t, e.l.Close())
		n := &subNotifier{}
		w := e.worker(n, false, false)
		next := quota.SubscriptionState{ReadAt: subNow, Accounts: map[string]quota.SubscriptionStored{"zai pi": {State: quota.SubscriptionActive}}}
		if err := w.deliver(ctx, "mgr", "notice", next); err == nil || n.calls != 1 || w.pending != "notice" || !w.pendingSent {
			t.Fatalf("deliver err = %v calls = %d pending = %q sent = %v", err, n.calls, w.pending, w.pendingSent)
		}
		if err := w.deliver(ctx, "mgr", w.pending, w.pstate); err == nil || n.calls != 1 || w.pending != "notice" || !w.pendingSent {
			t.Fatalf("retry err = %v calls = %d pending = %q sent = %v", err, n.calls, w.pending, w.pendingSent)
		}
		nd := &subNotifier{errs: []error{fmt.Errorf("deliver: %w", context.DeadlineExceeded)}}
		wd := e.worker(nd, false, false)
		if err := wd.deliver(ctx, "mgr", "notice", next); !errors.Is(err, context.DeadlineExceeded) || nd.calls != 1 || wd.pending != "notice" || !wd.pendingSent {
			t.Fatalf("deadline err = %v calls = %d pending = %q sent = %v", err, nd.calls, wd.pending, wd.pendingSent)
		}
		if err := wd.deliver(ctx, "mgr", wd.pending, wd.pstate); err == nil || nd.calls != 1 || wd.pending != "notice" || !wd.pendingSent {
			t.Fatalf("deadline retry err = %v calls = %d pending = %q sent = %v", err, nd.calls, wd.pending, wd.pendingSent)
		}
	})
	t.Run("no manager pane reads stores and sends nothing, waiting stays waiting", func(t *testing.T) {
		e := newSubEnv(t, "", nil)
		e.set(t, managerPaneKey, "")
		n := &subNotifier{errs: []error{errors.New("send failed")}}
		w := e.worker(n, false, false)
		if err := w.Tick(ctx, subNow); err != nil || e.calls.Load() != 0 || n.calls != 0 {
			t.Fatal("worked with no manager pane")
		}
		e.none(t)
		e.set(t, managerPaneKey, "mgr")
		if err := readAndJudge(t, w, subNow); err == nil {
			t.Fatal("want delivery warning")
		}
		e.set(t, managerPaneKey, "")
		if err := w.Tick(ctx, subNow.Add(time.Minute)); err != nil || n.calls != 1 || w.pending == "" {
			t.Fatal("waiting message changed with no manager pane")
		}
		e.set(t, managerPaneKey, "mgr2")
		if err := w.Tick(ctx, subNow.Add(2*time.Minute)); err != nil || n.calls != 2 || n.panes[1] != "mgr2" || e.calls.Load() != 1 {
			t.Fatalf("retry: notifies = %d panes = %q calls = %d", n.calls, n.panes, e.calls.Load())
		}
	})
	t.Run("dry run writes one marked row; stored account changes at second read", func(t *testing.T) {
		e := newSubEnv(t, "", nil)
		n := &subNotifier{}
		w := e.worker(n, true, false)
		if err := readAndJudge(t, w, subNow); err != nil || n.calls != 0 {
			t.Fatalf("err = %v notifies = %d", err, n.calls)
		}
		events, _ := e.l.Events("")
		wantFirst := "subscription-notice manager: account not used: zai pi: add { harness = \"pi\", model = \"zai/<model>\" } to .anjir2/project.toml" + watchdog.DryRunMarker
		if len(events) != 1 || events[0].Kind != "watchdog" || events[0].Line != wantFirst {
			t.Fatalf("events = %+v, want line %q", events, wantFirst)
		}
		e.none(t)
		e2 := newSubEnv(t, "", nil)
		rawBefore := e2.store(t, quota.SubscriptionState{ReadAt: subNow.Add(-2 * time.Hour), Accounts: map[string]quota.SubscriptionStored{"zai pi": {State: quota.SubscriptionEnded}}})
		w2 := e2.worker(n, true, false)
		must(t, readAndJudge(t, w2, subNow))
		if events, _ := e2.l.Events(""); len(events) != 0 {
			t.Fatalf("events after one read = %+v", events)
		}
		must(t, readAndJudge(t, w2, subNow.Add(time.Hour)))
		events, _ = e2.l.Events("")
		wantSecond := "subscription-notice manager: subscription active again: zai pi; no seat uses it" + watchdog.DryRunMarker
		if e2.calls.Load() != 2 || len(events) != 1 || events[0].Line != wantSecond {
			t.Fatalf("calls = %d events = %+v, want line %q", e2.calls.Load(), events, wantSecond)
		}
		if raw, ok, _ := e2.l.Setting(subscriptionStateKey); !ok || raw != rawBefore {
			t.Fatalf("setting = %q, want unchanged", raw)
		}
	})
	t.Run("second hourly read fetches fresh and sees the change", func(t *testing.T) {
		e := newSubEnv(t, "", nil)
		e.store(t, quota.SubscriptionState{ReadAt: subNow.Add(-2 * time.Hour), Accounts: map[string]quota.SubscriptionStored{"zai pi": {State: quota.SubscriptionEnded}}})
		n := &subNotifier{}
		w := e.worker(n, false, false)
		if err := readAndJudge(t, w, subNow); err != nil || n.calls != 0 {
			t.Fatalf("err = %v notifies = %d after one read", err, n.calls)
		}
		must(t, readAndJudge(t, w, subNow.Add(time.Hour)))
		want := quota.SubscriptionNoticeHeader + "\nsubscription active again: zai pi; no seat uses it"
		if e.calls.Load() != 2 || n.calls != 1 || n.sent[0] != want {
			t.Fatalf("calls = %d notifies = %d sent = %q", e.calls.Load(), n.calls, n.sent)
		}
		if st := e.state().Accounts["zai pi"]; st.State != quota.SubscriptionActive || st.Pending != "" {
			t.Fatalf("stored = %+v", st)
		}
	})
	t.Run("context end discards the read silently", func(t *testing.T) {
		wctx, cancel := context.WithCancel(context.Background())
		e := newSubEnv(t, "", func(ctx context.Context, _ quota.Credential) ([]quota.Line, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		})
		n := &subNotifier{}
		w := e.worker(n, false, false)
		must(t, w.Tick(wctx, subNow))
		cancel()
		subWait(t, w)
		if err := w.Tick(ctx, subNow); err != nil || n.calls != 0 {
			t.Fatalf("cancelled read err = %v notifies = %d", err, n.calls)
		}
		e.none(t)
		if err := w.Tick(wctx, subNow.Add(2*time.Hour)); err != nil || e.calls.Load() != 1 {
			t.Fatalf("calls = %d err = %v", e.calls.Load(), err)
		}
	})
	t.Run("seat lanes from ledger settings and from its actor", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			project  string
			settings map[string]string
			want     []quota.UnusedLane
		}{
			{
				name: "ledger settings",
				project: `
[seats.s]
position = "S"
duties = "writes"
does = "write"
`,
				settings: map[string]string{"seat.s.harness": "pi", "seat.s.model": "zai/glm-5.3"},
				want:     []quota.UnusedLane{{Harness: "pi", Model: "zai/glm-5.3"}},
			},
			{
				name: "actor",
				project: `
[[actors]]
name = "ann"
model = "zai/glm-5.3"
workstations = ["pi"]

[seats.s]
position = "S"
duties = "writes"
does = "write"
actor = "ann"
`,
				want: []quota.UnusedLane{{Harness: "pi", Model: "zai/glm-5.3"}},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				home := t.TempDir()
				repo := suRepo(t, home, tc.project)
				l := svLedger(t, repo, tc.settings)
				p, err := config.Load(repo)
				must(t, err)
				seats, _, _ := (&seatViewer{p: p, l: l}).subscriptionInputs(home)
				for _, s := range seats {
					if s.Name == "s" {
						if !slices.Equal(s.Lanes, tc.want) {
							t.Fatalf("seat s lanes = %+v, want %+v", s.Lanes, tc.want)
						}
						return
					}
				}
				t.Fatal("seat s missing from subscriptionInputs")
			})
		}
	})
	t.Run("seat homes table", func(t *testing.T) {
		const lane = "lanes = [{ harness = \"claude\", model = \"sonnet\" }]\n"
		seat := func(s string) string { return "\n" + s + "\n" + lane }
		wseat := "\n[seats.w]\nposition = \"W\"\nduties = \"writes\"\ndoes = \"write\"\n" + lane
		rev := "\n[seats.r]\nposition = \"R\"\nduties = \"reviews\"\ndoes = \"review\"\n" + lane
		wr, br, bw := seat("[seats.code-writer]"), seat("[seats.brief-reviewer]"), seat("[seats.brief-writer]")
		for _, tc := range []struct {
			name, project, env, seat, in, out, out2 string
			settings                                map[string]string
			none, closed                            bool
		}{
			{"write seat own home", wseat, "", "w", "claude claude:b", "claude claude:a", "", map[string]string{"seat.w.claude-home": "OTHER"}, false, false},
			{"write seat no home uses code writer home", wseat, "", "w", "claude claude:b", "claude claude:a", "", map[string]string{"seat.code-writer.claude-home": "OTHER"}, false, false},
			{"review seat no home does not use writer home", wr + rev, "", "r", "claude claude:a", "claude claude:b", "", map[string]string{"seat.code-writer.claude-home": "OTHER"}, false, false},
			{"brief-reviewer uses reviewer home", wr + br, "", "brief-reviewer", "claude claude:b", "claude claude:a", "", map[string]string{"seat.code-reviewer.claude-home": "OTHER", "seat.doc-reviewer.claude-home": "OTHER", "seat.brief-reviewer.claude-home": "DEF"}, false, false},
			{"brief-writer has no home", bw, "", "brief-writer", "claude claude:a", "claude claude:b", "", map[string]string{"seat.brief-writer.claude-home": "OTHER"}, false, false},
			{"empty home env unset", rev, "", "r", "claude claude:a", "claude claude:b", "", nil, false, false},
			{"empty home env set names that home", rev, "OTHER", "r", "claude claude:b", "claude claude:a", "", nil, false, false},
			{"manager with no lane and its own home", "", "", "manager", "claude claude:b", "claude claude:a", "", map[string]string{"refresh.manager.claude-home": "OTHER"}, false, false},
			{"manager with only a pi lane", "", "", "manager", "zai pi", "claude claude:a", "claude claude:b", map[string]string{"seat.manager.harness": "pi", "seat.manager.model": "zai/glm-5.3", "refresh.manager.claude-home": "OTHER"}, false, false},
			{"home unreadable names no Claude login", rev, "", "r", "", "", "", map[string]string{"seat.r.claude-home": "OTHER"}, true, true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				home := t.TempDir()
				repo := suRepo(t, home, tc.project)
				def, other := filepath.Join(home, ".claude"), filepath.Join(home, "profiles", "other")
				tok := filepath.Join(home, "tok.json")
				must(t, os.WriteFile(tok, []byte(`{"access":"t"}`), 0o600))
				settings := map[string]string{}
				for k, v := range tc.settings {
					settings[k] = strings.ReplaceAll(strings.ReplaceAll(v, "OTHER", other), "DEF", def)
				}
				l := svLedger(t, repo, settings)
				if tc.closed {
					must(t, l.Close())
				}
				env := ""
				if tc.env == "OTHER" {
					env = other
				}
				t.Setenv("CLAUDE_CONFIG_DIR", env)
				b := &quota.Builtin{
					Settings: quota.Settings{Credentials: map[string]map[string]quota.CredentialSource{
						"anthropic": {"claude": {ConfigDirs: []string{def, other}}},
						"zai":       {"pi": {File: tok, Token: "access"}},
					}},
					Sources: quota.DefaultSources(home),
					Fetchers: map[string]quota.Fetcher{
						"anthropic": func(_ context.Context, c quota.Credential) ([]quota.Line, error) {
							return []quota.Line{{Lane: "claude", Account: c.Account, Window: "5h", UsedPct: 10, HasUsedPct: true, Resets: subNow.Add(time.Hour), ReadAt: subNow, Source: "api"}}, nil
						},
						"zai": func(_ context.Context, c quota.Credential) ([]quota.Line, error) {
							return []quota.Line{{Lane: "zai", Account: c.Account, Window: "5h", Used: 10, Limit: 100, HasUsed: true, Resets: subNow.Add(time.Hour), ReadAt: subNow, Source: "api"}}, nil
						},
					},
					Getenv: func(string) string { return "tok" },
					Now:    func() time.Time { return subNow },
				}
				p, err := config.Load(repo)
				must(t, err)
				seats, lanes, homes := (&seatViewer{p: p, l: l}).subscriptionInputs(home)
				byName := map[string]quota.SubscriptionAccount{}
				for _, r := range b.Detached().SubscriptionAccounts(context.Background(), seats, lanes, homes) {
					byName[r.Name] = r
				}
				if tc.none {
					for _, name := range []string{"claude claude:a", "claude claude:b"} {
						if r := byName[name]; slices.Contains(r.Seats, tc.seat) {
							t.Errorf("%s seats = %q, want %s not named", name, r.Seats, tc.seat)
						}
					}
					return
				}
				if r := byName[tc.in]; !slices.Contains(r.Seats, tc.seat) {
					t.Errorf("%s seats = %q, want %s named", tc.in, r.Seats, tc.seat)
				}
				for _, name := range []string{tc.out, tc.out2} {
					if name == "" {
						continue
					}
					if r := byName[name]; slices.Contains(r.Seats, tc.seat) {
						t.Errorf("%s seats = %q, want %s not named", name, r.Seats, tc.seat)
					}
				}
			})
		}
	})
}

type subRunner struct {
	mu      sync.Mutex
	repo    string
	prompts []string
}

func (r *subRunner) Run(_ context.Context, args ...string) (string, error) {
	switch {
	case len(args) >= 3 && args[0] == "pane" && args[1] == "get":
		return fmt.Sprintf(`{"result":{"pane":{"pane_id":%q,"cwd":%q,"agent_status":"idle"}}}`, args[2], r.repo), nil
	case len(args) >= 2 && args[0] == "pane" && args[1] == "read":
		return "❯ ", nil
	case len(args) >= 4 && args[0] == "agent" && args[1] == "prompt":
		r.mu.Lock()
		r.prompts = append(r.prompts, args[3])
		r.mu.Unlock()
		return `{"result":{"type":"ok"}}`, nil
	}
	return `{"result":{"type":"ok"}}`, nil
}

func TestWatchdogSubscriptionWired(t *testing.T) {
	e := newSubEnv(t, "", nil)
	if out, err := exec.Command("git", "init", "-q", e.repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	e.set(t, managerPaneKey, "mgr-pane")
	if lp := New(Opts{Herdr: &subRunner{repo: e.repo}}).watchdogLoop(e.l, e.repo, e.p, WatchdogOpts{}); lp.Subscriptions != nil {
		t.Fatalf("loop.Subscriptions = %T without a reader, want nil", lp.Subscriptions)
	}
	runner := &subRunner{repo: e.repo}
	lp := New(Opts{Herdr: runner}).watchdogLoop(e.l, e.repo, e.p, WatchdogOpts{SubscriptionQuota: e.b})
	if lp.Subscriptions == nil {
		t.Fatal("loop.Subscriptions is nil with a reader")
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		must(t, lp.Tick(context.Background()))
		if _, ok, err := e.l.Setting(subscriptionStateKey); err != nil {
			t.Fatal(err)
		} else if ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for subscription.state")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if st := e.state().Accounts["zai pi"]; st.State != quota.SubscriptionActive {
		t.Fatalf("stored accounts = %+v", e.state().Accounts)
	}
	inbox := filepath.Join(e.repo, ".anjir2", "inbox", "manager")
	entries, err := os.ReadDir(inbox)
	must(t, err)
	var text []byte
	for _, en := range entries {
		data, err := os.ReadFile(filepath.Join(inbox, en.Name()))
		must(t, err)
		text = append(text, data...)
	}
	if !strings.Contains(string(text), subNoticeMessage()) {
		t.Fatalf("manager inbox = %q, want %q", text, subNoticeMessage())
	}
	runner.mu.Lock()
	prompts := slices.Clone(runner.prompts)
	runner.mu.Unlock()
	if !slices.ContainsFunc(prompts, func(p string) bool { return strings.HasPrefix(p, "anjir2: message, read ") }) {
		t.Fatalf("prompts = %q, want a pointer line", prompts)
	}
}
