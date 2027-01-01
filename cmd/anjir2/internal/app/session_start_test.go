package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/refresher"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/seatblock"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/rules"
)

// sessionRepo is the repository folder the session start tests' fake panes and
// transcripts share; filepath.Abs makes it absolute on every system.
var sessionRepo = func() string {
	dir, err := filepath.Abs("/repo")
	if err != nil {
		panic(err)
	}
	return dir
}()

// sessionLedger creates a ledger under a fresh repository with the given
// settings, closes it, and returns the repository root.
func sessionLedger(t *testing.T, settings map[string]string) string {
	t.Helper()
	repo := t.TempDir()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	defer l.Close()
	for key, value := range settings {
		if err := l.SetSetting(key, value); err != nil {
			t.Fatalf("set %s: %v", key, err)
		}
	}
	return repo
}

// sessionSettings is the pair of seat panes the seat tests use.
func sessionSettings() map[string]string {
	return map[string]string{managerPaneKey: "mgr-pane", architectPaneKey: "arch-pane"}
}

// withLedger opens the repository's ledger for writing, runs f and closes it.
func withLedger(t *testing.T, repo string, f func(l *ledger.Ledger)) {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	defer l.Close()
	f(l)
}

// insertDecisionAt writes a decision row with a fixed time, so the output is the
// same on every run. The ledger's own AddDecision stamps the current time.
func insertDecisionAt(t *testing.T, repo, when, question, answer, by, why string) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(
		`INSERT INTO decisions (time, question, answer, decided_by, why) VALUES (?, ?, ?, ?, ?)`,
		when, question, answer, by, why,
	); err != nil {
		t.Fatalf("insert decision: %v", err)
	}
}

// runSessionStart runs SessionStartContext for the pane and the hook JSON, and
// returns what was printed and the error.
func runSessionStart(t *testing.T, repo, pane, stdin string) (string, error) {
	t.Helper()
	t.Setenv("HERDR_PANE_ID", pane)
	var out bytes.Buffer
	err := New(Opts{}).SessionStartContext(context.Background(), repo, strings.NewReader(stdin), &out)
	return out.String(), err
}

// sessionRefresh returns the refresh.<seat>.confirmed setting, and whether it is
// there.
func sessionRefresh(t *testing.T, repo, seat string) (string, bool) {
	t.Helper()
	var value string
	var ok bool
	withLedger(t, repo, func(l *ledger.Ledger) {
		v, found, err := l.Setting(refresher.ConfirmedKey(seat))
		if err != nil {
			t.Fatalf("read setting: %v", err)
		}
		value, ok = v, found
	})
	return value, ok
}

// fullSessionFixture fills a ledger with a handoff, two decisions (one of them
// over two lines with a why), and tickets of every status. The handoff time and
// the decision times are fixed.
func fullSessionFixture(t *testing.T) string {
	t.Helper()
	repo := sessionLedger(t, sessionSettings())
	a := New(Opts{})
	if _, err := a.HandoffWrite(repo, "manager", "goal: finish T-136\nnext: 6c"); err != nil {
		t.Fatalf("HandoffWrite: %v", err)
	}
	withLedger(t, repo, func(l *ledger.Ledger) {
		if err := l.SetSetting(refresher.HandoffAtKey("manager"), "2026-11-12T00:00:00Z"); err != nil {
			t.Fatalf("set handoff time: %v", err)
		}
		if err := l.SetSetting(refresher.HandoffAtKey("architect"), "2026-11-12T00:00:00Z"); err != nil {
			t.Fatalf("set handoff time: %v", err)
		}
		// Ids follow the order of creation: T-1 open, T-2 done, T-3 stopped,
		// T-4 closed, T-5 working, T-6 review.
		for _, title := range []string{"first open", "finished", "halted one", "shut", "busy", "in review"} {
			if _, err := l.NewTask(title, "one-shot", "t/"+title); err != nil {
				t.Fatalf("NewTask: %v", err)
			}
		}
		for id, status := range map[string]string{"T-2": "done", "T-3": "stopped", "T-4": "closed", "T-5": "working", "T-6": "review"} {
			if err := l.SetStatus(id, status); err != nil {
				t.Fatalf("SetStatus %s: %v", id, err)
			}
		}
	})
	insertDecisionAt(t, repo, "2026-11-12T05:00:00Z", "Which model?", "Opus for the architect.", "user", "")
	insertDecisionAt(t, repo, "2026-11-12T06:30:00Z", "Cut the cap?", "No.\nKeep 32 KiB.", "architect", "bounded output")
	return repo
}

// TestSessionStartManagerLiteral: the manager seat prints the exact layout. The
// done and closed tickets are absent, the stopped ticket comes first, and the
// others keep the order of the ledger.
func TestSessionStartManagerLiteral(t *testing.T) {
	repo := fullSessionFixture(t)
	out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("SessionStartContext: %v", err)
	}
	want := "anjir2 context refresh for the manager seat (startup)\n" +
		"\n" +
		"DECISIONS\n" +
		"D-1  2026-11-12 05:00  by user  Which model?\n" +
		"D-2  2026-11-12 06:30  by architect  Cut the cap?\n" +
		"Full text: anjir2 decision ls\n" +
		"Decisions win over the handoff.\n" +
		"\n" +
		"HANDOFF (written 2026-11-12T00:00:00Z)\n" +
		"goal: finish T-136\n" +
		"next: 6c\n" +
		"\n" +
		"OPEN TICKETS\n" +
		"T-3  stopped  halted one (cause not set)\n" +
		"T-1  open  first open\n" +
		"T-5  working  busy\n" +
		"T-6  review  in review\n" +
		"\n" +
		"Your skill: anjir2-manager. Continue from the handoff above.\n" +
		"Your duties: coordination, state, routing, closing work; writes no work artifacts. Every code change goes through anjir2 run; never edit code in this repository or its worktrees yourself.\n"
	if out != want {
		t.Fatalf("output mismatch\n--- got ---\n%s\n--- want ---\n%s", out, want)
	}
}

// TestSessionStartArchitectLiteral: the architect seat prints the same layout
// with its own seat name and skill line.
func TestSessionStartArchitectLiteral(t *testing.T) {
	repo := fullSessionFixture(t)
	out, err := runSessionStart(t, repo, "arch-pane", `{"source":"resume"}`)
	if err != nil {
		t.Fatalf("SessionStartContext: %v", err)
	}
	want := "anjir2 context refresh for the architect seat (resume)\n" +
		"\n" +
		"DECISIONS\n" +
		"D-1  2026-11-12 05:00  by user  Which model?\n" +
		"D-2  2026-11-12 06:30  by architect  Cut the cap?\n" +
		"Full text: anjir2 decision ls\n" +
		"Decisions win over the handoff.\n" +
		"\n" +
		"HANDOFF: none stored\n" +
		"\n" +
		"OPEN TICKETS\n" +
		"T-3  stopped  halted one (cause not set)\n" +
		"T-1  open  first open\n" +
		"T-5  working  busy\n" +
		"T-6  review  in review\n" +
		"\n" +
		"Your skill: anjir2-architect. Continue from the handoff above.\n" +
		"Your duties: checks design notes and specs against the goal, reads a ticket's diff only for security or data work or after a blocking review, decides reversible choices, sends irreversible ones to the user; writes no work artifacts.\n"
	if out != want {
		t.Fatalf("output mismatch\n--- got ---\n%s\n--- want ---\n%s", out, want)
	}
}

// TestSessionStartNamesUserLanguage: the manager seat prints the user language
// line after the header when [language] user is set; other seats and an unset
// key print none.
func TestSessionStartNamesUserLanguage(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte("test_cmd = \"true\"\n\n[language]\nuser = \"Indonesian\"\n"), 0o644); err != nil {
		t.Fatalf("write project.toml: %v", err)
	}
	line := "Answer the user in Indonesian ([language] user in .anjir2/project.toml).\n\n"
	out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("SessionStartContext: %v", err)
	}
	header := "anjir2 context refresh for the manager seat (startup)\n\n"
	if !strings.HasPrefix(out, header+line) {
		t.Errorf("manager output does not start with the header and the user language line:\n%s", out)
	}
	out, err = runSessionStart(t, repo, "arch-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("SessionStartContext: %v", err)
	}
	if strings.Contains(out, "Answer the user in") {
		t.Errorf("architect output names the user language:\n%s", out)
	}
	unset := sessionLedger(t, sessionSettings())
	out, err = runSessionStart(t, unset, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("SessionStartContext: %v", err)
	}
	if strings.Contains(out, "Answer the user in") {
		t.Errorf("unset output names the user language:\n%s", out)
	}
}

// TestSessionStartNoneForms: no handoff, no decisions and no open tickets print
// the three "none" forms. A ticket that is done does not count as open.
func TestSessionStartNoneForms(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	withLedger(t, repo, func(l *ledger.Ledger) {
		if _, err := l.NewTask("finished", "one-shot", "t/x"); err != nil {
			t.Fatalf("NewTask: %v", err)
		}
		if err := l.SetStatus("T-1", "done"); err != nil {
			t.Fatalf("SetStatus: %v", err)
		}
	})
	out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("SessionStartContext: %v", err)
	}
	want := "anjir2 context refresh for the manager seat (startup)\n" +
		"\n" +
		"DECISIONS: none recorded\n" +
		"Decisions win over the handoff.\n" +
		"\n" +
		"HANDOFF: none stored\n" +
		"\n" +
		"OPEN TICKETS: none\n" +
		"\n" +
		"Your skill: anjir2-manager. Continue from the handoff above.\n" +
		"Your duties: coordination, state, routing, closing work; writes no work artifacts. Every code change goes through anjir2 run; never edit code in this repository or its worktrees yourself.\n"
	if out != want {
		t.Fatalf("output mismatch\n--- got ---\n%s\n--- want ---\n%s", out, want)
	}
}

// TestSessionStartNotASeatPrintsNothing: a pane that is not the manager or the
// architect pane, an empty pane id, and unset seat settings print nothing, return
// nil and write nothing (not even the refresh setting, for source clear).
func TestSessionStartNotASeatPrintsNothing(t *testing.T) {
	for _, tc := range []struct {
		name     string
		settings map[string]string
		pane     string
	}{
		{"other pane", sessionSettings(), "other-pane"},
		{"empty pane", sessionSettings(), ""},
		{"settings unset", map[string]string{}, "mgr-pane"},
		{"empty setting", map[string]string{managerPaneKey: "", architectPaneKey: ""}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := sessionLedger(t, tc.settings)
			out, err := runSessionStart(t, repo, tc.pane, `{"source":"clear"}`)
			if err != nil || out != "" {
				t.Fatalf("out = %q err = %v, want nothing and nil", out, err)
			}
			if _, ok := sessionRefresh(t, repo, "manager"); ok {
				t.Error("refresh.manager.confirmed was written for a non-seat pane")
			}
		})
	}
}

// TestSessionStartNoLedgerCreatesNothing: with no ledger file the seat check
// finds no seat, nothing is printed and the repository folder stays empty.
func TestSessionStartNoLedgerCreatesNothing(t *testing.T) {
	repo := t.TempDir()
	out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"clear"}`)
	if err != nil || out != "" {
		t.Fatalf("out = %q err = %v, want nothing and nil", out, err)
	}
	entries, err := os.ReadDir(repo)
	if err != nil {
		t.Fatalf("read repo: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("repo is not empty after the hook: %v", entries)
	}
}

// TestSessionStartEmptyRepoPrintsNothing: an empty repository path prints
// nothing and returns nil.
func TestSessionStartEmptyRepoPrintsNothing(t *testing.T) {
	out, err := runSessionStart(t, "", "mgr-pane", `{"source":"clear"}`)
	if err != nil || out != "" {
		t.Fatalf("out = %q err = %v, want nothing and nil", out, err)
	}
}

// TestSessionStartRecordsOnlyClear: source clear records the refresh time of the
// seat, in UTC RFC3339Nano, and source startup, resume and compact do not.
func TestSessionStartRecordsOnlyClear(t *testing.T) {
	for _, source := range []string{"startup", "resume", "compact", "clear"} {
		t.Run(source, func(t *testing.T) {
			repo := sessionLedger(t, sessionSettings())
			before := time.Now().Add(-time.Second)
			out, err := runSessionStart(t, repo, "arch-pane", `{"source":"`+source+`"}`)
			if err != nil {
				t.Fatalf("SessionStartContext: %v", err)
			}
			if !strings.Contains(out, "("+source+")\n") {
				t.Errorf("line 1 does not name source %s: %q", source, out)
			}
			got, ok := sessionRefresh(t, repo, "architect")
			if source != "clear" {
				if ok {
					t.Errorf("refresh.architect.confirmed = %q, want no write for %s", got, source)
				}
				return
			}
			if !ok {
				t.Fatal("refresh.architect.confirmed was not written for clear")
			}
			at, err := time.Parse(time.RFC3339Nano, got)
			if err != nil {
				t.Fatalf("refresh time %q: %v", got, err)
			}
			if at.Before(before) || at.After(time.Now().Add(time.Second)) {
				t.Errorf("refresh time = %v, want about now", at)
			}
		})
	}
}

// TestSessionStartUnparsableStdinIsStartup: a hook JSON that does not parse, or
// has no source, or a source the refresh does not know, is source startup, so
// nothing is recorded.
func TestSessionStartUnparsableStdinIsStartup(t *testing.T) {
	for _, stdin := range []string{"not json", "", `{}`, `{"source":"bogus\nline"}`, `"clear"`} {
		repo := sessionLedger(t, sessionSettings())
		out, err := runSessionStart(t, repo, "mgr-pane", stdin)
		if err != nil {
			t.Fatalf("stdin %q: %v", stdin, err)
		}
		if !strings.HasPrefix(out, "anjir2 context refresh for the manager seat (startup)\n") {
			t.Errorf("stdin %q: line 1 = %q, want startup", stdin, strings.SplitN(out, "\n", 2)[0])
		}
		if _, ok := sessionRefresh(t, repo, "manager"); ok {
			t.Errorf("stdin %q: refresh was recorded for startup", stdin)
		}
	}
}

// TestSessionStartTicketBounds: at most 50 ticket lines, then a line that counts
// the rest, and a title is cut to 80 runes.
func TestSessionStartTicketBounds(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	long := strings.Repeat("a", 100)
	withLedger(t, repo, func(l *ledger.Ledger) {
		for i := 0; i < 55; i++ {
			title := "task"
			if i == 0 {
				title = long
			}
			if _, err := l.NewTask(title, "one-shot", "t/x"); err != nil {
				t.Fatalf("NewTask: %v", err)
			}
		}
	})
	out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("SessionStartContext: %v", err)
	}
	lines := strings.Split(out, "\n")
	var ticketLines []string
	for _, line := range lines {
		if strings.HasPrefix(line, "T-") {
			ticketLines = append(ticketLines, line)
		}
	}
	if len(ticketLines) != 50 {
		t.Fatalf("ticket lines = %d, want 50", len(ticketLines))
	}
	if want := "T-1  open  " + strings.Repeat("a", 80); ticketLines[0] != want {
		t.Errorf("first ticket line = %q, want the title cut to 80 runes", ticketLines[0])
	}
	if !strings.Contains(out, "\n... and 5 more\n\nYour skill:") {
		t.Errorf("output does not end the list with the count of the rest:\n%s", out)
	}
}

// decisionBlock returns the lines between the DECISIONS header and the win line
// of a hook output, without the final newline.
func decisionBlock(t *testing.T, out string) []string {
	t.Helper()
	start := strings.Index(out, "DECISIONS\n")
	end := strings.Index(out, "Decisions win over the handoff.")
	if start < 0 || end < 0 {
		t.Fatalf("missing DECISIONS or the win line in:\n%s", out)
	}
	return strings.Split(strings.TrimSuffix(out[start+len("DECISIONS\n"):end], "\n"), "\n")
}

// TestSessionStartDecisionBound: at most the newest 40 decisions are printed,
// one line each, oldest dropped first, and a final line counts the 5 older ones
// and names the full text.
func TestSessionStartDecisionBound(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	for i := 1; i <= 45; i++ {
		insertDecisionAt(t, repo, "2026-11-12T05:00:00Z", fmt.Sprintf("question %d", i), "answer", "user", "")
	}
	out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("SessionStartContext: %v", err)
	}
	lines := decisionBlock(t, out)
	if len(lines) != 41 {
		t.Fatalf("decision block has %d lines, want 40 decisions and the count line:\n%s", len(lines), out)
	}
	if want := "D-6  2026-11-12 05:00  by user  question 6"; lines[0] != want {
		t.Errorf("first decision line = %q, want %q", lines[0], want)
	}
	if want := "D-45  2026-11-12 05:00  by user  question 45"; lines[39] != want {
		t.Errorf("last decision line = %q, want %q", lines[39], want)
	}
	if want := "... 5 older decisions; full text: anjir2 decision ls"; lines[40] != want {
		t.Errorf("count line = %q, want %q", lines[40], want)
	}
}

// TestSessionStartDecisionFullTextLine: with 40 or fewer decisions nothing is
// dropped, so the final line is the pointer alone.
func TestSessionStartDecisionFullTextLine(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	for i := 1; i <= 40; i++ {
		insertDecisionAt(t, repo, "2026-11-12T05:00:00Z", fmt.Sprintf("question %d", i), "answer", "user", "")
	}
	out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("SessionStartContext: %v", err)
	}
	lines := decisionBlock(t, out)
	if len(lines) != 41 || lines[0] != "D-1  2026-11-12 05:00  by user  question 1" {
		t.Fatalf("decision block = %d lines, first %q; want D-1 and 40 lines and the pointer", len(lines), lines[0])
	}
	if lines[40] != "Full text: anjir2 decision ls" {
		t.Errorf("final line = %q, want the pointer", lines[40])
	}
}

// TestSessionStartDecisionQuestionCut: a question is one line cut to 100 runes
// (not bytes); the answer is not printed.
func TestSessionStartDecisionQuestionCut(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	question := strings.Repeat("é", 150)
	insertDecisionAt(t, repo, "2026-11-12T05:00:00Z", question, "SECRET ANSWER", "user", "why text")
	out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("SessionStartContext: %v", err)
	}
	lines := decisionBlock(t, out)
	want := "D-1  2026-11-12 05:00  by user  " + strings.Repeat("é", 100)
	if lines[0] != want {
		t.Errorf("decision line = %q, want the question cut to 100 runes", lines[0])
	}
	if strings.Contains(out, "SECRET ANSWER") || strings.Contains(out, "why text") {
		t.Errorf("answer or reason is in the hook block:\n%s", out)
	}
}

// TestWithLongBlockLine: a block of at most hookOutputCap bytes comes back
// unchanged, and a longer one gets longBlockLine before it. A text of two-byte
// letters is over the cap in bytes before it is over in characters.
func TestWithLongBlockLine(t *testing.T) {
	for _, tc := range []struct {
		name  string
		block string
		want  string
	}{
		{"empty", "", ""},
		{"exactly at cap", strings.Repeat("a", hookOutputCap), strings.Repeat("a", hookOutputCap)},
		{"one over cap", strings.Repeat("a", hookOutputCap+1), longBlockLine + strings.Repeat("a", hookOutputCap+1)},
		{"two-byte letters", strings.Repeat("\u00e9", 5001), longBlockLine + strings.Repeat("\u00e9", 5001)},
	} {
		got := withLongBlockLine(tc.block)
		if got != tc.want {
			t.Errorf("%s: len = %d, want %d; starts with line = %v, want %v",
				tc.name, len(got), len(tc.want),
				strings.HasPrefix(got, longBlockLine), strings.HasPrefix(tc.want, longBlockLine))
		}
	}
}

// TestSessionStartLongBlockLineFirst: a handoff of about 12 KB puts
// longBlockLine once at the start of the hook output, for both seats and their
// sources, with the handoff whole after it. A short handoff has no line, and
// Status prints no line even for the long handoff.
func TestSessionStartLongBlockLineFirst(t *testing.T) {
	a := New(Opts{})
	long := "handoff start\n" + strings.Repeat("0123456789abcdef\n", 12000/17)
	for _, tc := range []struct {
		name   string
		pane   string
		seat   string
		source string
	}{
		{"manager clear", "mgr-pane", "manager", "clear"},
		{"architect startup", "arch-pane", "architect", "startup"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := sessionLedger(t, sessionSettings())
			if _, err := a.HandoffWrite(repo, tc.seat, long); err != nil {
				t.Fatalf("HandoffWrite: %v", err)
			}
			out, err := runSessionStart(t, repo, tc.pane, `{"source":"`+tc.source+`"}`)
			if err != nil {
				t.Fatalf("SessionStartContext: %v", err)
			}
			if !strings.HasPrefix(out, longBlockLine) {
				t.Errorf("output does not start with the long block line:\n%.200s", out)
			}
			if n := strings.Count(out, longBlockLine); n != 1 {
				t.Errorf("long block line appears %d times, want 1", n)
			}
			if !strings.Contains(out, strings.TrimSuffix(long, "\n")+"\n") {
				t.Error("the handoff is not in the output whole")
			}
			if strings.Contains(runStatus(t, repo), longBlockLine) {
				t.Error("Status holds the long block line")
			}
		})
	}
	short := sessionLedger(t, sessionSettings())
	if _, err := a.HandoffWrite(short, "manager", "goal: finish\nnext: 6c"); err != nil {
		t.Fatalf("HandoffWrite: %v", err)
	}
	out, err := runSessionStart(t, short, "mgr-pane", `{"source":"clear"}`)
	if err != nil {
		t.Fatalf("SessionStartContext: %v", err)
	}
	if strings.Contains(out, longBlockLine) {
		t.Errorf("short handoff output holds the long block line:\n%s", out)
	}
}

// TestSessionStartBlockSize: 200 decisions with 2 KB answers, a 7 KB handoff and
// 50 tickets make a block under seatblock.BlockLimit; the handoff is in full
// and the order and the skill line hold.
func TestSessionStartBlockSize(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	handoff := "handoff start\n" + strings.Repeat("0123456789abcdef\n", (7<<10)/17)
	a := New(Opts{})
	if _, err := a.HandoffWrite(repo, "manager", handoff); err != nil {
		t.Fatalf("HandoffWrite: %v", err)
	}
	answer := strings.Repeat("a", 2<<10)
	for i := 1; i <= 200; i++ {
		question := fmt.Sprintf("question %03d %s", i, strings.Repeat("w", 150))
		insertDecisionAt(t, repo, "2026-11-12T05:00:00Z", question, answer, "user", "")
	}
	withLedger(t, repo, func(l *ledger.Ledger) {
		for i := 1; i <= 50; i++ {
			if _, err := l.NewTask(fmt.Sprintf("ticket %02d %s", i, strings.Repeat("t", 100)), "one-shot", "t/x"); err != nil {
				t.Fatalf("NewTask: %v", err)
			}
		}
	})
	out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("SessionStartContext: %v", err)
	}
	if !strings.HasPrefix(out, longBlockLine) {
		t.Fatalf("output does not start with the long block line:\n%.200s", out)
	}
	out = strings.TrimPrefix(out, longBlockLine)
	if len(out) >= seatblock.BlockLimit {
		t.Errorf("block is %d bytes, want under %d", len(out), seatblock.BlockLimit)
	}
	if !strings.Contains(out, strings.TrimSuffix(handoff, "\n")+"\n") {
		t.Error("the handoff is not printed in full")
	}
	if !strings.HasPrefix(out, "anjir2 context refresh for the manager seat (startup)\n\nDECISIONS\n") {
		t.Errorf("header or DECISIONS is not first:\n%.200s", out)
	}
	if !strings.HasSuffix(out, "Your skill: anjir2-manager. Continue from the handoff above.\n"+"Your duties: coordination, state, routing, closing work; writes no work artifacts. Every code change goes through anjir2 run; never edit code in this repository or its worktrees yourself.\n") {
		t.Errorf("skill line is not last:\n%s", out[len(out)-200:])
	}
	assertDecisionsFirst(t, out)
}

// TestSessionStartLedgerIsDirectory: a ledger path that is a directory is an
// error, returned, and nothing is printed.
func TestSessionStartLedgerIsDirectory(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2", "ledger.db"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"clear"}`)
	if err == nil {
		t.Fatal("SessionStartContext returned nil for a ledger that is a directory")
	}
	if out != "" {
		t.Errorf("output = %q, want none on error", out)
	}
}

// TestSessionStartDecisionsBeforeHandoff pins the order: the decisions come
// first, then the line that says they win, then the handoff, then the tickets.
func TestSessionStartDecisionsBeforeHandoff(t *testing.T) {
	repo := fullSessionFixture(t)
	out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("SessionStartContext: %v", err)
	}
	assertDecisionsFirst(t, out)
}

// assertDecisionsFirst checks the order DECISIONS, win line, HANDOFF, OPEN
// TICKETS, and that the win line is on its own line.
func assertDecisionsFirst(t *testing.T, out string) {
	t.Helper()
	const win = "\nDecisions win over the handoff.\n"
	d := strings.Index(out, "\nDECISIONS")
	w := strings.Index(out, win)
	h := strings.Index(out, "\nHANDOFF")
	o := strings.Index(out, "\nOPEN TICKETS")
	if d < 0 || w < 0 || h < 0 || o < 0 || !(d < w && w < h && h < o) {
		t.Fatalf("want DECISIONS < win line < HANDOFF < OPEN TICKETS, got %d %d %d %d in:\n%s", d, w, h, o, out)
	}
}

// TestSessionStartSkillFollowsTheRoles: the skill line names the seat that fills
// the manager or architect role, not the role word.
func TestSessionStartSkillFollowsTheRoles(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	cfg := "test_cmd = \"true\"\n[seats.alt-manager]\nposition = \"M\"\nduties = \"d\"\ndoes = \"write\"\n[seats.alt-architect]\nposition = \"A\"\nduties = \"d\"\ndoes = \"write\"\n[roles]\nmanager = \"alt-manager\"\narchitect = \"alt-architect\"\n"
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	for pane, want := range map[string]string{"mgr-pane": "anjir2-alt-manager", "arch-pane": "anjir2-alt-architect"} {
		out, err := runSessionStart(t, repo, pane, `{"source":"startup"}`)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "Your skill: "+want+".") {
			t.Errorf("pane %s: output lacks skill %s:\n%s", pane, want, out)
		}
	}
}

// TestSeatDutyLine: the duty line carries the duties of the seat that fills the
// role, the project's own words when its seat table sets them, and for the
// manager the rule that keeps code changes in tickets; a role with no seat and
// no rule gives no line.
func TestSeatDutyLine(t *testing.T) {
	own := config.Project{Seats: map[string]config.SeatOverride{"manager": {Duties: "plan the work"}}}
	for _, tc := range []struct {
		name string
		proj config.Project
		seat string
		want string
	}{
		{"built-in manager", config.Project{}, "manager", "Your duties: coordination, state, routing, closing work; writes no work artifacts. Every code change goes through anjir2 run; never edit code in this repository or its worktrees yourself.\n"},
		{"project's manager duties", own, "manager", "Your duties: plan the work. Every code change goes through anjir2 run; never edit code in this repository or its worktrees yourself.\n"},
		{"built-in architect", config.Project{}, "architect", "Your duties: checks design notes and specs against the goal, reads a ticket's diff only for security or data work or after a blocking review, decides reversible choices, sends irreversible ones to the user; writes no work artifacts.\n"},
		{"no such role", config.Project{}, "nobody", ""},
	} {
		if got := seatDutyLine(tc.proj, tc.seat); got != tc.want {
			t.Errorf("%s: seatDutyLine = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestSeatContextGoalLine: the seat block carries one GOAL line with the
// computed state, target, set decision and check text, right after the user
// language line when one exists. A goal-less repository prints no line at all,
// and a goal that cannot be read gives one not-readable line while the rest of
// the block stays whole.
func TestSeatContextGoalLine(t *testing.T) {
	t.Run("check line after the user language line", func(t *testing.T) {
		repo := sessionLedger(t, sessionSettings())
		if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte("test_cmd = \"true\"\n\n[language]\nuser = \"Indonesian\"\n"), 0o644); err != nil {
			t.Fatalf("write project.toml: %v", err)
		}
		withLedger(t, repo, func(l *ledger.Ledger) {
			if _, err := l.AddDecision("Which target?", "ship v2", "user", ""); err != nil {
				t.Fatalf("AddDecision: %v", err)
			}
		})
		a := New(Opts{})
		if _, err := a.GoalSet(repo, "ship v2.1", "D-1", "go test ./...", "<3600 s"); err != nil {
			t.Fatalf("GoalSet: %v", err)
		}
		withLedger(t, repo, func(l *ledger.Ledger) {
			if _, _, err := l.AddGoalCheck(ledger.GoalCheck{Goal: 1, SHA: "abc123", Result: ledger.GoalMet, Value: "12"}); err != nil {
				t.Fatalf("AddGoalCheck: %v", err)
			}
		})
		var checkText string
		withLedger(t, repo, func(l *ledger.Ledger) {
			last, ok, err := l.LatestGoalCheck(1)
			if err != nil || !ok {
				t.Fatalf("LatestGoalCheck = %+v, %v, %v; want a check", last, ok, err)
			}
			checkText = goalCheckLine(last)
		})
		out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
		if err != nil {
			t.Fatalf("SessionStartContext: %v", err)
		}
		header := "anjir2 context refresh for the manager seat (startup)\n\n"
		userLine := "Answer the user in Indonesian ([language] user in .anjir2/project.toml).\n\n"
		line := "GOAL G-1 (met): ship v2.1 (D-1, only the user changes it; check: " + checkText + ")\n\n"
		if !strings.HasPrefix(out, header+userLine+line) {
			t.Errorf("goal line is not right after the user language line:\n%s", out)
		}
	})

	t.Run("no check", func(t *testing.T) {
		repo := sessionLedger(t, sessionSettings())
		withLedger(t, repo, func(l *ledger.Ledger) {
			if _, err := l.AddDecision("Which target?", "ship v2", "user", ""); err != nil {
				t.Fatalf("AddDecision: %v", err)
			}
		})
		a := New(Opts{})
		if _, err := a.GoalSet(repo, "ship v2.1", "D-1", "go test ./...", "<3600 s"); err != nil {
			t.Fatalf("GoalSet: %v", err)
		}
		out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
		if err != nil {
			t.Fatalf("SessionStartContext: %v", err)
		}
		line := "GOAL G-1 (active): ship v2.1 (D-1, only the user changes it; check: not checked yet)\n\n"
		if !strings.Contains(out, line) {
			t.Errorf("output lacks %q:\n%s", line, out)
		}
	})

	t.Run("no evidence", func(t *testing.T) {
		repo := sessionLedger(t, sessionSettings())
		withLedger(t, repo, func(l *ledger.Ledger) {
			if _, err := l.AddDecision("Which target?", "ship v2", "user", ""); err != nil {
				t.Fatalf("AddDecision: %v", err)
			}
		})
		a := New(Opts{})
		if _, err := a.GoalSet(repo, "ship v2.1", "D-1", "", ""); err != nil {
			t.Fatalf("GoalSet: %v", err)
		}
		out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
		if err != nil {
			t.Fatalf("SessionStartContext: %v", err)
		}
		line := "GOAL G-1 (active): ship v2.1 (D-1, only the user changes it; check: unmeasurable: the goal names no evidence command, so the manager judges it)\n\n"
		if !strings.Contains(out, line) {
			t.Errorf("output lacks %q:\n%s", line, out)
		}
	})

	t.Run("no goal leaves the block byte for byte", func(t *testing.T) {
		repo := sessionLedger(t, sessionSettings())
		a := New(Opts{})
		if _, err := a.HandoffWrite(repo, "manager", "goal: finish T-136\nnext: 6c"); err != nil {
			t.Fatalf("HandoffWrite: %v", err)
		}
		withLedger(t, repo, func(l *ledger.Ledger) {
			if _, err := l.AddDecision("Which target?", "ship v2", "user", ""); err != nil {
				t.Fatalf("AddDecision: %v", err)
			}
		})
		before, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
		if err != nil {
			t.Fatalf("SessionStartContext before goal: %v", err)
		}
		if strings.Contains(before, "GOAL") {
			t.Errorf("output before a goal holds GOAL:\n%s", before)
		}
		if _, err := a.GoalSet(repo, "ship v2.1", "D-1", "go test ./...", "<3600 s"); err != nil {
			t.Fatalf("GoalSet: %v", err)
		}
		after, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
		if err != nil {
			t.Fatalf("SessionStartContext after goal: %v", err)
		}
		start := strings.Index(after, "\nGOAL G-1 ")
		if start < 0 {
			t.Fatalf("output after a goal lacks the goal line:\n%s", after)
		}
		start++
		end := strings.Index(after[start:], "\n\n")
		if end < 0 {
			t.Fatalf("goal line has no blank line after it:\n%s", after)
		}
		stripped := after[:start] + after[start+end+2:]
		if stripped != before {
			t.Errorf("block without the goal line differs from the goal-less block\n--- stripped ---\n%s\n--- before ---\n%s", stripped, before)
		}
	})

	t.Run("unreadable goal", func(t *testing.T) {
		newRepo := func(t *testing.T) string {
			repo := sessionLedger(t, sessionSettings())
			a := New(Opts{})
			if _, err := a.HandoffWrite(repo, "manager", "goal: finish T-136\nnext: 6c"); err != nil {
				t.Fatalf("HandoffWrite: %v", err)
			}
			withLedger(t, repo, func(l *ledger.Ledger) {
				if err := l.SetSetting(refresher.HandoffAtKey("manager"), "2026-11-12T00:00:00Z"); err != nil {
					t.Fatalf("set handoff time: %v", err)
				}
			})
			insertDecisionAt(t, repo, "2026-11-12T05:00:00Z", "Which target?", "ship v2", "user", "")
			return repo
		}
		baseline := newRepo(t)
		damaged := newRepo(t)
		a := New(Opts{})
		if _, err := a.GoalSet(damaged, "ship v2.1", "D-1", "go test ./...", "<3600 s"); err != nil {
			t.Fatalf("GoalSet: %v", err)
		}
		db, err := sql.Open("sqlite", filepath.Join(damaged, ".anjir2", "ledger.db"))
		if err != nil {
			t.Fatalf("open db: %v", err)
		}
		if _, err := db.Exec(`UPDATE goals SET set_at = 'not a time'`); err != nil {
			db.Close()
			t.Fatalf("damage goal time: %v", err)
		}
		db.Close()

		want, err := runSessionStart(t, baseline, "mgr-pane", `{"source":"startup"}`)
		if err != nil {
			t.Fatalf("SessionStartContext baseline: %v", err)
		}
		got, err := runSessionStart(t, damaged, "mgr-pane", `{"source":"startup"}`)
		if err != nil {
			t.Fatalf("SessionStartContext damaged: %v", err)
		}
		if !strings.Contains(got, "goal: finish T-136\nnext: 6c\n") {
			t.Errorf("handoff is missing from the damaged output:\n%s", got)
		}
		start := strings.Index(got, "GOAL: not readable: ")
		if start < 0 {
			t.Fatalf("output lacks the not-readable line:\n%s", got)
		}
		end := strings.Index(got[start:], "\n\n")
		if end < 0 {
			t.Fatalf("not-readable line has no blank line after it:\n%s", got)
		}
		line := got[start : start+end]
		if strings.Contains(line, "\n") {
			t.Errorf("not-readable line breaks across lines: %q", line)
		}
		stripped := got[:start] + got[start+end+2:]
		if stripped != want {
			t.Errorf("block without the not-readable line differs from the goal-less block\n--- stripped ---\n%s\n--- want ---\n%s", stripped, want)
		}
	})

	t.Run("the goal line costs the room", func(t *testing.T) {
		repo := sessionLedger(t, sessionSettings())
		a := New(Opts{})
		handoff := "handoff start\n" + strings.Repeat("0123456789abcdef\n", (7<<10)/17)
		if _, err := a.HandoffWrite(repo, "manager", handoff); err != nil {
			t.Fatalf("HandoffWrite: %v", err)
		}
		insertDecisionAt(t, repo, "2026-11-12T05:00:00Z", "Which target?", "ship v2", "user", "")
		target := strings.Repeat("é", 500)
		if n := utf8.RuneCountInString(target); n != 500 {
			t.Fatalf("target runes = %d; want 500", n)
		}
		if _, err := a.GoalSet(repo, target, "D-1", "go test ./...", "<3600 s"); err != nil {
			t.Fatalf("GoalSet: %v", err)
		}
		withLedger(t, repo, func(l *ledger.Ledger) {
			for i := 1; i <= 200; i++ {
				if _, err := l.AddOpenDecision(fmt.Sprintf("question %03d %s", i, strings.Repeat("w", 150)), ""); err != nil {
					t.Fatalf("AddOpenDecision: %v", err)
				}
			}
		})
		out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
		if err != nil {
			t.Fatalf("SessionStartContext: %v", err)
		}
		if len(out) >= seatblock.BlockLimit {
			t.Errorf("block is %d bytes, want under %d", len(out), seatblock.BlockLimit)
		}
		line := "GOAL G-1 (blocked): " + target + " (D-1, only the user changes it; check: not checked yet)\n\n"
		if !strings.Contains(out, line) {
			t.Errorf("goal line missing or wrong:\n%.2000s", out)
		}
	})
}

// unreadSettings returns the unread text, the shown mark and the carry memory
// of a seat, read with withLedger.
func unreadSettings(t *testing.T, repo, seat string) (text string, hasText bool, mark string, hasMark bool, carry string, hasCarry bool) {
	t.Helper()
	withLedger(t, repo, func(l *ledger.Ledger) {
		v, ok, err := l.Setting(refresher.UnreadKey(seat))
		if err != nil {
			t.Fatalf("read unread setting: %v", err)
		}
		text, hasText = v, ok
		v, ok, err = l.Setting(refresher.UnreadShownKey(seat))
		if err != nil {
			t.Fatalf("read unread-shown setting: %v", err)
		}
		mark, hasMark = v, ok
		v, ok, err = l.Setting(refresher.UnreadCarryKey(seat))
		if err != nil {
			t.Fatalf("read unread-carry setting: %v", err)
		}
		carry, hasCarry = v, ok
	})
	return
}

// unreadRepo returns a repository whose manager unread text is text and whose
// shown mark is mark when it is not empty.
func unreadRepo(t *testing.T, text, mark string) string {
	t.Helper()
	settings := sessionSettings()
	settings[refresher.UnreadKey("manager")] = text
	if mark != "" {
		settings[refresher.UnreadShownKey("manager")] = mark
	}
	return sessionLedger(t, settings)
}

// checkUnreadSettings checks the stored manager unread text and shown mark
// against wantText and wantMark, empty for not set. It returns the stored mark.
func checkUnreadSettings(t *testing.T, repo, wantText, wantMark string) string {
	t.Helper()
	text, hasText, mark, hasMark, _, _ := unreadSettings(t, repo, "manager")
	if hasText != (wantText != "") || (hasText && text != wantText) {
		t.Errorf("unread text = %q (%v), want %q", text, hasText, wantText)
	}
	if hasMark != (wantMark != "") || (hasMark && mark != wantMark) {
		t.Errorf("unread shown mark = %q (%v), want %q", mark, hasMark, wantMark)
	}
	return mark
}

// withUnreadStore swaps unreadStore for a wrapper around the real ledger and
// restores it after the test.
func withUnreadStore(t *testing.T, wrap func(refresher.Ledger) refresher.Ledger) {
	t.Helper()
	old := unreadStore
	t.Cleanup(func() { unreadStore = old })
	unreadStore = func(repo string) (refresher.Ledger, func(), error) {
		l, err := ledgerFor(repo)
		if err != nil {
			return nil, nil, err
		}
		return wrap(l), func() { l.Close() }, nil
	}
}

// TestSessionStartShowsUnread: a manager clear with stored reports and no shown
// mark prints the reports section before the rules and marks it shown; a clear
// whose mark is set, a startup whose mark is set, and a clear of another seat
// print no section; a startup without a mark, a resume and a compact change
// nothing; status shows no section and writes no setting; a long block keeps
// the long-block line first and the section right after it.
func TestSessionStartShowsUnread(t *testing.T) {
	const report = "the first report\n\n---\n\nthe second report"
	const memory = `{"session":"sess-1","base":{"texts":[],"leftOut":0},"kept":{"texts":["the first report"],"leftOut":0}}`
	both := []string{refresher.UnreadKey("manager"), refresher.UnreadCarryKey("manager"), refresher.UnreadShownKey("manager")}
	for _, tc := range []struct {
		name        string
		seat        string
		pane        string
		source      string
		text        string
		mark        string
		wantShow    bool
		wantText    string
		wantMark    string
		wantMarkNew bool
		wantConf    bool
		wantCall    string
		wantCarry   string
	}{
		{"rule a clear shows and marks", "manager", "mgr-pane", "clear", report, "", true, report, "", true, true, "mark", memory},
		{"rule b clear with mark deletes all three", "manager", "mgr-pane", "clear", report, "2026-11-12T00:00:00Z", false, "", "", false, true, "both", ""},
		{"rule c startup with mark deletes all three", "manager", "mgr-pane", "startup", report, "2026-11-12T00:00:00Z", false, "", "", false, false, "both", ""},
		{"rule c startup without mark changes nothing", "manager", "mgr-pane", "startup", report, "", false, report, "", false, false, "", memory},
		{"rule c resume changes nothing", "manager", "mgr-pane", "resume", report, "2026-11-12T00:00:00Z", false, report, "2026-11-12T00:00:00Z", false, false, "", memory},
		{"rule c compact changes nothing", "manager", "mgr-pane", "compact", report, "2026-11-12T00:00:00Z", false, report, "2026-11-12T00:00:00Z", false, false, "", memory},
		{"architect clear shows nothing and keeps the keys", "architect", "arch-pane", "clear", report, "2026-11-12T00:00:00Z", false, report, "2026-11-12T00:00:00Z", false, true, "", memory},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := unreadRepo(t, tc.text, tc.mark)
			withLedger(t, repo, func(l *ledger.Ledger) {
				if err := l.SetSetting(refresher.UnreadCarryKey("manager"), memory); err != nil {
					t.Fatalf("set memory: %v", err)
				}
			})
			rec := &unreadLedger{}
			withUnreadStore(t, func(l refresher.Ledger) refresher.Ledger {
				rec.Ledger = l
				return rec
			})
			before := time.Now().Add(-time.Second)
			out, err := runSessionStart(t, repo, tc.pane, `{"source":"`+tc.source+`"}`)
			if err != nil {
				t.Fatalf("SessionStartContext: %v", err)
			}
			section := "REPORTS THE USER MAY NOT HAVE READ"
			if tc.wantShow {
				if !strings.Contains(out, seatblock.UnreadSection(tc.text)) {
					t.Errorf("output lacks the unread section:\n%s", out)
				}
			} else if strings.Contains(out, section) {
				t.Errorf("output holds the unread section:\n%s", out)
			}
			switch tc.wantCall {
			case "mark":
				if rec.calls != 1 || len(rec.set) != 1 || rec.set[refresher.UnreadShownKey("manager")] == "" || len(rec.del) != 0 {
					t.Errorf("set = %v, del = %v, calls = %d; want the mark set alone", rec.set, rec.del, rec.calls)
				}
			case "both":
				if rec.calls != 1 || len(rec.set) != 0 || strings.Join(rec.del, ",") != strings.Join(both, ",") {
					t.Errorf("set = %v, del = %v, calls = %d; want the three keys deleted", rec.set, rec.del, rec.calls)
				}
			default:
				if rec.calls != 0 {
					t.Errorf("ReplaceSettings calls = %d, want 0", rec.calls)
				}
			}
			_, _, _, _, gotCarry, hasCarry := unreadSettings(t, repo, "manager")
			if hasCarry != (tc.wantCarry != "") || (hasCarry && gotCarry != tc.wantCarry) {
				t.Errorf("unread carry memory = %q (%v), want %q", gotCarry, hasCarry, tc.wantCarry)
			}
			wantMark := tc.wantMark
			if tc.wantMarkNew {
				var ok bool
				_, _, wantMark, ok, _, _ = unreadSettings(t, repo, "manager")
				if !ok {
					t.Fatal("unread shown mark was not set")
				}
			}
			mark := checkUnreadSettings(t, repo, tc.wantText, wantMark)
			if tc.wantMarkNew {
				at, err := time.Parse(time.RFC3339Nano, mark)
				if err != nil {
					t.Fatalf("unread shown mark %q: %v", mark, err)
				}
				if at.Before(before) || at.After(time.Now().Add(time.Second)) {
					t.Errorf("unread shown mark = %v, want about now", at)
				}
			}
			if _, ok := sessionRefresh(t, repo, tc.seat); ok != tc.wantConf {
				t.Errorf("refresh.%s.confirmed written = %v, want %v", tc.seat, ok, tc.wantConf)
			}
		})
	}

	t.Run("section before the rules section", func(t *testing.T) {
		repo := unreadRepo(t, report, "")
		s := rulesHome(t)
		if _, err := s.Add(rules.Rule{ID: "a", Seats: rules.AllSeats(), Words: "one"}); err != nil {
			t.Fatalf("Add: %v", err)
		}
		out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"clear"}`)
		if err != nil {
			t.Fatalf("SessionStartContext: %v", err)
		}
		sectionIdx := strings.Index(out, "REPORTS THE USER MAY NOT HAVE READ")
		rulesIdx := strings.Index(out, "USER RULES")
		if sectionIdx < 0 || rulesIdx < 0 || sectionIdx > rulesIdx {
			t.Fatalf("unread section at %d is not before USER RULES at %d:\n%s", sectionIdx, rulesIdx, out)
		}
	})

	t.Run("status shows no section and writes no setting", func(t *testing.T) {
		repo := unreadRepo(t, report, "")
		out := runStatus(t, repo)
		if strings.Contains(out, "REPORTS THE USER MAY NOT HAVE READ") {
			t.Errorf("status holds the unread section:\n%s", out)
		}
		checkUnreadSettings(t, repo, report, "")
	})

	t.Run("long block line first and section right after it", func(t *testing.T) {
		repo := unreadRepo(t, report, "")
		long := "handoff start\n" + strings.Repeat("0123456789abcdef\n", 12000/17)
		if _, err := New(Opts{}).HandoffWrite(repo, "manager", long); err != nil {
			t.Fatalf("HandoffWrite: %v", err)
		}
		out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"clear"}`)
		if err != nil {
			t.Fatalf("SessionStartContext: %v", err)
		}
		if !strings.HasPrefix(out, longBlockLine) {
			t.Errorf("output does not start with the long block line:\n%.200s", out)
		}
		if !strings.HasPrefix(out, longBlockLine+seatblock.UnreadSection(report)) {
			t.Errorf("the unread section does not follow the long block line at once:\n%.400s", out)
		}
	})
}

// unreadLedger wraps a refresher.Ledger: it records every ReplaceSettings call
// and fails a read or a replace when an error is set.
type unreadLedger struct {
	refresher.Ledger
	settingKey string
	settingErr error
	replaceErr error
	calls      int
	set        map[string]string
	del        []string
}

func (l *unreadLedger) Setting(key string) (string, bool, error) {
	if l.settingErr != nil && (l.settingKey == "" || key == l.settingKey) {
		return "", false, l.settingErr
	}
	return l.Ledger.Setting(key)
}

func (l *unreadLedger) ReplaceSettings(set map[string]string, del []string) error {
	l.calls++
	l.set, l.del = set, del
	if l.replaceErr != nil {
		return l.replaceErr
	}
	return l.Ledger.ReplaceSettings(set, del)
}

// errWriter is an io.Writer that always fails.
type errWriter struct{ err error }

func (w errWriter) Write([]byte) (int, error) { return 0, w.err }

// sessionMust fails the test when err is not nil.
func sessionMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// TestSessionStartUnreadErrors: a failing unread read or delete prints the block
// of today and joins the error, and a failed mark write keeps the printed
// section with the mark unset; refresh.manager.confirmed is still written on a
// clear. A failed output write sets no mark, deletes nothing and writes no
// confirmed time.
func TestSessionStartUnreadErrors(t *testing.T) {
	const report = "the stored report"
	settingErr := errors.New("unread read failed")
	replaceErr := errors.New("unread write failed")
	writeErr := errors.New("output write failed")

	// baseline is the manager clear block of a repository with no unread keys.
	baselineRepo := sessionLedger(t, sessionSettings())
	baseline, err := runSessionStart(t, baselineRepo, "mgr-pane", `{"source":"clear"}`)
	if err != nil {
		t.Fatalf("baseline SessionStartContext: %v", err)
	}

	for _, tc := range []struct {
		name       string
		source     string
		text       string
		mark       string
		settingKey string
		settingErr error
		replaceErr error
		wantErr    error
		wantOut    string
		repeatShow bool
	}{
		{"read of the text fails", "clear", report, "", refresher.UnreadKey("manager"), settingErr, nil, settingErr, baseline, false},
		{"read of the shown mark fails", "clear", report, "2026-11-12T00:00:00Z", refresher.UnreadShownKey("manager"), settingErr, nil, settingErr, baseline, false},
		{"mark write fails", "clear", report, "", "", nil, replaceErr, replaceErr, seatblock.UnreadSection(report) + baseline, true},
		{"delete fails", "clear", report, "2026-11-12T00:00:00Z", "", nil, replaceErr, replaceErr, baseline, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := unreadRepo(t, tc.text, tc.mark)
			withUnreadStore(t, func(l refresher.Ledger) refresher.Ledger {
				return &unreadLedger{Ledger: l, settingKey: tc.settingKey, settingErr: tc.settingErr, replaceErr: tc.replaceErr}
			})
			out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"`+tc.source+`"}`)
			if err == nil {
				t.Fatal("SessionStartContext returned nil, want the unread error")
			}
			if !strings.Contains(err.Error(), tc.wantErr.Error()) {
				t.Errorf("error = %v, want it to name %v", err, tc.wantErr)
			}
			if out != tc.wantOut {
				t.Errorf("output mismatch\n--- got ---\n%s\n--- want ---\n%s", out, tc.wantOut)
			}
			if _, ok := sessionRefresh(t, repo, "manager"); !ok {
				t.Error("refresh.manager.confirmed was not written on a clear")
			}
			checkUnreadSettings(t, repo, tc.text, tc.mark)
			if tc.repeatShow {
				again, err := runSessionStart(t, repo, "mgr-pane", `{"source":"`+tc.source+`"}`)
				if err == nil {
					t.Error("second SessionStartContext returned nil, want the unread error again")
				}
				if !strings.Contains(again, seatblock.UnreadSection(tc.text)) {
					t.Errorf("the next clear does not show the reports again:\n%s", again)
				}
			}
		})
	}

	t.Run("output write fails", func(t *testing.T) {
		for _, tc := range []struct {
			name, mark string
		}{
			{"show path sets no mark", ""},
			{"delete path deletes nothing", "2026-11-12T00:00:00Z"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo := unreadRepo(t, report, tc.mark)
				t.Setenv("HERDR_PANE_ID", "mgr-pane")
				err := New(Opts{}).SessionStartContext(context.Background(), repo, strings.NewReader(`{"source":"clear"}`), errWriter{err: writeErr})
				if err == nil || !strings.Contains(err.Error(), writeErr.Error()) {
					t.Fatalf("SessionStartContext error = %v, want %v", err, writeErr)
				}
				checkUnreadSettings(t, repo, report, tc.mark)
				if _, ok := sessionRefresh(t, repo, "manager"); ok {
					t.Error("refresh.manager.confirmed was written although the output failed")
				}
			})
		}
	})
}

// sessionUnreadReportLine is one finished assistant report record.
func sessionUnreadReportLine(text string) string {
	content, _ := json.Marshal([]map[string]string{{"type": "text", "text": text}})
	return `{"type":"assistant","message":{"role":"assistant","stop_reason":"end_turn","content":` + string(content) + `}}`
}

// sessionUnreadToolUseLine is one assistant record that stopped on a tool use.
// The reader skips it because its stop reason is not end_turn.
func sessionUnreadToolUseLine(text string) string {
	content, _ := json.Marshal([]map[string]string{{"type": "text", "text": text}})
	return `{"type":"assistant","message":{"role":"assistant","stop_reason":"tool_use","content":` + string(content) + `}}`
}

// sessionUnreadPromptLine is one user prompt record with a timestamp.
func sessionUnreadPromptLine(text string) string {
	content, _ := json.Marshal(text)
	return `{"type":"user","timestamp":"2026-11-12T12:53:30Z","message":{"role":"user","content":` + string(content) + `}}`
}

// sessionUnreadPanes is a fake refresher.Panes for the end-to-end unread test.
// On the wrap request it appends the wrap request and the wrap answer to the
// transcript file of the current session, so the answer comes after the wrap
// request and is skipped by ctxmeter.UnansweredReports. It records the /clear
// delivery.
type sessionUnreadPanes struct {
	transcript string
	home       string // when set, each refresh starts a new session under home
	refreshes  int
	session    string
	answer     string
	cleared    bool
	typed      []string
}

func (p *sessionUnreadPanes) Owns(context.Context, string) error { return nil }

func (p *sessionUnreadPanes) PaneSession(_ context.Context, pane string) (herdr.PaneSession, error) {
	id := p.session
	if id == "" {
		id = "sess-m"
	}
	return herdr.PaneSession{Exists: true, Agent: "claude", Status: "idle", SessionID: id, Cwd: sessionRepo}, nil
}

func (p *sessionUnreadPanes) ReadANSI(context.Context, string, int) (string, error) {
	return "❯", nil
}

func (p *sessionUnreadPanes) Prompt(context.Context, string, string) error { return nil }

func (p *sessionUnreadPanes) Deliver(_ context.Context, _, text string) error {
	switch {
	case text == "/clear":
		p.cleared = true
	case strings.HasPrefix(text, "anjir2: your context is at "):
		path := p.transcript
		if p.home != "" {
			var err error
			path, err = ctxmeter.TranscriptPath(p.home, sessionRepo, p.session)
			if err != nil {
				return err
			}
		}
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		defer f.Close()
		lines := sessionUnreadPromptLine(text) + "\n" + sessionUnreadReportLine(p.answer) + "\n"
		_, err = f.WriteString(lines)
		return err
	default:
		p.typed = append(p.typed, text)
	}
	return nil
}

func (p *sessionUnreadPanes) ShowNotification(context.Context, string, string) error { return nil }

// sessionUnreadClock is a refresher.Clock the test moves by hand.
type sessionUnreadClock struct{ now time.Time }

func (c *sessionUnreadClock) Now() time.Time { return c.now }

// TestRefreshReportReachesTheNewSession runs the real refresher and ledger end
// to end: the transcript holds a report, the wrap request and the wrap answer;
// the clear stores the report alone; the manager clear hook prints it between
// the two marker lines and marks it shown with the text kept; the second clear
// hook prints no section and deletes all three keys.
func TestRefreshReportReachesTheNewSession(t *testing.T) {
	const report = "the unanswered report"
	const answer = "the wrap answer"
	home := t.TempDir()
	repo := sessionLedger(t, map[string]string{
		managerPaneKey:   "m1",
		architectPaneKey: "a1",
		"claude.home":    home,
	})
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	sessionMust(t, err)
	t.Cleanup(func() { l.Close() })
	path, err := ctxmeter.TranscriptPath(home, sessionRepo, "sess-m")
	sessionMust(t, err)
	sessionMust(t, os.MkdirAll(filepath.Dir(path), 0o755))
	sessionMust(t, os.WriteFile(path, []byte(sessionUnreadReportLine(report)+"\n"), 0o600))
	panes := &sessionUnreadPanes{transcript: path, answer: answer}
	clock := &sessionUnreadClock{now: time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)}
	measure := func(string, int) (ctxmeter.Result, error) {
		return ctxmeter.Result{Percent: 30, Window: 1000000, Model: "claude-opus-5-5", Source: "table"}, nil
	}
	lastPrompt := func(string) (time.Time, error) { return time.Time{}, nil }
	hook := func(string) (bool, error) { return true, nil }
	ref := refresher.New(l, panes, clock, measure, lastPrompt, hook, "/default", refresher.Seats{
		Manager: managerPaneKey, Architect: architectPaneKey, ManagerRole: "manager", ArchitectRole: "architect", Language: "English",
	})
	ctx := context.Background()

	// The manager reaches the gate and the wrap text goes out after the grace.
	sessionMust(t, ref.Tick(ctx))
	clock.now = clock.now.Add(30 * time.Second)
	sessionMust(t, ref.Tick(ctx))
	clock.now = clock.now.Add(20 * time.Second)
	sessionMust(t, ref.Tick(ctx))
	if len(panes.typed) != 0 {
		t.Fatalf("typed = %q, want only the wrap request", panes.typed)
	}

	// The seat writes its handoff and the /clear goes out.
	sessionMust(t, l.SetSetting(refresher.HandoffKey("manager"), "handoff text"))
	clock.now = clock.now.Add(time.Second)
	sessionMust(t, l.SetSetting(refresher.HandoffAtKey("manager"), clock.now.UTC().Format(time.RFC3339Nano)))
	clock.now = clock.now.Add(2 * time.Minute)
	sessionMust(t, ref.Tick(ctx))
	if !panes.cleared {
		t.Fatal("/clear was not delivered")
	}

	// The clear hook prints the report between the markers and not the answer,
	// marks the section shown and keeps the payload.
	out, err := runSessionStart(t, repo, "m1", `{"source":"clear"}`)
	sessionMust(t, err)
	wantSection := "----- reports start -----\n" + report + "\n----- reports end -----\n\n"
	if !strings.Contains(out, wantSection) {
		t.Errorf("hook output lacks the report between the markers:\n%s", out)
	}
	if strings.Contains(out, answer) {
		t.Errorf("hook output holds the wrap answer:\n%s", out)
	}
	_, _, mark, hasMark, _, _ := unreadSettings(t, repo, "manager")
	if !hasMark {
		t.Error("unread shown mark was not set")
	}
	mark = checkUnreadSettings(t, repo, report, mark)
	if _, err := time.Parse(time.RFC3339Nano, mark); err != nil {
		t.Errorf("unread shown mark %q: %v", mark, err)
	}

	// A second clear hook shows no section and deletes both keys.
	out, err = runSessionStart(t, repo, "m1", `{"source":"clear"}`)
	sessionMust(t, err)
	if strings.Contains(out, "REPORTS THE USER MAY NOT HAVE READ") {
		t.Errorf("second hook output holds the unread section:\n%s", out)
	}
	checkUnreadSettings(t, repo, "", "")
}

// sessionUnreadCarrySetting is the carry memory JSON a test decodes.
type sessionUnreadCarrySetting struct {
	Session string `json:"session"`
	Base    struct {
		Texts   []string `json:"texts"`
		LeftOut int      `json:"leftOut"`
	} `json:"base"`
	Kept struct {
		Texts   []string `json:"texts"`
		LeftOut int      `json:"leftOut"`
	} `json:"kept"`
}

// checkSessionUnread checks the three unread settings after a hook step. An
// empty wantSession means the setting must be absent; a stored memory must name
// wantSession with wantBase and wantKept and nothing left out.
func checkSessionUnread(t *testing.T, repo, wantText, wantSession string, wantBase, wantKept []string) {
	t.Helper()
	text, hasText, mark, hasMark, carry, hasCarry := unreadSettings(t, repo, "manager")
	if hasText != (wantText != "") || (hasText && text != wantText) {
		t.Errorf("unread text = %q (%v), want %q", text, hasText, wantText)
	}
	if hasMark != (wantText != "") || (hasMark && mark == "") {
		t.Errorf("unread shown mark = %q (%v), want stored %v", mark, hasMark, wantText != "")
	}
	if hasCarry != (wantSession != "") {
		t.Fatalf("unread carry memory = %q (%v), want stored %v", carry, hasCarry, wantSession != "")
	}
	if wantSession == "" {
		return
	}
	var c sessionUnreadCarrySetting
	if err := json.Unmarshal([]byte(carry), &c); err != nil {
		t.Fatalf("carry memory %q: %v", carry, err)
	}
	if c.Session != wantSession || strings.Join(c.Base.Texts, "|") != strings.Join(wantBase, "|") || c.Base.LeftOut != 0 {
		t.Errorf("carry = %+v, want session %q base %q left out 0", c, wantSession, wantBase)
	}
	if strings.Join(c.Kept.Texts, "|") != strings.Join(wantKept, "|") || c.Kept.LeftOut != 0 {
		t.Errorf("carry kept = %q left out %d, want %q left out 0", c.Kept.Texts, c.Kept.LeftOut, wantKept)
	}
}

// runSessionRefresh runs one whole refresh: it starts the next session, moves
// the clock past the cooldown and the wrap steps, writes the handoff, lets the
// /clear go out, runs the clear hook and returns its output.
func runSessionRefresh(t *testing.T, repo string, l *ledger.Ledger, ref *refresher.Refresher, panes *sessionUnreadPanes, clock *sessionUnreadClock) string {
	t.Helper()
	ctx := context.Background()
	panes.refreshes++
	panes.session = fmt.Sprintf("sess-%d", panes.refreshes)
	panes.cleared = false
	for _, d := range []time.Duration{31 * time.Minute, 30 * time.Second, 20 * time.Second} {
		clock.now = clock.now.Add(d)
		sessionMust(t, ref.Tick(ctx))
	}
	sessionMust(t, l.SetSetting(refresher.HandoffKey("manager"), "handoff text"))
	clock.now = clock.now.Add(time.Second)
	sessionMust(t, l.SetSetting(refresher.HandoffAtKey("manager"), clock.now.UTC().Format(time.RFC3339Nano)))
	clock.now = clock.now.Add(2 * time.Minute)
	sessionMust(t, ref.Tick(ctx))
	if !panes.cleared {
		t.Fatal("/clear was not delivered")
	}
	out, err := runSessionStart(t, repo, "m1", `{"source":"clear"}`)
	sessionMust(t, err)
	return out
}

// TestRefreshReportSurvivesTwoRefreshes runs three refreshes over real
// transcripts, ledger and refresher. Report one is stored by the first and
// shown; the second transcript repeats it in a tool_use turn the reader skips
// and adds report two, so report one reaches the hook only through the carry
// memory; a person writes in the third session and the carry ends, so the
// third store erases the text, the memory and the mark.
func TestRefreshReportSurvivesTwoRefreshes(t *testing.T) {
	const reportOne = "the first unanswered report"
	const reportTwo = "the second unanswered report"
	const answer = "the wrap answer"
	home := t.TempDir()
	repo := sessionLedger(t, map[string]string{
		managerPaneKey: "m1",
		"claude.home":  home,
	})
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	sessionMust(t, err)
	t.Cleanup(func() { l.Close() })
	pathFor := func(id string) string {
		path, err := ctxmeter.TranscriptPath(home, sessionRepo, id)
		sessionMust(t, err)
		sessionMust(t, os.MkdirAll(filepath.Dir(path), 0o755))
		return path
	}
	writeLines := func(path string, lines ...string) {
		sessionMust(t, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600))
	}
	p1, p2, p3 := pathFor("sess-1"), pathFor("sess-2"), pathFor("sess-3")
	writeLines(p1, sessionUnreadReportLine(reportOne))
	writeLines(p2,
		sessionUnreadPromptLine("<command-name>/clear</command-name>"),
		sessionUnreadToolUseLine(reportOne),
		sessionUnreadReportLine(reportTwo),
	)
	writeLines(p3, sessionUnreadPromptLine("<command-name>/clear</command-name>"))
	panes := &sessionUnreadPanes{home: home, answer: answer}
	clock := &sessionUnreadClock{now: time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)}
	measure := func(string, int) (ctxmeter.Result, error) {
		return ctxmeter.Result{Percent: 30, Window: 1000000, Model: "claude-opus-5-5", Source: "table"}, nil
	}
	noPrompt := func(string) (time.Time, error) { return time.Time{}, nil }
	hasHook := func(string) (bool, error) { return true, nil }
	ref := refresher.New(l, panes, clock, measure, noPrompt, hasHook, "/default", refresher.Seats{
		Manager: managerPaneKey, Architect: architectPaneKey, ManagerRole: "manager", ArchitectRole: "architect", Language: "English",
	})
	// Refresh one: report one is stored, shown and marked, with an empty base.
	out := runSessionRefresh(t, repo, l, ref, panes, clock)
	if !strings.Contains(out, reportOne) {
		t.Errorf("first hook output lacks report one:\n%s", out)
	}
	checkSessionUnread(t, repo, reportOne, "sess-1", nil, []string{reportOne})

	// Refresh two: report one stands only as a skipped tool_use turn in the
	// transcript, so it comes from the memory; report two is the finished turn.
	out = runSessionRefresh(t, repo, l, ref, panes, clock)
	if n := strings.Count(out, reportOne); n != 1 {
		t.Errorf("second hook output holds report one %d times, want 1:\n%s", n, out)
	}
	i1, i2 := strings.Index(out, reportOne), strings.Index(out, reportTwo)
	if i1 < 0 || i2 < 0 || i1 > i2 {
		t.Errorf("second hook output report one at %d, report two at %d; want report one before report two:\n%s", i1, i2, out)
	}
	checkSessionUnread(t, repo, reportOne+"\n\n---\n\n"+reportTwo, "sess-2", []string{reportOne}, []string{reportOne, reportTwo})

	// A person writes in session three before its refresh; no report follows.
	f, err := os.OpenFile(p3, os.O_APPEND|os.O_WRONLY, 0o600)
	sessionMust(t, err)
	_, err = f.WriteString(sessionUnreadPromptLine("a question from the person") + "\n")
	sessionMust(t, err)
	sessionMust(t, f.Close())

	// Refresh three: the carry ends, text, memory and mark are erased, and the
	// hook shows neither report.
	out = runSessionRefresh(t, repo, l, ref, panes, clock)
	for _, report := range []string{reportOne, reportTwo} {
		if strings.Contains(out, report) {
			t.Errorf("third hook output holds %q:\n%s", report, out)
		}
	}
	checkSessionUnread(t, repo, "", "", nil, nil)
}
