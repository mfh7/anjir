// Package check holds the stateless checks of one brief-writing call: it
// parses the arguments, reads and refuses the input files, refuses an output
// path the move must not replace, and reads and refuses the seat's draft. It
// reads the filesystem only and creates, locks and removes nothing; the run
// flow in the parent package briefwrite calls it and writes the ledger, git
// and herdr. It imports the standard library only.
package check
