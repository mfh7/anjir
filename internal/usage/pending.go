package usage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// PendingCommand is the Bash call a Claude session is waiting on and the
// folder its shell stands in.
type PendingCommand struct {
	Command     string // the Bash input's command, unchanged
	Cwd         string // the shell's working folder, absolute
	Unsandboxed bool   // the input's dangerouslyDisableSandbox
}

// PendingCommandSince reports the Bash call the worktree's Claude session is
// waiting on, in the folder its shell stands in, since the run started. Only
// Claude sessions are read. It reads the worktree's claude session directory
// as LastAPIErrorSince does: exactly one session file must have started at or
// after since, with apiStartSkew of allowance. When anything is unclear it
// answers ok false with a nil error: no such file or more than one, a group of
// answer records cut by the tail, a pending call other than exactly one Bash
// call, a shell folder that changed, a side chain record, a broken line, or a
// file that vanished. An empty cwd gives errNoCwd; any other read error is
// returned.
func (l Locator) PendingCommandSince(cwd string, since time.Time) (PendingCommand, bool, error) {
	if cwd == "" {
		return PendingCommand{}, false, errNoCwd
	}
	loc, err := l.resolve()
	if err != nil {
		return PendingCommand{}, false, err
	}
	dir, err := harnesses["claude"].sessionDir(loc, filepath.Clean(cwd))
	if errors.Is(err, fs.ErrNotExist) {
		return PendingCommand{}, false, nil // no session directory yet
	}
	if err != nil {
		return PendingCommand{}, false, err
	}
	files, err := fittingSessionFiles(dir, "claude", since)
	if err != nil {
		return PendingCommand{}, false, err
	}
	if len(files) != 1 {
		return PendingCommand{}, false, nil
	}
	path := files[0].path
	tail, err := readTail(path, apiTailBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return PendingCommand{}, false, nil
	}
	if err != nil {
		return PendingCommand{}, false, err
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return PendingCommand{}, false, nil
	}
	if err != nil {
		return PendingCommand{}, false, fmt.Errorf("usage: %w", err)
	}
	cmd, ok := pendingCommandInTail(tail, info.Size() <= apiTailBytes)
	return cmd, ok, nil
}

// pendingBlock is one content block the pending reader looks at.
type pendingBlock struct {
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
}

// pendingRecord is one counted record of the tail: a user or assistant line.
type pendingRecord struct {
	typ         string
	msgID       string
	cwd         string
	toolUses    []pendingBlock
	toolResults []string
}

// pendingCommandInTail finds the pending Bash call in the tail of a Claude
// session file. wholeFile says the tail starts at the file's first byte.
func pendingCommandInTail(tail []byte, wholeFile bool) (PendingCommand, bool) {
	var recs []pendingRecord
	for _, line := range bytes.Split(tail, []byte("\n")) {
		raw := bytes.TrimSpace(line)
		if len(raw) == 0 {
			continue
		}
		var r struct {
			Type        string `json:"type"`
			IsSidechain bool   `json:"isSidechain"`
			Cwd         string `json:"cwd"`
			Message     struct {
				ID      string          `json:"id"`
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(raw, &r) != nil {
			return PendingCommand{}, false // a half-written record
		}
		if r.Type != "user" && r.Type != "assistant" {
			continue
		}
		if r.IsSidechain {
			return PendingCommand{}, false
		}
		rec := pendingRecord{typ: r.Type, cwd: r.Cwd}
		if r.Type == "assistant" {
			rec.msgID = r.Message.ID
		}
		var blocks []pendingBlock
		if json.Unmarshal(r.Message.Content, &blocks) == nil {
			for _, b := range blocks {
				switch {
				case r.Type == "assistant" && b.Type == "tool_use":
					rec.toolUses = append(rec.toolUses, b)
				case r.Type == "user" && b.Type == "tool_result":
					rec.toolResults = append(rec.toolResults, b.ToolUseID)
				}
			}
		}
		recs = append(recs, rec)
	}

	// The newest assistant record names the answer group.
	lastAssistant := -1
	for i := range recs {
		if recs[i].typ == "assistant" {
			lastAssistant = i
		}
	}
	if lastAssistant < 0 || recs[lastAssistant].msgID == "" {
		return PendingCommand{}, false
	}
	msgID := recs[lastAssistant].msgID

	// The group is every assistant record of that message. It is whole either
	// when the tail is the whole file, or when an assistant record of an older
	// answer stands before its first record.
	groupStart := -1
	provenWhole := wholeFile
	for i := range recs {
		if recs[i].typ != "assistant" {
			continue
		}
		if recs[i].msgID == msgID {
			if groupStart < 0 {
				groupStart = i
			}
			continue
		}
		if groupStart < 0 {
			provenWhole = true
		}
	}
	if !provenWhole {
		return PendingCommand{}, false
	}

	// A user record after the group's first record that holds no tool_result
	// means the session went on past the call.
	for i := groupStart + 1; i < len(recs); i++ {
		if recs[i].typ == "user" && len(recs[i].toolResults) == 0 {
			return PendingCommand{}, false
		}
	}

	var callRec *pendingRecord
	var callBlock pendingBlock
	pendingCount := 0
	for i := groupStart; i < len(recs); i++ {
		if recs[i].typ != "assistant" || recs[i].msgID != msgID {
			continue
		}
		for _, b := range recs[i].toolUses {
			answered := false
			for j := i + 1; j < len(recs); j++ {
				if recs[j].typ != "user" {
					continue
				}
				for _, id := range recs[j].toolResults {
					if id == b.ID {
						answered = true
					}
				}
			}
			if !answered {
				pendingCount++
				callRec, callBlock = &recs[i], b
			}
		}
	}
	if pendingCount != 1 || callBlock.Name != "Bash" {
		return PendingCommand{}, false
	}
	var input struct {
		Command                   string `json:"command"`
		DangerouslyDisableSandbox bool   `json:"dangerouslyDisableSandbox"`
	}
	if json.Unmarshal(callBlock.Input, &input) != nil || input.Command == "" {
		return PendingCommand{}, false
	}

	newest := recs[len(recs)-1]
	if callRec.cwd == "" || !filepath.IsAbs(callRec.cwd) || callRec.cwd != newest.cwd {
		return PendingCommand{}, false
	}
	return PendingCommand{
		Command:     input.Command,
		Cwd:         callRec.cwd,
		Unsandboxed: input.DangerouslyDisableSandbox,
	}, true
}
