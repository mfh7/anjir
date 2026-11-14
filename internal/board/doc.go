// Package board is the model of the terminal board of anjir2: it reads a
// repository's ledger into a Snapshot, grouped by what the work needs from the
// user, with the latest events of every task as a live feed. It holds no
// drawing and no terminal input; those live in board/view. It uses the ledger
// only and the standard library.
package board
