package flow

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/report"
)

func timeoutRig(t *testing.T) *apiRig {
	t.Helper()
	r := newAPIRig(t)
	r.st.blockedRead, r.st.deadline = r.clk.now, r.clk.now.Add(time.Hour)
	return r
}

func (r *apiRig) wantTimedOut(d time.Duration, want bool) {
	r.t.Helper()
	r.clk.now = r.clk.now.Add(d)
	if got := r.e.deps.timedOut(context.Background(), r.w, &r.st); got != want {
		r.t.Fatalf("timedOut = %v, want %v", got, want)
	}
}

// Two blocked hours in one-minute steps leave the whole hour for the work.
func TestTimeoutSkipsBlockedTime(t *testing.T) {
	r := timeoutRig(t)
	r.e.herdr.status = "blocked"
	for i := 0; i < 120; i++ {
		r.wantTimedOut(time.Minute, false)
	}
	r.e.herdr.status = "working"
	r.wantTimedOut(59*time.Minute, false)
	r.wantTimedOut(time.Minute, true)
}

// The state at the end of a stretch counts for all of it: the dialog that opens
// at 20s frees the first 30s, and the one that closes at 50s frees nothing more.
func TestTimeoutSamplesDialogChanges(t *testing.T) {
	r := timeoutRig(t)
	r.wantTimedOut(20*time.Second, false)
	r.e.herdr.status = "blocked"
	r.wantTimedOut(10*time.Second, false)
	r.wantTimedOut(20*time.Second, false)
	r.e.herdr.status = "working"
	r.wantTimedOut(10*time.Second, false)
	r.wantTimedOut(59*time.Minute+29*time.Second, false)
	r.wantTimedOut(time.Second, true)
}

func TestTimeoutCountsAnUnreadablePane(t *testing.T) {
	r := timeoutRig(t)
	r.e.herdr.status = "blocked"
	r.e.herdr.paneErr = errors.New("herdr down")
	r.wantTimedOut(59*time.Minute, false)
	r.wantTimedOut(time.Minute, true)
}

// A wait whose timeout passes while the pane is blocked still takes the report;
// a working pane ends the wait at the timeout.
func TestWaitReportOutlastsTheTimeoutWhileBlocked(t *testing.T) {
	for status, wantErr := range map[string]bool{"blocked": false, "working": true} {
		e := newEnv(t)
		e.herdr.status = status
		e.deps.StallAfter = 10 * time.Minute
		e.deps.WorkerTimeout = 30 * time.Millisecond
		filed := time.AfterFunc(300*time.Millisecond, func() {
			_ = report.Write(e.reportDir, "T-1", e.deps.reportRole(seatWriter), "done")
		})
		text, err := e.deps.waitReport(context.Background(), watched{
			id: "T-1", pane: "pane-1", harness: "fake", dir: e.repo, seat: seatWriter,
			activity: func(string, string) (time.Time, error) { return time.Now(), nil },
		})
		filed.Stop()
		if errors.Is(err, context.DeadlineExceeded) != wantErr || (err == nil) == wantErr || !wantErr && text != "done" {
			t.Errorf("%s: report = %q, %v; want a timeout: %v", status, text, err, wantErr)
		}
	}
}

// hungHerdr is a herdr whose pane read ends only with its context.
type hungHerdr struct{ *fakeHerdr }

func (h hungHerdr) PaneState(ctx context.Context, _ string) (herdr.PaneState, error) {
	<-ctx.Done()
	return herdr.PaneState{}, ctx.Err()
}

// A pane read that never returns does not hold the wait past its timeout.
func TestWaitReportTimesOutWhileHerdrHangs(t *testing.T) {
	e := newEnv(t)
	e.deps.Herdr = hungHerdr{e.herdr}
	e.deps.StallAfter = time.Second
	e.deps.WorkerTimeout = 30 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := e.deps.waitReport(ctx, watched{
		id: "T-1", pane: "pane-1", harness: "fake", dir: e.repo, seat: seatWriter,
		activity: func(string, string) (time.Time, error) { return time.Now(), nil },
	})
	if !errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
		t.Fatalf("err = %v, ctx = %v; want the worker timeout", err, ctx.Err())
	}
}
