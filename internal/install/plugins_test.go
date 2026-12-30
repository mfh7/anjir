package install

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// fakeRun records every call and answers from a map keyed by the command line.
type fakeRun struct {
	calls []string
	envs  [][]string
	out   map[string]string
	fail  map[string]bool
}

func (f *fakeRun) run(_ context.Context, env []string, name string, args ...string) ([]byte, error) {
	k := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, k)
	f.envs = append(f.envs, env)
	if f.fail[k] {
		return []byte("boom\nsecond"), errors.New("exit status 1")
	}
	return []byte(f.out[k]), nil
}

func (f *fakeRun) deps(answers string, terminal bool, onPath ...string) PluginDeps {
	return PluginDeps{
		Run: f.run,
		LookPath: func(n string) (string, error) {
			for _, p := range onPath {
				if p == n {
					return "/bin/" + n, nil
				}
			}
			return "", errors.New("not found")
		},
		In:       strings.NewReader(answers),
		Terminal: terminal,
	}
}

func stepsFor(harnesses ...string) []Step {
	var s []Step
	for _, h := range harnesses {
		s = append(s, Step{Harness: h, Skill: "x", Path: "/p/" + h, Status: Written})
	}
	return s
}

const (
	hMarket   = "claude plugin marketplace add https://github.com/blader/humanizer.git"
	hInstall  = "claude plugin install humanizer@humanizer"
	aMarket   = "claude plugin marketplace add https://github.com/miqdadbadjuber/anti-slop.git"
	aInstall  = "claude plugin install antislop@anti-slop"
	claudeLs  = "claude plugin list --json"
	claudeMkt = "claude plugin marketplace list"
)

func offer1(t *testing.T, d Dirs, o Options, h []string, f *fakeRun, answers string, term bool, onPath ...string) string {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	var sb strings.Builder
	OfferPlugins(d, o, stepsFor(h...), f.deps(answers, term, onPath...), &sb)
	return sb.String()
}

func eq(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestClaudeYesInstallsBoth(t *testing.T) {
	f := &fakeRun{}
	d := Dirs{Home: "h", ClaudeDir: "/cfg"}
	out := offer1(t, d, Options{}, []string{"claude"}, f, "y\nYES\n", true, "claude")
	eq(t, f.calls, claudeLs, claudeMkt, hMarket, hInstall, claudeLs, claudeMkt, aMarket, aInstall)
	for _, e := range f.envs {
		if len(e) != 1 || e[0] != "CLAUDE_CONFIG_DIR=/cfg" {
			t.Errorf("env = %v", e)
		}
	}
	for _, w := range []string{
		"plugin: claude humanizer: install runs: CLAUDE_CONFIG_DIR=/cfg " + hMarket + " && CLAUDE_CONFIG_DIR=/cfg " + hInstall + "\n",
		"Add humanizer to claude (",
		"plugin: claude humanizer: installed", "plugin: claude antislop: installed"} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q in %q", w, out)
		}
	}
}

func TestNoClaudeDirMeansNoEnv(t *testing.T) {
	f := &fakeRun{}
	offer1(t, Dirs{Home: "h"}, Options{}, []string{"claude"}, f, "n\nn\n", true, "claude")
	eq(t, f.calls, claudeLs, claudeLs)
	if f.envs[0] != nil {
		t.Errorf("env = %v", f.envs[0])
	}
}

func TestNotInstalledAnswers(t *testing.T) {
	for _, tc := range []struct {
		name, in, reason string
		term             bool
	}{
		{"n", "n\nn\n", "answered no", true},
		{"empty", "\n\n", "no answer", true},
		{"eof", "", "no answer", true},
		{"maybe", "maybe\nmaybe\n", "answered no", true},
		{"notterm", "y\ny\n", "not a terminal", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeRun{}
			out := offer1(t, Dirs{Home: "h"}, Options{}, []string{"claude"}, f, tc.in, tc.term, "claude")
			eq(t, f.calls, claudeLs, claudeLs)
			want := "plugin: claude humanizer: not installed (" + tc.reason + "); to install run: " + hMarket + " && " + hInstall
			if !strings.Contains(out, want) {
				t.Errorf("missing %q in %q", want, out)
			}
			if tc.term != strings.Contains(out, "[y/N]") {
				t.Errorf("question presence wrong: %q", out)
			}
		})
	}
}

func TestDryRunAsksNothing(t *testing.T) {
	f := &fakeRun{}
	out := offer1(t, Dirs{Home: "h"}, Options{DryRun: true}, []string{"claude"}, f, "y\ny\n", true, "claude")
	eq(t, f.calls, claudeLs, claudeLs)
	if strings.Contains(out, "[y/N]") || !strings.Contains(out, "(dry-run); to install run: "+hMarket+" && "+hInstall) {
		t.Errorf("out = %q", out)
	}
}

func TestAlreadyInstalledAndFailingList(t *testing.T) {
	f := &fakeRun{out: map[string]string{claudeLs: `[{"id":"humanizer@humanizer"}]`}}
	out := offer1(t, Dirs{Home: "h"}, Options{}, []string{"claude"}, f, "n\n", true, "claude")
	if !strings.Contains(out, "plugin: claude humanizer: already installed: skipped") || strings.Count(out, "[y/N]") != 1 {
		t.Errorf("out = %q", out)
	}
	f = &fakeRun{fail: map[string]bool{claudeLs: true}}
	out = offer1(t, Dirs{Home: "h"}, Options{DryRun: true}, []string{"claude"}, f, "", true, "claude")
	if strings.Count(out, "not installed") != 2 {
		t.Errorf("out = %q", out)
	}
}

func TestMarketplaceAlreadyAdded(t *testing.T) {
	f := &fakeRun{out: map[string]string{claudeMkt: "❯ humanizer\n"}}
	out := offer1(t, Dirs{Home: "h"}, Options{}, []string{"claude"}, f, "y\nn\n", true, "claude")
	eq(t, f.calls, claudeLs, claudeMkt, hInstall, claudeLs)
	if !strings.Contains(out, "plugin: claude humanizer: installed (marketplace already added)") {
		t.Errorf("out = %q", out)
	}
	for _, f := range []*fakeRun{{fail: map[string]bool{claudeMkt: true}}, {}} {
		offer1(t, Dirs{Home: "h"}, Options{}, []string{"claude"}, f, "y\nn\n", true, "claude")
		eq(t, f.calls[:4], claudeLs, claudeMkt, hMarket, hInstall)
	}
}

func TestFirstCommandFailsStopsPlugin(t *testing.T) {
	f := &fakeRun{fail: map[string]bool{hMarket: true}}
	out := offer1(t, Dirs{Home: "h"}, Options{}, []string{"claude"}, f, "y\nn\n", true, "claude")
	eq(t, f.calls, claudeLs, claudeMkt, hMarket, claudeLs)
	if !strings.Contains(out, "plugin: claude humanizer: failed at "+hMarket+": exit status 1: boom") ||
		!strings.Contains(out, "Add antislop to claude (") {
		t.Errorf("out = %q", out)
	}
}

func TestCliNotOnPath(t *testing.T) {
	f := &fakeRun{}
	out := offer1(t, Dirs{Home: "h"}, Options{}, []string{"claude"}, f, "y\n", true)
	eq(t, f.calls)
	want := "plugin: claude: claude not found on PATH; to get antislop run: " + aMarket + " && " + aInstall
	if !strings.Contains(out, want) {
		t.Errorf("out = %q", out)
	}
}

func TestPi(t *testing.T) {
	const hu, an = "https://github.com/blader/humanizer", "https://github.com/miqdadbadjuber/anti-slop"
	f := &fakeRun{out: map[string]string{"pi list": "  " + hu + "\n"}}
	out := offer1(t, Dirs{Home: "h", ClaudeDir: "/cfg"}, Options{}, []string{"pi"}, f, "y\n", true, "pi")
	eq(t, f.calls, "pi list", "pi list", "pi install "+an)
	if f.envs[0] != nil || !strings.Contains(out, "humanizer: already installed") || !strings.Contains(out, "antislop: installed") {
		t.Errorf("out = %q env = %v", out, f.envs[0])
	}
	f = &fakeRun{fail: map[string]bool{"pi install " + hu: true}}
	out = offer1(t, Dirs{Home: "h"}, Options{}, []string{"pi"}, f, "y\nn\n", true, "pi")
	if !strings.Contains(out, "failed at pi install "+hu) || !strings.Contains(out, "antislop: not installed (answered no)") {
		t.Errorf("out = %q", out)
	}
	f = &fakeRun{}
	out = offer1(t, Dirs{Home: "h"}, Options{}, []string{"pi"}, f, "", true)
	if len(f.calls) != 0 || !strings.Contains(out, "pi not found on PATH; to get humanizer run: pi install "+hu) {
		t.Errorf("out = %q", out)
	}
}

func TestFiveQuestionsAndOpencodeOmpLines(t *testing.T) {
	f := &fakeRun{}
	out := offer1(t, Dirs{Home: "h"}, Options{}, []string{"claude", "codex", "pi", "opencode", "omp"}, f, "n\nn\nn\nn\nn\n", true, "claude", "codex", "pi")
	var q []string
	for _, l := range strings.Split(out, "\n") {
		if i := strings.Index(l, "Add "); i >= 0 {
			q = append(q, strings.Fields(l[i:])[1]+" "+strings.Fields(l[i:])[3])
		}
	}
	eq(t, q, "humanizer claude", "antislop claude", "antislop codex", "humanizer pi", "antislop pi")
	for _, n := range []string{"opencode", "omp"} {
		if strings.Count(out, "plugin: "+n+": no plugin installer known to anjir2; get humanizer from https://github.com/blader/humanizer and antislop from https://github.com/miqdadbadjuber/anti-slop") != 1 {
			t.Errorf("%s: out = %q", n, out)
		}
	}
	if strings.Contains(out, "plugin: codex: no plugin installer") {
		t.Errorf("old codex line: %q", out)
	}
}

const (
	cList   = "codex plugin list --json"
	cMkt    = "codex plugin marketplace list"
	cAdd    = "codex plugin marketplace add https://github.com/miqdadbadjuber/anti-slop.git"
	cPlugin = "codex plugin add antislop@anti-slop"
	cHuman  = "plugin: codex humanizer: no codex plugin upstream; see https://github.com/blader/humanizer"
)

func codex(t *testing.T, f *fakeRun, o Options, answers string, term bool, onPath ...string) string {
	t.Helper()
	return offer1(t, Dirs{Home: "h", ClaudeDir: "/cfg"}, o, []string{"codex"}, f, answers, term, onPath...)
}

func TestCodexYesInstalls(t *testing.T) {
	f := &fakeRun{}
	out := codex(t, f, Options{}, "y\n", true, "codex")
	eq(t, f.calls, cList, cMkt, cAdd, cPlugin)
	for _, e := range f.envs {
		if e != nil {
			t.Errorf("env = %v", e)
		}
	}
	for _, w := range []string{cHuman, "plugin: codex antislop: install runs: " + cAdd + " && " + cPlugin + "\n", "Add antislop to codex (", "plugin: codex antislop: installed"} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q in %q", w, out)
		}
	}
	if strings.Count(out, "[y/N]") != 1 || strings.Contains(out, "CLAUDE_CONFIG_DIR") {
		t.Errorf("out = %q", out)
	}
}

func TestCodexMarketplaceListedSkipsAdd(t *testing.T) {
	f := &fakeRun{out: map[string]string{cMkt: "anti-slop  /x\n"}}
	out := codex(t, f, Options{}, "y\n", true, "codex")
	eq(t, f.calls, cList, cMkt, cPlugin)
	if !strings.Contains(out, "installed (marketplace already added)") {
		t.Errorf("out = %q", out)
	}
}

func TestCodexAlreadyInstalled(t *testing.T) {
	f := &fakeRun{out: map[string]string{cList: `[{"id":"antislop@anti-slop"}]`}}
	out := codex(t, f, Options{}, "y\n", true, "codex")
	eq(t, f.calls, cList)
	if !strings.Contains(out, "plugin: codex antislop: already installed: skipped") || strings.Contains(out, "[y/N]") {
		t.Errorf("out = %q", out)
	}
}

// TestCodexAvailableListDoesNotSkip: the plain and --available lists show
// uninstalled plugins; only the --json call decides, so they never skip.
func TestCodexAvailableListDoesNotSkip(t *testing.T) {
	f := &fakeRun{out: map[string]string{
		"codex plugin list":             "antislop@anti-slop  available\n",
		"codex plugin list --available": "antislop@anti-slop\n",
		cList:                           `[{"id":"antislop@anti-slop-extra"}]`,
	}}
	out := codex(t, f, Options{}, "n\n", true, "codex")
	eq(t, f.calls, cList)
	if strings.Contains(out, "already installed") || strings.Count(out, "[y/N]") != 1 {
		t.Errorf("out = %q", out)
	}
}

func TestCodexNoInstallCases(t *testing.T) {
	for _, tc := range []struct {
		name, in, reason string
		term, dry        bool
	}{
		{"n", "n\n", "answered no", true, false},
		{"empty", "\n", "no answer", true, false},
		{"eof", "", "no answer", true, false},
		{"maybe", "maybe\n", "answered no", true, false},
		{"notterm", "y\n", "not a terminal", false, false},
		{"dry", "y\n", "dry-run", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeRun{}
			out := codex(t, f, Options{DryRun: tc.dry}, tc.in, tc.term, "codex")
			eq(t, f.calls, cList)
			want := "plugin: codex antislop: not installed (" + tc.reason + "); to install run: " + cAdd + " && " + cPlugin
			if !strings.Contains(out, want) {
				t.Errorf("missing %q in %q", want, out)
			}
			if (tc.term && !tc.dry) != strings.Contains(out, "[y/N]") {
				t.Errorf("question presence wrong: %q", out)
			}
		})
	}
}

func TestCodexFirstCommandFails(t *testing.T) {
	f := &fakeRun{fail: map[string]bool{cAdd: true}}
	out := codex(t, f, Options{}, "y\n", true, "codex")
	eq(t, f.calls, cList, cMkt, cAdd)
	if !strings.Contains(out, "plugin: codex antislop: failed at "+cAdd+": exit status 1: boom") {
		t.Errorf("out = %q", out)
	}
}

func TestCodexNotOnPath(t *testing.T) {
	f := &fakeRun{}
	out := codex(t, f, Options{}, "y\n", true)
	eq(t, f.calls)
	if !strings.Contains(out, "plugin: codex: codex not found on PATH; to get antislop run: "+cAdd+" && "+cPlugin) ||
		!strings.Contains(out, cHuman) || strings.Contains(out, "[y/N]") {
		t.Errorf("out = %q", out)
	}
}

func TestClaudePrefixSetAndUnset(t *testing.T) {
	const dir = "/a b/c'd"
	pre := "CLAUDE_CONFIG_DIR='/a b/c'\\''d' "
	f := &fakeRun{fail: map[string]bool{hMarket: true}}
	out := offer1(t, Dirs{Home: "h", ClaudeDir: dir}, Options{}, []string{"claude"}, f, "y\nn\n", true, "claude")
	for _, w := range []string{
		"plugin: claude humanizer: install runs: " + pre + hMarket + " && " + pre + hInstall + "\n",
		"Add humanizer to claude (",
		"failed at " + pre + hMarket + ":",
		"to install run: " + pre + aMarket + " && " + pre + aInstall,
	} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q in %q", w, out)
		}
	}
	if f.calls[2] != hMarket || f.envs[2][0] != "CLAUDE_CONFIG_DIR="+dir {
		t.Errorf("runner call changed: %q %v", f.calls[2], f.envs[2])
	}
	out = offer1(t, Dirs{Home: "h", ClaudeDir: dir}, Options{}, []string{"claude"}, &fakeRun{}, "", true)
	if !strings.Contains(out, "to get humanizer run: "+pre+hMarket+" && "+pre+hInstall) {
		t.Errorf("not-on-path out = %q", out)
	}
	out = offer1(t, Dirs{Home: "h", ClaudeDir: "/plain/dir-1_x.y"}, Options{DryRun: true}, []string{"claude"}, &fakeRun{}, "", true, "claude")
	if !strings.Contains(out, "run: CLAUDE_CONFIG_DIR=/plain/dir-1_x.y "+hMarket) {
		t.Errorf("plain out = %q", out)
	}
	out = offer1(t, Dirs{Home: "h"}, Options{DryRun: true}, []string{"claude"}, &fakeRun{}, "", true, "claude")
	if strings.Contains(out, "CLAUDE_CONFIG_DIR") {
		t.Errorf("unset out = %q", out)
	}
}

func TestDestAndNoPluginsDoNothing(t *testing.T) {
	for _, o := range []Options{{Dest: "/x"}, {NoPlugins: true}} {
		f := &fakeRun{}
		out := offer1(t, Dirs{Home: "h"}, o, []string{"claude", "codex", "pi"}, f, "y\n", true, "claude", "pi")
		if out != "" || len(f.calls) != 0 {
			t.Errorf("%+v: out %q calls %v", o, out, f.calls)
		}
	}
}

func TestHasToken(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	for tok, tc := range map[string]struct {
		text string
		want bool
	}{
		"humanizer":           {"humanizer@humanizer", false},
		"anti-slop":           {"❯ antislop@anti-slop\n anti-slop (x)", true},
		"humanizer@humanizer": {`"id": "humanizer@humanizer",`, true},
		"https://a/b":         {"https://a/b.git", false},
	} {
		if got := hasToken(tc.text, tok); got != tc.want {
			t.Errorf("hasToken(%q, %q) = %v", tc.text, tok, got)
		}
	}
}

// TestEOFAfterYesIsNoAnswer: "y" without a newline ends in EOF, which is no
// answer: nothing is installed.
func TestEOFAfterYesIsNoAnswer(t *testing.T) {
	for _, cli := range []string{"claude", "pi"} {
		f := &fakeRun{}
		out := offer1(t, Dirs{Home: "h"}, Options{}, []string{cli}, f, "y", true, cli)
		for _, c := range f.calls {
			if strings.Contains(c, "install") || strings.Contains(c, "marketplace") {
				t.Errorf("%s: ran %q after EOF", cli, c)
			}
		}
		if !strings.Contains(out, "not installed (no answer)") {
			t.Errorf("%s: out = %q", cli, out)
		}
	}
}

// TestPiAnswers: pi has the same answer, dry-run and list-failure cases as claude.
func TestPiAnswers(t *testing.T) {
	const hu = "https://github.com/blader/humanizer"
	for _, tc := range []struct {
		name, in, reason string
		term, dry        bool
	}{
		{"n", "n\nn\n", "answered no", true, false},
		{"empty", "\n\n", "no answer", true, false},
		{"eof", "", "no answer", true, false},
		{"partial", "y", "no answer", true, false},
		{"maybe", "maybe\nmaybe\n", "answered no", true, false},
		{"notterm", "y\ny\n", "not a terminal", false, false},
		{"dry", "y\ny\n", "dry-run", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeRun{}
			out := offer1(t, Dirs{Home: "h"}, Options{DryRun: tc.dry}, []string{"pi"}, f, tc.in, tc.term, "pi")
			for _, c := range f.calls {
				if c != "pi list" {
					t.Errorf("ran %q", c)
				}
			}
			want := "plugin: pi humanizer: not installed (" + tc.reason + "); to install run: pi install " + hu
			if !strings.Contains(out, want) {
				t.Errorf("missing %q in %q", want, out)
			}
			if (tc.term && !tc.dry) != strings.Contains(out, "[y/N]") {
				t.Errorf("question presence wrong: %q", out)
			}
		})
	}
	f := &fakeRun{fail: map[string]bool{"pi list": true}}
	out := offer1(t, Dirs{Home: "h"}, Options{DryRun: true}, []string{"pi"}, f, "", true, "pi")
	if strings.Count(out, "not installed") != 2 {
		t.Errorf("failing list: out = %q", out)
	}
}

// TestPluginOfferDetailLine: the commands a yes runs are printed on their own
// line before the question, behind the CLAUDE_CONFIG_DIR prefix when a claude
// target is set. The question itself names no command and no file.
func TestPluginOfferDetailLine(t *testing.T) {
	t.Run("claude with a target", func(t *testing.T) {
		const pre = "CLAUDE_CONFIG_DIR=/cfg "
		f := &fakeRun{}
		out := offer1(t, Dirs{Home: "h", ClaudeDir: "/cfg"}, Options{}, []string{"claude"}, f, "n\nn\n", true, "claude")
		detail := "plugin: claude humanizer: install runs: " + pre + hMarket + " && " + pre + hInstall + "\n"
		question := "Add humanizer to claude (a check that finds and rewrites text that sounds machine-written)? Yes: agents you run in claude can use it. No: claude works as before, without it. [y/N] "
		di, qi := strings.Index(out, detail), strings.Index(out, question)
		if di < 0 {
			t.Fatalf("output lacks the detail line %q:\n%s", detail, out)
		}
		if qi < 0 {
			t.Fatalf("output lacks the question %q:\n%s", question, out)
		}
		if di > qi {
			t.Errorf("the detail line does not come before the question:\n%s", out)
		}
	})
	t.Run("codex detail line has no prefix", func(t *testing.T) {
		f := &fakeRun{}
		out := codex(t, f, Options{}, "n\n", true, "codex")
		detail := "plugin: codex antislop: install runs: " + cAdd + " && " + cPlugin + "\n"
		question := "Add antislop to codex (rules that keep agent output free of generic AI habits)? Yes: agents you run in codex can use it. No: codex works as before, without it. [y/N] "
		di, qi := strings.Index(out, detail), strings.Index(out, question)
		if di < 0 {
			t.Fatalf("output lacks the detail line %q:\n%s", detail, out)
		}
		if qi < 0 {
			t.Fatalf("output lacks the question %q:\n%s", question, out)
		}
		if di > qi {
			t.Errorf("the detail line does not come before the question:\n%s", out)
		}
		if strings.Contains(out, "CLAUDE_CONFIG_DIR") {
			t.Errorf("codex printed the claude prefix:\n%s", out)
		}
	})
}
