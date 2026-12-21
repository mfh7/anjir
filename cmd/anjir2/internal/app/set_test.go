package app_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// setRepo returns a repository whose project defines one actor, Sule.
func setRepo(t *testing.T) (*app.App, string) {
	t.Helper()
	a, _, repo := rosterRepo(t, "", rosterLane("pi", "m2")+
		"\n[[actors]]\nname = \"Sule\"\nmodel = \"m1\"\nworkstations = [\"pi\"]\n", io.Discard)
	return a, repo
}

// TestSetRefusesUnknownSeat checks that a seat key naming no built-in seat is
// refused, that the error names the seat and the valid seats, and that nothing
// is stored.
func TestSetRefusesUnknownSeat(t *testing.T) {
	a, repo := setRepo(t)
	key := "seat.not-a-seat.harness"
	err := a.Set(repo, key, "pi")
	if err == nil {
		t.Fatalf("Set %s = nil, want an unknown seat error", key)
	}
	for _, want := range []string{"not-a-seat", "code-writer", "code-reviewer"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Set error = %q, want it to name %q", err, want)
		}
	}
	if _, ok, err := a.Get(repo, key); err != nil || ok {
		t.Fatalf("Get %s = ok %v, err %v; want not stored", key, ok, err)
	}
}

// TestSetRefusesUnknownSeatField checks that a seat key naming no field a seat
// takes is refused, that the error names the field and the seat, and that
// nothing is stored.
func TestSetRefusesUnknownSeatField(t *testing.T) {
	a, repo := setRepo(t)
	key := "seat.code-writer.colour"
	err := a.Set(repo, key, "red")
	if err == nil {
		t.Fatalf("Set %s = nil, want an unknown field error", key)
	}
	for _, want := range []string{"colour", "code-writer", "harness", "actor"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Set error = %q, want it to name %q", err, want)
		}
	}
	if _, ok, err := a.Get(repo, key); err != nil || ok {
		t.Fatalf("Get %s = ok %v, err %v; want not stored", key, ok, err)
	}
}

// TestSetRefusesUnknownSeatActor checks that a seat actor the project does not
// define is refused, that the error names the seat and the actor, and that
// nothing is stored.
func TestSetRefusesUnknownSeatActor(t *testing.T) {
	a, repo := setRepo(t)
	key := "seat.code-writer.actor"
	err := a.Set(repo, key, "Ghost")
	if err == nil {
		t.Fatalf("Set %s = nil, want an unknown actor error", key)
	}
	for _, want := range []string{"code-writer", "Ghost"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Set error = %q, want it to name %q", err, want)
		}
	}
	if _, ok, err := a.Get(repo, key); err != nil || ok {
		t.Fatalf("Get %s = ok %v, err %v; want not stored", key, ok, err)
	}
}

// TestSetStoresValidSeatKey checks that a valid seat key is stored, and that a
// key that is not seat.* is stored as before.
func TestSetStoresValidSeatKey(t *testing.T) {
	a, repo := setRepo(t)
	if err := a.Set(repo, "seat.code-writer.actor", "Sule"); err != nil {
		t.Fatalf("Set seat.code-writer.actor: %v", err)
	}
	if v, ok, err := a.Get(repo, "seat.code-writer.actor"); err != nil || !ok || v != "Sule" {
		t.Fatalf("Get seat.code-writer.actor = %q, %v, %v; want Sule", v, ok, err)
	}
	if err := a.Set(repo, "worker.harness", "pi"); err != nil {
		t.Fatalf("Set worker.harness: %v", err)
	}
	if v, ok, err := a.Get(repo, "worker.harness"); err != nil || !ok || v != "pi" {
		t.Fatalf("Get worker.harness = %q, %v, %v; want pi", v, ok, err)
	}
}

// TestSetStoresSpecWriterKeys: the spec tier's seat takes the usual fields, and
// they read back.
func TestSetStoresSpecWriterKeys(t *testing.T) {
	a, repo := setRepo(t)
	for key, value := range map[string]string{
		"seat.spec-writer.harness": "pi",
		"seat.spec-writer.model":   "m2",
		"seat.spec-writer.effort":  "high",
		"seat.spec-writer.actor":   "Sule",
	} {
		if err := a.Set(repo, key, value); err != nil {
			t.Fatalf("Set %s: %v", key, err)
		}
		if v, ok, err := a.Get(repo, key); err != nil || !ok || v != value {
			t.Fatalf("Get %s = %q, %v, %v; want %q", key, v, ok, err, value)
		}
	}
}

// TestSetRefusesPlanWriterLaneKeys: every lane key of the plan seat, empty
// or not, is refused with a message naming the spec seat's key (D-2678).
func TestSetRefusesPlanWriterLaneKeys(t *testing.T) {
	a, repo := setRepo(t)
	for _, field := range config.LaneKeys {
		key := "seat.plan-writer." + field
		want := "the plan phase runs on the lane of the spec seat spec-writer, so set seat.spec-writer." + field + ", or " + field + " under [seats.spec-writer] in .anjir2/project.toml, instead"
		for _, value := range []string{"Sule", ""} {
			if err := a.Set(repo, key, value); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("Set %s %q error = %v, want one containing %q", key, value, err, want)
			}
		}
		if _, ok, err := a.Get(repo, key); err != nil || ok {
			t.Errorf("Get %s = ok %v, err %v; want not stored", key, ok, err)
		}
	}
}

// TestSetPlanSeatRemappedKeys: with [roles] plan on another seat, a key some
// lane, status or the board reads is stored, and the rest is refused.
func TestSetPlanSeatRemappedKeys(t *testing.T) {
	for _, c := range []struct {
		plan, key, value string
		stored           bool
	}{
		{"spec-writer", "seat.spec-writer.model", "m2", true},
		{"spec-writer", "seat.spec-writer.actor", "Sule", true},
		{"doc-writer", "seat.doc-writer.harness", "pi", true},
		{"doc-writer", "seat.plan-writer.model", "m2", true},
		{"manager", "seat.manager.model", "m2", true},
		{"manager", "seat.manager.harness", "pi", false},
		{"manager", "seat.manager.actor", "Sule", false},
	} {
		a, _, repo := rosterRepo(t, "", rosterLane("pi", "m2")+
			"\n[[actors]]\nname = \"Sule\"\nmodel = \"m1\"\nworkstations = [\"pi\"]\n\n[roles]\nplan = \""+c.plan+"\"\n", io.Discard)
		err := a.Set(repo, c.key, c.value)
		if c.stored && err != nil || !c.stored && (err == nil || !strings.Contains(err.Error(), "is read by nothing")) {
			t.Errorf("plan = %s: Set %s error = %v, want stored %v", c.plan, c.key, err, c.stored)
		}
		if _, ok, err := a.Get(repo, c.key); err != nil || ok != c.stored {
			t.Errorf("plan = %s: Get %s = ok %v, err %v; want stored %v", c.plan, c.key, ok, err, c.stored)
		}
	}
}

// TestSetRefusedPlanTableBlocksSeatKeys: while the plan seat's table is
// refused, a seat key is refused with that error, never checked against the
// built-in roles.
func TestSetRefusedPlanTableBlocksSeatKeys(t *testing.T) {
	a, repo := setRepo(t)
	path := filepath.Join(repo, ".anjir2", "project.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, "\n[roles]\nplan = \"manager\"\n\n[seats.manager]\nharness = \"pi\"\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	err = a.Set(repo, "seat.manager.effort", "high")
	if want := `seat "manager" in `; err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "sets harness, which nothing reads") {
		t.Fatalf("Set seat.manager.effort error = %v, want the plan seat table refusal", err)
	}
	if _, ok, err := a.Get(repo, "seat.manager.effort"); err != nil || ok {
		t.Fatalf("Get seat.manager.effort = ok %v, err %v; want not stored", ok, err)
	}
}

// TestPlanSeatCureReachesSpecLane: model under [seats.spec-writer], the cure
// the plan seat's refusal names, is the model of a spec run's lane.
func TestPlanSeatCureReachesSpecLane(t *testing.T) {
	testenv.TempDir(t)
	_, f, repo := rosterRepo(t, "", rosterLane("pi", "m2")+"\n[seats.spec-writer]\nmodel = \"fm\"\n", io.Discard)
	a := askApp(t, f, io.Discard, newQuotaRead(map[string]int{"pi/fm": 80}, nil), "")
	if err := a.Set(repo, "seat.plan-writer.model", "fm"); err == nil || !strings.Contains(err.Error(), "or model under [seats.spec-writer]") {
		t.Fatalf("Set seat.plan-writer.model error = %v, want the refusal naming [seats.spec-writer]", err)
	}
	if err := app.New(app.Opts{}).Set(repo, "watchdog", "off"); err != nil {
		t.Fatalf("Set watchdog: %v", err)
	}
	allowSpecTier(t, repo)
	f.onRun = briefAndWorker(t, a, repo, "the brief is unclear\nVERDICT: blocking: the brief is unclear")
	id, err := a.Run(context.Background(), repo, specRunRequest())
	if err == nil {
		t.Fatal("Run: want the brief round's stop")
	}
	if got := briefStored(t, repo, id).SpecLane; got != (flow.Lane{Harness: "pi", Model: "fm"}) {
		t.Fatalf("stored spec lane = %+v, want pi/fm", got)
	}
}

// TestSetRefusesArchitectPaneWithWhitespace checks that architect.pane with whitespace is refused.
func TestSetRefusesArchitectPaneWithWhitespace(t *testing.T) {
	a, repo := setRepo(t)
	if err := a.Set(repo, "architect.pane", "pane 1"); err == nil || !strings.Contains(err.Error(), "whitespace") {
		t.Fatalf("Set architect.pane with space: expected whitespace error, got %v", err)
	}
	if err := a.Set(repo, "architect.pane", "pane\t1"); err == nil || !strings.Contains(err.Error(), "whitespace") {
		t.Fatalf("Set architect.pane with tab: expected whitespace error, got %v", err)
	}
	if err := a.Set(repo, "architect.pane", "pane\n1"); err == nil || !strings.Contains(err.Error(), "whitespace") {
		t.Fatalf("Set architect.pane with newline: expected whitespace error, got %v", err)
	}
	if err := a.Set(repo, "architect.pane", "pane\v1"); err == nil || !strings.Contains(err.Error(), "whitespace") {
		t.Fatalf("Set architect.pane with vertical tab: expected whitespace error, got %v", err)
	}
	if err := a.Set(repo, "architect.pane", "pane\f1"); err == nil || !strings.Contains(err.Error(), "whitespace") {
		t.Fatalf("Set architect.pane with form feed: expected whitespace error, got %v", err)
	}
}

// TestSetAcceptsArchitectPaneEmpty checks that an empty value clears the setting.
func TestSetAcceptsArchitectPaneEmpty(t *testing.T) {
	a, repo := setRepo(t)
	if err := a.Set(repo, "architect.pane", "pane1"); err != nil {
		t.Fatalf("Set architect.pane: %v", err)
	}
	if err := a.Set(repo, "architect.pane", ""); err != nil {
		t.Fatalf("Set architect.pane empty: %v", err)
	}
	v, ok, err := a.Get(repo, "architect.pane")
	if err != nil {
		t.Fatalf("Get architect.pane: %v", err)
	}
	if !ok || v != "" {
		t.Fatalf("Get architect.pane = %q, %v; want empty", v, ok)
	}
}

// TestSetAcceptsArchitectPaneValid checks that a valid pane id is stored.
func TestSetAcceptsArchitectPaneValid(t *testing.T) {
	a, repo := setRepo(t)
	if err := a.Set(repo, "architect.pane", "pane-123"); err != nil {
		t.Fatalf("Set architect.pane: %v", err)
	}
	v, ok, err := a.Get(repo, "architect.pane")
	if err != nil {
		t.Fatalf("Get architect.pane: %v", err)
	}
	if !ok || v != "pane-123" {
		t.Fatalf("Get architect.pane = %q, %v; want pane-123", v, ok)
	}
}
