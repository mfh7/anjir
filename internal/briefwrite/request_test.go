package briefwrite

import (
	"os"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestMain sets HOME and CLAUDE_CONFIG_DIR to temp directories before any test
// runs, so no test reads or writes the real user's home. The guard of
// internal/testenv asks for one TestMain per test directory; it sits here
// because this ticket's scope owns no home_main_test.go, and a later ticket may
// move it there with no change of body.
func TestMain(m *testing.M) {
	os.Exit(testenv.Main(m))
}

// wantsErr fails unless err's text is exactly want.
func wantsErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("Parse returned no error, want %q", want)
	}
	if got := err.Error(); got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
}

func TestParseRefusesNewModeWithoutOut(t *testing.T) {
	_, err := Parse([]string{"--from", "n.md"})
	wantsErr(t, err, "brief write: --out is required in new mode")
}

func TestParseRefusesFixModeWithoutOut(t *testing.T) {
	_, err := Parse([]string{"--fix", "D-1", "--brief", "b.md"})
	wantsErr(t, err, "brief write: --out is required in fix mode")
}

func TestParseRefusesFixModeWithoutBrief(t *testing.T) {
	_, err := Parse([]string{"--fix", "D-1", "--out", "o.md"})
	wantsErr(t, err, "brief write: --brief is required in fix mode")
}

func TestParseRefusesFromWithBriefOrFix(t *testing.T) {
	tests := [][]string{
		{"--from", "n.md", "--fix", "D-1", "--out", "o.md"},
		{"--from", "n.md", "--brief", "b.md", "--out", "o.md"},
	}
	for _, args := range tests {
		_, err := Parse(args)
		wantsErr(t, err, "brief write: --from and --brief/--fix do not mix")
	}
}

func TestParseRefusesUnknownFlag(t *testing.T) {
	_, err := Parse([]string{"--from", "n.md", "--out", "o.md", "--nope"})
	wantsErr(t, err, `brief write: unknown flag "--nope"`)
}

func TestParseRefusesDetachWithValue(t *testing.T) {
	_, err := Parse([]string{"--from", "n.md", "--out", "o.md", "--detach=yes"})
	wantsErr(t, err, `brief write: unknown flag "--detach=yes"`)
}

func TestParseRefusesFlagWithoutValue(t *testing.T) {
	tests := [][]string{
		{"--from", "n.md", "--out"},
		{"--from", "n.md", "--out="},
		{"--from", "n.md", "--out", ""},
	}
	for _, args := range tests {
		_, err := Parse(args)
		wantsErr(t, err, "brief write: --out takes a value")
	}
}

func TestParseRefusesFlagAsValue(t *testing.T) {
	_, err := Parse([]string{"--from", "n.md", "--out", "--detach"})
	wantsErr(t, err, "brief write: --out takes a value")

	req, err := Parse([]string{"--from", "n.md", "--out=--x"})
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if req.Out != "--x" {
		t.Fatalf("Out = %q, want %q", req.Out, "--x")
	}
	if req.Detach {
		t.Fatal("Detach = true, want false")
	}
}

func TestParseRefusesBareWord(t *testing.T) {
	_, err := Parse([]string{"--from", "n.md", "--out", "o.md", "extra"})
	wantsErr(t, err, `brief write: unexpected argument "extra"`)
}

func TestParseRefusesRepeatedFlag(t *testing.T) {
	_, err := Parse([]string{"--from", "n.md", "--out", "a.md", "--out=b.md"})
	wantsErr(t, err, "brief write: --out is given twice")
}

func TestParseRefusesNoMode(t *testing.T) {
	tests := [][]string{
		{"--out", "o.md"},
		{"--brief", "b.md", "--out", "o.md"},
	}
	for _, args := range tests {
		_, err := Parse(args)
		wantsErr(t, err, "brief write: no mode: give --from for a new brief or --fix for a fix round")
	}
}

// TestParseRefusalOrder pins which refusal wins when one call has more than
// one fault: token errors in argument order, then the mix, then no mode, then
// --brief in fix mode, then --out.
func TestParseRefusalOrder(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "unknown flag before a missing value",
			args: []string{"--nope", "--out"},
			want: `brief write: unknown flag "--nope"`,
		},
		{
			name: "takes a value beats given twice at one token",
			args: []string{"--from", "n.md", "--out=a", "--out="},
			want: "brief write: --out takes a value",
		},
		{
			name: "bare word before an unknown flag",
			args: []string{"extra", "--nope", "--from", "n.md", "--out", "o.md"},
			want: `brief write: unexpected argument "extra"`,
		},
		{
			name: "mix before a missing out",
			args: []string{"--from", "n.md", "--fix", "D-1"},
			want: "brief write: --from and --brief/--fix do not mix",
		},
		{
			name: "no mode before a missing out",
			args: []string{"--brief", "b.md"},
			want: "brief write: no mode: give --from for a new brief or --fix for a fix round",
		},
		{
			name: "brief before out in fix mode",
			args: []string{"--fix", "D-1"},
			want: "brief write: --brief is required in fix mode",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.args)
			wantsErr(t, err, tc.want)
		})
	}
}

func TestParseAcceptsNewMode(t *testing.T) {
	req, err := Parse([]string{"--from=n.md", "--out", "o.md"})
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	want := Request{Mode: ModeNew, From: "n.md", Out: "o.md"}
	if req != want {
		t.Fatalf("Request = %+v, want %+v", req, want)
	}
}

func TestParseAcceptsInPlaceFix(t *testing.T) {
	req, err := Parse([]string{"--fix", "D-3", "--brief", "b.md", "--out=b.md", "--detach"})
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	want := Request{Mode: ModeFix, Brief: "b.md", Fix: "D-3", Out: "b.md", Detach: true}
	if req != want {
		t.Fatalf("Request = %+v, want %+v", req, want)
	}
	if req.Out != req.Brief {
		t.Fatalf("Out = %q, Brief = %q, want the same path", req.Out, req.Brief)
	}
}
