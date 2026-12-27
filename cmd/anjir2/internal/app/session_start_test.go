package app

import (
	"bytes"
	"context"
	"database/sql"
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
	"github.com/mfh7/anjir/v2/internal/ledger"
)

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
		"Your duties: checks design notes and specs against the goal, reads the diff of every ticket, decides reversible choices, sends irreversible ones to the user; writes no work artifacts.\n"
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
		{"built-in architect", config.Project{}, "architect", "Your duties: checks design notes and specs against the goal, reads the diff of every ticket, decides reversible choices, sends irreversible ones to the user; writes no work artifacts.\n"},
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
