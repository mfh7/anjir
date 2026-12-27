package flow

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
)

// requiredTestName is a top-level Go test name; a subtest path is refused
// because -run splits on "/".
var requiredTestName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// maxRequiredTests bounds how many names one ticket may require.
const maxRequiredTests = 30

// requiredCheck is the project's [required_tests] section plus the ticket's
// names; an empty cmd or no names turns the check off.
type requiredCheck struct {
	cmd, pass string
	names     []string
}

// enabled reports whether a run must check required tests.
func (rc requiredCheck) enabled() bool { return rc.cmd != "" && len(rc.names) > 0 }

// ParseRequiredTests reads the --require-tests flag: comma-separated
// top-level test names, at most maxRequiredTests, with no duplicate.
func ParseRequiredTests(s string) ([]string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	parts := strings.Split(s, ",")
	names := make([]string, 0, len(parts))
	for _, part := range parts {
		name := strings.TrimSpace(part)
		if name == "" {
			return nil, errors.New("required test name is empty")
		}
		names = append(names, name)
	}
	if err := ValidateRequiredTests(names); err != nil {
		return nil, err
	}
	return names, nil
}

// ValidateRequiredTests rejects a non-top-level name, a duplicate, and more
// than maxRequiredTests names.
func ValidateRequiredTests(names []string) error {
	if len(names) > maxRequiredTests {
		return fmt.Errorf("at most %d required tests, got %d", maxRequiredTests, len(names))
	}
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		if !requiredTestName.MatchString(name) {
			return fmt.Errorf("required test %q is not a top-level test name (letters, digits and _ only; a subtest path is refused)", name)
		}
		if seen[name] {
			return fmt.Errorf("required test %q is named twice", name)
		}
		seen[name] = true
	}
	return nil
}

// requiredTestsHint says what the missing section holds. The example is Go's;
// anjir2 knows no other test runner's flags, so the project fills in its own.
const requiredTestsHint = `add cmd, which runs only the tests {names} (joined with |), and pass, the text its output has for one passed {name}; for Go: cmd = "go test ./... -count=1 -v -run '^({names})$'" and pass = "--- PASS: {name} "`

// CheckRequiredTestsSection refuses required names when the project has no
// [required_tests] section.
func CheckRequiredTestsSection(p config.Project, names []string) error {
	if len(names) > 0 && p.RequiredTests.Cmd == "" {
		return errors.New("required tests need a [required_tests] section in .anjir2/project.toml: " + requiredTestsHint)
	}
	return nil
}

// requiredLine is the task event line that records the required names.
func requiredLine(names []string) string {
	return "required tests: " + strings.Join(names, ", ")
}

// noteStart records the tier line, then the required names when given, then
// the stopped task the run replaces when given, then the launch-lane lines in
// pick order.
func noteStart(note func(kind, line string) error, r Request) error {
	if err := note("tier", r.tierLine()); err != nil {
		return err
	}
	if len(r.RequiredTests) > 0 {
		if err := note("required", requiredLine(r.RequiredTests)); err != nil {
			return err
		}
	}
	if r.Supersedes != "" {
		if err := note("supersedes", r.Supersedes); err != nil {
			return err
		}
	}
	for _, line := range r.LaunchLanes {
		if err := note("dispatch", line); err != nil {
			return err
		}
	}
	return nil
}

// validateRulesAndRequired checks the text rules and the required tests.
func validateRulesAndRequired(p config.Project, r Request) error {
	if err := ValidateRequiredTests(r.RequiredTests); err != nil {
		return err
	}
	if err := CheckRequiredTestsSection(p, r.RequiredTests); err != nil {
		return err
	}
	return validateRules(r)
}

// requiredTestsError is the gate failure that names the tests that did not
// pass, in the order the ticket gave them.
type requiredTestsError struct{ missing []string }

func (e requiredTestsError) Error() string {
	return "required tests missing, skipped or failing: " + strings.Join(e.missing, ", ")
}

// requiredErr is the failure of the required-tests gate.
func requiredErr(missing []string) error { return requiredTestsError{missing} }

// requiredGateResult is what the required-tests check adds to a gate.
type requiredGateResult struct {
	out string
	err error
	cmd string
}

// requiredGate runs the required-tests command and folds its result into out.
func (d Deps) requiredGate(ctx context.Context, dir string, rc requiredCheck, out string) requiredGateResult {
	reqOut, missing, reqErr := d.checkRequired(ctx, dir, rc)
	if reqOut != "" {
		out = strings.TrimRight(out, "\n") + "\n" + reqOut
	}
	switch {
	case len(missing) > 0:
		err := requiredErr(missing)
		// The fix prompt carries the output tail, so the line goes there too.
		out = strings.TrimRight(out, "\n") + "\n" + err.Error() + "\n"
		return requiredGateResult{out: out, err: err, cmd: rc.cmd}
	case reqErr != nil:
		return requiredGateResult{out: out, err: reqErr, cmd: rc.cmd}
	}
	return requiredGateResult{out: out}
}

// checkRequired runs the required-tests command and reports the names whose
// pass line is missing; a non-nil error is the command's own failure.
func (d Deps) checkRequired(ctx context.Context, dir string, rc requiredCheck) (string, []string, error) {
	cmd := strings.ReplaceAll(rc.cmd, "{names}", strings.Join(rc.names, "|"))
	out, err := d.runTests(ctx, dir, cmd)
	return out, missingRequired(out, rc.pass, rc.names), err
}

// missingRequired returns the names without a matching pass line, in order.
func missingRequired(out, pass string, names []string) []string {
	var missing []string
	for _, name := range names {
		pattern := strings.ReplaceAll(pass, "{name}", name)
		found := false
		for _, line := range strings.Split(out, "\n") {
			if strings.Contains(line, pattern) {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, name)
		}
	}
	return missing
}

// gateFailLineFor keeps the required-tests names whole in the event line.
func gateFailLineFor(g gate, saved, inbox string, saveErr error) string {
	var reqErr requiredTestsError
	if errors.As(g.testErr, &reqErr) {
		return gateFailLineReserve(g.cmd, g.testErr, saved, inbox, saveErr, len([]rune(g.testErr.Error())))
	}
	return gateFailLine(g.cmd, g.testErr, saved, inbox, saveErr)
}

// gateFailLineReserve is gateFailLine with room kept for the error text; the
// command is cut first.
func gateFailLineReserve(testCmd string, testErr error, saved, inbox string, saveErr error, reserve int) string {
	const prefix = "fail: "
	const sep = ": "
	note := " (output: " + gatePath(saved, inbox, maxGateLine-len([]rune(prefix))-len([]rune(sep))-len([]rune(" (output: )"))-1-reserve) + ")"
	if saveErr != nil {
		note = " (output not saved: " + saveErr.Error() + ")"
	}
	budget := maxGateLine - len([]rune(prefix)) - len([]rune(note)) - len([]rune(sep))
	if budget < 0 {
		// Only a long "not saved" reason can get here: cut it, keeping its
		// opening and its closing paren.
		keep := maxGateLine - len([]rune(prefix)) - 1
		if keep < 0 {
			keep = 0
		}
		if len([]rune(note)) > keep {
			note = string([]rune(note)[:keep]) + ")"
		}
		budget = 0
	}
	// The test runner wraps its error with the command, which the line already
	// names: keep the cause, not the repetition.
	text := testErr.Error()
	if rest, ok := strings.CutPrefix(text, fmt.Sprintf("test command %q: ", testCmd)); ok {
		text = rest
	}
	msg := []rune(text)
	if len(msg) > budget {
		msg = msg[:budget]
	}
	budget -= len(msg)
	cmd := []rune(testCmd)
	if len(cmd) > budget {
		cmd = cmd[:budget]
	}
	if len(cmd) == 0 {
		return prefix + string(msg) + note
	}
	return prefix + string(cmd) + ": " + string(msg) + note
}
