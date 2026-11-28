package install

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// sessionStartMatcher is the SessionStart matcher: the sources that re-inject
// the seat context. A startup and a resume are included, so a new session
// gets the context too.
const sessionStartMatcher = "clear|compact|startup|resume"

// preToolUseMatcher is the PreToolUse matcher: the pick-list question tool of
// Claude Code and its four file-editing tools, so the guard runs when a menu
// would open or a file would be written, and not for every other tool call.
const preToolUseMatcher = "AskUserQuestion|Edit|Write|MultiEdit|NotebookEdit"

// oldPreToolUseMatcher is the matcher earlier versions installed, the question
// tool alone: install counts it as out of date and widens it in place.
const oldPreToolUseMatcher = "AskUserQuestion"

// hookCommand is one command a harness hook runs.
type hookCommand struct {
	Type    string `json:"type"`
	Command string `json:"command"`
}

// hookGroup is one entry of a hook event: the commands it runs, and for an
// event that takes one, the matcher that selects when they run.
type hookGroup struct {
	Matcher string        `json:"matcher,omitempty"`
	Hooks   []hookCommand `json:"hooks"`
}

// hookSettings is the settings file fragment: one entry per hook event.
type hookSettings struct {
	Hooks map[string][]hookGroup `json:"hooks"`
}

// shellQuote wraps s in single quotes and escapes any single quotes inside
// by replacing ' with '"'"' (end quote, escaped quote, start quote). This
// produces a shell-safe argument that survives spaces, dollar signs,
// backticks, double quotes, and semicolons.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}

// HookSnippet returns the JSON for a Claude Code settings file with the three
// hooks of the seats: a SessionStart hook that runs "<exe> event session-start"
// for the sources clear, compact, startup and resume (the seat context is
// printed back into the session), a PreToolUse hook that runs "<exe> event
// pre-tool-use" when the manager seat would open a pick-list menu (the guard
// that denies it), and a UserPromptSubmit hook that runs "<exe> event
// user-prompt" before each message the user sends (the line that names the
// language to write in). There is no Stop hook: the architect no
// longer gets the manager's turns. The executable path is shell-quoted (wrapped in single quotes with internal
// single quotes escaped as '"'"'), then the result is JSON-escaped for the JSON
// string value. This ensures paths with spaces, quotes, dollar signs,
// backticks, or other shell metacharacters are passed correctly to the shell.
//
// It returns text only. install writes the hooks into a settings file only
// through OfferSessionStartHook, on the user's y at a terminal.
func HookSnippet(exe string) string {
	return snippetJSON(map[string][]hookGroup{
		"SessionStart":     {sessionStartGroup(exe)},
		"PreToolUse":       {preToolUseGroup(exe)},
		"UserPromptSubmit": {userPromptGroup(exe)},
	})
}

// missingSnippet is the snippet of the groups that are not in the settings
// file yet, in the format of HookSnippet: the offer shows and adds only what is
// missing, so a group that is there is never added twice.
func missingSnippet(exe string, ss, pg, up bool) string {
	groups := map[string][]hookGroup{}
	if !ss {
		groups["SessionStart"] = []hookGroup{sessionStartGroup(exe)}
	}
	if !pg {
		groups["PreToolUse"] = []hookGroup{preToolUseGroup(exe)}
	}
	if !up {
		groups["UserPromptSubmit"] = []hookGroup{userPromptGroup(exe)}
	}
	return snippetJSON(groups)
}

// snippetJSON renders hook groups as a settings file fragment with two-space
// indent and a trailing newline.
func snippetJSON(groups map[string][]hookGroup) string {
	data, err := json.MarshalIndent(hookSettings{Hooks: groups}, "", "  ")
	if err != nil {
		// Every field is a string or a slice of them, so this cannot fail.
		return "{}\n"
	}
	return string(data) + "\n"
}

// sessionStartGroup is the one SessionStart group of this tool: the snippet
// prints it and the settings merge appends it, so both stay the same group.
func sessionStartGroup(exe string) hookGroup {
	return hookGroup{
		Matcher: sessionStartMatcher,
		Hooks:   []hookCommand{{Type: "command", Command: shellQuote(exe) + " " + sessionStartCommandText}},
	}
}

// preToolUseGroup is the one PreToolUse group of this tool, built the same way
// as the SessionStart group.
func preToolUseGroup(exe string) hookGroup {
	return hookGroup{
		Matcher: preToolUseMatcher,
		Hooks:   []hookCommand{{Type: "command", Command: shellQuote(exe) + " " + preToolUseCommandText}},
	}
}

// userPromptGroup is the one UserPromptSubmit group of this tool. That event
// takes no matcher, so the group has none and its JSON has no matcher key.
func userPromptGroup(exe string) hookGroup {
	return hookGroup{
		Hooks: []hookCommand{{Type: "command", Command: shellQuote(exe) + " " + userPromptCommandText}},
	}
}

// sessionStartCommandText is the text that marks the SessionStart command of
// this tool, in any settings file.
const sessionStartCommandText = "event session-start"

// preToolUseCommandText is the text that marks the PreToolUse command of this
// tool, in any settings file.
const preToolUseCommandText = "event pre-tool-use"

// userPromptCommandText is the text that marks the UserPromptSubmit command of
// this tool, in any settings file.
const userPromptCommandText = "event user-prompt"

// HasSessionStartHook reports whether the Claude home has a SessionStart hook
// that runs this tool's session-start command: some group under
// hooks.SessionStart whose hooks have a command containing "event
// session-start". Other SessionStart hooks, a file that does not exist and a
// key that is not there do not count (false, nil). It reads
// <claudeHome>/settings.json and writes nothing and creates nothing.
//
// A file that is not JSON, and a hooks or hooks.SessionStart value of the wrong
// shape, are errors: the detector cannot tell whether the hook is there. An
// empty claudeHome is an error.
func HasSessionStartHook(claudeHome string) (bool, error) {
	return hasEventCommand(claudeHome, "SessionStart", sessionStartCommandText)
}

// HasUserPromptHook reports whether the Claude home has a UserPromptSubmit hook
// that runs this tool's user-prompt command: some group under
// hooks.UserPromptSubmit whose hooks have a command containing "event
// user-prompt". That event takes no matcher, so the matcher and the type of a
// hook do not matter here. A missing file and a key that is not there do not
// count (false, nil). It reads <claudeHome>/settings.json and writes nothing and
// creates nothing.
//
// A file that is not JSON, and a hooks or hooks.UserPromptSubmit value of the
// wrong shape, are errors: the detector cannot tell whether the hook is there.
// An empty claudeHome is an error.
func HasUserPromptHook(claudeHome string) (bool, error) {
	return hasEventCommand(claudeHome, "UserPromptSubmit", userPromptCommandText)
}

// hasEventCommand reports whether the Claude home has a hook under event with a
// command that contains text. Every event it serves is matched on its command
// strings alone, so a matcher or a type that is not a string still counts. A
// missing file and a missing or null key are false, nil; a file that is not
// JSON, a value of the wrong shape and an empty home are errors.
func hasEventCommand(claudeHome, event, text string) (bool, error) {
	if claudeHome == "" {
		return false, errors.New("claude home is empty")
	}
	data, err := os.ReadFile(filepath.Join(claudeHome, "settings.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var top struct {
		Hooks map[string]json.RawMessage `json:"hooks"`
	}
	if err := json.Unmarshal(data, &top); err != nil {
		return false, err
	}
	raw, ok := top.Hooks[event]
	if !ok || string(raw) == "null" {
		return false, nil
	}
	var groups []struct {
		Hooks []struct {
			Command string `json:"command"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(raw, &groups); err != nil {
		return false, err
	}
	for _, g := range groups {
		for _, h := range g.Hooks {
			if strings.Contains(h.Command, text) {
				return true, nil
			}
		}
	}
	return false, nil
}

// HasPreToolUseGuard reports whether the Claude home has a PreToolUse guard of
// this tool: a group under hooks.PreToolUse whose matcher is preToolUseMatcher,
// "*" or empty, and that holds a command hook running this tool's pre-tool-use
// command. A matcher that is not a string, a regex such as "Ask.*", and the old
// matcher "AskUserQuestion" count as absent, because the guard does not run for
// every menu and every file edit then. The offer adds this tool's group beside it, and the same deny twice
// does no harm. A missing file, a missing key and an empty home are handled as
// in HasSessionStartHook.
func HasPreToolUseGuard(claudeHome string) (bool, error) {
	if claudeHome == "" {
		return false, errors.New("claude home is empty")
	}
	data, err := os.ReadFile(filepath.Join(claudeHome, "settings.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var top struct {
		Hooks map[string]json.RawMessage `json:"hooks"`
	}
	if err := json.Unmarshal(data, &top); err != nil {
		return false, err
	}
	raw, ok := top.Hooks["PreToolUse"]
	if !ok || string(raw) == "null" {
		return false, nil
	}
	// The matcher and the type are read as raw JSON, so a value that is not a
	// string leaves its group out instead of failing the whole file.
	var groups []struct {
		Matcher json.RawMessage `json:"matcher"`
		Hooks   []struct {
			Type    json.RawMessage `json:"type"`
			Command string          `json:"command"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(raw, &groups); err != nil {
		return false, err
	}
	for _, g := range groups {
		if !preToolUseMatcherMatches(g.Matcher) {
			continue
		}
		for _, h := range g.Hooks {
			if !isJSONString(h.Type, "command") {
				continue
			}
			if strings.Contains(h.Command, preToolUseCommandText) {
				return true, nil
			}
		}
	}
	return false, nil
}

// preToolUseMatcherMatches reports whether a raw matcher selects every call of
// the pick-list question tool and the file-editing tools: an absent matcher, an
// empty one, "*" or exactly preToolUseMatcher. Any other matcher, a JSON null, and a value that is not a
// string, does not.
func preToolUseMatcherMatches(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return true
	}
	// Unmarshalling a null into a string succeeds and leaves it empty, which
	// would read as an empty matcher: it is no matcher at all.
	if isJSONNull(raw) {
		return false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return false
	}
	return s == "" || s == "*" || s == preToolUseMatcher
}

// isJSONString reports whether raw holds the JSON string want. An absent value
// is not, so a hook without a type is no command hook.
func isJSONString(raw json.RawMessage, want string) bool {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return false
	}
	return s == want
}
