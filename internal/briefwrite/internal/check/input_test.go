package check

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// wantsReadErr fails unless Read's error text is exactly want.
func wantsReadErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("Read returned no error, want %q", want)
	}
	if got := err.Error(); got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
}

// wantsReadErrPrefix fails unless Read's error text starts with prefix.
func wantsReadErrPrefix(t *testing.T, err error, prefix string) {
	t.Helper()
	if err == nil {
		t.Fatalf("Read returned no error, want prefix %q", prefix)
	}
	if got := err.Error(); !strings.HasPrefix(got, prefix) {
		t.Fatalf("error = %q, want prefix %q", got, prefix)
	}
}

// writeInputFile writes body to name in dir and returns the path.
func writeInputFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return path
}

// failingLookup fails the test when Read calls it.
func failingLookup(t *testing.T) Lookup {
	t.Helper()
	return func() ([]Decision, error) {
		t.Fatal("Lookup was called, want no call")
		return nil, nil
	}
}

func TestReadRefusesMissingInputFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "note.md")
	_, err := Read(Request{Mode: ModeNew, From: path, Out: filepath.Join(dir, "out.md")}, nil)
	wantsReadErr(t, err, "brief write: the input file "+path+" does not exist")
}

func TestReadRefusesMissingFixFile(t *testing.T) {
	dir := t.TempDir()
	brief := writeInputFile(t, dir, "brief.md", "a brief\n")
	out := filepath.Join(dir, "out.md")
	for _, fix := range []string{"D-", "D-12x", "d-12"} {
		t.Run(fix, func(t *testing.T) {
			t.Chdir(dir)
			_, err := Read(Request{Mode: ModeFix, Brief: brief, Fix: fix, Out: out}, failingLookup(t))
			wantsReadErr(t, err, "brief write: the input file "+fix+" does not exist")
		})
	}
}

func TestReadRefusesUnreadableInputFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows ignores permission bits, so the file stays readable")
	}
	if os.Geteuid() == 0 {
		t.Skip("root reads a file with mode 0o000")
	}
	dir := t.TempDir()
	path := writeInputFile(t, dir, "note.md", "a note\n")
	if err := os.Chmod(path, 0o000); err != nil {
		t.Fatalf("Chmod: %v", err)
	}
	_, err := Read(Request{Mode: ModeNew, From: path, Out: filepath.Join(dir, "out.md")}, nil)
	wantsReadErrPrefix(t, err, "brief write: read the input file "+path+": ")
}

func TestReadRefusesNonRegularInput(t *testing.T) {
	dir := t.TempDir()
	_, err := Read(Request{Mode: ModeNew, From: dir, Out: filepath.Join(dir, "out.md")}, nil)
	wantsReadErr(t, err, "brief write: the input file "+dir+" is not a regular file")
}

func TestReadRefusesBadPreconditions(t *testing.T) {
	dir := t.TempDir()
	brief := writeInputFile(t, dir, "brief.md", "a brief\n")
	tests := []struct {
		name string
		req  Request
		want string
	}{
		{"zero mode", Request{}, `brief write: unknown mode ""`},
		{"unknown mode", Request{Mode: Mode("other")}, `brief write: unknown mode "other"`},
		{"nil lookup", Request{Mode: ModeFix, Brief: brief, Fix: "D-7"}, "brief write: no decision lookup"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Read(tc.req, nil)
			wantsReadErr(t, err, tc.want)
		})
	}
}

func TestReadRefusesEmptyInputFile(t *testing.T) {
	dir := t.TempDir()
	path := writeInputFile(t, dir, "note.md", "")
	_, err := Read(Request{Mode: ModeNew, From: path, Out: filepath.Join(dir, "out.md")}, nil)
	wantsReadErr(t, err, "brief write: the input file "+path+" is empty")
}

func TestReadRefusesInputOverCap(t *testing.T) {
	dir := t.TempDir()
	big := writeInputFile(t, dir, "big.md", strings.Repeat("a", MaxBytes+1))
	brief := writeInputFile(t, dir, "brief.md", "a brief\n")
	out := filepath.Join(dir, "out.md")
	tests := []struct {
		name string
		req  Request
	}{
		{"From", Request{Mode: ModeNew, From: big, Out: out}},
		{"fix list", Request{Mode: ModeFix, Brief: brief, Fix: big, Out: out}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Read(tc.req, nil)
			wantsReadErr(t, err, "brief write: the input file "+big+" is over 128 KiB (131072 bytes)")
		})
	}
}

func TestReadAcceptsInputAtCap(t *testing.T) {
	dir := t.TempDir()
	body := strings.Repeat("a", MaxBytes)
	path := writeInputFile(t, dir, "note.md", body)
	in, err := Read(Request{Mode: ModeNew, From: path, Out: filepath.Join(dir, "out.md")}, nil)
	if err != nil {
		t.Fatalf("Read returned error: %v", err)
	}
	if in.Note != body {
		t.Fatalf("Note does not hold all %d bytes of the file", MaxBytes)
	}
}

func TestReadRefusesUnknownDecision(t *testing.T) {
	dir := t.TempDir()
	brief := writeInputFile(t, dir, "brief.md", "a brief\n")
	lookup := func() ([]Decision, error) {
		return []Decision{{ID: 7, Answer: "yes"}}, nil
	}
	_, err := Read(Request{Mode: ModeFix, Brief: brief, Fix: "D-0"}, lookup)
	wantsReadErr(t, err, "brief write: there is no decision D-0")
}

func TestReadRefusesDecisionPastInt64(t *testing.T) {
	dir := t.TempDir()
	brief := writeInputFile(t, dir, "brief.md", "a brief\n")
	const id = "D-99999999999999999999"
	_, err := Read(Request{Mode: ModeFix, Brief: brief, Fix: id}, failingLookup(t))
	wantsReadErr(t, err, "brief write: there is no decision "+id)
}

func TestReadRefusesLookupError(t *testing.T) {
	dir := t.TempDir()
	brief := writeInputFile(t, dir, "brief.md", "a brief\n")
	lookupErr := errors.New("ledger unavailable")
	lookup := func() ([]Decision, error) { return nil, lookupErr }
	_, err := Read(Request{Mode: ModeFix, Brief: brief, Fix: "D-7"}, lookup)
	wantsReadErr(t, err, "brief write: read the decisions: "+lookupErr.Error())
}

func TestReadRefusesOpenDecision(t *testing.T) {
	dir := t.TempDir()
	brief := writeInputFile(t, dir, "brief.md", "a brief\n")
	lookup := func() ([]Decision, error) {
		return []Decision{{ID: 7, Open: true}}, nil
	}
	_, err := Read(Request{Mode: ModeFix, Brief: brief, Fix: "D-7"}, lookup)
	wantsReadErr(t, err, "brief write: decision D-7 is still open; the user has not answered it")
}

func TestReadRefusesEmptyFixList(t *testing.T) {
	dir := t.TempDir()
	brief := writeInputFile(t, dir, "brief.md", "a brief\n")
	fixList := writeInputFile(t, dir, "fix.md", "")
	_, err := Read(Request{Mode: ModeFix, Brief: brief, Fix: fixList}, nil)
	wantsReadErr(t, err, "brief write: the fix list "+fixList+" is empty")
}

// TestReadRefusalOrder pins that a missing Brief is refused before the decision
// or the fix-list file is read, even when that second input is also at fault.
func TestReadRefusalOrder(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing-brief.md")
	tests := []struct {
		name   string
		req    Request
		lookup Lookup
	}{
		{
			name:   "before the decision",
			req:    Request{Mode: ModeFix, Brief: missing, Fix: "D-7"},
			lookup: failingLookup(t),
		},
		{
			name: "before the fix list",
			req:  Request{Mode: ModeFix, Brief: missing, Fix: filepath.Join(dir, "missing-fix.md")},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Read(tc.req, tc.lookup)
			wantsReadErr(t, err, "brief write: the input file "+missing+" does not exist")
		})
	}
}

func TestReadNewModeReadsNote(t *testing.T) {
	dir := t.TempDir()
	const note = "a design note\n"
	path := writeInputFile(t, dir, "note.md", note)
	in, err := Read(Request{Mode: ModeNew, From: path, Out: filepath.Join(dir, "out.md")}, nil)
	if err != nil {
		t.Fatalf("Read returned error: %v", err)
	}
	if in.Note != note {
		t.Fatalf("Note = %q, want %q", in.Note, note)
	}
	if in.Brief != "" || in.FixList != "" || in.Decision != nil {
		t.Fatalf("Inputs = %+v, want only Note set", in)
	}
}

func TestReadFixModeCarriesDecisionAnswer(t *testing.T) {
	dir := t.TempDir()
	const briefText = "a brief\n"
	brief := writeInputFile(t, dir, "brief.md", briefText)
	const answer = "the user chose option B\n"
	lookup := func() ([]Decision, error) {
		return []Decision{
			{ID: 3, Answer: "another answer"},
			{ID: 7, Answer: answer},
		}, nil
	}
	in, err := Read(Request{Mode: ModeFix, Brief: brief, Fix: "D-7"}, lookup)
	if err != nil {
		t.Fatalf("Read returned error: %v", err)
	}
	if in.Brief != briefText {
		t.Fatalf("Brief = %q, want %q", in.Brief, briefText)
	}
	if in.FixList != "" {
		t.Fatalf("FixList = %q, want empty", in.FixList)
	}
	if in.Decision == nil {
		t.Fatal("Decision = nil, want the decision D-7")
	}
	if in.Decision.ID != 7 || in.Decision.Answer != answer || in.Decision.Open {
		t.Fatalf("Decision = %+v, want id 7, the answer text and Open false", *in.Decision)
	}
}

func TestReadFixModeReadsFixList(t *testing.T) {
	dir := t.TempDir()
	const briefText = "a brief\n"
	const fixText = "- do this\n- do that\n"
	brief := writeInputFile(t, dir, "brief.md", briefText)
	fixList := writeInputFile(t, dir, "fix.md", fixText)
	in, err := Read(Request{Mode: ModeFix, Brief: brief, Fix: fixList}, nil)
	if err != nil {
		t.Fatalf("Read returned error: %v", err)
	}
	if in.Brief != briefText {
		t.Fatalf("Brief = %q, want %q", in.Brief, briefText)
	}
	if in.FixList != fixText {
		t.Fatalf("FixList = %q, want %q", in.FixList, fixText)
	}
	if in.Decision != nil {
		t.Fatalf("Decision = %+v, want nil", in.Decision)
	}
}
