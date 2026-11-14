# Design: anjir office (read-only web page)

The locked visual direction for the anjir web page (`ui/`), from R3.1 on. Hallmark reads this file first and every page
shares it; Anti Slop reads it as the direction (R-37). Change it on purpose; the file is the rule. The reference mockup
is `docs/design/r3-1-final.html`, but this file is complete on its own: a builder can implement the page from it.

## System

- Genre: modern-minimal. Shape: app screen (a screen someone works in; no hero, no marketing sections).
- Theme: Console (Hallmark, dealt 3/3, seed `anjir-office-dashboard-showing-74cb·6ac8b720·2026-11-03·r0`), with the
  faces replaced by IBM Plex per r3-1 choice 8. Axes: dark/grotesk-sans/chromatic-amber. Posture: restrained.
- Design Read: a read-only operations console for the one operator who runs anjir's agent sessions, in the Console
  instrument language. Dial: ENERGY 2 / RHYTHM 2 / MOTION 1.
- Signature: the wait on your verdict, read out at display size in Plex Mono at the head of the rail ("39 days").
  It is amber only while something waits; with nothing pending it reads "0 waiting" in neutral ink.
- Two meanings, never swapped: **amber is what waits on a person** (the pending verdict, the project that asked for
  it, a stale message, a pressed filter, the focus ring); **cool blue is what the ledger measured** (session ids, run
  ids, the event number). Green and red are for results only. Ages and times are plain muted text; competence status
  is a word in ink, green only for `proven`, because the page shows the ledger's status and no score (R3.1).

## Tokens

Names follow shadcn/ui; Console roles are in the comments. Light is the paper colourway, dark is graphite. The
default is the system setting; the user can pin Light or Dark (stored locally, never with the token).

| Token | Role | Light | Dark |
| --- | --- | --- | --- |
| `--background` | page ground (paper) | `oklch(96.5% 0.006 85)` #F5F3EF | `oklch(17% 0.008 250)` #0D1013 |
| `--card`, `--popover` | panel (paper-2) | `oklch(98.6% 0.005 85)` #FCFAF7 | `oklch(21% 0.009 250)` #15191C |
| `--secondary`, `--muted`, `--accent` | deepest step: desks, hover, skeleton, input ground | `oklch(93.5% 0.008 85)` #ECE9E4 | `oklch(13.5% 0.007 250)` #06080B |
| `--foreground` (and every `*-foreground` that is not listed) | ink | `oklch(19% 0.010 60)` #17130F | `oklch(95% 0.005 250)` #ECEFF2 |
| `--foreground-2` | second ink: message bodies, the reading's unit | `oklch(30% 0.010 60)` #322D29 | `oklch(83% 0.008 250)` #C3C8CC |
| `--muted-foreground` | labels, meta, ages | `oklch(45% 0.012 60)` #5A544F | `oklch(71% 0.010 250)` #9DA2A8 |
| `--border` | the 1px seams (structural) | `oklch(87% 0.008 80)` #D7D4CE | `oklch(31% 0.010 250)` #2D3135 |
| `--border-strong` | trail spine, dashed archive notes | `oklch(72% 0.010 80)` #A8A49E | `oklch(42% 0.012 250)` #484E54 |
| `--input` | every control edge (≥3:1 on every ground) | `oklch(55% 0.012 80)` #75716A | `oklch(60% 0.012 250)` #7B8187 |
| `--ring` | focus ring | `oklch(50% 0.14 70)` #945000 | `oklch(82% 0.15 80)` #F7B83D |
| `--primary` / `--primary-foreground` | amber fill (pressed filter, skip control) / its ink | #F0B135 / #1C0E00 | #F7B83D / #1C0E00 |
| `--warning` | amber text: the reading when something waits | `oklch(54% 0.14 70)` #A15C00 | `oklch(82% 0.15 80)` #F7B83D |
| `--warning-soft` | amber tint: pending chip, the waiting project cell, stale message chip | #F7E6C3 | #38280A |
| `--info` / `--info-soft` | cool: measured ids / seated desk | #0365AF / #D8EBFB | #6EBCFC / #142E43 |
| `--success` / `--success-soft` | ok results: live, exit 0, proven, gate pass | #0F6A31 / #D8EFDC | #61CB7C / #162519 |
| `--destructive` / `--destructive-soft` | failures: refused, panel errors, disconnected banner | #B02A2D / #FFE0DC | #F66D67 / #2F1A18 |

The round-3 rendered walk (`r3-1-final-evidence/round3-checks.js`, real fonts, ten states including every mockup
weighting, both schemes) found the same lowest pairs: 4.94 light, 5.44 dark. Hex values are what Chromium renders for the OKLCH source (canvas readback); a hand conversion lands one unit off on
`--info` and `--destructive-soft` light. Measured pairs (Anti Slop `contrast-check.py`, script
`docs/design/r3-1-final-evidence/contrast.py`, and a rendered walk of every text node, `render-check.js`): every text
pair ≥4.94:1 rendered in both schemes (lowest: the id on the seated desk, light); every control edge ≥3.61:1; the
focus ring ≥4.94:1 on every ground it meets. The seams (1.42 / 1.35) are structure, never a control boundary.

## Type

- Faces: IBM Plex Sans 400/500/600 for everything a person reads; IBM Plex Mono 400/500 only for what the ledger
  wrote (ids, hashes, model names, counts in the strip, the reading). Never mono on a label, head or button,
  and never on page copy that only names things: URL parameter names, file names and what the reader typed are Sans.
  The build self-hosts both from `@fontsource/ibm-plex-sans` and `@fontsource/ibm-plex-mono` 5.3.0: five latin normal
  faces (Sans 400/500/600, Mono 400/500) declared in `ui/src/fonts.css`, emitted as five `.woff2` files under
  `/ui/assets/`, none inlined (`assetsInlineLimit: 0`), served as `font/woff2` and allowed by `font-src 'self'`.
  The mockup loaded Google Fonts; the build reaches no third-party host and emits no `.woff`, `.map` or `data:` font.
- Scale, ratio 1.2, fixed (no fluid heads): `xs` 12px, `sm` 14px, `base` 16px, `lg` 19.2px, `xl` 23px. The reading is
  48px below 72rem and 72px from 72rem, mono 400, tracking −0.04em, line-height 1; its unit is Sans at `xl`.
- Heads: Sans 600, one colour (foreground), sentence case, no tracking. h1 `xl`, h2 `lg`. No eyebrows, no tracked
  capitals, no small caps.
- Numbers: `tabular-nums`; every mono figure and id also carries `slashed-zero` (ids, hashes, strip figures, the
  reading, model names). The mockup's Google-served Plex drew its dotted zero with or without the feature (measured
  as pixels, round 3); the build keeps the `slashed-zero` feature on every mono figure, and QA measures the zero in
  run ids in the committed build. Body 16px/1.5; data 14px.

## Spacing, radius, surfaces

- Spacing steps 4/8/12/16/24/40/64 px (Tailwind 1, 2, 3, 4, 6, 10, 16). Panel padding 12×16 heads, 16 bodies.
- Container 1440px centred; gutter 16px (<40rem), 24px (40 to 72rem), 40px (≥72rem). Rail 25rem from 72rem.
- Radius: 10px the surface, 6px controls and desks, 5px the inner corners of a segmented control, 4px chips, 3px
  the toggle check box. Nothing is a pill.
- **One surface.** The page is one `--card` surface with a 1px `--border` edge, cut into panels by 1px seams
  (`gap: 1px` over a `--border` background). Panels never float, never cast a shadow, never nest a card in a card.
  Inside a panel the only tiles are desks (`--secondary`). No gradient, glow, glass, texture or background grid.
- The top panel (mockup lines 389-405; R3.1 Task 12 fix 3, D1) is one flex row that wraps: `h1` "anjir office",
  the live line beside it, then the scheme segment and both age toggles at the right (`margin-left: auto`), and
  the second line "Hidden by the 7-day cutoff: N dead sessions, M unanswered messages." across the full width.
  The scheme segment is no longer in the footer, and neither age toggle is in a region any more.
- Layout, by width:
  - below 40rem: one column; order: top panel, Needs you, Unanswered, project strip, Floor, Recent seat runs,
    Competence. Tables restack into labelled two-column records. The strip shows as many cells as fit its width.
  - 40 to 72rem: one column, same order; rooms tile in two or more tracks; a room with three desks or more spans two.
  - from 72rem: two columns. **Left rail** (25rem): Needs you, Unanswered. **Right**: strip, Floor, runs,
    Competence.
  - Source order is visual order, at every width and in every data and connection state (owner decisions,
    2026-11-04): the rail is one block first in the source, then the main column. No CSS reordering. Tab therefore
    runs top panel, rail top to bottom, main column top to bottom, footer, whether or not a region shows a Retry.
  - Competence is the last panel of the main column, after Recent seat runs (owner decision 2026-11-04, round 3).
    It left the rail because ten ledger rows made the rail taller than the main column, which stretched the runs
    panel into an empty card (third audit, finding 4), and because below 72rem it pushed the project strip far down
    a phone (advisory 8). The strip now starts right after Unanswered on every width.
  - The rail is shorter than the main column from 72rem. It sticks to the top of the window while the main column
    scrolls (`position: sticky` on `.rail-in`), so the wait on your verdict stays on screen; the space under it is
    the surface's own card ground, ending in a 1px seam under the rail panels (no grey filler block: R3.1 Task 12
    fix 3, D9). It sticks only when it fits the window: the page measures the rail
    and the viewport after render and sets `data-fits`, so no part of it is ever out of reach. This needs the
    surface to clip with `overflow: clip`, not `hidden`, which would make it a scroll container and stop the stick.
  - Only the last panel of the main column grows to fill the row (`.maincol > :last-child { flex: 1 }`), which
    matters only in sparse states where the rail is the taller column.
- The strip is one row of seam-cut cells (mockup lines 456-486; R3.1 Task 12 fix 3, D2; fix 4; fix 5): no border, no
  radius, a 1px seam from each cell's shadow, `flex: 1 1 9rem` per cell and a `10rem` minimum width, so a 957px
  strip holds five cells of about 191px as the mockup draws (not six or seven narrow ones), and the figure label
  words (`live`, `seated`, `blocks`, `pending`) never break inside a word. The page holds the strip's own element
  in state through a callback ref and measures its width and the root font size in a layout effect keyed on that
  element, so the strip is measured when it arrives after the Projects read and again whenever it is replaced, and
  on a strip resize and a text-size change. It renders exactly the cells that fit plus one aggregate cell
  (`ui/src/strip-view.ts`, node-tested); an unmeasured strip (width 0) renders no cell at all, never every cell in
  one row. The order is a project waiting on a person (a pending verdict or an open block) first, then the most live
  sessions, then the newest run, then the label. The aggregate reads "N more projects", names the first two hidden
  labels "and k others", and carries the summed `live, seated, blocks, pending` of the hidden projects (a figure
  with one unread part reads "…"). The waiting cell takes the `--warning-soft` tint. A cell opens its room; the
  aggregate opens and focuses the Floor's aggregate room, or moves focus to the Floor head when the Floor is not
  showing its rooms. The mockup's example labels and its "Latest runs not in this example" line are mockup-only;
  every figure comes from the real sources.
- Every region head is the mockup's head row (lines 424-433; R3.1 Task 12 fix 3, D4): a 50px row with the title
  at the left, the region's real summary at the right and a 1px rule under both. The summaries are the pending
  verdict chip (Needs you), "N recent, M older hidden" (Unanswered), "N live, M seated" (Floor), "N of the 50
  latest" (Recent seat runs) and "N of M actors" (Competence); an unread figure is "…" in the same place. The
  Projects panel has no visible head (its `h2` is visually hidden, as in the mockup) and its strip runs edge to
  edge. The Needs you head carries the chip and no rule, as the mockup draws it. The "Show <project> on the floor"
  button is as wide as its label and sits 16px under the open-blocks note (fix 5, mockup lines 414-426).
- The rooms are a bento only because rooms differ in size: span two tracks when a room holds three desks or more;
  every other room takes one track and the grid may end ragged. The Floor shows a room for every project with a live
  session, and a room for a project holding a pending verdict that has no live session ("Nobody at a desk. Its
  verdict request is the one in Needs you."). The other projects' rooms are held in one collapsed aggregate room
  "N more projects" with its real live count (R3.1 Task 12 fix 4, D3); it is a native `details`, closed by default,
  and a strip cell that opens a room inside it opens the aggregate first. The Floor footer carries the page's two
  real hidden figures: the age-hidden dead sessions the 7-day cutoff keeps out of the desks, and the old auto
  sessions the ledger read leaves out that the 7-day filter does not bring back. The span
  applies only where two 15rem tracks fit, measured on the Floor's own width (container query, `30.5rem`), so larger
  text keeps the room in one track instead of pushing it out of the surface.
- The runs table restacks into labelled records when its own panel is under 40rem (container query), so larger text
  restacks it too. A media query in rem would not: media queries ignore the root font size.
- Text that grows must wrap, never clip: no `white-space: nowrap` on a control label (the surface clips its children);
  only units stay together (`7&nbsp;d`). The scheme segment wraps to a second row when it cannot fit.

## Names: session, seat, actor, model

A session is one running agent (`claude-2cf7db84`); a seat is a kind of work (`code-writer`, `project-manager`); an
actor is one worker with one model (`code-writer-budget`) that can fill a seat; a model is what the actor runs
(`kenari/deepseek-v4-1-flash`). Their names look alike, so the page never shows one bare and never lets two kinds
share a look (owner decision, 2026-11-04: these names must never be confusable):

- Every session, seat, actor or model name sits after its own word: "Session", "Seat", "Actor", "Model". The word
  is `--muted-foreground`. In a record (a runs cell) it is a `dt` at `xs` and the name its `dd`; in a table head it is the column head;
  in a line (Needs you, Unanswered, a desk) it is a word at the line's size, written in the sentence ("Session
  claude-2cf7db84 asked seat spec-reviewer in agent-orchestrator."). A word and its name wrap as one unit
  (`.named`, inline-block), so a line never ends on "seat" with the name on the next.
- One look per kind, everywhere on the page: **session ids** Plex Mono in `--info` (they are ids the ledger
  measured); **seat and actor names** Sans 500 in ink; **model names** Plex Mono in ink. The word, not a hue, tells a
  seat from an actor.
- Needs you and Unanswered label every name: the asker and each sender are a session or a seat, the asked and each
  recipient a seat. The kind comes with the data: the server resolves it (`project-manager` and `spec-reviewer` are
  seat names in anjir's seat list, `anjirlib/core/seat_names.py`; `claude-…` names are session ids) and sends
  `sender_kind` and `recipient_kind`. The page holds no roster, and a name the server cannot classify shows its name
  with no kind word, never a guessed one.
- A desk shows Seat (or "none"), Session, Model and Seen, and an actor line only when the session records one:
  the configured name with its small actor id when Competence configures that id, the bare id when it does not, and
  "no actor recorded" when `/v1/status` returns `actor` `"none"` with a null `actor_id`. A word the data does not
  label is left out, not guessed.
- A run shows seat, actor and model. The actor is the configured name with its id from `/v1/competence`; an
  unconfigured actor or a failed competence read shows the id alone. A missing actor is said in words ("no actor
  recorded", `--foreground-2`), never a dash or a blank, and never filled from the seat name. A run keeps its real
  id even when it was refused, and its reason comes only from `verdict_line` or `override_reason`. A desk with no
  seat says "none" the same way.
- Competence names each actor by the configured `name` of its actor definition, with its model beside it (owner
  decision 2026-11-04, "Tunggu FIT": R3.1 shows configured names and never a person's name, and hard-codes no name
  map). The list is the `actors` field of `/v1/competence`, in configuration order, each `{id, name, model}`; a
  configured actor with no name falls back to its id, and an actor id outside the list shows the id with no name.
  The column head "Actor (model)" says which is which; the ledger's actor id is the secondary line ("actor id
  code-writer-budget", `xs`, muted), so the actor in a run (`code-writer-budget`) can be found in Competence. The
  name is Sans 500 in ink like any actor name; the model name is Plex Mono in ink like any model name.
- The ledger rows behind Competence (in a closed disclosure for the actors the table shows) name the actor by its id
  in the Sans 500 `.nm` look of a name and say "Task tier" in full, so the task's tier never reads as one word "tier"
  (third audit, advisory 7). They hold four columns — the actor id, the stack, the task tier and the declared tier —
  with the status and its counts in the caption and no age column. The mockup's actor row head is the name and model
  with the actor id under it, so `declared` and `ceiling` are not drawn there.
- Run ids are measured ids too (`--info` mono) and sit in the "Run" column, so they need no word; the event number
  sits after "event".

## Colour use, in one place

- Amber: the reading (only while `waiting`), the pending chip, the strip cell that has a pending verdict or an
  open block (`cell--wait`), the stale message chip, a pressed filter, the focus ring, the skip control. Never on a
  section by position: loading, empty and error states of Needs you are neutral, and competence's "stale evidence"
  is a neutral word, so the two never read alike. The text caret and text selection are neutral (caret in ink, selection `--card` on `--foreground`).
- Cool: session ids, run ids and the event number, the seated desk ground (always with "Seat name" written on it).
  Competence never takes a colour of its own: it shows ledger status and no score, so a hue never has to carry a
  state alone.
- Green/red: chips for live, exit 0, proven, gate pass / refused; the refused run row tint; error titles; the
  connection banner. Competence follows the same rule: `proven` is the green chip, and `unproven`, `probation`,
  `retired` and "stale evidence" are neutral words in ink, so `stale` never reads as the amber message chip.

## Components (shadcn/ui map)

| Page part | shadcn/ui | Notes |
| --- | --- | --- |
| Surface and panels | Card (one) + Separator | panels are seams of one Card, not separate Cards |
| Project strip | plain `<button>` cells in a `<nav>` (Task 7 of the R3.1 plan; the mockup's `<a href="#room">` is mockup-only) | one row of seam-cut cells fitted to the strip's own width, then one aggregate cell "N more projects" with the first two hidden labels and the summed figures; 2×2 figures `live, seated, blocks, pending`, latest run line; a cell opens its room or moves focus to the Floor head (`scrollIntoView` plus focus), because `scripts/ui_checks.py` bans `href` in `ui/src`; the aggregate opens and focuses the Floor's aggregate room, or moves focus to the Floor head when the Floor is not showing its rooms |
| Rooms | Collapsible (native `details` acceptable) | caret drawn in CSS, rotates on open; open by default; a room for every project with a live session and for a project holding a pending verdict with no live session, plus one collapsed aggregate room "N more projects" holding the other projects' rooms (R3.1 Task 12 fix 4, D3); the Floor footer carries the age-hidden dead count and the auto-hidden count |
| Desks | none (styled `article`) | four labelled lines: Seat (or "none"), Session, Model, Seen, plus an actor line only when the session records one; seated desk on `--info-soft` |
| Needs you | none (styled section) | the mockup's block: the pending-verdict chip in the head row, "Waiting for your verdict" above the reading, the asked line of the first pending verdict, the open-blocks note with the read-only sentence, and the "Show <project> on the floor" button (disabled with its reason when the Floor has no room for that project); the remaining pending verdicts and every returned block stay listed under it |
| Message bodies | Collapsible trigger (a `button` with `aria-expanded`) | the markup holds plain text; the trigger is the first line, a one-line 44px button with an ellipsis, and `aria-controls` points at a separate content element holding the full body, which expands to fully wrapped escaped text. The mockup's markup-inline variant (the button holding the whole body, no `aria-controls`) and its no-scripting reading are mockup-only: the build is a React page, so without scripting it renders nothing |
| Filters | Toggle ×2 | both live in the top panel's right-hand controls (R3.1 Task 12 fix 3, D1), fixed labels "Show dead over 7 d [n]" and "Show messages over 7 d [n]", `aria-pressed`, check box glyph plus fill when pressed; the count is the hidden count the server returns, and the pressed state fetches the actual rows. The top panel's second line repeats the two hidden counts, and Unanswered's head keeps its own "N recent, M older hidden" summary; the two figures are never added |
| Scheme | ToggleGroup type single (radios) | System, Light, Dark; System by default |
| Chips | Badge | state only: live, pending, stale message, exit 0, refused, proven, unproven, gate pass |
| Runs | Table + Input + Label + Button | slice filter in the URL; "Clear slice", disabled while the slice is empty (it would do nothing), clears and returns focus to the input; the mockup's five columns (R3.1 Task 12 fix 4, D7; fix 5): Run, Slice/phase, Seat/actor/model, Result, Time right aligned; the identity column is the wide one and its Seat/Actor/Model labels are the shared two-column grid (label column, value column), so the actor's name and its small id sit on the Actor line; Result is a narrow 12rem column holding the chip and one clamped muted reason line; the project is a muted line under the slice and phase, and the stack, tier and containment (only when recorded) are muted lines under the time; a refused row is the one tinted record and a run with no id says "no run id" |
| Competence | Table + Collapsible (native `label`/`button` where no listed Radix package serves, chosen in R3.1 m4) | R3.1 Task 12 fix 4 (D8) and fix 5: the mockup's table shape. Rows are only the actors the ledger evidences: configuration order first, then unconfigured evidenced actors in first row-appearance order, with no ranking, winners, sorting or groups; a configured actor with no row is named in the sentence under the table ("The other N actors this install ships have no evidence in the ledger yet."), never drawn as an all-"no evidence" row, and the head's "N of M actors" counts the drawn rows out of the configured total. The row head is the actor name and its model with the actor id under it. Columns are the stacks present in the returned rows in first-appearance order, with a null stack shown as "no stack". A cell holds one status per actor and stack: the highest proven complexity in words ("proven high"), the ledger's own status otherwise, and "no evidence" when the ledger holds no row; `proven` is the green chip and every other status is a neutral word. The notes under the table carry the real counts (what a cell means, and how many configured actors have no evidence yet), and the closed disclosure reads "Ledger rows for these N actors (n)". No score, baseline, fail fraction, weighting control, URL key, simulation, person's name or technical/non-technical group: that is the mockup form and belongs to FIT. Restacks into records under its own 40rem container like the runs table; the table fills the panel (no 42rem cap) so the Actor (model) column stays wide enough for "Name (model)" on one line at a 957px panel |
| Disconnected / token / timeout | Alert (destructive), no `role="alert"` | one line under the top panel, text first; its text is announced through the page's one polite live region |
| Loading | Skeleton | static blocks in the shape of the region, with a visible "Loading … from the ledger." line |

Every part whose Radix package is not in the approved R3.1 list is a native element, `Label` included: the page adds
no `@radix-ui/*` package beyond `react-select`, `react-toggle`, `react-toggle-group`, `react-collapsible`,
`react-separator` and `react-slot` (R3.1 m4).

## Controls

- Height 40px visual, 44px hit target (`::after` extends it); disclosure rows, inputs and selects are 44px real.
- Edge 1px `--input` on `--card`, radius 6px, Sans 500 14px. No primary action exists on this read-only page.
- States, all with a non-colour cue: hover = `--secondary` fill + underline in `--input` on buttons, cells,
  summaries, message rows and scheme segments; on selects and text inputs (which carry no underline) a 2px inset
  bottom edge in `--input` (4.01:1 on `--secondary` light, 5.09:1 dark) with the fill or edge colour change; active =
  1px press (`translateY(1px)`) or a 2 to 3px inset top edge in `--input` (selects included); focus = 2px `--ring`
  outline, offset 2px, and offset −3px for what sits edge to edge with a seam (strip cells, room summaries, a region
  that takes focus itself, `main` when the skip control lands on it) so no neighbour paints over it; buttons,
  inputs and region heads inside panel padding keep 2px. Every place script or the skip control moves focus to (each
  region's `h2`, the Projects `nav`, `main`) draws the same ring on `:focus-visible` and none on mouse focus; no
  focus target is left to the browser's default ring, which is near invisible on the dark panel; disabled = dashed edge, `--secondary` ground, `--muted-foreground` ink, `cursor: not-allowed`, the
  `disabled` attribute.
- Pressed filter: `--primary` fill, `--primary-foreground` edge and ink, a drawn check mark in its box.
- `cursor: pointer` on every enabled `button`, `summary`, `select`, `label[for]`, a label wrapping its
  radio or checkbox (`label:has(> input:not(:disabled))`, the scheme segments), radio, set once in base. The page has
  no `a[href]`: every in-page jump is a `button` (the skip control and the strip cells included).
- Labels wrap when the text grows (no `nowrap`); the control grows taller, never wider than its panel.

## States (every data region: projects, floor, needs, messages, runs, competence)

- Full: the data. Loading: `aria-busy="true"`, a line "Loading <noun> from the ledger." and a static skeleton.
- Empty: what belongs here and what fills it, e.g. "No unanswered messages. A message stays here until its recipient
  replies." Needs you empty: "0 waiting" in neutral ink, "Nothing waits on your verdict. …".
- Error: "Could not read <noun>." + which operation failed and after how long + a Retry button that reloads only that
  region, shows its loading state, then restores it and moves focus to the region head, with a visible ring for
  keyboard users (after a mouse click `:focus-visible` is false and no ring shows, as the browser intends). A region
  whose head is visually hidden (Projects) takes focus itself (`tabindex="-1"`, ring at −3px). Other regions keep
  theirs.
- Jumps into the Floor (strip cells, "Show agent-orchestrator on the floor"): these are `button`s inside the Projects
  `nav`, not links (R3.1 choice 16; `scripts/ui_checks.py` bans `href` in `ui/src`). With the Floor full they open the
  room; with the Floor loading, empty or failed they move focus to the Floor head and scroll it into view, so a
  control never lands on a hidden room. The skip control is a `button` too: it focuses `main`, which carries
  `tabindex="-1"`. The mockup's `<a>` and `a[href]` forms are mockup-only.
- Projects and the Floor both read `status`, so in the build they share one state and one failure. The page reads
  five sources (`status`, `inbox`, `runs`, `projectRuns`, `competence`); `status` and `inbox` are called with `POST`
  and a JSON body so their age filters reach the server, and the strip's latest run comes from its own `projectRuns`
  call. A failed source is counted once, in the region that owns it, and every region it feeds says that figure is not
  read instead of showing a zero: a failed `inbox` counts Needs you and Unanswered ("2 of 6 panels failed to read")
  while Projects only annotates its figures, a failed `status` counts Floor, `runs` Recent seat runs, `projectRuns`
  Projects and `competence` Competence. The mockup's study control, which could set the regions apart, is mockup-only
  and does not ship.
- Token missing or rejected: every region says why nothing loaded and how to reopen the link; no Retry.
- Timeout: every region fails with Retry; the connection and its banner stay until every region has recovered, and
  the top line counts what is read ("1 of 6 panels read; the rest wait for the ledger").
- The top line never says live, or names a snapshot, without saying how many panels failed: with the connection
  live and one region in error it reads "Live at event 7821, read 12 s ago; 1 of 6 panels failed to read" (likewise
  after "Last snapshot at event 7821" when disconnected). With all six failed there is no completed read to date, so
  "read 12 s ago" goes: "Live at event 7821; 6 of 6 panels failed to read" (third audit, finding 5). A loading
  region is not a failure and adds nothing.
- Disconnected: data stays, the banner says the stream was lost, which event the snapshot holds, and that it
  reconnects with the page's live retry countdown and backoff (`retryInS`, floored by `TIMEOUT_MS` in `ui/src/api.ts`).
  It states no loss time the ledger did not give. The mockup's fixed "every 5 s" and "10 s" are mockup-only: the page
  writes the constants it actually uses.
- Age filters depend on their region: the dead filter is disabled with count "…" while the Floor is not full (0 when
  empty), the message filter likewise for Unanswered; a filter never hides an error. Retry re-enables them. Each
  default filter is 7 days and lives in the request body (`dead_older_than_days`, `older_than_days`); the pressed
  toggle omits the key and the server then returns every row, the inbox still under its 20-item cap. The hidden
  counts stay visible at the toolbar and in the region they belong to: the age-hidden dead count is summed per room
  plus No project, the count of dead default-named sessions stays a separate figure, and the age-hidden unanswered
  count sits beside the newer-overflow count. The page never infers a total older population from a capped show-all
  read, and a hidden-only region keeps its toggle enabled.
- Counts always agree: the per-room age-hidden counts plus the No project count add up to the toolbar total, and the
  count of dead default-named sessions the filter removes for another reason is always shown as its own separate
  figure, never added to the age total. The Floor footer names both figures in words. Records the data does not place
  in a project are counted once at Floor level, never assigned to a room or an aggregate. Revealed old records the
  page does not have are counts, never fake rows. A derived figure says where it comes from. The competence head
  counts the actors with evidence against the configured actors of the install ("4 of 10 actors"), and the notes
  under its table name how many configured actors have no evidence yet; it never shows a stand-in figure, because the
  page shows ledger status and no score at all.
- One polite live region announces state changes, connection banners included; region boxes and the banner are not
  live regions themselves.
- URL holds the view: `scheme`, `dead`, `old`, `slice` only. `dead=1` and `old=1` show all, an absent or other value
  filters; `slice` is the exact slice of the runs read and an empty value is omitted. A valid URL scheme wins over the
  saved choice and the saved choice over the system setting; only the scheme is stored. Removing the token fragment
  keeps `location.search`, so a copied view link carries no token and the view keys survive, and view changes replace
  history without restoring the fragment. The mockup's `profile`, `state`, `target` and `connection` keys are
  mockup-only and are ignored by the build.

## Competence: ledger status, no score (owner decision, 2026-11-04, "Tunggu FIT")

- The page shows what `/v1/competence` returns plus the configured actor list, and never a score. R3.1 adds no score
  field, no baseline, no weighting control, no quality ratio and no stand-in numbers: FIT owns the score against a
  baseline and adds it under a new field name with its own page change.
- The existing `score` field of the ledger output is the weighted fail fraction (`0.000`, `0.500`). It is never
  displayed, not as a number and not as a bar; a bar of it read backwards drew an empty bar for the best result.
- A cell shows the ledger's status in words for that actor and stack: the highest proven complexity ("proven high"),
  otherwise the ledger's own status (`unproven`, `probation`, `retired`, and `stale` as "stale evidence"), and "no
  evidence" when the ledger holds no row for that cell. `proven` is the green chip and every other status a neutral
  word. Rows with a null stack are their own "no stack" column, and a row with a null tier still counts for its
  stack's cell (the null tier ranks below every known tier).
- The columns are the stacks present in the data in first-appearance order, with no groups: the technical and
  non-technical stack categories belong to FIT. Actors are listed in configuration order and never ranked. The notes
  under the table say what a cell means and name the configured actors the ledger holds no row for, with the real
  count. The mockup's weighting (Balanced, Urgent, Thrifty) with its formula, its simulated scores, its "not yet
  competent" cells and its `score-simulation.txt` figures are mockup-only and do not ship.

## Motion

MOTION 1: state only. Background colour over `--dur-short` (220ms) on `--ease-out`, the caret turning, the 1px press.
No reveal, no loop, no pulse (skeletons are still), no hover lift. Under `prefers-reduced-motion: reduce` all of it
stops.

## Copy

A careful operator's log: the value, its unit, the time, who. Sentence case, commas not dots or dashes as joiners, no
em dashes, no "X, not Y" constructions, no buzzwords. Name the operation and the next step in every error. Quoted
non-English text carries its `lang`.

## Not allowed

Literal colours or fonts outside the token block; shadows, glow, glass, gradients, background grids; icon libraries
(carets and the check mark are drawn in CSS); decorative status dots; amber that marks nothing waiting; cool on
anything not measured; mono labels; eyebrows; a card inside a card; full-width cells used to fill a hole; any control
under 44px hit area; colour as the only state cue; `transition: all` or animating width, height, top, left;
`outline: none` without a replacement; `white-space: nowrap` on a control label; invented rows, names, numbers or
times; writes of any kind.

## Exports

shadcn/ui: the token table above maps 1:1 onto `:root` / `.dark` CSS variables (`--background`, `--foreground`,
`--card`, `--popover`, `--primary`, `--secondary`, `--muted`, `--accent`, `--destructive`, `--border`, `--input`,
`--ring`, `--radius: 10px`), plus the extensions `--foreground-2`, `--border-strong`, `--warning(-soft)`,
`--info(-soft)`, `--success(-soft)`, `--destructive-soft`. With Tailwind v4 declare them in `@theme inline` as
`--color-<name>: var(--<name>)`; the dark set applies under `[data-theme="dark"]` and under
`prefers-color-scheme: dark` when no theme is pinned.
