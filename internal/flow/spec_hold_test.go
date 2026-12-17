package flow

import (
	"context"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow/internal/plan"
)

// TestHoldSpecChildStopsBuild: a held spec child goes ready without landing,
// and the parent stops before the next ticket builds on the unlanded child.
func TestHoldSpecChildStopsBuild(t *testing.T) {
	s := newSpecRun(t, "# Spec\n\nbuild it\n", abTickets)
	e := s.e
	req := specReq()
	req.Hold = true

	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err == nil {
		t.Fatal("Run succeeded, want the held-child stop")
	}
	wantStatus(t, e.led, id, "stopped")
	wantStatus(t, e.led, "T-2", "ready")
	lines := mergeLines(t, e, "T-2")
	if len(lines) != 1 || lines[0] != heldReadyLine("sha-1") {
		t.Fatalf("child merge events = %q, want exactly the held-ready line", lines)
	}
	if !storedRequest(t, e, "T-2").Hold {
		t.Fatal("child request Hold = false, want true")
	}
	if _, err := e.led.Task("T-3"); err == nil {
		t.Fatal("child b was created although the parent stopped")
	}
	reports := strings.Join(eventLines(t, e.led, id, "report"), "\n")
	if !strings.Contains(reports, "child a T-2 held") || strings.Contains(reports, "child b") {
		t.Fatalf("report events = %q, want child a held and nothing for b", reports)
	}
	dispatch := strings.Join(eventLines(t, e.led, id, "dispatch"), "\n")
	if !strings.Contains(dispatch, "not run: b") {
		t.Fatalf("dispatch events = %q, want the not-run line for b", dispatch)
	}
	causes := eventLines(t, e.led, id, "cause")
	if len(causes) == 0 || causes[len(causes)-1] != "unset" {
		t.Fatalf("cause events = %q, want unset", causes)
	}
	for _, step := range s.order {
		if step == "land" {
			t.Fatalf("launch order = %v, want no land", s.order)
		}
	}
	want := "child a (T-2) is held; the next ticket builds on it and it is not on main until it is landed, so the parent stops: land T-2 with anjir2 continue T-2, then run the rest (b)"
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("Run error = %q, want it to contain %q", err, want)
	}
}

// TestHoldSpecChildLastDone: a held spec child that is the last ticket ends
// ready and the parent finishes done, naming the held child in its report.
func TestHoldSpecChildLastDone(t *testing.T) {
	s := newSpecRun(t, "# Spec\n\nbuild it\n", singleTicket)
	e := s.e
	req := specReq()
	req.Hold = true

	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	wantStatus(t, e.led, "T-2", "ready")
	lines := mergeLines(t, e, "T-2")
	if len(lines) != 1 || lines[0] != heldReadyLine("sha-1") {
		t.Fatalf("child merge events = %q, want exactly the held-ready line", lines)
	}
	if !storedRequest(t, e, "T-2").Hold {
		t.Fatal("child request Hold = false, want true")
	}
	reports := strings.Join(eventLines(t, e.led, id, "report"), "\n")
	if !strings.Contains(reports, "child a T-2 held") || strings.Contains(reports, "child b") {
		t.Fatalf("report events = %q, want child a held and nothing for b", reports)
	}
	for _, step := range s.order {
		if step == "land" {
			t.Fatalf("launch order = %v, want no land", s.order)
		}
	}
	tasks, err := e.led.Tasks()
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 2 {
		t.Fatalf("tasks = %d, want only the parent and the child", len(tasks))
	}
}

// TestHoldSpecChildClosedStops: the status decision reports a closed child and
// stops the parent in both modes, with or without tickets left, and keeps the
// ready and done outcomes unchanged.
func TestHoldSpecChildClosedStops(t *testing.T) {
	heldStop := "child a (T-2) is held; the next ticket builds on it and it is not on main until it is landed, so the parent stops: land T-2 with anjir2 continue T-2, then run the rest (b)"
	readyStop := "child a (T-2) is ready to apply; the next ticket builds on it and it is not on main until it is applied, so the parent stops: apply T-2, then run the rest (b)"
	closedRest := "child a (T-2) is closed, not ready or done, so the parent stops; not run: b"
	closedLast := "child a (T-2) is closed, not ready or done, so the parent stops"
	cases := []struct {
		name         string
		status       string
		held         bool
		rest         string
		wantReport   string
		wantDispatch string
		wantReason   string
	}{
		{"held closed with rest", "closed", true, "b", "child a T-2 stopped: status closed", "not run: b", closedRest},
		{"held closed last", "closed", true, "", "child a T-2 stopped: status closed", "", closedLast},
		{"apply closed with rest", "closed", false, "b", "child a T-2 stopped: status closed", "not run: b", closedRest},
		{"apply closed last", "closed", false, "", "child a T-2 stopped: status closed", "", closedLast},
		{"held ready with rest", "ready", true, "b", "child a T-2 held", "not run: b", heldStop},
		{"held ready last", "ready", true, "", "child a T-2 held", "", ""},
		{"apply ready with rest", "ready", false, "b", "child a T-2 ready", "not run: b", readyStop},
		{"apply ready last", "ready", false, "", "child a T-2 ready", "", ""},
		{"held done with rest", "done", true, "b", "child a T-2 done", "", ""},
		{"apply done with rest", "done", false, "b", "child a T-2 done", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			if !tc.held {
				e.project.Land.Mode = config.LandApply
				e.deps.landApply = true
			}
			id, err := e.led.NewTask("Build it", TierSpec, "t/1-build-it")
			if err != nil {
				t.Fatal(err)
			}
			if err := e.led.SetStatus(id, "working"); err != nil {
				t.Fatal(err)
			}
			ts := &taskState{id: id, repo: e.repo, base: "main", req: specReq(), p: e.project, runs: newRunBook(e.led)}
			err = ts.specChildOutcome(context.Background(), e.deps, plan.Ticket{ID: "a", Title: "A", Prompt: "do a"}, "T-2", tc.status, tc.held, tc.rest)

			reports := eventLines(t, e.led, id, "report")
			if len(reports) != 1 || reports[0] != tc.wantReport {
				t.Fatalf("report events = %q, want [%s]", reports, tc.wantReport)
			}
			dispatch := strings.Join(eventLines(t, e.led, id, "dispatch"), "\n")
			if dispatch != tc.wantDispatch {
				t.Fatalf("dispatch events = %q, want %q", dispatch, tc.wantDispatch)
			}
			if tc.wantReason == "" {
				if err != nil {
					t.Fatalf("helper error = %v, want nil", err)
				}
				if esc := eventLines(t, e.led, id, "escalate"); len(esc) != 0 {
					t.Fatalf("escalate events = %q, want none", esc)
				}
				wantStatus(t, e.led, id, "working")
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantReason) {
				t.Fatalf("helper error = %v, want it to contain %q", err, tc.wantReason)
			}
			if esc := eventLines(t, e.led, id, "escalate"); len(esc) != 1 || esc[0] != tc.wantReason {
				t.Fatalf("escalate events = %q, want [%s]", esc, tc.wantReason)
			}
			causes := eventLines(t, e.led, id, "cause")
			if len(causes) == 0 || causes[len(causes)-1] != "unset" {
				t.Fatalf("cause events = %q, want unset", causes)
			}
			wantStatus(t, e.led, id, "stopped")
		})
	}
}
