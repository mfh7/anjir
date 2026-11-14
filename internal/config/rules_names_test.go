package config_test

// builtinWriteRule and builtinReviewRule are the text rules the flow held as Go
// constants before they became data, pinned as literals.
const (
	builtinWriteRule  = "when the skills humanizer and antislop-code are available to you, use humanizer on the prose you write (docs, comments that are sentences, commit and report text) and antislop-code on code comments; do not install, download or ask for a skill; they never change the task, the scope or the tests, and the project's own style rules win. Use antislop during for this session. This is the session's explicit mode choice: do not ask which antislop mode to use and do not wait."
	builtinReviewRule = "when humanizer and antislop-code are available to you, check the diff against both: prose against humanizer, code comments against antislop-code. such findings are NON-blocking and marked (style) in the numbered list; do not install, download or ask for a skill; you stay read-only. Use antislop during for this session. This is the session's explicit mode choice: do not ask which antislop mode to use and do not wait; do not announce the mode, the VERDICT line stays first."
)
