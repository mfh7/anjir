package dialog

import (
	"path"
	"runtime"
	"strings"
)

// reading holds the path rules of one operating system family. Path finding
// and worktree matching take it, so both readings are tested on every system.
type reading struct {
	windows bool
}

// systemReading is the reading picked from the running system.
var systemReading = readingForSystem(runtime.GOOS)

// readingForSystem returns the reading of one GOOS name: the Windows reading
// for "windows", the Unix one for everything else.
func readingForSystem(goos string) reading {
	return reading{windows: goos == "windows"}
}

// isAbs reports whether p is absolute under r.
func (r reading) isAbs(p string) bool {
	if r.windows {
		return isAbsWindows(p)
	}
	return path.IsAbs(p)
}

// clean returns p with its . and .. elements resolved under r.
func (r reading) clean(p string) string {
	if r.windows {
		return cleanWindows(p)
	}
	return path.Clean(p)
}

// equalPath reports whether a and b name the same path under r. On Windows
// only the case of a drive letter may differ.
func (r reading) equalPath(a, b string) bool {
	if r.windows {
		return equalWindows(a, b)
	}
	return a == b
}

// pathStartAt reports whether a path under r starts at text[i], after a left
// boundary. On Windows a leading "/" or "\" starts one too, as does an ASCII
// letter followed by ":" and a separator.
func (r reading) pathStartAt(text string, i int) bool {
	if i > 0 && !isPathStart(text[i-1]) {
		return false
	}
	if text[i] == '/' {
		return true
	}
	if !r.windows {
		return false
	}
	if text[i] == '\\' {
		return true
	}
	return isASCIILetter(text[i]) && i+2 < len(text) &&
		text[i+1] == ':' && isSep(text[i+2])
}

func isSep(b byte) bool {
	return b == '\\' || b == '/'
}

func isASCIILetter(b byte) bool {
	return 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z'
}

func lowerASCII(b byte) byte {
	if 'A' <= b && b <= 'Z' {
		return b + 'a' - 'A'
	}
	return b
}

// isAbsWindows reports whether p is an absolute Windows path: a drive letter,
// colon and separator, or a UNC path with a leading double separator.
func isAbsWindows(p string) bool {
	if len(p) >= 3 && isASCIILetter(p[0]) && p[1] == ':' && isSep(p[2]) {
		return true
	}
	return len(p) >= 2 && isSep(p[0]) && isSep(p[1])
}

// equalWindows reports whether a and b are the same Windows path, tolerating
// the case of the drive letter and nothing else.
func equalWindows(a, b string) bool {
	if a == b {
		return true
	}
	if len(a) < 2 || len(b) < 2 || a[1] != ':' || b[1] != ':' {
		return false
	}
	if !isASCIILetter(a[0]) || !isASCIILetter(b[0]) {
		return false
	}
	return lowerASCII(a[0]) == lowerASCII(b[0]) && a[1:] == b[1:]
}

// cleanWindows resolves . and .. elements and changes "/" to "\". A drive
// letter and a UNC prefix stay in place, so ".." never climbs above them and a
// double leading separator is not folded into one.
func cleanWindows(p string) string {
	p = strings.ReplaceAll(p, "/", `\`)
	if p == "" {
		return "."
	}
	vol := volumeWindows(p)
	rest := p[len(vol):]
	rooted := strings.HasPrefix(rest, `\`)
	if rooted {
		rest = rest[1:]
	}
	var out []string
	for _, part := range strings.Split(rest, `\`) {
		switch part {
		case "", ".":
		case "..":
			if len(out) > 0 && out[len(out)-1] != ".." {
				out = out[:len(out)-1]
			} else if vol == "" && !rooted {
				out = append(out, "..")
			}
		default:
			out = append(out, part)
		}
	}
	if vol == "" && !rooted {
		if len(out) == 0 {
			return "."
		}
		return strings.Join(out, `\`)
	}
	if vol != "" {
		prefix := vol
		if rooted || len(out) > 0 {
			prefix += `\`
		}
		return prefix + strings.Join(out, `\`)
	}
	return `\` + strings.Join(out, `\`)
}

// volumeWindows returns the volume prefix of a Windows path: a drive letter
// and colon, or the server and share of a UNC path.
func volumeWindows(p string) string {
	if len(p) >= 2 && p[1] == ':' {
		return p[:2]
	}
	if strings.HasPrefix(p, `\\`) {
		rest := p[2:]
		i := strings.IndexByte(rest, '\\')
		if i < 0 {
			return p
		}
		server := rest[:i]
		rest = rest[i+1:]
		j := strings.IndexByte(rest, '\\')
		if j < 0 {
			return p
		}
		return `\\` + server + `\` + rest[:j]
	}
	return ""
}
