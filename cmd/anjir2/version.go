package main

import (
	"runtime/debug"
	"strings"
)

// defaultVersion is the literal main.version starts with. It stays a constant
// string so -X main.version=... can still replace it in a release build.
const defaultVersion = "0.0.0-dev"

// resolveVersion names the running binary in four steps:
//  1. v itself when it differs from defaultVersion, so an ldflags release
//     value wins unchanged;
//  2. v when there is no usable build info;
//  3. info.Main.Version with its leading "v" trimmed, unless it is empty or
//     "(devel)";
//  4. the local form 0.0.0-dev+<sha>[.dirty] from vcs.revision (cut to 12
//     bytes) and vcs.modified, or v when there is no revision.
func resolveVersion(v string, info *debug.BuildInfo, ok bool) string {
	if v != defaultVersion {
		return v
	}
	if !ok || info == nil {
		return v
	}
	if mv := info.Main.Version; mv != "" && mv != "(devel)" {
		return strings.TrimPrefix(mv, "v")
	}
	var rev string
	dirty := false
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if rev == "" {
		return v
	}
	if len(rev) > 12 {
		rev = rev[:12]
	}
	if dirty {
		return defaultVersion + "+" + rev + ".dirty"
	}
	return defaultVersion + "+" + rev
}
