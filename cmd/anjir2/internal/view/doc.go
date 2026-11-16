// Package view is the terminal view of the board of anjir2: it draws a
// board.Snapshot as frames, handles the keys of the list and of the detail
// view, and runs the live loop that reloads the snapshot. The model is in
// package board and the terminal input and size are in package term. It uses
// plain ANSI escape codes and the standard library.
package view
