package ctxmeter

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Synthetic transcript lines in the shape Claude Code writes.
const (
	promptA     = `{"type":"user","timestamp":"2026-11-12T12:53:30.000Z","isSidechain":false,"message":{"role":"user","content":"hello"}}`
	promptAt    = "2026-11-12T12:53:30Z"
	toolResult  = `{"type":"user","timestamp":"2026-11-12T12:54:00.000Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"x","content":"ok"}]}}`
	textArray   = `{"type":"user","timestamp":"2026-11-12T12:55:00.000Z","message":{"role":"user","content":[{"type":"text","text":"second"}]}}`
	metaRecord  = `{"type":"user","timestamp":"2026-11-12T12:56:00.000Z","isMeta":true,"message":{"role":"user","content":"<local-command-caveat>"}}`
	sideRecord  = `{"type":"user","timestamp":"2026-11-12T12:57:00.000Z","isSidechain":true,"message":{"role":"user","content":"sub-agent task"}}`
	assistantAt = `{"type":"assistant","timestamp":"2026-11-12T12:58:00.000Z","isSidechain":false,"message":{"role":"assistant","model":"claude-opus-5-5","content":[{"type":"text","text":"done"}],"usage":{"input_tokens":1}}}`
)

// TestLastUserPrompt covers each record kind: which ones count as a prompt
// and which do not.
func TestLastUserPrompt(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  string // RFC3339 time, or "" for the zero time
	}{
		{"string prompt", []string{promptA}, promptAt},
		{"tool result only is not a prompt", []string{promptA, toolResult}, promptAt},
		{"text block array is a prompt", []string{promptA, textArray}, "2026-11-12T12:55:00Z"},
		{"meta record is not a prompt", []string{promptA, metaRecord}, promptAt},
		{"sidechain record is not a prompt", []string{promptA, sideRecord}, promptAt},
		{"assistant records are not prompts", []string{promptA, assistantAt}, promptAt},
		{"last prompt in file order wins", []string{textArray, promptA}, promptAt},
		{"no prompt at all is the zero time", []string{toolResult, metaRecord, sideRecord, assistantAt}, ""},
		{"empty transcript is the zero time", nil, ""},
		{"empty string content is not a prompt", []string{`{"type":"user","timestamp":"2026-11-12T12:59:00.000Z","message":{"role":"user","content":""}}`}, ""},
		{"record without timestamp is skipped", []string{promptA, `{"type":"user","message":{"role":"user","content":"no time"}}`}, promptAt},
		{"record with bad timestamp is skipped", []string{promptA, `{"type":"user","timestamp":"yesterday","message":{"role":"user","content":"bad time"}}`}, promptAt},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := LastUserPrompt(writeTranscript(t, tc.lines...))
			if err != nil {
				t.Fatalf("LastUserPrompt: %v", err)
			}
			if tc.want == "" {
				if !got.IsZero() {
					t.Fatalf("LastUserPrompt = %v, want the zero time", got)
				}
				return
			}
			want, _ := time.Parse(time.RFC3339, tc.want)
			if !got.Equal(want) {
				t.Fatalf("LastUserPrompt = %v, want %v", got, want)
			}
		})
	}
}

// TestLastUserPromptPartialLastLineIgnored: a last line without a newline is
// the record being written; it is not read, even when it would be a prompt.
func TestLastUserPromptPartialLastLineIgnored(t *testing.T) {
	partial := `{"type":"user","timestamp":"2026-11-12T13:00:00.000Z","message":{"role":"user","content":"half`
	complete := `{"type":"user","timestamp":"2026-11-12T13:01:00.000Z","message":{"role":"user","content":"whole"}}`
	for _, last := range []string{partial, complete} {
		path := filepath.Join(t.TempDir(), "s.jsonl")
		if err := os.WriteFile(path, []byte(promptA+"\n"+last), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
		got, err := LastUserPrompt(path)
		if err != nil {
			t.Fatalf("LastUserPrompt: %v", err)
		}
		want, _ := time.Parse(time.RFC3339, promptAt)
		if !got.Equal(want) {
			t.Fatalf("LastUserPrompt = %v, want %v (last line without newline ignored)", got, want)
		}
	}
}

// TestLastUserPromptNotJSONIsUnreadable: a complete line that is not JSON is
// ErrUnreadable, as in LastUsage.
func TestLastUserPromptNotJSONIsUnreadable(t *testing.T) {
	_, err := LastUserPrompt(writeTranscript(t, promptA, "{not json", promptA))
	if !errors.Is(err, ErrUnreadable) {
		t.Fatalf("LastUserPrompt err = %v, want ErrUnreadable", err)
	}
}

// TestLastUserPromptMissingFile: a missing transcript is ErrNoTranscript.
func TestLastUserPromptMissingFile(t *testing.T) {
	_, err := LastUserPrompt(filepath.Join(t.TempDir(), "none.jsonl"))
	if !errors.Is(err, ErrNoTranscript) {
		t.Fatalf("LastUserPrompt err = %v, want ErrNoTranscript", err)
	}
}
