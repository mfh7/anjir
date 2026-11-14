blocking: an empty Floor drops the hidden_dead_auto figure from the page (R11), and a project whose pending verdict has no session evidence gets no Floor room (DESIGN.md Layout, mockup D3/D5)

# R3.1 Task 12 fixes, code review 1 (code-reviewer, strict)

Range `1b9ded0..745a9ad`: product commits `f8f556e` (F2, fixes 1-2) and `745a9ad` (F3, fixes 3-8), plus the PM gate
sections "Safari by hand and finding F2", "F2 fix 1 gate", "F2 fix 2 gate" and "F3" of
`docs/evidence/r3-1/t12-pm-gate.md`. Working directory: a clone of `r3-1` at `745a9ad`. I ran no browser.

## Commands run

I ran them from one Python driver (`subprocess.run`, outputs saved under TMPDIR), from the clone root:

| Command | Result |
| --- | --- |
| sha256 of every file under `anjirlib/ui/static/`, before the build | 10 files (listed below) |
| `pnpm --dir ui test` | `# tests 258` / `# pass 258` / `# fail 0` / `# cancelled 0` / `# skipped 0`, exit 0 |
| `pnpm --dir ui exec tsc --noEmit` | no output, exit 0 |
| `pnpm --dir ui build` | `✓ 60 modules transformed.` … `✓ built in 222ms`, exit 0 |
| sha256 of every file under `anjirlib/ui/static/`, after the build | identical to the list before the build, all 10 `SAME` (below) |
| `python3 scripts/ui_checks.py --root .` | `ok`, exit 0 |
| `python3 -m unittest discover -s tests -t tests -p test_ui.py` | `Ran 95 tests in 8.688s` / `OK`, exit 0 |
| `git status --porcelain` after everything | empty |

The static set, sha256 before = after:

```
assets/ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2  08949f728dc52d528e69b1667d15c89a5686a4ee9a296ff90983985f99c380f7
assets/ibm-plex-mono-latin-500-normal-DSY6xOcd.woff2  01d285447409c8a588692162439a038b8cbd7871309ee20267b0d2d91c6e8e22
assets/ibm-plex-sans-latin-400-normal-CDDApCn2.woff2  3b646991d30055a93a4ecc499713d4347953a74a947ecab435ab72070cbdab0e
assets/ibm-plex-sans-latin-500-normal-6ng42L7E.woff2  0717336fb31fcdcde4b8deb3675bb4a0f7f6d484864afcd6751ac29975962203
assets/ibm-plex-sans-latin-600-normal-CuJfVYMP.woff2  8960851d691c054ed38e259bdcf1a6190d157b4203ed5bb32c632a863fb8ec2f
assets/index-DXmzR0az.js                              3eae57b4b4e22fa3944d180de3eaab097c828ea5a59a1d4092b330c0e89d2a9f
assets/index-JEwTb2eX.css                             dfd47c7bc7d4114d7d07c871f93dfd089ad419ead7d30d6639b8f2703941509d
assets/rolldown-runtime-WkwZ5CU-.js                   2629f2ad3cb75a57d98de697127f5af7d777ef572bbcdfa6e3ce8f438cd4527e
assets/vendor-BGwpSZ2c.js                             f05ca4f823a1a07fd27be990534f7787496f17f4152f92f5d61ab9ec9170a5b0
index.html                                            9700c26a9e9411deabdcd9ad26b10af2f664c324dbaedcc366d97d358f597ca8
```

The committed build is the build of the committed source.

I also ran one probe against the shipped pure helpers. The script is in TMPDIR and imports
`ui/src/readability.ts`, `ui/src/region-state.ts` and `ui/src/api.ts`. I ran it as `node probe.ts` from `ui/` and
changed no file. Its input is a status read with no returned sessions, `hidden_dead_old: []` and
`hidden_dead_auto: 1345`, plus an inbox read holding one pending verdict for project `ao`, asked by the dead
default-named session `claude-2cf7db84`:

```
A rooms: 0 selection shown: 0
A jump: {"enabled":false,"plan":"floor","roomId":null,"reason":"No room on the floor for this project."}
B floor kind: empty hiddenAuto: 1345
```

I did not run any mutation: each finding below rests on code that ships today, shown by the probe or by reading the
code.

## Findings

### B1 (blocking): an empty Floor no longer shows the auto-hidden dead-session count anywhere (R11 regression)

- **Evidence.**
  - `ui/src/components/floor.tsx:306` reads `if (!show || props.floor.rooms.length === 0) return null;`. `show` is
    `cellsVisible(kind)`, which is only `full | cached` (`floor.tsx:27-29`). The two footer lines added by fix 4
    (`floor.tsx:317-320`, `floorHiddenCopy` and `floorAutoCopy`) sit inside that early return.
  - The Floor is `empty` whenever `buildFloor(...).rooms.length === 0` (`ui/src/region-state.ts:242-245`). So for
    every successful read with no room, the page draws neither line.
  - The probe (case B) shows that state on real-looking data: Floor `empty`, `hiddenAuto` 1345. A ledger whose dead
    sessions are all default-named (headless runs), or whose other sessions are all inside the cutoff and dead
    default-named, reads exactly like this.
  - Before F3, `autoHiddenCopy` sat in the Floor's controls row "so it stays on screen even for a hidden-only Floor
    (review 1 m4)" (the removed lines in `App.tsx`, `1b9ded0`). Nothing replaced it. The top panel's `filterNote`
    carries only the age-hidden dead and message counts (`App.tsx:265-270`), and no other element prints
    `hidden_dead_auto`.
- **Rule broken.**
  - Spec R11: "Hidden counts stay visible at toolbar and relevant region … hidden_dead_auto always separate".
  - DESIGN.md States, lines 278-284: "The hidden counts stay visible at the toolbar and in the region they belong
    to … The Floor footer names both figures in words."
  - The PM's live smoke (gate line 108) relied on this figure ("Floor '1452 hidden dead auto sessions'"). The
    `QA_SEED=empty` AC12-state-empty row passed in chunk 3, before F3, so no browser row covers the new form.
- **Test gap.** `ui/test/panel.test.ts:725-743` and `:1238-1240` pin the pure copy (`floorAutoCopy("empty", 3)`) and
  the source text `floorAutoCopy(props.kind, props.floor.hiddenAuto)`. They never pin that the footer is drawn while
  the Floor has no room. The comment at `:725` ("it survives a hidden-only Floor") says something the render path
  does not do.
- **Fix.**
  - Render the `floor-foot` block outside the rooms gate: always for `full | cached | empty`. For `loading` and
    `error`, either always (the copy already prints "…") or never, but say which in the comment. Keep the rooms
    grid gated as today.
  - Add a source/structure test that pins the footer outside the `rooms.length === 0` early return, so the footer
    still renders for an empty Floor. A mutation that moves the footer back inside the return must fail it.

### B2 (blocking): a project holding a pending verdict gets no Floor room unless it also has session evidence

- **Evidence.**
  - `buildFloor` still builds its room ids from `desks ∪ hidden` only (`ui/src/readability.ts:304`). The inbox
    read added by fix 4 sets `Room.pending` but never creates a room.
  - `floorRooms` (`readability.ts:354-363`) can therefore only show a pending room that already existed because of
    a returned session or an age-hidden count.
  - The probe (case A): one pending verdict for `ao`, asked by a dead default-named session. That session is
    counted in `hidden_dead_auto`, so it is in neither `sessions` nor `hidden_dead_old`. Result: 0 rooms. The
    Needs you button "Show agent-orchestrator on the floor" is disabled with "No room on the floor for this
    project."
  - This is the mockup's own scenario: `docs/design/r3-1-final.html:422-424` (asker `Session claude-2cf7db84`)
    and `:529-535` (agent-orchestrator room, 0 live, "Nobody at a desk. Its verdict request is the one in Needs
    you."). On a real ledger the headless asker is usually exactly that kind of session.
  - The only test for the pending room (`ui/test/readability.test.ts:310-347`) gives the `pending` project a
    returned dead session `p1` (`:319`). The room then exists for a reason unrelated to the verdict, and the test
    cannot tell the two rules apart.
- **Rule broken.**
  - DESIGN.md Layout, lines 127-129: "The Floor shows a room for every project with a live session, and a room for
    a project holding a pending verdict that has no live session". The Components rows at `:203` and `:205` say
    the same.
  - Diff row D3 ("plus a room for a project holding a pending verdict").
  - Diff row D5 (the button "focuses that room").
- **Fix.**
  - In `buildFloor`, add every non-null `project_id` of a pending verdict to `ids` when the inbox read is current
    and `not_migrated` is not true. Such a room has `desks: []`, `hidden: 0`, the R2 label, and the pending note.
  - Pass the inbox to the Floor's `isEmpty` too (`region-state.ts:245`), so the region state and the body agree.
  - Add a test with a pending verdict for a project that has no session and no hidden count. It must assert that
    the room exists, is in `shown`, draws the pending note, and that `floorJump(true, …)` is enabled.

### m1 (minor): the Needs you jump is enabled on a cached Floor but lands on the Floor head

- **Evidence.** `App.tsx:298` passes `floorCurrent = full || cached` to `floorJump`, so the button is enabled for a
  cached Floor. Its `onOpen` (`App.tsx:299-302`) goes through `roomTarget`, which opens a room only for `full`
  (`readability.ts:414`). So an enabled "Show X on the floor" moves focus to the Floor head instead of the room.
- **Rule.** DESIGN.md States (line 251): "With the Floor full they open the room; with the Floor loading, empty or
  failed they move focus to the Floor head". The enabled state says the control will do something it does not do.
- **Fix.** Pass `states.floor.kind === "full"`, or have `onOpen` use `jump.plan`/`jump.roomId` directly. Then add a
  test that pins one rule for both paths.

### m2 (minor): a pending room with returned dead desks says "Nobody at a desk" and then draws the desks

- **Evidence.** In `floor.tsx:255-261` the pending note prints whenever `pending > 0 && live === 0`, and the desks
  list still renders when `desks.length > 0`. The test fixture at `readability.test.ts:319` builds exactly this
  room (dead session `p1`).
- **Fix.** Print the note only when `desks.length === 0`, or reword it for the dead-desk case, for example "No live
  session here. Its verdict request is the one in Needs you."

### m3 (minor): the Floor head summary is "…" on a successful empty read and ignores a stale selection

- **Evidence.** `App.tsx:352` passes `current = kind === "full"`. The comment on `floorMeta`
  (`readability.ts:371-373`) says "a full or cached read".
  - An `empty` read is read, so it should print "0 live, 0 seated" (DESIGN.md line 122: only "an unread figure is
    '…'").
  - A `stale` Floor, after a dead toggle whose answer has not landed, prints the previous selection's seated
    figure. Old seated dead sessions are age-filtered, so that figure changes with the toggle. This breaks the
    review 1 m5 rule that `hiddenCount` follows.
- **Fix.** Make it `floorMeta(floor, (kind === "full" || kind === "empty") && !stale)` and correct the comment, with
  a test for the empty and stale cases.

### m4 (minor): `filterNote` says "until the read completes" for a read that has failed

- **Evidence.** `region-state.ts:363` maps every "…" figure to "count unavailable until the read completes".
  `hiddenCount` returns "…" for `error`, `cached`, `no-token` and stale states too, so a failed or halted read is
  described as one that is still on its way.
- **Fix.** Use "count unavailable", or pass the kind and say "not read" for `error`, `cached` and `no-token`.

### m5 (minor): the unconfigured-actor count is no longer displayed; `metaText` is dead code with tests

- **Evidence.** `competence-view.ts:182-186` (`metaText`) is used only by `ui/test/competence.test.ts:221-225`.
  `competence.tsx` no longer prints it. With unconfigured evidenced actors, the head reads "4 of 10 actors" above
  five drawn rows, and no figure names the fifth.
- **Rule.** R14: show "exact configured actors-with/without-evidence counts separately from unconfigured actors".
  The head and notes cover the configured actors; nothing covers the unconfigured count.
- **Fix.** Add the unconfigured count to the notes when it is above 0 ("N more actors the ledger evidences are not
  configured"), and delete `metaText` or test the rendered copy instead.

### m6 (minor): a proven cell prints the raw tier key ("proven mid") where the disclosure prints "Medium"

- **Evidence.** `competence-view.ts:108` builds `proven ${best.tier}`. The ledger disclosure renders
  `tierLabel(row.tier)` (`competence.tsx:118`). The same tier therefore has two spellings on one panel, which
  review 1 m2 of Task 11 ruled out ("a tier prints its column word").
- **Fix.** Use `proven ${tierLabel(best.tier).toLowerCase()}`, or the label as is, and update DESIGN.md's example
  if the casing changes.

### m7 (minor): the asked line is the first pending verdict by `created_at`, while the reading is the oldest `updated_at`

- **Evidence.** `inbox.tsx:126` takes `r.pending[0]`, which is server order (`ORDER BY m.created_at`,
  `anjirlib/core/views.py:201`). The reading uses `min(updated_at)` (`inbox-view.ts:103`). When the two differ, the
  asked line names a different request than the figure dates, and that request's own age line is not drawn
  anywhere. The comment at `inbox.tsx:118` says "oldest".
- **Fix.** Pick the pending row with the smallest known `updated_at`, falling back to the first, and list the rest
  in order. Or keep `pending[0]` and draw its age under the asked line.

### m8 (minor): the competence note leaves out the non-proven status case

- **Evidence.** `competence-view.ts:193` reads "the highest proven complexity, or no evidence when the ledger holds
  no row". A cell can also be `unproven`, `probation`, `retired` or "stale evidence" (`matrixCell`, `:110`).
- **Fix.** Use "…the highest proven complexity, the ledger's own status when nothing is proven, or no evidence when
  the ledger holds no row." (this matches DESIGN.md lines 306-308).

### m9 (minor): nested `.region-meta`

- **Evidence.** `region.tsx:85` wraps `meta` in `<div className="region-meta">`, and `App.tsx:310`, `:351`, `:363`
  and `:378` pass a `<p className="region-meta">`. This is harmless today because the sizes are in px, but the rule
  applies twice.
- **Fix.** Pass bare text or a `<span>`, or drop the class from one of the two.

## Checked and found correct

- **F2 fixes 1-2.** The scoped `break-word` token columns and the `nowrap` run id are scoped to `.runs-table`, the
  40rem restack keeps `anywhere`, and the tests pin each selector.
- **`strip-view.ts`.**
  - The order is waiting, then live descending, then newest run, then label, then id. Unread figures sort after
    known ones.
  - Capacity 0 draws nothing. Capacity 1 draws only the aggregate.
  - Aggregate sums print "…" when any part is unread.
  - The aggregate names line is "a, b and k others", with the singular forms handled.
- **`strip-fit.ts` and the App wiring.** Callback refs, a layout effect keyed on the elements, a ResizeObserver on
  the strip and the 1rem probe, window resize, and cleanup.
- **`label-breaks.ts` / `LabelText`.** Pieces join back to the exact label, there is no trailing break, and the
  output is React text nodes plus `<wbr />`. There is no `dangerouslySetInnerHTML` and no HTML parsing (also
  guarded by `ui_checks.py ok`).
- **`openRoomAndFocus`.** It opens the ancestor `details`, so a room inside the aggregate is revealed before focus.
- **Read-only posture, token handling, URL keys and the five sources.** Unchanged by these commits.
  `ui/src/api.ts`, `view-state.ts`, `scheduler.ts` and `live.ts` are not in the diff.
- **Toggles.** Both moved to the top panel with the same `filtersEnabled`/`hiddenCount` gating and the same
  `setAgeFilters` calls.
