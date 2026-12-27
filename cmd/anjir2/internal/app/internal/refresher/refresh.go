package refresher

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/inputline"
	"github.com/mfh7/anjir/v2/internal/seathold"
)

// Refresh timing and gate bounds.
const (
	defaultGatePct     = 20
	minGatePct         = 5
	maxGatePct         = 90
	refreshCooldown    = 30 * time.Minute // after a /clear, no new wrap request for this long
	refreshIdleFor     = 30 * time.Second // idle before a wrap request is sent
	clearIdleFor       = 2 * time.Minute  // idle after the handoff before /clear is sent (D-1476)
	handoffWait        = 10 * time.Minute // wait for the handoff after a wrap request
	confirmWait        = time.Minute      // wait for the SessionStart hook after /clear
	blockedNoticeAfter = 10 * time.Minute // busy input line before the user is told
	clearText          = "/clear"
)

// continueTextFor is the line typed after a /clear. It names the skill of the
// seat that fills the seat's role, anjir2-<role>; an empty role falls back to
// the seat name. The manager names the user's language from the project, else
// its handoff; the architect the seat language.
func continueTextFor(seat, role, seatLanguage, userLanguage string) string {
	if role == "" {
		role = seat
	}
	where := "in the user's language named in your handoff"
	switch {
	case seat == "manager" && userLanguage != "":
		where = "in " + userLanguage
	case seat == "architect" && seatLanguage != "":
		where = "in " + seatLanguage
	}
	return "anjir2: this session was cleared and your handoff was loaded; your skill is anjir2-" + role + "; say in one line, " + where + ", that you continued from it, then go on with the next step."
}

// Clock is the refresher's clock; tests use a fake.
type Clock interface {
	Now() time.Time
}

// Seats names the ledger settings that hold the seat panes, the seats that
// fill the manager and architect roles, the seat and user languages of the
// repository, and its path.
type Seats struct {
	Manager       string // the setting that names the manager pane, e.g. manager.pane
	Architect     string // the setting that names the architect pane
	ManagerRole   string // the seat that fills the manager role; empty means manager
	ArchitectRole string // the seat that fills the architect role; empty means architect
	Language      string // the language of the seats, e.g. English
	User          string // the user's language, e.g. Indonesian; empty = the manager names it from its handoff
	Repo          string // the absolute path of the repository, named in the wrap request; empty = not named
}

// roleFor returns the seat that fills the role of the named seat: the manager
// or architect seat of the project. An empty field, and any other seat name,
// returns the seat name itself.
func (s Seats) roleFor(seat string) string {
	switch seat {
	case "manager":
		if s.ManagerRole != "" {
			return s.ManagerRole
		}
	case "architect":
		if s.ArchitectRole != "" {
			return s.ArchitectRole
		}
	}
	return seat
}

// Ledger is what the refresher needs from the ledger: its settings.
type Ledger interface {
	Setting(key string) (value string, ok bool, err error)
	SetSetting(key, value string) error
	// ReplaceSettings stores set and deletes del in one transaction.
	ReplaceSettings(set map[string]string, del []string) error
}

// Panes is what the refresher needs from herdr.
type Panes interface {
	// Owns is the strict owner check of a pane (herdr.Owned.Owns); it types
	// nothing.
	Owns(ctx context.Context, pane string) error
	PaneSession(ctx context.Context, pane string) (herdr.PaneSession, error)
	ReadANSI(ctx context.Context, pane string, lines int) (string, error)
	Prompt(ctx context.Context, pane, text string) error
	// Deliver types text directly, never through the queue: the refresher's
	// own wrap request, /clear and continue line are never held behind it.
	Deliver(ctx context.Context, pane, text string) error
	ShowNotification(ctx context.Context, title, body string) error
}

// Measurer measures the context of a transcript. ctxmeter.Measure has
// this shape.
type Measurer func(path string, window int) (ctxmeter.Result, error)

// PromptReader returns the time of the last real user prompt in a
// transcript; the zero time means none. ctxmeter.LastUserPrompt has this shape.
type PromptReader func(path string) (time.Time, error)

// HookCheck tells whether a Claude home has the SessionStart hook.
// install.HasSessionStartHook has this shape.
type HookCheck func(claudeHome string) (bool, error)

// Refresher refreshes the manager and architect sessions when their context
// reaches the gate: it asks the session for a handoff, waits for it, then types
// /clear. The SessionStart hook gives the handoff back. Every effect is an
// interface or a function, so the tests fake them all.
//
// THE GUARD: before any text is typed into a pane, the input line is read. A
// line that holds the user's text blocks the refresh and nothing is typed.
type Refresher struct {
	ledger      Ledger
	panes       Panes
	clock       Clock
	measure     Measurer
	lastPrompt  PromptReader
	lastGoal    func(path string) (ctxmeter.Goal, error)
	lastUnread  func(path string) ([]string, bool, error)
	hook        HookCheck
	defaultHome string
	seats       Seats
	notifier    Notifier // tells a seat it is not measured; nil tells nothing
	claim       Claimer  // stores a once-key only when absent; nil tells nothing

	idleSince       map[string]time.Time // pane -> first tick of its unbroken idle run
	warned          map[string]bool      // seat + text -> warning already returned
	noticed         map[string]time.Time // seat -> since of the confirmation notice sent
	blockedNotified map[string]bool      // seat -> the busy-line notification was sent
	postponed       map[string]bool      // pane -> its /clear was postponed by input-line text
	noteBound       time.Duration        // bound of one unmeasured notification (windowNoteBound)
}

// New builds a Refresher. defaultHome is the Claude home used when the
// claude.home setting is unset; seats names the settings of the seat panes.
func New(l Ledger, p Panes, clock Clock, measure Measurer, lastPrompt PromptReader, hook HookCheck, defaultHome string, seats Seats) *Refresher {
	return &Refresher{
		ledger:          l,
		panes:           p,
		clock:           clock,
		measure:         measure,
		lastPrompt:      lastPrompt,
		lastGoal:        ctxmeter.LastGoal,
		lastUnread:      ctxmeter.UnansweredReports,
		hook:            hook,
		defaultHome:     defaultHome,
		seats:           seats,
		noteBound:       windowNoteBound,
		idleSince:       map[string]time.Time{},
		warned:          map[string]bool{},
		noticed:         map[string]time.Time{},
		blockedNotified: map[string]bool{},
		postponed:       map[string]bool{},
	}
}

// refreshSeat is one seat and its pane, from the manager.pane or architect.pane setting.
type refreshSeat struct {
	name string
	pane string
}

// Tick runs one refresh pass for the manager and architect seats. A seat whose
// pane is unset is skipped, and so is a seat whose pane is in another
// repository, such as a seat that repository shares with this one: only the
// pane's own repository refreshes it, with no line here, and the other seat's
// notice goes to the user without a line to that pane. Both seats run even
// when one fails; the errors are joined and returned. Each returned error is a
// warning to the watchdog.
func (r *Refresher) Tick(ctx context.Context) error {
	cfg, err := r.readConfig()
	if err != nil {
		return err
	}
	var errs []error
	if cfg.badSwitch != "" {
		errs = append(errs, r.warnOnce("", cfg.badSwitch))
	}
	if !cfg.on {
		clear(r.idleSince)
		for _, seat := range windowSeats {
			errs = append(errs, r.clearWindowUnknown(seat))
		}
		return errors.Join(errs...)
	}
	mgr, _, err := r.ledger.Setting(r.seats.Manager)
	if err != nil {
		return err
	}
	arch, _, err := r.ledger.Setting(r.seats.Architect)
	if err != nil {
		return err
	}
	seats := []refreshSeat{{name: "manager", pane: mgr}, {name: "architect", pane: arch}}
	foreign := make([]bool, len(seats))
	for i, s := range seats {
		if s.pane == "" {
			continue
		}
		var other *herdr.OtherRepoError
		if errors.As(r.panes.Owns(ctx, s.pane), &other) {
			foreign[i] = true
		}
	}
	for i, s := range seats {
		if s.pane == "" {
			continue
		}
		if foreign[i] {
			delete(r.idleSince, s.pane)
			continue
		}
		peer := seats[1-i]
		if foreign[1-i] {
			// A notice still reaches the user; the foreign pane is neither
			// read nor typed into by this repository.
			peer = refreshSeat{name: peer.name}
		}
		if err := r.tickSeat(ctx, s, peer, cfg); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// warnOnce returns text as an error the first time this seat and text are
// seen in the process, and nil after that.
func (r *Refresher) warnOnce(seat, text string) error {
	key := seat + "\x00" + text
	if r.warned[key] {
		return nil
	}
	r.warned[key] = true
	return errors.New(text)
}

// tickSeat runs one seat: facts first, then the state machine. peer is the
// other seat, which receives the notices about this one.
func (r *Refresher) tickSeat(ctx context.Context, s, peer refreshSeat, cfg refreshConfig) error {
	ps, err := r.panes.PaneSession(ctx, s.pane)
	if err != nil {
		delete(r.idleSince, s.pane)
		return fmt.Errorf("refresh %s seat: pane session: %w", s.name, err)
	}
	if !ps.Exists || !herdr.WaitsForInput(ps.Status) || ps.Agent != "claude" || ps.SessionID == "" {
		delete(r.idleSince, s.pane)
		if ps.Exists && herdr.WaitsForInput(ps.Status) && ps.Agent != "" && ps.Agent != "claude" {
			return r.unmeasured(ctx, s, ps)
		}
		return nil
	}
	now := r.clock.Now()
	first, ok := r.idleSince[s.pane]
	if !ok {
		first = now
		r.idleSince[s.pane] = now
	}
	idleFor := now.Sub(first)

	st, err := r.loadState(s.name)
	if err != nil {
		return err
	}
	switch st.state {
	case refreshStateWrap:
		return r.afterWrap(ctx, s, peer, st, cfg, ps, idleFor, now)
	case refreshStateStuck:
		return r.stuck(ctx, s, cfg, ps, st, idleFor, now)
	case refreshStateCleared:
		confirmErr := r.confirm(ctx, s, peer, st, now)
		resumed, resumeReadErr := r.resumedFor(s.name, st.since)
		resumeErr := r.resume(ctx, s, st, now)
		var restoreErr error
		if resumeReadErr == nil && resumed {
			var typed bool
			typed, restoreErr = r.restoreGoal(ctx, s, cfg, ps, now)
			if typed {
				return errors.Join(confirmErr, resumeErr, resumeReadErr, restoreErr)
			}
		}
		if now.Sub(st.since) < refreshCooldown {
			return errors.Join(confirmErr, resumeErr, resumeReadErr, restoreErr)
		}
		return errors.Join(confirmErr, resumeErr, resumeReadErr, restoreErr, r.normal(ctx, s, cfg, ps, idleFor, now))
	default:
		return r.normal(ctx, s, cfg, ps, idleFor, now)
	}
}

// normal sends the wrap request when the context is at or above the gate, the
// pane has been idle long enough, the SessionStart hook is installed, and the
// guard passes. A model with no known window is measured at the 1M default; any
// measurement clears a stored unmeasured state. A seat whose transcript is
// missing is told once, like an unmeasured agent is; a session with no usage
// yet stays silent.
func (r *Refresher) normal(ctx context.Context, s refreshSeat, cfg refreshConfig, ps herdr.PaneSession, idleFor time.Duration, now time.Time) error {
	res, ok, unknown, err, missing := r.measureSeat(s.name, ps, cfg)
	if unknown {
		return errors.Join(err, r.windowUnknown(ctx, s, ps.SessionID, res.Model, idleFor))
	}
	if cerr := r.clearWindowUnknown(s.name); cerr != nil {
		return errors.Join(err, cerr)
	}
	if err != nil || !ok {
		if missing != "" {
			return errors.Join(err, r.missingTranscript(ctx, s, ps, missing))
		}
		return err
	}
	if res.Percent < float64(cfg.gate) || idleFor < refreshIdleFor {
		return nil
	}
	return r.requestWrap(ctx, s, cfg, res, now)
}

// requestWrap writes the wrap-requested state and types nothing: the wrap text
// follows one WrapGrace later, so a send that read "not held" ends first.
func (r *Refresher) requestWrap(ctx context.Context, s refreshSeat, cfg refreshConfig, _ ctxmeter.Result, now time.Time) error {
	home := cfg.homeFor(s.name)
	hasHook, herr := r.hook(home)
	if herr != nil || !hasHook {
		text := fmt.Sprintf("refresh needs the SessionStart hook in %s/settings.json; run `anjir2 install claude` in a terminal and answer y, or add the snippet from `anjir2 install claude --print-hooks` by hand", home)
		if herr != nil {
			text += ": " + herr.Error()
		}
		return r.warnOnce(s.name, text)
	}
	if !r.inputClear(ctx, s.pane) {
		return r.blocked(ctx, s.name, now)
	}
	return r.setState(s.name, refreshStateWrap, now)
}

// afterWrap is the wrap-requested state: a handoff clears the session only
// after the grace; otherwise, after handoffWait, the seat is stuck.
func (r *Refresher) afterWrap(ctx context.Context, s, peer refreshSeat, st seatState, cfg refreshConfig, ps herdr.PaneSession, idleFor time.Duration, now time.Time) error {
	newer, err := r.handoffNewer(s.name, st.since)
	if err != nil {
		return err
	}
	accepted, err := r.handoffAccepted(s.name)
	if err != nil {
		return err
	}
	if newer || accepted {
		if now.Sub(st.since) < seathold.WrapGrace {
			return nil
		}
		return r.clearAfterHandoff(ctx, s, cfg, ps, idleFor, now)
	}
	if err := r.afterWrapText(ctx, s, st, cfg, ps, now); err != nil {
		return err
	}
	if now.Sub(st.since) < handoffWait {
		return nil
	}
	return r.gotStuck(ctx, s, peer, now)
}

// afterWrapText types the wrap request once, one WrapGrace after the state
// write, when the input line is clear; a failed typing is retried next tick.
func (r *Refresher) afterWrapText(ctx context.Context, s refreshSeat, st seatState, cfg refreshConfig, ps herdr.PaneSession, now time.Time) error {
	since := st.since.UTC().Format(time.RFC3339Nano)
	typed, ok, err := r.ledger.Setting(wrapTypedKey(s.name))
	if err != nil {
		return err
	}
	if ok && typed == since {
		return nil
	}
	if now.Sub(st.since) < seathold.WrapGrace {
		return nil
	}
	if !r.inputClear(ctx, s.pane) {
		return r.blocked(ctx, s.name, now)
	}
	if err := r.clearBlocked(s.name); err != nil {
		return err
	}
	res, ok, _, err, _ := r.measureSeat(s.name, ps, cfg)
	if err != nil || !ok {
		return err
	}
	pct := int(math.Floor(res.Percent))
	text := wrapText(s.name, pct, res.Window, res.Source)
	if repo := r.seats.Repo; repo != "" {
		text = strings.Replace(text, wrapWhere, fmt.Sprintf("Run it in %s, not in another repository: anjir2 looks for the handoff in %s.", repo, repo), 1)
	}
	if err := r.panes.Deliver(ctx, s.pane, text); err != nil {
		return fmt.Errorf("refresh %s seat: wrap request: %w", s.name, err)
	}
	if err := r.ledger.SetSetting(wrapTypedKey(s.name), since); err != nil {
		return fmt.Errorf("refresh %s seat: store wrap typed: %w", s.name, err)
	}
	return nil
}

// gotStuck tells the peer seat and the user that no handoff came, then records
// the stuck state. The notice is typed only into an idle peer pane; the user
// is notified either way.
func (r *Refresher) gotStuck(ctx context.Context, s, peer refreshSeat, now time.Time) error {
	text := fmt.Sprintf("anjir2: the %s session did not write its handoff within 10 minutes after the wrap request; no /clear was sent. Look at the %s pane.", s.name, s.name)
	alertErr := r.alert(ctx, peer, fmt.Sprintf("anjir2: %s handoff missing", s.name), text)
	return errors.Join(alertErr, r.setState(s.name, refreshStateStuck, now))
}

// stuck waits for a handoff newer than the stuck time, then starts a fresh
// hold for it. Below the gate again, it is normal.
func (r *Refresher) stuck(ctx context.Context, s refreshSeat, cfg refreshConfig, ps herdr.PaneSession, st seatState, idleFor time.Duration, now time.Time) error {
	newer, err := r.handoffNewer(s.name, st.since)
	if err != nil {
		return err
	}
	if newer {
		return r.rehold(s.name, now)
	}
	res, ok, _, err, _ := r.measureSeat(s.name, ps, cfg)
	if err != nil || !ok {
		return err
	}
	if res.Percent < float64(cfg.gate) {
		return r.setState(s.name, refreshStateNormal, now)
	}
	return nil
}

// rehold writes a fresh wrap-requested hold for a handoff that arrived in the
// stuck state: the /clear waits one grace, so a send that read "not held" ends.
func (r *Refresher) rehold(seat string, now time.Time) error {
	at, ok, err := r.handoffTime(seat)
	if err != nil {
		return err
	}
	if !ok {
		return r.setState(seat, refreshStateNormal, now)
	}
	delete(r.blockedNotified, seat)
	set := map[string]string{
		seathold.StateKey(seat): refreshStateWrap,
		seathold.SinceKey(seat): now.UTC().Format(time.RFC3339Nano),
		blockedKey(seat):        "",
		clearHandoffKey(seat):   at.UTC().Format(time.RFC3339Nano),
	}
	if err := r.ledger.ReplaceSettings(set, nil); err != nil {
		return fmt.Errorf("refresh %s seat: store state: %w", seat, err)
	}
	return nil
}

// clearSession types /clear into the pane when it has been idle for clearIdleFor
// and the guard passes, then records the cleared state. The caller has already
// checked that a handoff newer than the wrap request exists.
func (r *Refresher) clearSession(ctx context.Context, s refreshSeat, cfg refreshConfig, ps herdr.PaneSession, idleFor time.Duration, now time.Time) error {
	if idleFor < clearIdleFor {
		return nil
	}
	screen, err := r.panes.ReadANSI(ctx, s.pane, 20)
	if err != nil {
		return r.blocked(ctx, s.name, now)
	}
	if !inputline.Clear(screen) {
		// Text left in the input line postpones the /clear (D-1477) and keeps
		// the seat held.
		r.idleSince[s.pane] = now
		r.postponed[s.pane] = true
		until := now.Add(seathold.HoldRenew).UTC().Format(time.RFC3339Nano)
		if err := r.ledger.SetSetting(seathold.HoldUntilKey(s.name), until); err != nil {
			return fmt.Errorf("refresh %s seat: store hold: %w", s.name, err)
		}
		return r.blocked(ctx, s.name, now)
	}
	if r.postponed[s.pane] {
		// The line was emptied: the whole wait runs again from this check.
		delete(r.postponed, s.pane)
		r.idleSince[s.pane] = now
		return nil
	}
	if err := r.clearBlocked(s.name); err != nil {
		return err
	}
	warn, storeErr := r.storeGoal(s.name, cfg, ps)
	if storeErr != nil {
		return errors.Join(storeErr, warn)
	}
	unreadWarn, unreadErr := r.storeUnread(s.name, cfg, ps)
	warn = errors.Join(warn, unreadWarn)
	if unreadErr != nil {
		return errors.Join(unreadErr, warn)
	}
	if err := r.panes.Deliver(ctx, s.pane, clearText); err != nil {
		return errors.Join(fmt.Errorf("refresh %s seat: /clear: %w", s.name, err), warn)
	}
	return errors.Join(r.setState(s.name, refreshStateCleared, now), warn)
}

// confirm sends the confirmation notice once, when a /clear of the seat is
// older than confirmWait and the SessionStart hook has not confirmed it.
func (r *Refresher) confirm(ctx context.Context, s, peer refreshSeat, st seatState, now time.Time) error {
	if now.Sub(st.since) < confirmWait {
		return nil
	}
	if at, ok := r.noticed[s.name]; ok && at.Equal(st.since) {
		return nil
	}
	confirmed, err := r.confirmedAfter(s.name, st.since)
	if err != nil || confirmed {
		return err
	}
	r.noticed[s.name] = st.since
	text := fmt.Sprintf("anjir2: the %s session was cleared but the SessionStart hook did not confirm; check what the session received", s.name)
	return r.alert(ctx, peer, fmt.Sprintf("anjir2: %s refresh not confirmed", s.name), text)
}

// resume sends the continue prompt once per /clear: after the SessionStart hook
// confirmed that /clear (at or after its time) and the seat has not had the
// prompt for it yet. The pane is already known to be waiting for input. The
// guard applies as it does to /clear; the stored key is written only after the
// prompt was typed, so a failed send is retried on the next tick.
func (r *Refresher) resume(ctx context.Context, s refreshSeat, st seatState, now time.Time) error {
	confirmed, err := r.confirmedAtOrAfter(s.name, st.since)
	if err != nil || !confirmed {
		return err
	}
	done, err := r.resumedFor(s.name, st.since)
	if err != nil || done {
		return err
	}
	if !r.inputClear(ctx, s.pane) {
		return r.blocked(ctx, s.name, now)
	}
	if err := r.clearBlocked(s.name); err != nil {
		return err
	}
	if err := r.panes.Deliver(ctx, s.pane, continueTextFor(s.name, r.seats.roleFor(s.name), r.seats.Language, r.seats.User)); err != nil {
		return fmt.Errorf("refresh %s seat: continue prompt: %w", s.name, err)
	}
	if err := r.ledger.SetSetting(seathold.ResumedKey(s.name), st.since.UTC().Format(time.RFC3339Nano)); err != nil {
		return fmt.Errorf("refresh %s seat: store resumed: %w", s.name, err)
	}
	return nil
}

// alert sends text to the peer seat's pane, when that pane is set and idle,
// and shows the desktop notification with the same text as its body. Both are
// tried; the errors are joined.
func (r *Refresher) alert(ctx context.Context, peer refreshSeat, title, text string) error {
	var errs []error
	if peer.pane != "" {
		ps, err := r.panes.PaneSession(ctx, peer.pane)
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("notice to the %s pane: %w", peer.name, err))
		case ps.Exists && herdr.WaitsForInput(ps.Status) && r.inputClear(ctx, peer.pane):
			// The guard applies to every text typed into a pane: an idle
			// peer whose input line holds a draft gets no notice.
			if err := r.panes.Prompt(ctx, peer.pane, text); err != nil {
				errs = append(errs, fmt.Errorf("notice to the %s pane: %w", peer.name, err))
			}
		}
	}
	if err := r.panes.ShowNotification(ctx, title, text); err != nil {
		errs = append(errs, fmt.Errorf("notification: %w", err))
	}
	return errors.Join(errs...)
}

// blocked records when the seat's input line was first found busy, and after
// blockedNoticeAfter sends the user one notification. It never types anything.
func (r *Refresher) blocked(ctx context.Context, seat string, now time.Time) error {
	since, ok, err := r.blockedSince(seat)
	if err != nil {
		return err
	}
	if !ok {
		if err := r.ledger.SetSetting(blockedKey(seat), now.UTC().Format(time.RFC3339Nano)); err != nil {
			return fmt.Errorf("refresh %s seat: store blocked time: %w", seat, err)
		}
		return nil
	}
	if r.blockedNotified[seat] || now.Sub(since) < blockedNoticeAfter {
		return nil
	}
	title := fmt.Sprintf("anjir2: %s input line is busy", seat)
	body := fmt.Sprintf("anjir2 waits to refresh the %s session while its input line holds text; empty the line to let it go on, or send the text as a request", seat)
	if err := r.panes.ShowNotification(ctx, title, body); err != nil {
		return fmt.Errorf("refresh %s seat: notification: %w", seat, err)
	}
	r.blockedNotified[seat] = true
	return nil
}

// inputClear reports whether the guard passes for the pane: its input line is
// empty or holds only dim text. A read error counts as busy.
func (r *Refresher) inputClear(ctx context.Context, pane string) bool {
	screen, err := r.panes.ReadANSI(ctx, pane, 20)
	if err != nil {
		return false
	}
	return inputline.Clear(screen)
}

// measureSeat measures the seat's session under the home homeFor gives it. ok
// is false when there is nothing to measure (no transcript, no usage) and no
// warning is due; missing then holds the transcript path that was searched when
// the transcript is absent (the notice normal sends names it), and stays empty
// when the session is merely too young to have usage. A model whose window is
// not known is measured at the 1M default window and its source is default, so
// unknown is always false: the notice it feeds stays for a later cleanup.
// The error is a warning, returned once per seat and text.
func (r *Refresher) measureSeat(seat string, ps herdr.PaneSession, cfg refreshConfig) (res ctxmeter.Result, ok, unknown bool, err error, missing string) {
	path, err := ctxmeter.TranscriptPath(cfg.homeFor(seat), ps.Cwd, ps.SessionID)
	if err != nil {
		return ctxmeter.Result{}, false, false, r.warnOnce(seat, fmt.Sprintf("refresh: the %s seat context cannot be measured: %v", seat, err)), ""
	}
	res, err = r.measure(path, cfg.windowFor(seat))
	switch {
	case err == nil:
		res.Source = windowSource(seat, cfg, res)
		return res, true, false, nil, ""
	case errors.Is(err, ctxmeter.ErrNoTranscript):
		return res, false, false, nil, path
	case errors.Is(err, ctxmeter.ErrNoUsage):
		return res, false, false, nil, ""
	case errors.Is(err, ctxmeter.ErrUnknownWindow):
		// The one read already carries Used and Model; the manager and
		// architect seats fall back to the 1M product default.
		res.Window = defaultSeatWindow
		res.Percent = ctxmeter.Percent(res.Used, defaultSeatWindow)
		res.Source = "default"
		return res, true, false, nil, ""
	default:
		return res, false, false, r.warnOnce(seat, fmt.Sprintf("refresh: the %s seat context cannot be measured: %v", seat, err)), ""
	}
}

// maxSourceModelRunes caps the model id the wrap text's project source shows.
const maxSourceModelRunes = 40

// windowSource is the display text for where a measurement's window came from.
func windowSource(seat string, cfg refreshConfig, res ctxmeter.Result) string {
	switch res.Source {
	case "override":
		if _, ok := cfg.seat[seat]; ok {
			return windowKey(seat)
		}
		return refreshWindowKey
	case "project":
		return projectSource(res.Model)
	default:
		return "the models table"
	}
}

// projectSource names the project.toml entry a window came from: the model id
// quoted, cut to maxSourceModelRunes runes with "..." when it is longer.
func projectSource(model string) string {
	return fmt.Sprintf("[models.%q] window in project.toml", cutModelID(model))
}

// cutModelID cuts a model id to maxSourceModelRunes runes, with "..." when cut.
func cutModelID(model string) string {
	r := []rune(model)
	if len(r) <= maxSourceModelRunes {
		return model
	}
	return string(r[:maxSourceModelRunes]) + "..."
}

// wrapWhere is the sentence of wrapText that says where to run the command when
// the path of the repository is not known.
const wrapWhere = "Run it in the directory this session was started in, not in another repository: anjir2 waits for the handoff in this one only."

// wrapText is the wrap request, with the percent of the context, the window it
// is measured against and where that window came from.
func wrapText(seat string, pct int, window int, source string) string {
	return fmt.Sprintf("anjir2: your context is at %d%% of the %s %s window (%s). Write your handoff now: pipe it to `anjir2 handoff write --seat %s` (the goal, the state of the work, the decisions still open, the next steps; at most about 150 lines). "+wrapWhere+" Then end your turn with one line in this session, in the language you write in it: anjir2 clears this session in about 2 minutes, and text typed into this input line and left unsent keeps it. Do nothing else. anjir2 clears this session 2 minutes after the handoff is stored.", pct, windowToken(window), seat, source, seat)
}

// windowToken is a context window as the wrap text shows it: 1M, 128k, or the
// plain number of tokens.
func windowToken(w int) string {
	switch {
	case w >= 1000000 && w%1000000 == 0:
		return fmt.Sprintf("%dM", w/1000000)
	case w >= 1000 && w%1000 == 0:
		return fmt.Sprintf("%dk", w/1000)
	default:
		return strconv.Itoa(w)
	}
}
