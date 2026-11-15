package app

import (
	"context"
	"fmt"
	"io"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// Continue runs a stopped task on from its stage boundary after an outside
// stop, printing the plan on w and returning a refusal as its error.
func (a *App) Continue(ctx context.Context, repo, id string, dryRun bool, w io.Writer) error {
	p, err := config.Load(repo)
	if err != nil {
		return err
	}
	if err := checkFreeDisk(p); err != nil {
		return err
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()

	hc := a.herdrClient(repo)
	d, err := a.flowDeps(l, repo, p, hc)
	if err != nil {
		return err
	}
	line, err := flow.Continue(ctx, d, repo, p, id, dryRun)
	if err != nil {
		return err
	}
	fmt.Fprintln(w, line)
	return nil
}
