package permcheck

import "testing"

func TestWindowsWordRules(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		wantWin  string
		wantElse string
	}{
		{name: "rooted unix", input: "/c/Users/x/secret", wantWin: `a path starting with "/" or "\" is refused on Windows`},
		{name: "rooted backslash", input: `\etc\x`, wantWin: `a path starting with "/" or "\" is refused on Windows`},
		{name: "unc", input: "//server/share", wantWin: `a path starting with "/" or "\" is refused on Windows`},
		{name: "rooted neighbour", input: "c/Users/x"},
		{name: "rooted wildcard", input: "/...", wantWin: `a path starting with "/" or "\" is refused on Windows`},
		{name: "drive relative", input: "C:secret", wantWin: `a drive letter with no "/" or "\" after it is refused on Windows`},
		{name: "bare drive", input: "C:", wantWin: `a drive letter with no "/" or "\" after it is refused on Windows`},
		{name: "lower drive relative", input: "c:x", wantWin: `a drive letter with no "/" or "\" after it is refused on Windows`},
		{name: "absolute drive slash", input: "C:/x/y"},
		{name: "absolute drive backslash", input: `C:\x\y`},
		{name: "drive root", input: "C:/"},
		{name: "not a drive", input: "HEAD:dir/file"},
		{name: "digit colon", input: "1:x"},
		{name: "trailing dot part", input: "sub./x", wantWin: "a path part ends with a dot or a space, refused on Windows"},
		{name: "trailing space part", input: "x ", wantWin: "a path part ends with a dot or a space, refused on Windows"},
		{name: "trailing dot", input: "x.", wantWin: "a path part ends with a dot or a space, refused on Windows"},
		{name: "dot part", input: "."},
		{name: "wildcard relative", input: "./..."},
		{name: "wildcard drive", input: "C:/..."},
		{name: "wildcard sub", input: "sub/..."},
		{name: "drive with wildcard dots", input: "C:...", wantWin: `a drive letter with no "/" or "\" after it is refused on Windows`},
		{name: "git stream", input: ".git::$INDEX_ALLOCATION", wantWin: `a path part is ".git"`},
		{name: "git part slash", input: "sub/.git/config", wantWin: `a path part is ".git"`, wantElse: `a path part is ".git"`},
		{name: "git part backslash", input: `sub\.git\config`, wantWin: `a path part is ".git"`},
		{name: "dotdot backslash", input: `a\..\b`, wantWin: `a path part is ".."`},
		{name: "dotdot slash", input: "../x", wantWin: `a path part is ".."`, wantElse: `a path part is ".."`},
		{name: "uppercase git part", input: ".GIT/config", wantWin: `a path part is ".git"`, wantElse: `a path part is ".git"`},
		{name: "stream data", input: "ignored.txt::$DATA", wantWin: `a path part holds ":$", refused on Windows`},
		{name: "stream index", input: "..::$INDEX_ALLOCATION/x", wantWin: `a path part holds ":$", refused on Windows`},
		{name: "stream folder alias", input: "ignored:$I30:$INDEX_ALLOCATION/secret", wantWin: `a path part holds ":$", refused on Windows`},
		{name: "one letter colon", input: "a:b", wantWin: `a drive letter with no "/" or "\" after it is refused on Windows`},
		{name: "two letter colon neighbour", input: "ab:c"},
		{name: "git neighbour", input: "HEAD~1"},
		{name: "range neighbour", input: "main..HEAD"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := pathTextReason(tc.input, true); got != tc.wantWin {
				t.Errorf("pathTextReason(%q, true) = %q, want %q", tc.input, got, tc.wantWin)
			}
			if got := pathTextReason(tc.input, false); got != tc.wantElse {
				t.Errorf("pathTextReason(%q, false) = %q, want %q", tc.input, got, tc.wantElse)
			}
		})
	}
	for _, tc := range []struct {
		name     string
		input    string
		wantWin  string
		wantElse string
	}{
		{name: "option dotdot backslash", input: `-g=a\..\b`, wantWin: ".."},
		{name: "option git backslash", input: `-g=sub\.git\config`, wantWin: ".git"},
		{name: "git stream", input: ".git::$INDEX_ALLOCATION", wantWin: ".git"},
		{name: "dotdot slash", input: "../x", wantWin: "..", wantElse: ".."},
	} {
		t.Run("badPart "+tc.name, func(t *testing.T) {
			if got := badPart(tc.input, true); got != tc.wantWin {
				t.Errorf("badPart(%q, true) = %q, want %q", tc.input, got, tc.wantWin)
			}
			if got := badPart(tc.input, false); got != tc.wantElse {
				t.Errorf("badPart(%q, false) = %q, want %q", tc.input, got, tc.wantElse)
			}
		})
	}
}
