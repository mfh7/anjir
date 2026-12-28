package app

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// TestFailoverPick: the first entry of the writer seat's failover list that may
// write the task is picked, and every entry before it gives one line with its
// reason. No list gives no lane and no line; a list with no fitting entry gives
// only lines.
func TestFailoverPick(t *testing.T) {
	l := boardTestLedger(t)
	if err := l.SetSetting("seat.code-writer.claude-home", "/profiles/w"); err != nil {
		t.Fatal(err)
	}
	r := flow.Request{Reviewer: flow.Lane{Harness: "codex", Model: "rev"}, ReviewerAlts: []flow.Lane{{Harness: "pi", Model: "alt"}}, ReviewerBefore: []flow.Lane{{Harness: "pi", Model: "early"}}}
	stopped := flow.Lane{Harness: "pi", Model: "old"}
	fake := &homeTable{quotaTable: newQuotaTable(
		map[string]int{"pi/zero": 0, "pi/low": 9, "pi/line": 10, "claude/good": 80},
		map[string]error{"pi/login": refusedLogin(401), "pi/unread": errors.New("boom")})}
	window := fixerWindow()
	look := func(cmd string) (string, error) {
		if cmd == "codex" {
			return "", exec.ErrNotFound
		}
		return "/bin/" + cmd, nil
	}
	for _, tc := range []struct {
		name string
		list []string
		want string
		// passed has the reason of each entry before want.
		passed []string
	}{
		{"no list", nil, "", nil},
		{"the lane that stopped", []string{"pi/old", "claude/good"}, "claude/good", []string{"the lane that stopped"}},
		{"the stopped model on another harness", []string{"claude/old"}, "claude/old", nil},
		{"the reviewer's model", []string{"pi/rev", "claude/good"}, "claude/good", []string{"the model of reviewer codex/rev"}},
		{"an alternative reviewer's model", []string{"claude/alt", "claude/good"}, "claude/good", []string{"the model of reviewer pi/alt"}},
		{"an earlier reviewer's model", []string{"claude/early", "claude/good"}, "claude/good", []string{"the model of reviewer pi/early"}},
		{"an unknown harness", []string{"nope/x", "claude/good"}, "claude/good", []string{"harness nope is unknown"}},
		{"a harness not installed", []string{"codex/x", "claude/good"}, "claude/good", []string{"harness codex is not installed"}},
		{"not during", []string{"pi/off", "claude/good"}, "claude/good", []string{"not during " + window}},
		{"0 percent", []string{"pi/zero", "claude/good"}, "claude/good", []string{"0 percent left"}},
		{"a refused login", []string{"pi/login", "claude/good"}, "claude/good", []string{"not logged in (HTTP 401)"}},
		{"under the ask line", []string{"pi/low", "claude/good"}, "claude/good", []string{"9 percent left, under its ask line 10"}},
		{"at the ask line", []string{"pi/line", "claude/good"}, "pi/line", nil},
		{"unreadable", []string{"pi/unread", "claude/good"}, "pi/unread", nil},
		{"no reader", []string{"pi/unchecked", "claude/good"}, "pi/unchecked", nil},
		{"none passes", []string{"pi/old", "pi/zero"}, "", []string{"the lane that stopped", "0 percent left"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var o config.SeatOverride
			var passed []string
			for i, name := range tc.list {
				harness, model, _ := strings.Cut(name, "/")
				o.Failover = append(o.Failover, config.SeatLane{Harness: harness, Model: model, Effort: "low"})
				if i < len(tc.passed) {
					passed = append(passed, name+" passed over: "+tc.passed[i])
				}
			}
			p := config.Project{
				Seats:  map[string]config.SeatOverride{"code-writer": o},
				Models: map[string]config.ModelOverride{"off": {NotDuring: []string{window}}},
			}
			var stderr bytes.Buffer
			fake.homes = nil
			got, err := New(Opts{Stderr: &stderr, Quota: fake, LookPath: look, HarnessOverrides: filepath.Join(t.TempDir(), "none.toml")}).failoverPick(l, p)(context.Background(), r, stopped)
			if err != nil {
				t.Fatal(err)
			}
			if name := laneName(got.Lane); tc.want != "" && (name != tc.want || got.Lane.Effort != "low" || got.ClaudeHome != "/profiles/w") {
				t.Errorf("pick = %+v, want %s with effort low and the seat's home", got, tc.want)
			}
			if tc.want == "" && (got.Lane != flow.Lane{} || got.ClaudeHome != "") {
				t.Errorf("pick = %+v, want no lane", got)
			}
			if !slices.Equal(got.Passed, passed) {
				t.Errorf("passed over = %q, want %q", got.Passed, passed)
			}
			if warned := strings.Contains(stderr.String(), "warning: pi/unread: quota unreadable"); warned != (tc.want == "pi/unread") {
				t.Errorf("stderr = %q", stderr.String())
			}
			for _, h := range fake.homes {
				if h != "/profiles/w" {
					t.Errorf("a quota read used the home %q, want the writer seat's", h)
				}
			}
		})
	}
}
