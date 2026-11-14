package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

// recordSay is the fake send runSay calls in place of app.Say. It records the
// arguments of each call and answers with n and err.
type recordSay struct {
	calls  []sayCall
	n      int
	queued bool
	err    error
}

type sayCall struct {
	repo, to, from, text string
}

func (r *recordSay) say(ctx context.Context, repo, to, from, text string) (int, bool, error) {
	r.calls = append(r.calls, sayCall{repo: repo, to: to, from: from, text: text})
	return r.n, r.queued, r.err
}

// runSayWith runs runSay with stdin and a fake send, and returns the fake, what
// was printed on stdout, and the error.
func runSayWith(t *testing.T, stdin string, args ...string) (*recordSay, string, error) {
	t.Helper()
	fake := &recordSay{n: 1}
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

// TestRunSay_SuccessLinePrintsExactly: the one line on stdout, and the count
// the send returned.
func TestRunSay_SuccessLinePrintsExactly(t *testing.T) {
	fake := &recordSay{n: 2}
	var out bytes.Buffer
	err := runSay(context.Background(), []string{"--to", "architect", "hello"}, strings.NewReader(""), &out, fake.say)
	if err != nil {
		t.Fatalf("runSay: %v", err)
	}
	if want := "sent 2 part(s) to architect\n"; out.String() != want {
		t.Errorf("stdout = %q, want %q", out.String(), want)
	}
	if len(fake.calls) != 1 || fake.calls[0].to != "architect" || fake.calls[0].text != "hello" {
		t.Errorf("send calls = %+v, want one architect send of hello", fake.calls)
	}
}

// TestRunSay_SendErrorIsReturned: a failed send prints nothing on stdout and
// returns the send's error.
func TestRunSay_SendErrorIsReturned(t *testing.T) {
	fake := &recordSay{n: 0, err: errors.New("the manager pane mgr is gone or holds no agent; nothing was sent")}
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
	if out != "sent 1 part(s) to manager\n" {
		t.Errorf("stdout = %q", out)
	}
}

// TestRunSay_StdinDashReadsText: "-" reads the text from stdin, trailing
// newlines trimmed.
func TestRunSay_StdinDashReadsText(t *testing.T) {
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
	for _, to := range []string{"manager", "architect"} {
		t.Run(to, func(t *testing.T) {
			fake := &recordSay{n: 0, queued: true}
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
