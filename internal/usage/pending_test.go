package usage

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var (
	pendingCwd = func() string {
		dir, err := filepath.Abs("/work/pending")
		if err != nil {
			panic(err)
		}
		return filepath.ToSlash(dir)
	}()
	pendingTs = "2026-11-15T14:06:47Z"
)

var pendingSince = time.Date(2026, 11, 15, 14, 6, 0, 0, time.UTC)

// cwdField is the cwd field of a synthetic record; an empty cwd omits it.
func cwdField(cwd string) string {
	if cwd == "" {
		return ""
	}
	return `,"cwd":"` + cwd + `"`
}

// assistantRec is a counted assistant record with the given message id, cwd,
// extra fields and content JSON.
func assistantRec(cwd, msgID, extra, content string) string {
	return `{"type":"assistant"` + cwdField(cwd) + `,"timestamp":"` + pendingTs + `"` + extra +
		`,"message":{"id":"` + msgID + `","role":"assistant","content":` + content + `}}`
}

// userRec is a counted user record with the given cwd, extra fields and
// content JSON.
func userRec(cwd, extra, content string) string {
	return `{"type":"user"` + cwdField(cwd) + `,"timestamp":"` + pendingTs + `"` + extra +
		`,"message":{"role":"user","content":` + content + `}}`
}

// pendingBlocks joins content blocks into a JSON array.
func pendingBlocks(blocks ...string) string { return "[" + strings.Join(blocks, ",") + "]" }

// bashUse is a Bash tool_use block.
func bashUse(id, command string, unsandboxed bool) string {
	extra := ""
	if unsandboxed {
		extra = `,"dangerouslyDisableSandbox":true`
	}
	return `{"type":"tool_use","id":"` + id + `","name":"Bash","input":{"command":"` + command + `"` + extra + `}}`
}

// useTool is a tool_use block of the given name and input JSON.
func useTool(id, name, input string) string {
	return `{"type":"tool_use","id":"` + id + `","name":"` + name + `","input":` + input + `}`
}

// toolResult is a tool_result block for the tool call id.
func toolResult(id string) string {
	return `{"type":"tool_result","tool_use_id":"` + id + `","content":"ok"}`
}

// pendingMore appends lines to base without changing base.
func pendingMore(base []string, extra ...string) []string {
	return append(append([]string{}, base...), extra...)
}

// pendingFiller is a huge valid non-counted record that pushes the tail past
// the start of a file.
func pendingFiller() string {
	return `{"type":"attachment","pad":"` + strings.Repeat("x", 300<<10) + `"}`
}

func TestPendingCommandSince(t *testing.T) {
	base := []string{
		userRec(pendingCwd, "", `"run it"`),
		assistantRec(pendingCwd, "m1", "", pendingBlocks(bashUse("t1", "go test ./...", false))),
	}
	long := []string{userRec(pendingCwd, "", `"start"`), pendingFiller(),
		assistantRec(pendingCwd, "m-old", "", pendingBlocks(useTool("t0", "Read", `{"file_path":"/x"}`))),
		userRec(pendingCwd, "", pendingBlocks(toolResult("t0"))),
		assistantRec(pendingCwd, "m-new", "", pendingBlocks(bashUse("t1", "go test", false))),
	}
	rows := []struct {
		name  string
		lines []string
		want  PendingCommand
	}{
		{"one pending Bash call", base, PendingCommand{Command: "go test ./...", Cwd: pendingCwd}},
		{"unsandboxed", []string{
			userRec(pendingCwd, "", `"run it"`),
			assistantRec(pendingCwd, "m1", "", pendingBlocks(bashUse("t1", "rm -rf tmp", true))),
		}, PendingCommand{Command: "rm -rf tmp", Cwd: pendingCwd, Unsandboxed: true}},
		{"other line types after it change nothing", pendingMore(base,
			`{"type":"last-prompt","lastPrompt":"go"}`, `{"type":"mode","mode":"normal"}`,
			`{"type":"queue-operation","operation":"enqueue"}`, `{"type":"attachment","attachment":{}}`),
			PendingCommand{Command: "go test ./...", Cwd: pendingCwd}},
		{"parallel sibling answered and shell unmoved", pendingMore(base,
			assistantRec(pendingCwd, "m1", "", pendingBlocks(bashUse("t2", "ls", false))),
			userRec(pendingCwd, "", pendingBlocks(toolResult("t2")))),
			PendingCommand{Command: "go test ./...", Cwd: pendingCwd}},
		{"older answer calls do not count", []string{
			userRec(pendingCwd, "", `"run it"`),
			assistantRec(pendingCwd, "m0", "", pendingBlocks(bashUse("t0", "old", false))),
			assistantRec(pendingCwd, "m1", "", pendingBlocks(bashUse("t1", "new", false))),
		}, PendingCommand{Command: "new", Cwd: pendingCwd}},
		{"two tool_use blocks in one line, one answered", pendingMore(base[:1],
			assistantRec(pendingCwd, "m1", "", pendingBlocks(
				bashUse("t1", "go test ./...", false), useTool("t2", "Read", `{"file_path":"/x"}`))),
			userRec(pendingCwd, "", pendingBlocks(toolResult("t2")))),
			PendingCommand{Command: "go test ./...", Cwd: pendingCwd}},
		{"group as the first records of a short file", []string{
			assistantRec(pendingCwd, "m1", "", pendingBlocks(bashUse("t1", "pwd", false))),
		}, PendingCommand{Command: "pwd", Cwd: pendingCwd}},
		{"long file with older answer record in tail before group", long,
			PendingCommand{Command: "go test", Cwd: pendingCwd}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			loc := Locator{Home: t.TempDir(), ClaudeDir: t.TempDir()}
			writeLines(t, filepath.Join(claudeSessionDir(loc, pendingCwd), "s.jsonl"), row.lines...)
			got, ok, err := loc.PendingCommandSince(pendingCwd, pendingSince)
			if err != nil || !ok || got != row.want {
				t.Fatalf("PendingCommandSince = %+v, %v, %v; want %+v", got, ok, err, row.want)
			}
		})
	}
}

func TestPendingCommandUnclear(t *testing.T) {
	base := []string{
		userRec(pendingCwd, "", `"run it"`),
		assistantRec(pendingCwd, "m1", "", pendingBlocks(bashUse("t1", "go test ./...", false))),
	}
	rows := []struct {
		name  string
		lines []string
		setup func(t *testing.T, dir string)
	}{
		{name: "no session directory"},
		{name: "no file that started after since", lines: []string{
			`{"type":"user","cwd":"` + pendingCwd + `","timestamp":"2026-11-15T13:53:23Z","message":{"content":"hi"}}`,
			base[1],
		}},
		{name: "two files that did", setup: func(t *testing.T, dir string) {
			writeLines(t, filepath.Join(dir, "a.jsonl"), base...)
			writeLines(t, filepath.Join(dir, "b.jsonl"), base...)
		}},
		{name: "call has its result", lines: pendingMore(base, userRec(pendingCwd, "", pendingBlocks(toolResult("t1"))))},
		{name: "two pending", lines: pendingMore(base[:1], assistantRec(pendingCwd, "m1", "", pendingBlocks(
			bashUse("t1", "go test", false), bashUse("t2", "ls", false))))},
		{name: "pending one is not Bash", lines: pendingMore(base[:1],
			assistantRec(pendingCwd, "m1", "", pendingBlocks(useTool("t1", "Read", `{"file_path":"/x"}`))))},
		{name: "empty command", lines: pendingMore(base[:1],
			assistantRec(pendingCwd, "m1", "", pendingBlocks(bashUse("t1", "", false))))},
		{name: "sibling result moved the folder", lines: pendingMore(base,
			assistantRec(pendingCwd, "m1", "", pendingBlocks(bashUse("t2", "cd /work/other", false))),
			userRec("/work/other", "", pendingBlocks(toolResult("t2"))))},
		{name: "no cwd", lines: []string{
			userRec("", "", `"run it"`),
			assistantRec("", "m1", "", pendingBlocks(bashUse("t1", "go test", false))),
		}},
		{name: "relative cwd", lines: []string{
			userRec("work/pending", "", `"run it"`),
			assistantRec("work/pending", "m1", "", pendingBlocks(bashUse("t1", "go test", false))),
		}},
		{name: "half line at the end", lines: pendingMore(base, `{"type":"assistant","message":`)},
		{name: "sidechain record", lines: []string{
			userRec(pendingCwd, `,"isSidechain":true`, `"run it"`),
			base[1],
		}},
		{name: "no message.id", lines: pendingMore(base[:1],
			assistantRec(pendingCwd, "", "", pendingBlocks(bashUse("t1", "go test", false))))},
		{name: "group cut off", lines: []string{
			userRec(pendingCwd, "", `"start"`),
			pendingFiller(),
			assistantRec(pendingCwd, "mA", "", pendingBlocks(bashUse("tA", "echo A", false))),
			assistantRec(pendingCwd, "mB", "", pendingBlocks(
				`{"type":"tool_use","id":"tB","name":"Bash","input":{"command":"pad","pad":"`+strings.Repeat("x", 300<<10)+`"}}`)),
			userRec(pendingCwd, "", pendingBlocks(toolResult("tB"))),
			assistantRec(pendingCwd, "mC", "", pendingBlocks(bashUse("tC", "echo C", false))),
		}},
		{name: "newer prompt after the unanswered call", lines: pendingMore(base,
			userRec(pendingCwd, "", `"another prompt"`))},
		{name: "dangling symbolic link session file", setup: func(t *testing.T, dir string) {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(dir, "gone.jsonl"), filepath.Join(dir, "dangling.jsonl")); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			loc := Locator{Home: t.TempDir(), ClaudeDir: t.TempDir()}
			dir := claudeSessionDir(loc, pendingCwd)
			switch {
			case row.setup != nil:
				row.setup(t, dir)
			case row.lines != nil:
				writeLines(t, filepath.Join(dir, "s.jsonl"), row.lines...)
			}
			got, ok, err := loc.PendingCommandSince(pendingCwd, pendingSince)
			if err != nil || ok {
				t.Fatalf("PendingCommandSince = %+v, %v, %v; want ok false, nil", got, ok, err)
			}
		})
	}
}

func TestPendingCommandErrors(t *testing.T) {
	t.Run("empty cwd", func(t *testing.T) {
		loc := Locator{Home: t.TempDir(), ClaudeDir: t.TempDir()}
		if _, ok, err := loc.PendingCommandSince("", pendingSince); !errors.Is(err, errNoCwd) || ok {
			t.Fatalf("PendingCommandSince(\"\") = %v, %v; want errNoCwd", ok, err)
		}
	})
	t.Run("unreadable session file", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows ignores permission bits")
		}
		if os.Geteuid() == 0 {
			t.Skip("permission bits do not stop root")
		}
		loc := Locator{Home: t.TempDir(), ClaudeDir: t.TempDir()}
		path := filepath.Join(claudeSessionDir(loc, pendingCwd), "s.jsonl")
		writeLines(t, path,
			userRec(pendingCwd, "", `"run it"`),
			assistantRec(pendingCwd, "m1", "", pendingBlocks(bashUse("t1", "go test", false))),
		)
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
		if got, ok, err := loc.PendingCommandSince(pendingCwd, pendingSince); err == nil || ok {
			t.Fatalf("PendingCommandSince = %+v, %v, %v; want an error", got, ok, err)
		}
	})
}
