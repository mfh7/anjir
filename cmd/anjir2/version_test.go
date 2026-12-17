package main

import (
	"runtime/debug"
	"testing"
)

// buildSettings builds a Settings slice from key, value pairs.
func buildSettings(kv ...string) []debug.BuildSetting {
	out := make([]debug.BuildSetting, 0, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		out = append(out, debug.BuildSetting{Key: kv[i], Value: kv[i+1]})
	}
	return out
}

// TestResolveVersion: the resolution order is ldflags value, module version
// with the leading "v" trimmed, the 0.0.0-dev+<sha>[.dirty] fallback, then the
// default itself.
func TestResolveVersion(t *testing.T) {
	const fullRev = "eff7e91f72c76183fe4f77c0dfbb0cbcac4f02d7"
	tests := []struct {
		name string
		v    string
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{
			name: "ldflags version kept with vcs settings",
			v:    "9.8.7",
			info: &debug.BuildInfo{
				Main: debug.Module{Version: "v2.1.0"},
				Settings: buildSettings(
					"vcs.revision", fullRev,
					"vcs.modified", "true",
				),
			},
			ok:   true,
			want: "9.8.7",
		},
		{
			name: "ldflags version kept without build info",
			v:    "v1.2.3",
			info: nil,
			ok:   false,
			want: "v1.2.3",
		},
		{
			name: "module version",
			v:    "0.0.0-dev",
			info: &debug.BuildInfo{Main: debug.Module{Version: "v2.1.0"}},
			ok:   true,
			want: "2.1.0",
		},
		{
			name: "pseudo-version",
			v:    "0.0.0-dev",
			info: &debug.BuildInfo{Main: debug.Module{Version: "v2.0.1-0.20261217043009-eff7e91f72c7"}},
			ok:   true,
			want: "2.0.1-0.20261217043009-eff7e91f72c7",
		},
		{
			name: "pseudo-version dirty",
			v:    "0.0.0-dev",
			info: &debug.BuildInfo{Main: debug.Module{Version: "v2.0.1-0.20261217043009-eff7e91f72c7+dirty"}},
			ok:   true,
			want: "2.0.1-0.20261217043009-eff7e91f72c7+dirty",
		},
		{
			name: "exact tag dirty with full revision",
			v:    "0.0.0-dev",
			info: &debug.BuildInfo{
				Main: debug.Module{Version: "v2.0.0+dirty"},
				Settings: buildSettings(
					"vcs.revision", fullRev,
					"vcs.modified", "true",
				),
			},
			ok:   true,
			want: "2.0.0+dirty",
		},
		{
			name: "devel with full revision",
			v:    "0.0.0-dev",
			info: &debug.BuildInfo{
				Main: debug.Module{Version: "(devel)"},
				Settings: buildSettings(
					"vcs.revision", fullRev,
					"vcs.modified", "false",
				),
			},
			ok:   true,
			want: "0.0.0-dev+eff7e91f72c7",
		},
		{
			name: "devel with dirty vcs",
			v:    "0.0.0-dev",
			info: &debug.BuildInfo{
				Main: debug.Module{Version: "(devel)"},
				Settings: buildSettings(
					"vcs.revision", fullRev,
					"vcs.modified", "true",
				),
			},
			ok:   true,
			want: "0.0.0-dev+eff7e91f72c7.dirty",
		},
		{
			name: "short revision kept whole",
			v:    "0.0.0-dev",
			info: &debug.BuildInfo{
				Main:     debug.Module{Version: "(devel)"},
				Settings: buildSettings("vcs.revision", "abc123"),
			},
			ok:   true,
			want: "0.0.0-dev+abc123",
		},
		{
			name: "empty module version with revision",
			v:    "0.0.0-dev",
			info: &debug.BuildInfo{
				Main:     debug.Module{Version: ""},
				Settings: buildSettings("vcs.revision", fullRev),
			},
			ok:   true,
			want: "0.0.0-dev+eff7e91f72c7",
		},
		{
			name: "devel with no vcs settings",
			v:    "0.0.0-dev",
			info: &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}},
			ok:   true,
			want: "0.0.0-dev",
		},
		{
			name: "no build info",
			v:    "0.0.0-dev",
			info: nil,
			ok:   false,
			want: "0.0.0-dev",
		},
		{
			name: "ok with nil info",
			v:    "0.0.0-dev",
			info: nil,
			ok:   true,
			want: "0.0.0-dev",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveVersion(tc.v, tc.info, tc.ok); got != tc.want {
				t.Errorf("resolveVersion(%q, info, %v) = %q, want %q", tc.v, tc.ok, got, tc.want)
			}
		})
	}
}
