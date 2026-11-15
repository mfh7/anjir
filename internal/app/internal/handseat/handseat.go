// Package handseat opens a reviewing seat by hand as a tracked "hand" run.
// A writing seat is refused here; PANE1c adds writing seats later.
package handseat

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// maxPromptBytes is the most text a prompt file may hold. One byte more is
// refused; the file is never cut.
const maxPromptBytes = 64 << 10

// defaultStartTimeout bounds the one wait that confirms the agent started.
const defaultStartTimeout = 90 * time.Second

// startStates are the states that prove the launched agent is alive.
var startStates = []string{"working", "idle", "blocked", "done"}

// ErrWritingSeat is the refusal of a seat that writes, which needs PANE1c.
var ErrWritingSeat = errors.New("a writing seat needs PANE1c")

// CheckSeat refuses a seat that does not review; the app checks it before it
// resolves a lane, so an unconfigured writing seat still gets this refusal.
func CheckSeat(seat config.Seat) error {
	if seat.Does == config.DoesReview {
		return nil
	}
	if seat.Does == config.DoesWrite {
		return ErrWritingSeat
	}
	return fmt.Errorf("seat open: seat %q does not review (does is %q)", seat.Name, seat.Does)
}

// Herdr is the pane surface a hand seat needs.
type Herdr interface {
	NewPane(ctx context.Context, cwd string) (string, error)
	RunCommand(ctx context.Context, pane string, argv []string) error
	Rename(ctx context.Context, pane, label string) error
	Wait(ctx context.Context, pane string, states []string, timeout time.Duration) (string, error)
	ClosePane(ctx context.Context, pane string) error
}

// Override is one lane flag with a value, as the command line gave it.
type Override struct {
	Flag  string
	Value string
}

// Input is everything the open reads: the task, its worktree, the seat, the
// resolved lane and the prompt file.
type Input struct {
	Repo       string
	Task       ledger.Task
	Worktree   string
	Seat       config.Seat
	Lane       config.Lane
	Actor      string
	Writer     *ledger.Run
	Overrides  []Override
	Decision   string
	PromptFile string
}

// Deps is the wiring of an open: the ledger, the pane client, the harness
// table, the override check of run and the model-independence rule.
type Deps struct {
	Ledger    *ledger.Ledger
	Herdr     Herdr
	Harnesses map[string]harness.Harness
	// CheckDecision applies the same override rule as run; nil allows none.
	CheckDecision func(overrides []Override, decision string) error
	// SameModel is app.sameModel: the writer and the reviewer must differ.
	SameModel    func(writer, reviewer config.Lane) bool
	Stderr       io.Writer
	StartTimeout time.Duration
}

// Open launches the seat as a hand run. Every refusal happens before a pane;
// a later failure ends the run agent-not-started, closes the pane and returns.
func Open(ctx context.Context, in Input, d Deps) error {
	if d.Ledger == nil {
		return errors.New("seat open: no ledger")
	}
	if d.Herdr == nil {
		return errors.New("seat open: no pane client")
	}
	if in.Task.ID == "" {
		return errors.New("seat open: no task")
	}
	if in.Task.Status != "stopped" && in.Task.Status != "done" {
		return fmt.Errorf("seat open: task %s has status %q; only a stopped or done task takes a hand seat", in.Task.ID, in.Task.Status)
	}
	if strings.TrimSpace(in.Worktree) == "" {
		return fmt.Errorf("seat open: task %s has no stored worktree", in.Task.ID)
	}
	if info, err := os.Stat(in.Worktree); err != nil || !info.IsDir() {
		return fmt.Errorf("seat open: the worktree %s is missing", in.Worktree)
	}
	if err := CheckSeat(in.Seat); err != nil {
		return err
	}
	if d.CheckDecision != nil {
		if err := d.CheckDecision(in.Overrides, in.Decision); err != nil {
			return err
		}
	} else if len(in.Overrides) > 0 {
		return errors.New("seat open: lane overrides need --decision D-n that names them")
	}
	if in.Writer == nil {
		warnf(d, "no writer run: independence not checked\n")
	} else if d.SameModel != nil && d.SameModel(config.Lane{Harness: in.Writer.Harness, Model: in.Writer.Model}, in.Lane) {
		return fmt.Errorf("seat open: seat %q runs %s, the same model as the task's last writer run %s; the review would not be independent",
			in.Seat.Name, laneName(in.Lane), laneName(config.Lane{Harness: in.Writer.Harness, Model: in.Writer.Model}))
	}

	text, err := readPrompt(in.PromptFile)
	if err != nil {
		return err
	}
	prompt := text + promptTail(in.Task.ID, in.Seat.Name)

	h, ok := d.Harnesses[in.Lane.Harness]
	if !ok {
		return fmt.Errorf("seat open: unknown harness %q", in.Lane.Harness)
	}
	argv, err := harness.Build(h, harness.Opts{Model: in.Lane.Model, Effort: in.Lane.Effort, Prompt: prompt})
	if err != nil {
		return fmt.Errorf("seat open: %w", err)
	}
	scratchDir, err := scratch.Create(in.Repo, in.Task.ID)
	if err != nil {
		return fmt.Errorf("seat open: %w", err)
	}
	argv = scratch.WithEnv(argv, scratchDir)

	pane, err := d.Herdr.NewPane(ctx, in.Worktree)
	if err != nil {
		return fmt.Errorf("seat open: open pane: %w", err)
	}
	run, err := d.Ledger.StartHandRun(in.Task.ID, in.Seat.Name, in.Lane.Harness, in.Lane.Model, pane, in.Actor)
	if err != nil {
		closePane(ctx, d, pane)
		return fmt.Errorf("seat open: %w", err)
	}
	label := in.Task.ID + " " + in.Seat.Name
	if err := d.Herdr.Rename(ctx, pane, label); err != nil {
		return failStart(ctx, d, run, pane, fmt.Errorf("seat open: label pane: %w", err))
	}
	if err := d.Herdr.RunCommand(ctx, pane, argv); err != nil {
		return failStart(ctx, d, run, pane, fmt.Errorf("seat open: start %s: %w", in.Seat.Name, err))
	}
	if _, err := d.Herdr.Wait(ctx, pane, startStates, d.startTimeout()); err != nil {
		return failStart(ctx, d, run, pane, fmt.Errorf("seat open: agent did not start: %w", err))
	}
	line := fmt.Sprintf("hand seat %s on %s/%s pane %s", in.Seat.Name, in.Lane.Harness, in.Lane.Model, pane)
	if err := d.Ledger.AddEvent(in.Task.ID, "dispatch", line); err != nil {
		return failStart(ctx, d, run, pane, fmt.Errorf("seat open: record dispatch: %w", err))
	}
	return nil
}

// readPrompt reads the prompt file, refusing an empty one and anything over
// the cap; the read is bounded at one byte over the cap.
func readPrompt(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("seat open: read the prompt file: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxPromptBytes+1))
	if err != nil {
		return "", fmt.Errorf("seat open: read the prompt file: %w", err)
	}
	if len(data) > maxPromptBytes {
		return "", fmt.Errorf("seat open: the prompt file %s holds more than 64 KiB", path)
	}
	if strings.TrimSpace(string(data)) == "" {
		return "", fmt.Errorf("seat open: the prompt file %s is empty", path)
	}
	return string(data), nil
}

// promptTail is the fixed closing text of a hand seat's prompt: the task, the
// seat, that the seat was opened by hand, and the exact report command.
func promptTail(task, seat string) string {
	return fmt.Sprintf("\n\nThis seat was opened by hand for task %s, in seat %s.\n"+
		"File your report when you are done, with:\n"+
		"anjir2 report %s --role reviewer - <<'ANJIR_REPORT'\n<short summary>\nANJIR_REPORT\n",
		task, seat, task)
}

// failStart ends a run whose agent never started, closes its pane and returns
// the cause. That pair is the flow's own start-failure exit.
func failStart(ctx context.Context, d Deps, run int64, pane string, cause error) error {
	ctx = context.WithoutCancel(ctx)
	if err := d.Ledger.EndRun(run, "stopped", "agent-not-started"); err != nil {
		cause = errors.Join(cause, fmt.Errorf("seat open: end hand run: %w", err))
	}
	closePane(ctx, d, pane)
	return cause
}

// closePane closes a pane and prints one warning when herdr refuses.
func closePane(ctx context.Context, d Deps, pane string) {
	if err := d.Herdr.ClosePane(ctx, pane); err != nil {
		warnf(d, "warning: close pane %s: %v\n", pane, err)
	}
}

// warnf writes one notice to the app's stderr.
func warnf(d Deps, format string, args ...any) {
	w := d.Stderr
	if w == nil {
		w = os.Stderr
	}
	fmt.Fprintf(w, format, args...)
}

// laneName is "harness/model", or the harness when no model is set.
func laneName(l config.Lane) string {
	if l.Model == "" {
		return l.Harness
	}
	return l.Harness + "/" + l.Model
}

// startTimeout returns the configured start bound.
func (d Deps) startTimeout() time.Duration {
	if d.StartTimeout > 0 {
		return d.StartTimeout
	}
	return defaultStartTimeout
}
