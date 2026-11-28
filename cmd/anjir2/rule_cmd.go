package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/mfh7/anjir/v2/internal/rules"
)

func init() {
	commands["rule"] = cmdRule
}

const (
	usageRuleAdd    = `usage: anjir2 rule add <id> --words "<text>" | --words-file <path> [--seats all|a,b] [--text "<text>"] [--translation "<text>"] [--locked] [--source "<text>"]`
	usageRuleChange = `usage: anjir2 rule change <id> [--words "<text>" | --words-file <path>] [--seats all|a,b] [--text "<text>"] [--translation "<text>"] [--source "<text>"]`
	usageRuleLock   = `usage: anjir2 rule lock <id> [--off]`
	usageRuleRetire = `usage: anjir2 rule retire <id>`
	usageRuleLs     = `usage: anjir2 rule ls [--json]`
	usageRuleRecord = `usage: anjir2 rule record`
	usageRule       = usageRuleAdd + "\n" + usageRuleChange + "\n" + usageRuleLock + "\n" +
		usageRuleRetire + "\n" + usageRuleLs + "\n" + usageRuleRecord
)

// storeFunc returns the user rules store; a test passes a store in a temp HOME.
type storeFunc func() (*rules.Store, error)

// cmdRule runs `anjir2 rule add|change|lock|retire|ls|record`.
func cmdRule(_ context.Context, args []string) error {
	return runRule(args, os.Stdout, rules.NewStore)
}

// runRule dispatches on the subcommand. The store is opened only after the
// command line is valid.
func runRule(args []string, stdout io.Writer, newStore storeFunc) error {
	if len(args) == 0 {
		return errors.New(usageRule)
	}
	switch args[0] {
	case "add":
		return runRuleAdd(args[1:], stdout, newStore)
	case "change":
		return runRuleChange(args[1:], stdout, newStore)
	case "lock":
		return runRuleLock(args[1:], stdout, newStore)
	case "retire":
		return runRuleRetire(args[1:], stdout, newStore)
	case "ls":
		return runRuleLs(args[1:], stdout, newStore)
	case "record":
		return runRuleRecord(args[1:], stdout, newStore)
	}
	return errors.New(usageRule)
}

// setFlags returns the names of the flags that were given.
func setFlags(fs *flag.FlagSet) map[string]bool {
	set := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	return set
}

// wordsFrom reads the words from --words or --words-file, refusing both.
func wordsFrom(set map[string]bool, words, wordsFile string) (string, error) {
	if set["words"] && set["words-file"] {
		return "", errors.New("give --words or --words-file, not both")
	}
	if set["words-file"] {
		data, err := os.ReadFile(wordsFile)
		if err != nil {
			return "", fmt.Errorf("read words file: %w", err)
		}
		return string(data), nil
	}
	if !set["words"] {
		return "", errors.New("words is required: give --words or --words-file")
	}
	return words, nil
}

// runRuleAdd records a new rule.
func runRuleAdd(args []string, stdout io.Writer, newStore storeFunc) error {
	fs := flag.NewFlagSet("rule add", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	words := fs.String("words", "", "the user's words, verbatim")
	wordsFile := fs.String("words-file", "", "a file holding the user's words, verbatim")
	seats := fs.String("seats", "all", "all, or comma-separated seat names")
	ruleText := fs.String("text", "", "the rule in neutral words of the seat language, the form the seats read")
	translation := fs.String("translation", "", "an optional translation")
	locked := fs.Bool("locked", false, "lock the rule")
	source := fs.String("source", "", "where the rule comes from, such as a repo and decision id")
	pos, err := parseArgs(fs, args)
	if err != nil || len(pos) != 1 {
		return errors.New(usageRuleAdd)
	}
	id := pos[0]
	if err := rules.ValidID(id); err != nil {
		return err
	}
	text, err := wordsFrom(setFlags(fs), *words, *wordsFile)
	if err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" {
		return errors.New("words is empty")
	}
	seatList, err := rules.ParseSeats(*seats)
	if err != nil {
		return err
	}
	store, err := newStore()
	if err != nil {
		return err
	}
	row, err := store.Add(rules.Rule{
		ID: id, Seats: seatList, Words: text, Text: *ruleText, Translation: *translation,
		Locked: *locked, Source: *source,
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "U-%d rule add %s\n", row, id)
	return nil
}

// runRuleChange replaces the fields the command line names.
func runRuleChange(args []string, stdout io.Writer, newStore storeFunc) error {
	fs := flag.NewFlagSet("rule change", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	words := fs.String("words", "", "the user's words, verbatim")
	wordsFile := fs.String("words-file", "", "a file holding the user's words, verbatim")
	seats := fs.String("seats", "", "all, or comma-separated seat names")
	ruleText := fs.String("text", "", "the rule in neutral words of the seat language, the form the seats read")
	translation := fs.String("translation", "", "an optional translation")
	source := fs.String("source", "", "where the rule comes from")
	pos, err := parseArgs(fs, args)
	if err != nil || len(pos) != 1 {
		return errors.New(usageRuleChange)
	}
	id := pos[0]
	set := setFlags(fs)
	var patch rules.Patch
	if set["words"] || set["words-file"] {
		text, err := wordsFrom(set, *words, *wordsFile)
		if err != nil {
			return err
		}
		if strings.TrimSpace(text) == "" {
			return errors.New("words is empty")
		}
		patch.Words = &text
	}
	if set["text"] {
		patch.Text = ruleText
	}
	if set["seats"] {
		seatList, err := rules.ParseSeats(*seats)
		if err != nil {
			return err
		}
		patch.Seats = &seatList
	}
	if set["translation"] {
		patch.Translation = translation
	}
	if set["source"] {
		patch.Source = source
	}
	if patch.Words == nil && patch.Text == nil && patch.Seats == nil && patch.Translation == nil && patch.Source == nil {
		return errors.New("change needs at least one of --words, --words-file, --text, --seats, --translation, --source")
	}
	store, err := newStore()
	if err != nil {
		return err
	}
	row, err := store.Change(id, patch)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "U-%d rule change %s\n", row, id)
	return nil
}

// runRuleLock locks a rule, or unlocks it with --off.
func runRuleLock(args []string, stdout io.Writer, newStore storeFunc) error {
	fs := flag.NewFlagSet("rule lock", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	off := fs.Bool("off", false, "unlock the rule")
	pos, err := parseArgs(fs, args)
	if err != nil || len(pos) != 1 {
		return errors.New(usageRuleLock)
	}
	id := pos[0]
	store, err := newStore()
	if err != nil {
		return err
	}
	row, err := store.SetLocked(id, !*off)
	if err != nil {
		return err
	}
	action := "lock"
	if *off {
		action = "unlock"
	}
	fmt.Fprintf(stdout, "U-%d rule %s %s\n", row, action, id)
	return nil
}

// runRuleRetire removes a rule from the file; its history stays.
func runRuleRetire(args []string, stdout io.Writer, newStore storeFunc) error {
	if len(args) != 1 {
		return errors.New(usageRuleRetire)
	}
	id := args[0]
	store, err := newStore()
	if err != nil {
		return err
	}
	row, err := store.Retire(id)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "U-%d rule retire %s\n", row, id)
	return nil
}

// ruleView is one rule in `rule ls --json`.
type ruleView struct {
	ID          string      `json:"id"`
	Seats       rules.Seats `json:"seats"`
	Words       string      `json:"words"`
	Text        string      `json:"text,omitempty"`
	Translation string      `json:"translation,omitempty"`
	Locked      bool        `json:"locked"`
	Source      string      `json:"source,omitempty"`
	History     string      `json:"history"`
}

// ruleList is the whole `rule ls --json` document.
type ruleList struct {
	Rules       []ruleView `json:"rules"`
	Differences []string   `json:"differences"`
}

// runRuleLs prints every rule of the file and then any difference from the
// history. It writes nothing.
func runRuleLs(args []string, stdout io.Writer, newStore storeFunc) error {
	fs := flag.NewFlagSet("rule ls", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	asJSON := fs.Bool("json", false, "print JSON")
	pos, err := parseArgs(fs, args)
	if err != nil || len(pos) != 0 {
		return errors.New(usageRuleLs)
	}
	store, err := newStore()
	if err != nil {
		return err
	}
	list, diffs, err := store.List()
	if err != nil {
		return err
	}
	if *asJSON {
		doc := ruleList{Rules: make([]ruleView, 0, len(list)), Differences: make([]string, 0, len(diffs))}
		for _, item := range list {
			doc.Rules = append(doc.Rules, ruleView{
				ID: item.Rule.ID, Seats: item.Rule.Seats, Words: item.Rule.Words, Text: item.Rule.Text,
				Translation: item.Rule.Translation, Locked: item.Rule.Locked,
				Source: item.Rule.Source, History: historyLabel(item.Row),
			})
		}
		for _, d := range diffs {
			doc.Differences = append(doc.Differences, d.String())
		}
		data, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, string(data))
		return err
	}
	if len(list) == 0 {
		fmt.Fprintln(stdout, "no rules")
	}
	for _, item := range list {
		r := item.Rule
		fmt.Fprintf(stdout, "rule %s  %s  seats=%s  locked=%t  source=%s\n",
			r.ID, historyLabel(item.Row), r.Seats.String(), r.Locked, r.Source)
		fmt.Fprintf(stdout, "words:\n%s\n", r.Words)
		if r.Text != "" {
			fmt.Fprintf(stdout, "text:\n%s\n", r.Text)
		}
		if r.Translation != "" {
			fmt.Fprintf(stdout, "translation (added):\n%s\n", r.Translation)
		}
	}
	for _, d := range diffs {
		fmt.Fprintln(stdout, d.String())
	}
	return nil
}

// historyLabel is "U-n" for a row and "no history" for none.
func historyLabel(row int64) string {
	if row == 0 {
		return "no history"
	}
	return fmt.Sprintf("U-%d", row)
}

// runRuleRecord writes one history row for every difference.
func runRuleRecord(args []string, stdout io.Writer, newStore storeFunc) error {
	if len(args) != 0 {
		return errors.New(usageRuleRecord)
	}
	store, err := newStore()
	if err != nil {
		return err
	}
	results, err := store.Record()
	for _, r := range results {
		fmt.Fprintf(stdout, "U-%d rule record %s\n", r.Row, r.ID)
	}
	if err != nil {
		return err
	}
	if len(results) == 0 {
		fmt.Fprintln(stdout, "rules.toml and the history agree; nothing recorded")
	}
	return nil
}
