package herdr

import "strings"

// pipePrefix is the Windows named pipe namespace.
const pipePrefix = `\\.\pipe\`

// windowsSocketPath is herdr's default socket path on Windows:
// <config dir>\herdr.sock, where the config dir is <base>\herdr and base is
// the first present of XDG_CONFIG_HOME, APPDATA and USERPROFILE with
// \AppData\Roaming added. With none present it is the relative
// .config\herdr\herdr.sock. The parts are joined as herdr joins them, so the
// pipe name built from the path matches herdr's text.
func windowsSocketPath(lookup func(string) (string, bool)) string {
	if base, ok := lookup("XDG_CONFIG_HOME"); ok {
		return joinWindowsPath(joinWindowsPath(base, "herdr"), "herdr.sock")
	}
	if base, ok := lookup("APPDATA"); ok {
		return joinWindowsPath(joinWindowsPath(base, "herdr"), "herdr.sock")
	}
	if profile, ok := lookup("USERPROFILE"); ok {
		base := joinWindowsPath(profile, `AppData\Roaming`)
		return joinWindowsPath(joinWindowsPath(base, "herdr"), "herdr.sock")
	}
	return `.config\herdr\herdr.sock`
}

// joinWindowsPath appends next to base with a backslash only when base is not
// empty and does not already end in a backslash or slash.
func joinWindowsPath(base, next string) string {
	if base == "" || strings.HasSuffix(base, `\`) || strings.HasSuffix(base, "/") {
		return base + next
	}
	return base + `\` + next
}

// pipeName is the named pipe name for a herdr socket path: the path under the
// pipe namespace, or the path unchanged when it already carries the prefix.
func pipeName(path string) string {
	if strings.HasPrefix(path, pipePrefix) {
		return path
	}
	return pipePrefix + path
}
