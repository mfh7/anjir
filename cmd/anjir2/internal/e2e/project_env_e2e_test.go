package e2e_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// recordingHerdr wraps fakeHerdr and records every tab create call.
type recordingHerdr struct {
	f    *fakeHerdr
	mu   sync.Mutex
	tabs [][]string
}

func (r *recordingHerdr) Run(ctx context.Context, args ...string) (string, error) {
	if len(args) >= 2 && args[0] == "tab" && args[1] == "create" {
		cp := append([]string(nil), args...)
		r.mu.Lock()
		r.tabs = append(r.tabs, cp)
		r.mu.Unlock()
	}
	return r.f.Run(ctx, args...)
}

func e2eShQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func hasEnvEntry(args []string, entry string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--env" && args[i+1] == entry {
			return true
		}
	}
	return false
}

func TestRunGivesProjectEnvToPanesAndTests(t *testing.T) {
	testenv.TempDir(t)
	skipUnlessTools(t)
	bin := buildBinary(t)
	repo := newFixture(t, `test "$PROJENV_MARKER" = from-table`)

	marker := filepath.Join(t.TempDir(), "required-marker")
	reqCmd := `test "$PROJENV_MARKER" = from-table || exit 1; printf '%s\n' {names} >> ` + e2eShQuote(marker) + `; printf 'PASS %s\n' {names}`
	body := fmt.Sprintf("\n[env]\nPROJENV_MARKER = \"from-table\"\n\n[required_tests]\ncmd = %q\npass = \"PASS {name}\"\n", reqCmd)
	path := filepath.Join(repo, ".anjir2", "project.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, []byte(body)...), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-m", "add env and required tests")

	f := &fakeHerdr{t: t, repo: repo, bin: bin, launch: "done", fix: "done", review: "looks right\nVERDICT: OK"}
	rec := &recordingHerdr{f: f}
	for _, kv := range [][2]string{{"seat.brief-reviewer.harness", "pi"}, {"seat.brief-reviewer.model", "brief-model"}} {
		if err := app.New(app.Opts{}).Set(repo, kv[0], kv[1]); err != nil {
			t.Fatalf("Set %s: %v", kv[0], err)
		}
	}
	t.Setenv("PROJENV_MARKER", "inherited")

	a := app.New(app.Opts{
		LookPath:          noHarness,
		SkipOverrideGuard: true,
		Herdr:             rec,
		HerdrBin:          "/nonexistent/anjir2-tests-must-not-run-herdr",
		HarnessOverrides:  filepath.Join(t.TempDir(), "no-overrides.toml"),
	})
	_, err = a.Run(context.Background(), repo, flow.Request{
		Title:         "add feature.txt",
		Prompt:        "write feature.txt containing done",
		Harness:       "claude",
		Tier:          flow.TierReviewed,
		TierReason:    "security",
		Reviewer:      flow.Lane{Harness: "pi", Model: "review-model"},
		RequiredTests: []string{"TestEnvMarker"},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := git(t, repo, "show", "main:feature.txt"); got != "done" {
		t.Errorf("feature.txt on main = %q, want done", got)
	}
	data, err = os.ReadFile(marker)
	if err != nil {
		t.Fatalf("read required marker: %v", err)
	}
	if !strings.Contains(string(data), "TestEnvMarker") {
		t.Errorf("required marker = %q, want it to hold TestEnvMarker", data)
	}
	rec.mu.Lock()
	tabs := append([][]string(nil), rec.tabs...)
	rec.mu.Unlock()
	if len(tabs) == 0 {
		t.Fatal("no tab create call was recorded")
	}
	for i, args := range tabs {
		if !hasEnvEntry(args, "PROJENV_MARKER=from-table") {
			t.Errorf("tab create call %d = %v, want --env PROJENV_MARKER=from-table", i, args)
		}
	}
}
