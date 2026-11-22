package flagcheck

import (
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
)

// namedBrief is a brief whose launch line, line 4, carries the flags and whose
// body is the given text.
func namedBrief(body string) ([]byte, briefcheck.Launch) {
	lines := []string{"# brief", "", body,
		`anjir2 run "do it" --scope internal/app/new.go --new internal/app --require-tests TestThing`}
	return []byte(strings.Join(lines, "\n") + "\n"), briefcheck.Launch{
		Line:          4,
		Scope:         []string{"internal/app/new.go"},
		New:           []string{"internal/app"},
		RequiredTests: []string{"TestThing"},
	}
}

// TestLaunchListsNamedInBrief: every flag value must appear in the brief
// outside its launch line; a base name at a path boundary is enough, a name
// inside a longer word is not.
func TestLaunchListsNamedInBrief(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want []string
	}{
		{
			name: "only the launch line names them",
			body: "",
			want: []string{
				"launch: --scope internal/app/new.go is not named elsewhere in the brief",
				"launch: --new internal/app is not named elsewhere in the brief",
				"launch: --require-tests TestThing is not named elsewhere in the brief",
			},
		},
		{
			name: "the base name is enough",
			body: "Edit new.go in the app folder; TestThing proves it.",
			want: nil,
		},
		{
			name: "a longer word is not a name",
			body: "Edit new.gox in the happy folder; TestThingExtra proves it.",
			want: []string{
				"launch: --scope internal/app/new.go is not named elsewhere in the brief",
				"launch: --new internal/app is not named elsewhere in the brief",
				"launch: --require-tests TestThing is not named elsewhere in the brief",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text, l := namedBrief(tc.body)
			got := Named(text, l)
			var texts []string
			for _, line := range got {
				if line.Tag != briefcheck.TagFail {
					t.Errorf("line %#v is not a finding", line)
				}
				texts = append(texts, line.Text)
			}
			if !slices.Equal(texts, tc.want) {
				t.Fatalf("findings = %q, want %q", texts, tc.want)
			}
		})
	}
}
