package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/quota"
)

func init() {
	commands["quota"] = cmdQuota
}

const usageQuota = "usage: anjir2 quota [--machine]"

// builtinQuota is the per-user built-in reader of the real home. A home
// directory that cannot be read gives no reader, so launches stay unchecked as
// they were before the built-in reader.
func builtinQuota() quota.Reader {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return app.DefaultQuota(home, os.Stderr)
}

// exitCodeError makes execute return a specific exit code without printing.
type exitCodeError struct{ code int }

func (e exitCodeError) Error() string { return fmt.Sprintf("exit code %d", e.code) }

// cmdQuota prints one line per provider reading. With --machine the lines are
// anjir v1's capacity.sh lines and the exit code is 3 when a line is not ok.
// CAPACITY_SECTIONS selects lanes as in v1; a bad value exits 2 with v1's line.
func cmdQuota(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("quota", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	machine := fs.Bool("machine", false, "print anjir v1's machine lines")
	pos, err := parseArgs(fs, args)
	if err != nil || len(pos) != 0 {
		return errors.New(usageQuota)
	}
	sections, err := quota.ParseSections(os.LookupEnv("CAPACITY_SECTIONS"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitCodeError{2}
	}
	root, err := repoRoot()
	if err != nil {
		root = ""
	}
	lines, warnings, err := app.New(app.Opts{}).QuotaMachine(ctx, sections, root)
	for _, w := range warnings {
		fmt.Fprintf(os.Stderr, "warning: %s\n", w)
	}
	if err != nil {
		return err
	}
	for _, l := range lines {
		if *machine {
			fmt.Println(l.String())
		} else {
			fmt.Println(plainQuotaLine(l))
		}
	}
	if *machine && quota.ExitCode(lines) == 3 {
		return exitCodeError{3}
	}
	return nil
}

// plainQuotaLine is the short human form of one line. A line without an
// account (an API key, D-1998) names the lane alone.
func plainQuotaLine(l quota.Line) string {
	name := l.Lane
	if l.Account != "" {
		name += " " + l.Account
	}
	if l.Reason != "" {
		if quota.ReasonToken(l.Reason) == "not-subscribed" {
			return fmt.Sprintf("%s: subscription not active", name)
		}
		return fmt.Sprintf("%s: unreadable (%s)", name, quota.ReasonToken(l.Reason))
	}
	used := "-"
	switch {
	case l.HasUsedPct:
		used = strconv.FormatFloat(l.UsedPct, 'f', 1, 64) + "%"
	case l.HasUsed:
		used = fmt.Sprintf("%d of %d", l.Used, l.Limit)
	}
	resets := "-"
	if !l.Resets.IsZero() {
		resets = l.Resets.UTC().Format("2006-01-02T15:04:05Z")
	}
	return fmt.Sprintf("%s: %s used in %s, resets %s (%s)", name, used, l.Window, resets, l.State)
}
