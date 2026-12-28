package harness_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/harness"
)

func defaults(t *testing.T) map[string]harness.Harness {
	t.Helper()
	table, err := harness.Load("")
	if err != nil {
		t.Fatalf("Load(\"\") error: %v", err)
	}
	return table
}

func TestDefaultHarnessesExactArgv(t *testing.T) {
	table := defaults(t)
	opts := harness.Opts{Model: "m1", Effort: "high", Prompt: "do it"}
	tests := []struct {
		name string
		want []string
	}{
		{"claude", []string{"claude", "--dangerously-skip-permissions", "--model", "m1", "--effort", "high", "do it"}},
		{"codex", []string{"codex", "--dangerously-bypass-approvals-and-sandbox", "-m", "m1", "-c", "model_reasoning_effort=high", "do it"}},
		{"omp", []string{"omp", "--model=m1", "--thinking=high", "do it"}},
		{"pi", []string{"pi", "--model", "m1", "--thinking", "high", "--", "do it"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, ok := table[tt.name]
			if !ok {
				t.Fatalf("no harness %q in defaults", tt.name)
			}
			got, err := harness.Build(h, opts)
			if err != nil {
				t.Fatalf("Build error: %v", err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("argv = %q, want %q", got, tt.want)
			}
		})
	}

	t.Run("opencode", func(t *testing.T) {
		h := table["opencode"]
		got, err := harness.Build(h, harness.Opts{Prompt: "do it"})
		if err != nil {
			t.Fatalf("Build error: %v", err)
		}
		want := []string{"opencode", "--auto", "--prompt", "do it"}
		if !slices.Equal(got, want) {
			t.Errorf("argv = %q, want %q", got, want)
		}
	})
}

func TestBuildOmitsEmptyModelAndEffort(t *testing.T) {
	table := defaults(t)
	tests := []struct {
		name string
		want []string
	}{
		{"claude", []string{"claude", "--dangerously-skip-permissions", "hi"}},
		{"codex", []string{"codex", "--dangerously-bypass-approvals-and-sandbox", "hi"}},
		{"omp", []string{"omp", "hi"}},
		{"pi", []string{"pi", "--", "hi"}},
		{"opencode", []string{"opencode", "--auto", "--prompt", "hi"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := harness.Build(table[tt.name], harness.Opts{Prompt: "hi"})
			if err != nil {
				t.Fatalf("Build error: %v", err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("argv = %q, want %q", got, tt.want)
			}
		})
	}

	t.Run("effort only", func(t *testing.T) {
		got, err := harness.Build(table["claude"], harness.Opts{Effort: "low", Prompt: "hi"})
		if err != nil {
			t.Fatalf("Build error: %v", err)
		}
		want := []string{"claude", "--dangerously-skip-permissions", "--effort", "low", "hi"}
		if !slices.Equal(got, want) {
			t.Errorf("argv = %q, want %q", got, want)
		}
	})
}

func TestBuildPromptIsOneVerbatimArgument(t *testing.T) {
	prompt := "say \"hi\" 'there'\nline two\n  --not-a-flag {model} {effort} $HOME\\n"
	table := defaults(t)
	for _, name := range []string{"claude", "codex", "omp", "pi", "opencode"} {
		t.Run(name, func(t *testing.T) {
			opts := harness.Opts{Model: "m", Prompt: prompt}
			if name == "opencode" {
				opts.Model = "" // opencode takes no model in the default table
			}
			got, err := harness.Build(table[name], opts)
			if err != nil {
				t.Fatalf("Build error: %v", err)
			}
			if last := got[len(got)-1]; last != prompt {
				t.Errorf("last argv element = %q, want the prompt unchanged", last)
			}
			if n := strings.Count(strings.Join(got, "\x00"), prompt); n != 1 {
				t.Errorf("prompt appears %d times in argv, want 1", n)
			}
		})
	}
}

func TestBuildErrors(t *testing.T) {
	table := defaults(t)
	tests := []struct {
		name    string
		h       harness.Harness
		opts    harness.Opts
		wantErr string
	}{
		{"empty prompt", table["claude"], harness.Opts{Model: "m"}, "prompt is empty"},
		{"model without model args", table["opencode"], harness.Opts{Model: "m", Prompt: "p"}, "takes no model"},
		{"effort without effort args", table["opencode"], harness.Opts{Effort: "high", Prompt: "p"}, "takes no effort"},
		{"unknown placeholder", harness.Harness{Name: "x", Cmd: "x", Args: []string{"{foo}"}, PromptArgs: []string{"{prompt}"}},
			harness.Opts{Prompt: "p"}, "unknown placeholder {foo}"},
		{"empty placeholder", harness.Harness{Name: "x", Cmd: "x", Args: []string{"{}"}, PromptArgs: []string{"{prompt}"}},
			harness.Opts{Prompt: "p"}, "unknown placeholder {}"},
		{"unknown placeholder in unused group", harness.Harness{Name: "x", Cmd: "x", ModelArgs: []string{"--m", "{bad}"}, PromptArgs: []string{"{prompt}"}},
			harness.Opts{Prompt: "p"}, "unknown placeholder {bad}"},
		{"unclosed placeholder", harness.Harness{Name: "x", Cmd: "x", Args: []string{"{model"}, PromptArgs: []string{"{prompt}"}},
			harness.Opts{Prompt: "p"}, "unclosed placeholder"},
		{"no prompt placeholder", harness.Harness{Name: "x", Cmd: "x", PromptArgs: []string{"hi"}},
			harness.Opts{Prompt: "p"}, "prompt_args has no {prompt}"},
		{"empty cmd", harness.Harness{Name: "x", PromptArgs: []string{"{prompt}"}},
			harness.Opts{Prompt: "p"}, "cmd is empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := harness.Build(tt.h, tt.opts)
			if err == nil {
				t.Fatalf("expected error containing %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func writeOverride(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "harnesses.toml")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write override: %v", err)
	}
	return path
}

func TestLoadMissingOverrideUsesDefaults(t *testing.T) {
	want := defaults(t)
	got, err := harness.Load(filepath.Join(t.TempDir(), "absent.toml"))
	if err != nil {
		t.Fatalf("Load error for missing file: %v", err)
	}
	if len(got) != len(want) {
		t.Errorf("got %d harnesses, want %d", len(got), len(want))
	}
	for _, name := range []string{"claude", "codex", "omp", "pi", "opencode"} {
		if _, ok := got[name]; !ok {
			t.Errorf("default harness %q missing", name)
		}
	}
}

// TestLoadOverrideReadFailure pins the read-error branch: a directory as the
// override path fails with a read error, not ErrNotExist, so Load must report
// it instead of silently standing on the defaults.
func TestLoadOverrideReadFailure(t *testing.T) {
	_, err := harness.Load(t.TempDir())
	if err == nil {
		t.Fatal("expected an error when the override path is a directory")
	}
	if !strings.Contains(err.Error(), "read harness overrides") {
		t.Errorf("error = %v, want it to contain %q", err, "read harness overrides")
	}
}

func TestLoadMergesOverrides(t *testing.T) {
	path := writeOverride(t, `
[claude]
args = ["--verbose"]

[mycli]
cmd = "mycli"
model_args = ["--model", "{model}"]
prompt_args = ["{prompt}"]
`)
	table, err := harness.Load(path)
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}

	claude := table["claude"]
	if !slices.Equal(claude.Args, []string{"--verbose"}) {
		t.Errorf("claude.Args = %q, want the override", claude.Args)
	}
	if claude.Cmd != "claude" || !slices.Equal(claude.ModelArgs, []string{"--model", "{model}"}) {
		t.Errorf("claude keys not in the override changed: %+v", claude)
	}
	if claude.Name != "claude" {
		t.Errorf("claude.Name = %q", claude.Name)
	}

	mycli, ok := table["mycli"]
	if !ok {
		t.Fatal("new harness mycli missing")
	}
	got, err := harness.Build(mycli, harness.Opts{Model: "q", Prompt: "p"})
	if err != nil {
		t.Fatalf("Build mycli error: %v", err)
	}
	if want := []string{"mycli", "--model", "q", "p"}; !slices.Equal(got, want) {
		t.Errorf("mycli argv = %q, want %q", got, want)
	}
}

func TestLoadRejectsBadOverrides(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{"unknown key", "[claude]\nargz = [\"x\"]\n", "unknown key"},
		{"unknown placeholder", "[claude]\nargs = [\"{nope}\"]\n", "unknown placeholder {nope}"},
		{"new harness without cmd", "[newone]\nprompt_args = [\"{prompt}\"]\n", "cmd is empty"},
		{"new harness without prompt", "[newone]\ncmd = \"x\"\n", "prompt_args has no {prompt}"},
		{"malformed toml", "[claude\n", "parse"},
		{"unknown kind", "[pi-b]\ncmd = \"x\"\nprompt_args = [\"{prompt}\"]\nkind = \"nope\"\n",
			`harness "pi-b": kind "nope" is not a built-in harness (built-in: claude, codex, omp, opencode, pi)`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := harness.Load(writeOverride(t, tt.content))
			if err == nil {
				t.Fatalf("expected error containing %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

// TestSessionArgs: an id of the caller's goes before the prompt, for claude, pi
// and a harness of their kind that sets no session_args of its own; an override
// can turn it off, and a harness without the args ignores the id.
func TestSessionArgs(t *testing.T) {
	table, err := harness.Load(writeOverride(t, `
[pi-b]
cmd = "pi-b"
prompt_args = ["--", "{prompt}"]
kind = "pi"

[pi-old]
cmd = "pi-old"
session_args = []
prompt_args = ["{prompt}"]
kind = "pi"
`))
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}
	for name, want := range map[string][]string{
		"claude": {"claude", "--dangerously-skip-permissions", "--session-id", "id-1", "p"},
		"pi":     {"pi", "--session-id", "id-1", "--", "p"},
		"pi-b":   {"pi-b", "--session-id", "id-1", "--", "p"},
		"pi-old": {"pi-old", "p"},
		"codex":  {"codex", "--dangerously-bypass-approvals-and-sandbox", "p"},
	} {
		got, err := harness.Build(table[name], harness.Opts{Session: "id-1", Prompt: "p"})
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: argv = %q, %v; want %q", name, got, err, want)
		}
	}

	// The kind's own override counts, whichever table the load reads first.
	override := writeOverride(t, `
[pi]
session_args = []

[pi-b]
cmd = "pi-b"
prompt_args = ["--", "{prompt}"]
kind = "pi"
`)
	for range 50 {
		table, err := harness.Load(override)
		if err != nil {
			t.Fatalf("Load error: %v", err)
		}
		if got := table["pi-b"].SessionArgs; len(got) != 0 {
			t.Fatalf("pi-b.SessionArgs = %q, want none, as its kind has", got)
		}
	}
}

// TestLoadHarnessKind: a built-in harness is its own kind, an override keeps
// it, a new table takes the kind it names, and a new table without kind has
// none, so KindOf gives its own name.
func TestLoadHarnessKind(t *testing.T) {
	table, err := harness.Load(writeOverride(t, `
[pi]
cmd = "/opt/pi"

[pi-b]
cmd = "/opt/pi-b"
prompt_args = ["--", "{prompt}"]
kind = "pi"

[mycli]
cmd = "mycli"
prompt_args = ["{prompt}"]
`))
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}
	for _, name := range []string{"claude", "codex", "omp", "opencode", "pi"} {
		if got := table[name].Kind; got != name {
			t.Errorf("%s.Kind = %q, want %q", name, got, name)
		}
	}
	if got := table["pi-b"].Kind; got != "pi" {
		t.Errorf("pi-b.Kind = %q, want pi", got)
	}
	if got := table["mycli"].Kind; got != "" {
		t.Errorf("mycli.Kind = %q, want empty", got)
	}
	for _, tc := range []struct{ name, want string }{{"pi-b", "pi"}, {"pi", "pi"}, {"mycli", "mycli"}, {"absent", "absent"}} {
		if got := harness.KindOf(table, tc.name); got != tc.want {
			t.Errorf("KindOf(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
	if got := harness.KindOf(nil, "pi-b"); got != "pi-b" {
		t.Errorf("KindOf(nil, pi-b) = %q, want pi-b", got)
	}
}
