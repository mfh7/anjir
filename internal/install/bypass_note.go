package install

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
)

// bypassKey is the Claude setting that records the one-time acceptance of
// --dangerously-skip-permissions; accepting the dialog writes it to the
// profile's settings.json.
const bypassKey = "skipDangerousModePermissionPrompt"

// OfferBypassNote is the bypass-mode step of install: it reads the settings of
// the Claude profile install targets and, when the acceptance is not recorded
// there, prints the command that records it. It writes nothing, on a dry run
// too, and it asks no question.
func OfferBypassNote(d Dirs, o Options, out io.Writer) {
	if o.Dest != "" || !PlansClaudeStep(o.Names, claudeTarget(d)) {
		return
	}
	home := claudeTarget(d)
	shown := ShellPath(filepath.Join(home, "settings.json"))
	accepted, err := bypassAccepted(filepath.Join(home, "settings.json"))
	switch {
	case err != nil:
		fmt.Fprintf(out, "note: Claude bypass-mode acceptance not checked (%s: %v)\n", shown, err)
	case accepted:
	default:
		fmt.Fprintf(out, "note: anjir2 starts Claude workers with --dangerously-skip-permissions. Claude asks once per profile to accept that mode, and a worker pane waits on that question. Accept it before your first run: %sclaude --dangerously-skip-permissions, answer 'Yes, I accept', then /exit.\n",
			EnvPrefix(d.claudePluginTarget()))
	}
}

// bypassAccepted reports whether the settings file at path records the
// acceptance. An absent file counts as {} and does not; a symlink is followed,
// so the setting is read where Claude writes it.
func bypassAccepted(path string) (bool, error) {
	_, _, data, err := readSettings(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			// A fresh profile has no settings file, and install writes none.
			return false, nil
		}
		return false, err
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return false, err
	}
	if top == nil {
		// A JSON null decodes into a nil map: the top level is not an object.
		return false, errors.New("the top level is not a JSON object")
	}
	raw, ok := top[bypassKey]
	return ok && isTrueJSON(raw), nil
}

// isTrueJSON reports whether raw holds the JSON true value: the acceptance is
// that value and nothing else.
func isTrueJSON(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("true"))
}
