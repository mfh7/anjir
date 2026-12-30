package main

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/deliver"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// inTempRepo makes the current directory a fresh git repository under a temp
// directory, so runSay finds a repository whether or not the tests run inside
// one, and gives the test its own HOME and CLAUDE_CONFIG_DIR.
func inTempRepo(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git init: %v: %s", err, out)
	}
	t.Chdir(dir)
}

// recordSay is the fake send runSay calls in place of app.Say. It records the
// arguments of each call and answers with n and err.
type recordSay struct {
	calls []sayCall
	res   deliver.Result
	err   error
}

type sayCall struct {
	repo, to, from, text string
}

func (r *recordSay) say(ctx context.Context, repo, to, from, text string) (deliver.Result, error) {
	r.calls = append(r.calls, sayCall{repo: repo, to: to, from: from, text: text})
	return r.res, r.err
}

// runSayWith runs runSay with stdin and a fake send, and returns the fake, what
// was printed on stdout, and the error.
func runSayWith(t *testing.T, stdin string, args ...string) (*recordSay, string, error) {
	inTempRepo(t)
	t.Helper()
	fake := &recordSay{res: deliver.Result{Native: true}}
	var out bytes.Buffer
	err := runSay(context.Background(), args, strings.NewReader(stdin), &out, fake.say)
	return fake, out.String(), err
}

// requireUsage checks that err is the one usage line and that nothing was sent.
func requireUsage(t *testing.T, fake *recordSay, err error) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), "usage: anjir2 say") {
		t.Fatalf("error = %v, want the say usage line", err)
	}
	if len(fake.calls) != 0 {
		t.Errorf("sent %+v on a usage error; want nothing", fake.calls)
	}
}

func TestRunSay_BadToIsUsageError(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"no --to", []string{"hello"}},
		{"invalid --to", []string{"--to", "invalid", "hello"}},
		{"empty --to", []string{"--to", "", "hello"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake, _, err := runSayWith(t, "", tt.args...)
			requireUsage(t, fake, err)
		})
	}
}

func TestRunSay_BadFromIsUsageError(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"from of 21 characters", []string{"--to", "manager", "--from", strings.Repeat("a", 21), "hello"}},
		{"from with @", []string{"--to", "manager", "--from", "hello@world", "hello"}},
		{"from with a space", []string{"--to", "manager", "--from", "a b", "hello"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake, _, err := runSayWith(t, "", tt.args...)
			requireUsage(t, fake, err)
		})
	}
}

func TestRunSay_BlankTextIsUsageError(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"no text", []string{"--to", "manager"}},
		{"whitespace only", []string{"--to", "manager", "   "}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake, _, err := runSayWith(t, "", tt.args...)
			requireUsage(t, fake, err)
		})
	}
}

// TestRunSay_SuccessLinePrintsExactly: the one line on stdout, native or with
// the inbox file path, and the queued wording for a blocked pane.
func TestRunSay_SuccessLinePrintsExactly(t *testing.T) {
	inTempRepo(t)
	for _, tt := range []struct {
		name string
		res  deliver.Result
		want string
	}{
		{"native", deliver.Result{Native: true}, "sent to architect (native)\n"},
		{"inbox", deliver.Result{Path: "/r/.anjir2/inbox/architect/x-1.md"}, "sent to architect (inbox file /r/.anjir2/inbox/architect/x-1.md)\n"},
		{"typing", deliver.Result{Path: "/r/x.md", Queued: true, Typing: true}, "queued: architect is typing; delivered when the input line is clear\n"},
		{"queued", deliver.Result{Path: "/r/x.md", Queued: true}, "queued: architect is waiting for the user; delivered when the pane is free\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fake := &recordSay{res: tt.res}
			var out bytes.Buffer
			err := runSay(context.Background(), []string{"--to", "architect", "hello"}, strings.NewReader(""), &out, fake.say)
			if err != nil {
				t.Fatalf("runSay: %v", err)
			}
			if out.String() != tt.want {
				t.Errorf("stdout = %q, want %q", out.String(), tt.want)
			}
			checkOneArchitectSend(t, fake)
		})
	}
}

func checkOneArchitectSend(t *testing.T, fake *recordSay) {
	t.Helper()
	if len(fake.calls) != 1 || fake.calls[0].to != "architect" || fake.calls[0].text != "hello" {
		t.Errorf("send calls = %+v, want one architect send of hello", fake.calls)
	}
}

// TestRunSay_SendErrorIsReturned: a failed send prints nothing on stdout and
// returns the send's error.
func TestRunSay_SendErrorIsReturned(t *testing.T) {
	inTempRepo(t)
	fake := &recordSay{err: errors.New("the manager pane mgr is gone or holds no agent; nothing was sent")}
	var out bytes.Buffer
	err := runSay(context.Background(), []string{"--to", "manager", "hello"}, strings.NewReader(""), &out, fake.say)
	if err == nil || !strings.Contains(err.Error(), "nothing was sent") {
		t.Errorf("runSay error = %v, want the send error", err)
	}
	if out.Len() != 0 {
		t.Errorf("stdout = %q on failure, want nothing", out.String())
	}
}

func TestRunSay_TextIsArgumentsJoinedWithSpaces(t *testing.T) {
	fake, out, err := runSayWith(t, "", "--to", "manager", "--from", "pm", "hello", "there", "friend")
	if err != nil {
		t.Fatalf("runSay: %v", err)
	}
	if len(fake.calls) != 1 {
		t.Fatalf("send calls = %d, want 1", len(fake.calls))
	}
	got := fake.calls[0]
	if got.text != "hello there friend" || got.from != "pm" || got.to != "manager" {
		t.Errorf("send = %+v, want to manager from pm with %q", got, "hello there friend")
	}
	if out != "sent to manager (native)\n" {
		t.Errorf("stdout = %q", out)
	}
}

// TestRunSay_StdinDashReadsText: "-" reads the text from stdin, trailing
// newlines trimmed.
func TestRunSay_StdinDashReadsText(t *testing.T) {
	inTempRepo(t)
	fake, _, err := runSayWith(t, "hello from stdin\n\n", "--to", "manager", "-")
	if err != nil {
		t.Fatalf("runSay: %v", err)
	}
	if len(fake.calls) != 1 || fake.calls[0].text != "hello from stdin" {
		t.Errorf("send calls = %+v, want one send of %q", fake.calls, "hello from stdin")
	}
}

// TestRunSay_StdinOverLimitIsUsageError: stdin over 8 KiB is an error that
// names the limit and carries the usage line; nothing is sent.
func TestRunSay_StdinOverLimitIsUsageError(t *testing.T) {
	fake, _, err := runSayWith(t, strings.Repeat("a", 8193), "--to", "manager", "-")
	if err == nil || !strings.Contains(err.Error(), "stdin exceeds 8 KiB limit") ||
		!strings.Contains(err.Error(), "usage: anjir2 say") {
		t.Fatalf("error = %v, want the 8 KiB limit with the usage line", err)
	}
	if len(fake.calls) != 0 {
		t.Errorf("sent %+v; want nothing", fake.calls)
	}
}

// TestRunSay_DashWithOtherArgsIsText: stdin is reserved for the single argument
// "-"; "-" among further arguments is ordinary text, joined with the others.
func TestRunSay_DashWithOtherArgsIsText(t *testing.T) {
	inTempRepo(t)
	fake, _, err := runSayWith(t, "ignored", "--to", "manager", "-", "more")
	if err != nil {
		t.Fatalf("runSay: %v", err)
	}
	if len(fake.calls) != 1 || fake.calls[0].text != "- more" {
		t.Errorf("send calls = %+v, want one send of %q", fake.calls, "- more")
	}
}

func TestRunSay_MissingTextIsUsageError(t *testing.T) {
	fake, _, err := runSayWith(t, "", "--to", "manager")
	requireUsage(t, fake, err)
}

func TestRunSay_QueuedPrintsTheQueuedLine(t *testing.T) {
	inTempRepo(t)
	for _, to := range []string{"manager", "architect"} {
		t.Run(to, func(t *testing.T) {
			fake := &recordSay{res: deliver.Result{Queued: true}}
			var out bytes.Buffer
			err := runSay(context.Background(), []string{"--to", to, "hi"}, strings.NewReader(""), &out, fake.say)
			if err != nil {
				t.Fatalf("runSay: %v", err)
			}
			want := "queued: " + to + " is waiting for the user; delivered when the pane is free\n"
			if out.String() != want {
				t.Errorf("output = %q, want %q", out.String(), want)
			}
		})
	}
}

func TestSayHeldPrintsRefreshLine(t *testing.T) {
	inTempRepo(t)
	fake := &recordSay{res: deliver.Result{Path: "/r/x.md", Queued: true, Held: true}}
	var out bytes.Buffer
	err := runSay(context.Background(), []string{"--to", "architect", "hi"}, strings.NewReader(""), &out, fake.say)
	if err != nil {
		t.Fatalf("runSay: %v", err)
	}
	want := "queued: architect is being refreshed (/clear); delivered after its continue line\n"
	if out.String() != want {
		t.Errorf("stdout = %q, want %q", out.String(), want)
	}
	if strings.Contains(out.String(), "sent to") {
		t.Errorf("stdout = %q, must not say sent to for a held seat", out.String())
	}
}

// TestSayCmdPrintsFallbackReason: the fallback prints one second line naming
// why the native path was not used, and only when there is a reason.
func TestSayCmdPrintsFallbackReason(t *testing.T) {
	inTempRepo(t)
	path := "/r/.anjir2/inbox/architect/x-1.md"
	why := "the pane has no claude process in the foreground (start one claude session in the architect pane)"
	for _, tt := range []struct {
		name string
		res  deliver.Result
		want string
	}{
		{
			"with a reason",
			deliver.Result{Path: path, Why: why},
			"sent to architect (inbox file " + path + ")\nwhy not native: " + why + "\n",
		},
		{
			"without a reason",
			deliver.Result{Path: path},
			"sent to architect (inbox file " + path + ")\n",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fake := &recordSay{res: tt.res}
			var out bytes.Buffer
			if err := runSay(context.Background(), []string{"--to", "architect", "hello"}, strings.NewReader(""), &out, fake.say); err != nil {
				t.Fatalf("runSay: %v", err)
			}
			if out.String() != tt.want {
				t.Errorf("stdout = %q, want %q", out.String(), tt.want)
			}
			checkOneArchitectSend(t, fake)
		})
	}
}

// TestSayQueuedPrintsWhyNotNative: every queued line but the held one is
// followed by the refused-native reason when there is one (GitHub #7), and a Pi
// seat whose native route refused the message gets its own line with the inbox
// file instead of "waiting for the user".
func TestSayQueuedPrintsWhyNotNative(t *testing.T) {
	inTempRepo(t)
	path := "/r/.anjir2/inbox/architect/x-1.md"
	why := "no Pi receiver socket answers for the pane"
	for _, tt := range []struct {
		name string
		res  deliver.Result
		want string
	}{
		{
			"waiting for the user",
			deliver.Result{Path: path, Queued: true, Why: why},
			"queued: architect is waiting for the user; delivered when the pane is free\nwhy not native: " + why + "\n",
		},
		{
			"typing",
			deliver.Result{Path: path, Queued: true, Typing: true, Why: why},
			"queued: architect is typing; delivered when the input line is clear\nwhy not native: " + why + "\n",
		},
		{
			"pi queue only",
			deliver.Result{Path: path, Queued: true, QueueOnly: true, Why: why},
			"queued: architect is a Pi pane that takes no typed line; the message is in inbox file " + path + " and is delivered when its native route works\nwhy not native: " + why + "\n",
		},
		{
			"held",
			deliver.Result{Path: path, Queued: true, Held: true, QueueOnly: true, Why: why},
			"queued: architect is being refreshed (/clear); delivered after its continue line\n",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fake := &recordSay{res: tt.res}
			var out bytes.Buffer
			if err := runSay(context.Background(), []string{"--to", "architect", "hello"}, strings.NewReader(""), &out, fake.say); err != nil {
				t.Fatalf("runSay: %v", err)
			}
			if out.String() != tt.want {
				t.Errorf("stdout = %q, want %q", out.String(), tt.want)
			}
			checkOneArchitectSend(t, fake)
		})
	}
}
