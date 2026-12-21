package app_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
)

func TestResolveTierForcedOverridesFacts(t *testing.T) {
	tier, reason, err := app.ResolveTier("one-shot", "security,data")
	if err != nil {
		t.Fatalf("ResolveTier: %v", err)
	}
	if tier != "one-shot" || reason != "set with --tier" {
		t.Fatalf("forced one-shot with security facts = %q, %q; want one-shot, set with --tier", tier, reason)
	}
}

func TestResolveTierSecurityFactIsReviewed(t *testing.T) {
	tier, reason, err := app.ResolveTier("", "security")
	if err != nil {
		t.Fatalf("ResolveTier: %v", err)
	}
	if tier != "reviewed" || reason != "security" {
		t.Fatalf("security fact = %q, %q; want reviewed, security", tier, reason)
	}
}

func TestResolveTierNoFactsIsOneShot(t *testing.T) {
	tier, reason, err := app.ResolveTier("", "")
	if err != nil {
		t.Fatalf("ResolveTier: %v", err)
	}
	if tier != "one-shot" || !strings.HasPrefix(reason, "default:") {
		t.Fatalf("no facts = %q, %q; want one-shot with the default reason", tier, reason)
	}
}

func TestResolveTierRejectsBadInput(t *testing.T) {
	cases := map[string][2]string{
		"unknown fact": {"", "securty"},
		"unknown tier": {"fast", ""},
	}
	for name, c := range cases {
		if _, _, err := app.ResolveTier(c[0], c[1]); err == nil {
			t.Errorf("%s: ResolveTier(%q, %q) accepted", name, c[0], c[1])
		}
	}
}

// TestResolveTierUnknownValueNamesTheThreeTiers: an unknown --tier is refused
// with a message listing all three tiers, so the user knows spec is possible.
func TestResolveTierUnknownValueNamesTheThreeTiers(t *testing.T) {
	_, _, err := app.ResolveTier("fast", "")
	if err == nil {
		t.Fatal(`ResolveTier("fast", "") accepted`)
	}
	for _, want := range []string{"one-shot", "reviewed", "spec"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to name %q", err, want)
		}
	}
}

// TestResolveTierSpecForced: --tier spec is a forced tier, and it wins over the
// facts like the other forced tiers.
func TestResolveTierSpecForced(t *testing.T) {
	tier, reason, err := app.ResolveTier("spec", "security")
	if err != nil {
		t.Fatalf("ResolveTier: %v", err)
	}
	if tier != "spec" || reason != "set with --tier" {
		t.Fatalf("forced spec with security fact = %q, %q; want spec, set with --tier", tier, reason)
	}
}

// TestResolveTierSpecFromTheMultiSessionFact: the multi-session fact decides the
// spec tier through tier.Decide, with its reason, and no error.
func TestResolveTierSpecFromTheMultiSessionFact(t *testing.T) {
	tier, reason, err := app.ResolveTier("", "multi-session")
	if err != nil {
		t.Fatalf("ResolveTier: %v", err)
	}
	if tier != "spec" {
		t.Fatalf("multi-session fact = %q, want spec", tier)
	}
	if reason == "" {
		t.Fatal("multi-session fact: empty reason")
	}
}

// TestResolveTierForcedReasonIsNeutral: a tier given with --tier records the
// neutral reason "set with --tier" (how the tier was chosen, not who chose it),
// even when a fact would raise the tier. A tier from facts alone keeps its
// facts-based reason: TestResolveTierSecurityFactIsReviewed pins "security".
func TestResolveTierForcedReasonIsNeutral(t *testing.T) {
	tier, reason, err := app.ResolveTier("one-shot", "security")
	if err != nil {
		t.Fatalf("ResolveTier: %v", err)
	}
	if tier != "one-shot" || reason != "set with --tier" {
		t.Fatalf("forced one-shot with security fact = %q, %q; want one-shot, set with --tier", tier, reason)
	}
}

// allowSpecTier puts spec_tier = true at the top of repo's project.toml,
// before any table, and commits it, so a spec-tier run or continue passes the
// spec-tier gate.
func allowSpecTier(t *testing.T, repo string) {
	t.Helper()
	path := filepath.Join(repo, ".anjir2", "project.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append([]byte("spec_tier = true\n"), data...), 0o644); err != nil {
		t.Fatal(err)
	}
	commitAll(t, repo, "spec tier on")
}

// specRequest builds the request the run command line builds for a spec tier:
// forced names whether --tier spec or only the multi-session fact chose it.
func specRequest(t *testing.T, forced bool) flow.Request {
	t.Helper()
	var tier, reason string
	var err error
	if forced {
		tier, reason, err = app.ResolveTier("spec", "")
	} else {
		tier, reason, err = app.ResolveTier("", "multi-session")
	}
	if err != nil {
		t.Fatalf("ResolveTier: %v", err)
	}
	return flow.Request{
		Title: "Build it", Prompt: "build it", Harness: "pi", Model: "m2",
		Tier: tier, TierForced: forced, TierReason: reason,
		Reviewer: flow.Lane{Harness: "codex", Model: "rev"},
	}
}

// TestRunRefusesSpecTierWhenKeyOff: a run whose tier is the forced spec tier
// is refused while spec_tier is off, before any quota read, task or pane.
func TestRunRefusesSpecTierWhenKeyOff(t *testing.T) {
	marked := filepath.Join(t.TempDir(), "quota-read")
	var stderr bytes.Buffer
	a, f, repo := rosterRepo(t, quotaScript(t, fmt.Sprintf("touch %q; echo 0", marked)), rosterLane("pi", "m2"), &stderr)
	_, err := a.Run(context.Background(), repo, specRequest(t, true))
	if err == nil {
		t.Fatal("Run on the spec tier with spec_tier off succeeded")
	}
	want := "run: --tier spec asks for the spec tier, which is off; set spec_tier = true in .anjir2/project.toml to use the spec tier"
	if err.Error() != want {
		t.Fatalf("Run error = %q, want %q", err.Error(), want)
	}
	if _, err := os.Stat(marked); !os.IsNotExist(err) {
		t.Errorf("refused run read the quota (sh stat: %v)", err)
	}
	if n := sizeTaskCount(t, repo); n != 0 {
		t.Errorf("refused run left %d tasks, want none", n)
	}
	if f.runCmd != "" {
		t.Errorf("refused run started a pane: %q", f.runCmd)
	}
}

// TestRunRefusesSpecTierFactWhenKeyOff: the multi-session fact resolves the
// spec tier and is refused while spec_tier is off, naming that fact and the
// cure, never silently downgrading to another tier.
func TestRunRefusesSpecTierFactWhenKeyOff(t *testing.T) {
	marked := filepath.Join(t.TempDir(), "quota-read")
	var stderr bytes.Buffer
	a, f, repo := rosterRepo(t, quotaScript(t, fmt.Sprintf("touch %q; echo 0", marked)), rosterLane("pi", "m2"), &stderr)
	_, err := a.Run(context.Background(), repo, specRequest(t, false))
	if err == nil {
		t.Fatal("Run with the multi-session fact and spec_tier off succeeded")
	}
	want := "run: the multi-session fact asks for the spec tier, which is off; set spec_tier = true in .anjir2/project.toml to use the spec tier"
	if err.Error() != want {
		t.Fatalf("Run error = %q, want %q", err.Error(), want)
	}
	if _, err := os.Stat(marked); !os.IsNotExist(err) {
		t.Errorf("refused run read the quota (sh stat: %v)", err)
	}
	if n := sizeTaskCount(t, repo); n != 0 {
		t.Errorf("refused run left %d tasks, want none", n)
	}
	if f.runCmd != "" {
		t.Errorf("refused run started a pane: %q", f.runCmd)
	}
}

// TestRunAllowsSpecTierWhenKeyOn: with spec_tier = true a spec-tier run
// passes the gate and stores its task on the spec tier, forced by --tier spec
// or by the multi-session fact, as before the key.
func TestRunAllowsSpecTierWhenKeyOn(t *testing.T) {
	for _, forced := range []bool{true, false} {
		t.Run(fmt.Sprintf("forced %v", forced), func(t *testing.T) {
			a, f, repo := readyRepo(t)
			allowSpecTier(t, repo)
			f.onRun = briefAndWorker(t, a, repo, "the brief is unclear\nVERDICT: blocking: the brief is unclear")
			id, err := a.Run(context.Background(), repo, specRequest(t, forced))
			if err != nil && strings.Contains(err.Error(), "spec_tier") {
				t.Fatalf("Run error = %v, want the gate to allow the spec tier", err)
			}
			task, err := openLedger(t, repo).Task(id)
			if err != nil {
				t.Fatalf("Task(%q): %v", id, err)
			}
			if task.Tier != flow.TierSpec {
				t.Fatalf("task tier = %q, want %q", task.Tier, flow.TierSpec)
			}
		})
	}
}

// TestRunRefusesSeatSpecTierWhenKeyOff: a writer seat whose minimum tier is
// spec raises a one-shot run to the spec tier; while spec_tier is off the run
// is refused naming that seat, before any quota read, task or pane.
func TestRunRefusesSeatSpecTierWhenKeyOff(t *testing.T) {
	marked := filepath.Join(t.TempDir(), "quota-read")
	var stderr bytes.Buffer
	seat := "\n[seats.doc-writer]\ntier = \"spec\"\n"
	a, f, repo := rosterRepo(t, quotaScript(t, fmt.Sprintf("touch %q; echo 0", marked)), rosterLane("pi", "m2")+seat, &stderr)
	tier, reason, err := app.ResolveTier("", "")
	if err != nil {
		t.Fatalf("ResolveTier: %v", err)
	}
	req := flow.Request{
		Title: "Write it", Prompt: "write it", Harness: "pi", Model: "m2",
		Tier: tier, TierReason: reason, Seat: "doc-writer",
		Reviewer: flow.Lane{Harness: "codex", Model: "rev"},
	}
	_, err = a.Run(context.Background(), repo, req)
	if err == nil {
		t.Fatal("Run raised to the spec tier by a seat with spec_tier off succeeded")
	}
	want := "run: seat doc-writer needs at least the spec tier, which is off; set spec_tier = true in .anjir2/project.toml to use the spec tier"
	if err.Error() != want {
		t.Fatalf("Run error = %q, want %q", err.Error(), want)
	}
	if _, err := os.Stat(marked); !os.IsNotExist(err) {
		t.Errorf("refused run read the quota (sh stat: %v)", err)
	}
	if n := sizeTaskCount(t, repo); n != 0 {
		t.Errorf("refused run left %d tasks, want none", n)
	}
	if f.runCmd != "" {
		t.Errorf("refused run started a pane: %q", f.runCmd)
	}
}
