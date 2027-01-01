package herdr

import "testing"

func envLookup(env map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		v, ok := env[key]
		return v, ok
	}
}

func TestWindowsSocketPath(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{
			name: "xdg config home",
			env:  map[string]string{"XDG_CONFIG_HOME": `C:\Users\a\.config`},
			want: `C:\Users\a\.config\herdr\herdr.sock`,
		},
		{
			name: "appdata",
			env:  map[string]string{"APPDATA": `C:\Users\a\AppData\Roaming`},
			want: `C:\Users\a\AppData\Roaming\herdr\herdr.sock`,
		},
		{
			name: "userprofile",
			env:  map[string]string{"USERPROFILE": `C:\Users\a`},
			want: `C:\Users\a\AppData\Roaming\herdr\herdr.sock`,
		},
		{
			name: "xdg wins over appdata and userprofile",
			env: map[string]string{
				"XDG_CONFIG_HOME": `C:\xdg`,
				"APPDATA":         `C:\appdata`,
				"USERPROFILE":     `C:\profile`,
			},
			want: `C:\xdg\herdr\herdr.sock`,
		},
		{
			name: "appdata wins over userprofile",
			env: map[string]string{
				"APPDATA":     `C:\appdata`,
				"USERPROFILE": `C:\profile`,
			},
			want: `C:\appdata\herdr\herdr.sock`,
		},
		{
			name: "none set",
			env:  map[string]string{},
			want: `.config\herdr\herdr.sock`,
		},
		{
			name: "empty xdg is still set",
			env: map[string]string{
				"XDG_CONFIG_HOME": "",
				"APPDATA":         `C:\appdata`,
			},
			want: `herdr\herdr.sock`,
		},
		{
			name: "empty appdata is still set",
			env: map[string]string{
				"APPDATA":     "",
				"USERPROFILE": `C:\profile`,
			},
			want: `herdr\herdr.sock`,
		},
		{
			name: "empty userprofile is still set",
			env:  map[string]string{"USERPROFILE": ""},
			want: `AppData\Roaming\herdr\herdr.sock`,
		},
		{
			name: "trailing backslash",
			env:  map[string]string{"XDG_CONFIG_HOME": `C:\cfg\`},
			want: `C:\cfg\herdr\herdr.sock`,
		},
		{
			name: "trailing forward slash",
			env:  map[string]string{"XDG_CONFIG_HOME": `C:/cfg/`},
			want: `C:/cfg/herdr\herdr.sock`,
		},
		{
			name: "forward slashes kept",
			env:  map[string]string{"XDG_CONFIG_HOME": `C:/Users/a/.config`},
			want: `C:/Users/a/.config\herdr\herdr.sock`,
		},
		{
			name: "userprofile trailing backslash",
			env:  map[string]string{"USERPROFILE": `C:\Users\a\`},
			want: `C:\Users\a\AppData\Roaming\herdr\herdr.sock`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := windowsSocketPath(envLookup(tc.env)); got != tc.want {
				t.Fatalf("windowsSocketPath = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPipeName(t *testing.T) {
	cases := []struct {
		name string
		path string
		want string
	}{
		{"drive path gets the prefix", `C:\Users\a\herdr.sock`, `\\.\pipe\C:\Users\a\herdr.sock`},
		{"prefixed path is unchanged", `\\.\pipe\C:\Users\a\herdr.sock`, `\\.\pipe\C:\Users\a\herdr.sock`},
		{"relative path gets the prefix", `.config\herdr\herdr.sock`, `\\.\pipe\.config\herdr\herdr.sock`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := pipeName(tc.path); got != tc.want {
				t.Fatalf("pipeName(%q) = %q, want %q", tc.path, got, tc.want)
			}
		})
	}
}
