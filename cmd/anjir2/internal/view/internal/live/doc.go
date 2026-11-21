// Package live is the live loop of the board of anjir2: it draws the frames of
// a board.Snapshot, reloading it every second and at once on a key or a resize,
// until q, Esc or Ctrl-C. The model is in package board, the frames are drawn by
// package draw and the terminal input and size are in package term. It uses
// plain ANSI escape codes and the standard library.
package live
