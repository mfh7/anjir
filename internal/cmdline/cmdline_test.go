package cmdline

import (
	"reflect"
	"testing"
)

// wordsCase is one command line and the words each reading gives it. A Windows
// refusal gives no words and an error; the Unix reading never refuses.
type wordsCase struct {
	name    string
	line    string
	unix    []string
	windows []string
	refused bool
}

var wordsCases = []wordsCase{
	{
		name:    "quoted program with a space",
		line:    `"C:\Program Files\x\anjir2.exe" watchdog --repo "C:\repo dir"`,
		unix:    []string{`"C:\Program`, `Files\x\anjir2.exe"`, "watchdog", "--repo", `"C:\repo`, `dir"`},
		windows: []string{`C:\Program Files\x\anjir2.exe`, "watchdog", "--repo", `C:\repo dir`},
	},
	{
		name:    "plain command line",
		line:    `anjir2.exe watchdog --repo=C:\repo`,
		unix:    []string{"anjir2.exe", "watchdog", `--repo=C:\repo`},
		windows: []string{"anjir2.exe", "watchdog", `--repo=C:\repo`},
	},
	{
		name:    "quote inside a word",
		line:    `anjir2 --flag=a"b c"d`,
		unix:    []string{"anjir2", `--flag=a"b`, `c"d`},
		windows: []string{"anjir2", "--flag=ab cd"},
	},
	{
		name:    "closing quote then text",
		line:    `anjir2 "a"b`,
		unix:    []string{"anjir2", `"a"b`},
		windows: []string{"anjir2", "ab"},
	},
	{
		name:    "two backslashes before closing quote",
		line:    `anjir2 "C:\Program Files\\"`,
		unix:    []string{"anjir2", `"C:\Program`, `Files\\"`},
		windows: []string{"anjir2", `C:\Program Files\`},
	},
	{
		name:    "three backslashes before quote",
		line:    `anjir2 "a\\\"b"`,
		unix:    []string{"anjir2", `"a\\\"b"`},
		windows: []string{"anjir2", `a\"b`},
	},
	{
		name:    "backslashes not before quote",
		line:    `anjir2 a\\b`,
		unix:    []string{"anjir2", `a\\b`},
		windows: []string{"anjir2", `a\\b`},
	},
	{
		name:    "empty argument",
		line:    `anjir2 "" x`,
		unix:    []string{"anjir2", `""`, "x"},
		windows: []string{"anjir2", "", "x"},
	},
	{
		name:    "lone empty quotes",
		line:    `anjir2 ""`,
		unix:    []string{"anjir2", `""`},
		windows: []string{"anjir2", ""},
	},
	{
		name:    "tab separates",
		line:    "anjir2\twatchdog --repo /r",
		unix:    []string{"anjir2", "watchdog", "--repo", "/r"},
		windows: []string{"anjir2", "watchdog", "--repo", "/r"},
	},
	{
		name:    "unquoted program path with backslashes",
		line:    `C:\bin\anjir2.exe watchdog`,
		unix:    []string{`C:\bin\anjir2.exe`, "watchdog"},
		windows: []string{`C:\bin\anjir2.exe`, "watchdog"},
	},
	{
		name:    "unterminated quote",
		line:    `anjir2 "C:\repo dir`,
		unix:    []string{"anjir2", `"C:\repo`, "dir"},
		refused: true,
	},
	{
		name:    "unterminated first word quote",
		line:    `"C:\Program Files\x\anjir2.exe watchdog`,
		unix:    []string{`"C:\Program`, `Files\x\anjir2.exe`, "watchdog"},
		refused: true,
	},
	{
		name:    "closing quote followed at once by a quote",
		line:    `anjir2 "a""b"`,
		unix:    []string{"anjir2", `"a""b"`},
		refused: true,
	},
	{
		name:    "first word closing quote then text",
		line:    `"C:\Program Files\x\anjir2.exe"watchdog`,
		unix:    []string{`"C:\Program`, `Files\x\anjir2.exe"watchdog`},
		refused: true,
	},
	{
		name:    "first word closing quote then quote",
		line:    `"C:\x\anjir2.exe"" watchdog`,
		unix:    []string{`"C:\x\anjir2.exe""`, "watchdog"},
		refused: true,
	},
}

// TestCmdlineWords checks the words of both readings: the Unix reading splits
// with strings.Fields, and the Windows reading follows CommandLineToArgvW and
// refuses doubtful quoting.
func TestCmdlineWords(t *testing.T) {
	for _, tc := range wordsCases {
		t.Run(tc.name, func(t *testing.T) {
			gotUnix, err := Words(Unix, tc.line)
			if err != nil {
				t.Fatalf("Words(Unix, %q) error = %v, want none", tc.line, err)
			}
			if !reflect.DeepEqual(gotUnix, tc.unix) {
				t.Errorf("Words(Unix, %q) = %q, want %q", tc.line, gotUnix, tc.unix)
			}
			gotWin, err := Words(Windows, tc.line)
			if tc.refused {
				if err == nil {
					t.Errorf("Words(Windows, %q) = %q, nil; want a refusal", tc.line, gotWin)
				}
				if len(gotWin) != 0 {
					t.Errorf("Words(Windows, %q) gave %q with an error, want no words", tc.line, gotWin)
				}
				return
			}
			if err != nil {
				t.Fatalf("Words(Windows, %q) error = %v, want none", tc.line, err)
			}
			if !reflect.DeepEqual(gotWin, tc.windows) {
				t.Errorf("Words(Windows, %q) = %q, want %q", tc.line, gotWin, tc.windows)
			}
		})
	}
	if got, err := Words(Windows, "   "); err != nil || len(got) != 0 {
		t.Errorf("Words(Windows, blank) = %q, %v; want no words and no error", got, err)
	}
	if got, err := Words(Windows, ""); err != nil || len(got) != 0 {
		t.Errorf("Words(Windows, empty) = %q, %v; want no words and no error", got, err)
	}
}

// TestProgramName checks the program name of both readings: the Unix reading
// keeps the case and the .exe suffix, and the Windows reading takes the base
// after either slash, lowers it and removes one trailing .exe.
func TestProgramName(t *testing.T) {
	cases := []struct {
		name    string
		reading Reading
		path    string
		want    string
	}{
		{"windows backslash path .exe", Windows, `C:\Program Files\x\anjir2.exe`, "anjir2"},
		{"windows slash path .exe", Windows, `C:/Program Files/x/anjir2.exe`, "anjir2"},
		{"windows mixed paths .exe", Windows, `C:\Program Files/x\anjir2.exe`, "anjir2"},
		{"windows upper case", Windows, `C:\x\ANJIR2.EXE`, "anjir2"},
		{"windows mixed case", Windows, `C:\x\Anjir2.Exe`, "anjir2"},
		{"windows bare exe", Windows, `anjir2.exe`, "anjir2"},
		{"windows bare name", Windows, `anjir2`, "anjir2"},
		{"windows double exe", Windows, `C:\x\anjir2.exe.exe`, "anjir2.exe"},
		{"windows near name", Windows, `C:\x\anjir2-old.exe`, "anjir2-old"},
		{"windows contained name", Windows, `C:\x\notanjir2.exe`, "notanjir2"},
		{"windows claude exe", Windows, `C:\Users\u\claude.exe`, "claude"},
		{"windows last slash wins", Windows, `C:\dir.exe\anjir2`, "anjir2"},
		{"unix plain", Unix, `/usr/local/bin/anjir2`, "anjir2"},
		{"unix exe kept", Unix, `/usr/local/bin/anjir2.exe`, "anjir2.exe"},
		{"unix bare exe kept", Unix, `anjir2.exe`, "anjir2.exe"},
		{"unix case kept", Unix, `/usr/local/bin/Anjir2`, "Anjir2"},
		{"unix backslash is not a slash", Unix, `C:\x\anjir2`, `C:\x\anjir2`},
		{"unix double exe kept", Unix, `/x/anjir2.exe.exe`, "anjir2.exe.exe"},
		{"unix near name", Unix, `/x/anjir2-old`, "anjir2-old"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ProgramName(tc.reading, tc.path); got != tc.want {
				t.Errorf("ProgramName(%v, %q) = %q, want %q", tc.reading, tc.path, got, tc.want)
			}
		})
	}
}
