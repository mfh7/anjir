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
	cause := -1
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == "cause" {
			cause = i
			break
		}
	}
	if cause < 0 || events[cause].Line != causeUnset {
		return false
	}
	for i := len(events) - 1; i > cause; i-- {
		if events[i].Kind != "escalate" || refusalDiagnostic(events[i].Line) {
			continue
		}
		rest, ok := strings.CutPrefix(events[i].Line, verifyStopPrefix)
		if !ok {
			return false
		}
		v, ok := parseVerdict(rest)
		return ok && !v.ok
	}
	return false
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
