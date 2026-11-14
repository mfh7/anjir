blocking: the Floor now builds rooms and its empty claim from the inbox read, but never says when that read is loading or failed (R9 consumer rule), so it claims "No rooms" or silently drops a pending room

# R3.1 Task 12 fixes, code review 2 (code-reviewer, strict)

Range under review: fix 9 `745a9ad..5957720`, plus the whole `1b9ded0..5957720` range read again for regressions.
Working directory: a clone of `r3-1` at `5957720`. I ran no browser. Round 1 report:
`docs/reviews/r3-1-t12-review-1.md`.

## Commands run

All commands ran from the clone root under one Python driver (`subprocess.run`). Temporary scripts and outputs are in
TMPDIR (`/private/tmp/anjir/73883338/r-8f9b83f121bb/`).

| Command | Result |
| --- | --- |
| sha256 of every file under `anjirlib/ui/static/`, before the build | 10 files (listed below) |
| `pnpm --dir ui test` | `# tests 267` / `# pass 267` / `# fail 0` / `# cancelled 0` / `# skipped 0`, exit 0 |
| `pnpm --dir ui exec tsc --noEmit` | no output, exit 0 |
| `pnpm --dir ui build` | `✓ built in 243ms`, exit 0 |
| sha256 after the build | `IDENTICAL 10 files` (same set, same per-file sha256) |
| `python3 scripts/ui_checks.py --root .` | `ok`, exit 0 |
| `python3 -m unittest discover -s tests -t tests -p test_ui.py` | `Ran 95 tests in 8.843s` / `OK`, exit 0 |
| `git status --porcelain` after everything (and after the mutants) | empty |

The static set, sha256 before = after:

```
08949f728dc52d528e69b1667d15c89a5686a4ee9a296ff90983985f99c380f7 assets/ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2
01d285447409c8a588692162439a038b8cbd7871309ee20267b0d2d91c6e8e22 assets/ibm-plex-mono-latin-500-normal-DSY6xOcd.woff2
3b646991d30055a93a4ecc499713d4347953a74a947ecab435ab72070cbdab0e assets/ibm-plex-sans-latin-400-normal-CDDApCn2.woff2
0717336fb31fcdcde4b8deb3675bb4a0f7f6d484864afcd6751ac29975962203 assets/ibm-plex-sans-latin-500-normal-6ng42L7E.woff2
8960851d691c054ed38e259bdcf1a6190d157b4203ed5bb32c632a863fb8ec2f assets/ibm-plex-sans-latin-600-normal-CuJfVYMP.woff2
76bcf1d8eff1f7528424d939e3c20849199610d9b5626c26e875e49a56a41972 assets/index-CmLiDFRT.js
dfd47c7bc7d4114d7d07c871f93dfd089ad419ead7d30d6639b8f2703941509d assets/index-JEwTb2eX.css
2629f2ad3cb75a57d98de697127f5af7d777ef572bbcdfa6e3ce8f438cd4527e assets/rolldown-runtime-WkwZ5CU-.js
f05ca4f823a1a07fd27be990534f7787496f17f4152f92f5d61ab9ec9170a5b0 assets/vendor-BGwpSZ2c.js
b30ceb02481076333bbfe8fb3a390f21561ac43e1f05483ab86be5209b44c2e3 index.html
```

The committed build matches the committed source. No stale asset: `index-DXmzR0az.js` is gone and `index-CmLiDFRT.js`
replaces it.

### Probe (round-1 cases A and B, plus three inbox-state cases)

The script `probe.ts` in TMPDIR imports the shipped `ui/src/readability.ts`, `ui/src/region-state.ts` and
`ui/src/api.ts`. I ran it with `node probe.ts` from `ui/` and changed no file. A and B use round 1's input: status
with no sessions, `hidden_dead_old: []`, `hidden_dead_auto: 1345`, and one pending verdict for `ao` asked by
`claude-2cf7db84` (B has no pending verdict). C-E keep the status read and change only the inbox read.

```
A rooms: 1 shown: ao pending: 1
A jump: {"enabled":true,"plan":"room","roomId":"floor-room-0","reason":null}
A floor kind: full meta: 0 live, 0 seated
B floor kind: empty hiddenAuto: 1345
B footer: Also hidden: 0 dead sessions the 7-day cutoff keeps out of the desks. | The ledger read also leaves out 1345 old auto sessions; the 7-day filter does not bring them back.
B meta: 0 live, 0 seated
C inbox loading -> floor kind: empty annotations: []
D inbox failed -> floor kind: empty annotations: []
E inbox cached-error -> floor kind: full rooms: ao:pending=1,x:pending=0 annotations: []
```

A and B are fixed. C, D and E are finding B3.

### Mutants

`mut.py` in TMPDIR saves the original bytes, applies one mutant, and runs `node --test --test-timeout=120000
'test/*.test.ts'` from `ui/` under `subprocess.run(..., timeout=600)`. It then writes the original bytes back and
checks the sha256. All three files were restored and their sha256 matched (`restored sha256 match: True` each time).

| Mutant | Result |
| --- | --- |
| drop `if (pending !== null) for (const id of pending.keys()) ids.add(id);` (`readability.ts:308`) | `# fail 1`: "a pending verdict with no session evidence still gets a Floor room, and the region state agrees (B2)" |
| restore `if (!show \|\| props.floor.rooms.length === 0) return null;` (`floor.tsx:312`) | `# fail 1`: "the Floor footer renders for an empty Floor, outside the rooms gate (B1)" |
| drop `panels.inbox.data` from the Floor's `isEmpty` (`region-state.ts:246`) | `# fail 1`: the B2 test |

## Round-1 findings

| Finding | Verdict | Evidence |
| --- | --- | --- |
| B1 empty Floor drops `hidden_dead_auto` | closed | `floor.tsx:312` returns null only for loading/error/no-token. The footer is outside the rooms gate (`:319-328`), and `region.tsx` calls `children("empty")`. Probe B prints both lines with 1345. Mutant killed. |
| B2 pending verdict with no session gets no room | closed | `readability.ts:308` adds the pending ids. `countBy` skips null keys (`:156`), so no null room is added. `region-state.ts:246` passes the inbox. Probe A: 1 room, in `shown`, jump enabled. Both mutants killed. |
| m1 cached Floor enables a jump that lands on the head | closed | `App.tsx:298` passes `kind === "full"`, the same rule as `roomFocusPlan` (`region-state.ts:526`). Test in `readability.test.ts` (m1). |
| m2 "Nobody at a desk" above dead desks | closed | `floor.tsx:257` adds `r.desks.length === 0`. |
| m3 Floor head "…" on empty, ignores stale | closed | `App.tsx:351` passes `(full \|\| empty) && !stale`. Probe A/B print `0 live, 0 seated`. |
| m4 "until the read completes" on a failed read | closed | `region-state.ts:365` says "count unavailable". |
| m5 unconfigured count not shown, dead `metaText` | closed | `competence-view.ts:195-198` adds the note (singular handled), and `metaText` is deleted. The render path `view.notes.map` is pinned. |
| m6 "proven mid" vs "Medium" | closed | `competence-view.ts:110`. DESIGN.md's "proven high" example still holds. |
| m7 asked line vs reading's oldest `updated_at` | closed | `inbox-view.ts:184-192` `oldestPending` uses the same min-over-known rule as `waitingReading` (`:96-106`), and `inbox.tsx:128-129` uses it. |
| m8 note leaves out the non-proven status | closed | `competence-view.ts:189` matches DESIGN.md lines 306-308. |
| m9 nested `.region-meta` | closed | App passes bare strings. `region.tsx:85` is the only wrapper, and a test pins that. |

## Findings

### B3 (blocking): the Floor consumes the inbox read but never says when that read did not deliver

- **Evidence.**
  - Since fix 4 the Floor reads the inbox for each room's pending count and for the shown/aggregate split
    (`readability.ts:305-306`, `:354-356`). Since fix 9 B2 the inbox also decides which rooms exist (`:308`) and
    whether the Floor is empty (`region-state.ts:246`).
  - The Floor's consumer annotations still list only competence: `ANNOTATION_TEXTS.floor = { competence: [...] }`
    (`region-state.ts:127`). `notRead` treats a loading source as unread only for competence (`:164-166`), and
    `emptyBlocker` covers only Projects (`:214-218`).
  - Probe C (inbox still loading) and probe D (inbox failed, no data): on probe A's ledger the Floor is `empty` with
    no annotation. It prints "No rooms. A desk appears when a session reports a project." But a room does exist on
    that ledger (probe A), and the page could not find it because its inbox read never arrived.
  - Probe E (inbox failed, last read kept): the Floor is `full` and draws the pending room from the old read as
    current, with no annotation. When the inbox read fails without a kept read, a pending project with no desk
    disappears from the Floor and nothing on the Floor says why.
  - Before fix 9 the Floor's empty claim and its set of rooms were status-only, so this is a regression in what the
    empty state claims.
- **Rule broken.**
  - Spec R9: "Every region … has truthful full/loading/empty/error treatment"; a shared failed operation must be
    identified in its consumers; "While loading/error counts are `…`/unavailable, not zero".
  - AC10: "consumers show not-read rather than zero".
  - The Projects region already follows this rule for the same kind of input: an empty claim waits for the reads
    behind it (`emptyBlocker`, review 1 m1 of an earlier task).
- **Test gap.** No test puts the Floor in front of an inbox read that is loading or failed. The B2 test
  (`panel.test.ts`) covers only a successful inbox read.
- **Fix.**
  - Add `inbox: ["pending verdicts: not read"]` (or similar wording) to `ANNOTATION_TEXTS.floor`. Annotate it on a
    Floor that has data whenever the inbox is in error, or still has no data, or reports `not_migrated`.
  - Extend `notRead` so that for the Floor an inbox read with no data counts as unread, the same way competence
    does.
  - Extend `emptyBlocker` to the Floor. While the inbox has no data and no error, the region is `loading`, not
    `empty`. When the inbox failed, the region is `full` with the annotation instead of making the empty claim,
    mirroring Projects.
  - Keep the B1 footer drawn in that state.
  - Add pure tests for probes C, D and E: the region kind, the annotation, and no "No rooms" claim while the inbox
    is unread. A mutant that removes the Floor's inbox blocker or annotation must fail them.

### n1 (minor): the B1 and m2 tests are source-text regexes, not behaviour tests

- **Evidence.**
  - `panel.test.ts` "the Floor footer renders for an empty Floor…" pins the exact text
    `if (!show && props.kind !== "empty") return null;`.
  - `readability.test.ts` (m2) pins the exact condition string.
  - Both tests killed their mutants, but a correct refactor would fail them, and an equivalent wrong form with other
    spelling would pass (for example a `rooms.length` gate placed around `floor-foot` as a ternary).
- **Fix.** Optional. Render `FloorRooms` with `react-dom/server` `renderToStaticMarkup` for an empty Floor and
  assert that `floor-foot` holds both lines. Do the same for a pending room with one dead desk and assert that the
  note is absent.

### n2 (minor): the B2 test pins the pending note by grepping the whole floor.tsx source

- **Evidence.** The test ends with `assert.match(source, /Nobody at a desk\. …/)`. That string is in the file whatever
  the condition around it is, so the line does not show that this room draws the note. The m2 test covers the
  condition separately.
- **Fix.** Assert the note on rendered markup of the room (see n1), or drop the line and rely on the m2 test.

## Checked and found correct

- `countBy` drops null project ids, so a null-project pending verdict creates no room. Its jump still says "This
  request names no project…" (`readability.ts:397-398`).
- A pending room built only from a verdict has `desks: []`, `hidden: 0`, `live: 0`, its R2 label and `pending ≥ 1`.
  It is in `floorRooms(...).shown`, not in the aggregate.
- `oldestPending` breaks ties with strict `<`, so the first row in returned order wins. Rows with no timestamp never
  replace a row that has one. `rest` keeps the returned order and drops only the chosen row by identity.
- `floorMeta` for an empty read reads `0 live, 0 seated` and for a stale selection `… live, … seated`, and the
  helper comment now says so.
- The rest of `1b9ded0..745a9ad` (F2 fixes 1-2, strip, label breaks, `openRoomAndFocus`, toggles, read-only posture)
  is unchanged by fix 9. Round 1's "checked and found correct" list still holds: the diff `745a9ad..5957720` touches
  none of those files except `App.tsx` meta and jump props, which I read above.
