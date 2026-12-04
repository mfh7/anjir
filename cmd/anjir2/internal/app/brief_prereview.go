package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// BriefLine is one line of a brief check's report.
type BriefLine = briefcheck.Line

// The tags of a report line, for the review step the command adds.
const (
	BriefTagOK   = briefcheck.TagOK
	BriefTagFail = briefcheck.TagFail
	BriefTagWarn = briefcheck.TagWarn
	BriefTagSkip = briefcheck.TagSkip
)

// BriefReviewLine is the review line of `anjir2 brief check --review`, built
// from the verdict and the status the ledger stores for the brief-only run id.
// OK is ok only on a closed task; blocking is a finding, and it names
// --brief-fixed only for a stopped task, the one status that flag accepts.
// Everything else is a warning: the review judged nothing. Errors are flattened
// to one line, since finalize joins its errors with newlines.
func BriefReviewLine(repo, id string, runErr error) BriefLine {
	if id == "" {
		return briefcheck.Line{Tag: briefcheck.TagWarn, Text: "review: not run: " + errLine(runErr)}
	}
	verdict, status, pass, err := briefVerdict(repo, id)
	if err != nil {
		return briefcheck.Line{Tag: briefcheck.TagWarn, Text: fmt.Sprintf("review: %s: %s", id, errLine(err))}
	}
	reason := strings.TrimPrefix(verdict, "brief: ")
	switch {
	case verdict == "brief: OK" && status == "closed" && runErr == nil:
		return briefcheck.Line{Tag: briefcheck.TagOK, Text: fmt.Sprintf("review: OK (%s, closed; %s)", id, pass)}
	case verdict == "brief: OK" && status == "closed":
		return briefcheck.Line{Tag: briefcheck.TagOK, Text: fmt.Sprintf("review: OK (%s, closed: %s; %s)", id, errLine(runErr), pass)}
	case verdict == "brief: OK":
		return briefcheck.Line{Tag: briefcheck.TagWarn, Text: fmt.Sprintf("review: OK, but %s is %s, not closed (%s); %s", id, status, errLine(runErr), closeHint(id, status))}
	case strings.HasPrefix(verdict, "brief: blocking") && status == "stopped":
		return briefcheck.Line{Tag: briefcheck.TagFail, Text: fmt.Sprintf("review: %s (%s stopped: fix the brief, then launch it with --brief-fixed %s)", reason, id, id)}
	case strings.HasPrefix(verdict, "brief: blocking"):
		return briefcheck.Line{Tag: briefcheck.TagFail, Text: fmt.Sprintf("review: %s (%s is %s, not stopped: %s; --brief-fixed needs a stopped task: fix the brief and launch it without --brief-fixed)", reason, id, status, errLine(runErr))}
	case verdict != "":
		return briefcheck.Line{Tag: briefcheck.TagWarn, Text: fmt.Sprintf("review: %s (%s)", reason, id)}
	}
	return briefcheck.Line{Tag: briefcheck.TagWarn, Text: fmt.Sprintf("review: no verdict (%s %s: %s; %s)", id, status, errLine(runErr), closeHint(id, status))}
}

// closeHint tells how to end task id: anjir2 close takes an open, stopped or
// ready task (ledger CloseTask) and refuses every other status.
func closeHint(id, status string) string {
	switch status {
	case "open", "stopped", "ready":
		return fmt.Sprintf("close it with anjir2 close %s \"<reason>\"", id)
	}
	return fmt.Sprintf("anjir2 close refuses a task that is %s", status)
}

// errLine is err's text with its line breaks replaced by "; ".
func errLine(err error) string {
	if err == nil {
		return "no error"
	}
	return strings.ReplaceAll(strings.TrimSpace(err.Error()), "\n", "; ")
}

// briefVerdict is the newest brief verdict line of task id, or "" when it has
// none, the task's status, and what a launch of the same brief does: skip its
// brief round when the pass of id is stored, else run it.
func briefVerdict(repo, id string) (string, string, string, error) {
	l, err := ledger.OpenReadOnly(filepath.Join(repo, ledgerPath))
	if err != nil {
		return "", "", "", err
	}
	defer l.Close()
	task, err := l.Task(id)
	if err != nil {
		return "", "", "", err
	}
	events, err := l.Events(id)
	if err != nil {
		return "", "", "", err
	}
	verdict := ""
	for _, ev := range events {
		if ev.Kind == "verdict" && strings.HasPrefix(ev.Line, "brief: ") {
			verdict = ev.Line
		}
	}
	pass := "a launch of the same brief skips its own brief round"
	if stored, err := flow.BriefPassStored(l, id); err != nil {
		pass = "the pass is not stored: " + errLine(err) + "; the launch runs its own brief round"
	} else if !stored {
		pass = "the pass is not stored; the launch runs its own brief round"
	}
	return verdict, task.Status, pass, nil
}
