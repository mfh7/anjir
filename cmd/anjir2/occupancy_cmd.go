package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/occupancy"
)

func init() {
	commands["occupancy"] = cmdOccupancy
}

const usageOccupancy = "usage: anjir2 occupancy [--json]"

// cmdOccupancy prints the occupancy data: one row per (seat, model) pair.
// With --json, prints indented JSON; without it, prints a plain table.
func cmdOccupancy(_ context.Context, args []string) error {
	fs := flag.NewFlagSet("occupancy", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	jsonFlag := fs.Bool("json", false, "print rows as indented JSON")
	pos, err := parseArgs(fs, args)
	if err != nil || len(pos) != 0 {
		return errors.New(usageOccupancy)
	}

	repo, err := repoRoot()
	if err != nil {
		return err
	}

	rows, err := app.New(app.Opts{}).Occupancy(repo)
	if err != nil {
		return err
	}

	if *jsonFlag {
		return printJSON(rows)
	}
	return printTable(rows)
}

func printJSON(rows []occupancy.Row) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(rows)
}

func printTable(rows []occupancy.Row) error {
	if len(rows) == 0 {
		fmt.Println("no runs yet")
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "SEAT\tMODEL\tWORKSTATIONS\tRUNS\tDONE\tSTOPPED\tLANDED\tNOFIX\tTASKS-WITH-FIX\tVERDICTS\tMEDIAN\tLAST USED\tCEILING")

	for _, row := range rows {
		fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%d\t%d\t%s\t%d\t%d\t%s\t%s\t%s\t%s\n",
			row.Seat,
			row.Model,
			strings.Join(row.Workstations, ", "),
			row.Runs,
			row.Done,
			row.Stopped,
			formatLanded(row.Landed),
			row.LandedNoFix,
			row.TasksWithFix,
			formatVerdicts(row.Verdicts),
			formatMedian(row.MedianSeconds),
			formatLastUsed(row.LastUsed),
			row.Ceiling,
		)
	}
	return w.Flush()
}

func formatLanded(landed map[string]int) string {
	if len(landed) == 0 {
		return "-"
	}
	// Sort by tier order
	tierOrder := []string{"one-shot", "reviewed", "spec"}
	var parts []string
	for _, tier := range tierOrder {
		if count, ok := landed[tier]; ok && count > 0 {
			parts = append(parts, fmt.Sprintf("%s:%d", tier, count))
		}
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, " ")
}

func formatVerdicts(verdicts map[string]int) string {
	if len(verdicts) == 0 {
		return "-"
	}
	// Sort for consistent output
	keys := make([]string, 0, len(verdicts))
	for k := range verdicts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s:%d", k, verdicts[k]))
	}
	return strings.Join(parts, " ")
}

func formatMedian(seconds float64) string {
	if seconds == 0 {
		return "-"
	}
	// Round to nearest second
	return strconv.FormatInt(int64(seconds+0.5), 10) + "s"
}

func formatLastUsed(lastUsed string) string {
	if lastUsed == "" {
		return "-"
	}
	// Parse and format as relative time or just return as-is
	t, err := time.Parse(time.RFC3339, lastUsed)
	if err != nil {
		return lastUsed
	}
	// Format as YYYY-MM-DD HH:MM
	return t.Format("2006-01-02 15:04")
}
