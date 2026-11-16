package app_test

import (
	"io"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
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

// TestSetRefusesPlanWriterLaneKeys: the plan-writer has no lane of its own in
// M3, so its harness, model and effort keys are refused with the message naming
// the spec-writer lane, and nothing is stored.
func TestSetRefusesPlanWriterLaneKeys(t *testing.T) {
	const want = "the plan seat plan-writer uses the lane of the spec seat spec-writer in M3"
	a, repo := setRepo(t)
	for _, key := range []string{
		"seat.plan-writer.harness",
		"seat.plan-writer.model",
		"seat.plan-writer.effort",
	} {
		err := a.Set(repo, key, "pi")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Set %s error = %v, want one containing %q", key, err, want)
		}
		if _, ok, err := a.Get(repo, key); err != nil || ok {
			t.Errorf("Get %s = ok %v, err %v; want not stored", key, ok, err)
		}
	}
}

// TestSetAcceptsPlanWriterActor: actors are a property of the seat, not of its
// lane, so the plan-writer's actor goes through the usual actor validation: a
// defined actor is stored, an unknown one is refused as for any other seat.
func TestSetAcceptsPlanWriterActor(t *testing.T) {
	a, repo := setRepo(t)
	if err := a.Set(repo, "seat.plan-writer.actor", "Sule"); err != nil {
		t.Fatalf("Set seat.plan-writer.actor: %v", err)
	}
	if v, ok, err := a.Get(repo, "seat.plan-writer.actor"); err != nil || !ok || v != "Sule" {
		t.Fatalf("Get seat.plan-writer.actor = %q, %v, %v; want Sule", v, ok, err)
	}
	err := a.Set(repo, "seat.plan-writer.actor", "Ghost")
	if err == nil || !strings.Contains(err.Error(), "Ghost") || !strings.Contains(err.Error(), "plan-writer") {
		t.Fatalf("Set seat.plan-writer.actor Ghost error = %v, want the unknown actor refusal", err)
	}
}

// TestSetRefusesArchitectPaneWithWhitespace checks that architect.pane with whitespace is refused.
func TestSetRefusesArchitectPaneWithWhitespace(t *testing.T) {
	a, repo := setRepo(t)
	// Space
	if err := a.Set(repo, "architect.pane", "pane 1"); err == nil || !strings.Contains(err.Error(), "whitespace") {
		t.Fatalf("Set architect.pane with space: expected whitespace error, got %v", err)
	}
	// Tab
	if err := a.Set(repo, "architect.pane", "pane\t1"); err == nil || !strings.Contains(err.Error(), "whitespace") {
		t.Fatalf("Set architect.pane with tab: expected whitespace error, got %v", err)
	}
	// Newline
	if err := a.Set(repo, "architect.pane", "pane\n1"); err == nil || !strings.Contains(err.Error(), "whitespace") {
		t.Fatalf("Set architect.pane with newline: expected whitespace error, got %v", err)
	}
	// Vertical tab
	if err := a.Set(repo, "architect.pane", "pane\v1"); err == nil || !strings.Contains(err.Error(), "whitespace") {
		t.Fatalf("Set architect.pane with vertical tab: expected whitespace error, got %v", err)
	}
	// Form feed
	if err := a.Set(repo, "architect.pane", "pane\f1"); err == nil || !strings.Contains(err.Error(), "whitespace") {
		t.Fatalf("Set architect.pane with form feed: expected whitespace error, got %v", err)
	}
}

// TestSetAcceptsArchitectPaneEmpty checks that an empty value clears the setting.
func TestSetAcceptsArchitectPaneEmpty(t *testing.T) {
	a, repo := setRepo(t)
	// First set a value
	if err := a.Set(repo, "architect.pane", "pane1"); err != nil {
		t.Fatalf("Set architect.pane: %v", err)
	}
	// Clear it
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
