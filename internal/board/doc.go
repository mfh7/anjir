// Package board is the model of the terminal board of anjir2: it reads a
// repository's ledger into a Snapshot, grouped by what the work needs from the
// user, with the latest events of every task for the board's ledger line. It
// holds no drawing and no terminal input; those live in cmd/anjir2/internal/view
// and its draw package. It uses the ledger only and the standard library.
package board
