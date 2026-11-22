package app

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// override is one lane flag a run was given: the flag's name and its value.
type override struct {
	flag, value string
}

// overrides lists the lane flags of req that carry a value, in a fixed order.
// It must be called on the request as the command line built it, before
// settings fill the empty lanes.
func overrides(req flow.Request) []override {
	all := []override{
		{"--harness", req.Harness},
		{"--model", req.Model},
		{"--effort", req.Effort},
		{"--reviewer-harness", req.Reviewer.Harness},
		{"--reviewer-model", req.Reviewer.Model},
		{"--reviewer-effort", req.Reviewer.Effort},
	}
	var given []override
	for _, o := range all {
		// Any non-empty value is an override, a blank one included: the lane
		// resolver treats it the same way, so the guard must not trim it away.
		if o.value != "" {
			given = append(given, o)
		}
	}
	return given
}

// ParseDecisionID reads "D-3", "d-3" or "3" as a decision id.
func ParseDecisionID(s string) (int64, error) {
	t := strings.TrimSpace(s)
	if len(t) > 2 && strings.EqualFold(t[:2], "D-") {
		t = t[2:]
	}
	n, err := strconv.ParseInt(t, 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("run: --decision %q is not a decision id (use D-n)", s)
	}
	return n, nil
}

// checkOverrideDecision refuses a run that carries lane overrides, or the
// --reviewer-over-cap waiver, unless the decision named by decision backs
// them: it exists, is answered, was decided by the user, the architect or a
// delegate, and its answer names every override value and the waiver. It
// returns the decision id to record, or 0 when the run has none of them.
func checkOverrideDecision(l *ledger.Ledger, req flow.Request, decision string) (int64, error) {
	given := overrides(req)
	if len(given) == 0 && req.ReviewerOverCap == "" {
		return 0, nil
	}
	if strings.TrimSpace(decision) == "" {
		names := make([]string, 0, len(given)+1)
		for _, o := range given {
			names = append(names, o.flag)
		}
		if req.ReviewerOverCap != "" {
			names = append(names, "--reviewer-over-cap")
		}
		return 0, fmt.Errorf("run: --model/--harness/--effort overrides need --decision D-n that names them (see: anjir2 decision add ... --by user); given: %s", strings.Join(names, ", "))
	}
	id, err := ParseDecisionID(decision)
	if err != nil {
		return 0, err
	}
	decisions, err := l.Decisions()
	if err != nil {
		return 0, err
	}
	var d *ledger.Decision
	for i := range decisions {
		if decisions[i].ID == id {
			d = &decisions[i]
		}
	}
	switch {
	case d == nil:
		return 0, fmt.Errorf("run: decision D-%d does not exist", id)
	case d.Open:
		return 0, fmt.Errorf("run: decision D-%d is not answered yet", id)
	case d.DecidedBy != "user" && d.DecidedBy != "architect" && d.DecidedBy != "delegate":
		return 0, fmt.Errorf("run: decision D-%d was answered by %s; overrides need an answer by the user, the architect or a delegate", id, d.DecidedBy)
	}
	for _, o := range given {
		if !containsToken(d.Answer, strings.TrimSpace(o.value)) {
			return 0, fmt.Errorf("run: decision D-%d does not name %s %s", id, o.flag, o.value)
		}
	}
	if req.ReviewerOverCap != "" && !namesOverCap(d.Answer) {
		return 0, fmt.Errorf("run: decision D-%d does not name the --reviewer-over-cap waiver", id)
	}
	return id, nil
}

// namesOverCap reports whether an answer names the over-cap waiver: it says
// "reviewer-over-cap" or "over cap".
func namesOverCap(answer string) bool {
	return containsToken(answer, "reviewer-over-cap") || containsToken(answer, "over cap")
}

// namedLane is the id of the lane a command line named with its reviewer
// flags, when the resolved lane keeps them. A quota fallback lane is not
// named, and neither is an effort-only flag: it names no provider.
func namedLane(flags, resolved flow.Lane) string {
	if flags.Harness == "" && flags.Model == "" {
		return ""
	}
	if flags.Harness != "" && flags.Harness != resolved.Harness {
		return ""
	}
	if flags.Model != "" && flags.Model != resolved.Model {
		return ""
	}
	return laneID(resolved)
}

// markNamedReviewer records the reviewer lane a run's command line named with
// its decision, when the resolved request kept the flags' harness and model.
// The brief lane is named when no reviewer lane is set, as a one-shot run with
// --decision has.
func markNamedReviewer(req *flow.Request, flags flow.Lane, decision int64) {
	if decision <= 0 {
		return
	}
	id := namedLane(flags, req.BriefReviewer)
	if req.Reviewer != (flow.Lane{}) {
		id = namedLane(flags, req.Reviewer)
	}
	if id == "" {
		return
	}
	req.ReviewerNamed = id
	req.ReviewerNamedBy = fmt.Sprintf("D-%d", decision)
}

// containsToken reports whether text contains value, ignoring case, as a whole
// token: the character before and after the match is not a letter or a digit
// (or the match is at the edge of text). Characters like '-', '.' and '/' in
// value belong to it; around it they are boundaries.
func containsToken(text, value string) bool {
	text, value = strings.ToLower(text), strings.ToLower(value)
	if value == "" {
		return false
	}
	for from := 0; ; {
		i := strings.Index(text[from:], value)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(value)
		if boundary(text[:start], true) && boundary(text[end:], false) {
			return true
		}
		from = start + 1
	}
}

// boundary reports whether the rune next to a match, the last one of before or
// the first one of after, is not a letter or digit.
func boundary(s string, before bool) bool {
	if s == "" {
		return true
	}
	runes := []rune(s)
	r := runes[0]
	if before {
		r = runes[len(runes)-1]
	}
	return !unicode.IsLetter(r) && !unicode.IsDigit(r)
}
