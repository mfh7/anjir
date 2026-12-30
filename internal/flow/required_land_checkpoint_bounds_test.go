package flow

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestF2RequiredEnabled: the required-tests check is on only when the command
// and at least one name are set (required.go:28).
func TestF2RequiredEnabled(t *testing.T) {
	cases := []struct {
		name  string
		cmd   string
		names []string
		want  bool
	}{
		{"no command, no names", "", nil, false},
		{"no command, one name", "", []string{"TestA"}, false},
		{"command, no names", "go test ./...", nil, false},
		{"command, empty names", "go test ./...", []string{}, false},
		{"command, one name", "go test ./...", []string{"TestA"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rc := requiredCheck{cmd: c.cmd, names: c.names}
			if got := rc.enabled(); got != c.want {
				t.Fatalf("enabled() = %v, want %v", got, c.want)
			}
		})
	}
}

// TestF2RequiredLimit: maxRequiredTests distinct names are accepted and one
// more is refused, before the duplicate check can mask the limit
// (required.go:55).
func TestF2RequiredLimit(t *testing.T) {
	names := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("TestF2Name%02d", i)
		}
		return out
	}
	if err := ValidateRequiredTests(names(maxRequiredTests)); err != nil {
		t.Fatalf("ValidateRequiredTests(%d distinct names) = %v, want nil", maxRequiredTests, err)
	}
	err := ValidateRequiredTests(names(maxRequiredTests + 1))
	if err == nil {
		t.Fatalf("ValidateRequiredTests(%d distinct names) = nil, want the limit refusal", maxRequiredTests+1)
	}
	if want := fmt.Sprintf("at most %d required tests", maxRequiredTests); !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want it to name %q", err, want)
	}

	flag := strings.Join(names(maxRequiredTests), ",")
	if got, err := ParseRequiredTests(flag); err != nil || len(got) != maxRequiredTests {
		t.Fatalf("ParseRequiredTests(%d names) = %d names, %v; want %d names, nil", maxRequiredTests, len(got), err, maxRequiredTests)
	}
	if _, err := ParseRequiredTests(flag + ",TestF2OneMore"); err == nil {
		t.Fatalf("ParseRequiredTests(%d names) = nil error, want the limit refusal", maxRequiredTests+1)
	}
}

// TestF2RequiredGateOutput: the command's output is folded into an existing
// output, and an empty output adds neither text nor a newline
// (required.go:128).
func TestF2RequiredGateOutput(t *testing.T) {
	boom := errors.New("exit status 1")
	const mainCmd = "go test ./..."
	const runCmd = "go test -run {names} ./..."
	names := []string{"TestA", "TestB"}
	cases := []struct {
		name     string
		rc       requiredCheck
		out      string
		runnerIn string
		runnerEr error
		wantOut  string
		wantCmd  string
		wantRun  string
		wantErr  string // Error() of the result error; empty means nil
		wantCmdE string // rc.cmd, when the result names it
	}{
		{
			name:     "output appended",
			rc:       requiredCheck{cmd: runCmd, pass: "--- PASS: {name}", names: names},
			out:      "existing",
			runnerIn: "--- PASS: TestA\n--- PASS: TestB",
			wantOut:  "existing\n--- PASS: TestA\n--- PASS: TestB",
			wantRun:  "go test -run TestA|TestB ./...",
		},
		{
			name:    "empty output adds no newline",
			rc:      requiredCheck{cmd: mainCmd},
			out:     "existing",
			wantOut: "existing",
			wantRun: mainCmd,
		},
		{
			name:     "runner error with empty output",
			rc:       requiredCheck{cmd: mainCmd},
			out:      "existing",
			runnerEr: boom,
			wantOut:  "existing",
			wantRun:  mainCmd,
			wantErr:  fmt.Sprintf("test command %q: %v", mainCmd, boom),
			wantCmdE: mainCmd,
		},
		{
			name:     "missing name keeps the output and the name",
			rc:       requiredCheck{cmd: runCmd, pass: "--- PASS: {name}", names: names},
			out:      "existing",
			runnerIn: "--- PASS: TestA",
			wantOut:  "existing\n--- PASS: TestA\nrequired tests missing, skipped or failing: TestB\n",
			wantRun:  "go test -run TestA|TestB ./...",
			wantErr:  requiredErr([]string{"TestB"}).Error(),
			wantCmdE: runCmd,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var gotDir, gotCmd string
			d := Deps{TestRunner: func(_ context.Context, dir, cmd string) (string, error) {
				gotDir, gotCmd = dir, cmd
				return c.runnerIn, c.runnerEr
			}}
			res := d.requiredGate(context.Background(), "/repo/wt", c.rc, c.out)
			if gotDir != "/repo/wt" {
				t.Fatalf("runner dir = %q, want %q", gotDir, "/repo/wt")
			}
			if gotCmd != c.wantRun {
				t.Fatalf("runner cmd = %q, want %q", gotCmd, c.wantRun)
			}
			if res.out != c.wantOut {
				t.Fatalf("out = %q, want %q", res.out, c.wantOut)
			}
			if c.wantErr == "" {
				if res.err != nil {
					t.Fatalf("err = %v, want nil", res.err)
				}
			} else if res.err == nil || res.err.Error() != c.wantErr {
				t.Fatalf("err = %v, want %q", res.err, c.wantErr)
			}
			if c.wantErr == fmt.Sprintf("test command %q: %v", mainCmd, boom) && !errors.Is(res.err, boom) {
				t.Fatalf("err = %v, want it to wrap the runner error", res.err)
			}
			if res.cmd != c.wantCmdE {
				t.Fatalf("result cmd = %q, want %q", res.cmd, c.wantCmdE)
			}
		})
	}
}

// TestF2GateFailureBudget: the failure line keeps room for the error text, its
// output path fits the room left, and the cut is rune-safe.
//
// The four clamp boundaries on this path cannot be killed and are EQUIVALENT:
//
//   - required.go:189 `if budget < 0` -> `<=`: budget is 0 only when the note
//     is exactly 192 runes, and the clamp branch only rewrites a note longer
//     than 193 runes, so a budget of 0 leaves the note whole; both forms then
//     clip the message to 0 runes and the command to 0 runes and return the
//     same line.
//   - required.go:193 `if keep < 0` -> `<=`: keep is maxGateLine-6-1 = 193,
//     a constant, so the branch is never taken in either form.
//   - required.go:208 `if len(msg) > budget` -> `>=`: on equality
//     msg[:budget] holds the same runes as msg.
//   - required.go:213 `if len(cmd) > budget` -> `>=`: on equality
//     cmd[:budget] holds the same runes as cmd.
//
// The cases below pin the behaviour those boundaries guard, including both
// equality cases, so a later change to the arithmetic is still caught.
func TestF2GateFailureBudget(t *testing.T) {
	setGateTestEnv(t)
	// The saved path is 69 runes and its base name 7; it does not sit under
	// the inbox, so the two candidate forms are the full path and the base
	// name.
	saved := "/" + strings.Repeat("d", 60) + "/out.log"
	if got := utf8.RuneCountInString(saved); got != 69 {
		t.Fatalf("saved path has %d runes, want 69", got)
	}
	const inbox = "/inbox"
	const cmd = "go test ./..."
	const baseName = "out.log"

	// Case A: reserve 112 leaves a room of 68 runes for the path
	// (200 - 6 - 2 - 11 - 1 - 112): one rune short of the 69-rune full path,
	// so the base name is used. Both arithmetic mutants at required.go:184
	// widen the room (by 2, or by 2*reserve), the 69-rune path then fits, and
	// the line changes.
	t.Run("room one below the full path", func(t *testing.T) {
		errText := strings.Repeat("é", 112)
		want := "fail: " + cmd + ": " + errText + " (output: " + baseName + ")"
		got := gateFailLineReserve(cmd, errors.New(errText), saved, inbox, nil, 112)
		if got != want {
			t.Fatalf("line = %q, want %q", got, want)
		}
		if !utf8.ValidString(got) {
			t.Fatalf("line = %q, want valid UTF-8", got)
		}
		if n := utf8.RuneCountInString(got); n != 151 {
			t.Fatalf("line has %d runes, want 151", n)
		}
	})

	// Case B: a long message is clipped to the budget, by runes, keeping its
	// opening text and the note.
	t.Run("message clipped by runes", func(t *testing.T) {
		errText := strings.Repeat("é", 300)
		clipped := string([]rune(errText)[:174])
		want := "fail: " + clipped + " (output: " + baseName + ")"
		got := gateFailLineReserve(cmd, errors.New(errText), saved, inbox, nil, 300)
		if got != want {
			t.Fatalf("line = %q, want %q", got, want)
		}
		if !utf8.ValidString(got) {
			t.Fatalf("line = %q, want valid UTF-8", got)
		}
		if n := utf8.RuneCountInString(got); n != 198 {
			t.Fatalf("line has %d runes, want 198", n)
		}
	})

	// Case C: a long "not saved" reason is cut to keep the prefix and exactly
	// one closing paren; the line still fits maxGateLine.
	t.Run("not saved reason cut", func(t *testing.T) {
		reason := strings.Repeat("é", 300)
		note := " (output not saved: " + reason + ")"
		wantNote := string([]rune(note)[:193]) + ")"
		want := "fail: " + wantNote
		got := gateFailLineReserve(cmd, errors.New("exit status 1"), saved, inbox, errors.New(reason), 10)
		if got != want {
			t.Fatalf("line = %q, want %q", got, want)
		}
		if !utf8.ValidString(got) {
			t.Fatalf("line = %q, want valid UTF-8", got)
		}
		if n := utf8.RuneCountInString(got); n != 200 {
			t.Fatalf("line has %d runes, want 200", n)
		}
		if !strings.HasSuffix(got, ")") || strings.HasSuffix(got, "))") {
			t.Fatalf("line = %q, want it to end with exactly one \")\"", got)
		}
		if !strings.Contains(got, " (output not saved: ") {
			t.Fatalf("line = %q, want the not-saved note", got)
		}
	})

	// Case D: a message of exactly the budget is kept whole and leaves no room
	// for the command (required.go:208 equality).
	t.Run("message exactly the budget", func(t *testing.T) {
		errText := strings.Repeat("é", 174)
		want := "fail: " + errText + " (output: " + baseName + ")"
		got := gateFailLineReserve(cmd, errors.New(errText), saved, inbox, nil, 112)
		if got != want {
			t.Fatalf("line = %q, want %q", got, want)
		}
		if n := utf8.RuneCountInString(got); n != 198 {
			t.Fatalf("line has %d runes, want 198", n)
		}
	})

	// Case E: a command of exactly the room left is kept whole
	// (required.go:213 equality); the line fills maxGateLine.
	t.Run("command exactly the room left", func(t *testing.T) {
		errText := strings.Repeat("é", 112)
		longCmd := strings.Repeat("c", 62)
		want := "fail: " + longCmd + ": " + errText + " (output: " + baseName + ")"
		got := gateFailLineReserve(longCmd, errors.New(errText), saved, inbox, nil, 112)
		if got != want {
			t.Fatalf("line = %q, want %q", got, want)
		}
		if n := utf8.RuneCountInString(got); n != 200 {
			t.Fatalf("line has %d runes, want 200", n)
		}
		if !strings.HasPrefix(got, "fail: "+longCmd+": ") {
			t.Fatalf("line = %q, want the whole command", got)
		}
	})

	// The gate routes a required-tests error through the reserving form: the
	// reserve is the error text, the room is 131 runes, and the full path fits.
	t.Run("gate keeps the required names", func(t *testing.T) {
		g := gate{cmd: cmd, testErr: requiredErr([]string{"TestA"})}
		want := "fail: " + cmd + ": " + g.testErr.Error() + " (output: " + saved + ")"
		got := gateFailLineFor(g, saved, inbox, nil)
		if got != want {
			t.Fatalf("line = %q, want %q", got, want)
		}
		if n := utf8.RuneCountInString(got); n > maxGateLine {
			t.Fatalf("line has %d runes, want at most %d", n, maxGateLine)
		}
	})
}

// TestF2LandLockTiming: the land lock outlives the merge test's own bound by
// the grace (land_merge.go:43), and the poll falls back to its default unless
// it is positive (land_merge.go:61).
func TestF2LandLockTiming(t *testing.T) {
	d := Deps{WorkerTimeout: 2 * time.Minute}
	if got, want := d.landLockTTL(), 7*time.Minute; got != want {
		t.Fatalf("landLockTTL with a 2m worker timeout = %s, want %s", got, want)
	}
	if got, want := (Deps{}).landLockTTL(), defaultWorkerTimeout+landLockGrace; got != want {
		t.Fatalf("landLockTTL without a worker timeout = %s, want %s", got, want)
	}

	polls := []struct {
		name string
		poll time.Duration
		want time.Duration
	}{
		{"unset", 0, defaultLandPoll},
		{"negative", -time.Second, defaultLandPoll},
		{"set", 250 * time.Millisecond, 250 * time.Millisecond},
	}
	for _, c := range polls {
		t.Run(c.name, func(t *testing.T) {
			if got := (Deps{Poll: c.poll}).pollInterval(); got != c.want {
				t.Fatalf("pollInterval(%s) = %s, want %s", c.poll, got, c.want)
			}
		})
	}
}

// f2RemoveGit is a fakeGit whose land-worktree removal fails on demand.
type f2RemoveGit struct {
	*fakeGit
	err    error
	calls  int
	repo   string
	dir    string
	branch string
}

func (g *f2RemoveGit) RemoveLandWorktree(repo, dir, branch string) error {
	g.calls++
	g.repo, g.dir, g.branch = repo, dir, branch
	return g.err
}

// TestF2LandCleanupWarning: a removal that succeeds warns about nothing, and a
// removal that fails is exactly one watchdog warning carrying the error,
// never a stop (land_merge.go:202).
func TestF2LandCleanupWarning(t *testing.T) {
	boom := errors.New("worktree is locked")
	cases := []struct {
		name string
		err  error
		warn bool
	}{
		{"removed", nil, false},
		{"failure", boom, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := &f2RemoveGit{fakeGit: &fakeGit{}, err: c.err}
			var kinds, lines []string
			note := func(kind, line string) error {
				kinds = append(kinds, kind)
				lines = append(lines, line)
				return nil
			}
			removeLandWorktree(Deps{Git: g}, "/repo", "/repo/wt.land", "anjir2-land/T-1", note)
			if g.calls != 1 {
				t.Fatalf("RemoveLandWorktree calls = %d, want 1", g.calls)
			}
			if g.repo != "/repo" || g.dir != "/repo/wt.land" || g.branch != "anjir2-land/T-1" {
				t.Fatalf("RemoveLandWorktree args = %q, %q, %q; want %q, %q, %q",
					g.repo, g.dir, g.branch, "/repo", "/repo/wt.land", "anjir2-land/T-1")
			}
			if !c.warn {
				if len(lines) != 0 {
					t.Fatalf("notes = %v, want none", lines)
				}
				return
			}
			if len(lines) != 1 || kinds[0] != "watchdog" {
				t.Fatalf("notes = %v (kinds %v), want one watchdog warning", lines, kinds)
			}
			want := "warning: land worktree not removed: " + boom.Error()
			if lines[0] != want {
				t.Fatalf("warning = %q, want %q", lines[0], want)
			}
		})
	}
}

// TestF2LandTextBounds: shortSHA keeps a short sha whole and cuts a longer one
// to seven bytes (land_merge.go:209), and cutLine keeps a line of at most max
// runes whole and cuts a longer one with "..." (land_merge.go:218).
//
// :209 is EQUIVALENT: len(sha) > 7 differs from >= 7 only when the sha is
// exactly 7 bytes, and sha[:7] of a 7-byte string is that whole string.
func TestF2LandTextBounds(t *testing.T) {
	shas := []struct {
		name, sha, want string
	}{
		{"six", "abcdef", "abcdef"},
		{"seven", "abcdefg", "abcdefg"},
		{"eight", "abcdefgh", "abcdefg"},
	}
	for _, c := range shas {
		t.Run("sha "+c.name, func(t *testing.T) {
			if got := shortSHA(c.sha); got != c.want {
				t.Fatalf("shortSHA(%q) = %q, want %q", c.sha, got, c.want)
			}
		})
	}

	lines := []struct {
		name, line, want string
		max              int
	}{
		{"below max", "abcd", "abcd", 5},
		{"at max", "abcde", "abcde", 5},
		{"above max", "abcdef", "ab...", 5},
		{"multibyte at max", "ééééé", "ééééé", 5},
		{"multibyte above max", "éééééé", "éé...", 5},
		{"max three", "abcd", "...", 3},
	}
	for _, c := range lines {
		t.Run("line "+c.name, func(t *testing.T) {
			got := cutLine(c.line, c.max)
			if got != c.want {
				t.Fatalf("cutLine(%q, %d) = %q, want %q", c.line, c.max, got, c.want)
			}
			if !utf8.ValidString(got) {
				t.Fatalf("cutLine(%q, %d) = %q, want valid UTF-8", c.line, c.max, got)
			}
		})
	}
}

// TestF2RefreshCheckpointWriteFailure: a refresh whose checkpoint append fails
// keeps the stop cause and reports the append as an outside failure
// (checkpoint.go:91).
func TestF2RefreshCheckpointWriteFailure(t *testing.T) {
	testenv.TempDir(t)
	path := filepath.Join(t.TempDir(), "ledger.db")
	rw, err := ledger.Open(path)
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	id, err := rw.NewTask("Refresh", TierOneShot, "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	cp := checkpoint{Stage: "review", SHA: "sha-1", ReportID: 3}
	if err := (Deps{Ledger: rw}).appendCheckpoint(id, cp); err != nil {
		t.Fatalf("appendCheckpoint: %v", err)
	}
	// A failing test, then two writer runs of the seat: a run that starts at
	// or after the failure is its fix, so the round is used.
	if err := rw.AddEvent(id, "test", "fail: go test ./..."); err != nil {
		t.Fatalf("AddEvent test: %v", err)
	}
	for i := 0; i < 2; i++ {
		runID, err := rw.StartRun(id, "code-writer", "fake", "fake-model", "pane-1", "")
		if err != nil {
			t.Fatalf("StartRun: %v", err)
		}
		if err := rw.EndRun(runID, "done", ""); err != nil {
			t.Fatalf("EndRun: %v", err)
		}
	}
	if err := rw.Close(); err != nil {
		t.Fatalf("close ledger: %v", err)
	}

	ro, err := ledger.OpenReadOnly(path)
	if err != nil {
		t.Fatalf("open ledger read-only: %v", err)
	}
	defer ro.Close()

	d := Deps{Ledger: ro, Roles: Roles{Writer: "code-writer"}}
	cause := errors.New("the worker stopped")
	err = d.refreshOnStop(id, cause)
	if err == nil {
		t.Fatal("refreshOnStop = nil, want the append failure joined to the cause")
	}
	if !errors.Is(err, cause) {
		t.Fatalf("refreshOnStop = %v, want it to keep the cause", err)
	}
	if !isOutside(err) {
		t.Fatalf("refreshOnStop = %v, want the append failure marked outside", err)
	}
	if !strings.Contains(err.Error(), "record the review checkpoint") {
		t.Fatalf("refreshOnStop = %v, want it to name the record-checkpoint failure", err)
	}
	if err.Error() == cause.Error() {
		t.Fatalf("refreshOnStop = %v, want more than the cause alone", err)
	}
	// The append did not land: the checkpoint count is unchanged.
	got := checkpoints(t, ro, id)
	if len(got) != 1 || got[0] != cp {
		t.Fatalf("checkpoints = %+v, want the single seeded checkpoint %+v", got, cp)
	}
}

// TestF2WriterSeatRequest: the writer seat comes from the stored request when
// it holds a seat, and from the writer role otherwise (checkpoint.go:100:9,
// :100:33, :102:42). The seat is the role the fix round counts.
func TestF2WriterSeatRequest(t *testing.T) {
	e := newEnv(t)
	e.deps.Roles = Roles{Writer: "code-writer"}

	newTask := func(t *testing.T) string {
		t.Helper()
		id, err := e.led.NewTask("Seat", TierOneShot, "b")
		if err != nil {
			t.Fatalf("NewTask: %v", err)
		}
		return id
	}

	t.Run("stored seat", func(t *testing.T) {
		id := newTask(t)
		if err := e.led.SetTaskRequest(id, mustJSON(t, Request{Title: "Seat", Seat: "custom-writer"}), "/tmp/wt"); err != nil {
			t.Fatalf("SetTaskRequest: %v", err)
		}
		seat := e.deps.writerSeatOfTask(id)
		if seat != "custom-writer" {
			t.Fatalf("writerSeatOfTask = %q, want %q", seat, "custom-writer")
		}
		runs := []ledger.Run{
			{ID: 1, Task: id, Role: "custom-writer", Status: "done", StartedAt: "2026-01-01T00:00:01.500000000Z"},
			{ID: 2, Task: id, Role: "custom-writer", Status: "done", StartedAt: "2026-01-01T00:00:02.000000000Z"},
		}
		events := []ledger.Event{{ID: 1, Task: id, Time: "2026-01-01T00:00:01Z", Kind: "test", Line: "fail: go test ./..."}}
		if !gateFixUsed(seat, runs, events) {
			t.Fatalf("gateFixUsed(%q) = false, want the seat's run after the failure read as a fix", seat)
		}
		if gateFixUsed(e.deps.roles().Writer, runs, events) {
			t.Fatalf("gateFixUsed(%q) = true, want the role's own runs to stay separate", e.deps.roles().Writer)
		}
	})

	fallbacks := []struct {
		name  string
		setup func(t *testing.T, id string)
	}{
		{"absent request", func(*testing.T, string) {}},
		{"malformed request", func(t *testing.T, id string) {
			t.Helper()
			if err := e.led.SetTaskRequest(id, "{not json", "/tmp/wt"); err != nil {
				t.Fatalf("SetTaskRequest: %v", err)
			}
		}},
		{"empty-seat request", func(t *testing.T, id string) {
			t.Helper()
			if err := e.led.SetTaskRequest(id, mustJSON(t, Request{Title: "Seat"}), "/tmp/wt"); err != nil {
				t.Fatalf("SetTaskRequest: %v", err)
			}
		}},
	}
	for _, c := range fallbacks {
		t.Run(c.name, func(t *testing.T) {
			id := newTask(t)
			c.setup(t, id)
			if got := e.deps.writerSeatOfTask(id); got != "code-writer" {
				t.Fatalf("writerSeatOfTask = %q, want the writer role %q", got, "code-writer")
			}
		})
	}
}

// TestF2LastCheckpointFirstEvent: the reverse scan reads a checkpoint at index
// 0, and reports none when the task has no checkpoint (checkpoint.go:115).
func TestF2LastCheckpointFirstEvent(t *testing.T) {
	e := newEnv(t)
	newTask := func(t *testing.T) string {
		t.Helper()
		id, err := e.led.NewTask("Last", TierOneShot, "b")
		if err != nil {
			t.Fatalf("NewTask: %v", err)
		}
		return id
	}

	t.Run("sole event is a checkpoint", func(t *testing.T) {
		id := newTask(t)
		want := checkpoint{Stage: "review", SHA: "sha-1", ReportID: 7, Harness: "fake", Model: "fake-model", Effort: "high", FixUsed: true}
		addCheckpoint(t, e, id, want)
		got, ok, err := lastCheckpoint(e.led, id)
		if err != nil {
			t.Fatalf("lastCheckpoint: %v", err)
		}
		if !ok || got != want {
			t.Fatalf("lastCheckpoint = %+v, %v; want %+v, true", got, ok, want)
		}
	})

	t.Run("checkpoint first with later events", func(t *testing.T) {
		id := newTask(t)
		want := checkpoint{Stage: "verify", SHA: "sha-2"}
		addCheckpoint(t, e, id, want)
		if err := e.led.AddEvent(id, "test", "land: main moved to abc"); err != nil {
			t.Fatalf("AddEvent: %v", err)
		}
		got, ok, err := lastCheckpoint(e.led, id)
		if err != nil {
			t.Fatalf("lastCheckpoint: %v", err)
		}
		if !ok || got != want {
			t.Fatalf("lastCheckpoint = %+v, %v; want %+v, true", got, ok, want)
		}
	})

	t.Run("no events", func(t *testing.T) {
		id := newTask(t)
		if _, ok, err := lastCheckpoint(e.led, id); err != nil || ok {
			t.Fatalf("lastCheckpoint = _, %v, %v; want false, nil", ok, err)
		}
	})

	t.Run("no checkpoint event", func(t *testing.T) {
		id := newTask(t)
		if err := e.led.AddEvent(id, "tier", "tier: one-shot"); err != nil {
			t.Fatalf("AddEvent: %v", err)
		}
		if _, ok, err := lastCheckpoint(e.led, id); err != nil || ok {
			t.Fatalf("lastCheckpoint = _, %v, %v; want false, nil", ok, err)
		}
	})
}
