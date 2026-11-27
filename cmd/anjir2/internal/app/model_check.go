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
			return string(out), fmt.Errorf("%s: %w: %s", name, err, msg)
		}
		return string(out), fmt.Errorf("%s: %w", name, err)
	}
	return string(out), nil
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
	parts := strings.Split(key, ".")
	if value == "" || len(parts) < 3 || len(parts) > 4 || parts[0] != "seat" || parts[2] != "model" {
		return ""
	}
	name, ok, err := a.Get(repo, "seat."+parts[1]+".harness")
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
	ctx, cancel := context.WithTimeout(ctx, modelListTimeout)
	defer cancel()
	out, err := run(ctx, h.Cmd, h.ListModelsArgs...)
	var models []harness.Model
	if err == nil {
		models, err = harness.ParseModels(h.ListModelsFormat, out)
	}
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
