package app

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
)

// TestBriefFixedNamesVerificationStop: --brief-fixed of a task whose newest
// stop is a blocking verification, in either verdict form parseVerdict
// accepts, names that stop and the --fix-ok step, and once the fix round is
// spent, the user's close or relaunch; a later stop without its
// escalate, a newer gate stop or an outside cause, before or after that
// escalate, keeps the missing "brief: blocking" refusal byte for byte, and a
// task with a blocking brief verdict gets no verification text.
func TestBriefFixedNamesVerificationStop(t *testing.T) {
	e := newBriefLaneEnv(t)
	ctx := context.Background()
	const spaced = "verification: VERDICT: blocking: empty input still drops a byte"
	cases := []struct {
		name   string
		events [][2]string
		named  bool
	}{
		{name: "verification stop", events: [][2]string{{"cause", "unset"}, {"escalate", spaced}}, named: true},
		{name: "verdict without the space", events: [][2]string{{"cause", "unset"}, {"escalate", "verification: VERDICT:blocking: empty input still drops a byte"}}, named: true},
		{name: "a later stop without its escalate", events: [][2]string{{"cause", "unset"}, {"escalate", spaced}, {"cause", "unset"}}},
		{name: "gate stop after it", events: [][2]string{{"cause", "unset"}, {"escalate", spaced}, {"cause", "unset"}, {"escalate", "test failed after the review fix"}}},
		{name: "outside cause after it", events: [][2]string{{"cause", "unset"}, {"escalate", spaced}, {"cause", "outside"}}},
		{name: "the same escalate after an outside cause", events: [][2]string{{"cause", "outside"}, {"escalate", spaced}}},
	}
	for _, tc := range cases {
		id, err := e.l.NewTask("Verified", flow.TierReviewed, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, kl := range tc.events {
			if err := e.l.AddEvent(id, kl[0], kl[1]); err != nil {
				t.Fatal(err)
			}
		}
		if err := e.l.SetStatus(id, "stopped"); err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf(`--brief-fixed %s: the task has no "brief: blocking" verdict`, id)
		if tc.named {
			want = fmt.Sprintf("--brief-fixed %s: the task stopped at its verification, not at a brief review; continue it once with anjir2 continue %s --fix-ok D-n, the user's or a delegate's yes to the question fix: continue %s: (one fix round on the kept worktree, then one verification)", id, id, id)
		}
		if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{BriefFixed: id}); err == nil || err.Error() != want {
			t.Fatalf("%s: briefLane error = %v, want %q", tc.name, err, want)
		}
		if !tc.named {
			continue
		}
		if err := e.l.AddEvent(id, "dispatch", "continue: at review fix after a blocking verification by D-7 (1 of 3)"); err != nil {
			t.Fatal(err)
		}
		spent := fmt.Sprintf(`--brief-fixed %s: the task stopped at its verification, not at a brief review; its one fix round after a blocking verification is spent, so it goes to the user: close it with anjir2 close %s "<reason>", or relaunch it with anjir2 run --supersedes %s`, id, id, id)
		if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{BriefFixed: id}); err == nil || err.Error() != spent {
			t.Fatalf("%s: briefLane error after the fix round = %v, want %q", tc.name, err, spent)
		}
		if err := e.l.AddEvent(id, "verdict", "brief: blocking: the brief misses a case"); err != nil {
			t.Fatal(err)
		}
		if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{BriefFixed: id}); err != nil && strings.Contains(err.Error(), "stopped at its verification") {
			t.Fatalf("%s: briefLane error with a brief verdict = %v, want no verification text", tc.name, err)
		}
	}
}
