package config_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// TestInitAsksAgain: a blank answer to the test command question is asked
// again, at most three times in all, with "A test command is needed." before
// the question; an ask error, the end of input included, stops at once; no
// file is written unless an answer has a command.
func TestInitAsksAgain(t *testing.T) {
	const q = "Enter test command (e.g., 'go test ./...', 'npm test', 'pytest'): "
	const again = "A test command is needed. " + q
	const noCmd = "no test command given; nothing written: run anjir2 init again and enter the command that runs this repository's tests"
	type reply struct {
		text string
		err  error
	}
	for _, tc := range []struct {
		name    string
		replies []reply
		prompts []string
		wantCmd string
		wantErr string
	}{
		{"blank then a command", []reply{{"", nil}, {" make test ", nil}}, []string{q, again}, "make test", ""},
		{"blank twice then a command", []reply{{"", nil}, {"  ", nil}, {"pytest", nil}}, []string{q, again, again}, "pytest", ""},
		{"three blanks", []reply{{"", nil}, {"", nil}, {"", nil}}, []string{q, again, again}, "", noCmd},
		{"blank then end of input", []reply{{"", nil}, {"", io.EOF}}, []string{q, again}, "", "failed to get test command: EOF"},
		{"end of input at once", []reply{{"", io.EOF}}, []string{q}, "", "failed to get test command: EOF"},
		{"read error", []reply{{"", errors.New("boom")}}, []string{q}, "", "failed to get test command: boom"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			var prompts []string
			ask := func(prompt string) (string, error) {
				prompts = append(prompts, prompt)
				if len(prompts) > len(tc.replies) {
					t.Fatalf("asked %d times, want at most %d", len(prompts), len(tc.replies))
				}
				r := tc.replies[len(prompts)-1]
				return r.text, r.err
			}
			p, err := config.Init(dir, ask)
			if !slices.Equal(prompts, tc.prompts) {
				t.Errorf("prompts = %q, want %q", prompts, tc.prompts)
			}
			_, statErr := os.Stat(filepath.Join(dir, ".anjir2", "project.toml"))
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Errorf("Init error = %v, want %q", err, tc.wantErr)
				}
				if !os.IsNotExist(statErr) {
					t.Errorf("project.toml stat error = %v, want not exist", statErr)
				}
				return
			}
			if err != nil || p.TestCmd != tc.wantCmd {
				t.Errorf("Init = %q, %v; want %q", p.TestCmd, err, tc.wantCmd)
			}
			if l, err := config.Load(dir); err != nil || l.TestCmd != tc.wantCmd {
				t.Errorf("Load = %q, %v; want %q", l.TestCmd, err, tc.wantCmd)
			}
		})
	}
}

// TestInitKeepsFileWrittenWhileAsking: when project.toml appears while init is
// asking (another anjir2 init), init keeps that file byte for byte, writes
// nothing and says so.
func TestInitKeepsFileWrittenWhileAsking(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".anjir2", "project.toml")
	const other = "test_cmd = \"other run\"\n"
	ask := func(string) (string, error) {
		if err := os.WriteFile(path, []byte(other), 0o644); err != nil {
			t.Fatal(err)
		}
		return "make test", nil
	}
	_, err := config.Init(dir, ask)
	want := path + " was written while init was asking, perhaps by another anjir2 init; it is kept and this run wrote nothing"
	if err == nil || err.Error() != want {
		t.Errorf("Init error = %v, want %q", err, want)
	}
	if got, rerr := os.ReadFile(path); rerr != nil || string(got) != other {
		t.Errorf("project.toml = %q, %v; want %q", got, rerr, other)
	}
}
