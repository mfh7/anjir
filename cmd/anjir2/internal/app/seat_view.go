package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

type quotaKey struct{ harness, model, home string }
type quotaVal struct {
	reading quota.Reading
	checked bool
	err     error
}
type seatQuota struct {
	r    quota.Reader
	seen map[quotaKey]quotaVal
}

func (c *seatQuota) Read(ctx context.Context, l config.Lane) (quota.Reading, bool, error) {
	return c.get(ctx, l, "")
}
func (c *seatQuota) ReadHome(ctx context.Context, l config.Lane, h string) (quota.Reading, bool, error) {
	return c.get(ctx, l, h)
}
func (c *seatQuota) get(ctx context.Context, l config.Lane, h string) (quota.Reading, bool, error) {
	k := quotaKey{l.Harness, l.Model, h}
	if v, ok := c.seen[k]; ok {
		return v.reading, v.checked, v.err
	}
	src := c.r
	if hr, ok := c.r.(quota.HomeReader); ok && h != "" {
		src = homeReader{r: hr, home: h}
	}
	var v quotaVal
	v.reading, v.checked, v.err = src.Read(ctx, l)
	c.seen[k] = v
	return v.reading, v.checked, v.err
}

type viewLane struct {
	config.Lane
	state                string
	fail, usable, exempt bool
}
type seatRow struct {
	lane, wl, compare flow.Lane
	home, tier, who   string
	err               error
	orderOnly         bool
}
type seatViewer struct {
	a     *App
	l     *ledger.Ledger
	p     config.Project
	taken []config.Lane
}

// SeatViews writes the `anjir2 quota --seats` lines for repo to w.
func (a *App) SeatViews(ctx context.Context, repo string, w io.Writer) error {
	p, _, err := config.LoadForRead(repo)
	if err != nil {
		return err
	}
	l, err := ledger.OpenReadOnly(filepath.Join(repo, ledgerPath))
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		dir, err := os.MkdirTemp("", "anjir2-seat-view-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		if l, err = ledger.Open(filepath.Join(dir, "ledger.db")); err != nil {
			return err
		}
	}
	defer l.Close()
	b, home, broken := a.seatBuiltin()
	if b != nil {
		note := b.StaleNote
		b.StaleNote = nil
		defer func() { b.StaleNote = note }()
	}
	opts := a.opts
	opts.Stderr, opts.QuotaOK = io.Discard, ""
	sq := &seatQuota{r: a.quotaReader(p), seen: map[quotaKey]quotaVal{}}
	if sq.r == nil {
		sq.r = quota.Checker{}
	}
	opts.Quota = sq
	v := &seatViewer{a: New(opts), l: l, p: p}
	for _, name := range v.seatNames() {
		s, _ := v.p.Seat(name)
		v.a.passedLanes, v.a.warnedUnreadable, v.a.fallbackFrom = nil, nil, ""
		fmt.Fprintln(w, strings.Join(v.seat(ctx, s, sq), "\n"))
	}
	if broken {
		fmt.Fprintln(w, unusedBrokenLine)
	} else if b != nil {
		if home == "" {
			home, _ = os.UserHomeDir()
		}
		lanes, homes := v.unusedInputs(home)
		for _, line := range b.Unused(ctx, lanes, homes) {
			fmt.Fprintln(w, line)
		}
	}
	return nil
}
func (v *seatViewer) seatNames() []string {
	set := map[string]bool{v.p.Role(config.RoleWriter): true, v.p.Role(config.RoleReviewer): true}
	for _, name := range v.p.SeatNames() {
		s, _ := v.p.Seat(name)
		tier := ""
		if s.Does == config.DoesWrite {
			tier = lanekeys.FirstSet(s.Tier, flow.TierOneShot)
		}
		own, actor, err := ownFields(v.l, v.p, s, tier, flow.Lane{})
		if len(s.Order) > 0 || len(s.Failover) > 0 || (err == nil && (actor || own.Harness != "" || own.Model != "")) {
			set[name] = true
		}
	}
	return slices.Sorted(maps.Keys(set))
}
func (v *seatViewer) reviewerWriter(seat string) string {
	def, best := v.p.Role(config.RoleWriter), ""
	for _, name := range v.p.SeatNames() {
		if s, ok := v.p.Seat(name); ok && s.Does == config.DoesWrite && name != briefWriterSeat && v.p.ReviewerName(s) == seat {
			if name == def {
				return def
			}
			if best == "" || name < best {
				best = name
			}
		}
	}
	return best
}
func sameLane(a, b config.Lane) bool { return a.Harness == b.Harness && a.Model == b.Model }

func (v *seatViewer) resolveSeat(ctx context.Context, s config.Seat) seatRow {
	var r seatRow
	defWriter := v.p.Role(config.RoleWriter)
	var out flow.Request
	switch {
	case s.Name == briefWriterSeat:
		r.lane, _, r.err = v.a.briefWriterLane(ctx, v.l, v.p)
	case s.Name == briefReviewerSeat:
		ds, _ := v.p.Seat(defWriter)
		r.home, _ = reviewerClaudeHome(v.l, v.p.ReviewerName(ds))
		out, r.err = v.a.resolveRequest(ctx, v.l, v.p, flow.Request{Seat: defWriter, Tier: flow.TierReviewed})
		r.wl = flow.Lane{Harness: out.Harness, Model: out.Model, Effort: out.Effort}
		if skip, serr := briefSkip(v.l, v.p, r.wl); out.Harness != "" && serr == nil {
			r.compare, r.who = skip.lane, skip.who
		}
		if r.err == nil {
			var reason error
			r.lane, _, reason, r.err = v.a.briefSeatLaneResolve(ctx, v.l, v.p, r.wl, out.ReviewerSeat, flow.Lane{})
			if r.err == nil {
				r.err = reason
			}
		}
	case s.Does == config.DoesWrite:
		r.tier = lanekeys.FirstSet(s.Tier, flow.TierOneShot)
		r.home, _ = writerClaudeHome(v.l, v.p, s.Name)
		out, r.err = v.a.resolveRequest(ctx, v.l, v.p, flow.Request{Seat: s.Name})
		r.lane = flow.Lane{Harness: out.Harness, Model: out.Model, Effort: out.Effort}
	default:
		w := v.reviewerWriter(s.Name)
		switch {
		case w != "":
			r.home, _ = reviewerClaudeHome(v.l, s.Name)
			out, r.err = v.a.resolveRequest(ctx, v.l, v.p, flow.Request{Seat: w, Tier: flow.TierReviewed})
			r.lane = out.Reviewer
			r.wl = flow.Lane{Harness: out.Harness, Model: out.Model, Effort: out.Effort}
			r.compare, r.who = r.wl, "the writer"
		case s.Name == v.p.Role(config.RoleSpec):
			out, r.err = v.a.resolveRequest(ctx, v.l, v.p, flow.Request{Seat: defWriter, Tier: flow.TierSpec})
			r.lane = out.SpecLane
			r.wl = flow.Lane{Harness: out.Harness, Model: out.Model, Effort: out.Effort}
			r.orderOnly = true
			r.compare, r.who = r.wl, "the writer"
		default:
			r.lane, _, r.err = v.a.handLane(ctx, v.l, v.p, s, flow.Lane{}, nil, func() error { return fmt.Errorf("seat %q has no lane", s.Name) })
			if r.err == nil {
				r.err = checkSeatModels(v.p, s.Name, r.lane)
			}
			if r.err == nil {
				r.err = checkModelTime(v.p, r.lane, time.Now())
			}
		}
	}
	return r
}

func (v *seatViewer) listLanes(s config.Seat, r seatRow) (ls []viewLane, n int) {
	add := func(l config.Lane, fail, exempt bool) {
		if slices.ContainsFunc(ls, func(x viewLane) bool { return sameLane(x.Lane, l) }) {
			return
		}
		ls = append(ls, viewLane{Lane: l, fail: fail, exempt: exempt})
	}
	keys := lanekeys.KeysOf(v.p, s.Name, r.tier)
	actorName, _ := lanekeys.FromSettings(v.l, "", keys.Actor)
	actorName = lanekeys.FirstSet(actorName, s.Lane.Actor)
	isSpec := s.Name == v.p.Role(config.RoleSpec)
	if actor, ok := v.p.Actor(actorName); actorName != "" && ok {
		model, _ := lanekeys.FromSettings(v.l, "", keys.Model)
		model = lanekeys.FirstSet(model, actor.Model, s.Lane.Model)
		for _, w := range actor.Workstations {
			add(config.Lane{Harness: w, Model: model}, false, isSpec)
		}
	} else if isSpec && r.wl.Harness != "" {
		if first, err := specLane(v.l, v.p, r.wl); err == nil && first.Harness != "" && first.Model != "" {
			add(first, false, true)
		}
	} else if own, _, err := ownFields(v.l, v.p, s, r.tier, flow.Lane{}); err == nil && own.Harness != "" && own.Model != "" {
		add(own, false, false)
	}
	rest := map[bool][]config.Lane{true: v.p.Roster, false: s.Order}[s.Name == v.p.Role(config.RoleWriter) || s.Name == v.p.Role(config.RoleReviewer)]
	for _, c := range rest {
		add(c, false, false)
	}
	n = len(ls)
	for _, c := range s.Failover {
		add(c, true, false)
	}
	return ls, n
}

func (v *seatViewer) laneState(ctx context.Context, sq *seatQuota, s config.Seat, r seatRow, l config.Lane, exempt bool) (string, bool) {
	if why := v.a.harnessMissing(l.Harness); why != "" {
		return why, false
	}
	if len(s.Models) > 0 && !slices.Contains(s.Models, l.Model) {
		return "not in the seat's models", false
	}
	if r.who != "" && !exempt && (!r.orderOnly || slices.ContainsFunc(s.Order, func(o config.Lane) bool { return sameLane(o, l) })) &&
		lanekeys.SameModel(r.compare, flow.Lane{Harness: l.Harness, Model: l.Model, Effort: l.Effort}) {
		return r.who + "'s model", false
	}
	if window, off := v.p.ModelOff(l.Model, time.Now()); off {
		return "not during " + window, false
	}
	verdict, reading, err := quota.Judge(ctx, homeReader{r: sq, home: r.home}, l)
	switch verdict {
	case quota.Unchecked:
		return "no quota check", true
	case quota.Unreadable:
		return fmt.Sprintf("unreadable (%s), launches with a warning", quota.ReasonToken(quota.Reason(err))), true
	case quota.Refused:
		return quota.RefusedText(quota.RefusedStatus(err)), false
	case quota.Empty:
		return map[bool]string{true: "subscription not active", false: "0 percent left"}[reading.Inactive], false
	case quota.Readable:
		line := v.a.askLine(v.p, l.Model)
		if reading.Percent < line {
			return fmt.Sprintf("%d percent left, under its ask line %d", reading.Percent, line), false
		}
		return fmt.Sprintf("%d percent left", reading.Percent), true
	}
	return "no quota check", true
}
func (v *seatViewer) seat(ctx context.Context, s config.Seat, sq *seatQuota) []string {
	r := v.resolveSeat(ctx, s)
	ls, n := v.listLanes(s, r)
	for i := range ls {
		ls[i].state, ls[i].usable = v.laneState(ctx, sq, s, r, ls[i].Lane, ls[i].exempt)
	}
	idx := slices.IndexFunc(ls[:n], func(x viewLane) bool { return sameLane(x.Lane, r.lane) })
	if r.err == nil && idx < 0 {
		st, _ := v.laneState(ctx, sq, s, r, r.lane, false)
		ls = append([]viewLane{{Lane: r.lane, state: st}}, ls...)
	}
	lines := []string{s.Name}
	home := r.home
	if home == "" {
		home = os.Getenv("CLAUDE_CONFIG_DIR")
	}
	for i, l := range ls {
		if l.usable && !l.fail && (r.err != nil || i < idx) {
			l.state += "; not tried for this seat"
		}
		if suffix := v.loginRefusedSuffix(l.Lane, home); suffix != "" {
			l.state += suffix
		}
		tag := "  " + map[bool]string{true: "failover "}[l.fail]
		lines = append(lines, fmt.Sprintf("%s%s/%s: %s", tag, l.Harness, l.Model, l.state))
	}
	if r.err != nil {
		return append(lines, "  refused: "+r.err.Error())
	}
	v.taken = append(v.taken, config.Lane{Harness: r.lane.Harness, Model: r.lane.Model})
	return append(lines, fmt.Sprintf("  takes: %s/%s", r.lane.Harness, r.lane.Model))
}

// loginRefusedSuffix is the refused-login tail of a lane's state: the stored
// time of the lane's last refused login. An unreadable or unparsable record
// prints nothing.
func (v *seatViewer) loginRefusedSuffix(l config.Lane, home string) string {
	if v.l == nil {
		return ""
	}
	raw, ok, err := v.l.Setting(flow.LoginRefusedKey(l.Harness, l.Model, home))
	if err != nil || !ok {
		return ""
	}
	at, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return ""
	}
	return "; login refused in its last run, " + at.UTC().Format(time.RFC3339)
}
