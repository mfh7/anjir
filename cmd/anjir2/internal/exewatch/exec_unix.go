//go:build unix

package exewatch

import "syscall"

// Exec replaces the process with the file at path; it does not return on success.
func Exec(path string, argv, env []string) error {
	return syscall.Exec(path, argv, env)
}
