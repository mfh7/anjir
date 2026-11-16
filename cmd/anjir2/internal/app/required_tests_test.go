package app_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
)

// TestShowPrintsRequiredTests: anjir2 show prints the required-tests line under
// the tier lines.
func TestShowPrintsRequiredTests(t *testing.T) {
	a, _, repo := readyRepo(t)
	l := openLedger(t, repo)
	id, err := l.NewTask("Required", "one-shot", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AddEvent(id, "tier", "default: one session, requirement clear"); err != nil {
		t.Fatal(err)
	}
	if err := l.AddEvent(id, "required", "required tests: TestA, TestB"); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := a.Show(repo, id, &out); err != nil {
		t.Fatalf("Show: %v", err)
	}
	text := out.String()
	tier := strings.Index(text, "Tier reason:")
	required := strings.Index(text, "required tests: TestA, TestB")
	if required < 0 {
		t.Fatalf("Show output lacks the required-tests line:\n%s", text)
	}
	if tier < 0 || required < tier {
		t.Fatalf("required-tests line is not under the tier lines:\n%s", text)
	}
}

// TestRunRefusesMissingRequiredSectionAtStart: the refusal comes right after
// config.Load, before lane resolution or any pane work.
func TestRunRefusesMissingRequiredSectionAtStart(t *testing.T) {
	a, _, repo := readyRepo(t)
	_, err := a.Run(context.Background(), repo, flow.Request{Title: "Required", Prompt: "work", RequiredTests: []string{"TestA"}})
	if err == nil || !strings.Contains(err.Error(), "[required_tests]") {
		t.Fatalf("Run error = %v, want the [required_tests] refusal", err)
	}
	if strings.Contains(err.Error(), "no worker harness") {
		t.Fatalf("Run error = %v, want the section refusal before lane resolution", err)
	}
}
