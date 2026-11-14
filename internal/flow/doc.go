// Package flow runs one task through its tier's state machine: dispatching
// the worker in a herdr pane, confirming the agent started (one relaunch on
// a fresh pane when it did not, then the task stops as agent-not-started),
// waiting for the worker's report, running the project test command, and
// landing the work or stopping the task. It implements the one-shot tier and
// the reviewed tier (one read-only review by a different model, one fix, no
// second review); the spec tier is a later milestone. Git and herdr sit
// behind the Git and Herdr interfaces (see adapters.go), so tests run
// against fakes or real git temp repos without a live herdr. Every error
// after the task is created leaves through one finalization that escalates,
// stops the task, ends the run, closes a launched pane and keeps the
// worktree, preserving the original error.
package flow
