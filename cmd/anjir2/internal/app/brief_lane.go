package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// briefReviewerSeat is the built-in seat that chooses the brief round's lane.
const briefReviewerSeat = "brief-reviewer"

// briefLane fills the brief review lane, except for a --brief-fixed run
// outside the spec tier and a --no-brief-round run: those runs have no brief
// round (flow's briefReview answers the gaps or skips the round), so they
// leave the seat's lane, which would never launch, unread. A --no-brief-round
// run still checks a repeated title first. Every other run tries to resolve a
// lane: one the request already holds (a one-shot run's --reviewer-* flags
// with --decision), else the brief-reviewer seat's (briefSeatLane) on every
// tier, independent of the run's reviewer. That can leave the round with no
// reviewer. A spec run checks --brief-fixed after the lane, since its children
// take that lane for their own brief rounds. Both paths end with the link to
// the stopped task the run replaces (supersedesLink).
func (a *App) briefLane(ctx context.Context, l *ledger.Ledger, p config.Project, req flow.Request) (flow.Request, error) {
	if req.BriefFixed == "" {
		if err := checkBriefRepeat(l, req.Title); err != nil {
			return req, err
		}
		if req.NoBriefRound {
			return supersedesLink(l, req)
		}
	} else if req.Tier != flow.TierSpec {
		if err := checkBriefFixed(l, req.BriefFixed, req.Prompt); err != nil {
			return req, err
		}
		return supersedesLink(l, req)
	}
	seat := req.ReviewerSeat
	if seat == "" {
		seat = p.Role(config.RoleReviewer)
	}
	worker := flow.Lane{Harness: req.Harness, Model: req.Model, Effort: req.Effort}
	lane, alts, err := a.briefSeatLane(ctx, l, p, worker, seat, req.BriefReviewer)
	if err != nil {
		return req, err
	}
	req.BriefReviewer, req.BriefAlts = lane, alts
	if req.BriefFixed != "" {
		if err := checkBriefFixed(l, req.BriefFixed, req.Prompt); err != nil {
			return req, err
		}
	}
	req, err = supersedesLink(l, req)
	if err != nil {
		return req, err
	}
	if err := a.checkBriefRounds(l, req); err != nil {
		return req, err
	}
	return a.briefFixers(ctx, l, p, req), nil
}

// Refusal texts of --no-brief-round in the app layer. The scope text matches
// the command line's.
const (
	noBriefRoundScopeRefusal   = "run: --no-brief-round takes exactly one --scope path: the one file the change touches"
	noBriefRoundNotFileRefusal = "run: --no-brief-round needs one regular file as its scope path: %s is not one"
	noBriefRoundTierRefusal    = "run: --no-brief-round needs the one-shot tier: the resolved tier is %s"
	noBriefRoundSeatRefusal    = "run: --no-brief-round needs the one-shot tier: seat %s raises it to %s"
)

// refuseNoBriefRound refuses a --no-brief-round run that does not qualify.
// The seat's tier is read here because pickWriterSeat raises it later in the
// run; its error is left to the run's refusal.
func refuseNoBriefRound(repo string, p config.Project, req flow.Request) error {
	if !req.NoBriefRound {
		return nil
	}
	if len(req.Scope) != 1 {
		return errors.New(noBriefRoundScopeRefusal)
	}
	path := req.Scope[0]
	info, err := os.Lstat(filepath.Join(repo, filepath.FromSlash(path)))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// A missing path reaches here only when --new names it: CheckScope
		// already refused any other missing path.
	case err != nil:
		return err
	case !info.Mode().IsRegular():
		return fmt.Errorf(noBriefRoundNotFileRefusal, path)
	}
	before := req.Tier
	if before == "" {
		before = flow.TierOneShot
	}
	_, raised, err := pickWriterSeat(p, req)
	if err != nil {
		return nil
	}
	tier := raised.Tier
	if tier == "" {
		tier = flow.TierOneShot
	}
	if tier == flow.TierOneShot {
		return nil
	}
	if tier != before {
		return fmt.Errorf(noBriefRoundSeatRefusal, raised.Seat, tier)
	}
	return fmt.Errorf(noBriefRoundTierRefusal, tier)
}

// supersedesLink fills the link from a run to the stopped task it replaces:
// --supersedes T-n, else the --brief-fixed task. It refuses a task that does
// not exist or is not stopped.
func supersedesLink(l *ledger.Ledger, req flow.Request) (flow.Request, error) {
	if req.Supersedes == "" {
		req.Supersedes = req.BriefFixed
	}
	if req.Supersedes == "" {
		return req, nil
	}
	task, err := l.Task(req.Supersedes)
	if err != nil {
		return req, fmt.Errorf("--supersedes %s: %w", req.Supersedes, err)
	}
	if task.Status != "stopped" {
		return req, fmt.Errorf("--supersedes %s: the task is %s, not stopped", req.Supersedes, task.Status)
	}
	return req, nil
}

// checkBriefFixed refuses a --brief-fixed whose task is not stopped with a
// blocking brief verdict, whose gaps an earlier run answered or claimed, or
// whose stored Prompt or stored BriefOriginal is the same text as prompt: a
// relaunch whose patch did not apply would run the brief the review blocked,
// with the review skipped. BriefOriginal is the text before a correction, so
// both texts it supplies are refused.
func checkBriefFixed(l *ledger.Ledger, id, prompt string) error {
	task, err := l.Task(id)
	if err != nil {
		return fmt.Errorf("--brief-fixed %s: %w", id, err)
	}
	if task.Status != "stopped" {
		return fmt.Errorf("--brief-fixed %s: the task is %s, not stopped", id, task.Status)
	}
	events, err := l.Events(id)
	if err != nil {
		return err
	}
	v := ledger.NewestBriefVerdict(events)
	if !v.Blocking && flow.VerificationStopped(events) {
		return fmt.Errorf("--brief-fixed %s: the task stopped at its verification, not at a brief review; %s", id, flow.VerificationNext(id, events))
	}
	if !v.Blocking {
		if v.Found && v.EarlierBlock {
			return fmt.Errorf("--brief-fixed %s: its brief passed after a correction, so it has no open gaps; relaunch without --brief-fixed", id)
		}
		return fmt.Errorf("--brief-fixed %s: the task has no \"brief: blocking\" verdict", id)
	}
	// A task without a stored request (started before schema v4) has no brief
	// to compare.
	if _, _, ok, err := l.TaskRequest(id); err != nil {
		return err
	} else if ok {
		stored, err := storedRequest(l, id)
		if err != nil {
			return err
		}
		// The size shows a run that got only its title line as one line
		// (GitHub issue #21).
		if stored.Prompt == prompt || (stored.BriefOriginal != "" && stored.BriefOriginal == prompt) {
			return fmt.Errorf("--brief-fixed %s: the brief is the same text %s ran (%s); patch the brief before the relaunch", id, id, textSize(prompt))
		}
	}
	if held, err := briefClaimHeld(l, id); err != nil {
		return err
	} else if held {
		return fmt.Errorf("--brief-fixed %s: its brief gaps were already answered", id)
	}
	answered, err := l.EventLines("verdict", "brief: gaps of "+id+" answered")
	if err != nil {
		return err
	}
	if len(answered) > 0 {
		return fmt.Errorf("--brief-fixed %s: its brief gaps were already answered", id)
	}
	return nil
}

// textSize is the size of a text in lines and bytes, as "1 line, 326 bytes".
func textSize(s string) string {
	n := strings.Count(strings.TrimSuffix(s, "\n"), "\n") + 1
	unit := "lines"
	if n == 1 {
		unit = "line"
	}
	return fmt.Sprintf("%d %s, %d bytes", n, unit, len(s))
}

// checkBriefRepeat refuses a run without --brief-fixed whose title is the title
// of a stopped task whose blocking brief verdict no run has answered: the brief
// round is one review and one fix (GitHub issue #6), so the same ticket gets a
// new brief round only after that task is answered with --brief-fixed or
// closed. An empty title matches nothing.
func checkBriefRepeat(l *ledger.Ledger, title string) error {
	if title == "" {
		return nil
	}
	tasks, err := l.Tasks()
	if err != nil {
		return err
	}
	for _, task := range tasks {
		if task.Title != title || task.Status != "stopped" {
			continue
		}
		open, err := briefGapsOpen(l, task.ID)
		if err != nil {
			return err
		}
		if open {
			return fmt.Errorf("run: %s has the same title and stopped on a blocking brief review that no run answered; fix the brief once and launch it with --brief-fixed %s, or close %s before a new brief round", task.ID, task.ID, task.ID)
		}
	}
	return nil
}

// briefGapsOpen reports whether the newest brief verdict of task id blocks and
// no --brief-fixed run claimed or answered it.
func briefGapsOpen(l *ledger.Ledger, id string) (bool, error) {
	events, err := l.Events(id)
	if err != nil {
		return false, err
	}
	if !ledger.NewestBriefVerdict(events).Blocking {
		return false, nil
	}
	if held, err := briefClaimHeld(l, id); err != nil || held {
		return false, err
	}
	answered, err := l.EventLines("verdict", "brief: gaps of "+id+" answered")
	if err != nil {
		return false, err
	}
	return len(answered) == 0, nil
}

// briefClaimHeld reports whether a run holds the single-use claim of id.
func briefClaimHeld(l *ledger.Ledger, id string) (bool, error) {
	v, ok, err := l.Setting(flow.BriefFixedKey(id))
	if err != nil || !ok {
		return false, err
	}
	expiry, _, _ := strings.Cut(v, ":")
	at, perr := strconv.ParseInt(expiry, 10, 64)
	if perr != nil {
		return false, fmt.Errorf("--brief-fixed %s: unreadable claim %q", id, v)
	}
	return time.Now().Unix() < at, nil
}

// briefSeatLane is the brief-reviewer seat's lane and its alternatives. A
// lane the request already holds (given: a one-shot run's flags) is kept, and
// names the whole lane the seat's candidates are judged on (seatCandidates), so
// a seat default of only a harness or a model does not narrow them.
// Otherwise the seat's own lane (its seat.brief-reviewer.* settings or its
// project table) comes first, else the first entry of its lanes in
// .anjir2/project.toml whose harness is installed, whose model is not the one
// briefSkip names and not inside a not_during window, and whose quota check
// passes (seatCandidates), judged on the lane that launches. The seat's models
// list and the not_during windows judge that lane, and a lane they refuse refuses
// the run (D-2634). The alternatives, for a brief round whose provider blocks it, are
// the rest of those lanes, never the run reviewer's lanes. A
// claude lane's quota is read in the Claude home of the run's reviewer seat,
// whose profile the brief pane runs with. With no lane left (the seat's
// refusal, no quota, or only that model left) the brief round has no reviewer:
// the reason goes to stderr, the run still starts and the flow records the
// skip. Any other error (a ledger read, an unknown actor) is returned.
func (a *App) briefSeatLane(ctx context.Context, l *ledger.Ledger, p config.Project, worker flow.Lane, reviewerSeat string, given flow.Lane) (flow.Lane, []flow.Lane, error) {
	bseat, ok := p.Seat(briefReviewerSeat)
	if !ok {
		return given, nil, nil
	}
	home, err := reviewerClaudeHome(l, reviewerSeat)
	if err != nil {
		return given, nil, err
	}
	skip, err := briefSkip(l, p, worker)
	if err != nil {
		return given, nil, err
	}
	bl, err := a.seatCandidates(ctx, l, p, bseat, p.Role(config.RoleReviewer), "", given, nil, &skip.lane, time.Now(), home)
	lane, actor := given, given.Actor
	if err == nil && given == (flow.Lane{}) {
		lane, actor, err = a.fillFrom(true, func() (flow.Lane, string, error) {
			return a.fillLaneFallback(ctx, l, p, bl.preset, bseat.Name, "", bl.lanes, bl.lanes, home, bl.none)
		})
		if err == nil && (lane.Harness == "" || lanekeys.SameModel(skip.lane, lane)) {
			err = &seatRefusal{fmt.Sprintf("seat %q has no lane on a model other than %s's (%s)", bseat.Name, skip.who, skip.label)}
		}
		if err == nil {
			err = checkSeatModels(p, bseat.Name, lane)
		}
		if err == nil {
			err = checkModelTime(p, lane, time.Now())
		}
	}
	if err != nil && !noLaneLeft(err) {
		return given, nil, err
	}
	if err != nil {
		if given != (flow.Lane{}) {
			return given, nil, nil
		}
		fmt.Fprintf(a.stderr(), "%v; the brief round has no reviewer\n", err)
		return flow.Lane{}, nil, nil
	}
	lane.Actor = actor
	return lane, a.briefAlts(ctx, p, bl.lanes, lane, home), nil
}

// briefAuthorKey is the setting that names the model of the briefs' author, the
// brief-writer seat. The architect gives the OK on a brief and writes none.
const briefAuthorKey = "seat." + briefWriterSeat + ".model"

// skippedLane is the model the brief round never runs on, with the words that
// name it in a refusal.
type skippedLane struct {
	lane  flow.Lane
	who   string
	label string
}

// briefSkip is the model the brief round skips: the brief-writer seat's, from
// its settings (the keys `anjir2 brief write` reads) or else its project table,
// and the writer's lane when neither names one.
func briefSkip(l *ledger.Ledger, p config.Project, worker flow.Lane) (skippedLane, error) {
	var m, from string
	for _, key := range lanekeys.KeysOf(p, briefWriterSeat, "").Model {
		v, ok, err := l.Setting(key)
		if err != nil {
			return skippedLane{}, err
		}
		if v = strings.TrimSpace(v); ok && v != "" {
			m, from = v, key
			break
		}
	}
	if m == "" {
		seat, _ := p.Seat(briefWriterSeat)
		m, from = strings.TrimSpace(seat.Lane.Model), "[seats."+briefWriterSeat+"]"
	}
	if m != "" {
		return skippedLane{lane: flow.Lane{Model: m}, who: "the brief author", label: m + ", " + from}, nil
	}
	return skippedLane{lane: worker, who: "the writer", label: laneName(worker)}, nil
}

// briefAlts are the brief round's alternatives: the seat's filtered order
// entries, in order, without the lane itself. The same model on another
// harness stays: it can be another account with its own quota. An entry whose
// own login was refused (quota.Refused, read with home) is dropped with one
// line, so the round never moves to it.
func (a *App) briefAlts(ctx context.Context, p config.Project, order []config.Lane, lane flow.Lane, home string) []flow.Lane {
	var alts []flow.Lane
	for _, c := range order {
		alt := flow.Lane{Harness: c.Harness, Model: c.Model, Effort: c.Effort}
		if laneID(lane) == laneID(alt) {
			continue
		}
		verdict, _, readErr := quota.Judge(ctx, a.laneReader(p, home), config.Lane{Harness: c.Harness, Model: c.Model, Effort: c.Effort})
		if verdict == quota.Refused {
			fmt.Fprintf(a.stderr(), "quota: dropped reviewer alternative %s: %s\n", laneID(alt), quota.RefusedText(quota.RefusedStatus(readErr)))
			continue
		}
		alts = append(alts, alt)
	}
	return alts
}

// noLaneLeft reports whether err means the brief seat has no lane: its own
// refusal, no quota, or a lane under its ask line. Anything else is an error.
func noLaneLeft(err error) bool {
	var refusal *seatRefusal
	var under *quota.UnderError
	return errors.As(err, &refusal) || errors.Is(err, errQuotaEmpty) || errors.As(err, &under)
}
