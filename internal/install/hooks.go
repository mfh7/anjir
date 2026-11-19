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

// HookSnippet returns the JSON for a Claude Code settings file with the one
// hook of the seats: a SessionStart hook that runs "<exe> event session-start"
// for the sources clear, compact, startup and resume (the seat context is
// printed back into the session). There is no Stop hook: the architect no
// longer gets the manager's turns. The executable path is shell-quoted (wrapped in single quotes with internal
// single quotes escaped as '"'"'), then the result is JSON-escaped for the JSON
// string value. This ensures paths with spaces, quotes, dollar signs,
// backticks, or other shell metacharacters are passed correctly to the shell.
//
// It returns text only. install writes the hook into a settings file only
// through OfferSessionStartHook, on the user's y at a terminal.
func HookSnippet(exe string) string {
	settings := hookSettings{Hooks: map[string][]hookGroup{
		"SessionStart": {sessionStartGroup(exe)},
	}}
	data, err := json.MarshalIndent(settings, "", "  ")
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
		Hooks:   []hookCommand{{Type: "command", Command: shellQuote(exe) + " event session-start"}},
	}
}

// sessionStartCommandText is the text that marks the SessionStart command of
// this tool, in any settings file.
const sessionStartCommandText = "event session-start"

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
	raw, ok := top.Hooks["SessionStart"]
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
			if strings.Contains(h.Command, sessionStartCommandText) {
				return true, nil
			}
		}
	}
	return false, nil
}
