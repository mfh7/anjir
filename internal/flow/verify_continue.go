package flow

import (
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// verifyStopPrefix opens the escalate line of a stop by a blocking
// verification; verifyFix writes it before the verdict line it parsed.
const verifyStopPrefix = "verification: "

// verifyFixDispatch opens the dispatch that spends the verification's fix round.
const verifyFixDispatch = "continue: at review fix after a blocking verification"

// reviewFixTestFailed opens the stop of a failing test after the review's fix
// round, in a run and in a continue.
const reviewFixTestFailed = "test failed after the review fix"

// fixOKStopRefusal refuses a fix answer that no verification stop asked for.
const fixOKStopRefusal = "--fix-ok continues only a stop by a blocking verification; the last stop of this task was not one"

// FixOKQuestion is the question prefix whose yes --fix-ok carries for task id.
func FixOKQuestion(id string) string {
	return "fix: continue " + id + ":"
}

// VerificationStopped reports whether the newest stop of a task is a blocking
// verification. finalize writes a stop as a cause event, then an escalate
// event, so the newest cause must be unset and there must be an escalate after
// it: an older verification escalate never names a later stop, even one whose
// escalate was not written. A refused resume writes its own escalate after
// that pair and changes no status, so that diagnostic is skipped. The escalate
// must hold a verdict that parseVerdict reads as blocking, in any form it
// accepts.
func VerificationStopped(events []ledger.Event) bool {
	line, ok := stopEscalate(events)
	if !ok {
		return false
	}
	rest, ok := strings.CutPrefix(line, verifyStopPrefix)
	if !ok {
		return false
	}
	v, ok := parseVerdict(rest)
	return ok && !v.ok
}

// stopEscalate returns the escalate line of the newest stop of a task whose
// cause is unset: the newest escalate after the newest cause event, skipping a
// refused resume's diagnostic. It returns false when the newest cause is not
// unset or no escalate follows it.
func stopEscalate(events []ledger.Event) (string, bool) {
	cause := -1
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == "cause" {
			cause = i
			break
		}
	}
	if cause < 0 || events[cause].Line != causeUnset {
		return "", false
	}
	for i := len(events) - 1; i > cause; i-- {
		if events[i].Kind != "escalate" || refusalDiagnostic(events[i].Line) {
			continue
		}
		return events[i].Line, true
	}
	return "", false
}

// reviewFixTestStopped reports whether the newest stop of a task is a failing
// test after a review fix: its cause is unset and its escalate line opens with
// reviewFixTestFailed.
func reviewFixTestStopped(events []ledger.Event) bool {
	line, ok := stopEscalate(events)
	return ok && strings.HasPrefix(line, reviewFixTestFailed)
}

// reviewFixTestRefusal is the continue refusal of that stop. The review's one
// fix round is spent and continue does not run the tests again (D-2510), so it
// names the two exits the user has: a close, or a relaunch that replaces the
// task and closes it when it lands.
func reviewFixTestRefusal(id string) string {
	return fmt.Sprintf("the last stop was a failing test after the review fix; continue does not run the tests again, and the review's one fix round is spent, so it goes to the user: close it with anjir2 close %s \"<reason>\", or relaunch it with anjir2 run \"<task>\" --supersedes %s, which closes %s when it lands", id, id, id)
}

// VerificationFixSpent reports whether the newest stop is a blocking
// verification whose one fix round already ran.
func VerificationFixSpent(events []ledger.Event) bool {
	return VerificationStopped(events) && verifyFixAt(events) > 0
}

// verifyFixAt is the event id of the verifyFixDispatch event, 0 when none.
func verifyFixAt(events []ledger.Event) int64 {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == "dispatch" && strings.HasPrefix(events[i].Line, verifyFixDispatch) {
			return events[i].ID
		}
	}
	return 0
}

// VerificationNext names the one step left to a task stopped by a blocking
// verification: its fix round with --fix-ok, or the user's close or relaunch
// once that round is spent.
func VerificationNext(id string, events []ledger.Event) string {
	if verifyFixAt(events) > 0 {
		return verifyFixSpent(id)
	}
	return fmt.Sprintf("continue it once with anjir2 continue %s --fix-ok D-n, the user's or a delegate's yes to the question %s (one fix round on the kept worktree, then one verification)", id, FixOKQuestion(id))
}

// verifyFixSpent is the next step once that fix round ran: the user closes or
// relaunches the task.
func verifyFixSpent(id string) string {
	return fmt.Sprintf("its one fix round after a blocking verification is spent, so it goes to the user: close it with anjir2 close %s \"<reason>\", or relaunch it with anjir2 run --supersedes %s", id, id)
}
