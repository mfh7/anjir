package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/term"
	"github.com/mfh7/anjir/v2/internal/config"
)

// laneSeatRepo is seatPickRepo with the writer and reviewer seats set, so the
// keys reach the seat lanes step first, and spec-writer given lanes in the
// project file. It returns the repo and the project file's path.
func laneSeatRepo(t *testing.T, keys ...term.Input) (string, string) {
	t.Helper()
	repo, _ := seatPickRepo(t, keys...)
	for k, v := range map[string]string{"seat.code-writer.harness": "claude", "seat.code-writer.model": "opus",
		"seat.code-reviewer.harness": "pi", "seat.code-reviewer.model": "openai/gpt-6.2-sol"} {
		if err := app.New(app.Opts{}).Set(repo, k, v); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(repo, ".anjir2", "project.toml")
	appendProject(t, path, "\n[seats.spec-writer]\nlanes = [{ harness = \"claude\", model = \"opus\" }]\n")
	return repo, path
}

// appendProject adds text at the end of the project file at path.
func appendProject(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// runLaneLines runs init's lane offer without a terminal and returns its
// output.
func runLaneLines(t *testing.T, repo string) string {
	t.Helper()
	var out strings.Builder
	err := initHarnesses(t.Context(), app.New(app.Opts{}), repo, bufio.NewReader(strings.NewReader("")), &out,
		initLookPath, initRun, false)
	if err != nil {
		t.Fatalf("init = %v", err)
	}
	return out.String()
}

// TestInitPickSeatLanes: on a terminal init asks each seat outside the writer
// and reviewer roles that has no lanes in .anjir2/project.toml for lanes from
// the harnesses found and their models, one lane at a time until Esc, and
// writes the picks in order under [seats.<name>]. A seat with no pick, and
// every seat once the input ends, gets no entry and its later line; a seat
// with lanes, and the plan-only plan-writer, are not asked.
func TestInitPickSeatLanes(t *testing.T) {
	down, enter, esc := term.Input{Key: term.KeyDown}, term.Input{Key: term.KeyEnter}, term.Input{Key: term.KeyEsc}
	t.Run("ordered picks", func(t *testing.T) {
		repo, path := laneSeatRepo(t, down, enter, enter, enter, enter, down, enter, enter, esc, esc)
		out, err := runSeatPick(t, repo)
		if err != nil {
			t.Fatalf("init = %v:\n%q", err, out)
		}
		for _, want := range []string{
			"Manager seat lane 1: pick a harness (↑↓ move, Enter pick, Esc done)",
			"Manager seat lane 2: pick a harness",
			"pi/openai/gpt-6.2-sol is already a lane of seat manager\n",
			`[seats.manager] lanes = [{ harness = "pi", model = "openai/gpt-6.2-sol" }, { harness = "claude", model = "sonnet" }]` + "\n",
			laneLater("brief-writer") + "\n",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("output lacks %q:\n%q", want, out)
			}
		}
		for _, not := range []string{"Code-writer seat", "Spec-writer seat lane", "Plan-writer seat lane", laneLater("plan-writer"), laneLater("spec-writer"), laneLater("code-writer"), laneLater("code-reviewer")} {
			if strings.Contains(out, not) {
				t.Errorf("output holds %q:\n%q", not, out)
			}
		}
		p, err := config.Load(repo)
		if err != nil {
			t.Fatal(err)
		}
		s, _ := p.Seat("manager")
		want := []config.Lane{{Harness: "pi", Model: "openai/gpt-6.2-sol"}, {Harness: "claude", Model: "sonnet"}}
		if len(s.Order) != 2 || s.Order[0] != want[0] || s.Order[1] != want[1] {
			t.Errorf("manager lanes = %v; want %v", s.Order, want)
		}
		text, _ := os.ReadFile(path)
		if strings.Count(string(text), "lanes = ") != 2 {
			t.Errorf("project.toml holds other lanes than manager's and spec-writer's:\n%s", text)
		}
	})
	t.Run("esc writes nothing", func(t *testing.T) {
		repo, path := laneSeatRepo(t, esc)
		before, _ := os.ReadFile(path)
		out, err := runSeatPick(t, repo)
		if err != nil || !strings.Contains(out, laneLater("manager")+"\n") || !strings.Contains(out, laneLater("doc-reviewer")+"\n") {
			t.Fatalf("init = %v:\n%q", err, out)
		}
		// pick.Run draws before it reads, so a seat reached after the input
		// ended still shows its first harness list once, then its line.
		frame := "Doc-reviewer seat lane 1: pick a harness"
		if i := strings.Index(out, frame); i < 0 || strings.Count(out, frame) != 1 || i > strings.Index(out, laneLater("doc-reviewer")) {
			t.Errorf("want one %q frame before the doc-reviewer line:\n%q", frame, out)
		}
		if after, _ := os.ReadFile(path); string(after) != string(before) {
			t.Errorf("project.toml changed:\n%s", after)
		}
	})
}

// TestInitSeatLaneLinesWithoutTerminal: an init that asks nothing writes no
// lanes and prints the later line of each seat without lanes but the
// plan-only plan-writer, since anjir2 set stores no lanes list.
func TestInitSeatLaneLinesWithoutTerminal(t *testing.T) {
	repo, path := laneSeatRepo(t)
	before, _ := os.ReadFile(path)
	out := runLaneLines(t, repo)
	for _, seat := range []string{"manager", "architect", "doc-writer", "doc-reviewer", "brief-reviewer", "brief-writer"} {
		if !strings.Contains(out, laneLater(seat)+"\n") {
			t.Errorf("output lacks the line of %s:\n%s", seat, out)
		}
	}
	if strings.Contains(out, laneLater("spec-writer")) || strings.Contains(out, laneLater("plan-writer")) || strings.Contains(out, "pick a harness") {
		t.Errorf("output asks or names a seat with lanes:\n%s", out)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Errorf("project.toml changed:\n%s", after)
	}
}

// TestInitSeatLanesSpecRole: a writer or reviewer role seat that also fills
// the spec role is asked for lanes, since the spec lane falls back in them; the
// other role seat is not, on a terminal and without one.
func TestInitSeatLanesSpecRole(t *testing.T) {
	esc := term.Input{Key: term.KeyEsc}
	repo, path := laneSeatRepo(t, esc)
	appendProject(t, path, "\n[roles]\nspec = \"code-writer\"\n")
	out, err := runSeatPick(t, repo)
	if err != nil || !strings.Contains(out, "Code-writer seat lane 1: pick a harness") || strings.Contains(out, "Code-reviewer seat lane") {
		t.Errorf("init = %v; want code-writer asked, code-reviewer not:\n%q", err, out)
	}
	out = runLaneLines(t, repo)
	if !strings.Contains(out, laneLater("code-writer")+"\n") || strings.Contains(out, laneLater("code-reviewer")) {
		t.Errorf("want the code-writer line and no code-reviewer line:\n%s", out)
	}
}

// TestInitSeatLanesEmptyListKept: an explicit lanes = [] is the user's choice:
// init neither asks for that seat's lanes nor prints its line, on a terminal
// and without one, and the file stays as it is.
func TestInitSeatLanesEmptyListKept(t *testing.T) {
	esc := term.Input{Key: term.KeyEsc}
	repo, path := laneSeatRepo(t, esc)
	appendProject(t, path, "\n[seats.manager]\nlanes = []\n")
	before, _ := os.ReadFile(path)
	out, err := runSeatPick(t, repo)
	if err != nil || strings.Contains(out, "Manager seat lane") || strings.Contains(out, laneLater("manager")) || !strings.Contains(out, laneLater("architect")) {
		t.Errorf("init = %v; want manager neither asked nor named:\n%q", err, out)
	}
	out = runLaneLines(t, repo)
	if strings.Contains(out, laneLater("manager")) || !strings.Contains(out, laneLater("architect")) {
		t.Errorf("want no manager line:\n%s", out)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Errorf("project.toml changed:\n%s", after)
	}
}

// TestInitSeatLanesPlanOnlySkipped: the plan phase runs on the spec seat's
// lane (flow.Request.SpecLane), so no run reads a plan-only seat's lanes.
func TestInitSeatLanesPlanOnlySkipped(t *testing.T) {
	esc := term.Input{Key: term.KeyEsc}
	for _, c := range []struct{ plan, skipped, asked string }{
		{"manager", "manager", "plan-writer"},
		{"doc-writer", "", "doc-writer"},
	} {
		repo, path := laneSeatRepo(t, esc)
		appendProject(t, path, "\n[roles]\nplan = \""+c.plan+"\"\n")
		out, err := runSeatPick(t, repo)
		if err != nil || !strings.Contains(out, capitalize(c.asked)+" seat lane 1") || c.skipped != "" && strings.Contains(out, capitalize(c.skipped)+" seat lane") {
			t.Errorf("plan = %s: init = %v; want %s asked and %q not:\n%q", c.plan, err, c.asked, c.skipped, out)
		}
		out = runLaneLines(t, repo)
		if !strings.Contains(out, laneLater(c.asked)) || c.skipped != "" && strings.Contains(out, laneLater(c.skipped)) {
			t.Errorf("plan = %s: want the %s line and no %q line:\n%s", c.plan, c.asked, c.skipped, out)
		}
	}
}
