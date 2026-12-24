package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
)

// stoppedBriefText stores a task that ran prompt and stopped on a blocking brief
// verdict, the state --brief-fixed answers, and returns its id. The request is
// stored as the flow stores it (json.Marshal of the Request, flow
// encodeRequest).
func stoppedBriefText(t *testing.T, e *briefLaneEnv, prompt string) string {
	t.Helper()
	id, err := e.l.NewTask(firstLine(prompt), flow.TierOneShot, "")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := json.Marshal(flow.Request{Title: firstLine(prompt), Prompt: prompt})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.l.SetTaskRequest(id, string(stored), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := e.l.SetStatus(id, "stopped"); err != nil {
		t.Fatal(err)
	}
	if err := e.l.AddEvent(id, "verdict", "brief: blocking: no timeout named"); err != nil {
		t.Fatal(err)
	}
	return id
}

// longBrief is a brief of 72 lines and 17007 bytes, the size of the brief
// GitHub issue #21 relaunched with.
func longBrief() string {
	var b strings.Builder
	b.WriteString("harness: the sampler writes one summary line\n")
	for i := 2; i < 72; i++ {
		fmt.Fprintf(&b, "line %02d %s\n", i, strings.Repeat("x", 230))
	}
	b.WriteString("last")
	s := b.String()
	return s + strings.Repeat("y", 17007-len(s))
}

// TestBriefFixedRefusesPassedBrief: --brief-fixed of a task whose brief
// blocked and then passed gets the correction text; a task with only
// `brief: OK` and no blocking verdict ever gets the old no-verdict text.
func TestBriefFixedRefusesPassedBrief(t *testing.T) {
	ctx := context.Background()

	t.Run("blocked then passed", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		id, err := e.l.NewTask("Corrected", flow.TierOneShot, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := e.l.SetStatus(id, "stopped"); err != nil {
			t.Fatal(err)
		}
		for _, line := range []string{"brief: blocking: no timeout named", "brief: OK"} {
			if err := e.l.AddEvent(id, "verdict", line); err != nil {
				t.Fatal(err)
			}
		}
		want := "--brief-fixed " + id + ": its brief passed after a correction, so it has no open gaps; relaunch without --brief-fixed"
		if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{Title: "Corrected", BriefFixed: id}); err == nil || err.Error() != want {
			t.Fatalf("briefLane error = %v, want %q", err, want)
		}
	})

	t.Run("only a passed brief", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		id, err := e.l.NewTask("Never blocked", flow.TierOneShot, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := e.l.SetStatus(id, "stopped"); err != nil {
			t.Fatal(err)
		}
		if err := e.l.AddEvent(id, "verdict", "brief: OK"); err != nil {
			t.Fatal(err)
		}
		want := "--brief-fixed " + id + ": the task has no \"brief: blocking\" verdict"
		if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{Title: "Never blocked", BriefFixed: id}); err == nil || err.Error() != want {
			t.Fatalf("briefLane error = %v, want %q", err, want)
		}
	})
}

// TestBriefFixedComparesWholeText: --brief-fixed compares the whole text the
// stopped task ran, read back whole from the ledger, with the whole relaunch
// text (GitHub issue #21). The same text is refused with its lines and UTF-8
// bytes, a final newline starting no line, and every other difference, also
// one past the first thousands of bytes, a shorter text or the title line
// alone, is a patched brief.
func TestBriefFixedComparesWholeText(t *testing.T) {
	e := newBriefLaneEnv(t)
	ctx := context.Background()
	check := func(id, prompt string) error {
		_, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{Title: firstLine(prompt), Prompt: prompt, BriefFixed: id})
		return err
	}

	// Issue #21 as it happened: the stopped task ran one line of 326 bytes,
	// and the relaunch passed that same line, so the refusal is right and now
	// names the size of what the task ran.
	line := "harness: " + strings.Repeat("s", 317)
	short := stoppedBriefText(t, e, line)
	want := "--brief-fixed " + short + ": the brief is the same text " + short + " ran (1 line, 326 bytes); patch the brief before the relaunch"
	if err := check(short, line); err == nil || err.Error() != want {
		t.Fatalf("the same one line: %v, want %q", err, want)
	}
	if err := check(short, longBrief()); err != nil {
		t.Fatalf("a whole brief after a one-line run: %v", err)
	}

	// A final newline ends the last line and starts none; bytes are UTF-8
	// bytes, so é counts 2.
	accented := stoppedBriefText(t, e, "é\nx\n")
	want = "--brief-fixed " + accented + ": the brief is the same text " + accented + " ran (2 lines, 5 bytes); patch the brief before the relaunch"
	if err := check(accented, "é\nx\n"); err == nil || err.Error() != want {
		t.Fatalf("the same text with a final newline: %v, want %q", err, want)
	}

	brief := longBrief()
	id := stoppedBriefText(t, e, brief)
	encoded, _, ok, err := e.l.TaskRequest(id)
	if err != nil || !ok {
		t.Fatalf("TaskRequest = %v, %v", ok, err)
	}
	if got, err := storedRequest(e.l, id); err != nil || got.Prompt != brief || len(encoded) < len(brief) {
		t.Fatalf("stored prompt is %d bytes (err %v), want the whole %d", len(got.Prompt), err, len(brief))
	}

	want = "--brief-fixed " + id + ": the brief is the same text " + id + " ran (72 lines, 17007 bytes); patch the brief before the relaunch"
	if err := check(id, brief); err == nil || err.Error() != want {
		t.Errorf("the same whole brief: %v, want %q", err, want)
	}
	for name, patched := range map[string]string{
		"last byte changed": brief[:len(brief)-1] + "z",
		"text added":        brief + "\nanother line",
		"shorter, line cut": strings.Replace(brief, "line 40 ", "", 1),
		"title line alone":  firstLine(brief),
	} {
		if err := check(id, patched); err != nil {
			t.Errorf("%s: %v, want a patched brief", name, err)
		}
	}
}

// TestBriefFixedRefusesOriginalText: a corrected brief stores the corrected
// text in Prompt and the first text in BriefOriginal. --brief-fixed refuses a
// relaunch with either stored text and accepts a patched one.
func TestBriefFixedRefusesOriginalText(t *testing.T) {
	e := newBriefLaneEnv(t)
	first := "fix x without a timeout\n"
	corrected := "fix x without a timeout\nadd a test for the timeout\n"
	id, err := e.l.NewTask(firstLine(first), flow.TierOneShot, "")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := json.Marshal(flow.Request{
		Title:         firstLine(first),
		Prompt:        corrected,
		BriefOriginal: first,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.l.SetTaskRequest(id, string(stored), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := e.l.SetStatus(id, "stopped"); err != nil {
		t.Fatal(err)
	}
	if err := e.l.AddEvent(id, "verdict", "brief: blocking: no timeout named"); err != nil {
		t.Fatal(err)
	}
	check := func(prompt string) error {
		_, err := e.a.briefLane(context.Background(), e.l, e.p, flow.Request{Title: firstLine(first), Prompt: prompt, BriefFixed: id})
		return err
	}
	for _, tc := range []struct {
		name string
		text string
		size string
	}{
		{"first text", first, "1 line, 24 bytes"},
		{"corrected text", corrected, "2 lines, 51 bytes"},
	} {
		want := "--brief-fixed " + id + ": the brief is the same text " + id + " ran (" + tc.size + "); patch the brief before the relaunch"
		if err := check(tc.text); err == nil || err.Error() != want {
			t.Errorf("%s: error = %v, want %q", tc.name, err, want)
		}
	}
	if err := check(first + "and a test\n"); err != nil {
		t.Errorf("patched text: %v, want it to pass", err)
	}
}
