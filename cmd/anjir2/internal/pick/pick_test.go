package pick

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/term"
)

// piModels is a model list in pi's order, with the mockup's names.
func piModels() []Item {
	return []Item{
		{"kenari/deepseek-v4-1-flash", "1.1M"},
		{"kenari/gpt-6-2-sol", "920K"},
		{"openai/gpt-6.2-sol", "272K"},
		{"openai/gpt-6.1-sol", "272K"},
		{"anthropic/claude-sonnet-5-5", "1.0M"},
	}
}

// typeText types s as a user at the keyboard would, one input per character.
func typeText(l *List, s string) {
	for _, r := range s {
		l.Apply(term.Input{Key: term.KeyRune, Rune: r})
	}
}

// TestLinesMockupFrames: the frames of the approved mockup, line for line: a
// filtered model list with its as-typed row (c), a list that cannot be counted
// with its hint (d), the harness list without a filter line (a), a narrow
// frame that cuts a long name and keeps the notes in one column (f), and a list
// longer than the frame with its "… N more" line.
func TestLinesMockupFrames(t *testing.T) {
	filtered := &List{Title: "Code-reviewer seat: pick a model for pi", Counts: true, Items: piModels(), Typed: true}
	typeText(filtered, "sol")
	suggested := &List{Title: "Code-writer seat: pick a model for claude", Note: "claude cannot list its models; anjir2's suggestions",
		Items: []Item{{Name: "fable"}, {Name: "opus"}, {Name: "sonnet"}}, Typed: true, Hint: "type another name to use it as typed"}
	harnesses := &List{Title: "Code-writer seat: pick a harness", Note: "↑↓ move, Enter pick, Esc skip", NoFilter: true,
		Items: []Item{{"pi", "found 0.88.3"}, {"opencode", "found 1.4.2"}, {"claude", "found 2.3.0"}}}
	narrow := &List{Title: "Code-reviewer: model for pi", Counts: true, Items: piModels()}
	var many []Item
	for i := range 160 {
		many = append(many, Item{fmt.Sprintf("p/model-%03d", i), "272K"})
	}
	long := &List{Title: "Code-writer seat: pick a model for pi", Counts: true, Note: "type to filter, Enter pick, Esc skip", Items: many}

	for _, tc := range []struct {
		name          string
		l             *List
		width, height int
		want          []string
	}{
		{"filtered (c)", filtered, 80, 10, []string{
			"Code-reviewer seat: pick a model for pi (5; 3 match)",
			"  filter: sol_",
			"  > kenari/gpt-6-2-sol           920K",
			"    openai/gpt-6.2-sol           272K",
			"    openai/gpt-6.1-sol           272K",
			`    use "sol" as typed`,
		}},
		{"no list (d)", suggested, 100, 10, []string{
			"Code-writer seat: pick a model for claude (claude cannot list its models; anjir2's suggestions)",
			"  filter: _",
			"  > fable",
			"    opus",
			"    sonnet",
			"    type another name to use it as typed",
		}},
		{"harnesses (a)", harnesses, 80, 10, []string{
			"Code-writer seat: pick a harness (↑↓ move, Enter pick, Esc skip)",
			"  > pi        found 0.88.3",
			"    opencode  found 1.4.2",
			"    claude    found 2.3.0",
		}},
		{"narrow (f)", narrow, 36, 10, []string{
			"Code-reviewer: model for pi (5)",
			"  filter: _",
			"  > kenari/deepseek-v4-1-flash  1.1M",
			"    kenari/gpt-6-2-sol          920K",
			"    openai/gpt-6.2-sol          272K",
			"    openai/gpt-6.1-sol          272K",
			"    anthropic/claude-sonnet-5…  1.0M",
		}},
		{"more", long, 60, 6, []string{
			"Code-writer seat: pick a model for pi (160; type to filter,…",
			"  filter: _",
			"  > p/model-000  272K",
			"    p/model-001  272K",
			"    p/model-002  272K",
			"    … 157 more",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.l.Lines(tc.width, tc.height); !slices.Equal(got, tc.want) {
				t.Errorf("Lines(%d, %d) =\n%s\nwant\n%s", tc.width, tc.height, strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}

// TestLinesScrollKeepsCursor: past the frame's rows the cursor's row is the
// last one shown, and the "… N more" line counts the rows under it.
func TestLinesScrollKeepsCursor(t *testing.T) {
	l := &List{Title: "T", Items: piModels()}
	for range 3 {
		l.Apply(term.Input{Key: term.KeyDown})
	}
	want := []string{
		"T",
		"  filter: _",
		"    kenari/gpt-6-2-sol           920K",
		"    openai/gpt-6.2-sol           272K",
		"  > openai/gpt-6.1-sol           272K",
		"    … 1 more",
	}
	if got := l.Lines(80, 6); !slices.Equal(got, want) {
		t.Errorf("Lines =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestApplyKeys: the cursor stops at the ends; Enter picks the cursor's name;
// typing filters and Backspace widens again, each putting the cursor on the
// first row; the as-typed row picks the filter; Esc and Ctrl-C cancel; Enter
// on an empty list and typing in a NoFilter list change nothing.
func TestApplyKeys(t *testing.T) {
	enter := term.Input{Key: term.KeyEnter}
	check := func(t *testing.T, l *List, in term.Input, wantDone bool, wantPicked string, wantOK bool) {
		t.Helper()
		done, picked, ok := l.Apply(in)
		if done != wantDone || picked != wantPicked || ok != wantOK {
			t.Fatalf("Apply(%v) = %v, %q, %v; want %v, %q, %v", in, done, picked, ok, wantDone, wantPicked, wantOK)
		}
	}

	l := &List{Items: piModels()}
	check(t, l, term.Input{Key: term.KeyUp}, false, "", false)
	check(t, l, enter, true, "kenari/deepseek-v4-1-flash", true)
	l.Apply(term.Input{Key: term.KeyEnd})
	l.Apply(term.Input{Key: term.KeyDown})
	check(t, l, enter, true, "anthropic/claude-sonnet-5-5", true)
	l.Apply(term.Input{Key: term.KeyHome})
	check(t, l, enter, true, "kenari/deepseek-v4-1-flash", true)

	l = &List{Items: piModels()}
	l.Apply(term.Input{Key: term.KeyDown})
	typeText(l, "6.1")
	if l.Filter() != "6.1" {
		t.Fatalf("Filter = %q, want 6.1", l.Filter())
	}
	check(t, l, enter, true, "openai/gpt-6.1-sol", true)
	l.Apply(term.Input{Key: term.KeyBackspace})
	l.Apply(term.Input{Key: term.KeyBackspace})
	l.Apply(term.Input{Key: term.KeyDown})
	check(t, l, enter, true, "openai/gpt-6.2-sol", true) // filter "6": kenari/gpt-6-2-sol, then openai/gpt-6.2-sol

	l = &List{Items: piModels()}
	typeText(l, "zzz")
	check(t, l, enter, false, "", false)
	l.Typed = true
	check(t, l, enter, true, "zzz", true)

	l = &List{Items: piModels(), Typed: true}
	typeText(l, "sol")
	l.Apply(term.Input{Key: term.KeyEnd})
	check(t, l, enter, true, "sol", true)

	l = &List{Items: piModels(), NoFilter: true}
	typeText(l, "o")
	if l.Filter() != "" {
		t.Fatalf("NoFilter list took a filter %q", l.Filter())
	}
	check(t, l, term.Input{Key: term.KeyEsc}, true, "", false)
	check(t, l, term.Input{Key: term.KeyQuit}, true, "", false)
}

// frame is the bytes Run writes for one frame of lines after moving up over a
// last frame of up lines (0: the first frame).
func frame(up int, lines []string) string {
	b := ""
	if up > 0 {
		b = fmt.Sprintf("\x1b[%dA", up)
	}
	for _, line := range lines {
		b += "\r\x1b[K" + line + "\r\n"
	}
	return b + "\x1b[J"
}

// TestRun: Run writes every frame, the first and one after each key before
// Enter, each over the last one and at most height-1 lines (Lines' frames are
// pinned above), and returns the name Enter picks; the end of the input
// cancels.
func TestRun(t *testing.T) {
	keys := []term.Input{{Key: term.KeyRune, Rune: 'o'}, {Key: term.KeyRune, Rune: 'p'}, {Key: term.KeyDown}, {Key: term.KeyEnter}}
	for _, height := range []int{10, 5} {
		in := make(chan term.Input, len(keys))
		for _, k := range keys {
			in <- k
		}
		close(in)
		var out bytes.Buffer
		picked, ok, err := Run(in, &out, &List{Title: "T", Items: piModels()}, 80, height)
		if err != nil || !ok || picked != "openai/gpt-6.1-sol" {
			t.Fatalf("height %d: Run = %q, %v, %v; want openai/gpt-6.1-sol, true, nil", height, picked, ok, err)
		}
		replay := &List{Title: "T", Items: piModels()}
		lines := replay.Lines(80, height-1)
		want := frame(0, lines)
		for _, k := range keys[:3] {
			replay.Apply(k)
			next := replay.Lines(80, height-1)
			want += frame(len(lines), next)
			lines = next
		}
		if got := out.String(); got != want {
			t.Errorf("height %d: Run wrote\n%q\nwant\n%q", height, got, want)
		}
	}
	empty := make(chan term.Input)
	close(empty)
	if picked, ok, err := Run(empty, &bytes.Buffer{}, &List{Items: piModels()}, 80, 10); ok || picked != "" || err != nil {
		t.Errorf("Run on an ended input = %q, %v, %v; want \"\", false, nil", picked, ok, err)
	}
}

// failWriter fails its write number fail (1 is the first).
type failWriter struct{ n, fail int }

func (w *failWriter) Write(p []byte) (int, error) {
	if w.n++; w.n == w.fail {
		return 0, errors.New("write failed")
	}
	return len(p), nil
}

// TestRunWriteError: a failed frame write ends Run at once with that error and
// no pick, at the first frame and at a redraw, even with Enter queued.
func TestRunWriteError(t *testing.T) {
	for _, fail := range []int{1, 2} {
		in := make(chan term.Input, 2)
		in <- term.Input{Key: term.KeyDown}
		in <- term.Input{Key: term.KeyEnter}
		close(in)
		w := &failWriter{fail: fail}
		picked, ok, err := Run(in, w, &List{Items: piModels()}, 80, 10)
		if err == nil || ok || picked != "" || w.n != fail {
			t.Errorf("write %d fails: Run = %q, %v, %v after %d writes; want no pick and the error", fail, picked, ok, err, w.n)
		}
	}
}

// TestBlankItemsAndCase: an item whose name is empty or only spaces is never
// shown, counted, matched or picked; the filter ignores case both ways.
func TestBlankItemsAndCase(t *testing.T) {
	l := &List{Title: "T", Counts: true, Items: []Item{{"", "x"}, {"  ", "y"}, {"opus", ""}, {"Big-SOL", ""}}}
	want := []string{"T (2)", "  filter: _", "  > opus", "    Big-SOL"}
	if got := l.Lines(80, 10); !slices.Equal(got, want) {
		t.Errorf("Lines =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	typeText(l, " ")
	if done, _, _ := l.Apply(term.Input{Key: term.KeyEnter}); done {
		t.Error(`filter " ": Enter picked a blank item`)
	}
	l = &List{Items: append(piModels(), Item{Name: "Big-SOL"})}
	typeText(l, "SOL")
	l.Apply(term.Input{Key: term.KeyEnd})
	if _, picked, _ := l.Apply(term.Input{Key: term.KeyEnter}); picked != "Big-SOL" || len(l.matches()) != 4 {
		t.Errorf(`filter "SOL": %d matches, End picks %q; want 4 and Big-SOL`, len(l.matches()), picked)
	}
}

// TestLinesShortFrame: at the minimum height 3 the cursor's row is drawn and
// the "… N more" line gives way to it, below it Lines still draws head, filter
// and cursor row, and a long filter shows its typed tail.
func TestLinesShortFrame(t *testing.T) {
	two := []Item{{Name: "opus"}, {Name: "sonnet"}}
	l := &List{Title: "T", Items: two, Typed: true}
	typeText(l, "o")
	for _, tc := range []struct {
		key    term.Key
		height int
		last   []string
	}{
		{term.KeyHome, 3, []string{"  > opus"}},
		{term.KeyEnd, 3, []string{`  > use "o" as typed`}},
		{term.KeyHome, 2, []string{"  > opus"}},
		{term.KeyEnd, 4, []string{"    sonnet", `  > use "o" as typed`}},
	} {
		l.Apply(term.Input{Key: tc.key})
		want := append([]string{"T", "  filter: o_"}, tc.last...)
		if got := l.Lines(80, tc.height); !slices.Equal(got, want) {
			t.Errorf("height %d: Lines =\n%s\nwant\n%s", tc.height, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
	typeText(l, "abcdefghijklmno")
	if got := l.Lines(20, 10)[1]; got != "  filter: …hijklmno_" {
		t.Errorf("long filter line = %q, want its typed tail", got)
	}
}
