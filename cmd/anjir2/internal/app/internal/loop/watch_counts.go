package loop

import (
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
)

// countEvents counts the watchdog action lines per pane. A line counts only
// for the pane it names, so two tasks and two panes never cross-count.
func countEvents(lines []string) map[string]watchdog.Counts {
	out := map[string]watchdog.Counts{}
	for _, line := range lines {
		for _, action := range []struct {
			prefix string
			add    func(*watchdog.Counts)
		}{
			{watchdog.EventRelaunch, func(c *watchdog.Counts) { c.Relaunches++ }},
			{watchdog.EventNudge, func(c *watchdog.Counts) { c.Nudges++ }},
			{watchdog.EventResume, func(c *watchdog.Counts) { c.Resumes++ }},
			{watchdog.EventSwitchModel, func(c *watchdog.Counts) { c.ModelSwitches++ }},
		} {
			pane, ok := eventPane(line, action.prefix)
			if !ok {
				continue
			}
			c := out[pane]
			action.add(&c)
			out[pane] = c
		}
	}
	return out
}

// countManagerNudges counts the manager nudge lines.
func countManagerNudges(lines []string) int {
	n := 0
	for _, line := range lines {
		if strings.HasPrefix(line, watchdog.EventManagerNudge) {
			n++
		}
	}
	return n
}

// eventPane returns the pane id an action line names: the prefix, then a
// separator, then the pane id.
func eventPane(line, prefix string) (string, bool) {
	if !strings.HasPrefix(line, prefix) {
		return "", false
	}
	rest := line[len(prefix):]
	if rest != "" {
		switch rest[0] {
		case ' ', ':', '\t':
		default:
			return "", false
		}
	}
	fields := strings.Fields(strings.TrimLeft(rest, " :\t"))
	if len(fields) == 0 {
		return "", false
	}
	return fields[0], true
}
