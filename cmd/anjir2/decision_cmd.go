package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

func init() {
	commands["decision"] = cmdDecision
}

// usageDecisionAdd and usageDecisionLs are the lines a bad decision command
// line returns; usageDecision is the one for a missing or unknown subcommand.
const (
	usageDecisionAdd          = `usage: anjir2 decision add "<question>" "<answer>" --by user|architect|delegate [--why "..."] [--task T-n]  or  anjir2 decision add "<question>" --open [--yes-option x] [--details "..."] [--why "..."] [--task T-n]`
	usageDecisionAnswer       = `usage: anjir2 decision answer D-n "<answer>" --by user|architect|delegate [--quota-yes] [--option x | --no-option]  or  anjir2 decision answer D-n --by user --quota-yes`
	usageDecisionLs           = "usage: anjir2 decision ls [--open] [--json]"
	usageDecision             = usageDecisionAdd + "\n" + usageDecisionAnswer + "\n" + usageDecisionLs
	quotaYesFlagUsage         = "mark the user's answer as a yes for --quota-ok, --fix-ok and --size-ok (an old decision that stores no option)"
	permissionQuestionCommand = `record it with anjir2 decision add "<question>" --open --yes-option a`
)

// permissionQuestion reports whether q is a gate's permission question.
func permissionQuestion(q string) bool {
	return strings.HasPrefix(q, "quota: ") || strings.HasPrefix(q, "size: ") || strings.HasPrefix(q, "fix: continue ") || strings.HasPrefix(q, "brief: run ") || strings.HasPrefix(q, "goal: done ") || strings.HasPrefix(q, "goal: clear ")
}

// decisionDeps is what the decision commands call. cmdDecision passes the real
// repository and app functions; a test passes fakes or the real app in a temp
// directory.
type decisionDeps struct {
	repo func() (string, error)
	add  func(repo, question, answer, by, why string) (int64, error)
	// addOpen records a question with no answer; answer fills it.
	addOpen func(repo, question, why string) (int64, error)
	// addOpenTask records an open question that the stopped task waits for.
	addOpenTask func(repo, question, why, task string) (int64, error)
	// addOpenOption, addOpenTaskOption and answerOption record the yes option
	// and chosen option letter; the old fields serve no-letter questions.
	addOpenOption     func(repo, question, why, yesOption string) (int64, error)
	addOpenTaskOption func(repo, question, why, task, yesOption string) (int64, error)
	// addOpenSpec records an open question with details, why, yes option and
	// task link; runDecisionAdd uses it only when --details is set.
	addOpenSpec func(repo string, spec app.OpenDecisionSpec) (int64, error)
	// addTask records an answered decision that routes the stopped task.
	addTask      func(repo, question, answer, by, why, task string) (int64, error)
	answer       func(repo string, id int64, answer, by string) error
	answerOption func(repo string, id int64, answer, by, option string) error
	// answerWords answers a lettered question whose answer is none of its options.
	answerWords func(repo string, id int64, answer, by string) error
	// checkQuotaYes refuses --quota-yes on a lettered decision; nil skips it.
	checkQuotaYes func(repo string, id int64) error
	// markQuotaYes marks an answered decision of the user as a yes for
	// --quota-ok.
	markQuotaYes func(repo string, id int64) error
	list         func(repo string) ([]ledger.Decision, error)
	// marks reads the user's yes mark of the decisions the listing prints;
	// nil means no marks.
	marks func(repo string, decisions []ledger.Decision) (map[int64]bool, error)
	// options reads the listing's yes options and choices; nil means none.
	options func(repo string, decisions []ledger.Decision) (map[int64]string, map[int64]string, error)
	// architectPane names the repository's architect pane, or "" when the
	// repository has no architect seat.
	architectPane func(repo string) string
}

// cmdDecision runs `anjir2 decision add|answer|ls`.
func cmdDecision(_ context.Context, args []string) error {
	a := app.New(app.Opts{})
	return runDecision(args, os.Stdout, decisionDeps{repo: repoRoot, add: a.AddDecision, addOpen: a.AddOpenDecision, addOpenOption: a.AddOpenDecisionWithOption, addOpenTask: a.AddOpenDecisionForTask, addOpenTaskOption: a.AddOpenDecisionForTaskWithOption, addOpenSpec: a.AddOpenDecisionWithSpec, addTask: a.AddDecisionForTask, answer: a.AnswerDecision, answerOption: a.AnswerDecisionWithOption, answerWords: a.AnswerDecisionInWords,
		checkQuotaYes: a.CheckQuotaYesMark, markQuotaYes: a.MarkQuotaYes, list: a.Decisions, marks: app.QuotaYesMarks, options: app.DecisionOptionLetters, architectPane: app.ArchitectPane})
}

// runDecision dispatches on the subcommand. The repository is found only after
// the command line is valid.
func runDecision(args []string, stdout io.Writer, d decisionDeps) error {
	if len(args) == 0 {
		return errors.New(usageDecision)
	}
	switch args[0] {
	case "add":
		return runDecisionAdd(args[1:], stdout, d)
	case "answer":
		return runDecisionAnswer(args[1:], stdout, d)
	case "ls":
		return runDecisionLs(args[1:], stdout, d)
	}
	return errors.New(usageDecision)
}

// runDecisionAdd records one decision. It takes exactly two positionals, the
// question and the answer; --by is required; the flags may come before or
// after them. With --open it takes exactly one positional, the question, and
// no --by: the question waits for an answer. With --task as well, the open
// question is linked to the stopped task that waits for it; on an answered
// decision --task records the decision as the route of that stopped task.
func runDecisionAdd(args []string, stdout io.Writer, d decisionDeps) error {
	fs := flag.NewFlagSet("decision add", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	by := fs.String("by", "", "who decided: user, architect or delegate (required)")
	why := fs.String("why", "", "the reason (optional)")
	open := fs.Bool("open", false, "record a question with no answer yet")
	yesOption := fs.String("yes-option", "", "the letter of the option that means yes (with --open)")
	details := fs.String("details", "", "the long text with the options (with --open)")
	task := fs.String("task", "", "the stopped task (T-n) the decision is for")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return errors.New(usageDecisionAdd)
	}
	if *open {
		if len(pos) != 1 || setFlag(fs, "by") {
			return errors.New(usageDecisionAdd)
		}
		if setFlag(fs, "details") && strings.TrimSpace(*details) == "" {
			return errors.New("--details needs a text")
		}
		letter := ""
		if setFlag(fs, "yes-option") {
			l, ok := app.DecisionOptionLetter(*yesOption)
			if !ok {
				return fmt.Errorf("--yes-option must be a single letter a-z, got %q", *yesOption)
			}
			if !app.DecisionShowsOption(pos[0], *details, l) {
				return fmt.Errorf("--yes-option %s: the question shows no option (%s)", l, l)
			}
			if permissionQuestion(pos[0]) && !app.DecisionQuestionShowsOption(pos[0], l) {
				return fmt.Errorf("a permission question needs its yes option: %s", permissionQuestionCommand)
			}
			letter = l
		} else if permissionQuestion(pos[0]) {
			return fmt.Errorf("a permission question needs its yes option: %s", permissionQuestionCommand)
		}
		if setFlag(fs, "task") && !validTaskID(*task) {
			return fmt.Errorf("%q is not a task id like T-3", *task)
		}
		repo, err := d.repo()
		if err != nil {
			return err
		}
		var id int64
		if setFlag(fs, "details") {
			spec := app.OpenDecisionSpec{Question: pos[0], Details: *details, Why: *why, YesOption: letter}
			if setFlag(fs, "task") {
				spec.Task = *task
			}
			id, err = d.addOpenSpec(repo, spec)
		} else {
			switch {
			case setFlag(fs, "task") && letter != "":
				id, err = d.addOpenTaskOption(repo, pos[0], *why, *task, letter)
			case setFlag(fs, "task"):
				id, err = d.addOpenTask(repo, pos[0], *why, *task)
			case letter != "":
				id, err = d.addOpenOption(repo, pos[0], *why, letter)
			default:
				id, err = d.addOpen(repo, pos[0], *why)
			}
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "recorded open decision D-%d\n", id)
		if setFlag(fs, "task") {
			fmt.Fprintf(stdout, "%s waits for D-%d\n", *task, id)
		}
		return nil
	}
	if setFlag(fs, "yes-option") || setFlag(fs, "details") {
		return errors.New(usageDecisionAdd)
	}
	if len(pos) != 2 || !setFlag(fs, "by") {
		return errors.New(usageDecisionAdd)
	}
	if !validDeciderFlag(*by) {
		return fmt.Errorf("--by must be user, architect or delegate, got %q", *by)
	}
	if setFlag(fs, "task") && !validTaskID(*task) {
		return fmt.Errorf("%q is not a task id like T-3", *task)
	}
	if (*by == "user" || *by == "delegate") && permissionQuestion(pos[0]) {
		return fmt.Errorf("a permission question needs its yes option: %s", permissionQuestionCommand)
	}
	repo, err := d.repo()
	if err != nil {
		return err
	}
	if err := checkArchitectSeat(d, repo, *by); err != nil {
		return err
	}
	if setFlag(fs, "task") {
		id, err := d.addTask(repo, pos[0], pos[1], *by, *why, *task)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "recorded decision D-%d\n%s routed by D-%d\n", id, *task, id)
		printNotTold(stdout, id, *by)
		return nil
	}
	id, err := d.add(repo, pos[0], pos[1], *by, *why)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "recorded decision D-%d\n", id)
	printNotTold(stdout, id, *by)
	return nil
}

// runDecisionAnswer fills the answer of an open decision, or marks an answered
// one as the user's yes for the quota, fix and size gates. D-n and the answer
// are the two positionals and --by is required; --quota-yes with --by user
// stores the answer and marks it, and with D-n alone it marks an answer already
// stored.
func runDecisionAnswer(args []string, stdout io.Writer, d decisionDeps) error {
	fs := flag.NewFlagSet("decision answer", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	by := fs.String("by", "", "who answered: user, architect or delegate (required)")
	mark := fs.Bool("quota-yes", false, quotaYesFlagUsage)
	option := fs.String("option", "", "the letter of the option chosen (a lettered question)")
	noOption := fs.Bool("no-option", false, "the answer chooses none of the options; it is never a yes")
	pos, err := parseArgs(fs, args)
	if err != nil || !setFlag(fs, "by") {
		return errors.New(usageDecisionAnswer)
	}
	if setFlag(fs, "option") && *mark || *noOption && (setFlag(fs, "option") || *mark) {
		return errors.New(usageDecisionAnswer)
	}
	switch {
	case len(pos) == 2:
	case len(pos) == 1 && *mark:
	default:
		return errors.New(usageDecisionAnswer)
	}
	if setFlag(fs, "option") {
		if _, ok := app.DecisionOptionLetter(*option); !ok {
			return fmt.Errorf("--option must be a single letter a-z, got %q", *option)
		}
	}
	if !validDeciderFlag(*by) {
		return fmt.Errorf("--by must be user, architect or delegate, got %q", *by)
	}
	if *mark && *by != "user" {
		return errors.New("--quota-yes needs --by user")
	}
	num, ok := strings.CutPrefix(pos[0], "D-")
	id, err := strconv.ParseInt(num, 10, 64)
	if !ok || err != nil || id < 1 {
		return fmt.Errorf("%q is not a decision id like D-3", pos[0])
	}
	repo, err := d.repo()
	if err != nil {
		return err
	}
	if err := checkArchitectSeat(d, repo, *by); err != nil {
		return err
	}
	if *mark && d.checkQuotaYes != nil {
		if err := d.checkQuotaYes(repo, id); err != nil {
			return err
		}
	}
	if len(pos) == 2 {
		var err error
		if setFlag(fs, "option") {
			err = d.answerOption(repo, id, pos[1], *by, *option)
		} else if *noOption {
			err = d.answerWords(repo, id, pos[1], *by)
		} else {
			err = d.answer(repo, id, pos[1], *by)
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "answered decision D-%d\n", id)
		printNotTold(stdout, id, *by)
	}
	if *mark {
		if err := d.markQuotaYes(repo, id); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "marked decision D-%d as the user's yes for --quota-ok, --fix-ok and --size-ok\n", id)
	}
	return nil
}

// printNotTold tells the architect that recording a decision wakes nobody: the
// manager learns of it only from a message.
func printNotTold(stdout io.Writer, id int64, by string) {
	if by == "architect" {
		fmt.Fprintf(stdout, "the manager is not told of D-%d: send it with anjir2 say --to manager --from architect \"<text>\"\n", id)
	}
}

// setFlag reports whether fs saw name on the command line.
func setFlag(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			set = true
		}
	})
	return set
}

// validTaskID reports whether s is a task id like T-3.
func validTaskID(s string) bool {
	num, ok := strings.CutPrefix(s, "T-")
	id, err := strconv.ParseInt(num, 10, 64)
	return ok && err == nil && id >= 1
}

// checkArchitectSeat refuses --by architect in a repository whose ledger names
// no architect pane: without an architect seat, an answer recorded by
// architect is someone else's words under the architect's name.
func checkArchitectSeat(d decisionDeps, repo, by string) error {
	if by != "architect" || strings.TrimSpace(d.architectPane(repo)) != "" {
		return nil
	}
	return errors.New("--by architect: this repository has no architect seat (architect.pane is not set); record the user's words --by user, another person's --by delegate, or set the architect pane first: anjir2 set architect.pane <pane id>")
}

// validDeciderFlag reports whether by is a decider the ledger accepts.
func validDeciderFlag(by string) bool {
	return by == "user" || by == "architect" || by == "delegate"
}

// decisionJSON is one decision in the --json output.
type decisionJSON struct {
	ID        int64     `json:"id"`
	Time      time.Time `json:"time"`
	Question  string    `json:"question"`
	Answer    string    `json:"answer"`
	DecidedBy string    `json:"decided_by"`
	Why       string    `json:"why"`
	Details   string    `json:"details,omitempty"`
	Open      bool      `json:"open"`
	// AnsweredAt is RFC3339, or empty for a decision never open or still open.
	AnsweredAt string `json:"answered_at"`
	// QuotaYes is true when the user's answer carries the quota-yes mark.
	QuotaYes bool `json:"quota_yes,omitempty"`
	// YesOption and Choice are the stored yes option and recorded choice letters.
	YesOption string `json:"yes_option,omitempty"`
	Choice    string `json:"choice,omitempty"`
}

// runDecisionLs lists the decisions, oldest first: a block per decision, or
// indented JSON with --json.
func runDecisionLs(args []string, stdout io.Writer, d decisionDeps) error {
	fs := flag.NewFlagSet("decision ls", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	jsonFlag := fs.Bool("json", false, "print the decisions as indented JSON")
	openFlag := fs.Bool("open", false, "list only the decisions still waiting for an answer")
	pos, err := parseArgs(fs, args)
	if err != nil || len(pos) != 0 {
		return errors.New(usageDecisionLs)
	}
	repo, err := d.repo()
	if err != nil {
		return err
	}
	decisions, err := d.list(repo)
	if err != nil {
		return err
	}
	if *openFlag {
		var open []ledger.Decision
		for _, x := range decisions {
			if x.Open {
				open = append(open, x)
			}
		}
		decisions = open
	}
	marks := map[int64]bool{}
	if d.marks != nil && !*openFlag && len(decisions) > 0 {
		marks, err = d.marks(repo, decisions)
		if err != nil {
			return err
		}
	}
	yesOptions, choices := map[int64]string{}, map[int64]string{}
	if d.options != nil && !*openFlag && len(decisions) > 0 {
		if yesOptions, choices, err = d.options(repo, decisions); err != nil {
			return err
		}
	}
	if *jsonFlag {
		rows := make([]decisionJSON, 0, len(decisions))
		for _, x := range decisions {
			answeredAt := ""
			if !x.AnsweredAt.IsZero() {
				answeredAt = x.AnsweredAt.UTC().Format(time.RFC3339)
			}
			quotaYes := !x.Open && x.DecidedBy == "user" && marks[x.ID]
			rows = append(rows, decisionJSON{ID: x.ID, Time: x.Time, Question: x.Question, Answer: x.Answer, DecidedBy: x.DecidedBy, Why: x.Why, Details: x.Details, Open: x.Open, AnsweredAt: answeredAt, QuotaYes: quotaYes, YesOption: yesOptions[x.ID], Choice: choices[x.ID]})
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rows)
	}
	if len(decisions) == 0 {
		if *openFlag {
			fmt.Fprintln(stdout, "no open decisions")
			return nil
		}
		fmt.Fprintln(stdout, "no decisions recorded")
		return nil
	}
	fmt.Fprint(stdout, app.DecisionBlocksForListing(decisions, marks, yesOptions, choices))
	return nil
}
