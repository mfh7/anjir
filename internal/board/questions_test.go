package board

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

func TestQuestionLinesOnlyOpenOnOneLine(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	ds := []ledger.Decision{
		{ID: 1, Question: "a\nb", Open: true},
		{ID: 2, Question: "done", Answer: "x"},
		{ID: 4, Question: "c", Open: true},
	}
	want := []string{"D-1 a b", "D-4 c"}
	if got := QuestionLines(ds); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := QuestionLines(nil); len(got) != 0 {
		t.Errorf("got %q for none", got)
	}
}
