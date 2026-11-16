package app

import (
	"strings"
	"testing"
)

// TestHandoffRuleMarker: explicit rule markers are refused, everything else is
// state text and passes.
func TestHandoffRuleMarker(t *testing.T) {
	tests := []struct {
		name string
		text string
		line int // 0 means no marker
	}{
		{"word alone", "RULES", 1},
		{"colon", "RULES:", 1},
		{"indented binding", "  Rules (binding)", 1},
		{"binding upper in line", "- model must be haiku (BINDING)", 1},
		{"mixed case colon with text", "rules: use haiku", 1},
		{"second line", "STATE: ok\nRULES (binding)", 2},
		{"first of two", "a\nRULES\nb (binding)", 2},
		{"rules of thumb", "STATE: rules of thumb are in the skill", 0},
		{"rules of thumb line start", "rules of thumb", 0},
		{"ruleset", "The ruleset changed", 0},
		{"RULESET", "RULESET", 0},
		{"always", "NEXT: always rebase", 0},
		{"binding without parens", "binding decision D-3", 0},
		{"empty", "", 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := handoffRuleMarker(tc.text)
			if tc.line == 0 {
				if err != nil {
					t.Fatalf("handoffRuleMarker(%q) = %v, want nil", tc.text, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("handoffRuleMarker(%q) = nil, want error", tc.text)
			}
			want := "handoff: line " + string(rune('0'+tc.line)) + " looks like a rule ("
			if !strings.HasPrefix(err.Error(), want) {
				t.Fatalf("error = %q, want prefix %q", err, want)
			}
			if !strings.Contains(err.Error(), `record rules with: anjir2 decision add "<question>" "<answer>" --by user|architect|delegate`) {
				t.Fatalf("error %q does not point to the decision command", err)
			}
		})
	}
}

// TestHandoffRuleMarkerCutsLine: the offending line is cut to 80 characters.
func TestHandoffRuleMarkerCutsLine(t *testing.T) {
	err := handoffRuleMarker("RULES: " + strings.Repeat("x", 200))
	if err == nil {
		t.Fatal("want error")
	}
	if strings.Contains(err.Error(), strings.Repeat("x", 80)) {
		t.Fatalf("line not cut: %v", err)
	}
	if !strings.Contains(err.Error(), "RULES: "+strings.Repeat("x", 73)+`"`) {
		t.Fatalf("want the first 80 characters, got %v", err)
	}
}

// TestStatusDecisionsBeforeHandoff: `anjir2 status` prints the decisions, the
// win line, then the handoff.
func TestStatusDecisionsBeforeHandoff(t *testing.T) {
	repo := fullSessionFixture(t)
	assertDecisionsFirst(t, runStatus(t, repo))
}
