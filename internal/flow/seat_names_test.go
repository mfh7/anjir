package flow

// The seat names and text rules of the built-in data, as the tests pin them.
// The code reads both from the project's data and holds none of its own.
const (
	seatWriter     = "code-writer"
	seatReviewer   = "code-reviewer"
	seatSpecWriter = "spec-writer"
	seatPlanWriter = "plan-writer"
)

// textRule and reviewTextRule are the writer's and the reviewer's text rule as
// the flow held them before the rules became data, pinned as literals.
const textRule = "when the skills humanizer and antislop-code are available to you, use humanizer on the prose you write (docs, comments that are sentences, commit and report text) and antislop-code on code comments; do not install, download or ask for a skill; they never change the task, the scope or the tests, and the project's own style rules win. Use antislop during for this session. This is the session's explicit mode choice: do not ask which antislop mode to use and do not wait."

const reviewTextRule = "when humanizer and antislop-code are available to you, check the diff against both: prose against humanizer, code comments against antislop-code. such findings are NON-blocking and marked (style) in the numbered list; do not install, download or ask for a skill; you stay read-only. Use antislop during for this session. This is the session's explicit mode choice: do not ask which antislop mode to use and do not wait; do not announce the mode, the VERDICT line stays first."

// ruled returns r with the four text rules filled, as the app fills them.
func ruled(r Request) Request {
	r.WriterTextRule, r.ReviewerTextRule = textRule, reviewTextRule
	r.SpecTextRule, r.PlanTextRule = textRule, textRule
	return r
}
