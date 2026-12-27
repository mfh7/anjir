package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow/internal/plan"
	"github.com/mfh7/anjir/v2/internal/harness"
)

// planDir is the folder inside the task's worktree where the two agents of the
// spec phase write. Nothing else in the worktree may change, and nothing is
// ever committed: the phase produces a spec and a plan, not a diff.
const planDir = ".anjir-plan"

// The files the agents write under planDir, and their worktree-relative paths
// as the prompts name them.
const (
	specFileName    = "spec.md"
	planFileName    = "tickets.toml"
	specPromptPath  = planDir + "/" + specFileName
	planPromptPath  = planDir + "/" + planFileName
	maxSpecBytes    = 64 * 1024
	maxListedChange = 5
)

// specState is what the spec phase needs from the task that runs it: the state
// Run carries. The worktree and its branch already exist; the phase creates
// neither and lands nothing.
type specState struct {
	id     string
	repo   string
	base   string
	branch string
	// dir is the task's worktree: the agents read the code there and write
	// only under planDir.
	dir string
	req Request
	// p is the project of the task. The phase reads nothing from it today; it
	// is carried so the caller passes the same state Run holds.
	p    config.Project
	runs *runBook
	note func(kind, line string) error
	// fail is the task's single failure finalizer. The phase calls it with the
	// reason, so a failed phase stops the task as every other failure does and
	// keeps the worktree.
	fail func(ctx context.Context, reason string, cause error) error
}

// specResult is a successful spec phase: the text of spec.md, the parsed plan,
// and the path of the plan's copy in the task's report inbox.
type specResult struct {
	Spec     string
	Plan     plan.Plan
	PlanPath string
}

// specPhase runs the spec phase and the plan phase of the spec tier inside the
// task's own worktree: the spec-writer writes .anjir-plan/spec.md, then the
// plan-writer reads it and writes .anjir-plan/tickets.toml. Each agent runs in
// a new pane with the writer seat's start confirmation, stall guard and worker
// timeout; after each report the worktree must be unchanged outside
// .anjir-plan/. Both files are copied into the task's report inbox, one
// dispatch event names the plan, and a successful phase closes its panes and
// removes the worktree and branch. Every failure goes through st.fail.
func (d Deps) specPhase(ctx context.Context, st specState) (specResult, error) {
	panes := &phasePanes{}
	stop := func(reason string, cause error) (specResult, error) {
		// A failed phase closes its own panes, unless KeepPanes leaves them for
		// inspection. The close must not depend on the parent context: a
		// cancelled parent would otherwise leave the agents alive while the
		// finalizer marks their runs stopped, and the finalizer never sees
		// these panes. A close failure is part of the failure, not dropped.
		if !d.KeepPanes {
			if err := panes.close(context.WithoutCancel(ctx), d); err != nil {
				cause = errors.Join(cause, err)
				reason = fmt.Sprintf("%s; closing the phase panes failed: %v", reason, err)
			}
		}
		return specResult{}, st.fail(ctx, reason, cause)
	}
	pdir := filepath.Join(st.dir, planDir)
	if err := os.MkdirAll(pdir, 0o755); err != nil {
		err = fmt.Errorf("spec phase: create %s: %w", planDir, err)
		return stop(err.Error(), err)
	}

	specRun := specPromptWithRules(d.roles().Spec, st.req.SpecProfile, st.req.SpecTextRule, st.req.SpecUserRules, st.req.Prompt, d.agentPrompt(st.id, st.dir), st.req.Scope)
	if err := d.phaseAgent(ctx, st, panes, d.roles().Spec, "spec phase", specRun); err != nil {
		return stop(err.Error(), err)
	}
	if err := d.checkPlanDir(st.dir); err != nil {
		err = fmt.Errorf("spec phase %w", err)
		return stop(err.Error(), err)
	}
	spec, err := readSpec(filepath.Join(pdir, specFileName))
	if err != nil {
		err = fmt.Errorf("spec phase: spec.md is missing or invalid: %w", err)
		return stop(err.Error(), err)
	}

	// A report the spec-writer filed beyond the one this phase consumed must
	// not answer the plan-writer's wait: both agents file under the empty
	// worker role, so the inbox is drained before the plan launch, as the fix
	// rounds drain it.
	d.discardReports(ctx, st.id, d.roles().Writer)
	planRun := planPromptWithRules(d.roles().Plan, st.req.PlanProfile, st.req.PlanTextRule, st.req.PlanUserRules, st.req.Prompt, d.agentPrompt(st.id, st.dir), st.req.Scope)
	if err := d.phaseAgent(ctx, st, panes, d.roles().Plan, "plan phase", planRun); err != nil {
		return stop(err.Error(), err)
	}
	if err := d.checkPlanDir(st.dir); err != nil {
		err = fmt.Errorf("spec phase %w", err)
		return stop(err.Error(), err)
	}
	planFile := filepath.Join(pdir, planFileName)
	if _, err := os.Stat(planFile); err != nil {
		err = fmt.Errorf("plan phase: tickets.toml is missing or invalid: %w", err)
		return stop(err.Error(), err)
	}
	pl, err := plan.ParseFile(planFile)
	if err != nil {
		err = fmt.Errorf("plan phase: invalid tickets.toml: %w", err)
		return stop(err.Error(), err)
	}
	if err := checkTicketScope(st.req.Scope, pl); err != nil {
		err = fmt.Errorf("plan phase: %w", err)
		return stop(err.Error(), err)
	}
	data, err := os.ReadFile(planFile)
	if err != nil {
		err = fmt.Errorf("plan phase: read tickets.toml: %w", err)
		return stop(err.Error(), err)
	}

	// The copies outlive the worktree, which the phase removes below. Their
	// names match no report pattern, so a report wait never reads them.
	inbox := filepath.Join(d.ReportDir, st.id)
	if err := os.MkdirAll(inbox, 0o755); err != nil {
		err = fmt.Errorf("spec phase: create the report inbox: %w", err)
		return stop(err.Error(), err)
	}
	if err := os.WriteFile(filepath.Join(inbox, specFileName), []byte(spec), 0o600); err != nil {
		err = fmt.Errorf("spec phase: copy spec.md to the report inbox: %w", err)
		return stop(err.Error(), err)
	}
	planPath := filepath.Join(inbox, planFileName)
	if err := os.WriteFile(planPath, data, 0o600); err != nil {
		err = fmt.Errorf("spec phase: copy tickets.toml to the report inbox: %w", err)
		return stop(err.Error(), err)
	}
	if err := st.note("dispatch", planLine(pl)); err != nil {
		return stop(err.Error(), err)
	}

	if !d.KeepPanes {
		if err := panes.close(ctx, d); err != nil {
			err = fmt.Errorf("spec phase cleanup failed: %w", err)
			return stop(err.Error(), err)
		}
	}
	if err := d.Git.RemoveWorktree(st.repo, st.dir, st.branch); err != nil {
		err = fmt.Errorf("spec phase cleanup failed: %w", err)
		return stop(err.Error(), err)
	}
	return specResult{Spec: spec, Plan: pl, PlanPath: planPath}, nil
}

// phaseAgent launches one agent of the spec phase in a new pane, confirms it
// started, waits for its report with the writer seat's semantics, and ends its
// run when the report is consumed. label prefixes every failure ("spec phase"
// or "plan phase").
func (d Deps) phaseAgent(ctx context.Context, st specState, panes *phasePanes, seat, label, prompt string) error {
	lane := st.req.specAgentLane()
	argv, err := harness.Build(d.Harnesses[lane.Harness], harness.Opts{Model: lane.Model, Effort: lane.Effort, Prompt: prompt})
	if err != nil {
		return fmt.Errorf("%s: %w", label, err)
	}
	scratchDir, err := d.scratchStore().Create(st.repo, st.id)
	if err != nil {
		return fmt.Errorf("%s: create scratch dir: %w", label, err)
	}
	// A claude spec/plan agent has no seat profile: resolve once, the same
	// value goes to the command and the record (WATCHHOME).
	home := runClaudeHome(lane.Harness, "")
	argv = withWriterScratch(argv, scratchDir, lane.Harness, home)
	pane, err := d.Herdr.NewPane(ctx, st.dir)
	if err != nil {
		return fmt.Errorf("%s: open pane: %w", label, err)
	}
	panes.add(pane)
	if err := d.labelPane(ctx, pane, paneLabel(st.id, seat), st.note); err != nil {
		return fmt.Errorf("%s: %w", label, err)
	}
	if err := d.Herdr.RunCommand(ctx, pane, argv); err != nil {
		return fmt.Errorf("%s: start %s: %w", label, seat, err)
	}
	run, err := st.runs.startHome(st.id, seat, lane.Harness, lane.Model, pane, st.req.SpecActor, home)
	if err != nil {
		return fmt.Errorf("%s: start the %s run: %w", label, seat, err)
	}
	pane, exit := d.confirmStart(ctx, st.id, st.dir, argv, pane, paneLabel(st.id, seat), st.note)
	panes.set(pane)
	if exit != nil {
		if exit.runReason != "" {
			if endErr := st.runs.end(run, "stopped", exit.runReason); endErr != nil {
				return fmt.Errorf("%s: %s: %v", label, exit.reason, endErr)
			}
		}
		if exit.cause != nil {
			return fmt.Errorf("%s: %s: %w", label, exit.reason, exit.cause)
		}
		return fmt.Errorf("%s: %s", label, exit.reason)
	}
	rep, err := d.waitReport(ctx, watched{id: st.id, pane: pane, harness: lane.Harness, dir: st.dir, seat: d.roles().Writer, note: st.note, activity: d.Activity, apiError: d.APIError})
	if err != nil {
		return fmt.Errorf("%s: %s: %w", label, reportFailure(ctx, d.workerTimeout(), err), err)
	}
	if err := st.runs.end(run, "done", ""); err != nil {
		return fmt.Errorf("%s: end the %s run: %w", label, seat, err)
	}
	if err := st.note("report", rep); err != nil {
		return fmt.Errorf("%s: %w", label, err)
	}
	return nil
}

// specAgentLane is the lane of the spec phase's agents: SpecLane when the
// request sets it, else the request's own lane.
func (r Request) specAgentLane() Lane {
	if r.SpecLane != (Lane{}) {
		return r.SpecLane
	}
	return Lane{Harness: r.Harness, Model: r.Model, Effort: r.Effort}
}

// checkPlanDir fails when the worktree changed outside planDir: the agents may
// write only there, and nothing is ever committed. The error names at most
// maxListedChange paths.
func (d Deps) checkPlanDir(dir string) error {
	changed, err := d.Git.DirtyFiles(dir)
	if err != nil {
		return fmt.Errorf("read the changed files of the worktree: %w", err)
	}
	var outside []string
	for _, f := range changed {
		if !strings.HasPrefix(f, planDir+"/") {
			outside = append(outside, f)
		}
	}
	if len(outside) == 0 {
		return nil
	}
	if len(outside) > maxListedChange {
		outside = outside[:maxListedChange]
	}
	return fmt.Errorf("changed files outside %s/: %s", planDir, strings.Join(outside, ", "))
}

// readSpec reads the spec the spec-writer wrote and checks it: 1 byte to 64
// KiB, UTF-8, no NUL. The error says why the file is unusable.
func readSpec(file string) (string, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		if os.IsNotExist(err) {
			return "", errors.New("the file does not exist")
		}
		return "", fmt.Errorf("it cannot be read: %v", err)
	}
	switch {
	case len(data) == 0:
		return "", errors.New("it is empty")
	case len(data) > maxSpecBytes:
		return "", fmt.Errorf("it is %d bytes, the limit is %d (64 KiB)", len(data), maxSpecBytes)
	case !utf8.Valid(data):
		return "", errors.New("it is not valid UTF-8")
	case strings.ContainsRune(string(data), 0):
		return "", errors.New("it contains a NUL byte")
	}
	return string(data), nil
}

// checkTicketScope rejects a ticket scope that leaves the request's scope: a
// ticket may only narrow it, never widen it. A ticket without a scope inherits
// the request's, and a request without a scope limits nothing.
func checkTicketScope(request []string, p plan.Plan) error {
	if len(request) == 0 {
		return nil
	}
	for _, t := range p.Tickets {
		for _, s := range t.Scope {
			if !inScope(request, path.Clean(s)) {
				return fmt.Errorf("ticket %s scope %s is outside the request scope", t.ID, s)
			}
		}
	}
	return nil
}

// planLine is the dispatch event of a successful plan phase: the number of
// tickets and their ids in the order the plan runs them.
func planLine(p plan.Plan) string {
	ordered := p.Order()
	ids := make([]string, len(ordered))
	for i, t := range ordered {
		ids[i] = t.ID
	}
	return fmt.Sprintf("plan: %d tickets: %s", len(p.Tickets), strings.Join(ids, ", "))
}

// phasePanes tracks the panes the spec phase opened, so a successful phase
// closes them and a failed one leaves none behind.
type phasePanes struct{ open []string }

// add remembers a pane the phase opened.
func (p *phasePanes) add(pane string) {
	if pane != "" {
		p.open = append(p.open, pane)
	}
}

// set replaces the newest pane: confirmStart relaunches a dead agent on a
// fresh pane and closes the old one itself.
func (p *phasePanes) set(pane string) {
	if len(p.open) > 0 && pane != "" {
		p.open[len(p.open)-1] = pane
	}
}

// close closes every pane still open and joins the failures.
func (p *phasePanes) close(ctx context.Context, d Deps) error {
	var errs []error
	for _, pane := range p.open {
		if err := d.Herdr.ClosePane(ctx, pane); err != nil {
			errs = append(errs, fmt.Errorf("close pane %s: %w", pane, err))
		}
	}
	p.open = nil
	return errors.Join(errs...)
}
