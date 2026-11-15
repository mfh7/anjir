package flow

import (
	"context"
	"errors"
	"testing"
)

func TestStopCauseScope(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did it")
	e.git.changed = changedSeq([]string{"tally/db.py"})
	e.herdr.onPrompt = e.workerReportsAgain("still did it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, scoped("frontend/"))
	if err == nil {
		t.Fatal("Run: want an out-of-scope stop")
	}
	wantCause(t, e.led, id, causeScope)
}

func TestStopCauseBrief(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), blockVerdict)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, briefReq())
	if err == nil {
		t.Fatal("Run: want a brief-gap stop")
	}
	wantCause(t, e.led, id, causeBrief)
}

func TestStopCauseVerdictStaysUnset(t *testing.T) {
	t.Run("blocking review verdict", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		var n reviewLaunches
		still := "the fix still drops the last byte\nVERDICT: blocking: the fix still drops the last byte"
		e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, still, &n)
		e.herdr.onPrompt = e.workerReportsAgain("fixed it")

		id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
		if err == nil {
			t.Fatal("Run: want a blocking verdict stop")
		}
		wantCause(t, e.led, id, causeUnset)
	})
	t.Run("test still failing with a scope miss", func(t *testing.T) {
		e := newEnv(t)
		e.herdr.onRun = e.workerReports("did it")
		e.git.changed = changedSeq([]string{"tally/db.py"})
		e.herdr.onPrompt = e.workerReportsAgain("still did it")
		calls := 0
		e.deps.TestRunner = func(_ context.Context, _, _ string) (string, error) {
			calls++
			if calls == 1 {
				return "", nil
			}
			return "FAIL after fix", errors.New("exit 1")
		}

		id, err := Run(context.Background(), e.deps, e.repo, e.project, scoped("frontend/"))
		if err == nil {
			t.Fatal("Run: want a stop with a failing test and a scope miss")
		}
		wantCause(t, e.led, id, causeUnset)
	})
}
