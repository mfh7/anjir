package app

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// initRepo creates a real git repo on branch main with no commit yet, so a test
// works on a repository like any other.
func initRepo(t *testing.T) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	dir := t.TempDir()
	cmd := exec.Command("git", "init", "-b", "main")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	return dir
}

// queueRows enqueues n messages on pane "p" and returns their ids, oldest
// first.
func queueRows(t *testing.T, l *ledger.Ledger, n int) []int64 {
	t.Helper()
	t0 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	for i := range n {
		if err := l.EnqueuePaneMessage("p", "manager", fmt.Sprintf("message %d", i+1), t0.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatalf("enqueue %d: %v", i+1, err)
		}
	}
	msgs, err := l.PendingPaneMessages("p")
	if err != nil || len(msgs) != n {
		t.Fatalf("pending = %d messages, %v; want %d", len(msgs), err, n)
	}
	ids := make([]int64, len(msgs))
	for i, m := range msgs {
		ids[i] = m.ID
	}
	return ids
}

// retireDecision records an answered lettered retire question with yes option
// a and returns its "D-n" form.
func retireDecision(t *testing.T, l *ledger.Ledger, answer, by, choice string) string {
	t.Helper()
	id, err := l.AddOpenDecisionOption("retire the stale queue rows? (a) yes, (b) no", "", "a")
	if err != nil {
		t.Fatalf("AddOpenDecisionOption: %v", err)
	}
	if err := l.AnswerDecisionOption(id, answer, by, choice); err != nil {
		t.Fatalf("AnswerDecisionOption: %v", err)
	}
	return fmt.Sprintf("D-%d", id)
}

// pendingCount is how many messages of pane "p" still wait.
func pendingCount(t *testing.T, l *ledger.Ledger) int {
	t.Helper()
	n, err := l.PendingPaneCount("p")
	if err != nil {
		t.Fatalf("PendingPaneCount: %v", err)
	}
	return n
}

// checkQueueRows checks the row lines of a QueueRetire output: one line per
// row, in range order, with the given states.
func checkQueueRows(t *testing.T, out string, want []string) {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != len(want)+1 {
		t.Fatalf("output has %d lines, want %d rows and the count line:\n%s", len(lines), len(want), out)
	}
	for i, state := range want {
		fields := strings.Fields(lines[i])
		if len(fields) < 2 {
			t.Fatalf("row line %q has no state field", lines[i])
		}
		if fields[1] != state {
			t.Errorf("row line %d = %q, want the state %q", i, lines[i], state)
		}
	}
}

// TestQueueRetireDecisionChecks: a decision that is missing, open, the
// architect's or not a yes is refused in both modes and writes no record; the
// user's yes and a delegate's yes pass.
func TestQueueRetireDecisionChecks(t *testing.T) {
	refusals := []struct {
		name    string
		add     func(t *testing.T, l *ledger.Ledger) string
		wantErr string
	}{
		{"missing", func(t *testing.T, l *ledger.Ledger) string {
			return "D-999"
		}, "does not exist"},
		{"open", func(t *testing.T, l *ledger.Ledger) string {
			id, err := l.AddOpenDecision("retire the stale queue rows?", "")
			if err != nil {
				t.Fatalf("AddOpenDecision: %v", err)
			}
			return fmt.Sprintf("D-%d", id)
		}, "is not answered yet"},
		{"architect", func(t *testing.T, l *ledger.Ledger) string {
			return retireDecision(t, l, "yes", "architect", "a")
		}, "answered by architect"},
		{"no", func(t *testing.T, l *ledger.Ledger) string {
			return retireDecision(t, l, "no", "user", "b")
		}, "is not a yes"},
		{"unlettered words", func(t *testing.T, l *ledger.Ledger) string {
			id, err := l.AddDecision("retire the stale queue rows?", "ok, tapi jangan dulu", "user", "")
			if err != nil {
				t.Fatalf("AddDecision: %v", err)
			}
			return fmt.Sprintf("D-%d", id)
		}, "stores no yes option"},
	}
	for _, tc := range refusals {
		for _, dryRun := range []bool{false, true} {
			t.Run(tc.name+" dry="+strconv.FormatBool(dryRun), func(t *testing.T) {
				repo := initRepo(t)
				l := mustLedger(t, repo)
				queueRows(t, l, 1)
				decision := tc.add(t, l)
				var out bytes.Buffer
				err := New(Opts{}).QueueRetire(repo, 1, 1, "stale after restart", decision, dryRun, &out)
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("QueueRetire = %v, want a refusal about %q", err, tc.wantErr)
				}
				if got := pendingCount(t, l); got != 1 {
					t.Errorf("pending = %d, want 1: a refused retire wrote a record", got)
				}
				if out.Len() != 0 {
					t.Errorf("a refused retire printed %q", out.String())
				}
			})
		}
	}
	passes := []struct{ name, answer, by, choice string }{
		{"user yes", "a", "user", "a"},
		{"delegate yes", "yes", "delegate", "a"},
	}
	for _, tc := range passes {
		t.Run(tc.name, func(t *testing.T) {
			repo := initRepo(t)
			l := mustLedger(t, repo)
			queueRows(t, l, 1)
			decision := retireDecision(t, l, tc.answer, tc.by, tc.choice)
			var out bytes.Buffer
			if err := New(Opts{}).QueueRetire(repo, 1, 1, "stale after restart", decision, false, &out); err != nil {
				t.Fatalf("QueueRetire: %v", err)
			}
			if got := pendingCount(t, l); got != 0 {
				t.Errorf("pending = %d, want 0 after the retire", got)
			}
			if want := "retired 1 of 1 rows in 1-1"; !strings.Contains(out.String(), want) {
				t.Errorf("output %q lacks %q", out.String(), want)
			}
		})
	}
}

// TestQueueRetireRefusesWhileWatchdogRuns: a live owner of watchdog.lock stops
// the real run and not the dry run; a dead owner stops neither.
func TestQueueRetireRefusesWhileWatchdogRuns(t *testing.T) {
	repo := initRepo(t)
	l := mustLedger(t, repo)
	queueRows(t, l, 2)
	decision := retireDecision(t, l, "ya", "user", "a")
	ok, err := l.Claim("watchdog.lock", "4242:t", time.Hour)
	if err != nil || !ok {
		t.Fatalf("claim watchdog.lock = %v, %v; want true", ok, err)
	}
	alive := func(pid int) bool { return pid == 4242 }

	var out bytes.Buffer
	err = New(Opts{Alive: alive}).QueueRetire(repo, 1, 2, "stale after restart", decision, false, &out)
	if err == nil || !strings.Contains(err.Error(), "a watchdog runs; stop it") {
		t.Fatalf("QueueRetire with a live watchdog = %v, want the refusal", err)
	}
	if got := pendingCount(t, l); got != 2 {
		t.Errorf("pending = %d, want 2: a refused retire wrote a record", got)
	}
	if out.Len() != 0 {
		t.Errorf("the refusal printed %q", out.String())
	}

	out.Reset()
	if err := New(Opts{Alive: alive}).QueueRetire(repo, 1, 2, "stale after restart", decision, true, &out); err != nil {
		t.Fatalf("dry run with a live watchdog: %v", err)
	}
	if want := "would retire 2 of 2 rows in 1-2"; !strings.Contains(out.String(), want) {
		t.Errorf("dry run output %q lacks %q", out.String(), want)
	}

	out.Reset()
	dead := func(pid int) bool { return false }
	if err := New(Opts{Alive: dead}).QueueRetire(repo, 1, 2, "stale after restart", decision, false, &out); err != nil {
		t.Fatalf("real run with a dead lock owner: %v", err)
	}
	if want := "retired 2 of 2 rows in 1-2"; !strings.Contains(out.String(), want) {
		t.Errorf("output %q lacks %q", out.String(), want)
	}
}

// TestQueueRetireMissingLedger: without a ledger the command refuses and
// creates none, in both modes.
func TestQueueRetireMissingLedger(t *testing.T) {
	repo := initRepo(t)
	for _, dryRun := range []bool{false, true} {
		var out bytes.Buffer
		err := New(Opts{}).QueueRetire(repo, 1, 1, "stale", "D-1", dryRun, &out)
		if err == nil || !strings.Contains(err.Error(), "no ledger at") || !strings.Contains(err.Error(), "nothing to retire") {
			t.Fatalf("QueueRetire without a ledger = %v, want the no-ledger refusal", err)
		}
		if _, statErr := os.Stat(filepath.Join(repo, ledgerPath)); !os.IsNotExist(statErr) {
			t.Fatalf("the command created a ledger (stat err = %v)", statErr)
		}
	}
}

// TestQueueRetireEscapesText: a text with an escape sequence and a newline
// prints quoted on one line, so it cannot drive the terminal or split the row.
func TestQueueRetireEscapesText(t *testing.T) {
	repo := initRepo(t)
	l := mustLedger(t, repo)
	decision := retireDecision(t, l, "ya", "user", "a")
	text := "first\x1b[2Jsecond\nthird"
	if err := l.EnqueuePaneMessage("p", "manager", text, time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	var out bytes.Buffer
	if err := New(Opts{}).QueueRetire(repo, 1, 1, "stale", decision, false, &out); err != nil {
		t.Fatalf("QueueRetire: %v", err)
	}
	got := out.String()
	if strings.Contains(got, "\x1b") {
		t.Errorf("output carries the ESC byte: %q", got)
	}
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("output has %d lines, want one row and the count: %q", len(lines), got)
	}
	if want := `\x1b[2J`; !strings.Contains(lines[0], want) {
		t.Errorf("row line %q lacks the quoted text %q", lines[0], want)
	}
}

// TestQueueRetirePrintsRows: every row of the range prints with the state it
// reads, and the count is what the call itself retired, so a repeat counts 0.
func TestQueueRetirePrintsRows(t *testing.T) {
	repo := initRepo(t)
	l := mustLedger(t, repo)
	ids := queueRows(t, l, 4)
	at := time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)
	if err := l.MarkPaneMessageDelivered(ids[0], at); err != nil {
		t.Fatalf("mark row 1 delivered: %v", err)
	}
	if _, _, err := l.RetirePaneMessages(ids[1], ids[1], "earlier retire", "D-1", at, false); err != nil {
		t.Fatalf("retire row 2 first: %v", err)
	}
	decision := retireDecision(t, l, "ya", "user", "a")
	from, to := ids[0], ids[3]
	rangeText := fmt.Sprintf("in %d-%d", from, to)
	pending := []string{"delivered", "retired", "pending", "pending"}
	retired := []string{"delivered", "retired", "retired", "retired"}

	var out bytes.Buffer
	if err := New(Opts{}).QueueRetire(repo, from, to, "stale after restart", decision, true, &out); err != nil {
		t.Fatalf("dry run: %v", err)
	}
	checkQueueRows(t, out.String(), pending)
	if want := "would retire 2 of 4 rows " + rangeText; !strings.Contains(out.String(), want) {
		t.Errorf("dry run output %q lacks %q", out.String(), want)
	}

	out.Reset()
	if err := New(Opts{}).QueueRetire(repo, from, to, "stale after restart", decision, false, &out); err != nil {
		t.Fatalf("retire: %v", err)
	}
	checkQueueRows(t, out.String(), retired)
	if want := "retired 2 of 4 rows " + rangeText; !strings.Contains(out.String(), want) {
		t.Errorf("output %q lacks %q", out.String(), want)
	}

	out.Reset()
	if err := New(Opts{}).QueueRetire(repo, from, to, "stale after restart", decision, false, &out); err != nil {
		t.Fatalf("repeat retire: %v", err)
	}
	checkQueueRows(t, out.String(), retired)
	if want := "retired 0 of 4 rows " + rangeText; !strings.Contains(out.String(), want) {
		t.Errorf("repeat output %q lacks %q", out.String(), want)
	}
}
