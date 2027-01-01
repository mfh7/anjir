package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/architect"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/diskclaim"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/refresher"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/install"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// WatchdogOpts configures one watchdog process.
type WatchdogOpts struct {
	// Once runs exactly one tick and returns.
	Once bool
	// Interval is the tick interval; zero means the loop default (30s).
	Interval time.Duration
	// DryRun makes the executor write its rows without touching a pane.
	DryRun bool
	// IdleExit is how long the watchdog keeps running with no running run and
	// no open task; zero means it never exits for idleness.
	IdleExit time.Duration
	// Lock is the single-instance lock. The zero value means the real process
	// lock (key, pid and a random token). Tests inject one.
	Lock loop.Lock
	// SubscriptionQuota is the per-user built-in reader the subscription
	// notice reads accounts with. Only this feature reads it; nil, a
	// quota.toml that does not load and a top-level cmd leave the stage off.
	SubscriptionQuota quota.Reader
}

// Watchdog runs the watchdog for one repository: it takes the single-instance
// lock, builds the real adapters and runs the loop of c1 until ctx is done.
//
// The stall threshold is NOT a flag: the watchdog uses the project's
// stall_after_minutes, the same value the flow's live stall guard reads, so
// there is exactly one threshold in the product. The decide chain is the one
// the project configures (BuildChain): rules only unless [[deciders]] exists.
func (a *App) Watchdog(ctx context.Context, repo string, opts WatchdogOpts) error {
	if err := guardRepo(repo); err != nil {
		return err
	}
	p, err := config.Load(repo)
	if err != nil {
		return err
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()

	stall := time.Duration(p.StallAfterMinutes) * time.Minute

	lock := opts.Lock
	if lock.Key == "" {
		lock = loop.NewProcessLock(l, stall)
	}
	held, err := lock.Acquire()
	if err != nil {
		return err
	}
	if !held {
		return fmt.Errorf("another watchdog is running (pid %d)", lock.HolderPID())
	}
	defer a.cleanStop(lock)

	// The board shows whether the running watchdog is a dry-run one.
	mode := watchdog.ModeOn
	if opts.DryRun {
		mode = watchdog.ModeDryRun
	}
	if err := l.SetSetting(watchdogModeKey, mode); err != nil {
		return fmt.Errorf("store watchdog mode: %w", err)
	}

	// The board reads the tick interval to judge how fresh the heartbeat is;
	// empty means the loop default.
	interval := ""
	if opts.Interval > 0 {
		interval = opts.Interval.String()
	}
	if err := l.SetSetting(watchdogstate.WatchdogIntervalKey, interval); err != nil {
		return fmt.Errorf("store watchdog interval: %w", err)
	}

	loop := a.watchdogLoop(l, repo, p, opts)
	loop.Lock = lock
	loop.IdleExit = opts.IdleExit
	if opts.Once {
		return watchdogExit(loop.Tick(ctx))
	}
	return watchdogExit(loop.Run(ctx))
}

// cleanStop ends a clean stop (SIGTERM, SIGINT, idle exit, ctx cancel): it
// deletes the heartbeat and then releases the lock, in that order, in one
// atomic ledger step, so the next watchdog starts at once and finds no stale
// heartbeat to report as a gap. The ownership test, the heartbeat delete and
// the claim release cannot be separated: a process whose claim lapsed and was
// taken over changes nothing, so it never deletes the heartbeat of the
// watchdog that replaced it. A crash (kill -9) skips this, so its heartbeat
// stays and the next watchdog's gap notice reports the gap.
func (a *App) cleanStop(lock loop.Lock) {
	if _, err := lock.ReleaseCleanly(loop.HeartbeatKey); err != nil {
		fmt.Fprintf(a.stderr(), "anjir2: watchdog: clear the heartbeat and release the lock: %v\n", err)
	}
}

// watchdogExit turns the loop's exit into the process's: an idle exit and a
// cancelled context are a clean stop with exit 0 (the lock is released by the
// deferred call in Watchdog); every other error is returned.
func watchdogExit(err error) error {
	if err == nil || errors.Is(err, loop.ErrWatchdogIdle) || errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

// watchdogLoop wires the loop of c1 to the real adapters: the observer over
// the ledger, herdr and the report inbox, the executor over herdr and the
// ledger, the heartbeat in the ledger setting, the herdr event stream and the
// manager pane. In a project whose [land] mode is apply and apply_trigger is
// true (the default) it also sets the apply trigger: the oldest ready task is
// applied by itself when the checkout is clean. Every other mode, and an
// explicit apply_trigger = false, leaves Apply nil, so the loop ticks as it did
// before.
func (a *App) watchdogLoop(l *ledger.Ledger, repo string, p config.Project, opts WatchdogOpts) *loop.Loop {
	r := a.opts.Herdr
	if r == nil {
		r = herdr.NewRunner(a.opts.HerdrBin)
	}
	client := a.herdrClient(repo)
	manager, _, _ := l.Setting(managerPaneKey)

	stall := time.Duration(p.StallAfterMinutes) * time.Minute
	observer := loop.NewLedgerObserver(l, r, inboxFor(repo), p.WorktreesDir, stall, managerPaneKey, architectPaneKey, defaultClaudeHome(), loop.SeatNames{
		Writer:    p.Role(config.RoleWriter),
		Reviewer:  p.Role(config.RoleReviewer),
		Manager:   p.Role(config.RoleManager),
		Architect: p.Role(config.RoleArchitect),
		Reviewers: reviewerSeats(p),
	})
	observer.WithRepo(repo)
	// The all-idle row resolves the shared home repository's architect pane
	// when this repository names none (D-2506).
	observer.WithArchitectHome(sharedArchitectPane(l, repo, client))
	// The seat jobs (D-16): the owned client reads the seat processes and types the
	// notices; a nil guard is the real input-line rule (loop.InputClear).
	observer.WithJobs(client, loop.ProcessList, nil)
	// The messages the sender queued for a blocked seat pane (D-76): the owned
	// client delivers them directly, one per seat per tick.
	observer.WithQueue(client, loop.LedgerQueue(l), nil)
	// The native route of that drain (T-461): a queued message for a Pi seat pane
	// goes to the session socket before the Claude-oriented input guard, so an old
	// backlog can drain without a typed line.
	observer.WithQueueNative(loop.QueueNative(client, repo))
	// A queued stop notice whose task is no longer stopped is dropped instead of
	// typed minutes late (D-566), and so is a queued STOPWAKE wake once the
	// repository has no active ticket or the manager seat is in a provider
	// hold (GitHub #61). A queued idle nudge is dropped once the ledger has an
	// open, working or review task. A queued low-disk notice or needs-you line
	// is dropped once its episode is over or an older one is measured (GitHub
	// #70). A notice a shared seat tagged is read past this repository's exact
	// tag.
	stopStale := staleStopNotice(l, repo)
	wakeStale := staleStopWakeNotice(l, repo, p.Role(config.RoleManager))
	idleStale := staleIdleNudge(l, repo)
	diskStale := staleDiskNotice(l, repo)
	observer.WithQueueObsolete(func(text string) bool {
		return stopStale(text) || wakeStale(text) || idleStale(text) || diskStale(text)
	})
	// The notice of a blocked seat episode (D-75 Q2): the project's notify_cmd, empty
	// by default, and the real runner. It runs in every mode, like the job notices.
	observer.WithNotify(p.NotifyCmd, loop.NotifyRun)
	// The notice of a seat's odd output and, for O1 and O2, the Escape that may
	// follow it (DEGEN1c2): the owned client reads the input line and sends the
	// key, a nil guard is the real input-line rule, and opts.DryRun keeps the key
	// out in dry-run mode.
	observer.WithOdd(client, nil, opts.DryRun)
	// The nudge of a transient seat API error and its one desktop notification
	// (D-2289): the owned client reads the input line, types the line and shows
	// the notification, a nil guard is the real input-line rule, the observer's
	// stall bound delays the notification, and opts.DryRun types nothing and
	// writes one marked row instead.
	observer.WithAPIErrorNudge(client, nil, opts.DryRun)
	// The run panes' provider-error gate (GitHub #60): an idle or done run
	// without a report whose own session ends on a non-transient provider
	// error gets one escalate naming the error instead of the idle nudge and
	// the repeated checkpoint escalate. The reader is the reviewer wait's own,
	// scoped to the run's harness, seat home, worktree and start; a
	// harness-table read failure maps names through the nil table.
	table, err := a.harnessTable()
	if err != nil {
		table = nil
	}
	observer.WithProviderErrors(apiErrorBlockedSource(l, p, harnessKind(table)))
	// The STOPWAKE wake rule (GitHub #61 stage 2): the per-repo threshold and
	// retry cap from the config, the TERHALANG blocked fact parsed from the
	// manager pane tail, and the seat api-error hold and wake mark read from
	// the ledger on every tick.
	observer.WithStopWake(time.Duration(p.ManagerWakeAfterMinutes)*time.Minute, p.ManagerWakeRetries)
	// The shared low-disk record of this volume: one notice and one needs-you
	// line per episode across every repository's watchdog. A home directory
	// that cannot be read leaves claims nil, so no typed nil pointer lands in
	// the interface.
	var claims loop.DiskClaims
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		claims = diskclaim.New(filepath.Join(home, ".anjir2", "disk-low"), repo)
	}
	lp := &loop.Loop{
		Observer:   observer,
		Evaluate:   watchdog.Evaluate,
		Executor:   a.watchdogExecutor(client, l, p, manager, opts.DryRun),
		Clock:      loop.SystemClock{},
		Interval:   opts.Interval,
		StallAfter: stall,
		Heartbeat:  loop.NewHeartbeatSetting(l),
		Disk:       loop.DiskGuard{Free: freeBytes, Paths: []string{p.WorktreesDir, os.TempDir()}, Limit: floorBytes(p), Claims: claims},
		Settings:   l,
		Events:     client,
		Notify:     client,
		Recorder:   l,
		Manager:    manager,
		Architect:  a.architectWatcher(l, client, repo, manager),
		Refresh:    a.refresher(l, client, p, repo),
		Sweep:      a.scratchSweep(l, repo, p, opts.DryRun),
		SeatLive:   seatLiveness{ledger: l, checker: client},
		Warn:       func(msg string) { fmt.Fprintf(a.stderr(), "anjir2: watchdog: %s\n", msg) },
	}
	if sw := a.watchdogSubscriptions(opts, l, repo, p, seatNotifiers{repo: repo, panes: client, settings: l}); sw != nil {
		lp.Subscriptions = sw
	}
	if p.Land.Mode == config.LandApply && p.Land.ApplyTrigger {
		lp.Apply = &loop.ApplyTrigger{
			Source:   l,
			Checkout: checkoutProbe{repo: repo},
			Starter:  applyTriggerStarter{app: a, repo: repo, manager: manager},
			DryRun:   opts.DryRun,
		}
	}
	return lp
}

// seatSettings reads the ledger settings that name the seat panes.
type seatSettings interface {
	Setting(key string) (value string, ok bool, err error)
}

// seatLiveness is the real SeatLiveness: a seat is live when the manager or
// the architect pane is set and PaneAlive reports it alive. Each pane is read
// on its own; a ledger or herdr error counts as not live.
type seatLiveness struct {
	ledger  seatSettings
	checker architect.Liveness
}

// SeatLive reports whether at least one set seat pane is alive.
func (s seatLiveness) SeatLive(ctx context.Context) bool {
	for _, key := range []string{managerPaneKey, architectPaneKey} {
		pane, ok, err := s.ledger.Setting(key)
		if err != nil || !ok || pane == "" {
			continue
		}
		if s.checker.PaneAlive(ctx, pane) {
			return true
		}
	}
	return false
}

// watchdogExecutor builds the real executor: herdr for the pane effects, the
// ledger for the rows, the project's decide chain, and the dry-run switch.
func (a *App) watchdogExecutor(client *herdr.Owned, l *ledger.Ledger, p config.Project, manager string, dryRun bool) *loop.Executor {
	return &loop.Executor{
		Prompter: client,
		Sender:   client,
		Notify:   client,
		Recorder: l,
		Settings: l,
		Chain:    BuildChain(p),
		Manager:  manager,
		Seats:    l,
		Warn:     func(msg string) { fmt.Fprintf(a.stderr(), "anjir2: watchdog: %s\n", msg) },
		DryRun:   dryRun,
	}
}

// architectWatcher builds the architect watcher for the watchdog loop.
func (a *App) architectWatcher(l *ledger.Ledger, client *herdr.Owned, repo, manager string) *architect.Watcher {
	return architect.NewWatcher(l, client, client, client, manager).WithFeedSender(architectSender(repo, client, l))
}

// refresher builds the context refresher for the watchdog loop. The Claude home
// is <home>/.claude; an inherited CLAUDE_CONFIG_DIR is not used, and the
// claude.home setting overrides it at each tick. A seat the refresher cannot
// measure is told so through deliver, like any other seat message.
func (a *App) refresher(l *ledger.Ledger, client *herdr.Owned, p config.Project, repo string) *refresher.Refresher {
	r := refresher.New(l, client, loop.SystemClock{}, projectMeasurer(p), ctxmeter.LastUserPrompt, install.HasSessionStartHook, defaultClaudeHome(), refresherSeats(p, repo))
	return r.WithNotifier(seatNotifiers{repo: repo, panes: client, settings: l}, settingClaimer(l))
}

// sharedArchitectReadTimeout bounds each per-tick read of the shared home
// repository's architect pane: the manager pane's directory and the home
// ledger snapshot. A package variable so a test can shorten it.
var sharedArchitectReadTimeout = 5 * time.Second

// sharedArchitectPane returns the per-tick resolver of the shared home
// repository's architect pane (D-2506). The home is found through this
// repository's manager.pane: its directory resolves to another repository's
// main worktree H, H names the same pane in manager.pane and lists this
// repository in serves, and H's architect.pane is the effective pane. The home
// ledger is read read-only. An empty pane with a nil error means the home
// names no architect pane; an error is unknown. The own main worktree is
// resolved once when the resolver is built.
func sharedArchitectPane(l *ledger.Ledger, repo string, client *herdr.Owned) func(context.Context) (string, error) {
	own, ownErr := mainWorktree(repo)
	return func(ctx context.Context) (string, error) {
		manager, _, err := l.Setting(managerPaneKey)
		if err != nil {
			return "", fmt.Errorf("manager pane: %w", err)
		}
		if manager == "" {
			return "", nil
		}
		if ownErr != nil {
			return "", ownErr
		}
		rctx, cancel := context.WithTimeout(ctx, sharedArchitectReadTimeout)
		defer cancel()
		ps, err := client.PaneSession(rctx, manager)
		if err != nil {
			return "", fmt.Errorf("manager pane %s: %w", manager, err)
		}
		if !ps.Exists {
			return "", fmt.Errorf("manager pane %s: not found", manager)
		}
		if ps.Cwd == "" {
			return "", fmt.Errorf("manager pane %s: no cwd", manager)
		}
		home, err := mainWorktree(ps.Cwd)
		if err != nil {
			return "", err
		}
		if home == own {
			return "", nil
		}
		h, ok := sharedSettings(rctx, home, managerPaneKey, architectPaneKey, servesKey)
		if !ok {
			return "", fmt.Errorf("home %s: ledger unreadable", home)
		}
		if h[managerPaneKey] != manager || !servesLists(h[servesKey], own) {
			return "", nil
		}
		return h[architectPaneKey], nil
	}
}

// refresherSeats is the refresher's view of the project: the seat pane
// settings, the seats that fill the manager and architect roles, the seat and
// user languages, and the repository's path.
func refresherSeats(p config.Project, repo string) refresher.Seats {
	return refresher.Seats{Manager: managerPaneKey, Architect: architectPaneKey, ManagerRole: p.Role(config.RoleManager), ArchitectRole: p.Role(config.RoleArchitect), Language: p.Language.Seats, User: p.Language.User, Repo: repo}
}

// settingClaimer stores a ledger setting only when it is absent, in one write
// transaction (SetSettingsIfUnchanged takes the write lock before it reads),
// and reports whether this call stored it. It has no expiry.
func settingClaimer(l *ledger.Ledger) refresher.Claimer {
	return func(key, value string) (bool, error) {
		_, ok, err := l.SetSettingsIfUnchanged([]ledger.SettingState{{Key: key}}, map[string]string{key: value})
		return ok, err
	}
}

// projectMeasurer measures a transcript with the project's [models."<id>"]
// windows: the ledger setting passed as window wins, then the project, then the
// built-in table (assets/models.toml).
func projectMeasurer(p config.Project) refresher.Measurer {
	windows := p.ModelWindows()
	return func(path string, window int) (ctxmeter.Result, error) {
		return ctxmeter.MeasureWith(path, window, windows)
	}
}

// defaultClaudeHome returns <home>/.claude, or "" when the home directory is
// unknown. An inherited CLAUDE_CONFIG_DIR is not used; the claude.home setting
// overrides the result at each tick.
func defaultClaudeHome() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".claude")
}
