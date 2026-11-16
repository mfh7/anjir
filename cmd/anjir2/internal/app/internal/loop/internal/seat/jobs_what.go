package seat

import (
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/proc"
	"github.com/mfh7/anjir/v2/internal/seatbg"
)

// whatRunes bounds the job text stored in seat.<seat>.background-what.
const whatRunes = 60

// jobWhat is the short text of what a seat waits for: the command of the oldest
// job, newlines flattened, cut to whatRunes, and " (+N more)" when the seat has
// more jobs. An empty job list gives "". The command of a Bash-tool shell starts
// with the snapshot sourcing; only the eval'd command after it says what runs,
// so that part is kept when it is there.
func jobWhat(jobs []proc.Proc) string {
	if len(jobs) == 0 {
		return ""
	}
	oldest := jobs[0]
	for _, j := range jobs[1:] {
		if j.Elapsed > oldest.Elapsed {
			oldest = j
		}
	}
	text := truncateRunes(flatten(evalPart(oldest.Command)), whatRunes)
	if len(jobs) > 1 {
		text += fmt.Sprintf(" (+%d more)", len(jobs)-1)
	}
	return text
}

// evalPart returns the command a Bash-tool shell evals, without the quotes and
// the redirect that Claude Code adds, or the whole command when it has no eval.
func evalPart(command string) string {
	_, rest, ok := strings.Cut(command, " eval ")
	if !ok {
		return command
	}
	if i := strings.Index(rest, " < /dev/null"); i >= 0 {
		rest = rest[:i]
	}
	rest = strings.TrimSpace(rest)
	if len(rest) >= 2 && rest[0] == '\'' && rest[len(rest)-1] == '\'' {
		rest = rest[1 : len(rest)-1]
	}
	return rest
}

// flatten turns every run of white space, newlines included, into one space.
func flatten(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// recordBackground keeps seat.<seat>.background and seat.<seat>.background-what.
// A tick that sees a job writes the time it saw one (RFC3339, UTC) and the text
// of jobWhat. A tick that sees none writes the empty string to each setting
// that holds something; with both already empty or unset nothing is written. A
// failed read or write is a warning.
func (o *Seats) recordBackground(seat string, now time.Time, jobs []proc.Proc, warnings *[]string) {
	values := map[string]string{
		seatbg.Key(seat):     "",
		seatbg.WhatKey(seat): "",
	}
	if len(jobs) > 0 {
		values[seatbg.Key(seat)] = now.UTC().Format(time.RFC3339)
		values[seatbg.WhatKey(seat)] = jobWhat(jobs)
	}
	for _, key := range []string{seatbg.Key(seat), seatbg.WhatKey(seat)} {
		current, _, err := o.settings.Setting(key)
		if err != nil {
			o.warnOnce(warnings, fmt.Sprintf("seat %s background: %v", seat, err))
			return
		}
		want := values[key]
		if len(jobs) == 0 && current == "" {
			continue
		}
		if key == seatbg.WhatKey(seat) && want == current {
			continue
		}
		if err := o.settings.SetSetting(key, want); err != nil {
			o.warnOnce(warnings, fmt.Sprintf("seat %s background: %v", seat, err))
		}
	}
}
