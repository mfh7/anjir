//go:build unix

package main

import (
	"os"
	"syscall"
)

// hideArgs re-executes `anjir2 run` with a scrubbed command line; see hideRunArgs.
func hideArgs(args []string) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	_ = hideRunArgs(args, exe, os.Environ(), syscall.Exec)
}
