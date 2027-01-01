package app

import (
	"path/filepath"
	"slices"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/quota"
	"github.com/mfh7/anjir/v2/internal/seathold"
)

const unusedBrokenLine = "unused accounts: not checked, ~/.anjir2/quota.toml does not load"

// seatBuiltin is the built-in reader the seats and the unused list share; the
// bool reports a settings file that did not load.
func (a *App) seatBuiltin() (*quota.Builtin, string, bool) {
	for _, r := range []quota.Reader{a.opts.Quota, a.opts.BuiltinQuota} {
		switch q := r.(type) {
		case *defaultQuota:
			q.loadReader()
			switch rd := q.reader.(type) {
			case *quota.Builtin:
				return rd, q.home, false
			case brokenSettings:
				return nil, q.home, true
			}
		case *quota.Builtin:
			return q, "", false
		case brokenSettings:
			return nil, "", true
		}
	}
	return nil, "", false
}

func (v *seatViewer) unusedInputs(home string) ([]quota.UnusedLane, []string) {
	lanes, _, homes := v.seatInputs(home)
	return lanes, homes
}

func (v *seatViewer) seatInputs(home string) ([]quota.UnusedLane, []quota.SubscriptionSeat, []string) {
	p, l := v.p, v.l
	var out, modelOnly []quota.UnusedLane
	per := map[string][]quota.UnusedLane{}
	add := func(dst *[]quota.UnusedLane, h, m string) {
		if ul := (quota.UnusedLane{Harness: h, Model: m}); (h != "" || m != "") && !slices.Contains(*dst, ul) {
			*dst = append(*dst, ul)
		}
	}
	addSeat := func(name, h, m string) {
		ls := per[name]
		if ul := (quota.UnusedLane{Harness: h, Model: m}); (h != "" || m != "") && !slices.Contains(ls, ul) {
			per[name] = append(ls, ul)
		}
	}
	for _, ln := range p.Roster {
		add(&out, ln.Harness, ln.Model)
		addSeat("the roster", ln.Harness, ln.Model)
	}
	for _, a := range p.Actors {
		for _, w := range a.Workstations {
			add(&out, w, a.Model)
		}
	}
	for _, name := range p.SeatNames() {
		s, _ := p.Seat(name)
		for _, lns := range [][]config.Lane{s.Order, s.Failover} {
			for _, ln := range lns {
				add(&out, ln.Harness, ln.Model)
				addSeat(name, ln.Harness, ln.Model)
			}
		}
		actorName, _ := lanekeys.FromSettings(l, "", lanekeys.KeysOf(p, s.Name, "").Actor)
		actor, hasActor := p.Actor(lanekeys.FirstSet(actorName, s.Lane.Actor))
		for _, tier := range []string{"", flow.TierOneShot, flow.TierReviewed, flow.TierSpec} {
			own, _, err := ownFields(l, p, s, tier, flow.Lane{})
			if err != nil {
				continue
			}
			if hasActor {
				model := lanekeys.FirstSet(own.Model, actor.Model)
				for _, w := range actor.Workstations {
					add(&out, w, model)
					addSeat(name, w, model)
				}
			}
			switch {
			case own.Harness == "" && own.Model == "":
			case own.Harness == "":
				modelOnly = append(modelOnly, quota.UnusedLane{Model: own.Model})
			case own.Model == "":
				if own.Harness == "claude" || own.Harness == "codex" {
					add(&out, own.Harness, "")
					addSeat(name, own.Harness, "")
				}
			default:
				add(&out, own.Harness, own.Model)
				addSeat(name, own.Harness, own.Model)
			}
		}
	}
	for _, ln := range v.taken {
		add(&out, ln.Harness, ln.Model)
	}
	for _, ml := range modelOnly {
		if !slices.ContainsFunc(out, func(ul quota.UnusedLane) bool { return ul.Model == ml.Model }) {
			add(&out, ml.Harness, ml.Model)
		}
	}
	var seats []quota.SubscriptionSeat
	if len(per["the roster"]) > 0 {
		seats = append(seats, quota.SubscriptionSeat{Name: "the roster", Lanes: per["the roster"]})
	}
	for _, name := range p.SeatNames() {
		lanes := per[name]
		if len(lanes) == 0 && (name == p.Role(config.RoleManager) || name == p.Role(config.RoleArchitect)) {
			lanes = []quota.UnusedLane{{Harness: "claude"}}
		}
		homes, bad := v.seatHomes(name, home)
		seats = append(seats, quota.SubscriptionSeat{Name: name, Lanes: lanes, Homes: homes, HomeUnreadable: bad})
	}
	return out, seats, v.usedHomes(out, home)
}

func (v *seatViewer) seatHomes(name, home string) ([]string, bool) {
	p, l := v.p, v.l
	if name == "the roster" || name == briefWriterSeat || name == p.Role(config.RoleSpec) || name == p.Role(config.RolePlan) {
		return nil, false
	}
	if name == briefReviewerSeat {
		var homes []string
		badRead := false
		for _, w := range p.SeatNames() {
			if s, ok := p.Seat(w); ok && w != briefWriterSeat && s.Does == config.DoesWrite {
				h, err := reviewerClaudeHome(l, p.ReviewerName(s))
				if err != nil {
					badRead = true
					continue
				}
				homes = append(homes, h)
			}
		}
		return homes, badRead && len(homes) == 0
	}
	if name == p.Role(config.RoleManager) || name == p.Role(config.RoleArchitect) {
		if home == "" {
			return nil, false
		}
		fallback, err := seathold.ClaudeHomeFallback(l, filepath.Join(home, ".claude"))
		if err != nil {
			return nil, true
		}
		role := config.RoleManager
		if name == p.Role(config.RoleArchitect) {
			role = config.RoleArchitect
		}
		h, err := seathold.ClaudeHome(l, role, fallback)
		if err != nil {
			return nil, true
		}
		return []string{h}, false
	}
	s, ok := p.Seat(name)
	if !ok || (s.Does != config.DoesWrite && s.Does != config.DoesReview) {
		return nil, false
	}
	h, err := reviewerClaudeHome(l, name)
	if s.Does == config.DoesWrite {
		h, err = writerClaudeHome(l, p, name)
	}
	if err != nil {
		return nil, true
	}
	if h == "" {
		return nil, false
	}
	return []string{h}, false
}

// subscriptionInputs returns each seat's lanes and homes plus the unused union.
func (v *seatViewer) subscriptionInputs(home string) ([]quota.SubscriptionSeat, []quota.UnusedLane, []string) {
	lanes, seats, homes := v.seatInputs(home)
	return seats, lanes, homes
}

func (v *seatViewer) usedHomes(lanes []quota.UnusedLane, home string) []string {
	p, l := v.p, v.l
	var homes []string
	add := func(h string) {
		if h != "" && !slices.Contains(homes, h) {
			homes = append(homes, h)
		}
	}
	claudeAnthropic := slices.ContainsFunc(lanes, func(ul quota.UnusedLane) bool {
		return ul.Harness == "claude" && quota.Provider(config.Lane{Harness: ul.Harness, Model: ul.Model}) == "anthropic"
	})
	if claudeAnthropic {
		for _, name := range p.SeatNames() {
			if s, _ := p.Seat(name); s.Does == config.DoesWrite || s.Does == config.DoesReview {
				if val, ok, err := l.Setting("seat." + name + ".claude-home"); err == nil && ok {
					add(val)
				}
			}
		}
	}
	if home != "" {
		def := filepath.Join(home, ".claude")
		add(def)
		fallback, err := seathold.ClaudeHomeFallback(l, def)
		if err == nil {
			add(fallback)
		}
		for _, role := range []string{config.RoleManager, config.RoleArchitect} {
			if err == nil {
				if h, err := seathold.ClaudeHome(l, role, fallback); err == nil {
					add(h)
				}
			}
		}
	}
	return homes
}
