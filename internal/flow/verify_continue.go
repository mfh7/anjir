package flow

import (
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// verifyStopPrefix opens the escalate line of a stop by a blocking
// verification; verifyFix writes it before the verdict line it parsed.
const verifyStopPrefix = "verification: "

// FixOKQuestion is the question prefix whose yes --fix-ok carries for task id.
func FixOKQuestion(id string) string {
	return "fix: continue " + id + ":"
}

// VerificationStopped reports whether the newest stop of a task is a blocking
// verification. finalize writes a stop as a cause event, then an escalate
// event, so the newest cause must be unset and the newest escalate must come
// after it: an older verification escalate never names a later stop, even one
// whose escalate was not written. The escalate must hold a verdict that
// parseVerdict reads as blocking, in any form it accepts.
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
		if events[i].Kind != "escalate" {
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

// VerificationNext names the one step left to a task stopped by a blocking
// verification: its fix round with --fix-ok.
func VerificationNext(id string) string {
	return fmt.Sprintf("continue it once with anjir2 continue %s --fix-ok D-n, the user's or a delegate's yes to the question %s (one fix round on the kept worktree, then one verification)", id, FixOKQuestion(id))
}
