import pathlib
p = pathlib.Path('/Users/user/work/r31-merge/DESIGN.md')
s = p.read_text()
def rep(a, b):
    global s
    assert s.count(a) == 1, a[:60]
    s = s.replace(a, b)
rep("| #0465AF / #D8EBFB |", "| #0365AF / #D8EBFB |")
rep("| #B02A2D / #FFDFDC |", "| #B02A2D / #FFE0DC |")
rep("""Measured pairs (Anti Slop `contrast-check.py`, script `docs/design/r3-1-final-evidence/contrast.py`): every text pair
≥4.93:1 in both schemes; every control edge ≥3.61:1; the focus ring ≥4.94:1 on every ground it meets. The seams
(1.42 / 1.35) are structure, never a control boundary.""",
"""Hex values are what Chromium renders for the OKLCH source (canvas readback); a hand conversion lands one unit off on
`--info` and `--destructive-soft` light. Measured pairs (Anti Slop `contrast-check.py`, script
`docs/design/r3-1-final-evidence/contrast.py`, and a rendered walk of every text node, `render-check.js`): every text
pair ≥4.94:1 rendered in both schemes (lowest: the id on the seated desk, light); every control edge ≥3.61:1; the
focus ring ≥4.94:1 on every ground it meets. The seams (1.42 / 1.35) are structure, never a control boundary.""")
rep("""  wrote (ids, hashes, model names, counts in the strip, scores, the reading). Never mono on a label, head or button.""",
"""  wrote (ids, hashes, model names, counts in the strip, scores, the reading). Never mono on a label, head or button,
  and never on page copy that only names things: URL parameter names, file names and what the reader typed are Sans.""")
rep("""  - from 72rem: two columns. Left: strip, Floor, runs. Right rail: Needs you, Unanswered, then Competence filling the
    rest of the height. The rail comes first in the source so it leads on a phone without CSS reordering.""",
"""  - from 72rem: two columns. **Left rail** (25rem): Needs you, Unanswered, then Competence filling the rest of the
    height. **Right**: strip, Floor, runs. The rail comes first in the source, so it leads on a phone without CSS
    reordering and Tab follows the visual order at every width: top panel, rail (left column), then the strip,
    Floor and runs (right column). Competence holds no tab stop, so its place after the main column in the source
    changes the reading order for a screen reader only, never the Tab path (owner decision, 2026-11-04, on the
    final audit's finding 5).""")
rep("""- The rooms are a bento only because rooms differ in size: span two tracks when a room holds three desks or more;
  every other room, the "5 more projects" aggregate included, takes one track and the grid may end ragged.""",
"""- The rooms are a bento only because rooms differ in size: span two tracks when a room holds three desks or more;
  every other room, the "5 more projects" aggregate included, takes one track and the grid may end ragged. The span
  applies only where two 15rem tracks fit, measured on the Floor's own width (container query, `30.5rem`), so larger
  text keeps the room in one track instead of pushing it out of the surface.
- The runs table restacks into labelled records when its own panel is under 40rem (container query), so larger text
  restacks it too. A media query in rem would not: media queries ignore the root font size.
- Text that grows must wrap, never clip: no `white-space: nowrap` on a control label (the surface clips its children);
  only units stay together (`7&nbsp;d`). The scheme segment wraps to a second row when it cannot fit.""")
rep("""  chip, a pressed filter, the focus ring, the skip link. Never on a section by position: loading, empty and error
  states of Needs you are neutral.""",
"""  chip, a pressed filter, the focus ring, the skip link. Never on a section by position: loading, empty and error
  states of Needs you are neutral. The text caret and text selection are neutral (caret in ink, selection `--card`
  on `--foreground`).""")
rep("""| Message bodies | Collapsible | one line with ellipsis, 44px row, expands to wrapped text |""",
"""| Message bodies | Collapsible trigger (a `button` with `aria-expanded`, `aria-controls` its text) | one line with ellipsis, 44px row, expands to wrapped text; in the build the trigger is the first line and the content the full body. Without scripting the text shows in full |""")
rep("""| Disconnected / token / timeout | Alert (destructive) | one line under the top panel, text first |""",
"""| Disconnected / token / timeout | Alert (destructive), no `role="alert"` | one line under the top panel, text first; its text is announced through the page's one polite live region |""")
rep("""- States, all with a non-colour cue: hover = `--secondary` fill + underline in `--input`; active = 1px press
  (`translateY(1px)`) or a 2 to 3px inset top edge in `--input`; focus = 2px `--ring` outline, offset 2px, and offset
  −3px for anything inside the seamed surface (strip cells, summaries) so no neighbour paints over it; disabled =
  dashed edge, `--secondary` ground, `--muted-foreground` ink, `cursor: not-allowed`, the `disabled` attribute.""",
"""- States, all with a non-colour cue: hover = `--secondary` fill + underline in `--input` on buttons, cells,
  summaries, message rows and scheme segments; on selects and text inputs (which carry no underline) a 2px inset
  bottom edge in `--input` (4.01:1 on `--secondary` light, 5.09:1 dark) with the fill or edge colour change; active =
  1px press (`translateY(1px)`) or a 2 to 3px inset top edge in `--input` (selects included); focus = 2px `--ring`
  outline, offset 2px, and offset −3px for what sits edge to edge with a seam (strip cells, room and study summaries,
  a region that takes focus itself) so no neighbour paints over it; buttons, links and inputs inside panel padding
  keep 2px; disabled = dashed edge, `--secondary` ground, `--muted-foreground` ink, `cursor: not-allowed`, the
  `disabled` attribute.""")
rep("""- `cursor: pointer` on every enabled `a[href]`, `button`, `summary`, `select`, `label[for]`, radio, set once in base.""",
"""- `cursor: pointer` on every enabled `a[href]`, `button`, `summary`, `select`, `label[for]`, a label wrapping its
  radio or checkbox (`label:has(> input:not(:disabled))`, the scheme segments), radio, set once in base.
- Labels wrap when the text grows (no `nowrap`); the control grows taller, never wider than its panel.""")
rep("""- Error: "Could not read <noun>." + which operation failed and after how long + a Retry button that reloads only that
  region, shows its loading state, then restores it and moves focus to the region head. Other regions keep theirs.
- Token missing or rejected: every region says why nothing loaded and how to reopen the link; no Retry.
- Disconnected: data stays, the banner says when the stream was lost and that it reconnects every 5 s.""",
"""- Error: "Could not read <noun>." + which operation failed and after how long + a Retry button that reloads only that
  region, shows its loading state, then restores it and moves focus to the region head with a visible ring. A region
  whose head is visually hidden (Projects) takes focus itself (`tabindex="-1"`, ring at −3px). Other regions keep
  theirs.
- Token missing or rejected: every region says why nothing loaded and how to reopen the link; no Retry.
- Timeout: every region fails with Retry; the connection and its banner stay until every region has recovered, and
  the top line counts what is read ("1 of 6 panels read; the rest wait for the ledger"). The page never says live
  while a region is still failing.
- Disconnected: data stays, the banner says the stream was lost, which event the snapshot holds, and that it
  reconnects every 5 s. It states no loss time the ledger did not give.""")
rep("""- Counts always agree: the per-room dead counts add up to the toolbar total; an aggregate the data cannot split says
  so instead of inventing rows. Revealed old records the page does not have are counts, never fake rows.""",
"""- Counts always agree: the per-room dead counts plus the unplaced count add up to the toolbar total. Records the
  data does not place in a project are counted once at Floor level ("6 dead sessions the example does not place in a
  project"), never assigned to a room or an aggregate. Revealed old records the page does not have are counts, never
  fake rows. A derived figure says where it comes from (the competence scores are the example's bar widths).""")
rep("""- One polite live region announces state changes; region boxes are not live regions themselves.""",
"""- One polite live region announces state changes, connection banners included; region boxes and the banner are not
  live regions themselves.""")
rep("""`outline: none` without a replacement; invented rows, names or numbers; writes of any kind.""",
"""`outline: none` without a replacement; `white-space: nowrap` on a control label; invented rows, names, numbers or
times; writes of any kind.""")
p.write_text(s)
print('ok')
