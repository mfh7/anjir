// Package view is the terminal view of the board of anjir2: it draws a
// board.Snapshot as one frame (Once), and forwards the live loop that reloads
// the snapshot, with its keys and its detail view, to package
// view/internal/live. The model is in package board and the terminal input and
// size are in package term. It uses plain ANSI escape codes and the standard
// library.
package view
