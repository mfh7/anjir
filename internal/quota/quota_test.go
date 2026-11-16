package quota

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
)

func fakeRun(out string) func(ctx context.Context, argv []string, env []string) (string, error) {
	return func(ctx context.Context, argv []string, env []string) (string, error) {
		return out, nil
	}
}

func TestPercentEmptyCmd(t *testing.T) {
	c := Checker{}
	pct, checked, err := c.Percent(context.Background(), config.Lane{Harness: "pi", Model: "m"})
	if checked || err != nil || pct != 0 {
		t.Fatalf("got %d %v %v, want no check", pct, checked, err)
	}
}

func TestPercentParses(t *testing.T) {
	cases := []struct {
		out  string
		want int
	}{
		{"42\n", 42},
		{"42%\n", 42},
		{"0\n", 0},
		{"100 extra text\n", 100},
		{"7\n8\n", 7},
	}
	for _, tc := range cases {
		c := Checker{Cmd: "x", Run: fakeRun(tc.out)}
		got, checked, err := c.Percent(context.Background(), config.Lane{})
		if !checked || err != nil || got != tc.want {
			t.Errorf("out %q: got %d %v %v, want %d", tc.out, got, checked, err, tc.want)
		}
	}
}

func TestPercentRejectsBadOutput(t *testing.T) {
	cases := []string{"left: 42\n", "101\n", "-3\n", "\n", "abc\n"}
	for _, out := range cases {
		c := Checker{Cmd: "x", Run: fakeRun(out)}
		if _, _, err := c.Percent(context.Background(), config.Lane{}); err == nil {
			t.Errorf("out %q: want error, got nil", out)
		}
	}
}

func TestPercentNonZeroExitIsError(t *testing.T) {
	c := Checker{Cmd: "x", Run: func(ctx context.Context, argv []string, env []string) (string, error) {
		return "0\n", errors.New("exit status 1")
	}}
	if _, _, err := c.Percent(context.Background(), config.Lane{}); err == nil {
		t.Fatal("want error on non-zero exit, got nil")
	}
}

// Security: lane values with shell metacharacters must arrive only as
// environment values, and the command must never run through a shell.
func TestPercentNoShellLaneEnv(t *testing.T) {
	var gotArgv []string
	var gotEnv []string
	c := Checker{Cmd: `echo "a b" 42`, Run: func(ctx context.Context, argv []string, env []string) (string, error) {
		gotArgv = argv
		gotEnv = env
		return "42\n", nil
	}}
	lane := config.Lane{Harness: "pi", Model: "m; rm -rf $HOME", Effort: "hi && echo $SECRET"}
	if _, _, err := c.Percent(context.Background(), lane); err != nil {
		t.Fatal(err)
	}
	if len(gotArgv) != 3 || gotArgv[0] != "echo" || gotArgv[1] != "a b" || gotArgv[2] != "42" {
		t.Fatalf("argv %q, want no shell interpretation", gotArgv)
	}
	want := []string{"ANJIR_LANE_HARNESS=pi", "ANJIR_LANE_MODEL=m; rm -rf $HOME", "ANJIR_LANE_EFFORT=hi && echo $SECRET"}
	if strings.Join(gotEnv, "|") != strings.Join(want, "|") {
		t.Fatalf("env %q, want %q", gotEnv, want)
	}
}

func TestSplitArgv(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"/bin/sh -c x", []string{"/bin/sh", "-c", "x"}},
		{`say "hello world" 5`, []string{"say", "hello world", "5"}},
		{"  spaced  ", []string{"spaced"}},
	}
	for _, tc := range cases {
		got, err := SplitArgv(tc.in)
		if err != nil || strings.Join(got, "|") != strings.Join(tc.want, "|") {
			t.Errorf("SplitArgv(%q) = %q %v, want %q", tc.in, got, err, tc.want)
		}
	}
	if _, err := SplitArgv(`"unterminated`); err == nil {
		t.Error("want error on unterminated quote")
	}
}

func TestPickFirstQualifyingLane(t *testing.T) {
	lanes := []config.Lane{
		{Harness: "a", Model: "m1"},
		{Harness: "b", Model: "m2"},
		{Harness: "c", Model: "m3"},
	}
	calls := 0
	c := Checker{Cmd: "q", Threshold: 20, Run: func(ctx context.Context, argv []string, env []string) (string, error) {
		calls++
		return fmt.Sprintf("%d%%\n", 18+calls), nil // 19, 20, 21 in lane order
	}}
	got, skipped, err := c.Pick(context.Background(), lanes)
	if err != nil {
		t.Fatalf("got error %v", err)
	}
	wantSkip := []string{"a/m1: 19 percent under 20"}
	if strings.Join(skipped, "|") != strings.Join(wantSkip, "|") {
		t.Fatalf("skipped %q, want %q", skipped, wantSkip)
	}
	if got.Model != "m2" {
		t.Fatalf("picked %s, want m2", got.Model)
	}
}

func TestPickSkipReasonsAndError(t *testing.T) {
	lanes := []config.Lane{
		{Harness: "a", Model: "m1"},
		{Harness: "b", Model: "m2"},
	}
	c := Checker{Cmd: "q", Threshold: 20, Run: fakeRun("12\n")}
	_, skipped, err := c.Pick(context.Background(), lanes)
	if err == nil {
		t.Fatal("want error when no lane qualifies")
	}
	want := []string{"a/m1: 12 percent under 20", "b/m2: 12 percent under 20"}
	if strings.Join(skipped, "|") != strings.Join(want, "|") {
		t.Fatalf("skipped %q, want %q", skipped, want)
	}
	if !strings.Contains(err.Error(), "a/m1: 12 percent under 20") {
		t.Fatalf("error %v misses skip reasons", err)
	}
}

func TestPickAtThresholdQualifies(t *testing.T) {
	c := Checker{Cmd: "q", Threshold: 20, Run: fakeRun("20\n")}
	got, _, err := c.Pick(context.Background(), []config.Lane{{Harness: "a", Model: "m"}})
	if err != nil || got.Model != "m" {
		t.Fatalf("got %v %v", got, err)
	}
}

func TestPickEmptyCmdReturnsFirstLane(t *testing.T) {
	c := Checker{Threshold: 99}
	got, _, err := c.Pick(context.Background(), []config.Lane{{Harness: "a", Model: "m1"}, {Harness: "b", Model: "m2"}})
	if err != nil || got.Model != "m1" {
		t.Fatalf("got %v %v", got, err)
	}
}

func TestPickQuotaErrorPropagates(t *testing.T) {
	c := Checker{Cmd: "q", Threshold: 20, Run: func(ctx context.Context, argv []string, env []string) (string, error) {
		return "", errors.New("boom")
	}}
	if _, _, err := c.Pick(context.Background(), []config.Lane{{Harness: "a", Model: "m"}}); err == nil {
		t.Fatal("want error from Percent, got nil")
	}
}

func TestRunExecTimeoutAndCancel(t *testing.T) {
	start := time.Now()
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancel()
	}()
	_, err := runExec(ctx, []string{"sleep", "30"}, nil)
	if err == nil {
		t.Fatal("want error on cancelled context")
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("cancel did not kill the process fast enough: %v", d)
	}
}

func TestRunExecTimeoutDefault(t *testing.T) {
	if defaultTimeout != 10*time.Second {
		t.Fatalf("default timeout %v, want 10s", defaultTimeout)
	}
}

func TestRunExecCappedStdout(t *testing.T) {
	// 1 MiB of zeros through yes(1)-like output; cap at 64 KiB.
	out, err := runExec(context.Background(), []string{"head", "-c", "200000", "/dev/zero"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > maxStdout {
		t.Fatalf("stdout %d bytes, want capped at %d", len(out), maxStdout)
	}
}

func TestRunExecAppendsEnvNoShell(t *testing.T) {
	out, err := runExec(context.Background(), []string{"printenv", "ANJIR_LANE_MODEL"}, []string{"ANJIR_LANE_MODEL=a;b$X"})
	if err != nil {
		t.Fatal(err)
	}
	if out != "a;b$X\n" {
		t.Fatalf("out %q, want lane value verbatim", out)
	}
}

func TestRunExecNonZeroExitIsError(t *testing.T) {
	if _, err := runExec(context.Background(), []string{"false"}, nil); err == nil {
		t.Fatal("want error on exit status 1, got nil")
	}
}

func TestLimitedWriterExactBoundary(t *testing.T) {
	var buf bytes.Buffer
	w := &limitedWriter{buf: &buf, limit: 4}
	w.Write([]byte("ab"))
	if w.full {
		t.Fatal("full after exact partial write")
	}
	w.Write([]byte("cd"))
	if w.full {
		t.Fatal("full at exactly the limit")
	}
	if buf.String() != "abcd" {
		t.Fatalf("buf %q", buf.String())
	}
	w.Write([]byte("ef"))
	if buf.String() != "abcd" || len(buf.Bytes()) > 4 {
		t.Fatalf("buf %q, want capped at 4", buf.String())
	}
}

func TestSplitArgvEdges(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{`echo "x"`, []string{"echo", "x"}},
		{`a"b c"d`, []string{"ab cd"}},
		{"x\ty", []string{"x", "y"}},
		{`"a"`, []string{"a"}},
	}
	for _, tc := range cases {
		got, err := SplitArgv(tc.in)
		if err != nil || strings.Join(got, "|") != strings.Join(tc.want, "|") {
			t.Errorf("SplitArgv(%q) = %q %v, want %q", tc.in, got, err, tc.want)
		}
	}
}

// A quota script that starts a background child which keeps stdout open must
// not hang dispatch: the run ends shortly after the script exits.
func TestRunExecBackgroundChildHoldingStdoutDoesNotHang(t *testing.T) {
	old := waitDelay
	waitDelay = 200 * time.Millisecond
	t.Cleanup(func() { waitDelay = old })

	start := time.Now()
	out, err := runExec(context.Background(), []string{"sh", "-c", "echo 50; sleep 20 & exit 0"}, nil)
	if err != nil {
		t.Fatalf("runExec: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("runExec took %v, want it bounded by the wait delay", elapsed)
	}
	if strings.TrimSpace(out) != "50" {
		t.Fatalf("out = %q, want 50", out)
	}
}

func TestReadResetLine(t *testing.T) {
	out := "42\nunknown line\nreset 2026-11-17T03:00:00+07:00\n"
	c := Checker{Cmd: "x", Run: fakeRun(out)}
	r, checked, err := c.Read(context.Background(), config.Lane{})
	if !checked || err != nil {
		t.Fatalf("got checked %v err %v, want a reading", checked, err)
	}
	if r.Percent != 42 {
		t.Fatalf("percent %d, want 42", r.Percent)
	}
	want := time.Date(2026, 11, 17, 3, 0, 0, 0, time.FixedZone("", 7*3600))
	if !r.HasReset || !r.Reset.Equal(want) {
		t.Fatalf("reset %v has %v, want %v", r.Reset, r.HasReset, want)
	}
}

func TestReadNoResetLine(t *testing.T) {
	c := Checker{Cmd: "x", Run: fakeRun("42\nother text\n")}
	r, checked, err := c.Read(context.Background(), config.Lane{})
	if !checked || err != nil {
		t.Fatalf("got checked %v err %v, want a reading", checked, err)
	}
	if r.Percent != 42 || r.HasReset || !r.Reset.IsZero() {
		t.Fatalf("got %+v, want percent 42 and no reset", r)
	}
}

func TestReadBadResetLineIsError(t *testing.T) {
	outs := []string{
		"42\nreset tomorrow\n",
		"42\nreset \n",
		"42\nreset   \n",
		"42\nreset \nreset 2026-11-17T03:00:00Z\n",
	}
	for _, out := range outs {
		c := Checker{Cmd: "x", Run: fakeRun(out)}
		if _, _, err := c.Read(context.Background(), config.Lane{}); err == nil {
			t.Errorf("out %q: want error on a bad reset line, got nil", out)
		} else if !strings.Contains(err.Error(), "bad reset line") {
			t.Errorf("out %q: error %v misses the bad reset line", out, err)
		}
	}
}

func TestReadFirstResetLineWins(t *testing.T) {
	out := "42\nreset 2026-11-17T03:00:00Z\nreset 2026-11-18T03:00:00Z\n"
	c := Checker{Cmd: "x", Run: fakeRun(out)}
	r, _, err := c.Read(context.Background(), config.Lane{})
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 11, 17, 3, 0, 0, 0, time.UTC)
	if !r.HasReset || !r.Reset.Equal(want) {
		t.Fatalf("reset %v has %v, want the first line %v", r.Reset, r.HasReset, want)
	}
}

func TestPercentUnchangedWithResetLine(t *testing.T) {
	cases := []string{
		"42\nreset 2026-11-17T03:00:00Z\n",
		"42\nreset not-a-time\n",
	}
	for _, out := range cases {
		c := Checker{Cmd: "x", Run: fakeRun(out)}
		pct, checked, err := c.Percent(context.Background(), config.Lane{})
		if !checked || err != nil || pct != 42 {
			t.Errorf("out %q: got %d %v %v, want 42 with no error", out, pct, checked, err)
		}
	}
}

func TestReadEmptyCmd(t *testing.T) {
	c := Checker{}
	r, checked, err := c.Read(context.Background(), config.Lane{Harness: "pi", Model: "m"})
	if checked || err != nil || r != (Reading{}) {
		t.Fatalf("got %+v %v %v, want no check", r, checked, err)
	}
}
