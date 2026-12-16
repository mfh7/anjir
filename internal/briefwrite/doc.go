// Package briefwrite owns one brief-writing call: parse the arguments, read
// and refuse the input, take the output lock, start the brief-writer seat in
// its own pane on the seat's lane, wait for its report bounded by the worker
// timeout, check the draft, move it to the output path, and close or stop the
// task. It imports no package of internal/flow, which keeps it out of the
// flow's files; its imports are config, ledger, gitx, harness, herdr, report
// and scratch, all level 1 or 2, so it sits at level 3.
package briefwrite
