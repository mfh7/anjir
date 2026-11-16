package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

const usageGate = "usage: anjir2 gate [--again]  or  anjir2 gate ls [--json]  or  anjir2 gate --run <sha>"

// gateDeps is what the gate command calls. cmdGate passes the real repository
// and app functions; a test passes fakes.
type gateDeps struct {
	repo func() (string, error)
	gate func(repo string, again bool) (string, error)
	run  func(repo, sha string) error
	list func(repo string) ([]ledger.Gate, error)
}

// cmdGate runs `anjir2 gate`, `gate --again`, `gate ls [--json]` and the
// hidden `gate --run <sha>`.
func cmdGate(_ context.Context, args []string) error {
	return runGate(args, os.Stdout, realGateDeps())
}

// realGateDeps is the wiring cmdGate uses.
func realGateDeps() gateDeps {
	a := app.New(app.Opts{})
	return gateDeps{repo: pushRepo, gate: a.Gate, run: a.GateRun, list: a.Gates}
}

// runGate starts a gate run, or lists the recorded ones for `ls`.
func runGate(args []string, stdout io.Writer, d gateDeps) error {
	if len(args) > 0 && args[0] == "ls" {
		return runGateLs(args[1:], stdout, d)
	}
	fs := flag.NewFlagSet("gate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	again := fs.Bool("again", false, "rerun a gate of this sha even when it passed")
	run := fs.String("run", "", "the sha of the background gate body (hidden)")
	pos, err := parseArgs(fs, args)
	if err != nil || len(pos) != 0 {
		return errors.New(usageGate)
	}
	repo, err := d.repo()
	if err != nil {
		return err
	}
	if *run != "" {
		return d.run(repo, *run)
	}
	line, err := d.gate(repo, *again)
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, line)
	return nil
}

// gateJSON is one gate in the --json output.
type gateJSON struct {
	SHA             string    `json:"sha"`
	Status          string    `json:"status"`
	Start           time.Time `json:"start"`
	DurationSeconds int64     `json:"duration_seconds"`
}

// runGateLs lists the recorded gates, newest last: a table, or indented JSON
// with --json.
func runGateLs(args []string, stdout io.Writer, d gateDeps) error {
	fs := flag.NewFlagSet("gate ls", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	jsonFlag := fs.Bool("json", false, "print the gates as indented JSON")
	pos, err := parseArgs(fs, args)
	if err != nil || len(pos) != 0 {
		return errors.New("usage: anjir2 gate ls [--json]")
	}
	repo, err := d.repo()
	if err != nil {
		return err
	}
	gates, err := d.list(repo)
	if err != nil {
		return err
	}
	now := time.Now()
	duration := func(g ledger.Gate) time.Duration {
		end := g.EndedAt
		if end.IsZero() {
			end = now
		}
		return end.Sub(g.StartedAt).Round(time.Second)
	}
	if *jsonFlag {
		rows := make([]gateJSON, 0, len(gates))
		for _, g := range gates {
			rows = append(rows, gateJSON{SHA: g.SHA, Status: g.Status, Start: g.StartedAt.UTC(), DurationSeconds: int64(duration(g).Seconds())})
		}
		out, err := json.MarshalIndent(rows, "", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintln(stdout, string(out))
		return nil
	}
	w := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "SHA\tSTATUS\tSTART\tDURATION")
	for _, g := range gates {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", g.SHA, g.Status, g.StartedAt.Local().Format("2006-01-02 15:04:05"), duration(g))
	}
	return w.Flush()
}
