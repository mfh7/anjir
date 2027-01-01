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

const usageQuota = "usage: anjir2 quota [--machine | --seats]"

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
	seats := fs.Bool("seats", false, "show each seat's lanes and the lane a launch would take")
	pos, err := parseArgs(fs, args)
	if err != nil || len(pos) != 0 {
		return errors.New(usageQuota)
	}
	if *seats {
		if *machine {
			return errors.New("quota: --seats and --machine cannot be used together")
		}
		root, err := repoRoot()
		if err != nil {
			return err
		}
		return app.New(app.Opts{BuiltinQuota: builtinQuota()}).SeatViews(ctx, root, os.Stdout)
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
	out, code := quotaOutput(lines, *machine)
	for _, line := range out {
		fmt.Println(line)
	}
	if code != 0 {
		return exitCodeError{code}
	}
	return nil
}

// quotaOutput returns the lines anjir2 quota prints and its exit code: the
// plain human lines, or the machine lines without the PlainOnly rows. Only the
// machine form returns exit code 3.
func quotaOutput(lines []quota.Line, machine bool) ([]string, int) {
	out := make([]string, 0, len(lines))
	if machine {
		for _, l := range lines {
			if l.PlainOnly {
				continue
			}
			out = append(out, l.String())
		}
		if quota.ExitCode(lines) == 3 {
			return out, 3
		}
		return out, 0
	}
	for _, l := range lines {
		out = append(out, plainQuotaLine(l))
	}
	return out, 0
}

// plainQuotaLine is the short human form of one line. A line without an
// account (an API key, D-1998) names the lane alone.
func plainQuotaLine(l quota.Line) string {
	name := l.Lane
	if l.Account != "" {
		name += " " + l.Account
	}
	if l.Ended {
		return fmt.Sprintf("%s: subscription not active", name)
	}
	if l.Reason != "" {
		reason := quota.ReasonToken(l.Reason)
		if l.Code != "" {
			return fmt.Sprintf("%s: unreadable (%s, code %s)", name, reason, l.Code)
		}
		return fmt.Sprintf("%s: unreadable (%s)", name, reason)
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
