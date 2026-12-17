package draw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// The tickets box goldens come from the D-628 mockup's Main and Busy frames,
// through the extractor command of the BL2b brief (run 2026-11-22):
//
//	cd <D-628 mockup project dir> && for f in Main:12:21 Busy:25:41; do n=${f%%:*}; r=${f#*:}; python3 -I ../rows.py $n.dc.html | sed -n "${r%%:*},${r#*:}p" | python3 -I -c "import sys,re; D=[(r' · median run on this lane \d+m\d+',''),(r' · \+\d+ (−\d+ )?lines',''),(r' · ◎ O2 cycling, interrupted once',''),(r' · tests run on the merge',''),(r' · apply lock held',''),(r' out of quota',' blocked'),(r'(?<!/)gpt-6\.1-sol','openai/gpt-6.1-sol'),(r'✓ by hand ','✓         ')]; [print(repr(('│ '+(lambda c:[c:=re.sub(p,s,c) for p,s in D][-1])(r[2:-2]).rstrip().ljust(len(r)-4)+' │') if r.startswith('│ ') else r)) for r in (l.rstrip('\n')[4:-1] for l in sys.stdin)]"; done
//
// Its output is the 27 rows below, each exactly 110 cells: the 10 rows of
// Main's box and the 17 of Busy's. The derivations in the command are the
// architect's answers Q10-Q12: no median run and no +lines (no board source),
// no odd mark (BL4), no "tests run on the merge" and no "apply lock held" (no
// event), "blocked" for a provider label with a blank in it, the provider part
// kept in a lane name, and no hand mark until BL7a.
var (
	mainTicketsGolden = []string{
		`╭─ tickets · 2 open ─────────────────────────────────────────────────────────────────────────────────────────╮`,
		`│   task   title                            brief    write    test     review    fix   verify land     total │`,
		`│ ■ T-571  LANDMODE L4b1 "board ready row"  ✓ 4m17   ✓ 9m51   ✓ 1m56   ■ 14m06   –     –      ·        30m13 │`,
		`│          last  code-reviewer · pi kenari/glm-5-3 · ended by the stop                                       │`,
		`│ ▸ T-572  DEGEN1c1 "seat odd detection"    ✓ 15m41  ✓ 4m52   ✓ 2m09   ▸ 8m25    –     –      ·        31m09 │`,
		`│          now   code-reviewer · pi kenari/glm-5-3 · w8:p1AS                                                 │`,
		`│          lane  review fell back: zai/glm-5.3 error 1308 → openai/gpt-6.1-sol blocked → kenari/glm-5-3      │`,
		`│                                                                                                            │`,
		`│ ✓ done  ▸ running  ■ stopped  ✗ failed  ◆ ready  ↻ applying  · next  – not needed  (time per stage)        │`,
		`╰────────────────────────────────────────────────────────────────────────────────────────────────────────────╯`,
	}
	busyTicketsGolden = []string{
		`╭─ tickets · 6 open ─────────────────────────────────────────────────────────────────────────────────────────╮`,
		`│   task   title                            brief    write    test     review    fix   verify land     total │`,
		`│ ■ T-566  DEGEN1a "odd detection"          ✓ 4m19   ✓ 15m12  ✓ 2m00   ■ no lane –     –      ·        22m08 │`,
		`│          lane  review: zai/glm-5.3 841 lines over its cap 600 → openai/gpt-6.1-sol blocked → no lane left  │`,
		`│ ✗ T-565  LANDMODE L4a2c1 "apply crash sa… ✓ reused ✓ 30m49  ✓ 1m51   ✓         –     –      ✗ apply  49m07 │`,
		`│          land  apply: onto main at 9075d2b → refused: conflicts in internal/flow/continue.go               │`,
		`│ ▸ T-569  DEGEN1b1 "odd mark"              ✓ reused ✓ 21m44  ✓ 1m53   ▸ 4m27    –     –      ·        28m05 │`,
		`│          now   code-reviewer · pi zai/glm-5.3 · w8:p1AA                                                    │`,
		`│ ▸ T-570  DEGEN1b2 "odd run-pane action"   ✓ 3m22   ▸ 13m52  ·        ·         –     –      ·        17m15 │`,
		`│          now   code-writer · pi kenari/deepseek-v4-1-flash · w8:p1AC                                       │`,
		`│ ↻ T-562  LANDMODE L4a2b1 "apply gate"     ✓ reused ✓ 27m37  ✓ 1m53   ✓ 7m38    –     –      ↻ 0m40   37m50 │`,
		`│          land  apply: onto main at 9075d2b                                                                 │`,
		`│ ◆ T-567  LANDMODE L4a2c2 "apply parallel… ✓ 3m54   ✓ 23m49  ✓ 1m52   ✓ 15m53   –     –      ◆ ready  47m42 │`,
		`│          ready verified b93adaf · waits for a clean checkout; anjir2 continue T-567 applies it             │`,
		`│                                                                                                            │`,
		`│ ✓ done  ▸ running  ■ stopped  ✗ failed  ◆ ready  ↻ applying  · next  – not needed  (time per stage)        │`,
		`╰────────────────────────────────────────────────────────────────────────────────────────────────────────────╯`,
	}
)

// busyNow is the Busy frame's clock: 04:10 on the mockup's day.
func busyNow() time.Time {
	return time.Date(2026, 11, 22, 4, 10, 0, 0, wideZone())
}

// mainTicketsSnap is the Main frame's board: the stopped task T-571 and the
// working task T-572, with their stage times set so every cell of the box gives
// the golden time at wideNow().
func mainTicketsSnap() board.Snapshot {
	now := wideNow()
	s := wideSnapAt("96ad306", 7*time.Second, now)
	t571 := now.Add(-(30*time.Minute + 13*time.Second))
	brief571 := doneStage("brief", t571, 4*time.Minute+17*time.Second)
	write571 := doneStage("write", brief571.End, 9*time.Minute+51*time.Second)
	test571 := doneStage("test", write571.End, time.Minute+56*time.Second)
	t572 := now.Add(-(31*time.Minute + 9*time.Second))
	brief572 := doneStage("brief", t572, 15*time.Minute+41*time.Second)
	write572 := doneStage("write", brief572.End, 4*time.Minute+52*time.Second)
	test572 := doneStage("test", write572.End, 2*time.Minute+9*time.Second)
	s.Groups = []board.Group{
		{Name: board.GroupNeeds, Items: []board.Item{{
			ID: "T-571", Title: `LANDMODE L4b1 "board ready row"`, Tier: "reviewed", Status: "stopped",
			Run:     "code-reviewer pi / kenari/glm-5-3",
			Created: t571, Finished: now,
			Line: board.Line{Kind: "escalate", Text: "[cause: outside] review: blocking"},
			Stages: []board.Stage{
				write571, test571,
				// The review ran 14m06 before the stop ended it: a failed stage
				// with a start and no end.
				{Name: "review", State: board.StateFailed, Start: test571.End.Add(3 * time.Second)},
				waitingStage("land"),
			},
			Brief: brief571,
		}}},
		{Name: board.GroupWorking, Items: []board.Item{{
			ID: "T-572", Title: `DEGEN1c1 "seat odd detection"`, Tier: "reviewed", Status: "working",
			Created: t572,
			Line:    board.Line{Kind: "dispatch", Text: "reviewer code-reviewer"},
			Stages: []board.Stage{
				write572, test572,
				{Name: "review", State: board.StateActive, Start: test572.End.Add(2 * time.Second)},
				waitingStage("land"),
			},
			Brief: brief572,
			Lanes: laneChain(
				`lane review pi/zai/glm-5.3 -> pi/openai/gpt-6.1-sol: provider blocked (1308)`,
				`lane review pi/openai/gpt-6.1-sol -> pi/kenari/glm-5-3: provider blocked ("The ChatGPT user has reached their Subscription Sharing usage limit. Ask the use")`,
			),
		}}},
	}
	s.Team = []board.Member{{
		Seat: "code-reviewer", Role: board.RoleReviewer, Agent: "pi", Model: "kenari/glm-5-3",
		Pane: "w8:p1AS", Task: "T-572", State: "working",
	}}
	return s
}

// busyTicketsSnap is the Busy frame's board: two stopped tasks, two running,
// one applying and one ready, staged at busyNow() as the frame shows them.
// Every task of both fixtures is reviewed tier: the frames show a review round,
// which a one-shot task has not. The two land rows take their text from
// Item.Apply (BL1d); a detail test sets it on its own copy of this board.
func busyTicketsSnap() board.Snapshot {
	now := busyNow()
	s := wideSnapAt("9075d2b", 4*time.Second, now)
	t565 := now.Add(-(49*time.Minute + 7*time.Second))
	write565 := doneStage("write", t565, 30*time.Minute+49*time.Second)
	test565 := doneStage("test", write565.End, time.Minute+51*time.Second)
	t566 := now.Add(-(22*time.Minute + 8*time.Second))
	brief566 := doneStage("brief", t566, 4*time.Minute+19*time.Second)
	write566 := doneStage("write", brief566.End, 15*time.Minute+12*time.Second)
	test566 := doneStage("test", write566.End, 2*time.Minute)
	t569 := now.Add(-(28*time.Minute + 5*time.Second))
	write569 := doneStage("write", t569, 21*time.Minute+44*time.Second)
	test569 := doneStage("test", write569.End, time.Minute+53*time.Second)
	t570 := now.Add(-(17*time.Minute + 15*time.Second))
	brief570 := doneStage("brief", t570, 3*time.Minute+22*time.Second)
	t562 := now.Add(-(37*time.Minute + 50*time.Second))
	write562 := doneStage("write", t562, 27*time.Minute+37*time.Second)
	test562 := doneStage("test", write562.End, time.Minute+53*time.Second)
	review562 := doneStage("review", test562.End, 7*time.Minute+38*time.Second)
	t567 := now.Add(-(47*time.Minute + 42*time.Second))
	brief567 := doneStage("brief", t567, 3*time.Minute+54*time.Second)
	write567 := doneStage("write", brief567.End, 23*time.Minute+49*time.Second)
	test567 := doneStage("test", write567.End, time.Minute+52*time.Second)
	review567 := doneStage("review", test567.End, 15*time.Minute+53*time.Second)
	s.Groups = []board.Group{
		{Name: board.GroupNeeds, Items: []board.Item{
			{
				ID: "T-565", Title: `LANDMODE L4a2c1 "apply crash safety"`, Tier: "reviewed", Status: "stopped",
				Run:     "code-reviewer pi / kenari/glm-5-3",
				Created: t565, Finished: now,
				Line: board.Line{Kind: "escalate", Text: "[cause: outside] apply refused: git apply found conflicts in internal/flow/continue.go; nothing was written"},
				Stages: []board.Stage{
					write565, test565,
					// The hand review left no dispatch, so no time.
					{Name: "review", State: board.StateDone},
					{Name: "land", State: board.StateFailed},
				},
				Brief: reusedBrief(t565),
			},
			{
				ID: "T-566", Title: `DEGEN1a "odd detection"`, Tier: "reviewed", Status: "stopped",
				Run:     "code-reviewer pi / zai/glm-5.3",
				Created: t566, Finished: now,
				Line: board.Line{Kind: "escalate", Text: "no reviewer lane started: openai/gpt-6.1-sol skipped by the provider block of 2026-11-22T01:00:00Z (usage_limit_reached); worktree kept"},
				Stages: []board.Stage{
					write566, test566,
					// No lane started, so the review failed with no start: the
					// frame shows its lane row and no "last" row.
					{Name: "review", State: board.StateFailed},
					waitingStage("land"),
				},
				Brief: brief566,
				Lanes: laneChain(
					`lane review pi/zai/glm-5.3 -> pi/openai/gpt-6.1-sol: 841 changed lines over cap 600`,
					`lane review pi/openai/gpt-6.1-sol: provider blocked (out of quota)`,
				),
			},
		}},
		{Name: board.GroupWorking, Items: []board.Item{
			{
				ID: "T-562", Title: `LANDMODE L4a2b1 "apply gate"`, Tier: "reviewed", Status: "working",
				Run:     "code-writer pi / kenari/deepseek-v4-1-flash",
				Created: t562,
				Line:    board.Line{Kind: "dispatch", Text: "apply: onto main at 9075d2b"},
				Stages: []board.Stage{
					write562, test562, review562,
					{Name: "land", State: board.StateActive, Start: review562.End.Add(2 * time.Second)},
				},
				Brief: reusedBrief(t562),
			},
			{
				ID: "T-569", Title: `DEGEN1b1 "odd mark"`, Tier: "reviewed", Status: "working",
				Run:     "code-reviewer pi / zai/glm-5.3",
				Created: t569,
				Line:    board.Line{Kind: "dispatch", Text: "reviewer code-reviewer"},
				Stages: []board.Stage{
					write569, test569,
					{Name: "review", State: board.StateActive, Start: test569.End.Add(time.Second)},
					waitingStage("land"),
				},
				Brief: reusedBrief(t569),
			},
			{
				ID: "T-570", Title: `DEGEN1b2 "odd run-pane action"`, Tier: "reviewed", Status: "working",
				Run:     "code-writer pi / kenari/deepseek-v4-1-flash",
				Created: t570,
				Line:    board.Line{Kind: "dispatch", Text: "worker code-writer"},
				Stages: []board.Stage{
					{Name: "write", State: board.StateActive, Start: brief570.End.Add(time.Second)},
					waitingStage("test"), waitingStage("review"), waitingStage("land"),
				},
				Brief: brief570,
			},
		}},
		{Name: board.GroupReady, Items: []board.Item{{
			ID: "T-567", Title: `LANDMODE L4a2c2 "apply parallel gate"`, Tier: "reviewed", Status: "ready",
			Run:     "code-writer pi / kenari/deepseek-v4-1-flash",
			Created: t567,
			Line:    board.Line{Kind: "merge", Text: "ready: verified b93adaf, waits for a clean checkout"},
			Stages: []board.Stage{
				write567, test567, review567,
				{Name: "land", State: board.StateWaiting, Note: board.NoteReady},
			},
			Brief: brief567,
		}}},
	}
	s.Team = []board.Member{
		{Seat: "code-reviewer", Role: board.RoleReviewer, Agent: "pi", Model: "zai/glm-5.3", Pane: "w8:p1AA", Task: "T-569", State: "working"},
		{Seat: "code-writer", Role: board.RoleWriter, Agent: "pi", Model: "kenari/deepseek-v4-1-flash", Pane: "w8:p1AC", Task: "T-570", State: "working"},
	}
	return s
}

// doneStage is a stage that ran from at for d.
func doneStage(name string, at time.Time, d time.Duration) board.Stage {
	return board.Stage{Name: name, State: board.StateDone, Start: at, End: at.Add(d)}
}

// waitingStage is a stage the task has not started.
func waitingStage(name string) board.Stage {
	return board.Stage{Name: name, State: board.StateWaiting}
}

// reusedBrief is a brief round that took an earlier task's answered gaps: no
// round ran, so it starts and ends at at.
func reusedBrief(at time.Time) board.Stage {
	return board.Stage{Name: "brief", State: board.StateDone, Note: board.NoteReused, Start: at, End: at}
}

// laneChain is a task's lane chain from its "lane" lines as the ledger writes
// them, read by board.LaneChain so the test keeps no copy of the parse.
func laneChain(lines ...string) []board.LaneHop {
	events := make([]ledger.Event, len(lines))
	for i, line := range lines {
		events[i] = ledger.Event{ID: int64(i + 1), Kind: "lane", Line: line}
	}
	return board.LaneChain(events)
}

// ticketsTasks is the tasks the box draws, in the frames' order: by row rank,
// then by id (Q2). The fixtures keep the groups in the board's own order, so a
// box test starts here.
func ticketsTasks(s board.Snapshot) []board.Item {
	var tasks []board.Item
	for _, g := range s.Groups {
		switch g.Name {
		case board.GroupNeeds, board.GroupWorking, board.GroupReady:
			tasks = append(tasks, g.Items...)
		}
	}
	slices.SortStableFunc(tasks, func(a, b board.Item) int {
		if r := rowRank(a) - rowRank(b); r != 0 {
			return r
		}
		return board.IDCmp(a.ID, b.ID)
	})
	return tasks
}

// goldenRow is the golden row of a task, found by the id in its id column: the
// detail rows of the box leave that column blank.
func goldenRow(t *testing.T, rows []string, id string) string {
	t.Helper()
	for _, r := range rows {
		cells := []rune(r)
		if len(cells) > 9 && strings.TrimSpace(string(cells[4:9])) == id {
			return r
		}
	}
	t.Fatalf("no golden row for %s", id)
	return ""
}

// goldenCells are the stage columns of a golden row, in cells from the start of
// the row, as the BL2b brief measures them ("Mockup rows"): the content starts
// at 2 after "│ ", then the glyph and a blank, the id in 7 cells, the title in
// 32 cells and one blank, and the stage columns follow.
var goldenCells = []struct {
	stage string
	at    int
	width int
}{
	{"brief", 2 + 42, 9},
	{"write", 2 + 51, 9},
	{"test", 2 + 60, 9},
	{"review", 2 + 69, 10},
	{"fix", 2 + 79, 6},
	{"verify", 2 + 85, 7},
	{"land", 2 + 92, 8},
}

// goldenTotal is the total column of a golden row: right aligned in 6 cells.
const goldenTotalAt, goldenTotalWidth = 2 + 100, 6

// goldenCell is the cell text of a golden row at one column, without the
// padding of the column: the cells themselves never start or end with a blank.
// Every rune of the box is one cell wide, so runes count cells.
func goldenCell(t *testing.T, line string, at, width int) string {
	t.Helper()
	cells := []rune(line)
	if at+width > len(cells) {
		t.Fatalf("row %q has no cells %d..%d", line, at, at+width)
	}
	return strings.TrimSpace(string(cells[at : at+width]))
}

func TestTicketDuration(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{0, "0m00"},
		{40 * time.Second, "0m40"},
		{4*time.Minute + 17*time.Second, "4m17"},
		{14*time.Minute + 6*time.Second, "14m06"},
		{59*time.Minute + 59*time.Second, "59m59"},
		{time.Hour, "1h00"},
		{time.Hour + 5*time.Minute + 30*time.Second, "1h05"},
		{26 * time.Hour, "26h00"},
		{-time.Second, "0m00"},
	}
	for _, c := range cases {
		if got := ticketDur(c.d); got != c.want {
			t.Errorf("ticketDur(%v) = %q, want %q", c.d, got, c.want)
		}
	}
}

func TestTicketStageCells(t *testing.T) {
	base := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	now := base.Add(20 * time.Minute)
	oneShot := board.Item{Tier: "one-shot", Stages: []board.Stage{
		waitingStage("write"), waitingStage("test"), waitingStage("land"),
	}}
	noLane := board.Item{
		Status: "stopped", Finished: base.Add(14*time.Minute + 6*time.Second),
		Line:   board.Line{Kind: "escalate", Text: "no reviewer lane left"},
		Stages: []board.Stage{{Name: "review", State: board.StateFailed, Start: base}},
	}
	cases := []struct {
		name  string
		it    board.Item
		stage string
		want  string
	}{
		{"a stage the task does not need", board.Item{}, "fix", "–"},
		{"a brief round the task had none", board.Item{}, "brief", "–"},
		{"waiting", board.Item{Stages: []board.Stage{waitingStage("test")}}, "test", "·"},
		{"land ready", board.Item{Stages: []board.Stage{{Name: "land", State: board.StateWaiting, Note: board.NoteReady}}}, "land", "◆ ready"},
		{"active", board.Item{Stages: []board.Stage{{Name: "write", State: board.StateActive, Start: now.Add(-8*time.Minute - 25*time.Second)}}}, "write", "▸ 8m25"},
		{"active without a start", board.Item{Stages: []board.Stage{{Name: "write", State: board.StateActive}}}, "write", "▸"},
		{"land applying", board.Item{Stages: []board.Stage{{Name: "land", State: board.StateActive, Start: now.Add(-40 * time.Second)}}}, "land", "↻ 0m40"},
		{"done", board.Item{Stages: []board.Stage{doneStage("test", base, 4*time.Minute+17*time.Second)}}, "test", "✓ 4m17"},
		{"done without times", board.Item{Stages: []board.Stage{{Name: "review", State: board.StateDone}}}, "review", "✓"},
		{"review ended blocking", board.Item{Stages: []board.Stage{{Name: "review", State: board.StateDone, Note: "blocking", Start: base, End: base.Add(14*time.Minute + 6*time.Second)}}}, "review", "✗ 14m06"},
		{"review ended blocking without times", board.Item{Stages: []board.Stage{{Name: "review", State: board.StateDone, Note: "blocking"}}}, "review", "✗"},
		{"failed land", board.Item{Stages: []board.Stage{{Name: "land", State: board.StateFailed}}}, "land", "✗ apply"},
		{"failed with an end", board.Item{Stages: []board.Stage{{Name: "test", State: board.StateFailed, Start: base, End: base.Add(time.Minute + 5*time.Second)}}}, "test", "✗ 1m05"},
		{"failed with an end and no start", board.Item{Stages: []board.Stage{{Name: "test", State: board.StateFailed, End: base.Add(time.Minute)}}}, "test", "✗"},
		{"failed without an end, stopped on no lane", noLane, "review", "■ no lane"},
		{"failed without an end", board.Item{Status: "stopped", Finished: base.Add(14*time.Minute + 6*time.Second), Stages: []board.Stage{{Name: "review", State: board.StateFailed, Start: base}}}, "review", "■ 14m06"},
		{"failed without an end and no start", board.Item{Status: "stopped", Finished: base.Add(time.Minute), Stages: []board.Stage{{Name: "review", State: board.StateFailed}}}, "review", "■"},
		{"one-shot review", oneShot, "review", "–"},
		{"one-shot fix", oneShot, "fix", "–"},
		{"one-shot verify", oneShot, "verify", "–"},
	}
	for _, c := range cases {
		got := stageCell(c.it, c.stage, now)
		if got.text != c.want {
			t.Errorf("%s: stageCell(%s) = %q, want %q", c.name, c.stage, got.text, c.want)
		}
	}
}

func TestTicketBriefCell(t *testing.T) {
	base := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	now := base.Add(time.Hour)
	cases := []struct {
		name string
		it   board.Item
		want string
	}{
		{"no round", board.Item{}, "–"},
		{"active", board.Item{Brief: board.Stage{Name: "brief", State: board.StateActive, Start: now.Add(-8*time.Minute - 25*time.Second)}}, "▸ 8m25"},
		{"done", board.Item{Brief: doneStage("brief", base, 4*time.Minute+17*time.Second)}, "✓ 4m17"},
		{"reused", board.Item{Brief: board.Stage{Name: "brief", State: board.StateDone, Note: board.NoteReused, Start: base, End: base}}, "✓ reused"},
		{"skipped", board.Item{Brief: board.Stage{Name: "brief", State: board.StateDone, Note: "skipped", Start: base, End: base}}, "✓ skipped"},
		{"failed by the stop", board.Item{
			Status: "stopped", Finished: base.Add(5 * time.Minute),
			Brief: board.Stage{Name: "brief", State: board.StateFailed, Start: base},
		}, "■ 5m00"},
		{"blocking", board.Item{Brief: board.Stage{Name: "brief", State: board.StateFailed, Note: "blocking", Start: base, End: base.Add(time.Minute)}}, "✗ 1m00"},
	}
	for _, c := range cases {
		if got := stageCell(c.it, "brief", now).text; got != c.want {
			t.Errorf("%s: brief cell = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestTicketReviewNoLane(t *testing.T) {
	base := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	stop := board.Item{
		Status: "stopped", Finished: base.Add(14*time.Minute + 6*time.Second),
		Stages: []board.Stage{{Name: "review", State: board.StateFailed, Start: base}},
	}
	lines := []string{
		"provider error: usage_limit_reached; no reviewer lane left (tried: zai/glm-5.3); worktree kept",
		"no reviewer lane started: openai/gpt-6.1-sol skipped by the provider block of 2026-11-22T01:00:00Z (usage_limit_reached); worktree kept",
	}
	prefixes := []string{"", "[cause not set] ", "[cause: outside] "}
	for _, line := range lines {
		for _, prefix := range prefixes {
			it := stop
			it.Line = board.Line{Kind: "escalate", Text: prefix + line}
			if got := stageCell(it, "review", base).text; got != "■ no lane" {
				t.Errorf("%q + %q: review cell = %q, want %q", prefix, line, got, "■ no lane")
			}
		}
	}
	other := stop
	other.Line = board.Line{Kind: "escalate", Text: "[cause: outside] review: blocking"}
	if got := stageCell(other, "review", base).text; got != "■ 14m06" {
		t.Errorf("another stop line: review cell = %q, want %q", got, "■ 14m06")
	}
}

func TestTicketRowGlyph(t *testing.T) {
	base := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name  string
		it    board.Item
		glyph string
		sgr   string
		rank  int
	}{
		{"stopped on a failed stage without an end", board.Item{
			Status: "stopped", Stages: []board.Stage{{Name: "review", State: board.StateFailed, Start: base}},
		}, "■", ticketRed, 0},
		{"stopped on a failed land", board.Item{
			Status: "stopped", Stages: []board.Stage{{Name: "land", State: board.StateFailed}},
		}, "✗", ticketRed, 1},
		{"stopped on a blocking review", board.Item{
			Status: "stopped", Stages: []board.Stage{{Name: "review", State: board.StateDone, Note: "blocking"}},
		}, "✗", ticketRed, 1},
		{"api-block", board.Item{
			Status: "working", Line: board.Line{Kind: "api-block"},
		}, "■", ticketRed, 0},
		{"ready", board.Item{Status: "ready"}, "◆", ticketYellow, 4},
		{"applying", board.Item{
			Status: "working", Stages: []board.Stage{{Name: "land", State: board.StateActive}},
		}, "↻", ticketCyan, 3},
		{"working", board.Item{Status: "working"}, "▸", ticketCyan, 2},
		{"open", board.Item{Status: "open"}, "▸", ticketCyan, 2},
		{"review", board.Item{Status: "review"}, "▸", ticketCyan, 2},
		{"done", board.Item{Status: "done"}, "✓", green, 5},
	}
	for _, c := range cases {
		glyph, sgr := rowGlyph(c.it)
		if glyph != c.glyph || sgr != c.sgr {
			t.Errorf("%s: rowGlyph = %q %q, want %q %q", c.name, glyph, sgr, c.glyph, c.sgr)
		}
		if got := rowRank(c.it); got != c.rank {
			t.Errorf("%s: rowRank = %d, want %d", c.name, got, c.rank)
		}
	}
}

func TestTicketTotal(t *testing.T) {
	now := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		it   board.Item
		want string
	}{
		{"running", board.Item{Created: now.Add(-(31*time.Minute + 9*time.Second))}, "31m09"},
		{"stopped", board.Item{Created: now.Add(-(22*time.Minute + 8*time.Second)), Finished: now}, "22m08"},
		{"ready", board.Item{Created: now.Add(-(47*time.Minute + 42*time.Second))}, "47m42"},
		{"over an hour", board.Item{Created: now.Add(-(time.Hour + 5*time.Minute + 30*time.Second))}, "1h05"},
		{"no creation time", board.Item{Finished: now}, ""},
	}
	for _, c := range cases {
		if got := totalCell(c.it, now); got != c.want {
			t.Errorf("%s: totalCell = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestTicketCellsMatchMockup: every cell of every task row of Main and Busy is
// the cell the golden row has at that column.
func TestTicketCellsMatchMockup(t *testing.T) {
	cases := []struct {
		name string
		snap board.Snapshot
		now  time.Time
		rows []string
	}{
		{"main", mainTicketsSnap(), wideNow(), mainTicketsGolden},
		{"busy", busyTicketsSnap(), busyNow(), busyTicketsGolden},
	}
	for _, c := range cases {
		tasks := ticketsTasks(c.snap)
		if len(tasks) == 0 {
			t.Fatalf("%s: the fixture has no task", c.name)
		}
		for _, it := range tasks {
			line := goldenRow(t, c.rows, it.ID)
			for _, col := range goldenCells {
				want := goldenCell(t, line, col.at, col.width)
				if got := stageCell(it, col.stage, c.now).text; got != want {
					t.Errorf("%s %s %s cell = %q, want %q", c.name, it.ID, col.stage, got, want)
				}
			}
			if want := goldenCell(t, line, goldenTotalAt, goldenTotalWidth); totalCell(it, c.now) != want {
				t.Errorf("%s %s total = %q, want %q", c.name, it.ID, totalCell(it, c.now), want)
			}
		}
	}
}

func TestTicketCellColors(t *testing.T) {
	if ticketRed != "\x1b[1;31m" || ticketCyan != "\x1b[1;36m" || ticketYellow != "\x1b[1;33m" {
		t.Fatalf("the box's colours changed: red %q, cyan %q, yellow %q", ticketRed, ticketCyan, ticketYellow)
	}
	base := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	now := base.Add(20 * time.Minute)
	cases := []struct {
		name  string
		it    board.Item
		stage string
		want  string
	}{
		{"not needed", board.Item{}, "fix", dim},
		{"waiting", board.Item{Stages: []board.Stage{waitingStage("test")}}, "test", dim},
		{"land ready", board.Item{Stages: []board.Stage{{Name: "land", State: board.StateWaiting, Note: board.NoteReady}}}, "land", ticketYellow},
		{"active", board.Item{Stages: []board.Stage{{Name: "write", State: board.StateActive, Start: base}}}, "write", ticketCyan},
		{"land applying", board.Item{Stages: []board.Stage{{Name: "land", State: board.StateActive, Start: base}}}, "land", ticketCyan},
		{"done", board.Item{Stages: []board.Stage{doneStage("test", base, time.Minute)}}, "test", green},
		{"reused", board.Item{Brief: reusedBrief(base)}, "brief", green},
		{"skipped", board.Item{Brief: board.Stage{Name: "brief", State: board.StateDone, Note: "skipped", Start: base, End: base}}, "brief", green},
		{"blocking review", board.Item{Stages: []board.Stage{{Name: "review", State: board.StateDone, Note: "blocking", Start: base, End: base.Add(time.Minute)}}}, "review", ticketRed},
		{"failed land", board.Item{Stages: []board.Stage{{Name: "land", State: board.StateFailed}}}, "land", ticketRed},
		{"failed with an end", board.Item{Stages: []board.Stage{{Name: "test", State: board.StateFailed, Start: base, End: base.Add(time.Minute)}}}, "test", ticketRed},
		{"failed on no lane", board.Item{
			Status: "stopped", Line: board.Line{Kind: "escalate", Text: "no reviewer lane left"},
			Stages: []board.Stage{{Name: "review", State: board.StateFailed}},
		}, "review", ticketRed},
		{"failed without an end", board.Item{
			Status: "stopped", Finished: base.Add(time.Minute),
			Stages: []board.Stage{{Name: "review", State: board.StateFailed, Start: base}},
		}, "review", ticketRed},
	}
	for _, c := range cases {
		if got := stageCell(c.it, c.stage, now).sgr; got != c.want {
			t.Errorf("%s: %s cell colour = %q, want %q", c.name, c.stage, got, c.want)
		}
	}
	rows := []struct {
		name string
		it   board.Item
		want string
	}{
		{"stop", board.Item{Status: "stopped", Stages: []board.Stage{{Name: "review", State: board.StateFailed, Start: base}}}, ticketRed},
		{"failure", board.Item{Status: "stopped", Stages: []board.Stage{{Name: "land", State: board.StateFailed}}}, ticketRed},
		{"ready", board.Item{Status: "ready"}, ticketYellow},
		{"running", board.Item{Status: "working"}, ticketCyan},
		{"applying", board.Item{Status: "working", Stages: []board.Stage{{Name: "land", State: board.StateActive}}}, ticketCyan},
		{"done", board.Item{Status: "done"}, green},
	}
	for _, c := range rows {
		if _, got := rowGlyph(c.it); got != c.want {
			t.Errorf("%s row colour = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestStageCellHeld: a waiting land stage with the held note draws "◆ held"
// in the ready yellow.
func TestStageCellHeld(t *testing.T) {
	it := board.Item{ID: "T-567", Status: "ready", Stages: []board.Stage{
		{Name: "land", State: board.StateWaiting, Note: board.NoteHeld},
	}}
	got := stageCell(it, "land", time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC))
	if got.text != "◆ held" || got.sgr != ticketYellow {
		t.Fatalf("held land cell = %+v, want ◆ held in %q", got, ticketYellow)
	}
}
