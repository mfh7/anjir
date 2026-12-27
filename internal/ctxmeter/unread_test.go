package ctxmeter

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	unreadTS    = `"timestamp":"2026-11-12T12:53:30Z",`
	wrapRequest = "anjir2: your context is at 30% of the 1M manager window (default)."
	peerRecord  = `{"type":"user",` + unreadTS + `"isMeta":true,"turnOrigin":"peer","message":{"role":"user","content":"peer message"}}`
)

// textBlock returns one JSON text block holding s.
func textBlock(s string) string {
	b, _ := json.Marshal(s)
	return `{"type":"text","text":` + string(b) + `}`
}

// assistantRec returns one assistant record with the given top-level fields,
// stop_reason and text blocks.
func assistantRec(extra, stopReason string, blocks ...string) string {
	return `{"type":"assistant",` + extra + `"message":{"role":"assistant","stop_reason":"` + stopReason + `","content":[` + strings.Join(blocks, ",") + `]}}`
}

// report returns one finished assistant record holding a single text block.
func report(text string) string {
	return assistantRec("", "end_turn", textBlock(text))
}

// textPrompt returns one user prompt record holding text, with extra top-level
// fields such as `"promptSource":"system",`.
func textPrompt(text, extra string) string {
	b, _ := json.Marshal(text)
	return `{"type":"user",` + unreadTS + extra + `"message":{"role":"user","content":` + string(b) + `}}`
}

func TestUnansweredReportsTexts(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  []string
	}{
		{"report, peer message and report keep both texts", []string{report("first"), peerRecord, report("second")}, []string{"first", "second"}},
		{"last turn without a next prompt is kept", []string{report("last")}, []string{"last"}},
		{"tool_use is not a finished text", []string{assistantRec("", "tool_use", textBlock("work"))}, nil},
		{"blank text gives nothing", []string{assistantRec("", "end_turn", textBlock(" "), textBlock("\t\n"))}, nil},
		{"sidechain gives nothing", []string{assistantRec(`"isSidechain":true,`, "end_turn", textBlock("sub"))}, nil},
		{"API error gives nothing", []string{assistantRec(`"isApiErrorMessage":true,`, "end_turn", textBlock("err"))}, nil},
		{"two text blocks are joined with a newline", []string{assistantRec("", "end_turn", textBlock("one"), textBlock("two"))}, []string{"one\ntwo"}},
		{"wrap answer is left out", []string{report("before"), textPrompt(wrapRequest, ""), report("answer")}, []string{"before"}},
		{"two wrap requests keep the mark", []string{report("before"), textPrompt(wrapRequest, ""), textPrompt(wrapRequest, ""), report("answer")}, []string{"before"}},
		{"peer after wrap answer clears the mark", []string{report("before"), textPrompt(wrapRequest, ""), report("answer"), peerRecord, report("after")}, []string{"before", "after"}},
		{"file with no person keeps all texts", []string{report("one"), report("two")}, []string{"one", "two"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := UnansweredReports(writeTranscript(t, tc.lines...))
			if err != nil {
				t.Fatalf("UnansweredReports: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("UnansweredReports = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUnansweredReportsPersonFlag(t *testing.T) {
	tests := []struct {
		name   string
		lines  []string
		want   []string
		person bool
	}{
		{
			"only a /clear record empties the list and sets no flag",
			[]string{report("before"), textPrompt("<command-name>/clear</command-name>", ""), report("after")},
			[]string{"after"},
			false,
		},
		{
			"/clear with typed and peer lines sets no flag",
			[]string{
				report("before"),
				textPrompt("<command-name>/clear</command-name>", ""),
				textPrompt("anjir2: typed line", ""),
				textPrompt("peer message", `"turnOrigin":"peer",`),
				textPrompt("note", `"turnOrigin":"task_notification",`),
				report("after"),
			},
			[]string{"after"},
			false,
		},
		{
			"typed prompt sets the flag",
			[]string{report("before"), textPrompt("hello there", ""), report("after")},
			[]string{"after"},
			true,
		},
		{
			"another slash command sets the flag",
			[]string{report("before"), textPrompt("<command-name>/compact</command-name>", ""), report("after")},
			[]string{"after"},
			true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, person, err := UnansweredReports(writeTranscript(t, tc.lines...))
			if err != nil {
				t.Fatalf("UnansweredReports: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("UnansweredReports = %q, want %q", got, tc.want)
			}
			if person != tc.person {
				t.Fatalf("UnansweredReports person = %v, want %v", person, tc.person)
			}
		})
	}
}

func TestUnansweredReportsPerson(t *testing.T) {
	tests := []struct {
		name   string
		prompt string
		person bool
	}{
		{"plain text prompt is a person", textPrompt("hello there", ""), true},
		{"bare prompt with no fields is a person", textPrompt("no fields here", ""), true},
		{"slash clear command is a person", textPrompt("<command-name>/clear</command-name>", ""), true},
		{"promptSource system is not a person", textPrompt("note", `"promptSource":"system",`), false},
		{"turnOrigin peer is not a person", textPrompt("note", `"turnOrigin":"peer",`), false},
		{"turnOrigin task_notification is not a person", textPrompt("note", `"turnOrigin":"task_notification",`), false},
		{"anjir2 typed prefix is not a person", textPrompt("anjir2: typed line", ""), false},
		{"tag stripped then anjir2 prefix is not a person", textPrompt("[proj] anjir2: typed line", ""), false},
		{"bracket over 64 bytes is not stripped and is a person", textPrompt("["+strings.Repeat("a", 65)+"] hello", ""), true},
		{"local command output is not a person", textPrompt("<local-command-caveat>note", ""), false},
		{"restored goal is not a person", textPrompt("<command-name>/goal<condition>", ""), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := writeTranscript(t, report("before"), tc.prompt, report("after"))
			got, _, err := UnansweredReports(path)
			if err != nil {
				t.Fatalf("UnansweredReports: %v", err)
			}
			want := []string{"before", "after"}
			if tc.person {
				want = []string{"after"}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("UnansweredReports = %q, want %q", got, want)
			}
		})
	}
}

func TestUnansweredReportsErrors(t *testing.T) {
	t.Run("missing file is ErrNoTranscript", func(t *testing.T) {
		_, _, err := UnansweredReports(filepath.Join(t.TempDir(), "none.jsonl"))
		if !errors.Is(err, ErrNoTranscript) {
			t.Fatalf("UnansweredReports err = %v, want ErrNoTranscript", err)
		}
	})
	t.Run("full line that is not JSON is ErrUnreadable", func(t *testing.T) {
		path := writeTranscript(t, report("ok"), "{not json", report("after"))
		if _, _, err := UnansweredReports(path); !errors.Is(err, ErrUnreadable) {
			t.Fatalf("UnansweredReports err = %v, want ErrUnreadable", err)
		}
	})
	t.Run("last line without a newline is ignored", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "s.jsonl")
		body := report("kept") + "\n" + report("ignored")
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
		got, _, err := UnansweredReports(path)
		if err != nil {
			t.Fatalf("UnansweredReports: %v", err)
		}
		if want := []string{"kept"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("UnansweredReports = %q, want %q", got, want)
		}
	})
	t.Run("empty file is nil and no error", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "s.jsonl")
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
		got, _, err := UnansweredReports(path)
		if err != nil {
			t.Fatalf("UnansweredReports: %v", err)
		}
		if got != nil {
			t.Fatalf("UnansweredReports = %q, want nil", got)
		}
	})
}
