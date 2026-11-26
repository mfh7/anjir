package app

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

var errNoBriefLane = errors.New("no reviewer lane for the brief review")

// briefLane fills the brief review lane before checking --brief-fixed: the
// reviewer's lane for reviewed and spec runs, else the code-reviewer seat's.
func (a *App) briefLane(ctx context.Context, l *ledger.Ledger, p config.Project, req flow.Request) (flow.Request, error) {
	seat := req.ReviewerSeat
	if seat == "" {
		seat = p.Role(config.RoleReviewer)
	}
	worker := flow.Lane{Harness: req.Harness, Model: req.Model, Effort: req.Effort}
	if req.Reviewer != (flow.Lane{}) {
		req.BriefReviewer = req.Reviewer
		req.BriefReviewer.Actor = req.ReviewerActor
	} else if req.Tier != flow.TierReviewed && req.BriefReviewer == (flow.Lane{}) {
		home, homeErr := reviewerClaudeHome(l, seat)
		if homeErr != nil {
			return req, homeErr
		}
		lane, actor, err := a.fillLaneFallback(ctx, l, p, flow.Lane{}, seat, "", nil, lanekeys.OtherLanes(p.Roster, worker), home, func() error { return errNoBriefLane })
		// A seat lane with no quota left falls back to the roster; with no lane
		// left the brief round has no reviewer: a lane with 0 percent left, or
		// one under its ask line with no fallback. The run still starts, and the
		// flow reports the skip.
		var under *quota.UnderError
		if errors.Is(err, errQuotaEmpty) || errors.As(err, &under) {
			fmt.Fprintf(a.stderr(), "%v; the brief round has no reviewer\n", err)
		}
		// No lane on another model is no reviewer for the brief: the run still
		// starts, and the flow reports the skip.
		if err == nil && lane.Harness != "" && !lanekeys.SameModel(worker, lane) {
			lane.Actor = actor
			req.BriefReviewer = lane
		}
	}
	if req.Tier != flow.TierReviewed && req.Tier != flow.TierSpec && req.BriefReviewer != (flow.Lane{}) && len(req.ReviewerAlts) == 0 {
		alts, err := a.reviewerAlts(ctx, l, p, worker, req.BriefReviewer, seat)
		if err != nil {
			return req, err
		}
		req.ReviewerAlts = alts
	}
	if req.BriefFixed != "" {
		return req, checkBriefFixed(l, req.BriefFixed)
	}
	return req, nil
}

// checkBriefFixed refuses a --brief-fixed whose task is not stopped with a
// blocking brief verdict, or whose gaps an earlier run answered or claimed.
func checkBriefFixed(l *ledger.Ledger, id string) error {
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
	blocked := false
	for _, ev := range events {
		if ev.Kind == "verdict" && strings.HasPrefix(ev.Line, "brief: blocking") {
			blocked = true
			break
		}
	}
	if !blocked {
		return fmt.Errorf("--brief-fixed %s: the task has no \"brief: blocking\" verdict", id)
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
