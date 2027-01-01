package flow

import (
	"context"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/harness"
)

// loginRefusedEnv sets a fixed clock and short guard tick on e, and returns the
// clock's time. The record's At is earlier so its grace has passed at once.
func loginRefusedEnv(e *env) time.Time {
	base := time.Now().UTC().Truncate(time.Second)
	e.deps.Now = func() time.Time { return base }
	e.deps.StallAfter = 50 * time.Millisecond
	return base
}

func TestLoginRefusedRecord(t *testing.T) {
	t.Run("blocked writer", func(t *testing.T) {
		e := newEnv(t)
		withWriterModel(&e)
		base := loginRefusedEnv(&e)
		e.deps.APIError = func(string, string) (APIRecord, bool, error) {
			return APIRecord{ID: "e1", At: base.Add(-time.Minute), Status: 401, LoginRefused: true}, true, nil
		}
		e.herdr.onRun = func(string, []string) {}
		id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{
			WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule,
			Title: "Fix x", Prompt: "fix x", Harness: "fake", Model: "model-a",
		})
		if err == nil {
			t.Fatal("Run succeeded; want the refused login to stop the task")
		}
		wantStatus(t, e.led, id, "stopped")
		got, ok, err := e.led.Setting(LoginRefusedKey("fake", "model-a", ""))
		if err != nil || !ok {
			t.Fatalf("record = %q, %v, %v; want the writer's refused login", got, ok, err)
		}
		if want := base.UTC().Format(time.RFC3339); got != want {
			t.Errorf("record time = %q, want %q", got, want)
		}
	})

	t.Run("blocked reviewer", func(t *testing.T) {
		e, _ := reviewerAPIEnv(t)
		base := loginRefusedEnv(&e)
		e.deps.ReviewerAPIError = func(string, string, time.Time) (APIRecord, bool, error) {
			return APIRecord{ID: "e1", At: base.Add(-time.Minute), Status: 403, LoginRefused: true}, true, nil
		}
		e.herdr.onRun = reviewerSilent(e)
		id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
		if err == nil {
			t.Fatal("Run succeeded; want the refused login to stop the task")
		}
		wantStatus(t, e.led, id, "stopped")
		got, ok, err := e.led.Setting(LoginRefusedKey("other", "rev-model", ""))
		if err != nil || !ok {
			t.Fatalf("record = %q, %v, %v; want the reviewer's refused login", got, ok, err)
		}
		if want := base.UTC().Format(time.RFC3339); got != want {
			t.Errorf("record time = %q, want %q", got, want)
		}
	})

	t.Run("moved lane named", func(t *testing.T) {
		e, _ := reviewerAPIEnv(t)
		base := loginRefusedEnv(&e)
		for _, name := range []string{"alpha", "beta"} {
			e.deps.Harnesses[name] = harness.Harness{
				Name: name, Cmd: name + "-agent",
				ModelArgs:  []string{"--model", "{model}"},
				EffortArgs: []string{"--effort", "{effort}"},
				PromptArgs: []string{"--prompt", "{prompt}"},
			}
		}
		e.deps.ReviewerAPIError = func(h, _ string, _ time.Time) (APIRecord, bool, error) {
			if h == "alpha" || h == "beta" {
				return APIRecord{ID: "e-" + h, At: base.Add(-time.Minute), Status: 401, LoginRefused: true}, true, nil
			}
			return APIRecord{}, false, nil
		}
		e.herdr.onRun = reviewerSilent(e)
		id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
		if err == nil {
			t.Fatal("Run succeeded; want the refused logins to stop the task")
		}
		wantStatus(t, e.led, id, "stopped")
		got, ok, err := e.led.Setting(LoginRefusedKey("beta", "m-b", ""))
		if err != nil || !ok {
			t.Fatalf("record = %q, %v, %v; want the moved-to lane's refused login", got, ok, err)
		}
		if want := base.UTC().Format(time.RFC3339); got != want {
			t.Errorf("record time = %q, want %q", got, want)
		}
	})

	t.Run("usage limit not stored", func(t *testing.T) {
		e := newEnv(t)
		withWriterModel(&e)
		base := loginRefusedEnv(&e)
		e.deps.APIError = func(string, string) (APIRecord, bool, error) {
			return APIRecord{ID: "e1", At: base.Add(-time.Minute), Status: 429, Code: "usage_limit_reached"}, true, nil
		}
		e.herdr.onRun = func(string, []string) {}
		id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{
			WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule,
			Title: "Fix x", Prompt: "fix x", Harness: "fake", Model: "model-a",
		})
		if err == nil {
			t.Fatal("Run succeeded; want the usage limit to stop the task")
		}
		wantStatus(t, e.led, id, "stopped")
		if v, ok, err := e.led.Setting(LoginRefusedKey("fake", "model-a", "")); err != nil || ok {
			t.Errorf("record = %q, %v, %v; want none for a usage limit", v, ok, err)
		}
	})

	t.Run("done run removes its record only", func(t *testing.T) {
		e := claudeEnv(t)
		h := e.deps.Harnesses["claude"]
		h.ModelArgs = []string{"--model", "{model}"}
		e.deps.Harnesses["claude"] = h
		const homeA, homeB = "/profiles/home-a", "/profiles/home-b"
		const old = "2026-11-01T00:00:00Z"
		same := LoginRefusedKey("claude", "opus", homeA)
		other := LoginRefusedKey("claude", "opus", homeB)
		for _, key := range []string{same, other} {
			if err := e.led.SetSetting(key, old); err != nil {
				t.Fatalf("seed %s: %v", key, err)
			}
		}
		e.herdr.onRun = e.workerReports("did it")
		id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{
			WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule,
			Title: "Fix x", Prompt: "fix x", Harness: "claude", Model: "opus", WriterClaudeHome: homeA,
		})
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if v, ok, err := e.led.Setting(same); err != nil || ok {
			t.Errorf("same home record = %q, %v, %v; want removed by the done run", v, ok, err)
		}
		if v, ok, err := e.led.Setting(other); err != nil || !ok || v != old {
			t.Errorf("other home record = %q, %v, %v; want %q kept", v, ok, err, old)
		}
	})
}
