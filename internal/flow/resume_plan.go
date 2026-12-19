package flow

import (
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// Stage is where a resume of a task whose client died picks up: the writer is
// still running, the reviewer is still running, or nothing can be resumed.
type Stage string

const (
	// StageWriter resumes by waiting for the code-writer run's report.
	StageWriter Stage = "writer running"
	// StageReviewer resumes by waiting for the code-reviewer run's verdict.
	StageReviewer Stage = "reviewer running"
	// StageNone means nothing is resumed.
	StageNone Stage = "none"
)

// reviewerReportRole is the role a reviewer report is filed under; a worker
// report is filed under the empty role (report.Filed).
const reviewerReportRole = "reviewer"

// PaneStatus is what a resume needs to know about a pane: whether herdr still
// knows it, and whether an agent runs in it. herdr restores panes as empty
// shells after a server stop or crash, so Exists without HasAgent is the state
// a resume refuses with the manual recovery steps.
type PaneStatus struct {
	Exists   bool
	HasAgent bool
}

// PlanInput is everything PlanResume needs to decide whether and where a task
// whose client died can be resumed. Every source of doubt is a field a test
// fills with a fake.
type PlanInput struct {
	// Task is the task row as the ledger holds it.
	Task ledger.Task
	// Runs are the runs of that task.
	Runs []ledger.Run
	// ClientPID is the pid recorded when the task started; 0 means unknown.
	ClientPID int
	// ClientAlive reports whether that pid is still a live process.
	ClientAlive func(pid int) bool
	// PaneState reads a pane's state: whether it exists and whether it holds
	// an agent. A herdr failure is an error, and a resume fails closed on it.
	PaneState func(pane string) (PaneStatus, error)
	// Worktree is the task's worktree, named in a refusal so the user knows
	// where to continue the agent.
	Worktree string
	// WriterSeat is the writer seat of the task's stored request, ReviewerSeat
	// the seat of the reviewer role. A run in neither is not resumable.
	WriterSeat   string
	ReviewerSeat string
	// Reports reports whether a report of the given role was filed for the
	// task at or after since, consumed or not: the meaning of report.Filed.
	Reports func(task, role string, since time.Time) bool
}

// ResumePlan is the decision: the stage to resume in, and the pane, run and
// role to wait on. Pane, RunID and Role are zero for StageNone.
type ResumePlan struct {
	Stage  Stage
	Pane   string
	RunID  int64
	Role   string
	Reason string
}

// PlanResume decides, without any side effect, whether a task can be resumed
// after its client died and where. Every rule fails closed: anything this
// function does not read as a resumable state is StageNone with a reason that
// says why.
func PlanResume(in PlanInput) ResumePlan {
	none := func(format string, args ...any) ResumePlan {
		return ResumePlan{Stage: StageNone, Reason: fmt.Sprintf(format, args...)}
	}

	switch in.Task.Status {
	case "working", "review":
	default:
		return none("task status %q is not working or review", in.Task.Status)
	}

	// The client must be DEAD. An unknown pid and a live pid both mean a client
	// may still be there, and resuming a task another process owns would run
	// it twice.
	switch {
	case in.ClientPID <= 0:
		return none("client pid unknown")
	case in.ClientAlive == nil:
		return none("cannot tell whether client pid %d is alive", in.ClientPID)
	case in.ClientAlive(in.ClientPID):
		return none("client still running (pid %d)", in.ClientPID)
	}

	run, reason := onlyRunningRun(in.Runs, in.Task.ID)
	if reason != "" {
		return none("%s", reason)
	}

	stage, reportRole, reason := resumableRole(run, in.WriterSeat, in.ReviewerSeat)
	if reason != "" {
		return none("%s", reason)
	}

	if in.PaneState == nil {
		return none("cannot tell whether pane %q is alive", run.Pane)
	}
	pane, err := in.PaneState(run.Pane)
	if err != nil {
		return none("cannot read the state of pane %s: %v", run.Pane, err)
	}
	if !pane.Exists {
		return none("%s", paneGoneRefusal(run.Pane, in.Task.ID, in.Worktree, run.Harness))
	}
	if !pane.HasAgent {
		return none("%s", paneEmptyRefusal(run.Pane, in.Task.ID, in.Worktree, run.Harness))
	}

	started, err := time.Parse(time.RFC3339Nano, run.StartedAt)
	if err != nil {
		return none("run %d started_at %q is unreadable", run.ID, run.StartedAt)
	}
	if in.Reports == nil {
		return none("cannot tell whether a report of run %d was filed", run.ID)
	}
	if in.Reports(in.Task.ID, reportRole, started) {
		return none("report already filed; cannot tell the next step")
	}

	return ResumePlan{
		Stage:  stage,
		Pane:   run.Pane,
		RunID:  run.ID,
		Role:   run.Role,
		Reason: fmt.Sprintf("client %d is gone; %s is still running on pane %s", in.ClientPID, stage, run.Pane),
	}
}

// continueOption names the agent's --continue option in a refusal: the harness
// of the running run when the ledger holds it, else a phrase that still tells
// the user what to do.
func continueOption(harness string) string {
	if strings.TrimSpace(harness) == "" {
		return "the harness's --continue option"
	}
	return harness + " --continue"
}

// worktreeName names the worktree in a refusal.
func worktreeName(worktree string) string {
	if strings.TrimSpace(worktree) == "" {
		return "the task's worktree"
	}
	return worktree
}

// paneEmptyRefusal is the refusal of a pane herdr restored as an empty shell:
// the agent is gone, the pane is not, and the recovery is two manual steps.
// The herdr integration may have relaunched the agent already (D3b), but anjir2
// never relaunches it: the user makes sure the agent is present, sends it the
// prompt "continue", and then resumes the task.
func paneEmptyRefusal(pane, task, worktree, harness string) string {
	return fmt.Sprintf("pane %s exists but holds no agent (herdr may restore panes as empty shells after a restart or crash). "+
		"Recover by hand in two steps: 1) in pane %s, in the worktree %s, make sure the agent is present "+
		"(already relaunched by the herdr integration, or start it with %s), then send the prompt \"continue\" to the agent; "+
		"2) then run: anjir2 resume %s",
		pane, pane, worktreeName(worktree), continueOption(harness), task)
}

// paneGoneRefusal is the refusal of a pane herdr no longer knows. The restored
// pane may carry another id, and M3 cannot change the stored one, so no pane is
// guessed: the task is stopped, which records a gone client without a signal,
// and then closed, or its worktree is landed by hand.
func paneGoneRefusal(pane, task, worktree, harness string) string {
	return fmt.Sprintf("pane %s no longer exists; herdr may have restored it under another id; no pane is guessed. "+
		"Find the restored pane with herdr pane list, continue the agent there (%s in %s); "+
		"the stored pane id cannot be changed in M3, so stop the task with anjir2 stop %s \"<reason>\", then close it with anjir2 close %s \"<reason>\", "+
		"or land its worktree by hand",
		pane, continueOption(harness), worktreeName(worktree), task, task)
}

// onlyRunningRun returns the single flow run of the task whose status is
// running. A running hand run is not a flow stage: it refuses the resume, since
// the task is in the user's hands, not in a flow that can be picked up. A task
// with no running flow run, or with several, cannot be resumed either.
func onlyRunningRun(runs []ledger.Run, task string) (ledger.Run, string) {
	var found []ledger.Run
	for _, run := range runs {
		if run.Status != "running" {
			continue
		}
		if run.Origin == ledger.OriginHand {
			return ledger.Run{}, fmt.Sprintf("run %d (%s) is a hand run; end it with anjir2 close %s", run.ID, run.Role, task)
		}
		found = append(found, run)
	}
	switch len(found) {
	case 1:
		return found[0], ""
	case 0:
		return ledger.Run{}, "no running run; the ledger does not say where the task stopped"
	default:
		return ledger.Run{}, fmt.Sprintf("%d running runs; the ledger does not say which one to wait on", len(found))
	}
}

// resumableRole maps the running run's seat to the stage it resumes in and the
// role its report is filed under. Any other seat is not resumable.
//
// writerSeat is the writer seat the task's stored request names, and
// reviewerSeat the seat of the reviewer role; a run in one of them resumes like
// a writer or a reviewer run.
func resumableRole(run ledger.Run, writerSeat, reviewerSeat string) (stage Stage, reportRole, reason string) {
	switch {
	case writerSeat != "" && run.Role == writerSeat:
		return StageWriter, "", ""
	case reviewerSeat != "" && run.Role == reviewerSeat:
		return StageReviewer, reviewerReportRole, ""
	}
	return StageNone, "", fmt.Sprintf("run %d fills %q, which is neither the writer seat %q nor the reviewer seat %q", run.ID, run.Role, writerSeat, reviewerSeat)
}
