package flow

import (
	"fmt"
	"strings"
)

// maxFailedNames is how many failing test names a land line lists before
// "+N more".
const maxFailedNames = 3

// failedTests names the failing tests in the output of a test command: the
// first word after each "--- FAIL: " line (Go's test runner) that is not a
// subtest, in order and without repeats; with no such line, the package of
// each "FAIL\t<package>" line. It returns nil when the output names neither, as
// for a test runner of another language.
func failedTests(out string) []string {
	var tests, pkgs []string
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "--- FAIL: "); ok {
			// A subtest's parent fails too and is listed on its own line.
			if f := strings.Fields(rest); len(f) > 0 && !strings.Contains(f[0], "/") && !seen[f[0]] {
				seen[f[0]] = true
				tests = append(tests, f[0])
			}
			continue
		}
		if rest, ok := strings.CutPrefix(line, "FAIL\t"); ok {
			if f := strings.Fields(rest); len(f) > 0 && !seen[f[0]] {
				seen[f[0]] = true
				pkgs = append(pkgs, f[0])
			}
		}
	}
	if len(tests) > 0 {
		return tests
	}
	return pkgs
}

// failedPart is "; failed: " and the first keep names, with ", +N more" for
// the rest; it is empty when keep is 0 or there are no names.
func failedPart(names []string, keep int) string {
	if keep <= 0 || len(names) == 0 {
		return ""
	}
	if keep >= len(names) {
		return "; failed: " + strings.Join(names, ", ")
	}
	return fmt.Sprintf("; failed: %s, +%d more", strings.Join(names[:keep], ", "), len(names)-keep)
}

// landFailLine is the test event line of a red merge test: the base and its
// head, the command, the failing tests and where the full output was kept.
// The saved path (absolute when the whole line fits with it, else
// inbox/<id>/<file>, else the file name) and a save-error note are never cut:
// they are what the reader acts on. Over maxGateLine runes the line gives up,
// in this order, the command (cut, then dropped), the failing names beyond the
// first, and the first name; a line that still does not fit keeps its path
// whole and runs over.
func landFailLine(base, head, cmd, out, saved, inbox string, saveErr error) string {
	lead := fmt.Sprintf("land: tests fail on the merge with %s %s", base, head)
	return landFailLineWithLead(lead, cmd, out, saved, inbox, saveErr)
}

// landLastRunFailLine is the test event line of a red last run on this
// computer: it starts with the base and its head instead of the moved-base
// start of landFailLine and keeps the same command, failing tests and saved
// output rules.
func landLastRunFailLine(base, head, cmd, out, saved, inbox string, saveErr error) string {
	lead := fmt.Sprintf("land: last run on this computer failed, %s %s", base, head)
	return landFailLineWithLead(lead, cmd, out, saved, inbox, saveErr)
}

// landFailLineWithLead builds the land test event line around its start and
// keeps the overflow order and length rules of landFailLine.
func landFailLineWithLead(lead, cmd, out, saved, inbox string, saveErr error) string {
	names := failedTests(out)
	whole := runeLen(lead) + runeLen(": "+cmd) + runeLen(failedPart(names, maxFailedNames)) + runeLen("; output: ")
	path := saved
	if whole+runeLen(saved) > maxGateLine {
		// gatePath with a room just under the absolute path skips it and
		// returns the inbox path, or the file name when that is not shorter.
		path = gatePath(saved, inbox, runeLen(saved)-1)
		if runeLen(lead)+runeLen("; output: ")+runeLen(path) > maxGateLine {
			path = gatePath(saved, inbox, 0)
		}
	}
	note := "; output: " + path
	if saveErr != nil {
		note = "; output not saved: " + saveErr.Error()
	}
	// The command, cut as far as needed, with every name.
	all := failedPart(names, maxFailedNames)
	c := []rune(cmd)
	if room := maxGateLine - runeLen(lead) - runeLen(": ") - runeLen(all) - runeLen(note); room > 0 {
		return lead + ": " + string(c[:min(room, len(c))]) + all + note
	}
	// No command: every name, then the first name, then none.
	for _, keep := range []int{maxFailedNames, 1} {
		if failed := failedPart(names, keep); runeLen(lead)+runeLen(failed)+runeLen(note) <= maxGateLine {
			return lead + failed + note
		}
	}
	return lead + note
}

func runeLen(s string) int { return len([]rune(s)) }
