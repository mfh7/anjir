package term

import (
	"os"
	"strconv"
)

// Size is the terminal size of f: the ioctl answer when f is a terminal, else
// COLUMNS and LINES, else 80 by 24.
func Size(f *os.File) (width, height int) {
	return sizeFrom(f, os.LookupEnv)
}

// IsTerminal reports whether f is a terminal: the kernel answers its size
// query (isatty). A character device that is no terminal, such as /dev/null,
// and a pipe are not; on Windows a console is a terminal.
func IsTerminal(f *os.File) bool {
	_, _, ok := winsize(f.Fd())
	return ok
}

// sizeFrom is Size with the environment passed in, so the fallbacks are tested.
func sizeFrom(f *os.File, env func(string) (string, bool)) (int, int) {
	if w, h, ok := winsize(f.Fd()); ok && w > 0 && h > 0 {
		return w, h
	}
	width, height := 80, 24
	if n, ok := envInt(env, "COLUMNS"); ok {
		width = n
	}
	if n, ok := envInt(env, "LINES"); ok {
		height = n
	}
	return width, height
}

func envInt(env func(string) (string, bool), key string) (int, bool) {
	v, ok := env(key)
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, false
	}
	return n, true
}

// ColorOn reports whether colors are on: NO_COLOR, when set to a non-empty
// value, turns them off.
func ColorOn(env func(string) (string, bool)) bool {
	v, set := env("NO_COLOR")
	return !(set && v != "")
}
