package reap

import (
	"runtime"
	"strings"
	"testing"
)

func absPath(p string) string {
	if runtime.GOOS == "windows" {
		return "C:" + p
	}
	return p
}

// TestWindowsNames pins the Windows path rules on every system.
func TestWindowsNames(t *testing.T) {
	const temp = `C:\Users\X\AppData\Local\Temp`
	const mark = `C:\Users\X\AppData\Local\Temp\anjir2-k\T-2`
	rules := pathRules{windows: true, temp: temp}
	matches := []string{mark, `C:/Users/X/AppData/Local/Temp/anjir2-k/T-2`, `c:\users\x\appdata\local\temp\ANJIR2-K\t-2`,
		`/c/Users/X/AppData/Local/Temp/anjir2-k/T-2`, `/tmp/anjir2-k/T-2`, `"` + mark + `"`, `'` + mark + `'`,
		`tool --dir=` + mark, mark + `;/bin`, `/bin;` + mark, `/c/Users/X/AppData/Local/Temp/anjir2-k/T-2;D:\other`,
		`cat /tmp/anjir2-k/T-2; echo done`, mark + `\child.js`, `tool:` + mark, `tool -o:` + mark}
	for _, c := range matches {
		if !rules.namesAny(c, []string{mark}) {
			t.Errorf("namesAny(%q) = false, want true", c)
		}
	}
	misses := []string{`C:\Users\X\AppData\Local\Temp\anjir2-k\T-22`, `C:\Users\X\AppData\Local\Temp\anjir2-k\T-2.log`,
		`C:\Users\X\AppData\Local\Temp\other\anjir2-k\T-2`, `C:\backup\C:\Users\X\AppData\Local\Temp\anjir2-k\T-2`,
		`D:\Users\X\AppData\Local\Temp\anjir2-k\T-2`, `D:\tmp\anjir2-k\T-2`, `D:\c\Users\X\AppData\Local\Temp\anjir2-k\T-2`,
		`file:///D:/tmp/anjir2-k/T-2`, `\\?\D:\tmp\anjir2-k\T-2`}
	for _, c := range misses {
		if rules.namesAny(c, []string{mark}) {
			t.Errorf("namesAny(%q) = true, want false", c)
		}
	}
	bad := []string{`C:\`, `C:/`, `C:`, temp, temp + `\`, ``, `Users\X\AppData\Local\Temp\anjir2-k\T-2`, `\Users\X\AppData\Local\Temp\anjir2-k\T-2`, `\\server\share`}
	probes := []string{`C:\`, temp, `/c/Users/X/AppData/Local/Temp`, `/tmp`, `/tmp/anjir2-k/T-2`, `\Users\X\AppData\Local\Temp\anjir2-k\T-2`, `\\server\share`}
	for _, m := range bad {
		for _, p := range append([]string{m}, probes...) {
			if rules.namesAny(p, []string{m}) || rules.atOrBelowAny(p, []string{m}) {
				t.Errorf("broad mark %q matched %q", m, p)
			}
		}
	}
	below := map[string]bool{mark: true, strings.ToUpper(mark): true, `C:/Users/X/AppData/Local/Temp/anjir2-k/T-2`: true, `/c/Users/X/AppData/Local/Temp/anjir2-k/T-2`: true, `/tmp/anjir2-k/T-2`: true, mark + `\app`: true, `/c/Users/X/AppData/Local/Temp/anjir2-k/T-2/app`: true, `/tmp/anjir2-k/T-2/node_modules`: true,
		`C:\Users\X\AppData\Local\Temp\anjir2-k\T-22`: false, `C:\Users\X\AppData\Local\Temp\other\anjir2-k\T-2`: false, `D:\Users\X\AppData\Local\Temp\anjir2-k\T-2`: false, `D:\tmp\anjir2-k\T-2`: false}
	for cwd, want := range below {
		if got := rules.atOrBelowAny(cwd, []string{mark}); got != want {
			t.Errorf("atOrBelowAny(%q) = %v, want %v", cwd, got, want)
		}
	}
	const unc = `\\server\share\anjir2-k\T-2`
	if !rules.namesAny(`node `+unc, []string{unc}) || rules.namesAny(`node /c/server/share/anjir2-k/T-2`, []string{unc}) {
		t.Error("a UNC mark must match itself and have no extra forms")
	}
}

// TestUnixNamesKeepCase: the Unix rules match a mark, not its upper-case form.
func TestUnixNamesKeepCase(t *testing.T) {
	const mark = `/scratch/anjir2-k/T-2`
	up := strings.ToUpper(mark)
	var unix pathRules
	if !unix.namesAny("bash "+mark+"/lane.sh", []string{mark}) || unix.namesAny("bash "+up+"/lane.sh", []string{mark}) {
		t.Error("Unix namesAny must match the mark and not its upper-case form")
	}
	if !unix.atOrBelowAny(mark+"/sub", []string{mark}) || unix.atOrBelowAny(up+"/sub", []string{mark}) {
		t.Error("Unix atOrBelowAny must match the mark and not its upper-case form")
	}
}
