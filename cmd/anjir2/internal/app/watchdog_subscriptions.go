package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

const subscriptionStateKey = "subscription.state"

const (
	subscriptionInterval      = time.Hour
	subscriptionRestartWindow = 10 * time.Minute
	subscriptionReadTimeout   = 2 * time.Minute
)

type subscriptionNotifier interface {
	Notify(ctx context.Context, seat, pane, text string) error
}

type subscriptionRead struct {
	rows   []quota.SubscriptionAccount
	readAt time.Time
	err    error
}

type subscriptionWorker struct {
	l                                    *ledger.Ledger
	p                                    config.Project
	b                                    *quota.Builtin
	home                                 string
	notifier                             subscriptionNotifier
	dryRun                               bool
	once                                 bool
	interval, restartWindow, readTimeout time.Duration
	lastRead                             time.Time
	inFlight                             bool
	reads                                chan subscriptionRead
	pending                              string
	pendingSent                          bool
	pstate                               quota.SubscriptionState
	dryState                             quota.SubscriptionState
	dryStateSet                          bool
	dryNoted                             map[string]bool
}

func newSubscriptionWorker(l *ledger.Ledger, p config.Project, b *quota.Builtin, home string, notifier subscriptionNotifier, dryRun, once bool) *subscriptionWorker {
	return &subscriptionWorker{l: l, p: p, b: b, home: home, notifier: notifier, dryRun: dryRun, once: once,
		interval: subscriptionInterval, restartWindow: subscriptionRestartWindow, readTimeout: subscriptionReadTimeout, dryNoted: map[string]bool{}}
}

func (w *subscriptionWorker) Tick(ctx context.Context, now time.Time) error {
	pane, ok, err := w.l.Setting(managerPaneKey)
	if err != nil || !ok || pane == "" {
		return err
	}
	var errs []error
	handled := false
	if w.inFlight && w.reads != nil {
		select {
		case res := <-w.reads:
			w.inFlight, w.reads, handled = false, nil, true
			errs = append(errs, w.handleRead(ctx, pane, res))
		default:
		}
	}
	if w.pending != "" && !handled {
		handled = true
		errs = append(errs, w.deliver(ctx, pane, w.pending, w.pstate))
	}
	if !handled && w.pending == "" && !w.inFlight && !w.once && ctx.Err() == nil {
		if due, err := w.due(now); err != nil {
			errs = append(errs, err)
		} else if due {
			w.beginRead(ctx, now)
		}
	}
	return errors.Join(errs...)
}

func (w *subscriptionWorker) handleRead(ctx context.Context, pane string, res subscriptionRead) error {
	switch {
	case res.err == nil:
		return w.judge(ctx, pane, res)
	case errors.Is(res.err, context.Canceled):
		return nil
	case errors.Is(res.err, context.DeadlineExceeded):
		return fmt.Errorf("subscription read timed out: %w", res.err)
	}
	return fmt.Errorf("subscription read: %w", res.err)
}

func (w *subscriptionWorker) currentState() (quota.SubscriptionState, error) {
	if w.dryRun && w.dryStateSet {
		return w.dryState, nil
	}
	raw, _, err := w.l.Setting(subscriptionStateKey)
	if err != nil {
		return quota.SubscriptionState{}, fmt.Errorf("read %s: %w", subscriptionStateKey, err)
	}
	return quota.DecodeSubscriptionState(raw), nil
}

func (w *subscriptionWorker) storeState(st quota.SubscriptionState) error {
	if w.dryRun {
		w.dryState, w.dryStateSet = st, true
		return nil
	}
	raw, err := quota.EncodeSubscriptionState(st)
	if err != nil {
		return fmt.Errorf("encode %s: %w", subscriptionStateKey, err)
	}
	if err := w.l.SetSetting(subscriptionStateKey, raw); err != nil {
		return fmt.Errorf("store %s: %w", subscriptionStateKey, err)
	}
	return nil
}

func (w *subscriptionWorker) judge(ctx context.Context, pane string, res subscriptionRead) error {
	stored, err := w.currentState()
	if err != nil {
		return err
	}
	next, lines := quota.JudgeSubscriptions(stored, res.rows, res.readAt)
	if len(lines) == 0 {
		return w.storeState(next)
	}
	if w.dryRun {
		if err := w.noteDryRun(lines); err != nil {
			return err
		}
		return w.storeState(next)
	}
	return w.deliver(ctx, pane, strings.Join(append([]string{quota.SubscriptionNoticeHeader}, lines...), "\n"), next)
}

func (w *subscriptionWorker) deliver(ctx context.Context, pane, message string, next quota.SubscriptionState) error {
	if !w.pendingSent {
		err := w.notifier.Notify(ctx, "manager", pane, message)
		if err != nil {
			wrap := fmt.Errorf("deliver subscription notice: %w", err)
			if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
				w.pending, w.pstate = message, next
				return wrap
			}
			w.pending, w.pendingSent = "", false
			if serr := w.storeState(next); serr != nil {
				w.pending, w.pstate, w.pendingSent = message, next, true
				return errors.Join(wrap, serr)
			}
			return wrap
		}
		w.pendingSent = true
	}
	if err := w.storeState(next); err != nil {
		w.pending, w.pstate, w.pendingSent = message, next, true
		return err
	}
	w.pending, w.pendingSent = "", false
	return nil
}

func (w *subscriptionWorker) noteDryRun(lines []string) error {
	text := strings.Join(lines, " | ")
	if w.dryNoted[text] {
		return nil
	}
	if err := w.l.AddEvent("", "watchdog", "subscription-notice manager: "+text+watchdog.DryRunMarker); err != nil {
		return fmt.Errorf("store dry-run subscription notice: %w", err)
	}
	w.dryNoted[text] = true
	return nil
}

func (w *subscriptionWorker) due(now time.Time) (bool, error) {
	if !w.lastRead.IsZero() {
		return !now.Before(w.lastRead.Add(w.interval)), nil
	}
	st, err := w.currentState()
	if err != nil {
		return false, err
	}
	if st.ReadAt.IsZero() {
		return true, nil
	}
	if age := now.Sub(st.ReadAt); age >= 0 && age < w.restartWindow {
		w.lastRead = st.ReadAt
		return !now.Before(st.ReadAt.Add(w.interval)), nil
	}
	return true, nil
}

func (w *subscriptionWorker) beginRead(ctx context.Context, now time.Time) {
	v := &seatViewer{p: w.p, l: w.l}
	seats, lanes, homes := v.subscriptionInputs(w.home)
	detached := w.b.Detached()
	rctx, cancel := context.WithTimeout(ctx, w.readTimeout)
	ch := make(chan subscriptionRead, 1)
	w.reads, w.inFlight, w.lastRead = ch, true, now
	go func() {
		res := subscriptionRead{readAt: now}
		func() {
			defer func() {
				if r := recover(); r != nil {
					res.err = fmt.Errorf("subscription read panicked: %v", r)
				}
			}()
			res.rows = detached.SubscriptionAccounts(rctx, seats, lanes, homes)
		}()
		if err := rctx.Err(); err != nil && res.err == nil {
			res.err = err
		}
		cancel()
		ch <- res
	}()
}

func watchdogSubscriptionBuiltin(r quota.Reader) (*quota.Builtin, string, bool) {
	switch q := r.(type) {
	case *defaultQuota:
		if q == nil {
			return nil, "", false
		}
		q.loadReader()
		b, ok := q.reader.(*quota.Builtin)
		if !ok || strings.TrimSpace(b.Settings.Cmd) != "" {
			return nil, q.home, false
		}
		return b, q.home, true
	case *quota.Builtin:
		if q == nil || strings.TrimSpace(q.Settings.Cmd) != "" {
			return nil, "", false
		}
		return q, "", true
	}
	return nil, "", false
}

func (a *App) watchdogSubscriptions(opts WatchdogOpts, l *ledger.Ledger, repo string, p config.Project, notifier subscriptionNotifier) *subscriptionWorker {
	b, home, ok := watchdogSubscriptionBuiltin(opts.SubscriptionQuota)
	if !ok {
		return nil
	}
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	return newSubscriptionWorker(l, p, b, home, notifier, opts.DryRun, opts.Once)
}
