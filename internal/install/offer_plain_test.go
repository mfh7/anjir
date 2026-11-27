package install

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// offerQuestion is one install question with its name and the text the user
// reads on the question line.
type offerQuestion struct {
	name     string
	question string
	clearOK  bool // the hook question may name /clear; no other question may
}

// questionOf returns the question that ends in the "[y/N] " prompt: a laid-out
// offer from its "anjir2 can " title line, else the one line of the prompt.
func questionOf(t *testing.T, out string) string {
	t.Helper()
	const prompt = "[y/N] "
	i := strings.Index(out, prompt)
	if i < 0 {
		t.Fatalf("no question in:\n%s", out)
	}
	start := strings.LastIndex(out[:i], "\n") + 1
	if j := strings.LastIndex(out[:i], "\nanjir2 can "); j >= 0 {
		start = j + 1
	} else if strings.HasPrefix(out, "anjir2 can ") {
		start = 0
	}
	return out[start : i+len(prompt)]
}

// offerQuestions drives every install question through its own fake, with a
// terminal and the answer "n", and returns the question text of each one.
func offerQuestions(t *testing.T) []offerQuestion {
	t.Helper()
	var qs []offerQuestion

	home, _ := hookProfile(t)
	qs = append(qs, offerQuestion{"hook add both", questionOf(t, offerHook(t, home, "/opt/anjir2", "n\n", true, false)), true})

	// A profile that already has the SessionStart and UserPromptSubmit hooks
	// is asked the guard question only, and that one names no /clear.
	home, profile := hookProfile(t)
	if err := os.WriteFile(filepath.Join(profile, "settings.json"), []byte(hookSettingsWith("SessionStart", "UserPromptSubmit")), 0o644); err != nil {
		t.Fatal(err)
	}
	qs = append(qs, offerQuestion{"hook add guard", questionOf(t, offerHook(t, home, "/opt/anjir2", "n\n", true, false)), false})

	// A profile that already has the SessionStart and PreToolUse hooks is
	// asked the language question only.
	home, profile = hookProfile(t)
	if err := os.WriteFile(filepath.Join(profile, "settings.json"), []byte(hookSettingsWith("SessionStart", "PreToolUse")), 0o644); err != nil {
		t.Fatal(err)
	}
	qs = append(qs, offerQuestion{"hook add language", questionOf(t, offerHook(t, home, "/opt/anjir2", "n\n", true, false)), false})

	home = piHome(t)
	qs = append(qs, offerQuestion{"receiver add", questionOf(t, offerReceiver(t, home, "n\n", true, false)), false})

	home = piHome(t)
	ext := piExt(home)
	if err := os.MkdirAll(filepath.Dir(ext), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ext, []byte("an older receiver"), 0o600); err != nil {
		t.Fatal(err)
	}
	qs = append(qs, offerQuestion{"receiver replace", questionOf(t, offerReceiver(t, home, "n\n", true, false)), false})

	for _, h := range harnessOffers {
		var env []string
		prefix := ""
		if h.harness == "claude" {
			env = []string{"CLAUDE_CONFIG_DIR=/cfg"}
			prefix = "CLAUDE_CONFIG_DIR=/cfg "
		}
		for _, of := range h.offers {
			f := &fakeRun{}
			var out strings.Builder
			in := bufio.NewReader(strings.NewReader("n\n"))
			offerOne(&out, in, f.deps("n\n", true), false, env, prefix, h.list, of)
			qs = append(qs, offerQuestion{"plugin " + h.harness + " " + of.plugin, questionOf(t, out.String()), false})
		}
	}
	return qs
}

// TestOfferQuestionsArePlain: every install question says in everyday words
// what yes and what no change for the user. Hook, file, socket, event and
// command detail belongs on the detail line above it.
func TestOfferQuestionsArePlain(t *testing.T) {
	questions := offerQuestions(t)
	if len(questions) < 4 {
		t.Fatalf("%d questions driven, want the hook, both receiver and every plugin offer", len(questions))
	}
	for _, q := range questions {
		t.Run(q.name, func(t *testing.T) {
			for _, want := range []string{"Yes: ", "No: "} {
				if !strings.Contains(q.question, want) {
					t.Errorf("question does not say %q: %q", want, q.question)
				}
			}
			// The prompt is not part of the words, and the hook question
			// names /clear: that slash is the only one allowed here.
			plain := strings.TrimSuffix(q.question, "[y/N] ")
			if q.clearOK {
				plain = strings.ReplaceAll(plain, "/clear", "")
			}
			for _, bad := range []string{
				"settings.json", "SessionStart", "PreToolUse", "UserPromptSubmit",
				"socket", "extensions", "CLAUDE_CONFIG_DIR", "marketplace",
				"event session-start", "/",
			} {
				if strings.Contains(plain, bad) {
					t.Errorf("question holds %q: %q", bad, q.question)
				}
			}
		})
	}
}

// TestPluginDoesCoversEveryOffer: a plugin offer without a pluginDoes entry
// would ask the user a question with no words for what it gives. That is a
// programming error, so the table is checked here.
func TestPluginDoesCoversEveryOffer(t *testing.T) {
	for _, h := range harnessOffers {
		for _, of := range h.offers {
			if pluginDoes[of.plugin] == "" {
				t.Errorf("%s %s: no pluginDoes entry", h.harness, of.plugin)
			}
		}
	}
}

// TestPiReceiverQuestionLaidOut: the receiver offer reads as a title, one
// numbered item with its Yes and No lines, a blank line and the question.
func TestPiReceiverQuestionLaidOut(t *testing.T) {
	home := t.TempDir()
	got := questionOf(t, offerReceiver(t, home, "n\n", true, false))
	want := "anjir2 can set up direct delivery to your Pi sessions:\n\n" +
		"  1. Direct delivery\n" +
		"     Yes: a message shows up in the Pi session at once.\n" +
		"     No:  a message is saved as a file and one line pointing to it is typed into the session.\n" +
		"\nSet it up? [y/N] "
	if got != want {
		t.Errorf("receiver question = %q, want %q", got, want)
	}
}
