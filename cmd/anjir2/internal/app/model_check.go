package app

import (
	"context"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/mfh7/anjir/v2/internal/harness"
)

// modelListTimeout bounds one model list command: opencode took 10.7 s on a
// loaded machine (2026-11-27).
const modelListTimeout = 30 * time.Second

// maxClosest is the most names a not-in-list warning offers.
const maxClosest = 3

// maxListError is the most runes of a list error the warning keeps: opencode
// can fail with a stack trace of many lines.
const maxListError = 160

// maxListOutput is the most bytes of a model list command's stdout, and of its
// stderr, that are kept; the rest is read and dropped.
const maxListOutput = 1 << 20

// listWaitDelay bounds the wait for the output pipes after the list command
// exits or is killed at its deadline: a process it started may still hold
// them (exec.Cmd.WaitDelay).
const listWaitDelay = 2 * time.Second

// maxCompared bounds the closest-name search: the first maxCompared listed
// names are compared, names longer than maxNameRunes are skipped, and only the
// first maxNameRunes runes of the value count.
const (
	maxCompared  = 5000
	maxNameRunes = 200
)

// RunModelList runs a harness's model list command with stdin the null device
// and returns its stdout, at most maxListOutput bytes. ctx bounds the command;
// listWaitDelay bounds the wait after it. On a failure the error carries the
// exit status and the trimmed stderr.
func RunModelList(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = listWaitDelay
	var out, errOut capped
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(string(errOut)); msg != "" {
			return wholeLines(out), fmt.Errorf("%s: %w: %s", name, err, msg)
		}
		return wholeLines(out), fmt.Errorf("%s: %w", name, err)
	}
	return wholeLines(out), nil
}

// wholeLines is out with a last line that the size cap cut dropped: when out
// filled maxListOutput and does not end in a newline, the text after its last
// newline is part of a name and is never offered.
func wholeLines(out []byte) string {
	s := string(out)
	if len(out) < maxListOutput || strings.HasSuffix(s, "\n") {
		return s
	}
	return s[:strings.LastIndex(s, "\n")+1]
}

// capped keeps the first maxListOutput bytes written to it and drops the rest,
// so a command that writes without end cannot fill memory.
type capped []byte

func (c *capped) Write(p []byte) (int, error) {
	if room := maxListOutput - len(*c); room > 0 {
		*c = append(*c, p[:min(len(p), room)]...)
	}
	return len(p), nil
}

// ModelWarning checks the model that a seat.<seat>.model or
// seat.<seat>.model.<tier> key stores against the model list of the seat's
// harness, its seat.<seat>.harness setting. It returns "" when the key is no
// model key, the seat has no harness setting, the harness table does not load
// or lacks that harness, the harness cannot list its models, or the list knows
// the name. Otherwise it returns one line for the user: the name is not in the
// list, with the closest names, or the list could not be read. The value stays
// stored either way. run starts the list command; it is the caller's seam.
func (a *App) ModelWarning(ctx context.Context, repo, key, value string,
	run func(context.Context, string, ...string) (string, error)) string {
	seat, ok := ModelKeySeat(key)
	if value == "" || !ok {
		return ""
	}
	name, ok, err := a.Get(repo, "seat."+seat+".harness")
	if err != nil || !ok || name == "" {
		return ""
	}
	table, err := a.harnessTable()
	if err != nil {
		return ""
	}
	h, ok := table[name]
	if !ok || len(h.ListModelsArgs) == 0 {
		return ""
	}
	models, err := listModels(ctx, h, run)
	if err != nil {
		return fmt.Sprintf("could not read %s's model list (%s); %s is stored as typed",
			singleLine(name), singleLine(listError(err)), singleLine(value))
	}
	if knownModel(value, models, h.SuggestedModels) {
		return ""
	}
	closest := closestModels(value, models)
	for i, c := range closest {
		closest[i] = singleLine(c)
	}
	return fmt.Sprintf("%s is not in %s's model list; stored as typed (closest: %s)",
		singleLine(value), singleLine(name), strings.Join(closest, ", "))
}

// ModelKeySeat returns the seat of a seat model key, seat.<seat>.model or
// seat.<seat>.model.<tier> with a writer tier, and false for every other key,
// an empty seat or an unknown tier among them.
func ModelKeySeat(key string) (string, bool) {
	parts := strings.Split(key, ".")
	if len(parts) < 3 || len(parts) > 4 || parts[0] != "seat" || parts[1] == "" || parts[2] != "model" {
		return "", false
	}
	if len(parts) == 4 && !slices.Contains(writerTiers, parts[3]) {
		return "", false
	}
	return parts[1], true
}

// listModels runs h's model list command under modelListTimeout and parses
// its output.
func listModels(ctx context.Context, h harness.Harness,
	run func(context.Context, string, ...string) (string, error)) ([]harness.Model, error) {
	ctx, cancel := context.WithTimeout(ctx, modelListTimeout)
	defer cancel()
	out, err := run(ctx, h.Cmd, h.ListModelsArgs...)
	if err != nil {
		return nil, err
	}
	return harness.ParseModels(h.ListModelsFormat, out)
}

// ModelChoices is what `anjir2 set` offers for a seat model key given with no
// value.
type ModelChoices struct {
	// Harness is the seat's harness setting, "" when the seat has none.
	Harness string
	// Models are the names to pick from: the harness's own list (Listed), or
	// else its suggested names from the harness table.
	Models []harness.Model
	Listed bool
	// ListError is the one-line reason the list command failed, "" when it
	// did not fail or did not run; the suggested names then stand in.
	ListError string
}

// ModelChoices reads the models for a seat model key (ModelKeySeat): the list
// of the seat's harness when it can list them, else its suggested names. A
// seat with no harness setting returns an empty Harness, and a harness the
// table lacks returns no models. run starts the list command; it is the
// caller's seam. It writes nothing.
func (a *App) ModelChoices(ctx context.Context, repo, key string,
	run func(context.Context, string, ...string) (string, error)) (ModelChoices, error) {
	var c ModelChoices
	seat, ok := ModelKeySeat(key)
	if !ok {
		return c, fmt.Errorf("%s is not a seat model key", key)
	}
	name, ok, err := a.Get(repo, "seat."+seat+".harness")
	if err != nil || !ok || name == "" {
		return c, err
	}
	return a.ModelChoicesFor(ctx, name, run)
}

// ModelChoicesFor is ModelChoices for a harness name the caller already has,
// such as the one init's harness list just picked: the harness's own list, else
// its suggested names; a harness the table lacks has no models. It writes
// nothing.
func (a *App) ModelChoicesFor(ctx context.Context, name string,
	run func(context.Context, string, ...string) (string, error)) (ModelChoices, error) {
	c := ModelChoices{Harness: name}
	table, err := a.harnessTable()
	if err != nil {
		return c, err
	}
	h, ok := table[name]
	if !ok {
		return c, nil
	}
	if len(h.ListModelsArgs) > 0 {
		models, err := listModels(ctx, h, run)
		if err == nil {
			c.Models, c.Listed = models, true
			return c, nil
		}
		c.ListError = singleLine(listError(err))
	}
	for _, m := range h.SuggestedModels {
		c.Models = append(c.Models, harness.Model{Name: m})
	}
	return c, nil
}

// singleLine turns every control character of s, a newline or a tab among them,
// into a space, so the warning stays one line whatever the value or the list
// holds.
func singleLine(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

// listError is the first line of err, cut to maxListError runes (cutRunes,
// notify.go), so the warning stays one line.
func listError(err error) string {
	line, _, _ := strings.Cut(err.Error(), "\n")
	return cutRunes(strings.TrimSpace(line), maxListError)
}

// knownModel reports whether the harness takes value: a listed name, the part
// of a listed name after its provider, or a suggested name, with or without
// one trailing ":<suffix>" (pi's thinking level).
func knownModel(value string, models []harness.Model, suggested []string) bool {
	names := []string{value}
	if i := strings.LastIndex(value, ":"); i > 0 {
		names = append(names, value[:i])
	}
	for _, n := range names {
		if slices.Contains(suggested, n) {
			return true
		}
		for _, m := range models {
			_, bare, _ := strings.Cut(m.Name, "/")
			if n == m.Name || n == bare {
				return true
			}
		}
	}
	return false
}

// closestModels returns the listed names at the smallest edit distance from
// value, at most maxClosest, in list order, within the maxCompared and
// maxNameRunes bounds.
func closestModels(value string, models []harness.Model) []string {
	if r := []rune(value); len(r) > maxNameRunes {
		value = string(r[:maxNameRunes])
	}
	best := -1
	var out []string
	for i, m := range models {
		if i == maxCompared {
			break
		}
		if len([]rune(m.Name)) > maxNameRunes {
			continue
		}
		d := editDistance(value, m.Name)
		switch {
		case best < 0 || d < best:
			best, out = d, []string{m.Name}
		case d == best && len(out) < maxClosest:
			out = append(out, m.Name)
		}
	}
	return out
}

// editDistance is the Levenshtein distance of a and b, in runes.
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}
