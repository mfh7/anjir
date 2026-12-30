package seat

import (
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/proc"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

const whatKey = "seat.manager.background-what"

func setEnv(t *testing.T) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
}

// TestBackgroundWhatIsWrittenWithTheTime: the what setting is written together
// with the background time, from the command of the job.
func TestBackgroundWhatIsWrittenWithTheTime(t *testing.T) {
	setEnv(t)
	f := newJobFixture(t)
	f.setTree(f.job(950, 0))
	f.tick(t)

	if got := f.settings.values[whatKey]; got != "sleep 600" {
		t.Fatalf("%s = %q, want %q", whatKey, got, "sleep 600")
	}
	if got := f.settings.values["seat.manager.background"]; got != f.base.UTC().Format(time.RFC3339) {
		t.Fatalf("background = %q", got)
	}
}

// TestBackgroundWhatNamesOldestAndCountsTheRest: with two jobs the older one is
// named and the other is counted.
func TestBackgroundWhatNamesOldestAndCountsTheRest(t *testing.T) {
	setEnv(t)
	f := newJobFixture(t)
	older := f.job(950, 0)
	older.cmd = "/bin/zsh -c source /h/.claude/shell-snapshots/s.sh && eval 'make all' < /dev/null && pwd -P >| /tmp/x"
	older.started = f.base.Add(-time.Hour)
	f.setTree(f.job(960, 0), older)
	f.tick(t)

	if got := f.settings.values[whatKey]; got != "make all (+1 more)" {
		t.Fatalf("%s = %q, want %q", whatKey, got, "make all (+1 more)")
	}
}

// TestBackgroundWhatIsEmptiedWhenTheJobIsGone: the tick that sees no job empties
// the what setting together with the time, once.
func TestBackgroundWhatIsEmptiedWhenTheJobIsGone(t *testing.T) {
	setEnv(t)
	f := newJobFixture(t)
	f.setTree(f.job(950, 0))
	f.tick(t)

	f.at(time.Minute)
	f.setTree()
	f.tick(t)
	if f.settings.values[whatKey] != "" || f.settings.values["seat.manager.background"] != "" {
		t.Fatalf("settings = %v, want both empty", f.settings.values)
	}
	n := countPrefix(f.settings.writes, whatKey+"=")
	f.at(2 * time.Minute)
	f.tick(t)
	if got := countPrefix(f.settings.writes, whatKey+"="); got != n {
		t.Fatalf("what written again with no job: %v", f.settings.writes)
	}
}

// TestJobWhatCutsToSixtyRunesAndFlattensNewlines: the command is cut to 60 runes
// before the suffix, and a newline is a space.
func TestJobWhatCutsToSixtyRunesAndFlattensNewlines(t *testing.T) {
	long := "echo " + strings.Repeat("é", 100) + "\nsecond line"
	jobs := []proc.Proc{{PID: 1, Command: "x /shell-snapshots/ && eval '" + long + "'", Elapsed: time.Minute}, {PID: 2, Command: "y", Elapsed: time.Second}}
	got := jobWhat(jobs)
	want := "echo " + strings.Repeat("é", 55) + " (+1 more)"
	if got != want {
		t.Fatalf("jobWhat = %q, want %q", got, want)
	}
	flat := jobWhat([]proc.Proc{{Command: "a\nb\n\nc"}})
	if flat != "a b c" {
		t.Fatalf("flatten = %q", flat)
	}
	if jobWhat(nil) != "" {
		t.Fatal("no job must give an empty text")
	}
}
