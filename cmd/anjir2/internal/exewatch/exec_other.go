//go:build !unix

package exewatch

// Exec reports that a process cannot be replaced in place here.
func Exec(string, []string, []string) error {
	return ErrNoReexec
}
