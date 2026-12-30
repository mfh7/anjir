package flow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow/internal/plan"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// Tests for the mutants of internal/flow that no test covered (coverage
// ticket S10): the switch cases of validateScope, the constants of the spec
// phase and the child request, readSpec, cutBytes and runBook.endAll.

// isolate points HOME and CLAUDE_CONFIG_DIR at temp directories.
func isolate(t *testing.T) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
}

// TestValidateScopeEmptyEntry: an empty entry is refused and a one-byte entry
// is not.
func TestValidateScopeEmptyEntry(t *testing.T) {
	isolate(t)
	if err := validateScope([]string{""}); err == nil || !strings.Contains(err.Error(), "empty path") {
		t.Errorf("validateScope of an empty entry = %v, want the empty path error", err)
	}
	if err := validateScope([]string{"a", "b"}); err != nil {
		t.Errorf("validateScope(a, b) = %v, want nil", err)
	}
}

// TestValidateScopeDriveQualified pins the drive-letter test: a letter at each
// edge of both ranges followed by ':' is refused, the bytes just outside the
// ranges, a one-byte entry and a non-colon second byte are not.
func TestValidateScopeDriveQualified(t *testing.T) {
	isolate(t)
	for _, p := range []string{"a:", "z:", "A:", "Z:", "m:x", "M:x", "c:foo"} {
		err := validateScope([]string{p})
		if err == nil || !strings.Contains(err.Error(), "drive-qualified") {
			t.Errorf("validateScope(%q) = %v, want the drive-qualified error", p, err)
		}
	}
	for _, p := range []string{"`:", "{:", "@:", "[:", "0:", "9:x", "a", "z", "Z", "ab", "a-:", "a;x", "zz:", "a/:"} {
		if err := validateScope([]string{p}); err != nil {
			t.Errorf("validateScope(%q) = %v, want nil", p, err)
		}
	}
}

// TestValidateScopeWholeRepository: "." and "./" name the whole repository, a
// name that merely contains a dot does not.
func TestValidateScopeWholeRepository(t *testing.T) {
	isolate(t)
	for _, p := range []string{".", "./", "./."} {
		err := validateScope([]string{p})
		if err == nil || !strings.Contains(err.Error(), "whole repository") {
			t.Errorf("validateScope(%q) = %v, want the whole repository error", p, err)
		}
	}
	for _, p := range []string{"a", ".a", "a.", "./a", "a/."} {
		if err := validateScope([]string{p}); err != nil {
			t.Errorf("validateScope(%q) = %v, want nil", p, err)
		}
	}
}

// TestSpecPhaseConstants pins the constants of the spec phase and of the
// start wait to their literal values.
func TestSpecPhaseConstants(t *testing.T) {
	isolate(t)
	if specPromptPath != ".anjir-plan/spec.md" {
		t.Errorf("specPromptPath = %q", specPromptPath)
	}
	if planPromptPath != ".anjir-plan/tickets.toml" {
		t.Errorf("planPromptPath = %q", planPromptPath)
	}
	if maxSpecBytes != 65536 {
		t.Errorf("maxSpecBytes = %d, want 65536", maxSpecBytes)
	}
	if childSpecBytes != 16384 {
		t.Errorf("childSpecBytes = %d, want 16384", childSpecBytes)
	}
	if defaultStartTimeout != 90*time.Second {
		t.Errorf("defaultStartTimeout = %v, want 90s", defaultStartTimeout)
	}
}

// TestStartTimeoutDefault: without a configured bound the start wait is the
// 90 s default, written as a literal here.
func TestStartTimeoutDefault(t *testing.T) {
	isolate(t)
	if got := (Deps{}).startTimeout(); got != 90*time.Second {
		t.Errorf("startTimeout() = %v, want 90s", got)
	}
}

// TestReadSpecBoundaries: 1 byte and exactly 65536 bytes are accepted, empty
// and 65537 bytes are refused.
func TestReadSpecBoundaries(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	for _, n := range []int{1, 65536} {
		got, err := readSpec(write("ok", []byte(strings.Repeat("a", n))))
		if err != nil || len(got) != n {
			t.Errorf("readSpec of %d bytes = %d bytes, %v; want accepted", n, len(got), err)
		}
	}
	if _, err := readSpec(write("empty", nil)); err == nil || err.Error() != "it is empty" {
		t.Errorf("readSpec of an empty file error = %v, want %q", err, "it is empty")
	}
	_, err := readSpec(write("big", []byte(strings.Repeat("a", 65537))))
	if err == nil || !strings.Contains(err.Error(), "it is 65537 bytes, the limit is 65536") {
		t.Errorf("readSpec of 65537 bytes error = %v, want the limit error", err)
	}
}

// TestCutBytesNeverSplitsARune: a cut inside a multi-byte rune moves back to
// the rune's start, a cut at a rune start stays, a short string is whole.
func TestCutBytesNeverSplitsARune(t *testing.T) {
	isolate(t)
	for _, tc := range []struct {
		s    string
		n    int
		want string
	}{
		{"héllo", 2, "h"},  // byte 2 is the middle of the two-byte e-acute
		{"héllo", 3, "hé"}, // byte 3 starts "l"
		{"héllo", 1, "h"},
		{"€x", 2, ""}, // inside a three-byte rune, back to 0
		{"€x", 3, "€"},
		{"abc", 3, "abc"},
		{"abc", 2, "ab"},
	} {
		if got := cutBytes(tc.s, tc.n); got != tc.want {
			t.Errorf("cutBytes(%q, %d) = %q, want %q", tc.s, tc.n, got, tc.want)
		}
	}
}

// TestChildPromptCutAtExactly16KiB: the spec in a child prompt is cut at
// 16384 bytes, written as a literal here.
func TestChildPromptCutAtExactly16KiB(t *testing.T) {
	isolate(t)
	spec := strings.Repeat("s", 16384) + "TAIL"
	req, err := childRequest("T-1", Request{Harness: "fake"}, config.Project{}, spec, plan.Ticket{ID: "a", Title: "A", Prompt: "do a"})
	if err != nil {
		t.Fatal(err)
	}
	want := "do a\n\n" + specContext + "\n" + strings.Repeat("s", 16384)
	if req.Prompt != want {
		t.Errorf("child prompt has %d bytes (tail kept: %v), want the spec cut at 16384", len(req.Prompt), strings.Contains(req.Prompt, "TAIL"))
	}
	short := strings.Repeat("s", 16384)
	req, err = childRequest("T-1", Request{Harness: "fake"}, config.Project{}, short, plan.Ticket{ID: "a", Title: "A", Prompt: "do a"})
	if err != nil {
		t.Fatal(err)
	}
	if req.Prompt != "do a\n\n"+specContext+"\n"+short {
		t.Errorf("a spec of exactly 16384 bytes is not carried whole")
	}
}

// TestEndAllEndsRunsLowestIDFirst: every open run fails to end on a closed
// ledger, and the joined errors name the runs in ascending id order.
func TestEndAllEndsRunsLowestIDFirst(t *testing.T) {
	isolate(t)
	runs := newRunBook(closedLedger(t))
	runs.open[3] = true
	runs.open[1] = true
	runs.open[2] = true
	err := runs.endAll("stopped", "boom")
	if err == nil {
		t.Fatal("endAll returned nil on a closed ledger")
	}
	msg := err.Error()
	i1, i2, i3 := strings.Index(msg, "end run 1:"), strings.Index(msg, "end run 2:"), strings.Index(msg, "end run 3:")
	if i1 < 0 || i2 < 0 || i3 < 0 || !(i1 < i2 && i2 < i3) {
		t.Errorf("endAll error = %q, want runs 1, 2, 3 in that order", msg)
	}
	if len(runs.open) != 0 {
		t.Errorf("open runs after endAll = %v, want none", runs.open)
	}
}

// TestPhaseAgentNotStartedEndsRunWithReason: both launches show no agent. The
// phase returns the plain reason (no end-run failure text), and the run ends
// stopped with reason agent-not-started.
func TestPhaseAgentNotStartedEndsRunWithReason(t *testing.T) {
	isolate(t)
	f := newSpecFixture(t)
	f.e.herdr.waitFails = func(int) error { return errors.New("herdr: agent_not_found") }
	err := f.e.deps.phaseAgent(context.Background(), f.st, &phasePanes{}, seatSpecWriter, "spec phase", "write it")
	want := "spec phase: agent did not start after relaunch: herdr: agent_not_found: agent did not start after relaunch: herdr: agent_not_found"
	if err == nil || err.Error() != want {
		t.Fatalf("phaseAgent error = %v, want %q", err, want)
	}
	runs, err := f.e.led.Runs(f.st.id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Status != "stopped" || runs[0].Reason.String != "agent-not-started" || !runs[0].EndedAt.Valid {
		t.Fatalf("runs = %+v, want one stopped with reason agent-not-started", runs)
	}
}

// TestPhaseAgentNotStartedReportsEndRunFailure: when the run cannot end, the
// failure is part of the error and the cause is not wrapped after it.
func TestPhaseAgentNotStartedReportsEndRunFailure(t *testing.T) {
	isolate(t)
	f := newSpecFixture(t)
	f.e.herdr.waitFails = func(n int) error {
		if n == 2 {
			if err := f.e.led.Close(); err != nil {
				t.Errorf("close the ledger: %v", err)
			}
		}
		return errors.New("herdr: agent_not_found")
	}
	err := f.e.deps.phaseAgent(context.Background(), f.st, &phasePanes{}, seatSpecWriter, "spec phase", "write it")
	if err == nil || !strings.HasPrefix(err.Error(), "spec phase: agent did not start after relaunch: herdr: agent_not_found: ") || strings.Count(err.Error(), "agent did not start after relaunch") != 1 {
		t.Fatalf("phaseAgent error = %v, want the reason followed by the end-run failure only", err)
	}
}
