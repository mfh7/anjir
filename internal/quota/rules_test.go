package quota

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
)

// fakeReader answers a lane from a table keyed by model and records every read,
// in order, so a test can check what was read and how often.
type fakeReader struct {
	percent map[string]int
	reset   map[string]time.Time
	errs    map[string]error
	reads   []string
}

func (f *fakeReader) Read(_ context.Context, lane config.Lane) (Reading, bool, error) {
	f.reads = append(f.reads, lane.Model)
	if err, ok := f.errs[lane.Model]; ok {
		return Reading{}, true, err
	}
	r := Reading{Percent: f.percent[lane.Model]}
	if t, ok := f.reset[lane.Model]; ok {
		r.Reset, r.HasReset = t, true
	}
	return r, true, nil
}

// uncheckedReader is a reader with no check configured: every read reports
// checked false.
type uncheckedReader struct {
	reads int
}

func (u *uncheckedReader) Read(_ context.Context, _ config.Lane) (Reading, bool, error) {
	u.reads++
	return Reading{}, false, nil
}

func sameStrings(got, want []string) bool {
	return strings.Join(got, "|") == strings.Join(want, "|")
}

func TestJudgeVerdicts(t *testing.T) {
	ctx := context.Background()
	lane := config.Lane{Harness: "a", Model: "m1"}
	reset := time.Date(2026, 11, 17, 3, 0, 0, 0, time.UTC)

	v, r, err := Judge(ctx, nil, lane)
	if v != Unchecked || r != (Reading{}) || err != nil {
		t.Fatalf("nil reader: got %v %+v %v, want Unchecked", v, r, err)
	}

	u := &uncheckedReader{}
	if v, _, err := Judge(ctx, u, lane); v != Unchecked || err != nil || u.reads != 1 {
		t.Fatalf("reader without a check: got %v %v after %d reads, want Unchecked", v, err, u.reads)
	}

	boom := errors.New("boom")
	f := &fakeReader{errs: map[string]error{"m1": boom}}
	if v, r, err := Judge(ctx, f, lane); v != Unreadable || !errors.Is(err, boom) || r != (Reading{}) {
		t.Fatalf("failed read: got %v %+v %v, want Unreadable and the error", v, r, err)
	}

	f = &fakeReader{percent: map[string]int{"m1": 0}}
	if v, r, err := Judge(ctx, f, lane); v != Empty || err != nil || r.Percent != 0 {
		t.Fatalf("0 percent: got %v %+v %v, want Empty", v, r, err)
	}

	f = &fakeReader{percent: map[string]int{"m1": 42}, reset: map[string]time.Time{"m1": reset}}
	v, r, err = Judge(ctx, f, lane)
	if v != Readable || err != nil || r.Percent != 42 || !r.HasReset || !r.Reset.Equal(reset) {
		t.Fatalf("42 percent: got %v %+v %v, want Readable with the reset kept", v, r, err)
	}
}

// askFixed is an askBelow that gives every model the same ask line.
func askFixed(line int) func(string) int {
	return func(string) int { return line }
}

// askLines is an askBelow that gives each model its own line, and 0 for a model
// the table does not name.
func askLines(lines map[string]int) func(string) int {
	return func(model string) int { return lines[model] }
}

func TestPickLaneAskLineOrder(t *testing.T) {
	ctx := context.Background()
	lanes := []config.Lane{
		{Harness: "a", Model: "m1"},
		{Harness: "b", Model: "m2"},
		{Harness: "c", Model: "m3"},
	}

	f := &fakeReader{percent: map[string]int{"m1": 0, "m2": 40}}
	lane, skipped, warnings, err := PickLane(ctx, f, lanes[:2], askFixed(10))
	if err != nil {
		t.Fatalf("PickLane: %v", err)
	}
	if lane.Model != "m2" {
		t.Fatalf("picked %s, want m2 after the empty lane", lane.Model)
	}
	if want := []string{"a/m1: 0 percent left"}; !sameStrings(skipped, want) {
		t.Fatalf("skipped %q, want %q", skipped, want)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings %q, want none", warnings)
	}
	if want := []string{"m1", "m2"}; !sameStrings(f.reads, want) {
		t.Fatalf("read %q, want %q (each lane once, in order)", f.reads, want)
	}

	f = &fakeReader{percent: map[string]int{"m1": 7, "m2": 40}}
	lane, skipped, _, err = PickLane(ctx, f, lanes[:2], askFixed(10))
	if err != nil || lane.Model != "m2" {
		t.Fatalf("under the line: got %v %v, want m2", lane, err)
	}
	if want := []string{"a/m1: 7 percent, under its ask line 10"}; !sameStrings(skipped, want) {
		t.Fatalf("skipped %q, want %q", skipped, want)
	}

	f = &fakeReader{percent: map[string]int{"m1": 10}}
	lane, skipped, _, err = PickLane(ctx, f, lanes[:1], askFixed(10))
	if err != nil || lane.Model != "m1" || len(skipped) != 0 {
		t.Fatalf("at the line: got %v %v skipped %q, want m1 taken", lane, err, skipped)
	}

	// An ask line of 0 asks nothing, and a lane with 0 percent left is still
	// never taken.
	f = &fakeReader{percent: map[string]int{"m1": 3}}
	lane, skipped, _, err = PickLane(ctx, f, lanes[:1], askFixed(0))
	if err != nil || lane.Model != "m1" || len(skipped) != 0 {
		t.Fatalf("line 0: got %v %v skipped %q, want m1 taken", lane, err, skipped)
	}
	f = &fakeReader{percent: map[string]int{"m1": 0, "m2": 3}}
	lane, skipped, _, err = PickLane(ctx, f, lanes[:2], nil)
	if err != nil || lane.Model != "m2" {
		t.Fatalf("nil askBelow: got %v %v, want m2", lane, err)
	}
	if want := []string{"a/m1: 0 percent left"}; !sameStrings(skipped, want) {
		t.Fatalf("nil askBelow: skipped %q, want %q", skipped, want)
	}

	// Each model has its own line: 20 is under 25 on the first model and at 10
	// on the second.
	f = &fakeReader{percent: map[string]int{"m1": 20, "m2": 20}}
	lane, skipped, _, err = PickLane(ctx, f, lanes[:2], askLines(map[string]int{"m1": 25, "m2": 10}))
	if err != nil || lane.Model != "m2" {
		t.Fatalf("per-model lines: got %v %v, want m2", lane, err)
	}
	if want := []string{"a/m1: 20 percent, under its ask line 25"}; !sameStrings(skipped, want) {
		t.Fatalf("per-model lines: skipped %q, want %q", skipped, want)
	}
	if want := []string{"m1", "m2"}; !sameStrings(f.reads, want) {
		t.Fatalf("read %q, want %q", f.reads, want)
	}
}

func TestPickLaneNoneFitsUnderError(t *testing.T) {
	ctx := context.Background()
	lanes := []config.Lane{
		{Harness: "a", Model: "m1"},
		{Harness: "b", Model: "m2"},
	}

	f := &fakeReader{percent: map[string]int{"m1": 7, "m2": 0}}
	lane, skipped, _, err := PickLane(ctx, f, lanes, askFixed(10))
	if lane != (config.Lane{}) {
		t.Fatalf("no lane fits: got lane %v, want none", lane)
	}
	var ue *UnderError
	if !errors.As(err, &ue) {
		t.Fatalf("no lane fits: got error %v, want an *UnderError", err)
	}
	wantUnder := []Under{
		{Lane: lanes[0], Reading: Reading{Percent: 7}, Line: 10},
		{Lane: lanes[1], Reading: Reading{Percent: 0}},
	}
	if len(ue.Lanes) != len(wantUnder) {
		t.Fatalf("UnderError.Lanes = %+v, want %+v", ue.Lanes, wantUnder)
	}
	for i := range wantUnder {
		if ue.Lanes[i] != wantUnder[i] {
			t.Errorf("UnderError.Lanes[%d] = %+v, want %+v", i, ue.Lanes[i], wantUnder[i])
		}
	}
	if want := "quota: no lane at or above its ask line: a/m1: 7 percent, under its ask line 10; b/m2: 0 percent left"; err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
	if ue.AllEmpty() {
		t.Errorf("AllEmpty = true, want false while one lane has 7 percent left")
	}
	if want := []string{"a/m1: 7 percent, under its ask line 10", "b/m2: 0 percent left"}; !sameStrings(skipped, want) {
		t.Fatalf("skipped %q, want %q", skipped, want)
	}

	f = &fakeReader{percent: map[string]int{"m1": 0, "m2": 0}}
	_, _, _, err = PickLane(ctx, f, lanes, askFixed(10))
	if !errors.As(err, &ue) {
		t.Fatalf("all empty: got error %v, want an *UnderError", err)
	}
	if !ue.AllEmpty() {
		t.Errorf("AllEmpty = false, want true when every lane has 0 percent left")
	}
}

func TestPickLaneUnreadableIsWarning(t *testing.T) {
	ctx := context.Background()
	lanes := []config.Lane{
		{Harness: "a", Model: "m1"},
		{Harness: "b", Model: "m2"},
	}
	boom := errors.New("boom")
	f := &fakeReader{errs: map[string]error{"m1": boom}}
	lane, skipped, warnings, err := PickLane(ctx, f, lanes, askFixed(10))
	if err != nil {
		t.Fatalf("failed read must not refuse the launch, got %v", err)
	}
	if lane.Model != "m1" {
		t.Fatalf("picked %q, want the lane whose read failed", lane.Model)
	}
	if len(skipped) != 0 {
		t.Fatalf("skipped %q, want none", skipped)
	}
	if want := []string{"a/m1: quota unreadable, launching anyway: boom"}; !sameStrings(warnings, want) {
		t.Fatalf("warnings %q, want %q", warnings, want)
	}
	if want := []string{"m1"}; !sameStrings(f.reads, want) {
		t.Fatalf("read %q, want %q", f.reads, want)
	}

	f = &fakeReader{percent: map[string]int{"m1": 5}, errs: map[string]error{"m2": boom}}
	lane, skipped, warnings, err = PickLane(ctx, f, lanes, askFixed(10))
	if err != nil {
		t.Fatalf("PickLane: %v", err)
	}
	if lane.Model != "m2" {
		t.Fatalf("picked %q, want the unreadable lane after the skipped one", lane.Model)
	}
	if want := []string{"a/m1: 5 percent, under its ask line 10"}; !sameStrings(skipped, want) {
		t.Fatalf("skipped %q, want %q", skipped, want)
	}
	if want := []string{"b/m2: quota unreadable, launching anyway: boom"}; !sameStrings(warnings, want) {
		t.Fatalf("warnings %q, want %q", warnings, want)
	}
}

func TestPickLaneNoReaderTakesFirst(t *testing.T) {
	ctx := context.Background()
	lanes := []config.Lane{
		{Harness: "a", Model: "m1"},
		{Harness: "b", Model: "m2"},
	}

	lane, skipped, warnings, err := PickLane(ctx, nil, lanes, askFixed(99))
	if err != nil || lane.Model != "m1" {
		t.Fatalf("nil reader: got %v %v, want the first lane", lane, err)
	}
	if len(skipped) != 0 || len(warnings) != 0 {
		t.Fatalf("nil reader: skipped %q warnings %q, want none", skipped, warnings)
	}

	if _, _, _, err := PickLane(ctx, nil, nil, askFixed(10)); err == nil || err.Error() != "quota: no lanes" {
		t.Fatalf("empty list: got %v, want quota: no lanes", err)
	}

	lane, _, _, err = PickLane(ctx, Checker{}, lanes, askFixed(99))
	if err != nil || lane.Model != "m1" {
		t.Fatalf("checker without a command: got %v %v, want the first lane", lane, err)
	}
}
