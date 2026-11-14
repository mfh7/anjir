# R3.1 final: the merged direction, notes

`docs/design/r3-1-final.html` is the one mockup r3-1 choice 8b asks for: the form of Claude's direction C (Console)
with the behaviour of the Sol set, every finding of both earlier Anti Slop audits that applies to it, every finding
of the final audit (`r3-1-final-antislop-audit.md`, which the second audit calls "round 1") and every finding of the
second audit (`r3-1-final-antislop-audit-round2.md`, section "Round 2 audit findings and how each was resolved"),
and the third audit with the owner's decisions that followed it (`r3-1-final-antislop-audit-round3.md`, section
"Round 3 audit findings and owner decisions"). File names in these notes are paths in this directory
(`/Users/user/work/r31-merge`); the first audit is `docs/design/r3-1-final-antislop-audit.md` here (the third
audit's copy calls it `-round1.md`). `DESIGN.md` at the root locks it. Evidence (screenshots, scripts, contrast table, click-through log, sloplint output)
is in `docs/design/r3-1-final-evidence/`; every file there is either a result or the script that produced it.

Skills, as run: Hallmark 2.0.0 (app screen, Console theme reused from C, no new deal; `sloplint.mjs --scope app
--genre modern-minimal`), Anti Slop v3.2.25 in **during** mode (antislop, antislop-ui, antislop-human with
`contrast-check.py`, antislop-layoutmobile, antislop-copywriting), `frontend-design-SKILL.md` as secondary guidance.

Design Read: a read-only operations console for the one operator who runs anjir's agent sessions, in the Console
instrument language (one seam-cut surface, amber for what waits on a person, cool blue for what the ledger measured),
dial ENERGY 2 / RHYTHM 2 / MOTION 1. Declared in the CSS stamp and in `DESIGN.md`.

## What came from where

From Claude C (form):

- Console tokens, both colourways (paper light, graphite dark), one surface cut by 1px seams, 10/6/4 px radii.
- The top panel inside the surface (wordmark, connection reading, filters); the project strip as cells; the Floor as
  a bento of rooms with desk tiles; runs as a table; the rail with Needs you, Unanswered as a trail on a spine,
  Competence as meters (since round 3: a score table at the end of the main column, no meters).
- The signature: the verdict wait read out at display size in mono ("39 days") at the head of the rail.
- The two meanings: amber for what waits on a person, cool blue for what the ledger measured.

From the Sol set (behaviour):

- Per-region states for all six regions (full, loading, empty, error), a working Retry, and the connection states
  (disconnected with the snapshot kept, no token, wrong token, timeout).
- System, Light and Dark, System by default, with the choice saved locally and in the URL; skip link; 44 px targets.
- Study controls in the footer with URL parameters (`state`, `target`, `connection`, `scheme`, `dead`, `old`,
  `slice`); the slice filter and its own empty result on the runs table.
- Honest aggregate copy: old sessions and messages that the example does not contain are shown as counts, never as
  invented rows; "5 more projects" stays an aggregate; Preflight off, and the hand CSS carries the page without the
  CDN (measured after the last edit: 0 of 613 element boxes move when the CDN is blocked; the count of boxes grows
  with the markup, it was 413 in the first final pass and 566 after the label pass).

Changed for the merge (neither set had it):

- Faces: IBM Plex Sans for heads too (C used Host Grotesk for heads); Plex Mono only for what the ledger wrote.
- Strip cells show all four figures (live, seated, blocks, pending) in a 2×2 grid; C showed three, with the third
  switching meaning per cell.
- The rail is first in the source and, from 72rem, the **left** column (owner decision 2026-11-04, final audit
  finding 5), so Needs you leads on a phone without CSS reordering. After the second audit Competence was the rail's
  last panel; since round 3 it is the last panel of the main column, after Recent seat runs (owner decision
  2026-11-04), and the rail holds Needs you and Unanswered only. Source order stays the visual and Tab order at every
  width and in every state; on a phone the strip now comes right after Unanswered.
- Filters depend on their own region (the dead filter on the Floor, the message filter on Unanswered), not on a
  page-wide flag.
- Runs table cut to five columns (Run, Slice and phase, Seat and actor and model, Result, Time); it restacks into records when
  its own panel is under 40rem, which also happens when text is enlarged.
- The run id `r-967589633` follows the source mockup (C had `r-96758963`).

## Seat, actor and model labels

Owner feedback, 2026-11-04: seat names and actor names read as the same thing. `code-writer` is a seat (a kind of
work); `code-writer-high`, `code-writer-budget` and the others are actors (one worker with one model) that can fill
it. Rule now in `DESIGN.md`, section "Names: seat, actor, model": no seat, actor or model name is shown bare; each sits
after its word.

| Where | Before | Now |
| --- | --- | --- |
| Recent seat runs | column "Seat, model": `code-writer` over `deepseek-v4-1-flash`, no actor | column "Seat, actor, model", a three-row `dl` per run: Seat `code-writer`, Actor `code-writer-budget`, Model `kenari/deepseek-v4-1-flash` (the four r3 develop runs); the refused row: Seat `code-writer`, Actor "no actor recorded", Model `gpt-5.6-terra`, Result "refused, no actor for model" as before. Under 40rem the cell spans the record and its own labels replace the restacked column label |
| Competence | three rows from the source mockup (sol 91, code-writer-high 82, code-writer-budget 0), scores read off its bar widths, meta "3 of 9 actors, in this example" | the 10 rows of `competence-example.txt`, grouped under their actor: a block head "Actor name / Model name", then per row stack and tier, score (three decimals as the ledger prints them, "no score" where it prints `-`), the status chip with "declared x" beside it, and a meter "Score n of 1". Meta "4 of 10 actors, 10 ledger rows"; foot "The other 6 actors this install ships have no evidence in the ledger yet. Events synced 1 d ago with vps-dev:.anjir-hub." Replaced in round 3 by the score table (owner decision 2); the ledger rows remain in a closed disclosure under it |
| Floor desks | seated: "Seat: project-manager", then "Opus, claude-opus-5-5"; others: a bare `claude-opus-5-5` or `muse-spark` | label pass: "Seat: project-manager" kept, every desk's model reads "Model: name", "No seat" kept. Second audit: four labelled lines per desk, Seat (or "none"), Session, Model, Seen (round-2 finding 5) |
| Footer | "The competence scores 91, 82 and 0 are the bar widths of that example …" | names the sources: the mockup, the owner's note for each run's actor and model, `competence-example.txt` for the competence rows |

Decisions and why:

- **Runs: one labelled cell, not three columns.** Seven columns do not fit the right column at 1280 px (about 800 px
  wide) without wrapping every name mid-word; one cell with three labelled lines keeps the table at five columns and
  keeps the three values together, which is how a reader compares runs.
- **Competence grouped by actor.** An actor has one model, so the actor and its model are said once at the head of
  its block and each row sits under that head on a ruled spine. Repeating both on all ten rows would have doubled the
  panel's height in the 25rem rail and still said the same thing. A screen reader hears each row list as "Ledger rows
  for <actor>".
- **The actor count is 4.** `competence-example.txt` (the ledger output) has 10 rows for 4 actors
  (`code-writer-budget`, `code-writer-high`, `code-writer-low`, `opus`), so the meta reads "4 of 10 actors" and the
  panel says the other 6 have no evidence yet. `LABEL-BRIEF.md` said 5; that was an error in the brief, and the owner
  confirmed the ledger's 4 on 2026-11-04 (round 3).
- **Scores on the ledger's scale.** The ledger prints 0 to 1 with three decimals, so the page does too, and the meter's
  name says "of 1". `-` (no evaluated events) reads "no score" in Sans, never 0. Superseded in round 3: the owner does
  not read this fraction and the meter read backwards; the page now shows scores against a baseline (section "Round 3
  audit findings and owner decisions").
- **`declared` beside the status, `ceiling` left out.** (Round 3: the status, the same in all ten rows, moved to the
  ledger rows' caption; "Declared tier" is its own column.) In every row `ceiling` equals `declared`; showing it would add
  a fourth tier word to each row without new information. The build shows it when the two differ.
- **"Opus" removed from the seated desk.** The source mockup prints it with no field name; it could be the actor
  `opus` or a nickname, and the page cannot tell which. Labelling it would invent; showing it bare is the confusion the
  owner reported. The desk keeps its seat and its model.
- **No new colour.** Labels are `--muted-foreground` words, names keep their existing ink; the only new line is the
  `--border-strong` spine beside each actor's rows, the same structural rule as the Unanswered trail.

Data used, and where each value comes from:

- **Runs.** The actor and model of each run come from the owner's note of 2026-11-04, passed on in the label brief
  (`LABEL-BRIEF.md` at the root, item 1): the four r3 develop runs ran on seat `code-writer`, actor
  `code-writer-budget`, model `kenari/deepseek-v4-1-flash`; the refused row named model `gpt-5.6-terra` with no
  actor. The run ids, slices, phases, results and times come from `r3-1-mockup.html`, which shows the model as
  `deepseek-v4-1-flash` with no actor; the note is the newer source and supersedes it. No ledger run record was read.
- **Competence.** The ten rows and the sync line are the ledger output in `competence-example.txt` (root), shown row
  for row (stack, tier, score, status, `declared`; `ceiling` equals `declared` in all ten).
- **"10 actors".** From the same owner's note (`LABEL-BRIEF.md`, item 2: "the install ships 10 actors").
- The API row also carries `events`, `neutral` and `age_days` (`ui/src/api-types.ts:9`, path from the repository
  root `/Users/user/work/r31-merge`; the runs row is at `:34`, the session row with its `actor` at `:44`); they are
  left out to keep each row to what the owner asked for.

Delivery Gate rerun after the label change, as recorded then: `click-through.js`, `layout-check.js` and
`render-check.js` rerun; 0 px overflow and no clipped content at 320 to 1920 px, 100% and 200% text, both schemes;
no-CDN render 0 of 566 boxes differ; rendered contrast lowest 4.94 light, 5.44 dark; sloplint 0 FAIL, 0 WARN, 6
DISMISSED. That run checked Tab and focus in the full state only, which is how the second audit's findings 1 to 3 got
through; the current results are in the round-2 section below.

## Final audit findings and how each was resolved

Audit: `r3-1-final-antislop-audit.md` (Delivery Gate FAIL, 13 findings). Every finding was reproduced after the fix
with the audit's own method; the scripts and full results are in `r3-1-final-evidence/` (`click-through.js`,
`layout-check.js`, `render-check.js`, log in `click-through.md`).

| # | Sev. | Finding | Resolution | Evidence seen after the fix |
| --- | --- | --- | --- | --- |
| 1 | HIGH | Scheme labels (System, Light, Dark) showed the arrow cursor | Base cursor rule adds `label:has(> input:not(:disabled))`; `DESIGN.md` Controls names it | Computed `System:pointer`, `Light:pointer`, `Dark:pointer` |
| 2 | HIGH | Retry on Projects focused the 1px `.sr-only` heading: no visible ring | Retry focuses the region head, or the region itself when its head is visually hidden: the Projects `nav` has `tabindex="-1"` and a 2px ring at −3px | Keyboard Enter on "Retry Projects": focus on the 797×197 `nav`, `:focus-visible` true, ring `solid 2px` during load and after; `retry-projects-loading-focus-light.png`, `retry-projects-after-light.png` |
| 3 | HIGH | At 200% text the filter toggles were clipped by `.surface { overflow: hidden }` | `.btn` no longer `nowrap` (it wraps, `min-width: 0`, `max-width: 100%`), units kept with `7&nbsp;d`; the clip check then found three more clips, also fixed: the scheme segment at 320 px (now wraps), the runs table at 768 px and the wide room at 1280/1920 px (both now respond to their own panel width through container queries in rem) | Clipped-content check (every element against its clipping ancestor's padding box, not `scrollWidth`): none at 200% text at 320, 360, 768, 1280, 1920 px, both schemes, and in the error, empty, loading, timeout and disconnected states; `360-text200-light.png` |
| 4 | HIGH | Study selects and the slice input hovered by colour alone | Hover adds a 2px inset bottom edge in `--input` (4.01 / 5.09 on the hover ground); selects also get the inset top edge on `:active`; `DESIGN.md` Controls states it | Hover computes `inset 0 -2px 0` in `--input` on all four; `select-hover-light.png` |
| 5 | HIGH | Tab order against the visual order from 72rem | Owner decision 2026-11-04: rail on the left from 72rem, still first in the source. `DESIGN.md` Layout updated; the HTML comment was not (it still said "placed right from 72rem", round-2 finding 7a; corrected in round 2). The fix also held in the full state only (round-2 finding 1) | Tab at 1280, full state only: skip, scheme, filters, floor link @57,383, messages @66,540/640, strip @442..1068,123, rooms, slice, study controls. At 360: 20 stops, each at or below the previous |
| 6a | LOW | "6 d ago, not seen" has no source | "not seen" dropped; the row keeps the source's stale tag | Meta reads "anjir, 6 d ago" |
| 6b | LOW | The 6 unplaced dead sessions were assigned to "5 more projects" | The aggregate room carries no dead count; the Floor foot counts them once: "Also hidden: 6 dead sessions the example does not place in a project." / with the filter on, "Also over 7 days: …; their ids are not in this example." | Filter on: rooms "5 / 1 / 2 dead listed below" + 6 unplaced = 14; the "5 more projects" room text has no dead figure |
| 6c | LOW | Disconnected banner's "lost at 01:14:07" invented | Time dropped: "Event stream lost. Values below are the last snapshot, event 7821; reconnecting every 5 s." `DESIGN.md` States no longer asks for a loss time | Banner text as quoted, read from the render |
| 7 | LOW | After a timeout, one Retry set the page Live while five regions still failed | The connection (and banner) return to Live only when every region is full; meanwhile the top line counts what is read | One Retry: connection `timeout`, banner shown, "1 of 6 panels read; the rest wait for the ledger", five errors keep "The ledger did not answer within 10 s"; all six: Live, banner hidden, 0 errors; `timeout-one-retry-light.png` |
| 8a | LOW | Amber on the text caret and selection | `caret-color` removed (ink); selection is `--card` on `--foreground`; `DESIGN.md` Colour use says both are neutral | Caret computes `oklch(0.19 0.01 60)` |
| 8b | LOW | Mono on URL parameter names and the file name in the footer | Set in Sans; the slice echo too; `DESIGN.md` Type names these cases | No footer element computes Plex Mono |
| 8c | LOW | Notes overstated the −3px focus offset | Wording fixed here (S1/C8 below) and in `DESIGN.md`: −3px for strip cells, room summaries and a region that takes focus; +2px for buttons, links and inputs inside panel padding | Computed offsets: `a.cell`, `summary`, `nav` −3px; `button.btn`, `a.btn`, `button.msg`, `input` 2px |
| 8d | adv. | `DESIGN.md` hexes for `--info` and `--destructive-soft` light were 1 unit off the render | `DESIGN.md` uses the rendered values #0365AF and #FFE0DC and says the hexes are rendered | Canvas readback of all 20 tokens in both schemes: these two differed, every other token matches |
| 9 | LOW | Without the CDN, rows lost `flex`, margins and gaps | Every Tailwind utility class replaced by hand CSS (`.filters`, `.asked`, `.blocks`, `.go`, `.actor-head`, `.actor-sub`, `.score`, `.nm`, `.room .hash`, `.dead-note`); the CDN stays because the brief asks for it, with the token config | CDN blocked: `window.tailwind` undefined, 0 of 413 element boxes differ at the time (0 of 613 after the round-2 edits); 0 utility classes left; `1280-no-tailwind-light.png` |
| 10 | adv. | Google Fonts and the Tailwind CDN are third-party loads | Kept for the mockup (the brief names the CDN), both non-blocking; after finding 9 the page no longer depends on the CDN at all. `DESIGN.md` keeps the build self-hosted under the R6 CSP | Render identical without the CDN (row 9) |
| 11 | adv. | `role="alert"` banner plus the polite region announced twice | `role="alert"` removed; when the connection changes the banner text goes through the one polite region | Only `#announce` is a live region; Disconnected announces "Disconnected. Event stream lost. … reconnecting every 5 s. All panels current." |
| 12 | adv. | Competence scores derived from bar widths without saying so | Footer: "The competence scores 91, 82 and 0 are the bar widths of that example, which shows no numbers." Superseded on 2026-11-04: the rows are now real ledger output and the footer says so (section "Seat, actor and model labels") | Text present in the render |
| 13 | adv. | Message `details` had no body | Each row is a `button` with `aria-expanded` and `aria-controls` on its text; `DESIGN.md` maps it to a Collapsible trigger whose content is the full body in the build; without scripting the text shows in full. Changed in round 2 (findings 6 and 10): the markup holds plain text and the script makes the button, and `aria-controls` is gone | 44 px closed; Enter → expanded, 92 px, `lang="id"` kept; Space → collapsed, 44 px; no-JS screenshot `360-no-js-light.png` |

## Round 2 audit findings and how each was resolved

Audit: `r3-1-final-antislop-audit-round2.md` (Delivery Gate FAIL: 3 HIGH, 4 LOW, 4 advisory; evidence in
`r3-1-final-audit-round2-evidence/`). The audit was right that my earlier Tab, focus and link checks ran in the full
state only. This round's checks run in every data state and every connection state, both schemes (section
"Click-through" below). The owner settled the audit's two open points on 2026-11-04: seat, actor and model names
must never be confusable, so every name in Needs you and Unanswered says what it is and session ids have one style
across the page; and from 72rem the rail is the left column with Tab following the visual order in every state.

| # | Sev. | Finding | Resolution | Evidence seen after the fix |
| --- | --- | --- | --- | --- |
| 1 | HIGH | From 72rem Competence sat in the left column but came after the right column in the source, so with Competence in error (or timeout) Tab jumped back left | Competence moved into the rail block (`div.rail`, which replaces the `aside`, since a landmark named "Waiting on you" should not hold Competence; each panel is still a named `section`). Source order is now visual order at every width; the `comp` grid area is gone. Consequence, recorded in `DESIGN.md` Layout: below 72rem Competence comes after Unanswered, before the strip. Chosen over keeping the old order with a recorded exception, because the owner's decision asks for visual Tab order in every state | `round2-matrix.js`: 188 Tab walks (47 data and connection states × 1280 and 360 px × 2 schemes), 2,732 stops, 0 order breaks. Timeout at 1280: Retry Needs you @57,295, Unanswered @57,495, Competence @57,695, then Projects @458,235, Floor @458,414, runs @458,593. Competence error: Retry Competence @57,922 before the strip @442,163. `r2-1280-comp-error-light.png`, `r2-1280-timeout-light.png` |
| 2 | HIGH | Retry on Needs you focused `#h-need`, which no rule styled (it sits in `.need-head`, not `.panel-head`), so it got Chromium's default ring, 1.08:1 on the dark card; `main` (skip link target) likewise | Ring rules widened to every region head: `[data-region] h2:focus-visible` (2px `--ring`, offset 2px) and `main:focus-visible` (2px `--ring`, offset −3px); mouse focus draws none | Retry Needs you by keyboard: `h2#h-need`, `:focus-visible` true, `solid 2px oklch(0.82 0.15 80)` dark / `oklch(0.5 0.14 70)` light. Skip link: `main#main`, ring at −3px, both schemes. In the matrix every Retry was pressed by keyboard in every state that shows one: 1,196 programmatic focus checks (skip target, each Retry during load and after, each room link), 0 failures (bar: `:focus-visible`, solid, ≥2px, ring ≥3:1 against the ground it is drawn on). In the recorded sample paths the lowest ring is 5.01:1 light (on the amber strip cell) and 8.05:1 dark. `r2-needs-head-focus-dark.png`, `r2-needs-head-focus-light.png`, `r2-skip-target-focus-dark.png`, `r2-skip-target-focus-light.png` |
| 3 | HIGH | With the Floor not full, "Show agent-orchestrator on the floor" set a hash on a hidden room: nothing scrolled, focus fell to `body` | One handler for every link to a room (`a[href^="#p-"]`: strip cells and this link): Floor not full → prevent the jump, focus the Floor head, scroll it into view | Floor error, loading and empty, by keyboard: focus `h2#h-floor` with the ring, scroll 0 → 298, hash unchanged (dark). Matrix: every room link in every state, 0 failures. `r2-needs-link-floor-error-dark.png` |
| 4 | LOW | With one region in error and the connection live, the top line said "Live … read 12 s ago" | The line adds the failure count: "Live at event 7821, read 12 s ago; 1 of 6 panels failed to read" (likewise after "Last snapshot at event 7821" when disconnected); loading adds nothing. `DESIGN.md` States says so, and adds that Projects and the Floor share `GET /v1/status`, so in the build they share one state; the study control sets them apart only to show each region's copy | Read from the render: floor error → "…; 1 of 6 panels failed to read"; all error → "6 of 6"; disconnected + floor error → "Last snapshot at event 7821; 1 of 6 panels failed to read"; floor loading → no suffix; after Retry Floor → "Live at event 7821, read 12 s ago". `r2-top-line-floor-error-light.png` |
| 5 | LOW | Names in Needs you and Unanswered were bare, and one kind of value (session ids) had two looks | Owner decision 2026-11-04 applied: every name in Needs you and Unanswered carries its word, "Session" or "seat" ("Session claude-2cf7db84 asked seat spec-reviewer in agent-orchestrator."; "Seat project-manager to seat spec-reviewer"; "Session claude-f5529923 to seat project-manager"). The kinds come from the data: `project-manager` and `spec-reviewer` are in anjir's seat list (`anjirlib/core/seat_names.py:24-26`), `claude-…` are session ids. Desks got the same: Seat (or "none"), Session, Model, Seen. Every session id is now Plex Mono in `--info` after the word "Session" (the Unanswered one was Sans 500). Word and name wrap as one unit. `DESIGN.md` "Names" rewritten; Still open 6 closed | Render: 0 seat, session or model names without a word before them (run ids in the Run column and the event number excepted); every session id computes `IBM Plex Mono` in `oklch(0.5 0.14 250)`; every seat name Sans 500. `r2-inbox-labels-360-light.png`, `r2-inbox-labels-360-dark.png`, `r2-desk-labels-1280-light.png` |
| 6 | LOW | Without scripting, the message rows stayed `button`s with `aria-expanded="false"`: two tab stops that did nothing, saying "collapsed" over full text | The markup holds each body as plain text (`p.msg`); the script replaces it with the button, caret and `aria-expanded`. Without scripting there is no button, no tab stop and no ARIA state; the text is shown in full. `.no-js .msg { pointer-events: none }` is gone | Scripting off (new Playwright context): both rows `P`, no `aria-expanded`, `tabIndex` −1, `white-space: normal`, 0 buttons in the trail. With scripting: 44 px closed, Enter → expanded 92 px, Space → collapsed. `r2-360-no-js-messages-light.png` |
| 7 | LOW | Notes claims that did not hold: (a) the HTML comment "placed right from 72rem"; (b) R-32 PASS on "every stop … a 2px ring" and Tab following the visual order; (c) "0 of 413" against "0 of 566" | (a) Comment rewritten ("the left column from 72rem … source order is the visual order (and the Tab order) at every width and in every state"). (b) The R-32 line now rests on the all-state matrix, and the final-audit row 5 says its result was full state only. (c) Every box count now says when it was measured: 413 (first final pass), 566 (label pass), 613 (now; the count grows with the markup) | Grep of the page for "placed right": 0. Gate lines below rewritten from this round's results |
| 8 | adv. | The desk's "Seat: project-manager" was weight 600; `DESIGN.md` says seat names are Sans 500 | The desk's seat name is now a `.nm` span (500) after the word "Seat"; the `.desk .seat` rule (600) is removed | Every seat name after "Seat" computes weight 500 ("none" is 400, `--foreground-2`) |
| 9 | adv. | `DESIGN.md` promised "a visible ring" after Retry without the keyboard limit | `DESIGN.md` States: "with a visible ring for keyboard users (after a mouse click `:focus-visible` is false and no ring shows, as the browser intends)" | Text in `DESIGN.md` |
| 10 | adv. | `aria-controls` on each message button pointed at a span inside the same button | Removed: the button's name is the whole body, so there is nothing separate to control. `DESIGN.md` keeps `aria-controls` for the build, where the content is a separate element | grep: the only `aria-controls` left are the two filter toggles' (`floor-data`, `msg-data`), which point at real regions |
| 11 | adv. | Google Fonts and the Tailwind CDN are third-party loads | Unchanged for the mockup, as the audit advises: both non-blocking, the brief names the CDN, and the page does not need it (0 of 613 boxes move). The build self-hosts and compiles (`DESIGN.md` Type, R6 CSP) | `render-check.js`: `window.tailwind` undefined when blocked, 0 of 613 boxes differ |

Also changed while running this round's checks, not named by the audit:

- **Clear slice did nothing while the slice was empty.** The matrix's "every button changes something" check would
  have counted it as a dead control. It is now `disabled` (dashed edge, `not-allowed`) until the slice holds text; it
  then clears, restores the five rows and returns focus to the input. Checked in every state in which the runs show.
- **Label words drifted from their names at 360 px.** The Unanswered "who" line was a flex row, so "seat" could end
  one line and its name start the next, and `spec-reviewer` broke at its hyphen. The line is plain text now and each
  word and name sit in one inline-block (`.named`). Seen in an earlier capture of `r2-inbox-labels-360-*.png`, since
  overwritten by the fixed one.
- **The local server let Chromium cache the page.** One screenshot run showed the previous markup. The server for
  every result in this section sent `Cache-Control: no-store`, and every check below was rerun after the last edit
  of the page.
- **A helper sat in the evidence folder.** `.design_fix.py`, a string-replacement script from the first final pass,
  was not evidence (R-33: no feature in the page depends on it, and every edit since was made in the source). It was
  moved out to `docs/design/.r3-1-helpers/design_fix.py`, not deleted, since deleting needs the owner's word. In
  round 3 that folder moved into the evidence folder as `r3-1-final-evidence/retired-helpers/design_fix.py`, so no
  helper file sits outside the evidence folder. The
  evidence folder now holds only results and the scripts that produced them; stale screenshots from the label pass
  (labels, `360-no-js-light.png`) were retaken from the current page.

## Round 3 audit findings and owner decisions

Audit: `r3-1-final-antislop-audit-round3.md` (Delivery Gate FAIL on finding 1; LOW findings 2 to 5; advisories 6 to
9; evidence in `r3-1-final-audit-round3-evidence/`). All round-1 and round-2 findings held in that audit. The owner
answered on 2026-11-04: finding 1 is void, and two decisions change the page.

Owner decisions:

1. **Competence leaves the rail.** The rail (left column from 72rem) holds Needs you and Unanswered only; Competence
   is the last panel of the main column, after Recent seat runs. Source order stays the visual and Tab order at every
   width and in every state.
2. **Competence is a score against a baseline.** Per stack and complexity the best model is 100; another model scores
   100 × quality ratio × time ratio^wt × cost ratio^wc; under a mean quality ratio of 0.90 it is "not yet competent"
   and gets no score. Balanced (0.25 / 0.25) is the default view, Urgent (0.4 / 0.1) and Thrifty (0.1 / 0.4) the
   others. The numbers are `score-simulation.txt` (root; 16 calibration runs, all high complexity, python and
   typescript, from `score_sim.py`), the page says they are a simulation on 2 tasks per stack, and low and medium
   complexity say "no data". Actors by the people's names with the model beside them: Opick (Opus), Sonny (Sonnet),
   Haikal (Haiku), Deepak (DeepSeek), the ledger's actor id as secondary text. One row per actor, one column per stack.

| # | Sev. | Finding | Resolution | Evidence seen after the fix |
| --- | --- | --- | --- | --- |
| 1 | HIGH | "The other 6 actors" against `LABEL-BRIEF.md`'s "evidence for 5" | Void (owner): the brief was wrong, the ledger output has 4 actors, so 6 is right. The page keeps "the other 6"; the notes no longer repeat the brief's 5 (sections "Seat, actor and model labels" and "What could not be checked" corrected) | `competence-example.txt`: 4 distinct actors in 10 rows; page meta "4 of 10 actors, simulated scores" |
| 2a | LOW | `ui/src/api-types.ts` "not in the delivery" | The file is in this directory (`ui/src/api-types.ts`, 2.0K, at the repository root, not under `docs/design`); the audit's copy did not have `ui/`. The notes now give the path from the root with line numbers (`:9` competence row, `:34` runs row, `:44` session row) | `ls ui/src`: `api-types.ts` present; line 9 holds `events`, `neutral`, `age_days`; line 44 the session `actor` |
| 2b | LOW | `.r3-1-helpers/design_fix.py` not found | It was in `docs/design/.r3-1-helpers/` here (the audit's copy lacked it). Now moved into the evidence folder, `r3-1-final-evidence/retired-helpers/design_fix.py`, not deleted. The Playwright MCP output folder at the root (`.playwright-mcp/`, console logs and snapshots of the designer's runs) moved likewise to `r3-1-final-evidence/playwright-mcp-output/`. No helper file is left outside the evidence folder | `ls -A docs/design` shows no dot folder; no `.playwright-mcp` at the root |
| 2c | LOW | The first audit's file name | In this directory the first audit is still `docs/design/r3-1-final-antislop-audit.md`; the auditor's copy renamed it `-round1.md`. The intro now says both | `ls docs/design`: `r3-1-final-antislop-audit.md`, `-round2.md`, `-round3.md` |
| 3 | LOW | "mono figures also slashed-zero" not true of `.id`, `.hash`, `.cell dd` | Added `slashed-zero` to `.id`, `.cell .hash`, `.room .hash` and `.cell dd`. Then measured the glyph, which the audit could not: IBM Plex Mono as Google Fonts serves it draws the same dotted zero with or without the feature (pixel comparison, `r3-zero-normal.png`, `r3-zero-slashed.png`), so every zero on the page already looked alike. `DESIGN.md` Type says both | Every Plex Mono element with a 0 computes `slashed-zero` (0 misses); glyph pixels identical with and without |
| 4 | LOW | 371 px of empty card under the runs table | Gone with decision 1: the rail is now the shorter column and only the main column's last panel may grow. The space under the rail is its own ground, and the rail sticks to the top of the window while the main column scrolls (only while it fits the window), so that space carries the wait on your verdict down the page instead of being leftover | Runs panel bottom minus table bottom: 0 px at 1280. Rail 615 px, main column 1,998 px; scrolled to 1,200 the rail's top is at 0 (sticky) at 1280 × 900 and 1440 × 900; at 1280 × 600 (rail taller than the window) it is static; below 72rem static. `r3-1280-light-scrolled.png` |
| 5 | LOW | "read 12 s ago" with every panel failed | With all six failed the line drops it: "Live at event 7821; 6 of 6 panels failed to read" | Read from the render; one failed: "Live at event 7821, read 12 s ago; 1 of 6 panels failed to read"; disconnected and all failed: "Last snapshot at event 7821; 6 of 6 panels failed to read". `r3-top-line-all-error-light.png` |
| 6 | adv. | Inbox name kind inferred from its shape | Unchanged in the mockup; Still open 6 (the build takes the kind from the inbox record) | |
| 7 | adv. | "tier" and "declared" read as a contradiction | The ledger rows now sit in a closed disclosure under the score table with the column heads "Task tier" and "Declared tier"; the main table no longer mentions tiers | `r3-competence-1280-light-balanced.png` (rows open) |
| 8 | adv. | Strip 1,800 to 2,100 px down a phone | Gone with decision 1: at 360 px the strip starts at 951 px, right after Unanswered (it was 1,802 to 2,123) | Tab sample at 360: first strip cell @17,951 |
| 9 | adv. | Third-party loads | Unchanged for the mockup; the page does not need the CDN (0 of 613 boxes move) | |

Competence, as built:

- **Head:** "Competence", meta "4 of 10 actors, simulated scores".
- **Weighting:** a three-way radio group like the scheme switch (Balanced, Urgent, Thrifty), Balanced checked, kept in
  the URL as `profile`, with the weights written beside it ("Balanced weighting: time 0.25, cost 0.25"). A change
  rewrites the five scores that depend on it and announces the new weighting through the page's one live region.
  Without scripting the control is hidden and the table shows Balanced, which the line beside it says.
- **Table:** caption "High complexity. The best model per stack is the baseline, 100; higher is better."; column
  heads "Actor (model)", "python", "typescript"; rows in a fixed order (Opick, Sonny, Haikal, Deepak), so a change of
  weighting never reorders them. Opick shows 100 with "baseline" under it in both stacks; Haikal in typescript shows
  "not yet competent" with "quality ratio 0.75" under it. Scores are Plex Mono at `lg`, ink, not cool: they are a
  simulation, not a ledger measurement. Under 40rem of panel width the table restacks into records like the runs
  table.
- **Values,** checked against `score-simulation.txt` in the render: Balanced 127 / 130, 149 / not yet, 124 / 126;
  Urgent 122 / 127, 125 / not yet, 94 / 99; Thrifty 133 / 133, 178 / not yet, 164 / 160 (Sonny, Haikal, Deepak;
  python / typescript).
- **Notes:** "Low and medium complexity: no data."; the simulation sentence with the formula; "The other 6 actors
  this install ships have no evidence in the ledger yet."
- **Ledger rows** (closed `details`, "Ledger rows for these 4 actors (10)"): the ten rows of `competence-example.txt`
  with Actor id, Stack, Task tier, Declared tier; the status, `unproven` in all ten, said once in the caption with the
  sync line. Kept because the label brief asked for `declared` beside the status; collapsed because the owner reads
  the scores. The weighted fail fraction is not shown.
- **Names:** the person's name (Sans 500, ink) and the short model name (Plex Mono, ink) in parentheses; "actor id
  code-writer-budget" as the second line, so the actor of a run can be found here.

Also found and fixed by my own checks this round:

- **"not yet competent" could not wrap** at 200% text (`.tbl .r` is `nowrap`), pushing the surface's scroll width
  99 px past its box at 320 px (79 at 360, 44 at 1280). Score cells now wrap.
- **Table captions collapsed to a narrow column** in restacked tables (also the runs table's "Newest first"): the
  caption kept `display: table-caption`. Restacked captions are blocks now.
- **A 2 px overflow of the `unproven` chips** in the ledger rows at 320 px and 200% text, seen only with the real
  fonts. The Status column went: one status for all ten rows is said once in the caption.
- **My own first checks ran with blocked fonts.** The Tab matrix blocks Google Fonts and the CDN with `page.route`
  on the browser tab, and those routes outlived the script, so the first run of `round3-checks.js` measured fallback
  fonts and compared "no CDN" with "no CDN". The script now clears the routes and asserts that Plex Sans, Plex Mono
  and Tailwind are loaded; every layout, contrast and no-CDN number in these notes is from that run.

## Earlier audit findings and how each was resolved

### Claude set (`r3-1-antislop-audit.md`), shared and C-specific

| # | Finding | Resolution |
| --- | --- | --- |
| S1 / C1 | Retry did nothing | Retry reloads only its region: loading state for 0.7 s, then full, focus to the region head (or the region itself for Projects, final finding 2), filters and counts re-rendered. Clicked for all six regions. |
| S2 / C2 | Missing empty and error states (Needs you, Unanswered, floor, strip, runs) | Every region has full, loading, empty and error. Needs you empty is a designed reading: "0 waiting" in neutral ink plus "Nothing waits on your verdict. Pending verdict requests and open blocks appear here." |
| S3 / C3 | Silent skeletons | Region gets `aria-busy="true"` and a visible line "Loading <noun> from the ledger."; skeleton is `aria-hidden`. |
| S4 / C4 | Message rows 21 px | Message rows are 44 px buttons (measured 44 closed, 92 open). |
| S5 / C5 | Render-blocking Tailwind CDN in `<head>` | Script is `defer`, pinned to 3.4.17, configured in `onload`; Google Fonts load with `media="print"` swap and a `noscript` fallback. Mockup only: the build compiles Tailwind and self-hosts Plex. |
| S6 / C6 | No `:active` on strip cells, room and message summaries | Every control has an active state with a shape cue: 1px press on buttons, inset top edge in `--input` on cells, summaries, message rows, segments and selects. |
| S7 / C7 | No dials or Design Read | Declared in the stamp and in `DESIGN.md`. |
| S8 / C10 | Control borders 2.38 / 2.10 | `--input` edge token: 4.66 / 4.49 on panels, ≥3.61 on every ground a control sits on. |
| S9 / C12 | Counts disagree; static note | Per-room dead counts 5 + 1 + 2, plus 6 the example does not place in a project, counted once at Floor level (final finding 6b): 14. Every count and note is driven by the filter; tested. |
| S10 | Skeleton pulse loops | Skeletons are still (MOTION 1). |
| S11 | `overflow-x: clip` could hide a leak | Kept (Hallmark Floor 4); measured with it removed, and clipped content checked inside every clipping container, at 100% and 200% text (final finding 3). |
| S12 | Lucide icons | Removed. The caret and the check mark are drawn in CSS; the banner is text first. |
| C8 | Focus ring under neighbouring strip cells | Strip cells, room summaries and a region that takes focus use `outline-offset: -3px`; buttons, links and inputs inside panel padding keep +2px, where nothing paints over them. `focus-strip-cell.png`. |
| C9 | Pressed state by colour alone (1.82:1 light) | Pressed filter: amber fill plus a dark `--primary-foreground` edge (18.12:1 on the panel in light) plus a drawn check mark; dark fill is 10.00:1. Labels stay fixed. |
| C11 | Full-width "5 more" cell broke the bento reason | Rooms span two tracks only when they hold three desks or more and two tracks fit; the aggregate takes one track and the grid ends ragged. Strip uses a wrapping row. |
| C13 | Cool blue spread over ages | Cool is for ids, run ids and the event number only (the meters went in round 3); ages are muted text. |
| C14 | Large mono figure | Kept, reason written (the reading is a measured value). |
| C15 | `class="fill"` without a rule | Gone. |

### Sol set (`r3-1-sol-antislop-audit.md`)

| # | Finding | Resolution |
| --- | --- | --- |
| S1 / A2 / B3 / C3 | PASS claimed on artifacts not in the delivery; Retry overstated | Evidence ships beside the page (`r3-1-final-evidence/`), including the scripts that produced it. |
| S2 / A3 / B4 / C4 | Toggles stayed disabled after Retry | Retry calls the full render; after retrying all six from timeout both toggles are enabled, counts read 14 and 31, Data state is Full and the URL is clean. |
| S3 / A4 / B5 / C5 | Hover and boundaries under 3:1 | Every hover has a non-colour cue: underline on buttons, cells, summaries, message rows and segments; an inset bottom edge on selects and the input (final finding 4). Control edges use `--input` (≥3.61). |
| S4 | `overflow-x: clip` | As Claude S11. |
| S5 / A5 / B7 / C7 | Indonesian quote without `lang` | `<span lang="id">` around the quoted words. |
| S6 / A6 / B8 / C8 | `aria-pressed` with a changing label | Fixed labels with `aria-pressed`; the count is the only text that changes. The scheme control is a radio group. |
| S7 / A7 / B9 / C9 | 14 hidden, 8 accounted for | 5 + 1 + 2 + 6 unplaced = 14, as above. |
| S8 | Render-blocking fonts, unpinned CDN | Fonts non-blocking, CDN pinned, as above. |
| S9 | "X, not Y" lines | None in the page copy. |
| S10 | Six live regions announce at once | One polite live region, `#announce`, for region summaries and connection banners alike (final finding 11). |
| A1 / B2 | Verdict disclosure hover equal to its fill | The waiting project cell keeps its amber ground on hover and gets the underline. |
| B1 | Room summaries without hover | Room summaries hover to `--secondary` plus an underlined name. |
| A8 | Weak identity under the swap test | The page carries C's identity: the amber reading, the seam-cut surface, the amber/cool split. |
| B6 / C6 | Meta description named another direction | Unique `<title>` and description for this page. |
| C1 | Apricot bound to the section, not the wait | `data-waiting` is true only while Needs you is full and pending; its loading, empty and error states are neutral. |
| C2 | Focal point fell below the Floor on phones | Rail first in the source: on a phone the order is top panel, Needs you, Unanswered, strip, Floor, runs, Competence (Competence moved into the rail in round 2, and to the end of the main column in round 3, owner decision 1). |

## Click-through (R-35), round 3

Playwright Chromium (MCP), page served from `docs/design` on `127.0.0.1:8762` with `Cache-Control: no-store`.
Scripts: `r3-1-final-evidence/round3-matrix.js` (round 2's matrix plus widths, a 200% text switch and the weighting
radios) and `round3-checks.js` (layout, rail, Competence, top line, zero, no CDN, contrast, reduced motion,
screenshots). Log: `r3-1-final-evidence/click-through.md`, section "Round 3". Every result below is from after the
last edit of the page, except where a line says the run came before the ledger-rows edit (that edit removed one
table column and no control).

**Tab, focus and "every control does something", 47 data and connection states** (full; loading, empty, error on all
regions and on each of the six; under Live and Disconnected; plus No token, Wrong token, Timeout):

| Widths | Text | Schemes | Walks | Stops | Order breaks | Ring fails | Programmatic focus checks | Activations |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 1280, 360 | 100% | light, dark | 188 | 2,988 | 0 | 0 | 1,196, 0 fails | 2,250, 0 without effect |
| 768, 1024, 1440 | 100% | light, dark | 282 | 4,482 | 0 | 0 | 1,794, 0 fails | not run (same controls) |
| 1280, 360 | 200% | light | 94 | 1,494 | 0 | 0 | 598, 0 fails | not run |

The light 1280 / 360 Live run was repeated after the last edit (732 stops, 284 checks, 546 activations, all clean;
the table counts it once). The other runs came before the last two CSS edits (score cells wrap, restacked captions are blocks) and
the ledger-rows edit; none of those touches a control or the order. Sample Tab path at 1280, full: skip link, Light,
the two filters, the Needs you link, the two message rows (rail), the five strip cells, five room summaries, the
slice input, the Balanced radio, the ledger summary (main column), Study controls. With Competence in error its Retry
is the last stop of the main column (@458,1704), after the slice input. Fonts and the CDN are blocked in the matrix
for speed.

**`round3-checks.js`, real fonts and CDN asserted loaded (Plex Sans, Plex Mono, Tailwind):**

- Layout: 208 runs (2 schemes × 8 states incl. Thrifty and slice "zz" × 7 widths 320 to 1920 at 100% and 6 widths
  320 to 1440 at 200%, every disclosure open, both filters on): 0 px document overflow, 0 clipped elements, 0 scroll
  overflow inside a clipping box.
- Targets at 360: none under 44 px (weighting radios and the ledger summary included).
- Rail: sticky at 1280 × 900 and 1440 × 900 (top 0 after scrolling 1,200 px, also with old messages listed, 717 px
  tall); static at 1280 × 600 where it is taller than the window, and below 72rem. Runs panel: 0 px under the table.
  Order: rail `needs, messages`; main `projects, floor, runs, competence`.
- Competence: the three weightings from the URL and by click give the values listed above; the URL gets
  `profile=urgent`; the live region says "Competence scores, Urgent weighting: time 0.4, cost 0.1."; at 360 the
  table restacks (rows as grids, head hidden, cells labelled "python" and "typescript").
- Top line: full "Live at event 7821, read 12 s ago"; all error "Live at event 7821; 6 of 6 panels failed to read";
  Floor error "…, read 12 s ago; 1 of 6 panels failed to read"; loading "Live at event 7821, read 12 s ago";
  disconnected and all error "Last snapshot at event 7821; 6 of 6 panels failed to read"; timeout "Nothing read yet".
- Zero: every Plex Mono element holding a 0 computes `slashed-zero`; the glyph is the same with and without.
- No CDN: `window.tailwind` undefined, 0 of 613 element boxes differ.
- Text contrast (10 states incl. Urgent and Thrifty, every disclosure open, hover on 9 control types): 25 pairs per
  scheme, none under its bar; lowest 4.94 light (id on the seated desk), 5.44 dark; Anti Slop `contrast-check.py` on
  the four lowest: 4.94, 4.98, 5.44, 5.27, all PASS.
- Reduced motion: 0 elements with a transition. Scripting off (new context): the weighting control hidden, the line
  says "Balanced weighting: time 0.25, cost 0.25", the Balanced scores shown, the ledger disclosure works natively,
  0 message buttons, the rail does not stick.
- Console with the real assets: 0 errors, Tailwind's own CDN warning.

Screenshots (round 3): `r3-1280-light-full.png`, `r3-1280-dark-full.png`, `r3-1440-light-full.png`,
`r3-1024-dark-full.png`, `r3-768-light-full.png`, `r3-360-light-full.png`, `r3-360-dark-full.png`,
`r3-1280-light-error-all.png`, `r3-1280-dark-empty-all.png`, `r3-1280-dark-timeout.png`, `r3-1280-light-scrolled.png`
(rail stuck beside Competence), `r3-competence-1280-light-balanced.png`, `r3-competence-1280-dark-thrifty.png`,
`r3-competence-360-light-urgent.png`, `r3-competence-360-text200-light.png`, `r3-competence-360-no-js-light.png`,
`r3-focus-profile-dark.png`, `r3-focus-ledger-summary-dark.png`, `r3-top-line-all-error-light.png`,
`r3-zero-normal.png`, `r3-zero-slashed.png`. The screenshots without the `r3-` prefix are from round 2 and earlier
and show Competence in the rail.

## Click-through (R-35), round 2 (kept for the record)

Playwright Chromium, page served from `127.0.0.1:8761` with `Cache-Control: no-store`, Tailwind CDN reachable unless
noted. Full log: `r3-1-final-evidence/click-through.md` (section "Round 2"). These results describe the page as it was
after round 2.

**All states (`round2-matrix.js`).** Every data state (full; loading, empty and error, each on all regions and on
each of the six regions alone) under Live and Disconnected, plus No token, Wrong token and Timeout: 47 states, each
at 1280 and 360 px, each in Light and Dark. In each:

- Tab from the top of a fresh load to the end: the stops must run skip link, top panel, rail top to bottom, main
  column top to bottom, footer, and within a column top to bottom (left to right on one row). 188 walks, 2,732
  stops, 0 out of order.
- Every stop: `:focus-visible`, a solid outline ≥2px, ring ≥3:1 against the ground it is drawn on. 0 failures.
- Programmatic focus: the skip link lands on `main` with the ring; every Retry, pressed by keyboard, puts focus on its
  region head (the `nav` for Projects) with the ring, in view, during the load and after it; every link to a room
  opens the room in view, or, with the Floor not full, focuses the Floor head with the ring. 1,196 checks, 0 failures.
- Every control does something: each Tab stop activated by keyboard (Enter, typing into the slice), each scheme
  radio clicked, each study select changed, Clear slice tried empty (disabled) and with text (clears, five rows,
  focus to the input); a control passes when the URL, scroll, theme, pressed or expanded state, open rooms or a
  region's `aria-busy` changes. 1,930 activations, 0 with no effect.
- Fonts and CDN are blocked in this script for speed; order, focus and behaviour do not depend on them. Everything
  else below ran with them.

**Other runs (`click-through.js`, `layout-check.js`, `render-check.js`, `round2-shots.js`), after the last edit:**

- Each round-2 finding reproduced as in the round-2 table above.
- Each final-audit finding reproduced as in the table above.
- Scheme: Dark, Light and System set (or clear) `data-theme`, the `scheme` URL parameter and localStorage.
- Dead filter: room notes "5 / 1 / 2 dead listed below", unplaced line, URL `dead=1`, note "0 dead sessions"; label
  stays "Show dead over 7 d 14"; off reverses. Message filter likewise ("31 older counted below").
- Message rows: 44 px, expand on Enter and Space, `aria-expanded` follows; without scripting they are text.
- Strip "5 more projects" opens its room; with the Floor not full, a strip link or the Needs you link focuses the
  Floor head instead.
- Data state Loading, Empty, Error on every region, with the expected texts, `aria-busy`, neutral Needs you and
  filter counts ("…" while loading or failed, 0 when empty).
- Connection: Disconnected keeps the data and announces the banner; No token and Wrong token give a reason in every
  region and no Retry; Timeout keeps its banner until all six Retry buttons have restored their regions.
- Slice "zz" shows its empty result and updates the URL; Clear slice restores five rows and focuses the input.
- Keyboard: as the matrix above, in every state.
- Layout: 0 px document overflow (clip removed, everything open) at 320 to 1920 px in both schemes; no clipped
  content at 100% text at nine widths or at 200% text at five widths; every target ≥44 px at 360 px.
- Scripting off: full text, message bodies are text with no tab stop, no dead controls shown. Reduced motion
  (emulated, dark): no element computes a transition longer than 0 s.
- No-CDN render: 0 of 613 element boxes differ. Rendered text contrast: 25 pairs per scheme, none under its bar,
  lowest 4.94 light, 5.44 dark (unchanged).
- Console: no errors; Tailwind's own "should not be used in production" warning. (In the matrix runs the console
  also shows the font and CDN requests the script itself blocked.)

Screenshots: `1280-light-full.png`, `1280-dark-full.png`, `360-light-full.png`, `360-dark-full.png`,
`1280-empty-all-light.png`, `1280-loading-all-dark.png`, `1280-error-floor-dark.png`, `1280-disconnected-light.png`,
`1280-no-token-dark.png`, `1280-filters-on-light.png`, `1280-no-tailwind-light.png`, `focus-strip-cell.png`,
`scheme-focus-hover-light.png`, `select-hover-light.png`, `retry-projects-loading-focus-light.png`,
`retry-projects-after-light.png`, `timeout-one-retry-light.png`, `360-text200-light.png`, `360-no-js-light.png`;
for the labels, `labels-runs-1280-light.png`, `labels-runs-1280-dark.png`, `labels-competence-1280-light.png`,
`labels-competence-1280-dark.png`, `labels-desks-1280-light.png`, `labels-runs-row-360-light.png`,
`labels-runs-refused-360-light.png`; for round 2, `r2-needs-head-focus-light.png`, `r2-needs-head-focus-dark.png`,
`r2-skip-target-focus-light.png`, `r2-skip-target-focus-dark.png`, `r2-1280-comp-error-light.png`,
`r2-1280-timeout-light.png`, `r2-needs-link-floor-error-dark.png`, `r2-top-line-floor-error-light.png`,
`r2-inbox-labels-360-light.png`, `r2-inbox-labels-360-dark.png`, `r2-desk-labels-1280-light.png`,
`r2-360-no-js-messages-light.png`. These were retaken after the round-2 edits and show the page as it was then.
In round 3 `click-through.js`, `layout-check.js`, `render-check.js`, `round2-matrix.js` and `round2-shots.js` were not
rerun: `round3-matrix.js` and `round3-checks.js` cover what they measured that the round-3 changes could affect, and
the exact filter, scheme and message-row texts were checked only as "changes something" by the matrix.

## Sloplint

`node scripts/sloplint.mjs docs/design/r3-1-final.html --scope app --genre modern-minimal --render` from the Hallmark
directory, rerun in round 3 after the last edit (output in `r3-1-final-evidence/sloplint.txt`):

```
DISMISSED 41 :166 dark surface (L 21%) on .surface > *, .col > *, .body > * sets no text colour
DISMISSED 41 :167 dark surface (L 31%) on .col sets no text colour
DISMISSED 49 :424 long clickable label "Show agent-orchestrator on the floor" without nowrap
DISMISSED F4 :401 two filled buttons side by side in the hero: "Show dead over 7 d …" and "Show messages over …"
sloplint: 0 FAIL, 0 WARN, 4 DISMISSED across 1 file(s).
render tier not run: no puppeteer-core found locally, globally or via HALLMARK_PUPPETEER
```

Same four dismissals as round 2, at new line numbers; the Competence panel added no finding. The round-1 run
listed two more rule-49 lines on the filter toggles; sloplint does not report why they went. Rule 49 asks for `nowrap` on long labels. That `nowrap` is what clipped the toggles at 200% text (final finding 3),
so it is dismissed in the stamp with that reason: at 100% text the labels sit on one line from 360 px (at 320 px the
floor link takes two lines, measured 44 px). The render tier needs `puppeteer-core`, which is not installed and was
not installed; the Playwright scripts cover what it would screenshot.

**Hallmark finish review, round 3** (`gates.md` § 6; a subagent with no inherited transcript read `review-finish.md`
itself and got the page, the round-3 screenshots, the stamp's theme line, `console.md` and its picture and `gates.md`
§ 4; no hero review exists for this app screen). First word: `fix`, 8 findings, scored against recaptures:

| # | Finding | Outcome |
| --- | --- | --- |
| 1 | The score table marks no best score per stack; rows could sort by the weighting | Answered, not changed: the owner asked for a short table, one row per actor; a fixed row order means a change of weighting never moves a row, and 100 = baseline already reads above or below. Left as Still open 9 for the owner |
| 2 | Prose lines too long (Competence notes about 110 characters, footer about 180) | Resolved: `max-width: 75ch` on the notes and footer paragraphs (`r3-competence-1280-light-balanced.png`) |
| 3 | At 768 px run ids and model names break mid-token (`r-` / `967589633`) | Answered, not changed: the cells wrap on purpose so 200% text never clips (round-1 finding 3); the runs table was outside this round. Still open 10 |
| 4 | "The verdict this project asked for heads Needs you." reads garbled | Resolved: "Its verdict request is the one in Needs you." |
| 5 | About 500 px between the actor names and the scores at 1440 | Resolved: the score table is capped at 42rem, scores next to their names |
| 6 | Checked segments use an ink fill, not the theme's cool tint | Answered, not changed: `DESIGN.md` fixes the checked segment (ink fill, `--card` text) and three audits passed it; cool is reserved for what the ledger measured |
| 7 | A stray vertical seam in the refused row | Not reproduced: no cell has a border, all five cells compute the same fill; a crop at full size shows none (`r3-refused-row-dark.png`). Likely a downscaling artefact |
| 8 | Example disclaimers and file names in panel copy | Partly resolved: the file names left the Competence notes for the footer. The "in this example" counts stay: they keep the mockup honest about what it does not show (R-38) |

Gap the reviewer named: the stamp's theme line did not say the faces are IBM Plex by the owner's choice; it does now.
Outcome in the stamp: `finish-review: subagent (round 3) · fix · 8 findings · 4 resolved · 1 not reproduced · 3 answered`.

## Contrast, both schemes

Two measurements (`r3-1-final-evidence/contrast.md`): the token pairs through Anti Slop's `contrast-check.py`
(`contrast.py`), and a rendered walk of every visible text node in 8 states × 2 schemes plus hover on 8 control
types (`render-check.js`, canvas readback, so the browser's own OKLCH conversion).

| Pair | Light | Dark |
| --- | --- | --- |
| foreground on background / card / secondary | 16.67 / 17.74 / 15.26 | 16.53 / 15.32 / 17.37 |
| foreground-2 on card / secondary | 13.06 / 11.24 | 10.49 / 11.89 |
| muted on background / card / secondary | 6.73 / 7.16 / 6.16 | 7.42 / 6.88 / 7.80 |
| muted on warning-soft / info-soft / destructive-soft | 6.06 / 6.11 / 5.98 | 5.53 / 5.44 / 6.37 |
| info (ids) on card / secondary / info-soft | 5.78 / 4.98 / 4.93 (4.94 rendered) | 8.64 / 9.80 / 6.83 |
| foreground on warning-soft / info-soft / destructive-soft / success-soft | 15.01 / 15.13 / 14.82 / 15.22 | 12.33 / 12.12 / 14.19 / 13.86 |
| success on success-soft | 5.53 | 7.88 |
| destructive on destructive-soft / card | 5.24 (5.27 rendered) / 6.27 | 5.70 / 6.15 |
| primary-foreground on primary (pressed, skip link) | 9.93 | 10.68 |
| warning on card (the reading, large) | 4.98 | 10.00 |
| selection: card on foreground | 17.74 | 15.32 |
| NT input edge on card / background / secondary (also the select and input hover edge) / warning-soft | 4.66 / 4.38 / 4.01 / 3.94 | 4.49 / 4.84 / 5.09 / 3.61 |
| NT ring on card (incl. the Projects region) / background / secondary | 5.92 / 5.56 / 5.09 | 10.00 / 10.79 / 11.34 |
| NT ring on warning-soft / info-soft / destructive-soft | 5.01 / 5.05 / 4.94 | 8.05 / 7.91 / 9.27 |
| NT pressed: fill vs panel / edge vs panel | 1.82 / 18.12 | 10.00 / 1.07 |
| NT seams, structural: border / border-strong on card | 1.42 / 2.38 | 1.35 / 2.10 |

Rendered walk: 25 distinct text pairs per scheme, none under its bar; lowest 4.94 light (the id on the seated desk)
and 5.44 dark (notes on the seated desk). The pressed filter always has one boundary above 3:1 and a check mark at
9.93 / 10.68. The seams are not control boundaries.

## Anti Slop Delivery Gate

Antislop active: during (session override; the request names its "during" mode). Rerun after the round-3 changes and
the finish-review fixes; every line rests on results from after the last edit of the page unless it says otherwise.

### Block 1, Hard Gate: all no

| Item | Result and evidence |
| --- | --- |
| R-02 | PASS: search for U+2014, U+2013 and ` -- ` in the page and `DESIGN.md`: 0 hits. |
| R-03 | PASS: 208 layout runs with the real fonts (2 schemes × 8 states × 320 to 1920 px at 100% and 320 to 1440 px at 200% text, every disclosure open, both filters on): 0 px document overflow, 0 clipped elements, 0 scroll overflow inside a clipping box; targets ≥44 px at 360. |
| R-17 | PASS: every figure comes from `r3-1-mockup.html`, the owner's notes of 2026-11-04 (run actor and model, the 10 actors the install ships, the people's names, the score rule and weightings), `competence-example.txt` (ledger rows, sync line) or `score-simulation.txt` (every competence score, quality ratio 0.75, "16 calibration runs", "2 tasks per stack"), or is arithmetic on them, and says so where derived (6 = 14 − 8, counted unplaced; 6 = 10 − 4 actors in the ledger output). The scores are labelled a simulation on the page. |
| R-18 | PASS: no testimonials. |
| R-23 | PASS: no logo, avatar or invented asset; the wordmark is text. |
| R-24 | PASS: every `href` targets an existing id (`#main`, `#p-anjir`, `#p-ao`, `#p-ui5`, `#p-abap`, `#p-more`); clicked. |
| R-25 | PASS: rendered walk with the real fonts, 10 states (each weighting included), every disclosure open, hover on 9 control types: 25 pairs per scheme, lowest 4.94:1 light, 5.44:1 dark; the reading 4.98:1 at 48 to 72 px; `contrast-check.py` agrees on the four lowest. |
| R-26 | PASS: in all 47 data and connection states, both schemes, at 1280 (activation width), every link, button, radio and select was activated and changed something (2,250 activations, 0 without effect, `round3-matrix.js`), the three weightings included; the ledger summary opens its rows; Clear slice is disabled while there is nothing to clear. |
| R-27 | PASS: six regions × four states, plus four connection states, each with cause and next step, Competence included in its new place; the top line says how many panels failed and, with all six failed, no longer claims a read time (round-3 finding 5). |
| R-28 | PASS: no FAQ. |
| R-32 | PASS: Tab follows the visual order in all 47 data and connection states at 360, 768, 1024, 1280 and 1440 px in both schemes, and at 360 and 1280 px with 200% text in light (564 walks, 8,964 stops, 0 out of order; Competence last in the main column, owner decision 2026-11-04); every stop and every programmatic focus target (skip link target `main`, each region head or the Projects `nav` after a keyboard Retry, the Floor head from a room link) shows a solid 2px ring ≥3:1 (3,588 programmatic checks, 0 failures; `r3-focus-profile-dark.png`, `r3-focus-ledger-summary-dark.png`); Enter, Space and the arrow keys (weighting radios) work; the `outline: none` rules (`[data-region] h2:focus`, `main:focus`, `[data-region][tabindex="-1"]:focus`) drop only the non-keyboard ring and each has a `:focus-visible` replacement. |
| R-33 | PASS: all behaviour is in the page, edited in the source; the evidence scripts only read and screenshot. The old string-replace helper sits retired in `r3-1-final-evidence/retired-helpers/`, and nothing in the page depends on it. |
| R-34 | PASS: both schemes rendered and screenshotted at five widths, text contrast and every focus ring measured in both, System follows the OS. |
| R-35 | PASS: rendered and clicked in Chromium after the last edit (light, 1280 and 360, every state; the other matrix runs before the last CSS-only edits, see Click-through), the server sending `no-store`; real fonts and Tailwind asserted loaded for every layout, contrast and no-CDN number; console with the real assets: 0 errors, Tailwind's CDN warning. |
| R-36 | PASS: no claims; no performance number reported. The scores are said to be a simulation. |
| R-37 | PASS: direction is choice 8b, `DESIGN.md` and the Design Read; layout, naming and the score rule are the owner's decisions of 2026-11-04, recorded in `DESIGN.md` Layout, Names and "Competence scores". |
| R-38 | PASS: provenance in the footer (mockup, owner's notes, simulation file, ledger output); absent things say they are absent ("no actor recorded", "not yet competent", "no data" for low and medium complexity, "the other 6 actors … have no evidence"). |
| R-39 | PASS: `cursor: pointer` on every enabled control including the scheme and weighting labels and the ledger summary; hover, active and disabled with non-colour cues on every control, selects and input included; native controls, accessible names (Retry per region, message rows with `aria-expanded`, which exists only once the script makes them buttons, so no ARIA state contradicts the text without scripting), visible labels, `lang`, unique title, landmarks, one `h1`, `h2` below it, zoom not blocked, reduced motion stops every transition. |
| R-40 | PASS: no media; the CDN script is `defer` and no longer needed for layout; fonts non-blocking; nothing measured is claimed. |

### Block 2, Purpose-Gate: all no

| Item | Reason written |
| --- | --- |
| R-01 | No gradient or glow; amber and cool each carry one meaning (`DESIGN.md`, Colour use); caret and selection neutral. |
| R-04 | No icon library; the caret marks a disclosure and the check mark a pressed filter, both drawn in CSS. |
| R-06 | Large mono only for the reading, a measured value; Plex per choice 8; no tracked capitals; no mono on copy that only names things. |
| R-07 | No background pattern. |
| R-08 | No arrows. |
| R-09 | Chips carry real state only (live, pending, stale, exit 0, refused, proven, unproven, gate pass). |
| R-10, R-12, R-13 | No glass, no shadow (the seams and inset edges are 1 to 3px lines, not elevation), no glow. |
| R-14 | Strip cells repeat the same four figures because they are compared side by side (choice 3); the waiting project is marked by its amber ground. |
| R-19 | MOTION 1: colour and caret transitions on state change only; no loop; reduced motion stops them. |
| R-22 | No illustration. |

### Block 3, Liveliness: all yes

Dials declared (2/2/1) and held; one focal point per screen (the reading, at the head of the left rail on wide screens,
kept on screen by the sticky rail while the main column scrolls, and first on a phone); structural whitespace inside
one surface, seams instead of gaps, and no empty card under the runs (round-3 finding 4); the space under the rail
is the rail's own ground while it is pinned; one accent (amber, only on
what waits; caret and selection no longer leak it); identity motif (the seam-cut console with the amber reading and
amber/cool split); Design Read declared before the build.

### Block 4, Craftsmanship and Quality Locks: all no

C-1 every decision has a reason in `DESIGN.md`, and the page and `DESIGN.md` agree (caret, selection, footer type,
hover, cursor, layout, hexes, the Tab order, every focus target's ring, the live line, the names and their weights,
the zero, the radii, the Competence panel and its score rule).
C-2 no dead control: the matrix activated every control in every state; without scripting the message bodies are
text, not controls. C-3 every region is a binding r3-1 choice. C-4 states, connections, schemes, widths, 200% text,
keyboard in every state, no scripting and no CDN tested; the top line never reads a bare "Live" while a panel failed. C-5 nothing
fabricated: the three unsourced values are gone or labelled, the scores are a labelled simulation, and every claim in
these notes about a file names a path that exists here (round-3 finding 2). R-05: the bento is used only because rooms
differ in size, the page is not a sidebar-stat-chart template. R-11 radii 10/6/5/4/3, no pills. R-15 no generic CTA. R-16 no
buzzwords. R-20 the swap test holds through the reading and the two-meaning colour. R-21 System default with a working
Light/Dark choice. R-29 one neutral family, amber, cool, plus result green/red. R-30 not modelled on a named product.
R-31 reasons written.

Supplements: UI, Human (contrast, keyboard, focus, states, 200% text), Layoutmobile and Copywriting checklists walked;
all yes. The top panel is not a navigation bar, so there is no mobile menu; its controls wrap.

**Gate: PASS** on this run. It is my own measurement after the round-3 changes, plus Hallmark's fresh-context finish
review; no fourth independent audit has been run. Each audit so far found something my own checks had missed, and this
round my own first check measured with blocked fonts until I caught it, so another independent read of the new
Competence panel is worth having.

## What could not be checked

- Hallmark's render tier (needs `puppeteer-core`, not installed by rule). The finish review ran on Playwright
  screenshots instead of render-tier ones.
- The scores themselves: the page shows `score-simulation.txt` as given. I did not rerun `score_sim.py` (it reads run
  logs in `/Users/user/work/cal-r3/runs`, outside this directory) and did not recompute the ratios.
- The mapping of people's names to ledger actors (Opick = `opus`, Sonny = `code-writer-high`, Haikal =
  `code-writer-low`, Deepak = `code-writer-budget`) joins the owner's names with the model each actor runs in
  `competence-example.txt`; it rests on that file and the owner's note, not on an actor record.
- Dark scheme at 200% text: layout and clipping were measured, the Tab walk was not (Tab order does not depend on
  the scheme; the light 200% walk ran).
- The exact texts of the filters, scheme switch and message rows after round 2's scripts: in round 3 they were checked
  only as "the control changes something" by the matrix, since round 3 did not touch them.
- Screen readers (VoiceOver, NVDA): the single live region, the message rows' `aria-expanded` and the Projects region
  focus are checked in the DOM, not heard.
- Firefox and Safari: only Chromium was used. The scheme segment uses `:has()`, the runs table and the room span use
  container queries; both are in current versions of all three, but were not run there.
- Real browser zoom, a physical phone and the on-screen keyboard: 200% was tested as root `font-size: 200%`.
- The `noscript` note on screen: with scripting disabled through Playwright the inline script did not run (the
  `no-js` class stayed, messages showed in full, controls hid), but Chromium's emulation still hides `noscript`
  content, so the note was confirmed in the DOM only.
- Forced-colours / high-contrast mode, and Lighthouse or field Web Vitals: not run, no claim made.
- The claude.ai artifact named in r3-1 choice 8: not reachable from here; data checked against `r3-1-mockup.html`.
- Session, seat, actor and model labels: whether the owner now reads the names without guessing is a reading test
  with a person, not run; likewise whether the owner reads the score table as intended. The runs' actor and model were taken from the owner's note
  (`LABEL-BRIEF.md`); no ledger run record was read.
- That `spec-reviewer` and `project-manager` in the inbox are the seats of those names, and not session aliases that
  happen to match, rests on anjir's seat list and the owner's "(session, seat)"; the inbox records behind the example
  were not read.
- How a screen reader announces the `dl` inside a table cell (Seat, Actor, Model), the inline "Session"/"seat" words
  and the message buttons the script creates was checked in the DOM only.
- The matrix blocks the web fonts and the CDN for speed, so its focus and order results are with fallback fonts;
  `round3-checks.js` (real fonts asserted) agrees where they overlap (rings, order of the regions, targets).
- Firefox and Safari behaviour of `position: sticky` under `overflow: clip` and of the restacked table captions: only
  Chromium was run.

## Still open

1. The 14 dead sessions and the 1,345 old auto sessions (`hidden_dead_auto` of `/v1/status`) are separate populations
   in the source; how the 7-day filter selects rows on real data is for the spec (Sol open question 2 still stands).
2. Where the 6 unplaced dead sessions belong, the old message bodies, the 6 actors without evidence and the other
   45 runs are not in the example; the build shows real rows where the mockup shows counts.
3. The project label source (repository name, short-hash fallback) is for the spec, as r3-1 choice 2 says.
4. Production: Tailwind v4 with `@tailwindcss/vite`, the shadcn/Radix pieces the spec fixes, self-hosted Plex, no
   third-party host under the R6 CSP. Nothing was installed here.
5. The message row in the build: a Collapsible whose trigger is the first line and whose content is the full body
   (`DESIGN.md` Components); the mockup's example has only one-line bodies, so it shows the trigger alone.
6. Closed in round 2 by the owner's decision of 2026-11-04: every name in Needs you and Unanswered is labelled
   "Session" or "seat". Left for the spec: which inbox field tells the build whether an address is a session or a
   seat, so the label comes from data and not from the name's shape.
7. Desks could show the session's actor: `/v1/status` sessions carry `actor` (`ui/src/api-types.ts:44`). The example
   has no actor for any session, so no desk shows one.
8. People's names in the rest of the page: Competence names actors as Opick, Sonny, Haikal and Deepak (owner decision
   2026-11-04); Recent seat runs still name the actor by its id (`code-writer-budget`), with Competence's secondary
   line as the link between them. Whether runs (and desks, once they show actors) should also lead with the person's
   name is for the owner; the API row carries only the id, so the build needs the name mapping from the install.
9. Ranking in the score table (finish review 1): mark the best score per stack, or sort by the active weighting. Not
   done, to keep the owner's short, fixed table; the owner may want it.
10. Run ids and model names at 768 px wrap mid-token in the runs table (finish review 3). They wrap on purpose so
    200% text never clips; a wider restack threshold for the runs table would also cure it and is for the build.
11. The scores come from a simulation on 2 tasks per stack at high complexity only. The build needs real evaluated
    runs per stack and complexity, and the rule for picking the baseline when the best model differs by stack.
