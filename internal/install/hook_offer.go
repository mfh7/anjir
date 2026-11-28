package install

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// OfferSessionStartHook is the hook step of install. It offers to add the three
// anjir2 hooks to the Claude profile install targets, the SessionStart hook, the
// PreToolUse guard of the manager's menu and the UserPromptSubmit hook that
// names the language at every message, with one question, and writes
// nothing unless the user answers y to that question at a terminal. There is no
// flag, environment variable or ledger key that answers yes for the user.
//
// exe is the path the hooks run and exeErr the failure to find it. in is the
// same reader the plugin step used, so an answer typed ahead is not lost.
func OfferSessionStartHook(d Dirs, o Options, exe string, exeErr error, in *bufio.Reader, terminal bool, out io.Writer) {
	// The step belongs to the Claude profile line: a named claude, or no name
	// and a target folder that is there. --dest writes its own folder only and
	// --no-plugins names plugins only, so neither turns this step off.
	if o.Dest != "" || !PlansClaudeStep(o.Names, claudeTarget(d)) {
		return
	}
	home := claudeTarget(d)
	settings := filepath.Join(home, "settings.json")
	shown := ShellPath(settings)
	// Each event is looked for on its own, so a profile that already runs one
	// of the three gets only the others read back to it.
	ss, ssErr := HasSessionStartHook(home)
	pg, pgErr := HasPreToolUseGuard(home)
	up, upErr := HasUserPromptHook(home)
	if ssErr == nil && pgErr == nil && upErr == nil && ss && pg && up {
		fmt.Fprintf(out, "hook: claude: already in %s: skipped\n", shown)
		return
	}
	// label names what the lines about the groups talk about: the events of
	// this tool when more than one is missing, the one event when only it is
	// missing.
	label := "claude"
	if one := missingEvent(ss, pg, up); one != "" {
		label = one
	} else if !ss || !pg || !up {
		label = "claude hooks"
	}
	if exeErr != nil {
		fmt.Fprintf(out, "hook: %s: not added (cannot find this executable: %v); add the snippet from `anjir2 install claude --print-hooks` to %s by hand\n", label, exeErr, shown)
		return
	}
	snippet := missingSnippet(exe, ss, pg, up)
	notAdded := func(reason string) {
		fmt.Fprintf(out, "hook: %s: not added (%s); add this to %s by hand:\n", label, reason, shown)
		fmt.Fprint(out, snippet)
	}
	// notAddedLater is the line of a run that did not ask: it names the
	// terminal command that does, and the hand edit too.
	notAddedLater := func(reason string) {
		fmt.Fprintf(out, "hook: %s: not added (%s); to add it run `anjir2 install claude` in a terminal, or add this to %s by hand:\n", label, reason, shown)
		fmt.Fprint(out, snippet)
	}
	switch {
	case ssErr != nil:
		// The detector cannot tell whether the hook is there, and the merge
		// cannot read the file either: it is the user's to fix.
		notAdded(fmt.Sprintf("%s: %v", shown, ssErr))
		return
	case pgErr != nil:
		notAdded(fmt.Sprintf("%s: %v", shown, pgErr))
		return
	case upErr != nil:
		notAdded(fmt.Sprintf("%s: %v", shown, upErr))
		return
	case o.DryRun:
		notAddedLater("dry-run")
		return
	case !terminal:
		notAddedLater("not a terminal")
		return
	}
	fmt.Fprintf(out, "hook: %s: this group is added to %s:\n", label, shown)
	fmt.Fprint(out, snippet)
	if !ss {
		fmt.Fprintf(out, "hook: claude SessionStart: it runs %s event session-start on clear, compact, startup and resume\n", ShellPath(exe))
	}
	if !pg {
		fmt.Fprintf(out, "hook: claude PreToolUse: it runs %s event pre-tool-use before a pick-list question tool call and before each Edit, Write, MultiEdit or NotebookEdit call; an older anjir2 group with the matcher AskUserQuestion is widened in place\n", ShellPath(exe))
	}
	if !up {
		fmt.Fprintf(out, "hook: claude UserPromptSubmit: it runs %s event user-prompt before each message you send\n", ShellPath(exe))
	}
	fmt.Fprint(out, hookQuestion(ss, pg, up))
	line, err := in.ReadString('\n')
	ans := strings.ToLower(strings.TrimSpace(line))
	switch {
	case err != nil:
		// A read error or EOF is no answer, even after "y" without a newline.
		fmt.Fprintln(out)
		notAdded("no answer")
	case ans == "y" || ans == "yes":
		if err := mergeHooks(settings, exe, ss, pg, up); err != nil {
			notAdded(err.Error())
			return
		}
		fmt.Fprintf(out, "hook: %s: added to %s\n", addedLabel(ss, pg, up), shown)
	case ans == "":
		notAdded("no answer")
	default:
		notAdded("answered no")
	}
}

// missingEvent names the one event of this tool that is missing, as the label
// of the lines about it, and returns "" when none or more than one is missing.
func missingEvent(ss, pg, up bool) string {
	switch {
	case !ss && pg && up:
		return "claude SessionStart"
	case ss && !pg && up:
		return "claude PreToolUse"
	case ss && pg && !up:
		return "claude UserPromptSubmit"
	}
	return ""
}

// addedLabel names the line a yes ends with: every missing group went in at
// once, so the line names none of them, or only the one event that was missing.
func addedLabel(ss, pg, up bool) string {
	if one := missingEvent(ss, pg, up); one != "" {
		return one
	}
	return "claude"
}

// hookQuestion is the one question of the hook step, in everyday words: a
// title, then one numbered item per missing hook with its own Yes and No line,
// in the order SessionStart, PreToolUse, UserPromptSubmit, then how to add the
// hooks later and the question itself.
func hookQuestion(ss, pg, up bool) string {
	var items []offerItem
	if !ss {
		items = append(items, offerItem{
			name: "Session restore",
			yes:  "the manager and architect sessions get their handoff, decisions and open tickets back at each start, /clear and compact.",
			no:   "after a /clear they start without them.",
		})
	}
	if !pg {
		items = append(items, offerItem{
			name: "Manager guard",
			yes:  "while a task runs, the manager records its question as an open decision, which notifies you and shows on the board; when nothing runs, it may show a pick-list menu. The manager's Edit and Write calls into this repository or its worktrees are refused, so code changes go through anjir2 run.",
			no:   "the manager may show pick-list menus while work runs, and they hold its turn; it can also edit code by hand.",
		})
	}
	if !up {
		items = append(items, offerItem{
			name: "Language reminder",
			yes:  "at every message you send, the manager and architect are reminded which language to write in.",
			no:   "a long session may slip into another language.",
		})
	}
	title, it, ask := "anjir2 can add this hook to Claude Code:", "it", "Add this hook? [y/N] "
	if len(items) > 1 {
		title = fmt.Sprintf("anjir2 can add these %d hooks to Claude Code:", len(items))
		it, ask = "them", "Add these hooks? [y/N] "
	}
	return offerText(title, items, "To add "+it+" later: anjir2 install claude", ask)
}

// offerItem is one numbered item of an offer: its name and what yes and no
// each change for the user.
type offerItem struct {
	name, yes, no string
}

// offerText lays out an offer: the title, a blank line, each item numbered
// with its Yes and No lines, a blank line, then the optional later line and
// the question on the last line, which takes the answer.
func offerText(title string, items []offerItem, later, ask string) string {
	var b strings.Builder
	b.WriteString(title + "\n\n")
	for i, it := range items {
		fmt.Fprintf(&b, "  %d. %s\n     Yes: %s\n     No:  %s\n", i+1, it.name, it.yes, it.no)
	}
	b.WriteString("\n")
	if later != "" {
		b.WriteString(later + "\n")
	}
	return b.String() + ask
}

// mergeHooks appends the groups of exe that the file does not have yet to the
// settings file at path, in one read and one atomic write.
func mergeHooks(path, exe string, ss, pg, up bool) error {
	target, mode, data, err := readSettings(path)
	if err != nil {
		return err
	}
	if !ss {
		data, err = addHookGroup(data, "SessionStart", sessionStartGroup(exe))
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	if !pg {
		data, err = widenOrAddGuard(data, exe)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	if !up {
		data, err = addHookGroup(data, "UserPromptSubmit", userPromptGroup(exe))
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	return writeSettingsFile(target, data, mode)
}

// widenOrAddGuard returns doc with this tool's PreToolUse guard brought up to
// date: the first group whose matcher is exactly oldPreToolUseMatcher and that
// holds a command hook running "event pre-tool-use" gets preToolUseMatcher, its
// other keys and hooks unchanged; with no such group, the guard group is
// appended as addHookGroup does.
func widenOrAddGuard(doc []byte, exe string) ([]byte, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(doc, &top); err != nil || top == nil {
		return addHookGroup(doc, "PreToolUse", preToolUseGroup(exe))
	}
	var hooks map[string]json.RawMessage
	var groups []map[string]json.RawMessage
	if json.Unmarshal(top["hooks"], &hooks) != nil || json.Unmarshal(hooks["PreToolUse"], &groups) != nil {
		return addHookGroup(doc, "PreToolUse", preToolUseGroup(exe))
	}
	for _, g := range groups {
		var cmds []struct {
			Type    json.RawMessage `json:"type"`
			Command string          `json:"command"`
		}
		if !isJSONString(g["matcher"], oldPreToolUseMatcher) || json.Unmarshal(g["hooks"], &cmds) != nil {
			continue
		}
		for _, c := range cmds {
			if !isJSONString(c.Type, "command") || !strings.Contains(c.Command, preToolUseCommandText) {
				continue
			}
			matcher, err := encodeJSON(preToolUseMatcher)
			if err != nil {
				return nil, err
			}
			g["matcher"] = matcher
			if hooks["PreToolUse"], err = encodeJSON(groups); err != nil {
				return nil, err
			}
			if top["hooks"], err = encodeJSON(hooks); err != nil {
				return nil, err
			}
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetEscapeHTML(false)
			enc.SetIndent("", "  ")
			if err := enc.Encode(top); err != nil {
				return nil, err
			}
			return buf.Bytes(), nil
		}
	}
	return addHookGroup(doc, "PreToolUse", preToolUseGroup(exe))
}

// readSettings resolves path and returns the file to write, its mode and its
// bytes. A symlink is followed, so the link stays a link and its target takes
// the write. An absent file starts from {} with mode 0600, and it is an error
// when its folder is missing too.
func readSettings(path string) (string, fs.FileMode, []byte, error) {
	target := path
	fi, err := os.Lstat(path)
	switch {
	case err == nil && fi.Mode()&fs.ModeSymlink != 0:
		if target, err = filepath.EvalSymlinks(path); err != nil {
			return "", 0, nil, err
		}
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return "", 0, nil, err
	}
	ti, err := os.Stat(target)
	switch {
	case err == nil:
		if !ti.Mode().IsRegular() {
			return "", 0, nil, fmt.Errorf("%s is not a regular file", target)
		}
		data, err := os.ReadFile(target)
		if err != nil {
			return "", 0, nil, err
		}
		return target, ti.Mode().Perm(), data, nil
	case !errors.Is(err, fs.ErrNotExist):
		return "", 0, nil, err
	}
	// A new file needs its folder: install has just written the skills under
	// it, so a missing folder means the profile is not there.
	dir := filepath.Dir(target)
	di, err := os.Stat(dir)
	if err != nil {
		return "", 0, nil, err
	}
	if !di.IsDir() {
		return "", 0, nil, fmt.Errorf("%s is not a folder", dir)
	}
	return target, 0o600, []byte("{}"), nil
}

// addHookGroup returns doc with one group of the event appended, the same group
// HookSnippet holds. Every other top-level key, hook event and group of that
// event keeps its value; key order and whitespace may change.
func addHookGroup(doc []byte, event string, g hookGroup) ([]byte, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(doc, &top); err != nil {
		return nil, err
	}
	if top == nil {
		// A JSON null decodes into a nil map: the top level is not an object.
		return nil, errors.New("the top level is not a JSON object")
	}
	hooks := map[string]json.RawMessage{}
	if raw, ok := top["hooks"]; ok && !isJSONNull(raw) {
		if err := json.Unmarshal(raw, &hooks); err != nil {
			return nil, err
		}
	}
	var groups []json.RawMessage
	if raw, ok := hooks[event]; ok && !isJSONNull(raw) {
		if err := json.Unmarshal(raw, &groups); err != nil {
			return nil, err
		}
	}
	group, err := encodeJSON(g)
	if err != nil {
		return nil, err
	}
	groups = append(groups, group)
	rawGroups, err := encodeJSON(groups)
	if err != nil {
		return nil, err
	}
	hooks[event] = rawGroups
	rawHooks, err := encodeJSON(hooks)
	if err != nil {
		return nil, err
	}
	top["hooks"] = rawHooks
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	// Other tools write this file too: their strings keep their own characters
	// ("&&", "<", ">") instead of turning into \u escapes.
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(top); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// isJSONNull reports whether raw holds the JSON null value.
func isJSONNull(raw json.RawMessage) bool {
	return string(bytes.TrimSpace(raw)) == "null"
}

// encodeJSON encodes v without HTML escaping, so a string another tool wrote
// keeps its own characters when the document is written back.
func encodeJSON(v any) (json.RawMessage, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// writeSettingsFile writes data to path through a temp file in the same folder,
// an fsync and a rename: a crash leaves the old file or the new one, never a
// half file. A stray .settings.json.anjir2-* file can stay behind. Another
// program that edits the file between the read and the rename loses its edit:
// the last rename wins.
func writeSettingsFile(path string, data []byte, mode fs.FileMode) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".anjir2-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(mode); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
