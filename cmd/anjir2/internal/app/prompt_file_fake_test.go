package app_test

import (
	"context"
	"runtime"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

// TestFakeHerdrFindsReportInMovedPrompt pins that the worker fake reads the
// report instruction from a prompt file: a long temp directory path pushes the
// launch line over the terminal limit and herdr moves the prompt to a file.
func TestFakeHerdrFindsReportInMovedPrompt(t *testing.T) {
	var got string
	f := &fakeHerdr{t: t, onRun: func(_, cmd string) { got = cmd }}
	prompt := strings.Repeat("x", 1000) + " then report T-7 with anjir2 report"
	if err := herdr.New(f).RunCommand(context.Background(), "p1", []string{"agent", prompt}); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		if !strings.Contains(got, `-File "`) || !strings.Contains(got, `.ps1"`) {
			t.Fatalf("the prompt was not moved to a Windows script file: %.200s", got)
		}
	} else if !strings.Contains(got, `"$(cat '`) {
		t.Fatalf("the prompt was not moved to a file: %.200s", got)
	}
	if m := reportRef.FindStringSubmatch(got); m == nil || m[1] != "T-7" {
		t.Fatalf("report instruction not found in %.200s", got)
	}
}
