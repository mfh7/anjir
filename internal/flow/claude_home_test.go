package flow

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/harness"
)

func TestWithWriterScratchClaudeHome(t *testing.T) {
	agent := []string{"claude", "--model", "m", "prompt text"}
	cases := []struct {
		name, harness, home string
		want                []string
	}{
		{"claude set", "claude", "/p/home", []string{"env", "TMPDIR=/s", "CLAUDE_CONFIG_DIR=/p/home", "claude", "--model", "m", "prompt text"}},
		{"claude empty", "claude", "", []string{"env", "TMPDIR=/s", "claude", "--model", "m", "prompt text"}},
		{"claude spaces", "claude", "/p/my home/x y", []string{"env", "TMPDIR=/s", "CLAUDE_CONFIG_DIR=/p/my home/x y", "claude", "--model", "m", "prompt text"}},
		{"pi set", "pi", "/p/home", []string{"env", "TMPDIR=/s", "claude", "--model", "m", "prompt text"}},
		{"opencode set", "opencode", "/p/home", []string{"env", "TMPDIR=/s", "claude", "--model", "m", "prompt text"}},
		{"codex set", "codex", "/p/home", []string{"env", "TMPDIR=/s", "claude", "--model", "m", "prompt text"}},
		{"omp set", "omp", "/p/home", []string{"env", "TMPDIR=/s", "claude", "--model", "m", "prompt text"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := withWriterScratch(agent, "/s", c.harness, c.home)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("argv = %q, want %q", got, c.want)
			}
		})
	}
}

// claudeEnv is newEnv with a harness named claude.
func claudeEnv(t *testing.T) env {
	e := newEnv(t)
	e.deps.Harnesses["claude"] = harness.Harness{Name: "claude", Cmd: "fake-claude", PromptArgs: []string{"--prompt", "{prompt}"}}
	return e
}

func TestWriterLaunchCarriesClaudeConfigDir(t *testing.T) {
	e := claudeEnv(t)
	e.herdr.onRun = e.workerReports("did it")
	home := "/profiles/my claude home"
	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "claude", WriterClaudeHome: home})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	argv := e.herdr.argvs[0]
	want := []string{"env", "TMPDIR=" + wantScratchDir(e, id), "CLAUDE_CONFIG_DIR=" + home, "fake-claude"}
	if len(argv) < len(want) || !reflect.DeepEqual(argv[:len(want)], want) {
		t.Fatalf("argv = %q, want prefix %q", argv, want)
	}
}

func TestWriterLaunchWithoutClaudeHomeIsUnchanged(t *testing.T) {
	for _, home := range []string{""} {
		e := claudeEnv(t)
		e.herdr.onRun = e.workerReports("did it")
		if _, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "claude", WriterClaudeHome: home}); err != nil {
			t.Fatalf("Run: %v", err)
		}
		argv := e.herdr.argvs[0]
		if argv[0] != "env" || !strings.HasPrefix(argv[1], "TMPDIR=") || argv[2] != "fake-claude" {
			t.Fatalf("argv = %q, want env TMPDIR=... fake-claude", argv)
		}
	}
}

func TestWriterLaunchNonClaudeHarnessGetsNoVariable(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did it")
	if _, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake", WriterClaudeHome: "/p/home"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, a := range e.herdr.argvs[0] {
		if strings.HasPrefix(a, "CLAUDE_CONFIG_DIR=") {
			t.Fatalf("a non-claude writer got %q: %q", a, e.herdr.argvs[0])
		}
	}
}

func TestRelaunchKeepsClaudeConfigDir(t *testing.T) {
	e := claudeEnv(t)
	e.deps.WorkerTimeout = 50 * time.Millisecond
	e.herdr.waitFails = func(n int) error {
		if n == 1 {
			return errors.New("herdr: agent_not_found")
		}
		return nil
	}
	fileReport := e.workerReports("did it")
	launches := 0
	e.herdr.onRun = func(dir string, argv []string) {
		launches++
		if launches == 2 {
			fileReport(dir, argv)
		}
	}
	if _, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "claude", WriterClaudeHome: "/p/h"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(e.herdr.argvs) != 2 {
		t.Fatalf("launches = %d, want 2", len(e.herdr.argvs))
	}
	if !reflect.DeepEqual(e.herdr.argvs[0], e.herdr.argvs[1]) {
		t.Fatalf("relaunch argv %q differs from the first %q", e.herdr.argvs[1], e.herdr.argvs[0])
	}
	if e.herdr.argvs[1][2] != "CLAUDE_CONFIG_DIR=/p/h" {
		t.Fatalf("relaunch argv lacks the variable: %q", e.herdr.argvs[1])
	}
}
