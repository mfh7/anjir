package usage

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
)

// harness says where one harness keeps its sessions for a worktree and how to read its lines.
type harness struct {
	dir func(loc Locator, cwd string) string
	// find, when set, searches several places for the session directory and replaces dir at read time.
	find   func(loc Locator, cwd string) (string, error)
	decode decoder
}

// harnesses lists the harnesses this package can measure. Others (codex, opencode, omp) are not supported yet.
var harnesses = map[string]harness{
	"pi":     {dir: piSessionDir, decode: decodePi},
	"claude": {dir: claudeSessionDir, find: findClaudeSessionDir, decode: decodeClaude},
}

// piSessionDir is pi's session directory for cwd: one leading slash or backslash
// removed, every slash, backslash and colon replaced by a dash, and the result
// wrapped in two dashes at both ends. A dot, underscore or space stays.
func piSessionDir(loc Locator, cwd string) string {
	if strings.HasPrefix(cwd, "/") || strings.HasPrefix(cwd, "\\") {
		cwd = cwd[1:]
	}
	name := "--" + strings.NewReplacer("/", "-", "\\", "-", ":", "-").Replace(cwd) + "--"
	return filepath.Join(loc.Home, ".pi", "agent", "sessions", name)
}

// sessionDir is the session directory to read for harness name: the search result when the harness has one,
// else its fixed directory.
func (h harness) sessionDir(loc Locator, cwd string) (string, error) {
	if h.find != nil {
		return h.find(loc, cwd)
	}
	return h.dir(loc, cwd), nil
}

// claudeSessionDir is Claude Code's session directory for cwd: every character
// outside A-Z, a-z and 0-9 replaced by a dash, as ctxmeter.EncodeCwd does.
func claudeSessionDir(loc Locator, cwd string) string {
	return filepath.Join(loc.ClaudeDir, "projects", ctxmeter.EncodeCwd(cwd))
}

// piUsage is the usage object of a pi assistant message.
type piUsage struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	CacheRead  int64 `json:"cacheRead"`
	CacheWrite int64 `json:"cacheWrite"`
}

// decodePi reads a pi record. The usage object is under message.usage or, in some records, under usage.
// The model is message.model (top-level model in some records). The record id is the call's key; the top-level timestamp is ISO 8601 (message.timestamp is epoch milliseconds
// and is not used).
func decodePi(line []byte) (record, bool) {
	var r struct {
		ID        string   `json:"id"`
		Timestamp string   `json:"timestamp"`
		Model     string   `json:"model"`
		Usage     *piUsage `json:"usage"`
		Message   struct {
			Model string   `json:"model"`
			Usage *piUsage `json:"usage"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &r) != nil {
		return record{}, false
	}
	u := r.Usage
	if u == nil {
		u = r.Message.Usage
	}
	if u == nil {
		return record{}, false
	}
	model := r.Message.Model
	if model == "" {
		model = r.Model
	}
	return record{
		key:   r.ID,
		model: model,
		at:    parseTime(r.Timestamp),
		tokens: Tokens{
			Calls:      1,
			Input:      u.Input,
			Output:     u.Output,
			CacheRead:  u.CacheRead,
			CacheWrite: u.CacheWrite,
		},
	}, true
}

// claudeUsage is the usage object of a Claude Code assistant message.
type claudeUsage struct {
	InputTokens         int64 `json:"input_tokens"`
	OutputTokens        int64 `json:"output_tokens"`
	CacheCreationTokens int64 `json:"cache_creation_input_tokens"`
	CacheReadTokens     int64 `json:"cache_read_input_tokens"`
}

// decodeClaude reads a Claude Code record: message.usage, keyed by message.id. Claude Code repeats the same
// message, with the same usage, on one line per content block.
func decodeClaude(line []byte) (record, bool) {
	var r struct {
		Timestamp string `json:"timestamp"`
		Message   struct {
			ID    string       `json:"id"`
			Model string       `json:"model"`
			Usage *claudeUsage `json:"usage"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &r) != nil || r.Message.Usage == nil {
		return record{}, false
	}
	u := r.Message.Usage
	return record{
		key:   r.Message.ID,
		model: r.Message.Model,
		at:    parseTime(r.Timestamp),
		tokens: Tokens{
			Calls:      1,
			Input:      u.InputTokens,
			Output:     u.OutputTokens,
			CacheRead:  u.CacheReadTokens,
			CacheWrite: u.CacheCreationTokens,
		},
	}, true
}
