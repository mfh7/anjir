# R3.1 office page: three visual directions (Hallmark)

Three self-contained mockups of the same anjir office page, for the user to pick one (choice 8a). The design skill is
[Hallmark](https://github.com/Nutlope/hallmark) v2.0.0 (`skills/hallmark`). `docs/design/frontend-design-SKILL.md` is
secondary guidance.

| File | Hallmark theme | Macrostructure | Default scheme |
| --- | --- | --- | --- |
| `r3-1-direction-a.html` | Furrow | 19 Map / Diagram (the floor as a plan) | light, dark from the system |
| `r3-1-direction-b.html` | Cobalt | 13 Index-First (the floor as a ruled index) | light, dark from the system |
| `r3-1-direction-c.html` | Console | 01 Bento Grid (one surface cut into panels) | light (paper colourway), dark (graphite) from the system |

## How Hallmark was run

- **Verb:** the default build verb (`/hallmark <prompt>`). This is not `redesign` or `audit`; the mockup in
  `r3-1-mockup.html` is the content source, not a page to polish.
- **Scope:** app screen (`references/flow.md` § App screens): a screen someone works in. Stamp `shape: app screen`,
  sloplint `--scope app`, genre modern-minimal.
- **Theme deal:** `theme.mjs deal --genre modern-minimal`, seed `anjir-office-dashboard-showing-74cb·6ac8b720·2026-11-03·r0`.
  It dealt Furrow, Cobalt and Console. One direction is built on each dealt theme. A theme supplies palette, surfaces,
  radius and display face, never layout (app-screen rule).
- **Macrostructure:** app screens normally drop the shape catalogue. The brief asks for three different structures, so
  each direction names the shape it was designed as, read for an app screen (see each section).
- **Binding choices kept in all three (r3-1 choices 3 to 8a):**
  - a summary strip of project cards that scroll to their room;
  - a Floor with each project as a collapsible room and each session as a desk card, with seated desks marked by
    seat name;
  - a right rail with Needs you, Unanswered (one-line bodies that expand on click) and Competence;
  - recent runs as a table with result chips;
  - filter toggles for dead sessions and old messages over 7 d, with hidden counts that stay visible;
  - a compact disconnected banner;
  - light and dark palettes as CSS tokens that follow the system setting, plus a switch;
  - no horizontal scroll from 360 px (the rail moves above the floor and table rows restack below 40rem);
  - IBM Plex Sans for reading and IBM Plex Mono for ledger values.

  Each theme's own display face is used only for heads. Fonts load from Google Fonts in the mockups only; the build
  self-hosts them (choice 8a).
- **States:** every data region has full, loading (skeleton), empty (the agent-orchestrator room) and error (runs and
  competence panels) states. The footer's *Preview a state* control switches between Live, Loading, Panel error and
  Disconnected.
- **Stack in the mockups:** Tailwind via `cdn.tailwindcss.com/3.4.17`, with the theme mapped onto shadcn/ui token
  names (`background`, `card`, `muted`, `foreground`, `muted-foreground`, `border`, `primary`, `destructive`). Spacing,
  colour and type utilities resolve to Hallmark tokens only. The build uses Tailwind v4 and real shadcn/ui components
  (choice 8a).
- **The slop test:**
  - `sloplint.mjs --genre modern-minimal --scope app --render`, with the static tier and the render tier (5
    screenshots per page at 1280, 1440, 1920 and 375);
  - a 360 px overflow check in both schemes;
  - the judged gates (`gates.md` § 5);
  - a finish review in fresh context (`gates.md` § 6), one round.

  The CDN host is blocked in this sandbox, so the render tier ran on a copy of each page whose Tailwind CSS was built
  locally with `tailwindcss@3.4.17` from the same config. Its generated CSS was linted too.

---

## Direction A: Furrow, Map / Diagram

**Plan**

1. The floor is a surveyor's plan on manila notebook paper. Each project is a room walled in ink, desks stand inside,
   and the one seated desk carries a tangerine seat plate.
2. What needs you is a waterproof notebook card pinned beside the plan, holding the 39 d wait. It and the white sheet
   of runs are the only lifted surfaces.
3. Tangerine is only ever a fill with ink on it (seat, pending verdict, stale message, pressed toggle). Green marks
   what is in date (live, exit 0, proven). Dark mode is the same plan drawn at night.

**Slop test: PASS**

- **Floor gates:** 0 FAIL. Stamp, tokens only, `overflow-x: clip`, focus-visible on every control, reduced-motion
  fallback, no eyebrow, no tracked caps, no dot-joined meta, no em dashes, no card inside a card (rooms are walls, not
  surfaces).
- **Reflex gates:** 0 open, 0 waived. Fixed during the sweep: 72 (the 39 d cell's padding).
- **Dismissed on record:**
  - F4: the filter toggles are not two primaries.
  - 41: `.bg-card` inherits ink.
- **Answered:** F7 (two lifted surfaces, as the theme prescribes), F19 (fonts per choice 8).
- **Judged:** 4, 11, 16, 47c, 54, 63, 64, 66, 69 and 70 pass. 84 does not apply: the page being designed does not
  exist yet.
- **360 px:** no overflow, light and dark.
- **Finish review: fix**, 4 findings.
  - Resolved: strip names broke at the hyphen (the hash moved under the name); dead strip slot (auto-fit).
  - Partial: empty collapsed rooms (rooms open by default, but they still share a row height).
  - Answered: two container recipes (by the theme).

**shadcn/ui components:** Card (project cards, the Needs you card), Collapsible (rooms, message bodies), Toggle
(filters, scheme), Button, Badge (live, seat, verdict, result chips), Table, Progress (competence), Alert
(disconnected), Skeleton, ToggleGroup (state preview), Separator (ruled lists).

---

## Direction B: Cobalt, Index-First

**Plan**

1. The floor is a ruled index: one line per project with its live count set large on a dotted leader. A line opens
   onto cut-corner desk cards, and the seated desk sits on the cobalt wash.
2. Needs you is the page's one graphite panel at the top of the rail, written like a ledger entry (from, to, project,
   waiting 39 d). Below it, unanswered messages and competence are ruled lists, with competence as a ten-cell meter.
3. Controls are keycaps on a sunken tray. Status is coloured text, never a filled chip. Runs end the page as a
   full-width ruled table, newest row highlighted. Cobalt stays under 5% of the screen.

**Slop test: PASS**

- **Floor gates:** 0 FAIL.
  - Fixed during the sweep: 24a (a raw 2px gap moved to `--space-3xs`).
  - Fixed after review: 64 (mono labels on the graphite panel moved to Plex Sans).
- **Reflex gates:** 0 open, 0 waived.
- **Dismissed on record:** F4 (the toggles share one tray).
- **Answered:** F19 (fonts).
- **Judged:** 4 (rooms are index lines, desks the only cards), 11, 16, 47c, 54, 63, 66, 69 and 70 pass. 82 passes: ten
  cells, not a counting wall.
- **360 px:** no overflow, light and dark.
- **Finish review: fix**, 6 findings.
  - Resolved: 64 mono labels; 75 small status text (raised to `--text-sm`); jargon copy; model ids now get the full
    card width on phones.
  - Partial: an empty band under the index at 1440 (two more rooms open by default, so the band is shorter); at 375
    the scheme key still drops to its own row.
  - Unresolved: the cut corners need `corner-shape` (recent Chromium). Other browsers fall back to the plain radius.

**shadcn/ui components:** Card (project cards, desks, Needs you), Accordion / Collapsible (index lines, message
bodies), Toggle and ToggleGroup (filter tray, state preview), Button (keycaps), Table, Progress (as a cell meter),
Alert (disconnected), Skeleton, Separator. Status is plain text, so this direction uses no Badge.

---

## Direction C: Console, Bento Grid

**Plan**

1. The whole page is one instrument surface cut by 1px seams into a bento: the top bar, a strip of project cells, a
   floor of room cells sized by how many desks they hold, the runs panel, and a rail that runs the full height.
2. The signature is the wait on your verdict: 39 days in Plex Mono at display size, in amber, at the head of the rail.
3. Amber always means something waiting on you (the verdict, the pending project, a stale message, a pressed toggle).
   Cool blue always means a value the ledger measured (session ids, run ids, event number, ages). Green and red are
   for results only. Dark is the graphite colourway; light is the paper colourway.

**Slop test: PASS**

- **Floor gates:** 0 FAIL.
- **Reflex gates:** 0 open, 0 waived.
  - Fixed during the sweep: 72 (a crowded room box).
  - Fixed after review: 3 (the seated desk's side stripe was dropped).
- **Dismissed on record:**
  - F4: filter toggles.
  - 41 (three findings): `.col` and `.bg-card` are seam and surface layers whose text inherits ink.
- **Answered:** F19 (fonts).
- **Judged:** 4 (rooms are cells of one surface, desks the only tiles), 11, 16, 29 (no glow), 46b (the figure carries
  its unit and its line), 47c, 54, 63, 66, 69 and 70 pass.
- **360 px:** no overflow, light and dark. A grid that sized itself to the nowrap message lines was fixed with a
  `minmax(0, 1fr)` track.
- **Finish review: fix**, 5 findings.
  - Resolved: the strip name broke at the hyphen; an empty floor cell (the 5 more row now runs full width, and the
    seams are drawn per cell so a wrap leaves no grey block); the seated-desk stripe; on phones, model ids get the
    full width and the red fill stays off the refused card.
  - No change: the accent budget is within limits.
  - Remaining note: at 1280 the five project cells wrap 4 + 1. F20 is not checked for app screens, and the fifth cell
    is the "5 more" roll-up.

**shadcn/ui components:** Card (one surface cut into panels; project cells, room cells, desks), Collapsible (rooms,
message bodies), Toggle (filters, scheme), Button, Badge (live, verdict, stale, result, proven), Table, Progress
(competence), Alert (disconnected), Skeleton, ToggleGroup (state preview), Separator (seams, the unanswered trail).

---

## For the pick

All three hold the same data and the same controls; they differ in what the eye lands on first.

- **A** lands on the plan: where agents sit.
- **B** lands on the index of projects with their counts.
- **C** lands on the 39 days that need you.

Whichever is picked, the build fixes the open points above (A: room sizing; B: the `corner-shape` fallback and the
phone toolbar).
