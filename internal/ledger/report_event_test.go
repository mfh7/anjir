package ledger

import (
	"strings"
	"testing"
)

// issueReport is a writer report of the shape GitHub #39 describes: about
// 5700 bytes of sections and quoted output, whose last line is the OUTCOME
// line a reviewer checks.
func issueReport() string {
	var b strings.Builder
	for b.Len() < 5700 {
		b.WriteString("## Section\nran go test ./... and quoted its output: ok  example.com/pkg  0.01s\n")
	}
	b.WriteString("OUTCOME: done")
	return b.String()
}

// TestReportEventStoredWhole: a report event is stored as given up to 16000
// runes, the most a report filed through anjir2 report holds (12000 runes plus
// its cut marker), so its last line survives (GitHub #39). A line at the limit
// that starts with an invalid UTF-8 byte is not rewritten, and a multi-byte
// report is counted in runes, not bytes.
func TestReportEventStoredWhole(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.NewTask("report", "one-shot", "rig/report")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	lines := []string{
		issueReport(),
		strings.Repeat("é", 12036) + "\nOUTCOME: done",
		"\xff" + strings.Repeat("a", 15999),
	}
	for _, line := range lines {
		if err := l.AddEvent(id, "report", line); err != nil {
			t.Fatalf("AddEvent: %v", err)
		}
	}
	events, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	if len(events) != len(lines) {
		t.Fatalf("got %d events, want %d", len(events), len(lines))
	}
	for i, line := range lines {
		if events[i].Line != line {
			t.Errorf("report %d: stored %d runes, want the %d runes as given", i, len([]rune(events[i].Line)), len([]rune(line)))
		}
	}
}

// TestReportEventKeepsItsTail: a report event over 16000 runes keeps exactly
// its first and its last 7975 runes around the 50-rune marker, 16000 runes in
// all, so the OUTCOME or VERDICT line at its end is never the part that is
// lost. Head, middle and tail hold different multi-byte runes, so a slice taken
// from the wrong place or cut inside a rune shows. A report of exactly 16000
// runes is stored whole.
func TestReportEventKeepsItsTail(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.NewTask("report", "one-shot", "rig/report")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	const marker = "\n[... middle of the report cut by the ledger ...]\n"
	build := func(n int) []rune {
		r := make([]rune, n)
		for i := range r {
			switch {
			case i < n/3:
				r[i] = 'é'
			case i < 2*n/3:
				r[i] = 'ж'
			default:
				r[i] = '語'
			}
		}
		copy(r[n-len("OUTCOME: done"):], []rune("OUTCOME: done"))
		return r
	}
	for _, n := range []int{16000, 16001, 40000} {
		r := build(n)
		want := string(r)
		if n > 16000 {
			want = string(r[:7975]) + marker + string(r[n-7975:])
		}
		if err := l.AddEvent(id, "report", string(r)); err != nil {
			t.Fatalf("AddEvent(%d runes): %v", n, err)
		}
		got, ok, err := l.LastEvent(id, "report")
		if err != nil || !ok {
			t.Fatalf("LastEvent(%d runes): ok %v, err %v", n, ok, err)
		}
		if got != want {
			t.Errorf("report of %d runes: stored %d runes, want %d (head and tail of 7975 runes around the marker past 16000)", n, len([]rune(got)), len([]rune(want)))
		}
		if n > 16000 && len([]rune(got)) != 16000 {
			t.Errorf("report of %d runes: stored %d runes, want 16000", n, len([]rune(got)))
		}
	}
}

// TestOtherEventKindsStillCutAt1000: the longer bound is the report kind's
// only. An escalate, a verdict or a dispatch line over 1000 runes keeps its
// first 1000.
func TestOtherEventKindsStillCutAt1000(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.NewTask("kinds", "one-shot", "rig/kinds")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	line := strings.Repeat("a", 999) + strings.Repeat("b", 600)
	for _, kind := range []string{"escalate", "verdict", "dispatch"} {
		if err := l.AddEvent(id, kind, line); err != nil {
			t.Fatalf("AddEvent(%s): %v", kind, err)
		}
	}
	events, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	for _, ev := range events {
		if want := line[:1000]; ev.Line != want {
			t.Errorf("%s line: stored %d runes, want its first 1000", ev.Kind, len([]rune(ev.Line)))
		}
	}
}
