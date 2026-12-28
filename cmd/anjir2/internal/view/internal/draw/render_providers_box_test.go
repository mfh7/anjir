package draw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// The providers box goldens are the board's own output since D-1219 (PROVQ1b):
// one row per quota lane with its usage (providersUsage), in place of the
// D-628 mockup's model rows. The frames, widths and borders are still the
// mockup's. The model rows came from the Main, Busy, Idle, Narrow and
// BusyNarrow frames through the BL5 brief's extractor command (run 2026-11-23;
// re-run 2026-11-26 byte for byte the same):
//
//	cd <D-628 mockup project dir> && python3 -I -c "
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
// The output below is its, with the not_during row of the wide boxes kept
// apart. That row is pinned twice: mainProvidersOffGolden and
// idleProvidersOffGolden hold it, because a wide box draws it, while
// mainProvidersGolden, idleProvidersGolden, narrowProvidersGolden and
// busyNarrowProvidersGolden hold the model rows alone. The narrow frames draw
// no off row at all (Q8 b: wide only), and Busy's 42-cell box drops it by width,
// so busyProvidersGolden is the wide Busy golden as it stands.
var (
	mainProvidersGolden = []string{
		`╭─ providers · quota and errors ─────────────────────╮`,
		`│ ✗ chatgpt   blocked since 11-21 21:22              │`,
		`│     codex   0% 5h · 100% 1wk                       │`,
		`│     pi      unreadable (HTTP 401)                  │`,
		`│ ✗ zai                                              │`,
		`│     blocked since 05:17 · 1308 · 0/2000 5h · 1000… │`,
		`│ ✓ kenari    1% 1mo · 4% 1wk · in use by T-572      │`,
		`╰────────────────────────────────────────────────────╯`,
	}
	idleProvidersGolden = []string{
		`╭─ providers · quota and errors ─────────────────────╮`,
		`│ ✗ chatgpt   blocked since 11-21 21:22              │`,
		`│     codex   0% 5h · 100% 1wk                       │`,
		`│     pi      unreadable (HTTP 401)                  │`,
		`│ ✓ zai       0/2000 5h · 10004/10000 1wk            │`,
		`│ ✓ kenari    1% 1mo · 4% 1wk                        │`,
		`╰────────────────────────────────────────────────────╯`,
	}
	// mainProvidersOffGolden is the Main box with its off row, the one the
	// mockup draws under the model rows. The row does not take part in the state
	// column, so it keeps its two blanks whatever the names above it.
	mainProvidersOffGolden = []string{
		`╭─ providers · quota and errors ─────────────────────╮`,
		`│ ✗ chatgpt   blocked since 11-21 21:22              │`,
		`│     codex   0% 5h · 100% 1wk                       │`,
		`│     pi      unreadable (HTTP 401)                  │`,
		`│ ✗ zai                                              │`,
		`│     blocked since 05:17 · 1308 · 0/2000 5h · 1000… │`,
		`│ ✓ kenari    1% 1mo · 4% 1wk · in use by T-572      │`,
		`│   zai/* off Mon-Fri 13:00-17:00 WIB (not_during)   │`,
		`╰────────────────────────────────────────────────────╯`,
	}
	// idleProvidersOffGolden is the Idle box with the same off row: the window
	// list belongs to the board, not to the frame's clock.
	idleProvidersOffGolden = []string{
		`╭─ providers · quota and errors ─────────────────────╮`,
		`│ ✗ chatgpt   blocked since 11-21 21:22              │`,
		`│     codex   0% 5h · 100% 1wk                       │`,
		`│     pi      unreadable (HTTP 401)                  │`,
		`│ ✓ zai       0/2000 5h · 10004/10000 1wk            │`,
		`│ ✓ kenari    1% 1mo · 4% 1wk                        │`,
		`│   zai/* off Mon-Fri 13:00-17:00 WIB (not_during)   │`,
		`╰────────────────────────────────────────────────────╯`,
	}
	busyProvidersGolden = []string{
		`╭─ providers ────────────────────────────╮`,
		`│ ✗ chatgpt   blocked since 11-21 21:22  │`,
		`│     codex   0% 5h · 100% 1wk           │`,
		`│     pi      unreadable (HTTP 401)      │`,
		`│ ✓ zai                                  │`,
		`│     0/2000 5h · 10004/10000 1wk · in … │`,
		`│ ✓ kenari                               │`,
		`│     1% 1mo · 4% 1wk · in use by T-570  │`,
		`╰────────────────────────────────────────╯`,
	}
	narrowProvidersGolden = []string{
		`╭─ providers ──────────────────────────────────────────────╮`,
		`│ ✗ chatgpt   blocked since 11-21 21:22                    │`,
		`│     codex   0% 5h · 100% 1wk                             │`,
		`│     pi      unreadable (HTTP 401)                        │`,
		`│ ✗ zai                                                    │`,
		`│     blocked since 05:17 · 1308 · 0/2000 5h · 10004/1000… │`,
		`│ ✓ kenari    1% 1mo · 4% 1wk · in use by T-572            │`,
		`╰──────────────────────────────────────────────────────────╯`,
	}
	busyNarrowProvidersGolden = []string{
		`╭─ providers ──────────────────────────────────────────────╮`,
		`│ ✗ chatgpt   blocked since 11-21 21:22                    │`,
		`│     codex   0% 5h · 100% 1wk                             │`,
		`│     pi      unreadable (HTTP 401)                        │`,
		`│ ✓ zai                                                    │`,
		`│     0/2000 5h · 10004/10000 1wk · in use by T-569 · cap… │`,
		`│ ✓ kenari    1% 1mo · 4% 1wk · in use by T-570            │`,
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

// providersUsage is the quota lines of the frames, in the forms anjir2 quota
// reads (2026-11-26): kenari in percent, zai in used/limit, and chatgpt with
// two accounts, one of them unreadable.
func providersUsage() []quota.Line {
	return []quota.Line{
		{Lane: "chatgpt", Account: "codex", Window: "5h", UsedPct: 0, HasUsedPct: true},
		{Lane: "chatgpt", Account: "codex", Window: "1wk", UsedPct: 100, HasUsedPct: true},
		{Lane: "chatgpt", Account: "pi", Reason: "HTTP 401"},
		{Lane: "kenari", Account: "pi", Window: "1mo", UsedPct: 1.1, HasUsedPct: true},
		{Lane: "kenari", Account: "pi", Window: "1wk", UsedPct: 4.6, HasUsedPct: true},
		{Lane: "zai", Account: "pi", Window: "5h", Used: 0, Limit: 2000, HasUsed: true},
		{Lane: "zai", Account: "pi", Window: "1wk", Used: 10004, Limit: 10000, HasUsed: true},
	}
}

// providersMainSnap is the Main frame's providers at wideNow. Its times are the
// real ledger ones behind the mockup: sol's block is event 5977
// (2026-11-21T14:22:37Z, the first api-block of sol after its newest done run),
// zai's block event 6156 (22:17:59Z, label "1308", cap 600), kenari/glm-5-3
// runs T-572 (run 1256, start 22:34:15Z) and kenari/deepseek-v4-1-flash ended
// its run at 05:30.
func providersMainSnap() board.Snapshot {
	return board.Snapshot{
		Usage: providersUsage(),
		Providers: []board.Provider{
			{
				Model:     "kenari/deepseek-v4-1-flash",
				Lane:      "kenari",
				LastStart: providersTime(22, 5, 20),
				LastUsed:  providersTime(22, 5, 30),
			},
			{
				Model:     "kenari/glm-5-3",
				Lane:      "kenari",
				InUse:     []string{"T-572"},
				LastStart: time.Date(2026, 11, 21, 22, 34, 15, 0, time.UTC),
			},
			{
				Model:   "openai/gpt-6.1-sol",
				Lane:    "chatgpt",
				Blocked: true,
				Since:   time.Date(2026, 11, 21, 14, 22, 37, 0, time.UTC),
				Label:   providersMailLabel,
			},
			{
				Model:   "zai/glm-5.3",
				Lane:    "zai",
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
		Usage: providersUsage(),
		Providers: []board.Provider{
			{
				Model:     "kenari/deepseek-v4-1-flash",
				Lane:      "kenari",
				InUse:     []string{"T-570"},
				LastStart: providersTime(22, 4, 0),
			},
			{
				Model:   "openai/gpt-6.1-sol",
				Lane:    "chatgpt",
				Blocked: true,
				Since:   time.Date(2026, 11, 21, 14, 22, 37, 0, time.UTC),
				Label:   providersMailLabel,
			},
			{
				Model:     "zai/glm-5.3",
				Lane:      "zai",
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
		Usage: providersUsage(),
		Providers: []board.Provider{
			{
				Model:     "kenari/deepseek-v4-1-flash",
				Lane:      "kenari",
				LastStart: providersTime(22, 4, 5),
				LastUsed:  providersTime(22, 4, 12),
			},
			{
				Model:   "openai/gpt-6.1-sol",
				Lane:    "chatgpt",
				Blocked: true,
				Since:   time.Date(2026, 11, 21, 14, 22, 37, 0, time.UTC),
				Label:   providersMailLabel,
			},
			{
				Model:     "zai/glm-5.3",
				Lane:      "zai",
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

// TestProvidersBoxMatchesMockup: every frame's box is the golden, byte for
// byte, row count included: the mockup's frame with D-1219's lane rows. The wide frames carry the off row of the board's
// off hours, and the narrow ones never do.
func TestProvidersBoxMatchesMockup(t *testing.T) {
	offMain := providersMainSnap()
	offMain.OffHours = sideOffHours()
	offIdle := providersIdleSnap()
	offIdle.OffHours = sideOffHours()
	cases := []struct {
		name   string
		snap   board.Snapshot
		width  int
		titled bool
		wide   bool
		now    time.Time
		golden []string
	}{
		{"Main", providersMainSnap(), 54, true, true, wideNow(), mainProvidersGolden},
		{"Idle", providersIdleSnap(), 54, true, true, providersIdleNow(), idleProvidersGolden},
		{"Busy", providersBusySnap(), 42, false, true, busyNow(), busyProvidersGolden},
		{"Narrow", providersMainSnap(), 60, false, false, wideNow(), narrowProvidersGolden},
		{"BusyNarrow", providersBusySnap(), 60, false, false, busyNow(), busyNarrowProvidersGolden},
		{"Main off", offMain, 54, true, true, wideNow(), mainProvidersOffGolden},
		{"Idle off", offIdle, 54, true, true, providersIdleNow(), idleProvidersOffGolden},
		{"Main off narrow", offMain, 60, false, false, wideNow(), narrowProvidersGolden},
	}
	for _, tc := range cases {
		got := plainBox(providersBox(tc.snap, tc.width, tc.titled, tc.wide, tc.now))
		if !slices.Equal(got, tc.golden) {
			t.Errorf("%s: box rows differ\n got:\n%s\nwant:\n%s",
				tc.name, strings.Join(got, "\n"), strings.Join(tc.golden, "\n"))
		}
	}
}

// TestProviderRowText: the state text of every row form (D-1219). A blocked
// row names its block time and carries the provider's label only when it is
// short; then comes the lane's usage, here none read; then the tasks that run
// the lane and the cap of its one running capped model. "ok" and "last used"
// are gone.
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
			"blocked since 05:17 · 1308 · usage not read",
		},
		{
			"blocked with a long label",
			[]board.Provider{{Model: "zai/glm-5.3", Blocked: true, Since: providersTime(22, 5, 17), Label: providersMailLabel}},
			"blocked since 05:17 · usage not read",
		},
		{
			"blocked with a label holding a blank",
			[]board.Provider{{Model: "zai/glm-5.3", Blocked: true, Since: providersTime(22, 5, 17), Label: "1308 4"}},
			"blocked since 05:17 · usage not read",
		},
		{
			"blocked with a nine-cell label",
			[]board.Provider{{Model: "zai/glm-5.3", Blocked: true, Since: providersTime(22, 5, 17), Label: "123456789"}},
			"blocked since 05:17 · usage not read",
		},
		{
			"blocked since today",
			[]board.Provider{{Model: "zai/glm-5.3", Blocked: true, Since: providersTime(22, 5, 17)}},
			"blocked since 05:17 · usage not read",
		},
		{
			"blocked since another day",
			[]board.Provider{{Model: "zai/glm-5.3", Blocked: true, Since: providersTime(21, 21, 22)}},
			"blocked since 11-21 21:22 · usage not read",
		},
		{
			"running capped model",
			[]board.Provider{{Model: "zai/glm-5.3", Cap: 600, InUse: []string{"T-569"}, LastStart: providersTime(22, 4, 5)}},
			"usage not read · in use by T-569 · cap 600 lines",
		},
		{
			"idle capped model",
			[]board.Provider{{Model: "zai/glm-5.3", Cap: 600, LastStart: providersTime(22, 4, 13), LastUsed: providersTime(22, 4, 18)}},
			"usage not read",
		},
		{
			"in use by one task",
			[]board.Provider{{Model: "zai/glm-5.3", InUse: []string{"T-572"}, LastStart: providersTime(22, 5, 20)}},
			"usage not read · in use by T-572",
		},
		{
			"in use by two tasks of one lane",
			[]board.Provider{
				{Model: "kenari/glm-5-3", Lane: "kenari", InUse: []string{"T-10"}, LastStart: providersTime(22, 5, 20)},
				{Model: "kenari/deepseek-v4-1-flash", Lane: "kenari", InUse: []string{"T-9"}, LastStart: providersTime(22, 4, 5)},
			},
			"usage not read · in use by T-9, T-10",
		},
		{
			"last used today",
			[]board.Provider{{Model: "kenari/deepseek-v4-1-flash", LastStart: providersTime(22, 5, 20), LastUsed: providersTime(22, 5, 30)}},
			"usage not read",
		},
		{
			"last used yesterday",
			[]board.Provider{{Model: "kenari/deepseek-v4-1-flash", LastStart: providersTime(21, 22, 30), LastUsed: providersTime(21, 23, 50)}},
			"usage not read",
		},
		{
			"never ended",
			[]board.Provider{{Model: "kenari/deepseek-v4-1-flash", LastStart: providersTime(22, 5, 20)}},
			"usage not read",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows := providerRows(tc.ps, nil, now)
			if len(rows) != 1 {
				t.Fatalf("the rows are %d, want one", len(rows))
			}
			if got := plainText(rows[0].state); got != tc.want {
				t.Errorf("state is %q, want %q", got, tc.want)
			}
		})
	}
}

// TestProviderNoQuotaTable: a lane whose models all have no quota table and
// no quota lines reads "no quota table"; a lane with a line shows its line; a
// lane with any unmarked model keeps "usage not read"; block and in-use text
// keep their places around it.
func TestProviderNoQuotaTable(t *testing.T) {
	now := wideNow()
	line := []quota.Line{{Lane: "qwencloud", Account: "a", Window: "5h", UsedPct: 27, HasUsedPct: true}}
	cases := []struct {
		name  string
		ps    []board.Provider
		usage []quota.Line
		want  string
	}{
		{
			"marked lane without lines",
			[]board.Provider{{Model: "qwencloud/m", Lane: "qwencloud", NoTable: true}},
			nil,
			"no quota table",
		},
		{
			"blocked and in use keep their places",
			[]board.Provider{{
				Model: "qwencloud/m", Lane: "qwencloud", NoTable: true,
				Blocked: true, Since: providersTime(22, 5, 17), Label: "1308",
				InUse: []string{"T-9"}, Cap: 600,
			}},
			nil,
			"blocked since 05:17 · 1308 · no quota table · in use by T-9 · cap 600 lines",
		},
		{
			"marked model whose lane has a line",
			[]board.Provider{{Model: "qwencloud/m", Lane: "qwencloud", NoTable: true}},
			line,
			"27% 5h",
		},
		{
			"unmarked lane",
			[]board.Provider{{Model: "qwencloud/m", Lane: "qwencloud"}},
			nil,
			"usage not read",
		},
		{
			"marked and unmarked model of one lane",
			[]board.Provider{
				{Model: "qwencloud/m", Lane: "qwencloud", NoTable: true},
				{Model: "qwencloud/n", Lane: "qwencloud"},
			},
			nil,
			"usage not read",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows := providerRows(tc.ps, tc.usage, now)
			if len(rows) != 1 {
				t.Fatalf("the rows are %d, want one", len(rows))
			}
			if got := plainText(rows[0].state); got != tc.want {
				t.Errorf("state is %q, want %q", got, tc.want)
			}
		})
	}
}

// TestProviderUsageText: a lane's usage in the forms anjir2 quota reads:
// whole percent rounded down, used/limit, and two blocked models with no
// label. A lane with two accounts is TestProviderAccountRows'.
func TestProviderUsageText(t *testing.T) {
	cases := []struct {
		name  string
		ps    []board.Provider
		usage []quota.Line
		want  string
	}{
		{"percent", []board.Provider{{Model: "kenari/glm-5-3", Lane: "kenari"}}, providersUsage(), "1% 1mo · 4% 1wk"},
		{"used of limit", []board.Provider{{Model: "zai/glm-5.3", Lane: "zai"}}, providersUsage(), "0/2000 5h · 10004/10000 1wk"},
		{"rounded down", []board.Provider{{Model: "opus", Lane: "claude"}}, []quota.Line{{Lane: "claude", Account: "a", Window: "5h", UsedPct: 99.9, HasUsedPct: true}}, "99% 5h"},
		{
			"two blocked models: the first block, no label",
			[]board.Provider{
				{Model: "kenari/glm-5-3", Lane: "kenari", Blocked: true, Since: providersTime(22, 5, 17), Label: "1308"},
				{Model: "kenari/deepseek-v4-1-flash", Lane: "kenari", Blocked: true, Since: providersTime(22, 4, 2), Label: "1309"},
			},
			providersUsage(),
			"blocked since 04:02 · 1% 1mo · 4% 1wk",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows := providerRows(tc.ps, tc.usage, wideNow())
			if len(rows) != 1 {
				t.Fatalf("the rows are %d, want one", len(rows))
			}
			if got := plainText(rows[0].state); got != tc.want {
				t.Errorf("state is %q, want %q", got, tc.want)
			}
		})
	}
}

// TestProviderAccountRows: a lane whose usage names two accounts gets one
// account row each, in quota order with its own windows, an unreadable one
// included, and the lane's own state keeps only its block and in-use text
// (BOARDCUT A); a lane of one account has no account rows.
func TestProviderAccountRows(t *testing.T) {
	sol := board.Provider{Model: "openai/gpt-6.1-sol", Lane: "chatgpt"}
	blocked := sol
	blocked.Blocked, blocked.Since, blocked.Label = true, providersTime(22, 4, 2), "1308"
	running := sol
	running.InUse, running.Cap = []string{"T-9"}, 600
	cases := []struct {
		name string
		p    board.Provider
		head string
	}{
		{"usage only", sol, ""},
		{"blocked", blocked, "blocked since 04:02 · 1308"},
		{"in use", running, "in use by T-9 · cap 600 lines"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows := providerRows([]board.Provider{tc.p}, providersUsage(), wideNow())
			if len(rows) != 1 {
				t.Fatalf("the rows are %d, want one", len(rows))
			}
			if got := plainText(rows[0].state); got != tc.head {
				t.Errorf("the lane state is %q, want %q", got, tc.head)
			}
			var got []string
			for _, a := range rows[0].accounts {
				got = append(got, a.name+": "+plainText(a.state))
			}
			if want := []string{"codex: 0% 5h · 100% 1wk", "pi: unreadable (HTTP 401)"}; !slices.Equal(got, want) {
				t.Errorf("the account rows are %q, want %q", got, want)
			}
		})
	}
	if rows := providerRows([]board.Provider{{Model: "kenari/glm-5-3", Lane: "kenari"}}, providersUsage(), wideNow()); len(rows) != 1 || rows[0].accounts != nil {
		t.Errorf("a one-account lane has account rows: %+v", rows)
	}
}

// TestProvidersBoxAccountsMatchMockup: the approved BOARDCUT mockup's
// Proposal A box, byte for byte, from the board of main 528780a: chatgpt with
// its two accounts on their own rows and kenari, every percent in one column
// three cells past the widest label, and the off row as before.
func TestProvidersBoxAccountsMatchMockup(t *testing.T) {
	now := providersIdleNow()
	s := board.Snapshot{
		Providers: []board.Provider{
			{Model: "openai/gpt-6.1-sol", Lane: "chatgpt", LastStart: now.Add(-time.Hour)},
			{Model: "kenari/deepseek-v4-1-flash", Lane: "kenari", LastStart: now.Add(-2 * time.Hour)},
		},
		Usage: []quota.Line{
			{Lane: "chatgpt", Account: "codex", Window: "5h", UsedPct: 27, HasUsedPct: true},
			{Lane: "chatgpt", Account: "codex", Window: "1wk", UsedPct: 9, HasUsedPct: true},
			{Lane: "chatgpt", Account: "pi:codex-login", Window: "5h", UsedPct: 27, HasUsedPct: true},
			{Lane: "chatgpt", Account: "pi:codex-login", Window: "1wk", UsedPct: 9, HasUsedPct: true},
			{Lane: "kenari", Account: "pi", Window: "1mo", UsedPct: 1.7, HasUsedPct: true},
			{Lane: "kenari", Account: "pi", Window: "1wk", UsedPct: 6.7, HasUsedPct: true},
		},
		OffHours: sideOffHours(),
	}
	want := []string{
		`╭─ providers · quota and errors ──────────────────────────╮`,
		`│ ✓ chatgpt                                               │`,
		`│     codex            27% 5h · 9% 1wk                    │`,
		`│     pi:codex-login   27% 5h · 9% 1wk                    │`,
		`│ ✓ kenari             1% 1mo · 6% 1wk                    │`,
		`│   zai/* off Mon-Fri 13:00-17:00 WIB (not_during)        │`,
		`╰─────────────────────────────────────────────────────────╯`,
	}
	if got := plainBox(providersBox(s, 59, true, true, now)); !slices.Equal(got, want) {
		t.Errorf("the box differs\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestProvidersFoldAndOrder: every model folds into the row of its quota lane,
// a capped or blocked model included, so "opus" reads "claude" (D-1219); a
// provider with no lane falls back to its model name; the rows go blocked
// first, then by newest start, then by name.
func TestProvidersFoldAndOrder(t *testing.T) {
	cases := []struct {
		name string
		ps   []board.Provider
		want []string
	}{
		{
			"a lane's models fold into one row",
			[]board.Provider{
				{Model: "kenari/glm-5-3", Lane: "kenari", LastStart: providersTime(22, 5, 20)},
				{Model: "kenari/deepseek-v4-1-flash", Lane: "kenari", LastStart: providersTime(22, 4, 5)},
			},
			[]string{"kenari"},
		},
		{
			"a model of the claude harness reads claude",
			[]board.Provider{{Model: "opus", Lane: "claude", LastStart: providersTime(22, 5, 20)}},
			[]string{"claude"},
		},
		{
			"no lane: the model's own name",
			[]board.Provider{{Model: "gpt-6.1-sol", LastStart: providersTime(22, 5, 20)}},
			[]string{"gpt-6.1-sol"},
		},
		{
			"a blocked lane comes first, and its models still fold",
			[]board.Provider{
				{Model: "kenari/glm-5-3", Lane: "kenari", LastStart: providersTime(22, 5, 20)},
				{Model: "zai/glm-5.3", Lane: "zai", Blocked: true, Since: providersTime(22, 5, 17)},
				{Model: "zai/glm-5.3-flash", Lane: "zai", LastStart: providersTime(22, 5, 30)},
				{Model: "kenari/deepseek-v4-1-flash", Lane: "kenari", LastStart: providersTime(22, 4, 5)},
			},
			[]string{"zai", "kenari"},
		},
		{
			"a newer start comes first",
			[]board.Provider{
				{Model: "zai/glm-5.3", Lane: "zai", Cap: 600, LastStart: providersTime(22, 4, 5)},
				{Model: "kenari/deepseek-v4-1-flash", Lane: "kenari", LastStart: providersTime(22, 4, 12)},
			},
			[]string{"kenari", "zai"},
		},
		{
			"an equal start goes by name",
			[]board.Provider{
				{Model: "zai/glm-5.3", Lane: "zai", Cap: 600, LastStart: providersTime(22, 4, 5)},
				{Model: "openai/gpt-6.1-sol", Lane: "chatgpt", Cap: 600, LastStart: providersTime(22, 4, 5)},
				{Model: "kenari/deepseek-v4-1-flash", Lane: "kenari", LastStart: providersTime(22, 4, 5)},
			},
			[]string{"chatgpt", "kenari", "zai"},
		},
		{
			"a capped model folds into its lane",
			[]board.Provider{
				{Model: "kenari/glm-5-3", Lane: "kenari", LastStart: providersTime(22, 4, 5)},
				{Model: "kenari/deepseek-v4-1-flash", Lane: "kenari", Cap: 600, LastStart: providersTime(22, 5, 20)},
			},
			[]string{"kenari"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows := providerRows(tc.ps, nil, wideNow())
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

// oneAccount is s without the chatgpt lane's second account, so every lane
// reads one account and the box keeps its one-row-per-lane form.
func oneAccount(s board.Snapshot) board.Snapshot {
	s.Usage = slices.DeleteFunc(slices.Clone(s.Usage), func(l quota.Line) bool { return l.Lane == "chatgpt" && l.Account == "pi" })
	return s
}

// TestProvidersAlignOrWrap: with one account per lane, a box wide enough for
// every row aligns its states in one column, Busy's 42-cell box moves a row's
// state under four dim blanks, and a continuation too long for its own row is
// cut with "…".
func TestProvidersAlignOrWrap(t *testing.T) {
	wide := plainBox(providersBox(oneAccount(providersIdleSnap()), 100, true, true, providersIdleNow()))
	if len(wide) != 5 {
		t.Fatalf("the 100-cell Idle box has %d rows, want 5:\n%s", len(wide), strings.Join(wide, "\n"))
	}
	// The state column of the aligned form: the glyph, its blank, the longest
	// lane name ("chatgpt", 7 cells) and the blank after it.
	for i, want := range []string{
		"│ ✗ chatgpt blocked since 11-21 21:22",
		"│ ✓ zai     0/2000 5h",
		"│ ✓ kenari  1% 1mo",
	} {
		if row := wide[i+1]; !strings.HasPrefix(row, want) {
			t.Errorf("row %d is %q, want the aligned prefix %q", i+1, row, want)
		}
	}

	busy := providersBox(oneAccount(providersBusySnap()), 42, false, true, busyNow())
	lines := plainBox(busy)
	if len(lines) != 8 {
		t.Fatalf("the Busy box has %d rows, want 8", len(lines))
	}
	if lines[1] != "│ ✗ chatgpt                              │" {
		t.Errorf("Busy's first model row is %q, want the glyph and the name alone", lines[1])
	}
	if want := "│     blocked since 11-21 21:22 · 0% 5h… │"; lines[2] != want {
		t.Errorf("Busy's continuation is %q, want %q", lines[2], want)
	}
	if cont := busy[2].parts; len(cont) < 2 || cont[1] != (part{"    ", dim}) {
		t.Errorf("the continuation opens with %q, want four dim blanks", cont)
	}

	cut := plainBox(providersBox(oneAccount(providersBusySnap()), 30, false, true, busyNow()))
	if want := "│     blocked since 11-21 2… │"; cut[2] != want {
		t.Errorf("the 30-cell continuation is %q, want %q", cut[2], want)
	}
}

// TestProvidersBoxNilWhenEmpty: a box with no model row and no off row is nil,
// a width under four cells draws no box in either form, and off hours alone
// name one row in the wide form and none in the narrow one.
func TestProvidersBoxNilWhenEmpty(t *testing.T) {
	off := board.Snapshot{OffHours: []board.OffHours{{Model: "zai/glm-5.3", Windows: []string{"Mon-Fri 13:00-17:00"}}}}
	cases := []struct {
		name  string
		snap  board.Snapshot
		width int
	}{
		{"no model", board.Snapshot{}, 54},
		{"width 0", providersMainSnap(), 0},
		{"width 2", providersMainSnap(), 2},
		{"width 3", providersMainSnap(), 3},
	}
	for _, tc := range cases {
		for _, wide := range []bool{false, true} {
			if rows := providersBox(tc.snap, tc.width, true, wide, wideNow()); rows != nil {
				t.Errorf("%s: the box has %d rows with wide %v, want none", tc.name, len(rows), wide)
			}
		}
	}
	if rows := providersBox(off, 54, true, false, wideNow()); rows != nil {
		t.Errorf("off hours alone: the narrow box has %d rows, want none", len(rows))
	}
	rows := providersBox(off, 54, true, true, wideNow())
	if len(rows) != 3 {
		t.Fatalf("off hours alone: the wide box has %d rows, want two borders and the off row", len(rows))
	}
	if got, want := plainBox(rows)[1], `│   zai/glm-5.3 off Mon-Fri 13:00-17:00 (not_during) │`; got != want {
		t.Errorf("the off row is %q, want %q", got, want)
	}
}

// offBoxContent is the content of a providers box, border and padding taken off.
// It is nil when the box draws nothing.
func offBoxContent(t *testing.T, s board.Snapshot, width int, wide bool, now time.Time) []string {
	t.Helper()
	rows := providersBox(s, width, false, wide, now)
	if rows == nil {
		return nil
	}
	lines := plainBox(rows)
	out := make([]string, 0, len(lines))
	for _, line := range lines[1 : len(lines)-1] {
		line = strings.TrimSuffix(strings.TrimPrefix(line, "│ "), " │")
		out = append(out, strings.TrimRight(line, " "))
	}
	return out
}

// TestOffRows: the not_during rows of the wide box. Two models of one provider
// with the same window list fold into "<provider>/*", a group of one keeps its
// model, windows are joined by ", ", an offset field becomes the clock's zone
// name when the name holds a letter, a row too wide for the box is left out
// whole, and the rows come by name.
func TestOffRows(t *testing.T) {
	win := []string{"Mon-Fri 13:00-17:00 +07:00"}
	off := func(entries ...board.OffHours) board.Snapshot {
		return board.Snapshot{OffHours: entries}
	}
	utcPlus7 := time.Date(2026, 11, 22, 5, 41, 0, 0, time.FixedZone("UTC+7", 7*3600))
	plus7 := time.Date(2026, 11, 22, 5, 41, 0, 0, time.FixedZone("+07", 7*3600))
	cases := []struct {
		name  string
		snap  board.Snapshot
		width int
		now   time.Time
		want  []string
	}{
		{
			"two models of one provider with equal windows fold",
			off(
				board.OffHours{Model: "zai/glm-5.3", Windows: win},
				board.OffHours{Model: "zai/glm-5.3-flash", Windows: win},
			),
			54, wideNow(),
			[]string{"  zai/* off Mon-Fri 13:00-17:00 WIB (not_during)"},
		},
		{
			"one model keeps its own name",
			off(board.OffHours{Model: "zai/glm-5.3", Windows: win}),
			60, wideNow(),
			[]string{"  zai/glm-5.3 off Mon-Fri 13:00-17:00 WIB (not_during)"},
		},
		{
			"one provider with two window lists gives two rows",
			off(
				board.OffHours{Model: "zai/glm-5.3", Windows: win},
				board.OffHours{Model: "zai/glm-5.3-flash", Windows: []string{"Sat 09:00-10:00 +07:00"}},
			),
			60, wideNow(),
			[]string{
				"  zai/glm-5.3 off Mon-Fri 13:00-17:00 WIB (not_during)",
				"  zai/glm-5.3-flash off Sat 09:00-10:00 WIB (not_during)",
			},
		},
		{
			"two windows are joined by a comma",
			off(board.OffHours{Model: "zai/glm-5.3", Windows: []string{"Mon-Fri 13:00-17:00 +07:00", "Sat 09:00-10:00 +07:00"}}),
			80, wideNow(),
			[]string{"  zai/glm-5.3 off Mon-Fri 13:00-17:00 WIB, Sat 09:00-10:00 WIB (not_during)"},
		},
		{
			"a zone name with a letter replaces the offset",
			off(board.OffHours{Model: "zai/glm-5.3", Windows: win}),
			60, utcPlus7,
			[]string{"  zai/glm-5.3 off Mon-Fri 13:00-17:00 UTC+7 (not_during)"},
		},
		{
			"a zone name with no letter keeps the offset",
			off(board.OffHours{Model: "zai/glm-5.3", Windows: win}),
			62, plus7,
			[]string{"  zai/glm-5.3 off Mon-Fri 13:00-17:00 +07:00 (not_during)"},
		},
		{
			"another offset stays as written",
			off(board.OffHours{Model: "zai/glm-5.3", Windows: []string{"Mon-Fri 13:00-17:00 +09:00"}}),
			62, wideNow(),
			[]string{"  zai/glm-5.3 off Mon-Fri 13:00-17:00 +09:00 (not_during)"},
		},
		{
			"a trailing blank does not hide the last field",
			off(board.OffHours{Model: "zai/glm-5.3", Windows: []string{"Mon-Fri 13:00-17:00 +07:00 "}}),
			62, wideNow(),
			[]string{"  zai/glm-5.3 off Mon-Fri 13:00-17:00 WIB  (not_during)"},
		},
		{
			"doubled blanks keep the text around the offset",
			off(board.OffHours{Model: "zai/glm-5.3", Windows: []string{"Mon-Fri  13:00-17:00  +07:00"}}),
			62, wideNow(),
			[]string{"  zai/glm-5.3 off Mon-Fri  13:00-17:00  WIB (not_during)"},
		},
		{
			"a row wider than the box is left out, a shorter one stays",
			off(
				board.OffHours{Model: "zai/glm-5.3", Windows: win},
				board.OffHours{Model: "zai/x", Windows: []string{"Sat"}},
			),
			40, wideNow(),
			[]string{"  zai/x off Sat (not_during)"},
		},
		{
			"a model with no slash is its own group",
			off(
				board.OffHours{Model: "gpt-6.1-sol", Windows: win},
				board.OffHours{Model: "deepseek", Windows: win},
			),
			60, wideNow(),
			[]string{
				"  deepseek off Mon-Fri 13:00-17:00 WIB (not_during)",
				"  gpt-6.1-sol off Mon-Fri 13:00-17:00 WIB (not_during)",
			},
		},
		{
			"the rows come by name",
			off(
				board.OffHours{Model: "zai/glm-5.3", Windows: win},
				board.OffHours{Model: "kenari/glm-5-3", Windows: win},
				board.OffHours{Model: "kenari/deepseek-v4-1-flash", Windows: win},
			),
			60, wideNow(),
			[]string{
				"  kenari/* off Mon-Fri 13:00-17:00 WIB (not_during)",
				"  zai/glm-5.3 off Mon-Fri 13:00-17:00 WIB (not_during)",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := offBoxContent(t, tc.snap, tc.width, true, tc.now)
			if !slices.Equal(got, tc.want) {
				t.Errorf("off rows are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}

	// The narrow form draws no off row at all.
	narrow := off(board.OffHours{Model: "zai/glm-5.3", Windows: win})
	if rows := providersBox(narrow, 54, false, false, wideNow()); rows != nil {
		t.Errorf("the narrow box has %d rows, want none", len(rows))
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
			rows := providersBox(tc.snap, width, true, true, tc.now)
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
// the state words carry the frame's styles (the usage plain, an unreadable
// account yellow), and no row's text depends on them.
func TestProvidersBoxColor(t *testing.T) {
	main := providersBox(providersMainSnap(), 54, true, true, wideNow())
	busy := providersBox(providersBusySnap(), 42, false, true, busyNow())
	offBox := providersBox(sidesMainSnap(), 54, true, true, wideNow())
	// The Idle box at 100 cells keeps chatgpt's unreadable account in view.
	wideIdle := providersBox(providersIdleSnap(), 100, true, true, providersIdleNow())
	if got := plainBox(main); !slices.Equal(got, mainProvidersGolden) {
		t.Errorf("the plain Main box differs from the golden:\n%s", strings.Join(got, "\n"))
	}
	if got := plainBox(busy); !slices.Equal(got, busyProvidersGolden) {
		t.Errorf("the plain Busy box differs from the golden:\n%s", strings.Join(got, "\n"))
	}
	if got := plainBox(offBox); !slices.Equal(got, mainProvidersOffGolden) {
		t.Errorf("the plain Main box with off hours differs from the golden:\n%s", strings.Join(got, "\n"))
	}

	for _, rows := range [][]row{main, busy, offBox} {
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
	wantProviderPart(t, main, "1% 1mo", "")
	wantProviderPart(t, main, " · 4% 1wk", "")
	wantProviderPart(t, main, " · in use by T-572", dim)
	wantProviderPart(t, wideIdle, "unreadable (HTTP 401)", yellow)
	wantProviderPart(t, busy, "    ", dim)
	wantProviderPart(t, offBox, "  zai/* off Mon-Fri 13:00-17:00 WIB (not_during)", dim)

	for _, name := range []string{"chatgpt", "zai", "kenari"} {
		p, ok := providerName(main, name)
		if !ok {
			t.Fatalf("no part holds the name %q", name)
		}
		if p.sgr != "" {
			t.Errorf("the name %q has style %q, want none", name, p.sgr)
		}
	}
}

// TestProvidersBoxSubscriptionsMatchMockup: one openai account is the lane row
// alone; named subscriptions A and B are a row each; an account that could not
// be read keeps its row with its reason.
func TestProvidersBoxSubscriptionsMatchMockup(t *testing.T) {
	now := providersIdleNow()
	providers := []board.Provider{
		{Model: "openai/gpt-6.1-sol", Lane: "openai", LastStart: now.Add(-time.Hour)},
		{Model: "kenari/deepseek-v4-1-flash", Lane: "kenari", LastStart: now.Add(-2 * time.Hour)},
	}
	kenari := []quota.Line{
		{Lane: "kenari", Account: "pi", Window: "1mo", UsedPct: 1, HasUsedPct: true},
		{Lane: "kenari", Account: "pi", Window: "1wk", UsedPct: 7, HasUsedPct: true},
	}
	cases := []struct {
		name  string
		usage []quota.Line
		want  []string
	}{
		{"one account", []quota.Line{
			{Lane: "openai", Account: "codex", Window: "5h", UsedPct: 54, HasUsedPct: true},
			{Lane: "openai", Account: "codex", Window: "1wk", UsedPct: 18, HasUsedPct: true},
		}, []string{
			`╭─ providers · quota and errors ──────────────────────────╮`,
			`│ ✓ openai 54% 5h · 18% 1wk                               │`,
			`│ ✓ kenari 1% 1mo · 7% 1wk                                │`,
			`╰─────────────────────────────────────────────────────────╯`,
		}},
		{"subscriptions A and B", []quota.Line{
			{Lane: "openai", Account: "A", Window: "5h", UsedPct: 54, HasUsedPct: true},
			{Lane: "openai", Account: "A", Window: "1wk", UsedPct: 18, HasUsedPct: true},
			{Lane: "openai", Account: "B", Window: "5h", UsedPct: 3, HasUsedPct: true},
			{Lane: "openai", Account: "B", Window: "1wk", UsedPct: 2, HasUsedPct: true},
		}, []string{
			`╭─ providers · quota and errors ──────────────────────────╮`,
			`│ ✓ openai                                                │`,
			`│     A      54% 5h · 18% 1wk                             │`,
			`│     B       3% 5h ·  2% 1wk                             │`,
			`│ ✓ kenari   1% 1mo · 7% 1wk                              │`,
			`╰─────────────────────────────────────────────────────────╯`,
		}},
		{"B unreadable", []quota.Line{
			{Lane: "openai", Account: "A", Window: "5h", UsedPct: 54, HasUsedPct: true},
			{Lane: "openai", Account: "A", Window: "1wk", UsedPct: 18, HasUsedPct: true},
			{Lane: "openai", Account: "B", Window: "5h", State: "unknown", Reason: "login-expired"},
		}, []string{
			`╭─ providers · quota and errors ──────────────────────────╮`,
			`│ ✓ openai                                                │`,
			`│     A      54% 5h · 18% 1wk                             │`,
			`│     B      unreadable (login-expired)                   │`,
			`│ ✓ kenari   1% 1mo · 7% 1wk                              │`,
			`╰─────────────────────────────────────────────────────────╯`,
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := board.Snapshot{Providers: providers, Usage: append(slices.Clone(c.usage), kenari...)}
			if got := plainBox(providersBox(s, 59, true, true, now)); !slices.Equal(got, c.want) {
				t.Errorf("the box differs\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}
