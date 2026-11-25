package draw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The providers box goldens come from the D-628 mockup's Main, Busy, Idle,
// Narrow and BusyNarrow frames, through the BL5 brief's extractor command (run
// 2026-11-23; re-run 2026-11-26 byte for byte the same):
//
//	cd ~/work/anjir2-bootstrap/mockup-D628/project && python3 -I -c "
//	import subprocess
//	R=lambda f:[l[4:-1] for l in subprocess.run(['python3','-I','../rows.py',f+'.dc.html'],capture_output=True,text=True).stdout.splitlines()]
//	top=lambda t,w:'╭─ '+t+' '+'─'*(w-5-len(t))+'╮'
//	box=lambda c,w:'│ '+c.ljust(w-4)+' │'
//	bot=lambda w:'╰'+'─'*(w-2)+'╯'
//	inner=lambda r:r[2:-2]
//	M,B,N,BN,I=R('Main'),R('Busy'),R('Narrow'),R('BusyNarrow'),R('Idle')
//	Rt=lambda rows,a:[r[a:] for r in rows]
//	sol='blocked since 11-21 21:22'
//	q=lambda s:s.replace('no quota · back 11-25 10:33*',sol).replace('out of quota · back 11-25 10:33*',sol)
//	mainProv=[box(q(inner(r)).rstrip(),54) if r.startswith('│') else r for r in Rt(M[22:28],56)]
//	idleProv=[box(q(inner(r)).rstrip(),54) if r.startswith('│') else r for r in Rt(I[9:15],56)]
//	bp=[inner(r).rstrip() for r in Rt(B[42:48],72)[1:-1]]
//	bp=[bp[0],q(bp[1]),bp[2],bp[3]+' · in use by T-570']
//	busyProv=[top('providers',42)]+[box(c,42) for c in bp]+[bot(42)]
//	off=inner(M[26][56:]).rstrip()
//	def nprov(rows,extra):
//	 o=[]
//	 for r in rows:
//	  c=inner(r); g,name,st=c[:2],c[2:15].rstrip(),q(c[15:]).rstrip()
//	  if name=='gpt-6.1-sol': name='openai/gpt-6.1-sol'
//	  o.append(g+name.ljust(19)+st+extra.get(name,''))
//	 return o
//	narrowProv=[N[34]]+[box(c,60) for c in nprov(N[35:38],{})+[off]]+[N[38]]
//	busyNarrowProv=[BN[61]]+[box(c,60) for c in nprov(BN[62:65],{'kenari/*':' · in use by T-570'})+[off]]+[BN[65]]
//	for k,G in (('mainProvidersGolden',mainProv),('idleProvidersGolden',idleProv),('busyProvidersGolden',busyProv),('narrowProvidersGolden',narrowProv),('busyNarrowProvidersGolden',busyNarrowProv)):
//	 print(k);[print('    '+repr(x)) for x in G]
//	"
//
// The output below is its, with one row removed: the four boxes that hold a
// not_during row drop it here, because that row is another box's work (Q8).
// Busy has no such row and keeps its five.
var (
	mainProvidersGolden = []string{
		`╭─ providers · quota and errors ─────────────────────╮`,
		`│ ✗ openai/gpt-6.1-sol blocked since 11-21 21:22     │`,
		`│ ✗ zai/glm-5.3        blocked since 05:17 · 1308    │`,
		`│ ✓ kenari/*           ok · in use by T-572          │`,
		`╰────────────────────────────────────────────────────╯`,
	}
	idleProvidersGolden = []string{
		`╭─ providers · quota and errors ─────────────────────╮`,
		`│ ✗ openai/gpt-6.1-sol blocked since 11-21 21:22     │`,
		`│ ✓ zai/glm-5.3        ok · last used 04:18          │`,
		`│ ✓ kenari/*           ok · last used 04:12          │`,
		`╰────────────────────────────────────────────────────╯`,
	}
	busyProvidersGolden = []string{
		`╭─ providers ────────────────────────────╮`,
		`│ ✗ openai/gpt-6.1-sol                   │`,
		`│     blocked since 11-21 21:22          │`,
		`│ ✓ zai/glm-5.3 ok · cap 600 lines       │`,
		`│ ✓ kenari/* ok · in use by T-570        │`,
		`╰────────────────────────────────────────╯`,
	}
	narrowProvidersGolden = []string{
		`╭─ providers ──────────────────────────────────────────────╮`,
		`│ ✗ openai/gpt-6.1-sol blocked since 11-21 21:22           │`,
		`│ ✗ zai/glm-5.3        blocked since 05:17 · 1308          │`,
		`│ ✓ kenari/*           ok · in use by T-572                │`,
		`╰──────────────────────────────────────────────────────────╯`,
	}
	busyNarrowProvidersGolden = []string{
		`╭─ providers ──────────────────────────────────────────────╮`,
		`│ ✗ openai/gpt-6.1-sol blocked since 11-21 21:22           │`,
		`│ ✓ zai/glm-5.3        ok · cap 600 lines                  │`,
		`│ ✓ kenari/*           ok · in use by T-570                │`,
		`╰──────────────────────────────────────────────────────────╯`,
	}
)

// providersMailLabel is the label of sol's block: the ChatGPT quota line, long
// enough to be left out of a row.
const providersMailLabel = "The ChatGPT user has reached their Subscription Sharing usage limit. Ask the use"

// providersTime is a wall-clock time on the mockup's day, in the mockup's zone.
func providersTime(day, hour, minute int) time.Time {
	return time.Date(2026, 11, day, hour, minute, 0, 0, wideZone())
}

// providersIdleNow is the Idle frame's clock: 04:30 on the mockup's day.
func providersIdleNow() time.Time {
	return providersTime(22, 4, 30)
}

// providersMainSnap is the Main frame's providers at wideNow. Its times are the
// real ledger ones behind the mockup: sol's block is event 5977
// (2026-11-21T14:22:37Z, the first api-block of sol after its newest done run),
// zai's block event 6156 (22:17:59Z, label "1308", cap 600), kenari/glm-5-3
// runs T-572 (run 1256, start 22:34:15Z) and kenari/deepseek-v4-1-flash ended
// its run at 05:30.
func providersMainSnap() board.Snapshot {
	return board.Snapshot{
		Providers: []board.Provider{
			{
				Model:     "kenari/deepseek-v4-1-flash",
				LastStart: providersTime(22, 5, 20),
				LastUsed:  providersTime(22, 5, 30),
			},
			{
				Model:     "kenari/glm-5-3",
				InUse:     []string{"T-572"},
				LastStart: time.Date(2026, 11, 21, 22, 34, 15, 0, time.UTC),
			},
			{
				Model:   "openai/gpt-6.1-sol",
				Blocked: true,
				Since:   time.Date(2026, 11, 21, 14, 22, 37, 0, time.UTC),
				Label:   providersMailLabel,
			},
			{
				Model:   "zai/glm-5.3",
				Cap:     600,
				Blocked: true,
				Since:   time.Date(2026, 11, 21, 22, 17, 59, 0, time.UTC),
				Label:   "1308",
			},
		},
	}
}

// providersBusySnap is the Busy frame's providers at busyNow: sol is blocked,
// zai runs T-569 under its cap of 600, and kenari/deepseek-v4-1-flash runs
// T-570.
func providersBusySnap() board.Snapshot {
	return board.Snapshot{
		Providers: []board.Provider{
			{
				Model:     "kenari/deepseek-v4-1-flash",
				InUse:     []string{"T-570"},
				LastStart: providersTime(22, 4, 0),
			},
			{
				Model:   "openai/gpt-6.1-sol",
				Blocked: true,
				Since:   time.Date(2026, 11, 21, 14, 22, 37, 0, time.UTC),
				Label:   providersMailLabel,
			},
			{
				Model:     "zai/glm-5.3",
				Cap:       600,
				InUse:     []string{"T-569"},
				LastStart: providersTime(22, 4, 5),
			},
		},
	}
}

// providersIdleSnap is the Idle frame's providers: sol is blocked, zai last ran
// at 04:13 and ended at 04:18, and kenari/deepseek-v4-1-flash last ran at 04:05
// and ended at 04:12.
func providersIdleSnap() board.Snapshot {
	return board.Snapshot{
		Providers: []board.Provider{
			{
				Model:     "kenari/deepseek-v4-1-flash",
				LastStart: providersTime(22, 4, 5),
				LastUsed:  providersTime(22, 4, 12),
			},
			{
				Model:   "openai/gpt-6.1-sol",
				Blocked: true,
				Since:   time.Date(2026, 11, 21, 14, 22, 37, 0, time.UTC),
				Label:   providersMailLabel,
			},
			{
				Model:     "zai/glm-5.3",
				Cap:       600,
				LastStart: providersTime(22, 4, 13),
				LastUsed:  providersTime(22, 4, 18),
			},
		},
	}
}

// providersWideNameSnap is two models whose names hold an emoji and CJK text,
// so the width check sees a two-cell rune and a rune wider than ASCII.
func providersWideNameSnap() board.Snapshot {
	return board.Snapshot{
		Providers: []board.Provider{
			{
				Model:     "📦/🗺-model",
				LastStart: providersTime(22, 5, 20),
				LastUsed:  providersTime(22, 5, 30),
			},
			{
				Model:     "模型/deepseek-v4-1-flash",
				Blocked:   true,
				Since:     providersTime(22, 5, 17),
				LastStart: providersTime(22, 4, 5),
			},
		},
	}
}

// TestProvidersBoxMatchesMockup: every frame's box is the mockup's, byte for
// byte, row count included.
func TestProvidersBoxMatchesMockup(t *testing.T) {
	cases := []struct {
		name   string
		snap   board.Snapshot
		width  int
		titled bool
		now    time.Time
		golden []string
	}{
		{"Main", providersMainSnap(), 54, true, wideNow(), mainProvidersGolden},
		{"Idle", providersIdleSnap(), 54, true, providersIdleNow(), idleProvidersGolden},
		{"Busy", providersBusySnap(), 42, false, busyNow(), busyProvidersGolden},
		{"Narrow", providersMainSnap(), 60, false, wideNow(), narrowProvidersGolden},
		{"BusyNarrow", providersBusySnap(), 60, false, busyNow(), busyNarrowProvidersGolden},
	}
	for _, tc := range cases {
		got := plainBox(providersBox(tc.snap, tc.width, tc.titled, tc.now))
		if !slices.Equal(got, tc.golden) {
			t.Errorf("%s: box rows differ\n got:\n%s\nwant:\n%s",
				tc.name, strings.Join(got, "\n"), strings.Join(tc.golden, "\n"))
		}
	}
}

// TestProviderRowText: the state text of every row form. A blocked row names
// its block time and carries the provider's label only when it is short; an ok
// row shows at most one detail, the first that holds.
func TestProviderRowText(t *testing.T) {
	now := wideNow()
	cases := []struct {
		name string
		ps   []board.Provider
		want string
	}{
		{
			"blocked with a short label",
			[]board.Provider{{Model: "zai/glm-5.3", Blocked: true, Since: providersTime(22, 5, 17), Label: "1308"}},
			"blocked since 05:17 · 1308",
		},
		{
			"blocked with a long label",
			[]board.Provider{{Model: "zai/glm-5.3", Blocked: true, Since: providersTime(22, 5, 17), Label: providersMailLabel}},
			"blocked since 05:17",
		},
		{
			"blocked with a label holding a blank",
			[]board.Provider{{Model: "zai/glm-5.3", Blocked: true, Since: providersTime(22, 5, 17), Label: "1308 4"}},
			"blocked since 05:17",
		},
		{
			"blocked with a nine-cell label",
			[]board.Provider{{Model: "zai/glm-5.3", Blocked: true, Since: providersTime(22, 5, 17), Label: "123456789"}},
			"blocked since 05:17",
		},
		{
			"blocked since today",
			[]board.Provider{{Model: "zai/glm-5.3", Blocked: true, Since: providersTime(22, 5, 17)}},
			"blocked since 05:17",
		},
		{
			"blocked since another day",
			[]board.Provider{{Model: "zai/glm-5.3", Blocked: true, Since: providersTime(21, 21, 22)}},
			"blocked since 11-21 21:22",
		},
		{
			"running capped model",
			[]board.Provider{{Model: "zai/glm-5.3", Cap: 600, InUse: []string{"T-569"}, LastStart: providersTime(22, 4, 5)}},
			"ok · cap 600 lines",
		},
		{
			"idle capped model",
			[]board.Provider{{Model: "zai/glm-5.3", Cap: 600, LastStart: providersTime(22, 4, 13), LastUsed: providersTime(22, 4, 18)}},
			"ok · last used 04:18",
		},
		{
			"in use by one task",
			[]board.Provider{{Model: "zai/glm-5.3", InUse: []string{"T-572"}, LastStart: providersTime(22, 5, 20)}},
			"ok · in use by T-572",
		},
		{
			"in use by two tasks of a fold",
			[]board.Provider{
				{Model: "kenari/glm-5-3", InUse: []string{"T-10"}, LastStart: providersTime(22, 5, 20)},
				{Model: "kenari/deepseek-v4-1-flash", InUse: []string{"T-9"}, LastStart: providersTime(22, 4, 5)},
			},
			"ok · in use by T-9, T-10",
		},
		{
			"last used today",
			[]board.Provider{{Model: "kenari/deepseek-v4-1-flash", LastStart: providersTime(22, 5, 20), LastUsed: providersTime(22, 5, 30)}},
			"ok · last used 05:30",
		},
		{
			"last used yesterday",
			[]board.Provider{{Model: "kenari/deepseek-v4-1-flash", LastStart: providersTime(21, 22, 30), LastUsed: providersTime(21, 23, 50)}},
			"ok · last used 11-21 23:50",
		},
		{
			"never ended",
			[]board.Provider{{Model: "kenari/deepseek-v4-1-flash", LastStart: providersTime(22, 5, 20)}},
			"ok",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows := providerRows(tc.ps, now)
			if len(rows) != 1 {
				t.Fatalf("the rows are %d, want one", len(rows))
			}
			if got := plainText(rows[0].state); got != tc.want {
				t.Errorf("state is %q, want %q", got, tc.want)
			}
		})
	}
}

// TestProvidersFoldAndOrder: a model with a cap or no provider part keeps its
// own row, a provider's other models fold into "<provider>/*", and the rows go
// blocked first, then by newest start, then by name.
func TestProvidersFoldAndOrder(t *testing.T) {
	cases := []struct {
		name string
		ps   []board.Provider
		want []string
	}{
		{
			"a provider's models fold into one row",
			[]board.Provider{
				{Model: "kenari/glm-5-3", LastStart: providersTime(22, 5, 20)},
				{Model: "kenari/deepseek-v4-1-flash", LastStart: providersTime(22, 4, 5)},
			},
			[]string{"kenari/*"},
		},
		{
			"a model with no provider part keeps its name",
			[]board.Provider{{Model: "gpt-6.1-sol", LastStart: providersTime(22, 5, 20)}},
			[]string{"gpt-6.1-sol"},
		},
		{
			"a blocked model never folds and comes first",
			[]board.Provider{
				{Model: "kenari/glm-5-3", LastStart: providersTime(22, 5, 20)},
				{Model: "zai/glm-5.3", Blocked: true, Since: providersTime(22, 5, 17)},
				{Model: "kenari/deepseek-v4-1-flash", LastStart: providersTime(22, 4, 5)},
			},
			[]string{"zai/glm-5.3", "kenari/*"},
		},
		{
			"a newer start comes first",
			[]board.Provider{
				{Model: "zai/glm-5.3", Cap: 600, LastStart: providersTime(22, 4, 5)},
				{Model: "kenari/deepseek-v4-1-flash", LastStart: providersTime(22, 4, 12)},
			},
			[]string{"kenari/*", "zai/glm-5.3"},
		},
		{
			"an equal start goes by name",
			[]board.Provider{
				{Model: "zai/glm-5.3", Cap: 600, LastStart: providersTime(22, 4, 5)},
				{Model: "openai/gpt-6.1-sol", Cap: 600, LastStart: providersTime(22, 4, 5)},
				{Model: "kenari/deepseek-v4-1-flash", LastStart: providersTime(22, 4, 5)},
			},
			[]string{"kenari/*", "openai/gpt-6.1-sol", "zai/glm-5.3"},
		},
		{
			"a capped model keeps its own row",
			[]board.Provider{
				{Model: "kenari/glm-5-3", LastStart: providersTime(22, 4, 5)},
				{Model: "kenari/deepseek-v4-1-flash", Cap: 600, LastStart: providersTime(22, 5, 20)},
			},
			[]string{"kenari/deepseek-v4-1-flash", "kenari/*"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows := providerRows(tc.ps, wideNow())
			got := make([]string, len(rows))
			for i, r := range rows {
				got[i] = r.name
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("rows are %q, want %q", got, tc.want)
			}
		})
	}
}

// TestProvidersAlignOrWrap: the wide box aligns its states in one column, Busy's
// 42-cell box moves a row's state under four dim blanks, and a continuation too
// long for its own row is cut with "…".
func TestProvidersAlignOrWrap(t *testing.T) {
	main := plainBox(providersBox(providersMainSnap(), 54, true, wideNow()))
	if len(main) != len(mainProvidersGolden) {
		t.Fatalf("the Main box has %d rows, want %d", len(main), len(mainProvidersGolden))
	}
	// The state column of the aligned form: the glyph, its blank, the longest
	// name (18 cells) and the blank after it.
	for i, want := range []string{
		"│ ✗ openai/gpt-6.1-sol blocked",
		"│ ✗ zai/glm-5.3        blocked",
		"│ ✓ kenari/*           ok",
	} {
		if row := main[i+1]; !strings.HasPrefix(row, want) {
			t.Errorf("row %d is %q, want the aligned prefix %q", i+1, row, want)
		}
	}

	busy := providersBox(providersBusySnap(), 42, false, busyNow())
	lines := plainBox(busy)
	if len(lines) != len(busyProvidersGolden) {
		t.Fatalf("the Busy box has %d rows, want %d", len(lines), len(busyProvidersGolden))
	}
	if !strings.HasPrefix(lines[1], "│ ✗ openai/gpt-6.1-sol") {
		t.Errorf("Busy's first model row is %q, want the glyph and the name alone", lines[1])
	}
	if want := busyProvidersGolden[2]; lines[2] != want {
		t.Errorf("Busy's continuation is %q, want %q", lines[2], want)
	}
	if cont := busy[2].parts; len(cont) < 2 || cont[1] != (part{"    ", dim}) {
		t.Errorf("the continuation opens with %q, want four dim blanks", cont)
	}

	cut := plainBox(providersBox(providersBusySnap(), 30, false, busyNow()))
	if want := "│     blocked since 11-21 2… │"; cut[2] != want {
		t.Errorf("the 30-cell continuation is %q, want %q", cut[2], want)
	}
}

// TestProvidersBoxNilWhenEmpty: no model and a width under four cells both draw
// no box at all, and an OffHours entry draws no row here.
func TestProvidersBoxNilWhenEmpty(t *testing.T) {
	off := board.Snapshot{OffHours: []board.OffHours{{Model: "zai/glm-5.3", Windows: []string{"Mon-Fri 13:00-17:00"}}}}
	cases := []struct {
		name  string
		snap  board.Snapshot
		width int
	}{
		{"no model", board.Snapshot{}, 54},
		{"no model, off hours set", off, 54},
		{"width 0", providersMainSnap(), 0},
		{"width 2", providersMainSnap(), 2},
		{"width 3", providersMainSnap(), 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if rows := providersBox(tc.snap, tc.width, true, wideNow()); rows != nil {
				t.Errorf("the box has %d rows, want none", len(rows))
			}
		})
	}
}

// TestProvidersBoxWidths: every row of every box, a wrapped continuation and a
// name holding wide runes included, is exactly as wide as the box.
func TestProvidersBoxWidths(t *testing.T) {
	cases := []struct {
		name string
		snap board.Snapshot
		now  time.Time
	}{
		{"Main", providersMainSnap(), wideNow()},
		{"Idle", providersIdleSnap(), providersIdleNow()},
		{"Busy", providersBusySnap(), busyNow()},
		{"emoji and CJK names", providersWideNameSnap(), wideNow()},
	}
	for _, tc := range cases {
		for _, width := range []int{4, 5, 6, 12, 30, 40, 42, 54, 60} {
			rows := providersBox(tc.snap, width, true, tc.now)
			if len(rows) == 0 {
				t.Fatalf("%s at %d: the box has no row", tc.name, width)
			}
			for i, line := range plainBox(rows) {
				if got := Cells(line); got != width {
					t.Errorf("%s at %d: row %d is %d cells, want %d: %q",
						tc.name, width, i, got, width, line)
				}
			}
		}
	}
}

// providerPart is the first part of a box whose text is exactly want.
func providerPart(rows []row, want string) (part, bool) {
	for _, r := range rows {
		for _, p := range r.parts {
			if p.text == want {
				return p, true
			}
		}
	}
	return part{}, false
}

// providerName is the first part of a box whose text starts with the name: the
// name part of an aligned row carries its padding.
func providerName(rows []row, name string) (part, bool) {
	for _, r := range rows {
		for _, p := range r.parts {
			if strings.HasPrefix(p.text, name) {
				return p, true
			}
		}
	}
	return part{}, false
}

// wantProviderPart fails unless a part's text is exactly text and its style is
// sgr.
func wantProviderPart(t *testing.T, rows []row, text, sgr string) {
	t.Helper()
	p, ok := providerPart(rows, text)
	if !ok {
		t.Fatalf("no part holds %q:\n%s", text, strings.Join(plainBox(rows), "\n"))
	}
	if p.sgr != sgr {
		t.Errorf("part %q has style %q, want %q", text, p.sgr, sgr)
	}
}

// TestProvidersBoxColor: every border piece is dim, the title, the glyphs and
// the state words carry the frame's styles, and no row's text depends on them.
func TestProvidersBoxColor(t *testing.T) {
	main := providersBox(providersMainSnap(), 54, true, wideNow())
	busy := providersBox(providersBusySnap(), 42, false, busyNow())
	if got := plainBox(main); !slices.Equal(got, mainProvidersGolden) {
		t.Errorf("the plain Main box differs from the golden:\n%s", strings.Join(got, "\n"))
	}
	if got := plainBox(busy); !slices.Equal(got, busyProvidersGolden) {
		t.Errorf("the plain Busy box differs from the golden:\n%s", strings.Join(got, "\n"))
	}

	for _, rows := range [][]row{main, busy} {
		for i, r := range rows {
			if len(r.parts) == 0 {
				t.Fatalf("row %d has no part", i)
			}
			if first := r.parts[0]; first.sgr != dim {
				t.Errorf("row %d opens with the style %q, want dim", i, first.sgr)
			}
			if last := r.parts[len(r.parts)-1]; last.sgr != dim {
				t.Errorf("row %d ends with the style %q, want dim", i, last.sgr)
			}
		}
	}

	wantProviderPart(t, main, "providers", bold)
	wantProviderPart(t, main, " · quota and errors", dim)
	wantProviderPart(t, main, "✗ ", ticketRed)
	wantProviderPart(t, main, "✓ ", providerOK)
	wantProviderPart(t, main, "blocked since 11-21 21:22", red)
	wantProviderPart(t, main, " · 1308", dim)
	wantProviderPart(t, main, "ok", green)
	wantProviderPart(t, main, " · in use by T-572", dim)
	wantProviderPart(t, busy, "    ", dim)

	for _, name := range []string{"openai/gpt-6.1-sol", "zai/glm-5.3", "kenari/*"} {
		p, ok := providerName(main, name)
		if !ok {
			t.Fatalf("no part holds the name %q", name)
		}
		if p.sgr != "" {
			t.Errorf("the name %q has style %q, want none", name, p.sgr)
		}
	}
}
