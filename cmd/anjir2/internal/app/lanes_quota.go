package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// errQuotaEmpty marks a lane with no quota left: it cannot run, and a fallback
// lane takes its place.
var errQuotaEmpty = errors.New("0 percent left")

// quotaReader is the reader every lane read goes through: Opts.Quota when it is
// set, else the project's quota_cmd, else the per-user built-in reader, else
// nil when no check is configured.
func (a *App) quotaReader(p config.Project) quota.Reader {
	if a.opts.Quota != nil {
		return a.opts.Quota
	}
	if strings.TrimSpace(p.QuotaCmd) != "" {
		return quota.Checker{Cmd: p.QuotaCmd}
	}
	return a.opts.BuiltinQuota
}

// homeReader binds one Claude home to the reader that can read a lane with it:
// every Read asks the reader's ReadHome for that home.
type homeReader struct {
	r    quota.HomeReader
	home string
}

func (h homeReader) Read(ctx context.Context, lane config.Lane) (quota.Reading, bool, error) {
	return h.r.ReadHome(ctx, lane, h.home)
}

// laneReader is the reader one lane read goes through: quotaReader, wrapped in
// homeReader when the reader can take the Claude home the lane's pane runs
// with. A reader without the method, and a lane with no home, read as today.
func (a *App) laneReader(p config.Project, claudeHome string) quota.Reader {
	r := a.quotaReader(p)
	if claudeHome == "" {
		return r
	}
	if hr, ok := r.(quota.HomeReader); ok {
		return homeReader{r: hr, home: claudeHome}
	}
	return r
}

// askBelow is the ask line a pick judges a lane by: the project's quota_ask for
// the lane's model, which is 10 unless [models."<model>"] sets it (D-391,
// D-398). With the user's answer (--quota-ok D-n) no lane asks, so the pick
// only skips a lane with 0 percent left (D-661 U2 a).
func (a *App) askBelow(p config.Project) func(model string) int {
	if a.quotaOK > 0 {
		return nil
	}
	return p.QuotaAsk
}

// askLine is the ask line of one lane's model: 0 with the user's answer, so no
// lane is under its line for this run.
func (a *App) askLine(p config.Project, model string) int {
	if below := a.askBelow(p); below != nil {
		return below(model)
	}
	return 0
}

// continueQuotaPrefix is the prefix of a continue's quota question and of the
// --quota-ok refusal that names it: the task the continue runs.
func continueQuotaPrefix(id string) string {
	return "quota: continue " + id + ":"
}

// markUnreadable records that the continue already warned about the lane, so
// its next unreadable read stays quiet. A lane judged before beginRun (a test's
// App) gets the map here.
func (a *App) markUnreadable(lane flow.Lane) {
	if a.warnedUnreadable == nil {
		a.warnedUnreadable = map[string]bool{}
	}
	a.warnedUnreadable[laneName(lane)] = true
}

// continueQuota is the continue's quota check: it runs once before the claim,
// with the lane and the stage the continue starts. A lane with no quota left,
// one whose own login was refused, or one under its ask line without the user's
// answer, refuses the continue; an unreadable read warns once per lane and takes
// the lane (D-395 a, D-742). A reviewer round with another lane to move to
// (roundHasAlternatives) is let through at 0 percent: the round itself moves. The
// read uses the Claude home the stage's pane launches with: the stored writer's
// for a writer stage, the reviewer seat's setting for a reviewer stage.
func (a *App) continueQuota(repo string, l *ledger.Ledger, p config.Project, id string) func(context.Context, flow.Lane, flow.ContinueNext) error {
	prefix := continueQuotaPrefix(id)
	again := "continue " + id + " again"
	stored, storedErr := storedRequest(l, id)
	return func(ctx context.Context, lane flow.Lane, next flow.ContinueNext) error {
		if storedErr != nil {
			return storedErr
		}
		home, err := continueStageHome(l, p, stored, next)
		if err != nil {
			return err
		}
		verdict, reading, readErr := quota.Judge(ctx, a.laneReader(p, home), config.Lane{Harness: lane.Harness, Model: lane.Model, Effort: lane.Effort})
		under := quota.Under{Lane: config.Lane{Harness: lane.Harness, Model: lane.Model, Effort: lane.Effort}, Reading: reading}
		switch verdict {
		case quota.Unchecked:
			// Nothing was read: the lane is taken.
		case quota.Unreadable:
			if !a.warnedUnreadable[laneName(lane)] {
				fmt.Fprintf(a.stderr(), "warning: %s: quota unreadable, launching anyway: %v\n", laneName(lane), readErr)
			}
			a.markUnreadable(lane)
		case quota.Readable:
			under.Line = a.askLine(p, lane.Model)
			if reading.Percent < under.Line {
				ue := &quota.UnderError{Lanes: []quota.Under{under}}
				return a.askQuotaAs(repo, l, prefix, ue, ue, again)
			}
		case quota.Empty:
			if !roundHasAlternatives(stored, lane, next) {
				return fmt.Errorf("quota: %s has %w; the continue at %s needs it: continue after its reset", laneName(lane), errQuotaEmpty, next)
			}
		case quota.Refused:
			return fmt.Errorf("quota: %s: %s; the continue at %s needs it: log in, then continue again", laneName(lane), quota.RefusedText(quota.RefusedStatus(readErr)), next)
		}
		if a.quotaOK > 0 {
			_ = l.SetSetting(quotaOKKey(a.quotaOK), id)
		}
		return nil
	}
}

// roundHasAlternatives reports whether the reviewer round a continue starts can
// move to another lane when lane, its first one, has 0 percent left. A
// verification moves only to a lane with the same model.
func roundHasAlternatives(stored flow.Request, lane flow.Lane, next flow.ContinueNext) bool {
	switch next {
	case flow.NextReview:
		// A round with a cap waiver never goes back to an earlier lane.
		return len(stored.ReviewerAlts) > 0 || len(stored.ReviewerBefore) > 0 && stored.ReviewerOverCap == ""
	case flow.NextBrief:
		return len(stored.BriefAlts) > 0
	case flow.NextVerify:
		return len(flow.SameModelLanes(stored, lane)) > 1
	}
	return false
}

// continueStageHome is the Claude home the lane a continue starts runs with,
// read as the flow launches it. A writer stage launches the stored writer home,
// the value startWriter sets, so a setting changed since the run never reaches
// it. A reviewer stage reads the reviewer seat's setting, as the launch does.
func continueStageHome(l *ledger.Ledger, p config.Project, stored flow.Request, next flow.ContinueNext) (string, error) {
	switch next {
	case flow.NextWriter, flow.NextGate, flow.NextReviewFix:
		return stored.WriterClaudeHome, nil
	case flow.NextReview, flow.NextVerify, flow.NextBrief:
		return reviewerClaudeHome(l, storedReviewerSeat(p, stored))
	}
	return "", nil
}

// specQuota checks the spec lane before the spec phase starts. A lane under
// its ask line, with no quota left or with a refused login falls back only in
// the spec seat's own lanes, never the roster (D-2634, D-2636). With no lane
// left an *quota.UnderError is returned as it is; any other refusal names the
// seat's lanes to add.
func (a *App) specQuota(ctx context.Context, l *ledger.Ledger, p config.Project, spec, worker flow.Lane, specSeat string) (flow.Lane, error) {
	candidates := specFallbacks(p, specSeat, worker)
	picked, _, err := a.fillFrom(true, func() (flow.Lane, string, error) {
		lane, _, err := a.givenLane(ctx, l, p, spec, candidates, "")
		return lane, "", err
	})
	var ue *quota.UnderError
	if err != nil && !errors.As(err, &ue) {
		return picked, fmt.Errorf("%w: add a lane to the lanes of [seats.%s] in .anjir2/project.toml", err, specSeat)
	}
	return picked, err
}

// givenLane checks a lane that a flag, a ledger setting or the seat file named,
// before the launch. A lane at or above its ask line is kept, and a read that
// fails warns and keeps the lane, so a broken check never refuses a launch
// (D-395 a). A lane with no quota left, one whose own login was refused
// (D-2147 b1), or one under its ask line, falls back
// to the first candidate that is not the same lane, in roster order (D-391 a,
// D-394 i, D-405 b); with no candidate left the launch waits for the user's
// answer, or is refused when the lane has no quota left at all. The bool
// reports a fallback lane. claudeHome is the Claude home the lane's pane runs
// with, "" for a lane with none, and l is the ledger the read stores a reset
// time in (see launchReader): a nil l stores nothing.
func (a *App) givenLane(ctx context.Context, l *ledger.Ledger, p config.Project, lane flow.Lane, candidates []config.Lane, claudeHome string) (flow.Lane, bool, error) {
	verdict, reading, readErr := quota.Judge(ctx, a.launchReader(l, p, claudeHome), config.Lane{Harness: lane.Harness, Model: lane.Model, Effort: lane.Effort})
	under := quota.Under{Lane: config.Lane{Harness: lane.Harness, Model: lane.Model, Effort: lane.Effort}, Reading: reading, Status: quota.RefusedStatus(readErr)}
	switch verdict {
	case quota.Unchecked:
		return lane, false, nil
	case quota.Unreadable:
		fmt.Fprintf(a.stderr(), "warning: %s: quota unreadable, launching anyway: %v\n", laneName(lane), readErr)
		a.markUnreadable(lane)
		return lane, false, nil
	case quota.Readable:
		under.Line = a.askLine(p, lane.Model)
		if reading.Percent >= under.Line {
			return lane, false, nil
		}
	}
	a.passedLanes = append(a.passedLanes, lane)
	rest := make([]config.Lane, 0, len(candidates))
	for _, c := range candidates {
		if c.Harness == lane.Harness && c.Model == lane.Model {
			continue
		}
		rest = append(rest, c)
	}
	rest = a.dropOffLanes(p, rest)
	if len(rest) == 0 {
		// A lane with no quota left keeps QCHK1's refusal: nobody can run it.
		if verdict == quota.Empty {
			return lane, false, fmt.Errorf("quota: %s has %w and no %s lane to fall back to", laneName(lane), errQuotaEmpty, a.fallbackList())
		}
		return lane, false, &quota.UnderError{Lanes: []quota.Under{under}}
	}
	picked, err := a.pickLane(ctx, l, p, rest, claudeHome)
	if err != nil {
		var ue *quota.UnderError
		if errors.As(err, &ue) {
			return lane, false, &quota.UnderError{Lanes: append([]quota.Under{under}, ue.Lanes...)}
		}
		return lane, false, err
	}
	if verdict == quota.Empty {
		a.fallbackNotice(fmt.Sprintf("quota: %s has %v; falling back in %s order to %s", laneName(lane), errQuotaEmpty, a.fallbackList(), laneName(picked)))
		a.noteLaunchLane(laneName(lane), laneName(picked), errQuotaEmpty.Error())
	} else if verdict == quota.Refused {
		a.fallbackNotice(fmt.Sprintf("quota: %s: %s; falling back in %s order to %s", laneName(lane), quota.RefusedText(under.Status), a.fallbackList(), laneName(picked)))
		a.noteLaunchLane(laneName(lane), laneName(picked), quota.RefusedText(under.Status))
	} else {
		a.fallbackNotice(fmt.Sprintf("quota: %s has %d percent left, under its ask line %d; falling back in %s order to %s", laneName(lane), reading.Percent, under.Line, a.fallbackList(), laneName(picked)))
		a.noteLaunchLane(laneName(lane), laneName(picked), fmt.Sprintf("%d percent left, under its ask line %d", reading.Percent, under.Line))
	}
	return flow.Lane{Harness: picked.Harness, Model: picked.Model, Effort: picked.Effort}, true, nil
}

// actorFallback is the lane a seat outside the writer and reviewer roles takes
// when no workstation of its actor passes the quota check (tried): the first
// lane of fallback, its own lanes, that passes (D-2634). A role seat, unless
// seatOnly (the spec lane, whose seat may also fill a role), or one with no
// lane left, keeps the actor's error err.
func (a *App) actorFallback(ctx context.Context, l *ledger.Ledger, p config.Project, seat string, tried, fallback []config.Lane, claudeHome string, err error, seatOnly bool) (flow.Lane, error) {
	if !seatOnly && (p.IsRoleSeat(seat, config.RoleWriter) || p.IsRoleSeat(seat, config.RoleReviewer)) {
		return flow.Lane{}, err
	}
	var rest []config.Lane
	for _, c := range fallback {
		if !slices.ContainsFunc(tried, func(t config.Lane) bool { return t.Harness == c.Harness && t.Model == c.Model }) {
			rest = append(rest, c)
		}
	}
	if rest = a.dropOffLanes(p, rest); len(rest) == 0 {
		return flow.Lane{}, err
	}
	picked, perr := a.pickLane(ctx, l, p, rest, claudeHome)
	if perr != nil {
		var ue, fe *quota.UnderError
		if errors.As(err, &ue) && errors.As(perr, &fe) {
			return flow.Lane{}, &quota.UnderError{Lanes: append(slices.Clone(ue.Lanes), fe.Lanes...)}
		}
		return flow.Lane{}, err
	}
	lane := flow.Lane{Harness: picked.Harness, Model: picked.Model, Effort: picked.Effort}
	a.fallbackNotice(fmt.Sprintf("quota: no workstation of seat %s's actor passes its quota check; falling back in %s order to %s", seat, a.fallbackList(), laneName(lane)))
	a.noteLaunchLane("seat "+seat, laneName(lane), "no workstation of its actor passes its quota check")
	return lane, nil
}

// noteLaunchLane records one line of a lane this launch replaced, in pick
// order, for the task's dispatch events.
func (a *App) noteLaunchLane(from, to, reason string) {
	a.launchLanes = append(a.launchLanes, fmt.Sprintf("launch lane: %s -> %s: %s", from, to, reason))
}

// fallbackNotice prints one fallback line and sends the run's one desktop
// notice to the user, so a replaced lane reaches the user directly (E1 O3 b).
// A second fallback in the same run only prints: the user saw the first one.
func (a *App) fallbackNotice(line string) {
	fmt.Fprintf(a.stderr(), "%s\n", line)
	if a.fallbackNotified || a.runRepo == "" {
		return
	}
	a.fallbackNotified = true
	ctx, cancel := context.WithTimeout(context.Background(), openDecisionTimeout)
	defer cancel()
	title := fmt.Sprintf("anjir2 %s: a lane fell back", filepath.Base(a.runRepo))
	_ = decisionUserNotifier(a, a.runRepo).ShowNotification(ctx, title, strings.TrimPrefix(line, "quota: "))
}
