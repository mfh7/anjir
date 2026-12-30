package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/report"
	"github.com/mfh7/anjir/v2/internal/usage"
)

// Show writes a task's plain-text summary: the ledger rows through
// report.Summary, the token usage of each run, and the task's diffstat. The
// base comes from the project config, falling back to the repository's
// current branch. Token usage that cannot be read is shown as the reason; it
// never fails Show.
func (a *App) Show(repo, taskID string, w io.Writer) error {
	p, warnings, err := config.LoadForRead(repo)
	if err != nil {
		return err
	}
	for _, w := range warnings {
		fmt.Fprintf(a.stderr(), "anjir2: warning: %s\n", w)
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()

	t, err := l.Task(taskID)
	if err != nil {
		return err
	}
	runs, err := l.Runs(taskID)
	if err != nil {
		return err
	}
	events, err := l.Events(taskID)
	if err != nil {
		return err
	}
	tasks, err := l.Tasks()
	if err != nil {
		return err
	}
	rounds, err := ledger.BlockedBriefRounds(tasks, t.Title, t.ID, l.Events)
	if err != nil {
		return err
	}
	briefRounds := ledger.BriefRoundsText(rounds)

	base := p.BaseBranch
	if base == "" {
		if base, err = gitx.CurrentBranch(repo); err != nil {
			return err
		}
	}
	// A harness table that cannot be read leaves every name its own kind; it
	// never fails Show.
	table, _ := a.harnessTable()
	tokens := runTokens(usageLocator(l, p), harnessKind(table), taskWorktreeDir(l, p, t.ID), t, runs, time.Now())
	if err := report.Summary(w, t, runs, events, tokens, taskDiffstat(repo, base, p, t), watchdog.DecisionLines(events)); err != nil {
		return err
	}
	if briefRounds != "" {
		if _, err := fmt.Fprintf(w, "\nBrief rounds: %s\n", briefRounds); err != nil {
			return err
		}
	}
	inbox, err := inboxDir(repo)
	if err != nil {
		return err
	}
	return report.ReviewSection(w, inbox, taskID)
}

// taskWorktreeDir returns the worktree path stored for the task, or
// WorktreesDir/<id> when none is stored.
func taskWorktreeDir(l *ledger.Ledger, p config.Project, id string) string {
	if _, dir, _, err := l.TaskRequest(id); err == nil && dir != "" {
		return dir
	}
	return filepath.Join(p.WorktreesDir, id)
}

// runTokens measures the token usage of each run from its harness's session
// files, for the task's worktree. Runs are measured together, so a call counts
// for one run only, and each run counts only the calls by its own model. A run
// whose usage cannot be read carries the reason in its Err; nothing here fails
// the summary. kind maps a run's harness to the kind whose session files it
// writes, so a [pi-b] run with kind = "pi" is measured as pi.
func runTokens(loc usage.Locator, kind func(string) string, dir string, t ledger.Task, runs []ledger.Run, now time.Time) []report.RunTokens {
	out := make([]report.RunTokens, len(runs))
	var spans []usage.Span
	var at []int // at[k] is the index in runs of spans[k]
	for i, run := range runs {
		s, err := runSpan(run, now)
		if err != nil {
			out[i].Err = err.Error()
			continue
		}
		s.Harness = kind(s.Harness)
		spans = append(spans, s)
		at = append(at, i)
	}
	tokens, errs := loc.MeasureSpans(dir, spans)
	for k, i := range at {
		if errs[k] != nil {
			out[i].Err = errs[k].Error()
			continue
		}
		out[i] = report.RunTokens{
			Calls:      tokens[k].Calls,
			Input:      tokens[k].Input,
			Output:     tokens[k].Output,
			CacheRead:  tokens[k].CacheRead,
			CacheWrite: tokens[k].CacheWrite,
		}
	}
	return out
}

// runSpan is the measurement window and model of one run: from its start to
// its end, or to now while the run is still open.
func runSpan(run ledger.Run, now time.Time) (usage.Span, error) {
	from, err := time.Parse(time.RFC3339Nano, run.StartedAt)
	if err != nil {
		return usage.Span{}, fmt.Errorf("run start time: %w", err)
	}
	to := now
	if run.EndedAt.Valid {
		if to, err = runEnd(run.EndedAt.String); err != nil {
			return usage.Span{}, fmt.Errorf("run end time: %w", err)
		}
	}
	return usage.Span{Harness: run.Harness, Model: run.Model, From: from, To: to}, nil
}

// runEnd is the last moment a run covers. A run end written before run times
// had sub-second precision has no fraction, and then stands for the whole
// second: a call written anywhere in that second is inside the run, so the end
// is 999ms into it.
func runEnd(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}, err
	}
	if !strings.Contains(s, ".") {
		t = t.Add(999 * time.Millisecond)
	}
	return t, nil
}

// taskDiffstat is the diffstat the summary prints. A spec tier parent lands its
// tickets, not a diff of its own, and it removes its worktree and branch when
// the spec phase ends, so "no branch recorded" would read as a fault instead of
// by design. Every other task uses diffstat.
func taskDiffstat(repo, base string, p config.Project, t ledger.Task) string {
	if t.Tier == flow.TierSpec && t.Status == "done" {
		return "none: the spec tier lands its tickets, not a diff of its own\n"
	}
	return diffstat(repo, base, p, t)
}

// diffstat is the task's diffstat: the one flow stored before landing, else
// the live --stat of base...branch while the branch exists. flow removes the
// branch after landing, so a task without a stored diffstat and without its
// branch reports the diffstat as unavailable instead of failing the whole
// summary; a branch that was never recorded does the same.
func diffstat(repo, base string, p config.Project, t ledger.Task) string {
	if t.Diffstat != "" {
		return t.Diffstat
	}
	if t.Branch == "" {
		return "unavailable (no branch recorded)"
	}
	out, err := gitx.DiffStat(repo, base, t.Branch)
	if err != nil {
		return fmt.Sprintf("unavailable (branch %s is gone after landing)", t.Branch)
	}
	pkgs, err := gitx.PackageLineCounts(repo, base, t.Branch, p)
	if err != nil {
		return out + "\nPackage lines: unavailable (" + err.Error() + ")"
	}
	if block := report.PackageLinesBlockAt(pkgs, p.PackageLineCap()); block != "" {
		return out + "\n" + block
	}
	return out
}

// List returns every task in the repository's ledger.
func (a *App) List(repo string) ([]ledger.Task, error) {
	l, err := ledgerFor(repo)
	if err != nil {
		return nil, err
	}
	defer l.Close()
	return l.Tasks()
}

// reportPlaceholder is the template argument the flow prompts show.
const reportPlaceholder = "<short summary>"

// Report stores a worker's report for the task in the repository's inbox and
// records a report event in the ledger whose line is the report's first
// line. The task must exist.
func (a *App) Report(repo, taskID, text string) error {
	return a.ReportWithRole(repo, taskID, "", text)
}

// ReportWithRole stores a report for the task in the repository's inbox,
// tagged by role. An empty role is the worker; "reviewer" tags a reviewer
// report. The task must exist.
func (a *App) ReportWithRole(repo, taskID, role, text string) error {
	if strings.TrimSpace(text) == "" {
		return errors.New("report text is empty")
	}
	if strings.TrimSpace(text) == reportPlaceholder {
		return fmt.Errorf("report: the text is the placeholder %q; write what you did", reportPlaceholder)
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()

	if _, err := l.Task(taskID); err != nil {
		return err
	}
	// The report file is the durable record; flow writes the ledger event when
	// it consumes the report, so one report is one event.
	dir, err := inboxDir(repo)
	if err != nil {
		return err
	}
	if err := report.Write(dir, taskID, role, text); err != nil {
		return err
	}
	return a.endReportedHandRun(l, repo, taskID, role, text)
}

// firstLine is the text's first non-empty line, trimmed.
func firstLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

// seatLabelTimeout bounds the herdr work Set does to label the architect pane.
const seatLabelTimeout = 10 * time.Second

// Set stores a settings key in the repository's ledger. A seat key,
// seat.<name>.<field>, must name a built-in seat and a field a seat takes, and
// an actor it sets must be an actor the project defines. The watchdog setting
// must be one of on, dry-run or off. A key outside seat.* must be one of
// SettingKeys; every other key is refused (checkSettingKey). A
// non-empty architect.pane or manager.pane gets the seat label "architect" or
// "manager" when the pane belongs to the repository; the store stands and one
// line on stderr says why when it does not, except for a seat pane another
// repository shares with this one, which keeps its own label with no line.
// serves is stored with each entry resolved to its main worktree.
func (a *App) Set(repo, key, value string) error {
	if err := a.checkSet(repo, key, value); err != nil {
		return err
	}
	if key == servesKey {
		v, err := servesValue(value)
		if err != nil {
			return err
		}
		value = v
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()
	if err := l.SetSetting(key, value); err != nil {
		return err
	}
	label := map[string]string{architectPaneKey: "architect", managerPaneKey: "manager"}[key]
	if label == "" || value == "" {
		return nil
	}
	// Set has no context, so the label and the stack get their own short one.
	ctx, cancel := context.WithTimeout(context.Background(), seatLabelTimeout)
	defer cancel()
	hc := a.herdrClient(repo)
	if err := hc.Owns(ctx, value); err != nil {
		if hc.SharedHome(ctx, value, err) == "" {
			fmt.Fprintf(a.stderr(), "anjir2: %s pane not labelled: %v%s\n", label, err, refusalHint(ctx, err))
		}
		return nil
	}
	if err := hc.Rename(ctx, value, label); err != nil {
		fmt.Fprintf(a.stderr(), "anjir2: %s pane not labelled: %v\n", label, err)
	}
	// The architect belongs under the manager. Without a stored manager pane
	// there is nowhere to put it: the first anjir2 run stacks it.
	if key == architectPaneKey {
		a.stackArchitectPane(ctx, hc, l, value)
	}
	return nil
}

// checkSet is every check Set makes before it stores key: the key, the seat,
// the harness, the watchdog mode and the architect pane.
func (a *App) checkSet(repo, key, value string) error {
	if key == "" {
		return errors.New("settings key is empty")
	}
	if err := checkSettingKey(repo, key); err != nil {
		return err
	}
	if strings.HasPrefix(key, "seat.") {
		// settingsProject reads leniently; a write refuses under an unknown key
		// or a refused plan seat table, whose [roles] it would not see.
		var uk *config.UnknownKeyError
		var pl *config.PlanLaneError
		if _, err := config.Load(repo); errors.As(err, &uk) || errors.As(err, &pl) {
			return err
		}
		if err := checkSeatSetting(repo, key, value); err != nil {
			return err
		}
	}
	if key == testHostsKey {
		if err := checkTestHosts(value); err != nil {
			return err
		}
	}
	if err := a.checkHarnessValue(key, value); err != nil {
		return err
	}
	if key == watchdogSettingKey {
		switch value {
		case watchdog.ModeOn, watchdog.ModeDryRun, watchdog.ModeOff:
		default:
			return watchdog.InvalidModeError(value)
		}
	}
	if key == architectPaneKey || key == managerPaneKey {
		if value != "" && strings.IndexFunc(value, unicode.IsSpace) >= 0 {
			return fmt.Errorf("%s value %q contains whitespace; pane ids have no whitespace", key, value)
		}
	}
	return nil
}

// seatSettingFields are the fields a seat.<name>.<field> settings key takes.
var seatSettingFields = []string{"harness", "model", "effort", "actor", "claude-home"}

// settingsProject is the project the seat settings keys are checked against:
// the repository's, or with no readable project.toml, only the built-in seats.
// It is called many times per command, so it drops the unknown-key warnings.
func settingsProject(repo string) config.Project {
	p, _, err := config.LoadForRead(repo)
	if err != nil {
		return config.Project{}
	}
	return p
}

// checkSeatSetting refuses a seat.* settings key that names no seat, no field
// a seat takes, or no actor the project defines. An empty actor is allowed: it
// clears the setting.
func checkSeatSetting(repo, key, value string) error {
	parts := strings.Split(key, ".")
	if len(parts) == 4 {
		return checkTierModelKey(settingsProject(repo), key, parts)
	}
	if len(parts) != 3 || parts[1] == "" || parts[2] == "" {
		return fmt.Errorf("settings key %q is not seat.<name>.<field>", key)
	}
	name, field := parts[1], parts[2]
	seats := settingsProject(repo).SeatNames()
	if !slices.Contains(seats, name) {
		return fmt.Errorf("unknown seat %q in settings key %q: the seats are %s", name, key, strings.Join(seats, ", "))
	}
	// The plan phase runs on the spec seat's lane (config.Project.PlanLaneUnread).
	// Only the model of a manager or architect seat is read, by status and the
	// board, and that of the brief-writer seat by the brief round (briefAuthorKey).
	sp := settingsProject(repo)
	read := field == "model" && (slices.Contains(statusSeats(sp), name) || key == briefAuthorKey)
	if sp.PlanLaneUnread(name) && slices.Contains(config.LaneKeys, field) && !read {
		spec := sp.Role(config.RoleSpec)
		return fmt.Errorf("settings key %q is read by nothing: the plan phase runs on the lane of the spec seat %s, so set seat.%s.%s, or %s under [seats.%s] in .anjir2/project.toml, instead", key, spec, spec, field, field, spec)
	}
	if !slices.Contains(seatSettingFields, field) {
		return fmt.Errorf("unknown field %q for seat %q in settings key %q: a seat takes %s", field, name, key, strings.Join(seatSettingFields, ", "))
	}
	if field == "claude-home" && !seatWritesOrReviews(settingsProject(repo), name) {
		return fmt.Errorf("settings key %q: only a seat that writes or reviews has a claude-home, such as seat.%s.claude-home or seat.%s.claude-home", key, settingsProject(repo).Role(config.RoleWriter), settingsProject(repo).Role(config.RoleReviewer))
	}
	if field != "actor" || value == "" {
		return nil
	}
	p, err := config.Load(repo)
	if err != nil {
		return err
	}
	if _, ok := p.Actor(value); !ok {
		return fmt.Errorf("seat %q references unknown actor %q: the project defines %s", name, value, actorList(p))
	}
	return nil
}

// seatWritesOrReviews reports whether the named seat runs an agent as a writer
// or a reviewer. Those are the seats whose panes the flow starts with
// CLAUDE_CONFIG_DIR set, so only they take a claude-home.
func seatWritesOrReviews(p config.Project, name string) bool {
	s, ok := p.Seat(name)
	return ok && (s.Does == config.DoesWrite || s.Does == config.DoesReview)
}

// checkTierModelKey accepts seat.<writer seat>.model.<tier> with a tier a run
// has and refuses every other four-part seat key.
func checkTierModelKey(p config.Project, key string, parts []string) error {
	if !p.IsWriterSeat(parts[1]) || parts[2] != "model" || !slices.Contains([]string{flow.TierOneShot, flow.TierReviewed, flow.TierSpec}, parts[3]) {
		return fmt.Errorf("settings key %q is not seat.<name>.<field>; the only longer key is seat.<writer seat>.model.<tier> (for example seat.%s.model.%s) with tier one-shot, reviewed or spec", key, p.Role(config.RoleWriter), flow.TierReviewed)
	}
	return nil
}

// actorList names the project's actors for an error message.
func actorList(p config.Project) string {
	if len(p.Actors) == 0 {
		return "no actors"
	}
	names := make([]string, 0, len(p.Actors))
	for _, act := range p.Actors {
		names = append(names, act.Name)
	}
	return strings.Join(names, ", ")
}

// Get returns a settings key's value and whether it is set.
func (a *App) Get(repo, key string) (string, bool, error) {
	l, err := ledgerFor(repo)
	if err != nil {
		return "", false, err
	}
	defer l.Close()
	return l.Setting(key)
}

// Close closes a task with a reason. The task must be open, stopped or ready;
// a done task is not closed, but a running hand run of it is ended. A close
// removes the closed ticket's own worktree and branch without asking (GitHub
// #45 stage 2, D-2856(a)); a stopped task keeps them until it is closed.
func (a *App) Close(repo, taskID, reason string) error {
	return a.closeTask(repo, taskID, reason)
}
