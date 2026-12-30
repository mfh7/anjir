package ctxmeter

import (
	"errors"
	"testing"

	"github.com/mfh7/anjir/v2/assets"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestEmbeddedTableIsNotEmpty(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	if _, err := assets.ModelWindows(); err != nil {
		t.Fatalf("embedded models table: %v", err)
	}
	if w, ok := Window("claude-sonnet-5-5", 0); !ok || w != 1000000 {
		t.Fatalf("Window(sonnet) = %d, %v", w, ok)
	}
	if w, ok := Window("claude-haiku-4-5", 0); !ok || w != 200000 {
		t.Fatalf("Window(haiku 4.5) = %d, %v", w, ok)
	}
}

func TestWindowWithOrder(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	proj := map[string]int{"claude-opus-5-5": 300000, "gpt-x": 128000, "bad": 0}
	tests := []struct {
		name     string
		model    string
		override int
		want     int
		wantOK   bool
	}{
		{"override beats project and table", "claude-opus-5-5", 50000, 50000, true},
		{"project beats table", "claude-opus-5-5", 0, 300000, true},
		{"project for a model not in the table", "gpt-x", 0, 128000, true},
		{"table", "claude-haiku-5-5", 0, 1000000, true},
		{"unknown", "gpt-y", 0, 0, false},
		{"non-positive project value is ignored", "bad", 0, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := WindowWith(tc.model, tc.override, proj)
			if got != tc.want || ok != tc.wantOK {
				t.Fatalf("WindowWith = %d, %v; want %d, %v", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestMeasureWithProjectWindow(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	path := writeTranscript(t, assistant("", `"claude-test-9"`, usageObj("10", "20", "30")))
	if _, err := MeasureWith(path, 0, nil); !errors.Is(err, ErrUnknownWindow) {
		t.Fatalf("err = %v, want ErrUnknownWindow", err)
	}
	got, err := MeasureWith(path, 0, map[string]int{"claude-test-9": 120})
	if err != nil || got.Window != 120 || got.Source != "project" || got.Percent != 50 {
		t.Fatalf("MeasureWith = %+v, %v; want Window 120, Source project, Percent 50", got, err)
	}
}
