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
	p, l := v.p, v.l
	var out, modelOnly []quota.UnusedLane
	add := func(h, m string) {
		if ul := (quota.UnusedLane{Harness: h, Model: m}); (h != "" || m != "") && !slices.Contains(out, ul) {
			out = append(out, ul)
		}
	}
	for _, ln := range p.Roster {
		add(ln.Harness, ln.Model)
	}
	for _, a := range p.Actors {
		for _, w := range a.Workstations {
			add(w, a.Model)
		}
	}
	for _, name := range p.SeatNames() {
		s, _ := p.Seat(name)
		for _, lns := range [][]config.Lane{s.Order, s.Failover} {
			for _, ln := range lns {
				add(ln.Harness, ln.Model)
			}
		}
		name, _ := lanekeys.FromSettings(l, "", lanekeys.KeysOf(p, s.Name, "").Actor)
		actor, hasActor := p.Actor(lanekeys.FirstSet(name, s.Lane.Actor))
		for _, tier := range []string{"", flow.TierOneShot, flow.TierReviewed, flow.TierSpec} {
			own, _, err := ownFields(l, p, s, tier, flow.Lane{})
			if err != nil {
				continue
			}
			if hasActor {
				model := lanekeys.FirstSet(own.Model, actor.Model)
				for _, w := range actor.Workstations {
					add(w, model)
				}
			}
			switch {
			case own.Harness == "" && own.Model == "":
			case own.Harness == "":
				modelOnly = append(modelOnly, quota.UnusedLane{Model: own.Model})
			case own.Model == "":
				if own.Harness == "claude" || own.Harness == "codex" {
					add(own.Harness, "")
				}
			default:
				add(own.Harness, own.Model)
			}
		}
	}
	for _, ln := range v.taken {
		add(ln.Harness, ln.Model)
	}
	for _, ml := range modelOnly {
		if !slices.ContainsFunc(out, func(ul quota.UnusedLane) bool { return ul.Model == ml.Model }) {
			add(ml.Harness, ml.Model)
		}
	}
	return out, v.usedHomes(out, home)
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
